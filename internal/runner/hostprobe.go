package runner

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/metrics"
	"github.com/zggnh12345/mirror-lens/internal/probe"
	"github.com/zggnh12345/mirror-lens/internal/registryhost"
	"github.com/zggnh12345/mirror-lens/internal/secret"
	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// HostProbeJob 是一次 Host 能力探测。Repo 必须在该 Host 上真实存在，
// 否则 404 会把可用源判成未知。
type HostProbeJob struct {
	SourceID int64
	Host     string
	// EndpointID>0 表示这是 Endpoint 级探测作业（Stage C）。
	// 此时提交走 CommitEndpointProbe，用 (EndpointID, EndpointGen) CAS。
	// EndpointID==0 为历史 Host 级作业，提交走 CommitHostProbe（等价性保持）。
	EndpointID int64
	// TLSServerName 是该 Endpoint 的显式 SNI；仅 Endpoint 级探测使用。
	TLSServerName string
	EndpointGen   int64
	// Gen 是入队时 registry_host_gen 的代次。只在凭据读取失败、拿不到
	// 快照时充当执行起点代次；正常路径用快照里的 Generation。
	Gen int64
	// PolicyGen 是探测起点看到的 Source×Host 策略代次。
	// HasPolicyGen=true 表示已取得快照（代次 0 也是有效快照），CommitHostProbe
	// 会始终比较当前 policy_gen 与该快照；false 仅供历史测试 fixture 跳过 CAS。
	PolicyGen    int64
	HasPolicyGen bool
	BaseURL      string
	Repo         string
	Tag          string
}

// HostProbeOptions 是 Host 探测 Runner 的装配参数。
//
// Repos 是 Host → 探测仓库的映射：不同 Registry 没有通用仓库，猜一个
// 只会制造 404。没有映射的 Host 会被跳过并集中告警一次。
type HostProbeOptions struct {
	Store *store.Store
	Creds *secret.Store
	Repos map[string]string

	Interval    time.Duration
	Timeout     time.Duration
	Concurrency int
	// PerNodeConcurrency 是同一 Node 同时执行的探测上限（G1 冻结 M2 的
	// K_node，默认 2）。每 Endpoint 仍由 jobKey 保证单飞；本上限防止一个
	// 拥有大量 Endpoint 的 Node 占满全局 worker，饿死其他 Node。
	PerNodeConcurrency int

	// RecoveryTTL 是 cap=1 成功结论的有效期；0 用 store.RecoveryDefaultTTL。
	RecoveryTTL time.Duration

	// ScanInterval 是「捞到期任务」的主节拍。它是恢复延迟的上界：
	// 事务写入的 next_probe_at 最迟这么久被 Runner 看见。默认 30s。
	ScanInterval time.Duration

	Policies v2auth.PolicyResolver

	// AllowedHosts 是多源 Host 白名单（registry.multi_origin_hosts）。
	// 探测执行前按它过滤任务：关闭的 Host 不得继续探测或写健康状态。
	//
	// nil 表示未配置（测试/离线兼容，允许全部）；非 nil 的空切片表示
	// 一个 Host 都不允许。生产装配必须传入配置值。
	AllowedHosts []string

	// Probe 可注入，测试用；默认 probe.ProbeRegistryHost。
	Probe func(context.Context, probe.RegistryHostProbe) probe.RegistryHostOutcome
	// Jobs 可注入，测试用；默认从 Store.ListDueHostProbes 生成。
	Jobs func(context.Context) ([]HostProbeJob, error)
	// JobsAt 与 Jobs 同义，但能收到本轮统一的 now；用于验证物化与扫描
	// 使用同一个时间点。优先级高于 Jobs。
	JobsAt func(context.Context, time.Time) ([]HostProbeJob, error)
	// EndpointProbe=true 时，jobs() 追加从 Store.ListDueEndpointProbes
	// 生成的 Endpoint 级作业（Stage C）。默认 false 保持 Host 级等价性。
	EndpointProbe bool

	// Expirer 是 TTL 物化入口；默认用 Store。测试注入以验证失败路径。
	Expirer RecoveryExpirer

	// Guard 是路由层 fail-closed 屏蔽集；写库失败时屏蔽该 (源,Host)，
	// 成功提交后按 token 解除。生产装配必须非 nil（main 校验）。
	Guard *store.RecoveryGuard
	// Invalidate 使调度器的原始候选缓存失效。DB 事务提交不会自动刷新
	// 内存缓存，失败与成功两条路径都必须显式调用。
	Invalidate func()

	Now func() time.Time
}

// RecoveryExpirer 抽象 ok→expired 物化入口。生产实现是 *store.Store；
// 独立出来只为在测试中注入失败，不改变调用语义。
type RecoveryExpirer interface {
	MaterializeExpired(now time.Time) (int, error)
}

// HostProbeRunner 只做一件事：把未验证的 Source×Host 探测一次并写回。
// 它不碰业务回源、不改 sources.status、不写健康度。
type HostProbeRunner struct {
	o HostProbeOptions

	mu    sync.Mutex
	state map[string]*probeState // key = sourceID|host

	// guardTok 保存每个 (源,Host) 最近一次 Block 产生的 token。解除时
	// 必须用它精确匹配，旧探测不得清掉后来更新的屏蔽。
	guardTok map[store.GuardKey]store.GuardToken
}

// probeState 只是进程内的执行互斥标记。
//
// 调度时间与失败计数都在 registry_host_recovery 里（next_probe_at /
// retry_failures）。这里保留时间或退避就会重启归零，形成第二套时间源。
type probeState struct {
	// running 覆盖「已 claim、未 release」的整个探测生命周期。
	running bool
}

// 以下两个周期值仅为测试/离线构造的兜底，不是生产配置来源。
// 生产装配由 main.go 从 config.Probe 显式注入（D-CONFIG-4）。
const (
	fallbackHostProbeInterval = 6 * time.Hour
	fallbackHostProbeScan     = 30 * time.Second
)

func NewHostProbeRunner(o HostProbeOptions) *HostProbeRunner {
	if o.Interval <= 0 {
		o.Interval = fallbackHostProbeInterval
	}
	if o.Timeout <= 0 {
		o.Timeout = 25 * time.Second
	}
	if o.Concurrency <= 0 {
		o.Concurrency = 2
	}
	if o.PerNodeConcurrency <= 0 {
		o.PerNodeConcurrency = 2
	}
	if o.RecoveryTTL <= 0 {
		o.RecoveryTTL = store.RecoveryDefaultTTL
	}
	if o.ScanInterval <= 0 {
		o.ScanInterval = fallbackHostProbeScan
	}
	if o.Probe == nil {
		o.Probe = probe.ProbeRegistryHost
	}
	if o.Policies == nil {
		if o.Store != nil {
			o.Policies = store.NewStorePolicy(o.Store)
		} else {
			o.Policies = v2auth.OfficialPolicy{}
		}
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return &HostProbeRunner{o: o, state: map[string]*probeState{}}
}

// Run 启动周期扫描。第一条探测在启动后立即执行：未验证的源不该等到
// 下一个周期才拿到结论。
func (r *HostProbeRunner) Run(ctx context.Context) {
	// 生产装配必须注入与 Store 共享的 Guard：漏注入会让写库失败的源继续
	// 参与候选，等于关掉 fail-closed。这里 fail-fast，不静默降级。
	if r.o.Guard == nil {
		panic("HostProbeRunner: 未注入 RecoveryGuard，拒绝启动")
	}
	if r.o.Store == nil || r.o.Creds == nil {
		log.Printf("Host 探测未启用：缺少 Store 或凭据存储")
		return
	}
	r.reconcileRepos()
	r.Once(ctx)
	scan := time.NewTicker(r.o.ScanInterval)
	defer scan.Stop()
	recon := time.NewTicker(r.o.Interval)
	defer recon.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-scan.C:
			r.Once(ctx)
		case <-recon.C:
			// 仓库映射变化会让旧结论失效；这与到期扫描是两件事。
			r.reconcileRepos()
			r.Once(ctx)
		}
	}
}

// Once 跑一轮：物化过期结论、取任务、按并发执行、等同批结束。
// 供测试与手动触发。
//
// 顺序固定：统一 now → MaterializeExpired(now) → ListDueHostProbes(now)。
// 物化失败只记录并继续，不能让一轮探测因为状态维护失败而停摆。
func (r *HostProbeRunner) Once(ctx context.Context) {
	now := r.o.Now()

	exp := r.o.Expirer
	if exp == nil {
		exp = r.o.Store
	}
	if exp != nil {
		if n, err := exp.MaterializeExpired(now); err != nil {
			log.Printf("Host 恢复状态物化失败（继续本轮探测）: %v", err)
		} else if n > 0 {
			log.Printf("Host 恢复状态物化：%d 个源转为 expired", n)
		}
	}

	jobs, err := r.jobs(ctx, now)
	if err != nil {
		log.Printf("Host 探测队列生成失败: %v", err)
		return
	}
	sem := make(chan struct{}, r.o.Concurrency)
	// M2：每 Node 独立上限。map 只在启动 goroutine 前串行访问，无需加锁。
	nodeSem := make(map[int64]chan struct{})
	var wg sync.WaitGroup
	for _, j := range jobs {
		key := jobKey(j)
		if !r.claim(key) {
			continue
		}
		ns := nodeSem[j.SourceID]
		if ns == nil {
			ns = make(chan struct{}, r.o.PerNodeConcurrency)
			nodeSem[j.SourceID] = ns
		}
		// 超过该 Node 的本轮上限就跳过，留给下一轮扫描；不能用阻塞获取，
		// 否则一个 Endpoint 很多的 Node 会卡住后续其他 Node 的入队。
		select {
		case ns <- struct{}{}:
		default:
			r.release(key)
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(j HostProbeJob, ns chan struct{}) {
			defer wg.Done()
			defer func() { <-sem }()
			defer func() { <-ns }()
			r.runOne(ctx, j)
		}(j, ns)
	}
	wg.Wait()

	// Gauge 用 SQL 统计，不用内存推算：到期行不计，退避中的行才计。
	if r.o.Store == nil {
		return
	}
	if n, err := r.o.Store.CountRetryPending(now.Unix()); err == nil {
		metrics.SetHostProbeRetryPending(uint64(n))
	} else {
		log.Printf("统计重试中 Host 数失败: %v", err)
	}
}

// resolveProbeRepo 是 Host → 代表性仓库的统一解析入口。
// reconcileRepos 与 jobs 必须共用，避免对账和任务构造得出不同结论（D-RESOLVE）。
// 顺序：精确键优先；未命中且 Host 是受限 Artifact Registry 时回退 "*.pkg.dev"。
func (r *HostProbeRunner) resolveProbeRepo(host string) (string, bool) {
	h, err := registryhost.Normalize(host)
	if err != nil || h == "" {
		return "", false
	}
	if repo, ok := r.o.Repos[h]; ok && repo != "" {
		return repo, true
	}
	if repo, ok := r.o.Repos["*.pkg.dev"]; ok && repo != "" && registryhost.IsArtifactRegistry(h) {
		return repo, true
	}
	return "", false
}

// reconcileRepos 在启动时对账「结论是用哪个代表性仓库测出来的」。
// 仓库映射变了（含映射被删掉），旧结论立即失效：它可能只是另一个仓库
// 的性质，继续拿它选路等于没验证。
//
// 只清 registry_cap/path_mode，保留诊断与时间；也不动凭据代次，避免把
// 「探测输入变更」误报成「凭据变更」。
func (r *HostProbeRunner) reconcileRepos() {
	if r.o.Store == nil {
		return
	}
	rows, err := r.o.Store.ListHostCaps()
	if err != nil {
		log.Printf("对账探测仓库失败: %v", err)
		return
	}
	cleared := 0
	for _, x := range rows {
		if x.Cap == store.RegistryCapUnknown {
			continue
		}
		want, ok := r.resolveProbeRepo(x.RepoHost)
		var d probe.Diagnostics
		// 只有明确的 v2 诊断才算「有 repo」；v1 没有这个字段，未知版本
		// 更不能当成可信证据。
		hasRepo := json.Unmarshal([]byte(x.ProbeError), &d) == nil &&
			d.Version == probe.DiagnosticsVersion && d.Repo != ""
		if ok && hasRepo && d.Repo == probe.NormalizeRepo(want) {
			continue
		}
		done, err := r.o.Store.ResetHostCaps(x.SourceID, x.RepoHost, x.Cap)
		if err != nil {
			log.Printf("清除 %s（%s）旧结论失败: %v", x.Name, x.RepoHost, err)
			continue
		}
		if done {
			cleared++
		}
	}
	if cleared > 0 {
		log.Printf("代表性仓库已变更，清除 %d 条 Host 能力结论，等待重新探测", cleared)
	}
}

func (r *HostProbeRunner) jobs(ctx context.Context, now time.Time) ([]HostProbeJob, error) {
	var out []HostProbeJob
	switch {
	case r.o.JobsAt != nil:
		jobs, err := r.o.JobsAt(ctx, now)
		if err != nil {
			return nil, err
		}
		out = jobs
	case r.o.Jobs != nil:
		jobs, err := r.o.Jobs(ctx)
		if err != nil {
			return nil, err
		}
		out = jobs
	default:
		rows, err := r.o.Store.ListDueHostProbes(now.Unix())
		if err != nil {
			return nil, err
		}
		var missing []string
		seen := map[string]bool{}
		for _, x := range rows {
			repo, _ := r.resolveProbeRepo(x.RepoHost)
			if repo == "" {
				if !seen[x.RepoHost] {
					seen[x.RepoHost] = true
					missing = append(missing, x.RepoHost)
				}
				continue
			}
			out = append(out, HostProbeJob{
				SourceID:     x.SourceID,
				Host:         x.RepoHost,
				Gen:          x.Gen,
				PolicyGen:    x.PolicyGen,
				HasPolicyGen: true, // 生产调度：即使 PolicyGen=0 也明确表示已取得快照
				BaseURL:      x.BaseURL,
				Repo:         repo,
			})
		}
		if len(missing) > 0 {
			log.Printf("Host 探测缺少仓库配置，已跳过这些 Host: %v（用 probe.host_probe_repos 配置）", missing)
		}
	}
	out = r.filterAllowed(out)
	if r.o.EndpointProbe && r.o.Store != nil {
		eps, err := r.o.Store.ListDueEndpointProbes(now.Unix())
		if err != nil {
			return nil, err
		}
		for _, e := range eps {
			// Endpoint 级健康探测不受 multi_origin_hosts 调度白名单约束：
			// 该白名单决定「哪些 foreign Host 参与共识候选」，而 e.Host 是
			// Endpoint 的实际拨号域名（canonical_host，常为镜像域名），
			// 用调度白名单过滤会把绝大多数 Endpoint 探测直接丢弃，使
			// T61/T64 在生产成为死代码。SSRF/私网访问仍由 probe guard 管控。
			repo, _ := r.resolveProbeRepo(e.Host)
			if repo == "" {
				// Endpoint 级探测目标是连通性/TLS/challenge 诊断，不依赖该 Host
				// 的具体代表性仓库映射。未配置映射时退回通用探测仓库：即便得到
				// NAME_UNKNOWN，也会产出有效 TLS/挑战诊断写回 checks（T64 需要）。
				repo = defaultEndpointProbeRepo
			}
			out = append(out, HostProbeJob{
				SourceID: e.SourceID, Host: e.Host,
				EndpointID: e.EndpointID, EndpointGen: e.Gen, TLSServerName: e.TLSServerName,
				BaseURL: endpointProbeBaseURL(e), Repo: repo,
			})
		}
	}
	return out, nil
}

// filterAllowed 在探测执行前按 multi_origin_hosts 过滤任务。
// 关闭的 Host 不执行探测，也不会写入 recovery / 健康状态。
// nil 白名单表示未配置（测试兼容，允许全部）；非 nil 空切片拒绝全部。
func (r *HostProbeRunner) filterAllowed(in []HostProbeJob) []HostProbeJob {
	if r.o.AllowedHosts == nil {
		return in
	}
	out := in[:0]
	for _, j := range in {
		if registryhost.Match(r.o.AllowedHosts, j.Host) {
			out = append(out, j)
		}
	}
	return out
}

// defaultEndpointProbeRepo 是 Endpoint 级探测在 Host 未配置代表性仓库时的
// 通用回退仓库；只用于取得 v2 challenge/TLS 诊断，不代表该仓库一定存在。
const defaultEndpointProbeRepo = "library/alpine:latest"

func jobKey(j HostProbeJob) string {
	if j.EndpointID > 0 {
		// Endpoint 作业以 (node, endpoint) 为互斥键：同一 Host 上不同端口/
		// 路径的多个 Endpoint 必须能并发探测，不能互相顶掉。
		return j.Host + "|" + itoa(j.SourceID) + "|ep:" + itoa(j.EndpointID)
	}
	return j.Host + "|" + itoa(j.SourceID)
}

// endpointProbeBaseURL 用 Endpoint 的规范化 origin 作为探测基址，
// 保留显式端口（如 https://host:8443）；Origin 缺失时回退到 scheme://host[:port]。
func endpointProbeBaseURL(e store.DueEndpointProbe) string {
	if e.Origin != "" {
		return e.Origin
	}
	if e.Port > 0 {
		return e.Scheme + "://" + e.Host + ":" + itoa(int64(e.Port))
	}
	return e.Scheme + "://" + e.Host
}

func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return string(b[i:])
}

// claim 只做进程内互斥：同一 (source, host) 已有执行在跑时返回 false。
// 「该不该探」由 registry_host_recovery.next_probe_at 决定，这里不再看时间。
func (r *HostProbeRunner) claim(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if st := r.state[key]; st != nil && st.running {
		return false
	}
	r.state[key] = &probeState{running: true}
	return true
}

// release 只清理执行状态。下一次到期时间已由数据库决定；这里绝不
// 再算时间，否则重启前后会出现两套退避。
func (r *HostProbeRunner) release(key string) {
	r.mu.Lock()
	delete(r.state, key)
	r.mu.Unlock()
}

// retryReason 区分「为什么没提交成功」。它只决定调度、Guard 与指标，
// 不参与六态派生。
type retryReason int

const (
	retryNone retryReason = iota
	retryCredentialPending
	retryLocalExecution
	retryCommitFailed
	retryOutcomeInconsistent
	retryStaleSnapshot
	retryCanceled
)

// schedules 表示该原因是否需要持久化下一次到期时间。
// stale 靠代次稳定后自然重探，cancel 是 Runner 关闭，两者都不写调度：
// 旧代次的结果不能参与新代次的调度。
func (x retryReason) schedules() bool {
	switch x {
	case retryCredentialPending, retryLocalExecution, retryCommitFailed, retryOutcomeInconsistent:
		return true
	}
	return false
}

// metric 返回封闭标签值，供 A2-2 指标使用。
func (x retryReason) metric() string {
	switch x {
	case retryCredentialPending:
		return "credential_pending"
	case retryLocalExecution:
		return "local_execution"
	case retryCommitFailed:
		return "commit_failed"
	case retryOutcomeInconsistent:
		return "outcome_inconsistent"
	}
	return "other"
}

func (r *HostProbeRunner) runOne(parent context.Context, j HostProbeJob) {
	key := jobKey(j)
	defer r.release(key)

	// Endpoint 级作业是匿名连通性/TLS 诊断，不读官方凭据；且 Endpoint
	// 地址可能是 IPv6/IPv4 字面量，不是合法的 Registry Host，不能拿它
	// 去查 registry_host_gen（否则会被拒绝并在探测前直接返回）。
	var gen int64
	var digest string
	if j.EndpointID == 0 {
		var err error
		gen, digest, err = r.o.Store.HostGenState(j.Host)
		if err != nil {
			log.Printf("读取 %s 凭据代次失败: %v", j.Host, err)
			r.scheduleRetry(j, j.Gen, retryLocalExecution)
			return
		}
	}
	snap := secret.Snapshot{
		Host:          j.Host,
		Generation:    gen,
		Digest:        digest,
		HasCredential: secret.HasCredentialDigest(j.Host, digest),
	}

	ctx, cancel := context.WithTimeout(parent, r.o.Timeout)
	defer cancel()
	out := r.o.Probe(ctx, probe.RegistryHostProbe{
		BaseURL: j.BaseURL,
		Host:    j.Host,
		Repo:    j.Repo,
		Tag:     j.Tag,
		Snapshot: v2auth.CredentialSnapshot{
			Host:       snap.Host,
			Generation: snap.Generation,
			Digest:     snap.Digest,
			Credentials: v2auth.Credentials{
				Username:    snap.Credential.Username,
				Password:    snap.Credential.Password,
				TokenMethod: snap.Credential.TokenMethod,
				TokenAuth:   snap.Credential.TokenAuth,
			},
		},
		SourceID:      j.SourceID,
		Policy:        r.o.Policies,
		EndpointMode:  j.EndpointID > 0,
		TLSServerName: j.TLSServerName,
		Timeout:       r.o.Timeout,
	})

	// O1 优先于 O4：取消后的结果不参与任何分类，连「矛盾结果」的屏蔽
	// 与退避都不做 —— 那是给真实结果准备的副作用。
	if parent.Err() != nil {
		return
	}

	capv, mode, note, err := out.StoreFields()
	if err != nil {
		// 本地聚合结果违反了数据不变量：既不提交也不计数，
		// 但必须屏蔽并退避 —— Block 不阻止 Runner 再来一次。
		log.Printf("Host %s 探测结果自相矛盾，拒绝写库: %v", j.Host, err)
		r.blockRoute(j, snap.Generation)
		r.invalidateRoutes()
		r.scheduleRetry(j, snap.Generation, retryOutcomeInconsistent)
		return
	}

	// 提交边界（第二次检查）：覆盖 StoreFields 执行期间发生的取消。
	// 只判断 Runner/上层生命周期；Probe 子 Context 超时属于真实探测失败，
	// parent 仍然有效，必须照常提交。这不是原子的取消保证。
	if parent.Err() != nil {
		return
	}

	// Stage C：Endpoint 级作业走 (id,gen) CAS 的独立写回，不触碰 Host 能力表。
	if j.EndpointID > 0 {
		// 从支撑结论的路径取 HTTP 码；TLS/DNS 诊断在 PathOutcome 内，
		// 本阶段不臆造独立字段（Endpoint TLS/DNS 独立探测属后续增量）。
		epHTTP := out.Native.HTTPCode
		// T64：TLS 校验失败必须被记录，选择/候选侧据此排除该 Endpoint。
		// 只认明确的 transport=tls 传输错误；capUnknown/capNo/auth_error/
		// content_mismatch 都不是 TLS 失败，不能误写 tls_ok=0。
		tlsOK := out.Transport != "tls"
		// 健康判据（T61）：Endpoint 级只判「网络传输可用性」，不判
		// Registry 仓库/能力。cap!=Yes 可能只是 NAME_UNKNOWN、401 challenge
		// 或 ghcr/git 代理协议差异，属于正常可达；只有明确的传输类错误
		// （dns/connect/timeout/tls）才计失败，避免 3 次后误排除正常源。
		transportFail := out.Reason == probe.ReasonTransportError
		epRes, epErr := r.o.Store.CommitEndpointProbe(store.EndpointProbeCommit{
			NodeID: j.SourceID, EndpointID: j.EndpointID, Gen: j.EndpointGen,
			OK: !transportFail, At: r.o.Now().Unix(),
			TLSOK: tlsOK, HTTPCode: epHTTP, ErrorText: note,
		})
		if epErr != nil || epRes != store.EndpointProbeCommitted {
			log.Printf("写回 Endpoint %d 探测结果失败: res=%v err=%v", j.EndpointID, epRes, epErr)
			r.invalidateRoutes()
			return
		}
		r.invalidateRoutes()
		return
	}

	// 一次事务写回 cap / scoped 健康 / recovery。gen 与 digest 都来自
	// 探测起点的快照，事务内只做相等校验，不重新读取当前代次。
	res, err := r.o.Store.CommitHostProbe(store.HostProbeCommit{
		SourceID:      j.SourceID,
		Host:          j.Host,
		Cap:           capv,
		PathMode:      mode,
		Reason:        out.Reason,
		Transport:     out.Transport,
		At:            r.o.Now().Unix(),
		ErrText:       note,
		Gen:           snap.Generation,
		CredDigest:    snap.Digest,
		HasCredential: snap.HasCredential,
		PolicyGen:     j.PolicyGen,
		HasPolicyGen:  j.HasPolicyGen,
		TTL:           r.o.RecoveryTTL,
	})
	if err != nil {
		// 写库失败 = 本次结果无法确认：屏蔽该源直到下一次独立探测成功提交。
		// 数据库重试成功也不解除屏蔽。
		log.Printf("写回 %s 能力失败: %v", j.Host, err)
		r.blockRoute(j, snap.Generation)
		r.invalidateRoutes()
		r.scheduleRetry(j, snap.Generation, retryCommitFailed)
		return
	}
	switch res {
	case store.HostCapsCommitted:
		// 成功提交也可能改变资格（ok→unsupported、路径模式变化等），
		// 先失效原始候选缓存，再解除本次对应的屏蔽。
		r.invalidateRoutes()
		r.unblockRoute(j)
		if out.Cap == probe.CapYes {
			log.Printf("Host %s 验证通过（%s）", j.Host, out.Selected)
		}
	case store.HostCapsStaleSnapshot:
		// 整笔拒绝：cap、scoped、recovery 都没有写入。不写调度，
		// 下一轮扫描重新取快照即可。
		r.scheduleRetry(j, snap.Generation, retryStaleSnapshot)
	case store.HostCapsSourceChanged:
		// 源已换 Host：下一轮按新归属重新入队。
	case store.HostCapsSourceUnavailable:
		// 归档或删除：不再重排。
	}
}

// scheduleRetry 把可重试的执行失败写进数据库。写失败或被 CAS 拒绝时
// 什么也不做：该行保持到期，下一轮 30s 扫描会重新尝试，上界是扫描节拍。
func (r *HostProbeRunner) scheduleRetry(j HostProbeJob, gen int64, why retryReason) {
	if !why.schedules() {
		return
	}
	rej, delay, err := r.o.Store.ScheduleHostProbeRetryClassified(store.HostProbeRetry{
		SourceID: j.SourceID,
		Host:     j.Host,
		Gen:      gen,
		At:       r.o.Now().Unix(),
	})
	if err != nil {
		metrics.HostProbeRetryRejected(string(store.RetryRejectDBError))
		log.Printf("安排 %s 重试失败（下一轮扫描重试）: %v", j.Host, err)
		return
	}
	if rej != store.RetryWritten {
		metrics.HostProbeRetryRejected(string(rej))
		log.Printf("安排 %s 重试被拒绝（%s）：代次/归属/到期条件已变", j.Host, rej)
		return
	}
	metrics.HostProbeRetryScheduled(why.metric())
	metrics.HostProbeRetryDelay(delay)
}

// routeKey 是 Host 探测在 Guard 里的键：同一 Host 的不同源互不影响。
func routeKey(j HostProbeJob) store.GuardKey {
	return store.GuardKey{SourceID: j.SourceID, Family: "registry", Scope: j.Host}
}

func (r *HostProbeRunner) blockRoute(j HostProbeJob, gen int64) {
	if r.o.Guard == nil {
		return
	}
	key := routeKey(j)
	tok := r.o.Guard.Block(key, gen)
	r.mu.Lock()
	if r.guardTok == nil {
		r.guardTok = make(map[store.GuardKey]store.GuardToken)
	}
	r.guardTok[key] = tok
	r.mu.Unlock()
}

// unblockRoute 只在当前 Guard 条目仍是我们记录的 token 时解除。
// 旧代次/旧序号的 token 不得清除后来更新的屏蔽。
func (r *HostProbeRunner) unblockRoute(j HostProbeJob) {
	if r.o.Guard == nil {
		return
	}
	key := routeKey(j)
	r.mu.Lock()
	tok, ok := r.guardTok[key]
	r.mu.Unlock()
	if !ok {
		return
	}
	if !r.o.Guard.UnblockIfMatch(key, tok) {
		return
	}
	r.mu.Lock()
	if cur, still := r.guardTok[key]; still && cur == tok {
		delete(r.guardTok, key)
	}
	r.mu.Unlock()
}

func (r *HostProbeRunner) invalidateRoutes() {
	if r.o.Invalidate != nil {
		r.o.Invalidate()
	}
}
