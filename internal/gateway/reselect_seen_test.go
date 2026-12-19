package gateway

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/cache"
	"github.com/zggnh12345/mirror-lens/internal/safehttp"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// 代次变化触发重选时，已尝试过的源必须留在 seen 里：
// 否则新快照仍把同一源排在首位时会再次派发它，循环消耗 MaxReselect。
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
		RawBase:  origin.URL,
		RawTTL:   time.Minute,
		Guard:    safehttp.New(safehttp.Options{AllowLoopback: true}),
	})
	sch = scheduler.New(st, scheduler.Config{Enabled: true, MaxCandidates: 2})
	g.SetScheduler(sch)
	// 预热候选顺序：A 分数高应排第一。
	if first := sch.Candidates("github"); len(first) < 2 || first[0].Name != "a" {
		t.Fatalf("预热排序期望 A 优先: %+v", first)
	}

	g.requireToken = true
	rec := do(g, token(t, st), "http://gw/raw/o/r/main/a.txt", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("应 200，得到 %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Body.String(); got != "b-body" {
		t.Fatalf("应由 B 供货，实际 %q", got)
	}
	if got := atomic.LoadInt32(&hitsA); got != 1 {
		t.Fatalf("A 已被尝试且未成功，重选后不得再次派发: hitsA=%d", got)
	}
	if got := atomic.LoadInt32(&hitsB); got != 1 {
		t.Fatalf("B 应被尝试一次: hitsB=%d", got)
	}
}
