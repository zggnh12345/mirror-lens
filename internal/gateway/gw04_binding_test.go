package gateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/endpoint"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

func gw04Policy(t *testing.T) v2auth.PolicySnapshot {
	t.Helper()
	src, err := endpoint.Parse("https://m.example")
	if err != nil {
		t.Fatal(err)
	}
	return v2auth.PolicySnapshot{
		SourceID: 1, LogicalHost: "quay.io", EndpointID: 5, EndpointGen: 2,
		PolicyGen: 1, CredGen: 1, CredGenKnown: true, SourceOrigin: src,
		Realms: []string{"https://old.example/token"},
	}
}

func gw04Ctx(t *testing.T, p v2auth.PolicySnapshot) (context.Context, *http.Request, *http.Request) {
	t.Helper()
	id, err := v2auth.NewCandidateIdentity(1, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	rid, err := v2auth.NewRegistryRequestIdentity(1, "quay.io", "")
	if err != nil {
		t.Fatal(err)
	}
	ctx := withInitialHopStateForTest(v2auth.WithIdentity(context.Background(), id), p)
	ctx = v2auth.WithRegistryRequestIdentity(ctx, rid)
	ctx = withInitialRedirectHop(ctx, p)
	prev := httptest.NewRequest(http.MethodGet, "https://m.example/v2/x/manifests/1", nil)
	req := httptest.NewRequest(http.MethodGet, "https://m.example/v2/x/manifests/2", nil).WithContext(ctx)
	return ctx, prev, req
}

func TestGW04_RedirectBindsTargetEndpointIdentityAndPlainHTTP(t *testing.T) {
	t.Run("PolicyGen_drift", func(t *testing.T) {
		p := gw04Policy(t)
		_, prev, req := gw04Ctx(t, p)
		r := &gwTargetResolver{gen: 2, policyGen: 2}
		if err := applyRedirectPolicy(req, []*http.Request{prev}, false, r); !errors.Is(err, v2auth.ErrPolicyMissing) {
			t.Fatalf("PolicyGen 漂移必须拒绝，得到 %v", err)
		}
	})

	t.Run("AllowPlainHTTP_drift", func(t *testing.T) {
		p := gw04Policy(t)
		_, prev, req := gw04Ctx(t, p)
		r := &gwTargetResolver{gen: 2, allowPlain: true}
		if err := applyRedirectPolicy(req, []*http.Request{prev}, false, r); !errors.Is(err, v2auth.ErrPolicyMissing) {
			t.Fatalf("AllowPlainHTTP 漂移必须拒绝，得到 %v", err)
		}
	})

	t.Run("SourceOrigin_drift", func(t *testing.T) {
		p := gw04Policy(t)
		old, err := endpoint.Parse("https://old.example")
		if err != nil {
			t.Fatal(err)
		}
		p.SourceOrigin = old
		_, prev, req := gw04Ctx(t, p)
		r := &gwTargetResolver{gen: 2}
		if err := applyRedirectPolicy(req, []*http.Request{prev}, false, r); !errors.Is(err, v2auth.ErrPolicyMissing) {
			t.Fatalf("SourceOrigin 漂移必须拒绝，得到 %v", err)
		}
	})

	t.Run("EndpointID_drift", func(t *testing.T) {
		p := gw04Policy(t)
		_, prev, req := gw04Ctx(t, p)
		r := &gwTargetResolver{gen: 2, classifyID: 6}
		if err := applyRedirectPolicy(req, []*http.Request{prev}, false, r); !errors.Is(err, v2auth.ErrPolicyMissing) {
			t.Fatalf("分类与解析的 EndpointID 不一致必须拒绝，得到 %v", err)
		}
	})

	t.Run("NextHopUsesTargetSnapshot", func(t *testing.T) {
		p := gw04Policy(t)
		_, prev, req := gw04Ctx(t, p)
		r := &gwTargetResolver{gen: 2, realms: []string{"https://target.example/token"}}
		if err := applyRedirectPolicy(req, []*http.Request{prev}, false, r); err != nil {
			t.Fatalf("同 Endpoint 稳定快照应放行: %v", err)
		}
		st, ok := v2auth.RedirectHopStateFromContext(req.Context())
		if !ok || st.Class() != v2auth.RedirectTargetCandidate {
			t.Fatalf("必须写入 candidate 跳状态，得到 %+v ok=%v", st, ok)
		}
		snap, has := st.Policy()
		if !has {
			t.Fatal("下一跳必须带目标快照")
		}
		if snap.EndpointID != 5 || snap.EndpointGen != 2 || snap.PolicyGen != 1 || snap.CredGen != 1 ||
			snap.AllowPlainHTTP || snap.SourceOrigin.Origin() != "https://m.example:443" {
			t.Fatalf("下一跳快照未绑定目标身份/明文授权: %+v", snap)
		}
		if len(snap.Realms) != 1 || snap.Realms[0] != "https://target.example/token" {
			t.Fatalf("下一跳必须使用目标 Realm，不得残留旧策略: %+v", snap.Realms)
		}
		p2, ok := v2auth.PolicyFromContext(req.Context())
		if !ok || p2.SourceOrigin.Origin() != "https://m.example:443" {
			t.Fatalf("PolicyFromContext 必须读回目标快照，得到 %+v ok=%v", p2, ok)
		}
	})
}
