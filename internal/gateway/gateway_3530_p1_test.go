package gateway

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// TestR02P1NoInventedFallback 钉死 §8-R02：对真实 ParsePath/PlanParsed 产物，
// 目标列表只包含请求开始时已规划的目标（官方 + 已持久化候选 + 显式 fallback），
// 断言零虚构目标；用失败传输记录真实拨号数，确保不因为局部故障多打一个没规划的地址。
func TestR02P1NoInventedFallback(t *testing.T) {
	g, _, _, _, tok := newConsensusFixture(t)
	digest := "sha256:" + strings.Repeat("a", 64)
	cases := []struct {
		name         string
		path         string
		wantFallback []string
	}{
		{"blob", "/v2/library/alpine/blobs/" + digest, nil},
		{"library", "/v2/library/alpine/manifests/latest", nil},
		{"custom", "/v2/acme/widget/manifests/latest", nil},
		{"private", "/v2/quay.io/acme/widget/manifests/latest", nil},
		{"no-fallback-ghcr", "/v2/ghcr.io/acme/widget/manifests/latest", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, plan := stagePlan(t, g, tok, tc.path)

			var gotFB []string
			for _, f := range plan.Fallbacks {
				gotFB = append(gotFB, f.URL.Host)
			}
			if strings.Join(gotFB, ",") != strings.Join(tc.wantFallback, ",") {
				t.Fatalf("fallback=%v，期望 %v（零虚构）", gotFB, tc.wantFallback)
			}

			targets := g.targets(plan, nil)
			planned := map[string]bool{}
			if plan.Upstream != nil {
				planned[plan.Upstream.Host] = true
			}
			if plan.LogicalUpstream != nil {
				planned[plan.LogicalUpstream.Host] = true
			}
			for _, f := range plan.Fallbacks {
				planned[f.URL.Host] = true
			}
			// 已持久化候选源是请求开始时已规划的目标，经 Rewrite 得到实际地址。
			for _, c := range g.sched.Candidates(plan.Sched()) {
				if u, ok := g.sched.Rewrite(plan.Sched(), plan.LogicalUpstream, c); ok && u != nil {
					planned[u.Host] = true
				}
			}
			for _, target := range targets {
				if !planned[target.u.Host] {
					t.Fatalf("虚构目标 %s 进入目标链: targets=%v", target.u.Host, targets)
				}
			}

			var dials atomic.Int32
			var dialed []string
			g.cli.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				dials.Add(1)
				dialed = append(dialed, r.URL.Host)
				return nil, fmt.Errorf("dial tcp %s: connection refused", r.URL.Host)
			})
			resp, _, _, err := g.upstreamRequestFrom(context.Background(), plan, nil, nil)
			if resp != nil {
				_ = resp.Body.Close()
			}
			if err == nil {
				t.Fatal("全目标失败应返回错误")
			}
			n := int(dials.Load())
			if n == 0 || n > len(targets) {
				t.Fatalf("实际拨号 %d 次，计划目标 %d 个（不得零/超额拨号）", n, len(targets))
			}
			for _, host := range dialed {
				if !planned[host] {
					t.Fatalf("拨号了未规划地址 %s（虚拟 fallback）: dialed=%v", host, dialed)
				}
			}
		})
	}
}

// TestR21P1Headers 钉死 §8-R21：本跳 redirect deny 走已规划后继；429 不把
// 本跳旧头带给后继；真 policy missing 零新增目标；旧 401/403 语义不变。
func TestR21P1Headers(t *testing.T) {
	manifestPath := "/v2/library/alpine/manifests/latest"

	t.Run("redirect deny relays to planned successor", func(t *testing.T) {
		g, _, _, _, tok := newConsensusFixture(t)
		_, plan := stagePlan(t, g, tok, manifestPath)
		targets := g.targets(plan, nil)
		if len(targets) < 2 || targets[0].c == nil {
			t.Fatalf("夹具应有候选+官方两级目标: %v", targets)
		}
		redirectDeny := fmt.Errorf("%w: %w: cdn.example", v2auth.ErrPolicyMissing, ErrRedirectTargetUntrusted)
		action, _, _, err := g.settleTarget(context.Background(), plan, targets[0], time.Now(), nil, false, 0, redirectDeny, relaySequential)
		if err == nil || action != settleNext {
			t.Fatalf("redirect deny 应接力到已规划后继: action=%v err=%v", action, err)
		}
		action, _, _, err = g.settleTarget(context.Background(), plan, targets[1], time.Now(), nil, false, http.StatusOK, nil, relaySequential)
		if err != nil || action != settleDone {
			t.Fatalf("后继成功应结束链: action=%v err=%v", action, err)
		}
	})

	t.Run("429 from first hop carries no stale headers", func(t *testing.T) {
		g, _, _, _, tok := newConsensusFixture(t)
		_, plan := stagePlan(t, g, tok, manifestPath)
		var dials atomic.Int32
		g.cli.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if dials.Add(1) == 1 {
				h := http.Header{}
				h.Set("Retry-After", "7")
				h.Set("WWW-Authenticate", `Bearer realm="old-realm"`)
				return &http.Response{
					StatusCode: http.StatusTooManyRequests,
					Header:     h,
					Body:       http.NoBody,
					Status:     "429 Too Many Requests",
					Request:    r,
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": {"application/json"}},
				Body:       http.NoBody,
				Status:     "200 OK",
				Request:    r,
			}, nil
		})
		resp, _, _, err := g.upstreamRequestFrom(context.Background(), plan, nil, nil)
		if err != nil || resp == nil {
			t.Fatalf("本跳 429 后应拿到后继成功响应: err=%v", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("后继状态码=%d，期望 200", resp.StatusCode)
		}
		if v := resp.Header.Get("WWW-Authenticate"); v != "" {
			t.Fatalf("旧跳 WWW-Authenticate 泄漏到后继: %q", v)
		}
		if v := resp.Header.Get("Retry-After"); v != "" {
			t.Fatalf("旧跳 Retry-After 泄漏到后继: %q", v)
		}
		if got := dials.Load(); got != 2 {
			t.Fatalf("应只拨本跳+后继两次，实际 %d", got)
		}
	})

	t.Run("true policy missing dials zero new targets", func(t *testing.T) {
		g, _, _, _, tok := newConsensusFixture(t)
		_, plan := stagePlan(t, g, tok, manifestPath)
		wantTargets := len(g.targets(plan, nil))
		var dials atomic.Int32
		g.cli.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			dials.Add(1)
			return nil, fmt.Errorf("%w: 缺策略", v2auth.ErrPolicyMissing)
		})
		resp, _, _, err := g.upstreamRequestFrom(context.Background(), plan, nil, nil)
		if resp != nil {
			_ = resp.Body.Close()
		}
		if err == nil {
			t.Fatal("真 policy missing 应返回配置错误")
		}
		if got := int(dials.Load()); got != wantTargets {
			t.Fatalf("真 policy missing 只拨已规划目标 %d 个，实际 %d（零新增目标）", wantTargets, got)
		}
	})

	t.Run("old 401/403 semantics unchanged", func(t *testing.T) {
		g, _, _, _, tok := newConsensusFixture(t)
		_, plan := stagePlan(t, g, tok, manifestPath)
		targets := g.targets(plan, nil)
		for _, code := range []int{http.StatusUnauthorized, http.StatusForbidden} {
			action, _, _, err := g.settleTarget(context.Background(), plan, targets[0], time.Now(), nil, false, code,
				&upstreamError{Code: code, Challenge: "old"}, relaySequential)
			if err == nil || action != settleNext {
				t.Fatalf("%d 应沿用旧「换源但不罚源」语义: action=%v err=%v", code, action, err)
			}
		}
		var dials atomic.Int32
		g.cli.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if dials.Add(1) == 1 {
				return &http.Response{
					StatusCode: http.StatusUnauthorized,
					Header:     http.Header{"WWW-Authenticate": {`Bearer realm="old"`}},
					Body:       http.NoBody,
					Status:     "401 Unauthorized",
					Request:    r,
				}, nil
			}
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: http.NoBody, Status: "200 OK", Request: r}, nil
		})
		resp, _, _, err := g.upstreamRequestFrom(context.Background(), plan, nil, nil)
		if err != nil || resp == nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("候选 401 后继成功应返回 200: err=%v resp=%v", err, resp)
		}
		_ = resp.Body.Close()
		if got := dials.Load(); got != 2 {
			t.Fatalf("401 换源应只拨两次，实际 %d", got)
		}
	})
}
