package store

import (
	"math"
	"testing"
	"time"
)

// T42：跨仓库动态评分公式、版本、窗口与持久化形状不变。
// B 单元只改普通评分与容量排名，不得触碰动态评分 60/40 与 P50TTFB。
// 中文名为任务书具名别名，共用同一断言体。
func TestT42跨仓库动态评分不变(t *testing.T) {
	TestT42CrossRepoDynamicScoreUnchanged(t)
}

func TestT42CrossRepoDynamicScoreUnchanged(t *testing.T) {
	states := []MappingState{
		{RegistryHost: "docker.io", SourceID: 7},
		{RegistryHost: "ghcr.io", SourceID: 7},
		{RegistryHost: "quay.io", SourceID: 7},
	}
	for i := range states {
		for j := 0; j < DynamicSampleWindow(); j++ {
			states[i].Samples = append(states[i].Samples, DynamicSample{
				TS: time.Unix(int64(j), 0).Unix(), OK: j < int(float64(DynamicSampleWindow())*0.8), TTFBMeasurable: true, TTFBMS: 800,
			})
		}
	}
	base, ready := ScoreOf(states[0])
	if !ready {
		t.Fatal("夹具应产生就绪的动态评分")
	}
	for i := 1; i < len(states); i++ {
		got, ok := ScoreOf(states[i])
		if !ok || math.Abs(got.Score-base.Score) > 1e-9 ||
			math.Abs(got.SuccessRate-base.SuccessRate) > 1e-9 ||
			math.Abs(got.LatencyScore-base.LatencyScore) > 1e-9 {
			t.Fatalf("跨仓库同样本分数应不变: %s %+v vs %+v", states[i].RegistryHost, got, base)
		}
	}
	if FormulaVersion != "B-DYNAMIC-SCORE-FORMULA" {
		t.Fatalf("FormulaVersion 被改动: %s", FormulaVersion)
	}
	if DynamicSampleWindow() != 50 {
		t.Fatalf("动态评分窗口被改动: %d", DynamicSampleWindow())
	}
	// 冻结权重：SR=0.6、LS=0.4，10 样本中 8 成功、TTFB=800 ⇒ 0.6*0.8+0.4*0.5=0.68
	want := 0.6*0.8 + 0.4*0.5
	if math.Abs(base.Score-want) > 1e-9 {
		t.Fatalf("动态评分公式被改动: got %v want %v", base.Score, want)
	}
}
