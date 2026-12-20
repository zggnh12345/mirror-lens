package gateway

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
	"github.com/zggnh12345/mirror-lens/internal/v2auth/v2authtest"
)

// ---- hoa* helpers (3.5.36 §11 named tests in this file only) ----

type hoaRoundTripFunc struct {
	fn func(*http.Request) (*http.Response, error)
}

func (f hoaRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f.fn(r)
}

type hoaPolicyCall struct {
	sourceID int64
	host     string
	target   string
}

type hoaPolicy struct {
	base  *v2authtest.Policy
	mu    sync.Mutex
	calls []hoaPolicyCall
}

func (p *hoaPolicy) record(sourceID int64, host, target string) {
	p.mu.Lock()
	p.calls = append(p.calls, hoaPolicyCall{sourceID: sourceID, host: host, target: target})
	p.mu.Unlock()
}

func (p *hoaPolicy) snapshot() []hoaPolicyCall {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]hoaPolicyCall, len(p.calls))
	copy(out, p.calls)
	return out
}

func (p *hoaPolicy) Resolve(ctx context.Context, sourceID int64, host string) (v2auth.PolicySnapshot, error) {
	p.record(sourceID, host, "")
	return p.base.Resolve(ctx, sourceID, host)
}

func (p *hoaPolicy) ResolveTarget(ctx context.Context, sourceID int64, host string, target *url.URL) (v2auth.PolicySnapshot, error) {
	t := ""
	if target != nil {
		t = target.String()
	}
	p.record(sourceID, host, t)
	return p.base.ResolveTarget(ctx, sourceID, host, target)
}

type hoaWriter struct {
	mu          sync.Mutex
	header      http.Header
	buf         bytes.Buffer
	code        int
	written     int64
	failAfter   int64
	failed      atomic.Bool
	onWrite     func(int)
	inFlight    atomic.Int32
	maxInFlight atomic.Int32
	writeCalls  int32
}

func (w *hoaWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *hoaWriter) WriteHeader(code int) {
	w.mu.Lock()
	if w.code == 0 {
		w.code = code
	}
	w.mu.Unlock()
}

func (w *hoaWriter) Write(p []byte) (int, error) {
	cur := w.inFlight.Add(1)
	defer w.inFlight.Add(-1)
	for {
		m := w.maxInFlight.Load()
		if cur <= m || w.maxInFlight.CompareAndSwap(m, cur) {
			break
		}
	}
	atomic.AddInt32(&w.writeCalls, 1)
	if w.onWrite != nil {
		w.onWrite(len(p))
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.failAfter > 0 && w.written >= w.failAfter {
		w.failed.Store(true)
		return len(p) / 2, nil
	}
	n, err := w.buf.Write(p)
	w.written += int64(n)
	return n, err
}

func (w *hoaWriter) Flush() {}

type hoaHoldBody struct {
	mu      sync.Mutex
	data    []byte
	pos     int
	stallAt int
	gate    <-chan struct{}
	closed  chan struct{}
	once    sync.Once
}

func newHoaHoldBody(data []byte, stallAt int, gate <-chan struct{}) *hoaHoldBody {
	return &hoaHoldBody{data: data, stallAt: stallAt, gate: gate, closed: make(chan struct{})}
}

func (b *hoaHoldBody) Read(p []byte) (int, error) {
	b.mu.Lock()
	if b.pos < b.stallAt {
		n := copy(p, b.data[b.pos:b.stallAt])
		b.pos += n
		b.mu.Unlock()
		return n, nil
	}
	if b.pos >= len(b.data) {
		b.mu.Unlock()
		return 0, io.EOF
	}
	gate := b.gate
	b.mu.Unlock()

	select {
	case <-b.closed:
		return 0, io.EOF
	default:
	}
	if gate == nil {
		<-b.closed
		return 0, io.EOF
	}
	select {
	case <-gate:
	case <-b.closed:
		return 0, io.EOF
	}
	select {
	case <-b.closed:
		return 0, io.EOF
	default:
	}
	b.mu.Lock()
	n := copy(p, b.data[b.pos:])
	b.pos += n
	b.mu.Unlock()
	return n, nil
}

func (b *hoaHoldBody) Close() error {
	b.once.Do(func() { close(b.closed) })
	return nil
}

type hoaOnceBody struct {
	data        []byte
	off         int
	mu          sync.Mutex
	inFlight    atomic.Int32
	maxInFlight atomic.Int32
	totalRead   atomic.Int64
}

func (b *hoaOnceBody) Read(p []byte) (int, error) {
	cur := b.inFlight.Add(1)
	defer b.inFlight.Add(-1)
	for {
		m := b.maxInFlight.Load()
		if cur <= m || b.maxInFlight.CompareAndSwap(m, cur) {
			break
		}
	}
	time.Sleep(500 * time.Microsecond)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.off >= len(b.data) {
		return 0, io.EOF
	}
	n := len(p)
	if n > 64<<10 {
		n = 64 << 10
	}
	if rem := len(b.data) - b.off; n > rem {
		n = rem
	}
	copy(p, b.data[b.off:b.off+n])
	b.off += n
	b.totalRead.Add(int64(n))
	return n, nil
}

func (b *hoaOnceBody) Close() error { return nil }

func hoaData(n int, seed byte) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte((i*31 + int(seed)) % 251)
	}
	return b
}

func hoaAddSource(t *testing.T, g *Gateway, base string) int64 {
	t.Helper()
	return addSchedSource(t, g.st, "hoa", base, 10, 9000)
}

func hoaSetup(t *testing.T, data []byte) (*Gateway, *scheduler.Scheduler, *http.Request, *adapter.Plan) {
	t.Helper()
	g, _, tok := newRecoverySingleFixture(t)
	sh := scheduler.New(g.st, scheduler.Config{
		Enabled:       true,
		MaxCandidates: 3,
		MaxPerSource:  4,
		Admission:     "non_blocking",
		FailCooldown:  20 * time.Millisecond,
		MaxCooldown:   40 * time.Millisecond,
		WaitTimeout:   5 * time.Millisecond,
	})
	g.SetScheduler(sh)
	g.zeroStallHandover = true
	g.par = ParOptions{
		WatchMBps:            2,
		WatchWindow:          time.Second,
		SwitchFloorMiBPerSec: 1,
		SwitchMinFileMiB:     1,
		SwitchMaxSentMiB:     1024,
		SwitchMax:            2,
	}
	path := "/v2/library/alpine/blobs/sha256:" + sha256Hex(data)
	req, plan := stagePlan(t, g, tok, path)
	ctx, cancel := context.WithCancel(req.Context())
	t.Cleanup(cancel)
	req = req.WithContext(ctx)
	return g, sh, req, plan
}

func hoaOldResp(r *http.Request, body io.ReadCloser, total int64, data []byte) *http.Response {
	h := make(http.Header)
	digest := "sha256:" + sha256Hex(data)
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Length", strconv.FormatInt(total, 10))
	h.Set("Docker-Content-Digest", digest)
	h.Set("ETag", `"`+digest+`"`)
	return &http.Response{
		StatusCode:    http.StatusOK,
		Status:        "200 OK",
		Header:        h,
		Body:          body,
		ContentLength: total,
		Request:       r,
	}
}

func hoaRangeData(data []byte, total int64, hit *atomic.Int32, lastRange *atomic.Value, sleep time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if hit != nil {
			hit.Add(1)
		}
		rg := r.Header.Get("Range")
		if lastRange != nil {
			lastRange.Store(rg)
		}
		var start, end int64
		if _, err := fmt.Sscanf(rg, "bytes=%d-%d", &start, &end); err != nil || start < 0 || end != total-1 || start > end {
			http.Error(w, "bad range", http.StatusRequestedRangeNotSatisfiable)
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, total-1, total))
		w.Header().Set("Content-Length", strconv.FormatInt(total-start, 10))
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Docker-Content-Digest", "sha256:"+sha256Hex(data))
		w.WriteHeader(http.StatusPartialContent)
		fl, _ := w.(http.Flusher)
		for off := start; off < total && off < int64(len(data)); off += hoChunk {
			to := off + hoChunk
			if to > total {
				to = total
			}
			if to > int64(len(data)) {
				to = int64(len(data))
			}
			if _, err := w.Write(data[off:to]); err != nil {
				return
			}
			if fl != nil {
				fl.Flush()
			}
			if sleep > 0 {
				select {
				case <-time.After(sleep):
				case <-r.Context().Done():
					return
				}
			}
		}
	}
}

func hoaHangRangeHandler(data []byte, total, send int64, hit *atomic.Int32, lastRange *atomic.Value, ctxDone chan<- struct{}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if hit != nil {
			hit.Add(1)
		}
		rg := r.Header.Get("Range")
		if lastRange != nil {
			lastRange.Store(rg)
		}
		defer func() {
			if ctxDone != nil {
				close(ctxDone)
			}
		}()
		var start, end int64
		if _, err := fmt.Sscanf(rg, "bytes=%d-%d", &start, &end); err != nil || start < 0 || end != total-1 || start > end {
			http.Error(w, "bad range", http.StatusRequestedRangeNotSatisfiable)
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, total-1, total))
		w.Header().Set("Content-Length", strconv.FormatInt(total-start, 10))
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Docker-Content-Digest", "sha256:"+sha256Hex(data))
		w.WriteHeader(http.StatusPartialContent)
		if send > 0 {
			to := start + send
			if to > total {
				to = total
			}
			if to > int64(len(data)) {
				to = int64(len(data))
			}
			if to > start {
				if _, err := w.Write(data[start:to]); err != nil {
					return
				}
				if fl, ok := w.(http.Flusher); ok {
					fl.Flush()
				}
			}
		}
		<-r.Context().Done()
	}
}

func hoaWaitFor(t *testing.T, timeout time.Duration, desc string, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !fn() {
		if time.Now().After(deadline) {
			t.Fatalf("等待超时: %s", desc)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func hoaHalfOpen(t *testing.T, sh *scheduler.Scheduler, kind string, id int64) {
	t.Helper()
	sh.ReportOutcome(kind, scheduler.Candidate{ID: id, Name: "hoa-src"}, scheduler.OutcomeFail, time.Millisecond, scheduler.Hint{Code: http.StatusServiceUnavailable})
	time.Sleep(35 * time.Millisecond)
}

func hoaLaunchProbe(t *testing.T, g *Gateway, plan *adapter.Plan, cand *scheduler.Candidate, rawURL string, offset, total int64) (*handoverProbe, context.CancelFunc) {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	g.parTargets = func(*adapter.Plan) []fetchTarget {
		return []fetchTarget{{u: u, c: cand}}
	}
	ctx, cancel := context.WithCancel(context.Background())
	h := g.startHandover(ctx, plan, nil, offset, total, nil)
	t.Cleanup(func() {
		cancel()
		if h == nil {
			return
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			h.stopAndWait()
		}()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Errorf("handoverProbe cleanup timeout")
		}
	})
	return h, cancel
}

func hoaStopProbe(t *testing.T, h *handoverProbe) {
	t.Helper()
	if h == nil {
		return
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.stopAndWait()
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("handoverProbe stop timeout")
	}
}

func hoaWaitDone(t *testing.T, h *handoverProbe, d time.Duration) {
	t.Helper()
	select {
	case <-h.done:
	case <-time.After(d):
		t.Fatalf("handoverProbe done timeout (state=%d)", h.state.Load())
	}
}

func hoaBeginStall(t *testing.T, g *Gateway, req *http.Request, plan *adapter.Plan, data []byte, first int) (context.CancelFunc, <-chan struct{}, *hoaWriter) {
	t.Helper()
	ctx, cancel := context.WithCancel(req.Context())
	rr := req.WithContext(ctx)
	body := newHoaHoldBody(data, first, nil)
	resp := hoaOldResp(rr, body, int64(len(data)), data)
	w := &hoaWriter{header: make(http.Header)}
	done := make(chan struct{})
	go func() {
		defer close(done)
		g.streamBody(w, rr, plan, resp, nil, &fetchTarget{u: plan.Upstream}, 0)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Errorf("streamBody cleanup timeout")
		}
	})
	return cancel, done, w
}

func hoaTakeover(t *testing.T, data []byte, first int64, w *hoaWriter) (*Gateway, *scheduler.Scheduler, *adapter.Plan, string, *atomic.Int32, *atomic.Value, *hoaWriter) {
	t.Helper()
	g, sh, req, plan := hoaSetup(t, data)
	var hit atomic.Int32
	var lastRange atomic.Value
	lastRange.Store("")
	srv := httptest.NewServer(hoaRangeData(data, int64(len(data)), &hit, &lastRange, 500*time.Microsecond))
	t.Cleanup(srv.Close)
	id := hoaAddSource(t, g, srv.URL)
	cand := &scheduler.Candidate{ID: id, Name: "hoa-takeover", Preferred: true, RangeCap: 1}
	targetURL := srv.URL + "/v2/library/alpine/blobs/sha256:" + sha256Hex(data)
	u, err := url.Parse(targetURL)
	if err != nil {
		t.Fatal(err)
	}
	g.parTargets = func(*adapter.Plan) []fetchTarget {
		return []fetchTarget{{u: u, c: cand}}
	}
	ctx, cancel := context.WithCancel(req.Context())
	t.Cleanup(cancel)
	rr := req.WithContext(ctx)
	body := newHoaHoldBody(data, int(first), nil)
	resp := hoaOldResp(rr, body, int64(len(data)), data)
	if w == nil {
		w = &hoaWriter{header: make(http.Header)}
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		g.streamBody(w, rr, plan, resp, nil, &fetchTarget{u: plan.Upstream}, 0)
	}()
	select {
	case <-done:
	case <-time.After(6 * time.Second):
		cancel()
		t.Fatal("takeover stream timeout")
	}
	return g, sh, plan, srv.URL, &hit, &lastRange, w
}

// ---- §11.1 ----

func TestHandoverSafeBoundaryRequiresRecoveryHaveEqualsSent(t *testing.T) {
	data := hoaData(2<<20, 1)
	g, sh, req, plan := hoaSetup(t, data)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	id := hoaAddSource(t, g, srv.URL)
	cand := &scheduler.Candidate{ID: id, Name: "hoa-safe", Preferred: true, RangeCap: 1}
	u, _ := url.Parse(srv.URL)
	g.parTargets = func(*adapter.Plan) []fetchTarget {
		return []fetchTarget{{u: u, c: cand}}
	}
	g.par.WatchWindow = 200 * time.Millisecond
	gate := make(chan struct{})
	ctx, cancel := context.WithCancel(req.Context())
	t.Cleanup(cancel)
	rr := req.WithContext(ctx)
	body := newHoaHoldBody(data, 1<<20, gate)
	resp := hoaOldResp(rr, body, int64(len(data)), data)
	w := &hoaWriter{header: make(http.Header), failAfter: 1 << 20}
	done := make(chan struct{})
	go func() {
		defer close(done)
		g.streamBody(w, rr, plan, resp, nil, &fetchTarget{u: plan.Upstream}, 0)
	}()
	hoaWaitFor(t, 3*time.Second, "probe starts on slow old source", func() bool { return hits.Load() == 1 })
	hoaWaitFor(t, 2*time.Second, "probe failure settles", func() bool {
		fresh := *cand
		return !sh.ReserveProbe(context.Background(), plan.Sched(), &fresh)
	})
	close(gate)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("stream did not stop after short write")
	}
	if !w.failed.Load() {
		t.Fatal("测试夹具应在第二个旧源块上触发短写")
	}
	if got := w.written; got != 1<<20 {
		t.Fatalf("短写后客户端应只收到之前的完整块: got=%d want=%d", got, 1<<20)
	}
	if plan.Upstream.String() == u.String() {
		t.Fatalf("短写后不得接管目标源: upstream=%s", plan.Upstream)
	}
	if hits.Load() != 1 {
		t.Fatalf("目标探测次数=%d，期望 1", hits.Load())
	}
}

func TestHandoverDoesNotRunInsideWriteChunk(t *testing.T) {
	data := hoaData(4<<20, 2)
	g, _, req, plan := hoaSetup(t, data)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	id := hoaAddSource(t, g, srv.URL)
	cand := &scheduler.Candidate{ID: id, Name: "hoa-nowrite", Preferred: true, RangeCap: 1}
	u, _ := url.Parse(srv.URL)
	g.parTargets = func(*adapter.Plan) []fetchTarget {
		return []fetchTarget{{u: u, c: cand}}
	}
	g.par.WatchWindow = 50 * time.Millisecond
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	w := &hoaWriter{header: make(http.Header)}
	w.onWrite = func(int) {
		once.Do(func() {
			close(entered)
			<-release
		})
	}
	ctx, cancel := context.WithCancel(req.Context())
	t.Cleanup(cancel)
	rr := req.WithContext(ctx)
	resp := hoaOldResp(rr, io.NopCloser(bytes.NewReader(data)), int64(len(data)), data)
	done := make(chan struct{})
	go func() {
		defer close(done)
		g.streamBody(w, rr, plan, resp, nil, &fetchTarget{u: plan.Upstream}, 0)
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("客户端写入未发生")
	}
	time.Sleep(250 * time.Millisecond)
	if hits.Load() != 0 {
		t.Fatalf("writeChunk 阻塞期间不应启动交接探测: hits=%d", hits.Load())
	}
	close(release)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("stream 未结束")
	}
	if hits.Load() != 0 {
		t.Fatalf("正常写完不应启动交接探测: hits=%d", hits.Load())
	}
	if !bytes.Equal(w.buf.Bytes(), data) {
		t.Fatalf("客户端输出字节不一致: got=%d want=%d", w.buf.Len(), len(data))
	}
}

func TestHandoverOffsetUsesRecoveryHave(t *testing.T) {
	data := hoaData(8<<20, 3)
	_, _, plan, targetURL, hits, lastRange, w := hoaTakeover(t, data, 1<<20, nil)
	gotRange := lastRange.Load().(string)
	want := fmt.Sprintf("bytes=%d-%d", 1<<20, len(data)-1)
	if gotRange != want {
		t.Fatalf("目标 Range=%q，期望从恢复位开始 %q", gotRange, want)
	}
	if hits.Load() != 1 {
		t.Fatalf("目标请求数=%d，期望 1", hits.Load())
	}
	if !bytes.Equal(w.buf.Bytes(), data) {
		t.Fatalf("接管后客户端字节不一致: got=%d want=%d", w.buf.Len(), len(data))
	}
	if plan.Upstream.String() == targetURL {
		t.Fatalf("测试夹具应验证接管后的目标 URL 更新")
	}
}

func TestHandoverTargetBufferCannotHoldLeadAbandons(t *testing.T) {
	total := int64(256 << 10)
	data := hoaData(int(total), 4)
	g, _, _, plan := hoaSetup(t, data)
	var hits atomic.Int32
	var lastRange atomic.Value
	lastRange.Store("")
	ctxDone := make(chan struct{})
	srv := httptest.NewServer(hoaHangRangeHandler(data, total, 64<<10, &hits, &lastRange, ctxDone))
	defer srv.Close()
	id := hoaAddSource(t, g, srv.URL)
	cand := &scheduler.Candidate{ID: id, Name: "hoa-lead", Preferred: true, RangeCap: 1}
	h, _ := hoaLaunchProbe(t, g, plan, cand, srv.URL, 0, total)
	if h == nil {
		t.Fatal("合法候选应启动探测")
	}
	hoaWaitFor(t, 2*time.Second, "target accepted and buffered partial bytes", func() bool {
		return h.body.Load() != nil && h.buffer.end() >= 64<<10
	})
	if h.ready.Load() {
		t.Fatal("目标缓冲不足 lead 时 ready 不应为真")
	}
	if h.readyFor(h.ring, h.probeOffset, 1<<30) {
		t.Fatal("目标缓冲不能覆盖 offset+lead 时 readyFor 必须为 false")
	}
	h.abandon("target_buffer_cannot_hold_lead")
	hoaWaitDone(t, h, 2*time.Second)
	if st := h.state.Load(); st != 2 {
		t.Fatalf("状态=%d，期望中性放弃 2", st)
	}
	if h.failCode.Load() != nil {
		t.Fatalf("不能覆盖 lead 应为中性放弃，实际 failCode=%v", h.failCode.Load())
	}
	select {
	case <-ctxDone:
	case <-time.After(time.Second):
		t.Fatal("目标请求应被取消")
	}
}

func TestHandoverSingleClientWriterUnderRace(t *testing.T) {
	data := hoaData(8<<20, 5)
	w := &hoaWriter{header: make(http.Header), onWrite: func(int) { time.Sleep(time.Millisecond) }}
	_, _, _, _, _, _, out := hoaTakeover(t, data, 1<<20, w)
	if mx := out.maxInFlight.Load(); mx != 1 {
		t.Fatalf("客户端 writer 并发数=%d，期望唯一 writer=1", mx)
	}
	if !bytes.Equal(out.buf.Bytes(), data) {
		t.Fatalf("并发交接后输出损坏: got=%d want=%d", out.buf.Len(), len(data))
	}
}
