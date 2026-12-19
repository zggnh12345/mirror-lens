package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/cache"
	"github.com/zggnh12345/mirror-lens/internal/safehttp"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// 直接经 stream.go 的 upstreamRequestFrom：代次变化触发重选时，已派发过的源
// 必须留在 tried 里；否则新快照仍把它排首位时会再次派发，循环消耗 MaxReselect。
func TestReselectPreservesSeenAcrossEpochChange(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	cs, err := cache.New(filepath.Join(dir, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	origin := srv(t, 0, "origin-body")
	var hitsA, hitsB int32

	var sch *scheduler.Scheduler
	a := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&hitsA, 1) == 1 {
			// 首次访问 A 后写配置（改调度顺序）：在途请求应感知新代次。
			sch.InvalidateLists()
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer a.Close()
	b := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hitsB, 1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("b-body"))
	}))
	defer b.Close()

	addSchedSource(t, st, "a", a.URL, 10, 9000)
	addSchedSource(t, st, "b", b.URL, 1000, 100)

	g := New(st, Options{
		Policies: testGatewayPolicy,
		Cache:    cs,
		Guard:    safehttp.New(safehttp.Options{AllowLoopback: true}),
	})
	sch = scheduler.New(st, scheduler.Config{Enabled: true, MaxCandidates: 2})
	g.SetScheduler(sch)
	// 预热候选顺序：A 分数高应排第一。
	if first := sch.Candidates("github"); len(first) < 2 || first[0].Name != "a" {
		t.Fatalf("预热排序期望 A 优先: %+v", first)
	}
	epochBefore := sch.Epoch()

	plan := g1aPlan(t, origin.URL+"/a.txt", "github")
	resp, _, _, err := g.upstreamRequestFrom(context.Background(), plan, nil, nil)
	if err != nil {
		t.Fatalf("应有 B 供货，得到错误: %v", err)
	}
	if got := g1aBody(t, resp); got != "b-body" {
		t.Fatalf("应由 B 供货，实际 %q", got)
	}
	if got := atomic.LoadInt32(&hitsA); got != 1 {
		t.Fatalf("A 已被尝试且未成功，重选后不得再次派发: hitsA=%d", got)
	}
	if got := atomic.LoadInt32(&hitsB); got != 1 {
		t.Fatalf("B 应被尝试一次: hitsB=%d", got)
	}
	if sch.Epoch() == epochBefore {
		t.Fatal("A 回调中的 InvalidateLists 应已推进代次并触发 stream.go 重选")
	}
}
