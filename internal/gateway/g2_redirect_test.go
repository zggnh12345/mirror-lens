package gateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/endpoint"
	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

type gwTargetResolver struct {
	calls           int
	classifyCalls   int
	gen             int64
	err             error
	classifyState   store.EndpointOriginState
	classifyUnknown bool
	classifyID      int64
	classifyGen     int64
	classifyErr     error
	policyGen       int64
	credGen         int64
	allowPlain      bool
	sourceOrigin    *endpoint.Endpoint
	realms          []string
}

func (r *gwTargetResolver) Resolve(context.Context, int64, string) (v2auth.PolicySnapshot, error) {
	r.calls++
	return v2auth.PolicySnapshot{}, errors.New("Node Resolve 不应被调用")
}

func (r *gwTargetResolver) ClassifyEndpointOrigin(context.Context, int64, string) (store.EndpointOriginMatch, error) {
	r.classifyCalls++
	if r.classifyErr != nil {
		return store.EndpointOriginMatch{}, r.classifyErr
	}
	state := r.classifyState
	if r.classifyUnknown {
		state = store.EndpointOriginUnknown
	} else if state == store.EndpointOriginUnknown {
		state = store.EndpointOriginActive
	}
	id, gen := r.classifyID, r.classifyGen
	if id == 0 {
		id = 5
	}
	if gen == 0 {
		gen = r.gen
	}
	return store.EndpointOriginMatch{State: state, EndpointID: id, EndpointGen: gen}, nil
}

func (r *gwTargetResolver) ResolveTarget(_ context.Context, sourceID int64, host string, target *url.URL) (v2auth.PolicySnapshot, error) {
	r.calls++
	if r.err != nil {
		return v2auth.PolicySnapshot{}, r.err
	}
	ep, _ := endpoint.FromURL(target)
	pg, cg := r.policyGen, r.credGen
	if pg == 0 {
		pg = 1
	}
	if cg == 0 {
		cg = 1
	}
	if r.sourceOrigin != nil {
		ep = *r.sourceOrigin
	}
	return v2auth.PolicySnapshot{
		SourceID: sourceID, LogicalHost: host, EndpointID: 5, EndpointGen: r.gen,
		PolicyGen: pg, CredGen: cg, CredGenKnown: true, AllowPlainHTTP: r.allowPlain, SourceOrigin: ep,
		Realms: r.realms,
	}, nil
}

func withCandidateIdentity(ctx context.Context, sourceID int64, host string) context.Context {
	rid, _ := v2auth.NewRegistryRequestIdentity(sourceID, host, "")
	return v2auth.WithRegistryRequestIdentity(ctx, rid)
}

func withOfficialIdentity(ctx context.Context, host, origin string) context.Context {
	rid, _ := v2auth.NewRegistryRequestIdentity(0, host, origin)
	id, _ := v2auth.NewOfficialIdentity(host, origin)
	return v2auth.WithRegistryRequestIdentity(v2auth.WithIdentity(ctx, id), rid)
}

func withInitialRedirectHop(ctx context.Context, p v2auth.PolicySnapshot) context.Context {
	st := v2auth.NewRedirectHopState(v2auth.RedirectStageInitial, 0, v2auth.RedirectTargetUnknown).
		WithPolicy(p).
		WithSnapshot(p)
	return v2auth.WithRedirectHopState(ctx, st)
}

func candidateCtx(endpointGen int64) context.Context {
	id, _ := v2auth.NewCandidateIdentity(1, "quay.io")
	ep, _ := endpoint.FromURL(&url.URL{Scheme: "https", Host: "m.example"})
	p := v2auth.PolicySnapshot{
		SourceID: 1, LogicalHost: "quay.io", EndpointID: 5, EndpointGen: endpointGen,
		PolicyGen: 1, CredGen: 1, CredGenKnown: true, Scheme: "https", SourceOrigin: ep,
	}
	ctx := withInitialHopStateForTest(v2auth.WithIdentity(context.Background(), id), p)
	return withCandidateIdentity(withInitialRedirectHop(ctx, p), 1, "quay.io")
}

func TestGW02_CandidateCrossOriginRedirectRejected(t *testing.T) {
	from := httptest.NewRequest(http.MethodGet, "https://m.example/v2/x/manifests/1", nil)
	to := httptest.NewRequest(http.MethodGet, "https://cdn.example/blob", nil)
	to = to.WithContext(candidateCtx(2))
	r := &gwTargetResolver{gen: 2}
	err := applyRedirectPolicy(to, []*http.Request{from}, false, r)
	if !errors.Is(err, v2auth.ErrPolicyMissing) {
		t.Fatalf("候选源跨 Origin 重定向必须拒绝，得到 %v", err)
	}
	if r.calls != 0 {
		t.Fatalf("不得回退 Node/目标解析，calls=%d", r.calls)
	}
}

func TestGW02_CandidateSameOriginBindsTargetSnapshot(t *testing.T) {
	from := httptest.NewRequest(http.MethodGet, "https://m.example/v2/x/manifests/1", nil)
	to := httptest.NewRequest(http.MethodGet, "https://m.example/v2/x/manifests/2", nil)
	to = to.WithContext(candidateCtx(2))
	r := &gwTargetResolver{gen: 2}
	if err := applyRedirectPolicy(to, []*http.Request{from}, false, r); err != nil {
		t.Fatalf("同 Origin + 同 Endpoint 快照应放行: %v", err)
	}
	if r.calls != 1 {
		t.Fatalf("应恰好 ResolveTarget 一次，calls=%d", r.calls)
	}

	to2 := httptest.NewRequest(http.MethodGet, "https://m.example/v2/x/manifests/3", nil)
	to2 = to2.WithContext(candidateCtx(2))
	r2 := &gwTargetResolver{gen: 3}
	if err := applyRedirectPolicy(to2, []*http.Request{from}, false, r2); !errors.Is(err, v2auth.ErrPolicyMissing) {
		t.Fatalf("Endpoint 代次漂移必须拒绝，得到 %v", err)
	}
}

func TestR01_OfficialCrossOriginRedirectDeniedWithoutTrust(t *testing.T) {
	from := httptest.NewRequest(http.MethodGet, "https://registry-1.docker.io/v2/x/blobs/1", nil)
	to := httptest.NewRequest(http.MethodGet, "https://cdn.example/blob?sig=1", nil)
	p := v2auth.PolicySnapshot{
		SourceID: 0, LogicalHost: "registry-1.docker.io", Official: true, CredGen: 1, CredGenKnown: true,
		Realms: []string{"https://auth.example"},
	}
	ctx := withOfficialIdentity(context.Background(), "registry-1.docker.io", "https://registry-1.docker.io")
	ctx = withInitialHopStateForTest(ctx, p)
	ctx = v2auth.WithInitialOfficialSnapshot(ctx, p)
	to = to.WithContext(ctx)
	err := applyRedirectPolicy(to, []*http.Request{from}, false, nil)
	if !errors.Is(err, v2auth.ErrPolicyMissing) || !errors.Is(err, ErrRedirectTargetUntrusted) {
		t.Fatalf("无 allowlist 条目时官方跨 Origin 必须失败关闭，得到 %v", err)
	}
}

func TestRegistryAuthTransportHopStateNoReauthSkipsTokenFetch(t *testing.T) {
	var baseCalls int
	base := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		baseCalls++
		if got := req.Header.Get("Authorization"); got != "" {
			t.Fatalf("hop-state no-reauth 必须清除 Authorization，得到 %q", got)
		}
		if got := req.Header.Get("Cookie"); got != "" {
			t.Fatalf("hop-state no-reauth 必须清除 Cookie，得到 %q", got)
		}
		return authResponse(http.StatusUnauthorized, "", map[string]string{
			"WWW-Authenticate": `Bearer realm="https://auth.example/token",service="registry"`,
		}), nil
	})
	tr := &registryAuthTransport{base: base, tokens: newTokenCache(), neg: newNegCache()}
	req := httptest.NewRequest(http.MethodGet, "https://cdn.example/blob", nil)
	req.Header.Set("Authorization", "Bearer SECRET-TOKEN")
	req.Header.Set("Cookie", "session=SECRET-COOKIE")
	st := v2auth.NewRedirectHopState(v2auth.RedirectStageRedirect, 1, v2auth.RedirectTargetCDN).
		WithNoReauth().WithCleared().WithBasis(v2auth.RedirectBasisLegacyCDN)
	ctx := v2auth.WithRedirectHopState(v2auth.WithRegistry(context.Background()), st)
	req = req.WithContext(ctx)

	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no-reauth 应直接透传 401，得到 %d", resp.StatusCode)
	}
	if baseCalls != 1 {
		t.Fatalf("hop-state no-reauth 不得重试或取 Token，baseCalls=%d", baseCalls)
	}
	tr.tokens.mu.Lock()
	tokenEntries := len(tr.tokens.m)
	tr.tokens.mu.Unlock()
	if tokenEntries != 0 {
		t.Fatalf("no-reauth 不得写入 Token 缓存，entries=%d", tokenEntries)
	}
}

func TestR02_NoReauthSkipsTokenFetch(t *testing.T) {
	var baseCalls int
	base := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		baseCalls++
		return authResponse(http.StatusUnauthorized, "", map[string]string{
			"WWW-Authenticate": `Bearer realm="https://auth.example/token",service="registry"`,
		}), nil
	})
	tr := &registryAuthTransport{base: base, tokens: newTokenCache(), neg: newNegCache()}
	req := httptest.NewRequest(http.MethodGet, "https://cdn.example/blob", nil)
	ctx := withInitialHopStateForTest(context.Background(), v2auth.PolicySnapshot{
		SourceID: 0, LogicalHost: "docker.io", Official: true, CredGen: 1, CredGenKnown: true,
		Realms: []string{"https://auth.example"},
	})
	st := v2auth.NewRedirectHopState(v2auth.RedirectStageRedirect, 1, v2auth.RedirectTargetCDN).
		WithNoReauth().
		WithCleared().
		WithBasis(v2auth.RedirectBasisLegacyCDN)
	req = req.WithContext(v2auth.WithRedirectHopState(v2auth.WithRegistry(ctx), st))
	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no-reauth 应直接透传 401，得到 %d", resp.StatusCode)
	}
	if baseCalls != 1 {
		t.Fatalf("no-reauth 不得重试或取 Token，baseCalls=%d", baseCalls)
	}
}
