package safehttp

import (
	"bytes"
	"crypto/tls"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSafeHTTPClientConfiguresHTTP2HealthCheck(t *testing.T) {
	g := New(Options{AllowLoopback: true})
	cli := g.Client()
	gt, ok := cli.Transport.(*GuardedTransport)
	if !ok {
		t.Fatalf("Transport 类型 %T，期望 *GuardedTransport", cli.Transport)
	}
	tr := gt.UnderlyingTransport()
	if !tr.ForceAttemptHTTP2 {
		t.Fatal("主 Transport 应保持 HTTP/2 开启")
	}
	if tr.HTTP2 == nil {
		t.Fatal("主 Transport 必须配置 HTTP/2 健康检查")
	}
	if tr.HTTP2.SendPingTimeout != 5*time.Second || tr.HTTP2.PingTimeout != 3*time.Second {
		t.Fatalf("健康检查参数应为 5s/3s，实际 %v/%v", tr.HTTP2.SendPingTimeout, tr.HTTP2.PingTimeout)
	}
	fb := gt.FallbackForTest()
	if fb == nil {
		t.Fatal("必须提供同配置的 HTTP/1.1 降级 Transport")
	}
	if fb.ForceAttemptHTTP2 || fb.HTTP2 != nil {
		t.Fatal("降级 Transport 必须强制 HTTP/1.1")
	}
	if tr.ResponseHeaderTimeout != 20*time.Second || fb.ResponseHeaderTimeout != 20*time.Second {
		t.Fatalf("ResponseHeaderTimeout 应保持 20s，实际 h2=%v h1=%v", tr.ResponseHeaderTimeout, fb.ResponseHeaderTimeout)
	}
}

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func okResponse(body string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     make(http.Header),
	}
}

// 只有幂等 GET/HEAD 才允许在 HTTP/2 连接级失败后降级重试一次；POST 不得重放。
func TestHTTP1FallbackNotUsedForPostOrNonIdempotent(t *testing.T) {
	primaryCalls, fallbackCalls := 0, 0
	h2Err := errors.New(`Get "https://example.test/": http2: timeout awaiting response headers`)
	tr := &HTTP1FallbackTransport{
		Primary: rtFunc(func(req *http.Request) (*http.Response, error) {
			primaryCalls++
			return nil, h2Err
		}),
		Fallback: rtFunc(func(req *http.Request) (*http.Response, error) {
			fallbackCalls++
			return okResponse("h1-ok"), nil
		}),
	}
	getReq, _ := http.NewRequest(http.MethodGet, "https://example.test/a", nil)
	resp, err := tr.RoundTrip(getReq)
	if err != nil || resp == nil || resp.StatusCode != 200 {
		t.Fatalf("GET 应降级成功: resp=%v err=%v", resp, err)
	}
	resp.Body.Close()
	if primaryCalls != 1 || fallbackCalls != 1 {
		t.Fatalf("GET 应各调用一次: primary=%d fallback=%d", primaryCalls, fallbackCalls)
	}

	primaryCalls, fallbackCalls = 0, 0
	postReq, _ := http.NewRequest(http.MethodPost, "https://example.test/a", strings.NewReader("payload"))
	_, err = tr.RoundTrip(postReq)
	if err == nil {
		t.Fatal("POST 不得重试，应返回原错误")
	}
	if primaryCalls != 1 || fallbackCalls != 0 {
		t.Fatalf("POST 不得调用降级 Transport: primary=%d fallback=%d", primaryCalls, fallbackCalls)
	}

	// GET 带 http.NoBody 仍是幂等请求，应允许降级重试。
	primaryCalls, fallbackCalls = 0, 0
	noBodyReq, _ := http.NewRequest(http.MethodGet, "https://example.test/a", http.NoBody)
	resp, err = tr.RoundTrip(noBodyReq)
	if err != nil || resp == nil || resp.StatusCode != 200 {
		t.Fatalf("GET http.NoBody 应降级成功: resp=%v err=%v", resp, err)
	}
	resp.Body.Close()
	if primaryCalls != 1 || fallbackCalls != 1 {
		t.Fatalf("GET http.NoBody 应各调用一次: primary=%d fallback=%d", primaryCalls, fallbackCalls)
	}
}

// silentHTTP2Proxy 把已建立的连接变成黑洞（读写都不再转发），新连接仍正常。
func silentHTTP2Proxy(t *testing.T, backend string) (addr string, silent *atomic.Bool, conns *atomic.Int32, closeFn func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	silent = &atomic.Bool{}
	conns = &atomic.Int32{}
	pipe := func(dst, src net.Conn, old bool) {
		buf := make([]byte, 32*1024)
		for {
			n, err := src.Read(buf)
			if err != nil {
				return
			}
			if old && silent.Load() {
				select {} // 黑洞：保持 socket 不关，不再转发任何字节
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
			go pipe(u, c, old)
			go pipe(c, u, old)
		}
	}()
	return ln.Addr().String(), silent, conns, func() { ln.Close() }
}

// 静默失效的 HTTP/2 连接应被健康检查发现并关闭，随后同一请求由 HTTP/1.1
// 降级重试成功（不会无限复用死连接）。
func TestSilentHTTP2ConnectionDetectedWithinPingBudget(t *testing.T) {
	var buf bytes.Buffer
	oldLog := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(oldLog) })

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()

	addr, silent, conns, closeProxy := silentHTTP2Proxy(t, srv.Listener.Addr().String())
	defer closeProxy()

	g := New(Options{AllowLoopback: true})
	cli := g.Client()
	gt := cli.Transport.(*GuardedTransport)
	// 用短健康检查参数加速测试；产品默认仍是 5s/3s 常量。
	gt.UnderlyingTransport().HTTP2 = &http.HTTP2Config{SendPingTimeout: 150 * time.Millisecond, PingTimeout: 150 * time.Millisecond}
	gt.SetTLSClientConfigForTest(&tls.Config{InsecureSkipVerify: true})

	url := "https://" + addr + "/"
	resp, err := cli.Get(url)
	if err != nil {
		t.Fatalf("预热请求失败: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "ok" || resp.ProtoMajor != 2 {
		t.Fatalf("预热应走 HTTP/2 成功: proto=%s body=%q", resp.Proto, body)
	}

	time.Sleep(40 * time.Millisecond)
	silent.Store(true)
	start := time.Now()
	resp, err = cli.Get(url)
	if err != nil {
		t.Fatalf("降级重试应成功: %v (elapsed=%v log=%s)", err, time.Since(start), buf.String())
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "ok" {
		t.Fatalf("降级后正文不符: %q", body)
	}
	if resp.ProtoMajor != 1 {
		t.Fatalf("降级请求应走 HTTP/1.1，实际 %s", resp.Proto)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("静默连接应在健康检查预算内摘除并降级，耗时 %v", elapsed)
	}
	if got := conns.Load(); got < 2 {
		t.Fatalf("应在失败后新开连接，实际 connections=%d", got)
	}
	if !strings.Contains(buf.String(), "降级 HTTP/1.1 重试一次") {
		t.Fatalf("日志应记录降级原因，实际: %s", buf.String())
	}
}

// 阈值不在本版改动：上游响应头超时保持 20s，且不新增配置键。
func TestResponseHeaderTimeoutRemains20s(t *testing.T) {
	g := New(Options{AllowLoopback: true})
	gt := g.Client().Transport.(*GuardedTransport)
	if got := gt.UnderlyingTransport().ResponseHeaderTimeout; got != 20*time.Second {
		t.Fatalf("ResponseHeaderTimeout=%v，应保持 20s", got)
	}
}
