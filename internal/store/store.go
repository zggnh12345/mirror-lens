// Package store persists sources, probes, settings and sessions.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite"

	"github.com/zggnh12345/mirror-lens/internal/registryhost"
	"github.com/zggnh12345/mirror-lens/internal/store/schema"
)

// 能力标记：-1 还没测过，0 不支持，1 支持
const (
	CapUnknown = -1
	CapNo      = 0
	CapYes     = 1
)

type Source struct {
	ID      int64  `json:"id"`
	BaseURL string `json:"base_url"`
	Name    string `json:"name"`
	// SiteName 站点展示名（品牌名），来源链见 discover.SiteNameFor：
	// 状态页 data-name → 状态 JSON name → 内置种子手写映射 → 未知。
	// 与 Name 分开：Name 是用户可改的备注名，SiteName 只由来源链写入。
	SiteName string `json:"site_name"`
	Origin   string `json:"origin"` // seed | discovered | manual
	Enabled  bool   `json:"enabled"`
	Status   string `json:"status"` // pending | usable | degraded | dead | blocked | archived
	Note     string `json:"note"`
	// CreateInitialEndpoint=true 时，AddSource 在同一事务内创建初始
	// Endpoint（3.5.27 面板建源入口）。默认 false 保持 3.5.26 内部调用/
	// 测试与迁移路径的 0-Endpoint 等价性，origin 直接取 base_url 原字节，
	// 不重新规范化，避免破坏 Stage E2 的字节等价语义。
	CreateInitialEndpoint bool `json:"-"`
	// AdditionalEndpoints 与 CreateInitialEndpoint 搭配使用：同一事务内
	// 再创建 1..N 个 Endpoint（HTTP 双 IP 的第二个地址），元素为完整 origin。
	AdditionalEndpoints []string `json:"-"`
	// StatusAt 进入当前状态的时间，StatusReason 原因。
	// 只在状态变化时更新，归档/清理靠它判断「坏了多久」。
	StatusAt     int64  `json:"status_at"`
	StatusReason string `json:"status_reason"`
	// ProbeAt 最近一次探测尝试的时间；死源/封禁源靠它做低频恢复探测。
	ProbeAt int64 `json:"probe_at"`

	// 信任标记：勾上后私有请求（带 PAT）会发给这个源，多站竞速。
	Trusted bool `json:"trusted"`

	// 以下 Registry 字段均为 source_host_caps 的派生 JSON，不落库；
	// 14c 起唯一持久化事实只有 source_host_caps。
	DockerCap int `json:"docker_cap"`
	GithubCap int `json:"github_cap"`
	// GhcrCap 单独记：ghcr.io 的镜像源（ghcr.nju.edu.cn 等）只代 ghcr，
	// 不做 docker hub 也不做 github 前缀代理。
	GhcrCap int `json:"ghcr_cap"`
	// GhcrPrefix 标记该源代 ghcr 时的路径格式：true = 带 ghcr.io 前缀
	// （mirror-lens 同款 /v2/ghcr.io/<repo>，如 gp.zzgg.eu.org），
	// false = 裸格式 /v2/<repo>（ghcr.nju.edu.cn 等官方换域名站）。
	// 探测时两种都试，据此写回；调度回源时按它拼路径。
	GhcrPrefix bool `json:"ghcr_prefix"`

	// RepoHost 是兼容展示用的主 Host（由 caps 中首个 Foreign Host 派生）；
	// 14c 起一个源可以同时有多个 Host，真实关系以 Hosts/source_host_caps 为准。
	RepoHost string `json:"repo_host"`
	// RegistryCap 是该源对 RepoHost 的能力三态派生值，不落库。
	RegistryCap  int    `json:"registry_cap"`
	RegistryPath string `json:"registry_path_mode"` // native | host_prefix
	// RegistryProbeAt/RegistryProbeError 只由独立 Host Probe 写入，
	// 不得混进 probe_at（后者是旧协议族探测的字段）。
	RegistryProbeAt    int64  `json:"registry_probe_at"`
	RegistryProbeError string `json:"registry_probe_error"`
	// Hosts 是 14c 的 Source × Host 能力矩阵；旧字段只为 UI 兼容派生。
	Hosts []SourceHost `json:"hosts,omitempty"`
	// RegistryIdentity 是派生值，不落库：存在 Registry Host 即 identified；
	// 空 Host + GitHub 能力为 not_applicable；其余空 Host 为 unclassified。
	// 保留 JSON 字段是为了 API/UI 兼容，真实事实在 source_host_caps。
	RegistryIdentity string `json:"registry_identity_state"`
	// GitCap 单独记：前缀代理能代 raw/release，不代表支持 git smart HTTP。
	// 默认 0（不确定），实测通过后置 1。
	GitCap int `json:"git_cap"`

	// Preferred 用户手动指定的优先源，调度时排在同等可用性的源前面。
	Preferred bool `json:"preferred"`

	// GroupID 所属分组（0=未分组）。GroupRank 是分组的优先级，越小越先试；
	// 两者都参与调度排序，见 scheduler.Candidate。
	GroupID   int64  `json:"group_id"`
	GroupName string `json:"group_name,omitempty"`
	GroupRank int    `json:"group_rank,omitempty"`

	CreatedAt int64 `json:"created_at"`

	// 每种类型最近一次检测结果
	Last map[string]*Check `json:"last,omitempty"`
	// 每种类型 24h 可用率，-1 表示无数据
	Uptime map[string]float64 `json:"uptime,omitempty"`
	// 每种类型 24h 延迟 P95（毫秒，只算成功样本）；0 表示样本不足
	P95 map[string]int64 `json:"p95_ms,omitempty"`
	// 每种类型 24h 上游 429 占比（0~1）。分母只算 code 100–599 的真实响应，
	// DNS/连接失败/超时无响应不进分母。样本不足时给 null 而非 0。
	Rate429 map[string]*float64 `json:"rate429,omitempty"`
	// 每种类型的可信度及证据（近 7 天）
	Trust map[string]Trust `json:"trust,omitempty"`

	// Recent 最近 N 次探测摘要（时间升序，最多 RecentN 条），由 /api/sources 批量填充。
	// 单独放字段而不是让前端逐源拉 /api/series/{id}：100+ 个源会变成 100+ 个请求。
	Recent []RecentPoint `json:"recent,omitempty"`

	// EndpointAggregate 是 Node 下所有 enabled Endpoint 的聚合状态（T87/T112）：
	// available | partial | abnormal | unknown | disabled。与旧 status 字段
	// （协议族探测状态）分层，不覆盖也不伪造旧字段。
	EndpointAggregate string `json:"endpoint_aggregate,omitempty"`
}

// Kinds 返回该源被确认支持的加速类型。
func (s Source) Kinds() []string {
	var out []string
	if s.DockerCap == CapYes {
		out = append(out, "docker")
	}
	if s.GithubCap == CapYes {
		out = append(out, "github")
	}
	return out
}

// Supports 该类型是否已被确认可用。
func (s Source) Supports(kind string) bool {
	switch kind {
	case "docker":
		return s.DockerCap == CapYes
	case "ghcr":
		return s.GhcrCap == CapYes
	case "github":
		return s.GithubCap == CapYes
	}
	return false
}

type Check struct {
	ID         int64  `json:"id"`
	SourceID   int64  `json:"source_id"`
	EndpointID int64  `json:"endpoint_id"`
	Kind       string `json:"kind"`
	TS         int64  `json:"ts"`
	Tier       int    `json:"tier"`
	OK         bool   `json:"ok"`
	LatencyMS  int64  `json:"latency_ms"`
	SpeedKBps  int64  `json:"speed_kbps"`
	Digest     string `json:"digest"`
	DigestOK   int    `json:"digest_ok"` // -1 未知 0 不一致 1 一致
	BlobOK     int    `json:"blob_ok"`   // layer 字节：-1 未校验 0 不符 1 一致
	TTFBMS     int64  `json:"ttfb_ms"`   // 首字节耗时；0 表示这次没测
	TLSOK      bool   `json:"tls_ok"`
	CertDays   int    `json:"cert_days"`
	HTTPCode   int    `json:"http_code"`
	Error      string `json:"error"`
}

// DB 仅用于测试夹具和离线工具访问底层连接；业务代码不要绕过 Store 方法。
func (s *Store) DB() *sql.DB { return s.db }

type Store struct {
	db *sql.DB

	// guard 是路由层的 fail-closed 屏蔽集（见 guard.go）。只在进程装配点
	// 注入一次；生产路径为 nil 必须在启动时失败，不能静默不过滤。
	guard       *RecoveryGuard
	recoveryTTL time.Duration
	clock       func() time.Time

	// 审计走单条后台通道：登录爆破时每个失败都同步写库会把写锁打满，
	// 所以宁可丢几条事件，也不让审计拖慢认证。
	//
	// 启动由 Open 显式触发，不挂在「第一次写事件」上：否则进程启动后
	// 若一直没人动面板，过期清理要等到第一条事件才跑。
	auditMu      sync.Mutex
	auditCh      chan AuditEvent
	auditStop    chan struct{}
	auditDone    chan struct{}
	auditStarted bool
	auditStopped bool

	// multiEPCheckedNano/multiEPValue 缓存「是否存在多 Endpoint Node」的判定，
	// 避免每次候选查询都为单 Endpoint 用户付相关子查询（G6）。200ms 内
	// 复用结果；Endpoint 管理变更后最迟 200ms 生效。
	multiEPCheckedNano atomic.Int64
	multiEPValue       atomic.Bool
}

// Ready 做一次「真能写」的轻量检查：抢写锁、空更新、回滚。
// 不用 PingContext：只读挂载、磁盘满、WAL 损坏下 Ping 照样通，写缓存才失败。
func (s *Store) Ready(ctx context.Context) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	// 回滚用 Background，避免被 ctx 取消导致锁不放。
	defer conn.ExecContext(context.Background(), "ROLLBACK")
	_, err = conn.ExecContext(ctx, "UPDATE settings SET value = value WHERE key = 'schema_version'")
	return err
}

func Open(path string) (*Store, error) {
	// foreign_keys 必须显式打开，否则 checks 的 ON DELETE CASCADE 失效，
	// 删源后检测记录会留成孤儿。
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // modernc/sqlite: 单写者最稳
	s := &Store{db: db, recoveryTTL: RecoveryDefaultTTL, clock: time.Now}
	// 运行时不迁移、不补列、不回填。空库按 Canonical DDL 新建；非空库必须
	// 已由离线工具升级并写入 schema_meta，否则拒绝启动。旧二进制没有
	// schema_meta 检查，因此发布流程禁止用旧二进制打开新库；回滚时恢复
	// pre-3.5.6 数据库副本和原 secret.key，而不是让旧二进制直接读新库。
	empty, err := schema.IsEmpty(db)
	if err != nil {
		return nil, err
	}
	if empty {
		if err := schema.EnsureFresh(db, "fresh"); err != nil {
			return nil, err
		}
	} else if _, err := schema.Verify(db); err != nil {
		return nil, err
	}
	// 启动时验证可写：bind mount 权限不对时，SQLite 能读能建表，
	// 却在首次写检测记录时才失败，会静默几分钟。测试表必须用完即删，
	// 不能把 _writable 留在 Canonical 库里。
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS _writable(x INTEGER);
		INSERT INTO _writable(x) VALUES(1); DELETE FROM _writable;
		DROP TABLE IF EXISTS _writable;`); err != nil {
		return nil, fmt.Errorf("数据目录不可写（%v）：容器内以 uid 10001 运行，请先 chown -R 10001:10001 挂载目录，或改用 named volume", err)
	}
	s.startAuditor()
	return s, nil
}

// Close 先停审计再关库：反过来的话，队列里剩下的事件会往一个已关闭的
// *sql.DB 上写，既丢记录又刷一堆错误日志。
func (s *Store) Close() error {
	s.stopAuditor()
	return s.db.Close()
}

const srcCols = `id,base_url,name,origin,enabled,status,note,github_cap,git_cap,preferred,status_at,status_reason,probe_at,created_at,site_name,group_id,trusted`

const checkCols = `id,source_id,kind,ts,tier,ok,latency_ms,speed_kbps,digest,digest_ok,blob_ok,ttfb_ms,tls_ok,cert_days,http_code,error`

func scanSource(sc interface{ Scan(...any) error }) (Source, error) {
	var x Source
	err := sc.Scan(&x.ID, &x.BaseURL, &x.Name, &x.Origin, &x.Enabled, &x.Status, &x.Note,
		&x.GithubCap, &x.GitCap, &x.Preferred, &x.StatusAt, &x.StatusReason, &x.ProbeAt, &x.CreatedAt, &x.SiteName, &x.GroupID, &x.Trusted)
	x.RegistryIdentity = deriveRegistryIdentity(x)
	return x, err
}

// deriveRegistryIdentity 只从持久化事实推导身份，不读取旧的身份列。
// 空 repo_host 永远表示没有 Registry 归属；只有“纯 GitHub”源才标 not_applicable：
// Docker/GHCR 能力未知或为 yes 时不能冒充 GitHub-only。
func deriveRegistryIdentity(x Source) string {
	if x.RepoHost != "" {
		return IdentityIdentified
	}
	if x.GithubCap == CapYes && x.DockerCap == CapNo && x.GhcrCap != RegistryCapYes {
		return IdentityNotApplicable
	}
	return IdentityUnclassified
}

func (s *Store) ListSources() ([]Source, error) {
	rows, err := s.db.Query(`SELECT ` + srcCols + ` FROM sources WHERE retired=0 ORDER BY CASE status WHEN 'usable' THEN 0 WHEN 'degraded' THEN 1 WHEN 'pending' THEN 2 WHEN 'dead' THEN 3 WHEN 'blocked' THEN 4 WHEN 'archived' THEN 5 ELSE 6 END, preferred DESC, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Source
	for rows.Next() {
		x, err := scanSource(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.attachSourceCaps(out); err != nil {
		return nil, err
	}
	since := time.Now().Add(-24 * time.Hour).Unix()
	// 每个源两种类型各查一次 LastCheck + uptime 就是 372 条 SQL（93 源 × 2 × 2），
	// 单连接串行时整轮接近 100ms，而面板每 15 秒就要拉一次。
	// 这里把「最近一条」prepare 成两条语句复用，uptime 合成一条聚合。
	type key struct {
		id   int64
		kind string
	}
	lastT2, err := s.db.Prepare(`SELECT ` + checkCols + ` FROM checks
		WHERE source_id=? AND kind=? AND tier>=2 ORDER BY ts DESC, id DESC LIMIT 1`)
	if err != nil {
		return nil, err
	}
	defer lastT2.Close()
	lastAny, err := s.db.Prepare(`SELECT ` + checkCols + ` FROM checks
		WHERE source_id=? AND kind=? ORDER BY ts DESC, id DESC LIMIT 1`)
	if err != nil {
		return nil, err
	}
	defer lastAny.Close()

	uptimes := map[key]float64{}
	urows, err := s.db.Query(`SELECT source_id,kind,COUNT(*),COALESCE(SUM(ok),0)
		FROM checks WHERE ts>=? AND tier>=2 GROUP BY source_id,kind`, since)
	if err != nil {
		return nil, err
	}
	for urows.Next() {
		var k key
		var total, ok int64
		if err := urows.Scan(&k.id, &k.kind, &total, &ok); err == nil && total > 0 {
			uptimes[k] = float64(ok) / float64(total)
		}
	}
	urows.Close()

	for i := range out {
		out[i].Last = map[string]*Check{}
		out[i].Uptime = map[string]float64{}
		for _, k := range []string{"docker", "github"} {
			// 优先取真实校验（tier>=2）的一条，没有才回退到存活探测，
			// 与原先 ORDER BY (tier>=2) DESC 的语义一致。
			c, err := scanCheckRow(lastT2.QueryRow(out[i].ID, k))
			if err == nil && c == nil {
				c, err = scanCheckRow(lastAny.QueryRow(out[i].ID, k))
			}
			if err == nil && c != nil {
				out[i].Last[k] = c
			}
			if v, ok := uptimes[key{out[i].ID, k}]; ok {
				out[i].Uptime[k] = v
			} else {
				out[i].Uptime[k] = -1
			}
		}
	}

	// P95 一次查完再分桶，逐源查会变成 N 条 SQL。
	// 只算成功样本：失败样本的「延迟」是超时时间，混进去量的是耐心不是速度。
	samples := map[key][]int64{}
	prows, err := s.db.Query(`SELECT source_id,kind,latency_ms FROM checks
		WHERE ts>=? AND tier>=2 AND ok=1 AND latency_ms>0`, since)
	if err == nil {
		for prows.Next() {
			var k key
			var ms int64
			if err := prows.Scan(&k.id, &k.kind, &ms); err == nil {
				samples[k] = append(samples[k], ms)
			}
		}
		prows.Close()
	}
	for i := range out {
		out[i].P95 = map[string]int64{}
		for _, k := range []string{"docker", "github"} {
			out[i].P95[k] = p95(samples[key{out[i].ID, k}])
		}
	}

	// 限流比例：同一窗口内该源的 429 占比。分母只数真实响应，且排除中性结果：
	// code=0（DNS/连接/超时）不算，404/410（没这个文件）、401/403（没资格问）也不算——
	// 它们不是限流，算进分母只会把比率稀释成一个好看的数字。
	type rate struct{ all, c429 int64 }
	rates := map[key]*rate{}
	erows, err := s.db.Query(`SELECT source_id,kind,COUNT(*),SUM(code=429) FROM source_events
		WHERE ts>=? AND code BETWEEN 100 AND 599
		  AND code NOT IN (401,403,404,410) GROUP BY source_id,kind`, since)
	if err == nil {
		for erows.Next() {
			var k key
			var r rate
			if err := erows.Scan(&k.id, &k.kind, &r.all, &r.c429); err == nil {
				rates[k] = &r
			}
		}
		erows.Close()
	}
	for i := range out {
		out[i].Rate429 = map[string]*float64{}
		for _, k := range []string{"docker", "github"} {
			// 两种类型都给出键：无有效样本时是 null，不是缺字段。
			out[i].Rate429[k] = nil
			if r := rates[key{out[i].ID, k}]; r != nil && r.all >= min429Samples {
				v := float64(r.c429) / float64(r.all)
				out[i].Rate429[k] = &v
			}
		}
	}

	// 可信度按类型算，窗口口径与延迟、限流一致。
	for _, k := range []string{"docker", "github"} {
		tm, err := s.trustMap(k, time.Now())
		if err != nil {
			return nil, err
		}
		for i := range out {
			if out[i].Trust == nil {
				out[i].Trust = map[string]Trust{}
			}
			t := tm[out[i].ID]
			t.Level = trustLevel(t)
			out[i].Trust[k] = t
		}
	}
	if err := s.attachGroups(out); err != nil {
		return nil, err
	}
	return out, nil
}

// min429Samples 报限流比例的最小样本数：十次里两次 429 说明不了什么，
// 写成 20% 会让人立刻停掉一台好源。
const min429Samples = 20

// minP95Samples 出 P95 的最小样本数：三个样本的 95 分位就是最大值，
// 标成 P95 会让人误以为有统计意义。
const minP95Samples = 5

// p95 用 nearest-rank 算第 95 百分位；样本不足返回 0。
func p95(v []int64) int64 {
	if len(v) < minP95Samples {
		return 0
	}
	sort.Slice(v, func(i, j int) bool { return v[i] < v[j] })
	idx := (len(v)*95 + 99) / 100 // ceil(0.95*n)
	if idx < 1 {
		idx = 1
	}
	return v[idx-1]
}

func (s *Store) GetSource(id int64) (*Source, error) {
	x, err := scanSource(s.db.QueryRow(`SELECT `+srcCols+` FROM sources WHERE id=?`, id))
	if err != nil {
		return nil, err
	}
	list := []Source{x}
	if err := s.attachSourceCaps(list); err != nil {
		return nil, err
	}
	return &list[0], nil
}

func (s *Store) ByURL(baseURL string) (*Source, error) {
	x, err := scanSource(s.db.QueryRow(`SELECT `+srcCols+` FROM sources WHERE base_url=?`, baseURL))
	if err != nil {
		return nil, err
	}
	list := []Source{x}
	if err := s.attachSourceCaps(list); err != nil {
		return nil, err
	}
	return &list[0], nil
}

func (s *Store) AddSource(x Source) (int64, error) {
	if x.Origin == "" {
		x.Origin = "manual"
	}
	if x.Status == "" {
		x.Status = "pending"
	}
	if x.CreatedAt == 0 {
		x.CreatedAt = time.Now().Unix()
	}
	if x.DockerCap == 0 && x.GithubCap == 0 {
		x.DockerCap, x.GithubCap = CapUnknown, CapUnknown
	}
	// ghcr 维度同样：未显式设置（零值）当未知，交给探测识别。
	if x.GhcrCap == 0 {
		x.GhcrCap = CapUnknown
	}
	// 3.5.6 Canonical 语义：
	//   - 显式 Host：按 Host 归属；
	//   - 纯 GHCR：ghcr.io；
	//   - 仅 GitHub：Host 保持空（not_applicable）；
	//   - 能力未知且没有显式 Host：Host 保持空（unclassified），不能把未知类型
	//     无条件当成 Docker Hub；手工新增入口如需 Hub 默认，应由调用方显式写入
	//     docker.io（api 层已经这样做）。
	if x.RepoHost == "" {
		if x.GhcrCap == RegistryCapYes && x.DockerCap != RegistryCapYes {
			x.RepoHost = "ghcr.io"
		} else if x.DockerCap == RegistryCapYes || x.GithubCap == CapNo {
			// 有 Docker 能力，或明确不是 GitHub 源：默认 Hub。
			x.RepoHost = "docker.io"
		}
	}
	host, err := registryhost.Check(x.RepoHost)
	if err != nil {
		return 0, err
	}
	x.RepoHost = host
	if host == "docker.io" && x.DockerCap == RegistryCapUnknown {
		x.DockerCap = RegistryCapYes
	}
	if host == "ghcr.io" {
		if x.GhcrCap == RegistryCapUnknown {
			x.GhcrCap = RegistryCapYes
		}
		if x.DockerCap == RegistryCapUnknown {
			x.DockerCap = RegistryCapNo
		}
	}
	if x.RegistryCap == 0 {
		x.RegistryCap = CapUnknown
	}
	if x.RegistryCap == RegistryCapYes && x.RegistryPath == "" {
		// 旧调用方只给 cap 不给 path；AddSource 的兼容默认是 native。
		x.RegistryPath = PathNative
	}
	if x.StatusAt == 0 {
		x.StatusAt = x.CreatedAt
	}
	// 源与 recovery 行必须同一事务落库：只建源不建 recovery，会让新源在
	// 「cap 未知但 recovery 缺失」状态下被 §6 的到期查询反复漏掉。
	ctx := context.Background()
	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	committed := false
	defer func() {
		if !committed {
			rollbackConn(ctx, conn)
		}
	}()
	res, err := conn.ExecContext(ctx, `INSERT OR IGNORE INTO sources(base_url,name,site_name,origin,enabled,status,note,github_cap,git_cap,preferred,status_at,created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		x.BaseURL, x.Name, x.SiteName, x.Origin, x.Enabled, x.Status, x.Note, x.GithubCap, x.GitCap, x.Preferred, x.StatusAt, x.CreatedAt)
	if err != nil {
		return 0, err
	}
	// INSERT OR IGNORE 时 LastInsertId 返回上次的 rowid，
	// 得用 RowsAffected 判断是否真的写入。
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, ErrExists
	}
	id, _ := res.LastInsertId()
	// 归属 Host 的源立即进入待探测集合：gen 取该 Host 当前代次，
	// 没有代次行时按 0（与 CommitHostProbe 的缺行规则一致）。
	// 空 Host（历史 Docker Hub）、docker.io 与 ghcr.io 不参与 Host 探测，不建行。
	if x.RepoHost != "" && x.RepoHost != "ghcr.io" && x.RepoHost != "docker.io" {
		now := time.Now().Unix()
		if _, err := conn.ExecContext(ctx, `INSERT INTO registry_host_recovery
(source_id, family, scope, state, gen, last_probe_at, last_success_at, next_probe_at, rec_failures, retry_failures, last_error, updated_at)
VALUES(?, 'registry', ?, 'initial', COALESCE((SELECT gen FROM registry_host_gen WHERE host=?), 0), 0, 0, ?, 0, 0, '', ?)
ON CONFLICT(source_id, endpoint_id, family, scope) DO UPDATE SET
  state='initial', gen=excluded.gen, last_probe_at=0,
  next_probe_at=excluded.next_probe_at, rec_failures=0, retry_failures=0, last_error='',
  updated_at=excluded.updated_at`,
			id, x.RepoHost, x.RepoHost, now, now); err != nil {
			return 0, err
		}
	}
	// T77：3.5.27 数据模型不变量——创建 Node 时在同一事务内建立初始 Endpoint。
	// 迁移路径由 cmd/db-migrate 的 backfillEndpoints 单独处理，不走 AddSource。
	{
		sc, kind, ehost, eport, eo, ne := NormalizeEndpoint(x.BaseURL)
		if ne != nil {
			if x.CreateInitialEndpoint {
				return 0, fmt.Errorf("初始 Endpoint 地址无效: %w", ne)
			}
		} else {
			if err := CheckEndpointAdmission(eo); err != nil {
				return 0, err
			}
			allowPlain := 0
			if sc == "http" {
				allowPlain = 1
			}
			if _, err := conn.ExecContext(ctx, `INSERT INTO source_endpoints
				(node_id,scheme,address_kind,canonical_host,effective_port,origin,enabled,preferred,tls_server_name,allow_plain_http,gen,created_at,updated_at)
				VALUES(?,?,?,?,?,?,1,1,'',?,1,?,?)`,
				id, sc, kind, ehost, eport, eo, allowPlain, x.CreatedAt, x.CreatedAt); err != nil {
				return 0, err
			}
		}
	}
	if len(x.AdditionalEndpoints) > 0 {
		if !x.CreateInitialEndpoint {
			return 0, fmt.Errorf("附加 Endpoint 需要创建初始 Endpoint")
		}
		for _, raw := range x.AdditionalEndpoints {
			sc, kind, ehost, eport, eo, ne := NormalizeEndpoint(raw)
			if ne != nil {
				return 0, fmt.Errorf("附加 Endpoint 地址无效: %w", ne)
			}
			if err := CheckEndpointAdmission(eo); err != nil {
				return 0, err
			}
			var count int
			if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM source_endpoints WHERE node_id=? AND `+endpointActiveSQL+``, id).Scan(&count); err != nil {
				return 0, err
			}
			if count >= MaxEndpointsPerNode {
				return 0, ErrEndpointQuota
			}
			var dup int
			if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM source_endpoints WHERE node_id=? AND origin=?`, id, eo).Scan(&dup); err != nil {
				return 0, err
			}
			if dup > 0 {
				return 0, ErrEndpointDuplicate
			}
			allowPlain := 0
			if sc == "http" {
				allowPlain = 1
			}
			if _, err := conn.ExecContext(ctx, `INSERT INTO source_endpoints
				(node_id,scheme,address_kind,canonical_host,effective_port,origin,enabled,preferred,tls_server_name,allow_plain_http,gen,created_at,updated_at)
				VALUES(?,?,?,?,?,?,1,0,'',?,1,?,?)`,
				id, sc, kind, ehost, eport, eo, allowPlain, x.CreatedAt, x.CreatedAt); err != nil {
				return 0, err
			}
		}
	}
	// 3.5.14a：新源同时建立 Docker/GHCR/Foreign 的能力行；
	// 14c 起不再写任何旧 Registry 列。Realm 必须在 caps 之后按 caps.host 全集初始化。
	for _, h := range []struct {
		host string
		cap  int
		path string
		pre  int
	}{
		{"docker.io", x.DockerCap, PathNative, 0},
		{"ghcr.io", x.GhcrCap, PathNative, boolToInt(x.GhcrPrefix)},
	} {
		last, effective := verdictForCap(h.cap)
		mode := ""
		if effective == HostStatusSupported {
			mode = h.path
		}
		if err := upsertHostCapsConn(ctx, conn, id, h.host, last, effective, mode, h.pre, 1); err != nil {
			return 0, err
		}
	}
	if x.RepoHost != "" && x.RepoHost != "docker.io" && x.RepoHost != "ghcr.io" {
		last, effective := verdictForCap(x.RegistryCap)
		mode := ""
		if effective == HostStatusSupported {
			mode = x.RegistryPath
		}
		if err := upsertHostCapsConn(ctx, conn, id, x.RepoHost, last, effective, mode, 0, 1); err != nil {
			return 0, err
		}
	}
	capsRows, err := conn.QueryContext(ctx, `SELECT host FROM source_host_caps WHERE source_id=? ORDER BY host`, id)
	if err != nil {
		return 0, err
	}
	var policyHosts []string
	for capsRows.Next() {
		var h string
		if err := capsRows.Scan(&h); err != nil {
			capsRows.Close()
			return 0, err
		}
		policyHosts = append(policyHosts, h)
	}
	if err := capsRows.Err(); err != nil {
		capsRows.Close()
		return 0, err
	}
	capsRows.Close()
	var endpointCount int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM source_endpoints WHERE node_id=? AND enabled=1 AND `+endpointActiveSQL+``, id).Scan(&endpointCount); err != nil {
		return 0, err
	}
	for _, ph := range policyHosts {
		if endpointCount == 0 {
			break
		}
		if primary, extra, ok := policySeedForSource(x.BaseURL, ph, true); ok {
			if err := setRealmPolicyConn(ctx, conn, id, ph, primary, extra, false); err != nil {
				return 0, err
			}
		}
	}
	// 零 Endpoint 不写 policy_change 成功事件；兼容路径只建 Node。
	if endpointCount > 0 {
		if err := recordPolicyChangeOn(ctx, conn, id); err != nil {
			return 0, err
		}
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return 0, err
	}
	committed = true
	if len(x.AdditionalEndpoints) > 0 {
		s.invalidateMultiEndpointCache()
	}
	return id, nil
}

var ErrExists = errors.New("source already exists")

// ErrArchived 已归档的源不能直接启用，只能走恢复流程。
var ErrArchived = errors.New("已归档的源不能直接启用，请用恢复流程重新验证")

func (s *Store) UpdateSource(id int64, enabled *bool, name, note *string, preferred *bool) error {
	if enabled == nil && name == nil && note == nil && preferred == nil {
		return nil
	}
	// 一次 UpdateSource 就是一个事务：enabled 的策略代次与 name/note/
	// preferred/group_id 要么一起生效，要么一起回滚。
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if enabled != nil {
		// 启用状态与 recovery 的重置必须同生共死：只改一半会留下
		// 「已启用但仍背着旧退避」的状态。
		var wasEnabled int
		var status string
		if err := tx.QueryRow(`SELECT enabled, status FROM sources WHERE id=?`, id).Scan(&wasEnabled, &status); err != nil {
			return err
		}
		if *enabled && status == "archived" {
			// 归档是已经做过的判断，不能被「启用」开关顺手撤销；
			// 恢复必须走显式流程（status=pending → 重新探测验证）。
			return ErrArchived
		}
		if _, err := tx.Exec(`UPDATE sources SET enabled=? WHERE id=?`, *enabled, id); err != nil {
			return err
		}
		if *enabled && wasEnabled == 0 {
			// 真实的 0→1 转换：退避次数无条件清零，与调度时间无关。
			// 重复执行 enabled=1 不触发，避免用户点两下就把阶梯重置。
			if _, err := tx.Exec(`UPDATE registry_host_recovery SET retry_failures=0
WHERE source_id=? AND family='registry'`, id); err != nil {
				return err
			}
			// 原拉近逻辑保持不变：只把停在未来的排期拉回现在；
			// 已到期的行保持原值，不清零也不推后。
			now := time.Now().Unix()
			if _, err := tx.Exec(`UPDATE registry_host_recovery SET next_probe_at=?
WHERE source_id=? AND family='registry' AND next_probe_at>?`, now, id, now); err != nil {
				return err
			}
		}
		if boolToInt(*enabled) != wasEnabled {
			if _, err := tx.Exec(`UPDATE source_realm_policy
SET policy_gen=policy_gen+1, updated_at=?
WHERE endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=?)`, time.Now().Unix(), id); err != nil {
				return err
			}
			if err := recordPolicyChangeTx(tx, id); err != nil {
				return err
			}
		}
	}
	if name != nil && *name != "" {
		if _, err := tx.Exec(`UPDATE sources SET name=? WHERE id=?`, *name, id); err != nil {
			return err
		}
	}
	if note != nil {
		if _, err := tx.Exec(`UPDATE sources SET note=? WHERE id=?`, *note, id); err != nil {
			return err
		}
	}
	if preferred != nil {
		if _, err := tx.Exec(`UPDATE sources SET preferred=? WHERE id=?`, *preferred, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) SetCaps(id int64, docker, github, ghcr int) error {
	_, err := s.SetCapsLive(id, docker, github, ghcr, false)
	return err
}

func (s *Store) SetStatus(id int64, status string) error {
	return s.SetStatusWhy(id, status, "")
}

// SetCapsLive / SetStatusLive 探测写回专用的条件更新：只改没被归档的行，
// 返回是否真的写入。
// 探测发起到写回有几十秒，用户可能刚归档该源；把「状态仍是活的」并进
// UPDATE，由数据库保证不覆盖人工决定。
// upsertHostCapsConn 与 upsertHostCapsTx 同义，供 BEGIN IMMEDIATE 的 *sql.Conn 使用。
func upsertHostCapsConn(ctx context.Context, conn *sql.Conn, sourceID int64, host, last, effective, pathMode string, prefix, enabled int) error {
	_, err := conn.ExecContext(ctx, `INSERT INTO source_host_caps
(source_id,host,enabled,last_verdict,effective_status,registry_path_mode,registry_prefix)
VALUES(?,?,?,?,?,?,?)
ON CONFLICT(source_id,host) DO UPDATE SET
  last_verdict=excluded.last_verdict,
  effective_status=excluded.effective_status,
  registry_path_mode=excluded.registry_path_mode,
  registry_prefix=excluded.registry_prefix`,
		sourceID, host, enabled, last, effective, pathMode, prefix)
	return err
}

// upsertHostCapsGuardedConn 是 F9 的 docker/ghcr 写入路径：带全部五守卫的单条 UPDATE，
// 只更新已存在行，不建行。返回影响行数：0 表示该 Host 本轮被守卫跳过，交由 Layer1 归一化；
// >0 表示实际写入。守卫：①行存在（影响行数）②enabled=1 ③effective_status<>'Mismatch'
// ④无 hard-excluded recovery ⑤policy_gen 快照匹配（gens 中存在且相等，无策略行按 0）。
// gens==nil 时跳过守卫⑤（兼容无快照的历史调用点）。
func upsertHostCapsGuardedConn(ctx context.Context, conn *sql.Conn, sourceID int64, host, last, effective, pathMode string, prefix int64, gens map[string]int64) (int64, error) {
	want := int64(0)
	if gens != nil {
		w, ok := gens[host]
		if !ok {
			return 0, nil // 快照里没有该 Host：视为不匹配，跳过
		}
		want = w
	}
	res, err := conn.ExecContext(ctx, `UPDATE source_host_caps
SET last_verdict=?, effective_status=?, registry_path_mode=?, registry_prefix=?
WHERE source_id=? AND host=?
  AND enabled=1
  AND effective_status <> 'Mismatch'
  AND NOT EXISTS (
      SELECT 1 FROM registry_host_recovery r
      WHERE r.source_id = source_host_caps.source_id
        AND r.family = 'registry'
        AND r.scope = source_host_caps.host
        AND r.state = 'hard-excluded'
  )
  AND COALESCE((SELECT MAX(p.policy_gen) FROM source_realm_policy p
                JOIN source_endpoints e ON e.id=p.endpoint_id
                WHERE e.node_id=source_host_caps.source_id
                  AND p.host=source_host_caps.host), 0) = ?`,
		last, effective, pathMode, prefix, sourceID, host, want)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) SetCapsLive(id int64, docker, github, ghcr int, ghcrPrefix bool, policyGens ...map[string]int64) (bool, error) {
	var gens map[string]int64
	if len(policyGens) > 0 {
		gens = policyGens[0]
	}
	ctx := context.Background()
	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	committed := false
	defer func() {
		if !committed {
			rollbackConn(ctx, conn)
		}
	}()

	var status string
	if err := conn.QueryRowContext(ctx, `SELECT status FROM sources WHERE id=?`, id).Scan(&status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if status == "archived" {
		return false, nil
	}

	for _, x := range []struct {
		host   string
		cap    int
		prefix int
	}{
		{"docker.io", docker, 0},
		{"ghcr.io", ghcr, boolToInt(ghcrPrefix)},
	} {
		// 只更新已存在且 enabled=1 的 caps 行：管理员 RemoveSourceHost 删除
		// docker/ghcr 后，常规探测不得复活；停用的 Host 也不得被旧写路径
		// 改回 Supported。14c 的 AddSource/迁移都会建行。
		var enabled int
		if err := conn.QueryRowContext(ctx, `SELECT enabled FROM source_host_caps WHERE source_id=? AND host=?`, id, x.host).Scan(&enabled); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			return false, err
		}
		if enabled == 0 {
			continue
		}
		// policy_gen 是策略/重置的探测 epoch。探测发起后策略被改过，
		// 旧结论不能覆盖 SetRealmPolicy 写入的 Unknown。
		if gens != nil {
			var pg int64
			if err := conn.QueryRowContext(ctx, `SELECT COALESCE(MAX(p.policy_gen),0)
				FROM source_realm_policy p JOIN source_endpoints e ON e.id=p.endpoint_id
				WHERE e.node_id=? AND p.host=?`, id, x.host).Scan(&pg); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					continue
				}
				return false, err
			}
			if want, ok := gens[x.host]; !ok || want != pg {
				continue
			}
		}
		last, effective := verdictForCap(x.cap)
		pathMode := ""
		if effective == HostStatusSupported {
			pathMode = PathNative
		}
		if err := upsertHostCapsConn(ctx, conn, id, x.host, last, effective, pathMode, x.prefix, 1); err != nil {
			return false, err
		}
	}
	if _, err := conn.ExecContext(ctx, `UPDATE sources SET github_cap=? WHERE id=? AND status<>'archived'`,
		github, id); err != nil {
		return false, err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return false, err
	}
	committed = true
	return true, nil
}

// SetRangeCap 记一次 Range 预检结论：1 支持分片，0 不支持（整层吐）。
func (s *Store) SetRangeCap(id int64, cap int) error {
	_, err := s.db.Exec(`UPDATE sources SET range_cap=?, range_at=? WHERE id=?`,
		cap, time.Now().Unix(), id)
	return err
}

func (s *Store) SetStatusLive(id int64, status, reason string) (bool, error) {
	now := time.Now().Unix()
	res, err := s.db.Exec(`UPDATE sources SET
		status_at = CASE WHEN status<>? THEN ? ELSE status_at END,
		status_reason = CASE WHEN status<>? THEN ? ELSE status_reason END,
		range_at = CASE WHEN status<>? AND ?='usable' THEN 0 ELSE range_at END,
		status = ?
		WHERE id=? AND status<>'archived'`, status, now, status, reason, status, status, status, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// SetSourcePendingTx 是 C10/R17-13 冻结的管理员 pending 受控转换：
// 仅 dead/usable/pending 且 enabled=1 的源可转 pending；blocked 与 archived
// 无法通过此路径，enabled=false 也不能通过。RowsAffected==0 表示被拒绝。
// 用条件 UPDATE 在持久化边界保证，避免 API 读状态再写的竞态。
func (s *Store) SetSourcePendingTx(id int64, reason string) (bool, error) {
	now := time.Now().Unix()
	res, err := s.db.Exec(`UPDATE sources SET
		status='pending',
		status_at = CASE WHEN status<>'pending' THEN ? ELSE status_at END,
		status_reason = CASE WHEN status<>'pending' THEN ? ELSE status_reason END,
		probe_at=0
		WHERE id=? AND enabled=1 AND status IN ('pending','usable','dead')`, now, reason, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// SetStatusWhy 改状态并记时间和原因。状态没变不动 status_at，
// 否则常年 dead 的源每次探测都把「坏了多久」清零，永远归档不了。
func (s *Store) SetStatusWhy(id int64, status, reason string) error {
	ctx := context.Background()
	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		return err
	}
	defer conn.Close()
	defer conn.ExecContext(ctx, "ROLLBACK")
	var old string
	if err := conn.QueryRowContext(ctx, `SELECT status FROM sources WHERE id=?`, id).Scan(&old); err != nil {
		return err
	}
	now := time.Now().Unix()
	if _, err := conn.ExecContext(ctx, `UPDATE sources SET
		status_at = CASE WHEN status<>? THEN ? ELSE status_at END,
		status_reason = CASE WHEN status<>? THEN ? ELSE status_reason END,
		status = ?
		WHERE id=?`, status, now, status, reason, status, id); err != nil {
		return err
	}
	// 归档/恢复是管理边界，必须让旧 Token 失效；后台的 dead/usable
	// 状态变化不在这里递增 generation。
	if old != status && (status == "archived" || old == "archived") {
		if _, err := conn.ExecContext(ctx, `UPDATE source_realm_policy
SET policy_gen=policy_gen+1, updated_at=?
WHERE endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=? AND `+endpointActiveSQL+`)`, now, id); err != nil {
			return err
		}
		// 归档期间 MaterializeExpired 会跳过该源，Foreign Host 的
		// last_success_at/ok 会原样保留；恢复时只重启 Docker/GHCR/GitHub
		// 的 RunSource，不会重探 Foreign Host。因此恢复必须把所有 caps
		// 结论、scoped 健康、协议健康和 recovery 一起清零，否则归档前
		// 的 Foreign 证据会直接重新进候选池。
		if old == "archived" {
			if _, err := conn.ExecContext(ctx, `UPDATE source_host_caps
SET effective_status='Unknown', registry_path_mode='' WHERE source_id=?`, id); err != nil {
				return err
			}
			if _, err := conn.ExecContext(ctx, `DELETE FROM source_health_scope WHERE source_id=?`, id); err != nil {
				return err
			}
			if _, err := conn.ExecContext(ctx, `DELETE FROM source_health WHERE source_id=?`, id); err != nil {
				return err
			}
			if _, err := conn.ExecContext(ctx, `UPDATE registry_host_recovery
SET state='initial', next_probe_at=?, rec_failures=0, retry_failures=0, last_error='', updated_at=?
WHERE source_id=? AND family='registry'`, now, now, id); err != nil {
				return err
			}
		}
		if err := recordPolicyChangeConn(ctx, conn, id); err != nil {
			return err
		}
	}
	_, err = conn.ExecContext(ctx, "COMMIT")
	return err
}

// TouchProbe 记一次探测尝试（不论成败）。
func (s *Store) TouchProbe(id int64) error {
	_, err := s.db.Exec(`UPDATE sources SET probe_at=? WHERE id=?`, time.Now().Unix(), id)
	return err
}

// ConsecutiveClean 数最近连续多少次 tier>=2 探测通过且无篡改。
// 封禁源靠它放回：一次干净不够，要连续两次。
func (s *Store) ConsecutiveClean(sourceID int64, kind string) int {
	rows, err := s.db.Query(`SELECT ok, digest_ok FROM checks
		WHERE source_id=? AND kind=? AND tier>=2 ORDER BY ts DESC, id DESC LIMIT 5`, sourceID, kind)
	if err != nil {
		return 0
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var ok bool
		var digestOK int
		if err := rows.Scan(&ok, &digestOK); err != nil {
			return n
		}
		if ok && digestOK == 1 {
			n++
			continue
		}
		break
	}
	return n
}

// ArchiveStaleCandidates 只读列出满足归档条件的 Source ID，不修改任何状态。
// 单源事务归档（ArchiveStaleSourceTx）的候选查询阶段：事务外执行，
// 之后由 Engine 逐 Source 串行协调，避免一次批量持多槽位。
func (s *Store) ArchiveStaleCandidates(before int64) ([]int64, error) {
	rows, err := s.db.Query(`SELECT id FROM sources
		WHERE enabled=1 AND status IN ('dead','blocked') AND status_at>0 AND status_at<=? ORDER BY id`, before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return ids, nil
}

// CleanupArchivedCandidates 只读列出满足清理条件的 Source ID，不删除任何数据。
// 单源事务清理（CleanupArchivedSourceTx）的候选查询阶段：事务外执行。
func (s *Store) CleanupArchivedCandidates(before int64) ([]int64, error) {
	rows, err := s.db.Query(`SELECT id FROM sources
		WHERE status='archived' AND status_at>0 AND status_at<=? ORDER BY id`, before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return ids, nil
}

// ArchiveStaleSourceTx 在单一 BEGIN IMMEDIATE 事务内归档单个 Source。
// 事务内复核 enabled=1 AND status IN ('dead','blocked') AND status_at>0 AND
// status_at<=before，全部满足才写 status/status_at/status_reason + policy_gen+1
// + 审计事件。复核失败返回 (false, nil)；SQL 错误返回 (false, err) 且整笔回滚。
// 明确不触碰 caps/health/health_scope/recovery。
func (s *Store) ArchiveStaleSourceTx(id int64, before, now int64) (bool, error) {
	ctx := context.Background()
	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	committed := false
	defer func() {
		if !committed {
			rollbackConn(ctx, conn)
		}
	}()

	var enabled int
	var status string
	var statusAt int64
	if err := conn.QueryRowContext(ctx,
		`SELECT enabled,status,status_at FROM sources WHERE id=?`, id,
	).Scan(&enabled, &status, &statusAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if enabled != 1 || (status != "dead" && status != "blocked") ||
		statusAt <= 0 || statusAt > before {
		return false, nil
	}
	if now <= 0 {
		now = time.Now().Unix()
	}
	res, err := conn.ExecContext(ctx,
		`UPDATE sources SET status='archived', status_at=?, status_reason=?
			WHERE id=?`, now, "长时间不可用，自动归档", id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if n != 1 {
		return false, nil
	}
	if _, err := conn.ExecContext(ctx,
		`UPDATE source_realm_policy SET policy_gen=policy_gen+1, updated_at=?
		 WHERE endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=?)`,
		now, id); err != nil {
		return false, err
	}
	if _, err := conn.ExecContext(ctx,
		`INSERT INTO source_events(source_id,kind,ts,ok,neutral,ms,code)
			VALUES(?,?,?,?,?,0,0)`, id, SourceEventPolicyChange, now, 1, 1); err != nil {
		return false, err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return false, err
	}
	committed = true
	return true, nil
}

// CleanupArchivedSourceTx 在单一 BEGIN IMMEDIATE 事务内清理单个归档 Source。
// 事务内重新读取 status 与 status_at，仅当 status='archived' AND status_at>0
// AND status_at<=before 才 deleteSourceRows；这就是 R17-4 要求的双条件复核
// （原 CleanupArchived 只复核 status）。复核失败返回 (false, nil)，SQL 错误
// 返回 (false, err) 且整笔回滚。
func (s *Store) CleanupArchivedSourceTx(id int64, before int64) (bool, error) {
	ctx := context.Background()
	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	committed := false
	defer func() {
		if !committed {
			rollbackConn(ctx, conn)
		}
	}()

	var status string
	var statusAt int64
	if err := conn.QueryRowContext(ctx,
		`SELECT status,status_at FROM sources WHERE id=?`, id,
	).Scan(&status, &statusAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if status != "archived" || statusAt <= 0 || statusAt > before {
		return false, nil
	}
	if err := deleteSourceRowsConn(ctx, conn, id); err != nil {
		return false, err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return false, err
	}
	committed = true
	return true, nil
}

// ArchiveStale 归档「坏了/被封超过 before 秒」的源：不再探测、不参与调度，
// 记录保留可恢复。返回归档条数。
func (s *Store) ArchiveStale(before int64) (int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	rows, err := tx.Query(`SELECT id FROM sources
		WHERE enabled=1 AND status IN ('dead','blocked') AND status_at>0 AND status_at<=?`, before)
	if err != nil {
		return 0, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	if len(ids) == 0 {
		return 0, tx.Commit()
	}
	now := time.Now().Unix()
	res, err := tx.Exec(`UPDATE sources SET status='archived', status_at=?, status_reason=?
		WHERE enabled=1 AND status IN ('dead','blocked') AND status_at>0 AND status_at<=?`,
		now, "长时间不可用，自动归档", before)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if _, err := tx.Exec(`UPDATE source_realm_policy
			SET policy_gen=policy_gen+1, updated_at=?
			WHERE endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=?)`, now, id); err != nil {
			return 0, err
		}
		if err := recordPolicyChangeTx(tx, id); err != nil {
			return 0, err
		}
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return n, nil
}

// CleanupArchived 删除归档超过 before 秒的源及检测记录、调度事件。
// 只删 archived：别的状态再久也留着，删数据是单向操作。
func (s *Store) CleanupArchived(before int64) (int64, error) {
	rows, err := s.db.Query(`SELECT id FROM sources WHERE status='archived' AND status_at>0 AND status_at<=?`, before)
	if err != nil {
		return 0, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var n int64
	for _, id := range ids {
		// 读后删的窗口：恢复操作可能已把 status 改回 pending，必须在
		// 同一事务里重新确认 archived，避免误删刚恢复的源。
		var status string
		var statusAt int64
		if err := tx.QueryRow(`SELECT status,status_at FROM sources WHERE id=?`, id).Scan(&status, &statusAt); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			return n, err
		}
		if status != "archived" || statusAt <= 0 || statusAt > before {
			continue
		}
		if err := deleteSourceRows(tx, id); err != nil {
			return n, err
		}
		n++
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return n, nil
}

func (s *Store) DeleteSource(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := deleteSourceRows(tx, id); err != nil {
		return err
	}
	return tx.Commit()
}

// sourceDeleteSQL 是删除一个 Source 时必须一起成功的语句集合。
// 这些语句必须一起成功或一起失败：删一半会留下指向不存在源的检查记录，
// 面板上出现「幽灵源」，再删一次也清不掉。
// source_health_archive 与 blob_integrity_failures 的 source_id 没有外键级联，必须显式删。
// source_events 没建外键要显式清；checks 有 CASCADE，但老库可能没开
// foreign_keys，也一并清掉，不留孤儿。
var sourceDeleteSQL = []string{
	`DELETE FROM source_events WHERE source_id=?`,
	`DELETE FROM source_realm_policy WHERE endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=?)`,
	`DELETE FROM breaker_state WHERE source_id=?`,
	`DELETE FROM checks WHERE source_id=?`,
	`DELETE FROM source_health WHERE source_id=?`,
	`DELETE FROM source_health_archive WHERE source_id=?`,
	`DELETE FROM blob_integrity_failures WHERE source_id=?`,
	`DELETE FROM sources WHERE id=?`,
}

// deleteSourceRows 在调用方事务内删除源及无外键/老库未开外键的附属行。
func deleteSourceRows(tx *sql.Tx, id int64) error {
	for _, q := range sourceDeleteSQL {
		if _, err := tx.Exec(q, id); err != nil {
			return err
		}
	}
	return nil
}

// deleteSourceRowsConn 与 deleteSourceRows 同义，供 BEGIN IMMEDIATE 的 *sql.Conn 使用。
func deleteSourceRowsConn(ctx context.Context, conn *sql.Conn, id int64) error {
	for _, q := range sourceDeleteSQL {
		if _, err := conn.ExecContext(ctx, q, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) AddCheck(c Check) error {
	if c.TS == 0 {
		c.TS = time.Now().Unix()
	}
	_, err := s.db.Exec(`INSERT INTO checks(source_id,endpoint_id,kind,ts,tier,ok,latency_ms,speed_kbps,digest,digest_ok,blob_ok,ttfb_ms,tls_ok,cert_days,http_code,error)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		c.SourceID, c.EndpointID, c.Kind, c.TS, c.Tier, c.OK, c.LatencyMS, c.SpeedKBps, c.Digest, c.DigestOK, c.BlobOK, c.TTFBMS, c.TLSOK, c.CertDays, c.HTTPCode, c.Error)
	return err
}

// LastCheck 返回某源某类型最近一次检测，优先 tier>=2 的真实探测。
func (s *Store) LastCheck(sourceID int64, kind string) (*Check, error) {
	return scanCheckRow(s.db.QueryRow(`SELECT `+checkCols+` FROM checks
		WHERE source_id=? AND kind=? ORDER BY (tier>=2) DESC, ts DESC, id DESC LIMIT 1`, sourceID, kind))
}

// scanCheckRow 把一行检测记录扫进 Check；没有记录时返回 (nil, nil)。
func scanCheckRow(row *sql.Row) (*Check, error) {
	var c Check
	err := row.Scan(&c.ID, &c.SourceID, &c.Kind, &c.TS, &c.Tier, &c.OK, &c.LatencyMS, &c.SpeedKBps,
		&c.Digest, &c.DigestOK, &c.BlobOK, &c.TTFBMS, &c.TLSOK, &c.CertDays, &c.HTTPCode, &c.Error)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// ConsecutiveFailures 返回某类型最近连续失败次数（按时间倒序，遇到成功即停）。
func (s *Store) ConsecutiveFailures(sourceID int64, kind string) int {
	rows, err := s.db.Query(`SELECT ok FROM checks WHERE source_id=? AND kind=? AND tier>=2 ORDER BY ts DESC, id DESC LIMIT 5`, sourceID, kind)
	if err != nil {
		return 0
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var ok bool
		if err := rows.Scan(&ok); err != nil {
			return n
		}
		if ok {
			break
		}
		n++
	}
	return n
}

// ObserveStreak 返回观察池口径的连续结果：最近一次 tier>=2 探测之后，
// 该类型 L1 连续通过和连续失败的次数。L2 一旦落库，计数自然清零。
func (s *Store) ObserveStreak(sourceID int64, kind string) (pass, fail int) {
	// 按自增 id 而不是 ts 切分：同一秒内的多次探测 ts 相同，分不开。
	var sinceID int64
	if err := s.db.QueryRow(`SELECT COALESCE(MAX(id),0) FROM checks WHERE source_id=? AND kind=? AND tier>=2`,
		sourceID, kind).Scan(&sinceID); err != nil {
		return 0, 0
	}
	rows, err := s.db.Query(`SELECT ok FROM checks WHERE source_id=? AND kind=? AND tier=1 AND id>?
		ORDER BY id DESC LIMIT 8`, sourceID, kind, sinceID)
	if err != nil {
		return 0, 0
	}
	defer rows.Close()
	for rows.Next() {
		var ok bool
		if err := rows.Scan(&ok); err != nil {
			return pass, fail
		}
		if ok {
			if fail > 0 {
				break
			}
			pass++
			continue
		}
		if pass > 0 {
			break
		}
		fail++
	}
	return pass, fail
}

// Series 返回某源最近 limit 条 tier>=2 的检测（两种类型混合），按时间正序。
func (s *Store) Series(sourceID int64, limit int) ([]Check, error) {
	rows, err := s.db.Query(`SELECT id,source_id,kind,ts,tier,ok,latency_ms,speed_kbps,digest,digest_ok,blob_ok,ttfb_ms,tls_ok,cert_days,http_code,error
		FROM (SELECT * FROM checks WHERE source_id=? AND tier>=2 ORDER BY ts DESC LIMIT ?) ORDER BY ts ASC`, sourceID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Check
	for rows.Next() {
		var c Check
		if err := rows.Scan(&c.ID, &c.SourceID, &c.Kind, &c.TS, &c.Tier, &c.OK, &c.LatencyMS, &c.SpeedKBps, &c.Digest, &c.DigestOK, &c.BlobOK, &c.TTFBMS, &c.TLSOK, &c.CertDays, &c.HTTPCode, &c.Error); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// EnabledSources 返回所有启用的源（runner 自己决定测哪几种类型）。
func (s *Store) EnabledSources() ([]Source, error) {
	rows, err := s.db.Query(`SELECT ` + srcCols + ` FROM sources WHERE enabled=1 AND status<>'archived'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Source
	for rows.Next() {
		x, err := scanSource(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.attachSourceCaps(out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) Count() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM sources`).Scan(&n)
	return n, err
}

// Prune 删除 retention 之前的检测记录。
func (s *Store) Prune(before int64) error {
	_, err := s.db.Exec(`DELETE FROM checks WHERE ts < ?`, before)
	return err
}

// ---- settings ----

func (s *Store) GetSetting(key, def string) string {
	var v string
	if err := s.db.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v); err != nil {
		return def
	}
	return v
}

// Tx 在一个事务里执行 fn，出错整体回滚。
// 「先判断再写」的场景用它：单条 SQL 的原子性管不了跨语句状态。
func (s *Store) Tx(fn func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

func (s *Store) AllSettings() map[string]string {
	out := map[string]string{}
	rows, err := s.db.Query(`SELECT key,value FROM settings`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if rows.Scan(&k, &v) == nil {
			out[k] = v
		}
	}
	return out
}

// ---- sessions ----

func (s *Store) CreateSession(token string, ttl time.Duration) error {
	now := time.Now().Unix()
	_, err := s.db.Exec(`INSERT INTO sessions(token,created_at,expires_at) VALUES(?,?,?)`,
		token, now, now+int64(ttl.Seconds()))
	return err
}

func (s *Store) ValidSession(token string) bool {
	if token == "" {
		return false
	}
	var exp int64
	if err := s.db.QueryRow(`SELECT expires_at FROM sessions WHERE token=?`, token).Scan(&exp); err != nil {
		return false
	}
	if exp < time.Now().Unix() {
		s.DeleteSession(token)
		return false
	}
	return true
}

func (s *Store) DeleteSession(token string) {
	s.db.Exec(`DELETE FROM sessions WHERE token=?`, token)
}

func (s *Store) DeleteAllSessions() {
	s.db.Exec(`DELETE FROM sessions`)
}

func (s *Store) PruneSessions() {
	s.db.Exec(`DELETE FROM sessions WHERE expires_at < ?`, time.Now().Unix())
}

func (s *Store) String() string { return fmt.Sprintf("store(%p)", s.db) }

// SetRecoveryGuard 注入路由层屏蔽集。nil 视为装配错误：生产路径不允许
// 「没有 Guard 就静默放行」。
func (s *Store) SetRecoveryGuard(g *RecoveryGuard) error {
	if g == nil {
		return errors.New("store: recovery guard 不能为 nil")
	}
	s.guard = g
	return nil
}

// RecoveryGuard 返回当前注入的屏蔽集（未注入时为 nil，仅测试可达）。
func (s *Store) RecoveryGuard() *RecoveryGuard { return s.guard }

// SetRecoveryTTL 设置成功结论的有效期；<=0 回到默认 24h。
func (s *Store) SetRecoveryTTL(d time.Duration) {
	if d <= 0 {
		d = RecoveryDefaultTTL
	}
	s.recoveryTTL = d
}

// RecoveryTTL 是候选准入与缓存实时检查共用的有效期。
func (s *Store) RecoveryTTL() time.Duration {
	if s.recoveryTTL <= 0 {
		return RecoveryDefaultTTL
	}
	return s.recoveryTTL
}

// SetClock 仅供测试注入时间源；生产使用 time.Now。
func (s *Store) SetClock(f func() time.Time) {
	if f == nil {
		f = time.Now
	}
	s.clock = f
}

func (s *Store) nowTime() time.Time {
	if s.clock == nil {
		return time.Now()
	}
	return s.clock()
}
