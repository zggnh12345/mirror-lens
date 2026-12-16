package scheduler

import (
	"context"
	"testing"
	"time"
)

// 分组优先级压过评分：用户把慢源放进「好组」是他的选择，但组的顺序必须生效，
// 否则「按分组优先使用」就是个摆设。
func TestOrderGroupRankBeatsScore(t *testing.T) {
	s := New(nil, Config{Enabled: true, MaxCandidates: 5})
	s.now = func() time.Time { return time.Unix(1000, 0) }

	out := s.order("docker", []Candidate{
		{ID: 1, Name: "fast-ungrouped", Score: 0.99, GroupRank: 0},
		{ID: 2, Name: "slow-in-group", Score: 0.10, GroupRank: 1},
	})
	if len(out) != 2 || out[0].ID != 2 {
		t.Fatalf("优先组里的源应排最前，实际 %v", out)
	}
}

// 同组内仍然按评分/★排序，组只决定档位。
func TestOrderGroupThenScore(t *testing.T) {
	s := New(nil, Config{Enabled: true, MaxCandidates: 5})
	s.now = func() time.Time { return time.Unix(1000, 0) }

	out := s.order("docker", []Candidate{
		{ID: 1, Name: "g1-slow", Score: 0.20, GroupRank: 1},
		{ID: 2, Name: "g1-fast", Score: 0.90, GroupRank: 1},
		{ID: 3, Name: "g2-fast", Score: 0.95, GroupRank: 2},
	})
	if out[0].ID != 2 || out[1].ID != 1 || out[2].ID != 3 {
		t.Fatalf("组内应按评分、组间应按 rank，实际 %v", []int64{out[0].ID, out[1].ID, out[2].ID})
	}
}

// D2（decisions.md）：atCap 已移出 orderN 排名键；高优先组内按评分排序，
// 容量只影响排名后的准入/等待/降级，不再让同组源互相让位。
func TestOrderAtCapWithinGroup(t *testing.T) {
	s := New(nil, Config{Enabled: true, MaxCandidates: 5, MaxPerSource: 2})
	s.now = func() time.Time { return time.Unix(1000, 0) }

	rel, err := s.Acquire(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	defer rel()

	out := s.order("docker", []Candidate{
		{ID: 1, Name: "g2-free", Score: 0.90, GroupRank: 2},
		{ID: 2, Name: "g1-full", Score: 0.90, GroupRank: 1},
		{ID: 3, Name: "g1-free", Score: 0.10, GroupRank: 1},
	})
	got := []int64{out[0].ID, out[1].ID, out[2].ID}
	// G1 decisions.md D2：atCap 已移出 orderN 排名键，组内键序为
	// groupKey → Preferred → Score → (Trust, InFlight, ID)；T23 排名差分已通过。
	// 函数上方注释记录的是基线（旧容量排序）语义；D2 后组内按 Score 排序：
	// 组1内 Score 0.90 的 ID2 先于 0.10 的 ID3，组2 的 ID1 最后 => 新序 [2 3 1]。
	if got[0] != 2 || got[1] != 3 || got[2] != 1 {
		t.Fatalf("期望 [2 3 1]（D2 新序：组1优先、组内按评分，容量只作排名后准入），实际 %v", got)
	}
}
