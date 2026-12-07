package gateway

import (
	"context"
	"net/http"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// withInitialHopStateForTest 给旧测试夹具补上生产 withRegistryPolicy 会写的
// Initial 逐跳状态；不改 v2auth.WithPolicy 的生产语义（缺状态必须 fail closed）。
func withInitialHopStateForTest(ctx context.Context, p v2auth.PolicySnapshot) context.Context {
	ctx = v2auth.WithPolicy(ctx, p)
	hop := v2auth.NewRedirectHopState(v2auth.RedirectStageInitial, 0, v2auth.RedirectTargetUnknown).
		WithPolicy(p).
		WithSnapshot(p)
	return v2auth.WithRedirectHopState(ctx, hop)
}

func gw05Request(t *testing.T, ctx context.Context) *http.Request {
	t.Helper()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://registry.test/v2/", nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func gw05FailClosed(t *testing.T, resp *http.Response) {
	t.Helper()
	if resp == nil {
		t.Fatal("fail closed 必须返回响应")
	}
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("缺逐跳状态必须 503，实际 %d", resp.StatusCode)
	}
	if got := resp.Header.Get("X-ML-Auth-Error"); got != "auth_policy_missing" {
		t.Fatalf("错误码不对: %q", got)
	}
}

// GW-05：只有 WithRegistry + WithPolicy 而无逐跳状态时不得取 Token。
func TestGW05_MissingHopStateFailsClosed(t *testing.T) {
	up := &privUpstream{basicUser: "robot", basicPass: "p"}
	view := CredentialView{Host: "x", Generation: 1, HasCredential: true,
		Username: "robot", Password: "p", Mode: "basic"}
	f := newPrivFixture(t, up, view, true, true)
	tr := f.gw.cli.Transport.(*registryAuthTransport)
	p, err := (privPolicy{gen: 1}).Resolve(context.Background(), 0, f.host)
	if err != nil {
		t.Fatal(err)
	}
	ctx := v2auth.WithPolicy(v2auth.WithRegistry(context.Background()), p)
	resp, err := tr.RoundTrip(gw05Request(t, ctx))
	if err != nil {
		t.Fatal(err)
	}
	gw05FailClosed(t, resp)
	if up.lastAuthRead() != "" || up.tokenAuthRead() != "" {
		t.Fatal("缺逐跳状态时不得向任何上游发送凭据")
	}
}

// GW-05：Initial 状态缺 Policy/Snapshot 时，即使旧 WithPolicy 有策略也必须拒绝。
func TestGW05_InitialWithoutPolicyFailsClosed(t *testing.T) {
	up := &privUpstream{basicUser: "robot", basicPass: "p"}
	view := CredentialView{Host: "x", Generation: 1, HasCredential: true,
		Username: "robot", Password: "p", Mode: "basic"}
	f := newPrivFixture(t, up, view, true, true)
	tr := f.gw.cli.Transport.(*registryAuthTransport)
	p, err := (privPolicy{gen: 1}).Resolve(context.Background(), 0, f.host)
	if err != nil {
		t.Fatal(err)
	}
	ctx := v2auth.WithPolicy(v2auth.WithRegistry(context.Background()), p)
	hop := v2auth.NewRedirectHopState(v2auth.RedirectStageInitial, 0, v2auth.RedirectTargetUnknown)
	ctx = v2auth.WithRedirectHopState(ctx, hop)
	resp, err := tr.RoundTrip(gw05Request(t, ctx))
	if err != nil {
		t.Fatal(err)
	}
	gw05FailClosed(t, resp)
}
