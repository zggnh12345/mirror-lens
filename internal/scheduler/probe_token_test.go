package scheduler

import (
	"context"
	"testing"
	"time"
)

// 3.5.36 G3-E：ReleaseProbe 后必须清除候选上的 ProbeTok 副本，
// 否则后续以失效令牌上报真实故障会被判 token_mismatch，故障记账丢失。
func TestReportAfterProbeReleaseClearsToken(t *testing.T) {
	s := New(nil, Config{Enabled: true})
	base := time.Unix(1700000000, 0)
	s.now = func() time.Time { return base }
	c := Candidate{ID: 1, Name: "degraded"}
	s.Report("docker", c, false, 0) // 打开熔断，冷却 5 分钟
	base = base.Add(6 * time.Minute) // 进入半开
	p := Candidate{ID: 1, Name: "degraded"}
	if !s.ReserveProbe(context.Background(), "docker", &p) {
		t.Fatal("半开探测资格应可占用")
	}
	if p.ProbeTok == 0 {
		t.Fatal("探测令牌应写入候选")
	}
	s.ReleaseProbe("docker", &p)
	p.ProbeTok = 0 // 与 rangeReqCand 修复后的行为一致

	s.ReportOutcome("docker", p, OutcomeFail, 0, Hint{Code: 429, RetryAfter: 2 * time.Minute})
	// 失败若被判 stale 则不会延长冷却；此时 2 分钟后再探测仍应被挡住。
	base = base.Add(2 * time.Minute - time.Second)
	again := Candidate{ID: 1, Name: "degraded"}
	if s.ReserveProbe(context.Background(), "docker", &again) {
		t.Fatal("429 失败必须真正记入冷却，不得因失效令牌变 stale")
	}
}
