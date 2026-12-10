package safehttp

import (
	"net/netip"
	"testing"
)

// Clone 必须返回独立实例并复制（而非共享）选项快照；Client() 每次新建
// Transport，因此不能用 Client/Transport 指针判断隔离性。
func TestGuardCloneCopiesOptionsAndIsolatesState(t *testing.T) {
	g := New(Options{AllowPrivate: true, MaxRedirects: 3})
	c := g.Clone()
	if c == nil || c == g {
		t.Fatal("Clone 必须返回独立实例")
	}
	if c.o.MaxRedirects != 3 || !c.o.AllowPrivate {
		t.Fatalf("Clone 必须复制选项: %+v", c.o)
	}
	// 修改原 Guard 的选项不得影响 Clone（值拷贝，非共享）。
	g.o.AllowPrivate = false
	if err := c.CheckIP(netip.MustParseAddr("10.0.0.1")); err != nil {
		t.Fatalf("Clone 必须保留 AllowPrivate 配置: %v", err)
	}
	if err := c.CheckIP(netip.MustParseAddr("198.18.0.1")); err == nil {
		t.Fatal("Clone 不得放宽 FakeIP 拒绝")
	}
	if d := (*Guard)(nil).Clone(); d == nil || d.o.MaxRedirects != 5 {
		t.Fatal("nil Guard Clone 必须得到 Default 配置")
	}
}
