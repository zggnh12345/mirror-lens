// Package metrics 导出 Prometheus 文本格式指标。
//
// 手写文本格式不引 client_golang：指标固定、标签全是封闭集合
// （场景、状态码、源类型、模式），类型上就塞不进 URL / IP / 文件名。
//
// 全局单注册表，未启用时记录函数都是空操作。
package metrics

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const prefix = "mirrorlens_"

// 耗时桶（秒）：命中几十毫秒、回源几十秒，跨三个数量级。
var durBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60, 120, 300}

// 吞吐量桶（字节/秒）：64 KiB/s ~ 50 MiB/s。
var tpBuckets = []float64{65536, 262144, 1048576, 4194304, 10485760, 52428800}

type httpKey struct {
	scene  string
	method string
	code   int
}

type cacheKey struct {
	scene  string
	result string
}

type srcKey struct {
	kind   string
	result string
}

type srcDurKey struct {
	kind string
	mode string
}

type srcStageKey struct {
	kind      string
	stage     string
	result    string
	errorCode string
}

type srcStageDurKey struct {
	stage  string
	result string
}

type srcBytesKey struct {
	id   int64
	kind string
}

// 候选源数量分布：1 表示没有备用源，超过 8 说明候选池很宽。
var candBuckets = []float64{1, 2, 3, 5, 8, 12, 20}

type hist struct {
	counts []uint64
	sum    float64
	n      uint64
}

func newHist(buckets []float64) *hist {
	return &hist{counts: make([]uint64, len(buckets)+1)} // 末格是 +Inf
}

func (h *hist) observe(v float64, buckets []float64) {
	i := sort.SearchFloat64s(buckets, v)
	if i >= len(buckets) {
		i = len(buckets) // +Inf
	}
	h.counts[i]++
	h.sum += v
	h.n++
}

// Registry 是所有计数器的容器。
type Registry struct {
	mu sync.Mutex

	httpReq   map[httpKey]uint64
	httpDur   map[string]*hist
	httpBytes map[string]uint64

	cache map[cacheKey]uint64
	tp    map[string]*hist

	srcReq map[srcKey]uint64
	// 3.5.39 F05：按阶段统计（新旧并存，不得相加；见 docs/3.5.39-metrics-compat.md）。
	srcStage    map[srcStageKey]uint64
	srcStageDur map[srcStageDurKey]*hist
	srcResp     map[string]uint64 // 收到真实响应的次数（429 率分母）
	src429      map[string]uint64
	srcMiss     map[srcMissKey]uint64

	// 响应头对冲：触发次数、按排名统计的胜出次数、额外发出的上游请求。
	hedgeTrigger uint64
	hedgeWins    [2]uint64
	hedgeExtra   uint64
	// 3.5.17：fb 静态抑制与 per-Registry 顺序重试。
	fbSuppressed  uint64
	registryRetry uint64
	// 3.5.16 Registry Manifest 竞速：与通用 Hedge 分开计量，
	// 否则两者混在一起既看不出竞速是否生效，也会污染既有 dashboard 查询。
	raceStarted    map[string]uint64 // layer|host -> 次数
	raceWins       [2]uint64         // 竞速中的名次胜出（1=首选 2=第二）
	raceExtra      uint64            // 竞速额外发出的上游请求
	raceCancel     uint64            // 输家被取消
	raceBodyFail   uint64            // 胜者正文校验失败
	raceFallback   uint64            // 竞速失败后顺序回退
	raceBudget     uint64            // 第二候选预算不足、未形成双路
	raceIneligible map[string]uint64 // 未获资格的原因
	// 3.5.18 18f：跨 Registry 运行结论计数，mode|outcome|vote 封闭标签。
	crossRun map[string]uint64
	srcDur   map[srcDurKey]*hist
	srcTTFB  map[srcDurKey]*hist
	inflight map[int64]int
	srclimit map[int64]int
	// P0 观测：闸门排队时长、并发占用的时间加权均值。
	gateWait    map[int64]*hist
	inflightAvg map[int64]float64
	// 3.0 Lease 账本（口径见 docs/concurrency.md）。
	leaseHeld          map[int64]int
	leaseReserved      map[int64]int
	leaseActive        map[int64]int
	leaseReclaiming    map[int64]int
	leaseBodies        map[int64]int
	leaseStuck         map[int64]int
	leaseCapNormal     map[int64]uint64
	leaseCapHand       map[int64]uint64
	leaseTransfer      map[int64]uint64
	leaseTransferF     map[int64]uint64
	leaseReclaimed     map[int64]uint64
	leaseRelHand       map[int64]uint64
	leaseWaitTO        map[int64]uint64
	leaseReclaimReason map[string]uint64
	leaseWait          map[int64]*hist
	// 每源实际写出的字节数，按协议分。
	srcBytes map[srcBytesKey]uint64
	cand     *hist
	// 3.5.39 F07：按 kind/mode 的候选数（旧 cand 不变，双写）。
	candByMode map[candModeKey]*hist
	// 3.5.39 F06：stale 结果计数（低基数 outcome 枚举）。
	staleOut map[string]uint64
	// forgotten 记住已删除的源：在途请求的迟到回调不能再把序列写回来。
	forgotten map[int64]bool
	limited   map[string]uint64

	// 目录 fsync 不被文件系统支持（EINVAL/ENOTSUP）的次数。
	dirSyncUnsupported uint64
	// 信任中转没能走钉住地址的次数：state=unresolved（改用系统解析）
	// 或 expired（直接拒绝拨号）。
	relayFallback map[string]uint64

	// 快照 gauge 由 janitor 刷新：抓取时重扫整盘，百万文件会卡死。
	haveCache  bool
	cacheBytes uint64
	cacheBlobs uint64
	cacheFree  uint64
	// layer 冷热快照：只统计 docker:blob:*，janitor 每轮刷新。
	haveLayers  bool
	layerCold   uint64
	layerTotal  uint64
	layerColdN  uint64
	layerTotalN uint64
	haveSources bool
	sources     map[SourceStat]uint64

	// 命中率滚动窗口：janitor 用与上轮的差值算本轮命中率，抓取只读 gauge。
	hitHits   map[string]*atomic.Uint64
	hitTotal  map[string]*atomic.Uint64
	haveRatio bool
	hitRatio  map[string]float64
	lastHits  map[string]uint64
	lastTotal map[string]uint64

	// 3.5.2 A2-2：Host 探测持久化调度的最小观测。
	// 标签是封闭集合，未知值折叠成 other（防御，不新开维度）。
	hprSched     map[string]uint64
	hprReject    map[string]uint64
	hprDelay     *hist
	hprPending   uint64
	haveHPending bool

	// 热度：累计请求数，janitor 取差值得到本轮请求量。
	sceneTotal map[string]*atomic.Uint64
	haveHot    bool
	sceneDelta map[string]uint64
	lastScene  map[string]uint64
}

// Host 探测重试延迟的固定桶（秒）。D1 裁定：不用默认桶，也不加抖动。
var hostProbeRetryBuckets = []float64{15, 30, 60, 120, 240, 480, 600}

// 两个标签集合都是封闭的；未知值落 other，避免标签维度被外部输入撑开。
var (
	hprSchedReasons = map[string]bool{
		"credential_pending": true, "local_execution": true,
		"commit_failed": true, "outcome_inconsistent": true,
	}
	hprRejectReasons = map[string]bool{
		"gen_mismatch": true, "cas_lost": true,
		"source_unavailable": true, "db_error": true,
	}
	hostProbeRetryReasonFallback = "other"
)

// New 返回空注册表。
func New() *Registry {
	return &Registry{
		httpReq:        map[httpKey]uint64{},
		httpDur:        map[string]*hist{},
		httpBytes:      map[string]uint64{},
		cache:          map[cacheKey]uint64{},
		tp:             map[string]*hist{},
		srcReq:         map[srcKey]uint64{},
		srcStage:       map[srcStageKey]uint64{},
		srcStageDur:    map[srcStageDurKey]*hist{},
		srcResp:        map[string]uint64{},
		src429:         map[string]uint64{},
		srcMiss:        map[srcMissKey]uint64{},
		srcDur:         map[srcDurKey]*hist{},
		srcTTFB:        map[srcDurKey]*hist{},
		raceStarted:    map[string]uint64{},
		raceIneligible: map[string]uint64{},
		// 3.5.18 18f：跨 Registry 运行结论计数，标签 mode|outcome|vote 均为封闭集合。
		crossRun:           map[string]uint64{},
		inflight:           map[int64]int{},
		srclimit:           map[int64]int{},
		gateWait:           map[int64]*hist{},
		inflightAvg:        map[int64]float64{},
		leaseHeld:          map[int64]int{},
		leaseReserved:      map[int64]int{},
		leaseActive:        map[int64]int{},
		leaseReclaiming:    map[int64]int{},
		leaseBodies:        map[int64]int{},
		leaseStuck:         map[int64]int{},
		leaseCapNormal:     map[int64]uint64{},
		leaseCapHand:       map[int64]uint64{},
		leaseTransfer:      map[int64]uint64{},
		leaseTransferF:     map[int64]uint64{},
		leaseReclaimed:     map[int64]uint64{},
		leaseRelHand:       map[int64]uint64{},
		leaseWaitTO:        map[int64]uint64{},
		leaseReclaimReason: map[string]uint64{},
		leaseWait:          map[int64]*hist{},
		srcBytes:           map[srcBytesKey]uint64{},
		cand:               newHist(candBuckets),
		candByMode:         map[candModeKey]*hist{},
		staleOut:           map[string]uint64{},
		hprSched:           map[string]uint64{},
		hprReject:          map[string]uint64{},
		hprDelay:           newHist(hostProbeRetryBuckets),
		forgotten:          map[int64]bool{},
		limited:            map[string]uint64{},
		relayFallback:      map[string]uint64{},
		sources:            map[SourceStat]uint64{},
		hitHits:            map[string]*atomic.Uint64{},
		hitTotal:           map[string]*atomic.Uint64{},
		hitRatio:           map[string]float64{},
		lastHits:           map[string]uint64{},
		lastTotal:          map[string]uint64{},
		sceneTotal:         map[string]*atomic.Uint64{},
		sceneDelta:         map[string]uint64{},
		lastScene:          map[string]uint64{},
	}
}

var current atomic.Pointer[Registry]

// Enable 建注册表并设为全局。
func Enable() *Registry {
	r := New()
	current.Store(r)
	return r
}

// Disable 关闭记录（测试用）。
func Disable() { current.Store(nil) }

// Get 返回当前注册表，没启用时是 nil。
func Get() *Registry { return current.Load() }

// ---------- 记录 ----------

// HTTP 记一次请求。scene 是封闭集合，不是 URL。
func HTTP(scene, method string, code int, d time.Duration, bytes int64, cache string) {
	r := current.Load()
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.httpReq[httpKey{scene, method, code}]++
	h := r.httpDur[scene]
	if h == nil {
		h = newHist(durBuckets)
		r.httpDur[scene] = h
	}
	h.observe(d.Seconds(), durBuckets)
	if bytes > 0 {
		r.httpBytes[scene] += uint64(bytes)
	}
	if cache != "" {
		r.cache[cacheKey{scene, cache}]++
		// hit 才算命中，miss/pass 只进分母。
		tot := r.hitTotal[scene]
		if tot == nil {
			tot = &atomic.Uint64{}
			r.hitTotal[scene] = tot
		}
		tot.Add(1)
		st := r.sceneTotal[scene]
		if st == nil {
			st = &atomic.Uint64{}
			r.sceneTotal[scene] = st
		}
		st.Add(1)
		if cache == "hit" {
			h := r.hitHits[scene]
			if h == nil {
				h = &atomic.Uint64{}
				r.hitHits[scene] = h
			}
			h.Add(1)
		}
	}
	// 吞吐只量回源：命中缓存时那是磁盘速度；
	// 不足 64 KiB 或 0.5s 内的样本抖动太大，跳过。
	if cache == "miss" && bytes >= 65536 && d >= 500*time.Millisecond {
		t := r.tp[scene]
		if t == nil {
			t = newHist(tpBuckets)
			r.tp[scene] = t
		}
		t.observe(float64(bytes)/d.Seconds(), tpBuckets)
	}
}

// SourceResultKind 把回源结果分成三种统计语义。
//
// 中性结果（404/410、401/403）既不进成功计数，也不进失败计数，
// 也不进 429 率分母——它们说明「这个源答得正常」，只是没内容或没资格。
type SourceResultKind int

const (
	SourceOK SourceResultKind = iota
	SourceNeutral
	SourceFail
)

func (k SourceResultKind) label() string {
	switch k {
	case SourceOK:
		return "ok"
	case SourceNeutral:
		return "neutral"
	default:
		return "fail"
	}
}

// SourceResult 记一次实际回源结果。
func SourceResult(kind string, res SourceResultKind, code int, mode string, d time.Duration) {
	r := current.Load()
	if r == nil {
		return
	}
	label := res.label()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.srcReq[srcKey{kind, label}]++
	// 只有拿到真实上游响应、且这次结果有成功/失败语义时才进 429 率分母：
	// 连不上/超时没有状态码，404/410、401/403 又答得正常，算进分母只会稀释比率。
	if code > 0 && res != SourceNeutral {
		r.srcResp[kind]++
	}
	if code == http.StatusTooManyRequests {
		r.src429[kind]++
	}
	if d > 0 {
		k := srcDurKey{kind, mode}
		h := r.srcDur[k]
		if h == nil {
			h = newHist(durBuckets)
			r.srcDur[k] = h
		}
		h.observe(d.Seconds(), durBuckets)
	}
}

// NormalizeSourceKind 把运行期 kind 归一为封闭协议族枚举（3.5.39 F05/F07 共用）。
// registry:<host> → registry；已知协议原样；其余 → other。旧指标不经此函数（保持不变）。
func NormalizeSourceKind(kind string) string {
	if strings.HasPrefix(kind, "registry:") {
		return "registry"
	}
	switch kind {
	case "docker", "ghcr", "github", "git", "raw", "registry":
		return kind
	default:
		return "other"
	}
}

func normStage(stage string) string {
	switch stage {
	case "probe", "fetch", "other":
		return stage
	default:
		return "other"
	}
}

var errCodeEnums = map[string]bool{
	"connect": true, "http_5xx": true, "body": true, "hash": true,
	"cancel": true, "lease_timeout": true, "other": true,
}

// deriveErrorCode 在 ErrKind 为空/未知的样本上按 code/result 派生（冻结判定表）。
// ErrKind 非空且在枚举内直接采用（含唯一显式写入点 parallel.go:1030 的 hash）。
func deriveErrorCode(errKind string, res SourceResultKind, code int) string {
	if errCodeEnums[errKind] {
		return errKind
	}
	if res == SourceOK {
		return "other"
	}
	switch code {
	case 401, 403, 404, 410:
		return "other"
	}
	if code == 408 || code == 429 || (code >= 500 && code <= 599) {
		return "http_5xx"
	}
	if code == 0 && res == SourceFail {
		return "connect"
	}
	return "other"
}

// SourceResultStage 记一次带阶段的回源结果（3.5.39 F05 新增）。
// 与旧 SourceResult 双写并存：旧指标语义不变；本函数只写新指标，两者不得相加。
// errKind 为调用方显式分类（仅 parallel.go:1030 写 hash）；空/未知按 code/res 派生。
// cancel/lease_timeout/body 在本指标内暂无生产写入点（见计划可达子集），枚举保留。
func SourceResultStage(kind, stage string, res SourceResultKind, code int, errKind string, d time.Duration) {
	r := current.Load()
	if r == nil {
		return
	}
	k := srcStageKey{
		kind:      NormalizeSourceKind(kind),
		stage:     normStage(stage),
		result:    res.label(),
		errorCode: deriveErrorCode(errKind, res, code),
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.srcStage[k]++
	if d > 0 {
		dk := srcStageDurKey{stage: k.stage, result: k.result}
		h := r.srcStageDur[dk]
		if h == nil {
			h = newHist(durBuckets)
			r.srcStageDur[dk] = h
		}
		h.observe(d.Seconds(), durBuckets)
	}
}

// srcMissKey 的 code 只有 404/410，由 SourceMiss 把关，保证标签封闭。
type srcMissKey struct {
	kind string
	code int
}

// HedgeTrigger 记录一次对冲触发（策略决策）。它不再同时增加「额外请求」：
// 触发后第二路可能因预算/名额没发出去，两个指标必须能分开读（D-03）。
func HedgeTrigger() {
	r := current.Load()
	if r == nil {
		return
	}
	r.mu.Lock()
	r.hedgeTrigger++
	r.mu.Unlock()
}

// HedgeExtraRequest 记录一次真正多打出去的上游请求。
func HedgeExtraRequest() {
	r := current.Load()
	if r == nil {
		return
	}
	r.mu.Lock()
	r.hedgeExtra++
	r.mu.Unlock()
}

// FallbackSuppressed 记录被静态抑制快照剔除的备用目标数。
func FallbackSuppressed(n int) {
	if n <= 0 {
		return
	}
	r := current.Load()
	if r == nil {
		return
	}
	r.mu.Lock()
	r.fbSuppressed += uint64(n)
	r.mu.Unlock()
}

// CrossRun 记录一次跨 Registry 调度结论（18f）。
// mode/outcome/vote 都折叠为封闭集合，避免外部输入撑开标签维度；不携带 URL/凭据/源 ID。
func CrossRun(mode, outcome, vote string) {
	modes := map[string]bool{"sequential": true, "race": true}
	outcomes := map[string]bool{"ok": true, "fallback": true, "fail": true, "noop": true}
	votes := map[string]bool{"confirmed": true, "mismatch": true, "authority_compare": true, "window_closed": true, "collecting": true, "none": true}
	if !modes[mode] {
		mode = "other"
	}
	if !outcomes[outcome] {
		outcome = "other"
	}
	if !votes[vote] {
		vote = "none"
	}
	r := current.Load()
	if r == nil {
		return
	}
	r.mu.Lock()
	r.crossRun[mode+"|"+outcome+"|"+vote]++
	r.mu.Unlock()
}

// RegistryRetry 记录一次顺序路径上的 per-Registry 重试（B16）。
func RegistryRetry() {
	r := current.Load()
	if r == nil {
		return
	}
	r.mu.Lock()
	r.registryRetry++
	r.mu.Unlock()
}

// RegistryRaceStarted 记一次真正形成双路的同 Host 竞速。
// layer 是固定枚举（A 阶段只有 same_host，B 阶段复用同一指标加 cross_registry）。
func RegistryRaceStarted(layer, host string) {
	if layer == "" {
		layer = "same_host"
	}
	r := current.Load()
	if r == nil {
		return
	}
	r.mu.Lock()
	r.raceStarted[layer+"|"+host]++
	r.mu.Unlock()
}

// RegistryRaceExtra 记录竞速真正多发出去的上游请求（每启动一路计一次）。
// 只在 attempt 实际拨号后计数，预算不足或被取消的那一路不计。
func RegistryRaceExtra() {
	if r := current.Load(); r != nil {
		r.mu.Lock()
		r.raceExtra++
		r.mu.Unlock()
	}
}

// RegistryRaceWin 记录竞速胜出的名次（1 = 第一候选，2 = 第二候选）。
func RegistryRaceWin(rank int) {
	if rank < 1 || rank > 2 {
		return
	}
	r := current.Load()
	if r == nil {
		return
	}
	r.mu.Lock()
	r.raceWins[rank-1]++
	r.mu.Unlock()
}

// RegistryRaceCancel 记录输家被取消（竞速正常结束的一半）。
func RegistryRaceCancel() {
	if r := current.Load(); r != nil {
		r.mu.Lock()
		r.raceCancel++
		r.mu.Unlock()
	}
}

// RegistryRaceBodyFail 记录胜者正文校验失败（不提交缓存、走顺序回退）。
func RegistryRaceBodyFail() {
	if r := current.Load(); r != nil {
		r.mu.Lock()
		r.raceBodyFail++
		r.mu.Unlock()
	}
}

// RegistryRaceFallback 记录竞速失败后回到顺序回源。
func RegistryRaceFallback() {
	if r := current.Load(); r != nil {
		r.mu.Lock()
		r.raceFallback++
		r.mu.Unlock()
	}
}

// RegistryRaceBudgetSkip 记录第二候选因并发预算不足没有启动。
func RegistryRaceBudgetSkip() {
	if r := current.Load(); r != nil {
		r.mu.Lock()
		r.raceBudget++
		r.mu.Unlock()
	}
}

// RegistryRaceIneligible 记录请求未进入竞速的原因，标签是固定枚举。
func RegistryRaceIneligible(reason string) {
	switch reason {
	case "host_off", "no_star", "one_candidate", "not_digest",
		"official_only", "revalidate", "cache_hit", "sched_off", "head", "private":
	default:
		reason = "other"
	}
	if r := current.Load(); r != nil {
		r.mu.Lock()
		r.raceIneligible[reason]++
		r.mu.Unlock()
	}
}

// HedgeWin 记录胜出者的候选排名（1 = 首选源，2 = 备用源）。
func HedgeWin(rank int) {
	if rank < 1 || rank > 2 {
		return
	}
	r := current.Load()
	if r == nil {
		return
	}
	r.mu.Lock()
	r.hedgeWins[rank-1]++
	r.mu.Unlock()
}

// SourceMiss 记一次源上没有该资源。镜像少一个文件不代表源站坏了，
// 故不进健康分、不进避退，单独计数。
func SourceMiss(kind string, code int) {
	if code != http.StatusNotFound && code != http.StatusGone {
		return
	}
	r := current.Load()
	if r == nil {
		return
	}
	r.mu.Lock()
	r.srcMiss[srcMissKey{kind, code}]++
	r.mu.Unlock()
}

// SourceTTFB 记首字节耗时，与 SourceResult 的完整耗时分成两个指标：
// stream 请求 TTFB 80ms、传完 40s，混在一个直方图里两个数都读不出。
func SourceTTFB(kind, mode string, d time.Duration) {
	r := current.Load()
	if r == nil || d <= 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	k := srcDurKey{kind, mode}
	h := r.srcTTFB[k]
	if h == nil {
		h = newHist(durBuckets)
		r.srcTTFB[k] = h
	}
	h.observe(d.Seconds(), durBuckets)
}

// SourceInflight 调整某台源当前的并发占用（+1 进入，-1 退出）。
func SourceInflight(id int64, delta int) {
	r := current.Load()
	if r == nil || id == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.forgotten[id] {
		if delta <= 0 {
			return // 已删除：迟到的退出不该复活序列
		}
		delete(r.forgotten, id) // 同 id 的新请求：源又活了
	}
	v := r.inflight[id] + delta
	if v <= 0 {
		delete(r.inflight, id)
		return
	}
	r.inflight[id] = v
}

// ForgetSource 清掉某源的逐源指标：源删了序列还在，
// id 复用后新源会背上旧数字。
func ForgetSource(id int64) {
	r := current.Load()
	if r == nil || id == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.inflight, id)
	delete(r.srclimit, id)
	delete(r.gateWait, id)
	delete(r.inflightAvg, id)
	delete(r.leaseHeld, id)
	delete(r.leaseReserved, id)
	delete(r.leaseActive, id)
	delete(r.leaseReclaiming, id)
	delete(r.leaseBodies, id)
	delete(r.leaseStuck, id)
	delete(r.leaseCapNormal, id)
	delete(r.leaseCapHand, id)
	delete(r.leaseTransfer, id)
	delete(r.leaseTransferF, id)
	delete(r.leaseReclaimed, id)
	delete(r.leaseRelHand, id)
	delete(r.leaseWaitTO, id)
	delete(r.leaseWait, id)
	for k := range r.srcBytes {
		if k.id == id {
			delete(r.srcBytes, k)
		}
	}
	r.forgotten[id] = true
}

// SourceLimit 记录某源当前并发上限（动态调度会改）。
func SourceLimit(id int64, n int) {
	r := current.Load()
	if r == nil || id == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.forgotten, id) // 有新上报说明源存在
	r.srclimit[id] = n
}

// SourceGateWait 记一次因该源并发满员而排队等待的时长。
// 只统计真正等待过并最终拿到名额的请求，ctx 取消不计。
func SourceGateWait(id int64, d time.Duration) {
	r := current.Load()
	if r == nil || id == 0 || d <= 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.forgotten[id] {
		return
	}
	h := r.gateWait[id]
	if h == nil {
		h = newHist(durBuckets)
		r.gateWait[id] = h
	}
	h.observe(d.Seconds(), durBuckets)
}

// SourceBytes 记该源实际写出的字节数。
func SourceBytes(id int64, kind string, n int64) {
	r := current.Load()
	if r == nil || id == 0 || n <= 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.forgotten[id] {
		return
	}
	r.srcBytes[srcBytesKey{id, kind}] += uint64(n)
}

type candModeKey struct {
	kind string
	mode string
}

var candModeEnums = map[string]bool{"normal": true, "parallel": true, "other": true}

func normCandMode(mode string) string {
	if candModeEnums[mode] {
		return mode
	}
	return "other"
}

// SourceCandidatesByMode 按 kind/mode 记候选数（与旧 SourceCandidates 双写，互不影响）。
func SourceCandidatesByMode(kind, mode string, n int) {
	r := current.Load()
	if r == nil || n < 0 {
		return
	}
	k := candModeKey{kind: NormalizeSourceKind(kind), mode: normCandMode(mode)}
	r.mu.Lock()
	defer r.mu.Unlock()
	h := r.candByMode[k]
	if h == nil {
		h = newHist(candBuckets)
		r.candByMode[k] = h
	}
	h.observe(float64(n), candBuckets)
}

// StaleOutcomeInc 记一次 stale 结果（outcome 封闭枚举折叠）(3.5.39 F06)。
func StaleOutcomeInc(outcome string) {
	switch outcome {
	case "ok", "fail", "neutral":
	default:
		outcome = "other"
	}
	r := current.Load()
	if r == nil {
		return
	}
	r.mu.Lock()
	r.staleOut[outcome]++
	r.mu.Unlock()
}

// SourceCandidates 记一次选源拿到的候选数量。
func SourceCandidates(n int) {
	r := current.Load()
	if r == nil || n < 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cand.observe(float64(n), candBuckets)
}

// SourceInflightAvg 记录该源并发占用数的时间加权平均值。
func SourceInflightAvg(id int64, avg float64) {
	r := current.Load()
	if r == nil || id == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.forgotten[id] {
		return
	}
	r.inflightAvg[id] = avg
}

// RateLimited 记一次入口限流拒绝。
func RateLimited(layer string) {
	r := current.Load()
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.limited[layer]++
}

// DirSyncUnsupported 记一次「文件系统不支持目录 fsync」。
// 这不是成功，只表示提交路径拿不到目录项持久性保证。
func DirSyncUnsupported() {
	r := current.Load()
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.dirSyncUnsupported++
}

// RelayFallback 记一次没用上钉住地址的拨号。
// state 是封闭集合：unresolved / expired。
func RelayFallback(state string) {
	r := current.Load()
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.relayFallback[state]++
}

// HostProbeRetryScheduled 记一次成功写入的持久化退避。
// reason 是封闭集合：credential_pending / local_execution / commit_failed /
// outcome_inconsistent；未知值折叠为 other。
func HostProbeRetryScheduled(reason string) {
	r := current.Load()
	if r == nil {
		return
	}
	if !hprSchedReasons[reason] {
		reason = hostProbeRetryReasonFallback
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hprSched[reason]++
}

// HostProbeRetryRejected 记一次被 CAS 拒绝的调度写入。
// reason 是封闭集合：gen_mismatch / cas_lost / source_unavailable / db_error。
func HostProbeRetryRejected(reason string) {
	r := current.Load()
	if r == nil {
		return
	}
	if !hprRejectReasons[reason] {
		reason = hostProbeRetryReasonFallback
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hprReject[reason]++
}

// HostProbeRetryDelay 记录一次实际写入的退避间隔。
func HostProbeRetryDelay(d time.Duration) {
	r := current.Load()
	if r == nil || d <= 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hprDelay.observe(d.Seconds(), hostProbeRetryBuckets)
}

// SetHostProbeRetryPending 刷新「退避中」的 Host 数。
// 必须由 SQL 统计（retry_failures>0 AND next_probe_at>now），不得用内存推算。
func SetHostProbeRetryPending(n uint64) {
	r := current.Load()
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hprPending = n
	r.haveHPending = true
}

// SourceStat 是源站数标签。status 为封闭集合
// （pending|usable|degraded|dead|blocked|archived），kind 是协议名。
type SourceStat struct {
	Kind   string
	Status string
}

// SetCache 刷新缓存盘快照（字节/条目/剩余），由 janitor 每轮调用。
func SetCache(bytes, blobs, free uint64) {
	r := current.Load()
	if r == nil {
		return
	}
	r.mu.Lock()
	r.haveCache = true
	r.cacheBytes = bytes
	r.cacheBlobs = blobs
	r.cacheFree = free
	r.mu.Unlock()
}

// SetLayerCold 刷新 layer 冷热快照（字节与条目数）。冷 = last_hit 超过阈值。
func SetLayerCold(cold, total, coldN, totalN uint64) {
	r := current.Load()
	if r == nil {
		return
	}
	r.mu.Lock()
	r.haveLayers = true
	r.layerCold, r.layerTotal = cold, total
	r.layerColdN, r.layerTotalN = coldN, totalN
	r.mu.Unlock()
}

// LayerColdView 给面板用：冷字节、总字节、冷条目、总条目、占比。
func LayerColdView() (cold, total, coldN, totalN uint64, ok bool) {
	r := current.Load()
	if r == nil {
		return 0, 0, 0, 0, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.haveLayers {
		return 0, 0, 0, 0, false
	}
	return r.layerCold, r.layerTotal, r.layerColdN, r.layerTotalN, true
}

// SetSources 刷新源站数快照。
func SetSources(m map[SourceStat]uint64) {
	r := current.Load()
	if r == nil {
		return
	}
	r.mu.Lock()
	r.haveSources = true
	r.sources = m
	r.mu.Unlock()
}

// SnapshotHitRatio 由 janitor 周期调用，用与上轮的差值算本轮命中率：
// 累计比会让启动时的冷启动未命中永久拉低曲线。
func SnapshotHitRatio() {
	r := current.Load()
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for scene, tot := range r.hitTotal {
		now := tot.Load()
		h := r.hitHits[scene]
		nh := uint64(0)
		if h != nil {
			nh = h.Load()
		}
		lastT := r.lastTotal[scene]
		lastH := r.lastHits[scene]
		dt := now - lastT
		if dt > 0 {
			r.hitRatio[scene] = float64(nh-lastH) / float64(dt)
		} else {
			r.hitRatio[scene] = 0 // 本周期无流量，归零避免 stale
		}
		r.lastTotal[scene] = now
		r.lastHits[scene] = nh
	}
	r.haveRatio = true
}

// SnapshotSceneHotness 由 janitor 周期取累计请求数差值，写入 sceneDelta。
func SnapshotSceneHotness() {
	r := current.Load()
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for scene, c := range r.sceneTotal {
		now := c.Load()
		r.sceneDelta[scene] = now - r.lastScene[scene] // 零流量时差值自然为 0
		r.lastScene[scene] = now
	}
	r.haveHot = true
}

// ---------- HTTP ----------

// Scene 把路径压成有限场景：绝不把 URL 当标签。
func Scene(path string) string {
	switch {
	case strings.HasPrefix(path, "/v2/"):
		return "docker"
	case strings.HasPrefix(path, "/gh/"):
		return "github-release"
	case strings.HasPrefix(path, "/raw/"):
		return "github-raw"
	case strings.HasPrefix(path, "/git/"):
		return "git"
	case strings.HasPrefix(path, "/http/"):
		return "http"
	case strings.HasPrefix(path, "/api/"):
		return "api"
	case path == "/healthz":
		return "healthz"
	case path == "/metrics":
		return "metrics"
	case path == "/" || path == "/login" || path == "/setup" || strings.HasSuffix(path, ".css") ||
		strings.HasSuffix(path, ".js") || strings.HasSuffix(path, ".svg"):
		return "panel"
	}
	return "other"
}

func method(m string) string {
	switch m {
	case "GET", "HEAD", "POST", "PUT", "DELETE", "OPTIONS":
		return m
	}
	return "other"
}

// cacheResult 把 X-ML-Cache 归一成三值；无此头返回空。
func cacheResult(v string) string {
	switch strings.ToUpper(strings.TrimSpace(v)) {
	case "HIT", "HIT-REVAL":
		return "hit"
	case "MISS":
		return "miss"
	case "PASS":
		return "pass"
	}
	return ""
}

type recorder struct {
	http.ResponseWriter
	code  int
	bytes int64
}

func (w *recorder) WriteHeader(c int) {
	if w.code == 0 {
		w.code = c
	}
	w.ResponseWriter.WriteHeader(c)
}

func (w *recorder) Write(p []byte) (int, error) {
	if w.code == 0 {
		w.code = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(p)
	w.bytes += int64(n)
	return n, err
}

// Flush 透传，包一层不能吃掉 Flusher。
func (w *recorder) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap 透传底层 writer，供 ResponseController 设超时等。
func (w *recorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Middleware 记录每个请求；放最外层，限流的 429 也要统计。
func Middleware(next http.Handler) http.Handler {
	if current.Load() == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scene := Scene(r.URL.Path)
		if scene == "metrics" {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		rec := &recorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		if rec.code == 0 {
			rec.code = http.StatusOK
		}
		HTTP(scene, method(r.Method), rec.code, time.Since(start), rec.bytes,
			cacheResult(rec.Header().Get("X-ML-Cache")))
	})
}

// Handler 输出 Prometheus 文本格式。
func (r *Registry) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(r.render())
	})
}

// String 返回当前注册表的 Prometheus 文本（测试与诊断用）。
func (r *Registry) String() string { return string(r.render()) }

func (r *Registry) render() []byte {
	r.mu.Lock()
	defer r.mu.Unlock()

	var b strings.Builder
	if len(r.httpReq) > 0 {
		b.WriteString("# HELP " + prefix + "http_requests_total 按场景、方法、状态码统计的请求数\n")
		b.WriteString("# TYPE " + prefix + "http_requests_total counter\n")
		for _, k := range sortedHTTP(r.httpReq) {
			fmt.Fprintf(&b, "%shttp_requests_total{scene=%q,method=%q,code=%q} %d\n",
				prefix, k.scene, k.method, strconv.Itoa(k.code), r.httpReq[k])
		}
	}
	writeHist(&b, prefix+"http_request_duration_seconds", "请求耗时（秒），按场景", "scene",
		r.httpDur, durBuckets)
	if len(r.httpBytes) > 0 {
		b.WriteString("# HELP " + prefix + "http_response_bytes_total 写给客户端的响应字节数\n")
		b.WriteString("# TYPE " + prefix + "http_response_bytes_total counter\n")
		for _, s := range sortedKeys(r.httpBytes) {
			fmt.Fprintf(&b, "%shttp_response_bytes_total{scene=%q} %d\n", prefix, s, r.httpBytes[s])
		}
	}
	if len(r.cache) > 0 {
		b.WriteString("# HELP " + prefix + "cache_requests_total 缓存查询结果（hit/miss/pass）\n")
		b.WriteString("# TYPE " + prefix + "cache_requests_total counter\n")
		for _, k := range sortedCache(r.cache) {
			fmt.Fprintf(&b, "%scache_requests_total{scene=%q,result=%q} %d\n", prefix, k.scene, k.result, r.cache[k])
		}
	}
	// 缓存盘快照，janitor 按时刷新
	if r.haveCache {
		b.WriteString("# HELP " + prefix + "cache_bytes 缓存盘当前占用字节（磁盘实测，非索引之和）\n")
		b.WriteString("# TYPE " + prefix + "cache_bytes gauge\n")
		fmt.Fprintf(&b, "%scache_bytes %d\n", prefix, r.cacheBytes)
		b.WriteString("# HELP " + prefix + "cache_blobs 缓存条目数\n")
		b.WriteString("# TYPE " + prefix + "cache_blobs gauge\n")
		fmt.Fprintf(&b, "%scache_blobs %d\n", prefix, r.cacheBlobs)
		b.WriteString("# HELP " + prefix + "cache_free_bytes 缓存盘剩余字节\n")
		b.WriteString("# TYPE " + prefix + "cache_free_bytes gauge\n")
		fmt.Fprintf(&b, "%scache_free_bytes %d\n", prefix, r.cacheFree)
	}
	if r.haveLayers {
		b.WriteString("# HELP " + prefix + "layer_cold_bytes 超过冷阈值未再命中的 layer 字节\n")
		b.WriteString("# TYPE " + prefix + "layer_cold_bytes gauge\n")
		fmt.Fprintf(&b, "%slayer_cold_bytes %d\n", prefix, r.layerCold)
		b.WriteString("# HELP " + prefix + "layer_total_bytes 全部 layer 字节\n")
		b.WriteString("# TYPE " + prefix + "layer_total_bytes gauge\n")
		fmt.Fprintf(&b, "%slayer_total_bytes %d\n", prefix, r.layerTotal)
		b.WriteString("# HELP " + prefix + "layer_cold_entries 冷 layer 条目数\n")
		b.WriteString("# TYPE " + prefix + "layer_cold_entries gauge\n")
		fmt.Fprintf(&b, "%slayer_cold_entries %d\n", prefix, r.layerColdN)
		b.WriteString("# HELP " + prefix + "layer_total_entries layer 条目总数\n")
		b.WriteString("# TYPE " + prefix + "layer_total_entries gauge\n")
		fmt.Fprintf(&b, "%slayer_total_entries %d\n", prefix, r.layerTotalN)
		ratio := 0.0
		if r.layerTotal > 0 {
			ratio = float64(r.layerCold) / float64(r.layerTotal)
		}
		b.WriteString("# HELP " + prefix + "layer_cold_ratio 冷 layer 字节占比\n")
		b.WriteString("# TYPE " + prefix + "layer_cold_ratio gauge\n")
		fmt.Fprintf(&b, "%slayer_cold_ratio %.4f\n", prefix, ratio)
	}
	// 源站数快照
	if r.haveSources {
		b.WriteString("# HELP " + prefix + "sources 各协议/状态的源站数量\n")
		b.WriteString("# TYPE " + prefix + "sources gauge\n")
		for _, k := range sortedSrcStat(r.sources) {
			fmt.Fprintf(&b, "%ssources{kind=%q,status=%q} %d\n", prefix, k.Kind, k.Status, r.sources[k])
		}
	}

	// 命中率：janitor 每轮用差值算
	if r.haveRatio {
		b.WriteString("# HELP " + prefix + "cache_hit_ratio 最近一个周期内的缓存命中率（0~1）\n")
		b.WriteString("# TYPE " + prefix + "cache_hit_ratio gauge\n")
		for _, s := range sortedKeys(r.hitRatio) {
			fmt.Fprintf(&b, "%scache_hit_ratio{scene=%q} %s\n", prefix, s, trimFloat(r.hitRatio[s]))
		}
	}

	// 热度：janitor 每轮取差值
	if r.haveHot {
		b.WriteString("# HELP " + prefix + "scene_requests_delta 最近一个周期内的场景请求量（热度）\n")
		b.WriteString("# TYPE " + prefix + "scene_requests_delta gauge\n")
		for _, s := range sortedKeys(r.sceneDelta) {
			fmt.Fprintf(&b, "%sscene_requests_delta{scene=%q} %d\n", prefix, s, r.sceneDelta[s])
		}
	}

	writeHist(&b, prefix+"download_throughput_bytes_per_second",
		"回源响应的端到端吞吐量（字节/秒），仅统计未命中缓存的响应", "scene", r.tp, tpBuckets)
	if len(r.srcReq) > 0 {
		b.WriteString("# HELP " + prefix + "source_requests_total 回源结果（ok/fail）\n")
		b.WriteString("# TYPE " + prefix + "source_requests_total counter\n")
		for _, k := range sortedSrc(r.srcReq) {
			fmt.Fprintf(&b, "%ssource_requests_total{kind=%q,result=%q} %d\n", prefix, k.kind, k.result, r.srcReq[k])
		}
	}
	if len(r.srcStage) > 0 {
		b.WriteString("# HELP " + prefix + "source_requests_by_stage_total 回源结果（按阶段，与旧指标并存、不得相加）\n")
		b.WriteString("# TYPE " + prefix + "source_requests_by_stage_total counter\n")
		for _, k := range sortedSrcStage(r.srcStage) {
			fmt.Fprintf(&b, "%ssource_requests_by_stage_total{kind=%q,stage=%q,result=%q,error_code=%q} %d\n", prefix, k.kind, k.stage, k.result, k.errorCode, r.srcStage[k])
		}
	}
	if len(r.src429) > 0 {
		b.WriteString("# HELP " + prefix + "source_429_total 上游返回 429 的次数\n")
		b.WriteString("# TYPE " + prefix + "source_429_total counter\n")
		for _, s := range sortedKeys(r.src429) {
			fmt.Fprintf(&b, "%ssource_429_total{kind=%q} %d\n", prefix, s, r.src429[s])
		}
	}
	if len(r.srcMiss) > 0 {
		b.WriteString("# HELP " + prefix + "source_miss_total 源上没有这个资源的次数（404/410，不计为源站故障）\n")
		b.WriteString("# TYPE " + prefix + "source_miss_total counter\n")
		for _, k := range sortedMissKeys(r.srcMiss) {
			fmt.Fprintf(&b, "%ssource_miss_total{kind=%q,code=%q} %d\n", prefix, k.kind, strconv.Itoa(k.code), r.srcMiss[k])
		}
	}
	if r.hedgeTrigger > 0 {
		b.WriteString("# HELP " + prefix + "hedge_triggered_total 触发响应头对冲的次数\n")
		b.WriteString("# TYPE " + prefix + "hedge_triggered_total counter\n")
		fmt.Fprintf(&b, "%shedge_triggered_total %d\n", prefix, r.hedgeTrigger)
		b.WriteString("# HELP " + prefix + "hedge_extra_requests_total 对冲额外发出的上游请求数\n")
		b.WriteString("# TYPE " + prefix + "hedge_extra_requests_total counter\n")
		fmt.Fprintf(&b, "%shedge_extra_requests_total %d\n", prefix, r.hedgeExtra)
		b.WriteString("# HELP " + prefix + "hedge_wins_total 对冲中按排名胜出的次数\n")
		b.WriteString("# TYPE " + prefix + "hedge_wins_total counter\n")
		fmt.Fprintf(&b, "%shedge_wins_total{rank=\"1\"} %d\n", prefix, r.hedgeWins[0])
		fmt.Fprintf(&b, "%shedge_wins_total{rank=\"2\"} %d\n", prefix, r.hedgeWins[1])
	}
	if r.fbSuppressed > 0 {
		b.WriteString("# HELP " + prefix + "fallback_suppressed_total 被静态抑制快照剔除的备用目标数\n")
		b.WriteString("# TYPE " + prefix + "fallback_suppressed_total counter\n")
		fmt.Fprintf(&b, "%sfallback_suppressed_total %d\n", prefix, r.fbSuppressed)
	}
	if r.registryRetry > 0 {
		b.WriteString("# HELP " + prefix + "registry_retry_total 顺序路径 per-Registry 重试次数（B16）\n")
		b.WriteString("# TYPE " + prefix + "registry_retry_total counter\n")
		fmt.Fprintf(&b, "%sregistry_retry_total %d\n", prefix, r.registryRetry)
	}
	if len(r.raceStarted) > 0 {
		b.WriteString("# HELP " + prefix + "registry_race_started_total 形成同 Host 双路竞速的次数\n")
		b.WriteString("# TYPE " + prefix + "registry_race_started_total counter\n")
		for _, k := range sortedKeys(r.raceStarted) {
			layer, host := k, ""
			if i := strings.IndexByte(k, '|'); i >= 0 {
				layer, host = k[:i], k[i+1:]
			}
			fmt.Fprintf(&b, "%sregistry_race_started_total{layer=%q,host=%q} %d\n", prefix, layer, host, r.raceStarted[k])
		}
		b.WriteString("# HELP " + prefix + "registry_race_extra_requests_total 竞速额外发出的上游请求数\n")
		b.WriteString("# TYPE " + prefix + "registry_race_extra_requests_total counter\n")
		fmt.Fprintf(&b, "%sregistry_race_extra_requests_total %d\n", prefix, r.raceExtra)
		b.WriteString("# HELP " + prefix + "registry_race_wins_total 竞速按名次胜出的次数\n")
		b.WriteString("# TYPE " + prefix + "registry_race_wins_total counter\n")
		fmt.Fprintf(&b, "%sregistry_race_wins_total{rank=\"1\"} %d\n", prefix, r.raceWins[0])
		fmt.Fprintf(&b, "%sregistry_race_wins_total{rank=\"2\"} %d\n", prefix, r.raceWins[1])
		b.WriteString("# HELP " + prefix + "registry_race_cancelled_total 竞速中被取消的输家次数\n")
		b.WriteString("# TYPE " + prefix + "registry_race_cancelled_total counter\n")
		fmt.Fprintf(&b, "%sregistry_race_cancelled_total %d\n", prefix, r.raceCancel)
		b.WriteString("# HELP " + prefix + "registry_race_body_failures_total 竞速胜者正文校验失败次数（不入缓存）\n")
		b.WriteString("# TYPE " + prefix + "registry_race_body_failures_total counter\n")
		fmt.Fprintf(&b, "%sregistry_race_body_failures_total %d\n", prefix, r.raceBodyFail)
		b.WriteString("# HELP " + prefix + "registry_race_fallback_total 竞速失败后回到顺序回源的次数\n")
		b.WriteString("# TYPE " + prefix + "registry_race_fallback_total counter\n")
		fmt.Fprintf(&b, "%sregistry_race_fallback_total %d\n", prefix, r.raceFallback)
		b.WriteString("# HELP " + prefix + "registry_race_budget_skipped_total 第二候选并发预算不足、未形成双路的次数\n")
		b.WriteString("# TYPE " + prefix + "registry_race_budget_skipped_total counter\n")
		fmt.Fprintf(&b, "%sregistry_race_budget_skipped_total %d\n", prefix, r.raceBudget)
	}
	if len(r.crossRun) > 0 {
		b.WriteString("# HELP " + prefix + "cross_run_total 跨 Registry 调度结论次数（18f，封闭标签）\n")
		b.WriteString("# TYPE " + prefix + "cross_run_total counter\n")
		for _, k := range sortedKeys(r.crossRun) {
			parts := strings.Split(k, "|")
			mode, outcome, vote := "other", "other", "none"
			if len(parts) == 3 {
				mode, outcome, vote = parts[0], parts[1], parts[2]
			}
			fmt.Fprintf(&b, "%scross_run_total{mode=%q,outcome=%q,vote=%q} %d\n", prefix, mode, outcome, vote, r.crossRun[k])
		}
	}
	if len(r.raceIneligible) > 0 {
		b.WriteString("# HELP " + prefix + "registry_race_ineligible_total 未进入竞速的请求数（按原因）\n")
		b.WriteString("# TYPE " + prefix + "registry_race_ineligible_total counter\n")
		for _, k := range sortedKeys(r.raceIneligible) {
			fmt.Fprintf(&b, "%sregistry_race_ineligible_total{reason=%q} %d\n", prefix, k, r.raceIneligible[k])
		}
	}
	if len(r.srcResp) > 0 {
		b.WriteString("# HELP " + prefix + "source_http_responses_total 收到真实 HTTP 响应的次数（429 率的分母）\n")
		b.WriteString("# TYPE " + prefix + "source_http_responses_total counter\n")
		for _, s := range sortedKeys(r.srcResp) {
			fmt.Fprintf(&b, "%ssource_http_responses_total{kind=%q} %d\n", prefix, s, r.srcResp[s])
		}
	}
	writeHist2(&b, prefix+"source_fetch_duration_seconds",
		"回源完整耗时（秒）：mode=single 整次回源，stream 整次流式传输，chunk 单段", r.srcDur, durBuckets)
	// 首字节单独一列：调度看整次耗时，运维看源站响应速度。
	if len(r.srcTTFB) > 0 {
		writeHist2(&b, prefix+"source_ttfb_seconds",
			"回源首字节耗时（秒）：mode=stream 从发出请求到收到响应头", r.srcTTFB, durBuckets)
	}
	// 并发上限（动态调度调整后）
	if len(r.srclimit) > 0 {
		lids := make([]int64, 0, len(r.srclimit))
		for id := range r.srclimit {
			lids = append(lids, id)
		}
		sort.Slice(lids, func(i, j int) bool { return lids[i] < lids[j] })
		b.WriteString("# HELP " + prefix + "source_concurrency_limit 源站当前并发上限（动态调整）\n")
		b.WriteString("# TYPE " + prefix + "source_concurrency_limit gauge\n")
		for _, id := range lids {
			fmt.Fprintf(&b, "%ssource_concurrency_limit{source_id=%q} %d\n", prefix, strconv.FormatInt(id, 10), r.srclimit[id])
		}
	}
	ids := make([]int64, 0, len(r.inflight))
	for id := range r.inflight {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if len(ids) > 0 {
		b.WriteString("# HELP " + prefix + "source_inflight 源站当前并发占用数\n")
		b.WriteString("# TYPE " + prefix + "source_inflight gauge\n")
		for _, id := range ids {
			fmt.Fprintf(&b, "%ssource_inflight{source_id=%q} %d\n", prefix, strconv.FormatInt(id, 10), r.inflight[id])
		}
	}
	if len(r.gateWait) > 0 {
		wids := make([]int64, 0, len(r.gateWait))
		for id := range r.gateWait {
			wids = append(wids, id)
		}
		sort.Slice(wids, func(i, j int) bool { return wids[i] < wids[j] })
		b.WriteString("# HELP " + prefix + "source_gate_wait_seconds 因该源并发满员而排队等待的时长（秒）\n")
		b.WriteString("# TYPE " + prefix + "source_gate_wait_seconds histogram\n")
		for _, id := range wids {
			writeHistBody(&b, prefix+"source_gate_wait_seconds", "source_id", strconv.FormatInt(id, 10), r.gateWait[id], durBuckets)
		}
	}
	if len(r.srcBytes) > 0 {
		keys := make([]srcBytesKey, 0, len(r.srcBytes))
		for k := range r.srcBytes {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool {
			if keys[i].id != keys[j].id {
				return keys[i].id < keys[j].id
			}
			return keys[i].kind < keys[j].kind
		})
		b.WriteString("# HELP " + prefix + "source_bytes_total 各源实际写出的字节数（按协议）\n")
		b.WriteString("# TYPE " + prefix + "source_bytes_total counter\n")
		for _, k := range keys {
			fmt.Fprintf(&b, "%ssource_bytes_total{source_id=%q,kind=%q} %d\n", prefix,
				strconv.FormatInt(k.id, 10), k.kind, r.srcBytes[k])
		}
	}
	if r.cand != nil && r.cand.n > 0 {
		b.WriteString("# HELP " + prefix + "source_candidate_count 每次选源拿到的候选源数量分布\n")
		b.WriteString("# TYPE " + prefix + "source_candidate_count histogram\n")
		var cum uint64
		for i, le := range candBuckets {
			cum += r.cand.counts[i]
			fmt.Fprintf(&b, "%ssource_candidate_count_bucket{le=%q} %d\n", prefix, trimFloat(le), cum)
		}
		cum += r.cand.counts[len(candBuckets)]
		fmt.Fprintf(&b, "%ssource_candidate_count_bucket{le=\"+Inf\"} %d\n", prefix, cum)
		fmt.Fprintf(&b, "%ssource_candidate_count_sum %s\n", prefix, trimFloat(r.cand.sum))
		fmt.Fprintf(&b, "%ssource_candidate_count_count %d\n", prefix, r.cand.n)
	}
	if len(r.staleOut) > 0 {
		b.WriteString("# HELP " + prefix + "stale_outcomes_total stale 结果次数（按 outcome 封闭枚举）\n")
		b.WriteString("# TYPE " + prefix + "stale_outcomes_total counter\n")
		for _, k := range sortedKeys(r.staleOut) {
			fmt.Fprintf(&b, "%sstale_outcomes_total{outcome=%q} %d\n", prefix, k, r.staleOut[k])
		}
	}
	writeHistStageDur(&b, r.srcStageDur)
	writeHistCandByMode(&b, r)
	if len(r.inflightAvg) > 0 {
		aids := make([]int64, 0, len(r.inflightAvg))
		for id := range r.inflightAvg {
			aids = append(aids, id)
		}
		sort.Slice(aids, func(i, j int) bool { return aids[i] < aids[j] })
		b.WriteString("# HELP " + prefix + "source_inflight_avg 源并发占用数的时间加权平均值（自启动起）\n")
		b.WriteString("# TYPE " + prefix + "source_inflight_avg gauge\n")
		for _, id := range aids {
			fmt.Fprintf(&b, "%ssource_inflight_avg{source_id=%q} %s\n", prefix, strconv.FormatInt(id, 10), trimFloat(r.inflightAvg[id]))
		}
	}
	r.writeLease(&b)
	r.writeAttempt(&b)
	r.writeAuth(&b)
	r.writeMidfill(&b)
	r.writeBlobRecovery(&b)
	r.writePreflight(&b)
	r.writeRecoveryTiming(&b)
	r.writeGHMeta(&b)
	r.writeQuota(&b)
	if len(r.relayFallback) > 0 {
		b.WriteString("# HELP " + prefix + "relay_fallback_total 信任中转未走钉住地址的次数（unresolved=沿用系统解析，expired=拒绝拨号）\n")
		b.WriteString("# TYPE " + prefix + "relay_fallback_total counter\n")
		for _, st := range sortedKeys(r.relayFallback) {
			fmt.Fprintf(&b, "%srelay_fallback_total{state=%q} %d\n", prefix, st, r.relayFallback[st])
		}
	}
	if r.dirSyncUnsupported > 0 {
		b.WriteString("# HELP " + prefix + "cache_dir_fsync_unsupported_total 文件系统不支持目录 fsync 的提交次数（持久性保证降级）\n")
		b.WriteString("# TYPE " + prefix + "cache_dir_fsync_unsupported_total counter\n")
		fmt.Fprintf(&b, "%scache_dir_fsync_unsupported_total %d\n", prefix, r.dirSyncUnsupported)
	}
	if len(r.limited) > 0 {
		b.WriteString("# HELP " + prefix + "ratelimit_rejected_total 入口限流拒绝数（按层）\n")
		b.WriteString("# TYPE " + prefix + "ratelimit_rejected_total counter\n")
		for _, s := range sortedKeys(r.limited) {
			fmt.Fprintf(&b, "%sratelimit_rejected_total{layer=%q} %d\n", prefix, s, r.limited[s])
		}
	}
	if len(r.hprSched) > 0 {
		b.WriteString("# HELP " + prefix + "hostprobe_retry_scheduled_total Host 探测失败后成功写入持久化退避的次数（按原因）\n")
		b.WriteString("# TYPE " + prefix + "hostprobe_retry_scheduled_total counter\n")
		for _, k := range sortedKeys(r.hprSched) {
			fmt.Fprintf(&b, "%shostprobe_retry_scheduled_total{reason=%q} %d\n", prefix, k, r.hprSched[k])
		}
	}
	if len(r.hprReject) > 0 {
		b.WriteString("# HELP " + prefix + "hostprobe_retry_rejected_total 持久化退避写入被拒的次数（按原因）\n")
		b.WriteString("# TYPE " + prefix + "hostprobe_retry_rejected_total counter\n")
		for _, k := range sortedKeys(r.hprReject) {
			fmt.Fprintf(&b, "%shostprobe_retry_rejected_total{reason=%q} %d\n", prefix, k, r.hprReject[k])
		}
	}
	if r.haveHPending {
		b.WriteString("# HELP " + prefix + "hostprobe_retry_pending 处于退避中的 Host 数（SQL 统计，retry_failures>0 且 next_probe_at>now）\n")
		b.WriteString("# TYPE " + prefix + "hostprobe_retry_pending gauge\n")
		fmt.Fprintf(&b, "%shostprobe_retry_pending %d\n", prefix, r.hprPending)
	}
	if r.hprDelay != nil && r.hprDelay.n > 0 {
		b.WriteString("# HELP " + prefix + "hostprobe_retry_delay_seconds 实际写入的退避间隔（秒，固定桶）\n")
		b.WriteString("# TYPE " + prefix + "hostprobe_retry_delay_seconds histogram\n")
		var cum uint64
		for i, le := range hostProbeRetryBuckets {
			cum += r.hprDelay.counts[i]
			fmt.Fprintf(&b, "%shostprobe_retry_delay_seconds_bucket{le=\"%s\"} %d\n", prefix, trimFloat(le), cum)
		}
		cum += r.hprDelay.counts[len(hostProbeRetryBuckets)]
		fmt.Fprintf(&b, "%shostprobe_retry_delay_seconds_bucket{le=\"+Inf\"} %d\n", prefix, cum)
		fmt.Fprintf(&b, "%shostprobe_retry_delay_seconds_sum %s\n", prefix, trimFloat(r.hprDelay.sum))
		fmt.Fprintf(&b, "%shostprobe_retry_delay_seconds_count %d\n", prefix, r.hprDelay.n)
	}
	return []byte(b.String())
}

func writeHist(b *strings.Builder, name, help, label string, m map[string]*hist, buckets []float64) {
	if len(m) == 0 {
		return
	}
	keys := sortedKeys(m)
	writeHistHead(b, name, help, label)
	for _, k := range keys {
		writeHistBody(b, name, label, k, m[k], buckets)
	}
}

// writeHist2 处理双标签（kind,mode）。
func writeHist2(b *strings.Builder, name, help string, m map[srcDurKey]*hist, buckets []float64) {
	if len(m) == 0 {
		return
	}
	keys := make([]srcDurKey, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].kind != keys[j].kind {
			return keys[i].kind < keys[j].kind
		}
		return keys[i].mode < keys[j].mode
	})
	writeHistHead(b, name, help, "kind,mode")
	for _, k := range keys {
		writeHistBody2(b, name, k.kind, k.mode, m[k], buckets)
	}
}

func writeHistHead(b *strings.Builder, name, help, labels string) {
	fmt.Fprintf(b, "# HELP %s %s\n# TYPE %s histogram\n", name, help, name)
}

func writeHistBody(b *strings.Builder, name, label, key string, h *hist, buckets []float64) {
	var cum uint64
	for i, le := range buckets {
		cum += h.counts[i]
		fmt.Fprintf(b, "%s_bucket{%s=%q,le=%q} %d\n", name, label, key, trimFloat(le), cum)
	}
	cum += h.counts[len(buckets)]
	fmt.Fprintf(b, "%s_bucket{%s=%q,le=\"+Inf\"} %d\n", name, label, key, cum)
	fmt.Fprintf(b, "%s_sum{%s=%q} %s\n", name, label, key, trimFloat(h.sum))
	fmt.Fprintf(b, "%s_count{%s=%q} %d\n", name, label, key, h.n)
}

func writeHistBody2(b *strings.Builder, name, kind, mode string, h *hist, buckets []float64) {
	var cum uint64
	for i, le := range buckets {
		cum += h.counts[i]
		fmt.Fprintf(b, "%s_bucket{kind=%q,mode=%q,le=%q} %d\n", name, kind, mode, trimFloat(le), cum)
	}
	cum += h.counts[len(buckets)]
	fmt.Fprintf(b, "%s_bucket{kind=%q,mode=%q,le=\"+Inf\"} %d\n", name, kind, mode, cum)
	fmt.Fprintf(b, "%s_sum{kind=%q,mode=%q} %s\n", name, kind, mode, trimFloat(h.sum))
	fmt.Fprintf(b, "%s_count{kind=%q,mode=%q} %d\n", name, kind, mode, h.n)
}

func writeHistStageDur(b *strings.Builder, m map[srcStageDurKey]*hist) {
	if len(m) == 0 {
		return
	}
	keys := make([]srcStageDurKey, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].stage != keys[j].stage {
			return keys[i].stage < keys[j].stage
		}
		return keys[i].result < keys[j].result
	})
	name := prefix + "source_request_stage_duration_seconds"
	fmt.Fprintf(b, "# HELP %s 回源耗时（按阶段，与旧 source 耗时并存）\n# TYPE %s histogram\n", name, name)
	for _, k := range keys {
		h := m[k]
		var cum uint64
		for i, le := range durBuckets {
			cum += h.counts[i]
			fmt.Fprintf(b, "%s_bucket{stage=%q,result=%q,le=%q} %d\n", name, k.stage, k.result, trimFloat(le), cum)
		}
		cum += h.counts[len(durBuckets)]
		fmt.Fprintf(b, "%s_bucket{stage=%q,result=%q,le=\"+Inf\"} %d\n", name, k.stage, k.result, cum)
		fmt.Fprintf(b, "%s_sum{stage=%q,result=%q} %s\n", name, k.stage, k.result, trimFloat(h.sum))
		fmt.Fprintf(b, "%s_count{stage=%q,result=%q} %d\n", name, k.stage, k.result, h.n)
	}
}

func writeHistCandByMode(b *strings.Builder, r *Registry) {
	if len(r.candByMode) == 0 {
		return
	}
	keys := make([]candModeKey, 0, len(r.candByMode))
	for k := range r.candByMode {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].kind != keys[j].kind {
			return keys[i].kind < keys[j].kind
		}
		return keys[i].mode < keys[j].mode
	})
	name := prefix + "source_candidate_count_by_mode"
	fmt.Fprintf(b, "# HELP %s 每次选源候选数量（按 kind/mode，与旧 source_candidate_count 并存）\n# TYPE %s histogram\n", name, name)
	for _, k := range keys {
		h := r.candByMode[k]
		var cum uint64
		for i, le := range candBuckets {
			cum += h.counts[i]
			fmt.Fprintf(b, "%s_bucket{kind=%q,mode=%q,le=%q} %d\n", name, k.kind, k.mode, trimFloat(le), cum)
		}
		cum += h.counts[len(candBuckets)]
		fmt.Fprintf(b, "%s_bucket{kind=%q,mode=%q,le=\"+Inf\"} %d\n", name, k.kind, k.mode, cum)
		fmt.Fprintf(b, "%s_sum{kind=%q,mode=%q} %s\n", name, k.kind, k.mode, trimFloat(h.sum))
		fmt.Fprintf(b, "%s_count{kind=%q,mode=%q} %d\n", name, k.kind, k.mode, h.n)
	}
}

func sortedSrcStage(m map[srcStageKey]uint64) []srcStageKey {
	out := make([]srcStageKey, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].kind != out[j].kind {
			return out[i].kind < out[j].kind
		}
		if out[i].stage != out[j].stage {
			return out[i].stage < out[j].stage
		}
		if out[i].result != out[j].result {
			return out[i].result < out[j].result
		}
		return out[i].errorCode < out[j].errorCode
	})
	return out
}

// trimFloat 用定点格式：比 1.048576e+06 好读，
// 也避开个别客户端对指数写法的解析差异。
func trimFloat(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func sortedHTTP(m map[httpKey]uint64) []httpKey {
	out := make([]httpKey, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].scene != out[j].scene {
			return out[i].scene < out[j].scene
		}
		if out[i].method != out[j].method {
			return out[i].method < out[j].method
		}
		return out[i].code < out[j].code
	})
	return out
}

func sortedCache(m map[cacheKey]uint64) []cacheKey {
	out := make([]cacheKey, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].scene != out[j].scene {
			return out[i].scene < out[j].scene
		}
		return out[i].result < out[j].result
	})
	return out
}

func sortedSrc(m map[srcKey]uint64) []srcKey {
	out := make([]srcKey, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].kind != out[j].kind {
			return out[i].kind < out[j].kind
		}
		return out[i].result < out[j].result
	})
	return out
}

// sortedMissKeys 保证输出顺序稳定，两次抓取能直接 diff。
func sortedMissKeys(m map[srcMissKey]uint64) []srcMissKey {
	out := make([]srcMissKey, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].kind != out[j].kind {
			return out[i].kind < out[j].kind
		}
		return out[i].code < out[j].code
	})
	return out
}

func sortedSrcStat(m map[SourceStat]uint64) []SourceStat {
	out := make([]SourceStat, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Status < out[j].Status
	})
	return out
}

func sortedKeys[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
