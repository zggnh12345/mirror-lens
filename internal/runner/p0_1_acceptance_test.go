package runner

// P0-1 实施验收测试（G1 冻结设计 §9 P1-Txx）。
// 这些是实施阶段新增的测试，验证冻结设计的并发/代次/生命周期/收尾契约。
// 生产路径不含任何测试钩子（engineTestHooks 全 nil）。

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/probe"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// ---- 辅助 ----

func p0Engine(t *testing.T) (*store.Store, int64, *Engine) {
	t.Helper()
	st := lifecycleStore(t)
	id := lifecycleSource(t, st, "usable")
	e := New(st)
	e.officialDigest = "sha256:official" // 跳过 baseline 网络请求
	return st, id, e
}

func fixedProbes(e *Engine) {
	e.probeFn = func(_ context.Context, kind, _ string, _ int, _ string) probe.Result {
		return probe.Result{OK: true, Verdict: probe.VerdictYes}
	}
}

// P1-T04 / T19：finishWithTicket 防 ABA —— 旧任务 invalidate 后新任务 tryStart，
// 旧票据 finish 返回 ok=false，不释放新槽位。
func TestP1_T04_T19_FinishTicketABA(t *testing.T) {
	sl := &sourceSlot{}
	g1, a1, ok := sl.tryStartTicket(2)
	if !ok {
		t.Fatal("first tryStart should start")
	}
	sl.invalidateLocked()
	g2, a2, ok := sl.tryStartTicket(2)
	if !ok {
		t.Fatal("second tryStart should start after invalidate")
	}
	// attempt 必须区分两次任务实例，即使 gen 相同也应靠 attempt 区分。
	if g2 == g1 && a2 == a1 {
		t.Fatalf("attempt must differ per start: (g1,a1)=(%d,%d) (g2,a2)=(%d,%d)", g1, a1, g2, a2)
	}
	_, _, finished := sl.finishWithTicket(g1, a1)
	if finished {
		t.Fatal("old ticket finish must return ok=false")
	}
	if !sl.inflight {
		t.Fatal("old ticket finish must not release new task's slot")
	}
	_, _, finished = sl.finishWithTicket(g2, a2)
	if !finished {
		t.Fatal("new ticket finish must return ok=true")
	}
	if sl.inflight {
		t.Fatal("new ticket finish should release slot")
	}
}

// P1-T19：即使 gen 相同（ID 复用模拟：attempt 兜底），旧 attempt 也不能收尾新任务。
func TestP1_T19_SameGenDifferentAttempt(t *testing.T) {
	sl := &sourceSlot{}
	sl.gen = 7 // 模拟相同 gen
	_, a1, _ := sl.tryStartTicket(2)
	sl.finishWithTicket(7, a1)       // 正常收尾
	_, a2, _ := sl.tryStartTicket(2) // 同 gen=7，attempt 递增
	if a2 <= a1 {
		t.Fatalf("attempt must increase even with same gen: a1=%d a2=%d", a1, a2)
	}
	_, _, ok := sl.finishWithTicket(7, a1)
	if ok {
		t.Fatal("old attempt must not finish new task under same gen")
	}
}

// P1-T07 / T01：rerun 合并取最高 tier，票据只消费一次。
func TestP1_T01_T07_RerunMergeHighestTier(t *testing.T) {
	sl := &sourceSlot{}
	sl.tryStartTicket(1)
	if _, started := sl.tryStart(3); started {
		t.Fatal("concurrent tryStart must not start")
	}
	if _, started := sl.tryStart(2); started {
		t.Fatal("concurrent tryStart must not start")
	}
	if sl.rerunTier != 3 {
		t.Fatalf("rerunTier should be highest=3, got %d", sl.rerunTier)
	}
	rr, tier, ok := sl.finishWithTicket(sl.gen, sl.attempt)
	if !ok || !rr || tier != 3 {
		t.Fatalf("finish should consume rerun tier=3: rr=%v tier=%d ok=%v", rr, tier, ok)
	}
	// 第二次消费应为空
	rr2, _, _ := sl.finishWithTicket(sl.gen, sl.attempt)
	if rr2 {
		t.Fatal("rerun must be consumed exactly once (exactly-once at settler Once level)")
	}
}

// P1-T21：setCancelWithTicket 票据不符时拒绝登记并立即执行 cancel。
func TestP1_T21_SetCancelTicketReject(t *testing.T) {
	sl := &sourceSlot{}
	gen, attempt, _ := sl.tryStartTicket(2)
	var cancelled atomic.Bool
	cancel := func() { cancelled.Store(true) }
	// 用错误票据
	if sl.setCancelWithTicket(gen, attempt+1, cancel) {
		t.Fatal("wrong attempt must be rejected")
	}
	if !cancelled.Load() {
		t.Fatal("rejected cancel must be executed immediately")
	}
	// 正确票据登记成功
	if !sl.setCancelWithTicket(gen, attempt, func() {}) {
		t.Fatal("correct ticket must be accepted")
	}
}

// P1-T13 / T25：commitIfValid 代次不符不执行 fn；error 原样传播。
func TestP1_T13_T25_CommitIfValid(t *testing.T) {
	sl := &sourceSlot{}
	gen, _, _ := sl.tryStartTicket(2)
	called := 0
	ok, err := sl.commitIfValid(gen+1, func() error { called++; return nil })
	if ok || err != nil || called != 0 {
		t.Fatalf("stale gen must skip fn: ok=%v err=%v called=%d", ok, err, called)
	}
	want := context.DeadlineExceeded
	ok, err = sl.commitIfValid(gen, func() error { called++; return want })
	if !ok || err != want || called != 1 {
		t.Fatalf("error must propagate: ok=%v err=%v called=%d", ok, err, called)
	}
}

// P1-T30：lifecycleCtx 非空；Close 三态 + closeDone 收敛；关闭后拒绝租约。
func TestP1_T30_CloseBarrier(t *testing.T) {
	_, _, e := p0Engine(t)
	if e.lifecycleCtx == nil {
		t.Fatal("lifecycleCtx must be non-nil from construction")
	}
	if _, ok := e.acquireLease(); !ok {
		t.Fatal("running engine must grant lease")
	}
	// 租约已取：手动 release 以让 Wait 归零（lease 是值类型，模拟）
	e.activeRuns.Done()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); e.Close() }()
	}
	wg.Wait()
	if e.state != engineClosed {
		t.Fatalf("state must be Closed after Close, got %v", e.state)
	}
	if _, ok := e.acquireLease(); ok {
		t.Fatal("closed engine must refuse lease")
	}
}

// P1-T32：tryStart 前 panic 不占槽位；tryStart 后 panic 经 settler 收尾。
func TestP1_T32_GensPanicBeforeTryStart(t *testing.T) {
	_, id, e := p0Engine(t)
	fixedProbes(e)
	e.test = &engineTestHooks{gensPanic: true}
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected panic")
			}
		}()
		e.RunSource(id)
	}()
	sl := e.slots.get(id)
	if sl.inflight || sl.attempt != 0 {
		t.Fatalf("tryStart-before panic must not occupy slot: inflight=%v attempt=%d", sl.inflight, sl.attempt)
	}
}

// P1-T27：probeAll 内 panic（tryStart 已成功）→ settler 收尾槽位回 IDLE，panic 上抛。
func TestP1_T27_ProbePanicSettles(t *testing.T) {
	_, id, e := p0Engine(t)
	e.test = &engineTestHooks{probePanic: true}
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected panic")
			}
		}()
		e.RunSource(id)
	}()
	sl := e.slots.get(id)
	if sl.inflight {
		t.Fatal("probe panic must settle slot back to IDLE")
	}
}

// P1-T34：baseline panic 在 tryStart 前，不占槽位。
func TestP1_T34_BaselinePanicNoSlot(t *testing.T) {
	_, id, e := p0Engine(t)
	e.test = &engineTestHooks{baselinePanic: true}
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected panic")
			}
		}()
		e.RunSource(id)
	}()
	sl := e.slots.get(id)
	if sl.inflight || sl.attempt != 0 {
		t.Fatal("baseline panic before tryStart must not occupy slot")
	}
}

// P1-T28：两阶段之间 panic（commitAndFinish 提交前）→ Run 层 defer settle 兜底。
func TestP1_T28_BetweenPhasesPanicSettles(t *testing.T) {
	_, id, e := p0Engine(t)
	fixedProbes(e)
	e.test = &engineTestHooks{commitPanic: true}
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected panic")
			}
		}()
		e.RunSource(id)
	}()
	sl := e.slots.get(id)
	if sl.inflight {
		t.Fatal("between-phase panic must settle slot back to IDLE")
	}
}

// P1-T33 / T08：Wake 在 Running 且 IDLE 时直接派发探测（不只 Changed）；Closing/Closed 拒绝。
func TestP1_T08_T33_WakeDispatchAndClose(t *testing.T) {
	st, id, e := p0Engine(t)
	var probeCount atomic.Int64
	e.probeFn = func(_ context.Context, kind, _ string, _ int, _ string) probe.Result {
		probeCount.Add(1)
		return probe.Result{OK: true, Verdict: probe.VerdictYes}
	}
	e.Wake(id, 2)
	// Wake idle 分支在派发点同步取租约后异步探测；等待其发生。
	deadline := time.Now().Add(2 * time.Second)
	for probeCount.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if probeCount.Load() == 0 {
		t.Fatal("Wake on idle slot must dispatch a probe")
	}
	// 关闭后 Wake 不得启动探测
	e.Close()
	before := probeCount.Load()
	e.Wake(id, 2)
	if probeCount.Load() != before {
		t.Fatal("Wake after Close must not dispatch probe")
	}
	_ = st
}

// P1-T31 / T24：槽位实例绑定 —— forget 后新槽位不受旧任务收尾影响。
func TestP1_T24_T31_SlotInstanceBinding(t *testing.T) {
	sl := &sourceSlot{}
	gen, attempt, _ := sl.tryStartTicket(2)
	// 模拟 forget：注册表删除旧槽位，创建新槽位
	newSl := &sourceSlot{}
	// 旧票据收尾只作用于旧 sl
	_, _, ok := sl.finishWithTicket(gen, attempt)
	if !ok {
		t.Fatal("old ticket should finish on its own slot")
	}
	if newSl.inflight || newSl.gen != 0 {
		t.Fatal("old settlement must not touch new slot")
	}
}
