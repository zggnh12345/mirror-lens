package scheduler

import (
	"context"
	"errors"
	"testing"
	"time"
)

// G3 F1：SpeedTable 键总数必须受 speedMaxEntries 上限约束，淘汰最旧键。
func TestG3SpeedTableBoundedEntries(t *testing.T) {
	now := time.Unix(1000, 0)
	tbl := NewSpeedTable(func() time.Time { return now })
	for i := uint64(1); i <= uint64(speedMaxEntries+10); i++ {
		if ok, r := tbl.AddSample(int64(i), 1, "raw", i, 0, 1000, int64(time.Second)); !ok {
			t.Fatalf("AddSample 应成功: reason=%s", r)
		}
	}
	if got := len(tbl.entries); got != speedMaxEntries {
		t.Fatalf("键数应被限制为 %d，实际 %d", speedMaxEntries, got)
	}
	newest := speedKey{SourceID: int64(speedMaxEntries + 10), Gen: 1, Kind: "raw", Epoch: uint64(speedMaxEntries + 10), Bucket: 0}
	if _, ok := tbl.entries[newest]; !ok {
		t.Fatal("最新键不应被淘汰")
	}
	oldest := speedKey{SourceID: 1, Gen: 1, Kind: "raw", Epoch: 1, Bucket: 0}
	if _, ok := tbl.entries[oldest]; ok {
		t.Fatal("最旧键应被淘汰")
	}
}

// G3 第1线 F1 的联动：写入不同 Epoch 不能突破键上限。
func TestG3SpeedTableEpochGrowthBounded(t *testing.T) {
	now := time.Unix(2000, 0)
	tbl := NewSpeedTable(func() time.Time { return now })
	for e := uint64(1); e <= uint64(speedMaxEntries*2); e++ {
		tbl.AddSample(7, 1, "docker", e, 0, 1024, int64(10*time.Millisecond))
	}
	if len(tbl.entries) > speedMaxEntries {
		t.Fatalf("Epoch 增长导致键无界: %d > %d", len(tbl.entries), speedMaxEntries)
	}
}

// G3 第2线 F1：面板/诊断查询不得占用半开探测名额；真实派发查询才占用。
func TestG3SnapshotDoesNotConsumeProbe(t *testing.T) {
	st := newStore(t)
	addSource(t, st, "https://one.example", true, 100, 1500)
	sc := New(st, Config{Enabled: true, FailCooldown: time.Minute})
	cur := time.Now()
	sc.now = func() time.Time { return cur }

	c := sc.Candidates("raw")[0]
	sc.Report("raw", c, false, 0)
	cur = cur.Add(61 * time.Second)

	for i := 0; i < 3; i++ {
		rows := sc.Snapshot([]string{"raw"})
		if len(rows) != 1 || len(rows[0].Items) != 1 || !rows[0].Items[0].Probe {
			t.Fatalf("快照应展示待探测候选且不消费探测 (i=%d): %+v", i, rows)
		}
	}
	// 查询后探测资格仍完整：查询仍可见半开候选，但派发前 ReserveProbe 只放一路。
	cs := sc.Candidates("raw")
	if len(cs) != 1 || !cs[0].Probe {
		t.Fatalf("快照后真实查询应拿到半开候选: %+v", cs)
	}
	probe := cs[0]
	if !sc.ReserveProbe(context.Background(), "raw", &probe) {
		t.Fatal("首次派发应取得探测资格")
	}
	if sc.ReserveProbe(context.Background(), "raw", &Candidate{ID: probe.ID}) {
		t.Fatal("探测占用后第二次派发不应再取得资格")
	}
	sc.ReleaseProbe("raw", &probe)
	if !sc.ReserveProbe(context.Background(), "raw", &probe) {
		t.Fatal("归还后应可再次取得探测资格")
	}
	if sc.ReserveProbe(context.Background(), "raw", &probe) {
		t.Fatal("同一令牌非显式重试仍必须唯一")
	}
	probe.ProbeReuse = true
	if !sc.ReserveProbe(context.Background(), "raw", &probe) {
		t.Fatal("KeepProbe 显式换连接重试应沿用同一探测资格")
	}
	sc.ReleaseProbe("raw", &probe)
}

// KeepProbe：尝试 ctx 取消不得先于调用方结算回收令牌；否则失败结果被判
// token_mismatch，熔断不倒计时、下一次请求又能抢到探测。
func TestKeepProbeCancelDefersToCallerSettlement(t *testing.T) {
	st := newStore(t)
	defer st.Close()
	cur := time.Unix(1700000000, 0)
	sc := New(st, Config{Enabled: true, FailCooldown: time.Minute})
	sc.now = func() time.Time { return cur }
	addSource(t, st, "https://kp.example", true, 100, 1000)
	c := sc.Candidates("raw")[0]
	sc.Report("raw", c, false, 0)
	cur = cur.Add(61 * time.Second)

	cs := sc.Candidates("raw")
	if len(cs) != 1 || !cs[0].Probe {
		t.Fatalf("应进入半开待探测: %+v", cs)
	}
	probe := cs[0]
	probe.KeepProbe = true
	ctx, cancel := context.WithCancel(context.Background())
	if !sc.ReserveProbe(ctx, "raw", &probe) {
		t.Fatal("首次派发应取得探测资格")
	}
	cancel()
	time.Sleep(20 * time.Millisecond)

	// 结算前资格仍归本 attempt 所有，并发派发不可抢占。
	if sc.ReserveProbe(context.Background(), "raw", &Candidate{ID: probe.ID}) {
		t.Fatal("KeepProbe 下尝试 ctx 取消不应提前释放探测资格")
	}
	sc.ReportOutcome("raw", probe, OutcomeFail, 0)
	cur = cur.Add(time.Second)
	for _, c := range sc.Candidates("raw") {
		if c.Probe {
			t.Fatalf("失败结算应使熔断进入冷却，不应再次获得探测: %+v", c)
		}
	}
}

// 旧普通结果晚到：新探测在飞时不得清资格/删熔断；旧令牌结果不得影响新探测。
func TestProbeOwnershipLateResults(t *testing.T) {
	st := newStore(t)
	defer st.Close()
	cur := time.Unix(1700000000, 0)
	s := New(st, Config{Enabled: true, FailCooldown: 5 * time.Minute})
	s.now = func() time.Time { return cur }
	id := addSource(t, st, "https://a.example", true, 100, 1000)
	c0 := Candidate{ID: id, Name: "a", BaseURL: "https://a.example", Gen: s.gen[id] + 1}
	s.ReportOutcome("raw", c0, OutcomeFail, time.Second)
	cur = cur.Add(6 * time.Minute)
	p1 := Candidate{ID: id, Name: "a", BaseURL: "https://a.example", Gen: s.gen[id] + 1}
	if !s.ReserveProbe(context.Background(), "raw", &p1) || p1.ProbeTok == 0 {
		t.Fatal("应取得新探测令牌")
	}
	// 无令牌的普通成功晚到：不得删除熔断，也不得抢走 p1 的资格。
	s.ReportOutcome("raw", Candidate{ID: id, Name: "a", BaseURL: "https://a.example", Gen: s.gen[id] + 1}, OutcomeOK, time.Millisecond)
	if b := s.brk[pkey("raw", id)]; b == nil || b.fails == 0 || !b.probing || b.probeTok != p1.ProbeTok {
		t.Fatalf("无令牌晚到结果污染了新探测: %+v", b)
	}
	// 活跃探测跨过旧 30s 阈值也不会被时间抢占。
	cur = cur.Add(2 * time.Minute)
	if s.ReserveProbe(context.Background(), "raw", &Candidate{ID: id}) {
		t.Fatal("活跃探测不应被时间抢占")
	}
	// 持令牌结算成功：删除熔断。
	s.ReportOutcome("raw", p1, OutcomeOK, time.Millisecond)
	if b := s.brk[pkey("raw", id)]; b != nil && b.fails > 0 {
		t.Fatalf("持令牌成功应清除熔断: %+v", b)
	}
}

// 旧令牌结果（ctx 已回收、换轮）只进事件账，不得清掉新探测资格。
func TestProbeStaleTokenCannotClearNewProbe(t *testing.T) {
	st := newStore(t)
	defer st.Close()
	cur := time.Unix(1700000000, 0)
	s := New(st, Config{Enabled: true, FailCooldown: 5 * time.Minute})
	s.now = func() time.Time { return cur }
	id := addSource(t, st, "https://a.example", true, 100, 1000)
	g := s.gen[id] + 1
	s.ReportOutcome("raw", Candidate{ID: id, Gen: g}, OutcomeFail, time.Second)
	cur = cur.Add(6 * time.Minute)
	ctx1, cancel1 := context.WithCancel(context.Background())
	p1 := Candidate{ID: id, Gen: g}
	if !s.ReserveProbe(ctx1, "raw", &p1) || p1.ProbeTok == 0 {
		t.Fatal("p1 应取得令牌")
	}
	cancel1()
	// AfterFunc 异步执行；轮询等待旧令牌按 ctx 回收。
	deadline := time.Now().Add(time.Second)
	for {
		s.mu.Lock()
		b := s.brk[pkey("raw", id)]
		ok := b != nil && !b.probing
		s.mu.Unlock()
		if ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("ctx 结束后未回收探测资格")
		}
		time.Sleep(time.Millisecond)
	}
	p2 := Candidate{ID: id, Gen: g}
	if !s.ReserveProbe(context.Background(), "raw", &p2) || p2.ProbeTok == p1.ProbeTok {
		t.Fatal("新探测应取得新令牌")
	}
	// 旧令牌结果晚到：不得删熔断、不得清 p2 资格。
	s.ReportOutcome("raw", p1, OutcomeOK, time.Millisecond)
	if b := s.brk[pkey("raw", id)]; b == nil || b.fails == 0 || !b.probing || b.probeTok != p2.ProbeTok {
		t.Fatalf("旧令牌结果污染了新探测: %+v", b)
	}
	s.ReleaseProbe("raw", &p2)
}

// 直连派发（分片/恢复/预检）用 SettleProbe 结算：失败计次并冷却，成功清熔断。
func TestSettleProbeDirectDispatch(t *testing.T) {
	st := newStore(t)
	defer st.Close()
	cur := time.Unix(1700000000, 0)
	s := New(st, Config{Enabled: true, FailCooldown: 5 * time.Minute, MaxCooldown: time.Hour})
	s.now = func() time.Time { return cur }
	id := addSource(t, st, "https://a.example", true, 100, 1000)
	g := s.gen[id] + 1
	s.ReportOutcome("raw", Candidate{ID: id, Gen: g}, OutcomeFail, time.Second) // fails=1, until=+5m
	cur = cur.Add(6 * time.Minute)
	p := Candidate{ID: id, Gen: g}
	if !s.ReserveProbe(context.Background(), "raw", &p) {
		t.Fatal("应取得探测资格")
	}
	s.SettleProbe("raw", &p, false)
	b := s.brk[pkey("raw", id)]
	if b == nil || b.fails != 2 || b.probing || b.probeTok != 0 {
		t.Fatalf("失败结算应累计并使资格失效: %+v", b)
	}
	if !cur.Before(b.until) {
		t.Fatalf("失败结算应设置冷却: until=%v now=%v", b.until, cur)
	}
	if !s.ReserveProbe(context.Background(), "raw", &Candidate{ID: id, Gen: g}) {
		// 冷却内必须拒绝；说明尚未冷却完
	} else {
		t.Fatal("冷却期内不应再放行探测")
	}
	cur = cur.Add(20 * time.Minute)
	p2 := Candidate{ID: id, Gen: g}
	if !s.ReserveProbe(context.Background(), "raw", &p2) {
		t.Fatal("冷却后应可再探测")
	}
	s.SettleProbe("raw", &p2, true)
	if b := s.brk[pkey("raw", id)]; b != nil && (b.fails > 0 || b.probing) {
		t.Fatalf("成功结算应清熔断: %+v", b)
	}
}

// 旧代次结果事件账有界，且保留最新事件。
func TestStaleEventLedgerBounded(t *testing.T) {
	s := New(nil, Config{Enabled: true, FailCooldown: time.Minute})
	for i := 0; i < 300; i++ {
		s.noteStaleOutcome("github", Candidate{ID: int64(i), Name: "x"}, OutcomeOK, i, int64(i), time.Unix(int64(i), 0))
	}
	ev := s.StaleOutcomeEvents()
	if len(ev) > 256 || len(ev) == 0 {
		t.Fatalf("事件账越界/为空: len=%d", len(ev))
	}
	if ev[len(ev)-1].Rev != 299 {
		t.Fatalf("事件账未保留最新事件: %+v", ev[len(ev)-1])
	}
}

// G3 第2线 F3/F10：零等待预算不得被重置成默认 2s。
func TestG3ZeroWaitBudgetNoDefaultReset(t *testing.T) {
	s := New(nil, Config{Enabled: true, MaxPerSource: 1, WaitTimeout: 2 * time.Second, Admission: "wait_then_fallback"})
	l, err := s.AcquireLease(context.Background(), 1, KindNormal)
	if err != nil || l == nil {
		t.Fatalf("占满名额失败: %v", err)
	}
	defer l.Release(l.Token())

	start := time.Now()
	l2, err2 := s.acquireLeaseModeWait(context.Background(), 1, KindNormal, "wait_then_fallback", 0)
	if el := time.Since(start); el > 200*time.Millisecond {
		t.Fatalf("零预算被重置成等待: elapsed=%v", el)
	}
	if l2 != nil || !errors.Is(err2, ErrLeaseAtCap) {
		t.Fatalf("零预算应非阻塞返回 ErrLeaseAtCap，得到 l=%v err=%v", l2, err2)
	}
}

// G3 第1线：无令牌普通请求在飞期间熔断被改写后，晚到成功/失败不得
// 关闭或叠加新熔断；只有按当前版本生成的候选才能结算。
func TestG3OrdinaryLateResultCannotOverrideOpenBreaker(t *testing.T) {
	s := New(nil, Config{Enabled: true})
	s.now = func() time.Time { return time.Unix(1000, 0) }
	s.ReportOutcome("docker", Candidate{ID: 1}, OutcomeFail, time.Second)
	if b := s.brk[pkey("docker", 1)]; b == nil || b.fails != 1 {
		t.Fatalf("前置失败应打开熔断，实际 %+v", b)
	}
	old := Candidate{ID: 1, Snapshot: true, BreakerRev: 0}
	s.ReportOutcome("docker", old, OutcomeOK, 10*time.Millisecond)
	if b := s.brk[pkey("docker", 1)]; b == nil || b.fails != 1 {
		t.Fatalf("旧普通成功不得关闭新熔断，实际 %+v", b)
	}
	s.ReportOutcome("docker", old, OutcomeFail, 10*time.Millisecond)
	if b := s.brk[pkey("docker", 1)]; b == nil || b.fails != 1 {
		t.Fatalf("旧普通失败不得叠加到新熔断，实际 %+v", b)
	}
	fresh := Candidate{ID: 1, Snapshot: true, BreakerRev: s.brev[pkey("docker", 1)]}
	s.ReportOutcome("docker", fresh, OutcomeOK, 10*time.Millisecond)
	if b := s.brk[pkey("docker", 1)]; b != nil {
		t.Fatalf("当前版本候选成功后应删除熔断，实际 %+v", b)
	}
}

func TestG3ManualSegmentFirstThreeOnly(t *testing.T) {
	s := New(nil, Config{Enabled: true})
	s.now = func() time.Time { return time.Unix(1000, 0) }
	s.manualMode = "manual"
	s.manual = map[string][]int64{"docker": {11, 12, 13, 14}}
	for _, id := range []int64{11, 12, 13} {
		if !s.IsManualSegment("docker", id) {
			t.Fatalf("前三手动源 %d 应属手动段", id)
		}
	}
	if s.IsManualSegment("docker", 14) {
		t.Fatal("第 4 位不得晋升为手动段")
	}
	if s.IsManualSegment("docker", 99) {
		t.Fatal("未指定源不属手动段")
	}
	s.manualMode = "auto"
	if s.IsManualSegment("docker", 11) {
		t.Fatal("auto 模式不应认手动段")
	}
}
