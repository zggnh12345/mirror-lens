package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/metrics"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
	"github.com/zggnh12345/mirror-lens/internal/v2auth/v2authtest"
)

type scriptedTargetPolicy struct {
	base       *v2authtest.Policy
	resolves   int
	targets    int
	resolveErr error
	targetErr  error
	onResolve  func()
}

func (p *scriptedTargetPolicy) Resolve(ctx context.Context, sourceID int64, host string) (v2auth.PolicySnapshot, error) {
	p.resolves++
	if p.resolveErr != nil {
		return v2auth.PolicySnapshot{}, p.resolveErr
	}
	snap, err := p.base.Resolve(ctx, sourceID, host)
	if err != nil {
		return snap, err
	}
	if p.onResolve != nil {
		p.onResolve()
	}
	return snap, nil
}

func (p *scriptedTargetPolicy) ResolveTarget(ctx context.Context, sourceID int64, host string, target *url.URL) (v2auth.PolicySnapshot, error) {
	p.targets++
	if p.targetErr != nil {
		return v2auth.PolicySnapshot{}, p.targetErr
	}
	return p.base.ResolveTarget(ctx, sourceID, host, target)
}

func policyMissingTotal(t *testing.T) uint64 {
	t.Helper()
	w := httptest.NewRecorder()
	metrics.New().Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	const key = "mirrorlens_auth_policy_missing_total "
	for _, line := range strings.Split(w.Body.String(), "\n") {
		if strings.HasPrefix(line, key) {
			n, err := strconv.ParseUint(strings.TrimSpace(strings.TrimPrefix(line, key)), 10, 64)
			if err != nil {
				t.Fatalf("解析 auth_policy_missing_total 失败: %v", err)
			}
			return n
		}
	}
	t.Fatalf("指标输出缺少 auth_policy_missing_total")
	return 0
}

type cancelCase struct {
	name     string
	err      error
	sentinel error
}

func cancelCases() []cancelCase {
	return []cancelCase{
		{name: "Canceled", err: context.Canceled, sentinel: context.Canceled},
		{name: "DeadlineExceeded", err: context.DeadlineExceeded, sentinel: context.DeadlineExceeded},
		{name: "WrappedCanceled", err: fmt.Errorf("resolver: %w", context.Canceled), sentinel: context.Canceled},
		{name: "WrappedDeadlineExceeded", err: fmt.Errorf("resolver: %w", context.DeadlineExceeded), sentinel: context.DeadlineExceeded},
	}
}

func assertCancellationPreserved(t *testing.T, ctx context.Context, err, injected, sentinel error) {
	t.Helper()
	if ctx != nil {
		t.Fatalf("取消时不应写入策略快照: %+v", ctx)
	}
	if err != injected {
		t.Fatalf("必须原样返回注入错误，得到 %v", err)
	}
	if !errors.Is(err, sentinel) {
		t.Fatalf("errors.Is(%v) 未命中 %v", err, sentinel)
	}
	if errors.Is(err, v2auth.ErrPolicyMissing) {
		t.Fatalf("取消不得包装为 ErrPolicyMissing: %v", err)
	}
}

func TestGW01_OfficialResolveCancellationPreserved(t *testing.T) {
	for _, tc := range cancelCases() {
		t.Run(tc.name, func(t *testing.T) {
			pol := &scriptedTargetPolicy{base: v2authtest.New(nil, true), resolveErr: tc.err}
			g := &Gateway{policies: pol}
			before := policyMissingTotal(t)
			ctx, err := g.withRegistryPolicy(context.Background(), gwPlan(), 0, "docker.io", "docker.io", nil)
			assertCancellationPreserved(t, ctx, err, tc.err, tc.sentinel)
			if got := policyMissingTotal(t) - before; got != 0 {
				t.Fatalf("取消不得增加策略缺失计数，增量 %d", got)
			}
			if pol.resolves != 1 || pol.targets != 0 {
				t.Fatalf("官方 Resolve 取消调用次数异常: resolves=%d targets=%d", pol.resolves, pol.targets)
			}
		})
	}
}

func TestGW01_OfficialTargetCancellationPreserved(t *testing.T) {
	for _, tc := range cancelCases() {
		t.Run(tc.name, func(t *testing.T) {
			pol := &scriptedTargetPolicy{base: v2authtest.New(nil, true), targetErr: tc.err}
			g := &Gateway{policies: pol}
			before := policyMissingTotal(t)
			target := &url.URL{Scheme: "https", Host: "m.example"}
			ctx, err := g.withRegistryPolicy(context.Background(), gwPlan(), 0, "docker.io", "docker.io", target)
			assertCancellationPreserved(t, ctx, err, tc.err, tc.sentinel)
			if got := policyMissingTotal(t) - before; got != 0 {
				t.Fatalf("取消不得增加策略缺失计数，增量 %d", got)
			}
			if pol.resolves != 1 || pol.targets != 1 {
				t.Fatalf("官方 Target 取消调用次数异常: resolves=%d targets=%d", pol.resolves, pol.targets)
			}
		})
	}
}

func TestGW01_CandidateTargetCancellationPreserved(t *testing.T) {
	for _, tc := range cancelCases() {
		t.Run(tc.name, func(t *testing.T) {
			pol := &scriptedTargetPolicy{base: v2authtest.New(nil, true), targetErr: tc.err}
			g := &Gateway{policies: pol}
			before := policyMissingTotal(t)
			target := &url.URL{Scheme: "https", Host: "m.example"}
			ctx, err := g.withRegistryPolicy(context.Background(), gwPlan(), 9, "docker.io", "docker.io", target)
			assertCancellationPreserved(t, ctx, err, tc.err, tc.sentinel)
			if got := policyMissingTotal(t) - before; got != 0 {
				t.Fatalf("取消不得增加策略缺失计数，增量 %d", got)
			}
			if pol.resolves != 0 || pol.targets != 1 {
				t.Fatalf("候选必须 target-first，得到 resolves=%d targets=%d", pol.resolves, pol.targets)
			}
		})
	}
}

func TestGW01_OfficialCanceledAfterResolveSkipsTarget(t *testing.T) {
	pol := &scriptedTargetPolicy{base: v2authtest.New(nil, true)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pol.onResolve = cancel
	g := &Gateway{policies: pol}
	before := policyMissingTotal(t)
	out, err := g.withRegistryPolicy(ctx, gwPlan(), 0, "docker.io", "docker.io", &url.URL{Scheme: "https", Host: "m.example"})
	if out != nil || !errors.Is(err, context.Canceled) || errors.Is(err, v2auth.ErrPolicyMissing) {
		t.Fatalf("两阶段之间取消必须原样返回，得到 ctx=%v err=%v", out, err)
	}
	if pol.targets != 0 {
		t.Fatalf("Resolve 后已取消不得调用 Target，实际 %d", pol.targets)
	}
	if got := policyMissingTotal(t) - before; got != 0 {
		t.Fatalf("阶段间取消不得增加策略缺失计数，增量 %d", got)
	}
}

func TestGW01_NonCancellationErrorsRemainPolicyMissing(t *testing.T) {
	boom := errors.New("boom")
	cases := []struct {
		name     string
		sourceID int64
		target   *url.URL
		resErr   error
		tgtErr   error
		resolves int
		targets  int
	}{
		{name: "OfficialResolve", sourceID: 0, resErr: boom, resolves: 1, targets: 0},
		{name: "OfficialTarget", sourceID: 0, target: &url.URL{Scheme: "https", Host: "m.example"}, tgtErr: boom, resolves: 1, targets: 1},
		{name: "CandidateTarget", sourceID: 9, target: &url.URL{Scheme: "https", Host: "m.example"}, tgtErr: boom, resolves: 0, targets: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pol := &scriptedTargetPolicy{base: v2authtest.New(nil, true), resolveErr: tc.resErr, targetErr: tc.tgtErr}
			g := &Gateway{policies: pol}
			before := policyMissingTotal(t)
			ctx, err := g.withRegistryPolicy(context.Background(), gwPlan(), tc.sourceID, "docker.io", "docker.io", tc.target)
			if ctx != nil || !errors.Is(err, v2auth.ErrPolicyMissing) {
				t.Fatalf("普通错误仍须 fail closed 为 PolicyMissing，得到 ctx=%v err=%v", ctx, err)
			}
			if got := policyMissingTotal(t) - before; got != 1 {
				t.Fatalf("普通错误必须计数一次，增量 %d", got)
			}
			if pol.resolves != tc.resolves || pol.targets != tc.targets {
				t.Fatalf("调用次数异常: resolves=%d targets=%d", pol.resolves, pol.targets)
			}
		})
	}
}
