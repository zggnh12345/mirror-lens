package unified

import (
	"context"
	"sync"
	"testing"
)

func TestRBudgetCommitReleaseRaceExactlyOnce(t *testing.T) {
	for i := 0; i < 256; i++ {
		b := newRBudget(1)
		r, err := b.ReserveR(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		var committed, released bool
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); <-start; committed = r.Commit() }()
		go func() { defer wg.Done(); <-start; released = r.Release() }()
		close(start)
		wg.Wait()
		if committed == released {
			t.Fatalf("commit=%v release=%v: exactly one must win", committed, released)
		}
		if r.Commit() || r.Release() {
			t.Fatal("settled reservation accepted twice")
		}
		if b.Reserved() != 0 {
			t.Fatalf("reserved=%d", b.Reserved())
		}
		replacement, err := b.ReserveR(context.Background())
		if committed {
			if !IsBudgetExhausted(err) || b.Used() != 1 {
				t.Fatalf("committed capacity reopened: used=%d err=%v", b.Used(), err)
			}
		} else {
			if err != nil || b.Used() != 0 {
				t.Fatalf("released capacity unavailable: used=%d err=%v", b.Used(), err)
			}
			if _, err := b.ReserveR(context.Background()); !IsBudgetExhausted(err) {
				t.Fatalf("release opened more than one slot: %v", err)
			}
			replacement.Release()
		}
	}
}

func TestRBudgetCancelledParentDoesNotReserve(t *testing.T) {
	b := newRBudget(1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r, err := b.ReserveR(ctx); err != context.Canceled || r != nil {
		t.Fatalf("reservation=%v err=%v", r, err)
	}
	if b.Used() != 0 || b.Reserved() != 0 {
		t.Fatal("cancelled request occupied budget")
	}
	r, err := b.ReserveR(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	r.Release()
}
