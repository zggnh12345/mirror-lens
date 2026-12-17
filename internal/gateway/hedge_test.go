package gateway

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// L1-D1 回归：对冲落败路在 KeepProbe 下必须由胜者出口排水归还半开探测资格，
// 否则该源的 probing 永久为 true，之后一直 errProbeBusy。
func TestHedgeLoserReleasesHalfOpenProbe(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(400 * time.Millisecond)
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "slow")
	}))
	defer slow.Close()
	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(60 * time.Millisecond)
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "fast")
	}))
	defer fast.Close()
	fastID := addSchedSource(t, st, "fast", fast.URL, 1, 1000)
	slowID := addSchedSource(t, st, "slow", slow.URL, 100, 100)
	g, sch := g1aGW(t, st, scheduler.Config{Enabled: true, FailCooldown: 10 * time.Millisecond})
	g.hedge = HedgeOptions{Enabled: true, After: 20 * time.Millisecond, Grace: 10 * time.Millisecond}
	_ = fastID
	// 把慢源打进熔断半开态，让 ReserveProbe 真正占用探测资格。
	cs := sch.Candidates("github")
	if len(cs) < 2 {
		t.Fatalf("候选不足: n=%d", len(cs))
	}
	var slowCand scheduler.Candidate
	for _, c := range cs {
		if c.ID == slowID {
			slowCand = c
		}
	}
	if slowCand.ID == 0 {
		t.Fatal("未找到慢源候选")
	}
	sch.ReportOutcome("github", slowCand, scheduler.OutcomeFail, 0)
	time.Sleep(20 * time.Millisecond)
	// 半开候选按序在前：慢源先发，快源 20ms 后作为对冲补上。
	cs = sch.Candidates("github")
	slowCand = cs[0]
	if slowCand.ID != slowID {
		for _, c := range cs {
			if c.ID == slowID {
				slowCand = c
			}
		}
	}
	slowCand.KeepProbe = true
	fastCand := cs[len(cs)-1]
	if fastCand.ID != fastID {
		for _, c := range cs {
			if c.ID == fastID {
				fastCand = c
			}
		}
	}
	fastCand.KeepProbe = true
	mk := func(c scheduler.Candidate) fetchTarget {
		u, _ := url.Parse(slow.URL + "/file")
		if c.ID == fastID {
			u, _ = url.Parse(fast.URL + "/file")
		}
		return fetchTarget{u: u, c: &c}
	}
	targets := []fetchTarget{mk(slowCand), mk(fastCand)}
	plan := &adapter.Plan{Kind: "raw", SchedKey: "github", Upstream: mustParse(t, fast.URL), Header: http.Header{}}
	up, win, _, err := g.pickUpstream(context.Background(), plan, nil, targets)
	if err != nil || up == nil || win < 0 {
		t.Fatalf("pickUpstream 失败: up=%v win=%d err=%v", up != nil, win, err)
	}
	up.cancel()
	_ = up.resp.Body.Close()
	// 落败路的 goroutine 在取消后回写 errHedgeCanceled；排水必须随后归还资格。
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		c := scheduler.Candidate{ID: slowID, KeepProbe: true}
		if sch.ReserveProbe(context.Background(), "github", &c) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("对冲落败路未归还半开探测资格（b.probing 泄漏）: kind=github id=%d", slowID)
}

// L1-D5 回归：用屏障强制“取消早于 ReserveProbe”，证明 ctx.Done 的排水
// 能归还时点扫描看不到的迟到 KeepProbe 占用；仅靠旧扫描必失败。
func TestHedgeClientCancelDrainsLateProbe(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "ok")
	}))
	defer srv.Close()
	id := addSchedSource(t, st, "slow", srv.URL, 10, 100)
	g, sch := g1aGW(t, st, scheduler.Config{Enabled: true, FailCooldown: 10 * time.Millisecond})
	g.hedge = HedgeOptions{Enabled: true, After: 20 * time.Millisecond, Grace: 10 * time.Millisecond}
	cs := sch.Candidates("github")
	var cand scheduler.Candidate
	for _, c := range cs {
		if c.ID == id {
			cand = c
		}
	}
	if cand.ID == 0 {
		t.Fatal("未找到源候选")
	}
	sch.ReportOutcome("github", cand, scheduler.OutcomeFail, 0)
	time.Sleep(20 * time.Millisecond)
	cs = sch.Candidates("github")
	for _, c := range cs {
		if c.ID == id {
			cand = c
		}
	}
	cand.KeepProbe = true
	u, _ := url.Parse(srv.URL + "/file")
	targets := []fetchTarget{{u: u, c: &cand}}
	plan := &adapter.Plan{Kind: "raw", SchedKey: "github", Upstream: mustParse(t, srv.URL), Header: http.Header{}}
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	prevHook := probeAcquireHook
	probeAcquireHook = func() {
		once.Do(func() {
			close(entered)
			<-release
		})
	}
	defer func() { probeAcquireHook = prevHook }()
	ctx, cancel := context.WithCancel(context.Background())
	ret := make(chan error, 1)
	go func() {
		up, _, _, e := g.pickUpstream(ctx, plan, nil, targets)
		if up != nil {
			up.cancel()
			_ = up.resp.Body.Close()
		}
		ret <- e
	}()
	<-entered
	cancel()
	if e := <-ret; e == nil {
		t.Fatal("取消后不应返回成功上游")
	}
	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		c := scheduler.Candidate{ID: id, KeepProbe: true}
		if sch.ReserveProbe(context.Background(), "github", &c) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("取消出口未归还迟到占用: kind=github id=%d", id)
}

func mustParse(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// hedgeTargets 把若干 httptest server 包成按顺序排列的候选。
func hedgeTargets(srvs ...*httptest.Server) []fetchTarget {
	out := make([]fetchTarget, 0, len(srvs))
	for _, s := range srvs {
		u, _ := url.Parse(s.URL + "/file")
		out = append(out, fetchTarget{u: u})
	}
	return out
}

func hedgePlan() *adapter.Plan { return &adapter.Plan{} }

// hedgeOfficialTargets 让第一个目标是候选源，第二个是主官方源。
// 主官方源没有 Candidate；候选源的错误不能覆盖官方错误。
func hedgeOfficialTargets(t *testing.T, candidate, official *httptest.Server) []fetchTarget {
	t.Helper()
	cu, err := url.Parse(candidate.URL + "/file")
	if err != nil {
		t.Fatal(err)
	}
	ou, err := url.Parse(official.URL + "/file")
	if err != nil {
		t.Fatal(err)
	}
	return []fetchTarget{
		{u: cu, c: &scheduler.Candidate{ID: 1, Name: "candidate"}},
		{u: ou},
	}
}

func hedgeAuthServer(t *testing.T, status int, challenge string, delay time.Duration) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if delay > 0 {
			select {
			case <-time.After(delay):
			case <-r.Context().Done():
				return
			}
		}
		if status == http.StatusUnauthorized && challenge != "" {
			w.Header().Set("WWW-Authenticate", challenge)
		}
		w.WriteHeader(status)
	}))
}

// hedge 的最终错误必须稳定来自官方源，不随候选/官方的完成顺序改变。
func TestHedgeOfficialErrorWinsRaceOrder(t *testing.T) {
	const candidateChallenge = `Bearer realm="https://candidate.example/token",service="quay.io"`
	const officialChallenge = `Bearer realm="https://official.example/token",service="quay.io"`

	cases := []struct {
		name           string
		officialCode   int
		candidateCode  int
		officialDelay  time.Duration
		candidateDelay time.Duration
		wantCode       int
		wantChallenge  string
	}{
		{
			name: "官方401先完成", officialCode: 401, candidateCode: 401,
			officialDelay: 0, candidateDelay: 40 * time.Millisecond,
			wantCode: 401, wantChallenge: officialChallenge,
		},
		{
			name: "官方401后完成", officialCode: 401, candidateCode: 401,
			officialDelay: 40 * time.Millisecond, candidateDelay: 0,
			wantCode: 401, wantChallenge: officialChallenge,
		},
		{
			name: "官方5xx先完成", officialCode: 503, candidateCode: 401,
			officialDelay: 0, candidateDelay: 40 * time.Millisecond,
			wantCode: 503, wantChallenge: "",
		},
		{
			name: "官方5xx后完成", officialCode: 503, candidateCode: 401,
			officialDelay: 40 * time.Millisecond, candidateDelay: 0,
			wantCode: 503, wantChallenge: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g, _, _, _, _ := newGW(t, true)
			g.hedge = HedgeOptions{Enabled: true, After: time.Millisecond, Grace: 10 * time.Millisecond}
			candidate := hedgeAuthServer(t, tc.candidateCode, candidateChallenge, tc.candidateDelay)
			defer candidate.Close()
			official := hedgeAuthServer(t, tc.officialCode, officialChallenge, tc.officialDelay)
			defer official.Close()

			up, _, tried, err := g.pickUpstream(context.Background(), hedgePlan(), nil,
				hedgeOfficialTargets(t, candidate, official))
			if up != nil {
				up.resp.Body.Close()
				t.Fatal("不应有胜者")
			}
			if tried != 2 {
				t.Fatalf("两个目标都应试过，实际 %d", tried)
			}
			ue, ok := err.(*upstreamError)
			if !ok {
				t.Fatalf("错误类型=%T，期望 *upstreamError", err)
			}
			if ue.Code != tc.wantCode {
				t.Fatalf("最终状态码=%d，期望 %d", ue.Code, tc.wantCode)
			}
			if ue.Challenge != tc.wantChallenge {
				t.Fatalf("最终 Challenge=%q，期望 %q", ue.Challenge, tc.wantChallenge)
			}
		})
	}
}

// 首选源很快就给出响应头：第二个源不该被碰。
func TestHedgeFastFirstDoesNotStartSecond(t *testing.T) {
	g, _, _, _, _ := newGW(t, true)
	first := &fakeUpstream{body: "hello", etag: `"v1"`}
	s1 := httptest.NewServer(first)
	defer s1.Close()
	second := &fakeUpstream{body: "hello", etag: `"v1"`, delay: 3 * time.Second}
	s2 := httptest.NewServer(second)
	defer s2.Close()

	up, idx, tried, err := g.pickUpstream(context.Background(), hedgePlan(), nil, hedgeTargets(s1, s2))
	if err != nil {
		t.Fatalf("pickUpstream: %v", err)
	}
	defer func() { up.resp.Body.Close(); up.cancel() }()
	if idx != 0 || tried != 1 {
		t.Fatalf("应只用首选源，得到 idx=%d tried=%d", idx, tried)
	}
	if n := atomic.LoadInt32(&second.hits); n != 0 {
		t.Fatalf("备用源不该被请求，实际 %d 次", n)
	}
}

// 首选源卡住：到点后启动第二个，谁快用谁。
func TestHedgeSlowFirstSecondWins(t *testing.T) {
	g, _, _, _, _ := newGW(t, true)
	g.hedge = HedgeOptions{Enabled: true, After: 100 * time.Millisecond, Grace: 100 * time.Millisecond}
	first := &fakeUpstream{body: "hello", etag: `"v1"`, delay: 3 * time.Second}
	s1 := httptest.NewServer(first)
	defer s1.Close()
	second := &fakeUpstream{body: "hello", etag: `"v1"`}
	s2 := httptest.NewServer(second)
	defer s2.Close()

	start := time.Now()
	up, idx, tried, err := g.pickUpstream(context.Background(), hedgePlan(), nil, hedgeTargets(s1, s2))
	if err != nil {
		t.Fatalf("pickUpstream: %v", err)
	}
	defer func() { up.resp.Body.Close(); up.cancel() }()
	if idx != 1 || tried != 2 {
		t.Fatalf("应由第二个源胜出，得到 idx=%d tried=%d", idx, tried)
	}
	if d := time.Since(start); d > 1500*time.Millisecond {
		t.Fatalf("不该等首选源，实际耗时 %v", d)
	}
}

// 首选源快速失败：不等对冲计时器，立刻试下一个。
func TestHedgeFastFailFallsThroughImmediately(t *testing.T) {
	g, _, _, _, _ := newGW(t, true)
	g.hedge = HedgeOptions{Enabled: true, After: 5 * time.Second, Grace: 100 * time.Millisecond}
	first := &fakeUpstream{body: "x", status: http.StatusNotFound}
	s1 := httptest.NewServer(first)
	defer s1.Close()
	second := &fakeUpstream{body: "hello", etag: `"v1"`}
	s2 := httptest.NewServer(second)
	defer s2.Close()

	start := time.Now()
	up, idx, _, err := g.pickUpstream(context.Background(), hedgePlan(), nil, hedgeTargets(s1, s2))
	if err != nil {
		t.Fatalf("pickUpstream: %v", err)
	}
	defer func() { up.resp.Body.Close(); up.cancel() }()
	if idx != 1 {
		t.Fatalf("404 后应立刻换源，得到 idx=%d", idx)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("不该等满 5s 的对冲阈值，实际 %v", d)
	}
}

// 条件请求：首选源回 304 即胜，不该被备用源的 200 抢走。
func TestHedge304WinsOverLater200(t *testing.T) {
	g, _, _, _, _ := newGW(t, true)
	g.hedge = HedgeOptions{Enabled: true, After: 50 * time.Millisecond, Grace: 500 * time.Millisecond}
	first := &fakeUpstream{body: "hello", etag: `"v1"`}
	s1 := httptest.NewServer(first)
	defer s1.Close()
	second := &fakeUpstream{body: "hello", etag: `"v2"`}
	s2 := httptest.NewServer(second)
	defer s2.Close()

	prev := &store.CacheEntry{ETag: `"v1"`}
	up, idx, _, err := g.pickUpstream(context.Background(), hedgePlan(), prev, hedgeTargets(s1, s2))
	if err != nil {
		t.Fatalf("pickUpstream: %v", err)
	}
	defer func() { up.resp.Body.Close(); up.cancel() }()
	if idx != 0 || up.resp.StatusCode != http.StatusNotModified {
		t.Fatalf("应保留首选源的 304，得到 idx=%d status=%d", idx, up.resp.StatusCode)
	}
}

// 条件请求：备用源的 200 先到，但首选源在宽限期内回了 304 —— 仍然选 304，
// 省掉一次整文件下载。
func TestHedgeGraceKeepsLate304(t *testing.T) {
	g, _, _, _, _ := newGW(t, true)
	g.hedge = HedgeOptions{Enabled: true, After: 20 * time.Millisecond, Grace: 800 * time.Millisecond}
	first := &fakeUpstream{body: "hello", etag: `"v1"`, delay: 200 * time.Millisecond}
	s1 := httptest.NewServer(first)
	defer s1.Close()
	second := &fakeUpstream{body: "hello", etag: `"v2"`}
	s2 := httptest.NewServer(second)
	defer s2.Close()

	prev := &store.CacheEntry{ETag: `"v1"`}
	up, idx, _, err := g.pickUpstream(context.Background(), hedgePlan(), prev, hedgeTargets(s1, s2))
	if err != nil {
		t.Fatalf("pickUpstream: %v", err)
	}
	defer func() { up.resp.Body.Close(); up.cancel() }()
	if idx != 0 || up.resp.StatusCode != http.StatusNotModified {
		t.Fatalf("宽限期内到达的 304 应胜出，得到 idx=%d status=%d", idx, up.resp.StatusCode)
	}
}

// 宽限期到点仍没有 304：采用手上的 200。
func TestHedgeGraceExpiresWith200(t *testing.T) {
	g, _, _, _, _ := newGW(t, true)
	g.hedge = HedgeOptions{Enabled: true, After: 20 * time.Millisecond, Grace: 100 * time.Millisecond}
	first := &fakeUpstream{body: "hello", etag: `"v1"`, delay: 2 * time.Second}
	s1 := httptest.NewServer(first)
	defer s1.Close()
	second := &fakeUpstream{body: "hello", etag: `"v2"`}
	s2 := httptest.NewServer(second)
	defer s2.Close()

	prev := &store.CacheEntry{ETag: `"v1"`}
	start := time.Now()
	up, idx, _, err := g.pickUpstream(context.Background(), hedgePlan(), prev, hedgeTargets(s1, s2))
	if err != nil {
		t.Fatalf("pickUpstream: %v", err)
	}
	defer func() { up.resp.Body.Close(); up.cancel() }()
	if idx != 1 || up.resp.StatusCode != http.StatusOK {
		t.Fatalf("宽限超时应采用 200，得到 idx=%d status=%d", idx, up.resp.StatusCode)
	}
	if d := time.Since(start); d > 1500*time.Millisecond {
		t.Fatalf("宽限不该拖长到首选源的 2s，实际 %v", d)
	}
}

// 两个候选都失败：错误语义保持不变（带上游状态码）。
func TestHedgeAllFailKeepsUpstreamError(t *testing.T) {
	g, _, _, _, _ := newGW(t, true)
	g.hedge = HedgeOptions{Enabled: true, After: 20 * time.Millisecond, Grace: 100 * time.Millisecond}
	s1 := httptest.NewServer(&fakeUpstream{status: http.StatusNotFound})
	defer s1.Close()
	s2 := httptest.NewServer(&fakeUpstream{status: http.StatusInternalServerError})
	defer s2.Close()

	up, _, tried, err := g.pickUpstream(context.Background(), hedgePlan(), nil, hedgeTargets(s1, s2))
	if up != nil {
		up.resp.Body.Close()
		t.Fatal("不该有胜者")
	}
	if tried != 2 {
		t.Fatalf("两个候选都该试过，得到 tried=%d", tried)
	}
	ue, ok := err.(*upstreamError)
	if !ok || ue.Code != http.StatusInternalServerError {
		t.Fatalf("应保留最后一个上游状态码，得到 %v", err)
	}
}

// 客户端取消：立刻返回，不留下悬挂的请求。
func TestHedgeClientCancel(t *testing.T) {
	g, _, _, _, _ := newGW(t, true)
	g.hedge = HedgeOptions{Enabled: true, After: 20 * time.Millisecond, Grace: 100 * time.Millisecond}
	s1 := httptest.NewServer(&fakeUpstream{body: "hello", delay: 3 * time.Second})
	defer s1.Close()
	s2 := httptest.NewServer(&fakeUpstream{body: "hello", delay: 3 * time.Second})
	defer s2.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	up, _, _, err := g.pickUpstream(ctx, hedgePlan(), nil, hedgeTargets(s1, s2))
	if up != nil {
		up.resp.Body.Close()
	}
	if err == nil {
		t.Fatal("客户端取消应返回错误")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("取消后应立刻返回，实际 %v", d)
	}
}

// 主链赢的时候不能把镜像记到备用站点上。fetchRace 是并行起两条链的，
// 旧代码在备链进入 fetchSeq 的瞬间就调 OnFallback，于是第一次请求
// （主链成功、备链随后被取消）就把 library/golang 永久记成 ghcr.io，
// 之后每次直接回 ghcr，全部 404/401 —— 线上实测的 502 就是这么来的。
func TestRaceMainWinDoesNotRememberFallback(t *testing.T) {
	g, _, _, _, _ := newGW(t, true)
	g.hedge = HedgeOptions{Enabled: false}
	fast := httptest.NewServer(&fakeUpstream{body: "hello", etag: `"v1"`})
	defer fast.Close()
	slow := httptest.NewServer(&fakeUpstream{body: "hello", etag: `"v1"`, delay: 400 * time.Millisecond})
	defer slow.Close()

	var called atomic.Int32
	plan := &adapter.Plan{
		CacheKey:   "docker:manifest:registry-1.docker.io/library/golang:1.23-alpine",
		Cacheable:  true,
		OnFallback: func(h string) { called.Add(1) },
	}
	su, _ := url.Parse(slow.URL + "/file")
	fb := []fetchTarget{{u: su, fb: true, fbHost: "ghcr.io"}}
	if _, _, err := g.fetchRace(context.Background(), plan, hedgeTargets(fast), fb); err != nil {
		t.Fatalf("fetchRace: %v", err)
	}
	time.Sleep(250 * time.Millisecond)
	if n := called.Load(); n != 0 {
		t.Fatalf("主链成功，却记了 %d 次 fallback 站点", n)
	}
}

// 胜者的 Body 必须在 pickUpstream 返回之后还能完整读出来。
// 旧实现用共享 ctx + defer cancel，函数一返回就把 Body 掐了，
// 小文件靠内核缓冲侥幸读完，十几 MB 的 release 必然读到一半报
// "context canceled" —— 线上 /gh/ 502 就是这么来的。
func TestHedgeWinnerBodySurvivesReturn(t *testing.T) {
	g, _, _, _, _ := newGW(t, true)
	g.hedge = HedgeOptions{Enabled: true, After: 50 * time.Millisecond, Grace: 50 * time.Millisecond}
	body := strings.Repeat("x", 4<<20)
	fast := httptest.NewServer(&fakeUpstream{body: body, etag: `"v1"`})
	defer fast.Close()
	slow := httptest.NewServer(&fakeUpstream{body: body, etag: `"v1"`, delay: 2 * time.Second})
	defer slow.Close()

	targets := append(hedgeTargets(fast), hedgeTargets(slow)...)
	plan := &adapter.Plan{CacheKey: "docker:blob:test-body", Cacheable: true}
	up, idx, started, err := g.pickUpstream(context.Background(), plan, nil, targets)
	if err != nil {
		t.Fatalf("pickUpstream: %v", err)
	}
	if idx != 0 {
		t.Fatalf("快的源应该赢，实际 idx=%d", idx)
	}
	n, cerr := io.Copy(io.Discard, up.resp.Body)
	if cerr != nil {
		t.Fatalf("读胜者 Body 失败（%d/%d 字节）: %v", n, len(body), cerr)
	}
	if n != int64(len(body)) {
		t.Fatalf("只读到 %d 字节，期望 %d", n, len(body))
	}
	up.cancel()
	_ = started
}
