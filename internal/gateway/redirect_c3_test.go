package gateway

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/redirecttrust"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// testTrust 只把条目注入测试调用，不写入生产表。
func testTrust(t *testing.T, patterns ...string) *redirecttrust.Table {
	t.Helper()
	return testOfficialTrust(t, "docker.io", patterns...)
}

func testOfficialTrust(t *testing.T, logicalHost string, patterns ...string) *redirecttrust.Table {
	t.Helper()
	entries := make([]redirecttrust.Entry, 0, len(patterns))
	for _, p := range patterns {
		entries = append(entries, redirecttrust.Entry{
			Scope: redirecttrust.ScopeOfficial, SourceID: 0,
			LogicalHost: logicalHost, Kind: redirecttrust.KindCDN,
			HostPattern: p, Evidence: "test-fixture",
		})
	}
	tb, err := redirecttrust.New(entries)
	if err != nil {
		t.Fatalf("构造测试信任表失败: %v", err)
	}
	return tb
}

func officialBlobCtx(t *testing.T, from, to string) (*http.Request, *http.Request) {
	t.Helper()
	prev, req, _ := officialRedirectFixture(t, from, to)
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("Cookie", "s=1")
	return prev, req
}

func TestOfficialCrossOriginRedirectRequiresAllowlist(t *testing.T) {
	prev, req := officialBlobCtx(t, "https://registry-1.docker.io/v2/x/blobs/1", "https://cdn.example/blob?sig=1")
	empty, nerr := redirecttrust.New(nil)
	if nerr != nil {
		t.Fatal(nerr)
	}
	err := applyRedirectPolicyWithTrust(req, []*http.Request{prev}, false, nil, empty)
	if !errors.Is(err, v2auth.ErrPolicyMissing) || !errors.Is(err, ErrRedirectTargetUntrusted) {
		t.Fatalf("空表必须失败关闭且可区分，得到 %v", err)
	}
	var deny *redirecttrust.DenyError
	if !errors.As(err, &deny) || deny.Reason != redirecttrust.DenyEmptyTable {
		t.Fatalf("空表拒绝原因必须可审计，得到 %v", err)
	}
	if st, ok := v2auth.RedirectChainStateFromContext(req.Context()); !ok ||
		st.Stage() != v2auth.RedirectStageInitial || st.Hop() != 0 {
		t.Fatalf("拒绝不得推进逐跳状态，得到 %+v ok=%v", st, ok)
	}
}

func TestOfficialCrossOriginAllowlistHitStripsAndMarksCDN(t *testing.T) {
	prev, req := officialBlobCtx(t, "https://registry-1.docker.io/v2/x/blobs/1", "https://cdn.example/blob?sig=1")
	if err := applyRedirectPolicyWithTrust(req, []*http.Request{prev}, false, nil, testTrust(t, "cdn.example")); err != nil {
		t.Fatalf("命中 allowlist 应放行: %v", err)
	}
	if req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
		t.Fatal("CDN 跳必须清除 Authorization/Cookie")
	}
	if got := req.URL.RawQuery; got != "sig=1" {
		t.Fatalf("签名 query 必须保留，得到 %q", got)
	}
	st, ok := v2auth.RedirectHopStateFromContext(req.Context())
	if !ok || st.Class() != v2auth.RedirectTargetCDN || !st.NoReauth() || !st.Cleared() {
		t.Fatalf("必须写入 CDN 无认证状态，得到 %+v ok=%v", st, ok)
	}
	if st.Basis() != v2auth.RedirectBasisCDNAllowlist {
		t.Fatalf("依据必须是 cdn_allowlist，得到 %q", st.Basis())
	}
	if _, has := st.Policy(); has {
		t.Fatal("CDN 跳不得携带认证策略")
	}
}

// 生产表守卫：运行时表只能等于「已逐项批准」的条目集合。
// 新增/删除条目必须同时改这里与 docs/evidence/3.5.28/redirect-trust-allowlist.md，
// 否则本测试失败——这是 D1=1 的人工批准闸门，不是快照测试。
func TestRedirectTrustProductionTableExactlyApproved(t *testing.T) {
	want := []redirecttrust.Entry{
		{
			Scope: redirecttrust.ScopeOfficial, SourceID: 0,
			LogicalHost: "docker.io", Kind: redirecttrust.KindCDN,
			HostPattern: "production.cloudfront.docker.com", MatchType: redirecttrust.MatchTypeExact,
		},
		{
			Scope: redirecttrust.ScopeOfficial, SourceID: 0,
			LogicalHost: "ghcr.io", Kind: redirecttrust.KindCDN,
			HostPattern: "pkg-containers.githubusercontent.com", MatchType: redirecttrust.MatchTypeExact,
		},
	}
	got := redirecttrust.Default().Entries()
	if len(got) != len(want) {
		t.Fatalf("生产表条目数=%d，批准集合=%d；增删条目必须先获批并同步证据文档", len(got), len(want))
	}
	for i := range want {
		if got[i].Scope != want[i].Scope || got[i].SourceID != want[i].SourceID ||
			got[i].LogicalHost != want[i].LogicalHost || got[i].Kind != want[i].Kind ||
			got[i].HostPattern != want[i].HostPattern || got[i].MatchType != want[i].MatchType {
			t.Fatalf("第 %d 条与批准集合不一致: got=%+v want=%+v", i, got[i], want[i])
		}
		if got[i].Evidence == "" {
			t.Fatalf("第 %d 条缺少证据字段: %+v", i, got[i])
		}
	}
}

// 空表语义仍然必须 fail closed（生产表非空后，用显式空表验证契约本身没被削弱）。
func TestRedirectTrustEmptyTableFailsClosed(t *testing.T) {
	empty, err := redirecttrust.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	prev, req := officialBlobCtx(t, "https://registry-1.docker.io/v2/x/blobs/1", "https://cdn.example/blob")
	err = applyRedirectPolicyWithTrust(req, []*http.Request{prev}, false, nil, empty)
	if !errors.Is(err, ErrRedirectTargetUntrusted) {
		t.Fatalf("空表必须拒绝，得到 %v", err)
	}
	var deny *redirecttrust.DenyError
	if !errors.As(err, &deny) || deny.Reason != redirecttrust.DenyEmptyTable {
		t.Fatalf("空表拒绝原因应为 empty_table，得到 %v", err)
	}
}

func TestOfficialCrossOriginAllowlistMissDenied(t *testing.T) {
	prev, req := officialBlobCtx(t, "https://registry-1.docker.io/v2/x/blobs/1", "https://cdn.example.evil/blob")
	err := applyRedirectPolicyWithTrust(req, []*http.Request{prev}, false, nil, testTrust(t, "cdn.example"))
	if !errors.Is(err, ErrRedirectTargetUntrusted) {
		t.Fatalf("子域/伪装 Host 不得命中，得到 %v", err)
	}
	var deny *redirecttrust.DenyError
	if !errors.As(err, &deny) || deny.Reason != redirecttrust.DenyNoMatch {
		t.Fatalf("拒绝原因应为 no_match，得到 %v", err)
	}
}

func TestRedirectTrustKeyIsolation(t *testing.T) {
	// 表里只有 ghcr.io 的条目，docker.io 请求必须拒绝。
	tb, err := redirecttrust.New([]redirecttrust.Entry{{
		Scope: redirecttrust.ScopeOfficial, SourceID: 0, LogicalHost: "ghcr.io",
		Kind: redirecttrust.KindCDN, HostPattern: "cdn.example", Evidence: "test-fixture",
	}})
	if err != nil {
		t.Fatal(err)
	}
	prev, req := officialBlobCtx(t, "https://registry-1.docker.io/v2/x/blobs/1", "https://cdn.example/blob")
	if err := applyRedirectPolicyWithTrust(req, []*http.Request{prev}, false, nil, tb); !errors.Is(err, ErrRedirectTargetUntrusted) {
		t.Fatalf("跨 Registry 不得命中，得到 %v", err)
	}

	// 候选条目不得放行官方请求。
	tb2, err := redirecttrust.New([]redirecttrust.Entry{{
		Scope: redirecttrust.ScopeCandidate, SourceID: 7, LogicalHost: "docker.io",
		Kind: redirecttrust.KindCDN, HostPattern: "cdn.example", Evidence: "test-fixture",
	}})
	if err != nil {
		t.Fatal(err)
	}
	prev, req = officialBlobCtx(t, "https://registry-1.docker.io/v2/x/blobs/1", "https://cdn.example/blob")
	if err := applyRedirectPolicyWithTrust(req, []*http.Request{prev}, false, nil, tb2); !errors.Is(err, ErrRedirectTargetUntrusted) {
		t.Fatalf("候选条目不得放行官方，得到 %v", err)
	}
}

func TestOfficialSameOriginDoesNotConsultAllowlist(t *testing.T) {
	prev, req, resolver := officialRedirectFixture(t,
		"https://registry-1.docker.io/v2/x/blobs/1",
		"https://registry-1.docker.io/v2/x/blobs/2")
	if err := applyRedirectPolicyWithTrust(req, []*http.Request{prev}, false, resolver, redirecttrust.Default()); err != nil {
		t.Fatalf("官方同 Origin 不得查 allowlist，应放行: %v", err)
	}
	st, ok := v2auth.RedirectHopStateFromContext(req.Context())
	if !ok || st.Class() != v2auth.RedirectTargetOfficial {
		t.Fatalf("必须分类为 official，得到 %+v ok=%v", st, ok)
	}
}

func TestCandidateCrossOriginStillDeniedWithTable(t *testing.T) {
	prev := httptest.NewRequest(http.MethodGet, "https://m.example/v2/x/manifests/1", nil)
	req := httptest.NewRequest(http.MethodGet, "https://cdn.example/blob", nil).WithContext(candidateCtx(2))
	r := &gwTargetResolver{gen: 2}
	tb, err := redirecttrust.New([]redirecttrust.Entry{{
		Scope: redirecttrust.ScopeCandidate, SourceID: 1, LogicalHost: "quay.io",
		Kind: redirecttrust.KindCDN, HostPattern: "cdn.example", Evidence: "test-fixture",
	}})
	if err != nil {
		t.Fatal(err)
	}
	err = applyRedirectPolicyWithTrust(req, []*http.Request{prev}, false, r, tb)
	if !errors.Is(err, v2auth.ErrPolicyMissing) {
		t.Fatalf("候选跨 Origin 必须维持 GW-02 拒绝，得到 %v", err)
	}
	if r.calls != 0 {
		t.Fatalf("不得因 allowlist 回退 ResolveTarget，calls=%d", r.calls)
	}
}

func TestOfficialCDNMultiHopRequiresEveryHost(t *testing.T) {
	prev, first, _ := officialRedirectFixture(t,
		"https://registry-1.docker.io/v2/x/blobs/1",
		"https://cdn1.example/blob")
	initialCtx := first.Context()
	tb := testTrust(t, "cdn1.example")
	if err := applyRedirectPolicyWithTrust(first, []*http.Request{prev}, false, nil, tb); err != nil {
		t.Fatalf("首跳命中应放行: %v", err)
	}
	second := httptest.NewRequest(http.MethodGet, "https://cdn2.example/blob", nil).WithContext(initialCtx)
	err := applyRedirectPolicyWithTrust(second, []*http.Request{prev, first}, false, nil, tb)
	if !errors.Is(err, ErrRedirectTargetUntrusted) {
		t.Fatalf("第二跳未批准必须拒绝，得到 %v", err)
	}
}

func TestOfficialCrossOriginAllowlistedNonGETDenied(t *testing.T) {
	prev, req := officialBlobCtx(t, "https://registry-1.docker.io/v2/x/blobs/1", "https://cdn.example/blob")
	to := httptest.NewRequest(http.MethodPost, req.URL.String(), nil).WithContext(req.Context())
	err := applyRedirectPolicyWithTrust(to, []*http.Request{prev}, false, nil, testTrust(t, "cdn.example"))
	if err == nil || !strings.Contains(err.Error(), "GET/HEAD") {
		t.Fatalf("allowlist 命中不得放过非 GET/HEAD，得到 %v", err)
	}
}

func TestRedirectTrustRejectsFakeIPAndNon443(t *testing.T) {
	prev, req := officialBlobCtx(t, "https://registry-1.docker.io/v2/x/blobs/1", "https://198.18.0.1/blob")
	err := applyRedirectPolicyWithTrust(req, []*http.Request{prev}, false, nil, testTrust(t, "cdn.example"))
	var deny *redirecttrust.DenyError
	if !errors.As(err, &deny) || deny.Reason != redirecttrust.DenyIPLiteral {
		t.Fatalf("FakeIP 必须按 ip_literal 拒绝，得到 %v", err)
	}

	prev2, req2 := officialBlobCtx(t, "https://registry-1.docker.io/v2/x/blobs/1", "https://cdn.example:8443/blob")
	u, _ := url.Parse("https://cdn.example:8443/blob")
	req2.URL = u
	err = applyRedirectPolicyWithTrust(req2, []*http.Request{prev2}, false, nil, testTrust(t, "cdn.example"))
	if !errors.As(err, &deny) || deny.Reason != redirecttrust.DenyBadPort {
		t.Fatalf("非 443 必须按 bad_port 拒绝，得到 %v", err)
	}
}

func TestOfficialCrossOriginRejectsUserinfoTarget(t *testing.T) {
	prev, req := officialBlobCtx(t, "https://registry-1.docker.io/v2/x/blobs/1", "https://user@cdn.example/blob")
	if err := applyRedirectPolicyWithTrust(req, []*http.Request{prev}, false, nil, testTrust(t, "cdn.example")); err == nil {
		t.Fatal("带 userinfo 的跨 Origin 目标必须拒绝，不得放行")
	}
}
