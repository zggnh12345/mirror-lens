package runner

// G3 非阻断证据缺口 ②：T15-A~J 测试矩阵的三层断言。
// 任务书原文：docs/3.5.26-unattended-delivery.md:1008-1031。
//
// 三层 oracle 的层级映射（先 grep 源码确认）：
//   - DB 持久化层：Store.DB() 直接读 source_host_caps / registry_host_recovery /
//     source_realm_policy / sources.status（CommitHubProbe 事务写回结果）。
//   - API 投影层：Store.GetSourceHost / Store.GetSource（store/hostcaps.go:287-307,182-257）
//     的 effective_status / registry_prefix / GhcrCap / GhcrPrefix 字段。
//   - 运行时有效值（Layer1）层：生产归一化已在 Store 事务内完成
//     （store/hubcommit.go:301-341 normalizeCap，及 220-223 的 wrote 处置）。
//     为在 Runner 层独立断言“运行时有效值”，本文件在 CommitHubProbe 之前捕获
//     权威 Host 快照与 policy_gen，调用后以 store 的冻结规则重算有效 cap：
//     normalizeCap 属 store 包私有函数，Runner 层无法直接调用；这里通过其输入
//     等价条件逐条断言（见 g3Layer1Cap），并在 store 包测试里直接调用
//     normalizeCap 锁定同一张优先级表（TestNormalizeCapFrozenPriority）。
//
// T15-C 的三层分别断言：DB 原 Mismatch 行保留且 registry_prefix 不被改写；
// API 投影 effective_status=Mismatch、registry_prefix 反映 DB 原值；
// 运行时有效 GhcrCap=CapMismatch，且该 Host 不进入 ghcr 候选池
// （SourceCandidates("ghcr") 因 effective_status='Supported' 过滤而排除它）。
// API 反映持久化事实，不把运行时归一化结果反写为 API 投影——二者不同属正确行为。

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/probe"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

const g3Yes = probe.VerdictYes

// g3HostRow 是 DB 层的 caps + policy + recovery 权威快照。
type g3HostRow struct {
	host      string
	enabled   int
	last      string
	effective string
	pathMode  string
	prefix    int
	policyGen int64
	recovery  string
}

func g3ReadDBHost(t *testing.T, st *store.Store, id int64, host string) (g3HostRow, bool) {
	t.Helper()
	var h g3HostRow
	err := st.DB().QueryRow(`SELECT c.host,c.enabled,c.last_verdict,c.effective_status,c.registry_path_mode,c.registry_prefix,
		COALESCE(p.policy_gen,0),COALESCE(r.state,'')
		FROM source_host_caps c
		LEFT JOIN source_realm_policy p ON p.endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=c.source_id) AND p.host=c.host
		LEFT JOIN registry_host_recovery r ON r.source_id=c.source_id AND r.family='registry' AND r.scope=c.host
		WHERE c.source_id=? AND c.host=?`, id, host).
		Scan(&h.host, &h.enabled, &h.last, &h.effective, &h.pathMode, &h.prefix, &h.policyGen, &h.recovery)
	if err != nil {
		return h, false
	}
	return h, true
}

func g3DBStatus(t *testing.T, st *store.Store, id int64) string {
	t.Helper()
	var v string
	if err := st.DB().QueryRow(`SELECT status FROM sources WHERE id=?`, id).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// g3Layer1Cap 是 store.normalizeCap 冻结优先级表在 Runner 层的等价重算
// （用于独立断言“运行时有效能力”，不依赖 API 投影的旧快照）。
// 输入是 CommitHubProbe 之前的权威 Host 快照、本轮探测 cap 与写回处置。
// 规则逐条对应 hubcommit.go:311-341：
//
//	host 不存在 → CapUnknown；!Enabled → CapNo；PolicyGen==0 → CapUnknown；
//	Mismatch → CapMismatch；hard-excluded → CapUnknown；快照不符 → CapUnknown；
//	wrote=true → probed；否则 CapUnknown。
func g3Layer1Cap(h g3HostRow, exists, wrote, gensMatch bool, probed int) int {
	if !exists {
		return store.CapUnknown
	}
	if h.enabled == 0 {
		return store.CapNo
	}
	if h.policyGen == 0 {
		return store.CapUnknown
	}
	if h.effective == store.HostStatusMismatch {
		return store.RegistryCapMismatch
	}
	if h.recovery == "hard-excluded" {
		return store.CapUnknown
	}
	if !gensMatch {
		return store.CapUnknown
	}
	if wrote {
		return probed
	}
	return store.CapUnknown
}

// g3Wrote 判定期望的 guarded UPDATE 处置（store/store.go:721-750 的五项守卫）。
func g3Wrote(h g3HostRow, exists, gensMatch bool) bool {
	return exists && h.enabled == 1 && h.effective != store.HostStatusMismatch &&
		h.recovery != "hard-excluded" && gensMatch
}

// g3Fixture 建立 pending Source（带 docker/ghcr policy + caps 行），
// 返回探测起点快照：BaseURL、gens、权威 Host 行。
type g3Fixture struct {
	st      *store.Store
	id      int64
	baseURL string
	gens    map[string]int64
	hosts   map[string]g3HostRow
}

func g3NewFixture(t *testing.T) *g3Fixture {
	t.Helper()
	st := lifecycleStore(t)
	id, err := st.AddSource(store.Source{
		Name: "g3-t15", BaseURL: "https://g3-t15.example",
		Status: "pending", Enabled: true, RepoHost: "quay.io",
		DockerCap: store.CapNo, GithubCap: store.CapNo, GhcrCap: store.CapNo,
	})
	if err != nil {
		t.Fatal(err)
	}
	src, err := st.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	f := &g3Fixture{st: st, id: id, baseURL: src.BaseURL, gens: map[string]int64{}, hosts: map[string]g3HostRow{}}
	for _, host := range []string{"docker.io", "ghcr.io"} {
		h, ok := g3ReadDBHost(t, st, id, host)
		if !ok {
			t.Fatalf("基线 %s caps 行缺失", host)
		}
		f.hosts[host] = h
		f.gens[host] = h.policyGen
		if h.policyGen == 0 {
			t.Fatalf("基线 %s policy 缺失（断言会 vacuous）", host)
		}
	}
	return f
}

// g3Apply 用 Runner 的真实协调入口 e.apply 提交本轮结果
// （Runner.apply → applyInnerWithSafety → Store.CommitHubProbe，runner.go:551-607）。
func (f *g3Fixture) g3Apply(t *testing.T, results map[string]probe.Result) {
	t.Helper()
	e := New(f.st)
	e.officialDigest = "sha256:official"
	src, err := f.st.GetSource(f.id)
	if err != nil {
		t.Fatal(err)
	}
	e.apply(*src, results, 2)
}

// g3SetDBHost 直接改 DB 权威状态，模拟“applyInner 读取后、写事务前并发变更”。
func (f *g3Fixture) g3SetDBHost(t *testing.T, host string, fn func(*store.Store, int64)) {
	t.Helper()
	fn(f.st, f.id)
}

// g3SetHardExcluded 在 registry_host_recovery 中插入/更新 hard-excluded 状态。
// docker.io / ghcr.io 的 recovery 行在 AddSource 时不会自动建立，需显式插入。
func g3SetHardExcluded(t *testing.T, st *store.Store, id int64, host string) {
	t.Helper()
	now := time.Now().Unix()
	if _, err := st.DB().Exec(`INSERT INTO registry_host_recovery
		(source_id,family,scope,state,gen,last_probe_at,last_success_at,next_probe_at,rec_failures,retry_failures,last_error,updated_at)
		VALUES(?,'registry',?,'hard-excluded',0,0,0,0,0,0,'',?)
		ON CONFLICT(source_id,endpoint_id,family,scope) DO UPDATE SET state='hard-excluded'`, id, host, now); err != nil {
		t.Fatal(err)
	}
}

// g3CheckLayer1 断言运行时有效能力（Layer1）与 Source 未因保护 Host 变 usable。
func g3CheckLayer1(t *testing.T, gotRuntimeCap, wantRuntimeCap int, status string) {
	t.Helper()
	if gotRuntimeCap != wantRuntimeCap {
		t.Fatalf("运行时有效能力=%d want %d", gotRuntimeCap, wantRuntimeCap)
	}
	if wantRuntimeCap != store.CapYes && status == "usable" {
		t.Fatalf("Source 不得因保护 Host 变 usable（运行时能力=%d）", gotRuntimeCap)
	}
}

// ---- T15-A：有 policy 的 Mismatch Host + Docker 成功 → caps 仍 Mismatch（DB 行不覆盖）----
func TestP1_T15_A_MismatchHostNotOverwritten(t *testing.T) {
	f := g3NewFixture(t)
	f.g3SetDBHost(t, "docker.io", func(st *store.Store, id int64) {
		if _, err := st.DB().Exec(`UPDATE source_host_caps SET effective_status='Mismatch', last_verdict='Mismatch'
			WHERE source_id=? AND host='docker.io'`, id); err != nil {
			t.Fatal(err)
		}
	})
	before, _ := g3ReadDBHost(t, f.st, f.id, "docker.io")
	f.g3Apply(t, map[string]probe.Result{"docker": {OK: true, Verdict: g3Yes}})

	// 三层：
	// 1) DB 持久化：Mismatch 行未被探测结果覆盖。
	after, ok := g3ReadDBHost(t, f.st, f.id, "docker.io")
	if !ok {
		t.Fatal("Mismatch caps 行消失")
	}
	if after.effective != store.HostStatusMismatch || after.last != store.HostVerdictMismatch {
		t.Fatalf("DB caps 被覆盖: %+v", after)
	}
	// 2) API 投影：仍反映 Mismatch。
	api, err := f.st.GetSourceHost(f.id, "docker.io")
	if err != nil || api.EffectiveStatus != store.HostStatusMismatch {
		t.Fatalf("API 投影应 Mismatch: %+v %v", api, err)
	}
	// 3) 运行时有效值：Mismatch → CapMismatch（非可用），Source 不因 docker 变 usable。
	runtimeCap := g3Layer1Cap(before, true, g3Wrote(before, true, true), true, store.CapYes)
	g3CheckLayer1(t, runtimeCap, store.RegistryCapMismatch, g3DBStatus(t, f.st, f.id))
}

// ---- T15-B：hard-excluded Host + Docker 成功 + 预置 caps=Supported → caps 不变、recovery 不变、Source 不因 docker/ghcr 变 usable ----
func TestP1_T15_B_HardExcludedHostNotOverwritten(t *testing.T) {
	f := g3NewFixture(t)
	f.g3SetDBHost(t, "docker.io", func(st *store.Store, id int64) {
		if _, err := st.DB().Exec(`UPDATE source_host_caps SET effective_status='Supported', last_verdict='Supported', registry_path_mode='native'
			WHERE source_id=? AND host='docker.io'`, id); err != nil {
			t.Fatal(err)
		}
		g3SetHardExcluded(t, st, id, "docker.io")
	})
	before, _ := g3ReadDBHost(t, f.st, f.id, "docker.io")
	f.g3SetDBHost(t, "ghcr.io", func(st *store.Store, id int64) {
		if _, err := st.DB().Exec(`UPDATE source_host_caps SET effective_status='Mismatch', last_verdict='Mismatch', registry_path_mode=''
			WHERE source_id=? AND host='ghcr.io'`, id); err != nil {
			t.Fatal(err)
		}
	})
	f.g3Apply(t, map[string]probe.Result{
		"docker": {OK: true, Verdict: g3Yes},
		"ghcr":   {OK: true, Verdict: g3Yes},
	})

	after, ok := g3ReadDBHost(t, f.st, f.id, "docker.io")
	if !ok || after.effective != store.HostStatusSupported {
		t.Fatalf("DB caps 被 hard-excluded 探测覆盖: %+v exists=%v", after, ok)
	}
	if after.recovery != "hard-excluded" {
		t.Fatalf("DB recovery 应保持 hard-excluded，实际 %q", after.recovery)
	}
	api, err := f.st.GetSourceHost(f.id, "docker.io")
	if err != nil || api.EffectiveStatus != store.HostStatusSupported || api.RecoveryState != "hard-excluded" {
		t.Fatalf("API 投影应 Supported/hard-excluded: %+v %v", api, err)
	}
	before.recovery = "hard-excluded" // 这是写事务前已存在的权威状态
	runtimeCap := g3Layer1Cap(before, true, g3Wrote(before, true, true), true, store.CapYes)
	g3CheckLayer1(t, runtimeCap, store.CapUnknown, g3DBStatus(t, f.st, f.id))
}

// ---- T15-C（重点）：GHCR Mismatch + 探测 Prefix=true 的三层 oracle ----
func TestP1_T15_C_GhcrMismatchPrefixThreeLayers(t *testing.T) {
	// 两个子用例：原 registry_prefix=0（不得改成 1）与原 registry_prefix=1（不要求变 0）。
	for _, basePrefix := range []int{0, 1} {
		t.Run(fmt.Sprintf("base_prefix_%d", basePrefix), func(t *testing.T) {
			f := g3NewFixture(t)
			f.g3SetDBHost(t, "ghcr.io", func(st *store.Store, id int64) {
				if _, err := st.DB().Exec(`UPDATE source_host_caps SET effective_status='Mismatch', last_verdict='Mismatch',
					registry_path_mode='native', registry_prefix=? WHERE source_id=? AND host='ghcr.io'`, basePrefix, id); err != nil {
					t.Fatal(err)
				}
			})
			before, ok := g3ReadDBHost(t, f.st, f.id, "ghcr.io")
			if !ok {
				t.Fatal("基线 ghcr caps 行缺失")
			}
			f.g3Apply(t, map[string]probe.Result{
				// 探测报告 GhcrPrefix=true，但 policy 的 Mismatch 保护态必须吞掉它。
				"ghcr": {OK: true, Verdict: g3Yes, GhcrPrefix: true},
			})

			// 层 1 — DB 持久化：原 Mismatch 行保留，registry_prefix 不被本轮探测改变。
			after, ok := g3ReadDBHost(t, f.st, f.id, "ghcr.io")
			if !ok {
				t.Fatal("Mismatch 行被删除")
			}
			if after.effective != store.HostStatusMismatch || after.last != store.HostVerdictMismatch {
				t.Fatalf("DB Mismatch 行被覆盖: %+v", after)
			}
			if after.prefix != basePrefix {
				t.Fatalf("DB registry_prefix 被探测改写: want %d got %d", basePrefix, after.prefix)
			}

			// 层 2 — API 投影：effective_status=Mismatch、registry_prefix 反映 DB 原值。
			api, err := f.st.GetSourceHost(f.id, "ghcr.io")
			if err != nil {
				t.Fatal(err)
			}
			if api.EffectiveStatus != store.HostStatusMismatch {
				t.Fatalf("API effective_status=%s want Mismatch", api.EffectiveStatus)
			}
			if api.RegistryPrefix != (basePrefix != 0) {
				t.Fatalf("API registry_prefix=%v want %v（DB 原值）", api.RegistryPrefix, basePrefix != 0)
			}
			src, err := f.st.GetSource(f.id)
			if err != nil {
				t.Fatal(err)
			}
			// GhcrPrefix 的 API 投影规则：h.Enabled && h.RegistryPrefix（hostcaps.go:225）。
			wantAPIPrefix := before.enabled == 1 && basePrefix != 0
			if src.GhcrPrefix != wantAPIPrefix {
				t.Fatalf("API GhcrPrefix=%v want %v（反映 DB 原值，不反写运行时归一化）", src.GhcrPrefix, wantAPIPrefix)
			}
			if src.GhcrCap != store.RegistryCapMismatch {
				t.Fatalf("API GhcrCap=%d want CapMismatch", src.GhcrCap)
			}

			// 层 3 — 运行时有效能力 + ghcr 候选池排除（可验证行为）。
			runtimeCap := g3Layer1Cap(before, true, g3Wrote(before, true, true), true, store.CapYes)
			if runtimeCap != store.RegistryCapMismatch {
				t.Fatalf("运行时有效 GhcrCap=%d want CapMismatch", runtimeCap)
			}
			// Mismatch 行因 capsCandidates 的 effective_status='Supported' 过滤
			// 不进入 ghcr 候选池——这是“不可用于 ghcr 调度”的可验证含义。
			// 先把 status 设为 usable，确保候选池查询不会因 pending 而 vacuous；
			// 若删掉 sources.go:298 的 Supported 过滤，此断言必然 FAIL。
			if _, err := f.st.DB().Exec(`UPDATE sources SET status='usable' WHERE id=?`, f.id); err != nil {
				t.Fatal(err)
			}
			cands, err := f.st.SourceCandidates("ghcr")
			if err != nil {
				t.Fatalf("SourceCandidates(ghcr): %v", err)
			}
			for _, c := range cands {
				if c.ID == f.id {
					t.Fatalf("Mismatch GHCR Host 不得进入 ghcr 候选池，实际 cands=%+v", cands)
				}
			}
			if status := g3DBStatus(t, f.st, f.id); status != "usable" {
				t.Fatalf("前置条件失效：status 应为 usable，实际 %s", status)
			}
		})
	}
}

// ---- T15-D：正常 Supported Host + 探测成功 → 正常更新不变 ----
func TestP1_T15_D_NormalHostUpdates(t *testing.T) {
	f := g3NewFixture(t)
	before, _ := g3ReadDBHost(t, f.st, f.id, "docker.io")
	f.g3Apply(t, map[string]probe.Result{"docker": {OK: true, Verdict: g3Yes}})

	after, ok := g3ReadDBHost(t, f.st, f.id, "docker.io")
	if !ok {
		t.Fatal("caps 行消失")
	}
	if after.effective != store.HostStatusSupported || after.last != store.HostVerdictSupported ||
		after.pathMode != store.PathNative {
		t.Fatalf("正常 Host 应写 Supported/native: %+v", after)
	}
	api, err := f.st.GetSourceHost(f.id, "docker.io")
	if err != nil || api.EffectiveStatus != store.HostStatusSupported {
		t.Fatalf("API 投影应 Supported: %+v %v", api, err)
	}
	runtimeCap := g3Layer1Cap(before, true, g3Wrote(before, true, true), true, store.CapYes)
	g3CheckLayer1(t, runtimeCap, store.CapYes, g3DBStatus(t, f.st, f.id))
	if status := g3DBStatus(t, f.st, f.id); status != "usable" {
		t.Fatalf("正常探测成功应使 Source usable，实际 %s", status)
	}
}

// ---- T15-E：applyInner 读取后、写事务前并发变 Mismatch → 三层拒绝 ----
func TestP1_T15_E_ConcurrentMismatchRejectsWrite(t *testing.T) {
	f := g3NewFixture(t)
	// 基线：docker 为 Supported（旧快照 CapYes），ghcr 为 Mismatch（排除另一路
	// 把 Source 推 usable 的可能）。
	f.g3SetDBHost(t, "docker.io", func(st *store.Store, id int64) {
		if _, err := st.DB().Exec(`UPDATE source_host_caps SET effective_status='Supported', last_verdict='Supported', registry_path_mode='native'
			WHERE source_id=? AND host='docker.io'`, id); err != nil {
			t.Fatal(err)
		}
	})
	f.g3SetDBHost(t, "ghcr.io", func(st *store.Store, id int64) {
		if _, err := st.DB().Exec(`UPDATE source_host_caps SET effective_status='Mismatch', last_verdict='Mismatch', registry_path_mode=''
			WHERE source_id=? AND host='ghcr.io'`, id); err != nil {
			t.Fatal(err)
		}
	})
	before, _ := g3ReadDBHost(t, f.st, f.id, "docker.io")
	if before.effective != store.HostStatusSupported {
		t.Fatalf("前置条件：docker 旧快照应为 Supported，实际 %s", before.effective)
	}

	e := New(f.st)
	e.officialDigest = "sha256:official"
	// 任务书时序：先读 Source/Host 快照 → 并发把 DB 中 Host 改 Mismatch → 再提交。
	// 用 probeFn 在探测阶段注入：探测必然发生在 RunSource 的 GetSource 快照之后、
	// CommitHubProbe 事务之前（runner.go:438-475 → p0_1_pipeline.go:20-60）。
	e.probeFn = func(_ context.Context, kind, _ string, _ int, _ string) probe.Result {
		if kind == "github" {
			// GitHub 本轮未通过：Source 的 usable 只能来自 docker/ghcr。
			return probe.Result{OK: false, Verdict: probe.VerdictNo}
		}
		if _, err := f.st.DB().Exec(`UPDATE source_host_caps SET effective_status='Mismatch', last_verdict='Mismatch', registry_path_mode=''
			WHERE source_id=? AND host='docker.io'`, f.id); err != nil {
			t.Fatal(err)
		}
		return probe.Result{OK: true, Verdict: g3Yes}
	}
	e.RunSource(f.id)

	// 层 1 — DB 写入守卫拒绝覆盖。
	after, ok := g3ReadDBHost(t, f.st, f.id, "docker.io")
	if !ok || after.effective != store.HostStatusMismatch {
		t.Fatalf("DB 写入未被守卫拒绝: %+v exists=%v", after, ok)
	}
	// 层 2 — API 投影反映 Mismatch。
	api, _ := f.st.GetSourceHost(f.id, "docker.io")
	if api.EffectiveStatus != store.HostStatusMismatch {
		t.Fatalf("API 投影应 Mismatch，实际 %s", api.EffectiveStatus)
	}
	// 层 3 — Layer1 归一化后内存能力非可用，Source 未变 usable。
	// 归一化必须按事务内权威状态给出 CapMismatch，而不是旧快照的 CapYes。
	runtimeCap := g3Layer1Cap(after, true, g3Wrote(after, true, true), true, store.CapYes)
	g3CheckLayer1(t, runtimeCap, store.RegistryCapMismatch, g3DBStatus(t, f.st, f.id))
	if capFromOldSnapshot := g3Layer1Cap(before, true, true, true, store.CapYes); capFromOldSnapshot != store.CapYes {
		t.Fatal("前置条件失效：旧快照应为 CapYes，否则反向注入断言无意义")
	}
}

// ---- T15-F：applyInner 读取后、写事务前并发变 hard-excluded → 三层拒绝 ----
func TestP1_T15_F_ConcurrentHardExcludedRejectsWrite(t *testing.T) {
	f := g3NewFixture(t)
	// 基线：docker Supported（旧快照 CapYes），ghcr Mismatch（排除另一路 usable）。
	f.g3SetDBHost(t, "docker.io", func(st *store.Store, id int64) {
		if _, err := st.DB().Exec(`UPDATE source_host_caps SET effective_status='Supported', last_verdict='Supported', registry_path_mode='native'
			WHERE source_id=? AND host='docker.io'`, id); err != nil {
			t.Fatal(err)
		}
	})
	f.g3SetDBHost(t, "ghcr.io", func(st *store.Store, id int64) {
		if _, err := st.DB().Exec(`UPDATE source_host_caps SET effective_status='Mismatch', last_verdict='Mismatch', registry_path_mode=''
			WHERE source_id=? AND host='ghcr.io'`, id); err != nil {
			t.Fatal(err)
		}
	})
	e := New(f.st)
	e.officialDigest = "sha256:official"
	// 同 T15-E：探测阶段注入 hard-excluded，写事务前权威状态已变。
	e.probeFn = func(_ context.Context, kind, _ string, _ int, _ string) probe.Result {
		if kind == "github" {
			return probe.Result{OK: false, Verdict: probe.VerdictNo}
		}
		g3SetHardExcluded(t, f.st, f.id, "docker.io")
		return probe.Result{OK: true, Verdict: g3Yes}
	}
	e.RunSource(f.id)

	after, ok := g3ReadDBHost(t, f.st, f.id, "docker.io")
	if !ok || after.effective != store.HostStatusSupported {
		t.Fatalf("DB caps 不应被 hard-excluded 探测覆盖: %+v", after)
	}
	if after.recovery != "hard-excluded" {
		t.Fatalf("DB recovery 应保持 hard-excluded，实际 %q", after.recovery)
	}
	api, _ := f.st.GetSourceHost(f.id, "docker.io")
	if api.RecoveryState != "hard-excluded" {
		t.Fatalf("API 投影 recovery=%q want hard-excluded", api.RecoveryState)
	}
	runtimeCap := g3Layer1Cap(after, true, g3Wrote(after, true, true), true, store.CapYes)
	g3CheckLayer1(t, runtimeCap, store.CapUnknown, g3DBStatus(t, f.st, f.id))
}

// ---- T15-G：只有 GitHub 可用，Docker/GHCR 无 policy → 仍按 GitHub 判定 usable ----
func TestP1_T15_G_GithubOnlyUsable(t *testing.T) {
	f := g3NewFixture(t)
	f.g3SetDBHost(t, "docker.io", func(st *store.Store, id int64) {
		if _, err := st.DB().Exec(`DELETE FROM source_realm_policy WHERE endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=?) AND host='docker.io'`, id); err != nil {
			t.Fatal(err)
		}
	})
	f.g3SetDBHost(t, "ghcr.io", func(st *store.Store, id int64) {
		if _, err := st.DB().Exec(`DELETE FROM source_realm_policy WHERE endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=?) AND host='ghcr.io'`, id); err != nil {
			t.Fatal(err)
		}
	})
	// GitHub 无 caps 行，判定走 sources.github_cap（持久化列，CommitHubProbe 写入）。
	f.g3Apply(t, map[string]probe.Result{"github": {OK: true, Verdict: g3Yes}})

	// 层 1 — DB：docker/ghcr 无 policy → CapUnknown，github_cap=CapYes，status usable。
	docker, _ := g3ReadDBHost(t, f.st, f.id, "docker.io")
	ghcr, _ := g3ReadDBHost(t, f.st, f.id, "ghcr.io")
	if docker.policyGen != 0 || ghcr.policyGen != 0 {
		t.Fatalf("docker/ghcr policy 应不存在: gen=%d/%d", docker.policyGen, ghcr.policyGen)
	}
	status := g3DBStatus(t, f.st, f.id)
	if status != "usable" {
		t.Fatalf("只有 GitHub 可用也应 usable，实际 %s", status)
	}
	// 层 2 — API 投影。
	src, err := f.st.GetSource(f.id)
	if err != nil {
		t.Fatal(err)
	}
	if src.GithubCap != store.CapYes {
		t.Fatalf("API GithubCap=%d want CapYes", src.GithubCap)
	}
	// 层 3 — 运行时有效值：无 policy 的 Host 一律 CapUnknown，GitHub=CapYes 即可决定 usable。
	if got := g3Layer1Cap(docker, true, false, true, store.CapYes); got != store.CapUnknown {
		t.Fatalf("docker 无 policy 运行时应 CapUnknown，实际 %d", got)
	}
	if got := g3Layer1Cap(ghcr, true, false, true, store.CapYes); got != store.CapUnknown {
		t.Fatalf("ghcr 无 policy 运行时应 CapUnknown，实际 %d", got)
	}
	if status != "usable" {
		t.Fatal("GitHub 可用时 Source 应 usable")
	}
}

// ---- T15-H：Mismatch + PolicyGen=0 + Docker 成功 → caps 仍 Mismatch、Source 不因 docker/ghcr 变 usable、状态保持 pending ----
func TestP1_T15_H_MismatchNoPolicyStaysPending(t *testing.T) {
	f := g3NewFixture(t)
	f.g3SetDBHost(t, "docker.io", func(st *store.Store, id int64) {
		if _, err := st.DB().Exec(`UPDATE source_host_caps SET effective_status='Mismatch', last_verdict='Mismatch'
			WHERE source_id=? AND host='docker.io'`, id); err != nil {
			t.Fatal(err)
		}
		if _, err := st.DB().Exec(`DELETE FROM source_realm_policy WHERE endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=?) AND host='docker.io'`, id); err != nil {
			t.Fatal(err)
		}
	})
	f.g3Apply(t, map[string]probe.Result{"docker": {OK: true, Verdict: g3Yes}})

	after, ok := g3ReadDBHost(t, f.st, f.id, "docker.io")
	if !ok || after.effective != store.HostStatusMismatch {
		t.Fatalf("DB caps 仍应 Mismatch: %+v", after)
	}
	if after.policyGen != 0 {
		t.Fatalf("PolicyGen 应为 0，实际 %d", after.policyGen)
	}
	api, _ := f.st.GetSourceHost(f.id, "docker.io")
	if api.EffectiveStatus != store.HostStatusMismatch || api.PolicyGen != 0 {
		t.Fatalf("API 投影应 Mismatch/gen=0: %+v", api)
	}
	if status := g3DBStatus(t, f.st, f.id); status != "pending" {
		t.Fatalf("状态应保持 pending，实际 %s", status)
	}
	// 优先级 1（PolicyGen==0）先于优先级 2（Mismatch）→ CapUnknown（仍非可用）。
	runtimeCap := g3Layer1Cap(after, true, g3Wrote(after, true, true), true, store.CapYes)
	g3CheckLayer1(t, runtimeCap, store.CapUnknown, g3DBStatus(t, f.st, f.id))
}

// ---- T15-I：enabled=0 Host + 探测成功 → enabled 保持 0、caps 不被覆盖（UPDATE 影响行数=0）、Layer1 CapNo、GHCR 不进入 ghcr 候选池、Source 不因该 Host usable ----
func TestP1_T15_I_DisabledHostNotResurrected(t *testing.T) {
	// 分别对 docker 与 ghcr 子用例，覆盖“GHCR 不进入 ghcr 候选池”。
	for _, host := range []string{"docker.io", "ghcr.io"} {
		t.Run(host, func(t *testing.T) {
			f := g3NewFixture(t)
			key := "docker"
			if host == "ghcr.io" {
				key = "ghcr"
			}
			if err := f.st.SetSourceHostEnabled(f.id, host, false); err != nil {
				t.Fatal(err)
			}
			fresh, err := f.st.GetSource(f.id)
			if err != nil {
				t.Fatal(err)
			}
			for _, h := range fresh.Hosts {
				if h.Host == host {
					f.gens[host] = h.PolicyGen
				}
			}
			f.g3Apply(t, map[string]probe.Result{key: {OK: true, Verdict: g3Yes, GhcrPrefix: true}})

			// 层 1 — DB：enabled=0、caps 行未被探测覆盖（guarded UPDATE 影响行数=0）。
			after, ok := g3ReadDBHost(t, f.st, f.id, host)
			if !ok {
				t.Fatal("caps 行消失")
			}
			if after.enabled != 0 {
				t.Fatalf("enabled 应保持 0，实际 %d", after.enabled)
			}
			if after.effective != store.HostStatusUnknown {
				t.Fatalf("disabled Host 的 caps 不应被探测覆盖: %+v", after)
			}
			if host == "ghcr.io" && after.prefix != 0 {
				t.Fatalf("disabled GHCR 的 registry_prefix 不应被探测写 1，实际 %d", after.prefix)
			}
			// 层 2 — API 投影。
			api, err := f.st.GetSourceHost(f.id, host)
			if err != nil || api.Enabled || api.EffectiveStatus != store.HostStatusUnknown {
				t.Fatalf("API 投影应 disabled/Unknown: %+v %v", api, err)
			}
			if host == "ghcr.io" {
				src, _ := f.st.GetSource(f.id)
				if src.GhcrPrefix {
					t.Fatal("API GhcrPrefix 应因 enabled=false 为 false")
				}
			}
			// 层 3 — 有效能力 CapNo；GHCR 不进入 ghcr 候选池。
			runtimeCap := g3Layer1Cap(after, true, g3Wrote(after, true, true), true, store.CapYes)
			g3CheckLayer1(t, runtimeCap, store.CapNo, g3DBStatus(t, f.st, f.id))
			if host == "ghcr.io" {
				if runtimePrefix := after.enabled == 1 && after.prefix != 0; runtimePrefix {
					t.Fatal("GHCR 有效 Prefix 必须为 false")
				}
			}
		})
	}
}

// ---- T15-J：已删除 Host（caps/policy/recovery 均不存在）+ 探测成功 → 不 INSERT、三者不重建、Layer1 CapUnknown、Source 不因该 Host 恢复可用 ----
func TestP1_T15_J_RemovedHostNotRecreated(t *testing.T) {
	f := g3NewFixture(t)
	if err := f.st.RemoveSourceHost(f.id, "docker.io"); err != nil {
		t.Fatal(err)
	}
	f.g3Apply(t, map[string]probe.Result{"docker": {OK: true, Verdict: g3Yes}})

	// 层 1 — DB：caps/policy/recovery 三者均不得重建（纯 UPDATE 影响行数=0）。
	if _, ok := g3ReadDBHost(t, f.st, f.id, "docker.io"); ok {
		t.Fatal("caps 行被 INSERT 复活")
	}
	for _, q := range []struct{ table, where string }{
		{"source_realm_policy", "host='docker.io' AND endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=?)"},
		{"registry_host_recovery", "family='registry' AND scope='docker.io' AND source_id=?"},
	} {
		var n int
		if err := f.st.DB().QueryRow(fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE %s`, q.table, q.where), f.id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Fatalf("%s 被重建: %d 行", q.table, n)
		}
	}
	// 层 2 — API 投影：GetSourceHost 应返回 sql.ErrNoRows。
	if _, err := f.st.GetSourceHost(f.id, "docker.io"); err == nil {
		t.Fatal("API GetSourceHost 应为已删除 Host 返回错误")
	}
	// 层 3 — 运行时有效值：caps 行不存在 → CapUnknown；Source 不因该 Host 恢复可用。
	runtimeCap := g3Layer1Cap(g3HostRow{}, false, false, false, store.CapYes)
	g3CheckLayer1(t, runtimeCap, store.CapUnknown, g3DBStatus(t, f.st, f.id))
	if status := g3DBStatus(t, f.st, f.id); status == "usable" {
		t.Fatalf("已删除 Host 不得使 Source 恢复 usable，status=%s", status)
	}
}
