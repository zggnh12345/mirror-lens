package scheduler

import (
	"sync"
	"testing"
	"time"
)

// 3.5.39 F06：stale 诊断计数（scheduler 侧）。

func TestStaleOutcomeRecorded(t *testing.T) {
	s := New(nil, Config{Enabled: true})
	c := Candidate{ID: 991001, ProbeTok: 7}
	s.noteStaleOutcome("docker", c, OutcomeFail, 503, 1, time.Now())
	evs := s.StaleOutcomeEvents()
	if len(evs) != 1 {
		t.Fatalf("应记录 1 条，实际 %d", len(evs))
	}
	if evs[0].Outcome != OutcomeFail || evs[0].Code != 503 {
		t.Fatalf("记录字段不对: %+v", evs[0])
	}
}

func TestStaleOutcomeRingCapacity(t *testing.T) {
	s := New(nil, Config{Enabled: true})
	for i := 0; i < 300; i++ {
		s.noteStaleOutcome("docker", Candidate{ID: int64(991100 + i)}, OutcomeFail, 500, int64(i), time.Now())
	}
	evs := s.StaleOutcomeEvents()
	if len(evs) > 256 {
		t.Fatalf("环形容量应 ≤256，实际 %d", len(evs))
	}
	// 第 257 条覆盖最旧：首条应为后段记录。
	if evs[0].SourceID < 991100+43 {
		t.Fatalf("最旧事件应已被覆盖，首条 SourceID=%d", evs[0].SourceID)
	}
}

func TestStaleOutcomeOrderAndNoDup(t *testing.T) {
	s := New(nil, Config{Enabled: true})
	for i := 0; i < 5; i++ {
		s.noteStaleOutcome("docker", Candidate{ID: int64(992000 + i)}, OutcomeMiss, 404, int64(i), time.Now())
	}
	evs := s.StaleOutcomeEvents()
	if len(evs) != 5 {
		t.Fatalf("应 5 条，实际 %d", len(evs))
	}
	seen := map[int64]bool{}
	for i, e := range evs {
		if seen[e.SourceID] {
			t.Fatalf("重复条目 %d", e.SourceID)
		}
		seen[e.SourceID] = true
		if e.SourceID != int64(992000+i) {
			t.Fatalf("顺序错: idx=%d id=%d", i, e.SourceID)
		}
	}
}

func TestStaleOutcomeConcurrentSnapshot(t *testing.T) {
	s := New(nil, Config{Enabled: true})
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				s.noteStaleOutcome("docker", Candidate{ID: int64(993000 + g*100 + i)}, OutcomeFail, 500, int64(i), time.Now())
				_ = s.StaleOutcomeEvents()
			}
		}(g)
	}
	wg.Wait()
	if len(s.StaleOutcomeEvents()) > 256 {
		t.Fatal("并发后仍应 ≤256")
	}
}

func TestStaleOutcomeQueryFailureNoBlock(t *testing.T) {
	// 查询路径只读快照：空调度器与 nil 接收者均不 panic、不阻断。
	var s *Scheduler
	if evs := s.StaleOutcomeEvents(); evs != nil {
		t.Fatalf("nil 调度器应返回 nil，实际 %v", evs)
	}
	s2 := New(nil, Config{Enabled: true})
	if evs := s2.StaleOutcomeEvents(); len(evs) != 0 {
		t.Fatalf("空环应为空，实际 %d", len(evs))
	}
}
