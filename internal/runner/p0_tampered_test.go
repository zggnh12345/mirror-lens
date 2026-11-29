package runner

// P0-3 Tampered 解耦验收测试（阶段 1）。
// 这些测试不修改原有六个测试文件；复用 lifecycle_test.go 里的
// lifecycleStore/lifecycleSource 辅助函数（只读复用，不改其定义）。
//
// 覆盖：
//   P3-01 Docker Tampered 且 AddCheck 失败，其他协议成功，最终仍 blocked
//   P3-02 所有 AddCheck 均失败，但存在有效 Tampered 信号，最终仍 blocked
//   P3-03 普通样本 AddCheck 失败，不产生能力/health/历史证据污染
//   P3-04 某协议 AddCheck 失败，不影响其他成功协议结果的正常持久化
//   P3-05 Run(tier) 与 RunSource 对 AddCheck 失败采用一致语义
//   P3-06 BaseURL 已变化时，旧 Endpoint 的 Tampered 信号不能覆盖新配置

import (
	"errors"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/probe"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// errInjected 模拟 AddCheck 的 DB 写入失败，不依赖真实 DB 触发。
var errInjected = errors.New("injected add check failure")

// p03Source 建一个可用的 Hub 源（docker.io 归属，docker/github 能力已知）。
func p03Source(t *testing.T) (*store.Store, int64, store.Source) {
	t.Helper()
	st := lifecycleStore(t)
	id := lifecycleSource(t, st, "usable")
	s, err := st.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	return st, id, *s
}

// p03status 读源的 status 与 statusReason。
func p03status(t *testing.T, st *store.Store, id int64) (string, string) {
	t.Helper()
	s, err := st.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	return s.Status, s.StatusReason
}

// P3-01：Docker Tampered 且 AddCheck 失败，GHCR 成功 → 仍必须 blocked。
// 安全信号走独立 TamperedKinds 通道，不依赖失败的历史样本。
func TestP3_01_TamperedAddCheckFailStillBlocks(t *testing.T) {
	st, id, s := p03Source(t)
	e := New(st)

	results := map[string]probe.Result{
		"docker": {OK: true, DigestOK: 0, Tampered: true, Digest: "sha256:bad"},
		"ghcr":   {OK: true, Verdict: probe.VerdictYes},
	}
	addErrs := map[string]error{"docker": errInjected} // docker AddCheck 失败；ghcr 成功
	e.applyProbeOutcome(s, results, addErrs, 2)

	status, reason := p03status(t, st, id)
	if status != "blocked" {
		t.Fatalf("Tampered 且 AddCheck 失败仍应 blocked，实际 %s（%s）", status, reason)
	}
	if reason == "" {
		t.Fatal("封禁必须写原因")
	}
}

// P3-02：所有 AddCheck 均失败，但存在有效 Tampered 信号 → 仍必须 blocked。
// Results 为空但 TamperedKinds 非空时仍进入 CommitHubProbe，不得早退。
func TestP3_02_AllAddCheckFailWithTamperedSignalBlocks(t *testing.T) {
	st, id, s := p03Source(t)
	e := New(st)

	results := map[string]probe.Result{
		"docker": {OK: true, Tampered: true},
		"github": {OK: true},
	}
	addErrs := map[string]error{
		"docker": errInjected, // Tampered 失败 → 独立安全信号
		"github": errInjected, // 普通失败 → 丢弃
	}
	e.applyProbeOutcome(s, results, addErrs, 2)

	status, _ := p03status(t, st, id)
	if status != "blocked" {
		t.Fatalf("全失败但有 Tampered 信号应 blocked，实际 %s", status)
	}
}

// P3-03：普通样本 AddCheck 失败，不产生能力/health/历史证据污染。
// 失败结果既不进 Results（不写 health/能力），也不落 checks。
func TestP3_03_FailedNormalSampleNoPollution(t *testing.T) {
	st, id, s := p03Source(t)
	e := New(st)

	// 基线：失败样本不应改变任何 health 面
	healthBefore, err := st.HealthOf(id)
	if err != nil {
		t.Fatal(err)
	}

	// 普通样本（非 Tampered）AddCheck 失败 → 完全丢弃，不写 health/能力/状态旁路
	e.applyProbeOutcome(s,
		map[string]probe.Result{"docker": {OK: true, Verdict: probe.VerdictYes}},
		map[string]error{"docker": errInjected}, 2)

	healthAfter, err := st.HealthOf(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(healthBefore) != len(healthAfter) {
		t.Fatalf("失败普通样本不应产生 health 写入: before=%v after=%v", healthBefore, healthAfter)
	}
	for k, v := range healthBefore {
		if healthAfter[k] != v {
			t.Fatalf("health 被污染: %s before=%d after=%d", k, v, healthAfter[k])
		}
	}
	// 失败样本不得产生连续计数证据（checks 历史未新增可用样本）。
	if n := st.ConsecutiveClean(id, "docker"); n != 0 {
		t.Fatalf("失败样本不应产生干净历史证据，ConsecutiveClean=%d", n)
	}
	if n := st.ConsecutiveFailures(id, "docker"); n != 0 {
		t.Fatalf("失败样本不应产生失败历史证据，ConsecutiveFailures=%d", n)
	}
}

// P3-04：某协议 AddCheck 失败，不影响其他成功协议结果的正常持久化。
// ghcr 成功应写 health；docker 失败不影响之。
func TestP3_04_FailedKindDoesNotAffectSuccessfulKind(t *testing.T) {
	st, id, s := p03Source(t)
	e := New(st)

	e.applyProbeOutcome(s,
		map[string]probe.Result{
			"docker": {OK: true, Tampered: false, Verdict: probe.VerdictYes},
			"ghcr":   {OK: true, Verdict: probe.VerdictYes},
		},
		map[string]error{"docker": errInjected}, 2)

	h, err := st.HealthOf(id)
	if err != nil {
		t.Fatal(err)
	}
	// ghcr 成功的普通结果应产生 health 记录；docker 失败不应产生。
	if _, ok := h[store.Family("ghcr")]; !ok {
		t.Fatalf("成功的 ghcr 结果应写 health，实际 health=%v", h)
	}
	if _, ok := h[store.Family("docker")]; ok {
		t.Fatalf("失败的 docker 结果不应写 health，实际 health=%v", h)
	}
}

// P3-05：Run(tier) 与 RunSource 对 AddCheck 失败采用一致语义。
// 两者共用 applyProbeOutcome；这里直接验证分流助手的一致性语义。
func TestP3_05_BothEntriesShareAddCheckFailureSemantics(t *testing.T) {
	// 失败的普通结果：不产生安全信号
	if k := tamperedKindFor("docker", errInjected, probe.Result{OK: true, Tampered: false}); k != "" {
		t.Fatalf("失败普通结果不应进安全信号，得到 %q", k)
	}
	// 失败的 Tampered 结果：产生安全信号
	if k := tamperedKindFor("docker", errInjected, probe.Result{Tampered: true}); k != "docker" {
		t.Fatalf("失败 Tampered 结果应进安全信号，得到 %q", k)
	}
	// AddCheck 成功（含 Tampered）：不重复加入安全信号
	if k := tamperedKindFor("docker", nil, probe.Result{Tampered: true}); k != "" {
		t.Fatalf("成功结果不应重复加入安全信号，得到 %q", k)
	}
	// 白名单外的 kind 不产生安全信号
	if k := tamperedKindFor("quay", errInjected, probe.Result{Tampered: true}); k != "" {
		t.Fatalf("白名单外 kind 不应进安全信号，得到 %q", k)
	}
}

// P3-06：BaseURL 已变化时，旧 Endpoint 的 Tampered 信号不能覆盖新配置。
// applyProbeOutcome 用探测起点快照 s.BaseURL；若期间 Endpoint 变更，
// CommitHubProbe 的 BaseURLSnapshot 守卫应整笔拒绝（不写 blocked）。
func TestP3_06_StaleEndpointTamperedCannotOverrideNewConfig(t *testing.T) {
	st, id, s := p03Source(t)
	e := New(st)

	// 探测起点快照 s.BaseURL 是旧地址；探测期间 Endpoint 变更为新地址。
	if _, err := st.ChangeEndpoint(id, "https://new.example"); err != nil {
		t.Fatal(err)
	}
	// 用旧快照提交带 Tampered 的结果（含独立安全信号）→ 应被 BaseURL 守卫拒绝。
	e.applyProbeOutcome(s,
		map[string]probe.Result{"docker": {OK: true, Tampered: true}},
		map[string]error{"docker": errInjected}, 2)

	status, _ := p03status(t, st, id)
	if status == "blocked" {
		t.Fatalf("旧 Endpoint 的 Tampered 信号不得覆盖新配置，实际 status=%s", status)
	}
}
