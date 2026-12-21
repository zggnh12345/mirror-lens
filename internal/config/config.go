// Package config 集中管理启动参数：命令行只留四个开关，其余走配置文件。
// 优先级：命令行 > 环境变量 > 配置文件 > 内置默认。
package config

import (
	"fmt"
	"log"
	"net/netip"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/limits"
	"github.com/zggnh12345/mirror-lens/internal/logging"
	"github.com/zggnh12345/mirror-lens/internal/registryhost"

	"gopkg.in/yaml.v3"
)

// Duration 让配置文件里能写 "5m" / "30s"，也兼容直接写秒数。
type Duration struct{ time.Duration }

// MarshalYAML 输出可被 UnmarshalYAML 读回的字符串（如 5m0s）。
// 没有它时 yaml 会把结构体展开成 {duration: ...}，整份写出后无法再解析。
func (d Duration) MarshalYAML() (interface{}, error) {
	return d.Duration.String(), nil
}

func (d *Duration) UnmarshalYAML(n *yaml.Node) error {
	var s string
	if err := n.Decode(&s); err == nil {
		if s == "" {
			return nil
		}
		v, err := time.ParseDuration(s)
		if err != nil {
			// 纯数字按秒处理。必须整串都是数字：Sscanf("%d") 会把
			// "300abc" 读成 300 并报成功，等于把写错的配置静默吞掉。
			secs, e2 := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
			if e2 == nil && secs >= 0 {
				d.Duration = time.Duration(secs) * time.Second
				return nil
			}
			return fmt.Errorf("时间格式 %q 看不懂，写 30s / 5m / 300 这样", s)
		}
		if v < 0 {
			return fmt.Errorf("时间不能为负: %q", s)
		}
		d.Duration = v
		return nil
	}
	var secs int64
	if err := n.Decode(&secs); err != nil {
		return fmt.Errorf("时间格式不合法: %s", n.Value)
	}
	if secs < 0 {
		return fmt.Errorf("时间不能为负: %s", n.Value)
	}
	d.Duration = time.Duration(secs) * time.Second
	return nil
}

type Cache struct {
	Dir       string  `yaml:"dir"`         // 空 = <data>/cache
	MaxFileMB int64   `yaml:"max_file_mb"` // 单文件上限，超了只透传
	MaxGB     int64   `yaml:"max_gb"`      // 总量上限，0 = 不限
	MinFreeGB int64   `yaml:"min_free_gb"` // 磁盘剩余低于此值就只透传，0 = 不设底线
	WarnAt    float64 `yaml:"warn_at"`     // 用量到多少报一次警
	RecoverAt float64 `yaml:"recover_at"`  // 回落到多少以下才重新武装
}

// Janitor 是后台巡检：容量、过期、半截文件、索引对账。
type Janitor struct {
	Interval     Duration `yaml:"interval"`
	PartialTTL   Duration `yaml:"partial_ttl"`
	ExpiredGrace Duration `yaml:"expired_grace"`
}

type Raw struct {
	TTL Duration `yaml:"ttl"`
}

type Git struct {
	TTL Duration `yaml:"ttl"`
}

type Registry struct {
	Enabled bool `yaml:"enabled"`
	// Docker/GHCR 是 /v2/ 下两类加速的独立开关（默认都开）。
	// Enabled 仍作总开关：关掉时整个 /v2/ 不挂载。
	Docker    bool     `yaml:"docker_enabled"`
	GHCR      bool     `yaml:"ghcr_enabled"`
	Upstream  string   `yaml:"upstream"`
	MaxFileMB int64    `yaml:"max_file_mb"`
	TagTTL    Duration `yaml:"tag_ttl"`
	// TokenCacheMax 是 Registry token 缓存条目上限；0 用默认 1024。
	// 3.5.11a 起 key 带 SourceID/Host/Gen，容量需按活跃 Source×Host 重估。
	TokenCacheMax int `yaml:"token_cache_max"`

	// MultiOriginHosts 是 Foreign Registry 多源调度的唯一范围来源。
	// 支持精确 Host 和 Artifact Registry 的 "*.pkg.dev" 受限模式；
	// 空列表表示没有任何 Host 使用多源，不表示“全部”。
	MultiOriginHosts []string `yaml:"multi_origin_hosts"`
	// DisabledHosts 是访问准入的拒绝列表；只接受精确 Host，且不接管
	// docker.io / registry-1.docker.io / ghcr.io（它们有各自开关）。
	DisabledHosts []string `yaml:"disabled_hosts"`

	// PrivateAuthEnabled 是 3.5.15 的私有 Registry 认证总开关（默认关闭）。
	// 开启时必须同时 auth.require_token=true 且存在有效 Access Token，
	// 否则拒绝启动（D-15-3 / D-15-15）。
	PrivateAuthEnabled bool `yaml:"private_auth_enabled"`
	// PrivateAuthHosts 是允许使用 Host 级凭据的 Host 列表；必须是
	// 3.5.15-D.1 代码 allowlist 的子集，不开放任意 Host/端口/IP。
	PrivateAuthHosts []string `yaml:"private_auth_hosts"`

	// RaceAfterMS 是 3.5.16 Manifest 竞速启动第二候选的耐心预算。
	// 0 表示复用 hedge.after_ms。竞速本身不在这里开关：Host 级总开关存
	// settings 表（默认全关），Source 资格是星标，配置无法绕过这两道门。
	RaceAfterMS int `yaml:"race_after_ms"`

	// UnifiedFramework 是 3.5.17 统一执行框架（RequestScope/Claim/预算）的
	// 部署期全局开关。默认开启；关闭时请求完全不建 Scope，等价于回退到
	// 旧执行链（T62：单请求不允许一半新一半旧，所以决策只在入口做一次）。
	UnifiedFramework *bool `yaml:"unified_framework"`

	// ReplicaMode 是 3.5.17 跨 Registry 可信副本模式：
	//   ""/"off"    关闭（默认，行为与旧版本一致）；
	//   "sequential" 按副本 priority 固定顺序逐站尝试；
	//   "race"       首轮两路并发 + 200ms Digest 投票，不一致才用一次 Authority。
	// 副本必须先在 trusted_registry_replicas 显式登记，本开关不创建任何映射。
	ReplicaMode string `yaml:"replica_mode"`
}

// GitHub 是 /gh/ /raw/ /git/ 三条 GitHub 路径的总开关。
// 它们共用「GitHub 加速」这一个语义，分开控只会让人配错。
type GitHub struct {
	Enabled bool `yaml:"enabled"`
	// TokenEnv 是存放 GitHub Token 的环境变量名。环境变量优先级最高，
	// 适合容器/K8s 注入；未设置时完全不调用 Release Asset API。
	TokenEnv string `yaml:"token_env"`
	// TokenEnc 是设置页保存的 Token 密文（AES-256-GCM，密钥在
	// <data>/secret.key）。配置文件里不出现明文，也不回显。
	TokenEnc string `yaml:"token_enc"`
	// TokenPlain 只在进程内存在，启动时解密填入，yaml 不落盘。
	TokenPlain string `yaml:"-"`
}

// Token 返回当前进程可见的 GitHub Token（可能为空）。
// 优先级：环境变量 > 设置页保存的加密 Token。
func (g GitHub) Token() string {
	name := g.TokenEnv
	if name == "" {
		name = "MIRRORLENS_GITHUB_TOKEN"
	}
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	return strings.TrimSpace(g.TokenPlain)
}

// HasToken 表示「有可用凭据」，用于设置页显示已配置/未配置，不暴露内容。
func (g GitHub) HasToken() bool { return g.Token() != "" }

// Network 控制回源的 IP 协议族选择。
// auto = 双栈竞速，先握手成功者优先（默认）；v4/v6 = 只用该族。
type Network struct {
	IPFamily string `yaml:"ip_family"`
}

// Sources 是多源调度；enabled=false 时只走官方源。
type Sources struct {
	Enabled       bool     `yaml:"enabled"`
	MaxCandidates int      `yaml:"max_candidates"`
	StickyTTL     Duration `yaml:"sticky_ttl"`
	FailCooldown  Duration `yaml:"fail_cooldown"`
	// MaxPerSource 单源并发回源上限；0 取默认 4，负数不限。
	MaxPerSource int `yaml:"max_per_source"`
	// Dynamic 按实测吞吐在 1..MaxPerSource 间自动调并发（AIMD）：
	// 排队且吞吐不退步就加一路，吞吐掉 40% 或失败就减。
	// 3.0 默认关闭：容量模型改为固定 headroom，AIMD 不再参与派发。
	Dynamic bool `yaml:"dynamic"`
	// Headroom 是普通派发相对硬上限的比例：dispatch_cap = max(1, min(hard-1, floor(hard*headroom)))。
	// 剩下的名额留给换源/中途接管的 handover，它们到 hard_max 才停。
	Headroom float64 `yaml:"headroom"`
	// Admission 是准入模式：observe / blocking / wait_then_fallback / non_blocking。
	Admission string `yaml:"admission"`
	// WaitTimeout 是 wait_then_fallback 的最长等待，超时后组内换源。
	WaitTimeout Duration `yaml:"wait_timeout"`
	// B 档与预检的独立配额，0 取默认 4。它们不进 max_per_source 账本。
	PreflightConcurrency int `yaml:"preflight_concurrency"`
	RelayConcurrency     int `yaml:"relay_concurrency"`
	GitConcurrency       int `yaml:"git_concurrency"`

	// 源站生命周期，0 表示用默认值。
	// ArchiveDays：dead/blocked 维持 14 天自动归档
	// CleanupDays：归档 180 天后删除，负数永不删
	// RecoveryMinutes：死源最多 60 分钟探测一次
	ArchiveDays     int `yaml:"archive_days"`
	CleanupDays     int `yaml:"cleanup_days"`
	RecoveryMinutes int `yaml:"recovery_minutes"`
}

// Parallel 是多源分片并行下载，只在有可信整份摘要时启用：
// 分片来自不同源，拼错一片只能靠最终哈希发现。
type Parallel struct {
	Enabled   bool  `yaml:"enabled"`
	MinSizeMB int64 `yaml:"min_size_mb"` // 小于此尺寸不值得分片，握手更慢
	ChunkMB   int64 `yaml:"chunk_mb"`    // 单片大小
	Workers   int   `yaml:"workers"`     // 同时下载几片
	// DisableTailVerify 关掉「尾部扣留」：正常情况下最后一段字节要等
	// 整份 SHA-256 对上才放给客户端，关掉就退回边下边发的旧行为。
	DisableTailVerify bool `yaml:"disable_tail_verify"`
	// RangeTTL 是「该源不支持 Range」这条结论的缓存时长。过期后重新预检，
	// 免得把后来修好 Range 的源永久挡在分片之外。0 表示每次都探。
	RangeTTL Duration `yaml:"range_ttl"`
	// DegradeMBps 是降级判据：星标源最近 3 次真实单流都低于这个速度（MB/s）
	// 才临时改走并行。没有真实样本时一律信星标源。
	DegradeMBps int64 `yaml:"degrade_mbps"`
	// DegradeHoldMin 是降级后的冷却分钟数：并行跑这么久再放一次单流试探。
	DegradeHoldMin int `yaml:"degrade_hold_min"`

	// 单流下载中的实时判速与换源。
	// WatchMBps/WatchSec：窗口内平均低于 WatchMBps 判为慢。
	// SwitchFloorMiBPerSec：绝对速度下限 F（动态门槛 T_i=max(F,P_i/1.3,C×1.2) 的一项）。
	// SwitchMinFileMiB：小于此尺寸不参与换源，重下不划算。
	// SwitchMaxSentMiB：已发字节的绝对上限；运行时再裁剪到 150MiB 硬上限，
	// 实际 gate 为 min(min(本值,150MiB), 0.8×total)。
	WatchMBps int64 `yaml:"watch_mbps"`
	WatchSec  int   `yaml:"watch_sec"`
	// SeamlessSwitch 开启无感换源：大文件单流下载中源站变慢时，后台自动换源，客户端不中断。默认 false。
	SeamlessSwitch       bool  `yaml:"seamless_switch"`
	SwitchFloorMiBPerSec int64 `yaml:"switch_floor_mib_per_sec"`
	SwitchMinFileMiB     int64 `yaml:"switch_min_file_mib"`
	SwitchMaxSentMiB     int64 `yaml:"switch_max_sent_mib"`
	SwitchMax            int   `yaml:"switch_max"`
	SwitchGapSec         int   `yaml:"switch_gap_sec"`
}

// MaxSwitchSentMiB 是已发字节上限的程序硬上限。
const MaxSwitchSentMiB = 150

// NormalizeMaxSentMiB 统一 UI、API 与运行时的已发上限语义：
// <=0 视为使用 150MiB 硬上限，>150 裁剪到 150。
func NormalizeMaxSentMiB(v int64) int64 {
	if v <= 0 || v > MaxSwitchSentMiB {
		return MaxSwitchSentMiB
	}
	return v
}

// Private 是带凭据（PAT）的私有请求的加速策略：凭据只发给显式信任的
// 自建中转；没配置或中转故障就回退官方多连接并行。
type Private struct {
	// BreakAfter 连续失败几次熔断；BreakSeconds 熔断时长。
	BreakAfter   int `yaml:"break_after"`
	BreakSeconds int `yaml:"break_seconds"`
	// FallbackConcurrency 回退官方时最多几个文件同时在下载。
	FallbackConcurrency int `yaml:"fallback_concurrency"`
}

// Relay 控制「信任中转」的 IP 钉死与解析参数。
// 中继本身是 sources 里 trusted=1 的源，域名来自 base_url；这里只放
// 全局策略，具体每个中继钉住的 IP 存库、可在面板逐个修改。
type Relay struct {
	// PinGraceHours 首次解析失败后的迁移窗口（小时），0 = 24。
	// 窗口内沿用旧版系统解析并告警，到期仍失败则禁止未钉 IP 的拨号。
	PinGraceHours int `yaml:"pin_grace_hours"`
	// ResolverTimeout 单次 DNS 解析超时，0 = 5s。
	ResolverTimeout Duration `yaml:"resolver_timeout"`
}

// Hedge 控制上游响应头的延迟对冲：首选源迟迟不回响应头时，
// 并行向第二个源发同一请求，谁先交出「符合本次请求语义」的响应头用谁。
// 只在首选源慢的时候多打一个请求，正常情况零成本。
type Hedge struct {
	Enabled bool `yaml:"enabled"`
	// AfterMS 是耐心预算：首选源这么多毫秒还没吐响应头，才启动第二个源。
	AfterMS int `yaml:"after_ms"`
	// GraceMS 只用于条件请求：备用源先回 200 时，再等首选源这么久，
	// 看它是否回 304。304 能省掉一次整文件下载，值得这几十毫秒。
	GraceMS int `yaml:"grace_ms"`
}

// Auth 控制代理路径（/raw /http /git /v2）的访问。
// 默认放行：本服务就是代理，公共加速站不该先要 token；
// require_token=true 时非浏览器客户端必须带 Access Token。
type Auth struct {
	RequireToken bool `yaml:"require_token"`
}

// Security 控制普通域名出站的安全策略，启动时读取，重启生效。
type Security struct {
	AllowFakeIP bool `yaml:"allow_fakeip"`
}

type Config struct {
	Security Security       `yaml:"security"`
	Addr     string         `yaml:"addr"`
	Data     string         `yaml:"data"`
	NoSeed   bool           `yaml:"no_seed"`
	Cache    Cache          `yaml:"cache"`
	Janitor  Janitor        `yaml:"janitor"`
	Raw      Raw            `yaml:"raw"`
	Git      Git            `yaml:"git"`
	Registry Registry       `yaml:"registry"`
	GitHub   GitHub         `yaml:"github"`
	Network  Network        `yaml:"network"`
	Sources  Sources        `yaml:"sources"`
	Parallel Parallel       `yaml:"parallel"`
	Private  Private        `yaml:"private"`
	Relay    Relay          `yaml:"relay"`
	Hedge    Hedge          `yaml:"hedge"`
	Probe    Probe          `yaml:"probe"`
	Auth     Auth           `yaml:"auth"`
	Limits   limits.Config  `yaml:"limits"`
	Metrics  Metrics        `yaml:"metrics"`
	Access   Access         `yaml:"access"`
	Backup   Backup         `yaml:"backup"`
	CDN      CDN            `yaml:"cdn"`
	Logging  logging.Config `yaml:"logging"`
}

// Access 是入口访问控制。默认两份名单都空 = 放行所有来源，
// 只有显式配置才生效；scope 决定约束面板还是连加速路径一起管。
type Access struct {
	// Allow 为空表示不限来源；非空时只有命中的来源放行。
	Allow limits.StrList `yaml:"allow_cidrs"`
	// Deny 优先于 Allow，命中直接拒绝。
	Deny limits.StrList `yaml:"deny_cidrs"`
	// Scope 为 panel（默认，只管面板与 /api）或 all（含加速路径）。
	Scope string `yaml:"scope"`
}

// Backup 是数据库的每日快照：VACUUM INTO 出一个独立文件，
// 防的是误删、迁移失败、索引损坏，不是磁盘故障（那层靠 RAID/快照）。
type Backup struct {
	Enabled bool `yaml:"enabled"`
	// Keep 是保留份数，按日期滚动删除更早的。
	Keep int `yaml:"keep"`
	// Dir 为空时用 <data>/backup。
	Dir string `yaml:"dir"`
}

// CDN 控制边缘缓存语义。默认关闭时只发 60 秒保守 TTL，
// 开启后把条目 TTL 让给 CDN，并加 Age / Cache-Tag 便于清理。
type CDN struct {
	Enabled bool `yaml:"enabled"`
	// MaxAge 是边缘 TTL 上限（秒），0 沿用条目 TTL。
	// 必须设上限：release 资产同名覆盖常见，缓存太久会发旧包。
	MaxAge int `yaml:"max_age"`
}

// Metrics 控制 Prometheus 抓取口。
type Metrics struct {
	Enabled bool `yaml:"enabled"`
	// RequireToken 为 true 时 /metrics 要面板登录或 Access Token。
	RequireToken bool `yaml:"require_token"`
}

// Probe 探测开关。探测会请求用户填的地址，默认只允许公网，防 SSRF。
type Probe struct {
	AllowPrivate bool `yaml:"allow_private"`
	// 探测节奏：多久跑一轮、并发几台、单源超时、每轮采样多少数据。
	// 采样越大判速越准，但每台源每轮都要背这部分流量。
	IntervalSec int `yaml:"interval_sec"`
	Concurrency int `yaml:"concurrency"`
	TimeoutSec  int `yaml:"timeout_sec"`
	SampleMiB   int `yaml:"sample_mib"`

	// HostProbeRepos 是 Foreign Host 探测仓库映射的唯一正式来源。
	// 键为 Host（唯一受限通配键 "*.pkg.dev" 除外），值为该 Host 上真实存在的代表仓库。
	HostProbeRepos map[string]string `yaml:"host_probe_repos"`
	// HostProbeIntervalSec 是 Host 能力全量对账周期（默认 21600 秒）。
	// 与上面的通用 IntervalSec 语义不同，不得互相替代。
	HostProbeIntervalSec int `yaml:"host_probe_interval_sec"`
	// HostProbeScanSec 是到期任务扫描周期（默认 30 秒）。
	HostProbeScanSec int `yaml:"host_probe_scan_sec"`
}

// Default 是没有配置文件时的默认值。
func Default() *Config {
	return &Config{
		Addr: ":8080",
		Data: "/data",
		Cache: Cache{
			MaxFileMB: 256,
			MaxGB:     100,
			WarnAt:    0.9,
			RecoverAt: 0.85,
		},
		Janitor: Janitor{
			Interval:     Duration{10 * time.Minute},
			PartialTTL:   Duration{24 * time.Hour},
			ExpiredGrace: Duration{72 * time.Hour},
		},
		Raw: Raw{TTL: Duration{300 * time.Second}},
		Git: Git{TTL: Duration{30 * time.Second}},
		Registry: Registry{
			Enabled:       true,
			Docker:        true,
			GHCR:          true,
			Upstream:      "registry-1.docker.io",
			MaxFileMB:     4096,
			TagTTL:        Duration{300 * time.Second},
			TokenCacheMax: 1024,
			MultiOriginHosts: []string{
				"gcr.io",
				"registry.k8s.io",
				"*.pkg.dev",
				"quay.io",
				"mcr.microsoft.com",
				"registry.gitlab.com",
				"public.ecr.aws",
				"cgr.dev",
				"lscr.io",
			},
		},
		Sources: Sources{
			Enabled:              true,
			MaxCandidates:        3,
			StickyTTL:            Duration{10 * time.Minute},
			FailCooldown:         Duration{5 * time.Minute},
			MaxPerSource:         4,
			Dynamic:              false,
			Headroom:             0.8,
			Admission:            "wait_then_fallback",
			WaitTimeout:          Duration{2 * time.Second},
			PreflightConcurrency: 4,
			RelayConcurrency:     4,
			GitConcurrency:       4,

			ArchiveDays:     14,
			CleanupDays:     180,
			RecoveryMinutes: 60,
		},
		Parallel: Parallel{
			Enabled:   true,
			MinSizeMB: 8,
			ChunkMB:   4,
			// 4 是实测拐点：南大 GHCR 对同一出口的连接数限速很凶，
			// 8 并发反而把每连接压到 0.2-0.4MB/s，总速不如 4。
			Workers:  4,
			RangeTTL: Duration{6 * time.Hour},
			// 低于 4MB/s 才算「慢」：常见镜像站单流能到 10-30MB/s，
			// 4 以下并行才有明显收益，再高容易误判。
			DegradeMBps:    4,
			DegradeHoldMin: 30,
			// 单流实时判速：10 秒窗口低于 3MB/s 视为慢。
			// 小文件重下不划算，30MiB 起才考虑换源；已发上限由 0.8×total 主导（绝对上限 150MiB）。
			WatchMBps:            3,
			WatchSec:             10,
			SwitchFloorMiBPerSec: 1,
			SwitchMinFileMiB:     30,
			SwitchMaxSentMiB:     150,
			SwitchMax:            2,
			SwitchGapSec:         30,
		},
		GitHub:  GitHub{Enabled: true, TokenEnv: "MIRRORLENS_GITHUB_TOKEN"},
		Network: Network{IPFamily: "auto"},
		Private: Private{
			BreakAfter:          3,
			BreakSeconds:        60,
			FallbackConcurrency: 2,
		},
		Relay: Relay{
			PinGraceHours:   24,
			ResolverTimeout: Duration{5 * time.Second},
		},
		Hedge: Hedge{Enabled: true, AfterMS: 1000, GraceMS: 300},
		Probe: Probe{AllowPrivate: false,
			IntervalSec: 30, Concurrency: 8, TimeoutSec: 45, SampleMiB: 4,
			HostProbeRepos: map[string]string{
				"gcr.io":              "distroless/static:nonroot",
				"registry.k8s.io":     "pause:3.9",
				"*.pkg.dev":           "google-samples/containers/gke/hello-app:1.0",
				"quay.io":             "prometheus/busybox:latest",
				"mcr.microsoft.com":   "hello-world:latest",
				"registry.gitlab.com": "gitlab-org/cli:latest",
				"public.ecr.aws":      "docker/library/alpine:latest",
				"cgr.dev":             "chainguard/static:latest",
				"lscr.io":             "linuxserver/traefik",
			},
			HostProbeIntervalSec: 21600,
			HostProbeScanSec:     30,
		},
		Auth:    Auth{RequireToken: false},
		Limits:  limits.Default(),
		Backup:  Backup{Enabled: true, Keep: 7},
		Access:  Access{Scope: "panel"},
		Metrics: Metrics{Enabled: true},
		CDN:     CDN{Enabled: false, MaxAge: 300},
	}
}

// requireHostProbeFields 检查已有配置文件是否显式给出三个 Host Probe 必需字段。
// 全新安装（无配置文件，走 Default()）不经过这里。
func RequireHostProbeFields(b []byte) error {
	var doc struct {
		Probe map[string]any `yaml:"probe"`
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil // 交给后续 yaml.Unmarshal 报具体错误
	}
	for _, key := range []string{"host_probe_repos", "host_probe_interval_sec", "host_probe_scan_sec"} {
		if _, ok := doc.Probe[key]; !ok {
			return fmt.Errorf("配置缺少 probe.%s；3.5.25 起该字段为必需（全新安装请用 Default() 生成配置）", key)
		}
	}
	return nil
}

// Load 读配置文件，不存在则用默认值（path 为空也一样）。
// 显式指定的路径读不到要报错，否则打错文件名会静默跑默认值。
func Load(path string, required bool) (*Config, error) {
	c := Default()
	if path == "" {
		return c, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) && !required {
			return c, nil
		}
		return nil, err
	}
	// D-CONFIG-4：已有配置文件缺少三个必需字段时 fail-fast，
	// 不从 Default()/旧字段/环境变量静默补齐。
	if err := RequireHostProbeFields(b); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	// 显式空 map 不能被 Default() 的预置表污染：Unmarshal 到已有 map 不会清空它。
	c.Probe.HostProbeRepos = nil
	if err := yaml.Unmarshal(b, c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := c.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	// 拼错的键会被 yaml 静默忽略并回落到默认值，启动时只提示、不阻止。
	for _, f := range unknownYAMLFields(b) {
		log.Printf("配置警告: %s 中的 %q 不是已知配置项，已忽略；若是拼写错误请修正", path, f)
	}
	return c, nil
}

func (c *Config) validateHostProbe() error {
	// D-CONFIG-3：两个周期必须为正、且秒数转 time.Duration 不溢出。
	const maxSeconds = int64(^uint64(0)>>1) / int64(time.Second)
	for name, sec := range map[string]int{
		"host_probe_interval_sec": c.Probe.HostProbeIntervalSec,
		"host_probe_scan_sec":     c.Probe.HostProbeScanSec,
	} {
		if sec <= 0 {
			return fmt.Errorf("probe.%s 必须大于 0", name)
		}
		if int64(sec) > maxSeconds {
			return fmt.Errorf("probe.%s 超出 time.Duration 上限", name)
		}
	}
	// D-CONFIG-1 + D-RESOLVE：键规范化顺序——字面 *.pkg.dev 走专用规则，
	// 其余键一律 registryhost.Normalize，错误或空结果均拒绝；其他通配表达式拒绝。
	normalized := make(map[string]string, len(c.Probe.HostProbeRepos))
	for raw, repo := range c.Probe.HostProbeRepos {
		if strings.TrimSpace(repo) == "" {
			return fmt.Errorf("probe.host_probe_repos[%q] 的仓库不能为空", raw)
		}
		var key string
		if raw == "*.pkg.dev" {
			key = raw
		} else {
			if strings.Contains(raw, "*") {
				return fmt.Errorf("probe.host_probe_repos 中 %q 不是允许的通配键（仅允许 *.pkg.dev）", raw)
			}
			n, err := registryhost.Normalize(raw)
			if err != nil || n == "" {
				return fmt.Errorf("probe.host_probe_repos 中 Host %q 无效", raw)
			}
			key = n
		}
		if _, dup := normalized[key]; dup {
			return fmt.Errorf("probe.host_probe_repos 规范化后键冲突：%q", key)
		}
		normalized[key] = repo
	}
	c.Probe.HostProbeRepos = normalized
	return nil
}

func (c *Config) Validate() error {

	if err := c.validateHostProbe(); err != nil {
		return err
	}
	if c.Addr == "" {
		return fmt.Errorf("addr 不能为空")
	}
	if c.Data == "" {
		return fmt.Errorf("data 不能为空")
	}
	switch strings.ToLower(c.Logging.Format) {
	case "", "text", "json":
	default:
		return fmt.Errorf("logging.format 只支持 text/json，收到 %q", c.Logging.Format)
	}
	switch strings.ToLower(c.Logging.Level) {
	case "", "debug", "info", "warn", "warning", "error":
	default:
		return fmt.Errorf("logging.level 只支持 debug/info/warn/error，收到 %q", c.Logging.Level)
	}
	if c.Access.Scope == "" {
		c.Access.Scope = "panel"
	}
	switch c.Access.Scope {
	case "panel", "all":
	default:
		return fmt.Errorf("access.scope 只能是 panel 或 all，收到 %q", c.Access.Scope)
	}
	for _, raw := range append(append([]string{}, c.Access.Allow...), c.Access.Deny...) {
		if _, err := ParseCIDR(raw); err != nil {
			return fmt.Errorf("access 网段 %q 无效: %w", raw, err)
		}
	}
	for i := range c.Access.Allow {
		c.Access.Allow[i] = strings.TrimSpace(c.Access.Allow[i])
	}
	for i := range c.Access.Deny {
		c.Access.Deny[i] = strings.TrimSpace(c.Access.Deny[i])
	}

	if c.Backup.Keep < 1 || c.Backup.Keep > 365 {
		return fmt.Errorf("backup.keep 应在 1~365 之间，收到 %d", c.Backup.Keep)
	}
	if c.Cache.MaxFileMB < 0 || c.Registry.MaxFileMB < 0 || c.Cache.MaxGB < 0 || c.Cache.MinFreeGB < 0 || c.Registry.TokenCacheMax < 0 {
		return fmt.Errorf("容量上限不能是负数")
	}
	// 私有认证：开关与 Access Token 必须同时成立，不能静默降级。
	if c.Registry.PrivateAuthEnabled {
		if !c.Auth.RequireToken {
			return fmt.Errorf("registry.private_auth_enabled=true 必须同时 auth.require_token=true")
		}
		if len(c.Registry.PrivateAuthHosts) == 0 {
			return fmt.Errorf("registry.private_auth_enabled=true 但 private_auth_hosts 为空")
		}
		seen := map[string]bool{}
		for i, raw := range c.Registry.PrivateAuthHosts {
			h := strings.ToLower(strings.TrimSpace(raw))
			if h == "" {
				return fmt.Errorf("registry.private_auth_hosts[%d] 为空", i)
			}
			if strings.ContainsAny(h, ":/") {
				return fmt.Errorf("registry.private_auth_hosts 只接受精确 Host，收到 %q", raw)
			}
			if seen[h] {
				return fmt.Errorf("registry.private_auth_hosts 重复: %q", h)
			}
			seen[h] = true
			c.Registry.PrivateAuthHosts[i] = h
		}
	}
	if c.Raw.TTL.Duration < 0 || c.Git.TTL.Duration < 0 || c.Registry.TagTTL.Duration < 0 {
		return fmt.Errorf("TTL 不能是负数")
	}
	if c.CDN.MaxAge < 0 {
		return fmt.Errorf("cdn.max_age 不能是负数")
	}
	if c.Cache.WarnAt < 0 || c.Cache.WarnAt > 1 || c.Cache.RecoverAt < 0 || c.Cache.RecoverAt > 1 {
		return fmt.Errorf("cache.warn_at / recover_at 是 0~1 的比例")
	}
	if c.Cache.WarnAt > 0 && c.Cache.RecoverAt >= c.Cache.WarnAt {
		return fmt.Errorf("cache.recover_at 必须小于 warn_at，否则告警永远不会复位")
	}
	if c.Janitor.Interval.Duration <= 0 {
		return fmt.Errorf("janitor.interval 必须大于 0")
	}
	if c.Private.BreakAfter < 0 || c.Private.BreakSeconds < 0 || c.Private.FallbackConcurrency < 0 {
		return fmt.Errorf("private 的熔断与并发参数不能是负数")
	}
	if c.Relay.PinGraceHours < 0 {
		return fmt.Errorf("relay.pin_grace_hours 不能是负数")
	}
	if c.Relay.ResolverTimeout.Duration < 0 {
		return fmt.Errorf("relay.resolver_timeout 不能是负数")
	}
	switch c.Network.IPFamily {
	case "", "auto":
		c.Network.IPFamily = "auto"
	case "v4", "v6":
	default:
		return fmt.Errorf("network.ip_family 只能是 auto/v4/v6，收到 %q", c.Network.IPFamily)
	}
	if c.Janitor.PartialTTL.Duration < 0 || c.Janitor.ExpiredGrace.Duration < 0 {
		return fmt.Errorf("janitor 的时限不能是负数")
	}
	if c.Sources.Enabled {
		if c.Sources.MaxCandidates < 1 || c.Sources.MaxCandidates > 10 {
			return fmt.Errorf("sources.max_candidates 取值 1~10")
		}
		if c.Sources.MaxPerSource > 64 {
			return fmt.Errorf("sources.max_per_source 过大：%d", c.Sources.MaxPerSource)
		}
		if c.Sources.Headroom < 0 || c.Sources.Headroom > 1 {
			return fmt.Errorf("sources.headroom 取值 (0,1]，当前 %v", c.Sources.Headroom)
		}
		switch c.Sources.Admission {
		case "", "observe", "blocking", "wait_then_fallback", "non_blocking":
		default:
			return fmt.Errorf("sources.admission 只能是 observe/blocking/wait_then_fallback/non_blocking")
		}
		if c.Sources.WaitTimeout.Duration < 0 {
			return fmt.Errorf("sources.wait_timeout 不能是负数")
		}
		for name, v := range map[string]int{
			"preflight_concurrency": c.Sources.PreflightConcurrency,
			"relay_concurrency":     c.Sources.RelayConcurrency,
			"git_concurrency":       c.Sources.GitConcurrency,
		} {
			if v < 0 || v > 64 {
				return fmt.Errorf("sources.%s 取值 0~64", name)
			}
		}
		if c.Sources.StickyTTL.Duration < 0 || c.Sources.FailCooldown.Duration < 0 {
			return fmt.Errorf("sources 的时间不能是负数")
		}
	}
	if c.Parallel.Enabled {
		if c.Parallel.MinSizeMB < 0 || c.Parallel.ChunkMB <= 0 {
			return fmt.Errorf("parallel.chunk_mb 必须大于 0，min_size_mb 不能是负数")
		}
		if c.Parallel.Workers < 2 || c.Parallel.Workers > 16 {
			return fmt.Errorf("parallel.workers 取值 2~16")
		}
	}
	if c.Registry.Enabled {
		u := strings.TrimSpace(c.Registry.Upstream)
		if u == "" {
			return fmt.Errorf("registry.upstream 不能为空")
		}
		// 3.5.24：严格纯主机名。只借 registryhost.Normalize 的语法规则做校验，
		// 不采用它的 docker.io 别名回写——registry-1.docker.io 必须保留为实际路由 Host；
		// Normalize 的返回值只用于生成 RegistryEndpoint.CanonicalHost。
		h := strings.ToLower(strings.TrimRight(u, "."))
		if h == "" {
			return fmt.Errorf("registry.upstream 不能为空")
		}
		if _, err := registryhost.Normalize(h); err != nil {
			return fmt.Errorf("registry.upstream 只写纯主机名（不含 Scheme/端口/路径/凭据/IP），比如 registry-1.docker.io：%w", err)
		}
		c.Registry.Upstream = h
		if err := c.normalizeHostPolicy(); err != nil {
			return err
		}
	}
	return nil
}

// normalizeHostPolicy 把多源范围和访问拒绝列表收敛成运行时可直接比较的
// 规范形式。multi_origin_hosts 允许一个受限的 Artifact Registry 模式
// "*.pkg.dev"；它不表示所有 *.pkg.dev，运行时仍要过 IsArtifactRegistry。
func (c *Config) normalizeHostPolicy() error {
	scope := make([]string, 0, len(c.Registry.MultiOriginHosts))
	seenScope := map[string]bool{}
	for _, raw := range c.Registry.MultiOriginHosts {
		v := strings.ToLower(strings.TrimSpace(raw))
		if v == "" {
			return fmt.Errorf("registry.multi_origin_hosts 不能包含空项")
		}
		if v == "*.pkg.dev" {
			if !seenScope[v] {
				seenScope[v] = true
				scope = append(scope, v)
			}
			continue
		}
		h, err := registryhost.Check(v)
		if err != nil {
			return fmt.Errorf("registry.multi_origin_hosts 中的 %q 无效: %w", raw, err)
		}
		if h == "docker.io" || h == "registry-1.docker.io" || h == "ghcr.io" {
			return fmt.Errorf("registry.multi_origin_hosts 不接受 %s；请使用对应的通道开关", h)
		}
		if !seenScope[h] {
			seenScope[h] = true
			scope = append(scope, h)
		}
	}
	c.Registry.MultiOriginHosts = scope

	disabled := make([]string, 0, len(c.Registry.DisabledHosts))
	seenDisabled := map[string]bool{}
	for _, raw := range c.Registry.DisabledHosts {
		h, err := registryhost.Check(raw)
		if err != nil {
			return fmt.Errorf("registry.disabled_hosts 中的 %q 无效: %w", raw, err)
		}
		if h == "" {
			return fmt.Errorf("registry.disabled_hosts 不能包含空项")
		}
		if h == "docker.io" || h == "registry-1.docker.io" || h == "ghcr.io" {
			return fmt.Errorf("registry.disabled_hosts 不接受 %s；请使用对应的通道开关", h)
		}
		if !seenDisabled[h] {
			seenDisabled[h] = true
			disabled = append(disabled, h)
		}
	}
	c.Registry.DisabledHosts = disabled
	return nil
}

// unknownYAMLFields 列出 Config 结构体里不存在的 YAML 路径，按字典序返回。
// 只用于启动提示：拼错的键会被 yaml 静默忽略，最后悄悄用默认值。
func unknownYAMLFields(b []byte) []string {
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil || len(doc.Content) == 0 {
		return nil
	}
	known := yamlPaths(reflect.TypeOf(Config{}))
	// map 字段的子键是动态的，不能按结构体路径校验；但不递归会漏掉更深层的
	// 拼写错误，这里只跳过 map 自身的子树。
	mapPaths := yamlMapPaths(reflect.TypeOf(Config{}))
	var out []string
	var walk func(*yaml.Node, string)
	walk = func(n *yaml.Node, prefix string) {
		if n == nil || n.Kind != yaml.MappingNode {
			return
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			p := k.Value
			if prefix != "" {
				p = prefix + "." + k.Value
			}
			if !known[p] {
				out = append(out, p)
				continue
			}
			if mapPaths[p] {
				continue
			}
			walk(v, p)
		}
	}
	walk(doc.Content[0], "")
	sort.Strings(out)
	return out
}

// yamlMapPaths 返回所有 map[string]... 字段的完整 yaml 路径。
func yamlMapPaths(t reflect.Type) map[string]bool {
	out := map[string]bool{}
	var walk func(reflect.Type, string)
	walk = func(t reflect.Type, prefix string) {
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		if t == reflect.TypeOf(Duration{}) || t.Kind() != reflect.Struct {
			return
		}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if f.PkgPath != "" {
				continue
			}
			name := strings.Split(f.Tag.Get("yaml"), ",")[0]
			if name == "" || name == "-" {
				continue
			}
			p := name
			if prefix != "" {
				p = prefix + "." + name
			}
			ft := f.Type
			for ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Map {
				out[p] = true
			}
			walk(ft, p)
		}
	}
	walk(t, "")
	return out
}

// yamlPaths 用反射展开结构体的 yaml 键，得到完整路径集合。
// map 的键是动态的，不参与校验；Duration 有自己的反序列化，视为叶子。
func yamlPaths(t reflect.Type) map[string]bool {
	out := map[string]bool{}
	durationType := reflect.TypeOf(Duration{})
	var walk func(reflect.Type, string)
	walk = func(t reflect.Type, prefix string) {
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		if t == durationType || t.Kind() == reflect.Map || t.Kind() != reflect.Struct {
			return
		}
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if f.PkgPath != "" { // 未导出字段
				continue
			}
			tag := f.Tag.Get("yaml")
			if tag == "-" {
				continue
			}
			parts := strings.Split(tag, ",")
			name := parts[0]
			inline := false
			for _, opt := range parts[1:] {
				if opt == "inline" {
					inline = true
				}
			}
			ft := f.Type
			for ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if inline || (name == "" && f.Anonymous) {
				walk(ft, prefix)
				continue
			}
			if name == "" {
				name = strings.ToLower(f.Name)
			}
			p := name
			if prefix != "" {
				p = prefix + "." + name
			}
			out[p] = true
			walk(ft, p)
		}
	}
	walk(t, "")
	return out
}

// CacheDir 返回最终缓存目录。
func (c *Config) CacheDir() string {
	if c.Cache.Dir != "" {
		return c.Cache.Dir
	}
	return strings.TrimRight(c.Data, "/") + "/cache"
}

// ParseCIDR 解析一条网段配置：既接受 10.0.0.0/8，也接受单个 IP（自动补 /32、/128）。
func ParseCIDR(raw string) (netip.Prefix, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return netip.Prefix{}, fmt.Errorf("空网段")
	}
	if strings.Contains(raw, "/") {
		return netip.ParsePrefix(raw)
	}
	ip, err := netip.ParseAddr(raw)
	if err != nil {
		return netip.Prefix{}, err
	}
	return netip.PrefixFrom(ip, ip.BitLen()), nil
}
