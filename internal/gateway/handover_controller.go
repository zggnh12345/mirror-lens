package gateway

// 3.5.37 P1-b：单流 A1 前沿交接控制器。
//
// 本文件从 streamBody 抽出 maybeStartHO / tryCompleteHO 的判定与全部可变状态，
// 只抽逻辑不改行为：速度门槛、资格谓词、重试门闩、hoMaxOverlap 与两道速度/
// 两套样本门槛均原样保留。控制器通过三类显式线接口与供数主循环交互：
//
//   - handoverObservation：观测输入（只读，不含任何写句柄）
//   - handoverCommands：控制命令（控制器 → 主循环，仅传标量元数据与启动探测）
//   - handoverEvents：异步事件（探测 worker → 控制器/交付循环，只读状态与块通道）
//
// 控制器不持有 http.ResponseWriter、Recovery Session、临时文件或 Worker 可写引用。
// 线性化点按任务书 §3.2 统一为 HANDOVER_COMMIT（旧代写入停止、前沿固定、
// 恢复会话与双前沿一致性确认），ho.activate() 只属于 HANDOVER_PREPARE 阶段。

import (
	"context"
	"io"
	"log"
	"net/http"
	"sync"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/logging"
)

// readerGen 从 streamBody 迁至包级，供控制器与主循环的代次登记共用。
type readerGen struct {
	id       uint64
	body     io.ReadCloser
	cancel   context.CancelFunc
	stop     chan struct{}
	stopOnce sync.Once
	done     chan struct{}
	ch       chan upChunk
}

// 六态交接状态机（§3.2），用于显式标注控制器迁移点。
const (
	hoStateNormal        = "NORMAL"
	hoStatePrepare       = "HANDOVER_PREPARE"
	hoStateFreeze        = "HANDOVER_FREEZE"
	hoStateDrain         = "HANDOVER_DRAIN"
	hoStateCommit        = "HANDOVER_COMMIT"
	hoStateNewGeneration = "NEW_GENERATION"
)

// handoverEligibility 是 blobHandoverEligible 谓词所需的只读观测输入。
type handoverEligibility struct {
	BlobIntegrity                 bool
	RecoveryOwned                 bool
	RecoveryHealthy               bool // rec != nil && !rec.failed && !rec.completed
	Have                          int64
	Cacheable                     bool
	RecoveryCacheControlForbidden bool
	PartialMetaPresent            bool // pm != nil
}

// handoverRecoveryView 是恢复前沿的只读视图（不含 Recovery Session 引用）。
type handoverRecoveryView struct {
	Present bool
	Healthy bool // !failed && !completed
	Have    int64
}

// handoverObservation 是观测输入线：主循环向控制器提供当前只读状态。
type handoverObservation interface {
	Sent() int64
	Exhausted() bool
	CrossSource() bool
	Eligibility() handoverEligibility
	Recovery() handoverRecoveryView
	Bucket(t *fetchTarget) int
}

// handoverRecoveryMeta 是恢复来源元数据的纯标量载荷，控制器不接触 Session。
type handoverRecoveryMeta struct {
	Mixed          bool
	LastSourceKind string
	LastSourceID   int64
	LastEndpointID int64
}

// handoverCommands 是控制命令线：控制器向主循环发出的唯一两类副作用。
type handoverCommands interface {
	StartProbe(ctx context.Context, plan *adapter.Plan, cur *fetchTarget, probeOffset, total int64, sw *streamWatch) *handoverProbe
	UpdateRecoveryMeta(meta handoverRecoveryMeta)
}

// handoverEvents 是异步事件线：后台探测 worker 的状态与块事件（只读）。
type handoverEvents interface {
	State() int32
	Ready() bool
	Chunks() <-chan upChunk
	Done() <-chan struct{}
}

// probeEventView 把 *handoverProbe 适配为只读异步事件线。
type probeEventView struct {
	h *handoverProbe
}

func (v probeEventView) State() int32           { return v.h.state.Load() }
func (v probeEventView) Ready() bool            { return v.h.ready.Load() }
func (v probeEventView) Chunks() <-chan upChunk { return v.h.ch }
func (v probeEventView) Done() <-chan struct{}  { return v.h.done }

// streamHandoverObservation / streamHandoverCommands 是 stream.go 的接线适配器；
// 只提供只读观测与受限命令，全部决策与状态归控制器所有。
type streamHandoverObservation struct {
	sent        func() int64
	exhausted   func() bool
	crossSource func() bool
	eligibility func() handoverEligibility
	recovery    func() handoverRecoveryView
	bucket      func(*fetchTarget) int
}

func (o streamHandoverObservation) Sent() int64                      { return o.sent() }
func (o streamHandoverObservation) Exhausted() bool                  { return o.exhausted() }
func (o streamHandoverObservation) CrossSource() bool                { return o.crossSource() }
func (o streamHandoverObservation) Eligibility() handoverEligibility { return o.eligibility() }
func (o streamHandoverObservation) Recovery() handoverRecoveryView   { return o.recovery() }
func (o streamHandoverObservation) Bucket(t *fetchTarget) int        { return o.bucket(t) }

type streamHandoverCommands struct {
	startProbe         func(context.Context, *adapter.Plan, *fetchTarget, int64, int64, *streamWatch) *handoverProbe
	updateRecoveryMeta func(handoverRecoveryMeta)
}

func (c streamHandoverCommands) StartProbe(ctx context.Context, plan *adapter.Plan, cur *fetchTarget, probeOffset, total int64, sw *streamWatch) *handoverProbe {
	return c.startProbe(ctx, plan, cur, probeOffset, total, sw)
}
func (c streamHandoverCommands) UpdateRecoveryMeta(meta handoverRecoveryMeta) {
	c.updateRecoveryMeta(meta)
}

// handoverController 持有 G0-A §4 清单中全部 26 项隐式状态的控制器侧状态与写权限。
type handoverController struct {
	gw          *Gateway            // #1 g
	ctx         context.Context     // #2 r.Context()
	method      string              // #2 r.Method
	rangeHeader string              // #2 r.Header.Get("Range")
	plan        *adapter.Plan       // #3（Upstream/Source 写归控制器）
	tgt         *fetchTarget        // #4
	total       int64               // #6
	sw          *streamWatch        // #7（afterSwitch 归控制器）
	ho          *handoverProbe      // #8
	hoTried     bool                // #9 一次性门闩
	pendingHO   []byte              // #14
	up          chan upChunk        // #15
	currentGen  *readerGen          // #16
	gens        []*readerGen        // #17
	genSeq      uint64              // #18
	win         *sampleWindow       // #19
	obs         handoverObservation // #5/#11/#12/#13/#20-#25 只读输入
	cmds        handoverCommands    // 控制命令
	events      handoverEvents      // #8 异步事件
	state       string
}

func newHandoverController(
	gw *Gateway, r *http.Request, plan *adapter.Plan, initTgt *fetchTarget,
	total int64, win *sampleWindow, sw *streamWatch,
	obs handoverObservation, cmds handoverCommands,
) *handoverController {
	return &handoverController{
		gw: gw, ctx: r.Context(), method: r.Method, rangeHeader: r.Header.Get("Range"),
		plan: plan, tgt: initTgt, total: total, win: win, sw: sw,
		obs: obs, cmds: cmds, state: hoStateNormal,
	}
}

// Watch / Win 暴露共享测速对象的受控访问，供主循环其他非交接路径使用。
func (c *handoverController) Watch() *streamWatch { return c.sw }
func (c *handoverController) Win() *sampleWindow  { return c.win }
func (c *handoverController) Target() *fetchTarget {
	if c == nil {
		return nil
	}
	return c.tgt
}
func (c *handoverController) State() string {
	if c == nil {
		return hoStateNormal
	}
	return c.state
}
func (c *handoverController) SetTarget(t *fetchTarget) { c.tgt = t }
func (c *handoverController) SetPlanSource(t *fetchTarget) {
	if t != nil && t.c != nil {
		c.plan.Upstream = t.u
		c.plan.Source = t.c.Name
	}
}
func (c *handoverController) SetWinBucket() {
	c.win.bucket = c.gw.streamBucket(c.tgt)
}

// blobHandoverEligible 精确保留原准入谓词（G0-A §6.7）。
func (c *handoverController) blobHandoverEligible() bool {
	e := c.obs.Eligibility()
	return e.BlobIntegrity && e.RecoveryOwned && e.RecoveryHealthy &&
		c.plan.ResourceKind == adapter.ResourceBlob && e.Have == 0 && c.total > 0 &&
		e.Cacheable && !e.RecoveryCacheControlForbidden && !e.PartialMetaPresent &&
		!c.gw.lowDisk() && c.method == http.MethodGet && c.rangeHeader == ""
}

// MaybeStart 是原 maybeStartHO 的控制器化实现：判慢、进度闸门、资格与一次性门闩不变。
func (c *handoverController) MaybeStart() {
	if !c.gw.zeroStallHandover || c.hoTried || c.ho != nil || !c.blobHandoverEligible() || c.obs.Exhausted() {
		return
	}
	if !c.sw.slowMeasured() || !c.sw.handoverProgressAllowed(c.obs.Sent(), c.total) {
		return
	}
	c.hoTried = true
	c.state = hoStatePrepare
	h := c.cmds.StartProbe(c.ctx, c.plan, c.tgt, c.obs.Sent(), c.total, c.sw)
	c.ho = h
	if h != nil {
		c.events = probeEventView{h: h}
	}
}

// TryComplete 是原 tryCompleteHO 的控制器化实现，只能在主事件循环、
// 完整 writeChunk 返回后的安全边界调用。
func (c *handoverController) TryComplete() bool {
	if c.ho == nil || c.events == nil {
		return false
	}
	sent := c.obs.Sent()
	if c.events.State() == 0 && sent-c.ho.probeOffset > hoMaxOverlap {
		c.ho.abandon("overlap_cap")
		return false
	}
	if c.events.State() != 0 || !c.events.Ready() {
		return false
	}
	rec := c.obs.Recovery()
	if !rec.Present || !rec.Healthy || rec.Have != sent || c.obs.CrossSource() || c.tgt == nil {
		return false
	}
	curKB, _ := c.sw.sample()
	handoverOffset := rec.Have
	// 完成路径两道门槛：readyFor→speedOK 保留 max(baseBps, currentBps*1.2)
	// 与 hoMinSpeedSample；worker 侧 ready 置位仍只用 baseBps。
	if !c.ho.readyFor(c.ho.ring, handoverOffset, curKB*1024) {
		return false
	}
	// HANDOVER_PREPARE：activate 只取得缓冲所有权，不是接管完成点（§3.2）。
	pending, err := c.ho.activate(handoverOffset)
	if err != nil {
		c.ho.stopAndWait()
		return false
	}
	// HANDOVER_FREEZE / HANDOVER_DRAIN：单流主循环是唯一写入者，在完整
	// writeChunk 后的安全边界同步关闭旧代（cancel/Close），无并发写入待排空；
	// 旧代 reader goroutine 的退出由 streamBody 退出屏障 waitAllReaderGens 等待。
	c.state = hoStateFreeze
	c.invalidateCurrentGen()
	c.state = hoStateDrain

	// HANDOVER_COMMIT（线性化点，§3.2）：旧代写入停止、前沿固定为
	// handoverOffset（== rec.Have == sent）、恢复会话与双前沿一致性确认。
	c.state = hoStateCommit
	c.tgt = &c.ho.target
	if c.ho.cand != nil {
		c.tgt.c = c.ho.cand
	}
	c.SetPlanSource(c.tgt)
	c.win.restart(handoverOffset)
	c.SetWinBucket()
	c.sw.afterSwitch()
	// 首个目标正文块进入 writeChunk 前更新恢复来源元数据（仅标量命令）。
	c.cmds.UpdateRecoveryMeta(handoverRecoveryMeta{
		Mixed:          true,
		LastSourceKind: recoverySourceKind(*c.tgt),
		LastSourceID:   sourceIDFor(*c.tgt),
		LastEndpointID: sourceIDFor(*c.tgt),
	})
	c.pendingHO = pending
	c.up = c.ho.ch
	// 接管后的目标 reader 纳入同一 generation 注册表，退出屏障才能
	// cancel/Close 并等待它，避免 Release 早于 worker 退出。
	c.genSeq++
	c.gens = append(c.gens, &readerGen{
		id: c.genSeq, body: c.ho.body.Load(), cancel: c.ho.cancel,
		stop: make(chan struct{}), done: c.ho.done, ch: c.ho.ch,
	})
	c.currentGen = c.gens[len(c.gens)-1]
	c.state = hoStateNewGeneration
	log.Printf("后台交接接管 source=%s offset=%d lead=%d", logging.SanitizeKey(c.tgt.c.Name), handoverOffset, c.ho.buffer.end()-handoverOffset)
	return true
}

func (c *handoverController) closeGenStop(g *readerGen) {
	g.stopOnce.Do(func() { close(g.stop) })
}

func (c *handoverController) invalidateCurrentGen() {
	if c.currentGen == nil {
		return
	}
	c.closeGenStop(c.currentGen)
	if c.currentGen.cancel != nil {
		c.currentGen.cancel()
	}
	if c.currentGen.body != nil {
		_ = c.currentGen.body.Close()
	}
	c.currentGen = nil
}

func (c *handoverController) CloseGenStop(g *readerGen) {
	if c == nil {
		return
	}
	c.closeGenStop(g)
}

func (c *handoverController) CloseAllReaderGens() {
	if c == nil {
		return
	}
	for _, g := range c.gens {
		c.closeGenStop(g)
		if g.cancel != nil {
			g.cancel()
		}
		if g.body != nil {
			_ = g.body.Close()
		}
	}
}

func (c *handoverController) WaitAllReaderGens() {
	if c == nil {
		return
	}
	for _, g := range c.gens {
		<-g.done // 阻塞等待；超时不是 goroutine 已退出的证明
	}
}

// PrepareReader 在 restartReader 中接线：失效旧代、切换 up 通道、按原资格登记新代。
func (c *handoverController) PrepareReader(register bool, body io.ReadCloser, stop, done chan struct{}, up chan upChunk) {
	c.invalidateCurrentGen()
	c.up = up
	if register {
		c.genSeq++
		gen := &readerGen{id: c.genSeq, body: body, stop: stop, done: done, ch: up}
		c.gens = append(c.gens, gen)
		c.currentGen = gen
	}
}

// NextPendingHO 按 hoChunk 上限取出下一段接管缓冲字节并推进偏移。
func (c *handoverController) NextPendingHO(max int) []byte {
	if len(c.pendingHO) == 0 {
		return nil
	}
	n := len(c.pendingHO)
	if n > max {
		n = max
	}
	pending := c.pendingHO[:n]
	c.pendingHO = c.pendingHO[n:]
	return pending
}

// Up 返回只读块事件通道（原 up 变量）。
func (c *handoverController) Up() <-chan upChunk { return c.up }

func (c *handoverController) CloseUp() { c.up = nil }

// AppendRing 在完整 writeChunk 成功后追加重叠 ring；ring 出错时中性放弃探测。
func (c *handoverController) AppendRing(off int64, b []byte) {
	if c.ho == nil || c.events == nil || c.events.State() != 0 {
		return
	}
	if rerr := c.ho.ring.append(off, b); rerr != nil {
		c.ho.stopAndWait()
	}
}

func (c *handoverController) StopProbe() {
	if c == nil || c.ho == nil {
		return
	}
	c.ho.stopAndWait()
}

func (c *handoverController) ReleaseLease() {
	if c == nil || c.ho == nil {
		return
	}
	c.ho.releaseLeaseOnce()
}
