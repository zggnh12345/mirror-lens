package gateway

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/adapter/registryadapter"
	"github.com/zggnh12345/mirror-lens/internal/cache"
	"github.com/zggnh12345/mirror-lens/internal/safehttp"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

type hobFixture struct {
	g            *Gateway
	st           *store.Store
	data         []byte
	sha          string
	req          *http.Request
	plan         *adapter.Plan
	targetID     int64
	targetHits   atomic.Int64
	mu           sync.Mutex
	targetRanges []string
	// lastOld 记录最近一次真实 TCP 流式响应使用的慢速旧源 Body；
	// 交接激活时会 Close 该 Body（g5SlowBody.closed 关闭），测试据此
	// 等待“接管已生效”再注入目标断流，避免固定 sleep 与旧源分块节奏赛跑。
	lastOld atomic.Pointer[g5SlowBody]
}

type hobWriter struct {
	rec     *httptest.ResponseRecorder
	written atomic.Int64
}

func newHobWriter() *hobWriter {
	return &hobWriter{rec: httptest.NewRecorder()}
}

func (w *hobWriter) Header() http.Header {
	return w.rec.Header()
}

func (w *hobWriter) WriteHeader(code int) {
	w.rec.WriteHeader(code)
}

func (w *hobWriter) Write(p []byte) (int, error) {
	n, err := w.rec.Write(p)
	w.written.Add(int64(n))
	return n, err
}

type hobPipeOld struct {
	pr       *io.PipeReader
	pw       *io.PipeWriter
	pumpDone chan struct{}
	once     sync.Once
}

func newHobPipeOld(data []byte, chunk int, gap time.Duration) *hobPipeOld {
	pr, pw := io.Pipe()
	o := &hobPipeOld{pr: pr, pw: pw, pumpDone: make(chan struct{})}
	go func() {
		defer close(o.pumpDone)
		for off := 0; off < len(data); {
			n := chunk
			if n > len(data)-off {
				n = len(data) - off
			}
			if _, err := o.pw.Write(data[off : off+n]); err != nil {
				return
			}
			off += n
			time.Sleep(gap)
		}
		_ = o.pw.Close()
	}()
	return o
}

func (o *hobPipeOld) Read(p []byte) (int, error) {
	return o.pr.Read(p)
}

func (o *hobPipeOld) Close() error {
	o.once.Do(func() {
		_ = o.pr.Close()
		_ = o.pw.Close()
	})
	return nil
}

type hobErrReader struct {
	err error
}

func (r hobErrReader) Read([]byte) (int, error) {
	return 0, r.err
}

func hobNewFixture(t *testing.T, zeroStall bool, total int, handler http.HandlerFunc) *hobFixture {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	cs, err := cache.New(filepath.Join(dir, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	data := make([]byte, total)
	for i := range data {
		data[i] = byte((i*31 + 7) % 251)
	}
	f := &hobFixture{st: st, data: data, sha: sha256Hex(data)}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.targetHits.Add(1)
		f.mu.Lock()
		f.targetRanges = append(f.targetRanges, r.Header.Get("Range"))
		f.mu.Unlock()
		handler(w, r)
	}))
	t.Cleanup(srv.Close)

	ad := registryadapter.New("registry.test", 4<<30, 5*time.Minute)
	ad.Scheme = "http"
	ad.CacheOrigin = "registry.test"
	g := New(st, Options{
		Policies: testGatewayPolicy,
		Cache:    cs,
		MaxBytes: 256 << 20,
		Registry: ad,
		Guard:    safehttp.New(safehttp.Options{AllowLoopback: true}),
		Parallel: ParOptions{
			WatchMBps:            1,
			WatchWindow:          time.Second,
			SwitchFloorMiBPerSec: 1,
			SwitchMinFileMiB:     1,
			SwitchMaxSentMiB:     96,
			SwitchMax:            2,
			SwitchGap:            time.Second,
		},
		ZeroStallBlobHandoverEnabled: zeroStall,
	})
	f.g = g

	targetID := addSchedSource(t, st, "target", srv.URL, 10, 9000)
	sched := scheduler.New(st, scheduler.Config{Enabled: true, MaxCandidates: 3, FailCooldown: time.Minute})
	g.SetScheduler(sched)
	f.targetID = targetID

	tok, _, err := st.CreateToken("docker")
	if err != nil {
		t.Fatal(err)
	}
	path := "/v2/library/alpine/blobs/sha256:" + f.sha
	r, plan := stagePlan(t, g, tok, path)
	f.req = r
	f.plan = plan

	targetU, err := url.Parse(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	g.parTargets = func(*adapter.Plan) []fetchTarget {
		return []fetchTarget{{
			u: targetU,
			c: &scheduler.Candidate{
				ID:        targetID,
				Name:      "target",
				BaseURL:   srv.URL,
				Preferred: true,
				RangeCap:  1,
			},
		}}
	}
	g.speedProbe = func(id int64, kind string, n int) []int64 {
		if id != targetID {
			return nil
		}
		out := make([]int64, n)
		for i := range out {
			out[i] = 9000
		}
		return out
	}
	return f
}

func (f *hobFixture) hobNewSlowPipe(chunk int, gap time.Duration) *hobPipeOld {
	return newHobPipeOld(f.data, chunk, gap)
}

func (f *hobFixture) hobRangeCopy() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.targetRanges...)
}

func (f *hobFixture) hobRunStream(w http.ResponseWriter, r *http.Request, body io.ReadCloser) <-chan any {
	resp := &http.Response{
		StatusCode:    http.StatusOK,
		Header:        http.Header{"Content-Type": {"application/octet-stream"}},
		ContentLength: int64(len(f.data)),
		Body:          body,
	}
	return hobRunStream(f.g, w, r, f.plan, resp)
}

func hobRunStream(g *Gateway, w http.ResponseWriter, r *http.Request, plan *adapter.Plan, resp *http.Response) <-chan any {
	ch := make(chan any, 1)
	go func() {
		var aborted any
		func() {
			defer func() { aborted = recover() }()
			g.streamBody(w, r, plan, resp, nil, &fetchTarget{u: plan.Upstream}, 0)
		}()
		ch <- aborted
	}()
	return ch
}

func hobCallStream(g *Gateway, w http.ResponseWriter, r *http.Request, plan *adapter.Plan, resp *http.Response) (aborted any) {
	defer func() { aborted = recover() }()
	g.streamBody(w, r, plan, resp, nil, &fetchTarget{u: plan.Upstream}, 0)
	return aborted
}

func hobAwait(t *testing.T, ch <-chan any) any {
	t.Helper()
	select {
	case a := <-ch:
		return a
	case <-time.After(6 * time.Second):
		t.Fatal("streamBody did not return")
		return nil
	}
}

func hobWait(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func hobReqServerCtx(r *http.Request) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), http.ServerContextKey, &http.Server{}))
}

func hobCancelableServerReq(r *http.Request) (*http.Request, context.CancelFunc) {
	ctx := context.WithValue(r.Context(), http.ServerContextKey, &http.Server{})
	ctx, cancel := context.WithCancel(ctx)
	return r.WithContext(ctx), cancel
}

func hobParseRange(v string) (int64, int64, error) {
	if !strings.HasPrefix(v, "bytes=") {
		return 0, 0, fmt.Errorf("bad range %q", v)
	}
	parts := strings.SplitN(strings.TrimPrefix(v, "bytes="), "-", 2)
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("bad range %q", v)
	}
	from, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, 0, err
	}
	to := int64(-1)
	if parts[1] != "" {
		to, err = strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			return 0, 0, err
		}
	}
	return from, to, nil
}

func hobStart206(w http.ResponseWriter, r *http.Request, data []byte) (int64, int64, bool) {
	start, end, err := hobParseRange(r.Header.Get("Range"))
	total := int64(len(data))
	if err != nil || start < 0 || start >= total {
		http.Error(w, "bad range", http.StatusRequestedRangeNotSatisfiable)
		return 0, 0, false
	}
	if end < 0 || end >= total {
		end = total - 1
	}
	if end < start {
		http.Error(w, "bad range", http.StatusRequestedRangeNotSatisfiable)
		return 0, 0, false
	}
	w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, total))
	w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
	w.Header().Set("Content-Encoding", "identity")
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Docker-Content-Digest", "sha256:"+sha256Hex(data))
	w.WriteHeader(http.StatusPartialContent)
	if fl, ok := w.(http.Flusher); ok {
		fl.Flush()
	}
	return start, end, true
}

func hobWriteChunks(w http.ResponseWriter, data []byte) error {
	fl, _ := w.(http.Flusher)
	for len(data) > 0 {
		n := len(data)
		if n > 64<<10 {
			n = 64 << 10
		}
		if _, err := w.Write(data[:n]); err != nil {
			return err
		}
		if fl != nil {
			fl.Flush()
		}
		data = data[n:]
	}
	return nil
}

func hobSourceFail(st *store.Store, id int64) int {
	_, _, fail, _, err := st.SourceEvents(id, 1000)
	if err != nil {
		return -1
	}
	return fail
}

func hobBlobRequest(t *testing.T, g *Gateway, tok string) (*http.Request, *adapter.Plan) {
	t.Helper()
	r, plan := stagePlan(t, g, tok, "/v2/library/alpine/blobs/sha256:"+sha256Hex(blobBytes))
	return hobReqServerCtx(r), plan
}

func hobBodyResp(total int64, body io.ReadCloser) *http.Response {
	return &http.Response{
		StatusCode:    http.StatusOK,
		Header:        make(http.Header),
		ContentLength: total,
		Body:          body,
	}
}

func hobOnlyRecoveryMeta(t *testing.T, g *Gateway) *cache.RecoveryMeta {
	t.Helper()
	_, metas := stageRecoveryFiles(g)
	if len(metas) != 1 {
		t.Fatalf("recovery metas=%d want 1: %v", len(metas), metas)
	}
	snap, err := cache.ReadRecoveryMetaSnapshot(metas[0], strings.TrimSuffix(filepath.Base(metas[0]), ".json"))
	if err != nil || snap == nil {
		t.Fatalf("read recovery meta: snap=%v err=%v", snap, err)
	}
	return snap
}

func TestOldSourceContinuesWritingWhileTargetHeadersDelayed(t *testing.T) {
	reqStarted := make(chan struct{})
	releaseHeaders := make(chan struct{})
	var reqOnce, relOnce sync.Once
	release := func() { relOnce.Do(func() { close(releaseHeaders) }) }

	f := hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		reqOnce.Do(func() { close(reqStarted) })
		<-releaseHeaders
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	})
	t.Cleanup(release)
	r, cancel := hobCancelableServerReq(f.req)
	t.Cleanup(cancel)
	old := f.hobNewSlowPipe(64<<10, 110*time.Millisecond)
	t.Cleanup(func() { _ = old.Close() })
	w := newHobWriter()
	ch := f.hobRunStream(w, r, old)

	select {
	case <-reqStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("target probe request did not start")
	}
	if w.written.Load() <= 0 {
		t.Fatal("old source wrote nothing before target headers delayed")
	}
	before := w.written.Load()
	hobWait(t, 3*time.Second, "old source progress while target headers delayed", func() bool {
		return w.written.Load() >= before+64<<10
	})
	select {
	case <-old.pumpDone:
		t.Fatal("old source stopped while target headers were delayed")
	default:
	}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("unexpected cache publish while target headers delayed: %+v", e)
	}
	cancel()
	if aborted := hobAwait(t, ch); aborted != nil {
		t.Fatalf("canceling blocked target headers aborted response: %v", aborted)
	}
}

func TestOldSourceContinuesWritingWhileTargetBodySlow(t *testing.T) {
	bodyStarted := make(chan struct{})
	releaseBody := make(chan struct{})
	var bodyOnce, relOnce sync.Once
	release := func() { relOnce.Do(func() { close(releaseBody) }) }

	var f *hobFixture
	f = hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := hobStart206(w, r, f.data); !ok {
			return
		}
		bodyOnce.Do(func() { close(bodyStarted) })
		<-releaseBody
	})
	t.Cleanup(release)
	r, cancel := hobCancelableServerReq(f.req)
	t.Cleanup(cancel)
	old := f.hobNewSlowPipe(64<<10, 110*time.Millisecond)
	t.Cleanup(func() { _ = old.Close() })
	w := newHobWriter()
	ch := f.hobRunStream(w, r, old)

	select {
	case <-bodyStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("target body probe did not start")
	}
	if w.written.Load() <= 0 {
		t.Fatal("old source wrote nothing before target body stall")
	}
	before := w.written.Load()
	hobWait(t, 3*time.Second, "old source progress while target body slow", func() bool {
		return w.written.Load() >= before+64<<10
	})
	select {
	case <-old.pumpDone:
		t.Fatal("old source stopped while target body was slow")
	default:
	}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("unexpected cache publish while target body slow: %+v", e)
	}
	cancel()
	if aborted := hobAwait(t, ch); aborted != nil {
		t.Fatalf("canceling slow target body aborted response: %v", aborted)
	}
}

func TestTargetNoLeadAbandonsWithoutBlockingOldSource(t *testing.T) {
	targetDone := make(chan struct{})
	var f *hobFixture
	f = hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		defer close(targetDone)
		start, _, ok := hobStart206(w, r, f.data)
		if !ok {
			return
		}
		n := int64(32 << 10)
		if rem := int64(len(f.data)) - start; n > rem {
			n = rem
		}
		if _, err := w.Write(f.data[start : start+n]); err == nil {
			if fl, ok := w.(http.Flusher); ok {
				fl.Flush()
			}
		}
	})
	beforeFail := hobSourceFail(f.st, f.targetID)
	r, cancel := hobCancelableServerReq(f.req)
	t.Cleanup(cancel)
	old := f.hobNewSlowPipe(64<<10, 110*time.Millisecond)
	t.Cleanup(func() { _ = old.Close() })
	w := newHobWriter()
	ch := f.hobRunStream(w, r, old)

	select {
	case <-targetDone:
	case <-time.After(5 * time.Second):
		t.Fatal("no-lead target did not finish")
	}
	hobWait(t, 3*time.Second, "no-lead probe failure settlement", func() bool {
		return hobSourceFail(f.st, f.targetID) > beforeFail
	})
	before := w.written.Load()
	hobWait(t, 3*time.Second, "old source progress after no-lead target abandoned", func() bool {
		return w.written.Load() >= before+64<<10
	})
	select {
	case <-old.pumpDone:
		t.Fatal("old source was closed after target no-lead abandonment")
	default:
	}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("unexpected cache publish after no-lead abandonment: %+v", e)
	}
	cancel()
	if aborted := hobAwait(t, ch); aborted != nil {
		t.Fatalf("canceling after no-lead abandonment aborted response: %v", aborted)
	}
}

func TestTargetProbeDoesNotIncreaseOldSourceFailureCount(t *testing.T) {
	f := hobNewFixture(t, false, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	})
	oldID := addSchedSource(t, f.st, "old-source", "http://127.0.0.1:1", 25, 5000)
	f.st.RecordSourceEvent(oldID, "github", false, 0, http.StatusBadGateway)
	oldBefore := hobSourceFail(f.st, oldID)
	if oldBefore != 1 {
		t.Fatalf("seeded old failure count=%d want 1", oldBefore)
	}
	targetBefore := hobSourceFail(f.st, f.targetID)

	h := f.g.startHandover(context.Background(), f.plan, nil, 0, int64(len(f.data)), nil)
	if h == nil {
		t.Fatal("startHandover returned nil")
	}
	select {
	case <-h.done:
	case <-time.After(5 * time.Second):
		t.Fatal("handover probe did not finish")
	}
	hobWait(t, 3*time.Second, "failed target probe event", func() bool {
		return hobSourceFail(f.st, f.targetID) > targetBefore
	})
	if got := h.state.Load(); got != 2 {
		t.Fatalf("failed probe state=%d want abandoned(2)", got)
	}
	if got := hobSourceFail(f.st, oldID); got != oldBefore {
		t.Fatalf("target probe changed old source failure count: before=%d after=%d", oldBefore, got)
	}
}

func TestTargetSwitchThenFailureAbortsBlobResponse(t *testing.T) {
	targetHeld := make(chan struct{})
	releaseTail := make(chan struct{})
	var heldOnce, relOnce sync.Once
	release := func() { relOnce.Do(func() { close(releaseTail) }) }
	t.Cleanup(release)

	var f *hobFixture
	f = hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		start, end, ok := hobStart206(w, r, f.data)
		if !ok {
			return
		}
		hold := start + int64(1536<<10)
		if hold > end+1 {
			hold = end + 1
		}
		_ = hobWriteChunks(w, f.data[start:hold])
		heldOnce.Do(func() { close(targetHeld) })
		<-releaseTail
	})
	r := hobReqServerCtx(f.req)
	old := f.hobNewSlowPipe(64<<10, 110*time.Millisecond)
	t.Cleanup(func() { _ = old.Close() })
	w := newHobWriter()
	ch := f.hobRunStream(w, r, old)

	select {
	case <-targetHeld:
	case <-time.After(5 * time.Second):
		t.Fatal("target did not provide handover lead")
	}
	select {
	case <-old.pumpDone:
	case <-time.After(4 * time.Second):
		t.Fatal("handover did not switch away from old source")
	}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("cache published before final failure: %+v", e)
	}
	release()
	aborted := hobAwait(t, ch)
	if aborted != http.ErrAbortHandler {
		t.Fatalf("switch then failure abort=%v want %v", aborted, http.ErrAbortHandler)
	}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("failed switched target published cache: %+v", e)
	}
}

func TestBlobIntegrityRemainsEnabledAfterHandoverEligibilitySplit(t *testing.T) {
	g, st, _, tok := newStageBlobFixture(t)
	if g.zeroStallHandover {
		t.Fatal("handover must be disabled by default for this split check")
	}
	r, plan := hobBlobRequest(t, g, tok)
	if plan.ResourceKind != adapter.ResourceBlob {
		t.Fatalf("resource kind=%v want blob", plan.ResourceKind)
	}
	short := blobBytes[:len(blobBytes)/3]
	w := newObserveWriter()
	aborted := hobCallStream(g, w, r, plan, hobBodyResp(int64(len(blobBytes)), io.NopCloser(bytes.NewReader(short))))
	if aborted != http.ErrAbortHandler {
		t.Fatalf("blob truncation abort=%v want %v", aborted, http.ErrAbortHandler)
	}
	if e, _ := st.CacheGet(plan.CacheKey); e != nil {
		t.Fatalf("truncated blob published cache: %+v", e)
	}
}

func TestBlobLegacySwitchRemainsBlockedAfterSplit(t *testing.T) {
	var f *hobFixture
	f = hobNewFixture(t, false, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		start, end, ok := hobStart206(w, r, f.data)
		if !ok {
			return
		}
		_ = hobWriteChunks(w, f.data[start:end+1])
	})
	if f.g.zeroStallHandover {
		t.Fatal("zero-stall handover unexpectedly enabled")
	}
	if f.plan.ResourceKind != adapter.ResourceBlob {
		t.Fatalf("resource kind=%v want blob", f.plan.ResourceKind)
	}
	if cs := f.g.switchCandidates(f.plan); len(cs) != 1 {
		t.Fatalf("legacy switch candidates=%d want 1", len(cs))
	}
	r, cancel := hobCancelableServerReq(f.req)
	t.Cleanup(cancel)
	old := f.hobNewSlowPipe(64<<10, 110*time.Millisecond)
	t.Cleanup(func() { _ = old.Close() })
	w := newHobWriter()
	ch := f.hobRunStream(w, r, old)

	hobWait(t, 3*time.Second, "blob legacy switch gate window", func() bool {
		return w.written.Load() >= int64(900<<10)
	})
	if hits := f.targetHits.Load(); hits != 0 {
		t.Fatalf("blob legacy switch reached target: hits=%d", hits)
	}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("unexpected cache publish before completion: %+v", e)
	}
	cancel()
	if aborted := hobAwait(t, ch); aborted != nil {
		t.Fatalf("canceling blob stream aborted response: %v", aborted)
	}
}

func TestColdRecoveryEligibleUnchangedByHandoverEligibility(t *testing.T) {
	g, st, _, tok := newStageBlobFixture(t)
	if g.zeroStallHandover {
		t.Fatal("handover must be disabled for cold recovery check")
	}
	r, plan := hobBlobRequest(t, g, tok)
	short := blobBytes[:16]
	w := newObserveWriter()
	aborted := hobCallStream(g, w, r, plan, hobBodyResp(int64(len(blobBytes)), io.NopCloser(bytes.NewReader(short))))
	if aborted != http.ErrAbortHandler {
		t.Fatalf("truncated blob abort=%v want %v", aborted, http.ErrAbortHandler)
	}
	meta := hobOnlyRecoveryMeta(t, g)
	if meta.Total != int64(len(blobBytes)) || meta.Have != int64(len(short)) {
		t.Fatalf("cold recovery meta total/have=%d/%d want %d/%d", meta.Total, meta.Have, len(blobBytes), len(short))
	}
	if meta.CacheKey != plan.CacheKey || meta.IdentitySHA256 == "" {
		t.Fatalf("cold recovery identity missing: %+v", meta)
	}
	if e, _ := st.CacheGet(plan.CacheKey); e != nil {
		t.Fatalf("truncated cold recovery published cache: %+v", e)
	}
}

func TestBlobIntegrityUnaffectedByHandoverEligibility(t *testing.T) {
	g, st, _, tok := newStageBlobFixture(t)
	g.zeroStallHandover = true
	g.parTargets = func(*adapter.Plan) []fetchTarget { return nil }
	r, plan := hobBlobRequest(t, g, tok)
	short := blobBytes[:20]
	w := newObserveWriter()
	aborted := hobCallStream(g, w, r, plan, hobBodyResp(int64(len(blobBytes)), io.NopCloser(bytes.NewReader(short))))
	if aborted != http.ErrAbortHandler {
		t.Fatalf("blob truncation abort=%v want %v", aborted, http.ErrAbortHandler)
	}
	if e, _ := st.CacheGet(plan.CacheKey); e != nil {
		t.Fatalf("truncated blob published cache: %+v", e)
	}
	meta := hobOnlyRecoveryMeta(t, g)
	if meta.Have != int64(len(short)) {
		t.Fatalf("recovery have=%d want %d", meta.Have, len(short))
	}
}

func TestBlobDisconnectStillAbortsResponse(t *testing.T) {
	g, st, _, tok := newStageBlobFixture(t)
	r, plan := hobBlobRequest(t, g, tok)
	prefix := blobBytes[:15]
	body := io.MultiReader(bytes.NewReader(prefix), hobErrReader{err: errors.New("connection reset by peer")})
	w := newObserveWriter()
	aborted := hobCallStream(g, w, r, plan, hobBodyResp(int64(len(blobBytes)), io.NopCloser(body)))
	if aborted != http.ErrAbortHandler {
		t.Fatalf("blob disconnect abort=%v want %v", aborted, http.ErrAbortHandler)
	}
	select {
	case <-w.served:
	default:
		t.Fatal("verified prefix was not served before disconnect abort")
	}
	meta := hobOnlyRecoveryMeta(t, g)
	if meta.Have != int64(len(prefix)) || meta.Total != int64(len(blobBytes)) {
		t.Fatalf("disconnect recovery meta have/total=%d/%d", meta.Have, meta.Total)
	}
	if e, _ := st.CacheGet(plan.CacheKey); e != nil {
		t.Fatalf("disconnected blob published cache: %+v", e)
	}
}

func TestBlobLengthMismatchStillAbortsResponse(t *testing.T) {
	g, st, _, tok := newStageBlobFixture(t)
	r, plan := hobBlobRequest(t, g, tok)
	short := blobBytes[:20]
	w := newObserveWriter()
	aborted := hobCallStream(g, w, r, plan, hobBodyResp(int64(len(blobBytes)), io.NopCloser(bytes.NewReader(short))))
	if aborted != http.ErrAbortHandler {
		t.Fatalf("blob length mismatch abort=%v want %v", aborted, http.ErrAbortHandler)
	}
	meta := hobOnlyRecoveryMeta(t, g)
	if meta.Have != int64(len(short)) || meta.Total != int64(len(blobBytes)) {
		t.Fatalf("length mismatch recovery meta have/total=%d/%d", meta.Have, meta.Total)
	}
	if e, _ := st.CacheGet(plan.CacheKey); e != nil {
		t.Fatalf("length-mismatched blob published cache: %+v", e)
	}
}

func TestBlobFinalDigestMismatchStillAbortsResponse(t *testing.T) {
	g, st, _, tok := newStageBlobFixture(t)
	r, plan := hobBlobRequest(t, g, tok)
	bad := append([]byte(nil), blobBytes...)
	bad[len(bad)-1] ^= 0xff
	before := g.verifyFail.Load()
	w := newObserveWriter()
	aborted := hobCallStream(g, w, r, plan, hobBodyResp(int64(len(bad)), io.NopCloser(bytes.NewReader(bad))))
	if aborted != http.ErrAbortHandler {
		t.Fatalf("blob digest mismatch abort=%v want %v", aborted, http.ErrAbortHandler)
	}
	if got := g.verifyFail.Load(); got != before+1 {
		t.Fatalf("verifyFail=%d want %d", got, before+1)
	}
	if e, _ := st.CacheGet(plan.CacheKey); e != nil {
		t.Fatalf("digest-mismatched blob published cache: %+v", e)
	}
}

func TestBlobFailedHandoverDoesNotPublishCache(t *testing.T) {
	targetDone := make(chan struct{})
	var doneOnce sync.Once
	var f *hobFixture
	f = hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		defer doneOnce.Do(func() { close(targetDone) })
		w.Header().Set("Content-Type", "application/octet-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(f.data[:1024])
	})
	beforeFail := hobSourceFail(f.st, f.targetID)
	r, cancel := hobCancelableServerReq(f.req)
	t.Cleanup(cancel)
	old := f.hobNewSlowPipe(64<<10, 110*time.Millisecond)
	t.Cleanup(func() { _ = old.Close() })
	w := newHobWriter()
	ch := f.hobRunStream(w, r, old)

	select {
	case <-targetDone:
	case <-time.After(5 * time.Second):
		t.Fatal("failed handover target did not finish")
	}
	hobWait(t, 3*time.Second, "failed handover target settlement", func() bool {
		return hobSourceFail(f.st, f.targetID) > beforeFail
	})
	if f.targetHits.Load() < 1 {
		t.Fatal("handover target was not contacted")
	}
	var meta *cache.RecoveryMeta
	hobWait(t, 2*time.Second, "recovery meta during failed handover", func() bool {
		_, metas := stageRecoveryFiles(f.g)
		if len(metas) != 1 {
			return false
		}
		snap, err := cache.ReadRecoveryMetaSnapshot(metas[0], strings.TrimSuffix(filepath.Base(metas[0]), ".json"))
		if err != nil || snap == nil {
			return false
		}
		meta = snap
		return true
	})
	if meta.Mixed || meta.LastSourceID == f.targetID || meta.LastSourceKind == "candidate" {
		t.Fatalf("failed handover contaminated recovery meta: %+v", meta)
	}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("failed handover published cache: %+v", e)
	}
	cancel()
	if aborted := hobAwait(t, ch); aborted != nil {
		t.Fatalf("canceling after failed handover aborted response: %v", aborted)
	}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("failed handover published cache after cancel: %+v", e)
	}
}

func TestBlobSuccessfulHandoverPublishesOnlyAfterFinalDigest(t *testing.T) {
	targetHeld := make(chan struct{})
	releaseTail := make(chan struct{})
	var heldOnce, relOnce sync.Once
	release := func() { relOnce.Do(func() { close(releaseTail) }) }
	t.Cleanup(release)

	var f *hobFixture
	f = hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		start, end, ok := hobStart206(w, r, f.data)
		if !ok {
			return
		}
		hold := start + int64(1536<<10)
		if hold > end+1 {
			hold = end + 1
		}
		_ = hobWriteChunks(w, f.data[start:hold])
		heldOnce.Do(func() { close(targetHeld) })
		<-releaseTail
		if hold < end+1 {
			_ = hobWriteChunks(w, f.data[hold:end+1])
		}
	})
	r := hobReqServerCtx(f.req)
	old := f.hobNewSlowPipe(64<<10, 110*time.Millisecond)
	t.Cleanup(func() { _ = old.Close() })
	w := newHobWriter()
	ch := f.hobRunStream(w, r, old)

	select {
	case <-targetHeld:
	case <-time.After(5 * time.Second):
		t.Fatal("target did not provide handover lead")
	}
	select {
	case <-old.pumpDone:
	case <-time.After(4 * time.Second):
		t.Fatal("handover did not switch away from old source")
	}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("cache published before final digest/tail: %+v", e)
	}
	if got := w.written.Load(); got >= int64(len(f.data)) {
		t.Fatalf("client received full body before final tail released: %d", got)
	}
	release()
	if aborted := hobAwait(t, ch); aborted != nil {
		t.Fatalf("successful handover aborted: %v", aborted)
	}
	if got := w.written.Load(); got != int64(len(f.data)) {
		t.Fatalf("written=%d want %d", got, len(f.data))
	}
	if !bytes.Equal(w.rec.Body.Bytes(), f.data) {
		t.Fatal("handover response body mismatch")
	}
	e, err := f.st.CacheGet(f.plan.CacheKey)
	if err != nil || e == nil {
		t.Fatalf("cache entry after final digest: entry=%v err=%v", e, err)
	}
	if e.SHA256 != f.sha || e.Size != int64(len(f.data)) {
		t.Fatalf("cache entry sha/size=%s/%d want %s/%d", e.SHA256, e.Size, f.sha, len(f.data))
	}
	if hits := f.targetHits.Load(); hits != 1 {
		t.Fatalf("successful handover target hits=%d want 1 (no legacy switch)", hits)
	}
}

func TestNonBlobExistingSwitchBehaviorUnchanged(t *testing.T) {
	f := newExpFixture(t, 3, 1, 2<<20)
	cur := newExpSrc(f.data, `"v1"`, 100<<10)
	defer cur.srv.Close()
	cand := newExpSrc(f.data, `"v1"`, 0)
	defer cand.srv.Close()
	uCur, _ := url.Parse(cur.srv.URL)
	uCand, _ := url.Parse(cand.srv.URL)
	g := f.g
	g.cli = cur.srv.Client()
	g.speedProbe = func(id int64, kind string, n int) []int64 {
		if id == 2 {
			return []int64{1700, 1700, 1700}
		}
		return nil
	}
	g.parTargets = func(*adapter.Plan) []fetchTarget {
		return []fetchTarget{
			{u: uCur, c: &scheduler.Candidate{ID: 1, Name: "cur"}},
			{u: uCand, c: &scheduler.Candidate{ID: 2, Name: "cand", Preferred: true, RangeCap: 1}},
		}
	}
	key := "docker:blob:sha256:" + f.sha
	_ = f.cs.ResetPartial(key)
	plan := &adapter.Plan{
		Upstream:     uCur,
		CacheKey:     key,
		ExpectSHA:    f.sha,
		Stream:       true,
		Cacheable:    true,
		Kind:         "docker",
		TTL:          time.Hour,
		ResourceKind: adapter.ResourceManifest,
	}
	req := httptest.NewRequest(http.MethodGet, "/v2/x/blobs/sha256:"+f.sha, nil)
	ureq, _ := http.NewRequestWithContext(req.Context(), http.MethodGet, cur.srv.URL+"/v2/x/blobs/sha256:"+f.sha, nil)
	ureq.Header.Set("Range", "bytes=0-")
	resp, err := g.cli.Do(ureq)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	g.streamBody(rec, req, plan, resp, nil, &fetchTarget{u: uCur}, 0)
	if plan.ResourceKind == adapter.ResourceBlob {
		t.Fatal("test plan unexpectedly blob")
	}
	if plan.Upstream == nil || plan.Upstream.String() != cand.srv.URL {
		t.Fatalf("non-blob legacy switch behavior changed: upstream=%v want %s", plan.Upstream, cand.srv.URL)
	}
}

func TestMidFillNotInvokedByBlobHandover(t *testing.T) {
	f := hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	})
	beforeFail := hobSourceFail(f.st, f.targetID)
	r, cancel := hobCancelableServerReq(f.req)
	t.Cleanup(cancel)
	old := f.hobNewSlowPipe(64<<10, 110*time.Millisecond)
	t.Cleanup(func() { _ = old.Close() })
	w := newHobWriter()
	ch := f.hobRunStream(w, r, old)

	hobWait(t, 3*time.Second, "blob handover probe request", func() bool {
		return f.targetHits.Load() >= 1
	})
	hobWait(t, 3*time.Second, "blob handover probe failure", func() bool {
		return hobSourceFail(f.st, f.targetID) > beforeFail
	})
	before := w.written.Load()
	hobWait(t, 3*time.Second, "old source progress after blob handover probe failure", func() bool {
		return w.written.Load() >= before+64<<10
	})
	time.Sleep(200 * time.Millisecond)
	if f.g.parFills.Load() != 0 || f.g.parBytes.Load() != 0 {
		t.Fatalf("blob handover invoked legacy midFill: fills=%d bytes=%d", f.g.parFills.Load(), f.g.parBytes.Load())
	}
	if hits := f.targetHits.Load(); hits != 1 {
		t.Fatalf("blob handover issued extra target requests from midFill/switch: hits=%d", hits)
	}
	select {
	case <-old.pumpDone:
		t.Fatal("old source stopped after blob handover probe failure")
	default:
	}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("unexpected cache publish: %+v", e)
	}
	cancel()
	if aborted := hobAwait(t, ch); aborted != nil {
		t.Fatalf("canceling blob stream aborted response: %v", aborted)
	}
}

func TestOldTrySwitchNotInvokedByBlobHandover(t *testing.T) {
	f := hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	})
	beforeFail := hobSourceFail(f.st, f.targetID)
	r, cancel := hobCancelableServerReq(f.req)
	t.Cleanup(cancel)
	old := f.hobNewSlowPipe(64<<10, 110*time.Millisecond)
	t.Cleanup(func() { _ = old.Close() })
	w := newHobWriter()
	ch := f.hobRunStream(w, r, old)

	hobWait(t, 3*time.Second, "blob handover probe request", func() bool {
		return f.targetHits.Load() >= 1
	})
	hobWait(t, 3*time.Second, "blob handover probe failure", func() bool {
		return hobSourceFail(f.st, f.targetID) > beforeFail
	})
	before := w.written.Load()
	hobWait(t, 3*time.Second, "old source progress after failed blob probe", func() bool {
		return w.written.Load() >= before+64<<10
	})
	time.Sleep(200 * time.Millisecond)
	ranges := f.hobRangeCopy()
	if len(ranges) != 1 {
		t.Fatalf("target requests=%d want 1 handover probe: %v", len(ranges), ranges)
	}
	rangeStr := ranges[0]
	if !strings.HasPrefix(rangeStr, "bytes=") {
		t.Fatalf("unexpected target range %q", rangeStr)
	}
	parts := strings.SplitN(strings.TrimPrefix(rangeStr, "bytes="), "-", 2)
	if len(parts) != 2 || parts[1] == "" {
		t.Fatalf("old open-ended trySwitch range was issued during blob handover: %q", rangeStr)
	}
	start, err1 := strconv.ParseInt(parts[0], 10, 64)
	end, err2 := strconv.ParseInt(parts[1], 10, 64)
	if err1 != nil || err2 != nil || start <= 0 || end != int64(len(f.data))-1 {
		t.Fatalf("blob handover probe range malformed or legacy-style: %q", rangeStr)
	}
	select {
	case <-old.pumpDone:
		t.Fatal("old source stopped after failed blob handover probe")
	default:
	}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("unexpected cache publish: %+v", e)
	}
	cancel()
	if aborted := hobAwait(t, ch); aborted != nil {
		t.Fatalf("canceling blob stream aborted response: %v", aborted)
	}
}
