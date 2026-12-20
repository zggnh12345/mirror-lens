package gateway

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
	"github.com/zggnh12345/mirror-lens/internal/v2auth/v2authtest"
)

type hoa2RedirectResolver struct {
	*v2authtest.Policy
}

func (r *hoa2RedirectResolver) ClassifyEndpointOrigin(context.Context, int64, string) (store.EndpointOriginMatch, error) {
	return store.EndpointOriginMatch{State: store.EndpointOriginActive, EndpointID: 1, EndpointGen: 1}, nil
}

type hoa2Gate struct {
	ch   chan struct{}
	once sync.Once
}

func newHoa2Gate() *hoa2Gate {
	return &hoa2Gate{ch: make(chan struct{})}
}

func (g *hoa2Gate) close() {
	g.once.Do(func() { close(g.ch) })
}

// hoa2PausedOld 是先写 head 字节、随后停在 gate 上的旧源 Body，用于在
// 精确偏移处暂停旧源、验证超过可重叠上限时的探测处置。
type hoa2PausedOld struct {
	pr      *io.PipeReader
	pw      *io.PipeWriter
	release chan struct{}
	once    sync.Once
}

func newHoa2PausedOld(data []byte, chunk, head int) *hoa2PausedOld {
	pr, pw := io.Pipe()
	o := &hoa2PausedOld{pr: pr, pw: pw, release: make(chan struct{})}
	go func() {
		off := 0
		for off < head && off < len(data) {
			n := chunk
			if n > head-off {
				n = head - off
			}
			if n > len(data)-off {
				n = len(data) - off
			}
			if _, err := pw.Write(data[off : off+n]); err != nil {
				return
			}
			off += n
		}
		if off < len(data) {
			<-o.release
			for off < len(data) {
				n := chunk
				if n > len(data)-off {
					n = len(data) - off
				}
				if _, err := pw.Write(data[off : off+n]); err != nil {
					return
				}
				off += n
			}
		}
		_ = pw.Close()
	}()
	return o
}

func (o *hoa2PausedOld) unblock() {
	o.once.Do(func() { close(o.release) })
}

func (o *hoa2PausedOld) Read(p []byte) (int, error) {
	return o.pr.Read(p)
}

func (o *hoa2PausedOld) Close() error {
	o.unblock()
	_ = o.pr.Close()
	_ = o.pw.Close()
	return nil
}

func hoa2WaitDone(t *testing.T, h *handoverProbe) {
	t.Helper()
	select {
	case <-h.done:
	case <-time.After(5 * time.Second):
		t.Fatal("handover probe did not finish")
	}
}

func hoa2Budget() (int, int64) {
	globalHandoverBudget.mu.Lock()
	defer globalHandoverBudget.mu.Unlock()
	return globalHandoverBudget.slots, globalHandoverBudget.bytes
}

func hoa2ProxySpeedRows(t *testing.T, st *store.Store, sourceID int64) int {
	t.Helper()
	var n int
	if err := st.DB().QueryRow(
		`SELECT COUNT(*) FROM proxy_speed WHERE source_id = ?`, sourceID,
	).Scan(&n); err != nil {
		t.Fatalf("proxy_speed count for source %d: %v", sourceID, err)
	}
	return n
}

// TestBlobHandoverUsesRegistryPolicyAndRedirectTrust 校验 Blob 交接探测复用
// Registry 策略与 RedirectTrust：同源重定向按信任链跟随，跨源重定向被拒绝。
func TestBlobHandoverUsesRegistryPolicyAndRedirectTrust(t *testing.T) {
	gate := newHoa2Gate()
	t.Cleanup(gate.close)
	var f *hobFixture
	f = hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/hoa2-redirected" {
			http.Redirect(w, r, "/hoa2-redirected", http.StatusFound)
			return
		}
		start, _, ok := hobStart206(w, r, f.data)
		if !ok {
			return
		}
		_ = hobWriteChunks(w, f.data[start:start+(1<<20)])
		select {
		case <-r.Context().Done():
		case <-gate.ch:
		}
	})
	beforeFail := hobSourceFail(f.st, f.targetID)
	f.g.policies = &hoa2RedirectResolver{Policy: testGatewayPolicy}
	origCheck := f.g.cli.CheckRedirect
	f.g.cli.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if v2auth.IsRegistryRequest(r.Context()) {
			return applyRedirectPolicyWithTrust(r, via, false, &hoa2RedirectResolver{Policy: testGatewayPolicy}, nil)
		}
		if origCheck != nil {
			return origCheck(r, via)
		}
		return nil
	}
	h := f.g.startHandover(context.Background(), f.plan, nil, 0, int64(len(f.data)), nil)
	if h == nil {
		t.Fatal("startHandover returned nil on same-origin redirect")
	}
	hobWait(t, 5*time.Second, "same-origin redirect probe ready", func() bool {
		return h.ready.Load()
	})
	if hits := f.targetHits.Load(); hits != 2 {
		t.Fatalf("same-origin redirect target hits=%d want 2 (original + redirected)", hits)
	}
	ranges := f.hobRangeCopy()
	wantRange := fmt.Sprintf("bytes=0-%d", len(f.data)-1)
	for i, rg := range ranges {
		if rg != wantRange {
			t.Fatalf("redirect hop %d range=%q want %q", i, rg, wantRange)
		}
	}
	if got := hobSourceFail(f.st, f.targetID); got != beforeFail {
		t.Fatalf("same-origin redirect probe recorded failure: before=%d after=%d", beforeFail, got)
	}
	h.abandon("hoa2_test_done")
	hoa2WaitDone(t, h)

	var secondHits atomic.Int64
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secondHits.Add(1)
		http.Error(w, "unexpected redirect target", http.StatusBadGateway)
	}))
	t.Cleanup(second.Close)
	f2 := hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, second.URL+r.URL.Path, http.StatusFound)
	})
	before2 := hobSourceFail(f2.st, f2.targetID)
	h2 := f2.g.startHandover(context.Background(), f2.plan, nil, 0, int64(len(f2.data)), nil)
	if h2 == nil {
		t.Fatal("startHandover returned nil before cross-origin redirect denial")
	}
	hoa2WaitDone(t, h2)
	if got := secondHits.Load(); got != 0 {
		t.Fatalf("cross-origin redirect target was contacted: hits=%d", got)
	}
	if h2.state.Load() != 2 {
		t.Fatalf("cross-origin redirect probe state=%d want abandoned(2)", h2.state.Load())
	}
	hobWait(t, 3*time.Second, "cross-origin redirect failure settlement", func() bool {
		return hobSourceFail(f2.st, f2.targetID) > before2
	})
	if v, _ := h2.failCode.Load().(string); v == "" {
		t.Fatal("cross-origin redirect probe did not record a failure code")
	}
	if id := f2.g.sched.StickyFor(f2.plan.Sched()); id != 0 {
		t.Fatalf("cross-origin redirect probe created sticky for source %d", id)
	}
}

// TestHandoverProbeSlowButValidIsNeutralAbandon 校验合法但低速的目标探测不记
// 目标源失败；放弃路径必须是中性 ReleaseProbe，不写 Sticky/样本。
func TestHandoverProbeSlowButValidIsNeutralAbandon(t *testing.T) {
	gate := newHoa2Gate()
	t.Cleanup(gate.close)
	var written atomic.Int64
	var f *hobFixture
	f = hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		start, end, ok := hobStart206(w, r, f.data)
		if !ok {
			return
		}
		fl, _ := w.(http.Flusher)
		off := start
		for off <= end && written.Load() < int64(512<<10) {
			n := int64(32 << 10)
			if off+n > end+1 {
				n = end + 1 - off
			}
			if _, err := w.Write(f.data[off : off+n]); err != nil {
				return
			}
			if fl != nil {
				fl.Flush()
			}
			written.Add(n)
			off += n
			select {
			case <-time.After(120 * time.Millisecond):
			case <-r.Context().Done():
				return
			case <-gate.ch:
				return
			}
		}
		select {
		case <-r.Context().Done():
		case <-gate.ch:
		}
	})
	beforeFail := hobSourceFail(f.st, f.targetID)
	slotsBefore, bytesBefore := hoa2Budget()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	h := f.g.startHandover(ctx, f.plan, nil, 0, int64(len(f.data)), nil)
	if h == nil {
		t.Fatal("startHandover returned nil for slow valid target")
	}
	hobWait(t, 5*time.Second, "slow valid probe sample", func() bool {
		return written.Load() >= int64(512<<10)
	})
	if h.state.Load() != 0 {
		t.Fatalf("slow valid probe prematurely left PROBING: state=%d", h.state.Load())
	}
	if h.ready.Load() {
		t.Fatal("slow valid target below floor was marked ready")
	}
	if v := h.failCode.Load(); v != nil {
		t.Fatalf("slow valid probe recorded failure code %v", v)
	}
	if got := hobSourceFail(f.st, f.targetID); got != beforeFail {
		t.Fatalf("slow valid probe changed failure count: before=%d after=%d", beforeFail, got)
	}
	cancel()
	hoa2WaitDone(t, h)
	if h.state.Load() != 2 {
		t.Fatalf("slow valid probe state=%d want abandoned(2)", h.state.Load())
	}
	if v := h.failCode.Load(); v != nil {
		t.Fatalf("slow valid neutral abandon recorded failure code %v", v)
	}
	if got := hobSourceFail(f.st, f.targetID); got != beforeFail {
		t.Fatalf("slow valid neutral abandon changed failure count: before=%d after=%d", beforeFail, got)
	}
	if id := f.g.sched.StickyFor(f.plan.Sched()); id != 0 {
		t.Fatalf("slow valid neutral abandon created sticky for source %d", id)
	}
	if rows := hoa2ProxySpeedRows(t, f.st, f.targetID); rows != 0 {
		t.Fatalf("slow valid probe wrote %d proxy_speed rows", rows)
	}
	slotsAfter, bytesAfter := hoa2Budget()
	if slotsAfter != slotsBefore || bytesAfter != bytesBefore {
		t.Fatalf("slow valid abandon leaked budget: slots %d->%d bytes %d->%d",
			slotsBefore, slotsAfter, bytesBefore, bytesAfter)
	}
}

// TestHandoverProbeActiveBodyHasSingleReader 校验接管后目标 Body 仍是同一
// 实例、同一 HTTP 请求且没有第二个并发读者，字节严格连续。
func TestHandoverProbeActiveBodyHasSingleReader(t *testing.T) {
	gate := newHoa2Gate()
	t.Cleanup(gate.close)
	const total = 6 << 20
	const head = 1 << 20
	var f *hobFixture
	f = hobNewFixture(t, true, total, func(w http.ResponseWriter, r *http.Request) {
		start, end, ok := hobStart206(w, r, f.data)
		if !ok {
			return
		}
		_ = hobWriteChunks(w, f.data[start:start+head])
		select {
		case <-r.Context().Done():
			return
		case <-gate.ch:
		}
		_ = hobWriteChunks(w, f.data[start+head:end+1])
	})
	beforeFail := hobSourceFail(f.st, f.targetID)
	h := f.g.startHandover(context.Background(), f.plan, nil, 0, int64(len(f.data)), nil)
	if h == nil {
		t.Fatal("startHandover returned nil")
	}
	hobWait(t, 5*time.Second, "probe lead buffered", func() bool {
		return h.buffer.end() >= int64(hoLeadBytes)
	})
	body := h.body.Load()
	if body == nil {
		t.Fatal("probe did not publish probeSettlingBody")
	}
	if h.state.Load() != 0 {
		t.Fatalf("probe state before activation=%d want 0", h.state.Load())
	}
	off := int64(hoLeadBytes)
	out, err := h.activate(off)
	if err != nil {
		t.Fatalf("activate at %d: %v", off, err)
	}
	if h.state.Load() != 1 {
		t.Fatalf("probe state after activation=%d want 1", h.state.Load())
	}
	gate.close()
	got := append([]byte(nil), out...)
	deadline := time.After(6 * time.Second)
	for int64(len(got)) < int64(len(f.data))-off {
		select {
		case ck := <-h.ch:
			if len(ck.b) > 0 {
				got = append(got, ck.b...)
			}
			if ck.err != nil && int64(len(got)) < int64(len(f.data))-off {
				t.Fatalf("active probe ended early after %d bytes: %v", len(got), ck.err)
			}
		case <-deadline:
			t.Fatalf("active probe stalled at %d/%d tail bytes", len(got), int64(len(f.data))-off)
		}
	}
	if !bytes.Equal(got, f.data[off:]) {
		t.Fatalf("active tail bytes mismatch len=%d want=%d", len(got), int64(len(f.data))-off)
	}
	if h.body.Load() != body {
		t.Fatal("active probe replaced its Body reader instance")
	}
	if hits := f.targetHits.Load(); hits != 1 {
		t.Fatalf("active target hits=%d want 1 (single reader, no redial)", hits)
	}
	if ranges := f.hobRangeCopy(); len(ranges) != 1 {
		t.Fatalf("active target ranges=%d want 1: %v", len(ranges), ranges)
	}
	h.stopAndWait()
	if got := hobSourceFail(f.st, f.targetID); got != beforeFail {
		t.Fatalf("active single-reader probe changed failure count: before=%d after=%d", beforeFail, got)
	}
	if got := f.g.sched.LeaseHeld(f.targetID); got != 0 {
		t.Fatalf("active probe lease not released: held=%d", got)
	}
}

// TestHandoverProbeAcquiresAndReleasesHandoverLease 校验探测先取得
// KindHandover 租约，并在放弃后归还且租约计数归零。
func TestHandoverProbeAcquiresAndReleasesHandoverLease(t *testing.T) {
	gate := newHoa2Gate()
	t.Cleanup(gate.close)
	var f *hobFixture
	f = hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		start, _, ok := hobStart206(w, r, f.data)
		if !ok {
			return
		}
		_ = hobWriteChunks(w, f.data[start:start+(128<<10)])
		select {
		case <-r.Context().Done():
		case <-gate.ch:
		}
	})
	before := f.g.sched.LeaseHeld(f.targetID)
	if before != 0 {
		t.Fatalf("unexpected pre-held leases: %d", before)
	}
	h := f.g.startHandover(context.Background(), f.plan, nil, 0, int64(len(f.data)), nil)
	if h == nil {
		t.Fatal("startHandover returned nil")
	}
	if h.lease == nil {
		t.Fatal("handover probe has nil lease")
	}
	if h.lease.Kind != scheduler.KindHandover {
		t.Fatalf("probe lease kind=%v want KindHandover", h.lease.Kind)
	}
	if got := f.g.sched.LeaseHeld(f.targetID); got != before+1 {
		t.Fatalf("lease held during probe=%d want %d", got, before+1)
	}
	h.abandon("hoa2_test_release")
	hoa2WaitDone(t, h)
	if got := f.g.sched.LeaseHeld(f.targetID); got != before {
		t.Fatalf("lease held after abandon=%d want %d", got, before)
	}
	if h.state.Load() != 2 {
		t.Fatalf("abandoned probe state=%d want 2", h.state.Load())
	}
}

// TestHandoverProbeLeaseFailureAbandonsNeutrally 校验目标源名额已满时探测
// 直接中性放弃：不发请求、不记失败、不建 Sticky、不泄漏全局探测预算。
func TestHandoverProbeLeaseFailureAbandonsNeutrally(t *testing.T) {
	f := hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unexpected probe", http.StatusInternalServerError)
	})
	sched := scheduler.New(f.st, scheduler.Config{
		Enabled:       true,
		MaxCandidates: 3,
		FailCooldown:  time.Minute,
		MaxPerSource:  4,
		Admission:     "non_blocking",
	})
	f.g.SetScheduler(sched)
	held := make([]*scheduler.Lease, 0, 4)
	t.Cleanup(func() {
		for _, l := range held {
			l.Release(l.Token())
		}
	})
	for i := 0; i < 4; i++ {
		l, err := sched.AcquireLease(context.Background(), f.targetID, scheduler.KindHandover)
		if err != nil || l == nil {
			t.Fatalf("seed lease %d: lease=%v err=%v", i, l, err)
		}
		held = append(held, l)
	}
	if got := sched.LeaseHeld(f.targetID); got != 4 {
		t.Fatalf("seeded leases held=%d want 4", got)
	}
	slotsBefore, bytesBefore := hoa2Budget()
	beforeFail := hobSourceFail(f.st, f.targetID)
	h := f.g.startHandover(context.Background(), f.plan, nil, 0, int64(len(f.data)), nil)
	if h != nil {
		hoa2WaitDone(t, h)
		t.Fatalf("lease-at-cap handover returned a probe for source %d", h.cand.ID)
	}
	if hits := f.targetHits.Load(); hits != 0 {
		t.Fatalf("lease failure still sent %d target requests", hits)
	}
	if got := sched.LeaseHeld(f.targetID); got != 4 {
		t.Fatalf("lease failure changed held count=%d want 4", got)
	}
	if got := hobSourceFail(f.st, f.targetID); got != beforeFail {
		t.Fatalf("lease failure recorded source failure: before=%d after=%d", beforeFail, got)
	}
	if id := f.g.sched.StickyFor(f.plan.Sched()); id != 0 {
		t.Fatalf("lease failure created sticky for source %d", id)
	}
	slotsAfter, bytesAfter := hoa2Budget()
	if slotsAfter != slotsBefore || bytesAfter != bytesBefore {
		t.Fatalf("lease failure leaked budget: slots %d->%d bytes %d->%d",
			slotsBefore, slotsAfter, bytesBefore, bytesAfter)
	}
	for _, l := range held {
		l.Release(l.Token())
	}
	held = nil
	if got := sched.LeaseHeld(f.targetID); got != 0 {
		t.Fatalf("seed leases not fully released: held=%d", got)
	}
}

// TestHandoverProbeFailureRecordsFailureOnHealthySource 校验健康源上的真实
// 目标故障（503）通过 reportSource(false) 精确记一次失败。
func TestHandoverProbeFailureRecordsFailureOnHealthySource(t *testing.T) {
	f := hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "target down", http.StatusServiceUnavailable)
	})
	before := hobSourceFail(f.st, f.targetID)
	if before != 0 {
		t.Fatalf("target not healthy before test: fails=%d", before)
	}
	h := f.g.startHandover(context.Background(), f.plan, nil, 0, int64(len(f.data)), nil)
	if h == nil {
		t.Fatal("startHandover returned nil")
	}
	hoa2WaitDone(t, h)
	hobWait(t, 3*time.Second, "failure recorded on healthy source", func() bool {
		return hobSourceFail(f.st, f.targetID) > before
	})
	if got := hobSourceFail(f.st, f.targetID); got != before+1 {
		t.Fatalf("healthy source failure count=%d want %d", got, before+1)
	}
	if h.state.Load() != 2 {
		t.Fatalf("failed probe state=%d want abandoned(2)", h.state.Load())
	}
	if v, _ := h.failCode.Load().(string); v != "bad_response" {
		t.Fatalf("failed probe failCode=%q want bad_response", v)
	}
	if got := f.g.sched.LeaseHeld(f.targetID); got != 0 {
		t.Fatalf("failed probe leaked lease: held=%d", got)
	}
}

// TestHandoverProbeFailureDoesNotCreateSticky 校验探测真实失败只记失败与
// 冷却，不创建 Sticky，也不产生成功样本。
func TestHandoverProbeFailureDoesNotCreateSticky(t *testing.T) {
	f := hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "target down", http.StatusServiceUnavailable)
	})
	h := f.g.startHandover(context.Background(), f.plan, nil, 0, int64(len(f.data)), nil)
	if h == nil {
		t.Fatal("startHandover returned nil")
	}
	hoa2WaitDone(t, h)
	hobWait(t, 3*time.Second, "probe failure settled", func() bool {
		return hobSourceFail(f.st, f.targetID) >= 1
	})
	if id := f.g.sched.StickyFor(f.plan.Sched()); id != 0 {
		t.Fatalf("probe failure created sticky for source %d", id)
	}
	ok, neutral, fail, _, err := f.st.SourceEvents(f.targetID, 1000)
	if err != nil {
		t.Fatalf("SourceEvents: %v", err)
	}
	if fail != 1 {
		t.Fatalf("failure events=%d want 1", fail)
	}
	if ok != 0 {
		t.Fatalf("failure probe produced %d success events", ok)
	}
	_ = neutral
	if rows := hoa2ProxySpeedRows(t, f.st, f.targetID); rows != 0 {
		t.Fatalf("failure probe wrote %d proxy_speed rows", rows)
	}
}

// TestHandoverProbeSuccessDoesNotCreateStickyOrSuccessSample 校验探测已读满
// 速度样本且就绪、但未接管的阶段不得写 Sticky、成功样本或 proxy_speed。
func TestHandoverProbeSuccessDoesNotCreateStickyOrSuccessSample(t *testing.T) {
	gate := newHoa2Gate()
	t.Cleanup(gate.close)
	var f *hobFixture
	f = hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		start, _, ok := hobStart206(w, r, f.data)
		if !ok {
			return
		}
		_ = hobWriteChunks(w, f.data[start:start+(1<<20)])
		select {
		case <-r.Context().Done():
		case <-gate.ch:
		}
	})
	h := f.g.startHandover(context.Background(), f.plan, nil, 0, int64(len(f.data)), nil)
	if h == nil {
		t.Fatal("startHandover returned nil")
	}
	hobWait(t, 5*time.Second, "probe ready without activation", func() bool {
		return h.ready.Load()
	})
	ok, neutral, fail, _, err := f.st.SourceEvents(f.targetID, 1000)
	if err != nil {
		t.Fatalf("SourceEvents before abandon: %v", err)
	}
	if ok != 0 || fail != 0 {
		t.Fatalf("ready probe before abandon wrote ok=%d fail=%d events", ok, fail)
	}
	_ = neutral
	if id := f.g.sched.StickyFor(f.plan.Sched()); id != 0 {
		t.Fatalf("ready probe created sticky for source %d", id)
	}
	if rows := hoa2ProxySpeedRows(t, f.st, f.targetID); rows != 0 {
		t.Fatalf("ready probe wrote %d proxy_speed rows", rows)
	}
	h.abandon("hoa2_probe_only")
	hoa2WaitDone(t, h)
	if h.state.Load() != 2 {
		t.Fatalf("probe-only state=%d want abandoned(2)", h.state.Load())
	}
	if h.failCode.Load() != nil {
		t.Fatalf("probe-only abandon recorded failure %v", h.failCode.Load())
	}
	if id := f.g.sched.StickyFor(f.plan.Sched()); id != 0 {
		t.Fatalf("probe-only abandon created sticky for source %d", id)
	}
	if rows := hoa2ProxySpeedRows(t, f.st, f.targetID); rows != 0 {
		t.Fatalf("probe-only abandon wrote %d proxy_speed rows", rows)
	}
	ok, neutral, fail, _, err = f.st.SourceEvents(f.targetID, 1000)
	if err != nil {
		t.Fatalf("SourceEvents after abandon: %v", err)
	}
	if ok != 0 || fail != 0 {
		t.Fatalf("probe-only abandon wrote ok=%d fail=%d events", ok, fail)
	}
	_ = neutral
}

// TestHandoverAtMostOneProbePerRequest 校验同一请求探测失败后不会再次探测
// （即使旧源继续变慢/推进），目标命中数恒为 1。
func TestHandoverAtMostOneProbePerRequest(t *testing.T) {
	f := hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "target down", http.StatusServiceUnavailable)
	})
	r, cancel := hobCancelableServerReq(f.req)
	t.Cleanup(cancel)
	old := f.hobNewSlowPipe(64<<10, 110*time.Millisecond)
	t.Cleanup(func() { _ = old.Close() })
	w := newHobWriter()
	ch := f.hobRunStream(w, r, old)

	hobWait(t, 6*time.Second, "first handover probe", func() bool {
		return f.targetHits.Load() >= 1
	})
	if hits := f.targetHits.Load(); hits != 1 {
		t.Fatalf("first probe target hits=%d want 1", hits)
	}
	hobWait(t, 3*time.Second, "probe failure settlement", func() bool {
		return hobSourceFail(f.st, f.targetID) >= 1
	})
	before := w.written.Load()
	hobWait(t, 4*time.Second, "old source keeps progressing after failed probe", func() bool {
		return w.written.Load() >= before+int64(256<<10)
	})
	if hits := f.targetHits.Load(); hits != 1 {
		t.Fatalf("request issued %d probe requests want at most 1", hits)
	}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("unexpected cache publish after failed probe: %+v", e)
	}
	cancel()
	if aborted := hobAwait(t, ch); aborted != nil {
		t.Fatalf("canceling after single failed probe aborted response: %v", aborted)
	}
}

// TestBlobRequestReachesHandoverTriggerWhileLegacySwitchForbidden 校验 Blob
// 响应头提交后虽禁用旧换源，真实请求仍会到达 A1 后台探测触发点。
func TestBlobRequestReachesHandoverTriggerWhileLegacySwitchForbidden(t *testing.T) {
	f := hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "target down", http.StatusServiceUnavailable)
	})
	if f.plan.ResourceKind != adapter.ResourceBlob {
		t.Fatalf("plan resource kind=%v want blob", f.plan.ResourceKind)
	}
	r, cancel := hobCancelableServerReq(f.req)
	t.Cleanup(cancel)
	old := f.hobNewSlowPipe(64<<10, 110*time.Millisecond)
	t.Cleanup(func() { _ = old.Close() })
	w := newHobWriter()
	ch := f.hobRunStream(w, r, old)

	hobWait(t, 6*time.Second, "blob handover probe trigger", func() bool {
		return f.targetHits.Load() >= 1
	})
	if hits := f.targetHits.Load(); hits != 1 {
		t.Fatalf("blob handover target hits=%d want 1", hits)
	}
	ranges := f.hobRangeCopy()
	if len(ranges) != 1 {
		t.Fatalf("handover probe ranges=%v want exactly 1", ranges)
	}
	start, end, err := hobParseRange(ranges[0])
	if err != nil {
		t.Fatalf("handover probe range %q: %v", ranges[0], err)
	}
	if start < 0 || start >= int64(len(f.data)) || end != int64(len(f.data))-1 {
		t.Fatalf("handover probe range=%q want start in [0,%d) and end=%d", ranges[0], len(f.data), len(f.data)-1)
	}
	hobWait(t, 3*time.Second, "target failure settlement", func() bool {
		return hobSourceFail(f.st, f.targetID) >= 1
	})
	before := w.written.Load()
	hobWait(t, 4*time.Second, "old source continues after failed probe", func() bool {
		return w.written.Load() >= before+int64(64<<10)
	})
	if hits := f.targetHits.Load(); hits != 1 {
		t.Fatalf("blob handover issued extra probe requests: hits=%d", hits)
	}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("unexpected cache publish before completion: %+v", e)
	}
	cancel()
	if aborted := hobAwait(t, ch); aborted != nil {
		t.Fatalf("canceling blob stream aborted response: %v", aborted)
	}
}

// TestHandoverUnknownSpeedTargetProbedOnce 校验没有历史速度样本的目标候选
// 仍按回退顺序获得一次受限实测，且只探测一次。
func TestHandoverUnknownSpeedTargetProbedOnce(t *testing.T) {
	gate := newHoa2Gate()
	t.Cleanup(gate.close)
	var f *hobFixture
	f = hobNewFixture(t, true, 4<<20, func(w http.ResponseWriter, r *http.Request) {
		start, _, ok := hobStart206(w, r, f.data)
		if !ok {
			return
		}
		_ = hobWriteChunks(w, f.data[start:start+(128<<10)])
		select {
		case <-r.Context().Done():
		case <-gate.ch:
		}
	})
	f.g.speedProbe = func(id int64, kind string, n int) []int64 { return nil }
	h := f.g.startHandover(context.Background(), f.plan, nil, 0, int64(len(f.data)), nil)
	if h == nil {
		t.Fatal("unknown-speed target was not probed")
	}
	hobWait(t, 4*time.Second, "unknown-speed probe request", func() bool {
		return f.targetHits.Load() == 1
	})
	select {
	case <-time.After(150 * time.Millisecond):
	case <-h.done:
		t.Fatal("unknown-speed probe ended early instead of holding")
	}
	if hits := f.targetHits.Load(); hits != 1 {
		t.Fatalf("unknown-speed target probed %d times want 1", hits)
	}
	if ranges := f.hobRangeCopy(); len(ranges) != 1 {
		t.Fatalf("unknown-speed target ranges=%d want 1: %v", len(ranges), ranges)
	}
	h.abandon("hoa2_unknown_speed_done")
	hoa2WaitDone(t, h)
}

// TestOldSourceBeyondOverlapCapAbandonsProbe 校验旧源推进超过可重叠上限
// （3.5 MiB）后探测必须主动中性放弃、取消目标请求，而不是等到 ring 溢出
// 或 8s 探测超时。
func TestOldSourceBeyondOverlapCapAbandonsProbe(t *testing.T) {
	const chunk = 64 << 10
	gate := newHoa2Gate()
	t.Cleanup(gate.close)
	targetCanceled := make(chan struct{}, 1)
	var f *hobFixture
	f = hobNewFixture(t, true, 10<<20, func(w http.ResponseWriter, r *http.Request) {
		start, _, ok := hobStart206(w, r, f.data)
		if !ok {
			return
		}
		_ = hobWriteChunks(w, f.data[start:start+chunk])
		select {
		case <-r.Context().Done():
			select {
			case targetCanceled <- struct{}{}:
			default:
			}
		case <-gate.ch:
		}
	})
	r, cancel := hobCancelableServerReq(f.req)
	t.Cleanup(cancel)
	old := f.hobNewSlowPipe(64<<10, 80*time.Millisecond)
	t.Cleanup(func() { _ = old.Close() })
	w := newHobWriter()
	ch := f.hobRunStream(w, r, old)

	hobWait(t, 8*time.Second, "probe starts on slow old source", func() bool {
		return f.targetHits.Load() >= 1
	})
	select {
	case <-targetCanceled:
	case <-time.After(9 * time.Second):
		t.Fatalf("probe was not abandoned after old source exceeded overlap cap (cap=%d)", hoMaxOverlap)
	}
	if e, _ := f.st.CacheGet(f.plan.CacheKey); e != nil {
		t.Fatalf("unexpected cache publish beyond overlap cap: %+v", e)
	}
	cancel()
	if aborted := hobAwait(t, ch); aborted != nil {
		t.Fatalf("canceling stream after overlap-cap abandon aborted response: %v", aborted)
	}
}
