package scheduler

import (
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

// T05：粘性加分随 age 的有效期曲线（0/599 有效、600/601 过期），
// 近距连续成功刷新时间点后仍有效；不改手动指定顺位。
func TestT05StickyClockCurve(t *testing.T) {
	st := newStore(t)
	a := addSource(t, st, "https://a.example", true, 100, 1000)
	b := addSource(t, st, "https://b.example", true, 100, 1000)
	// P0 语义变更：Sticky 奖励需要新鲜完整的 proxy_speed 样本（≥3 条、≥1MiB/s）。
	// 本测试只验证 TTL 时钟曲线，补 3 条快速样本保持原断言语义。
	for i := 0; i < 3; i++ {
		if err := st.AddProxySpeed(a, "raw", 16<<20, 1000); err != nil {
			t.Fatalf("加速率样本: %v", err)
		}
	}
	const ttl = 600 * time.Second
	s := New(st, Config{Enabled: true, StickyTTL: ttl, ListTTL: time.Nanosecond})
	cur := time.Unix(1700000000, 0)
	s.now = func() time.Time { return cur }
	var ac Candidate
	for _, c := range s.Candidates("raw") {
		if c.ID == a {
			ac = c
		}
	}
	if ac.ID == 0 {
		t.Fatal("初始应有 a 候选")
	}
	s.Report("raw", ac, true, time.Millisecond)

	// 过期基线分数（无粘性加分）。
	cur = time.Unix(1700000000, 0).Add(700 * time.Second)
	baseScore := 0.0
	for _, c := range s.Candidates("raw") {
		if c.ID == a {
			baseScore = c.Score
		}
	}
	check := func(age time.Duration, wantSticky bool) {
		cur = time.Unix(1700000000, 0).Add(age)
		var got Candidate
		for _, c := range s.Candidates("raw") {
			if c.ID == a {
				got = c
			}
		}
		if got.ID == 0 {
			t.Fatalf("age=%v 候选缺失", age)
		}
		sticky := got.Score > baseScore+0.49
		if sticky != wantSticky {
			t.Fatalf("age=%v sticky=%v want=%v score=%v base=%v", age, sticky, wantSticky, got.Score, baseScore)
		}
	}
	check(0, true)
	check(599*time.Second, true)
	check(600*time.Second, false)
	check(601*time.Second, false)

	// 连续成功刷新有效起点。
	cur = time.Unix(1700000000, 0).Add(300 * time.Second)
	for _, c := range s.Candidates("raw") {
		if c.ID == a {
			s.Report("raw", c, true, time.Millisecond)
		}
	}
	cur = time.Unix(1700000000, 0).Add(700 * time.Second)
	var got Candidate
	for _, c := range s.Candidates("raw") {
		if c.ID == a {
			got = c
		}
	}
	if got.Score <= baseScore+0.49 {
		t.Fatalf("刷新后 age=700s 仍应有效，实际 score=%v base=%v", got.Score, baseScore)
	}
	if err := st.SetSchedOrder(store.SchedOrder{Mode: "manual", Orders: map[string][]int64{"raw": {a, b}}}); err != nil {
		t.Fatal(err)
	}
}

// 中文别名（与英文共用断言体）。
func TestT23上限与名次差异(t *testing.T)       { TestT23CapAtRankDiff(t) }
func TestT23CapAtRankDiff(t *testing.T) { TestT23RankDifferential(t) }

func TestT31迟到探测隔离(t *testing.T)             { TestT31LateProbeIsolation(t) }
func TestT31LateProbeIsolation(t *testing.T) { TestT31LateResultIsolation(t) }

// 中文别名：手动调度顺序每协议最多 3 个固定源，第 4 个不晋升。
func TestT04调度顺序最多3个(t *testing.T)       { TestT04SchedOrderMax3(t) }
func TestT04SchedOrderMax3(t *testing.T) { TestT04ManualRankCap3(t) }
