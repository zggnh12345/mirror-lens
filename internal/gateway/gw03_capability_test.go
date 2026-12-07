package gateway

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/v2auth"
	"github.com/zggnh12345/mirror-lens/internal/v2auth/v2authtest"
)

// countingResolveOnly 故意不实现 TargetPolicyResolver，用于证明能力缺失时
// HTTPS 候选也 fail closed（GW-03）。
type countingResolveOnly struct {
	base     *v2authtest.Policy
	resolves int
	targets  int
}

func (p *countingResolveOnly) Resolve(ctx context.Context, sourceID int64, host string) (v2auth.PolicySnapshot, error) {
	p.resolves++
	return p.base.Resolve(ctx, sourceID, host)
}

func TestGW03_CandidateHTTPSResolverCapabilityFailsClosed(t *testing.T) {
	pol := &countingResolveOnly{base: v2authtest.New(nil, true)}
	g := &Gateway{policies: pol}
	_, err := g.withRegistryPolicy(context.Background(), gwPlan(), 9, "docker.io", "docker.io",
		&url.URL{Scheme: "https", Host: "m.example"})
	if !errors.Is(err, v2auth.ErrPolicyMissing) || !strings.Contains(err.Error(), "policy_endpoint_resolution_required") {
		t.Fatalf("HTTPS 候选缺少 Endpoint 能力必须 fail closed，得到 %v", err)
	}
	if pol.resolves != 0 || pol.targets != 0 {
		t.Fatalf("不得回退 Node Resolve: resolves=%d targets=%d", pol.resolves, pol.targets)
	}
}
