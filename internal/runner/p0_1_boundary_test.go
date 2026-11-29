package runner

// P0-1 实施验收测试第二批：交错注入 / 快照 / DB 边界（P1-T03/T05/T06/T10/T14/T18/T20/T35）。

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/probe"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// 统计 checks 表行数。
func countChecks(t *testing.T, st *store.Store) int {
	t.Helper()
	var n int
	if err := st.DB().QueryRow("SELECT COUNT(*) FROM checks").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// T05/T06：探测起点 gens 快照随 token 传递，提交时 HubCommit.Gens 等于起点值。
func TestP1_T05_T06_GensSnapshotCarried(t *testing.T) {
	st, id, e := p0Engine(t)
	fixedProbes(e)
	_ = st // 种子源自带 docker.io/ghcr.io host
	var captured store.HubCommit
	e.test = &engineTestHooks{hubCommit: func(hc store.HubCommit) { captured = hc }}
	e.RunSource(id)
	if captured.Gens == nil {
		t.Fatal("Gens must be non-nil snapshot (hasGens=true)")
	}
	if len(captured.Gens) == 0 {
		t.Fatal("Gens must carry probe-start hosts (seeded by AddSource)")
	}
}

// T18：无 Host 的源，gens 为空 map 非 nil（提交阶段新增 Host 不影响 token 快照）。
func TestP1_T18_NonNilEmptyGens(t *testing.T) {
	_, _, e := p0Engine(t)
	fixedProbes(e)
	// 用真实源走 collectOne，捕获提交前 token：生产路径 gens 非 nil。
	st, id, e2 := p0Engine(t)
	fixedProbes(e2)
	src, _ := st.GetSource(id)
	var tok probeRunToken
	e2.test = &engineTestHooks{commitToken: func(t probeRunToken) { tok = t }}
	p, started := e2.collectOne(*src, 2, 0, "")
	if !started {
		t.Fatal("collectOne should start")
	}
	e2.commitAndFinish(p)
	if tok.gens == nil || len(tok.gens) == 0 {
		t.Fatal("production token.gens must be non-nil with seeded hosts")
	}
	// 空快照路径：直接构造无 Hosts 的 Source 捕获 token，验证空 map 非 nil。
	empty := store.Source{ID: id, BaseURL: src.BaseURL, Status: "usable", Enabled: true,
		DockerCap: store.CapYes, GithubCap: store.CapNo, GhcrCap: store.CapNo, Hosts: nil}
	var tok2 probeRunToken
	e2.test = &engineTestHooks{commitToken: func(t probeRunToken) { tok2 = t }}
	p2, started2 := e2.collectOne(empty, 2, 0, "")
	if !started2 {
		t.Fatal("second collectOne should start after settle")
	}
	e2.commitAndFinish(p2)
	if tok2.gens == nil {
		t.Fatal("empty snapshot must be non-nil map")
	}
	if len(tok2.gens) != 0 {
		t.Fatalf("no-host Source must yield empty Gens in token, got %v", tok2.gens)
	}
	_ = e
}

// T03/T10/T14/T20/T35：探测在途 invalidate 后，检查点 2-5 全部无写。
// 在 probeFn 内（不持 sl.mu）调用 e.slots.get(id).invalidate()，制造代次失效；
// 随后 commitIfValid 应拒绝全部写点，checks 表不新增、HubCommit 不调用。
func TestP1_T14_T20_InvalidateNoWrites(t *testing.T) {
	st, id, e := p0Engine(t)
	var invoked atomic.Bool
	var hubCalled atomic.Bool
	e.probeFn = func(_ context.Context, kind, _ string, _ int, _ string) probe.Result {
		if kind == "docker" && !invoked.Swap(true) {
			// 探测进行中，管理变更使代次失效
			e.slots.get(id).invalidate()
		}
		return probe.Result{OK: true, Verdict: probe.VerdictYes}
	}
	e.test = &engineTestHooks{hubCommit: func(store.HubCommit) { hubCalled.Store(true) }}
	before := countChecks(t, st)
	e.RunSource(id)
	if got := countChecks(t, st); got != before {
		t.Fatalf("invalidate must add no check rows: before=%d after=%d", before, got)
	}
	if hubCalled.Load() {
		t.Fatal("invalidate must prevent CommitHubProbe")
	}
}

// T09/T23：提交边界只看 lifecycleCtx.Err()，不判探测子 ctx 超时；
// lifecycleCtx 取消时在途网络探测收到取消。
func TestP1_T09_T23_LifecycleCancel(t *testing.T) {
	st, id, e := p0Engine(t)
	var sawCancel atomic.Bool
	e.probeFn = func(ctx context.Context, kind, _ string, _ int, _ string) probe.Result {
		<-ctx.Done() // 等待生命周期取消
		sawCancel.Store(true)
		return probe.Result{OK: true}
	}
	done := make(chan struct{})
	go func() { e.RunSource(id); close(done) }()
	// 等探测进入后取消生命周期
	for {
		sl := e.slots.get(id)
		sl.mu.Lock()
		inf := sl.inflight
		sl.mu.Unlock()
		if inf {
			break
		}
	}
	e.Close()
	<-done
	if !sawCancel.Load() {
		t.Fatal("in-flight probe must observe lifecycle cancel")
	}
	_ = st
}

// T29：epochSnapshot 为只读快照，不写状态；预筛后 invalidate，commitIfValid 仍拒绝。
func TestP1_T29_EpochSnapshotReadOnly(t *testing.T) {
	sl := &sourceSlot{}
	gen, _, _ := sl.tryStartTicket(2)
	if got := sl.epochSnapshot(); got != gen {
		t.Fatalf("epochSnapshot should read current gen: got=%d want=%d", got, gen)
	}
	// 快照不改变状态
	if sl.attempt == 0 || !sl.inflight {
		t.Fatal("epochSnapshot must not mutate slot state")
	}
	sl.invalidateLocked()
	called := false
	sl.commitIfValid(gen, func() error { called = true; return nil })
	if called {
		t.Fatal("after invalidate, commitIfValid must reject")
	}
}
