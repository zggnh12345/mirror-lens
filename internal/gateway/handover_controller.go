package gateway

// 3.5.37 P1-b 整改：单流 A1 前沿交接控制器。
//
// 本文件从 streamBody 抽出 maybeStartHO / tryCompleteHO 的判定与全部可变状态，
// 只抽逻辑不改行为：速度门槛、资格谓词、重试门闩、hoMaxOverlap 与两道速度/
// 两套样本门槛均原样保留。控制器通过三类显式线接口与供数主循环交互：
//
//   - handoverObservation：观测输入（只读，不含任何写句柄）
//   - handoverCommands：控制命令（控制器 → 主循环，仅传标量元数据与启动探测）
//   - handoverEvents：异步事件（探测 worker → 控制器/交付循环，只读快照与块通道）
//
// 控制器不持有 http.ResponseWriter、Recovery Session、临时文件或 Worker 可写引用；
// 对 probe 的全部读写收敛到 handoverProbeLine 接口，具体 worker 句柄类型
// 只存在于 stream.go 的接线适配器中（本文件不出现该具体类型）。
// 线性化点按任务书 §3.2 统一为 HANDOVER_COMMIT：FREEZE 关准入 → DRAIN 真实
// 等待旧代 done + activeWrites==0 →（超时进 QUARANTINED）→ COMMIT。
// ho.Activate() 只属于 FREEZE 临界区内取得缓冲所有权，不是接管完成点。

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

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
	done     <-chan struct{}
	ch       chan upChunk
}

// 六态交接状态机（§3.2）+ §3.3 的 QUARANTINED 终态。
const (
	hoStateNormal        = "NORMAL"
	hoStatePrepare       = "HANDOVER_PREPARE"
	hoStateFreeze        = "HANDOVER_FREEZE"
	hoStateDrain         = "HANDOVER_DRAIN"
	hoStateCommit        = "HANDOVER_COMMIT"
	hoStateNewGeneration = "NEW_GENERATION"
	hoStateQuarantined   = "QUARANTINED"

	// drainTimeoutDefault 是 §3.3 冻结值 30s；生产构造强制此值，
	// 测试可经 drainTimeout 字段注入更小阈值（禁止 sleep 等满 30s）。
	drainTimeoutDefault = 30 * time.Second
	// drainPollInterval 只用于生产真实时钟下的有界轮询；fake clock 测试
	// 通过 onDrainWait / now 注入推进，不依赖此间隔。
	drainPollInterval = 20 * time.Millisecond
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

// handoverCommands 是控制命令线：控制器向主循环发出的受限副作用。
// StartProbe 返回 probe 线接口而非具体 worker 类型：具体句柄只留在
// stream.go 的接线适配器里。
type handoverCommands interface {
	StartProbe(ctx context.Context, plan *adapter.Plan, cur *fetchTarget, probeOffset, total int64, sw *streamWatch) handoverProbeLine
	UpdateRecoveryMeta(meta handoverRecoveryMeta)
}

// handoverEvents 是异步事件线：后台探测 worker 的只读状态快照与块事件。
type handoverEvents interface {
	State() int32
	Ready() bool
	Chunks() <-chan upChunk
	Done() <-chan struct{}
	ProbeOffset() int64
	BufferEnd() int64
	Target() *fetchTarget
	Body() io.ReadCloser
	Cancel() context.CancelFunc
}

// handoverProbeLine 是控制器对 probe 的唯一交互面：只读快照（含事件线）
// 加受限命令。具体实现 streamHandoverProbeLine 在 stream.go 接线侧，
// 控制器只依赖此接口，不出现具体 worker 句柄类型。
type handoverProbeLine interface {
	handoverEvents
	ReadyFor(handoverOffset, currentBps int64) bool
	Activate(handoverOffset int64) ([]byte, error)
	Abandon(reason string)
	StopAndWait()
	AppendRing(off int64, b []byte) error
	ReleaseLease()
}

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
	startProbe         func(context.Context, *adapter.Plan, *fetchTarget, int64, int64, *streamWatch) handoverProbeLine
	updateRecoveryMeta func(handoverRecoveryMeta)
}

func (c streamHandoverCommands) StartProbe(ctx context.Context, plan *adapter.Plan, cur *fetchTarget, probeOffset, total int64, sw *streamWatch) handoverProbeLine {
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
	ho          handoverProbeLine   // #8 probe 线接口（非具体 worker 类型）
	hoTried     bool                // #9 一次性门闩
	pendingHO   []byte              // #14
	up          <-chan upChunk      // #15 只读块通道
	currentGen  *readerGen          // #16
	gens        []*readerGen        // #17
	genSeq      uint64              // #18
	win         *sampleWindow       // #19
	obs         handoverObservation // #5/#11/#12/#13/#20-#25 只读输入
	cmds        handoverCommands    // 控制命令
	events      handoverEvents      // #8 异步事件线（probe 线的只读视图）
	state       string

	// P1-3：register=false 的非代次 reader 句柄归控制器，PrepareReader 接管关闭。
	currentBody io.ReadCloser
	currentStop chan struct{}

	// §3.3 DRAIN 屏障端口：生产默认与任务书 §3.2/§3.3 一致，显式等
	// <-oldGen.done 且 activeWrites==0，超时进 QUARANTINED；fake clock
	// 注入（now/onDrainWait/drainTimeout）只供 T07 等测试推进时钟。
	drain           func(oldGen *readerGen) bool
	drainTimeout    time.Duration
	now             func() time.Time
	activeWriteCtr  atomic.Int64
	onDrainWait     func()
	freezeAt        time.Time
	admissionClosed atomic.Bool

	// P3：并行接入模式。单流路径 parMode=false 时全部谓词/门槛与 3.5.36
	// 逐字一致；并行路径置 true 后前沿由交付循环的 stored 游标给出，不要求
	// 「Have==0 的冷 Recovery」（并行请求本就没有 Recovery Session）。
	parMode bool
	// P3 可观测计数：开关开时预取命中率/接管次数必须可观测，不退化纯单流。
	stats parHandoverStats
}

// parHandoverStats 是 P3 交接的可观测计数（日志/指标只读取，不参与判定）。
type parHandoverStats struct {
	ProbesStarted atomic.Int64
	Commits       atomic.Int64
	Promotions    atomic.Int64
	BodyFailures  atomic.Int64
	Rebuilds      atomic.Int64
}

// p3Observability 是进程级只读观测点：开关开时可从日志/测试回读预取命中率，
// 不参与任何判定（与 §8.4 开关关等价性独立）。
var p3Observability struct {
	Probes  atomic.Int64
	Commits atomic.Int64
	Rebuild atomic.Int64
}

// EnableParallelMode 把控制器切到并行前沿模式：仅放宽「Have==0 冷恢复」
// 这一条单流专属资格；A1 的 Preferred/RangeCap/digest/hoMaxOverlap/speedOK
// 与两套速度/样本门槛数值完全不变。
func (c *handoverController) EnableParallelMode() {
	if c != nil {
		c.parMode = true
	}
}

// ParStats 暴露 P3 计数快照（测试与日志只读）。
func (c *handoverController) ParStats() *parHandoverStats {
	if c == nil {
		return &parHandoverStats{}
	}
	return &c.stats
}

// errAdmissionClosed 表示 FREEZE 已关闭旧代写入准入（任务书 §3.4）：
// beginWrite 在准入关闭后必须拒绝新写入，旧代只能把块尾部收掉。
var errAdmissionClosed = errors.New("handover admission closed")

func newHandoverController(
	gw *Gateway, r *http.Request, plan *adapter.Plan, initTgt *fetchTarget,
	total int64, win *sampleWindow, sw *streamWatch,
	obs handoverObservation, cmds handoverCommands,
) *handoverController {
	c := &handoverController{
		gw: gw, ctx: r.Context(), method: r.Method, rangeHeader: r.Header.Get("Range"),
		plan: plan, tgt: initTgt, total: total, win: win, sw: sw,
		obs: obs, cmds: cmds, state: hoStateNormal,
		drainTimeout: drainTimeoutDefault,
		now:          time.Now,
	}
	nowFn := gw.now
	if nowFn == nil {
		nowFn = time.Now
	}
	c.now = nowFn
	c.drain = c.drainWaitForGenDone
	return c
}

// Watch / Win 暴露共享测速对象的受控访问，供主循环其他非交接路径使用。
// ctrl==nil（无交接/无恢复会话的普通单源路径）时返回 nil，由调用侧使用局部 win/sw。
func (c *handoverController) Watch() *streamWatch {
	if c == nil {
		return nil
	}
	return c.sw
}
func (c *handoverController) Win() *sampleWindow {
	if c == nil {
		return nil
	}
	return c.win
}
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
func (c *handoverController) SetTarget(t *fetchTarget) {
	if c == nil {
		return
	}
	c.tgt = t
}
func (c *handoverController) SetPlanSource(t *fetchTarget) {
	if c == nil {
		return
	}
	if t != nil && t.c != nil {
		c.plan.Upstream = t.u
		c.plan.Source = t.c.Name
	}
}
func (c *handoverController) SetWinBucket() {
	if c == nil {
		return
	}
	c.win.bucket = c.gw.streamBucket(c.tgt)
}

// blobHandoverEligible 精确保留原准入谓词（G0-A §6.7）。
// P3 parMode 只放宽「Have==0 冷 Recovery」这一条：并行请求的前沿就是
// stored 游标（>0），没有 Recovery Session；其余 A1 门槛数值不变。
func (c *handoverController) blobHandoverEligible() bool {
	e := c.obs.Eligibility()
	if c.parMode {
		return e.BlobIntegrity && e.Cacheable && e.RecoveryHealthy &&
			c.plan.ResourceKind == adapter.ResourceBlob && e.Have > 0 && e.Have < c.total &&
			!c.gw.lowDisk() && c.method == http.MethodGet && c.rangeHeader == ""
	}
	return e.BlobIntegrity && e.RecoveryOwned && e.RecoveryHealthy &&
		c.plan.ResourceKind == adapter.ResourceBlob && e.Have == 0 && c.total > 0 &&
		e.Cacheable && !e.RecoveryCacheControlForbidden && !e.PartialMetaPresent &&
		!c.gw.lowDisk() && c.method == http.MethodGet && c.rangeHeader == ""
}

// MaybeStart 是原 maybeStartHO 的控制器化实现：判慢、进度闸门、资格与一次性门闩不变。
// 只有 Frontier Owner 判慢才触发；已完整预取的前沿由观测侧 PrefetchFrontierReady
// 拒绝（T06），候选历史速度不参与触发（T17）。
func (c *handoverController) MaybeStart() bool {
	if c == nil || !c.gw.zeroStallHandover || c.hoTried || c.ho != nil || !c.blobHandoverEligible() || c.obs.Exhausted() {
		return false
	}
	if !c.sw.slowMeasured() || !c.sw.handoverProgressAllowed(c.obs.Sent(), c.total) {
		return false
	}
	c.hoTried = true
	c.state = hoStatePrepare
	h := c.cmds.StartProbe(c.ctx, c.plan, c.tgt, c.obs.Sent(), c.total, c.sw)
	c.ho = h
	if h != nil {
		// probe 线同时是只读事件线，事件承载真实状态而非装饰。
		c.events = h
		c.stats.ProbesStarted.Add(1)
		p3Observability.Probes.Add(1)
		srcName := "unknown"
		if c.tgt != nil && c.tgt.c != nil {
			srcName = c.tgt.c.Name
		}
		log.Printf("P3 前沿判慢发起探测 offset=%d source=%s", c.obs.Sent(),
			logging.SanitizeKey(srcName))
		return true
	}
	return false
}

// TryComplete 是原 tryCompleteHO 的控制器化实现，只能在主事件循环、
// 完整 writeChunk 返回后的安全边界调用。
func (c *handoverController) TryComplete() bool {
	// T04 接管不重入：只有 PREPARE 状态可进入；COMMIT/NEW_GENERATION/
	// QUARANTINED 一律拒绝，旧代冻结只发生一次。
	if c == nil || c.state != hoStatePrepare {
		return false
	}
	if c.ho == nil || c.events == nil {
		return false
	}
	sent := c.obs.Sent()
	if c.events.State() == 0 && sent-c.ho.ProbeOffset() > hoMaxOverlap {
		c.ho.Abandon("overlap_cap")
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
	if !c.ho.ReadyFor(handoverOffset, curKB*1024) {
		return false
	}

	// HANDOVER_FREEZE：关闭旧代写入准入的线性化点（ACTIVE→CLOSING，任务书 §3.2 第 3 项 / §3.4）。
	// activate 在 FREEZE 临界区内取得缓冲所有权，不再先于 FREEZE，也不是完成点；
	// 失败时不触碰旧代，恢复准入与旧代继续供数。
	c.state = hoStateFreeze
	c.admissionClosed.Store(true)
	c.freezeAt = c.clockNow() // §3.3：Drain 计时起点固定在关准入线性化点
	pending, err := c.ho.Activate(handoverOffset)
	if err != nil {
		c.ho.StopAndWait()
		c.admissionClosed.Store(false)
		c.state = hoStateNormal
		return false
	}

	// 取消旧代全部上下文（FREEZE 的 cancel/Close），随后进入真实 DRAIN（§3.2 第 4 项）。
	oldGen := c.currentGen
	c.invalidateCurrentGen()
	c.state = hoStateDrain
	drain := c.drain
	if drain == nil {
		drain = c.drainWaitForGenDone
	}
	if !drain(oldGen) {
		// §3.3：Drain 超时只进 QUARANTINED，不 COMMIT、不注册新代、不清旧代。
		return false
	}

	// HANDOVER_COMMIT（线性化点，§3.2）：旧代写入停止、前沿固定为
	// handoverOffset（== rec.Have == sent）、恢复会话与双前沿一致性确认。
	if c.parMode && c.ctx.Err() != nil {
		return false
	}
	c.state = hoStateCommit
	c.tgt = c.ho.Target()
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
	c.up = c.ho.Chunks()
	// 接管后的目标 reader 纳入同一 generation 注册表，退出屏障才能
	// cancel/Close 并等待它，避免 Release 早于 worker 退出。
	// COMMIT 后准入对新代重开（§3.4）：新代写入经 beginWrite 重新获准；
	// 旧代已在 FREEZE 关准入且 DRAIN 屏障已确认退出，不会再写。
	c.admissionClosed.Store(false)
	c.genSeq++
	c.gens = append(c.gens, &readerGen{
		id: c.genSeq, body: c.ho.Body(), cancel: c.ho.Cancel(),
		stop: make(chan struct{}), done: c.ho.Done(),
	})
	c.currentGen = c.gens[len(c.gens)-1]
	c.state = hoStateNewGeneration
	c.stats.Commits.Add(1)
	c.stats.Promotions.Add(1)
	p3Observability.Commits.Add(1)
	log.Printf("后台交接接管 source=%s offset=%d lead=%d", logging.SanitizeKey(c.tgt.c.Name), handoverOffset, c.ho.BufferEnd()-handoverOffset)
	return true
}

// beginWrite 是 §3.4 的每代原子许可：获准才写，endWrite 释放。
// FREEZE（admissionClosed=true）之后新写入一律被拒；QUARANTINED 同样拒写。
func (c *handoverController) beginWrite() error {
	if c == nil {
		return nil
	}
	if c.admissionClosed.Load() || c.state == hoStateQuarantined {
		return errAdmissionClosed
	}
	c.activeWriteCtr.Add(1)
	return nil
}

func (c *handoverController) endWrite() {
	if c == nil {
		return
	}
	c.activeWriteCtr.Add(-1)
}

func (c *handoverController) clockNow() time.Time {
	if c.now == nil {
		return time.Now()
	}
	return c.now()
}

func (c *handoverController) writes() int {
	if c == nil {
		return 0
	}
	return int(c.activeWriteCtr.Load())
}

// drainWaitForGenDone 是冻结任务书 §3.2 第 4 项 / §3.3 的唯一 DRAIN 屏障
// 定义：等 activeWrites==0 且旧代全部退出（<-oldGen.done）；超时谓词按
// §3.3 冻结——now−freezeAt > drainTimeout(30s，生产默认) AND activeWrites>0
// 同时成立才进 QUARANTINED，不 COMMIT、不注册新代、不清旧代。
// onDrainWait 是可注入阻塞点供 T07 推进 fake clock，不 sleep 等满 30s。
func (c *handoverController) drainWaitForGenDone(oldGen *readerGen) bool {
	if oldGen == nil || oldGen.done == nil {
		return c.writes() == 0
	}
	timeout := c.drainTimeout
	if timeout <= 0 {
		timeout = drainTimeoutDefault
	}
	deadline := c.freezeAt.Add(timeout)
	if c.onDrainWait != nil {
		c.onDrainWait()
	}
	for {
		// activeWrites 归零且旧代退出才承认屏障通过（§3.2 第 4 项）；单流下
		// TryComplete 只在 writeChunk 返回(boundary)后调用，故计数通常已归零，
		// 真实等待体现在 <-oldGen.done 上。
		if c.writes() == 0 {
			select {
			case <-oldGen.done:
				return true
			default:
			}
		}
		now := c.clockNow()
		// §3.3 冻结超时谓词：起点 freezeAt，drainTimeout(30s) AND activeWrites>0 同真才进 QUARANTINED。
		if now.Sub(c.freezeAt) > timeout && c.writes() > 0 {
			c.state = hoStateQuarantined
			return false
		}
		// 旧代未退且已过截止（activeWrites 已归零但 reader 仍在）：同样不 COMMIT，进 QUARANTINED。
		if !now.Before(deadline) && c.writes() == 0 {
			select {
			case <-oldGen.done:
				return true
			default:
			}
			c.state = hoStateQuarantined
			return false
		}
		select {
		case <-oldGen.done:
			if c.writes() == 0 {
				return true
			}
		case <-time.After(drainPollInterval):
		}
	}
}

func (c *handoverController) closeGenStop(g *readerGen) {
	g.stopOnce.Do(func() { close(g.stop) })
}

// parDrain 是 P3 并行路径注入的真实 DRAIN 屏障：旧代写入准入已在 FREEZE
// 关闭（ACTIVE→CLOSING），这里显式等「旧代全部 Worker 退出 + activeWrites==0
// + 旧 Owner reader 退出」。超时谓词与 §3.3 冻结一致：起点 freezeAt、
// drainTimeout(30s 生产默认)，超时只进 QUARANTINED，绝不提前 COMMIT。
// 等待期间不持有任何锁；onDrainWait 是测试注入点（fake clock 推进）。
func (c *handoverController) parDrain(workersDone, oldDone <-chan struct{}, adm *writeAdmission, genID string) bool {
	if c.onDrainWait != nil {
		c.onDrainWait()
	}
	timeout := c.drainTimeout
	if timeout <= 0 {
		timeout = drainTimeoutDefault
	}
	deadline := c.freezeAt.Add(timeout)
	// awaitDrain 自己负责 activeWrites 归零的唤醒与 30s 超时；不持锁等待。
	type drainResult struct{ st admissionState }
	result := make(chan drainResult, 1)
	if adm == nil {
		result <- drainResult{st: admitDrained}
	} else {
		go func() { result <- drainResult{st: adm.awaitDrain(genID)} }()
	}
	admOK := false
	for {
		select {
		case r := <-result:
			admOK = r.st == admitDrained || r.st == admitRetired ||
				(r.st == admitQuarantined && adm.activeWrites() == 0)
		default:
		}
		if admOK && c.writes() == 0 {
			select {
			case <-workersDone:
				select {
				case <-oldDone:
					return true
				default:
				}
			default:
			}
		}
		now := c.clockNow()
		if now.Sub(c.freezeAt) > timeout && (c.writes() > 0 || !chanClosed(workersDone) || !admOK) {
			c.state = hoStateQuarantined
			return false
		}
		if !now.Before(deadline) {
			c.state = hoStateQuarantined
			return false
		}
		select {
		case <-workersDone:
		case <-oldDone:
		case <-time.After(drainPollInterval):
		}
	}
}

func chanClosed(ch <-chan struct{}) bool {
	if ch == nil {
		return true
	}
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// admissionDrainedForHandover 只读判定旧代准入是否已到 DRAINED/RETIRED
// （或 QUARANTINED 且活动写归零）。不修改 write_admission.go，等待仍由
// 调用方在 parDrain 的无锁循环里完成；genID 仅用于未来多代扩展的显式绑定。
func admissionDrainedForHandover(adm *writeAdmission, genID string) bool {
	if adm == nil {
		return true
	}
	_ = genID
	switch adm.stateOf() {
	case admitDrained, admitRetired:
		return true
	case admitQuarantined:
		return adm.activeWrites() == 0
	default:
		return false
	}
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

// closeFallbackReader 关闭 register=false 路径下的非代次 reader 句柄（P1-3）。
func (c *handoverController) closeFallbackReader() {
	if c.currentStop != nil {
		close(c.currentStop)
		c.currentStop = nil
	}
	if c.currentBody != nil {
		_ = c.currentBody.Close()
		c.currentBody = nil
	}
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
	c.closeFallbackReader()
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

// PrepareReader 在 restartReader 中接线：失效旧代/关闭上轮非代次句柄、
// 切换 up 通道、按原资格登记新代；register=false 时由控制器接管 body/stop
// 的所有权，主循环不再持有 currentBody/currentStop 闭包变量。
func (c *handoverController) PrepareReader(register bool, body io.ReadCloser, stop, done chan struct{}, up chan upChunk) {
	if c == nil {
		return
	}
	c.invalidateCurrentGen()
	c.closeFallbackReader()
	c.up = up
	if register {
		c.genSeq++
		gen := &readerGen{id: c.genSeq, body: body, stop: stop, done: done, ch: up}
		c.gens = append(c.gens, gen)
		c.currentGen = gen
	} else {
		c.currentBody = body
		c.currentStop = stop
	}
}

// NextPendingHO 按 hoChunk 上限取出下一段接管缓冲字节并推进偏移。
func (c *handoverController) NextPendingHO(max int) []byte {
	if c == nil || len(c.pendingHO) == 0 {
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
func (c *handoverController) Up() <-chan upChunk {
	if c == nil {
		return nil
	}
	return c.up
}

func (c *handoverController) CloseUp() {
	if c == nil {
		return
	}
	c.up = nil
}

// AppendRing 在完整 writeChunk 成功后追加重叠 ring；ring 出错时中性放弃探测。
func (c *handoverController) AppendRing(off int64, b []byte) {
	if c == nil || c.ho == nil || c.events == nil || c.events.State() != 0 {
		return
	}
	if rerr := c.ho.AppendRing(off, b); rerr != nil {
		c.ho.StopAndWait()
	}
}

func (c *handoverController) StopProbe() {
	if c == nil || c.ho == nil {
		return
	}
	c.ho.StopAndWait()
}

func (c *handoverController) ReleaseLease() {
	if c == nil || c.ho == nil {
		return
	}
	c.ho.ReleaseLease()
}
