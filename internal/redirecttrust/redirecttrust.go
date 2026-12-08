// Package redirecttrust 是 3.5.28 G2-C3 的唯一 Redirect 信任数据源。
//
// 它只回答一个问题：某个不可变 Registry 身份（scope/source_id/logical_host）
// 对某个 Redirect 目标 Host 是否持有明确、逐条取证并批准的信任条目。
// 空表、未命中、非法目标一律拒绝；没有通配符、没有后缀匹配、没有 IDNA。
package redirecttrust

import (
	"fmt"
	"net/netip"
	"sort"
	"strings"

	"github.com/zggnh12345/mirror-lens/internal/endpoint"
	"github.com/zggnh12345/mirror-lens/internal/registryhost"
)

// Scope 是条目的作用域；官方与候选必须独立维护，不得互相继承。
type Scope string

const (
	ScopeOfficial  Scope = "official"
	ScopeCandidate Scope = "candidate"
)

// Kind 区分 CDN 与外部 Host 两类 allowlist；C3 只接线 CDN。
type Kind string

const (
	KindCDN      Kind = "cdn"
	KindExternal Kind = "external"
)

// Key 是 allowlist 的查询键，必须四元组完全相等，不得跨键回退。
type Key struct {
	Scope       Scope
	SourceID    int64
	LogicalHost string
	Kind        Kind
}

type MatchType string

const (
	MatchTypeExact  MatchType = "exact"
	MatchTypeSuffix MatchType = "suffix"
)

// Entry 是一条已取证、已批准的信任条目。
type Entry struct {
	Scope       Scope
	SourceID    int64
	LogicalHost string // registryhost.Normalize() 后的 Registry 逻辑 Host
	Kind        Kind
	HostPattern string // 精确目标 Host；C3 不允许通配符/后缀
	MatchType   MatchType
	Evidence    string // 证据文件/条目/日期；不得为空
}

// Match 是一次命中的结果，只用于审计日志。
type Match struct {
	Pattern string
}

// DenyReason 是可审计的拒绝原因；不得包含 URL、query 或凭据。
type DenyReason string

const (
	DenyEmptyTable  DenyReason = "empty_table"
	DenyNoMatch     DenyReason = "no_match"
	DenyBadScheme   DenyReason = "bad_scheme"
	DenyBadPort     DenyReason = "bad_port"
	DenyIPLiteral   DenyReason = "ip_literal"
	DenyInvalidHost DenyReason = "invalid_host"
)

// DenyError 描述拒绝原因；不携带 URL path/query，避免签名参数进入错误文本。
type DenyError struct {
	Reason     DenyReason
	Key        Key
	TargetHost string
}

func (e *DenyError) Error() string {
	return fmt.Sprintf("redirect target denied: reason=%s host=%s logical_host=%s kind=%s",
		e.Reason, e.TargetHost, e.Key.LogicalHost, e.Key.Kind)
}

// Table 构造后只读；MatchOfficialCDN 是纯函数，并发安全。
type Table struct {
	byKey    map[Key][]string
	entries  []Entry
	patterns int
}

// New 校验并构造一张表。任一条目非法即返回错误，不静默跳过。
func New(entries []Entry) (*Table, error) {
	t := &Table{byKey: make(map[Key][]string), entries: make([]Entry, 0, len(entries))}
	seen := make(map[string]struct{}, len(entries))
	for i, raw := range entries {
		e, err := normalizeEntry(raw)
		if err != nil {
			return nil, fmt.Errorf("redirecttrust 条目 #%d 非法: %w", i, err)
		}
		dedupe := string(e.Scope) + "\x00" + fmt.Sprint(e.SourceID) + "\x00" + e.LogicalHost + "\x00" + string(e.Kind) + "\x00" + e.HostPattern
		if _, ok := seen[dedupe]; ok {
			return nil, fmt.Errorf("redirecttrust 条目 #%d 重复: %s %s", i, e.LogicalHost, e.HostPattern)
		}
		seen[dedupe] = struct{}{}
		key := Key{Scope: e.Scope, SourceID: e.SourceID, LogicalHost: e.LogicalHost, Kind: e.Kind}
		t.byKey[key] = append(t.byKey[key], e.HostPattern)
		t.entries = append(t.entries, e)
		t.patterns++
	}
	for k := range t.byKey {
		sort.Strings(t.byKey[k])
	}
	sort.Slice(t.entries, func(i, j int) bool {
		a, b := t.entries[i], t.entries[j]
		if a.LogicalHost != b.LogicalHost {
			return a.LogicalHost < b.LogicalHost
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.HostPattern < b.HostPattern
	})
	return t, nil
}

func normalizeEntry(e Entry) (Entry, error) {
	switch e.Scope {
	case ScopeOfficial:
		if e.SourceID != 0 {
			return Entry{}, fmt.Errorf("official 条目的 source_id 必须为 0，得到 %d", e.SourceID)
		}
	case ScopeCandidate:
		if e.SourceID <= 0 {
			return Entry{}, fmt.Errorf("candidate 条目的 source_id 必须 > 0，得到 %d", e.SourceID)
		}
	default:
		return Entry{}, fmt.Errorf("未知 scope %q", e.Scope)
	}
	switch e.Kind {
	case KindCDN, KindExternal:
	default:
		return Entry{}, fmt.Errorf("未知 kind %q", e.Kind)
	}
	lh, err := registryhost.Normalize(e.LogicalHost)
	if err != nil || lh == "" {
		return Entry{}, fmt.Errorf("逻辑 Host 非法或未规范化: %q: %v", e.LogicalHost, err)
	}
	raw := strings.TrimSpace(e.HostPattern)
	if raw == "" {
		return Entry{}, fmt.Errorf("host_pattern 为空")
	}
	if strings.ContainsAny(raw, "*\\/@?#:[] \t\r\n") {
		return Entry{}, fmt.Errorf("host_pattern 不允许通配符、端口或 URL 片段: %q", raw)
	}
	host, err := endpoint.CanonicalHost(raw)
	if err != nil || host == "" {
		return Entry{}, fmt.Errorf("host_pattern 非法: %q: %v", raw, err)
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return Entry{}, fmt.Errorf("host_pattern 不允许 IP 字面量: %q", raw)
	}
	if strings.TrimSpace(e.Evidence) == "" {
		return Entry{}, fmt.Errorf("host_pattern %q 缺少证据", raw)
	}
	if e.MatchType == "" {
		e.MatchType = MatchTypeExact
	}
	if e.MatchType != MatchTypeExact {
		return Entry{}, fmt.Errorf("match_type 只允许 exact，得到 %q", e.MatchType)
	}
	e.LogicalHost = lh
	e.HostPattern = host
	return e, nil
}

// Len 返回条目数；用于生产表守卫。
func (t *Table) Len() int {
	if t == nil {
		return 0
	}
	return t.patterns
}

// Entries 返回只读副本，供审计与生产表守卫使用。
func (t *Table) Entries() []Entry {
	if t == nil {
		return nil
	}
	return append([]Entry(nil), t.entries...)
}

// MatchOfficialCDN 只服务 SourceID=0、Kind=cdn 的精确匹配。
// 先校验目标，再查表：非法目标在任何表状态下都拒绝。
func (t *Table) MatchOfficialCDN(logicalHost string, to endpoint.Endpoint) (Match, error) {
	key := Key{Scope: ScopeOfficial, SourceID: 0, Kind: KindCDN}
	lh, err := registryhost.Normalize(logicalHost)
	if err != nil || lh == "" || lh != logicalHost {
		key.LogicalHost = logicalHost
		return Match{}, &DenyError{Reason: DenyInvalidHost, Key: key, TargetHost: to.Host()}
	}
	key.LogicalHost = lh
	deny := func(reason DenyReason) (Match, error) {
		return Match{}, &DenyError{Reason: reason, Key: key, TargetHost: to.Host()}
	}
	if to.IsZero() || to.Host() == "" {
		return deny(DenyInvalidHost)
	}
	if to.Scheme() != endpoint.HTTPS {
		return deny(DenyBadScheme)
	}
	if to.Port() != 443 {
		return deny(DenyBadPort)
	}
	if _, err := netip.ParseAddr(to.Host()); err == nil {
		return deny(DenyIPLiteral)
	}
	if t == nil || len(t.byKey) == 0 {
		return deny(DenyEmptyTable)
	}
	patterns, ok := t.byKey[key]
	if !ok || len(patterns) == 0 {
		return deny(DenyNoMatch)
	}
	target := to.Host()
	for _, p := range patterns {
		if target == p {
			return Match{Pattern: p}, nil
		}
	}
	return deny(DenyNoMatch)
}
