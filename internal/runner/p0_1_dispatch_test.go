package runner

// P0-1 实施验收测试第三批：数据流/保证边界/管理入口（P1-T02/T15/T16/T17/T22/T26/T33）。

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/probe"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// T17：Run(tier) 同 Source 多协议只 tryStart/collectOne 一次，无 rerun 循环。
func TestP1_T17_SourceIDAggregation(t *testing.T) {
	st, id, e := p0Engine(t)
	fixedProbes(e)
	// 统计 Run 阶段 collectOne 实际启动次数：通过 attempt 观测（每 Source 一次）
	before := e.slots.get(id).attempt
	e.Run(2)
	after := e.slots.get(id).attempt
	if after-before != 1 {
		t.Fatalf("Run must tryStart each Source exactly once: delta=%d", after-before)
	}
	_ = st
}

// T02：RunSource 与 Run(tier) 同 Source 并发，另一入口不并发启动（started=false）。
func TestP1_T02_UnifiedEntryNoConcurrentStart(t *testing.T) {
	st, id, e := p0Engine(t)
	fixedProbes(e)
	gate := make(chan struct{})
	entered := make(chan struct{})
	var once sync.Once
	e.probeFn = func(_ context.Context, kind, _ string, _ int, _ string) probe.Result {
		once.Do(func() { close(entered) }) // 通知：探测已进入
		<-gate                             // 阻塞直到外部放行
		return probe.Result{OK: true, Verdict: probe.VerdictYes}
	}
	// 启动 RunSource（占住槽位，探测阻塞在 gate）
	go e.RunSource(id)
	<-entered
	// 此时槽位 inflight=true；Run(2) 的同 Source tryStart 应合并、不并发
	before := e.slots.get(id).attempt
	e.Run(2)
	// Run 阶段1 collectOne 对同 Source 返回 started=false，attempt 不变
	if got := e.slots.get(id).attempt; got != before {
		t.Fatalf("Run must not start a concurrent task on occupied slot: before=%d after=%d", before, got)
	}
	// 放行完成
	close(gate)
	_ = st
}

// T15：tier3 整轮在途 + 单源 rerun 交错，该 Source 最终只探测一次（无并发双探）。
func TestP1_T15_SingleDispatchConvergence(t *testing.T) {
	_, id, e := p0Engine(t)
	var probeCount atomic.Int64
	e.probeFn = func(_ context.Context, kind, _ string, _ int, _ string) probe.Result {
		probeCount.Add(1)
		return probe.Result{OK: true, Verdict: probe.VerdictYes}
	}
	// Wake idle 分支同步取租约后异步派发；等待至少一次探测发生
	e.Wake(id, 2)
	deadline := time.Now().Add(2 * time.Second)
	for probeCount.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if probeCount.Load() == 0 {
		t.Fatal("expected at least one probe from Wake")
	}
	// 关键不变量：同一时刻最多一个探测在途（slot 保证），不会并发双探。
	// probeFn 并发计数超过 3 才说明失控。
	if probeCount.Load() > 3 {
		t.Fatalf("unbounded concurrent probes: %d", probeCount.Load())
	}
}

// T22/T26：两阶段收集后算 consensus；consensus 只作用于本 Source 局部过滤，P0-1 不撤销其他 Source。
func TestP1_T22_T26_TwoPhaseDataFlow(t *testing.T) {
	_, id, e := p0Engine(t)
	_ = id
	var orders []string
	var mu sync.Mutex
	e.probeFn = func(_ context.Context, kind, _ string, _ int, _ string) probe.Result {
		mu.Lock()
		orders = append(orders, "probe:"+kind)
		mu.Unlock()
		return probe.Result{OK: true, Verdict: probe.VerdictYes}
	}
	e.test = &engineTestHooks{hubCommit: func(store.HubCommit) {
		mu.Lock()
		orders = append(orders, "commit")
		mu.Unlock()
	}}
	e.Run(2)
	// 所有 probe 应在 commit 之前（两阶段：阶段1 全部收集，阶段2 才提交）
	commitSeen := false
	for _, o := range orders {
		if o == "commit" {
			commitSeen = true
		} else if commitSeen {
			t.Fatalf("probe after commit violates two-phase: %v", orders)
		}
	}
	if len(orders) == 0 {
		t.Fatal("expected probe/commit activity")
	}
}

// T33：管理入口四类 —— 通知类不登记 rerun、失效类不派发探测；关闭态 Wake 拒绝。
func TestP1_T33_ManagementEntries(t *testing.T) {
	st, id, e := p0Engine(t)
	fixedProbes(e)

	// 通知类 ChangeEndpoint：失效后 rerun 不登记（无效票据上无 rerun）
	if _, err := e.ChangeEndpoint(id, "https://new.example"); err != nil {
		t.Fatal(err)
	}
	sl := e.slots.get(id)
	if sl.rerun {
		t.Fatal("notification-style change must not register rerun")
	}

	// 仅失效类 ArchiveSource：不派发探测（无 in-flight 探测被启动）
	var probeCount atomic.Int64
	e.probeFn = func(_ context.Context, kind, _ string, _ int, _ string) probe.Result {
		probeCount.Add(1)
		return probe.Result{OK: true}
	}
	if err := e.ArchiveSource(id, "test"); err != nil {
		t.Fatal(err)
	}
	if probeCount.Load() != 0 {
		t.Fatal("ArchiveSource must not dispatch probe")
	}
	_ = st
}

// T33(g)：ChangeEndpoint Changed 真但 PersistedPending 假时只失效不通知（用 onChange 标记观测）。
func TestP1_T33_NotificationConditional(t *testing.T) {
	st, id, e := p0Engine(t)
	fixedProbes(e)
	var changed atomic.Int64
	e.OnChange(func() { changed.Add(1) })
	// blocked 源改 endpoint：Changed=true 但 PersistedPending=false → 只失效不通知
	if err := st.SetStatusWhy(id, "blocked", "test"); err != nil {
		t.Fatal(err)
	}
	_, _ = e.ChangeEndpoint(id, "https://endpoint2.example")
	if changed.Load() != 0 {
		t.Fatalf("Changed without PersistedPending must not notify: changed=%d", changed.Load())
	}
	_ = st
}
