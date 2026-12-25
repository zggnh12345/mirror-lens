// Package runner schedules probes, applies digest consensus and maintains
// source status.
//
// 一个源可能同时支持 Docker Hub 和 GitHub：cap 说明支持什么，
// status 说明现在活不活，两者分开记。
package runner

import (
	"context"
	"github.com/zggnh12345/mirror-lens/internal/logging"
	"log"
	"strconv"
	"sync"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/probe"
	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/tuning"
)

var allKinds = []string{"docker", "ghcr", "github"}

// Options 是源站生命周期的三个时间参数，零值走默认。
type Options struct {
	// ArchiveAfter：dead/blocked 维持这么久就归档（不再探测、不参与调度）。
	ArchiveAfter time.Duration
	// CleanupAfter：归档维持这么久就彻底删除（0 = 永不删）。
	CleanupAfter time.Duration
	// RecoveryEvery：dead/blocked 源最多多久探测一次（恢复探测）。
	RecoveryEvery time.Duration
	// Interval：调度循环的检查粒度，也就是探测节奏的最小步长。
	Interval time.Duration
	// Concurrency：同时探测的源数量。
	Concurrency int
	// Timeout：单个源一次探测的超时。
	Timeout time.Duration
}

func (o Options) withDefaults() Options {
	if o.ArchiveAfter <= 0 {
		o.ArchiveAfter = 14 * 24 * time.Hour
	}
	if o.RecoveryEvery <= 0 {
		o.RecoveryEvery = time.Hour
	}
	if o.Interval <= 0 {
		o.Interval = 30 * time.Second
	}
	if o.Concurrency <= 0 {
		o.Concurrency = 8
	}
	if o.Timeout <= 0 {
		o.Timeout = 45 * time.Second
	}
	return o
}

type Engine struct {
	st  *store.Store
	opt Options

	// probeFn 是探测函数注入点：nil 表示使用真实 probe（生产默认）。
	// 仅供测试注入确定性结果，以覆盖 Run/RunSource 的真实聚合路径。
	probeFn func(ctx context.Context, kind, baseURL string, tier int, expected string) probe.Result

	mu       sync.Mutex
	inflight bool
	queued   int // 探测中又来的请求，记下最高的 tier
	lastRun  map[int]time.Time

	officialDigest string
	officialAt     time.Time

	callbacks *engineCallbacks

	// F9 Engine 协调层（C1/C4/C8/C9/C11）。
	slots       *sourceSlots // per-Source 线性化槽位（代次/inflight/rerun）
	roundGate   sync.Mutex   // 长期存在的 Round 生命周期准入，不随轮次销毁
	activeRound *round       // 最多一个活动 tier3 Round 引用，由 roundGate 保护
	roundSeq    uint64       // Round ID 单调序列，roundGate 保护

	// P0-1 §1.3 / DR4-01 方案 A / DR5-01 生命周期：Engine 唯一持有 lifecycleCtx。
	lifecycleCtx    context.Context
	lifecycleCancel context.CancelFunc
	state           engineState // Running / Closing / Closed
	closeDone       chan struct{}
	activeRuns      sync.WaitGroup // 已准入的 Run/RunSource/dispatchRerun/Wake 完整 API 调用计数

	// test 是仅供实施验收测试使用的注入点；生产路径全为 nil（P1-Txx）。
	test *engineTestHooks
}

// engineTestHooks 是 P1-Txx 实施验收测试的注入点集合。生产路径从不设置它，
// 所有字段为 nil/false 时行为与生产完全一致。
type engineTestHooks struct {
	probeEnter        func(token probeRunToken, kind string) // probeAll 内每个探测前调用
	probePanic        bool                                   // probeAll 父 goroutine 入口 panic（tryStart 后）
	childPanicForward bool                                   // T27：子 goroutine panic 由子 recover 后转发到父 goroutine 重抛（仅测试启用）
	gensPanic         bool                                   // collectOne 中 hubGensFromSource 前 panic（tryStart 前）
	baselinePanic     bool                                   // baseline 入口 panic（tryStart 前）
	baseline          *string                                // 非 nil 时 baseline() 直接返回该值（含空串），使测试不依赖外网
	commitPanic       bool                                   // commitAndFinish 提交前 panic（两阶段之间）
	runPhasePanic     bool                                   // Run 阶段1收集后、阶段2提交前 panic（验证 Run 层 pendings defer）
	commitErr         error                                  // commitWithToken 入口直接返回该错误（测试替身：模拟提交错误）
	commitEnter       func(token probeRunToken)              // commitWithToken 入口调用
	commitToken       func(token probeRunToken)              // commitAndFinish 提交前捕获 token（含 gens）
	hubCommit         func(store.HubCommit)                  // 捕获 HubCommit（观测 Gens/BaseURLSnapshot）
	getSourceHook     func()                                 // RunSource 在 GetSource 前调用（T33 场景⑧：阻塞期间 Close）
	settleEnter       func()                                 // settler.Once 内调用（T27/T28：恰好一次收尾计数）
}

// engineState 是 Engine 生命周期三态（DR5-01）。
type engineState int

const (
	engineRunning engineState = iota
	engineClosing
	engineClosed
)

// engineCallbacks 把运行期与配置回调收在一个指针里：避免 Engine 结构体
// 因多一个 func 字段而跨尺寸类，进而给每个 New/轮次多算内存分配。
type engineCallbacks struct {
	runtime func()
	config  func()
}

// OnChange 注册运行期状态变更回调（探测/统计写回）：只让调度器丢掉候选
// 缓存，不推进配置代次，不打断在途请求。
func (e *Engine) OnChange(fn func()) {
	if e.callbacks == nil {
		e.callbacks = &engineCallbacks{}
	}
	e.callbacks.runtime = fn
}

// OnConfigChange 注册配置/生命周期变更回调：管理写口除了丢缓存，还必须
// 让调度器推进配置代次，使在途请求按新配置重选。
func (e *Engine) OnConfigChange(fn func()) {
	if e.callbacks == nil {
		e.callbacks = &engineCallbacks{}
	}
	e.callbacks.config = fn
}

// Changed 通知运行期状态已变（探测提交、探测结果写回）。
func (e *Engine) Changed() {
	if e.callbacks != nil && e.callbacks.runtime != nil {
		e.callbacks.runtime()
	}
}

// ConfigChanged 通知配置/生命周期已变（面板改状态、启停、改址等）。
// 同时触发运行期回调，保证只监听 OnChange 的既有调用方仍收到通知。
// 仅管理写口使用；运行期探测/统计写回走 Changed（只清缓存，不动代次）。
func (e *Engine) ConfigChanged() {
	if e.callbacks == nil {
		return
	}
	if e.callbacks.runtime != nil {
		e.callbacks.runtime()
	}
	if e.callbacks.config != nil {
		e.callbacks.config()
	}
}

// InvalidateSource 使某 Node 的在途任务与当前 active Round 全部失效。
// Endpoint 增删/启停/改址、Node 合并等管理变更必须走这里，而不是只
// 清缓存：否则已禁用/退役 Endpoint 的在途票据仍能提交（G3 P0）。
func (e *Engine) InvalidateSource(id int64) {
	if sl := e.slots.get(id); sl != nil {
		sl.invalidate()
	}
	e.roundGate.Lock()
	if rd := e.activeRound; rd != nil {
		rd.invalidate()
	}
	e.roundGate.Unlock()
	e.ConfigChanged()
}

func New(st *store.Store, opts ...Options) *Engine {
	var o Options
	if len(opts) > 0 {
		o = opts[0]
	}
	lctx, lcancel := context.WithCancel(context.Background())
	return &Engine{
		st: st, opt: o.withDefaults(), lastRun: map[int]time.Time{},
		slots:        newSourceSlots(),
		lifecycleCtx: lctx, lifecycleCancel: lcancel,
		state: engineRunning, closeDone: make(chan struct{}),
	}
}

// Busy 表示当前是否有探测在跑，面板用来显示"检测中"。
func (e *Engine) Busy() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.inflight
}

// runProbe 执行单协议探测。生产走真实 probe，测试可用 probeFn 注入确定性结果，
// 以便覆盖 Run/RunSource 的真实聚合路径（P0-3-R1）。
func (e *Engine) runProbe(ctx context.Context, kind, baseURL string, tier int, expected string) probe.Result {
	if e.probeFn != nil {
		return e.probeFn(ctx, kind, baseURL, tier, expected)
	}
	switch kind {
	case "docker":
		return probe.Docker(ctx, baseURL, tier, expected)
	case "ghcr":
		return probe.Ghcr(ctx, baseURL, tier)
	default:
		return probe.GitHub(ctx, baseURL, tier, "")
	}
}

// tamperedKindFor 把一次探测结果里需进入独立安全信号通道的协议名返回出来。
// P0-3 数据语义：AddCheck 失败且 Tampered=true → 保留安全信号（返回 kind）；
// AddCheck 成功（无论普通/Tampered）或失败的普通结果 → 不加入（返回 ""）。
// 白名单只接受 docker/ghcr/github，未知 kind 不产生安全信号。
func tamperedKindFor(kind string, addErr error, r probe.Result) string {
	if addErr == nil || !r.Tampered {
		return ""
	}
	if kind != "docker" && kind != "ghcr" && kind != "github" {
		return ""
	}
	return kind
}

// commitProbeResults 是 Run(tier) 与 RunSource 共用的「按源聚合 → AddCheck → 写回」路径。
// 关键不变量（P0-3-R1）：results 必须包含每个已完成探测的原始结果，无论 AddCheck
// 成败——失败样本的安全信号（Tampered）只有通过原始结果才能进入 TamperedKinds。
// AddCheck 的失败只单独记入 addErrs，绝不删除对应的 probe.Result。
// 这样「原始结果丢失」在结构上不可表示，Run/RunSource 也天然一致。
func (e *Engine) commitProbeResults(s store.Source, results map[string]probe.Result, tier int) {
	addErrs := map[string]error{}
	epID := int64(0)
	if id, _, err := e.st.EndpointIdentity(s.ID, s.BaseURL); err == nil {
		epID = id
	}
	for kind, r := range results {
		c := store.Check{
			SourceID: s.ID, EndpointID: epID, Kind: kind, Tier: tier,
			OK: r.OK, LatencyMS: r.LatencyMS, SpeedKBps: r.SpeedKBps,
			Digest: r.Digest, DigestOK: r.DigestOK, BlobOK: r.BlobOK,
			TTFBMS: r.TTFBMS, TLSOK: r.TLSOK, CertDays: r.CertDays,
			HTTPCode: r.HTTPCode, Error: r.Error, TS: time.Now().Unix(),
		}
		if err := e.st.AddCheck(c); err != nil {
			// 统一在此记录一次：AddCheck 错误必须带 Source 与协议。
			log.Printf("runner: add check %d/%s: %v", s.ID, kind, err)
			addErrs[kind] = err // 保留原始 r，交 applyProbeOutcome 做双通道分流
		}
	}
	e.applyProbeOutcome(s, results, addErrs, tier)
}

// applyProbeOutcome 是 Run(tier) 与 RunSource 共用的写回语义（P0-3：两入口一致）。
// 调用方 commitProbeResults 保证：results 含全部原始结果，addErrs 仅标记 AddCheck 失败的协议。
// 每个协议的结果：
//   - AddCheck 成功：结果保留进 Results（含 Tampered=true，不重复加入 TamperedKinds）。
//   - AddCheck 失败：普通结果丢弃；Tampered 结果丢弃但把 kind 加入独立安全信号。
//
// 无论 Results 是否为空，只要 tamperedKinds 非空就必须进入 CommitHubProbe。
// 同时集中处理 TouchProbe：只有本轮确需提交（有成功结果或独立安全信号）才记一次
// 探测尝试；本轮全部为失败的普通样本时不触发，与原语义一致（不越界碰 P1-1）。
func (e *Engine) applyProbeOutcome(s store.Source, results map[string]probe.Result,
	addErrs map[string]error, tier int) {

	res := make(map[string]probe.Result, len(results))
	var tamperedKinds []string
	for kind, r := range results {
		if err := addErrs[kind]; err != nil {
			// AddCheck 失败：普通结果丢弃；Tampered 结果把 kind 加入独立安全信号。
			// 不再在这里重复记日志（commitProbeResults 已统一记录一次）。
			if k := tamperedKindFor(kind, err, r); k != "" {
				tamperedKinds = append(tamperedKinds, k)
			}
			continue
		}
		res[kind] = r // AddCheck 成功：保留（Tampered 由 Results 通道表达，不重复加入）
	}
	if len(res) == 0 && len(tamperedKinds) == 0 {
		return // 与原语义一致：无成功结果、无安全信号则不提交，也不 TouchProbe
	}
	if err := e.st.TouchProbe(s.ID); err != nil {
		// TouchProbe 失败只记录 Source/错误，不否定有效的 Tampered 信号。
		log.Printf("runner: touch probe %d: %v", s.ID, err)
	}
	e.applyWithSafety(s, res, tamperedKinds, tier)
}

// Run 按 tier 执行一轮探测。P0-1 两阶段：阶段1 并发 fanout 收集所有 Source
// 的结果（每 Source 一次 collectOne/tryStart），consensus 后阶段2 逐个受保护提交。
func (e *Engine) Run(tier int) {
	// DR6-01：入口第一步取租约（在任何 baseline/探测之前），Add-before-Wait。
	lease, ok := e.acquireLease()
	if !ok {
		return // Closing/Closed 拒绝
	}
	defer lease.release() // 晚于方法内所有收尾 defer

	e.mu.Lock()
	if e.inflight {
		if tier > e.queued {
			e.queued = tier
		}
		e.mu.Unlock()
		return
	}
	e.inflight = true
	e.lastRun[tier] = time.Now()
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		e.inflight = false
		q := e.queued
		e.queued = 0
		e.mu.Unlock()
		if q > 0 {
			go e.Run(q) // 整轮重放是新 Run 调用，会重新取租约
		}
	}()

	srcs, err := e.st.EnabledSources()
	if err != nil {
		log.Printf("runner: list sources: %v", err)
		return
	}
	if tier < 3 {
		now := time.Now().Unix()
		gap := int64(e.opt.RecoveryEvery.Seconds())
		keep := srcs[:0]
		for _, s := range srcs {
			if !e.probeDue(s, now, gap) {
				continue
			}
			keep = append(keep, s)
		}
		srcs = keep
	}
	if tier >= 3 {
		live := srcs[:0]
		for _, s := range srcs {
			if s.Status == "usable" || s.Status == "degraded" || s.DockerCap < 0 || s.GithubCap < 0 || s.GhcrCap < 0 {
				live = append(live, s)
			}
		}
		srcs = live
	}

	// 先按 SourceID 聚合：每个 Source 只判断一次是否参与、只 collectOne 一次，
	// 多协议共享同一 token/gen/attempt（禁止按 (source,kind) 各自 tryStart）。
	now := time.Now().Unix()
	selected := make([]store.Source, 0, len(srcs))
	for _, s := range srcs {
		eligible := false
		for _, k := range kindsFor(s, tier) {
			if !e.observed(s, k, tier) {
				continue
			}
			if capOf(s, k) == store.CapNo && !e.reprobeDue(s, k, now) {
				continue
			}
			eligible = true
			break
		}
		if eligible {
			selected = append(selected, s)
		}
	}
	if len(selected) == 0 {
		return
	}

	expected := ""
	if tier >= 2 {
		expected = e.baseline(e.lifecycleCtx) // DR4-01：parent 统一 lifecycleCtx
	}

	// Round 生命周期：baseline 之后、phase1 fanout 之前发布；defer 保证 panic
	// 路径也关闭。tier1/2 不发布 Round，走原有零值票据路径。
	var rd *round
	if tier == 3 {
		rd = e.roundBegin(selected)
		if rd != nil {
			defer e.roundEnd(rd)
		}
	}

	// 阶段1：并发 fanout 收集。每个成功 collectOne 的 pending 进入 pendings，
	// Run 层兜底持有其 settler（DR2-05：两阶段间 panic 也收尾）。
	pendings := make([]pending, len(selected))
	defer func() {
		for _, p := range pendings {
			if p.settler != nil {
				p.settler.settle(e)
			}
		}
	}()
	var fanoutWG sync.WaitGroup
	sem := make(chan struct{}, e.opt.Concurrency)
	for i, s := range selected {
		tk := roundTicket{}
		if rd != nil {
			tk = roundTicket{rd: rd, id: rd.id, sourceID: s.ID}
		}
		fanoutWG.Add(1)
		go func(i int, s store.Source, tk roundTicket) {
			defer fanoutWG.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if p, started := e.collectOneWithRound(s, tier, tk, expected); started {
				pendings[i] = p
			}
		}(i, s, tk)
	}
	fanoutWG.Wait()
	// fanout 完成后、consensus 之前 seal：members 冻结为只读。
	if rd != nil {
		e.roundSeal(rd)
	}

	// consensus：全部探测结果收集后计算（§4.2）。tier3 无官方基准时用
	// docker 票；先经 epochSnapshot 做逐 Source 局部有效性过滤，再算多数。
	if tier >= 3 && expected == "" {
		votes := make([]vote, 0)
		for _, p := range pendings {
			if p.settler == nil {
				continue
			}
			if v, ok := p.outcome.results["docker"]; ok && v.kind == "docker" && p.sl.epochSnapshot() == p.token.runGen {
				votes = append(votes, vote{kind: v.kind, res: v.res})
			}
		}
		expected = consensus(votes, func(v vote) string { return v.res.Digest })
		// 把 DigestOK 写回各 pending 的 docker 结果（P0-3 语义保留）。
		if expected != "" {
			for i := range pendings {
				p := &pendings[i]
				if p.settler == nil {
					continue
				}
				if v, ok := p.outcome.results["docker"]; ok && v.res.OK && v.res.Digest != "" {
					if v.res.Digest == expected {
						v.res.DigestOK = 1
					} else {
						v.res.DigestOK = 0
					}
					p.outcome.results["docker"] = v
				}
			}
		}
	}

	// 阶段2：consensus 后逐个受保护提交（收尾由各自 settler 的 Once 承担）。
	if e.test != nil && e.test.runPhasePanic {
		panic("test: Run panic between phase1 and phase2") // T28：验证 Run 层 pendings defer 清理全部 pending
	}
	for _, p := range pendings {
		if p.settler != nil {
			e.commitAndFinish(p)
		}
	}
	log.Printf("runner: tier%d done, %d checks over %d sources", tier, 0, len(selected))
}

// probeDue 判断这轮要不要探这个源：死源/封禁源降频到 RecoveryEvery，
// 其余照常，它们值得每 3 分钟看一次。
func (e *Engine) probeDue(s store.Source, now, gap int64) bool {
	if s.Status != "dead" && s.Status != "blocked" {
		return true
	}
	return s.ProbeAt == 0 || now-s.ProbeAt >= gap
}

// reprobeDue 判断 CapNo 协议这轮要不要重探：距该协议族上次探测不足
// RecoveryEvery 就跳过。判死可能是探测格式过时/源改版造成的误判，降频
// 重探让它能自己爬回来，又不每轮去敲「确实不支持」的源。
func (e *Engine) reprobeDue(s store.Source, kind string, now int64) bool {
	at, err := e.st.LastProbeAt(s.ID, store.Family(kind))
	if err != nil {
		return true // 查不到就放行，宁可多探一次也不卡死
	}
	gap := int64(e.opt.RecoveryEvery.Seconds())
	return at == 0 || now-at >= gap
}

// RunSource 立刻识别单个源（新增自定义加速时用），两种类型都试一遍。
func (e *Engine) RunSource(id int64) {
	// DR6-04：租约必须先于 GetSource，覆盖完整公开方法（含读取阶段）。
	lease, ok := e.acquireLease()
	if !ok {
		return
	}
	defer lease.release() // 晚于方法内所有收尾 defer

	if e.test != nil && e.test.getSourceHook != nil {
		e.test.getSourceHook() // T33 场景⑧：测试可在 GetSource 前阻塞，期间触发 Close
	}
	s, err := e.st.GetSource(id)
	if err != nil || s == nil {
		return
	}
	// DR3-03：baseline 前移到 collectOne 之前；parent 统一 lifecycleCtx。
	// baseline panic 在 tryStart 之前，不占槽位、无需收尾。
	expected := e.baseline(e.lifecycleCtx)
	p, started := e.collectOne(*s, 2, 0, expected)
	if !started {
		return // 已有在途，不拥有槽位
	}
	// DR3-03：取得 pending 后立即注册兜底 defer，覆盖 baseline 之后、
	// 进入 commitAndFinish 之前的任一 panic；与 commitAndFinish 内 defer 靠 Once 去重。
	defer p.settler.settle(e)
	e.commitAndFinish(p)
	log.Printf("runner: 识别完成 %s", s.BaseURL)
}

// kindsFor 决定这一轮该测哪些类型：L1 只测已确认支持的，
// L2/L3 再加上没测过的（自动识别双栈站）。
// capOf 取某协议族的能力值（CapYes/CapUnknown/CapNo），供探测调度判断用。
func capOf(s store.Source, kind string) int {
	switch kind {
	case "ghcr":
		return s.GhcrCap
	case "github":
		return s.GithubCap
	default:
		return s.DockerCap
	}
}

func kindsFor(s store.Source, tier int) []string {
	var out []string
	// 死源且无任何协议确认过时两种都测：误判成 CapNo 的还能自己爬回来。
	reidentify := tier >= 2 && s.Status == "dead" && s.DockerCap != store.CapYes && s.GithubCap != store.CapYes && s.GhcrCap != store.CapYes
	for _, k := range allKinds {
		cap := s.DockerCap
		if k == "ghcr" {
			cap = s.GhcrCap
		}
		if k == "github" {
			cap = s.GithubCap
		}
		switch {
		case cap == store.CapYes:
			out = append(out, k)
		case cap == store.CapUnknown && tier == 1 && s.Status == "pending":
			// 观察池：刚发现的源先只做轻量存活探测。
			out = append(out, k)
		case cap == store.CapUnknown && tier >= 2:
			out = append(out, k)
		case cap == store.CapNo && tier >= 2:
			// 判死可能是探测格式过时/源改版的误判，降频重探让它爬回来。
			// 真不支持的仍是 404 快速返回，不烧带宽；降频在 Run 里做。
			out = append(out, k)
		case reidentify:
			out = append(out, k)
		}
	}
	return out
}

// 观察池：新源先只做 L1，连续通过 observePass 次才做完整 L2。
const (
	observePass = 2
	observeFail = 6
)

// observed 判断这个源这一轮能不能进 L2。只有能力未知的 pending 源受限，
// 死源复检、已确认能力的源照旧。
func (e *Engine) observed(s store.Source, kind string, tier int) bool {
	if tier < 2 || s.Status != "pending" {
		return true
	}
	cap := s.DockerCap
	if kind == "ghcr" {
		cap = s.GhcrCap
	}
	if kind == "github" {
		cap = s.GithubCap
	}
	if cap != store.CapUnknown {
		return true
	}
	pass, _ := e.st.ObserveStreak(s.ID, kind)
	return pass >= observePass
}

// observeFailures 返回两种类型里连续失败次数的较大值。
func (e *Engine) observeFailures(s store.Source) int {
	fail := 0
	for _, k := range allKinds {
		if _, f := e.st.ObserveStreak(s.ID, k); f > fail {
			fail = f
		}
	}
	return fail
}

// apply 保留原三参数接口，供既有调用方与测试使用（P0-3：不改既有签名）。
// 它等价于无独立 Tampered 信号的 applyWithSafety。
func (e *Engine) apply(s store.Source, res map[string]probe.Result, tier int) {
	e.applyWithSafety(s, res, nil, tier)
}

// applyWithSafety 是生产专用入口（P0-3）。tamperedKinds 是 AddCheck 失败但
// Tampered=true 的协议族独立安全信号：它只作为当前事务的封禁依据，不进入
// 普通 Results，因此不会写入 health、能力或 checks 历史证据。
// 即使 res 为空但 tamperedKinds 非空，也必须进入 CommitHubProbe，不得早退。
func (e *Engine) applyWithSafety(s store.Source, res map[string]probe.Result, tamperedKinds []string, tier int) {
	e.applyInnerWithSafety(s, res, tamperedKinds, tier)
	// 状态一改，旧候选名单就不该再用（TTL 60s 太长）。
	e.Changed()
}

func (e *Engine) applyInner(s store.Source, res map[string]probe.Result, tier int) {
	e.applyInnerWithSafety(s, res, nil, tier)
}

func (e *Engine) applyInnerWithSafety(s store.Source, res map[string]probe.Result, tamperedKinds []string, tier int) {
	// 探测到写回隔几十秒，源可能已被归档或删除：以库里的当前状态为准。
	cur, err := e.st.GetSource(s.ID)
	if err != nil {
		return
	}
	// 归档是人工决定，探测结果不能顶掉：能通了也不代表想让它回调度。
	if cur.Status == "archived" {
		return
	}

	// F9（C7-2）：Hub 路径的所有持久化写入（能力写回、health、历史证据读取、
	// 最终 status）由唯一 Store 提交入口 CommitHubProbe 在单一 BEGIN IMMEDIATE
	// 事务内完成。applyInner 只负责结果转换与快照捕获，不再分别调用
	// SetCapsLive/NoteProbe/SetStatusLive。
	//
	// BaseURLSnapshot 用探测起点捕获的 s.BaseURL：若探测期间 Endpoint 变更，
	// 与事务内当前值不符则整笔拒绝（C7-1 / P0-1）。
	// Gens 用重新加载的 cur.Hosts 的 policy_gen 快照（C1），保证与事务内
	// 权威 policy_gen 一致，避免 EnabledSources 不带 Hosts 导致守卫误跳过。
	out, err := e.st.CommitHubProbe(store.HubCommit{
		SourceID:        s.ID,
		BaseURLSnapshot: s.BaseURL,
		Results:         toHubResults(res),
		TamperedKinds:   tamperedKinds,
		Tier:            tier,
		Gens:            hubGensFromSource(*cur),
		Now:             time.Now().Unix(),
	})
	if err != nil {
		log.Printf("runner: commit hub probe %d: %v", s.ID, err)
		return
	}
	if !out.Committed {
		// 被守卫拒绝（base_url_changed/archived/source_unavailable 等）不是错误：
		// 旧探测结果不得提交，等下一轮用最新配置重探。
		return
	}
}

func consensus[T any](items []T, digest func(T) string) string {
	counts := map[string]int{}
	best, bestN := "", 0
	for _, it := range items {
		d := digest(it)
		if d == "" {
			continue
		}
		counts[d]++
		if counts[d] > bestN {
			best, bestN = d, counts[d]
		}
	}
	// 严格多数（C5/P1-2，冻结语义）：分母按传入的 len(items) 计算，空票（digest
	// 为 ""）不参与计数也不缩小分母；阈值 = floor(len(items)/2)+1，即
	// bestN*2 > len(items) 才通过。此规则是 consensus_fixed_test.go 固定的口径。
	// 调用方层次（独立，不改变本函数规则）：Run 在调用 consensus 前用
	// epochSnapshot() 逐 Source 预筛，失效 Source 整票不进入 items，因此传入
	// 集合会被预筛改变；这是调用方的输入准备，不属于 consensus 函数内部语义。
	// P0-1 只做各 Source 局部有效性判断，不承诺跨 Source 原子快照
	// （跨 Source consensus 一致性属 P0-2 Round 屏障，§4.4）。
	if bestN < 2 || bestN*2 <= len(items) {
		return ""
	}
	return best
}

// baseline 取官方 registry 的 digest 作为权威基准；6 小时缓存，失败回退空。
func (e *Engine) baseline(ctx context.Context) string {
	if e.test != nil && e.test.baselinePanic {
		panic("test: baseline panic before tryStart")
	}
	if e.test != nil && e.test.baseline != nil {
		return *e.test.baseline
	}
	e.mu.Lock()
	if time.Since(e.officialAt) < 6*time.Hour && e.officialDigest != "" {
		d := e.officialDigest
		e.mu.Unlock()
		return d
	}
	e.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	r := probe.Docker(ctx, "https://registry-1.docker.io", 2, "")
	if r.OK && r.Digest != "" {
		e.mu.Lock()
		e.officialDigest, e.officialAt = r.Digest, time.Now()
		e.mu.Unlock()
		return r.Digest
	}
	return ""
}

// Loop 按设置里的间隔调度；每 30 秒比一次时间，改设置不用重启。
func (e *Engine) Loop(ctx context.Context) {
	go func() {
		// 启动后先跑一轮，面板立刻有数据
		time.Sleep(2 * time.Second)
		e.maintain(time.Now())
		e.Run(2)
		e.Run(3)
	}()

	tick := time.NewTicker(e.opt.Interval)
	defer tick.Stop()
	lastPrune := time.Now()
	lastMaint := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			e.mu.Lock()
			l1, l2, l3 := e.lastRun[1], e.lastRun[2], e.lastRun[3]
			e.mu.Unlock()
			now := time.Now()
			if now.Sub(l1) >= minutes(e.st.GetSetting("l1_minutes", strconv.Itoa(tuning.L1Minutes))) {
				go e.Run(1)
			}
			if now.Sub(l2) >= minutes(e.st.GetSetting("l2_minutes", strconv.Itoa(tuning.L2Minutes))) {
				go e.Run(2)
			}
			if now.Sub(l3) >= minutes(e.st.GetSetting("l3_minutes", strconv.Itoa(tuning.L3Minutes))) {
				go e.Run(3)
			}
			if now.Sub(lastMaint) >= time.Hour {
				lastMaint = now
				e.maintain(now)
			}
			if now.Sub(lastPrune) > 24*time.Hour {
				lastPrune = now
				e.pruneDaily(now)
			}
		}
	}
}

// pruneDaily 执行每日维护清理。3.5.38 F03：source_events 保留 7 天，
// 失败必须留下可查询错误记录，不能吞掉 SQL 错误。
func (e *Engine) pruneDaily(now time.Time) {
	_ = e.st.Prune(now.AddDate(0, 0, -30).Unix())
	e.st.PruneSessions()
	// 完整性失败事件只留 180 天：够排障，不会无限长。
	_ = e.st.PruneBlobFailures(now.AddDate(0, 0, -180).Unix())
	if err := e.st.PruneSourceEvents(); err != nil {
		logging.Errorf("runner: 清理 source_events 失败: %v", err)
	}
}

// maintain 做生命周期收尾：长期不可用的归档，归档太久的删除。
// 每小时一次，纯 SQL，代价可忽略。
func (e *Engine) maintain(now time.Time) {
	if n, err := e.ArchiveStale(now); err != nil {
		logging.Errorf("runner: 归档失败: %v", err)
	} else if n > 0 {
		log.Printf("runner: 归档 %d 个长期不可用的源", n)
	}
	if e.opt.CleanupAfter > 0 {
		if n, err := e.CleanupArchived(now); err != nil {
			logging.Errorf("runner: 清理归档源失败: %v", err)
		} else if n > 0 {
			log.Printf("runner: 清理 %d 个归档超期的源", n)
		}
	}
}

func minutes(v string) time.Duration {
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		n = 1
	}
	return time.Duration(n) * time.Minute
}
