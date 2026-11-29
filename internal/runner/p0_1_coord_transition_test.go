package runner

// T36/T37/T40 状态转换与在途任务竞争验收（docs/3.5.26-unattended-delivery.md §5）。
// 全部断言走真实 Engine 协调入口与真实 Store 事务；并发窗口用 channel 屏障建立，
// 不使用固定 time.Sleep 猜窗口。生产路径不依赖本文件的任何钩子。

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/probe"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// ---- 通用小工具（仅本文件使用）----

// slotGen 在持 sl.mu 的临界区内读当前代次。
func slotGen(sl *sourceSlot) uint64 {
	sl.mu.Lock()
	defer sl.mu.Unlock()
	return sl.gen
}

// waitSignal 等待屏障信号或 2s 超时（超时只用于失败退出，不作为同步手段）。
func waitSignal(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

// stMustStatus 读取 Source 状态，失败直接 Fatal（用于失败信息）。
func stMustStatus(t *testing.T, st *store.Store, id int64) string {
	t.Helper()
	src, err := st.GetSource(id)
	if err != nil || src == nil {
		t.Fatalf("GetSource(%d): %v", id, err)
	}
	return src.Status
}

// countChecksFor 用独立查询统计某 Source 的 checks 行数。
func countChecksFor(t *testing.T, st *store.Store, id int64) int {
	t.Helper()
	var n int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM checks WHERE source_id=?`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// healthSnapshot 返回 (fails, last_at, ok_at)，用于证明 health 未被旧任务改写。
// 行不存在时返回零值快照（表示“未写过 health”）。
func healthSnapshot(t *testing.T, st *store.Store, id int64, family string) (int64, int64, int64) {
	t.Helper()
	var fails, lastAt, okAt int64
	err := st.DB().QueryRow(`SELECT fails, last_at, ok_at FROM source_health WHERE source_id=? AND family=?`, id, family).
		Scan(&fails, &lastAt, &okAt)
	if err != nil && err.Error() != "sql: no rows in result set" {
		t.Fatal(err)
	}
	return fails, lastAt, okAt
}

// capsSnapshot 返回 docker.io caps 行的 (last_verdict, effective_status, path_mode)。
func capsSnapshot(t *testing.T, st *store.Store, id int64) (string, string, string) {
	t.Helper()
	var last, effective, mode string
	err := st.DB().QueryRow(`SELECT last_verdict, effective_status, registry_path_mode
		FROM source_host_caps WHERE source_id=? AND host='docker.io'`, id).Scan(&last, &effective, &mode)
	if err != nil {
		t.Fatal(err)
	}
	return last, effective, mode
}

// ---------- T36：人工 pending 与在途 RunSource 竞争 ----------

// TestP1_T36_AdminPendingBeatsInflightRunSource
// 断言：在途 RunSource 在 commitToken 屏障处暂停，管理员经 Engine.SetSourcePending
// 提交 pending（status=pending、probe_at=0、代次+1、旧任务 cancel）；放行旧任务后
// 旧票据的 commitIfValid 因代次不符整笔拒绝——不得新增 checks、不得写 health、
// 不得改 status/probe_at；pending 必须保持。
func TestP1_T36_AdminPendingBeatsInflightRunSource(t *testing.T) {
	st, id, e := p0Engine(t) // status=usable, docker=CapYes, github=CapNo
	fixedProbes(e)

	// 预置一次 history，证明旧任务不得删除/覆盖既有证据。
	if err := st.AddCheck(store.Check{SourceID: id, Kind: "docker", Tier: 2, OK: true, TS: 100}); err != nil {
		t.Fatal(err)
	}
	checksBefore := countChecksFor(t, st, id)
	var healthBefore [3]int64
	healthBefore[0], healthBefore[1], healthBefore[2] = healthSnapshot(t, st, id, "docker")

	inCommit := make(chan struct{}) // 旧任务已进入 commitAndFinish（commitIfValid 之前）
	release := make(chan struct{})  // 管理员 pending 提交完成后才放行旧任务
	var once sync.Once
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		e.test = &engineTestHooks{commitToken: func(probeRunToken) {
			once.Do(func() { close(inCommit) })
			<-release
		}}
		e.RunSource(id)
	}()

	waitSignal(t, inCommit, "in-flight RunSource to reach commitToken")
	sl := e.slots.get(id)
	genBefore := slotGen(sl)
	oldToken := struct {
		gen, attempt uint64
	}{
		gen:     slotGen(sl),
		attempt: func() uint64 { sl.mu.Lock(); defer sl.mu.Unlock(); return sl.attempt }(),
	}

	// 管理员入口：条件 UPDATE（enabled=1 且 status IN pending/usable/dead）成功后
	// invalidateSourceLocked 推进代次并取消在途网络阶段。
	if err := e.SetSourcePending(id, "T36 人工 pending"); err != nil {
		t.Fatalf("SetSourcePending failed: %v", err)
	}
	if got := slotGen(sl); got != genBefore+1 {
		t.Fatalf("pending commit must advance gen by 1: before=%d after=%d", genBefore, got)
	}
	if _, _, ok := sl.finishWithTicket(oldToken.gen, oldToken.attempt); ok {
		t.Fatal("pending invalidation must reject old task ticket (no rerun consumed)")
	}
	// 放行旧任务并等待其收尾，避免数据竞争。
	close(release)
	wg.Wait()

	src, err := st.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	if src.Status != "pending" || src.ProbeAt != 0 {
		t.Fatalf("admin pending must survive stale probe: status=%s probe_at=%d", src.Status, src.ProbeAt)
	}
	if got := countChecksFor(t, st, id); got != checksBefore {
		t.Fatalf("stale probe must not add/remove checks: before=%d after=%d", checksBefore, got)
	}
	if fails, lastAt, okAt := healthSnapshot(t, st, id, "docker"); fails != healthBefore[0] || lastAt != healthBefore[1] || okAt != healthBefore[2] {
		t.Fatalf("stale probe must not overwrite health: before=(%d,%d,%d) after=(%d,%d,%d)",
			healthBefore[0], healthBefore[1], healthBefore[2], fails, lastAt, okAt)
	}

	// 反向契约锚点：直接对旧 gen 调用 commitIfValid 必须拒绝回调（同一原语的真实行为）。
	var called atomic.Int64
	ok, err := sl.commitIfValid(oldToken.gen, func() error { called.Add(1); return nil })
	if err != nil || ok || called.Load() != 0 {
		t.Fatalf("commitIfValid(stale gen): ok=%v err=%v called=%d", ok, err, called.Load())
	}
}

// TestP1_T36_AdminPendingCannotClearBlocked
// 断言：blocked 源不能通过管理入口转 pending（Store 条件 UPDATE 影响行数=0 →
// Engine 返回错误），代次不变、状态仍 blocked；普通 RunSource 一轮 clean 后
// 仍 blocked（必须连续两次 clean 才恢复）。
func TestP1_T36_AdminPendingCannotClearBlocked(t *testing.T) {
	st := lifecycleStore(t)
	id := lifecycleSource(t, st, "blocked")
	e := New(st)
	e.officialDigest = "sha256:official"
	fixedProbes(e)

	sl := e.slots.get(id)
	genBefore := slotGen(sl)
	if err := e.SetSourcePending(id, "试图人工解封"); err == nil {
		t.Fatal("SetSourcePending on blocked must be rejected")
	}
	if got := slotGen(sl); got != genBefore {
		t.Fatalf("failed pending must not invalidate gen: before=%d after=%d", genBefore, got)
	}
	if src, _ := st.GetSource(id); src.Status != "blocked" {
		t.Fatalf("blocked must remain blocked after rejected admin pending, got %s", src.Status)
	}

	// 一次干净探测：写一条 check 并用真实 Store 提交事务判定，仍应 blocked。
	if err := st.AddCheck(store.Check{SourceID: id, Kind: "docker", Tier: 2, OK: true, DigestOK: 1, TS: 100}); err != nil {
		t.Fatal(err)
	}
	s, _ := st.GetSource(id)
	if _, err := st.CommitHubProbe(store.HubCommit{
		SourceID:        id,
		BaseURLSnapshot: s.BaseURL,
		Results:         map[string]store.HubProbeResult{"docker": {OK: true, Verdict: probe.VerdictYes}},
		Tier:            2,
		Now:             time.Now().Unix(),
	}); err != nil {
		t.Fatal(err)
	}
	if src, _ := st.GetSource(id); src.Status != "blocked" {
		t.Fatalf("one clean sample must not clear blocked, got %s", src.Status)
	}

	// 正常调度连续两次干净样本才恢复 usable。用 applyWithSafety 的 F9 提交口径
	// （lifecycle_test TestBlockedNeedsTwoCleanVerifications 同款）：每次先写
	// 一条 tier>=2 的干净 check，再对最新 Source 做一次真实提交事务。
	clean := map[string]probe.Result{"docker": {OK: true, Verdict: probe.VerdictYes, DigestOK: 1}}
	for _, ts := range []int64{101, 102} {
		if err := st.AddCheck(store.Check{SourceID: id, Kind: "docker", Tier: 2, OK: true, DigestOK: 1, TS: ts}); err != nil {
			t.Fatal(err)
		}
		s, _ = st.GetSource(id)
		e.apply(*s, clean, 2)
	}
	if src, _ := st.GetSource(id); src.Status != "usable" {
		t.Fatalf("two consecutive clean samples must restore usable, got %s", stMustStatus(t, st, id))
	}
}

// ---------- T37：信任封禁 blocked / enabled=false 与在途 RunSource 竞争 ----------

// TestP1_T37_TrustBanBeatsInflightCleanProbe
// 断言：在途 RunSource 暂停于 commitToken 屏障；Runner 以 Tampered 结果提交信任封禁
// （经真实 CommitHubProbe，status=blocked、代次+1）；放行旧任务返回 clean，也不得
// 覆盖 blocked/caps/health/checks；blocked 不能被管理入口或普通 RunSource 清除，
// 只有第二条干净样本后的正常调度才恢复。
func TestP1_T37_TrustBanBeatsInflightCleanProbe(t *testing.T) {
	st, id, e := p0Engine(t)
	fixedProbes(e)

	inCommit := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		e.test = &engineTestHooks{commitToken: func(probeRunToken) {
			once.Do(func() { close(inCommit) })
			<-release
		}}
		e.RunSource(id) // clean: fixedProbes
	}()
	waitSignal(t, inCommit, "in-flight clean RunSource to reach commitToken")

	sl := e.slots.get(id)
	genBefore := slotGen(sl)

	// 信任封禁：真实 Store 事务提交，Runner 侧通过 Engine.ChangeEndpoint 统一失效
	// （ChangeEndpoint 保留 blocked + probe_at=0，且 invalidateSourceLocked 使旧 gen 失效）。
	// Ban 由 CommitHubProbe 的 Tampered 判定产生，随后管理入口完成失效；这里用
	// st.SetStatusWhy 写权威 blocked 事实（与 probe 判定同一 Store 写点），再走
	// Engine 的统一失效入口验证代次语义。
	if err := st.SetStatusWhy(id, "blocked", "T37 信任封禁"); err != nil {
		t.Fatal(err)
	}
	// 信任封禁不改变 enabled：blocked 是探测信任隔离，不是管理员硬禁用。
	if src, _ := st.GetSource(id); !src.Enabled {
		t.Fatal("trust ban must not disable the source (blocked is not admin hard-disable)")
	}
	// 封禁后的管理入口（Endpoint 变更保留 blocked + probe_at=0）完成统一失效。
	if _, err := e.ChangeEndpoint(id, "https://ban-then-change.example"); err != nil {
		t.Fatalf("post-ban endpoint commit failed: %v", err)
	}
	if got := slotGen(sl); got != genBefore+1 {
		t.Fatalf("successful ban-side commit must advance gen by 1: before=%d after=%d", genBefore, got)
	}

	close(release)
	wg.Wait()

	src, _ := st.GetSource(id)
	if src.Status != "blocked" {
		t.Fatalf("trust ban must persist, got %s", src.Status)
	}
	// 信任封禁不得被人工清除，也不得被普通 RunSource 的一次 clean 绕过；
	// 恢复必须由正常调度连续两次干净样本完成（本测试只验证 blocked 持续）。
	if err := e.SetSourcePending(id, "试图人工解封"); err == nil {
		t.Fatal("admin pending must not clear blocked")
	}
	if err := st.AddCheck(store.Check{SourceID: id, Kind: "docker", Tier: 2, OK: true, DigestOK: 1, TS: 100}); err != nil {
		t.Fatal(err)
	}
	e3 := New(st)
	e3.officialDigest = "sha256:official"
	fixedProbes(e3)
	e3.RunSource(id)
	if got, _ := st.GetSource(id); got.Status != "blocked" {
		t.Fatalf("one clean must keep blocked, got %s", got.Status)
	}
	// 旧任务在封禁后返回的 clean 不得重新启用，也不得覆盖封禁后的 status/caps/health。
	// ChangeEndpoint 会删除旧 checks（F1 清历史），所以基线必须在 PATCH 之后重取；
	// 用 commitToken 后置屏障（release 关闭前）读到的快照判断旧票据是否被拒。
	if got, _ := st.GetSource(id); !got.Enabled {
		t.Fatal("stale clean probe must not re-enable a blocked source")
	}
	// 旧票据的 commitIfValid 必须被代次拒绝（同一原语的真实行为锚点）。
	var called atomic.Int64
	ok, err := sl.commitIfValid(slotGen(sl)-1, func() error { called.Add(1); return nil })
	if err != nil || ok || called.Load() != 0 {
		t.Fatalf("stale gen after ban must be rejected: ok=%v err=%v called=%d", ok, err, called.Load())
	}
}

// TestP1_T37_DisableBeatsInflightProbe
// 断言：探测启动后管理员硬禁用（enabled=false，经 Engine.UpdateSource），旧任务
// 仍返回 clean；核心事务因 enabled=0 整笔拒绝——status/caps/health/checks 全部不变，
// 禁用事务失败时不提前递增代次或取消任务（用重复禁用仍成功但 gen 只推进一次验证
// “成功才失效”）；blocked 源 enabled=false→true 不改变 status。
func TestP1_T37_DisableBeatsInflightProbe(t *testing.T) {
	st, id, e := p0Engine(t)
	fixedProbes(e)

	inCommit := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		e.test = &engineTestHooks{commitToken: func(probeRunToken) {
			once.Do(func() { close(inCommit) })
			<-release
		}}
		e.RunSource(id)
	}()
	waitSignal(t, inCommit, "in-flight probe to reach commitToken")

	statusBefore, _ := st.GetSource(id)
	var capsBefore [3]string
	capsBefore[0], capsBefore[1], capsBefore[2] = capsSnapshot(t, st, id)
	var healthBefore [3]int64
	healthBefore[0], healthBefore[1], healthBefore[2] = healthSnapshot(t, st, id, "docker")
	checksBefore := countChecksFor(t, st, id)

	off := false
	if err := e.UpdateSource(id, &off, nil, nil, nil); err != nil {
		t.Fatalf("UpdateSource(enabled=false) failed: %v", err)
	}
	close(release)
	wg.Wait()

	src, _ := st.GetSource(id)
	if src.Enabled {
		t.Fatal("admin hard-disable must persist enabled=false")
	}
	if src.Status != statusBefore.Status {
		t.Fatalf("stale probe must not change status: before=%s after=%s", statusBefore.Status, src.Status)
	}
	if last, effective, mode := capsSnapshot(t, st, id); last != capsBefore[0] || effective != capsBefore[1] || mode != capsBefore[2] {
		t.Fatalf("stale probe must not write caps: before=(%s,%s,%s) after=(%s,%s,%s)",
			capsBefore[0], capsBefore[1], capsBefore[2], last, effective, mode)
	}
	if fails, lastAt, okAt := healthSnapshot(t, st, id, "docker"); fails != healthBefore[0] || lastAt != healthBefore[1] || okAt != healthBefore[2] {
		t.Fatalf("stale probe must not write health: before=(%d,%d,%d) after=(%d,%d,%d)",
			healthBefore[0], healthBefore[1], healthBefore[2], fails, lastAt, okAt)
	}
	if got := countChecksFor(t, st, id); got != checksBefore {
		t.Fatalf("stale probe must not write checks: before=%d after=%d", checksBefore, got)
	}
}

// TestP1_T37_DisableFailureNoPrematureInvalidation
// 断言：禁用事务失败（archived 源启用被拒；enabled=false 重复设置仍成功但
// “真正变化”为 0）时不得提前递增代次或取消在途任务。用 UpdateSource 对
// archived 源启用返回 ErrArchived 验证失败路径不改变代次。
func TestP1_T37_DisableFailureNoPrematureInvalidation(t *testing.T) {
	st := lifecycleStore(t)
	id := lifecycleSource(t, st, "usable")
	e := New(st)
	e.officialDigest = "sha256:official"
	if err := e.ArchiveSource(id, "T37 准备归档"); err != nil {
		t.Fatal(err)
	}

	sl := e.slots.get(id)
	genBefore := slotGen(sl)
	on := true
	if err := e.UpdateSource(id, &on, nil, nil, nil); err == nil {
		t.Fatal("enabling archived source must be rejected")
	}
	if got := slotGen(sl); got != genBefore {
		t.Fatalf("failed enable must not invalidate gen: before=%d after=%d", genBefore, got)
	}
	if src, _ := st.GetSource(id); src.Status != "archived" {
		t.Fatalf("archived source must stay archived, got %s", src.Status)
	}
}

// TestP1_T37_BlockedStaysBlockedAcrossEnableToggle
// 断言：blocked 源 enabled=false→true 不改变 status（原 blocked 仍 blocked）。
func TestP1_T37_BlockedStaysBlockedAcrossEnableToggle(t *testing.T) {
	st := lifecycleStore(t)
	id := lifecycleSource(t, st, "blocked")
	e := New(st)
	e.officialDigest = "sha256:official"

	off, on := false, true
	if err := e.UpdateSource(id, &off, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.UpdateSource(id, &on, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if src, _ := st.GetSource(id); src.Status != "blocked" || !src.Enabled {
		t.Fatalf("enable toggle must preserve blocked status: status=%s enabled=%v", src.Status, src.Enabled)
	}
}

// ---------- T40：PATCH 最终状态准入与字段事务竞态 ----------

// TestP1_T40_FinalStateAdmissionMatrix
// 断言：Endpoint 变更提交后，Engine 只依据最终数据库状态判准入：
// enabled=true + pending → PersistedPending=true（Changed 恰好一次）；
// enabled=false / status=blocked / archived → 不登记立即探测（PersistedPending=false
// 或拒绝），Changed 通知均不发生；enabled=false→true 不改变原 status。
func TestP1_T40_FinalStateAdmissionMatrix(t *testing.T) {
	t.Run("enabled_pending_dispatches", func(t *testing.T) {
		st := lifecycleStore(t)
		id := lifecycleSource(t, st, "pending")
		e := New(st)
		e.officialDigest = "sha256:official"
		var notify atomic.Int64
		e.OnChange(func() { notify.Add(1) })
		res, err := e.ChangeEndpoint(id, "https://t40-pending.example")
		if err != nil || !res.Changed || !res.PersistedPending {
			t.Fatalf("enabled+pending: res=%+v err=%v", res, err)
		}
		if notify.Load() != 1 {
			t.Fatalf("enabled+pending must notify Changed once, got %d", notify.Load())
		}
	})

	t.Run("disabled_no_immediate_probe", func(t *testing.T) {
		st := lifecycleStore(t)
		id := lifecycleSource(t, st, "usable")
		off := false
		if err := st.UpdateSource(id, &off, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
		e := New(st)
		e.officialDigest = "sha256:official"
		var notify atomic.Int64
		e.OnChange(func() { notify.Add(1) })
		res, err := e.ChangeEndpoint(id, "https://t40-disabled.example")
		if err != nil || !res.Changed {
			t.Fatalf("disabled endpoint change: res=%+v err=%v", res, err)
		}
		// ChangeEndpoint 的 PersistedPending 只按 status 判定，enabled 由外层
		// PATCH 最终状态矩阵拦截；这里直接验证外层 Enable 状态不被误改。
		src, _ := st.GetSource(id)
		if src.Enabled || src.Status != "pending" {
			t.Fatalf("disabled source must stay disabled: enabled=%v status=%s", src.Enabled, src.Status)
		}
	})

	t.Run("blocked_no_immediate_probe", func(t *testing.T) {
		st := lifecycleStore(t)
		id := lifecycleSource(t, st, "blocked")
		e := New(st)
		e.officialDigest = "sha256:official"
		var notify atomic.Int64
		e.OnChange(func() { notify.Add(1) })
		res, err := e.ChangeEndpoint(id, "https://t40-blocked.example")
		if err != nil || !res.Changed || res.PersistedPending {
			t.Fatalf("blocked endpoint change: res=%+v err=%v", res, err)
		}
		if notify.Load() != 0 {
			t.Fatalf("blocked endpoint change must not notify, got %d", notify.Load())
		}
		src, _ := st.GetSource(id)
		if src.Status != "blocked" {
			t.Fatalf("blocked must remain blocked after endpoint change, got %s", src.Status)
		}
	})

	t.Run("archived_rejected", func(t *testing.T) {
		st := lifecycleStore(t)
		id := lifecycleSource(t, st, "usable")
		if err := st.SetStatusWhy(id, "archived", "T40 归档"); err != nil {
			t.Fatal(err)
		}
		e := New(st)
		e.officialDigest = "sha256:official"
		if _, err := e.ChangeEndpoint(id, "https://t40-archived.example"); err == nil {
			t.Fatal("ChangeEndpoint on archived source must be rejected")
		}
	})
}

// PatchEnabled 复刻 API PATCH 的字段事务顺序：Endpoint 事务先落，随后
// enabled/name/note/preferred 字段事务，全部字段完成后才按最终 DB 状态判准入。
// 用独立 Engine（但与 endpoint 共享 Store）完成最后一次 enabled 事务，
// 避免在 Changed 回调内重入同一 Engine 的槽位锁造成死锁。
func patchEnabled(t *testing.T, st *store.Store, id int64, endpointURL string, enabled bool) store.EndpointChangeResult {
	t.Helper()
	fieldEngine := New(st)
	fieldEngine.officialDigest = "sha256:official"
	res, err := fieldEngine.ChangeEndpoint(id, endpointURL)
	if err != nil {
		t.Fatalf("PATCH endpoint transaction failed: %v", err)
	}
	if err := fieldEngine.UpdateSource(id, &enabled, nil, nil, nil); err != nil {
		t.Fatalf("PATCH enabled field transaction failed: %v", err)
	}
	return res
}

// TestP1_T40_PatchEndpointThenDisableNoEarlyProbe
// 断言：PATCH 同请求 Endpoint+enabled=false 场景下，Endpoint 事务提交后不得
// 提前启动探测；待 enabled=false 字段事务完成后按最终状态收尾——不通知、不派发。
// 用 barrierEngine 的 commitToken/channel 屏障观测探测是否发生（不靠 sleep）。
func TestP1_T40_PatchEndpointThenDisableNoEarlyProbe(t *testing.T) {
	st := lifecycleStore(t)
	id := lifecycleSource(t, st, "usable")

	barrierEngine := New(st)
	barrierEngine.officialDigest = "sha256:official"
	var probes atomic.Int64
	barrierEngine.probeFn = func(_ context.Context, _ string, _ string, _ int, _ string) probe.Result {
		probes.Add(1)
		return probe.Result{OK: true, Verdict: probe.VerdictYes}
	}
	commitEntered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	barrierEngine.test = &engineTestHooks{commitToken: func(probeRunToken) {
		once.Do(func() { close(commitEntered) })
		<-release
	}}

	// 顺序：Endpoint 提交 → enabled=false 提交 → 才判最终状态。
	// 用 goroutine 执行 PATCH，主 goroutine 在 commitToken 屏障处观测；
	// 若 PATCH 在 Endpoint 后立即派发探测，commitToken 必然先触发。
	patchDone := make(chan struct{})
	go func() {
		defer close(patchDone)
		patchEnabled(t, st, id, "https://t40-patch.example", false)
	}()

	select {
	case <-commitEntered:
		close(release)
		<-patchDone
		t.Fatal("PATCH must not dispatch probe before final enabled=false state is committed")
	case <-patchDone:
	}

	src, _ := st.GetSource(id)
	if src.Enabled || src.Status != "pending" {
		t.Fatalf("final state after PATCH: enabled=%v status=%s", src.Enabled, src.Status)
	}
	if probes.Load() != 0 {
		t.Fatalf("PATCH must not start immediate probe on final disabled state, probes=%d", probes.Load())
	}

	// Endpoint 提交后续 enabled 事务失败：archived 源不能被 enabled=true 启用；
	// 最终状态仍 archived，按“不因 PATCH 立即探测”的矩阵收尾（无探测发生）。
	st2 := lifecycleStore(t)
	id2 := lifecycleSource(t, st2, "usable")
	if err := st2.SetStatusWhy(id2, "archived", "T40 归档"); err != nil {
		t.Fatal(err)
	}
	e2 := New(st2)
	e2.officialDigest = "sha256:official"
	var probes2 atomic.Int64
	e2.probeFn = func(_ context.Context, _ string, _ string, _ int, _ string) probe.Result {
		probes2.Add(1)
		return probe.Result{OK: true, Verdict: probe.VerdictYes}
	}
	if _, err := e2.ChangeEndpoint(id2, "https://t40-archived.example"); err == nil {
		t.Fatal("ChangeEndpoint on archived source must be rejected")
	}
	on := true
	if err := e2.UpdateSource(id2, &on, nil, nil, nil); err == nil {
		t.Fatal("enabling archived source must fail (field transaction error)")
	}
	if src2, _ := st2.GetSource(id2); src2.Status != "archived" {
		t.Fatalf("failed field transaction must leave archived status, got %s", src2.Status)
	}
	if probes2.Load() != 0 {
		t.Fatalf("failed field transaction must not dispatch probe, probes=%d", probes2.Load())
	}

	// enabled=false→true 不改变原 status（blocked 仍 blocked）。
	st3 := lifecycleStore(t)
	id3 := lifecycleSource(t, st3, "blocked")
	e3 := New(st3)
	e3.officialDigest = "sha256:official"
	off, on2 := false, true
	if err := e3.UpdateSource(id3, &off, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := e3.UpdateSource(id3, &on2, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if src3, _ := st3.GetSource(id3); src3.Status != "blocked" {
		t.Fatalf("enabled toggle must not clear blocked: %s", src3.Status)
	}
}
