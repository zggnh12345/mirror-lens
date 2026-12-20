package gateway

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
)

const (
	hod1PrefixChunk = 64 << 10
	hod1HOTotal     = 6 << 20
	hod1HOSplit     = 2 << 20
	hod1HOHoldAt    = 3 << 20
)

type hod1RecSched struct {
	mu       sync.Mutex
	releases []string
	settles  []bool
}

func (r *hod1RecSched) ReleaseProbe(kind string, _ *scheduler.Candidate) {
	r.mu.Lock()
	r.releases = append(r.releases, kind)
	r.mu.Unlock()
}

func (r *hod1RecSched) SettleProbe(kind string, _ *scheduler.Candidate, ok bool) {
	r.mu.Lock()
	r.settles = append(r.settles, ok)
	r.mu.Unlock()
}

func (r *hod1RecSched) snapshot() (int, int, []bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.releases), len(r.settles), append([]bool(nil), r.settles...)
}

type hod1NopBody struct{ io.Reader }

func (hod1NopBody) Close() error { return nil }

type hod1RoundTripFunc func(*http.Request) (*http.Response, error)

func (f hod1RoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestProbeSettlingBodySettlementExactlyOnceUnderRace 用多 goroutine 并发
// settle/Close，验证 AUTO 与 DEFERRED 两种模式下结算/释放合计恰好一次。
func TestProbeSettlingBodySettlementExactlyOnceUnderRace(t *testing.T) {
	modes := []struct {
		name string
		mode probeSettlementMode
	}{
		{"auto", probeSettleAuto},
		{"deferred", probeSettleDeferred},
	}
	const (
		iterations = 32
		workers    = 32
	)
	for _, tc := range modes {
		t.Run(tc.name, func(t *testing.T) {
			for it := 0; it < iterations; it++ {
				rec := &hod1RecSched{}
				b := &probeSettlingBody{
					ReadCloser: hod1NopBody{Reader: bytes.NewReader(nil)},
					sched:      rec,
					kind:       "docker",
					cand:       &scheduler.Candidate{ID: 77},
					ctx:        context.Background(),
					mode:       tc.mode,
				}
				start := make(chan struct{})
				var wg sync.WaitGroup
				for i := 0; i < workers; i++ {
					wg.Add(1)
					go func(i int) {
						defer wg.Done()
						<-start
						if tc.mode == probeSettleDeferred {
							if i%2 == 0 {
								_ = b.Close()
							} else {
								b.settle(true, false)
							}
							return
						}
						switch i % 4 {
						case 0:
							_ = b.Close()
						case 1:
							b.settle(true, false)
						case 2:
							b.settle(false, false)
						case 3:
							_ = b.Close()
							b.settle(true, false)
						}
					}(i)
				}
				close(start)
				done := make(chan struct{})
				go func() { wg.Wait(); close(done) }()
				select {
				case <-done:
				case <-time.After(5 * time.Second):
					t.Fatalf("iteration %d: concurrent settle/Close did not finish", it)
				}
				rel, set, vals := rec.snapshot()
				if rel+set != 1 {
					t.Fatalf("iteration %d mode=%s: settlements=%d releases=%d settles=%v, want exactly 1 total", it, tc.name, set, rel, vals)
				}
				if rel != 0 || set != 1 {
					t.Fatalf("iteration %d mode=%s: rel=%d set=%d vals=%v, want only SettleProbe once (ctx live)", it, tc.name, rel, set, vals)
				}
				if tc.mode == probeSettleDeferred && (len(vals) != 1 || !vals[0]) {
					t.Fatalf("iteration %d deferred mode: settles=%v, want [true] (Close must not settle)", it, vals)
				}
			}
		})
	}
}

func TestRecoveryFetchProbeSettlementUnchanged(t *testing.T) {
	t.Run("auto full read settles success once", func(t *testing.T) {
		f := hobNewFixture(t, false, 32, func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "unused", http.StatusServiceUnavailable)
		})
		content := []byte("abcd")
		total := int64(len(content))
		f.g.cli = &http.Client{Transport: hod1RoundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode:    http.StatusOK,
				Header:        make(http.Header),
				ContentLength: total,
				Body:          io.NopCloser(bytes.NewReader(content)),
				Request:       req,
			}, nil
		})}
		u, _ := url.Parse("http://recovery.invalid/v2/library/alpine/blobs/sha256:" + f.sha)
		tgt := fetchTarget{u: u, c: &scheduler.Candidate{ID: f.targetID}}
		resp, err := f.g.recoveryFetch(context.Background(), f.plan, tgt, 0, total)
		if err != nil {
			t.Fatalf("recoveryFetch: %v", err)
		}
		pb, ok := resp.Body.(*probeSettlingBody)
		if !ok {
			t.Fatalf("recoveryFetch body=%T, want *probeSettlingBody", resp.Body)
		}
		if pb.mode != probeSettleAuto {
			t.Fatalf("recoveryFetch probe mode=%v, want probeSettleAuto", pb.mode)
		}
		if !pb.known || pb.remain != total {
			t.Fatalf("probe remain=%d known=%v, want %d/true", pb.remain, pb.known, total)
		}
		rec := &hod1RecSched{}
		pb.sched = rec
		pb.cand = &scheduler.Candidate{ID: f.targetID}
		buf := make([]byte, 16)
		n, rerr := pb.Read(buf)
		if n != len(content) || (rerr != nil && rerr != io.EOF) {
			t.Fatalf("full read n=%d err=%v, want %d/nil-or-EOF", n, rerr, len(content))
		}
		rel, set, vals := rec.snapshot()
		if rel != 0 || set != 1 || !vals[0] {
			t.Fatalf("full read rel=%d set=%d vals=%v, want exactly one success settlement", rel, set, vals)
		}
		_ = pb.Close()
		pb.settle(true, false)
		if _, err := pb.Read(buf); err != io.EOF {
			t.Fatalf("post-completion read err=%v, want EOF", err)
		}
		rel, set, vals = rec.snapshot()
		if rel != 0 || set != 1 || !vals[0] {
			t.Fatalf("after Close/extra settle rel=%d set=%d vals=%v, must not duplicate", rel, set, vals)
		}
	})

	t.Run("auto short read settles failure once", func(t *testing.T) {
		f := hobNewFixture(t, false, 32, func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "unused", http.StatusServiceUnavailable)
		})
		content := []byte("ab")
		const declared = int64(4)
		f.g.cli = &http.Client{Transport: hod1RoundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode:    http.StatusOK,
				Header:        make(http.Header),
				ContentLength: declared,
				Body:          io.NopCloser(bytes.NewReader(content)),
				Request:       req,
			}, nil
		})}
		u, _ := url.Parse("http://recovery.invalid/v2/library/alpine/blobs/sha256:" + f.sha)
		tgt := fetchTarget{u: u, c: &scheduler.Candidate{ID: f.targetID}}
		resp, err := f.g.recoveryFetch(context.Background(), f.plan, tgt, 0, declared)
		if err != nil {
			t.Fatalf("recoveryFetch: %v", err)
		}
		pb, ok := resp.Body.(*probeSettlingBody)
		if !ok {
			t.Fatalf("recoveryFetch body=%T, want *probeSettlingBody", resp.Body)
		}
		if pb.mode != probeSettleAuto || !pb.known || pb.remain != declared {
			t.Fatalf("probe mode=%v remain=%d known=%v, want auto/%d/true", pb.mode, pb.remain, pb.known, declared)
		}
		rec := &hod1RecSched{}
		pb.sched = rec
		pb.cand = &scheduler.Candidate{ID: f.targetID}
		buf := make([]byte, 16)
		if n, rerr := pb.Read(buf); n != len(content) || (rerr != nil && rerr != io.EOF) {
			t.Fatalf("partial read n=%d err=%v, want %d/nil", n, rerr, len(content))
		}
		if rel, set, vals := rec.snapshot(); rel != 0 || set != 0 {
			t.Fatalf("partial read settled early: rel=%d set=%d vals=%v", rel, set, vals)
		}
		if n, rerr := pb.Read(buf); n != 0 || rerr != io.EOF {
			t.Fatalf("short read tail n=%d err=%v, want 0/EOF", n, rerr)
		}
		rel, set, vals := rec.snapshot()
		if rel != 0 || set != 1 || vals[0] {
			t.Fatalf("short read rel=%d set=%d vals=%v, want exactly one failure settlement", rel, set, vals)
		}
		_ = pb.Close()
		pb.settle(false, false)
		rel, set, vals = rec.snapshot()
		if rel != 0 || set != 1 || vals[0] {
			t.Fatalf("after Close/extra settle rel=%d set=%d vals=%v, must not duplicate", rel, set, vals)
		}
	})

	t.Run("auto cancel releases neutral once", func(t *testing.T) {
		f := hobNewFixture(t, false, 32, func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "unused", http.StatusServiceUnavailable)
		})
		content := []byte("abcd")
		total := int64(len(content))
		f.g.cli = &http.Client{Transport: hod1RoundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode:    http.StatusOK,
				Header:        make(http.Header),
				ContentLength: total,
				Body:          io.NopCloser(bytes.NewReader(content)),
				Request:       req,
			}, nil
		})}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		u, _ := url.Parse("http://recovery.invalid/v2/library/alpine/blobs/sha256:" + f.sha)
		tgt := fetchTarget{u: u, c: &scheduler.Candidate{ID: f.targetID}}
		resp, err := f.g.recoveryFetch(ctx, f.plan, tgt, 0, total)
		if err != nil {
			t.Fatalf("recoveryFetch: %v", err)
		}
		pb, ok := resp.Body.(*probeSettlingBody)
		if !ok {
			t.Fatalf("recoveryFetch body=%T, want *probeSettlingBody", resp.Body)
		}
		if pb.mode != probeSettleAuto {
			t.Fatalf("probe mode=%v, want probeSettleAuto", pb.mode)
		}
		if pb.ctx == nil {
			t.Fatal("recovery probe body missing request context")
		}
		rec := &hod1RecSched{}
		pb.sched = rec
		pb.cand = &scheduler.Candidate{ID: f.targetID}
		cancel()
		if pb.ctx.Err() == nil {
			t.Fatal("request context not cancelled")
		}
		buf := make([]byte, 16)
		if n, rerr := pb.Read(buf); n != len(content) || (rerr != nil && rerr != io.EOF) {
			t.Fatalf("cancelled read n=%d err=%v, want %d/nil", n, rerr, len(content))
		}
		rel, set, vals := rec.snapshot()
		if set != 0 || rel != 1 {
			t.Fatalf("cancelled read rel=%d set=%d vals=%v, want one neutral release", rel, set, vals)
		}
		_ = pb.Close()
		pb.settle(false, false)
		pb.settle(true, false)
		rel, set, vals = rec.snapshot()
		if set != 0 || rel != 1 {
			t.Fatalf("after Close/extra settle rel=%d set=%d vals=%v, neutral release must happen exactly once", rel, set, vals)
		}
	})
}

// hod1OldBody 旧代源：按值供出前缀块后阻塞在释放闸门上；放行后立刻返回
// (0,nil) 强制读循环继续，再给出毒块，用于观察旧 generation 是否仍读自己的 Body。
type hod1OldBody struct {
	data      []byte
	a         int64
	poison    []byte
	release   <-chan struct{}
	blocked   chan struct{}
	blockOnce sync.Once
	third     chan struct{}
	thirdOnce sync.Once
	closed    atomic.Bool
	poisonN   atomic.Int64
	mu        sync.Mutex
	off       int64
	phase     int
}

func newHod1OldBody(data []byte, a int, poison []byte, release <-chan struct{}) *hod1OldBody {
	return &hod1OldBody{
		data: data, a: int64(a), poison: poison, release: release,
		blocked: make(chan struct{}), third: make(chan struct{}),
	}
}

func (b *hod1OldBody) Read(p []byte) (int, error) {
	b.mu.Lock()
	phase := b.phase
	off := b.off
	b.mu.Unlock()
	switch phase {
	case 0:
		n := len(p)
		if rem := int(b.a - off); n > rem {
			n = rem
		}
		if n <= 0 {
			b.mu.Lock()
			b.phase = 1
			b.mu.Unlock()
			return 0, nil
		}
		copy(p, b.data[off:off+int64(n)])
		b.mu.Lock()
		b.off += int64(n)
		if b.off >= b.a {
			b.phase = 1
		}
		b.mu.Unlock()
		return n, nil
	case 1:
		b.blockOnce.Do(func() { close(b.blocked) })
		<-b.release
		b.mu.Lock()
		b.phase = 2
		b.mu.Unlock()
		return 0, nil
	case 2:
		b.thirdOnce.Do(func() { close(b.third) })
		n := len(p)
		if n > len(b.poison) {
			n = len(b.poison)
		}
		copy(p, b.poison[:n])
		b.poisonN.Add(int64(n))
		b.mu.Lock()
		b.phase = 3
		b.mu.Unlock()
		return n, nil
	default:
		return 0, io.EOF
	}
}

func (b *hod1OldBody) Close() error {
	b.closed.Store(true)
	return nil
}

// hod1NewBody 新代源：首个 Read 供出换源首字节；之后的 Read 阻塞在 gate 上，
// 并统计最大并发读个数，用于发现旧 goroutine 是否偷读新 Body。
type hod1NewBody struct {
	tail       []byte
	gate       <-chan struct{}
	closeCh    chan struct{}
	closeOnce  sync.Once
	blocked    chan struct{}
	blockOnce  sync.Once
	reads      atomic.Int64
	concurrent atomic.Bool
	mu         sync.Mutex
	pos        int64
	active     int
	maxActive  int
}

func newHod1NewBody(tail []byte, gate <-chan struct{}) *hod1NewBody {
	return &hod1NewBody{
		tail: tail, gate: gate, closeCh: make(chan struct{}), blocked: make(chan struct{}),
	}
}

func (b *hod1NewBody) Read(p []byte) (int, error) {
	call := b.reads.Add(1)
	b.mu.Lock()
	b.active++
	if b.active > b.maxActive {
		b.maxActive = b.active
	}
	if b.active > 1 {
		b.concurrent.Store(true)
	}
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		b.active--
		b.mu.Unlock()
	}()
	if call == 1 {
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.pos >= int64(len(b.tail)) {
			return 0, io.EOF
		}
		p[0] = b.tail[b.pos]
		b.pos++
		return 1, nil
	}
	b.blockOnce.Do(func() { close(b.blocked) })
	select {
	case <-b.gate:
	case <-b.closeCh:
		return 0, io.EOF
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.pos >= int64(len(b.tail)) {
		return 0, io.EOF
	}
	n := copy(p, b.tail[b.pos:])
	b.pos += int64(n)
	return n, nil
}

func (b *hod1NewBody) Close() error {
	b.closeOnce.Do(func() { close(b.closeCh) })
	return nil
}

func (b *hod1NewBody) served() int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.pos
}

func (b *hod1NewBody) maxConcurrent() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.maxActive
}

type hod1SwitchRT struct {
	data  []byte
	a     int
	nb    *hod1NewBody
	calls atomic.Int64
}

func (rt *hod1SwitchRT) RoundTrip(req *http.Request) (*http.Response, error) {
	rt.calls.Add(1)
	start, end, err := hobParseRange(req.Header.Get("Range"))
	if err != nil {
		return nil, err
	}
	total := int64(len(rt.data))
	if start != int64(rt.a) {
		return nil, fmt.Errorf("switch range start=%d want %d", start, rt.a)
	}
	if end < 0 || end >= total {
		end = total - 1
	}
	h := make(http.Header)
	h.Set("ETag", `"v1"`)
	h.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, total))
	return &http.Response{
		StatusCode:    http.StatusPartialContent,
		Status:        "206 Partial Content",
		Header:        h,
		ContentLength: end - start + 1,
		Body:          rt.nb,
		Request:       req,
	}, nil
}

type hod1ReaderRun struct {
	f          *swFixture
	old        *hod1OldBody
	nb         *hod1NewBody
	out        []byte
	aborted    any
	oldThird   bool
	oldClosed  bool
	newServed  int64
	newMaxConc int
	newConcur  bool
}

// hod1RunReaderSwitch 启动真实 streamBody 冷流：旧源给出首块后阻塞，窗口判慢后
// 走 legacy trySwitch 换到合成新源；测试先放行旧源、观察旧 generation 的后续读取，
// 再放行新 Body 收完并返回结果。gate 清理始终先于 ctx cancel。
func hod1RunReaderSwitch(t *testing.T) *hod1ReaderRun {
	t.Helper()
	f := newSwFixture(t)
	total := len(f.data)
	a := hod1PrefixChunk
	slowU, _ := url.Parse("http://slow.invalid/v2/library/postgres/blobs/sha256:" + f.sha)
	fastU, _ := url.Parse("http://fast.invalid/v2/library/postgres/blobs/sha256:" + f.sha)

	oldRelease := make(chan struct{})
	newGate := make(chan struct{})
	var oldOnce, newOnce sync.Once
	releaseOld := func() { oldOnce.Do(func() { close(oldRelease) }) }
	releaseNew := func() { newOnce.Do(func() { close(newGate) }) }

	oldBody := newHod1OldBody(f.data, a, bytes.Repeat([]byte{0xEE}, 16), oldRelease)
	nb := newHod1NewBody(f.data[a:], newGate)
	rt := &hod1SwitchRT{data: f.data, a: a, nb: nb}

	g := f.g
	g.cli = &http.Client{Transport: rt}
	g.speedProbe = func(id int64, kind string, n int) []int64 {
		if id == 2 {
			return []int64{64 << 10, 64 << 10, 64 << 10}
		}
		return nil
	}
	g.parTargets = func(*adapter.Plan) []fetchTarget {
		return []fetchTarget{
			{u: slowU, c: &scheduler.Candidate{ID: 1, Name: "slow"}},
			{u: fastU, c: &scheduler.Candidate{ID: 2, Name: "fast", Preferred: true, RangeCap: 1}},
		}
	}
	plan := &adapter.Plan{
		Upstream:  slowU,
		CacheKey:  "docker:blob:sha256:" + f.sha,
		ExpectSHA: f.sha,
		Stream:    true,
		Cacheable: true,
		Kind:      "docker",
		TTL:       time.Hour,
	}
	req := httptest.NewRequest(http.MethodGet, "/v2/library/postgres/blobs/sha256:"+f.sha, nil)
	ctx, cancel := context.WithCancel(req.Context())
	req = req.WithContext(ctx)
	t.Cleanup(cancel)
	t.Cleanup(releaseNew)
	t.Cleanup(releaseOld)

	resp := &http.Response{
		StatusCode:    http.StatusOK,
		Status:        "200 OK",
		Header:        http.Header{"Content-Type": {"application/octet-stream"}, "Etag": {`"v1"`}},
		ContentLength: int64(total),
		Body:          oldBody,
		Request:       req,
	}
	rec := httptest.NewRecorder()
	done := make(chan any, 1)
	go func() {
		var ab any
		func() {
			defer func() { ab = recover() }()
			g.streamBody(rec, req, plan, resp, nil, &fetchTarget{u: slowU}, 0)
		}()
		done <- ab
	}()

	select {
	case <-oldBody.blocked:
	case <-time.After(8 * time.Second):
		t.Fatal("old generation did not reach blocking Read")
	}
	select {
	case <-nb.blocked:
	case <-time.After(8 * time.Second):
		t.Fatal("new generation did not start after switch")
	}

	releaseOld()
	var oldThird bool
	select {
	case <-oldBody.third:
		oldThird = true
	case <-time.After(2 * time.Second):
	}

	releaseNew()
	var aborted any
	select {
	case aborted = <-done:
	case <-time.After(8 * time.Second):
		cancel()
		select {
		case <-done:
		case <-time.After(time.Second):
		}
		t.Fatal("streamBody did not return after releasing gates")
	}
	cancel()
	return &hod1ReaderRun{
		f:          f,
		old:        oldBody,
		nb:         nb,
		out:        append([]byte(nil), rec.Body.Bytes()...),
		aborted:    aborted,
		oldThird:   oldThird,
		oldClosed:  oldBody.closed.Load(),
		newServed:  nb.served(),
		newMaxConc: nb.maxConcurrent(),
		newConcur:  nb.concurrent.Load(),
	}
}

// TestReaderGenerationCapturesOwnBody 验证换源后旧 generation 的 goroutine 仍读
// 自己按值捕获的旧 Body（放行后继续读旧 Body 到毒块），绝不触碰新 Body。
func TestReaderGenerationCapturesOwnBody(t *testing.T) {
	run := hod1RunReaderSwitch(t)
	if run.aborted != nil {
		t.Fatalf("streamBody aborted: %v", run.aborted)
	}
	if !run.oldClosed {
		t.Fatal("old generation Body was not closed on switch")
	}
	if !run.oldThird {
		t.Fatalf("old generation stopped reading its captured Body (newBodyConcurrent=%v)", run.newConcur)
	}
	if run.newConcur || run.newMaxConc != 1 {
		t.Fatalf("old generation touched new Body: concurrent=%v maxActive=%d", run.newConcur, run.newMaxConc)
	}
	if !bytes.Equal(run.out, run.f.data) {
		t.Fatalf("output len=%d want %d (old poison mixed or new bytes lost)", len(run.out), len(run.f.data))
	}
}

// TestReaderSwitchDoesNotStealBytesFromNewBody 验证换源后旧 generation 的毒块
// 不混入正文，且新 Body 的全部字节都由新 generation 单读者送达客户端。
func TestReaderSwitchDoesNotStealBytesFromNewBody(t *testing.T) {
	run := hod1RunReaderSwitch(t)
	if run.aborted != nil {
		t.Fatalf("streamBody aborted: %v", run.aborted)
	}
	if !run.oldThird || run.old.poisonN.Load() == 0 {
		t.Fatal("old generation did not produce its post-switch poison chunk")
	}
	if run.newConcur || run.newMaxConc != 1 {
		t.Fatalf("new Body read by multiple goroutines: concurrent=%v maxActive=%d", run.newConcur, run.newMaxConc)
	}
	wantTail := int64(len(run.f.data) - hod1PrefixChunk)
	if run.newServed != wantTail {
		t.Fatalf("new Body served=%d want %d (bytes stolen by old generation)", run.newServed, wantTail)
	}
	if len(run.out) != len(run.f.data) || !bytes.Equal(run.out, run.f.data) {
		t.Fatalf("output len=%d sha match=%v, old Body bytes mixed into new content", len(run.out), bytesEqualDigest(run.out, run.f.sha))
	}
}

// hod1PoisonBody 旧源：前 split 字节与目标一致，之后全部 0xEE 毒块，
// 用于证明接管时旧 generation 已预读到队列中的块不会进入 writeChunk。
type hod1PoisonBody struct {
	data   []byte
	split  int64
	chunk  int
	gap    time.Duration
	served atomic.Int64
	closed atomic.Bool
	mu     sync.Mutex
	off    int64
}

func (b *hod1PoisonBody) Read(p []byte) (int, error) {
	b.mu.Lock()
	off := b.off
	b.mu.Unlock()
	if off >= int64(len(b.data)) {
		return 0, io.EOF
	}
	n := len(p)
	if n > b.chunk {
		n = b.chunk
	}
	if rem := int64(len(b.data)) - off; int64(n) > rem {
		n = int(rem)
	}
	if off < b.split {
		if rem := b.split - off; int64(n) > rem {
			n = int(rem)
		}
		time.Sleep(b.gap)
		copy(p, b.data[off:off+int64(n)])
	} else {
		for i := 0; i < n; i++ {
			p[i] = 0xEE
		}
	}
	b.mu.Lock()
	b.off += int64(n)
	b.mu.Unlock()
	b.served.Add(int64(n))
	return n, nil
}

func (b *hod1PoisonBody) Close() error {
	b.closed.Store(true)
	return nil
}

type hod1GateWriter struct {
	hdr       http.Header
	gateAt    int64
	gate      <-chan struct{}
	reached   chan struct{}
	reachOnce sync.Once
	mu        sync.Mutex
	buf       bytes.Buffer
}

func newHod1GateWriter(gateAt int64, gate <-chan struct{}) *hod1GateWriter {
	return &hod1GateWriter{
		hdr: make(http.Header), gateAt: gateAt, gate: gate, reached: make(chan struct{}),
	}
}

func (w *hod1GateWriter) Header() http.Header { return w.hdr }

func (w *hod1GateWriter) WriteHeader(int) {}

func (w *hod1GateWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	before := int64(w.buf.Len())
	w.mu.Unlock()
	if w.gateAt > 0 && before < w.gateAt && before+int64(len(p)) >= w.gateAt {
		w.reachOnce.Do(func() { close(w.reached) })
		<-w.gate
	}
	w.mu.Lock()
	n, err := w.buf.Write(p)
	w.mu.Unlock()
	return n, err
}

func (w *hod1GateWriter) Written() int64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return int64(w.buf.Len())
}

func (w *hod1GateWriter) Bytes() []byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]byte(nil), w.buf.Bytes()...)
}

// TestHandoverOldGenerationChunkCannotEnterWriteChunk 让旧源在到达 handoverOffset
// 时把客户端写闸住，旧 generation 预读的毒块已进入其队列；此时 A1 目标已就绪。
// 放行写闸后接管必须先失效旧 generation、改走目标缓冲，毒块绝不得进入 writeChunk。
func TestHandoverOldGenerationChunkCannotEnterWriteChunk(t *testing.T) {
	writeGate := make(chan struct{})
	targetStart := make(chan struct{})
	targetGate := make(chan struct{})
	var wgOnce, tsOnce, tgOnce sync.Once
	releaseWrite := func() { wgOnce.Do(func() { close(writeGate) }) }
	startTarget := func() { tsOnce.Do(func() { close(targetStart) }) }
	releaseTarget := func() { tgOnce.Do(func() { close(targetGate) }) }

	targetHeld := make(chan struct{})
	var heldOnce sync.Once
	var f *hobFixture
	f = hobNewFixture(t, true, hod1HOTotal, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-targetStart:
		case <-r.Context().Done():
			return
		}
		start, end, ok := hobStart206(w, r, f.data)
		if !ok {
			return
		}
		hold := int64(hod1HOHoldAt)
		if hold > end+1 {
			hold = end + 1
		}
		if hold < start {
			hold = start
		}
		if err := hobWriteChunks(w, f.data[start:hold]); err != nil {
			return
		}
		heldOnce.Do(func() { close(targetHeld) })
		select {
		case <-targetGate:
		case <-r.Context().Done():
			return
		}
		_ = hobWriteChunks(w, f.data[hold:end+1])
	})

	r, cancel := hobCancelableServerReq(f.req)
	t.Cleanup(cancel)
	t.Cleanup(releaseTarget)
	t.Cleanup(releaseWrite)
	t.Cleanup(startTarget)

	oldBody := &hod1PoisonBody{
		data:  f.data,
		split: hod1HOSplit,
		chunk: hod1PrefixChunk,
		gap:   80 * time.Millisecond,
	}
	w := newHod1GateWriter(hod1HOSplit, writeGate)
	ch := f.hobRunStream(w, r, oldBody)

	select {
	case <-w.reached:
	case <-time.After(10 * time.Second):
		t.Fatal("old source did not reach handoverOffset write gate")
	}
	hobWait(t, 3*time.Second, "old generation queued poisoned chunk", func() bool {
		return oldBody.served.Load() >= hod1HOSplit+int64(hod1PrefixChunk)
	})
	queuedBefore := oldBody.served.Load()
	if queuedBefore < hod1HOSplit+int64(hod1PrefixChunk) {
		t.Fatalf("old generation queued=%d, want at least one poison chunk beyond %d", queuedBefore, hod1HOSplit)
	}
	// 旧 generation 已把毒块排进队列后才让 A1 探测拿到缓冲；这样接管必然发生在
	// 旧 generation 仍持有预读块的时间窗内。
	startTarget()
	select {
	case <-targetHeld:
	case <-time.After(5 * time.Second):
		t.Fatal("handover target did not provide buffered lead")
	}
	// 等探测 worker 把 holdAt 前缀读入缓冲并满足 ready 条件。
	time.Sleep(500 * time.Millisecond)

	releaseWrite()
	hobWait(t, 4*time.Second, "handover activation after write gate release", func() bool {
		return w.Written() > hod1HOSplit
	})
	if !oldBody.closed.Load() {
		t.Fatal("handover did not close old generation Body before writing target buffer")
	}
	releaseTarget()
	if aborted := hobAwait(t, ch); aborted != nil {
		t.Fatalf("handover stream aborted: %v", aborted)
	}
	if f.targetHits.Load() == 0 {
		t.Fatal("A1 handover probe never hit the target")
	}
	out := w.Bytes()
	if len(out) != len(f.data) || !bytes.Equal(out, f.data) {
		t.Fatalf("output len=%d want %d sha=%v: old generation queued chunk entered writeChunk", len(out), len(f.data), bytesEqualDigest(out, f.sha))
	}
}
