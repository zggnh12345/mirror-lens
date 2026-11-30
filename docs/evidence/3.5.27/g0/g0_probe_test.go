package runner

import (
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

// G0 forensic probe: exercises REAL production functions without touching worktree.
func TestG0ForensicDenominator(t *testing.T) {
	id := func(s string) string { return s }
	c1 := consensus([]string{"A", "A", "", ""}, id)
	c2 := consensus([]string{"A", "A"}, id)
	t.Logf("consensus([A,A,\"\",\"\"])=%q (len=4, threshold=3 -> need 3) ; consensus([A,A])=%q (len=2 -> need 2)", c1, c2)
	if c1 != "" || c2 != "A" {
		t.Fatalf("unexpected: c1=%q c2=%q", c1, c2)
	}
}

func TestG0ForensicPrescreenShrinksDenominator(t *testing.T) {
	// Simulate caller prescreen at runner.go:381: invalidated source dropped.
	sl := &sourceSlot{gen: 9}
	tokenRunGen := uint64(8) // stale: source invalidated during probe
	filtered := sl.epochSnapshot() == tokenRunGen
	t.Logf("epochSnapshot=%d tokenRunGen=%d -> prescreen keeps vote=%v", sl.gen, tokenRunGen, filtered)
	if filtered {
		t.Fatal("expected stale vote to be filtered")
	}
	// 4 candidates, 2 invalidated -> votes=[A,A] -> consensus accepts with 2/2
	got := consensus([]string{"A", "A"}, func(s string) string { return s })
	t.Logf("caller prescreen votes=[A,A] consensus=%q ; frozen 4-candidate denominator would reject", got)
	if got != "A" {
		t.Fatalf("expected A, got %q", got)
	}
}

func TestG0ForensicRoundRegisterOverwrite(t *testing.T) {
	e := New(nil)
	cands := []store.Source{{ID: 1}}
	rd := e.roundBegin(cands)
	if rd == nil {
		t.Fatal("roundBegin nil")
	}
	sl := e.slots.get(1)
	g1, _, _ := sl.tryStartTicket(3)
	tk1 := roundTicket{}
	sl.mu.Lock()
	ok1 := e.roundRegister(rd, &tk1, 1, "https://first.example", g1)
	sl.mu.Unlock()
	tk2 := roundTicket{}
	sl.mu.Lock()
	ok2 := e.roundRegister(rd, &tk2, 1, "https://second.example", g1)
	sl.mu.Unlock()
	m := rd.members[1]
	t.Logf("register#1 ok=%v baseURL=%s ; register#2 ok=%v baseURL=%s ; final member=%+v", ok1, tk1.member.baseURL, ok2, tk2.member.baseURL, m)
	if !ok1 || !ok2 || m.baseURL != "https://second.example" {
		t.Fatalf("expected overwrite by second register, got ok1=%v ok2=%v member=%+v", ok1, ok2, m)
	}
	t.Logf("ticket#1 member=%+v -> baseURL mismatch with final member (would be rejected)", tk1.member)
}

func TestG0ForensicDoubleCommit(t *testing.T) {
	const id = int64(42)
	const gen = uint64(3)
	r := &round{id: 1, candidates: []int64{id}, members: map[int64]roundMember{id: {baseURL: "https://good", gen: gen}}, valid: true}
	sl := &sourceSlot{gen: gen, attempt: 7, inflight: true}
	tk := roundTicket{rd: r, id: 1, sourceID: id, member: roundMember{baseURL: "https://good", gen: gen}, bound: true}
	calls := 0
	a1, c1, e1 := sl.commitIfRoundValid(gen, 7, tk, func() error { calls++; return nil })
	a2, c2, e2 := sl.commitIfRoundValid(gen, 7, tk, func() error { calls++; return nil })
	t.Logf("commit#1 accepted=%v committed=%v err=%v ; commit#2 accepted=%v committed=%v err=%v ; fn calls=%d", a1, c1, e1, a2, c2, e2, calls)
	if !(a1 && c1 && a2 && c2 && calls == 2) {
		t.Fatalf("expected both commits accepted (no once-state), got a1=%v c1=%v a2=%v c2=%v calls=%d", a1, c1, a2, c2, calls)
	}
}
