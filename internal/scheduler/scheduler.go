// Package scheduler 决定一次回源该走哪个镜像源。
//
// 评分只用探测样本（tier>=2），代理快慢是用户到本机，混进来会失真；
// 只有回源才选源，TTL 重新验证一律回官方源；熔断按 (协议, 源) 记。
package scheduler

import (
	"context"
	"errors"
	"log"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/metrics"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

type Config struct {
	Enabled       bool
	MaxCandidates int
	StickyTTL     time.Duration
	FailCooldown  time.Duration
	ListTTL       time.Duration
	// Dynamic 打开后按实测吞吐在 1..MaxPerSource 间自动调整并发（AIMD）。
	Dynamic bool
	// MaxPerSource 是单台源的回源并发上限，0 取 4，负数不限。
	// 只约束预检/分片，不约束流式转发——卡住用户下载等于拒绝服务。
	MaxPerSource int
	// MaxCooldown 是单次冷却上限：Retry-After: 86400 不该把源关一天。
	MaxCooldown time.Duration
	// Headroom 是普通派发占硬上限的比例（3.0 默认 0.8）。
	Headroom float64
	// Admission 是准入模式：observe / blocking / wait_then_fallback / non_blocking。
	Admission string
	// WaitTimeout 是 wait_then_fallback 的最长等待。
	WaitTimeout time.Duration
	// SpeedCapKBps 是速度项的饱和点（KB/s）：达到它即满分。
	// 生产 P75≈12MB/s；沿用 1.5MB/s 会让 77% 的源都拿满分，速度维失去区分度。
	SpeedCapKBps float64
}

func (c *Config) fill() {
	if c.MaxCandidates <= 0 {
		c.MaxCandidates = 3
	}
	if c.StickyTTL <= 0 {
		c.StickyTTL = 10 * time.Minute
	}
	if c.FailCooldown <= 0 {
		c.FailCooldown = 5 * time.Minute
	}
	if c.ListTTL <= 0 {
		c.ListTTL = 30 * time.Second
	}
	if c.MaxCooldown <= 0 {
		c.MaxCooldown = time.Hour
	}
	if c.MaxPerSource == 0 {
		c.MaxPerSource = 4
	}
	if c.Headroom <= 0 || c.Headroom > 1 {
		c.Headroom = 0.8
	}
	if c.Admission == "" {
		c.Admission = "wait_then_fallback"
	}
	if c.WaitTimeout <= 0 {
		c.WaitTimeout = 2 * time.Second
	}
	if c.SpeedCapKBps <= 0 {
		c.SpeedCapKBps = 12000 // 12 MB/s，生产 P75
	}
}

type Candidate struct {
	ID      int64   `json:"id"`
	Name    string  `json:"name"`
	BaseURL string  `json:"base_url"`
	Score   float64 `json:"score"`
	// Probe 表示半开试探请求，本次结果决定它回到可用还是继续熔断。
	Probe bool `json:"probe,omitempty"`
	// Trust 是内容可信度（-1 不符 … 3 长期一致），只用于同分排序，不参与评分。
	Trust int `json:"trust"`
	// Preferred 是用户手动指定的优先源，同等可用性下排最前。
	Preferred bool `json:"preferred"`
	// GroupRank 是分组的优先级，越小越先试；未分组为 999。
	GroupRank int `json:"group_rank"`
	// Gen 是取这个候选时源所处生命周期的代次（存 gen+1，0 表示调用方没带）。
	// 上报时必须带着它回来：源被删除又复用同一 id 时，旧请求不能把结果写进
	// 新生命周期——只靠「墓碑已清 + 代次已加」是区分不出新旧请求的。
	Gen uint64 `json:"gen,omitempty"`
	// GhcrPrefix 代 ghcr 时用带 ghcr.io 前缀的路径（见 store.Source.GhcrPrefix）。
	GhcrPrefix bool `json:"ghcr_prefix,omitempty"`
	// RangeCap / RangeAt 是上次 Range 预检的结论与时间，用来跳过重复探测。
	RangeCap int   `json:"range_cap,omitempty"`
	RangeAt  int64 `json:"range_at,omitempty"`
	// SpeedKBps 是该源最近的速度估计（EWMA），用来估并行/单流哪条更快。
	SpeedKBps int64 `json:"speed_kbps,omitempty"`
	// RegistryPath 是该源对 Registry Host 已验证的路径模式（native | host_prefix）。
	// 仅 registry:<host> 候选有值；一个候选只绑定一条路径，不保留路径回退。
	RegistryPath string `json:"registry_path_mode,omitempty"`
	// Epoch 是候选快照所属的配置代次（不对外暴露）。
	Epoch uint64 `json:"-"`
	// StickyEligible / SpeedDegraded 是 3.5.36 P0 排序层输入，构造候选时按同 kind
	// 完整 proxy_speed 新鲜样本计算。未知速度时两者同为 false（不奖励、不判慢）。
	StickyEligible bool `json:"-"`
	SpeedDegraded  bool `json:"-"`
	// ProbeTok 是半开探测资格令牌（0 表示本次派发不在半开探测）。
	// 结果与释放必须原样带回：旧请求晚到时令牌已不匹配，不得改新熔断状态。
	// BreakerRev 是候选生成时看到的熔断状态版本：普通请求在飞期间
	// 若熔断状态已被别的结果改写，本结果到达时只能记事件，不能关闭/
	// 覆盖新熔断。Snapshot 标记候选来自真实候选生成（不是测试直接构造）。
	// KeepProbe 表示调用方自行结算/释放探测资格（错误时不提前释放）。
	KeepProbe  bool   `json:"-"`
	ProbeReuse bool   `json:"-"`
	BreakerRev int64  `json:"-"`
	Snapshot   bool   `json:"-"`
	ProbeTok   uint64 `json:"-"`
}

// StaleOutcomeEvent 是旧配置代次结果的进程内事件账条目。
// 它只记录归属与当时的状态快照，不参与新配置的任何改写。
type StaleOutcomeEvent struct {
	SourceID int64
	Kind     string
	Epoch    uint64 // 结果携带的旧配置代次（result_epoch）
	Gen      uint64 // 候选的源生命周期代次
	Outcome  Outcome
	Code     int
	Rev      int64  // 当时的 brev 快照，不递增
	Token    uint64 // 该结果携带的探测令牌（0=非探测派发）
	At       time.Time
}

// StaleOutcomeEvents 返回旧代次事件账的快照（append-only，供事件表验收）。
func (s *Scheduler) StaleOutcomeEvents() []StaleOutcomeEvent {
	if s == nil {
		return nil
	}
	s.staleMu.Lock()
	defer s.staleMu.Unlock()
	out := make([]StaleOutcomeEvent, len(s.staleEvents))
	copy(out, s.staleEvents)
	return out
}

type stickyPick struct {
	cand Candidate
	at   time.Time
}

// breaker 是单个 (协议, 源) 的熔断状态：fails=0 闭合，now<until 打开，
// now>=until 半开——放一个探测，成功闭合，失败冷却翻倍。
type breaker struct {
	fails   int
	until   time.Time
	probing bool
	probeAt time.Time
	// 探测归属：令牌 + 源身份代次 + 配置代次 + 轮次。只有持有当前令牌的
	// 尝试可以改熔断/资格；活跃探测不按时间抢占，只由令牌或 ctx 终止回收。
	probeTok   uint64
	probeGen   uint64
	probeEpoch uint64
	probeRound uint64
}

const (
	// 冷却最长翻 8 倍（默认 5m → 40m），免得坏源每分钟被戳一次。
	maxBackoffShift = 3
)

type listEntry struct {
	items []Candidate
	// okAt 记录构建该列表时每个源的 recovery.last_success_at。缓存命中
	// 必须用它按「当前 now」重算 TTL，而不是沿用 SQL 执行时刻的结论。
	okAt map[int64]int64
	at   time.Time
	// epoch 是构建该列表时的配置代次；命中必须与当前 schedEpoch 相等。
	epoch uint64
}

type Scheduler struct {
	st  *store.Store
	cfg Config
	now func() time.Time

	mu sync.Mutex
	// schedEpoch 是进程内单调配置代次（s.mu 保护）：Invalidate/InvalidateLists
	// 在同一次 s.mu 临界区里递增并清 lists。
	schedEpoch uint64
	// probeSeq 是探测令牌的单调来源（s.mu 保护，0 保留为“无令牌”）。
	probeSeq uint64
	lists    map[string]listEntry
	// staleMu/staleEvents 是旧代次结果的进程内 append-only 事件账：不落库、
	// 不新增 Schema/持久化字段；仅让 T45 一类验收能观察 result_epoch 与
	// 当时的 brk/brev 快照，且不递增当前配置的 brev、不写新熔断状态。
	staleMu     sync.Mutex
	staleEvents []StaleOutcomeEvent
	sticky      map[string]stickyPick
	brk         map[string]*breaker // "kind|id"
	// brev 是每个 (kind,id) 的单调版本号，落库时用于挡住晚到的旧写入。
	// 在 s.mu 里分配，所以顺序就是内存状态的真实变更顺序，与墙上时钟无关。
	brev map[string]int64
	// 手动调度：manual 是每种协议的前 3 个源（有序），manualMode=manual 才生效。
	// 与候选列表同生命周期刷新（30s），改设置时 API 会主动失效缓存。
	manualMode string
	manual     map[string][]int64

	loadMu sync.Mutex
	gates  map[int64]*gate // 源 id → 并发闸门（容量可动态调整）
	dyn    map[int64]*dynState
	leases *leaseManager // 3.0 统一回源账本（A 档）

	// gone 是已删除源的墓碑，挡住迟到回调把状态重建出来。
	// 用 sync.Map 避开与 Forget（s.mu → loadMu）的反向锁序。
	gone sync.Map // int64 → struct{}

	// gen 是源的身份代次：删源/改地址时递增。上报在锁内取号，落库前
	// 再校验一次，跨越 Forget 边界的旧写入会被丢弃。
	gen map[int64]uint64

	// pmu 串行化所有持久化写入，并让 Forget 能等在飞写入结束再清库。
	// 只在刷盘时持有，绝不与 s.mu 形成「先 mu 后 pmu」的持锁顺序。
	pmu sync.Mutex
	// persistFn / clearFn 可注入，故障测试用来模拟写库、清库失败。
	persistFn func(store.OutcomeRecord) error
	clearFn   func(int64) error

	// persistBarrier 仅测试用：在 rev 已分配、尚未落库的位置插入同步点，
	// 用来构造「先取 rev 的后落库」时序。生产路径恒为 nil。
	persistBarrier func()

	// kl 是每个 (kind,id) 的上报串行锁：rev 在锁内分配并且一直持有到落库
	// 入队，保证事件表的 id 顺序与 rev 顺序一致。只锁同一 key，不跨源。
	// 条目不在删除源时清理：删掉正在被持有的锁会让后来的上报拿到新锁，
	// 串行就失效了。每个历史上报过的 (kind,id) 只占一个互斥锁指针。
	kl sync.Map

	// wseq 让「检查积压 → 直接落库」与「入队」互斥：否则 DB 恢复后的
	// 第一条结果可能越过仍然积压的旧事件直接插队，事件表顺序就不再是
	// rev 顺序，按 id 重建连续失败的逻辑会算错。
	wseq sync.Mutex

	// 写库失败后的待重试队列：每个 (kind,id) 一条 FIFO，事件按产生顺序
	// 补写（有上限），熔断状态靠 rev 守卫只前进不后退；跨代次的旧写入丢弃。
	retryMu sync.Mutex
	pending map[string][]pendingWrite
	// pstate 单独保存每个 (kind,id) 尚未确认落盘的最新熔断快照：事件队列
	// 溢出时只丢旧事件，这份快照一定补写（BreakerOnly，不会重复事件）。
	pstate    map[string]pendingWrite
	retryBusy map[string]bool
	retryWait map[string]time.Duration

	// legacyDone 记录已经做过老库事件兜底的协议：窗口函数只跑一次。
	legacyDone map[string]bool

	// rl 是每个协议一把刷新锁：候选列表重建（含两条查询）同一时刻只跑一个，
	// 避免并发刷新重复扫事件表，也避免后到者覆盖先到的列表。
	rl sync.Map // kind → *sync.Mutex
}

// pendingCap 是单个 (kind,id) 待重试队列上限。数据库长时间不可写时丢弃
// 最旧的事件，保证内存有界；熔断状态永远保留最新一份。
const pendingCap = 64

// pendingWrite 是一份等待重新落库的结果，按到达顺序排队。
type pendingWrite struct {
	rec store.OutcomeRecord
	gen uint64
}

func New(st *store.Store, cfg Config) *Scheduler {
	cfg.fill()
	if cfg.Dynamic {
		// 3.0 起容量由 headroom 固定换算，AIMD 不再参与派发。
		log.Printf("sources.dynamic 在 3.0 已失效（容量改由 headroom 决定），本实例按固定配额运行")
		cfg.Dynamic = false
	}
	s := &Scheduler{
		st:         st,
		cfg:        cfg,
		now:        time.Now,
		schedEpoch: 1,
		lists:      map[string]listEntry{},
		sticky:     map[string]stickyPick{},
		brk:        map[string]*breaker{},
		brev:       map[string]int64{},
		gates:      map[int64]*gate{},
		dyn:        map[int64]*dynState{},
		leases:     newLeaseManager(),
		gen:        map[int64]uint64{},

		pending:    map[string][]pendingWrite{},
		pstate:     map[string]pendingWrite{},
		retryBusy:  map[string]bool{},
		retryWait:  map[string]time.Duration{},
		legacyDone: map[string]bool{},
	}
	if st != nil {
		s.persistFn = st.RecordOutcome
		s.clearFn = st.ClearBreakerStates
	}
	s.restoreBreakers()
	return s
}

// restoreBreakers 把落盘的熔断状态装回内存。
//
// 恢复的是 fails 和绝对截止时间，不是「从现在起再冷却一个周期」：剩余
// 10 秒的冷却重启后还是 10 秒。时钟大幅回拨（截止时间比 now+MaxCooldown
// 还远）说明状态已经不可信，按最大冷却收敛，避免一个坏时间戳把源永久
// 关在黑名单里。
func (s *Scheduler) restoreBreakers() {
	if s == nil || s.st == nil {
		return
	}
	rows, err := s.st.LoadBreakerStates()
	if err != nil {
		log.Printf("调度：恢复熔断状态失败: %v", err)
		return
	}
	if len(rows) == 0 {
		return
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, b := range rows {
		k := pkey(b.Kind, b.SourceID)
		// 墓碑也要续上版本号：否则重启后的第一次写入会被更早的高版本挡住。
		if b.Rev > s.brev[k] {
			s.brev[k] = b.Rev
		}
		if b.Fails <= 0 {
			continue
		}
		until := capUntil(time.Unix(b.Until, 0), now, s.cfg.MaxCooldown)
		s.brk[k] = &breaker{fails: b.Fails, until: until}
	}
}

// capUntil 把截止时间压到 now+max 之内。时钟异常可能让旧事件时间落在
// 未来，光限制冷却时长不够，这里限制的是最终时刻。
func capUntil(u, now time.Time, max time.Duration) time.Time {
	if max <= 0 {
		return u
	}
	if lim := now.Add(max); u.After(lim) {
		return lim
	}
	return u
}

func (s *Scheduler) Enabled() bool { return s != nil && s.cfg.Enabled }

// LeaseEnforced 报告调度器是否对候选源强制租约名额（启用且每源上限为正）。
func (s *Scheduler) LeaseEnforced() bool {
	return s != nil && s.cfg.Enabled && s.cfg.MaxPerSource > 0
}

// Invalidate 丢掉候选缓存并推进配置代次。只在配置/生命周期写口调用：
// 在途请求看到旧代次后会按新快照重选；探测、健康、统计写回禁止调用它，
// 应使用 InvalidateCandidates，否则会打断在途请求并放大成重试风暴。
func (s *Scheduler) Invalidate() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.schedEpoch++
	s.lists = map[string]listEntry{}
	s.sticky = map[string]stickyPick{}
	s.mu.Unlock()
}

// InvalidateCandidates 只丢候选缓存，不推进配置代次。
// 探测提交、Host 探测、并行填充写回 Range 结论等运行期状态更新走这里：
// 新请求立刻看到新排序，在途请求的候选链与代次保持有效、不被中途打断。
func (s *Scheduler) InvalidateCandidates() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.lists = map[string]listEntry{}
	s.mu.Unlock()
}

// Epoch 返回当前配置代次（s.mu 保护）。
func (s *Scheduler) Epoch() uint64 {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.schedEpoch
}

// EpochValid 报告给定代次是否仍是当前配置代次。
func (s *Scheduler) EpochValid(epoch uint64) bool {
	if s == nil {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return epoch == s.schedEpoch
}

// WaitTimeout 返回 wait_then_fallback 的单请求等待预算。
func (s *Scheduler) WaitTimeout() time.Duration {
	if s == nil || s.cfg.WaitTimeout <= 0 {
		return 2 * time.Second
	}
	return s.cfg.WaitTimeout
}

// MaxCandidates 返回单批候选上限。
func (s *Scheduler) MaxCandidates() int {
	if s == nil || s.cfg.MaxCandidates <= 0 {
		return 3
	}
	return s.cfg.MaxCandidates
}

// Forget 清掉某个源的全部运行态：候选缓存、熔断、闸门、吞吐、逐源指标。
// id 可能被新源复用，留着旧闸门和熔断会让新源一上来就被限流。
func (s *Scheduler) Forget(id int64) {
	if s == nil || id == 0 {
		return
	}
	suffix := "|" + strconv.FormatInt(id, 10)
	s.mu.Lock()
	// 先立墓碑再清状态：晚到的回调看到墓碑才不会再写回来。
	s.gone.Store(id, struct{}{})
	// 代次加一：已经取号但还没落库的上报，落库前会发现代次变了而放弃。
	s.gen[id]++
	for k := range s.brk {
		if strings.HasSuffix(k, suffix) {
			delete(s.brk, k)
			// 不清 brev：id 可能被复用，新生命周期的 rev 必须继续高于库里
			// 旧行，否则 rev 守卫会把新状态当成旧写入丢掉。
		}
	}
	delete(s.dyn, id)
	s.lists = map[string]listEntry{}
	s.sticky = map[string]stickyPick{}
	s.mu.Unlock()

	s.loadMu.Lock()
	delete(s.gates, id)
	s.loadMu.Unlock()
	s.leases.forget(id)

	// 持久化状态也要清：id 可能被新源复用，或者同一 id 换了地址，
	// 旧熔断不该跟着到下一台服务器上。
	//
	// 先拿 pmu 等在飞写入结束，再删库，顺序反了会被迟到的写入塞回来。
	// 注意这里已经放开 s.mu，不会和上报路径形成 mu→pmu 的反向锁序。
	s.clearBreakerState(id, s.genSnapshot(id), 0)
	// 队列里属于这个源的待重试项也一并丢掉。
	s.retryMu.Lock()
	for k := range s.pending {
		if strings.HasSuffix(k, suffix) {
			delete(s.pending, k)
			delete(s.pstate, k)
			delete(s.retryWait, k)
			delete(s.retryBusy, k)
		}
	}
	s.retryMu.Unlock()
	metrics.ForgetSource(id)
}

// genSnapshot 读当前代次，给清理任务做「还是同一代」的校验。
func (s *Scheduler) genSnapshot(id int64) uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.gen[id]
}

// clearBreakerState 删除持久化熔断状态，失败按 200ms/400ms/800ms/1.6s
// 重试 4 次；仍失败就明确记录「已放弃」，而不是静默当作清干净。
//
// 每次删除前校验代次：源被快速删掉又新建时，新源自己的状态不能被这次
// 迟到的清理连带删掉。
func (s *Scheduler) clearBreakerState(id int64, gen uint64, attempt int) {
	if s.st == nil {
		return
	}
	s.pmu.Lock()
	s.mu.Lock()
	same := s.gen[id] == gen
	s.mu.Unlock()
	var err error
	if same {
		if s.clearFn != nil {
			err = s.clearFn(id)
		}
	}
	s.pmu.Unlock()
	if err == nil || !same {
		return
	}
	if attempt >= 4 {
		log.Printf("调度：源 %d 的持久化熔断清理连续失败，已放弃（重启可能恢复旧状态）: %v", id, err)
		return
	}
	d := time.Duration(1<<uint(attempt)) * 200 * time.Millisecond
	log.Printf("调度：清理源 %d 的持久化熔断失败，%v 后重试: %v", id, d, err)
	time.AfterFunc(d, func() { s.clearBreakerState(id, gen, attempt+1) })
}

// Revive 撤销删除墓碑。id 正常不会复用，这里是防御性的：
// 没有它，复用的新源会被当成已删除，报告和闸门全被静默丢弃。
func (s *Scheduler) Revive(id int64) {
	if s == nil || id == 0 {
		return
	}
	// 新生命周期必须有新代次：Forget 安排出去的延迟清库任务持的是旧代次，
	// 不递增就会误删这个源刚写下的新状态。
	//
	// 整段持 pmu：在飞写入是「pmu 内查代次 + 写库」，不排同一把锁的话，
	// 已经通过代次校验的旧写入会在 gen++ 之后落库，把新生命周期刚清掉的
	// 熔断状态又写回来。id 被 rowid 复用时这是真实路径，不是理论问题。
	s.pmu.Lock()
	suffix := "|" + strconv.FormatInt(id, 10)
	s.mu.Lock()
	s.gen[id]++
	// 墓碑和代次在同一段临界区里翻转：任何看到 gone=false 的上报，读到的
	// 一定是新代次；旧候选带来的 Gen 会在上报入口被代次校验挡掉。
	s.gone.Delete(id)
	for k := range s.brk {
		if strings.HasSuffix(k, suffix) {
			delete(s.brk, k)
			// brev 同样保留，理由见 Forget。
		}
	}
	// 候选缓存和粘性里存的是旧代次的 Candidate：不清掉的话，复活后在
	// ListTTL 内取到的候选会被代次校验全部丢弃，新源永远等不到第一条结果。
	s.lists = map[string]listEntry{}
	s.sticky = map[string]stickyPick{}
	s.mu.Unlock()
	s.retryMu.Lock()
	for k := range s.pending {
		if strings.HasSuffix(k, suffix) {
			delete(s.pending, k)
			delete(s.pstate, k)
			delete(s.retryWait, k)
			delete(s.retryBusy, k)
		}
	}
	s.retryMu.Unlock()
	// 防御性清库：id 复用时旧生命周期的行必须消失，否则重启后又被加载。
	// 清失败只记日志——下一次成功上报会用品墓碑行覆盖它。
	if s.clearFn != nil {
		if err := s.clearFn(id); err != nil {
			log.Printf("调度：复活源 %d 时清理旧熔断状态失败: %v", id, err)
		}
	}
	s.pmu.Unlock()
}

// isGone 报告该 id 是否已被删除，任何锁状态下都能问。
func (s *Scheduler) isGone(id int64) bool {
	_, ok := s.gone.Load(id)
	return ok
}

// deleted 是 isGone 的别名，给不持有 s.mu 的调用方用。
func (s *Scheduler) deleted(id int64) bool { return s.isGone(id) }

// StickyFor 返回该调度维度当前的粘性源，0 表示没有。
// 只读，不触发排序或加载，给诊断和测试确认「谁被粘住了」。
func (s *Scheduler) StickyFor(kind string) int64 {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sticky[kind].cand.ID
}

// Candidates 返回按优先级排好的源，最多 MaxCandidates 个。
func (s *Scheduler) Candidates(kind string) []Candidate {
	return s.CandidatesN(kind, s.cfg.MaxCandidates)
}

// IsManualSegment 报告候选是否属于当前协议手动指定段（前三位，manual 模式）。
// 手动段按 R0.4 §6 F07 优先等待，不做自动收益判断。
func (s *Scheduler) IsManualSegment(kind string, id int64) bool {
	if s == nil || id == 0 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.manualMode != "manual" {
		return false
	}
	for i, mid := range s.manual[store.SchedKind(kind)] {
		if i >= 3 {
			break
		}
		if mid == id {
			return true
		}
	}
	return false
}

// ReserveProbe 在真正派发前占用半开探测资格（R0.4 §3.1/§3.2/§3.4）。
// 非半开源直接返回 true（c.ProbeTok=0，无需登记）；半开且已有在飞探测时
// 返回 false，调用方应跳过该源并改派下一个候选。成功时把唯一令牌写回
// c.ProbeTok；ctx 结束时自动按该令牌回收，活跃探测不会被时间抢占。
// 终态由 ReportOutcome 结算（失败清 probing、成功删 breaker、中性释放）。
func (s *Scheduler) ReserveProbe(ctx context.Context, kind string, c *Candidate) bool {
	if s == nil || c == nil || c.ID == 0 {
		return true
	}
	s.mu.Lock()
	k := pkey(kind, c.ID)
	b := s.brk[k]
	if b == nil || b.fails == 0 {
		c.ProbeTok = 0
		s.mu.Unlock()
		return true
	}
	now := s.now()
	sameProbe := b.probing && c.ProbeTok != 0 && c.ProbeReuse &&
		b.probeTok == c.ProbeTok && b.probeGen == c.Gen && b.probeEpoch == c.Epoch
	if b.probing && sameProbe {
		s.mu.Unlock()
		return true
	}
	if now.Before(b.until) || b.probing {
		s.mu.Unlock()
		return false
	}
	// 代次/配置代次过期：候选已不属于当前生命周期/配置，不再占用资格。
	if c.Gen != 0 && s.gen[c.ID]+1 != c.Gen {
		s.mu.Unlock()
		return false
	}
	if c.Epoch != 0 && c.Epoch != s.schedEpoch {
		s.mu.Unlock()
		return false
	}
	s.probeSeq++
	if s.probeSeq == 0 {
		s.probeSeq++
	}
	b.probing = true
	b.probeAt = now
	b.probeTok = s.probeSeq
	b.probeGen = c.Gen
	b.probeEpoch = c.Epoch
	b.probeRound++
	tok, gen, epoch, id := b.probeTok, c.Gen, c.Epoch, c.ID
	c.ProbeTok = tok
	s.mu.Unlock()
	// KeepProbe 表示调用方自行结算/释放探测资格：不能把回收挂在尝试 ctx 上，
	// 否则正文读完 up.cancel() 会先于 settleTarget 结算回收令牌，结果被判 stale。
	if ctx != nil && !c.KeepProbe {
		// ctx 终止即确认旧请求已结束：只回收本令牌，绝不按 id 无条件清理。
		context.AfterFunc(ctx, func() {
			s.releaseProbeToken(kind, id, tok, gen, epoch)
		})
	}
	return true
}

// ReleaseProbe 归还本次派发占用的半开探测资格（提交前失败/取消/中性出口）。
// 只有令牌、源代次、配置代次全部匹配时才清除资格；旧请求晚到不会清掉
// 新探测，也不会删除熔断状态。
func (s *Scheduler) ReleaseProbe(kind string, c *Candidate) {
	if s == nil || c == nil || c.ID == 0 {
		return
	}
	s.releaseProbeToken(kind, c.ID, c.ProbeTok, c.Gen, c.Epoch)
}

// SettleProbe 结算一条没有走 ReportOutcome 的候选派发（直连 cli.Do 的
// 分片/恢复/预检路径）：调用方已另行记字节与指标，这里只按令牌改熔断态，
// 不重复计指标。ok=true 删除熔断（fails 归零），false 保留打开并按冷却
// 退避；非探测派发（令牌为 0）是空操作。
func (s *Scheduler) SettleProbe(kind string, c *Candidate, ok bool) {
	if s == nil || c == nil || c.ID == 0 || c.ProbeTok == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	k := pkey(kind, c.ID)
	b := s.brk[k]
	if b == nil || !b.probing || b.probeTok != c.ProbeTok {
		return
	}
	if c.Gen != 0 && b.probeGen != c.Gen {
		return
	}
	if c.Epoch != 0 && b.probeEpoch != c.Epoch {
		return
	}
	if ok {
		delete(s.brk, k)
		return
	}
	b.probing = false
	b.probeTok, b.probeGen, b.probeEpoch = 0, 0, 0
	b.fails++
	shift := b.fails - 1
	if shift > maxBackoffShift {
		shift = maxBackoffShift
	}
	cool := s.cfg.FailCooldown << shift
	if cool > s.cfg.MaxCooldown {
		cool = s.cfg.MaxCooldown
	}
	if cool <= 0 {
		cool = time.Minute
	}
	b.until = s.now().Add(cool)
}

func (s *Scheduler) releaseProbeToken(kind string, id int64, tok, gen, epoch uint64) {
	if tok == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.brk[pkey(kind, id)]
	if b == nil || !b.probing || b.probeTok != tok {
		return
	}
	if gen != 0 && b.probeGen != gen {
		return
	}
	if epoch != 0 && b.probeEpoch != epoch {
		return
	}
	b.probing = false
	b.probeTok = 0
	b.probeGen = 0
	b.probeEpoch = 0
}

// CandidatesN 取前 limit 个源。分片并行要按 Worker 数凑源，
// 不该被回退链长度（max_candidates）卡住。
func (s *Scheduler) CandidatesN(kind string, limit int) []Candidate {
	return s.candidatesN(kind, limit)
}

// candidatesN 是 CandidatesN 的内部实现。候选生成/排序/缓存命中不改探测
// 资格与熔断在飞状态（老库一次性兜底除外）：
// 半开探测资格只能在真正派发前由 ReserveProbe 取得（R0.4 §3.1/§3.2）。
func (s *Scheduler) candidatesN(kind string, limit int) []Candidate {
	if !s.Enabled() {
		return nil
	}
	if out, ok := s.cached(kind, limit); ok {
		return out
	}
	// 重建期间配置代次可能连续变化：有界重试，避免递归无界增长/活锁。
	const maxCandidateRebuilds = 8
	for attempt := 0; attempt < maxCandidateRebuilds; attempt++ {
		// 同一个协议的重建串行化：两条查询 + 一次老库兜底只跑一遍，
		// 并发请求不会各自扫一遍事件表，也不会后到覆盖先到。
		lk := s.refreshLock(kind)
		lk.Lock()
		locked := true
		defer func() {
			if locked {
				lk.Unlock()
			}
		}()
		if out, ok := s.cached(kind, limit); ok {
			return out
		}
		// 锁内取配置代次快照，锁外查库（不持 s.mu 做 I/O）。
		s.mu.Lock()
		epoch := s.schedEpoch
		s.mu.Unlock()

		// 查库不能在 s.mu 里：这里两条 SQL，慢查询的时候 Observe/Acquire
		// 全被堵住，表现是「所有源一起变慢」，还会被 AIMD 记到源头上。
		q0 := time.Now()
		// Registry 缓存必须存「原始候选」：Store 的公开查询已经过滤过 Guard，
		// 直接缓存会让被屏蔽的源永久消失，解除屏蔽后也回不来。
		var (
			stats []store.SourceStat
			err   error
		)
		regHost, isRegistry := strings.CutPrefix(kind, "registry:")
		if isRegistry {
			stats, err = s.st.RegistryCandidatesRaw(regHost)
		} else {
			stats, err = s.st.SourceCandidates(kind)
		}
		if d := time.Since(q0); d > 200*time.Millisecond {
			log.Printf("调度：SourceCandidates(%s) 耗时 %v（锁外）", kind, d)
		}
		if err != nil {
			return nil
		}
		recentSpeeds, _ := s.st.RecentSpeedBatch(kind)
		s.mu.Lock()
		needFallback := s.st != nil && !s.legacyDone[kind]
		s.mu.Unlock()
		var runs map[int64]store.FailureRun
		var cerr error
		if needFallback {
			runs, cerr = s.st.SourceFailureRuns(kind, 64)
		}
		mo := s.st.GetSchedOrder()

		s.mu.Lock()
		if s.schedEpoch != epoch {
			// 代次变化：丢弃这次重建，释放两把锁后有界重试。
			s.mu.Unlock()
			locked = false
			lk.Unlock()
			continue
		}
		// 老库还没有 breaker_state（升级后的第一次启动）：从事件表兜底。
		//
		// 旧版本没有持久化 fails/until，也没记当时的 Retry-After，所以这里只能
		// 按事件顺序还原「连续失败次数」，再用基础退避公式推算截止时间；这是
		// 近似恢复，不是精确恢复。截止时间仍以最后一条失败事件为基准，不按
		// 「现在 + 一个周期」重算，否则剩余 10 秒的冷却会被拉长成 5 分钟。
		if needFallback && cerr == nil {
			s.legacyDone[kind] = true
			for _, st := range stats {
				k := pkey(kind, st.ID)
				r, bad := runs[st.ID]
				// brev!=0 说明这个键有过持久化状态（哪怕现在是一条 fails=0 的
				// 墓碑）：以数据库为准，不能再用更老的事件把它翻出来。
				if !bad || r.Fails == 0 || s.brk[k] != nil || s.brev[k] != 0 {
					continue
				}
				shift := r.Fails - 1
				if shift > maxBackoffShift {
					shift = maxBackoffShift
				}
				cool := s.cfg.FailCooldown << shift
				if cool > s.cfg.MaxCooldown {
					cool = s.cfg.MaxCooldown
				}
				until := time.Unix(r.LastTS, 0).Add(cool)
				// 旧事件的时间戳可能因为时钟异常落在未来，和持久化恢复一样
				// 加一道绝对上限，避免造出一个远超 MaxCooldown 的冷却。
				until = capUntil(until, s.now(), s.cfg.MaxCooldown)
				s.brk[k] = &breaker{fails: r.Fails, until: until}
			}
		}
		s.manualMode, s.manual = mo.Mode, mo.Orders
		cutoff := s.now().Unix() - int64(s.st.RecoveryTTL()/time.Second)
		items := make([]Candidate, 0, len(stats))
		var okAt map[int64]int64
		if isRegistry {
			okAt = make(map[int64]int64, len(stats))
			for _, st := range stats {
				// 查询到构建之间可能已跨过 TTL 边界；同一 cutoff 再挡一次。
				if st.LastSuccess < cutoff {
					continue
				}
				okAt[st.ID] = st.LastSuccess
			}
		}
		for _, st := range stats {
			if isRegistry {
				if _, fresh := okAt[st.ID]; !fresh {
					continue
				}
			}
			{
				stickyEligible, degraded := speedTierFlags(st, kind, recentSpeeds)
				items = append(items, Candidate{ID: st.ID, Name: st.Name, BaseURL: st.BaseURL, Score: score(st, s.cfg.SpeedCapKBps), Trust: st.Trust, Preferred: st.Preferred, GroupRank: st.GroupRank, Gen: s.gen[st.ID] + 1, GhcrPrefix: st.GhcrPrefix, RangeCap: st.RangeCap, RangeAt: st.RangeAt, SpeedKBps: st.SpeedKBps, RegistryPath: st.RegistryPath, Epoch: epoch, StickyEligible: stickyEligible, SpeedDegraded: degraded})
			}
		}
		s.lists[kind] = listEntry{items: items, okAt: okAt, at: s.now(), epoch: epoch}
		out := s.guardFilter(kind, s.orderN(kind, items, limit))
		if len(out) == 0 {
			// 候选掉空是「换源没得换」的直接原因，必须能一眼看到是哪一层清空的。
			log.Printf("调度：候选为空 kind=%s raw=%d 通过TTL=%d 出列表=%d（guard 之后 %d）",
				kind, len(stats), len(items), len(s.orderN(kind, items, limit)), len(out))
		}
		s.mu.Unlock()
		return out
	}
	// 代次持续变化超过重试上限：本轮不给候选，下轮请求再重建。
	return nil
}

func exhaustionCount(st *store.Store) uint64 {
	if st == nil || st.RecoveryGuard() == nil {
		return 0
	}
	return st.RecoveryGuard().Exhausted()
}

// cached 返回仍在 TTL 内的候选列表。
func (s *Scheduler) cached(kind string, limit int) ([]Candidate, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	le, ok := s.lists[kind]
	if !ok || le.epoch != s.schedEpoch || s.now().Sub(le.at) >= s.cfg.ListTTL {
		return nil, false
	}
	items := le.items
	rawN := len(items)
	if _, isRegistry := strings.CutPrefix(kind, "registry:"); isRegistry {
		// 缓存里的列表可能是 TTL 到期前构建的：SQL 的 TTL 条件只在查询时
		// 生效，命中缓存必须用当前时间重算，否则过期结论能一直复用。
		cutoff := s.now().Unix() - int64(s.st.RecoveryTTL()/time.Second)
		items = freshByLastSuccess(items, le.okAt, cutoff)
	}
	out := s.guardFilter(kind, s.orderN(kind, items, limit))
	if len(out) == 0 {
		log.Printf("调度：候选为空(缓存) kind=%s 缓存=%d TTL后=%d 出列表=%d guard耗尽=%d",
			kind, rawN, len(items), len(s.orderN(kind, items, limit)), exhaustionCount(s.st))
	}
	return out, true
}

// freshByLastSuccess 返回独立切片，不修改输入（缓存保留的原始列表）。
func freshByLastSuccess(items []Candidate, okAt map[int64]int64, cutoff int64) []Candidate {
	out := make([]Candidate, 0, len(items))
	for _, c := range items {
		if ts, ok := okAt[c.ID]; ok && ts >= cutoff {
			out = append(out, c)
		}
	}
	return out
}

// guardFilter 用一次 Guard 原子快照过滤当前协议族；非 registry 类目原样返回。
func (s *Scheduler) guardFilter(kind string, in []Candidate) []Candidate {
	host, ok := strings.CutPrefix(kind, "registry:")
	if !ok || s.st == nil {
		return in
	}
	g := s.st.RecoveryGuard()
	if g == nil {
		return in
	}
	return store.FilterByGuard(g, in, func(c Candidate) store.GuardKey {
		return store.GuardKey{SourceID: c.ID, Family: "registry", Scope: host}
	})
}

// refreshLock 返回协议级的重建锁。
func (s *Scheduler) refreshLock(kind string) *sync.Mutex {
	if v, ok := s.rl.Load(kind); ok {
		return v.(*sync.Mutex)
	}
	m := &sync.Mutex{}
	v, _ := s.rl.LoadOrStore(kind, m)
	return v.(*sync.Mutex)
}

// groupKey 把「未分组」归到最后一档：0 表示没有分组，组 rank 从 1 起。
func groupKey(rank int) int {
	if rank <= 0 {
		return 999
	}
	return rank
}

// order 叠加熔断与粘性偏好。
//
// 打开的直接排除（降权仍会排前面，白等一次超时）；半开的排队尾，有健康源
// 时不拿真实请求去赌；冷却逾期一个周期未探，则插队首只试一次。
func (s *Scheduler) order(kind string, in []Candidate) []Candidate {
	return s.orderN(kind, in, 0)
}

func (s *Scheduler) orderN(kind string, in []Candidate, limit int) []Candidate {
	now := s.now()
	out := make([]Candidate, 0, len(in))
	for _, c := range in {
		// 快照当前熔断版本（查询/排序不改探测资格与熔断在飞状态，不加锁
		// 写状态；老库一次性兜底除外）。派发期间版本被改写后，晚到的普通
		// 结果不能凭旧资格清掉新熔断。
		c.Snapshot = true
		c.BreakerRev = s.brev[pkey(kind, c.ID)]
		if b := s.brk[pkey(kind, c.ID)]; b != nil && b.fails > 0 {
			if now.Before(b.until) {
				continue
			}
			// 查询/排序不改探测资格：资格由派发前 ReserveProbe 原子占用（§3.1/§3.5）。
			c.Probe = true
			c.Score = -1
			if now.Sub(b.until) >= s.cfg.FailCooldown {
				c.Score = 2 // 逾期未探，插队首只试一次
			}
		}
		if sp, ok := s.sticky[kind]; ok && sp.cand.ID == c.ID && now.Sub(sp.at) < s.cfg.StickyTTL && c.StickyEligible {
			c.Score += 0.5 // 刚成功且近期实测够快才复用，省一次试错
		}
		out = append(out, c)
	}
	// D2：满载标志不再进入排名键（decisions.md D2 / data.md 表 B）。
	// atCap 只作为排名之后的容量准入/等待/让位/降级判据；同分序仍保留
	// Trust → InFlight → ID，不等于保留满载排序。
	// 手动名次：用户设定的前 3 个源排在所有自动排序之前，其余统一给 3。
	manualRank := map[int64]int{}
	if s.manualMode == "manual" {
		for i, id := range s.manual[store.SchedKind(kind)] {
			if i >= 3 {
				break
			}
			manualRank[id] = i
		}
	}
	mrank := func(id int64) int {
		if r, ok := manualRank[id]; ok {
			return r
		}
		return 3
	}
	sort.SliceStable(out, func(i, j int) bool {
		if mi, mj := mrank(out[i].ID), mrank(out[j].ID); mi != mj {
			return mi < mj
		}
		// 3.5.36 P0：有充分新鲜完整速度样本证实为慢的源进入 degraded 层，
		// 排在正常候选之后；同层内继续执行既有 GroupRank/Preferred/Score 顺序。
		if ti, tj := perfTier(out[i]), perfTier(out[j]); ti != tj {
			return ti < tj
		}
		if gi, gj := groupKey(out[i].GroupRank), groupKey(out[j].GroupRank); gi != gj {
			return gi < gj
		}
		// D2：atCap 已移出排名键，不再参与组内比较。
		// 组内再看手动优先。
		if out[i].Preferred != out[j].Preferred {
			return out[i].Preferred
		}
		if out[i].Score == out[j].Score {
			// 同分看可信度：分数只看可用率/延迟/速度，可信度是另一条轴。
			if out[i].Trust != out[j].Trust {
				return out[i].Trust > out[j].Trust
			}
			if li, lj := s.InFlight(out[i].ID), s.InFlight(out[j].ID); li != lj {
				return li < lj
			}
			return out[i].ID < out[j].ID
		}
		return out[i].Score > out[j].Score
	})
	if limit <= 0 {
		limit = s.cfg.MaxCandidates
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// Acquire 是 2.x 的兼容入口，返回的释放函数必须调用（可重复）。
//
// observe 阶段保留旧的准入计数，同时向 Lease 账本登记，避免两套生命周期；
// 正式准入阶段（Step 8 起）只走 Lease，一次请求一个名额。
func (s *Scheduler) Acquire(ctx context.Context, id int64) (func(), error) {
	l, tok, done, err := s.AcquireBody(ctx, id)
	if err != nil {
		return nil, err
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			if l != nil {
				l.Release(tok)
			}
			if done != nil {
				done()
			}
		})
	}, nil
}

// AcquireBody 与 Acquire 语义完全一致（含 observe 模式仍走旧 gate），
// 区别是把名额凭证交回调用方：由 Body 的生命周期负责 Release，
// done 只负责闸门/在途计数。分片路径用它把 Body 纳入 Lease 账本。
func (s *Scheduler) AcquireBody(ctx context.Context, id int64) (*Lease, Token, func(), error) {
	noop := func() {}
	if s == nil || id == 0 || s.cfg.MaxPerSource <= 0 {
		return nil, Token{}, noop, nil
	}
	if s.deleted(id) {
		// 源在下载途中被删：不建闸门直接放行，在途请求不该失败。
		return nil, Token{}, noop, nil
	}

	if s.cfg.Admission != "observe" {
		l, err := s.AcquireLease(ctx, id, KindNormal)
		if err != nil {
			return nil, Token{}, nil, err
		}
		if l == nil {
			return nil, Token{}, noop, nil
		}
		metrics.SourceInflight(id, 1)
		var once sync.Once
		done := func() { once.Do(func() { metrics.SourceInflight(id, -1) }) }
		return l, l.Token(), done, nil
	}

	release, err := s.gateFor(id).acquire(ctx)
	if err != nil {
		return nil, Token{}, nil, err
	}
	l, _ := s.acquireLeaseMode(ctx, id, KindNormal, "observe")
	metrics.SourceInflight(id, 1)
	var once sync.Once
	done := func() {
		once.Do(func() {
			release()
			metrics.SourceInflight(id, -1)
		})
	}
	if l == nil {
		return nil, Token{}, done, nil
	}
	return l, l.Token(), done, nil
}

// ReclaimSource 回收调用时该源已存在的全部 Lease，返回回收数量。
// 注意它只作用于当前快照：调用之后新申请的 Lease 不受影响，
// 因此不等同于源下线/隔离；真正的踢源需要先阻止新 Lease 进入。
// Body 仍持有引用时，名额等最后一个 Body 退出才归还。
func (s *Scheduler) ReclaimSource(id int64, reason string) int {
	if s == nil || id == 0 {
		return 0
	}
	if s.leases == nil {
		return 0
	}
	set := s.leases.peek(id)
	if set == nil {
		return 0
	}
	set.mu.Lock()
	ls := make([]*Lease, 0, len(set.leases))
	for _, l := range set.leases {
		ls = append(ls, l)
	}
	set.mu.Unlock()
	n := 0
	for _, l := range ls {
		if l.Reclaim(reason) {
			n++
		}
	}
	return n
}

// AcquireLease 按当前准入模式申请一个 A 档名额。必须在拨号之前调用。
func (s *Scheduler) AcquireLease(ctx context.Context, id int64, kind LeaseKind) (*Lease, error) {
	if s == nil || id == 0 || s.cfg.MaxPerSource <= 0 {
		return nil, nil
	}
	if s.deleted(id) {
		// 源在下载途中被删：不再为新请求记账（账面在 Forget 里已清）。
		return nil, nil
	}
	return s.acquireLeaseMode(ctx, id, kind, s.cfg.Admission)
}

// TryAcquireLease 只尝试一次，名额已满时返回 (nil, nil)，不排队、不等待。
//
// 3.5.16 的第二竞速候选必须走这条路径：拿不到名额就不启动第二路，
// 让第一路照常跑完，而不是让一个「可能根本用不上」的并行请求阻塞请求本身。
func (s *Scheduler) TryAcquireLease(ctx context.Context, id int64, kind LeaseKind) (*Lease, error) {
	if s == nil || id == 0 || s.cfg.MaxPerSource <= 0 {
		return nil, nil
	}
	if s.deleted(id) {
		return nil, nil
	}
	if s.cfg.Admission == "observe" {
		return s.acquireLeaseMode(ctx, id, kind, "observe")
	}
	l, err := s.acquireLeaseMode(ctx, id, kind, "non_blocking")
	if errors.Is(err, ErrLeaseAtCap) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return l, nil
}

const (
	// MaxReselect 是整请求因配置代次变化触发的新快照重选上限。
	MaxReselect = 2
	// MaxRefill 是候选池按需补批次数上限（总检查 <= 3*max_candidates）。
	MaxRefill = 2
)

func (s *Scheduler) acquireLeaseMode(ctx context.Context, id int64, kind LeaseKind, mode string) (*Lease, error) {
	return s.acquireLeaseModeWait(ctx, id, kind, mode, s.cfg.WaitTimeout)
}

func (s *Scheduler) acquireLeaseModeWait(ctx context.Context, id int64, kind LeaseKind, mode string, wait time.Duration) (*Lease, error) {
	hard, dispatch := s.cfg.caps()
	set := s.leases.get(id, hard, dispatch)
	l, err := set.acquire(ctx, kind, mode, wait)
	if err != nil {
		return nil, err
	}
	set.mu.Lock()
	set.publishLocked()
	set.mu.Unlock()
	return l, nil
}

// AcquireLeaseUntil 按整请求共享截止申请名额：首次入队只等待剩余预算，
// 预算耗尽转非阻塞，绝不把非正等待交给会重置默认 2s 的等待入口。
// blocking 模式不套用有限等待计时器：共享截止只约束 wait_then_fallback，
// blocking 的等待由 ctx 生命周期决定，不因 rem<=0 被降级为非阻塞。
func (s *Scheduler) AcquireLeaseUntil(ctx context.Context, id int64, kind LeaseKind, deadline time.Time) (*Lease, error) {
	if s == nil || id == 0 || s.cfg.MaxPerSource <= 0 {
		return nil, nil
	}
	if s.deleted(id) {
		return nil, nil
	}
	mode := s.cfg.Admission
	if mode == "blocking" || deadline.IsZero() {
		return s.acquireLeaseMode(ctx, id, kind, mode)
	}
	rem := time.Until(deadline)
	if rem <= 0 {
		return s.TryAcquireLease(ctx, id, kind)
	}
	if mode == "wait_then_fallback" {
		return s.acquireLeaseModeWait(ctx, id, kind, mode, rem)
	}
	return s.acquireLeaseMode(ctx, id, kind, mode)
}

// LeaseHeld 是某台源当前持有的租约数（含 reserved/reclaiming）。
func (s *Scheduler) LeaseHeld(id int64) int {
	if s == nil || s.cfg.MaxPerSource <= 0 {
		return 0
	}
	hard, dispatch := s.cfg.caps()
	held, _, _, _, _ := s.leases.get(id, hard, dispatch).snapshot()
	return held
}

// gateFor 取某台源的闸门，首次使用时初始化。
func (s *Scheduler) gateFor(id int64) *gate {
	s.loadMu.Lock()
	defer s.loadMu.Unlock()
	if s.gates == nil {
		s.gates = map[int64]*gate{}
	}
	if g, ok := s.gates[id]; ok {
		return g
	}
	// 从配置上限起步，没样本不做猜测：有证据才退，证明恢复再涨。
	g := newGate(id, s.cfg.MaxPerSource, s.cfg.MaxPerSource)
	s.gates[id] = g
	// 与 Forget 撞车时两种顺序都不会把闸门留在表里，
	// 本次请求仍拿到临时闸门继续跑。
	if s.isGone(id) {
		delete(s.gates, id)
		return newGate(id, s.cfg.MaxPerSource, s.cfg.MaxPerSource)
	}
	return g
}

// InFlight 是某台源此刻占用的名额数，用于选源时负载均衡。
func (s *Scheduler) InFlight(id int64) int {
	return s.LeaseHeld(id)
}

// CanDispatch 报告该源此刻是否还有可立即派发的名额（未达 dispatch 上限）。
// 供 D-5「有空闲后备才立即降级、无空闲后备按原准入规则有限等首个合格源」判定。
func (s *Scheduler) CanDispatch(id int64) bool {
	if s == nil || id == 0 || s.cfg.MaxPerSource <= 0 {
		return true
	}
	if s.deleted(id) {
		return false
	}
	return !s.atCap(id)
}

// atCap 判断普通请求此刻是否会被拒绝；observe 阶段不把 80% 当上限。
func (s *Scheduler) atCap(id int64) bool {
	if s == nil || s.cfg.MaxPerSource <= 0 {
		return false
	}
	hard, dispatch := s.cfg.caps()
	limit := dispatch
	if s.cfg.Admission == "observe" {
		limit = hard
	}
	held, _, _, _, _ := s.leases.get(id, hard, dispatch).snapshot()
	return held >= limit
}

// Rewrite 把官方地址改写成某个源的地址。
//
//	docker：换 host，/v2/... 原样保留
//	github：前缀代理，<base>/<完整原始 URL>
func (s *Scheduler) Rewrite(kind string, base *url.URL, c Candidate) (*url.URL, bool) {
	cb, err := url.Parse(strings.TrimRight(c.BaseURL, "/"))
	if err != nil || cb.Host == "" {
		return nil, false
	}
	// registry:<host> 的路径只由候选自己已验证的模式决定，不改道、不回退：
	// native      → /v2/<name>/...
	// host_prefix → /v2/<host>/<name>/... 是独立的一族，不在这里生成。
	if kind == "registry" {
		return nil, false
	}
	if host, ok := strings.CutPrefix(kind, "registry:"); ok {
		if host == "" || !strings.EqualFold(host, base.Host) {
			return nil, false
		}
		u := *base
		u.Scheme, u.Host = cb.Scheme, cb.Host
		switch c.RegistryPath {
		case "native":
			u.Path = base.Path
		case "host_prefix":
			u.Path = "/v2/" + host + strings.TrimPrefix(base.Path, "/v2")
			// 路径已经换过，base 的 RawPath 描述的是旧路径：留着会让 String()
			// 在「旧 RawPath 恰好仍是新 Path 的合法编码」时输出错误转义，必须清空。
			u.RawPath = ""
		default:
			// 空值/未知模式一律拒绝，绝不猜一条路径出来。
			return nil, false
		}
		u.RawQuery = base.RawQuery
		return &u, true
	}
	if kind == "docker" || kind == "ghcr" {
		u := *base
		u.Scheme = cb.Scheme
		u.Host = cb.Host
		u.Path = base.Path
		// 带 ghcr.io 前缀的源（mirror-lens 同款，如 gp.zzgg.eu.org）回源路径是
		// /v2/ghcr.io/<repo>/...，而 base.Path 是 /v2/<repo>/...（name 已剥掉 ghcr.io）。
		// 把开头的 /v2 换成 /v2/<base.Host> 即得。base.Host 在 ghcr 场景恒为 ghcr.io。
		if kind == "ghcr" && c.GhcrPrefix {
			u.Path = "/v2/" + base.Host + strings.TrimPrefix(base.Path, "/v2")
		}
		u.RawQuery = base.RawQuery
		return &u, true
	}
	u := *cb
	u.Path = strings.TrimRight(cb.Path, "/") + "/" + base.String()
	return &u, true
}

// Hint 是失败回报里的附加信息。
type Hint struct {
	// Code 是上游 HTTP 状态码，0 表示连接失败/超时；只用于限流统计。
	Code int

	// Mode 是耗时口径：single 整次、stream 首字节、chunk 单段，不能混。
	Mode string

	RetryAfter time.Duration

	// Stage 是请求阶段（3.5.39 F05）：probe / fetch；未设置 → other。
	Stage string

	// ErrKind 是显式错误分类（3.5.39 F05）；空/未知按 code/res 派生。
	// 唯一生产写入点：parallel 整份哈希失败（hash）。其余样本按派生口径。
	ErrKind string
}

// Outcome 是一次回源的调度语义。Miss/Auth 是中性结果：既不是成功，
// 也不是源故障，所以既不建粘性也不进冷却，只留事件备查。
type Outcome int

const (
	// OutcomeOK 拿到了内容。
	OutcomeOK Outcome = iota
	// OutcomeMiss 是 404/410：源答得很正常，只是没有这个资源。
	OutcomeMiss
	// OutcomeAuth 是 401/403：源要求认证，换源不一定能解决，但不代表源坏。
	OutcomeAuth
	// OutcomeFail 是 429/5xx/网络失败：源本身有问题，按故障策略处理。
	OutcomeFail
	// OutcomeLocalEgress records local egress failure without source penalties.
	OutcomeLocalEgress
)

// Report 兼容旧调用：true=成功，false=失败。
func (s *Scheduler) Report(kind string, c Candidate, ok bool, d time.Duration, hints ...Hint) {
	o := OutcomeFail
	if ok {
		o = OutcomeOK
	}
	s.ReportOutcome(kind, c, o, d, hints...)
}

// noteStaleOutcome 记录一条不归属当前熔断态的结果：只进有界 append-only
// 事件账，不改熔断/粘性/brev/持久化状态。
func (s *Scheduler) noteStaleOutcome(kind string, c Candidate, o Outcome, code int, rev int64, at time.Time) {
	s.staleMu.Lock()
	// L1-F4：旧代次事件账有界（保留最近 256 条），避免长跑单调增长。
	const staleEventMax = 256
	if len(s.staleEvents) >= staleEventMax {
		copy(s.staleEvents, s.staleEvents[len(s.staleEvents)-staleEventMax+1:])
		s.staleEvents = s.staleEvents[:staleEventMax-1]
	}
	metrics.StaleOutcomeInc(staleOutcomeLabel(o))
	s.staleEvents = append(s.staleEvents, StaleOutcomeEvent{
		SourceID: c.ID, Kind: kind, Epoch: c.Epoch, Gen: c.Gen,
		Outcome: o, Code: code, Rev: rev, Token: c.ProbeTok, At: at,
	})
	s.staleMu.Unlock()
}

// staleOutcomeLabel 把 Outcome 折叠为 stale_outcomes_total 的封闭标签（3.5.39 F06）。
func staleOutcomeLabel(o Outcome) string {
	switch o {
	case OutcomeOK:
		return "ok"
	case OutcomeFail:
		return "fail"
	case OutcomeMiss, OutcomeAuth, OutcomeLocalEgress:
		return "neutral"
	default:
		return "other"
	}
}

func (s *Scheduler) reportStaleMetrics(kind string, o Outcome, code int, mode string, d time.Duration, stage, errKind string) {
	res := metrics.SourceNeutral
	switch o {
	case OutcomeOK:
		res = metrics.SourceOK
	case OutcomeFail:
		res = metrics.SourceFail
	}
	metrics.SourceResult(kind, res, code, mode, d)
	metrics.SourceResultStage(kind, stage, res, code, errKind, d)
}

// ReportOutcome 记录一次实际回源结果。
//
//   - OutcomeOK：闭合熔断、刷新粘性、计成功样本；
//   - OutcomeMiss / OutcomeAuth：中性，不动熔断与粘性，事件照记；
//   - OutcomeFail：进冷却（逐次翻倍），带 Retry-After 时取 max(本地退避, Retry-After)。
func (s *Scheduler) ReportOutcome(kind string, c Candidate, o Outcome, d time.Duration, hints ...Hint) {
	if s == nil || c.ID == 0 {
		return
	}
	k := pkey(kind, c.ID)
	code, mode := 0, ""
	stage, errKind := "", ""
	if len(hints) > 0 {
		code, mode = hints[0].Code, hints[0].Mode
		stage, errKind = hints[0].Stage, hints[0].ErrKind
	}
	// 3.5.39 F05：LocalEgress 强制 other（fakeip 出口兜底，与 gateway 强制点双保险）。
	if o == OutcomeLocalEgress {
		stage = "other"
	}
	if mode == "" {
		mode = "other"
	}
	// 同一 key 的上报串行：rev 分配与落库/入队必须在同一段临界区里完成，
	// 否则两条并发上报可能「先拿大 rev 的先落库」，事件顺序与 rev 相反。
	lk := s.keyLock(k)
	lk.Lock()
	defer lk.Unlock()

	var now time.Time
	var brk *store.BreakerState
	s.mu.Lock()
	if c.Gen != 0 && s.gen[c.ID]+1 != c.Gen {
		// 候选来自旧生命周期（源被删除后 id 被复用）：结果不能写进新源。
		s.mu.Unlock()
		return
	}
	if s.isGone(c.ID) {
		// 源已删除：写回去就是复活刚清理的熔断、粘性、事件和指标。
		s.mu.Unlock()
		return
	}
	b := s.brk[k]
	// 归属校验（R0.4 §3.2/§3.4）：熔断进入打开/半开态后，只有当前探测
	// 令牌的持有者可以改状态。无令牌的晚到结果（含提前发出的普通请求）
	// 不得关闭/覆盖新熔断，也不得清掉新探测资格。
	stale := ""
	if b != nil && b.probing {
		// 有探测在飞：只有当前令牌持有者可以结算，未持令牌的普通请求
		// 晚到也不能关闭熔断或抢占资格。
		switch {
		case c.ProbeTok == 0:
			stale = "unowned"
		case b.probeTok != c.ProbeTok,
			c.Gen != 0 && b.probeGen != c.Gen,
			c.Epoch != 0 && b.probeEpoch != c.Epoch:
			stale = "token_mismatch"
		}
	} else if c.ProbeTok != 0 {
		// 带着旧令牌回来而当前没有这个探测（已结算/已回收/换轮）：
		// 只记事件，不改新的熔断或资格。
		if b == nil || b.probeTok != c.ProbeTok ||
			(c.Gen != 0 && b.probeGen != c.Gen) ||
			(c.Epoch != 0 && b.probeEpoch != c.Epoch) {
			stale = "token_mismatch"
		}
	} else if b != nil && b.fails > 0 && c.Snapshot && c.BreakerRev != s.brev[k] {
		// 无令牌的普通请求在飞期间熔断已被别的结果改写：它是旧状态
		// 下发出的，不能关闭/覆盖新熔断，也不能叠加失败。
		stale = "unowned"
	}
	if stale == "" && c.Epoch != 0 && c.Epoch != s.schedEpoch {
		// 旧配置代次的结果：只结算自身的计数账与事件账（append-only、
		// 带旧 epoch/Gen 与当时 brev 快照），不改写新配置的熔断/粘性/
		// brev/落库事件状态；本次若持探测资格，只按令牌释放它。
		if b != nil && c.ProbeTok != 0 && b.probeTok == c.ProbeTok {
			b.probing = false
			b.probeTok, b.probeGen, b.probeEpoch = 0, 0, 0
		}
		rev, at := s.brev[k], s.now()
		s.mu.Unlock()
		s.noteStaleOutcome(kind, c, o, code, rev, at)
		s.reportStaleMetrics(kind, o, code, mode, d, stage, errKind)
		return
	}
	if stale != "" {
		rev, at := s.brev[k], s.now()
		s.mu.Unlock()
		s.noteStaleOutcome(kind, c, o, code, rev, at)
		s.reportStaleMetrics(kind, o, code, mode, d, stage, errKind)
		return
	}
	now = s.now()
	switch o {
	case OutcomeOK:
		delete(s.brk, k)
		s.sticky[kind] = stickyPick{cand: c, at: now}
		// fails=0 的墓碑行：让并发里晚到的失败按 rev 比不过它。
		brk = &store.BreakerState{SourceID: c.ID, Kind: kind, UpdatedAt: now.UnixNano()}
	case OutcomeMiss, OutcomeAuth, OutcomeLocalEgress:
		// 中性结果：不建粘性、不清熔断、不进冷却，也不写状态行。
		// 已有粘性也不动——它是这台源上一次「真拿到内容」的证明。
		// 本次若占用了半开探测资格（归属已校验），中性出口释放本次资格。
		if b := s.brk[k]; b != nil && b.probing {
			b.probing = false
			b.probeTok, b.probeGen, b.probeEpoch = 0, 0, 0
		}
	default:
		b := s.brk[k]
		if b == nil {
			b = &breaker{}
		}
		b.fails++
		b.probing = false
		b.probeTok, b.probeGen, b.probeEpoch = 0, 0, 0
		shift := b.fails - 1
		if shift > maxBackoffShift {
			shift = maxBackoffShift
		}
		cool := s.cfg.FailCooldown << shift
		if len(hints) > 0 && hints[0].RetryAfter > cool {
			cool = hints[0].RetryAfter
		}
		if cool > s.cfg.MaxCooldown {
			cool = s.cfg.MaxCooldown
		}
		b.until = now.Add(cool)
		s.brk[k] = b
		brk = &store.BreakerState{
			SourceID: c.ID, Kind: kind, Fails: b.fails,
			Until: b.until.Unix(), UpdatedAt: now.UnixNano(),
		}
	}
	// 版本号在锁内递增：内存里谁后改，谁的号就大。中性事件不写状态行，
	// 但也要取号，保证它在重试队列里和失败/成功事件保持同一顺序。
	s.brev[k]++
	rev := s.brev[k]
	if brk != nil {
		brk.Rev = rev
	}
	gen := s.gen[c.ID]
	s.mu.Unlock()

	// git 能通说明实现了 smart HTTP，记下来下次不用再试错。
	if o == OutcomeOK && kind == "git" && s.st != nil {
		_ = s.st.SetGitCap(c.ID, true)
	}
	res := metrics.SourceNeutral
	switch o {
	case OutcomeOK:
		res = metrics.SourceOK
	case OutcomeFail:
		res = metrics.SourceFail
	}
	metrics.SourceResult(kind, res, code, mode, d)
	metrics.SourceResultStage(kind, stage, res, code, errKind, d)
	// 事件与熔断状态一个事务落库：只写进一件，重启后就会按错误的那半恢复。
	if s.persistBarrier != nil {
		s.persistBarrier()
	}
	rec := store.OutcomeRecord{
		SourceID: c.ID, Kind: kind, OK: o == OutcomeOK,
		Neutral: o == OutcomeMiss || o == OutcomeAuth || o == OutcomeLocalEgress,
		Code:    code, MS: d.Milliseconds(), Breaker: brk, Rev: rev,
	}
	s.persist(gen, rec)
}

// persist 把结果写进库。写失败时不能回滚内存——可能已经有更高 rev 的
// 后续结果——而是把事件追加到该 key 的 FIFO 队列，同时把熔断快照单独
// 记下来：事件队列有上限，快照没有，保证状态不会被事件洪峰挤掉。
func (s *Scheduler) persist(gen uint64, rec store.OutcomeRecord) {
	if s.persistFn == nil {
		return
	}
	s.wseq.Lock()
	defer s.wseq.Unlock()
	// 该 key 还有没补完的事件：一律排队，不能直写插到旧 rev 前面。
	if s.hasBacklog(pkeyOf(rec)) {
		s.enqueueLocked(gen, rec)
		return
	}
	if s.write(rec, gen) {
		s.dropState(rec)
		return
	}
	s.enqueueLocked(gen, rec)
}

// hasBacklog 报告该 key 是否还有待补的事件或未落盘的熔断快照。
func (s *Scheduler) hasBacklog(k string) bool {
	s.retryMu.Lock()
	defer s.retryMu.Unlock()
	if len(s.pending[k]) > 0 {
		return true
	}
	_, ok := s.pstate[k]
	return ok
}

func pkeyOf(rec store.OutcomeRecord) string { return pkey(rec.Kind, rec.SourceID) }

// keyLock 是某个 (kind,id) 专用的串行锁。
//
// 不用 sync.Mutex 是为了能观测等待者：测试需要确认「另一条上报已经卡在
// 这把锁上」再放行前一条，而不是靠 sleep 猜它有没有被调度到。
type keyLock struct {
	sem     chan struct{}
	waiting atomic.Int32
}

func newKeyLock() *keyLock { return &keyLock{sem: make(chan struct{}, 1)} }

func (l *keyLock) Lock() {
	l.waiting.Add(1)
	l.sem <- struct{}{}
	l.waiting.Add(-1)
}

func (l *keyLock) Unlock() { <-l.sem }

func (l *keyLock) TryLock() bool {
	select {
	case l.sem <- struct{}{}:
		return true
	default:
		return false
	}
}

// Waiters 返回正卡在 Lock() 里的数量。
func (l *keyLock) Waiters() int32 { return l.waiting.Load() }

// keyLock 返回某个 (kind,id) 专用的串行锁。
func (s *Scheduler) keyLock(k string) *keyLock {
	if v, ok := s.kl.Load(k); ok {
		return v.(*keyLock)
	}
	v, _ := s.kl.LoadOrStore(k, newKeyLock())
	return v.(*keyLock)
}

// dropState 在一条带熔断状态的记录确认落盘后，清掉它的待写快照。
func (s *Scheduler) dropState(rec store.OutcomeRecord) {
	if rec.Breaker == nil {
		return
	}
	k := pkeyOf(rec)
	s.retryMu.Lock()
	if p, ok := s.pstate[k]; ok && p.rec.Rev <= rec.Rev {
		delete(s.pstate, k)
	}
	s.retryMu.Unlock()
}

// write 落盘一条记录。返回 true 表示已处理（写入成功，或代次已过期而
// 主动丢弃）；false 表示失败、需要重试。
//
// 持 pmu 再校验代次：Forget/Revive 都是「gen++ → 放 mu → 拿 pmu → 改库」，
// 所以这里若看到代次已变，说明身份已经换过，这份写入必须放弃。
func (s *Scheduler) write(rec store.OutcomeRecord, gen uint64) bool {
	s.pmu.Lock()
	defer s.pmu.Unlock()
	s.mu.Lock()
	stale := s.isGone(rec.SourceID) || s.gen[rec.SourceID] != gen
	s.mu.Unlock()
	if stale {
		return true
	}
	if err := s.persistFn(rec); err != nil {
		log.Printf("调度：写回源结果失败（源 %d/%s rev=%d）: %v", rec.SourceID, rec.Kind, rec.Rev, err)
		return false
	}
	return true
}

func (s *Scheduler) enqueue(gen uint64, rec store.OutcomeRecord) {
	s.wseq.Lock()
	defer s.wseq.Unlock()
	s.enqueueLocked(gen, rec)
}

// enqueueLocked 要求持 wseq。
func (s *Scheduler) enqueueLocked(gen uint64, rec store.OutcomeRecord) {
	k := pkeyOf(rec)
	s.retryMu.Lock()
	// 熔断快照独立保留：即使随后事件队列溢出丢掉这条事件，状态也不会丢。
	if rec.Breaker != nil {
		if p, ok := s.pstate[k]; !ok || p.rec.Rev < rec.Rev {
			s.pstate[k] = pendingWrite{rec: rec, gen: gen}
		}
	}
	// 不按到达顺序判断新旧：写失败与入队之间没有顺序保证，rev1 可能晚于
	// rev2 到达。按 rev 插入，保证事件表里的顺序和状态变更顺序一致。
	q := append(s.pending[k], pendingWrite{rec: rec, gen: gen})
	sort.SliceStable(q, func(i, j int) bool { return q[i].rec.Rev < q[j].rec.Rev })
	if len(q) > pendingCap {
		drop := len(q) - pendingCap
		log.Printf("调度：%s 待重试事件队列已满，丢弃 %d 条较旧事件（熔断快照另存）", k, drop)
		q = q[drop:]
	}
	s.pending[k] = q
	s.retryMu.Unlock()
	s.schedulePending(k, 200*time.Millisecond)
}

func (s *Scheduler) schedulePending(k string, d time.Duration) {
	s.retryMu.Lock()
	_, hasState := s.pstate[k]
	if len(s.pending[k]) == 0 && !hasState {
		s.retryBusy[k] = false
		s.retryMu.Unlock()
		return
	}
	if s.retryBusy[k] {
		s.retryMu.Unlock()
		return
	}
	s.retryBusy[k] = true
	if d <= 0 {
		d = time.Millisecond
	}
	s.retryWait[k] = d
	s.retryMu.Unlock()
	time.AfterFunc(d, func() { s.flushPending(k) })
}

func (s *Scheduler) flushPending(k string) {
	s.retryMu.Lock()
	var p pendingWrite
	stateOnly := false
	if q := s.pending[k]; len(q) > 0 {
		p = q[0]
	} else if v, ok := s.pstate[k]; ok {
		// 事件都补完了，但这条状态还没确认落盘（可能事件已被溢出丢弃）：
		// 只写状态，不重复插事件。
		p, stateOnly = v, true
	} else {
		s.retryBusy[k] = false
		delete(s.retryWait, k)
		s.retryMu.Unlock()
		return
	}
	s.retryMu.Unlock()

	rec := p.rec
	if stateOnly {
		rec.BreakerOnly = true
	}
	ok := s.write(rec, p.gen)

	s.retryMu.Lock()
	if ok {
		if !stateOnly {
			// 只有写成功才出队；失败时保留队首，退避后重写同一条。
			if q := s.pending[k]; len(q) > 0 && q[0].rec.Rev == p.rec.Rev && q[0].gen == p.gen {
				s.pending[k] = q[1:]
			}
		}
		if p.rec.Breaker != nil {
			if v, still := s.pstate[k]; still && v.rec.Rev <= p.rec.Rev {
				delete(s.pstate, k)
			}
		}
	}
	more := len(s.pending[k]) > 0
	if _, still := s.pstate[k]; still {
		more = true
	}
	d := s.retryWait[k]
	if !more {
		delete(s.pending, k)
		delete(s.retryWait, k)
	}
	s.retryBusy[k] = false
	s.retryMu.Unlock()

	if ok {
		// 还有积压：立刻取下一条，不要等下一次上报来唤醒。
		if more {
			s.schedulePending(k, 5*time.Millisecond)
		}
		return
	}
	d *= 2
	if d < 200*time.Millisecond {
		d = 200 * time.Millisecond
	}
	if d > 30*time.Second {
		d = 30 * time.Second
	}
	log.Printf("调度：重试写回仍失败（源 %d/%s），%v 后再试", p.rec.SourceID, p.rec.Kind, d)
	s.schedulePending(k, d)
}

// Snapshot 给面板看：每个协议当前的顺序与分数。
type SnapshotRow struct {
	Kind  string      `json:"kind"`
	Items []Candidate `json:"items"`
}

func (s *Scheduler) Snapshot(kinds []string) []SnapshotRow {
	var out []SnapshotRow
	for _, k := range kinds {
		cs := s.candidatesN(k, s.cfg.MaxCandidates)
		if len(cs) == 0 {
			continue
		}
		out = append(out, SnapshotRow{Kind: k, Items: cs})
	}
	return out
}

func pkey(kind string, id int64) string {
	return kind + "|" + strconv.FormatInt(id, 10)
}

// blobFloorP0Bps 是 P0 排序层的慢源阈值（固定 1 MiB/s，不读配置键）。
const blobFloorP0Bps int64 = 1 << 20

// speedTierFlags 按同 kind 的新鲜完整 proxy_speed 样本判定 Sticky 奖励资格与
// 已证实慢源。样本不足时两者均为 false：未知速度既不奖励，也不自动判慢。
func speedTierFlags(st store.SourceStat, kind string, recent map[int64]store.RecentSpeed) (stickyEligible, degraded bool) {
	minN := 3
	if kind == "ghcr" {
		minN = 2
	}
	rs := recent[st.ID]
	if rs.N < minN {
		return false, false
	}
	if rs.KBps*1000 >= blobFloorP0Bps {
		return true, false
	}
	return false, true
}

// perfTier 返回性能层：0 正常/未知，1 已证实慢源。
func perfTier(c Candidate) int {
	if c.SpeedDegraded {
		return 1
	}
	return 0
}

// score 把三个指标压到 0..1 再加权。
// 成功率做贝叶斯平滑（先验 50%）；缺速度样本给中性 0.5，给 0 会让新源排不上。
func score(st store.SourceStat, speedCapKBps float64) float64 {
	const prior, priorWeight = 0.5, 2.0
	okRate := (float64(st.OK) + prior*priorWeight) / (float64(st.Samples) + priorWeight)
	lat := 0.5
	if st.LatencyMS > 0 {
		lat = 1 / (1 + float64(st.LatencyMS)/800)
	}
	spd := 0.5
	if st.SpeedKBps > 0 {
		if speedCapKBps <= 0 {
			speedCapKBps = 12000
		}
		spd = math.Min(float64(st.SpeedKBps)/speedCapKBps, 1)
	}
	return 0.5*okRate + 0.25*lat + 0.25*spd
}

// ScoreOf 暴露调度用的评分公式，供面板显示，保证两边是同一份数。
func ScoreOf(st store.SourceStat, speedCapKBps float64) float64 {
	return score(st, speedCapKBps)
}

// DispatchCap 返回单源硬上限与普通派发上限（3.0 固定配额，AIMD 已下线）。
func (s *Scheduler) DispatchCap() (hard, dispatch int) {
	if s == nil {
		return 0, 0
	}
	return s.cfg.caps()
}

// SpeedCapKBps 是当前速度项的饱和点。
func (s *Scheduler) SpeedCapKBps() float64 {
	if s == nil {
		return 12000
	}
	return s.cfg.SpeedCapKBps
}

// InvalidateLists 丢掉候选缓存并推进配置代次，改完调度设置后立刻生效。
// 只用于配置写口；运行期探测/统计写回用 InvalidateCandidates。
func (s *Scheduler) InvalidateLists() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.schedEpoch++
	s.lists = map[string]listEntry{}
	s.mu.Unlock()
}
