package safehttp

import (
	"net/netip"
	"testing"
)

func TestGuardCloneIsolatesClientAndKeepsPolicy(t *testing.T) {
	g := New(Options{AllowPrivate: true, MaxRedirects: 3})
	c := g.Clone()
	if c == nil || c == g {
		t.Fatal("Clone 必须返回独立实例")
	}
	if c.Client() == g.Client() || c.Client().Transport == g.Client().Transport {
		t.Fatal("Clone 不得共享 Client/Transport")
	}
	if err := c.CheckIP(netip.MustParseAddr("10.1.1.3")); err != nil {
		t.Fatalf("Clone 必须保留 AllowPrivate 配置: %v", err)
	}
	if err := c.CheckIP(netip.MustParseAddr("198.18.0.1")); err == nil {
		t.Fatal("Clone 不得放宽 FakeIP 拒绝")
	}
}
