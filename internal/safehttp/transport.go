package safehttp

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
)

// GuardedTransport validates every request, including direct RoundTrip and pool
// hits. Configure the underlying transport before first use, not concurrently.
// Its accessor is for trusted TLS/SNI adapters; requests must use this wrapper.
type RoundTripper = http.RoundTripper

type GuardedTransport struct {
	transport *http.Transport
	// fallback 是同一路拨号/校验配置的 HTTP/1.1 连接池：HTTP/2 连接级失败时
	// 对同一目标降级重试一次，避免把一条静默失效的 h2 连接放大成整轮超时。
	fallback *http.Transport
	check    func(*url.URL) error
}

// Check runs outer URL admission without dialing. SNI adapters use it before
// creating their isolated per-request transport.
func (t *GuardedTransport) Check(u *url.URL) error { return t.check(u) }

// NewGuardedTransport wraps an existing Guard in a caller-owned Transport. Used
// only by trusted TLS/SNI adapters that need to keep URL admission intact while
// running an isolated per-request transport.
func NewGuardedTransport(g *Guard, tr *http.Transport) *GuardedTransport {
	return &GuardedTransport{transport: tr, check: g.Check}
}

func (t *GuardedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil {
		return nil, errors.New("nil request")
	}
	if err := t.check(req.URL); err != nil {
		return nil, err
	}
	resp, err := t.transport.RoundTrip(req)
	if err == nil || t.fallback == nil {
		return resp, err
	}
	return retryHTTP1(req, resp, err, t.fallback)
}

// UnderlyingTransport exposes the owned pool for trusted TLS/SNI configuration.
func (t *GuardedTransport) UnderlyingTransport() *http.Transport { return t.transport }

// UnderlyingFallbackTransport 暴露降级用的 HTTP/1.1 连接池（与外层共用拨号/校验配置）。
func (t *GuardedTransport) UnderlyingFallbackTransport() *http.Transport { return t.fallback }
func (t *GuardedTransport) CloseIdleConnections() {
	t.transport.CloseIdleConnections()
	if t.fallback != nil {
		t.fallback.CloseIdleConnections()
	}
}

// HTTP1FallbackTransport 给独立 Transport（如钉住客户端的 h2 连接池）加上
// “HTTP/2 连接级失败 → 同目标 HTTP/1.1 重试一次”的降级层。
type HTTP1FallbackTransport struct {
	Primary  http.RoundTripper
	Fallback http.RoundTripper
}

func (t *HTTP1FallbackTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.Primary.RoundTrip(req)
	if err == nil {
		return resp, nil
	}
	return retryHTTP1(req, resp, err, t.Fallback)
}

func (t *HTTP1FallbackTransport) CloseIdleConnections() {
	if c, ok := t.Primary.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
	if c, ok := t.Fallback.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}

// IsHTTP2ConnectionError 识别 Go HTTP/2 客户端的连接级失败（静默连接复用
// 或健康检查关闭连接）。只在幂等请求上做一次 HTTP/1.1 降级重试。
func IsHTTP2ConnectionError(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "http2: timeout awaiting response headers") ||
		strings.Contains(s, "http2: client connection lost")
}

func http1FallbackEligible(req *http.Request) bool {
	if req == nil || req.URL == nil {
		return false
	}
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		return false
	}
	// GET/HEAD 正常无 body；带 body 时必须可重放，否则不重试。
	return req.Body == nil || req.Body == http.NoBody || req.GetBody != nil
}

func retryHTTP1(req *http.Request, resp *http.Response, err error, fallback http.RoundTripper) (*http.Response, error) {
	if !IsHTTP2ConnectionError(err) || !http1FallbackEligible(req) || fallback == nil {
		return resp, err
	}
	if resp != nil && resp.Body != nil {
		resp.Body.Close()
	}
	req2 := req.Clone(req.Context())
	if req.Body != nil && req.Body != http.NoBody {
		body, gerr := req.GetBody()
		if gerr != nil || body == nil {
			return nil, err
		}
		req2.Body = body
	}
	log.Printf("上游 HTTP/2 连接失效（%s %s），已降级 HTTP/1.1 重试一次", req.Method, req.URL.Host)
	return fallback.RoundTrip(req2)
}
