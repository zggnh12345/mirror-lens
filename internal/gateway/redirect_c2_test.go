package gateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

func officialRedirectFixture(t *testing.T, from, to string) (*http.Request, *http.Request, *gwTargetResolver) {
	t.Helper()
	p := v2auth.PolicySnapshot{
		SourceID: 0, LogicalHost: "registry-1.docker.io", Official: true,
		CredGen: 1, CredGenKnown: true, Realms: []string{"https://auth.example"},
	}
	ctx := withOfficialIdentity(context.Background(), "registry-1.docker.io", "https://registry-1.docker.io")
	ctx = withInitialHopStateForTest(ctx, p)
	ctx = v2auth.WithInitialOfficialSnapshot(ctx, p)
	ctx = withInitialRedirectHop(ctx, p)
	prev := httptest.NewRequest(http.MethodGet, from, nil)
	req := httptest.NewRequest(http.MethodGet, to, nil).WithContext(ctx)
	return prev, req, &gwTargetResolver{}
}

func TestClassifyRedirectTargetOfficialOriginWins(t *testing.T) {
	prev, req, resolver := officialRedirectFixture(t,
		"https://registry-1.docker.io/v2/x/blobs/1",
		"https://registry-1.docker.io/v2/x/blobs/2")
	// 让初始官方快照与当前 ctx policy 明显不同，证明 O 读的是初始快照。
	initial := v2auth.PolicySnapshot{
		SourceID: 0, LogicalHost: "registry-1.docker.io", Official: true,
		CredGen: 9, CredGenKnown: true, Realms: []string{"https://initial.example/token"},
	}
	req = req.WithContext(v2auth.WithInitialOfficialSnapshot(req.Context(), initial))
	if err := applyRedirectPolicy(req, []*http.Request{prev}, false, resolver); err != nil {
		t.Fatalf("官方同 Origin 跳转应放行: %v", err)
	}
	st, ok := v2auth.RedirectHopStateFromContext(req.Context())
	if !ok || st.Class() != v2auth.RedirectTargetOfficial {
		t.Fatalf("必须分类为 official，得到 %+v ok=%v", st, ok)
	}
	snap, has := st.Snapshot()
	if !has || !snap.Official || snap.SourceID != 0 {
		t.Fatalf("O 必须恢复初始官方快照，得到 %+v has=%v", snap, has)
	}
	if snap.CredGen != 9 || len(snap.Realms) != 1 || snap.Realms[0] != "https://initial.example/token" {
		t.Fatalf("O 不得读取当前 ctx policy，得到 %+v", snap)
	}
	if resolver.classifyCalls != 0 || resolver.calls != 0 {
		t.Fatalf("O 不得调用分类器或目标解析: classify=%d resolve=%d", resolver.classifyCalls, resolver.calls)
	}
}

func TestClassifyRedirectTargetOfficialNonOriginRequiresAllowlist(t *testing.T) {
	prev, req, resolver := officialRedirectFixture(t,
		"https://registry-1.docker.io/v2/x/blobs/1",
		"https://cdn.example/blob?sig=1")
	if err := applyRedirectPolicyWithTrust(req, []*http.Request{prev}, false, resolver, testTrust(t, "cdn.example")); err != nil {
		t.Fatalf("命中 allowlist 的官方跨 Origin 应放行: %v", err)
	}
	st, _ := v2auth.RedirectHopStateFromContext(req.Context())
	if st.Class() != v2auth.RedirectTargetCDN || st.Basis() != v2auth.RedirectBasisCDNAllowlist || !st.NoReauth() || !st.Cleared() {
		t.Fatalf("非官方 Origin 必须命中 allowlist 且无认证，得到 %+v", st)
	}
	if _, has := st.Policy(); has {
		t.Fatal("CDN 不得携带认证策略")
	}
}

func TestClassifyRedirectTargetCandidateActiveBindsTargetSnapshot(t *testing.T) {
	prev := httptest.NewRequest(http.MethodGet, "https://m.example/v2/x/manifests/1", nil)
	req := httptest.NewRequest(http.MethodGet, "https://m.example/v2/x/manifests/2", nil).WithContext(candidateCtx(2))
	r := &gwTargetResolver{gen: 2}
	if err := applyRedirectPolicy(req, []*http.Request{prev}, false, r); err != nil {
		t.Fatalf("A 应放行: %v", err)
	}
	st, ok := v2auth.RedirectHopStateFromContext(req.Context())
	if !ok || st.Class() != v2auth.RedirectTargetCandidate {
		t.Fatalf("必须分类为 candidate，得到 %+v ok=%v", st, ok)
	}
	snap, has := st.Snapshot()
	if !has || snap.EndpointID != 5 || snap.EndpointGen != 2 || snap.SourceOrigin.Origin() != "https://m.example:443" {
		t.Fatalf("A 必须写回目标 Endpoint 快照，得到 %+v has=%v", snap, has)
	}
	if r.classifyCalls != 1 || r.calls != 1 {
		t.Fatalf("A 必须分类一次并解析一次，得到 classify=%d resolve=%d", r.classifyCalls, r.calls)
	}
}

func TestClassifyRedirectTargetDisabledAndRetired(t *testing.T) {
	for _, tc := range []struct {
		name  string
		state store.EndpointOriginState
		want  error
	}{
		{"disabled", store.EndpointOriginDisabled, ErrRedirectTargetDisabled},
		{"retired", store.EndpointOriginRetired, ErrRedirectTargetRetired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prev := httptest.NewRequest(http.MethodGet, "https://m.example/v2/x/manifests/1", nil)
			req := httptest.NewRequest(http.MethodGet, "https://m.example/v2/x/manifests/2", nil).WithContext(candidateCtx(2))
			r := &gwTargetResolver{gen: 2, classifyState: tc.state}
			err := applyRedirectPolicy(req, []*http.Request{prev}, false, r)
			if !errors.Is(err, v2auth.ErrPolicyMissing) || !errors.Is(err, tc.want) {
				t.Fatalf("%s 必须失败关闭且错误可区分，得到 %v", tc.name, err)
			}
			if r.calls != 0 {
				t.Fatalf("%s 不得调用 ResolveTarget，calls=%d", tc.name, r.calls)
			}
			if st, ok := v2auth.RedirectChainStateFromContext(req.Context()); !ok ||
				st.Stage() != v2auth.RedirectStageInitial || st.Hop() != 0 {
				t.Fatalf("%s 不得推进逐跳状态，得到 %+v ok=%v", tc.name, st, ok)
			}
		})
	}
}

func TestClassifyRedirectTargetUnknownFailsClosed(t *testing.T) {
	prev := httptest.NewRequest(http.MethodGet, "https://m.example/v2/x/manifests/1", nil)
	req := httptest.NewRequest(http.MethodGet, "https://m.example/v2/x/manifests/2", nil).WithContext(candidateCtx(2))
	r := &gwTargetResolver{gen: 2, classifyUnknown: true}
	err := applyRedirectPolicy(req, []*http.Request{prev}, false, r)
	if !errors.Is(err, v2auth.ErrPolicyMissing) || !errors.Is(err, ErrRedirectTargetUntrusted) {
		t.Fatalf("Unknown 必须失败关闭且错误可区分，得到 %v", err)
	}
	if r.calls != 0 {
		t.Fatalf("Unknown 不得调用 ResolveTarget，calls=%d", r.calls)
	}
}

func TestOfficialAllowlistedCDNChainContinuesWithoutPolicy(t *testing.T) {
	prev, first, _ := officialRedirectFixture(t,
		"https://registry-1.docker.io/v2/x/blobs/1",
		"https://cdn1.example/blob")
	initialCtx := first.Context()
	tb := testTrust(t, "cdn1.example", "cdn2.example")
	if err := applyRedirectPolicyWithTrust(first, []*http.Request{prev}, false, nil, tb); err != nil {
		t.Fatalf("首跳命中 allowlist 应放行: %v", err)
	}
	// 标准库构造下一跳时用 initialCtx，而不是上一跳被修改后的本地 context；
	// 这里只取共享链，不携带第一跳的本地 hop state。
	second := httptest.NewRequest(http.MethodGet, "https://cdn2.example/blob", nil).WithContext(initialCtx)
	pre, ok := v2auth.RedirectChainStateFromContext(second.Context())
	if !ok || pre.Stage() != v2auth.RedirectStageRedirect || pre.Hop() != 1 ||
		pre.Class() != v2auth.RedirectTargetCDN || !pre.NoReauth() || !pre.Cleared() {
		t.Fatalf("第二跳前必须从初始 context 读回首跳共享链，得到 %+v ok=%v", pre, ok)
	}
	if err := applyRedirectPolicyWithTrust(second, []*http.Request{prev, first}, false, nil, tb); err != nil {
		t.Fatalf("B→B 必须保持无认证放行: %v", err)
	}
	st, ok := v2auth.RedirectChainStateFromContext(second.Context())
	if !ok || st.Class() != v2auth.RedirectTargetCDN || st.Hop() != 2 {
		t.Fatalf("B→B 必须继续 legacy CDN，得到 %+v ok=%v", st, ok)
	}
}

func TestOfficialBackToOriginStripsHeaders(t *testing.T) {
	prev, req, resolver := officialRedirectFixture(t,
		"https://cdn1.example/blob",
		"https://registry-1.docker.io/v2/x/blobs/2")
	req.Header.Set("Authorization", "Bearer SECRET-TOKEN")
	req.Header.Set("Cookie", "session=SECRET-COOKIE")
	if err := applyRedirectPolicy(req, []*http.Request{prev}, false, resolver); err != nil {
		t.Fatalf("B→O 应放行: %v", err)
	}
	st, ok := v2auth.RedirectHopStateFromContext(req.Context())
	if !ok || st.Class() != v2auth.RedirectTargetOfficial {
		t.Fatalf("B→O 必须恢复 official 状态，得到 %+v ok=%v", st, ok)
	}
	if got := req.Header.Get("Authorization"); got != "" {
		t.Fatalf("B→O 必须清除 Authorization，得到 %q", got)
	}
	if got := req.Header.Get("Cookie"); got != "" {
		t.Fatalf("B→O 必须清除 Cookie，得到 %q", got)
	}
}

func TestRedirectChainHolderSurvivesNextHop(t *testing.T) {
	prev := httptest.NewRequest(http.MethodGet, "https://m.example/v2/x/manifests/1", nil)
	first := httptest.NewRequest(http.MethodGet, "https://m.example/v2/x/manifests/2", nil).WithContext(candidateCtx(2))
	initialCtx := first.Context()
	r := &gwTargetResolver{gen: 2}
	if err := applyRedirectPolicy(first, []*http.Request{prev}, false, r); err != nil {
		t.Fatalf("首跳 A 应放行: %v", err)
	}
	// 标准库构造下一跳时使用初始请求 context；这里只取共享链，不带当前跳本地状态。
	chainCtx := initialCtx
	second := httptest.NewRequest(http.MethodGet, "https://m.example/v2/x/manifests/3", nil).WithContext(chainCtx)
	pre, ok := v2auth.RedirectChainStateFromContext(second.Context())
	if !ok || pre.Stage() != v2auth.RedirectStageRedirect || pre.Hop() != 1 ||
		pre.Class() != v2auth.RedirectTargetCandidate {
		t.Fatalf("第二跳前必须从初始 context 读回首跳共享链，得到 %+v ok=%v", pre, ok)
	}
	p, ok := v2auth.PolicyFromContext(second.Context())
	if !ok || p.EndpointGen != 2 || p.SourceID != 1 {
		t.Fatalf("下一跳必须从共享链读回 A 的 snapshot，得到 %+v ok=%v", p, ok)
	}
	if err := applyRedirectPolicy(second, []*http.Request{prev, first}, false, r); err != nil {
		t.Fatalf("共享链上第二跳 A 应放行: %v", err)
	}
	st, ok := v2auth.RedirectChainStateFromContext(second.Context())
	if !ok || st.Hop() != 2 || st.Class() != v2auth.RedirectTargetCandidate {
		t.Fatalf("共享链应更新到第二跳，得到 %+v ok=%v", st, ok)
	}
}
