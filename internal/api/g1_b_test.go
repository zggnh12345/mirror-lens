package api

import (
	"math"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// T01 面板基础分：面板直接复用 scheduler.ScoreOf，默认与非默认饱和点
// 都不借用实测速度样本；跨协议平均由调用方完成，公式本身保持冻结分项。
func TestT01PanelBaseScore(t *testing.T) {
	st := store.SourceStat{OK: 5, Samples: 6, SpeedKBps: 3000, LatencyMS: 400}
	ok := (5.0 + 1.0) / (6.0 + 2.0)
	lat := 1.0 / (1.0 + 400.0/800.0)
	wantDefault := 0.5*ok + 0.25*lat + 0.25*(3000.0/12000.0)
	got := scheduler.ScoreOf(st, 12000)
	if math.Abs(got-wantDefault) > 1e-9 {
		t.Fatalf("面板默认饱和点基础分 %v，期望 %v", got, wantDefault)
	}
	wantNonDefault := 0.5*ok + 0.25*lat + 0.25*(3000.0/24000.0)
	got = scheduler.ScoreOf(st, 24000)
	if math.Abs(got-wantNonDefault) > 1e-9 {
		t.Fatalf("面板非默认饱和点基础分 %v，期望 %v", got, wantNonDefault)
	}
	// 缺速度样本中性 0.5，不是把 MaxBytes/层长当速度。
	neutral := scheduler.ScoreOf(store.SourceStat{OK: 5, Samples: 6, LatencyMS: 400}, 12000)
	wantNeutral := 0.5*ok + 0.25*lat + 0.25*0.5
	if math.Abs(neutral-wantNeutral) > 1e-9 {
		t.Fatalf("缺样本面板分 %v，期望 %v", neutral, wantNeutral)
	}
	s := scheduler.New(nil, scheduler.Config{})
	if got := s.SpeedCapKBps(); got != 12000 {
		t.Fatalf("默认饱和点应为 12000，实际 %v", got)
	}
}
