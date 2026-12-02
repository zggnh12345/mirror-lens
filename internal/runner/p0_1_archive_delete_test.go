package runner

// T38 / T39 / T43 / T44 实施验收测试（P3 改写）。
// 归档/恢复原子性、归档旧 Round 票据、自动归档与活动 Round 并发、
// 删除与在途任务/Restore 竞争。全部用并发屏障（chan/WaitGroup）制造竞争，
// 不用固定 time.Sleep 做同步；断言全部读真实 Store/Engine 状态。

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/probe"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// ---- 测试辅助 ----

// seedLifecycleState 给源注入可观测的 caps/health/health_scope/recovery 证据。
func seedLifecycleState(t *testing.T, st *store.Store, id int64, host string) {
	t.Helper()
	db := st.DB()
	now := time.Now().Unix()
	stmts := []struct {
		q  string
		ar []any
	}{
		{`UPDATE source_host_caps SET effective_status='Supported', registry_path_mode='native', last_verdict='Supported' WHERE source_id=? AND host=?`, []any{id, host}},
		{`INSERT INTO source_health(source_id,family,fails,ok_at,last_at) VALUES(?,?,?,?,?)
		   ON CONFLICT(source_id,endpoint_id,family) DO UPDATE SET fails=excluded.fails, last_at=excluded.last_at`, []any{id, "docker", 3, now, now}},
		{`INSERT INTO source_health_scope(source_id,family,scope,gen,fails,ok_at,last_at) VALUES(?,?,?,?,?,?,?)`, []any{id, "docker", host, 1, 2, now, now}},
		{`INSERT INTO registry_host_recovery(source_id,family,scope,state,gen,last_probe_at,last_success_at,next_probe_at,rec_failures,retry_failures,last_error,updated_at)
		   VALUES(?,?,?,'failed',1,?,?,?,5,2,'seeded',?)
		   ON CONFLICT(source_id,endpoint_id,family,scope) DO UPDATE SET state='failed', rec_failures=5, retry_failures=2,
		   last_error='seeded', last_probe_at=excluded.last_probe_at, last_success_at=excluded.last_success_at,
		   next_probe_at=excluded.next_probe_at, updated_at=excluded.updated_at`,
			[]any{id, "registry", host, now, now - 10, now + 100, now}},
	}
	for _, s := range stmts {
		if _, err := db.Exec(s.q, s.ar...); err != nil {
			t.Fatalf("seed lifecycle state: %v", err)
		}
	}
}

func uniqueSource(t *testing.T, st *store.Store, status, baseURL string) int64 {
	t.Helper()
	id, err := st.AddSource(store.Source{
		Name: "s", BaseURL: baseURL, Status: status, Enabled: true,
		DockerCap: store.CapYes, GithubCap: store.CapNo,
	})
	if err != nil {
		t.Fatalf("add source %s: %v", baseURL, err)
	}
	return id
}

func snapshotLifecycleEvidence(t *testing.T, st *store.Store, id int64, host string) map[string]any {
	t.Helper()
	db := st.DB()
	out := map[string]any{}
	var eff, mode string
	if err := db.QueryRow(`SELECT effective_status, registry_path_mode FROM source_host_caps WHERE source_id=? AND host=?`, id, host).Scan(&eff, &mode); err != nil {
		t.Fatal(err)
	}
	out["eff"] = eff
	out["mode"] = mode
	var hFails int
	if err := db.QueryRow(`SELECT COALESCE(MAX(fails),-1) FROM source_health WHERE source_id=? AND family='docker'`, id).Scan(&hFails); err != nil {
		t.Fatal(err)
	}
	out["health"] = hFails
	var sFails int
	if err := db.QueryRow(`SELECT COALESCE(MAX(fails),-1) FROM source_health_scope WHERE source_id=? AND family='docker' AND scope=?`, id, host).Scan(&sFails); err != nil {
		t.Fatal(err)
	}
	out["scope"] = sFails
	var state string
	var recFail, retryFail int
	if err := db.QueryRow(`SELECT COALESCE(MAX(state),'') FROM registry_host_recovery WHERE source_id=? AND family='registry' AND scope=?`, id, host).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COALESCE(MAX(rec_failures),-1), COALESCE(MAX(retry_failures),-1) FROM registry_host_recovery WHERE source_id=? AND family='registry' AND scope=?`, id, host).Scan(&recFail, &retryFail); err != nil {
		t.Fatal(err)
	}
	out["recState"] = state
	out["recFail"] = recFail
	out["retryFail"] = retryFail
	var gen int64
	if err := db.QueryRow(`SELECT policy_gen FROM source_realm_policy WHERE endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=?) AND host=?`, id, host).Scan(&gen); err != nil {
		t.Fatal(err)
	}
	out["gen"] = gen
	var events int
	if err := db.QueryRow(`SELECT COUNT(*) FROM source_events WHERE source_id=? AND kind=?`, id, store.SourceEventPolicyChange).Scan(&events); err != nil {
		t.Fatal(err)
	}
	out["events"] = events
	return out
}

func policyGenOf(t *testing.T, st *store.Store, id int64, host string) int64 {
	t.Helper()
	var g int64
	if err := st.DB().QueryRow(`SELECT policy_gen FROM source_realm_policy WHERE endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=?) AND host=?`, id, host).Scan(&g); err != nil {
		t.Fatal(err)
	}
	return g
}

func policyEventsOf(t *testing.T, st *store.Store, id int64) int {
	t.Helper()
	var n int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM source_events WHERE source_id=? AND kind=?`, id, store.SourceEventPolicyChange).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func countSourceChecks(t *testing.T, st *store.Store, id int64) int {
	t.Helper()
	var n int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM checks WHERE source_id=?`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func countHealthRows(t *testing.T, st *store.Store, id int64) int {
	t.Helper()
	var n int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM source_health WHERE source_id=?`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func countScopeRows(t *testing.T, st *store.Store, id int64) int {
	t.Helper()
	var n int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM source_health_scope WHERE source_id=?`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// T38：归档与恢复的原子性（分离两方向）。
func TestP1_T38_ArchiveRestoreAtomicity(t *testing.T) {
	const host = "docker.io"

	// ===== 方向一：Archive =====
	st := lifecycleStore(t)
	id := uniqueSource(t, st, "usable", "https://archive.example")
	e := New(st)
	e.officialDigest = "sha256:official"
	seedLifecycleState(t, st, id, host)
	before := snapshotLifecycleEvidence(t, st, id, host)
	genBefore := before["gen"].(int64)
	eventsBefore := before["events"].(int)

	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	fixedProbes(e)
	e.probeFn = func(ctx context.Context, kind, base string, tier int, expected string) probe.Result {
		if kind == "docker" {
			once.Do(func() { close(entered) })
			<-release
		}
		return probe.Result{OK: true, Verdict: probe.VerdictYes, Digest: "sha256:stale"}
	}
	var hubCalls atomic.Int64
	e.test = &engineTestHooks{hubCommit: func(store.HubCommit) { hubCalls.Add(1) }}

	runDone := make(chan struct{})
	go func() { defer close(runDone); e.RunSource(id) }()
	<-entered

	if err := e.ArchiveSource(id, "manual archive"); err != nil {
		t.Fatal(err)
	}
	close(release)
	<-runDone

	s, err := st.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != "archived" {
		t.Fatalf("Archive 后 status=%q, want archived", s.Status)
	}
	after := snapshotLifecycleEvidence(t, st, id, host)
	if got := after["gen"].(int64); got != genBefore+1 {
		t.Fatalf("Archive 必须 policy_gen+1: before=%d after=%d", genBefore, got)
	}
	if got := after["events"].(int); got != eventsBefore+1 {
		t.Fatalf("Archive 必须写一条审计事件: before=%d after=%d", eventsBefore, got)
	}
	for _, k := range []string{"eff", "mode", "health", "scope", "recState", "recFail", "retryFail"} {
		if after[k] != before[k] {
			t.Fatalf("Archive 不得改动 %s: before=%v after=%v", k, before[k], after[k])
		}
	}
	if got := countSourceChecks(t, st, id); got != 0 {
		t.Fatalf("归档后旧票据不得写 checks, got %d", got)
	}
	if hubCalls.Load() != 0 {
		t.Fatalf("归档后旧票据不得 CommitHubProbe, got %d", hubCalls.Load())
	}

	// ===== 方向二：Restore =====
	e2 := New(st)
	e2.officialDigest = "sha256:official"
	fixedProbes(e2)
	genBefore = policyGenOf(t, st, id, host)
	eventsBefore = policyEventsOf(t, st, id)

	entered2 := make(chan struct{})
	release2 := make(chan struct{})
	var once2 sync.Once
	e2.probeFn = func(ctx context.Context, kind, base string, tier int, expected string) probe.Result {
		if kind == "docker" {
			once2.Do(func() { close(entered2) })
			<-release2
		}
		return probe.Result{OK: true, Verdict: probe.VerdictYes, Digest: "sha256:stale"}
	}
	var hubCalls2 atomic.Int64
	e2.test = &engineTestHooks{hubCommit: func(store.HubCommit) { hubCalls2.Add(1) }}

	runDone2 := make(chan struct{})
	go func() { defer close(runDone2); e2.RunSource(id) }()
	<-entered2
	if err := e2.RestoreSource(id, "manual restore"); err != nil {
		t.Fatalf("RestoreSource: %v", err)
	}
	close(release2)
	<-runDone2

	s, err = st.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != "pending" {
		t.Fatalf("Restore 后 status=%q, want pending", s.Status)
	}
	if s.ProbeAt != 0 {
		t.Fatalf("Restore 后 probe_at=%d, want 0", s.ProbeAt)
	}
	restored := snapshotLifecycleEvidence(t, st, id, host)
	if got := restored["gen"].(int64); got != genBefore+1 {
		t.Fatalf("Restore 必须 policy_gen+1: before=%d after=%d", genBefore, got)
	}
	if got := restored["events"].(int); got != eventsBefore+1 {
		t.Fatalf("Restore 必须写一条审计事件: before=%d after=%d", eventsBefore, got)
	}
	if restored["eff"] != store.HostStatusUnknown {
		t.Fatalf("Restore 必须重置 caps effective_status=Unknown, got %v", restored["eff"])
	}
	if restored["mode"] != "" {
		t.Fatalf("Restore 必须清空 registry_path_mode, got %v", restored["mode"])
	}
	if got := countHealthRows(t, st, id); got != 0 {
		t.Fatalf("Restore 必须清理 source_health, got %d rows", got)
	}
	if got := countScopeRows(t, st, id); got != 0 {
		t.Fatalf("Restore 必须清理 source_health_scope, got %d rows", got)
	}
	rv, err := st.RecoveryState(id, "registry", host)
	if err != nil {
		t.Fatal(err)
	}
	if !rv.Exists || rv.State != store.RecoveryInitial || rv.RecFailures != 0 {
		t.Fatalf("Restore 必须重置 recovery: %+v", rv)
	}
	if restored["retryFail"] != 0 {
		t.Fatalf("Restore 必须重置 recovery retry_failures=0, got %v", restored["retryFail"])
	}
	if hubCalls2.Load() != 0 {
		t.Fatalf("Restore 使旧票据失效后不得 CommitHubProbe, got %d", hubCalls2.Load())
	}
}

// T39：归档 Round 成员的票据不得参与最终 consensus / 提交。
// P3 接线后 tier3 路径 B 的 Run(3) 发布 Round：管理入口 ArchiveSource 经
// roundGuard.commit 使整轮失效（方案 §2.6），因此任意成员在途归档 → 全轮
// 零 checks、零 HubCommit，历史结果保留。反向注入：去掉 barrier 独占护栏
// 或把 guard.commit 改成 abort → 存活源仍提交，本用例失败。
func TestP1_T39_ArchivedRoundTicketNotInConsensus(t *testing.T) {
	st := lifecycleStore(t)
	type src struct {
		id     int64
		digest string
		arch   bool
	}
	srcs := []src{
		{uniqueSource(t, st, "usable", "https://s0.example"), "sha256:majority", false},
		{uniqueSource(t, st, "usable", "https://s1.example"), "sha256:majority", false},
		{uniqueSource(t, st, "usable", "https://s2.example"), "sha256:stale-A", true},
		{uniqueSource(t, st, "usable", "https://s3.example"), "sha256:stale-B", true},
	}

	e := New(st)
	// 强制 tier3 路径 B（consensus 分支）：用 baseline 钩子显式返回空串，
	// 避免 baseline() 在 officialDigest 为空时发外网请求导致 CI 与本地行为分歧。
	emptyBaseline := ""
	e.officialDigest = ""
	digestByURL := make(map[string]string, len(srcs))
	for i, s := range srcs {
		digestByURL[fmt.Sprintf("https://s%d.example", i)] = s.digest
	}
	var mu sync.Mutex
	enteredURL := map[string]bool{}
	release := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(len(srcs))
	e.probeFn = func(ctx context.Context, kind, base string, tier int, expected string) probe.Result {
		if kind == "docker" {
			mu.Lock()
			if !enteredURL[base] {
				enteredURL[base] = true
				mu.Unlock()
				wg.Done()
			} else {
				mu.Unlock()
			}
			<-release
		}
		return probe.Result{OK: true, Verdict: probe.VerdictYes, Digest: digestByURL[base]}
	}
	var hubCalls atomic.Int64
	e.test = &engineTestHooks{hubCommit: func(store.HubCommit) { hubCalls.Add(1) }, baseline: &emptyBaseline}

	runDone := make(chan struct{})
	go func() { defer close(runDone); e.Run(3) }()
	allEntered := make(chan struct{})
	go func() { wg.Wait(); close(allEntered) }()
	select {
	case <-allEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for all docker probes to enter")
	}

	for _, s := range srcs {
		if s.arch {
			if err := e.ArchiveSource(s.id, "archive during tier3 round"); err != nil {
				t.Fatal(err)
			}
		}
	}
	close(release)
	<-runDone

	// 管理入口ArchiveSource 使活动 Round 失效：全体成员零写入。
	for _, s := range srcs {
		if got := countSourceChecks(t, st, s.id); got != 0 {
			t.Fatalf("source %d: Round 失效后旧票据不得写 checks, got %d", s.id, got)
		}
	}
	if hubCalls.Load() != 0 {
		t.Fatalf("Round 失效后旧票据不得 CommitHubProbe, got %d", hubCalls.Load())
	}
	// 已归档源状态仍为 archived（不是靠拒绝写入掩盖状态变更）。
	for _, s := range srcs {
		if !s.arch {
			continue
		}
		cur, err := st.GetSource(s.id)
		if err != nil || cur == nil || cur.Status != "archived" {
			t.Fatalf("archived source %d status=%+v err=%v", s.id, cur, err)
		}
	}

	// 独立的 epochSnapshot 场景：仅旧代次（sl.invalidateLocked）不使 Round
	// 失效，consensus 预筛必须把旧票排除，存活多数票 DigestOK 写回。
	st2 := lifecycleStore(t)
	type src2 struct {
		id     int64
		digest string
		stale  bool
	}
	srcs2 := []src2{
		{uniqueSource(t, st2, "usable", "https://e0.example"), "sha256:majority", false},
		{uniqueSource(t, st2, "usable", "https://e1.example"), "sha256:majority", false},
		{uniqueSource(t, st2, "usable", "https://e2.example"), "sha256:stale-A", true},
		{uniqueSource(t, st2, "usable", "https://e3.example"), "sha256:stale-B", true},
	}
	e2 := New(st2)
	// 同第一场景：显式注入空 baseline，确保走 consensus 分支，不依赖外网。
	e2.officialDigest = ""
	e2.test = &engineTestHooks{baseline: &emptyBaseline}
	digestByURL2 := make(map[string]string, len(srcs2))
	for i, s := range srcs2 {
		digestByURL2[fmt.Sprintf("https://e%d.example", i)] = s.digest
	}
	var mu2 sync.Mutex
	entered2 := map[string]bool{}
	wg2 := sync.WaitGroup{}
	wg2.Add(len(srcs2))
	release2 := make(chan struct{})
	e2.probeFn = func(ctx context.Context, kind, base string, tier int, expected string) probe.Result {
		if kind == "docker" {
			mu2.Lock()
			if !entered2[base] {
				entered2[base] = true
				mu2.Unlock()
				wg2.Done()
			} else {
				mu2.Unlock()
			}
			<-release2
		}
		return probe.Result{OK: true, Verdict: probe.VerdictYes, Digest: digestByURL2[base]}
	}
	runDone2 := make(chan struct{})
	go func() { defer close(runDone2); e2.Run(3) }()
	allEntered2 := make(chan struct{})
	go func() { wg2.Wait(); close(allEntered2) }()
	select {
	case <-allEntered2:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for epochSnapshot scenario probes")
	}
	for _, s := range srcs2 {
		if s.stale {
			sl := e2.slots.get(s.id)
			sl.mu.Lock()
			sl.invalidateLocked() // 仅推进代次，不触碰 Round（模拟缓存失效）
			sl.mu.Unlock()
		}
	}
	close(release2)
	<-runDone2
	for _, s := range srcs2 {
		if s.stale {
			if got := countSourceChecks(t, st2, s.id); got != 0 {
				t.Fatalf("stale source %d must not write checks, got %d", s.id, got)
			}
			continue
		}
		var digestOK int
		if err := st2.DB().QueryRow(`SELECT digest_ok FROM checks WHERE source_id=? AND kind='docker' ORDER BY id DESC LIMIT 1`, s.id).Scan(&digestOK); err != nil {
			t.Fatalf("surviving source %d must have a check: %v", s.id, err)
		}
		if digestOK != 1 {
			t.Fatalf("surviving source %d DigestOK=%d, want 1 (majority consensus)", s.id, digestOK)
		}
	}
}

// T43：Engine.ArchiveStale 自动归档与活动 Round 并发；逐 Source 串行不持多槽；
// 事务内 status_at 双条件复核；失败注入零副作用。
func TestP1_T43_AutoArchiveConcurrentRound(t *testing.T) {
	const host = "docker.io"
	st := lifecycleStore(t)
	id := uniqueSource(t, st, "dead", "https://auto-archive.example")
	if err := st.SetStatusWhy(id, "dead", "seed dead"); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	if _, err := st.DB().Exec(`UPDATE sources SET status_at=? WHERE id=?`, now-100, id); err != nil {
		t.Fatal(err)
	}
	seedLifecycleState(t, st, id, host)
	before := snapshotLifecycleEvidence(t, st, id, host)

	e := New(st)
	e.officialDigest = "sha256:official"
	fixedProbes(e)
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	e.probeFn = func(ctx context.Context, kind, base string, tier int, expected string) probe.Result {
		if kind == "docker" {
			once.Do(func() { close(entered) })
			<-release
		}
		return probe.Result{OK: true, Verdict: probe.VerdictYes}
	}
	var hubCalls atomic.Int64
	e.test = &engineTestHooks{hubCommit: func(store.HubCommit) { hubCalls.Add(1) }}

	runDone := make(chan struct{})
	go func() { defer close(runDone); e.RunSource(id) }()
	<-entered

	// 并发归档：走 P3 新入口 e.ArchiveStale（逐 Source + 单源事务 + 护栏）。
	n, err := e.ArchiveStale(time.Unix(now, 0).Add(14 * 24 * time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("ArchiveStale: n=%d, want 1", n)
	}
	close(release)
	<-runDone

	s, err := st.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != "archived" {
		t.Fatalf("auto archive: status=%q want archived", s.Status)
	}
	after := snapshotLifecycleEvidence(t, st, id, host)
	if after["gen"].(int64) != before["gen"].(int64)+1 {
		t.Fatalf("ArchiveStale 必须 policy_gen+1: before=%v after=%v", before["gen"], after["gen"])
	}
	if after["events"].(int) != before["events"].(int)+1 {
		t.Fatalf("ArchiveStale 必须写审计事件: before=%v after=%v", before["events"], after["events"])
	}
	for _, k := range []string{"eff", "mode", "health", "scope", "recState", "recFail", "retryFail"} {
		if after[k] != before[k] {
			t.Fatalf("ArchiveStale 不得清理 %s: before=%v after=%v", k, before[k], after[k])
		}
	}
	if got := countSourceChecks(t, st, id); got != 0 {
		t.Fatalf("自动归档后旧票据不得写 checks, got %d", got)
	}
	if hubCalls.Load() != 0 {
		t.Fatalf("自动归档后旧票据不得 CommitHubProbe, got %d", hubCalls.Load())
	}

	// status_at 双条件：新鲜 dead 源不得被归档（事务内复核）。
	st2 := lifecycleStore(t)
	id2 := uniqueSource(t, st2, "dead", "https://fresh-dead.example")
	if _, err := st2.DB().Exec(`UPDATE sources SET status_at=? WHERE id=?`, now, id2); err != nil {
		t.Fatal(err)
	}
	e2 := New(st2)
	if n2, err := e2.ArchiveStale(time.Unix(now-1, 0)); err != nil || n2 != 0 {
		t.Fatalf("fresh dead source must not be archived: n=%d err=%v", n2, err)
	}
	s2, _ := st2.GetSource(id2)
	if s2.Status != "dead" {
		t.Fatalf("fresh dead source status=%q, want dead", s2.Status)
	}

	// 逐 Source 串行：一个 Source 的 Store tx 阻塞期间，另一 Source 的
	// sl.mu.TryLock() 必须成功（证明不一次持多槽）。
	st3 := lifecycleStore(t)
	a := uniqueSource(t, st3, "dead", "https://multi-a.example")
	c := uniqueSource(t, st3, "dead", "https://multi-c.example")
	b := uniqueSource(t, st3, "usable", "https://multi-b.example")
	if _, err := st3.DB().Exec(`UPDATE sources SET status_at=? WHERE id IN (?,?)`, now-100, a, c); err != nil {
		t.Fatal(err)
	}
	// 在途任务持有 B 的槽位：ArchiveStale 处理 A/C 时不得触碰 B 的槽位，
	// TryLock 必须立即成功（证明不一次持多槽、不遍历其他 Source）。
	e3 := New(st3)
	e3.officialDigest = "sha256:official"
	fixedProbes(e3)
	enteredB := make(chan struct{})
	releaseB := make(chan struct{})
	var onceB sync.Once
	e3.probeFn = func(ctx context.Context, kind, base string, tier int, expected string) probe.Result {
		if kind == "docker" && base == "https://multi-b.example" {
			onceB.Do(func() { close(enteredB) })
			<-releaseB
		}
		return probe.Result{OK: true, Verdict: probe.VerdictYes}
	}
	runBDone := make(chan struct{})
	go func() { defer close(runBDone); e3.RunSource(b) }()
	<-enteredB
	slB := e3.slots.get(b)
	locked := make(chan bool, 1)
	go func() { locked <- slB.mu.TryLock() }()
	select {
	case got := <-locked:
		if !got {
			t.Fatal("另一 Source 的 sl.mu 被持有：ArchiveStale 一次持多槽")
		}
		slB.mu.Unlock()
	case <-time.After(2 * time.Second):
		t.Fatal("TryLock 卡住：疑似跨槽位死锁")
	}
	close(releaseB)
	<-runBDone
	if n3, err := e3.ArchiveStale(time.Unix(now, 0).Add(14 * 24 * time.Hour)); err != nil || n3 != 2 {
		t.Fatalf("ArchiveStale multi-source: n=%d err=%v, want 2", n3, err)
	}

	// 失败注入：policy bump trigger 使单源事务回滚；Engine 侧状态与内存均不变。
	st4 := lifecycleStore(t)
	id4 := uniqueSource(t, st4, "dead", "https://fail-archive.example")
	if _, err := st4.DB().Exec(`UPDATE sources SET status_at=? WHERE id=?`, now-100, id4); err != nil {
		t.Fatal(err)
	}
	if _, err := st4.DB().Exec(`CREATE TRIGGER fail_policy_bump_p3 BEFORE UPDATE ON source_realm_policy
		BEGIN SELECT RAISE(ABORT, 'inject policy bump'); END`); err != nil {
		t.Fatal(err)
	}
	e4 := New(st4)
	genBefore4 := e4.slots.get(id4).gen
	if _, err := e4.ArchiveStale(time.Unix(now, 0).Add(14 * 24 * time.Hour)); err == nil {
		t.Fatal("policy bump 失败时 ArchiveStale 必须返回错误")
	}
	s4, _ := st4.GetSource(id4)
	if s4.Status != "dead" || s4.StatusAt != now-100 {
		t.Fatalf("失败后状态必须原样回滚: status=%s status_at=%d", s4.Status, s4.StatusAt)
	}
	if got := e4.slots.get(id4).gen; got != genBefore4 {
		t.Fatalf("事务失败不得推进 gen: before=%d after=%d", genBefore4, got)
	}
}

// T44：删除与在途任务/Restore 竞争；CleanupArchived 双条件复核。
func TestP1_T44_DeleteVsInFlightAndRestore(t *testing.T) {
	const host = "docker.io"

	// ===== 场景一：DeleteSource 与在途任务竞争 =====
	st := lifecycleStore(t)
	id := uniqueSource(t, st, "usable", "https://delete.example")
	e := New(st)
	e.officialDigest = "sha256:official"
	seedLifecycleState(t, st, id, host)
	slBefore := e.slots.get(id)
	slBefore.mu.Lock()
	genBefore := slBefore.gen
	slBefore.mu.Unlock()

	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	fixedProbes(e)
	e.probeFn = func(ctx context.Context, kind, base string, tier int, expected string) probe.Result {
		if kind == "docker" {
			once.Do(func() { close(entered) })
			<-release
		}
		return probe.Result{OK: true, Verdict: probe.VerdictYes}
	}
	var hubCalls atomic.Int64
	e.test = &engineTestHooks{hubCommit: func(store.HubCommit) { hubCalls.Add(1) }}

	runDone := make(chan struct{})
	go func() { defer close(runDone); e.RunSource(id) }()
	<-entered

	if err := e.DeleteSource(id); err != nil {
		t.Fatalf("DeleteSource: %v", err)
	}
	close(release)
	<-runDone

	// 3.5.27：DeleteSource 语义为退役，不物理删除；行保留、默认列表不可见。
	var retired int
	if err := st.DB().QueryRow(`SELECT retired FROM sources WHERE id=?`, id).Scan(&retired); err != nil {
		t.Fatalf("退役后源行应保留: %v", err)
	}
	if retired != 1 {
		t.Fatalf("DeleteSource 后 retired 应为 1，得到 %d", retired)
	}
	list, lerr := st.ListSources()
	if lerr != nil {
		t.Fatal(lerr)
	}
	for _, x := range list {
		if x.ID == id {
			t.Fatal("DeleteSource 后退役 Node 不得出现在默认列表")
		}
	}
	slAfter := e.slots.get(id)
	if slAfter == slBefore {
		t.Fatal("DeleteSource 后必须 Forget 槽位：get 应返回全新实例")
	}
	slBefore.mu.Lock()
	newGenOnOld := slBefore.gen
	slBefore.mu.Unlock()
	if newGenOnOld != genBefore+1 {
		t.Fatalf("DeleteSource 必须使旧槽位 gen+1: before=%d after=%d", genBefore, newGenOnOld)
	}
	if hubCalls.Load() != 0 {
		t.Fatalf("删除后旧票据不得 CommitHubProbe, got %d", hubCalls.Load())
	}

	// ===== 场景二：e.CleanupArchived 与 Restore 竞争，双条件复核 =====
	st2 := lifecycleStore(t)
	id2 := uniqueSource(t, st2, "archived", "https://cleanup.example")
	if _, err := st2.DB().Exec(`UPDATE sources SET status='archived', status_at=? WHERE id=?`,
		time.Now().Add(-48*time.Hour).Unix(), id2); err != nil {
		t.Fatal(err)
	}
	before := time.Now().Add(-24 * time.Hour).Unix()

	e2 := New(st2)
	e2.officialDigest = "sha256:official"
	if err := e2.RestoreSource(id2, "restore before cleanup"); err != nil {
		t.Fatalf("RestoreSource: %v", err)
	}
	s2, err := st2.GetSource(id2)
	if err != nil {
		t.Fatal(err)
	}
	if s2.Status != "pending" {
		t.Fatalf("Restore 后 status=%q, want pending", s2.Status)
	}
	if s2.StatusAt <= before {
		t.Fatalf("Restore 后 status_at=%d 必须 > before=%d", s2.StatusAt, before)
	}
	// 旧 before 必须跳过（status 条件与 status_at 条件均必要）。
	if n, err := e2.CleanupArchived(time.Unix(before, 0)); err != nil || n != 0 {
		t.Fatalf("已恢复源不得被过期 CleanupArchived 删除: n=%d err=%v", n, err)
	}
	if _, err := st2.GetSource(id2); err != nil {
		t.Fatal("恢复后的源被误删")
	}

	// 再次归档（status_at 更新到"现在"），旧 before 依然不能删。
	if err := e2.ArchiveSource(id2, "re-archive"); err != nil {
		t.Fatal(err)
	}
	s3, err := st2.GetSource(id2)
	if err != nil {
		t.Fatal(err)
	}
	if s3.Status != "archived" || s3.StatusAt <= before {
		t.Fatalf("re-archive: status=%q status_at=%d, want archived with status_at>%d", s3.Status, s3.StatusAt, before)
	}
	if n, err := e2.CleanupArchived(time.Unix(before, 0)); err != nil || n != 0 {
		t.Fatalf("新 status_at>before 的归档源不得被旧 CleanupArchived 删除: n=%d err=%v", n, err)
	}
	if _, err := st2.GetSource(id2); err != nil {
		t.Fatal("新归档源被旧 CleanupArchived 误删")
	}
	// 用"现在+1"作为 before 才能删——证明 status_at<=before 条件真实有效。
	if n, err := e2.CleanupArchived(time.Now().Add(time.Second)); err != nil || n != 1 {
		t.Fatalf("status_at<=before 的归档源应被清理: n=%d err=%v", n, err)
	}
	if _, err := st2.GetSource(id2); err == nil {
		t.Fatal("CleanupArchived 后源仍存在")
	}
	// forget：清理后 get 返回全新槽位（旧槽位已被遗忘）。
	sl2After := e2.slots.get(id2)
	sl2After.mu.Lock()
	g := sl2After.gen
	sl2After.mu.Unlock()
	if g != 0 {
		t.Fatalf("CleanupArchived 后槽位应被 Forget 并重建为零代次，got gen=%d", g)
	}
}
