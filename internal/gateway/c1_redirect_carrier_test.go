package gateway

import (
	"context"
	"net/url"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
	"github.com/zggnh12345/mirror-lens/internal/v2auth/v2authtest"
)

// C1：官方起点必须同时挂载不可变身份、官方 Origin 与初始官方快照；
// 这些载体不得改变既有认证结果。
func TestC1OfficialCarriers(t *testing.T) {
	g := &Gateway{policies: v2authtest.New(nil, true)}
	plan := &adapter.Plan{
		Registry:        true,
		LogicalHost:     "registry.k8s.io",
		Upstream:        &url.URL{Scheme: "https", Host: "registry.k8s.io"},
		LogicalUpstream: &url.URL{Scheme: "https", Host: "registry.k8s.io"},
	}
	ctx, err := g.withRegistryPolicy(context.Background(), plan, 0, "registry.k8s.io", "registry.k8s.io", nil)
	if err != nil {
		t.Fatalf("官方策略解析失败: %v", err)
	}
	id := v2auth.IdentityFromContext(ctx)
	if !id.Valid() || !id.Official() || id.SourceID() != 0 {
		t.Fatalf("官方身份不完整: %+v", id)
	}
	if got := id.OfficialOrigin().Origin(); got != "https://registry.k8s.io:443" {
		t.Fatalf("官方 Origin=%q", got)
	}
	if !v2auth.IsRegistryRequest(ctx) {
		t.Fatal("C1 必须显式写入 Registry 标记，不能依赖 WithPolicy 副作用")
	}
	rid := v2auth.RegistryRequestIdentityFromContext(ctx)
	if !rid.Valid() || rid.SourceID() != 0 || rid.LogicalHost() != "registry.k8s.io" || rid.OfficialOrigin() == "" {
		t.Fatalf("官方权威身份不完整: %+v valid=%v", rid, rid.Valid())
	}
	p, ok := v2auth.PolicyFromContext(ctx)
	if !ok || !p.Official || p.CredentialTargetHost != "registry.k8s.io" {
		t.Fatalf("策略载体不完整: %+v ok=%v", p, ok)
	}
	snap, ok := v2auth.InitialOfficialSnapshot(ctx)
	if !ok || snap.LogicalHost != "registry.k8s.io" || !snap.Official {
		t.Fatalf("初始官方快照缺失: %+v ok=%v", snap, ok)
	}
	hop, ok := v2auth.RedirectHopStateFromContext(ctx)
	if !ok || hop.Stage() != v2auth.RedirectStageInitial || hop.Hop() != 0 {
		t.Fatalf("起点逐跳状态不正确: %+v ok=%v", hop, ok)
	}
}

// C1：候选起点不得写入官方初始快照；身份仍绑定 source_id。
func TestC1CandidateCarriers(t *testing.T) {
	g := &Gateway{policies: v2authtest.New(nil, true)}
	target := &url.URL{Scheme: "https", Host: "mirror.example"}
	plan := &adapter.Plan{
		Registry:    true,
		LogicalHost: "docker.io",
		Upstream:    &url.URL{Scheme: "https", Host: "docker.io"},
	}
	ctx, err := g.withRegistryPolicy(context.Background(), plan, 7, "docker.io", "authoritative.example", target)
	if err != nil {
		t.Fatalf("候选策略解析失败: %v", err)
	}
	id := v2auth.IdentityFromContext(ctx)
	if !id.Valid() || id.Official() || id.SourceID() != 7 {
		t.Fatalf("候选身份不正确: %+v", id)
	}
	if id.Host() != "docker.io" {
		t.Fatalf("候选身份必须使用逐跳 policyHost，实际 %q", id.Host())
	}
	rid := v2auth.RegistryRequestIdentityFromContext(ctx)
	if !rid.Valid() || rid.SourceID() != 7 || rid.LogicalHost() != "authoritative.example" {
		t.Fatalf("候选权威身份必须来自 identityHost，实际 %+v valid=%v", rid, rid.Valid())
	}
	if rid.LogicalHost() == id.Host() {
		t.Fatal("权威 identityHost 与逐跳 policyHost 必须分离")
	}
	if _, ok := v2auth.InitialOfficialSnapshot(ctx); ok {
		t.Fatal("候选起点不得写入官方初始快照")
	}
}

// C1：官方身份必须有起点 Origin，缺失时 fail closed。
func TestC1OfficialWithoutOriginFailsClosed(t *testing.T) {
	g := &Gateway{policies: v2authtest.New(nil, true)}
	plan := &adapter.Plan{Registry: true, LogicalHost: "registry.k8s.io"}
	if _, err := g.withRegistryPolicy(context.Background(), plan, 0, "registry.k8s.io", "registry.k8s.io", nil); err == nil {
		t.Fatal("官方身份缺少 Origin 必须失败关闭")
	}
}

// C1：官方 Origin 只能来自 plan.LogicalUpstream，禁止从会被供数镜像
// 改写的 plan.Upstream 或逐跳 target 回退。
func TestC1OfficialUpstreamAloneFailsClosed(t *testing.T) {
	g := &Gateway{policies: v2authtest.New(nil, true)}
	for name, plan := range map[string]*adapter.Plan{
		"only-upstream": {Registry: true, LogicalHost: "registry.k8s.io", Upstream: &url.URL{Scheme: "https", Host: "registry.k8s.io"}},
		"no-origin":     {Registry: true, LogicalHost: "registry.k8s.io"},
	} {
		t.Run(name, func(t *testing.T) {
			target := &url.URL{Scheme: "https", Host: "mirror.evil.example"}
			if _, err := g.withRegistryPolicy(context.Background(), plan, 0, "registry.k8s.io", "registry.k8s.io", target); err == nil {
				t.Fatal("缺少 LogicalUpstream 时必须失败关闭，不能从 Upstream/target 回退")
			}
		})
	}
}

// C1：registry plan 必须显式给出 identityHost，不能从 policyHost 静默回退。
func TestC1RegistryPlanRequiresIdentityHost(t *testing.T) {
	g := &Gateway{policies: v2authtest.New(nil, true)}
	plan := &adapter.Plan{Registry: true, LogicalHost: "registry.k8s.io", LogicalUpstream: &url.URL{Scheme: "https", Host: "registry.k8s.io"}}
	if _, err := g.withRegistryPolicy(context.Background(), plan, 0, "registry.k8s.io", "", nil); err == nil {
		t.Fatal("缺少显式 identityHost 必须失败关闭")
	}
}
