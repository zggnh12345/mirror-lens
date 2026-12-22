package gateway

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/cache"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
)

// handoverController 必须持有三类显式线接口，且不得持有供数/恢复/临时写句柄。
func TestHandoverControllerWireInterfacesAndOwnership(t *testing.T) {
	ct := reflect.TypeOf(handoverController{})
	for _, field := range []string{
		"gw", "ctx", "method", "rangeHeader", "plan", "tgt", "total", "sw", "ho",
		"hoTried", "pendingHO", "up", "currentGen", "gens", "genSeq", "win",
		"obs", "cmds", "events", "state",
	} {
		if _, ok := ct.FieldByName(field); !ok {
			t.Errorf("handoverController missing migrated state field %q", field)
		}
	}
	var _ handoverObservation = streamHandoverObservation{}
	var _ handoverCommands = streamHandoverCommands{}
	var _ handoverEvents = streamHandoverProbeLine{}
	var _ handoverProbeLine = streamHandoverProbeLine{}
	if reflect.TypeOf((*handoverObservation)(nil)).Elem() == reflect.TypeOf((*handoverCommands)(nil)).Elem() ||
		reflect.TypeOf((*handoverObservation)(nil)).Elem() == reflect.TypeOf((*handoverEvents)(nil)).Elem() ||
		reflect.TypeOf((*handoverCommands)(nil)).Elem() == reflect.TypeOf((*handoverEvents)(nil)).Elem() {
		t.Fatal("three wire interfaces must be distinct")
	}
	forbidden := []reflect.Type{
		reflect.TypeOf((*http.ResponseWriter)(nil)).Elem(),
		reflect.TypeOf((*cache.RecoverySession)(nil)),
	}
	for i := 0; i < ct.NumField(); i++ {
		f := ct.Field(i)
		for _, bad := range forbidden {
			if f.Type == bad || (bad.Kind() == reflect.Interface && f.Type.Implements(bad)) {
				t.Errorf("controller holds forbidden type %v in field %s", f.Type, f.Name)
			}
		}
		if f.Type.Kind() == reflect.Chan && f.Type.ChanDir() == reflect.SendDir {
			t.Errorf("controller holds writable channel in field %s", f.Name)
		}
	}
}

type hcObs struct {
	sent        int64
	exhausted   bool
	crossSource bool
	eligibility handoverEligibility
	recovery    handoverRecoveryView
	bucket      int
}

func (o hcObs) Sent() int64                      { return o.sent }
func (o hcObs) Exhausted() bool                  { return o.exhausted }
func (o hcObs) CrossSource() bool                { return o.crossSource }
func (o hcObs) Eligibility() handoverEligibility { return o.eligibility }
func (o hcObs) Recovery() handoverRecoveryView   { return o.recovery }
func (o hcObs) Bucket(*fetchTarget) int          { return o.bucket }

type hcCmds struct {
	starts int
	metas  []handoverRecoveryMeta
}

func (c *hcCmds) StartProbe(context.Context, *adapter.Plan, *fetchTarget, int64, int64, *streamWatch) handoverProbeLine {
	c.starts++
	return nil
}
func (c *hcCmds) UpdateRecoveryMeta(m handoverRecoveryMeta) { c.metas = append(c.metas, m) }

func newHCObservation(sent, total int64) hcObs {
	return hcObs{
		sent: sent,
		eligibility: handoverEligibility{
			BlobIntegrity: true, RecoveryOwned: true, RecoveryHealthy: true,
			Have: 0, Cacheable: true, RecoveryCacheControlForbidden: false, PartialMetaPresent: false,
		},
		recovery: handoverRecoveryView{Present: true, Healthy: true, Have: sent},
	}
}

func newHCTestController(obs hcObs, cmds handoverCommands, total int64) *handoverController {
	sw := &streamWatch{window: time.Second, limitKB: 1 << 30, minFile: 0, winStart: time.Now().Add(-2 * time.Second), lastAt: time.Now()}
	win := &sampleWindow{at: time.Now(), base: obs.sent, bucket: 1}
	r, _ := http.NewRequest(http.MethodGet, "http://example.test/v2/a/blobs/sha256:abc", nil)
	gw := &Gateway{zeroStallHandover: true}
	plan := &adapter.Plan{ResourceKind: adapter.ResourceBlob}
	oldURL, _ := url.Parse("http://old")
	return newHandoverController(gw, r, plan, &fetchTarget{u: oldURL}, total, win, sw, obs, cmds)
}

// 判慢、进度闸门、资格与一次性门闩逐项保留，同一请求最多发起一次探测。
func TestHandoverControllerMaybeStartGates(t *testing.T) {
	const total = 1 << 20
	obs := newHCObservation(64<<10, total)
	cmds := &hcCmds{}
	c := newHCTestController(obs, cmds, total)

	c.MaybeStart()
	if cmds.starts != 1 || !c.hoTried || c.State() != hoStatePrepare {
		t.Fatalf("expected one probe start, got starts=%d hoTried=%v state=%s", cmds.starts, c.hoTried, c.State())
	}
	for i := 0; i < 3; i++ {
		c.MaybeStart()
	}
	if cmds.starts != 1 {
		t.Fatalf("hoTried latch failed: starts=%d", cmds.starts)
	}

	// 进度闸门 0.8*total 与零慢速测量均不得启动探测。
	c2 := newHCTestController(obs, &hcCmds{}, total)
	c2.sw.window = 10 * time.Second
	c2.MaybeStart()
	if c2.hoTried {
		t.Fatal("progress gate / slowMeasured must block probe")
	}
	c3 := newHCTestController(newHCObservation(total*9/10, total), &hcCmds{}, total)
	c3.MaybeStart()
	if c3.hoTried {
		t.Fatal("0.8x total progress gate must block probe")
	}
	c4 := newHCTestController(obs, &hcCmds{}, total)
	c4.obs = hcObs{sent: 64 << 10, exhausted: true, eligibility: obs.eligibility, recovery: obs.recovery}
	c4.MaybeStart()
	if c4.hoTried {
		t.Fatal("exhausted scope must block probe")
	}
	c5 := newHCTestController(obs, &hcCmds{}, total)
	c5.gw.zeroStallHandover = false
	c5.MaybeStart()
	if c5.hoTried {
		t.Fatal("disabled switch must block probe")
	}
}

// 接管线性化点位于 HANDOVER_COMMIT；ho.activate() 仅属 PREPARE。
func TestHandoverControllerTryCompleteLinearization(t *testing.T) {
	const handoverOffset = int64(64 << 10)
	const lead = hoLeadBytes
	payload := make([]byte, handoverOffset+lead)
	for i := range payload {
		payload[i] = byte(i % 251)
	}
	ring := newOverlapRing(0)
	if err := ring.append(0, payload[:handoverOffset]); err != nil {
		t.Fatal(err)
	}
	buf := newProbeBuffer(0)
	if err := buf.append(0, payload); err != nil {
		t.Fatal(err)
	}
	var cancelCalled atomic.Bool
	ch := make(chan upChunk, 4)
	targetURL, _ := url.Parse("http://target")
	h := &handoverProbe{
		probeOffset: 0, total: int64(len(payload)), buffer: buf, ring: ring,
		ch: ch, done: make(chan struct{}), baseBps: hoFloorBps,
		cand:   &scheduler.Candidate{ID: 7, Name: "target"},
		target: fetchTarget{u: targetURL, c: &scheduler.Candidate{ID: 7, Name: "target"}},
		cancel: func() { cancelCalled.Store(true) },
	}
	h.body.Store(&probeSettlingBody{ReadCloser: http.NoBody, done: true})
	h.speedBps.Store(4 * hoFloorBps)
	h.bytes.Store(hoMinSpeedSample)
	h.ready.Store(true)

	obs := newHCObservation(handoverOffset, int64(len(payload)))
	cmds := &hcCmds{}
	c := newHCTestController(obs, cmds, int64(len(payload)))
	oldStop := make(chan struct{})
	oldDone := make(chan struct{})
	c.PrepareReader(true, http.NoBody, oldStop, oldDone, make(chan upChunk, 1))
	c.currentGen.cancel = func() { cancelCalled.Store(true) }
	probeLine := streamHandoverProbeLine{h: h}
	c.ho = probeLine
	c.events = probeLine
	c.state = hoStatePrepare
	// 旧代 reader 退出后 DRAIN 屏障才放行；TryComplete 在 COMMIT 前显式等这里。
	close(oldDone)

	if !c.TryComplete() {
		t.Fatal("TryComplete must commit when all gates and activate succeed")
	}
	if c.State() != hoStateNewGeneration {
		t.Fatalf("state=%s want NEW_GENERATION", c.State())
	}
	if !cancelCalled.Load() {
		t.Fatal("old generation cancel must be called at FREEZE")
	}
	select {
	case <-oldStop:
	default:
		t.Fatal("old generation stop must be closed")
	}
	if c.Target() == nil || c.Target().u != targetURL || c.plan.Upstream != targetURL || c.plan.Source != "target" {
		t.Fatalf("target/plan metadata not switched: tgt=%+v plan=%+v", c.Target(), c.plan)
	}
	if c.win.base != handoverOffset {
		t.Fatalf("win.base=%d want %d", c.win.base, handoverOffset)
	}
	if len(cmds.metas) != 1 || !cmds.metas[0].Mixed || cmds.metas[0].LastSourceKind != "candidate" ||
		cmds.metas[0].LastSourceID != 7 || cmds.metas[0].LastEndpointID != 7 {
		t.Fatalf("recovery meta update mismatch: %+v", cmds.metas)
	}
	if len(c.NextPendingHO(hoChunk)) != hoChunk {
		t.Fatal("pendingHO must carry lead bytes in <=hoChunk slices")
	}
	if c.Up() != (<-chan upChunk)(ch) || c.currentGen == nil || c.currentGen.id != 2 || len(c.gens) != 2 {
		t.Fatalf("up / generation registry mismatch: up=%v currentGen=%+v gens=%d", c.Up(), c.currentGen, len(c.gens))
	}
	if c.TryComplete() {
		t.Fatal("commit must not re-enter")
	}
	close(h.done)
	c.CloseAllReaderGens()
	c.WaitAllReaderGens()
}

func TestHandoverControllerNextPendingHOAndOverlapCap(t *testing.T) {
	c := &handoverController{pendingHO: make([]byte, hoChunk+17)}
	if got := c.NextPendingHO(hoChunk); len(got) != hoChunk {
		t.Fatalf("first slice=%d want %d", len(got), hoChunk)
	}
	if got := c.NextPendingHO(hoChunk); len(got) != 17 {
		t.Fatalf("second slice=%d want 17", len(got))
	}
	if got := c.NextPendingHO(hoChunk); got != nil {
		t.Fatalf("drained slice=%v want nil", got)
	}
	// 超过 hoMaxOverlap 时探测必须中性放弃，不进入提交。
	h := &handoverProbe{
		probeOffset: 0, cancel: func() {}, buffer: newProbeBuffer(0),
		cand: &scheduler.Candidate{ID: 8, Name: "target"},
	}
	probeLine := streamHandoverProbeLine{h: h}
	c.ho = probeLine
	c.events = probeLine
	c.state = hoStatePrepare
	c.obs = hcObs{sent: hoMaxOverlap + 1}
	c.TryComplete()
	if h.state.Load() != 2 {
		t.Fatalf("overlap cap must abandon probe, state=%d", h.state.Load())
	}
}

// T07（任务书 §7.2）：探测成功但旧代超时不得提前截断/启动新代；线性化点在
// DRAIN 之后。用 fake clock + onDrainWait 阻塞注入触发超时，不 sleep 等满 30s。
func TestProbeSuccessDrainTimeoutNoEarlyCommit(t *testing.T) {
	const handoverOffset = int64(64 << 10)
	const lead = hoLeadBytes
	payload := make([]byte, handoverOffset+lead)
	for i := range payload {
		payload[i] = byte(i % 251)
	}
	ring := newOverlapRing(0)
	if err := ring.append(0, payload[:handoverOffset]); err != nil {
		t.Fatal(err)
	}
	buf := newProbeBuffer(0)
	if err := buf.append(0, payload); err != nil {
		t.Fatal(err)
	}
	targetURL, _ := url.Parse("http://target")
	h := &handoverProbe{
		probeOffset: 0, total: int64(len(payload)), buffer: buf, ring: ring,
		ch: make(chan upChunk, 4), done: make(chan struct{}), baseBps: hoFloorBps,
		cand:   &scheduler.Candidate{ID: 9, Name: "target"},
		target: fetchTarget{u: targetURL, c: &scheduler.Candidate{ID: 9, Name: "target"}},
		cancel: func() {},
	}
	h.body.Store(&probeSettlingBody{ReadCloser: http.NoBody, done: true})
	h.speedBps.Store(4 * hoFloorBps)
	h.bytes.Store(hoMinSpeedSample)
	h.ready.Store(true)

	obs := newHCObservation(handoverOffset, int64(len(payload)))
	c := newHCTestController(obs, &hcCmds{}, int64(len(payload)))
	oldStop := make(chan struct{})
	oldDone := make(chan struct{}) // 故意不关闭：旧代全部写入仍活跃
	c.PrepareReader(true, http.NoBody, oldStop, oldDone, make(chan upChunk, 1))
	before := c.Target()
	probeLine := streamHandoverProbeLine{h: h}
	c.ho = probeLine
	c.events = probeLine
	c.state = hoStatePrepare

	// fake clock 起点固定在 FREEZE；onDrainWait 是注入等待点，推进时钟越过阈值。
	base := time.Unix(1700000000, 0)
	now := base
	c.now = func() time.Time { return now }
	c.drainTimeout = 50 * time.Millisecond
	c.beginWrite() // 真实准入计数：构造「旧代仍活跃」的超时场景
	c.onDrainWait = func() { now = now.Add(c.drainTimeout + time.Second) }
	// 生产默认即真实屏障（§3.2/§3.3）：显式等 <-oldGen.done + fake clock 超时。
	if c.drain == nil {
		t.Fatal("production default drain must be wired")
	}

	if c.TryComplete() {
		t.Fatal("drain timeout must not COMMIT")
	}
	if c.State() != hoStateQuarantined {
		t.Fatalf("state=%s want QUARANTINED", c.State())
	}
	if c.Target() != before {
		t.Fatal("target must not switch before COMMIT")
	}
	if len(c.gens) != 1 || c.currentGen != nil || len(c.NextPendingHO(hoChunk)) != 0 {
		t.Fatalf("no new generation/pending bytes on quarantine: gens=%d cur=%v", len(c.gens), c.currentGen)
	}
	if !c.freezeAt.Equal(base) {
		t.Fatalf("freezeAt=%v want fake clock at FREEZE entry", c.freezeAt)
	}
	// QUARANTINED 后准入保持关闭：新写入被拒（§3.4），且不 COMMIT。
	if err := c.beginWrite(); err == nil {
		t.Fatal("beginWrite after QUARANTINED must be rejected")
	}
	c.endWrite()
	close(oldDone)
	close(h.done)
}
