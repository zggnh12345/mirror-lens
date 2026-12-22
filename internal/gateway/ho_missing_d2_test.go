package gateway

import (
	"bytes"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

const (
	hod2Chunk = 64 << 10
	hod2Total = 24 << 20
	hod2Block = 1536 << 10
)

// hod2GateBody 是可控旧源：按 64KiB 块慢速供数到 blockAt，然后停在 gate 上
// （或 Close 时退出）。用于验证接管路径不等待旧 reader 退出。
type hod2GateBody struct {
	data      []byte
	blockAt   int64
	gap       time.Duration
	gate      <-chan struct{}
	reached   chan struct{}
	reachOnce sync.Once
	mu        sync.Mutex
	off       int64
	closeOnce sync.Once
	closeCh   chan struct{}
	closed    atomic.Bool
	blocked   atomic.Bool
}

func hod2NewGateBody(data []byte, blockAt int64, gap time.Duration, gate <-chan struct{}, reached chan struct{}) *hod2GateBody {
	return &hod2GateBody{
		data: data, blockAt: blockAt, gap: gap, gate: gate,
		reached: reached, closeCh: make(chan struct{}),
	}
}

func (b *hod2GateBody) Read(p []byte) (int, error) {
	b.mu.Lock()
	off := b.off
	b.mu.Unlock()
	if off >= b.blockAt {
		b.blocked.Store(true)
		b.reachOnce.Do(func() { close(b.reached) })
		select {
		case <-b.gate:
		case <-b.closeCh:
		}
		return 0, io.EOF
	}
	n := len(p)
	if n > hod2Chunk {
		n = hod2Chunk
	}
	if rem := b.blockAt - off; int64(n) > rem {
		n = int(rem)
	}
	if rem := int64(len(b.data)) - off; int64(n) > rem {
		n = int(rem)
	}
	time.Sleep(b.gap)
	copy(p, b.data[off:off+int64(n)])
	b.mu.Lock()
	b.off += int64(n)
	b.mu.Unlock()
	return n, nil
}

func (b *hod2GateBody) Close() error {
	b.closed.Store(true)
	b.closeOnce.Do(func() { close(b.closeCh) })
	return nil
}

// hod2StubbornBody 的 Close 不解除 Read 阻塞：模拟没有读截止时间的旧 Body。
// 接管路径若等待其 Done 就会永久阻塞。
type hod2StubbornBody struct{ *hod2GateBody }

func (b *hod2StubbornBody) Close() error {
	b.closed.Store(true)
	return nil
}

func hod2WritePaced(w http.ResponseWriter, data []byte, pace time.Duration) {
	const step = 1 << 20
	fl, _ := w.(http.Flusher)
	for len(data) > 0 {
		n := step
		if n > len(data) {
			n = len(data)
		}
		if _, err := w.Write(data[:n]); err != nil {
			return
		}
		if fl != nil {
			fl.Flush()
		}
		data = data[n:]
		if pace > 0 {
			time.Sleep(pace)
		}
	}
}

type hod2Sink struct {
	hdr     http.Header
	written atomic.Int64
}

func newHod2Sink() *hod2Sink { return &hod2Sink{hdr: make(http.Header)} }

func (w *hod2Sink) Header() http.Header         { return w.hdr }
func (w *hod2Sink) WriteHeader(int)             {}
func (w *hod2Sink) Write(p []byte) (int, error) { w.written.Add(int64(len(p))); return len(p), nil }

type hod2GatedRun struct {
	f     *hobFixture
	w     *hod2Sink
	ch    <-chan any
	body  *hod2GateBody
	gate  chan struct{}
	once  sync.Once
	start time.Time
}

func (r *hod2GatedRun) releaseGate() {
	r.once.Do(func() { close(r.gate) })
}

// hod2StartGatedHandover 启动一个 Blob 冷流：旧源慢速供数到 blockAt 后停下，
// 目标任务仅在旧源阻塞后才开始写正文，从而把 handoverOffset 精确固定在 blockAt。
func hod2StartGatedHandover(t *testing.T, total, blockAt int64, pace time.Duration) *hod2GatedRun {
	t.Helper()
	reached := make(chan struct{})
	gate := make(chan struct{})
	var f *hobFixture
	f = hobNewFixture(t, true, int(total), func(w http.ResponseWriter, r *http.Request) {
		start, end, ok := hobStart206(w, r, f.data)
		if !ok {
			return
		}
		select {
		case <-reached:
		case <-r.Context().Done():
			return
		}
		// 让主循环把旧 reader 已预读的块全部提交，sent 稳定在 blockAt。
		time.Sleep(500 * time.Millisecond)
		hod2WritePaced(w, f.data[start:end+1], pace)
	})
	body := hod2NewGateBody(f.data, blockAt, 110*time.Millisecond, gate, reached)
	run := &hod2GatedRun{f: f, body: body, gate: gate, start: time.Now()}
	t.Cleanup(run.releaseGate)
	r, cancel := hobCancelableServerReq(f.req)
	t.Cleanup(cancel)
	run.w = newHod2Sink()
	run.ch = f.hobRunStream(run.w, r, body)
	return run
}

func hod2LatestSpeed(t *testing.T, st *store.Store, sourceID int64) (int64, int64) {
	t.Helper()
	var b, ms int64
	err := st.DB().QueryRow(
		`SELECT bytes, ms FROM proxy_speed WHERE source_id = ? ORDER BY ts DESC, rowid DESC LIMIT 1`,
		sourceID,
	).Scan(&b, &ms)
	if err != nil {
		t.Fatalf("proxy_speed row for source %d: %v", sourceID, err)
	}
	return b, ms
}

// TestHandoverDoesNotBlockOnOldReaderExit（2026-12-22 改写）：
// 原断言「接管路径不等待旧 reader 退出」源自基线注释，与冻结任务书 §3.2/§3.3
// 「DRAIN 等 activeWrites==0 且旧代全部退出后才 COMMIT，禁止两定义并存」
// 直接冲突。所有者裁决 A：按任务书字面，生产也真实等待。改写后断言：
// ①旧 reader 阻塞时接管不得先于其退出完成、客户端不得先拿到完整正文；
// ②释放旧 reader 后屏障放行、客户端在屏障后继续并拿到完整正文且发布缓存。
// 旧 reader 永久阻塞的 QUARANTINED 路径由 TestProbeSuccessDrainTimeoutNoEarlyCommit
// 以 fake clock 证明，本文不再以永久阻塞断言「不等待」。
func TestHandoverDoesNotBlockOnOldReaderExit(t *testing.T) {
	reached := make(chan struct{})
	gate := make(chan struct{})
	var gateOnce sync.Once
	releaseGate := func() { gateOnce.Do(func() { close(gate) }) }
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
		hod2WritePaced(w, f.data[start:end+1], 0)
	})
	old := &hod2StubbornBody{hod2NewGateBody(f.data, hod2Block, 110*time.Millisecond, gate, reached)}
	t.Cleanup(releaseGate)
	r, cancel := hobCancelableServerReq(f.req)
	t.Cleanup(cancel)
	w := newHobWriter()
	ch := f.hobRunStream(w, r, old)

	// 新裁决（§3.2/§3.3）：旧 reader 阻塞时 DRAIN 屏障必须真实等待——
	// 客户端此时拿不到完整正文、stream 不得返回、缓存不得发布。先等旧 Body
	// 被 FREEZE 的 cancel/Close 触达（closed），短暂观察确认屏障生效，再释放。
	hobWait(t, 12*time.Second, "old body closed at FREEZE while reader blocked", func() bool {
		return old.closed.Load() && old.blocked.Load()
	})
	select {
	case aborted := <-ch:
		t.Fatalf("stream returned before old reader exited (drain barrier broken): %v", aborted)
	case <-time.After(400 * time.Millisecond):
	}
	if got := w.written.Load(); got >= int64(hod2Total) {
		t.Fatalf("client received full body before old reader exited: written=%d", got)
	}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("cache published before drain barrier passed: %+v", e)
	}
	// 释放旧 reader 退出后，屏障放行，客户端继续拿到完整正文。
	releaseGate()
	hobWait(t, 12*time.Second, "client body completes after old reader exits", func() bool {
		return w.written.Load() == int64(hod2Total)
	})
	if aborted := hobAwait(t, ch); aborted != nil {
		t.Fatalf("releasing blocked old reader aborted response: %v", aborted)
	}
	if !bytes.Equal(w.rec.Body.Bytes(), f.data) {
		t.Fatal("handover response body mismatch")
	}
	if e, err := f.st.CacheGet(f.plan.CacheKey); err != nil || e == nil || e.SHA256 != f.sha {
		t.Fatalf("cache entry after handover: entry=%v err=%v", e, err)
	}
}

// TestHandoverGateRequiresHealthyRecoverySession：A1 资格要求本次请求持有
// 健康 RecoverySession（rec != nil && !failed && !completed，§4.2/§4.3）。
// 已存在的恢复 checkpoint 使本次不建 session，A1 必须不启动。
func TestHandoverGateRequiresHealthyRecoverySession(t *testing.T) {
	negative := hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	})
	seed := negative.data[:1<<20]
	aborted := hobCallStream(negative.g, newHobWriter(), hobReqServerCtx(negative.req), negative.plan,
		hobBodyResp(int64(len(negative.data)), io.NopCloser(bytes.NewReader(seed))))
	if aborted != http.ErrAbortHandler {
		t.Fatalf("seed truncation abort=%v want %v", aborted, http.ErrAbortHandler)
	}
	if _, metas := stageRecoveryFiles(negative.g); len(metas) != 1 {
		t.Fatalf("seed recovery metas=%d want 1", len(metas))
	}

	r, cancel := hobCancelableServerReq(negative.req)
	t.Cleanup(cancel)
	old := negative.hobNewSlowPipe(64<<10, 110*time.Millisecond)
	t.Cleanup(func() { _ = old.Close() })
	w := newHobWriter()
	ch := negative.hobRunStream(w, r, old)
	hobWait(t, 6*time.Second, "slow old source without healthy recovery session", func() bool {
		return w.written.Load() >= 1<<20
	})
	time.Sleep(300 * time.Millisecond)
	if hits := negative.targetHits.Load(); hits != 0 {
		t.Fatalf("A1 probe started without healthy recovery session: hits=%d", hits)
	}
	cancel()
	if aborted := hobAwait(t, ch); aborted != nil {
		t.Fatalf("canceling preserved-recovery stream aborted response: %v", aborted)
	}

	// 正向对照：全新冷流建立健康 session 后必须尝试 A1 探测。
	positive := hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	})
	r2, cancel2 := hobCancelableServerReq(positive.req)
	t.Cleanup(cancel2)
	old2 := positive.hobNewSlowPipe(64<<10, 110*time.Millisecond)
	t.Cleanup(func() { _ = old2.Close() })
	w2 := newHobWriter()
	ch2 := positive.hobRunStream(w2, r2, old2)
	hobWait(t, 6*time.Second, "A1 probe with healthy recovery session", func() bool {
		return positive.targetHits.Load() >= 1
	})
	cancel2()
	if aborted := hobAwait(t, ch2); aborted != nil {
		t.Fatalf("canceling healthy A1 stream aborted response: %v", aborted)
	}
}

// TestHandoverResetsWatchWindowAndSampleBase：接管后 win.restart(handoverOffset)
// 与 sw.afterSwitch() 必须一起重置测速窗口（§5.5 第 9 步、§9.2），
// 目标样本只覆盖接管后的时间与字节。
func TestHandoverResetsWatchWindowAndSampleBase(t *testing.T) {
	run := hod2StartGatedHandover(t, hod2Total, hod2Block, 50*time.Millisecond)
	if aborted := hobAwait(t, run.ch); aborted != nil {
		t.Fatalf("successful gated handover aborted: %v", aborted)
	}
	if got := run.w.written.Load(); got != hod2Total {
		t.Fatalf("written=%d want %d", got, hod2Total)
	}
	b, ms := hod2LatestSpeed(t, run.f.st, run.f.targetID)
	want := int64(hod2Total - hod2Block)
	if b != want {
		t.Fatalf("target sample bytes=%d want %d (base must reset at handoverOffset)", b, want)
	}
	if ms <= 0 || ms >= 1500 {
		t.Fatalf("target sample elapsed=%dms must cover only the post-handover window", ms)
	}
}

// TestHandoverSpeedSampleAttributesOnlyPostHandoverBytes：目标 proxy_speed
// 必须只计接管后的字节，不得把 [probeOffset, handoverOffset) 的重叠前缀算进去。
func TestHandoverSpeedSampleAttributesOnlyPostHandoverBytes(t *testing.T) {
	run := hod2StartGatedHandover(t, hod2Total, hod2Block, 50*time.Millisecond)
	if aborted := hobAwait(t, run.ch); aborted != nil {
		t.Fatalf("successful gated handover aborted: %v", aborted)
	}
	ranges := run.f.hobRangeCopy()
	if len(ranges) != 1 {
		t.Fatalf("target requests=%d want 1: %v", len(ranges), ranges)
	}
	probeStart, _, err := hobParseRange(ranges[0])
	if err != nil {
		t.Fatalf("probe range %q: %v", ranges[0], err)
	}
	if probeStart <= 0 || probeStart >= hod2Block {
		t.Fatalf("probeStart=%d must sit before handoverOffset=%d", probeStart, hod2Block)
	}
	b, _ := hod2LatestSpeed(t, run.f.st, run.f.targetID)
	want := int64(hod2Total - hod2Block)
	if b != want {
		t.Fatalf("target sample bytes=%d want %d (post-handover only)", b, want)
	}
	if b >= int64(hod2Total)-probeStart {
		t.Fatalf("sample included pre-handover target prefix: bytes=%d targetRangeStart=%d", b, probeStart)
	}
}

// TestHandoverFailedAfterSuccessKeepsRecoveryCheckpoint：成功接管后目标再次
// 断流必须 Blob 异常终止且保留已交付前缀的恢复 checkpoint（§6.4、§8.1）。
func TestHandoverFailedAfterSuccessKeepsRecoveryCheckpoint(t *testing.T) {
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
	beforeFail := hobSourceFail(f.st, f.targetID)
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
	if meta.Total != int64(len(f.data)) {
		t.Fatalf("recovery total=%d want %d", meta.Total, len(f.data))
	}
	got := meta.Have
	if got <= 0 || got >= int64(len(f.data)) {
		t.Fatalf("recovery checkpoint have=%d must sit in (0,%d)", got, len(f.data))
	}
	if want := w.written.Load(); got != want {
		t.Fatalf("recovery checkpoint have=%d want delivered prefix %d", got, want)
	}
	if !meta.Mixed || meta.LastSourceID != f.targetID {
		t.Fatalf("successful handover metadata missing: mixed=%v lastSource=%d want %d", meta.Mixed, meta.LastSourceID, f.targetID)
	}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("failed post-handover target published cache: %+v", e)
	}
	if after := hobSourceFail(f.st, f.targetID); after <= beforeFail {
		t.Fatalf("target failure not settled after post-handover break: before=%d after=%d", beforeFail, after)
	}
}
