package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/metrics"
)

// TestParPreflightEarlyStopDoesNotWaitSlowSources 钉死冷拉首字节优化：
// 两台镜像源已确认同一总长后，慢官方源的 1 字节探测不应把预检拖满超时。
// 已取消的慢源结果不得进入可选源，也不得在本轮写回 RangeCap。
func TestParPreflightEarlyStopDoesNotWaitSlowSources(t *testing.T) {
	g, _, _, body, origin, _, os, ms := parFixture(t, 9<<20)
	slowHits := &atomic.Int32{}
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slowHits.Add(1)
		select {
		case <-time.After(10 * time.Second):
		case <-r.Context().Done():
		}
		if r.Context().Err() == nil {
			origin.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(slow.Close)

	plan, cand := parPlan(t, os, body)
	mirror2Srv := &rangeSrv{body: body}
	mirror2 := httptest.NewServer(mirror2Srv)
	t.Cleanup(mirror2.Close)
	cand2 := *cand
	cand2.ID = 2
	cand2.BaseURL = mirror2.URL
	mirrorTarget := fetchTarget{u: mustURL(t, ms.URL+"/v2/library/x/blobs/sha256:abc"), c: cand}
	mirror2Target := fetchTarget{u: mustURL(t, mirror2.URL+"/v2/library/x/blobs/sha256:abc"), c: &cand2}
	originTarget := fetchTarget{u: plan.Upstream}
	slowTarget := fetchTarget{u: mustURL(t, slow.URL+"/v2/library/x/blobs/sha256:abc")}

	before := metrics.PreflightCounters()

	start := time.Now()
	srcs, total := g.parPreflight(context.Background(), plan, []fetchTarget{mirrorTarget, mirror2Target, originTarget, slowTarget}, 0)
	elapsed := time.Since(start)

	if elapsed >= 2*time.Second {
		t.Fatalf("两台镜像已确认后不应等慢源，实际耗时 %v", elapsed)
	}
	if total != int64(len(body)) {
		t.Fatalf("总长应为 %d，实际 %d", len(body), total)
	}
	if len(srcs) < 2 {
		t.Fatalf("至少应保留两台可用源，实际 %d 台", len(srcs))
	}
	for _, s := range srcs {
		if s.t.u.String() == slowTarget.u.String() {
			t.Fatal("慢官方源不应进入可用分片源")
		}
	}
	after := metrics.PreflightCounters()
	if delta := after.Probe["cancelled"] - before.Probe["cancelled"]; delta == 0 {
		t.Fatal("慢源早停应记 cancelled 探测结果")
	}
}
