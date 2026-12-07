package v2auth

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/zggnh12345/mirror-lens/internal/endpoint"
)

// IdentityKind 是请求身份的唯一权威分类。
//
// 零值必须是 Unknown，一律拒绝凭据：只有显式构造的 Official 才可能通过
// 认证门禁。Candidate 永远拿不到官方凭据或官方私有 Token。
type IdentityKind uint8

const (
	IdentityUnknown IdentityKind = iota
	IdentityOfficial
	IdentityCandidate
)

func (k IdentityKind) String() string {
	switch k {
	case IdentityOfficial:
		return "official"
	case IdentityCandidate:
		return "candidate"
	default:
		return "unknown"
	}
}

// Identity 是不可由普通调用方随意构造的身份对象：字段私有，只能通过
// 受控构造函数创建。仅导出一个枚举字段不够——内部代码仍可字面量写
// Official，那正是 S04/S16 要防的。
type Identity struct {
	kind     IdentityKind
	host     string
	sourceID int64
	// officialOrigin 是请求起点解析出的官方 Origin，创建后不可变。
	// 只有官方身份允许携带；候选身份必须为零值。
	officialOrigin    endpoint.Endpoint
	officialOriginSet bool
}

// NewOfficialIdentity 只能由官方直连入口调用：SourceID 恒为 0，
// Host 来自已解析的 plan，officialOrigin 来自同一 plan 的官方上游。
// Host 必须是 ASCII Host[:port] 字面量；Origin Host 若也是合法字面量，
// 必须与身份 Host 一致，否则身份会被跨 Origin 污染。
func NewOfficialIdentity(host, officialOrigin string) (Identity, error) {
	h := CredentialHostKey(host)
	if h == "" {
		return Identity{}, errors.New("官方身份 Host 非法或为空")
	}
	origin, err := endpoint.ParseOrigin(officialOrigin)
	if err != nil {
		return Identity{}, fmt.Errorf("官方身份 Origin 非法: %w", err)
	}
	if origin.IsZero() {
		return Identity{}, errors.New("官方身份缺少 Origin")
	}
	if originHost := canonicalAuthority(origin.Authority(), string(origin.Scheme())); originHost == "" || originHost != canonicalAuthority(h, string(origin.Scheme())) {
		return Identity{}, fmt.Errorf("官方身份 Host %q 与 Origin Host %q 不一致", h, origin.Host())
	}
	return Identity{
		kind:              IdentityOfficial,
		host:              h,
		sourceID:          0,
		officialOrigin:    origin,
		officialOriginSet: true,
	}, nil
}

// NewCandidateIdentity 只能由候选 Source 入口调用；sourceID 必须 > 0。
func NewCandidateIdentity(sourceID int64, host string) (Identity, error) {
	if sourceID <= 0 {
		return Identity{}, fmt.Errorf("候选身份必须带 source_id>0，实际 %d", sourceID)
	}
	h := CredentialHostKey(host)
	if h == "" {
		return Identity{}, errors.New("候选身份 Host 非法或为空")
	}
	return Identity{kind: IdentityCandidate, host: h, sourceID: sourceID}, nil
}

func (i Identity) Kind() IdentityKind { return i.kind }
func (i Identity) Host() string       { return i.host }
func (i Identity) SourceID() int64    { return i.sourceID }
func (i Identity) Official() bool     { return i.kind == IdentityOfficial }

// OfficialOrigin 返回请求起点解析出的官方 Origin；候选身份返回零值。
func (i Identity) OfficialOrigin() endpoint.Endpoint { return i.officialOrigin }

// Valid 校验身份不变量：官方必须有合法 Origin，候选必须没有 Origin。
// Host 必须是 CredentialHostKey 认可的 ASCII Host[:port] 字面量；官方
// Origin Host 若可规范化，必须与身份 Host 一致。
func (i Identity) Valid() bool {
	if i.host == "" || CredentialHostKey(i.host) != i.host {
		return false
	}
	switch i.kind {
	case IdentityOfficial:
		if i.sourceID != 0 || !i.officialOriginSet || i.officialOrigin.IsZero() {
			return false
		}
		originHost := canonicalAuthority(i.officialOrigin.Authority(), string(i.officialOrigin.Scheme()))
		return originHost != "" && originHost == canonicalAuthority(i.host, string(i.officialOrigin.Scheme()))
	case IdentityCandidate:
		return i.sourceID > 0 && !i.officialOriginSet && i.officialOrigin.IsZero()
	default:
		return false
	}
}

// CredentialHostKey 是凭据绑定使用的唯一 Host 规范化入口。
// C1 保持既有行为：大小写/首尾空白归一，保留显式端口与 IP 字面量；
// 空串、含路径/凭据/空白、非 ASCII、非法端口或非法域名一律返回空串。
func CredentialHostKey(raw string) string {
	h := strings.ToLower(strings.TrimSpace(raw))
	h = strings.TrimSuffix(h, "/")
	h = strings.TrimSuffix(h, ".")
	if h == "" || !isASCII(h) || strings.ContainsAny(h, "/\\@?# 	\r\n") || strings.HasSuffix(h, ":") {
		return ""
	}

	host, port := h, ""
	switch {
	case strings.HasPrefix(h, "["):
		// [IPv6] 或 [IPv6]:port
		end := strings.IndexByte(h, ']')
		if end < 0 {
			return ""
		}
		host = h[1:end]
		rest := h[end+1:]
		if rest != "" {
			if !strings.HasPrefix(rest, ":") {
				return ""
			}
			port = rest[1:]
		}
		if net.ParseIP(host) == nil {
			return ""
		}
	case strings.Count(h, ":") == 1:
		var err error
		host, port, err = net.SplitHostPort(h)
		if err != nil {
			return ""
		}
	case strings.Count(h, ":") > 1:
		// 裸 IPv6 字面量；带端口必须使用方括号形式。
		if net.ParseIP(h) == nil {
			return ""
		}
		host = h
	}

	if host == "" {
		return ""
	}
	if port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
			return ""
		}
	}
	if net.ParseIP(host) == nil {
		for _, label := range strings.Split(host, ".") {
			if label == "" || len(label) > 63 {
				return ""
			}
			if label[0] == '-' || label[len(label)-1] == '-' {
				return ""
			}
			for _, r := range label {
				if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
					return ""
				}
			}
		}
	}
	return h
}

func canonicalAuthority(raw, scheme string) string {
	key := CredentialHostKey(raw)
	if key == "" {
		return ""
	}
	host, port := key, ""
	if h, p, err := net.SplitHostPort(key); err == nil {
		host, port = h, p
	}
	if host == "" {
		return ""
	}
	if port == "" {
		if strings.EqualFold(scheme, "http") {
			port = "80"
		} else {
			port = "443"
		}
	}
	ch, err := endpoint.CanonicalHost(host)
	if err != nil {
		return ""
	}
	return net.JoinHostPort(ch, port)
}

func isASCII(s string) bool {
	for _, r := range s {
		if r > 0x7f {
			return false
		}
	}
	return true
}

type identityCtxKey struct{}

// WithIdentity 把身份写进请求 context。整个请求生命周期只写一次。
func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, identityCtxKey{}, id)
}

// IdentityFromContext 读取身份；缺失时返回零值（Unknown）。
func IdentityFromContext(ctx context.Context) Identity {
	if v, ok := ctx.Value(identityCtxKey{}).(Identity); ok {
		return v
	}
	return Identity{}
}

// 认证门禁的稳定错误码。API 只返回这些码，不返回上游响应体。
var (
	ErrIdentityUnknown        = errors.New("auth_identity_unknown")
	ErrIdentityNotOfficial    = errors.New("auth_identity_not_official")
	ErrCredentialHostMismatch = errors.New("auth_host_mismatch")
	ErrCredentialStale        = errors.New("auth_stale")
	ErrCredentialUnavailable  = errors.New("auth_unavailable")
	ErrCredentialModeInvalid  = errors.New("auth_mode_invalid")
)

// AuthorizeCredential 是凭据读取处与最终认证执行处的唯一门禁。
//
// 必须同时成立（1.6 15-C.1）：
//   - IdentityKind=Official；
//   - SourceID=0；
//   - PolicySnapshot.Official=true；
//   - snap.Host == policy.LogicalHost（规范化后）；
//   - snap.HasCredential=true；
//   - snap.Generation == policy.CredGen（且 CredGen 来自真实读取）。
func AuthorizeCredential(ctx context.Context, snap CredentialSnapshot) error {
	id := IdentityFromContext(ctx)
	if id.kind == IdentityUnknown {
		return ErrIdentityUnknown
	}
	if !id.Official() || id.sourceID != 0 || !id.Valid() {
		return ErrIdentityNotOfficial
	}
	policy, ok := PolicyFromContext(ctx)
	if !ok {
		return ErrPolicyMissing
	}
	if !policy.Official || policy.SourceID != 0 {
		return ErrIdentityNotOfficial
	}
	snapKey := CredentialHostKey(snap.Host)
	policyKey := CredentialHostKey(policy.CredentialTargetHost)
	idKey := CredentialHostKey(id.host)
	if snapKey == "" || policyKey == "" || idKey == "" ||
		snapKey != policyKey || snapKey != idKey {
		return fmt.Errorf("%w: 凭据 %q / 凭据目标 %q / 身份 %q",
			ErrCredentialHostMismatch, snap.Host, policy.CredentialTargetHost, id.host)
	}
	if !snap.HasCredential {
		return ErrCredentialUnavailable
	}
	if !policy.CredGenKnown {
		// 读不到 generation 不得默认 0 继续认证。
		return fmt.Errorf("%w: %s 没有 registry_host_gen 记录", ErrCredentialStale, policyKey)
	}
	if snap.Generation != policy.CredGen {
		return fmt.Errorf("%w: 快照 gen=%d，策略 gen=%d", ErrCredentialStale, snap.Generation, policy.CredGen)
	}
	return snap.Credentials.validateMode()
}

// validateMode 校验「凭据状态与认证模式一致」。
func (c Credentials) validateMode() error {
	switch c.AuthMode() {
	case ModeBasic:
		if c.Username == "" || c.Password == "" {
			return fmt.Errorf("%w: basic 缺少用户名/密码", ErrCredentialModeInvalid)
		}
		if c.TokenMethod != "" || c.TokenAuth != "" {
			return fmt.Errorf("%w: basic 不接受 TokenMethod/TokenAuth", ErrCredentialModeInvalid)
		}
	case ModeBearerTokenBasic:
		if c.Username == "" || c.Password == "" {
			return fmt.Errorf("%w: bearer_token_basic 缺少用户名/密码", ErrCredentialModeInvalid)
		}
		if c.TokenAuth == "none" {
			return fmt.Errorf("%w: bearer_token_basic 与 none 矛盾", ErrCredentialModeInvalid)
		}
	case ModeBearerTokenNone:
		if c.TokenAuth != "none" {
			return fmt.Errorf("%w: bearer_token_none 未显式标记", ErrCredentialModeInvalid)
		}
	case ModeInvalid:
		return fmt.Errorf("%w: 未知认证模式", ErrCredentialModeInvalid)
	}
	return nil
}

// AuthMode 是 v2auth 侧的认证模式枚举，与 secret.AuthMode 取值一致。
type AuthMode string

const (
	ModeBasic            AuthMode = "basic"
	ModeBearerTokenBasic AuthMode = "bearer_token_basic"
	ModeBearerTokenNone  AuthMode = "bearer_token_none"
	ModeInvalid          AuthMode = ""
)

// AuthMode 派生凭据模式；历史记录按「有凭据 = Token 端点 Basic」解释。
func (c Credentials) AuthMode() AuthMode {
	if m := strings.TrimSpace(c.Mode); m != "" {
		switch AuthMode(m) {
		case ModeBasic, ModeBearerTokenBasic, ModeBearerTokenNone:
			return AuthMode(m)
		}
		return ModeInvalid
	}
	if c.Username == "" && c.Password == "" {
		if strings.EqualFold(strings.TrimSpace(c.TokenAuth), "none") {
			return ModeBearerTokenNone
		}
		return ModeInvalid
	}
	return ModeBearerTokenBasic
}

// 重定向策略（1.6 15-C.3）。

// RedirectKind 区分三类请求的重定向规则。
type RedirectKind uint8

const (
	RedirectRegistry RedirectKind = iota + 1
	RedirectToken
	RedirectCDN
)

// RedirectDecision 告诉调用方这一跳允许后必须做什么。
type RedirectDecision struct {
	// StripAuth：跨 Host 或跨 Scheme 时必须清除 Authorization。
	StripAuth bool
	// RecheckPolicy：同 Host 也要重新校验策略（Registry）。
	RecheckPolicy bool
}

// RedirectPolicy 是唯一的重定向裁决入口。
//
// 规则（3.5.24 冻结矩阵）：
//   - 任何 HTTPS→HTTP 降级一律拒绝；
//   - Registry：HTTP→HTTP 允许（同源保留凭据，跨源清除后由目标 Policy 决定），
//     HTTP→HTTPS 允许升级但清除旧凭据，HTTPS→HTTPS 按完整 Origin 决定是否清除；
//   - Token：最多 3 跳，只允许同源 HTTPS，跨源直接拒绝；
//   - CDN：最多 5 跳，只允许 GET/HEAD + HTTPS，不携带 Authorization。
func RedirectPolicy(kind RedirectKind, method string, from, to *url.URL, hop int) (RedirectDecision, error) {
	if to == nil || from == nil {
		return RedirectDecision{}, errors.New("重定向目标为空")
	}
	limit := 5
	switch kind {
	case RedirectRegistry:
		limit = 5
	case RedirectToken:
		limit = 3
	case RedirectCDN:
		limit = 5
	default:
		return RedirectDecision{}, errors.New("未知的重定向类型")
	}
	if hop < 1 || hop > limit {
		return RedirectDecision{}, fmt.Errorf("重定向超过 %d 跳", limit)
	}
	if to.User != nil {
		return RedirectDecision{}, errors.New("重定向目标带 userinfo")
	}
	fromEP, err := endpoint.FromURL(from)
	if err != nil {
		return RedirectDecision{}, fmt.Errorf("重定向来源无效: %w", err)
	}
	toEP, err := endpoint.FromURL(to)
	if err != nil {
		return RedirectDecision{}, fmt.Errorf("重定向目标无效: %w", err)
	}
	// 降级门禁必须先判，不能被下面的 HTTPS-only 分支遮蔽。
	if fromEP.Scheme() == endpoint.HTTPS && toEP.Scheme() == endpoint.HTTP {
		return RedirectDecision{}, errors.New("拒绝 HTTPS 降级重定向")
	}
	sameOrigin := fromEP.Equal(toEP)
	switch kind {
	case RedirectToken:
		// 冻结 §4.5：Token 3xx 默认只允许 HTTPS 同源；但来源本身已是
		// 显式授权 HTTP Realm（已过 PolicySnapshot.Allows 完整 Origin 门禁）时，
		// 允许同源 HTTP→HTTP 跳转。HTTPS→HTTP 降级已在 :254 门禁先行拒绝，
		// 因此这里能走到 toEP.Scheme()==HTTP 且 sameOrigin=true 的，
		// from 必然也是同一完整 Origin 的 HTTP，不构成降级。
		// 跨 Host / 同 Host 不同端口：sameOrigin=false → 仍拒绝。
		if toEP.Scheme() != endpoint.HTTPS && !(sameOrigin && toEP.Scheme() == endpoint.HTTP) {
			return RedirectDecision{}, fmt.Errorf("Token 端点重定向只允许同源 HTTPS（或已授权同源 HTTP）: %s", to.Scheme)
		}
		if !sameOrigin {
			return RedirectDecision{}, fmt.Errorf("Token 端点只允许同源重定向: %s -> %s", fromEP.Origin(), toEP.Origin())
		}
		return RedirectDecision{StripAuth: false, RecheckPolicy: false}, nil
	case RedirectCDN:
		if method != "" && !strings.EqualFold(method, "GET") && !strings.EqualFold(method, "HEAD") {
			return RedirectDecision{}, fmt.Errorf("CDN 重定向只允许 GET/HEAD，实际 %s", method)
		}
		if toEP.Scheme() != endpoint.HTTPS {
			return RedirectDecision{}, fmt.Errorf("CDN 重定向目标必须 HTTPS: %s", to.Scheme)
		}
		return RedirectDecision{StripAuth: true, RecheckPolicy: false}, nil
	default:
		// HTTP→HTTP 同源：保留凭据；跨源（含同 Host 不同端口）清除凭据。
		// HTTP→HTTPS：sameOrigin=false，自动清除旧凭据。
		return RedirectDecision{StripAuth: !sameOrigin, RecheckPolicy: true}, nil
	}
}
