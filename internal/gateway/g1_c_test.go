package gateway

import (
	"strings"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
)

// TestT16DiagnosticsBurden —— G2-C 具名测试（acceptance.md §1 T16 / §5）。
// 覆盖：无诊断增量/默认态/明细态三态差分、字节对账、标签固定集合与脱敏、
// 开关不改派发。CPU/RSS/P95 门槛属 G6 实测，本单元登记条件跳过理由（SKIP 不计 PASS）。
func TestT16DiagnosticsBurden(t *testing.T) {
	t.Run("三态差分与开关不改派发", func(t *testing.T) {
		resetDiagnosticsForTest()
		plan := &adapter.Plan{
			Kind:         "registry",
			ResourceKind: adapter.ResourceBlob,
			MaxBytes:     1 << 32,
		}
		g := &Gateway{sched: scheduler.New(nil, scheduler.Config{Enabled: true})}
		// 固定输入：无层长、无候选 ⇒ evaluateLayerWait 恒定 fail-closed。
		var baseTrig, baseEval bool
		var baseReason scheduler.DegradeReason
		for idx, lvl := range []diagLevel{diagOff, diagDefault, diagDetail} {
			restore := setDiagLevelForTest(lvl)
			trig, eval, reason := g.evaluateLayerWait(plan, nil)
			diagObserveDegrade(plan, reason)
			restore()
			if idx == 0 {
				baseTrig, baseEval, baseReason = trig, eval, reason
			} else if trig != baseTrig || eval != baseEval || reason != baseReason {
				t.Fatalf("诊断开关改变了派发判定：lvl=%d (%v,%v,%s) != (%v,%v,%s)",
					lvl, trig, eval, reason, baseTrig, baseEval, baseReason)
			}
			if trig || eval || reason != scheduler.DegradeMissing {
				t.Fatalf("固定输入应 fail-closed 为 missing，实际 (%v,%v,%s)", trig, eval, reason)
			}
		}
		// 无诊断增量态：钩子完全不记；默认态/明细态各记一次固定枚举。
		snap := DiagnosticsSnapshot()
		if got := snap.ByDegrade["missing"]; got != 2 {
			t.Fatalf("固定标签 missing 应在默认态与明细态各记一次，期望 2，实际 %d", got)
		}
		if snap.DetailSampled != 1 {
			t.Fatalf("明细态应仅采样 1 条，实际 %d", snap.DetailSampled)
		}
	})

	t.Run("字节对账", func(t *testing.T) {
		resetDiagnosticsForTest()
		restore := setDiagLevelForTest(diagDefault)
		defer restore()
		const objectLen = int64(1000)
		// 本地有效前缀 200 + 两个源去重有效贡献 300+500 = 成功对象长度 1000。
		contrib := map[string]int64{"source-a": 300, "source-b": 500}
		diagRecordObject(200, contrib, objectLen, 0, 0, 0)
		// 竞速丢弃/重复/额外传输另账，不进等式。
		diagRecordObject(0, map[string]int64{"source-c": objectLen}, objectLen, 77, 33, 11)
		snap := DiagnosticsSnapshot()
		if snap.Objects != 2 {
			t.Fatalf("成功对象计数应为 2，实际 %d", snap.Objects)
		}
		wantWinner := int64(300 + 500 + 1000)
		if int64(snap.WinnerBytes) != wantWinner || int64(snap.PrefixBytes) != 200 {
			t.Fatalf("有效贡献/前缀账错：winner=%d prefix=%d", snap.WinnerBytes, snap.PrefixBytes)
		}
		if snap.ObjectLength != uint64(2*objectLen) {
			t.Fatalf("对象长度累计错：%d", snap.ObjectLength)
		}
		if snap.DiscardedBytes != 77 || snap.DuplicateBytes != 33 || snap.ExtraBytes != 11 {
			t.Fatalf("丢弃/重复/额外另账错：%d/%d/%d", snap.DiscardedBytes, snap.DuplicateBytes, snap.ExtraBytes)
		}
		if snap.ReconcileMismatch != 0 || snap.Reconciled != 2 {
			t.Fatalf("对账应全部通过：reconciled=%d mismatch=%d", snap.Reconciled, snap.ReconcileMismatch)
		}
		// 反例：前缀+贡献 ≠ 对象长度必须被判为失配，且不影响另账。
		diagRecordObject(1, map[string]int64{"source-d": 1}, objectLen, 0, 0, 0)
		snap2 := DiagnosticsSnapshot()
		if snap2.ReconcileMismatch != 1 {
			t.Fatalf("不等式的对象必须记为失配，实际 mismatch=%d", snap2.ReconcileMismatch)
		}
	})

	t.Run("标签固定集合与脱敏", func(t *testing.T) {
		resetDiagnosticsForTest()
		// 未知值折叠为 other；唯一标识不进标签集合。
		if got := diagFoldLabel("registry", "protocol"); got != "registry" {
			t.Fatalf("已知协议应保留，实际 %q", got)
		}
		if got := diagFoldLabel("req-7f3a-attempt-9", "protocol"); got != "other" {
			t.Fatalf("唯一标识应折叠为 other，实际 %q", got)
		}
		if got := diagFoldLabel(string(scheduler.DegradeStale), "degrade"); got != string(scheduler.DegradeStale) {
			t.Fatalf("冻结枚举值应保留，实际 %q", got)
		}
		if got := diagFoldLabel("attempt-42", "degrade"); got != "other" {
			t.Fatalf("非枚举值应折叠为 other，实际 %q", got)
		}
		// 明细脱敏：凭据、签名地址、敏感头不得进入明细。
		sensitive := "https://user:pass@registry.example/v2/x?X-Amz-Signature=deadbeef&token=abc"
		red := diagRedact(sensitive)
		for _, needle := range []string{"pass@", "X-Amz-Signature", "token=abc", "?"} {
			if strings.Contains(red, needle) {
				t.Fatalf("脱敏后仍含敏感片段 %q：%s", needle, red)
			}
		}
		// 明细记录只含固定维度，不含唯一标识/URL。
		restore := setDiagLevelForTest(diagDetail)
		defer restore()
		diagObserveDetail(planStub(), "ok", 1234, scheduler.DegradeNone)
		snap := DiagnosticsSnapshot()
		if len(snap.Details) != 1 {
			t.Fatalf("明细应有 1 条，实际 %d", len(snap.Details))
		}
		d := snap.Details[0]
		for _, f := range []string{d.Protocol, d.Outcome, d.Degrade} {
			if strings.Contains(f, "req-") || strings.Contains(f, "@") || strings.Contains(f, "?") {
				t.Fatalf("明细字段含唯一标识或地址：%+v", d)
			}
		}
	})

	t.Run("CPU_RSS_P95门槛", func(t *testing.T) {
		t.Skip("G6 实测项：CPU ≤2%/5%、RSS ≤16/32MiB、整镜像 P95 墙钟比 ≤1.05 需在相同硬件/镜像/上游下采样复算；单元内不具备受控负载与样本量，条件跳过；SKIP 不计 PASS。")
	})
}

func planStub() *adapter.Plan {
	return &adapter.Plan{Kind: "registry", ResourceKind: adapter.ResourceBlob}
}
