package metrics

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

// 3.5.11a 认证身份观测。
//
// 这些计数器只用于 11b 门禁和排障，不是运行时 dual-read 开关：
//   - identity_missing：Registry 请求进入 transport 时没有策略快照；
//   - policy_missing：resolver 明确拒绝生成快照；
//   - token_refresh_error：拿到 401 但换 token 失败。
var (
	authIdentityMissing atomic.Uint64
	authPolicyMissing   atomic.Uint64
	authTokenRefreshErr atomic.Uint64
	tokenCacheHits      atomic.Uint64
	tokenCacheMisses    atomic.Uint64
	tokenCacheEvicted   atomic.Uint64
	tokenCacheEntries   atomic.Uint64
	tokenCacheCapacity  atomic.Uint64
	// 3.5.15 私有认证观测。
	authDenied       atomic.Uint64
	authFailed       atomic.Uint64
	authRealmDenied  atomic.Uint64
	authNegHits      atomic.Uint64
	authNegEntries   atomic.Uint64
	privBypassReqs   atomic.Uint64
	privTokenInvalid atomic.Uint64
	// 3.5.28 D3：候选源跨 Origin 重定向拒绝观测。
	authCrossOriginDeny atomic.Uint64
)

func AuthIdentityMissing() { authIdentityMissing.Add(1) }

// AuthPolicyMissing 保留给既有调用方；它等价于 reason=other，保证任何
// 调用都至少落进一个 reason 桶，不会静默绕过分类。
func AuthPolicyMissing() { AuthPolicyMissingReason("other") }

// auth_policy_missing 的原因分解。
//
// 旧指标 auth_policy_missing_total 保持原样（既有 dashboard 与告警继续可用），
// 但一次事件只记一个 reason：同一事件在 reason 维度重复计数会让日报把
// 「一个请求失败」读成「两次策略缺失」。标签值是封闭集合，新增取值必须
// 同时改 authPolicyReasons。
var (
	authReasonMu sync.Mutex
	authReasons  = map[string]uint64{}
)

var authPolicyReasons = map[string]bool{
	"candidate_cross_origin":   true, // 候选源跨 Origin 重定向，GW-02 拒绝
	"resolver_unsupported":     true, // 解析器不支持 Endpoint 授权
	"policy_host_missing":      true, // registry plan 缺显式 policyHost
	"identity_host_missing":    true, // registry plan 缺显式 identityHost
	"resolver_error":           true, // 官方 Resolve 失败（非取消/超时）
	"target_resolver_error":    true, // ResolveTarget 失败（非取消/超时）
	"target_missing":           true, // 候选源缺回源 target
	"plain_http_denied":        true, // 明文 HTTP 未获 Endpoint 授权
	"official_origin_missing":  true, // 官方身份缺 LogicalUpstream
	"official_origin_invalid":  true, // 官方 Origin 非法
	"credential_host_mismatch": true, // 凭据目标 Host 与 policyHost 不一致
	"identity_invalid":         true, // 身份/请求身份构造失败
	"other":                    true,
}

// AuthPolicyMissingReason 记一次策略缺失事件：旧计数 +1，原因分类 +1。
func AuthPolicyMissingReason(reason string) {
	authPolicyMissing.Add(1)
	if !authPolicyReasons[reason] {
		reason = "other"
	}
	authReasonMu.Lock()
	authReasons[reason]++
	authReasonMu.Unlock()
}

// AuthPolicyMissingReasons 返回原因分类的快照，供具名单测做增量断言。
func AuthPolicyMissingReasons() map[string]uint64 {
	authReasonMu.Lock()
	defer authReasonMu.Unlock()
	out := make(map[string]uint64, len(authReasons))
	for k, v := range authReasons {
		out[k] = v
	}
	return out
}
func TokenRefreshError() { authTokenRefreshErr.Add(1) }

// Token Cache 观测。Entries/Capacity 是 gauge，其余是 counter。
// 3.5.15：门禁拒绝、认证失败、Realm 拒绝、负缓存与缓存绕过。
func AuthDenied()      { authDenied.Add(1) }
func AuthFailed()      { authFailed.Add(1) }
func AuthRealmDenied() { authRealmDenied.Add(1) }

// AuthRealmDeniedTotal 返回 realm 白名单拒绝的累计次数，供具名单测断言不双计不吞计。
func AuthRealmDeniedTotal() uint64 { return authRealmDenied.Load() }
func AuthNegativeHit()             { authNegHits.Add(1) }
func AuthNegativeCache(n int)      { authNegEntries.Store(uint64(n)) }
func PrivateBypass()               { privBypassReqs.Add(1) }
func PrivateTokenInvalidated()     { privTokenInvalid.Add(1) }
func AuthCrossOriginDenied()       { authCrossOriginDeny.Add(1) }

// 3.5.38 F02：认证失败抑制命中计数。reason 为封闭枚举，未知值落 other。
var (
	authFailSupMu sync.Mutex
	authFailSup   = map[string]uint64{}
)

var authFailReasons = map[string]bool{
	"realm_denied": true, // realm 白名单拒绝后的重复请求被抑制
	"other":        true,
}

func AuthFailSuppressed(reason string) {
	if !authFailReasons[reason] {
		reason = "other"
	}
	authFailSupMu.Lock()
	authFailSup[reason]++
	authFailSupMu.Unlock()
}

// AuthFailSuppressedCounts 返回按 reason 的抑制命中快照，供具名单测断言。
func AuthFailSuppressedCounts() map[string]uint64 {
	authFailSupMu.Lock()
	defer authFailSupMu.Unlock()
	out := make(map[string]uint64, len(authFailSup))
	for k, v := range authFailSup {
		out[k] = v
	}
	return out
}

func TokenCacheHit()           { tokenCacheHits.Add(1) }
func TokenCacheMiss()          { tokenCacheMisses.Add(1) }
func TokenCacheEvicted(n int)  { tokenCacheEvicted.Add(uint64(n)) }
func TokenCacheEntries(n int)  { tokenCacheEntries.Store(uint64(n)) }
func TokenCacheCapacity(n int) { tokenCacheCapacity.Store(uint64(n)) }

func (r *Registry) writeAuth(b *strings.Builder) {
	b.WriteString("# HELP " + prefix + "auth_identity_missing_total Registry 请求缺少策略快照的次数\n")
	b.WriteString("# TYPE " + prefix + "auth_identity_missing_total counter\n")
	fmt.Fprintf(b, "%sauth_identity_missing_total %d\n", prefix, authIdentityMissing.Load())
	b.WriteString("# HELP " + prefix + "auth_policy_missing_total 策略解析器拒绝生成快照的次数\n")
	b.WriteString("# TYPE " + prefix + "auth_policy_missing_total counter\n")
	fmt.Fprintf(b, "%sauth_policy_missing_total %d\n", prefix, authPolicyMissing.Load())
	authReasonMu.Lock()
	reasons := make(map[string]uint64, len(authReasons))
	keys := make([]string, 0, len(authReasons))
	for k, v := range authReasons {
		reasons[k] = v
		keys = append(keys, k)
	}
	authReasonMu.Unlock()
	if len(keys) > 0 {
		sort.Strings(keys)
		b.WriteString("# HELP " + prefix + "auth_policy_missing_reason_total 策略缺失事件按原因分类（一次事件只记一个原因）\n")
		b.WriteString("# TYPE " + prefix + "auth_policy_missing_reason_total counter\n")
		for _, k := range keys {
			fmt.Fprintf(b, "%sauth_policy_missing_reason_total{reason=%q} %d\n", prefix, k, reasons[k])
		}
	}
	b.WriteString("# HELP " + prefix + "auth_refresh_error_total 401 后换凭据失败的次数\n")
	b.WriteString("# TYPE " + prefix + "auth_refresh_error_total counter\n")
	fmt.Fprintf(b, "%sauth_refresh_error_total %d\n", prefix, authTokenRefreshErr.Load())
	b.WriteString("# HELP " + prefix + "auth_cache_hits_total 认证缓存命中次数\n")
	b.WriteString("# TYPE " + prefix + "auth_cache_hits_total counter\n")
	fmt.Fprintf(b, "%sauth_cache_hits_total %d\n", prefix, tokenCacheHits.Load())
	b.WriteString("# HELP " + prefix + "auth_cache_misses_total 认证缓存未命中次数\n")
	b.WriteString("# TYPE " + prefix + "auth_cache_misses_total counter\n")
	fmt.Fprintf(b, "%sauth_cache_misses_total %d\n", prefix, tokenCacheMisses.Load())
	b.WriteString("# HELP " + prefix + "auth_cache_evictions_total 认证缓存过期或容量淘汰次数\n")
	b.WriteString("# TYPE " + prefix + "auth_cache_evictions_total counter\n")
	fmt.Fprintf(b, "%sauth_cache_evictions_total %d\n", prefix, tokenCacheEvicted.Load())
	b.WriteString("# HELP " + prefix + "auth_cache_entries 认证缓存当前条目数\n")
	b.WriteString("# TYPE " + prefix + "auth_cache_entries gauge\n")
	fmt.Fprintf(b, "%sauth_cache_entries %d\n", prefix, tokenCacheEntries.Load())
	b.WriteString("# HELP " + prefix + "auth_denied_total 凭据门禁拒绝次数\n")
	b.WriteString("# TYPE " + prefix + "auth_denied_total counter\n")
	fmt.Fprintf(b, "%sauth_denied_total %d\n", prefix, authDenied.Load())
	b.WriteString("# HELP " + prefix + "auth_failed_total 认证后仍失败次数\n")
	b.WriteString("# TYPE " + prefix + "auth_failed_total counter\n")
	fmt.Fprintf(b, "%sauth_failed_total %d\n", prefix, authFailed.Load())
	b.WriteString("# HELP " + prefix + "auth_realm_denied_total Realm 不在策略内的次数\n")
	b.WriteString("# TYPE " + prefix + "auth_realm_denied_total counter\n")
	fmt.Fprintf(b, "%sauth_realm_denied_total %d\n", prefix, authRealmDenied.Load())
	b.WriteString("# HELP " + prefix + "auth_negative_hits_total 负缓存拦截次数\n")
	b.WriteString("# TYPE " + prefix + "auth_negative_hits_total counter\n")
	fmt.Fprintf(b, "%sauth_negative_hits_total %d\n", prefix, authNegHits.Load())
	b.WriteString("# HELP " + prefix + "auth_negative_entries 负缓存条目数\n")
	b.WriteString("# TYPE " + prefix + "auth_negative_entries gauge\n")
	fmt.Fprintf(b, "%sauth_negative_entries %d\n", prefix, authNegEntries.Load())
	b.WriteString("# HELP " + prefix + "private_cache_bypass_total 私有认证 Host 的缓存绕过次数\n")
	b.WriteString("# TYPE " + prefix + "private_cache_bypass_total counter\n")
	fmt.Fprintf(b, "%sprivate_cache_bypass_total %d\n", prefix, privBypassReqs.Load())
	b.WriteString("# HELP " + prefix + "private_cred_invalidated_total 401 后失效认证缓存的次数\n")
	b.WriteString("# TYPE " + prefix + "private_cred_invalidated_total counter\n")
	fmt.Fprintf(b, "%sprivate_cred_invalidated_total %d\n", prefix, privTokenInvalid.Load())
	b.WriteString("# HELP " + prefix + "auth_redirect_cross_origin_denied_total 候选源跨 Origin 重定向拒绝次数\n")
	b.WriteString("# TYPE " + prefix + "auth_redirect_cross_origin_denied_total counter\n")
	fmt.Fprintf(b, "%sauth_redirect_cross_origin_denied_total %d\n", prefix, authCrossOriginDeny.Load())
	authFailSupMu.Lock()
	supKeys := make([]string, 0, len(authFailSup))
	for k := range authFailSup {
		supKeys = append(supKeys, k)
	}
	authFailSupMu.Unlock()
	if len(supKeys) > 0 {
		sort.Strings(supKeys)
		b.WriteString("# HELP " + prefix + "auth_fail_suppressed_total 认证失败抑制命中次数（按原因）\n")
		b.WriteString("# TYPE " + prefix + "auth_fail_suppressed_total counter\n")
		for _, k := range supKeys {
			authFailSupMu.Lock()
			v := authFailSup[k]
			authFailSupMu.Unlock()
			fmt.Fprintf(b, "%sauth_fail_suppressed_total{reason=%q} %d\n", prefix, k, v)
		}
	}
	b.WriteString("# HELP " + prefix + "auth_cache_capacity 认证缓存容量上限\n")
	b.WriteString("# TYPE " + prefix + "auth_cache_capacity gauge\n")
	fmt.Fprintf(b, "%sauth_cache_capacity %d\n", prefix, tokenCacheCapacity.Load())
}
