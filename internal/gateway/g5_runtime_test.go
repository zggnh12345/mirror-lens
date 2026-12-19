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

// 探测/统计写回（InvalidateCandidates）只清候选缓存，不推进配置代次：
// 在途请求不会被判过期打断，正常拿到响应。
func TestG5ProbeCacheInvalidateDoesNotInterruptInflight(t *testing.T) {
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
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("origin"))
	}))
	defer origin.Close()

	entered := make(chan struct{})
	release := make(chan struct{})
	var hitsA int32
	a := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hitsA, 1)
		close(entered)
		<-release
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("inflight-ok"))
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
	sch := scheduler.New(st, scheduler.Config{Enabled: true, MaxCandidates: 3})
	g.SetScheduler(sch)
	if first := sch.Candidates("github"); len(first) == 0 || first[0].Name != "A" {
		t.Fatalf("预热排序期望 A 优先: %+v", first)
	}
	g.requireToken = true
	tok := token(t, st)

	type result struct {
		rec *httptest.ResponseRecorder
	}
	ch := make(chan result, 1)
	go func() {
		ch <- result{rec: do(g, tok, "http://gw/raw/o/r/main/a.txt", nil)}
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("请求未进入源 A")
	}
	epoch := sch.Epoch()
	sch.InvalidateCandidates() // 模拟探测提交/统计写回的缓存失效
	if !sch.EpochValid(epoch) || sch.Epoch() != epoch {
		t.Fatalf("运行期缓存失效不得推进配置代次: before=%d after=%d", epoch, sch.Epoch())
	}
	close(release)
	select {
	case r := <-ch:
		if r.rec.Code != http.StatusOK || r.rec.Body.String() != "inflight-ok" {
			t.Fatalf("在途请求被运行期缓存失效打断: code=%d body=%q", r.rec.Code, r.rec.Body.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("请求超时")
	}
	if got := atomic.LoadInt32(&hitsA); got != 1 {
		t.Fatalf("在途请求不得因缓存失效重选/重派发: hitsA=%d", got)
	}
}
