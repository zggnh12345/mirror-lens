package safehttp

import (
	"errors"
	"net/http"
)

// OuterRedirectLimit 是自定义 CheckRedirect 的外层兜底上限：最多 10 跳，
// 第 11 跳一律拒绝。Go 标准库的同名保护只在 CheckRedirect == nil 时生效，
// 因此每个自定义回调都必须显式调用本守卫（R-08 / S-33）。
const OuterRedirectLimit = 10

var ErrOuterRedirectLimit = errors.New("重定向链超过 10 跳")

// CheckOuterHopLimit 只检查外层跳数，不改变任何路径自身的更严上限，
// 也不读取 URL、query、Authorization 或 Cookie。
func CheckOuterHopLimit(via []*http.Request) error {
	if len(via) > OuterRedirectLimit {
		return ErrOuterRedirectLimit
	}
	return nil
}
