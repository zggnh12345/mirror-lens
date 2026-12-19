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

// 重选后新快照仍只有已派发过的源、且官方源也失败时：请求必须失败关闭，
// 不重复派发该源、不空转重选。
func TestMissingAllCandidatesStillFailsClosed(t *testing.T) {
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
	var hitsA, officialHits int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&officialHits, 1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer origin.Close()

	var sch *scheduler.Scheduler
	a := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&hitsA, 1) == 1 {
			// 首次尝试后写配置推进代次：触发在途请求重选。
			sch.InvalidateLists()
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer a.Close()
	addSchedSource(t, st, "A", a.URL, 10, 9000)

	g := New(st, Options{
		Policies: testGatewayPolicy,
		Cache:    cs,
		RawBase:  origin.URL,
		RawTTL:   time.Minute,
		Guard:    safehttp.New(safehttp.Options{AllowLoopback: true}),
	})
	sch = scheduler.New(st, scheduler.Config{Enabled: true, MaxCandidates: 1})
	g.SetScheduler(sch)
	if first := sch.Candidates("github"); len(first) != 1 || first[0].Name != "A" {
		t.Fatalf("预热候选不符: %+v", first)
	}

	g.requireToken = true
	rec := do(g, token(t, st), "http://gw/raw/o/r/main/a.txt", nil)
	if rec.Code == http.StatusOK {
		t.Fatalf("全部候选失败时必须返回失败，实际 200: %s", rec.Body.String())
	}
	if got := atomic.LoadInt32(&hitsA); got != 1 {
		t.Fatalf("已派发过的 A 不得在重选中再次派发: hitsA=%d", got)
	}
	if got := atomic.LoadInt32(&officialHits); got == 0 {
		t.Fatal("官方源应被尝试一次（A 之后无其它镜像候选）")
	}
}
