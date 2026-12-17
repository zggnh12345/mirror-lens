package gateway

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/cache"
	"github.com/zggnh12345/mirror-lens/internal/safehttp"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

func newMinimalGateway(t *testing.T, st *store.Store) (*Gateway, *scheduler.Scheduler) {
	t.Helper()
	dir := t.TempDir()
	cs, err := cache.New(filepath.Join(dir, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	g := New(st, Options{
		Policies: testGatewayPolicy,
		Cache:    cs,
		Guard:    safehttp.New(safehttp.Options{AllowLoopback: true}),
	})
	sch := scheduler.New(st, scheduler.Config{Enabled: true, MaxCandidates: 3, FailCooldown: time.Minute})
	g.SetScheduler(sch)
	return g, sch
}

// T04/F01 反例：快源返回 404 换源成功后，不得残留名额。
func TestT04F01MissReleasesLease(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	origin := srv(t, http.StatusOK, "origin-body")
	miss := srv(t, http.StatusNotFound, "")
	id := addSchedSource(t, st, "miss", miss.URL, 10, 9000)

	g, sch := newMinimalGateway(t, st)
	u, _ := url.Parse(origin.URL + "/a.txt")
	plan := &adapter.Plan{Kind: "raw", Upstream: u, Header: http.Header{}}
	resp, _, _, err := g.upstreamRequestFrom(context.Background(), plan, nil, nil)
	if err != nil {
		t.Fatalf("应回落成功: %v", err)
	}
	_ = resp.Body.Close()
	if held := sch.LeaseHeld(id); held != 0 {
		t.Fatalf("404 换源后快源名额残留: held=%d", held)
	}
}

// T04/F01：503 等可重试镜像响应换源后也不得残留名额。
func TestT04F01RetryableReleasesLease(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	origin := srv(t, http.StatusOK, "origin-body")
	bad := srv(t, http.StatusServiceUnavailable, "")
	id := addSchedSource(t, st, "bad503", bad.URL, 10, 9000)

	g, sch := newMinimalGateway(t, st)
	u, _ := url.Parse(origin.URL + "/a.txt")
	plan := &adapter.Plan{Kind: "raw", Upstream: u, Header: http.Header{}}
	resp, _, _, err := g.upstreamRequestFrom(context.Background(), plan, nil, nil)
	if err != nil {
		t.Fatalf("应回落成功: %v", err)
	}
	_ = resp.Body.Close()
	if held := sch.LeaseHeld(id); held != 0 {
		t.Fatalf("503 换源后快源名额残留: held=%d", held)
	}
}

// T27/F02：跨候选共享同一个等待截止，第二目标耗尽后转非阻塞而非再等一轮。
func TestT27SharedDeadlineChain(t *testing.T) {
	sch := scheduler.New(nil, scheduler.Config{
		Enabled: true, MaxPerSource: 1, WaitTimeout: 160 * time.Millisecond,
		Admission: "wait_then_fallback",
	})
	l1, err := sch.AcquireLease(context.Background(), 1, scheduler.KindNormal)
	if err != nil || l1 == nil {
		t.Fatalf("占满源1失败: %v", err)
	}
	defer l1.Release(l1.Token())
	l2, err := sch.AcquireLease(context.Background(), 2, scheduler.KindNormal)
	if err != nil || l2 == nil {
		t.Fatalf("占满源2失败: %v", err)
	}
	defer l2.Release(l2.Token())

	g := &Gateway{sched: sch}
	deadline := time.Now().Add(sch.WaitTimeout())
	start := time.Now()
	t1 := fetchTarget{c: &scheduler.Candidate{ID: 1}}
	if _, err := g.leaseForUntil(context.Background(), t1, scheduler.KindNormal, deadline); !errors.Is(err, scheduler.ErrLeaseWaitTimeout) {
		t.Fatalf("第一目标应等待超时，得到 %v", err)
	}
	t2 := fetchTarget{c: &scheduler.Candidate{ID: 2}}
	l, err := g.leaseForUntil(context.Background(), t2, scheduler.KindNormal, deadline)
	if l != nil || err != nil {
		t.Fatalf("第二目标预算耗尽应非阻塞返回 (nil,nil)，得到 l=%v err=%v", l, err)
	}
	el := time.Since(start)
	if el > 260*time.Millisecond {
		t.Fatalf("共享截止后不应双倍等待: %v", el)
	}
}

// T34：零预算/空租约不派发，也不触发默认 2s。
func TestT34ZeroBudgetEmptyLease(t *testing.T) {
	sch := scheduler.New(nil, scheduler.Config{Enabled: true, MaxPerSource: 1, WaitTimeout: 2 * time.Second})
	l, err := sch.AcquireLease(context.Background(), 7, scheduler.KindNormal)
	if err != nil || l == nil {
		t.Fatalf("占满名额失败: %v", err)
	}
	defer l.Release(l.Token())
	g := &Gateway{sched: sch}
	start := time.Now()
	got, err := g.leaseForUntil(context.Background(), fetchTarget{c: &scheduler.Candidate{ID: 7}}, scheduler.KindNormal, time.Now().Add(-time.Millisecond))
	if time.Since(start) > 300*time.Millisecond {
		t.Fatalf("零预算等待了默认 2s: %v", time.Since(start))
	}
	if got != nil || err != nil {
		t.Fatalf("要求租约的非阻塞尝试不得返回租约: l=%v err=%v", got, err)
	}
}

// T35：三种交错逐笔归还——(1) 取消先于提交；(2) 超时前释放交接、迟到交接不误判；
// (3) 取消与截止同时就绪时按取消裁决。无迟到派发、双重释放或泄漏。
func TestT35HandoverTimeoutInterleavings(t *testing.T) {
	newSch := func() *scheduler.Scheduler {
		return scheduler.New(nil, scheduler.Config{
			Enabled: true, MaxPerSource: 1, WaitTimeout: 250 * time.Millisecond,
			Admission: "wait_then_fallback",
		})
	}

	t.Run("cancel_before_commit", func(t *testing.T) {
		sch := newSch()
		l0, err := sch.AcquireLease(context.Background(), 5, scheduler.KindNormal)
		if err != nil || l0 == nil {
			t.Fatalf("占满名额失败: %v", err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel() // 取消先于提交
		l, err := sch.AcquireLeaseUntil(ctx, 5, scheduler.KindNormal, time.Now().Add(200*time.Millisecond))
		if l != nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("取消应先终止，得到 l=%v err=%v", l, err)
		}
		l0.Release(l0.Token())
		if held := sch.LeaseHeld(5); held != 0 {
			t.Fatalf("取消交错后残留 held=%d", held)
		}
	})

	t.Run("release_then_handover", func(t *testing.T) {
		sch := newSch()
		l0, err := sch.AcquireLease(context.Background(), 6, scheduler.KindNormal)
		if err != nil || l0 == nil {
			t.Fatalf("占满名额失败: %v", err)
		}
		done := make(chan *scheduler.Lease, 1)
		errCh := make(chan error, 1)
		go func() {
			l, err := sch.AcquireLeaseUntil(context.Background(), 6, scheduler.KindNormal, time.Now().Add(time.Second))
			if err != nil {
				errCh <- err
				return
			}
			done <- l
		}()
		time.Sleep(20 * time.Millisecond)
		l0.Release(l0.Token())
		select {
		case l := <-done:
			if l == nil {
				t.Fatal("等待者应获得交接租约")
			}
			if held := sch.LeaseHeld(6); held != 1 {
				t.Fatalf("交接后 held=%d，期望 1", held)
			}
			l.Release(l.Token())
		case err := <-errCh:
			t.Fatalf("等待者不应超时: %v", err)
		case <-time.After(time.Second):
			t.Fatal("等待者未获交接")
		}
		if held := sch.LeaseHeld(6); held != 0 {
			t.Fatalf("归还后 held=%d，期望 0", held)
		}
	})

	t.Run("cancel_and_deadline_simultaneous", func(t *testing.T) {
		sch := newSch()
		l0, err := sch.AcquireLease(context.Background(), 7, scheduler.KindNormal)
		if err != nil || l0 == nil {
			t.Fatalf("占满名额失败: %v", err)
		}
		for i := 0; i < 20; i++ {
			ctx, cancel := context.WithCancel(context.Background())
			cancel() // 与极短截止同备
			l, err := sch.AcquireLeaseUntil(ctx, 7, scheduler.KindNormal, time.Now().Add(time.Millisecond))
			cancel()
			if l != nil || !errors.Is(err, context.Canceled) {
				l0.Release(l0.Token())
				t.Fatalf("第 %d 次同时就绪应按取消裁决，得到 l=%v err=%v", i+1, l, err)
			}
		}
		l0.Release(l0.Token())
		if held := sch.LeaseHeld(7); held != 0 {
			t.Fatalf("同时就绪交错后残留 held=%d", held)
		}
	})
}

// T34：要求租约的普通链在 (nil,nil) 不是获位时不得无租约派发候选源。
func TestT34NoLeaseNoDispatch(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	origin := srv(t, http.StatusOK, "official-body")
	var hitsA, hitsB int32
	srvCount := func(name string, n *int32) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			atomic.AddInt32(n, 1)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(name))
		}))
	}
	a := srvCount("a", &hitsA)
	defer a.Close()
	b := srvCount("b", &hitsB)
	defer b.Close()
	idA := addSchedSource(t, st, "src-a", a.URL, 10, 9000)
	idB := addSchedSource(t, st, "src-b", b.URL, 20, 8000)

	cs, err := cache.New(filepath.Join(dir, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	g := New(st, Options{Policies: testGatewayPolicy, Cache: cs, Guard: safehttp.New(safehttp.Options{AllowLoopback: true})})
	sch := scheduler.New(st, scheduler.Config{Enabled: true, MaxPerSource: 1, MaxCandidates: 3, WaitTimeout: 60 * time.Millisecond, Admission: "wait_then_fallback"})
	g.SetScheduler(sch)
	lA, err := sch.AcquireLease(context.Background(), idA, scheduler.KindNormal)
	if err != nil || lA == nil {
		t.Fatalf("占满 A 失败: %v", err)
	}
	defer lA.Release(lA.Token())
	lB, err := sch.AcquireLease(context.Background(), idB, scheduler.KindNormal)
	if err != nil || lB == nil {
		t.Fatalf("占满 B 失败: %v", err)
	}
	defer lB.Release(lB.Token())

	u, _ := url.Parse(origin.URL + "/a.txt")
	plan := &adapter.Plan{Kind: "raw", Upstream: u, Header: http.Header{}}
	start := time.Now()
	resp, _, _, err := g.upstreamRequestFrom(context.Background(), plan, nil, nil)
	if err != nil {
		t.Fatalf("候选满载应回落官方源: %v", err)
	}
	_ = resp.Body.Close()
	if el := time.Since(start); el > 400*time.Millisecond {
		t.Fatalf("共享预算耗尽后仍等待过久: %v", el)
	}
	if atomic.LoadInt32(&hitsA)+atomic.LoadInt32(&hitsB) != 0 {
		t.Fatalf("无租约候选被派发: hitsA=%d hitsB=%d", hitsA, hitsB)
	}
	if sch.LeaseHeld(idA) != 1 || sch.LeaseHeld(idB) != 1 {
		t.Fatalf("预占名额被误改: A=%d B=%d", sch.LeaseHeld(idA), sch.LeaseHeld(idB))
	}
}

// T26：等待期间配置代次变化后废弃旧链、按新顺序重选；等待预算不重开。
func TestT26ConfigDuringWaitReselect(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	origin := srv(t, http.StatusOK, "official-body")
	var hitsA, hitsB int32
	srvCount := func(name string, n *int32) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			atomic.AddInt32(n, 1)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(name))
		}))
	}
	a := srvCount("a-body", &hitsA)
	defer a.Close()
	b := srvCount("b-body", &hitsB)
	defer b.Close()
	idA := addSchedSource(t, st, "src-a", a.URL, 10, 9000)
	idB := addSchedSource(t, st, "src-b", b.URL, 1000, 100)

	cs, err := cache.New(filepath.Join(dir, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	g := New(st, Options{Policies: testGatewayPolicy, Cache: cs, Guard: safehttp.New(safehttp.Options{AllowLoopback: true})})
	sch := scheduler.New(st, scheduler.Config{Enabled: true, MaxPerSource: 1, MaxCandidates: 2, WaitTimeout: 600 * time.Millisecond, Admission: "wait_then_fallback"})
	g.SetScheduler(sch)
	if first := sch.Candidates("raw"); len(first) == 0 || first[0].ID != idA {
		t.Fatalf("预热排序期望 A 优先: %+v", first)
	}
	lA, err := sch.AcquireLease(context.Background(), idA, scheduler.KindNormal)
	if err != nil || lA == nil {
		t.Fatalf("占住 A 失败: %v", err)
	}
	u, _ := url.Parse(origin.URL + "/a.txt")
	plan := &adapter.Plan{Kind: "raw", Upstream: u, Header: http.Header{}}
	type result struct {
		body string
		el   time.Duration
		err  error
	}
	ch := make(chan result, 1)
	start := time.Now()
	go func() {
		resp, _, _, err := g.upstreamRequestFrom(context.Background(), plan, nil, nil)
		if err != nil {
			ch <- result{err: err}
			return
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		ch <- result{body: string(body), el: time.Since(start)}
	}()
	time.Sleep(60 * time.Millisecond)
	// 配置变更 + 发布（W1 同款）：旧链作废，按新顺序重选。
	if err := st.SetSchedOrder(store.SchedOrder{Mode: "manual", Orders: map[string][]int64{
		"github": {idB, idA}, "docker": {idB, idA},
	}}); err != nil {
		t.Fatal(err)
	}
	sch.InvalidateLists()
	lA.Release(lA.Token())
	select {
	case r := <-ch:
		if r.err != nil {
			t.Fatalf("重选后请求失败: %v", r.err)
		}
		if r.body != "b-body" {
			t.Fatalf("未按新顺序重选: body=%q hitsA=%d hitsB=%d", r.body, hitsA, hitsB)
		}
		if r.el > 800*time.Millisecond {
			t.Fatalf("重选重开了等待预算: %v", r.el)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("重选后请求超时")
	}
	if atomic.LoadInt32(&hitsA) != 0 {
		t.Fatalf("旧代次候选被派发: hitsA=%d", hitsA)
	}
	if sch.LeaseHeld(idA) != 0 || sch.LeaseHeld(idB) != 0 {
		t.Fatalf("重选后名额泄漏: A=%d B=%d", sch.LeaseHeld(idA), sch.LeaseHeld(idB))
	}
}

// ===== G2-A gateway 侧具名测试补齐（真实断言，不改产品代码/既有测试）=====

func g1aGW(t *testing.T, st *store.Store, cfg scheduler.Config) (*Gateway, *scheduler.Scheduler) {
	t.Helper()
	cs, err := cache.New(filepath.Join(t.TempDir(), "cache"))
	if err != nil {
		t.Fatal(err)
	}
	g := New(st, Options{Policies: testGatewayPolicy, Cache: cs, Guard: safehttp.New(safehttp.Options{AllowLoopback: true})})
	sch := scheduler.New(st, cfg)
	g.SetScheduler(sch)
	return g, sch
}

func g1aSrv(t *testing.T, name string, code int, hits *int32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(hits, 1)
		if code != 0 {
			w.WriteHeader(code)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("ETag", `"`+name+`"`)
		_, _ = io.WriteString(w, name)
	}))
}

func g1aBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	if resp == nil {
		t.Fatal("空响应")
	}
	b, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func g1aPlan(t *testing.T, up, schedKey string, fbs ...adapter.Fallback) *adapter.Plan {
	t.Helper()
	u, err := url.Parse(up)
	if err != nil {
		t.Fatal(err)
	}
	return &adapter.Plan{Kind: "raw", SchedKey: schedKey, Upstream: u, Header: http.Header{}, Fallbacks: fbs}
}

// T04：四模式提交序；前三跨组逆评分、A 满 B 空、wait_then_fallback 先等 A；第 4 不晋升。
func TestT04ManualFourModes(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	var hA, hB, hC, hD int32
	a := g1aSrv(t, "A-body", 0, &hA)
	b := g1aSrv(t, "B-body", 0, &hB)
	c := g1aSrv(t, "C-body", 0, &hC)
	d := g1aSrv(t, "D-body", 0, &hD)
	defer a.Close()
	defer b.Close()
	defer c.Close()
	defer d.Close()
	origin := srv(t, 0, "official-body")

	idA := addSchedSource(t, st, "A", a.URL, 10, 9000)
	idB := addSchedSource(t, st, "B", b.URL, 20, 8000)
	idC := addSchedSource(t, st, "C", c.URL, 30, 7000)
	idD := addSchedSource(t, st, "D", d.URL, 1, 99999) // 评分最高但排第 4
	if err := st.SetSchedOrder(store.SchedOrder{Mode: "manual", Orders: map[string][]int64{
		"github": {idA, idB, idC}, "raw": {idA, idB, idC},
	}}); err != nil {
		t.Fatal(err)
	}

	baseCfg := scheduler.Config{Enabled: true, MaxCandidates: 3, MaxPerSource: 1, WaitTimeout: 40 * time.Millisecond}
	_, sch0 := g1aGW(t, st, baseCfg)
	cands := sch0.Candidates("github")
	if len(cands) != 3 || cands[0].ID != idA || cands[1].ID != idB || cands[2].ID != idC {
		t.Fatalf("manual 前三/上限错误: %+v", cands)
	}
	for _, cd := range cands {
		if cd.ID == idD {
			t.Fatalf("第 4 源被晋升: %+v", cands)
		}
	}

	for _, mode := range []string{"observe", "blocking", "non_blocking", "wait_then_fallback"} {
		cfg := baseCfg
		cfg.Admission = mode
		g, sch := g1aGW(t, st, cfg)
		atomic.StoreInt32(&hD, 0)
		resp, _, _, err := g.upstreamRequestFrom(context.Background(), g1aPlan(t, origin.URL+"/a.txt", "github"), nil, nil)
		if err != nil {
			t.Fatalf("模式 %s 请求失败: %v", mode, err)
		}
		if body := g1aBody(t, resp); body != "A-body" {
			t.Fatalf("模式 %s 首源错: body=%q", mode, body)
		}
		if atomic.LoadInt32(&hD) != 0 {
			t.Fatalf("模式 %s 第 4 源被派发", mode)
		}
		if held := sch.LeaseHeld(idA); held != 0 {
			t.Fatalf("模式 %s 名额残留: %d", mode, held)
		}
	}

	cfg := baseCfg
	cfg.Admission = "wait_then_fallback"
	g, sch := g1aGW(t, st, cfg)
	l, err := sch.AcquireLease(context.Background(), idA, scheduler.KindNormal)
	if err != nil || l == nil {
		t.Fatalf("占满 A 失败: %v", err)
	}
	hA0 := atomic.LoadInt32(&hA)
	start := time.Now()
	resp, _, _, err := g.upstreamRequestFrom(context.Background(), g1aPlan(t, origin.URL+"/a.txt", "github"), nil, nil)
	if err != nil {
		t.Fatalf("A 满后请求失败: %v", err)
	}
	body := g1aBody(t, resp)
	l.Release(l.Token())
	if body != "B-body" {
		t.Fatalf("A 满应先等 A 再降级到 B: body=%q", body)
	}
	if atomic.LoadInt32(&hA) != hA0 {
		t.Fatal("等待期间向满载的 A 派发")
	}
	if atomic.LoadInt32(&hD) != 0 {
		t.Fatal("降级时第 4 源被派发")
	}
	if el := time.Since(start); el > 500*time.Millisecond {
		t.Fatalf("等待超时后未及时降级: %v", el)
	}
	if sch.LeaseHeld(idA) != 0 || sch.LeaseHeld(idB) != 0 {
		t.Fatal("四模式后名额泄漏")
	}
}

// T11：每入口峰值与账本守恒；普通入口不超额，observe 不拒绝不死锁且可归还。
func TestT11PerEntrypointCap(t *testing.T) {
	ctx := context.Background()
	s := scheduler.New(nil, scheduler.Config{
		Enabled: true, MaxPerSource: 3, WaitTimeout: 20 * time.Millisecond, Admission: "non_blocking",
	})
	var ls []*scheduler.Lease
	for i := 0; i < 2; i++ { // dispatch_cap = floor(3*0.8)=2
		l, err := s.AcquireLease(ctx, 11, scheduler.KindNormal)
		if err != nil || l == nil {
			t.Fatalf("普通名额 %d 失败: %v", i, err)
		}
		ls = append(ls, l)
	}
	if l, err := s.TryAcquireLease(ctx, 11, scheduler.KindNormal); l != nil || err != nil {
		t.Fatalf("普通入口超额: l=%v err=%v", l, err)
	}
	hh, err := s.AcquireLease(ctx, 11, scheduler.KindHandover)
	if err != nil || hh == nil {
		t.Fatalf("交接预留名额失败: %v", err)
	}
	if held := s.LeaseHeld(11); held != 3 {
		t.Fatalf("每入口峰值应为 3: %d", held)
	}
	if _, err := s.AcquireLease(ctx, 11, scheduler.KindHandover); !errors.Is(err, scheduler.ErrLeaseAtCap) {
		t.Fatalf("硬顶应拒绝交接: %v", err)
	}
	for _, l := range ls {
		l.Release(l.Token())
	}
	hh.Release(hh.Token())
	if held := s.LeaseHeld(11); held != 0 {
		t.Fatalf("账本未守恒: %d", held)
	}

	so := scheduler.New(nil, scheduler.Config{Enabled: true, MaxPerSource: 1, Admission: "observe"})
	o1, e1 := so.TryAcquireLease(ctx, 12, scheduler.KindNormal)
	o2, e2 := so.TryAcquireLease(ctx, 12, scheduler.KindNormal)
	if e1 != nil || e2 != nil || o1 == nil || o2 == nil {
		t.Fatalf("observe 不应拒绝/死锁: o1=%v o2=%v e1=%v e2=%v", o1, o2, e1, e2)
	}
	if held := so.LeaseHeld(12); held != 2 {
		t.Fatalf("observe 账本应为 2: %d", held)
	}
	o1.Release(o1.Token())
	o2.Release(o2.Token())
	if held := so.LeaseHeld(12); held != 0 {
		t.Fatalf("observe 泄漏: %d", held)
	}
}

// T12：提交前取消——等待失效、资源归还、不误罚源。
func TestT12CancelBeforeCommit(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	id := addSchedSource(t, st, "a", "http://127.0.0.1:1", 10, 9000)
	s := scheduler.New(st, scheduler.Config{
		Enabled: true, MaxPerSource: 1, WaitTimeout: 500 * time.Millisecond, Admission: "wait_then_fallback",
	})
	if got := s.Candidates("github"); len(got) == 0 {
		t.Fatal("夹具应产生候选")
	}
	l, err := s.AcquireLease(context.Background(), id, scheduler.KindNormal)
	if err != nil || l == nil {
		t.Fatalf("占满名额失败: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		nl, e := s.AcquireLease(ctx, id, scheduler.KindNormal)
		if nl != nil {
			nl.Release(nl.Token())
			done <- errors.New("取消后不应获位")
			return
		}
		done <- e
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case e := <-done:
		if !errors.Is(e, context.Canceled) {
			t.Fatalf("取消应返回 context.Canceled: %v", e)
		}
	case <-time.After(time.Second):
		t.Fatal("取消后等待未终止")
	}
	l.Release(l.Token())
	if held := s.LeaseHeld(id); held != 0 {
		t.Fatalf("取消后资源未归还: held=%d", held)
	}
	if got := s.Candidates("github"); len(got) == 0 {
		t.Fatal("取消误罚了源（候选消失）")
	}
	_, _, fails, _, err := st.SourceEvents(id, 10)
	if err != nil || fails != 0 {
		t.Fatalf("取消不应记源失败: fails=%d err=%v", fails, err)
	}
}

// T21：取得名额后、提交前取消，无残留探测和租约；finish 幂等。
func TestT21CancelAfterLeaseBeforeCommit(t *testing.T) {
	s := scheduler.New(nil, scheduler.Config{Enabled: true, MaxPerSource: 1, Admission: "non_blocking"})
	g := &Gateway{sched: s}
	tgt := fetchTarget{c: &scheduler.Candidate{ID: 51}}

	cl, err := g.openChunkLease(context.Background(), tgt)
	if err != nil || cl == nil {
		t.Fatalf("取得名额失败: %v", err)
	}
	if held := s.LeaseHeld(51); held != 1 {
		t.Fatalf("提交前应持 1 名额: %d", held)
	}
	actx, cancel := context.WithCancel(context.Background())
	if !cl.bindAttempt(actx, cancel) {
		t.Fatal("名额有效时 bindAttempt 应成功")
	}
	cancel() // 提交前取消
	cl.finish(nil)
	if held := s.LeaseHeld(51); held != 0 {
		t.Fatalf("取消后残留租约: %d", held)
	}
	cl.finish(nil) // 幂等：不得二次归还
	if held := s.LeaseHeld(51); held != 0 {
		t.Fatalf("重复 finish 后账本错: %d", held)
	}

	// Reclaim 取消路径：回调触发且 attempt ctx 被取消，随后归还。
	cl2, err := g.openChunkLease(context.Background(), tgt)
	if err != nil || cl2 == nil {
		t.Fatalf("第二次取得名额失败: %v", err)
	}
	actx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	if !cl2.bindAttempt(actx2, cancel2) {
		t.Fatal("bindAttempt 应成功")
	}
	if !cl2.l.Reclaim("handover-cancel") {
		t.Fatal("首次 Reclaim 应生效")
	}
	if cl2.l.Reclaim("again") {
		t.Fatal("重复 Reclaim 不应再次生效（双重释放）")
	}
	if !cl2.reclaimed.Load() || actx2.Err() == nil {
		t.Fatal("Reclaim 应标记取消并取消 attempt ctx")
	}
	cl2.finish(nil)
	if held := s.LeaseHeld(51); held != 0 {
		t.Fatalf("Reclaim 后残留租约: %d", held)
	}
}

// T22：上限 5，三指定源均失败且允许降级时后备真实接手。
func TestT22ManualFallbackBudget5(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var h1, h2, h3, hfb int32
	s1 := g1aSrv(t, "", 500, &h1)
	s2 := g1aSrv(t, "", 500, &h2)
	s3 := g1aSrv(t, "", 500, &h3)
	fb := g1aSrv(t, "fallback-body", 0, &hfb)
	defer s1.Close()
	defer s2.Close()
	defer s3.Close()
	defer fb.Close()
	id1 := addSchedSource(t, st, "b1", s1.URL, 10, 9000)
	id2 := addSchedSource(t, st, "b2", s2.URL, 20, 8000)
	id3 := addSchedSource(t, st, "b3", s3.URL, 30, 7000)
	if err := st.SetSchedOrder(store.SchedOrder{Mode: "manual", Orders: map[string][]int64{
		"github": {id1, id2, id3},
	}}); err != nil {
		t.Fatal(err)
	}
	origin := srv(t, 500, "") // 主链官方也失败，迫使后备链接手
	g, sch := g1aGW(t, st, scheduler.Config{
		Enabled: true, MaxCandidates: 5, MaxPerSource: 1, WaitTimeout: 20 * time.Millisecond, Admission: "non_blocking",
	})
	originURL, _ := url.Parse(origin.URL + "/a.txt")
	fbURL, _ := url.Parse(fb.URL)
	plan := g1aPlan(t, origin.URL+"/a.txt", "github")
	plan.LogicalUpstream = originURL
	plan.Cacheable = true
	plan.CacheKey = "t22-key"

	// 显式顺序后备链：三指定源全部失败后由后备真实接手（上限 5 的 S 集合仍来自调度器）。
	var targets []fetchTarget
	for _, c := range sch.Candidates("github") {
		cc := c
		u, ok := sch.Rewrite("github", originURL, cc)
		if ok {
			targets = append(targets, fetchTarget{u: u, c: &cc})
		}
	}
	targets = append(targets, fetchTarget{u: fbURL, fb: true})
	if len(sch.Candidates("github")) != 3 {
		t.Fatal("三指定源应构成 S 集合")
	}
	entry, _, err := g.fetchSeq(context.Background(), plan, nil, targets, relayLegacy)
	if err != nil || entry == nil {
		t.Fatalf("三源失败后后备应接手: entry=%v err=%v h=%d/%d/%d fb=%d", entry, err, h1, h2, h3, hfb)
	}
	if atomic.LoadInt32(&h1) < 1 || atomic.LoadInt32(&h2) < 1 || atomic.LoadInt32(&h3) < 1 {
		t.Fatalf("三指定源应实际失败: h=%d/%d/%d", h1, h2, h3)
	}
	if atomic.LoadInt32(&hfb) < 1 {
		t.Fatal("后备源未被真实派发")
	}
	for _, id := range []int64{id1, id2, id3} {
		if held := sch.LeaseHeld(id); held != 0 {
			t.Fatalf("后备接手后源 %d 名额残留: %d", id, held)
		}
	}
}

// T25：等待期间源故障（Reclaim）交接名额归还；只归还一次、不向失效源补派。
func TestT25FaultDuringWaitHandback(t *testing.T) {
	s := scheduler.New(nil, scheduler.Config{
		Enabled: true, MaxPerSource: 1, WaitTimeout: time.Second, Admission: "blocking",
	})
	id := int64(25)
	l0, err := s.AcquireLease(context.Background(), id, scheduler.KindNormal)
	if err != nil || l0 == nil {
		t.Fatalf("占满名额失败: %v", err)
	}
	waiter := make(chan *scheduler.Lease, 1)
	go func() {
		l, _ := s.AcquireLease(context.Background(), id, scheduler.KindNormal)
		waiter <- l
	}()
	time.Sleep(20 * time.Millisecond)
	if !l0.Reclaim("fault-during-wait") {
		t.Fatal("故障应触发 Reclaim")
	}
	if l0.Reclaim("again") {
		t.Fatal("重复 Reclaim 不应再次归还")
	}
	select {
	case l := <-waiter:
		if l == nil {
			t.Fatal("等待者应获得交接租约")
		}
		if l.Token().ID == l0.Token().ID {
			t.Fatal("交接应产生新租约身份")
		}
		if held := s.LeaseHeld(id); held != 1 {
			t.Fatalf("交接后 held=%d 期望 1", held)
		}
		l.Release(l.Token())
	case <-time.After(time.Second):
		t.Fatal("故障归还后等待者未获交接")
	}
	if held := s.LeaseHeld(id); held != 0 {
		t.Fatalf("故障交接后泄漏: held=%d", held)
	}
}

// T28：强制入口预留池——普通任务不挤占预留；交接请求不排队且受硬顶。
func TestT28HandoverReservation(t *testing.T) {
	ctx := context.Background()
	s := scheduler.New(nil, scheduler.Config{Enabled: true, MaxPerSource: 4, Admission: "non_blocking"})
	var normals []*scheduler.Lease
	for i := 0; i < 3; i++ { // hard=4, dispatch=floor(4*0.8)=3
		l, err := s.AcquireLease(ctx, 28, scheduler.KindNormal)
		if err != nil || l == nil {
			t.Fatalf("普通名额 %d 失败: %v", i, err)
		}
		normals = append(normals, l)
	}
	if l, err := s.TryAcquireLease(ctx, 28, scheduler.KindNormal); l != nil || err != nil {
		t.Fatalf("普通任务挤占预留: l=%v err=%v", l, err)
	}
	start := time.Now()
	h, err := s.AcquireLease(ctx, 28, scheduler.KindHandover) // 用预留池，不排队
	if err != nil || h == nil {
		t.Fatalf("交接请求应即时获位: %v", err)
	}
	if el := time.Since(start); el > 50*time.Millisecond {
		t.Fatalf("交接请求不应排队: %v", el)
	}
	if held := s.LeaseHeld(28); held != 4 {
		t.Fatalf("峰值应为 4: %d", held)
	}
	if _, err := s.AcquireLease(ctx, 28, scheduler.KindHandover); !errors.Is(err, scheduler.ErrLeaseAtCap) {
		t.Fatalf("硬顶应拒绝交接: %v", err)
	}
	for _, l := range normals {
		l.Release(l.Token())
	}
	h.Release(h.Token())
	if held := s.LeaseHeld(28); held != 0 {
		t.Fatalf("账本未守恒: %d", held)
	}
}

// T30：候选上限矩阵（1/3/5、空池、全过滤、官方兜底）。
func TestT30CandidateLimitMatrix(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "limit.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	origin := srv(t, 0, "official-body")
	for i := 0; i < 6; i++ {
		s := g1aSrv(t, "m", 0, new(int32))
		defer s.Close()
		addSchedSource(t, st, "m"+string(rune('a'+i)), s.URL, int64(i+1), int64(9000-i*100))
	}
	_, sch := g1aGW(t, st, scheduler.Config{Enabled: true, MaxCandidates: 3})
	for _, tc := range []struct{ limit, want int }{{1, 1}, {3, 3}, {5, 5}} {
		got := sch.CandidatesN("github", tc.limit)
		if len(got) != tc.want {
			t.Fatalf("CandidatesN(%d)=%d，期望 %d", tc.limit, len(got), tc.want)
		}
	}
	if got := sch.Candidates("github"); len(got) != 3 {
		t.Fatalf("默认上限应为 3: %d", len(got))
	}

	// 空池 / 全过滤：无候选时 targets 只剩官方 target，实际由官方兜底。
	st2, err := store.Open(filepath.Join(t.TempDir(), "empty.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	g2, sch2 := g1aGW(t, st2, scheduler.Config{Enabled: true, MaxCandidates: 3})
	if got := sch2.Candidates("github"); len(got) != 0 {
		t.Fatalf("空池应无候选: %+v", got)
	}
	plan := g1aPlan(t, origin.URL+"/a.txt", "github")
	resp, _, _, err := g2.upstreamRequestFrom(context.Background(), plan, nil, nil)
	if err != nil {
		t.Fatalf("无候选应官方兜底: %v", err)
	}
	if body := g1aBody(t, resp); body != "official-body" {
		t.Fatalf("官方兜底内容错: %q", body)
	}
}

// T33：交接租约身份重建；失效等待者跳过、有效直接使用、不重复申请。
func TestT33HandoverRevalidation(t *testing.T) {
	s := scheduler.New(nil, scheduler.Config{
		Enabled: true, MaxPerSource: 1, WaitTimeout: time.Second, Admission: "blocking",
	})
	id := int64(33)
	l0, err := s.AcquireLease(context.Background(), id, scheduler.KindNormal)
	if err != nil || l0 == nil {
		t.Fatalf("占满名额失败: %v", err)
	}
	good := make(chan *scheduler.Lease, 1)
	go func() {
		l, _ := s.AcquireLease(context.Background(), id, scheduler.KindNormal)
		good <- l
	}()
	cctx, ccancel := context.WithCancel(context.Background())
	bad := make(chan error, 1)
	go func() {
		l, e := s.AcquireLease(cctx, id, scheduler.KindNormal)
		if l != nil {
			l.Release(l.Token())
		}
		bad <- e
	}()
	time.Sleep(20 * time.Millisecond)
	ccancel() // 失效等待者
	l0.Release(l0.Token())
	select {
	case l := <-good:
		if l == nil {
			t.Fatal("有效等待者应获交接")
		}
		if l.Token().ID == l0.Token().ID {
			t.Fatal("交接应重建租约身份，不复用旧 Token")
		}
		if held := s.LeaseHeld(id); held != 1 {
			t.Fatalf("仅一个有效交接，held=%d", held)
		}
		l.Release(l.Token())
	case <-time.After(time.Second):
		t.Fatal("有效等待者未获交接")
	}
	select {
	case e := <-bad:
		if !errors.Is(e, context.Canceled) {
			t.Fatalf("失效等待者应取消: %v", e)
		}
	case <-time.After(time.Second):
		t.Fatal("失效等待者未终止")
	}
	if held := s.LeaseHeld(id); held != 0 {
		t.Fatalf("交接后泄漏: held=%d", held)
	}
}

// T38：上限 3 且三源实际失败，不再尝试第四镜像，验既有兜底。
func TestT38ManualAllTried(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var h1, h2, h3, h4 int32
	s1 := g1aSrv(t, "", 500, &h1)
	s2 := g1aSrv(t, "", 500, &h2)
	s3 := g1aSrv(t, "", 500, &h3)
	s4 := g1aSrv(t, "fourth", 0, &h4)
	defer s1.Close()
	defer s2.Close()
	defer s3.Close()
	defer s4.Close()
	id1 := addSchedSource(t, st, "f1", s1.URL, 10, 9000)
	id2 := addSchedSource(t, st, "f2", s2.URL, 20, 8000)
	id3 := addSchedSource(t, st, "f3", s3.URL, 30, 7000)
	addSchedSource(t, st, "f4", s4.URL, 1, 99999) // 评分最高但不在前三
	if err := st.SetSchedOrder(store.SchedOrder{Mode: "manual", Orders: map[string][]int64{
		"github": {id1, id2, id3}, "raw": {id1, id2, id3},
	}}); err != nil {
		t.Fatal(err)
	}
	origin := srv(t, 0, "official-body")
	g, sch := g1aGW(t, st, scheduler.Config{
		Enabled: true, MaxCandidates: 3, MaxPerSource: 1, WaitTimeout: 20 * time.Millisecond, Admission: "non_blocking",
	})
	resp, _, _, err := g.upstreamRequestFrom(context.Background(), g1aPlan(t, origin.URL+"/a.txt", "github"), nil, nil)
	if err != nil {
		t.Fatalf("三源失败后应官方兜底: %v", err)
	}
	if body := g1aBody(t, resp); body != "official-body" {
		t.Fatalf("兜底内容错: %q", body)
	}
	if h1 != 1 || h2 != 1 || h3 != 1 {
		t.Fatalf("三源应各试一次: %d/%d/%d", h1, h2, h3)
	}
	if h4 != 0 {
		t.Fatalf("不应尝试第四镜像: h4=%d", h4)
	}
	for _, id := range []int64{id1, id2, id3} {
		if held := sch.LeaseHeld(id); held != 0 {
			t.Fatalf("源 %d 名额残留: %d", id, held)
		}
	}
}

// T39：全不可派发/持续失败时补位有限终止，不误扣名额、不泄漏。
func TestT39PrefilterRefillTermination(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var h []int32
	counters := make([]*int32, 3)
	for i := range counters {
		counters[i] = new(int32)
		s := g1aSrv(t, "", 500, counters[i])
		defer s.Close()
		addSchedSource(t, st, "r"+string(rune('a'+i)), s.URL, int64(i+1), int64(9000-i*100))
	}
	_ = h
	origin := srv(t, 0, "official-body")
	g, sch := g1aGW(t, st, scheduler.Config{
		Enabled: true, MaxCandidates: 3, MaxPerSource: 1, WaitTimeout: 20 * time.Millisecond, Admission: "non_blocking",
	})
	start := time.Now()
	resp, _, _, err := g.upstreamRequestFrom(context.Background(), g1aPlan(t, origin.URL+"/a.txt", "github"), nil, nil)
	el := time.Since(start)
	if err != nil {
		t.Fatalf("补位终止后应官方兜底: %v", err)
	}
	if body := g1aBody(t, resp); body != "official-body" {
		t.Fatalf("兜底内容错: %q", body)
	}
	if el > time.Second {
		t.Fatalf("持续失败未有限终止: %v", el)
	}
	total := int(atomic.LoadInt32(counters[0])) + int(atomic.LoadInt32(counters[1])) + int(atomic.LoadInt32(counters[2]))
	if total > 3 {
		t.Fatalf("补位重复派发同一源: total=%d", total)
	}
	for i := range counters {
		if held := sch.LeaseHeld(int64(i + 1)); held != 0 {
			t.Fatalf("补位后名额泄漏: src=%d held=%d", i+1, held)
		}
	}
}

// T41：旧重建晚于设置变更返回时不得覆盖新顺序（epoch 有效性 + 新快照）。
func TestT41LateCacheRebuild(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	idA := addSchedSource(t, st, "a", "http://127.0.0.1:1", 10, 100)
	idB := addSchedSource(t, st, "b", "http://127.0.0.1:2", 20, 9000)
	s := scheduler.New(st, scheduler.Config{Enabled: true, ListTTL: time.Minute})
	old := s.Candidates("github")
	if len(old) == 0 || old[0].ID != idB {
		t.Fatalf("初始按评分 B 优先: %+v", old)
	}
	oldEpoch := old[0].Epoch
	if err := st.SetSchedOrder(store.SchedOrder{Mode: "manual", Orders: map[string][]int64{
		"github": {idA, idB},
	}}); err != nil {
		t.Fatal(err)
	}
	s.InvalidateLists()
	fresh := s.Candidates("github")
	if len(fresh) != 2 || fresh[0].ID != idA || fresh[1].ID != idB {
		t.Fatalf("新顺序未生效: %+v", fresh)
	}
	if fresh[0].Epoch <= oldEpoch {
		t.Fatalf("新快照 epoch 应递增: old=%d fresh=%d", oldEpoch, fresh[0].Epoch)
	}
	if s.EpochValid(oldEpoch) {
		t.Fatal("旧 epoch 应失效（迟到旧结果不能覆盖）")
	}
	if !s.EpochValid(fresh[0].Epoch) {
		t.Fatal("新 epoch 应有效")
	}
}

// T44：gateway 级并发补位与提交前后取消——逐步核 S（提交次数）/R（租约峰值）/
// N（中性回滚），峰值不超额、账本守恒、预算非负、共享截止有界、持续失败有界终止。
func TestT44ConcurrentRefillLedger(t *testing.T) {
	t.Run("同源争用峰值与账本守恒", func(t *testing.T) {
		st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		var hits, curHeld, peakHeld atomic.Int32
		slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			h := curHeld.Add(1)
			for {
				m := peakHeld.Load()
				if h <= m || peakHeld.CompareAndSwap(m, h) {
					break
				}
			}
			time.Sleep(15 * time.Millisecond)
			curHeld.Add(-1)
			w.Header().Set("ETag", `"A-body"`)
			_, _ = io.WriteString(w, "A-body")
		}))
		defer slow.Close()
		origin := srv(t, 0, "official-body")
		idA := addSchedSource(t, st, "A", slow.URL, 10, 9000)
		g, sch := g1aGW(t, st, scheduler.Config{
			Enabled: true, MaxCandidates: 2, MaxPerSource: 1, WaitTimeout: 300 * time.Millisecond, Admission: "wait_then_fallback",
		})
		plan := g1aPlan(t, origin.URL+"/a.txt", "github")
		var wg sync.WaitGroup
		errs := make(chan error, 2)
		bodies := make(chan string, 2)
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				resp, _, _, err := g.upstreamRequestFrom(context.Background(), plan, nil, nil)
				if err != nil {
					errs <- err
					return
				}
				bodies <- g1aBody(t, resp)
			}()
		}
		wg.Wait()
		close(errs)
		close(bodies)
		for err := range errs {
			t.Fatalf("并发请求失败: %v", err)
		}
		served := 0
		for b := range bodies {
			if b != "A-body" {
				t.Fatalf("应都经由 A 供数，got %q", b)
			}
			served++
		}
		if served != 2 {
			t.Fatalf("成功完成数 S=%d，want 2", served)
		}
		if got := peakHeld.Load(); got > 1 {
			t.Fatalf("同源租约峰值 R=%d 超额 (>1)", got)
		}
		if held := sch.LeaseHeld(idA); held != 0 {
			t.Fatalf("并发后账本未守恒: held=%d", held)
		}
		if got := hits.Load(); got != 2 {
			t.Fatalf("提交后派发次数 S=%d，want 2（取消/回滚不计）", got)
		}
	})

	t.Run("提交前取消不计数不占名额", func(t *testing.T) {
		st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		var hA int32
		a := g1aSrv(t, "A-body", 0, &hA)
		defer a.Close()
		origin := srv(t, 0, "official-body")
		idA := addSchedSource(t, st, "A", a.URL, 10, 9000)
		g, sch := g1aGW(t, st, scheduler.Config{Enabled: true, MaxCandidates: 2, MaxPerSource: 1, Admission: "non_blocking"})
		plan := g1aPlan(t, origin.URL+"/a.txt", "github")
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		resp, _, _, err := g.upstreamRequestFrom(ctx, plan, nil, nil)
		if err == nil {
			if resp != nil {
				resp.Body.Close()
			}
			t.Fatal("已取消请求不应成功")
		}
		if got := atomic.LoadInt32(&hA); got != 0 {
			t.Fatalf("提交前取消仍派发到源: hits=%d", got)
		}
		if held := sch.LeaseHeld(idA); held != 0 {
			t.Fatalf("提交前取消残留名额: held=%d", held)
		}
	})

	t.Run("连接失败换下一候选并回滚预留", func(t *testing.T) {
		st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		deadURL := dead.URL
		dead.Close()
		var hB int32
		b := g1aSrv(t, "B-body", 0, &hB)
		defer b.Close()
		origin := srv(t, 0, "official-body")
		idA := addSchedSource(t, st, "A", deadURL, 10, 9000)
		idB := addSchedSource(t, st, "B", b.URL, 20, 100)
		g, sch := g1aGW(t, st, scheduler.Config{Enabled: true, MaxCandidates: 2, MaxPerSource: 1, Admission: "non_blocking"})
		plan := g1aPlan(t, origin.URL+"/a.txt", "github")
		resp, _, _, err := g.upstreamRequestFrom(context.Background(), plan, nil, nil)
		if err != nil {
			t.Fatalf("A 连接失败后应回落 B: %v", err)
		}
		if body := g1aBody(t, resp); body != "B-body" {
			t.Fatalf("应由 B 供数，got %q", body)
		}
		if got := atomic.LoadInt32(&hB); got != 1 {
			t.Fatalf("B 提交派发次数=%d，want 1", got)
		}
		if sch.LeaseHeld(idA) != 0 || sch.LeaseHeld(idB) != 0 {
			t.Fatalf("连接失败回滚后名额残留: A=%d B=%d", sch.LeaseHeld(idA), sch.LeaseHeld(idB))
		}
	})

	t.Run("预留回滚后下一候选竞争与共享截止", func(t *testing.T) {
		st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		var hA, hB int32
		a := g1aSrv(t, "A-body", 0, &hA)
		b := g1aSrv(t, "B-body", 0, &hB)
		defer a.Close()
		defer b.Close()
		origin := srv(t, 0, "official-body")
		idA := addSchedSource(t, st, "A", a.URL, 10, 9000)
		idB := addSchedSource(t, st, "B", b.URL, 20, 100)
		g, sch := g1aGW(t, st, scheduler.Config{
			Enabled: true, MaxCandidates: 2, MaxPerSource: 1, WaitTimeout: 800 * time.Millisecond, Admission: "wait_then_fallback",
		})
		holdA, err := sch.AcquireLease(context.Background(), idA, scheduler.KindNormal)
		if err != nil || holdA == nil {
			t.Fatalf("占住 A 失败: %v", err)
		}
		holdB, err := sch.AcquireLease(context.Background(), idB, scheduler.KindNormal)
		if err != nil || holdB == nil {
			t.Fatalf("占住 B 失败: %v", err)
		}
		// A、B 都被外部占满：共享截止短于 WaitTimeout，必须按截止有界失败而不是等 800ms。
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
		defer cancel()
		start := time.Now()
		resp, _, _, err := g.upstreamRequestFrom(ctx, g1aPlan(t, origin.URL+"/a.txt", "github"), nil, nil)
		elapsed := time.Since(start)
		if err == nil {
			if resp != nil {
				resp.Body.Close()
			}
			t.Fatal("A/B 均满且截止极短，不应成功")
		}
		if elapsed > 400*time.Millisecond {
			t.Fatalf("共享截止未生效：耗时 %v（WaitTimeout=800ms）", elapsed)
		}
		if sch.LeaseHeld(idA) != 1 || sch.LeaseHeld(idB) != 1 {
			t.Fatalf("失败请求改坏了外部租约: A=%d B=%d", sch.LeaseHeld(idA), sch.LeaseHeld(idB))
		}
		holdA.Release(holdA.Token())
		// A 释放后，下一候选竞争能拿到 A。
		resp2, _, _, err := g.upstreamRequestFrom(context.Background(), g1aPlan(t, origin.URL+"/b.txt", "github"), nil, nil)
		if err != nil {
			t.Fatalf("回滚后应成功: %v", err)
		}
		if body := g1aBody(t, resp2); body != "A-body" {
			t.Fatalf("释放 A 后应由 A 供数，got %q", body)
		}
		holdB.Release(holdB.Token())
		if sch.LeaseHeld(idA) != 0 || sch.LeaseHeld(idB) != 0 {
			t.Fatalf("收尾名额残留: A=%d B=%d", sch.LeaseHeld(idA), sch.LeaseHeld(idB))
		}
	})

	t.Run("持续失败有界终止", func(t *testing.T) {
		st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		var hA, hB int32
		a := g1aSrv(t, "A-body", http.StatusInternalServerError, &hA)
		b := g1aSrv(t, "B-body", http.StatusInternalServerError, &hB)
		defer a.Close()
		defer b.Close()
		origin := srv(t, 0, "official-body")
		addSchedSource(t, st, "A", a.URL, 10, 9000)
		addSchedSource(t, st, "B", b.URL, 20, 100)
		g, sch := g1aGW(t, st, scheduler.Config{Enabled: true, MaxCandidates: 2, MaxPerSource: 1, Admission: "non_blocking"})
		resp, _, _, err := g.upstreamRequestFrom(context.Background(), g1aPlan(t, origin.URL+"/a.txt", "github"), nil, nil)
		if err != nil {
			t.Fatalf("官方兜底应成功: %v", err)
		}
		if body := g1aBody(t, resp); body != "official-body" {
			t.Fatalf("应由官方兜底，got %q", body)
		}
		if gotA, gotB := atomic.LoadInt32(&hA), atomic.LoadInt32(&hB); gotA != 1 || gotB != 1 {
			t.Fatalf("持续失败应有界终止（各试一次）: A=%d B=%d", gotA, gotB)
		}
		if sch.LeaseHeld(1) != 0 || sch.LeaseHeld(2) != 0 {
			t.Fatalf("失败链名额残留")
		}
	})
}

// T45：配置发布/提交双序——发布后的新请求只用新顺序，旧代次不认领、不跨轮释放。
func TestT45ConfigPublishCommitOrder(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var hA, hB int32
	a := g1aSrv(t, "A-body", 0, &hA)
	b := g1aSrv(t, "B-body", 0, &hB)
	defer a.Close()
	defer b.Close()
	origin := srv(t, 0, "official-body")
	idA := addSchedSource(t, st, "A", a.URL, 10, 100)
	idB := addSchedSource(t, st, "B", b.URL, 20, 9000)
	g, sch := g1aGW(t, st, scheduler.Config{
		Enabled: true, MaxCandidates: 3, MaxPerSource: 2, WaitTimeout: 20 * time.Millisecond, Admission: "non_blocking",
	})
	// 发布前：按评分 B 优先。
	resp, _, _, err := g.upstreamRequestFrom(context.Background(), g1aPlan(t, origin.URL+"/a.txt", "github"), nil, nil)
	if err != nil || g1aBody(t, resp) != "B-body" {
		t.Fatalf("发布前应按评分 B 优先: err=%v", err)
	}
	oldEpoch := sch.Epoch()
	// 先提交配置，再发布（InvalidateLists）——双序。
	if err := st.SetSchedOrder(store.SchedOrder{Mode: "manual", Orders: map[string][]int64{
		"github": {idA, idB},
	}}); err != nil {
		t.Fatal(err)
	}
	sch.InvalidateLists()
	if sch.Epoch() <= oldEpoch {
		t.Fatalf("发布应递增代次: %d -> %d", oldEpoch, sch.Epoch())
	}
	resp, _, _, err = g.upstreamRequestFrom(context.Background(), g1aPlan(t, origin.URL+"/a.txt", "github"), nil, nil)
	if err != nil {
		t.Fatalf("发布后请求失败: %v", err)
	}
	if body := g1aBody(t, resp); body != "A-body" {
		t.Fatalf("发布后新请求应用新顺序 A，不得用失效手动顺序/禁用源: %q", body)
	}
	if hA < 1 || hB < 1 {
		t.Fatalf("新旧顺序应各被实际派发: hA=%d hB=%d", hA, hB)
	}
	if sch.EpochValid(oldEpoch) {
		t.Fatal("旧代次未被废弃（旧轮不得认领）")
	}
	if sch.LeaseHeld(idA) != 0 || sch.LeaseHeld(idB) != 0 {
		t.Fatal("双序后名额泄漏/跨轮释放")
	}
	// 旧轮结果晚到：只进事件账，不污染新轮顺序与状态。
	sch.ReportOutcome("github", scheduler.Candidate{ID: idA, Name: "A", BaseURL: a.URL, Epoch: oldEpoch}, scheduler.OutcomeFail, time.Millisecond)
	cs := sch.Candidates("github")
	if len(cs) == 0 || cs[0].ID != idA {
		t.Fatalf("旧代次失败结果污染了新轮顺序: %+v", cs)
	}
	if !sch.EpochValid(sch.Epoch()) || sch.EpochValid(oldEpoch) {
		t.Fatal("代次有效性被旧结果破坏")
	}
	// 旧轮回滚晚于新轮认领：旧轮释放 B 不得跨轮释放新轮在 A 上的名额。
	lOld, err := sch.AcquireLease(context.Background(), idB, scheduler.KindNormal)
	if err != nil || lOld == nil {
		t.Fatalf("旧轮占位失败: %v", err)
	}
	lNew, err := sch.AcquireLease(context.Background(), idA, scheduler.KindNormal)
	if err != nil || lNew == nil {
		t.Fatalf("新轮认领失败: %v", err)
	}
	lOld.Release(lOld.Token())
	if sch.LeaseHeld(idA) != 1 {
		t.Fatalf("旧轮回滚跨轮释放了新轮名额: heldA=%d", sch.LeaseHeld(idA))
	}
	if sch.LeaseHeld(idB) != 0 {
		t.Fatalf("旧轮 B 未回收: heldB=%d", sch.LeaseHeld(idB))
	}
	lNew.Release(lNew.Token())
	// 旧轮通知与取消同时就绪：发布与取消并发交错，不误报耗尽、不残留名额。
	baseEpoch := sch.Epoch()
	var raceWG sync.WaitGroup
	raceWG.Add(2)
	go func() {
		defer raceWG.Done()
		for i := 0; i < 20; i++ {
			sch.InvalidateLists()
		}
	}()
	go func() {
		defer raceWG.Done()
		for i := 0; i < 20; i++ {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if l, _ := sch.AcquireLease(ctx, idA, scheduler.KindNormal); l != nil {
				l.Release(l.Token())
			}
		}
	}()
	raceWG.Wait()
	if sch.Epoch() <= baseEpoch {
		t.Fatalf("并发发布未推进代次: %d -> %d", baseEpoch, sch.Epoch())
	}
	resp, _, _, err = g.upstreamRequestFrom(context.Background(), g1aPlan(t, origin.URL+"/a.txt", "github"), nil, nil)
	if err != nil {
		t.Fatalf("并发发布后请求失败: %v", err)
	}
	if body := g1aBody(t, resp); body != "A-body" {
		t.Fatalf("旧轮通知/取消交错后顺序被污染: %q", body)
	}
	if sch.LeaseHeld(idA) != 0 || sch.LeaseHeld(idB) != 0 {
		t.Fatalf("并发交错后名额残留: A=%d B=%d", sch.LeaseHeld(idA), sch.LeaseHeld(idB))
	}
}
