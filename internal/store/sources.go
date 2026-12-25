package store

import (
	"database/sql"
	"errors"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/registryhost"
)

// minProxySpeedBytes 是单条真实吞吐样本的最小字节数。
// 与 gateway.minSpeedSample 必须一致：写入门槛 16MiB、读门槛 64MiB 时，
// 16–64MiB 的样本永远读不到，等于白记。
const minProxySpeedBytes = 16 << 20

// sampleKind 把「实际请求协议」映射到「样本族」。
//
// 探针只覆盖 docker/ghcr/github 三类（runner.allKinds），而 raw 和 release
// 都是走 GitHub 族代理取内容，能力判断也共用 github_cap。如果不映射，
// 这两条路径永远查不到样本，Samples=0 时评分退化成 0.5 先验，等于不参与排序。
//
// git 不映射：它有自己的 git_cap，且 github 探针测的是 4MB raw 抓取，
// 与 git smart HTTP 的吞吐口径不同，借用会污染解释。
func sampleKind(kind string) string {
	// Registry 的每个 Host 是独立调度族，但探测样本按「registry」共用一个族：
	// 样本只反映这台源到 Registry Host 的链路质量，分 host 反而让新 Host 没有先验。
	if strings.HasPrefix(kind, "registry:") {
		return "registry"
	}
	switch kind {
	case "raw", "release":
		return "github"
	default:
		return kind
	}
}

// proxySpeedMaxAgeSec 是真实速度样本的绝对寿命。72h 半衰期只是相对权重，
// 加权平均会把共同衰减约掉，7 天前的样本照样能算出速度，所以必须有硬期限。
const proxySpeedMaxAgeSec = 7 * 24 * 3600

// SourceStat 是调度用的源画像。
// 速度与延迟只取探测样本（checks.tier >= 2）；代理请求不写进 checks，
// 否则「本机到源站」和「用户到本机」两段会混成一个数字。
type SourceStat struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	BaseURL string `json:"base_url"`
	Status  string `json:"status"`
	// Preferred 用户手动设为优先，调度时排在前面。
	Preferred bool `json:"preferred"`
	// GroupRank 所属分组的优先级，未分组给 999（排在所有组之后）。
	GroupRank int `json:"group_rank"`
	// GhcrPrefix 代 ghcr 时是否用带 ghcr.io 前缀的路径格式（见 Source.GhcrPrefix）。
	GhcrPrefix bool  `json:"ghcr_prefix"`
	Samples    int   `json:"samples"`
	OK         int   `json:"ok"`
	LatencyMS  int64 `json:"latency_ms"` // 样本中位数
	SpeedKBps  int64 `json:"speed_kbps"` // 样本中位数
	LastTS     int64 `json:"last_ts"`
	// Trust 是这台源在该类型上的可信度级别（见 trust.go）
	Trust int `json:"trust"`
	// RangeCap 是最近一次 Range 预检结论：1 支持，0 不支持，-1 没测过。
	// RangeAt 是那次预检的时间戳，过期要重测。
	RangeCap int   `json:"range_cap"`
	RangeAt  int64 `json:"range_at"`
	// RegistryPath 是该源对 RepoHost 已验证的路径模式（native | host_prefix）。
	// 只有 registry:<host> 查询会填；调度时与 RegistryCap 一起作为不可拆分的选路依据。
	RegistryPath string `json:"registry_path_mode,omitempty"`
	// LastSuccess 是 recovery 行记录的成功结论时间（Unix 秒）。只给调度
	// 缓存的 TTL 实时检查用，不对外暴露。
	LastSuccess int64 `json:"-"`
}

const sourceSampleWindow = 10

// HealthFails 某协议族连续失败到这个次数，就把它从该协议的候选里摘掉。
// 只影响这一个协议，源站整体状态和其他协议不受牵连。
const HealthFails = 3

// Family 把请求类型归到协议族：docker / ghcr / github / git。
// raw、release 是 GitHub 内容的另一种地址形态，健康度跟 github 一致。
func Family(kind string) string {
	// Registry 是独立协议族：既不能记进 docker，也不能落进 default 的 github。
	if strings.HasPrefix(kind, "registry:") {
		return "registry"
	}
	switch kind {
	case "registry":
		return "registry"
	case "docker":
		return "docker"
	case "ghcr":
		return "ghcr"
	case "git":
		return "git"
	default:
		return "github"
	}
}

// NoteProbe 记一次协议族探测结果：成功清零并记时间，失败累加。
// 与源站整体 status 分开：那边答「这台还活着吗」，这里答「这个协议还灵吗」。
func (s *Store) NoteProbe(id int64, family string, ok bool) error {
	return s.NoteProbeScoped(id, family, "", ok)
}

// NoteProbeScoped 记录一次探测结果。
//
// Registry 探测结果必须走 CommitHostProbe：它需要探测起点的代次/摘要做
// 事务内校验，并同时维护 recovery。这里直接拒绝，避免出现只写 scoped、
// 不校验代次、不更新 recovery 的第二条写路径。
// 其他 family 的历史语义不变：按 (source_id, family) 聚合，scope 不参与。
func (s *Store) NoteProbeScoped(id int64, family, scope string, ok bool) error {
	if family == "registry" {
		return errors.New("registry 探测结果必须经 CommitHostProbe 写入")
	}
	_ = scope
	now := time.Now().Unix()
	if ok {
		_, err := s.db.Exec(`INSERT INTO source_health(source_id, family, fails, ok_at, last_at)
			VALUES(?,?,0,?,?)
			ON CONFLICT(source_id, endpoint_id, family) DO UPDATE SET fails=0, ok_at=excluded.ok_at, last_at=excluded.last_at`,
			id, family, now, now)
		return err
	}
	_, err := s.db.Exec(`INSERT INTO source_health(source_id, family, fails, last_at)
		VALUES(?,?,1,?)
		ON CONFLICT(source_id, endpoint_id, family) DO UPDATE SET fails=fails+1, last_at=excluded.last_at`,
		id, family, now)
	return err
}

// ScopedHealthOf 返回某个源按 (family,scope) 的连续失败次数，key 形如
// "registry@ghcr.example"。
//
// Registry 只认当前凭据代次的证据：z.gen 必须等于该源 Host 的 currentGen。
// 旧代次行（包括 3.5.1 迁移来的 gen=0 行）在 currentGen>0 时不出现在结果里，
// 调用方据此按「无证据」处理。非 Registry family 没有代次概念，保持旧语义。
func (s *Store) ScopedHealthOf(id int64) (map[string]int, error) {
	rows, err := s.db.Query(`
		SELECT z.family, z.scope, z.fails, z.gen,
		       COALESCE((SELECT g.gen FROM registry_host_gen g
		                 WHERE g.host = z.scope), 0)
		FROM source_health_scope z
		WHERE z.source_id=?`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var f, sc string
		var n int
		var gen, currentGen int64
		if err := rows.Scan(&f, &sc, &n, &gen, &currentGen); err != nil {
			return nil, err
		}
		if f == "registry" {
			// scope 统一规范化，避免历史上的大小写/尾点变体被当成另一个 Host。
			h, err := registryhost.Check(sc)
			if err != nil {
				continue
			}
			sc = h
			if gen != currentGen {
				continue
			}
		}
		out[f+"@"+sc] = n
	}
	return out, rows.Err()
}

// HealthOf 返回某个源各协议族的连续失败次数，面板/排查用。
func (s *Store) HealthOf(id int64) (map[string]int, error) {
	rows, err := s.db.Query(`SELECT family, fails FROM source_health WHERE source_id=?`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var f string
		var n int
		if err := rows.Scan(&f, &n); err != nil {
			return nil, err
		}
		out[f] = n
	}
	return out, rows.Err()
}

// LastProbeAt 返回某协议族上次探测（NoteProbe）的时间戳，没探测过返回 0。
// 用于 CapNo 协议降频重探：判死可能是探测格式过时导致的误判，隔一段时间
// 再试一次，误判的能爬回来，真不支持的仍会 404 快速返回。
func (s *Store) LastProbeAt(id int64, family string) (int64, error) {
	var at int64
	err := s.db.QueryRow(`SELECT last_at FROM source_health WHERE source_id=? AND family=?`,
		id, family).Scan(&at)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return at, err
}

// SourceCandidates 返回某类协议当前可参与调度的源。
// 只取 enabled 且 usable/degraded 的，dead 与 pending 不参与。
// 能力按协议分开记：GitHub 前缀代理能代 raw/release，但多数做不了 git
// smart HTTP，git 用单独的 git_cap。
// endpointTLSOK 判断某个 Endpoint 最近一次探测是否明确 TLS 校验失败（T64）。
// 无探测记录视为未知，不据此排除；只有最近一条 checks 明确 tls_ok=0 才排除。
var endpointTLSOK = `NOT EXISTS (SELECT 1 FROM checks c WHERE c.endpoint_id=e.id AND c.source_id=e.node_id AND c.tls_ok=0 AND c.id=(SELECT MAX(c2.id) FROM checks c2 WHERE c2.endpoint_id=e.id AND c2.source_id=e.node_id))`

// endpointUsable 判断某个 Endpoint 当前是否可被选择：
//   - 最近一次探测没有明确 TLS 校验失败（T64）；
//   - 该 Endpoint 当前代次的健康失败数未达到 HealthFails（T61 健康驱动切换）。
//
// 无探测记录视为未知，不据此排除；探测恢复后自动回归。
var endpointUsable = `(` + endpointTLSOK + ` AND NOT EXISTS (SELECT 1 FROM source_health_scope h WHERE h.source_id=e.node_id AND h.endpoint_id=e.id AND h.gen=e.gen AND h.fails>=` + strconv.Itoa(HealthFails) + `))`

// endpointNoneUsable：Node 至少有一个 enabled Endpoint，但全部不可用时，
// 整个 Node 不进入候选（fail closed，绝不回退到同一失败 Origin 的 base_url）。
var endpointNoneUsable = `AND EXISTS (SELECT 1 FROM source_endpoints e WHERE e.node_id=s.id AND e.enabled=1 AND ` + endpointUsable + `)`

// endpointOriginExpr 在 Node 内选可用 Endpoint：不可用的 Endpoint 不参与计数、
// 不参与首选排序；0/1 个 enabled Endpoint 时保持 sources.base_url 字节（等价性）。
var endpointOriginExpr = `(SELECT e.origin FROM source_endpoints e WHERE e.node_id=s.id AND e.enabled=1 AND ` + endpointUsable + ` ORDER BY e.preferred DESC, e.id ASC LIMIT 1)`

// multiEndpointMode 判断是否存在「一个 Node 多个 enabled Endpoint」。
// 没有时走 3.5.26 等价的 s.base_url 快路径，避免单 Endpoint 用户为
// 多 Endpoint 能力承担逐行相关子查询开销（G6）。
func (s *Store) multiEndpointMode() bool {
	now := time.Now().UnixNano()
	const ttl = int64(200 * time.Millisecond)
	if last := s.multiEPCheckedNano.Load(); last != 0 && now-last >= 0 && now-last < ttl {
		return s.multiEPValue.Load()
	}
	var one int
	err := s.db.QueryRow(`SELECT 1 FROM source_endpoints WHERE enabled=1 GROUP BY node_id HAVING COUNT(*)>1 LIMIT 1`).Scan(&one)
	v := err == nil
	s.multiEPValue.Store(v)
	s.multiEPCheckedNano.Store(now)
	return v
}

// invalidateMultiEndpointCache 使 Endpoint 变更后的候选快路径立即重算。
func (s *Store) invalidateMultiEndpointCache() { s.multiEPCheckedNano.Store(0) }

func (s *Store) SourceCandidates(kind string) ([]SourceStat, error) {
	// registry:<host> 是独立调度族：只认 source_host_caps 的
	// effective_status 与已验证的路径模式，绝不借用 Docker/GHCR 能力放行。
	if raw, ok := strings.CutPrefix(kind, "registry:"); ok {
		host, err := registryhost.Check(raw)
		if err != nil {
			return nil, nil
		}
		// Hub 与 GHCR 有各自的候选池，永远不进入 foreign Registry 族。
		if host == "" || host == "docker.io" || host == "ghcr.io" {
			return nil, nil
		}
		return s.registryCandidates(host)
	}
	col := ""
	switch kind {
	case "docker", "ghcr":
		return s.capsCandidates(kind)
	case "git":
		col = "git_cap"
	case "raw", "release", "github":
		col = "github_cap"
	default:
		return nil, nil
	}
	// 按协议族过滤：docker 挂了不能拖累 github，反之亦然。
	// 源整体可用但某协议连续失败时，只摘掉这个协议。
	// Docker 源可以同时是一个 foreign Registry 源（caps 行相互独立）；
	// GHCR 池则必须精确匹配 ghcr.io，不能仅凭非空 Host 把 quay/gcr 混进来。
	hostFilter := ""
	originExpr, noneExpr := endpointOriginExpr, endpointNoneUsable
	rows, err := s.db.Query(`SELECT s.id, s.name, `+originExpr+`, s.status, s.preferred,
		0, COALESCE(g.rank, 999), s.range_cap, s.range_at
		FROM sources s LEFT JOIN source_groups g ON g.id = s.group_id
		WHERE s.enabled = 1 AND s.retired = 0 AND s.status IN ('usable','degraded') AND s.`+col+` = 1`+hostFilter+`
		  AND s.id NOT IN (SELECT source_id FROM source_health WHERE family = ? AND fails >= ?)
		  `+noneExpr+`
		ORDER BY s.id`, Family(kind), HealthFails)
	if err != nil {
		return nil, err
	}
	var out []SourceStat
	for rows.Next() {
		var st SourceStat
		if err := rows.Scan(&st.ID, &st.Name, &st.BaseURL, &st.Status, &st.Preferred, &st.GhcrPrefix, &st.GroupRank, &st.RangeCap, &st.RangeAt); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, st)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	tm, err := s.trustMap(kind, time.Now())
	if err != nil {
		return nil, err
	}
	stats, err := s.sampleStatsBatch(out, kind)
	if err != nil {
		return nil, err
	}
	for i := range out {
		st := stats[out[i].ID]
		out[i].Samples, out[i].OK, out[i].LatencyMS, out[i].SpeedKBps, out[i].LastTS = st.n, st.ok, st.lat, st.spd, st.last
		out[i].Trust = tm[out[i].ID].Level
	}
	return out, nil
}

// capsCandidates 是 Docker/GHCR 的新候选查询：只认 source_host_caps。
// Docker/GHCR 是核心协议路径，不受 multi_origin_hosts 白名单影响；
// 但仍要求 Host 策略存在，避免“有 caps 行、认证无策略”的假可用。
func (s *Store) capsCandidates(kind string) ([]SourceStat, error) {
	host := "docker.io"
	if kind == "ghcr" {
		host = "ghcr.io"
	}
	originExpr, noneExpr := endpointOriginExpr, endpointNoneUsable
	rows, err := s.db.Query(`SELECT s.id, s.name, `+originExpr+`, s.status, s.preferred,
		c.registry_prefix, COALESCE(g.rank, 999), s.range_cap, s.range_at, c.registry_path_mode
		FROM sources s
		JOIN source_host_caps c ON c.source_id=s.id AND c.host=?
		LEFT JOIN source_groups g ON g.id = s.group_id
		WHERE s.enabled = 1 AND s.retired = 0 AND s.status IN ('usable','degraded')
		  AND c.enabled = 1
		  AND c.effective_status = 'Supported'
		  AND c.registry_path_mode IN ('native','host_prefix')
		  AND EXISTS (SELECT 1 FROM source_realm_policy p
		              JOIN source_endpoints e ON e.id=p.endpoint_id
		              WHERE e.node_id=s.id AND p.host=c.host)
		  AND s.id NOT IN (SELECT source_id FROM source_health WHERE family = ? AND fails >= ?)
		  `+noneExpr+`
		ORDER BY s.id`, host, Family(kind), HealthFails)
	if err != nil {
		return nil, err
	}
	var out []SourceStat
	for rows.Next() {
		var st SourceStat
		var prefix int
		if err := rows.Scan(&st.ID, &st.Name, &st.BaseURL, &st.Status, &st.Preferred,
			&prefix, &st.GroupRank, &st.RangeCap, &st.RangeAt, &st.RegistryPath); err != nil {
			rows.Close()
			return nil, err
		}
		st.GhcrPrefix = prefix != 0
		out = append(out, st)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	tm, err := s.trustMap(kind, time.Now())
	if err != nil {
		return nil, err
	}
	stats, err := s.sampleStatsBatch(out, kind)
	if err != nil {
		return nil, err
	}
	for i := range out {
		st := stats[out[i].ID]
		out[i].Samples, out[i].OK, out[i].LatencyMS, out[i].SpeedKBps, out[i].LastTS = st.n, st.ok, st.lat, st.spd, st.last
		out[i].Trust = tm[out[i].ID].Level
	}
	return out, nil
}

// registryCandidatesRaw 返回某个 Registry Host 下满足全部资格条件的源，
// 不经过进程内 Guard 过滤。
//
// 资格是五条不可拆分的约束（设计 §5）：
//  1. source_host_caps.effective_status=Supported 且路径模式已知；
//  2. 当前凭据代次下没有连续失败（fails<>0，与 ok 的定义逐字一致）；
//  3. recovery 行存在且 state='ok'；
//  4. recovery.gen 等于当前代次（旧凭据下的成功结论不得复用）；
//  5. 成功结论未过期（last_success_at >= now - TTL，边界取等号）。
//
// 第 5 条是实时闸门：state 是 DB 投影，不会随时间自己变；Runner 没跑时
// 也必须由查询挡住过期结论。
func (s *Store) registryCandidatesRaw(host string) ([]SourceStat, error) {
	// 双保险：Hub/GHCR 有独立候选池，任何调用路径都不得把它们当 foreign Registry。
	switch host {
	case "", "docker.io", "ghcr.io":
		return nil, nil
	}
	cutoff := s.nowTime().Unix() - int64(s.RecoveryTTL()/time.Second)
	originExpr, noneExpr := endpointOriginExpr, endpointNoneUsable
	rows, err := s.db.Query(`SELECT s.id, s.name, `+originExpr+`, s.status, s.preferred,
		c.registry_prefix, COALESCE(g.rank, 999), s.range_cap, s.range_at, c.registry_path_mode,
		r.last_success_at
		FROM sources s
		JOIN source_host_caps c ON c.source_id = s.id AND c.host = ?
		LEFT JOIN source_groups g ON g.id = s.group_id
		JOIN registry_host_recovery r
		  ON r.source_id = s.id AND r.family = 'registry' AND r.scope = c.host
		WHERE s.enabled = 1 AND s.retired = 0 AND s.status IN ('usable','degraded')
		  AND c.enabled = 1
		  AND c.effective_status = 'Supported'
		  AND c.registry_path_mode IN ('native','host_prefix')
		  AND EXISTS (SELECT 1 FROM source_realm_policy p
		              JOIN source_endpoints e ON e.id=p.endpoint_id
		              WHERE e.node_id=s.id AND p.host=c.host)
		  AND r.state = 'ok'
		  AND r.gen = COALESCE((SELECT gen FROM registry_host_gen WHERE host = c.host), 0)
		  AND r.last_success_at > 0
		  AND r.last_success_at >= ?
		  AND NOT EXISTS (
		    SELECT 1 FROM source_health_scope z
		    WHERE z.source_id = s.id AND z.family = 'registry' AND z.scope = c.host
		      AND z.fails <> 0
		      AND z.gen = COALESCE((SELECT gen FROM registry_host_gen WHERE host = c.host), 0))
		  `+noneExpr+`
		ORDER BY s.id`, host, cutoff)
	if err != nil {
		return nil, err
	}
	var out []SourceStat
	for rows.Next() {
		var st SourceStat
		var prefix int
		if err := rows.Scan(&st.ID, &st.Name, &st.BaseURL, &st.Status, &st.Preferred,
			&prefix, &st.GroupRank, &st.RangeCap, &st.RangeAt, &st.RegistryPath,
			&st.LastSuccess); err != nil {
			rows.Close()
			return nil, err
		}
		st.GhcrPrefix = prefix != 0
		out = append(out, st)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	kind := "registry:" + host
	tm, err := s.trustMap(kind, s.nowTime())
	if err != nil {
		return nil, err
	}
	stats, err := s.sampleStatsBatch(out, kind)
	if err != nil {
		return nil, err
	}
	for i := range out {
		st := stats[out[i].ID]
		out[i].Samples, out[i].OK, out[i].LatencyMS, out[i].SpeedKBps, out[i].LastTS = st.n, st.ok, st.lat, st.spd, st.last
		out[i].Trust = tm[out[i].ID].Level
	}
	return out, nil
}

// RegistryCandidatesRaw 供调度缓存层使用：返回未经过 Guard 过滤的原始
// 候选。缓存必须保存这份列表，每次命中再按当前时间与 Guard 过滤。
func (s *Store) RegistryCandidatesRaw(host string) ([]SourceStat, error) {
	return s.registryCandidatesRaw(host)
}

// registryCandidates 是 API 直调入口：raw + Guard 原子快照过滤。
// 调度器缓存必须用 registryCandidatesRaw，存原始列表后自行过滤。
func (s *Store) registryCandidates(host string) ([]SourceStat, error) {
	out, err := s.registryCandidatesRaw(host)
	if err != nil {
		return nil, err
	}
	return FilterByGuard(s.guard, out, func(st SourceStat) GuardKey {
		return GuardKey{SourceID: st.ID, Family: "registry", Scope: host}
	}), nil
}

// sampleStat 是批量取样的聚合结果，字段含义与 SourceStat 的样本字段一致。
type sampleStat struct {
	n, ok    int
	lat, spd int64
	last     int64
}

// sampleStatsBatch 一次取完候选源的样本与真实回源速度，避免候选查询
// 对每个源各发 1~2 条 SQL 的 N+1。聚合规则与 sourceSamples 保持一致：
// checks 每源最近 sourceSampleWindow 条；本协议无样本时才回退无 kind 的
// 历史行；proxy_speed 每源最近 20 条、72h 半衰期。
func (s *Store) sampleStatsBatch(out []SourceStat, kind string) (map[int64]sampleStat, error) {
	stats := make(map[int64]sampleStat, len(out))
	if len(out) == 0 {
		return stats, nil
	}
	ids := make([]int64, 0, len(out))
	for _, st := range out {
		ids = append(ids, st.ID)
	}
	sk := sampleKind(kind)
	if err := s.sampleChecksBatch(ids, sk, false, stats); err != nil {
		return nil, err
	}
	// 本协议没有样本的源才回退 legacy；不能把两种数据合并重复计数。
	if sk != "" {
		var missing []int64
		for _, id := range ids {
			if stats[id].n == 0 {
				missing = append(missing, id)
			}
		}
		if len(missing) > 0 {
			if err := s.sampleChecksBatch(missing, "", true, stats); err != nil {
				return nil, err
			}
		}
	}
	if err := s.proxySpeedBatch(ids, sk, stats); err != nil {
		return nil, err
	}
	return stats, nil
}

func (s *Store) sampleChecksBatch(ids []int64, kind string, legacy bool, stats map[int64]sampleStat) error {
	if len(ids) == 0 {
		return nil
	}
	ph := strings.TrimRight(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, 0, len(ids)+3)
	for _, id := range ids {
		args = append(args, id)
	}
	args = append(args, time.Now().Unix()-proxySpeedMaxAgeSec)
	kindCond := ""
	if legacy {
		kindCond = ` AND (kind IS NULL OR kind = '')`
	} else {
		kindCond = ` AND kind = ?`
		args = append(args, kind)
	}
	args = append(args, sourceSampleWindow)
	q := `SELECT source_id, ts, ok, latency_ms, speed_kbps FROM (
		SELECT source_id, ts, ok, latency_ms, speed_kbps,
		       ROW_NUMBER() OVER (PARTITION BY source_id ORDER BY ts DESC) AS rn
		FROM checks
		WHERE source_id IN (` + ph + `) AND tier >= 2 AND ts >= ?` + kindCond + `
	) WHERE rn <= ?`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	lats := make(map[int64][]int64, len(ids))
	spds := make(map[int64][]int64, len(ids))
	for rows.Next() {
		var id, ts, ok, lat, spd int64
		if err := rows.Scan(&id, &ts, &ok, &lat, &spd); err != nil {
			return err
		}
		x := stats[id]
		x.n++
		if ok == 1 {
			x.ok++
			if lat > 0 {
				lats[id] = append(lats[id], lat)
			}
			if spd > 0 {
				spds[id] = append(spds[id], spd)
			}
		}
		if ts > x.last {
			x.last = ts
		}
		stats[id] = x
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		x := stats[id]
		x.lat = median(lats[id])
		var sw, sv, w float64
		w = 1
		for _, v := range spds[id] {
			sv += float64(v) * w
			sw += w
			w *= 0.8
		}
		if sw > 0 {
			x.spd = int64(sv / sw)
		}
		stats[id] = x
	}
	return nil
}

func (s *Store) proxySpeedBatch(ids []int64, kind string, stats map[int64]sampleStat) error {
	if len(ids) == 0 {
		return nil
	}
	ph := strings.TrimRight(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, 0, len(ids)+3)
	for _, id := range ids {
		args = append(args, id)
	}
	args = append(args, kind, minProxySpeedBytes, time.Now().Unix()-proxySpeedMaxAgeSec)
	q := `SELECT source_id, bytes, ms, ts FROM (
		SELECT source_id, bytes, ms, ts,
		       ROW_NUMBER() OVER (PARTITION BY source_id ORDER BY ts DESC) AS rn
		FROM proxy_speed
		WHERE source_id IN (` + ph + `) AND kind = ? AND ms > 0 AND bytes >= ? AND ts >= ?
	) WHERE rn <= 20`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	type ps struct {
		sv, sw float64
		n      int
	}
	m := map[int64]*ps{}
	now := time.Now().Unix()
	for rows.Next() {
		var id, b, ms, ts int64
		if err := rows.Scan(&id, &b, &ms, &ts); err != nil {
			return err
		}
		if ms <= 0 {
			continue
		}
		age := float64(now - ts)
		if age < 0 {
			age = 0
		}
		w := math.Pow(0.5, age/float64(72*3600))
		x := m[id]
		if x == nil {
			x = &ps{}
			m[id] = x
		}
		x.sv += float64(b) / float64(ms) * w
		x.sw += w
		x.n++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	minN := 3
	if kind == "ghcr" {
		minN = 2
	}
	for id, x := range m {
		y := stats[id]
		if x.n >= minN && x.sw != 0 {
			y.spd = int64(x.sv / x.sw)
		}
		stats[id] = y
	}
	return nil
}

// RecentSpeed 是单源最近完整回源样本的中位速度（b/ms）与条数。
type RecentSpeed struct {
	KBps int64
	N    int
}

// RecentSpeedBatch 返回某协议族各源最近至多 5 条完整回源样本的中位速度与条数。
func (s *Store) RecentSpeedBatch(kind string) (map[int64]RecentSpeed, error) {
	sk := sampleKind(kind)
	if sk == "" {
		return nil, nil
	}
	q := `SELECT source_id, bytes, ms, ts FROM (
		SELECT source_id, bytes, ms, ts,
		       ROW_NUMBER() OVER (PARTITION BY source_id ORDER BY ts DESC) AS rn
		FROM proxy_speed
		WHERE kind = ? AND ms > 0 AND bytes >= ? AND ts >= ?
	) WHERE rn <= 20`
	rows, err := s.db.Query(q, sk, minProxySpeedBytes, time.Now().Unix()-proxySpeedMaxAgeSec)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type ps struct {
		n      int
		recent []psSample
	}
	m := map[int64]*ps{}
	for rows.Next() {
		var id, b, ms, ts int64
		if err := rows.Scan(&id, &b, &ms, &ts); err != nil {
			return nil, err
		}
		if ms <= 0 {
			continue
		}
		x := m[id]
		if x == nil {
			x = &ps{}
			m[id] = x
		}
		x.n++
		sp := b / ms
		ins := 0
		for ins < len(x.recent) && x.recent[ins].ts >= ts {
			ins++
		}
		if ins < 5 {
			x.recent = append(x.recent, psSample{})
			copy(x.recent[ins+1:], x.recent[ins:])
			x.recent[ins] = psSample{ts: ts, spd: sp}
			if len(x.recent) > 5 {
				x.recent = x.recent[:5]
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(m) == 0 {
		return nil, nil
	}
	out := make(map[int64]RecentSpeed, len(m))
	for id, x := range m {
		out[id] = RecentSpeed{KBps: medianInt64Store(x.recent), N: x.n}
	}
	return out, nil
}

// psSample 是 proxy_speed 单条样本的时间戳与速度（b/ms）。
type psSample struct {
	ts  int64
	spd int64
}

// medianInt64Store 取最近样本速度中位数（b/ms）。与 gateway.medianInt64 同口径。
func medianInt64Store(v []psSample) int64 {
	if len(v) == 0 {
		return 0
	}
	c := make([]int64, len(v))
	for i := range v {
		c[i] = v[i].spd
	}
	sort.Slice(c, func(i, j int) bool { return c[i] < c[j] })
	n := len(c)
	if n%2 == 1 {
		return c[n/2]
	}
	return (c[n/2-1] + c[n/2]) / 2
}

// sourceSamples 取最近 N 条样本。
// 中位数比平均值稳：一次 25 秒超时不至于把整条源的分数拉到底。
// 按 kind 隔离；本协议无样本时只退回无 kind 的老行，不退回别的协议，
// 否则只有 docker 样本的源查 raw 排名时会被 docker 数据带偏。
func (s *Store) sourceSamples(id int64, kind string) (n, ok int, lat, spd, last int64, err error) {
	sk := sampleKind(kind)
	n, ok, lat, spd, last, err = s.samples(id, sk, false)
	// 本协议没样本时才整体退回无 kind 的老行；不和新数据合并，避免重复计入。
	if err == nil && n == 0 && sk != "" {
		return s.samples(id, "", true)
	}
	return n, ok, lat, spd, last, err
}

// samples 取样本统计。legacy=true 时只取没有 kind 的历史行。
// AddProxySpeed 记一次真实回源下载的吞吐。和 checks 分开：
// 探测是「冷启动 4MB」，这里是持续传输，口径不同不能混。
func (s *Store) AddProxySpeed(sourceID int64, kind string, bytes, ms int64) error {
	if sourceID <= 0 || bytes <= 0 || ms <= 0 {
		return nil
	}
	_, err := s.db.Exec(`INSERT INTO proxy_speed(source_id, kind, ts, bytes, ms) VALUES(?,?,?,?,?)`,
		sourceID, sampleKind(kind), time.Now().Unix(), bytes, ms)
	return err
}

// AddLiveSpeed 记一次下载过程中的窗口测速（KB/s = bytes/(window_s*1000)）。
func (s *Store) AddLiveSpeed(sourceID int64, kind string, bytes int64, windowSec int) error {
	if sourceID <= 0 || bytes <= 0 || windowSec <= 0 {
		return nil
	}
	_, err := s.db.Exec(`INSERT INTO live_speed(source_id, kind, ts, bytes, window_s) VALUES(?,?,?,?,?)`,
		sourceID, sampleKind(kind), time.Now().Unix(), bytes, windowSec)
	return err
}

// RecentLiveSpeeds 返回 since 之后最近 n 条窗口测速（KB/s），新的在前。
func (s *Store) RecentLiveSpeeds(id int64, kind string, since int64, n int) []int64 {
	rows, err := s.db.Query(`SELECT bytes, window_s FROM live_speed
		WHERE source_id = ? AND kind = ? AND ts >= ? AND window_s > 0
		ORDER BY ts DESC LIMIT ?`, id, sampleKind(kind), since, n)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var b int64
		var w int
		if rows.Scan(&b, &w) == nil && w > 0 {
			out = append(out, b/int64(w*1000))
		}
	}
	return out
}

// RecentProxySpeeds 返回最近 n 条真实单流下载速度（KB/s），新的在前。
func (s *Store) RecentProxySpeeds(id int64, kind string, n int) []int64 {
	rows, err := s.db.Query(`SELECT bytes, ms FROM proxy_speed
		WHERE source_id = ? AND kind = ? AND ms > 0 AND bytes >= ? AND ts >= ?
		ORDER BY ts DESC LIMIT ?`, id, sampleKind(kind), minProxySpeedBytes, time.Now().Unix()-proxySpeedMaxAgeSec, n)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var b, ms int64
		if rows.Scan(&b, &ms) == nil && ms > 0 {
			out = append(out, b/ms)
		}
	}
	return out
}

// proxySpeed 用最近的真实回源吞吐估这台源能跑多快（KB/s），没样本返回 0。
func (s *Store) proxySpeed(id int64, kind string) int64 {
	kind = sampleKind(kind)
	rows, err := s.db.Query(`SELECT bytes, ms, ts FROM proxy_speed
		WHERE source_id = ? AND kind = ? AND ms > 0 AND bytes >= ? AND ts >= ?
		ORDER BY ts DESC LIMIT 20`, id, kind, minProxySpeedBytes, time.Now().Unix()-proxySpeedMaxAgeSec)
	if err != nil {
		return 0
	}
	defer rows.Close()
	// 72h 半衰期：24h 硬切会让多数源没样本，直接回退到 4MB 探测值。
	// 最少 3 条才生效，避免单条慢启动样本把估计带偏；ghcr 样本稀，放宽到 2 条。
	const halfLifeSec = 72 * 3600
	minN := 3
	if kind == "ghcr" {
		minN = 2
	}
	now := time.Now().Unix()
	var sw, sv float64
	n := 0
	for rows.Next() {
		var b, ms, ts int64
		if rows.Scan(&b, &ms, &ts) != nil || ms <= 0 {
			continue
		}
		age := float64(now - ts)
		if age < 0 {
			age = 0
		}
		w := math.Pow(0.5, age/halfLifeSec)
		sv += float64(b) / float64(ms) * w // bytes/ms 正好是 KB/s
		sw += w
		n++
	}
	if n < minN || sw == 0 {
		return 0
	}
	return int64(sv / sw)
}

func (s *Store) samples(id int64, kind string, legacy bool) (n, ok int, lat, spd, last int64, err error) {
	// 绝对寿命对两种来源都生效：样本窗口只限条数，不设下限的话，
	// 停更半年的源仍会拿旧数据参与评分。
	q := `SELECT ts, ok, latency_ms, speed_kbps FROM checks
		WHERE source_id = ? AND tier >= 2 AND ts >= ?`
	args := []any{id, time.Now().Unix() - proxySpeedMaxAgeSec}
	switch {
	case legacy:
		// 无 kind 的是 2.x 遗留行，同样受绝对寿命约束：
		// 新数据过期后不能让更老的数据接替成为评分来源。
		q += ` AND (kind IS NULL OR kind = '')`
	case kind != "":
		q += ` AND kind = ?`
		args = append(args, kind)
	}
	q += ` ORDER BY ts DESC LIMIT ?`
	args = append(args, sourceSampleWindow)
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return
	}
	defer rows.Close()
	var lats, spds []int64
	for rows.Next() {
		var ts int64
		var o, l, sp int64
		if err = rows.Scan(&ts, &o, &l, &sp); err != nil {
			return
		}
		n++
		if o == 1 {
			ok++
			if l > 0 {
				lats = append(lats, l)
			}
			if sp > 0 {
				spds = append(spds, sp)
			}
		}
		if ts > last {
			last = ts
		}
	}
	err = rows.Err()
	lat = median(lats)
	// 速度改用指数加权（最新的权重 1，往前每条乘 0.8）：中位数对链路突变
	// 反应太慢，一次掉速要等整个窗口换完才反映出来。
	var sw, sv, w float64
	w = 1
	for _, v := range spds {
		sv += float64(v) * w
		sw += w
		w *= 0.8
	}
	if sw > 0 {
		spd = int64(sv / sw)
	}
	// 真实回源吞吐优先：探测那 4MB 量的是冷启动，估大文件会低一个量级。
	if v := s.proxySpeed(id, kind); v > 0 {
		spd = v
	}
	return
}

func median(v []int64) int64 {
	if len(v) == 0 {
		return 0
	}
	sort.Slice(v, func(i, j int) bool { return v[i] < v[j] })
	return v[len(v)/2]
}

// SetGitCap 记录该源确实支持 git 协议。
// 只在实测成功时调用：能取 raw 文件不代表实现了 git smart HTTP。
func (s *Store) SetGitCap(id int64, on bool) error {
	v := 0
	if on {
		v = 1
	}
	_, err := s.db.Exec(`UPDATE sources SET git_cap=? WHERE id=?`, v, id)
	return err
}

// FailureRun 是旧库兜底用的「连续有效失败」信息。
type FailureRun struct {
	Fails  int
	LastTS int64
}

// SourceFailureRuns 从事件表重建每个源最近一段连续有效失败。
//
// 只用于没有 breaker_state 的旧库（升级后首次启动）。旧版本既不持久化
// fails/until，也没记下当时生效的 Retry-After，所以这里只能做到「按事件
// 顺序还原连续失败次数」，再按基础退避推算截止时间；Retry-After 造成的
// 额外冷却无法恢复，调用方不能把结果说成精确恢复。
//
// 中性事件不算失败也不算成功：3.5.1 之后看 neutral 列，之前的事件按状态码
// 判定（401/403/404/410 视为中性）。注意状态码过滤在 SQL 里无条件生效——
// 旧版可能把 404 写成 ok=0，不能因为 ok=0 就把它算进失败连击。
func (s *Store) SourceFailureRuns(kind string, perSource int) (map[int64]FailureRun, error) {
	if perSource <= 0 {
		perSource = 64
	}
	rows, err := s.db.Query(`
		SELECT source_id, ts, ok FROM (
			SELECT source_id, ts, ok,
			       ROW_NUMBER() OVER (PARTITION BY source_id ORDER BY id DESC) AS rn
			FROM source_events
			WHERE kind=? AND neutral=0 AND code NOT IN (401,403,404,410)
		) WHERE rn <= ?
		ORDER BY source_id, rn`, kind, perSource)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]FailureRun{}
	done := map[int64]bool{}
	for rows.Next() {
		var id, ts int64
		var ok int
		if err := rows.Scan(&id, &ts, &ok); err != nil {
			return nil, err
		}
		if ok == 1 {
			done[id] = true
			continue
		}
		if done[id] {
			continue
		}
		r := out[id]
		r.Fails++
		if r.LastTS == 0 {
			r.LastTS = ts
		}
		out[id] = r
	}
	return out, rows.Err()
}

// BreakerState 是一个（源, 协议）的熔断运行时状态。
type BreakerState struct {
	SourceID  int64
	Kind      string
	Fails     int
	Until     int64 // Unix 秒，绝对截止时间
	Rev       int64 // 进程内单调版本号，由 Scheduler 在锁内分配
	UpdatedAt int64 // Unix 纳秒，仅用于观测
}

// OutcomeRecord 是一次回源结果的持久化载荷。
//
// Breaker 非 nil 时，事件和熔断状态必须在同一个事务里落库：只写进一件，
// 就会留下「事件说 429、状态说没事」的分裂，重启后又回到错误的那一边。
type OutcomeRecord struct {
	SourceID int64
	Kind     string
	OK       bool
	Neutral  bool
	Code     int
	MS       int64
	Breaker  *BreakerState
	// Rev 仅用于日志/排障时对账，真正的版本号在 Breaker.Rev 里。
	Rev int64
	// BreakerOnly 表示只补写熔断状态、不再插事件。用于队列溢出丢掉事件后，
	// 单独把尚未落盘的状态快照补上，避免重复事件。
	BreakerOnly bool
}

// RecordOutcome 原子地记录一次回源结果，并按需更新熔断状态。
//
// 失败与恢复都走 upsert 且带 rev 守卫：同一源并发上报时，晚到的旧结果
// 不会覆盖新状态。rev 由调用方在内存状态锁内分配，所以比较的是真实的
// 状态变更顺序，不依赖墙上时钟（时钟回拨或同纳秒都不会误判）。恢复写的是
// fails=0 的墓碑行，不删行——删掉就没法再比新旧了。
func (s *Store) RecordOutcome(rec OutcomeRecord) error {
	if rec.SourceID == 0 {
		return nil
	}
	b, n := 0, 0
	// ok 列对中性事件也写 1：老版本读端只认这一列，写成 0 会把 404 当故障。
	// 真正的三态语义靠 neutral 区分，新读端不能只看 ok。
	if rec.OK || rec.Neutral {
		b = 1
	}
	if rec.Neutral {
		n = 1
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// 事件表没有外键，源删掉后迟到的上报会把它重新插回来。
	// 用 INSERT ... SELECT ... WHERE EXISTS 把「源还在」交给数据库判断，
	// 堵住调用方检查到真正写入之间的空隙。
	if rec.BreakerOnly {
		// 只补状态：确认源还在，别给已删除的源留孤儿状态。
		var one int
		switch err := tx.QueryRow(`SELECT 1 FROM sources WHERE id=?`, rec.SourceID).Scan(&one); {
		case err == sql.ErrNoRows:
			return tx.Commit()
		case err != nil:
			return err
		}
	} else {
		res, err := tx.Exec(`INSERT INTO source_events(source_id, kind, ts, ok, neutral, ms, code)
			SELECT ?,?,?,?,?,?,? WHERE EXISTS (SELECT 1 FROM sources WHERE id=?)`,
			rec.SourceID, rec.Kind, time.Now().Unix(), b, n, rec.MS, rec.Code, rec.SourceID)
		if err != nil {
			return err
		}
		if aff, _ := res.RowsAffected(); aff == 0 {
			// 源已经删了：状态也不写，别把刚清理的熔断复活。
			return tx.Commit()
		}
	}
	if rec.Breaker != nil {
		bs := *rec.Breaker
		fails, until := bs.Fails, bs.Until
		if fails <= 0 {
			fails, until = 0, 0
		}
		if _, err := tx.Exec(`INSERT INTO breaker_state(source_id, kind, fails, until, rev, updated_at)
			VALUES(?,?,?,?,?,?)
			ON CONFLICT(source_id, endpoint_id, kind) DO UPDATE SET
				fails=excluded.fails, until=excluded.until, rev=excluded.rev, updated_at=excluded.updated_at
			WHERE excluded.rev > breaker_state.rev`,
			rec.SourceID, rec.Kind, fails, until, bs.Rev, bs.UpdatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// LoadBreakerStates 读出全部状态行，包括 fails=0 的墓碑：
// 墓碑的 rev 也要用来续上版本号，否则重启后的第一次写入会被旧 rev 挡住。
func (s *Store) LoadBreakerStates() ([]BreakerState, error) {
	rows, err := s.db.Query(`SELECT source_id, kind, fails, until, rev, updated_at FROM breaker_state`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BreakerState
	for rows.Next() {
		var b BreakerState
		if err := rows.Scan(&b.SourceID, &b.Kind, &b.Fails, &b.Until, &b.Rev, &b.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// neutralCode 是历史事件的兼容判定：这些状态码在旧版本里也可能写成 ok=0。
func neutralCode(code int) bool {
	switch code {
	case 401, 403, 404, 410:
		return true
	}
	return false
}

// ClearBreakerStates 在源被删除或改地址时清掉持久化状态：
// 同一个 id 换了一台服务器，旧熔断不该继续生效。删除失败要交给调用方，
// 不能吞掉——否则内存已清、库里还留着，重启就复活。
func (s *Store) ClearBreakerStates(sourceID int64) error {
	if sourceID == 0 {
		return nil
	}
	_, err := s.db.Exec(`DELETE FROM breaker_state WHERE source_id=?`, sourceID)
	return err
}

// RecordSourceEvent 兼容旧调用：只记事件，不动熔断状态。
func (s *Store) RecordSourceEvent(sourceID int64, kind string, ok bool, ms int64, code int) {
	_ = s.RecordOutcome(OutcomeRecord{SourceID: sourceID, Kind: kind, OK: ok, MS: ms, Code: code})
}

// SourceEventCodes 返回某源最近事件的状态码，新的在前。排障和测试用。
func (s *Store) SourceEventCodes(sourceID int64, limit int) ([]int, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(`SELECT code FROM source_events
		WHERE source_id=? AND kind<>? ORDER BY id DESC LIMIT ?`, sourceID, SourceEventPolicyChange, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var c int
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// PruneSourceEvents 只保留最近 7 天，避免事件表无限长。
// 3.5.38 F03：返回错误，由每日维护调用方记录失败，不再吞掉 SQL 错误。
func (s *Store) PruneSourceEvents() error {
	cut := s.nowTime().AddDate(0, 0, -7).Unix()
	_, err := s.db.Exec(`DELETE FROM source_events WHERE ts < ?`, cut)
	return err
}

// SourceEvents 返回某个源最近事件的三态计数，供面板/排障使用。
// 成功 = ok 且非中性；中性 = 404/401 这类「源没坏、只是没给内容」；
// 失败 = ok=0 且非中性状态码。三者相加等于样本数，别把中性并进成功。
//
// 升级前的历史事件没有 neutral 列（默认 0），只能按状态码兼容：
// 401/403/404/410 一律算中性，不论当时 ok 写的是 0 还是 1。
func (s *Store) SourceEvents(sourceID int64, limit int) (ok, neutral, fail int, lastErrAt int64, err error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.db.Query(`SELECT ts, ok, neutral, code FROM source_events
		WHERE source_id = ? AND kind<>? ORDER BY ts DESC LIMIT ?`, sourceID, SourceEventPolicyChange, limit)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var ts int64
		var o, n, code int
		if err = rows.Scan(&ts, &o, &n, &code); err != nil {
			return
		}
		switch {
		case n == 1 || (n == 0 && neutralCode(code)):
			neutral++
		case o == 1:
			ok++
		default:
			fail++
			if lastErrAt == 0 {
				lastErrAt = ts
			}
		}
	}
	err = rows.Err()
	return
}
