package gateway

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/safehttp"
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

// Gateway 主回源客户端必须使用带 HTTP/2 健康检查与 HTTP/1.1 降级层的 GuardedTransport。
func TestGatewayClientConfiguresHTTP2HealthCheck(t *testing.T) {
	guard := safehttp.New(safehttp.Options{AllowLoopback: true})
	gw := New(nil, Options{Guard: guard})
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
	h2 := gt.UnderlyingTransport()
	if h2.HTTP2 == nil || h2.HTTP2.SendPingTimeout != 5*time.Second || h2.HTTP2.PingTimeout != 3*time.Second {
		t.Fatalf("gateway 主 Transport 未配置 HTTP/2 健康检查: %+v", h2.HTTP2)
	}
	if h2.ResponseHeaderTimeout != 20*time.Second {
		t.Fatalf("gateway 响应头超时应保持 20s，实际 %v", h2.ResponseHeaderTimeout)
	}
}

type rtStub func(*http.Request) (*http.Response, error)

func (f rtStub) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGatewayHTTP2SilentConnFallsBackToHTTP1Once(t *testing.T) {
	gw := New(nil, Options{})
	h2Calls, h1Calls := 0, 0
	gw.cli.Transport = &safehttp.HTTP1FallbackTransport{
		Primary: rtStub(func(*http.Request) (*http.Response, error) {
			h2Calls++
			return nil, errors.New(`Get "https://gp.example/v2/": http2: timeout awaiting response headers`)
		}),
		Fallback: rtStub(func(*http.Request) (*http.Response, error) {
			h1Calls++
			return &http.Response{
				StatusCode: http.StatusOK,
				ProtoMajor: 1,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader("h1-body")),
			}, nil
		}),
	}
	req, _ := http.NewRequest(http.MethodGet, "https://gp.example/v2/", nil)
	resp, err := gw.cli.Do(req)
	if err != nil {
		t.Fatalf("HTTP/2 连接级失败应降级 HTTP/1.1 成功: %v", err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(b) != "h1-body" || resp.ProtoMajor != 1 {
		t.Fatalf("降级响应不符: proto=%d body=%q", resp.ProtoMajor, b)
	}
	if h2Calls != 1 || h1Calls != 1 {
		t.Fatalf("只应降级重试一次: h2=%d h1=%d", h2Calls, h1Calls)
	}
}
