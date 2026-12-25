// Package gateway 是统一加速入口：认证 → 适配器解析 → 缓存 → 回源。
// 阶段 0/1 只挂载 /raw/，接口按后续 /http/ /git/ /v2/ 的形状写。
package gateway

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/adapter/ghadapter"
	"github.com/zggnh12345/mirror-lens/internal/adapter/gitadapter"
	"github.com/zggnh12345/mirror-lens/internal/adapter/httpadapter"
	"github.com/zggnh12345/mirror-lens/internal/adapter/raw"
	"github.com/zggnh12345/mirror-lens/internal/adapter/registryadapter"
	"github.com/zggnh12345/mirror-lens/internal/auth"
	"github.com/zggnh12345/mirror-lens/internal/cache"
	"github.com/zggnh12345/mirror-lens/internal/endpoint"
	"github.com/zggnh12345/mirror-lens/internal/gc"
	"github.com/zggnh12345/mirror-lens/internal/ghapi"
	"github.com/zggnh12345/mirror-lens/internal/keymutex"
	"github.com/zggnh12345/mirror-lens/internal/logging"
	"github.com/zggnh12345/mirror-lens/internal/metrics"
	"github.com/zggnh12345/mirror-lens/internal/redirecttrust"
	"github.com/zggnh12345/mirror-lens/internal/registryhost"
	"github.com/zggnh12345/mirror-lens/internal/safehttp"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/unified"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
	"github.com/zggnh12345/mirror-lens/internal/version"
)

// Version 供面板与出站 UA 使用，定义在 internal/version。
const Version = version.Version

type Gateway struct {
	st         *store.Store
	cache      *cache.Store
	cli        *http.Client
	guard      *safehttp.Guard
	tokenGuard *safehttp.Guard
	raw        *raw.Adapter
	ghAd       *ghadapter.Adapter
	httpAd     *httpadapter.Adapter
	gitAd      *gitadapter.Adapter
	regAd      *registryadapter.Adapter
	policies   v2auth.PolicyResolver
	ghMeta     *ghapi.Client
	maxSize    int64

	cacheMaxBytes  int64
	cacheMinFree   int64 // 磁盘剩余低于此值暂停落盘，0 = 不设底线
	diskLowFlag    atomic.Bool
	quotaMu        sync.Mutex
	gc             *gc.GC
	now            func() time.Time
	sched          *scheduler.Scheduler
	flights        sync.Map      // cacheKey -> *flight（缓冲型适配器用）
	replicaFlights sync.Map      // cacheKey -> *replicaFlight（跨 Registry 竞速合并）
	locks          *keymutex.Map // cacheKey -> 锁（流式填充用，空闲即回收）
	fillMu         sync.Mutex
	fillFlights    map[string]chan struct{} // cacheKey -> 正在回源的流式填充
	verifyFail     atomic.Int64             // 校验不过、因此没落盘的次数（进程内计数）
	bufs           sync.Pool                // 64KB 转发缓冲，避免每块重新分配
	par            ParOptions
	preSem         chan struct{}
	gitSem         chan struct{}
	relayLimit     int
	semOnce        sync.Once
	hedge          HedgeOptions
	// race 是 3.5.16 Registry Manifest 竞速的运行时参数；零值用 hedge.After。
	race               RaceOptions
	raceCfg            atomic.Value // *starRaceSnapshot（Host 级 star_race 开关快照）
	raceMu             sync.Mutex
	switchBudget       time.Duration                              // 测试注入用，0 时走 3s 默认
	switchReplayBudget time.Duration                              // 测试注入用，0 时走 5s 默认回放预算
	parTargets         func(*adapter.Plan) []fetchTarget          // 测试注入用，nil 时走 targets()
	speedProbe         func(id int64, kind string, n int) []int64 // 测试注入用，nil 时查 store
	relayFallbackOnce  sync.Once                                  // 回落客户端惰性构造
	relayFallbackHTTP  *http.Client                               // 未钉住中转的回落客户端（强制严格 public-only）
	requireToken       bool                                       // 代理路径是否强制 Access Token（false = 匿名放行）
	cdn                CDNOptions                                 // 边缘缓存策略（阶段 8）
	dockerOff          bool                                       // /v2/ 的 Docker Hub 通道关闭
	ghcrOff            bool                                       // /v2/ 的 GHCR 通道关闭
	disabledHosts      map[string]bool                            // /v2/ Foreign Host 访问拒绝列表
	scopePool          *unified.Pool                              // 3.5.17 RequestScope 全局容量池（G）
	scopeCfg           unified.ScopeConfig                        // 测试夹具可注入；生产保持零值（冻结默认）
	unifiedOff         bool                                       // 3.5.17 部署期全局回退（T62）
	replica            string                                     // 3.5.17 跨 Registry 副本模式：""/off/sequential/race（部署期基线）
	zeroStallHandover  bool                                       // 3.5.36 Blob 零停顿交接内部测试开关（默认 false）
	replicaCfg         atomic.Value                               // *replicaModeSnapshot（UI 跨站模式快照，10s TTL）
	githubOff          bool                                       // /gh/ /raw/ /git/ 关闭
	priv               PrivateOptions                             // 私有请求的中转与回退策略
	privAuth           PrivateAuthOptions                         // 3.5.15 私有认证（默认关闭）
	privNeg            *negCache                                  // 认证失败负缓存
	cacheEpoch         int64                                      // Registry 缓存命名空间代次
	trusted            atomic.Value                               // []TrustedRelay，面板热更新
	privMu             sync.Mutex
	privFails          map[string]int
	privUntil          map[string]time.Time
	pinClients         sync.Map // "id|v4|v6" -> *http.Client（只拨钉住地址）
	pinMu              sync.Mutex
	pinWarnAt          map[int64]time.Time
	privSem            chan struct{} // 回退官方时限制同时下载的文件数
	parFills           atomic.Int64  // 真正走了并行分片的次数
	parBytes           atomic.Int64  // 并行分片下下来的字节
	parFalls           atomic.Int64  // 试过但退回单流（不支持 Range、源不够等）
	tasks              *taskReg
	crossRuns          *crossRunRing // 18f：跨 Registry 运行时状态有界环形缓冲
	degradeMu          sync.Mutex
	degradeAt          map[int64]time.Time
	probeAt            map[int64]time.Time // 面板活跃任务表（内存）
}

type ParOptions struct {
	Enabled   bool
	MinSize   int64
	ChunkSize int64
	Workers   int
	// TailVerify 为 true 时，最后一段字节要等整份哈希通过才放给客户端。
	TailVerify bool
	// RangeTTL 是「源不支持 Range」结论的缓存时长，0 表示每次预检都探。
	RangeTTL time.Duration
	// DegradeMBps / DegradeHold 控制星标源降级：最近 3 次真实单流都低于
	// DegradeMBps（MB/s）才改走并行，并行 DegradeHold 后放一次单流重探。
	DegradeMBps int64
	DegradeHold time.Duration

	// 单流实时判速与换源。窗口内平均低于 WatchMBps 判慢；
	// 备选源要有 SwitchFloorMiBPerSec 的历史样本才值得换；已发超过
	// SwitchMaxSentMiB 不再换；SwitchMax/SwitchGap 限制次数与间隔。
	WatchMBps            int64
	WatchWindow          time.Duration
	SwitchFloorMiBPerSec int64
	SwitchMinFileMiB     int64
	SwitchMaxSentMiB     int64
	SwitchMax            int
	SwitchGap            time.Duration

	// B 档与预检的独立配额（3.0）。0 表示用默认值 4。
	PreflightConcurrency int
	RelayConcurrency     int
	GitConcurrency       int
}

// CDNOptions 控制边缘缓存语义：Enabled=false 只发保守短 TTL，
// 打开后才把条目 TTL 让给边缘并加可清理的缓存标签。
type CDNOptions struct {
	Enabled bool
	MaxAge  int // 秒；0 = 沿用条目 TTL
}

// HedgeOptions 是响应头对冲的运行时参数。
type HedgeOptions struct {
	Enabled bool
	After   time.Duration // 首选源的响应头耐心预算
	Grace   time.Duration // 条件请求里等 304 的宽限
}

// RaceOptions 是 Registry Manifest 竞速（3.5.16）的运行时参数。
// 开关本身不在这里：Host 级总开关存 settings 表，Source 资格是星标，
// 两者都不该被一份静态配置绕过。
type RaceOptions struct {
	// After 是启动第二候选的耐心预算；0 表示复用 HedgeOptions.After。
	After time.Duration
}

// tokenAssemblyGeneration 标识 Gateway 进程内 Token Guard/Transport 装配代次。
// 每次 New 单调递增，确保不同装配实例的 Token 缓存 key 不互相命中。
var tokenAssemblyGeneration atomic.Uint64

type Options struct {
	Cache    *cache.Store
	RawBase  string
	MaxBytes int64
	GitTTL   time.Duration
	RawTTL   time.Duration
	Registry *registryadapter.Adapter
	// Policies 是 3.5.11 的 Realm 策略入口；生产必须注入 StorePolicy。
	// nil 时只允许官方直连（OfficialPolicy），绝不回退 11a 的按 Host 查表。
	Policies v2auth.PolicyResolver
	// RedirectTrust 是 3.5.28 G2-C3 的官方跨 Origin CDN 信任表。
	// nil 表示使用 redirecttrust.Default()（3.5.31 起为 2 条已批准官方 CDN，
	// 未列 Host 仍全部拒绝）；
	// 该字段只用于测试注入与未来装配，不提供运行时配置/开关。
	RedirectTrust *redirecttrust.Table
	// TokenCacheMax 是 token 缓存条目上限；0 用默认 1024。
	TokenCacheMax int
	CacheMaxBytes int64 // 缓存总量上限（字节），0 = 不限
	// CacheMinFreeBytes 是磁盘剩余底线：低于它就不落盘、改直通。
	// 配额管"缓存能用多少"，这条管"别把同一块盘上的别人挤死"。
	CacheMinFreeBytes int64
	Guard             *safehttp.Guard
	// TokenGuard 是 Token 端点专用地址门禁；为空时退回 Guard。
	TokenGuard *safehttp.Guard
	Parallel   ParOptions
	Hedge      HedgeOptions
	// Race 是 3.5.16 Registry Manifest 竞速的运行时参数（默认零值 = 用 hedge.After）。
	Race RaceOptions
	// 默认 false 匿名可读（适合公共加速站）；true 时客户端必须带 token。
	RequireToken bool
	// PrivateAuth 是 3.5.15 的私有认证运行时开关（默认全关）。
	PrivateAuth PrivateAuthOptions
	CDN         CDNOptions
	Private     PrivateOptions
	// Pool 是 3.5.17 RequestScope 全局容量池（G）。nil 时按 N=200、W=4 建默认池；
	// 生产装配用 GlobalCapacity(cfg.Limits.GlobalConcurrency, workers, 2, 2)。
	Pool *unified.Pool
	// ScopeConfig 仅供测试夹具注入（如缩小 PMax 做确定性预算耗尽）；
	// 生产必须留零值，零值即冻结默认 R=16 / P=8192。
	ScopeConfig unified.ScopeConfig
	// PTransport 仅供测试注入；nil 时 New 自动把底层 Transport 包成计量点。
	PTransport *unified.PTransport
	// UnifiedOff 关闭 3.5.17 统一执行框架（部署期全局回退，T62）。
	// 关闭后请求不建 RequestScope：Claim/预算/Range 全部回到旧执行链，
	// 不会出现单请求混用新旧框架。
	UnifiedOff bool
	// ReplicaMode 是跨 Registry 副本模式："sequential" 按 priority 顺序尝试，
	// "race" 首轮两路竞速 + 200ms Digest 投票；空/off 表示关闭（默认）。
	ReplicaMode string
	// ZeroStallBlobHandoverEnabled 开启无感换源（配置键 parallel.seamless_switch）。
	// 默认 false；设置页可改，保存后重启生效；测试也可直接注入。生产默认改为 true 属外部授权边界。
	ZeroStallBlobHandoverEnabled bool

	// 三类加速的独立开关（默认全开，零值即开启）。
	// Off 而不是 On：老调用方不传这几个字段时行为不变。
	DockerOff bool
	GHCROff   bool
	GitHubOff bool
	// DisabledHosts 是 /v2/ Foreign Host 的访问拒绝列表；只接受精确 Host。
	// 它只影响访问准入，不影响 Adapter 的多源范围。
	DisabledHosts []string
	// GHMetadata 为 nil 或未配置 Token 时，Release 下载完全不碰 GitHub API。
	GHMetadata *ghapi.Client
}

// resolveTokenGuard 显式 TokenGuard 优先；否则克隆回源 Guard，保证 Token
// 路径拿到独立实例而不是共享同一 *safehttp.Guard。
func resolveTokenGuard(guard, explicit *safehttp.Guard) *safehttp.Guard {
	if explicit != nil {
		return explicit
	}
	return guard.Clone()
}

func New(st *store.Store, o Options) *Gateway {
	if o.MaxBytes <= 0 {
		o.MaxBytes = 256 << 20
	}
	if o.Hedge.After <= 0 {
		o.Hedge.After = time.Second
	}
	if o.Hedge.Grace <= 0 {
		o.Hedge.Grace = 300 * time.Millisecond
	}
	guard := o.Guard
	if guard == nil {
		guard = safehttp.Default()
	}
	policies := o.Policies
	if policies == nil {
		// 生产装配必须注入 StorePolicy；未注入时只允许官方直连，
		// 绝不能退回 11a 的按 Host 查表 fallback。
		policies = v2auth.OfficialPolicy{}
	}
	if o.Pool == nil {
		o.Pool = unified.NewPool(unified.GlobalCapacity(0, 0, 2, 2))
	}
	cli := guard.Client()
	installSNIDialer(cli, guard)
	trust := o.RedirectTrust
	if trust == nil {
		trust = redirecttrust.Default()
	}
	// R-05：Token 端点必须使用独立 Guard 实例，不得与 Gateway 回源 Guard
	// 共享；Clone 保留同一安全配置。
	tokenGuard := resolveTokenGuard(guard, o.TokenGuard)
	tokenRT := tokenGuard.Client().Transport
	tokenGen := tokenAssemblyGeneration.Add(1)
	tokens := newTokenCache(o.TokenCacheMax)
	var privNeg *negCache
	// P 计量点/提交点对所有真实拨号生效：有 Registry 时由认证层包裹 meter；
	// 无 Registry（Git/Raw）时直接把 meter 包在底层 Transport 上，保证
	// 未取消的请求在真正发出前触发一次 commit hook（attempts 计数）。
	meter := o.PTransport
	if meter == nil {
		meter = &unified.PTransport{}
	}
	if meter.Base == nil {
		meter.Base = cli.Transport
	}
	if o.Registry != nil {
		privNeg = newNegCache()
		// 3.5.17：P 计量点必须包裹 t.base（底层 Transport 之上、认证重试层之下），
		// 这样 Token 获取/刷新、401 重发、重定向全部计入 P，而 Transport 内部
		// 自动重试不会被多算。没有 RequestScope 的请求（Git/Raw）原样透传。
		// 401 + Bearer 挑战时自动换 token 重发；私有认证在同一处执行
		// 「匿名优先 → 401 后凭据」，不存在第二条认证路径。
		baseCheck := cli.CheckRedirect
		cli = &http.Client{
			Transport: &registryAuthTransport{
				base:         meter,
				tokenRT:      tokenRT,
				tokens:       tokens,
				priv:         o.PrivateAuth,
				neg:          privNeg,
				resolver:     policies,
				now:          time.Now,
				guardGen:     tokenGen,
				transportGen: tokenGen,
			},
			CheckRedirect: func(r *http.Request, via []*http.Request) error {
				if v2auth.IsRegistryRequest(r.Context()) {
					return applyRedirectPolicyWithTrust(r, via, false, policies, trust)
				}
				if baseCheck != nil {
					return baseCheck(r, via)
				}
				return nil
			},
		}
	} else {
		cc := *cli
		cc.Transport = meter
		cli = &cc
	}
	disabledHosts := make(map[string]bool, len(o.DisabledHosts))
	for _, raw := range o.DisabledHosts {
		h, err := registryhost.Check(raw)
		if err != nil || h == "" {
			slog.Warn("忽略非法的 registry.disabled_hosts 项", "host", raw, "error", err)
			continue
		}
		disabledHosts[h] = true
	}
	gw := &Gateway{
		ghMeta:            o.GHMetadata,
		dockerOff:         o.DockerOff,
		ghcrOff:           o.GHCROff,
		disabledHosts:     disabledHosts,
		scopePool:         o.Pool,
		scopeCfg:          o.ScopeConfig,
		unifiedOff:        o.UnifiedOff,
		replica:           strings.ToLower(strings.TrimSpace(o.ReplicaMode)),
		zeroStallHandover: o.ZeroStallBlobHandoverEnabled,
		githubOff:         o.GitHubOff,
		locks:             keymutex.New(),
		st:                st,
		cache:             o.Cache,
		cli:               cli,
		guard:             guard,
		tokenGuard:        tokenGuard,
		raw:               raw.New(o.RawBase),
		ghAd:              ghadapter.New(),
		httpAd:            httpadapter.New(o.MaxBytes),
		gitAd:             gitadapter.New(o.GitTTL),
		regAd:             o.Registry,
		policies:          policies,
		maxSize:           o.MaxBytes,
		cacheMaxBytes:     o.CacheMaxBytes,
		cacheMinFree:      o.CacheMinFreeBytes,
		gc:                gc.New(st, o.Cache),
		now:               time.Now,
		par:               o.Parallel,
		hedge:             o.Hedge,
		race:              o.Race,
		tasks:             newTaskReg(),
		crossRuns:         newCrossRunRing(128), // 18f：运行时状态有界环形缓冲
		degradeAt:         map[int64]time.Time{},
		probeAt:           map[int64]time.Time{},
		requireToken:      o.RequireToken,
		cdn:               o.CDN,
		priv:              o.Private,
		privAuth:          o.PrivateAuth,
		privNeg:           privNeg,
	}
	gw.bufs.New = func() any { b := make([]byte, 64<<10); return &b }
	if n := o.Private.FallbackSem; n > 0 {
		gw.privSem = make(chan struct{}, n)
	}
	gw.logPrivateBudget()
	return gw
}

// logPrivateBudget 启动时把私有分片的最坏内存窗口算一遍。
// 窗口 = 并发文件数 × worker 数 × 段大小；段大小会随文件变大翻倍
// （段数收敛到 256），所以按配置的最大文件算出上界。这里只告警，
// 不拒绝启动——数值是估算，不含读缓冲和 Transport 开销。
func (g *Gateway) logPrivateBudget() {
	if !g.par.Enabled || g.par.Workers <= 0 || g.par.ChunkSize <= 0 {
		return
	}
	nPar := cap(g.privSem)
	if nPar == 0 {
		nPar = 1
	}
	chunk := g.par.ChunkSize
	if g.maxSize > 0 {
		if c := g.maxSize / 256; c > chunk {
			chunk = c
		}
		if c := g.maxSize / 2; c < chunk {
			chunk = c
		}
	}
	if chunk <= 0 {
		return
	}
	worst := int64(nPar) * int64(g.par.Workers) * chunk
	slog.Info("私有分片内存窗口",
		"并发文件", nPar, "worker", g.par.Workers,
		"段大小MB", chunk>>20, "最坏MB", worst>>20)
	if worst > 1<<30 {
		slog.Warn("私有分片最坏窗口超 1 GB，建议降低 parallel.workers 或 private.fallback_sem",
			"最坏MB", worst>>20)
	}
}

// GC 暴露给 API 层做手动清理，保证和淘汰走同一套删除逻辑。
func (g *Gateway) GC() *gc.GC { return g.gc }

// CacheStore 给统计接口算磁盘实际占用。
func (g *Gateway) CacheStore() *cache.Store { return g.cache }

// VerifyFailed 返回进程内「校验不过、因此没落盘」的次数。
// 坏内容不写索引、没记录可查，只能用计数器留痕。
func (g *Gateway) VerifyFailed() int64 {
	if g == nil {
		return 0
	}
	return g.verifyFail.Load()
}

// CacheLimit 是配置里的容量上限，0 表示不限。
func (g *Gateway) CacheLimit() int64 { return g.cacheMaxBytes }

// CacheMinFree 返回磁盘剩余底线（0 = 未设）。
func (g *Gateway) CacheMinFree() int64 { return g.cacheMinFree }

// SetRawTTL 给测试用：把可变资源的重新验证间隔调小。
func (g *Gateway) SetRawTTL(d time.Duration) { g.raw.TTL = d }

// SetGitTTL 调整 info/refs 的缓存时长；0 表示不缓存。
func (g *Gateway) SetGitTTL(d time.Duration) { g.gitAd.TTL = d }

type flight struct {
	done   chan struct{}
	entry  *store.CacheEntry
	notMod bool
	err    error
}

// setSource 标出供的哪台源，便于排查「为什么变慢」。
func setSource(w http.ResponseWriter, plan *adapter.Plan) {
	if plan != nil && plan.Source != "" {
		w.Header().Set("X-ML-Source", plan.Source)
	}
}

// SetScheduler 注入多源调度器；传 nil 表示只用官方源。
func (g *Gateway) SetScheduler(s *scheduler.Scheduler) { g.sched = s }

// Scheduler 供面板读取当前排序。
func (g *Gateway) Scheduler() *scheduler.Scheduler { return g.sched }

// ServeRaw 处理 /raw/<owner>/<repo>/<ref>/<path...>
func (g *Gateway) ServeRaw(w http.ResponseWriter, r *http.Request) {
	if g.githubOff {
		http.Error(w, "404 GitHub 加速未开启", http.StatusNotFound)
		return
	}
	g.withAuth(func(w http.ResponseWriter, r *http.Request) {
		g.serve(w, r, g.raw)
	})(w, r)
}

// ServeGH 处理 release 资产与源码包。自带 Bearer/Basic 认证：
// 客户端是 curl/wget/gh，不会带面板 cookie。
func (g *Gateway) ServeGH(w http.ResponseWriter, r *http.Request) {
	if g.githubOff {
		http.Error(w, "404 GitHub 加速未开启", http.StatusNotFound)
		return
	}
	g.withAuth(func(w http.ResponseWriter, r *http.Request) {
		g.serve(w, r, g.ghAd)
	})(w, r)
}

func (g *Gateway) serve(w http.ResponseWriter, r *http.Request, ad adapter.Adapter) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "405 只支持 GET/HEAD", http.StatusMethodNotAllowed)
		return
	}
	plan, err := ad.Plan(r)
	if err != nil {
		noStore(w.Header())
		http.Error(w, "400 "+err.Error(), http.StatusBadRequest)
		return
	}
	g.enrichReleaseDigest(r.Context(), plan)
	// 带凭据的私有内容一律直通：既不读索引，也不落盘。
	// 用 NoStore 而不是 Cacheable：git info/refs 之类只是不值得按 TTL
	// 缓存，仍需走原来的临时落盘路径。
	if plan.NoStore {
		g.fillStream(w, r, plan)
		return
	}
	prev, err := g.st.CacheGet(plan.CacheKey)
	if err != nil {
		loggw(slog.LevelWarn, "缓存索引读取失败", r.Context(), plan, logging.CacheReadFailed, err)
	}

	if prev != nil {
		fresh := plan.Immutable || g.now().Sub(time.Unix(prev.CreatedAt, 0)) < plan.TTL
		if fresh {
			g.serveCached(w, r, plan, prev, "HIT", true)
			return
		}
		// 磁盘低于底线就别再往里写了，命中的旧条目照常发，新的走直通。
		if g.lowDisk() || r.Header.Get("Range") != "" || r.Method == http.MethodHead {
			g.passThrough(w, r, plan)
			return
		}
		// 大文件（release 包、镜像层）：边下边发，首字节立刻走，
		// 下完照样入库。以前只有超出上限或写盘失败才走这条，
		// 正常 MISS 要等整份落盘，32MB 的包首字节就要 20 秒。
		if plan.Stream {
			g.fillStream(w, r, plan)
			return
		}
		entry, notMod, err := g.fetchOnce(r.Context(), plan, prev)
		switch {
		case err == nil && notMod:
			g.st.CacheRefresh(plan.CacheKey)
			g.serveCached(w, r, plan, prev, "HIT-REVAL", true)
			return
		case err == nil:
			setSource(w, plan)
			g.serveCached(w, r, plan, entry, "MISS", false)
			return
		default:
			// 预算耗尽不是上游故障：503 + no-store，不回退、不冷却源。
			if unified.IsBudgetExhausted(err) {
				unified.WriteBudgetExhausted(w)
				return
			}
			var ue *upstreamError
			if errors.As(err, &ue) && (ue.Code == http.StatusNotFound || ue.Code == http.StatusGone) {
				// 上游说文件没了：不要拿旧缓存糊弄人
				g.st.CacheDelete(plan.CacheKey)
				noStore(w.Header())
				http.Error(w, fmt.Sprintf("%d 上游返回 %d", http.StatusNotFound, ue.Code), http.StatusNotFound)
				return
			}
			// 超过缓存上限就边下边发、不缓存：大文件最需要加速，
			// 早期直接 502 等于把 release 包全推回源站。
			var tl *tooLargeError
			if errors.As(err, &tl) {
				g.fillStream(w, r, plan)
				return
			}
			// 本地写不进去（盘满、权限）：别 502，直接边下边发。
			var le *localError
			if errors.As(err, &le) {
				loggw(slog.LevelWarn, "本地写入失败，转透传", r.Context(), plan, logging.CacheCommitFailed, err)
				g.fillStream(w, r, plan)
				return
			}
			// 其余错误（超时、5xx、连不上）先给缓存里的旧版本，标 STALE
			loggw(slog.LevelWarn, "回源失败，使用旧缓存", r.Context(), plan, codeFor(err), err)
			g.serveCached(w, r, plan, prev, "STALE", true)
			return
		}
	}

	if g.lowDisk() || r.Header.Get("Range") != "" || r.Method == http.MethodHead {
		g.passThrough(w, r, plan)
		return
	}

	// 首次未命中也要边下边发：release 资产十几 MB，
	// 等整份落盘再回包，首字节就等于下载全长。
	if plan.Stream {
		g.fillStream(w, r, plan)
		return
	}
	entry, _, err := g.fetchOnce(r.Context(), plan, nil)
	if err != nil {
		if unified.IsBudgetExhausted(err) {
			unified.WriteBudgetExhausted(w)
			return
		}
		var tl *tooLargeError
		if errors.As(err, &tl) {
			g.fillStream(w, r, plan)
			return
		}
		var le *localError
		if errors.As(err, &le) {
			loggw(slog.LevelWarn, "本地写入失败，转透传", r.Context(), plan, logging.CacheCommitFailed, err)
			g.fillStream(w, r, plan)
			return
		}
		code := statusFor(err)
		loggw(slog.LevelWarn, "回源失败", r.Context(), plan, codeFor(err), err)
		noStore(w.Header())
		markPolicyMissing(w, err)
		setRetryAfter(w, err)
		http.Error(w, fmt.Sprintf("%d %v", code, err), code)
		return
	}
	setSource(w, plan)
	g.serveCached(w, r, plan, entry, "MISS", false)
}

// FSFree 返回缓存盘的剩余字节，供 /readyz 判断是否还写得下。
func (g *Gateway) FSFree() (int64, error) {
	if g.cache == nil {
		return 0, nil
	}
	return g.cache.FSFree()
}

// CacheRoot 返回缓存目录，供 /readyz 做目录级检查。
func (g *Gateway) CacheRoot() string {
	if g.cache == nil {
		return ""
	}
	return g.cache.Root()
}

// freshFor 按 plan 的 TTL 判断条目是否还新鲜（/gh/ /raw/ 用）。
func (g *Gateway) freshFor(e *store.CacheEntry, plan *adapter.Plan) bool {
	if e == nil {
		return false
	}
	return plan.Immutable || g.now().Sub(time.Unix(e.CreatedAt, 0)) < plan.TTL
}

// fetchOnce 保证同一缓存键同时只有一次回源，其余请求等结果。
// 3.5.16 起合并键是 FlightKey（CacheKey + 执行策略）：竞速执行态与非竞速
// 执行态不能并进同一个 Flight，否则 HEAD 会蹭到竞速结果、GET 会被 HEAD 拖成
// 顺序执行。FlightPolicy 为空时它就是 plan.CacheKey，行为与基线一致。
func (g *Gateway) fetchOnce(ctx context.Context, plan *adapter.Plan, prev *store.CacheEntry) (*store.CacheEntry, bool, error) {
	key := flightKeyFor(plan)
	v, loaded := g.flights.LoadOrStore(key, &flight{done: make(chan struct{})})
	f := v.(*flight)
	if loaded {
		select {
		case <-f.done:
			return f.entry, f.notMod, f.err
		case <-ctx.Done():
			return nil, false, ctx.Err()
		}
	}
	f.entry, f.notMod, f.err = g.fetch(ctx, plan, prev)
	close(f.done)
	g.flights.Delete(key)
	return f.entry, f.notMod, f.err
}

type fetchTarget struct {
	u      *url.URL
	c      *scheduler.Candidate
	fb     bool   // 属于备用站点（plan.Fallbacks）
	fbHost string // 备用站点的逻辑站点（ghcr.io），不是加速源 host
}

// sourceIDFor 返回这次请求的候选源身份；官方直连是 0。
func sourceIDFor(t fetchTarget) int64 {
	if t.c != nil {
		return t.c.ID
	}
	return 0
}

// logicalHostFor 返回这次上游请求的逻辑仓库 Host。
// Fallback（裸名转 ghcr）必须用 fbHost，不能用原 plan 的 Docker Hub Host。
func logicalHostFor(t fetchTarget, plan *adapter.Plan) string {
	if t.fbHost != "" {
		return t.fbHost
	}
	if plan != nil {
		return plan.LogicalHost
	}
	return ""
}

var defaultGatewayPolicy v2auth.PolicyResolver = v2auth.OfficialPolicy{}

func (g *Gateway) policyResolver() v2auth.PolicyResolver {
	if g != nil && g.policies != nil {
		return g.policies
	}
	return defaultGatewayPolicy
}

// isBlobPlan 只把 Registry blob 请求标记为 CDN 可重定向；Manifest 仍走
// Registry。C2 起 applyRedirectPolicy 不再消费该布尔参数；本函数仅由
// 旧测试夹具引用，不是生产重定向分类入口。
func isBlobPlan(plan *adapter.Plan) bool {
	return plan != nil && plan.Registry && plan.ResourceKind == adapter.ResourceBlob
}

// applyRedirectPolicy 是 Registry 重定向的唯一裁决入口。
//
// 生产不再按「首跳是否 blob」预置 CDN：每一跳都按当前请求的
// PolicySnapshot 与目标 Origin 分类。官方直连（sourceID=0）跨 Origin
// 跳转按 CDN 语义处置并标记 no-reauth；候选源只允许同 Origin 跳转，
// 目标必须命中当前 Endpoint 快照，跨 Origin 一律失败关闭。
// applyRedirectPolicy 是兼容入口：未注入信任表时使用生产默认表
// （3.5.31 起含 2 条已批准官方 CDN；未列 Host fail closed）。
func applyRedirectPolicy(r *http.Request, via []*http.Request, b bool, resolver v2auth.PolicyResolver) error {
	return applyRedirectPolicyWithTrust(r, via, b, resolver, nil)
}

func applyRedirectPolicyWithTrust(r *http.Request, via []*http.Request, _ bool, resolver v2auth.PolicyResolver, trust *redirecttrust.Table) error {
	if err := safehttp.CheckOuterHopLimit(via); err != nil {
		return err
	}
	if trust == nil {
		trust = redirecttrust.Default()
	}
	if r == nil || len(via) == 0 {
		return errors.New("重定向缺少上一跳")
	}
	if len(via) > 5 {
		return fmt.Errorf("%w: Registry 重定向超过 5 跳", v2auth.ErrPolicyMissing)
	}
	p, ok := v2auth.PolicyFromContext(r.Context())
	if !ok {
		// B/C 跳没有可继承的认证策略；后续 CDN 跳仍必须按无认证语义继续，
		// 否则标准 CDN 多跳会在第二跳被误判为策略缺失。
		st, has := v2auth.RedirectChainStateFromContext(r.Context())
		if !has || (st.Class() != v2auth.RedirectTargetCDN && st.Class() != v2auth.RedirectTargetExternal) {
			return v2auth.ErrPolicyMissing
		}
		p = v2auth.PolicySnapshot{}
	}
	rid := v2auth.RegistryRequestIdentityFromContext(r.Context())
	from := via[len(via)-1].URL
	fromEP, err := endpoint.FromURL(from)
	if err != nil {
		return fmt.Errorf("%w: 重定向来源无效: %v", v2auth.ErrPolicyMissing, err)
	}
	toEP, err := endpoint.FromURL(r.URL)
	if err != nil {
		return fmt.Errorf("%w: 重定向目标无效: %v", v2auth.ErrPolicyMissing, err)
	}
	sameOrigin := fromEP.Equal(toEP)

	if p.SourceID == 0 {
		if !rid.Valid() || rid.SourceID() != 0 {
			return fmt.Errorf("%w: 官方重定向缺少权威身份", v2auth.ErrPolicyMissing)
		}
		target, cerr := classifyOfficialRedirect(r.Context(), rid, toEP, trust)
		if cerr != nil {
			var deny *redirecttrust.DenyError
			if errors.As(cerr, &deny) {
				slog.WarnContext(r.Context(), "官方跨 Origin CDN allowlist 拒绝",
					"request_id", logging.RequestID(r.Context()),
					"source_registry", rid.LogicalHost(),
					"source_id", rid.SourceID(),
					"current_origin", fromEP.Origin(),
					"candidate_origin", toEP.Origin(),
					"deny_reason", string(deny.Reason),
					"host", deny.TargetHost,
					"matched_rule", "allowlist.official.cdn",
				)
			}
			return cerr
		}
		switch target.Class {
		case v2auth.RedirectTargetOfficial:
			d, derr := v2auth.RedirectPolicy(v2auth.RedirectRegistry, r.Method, from, r.URL, len(via))
			if derr != nil {
				return derr
			}
			// B→O 等跨 Origin 回到官方 Origin 时，同样按 RedirectPolicy 的
			// 决策清除敏感头，避免沿重定向链把最初的请求头重新带回目标。
			if d.StripAuth {
				r.Header.Del("Authorization")
			}
			if !sameOrigin {
				r.Header.Del("Cookie")
			}
			return bindRedirectTarget(r, len(via), target)
		case v2auth.RedirectTargetCDN:
			d, derr := v2auth.RedirectPolicy(v2auth.RedirectCDN, r.Method, from, r.URL, len(via))
			if derr != nil {
				return derr
			}
			if d.StripAuth {
				r.Header.Del("Authorization")
			}
			r.Header.Del("Cookie")
			slog.InfoContext(r.Context(), "官方跨 Origin 按 CDN allowlist 放行",
				"request_id", logging.RequestID(r.Context()),
				"source_registry", rid.LogicalHost(),
				"source_id", rid.SourceID(),
				"current_origin", fromEP.Origin(),
				"candidate_origin", toEP.Origin(),
				"matched_rule", "allowlist.official.cdn",
				"host_pattern", target.TrustPattern,
				"basis", string(v2auth.RedirectBasisCDNAllowlist),
			)
			return bindRedirectTarget(r, len(via), target)
		default:
			return fmt.Errorf("%w: 官方重定向目标分类非法: %s", v2auth.ErrPolicyMissing, target.Class)
		}
	}

	// 候选源：跨 Origin 维持 GW-02 拒绝；分类只用于可审计观测。
	if !sameOrigin {
		metrics.AuthPolicyMissingReason("candidate_cross_origin")
		metrics.AuthCrossOriginDenied()
		targetClass := "unavailable"
		targetID := int64(0)
		if classifier, ok := resolver.(endpointOriginClassifier); ok {
			if m, cerr := classifier.ClassifyEndpointOrigin(r.Context(), rid.SourceID(), toEP.Origin()); cerr == nil {
				targetClass = m.State.String()
				targetID = m.EndpointID
			}
		}
		attrs := []any{
			"request_id", logging.RequestID(r.Context()),
			"source_registry", rid.LogicalHost(),
			"source_id", rid.SourceID(),
			"current_origin", fromEP.Origin(),
			"candidate_origin", toEP.Origin(),
			"deny_reason", "candidate_cross_origin",
			"matched_rule", "GW-02.candidate_cross_origin_deny",
			"target_class", targetClass,
		}
		if targetID > 0 {
			attrs = append(attrs, "target_endpoint_id", targetID)
		}
		slog.WarnContext(r.Context(), "候选源跨 Origin 重定向拒绝", attrs...)
		return fmt.Errorf("%w: 候选源跨 Origin 重定向未授权: %s -> %s", v2auth.ErrPolicyMissing, fromEP.Origin(), toEP.Origin())
	}

	target, cerr := classifyCandidateRedirect(r.Context(), rid, p, r.URL, resolver)
	if cerr != nil {
		return cerr
	}
	if err := sameEndpointPolicy(p, target.Snapshot); err != nil {
		return err
	}
	if _, derr := v2auth.RedirectPolicy(v2auth.RedirectRegistry, r.Method, from, r.URL, len(via)); derr != nil {
		return derr
	}
	return bindRedirectTarget(r, len(via), target)
}

// recheckRedirectPolicy 是 C1 之前的旧测试夹具读取路径，生产 applyRedirectPolicy
// 已改为按跳分类并写回 RedirectHopState，不会再调用本函数。保留仅为兼容旧测试；
// 其中 p.SourceID==0 的 Node 级 Resolve 分支不是 C2 生产回退路径，禁止在
// 新代码中复用。
func recheckRedirectPolicy(ctx context.Context, resolver v2auth.PolicyResolver, from, to *url.URL) error {
	if from == nil || to == nil {
		return v2auth.ErrPolicyMissing
	}
	p, ok := v2auth.PolicyFromContext(ctx)
	if !ok {
		return v2auth.ErrPolicyMissing
	}
	if resolver == nil {
		return v2auth.ErrPolicyMissing
	}
	fromEP, err := endpoint.FromURL(from)
	if err != nil {
		return fmt.Errorf("%w: 重定向来源无效: %v", v2auth.ErrPolicyMissing, err)
	}
	toEP, err := endpoint.FromURL(to)
	if err != nil {
		return fmt.Errorf("%w: 重定向目标无效: %v", v2auth.ErrPolicyMissing, err)
	}
	if p.SourceID > 0 {
		tr, ok := resolver.(v2auth.TargetPolicyResolver)
		if !ok {
			metrics.AuthPolicyMissingReason("resolver_unsupported")
			return fmt.Errorf("%w: 解析器不支持 Endpoint 授权", v2auth.ErrPolicyMissing)
		}
		np, terr := tr.ResolveTarget(ctx, p.SourceID, p.LogicalHost, to)
		if terr != nil {
			return terr
		}
		if np.EndpointID != p.EndpointID || np.EndpointGen != p.EndpointGen ||
			np.CredGen != p.CredGen || np.CredGenKnown != p.CredGenKnown ||
			np.PolicyGen != p.PolicyGen || np.AllowPlainHTTP != p.AllowPlainHTTP ||
			np.SourceOrigin.Origin() != p.SourceOrigin.Origin() {
			return fmt.Errorf("%w: 重定向目标 Endpoint 快照发生变化", v2auth.ErrPolicyMissing)
		}
		return nil
	}
	np, err := resolver.Resolve(ctx, p.SourceID, toEP.Host())
	if err != nil {
		return err
	}
	if np.SourceID != p.SourceID || np.CredGen != p.CredGen || np.CredGenKnown != p.CredGenKnown {
		return fmt.Errorf("%w: 重定向目标策略发生变化", v2auth.ErrPolicyMissing)
	}
	if fromEP.Host() == toEP.Host() {
		if np.Official != p.Official || !strings.EqualFold(np.LogicalHost, p.LogicalHost) {
			return fmt.Errorf("%w: 重定向目标策略发生变化", v2auth.ErrPolicyMissing)
		}
	}
	return nil
}

// withRegistryPolicy 在请求 context 写入唯一一份认证身份。
//
// Registry plan 必须显式带 LogicalHost；缺失时在发请求前失败关闭，
// 不能靠路由标记兜底成 503。Git/Private/Raw 不写。
// 解析失败必须 fail closed，不能退回按 Host 查表。
func (g *Gateway) withRegistryPolicy(ctx context.Context, plan *adapter.Plan, sourceID int64, logicalHost, identityHost string, target *url.URL) (context.Context, error) {
	if plan == nil {
		return ctx, nil
	}
	// Non-Registry traffic receives only an egress policy, never a Registry
	// identity/auth marker. Endpoint failures remain fail-closed in dedicated mode.
	host := logicalHost
	if host == "" {
		if plan.Registry {
			metrics.AuthPolicyMissingReason("policy_host_missing")
			return nil, fmt.Errorf("%w: registry plan 缺少显式 policyHost", v2auth.ErrPolicyMissing)
		}
		return ctx, nil
	}
	if plan.Registry && identityHost == "" {
		metrics.AuthPolicyMissingReason("identity_host_missing")
		return nil, fmt.Errorf("%w: registry plan 缺少显式 identityHost", v2auth.ErrPolicyMissing)
	}
	idHost := identityHost
	if idHost == "" {
		idHost = host
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var p v2auth.PolicySnapshot
	var err error
	if sourceID == 0 {
		// 官方直连：没有 Endpoint，按 Proxy-Host 解析官方 Realm。
		p, err = g.policyResolver().Resolve(ctx, sourceID, host)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, err
			}
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			metrics.AuthPolicyMissingReason("resolver_error")
			return nil, fmt.Errorf("%w: %v", v2auth.ErrPolicyMissing, err)
		}
		p.LogicalHost = host
		if target != nil {
			if tr, ok := g.policyResolver().(v2auth.TargetPolicyResolver); ok {
				if ctxErr := ctx.Err(); ctxErr != nil {
					return nil, ctxErr
				}
				tp, terr := tr.ResolveTarget(ctx, sourceID, host, target)
				if terr != nil {
					if errors.Is(terr, context.Canceled) || errors.Is(terr, context.DeadlineExceeded) {
						return nil, terr
					}
					if ctxErr := ctx.Err(); ctxErr != nil {
						return nil, ctxErr
					}
					metrics.AuthPolicyMissingReason("target_resolver_error")
					return nil, fmt.Errorf("%w: %v", v2auth.ErrPolicyMissing, terr)
				}
				p = tp
				p.LogicalHost = host
			}
		}
	} else {
		// 候选源：授权只能来自本次实际回源 target（Endpoint 快照）。
		// target 缺失或解析器无 Endpoint 能力时一律失败关闭，绝不回退
		// Node 摘要或 sources.base_url。
		if target == nil {
			metrics.AuthPolicyMissingReason("target_missing")
			return nil, fmt.Errorf("%w: policy_endpoint_resolution_required: source_id=%d host=%s 缺少回源 target", v2auth.ErrPolicyMissing, sourceID, host)
		}
		tr, ok := g.policyResolver().(v2auth.TargetPolicyResolver)
		if !ok {
			metrics.AuthPolicyMissingReason("resolver_unsupported")
			return nil, fmt.Errorf("%w: policy_endpoint_resolution_required: 解析器不支持 Endpoint 授权", v2auth.ErrPolicyMissing)
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		tp, terr := tr.ResolveTarget(ctx, sourceID, host, target)
		if terr != nil {
			if errors.Is(terr, context.Canceled) || errors.Is(terr, context.DeadlineExceeded) {
				return nil, terr
			}
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			metrics.AuthPolicyMissingReason("target_resolver_error")
			return nil, fmt.Errorf("%w: %v", v2auth.ErrPolicyMissing, terr)
		}
		p = tp
		p.LogicalHost = host
	}
	if p.Scheme == "" {
		// 逻辑 RegistryEndpoint 默认 HTTPS；不能回填 SourceEndpoint 的 http。
		p.Scheme = "https"
	}
	// HTTP 明文只能由持久化授权承载：候选 Endpoint 必须 allow_plain_http=1
	// 且完整 Origin 与本次实际回源 target 一致才放行，默认拒绝。官方直连
	// 没有 Endpoint，不在此列。
	if target != nil && sourceID > 0 {
		if se, serr := endpoint.FromURL(target); serr == nil && se.Scheme() == endpoint.HTTP {
			if !p.AllowPlainHTTP || p.SourceOrigin.IsZero() || !se.Equal(p.SourceOrigin) {
				metrics.AuthPolicyMissingReason("plain_http_denied")
				return nil, fmt.Errorf("%w: target=%s 未获得 Endpoint 明文授权", v2auth.ErrPolicyMissing, se.Origin())
			}
		}
	}
	// 身份只能在这里构造：sourceID=0 是官方直连，>0 是候选源。
	// 两者用不同构造函数，普通调用方无法字面量造出 Official。
	var id v2auth.Identity
	var officialOrigin string
	if sourceID == 0 {
		// 官方 Origin 只能来自 plan.LogicalUpstream；禁止从会被供数镜像
		// 改写的 plan.Upstream、逐跳 target 或请求头回退。
		if plan.LogicalUpstream == nil {
			metrics.AuthPolicyMissingReason("official_origin_missing")
			return nil, fmt.Errorf("%w: 官方身份缺少 Origin: plan.LogicalUpstream 为空", v2auth.ErrPolicyMissing)
		}
		ep, oerr := endpoint.FromURL(plan.LogicalUpstream)
		if oerr != nil {
			metrics.AuthPolicyMissingReason("official_origin_invalid")
			return nil, fmt.Errorf("%w: 官方身份 Origin 非法: %v", v2auth.ErrPolicyMissing, oerr)
		}
		policyKey, pErr := v2auth.CredentialHostKey(p.CredentialTargetHost)
		hostKey, hErr := v2auth.CredentialHostKey(host)
		sameHost := pErr == nil && hErr == nil && policyKey != "" && policyKey == hostKey
		if !sameHost {
			metrics.AuthPolicyMissingReason("credential_host_mismatch")
			return nil, fmt.Errorf("%w: 官方凭据目标 %q 与 policyHost %q 不一致", v2auth.ErrPolicyMissing, p.CredentialTargetHost, host)
		}
		id, err = v2auth.NewOfficialIdentity(idHost, ep.Origin())
		officialOrigin = ep.Origin()
	} else {
		// 候选身份只能使用逐跳 policyHost；identityHost 仅用于 Claim/日志。
		id, err = v2auth.NewCandidateIdentity(sourceID, host)
	}
	if err != nil {
		metrics.AuthPolicyMissingReason("identity_invalid")
		return nil, fmt.Errorf("%w: %v", v2auth.ErrPolicyMissing, err)
	}
	rid, err := v2auth.NewRegistryRequestIdentity(sourceID, idHost, officialOrigin)
	if err != nil {
		metrics.AuthPolicyMissingReason("identity_invalid")
		return nil, fmt.Errorf("%w: %v", v2auth.ErrPolicyMissing, err)
	}
	ctx = v2auth.WithRegistry(ctx)
	ctx = v2auth.WithPolicy(ctx, p)
	ctx = v2auth.WithIdentity(ctx, id)
	ctx = v2auth.WithRegistryRequestIdentity(ctx, rid)
	if sourceID == 0 {
		ctx = v2auth.WithInitialOfficialSnapshot(ctx, p)
	}
	hop := v2auth.NewRedirectHopState(v2auth.RedirectStageInitial, 0, v2auth.RedirectTargetUnknown).
		WithPolicy(p).
		WithSnapshot(p)
	return v2auth.WithRedirectHopState(ctx, hop), nil
}

// targets 决定回源顺序。prev != nil（TTL 到期重验证）只回官方源：
// 镜像可能把旧内容当「没变」，让它验证等于固化过期数据。
// newRequestScope 为 /v2/ Manifest/Blob 请求创建统一 RequestScope 并挂到
// Context。返回的 done 必须 defer 调用：它关闭 Scope 并归还 G 名额，
// 不等待在途 Attempt（Body 关闭由各执行路径负责）。
func (g *Gateway) newRequestScope(r *http.Request) (*http.Request, func(), error) {
	if g.unifiedOff {
		// 全局回退态：整条请求都不进统一框架，避免新旧混用（T62）。
		return r, nil, nil
	}
	sc, err := unified.NewScope(r.Context(), g.scopeCfg, g.scopePool)
	if err != nil {
		return r, nil, err
	}
	ctx := unified.WithScope(r.Context(), sc)
	return r.WithContext(ctx), func() { sc.Close() }, nil
}

func (g *Gateway) refillTargets(plan *adapter.Plan, prev *store.CacheEntry, existing []fetchTarget, seen map[int64]bool, round int) []fetchTarget {
	if g == nil || g.sched == nil || !g.sched.Enabled() {
		return existing
	}
	base := plan.Upstream
	if plan.LogicalUpstream != nil {
		base = plan.LogicalUpstream
	}
	width := g.sched.MaxCandidates() * (round + 1)
	if width > g.sched.MaxCandidates()*(scheduler.MaxRefill+1) {
		width = g.sched.MaxCandidates() * (scheduler.MaxRefill + 1)
	}
	cands := g.sched.CandidatesN(plan.Sched(), width)
	// 新候选必须插在官方/备用目标之前：官方目标一旦被处理就会返回，
	// 追加到链尾等于永远补不到（L2-1）。
	insert := len(existing)
	for idx, tg := range existing {
		if tg.c == nil {
			insert = idx
			break
		}
	}
	head := append([]fetchTarget{}, existing[:insert]...)
	tail := existing[insert:]
	for _, c := range cands {
		if seen[c.ID] {
			continue
		}
		cc := c
		u, ok := g.sched.Rewrite(plan.Sched(), base, cc)
		if !ok || strings.EqualFold(u.Host, base.Host) {
			continue
		}
		seen[cc.ID] = true
		head = append(head, fetchTarget{u: u, c: &cc})
	}
	return append(head, tail...)
}

func (g *Gateway) targets(plan *adapter.Plan, prev *store.CacheEntry) []fetchTarget {
	out := []fetchTarget{{u: plan.Upstream}}
	base := plan.Upstream
	if plan.LogicalUpstream != nil {
		// 流式路径已经把 Upstream 改写成本次供数的源；重新推导候选必须从
		// 官方地址出发，否则 Rewrite 会把镜像站当成官方站再改写一次。
		base = plan.LogicalUpstream
	}
	fbs := g.fallbackTargets(plan, prev)
	if prev != nil || plan.OfficialOnly || !g.sched.Enabled() {
		return append(out, fbs...)
	}
	cands := g.sched.Candidates(plan.Sched())
	metrics.SourceCandidates(len(cands))
	metrics.SourceCandidatesByMode(plan.Sched(), "normal", len(cands)) // 3.5.39 F07
	if len(cands) == 0 {
		loggw(slog.LevelDebug, "目标组装：候选 0 个", context.Background(), plan, "", nil)
	}
	var head []fetchTarget
	for _, c := range cands {
		cc := c
		u, ok := g.sched.Rewrite(plan.Sched(), base, cc)
		if !ok || strings.EqualFold(u.Host, base.Host) {
			th := ""
			if u != nil {
				th = u.Host
			}
			loggw(slog.LevelDebug, "目标组装：跳过候选", context.Background(), plan, "", nil,
				"cand", c.Name, "rewrite_ok", ok, "target_host", th, "upstream_host", plan.Upstream.Host)
			continue
		}
		head = append(head, fetchTarget{u: u, c: &cc})
	}
	if len(head) == 0 {
		loggw(slog.LevelDebug, "目标组装：候选全部未进链", context.Background(), plan, "", nil, "cands", len(cands))
	}
	return append(append(head, out...), fbs...)
}

// parallelTargets 给分片并行凑源：普通回退链 3 台就够，
// 分片越多越吃带宽，按 Worker 数取源（最多 8 台），不把
// max_candidates 当成取数上限。
func (g *Gateway) parallelTargets(plan *adapter.Plan) []fetchTarget {
	return g.parallelTargetsN(plan, 0)
}

// parallelTargetsN 与 parallelTargets 相同，但 want>0 时可多要几台候选：
// 中途接入时单流已经慢，多探几台才有机会凑到两台能分片的源。
func (g *Gateway) parallelTargetsN(plan *adapter.Plan, want int) []fetchTarget {
	out := []fetchTarget{{u: plan.Upstream}}
	base := plan.Upstream
	if plan.LogicalUpstream != nil {
		base = plan.LogicalUpstream
	}
	fbs := g.fallbackTargets(plan, nil)
	if plan.OfficialOnly || !g.sched.Enabled() {
		return append(out, fbs...)
	}
	n := g.par.Workers
	if want > 0 {
		n = want
	}
	if n < 4 {
		n = 4
	}
	if n > 24 {
		n = 24
	}
	var head []fetchTarget
	cands := g.sched.CandidatesN(plan.Sched(), n)
	metrics.SourceCandidates(len(cands))
	metrics.SourceCandidatesByMode(plan.Sched(), "parallel", len(cands)) // 3.5.39 F07
	for _, c := range cands {
		cc := c
		u, ok := g.sched.Rewrite(plan.Sched(), base, cc)
		if !ok || strings.EqualFold(u.Host, base.Host) {
			continue
		}
		head = append(head, fetchTarget{u: u, c: &cc})
	}
	return append(append(head, out...), fbs...)
}

// fallbackTargets 把 plan 声明的备用站点排成 target（加速源在前、官方殿后）。
// prev != nil 时只回官方，别让镜像替我们「验证」旧内容。
func (g *Gateway) fallbackTargets(plan *adapter.Plan, prev *store.CacheEntry) []fetchTarget {
	var res []fetchTarget
	for _, fb := range plan.Fallbacks {
		if prev == nil && !plan.OfficialOnly && g.sched != nil && g.sched.Enabled() {
			for _, c := range g.sched.Candidates(fb.Kind) {
				cc := c
				u, ok := g.sched.Rewrite(fb.Kind, fb.URL, cc)
				if !ok || strings.EqualFold(u.Host, fb.URL.Host) {
					continue
				}
				res = append(res, fetchTarget{u: u, c: &cc, fb: true, fbHost: fb.URL.Host})
			}
		}
		res = append(res, fetchTarget{u: fb.URL, fb: true, fbHost: fb.URL.Host})
	}
	return res
}

// fetch 试到哪台源能给出文件为止，客户端看到的是整条链的结论。
// 404/410 记 Miss 不罚源，401/403 换源也不罚，其余才算源故障。
func (g *Gateway) fetch(ctx context.Context, plan *adapter.Plan, prev *store.CacheEntry) (*store.CacheEntry, bool, error) {
	if plan.Upstream == nil || plan.Upstream.Host == "" {
		return nil, false, adapter.ErrNoTarget
	}
	targets := g.targets(plan, prev)
	// 裸格式（Docker Hub 名 + ghcr 备用站点）：两条链并行探，谁先给出
	// 文件用谁。串行要等 Docker Hub 那串 401 走完（实测 10 秒以上），
	// 而镜像真在 ghcr 时 ghcr 那条一秒内就有结果。
	if prev == nil && len(plan.Fallbacks) > 0 {
		var main, fb []fetchTarget
		for _, t := range targets {
			if t.fb {
				fb = append(fb, t)
			} else {
				main = append(main, t)
			}
		}
		if len(main) > 0 && len(fb) > 0 {
			return g.fetchRace(ctx, plan, main, fb)
		}
	}
	return g.fetchSeq(ctx, plan, prev, targets, relaySequential)
}

// fetchRace 让两条源链并行探同一份内容，谁先成功用谁，另一条立刻取消。
// 只在裸格式自动识别站点时用：普通请求没有第二条链可并行。
func (g *Gateway) fetchRace(ctx context.Context, plan *adapter.Plan, main, fb []fetchTarget) (*store.CacheEntry, bool, error) {
	type result struct {
		e      *store.CacheEntry
		notMod bool
		source string
		err    error
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ch := make(chan result, 2)
	// 两条链并行下载，但只有一条能提交缓存：令牌由先完成者拿走，
	// 另一条内容照常返回、只是不写索引，避免后完成的把缓存覆盖成
	// 另一份 manifest。
	var claimed atomic.Bool
	claim := func() bool { return claimed.CompareAndSwap(false, true) }
	run := func(ts []fetchTarget, fallback bool) {
		// 每条链用独立副本：回源过程会改写 Source 和提交令牌。
		pc := *plan
		pc.Claim = claim
		// 链级 Hedge 语义：备用链不再叠加内部对冲（防四路并发），
		// 也不参与 Registry 竞速（竞速是同一 Host 内的事，备用链换了 Host）。
		pc.FallbackChain = fallback
		if fallback {
			pc.RaceReady = false
		}
		// 3.5.17：main 与 fb 各绑一条链。跨链同 Identity 由 Claim 仲裁，
		// 不同 Identity（裸名 Docker Hub vs GHCR）互不影响。
		kind := unified.ChainMain
		if fallback {
			kind = unified.ChainFallback
		}
		lctx := withUnifiedChain(ctx, kind)
		e, notMod, err := g.fetchSeq(lctx, &pc, nil, ts, relayLegacy)
		ch <- result{e, notMod, pc.Source, err}
	}
	go run(main, false)
	go run(fb, true)
	var last result
	for i := 0; i < 2; i++ {
		r := <-ch
		if r.err == nil {
			cancel() // 另一条不用再试了
			plan.Source = r.source
			return r.e, r.notMod, nil
		}
		if errors.Is(r.err, errRaceLost) {
			continue // 这条只是没抢到提交权，等另一条链的结果
		}
		last = r
	}
	if last.err == nil {
		last.err = errRaceLost
	}
	return nil, false, last.err
}

// settleAction 表示一次上游尝试之后该做什么。
type settleAction int

// relayMode 控制 settleTarget 采用哪套接力判定。
// 冷 fetchRace 走 relayLegacy 保持原行为；显式顺序链走 relaySequential，
// 只接力 §1 定义的局部错误集合（redirect sentinel 先于一般 policy missing）。
type relayMode int

const (
	relaySequential relayMode = iota
	relayLegacy
)

const (
	settleNext  settleAction = iota // 换下一个源
	settleDone                      // 已经拿到文件
	settleAbort                     // 直接把这个错误交回调用方
)

// errHedgeCanceled 标记「被对冲主动掐掉」的请求。
// 它不是源站故障：不记健康分、不冷却、不进 AIMD。
var errHedgeCanceled = errors.New("upstream canceled by hedge")

// errRaceLost 表示并行竞速里另一条链先拿到提交权：内容本身可用，
// 但不能写缓存，也不能算作源站失败。
var errRaceLost = errors.New("race lost: cache already committed")

// errProbeBusy 表示该源的半开探测资格已被另一路派发占用（L1-F1）。
var errProbeBusy = errors.New("half-open probe already in flight")

// errNotCacheable 是保存路径的兜底：走到这里说明入口分流漏了，
// 绝不能把内容写进公共缓存。
var errNotCacheable = errors.New("plan is not cacheable")

// probeAcquireHook 仅用于测试注入“取消早于 ReserveProbe”的屏障；nil 时零开销、零行为变化。
var probeAcquireHook func()

// hedgeRes 是一路对冲请求的结果。
type hedgeRes struct {
	up    *upstream
	idx   int
	start time.Time
	err   error
}

// settleTarget 处理一次上游尝试的结果：记账，并决定结束、换源还是放弃。
func (g *Gateway) settleTarget(ctx context.Context, plan *adapter.Plan, t fetchTarget, start time.Time, e *store.CacheEntry, notMod bool, code int, err error, mode relayMode) (settleAction, *store.CacheEntry, bool, error) {
	if errors.Is(err, errProbeBusy) {
		// 半开探测已被另一路派发占用：本路不拨号、不记源账，直接换下一个候选。
		return settleNext, nil, false, err
	}
	if IsLocalEgressError(err) {
		g.reportSourceError(plan.Sched(), t, err, time.Since(start), scheduler.Hint{Stage: "fetch"})
		return settleAbort, nil, false, err
	}
	if errors.Is(err, errHedgeCanceled) {
		// 主动取消是中性事件，不能当成源站失败。
		if g.sched != nil && t.c != nil {
			g.sched.ReleaseProbe(plan.Sched(), t.c)
		}
		return settleNext, nil, false, err
	}
	if errors.Is(err, errRaceLost) {
		// 竞速输家：另一条链已经提交了同一份内容，本链直接收工。
		if g.sched != nil && t.c != nil {
			g.sched.ReleaseProbe(plan.Sched(), t.c)
		}
		return settleAbort, nil, false, err
	}
	if errors.Is(err, errUnifiedSuppressed) {
		// 同 Identity 已被另一条链占住：本链不发送，也不罚任何源。
		if g.sched != nil && t.c != nil {
			g.sched.ReleaseProbe(plan.Sched(), t.c)
		}
		return settleAbort, nil, false, err
	}
	if unified.IsBudgetExhausted(err) {
		// 预算是本服务自己的终止条件：不是源故障，不记失败、不进冷却，
		// 也不能让 AIMD 把它当丢包。请求由上层回 503。
		if g.sched != nil && t.c != nil {
			g.sched.ReleaseProbe(plan.Sched(), t.c)
		}
		return settleAbort, nil, false, err
	}
	if err == nil {
		if t.c != nil {
			// 成功也要记状态码：429 率的分母要含真实响应，
			// 不记 200 的话分母里只剩失败请求。
			g.sched.Report(plan.Sched(), *t.c, true, time.Since(start), scheduler.Hint{Code: code, Mode: "single", Stage: "fetch"})
			if e != nil {
				// 吞吐样本只喂给带宽控制器，不写库：一次回源一条记录就够了。
				g.sched.Observe(t.c.ID, e.Size, time.Since(start), true, code)
				metrics.SourceBytes(t.c.ID, plan.Kind, e.Size)
			}
			plan.Source = t.c.Name
		}
		return settleDone, e, notMod, nil
	}
	// 超上限是策略判断不是源的问题：记失败会误伤冷却，
	// 换源也一样超限，直接交给流式链路。
	var tl *tooLargeError
	if errors.As(err, &tl) {
		if g.sched != nil && t.c != nil {
			g.sched.ReleaseProbe(plan.Sched(), t.c)
		}
		return settleAbort, nil, false, err
	}
	// 404/410 是缺文件不是源坏了：按故障处理会误伤冷却，记 Miss 后继续换源。
	// Miss 是中性结果：留事件，但不建粘性、不进冷却、不进 429 率分母。
	var ue *upstreamError
	if errors.As(err, &ue) && isMiss(ue.Code) {
		if t.c != nil {
			g.sched.ReportOutcome(plan.Sched(), *t.c, scheduler.OutcomeMiss, time.Since(start), scheduler.Hint{Code: ue.Code, Mode: "single", Stage: "fetch"})
		}
		metrics.SourceMiss(plan.Kind, ue.Code)
		name := t.u.Host
		if t.c != nil {
			name = t.c.Name
		}
		loggw(slog.LevelInfo, "源未命中，换下一个", ctx, plan, "", nil, "source", name, "status", ue.Code)
		return settleNext, nil, false, err
	}
	// 401/403 是「没资格问」：换源但不罚源，也不进 Miss 统计。
	// Auth 同样是中性结果：留事件，但不建粘性、不进冷却、不稀释 429 率。
	if errors.As(err, &ue) && isAuthDenied(ue.Code) {
		if t.c != nil {
			g.sched.ReportOutcome(plan.Sched(), *t.c, scheduler.OutcomeAuth, time.Since(start), scheduler.Hint{Code: ue.Code, Mode: "single", Stage: "fetch"})
		}
		name := t.u.Host
		if t.c != nil {
			name = t.c.Name
		}
		loggw(slog.LevelInfo, "源要求鉴权，换下一个", ctx, plan, logging.AuthTokenInvalid, nil, "source", name, "status", ue.Code)
		return settleNext, nil, false, err
	}
	// 本地故障（磁盘满、缓存提交失败）和客户端取消：换源没用，也不记源站。
	// 顺序链只接力 §1 定义的局部错误集合；冷 fetchRace 保留原 isSourceFault 行为。
	if mode == relaySequential {
		// 最高优先级终止守卫：父取消/parent deadline/scope 耗尽/budget/
		// 本地出站错误/超大响应先于 generalPolicy 判定，立即终止零后继。
		// 这些分支既不 Report 也不 ReportOutcome，须显式归还探测资格
		// （否则该源的半开资格会一直占到源被 Forget/成功结算，阻塞下一次
		// 半开探测）。
		if isTerminalTargetError(ctx, err) {
			if g.sched != nil && t.c != nil {
				g.sched.ReleaseProbe(plan.Sched(), t.c)
			}
			return settleAbort, nil, false, err
		}
		// 一般 policy missing 是配置错误，不是源故障：绝不记到源站账上。
		// 但它仍走请求开始前已规划好的后继目标，由 fetchSeq 记录 policyErr，
		// 只在整条链没有任何源成功时才优先返回（官方成功仍可覆盖）。
		// 只遍历请求开始时已组装的目标列表，不虚构目标、不跟随被拒 Location、
		// 不加 CDN 信任、不记源账；全失败时 policyErr 优先。
		if errors.Is(err, v2auth.ErrPolicyMissing) &&
			!errors.Is(err, ErrRedirectTargetUntrusted) &&
			!errors.Is(err, ErrRedirectTargetDisabled) &&
			!errors.Is(err, ErrRedirectTargetRetired) {
			if g.sched != nil && t.c != nil {
				g.sched.ReleaseProbe(plan.Sched(), t.c)
			}
			return settleNext, nil, false, err
		}
		if !isRelayableTargetError(ctx, err) {
			if g.sched != nil && t.c != nil {
				g.sched.ReleaseProbe(plan.Sched(), t.c)
			}
			return settleAbort, nil, false, err
		}
	} else if !isSourceFault(err) {
		if g.sched != nil && t.c != nil {
			g.sched.ReleaseProbe(plan.Sched(), t.c)
		}
		return settleAbort, nil, false, err
	}
	if t.c == nil {
		return settleAbort, nil, false, err // 官方源失败就是失败，不再兜圈子
	}
	// 客户端自己取消（关页面、断网）不算这台源的账。
	if ctx.Err() == nil {
		var hint scheduler.Hint
		hint.Stage = "fetch" // 3.5.39 F05：settleTarget 失败叶子为 fetch 阶段
		if errors.As(err, &ue) {
			hint.RetryAfter = ue.RetryAfter
			hint.Code = ue.Code
		}
		g.sched.Report(plan.Sched(), *t.c, false, time.Since(start), hint)
		// 带宽控制也要知道它刚失败：429 时照原并发打只会拖长冷却。
		g.sched.Observe(t.c.ID, 0, 0, false, hint.Code)
	}
	// 无论客户端是否已取消，本次尝试都已结束，探测资格到此归还。
	if g.sched != nil && t.c != nil {
		g.sched.ReleaseProbe(plan.Sched(), t.c)
	}
	loggw(slog.LevelWarn, "源不可用，换下一个", ctx, plan, codeFor(err), err, "source", t.c.Name)
	return settleNext, nil, false, err
}

// fetchSeq 按给定顺序逐个源试，直到有一个交出文件。
// 第一轮会在前两个候选之间做响应头对冲：首选源超过 hedge.After
// 还没吐响应头，就并行发第二个，谁先给出可用响应头用谁。
//
// 3.5.16：允许竞速的请求（plan.RaceReady）先走一次同 Host 双源竞速。
// 竞速替代同层的响应头对冲（不同时开两层），正文校验失败时按 §3.8 回到
// 顺序回退，并把两个竞速参与源都计入已试集合，避免重复请求同一 Source。
func (g *Gateway) fetchSeq(ctx context.Context, plan *adapter.Plan, prev *store.CacheEntry, targets []fetchTarget, mode relayMode) (*store.CacheEntry, bool, error) {
	// 3.5.17：没有显式绑定链时（顺序主路径），本次执行属于 main 链。
	if chainFrom(ctx) == nil {
		ctx = withUnifiedChain(ctx, unified.ChainMain)
	}
	// fb 静态抑制快照在请求开始时固定：被抑制的备用目标整条剔除，
	// 不参与 Claim 竞争，也不消耗 R（F18/F19-14、T61）。
	if filtered, n := suppressFallbacks(plan, targets); n > 0 {
		metrics.FallbackSuppressed(n)
		targets = filtered
	}
	var lastErr error
	// policyErr 单独保存策略/身份缺失：换源链里后续的上游状态码
	// 不能把配置错误盖成 401/404（v1.6 §B/§E）。
	var policyErr error
	// 没有任何源成功时，策略缺失优先于上游状态码。
	finish := func() error {
		if policyErr != nil {
			return policyErr
		}
		return lastErr
	}
	// 本次请求已经试过的 target：竞速双方与顺序路径共享这一份，
	// 保证「不复用输家」「不重复请求同一 Source」两条规则不冲突。
	tried := map[int]bool{}

	raceFormed := false
	if plan.RaceReady && prev == nil && !plan.OfficialOnly {
		if pair := g.raceEligibleTargets(plan); len(pair) == 2 {
			if ia, ib, ok := raceTargets(targets, pair); ok {
				raceFormed = true
				tried[ia], tried[ib] = true, true
				// dialed 按 slot 记录「是否真正进入 openUpstream」：slot0→ia、
				// slot1→ib（raceTargets 保证 pair[0]→ia、pair[1]→ib）。仅对
				// 未拨号的候选回滚 tried，已真实拨号失败的源保留，避免重复请求。
				dialed := make([]bool, 2)
				up, win, start, rerr := g.raceManifest(ctx, plan, prev, pair, dialed)
				if up != nil {
					winIdx := ia
					if win == 1 {
						winIdx = ib
					}
					t := targets[winIdx]
					e, notMod, code, berr := g.saveBody(ctx, plan, prev, up, t)
					up.finishAttempt(code, berr)
					act, entry, nm, lerr := g.settleTarget(ctx, plan, t, start, e, notMod, code, berr, relayLegacy)
					switch act {
					case settleDone:
						tried[winIdx] = true
						metrics.RegistryRaceWin(win + 1)
						if t.fb && plan.OnFallback != nil {
							plan.OnFallback(t.fbHost)
						}
						return entry, nm, nil
					case settleAbort:
						return nil, false, lerr
					default:
						// 胜者正文失败：不提交缓存，资源已释放，继续顺序回退。
						metrics.RegistryRaceBodyFail()
						metrics.RegistryRaceFallback()
						lastErr = lerr
						if errors.Is(lerr, v2auth.ErrPolicyMissing) && policyErr == nil {
							policyErr = lerr
						}
					}
				} else {
					// 竞速没能形成（预算不足/两路都失败）：回到原有顺序路径。
					// 预算不足时两个候选根本没拨号，tried 预留必须撤销，
					// 否则顺序回退会跳过全部合格镜像源而错误回退官方源。
					// 只有真正发起过请求并失败的源才保留在 tried 里。
					metrics.RegistryRaceFallback()
					if errors.Is(rerr, v2auth.ErrPolicyMissing) && policyErr == nil {
						policyErr = rerr
					}
					// 只回滚「未真正拨号」的候选：预算跳过时 started=true 但
					// openUpstream 从未调用，tried 预留必须撤销，否则顺序回退
					// 会跳过合格镜像源而错误回退官方。已拨号失败的源保留 tried，
					// 不会被顺序路径重复请求。dialed 由 raceManifest 在收到各
					// slot 的 raceResult 后填充，读取无数据竞争。
					if !dialed[0] {
						delete(tried, ia)
					}
					if !dialed[1] {
						delete(tried, ib)
					}
					if rerr != nil && !errors.Is(rerr, errRaceNoBudget) {
						lastErr = rerr
					}
				}
			}
		}
		// A 竞速结束不等于 Chain 结束：同一 Chain 必须能
		// Race → SequentialFallback → Closed，后续顺序补位继续在 A 链上
		// 注册 Attempt（F19）。已 Dispatched 的 Claim 不因竞速阶段结束而释放，
		// 换到别的链只会把同一 Identity 判成重复派发。
		if raceFormed {
			ctx = withUnifiedChain(ctx, unified.ChainA)
		}
	}

	// 通用响应头对冲的准入按链判定：
	//  - 备用链（FallbackChain）不叠加，避免「每链两路 × 多链」的四路并发；
	//  - 客户端 HEAD（Sequential）不产生任何并发上游请求；
	//  - 已经形成竞速时不再叠一层（同层只允许一种并行机制）。
	// 既有「有 fallback 就不对冲」的保护保留：A 的竞速资格由 plan.RaceReady
	// 独立判定，不靠这个条件打开。
	hedged := !raceFormed && !plan.Sequential && !plan.FallbackChain &&
		g.hedge.Enabled && len(targets) > 1 && !targets[0].fb && len(plan.Fallbacks) == 0
	first := -1
	for i := 0; i < len(targets); i++ {
		if tried[i] {
			continue
		}
		if first < 0 {
			first = i
		}
		t := targets[i]
		start := time.Now()
		var (
			e      *store.CacheEntry
			notMod bool
			code   int
			err    error
		)
		if hedged && i == first {
			var (
				up     *upstream
				idx    int
				triedN int
				herr   error
			)
			up, idx, triedN, herr = g.pickUpstream(ctx, plan, prev, targets)
			if up == nil {
				if ctx.Err() != nil {
					return nil, false, ctx.Err()
				}
				if errors.Is(herr, v2auth.ErrPolicyMissing) && policyErr == nil {
					policyErr = herr
				}
				lastErr = herr
				if triedN >= len(targets) {
					return nil, false, finish()
				}
				i = triedN - 1 // 试过的候选不再重来
				continue
			}
			t = targets[idx]
			e, notMod, code, err = g.saveBody(ctx, plan, prev, up, t)
			up.finishAttempt(code, err)
		} else {
			e, notMod, code, err = g.fetchURL(ctx, plan, prev, t.u, t)
		}
		act, entry, nm, lerr := g.settleTarget(ctx, plan, t, start, e, notMod, code, err, mode)
		switch act {
		case settleDone:
			// 只有真从这个站点拿到东西才记住它。之前是「开始试就记」，主链成功、
			// 备链被取消也会写，于是第一次请求就把镜像锁死在 ghcr.io，后续全量
			// 404/401（library/golang 实测如此）。
			if t.fb && plan.OnFallback != nil {
				plan.OnFallback(t.fbHost)
			}
			return entry, nm, nil
		case settleAbort:
			return nil, false, lerr
		default:
			// redirect sentinel 是本跳目的地拒绝，属于可接力的局部错误，
			// 不是一般 policy missing，不能污染 policyErr 覆盖后续状态码。
			if errors.Is(lerr, v2auth.ErrPolicyMissing) && policyErr == nil &&
				!errors.Is(lerr, ErrRedirectTargetUntrusted) &&
				!errors.Is(lerr, ErrRedirectTargetDisabled) &&
				!errors.Is(lerr, ErrRedirectTargetRetired) {
				policyErr = lerr
			}
			lastErr = lerr
		}
	}
	return nil, false, finish()
}

// pickUpstream 做响应头对冲：先发首选源，hedge.After 内没等到可用响应头，
// 再发第二个源。只把胜者的 Body 交出去，落败请求在这里关掉并取消。
// 返回实际启动过的候选数，调用方据此跳过已经试过的源。
//
// 304 优先的语义：304 一到即胜；条件请求里备用源先回 200 时，再给首选源
// 一个 grace 宽限，看它是否回 304——能省掉一次整文件下载。宽限不是无限等，
// 到点就采用手上这个 200。
func (g *Gateway) pickUpstream(ctx context.Context, plan *adapter.Plan, prev *store.CacheEntry, targets []fetchTarget) (*upstream, int, int, error) {
	n := len(targets)
	if n > 2 {
		n = 2
	}
	for i := 0; i < n; i++ {
		if targets[i].c != nil {
			targets[i].c.KeepProbe = true
		}
	}
	// 每路请求各自一个 ctx。不能用共享 ctx + defer cancel：那会在函数
	// 返回的瞬间掐断胜者的 Body（大文件必然读到一半报 context canceled）。
	// 落败者由 drop 显式取消，胜者的 ictx 挂到 up.cancel 上，读完再释放。
	ch := make(chan hedgeRes, n)
	cancels := make([]context.CancelFunc, n)
	started := 0
	launch := func(i int) {
		started++
		if i > 0 {
			// 触发（策略决策）与实际额外请求分开计数：第二路可能因为
			// 预算或名额拿不到而没有真正发出（T54 / D-03）。
			noteHedgeTrigger(false)
		}
		ictx, icancel := context.WithCancel(ctx)
		cancels[i] = icancel
		go func() {
			st := time.Now()
			if i > 0 {
				metrics.HedgeExtraRequest()
			}
			up, err := g.openUpstream(ictx, plan, prev, targets[i].u, sourceIDFor(targets[i]), logicalHostFor(targets[i], plan), targets[i].c)
			if ictx.Err() != nil {
				if up != nil {
					up.resp.Body.Close()
					up.cancel()
					if up.att != nil {
						up.att.abort()
					}
				}
				icancel()
				ch <- hedgeRes{idx: i, start: st, err: errHedgeCanceled}
				return
			}
			ch <- hedgeRes{up: up, idx: i, start: st, err: err}
		}()
	}
	launch(0)
	pending := 1

	var hedgeC <-chan time.Time
	if n > 1 && hedgeAllowed(ctx) {
		tm := time.NewTimer(g.hedge.After)
		defer tm.Stop()
		hedgeC = tm.C
	}
	var graceC <-chan time.Time
	var held *hedgeRes
	var lastErr error
	// policyErr 保存策略/身份缺失（ErrPolicyMissing）。这是配置错误，
	// 优先级高于上游状态码：官方兜底失败时必须把 503 + X-ML-Error
	// 暴露给客户端，不能被 officialErr 盖成 401/404（v1.6 §B/§E）。
	var policyErr error
	// officialErr 只保存主官方目标的错误。hedge 的完成顺序不稳定，
	// 不能让最后完成的候选错误覆盖官方 401 的 Challenge 或状态码。
	var officialErr error
	win := -1
	defer func() {
		// 只有真发过第二路才算对冲胜出；单路成功不该进这个指标。
		if win >= 0 && started > 1 {
			metrics.HedgeWin(win + 1)
		}
	}()

	drop := func(r hedgeRes) {
		if r.up != nil {
			// 直接断，不 Drain：大文件 Drain 等于白读一遍流量。
			r.up.resp.Body.Close()
			r.up.cancel()
			// 落败分支的 Attempt 必须在取消后收口，否则 Scope 的
			// 在途计数与 R 账本会一直挂着（T54）。
			if r.up.att != nil {
				r.up.att.abort()
			}
		}
		if c := cancels[r.idx]; c != nil {
			c()
		}
		if t := targets[r.idx]; t.c != nil && g.sched != nil {
			g.sched.ReleaseProbe(plan.Sched(), t.c)
		}
	}

	// take 把这一路的 ictx 释放挂到 up.cancel 上：调用方读完 Body 再调，
	// 既清理落败路径又不会提前掐断胜者的下载。
	take := func(r hedgeRes) *upstream {
		// 先把别的路都掐掉，免得它们跑满超时才退（测试里就是白等 2s）。
		for j, c := range cancels {
			if j != r.idx && c != nil {
				c()
			}
		}
		if r.up != nil && cancels[r.idx] != nil {
			oc, ic := r.up.cancel, cancels[r.idx]
			r.up.cancel = func() { oc(); ic() }
		}
		return r.up
	}

	// 胜者确定后立刻 return，ch 中未被消费的落败结果再无人读取；KeepProbe
	// 路径没有 ctx 兜底，不排水就会把该源的半开探测资格永久占死（b.probing
	// 永久 true → 之后一直 errProbeBusy）。排水按令牌归还，重复归还为空操作。
	drainLosers := func(winner int) {
		remain := pending
		if remain <= 0 {
			return
		}
		go func() {
			for remain > 0 {
				r := <-ch
				remain--
				if r.idx == winner {
					continue
				}
				if r.up != nil {
					// 与 drop 同口径：落败响应必须关 Body、断 ctx、收口 Attempt，
					// 否则 unified 在途计数/R 预留永久挂着（T54）。
					drop(r)
					continue
				}
				if t := targets[r.idx]; t.c != nil && g.sched != nil {
					g.sched.ReleaseProbe(plan.Sched(), t.c)
				}
			}
		}()
	}
	finishWin := func(r hedgeRes) (*upstream, int, int, error) {
		up := take(r)
		drainLosers(r.idx)
		return up, r.idx, started, nil
	}

	for pending > 0 || held != nil {
		select {
		case r := <-ch:
			pending--
			if r.err != nil {
				if !errors.Is(r.err, errHedgeCanceled) && ctx.Err() == nil {
					if t := targets[r.idx]; t.c != nil && t.c.ProbeTok != 0 &&
						!errors.Is(r.err, errProbeBusy) {
						g.reportSourceError(plan.Sched(), t, r.err, time.Since(r.start), scheduler.Hint{Mode: "hedge", Stage: "fetch"})
					}
					if errors.Is(r.err, v2auth.ErrPolicyMissing) && policyErr == nil {
						policyErr = r.err
					}
					if t := targets[r.idx]; t.c == nil && !t.fb {
						officialErr = r.err
					} else {
						lastErr = r.err
					}
				}
				// KeepProbe 路径不会随尝试 ctx 自动回收；所有失败/取消出口
				// 必须在此归还探测资格，已由 reportSourceError 结算的为空操作。
				if t := targets[r.idx]; t.c != nil && g.sched != nil {
					g.sched.ReleaseProbe(plan.Sched(), t.c)
				}
				// 快速失败（404/429/连不上）：不必等计时器，立刻补下一个。
				if started < n {
					launch(started)
					pending++
				}
				continue
			}
			switch r.up.resp.StatusCode {
			case http.StatusNotModified:
				// 304 是条件请求的最优结果：一到即胜，不产生任何下载。
				if held != nil {
					drop(*held)
				}
				win = r.idx
				return finishWin(r)
			case http.StatusOK:
				if prev != nil && started > 1 && held == nil {
					// 备用源先回了 200：给首选源一个宽限窗口等它的 304。
					rr := r
					held = &rr
					gt := time.NewTimer(g.hedge.Grace)
					defer gt.Stop()
					graceC = gt.C
					continue
				}
				if held != nil {
					// 宽限期内首选源也回了 200：两个都是完整响应，
					// 用排名靠前的那个，后到的丢掉。
					drop(r)
					win = held.idx
					return finishWin(*held)
				}
				win = r.idx
				return finishWin(r)
			default:
				code := r.up.resp.StatusCode
				var hint scheduler.Hint
				hint.Code = code
				hint.Stage = "fetch"
				hint.RetryAfter = retryAfterHeader(r.up.resp.Header)
				// 404/410、401/403 是中性结果：答得正常，只是没文件/没资格。
				// 先结算再取消释放，避免 AfterFunc 的令牌回收把本次结果变 stale。
				o := scheduler.OutcomeFail
				switch {
				case isMiss(code):
					o = scheduler.OutcomeMiss
				case isAuthDenied(code):
					o = scheduler.OutcomeAuth
				}
				if t := targets[r.idx]; t.c != nil {
					g.sched.ReportOutcome(plan.Sched(), *t.c, o, time.Since(r.start), hint)
					if o == scheduler.OutcomeFail {
						g.sched.Observe(t.c.ID, 0, 0, false, code)
					}
				}
				drop(r)
				ue := &upstreamError{Code: code, RetryAfter: hint.RetryAfter}
				if t := targets[r.idx]; t.c == nil && !t.fb {
					ue.Challenge = r.up.resp.Header.Get("WWW-Authenticate")
					officialErr = ue
				} else {
					lastErr = ue
				}
				if started < n {
					launch(started)
					pending++
				}
			}
		case <-hedgeC:
			hedgeC = nil
			if started < n {
				launch(started)
				pending++
			}
		case <-graceC:
			graceC = nil
			h := held
			held = nil
			win = h.idx
			return finishWin(*h)
		case <-ctx.Done():
			// 与 finishWin 同理：父取消时仍有 goroutine 可能尚未走到
			// ReserveProbe，时点扫描会漏掉这些迟到的 KeepProbe 占用。
			// 先排空未消费结果（每个迟到占用的结果都带候选令牌），再扫描兜底。
			drainLosers(-1)
			if held != nil {
				drop(*held)
			}
			for j := 0; j < started && j < n; j++ {
				if t := targets[j]; t.c != nil && g.sched != nil {
					g.sched.ReleaseProbe(plan.Sched(), t.c)
				}
			}
			return nil, 0, started, ctx.Err()
		}
	}
	if held != nil {
		win = held.idx
		return finishWin(*held)
	}
	// 没有任何成功响应时，策略缺失优先于官方上游状态：配置错误必须
	// 以 503 + X-ML-Error 暴露，不能被官方 401/404 伪装（v1.6 §B/§E）。
	if policyErr != nil {
		return nil, 0, started, policyErr
	}
	if officialErr != nil {
		return nil, 0, started, officialErr
	}
	if lastErr == nil {
		lastErr = &upstreamError{Code: 0}
	}
	return nil, 0, started, lastErr
}

// fetchURL 返回上游状态码；0 表示没拿到响应。
// 调用方据此区分「回了 429」和「没理我们」。
// upstream 是一次已经拿到响应头的上游请求。Body 的所有权在调用方手里：
// 胜者读、落败者 Close；cancel 用来主动掐掉落败请求。
// 拆出这一层是为了做响应头对冲（hedging）：先比 header，再让胜者下 Body。
type upstream struct {
	resp   *http.Response
	u      *url.URL
	cancel context.CancelFunc
	// ttfbMS 是真实回源计时：起点=发出请求(cli.Do)、终点=收到响应头。
	// 排除本地排队/Lease 等待/缓存处理/Body 读取。0 且 !ttfbMeasurable
	// 表示未收到响应头（超时/网络错误），不虚构 TTFB。
	ttfbMS         int64
	ttfbMeasurable bool
	// att 是 3.5.17 统一框架里的 Manifest Attempt；非 Manifest 路径为 nil。
	att *unifiedAttempt
}

// finishAttempt 把结果写回统一账本。必须在 saveBody 之后调用：saveBody 的
// 返回值就是这次逻辑 Attempt 的分类依据。
func (u *upstream) finishAttempt(code int, err error) {
	if u == nil || u.att == nil {
		return
	}
	u.att.finish(code, err)
}

// probeGate 是所有直连 cli.Do 的候选派发共用的闸门：在真正拨号前原子占用
// 半开探测资格，返回的释放函数只归还本次令牌（ReportOutcome/SettleProbe
// 已结算时是空操作）。官方源（c==nil 或 ID==0）直接放行。
func (g *Gateway) probeGate(ctx context.Context, plan *adapter.Plan, c *scheduler.Candidate) (func(), error) {
	if g.sched == nil || plan == nil || c == nil || c.ID == 0 {
		return func() {}, nil
	}
	if !g.sched.ReserveProbe(ctx, plan.Sched(), c) {
		return nil, errProbeBusy
	}
	k := plan.Sched()
	return func() { g.sched.ReleaseProbe(k, c) }, nil
}

// openUpstream 只负责到响应头为止，不读 Body。
// 返回的 cancel 必须由调用方在读完/关闭 Body 后调用，否则子 context 泄漏。
func (g *Gateway) openUpstream(ctx context.Context, plan *adapter.Plan, prev *store.CacheEntry, u *url.URL, sourceID int64, logicalHost string, cand *scheduler.Candidate) (*upstream, error) {
	return g.openUpstreamAs(ctx, plan, prev, u, sourceID, logicalHost, logicalHost, cand, nil)
}

// withScopeCancel 让一次上游派发随 Scope 耗尽被取消（blob 主流、分片、换源
// 都从 r.Context() 派生，不在 Scope 自己的 ctx 之下）。
//
// 回调所有权归 Scope：每次派发注册的 AfterFunc stop 都登记在 Scope 上，
// 派发结束时经 unregister 摘除，Scope 关闭时统一回收。旧的实现丢弃了
// AfterFunc 的返回值，长 Scope（大文件分片、多种换源）会按派发次数累积
// 回调，直到 Scope 关闭才释放。
func withScopeCancel(ctx context.Context) context.Context {
	sc := unified.FromContext(ctx)
	if sc == nil || sc.Exhausted() {
		return ctx
	}
	nctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(sc.Context(), cancel)
	unreg := sc.RegisterCleanup(func() {
		stop()
		cancel()
	})
	// 派发自己结束时（读完/失败/取消）立刻摘除登记，Scope 不必等关闭。
	context.AfterFunc(nctx, func() { unreg() })
	return nctx
}

// openUpstreamAs 与 openUpstream 相同，但把「认证策略 Host」与「Claim 身份
// Host」分开：跨 Registry 副本用权威仓库作为 Claim 身份（同一逻辑资源），
// 认证仍按候选自己的逻辑 Registry 解析（B 层冻结边界）。
func (g *Gateway) openUpstreamAs(ctx context.Context, plan *adapter.Plan, prev *store.CacheEntry, u *url.URL, sourceID int64, policyHost, identityHost string, cand *scheduler.Candidate, dispatched *bool) (*upstream, error) {
	if dispatched != nil {
		*dispatched = false
	}
	// 预算已耗尽：不再启动任何新派发（Range/Hedge/Preflight/换源也走这里）。
	if sc := unified.FromContext(ctx); sc != nil && sc.Exhausted() {
		return nil, &unified.ExhaustedError{Kind: "P", Max: unified.PMax}
	}
	// L1-F1：半开探测资格只在真正派发前占用；并发派发仅一路成功。
	probeHeld := false
	if g.sched != nil && plan != nil && sourceID != 0 {
		if cand == nil {
			// 副本等无候选快照的入口：只带源 id 占位，ctx 结束自动回收。
			cand = &scheduler.Candidate{ID: sourceID}
		}
		if probeAcquireHook != nil {
			probeAcquireHook()
		}
		if !g.sched.ReserveProbe(ctx, plan.Sched(), cand) {
			return nil, errProbeBusy
		}
		probeHeld = true
	}
	releaseProbe := func() {
		if probeHeld && g.sched != nil && plan != nil && (cand == nil || !cand.KeepProbe) {
			g.sched.ReleaseProbe(plan.Sched(), cand)
			probeHeld = false
		}
	}
	ctx, err := g.withRegistryPolicy(ctx, plan, sourceID, policyHost, identityHost, u)
	if err != nil {
		releaseProbe()
		return nil, err
	}
	uctx, cancel := context.WithCancel(ctx)
	if sc := unified.FromContext(ctx); sc != nil {
		// Scope 耗尽时取消该次尝试（含认证重发/Token 请求）。stop 的所有权
		// 记在 Scope 上：派发结束由 cancel 释放，漏调时由 Scope 关闭兜底。
		base := cancel
		stop := context.AfterFunc(sc.Context(), base)
		unreg := sc.RegisterCleanup(func() {
			stop()
			base()
		})
		cancel = func() {
			unreg()
			base()
		}
	}
	req, err := http.NewRequestWithContext(uctx, http.MethodGet, u.String(), nil)
	if err != nil {
		cancel()
		releaseProbe()
		return nil, err
	}
	req.Header.Set("User-Agent", "mirror-lens/"+Version+" (+https://github.com/zggnh12345/mirror-lens)")
	// 必须拿原始字节：压缩后的内容算不出上游的哈希，也校验不了长度
	req.Header.Set("Accept-Encoding", "identity")
	for k, vs := range plan.Header {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	if prev != nil {
		if prev.ETag != "" {
			req.Header.Set("If-None-Match", prev.ETag)
		} else if prev.LastModified != "" {
			req.Header.Set("If-Modified-Since", prev.LastModified)
		}
	}

	// 3.5.17：Manifest 请求在发送提交边界登记逻辑 Attempt。
	// 每次逻辑 Attempt 只在这里 Claim Dispatch 一次；同链多 Source 共享
	// 同一 Claim（A 站内竞速），跨链同 Identity 则被抑制。
	att, aerr := g.beginUnifiedAttemptAs(ctx, plan, identityHost, sourceID)
	if aerr != nil {
		cancel()
		releaseProbe()
		return nil, aerr
	}
	if att != nil {
		if derr := att.dispatch(); derr != nil {
			cancel()
			releaseProbe()
			return nil, derr
		}
	}

	// 3.5.18 18c：TTFB 起点=实际发出请求、终点=收到响应头（冻结口径）。
	if dispatched != nil {
		*dispatched = true // cli.Do 即将真实发出
	}
	ttfbStart := time.Now()
	resp, err := g.cli.Do(req)
	ttfbElapsed := time.Since(ttfbStart)
	if err != nil {
		if att != nil {
			att.abort()
		}
		cancel()
		releaseProbe()
		return nil, err
	}
	return &upstream{
		resp: resp, u: u, cancel: cancel, att: att,
		ttfbMS: ttfbElapsed.Milliseconds(), ttfbMeasurable: true,
	}, nil
}

// saveBody 接管胜者的响应体：状态判断、落盘、校验、提交。
// 304 直接复用 prev，不产生任何下载。
func (g *Gateway) saveBody(ctx context.Context, plan *adapter.Plan, prev *store.CacheEntry, up *upstream, t fetchTarget) (*store.CacheEntry, bool, int, error) {
	resp := up.resp
	defer func() {
		resp.Body.Close()
		up.cancel()
	}()
	if sc := unified.FromContext(ctx); sc != nil {
		// 预算耗尽时 Scope 主动关闭未完成 Body，中断传输。
		unreg, _ := sc.TrackBody(func() { resp.Body.Close() })
		defer unreg()
	}

	if resp.StatusCode == http.StatusNotModified {
		return prev, true, http.StatusNotModified, nil
	}
	if resp.StatusCode != http.StatusOK {
		io.CopyN(io.Discard, resp.Body, 4096)
		return nil, false, resp.StatusCode, &upstreamError{
			Code:       resp.StatusCode,
			RetryAfter: retryAfterHeader(resp.Header),
			Challenge:  resp.Header.Get("WWW-Authenticate"),
		}
	}
	if plan.Validate != nil {
		if err := plan.Validate(resp); err != nil {
			return nil, false, 0, err
		}
	}

	tmp, err := g.cache.CreateTemp()
	if err != nil {
		return nil, false, 0, local(fmt.Errorf("创建临时文件失败: %w", err))
	}
	tmpName := tmp.Name()
	// 无论走到哪条分支都要注销：否则这个文件名会被 SweepTemp 永久跳过。
	defer g.cache.ForgetTemp(tmpName)
	cleanup := func() {
		tmp.Close()
		removeFile(tmpName)
	}

	h := sha256.New()
	// 声明长度就超上限时一个字节都不下：否则要白下 maxSize 才报错。
	if resp.ContentLength > g.maxSize {
		resp.Body.Close()
		return nil, false, 0, &tooLargeError{Max: g.maxSize}
	}
	// 面板：回源这一段单独记一条任务。GitHub/git 走的是「先整份落盘再下发」，
	// 以前这条链路一个任务都不登记，大文件下载时面板永远空着。
	var ftask *liveTask
	ftaskOK := false
	if resp.ContentLength >= liveMinBytes {
		ftask = g.tasks.start(plan.Kind, planLabel(plan), "fetch", resp.ContentLength, nil)
	}
	defer func() { ftask.finish(ftaskOK) }()

	dw := &diskWriter{w: tmp}
	sink := io.Writer(dw)
	if ftask != nil {
		sink = &taskOnlyWriter{w: dw, t: ftask}
	}
	start := time.Now()
	n, err := io.Copy(io.MultiWriter(sink, h), io.LimitReader(resp.Body, g.maxSize+1))
	if err != nil {
		cleanup()
		if sc := unified.FromContext(ctx); sc != nil && sc.Exhausted() {
			// 预算是终止条件，不是上游故障：不记失败、不留临时文件。
			return nil, false, 0, &unified.ExhaustedError{Kind: "P", Max: unified.PMax}
		}
		// io.Copy 只会停在第一个出错的 writer 上，所以要分开看是盘还是网。
		if dw.err != nil {
			return nil, false, 0, local(fmt.Errorf("写本地缓存失败: %w", dw.err))
		}
		return nil, false, 0, fmt.Errorf("读取上游中断: %w", err)
	}
	if n > g.maxSize {
		cleanup()
		return nil, false, 0, &tooLargeError{Max: g.maxSize}
	}
	// 上游声明了长度就必须一致，否则是截断的响应
	if resp.ContentLength >= 0 && n != resp.ContentLength {
		cleanup()
		return nil, false, 0, fmt.Errorf("长度不符：期望 %d，实际 %d", resp.ContentLength, n)
	}
	// 记真实回源吞吐：这是单流独占带宽下量到的持续速度，
	// 比探测那 4MB 准得多。小文件慢启动占比高，不记。
	if t.c != nil && g.st != nil && n >= minSpeedSample {
		if el := time.Since(start).Milliseconds(); el > 0 {
			_ = g.st.AddProxySpeed(t.c.ID, plan.Kind, n, el)
		}
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return nil, false, 0, local(fmt.Errorf("落盘失败: %w", err))
	}
	if err := tmp.Close(); err != nil {
		removeFile(tmpName)
		return nil, false, 0, local(fmt.Errorf("关闭临时文件失败: %w", err))
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if plan.ExpectSHA != "" && !strings.EqualFold(sum, plan.ExpectSHA) {
		removeFile(tmpName)
		g.verifyFail.Add(1)
		return nil, false, 0, fmt.Errorf("内容与客户端给的摘要不符：期望 %s 实得 %s", plan.ExpectSHA, sum)
	}
	if checked, ok := checkDigest(resp.Header, sum); checked && !ok {
		removeFile(tmpName)
		g.verifyFail.Add(1)
		return nil, false, 0, fmt.Errorf("内容与上游声明的摘要不符：%s", plan.Upstream)
	}
	// B/D1：image manifest 完整且已校验后写入描述符内存索引。
	// 只读本地临时文件，不新增上游请求；非 manifest 或解析异常一律层长未知。
	if plan.ResourceKind == adapter.ResourceManifest {
		observeDescriptorFromTemp(plan, resp, tmpName)
	}
	if sc := unified.FromContext(ctx); sc != nil && sc.Exhausted() {
		// 不完整/未验证的缓存一律不提交。
		cleanup()
		return nil, false, 0, &unified.ExhaustedError{Kind: "P", Max: unified.PMax}
	}
	e := &store.CacheEntry{
		Key:          plan.CacheKey,
		SHA256:       sum,
		Size:         n,
		ContentType:  resp.Header.Get("Content-Type"),
		ETag:         resp.Header.Get("ETag"),
		LastModified: resp.Header.Get("Last-Modified"),
		Upstream:     up.u.String(),
		CreatedAt:    g.now().Unix(),
		TTL:          entryTTL(plan),
		Verify:       verifyState(plan),
	}
	// 兜底：入口分流漏了也不能落盘；竞速里没抢到令牌的链直接放弃提交。
	if plan.NoStore {
		cleanup()
		return nil, false, 0, errNotCacheable
	}
	if plan.Claim != nil && !plan.Claim() {
		cleanup()
		return nil, false, 0, errRaceLost
	}
	// 落盘和写索引必须在同一把 blob 锁内：janitor 在锁内查引用再删，
	// 否则「文件已就位、索引未写」的瞬间会被当孤儿清掉。
	unlock := g.cache.LockBlob(sum)
	if _, err := g.cache.Commit(tmpName, sum); err != nil {
		unlock()
		removeFile(tmpName)
		return nil, false, 0, local(fmt.Errorf("提交缓存失败: %w", err))
	}
	err = g.st.CachePut(*e)
	unlock()
	if err != nil {
		loggw(slog.LevelError, "写缓存索引失败", ctx, plan, logging.CacheCommitFailed, err)
	}
	g.st.RecordTraffic(store.TrafficFill, store.KindOfKey(plan.CacheKey), n)
	// C 只读诊断钩子：整份落盘成功对象的字节对账。无本地前缀、单源全额贡献。
	// 只读 n 与已校验缓存条目，不改派发/缓存/租约/校验语义。
	diagRecordObject(0, map[string]int64{"single": n}, n, 0, 0, 0)
	ftaskOK = true
	return e, false, http.StatusOK, nil
}

// fetchURL 是「单源完整取」的薄包装：非对冲路径与旧行为完全一致。
func (g *Gateway) fetchURL(ctx context.Context, plan *adapter.Plan, prev *store.CacheEntry, u *url.URL, t fetchTarget) (*store.CacheEntry, bool, int, error) {
	if t.c != nil {
		t.c.KeepProbe = true
	}
	up, err := g.openUpstream(ctx, plan, prev, u, sourceIDFor(t), logicalHostFor(t, plan), t.c)
	if err != nil {
		// B16：顺序路径遇到网络类失败（超时/连接失败/无回应）时，本站
		// 立刻重试一次；每次重试必须持有该 Registry 的令牌，令牌耗尽就
		// 不再重试。明确响应（4xx/5xx/无效正文）不重试，直接换下一站。
		if isNetworkFault(err) && takeRetryToken(ctx, logicalHostFor(t, plan)) {
			metrics.RegistryRetry()
			if t.c != nil {
				t.c.ProbeReuse = true
			}
			up, err = g.openUpstream(ctx, plan, prev, u, sourceIDFor(t), logicalHostFor(t, plan), t.c)
		}
		if err != nil {
			return nil, false, 0, err
		}
	}
	e, notMod, code, berr := g.saveBody(ctx, plan, prev, up, t)
	up.finishAttempt(code, berr)
	return e, notMod, code, berr
}

// fromCache=false 表示刚回源填充：字节已记 fill，再记 hit 会抬高命中率。
// hit 字节按实际写出的量算，Range 只要 10 MB 就记 10 MB。
func (g *Gateway) serveCached(w http.ResponseWriter, r *http.Request, plan *adapter.Plan, e *store.CacheEntry, label string, fromCache bool) {
	if e == nil {
		http.Error(w, "502 缓存条目缺失", http.StatusBadGateway)
		return
	}
	f, err := g.cache.Open(e.SHA256)
	if err != nil {
		// 索引有、文件没了：删掉索引，让下次重新回源
		slog.Warn("缓存文件丢失", "cache_key", logging.SanitizeKey(e.Key), "sha256", e.SHA256, "error", err, "error_code", logging.CacheReadFailed)
		_ = g.st.CacheDelete(e.Key)
		http.Error(w, "502 缓存文件丢失，请重试", http.StatusBadGateway)
		return
	}
	defer f.Close()

	if e.ContentType != "" {
		w.Header().Set("Content-Type", e.ContentType)
	}
	// ETag 用内容哈希：强校验、跨源稳定，客户端可以拿它做 If-None-Match
	w.Header().Set("ETag", `"`+e.SHA256+`"`)
	g.cacheHeaders(w.Header(), e, g.now())
	w.Header().Set("X-ML-Cache", label)
	// 面板：从磁盘下发也记一条任务。Docker 命中缓存、GitHub 回源完的下发
	// 都走这条路，以前这里一个任务都不登记，所以面板看着像「没动静」。
	var task *liveTask
	if r.Method == http.MethodGet && e.Size >= liveMinBytes {
		mode := "cache"
		if !fromCache {
			mode = "served"
		}
		var kind string
		if plan != nil {
			kind = plan.Kind
		}
		task = g.tasks.start(kind, planLabel(plan), mode, e.Size, nil)
		defer task.finish(true)
	}
	cw := &countWriter{ResponseWriter: w, t: task, through: fromCache}
	// ServeContent 负责 Range / 206 / 416 / If-None-Match，不用自己写
	http.ServeContent(cw, r, path.Base(e.Key), time.Unix(e.CreatedAt, 0), f)
	if fromCache && task == nil {
		g.tasks.addThrough(cw.n)
		g.st.CacheHitTraffic(e.Key, store.KindOfKey(e.Key), cw.n)
	}
}

func (g *Gateway) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// 匿名放行模式下完全不碰凭据：面板仍然要登录，代理路径直接给。
		if !g.requireToken {
			next(w, r)
			return
		}
		// 默认密码时不认 cookie：admin/admin 是公开的，会话等于绕过
		// Access Token。面板登录照旧，要留一条改密码的路。
		if auth.Authed(r, g.st) && !auth.MustChange(g.st) {
			next(w, r)
			return
		}
		if tok := proxyToken(r); tok != "" {
			if _, ok := g.st.VerifyToken(tok); ok {
				// 这是网关自己的访问令牌，不是上游凭据。必须摘掉：
				// adapter 会把它当 GitHub token 透传出去，请求也因此
				// 被当成「带凭据」而不落缓存。
				r.Header.Del("Authorization")
				next(w, r)
				return
			}
		}
		// Basic 让 git/docker 客户端弹认证框；密码位填 Access Token
		noStore(w.Header())
		w.Header().Set("WWW-Authenticate", `Basic realm="Mirror Lens", charset="UTF-8"`)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, "401 需要 Access Token\nAuthorization: Bearer <token>\n")
	}
}

func removeFile(name string) { _ = os.Remove(name) }

// ActiveTasks 给面板用：正在传的任务 + 最近完成 + 整机 60 秒吞吐。
func (g *Gateway) ActiveTasks() ActiveSnapshot {
	if g == nil {
		return ActiveSnapshot{}
	}
	return g.tasks.snapshot()
}

// planLabel 是面板显示的资源名；适配器没给就退回缓存键。
func planLabel(plan *adapter.Plan) string {
	if plan == nil {
		return ""
	}
	if plan.Label != "" {
		return plan.Label
	}
	return plan.CacheKey
}

// countWriter 只数真正写给客户端的字节，304 和 Range 都不会多算。
type countWriter struct {
	http.ResponseWriter
	n       int64
	t       *liveTask
	through bool // 是否计入整机吞吐：回源已经记过的字节不要再记一遍
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.ResponseWriter.Write(p)
	c.n += int64(n)
	if c.t != nil && n > 0 {
		if c.through {
			c.t.add(int64(n))
		} else {
			c.t.addOnly(int64(n))
		}
	}
	return n, err
}

func entryTTL(plan *adapter.Plan) int64 {
	if plan.Immutable {
		return 10 * 365 * 24 * 3600
	}
	return int64(plan.TTL.Seconds())
}

func proxyToken(r *http.Request) string {
	a := r.Header.Get("Authorization")
	if len(a) > 7 && strings.EqualFold(a[:7], "bearer ") {
		return strings.TrimSpace(a[7:])
	}
	if u, p, ok := r.BasicAuth(); ok {
		if p != "" {
			return p
		}
		// git 客户端常写成 http://<token>@host/，密码位是空的
		return u
	}
	return ""
}

// loggw 统一日志字段，错误必带 error_code 便于聚合。
// 不要塞 URL/Token/Cookie，只传脱敏过的地址。
func loggw(level slog.Level, msg string, ctx context.Context, plan *adapter.Plan, code logging.Code, err error, extra ...any) {
	// 竞速输掉的那条连接、换源时被我们主动关掉的连接，都会报 canceled/closed。
	// 这类不是源故障，降级成 Debug 且不带错误码，免得污染日志、告警和源健康统计。
	if err != nil && logging.IsAbort(err) {
		level, code = slog.LevelDebug, ""
	}
	attrs := []any{
		"request_id", logging.RequestID(ctx),
		"kind", plan.Kind,
		"cache_key", logging.SanitizeKey(plan.CacheKey),
	}
	if plan.Source != "" {
		attrs = append(attrs, "source", plan.Source)
	}
	if code != "" {
		attrs = append(attrs, "error_code", code)
	}
	if err != nil {
		// 错误文本里常带完整 URL（*url.Error），这里统一剥掉查询串，
		// 保留 %w 链以便 errors.Is/As 照常工作。
		attrs = append(attrs, "error", logging.SafeErr(err))
	}
	attrs = append(attrs, extra...)
	slog.Log(ctx, level, msg, attrs...)
}

// safeUpstream 把上游地址转成可进日志的骨架：去掉查询串和 userinfo，
// 保留 host 与路径。只用于输出，原始 *url.URL 不动。
func safeUpstream(u *url.URL) string {
	if u == nil {
		return ""
	}
	return logging.SanitizeURL(u.String())
}

// codeFor 只做粗粒度归类：日志要能聚合，不必精确到 errno。
func codeFor(err error) logging.Code {
	var ue *upstreamError
	if errors.As(err, &ue) {
		if ue.Code == http.StatusTooManyRequests {
			return logging.UpstreamRateLimited
		}
		return logging.UpstreamHTTPError
	}
	var le *localError
	if errors.As(err, &le) {
		return logging.CacheCommitFailed
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return logging.UpstreamTimeout
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return logging.UpstreamTimeout
	}
	return logging.UpstreamConnectFailed
}

type upstreamError struct {
	Code int
	// RetryAfter 是 429 响应里源自己说的等待时间，解析不出来就是 0。
	RetryAfter time.Duration
	// Challenge 只保留 401/403 的 WWW-Authenticate，供最终响应透传；
	// 候选源的挑战不能直接交给客户端，只有官方源的挑战才是客户端要答的。
	Challenge string
}

func (e *upstreamError) Error() string { return fmt.Sprintf("上游返回 %d", e.Code) }

// retryAfterHeader 解析 Retry-After（秒数或 HTTP-date）。
// 解析不出、或时间已过去，都当没有这个头。
func retryAfterHeader(h http.Header) time.Duration {
	v := strings.TrimSpace(h.Get("Retry-After"))
	if v == "" {
		return 0
	}
	if secs, err := strconv.Atoi(v); err == nil {
		if secs <= 0 {
			return 0
		}
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

// localError 标记本地故障（盘满、提交失败）：换源也一样失败，
// 记到源站账上会把一排好源误伤成冷却/熔断。
type localError struct{ err error }

func (e *localError) Error() string { return e.err.Error() }
func (e *localError) Unwrap() error { return e.err }

func local(err error) error { return &localError{err: err} }

// isSourceFault：本地故障、超上限、客户端取消都不算源的账。
// 其余（连不上、超时、5xx、内容/长度对不上）才算源故障。
func isSourceFault(err error) bool {
	if err == nil {
		return false
	}
	var le *localError
	if errors.As(err, &le) {
		return false
	}
	var tl *tooLargeError
	if errors.As(err, &tl) {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	return true
}

// diskWriter 记录写盘是否失败，用来分开本地故障和上游中断。
type diskWriter struct {
	w   io.Writer
	err error
}

func (d *diskWriter) Write(p []byte) (int, error) {
	n, err := d.w.Write(p)
	if err != nil {
		d.err = err
	}
	return n, err
}

type tooLargeError struct{ Max int64 }

func (e *tooLargeError) Error() string {
	return fmt.Sprintf("文件超过单文件上限 %d MB", e.Max>>20)
}

// isMiss：404/410 是「没有这个资源」，不是源站出问题。
func isMiss(code int) bool {
	return code == http.StatusNotFound || code == http.StatusGone
}

// isAuthDenied 是「没资格问」而不是「没有」：不算源站故障，
// 但也不进 Miss 统计（资源在不在没答上来）。
func isAuthDenied(code int) bool {
	return code == http.StatusUnauthorized || code == http.StatusForbidden
}

// setRetryAfter 把源站给的等待时间原样转给客户端；没有就什么都不做。
func setRetryAfter(w http.ResponseWriter, err error) {
	var ue *upstreamError
	if errors.As(err, &ue) && ue.Code == http.StatusTooManyRequests && ue.RetryAfter > 0 {
		secs := int(ue.RetryAfter.Seconds())
		if secs < 1 {
			secs = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(secs))
	}
}

// markPolicyMissing 把策略缺失导致的 fail-closed 标到响应头，
// 让客户端和验收门禁能把 503 与普通上游错误区分开。
// 只有 ErrPolicyMissing 才标；其它错误不标。
func markPolicyMissing(w http.ResponseWriter, err error) {
	if errors.Is(err, v2auth.ErrPolicyMissing) {
		w.Header().Set("X-ML-Error", "auth_policy_missing")
	}
}

func statusFor(err error) int {
	if unified.IsBudgetExhausted(err) {
		return http.StatusServiceUnavailable
	}
	if errors.Is(err, v2auth.ErrPolicyMissing) {
		return http.StatusServiceUnavailable
	}
	var ue *upstreamError
	if errors.As(err, &ue) {
		switch ue.Code {
		case http.StatusNotFound, http.StatusGone:
			return http.StatusNotFound
		case http.StatusUnauthorized:
			return http.StatusUnauthorized
		case http.StatusForbidden:
			return http.StatusForbidden
		case http.StatusTooManyRequests:
			// 429 是「等会儿再来」，不是坏网关。原样透出，客户端才会退避；
			// 折成 502 会让客户端立刻重试，把限流打成雪崩。
			return http.StatusTooManyRequests
		case http.StatusServiceUnavailable:
			return http.StatusServiceUnavailable
		}
		return http.StatusBadGateway
	}
	var tl *tooLargeError
	if errors.As(err, &tl) {
		return http.StatusRequestEntityTooLarge
	}
	if errors.Is(err, safehttp.ErrBlocked) || errors.Is(err, adapter.ErrReadOnly) {
		return http.StatusForbidden
	}
	return http.StatusBadGateway
}

// limitFor 返回这次请求的落盘上限：协议自己带了大文件阈值就用自己的。
func (g *Gateway) limitFor(plan *adapter.Plan) int64 {
	if plan.MaxBytes > 0 {
		return plan.MaxBytes
	}
	return g.maxSize
}
