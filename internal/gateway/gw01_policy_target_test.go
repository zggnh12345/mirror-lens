package gateway

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
	"github.com/zggnh12345/mirror-lens/internal/v2auth/v2authtest"
)

type countingTargetPolicy struct {
	base     *v2authtest.Policy
	resolves int
	targets  int
	failTgt  bool
}

func (p *countingTargetPolicy) Resolve(ctx context.Context, sourceID int64, host string) (v2auth.PolicySnapshot, error) {
	p.resolves++
	return p.base.Resolve(ctx, sourceID, host)
}

func (p *countingTargetPolicy) ResolveTarget(ctx context.Context, sourceID int64, host string, target *url.URL) (v2auth.PolicySnapshot, error) {
	p.targets++
	if p.failTgt {
		return v2auth.PolicySnapshot{}, errors.New("boom")
	}
	return p.base.ResolveTarget(ctx, sourceID, host, target)
}

type resolveOnlyPolicy struct{ base *v2authtest.Policy }

func (p *resolveOnlyPolicy) Resolve(ctx context.Context, sourceID int64, host string) (v2auth.PolicySnapshot, error) {
	return p.base.Resolve(ctx, sourceID, host)
}

func gwPlan() *adapter.Plan {
	return &adapter.Plan{Registry: true, LogicalHost: "docker.io", Upstream: &url.URL{Scheme: "https", Host: "docker.io"}, LogicalUpstream: &url.URL{Scheme: "https", Host: "docker.io"}}
}

func TestGW01_CandidateKnownTargetSkipsNodeResolve(t *testing.T) {
	pol := &countingTargetPolicy{base: v2authtest.New(nil, true)}
	g := &Gateway{policies: pol}
	target := &url.URL{Scheme: "https", Host: "m.example"}
	ctx, err := g.withRegistryPolicy(context.Background(), gwPlan(), 9, "docker.io", "docker.io", target)
	if err != nil {
		t.Fatal(err)
	}
	if pol.resolves != 0 || pol.targets != 1 {
		t.Fatalf("candidate 必须 target-first: resolves=%d targets=%d", pol.resolves, pol.targets)
	}
	p, ok := v2auth.PolicyFromContext(ctx)
	if !ok || p.SourceOrigin.Origin() != "https://m.example:443" {
		t.Fatalf("快照未绑定 target: %+v", p)
	}
}

func TestGW01_CandidateMissingTargetFailsClosed(t *testing.T) {
	pol := &countingTargetPolicy{base: v2authtest.New(nil, true)}
	g := &Gateway{policies: pol}
	_, err := g.withRegistryPolicy(context.Background(), gwPlan(), 9, "docker.io", "docker.io", nil)
	if !errors.Is(err, v2auth.ErrPolicyMissing) || !strings.Contains(err.Error(), "policy_endpoint_resolution_required") {
		t.Fatalf("缺少 target 必须 fail closed，得到 %v", err)
	}
	if pol.resolves != 0 || pol.targets != 0 {
		t.Fatalf("不得回退 Node Resolve: resolves=%d targets=%d", pol.resolves, pol.targets)
	}
}

func TestGW01_ResolverWithoutTargetCapabilityFailsClosed(t *testing.T) {
	g := &Gateway{policies: &resolveOnlyPolicy{base: v2authtest.New(nil, true)}}
	_, err := g.withRegistryPolicy(context.Background(), gwPlan(), 9, "docker.io", "docker.io", &url.URL{Scheme: "https", Host: "m.example"})
	if !errors.Is(err, v2auth.ErrPolicyMissing) || !strings.Contains(err.Error(), "policy_endpoint_resolution_required") {
		t.Fatalf("无 Endpoint 能力必须 fail closed，得到 %v", err)
	}
}

func TestGW01_CanceledContextSkipsResolution(t *testing.T) {
	pol := &countingTargetPolicy{base: v2authtest.New(nil, true)}
	g := &Gateway{policies: pol}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	before := policyMissingTotal(t)
	_, err := g.withRegistryPolicy(ctx, gwPlan(), 9, "docker.io", "docker.io", &url.URL{Scheme: "https", Host: "m.example"})
	if !errors.Is(err, context.Canceled) || errors.Is(err, v2auth.ErrPolicyMissing) {
		t.Fatalf("取消必须原样返回，得到 %v", err)
	}
	if got := policyMissingTotal(t) - before; got != 0 {
		t.Fatalf("预取消不得增加策略缺失计数，增量 %d", got)
	}
	if pol.resolves != 0 || pol.targets != 0 {
		t.Fatalf("取消后不应解析: %d/%d", pol.resolves, pol.targets)
	}
}

func TestGW01_OfficialNilTargetStillUsesResolve(t *testing.T) {
	pol := &countingTargetPolicy{base: v2authtest.New(nil, true)}
	g := &Gateway{policies: pol}
	ctx, err := g.withRegistryPolicy(context.Background(), gwPlan(), 0, "docker.io", "docker.io", nil)
	if err != nil {
		t.Fatal(err)
	}
	if pol.resolves != 1 || pol.targets != 0 {
		t.Fatalf("官方路径应保持 Resolve: %d/%d", pol.resolves, pol.targets)
	}
	p, _ := v2auth.PolicyFromContext(ctx)
	if !p.Official {
		t.Fatalf("官方身份缺失: %+v", p)
	}
}
