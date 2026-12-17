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
	if cs := sc.Candidates("raw"); len(cs) != 1 || !cs[0].Probe {
		t.Fatalf("快照后真实查询应拿到半开候选: %+v", cs)
	}
	if !sc.ReserveProbe("raw", 1) {
		t.Fatal("首次派发应取得探测资格")
	}
	if sc.ReserveProbe("raw", 1) {
		t.Fatal("探测占用后第二次派发不应再取得资格")
	}
	sc.ReleaseProbe("raw", 1)
	if !sc.ReserveProbe("raw", 1) {
		t.Fatal("归还后应可再次取得探测资格")
	}
	sc.ReleaseProbe("raw", 1)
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

// G3 第2线 F2：手动段只认前三位且仅 manual 模式生效。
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
