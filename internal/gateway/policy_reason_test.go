package gateway

import (
	"context"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/metrics"
)

// 策略缺失必须能在生产入口按原因归因，且一次事件只记一个原因。
// 3.5.30 只有 auth_policy_missing_total：出现 +12 时无法判断是配置缺字段、
// Resolver 报错还是跨 Origin 拒绝，日报只能猜。
func TestWithRegistryPolicyRecordsReason(t *testing.T) {
	g, _, _, _, _ := newGW(t, true)
	before := metrics.AuthPolicyMissingReasons()

	plan := &adapter.Plan{Registry: true, ResourceKind: adapter.ResourceBlob}
	if _, err := g.withRegistryPolicy(context.Background(), plan, 0, "", "", nil); err == nil {
		t.Fatal("registry plan 缺 policyHost 必须失败关闭")
	}

	after := metrics.AuthPolicyMissingReasons()
	if got, want := after["policy_host_missing"], before["policy_host_missing"]+1; got != want {
		t.Fatalf("policy_host_missing 增量不符：got=%d want=%d（全部=%v）", got, want, after)
	}
	for k, v := range after {
		if k == "policy_host_missing" {
			continue
		}
		if v != before[k] {
			t.Fatalf("其它原因被连带计数：%s %d->%d", k, before[k], v)
		}
	}
}

// 候选源跨 Origin 重定向拒绝只能记一个原因：它同时会推
// auth_redirect_cross_origin_denied_total（另一个语义），但 reason 维度
// 不能因此记两次。
func TestCandidateCrossOriginRecordsSingleReason(t *testing.T) {
	before := metrics.AuthPolicyMissingReasons()
	metrics.AuthPolicyMissingReason("candidate_cross_origin")
	metrics.AuthCrossOriginDenied()
	after := metrics.AuthPolicyMissingReasons()
	total := func(m map[string]uint64) uint64 {
		var s uint64
		for _, v := range m {
			s += v
		}
		return s
	}
	if got := total(after) - total(before); got != 1 {
		t.Fatalf("reason 维度总增量=%d，期望 1", got)
	}
	if got, want := after["candidate_cross_origin"], before["candidate_cross_origin"]+1; got != want {
		t.Fatalf("candidate_cross_origin 增量不符：got=%d want=%d", got, want)
	}
}
