package gateway

// OPEN-4：真实 TCP / SetLinger(0) RST / CloseWrite 半关闭两路径具名测试。
// 客户端一律用 net.Dial("tcp", ...) 的真实 TCP socket，经 httptest.Server 的真实监听器，
// 不使用 httptest.ResponseRecorder；断言 abort 收尾不死锁、字节连续、资源回收。

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// g5RawTCPReadPrefix 在真实 TCP socket 上发送 HTTP/1.1 GET 并逐块读取响应体，
// 每读一块立即校验它是 f.data 的连续前缀（不越序、不重复、不篡改）。
func g5RawTCPReadPrefix(t *testing.T, conn net.Conn, f *hobFixture, wantAll bool) ([]byte, error) {
	t.Helper()
	var got []byte
	buf := make([]byte, 64<<10)
	for {
		n, rerr := conn.Read(buf)
		if n > 0 {
			chunk := append([]byte(nil), buf[:n]...)
			got = append(got, chunk...)
			// HTTP 响应头之后必须全部是 f.data 的连续前缀。
			if idx := bytes.Index(got, []byte("\r\n\r\n")); idx >= 0 {
				body := got[idx+4:]
				if len(body) > len(f.data) || !bytes.Equal(body, f.data[:len(body)]) {
					t.Fatalf("真实 TCP 字节不连续: bodyLen=%d wantPrefix=%d", len(body), len(body))
				}
			}
		}
		if rerr != nil {
			return got, rerr
		}
		if wantAll && bytes.Contains(got, []byte("\r\n\r\n")) {
			idx := bytes.Index(got, []byte("\r\n\r\n"))
			if len(got)-idx-4 == len(f.data) {
				return got, nil
			}
		}
	}
}

func g5RawTCPRequestLine(path string, closeConn bool) string {
	connHdr := ""
	if closeConn {
		connHdr = "Connection: close\r\n"
	}
	return fmt.Sprintf("GET %s HTTP/1.1\r\nHost: 127.0.0.1\r\n%s\r\n", path, connHdr)
}

func g5RawTCPDial(t *testing.T, srv *httptest.Server, path string, closeConn bool) *net.TCPConn {
	t.Helper()
	conn, err := net.DialTimeout("tcp", srv.Listener.Addr().String(), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	tc, ok := conn.(*net.TCPConn)
	if !ok {
		_ = conn.Close()
		t.Fatal("非真实 TCPConn")
	}
	if _, err := tc.Write([]byte(g5RawTCPRequestLine(path, closeConn))); err != nil {
		_ = tc.Close()
		t.Fatal(err)
	}
	return tc
}

// TestG5RealTCPSetLinger0RSTAbort 显式构造 SetLinger(0) RST 两方向：
//  1. server_abort_rst：生产 abortconn.go hijack + SetLinger(0) 发送真实 RST，
//     客户端 raw TCP 读非 EOF 的 ECONNRESET，且收到字节是 f.data 连续前缀；
//  2. client_reset_rst：客户端 raw TCP SetLinger(0) + Close 主动发 RST，
//     服务端 abort 收尾不死锁、goroutine/FD 回基线。
func TestG5RealTCPSetLinger0RSTAbort(t *testing.T) {
	t.Run("server_abort_rst", func(t *testing.T) {
		const total = 4 << 20
		const bodyLen = 1 << 20
		var oldBytes atomic.Int64
		f := hobNewFixture(t, false, total, func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "not used", http.StatusServiceUnavailable)
		})
		path := f.req.URL.Path
		doneCh := make(chan any, 4)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			old := newG5SlowBody(f.data[:bodyLen], 0, &oldBytes)
			resp := &http.Response{
				StatusCode:    http.StatusOK,
				Header:        http.Header{"Content-Type": {"application/octet-stream"}},
				ContentLength: total,
				Body:          old,
			}
			var rec any
			func() {
				defer func() { rec = recover() }()
				r = r.WithContext(v2auth.WithRegistry(r.Context()))
				f.g.streamBody(w, r, f.plan, resp, nil, &fetchTarget{u: f.plan.Upstream}, 0)
			}()
			doneCh <- rec
			if rec == http.ErrAbortHandler {
				panic(rec)
			}
		}))
		defer srv.Close()
		baseG, baseFD := runtime.NumGoroutine(), g5CountFDs()

		tc := g5RawTCPDial(t, srv, path, true)
		_ = tc.SetReadDeadline(time.Now().Add(5 * time.Second))
		got, rerr := g5RawTCPReadPrefix(t, tc, f, false)
		_ = tc.Close()
		body := got[bytes.Index(got, []byte("\r\n\r\n"))+4:]
		if len(body) == 0 || len(body) > bodyLen || !bytes.Equal(body, f.data[:len(body)]) {
			t.Fatalf("RST 前字节不连续或超出已写长度: got=%d limit=%d", len(body), bodyLen)
		}
		if rerr == nil || errors.Is(rerr, io.EOF) {
			t.Fatalf("生产 SetLinger(0) 必须以真实 RST 结束，不得干净 EOF: err=%v", rerr)
		}
		if !errors.Is(rerr, syscall.ECONNRESET) && !strings.Contains(rerr.Error(), "connection reset") {
			t.Fatalf("期望 ECONNRESET: err=%v", rerr)
		}
		select {
		case rec := <-doneCh:
			if rec != nil && rec != http.ErrAbortHandler {
				t.Fatalf("abort 收尾异常: %T %v", rec, rec)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("SetLinger(0) RST 后 abort 收尾死锁")
		}
		if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
			t.Fatalf("RST 截断响应不得发布缓存: %+v", e)
		}
		time.Sleep(2 * time.Second)
		if diff := runtime.NumGoroutine() - baseG; diff < -4 || diff > 4 {
			t.Fatalf("goroutine 泄漏: base=%d end=%d", baseG, runtime.NumGoroutine())
		}
		if diff := g5CountFDs() - baseFD; diff < -2 || diff > 2 {
			t.Fatalf("FD 泄漏: base=%d end=%d", baseFD, g5CountFDs())
		}
		t.Logf("OPEN-4-server-rst: prefix=%d err=%q goroutineDelta=%d fdDelta=%d",
			len(body), rerr.Error(), runtime.NumGoroutine()-baseG, g5CountFDs()-baseFD)
	})

	t.Run("client_reset_rst", func(t *testing.T) {
		const total = 8 << 20
		var targetBytes, oldBytes atomic.Int64
		f := g5FastFixture(t, total, 0, &targetBytes)
		path := f.req.URL.Path
		plans := map[string]*adapter.Plan{path: f.plan}
		doneCh := make(chan any, 4)
		srv := g5RealServer(t, f, plans, 30*time.Millisecond, &oldBytes, doneCh)
		defer srv.Close()
		baseG, baseFD := runtime.NumGoroutine(), g5CountFDs()

		tc := g5RawTCPDial(t, srv, path, true)
		_ = tc.SetReadDeadline(time.Now().Add(5 * time.Second))
		buf := make([]byte, 64<<10)
		var got int
		for got < 512<<10 {
			n, rerr := tc.Read(buf)
			got += n
			if rerr != nil {
				t.Fatalf("RST 前读取失败: %v", rerr)
			}
		}
		// 客户端真实 TCP SetLinger(0) + Close：发送 RST 给服务端。
		if err := tc.SetLinger(0); err != nil {
			t.Fatal(err)
		}
		if err := tc.Close(); err != nil {
			t.Fatal(err)
		}
		select {
		case rec := <-doneCh:
			if rec != nil && rec != http.ErrAbortHandler && rec != context.Canceled {
				t.Fatalf("客户端 RST 后服务端收尾异常: %T %v", rec, rec)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("客户端 SetLinger(0) RST 后服务端 abort 收尾死锁")
		}
		if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
			t.Fatalf("客户端 RST 不得发布缓存: %+v", e)
		}
		time.Sleep(2 * time.Second)
		if diff := runtime.NumGoroutine() - baseG; diff < -4 || diff > 4 {
			t.Fatalf("goroutine 泄漏: base=%d end=%d", baseG, runtime.NumGoroutine())
		}
		if diff := g5CountFDs() - baseFD; diff < -2 || diff > 2 {
			t.Fatalf("FD 泄漏: base=%d end=%d", baseFD, g5CountFDs())
		}
		t.Logf("OPEN-4-client-rst: tcpBytes=%d goroutineDelta=%d fdDelta=%d",
			got, runtime.NumGoroutine()-baseG, g5CountFDs()-baseFD)
	})
}

// TestG5RealTCPCloseWriteHalfClose 用真实 TCP socket 的 CloseWrite() 构造半关闭：
// 客户端关闭 client→server 写方向（FIN）但保持读方向。
// Go net/http 在收到 FIN 后取消请求 ctx，生产 abort 收尾必须不死锁；
// 断言已交付字节是 f.data 的连续前缀（不越序/不重复）、不发布缓存、goroutine/FD 回基线。
func TestG5RealTCPCloseWriteHalfClose(t *testing.T) {
	const total = 8 << 20
	var targetBytes, oldBytes atomic.Int64
	f := g5FastFixture(t, total, 0, &targetBytes)
	path := f.req.URL.Path
	plans := map[string]*adapter.Plan{path: f.plan}
	doneCh := make(chan any, 4)
	srv := g5RealServer(t, f, plans, 30*time.Millisecond, &oldBytes, doneCh)
	defer srv.Close()
	baseG, baseFD := runtime.NumGoroutine(), g5CountFDs()

	tc := g5RawTCPDial(t, srv, path, false)
	_ = tc.SetReadDeadline(time.Now().Add(5 * time.Second))
	buf := make([]byte, 64<<10)
	var before []byte
	for len(before) < 256<<10 {
		n, rerr := tc.Read(buf)
		if n > 0 {
			before = append(before, buf[:n]...)
		}
		if rerr != nil {
			t.Fatalf("半关闭前读取失败: %v", rerr)
		}
	}
	idx := bytes.Index(before, []byte("\r\n\r\n"))
	if idx < 0 || !bytes.Equal(before[idx+4:], f.data[:len(before)-idx-4]) {
		t.Fatalf("半关闭前字节不连续: head=%q", before[:min(len(before), 160)])
	}
	// 真实 TCP 半关闭：只关闭 client→server 写方向，读方向保持打开。
	if err := tc.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	all := append([]byte(nil), before...)
	buf2 := make([]byte, 64<<10)
	var afterErr error
	for {
		n, rerr := tc.Read(buf2)
		if n > 0 {
			all = append(all, buf2[:n]...)
			ix := bytes.Index(all, []byte("\r\n\r\n"))
			if ix < 0 || !bytes.Equal(all[ix+4:], f.data[:len(all)-ix-4]) {
				t.Fatalf("半关闭后字节不连续: total=%d", len(all))
			}
		}
		if rerr != nil {
			afterErr = rerr
			break
		}
	}
	_ = tc.Close()
	idx2 := bytes.Index(all, []byte("\r\n\r\n"))
	body := all[idx2+4:]
	sum := sha256.Sum256(body)
	wantSum := sha256.Sum256(f.data[:len(body)])
	if len(body) < len(before)-idx-4 || sum != wantSum {
		t.Fatalf("半关闭路径字节/哈希连续性失败: body=%d before=%d", len(body), len(before)-idx-4)
	}
	select {
	case rec := <-doneCh:
		if rec != nil && rec != http.ErrAbortHandler && rec != context.Canceled {
			t.Fatalf("半关闭路径服务端收尾异常: %T %v", rec, rec)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("半关闭路径 abort 收尾死锁")
	}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("半关闭中止响应不得发布缓存: %+v", e)
	}
	time.Sleep(2 * time.Second)
	if diff := runtime.NumGoroutine() - baseG; diff < -4 || diff > 4 {
		t.Fatalf("goroutine 泄漏: base=%d end=%d", baseG, runtime.NumGoroutine())
	}
	if diff := g5CountFDs() - baseFD; diff < -2 || diff > 2 {
		t.Fatalf("FD 泄漏: base=%d end=%d", baseFD, g5CountFDs())
	}
	t.Logf("OPEN-4-half-close: before=%d finalBody=%d readErr=%v sha=%s goroutineDelta=%d fdDelta=%d",
		len(before)-idx-4, len(body), afterErr, fmt.Sprintf("%x", sum[:12]),
		runtime.NumGoroutine()-baseG, g5CountFDs()-baseFD)
}
