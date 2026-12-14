package gateway

import (
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
)

func TestColdPreflightImpossiblePair(t *testing.T) {
	g, st, _, body, origin, mirror, os, ms := rangeCacheFixture(t)
	plan, _ := parPlan(t, os, body)
	cand := addRangeOffSource(t, st, time.Now().Unix())
	targets := []fetchTarget{{u: mustURL(t, ms.URL), c: cand}, {u: plan.Upstream}}
	g.parTargets = func(*adapter.Plan) []fetchTarget { return targets }
	sc, ctx := testScope(t)
	r := httptest.NewRequest("GET", "http://gw/blob", nil).WithContext(ctx)
	w := httptest.NewRecorder()
	if g.tryParallel(w, r, plan) || w.Body.Len() != 0 {
		t.Fatal("单流回退前不应写正文")
	}
	if a, b := atomic.LoadInt32(&origin.hits), atomic.LoadInt32(&mirror.hits); a != 0 || b != 0 || sc.PreflightRuns() != 0 {
		t.Fatalf("凑不齐两台仍预检: official=%d mirror=%d runs=%d", a, b, sc.PreflightRuns())
	}
	// 中途接入可用单源，不能提前把空列表写入共享结果。
	srcs, total := g.parPreflightShared(ctx, plan, targets, time.Second)
	if len(srcs) != 1 || total != int64(len(body)) || sc.PreflightRuns() != 1 {
		t.Fatalf("中途预检失效: sources=%d total=%d runs=%d", len(srcs), total, sc.PreflightRuns())
	}
}

func TestColdPreflightExpiredRangeOff(t *testing.T) {
	g, st, _, body, _, mirror, os, ms := rangeCacheFixture(t)
	plan, _ := parPlan(t, os, body)
	cand := addRangeOffSource(t, st, time.Now().Add(-2*time.Hour).Unix())
	targets := []fetchTarget{{u: mustURL(t, ms.URL), c: cand}, {u: plan.Upstream}}
	g.parTargets = func(*adapter.Plan) []fetchTarget { return targets }
	parRun(g, plan)
	if atomic.LoadInt32(&mirror.hits) == 0 {
		t.Fatal("过期负缓存不能跳过预检")
	}
}
