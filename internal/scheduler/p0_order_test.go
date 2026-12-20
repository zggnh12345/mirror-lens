package scheduler

import (
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

// 3.5.36 P0：Sticky 奖励必须有同 kind 新鲜完整 proxy_speed 样本支持，
// 且近期中位速度达到 1 MiB/s；未知速度与已证实慢源都不拿奖励。

func p0Scheduler() *Scheduler {
	s := New(nil, Config{Enabled: true, MaxCandidates: 10})
	s.now = func() time.Time { return time.Unix(1700000000, 0) }
	return s
}

func p0Sticky(s *Scheduler, kind string, c Candidate) {
	s.sticky[kind] = stickyPick{cand: c, at: s.now()}
}

func TestStickyBonusRequiresFreshFastProxySpeed(t *testing.T) {
	s := p0Scheduler()
	c := Candidate{ID: 1, Name: "fresh-fast", Score: 0.5, StickyEligible: true}
	p0Sticky(s, "docker", c)
	got := s.order("docker", []Candidate{c})
	if len(got) != 1 || got[0].Score < 0.99 {
		t.Fatalf("新鲜快速源应拿 +0.5 Sticky 奖励，实际 %+v", got)
	}
}

func TestStickyUnknownSpeedGetsNoBonus(t *testing.T) {
	s := p0Scheduler()
	c := Candidate{ID: 1, Name: "unknown", Score: 0.5}
	p0Sticky(s, "docker", c)
	got := s.order("docker", []Candidate{c})
	if len(got) != 1 || got[0].Score > 0.51 {
		t.Fatalf("未知速度源不应拿 Sticky 奖励，实际 %+v", got)
	}
}

func TestStickySlowSourceGetsNoBonus(t *testing.T) {
	s := p0Scheduler()
	c := Candidate{ID: 1, Name: "slow", Score: 0.5, SpeedDegraded: true}
	p0Sticky(s, "docker", c)
	got := s.order("docker", []Candidate{c})
	if len(got) != 1 || got[0].Score > 0.51 {
		t.Fatalf("已证实慢源不应拿 Sticky 奖励，实际 %+v", got)
	}
}

func TestManualTopThreeRemainAbsolute(t *testing.T) {
	s := p0Scheduler()
	s.manualMode = "manual"
	s.manual = map[string][]int64{}
	s.manual[string(store.SchedKind("docker"))] = []int64{3, 2, 1}
	in := []Candidate{
		{ID: 1, Name: "m2", Score: 0.1},
		{ID: 2, Name: "m1", Score: 0.2, SpeedDegraded: true},
		{ID: 3, Name: "m0", Score: 0.3},
		{ID: 4, Name: "auto", Score: 0.99, StickyEligible: true},
	}
	got := s.order("docker", in)
	want := []int64{3, 2, 1, 4}
	if len(got) != len(want) {
		t.Fatalf("候选数不对: %+v", got)
	}
	for i := range want {
		if got[i].ID != want[i] {
			t.Fatalf("手动前三硬优先级被破坏: want %v got %+v", want, got)
		}
	}
}

func TestGroupRankPreservedWithinPerformanceTier(t *testing.T) {
	s := p0Scheduler()
	// 两个正常候选：分组顺序必须压过评分；degraded 层内同样按分组。
	in := []Candidate{
		{ID: 1, Name: "g1-low-score", Score: 0.2, GroupRank: 1, StickyEligible: true},
		{ID: 2, Name: "g2-high-score", Score: 0.9, GroupRank: 2, StickyEligible: true},
		{ID: 3, Name: "g1-degraded", Score: 0.8, GroupRank: 1, SpeedDegraded: true},
		{ID: 4, Name: "g2-degraded", Score: 0.7, GroupRank: 2, SpeedDegraded: true},
	}
	got := s.order("docker", in)
	want := []int64{1, 2, 3, 4}
	for i := range want {
		if got[i].ID != want[i] {
			t.Fatalf("同性能层内 GroupRank 顺序被破坏: want %v got %+v", want, got)
		}
	}
}

func TestMeasuredSlowSourceDemotedAcrossGroupRanks(t *testing.T) {
	s := p0Scheduler()
	in := []Candidate{
		{ID: 1, Name: "degraded-good-group", Score: 0.99, GroupRank: 1, SpeedDegraded: true},
		{ID: 2, Name: "normal-bad-group", Score: 0.2, GroupRank: 5, StickyEligible: true},
	}
	got := s.order("docker", in)
	if got[0].ID != 2 || got[1].ID != 1 {
		t.Fatalf("已证实慢源应跨分组降到正常候选之后，实际 %+v", got)
	}
}

func TestUnknownSpeedRetainsExistingGroupRank(t *testing.T) {
	s := p0Scheduler()
	in := []Candidate{
		{ID: 1, Name: "unknown", Score: 0.9, GroupRank: 2},
		{ID: 2, Name: "known-fast", Score: 0.2, GroupRank: 1, StickyEligible: true},
	}
	got := s.order("docker", in)
	if got[0].ID != 2 {
		t.Fatalf("未知速度不应自动判慢，仍按原 GroupRank 排序，实际 %+v", got)
	}
	// 同分组内未知源与已知快源继续按既有 Score 排序。
	in2 := []Candidate{
		{ID: 1, Name: "unknown", Score: 0.9, GroupRank: 1},
		{ID: 2, Name: "known-fast", Score: 0.2, GroupRank: 1, StickyEligible: true},
	}
	got2 := s.order("docker", in2)
	if got2[0].ID != 1 {
		t.Fatalf("同分组内未知速度源不应额外降权，实际 %+v", got2)
	}
}

func TestBreakerAndHalfOpenOrderingUnchanged(t *testing.T) {
	s := p0Scheduler()
	now := s.now()
	open := Candidate{ID: 1, Name: "open", Score: 0.9, StickyEligible: true}
	s.brk[pkey("docker", 1)] = &breaker{fails: 1, until: now.Add(time.Minute)}
	half := Candidate{ID: 2, Name: "half", Score: 0.9, StickyEligible: true}
	s.brk[pkey("docker", 2)] = &breaker{fails: 1, until: now.Add(-time.Minute)}
	overdue := Candidate{ID: 3, Name: "overdue", Score: 0.1, StickyEligible: true}
	s.brk[pkey("docker", 3)] = &breaker{fails: 1, until: now.Add(-2 * time.Hour)}
	got := s.order("docker", []Candidate{open, half, overdue})
	if len(got) != 2 || got[0].ID != 3 || got[1].ID != 2 {
		t.Fatalf("熔断/半开/逾期排序被改变，实际 %+v", got)
	}
	if !got[1].Probe || got[1].Score != -1 || got[0].Score != 2 {
		t.Fatalf("半开/逾期分数语义被改变，实际 %+v", got)
	}
}

func TestStickyBonusRequiresFreshSpeedAcrossKinds(t *testing.T) {
	for _, kind := range []string{"docker", "raw", "registry:quay.io", "ghcr"} {
		t.Run(kind, func(t *testing.T) {
			s := p0Scheduler()
			fast := Candidate{ID: 1, Score: 0.5, StickyEligible: true}
			p0Sticky(s, kind, fast)
			got := s.order(kind, []Candidate{fast})
			if got[0].Score < 0.99 {
				t.Fatalf("%s 新鲜快速源应拿奖励，实际 %v", kind, got[0].Score)
			}
			slow := Candidate{ID: 2, Score: 0.5, SpeedDegraded: true}
			p0Sticky(s, kind, slow)
			got2 := s.order(kind, []Candidate{slow})
			if got2[0].Score > 0.51 {
				t.Fatalf("%s 慢源不应拿奖励，实际 %v", kind, got2[0].Score)
			}
		})
	}
}
