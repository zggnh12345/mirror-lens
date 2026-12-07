package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"sort"
	"strings"
	"time"
)

// Endpoint 是 3.5.27 Node 下的一个网络入口。node_id 创建后不可变；
// 地址变更=新建 Endpoint + 退役旧 Endpoint，ID 不复用（AUTOINCREMENT）。
type Endpoint struct {
	ID            int64  `json:"id"`
	NodeID        int64  `json:"node_id"`
	Scheme        string `json:"scheme"`
	AddressKind   string `json:"address_kind"`
	CanonicalHost string `json:"canonical_host"`
	EffectivePort int    `json:"effective_port"`
	Origin        string `json:"origin"`
	Enabled       bool   `json:"enabled"`
	Preferred     bool   `json:"preferred"`
	TLSServerName string `json:"tls_server_name"`
	Gen           int64  `json:"gen"`

	// Health 是该 Endpoint 最近一次独立探测的派生诊断（不落库）：
	// ok | degraded | error | unknown | disabled。与 Node 聚合状态分开，
	// 便于 UI 在单个 Endpoint 行显示真实原因（T86）。
	Health      string `json:"health"`
	LastProbeAt int64  `json:"last_probe_at"`
	Fails       int    `json:"fails"`
	LatencyMS   int64  `json:"latency_ms"`
	TLSOK       bool   `json:"tls_ok"`
	CertDays    int    `json:"cert_days"`
	HTTPCode    int    `json:"http_code"`
	ErrorText   string `json:"error"`
}

// MaxEndpointsPerNode 是冻结的每 Node Endpoint 数上限（设计冻结 §26）。
const MaxEndpointsPerNode = 16

var (
	ErrEndpointNotFound  = errors.New("endpoint not found")
	ErrEndpointDuplicate = errors.New("duplicate endpoint origin")
	ErrEndpointQuota     = errors.New("endpoint quota exceeded")
	ErrEndpointInvalid   = errors.New("invalid endpoint")
	// ErrEndpointReplaceMultiActive 是 deprecated ReplaceEndpoint 的硬拒绝：
	// 不得把多 Endpoint 集合静默压缩成一条（R0.26 §2.4/§3.6.3）。
	ErrEndpointReplaceMultiActive = errors.New("endpoint replace requires a single active endpoint")
)

// NormalizeEndpoint 把用户输入规范化为 Endpoint 身份字段。
// 规则：域名大小写/尾点归一；IPv6 压缩；默认端口显式化；
// http/https 视为不同 Endpoint；IPv4-mapped IPv6 视为 IPv4。
func NormalizeEndpoint(rawURL string) (scheme, kind, host string, port int, origin string, err error) {
	u, e := url.Parse(strings.TrimSpace(rawURL))
	if e != nil || u.Host == "" {
		return "", "", "", 0, "", fmt.Errorf("%w: 无法解析 %q", ErrEndpointInvalid, rawURL)
	}
	// Origin 只能是 scheme://host[:port]。userinfo / path / query / fragment
	// 会改变实际请求目标或凭据发送面，必须显式拒绝而不是静默截断（T11）。
	if u.User != nil {
		return "", "", "", 0, "", fmt.Errorf("%w: 不允许 userinfo", ErrEndpointInvalid)
	}
	if u.Path != "" && u.Path != "/" {
		return "", "", "", 0, "", fmt.Errorf("%w: 不允许路径 %q", ErrEndpointInvalid, u.Path)
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawFragment != "" {
		return "", "", "", 0, "", fmt.Errorf("%w: 不允许 query/fragment", ErrEndpointInvalid)
	}
	scheme = strings.ToLower(u.Scheme)
	if scheme == "" {
		scheme = "https"
	}
	if scheme != "http" && scheme != "https" {
		return "", "", "", 0, "", fmt.Errorf("%w: scheme %q", ErrEndpointInvalid, scheme)
	}
	host = u.Hostname()
	if host == "" {
		return "", "", "", 0, "", fmt.Errorf("%w: 空 host", ErrEndpointInvalid)
	}
	portStr := u.Port()
	if portStr == "" {
		if scheme == "https" {
			port = 443
		} else {
			port = 80
		}
	} else {
		if _, e := fmt.Sscanf(portStr, "%d", &port); e != nil || port <= 0 || port > 65535 {
			return "", "", "", 0, "", fmt.Errorf("%w: 非法端口 %q", ErrEndpointInvalid, portStr)
		}
	}
	if ip := net.ParseIP(host); ip != nil {
		if v4 := ip.To4(); v4 != nil {
			kind = "ipv4"
			host = v4.String()
		} else {
			kind = "ipv6"
			host = ip.String()
		}
	} else {
		kind = "domain"
		host = strings.ToLower(strings.TrimSuffix(host, "."))
		if net.ParseIP(host) != nil {
			return "", "", "", 0, "", fmt.Errorf("%w: 域名形态非法 %q", ErrEndpointInvalid, host)
		}
	}
	origin = scheme + "://" + net.JoinHostPort(host, fmt.Sprintf("%d", port))
	return scheme, kind, host, port, origin, nil
}

func (s *Store) ListEndpoints(nodeID int64) ([]Endpoint, error) {
	rows, err := s.db.Query(`SELECT id,node_id,scheme,address_kind,canonical_host,effective_port,
		origin,enabled,preferred,tls_server_name,gen FROM source_endpoints
		WHERE node_id=? ORDER BY id`, nodeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Endpoint
	for rows.Next() {
		var e Endpoint
		var enabled, preferred int
		if err := rows.Scan(&e.ID, &e.NodeID, &e.Scheme, &e.AddressKind, &e.CanonicalHost,
			&e.EffectivePort, &e.Origin, &enabled, &preferred, &e.TLSServerName, &e.Gen); err != nil {
			return nil, err
		}
		e.Enabled = enabled != 0
		e.Preferred = preferred != 0
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := s.attachEndpointHealth(nodeID, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) GetEndpoint(id int64) (*Endpoint, error) {
	var e Endpoint
	var enabled, preferred int
	err := s.db.QueryRow(`SELECT id,node_id,scheme,address_kind,canonical_host,effective_port,
		origin,enabled,preferred,tls_server_name,gen FROM source_endpoints WHERE id=?`, id).
		Scan(&e.ID, &e.NodeID, &e.Scheme, &e.AddressKind, &e.CanonicalHost,
			&e.EffectivePort, &e.Origin, &enabled, &preferred, &e.TLSServerName, &e.Gen)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrEndpointNotFound
	}
	if err != nil {
		return nil, err
	}
	e.Enabled = enabled != 0
	e.Preferred = preferred != 0
	return &e, nil
}

// AddEndpoint 在 Node 下新建 Endpoint。node_id 不可变；origin 在 Node 内唯一。
// endpointActiveSQL 是“未退役 Endpoint”的唯一谓词；enabled 与退役正交，
// 不得用 enabled=0 代替退役判断（R0.26 §2.5/§3.8）。
const endpointActiveSQL = "instr(origin,'#retired-')=0"

// endpointActiveAliasSQL 是带 e 别名时的同一谓词，避免各处拼写漂移。
const endpointActiveAliasSQL = "instr(e.origin,'#retired-')=0"

// CheckEndpointAdmission 是 Endpoint 地址的统一准入：FakeIP4/FakeIP6 字面量
// 无条件拒绝，与 AllowPrivate/AllowLoopback 无关；域名留给拨号层 Guard。
func CheckEndpointAdmission(origin string) error {
	u, err := url.Parse(origin)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrEndpointInvalid, err)
	}
	ip, err := netip.ParseAddr(u.Hostname())
	if err != nil {
		return nil
	}
	ip = ip.Unmap()
	if netip.MustParsePrefix("198.18.0.0/15").Contains(ip) || netip.MustParsePrefix("fc00::/18").Contains(ip) {
		return fmt.Errorf("%w: FakeIP 字面量 %s 不允许作为 Endpoint", ErrEndpointInvalid, ip)
	}
	return nil
}

// activeEndpointCount 只统计未退役行：tombstone 不占配额，也不参与首选判定。
func activeEndpointCount(q interface {
	QueryRow(string, ...any) *sql.Row
}, nodeID int64) (int, error) {
	var n int
	err := q.QueryRow(`SELECT count(*) FROM source_endpoints WHERE node_id=? AND `+endpointActiveSQL+``, nodeID).Scan(&n)
	return n, err
}

func (s *Store) AddEndpoint(nodeID int64, rawURL, tlsServerName string) (int64, error) {
	scheme, kind, host, port, origin, err := NormalizeEndpoint(rawURL)
	if err != nil {
		return 0, err
	}
	if err := CheckEndpointAdmission(origin); err != nil {
		return 0, err
	}
	tlsServerName, err = NormalizeTLSServerName(tlsServerName)
	if err != nil {
		return 0, err
	}
	ctx := context.Background()
	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	defer conn.ExecContext(ctx, "ROLLBACK")
	var nodeRetired int
	if err := conn.QueryRowContext(ctx, `SELECT retired FROM sources WHERE id=?`, nodeID).Scan(&nodeRetired); errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("node %d 不存在", nodeID)
	} else if err != nil {
		return 0, err
	}
	if nodeRetired != 0 {
		return 0, fmt.Errorf("node %d 已退役", nodeID)
	}
	n, err := activeEndpointCount(connQueryRow{conn, ctx}, nodeID)
	if err != nil {
		return 0, err
	}
	if n >= MaxEndpointsPerNode {
		return 0, ErrEndpointQuota
	}
	if err := ensureSinglePreferred(ctx, conn, nodeID); err != nil {
		return 0, err
	}
	var dup int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM source_endpoints WHERE node_id=? AND origin=?`, nodeID, origin).Scan(&dup); err != nil {
		return 0, err
	}
	if dup > 0 {
		return 0, ErrEndpointDuplicate
	}
	now := time.Now().Unix()
	res, err := conn.ExecContext(ctx, `INSERT INTO source_endpoints
		(node_id,scheme,address_kind,canonical_host,effective_port,origin,enabled,preferred,tls_server_name,gen,created_at,updated_at)
		VALUES (?,?,?,?,?,?,1,?,?,1,?,?)`,
		nodeID, scheme, kind, host, port, origin, bint(n == 0), tlsServerName, now, now)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	// 新 Endpoint 只从 enabled 且未退役的行继承 Realm；disabled/退役行不是来源。
	if _, err := conn.ExecContext(ctx, `INSERT INTO source_realm_policy
		(endpoint_id,host,primary_realm,extra_realms,policy_gen,updated_at)
		SELECT ?,host,primary_realm,extra_realms,policy_gen,?
		FROM source_realm_policy
		WHERE endpoint_id=(SELECT id FROM source_endpoints
		                   WHERE node_id=? AND id<>? AND enabled=1 AND `+endpointActiveSQL+`
		                   ORDER BY preferred DESC,id LIMIT 1)`,
		id, now, nodeID, id); err != nil {
		return 0, err
	}
	if err := recomputeBaseURLConn(ctx, conn, nodeID, now); err != nil {
		return 0, err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return 0, err
	}
	s.invalidateMultiEndpointCache()
	return id, nil
}

func activeEndpointCountConn(ctx context.Context, conn *sql.Conn, nodeID int64) (int, error) {
	var n int
	err := conn.QueryRowContext(ctx, `SELECT count(*) FROM source_endpoints WHERE node_id=? AND `+endpointActiveSQL, nodeID).Scan(&n)
	return n, err
}

type connQueryRow struct {
	conn *sql.Conn
	ctx  context.Context
}

func (c connQueryRow) QueryRow(q string, args ...any) *sql.Row {
	return c.conn.QueryRowContext(c.ctx, q, args...)
}

// recomputeBaseURLConn 在同一事务内把 sources.base_url 重算为当前可用
// Endpoint 的 preferred 首个 origin；零可用时保留旧值（路由已不再读它）。
func recomputeBaseURLConn(ctx context.Context, conn *sql.Conn, nodeID int64, now int64) error {
	_, err := conn.ExecContext(ctx, `UPDATE sources SET base_url=COALESCE((
		SELECT origin FROM source_endpoints
		WHERE node_id=? AND enabled=1 AND `+endpointActiveSQL+`
		ORDER BY preferred DESC,id LIMIT 1), base_url) WHERE id=?`, nodeID, nodeID)
	return err
}

// RetireEndpoint 标记 Endpoint 退役并 bump gen（在途票据因 gen 不匹配被拒）。
func (s *Store) RetireEndpoint(id int64) error {
	ctx := context.Background()
	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		return err
	}
	defer conn.Close()
	defer conn.ExecContext(ctx, "ROLLBACK")
	// 用 origin 后缀标记退役：物理行保留作审计，唯一约束通过改 origin 避开。
	res, err := conn.ExecContext(ctx, `UPDATE source_endpoints SET enabled=0, preferred=0, gen=gen+1,
		origin=origin||'#retired-'||gen, updated_at=? WHERE id=? AND `+endpointActiveSQL+``, time.Now().Unix(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrEndpointNotFound
	}
	var nodeID int64
	if err := conn.QueryRowContext(ctx, `SELECT node_id FROM source_endpoints WHERE id=?`, id).Scan(&nodeID); err != nil {
		return err
	}
	if err := recomputeBaseURLConn(ctx, conn, nodeID, time.Now().Unix()); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return err
	}
	s.invalidateMultiEndpointCache()
	return nil
}

// BumpEndpointGen 显式递增 Endpoint 代次（地址不变但需失效在途任务时使用）。
func (s *Store) BumpEndpointGen(id int64, expectedGen int64) error {
	res, err := s.db.Exec(`UPDATE source_endpoints SET gen=gen+1, updated_at=? WHERE id=? AND gen=?`,
		time.Now().Unix(), id, expectedGen)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return fmt.Errorf("endpoint %d gen %d 已失效", id, expectedGen)
	}
	return nil
}

// EndpointIdentity 返回 Node 当前候选 origin 对应的 Endpoint 身份 (id, gen)。
// ActiveEndpointOrigins 返回该 Node 所有未退役 Endpoint 的规范 origin
// （enabled 与 disabled 都算）。用于旧 PATCH 的地址幂等判断：
// 地址集合的正式写入口是 Endpoint 批量接口，不是 sources.base_url（EP-P0-02）。
func (s *Store) ActiveEndpointOrigins(nodeID int64) ([]string, error) {
	rows, err := s.db.Query(`SELECT origin FROM source_endpoints
		WHERE node_id=? AND `+endpointActiveSQL+` ORDER BY id`, nodeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var o string
		if err := rows.Scan(&o); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// SourceRouteOrigin 返回该 Node 当前可路由的 Endpoint origin。
// 没有任何 enabled 且可用的 Endpoint 时 ok=false：调用方必须 fail closed，
// 绝不得回退到 sources.base_url（3.5.28 EP-P0-01）。
func (s *Store) SourceRouteOrigin(nodeID int64) (string, bool, error) {
	var origin string
	err := s.db.QueryRow(`SELECT e.origin FROM source_endpoints e
		WHERE e.node_id=? AND e.enabled=1 AND `+endpointUsable+`
		ORDER BY e.preferred DESC, e.id ASC LIMIT 1`, nodeID).Scan(&origin)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return origin, true, nil
}

// 0 个 enabled Endpoint 时返回 (0,0,nil)，保持旧 0-Endpoint 兼容语义；
// 多个 enabled Endpoint 但 origin 不匹配时报错，绝不猜测。
func (s *Store) EndpointIdentity(nodeID int64, origin string) (int64, int64, error) {
	var id, gen int64
	err := s.db.QueryRow(`SELECT id, gen FROM source_endpoints
		WHERE node_id=? AND origin=? AND enabled=1`, nodeID, origin).Scan(&id, &gen)
	if err == nil {
		return id, gen, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, 0, err
	}
	rows, qerr := s.db.Query(`SELECT id, gen FROM source_endpoints WHERE node_id=? AND enabled=1 ORDER BY preferred DESC, id`, nodeID)
	if qerr != nil {
		return 0, 0, qerr
	}
	defer rows.Close()
	var ids []int64
	var gens []int64
	for rows.Next() {
		var i, g int64
		if err := rows.Scan(&i, &g); err != nil {
			return 0, 0, err
		}
		ids = append(ids, i)
		gens = append(gens, g)
	}
	if err := rows.Err(); err != nil {
		return 0, 0, err
	}
	switch len(ids) {
	case 0:
		return 0, 0, nil
	case 1:
		return ids[0], gens[0], nil
	default:
		return 0, 0, fmt.Errorf("node %d 的候选 origin %q 不匹配任何 enabled Endpoint（有 %d 个候选）", nodeID, origin, len(ids))
	}
}

// EndpointCurrent 校验 Endpoint 仍存在、启用且代次未变；提交守卫在写库前调用。
func (s *Store) EndpointCurrent(id, gen int64) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT count(*) FROM source_endpoints WHERE id=? AND gen=? AND enabled=1`, id, gen).Scan(&n)
	if err != nil {
		return false, err
	}
	return n == 1, nil
}

// NodeEndpoints 返回 Node 下当前启用的 Endpoint（preferred 优先 true 在前，其次按 id 升序）。
func (s *Store) NodeEndpoints(nodeID int64) ([]Endpoint, error) {
	all, err := s.ListEndpoints(nodeID)
	if err != nil {
		return nil, err
	}
	broken, err := s.endpointUnusable(nodeID)
	if err != nil {
		return nil, err
	}
	var out []Endpoint
	for _, e := range all {
		if e.Enabled && !broken[e.ID] {
			out = append(out, e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Preferred != out[j].Preferred {
			return out[i].Preferred
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// endpointUnusable 返回当前不可被选择的 Endpoint ID 集合：
//   - 最近一次探测明确 TLS 校验失败（T64）；
//   - 当前代次健康失败数达到 HealthFails（T61 健康驱动切换）。
//
// 无记录或最新成功/未达阈值则不排除。
func (s *Store) endpointUnusable(nodeID int64) (map[int64]bool, error) {
	rows, err := s.db.Query(`
SELECT endpoint_id FROM checks
WHERE source_id=? AND endpoint_id>0 AND tls_ok=0
  AND id IN (SELECT MAX(id) FROM checks WHERE source_id=? AND endpoint_id>0 GROUP BY endpoint_id)
UNION
SELECT h.endpoint_id FROM source_health_scope h
JOIN source_endpoints e ON e.id=h.endpoint_id AND e.node_id=h.source_id
WHERE h.source_id=? AND h.endpoint_id>0 AND h.gen=e.gen AND h.fails>=?`,
		nodeID, nodeID, nodeID, HealthFails)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// SelectEndpoint 在单个 Node 内选择当前应使用的 Endpoint（T60/T62/T63 基座）。
// 只在 enabled 的 Endpoint 中选；人工首选优先，其次按 ID 升序稳定。
// 不跨 Node：调用方必须先确定 NodeID。禁用/退役的 Endpoint 永不返回。
func (s *Store) SelectEndpoint(nodeID int64) (*Endpoint, error) {
	eps, err := s.NodeEndpoints(nodeID)
	if err != nil {
		return nil, err
	}
	if len(eps) == 0 {
		return nil, ErrEndpointNotFound
	}
	return &eps[0], nil
}

// SetEndpointPreferred 设置人工首选；设为 true 时清除同 Node 其他 Endpoint 的
// preferred（每 Node 至多一个首选，保证选择确定）。变更 bump gen（路由变更使旧票据失效）。
func (s *Store) SetEndpointPreferred(id int64, preferred bool) error {
	ctx := context.Background()
	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		return err
	}
	defer conn.Close()
	defer conn.ExecContext(ctx, "ROLLBACK")
	now := time.Now().Unix()
	var nodeID int64
	var curEnabled, curPreferred int
	if err := conn.QueryRowContext(ctx, `SELECT node_id,enabled,preferred FROM source_endpoints
		WHERE id=? AND `+endpointActiveSQL+``, id).Scan(&nodeID, &curEnabled, &curPreferred); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrEndpointNotFound
		}
		return err
	}
	if curEnabled == 0 {
		return ErrEndpointNotFound
	}
	if err := ensureSinglePreferred(ctx, conn, nodeID); err != nil {
		return err
	}
	// EP-007：重复设置同一首选值不得空转 bump gen。
	if curPreferred == bint(preferred) {
		if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
			return err
		}
		return nil
	}
	if preferred {
		if _, err := conn.ExecContext(ctx, `UPDATE source_endpoints SET preferred=0, gen=gen+1, updated_at=?
			WHERE node_id=? AND id<>? AND preferred=1`, now, nodeID, id); err != nil {
			return err
		}
	}
	res, err := conn.ExecContext(ctx, `UPDATE source_endpoints SET preferred=?, gen=gen+1, updated_at=? WHERE id=? AND enabled=1`,
		bint(preferred), now, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrEndpointNotFound
	}
	if err := recomputeBaseURLConn(ctx, conn, nodeID, now); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return err
	}
	s.invalidateMultiEndpointCache()
	return nil
}

// SetEndpointEnabled 启用/停用 Endpoint，并 bump gen。
// 停用时清 preferred；启用不改变 preferred。
func (s *Store) SetEndpointEnabled(id int64, enabled bool) error {
	ctx := context.Background()
	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		return err
	}
	defer conn.Close()
	defer conn.ExecContext(ctx, "ROLLBACK")
	var nodeID int64
	var curEnabled, curPreferred int
	var origin string
	if err := conn.QueryRowContext(ctx, `SELECT node_id,enabled,preferred,origin FROM source_endpoints WHERE id=?`, id).
		Scan(&nodeID, &curEnabled, &curPreferred, &origin); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrEndpointNotFound
		}
		return err
	}
	if enabled && strings.Contains(origin, "#retired-") {
		return ErrEndpointNotFound
	}
	// EP-007：已处于目标状态且没有需要清 preferred 的无效组合时不写、不 bump。
	if curEnabled == bint(enabled) && (enabled || curPreferred == 0) {
		if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
			return err
		}
		return nil
	}
	var stmt string
	if enabled {
		// 退役行不可被重新启用：否则 tombstone 的 Origin 去 revival 会被绕过。
		stmt = `UPDATE source_endpoints SET enabled=1, gen=gen+1, updated_at=? WHERE id=? AND ` + endpointActiveSQL + ``
	} else {
		stmt = `UPDATE source_endpoints SET enabled=0, preferred=0, gen=gen+1, updated_at=? WHERE id=?`
	}
	res, err := conn.ExecContext(ctx, stmt, time.Now().Unix(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrEndpointNotFound
	}
	if err := recomputeBaseURLConn(ctx, conn, nodeID, time.Now().Unix()); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return err
	}
	s.invalidateMultiEndpointCache()
	return nil
}

func bint(b bool) int {
	if b {
		return 1
	}
	return 0
}

// RetireNode 标记 Node 退役（M1：非物理删；行保留用于审计与回退）。
// 退役后该 Node 不参与候选/调度/统计；在途票据因 node generation 失效被拒。
// 禁止调用 DeleteSource（D1 硬禁）。
func (s *Store) RetireNode(nodeID int64, mergedInto int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRow(`SELECT count(*) FROM sources WHERE id=?`, nodeID).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return fmt.Errorf("node %d 不存在", nodeID)
	}
	if mergedInto == nodeID {
		return fmt.Errorf("node 不能合并到自己")
	}
	if mergedInto != 0 {
		var target int
		if err := tx.QueryRow(`SELECT count(*) FROM sources WHERE id=? AND retired=0`, mergedInto).Scan(&target); err != nil {
			return err
		}
		if target == 0 {
			return fmt.Errorf("合并目标 node %d 不存在或已退役", mergedInto)
		}
	}
	res, err := tx.Exec(`UPDATE sources SET retired=1, merged_into=?, generation=generation+1 WHERE id=?`,
		mergedInto, nodeID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return fmt.Errorf("退役 node %d 失败", nodeID)
	}
	// 同时 bump 该 Node 下所有 Endpoint 的 gen，确保端点级在途票据一并失效。
	if _, err := tx.Exec(`UPDATE source_endpoints SET gen=gen+1, enabled=0 WHERE node_id=?`, nodeID); err != nil {
		return err
	}
	return tx.Commit()
}

// NodeGeneration 返回 Node 当前代次（用于票据校验）。
func (s *Store) NodeGeneration(nodeID int64) (int64, error) {
	var gen int64
	err := s.db.QueryRow(`SELECT generation FROM sources WHERE id=?`, nodeID).Scan(&gen)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("node %d 不存在", nodeID)
	}
	return gen, err
}

// BumpSourceGeneration 将 Node 代次 +1（一次成功提交后使旧票据在重启重载后失效）。
// 用于 §7.1 持久化 one-shot：任务成功提交后推进 DB 代次，跨重启重新载入时
// 旧 runGen 与 DB gen 不匹配即被拒。调用方负责仅在提交成功（err==nil）时调用。
func (s *Store) BumpSourceGeneration(nodeID int64) error {
	res, err := s.db.Exec(`UPDATE sources SET generation = generation + 1 WHERE id=?`, nodeID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return fmt.Errorf("node %d 不存在", nodeID)
	}
	return nil
}

// ActiveNodes 返回未退役 Node 列表（候选集合的基础）。
func (s *Store) ActiveNodes() ([]Source, error) {
	all, err := s.ListSources()
	if err != nil {
		return nil, err
	}
	var out []Source
	for _, x := range all {
		var retired int
		if err := s.db.QueryRow(`SELECT retired FROM sources WHERE id=?`, x.ID).Scan(&retired); err != nil {
			return nil, err
		}
		if retired == 0 {
			out = append(out, x)
		}
	}
	return out, nil
}
