package runner

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/probe"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// ============================================================================
// P0-1 补充验收（本轮授权 A/C-02）：
//   - A：成功提交后 Changed 恰好一次（锁外）；失败/失效路径不通知
//   - T25：回调错误传播 + 禁止重入同一 sl.mu（确定性握手，不死锁、不泄漏）
//   - T27：子 goroutine panic 注入，票据收尾恰好一次
//   - T28：Run(tier) 两阶段间 panic，Run 层 defer 清理全部 pending
//   - T33：场景⑧ RunSource GetSource 阻塞期间 Close；失效清 rerun / 周期扫描恢复独立断言
//   - T35：AddCheck/TouchProbe 独立 SQL 边界 + 失效后不新增 check / 不更新 probe_at
//         + CommitHubProbe 自身事务原子性
// ============================================================================

// ---------- A：commitAndFinish 的 Changed 通知 ----------

// A-成功：成功提交后 Changed 恰好一次，且 onChange 在 sl.mu 释放后执行。
func TestP0_1_Changed_OnceOnSuccessOutsideLock(t *testing.T) {
	_, id, e := p0Engine(t)
	fixedProbes(e)
	sl := e.slots.get(id)
	var calls atomic.Int64
	var heldOnNotify atomic.Bool
	e.OnChange(func() {
		calls.Add(1)
		if !sl.mu.TryLock() { // 若在 sl.mu 内调用 Changed，这里会立即失败（不阻塞）
			heldOnNotify.Store(true)
			return
		}
		sl.mu.Unlock()
	})
	e.RunSource(id)
	if got := calls.Load(); got != 1 {
		t.Fatalf("Changed must be called exactly once on success, got %d", got)
	}
	if heldOnNotify.Load() {
		t.Fatal("Changed must run outside sl.mu")
	}
}

// A-失败：提交错误（测试替身）时不通知。
func TestP0_1_Changed_NotOnCommitError(t *testing.T) {
	_, id, e := p0Engine(t)
	fixedProbes(e)
	var calls atomic.Int64
	e.OnChange(func() { calls.Add(1) })
	e.test = &engineTestHooks{commitErr: errors.New("test: commit failed")}
	e.RunSource(id)
	if got := calls.Load(); got != 0 {
		t.Fatalf("Changed must NOT be called on commit error, got %d", got)
	}
}

// A-失效：代次在探测期间失效时，commitIfValid 拒绝 → 不通知。
func TestP0_1_Changed_NotOnInvalidated(t *testing.T) {
	_, id, e := p0Engine(t)
	var calls atomic.Int64
	e.OnChange(func() { calls.Add(1) })
	var once atomic.Bool
	e.probeFn = func(_ context.Context, kind, _ string, _ int, _ string) probe.Result {
		if kind == "docker" && !once.Swap(true) {
			e.slots.get(id).invalidate() // 制造代次失效
		}
		return probe.Result{OK: true, Verdict: probe.VerdictYes}
	}
	e.RunSource(id)
	if got := calls.Load(); got != 0 {
		t.Fatalf("Changed must NOT be called on invalidated generation, got %d", got)
	}
}

// A-生命周期取消：关闭期间放弃提交 → 不通知。
func TestP0_1_Changed_NotOnLifecycleCancel(t *testing.T) {
	_, id, e := p0Engine(t)
	var calls atomic.Int64
	e.OnChange(func() { calls.Add(1) })
	var entered atomic.Bool
	e.probeFn = func(ctx context.Context, _ string, _ string, _ int, _ string) probe.Result {
		<-ctx.Done()
		entered.Store(true)
		return probe.Result{OK: true}
	}
	done := make(chan struct{})
	go func() { e.RunSource(id); close(done) }()
	for {
		sl := e.slots.get(id)
		sl.mu.Lock()
		inf := sl.inflight
		sl.mu.Unlock()
		if inf {
			break
		}
		time.Sleep(time.Millisecond)
	}
	e.Close()
	<-done
	if !entered.Load() {
		t.Fatal("probe must observe lifecycle cancel")
	}
	if got := calls.Load(); got != 0 {
		t.Fatalf("Changed must NOT be called during lifecycle cancel, got %d", got)
	}
}

// ---------- T25：commitIfValid 错误传播 + 禁止重入 ----------

// T25-err：回调错误原样向上传播（经 commitAndFinish 的 err 分支），错误不被吞。
func TestP1_T25_CallbackErrorPropagates(t *testing.T) {
	_, id, e := p0Engine(t)
	fixedProbes(e)
	sentinel := errors.New("test: sentinel commit error")
	e.test = &engineTestHooks{commitErr: sentinel}
	var gotErr atomic.Value
	// 直接调 commitIfValid 观察返回值（commitAndFinish 只 log，不返回）
	sl := e.slots.get(id)
	gen, _, started := sl.tryStartTicket(2)
	if !started {
		t.Fatal("tryStart should start")
	}
	committed, err := sl.commitIfValid(gen, func() error { return sentinel })
	if !committed {
		t.Fatal("valid generation must be committed=true")
	}
	gotErr.Store(err)
	if gotErr.Load().(error) != sentinel {
		t.Fatalf("error must propagate unchanged, got %v", err)
	}
	sl.finishWithTicket(gen, sl.attempt)
}

// T25-重入：真实调用生产代码 commitIfValid，在回调内用 TryLock 断言回调
// 确实运行于 sl.mu 临界区（TryLock 必失败），且回调正常返回不制造递归死锁。
func TestP1_T25_NoReentrySameSlotMutex(t *testing.T) {
	sl := &sourceSlot{}
	gen, _, started := sl.tryStartTicket(2)
	if !started {
		t.Fatal("tryStart should start")
	}
	var callbackRuns atomic.Int64
	var reentryDenied atomic.Bool
	committed, err := sl.commitIfValid(gen, func() error {
		callbackRuns.Add(1)
		// 回调在 commitIfValid 的 sl.mu 临界区内执行；重入 TryLock 必失败。
		if !sl.mu.TryLock() {
			reentryDenied.Store(true)
		} else {
			sl.mu.Unlock() // 防御性：若真拿到锁则释放，避免污染后续断言
		}
		return nil
	})
	if err != nil {
		t.Fatalf("commitIfValid should not error: %v", err)
	}
	if !committed {
		t.Fatal("valid generation must be committed=true")
	}
	if got := callbackRuns.Load(); got != 1 {
		t.Fatalf("callback must run exactly once, got %d", got)
	}
	if !reentryDenied.Load() {
		t.Fatal("callback must run under sl.mu: reentrant TryLock should fail")
	}
	// commitIfValid 返回后锁已释放：TryLock 应成功。
	if !sl.mu.TryLock() {
		t.Fatal("sl.mu must be released after commitIfValid returns")
	}
	sl.mu.Unlock()
	sl.finishWithTicket(gen, sl.attempt) // 收尾，避免影响同测试内其他断言
}

// ---------- T27：子 goroutine panic，票据收尾恰好一次 ----------

func TestP1_T27_ChildGoroutinePanicSettlesOnce(t *testing.T) {
	_, id, e := p0Engine(t)
	var settleCount atomic.Int64
	e.test = &engineTestHooks{
		childPanicForward: true,
		settleEnter:       func() { settleCount.Add(1) },
	}
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected child panic to propagate")
			}
		}()
		e.RunSource(id)
	}()
	sl := e.slots.get(id)
	sl.mu.Lock()
	inflight := sl.inflight
	sl.mu.Unlock()
	if inflight {
		t.Fatal("child panic must settle slot back to IDLE")
	}
	if got := settleCount.Load(); got != 1 {
		t.Fatalf("settle must run exactly once, got %d", got)
	}
}

// ---------- T28：Run 两阶段间 panic，Run 层 defer 清理全部 pending ----------

func TestP1_T28_RunPhasePanicSettlesAllPending(t *testing.T) {
	st := lifecycleStore(t)
	// 两个源，保证 pendings 多于一个，验证 Run 层 defer 清理全部。
	id1, err := st.AddSource(store.Source{Name: "s1", BaseURL: "https://s1.example", Status: "usable", Enabled: true, DockerCap: store.CapYes, GithubCap: store.CapNo})
	if err != nil {
		t.Fatal(err)
	}
	id2, err := st.AddSource(store.Source{Name: "s2", BaseURL: "https://s2.example", Status: "usable", Enabled: true, DockerCap: store.CapYes, GithubCap: store.CapNo})
	if err != nil {
		t.Fatal(err)
	}
	e := New(st)
	e.officialDigest = "sha256:official"
	fixedProbes(e)
	var settleCount atomic.Int64
	e.test = &engineTestHooks{
		runPhasePanic: true,
		settleEnter:   func() { settleCount.Add(1) },
	}
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected Run phase panic")
			}
		}()
		e.Run(2)
	}()
	for _, id := range []int64{id1, id2} {
		sl := e.slots.get(id)
		sl.mu.Lock()
		inflight := sl.inflight
		sl.mu.Unlock()
		if inflight {
			t.Fatalf("source %d must settle back to IDLE", id)
		}
	}
	if got := settleCount.Load(); got != 2 {
		t.Fatalf("Run layer must settle all pendings exactly once, got %d want 2", got)
	}
}

// ---------- T33：场景⑧ / 失效清 rerun / 周期扫描恢复 ----------

// 场景⑧：RunSource 在 GetSource 前阻塞期间 Close —— RunSource 返回不 panic、不泄漏，
// 租约在 Close 的 Wait 完成后释放（无 Add-before-Wait 死锁）。
func TestP1_T33_Scenario8_CloseWhileGetSourceBlocked(t *testing.T) {
	_, id, e := p0Engine(t)
	fixedProbes(e)
	entered := make(chan struct{})
	release := make(chan struct{})
	e.test = &engineTestHooks{getSourceHook: func() {
		close(entered)
		<-release // 阻塞直到测试放行
	}}
	done := make(chan struct{})
	go func() { e.RunSource(id); close(done) }()
	<-entered // RunSource 已取租约、进入 GetSource 前
	closed := make(chan struct{})
	go func() { e.Close(); close(closed) }()
	// Close 必须等待在途租约释放；此时应还没完成。
	select {
	case <-closed:
		t.Fatal("Close must wait for in-flight RunSource lease")
	case <-time.After(30 * time.Millisecond):
	}
	close(release) // 放行 GetSource
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("RunSource did not return after release")
	}
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not converge after RunSource returned")
	}
}

// (b) 失效清 rerun：在途任务合并 rerun 后 invalidate，rerun 被清除、不派发。
func TestP1_T33_InvalidateClearsRerun(t *testing.T) {
	_, id, e := p0Engine(t)
	sl := e.slots.get(id)
	_, _, started := sl.tryStartTicket(2)
	if !started {
		t.Fatal("tryStart should start")
	}
	// 显式探测请求合并 rerun（Wake inflight 分支语义）
	if rerun := markRerun(sl, 3); !rerun {
		t.Fatal("rerun should be registered")
	}
	sl.mu.Lock()
	before := sl.rerun
	sl.mu.Unlock()
	if !before {
		t.Fatal("rerun must be set before invalidate")
	}
	sl.invalidateLocked()
	sl.mu.Lock()
	after := sl.rerun
	sl.mu.Unlock()
	if after {
		t.Fatal("invalidate must clear rerun (no dispatch, no retain)")
	}
}

// (c) 周期扫描恢复：失效清 rerun 后，持久化状态（pending/probe_at=0）仍可被
// probeDue 重新发现——这是恢复的独立断言，与内存 rerun 清除分开。
func TestP1_T33_PeriodicScanRediscovery(t *testing.T) {
	st, id, e := p0Engine(t)
	sl := e.slots.get(id)
	_, _, started := sl.tryStartTicket(2)
	if !started {
		t.Fatal("tryStart should start")
	}
	sl.invalidateLocked() // 清 rerun + 代次失效

	s, err := st.GetSource(id)
	if err != nil || s == nil {
		t.Fatal(err)
	}
	// probeDue 只依赖持久化状态（status/probe_at），不依赖内存 rerun。
	if !e.probeDue(*s, time.Now().Unix(), int64(e.opt.RecoveryEvery.Seconds())) {
		t.Fatal("persisted state must allow periodic rediscovery after invalidate")
	}
}

// markRerun 是测试辅助：持 sl.mu 合并一个显式探测请求（等价 Wake inflight 分支）。
func markRerun(sl *sourceSlot, tier int) bool {
	sl.mu.Lock()
	defer sl.mu.Unlock()
	return sl.markRerunLocked(tier)
}

// ---------- T35：DB 边界 ----------

// T35-AddCheck：AddCheck 是独立 SQL（不在 CommitHubProbe 事务内），
// 用 BEFORE INSERT 触发器使其失败，核心提交仍成功（失败 check 不阻断 Tampered 信号）。
func TestP1_T35_AddCheckIndependentSQL(t *testing.T) {
	st, id, e := p0Engine(t)
	if _, err := st.DB().Exec(`CREATE TRIGGER fail_addcheck BEFORE INSERT ON checks
		BEGIN SELECT RAISE(ABORT, 'test: addcheck failure'); END;`); err != nil {
		t.Fatal(err)
	}
	// Tampered 结果在 AddCheck 失败后仍应进入独立安全信号通道并封禁。
	e.probeFn = func(_ context.Context, kind, _ string, _ int, _ string) probe.Result {
		return probe.Result{OK: true, Verdict: probe.VerdictYes, Tampered: true, Digest: "sha256:bad"}
	}
	e.RunSource(id)
	got, _ := st.GetSource(id)
	if got.Status != "blocked" {
		t.Fatalf("Tampered signal must survive AddCheck failure, status=%s", got.Status)
	}
}

// T35-TouchProbe：TouchProbe 是独立 SQL（UPDATE sources SET probe_at）；
// BEFORE UPDATE OF probe_at 触发器使其失败，不影响核心提交（P3-07 已覆盖，此处从边界角度重述）。
func TestP1_T35_TouchProbeIndependentSQL(t *testing.T) {
	st, id, e := p0Engine(t)
	if _, err := st.DB().Exec(`CREATE TRIGGER fail_touch BEFORE UPDATE OF probe_at ON sources
		BEGIN SELECT RAISE(ABORT, 'test: touch failure'); END;`); err != nil {
		t.Fatal(err)
	}
	fixedProbes(e)
	e.RunSource(id)
	// 核心提交不因 TouchProbe 失败而回退：checks 仍写入。
	if n := countChecks(t, st); n == 0 {
		t.Fatal("core commit must proceed despite TouchProbe failure")
	}
}

// T35-失效无写：失效后代次任务不新增 check、不更新 probe_at（两者分开断言）。
func TestP1_T35_InvalidateNoCheckNoProbeAt(t *testing.T) {
	st, id, e := p0Engine(t)
	before := countChecks(t, st)
	var beforeProbeAt int64
	if err := st.DB().QueryRow(`SELECT COALESCE(probe_at,0) FROM sources WHERE id=?`, id).Scan(&beforeProbeAt); err != nil {
		t.Fatal(err)
	}
	var once atomic.Bool
	e.probeFn = func(_ context.Context, kind, _ string, _ int, _ string) probe.Result {
		if kind == "docker" && !once.Swap(true) {
			e.slots.get(id).invalidate()
		}
		return probe.Result{OK: true, Verdict: probe.VerdictYes}
	}
	e.RunSource(id)
	if got := countChecks(t, st); got != before {
		t.Fatalf("invalidate must add no checks: before=%d after=%d", before, got)
	}
	var afterProbeAt int64
	if err := st.DB().QueryRow(`SELECT COALESCE(probe_at,0) FROM sources WHERE id=?`, id).Scan(&afterProbeAt); err != nil {
		t.Fatal(err)
	}
	if afterProbeAt != beforeProbeAt {
		t.Fatalf("invalidate must not update probe_at: before=%d after=%d", beforeProbeAt, afterProbeAt)
	}
}

// T35-HubCommit 原子性：CommitHubProbe 在单一 BEGIN IMMEDIATE 事务内完成核心写；
// 事务内任一写失败则整体回滚——用 BEFORE UPDATE OF status ON sources 触发器使
// setStatusConn 失败，断言 status 与 source_health 均无部分提交。
func TestP1_T35_HubCommitAtomicRollback(t *testing.T) {
	st, id, e := p0Engine(t)
	fixedProbes(e)
	// 先跑一轮，建立 source_health 基线，便于断言“失败事务不新增/不改动 health”。
	e.RunSource(id)
	statusBefore, _ := st.GetSource(id)
	var healthBefore int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM source_health WHERE source_id=?`, id).Scan(&healthBefore); err != nil {
		t.Fatal(err)
	}

	// 制造事务内 status UPDATE 失败（RAISE(ABORT) 让整条语句失败）。
	if _, err := st.DB().Exec(`CREATE TRIGGER fail_status BEFORE UPDATE OF status ON sources
		BEGIN SELECT RAISE(ABORT, 'test: status update failure'); END;`); err != nil {
		t.Fatal(err)
	}
	// 直接调用 CommitHubProbe：核心事务在 noteProbeConn 之后 setStatusConn 失败 → 回滚。
	hc := store.HubCommit{
		SourceID:        id,
		BaseURLSnapshot: statusBefore.BaseURL,
		Results:         map[string]store.HubProbeResult{"docker": {OK: true}},
		Tier:            2,
		Gens:            map[string]int64{},
		Now:             time.Now().Unix(),
	}
	_, err := st.CommitHubProbe(hc)
	if err == nil {
		t.Fatal("expected CommitHubProbe to fail on injected status error")
	}
	statusAfter, _ := st.GetSource(id)
	if statusAfter.Status != statusBefore.Status {
		t.Fatalf("failed transaction must not change status: %s -> %s", statusBefore.Status, statusAfter.Status)
	}
	var healthAfter int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM source_health WHERE source_id=?`, id).Scan(&healthAfter); err != nil {
		t.Fatal(err)
	}
	if healthAfter != healthBefore {
		t.Fatalf("failed transaction must roll back health writes: %d -> %d", healthBefore, healthAfter)
	}
}
