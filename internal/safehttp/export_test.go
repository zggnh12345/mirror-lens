package safehttp

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/netip"
)

func (g *Guard) LookupNetIP() func(context.Context, string, string) ([]netip.Addr, error) {
	return g.lookupNetIP
}

func (g *Guard) SetLookupNetIP(f func(context.Context, string, string) ([]netip.Addr, error)) {
	g.lookupNetIP = f
}

func (g *Guard) SetDialIP(f func(context.Context, string, string) (net.Conn, error)) {
	g.dialIP = f
}

func (g *Guard) OptionsForTest() Options {
	return g.o
}

// SetTLSClientConfigForTest 同时设置主 h2 与降级 h1 Transport 的 TLS 配置，
// 供本地 httptest TLS 服务验证连接健康检查与降级重试。
func (t *GuardedTransport) SetTLSClientConfigForTest(cfg *tls.Config) {
	t.transport.TLSClientConfig = cfg
	if t.fallback != nil {
		t.fallback.TLSClientConfig = cfg.Clone()
	}
}

// FallbackForTest 暴露降级 Transport 供配置断言。
func (t *GuardedTransport) FallbackForTest() *http.Transport { return t.fallback }
