package runner

// P0-3-R1 真实入口集成测试。
// 与 p0_tampered_test.go 的 helper 层测试不同，这里通过 probeFn 注入确定性探测结果，
// 驱动真实的 Run(tier) / RunSource 聚合路径；AddCheck 失败通过 sqlite trigger 在 DB
// 层真实注入（不是伪造 addErrs）。这样 P3-01/P3-02 能证明「失败结果中的 Tampered
// 信号在生产聚合路径中不会丢失」，正好覆盖独立复核指出的缺陷。

import (
	"context"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/probe"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// injectAddCheckFail 在 checks 表上建触发器，使指定 kind 的 INSERT 失败，
// 从而在真实 AddCheck 调用中注入错误（不伪造 addErrs）。
func injectAddCheckFail(t *testing.T, st *store.Store, kind string) {
	t.Helper()
	sql := `CREATE TRIGGER fail_add_` + kind + ` BEFORE INSERT ON checks
		WHEN NEW.kind='` + kind + `'
		BEGIN SELECT RAISE(ABORT, 'inject add check failure: ` + kind + `'); END`
	if _, err := st.DB().Exec(sql); err != nil {
		t.Fatal(err)
	}
}

// entryEngine 建一个可用 Hub 源并装配 probeFn；officialDigest 预置以跳过 baseline 网络请求。
func entryEngine(t *testing.T) (*store.Store, int64, *Engine) {
	t.Helper()
	st := lifecycleStore(t)
	id := lifecycleSource(t, st, "usable") // docker=CapYes, github=CapNo, ghcr 默认 Unknown
	e := New(st)
	e.officialDigest = "sha256:official"
	return st, id, e
}

// setProbes 让 probeFn 按 kind 返回注入的探测结果。
func setProbes(e *Engine, m map[string]probe.Result) {
	e.probeFn = func(_ context.Context, kind, _ string, _ int, _ string) probe.Result {
		return m[kind]
	}
}

// P3-01（真实入口）：Docker Tampered 且 AddCheck 失败，其他协议成功 → 最终 blocked。
// 这是独立复核发现缺陷的场景：旧实现在 Run(tier) 聚合时丢弃失败结果，
// Tampered 信号到不了 TamperedKinds。这里通过真实 Run(2) 验证修复。
func TestP3_01_EntryRunTamperedAddCheckFailBlocks(t *testing.T) {
	st, id, e := entryEngine(t)
	injectAddCheckFail(t, st, "docker") // docker AddCheck 真实失败
	setProbes(e, map[string]probe.Result{
		"docker": {OK: true, Tampered: true, Digest: "sha256:bad"}, // 失败但 Tampered
		"ghcr":   {OK: true, Verdict: probe.VerdictYes},
		"github": {OK: true},
	})

	e.Run(2) // 真实生产聚合路径

	status, reason := p03status(t, st, id)
	if status != "blocked" {
		t.Fatalf("Run(tier): Docker Tampered 且 AddCheck 失败应 blocked，实际 %s（%s）", status, reason)
	}
	if reason == "" {
		t.Fatal("封禁必须写原因")
	}
	// 失败的 docker 样本不得落 checks（不污染普通历史证据）。
	if n := st.ConsecutiveClean(id, "docker"); n != 0 {
		t.Fatalf("失败 docker 样本不应产生干净历史，ConsecutiveClean=%d", n)
	}
}

// P3-02（真实入口）：所有协议 AddCheck 均失败，但其中一个 Tampered → 仍进入 Store 并 blocked。
// 旧实现此时 results 为空、tamperedKinds 为空，applyProbeOutcome 提前返回。
func TestP3_02_EntryRunAllAddCheckFailWithTamperedBlocks(t *testing.T) {
	st, id, e := entryEngine(t)
	// 三种协议全部在 DB 层注入 AddCheck 失败。
	injectAddCheckFail(t, st, "docker")
	injectAddCheckFail(t, st, "ghcr")
	injectAddCheckFail(t, st, "github")
	setProbes(e, map[string]probe.Result{
		"docker": {OK: true, Tampered: true}, // 唯一有效安全信号
		"ghcr":   {OK: true},
		"github": {OK: true},
	})

	e.Run(2)

	status, _ := p03status(t, st, id)
	if status != "blocked" {
		t.Fatalf("Run(tier): 全 AddCheck 失败但有 Tampered 信号应 blocked，实际 %s", status)
	}
}

// P3-03（真实入口）：普通样本 AddCheck 失败，不产生能力/health/历史证据污染。
func TestP3_03_EntryRunFailedNormalSampleNoPollution(t *testing.T) {
	st, id, e := entryEngine(t)
	injectAddCheckFail(t, st, "docker") // 普通样本失败（非 Tampered）
	setProbes(e, map[string]probe.Result{
		"docker": {OK: true, Verdict: probe.VerdictYes, Tampered: false},
		"ghcr":   {OK: true, Verdict: probe.VerdictYes},
		"github": {OK: true, Verdict: probe.VerdictYes},
	})

	healthBefore, err := st.HealthOf(id)
	if err != nil {
		t.Fatal(err)
	}
	e.Run(2)
	healthAfter, err := st.HealthOf(id)
	if err != nil {
		t.Fatal(err)
	}
	// 失败的 docker 样本不得写 health；成功的 ghcr/github 才应写入。
	if v, ok := healthAfter[store.Family("docker")]; ok {
		t.Fatalf("失败 docker 样本不应写 health，实际 health[docker]=%d", v)
	}
	if _, ok := healthAfter[store.Family("ghcr")]; !ok {
		t.Fatalf("成功 ghcr 应写 health，实际 health=%v", healthAfter)
	}
	// health 已有的普通协议计数不应被失败样本改变。
	for k, v := range healthBefore {
		if healthAfter[k] != v {
			t.Fatalf("已有 health 被污染: %s before=%d after=%d", k, v, healthAfter[k])
		}
	}
	if n := st.ConsecutiveClean(id, "docker"); n != 0 {
		t.Fatalf("失败样本不应产生干净历史证据，ConsecutiveClean=%d", n)
	}
	if n := st.ConsecutiveFailures(id, "docker"); n != 0 {
		t.Fatalf("失败样本不应产生失败历史证据，ConsecutiveFailures=%d", n)
	}
	status, _ := p03status(t, st, id)
	if status == "blocked" {
		t.Fatalf("普通失败样本不应导致封禁，实际 %s", status)
	}
}

// P3-04（真实入口）：某协议 AddCheck 失败，不影响其他成功协议结果的正常持久化。
func TestP3_04_EntryRunFailedKindDoesNotAffectSuccess(t *testing.T) {
	st, id, e := entryEngine(t)
	injectAddCheckFail(t, st, "docker") // docker 失败
	setProbes(e, map[string]probe.Result{
		"docker": {OK: true, Verdict: probe.VerdictYes},
		"ghcr":   {OK: true, Verdict: probe.VerdictYes},
		"github": {OK: true, Verdict: probe.VerdictYes},
	})

	e.Run(2)

	h, err := st.HealthOf(id)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := h[store.Family("ghcr")]; !ok {
		t.Fatalf("成功的 ghcr 结果应写 health，实际 health=%v", h)
	}
	if _, ok := h[store.Family("github")]; !ok {
		t.Fatalf("成功的 github 结果应写 health，实际 health=%v", h)
	}
	if _, ok := h[store.Family("docker")]; ok {
		t.Fatalf("失败的 docker 结果不应写 health，实际 health=%v", h)
	}
}

// P3-05（真实入口）：RunSource 与 Run(tier) 对 AddCheck 失败采用一致语义。
// RunSource 固定 tier=2，用同样的 trigger/probeFn 注入，验证同一场景也 blocked。
func TestP3_05_EntryRunSourceSharesFailureSemantics(t *testing.T) {
	st, id, e := entryEngine(t)
	injectAddCheckFail(t, st, "docker")
	setProbes(e, map[string]probe.Result{
		"docker": {OK: true, Tampered: true, Digest: "sha256:bad"},
		"ghcr":   {OK: true, Verdict: probe.VerdictYes},
		"github": {OK: true, Verdict: probe.VerdictYes},
	})

	e.RunSource(id) // 真实 RunSource 路径

	status, reason := p03status(t, st, id)
	if status != "blocked" {
		t.Fatalf("RunSource: Docker Tampered 且 AddCheck 失败应 blocked，实际 %s（%s）", status, reason)
	}
}

// P3-07（真实入口补充）：TouchProbe 失败不阻断有效 Tampered 信号。
// 通过 BEFORE UPDATE OF probe_at 触发器在 DB 层真实注入 TouchProbe 写失败；
// applyProbeOutcome 应只记录日志，继续 applyWithSafety 写入 blocked。
func TestP3_07_EntryTouchProbeFailDoesNotBlockTampered(t *testing.T) {
	st, id, e := entryEngine(t)
	injectAddCheckFail(t, st, "docker")
	if _, err := st.DB().Exec(`CREATE TRIGGER fail_touch BEFORE UPDATE OF probe_at ON sources
		BEGIN SELECT RAISE(ABORT, 'inject touch probe failure'); END`); err != nil {
		t.Fatal(err)
	}
	setProbes(e, map[string]probe.Result{
		"docker": {OK: true, Tampered: true, Digest: "sha256:bad"},
		"ghcr":   {OK: true, Verdict: probe.VerdictYes},
		"github": {OK: true, Verdict: probe.VerdictYes},
	})

	e.Run(2)

	status, reason := p03status(t, st, id)
	if status != "blocked" {
		t.Fatalf("TouchProbe 失败不得否定有效 Tampered 信号，应 blocked，实际 %s（%s）", status, reason)
	}
}

// P3-06（真实入口）：BaseURL 已变化时，旧 Endpoint 的 Tampered 信号不能覆盖新配置。
// Run(2) 探测起点捕获 s.BaseURL；探测中通过 ChangeEndpoint 改为新地址；
// CommitHubProbe 的 BaseURLSnapshot 守卫应整笔拒绝（不写 blocked）。
func TestP3_06_EntryRunStaleEndpointTamperedCannotOverride(t *testing.T) {
	st, id, e := entryEngine(t)
	injectAddCheckFail(t, st, "docker")
	setProbes(e, map[string]probe.Result{
		"docker": {OK: true, Tampered: true, Digest: "sha256:bad"},
		"ghcr":   {OK: true, Verdict: probe.VerdictYes},
		"github": {OK: true, Verdict: probe.VerdictYes},
	})
	// probeFn 内第一次 docker 探测时改 Endpoint，令探测起点快照与当前配置不一致。
	e.probeFn = func(_ context.Context, kind, _ string, _ int, _ string) probe.Result {
		if kind == "docker" {
			if _, err := st.ChangeEndpoint(id, "https://new.example"); err != nil {
				t.Errorf("ChangeEndpoint: %v", err)
			}
			return probe.Result{OK: true, Tampered: true, Digest: "sha256:bad"}
		}
		return probe.Result{OK: true, Verdict: probe.VerdictYes}
	}

	e.Run(2)

	status, _ := p03status(t, st, id)
	if status == "blocked" {
		t.Fatalf("旧 Endpoint 的 Tampered 信号不得覆盖新配置，实际 status=%s", status)
	}
}
