package v2auth

import "context"

type noReauthKey struct{}

// WithNoReauth 标记本跳禁止重新获取或回放源 Realm 凭据（跨 Origin 重定向）。
func WithNoReauth(ctx context.Context) context.Context {
	return context.WithValue(ctx, noReauthKey{}, true)
}

func IsNoReauth(ctx context.Context) bool {
	v, _ := ctx.Value(noReauthKey{}).(bool)
	return v
}
