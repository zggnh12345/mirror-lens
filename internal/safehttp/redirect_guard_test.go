package safehttp

import (
	"errors"
	"net/http"
	"testing"
)

// R-08/S-33：标准库的 10 跳保护只在 CheckRedirect == nil 时生效；
// 自定义回调必须有可单测的外层守卫，10 跳放行、第 11 跳拒绝。
func TestR08_OuterTenHopGuard(t *testing.T) {
	for _, n := range []int{0, 1, 5, 10} {
		via := make([]*http.Request, n)
		if err := CheckOuterHopLimit(via); err != nil {
			t.Fatalf("%d 跳不得触发外层守卫: %v", n, err)
		}
	}
	via := make([]*http.Request, 11)
	if err := CheckOuterHopLimit(via); !errors.Is(err, ErrOuterRedirectLimit) {
		t.Fatalf("第 11 跳必须被外层守卫拒绝，得到 %v", err)
	}
}

// 外层守卫不得改变各路径自身的更严上限（3/5/5/6），只兜第 11 跳。
func TestR08_PathCapsUnchangedByOuterGuard(t *testing.T) {
	for _, n := range []int{3, 4, 5, 6, 8} {
		via := make([]*http.Request, n)
		if err := CheckOuterHopLimit(via); err != nil {
			t.Fatalf("外层守卫不得提前拦截第 %d 跳: %v", n, err)
		}
	}
}
