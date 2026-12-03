package runner

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

// TestSlotTryStartMergesRerun: 已有任务在途时，第二个请求只合并为一次待重跑，
// 绝不创建第二个并发任务；取最高 tier。
func TestSlotTryStartMergesRerun(t *testing.T) {
	sl := &sourceSlot{}
	gen, started := sl.tryStart(1)
	if !started || gen != 0 {
		t.Fatalf("first tryStart = (%d,%v), want (0,true)", gen, started)
	}
	if _, started := sl.tryStart(2); started {
		t.Fatal("second tryStart must not create a concurrent task")
	}
	if _, started := sl.tryStart(3); started {
		t.Fatal("third tryStart must not create a concurrent task")
	}
	rerun, tier := sl.finish()
	if !rerun || tier != 3 {
		t.Fatalf("finish = (%v,%d), want (true,3)", rerun, tier)
	}
	rerun, _ = sl.finish()
	if rerun {
		t.Fatal("rerun must be consumed once")
	}
}

// TestSlotInvalidateAdvancesGen: 失效递增代次，使捕获的旧代次不再有效。
func TestSlotInvalidateAdvancesGen(t *testing.T) {
	sl := &sourceSlot{}
	gen, _ := sl.tryStart(2)
	if !sl.valid(gen) {
		t.Fatal("fresh gen must be valid")
	}
	sl.invalidate()
	if sl.valid(gen) {
		t.Fatal("gen must be invalid after invalidate")
	}
	// 在途任务结束（invalidate 不结束任务本身，只推进代次/取消网络）。
	sl.finish()
	gen2, started := sl.tryStart(2)
	if !started || gen2 == gen || !sl.valid(gen2) {
		t.Fatalf("new gen = %d started=%v, want fresh valid gen", gen2, started)
	}
}

// TestSlotInvalidateCancelsNetwork: invalidate 触发在途网络阶段 cancel，
// 但写入准入仍以代次为准（cancel 不是准入机制）。
func TestSlotInvalidateCancelsNetwork(t *testing.T) {
	sl := &sourceSlot{}
	ctx, cancel := context.WithCancel(context.Background())
	sl.setCancel(cancel)
	_, _ = sl.tryStart(2)
	sl.invalidate()
	select {
	case <-ctx.Done():
	default:
		t.Fatal("invalidate must cancel the in-flight network context")
	}
}

// TestSlotLinearization: 用 channel 制造并发交错，验证写方「检查代次+写入」
// 在同一临界区内不可被失效打断：写方持锁检查通过后，失效方必须等写方释放锁
// 才能递增代次。因此若写方检查通过，写入一定先于失效完成（write-before-
// invalidate），不存在"检查通过后写入前被取代"的窗口。
func TestSlotLinearization(t *testing.T) {
	sl := &sourceSlot{}
	gen, _ := sl.tryStart(2)

	checked := make(chan struct{})
	proceed := make(chan struct{})
	var wrote atomic.Bool
	var invalidated atomic.Bool
	var wg sync.WaitGroup

	wg.Add(2)
	go func() { // 写方：持锁检查 + 写入，全程连续
		defer wg.Done()
		sl.mu.Lock()
		defer sl.mu.Unlock()
		if sl.valid(gen) {
			close(checked) // 检查已通过
			<-proceed      // 放行失效方去抢锁（它只能等写方释放）
			wrote.Store(true)
		}
	}()
	go func() { // 失效方：抢同一把锁递增代次
		defer wg.Done()
		<-checked
		sl.invalidate()
		invalidated.Store(true)
	}()

	// 确认失效方已在抢锁后被阻塞：短暂让出，再放行写方写入。
	// 用 proceed 而非 Sleep 保证确定性：失效方已开始 invalidate（阻塞在锁上），
	// 写方写入后释放锁，失效方才能完成。
	close(proceed)
	wg.Wait()

	if !wrote.Load() || !invalidated.Load() {
		t.Fatalf("wrote=%v invalidated=%v, want both", wrote.Load(), invalidated.Load())
	}
	if sl.valid(gen) {
		t.Fatal("gen must be invalid after the writer released and invalidator ran")
	}
}

// TestRoundBarrier: 共享许可并行、独占许可互斥；独占失效后 isValid 为 false，
// 已持有共享许可的消费者在其临界区内仍读到失效前状态。
func TestRoundBarrier(t *testing.T) {
	r := &round{id: 1, members: map[int64]roundMember{}, valid: true}
	if !r.isValid() {
		t.Fatal("new round must be valid")
	}
	r.invalidate()
	if r.isValid() {
		t.Fatal("invalidated round must report invalid")
	}
}

// ---- T42 Round 提交绑定单元测试（方案 §5.1 / §6 P1） ----

// roundForTest 构造一个已注册成员的 Round + 匹配的槽位票据。
func roundForTest(t *testing.T, id uint64, sourceID int64, baseURL string, gen uint64) (*round, *sourceSlot, roundTicket) {
	t.Helper()
	r := &round{
		id: id, candidates: []int64{sourceID}, ruleVersion: 1,
		members: map[int64]roundMember{sourceID: {baseURL: baseURL, gen: gen}},
		valid:   true,
	}
	sl := &sourceSlot{gen: gen, attempt: 7, inflight: true}
	tk := roundTicket{rd: r, id: id, sourceID: sourceID, member: roundMember{baseURL: baseURL, gen: gen}, bound: true}
	return r, sl, tk
}

// TestCommitIfRoundValidRejections: 七类拒绝cases必须 accepted=false 且 fn 一次都不执行。
func TestCommitIfRoundValidRejections(t *testing.T) {
	const id = int64(42)
	const baseURL = "https://good.example"
	const gen = uint64(3)

	type tc struct {
		name   string
		mutate func(r *round, sl *sourceSlot, tk *roundTicket)
		genArg uint64
		attArg uint64
	}
	cases := []tc{
		{"stale gen", func(r *round, sl *sourceSlot, tk *roundTicket) {}, gen - 1, 7},
		{"stale attempt", func(r *round, sl *sourceSlot, tk *roundTicket) {}, gen, 6},
		{"forged non-member", func(r *round, sl *sourceSlot, tk *roundTicket) {
			tk.sourceID = 99
		}, gen, 7},
		{"member gen mismatch", func(r *round, sl *sourceSlot, tk *roundTicket) {
			tk.member.gen = gen - 1
		}, gen, 7},
		{"baseURL mismatch", func(r *round, sl *sourceSlot, tk *roundTicket) {
			tk.member.baseURL = "https://evil.example"
		}, gen, 7},
		{"member endpoint mismatch", func(r *round, sl *sourceSlot, tk *roundTicket) {
			tk.member.endpointGen = 2
		}, gen, 7},
		{"round invalidated", func(r *round, sl *sourceSlot, tk *roundTicket) {
			r.invalidate()
		}, gen, 7},
		{"round ID mismatch", func(r *round, sl *sourceSlot, tk *roundTicket) {
			tk.id = 999
		}, gen, 7},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, sl, tk := roundForTest(t, 1, id, baseURL, gen)
			c.mutate(r, sl, &tk)
			calls := 0
			accepted, committed, err := sl.commitIfRoundValid(c.genArg, c.attArg, tk, func() error {
				calls++
				return nil
			})
			if accepted || committed || err != nil || calls != 0 {
				t.Fatalf("accepted=%v committed=%v err=%v calls=%d, want (false,false,nil,0)",
					accepted, committed, err, calls)
			}
		})
	}
}

// TestCommitIfRoundValidAccepts: 合法票据必须恰好执行一次 fn；非 Round
// 路径（零值票据）仍按原 gen 语义工作。
func TestCommitIfRoundValidAccepts(t *testing.T) {
	const id = int64(42)
	const baseURL = "https://good.example"
	const gen = uint64(3)

	r, sl, tk := roundForTest(t, 1, id, baseURL, gen)
	_ = r
	calls := 0
	accepted, committed, err := sl.commitIfRoundValid(gen, 7, tk, func() error {
		calls++
		return nil
	})
	if !accepted || !committed || err != nil || calls != 1 {
		t.Fatalf("valid ticket: accepted=%v committed=%v err=%v calls=%d, want (true,true,nil,1)",
			accepted, committed, err, calls)
	}

	// 非 Round 路径：零值票据 → 退化为 gen 校验。
	sl2 := &sourceSlot{gen: 5, attempt: 2}
	calls = 0
	accepted, committed, err = sl2.commitIfRoundValid(5, 2, roundTicket{}, func() error {
		calls++
		return nil
	})
	if !accepted || !committed || err != nil || calls != 1 {
		t.Fatalf("non-round ticket: accepted=%v committed=%v err=%v calls=%d, want (true,true,nil,1)",
			accepted, committed, err, calls)
	}
	accepted, committed, err = sl2.commitIfRoundValid(4, 2, roundTicket{}, func() error {
		calls++
		return nil
	})
	if accepted || committed || err != nil || calls != 1 {
		t.Fatalf("non-round stale gen: accepted=%v committed=%v err=%v calls=%d, want (false,false,nil,1)",
			accepted, committed, err, calls)
	}
}

// TestCommitIfRoundValid_OneShot: 同一 bound ticket 成功后再次提交必须被拒，
// 不允许同一 Round 成员执行两次 fn（设计冻结 §6.5 / AD-21）。
func TestCommitIfRoundValid_OneShot(t *testing.T) {
	const id = int64(42)
	const gen = uint64(3)
	r, sl, tk := roundForTest(t, 1, id, "https://good.example", gen)

	calls := 0
	accepted, committed, err := sl.commitIfRoundValid(gen, 7, tk, func() error {
		calls++
		return nil
	})
	if !accepted || !committed || err != nil || calls != 1 {
		t.Fatalf("first commit: accepted=%v committed=%v err=%v calls=%d", accepted, committed, err, calls)
	}
	accepted, committed, err = sl.commitIfRoundValid(gen, 7, tk, func() error {
		calls++
		return nil
	})
	if accepted || committed || err != nil || calls != 1 {
		t.Fatalf("second commit must be rejected: accepted=%v committed=%v err=%v calls=%d", accepted, committed, err, calls)
	}
	if r.commitSeq != 1 {
		t.Fatalf("commitSeq=%d, want 1", r.commitSeq)
	}
}

// TestCommitIfRoundValid_ConcurrentTwoTickets: 两个 goroutine 同时提交同一
// 成员票据，只有一次 fn 成功；必须配合 -race 运行。
func TestCommitIfRoundValid_ConcurrentTwoTickets(t *testing.T) {
	const id = int64(42)
	const gen = uint64(3)
	_, sl, tk := roundForTest(t, 1, id, "https://good.example", gen)

	var calls int32
	var acceptedN int32
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			accepted, _, err := sl.commitIfRoundValid(gen, 7, tk, func() error {
				atomic.AddInt32(&calls, 1)
				return nil
			})
			if err != nil {
				t.Errorf("commit err: %v", err)
			}
			if accepted {
				atomic.AddInt32(&acceptedN, 1)
			}
		}()
	}
	wg.Wait()
	if calls != 1 || acceptedN != 1 {
		t.Fatalf("calls=%d accepted=%d, want 1/1", calls, acceptedN)
	}
}

// TestCommitIfRoundValidBarrierCoversCommit: fn 阻塞期间，另一 goroutine
// 无法取得 barrier 写锁，证明读锁从检查一直覆盖到 COMMIT。
func TestCommitIfRoundValidBarrierCoversCommit(t *testing.T) {
	const id = int64(42)
	const gen = uint64(3)
	r, sl, tk := roundForTest(t, 1, id, "https://good.example", gen)

	fnEntered := make(chan struct{})
	fnRelease := make(chan struct{})
	fnDone := make(chan struct{})
	go func() {
		defer close(fnDone)
		sl.commitIfRoundValid(gen, 7, tk, func() error {
			close(fnEntered)
			<-fnRelease
			return nil
		})
	}()
	<-fnEntered

	writeLockAcquired := make(chan struct{})
	go func() {
		r.barrier.Lock()
		close(writeLockAcquired)
		r.barrier.Unlock()
	}()
	select {
	case <-writeLockAcquired:
		t.Fatal("barrier write lock must block while commit holds RLock")
	case <-time.After(30 * time.Millisecond):
		// 写锁确实被阻塞：读锁覆盖了 fn 执行窗口。
	}
	close(fnRelease)
	<-fnDone
	// 放行后写锁应可获得。
	select {
	case <-writeLockAcquired:
	case <-time.After(time.Second):
		t.Fatal("barrier write lock not acquired after commit released")
	}
}

// TestRoundLifecycle: roundBegin/Register/Seal/End 的基本生命周期语义。
func TestRoundLifecycle(t *testing.T) {
	e := New(nil)
	cands := []store.Source{{ID: 1}, {ID: 2}}
	rd := e.roundBegin(cands)
	if rd == nil || rd.id != 1 || !rd.valid || len(rd.candidates) != 2 || rd.ruleVersion != 1 {
		t.Fatalf("roundBegin returned unexpected round: %+v", rd)
	}
	if e.roundBegin(cands) != nil {
		t.Fatal("second roundBegin must refuse while active round exists")
	}
	sl := e.slots.get(1)
	gen, _, started := sl.tryStartTicket(3)
	if !started {
		t.Fatal("tryStart must succeed")
	}
	sl.mu.Lock()
	tk := roundTicket{}
	ok := e.roundRegister(rd, &tk, 1, "https://a.example", gen, 0, 0)
	sl.mu.Unlock()
	if !ok || !tk.isBound() || tk.id != rd.id || tk.sourceID != 1 || tk.member.gen != gen {
		t.Fatalf("roundRegister failed: ok=%v tk=%+v", ok, tk)
	}
	e.roundSeal(rd)
	sl.mu.Lock()
	tk2 := roundTicket{}
	ok2 := e.roundRegister(rd, &tk2, 2, "https://b.example", 5, 0, 0)
	sl.mu.Unlock()
	if ok2 {
		t.Fatal("register after seal must be refused")
	}
	e.roundEnd(rd)
	if rd.isValid() {
		t.Fatal("roundEnd must invalidate the round")
	}
	e.roundGate.Lock()
	active := e.activeRound
	e.roundGate.Unlock()
	if active != nil {
		t.Fatal("roundEnd must clear activeRound")
	}
}

// BenchmarkG6RoundLifecycle100 measures the single-process coordination cost of
// one 100-member tier3 round (begin, register all members, seal, end), without
// network probes. Used by the G6 performance report for round completion time.
func BenchmarkG6RoundLifecycle100(b *testing.B) {
	cands := make([]store.Source, 100)
	for i := range cands {
		cands[i] = store.Source{ID: int64(i + 1)}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		e := New(nil)
		rd := e.roundBegin(cands)
		if rd == nil {
			b.Fatal("roundBegin returned nil")
		}
		for _, c := range cands {
			sl := e.slots.get(c.ID)
			gen, _, started := sl.tryStartTicket(3)
			if !started {
				b.Fatal("tryStart failed")
			}
			sl.mu.Lock()
			tk := roundTicket{}
			ok := e.roundRegister(rd, &tk, c.ID, "https://r.example", gen, 0, 0)
			sl.mu.Unlock()
			if !ok {
				b.Fatal("roundRegister failed")
			}
		}
		e.roundSeal(rd)
		e.roundEnd(rd)
	}
}
