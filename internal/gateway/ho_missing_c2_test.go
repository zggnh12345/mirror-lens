package gateway

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/cache"
)

type hoc2RoundTripFunc func(*http.Request) (*http.Response, error)

func (f hoc2RoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// hoc2Body 是可控 Body：到达 blockAt 后在 gate 上阻塞；closeUnblocks 为 false
// 时 Close 只记录调用而不解除阻塞，用于验证退出屏障不把 Close 当 Done。
type hoc2Body struct {
	data           []byte
	mu             sync.Mutex
	off            int64
	blockAt        int64
	gap            time.Duration
	gate           chan struct{}
	gateOnce       sync.Once
	closeCh        chan struct{}
	closeOnce      sync.Once
	closeUnblocks  bool
	entered        chan struct{}
	enteredOnce    sync.Once
	closeCalled    atomic.Bool
	readAfterClose atomic.Bool
}

func hoc2NewBody(data []byte, blockAt int64, gap time.Duration, closeUnblocks bool) *hoc2Body {
	return &hoc2Body{
		data: data, blockAt: blockAt, gap: gap,
		gate: make(chan struct{}), closeCh: make(chan struct{}),
		closeUnblocks: closeUnblocks, entered: make(chan struct{}),
	}
}

func (b *hoc2Body) releaseGate() {
	b.gateOnce.Do(func() { close(b.gate) })
}

func (b *hoc2Body) Read(p []byte) (int, error) {
	b.mu.Lock()
	off := b.off
	b.mu.Unlock()
	if off >= b.blockAt {
		b.enteredOnce.Do(func() { close(b.entered) })
		if b.closeUnblocks {
			select {
			case <-b.gate:
			case <-b.closeCh:
			}
		} else {
			<-b.gate
		}
		if b.closeCalled.Load() {
			b.readAfterClose.Store(true)
		}
		return 0, io.EOF
	}
	n := len(p)
	if rem := b.blockAt - off; int64(n) > rem {
		n = int(rem)
	}
	if rem := int64(len(b.data)) - off; int64(n) > rem {
		n = int(rem)
	}
	if n <= 0 {
		return 0, io.EOF
	}
	if b.gap > 0 {
		time.Sleep(b.gap)
	}
	copy(p, b.data[off:off+int64(n)])
	b.mu.Lock()
	b.off += int64(n)
	b.mu.Unlock()
	return n, nil
}

func (b *hoc2Body) Close() error {
	b.closeCalled.Store(true)
	if b.closeUnblocks {
		b.closeOnce.Do(func() { close(b.closeCh) })
	}
	return nil
}

func hoc2Identity(t *testing.T, f *hobFixture) string {
	t.Helper()
	q, ok := f.g.qualifyRecovery(f.req, f.plan)
	if !ok {
		t.Fatal("recovery qualification failed")
	}
	return q.identity
}

func hoc2SessionBusy(t *testing.T, g *Gateway, identity string) bool {
	t.Helper()
	sess, err := g.cache.TryAcquireRecovery(identity)
	if err == nil {
		sess.Release()
		return false
	}
	if errors.Is(err, cache.ErrRecoveryBusy) {
		return true
	}
	t.Fatalf("TryAcquireRecovery(%s): %v", identity, err)
	return false
}

func hoc2ProbeResp(f *hobFixture, start int64, body io.ReadCloser, req *http.Request) *http.Response {
	total := int64(len(f.data))
	h := make(http.Header)
	h.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, total-1, total))
	h.Set("Content-Length", strconv.FormatInt(total-start, 10))
	h.Set("Content-Encoding", "identity")
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Docker-Content-Digest", "sha256:"+f.sha)
	return &http.Response{
		StatusCode:    http.StatusPartialContent,
		Status:        "206 Partial Content",
		Header:        h,
		ContentLength: total - start,
		Body:          body,
		Request:       req,
	}
}

// TestRecoveryReleaseWaitsForAllReaderGenerations：接管后当前目标 generation
// 已结束，但更早的旧源 generation 仍卡在 Read；Release 必须等到全部 generation
// 退出后才允许发生。
func TestRecoveryReleaseWaitsForAllReaderGenerations(t *testing.T) {
	reached := make(chan struct{})
	gate := make(chan struct{})
	var gateOnce sync.Once
	releaseGate := func() { gateOnce.Do(func() { close(gate) }) }
	t.Cleanup(releaseGate)

	var f *hobFixture
	f = hobNewFixture(t, true, hod2Total, func(w http.ResponseWriter, r *http.Request) {
		start, end, ok := hobStart206(w, r, f.data)
		if !ok {
			return
		}
		select {
		case <-reached:
		case <-r.Context().Done():
			return
		}
		time.Sleep(500 * time.Millisecond)
		hod2WritePaced(w, f.data[start:end+1], 20*time.Millisecond)
	})

	old := &hod2StubbornBody{hod2NewGateBody(f.data, hod2Block, 110*time.Millisecond, gate, reached)}
	identity := hoc2Identity(t, f)
	r, cancel := hobCancelableServerReq(f.req)
	t.Cleanup(cancel)
	w := newHod2Sink()
	ch := f.hobRunStream(w, r, old)

	hobWait(t, 12*time.Second, "blob handover cache publish", func() bool {
		e, _ := f.st.CacheGet(f.plan.CacheKey)
		return e != nil
	})
	if got := w.written.Load(); got != hod2Total {
		t.Fatalf("written=%d want %d", got, hod2Total)
	}
	if !old.closed.Load() || !old.blocked.Load() {
		t.Fatalf("old generation must be closed and blocked in Read: closed=%v blocked=%v", old.closed.Load(), old.blocked.Load())
	}
	if !hoc2SessionBusy(t, f.g, identity) {
		t.Fatal("recovery session released while old reader generation is still blocked")
	}
	select {
	case a := <-ch:
		t.Fatalf("stream returned before all reader generations finished: %v", a)
	default:
	}

	releaseGate()
	if aborted := hobAwait(t, ch); aborted != nil {
		t.Fatalf("successful handover aborted after old generation exit: %v", aborted)
	}
	if hoc2SessionBusy(t, f.g, identity) {
		t.Fatal("recovery session remained locked after all reader generations exited")
	}
}

// TestRecoveryReleaseClosesBodyBeforeWait：退出时必须先 Close 活跃 Body 再等待
// Done；否则 Close 才能解除的 Read 会与等待互相死锁。
func TestRecoveryReleaseClosesBodyBeforeWait(t *testing.T) {
	f := hobNewFixture(t, false, 1<<20, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	})
	body := hoc2NewBody(nil, 0, 0, true)
	t.Cleanup(body.releaseGate)
	identity := hoc2Identity(t, f)

	r, cancel := hobCancelableServerReq(f.req)
	t.Cleanup(cancel)
	w := newHod2Sink()
	ch := f.hobRunStream(w, r, body)

	select {
	case <-body.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("reader did not block in Read")
	}
	if !hoc2SessionBusy(t, f.g, identity) {
		t.Fatal("recovery session must be held while reader is active")
	}
	cancel()
	select {
	case aborted := <-ch:
		if aborted != nil {
			t.Fatalf("canceled stream aborted: %v", aborted)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("stream did not release after Close unblocked reader")
	}
	if !body.closeCalled.Load() {
		t.Fatal("reader Body Close was not called before wait")
	}
	if !body.readAfterClose.Load() {
		t.Fatal("reader Read returned before Body Close")
	}
	if hoc2SessionBusy(t, f.g, identity) {
		t.Fatal("recovery session remained locked after reader exited")
	}
}

// TestRecoveryReleaseNeverRunsWithReaderBlockedInRead：Body.Close 不解除 Read
// 时，退出屏障必须一直持有恢复会话；不能用超时推断 reader 已退出。
func TestRecoveryReleaseNeverRunsWithReaderBlockedInRead(t *testing.T) {
	f := hobNewFixture(t, false, 1<<20, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	})
	body := hoc2NewBody(nil, 0, 0, false)
	t.Cleanup(body.releaseGate)
	identity := hoc2Identity(t, f)

	r, cancel := hobCancelableServerReq(f.req)
	t.Cleanup(cancel)
	w := newHod2Sink()
	ch := f.hobRunStream(w, r, body)

	select {
	case <-body.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("reader did not block in Read")
	}
	cancel()
	hobWait(t, 2*time.Second, "Body Close on stream exit", func() bool {
		return body.closeCalled.Load()
	})
	select {
	case a := <-ch:
		t.Fatalf("stream returned while reader was blocked in Read: %v", a)
	case <-time.After(250 * time.Millisecond):
	}
	if !hoc2SessionBusy(t, f.g, identity) {
		t.Fatal("recovery session released while reader was still blocked in Read")
	}
	if body.readAfterClose.Load() {
		t.Fatal("reader Read unblocked by Close even though it is stubborn")
	}

	body.releaseGate()
	if aborted := hobAwait(t, ch); aborted != nil {
		t.Fatalf("canceled stream aborted after unblocking reader: %v", aborted)
	}
	if hoc2SessionBusy(t, f.g, identity) {
		t.Fatal("recovery session remained locked after reader exited")
	}
}

// TestRecoveryReleaseWhenReaderDoneNil：旧的 readerDone=nil 信号不能被当成
// 已退出许可；只要 generation 注册表里仍有活跃 reader，Release 就不能发生。
func TestRecoveryReleaseWhenReaderDoneNil(t *testing.T) {
	f := hobNewFixture(t, false, 1<<20, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	})
	body := hoc2NewBody(nil, 0, 0, false)
	t.Cleanup(body.releaseGate)
	identity := hoc2Identity(t, f)

	r, cancel := hobCancelableServerReq(f.req)
	t.Cleanup(cancel)
	w := newHod2Sink()
	ch := f.hobRunStream(w, r, body)

	select {
	case <-body.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("reader did not block in Read")
	}
	// 旧布尔接口对 nil 的结论不能授权 Release；真正的许可只看 generation Done。
	_ = waitReaderDone(nil, 5*time.Millisecond)
	if !hoc2SessionBusy(t, f.g, identity) {
		t.Fatal("recovery session released while generation registry has active reader (readerDone nil)")
	}
	cancel()
	hobWait(t, 2*time.Second, "Body Close on stream exit", func() bool {
		return body.closeCalled.Load()
	})
	select {
	case a := <-ch:
		t.Fatalf("stream returned with nil readerDone while reader still active: %v", a)
	case <-time.After(250 * time.Millisecond):
	}
	if !hoc2SessionBusy(t, f.g, identity) {
		t.Fatal("recovery session released with nil readerDone while reader still blocked")
	}

	body.releaseGate()
	if aborted := hobAwait(t, ch); aborted != nil {
		t.Fatalf("canceled stream aborted after unblocking reader: %v", aborted)
	}
	if hoc2SessionBusy(t, f.g, identity) {
		t.Fatal("recovery session remained locked after reader exited")
	}
}

// TestRecoveryReleaseNeverRunsWithProbeActive：PROBING 阶段目标 Body 阻塞在
// Read 时，取消请求后恢复会话必须保持占用，直到 probe worker 真正退出。
func TestRecoveryReleaseNeverRunsWithProbeActive(t *testing.T) {
	f := hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	})
	var mu sync.Mutex
	var bodies []*hoc2Body
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		for _, b := range bodies {
			b.releaseGate()
		}
	})
	bodyCh := make(chan *hoc2Body, 1)
	f.g.cli = &http.Client{Transport: hoc2RoundTripFunc(func(r *http.Request) (*http.Response, error) {
		start, _, err := hobParseRange(r.Header.Get("Range"))
		if err != nil {
			return nil, err
		}
		body := hoc2NewBody(nil, 0, 0, false)
		mu.Lock()
		bodies = append(bodies, body)
		mu.Unlock()
		select {
		case bodyCh <- body:
		default:
		}
		return hoc2ProbeResp(f, start, body, r), nil
	})}
	identity := hoc2Identity(t, f)

	r, cancel := hobCancelableServerReq(f.req)
	t.Cleanup(cancel)
	old := f.hobNewSlowPipe(64<<10, 110*time.Millisecond)
	t.Cleanup(func() { _ = old.Close() })
	w := newHod2Sink()
	ch := f.hobRunStream(w, r, old)

	var probe *hoc2Body
	select {
	case probe = <-bodyCh:
	case <-time.After(12 * time.Second):
		t.Fatal("handover probe did not start")
	}
	select {
	case <-probe.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("active probe body did not block in Read")
	}
	if !hoc2SessionBusy(t, f.g, identity) {
		t.Fatal("recovery session must be held while probe is active")
	}

	cancel()
	hobWait(t, 2*time.Second, "probe Body Close on request exit", func() bool {
		return probe.closeCalled.Load()
	})
	select {
	case a := <-ch:
		t.Fatalf("stream returned while probe reader was still blocked: %v", a)
	case <-time.After(250 * time.Millisecond):
	}
	if !hoc2SessionBusy(t, f.g, identity) {
		t.Fatal("recovery session released while probe worker was still blocked in Read")
	}

	probe.releaseGate()
	if aborted := hobAwait(t, ch); aborted != nil {
		t.Fatalf("canceled probe stream aborted after probe exit: %v", aborted)
	}
	if hoc2SessionBusy(t, f.g, identity) {
		t.Fatal("recovery session remained locked after probe exited")
	}
}

// TestRecoveryReleaseNeverRunsWithSourceReaderActive：接管成功后目标 source
// reader 成为活跃 generation；它卡在 Read 时退出屏障必须继续等待并持有会话。
func TestRecoveryReleaseNeverRunsWithSourceReaderActive(t *testing.T) {
	const total = int64(4 << 20)
	f := hobNewFixture(t, true, int(total), func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	})
	var mu sync.Mutex
	var bodies []*hoc2Body
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		for _, b := range bodies {
			b.releaseGate()
		}
	})
	bodyCh := make(chan *hoc2Body, 1)
	f.g.cli = &http.Client{Transport: hoc2RoundTripFunc(func(r *http.Request) (*http.Response, error) {
		start, _, err := hobParseRange(r.Header.Get("Range"))
		if err != nil {
			return nil, err
		}
		block := int64(2 << 20)
		if start+block > total {
			block = total - start
		}
		body := hoc2NewBody(f.data[start:start+block], block, 0, false)
		mu.Lock()
		bodies = append(bodies, body)
		mu.Unlock()
		select {
		case bodyCh <- body:
		default:
		}
		return hoc2ProbeResp(f, start, body, r), nil
	})}
	identity := hoc2Identity(t, f)

	r, cancel := hobCancelableServerReq(f.req)
	t.Cleanup(cancel)
	old := f.hobNewSlowPipe(64<<10, 110*time.Millisecond)
	t.Cleanup(func() { _ = old.Close() })
	w := newHod2Sink()
	ch := f.hobRunStream(w, r, old)

	select {
	case <-old.pumpDone:
	case <-time.After(12 * time.Second):
		t.Fatal("handover did not take over old source")
	}
	mu.Lock()
	if len(bodies) != 1 {
		n := len(bodies)
		mu.Unlock()
		t.Fatalf("probe bodies=%d want 1", n)
	}
	probe := bodies[0]
	mu.Unlock()
	select {
	case <-probe.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("post-handover source reader did not block in Read")
	}

	cancel()
	hobWait(t, 2*time.Second, "post-handover source Body Close", func() bool {
		return probe.closeCalled.Load()
	})
	select {
	case a := <-ch:
		t.Fatalf("stream returned while post-handover source reader was still blocked: %v", a)
	case <-time.After(250 * time.Millisecond):
	}
	if !hoc2SessionBusy(t, f.g, identity) {
		t.Fatal("recovery session released while post-handover source reader was still blocked")
	}

	probe.releaseGate()
	if aborted := hobAwait(t, ch); aborted != nil {
		t.Fatalf("canceled post-handover stream aborted after source exit: %v", aborted)
	}
	if hoc2SessionBusy(t, f.g, identity) {
		t.Fatal("recovery session remained locked after post-handover source exited")
	}
}

// TestRecoveryHandoverDoesNotChangeRecoveryVersion：接管后保留的 checkpoint
// 元数据版本必须仍是冻结的 RecoveryVersion（2），不得被 handover 改写。
func TestRecoveryHandoverDoesNotChangeRecoveryVersion(t *testing.T) {
	if cache.RecoveryVersion != 2 {
		t.Fatalf("RecoveryVersion=%d want 2", cache.RecoveryVersion)
	}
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
	case <-time.After(6 * time.Second):
		t.Fatal("target did not provide handover lead")
	}
	select {
	case <-old.pumpDone:
	case <-time.After(5 * time.Second):
		t.Fatal("handover did not take over old source")
	}
	time.Sleep(100 * time.Millisecond)
	release()
	if aborted := hobAwait(t, ch); aborted != http.ErrAbortHandler {
		t.Fatalf("post-handover failure abort=%v want %v", aborted, http.ErrAbortHandler)
	}
	meta := hobOnlyRecoveryMeta(t, f.g)
	if meta.Version != cache.RecoveryVersion {
		t.Fatalf("handover changed recovery version: meta=%d RecoveryVersion=%d", meta.Version, cache.RecoveryVersion)
	}
	if meta.Version != 2 {
		t.Fatalf("handover recovery version=%d want 2", meta.Version)
	}
	if !meta.Mixed || meta.LastSourceID != f.targetID {
		t.Fatalf("handover metadata missing: mixed=%v lastSource=%d want %d", meta.Mixed, meta.LastSourceID, f.targetID)
	}
}

// TestTryRecoverySequentialAppendBehaviorUnchanged：tryRecovery 的既有顺序
// 追加路径必须保持：只发一个 Range 续传尾部，交付完整正文并发布缓存。
func TestTryRecoverySequentialAppendBehaviorUnchanged(t *testing.T) {
	g, st, up, tok := newStageBlobFixture(t)
	body := blobBytes
	have := len(body) / 2
	up.full, up.half = body, have
	up.setPhase(1)

	path := "/v2/library/alpine/blobs/" + "sha256:" + sha256Hex(body)
	r, plan := stagePlan(t, g, tok, path)
	q, ok := g.qualifyRecovery(r, plan)
	if !ok {
		t.Fatal("recovery qualification failed")
	}
	sess, err := g.cache.AcquireRecovery(r.Context(), q.identity)
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.Begin(int64(len(body))); err != nil {
		t.Fatal(err)
	}
	if n, err := sess.Append(body[:have]); err != nil || n != have {
		t.Fatalf("seed append: n=%d err=%v", n, err)
	}
	cm := newRecoveryMetaFor(q, int64(len(body)), int64(have), "official", sha256Hex(body[:have]))
	if err := sess.Checkpoint(cm); err != nil {
		t.Fatal(err)
	}
	sess.Release()

	w := blobGet(g, tok, path)
	if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), body) {
		t.Fatalf("sequential recovery result: code=%d body=%d want %d", w.Code, w.Body.Len(), len(body))
	}
	if got := w.Header().Get("X-ML-Cache"); got != "RECOVER" {
		t.Fatalf("sequential recovery X-ML-Cache=%q want RECOVER", got)
	}
	if got := w.Header().Get("Docker-Content-Digest"); got != "sha256:"+sha256Hex(body) {
		t.Fatalf("sequential recovery digest=%q", got)
	}
	if e, _ := st.CacheGet(plan.CacheKey); e == nil || e.SHA256 != sha256Hex(body) || e.Size != int64(len(body)) {
		t.Fatalf("sequential recovery cache entry=%+v", e)
	}
	up.mu.Lock()
	ranges := append([]string(nil), up.ranges...)
	up.mu.Unlock()
	wantRange := fmt.Sprintf("bytes=%d-", have)
	if len(ranges) != 1 || ranges[0] != wantRange {
		t.Fatalf("sequential recovery ranges=%v want [%s]", ranges, wantRange)
	}
	if _, metas := stageRecoveryFiles(g); len(metas) != 0 {
		t.Fatalf("sequential recovery left recovery metas: %v", metas)
	}
}
