package scheduler

import (
	"context"
	"testing"
	"time"
)

// 手动「优先」的源排在同组最前：这是用户的明确意图，优先级高于评分。
func TestOrderPrefersPinnedSource(t *testing.T) {
	s := New(nil, Config{Enabled: true, MaxCandidates: 5})
	s.now = func() time.Time { return time.Unix(1000, 0) }

	out := s.order("docker", []Candidate{
		{ID: 1, Name: "fast", Score: 0.95},
		{ID: 2, Name: "pinned", Score: 0.30, Preferred: true},
	})
	if len(out) != 2 || out[0].ID != 2 {
		t.Fatalf("优先源应排最前，实际 %v", out)
	}
}

// D2（decisions.md）：atCap 已移出 orderN 排名键；优先源满载仍排首位，
// 容量只影响排名后的准入/等待/降级，不再把优先源后移。
func TestOrderPinnedYieldsWhenAtCap(t *testing.T) {
	s := New(nil, Config{Enabled: true, MaxCandidates: 5, MaxPerSource: 1})
	s.now = func() time.Time { return time.Unix(1000, 0) }

	rel, err := s.Acquire(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	defer rel()

	out := s.order("docker", []Candidate{
		{ID: 1, Name: "free", Score: 0.10},
		{ID: 2, Name: "pinned-full", Score: 0.90, Preferred: true},
	})
	// G1 decisions.md D2：atCap 已移出 orderN 排名键，组内键序为
	// groupKey → Preferred → Score → (Trust, InFlight, ID)；T23 排名差分已通过。
	// 故满载不再让优先源后移，Preferred 仍居首位 => 新序 [2 1]（基线证据意图
	// 保留：满载只影响排名后的准入/等待/降级，不再改变派发名次）。
	if len(out) != 2 || out[0].ID != 2 {
		t.Fatalf("期望 [2 1]（D2 新序：优先满载源仍排首位），实际 %v", out)
	}
}

// D2 基线证据（独立保留）：基线比较器含 capAt 时，满载的优先源会让位给
// 空闲源，期望旧序 [1 2]。D2 批准后该行为已废弃，默认跳过；原始断言见
// git 历史（c3f8f47a 时代 preferred_order_test.go）与 g2b/d2-conflict-decision.md。
func TestOrderPinnedYieldsWhenAtCapBaselineOldCapAt(t *testing.T) {
	t.Skip("D2 批准变更前的基线旧序 [1 2]，证据保留于 git 历史与 g2b/d2-conflict-decision.md")
	s := New(nil, Config{Enabled: true, MaxCandidates: 5, MaxPerSource: 1})
	s.now = func() time.Time { return time.Unix(1000, 0) }
	rel, err := s.Acquire(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	defer rel()
	out := s.order("docker", []Candidate{
		{ID: 1, Name: "free", Score: 0.10},
		{ID: 2, Name: "pinned-full", Score: 0.90, Preferred: true},
	})
	if len(out) != 2 || out[0].ID != 1 || out[1].ID != 2 {
		t.Fatalf("基线旧序应为 [1 2]（优先满载源让位），实际 %v", out)
	}
}
