package gateway

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

// noHijackH2Writer 包住真实 HTTP/2 的 ResponseWriter：保留 Flush/Unwrap，
// 但自身不实现 http.Hijacker，Unwrap 链落到原生 h2 writer（同样无 Hijacker）。
// 因此 supportsHijack 必为 false，abortBlobResponse 只能走
// panic(http.ErrAbortHandler) 分支（§3.11 无 Hijack 路径）。
type noHijackH2Writer struct {
	http.ResponseWriter
	writes *atomic.Int32
}

func (w *noHijackH2Writer) WriteHeader(code int) {
	if w.writes != nil {
		w.writes.Add(1)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *noHijackH2Writer) Flush() {
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

func (w *noHijackH2Writer) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// h2NoHijackServer 起一个真实 TLS+ALPN h2 的 httptest.Server，所有请求经
// noHijackH2Writer 进入完整 ServeRegistry 链。done 非 nil 时，handler 收尾
// （含 ErrAbortHandler 被 recover 后重新 panic 交回 net/http）会向 done 发信号。
func h2NoHijackServer(t *testing.T, g *Gateway, hijack *atomic.Bool, done chan<- any) *httptest.Server {
	t.Helper()
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nw := &noHijackH2Writer{ResponseWriter: w}
		if hijack != nil && supportsHijack(nw) {
			hijack.Store(true)
		}
		defer func() {
			rec := recover()
			if done != nil {
				select {
				case done <- rec:
				default:
				}
			}
			if rec == http.ErrAbortHandler {
				panic(rec) // 必须在 ServeHTTP goroutine 上重新 panic，由 net/http 终止 stream
			}
		}()
		g.ServeRegistry(nw, r)
	})
	srv := httptest.NewUnstartedServer(h)
	srv.EnableHTTP2 = true
	srv.StartTLS()
	return srv
}

func h2NoHijackClient(t *testing.T, srv *httptest.Server) *http.Client {
	t.Helper()
	tr, ok := srv.Client().Transport.(*http.Transport)
	if !ok {
		t.Fatal("httptest 客户端传输类型不符")
	}
	tr.ForceAttemptHTTP2 = true
	return &http.Client{Transport: tr, Timeout: 15 * time.Second}
}

// TestHTTP2NoHijackAbortAndOrdering 是 §7.4 基础场景具名覆盖（关 R-A-P1-3 /
// R-B-P1-2），落点 §3.11：真实 TCP + TLS/ALPN HTTP/2 客户端 → 不支持 Hijack 的
// ResponseWriter，逐条机械断言：
//
//	① 正常响应字节连续、整份 SHA 一致；
//	② ErrAbortHandler/断连路径不死锁且在超时内收尾；
//	③ goroutine/FD 2s 后回 §7.3 表基线（±4 / ±2）。
func TestHTTP2NoHijackAbortAndOrdering(t *testing.T) {
	path := "/v2/library/alpine/blobs/sha256:" + sha256Hex(blobBytes)

	// ---------- ① 正常响应：字节连续 + 整份 SHA 一致 ----------
	gN, _, upN, tokN := newStageBlobFixture(t)
	upN.setPhase(2) // 上游 200 + 完整正文（无 Range 交接）
	var hijackN atomic.Bool
	srvN := h2NoHijackServer(t, gN, &hijackN, nil)
	defer srvN.Close()
	cliN := h2NoHijackClient(t, srvN)
	{
		req, err := http.NewRequest(http.MethodGet, srvN.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.SetBasicAuth("x", tokN)
		resp, err := cliN.Do(req)
		if err != nil {
			t.Fatalf("h2 正常请求失败: %v", err)
		}
		if resp.ProtoMajor != 2 {
			t.Fatalf("期望 HTTP/2，实际 %s", resp.Proto)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("首状态=%d，期望 200", resp.StatusCode)
		}
		got, rerr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if rerr != nil {
			t.Fatalf("读取完整响应失败: %v", rerr)
		}
		if !bytes.Equal(got, blobBytes) {
			t.Fatalf("字节不连续/不一致: got=%q want=%q", got, blobBytes)
		}
		sum := sha256.Sum256(got)
		if hex.EncodeToString(sum[:]) != sha256Hex(blobBytes) {
			t.Fatalf("整份 SHA 不一致: got=%x want=%s", sum, sha256Hex(blobBytes))
		}
		if hijackN.Load() {
			t.Fatal("无 Hijack writer 不应暴露 Hijacker（判别力：必须走无 Hijack 路径）")
		}
		t.Logf("① 正常响应: h2=%s 字节数=%d 连续一致 SHA=%s", resp.Proto, len(got), sha256Hex(blobBytes))
	}
	cliN.CloseIdleConnections()
	srvN.CloseClientConnections()
	g5CloseUpstreamIdle(gN.cli)
	g5CloseUpstreamIdle(gN.fallbackClient())
	time.Sleep(100 * time.Millisecond)

	// ---------- ② abort 路径：ErrAbortHandler 不死锁 + ③ 资源回收 ----------
	gA, _, upA, tokA := newStageBlobFixture(t)
	upA.setPhase(0) // 声明全长，只写前半段后真实断流 → 触发 abortBlobResponse
	var hijackA atomic.Bool
	doneCh := make(chan any, 1)
	srvA := h2NoHijackServer(t, gA, &hijackA, doneCh)
	defer srvA.Close()
	cliA := h2NoHijackClient(t, srvA)

	// ③ 请求前基线（§7.3 表：同进程 goroutine 基线 + /proc/self/fd 计数）。
	baseG, baseFD := runtime.NumGoroutine(), g5CountFDs()
	reqA, err := http.NewRequest(http.MethodGet, srvA.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	reqA.SetBasicAuth("x", tokA)
	respA, doErr := cliA.Do(reqA)
	var gotA []byte
	var readErr error
	if doErr == nil {
		gotA, readErr = io.ReadAll(respA.Body)
		_ = respA.Body.Close()
	} else {
		readErr = doErr
	}
	protoA := "n/a"
	if respA != nil {
		protoA = respA.Proto
		if respA.ProtoMajor != 2 {
			t.Fatalf("期望 HTTP/2，实际 %s", respA.Proto)
		}
	}
	if readErr == nil {
		t.Fatalf("abort 路径客户端应得到非 nil 错误，实际读到 %d 字节且无错误", len(gotA))
	}
	if errors.Is(readErr, io.EOF) {
		t.Fatalf("abort 路径不得是纯 EOF 成功: %v", readErr)
	}
	if len(gotA) >= len(blobBytes) {
		t.Fatalf("abort 路径 body 长度 %d 不小于完整长度 %d", len(gotA), len(blobBytes))
	}
	if hijackA.Load() {
		t.Fatal("abort 路径 writer 不应暴露 Hijacker")
	}
	// ② 收尾判别：必须走 panic(http.ErrAbortHandler)，且 3s 内收尾（不死锁）。
	select {
	case rec := <-doneCh:
		if rec != http.ErrAbortHandler {
			t.Fatalf("abort 路径应走 panic(http.ErrAbortHandler)，实际 rec=%v", rec)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("② abort 路径 handler 3s 未收尾（死锁）")
	}
	t.Logf("② abort 路径: h2=%s 实读=%d/%d 读错误=%v 收尾=ErrAbortHandler", protoA, len(gotA), len(blobBytes), readErr)

	// ③ 结束后 2s 回到基线（±4 / ±2）。
	cliA.CloseIdleConnections()
	srvA.CloseClientConnections()
	g5CloseUpstreamIdle(gA.cli)
	g5CloseUpstreamIdle(gA.fallbackClient())
	time.Sleep(2 * time.Second)
	endG, endFD := runtime.NumGoroutine(), g5CountFDs()
	if d := endG - baseG; d < -4 || d > 4 {
		buf := make([]byte, 1<<20)
		n := runtime.Stack(buf, true)
		t.Logf("GOROUTINES:\n%s", buf[:n])
		t.Fatalf("③ goroutine 未回基线: base=%d end=%d diff=%d", baseG, endG, d)
	}
	if d := endFD - baseFD; d < -2 || d > 2 {
		t.Fatalf("③ FD 未回基线: base=%d end=%d diff=%d", baseFD, endFD, d)
	}
	t.Logf("③ 资源回收(2s): goroutine %d→%d (Δ%d), FD %d→%d (Δ%d)", baseG, endG, endG-baseG, baseFD, endFD, endFD-baseFD)
}
