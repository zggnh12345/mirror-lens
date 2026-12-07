package gateway

import (
	"net/netip"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/safehttp"
)

// R-05：TokenGuard 为空时必须装配独立 Clone（不是回源 Guard 本身），
// 且 Clone 保留 AllowPrivate/FakeIP 等安全配置；显式 TokenGuard 原样使用。
func TestTokenGuardNilUsesIndependentClone(t *testing.T) {
	g := safehttp.New(safehttp.Options{AllowPrivate: true, MaxRedirects: 2})
	tg := resolveTokenGuard(g, nil)
	if tg == nil || tg == g {
		t.Fatal("TokenGuard 为空时必须返回独立 Clone，不得共享回源 Guard")
	}
	if err := tg.CheckIP(netip.MustParseAddr("10.1.1.3")); err != nil {
		t.Fatalf("Clone 必须保留 AllowPrivate 配置: %v", err)
	}
	if err := tg.CheckIP(netip.MustParseAddr("198.18.0.1")); err == nil {
		t.Fatal("Clone 不得放宽 FakeIP 拒绝")
	}
	explicit := safehttp.New(safehttp.Options{})
	if got := resolveTokenGuard(g, explicit); got != explicit {
		t.Fatal("显式 TokenGuard 必须原样使用")
	}
}
