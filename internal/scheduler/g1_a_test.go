package scheduler

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

// T29 反例：持续满载且连续取消时，物理等待队列必须有界（QMAX=256）。
func TestT29QueueBound(t *testing.T) {
	hard, dispatch := testCaps(1)
	set := newLeaseSet(11, hard, dispatch)
	l, err := set.acquire(context.Background(), KindNormal, "blocking", 0)
	if err != nil || l == nil {
		t.Fatalf("占满名额失败: %v", err)
	}
	defer l.Release(l.Token())

	var wg sync.WaitGroup
	for i := 0; i < 400; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
			defer cancel()
			_, _ = set.acquire(ctx, KindNormal, "wait_then_fallback", 30*time.Millisecond)
		}()
	}
	wg.Wait()
	set.mu.Lock()
	n := len(set.waitq)
	set.mu.Unlock()
	if n > 256 {
		t.Fatalf("等待队列无界: len(waitq)=%d > QMAX=%d", n, 256)
	}
}

// T29：同源有效等待者严格 FIFO，跳过取消者。
func TestT29FifoWaiterFairness(t *testing.T) {
	hard, dispatch := testCaps(1)
	set := newLeaseSet(12, hard, dispatch)
	l0, err := set.acquire(context.Background(), KindNormal, "blocking", 0)
	if err != nil || l0 == nil {
		t.Fatalf("占满名额失败: %v", err)
	}
	defer l0.Release(l0.Token())

	ch1 := make(chan *Lease, 1)
	ch2 := make(chan *Lease, 1)
	go func() {
		l, _ := set.acquire(context.Background(), KindNormal, "blocking", 0)
		ch1 <- l
	}()
	deadline := time.Now().Add(time.Second)
	for {
		set.mu.Lock()
		n := len(set.waitq)
		set.mu.Unlock()
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("第一个等待者未入队: len=%d", n)
		}
		time.Sleep(time.Millisecond)
	}
	go func() {
		l, _ := set.acquire(context.Background(), KindNormal, "blocking", 0)
		ch2 <- l
	}()
	for {
		set.mu.Lock()
		n := len(set.waitq)
		set.mu.Unlock()
		if n == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("第二个等待者未入队: len=%d", n)
		}
		time.Sleep(time.Millisecond)
	}
	l0.Release(l0.Token())

	select {
	case l1 := <-ch1:
		if l1 == nil {
			t.Fatal("第一个等待者应获得租约")
		}
		select {
		case l2 := <-ch2:
			if l2 != nil {
				t.Fatal("容量为 1 时第二个等待者不应同时获得租约")
			}
		case <-time.After(30 * time.Millisecond):
		}
		l1.Release(l1.Token())
	case <-time.After(time.Second):
		t.Fatal("第一个等待者未获交接")
	}
	select {
	case l2 := <-ch2:
		if l2 == nil {
			t.Fatal("第二个等待者应在释放后获得租约")
		}
		l2.Release(l2.Token())
	case <-time.After(time.Second):
		t.Fatal("第二个等待者未获交接")
	}
	if held := set.snapshotHeld(); held != 0 {
		t.Fatalf("最终名额应归零: held=%d", held)
	}
}

// T02：组序压过评分；低组高分源不得越级，组内满员只降级到同组后面。
func TestT02GroupRankAndDegrade(t *testing.T) {
	s := New(nil, Config{Enabled: true, MaxCandidates: 5, MaxPerSource: 1})
	s.now = func() time.Time { return time.Unix(1000, 0) }
	rel, err := s.Acquire(context.Background(), 2) // 高优先组里那台占满
	if err != nil || rel == nil {
		t.Fatalf("占满名额失败: %v", err)
	}
	defer rel()

	out := s.order("docker", []Candidate{
		{ID: 1, Name: "low-group-high-score", Score: 0.99, GroupRank: 2},
		{ID: 2, Name: "high-group-full", Score: 0.10, GroupRank: 1},
		{ID: 3, Name: "high-group-free", Score: 0.05, GroupRank: 1},
	})
	if len(out) != 3 {
		t.Fatalf("应有 3 个候选，实际 %d", len(out))
	}
	got := []int64{out[0].ID, out[1].ID, out[2].ID}
	// G1 decisions.md D2：atCap 已移出 orderN 排名键，组内键序为
	// groupKey → Preferred → Score → (Trust, InFlight, ID)；T23 排名差分已通过
	// （只翻转满载标志排名逐位不变）。故满员不再降级到同组后面：组1内 Score
	// 0.10 的 ID2 先于 0.05 的 ID3，组2 的 ID1 最后 => 新序 [2 3 1]。
	want := []int64{2, 3, 1}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("期望 [2 3 1]（D2 新序：组1优先、组内按评分，容量只作排名后准入），实际 %v", got)
		}
	}
}

// T03：同容量同组内星标优先，但星标不得越组。
func TestT03PreferredWithinGroup(t *testing.T) {
	s := New(nil, Config{Enabled: true, MaxCandidates: 5})
	s.now = func() time.Time { return time.Unix(1000, 0) }

	out := s.order("docker", []Candidate{
		{ID: 1, Name: "g1-normal", Score: 0.50, GroupRank: 1},
		{ID: 2, Name: "g1-preferred", Score: 0.20, GroupRank: 1, Preferred: true},
		{ID: 3, Name: "g2-preferred", Score: 0.99, GroupRank: 2, Preferred: true},
	})
	if len(out) != 3 {
		t.Fatalf("应有 3 个候选，实际 %d", len(out))
	}
	got := []int64{out[0].ID, out[1].ID, out[2].ID}
	want := []int64{2, 1, 3}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("期望 [2 1 3]（组内星标优先、低组星标不越组），实际 %v", got)
		}
	}
}

// T04：手动前三跨组逆评分；第 4 个手动项不晋升，仍按普通规则排在后面。
func TestT04ManualRankCap3(t *testing.T) {
	s := New(nil, Config{Enabled: true, MaxCandidates: 6})
	s.now = func() time.Time { return time.Unix(1000, 0) }
	s.manualMode = "manual"
	s.manual = map[string][]int64{"docker": {4, 3, 2, 1}}

	out := s.order("docker", []Candidate{
		{ID: 1, Name: "fourth-manual", Score: 0.10, GroupRank: 1},
		{ID: 2, Name: "third-manual", Score: 0.70, GroupRank: 3},
		{ID: 3, Name: "second-manual", Score: 0.80, GroupRank: 2},
		{ID: 4, Name: "first-manual", Score: 0.10, GroupRank: 4},
		{ID: 5, Name: "non-manual", Score: 0.90, GroupRank: 1},
	})
	if len(out) != 5 {
		t.Fatalf("应有 5 个候选，实际 %d", len(out))
	}
	got := make([]int64, len(out))
	for i, c := range out {
		got[i] = c.ID
	}
	want := []int64{4, 3, 2, 5, 1}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("期望 %v（前三逆评分跨组、第4不晋升），实际 %v", want, got)
		}
	}
}

// T11：账本守恒；强制入口不超额，observe 不阻塞也照记账，全程无泄漏。
func TestT11LedgerConserved(t *testing.T) {
	hard, dispatch := testCaps(4)
	if hard != 4 || dispatch != 3 {
		t.Fatalf("caps 应为 4/3，实际 %d/%d", hard, dispatch)
	}
	ctx := context.Background()
	set := newLeaseSet(201, hard, dispatch)

	normals := make([]*Lease, 0, dispatch)
	for i := 0; i < dispatch; i++ {
		l, err := set.acquire(ctx, KindNormal, "non_blocking", 0)
		if err != nil || l == nil {
			t.Fatalf("第 %d 个 normal 应放行: %v", i+1, err)
		}
		normals = append(normals, l)
	}
	if _, err := set.acquire(ctx, KindNormal, "non_blocking", 0); !errors.Is(err, ErrLeaseAtCap) {
		t.Fatalf("第 4 个 normal 应拒绝，得到 %v", err)
	}
	// 强制入口走预留名额；硬顶之上无超额。
	h, err := set.acquire(ctx, KindHandover, "non_blocking", 0)
	if err != nil || h == nil {
		t.Fatalf("handover 应用预留名额: %v", err)
	}
	if _, err := set.acquire(ctx, KindHandover, "non_blocking", 0); !errors.Is(err, ErrLeaseAtCap) {
		t.Fatalf("第 5 个（超硬顶）应拒绝，得到 %v", err)
	}
	if held := set.snapshotHeld(); held != hard {
		t.Fatalf("峰值 held=%d，期望硬顶 %d", held, hard)
	}

	retires := make([]func(), 0, hard)
	for _, l := range normals {
		r, e := l.Activate()
		if e != nil {
			t.Fatal(e)
		}
		retires = append(retires, r)
	}
	rh, e := h.Activate()
	if e != nil {
		t.Fatal(e)
	}
	retires = append(retires, rh)
	held, reserved, active, reclaiming, bodies := set.snapshot()
	if held != hard || active != hard || bodies != hard || reserved != 0 || reclaiming != 0 {
		t.Fatalf("账本不一致: held=%d reserved=%d active=%d reclaiming=%d bodies=%d", held, reserved, active, reclaiming, bodies)
	}
	if held != reserved+active+reclaiming {
		t.Fatalf("守恒被破坏: held=%d sum=%d", held, reserved+active+reclaiming)
	}

	// observe 分支：超出 dispatch 也不阻塞、不拒绝，但全部照记。
	obs := newLeaseSet(202, hard, dispatch)
	obsLeases := make([]*Lease, 0, hard+2)
	for i := 0; i < hard+2; i++ {
		l, e := obs.acquire(ctx, KindNormal, "observe", 0)
		if e != nil || l == nil {
			t.Fatalf("observe 第 %d 次应放行: %v", i+1, e)
		}
		obsLeases = append(obsLeases, l)
	}
	if held := obs.snapshotHeld(); held != hard+2 {
		t.Fatalf("observe 应记满 %d，实际 %d", hard+2, held)
	}

	for _, r := range retires {
		r()
	}
	for _, l := range normals {
		l.Release(l.Token())
	}
	h.Release(h.Token())
	if held := set.snapshotHeld(); held != 0 {
		t.Fatalf("归还后应归零: held=%d", held)
	}
	if _, _, _, _, bodies := set.snapshot(); bodies != 0 {
		t.Fatalf("Body 应全部退出: bodies=%d", bodies)
	}
	for _, l := range obsLeases {
		l.Release(l.Token())
	}
	if held := obs.snapshotHeld(); held != 0 {
		t.Fatalf("observe 集归还后应归零: held=%d", held)
	}
}

// T18：Snapshot（含诊断面板）与派发并行，不占名额、不置探测。
func TestT18SnapshotNoDispatch(t *testing.T) {
	st := newStore(t)
	id := addSource(t, st, "https://a.example", true, 100, 1000)
	s := New(st, Config{Enabled: true, ListTTL: time.Minute, MaxPerSource: 2})

	for i := 0; i < 10; i++ {
		rows := s.Snapshot([]string{"raw", "docker"})
		if len(rows) == 0 {
			t.Fatal("面板快照应至少有一族候选")
		}
		for _, row := range rows {
			for _, c := range row.Items {
				if c.Probe {
					t.Fatalf("快照不应产生探测候选: %+v", c)
				}
			}
		}
	}
	if held := s.LeaseHeld(id); held != 0 {
		t.Fatalf("快照占用了名额: held=%d", held)
	}

	// 真实名额在飞时反复快照，名额数不变。
	l, err := s.AcquireLease(context.Background(), id, KindNormal)
	if err != nil || l == nil {
		t.Fatalf("申请名额失败: %v", err)
	}
	before := s.LeaseHeld(id)
	for i := 0; i < 10; i++ {
		_ = s.Snapshot([]string{"raw"})
	}
	if got := s.LeaseHeld(id); got != before {
		t.Fatalf("快照改变了在飞名额: %d -> %d", before, got)
	}
	l.Release(l.Token())
}

// T19：100 并发争同一半开 breaker，恰有一个探测；其他正常源照常可派。
func TestT19HundredProbeBarrier(t *testing.T) {
	st := newStore(t)
	a := addSource(t, st, "https://a.example", true, 100, 1000)
	b := addSource(t, st, "https://b.example", true, 100, 1000)
	s := New(st, Config{Enabled: true, MaxCandidates: 2, FailCooldown: time.Minute})
	cur := time.Unix(1700000000, 0)
	s.now = func() time.Time { return cur }

	c0 := s.Candidates("raw")
	found := false
	for _, c := range c0 {
		if c.ID == a {
			s.ReportOutcome("raw", c, OutcomeFail, time.Millisecond)
			found = true
		}
	}
	if !found {
		t.Fatal("初始应有 a 的候选")
	}
	cur = cur.Add(2 * time.Minute) // 冷却逾期，进入半开（缓存也随之过期重建）

	var wg sync.WaitGroup
	var grants, visible, bSeen atomic.Int32
	probe := &Candidate{ID: a}
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, c := range s.Candidates("raw") {
				if c.ID == a && c.Probe {
					visible.Add(1)
					if s.ReserveProbe(context.Background(), "raw", probe) {
						grants.Add(1)
					}
				}
				if c.ID == b && !c.Probe {
					bSeen.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	if got := visible.Load(); got != 100 {
		t.Fatalf("重复查询都应可见半开候选，实际 %d/100", got)
	}
	if got := grants.Load(); got != 1 {
		t.Fatalf("并发半开应恰有 1 个取得探测资格，实际 %d", got)
	}
	if got := bSeen.Load(); got != 100 {
		t.Fatalf("健康源应每次都可派，实际 %d/100", got)
	}
}

// T20：Miss/Auth/LocalEgress 三种中性出口逐项释放，不建粘性、不进冷却、不增失败。
func TestT20NeutralOutcomes(t *testing.T) {
	st := newStore(t)
	a := addSource(t, st, "https://a.example", true, 100, 1000)
	s := New(st, Config{Enabled: true, FailCooldown: time.Minute})
	const kind = "raw"
	ca := Candidate{ID: a, Name: "a"}

	s.ReportOutcome(kind, ca, OutcomeOK, time.Millisecond, Hint{Code: 200})
	sticky := s.sticky[kind].cand.ID
	if sticky != a {
		t.Fatalf("成功应先建立粘性 a，实际 %d", sticky)
	}

	cases := []struct {
		o    Outcome
		code int
	}{{OutcomeMiss, 404}, {OutcomeAuth, 401}, {OutcomeLocalEgress, 0}}
	for _, c := range cases {
		s.mu.Lock()
		rev := s.brev[pkey(kind, a)]
		s.mu.Unlock()
		s.ReportOutcome(kind, ca, c.o, time.Millisecond, Hint{Code: c.code})
		if b := s.brk[pkey(kind, a)]; b != nil {
			t.Fatalf("中性出口 %v 不该建立冷却: %+v", c.o, b)
		}
		if got := s.sticky[kind].cand.ID; got != sticky {
			t.Fatalf("中性出口 %v 改动了粘性: %d", c.o, got)
		}
		s.mu.Lock()
		after := s.brev[pkey(kind, a)]
		s.mu.Unlock()
		if after != rev+1 {
			t.Fatalf("中性出口 %v 应记一条事件(rev+1)，实际 %d -> %d", c.o, rev, after)
		}
	}
	okN, neutralN, failN, _, err := st.SourceEvents(a, 10)
	if err != nil {
		t.Fatal(err)
	}
	if okN != 1 || neutralN != 3 || failN != 0 {
		t.Fatalf("事件应为 ok=1/neutral=3/fail=0，实际 %d/%d/%d", okN, neutralN, failN)
	}
}

// T32：探测屏障跨过 30s 阈值后在并发峰值下仍不出现第二个并行探测。
func TestT32LongProbeNoSecond(t *testing.T) {
	st := newStore(t)
	a := addSource(t, st, "https://a.example", true, 100, 1000)
	s := New(st, Config{Enabled: true, MaxCandidates: 2, FailCooldown: time.Minute})
	cur := time.Unix(1700000000, 0)
	s.now = func() time.Time { return cur }

	c0 := s.Candidates("raw")
	found := false
	for _, c := range c0 {
		if c.ID == a {
			s.ReportOutcome("raw", c, OutcomeFail, time.Millisecond)
			found = true
		}
	}
	if !found {
		t.Fatal("初始应有候选")
	}
	cur = cur.Add(2 * time.Minute) // 首个半开探测周期

	// 探测在飞期间把时钟推过 probeStale(30s)，并发到来：查询都可见，
	// 但真正派发前 ReserveProbe 只允许一路取得探测资格（§3.1/§3.5）。
	for round := 0; round < 2; round++ {
		cur = cur.Add(40 * time.Second)
		var wg sync.WaitGroup
		var visible, grants atomic.Int32
		probe := &Candidate{ID: a}
		for i := 0; i < 100; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for _, c := range s.Candidates("raw") {
					if c.ID == a && c.Probe {
						visible.Add(1)
						if s.ReserveProbe(context.Background(), "raw", probe) {
							grants.Add(1)
						}
					}
				}
			}()
		}
		wg.Wait()
		if got := visible.Load(); got != 100 {
			t.Fatalf("第 %d 轮查询都应可见半开候选，实际 %d", round+1, got)
		}
		if got := grants.Load(); got != 1 {
			t.Fatalf("第 %d 轮并发应恰有 1 个取得探测资格，实际 %d", round+1, got)
		}
		s.ReleaseProbe("raw", probe)
	}
}

// T41：晚到的旧代次重建不得覆盖新顺序（逆序读回仍拿到新配置）。
func TestT41LateCacheRebuild(t *testing.T) {
	st := newStore(t)
	a := addSource(t, st, "https://a.example", true, 100, 1000)
	b := addSource(t, st, "https://b.example", true, 100, 1000)
	s := New(st, Config{Enabled: true, MaxCandidates: 3, ListTTL: time.Minute})

	if err := st.SetSchedOrder(store.SchedOrder{Mode: "manual", Orders: map[string][]int64{"github": {b, a}}}); err != nil {
		t.Fatal(err)
	}
	s.InvalidateLists()
	gotA := s.Candidates("raw")
	if len(gotA) != 2 || gotA[0].ID != b {
		t.Fatalf("旧顺序应以 b 开头: %+v", gotA)
	}
	oldEntry := s.lists["raw"] // 旧代次列表快照

	// 配置变更：新顺序 a 在前，代次递增。
	if err := st.SetSchedOrder(store.SchedOrder{Mode: "manual", Orders: map[string][]int64{"github": {a, b}}}); err != nil {
		t.Fatal(err)
	}
	s.InvalidateLists()
	// 模拟旧重建晚于变更返回，把旧列表塞回缓存。
	s.lists["raw"] = oldEntry
	got := s.Candidates("raw")
	if len(got) != 2 || got[0].ID != a {
		t.Fatalf("逆序读回应使用新顺序 a 开头，实际 %+v", got)
	}
	if s.lists["raw"].epoch == oldEntry.epoch {
		t.Fatal("旧代次列表未被新重建替换")
	}
}

// T43：同轮同 breaker 跨入口只有一个探测；不同 breaker 互不阻塞；旧结果不影响新轮。
func TestT43SharedBreakerAcrossEntries(t *testing.T) {
	st := newStore(t)
	a := addSource(t, st, "https://a.example", true, 100, 1000)
	s := New(st, Config{Enabled: true, MaxCandidates: 3, FailCooldown: time.Minute})
	cur := time.Unix(1700000000, 0)
	s.now = func() time.Time { return cur }

	kinds := []string{"raw", "release"} // 同一源、两个不同 breaker
	for _, k := range kinds {
		found := false
		for _, c := range s.Candidates(k) {
			if c.ID == a {
				s.ReportOutcome(k, c, OutcomeFail, time.Millisecond)
				found = true
			}
		}
		if !found {
			t.Fatalf("%s 应有候选", k)
		}
	}
	cur = cur.Add(2 * time.Minute)

	var wg sync.WaitGroup
	var pRaw, pRel atomic.Int32
	probeRaw := &Candidate{ID: a}
	probeRel := &Candidate{ID: a}
	for i := 0; i < 60; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, c := range s.Candidates("raw") {
				if c.ID == a && c.Probe {
					if s.ReserveProbe(context.Background(), "raw", probeRaw) {
						pRaw.Add(1)
					}
				}
			}
			for _, c := range s.Candidates("release") {
				if c.ID == a && c.Probe {
					if s.ReserveProbe(context.Background(), "release", probeRel) {
						pRel.Add(1)
					}
				}
			}
		}()
	}
	wg.Wait()
	if got := pRaw.Load(); got != 1 {
		t.Fatalf("raw 同轮应恰有 1 个取得探测资格，实际 %d", got)
	}
	if got := pRel.Load(); got != 1 {
		t.Fatalf("release 是不同 breaker，应独立放行 1 个探测，实际 %d", got)
	}
	s.ReleaseProbe("raw", probeRaw)
	s.ReleaseProbe("release", probeRel)

	// 旧配置代次结果只进事件账，不改新轮的熔断计数。
	s.mu.Lock()
	failsBefore := s.brk[pkey("raw", a)].fails
	s.mu.Unlock()
	oldEpoch := s.Epoch()
	s.InvalidateLists()
	s.ReportOutcome("raw", Candidate{ID: a, Name: "a", Epoch: oldEpoch}, OutcomeFail, time.Millisecond)
	s.mu.Lock()
	failsAfter := s.brk[pkey("raw", a)].fails
	s.mu.Unlock()
	if failsAfter != failsBefore {
		t.Fatalf("旧轮结果改写了新轮失败数: %d -> %d", failsBefore, failsAfter)
	}
	if ev := s.StaleOutcomeEvents(); len(ev) != 1 || ev[0].Epoch != oldEpoch {
		t.Fatalf("旧轮结果应只记事件账，实际 %+v", ev)
	}
}

// T31/T41：旧配置代次候选的结果不得污染新配置状态；缓存命中须 epoch 相等。
func TestT31LateResultIsolation(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.AddSource(store.Source{Name: "a", BaseURL: "https://a.example", Status: "usable", Enabled: true, DockerCap: store.CapYes}); err != nil {
		t.Fatal(err)
	}
	s := New(st, Config{Enabled: true, ListTTL: time.Minute, FailCooldown: time.Minute})
	old := s.Candidates("docker")
	if len(old) != 1 || old[0].Epoch == 0 {
		t.Fatalf("候选或代次不对: %+v", old)
	}
	before := s.Epoch()
	s.InvalidateLists()
	if s.Epoch() <= before {
		t.Fatalf("InvalidateLists 必须递增 schedEpoch: %d -> %d", before, s.Epoch())
	}
	fresh := s.Candidates("docker")
	if len(fresh) != 1 || fresh[0].Epoch == old[0].Epoch {
		t.Fatalf("新快照应携带新代次: old=%+v fresh=%+v", old, fresh)
	}
	// 旧代次失败结果不得让新配置下的源进冷却。
	s.mu.Lock()
	revBefore := s.brev[pkey("docker", old[0].ID)]
	s.mu.Unlock()
	s.ReportOutcome("docker", old[0], OutcomeFail, time.Millisecond)
	if got := s.Candidates("docker"); len(got) != 1 {
		t.Fatalf("旧代次结果污染了新配置: %+v", got)
	}
	s.mu.Lock()
	revAfter := s.brev[pkey("docker", old[0].ID)]
	s.mu.Unlock()
	if revAfter != revBefore {
		t.Fatalf("旧代次结果递增了新配置 brev: %d -> %d", revBefore, revAfter)
	}
	ev := s.StaleOutcomeEvents()
	if len(ev) != 1 || ev[0].Epoch != old[0].Epoch || ev[0].SourceID != old[0].ID ||
		(old[0].Gen != 0 && ev[0].Gen != old[0].Gen) {
		t.Fatalf("旧代次事件账缺失或不带旧 epoch/gen: want epoch=%d gen=%d id=%d got=%+v",
			old[0].Epoch, old[0].Gen, old[0].ID, ev)
	}
	if ev[0].Rev != revBefore {
		t.Fatalf("事件账 rev 不是当时快照: %d vs %d", ev[0].Rev, revBefore)
	}
}

// T34：零/负预算不得触发默认 2s 等待入口；耗尽转非阻塞。
func TestT34ZeroBudgetNoDefaultWait(t *testing.T) {
	s := New(nil, Config{Enabled: true, MaxPerSource: 1, WaitTimeout: 2 * time.Second})
	l, err := s.AcquireLease(context.Background(), 1, KindNormal)
	if err != nil || l == nil {
		t.Fatalf("占满名额失败: %v", err)
	}
	defer l.Release(l.Token())

	start := time.Now()
	l2, err2 := s.AcquireLeaseUntil(context.Background(), 1, KindNormal, time.Now().Add(-time.Millisecond))
	if time.Since(start) > 300*time.Millisecond {
		t.Fatalf("零预算走了默认等待: %v", time.Since(start))
	}
	if l2 != nil || err2 != nil {
		t.Fatalf("零预算非阻塞应返回 (nil,nil)，得到 l=%v err=%v", l2, err2)
	}

	start = time.Now()
	l3, err3 := s.AcquireLeaseUntil(context.Background(), 1, KindNormal, time.Now().Add(60*time.Millisecond))
	el := time.Since(start)
	if el < 30*time.Millisecond || el > 400*time.Millisecond {
		t.Fatalf("共享预算耗时应约 60ms，实际 %v", el)
	}
	if l3 != nil || !errors.Is(err3, ErrLeaseWaitTimeout) {
		t.Fatalf("预算耗尽应 ErrLeaseWaitTimeout，得到 l=%v err=%v", l3, err3)
	}
}

// T17/T18：查询/快照不占名额、不置探测。
func TestT17QueryNoProbe(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	id, err := st.AddSource(store.Source{Name: "a", BaseURL: "https://a.example", Status: "usable", Enabled: true, DockerCap: store.CapYes})
	if err != nil {
		t.Fatal(err)
	}
	s := New(st, Config{Enabled: true, ListTTL: time.Minute})
	for i := 0; i < 5; i++ {
		cs := s.Candidates("docker")
		if len(cs) != 1 || cs[0].Probe {
			t.Fatalf("查询不应产生探测候选: %+v", cs)
		}
		_ = s.Snapshot([]string{"docker"})
	}
	if held := s.LeaseHeld(id); held != 0 {
		t.Fatalf("查询占用了名额: held=%d", held)
	}
}

// T06：熔断生命周期：失败冷却、半开探测、成功闭合。
func TestT06BreakerLifecycle(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.AddSource(store.Source{Name: "a", BaseURL: "https://a.example", Status: "usable", Enabled: true, DockerCap: store.CapYes}); err != nil {
		t.Fatal(err)
	}
	s := New(st, Config{Enabled: true, ListTTL: time.Minute, FailCooldown: time.Minute})
	now := time.Unix(1700000000, 0)
	s.now = func() time.Time { return now }
	cs := s.Candidates("docker")
	if len(cs) != 1 {
		t.Fatalf("初始应有候选: %+v", cs)
	}
	s.ReportOutcome("docker", cs[0], OutcomeFail, time.Millisecond)
	if got := s.Candidates("docker"); len(got) != 0 {
		t.Fatalf("冷却期内不应派发: %+v", got)
	}
	now = now.Add(2 * time.Minute)
	probe := s.Candidates("docker")
	if len(probe) != 1 || !probe[0].Probe {
		t.Fatalf("冷却结束后应半开探测: %+v", probe)
	}
	pc := probe[0]
	if !s.ReserveProbe(context.Background(), "docker", &pc) {
		t.Fatal("半开探测应能取得探测资格")
	}
	s.ReportOutcome("docker", pc, OutcomeOK, time.Millisecond)
	closed := s.Candidates("docker")
	if len(closed) != 1 || closed[0].Probe {
		t.Fatalf("成功应闭合熔断: %+v", closed)
	}
}

// T35/T26：取消与截止同时就绪时必须按取消裁决（连续 20 次不许随机误判）。
func TestT35CancelWinsAtDeadline(t *testing.T) {
	hard, dispatch := testCaps(1)
	set := newLeaseSet(98, hard, dispatch)
	l, err := set.acquire(context.Background(), KindNormal, "blocking", 0)
	if err != nil || l == nil {
		t.Fatalf("占满名额失败: %v", err)
	}
	defer l.Release(l.Token())
	for i := 0; i < 20; i++ {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := set.acquire(ctx, KindNormal, "wait_then_fallback", time.Millisecond)
		cancel()
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("第 %d 次取消/截止同备得到 %v，期望 context.Canceled", i+1, err)
		}
	}
}
