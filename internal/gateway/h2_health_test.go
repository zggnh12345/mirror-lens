package gateway

import (
	"bytes"
	"crypto/tls"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/cache"
	"github.com/zggnh12345/mirror-lens/internal/safehttp"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/unified"
)

func TestPinnedClientConfiguresHTTP2HealthCheck(t *testing.T) {
	relay := TrustedRelay{
		ID: 1, Name: "relay", PinHost: "relay.example",
		PinIPv4: "1.1.1.1", PinState: "confirmed",
	}
	cli := pinnedClient(relay)
	fb, ok := cli.Transport.(*safehttp.HTTP1FallbackTransport)
	if !ok {
		t.Fatalf("pinnedClient Transport=%T，期望 *safehttp.HTTP1FallbackTransport", cli.Transport)
	}
	h2, ok := fb.Primary.(*http.Transport)
	if !ok {
		t.Fatalf("主 Transport=%T，期望 *http.Transport", fb.Primary)
	}
	if h2.HTTP2 == nil || h2.HTTP2.SendPingTimeout != 5*time.Second || h2.HTTP2.PingTimeout != 3*time.Second {
		t.Fatalf("钉住客户端必须配置 5s/3s HTTP/2 健康检查: %+v", h2.HTTP2)
	}
	if h2.ResponseHeaderTimeout != 8*time.Second {
		t.Fatalf("钉住客户端响应头超时应保持 8s，实际 %v", h2.ResponseHeaderTimeout)
	}
	h1, ok := fb.Fallback.(*http.Transport)
	if !ok {
		t.Fatalf("降级 Transport=%T，期望 *http.Transport", fb.Fallback)
	}
	if h1.ForceAttemptHTTP2 || h1.HTTP2 != nil {
		t.Fatal("钉住客户端降级 Transport 必须强制 HTTP/1.1")
	}
}

func gatewayGuardedForTest(t *testing.T, gw *Gateway) *safehttp.GuardedTransport {
	t.Helper()
	var gt *safehttp.GuardedTransport
	find := func(rt http.RoundTripper) {
		switch tr := rt.(type) {
		case *safehttp.GuardedTransport:
			gt = tr
		case *sniRoutedTransport:
			gt, _ = tr.outer.(*safehttp.GuardedTransport)
		}
	}
	switch tr := gw.cli.Transport.(type) {
	case *safehttp.GuardedTransport:
		find(tr)
	case *sniRoutedTransport:
		find(tr)
	case *unified.PTransport:
		find(tr.Base)
	default:
		find(tr)
	}
	if gt == nil {
		t.Fatalf("gateway 主 Transport=%T，未找到 GuardedTransport", gw.cli.Transport)
	}
	return gt
}

// Gateway 主回源客户端必须使用带 HTTP/2 健康检查与 HTTP/1.1 降级层的 GuardedTransport。
func TestGatewayClientConfiguresHTTP2HealthCheck(t *testing.T) {
	guard := safehttp.New(safehttp.Options{AllowLoopback: true})
	gw := New(nil, Options{Guard: guard})
	gt := gatewayGuardedForTest(t, gw)
	h2 := gt.UnderlyingTransport()
	if h2.HTTP2 == nil || h2.HTTP2.SendPingTimeout != 5*time.Second || h2.HTTP2.PingTimeout != 3*time.Second {
		t.Fatalf("gateway 主 Transport 未配置 HTTP/2 健康检查: %+v", h2.HTTP2)
	}
	if h2.ResponseHeaderTimeout != 20*time.Second {
		t.Fatalf("gateway 响应头超时应保持 20s，实际 %v", h2.ResponseHeaderTimeout)
	}
	if fb := gt.UnderlyingFallbackTransport(); fb == nil || fb.ForceAttemptHTTP2 || fb.HTTP2 != nil {
		t.Fatalf("gateway 主 Transport 缺少 HTTP/1.1 降级池: %+v", fb)
	}
}

// silentProxy 把已建立的连接变成黑洞（读写都不再转发），新连接仍正常。
func silentProxy(t *testing.T, backend string) (addr string, silent *atomic.Bool, conns *atomic.Int32, closeFn func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	silent = &atomic.Bool{}
	conns = &atomic.Int32{}
	stop := make(chan struct{})
	var mu sync.Mutex
	var opened []net.Conn
	var once sync.Once
	closeFn = func() {
		once.Do(func() {
			close(stop)
			ln.Close()
			mu.Lock()
			for _, c := range opened {
				c.Close()
			}
			mu.Unlock()
		})
	}
	pipe := func(dst, src net.Conn, old bool) {
		buf := make([]byte, 32*1024)
		for {
			n, err := src.Read(buf)
			if err != nil {
				return
			}
			if old && silent.Load() {
				<-stop // 保持 socket 不关，不再转发任何字节
				return
			}
			if _, err := dst.Write(buf[:n]); err != nil {
				return
			}
		}
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			conns.Add(1)
			old := !silent.Load()
			u, err := net.Dial("tcp", backend)
			if err != nil {
				c.Close()
				continue
			}
			mu.Lock()
			opened = append(opened, c, u)
			mu.Unlock()
			go pipe(u, c, old)
			go pipe(c, u, old)
		}
	}()
	return ln.Addr().String(), silent, conns, closeFn
}

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(old) })
	return &buf
}

// 真实 gateway 请求入口经过 Guard + PTransport + SNI router 与真实 TLS/HTTP2 socket：
// 静默连接被健康检查摘除后，同一请求降级 HTTP/1.1 重试一次，不落到官方源。
func TestGatewayHTTP2SilentConnFallsBackToHTTP1Once(t *testing.T) {
	logs := captureLog(t)
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	cs, err := cache.New(filepath.Join(dir, "cache"))
	if err != nil {
		t.Fatal(err)
	}

	backend := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "gateway-ok")
	}))
	backend.EnableHTTP2 = true
	backend.StartTLS()
	defer backend.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "official")
	}))
	defer origin.Close()

	addr, silent, conns, closeProxy := silentProxy(t, backend.Listener.Addr().String())
	defer closeProxy()
	addSchedSource(t, st, "A", "https://"+addr, 10, 9000)

	guard := safehttp.New(safehttp.Options{AllowLoopback: true})
	gw := New(st, Options{
		Policies: testGatewayPolicy,
		Cache:    cs,
		RawBase:  origin.URL,
		RawTTL:   time.Minute,
		Guard:    guard,
	})
	gt := gatewayGuardedForTest(t, gw)
	// 仅测试内缩短健康检查预算，避免等 5s/3s；默认值另由配置测试锁定。
	gt.UnderlyingTransport().HTTP2 = &http.HTTP2Config{SendPingTimeout: 150 * time.Millisecond, PingTimeout: 150 * time.Millisecond}
	insecure := &tls.Config{InsecureSkipVerify: true}
	gt.UnderlyingTransport().TLSClientConfig = insecure
	gt.UnderlyingFallbackTransport().TLSClientConfig = insecure.Clone()
	gw.SetScheduler(scheduler.New(st, scheduler.Config{Enabled: true, MaxCandidates: 1}))
	gw.requireToken = true
	tok := token(t, st)

	rec := do(gw, tok, "http://gw/raw/o/r/main/a.txt", nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "gateway-ok" {
		t.Fatalf("预热应经源 A HTTP/2 成功: code=%d body=%q", rec.Code, rec.Body.String())
	}
	if conns.Load() < 1 {
		t.Fatal("预热应建立真实 TCP 连接")
	}

	time.Sleep(40 * time.Millisecond)
	silent.Store(true)
	start := time.Now()
	rec = do(gw, tok, "http://gw/raw/o/r/main/b.txt", nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "gateway-ok" {
		t.Fatalf("静默后应降级 HTTP/1.1 仍走源 A（不得落到官方源）: code=%d body=%q log=%s", rec.Code, rec.Body.String(), logs.String())
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("静默降级耗时过长: %v", time.Since(start))
	}
	if conns.Load() < 2 {
		t.Fatalf("应在失败后新开连接，实际 connections=%d", conns.Load())
	}
	if !strings.Contains(logs.String(), "降级 HTTP/1.1 重试一次") {
		t.Fatalf("日志应记录降级原因，实际: %s", logs.String())
	}
	t.Logf("gateway 静默连接降级运行日志: %s", strings.TrimSpace(logs.String()))
}

// 钉住客户端同样经真实 socket 验证静默 HTTP/2 连接的 HTTP/1.1 降级重试。
func TestPinnedClientHTTPSilentFallbackToHTTP1(t *testing.T) {
	logs := captureLog(t)

	oldChecker := pinIPChecker
	pinIPChecker = func(netip.Addr) error { return nil } // 仅测试放行本机回环监听
	t.Cleanup(func() { pinIPChecker = oldChecker })

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "pinned-ok")
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()

	addr, silent, conns, closeProxy := silentProxy(t, srv.Listener.Addr().String())
	defer closeProxy()

	relay := TrustedRelay{
		ID: 7, Name: "local", PinHost: "127.0.0.1",
		PinIPv4: "127.0.0.1", PinState: "confirmed",
	}
	cli := pinnedClient(relay)
	fb := cli.Transport.(*safehttp.HTTP1FallbackTransport)
	h2 := fb.Primary.(*http.Transport)
	h2.HTTP2 = &http.HTTP2Config{SendPingTimeout: 150 * time.Millisecond, PingTimeout: 150 * time.Millisecond}
	insecure := &tls.Config{InsecureSkipVerify: true}
	h2.TLSClientConfig = insecure
	fb.Fallback.(*http.Transport).TLSClientConfig = insecure.Clone()

	url := "https://" + addr + "/f"
	resp, err := cli.Get(url)
	if err != nil {
		t.Fatalf("预热请求失败: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "pinned-ok" || resp.ProtoMajor != 2 {
		t.Fatalf("预热应走 HTTP/2: proto=%s body=%q", resp.Proto, body)
	}

	time.Sleep(40 * time.Millisecond)
	silent.Store(true)
	start := time.Now()
	resp, err = cli.Get(url)
	if err != nil {
		t.Fatalf("钉住客户端降级应成功: %v log=%s", err, logs.String())
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "pinned-ok" || resp.ProtoMajor != 1 {
		t.Fatalf("降级响应不符: proto=%s body=%q", resp.Proto, body)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatalf("静默降级耗时过长: %v", time.Since(start))
	}
	if conns.Load() < 2 {
		t.Fatalf("应在失败后新开连接，实际 connections=%d", conns.Load())
	}
	if !strings.Contains(logs.String(), "降级 HTTP/1.1 重试一次") {
		t.Fatalf("日志应记录降级原因，实际: %s", logs.String())
	}
	t.Logf("钉住客户端静默连接降级运行日志: %s", strings.TrimSpace(logs.String()))
}
