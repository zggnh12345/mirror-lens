package runner

import (
	"sync"

	"github.com/zggnh12345/mirror-lens/internal/probe"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// p0_1_engine.go — P0-1 实施：Engine 生命周期、统一租约、任务票据与收尾器。
// 严格遵循 G1 冻结设计 §1.3(DR4/DR5/DR6)、§2、§4.1。

// lease 是 P0-1 §1.3 DR6-01 的统一任务租约。它显式持有所属 Engine，
// release() 通过它调用 activeRuns.Done()，不依赖外层变量（DR7-03）。
// 单一所有权：不复制、不并发对同一实例调用 release（DR8-05）。
type lease struct {
	eng      *Engine
	released bool // 仅防同一实例顺序重复释放；非并发安全多所有者原语
}

// acquireLease 在同一个 e.mu 临界区检查 state==Running 并 activeRuns.Add(1)，
// 建立严格的 Add-before-Wait 顺序（DR5-02 / DR6-01）。Closing/Closed 一律拒绝。
func (e *Engine) acquireLease() (lease, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state != engineRunning {
		return lease{}, false
	}
	e.activeRuns.Add(1)
	return lease{eng: e, released: false}, true
}

// release 恰好一次释放租约（activeRuns.Done）。
func (l *lease) release() {
	if l != nil && l.eng != nil && !l.released {
		l.released = true
		l.eng.activeRuns.Done()
	}
}

// Close 是 Engine 唯一生命周期终止入口（DR5-01）。三态 Running→Closing→Closed
// + closeDone 完成屏障；任何一次 Close 返回都代表关闭收敛完成。
func (e *Engine) Close() {
	e.mu.Lock()
	if e.state == engineRunning {
		e.state = engineClosing
		e.mu.Unlock()
		// 锁外执行 cancel 与 Wait，避免与 activeRuns.Add 死锁（Add-before-Wait）。
		e.lifecycleCancel()
		e.activeRuns.Wait()
		e.mu.Lock()
		e.state = engineClosed
		close(e.closeDone)
		e.mu.Unlock()
		return
	}
	// 后续 Close：无论观察到 Closing 还是 Closed，一律等 closeDone 再返回。
	e.mu.Unlock()
	<-e.closeDone
}

// probeRunToken 是 P0-1 §2.1 随结果传递的不可变任务身份（进程内，不落 Schema）。
type probeRunToken struct {
	sourceID int64
	runGen   uint64
	attempt  uint64
	baseURL  string
	gens     map[string]int64 // 非 nil；空快照须为 map[string]int64{}（F-13）
	hasGens  bool
	tier     int
	round    roundTicket // 原 roundHint 退役：随任务传递的 Round 成员票据（非 Round 路径为零值）
}

// probeOutcome 是 P0-1 §2.2 探测结果与其身份绑定。
type probeOutcome struct {
	token   probeRunToken
	results map[string]probeResultWithKind
}

// probeResultWithKind 把一个协议结果与其 kind 绑定（供 consensus 过滤 docker 票）。
type probeResultWithKind struct {
	kind string
	res  probe.Result
}

// settler 绑定捕获的 sl 实例与 token；Once 保证恰好一次收尾（DR2-01/DR2-05）。
// DR7-02：settler 不持有、不释放租约；租约由父方法 defer 持有。
type settler struct {
	sl    *sourceSlot
	token probeRunToken
	once  sync.Once
}

// settle 恰好一次执行票据保护的 finishWithTicket；ok&&rerun 时在 sl.mu 外
// dispatchRerun（内部同步 acquireLease 后再起 goroutine，DR6-02）。
func (s *settler) settle(e *Engine) {
	if s == nil || s.sl == nil {
		return
	}
	s.once.Do(func() {
		if e.test != nil && e.test.settleEnter != nil {
			e.test.settleEnter() // T27/T28：Once 内恰好一次
		}
		rerun, rt, ok := s.sl.finishWithTicket(s.token.runGen, s.token.attempt)
		if ok && rerun {
			e.dispatchRerun(s.token.sourceID, rt)
		}
	})
}

// pending 是 collectOne 阶段1的产出：携带槽位、Source、token、结果与收尾器。
type pending struct {
	sl      *sourceSlot
	src     store.Source
	token   probeRunToken
	outcome probeOutcome
	settler *settler
}

// launchProbe 是 Wake idle 分支的独立根入口：派发点同步取租约（DR6-02），
// 成功后才起 goroutine 执行完整探测并在结束时释放子租约。Closing/Closed
// 取不到租约时丢弃内存信号，靠持久化状态 + 周期扫描兜底。
func (e *Engine) launchProbe(id int64, tier int) {
	l, ok := e.acquireLease() // 派发点同步取子租约
	if !ok {
		return
	}
	go func(l lease) {
		defer l.release()
		s, err := e.st.GetSource(id)
		if err != nil || s == nil {
			return
		}
		expected := ""
		if tier >= 2 {
			expected = e.baseline(e.lifecycleCtx)
		}
		p, started := e.collectOne(*s, tier, 0, expected)
		if !started {
			return
		}
		defer p.settler.settle(e)
		e.commitAndFinish(p)
	}(l)
}

// dispatchRerun 是 P0-1 §7.2/§7.5 的 per-Source rerun 唯一派发点。
// DR6-02：在派发点同步 acquireLease()（子租约）成功后才起 goroutine，
// 子租约交给 goroutine 并在收尾后 release。Closing/Closed 取不到租约则
// 丢弃内存 rerun 信号（靠持久化状态 + 周期扫描兜底）。
func (e *Engine) dispatchRerun(id int64, tier int) {
	l, ok := e.acquireLease() // 派发点同步取子租约；禁止放进 goroutine 内
	if !ok {
		return
	}
	go func(l lease) {
		defer l.release() // 子租约覆盖 rerun 完整执行，晚于收尾 defer
		s, err := e.st.GetSource(id)
		if err != nil {
			return
		}
		// rerun 是新的一次完整探测：重新读取最新 Source（已在上方 GetSource），
		// 用 lifecycleCtx 派生 baseline（P0-1 统一 parent），不复用旧结果。
		expected := ""
		if tier >= 2 {
			expected = e.baseline(e.lifecycleCtx)
		}
		p, started := e.collectOne(*s, tier, 0, expected)
		if !started {
			return
		}
		defer p.settler.settle(e) // 覆盖 collectOne 之后任一 panic
		e.commitAndFinish(p)
	}(l)
}
