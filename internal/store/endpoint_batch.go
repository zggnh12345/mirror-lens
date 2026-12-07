package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/endpoint"
	"github.com/zggnh12345/mirror-lens/internal/registryhost"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// ErrEndpointRetireAllConfirm 表示提交了空集合但没有显式确认「退役全部」。
var ErrEndpointRetireAllConfirm = errors.New("endpoint_retire_all_confirmation_required")

// ErrEndpointIdentityChange 表示同一 Endpoint ID 的 Origin 被修改；地址变更
// 必须新建 Endpoint 并退役旧行。
var ErrEndpointIdentityChange = errors.New("endpoint_identity_change_requires_new_id")

var (
	ErrEndpointPreferredRequiresEnabled = errors.New("preferred_endpoint_must_be_enabled")
	ErrEndpointMultiplePreferred        = errors.New("endpoint_multiple_preferred")
	ErrRealmPolicyMissing               = errors.New("realm_policy_missing")
	ErrRealmPreferredConflict           = errors.New("realm_preferred_conflict")
)

// NormalizeTLSServerName 规范化 SNI：空串表示使用 Origin Host；非空必须是
// 合法的小写 DNS 名，拒绝 scheme/端口/路径/空白，非法值整笔拒绝。
func NormalizeTLSServerName(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if strings.ContainsAny(s, " \t\r\n/:") || strings.Contains(s, "://") {
		return "", fmt.Errorf("%w: TLS ServerName 只能是 DNS 名", ErrEndpointInvalid)
	}
	s = strings.ToLower(strings.TrimSuffix(s, "."))
	if s == "" || len(s) > 253 {
		return "", fmt.Errorf("%w: TLS ServerName 长度非法", ErrEndpointInvalid)
	}
	if _, err := netip.ParseAddr(s); err == nil {
		return "", fmt.Errorf("%w: TLS ServerName 不能是 IP 字面量", ErrEndpointInvalid)
	}
	for _, label := range strings.Split(s, ".") {
		if label == "" || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return "", fmt.Errorf("%w: TLS ServerName 标签非法 %q", ErrEndpointInvalid, label)
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return "", fmt.Errorf("%w: TLS ServerName 含非法字符", ErrEndpointInvalid)
			}
		}
	}
	return s, nil
}

// EndpointUpdate 是批量提交中的一个 Endpoint。ID=0 表示新建。
// Enabled/Preferred 必须显式提交；nil 只在内部兼容调用或错误请求中出现。
type EndpointUpdate struct {
	ID            int64  `json:"id"`
	URL           string `json:"url"`
	Enabled       *bool  `json:"enabled"`
	Preferred     *bool  `json:"preferred"`
	TLSServerName string `json:"tls_server_name"`
}

// RealmInitHost 记录新 Endpoint 的 Realm 初始化来源，供 API 返回。
type RealmInitHost struct {
	Host   string `json:"host"`
	Source string `json:"source"`
	Gen    int64  `json:"policy_gen"`
}

// PolicyInitialization 是批量保存的 Realm 初始化派生结果。
type PolicyInitialization struct {
	Status string          `json:"status"`
	Hosts  []RealmInitHost `json:"hosts,omitempty"`
}

// EndpointBatchResult 是批量写入后由服务端返回的权威派生状态。
type EndpointBatchResult struct {
	Endpoints            []Endpoint           `json:"endpoints"`
	RetiredEndpointIDs   []int64              `json:"retired_endpoint_ids"`
	Routable             bool                 `json:"routable"`
	BaseURLMirror        string               `json:"base_url_mirror"`
	PolicyInitialization PolicyInitialization `json:"policy_initialization"`
}

func boolValue(v *bool) bool { return v != nil && *v }

type activeEndpoint struct {
	id        int64
	origin    string
	enabled   bool
	preferred bool
	sni       string
}

// BatchUpdateEndpoints 是 Endpoint 集合的唯一正式写入口：完整集合语义，
// 同一 BEGIN IMMEDIATE 事务内先退役未出现的旧行，再插入新行，最后重算
// base_url。集合中保留的 ID 不得改 Origin。空集合必须显式确认。
func (s *Store) BatchUpdateEndpoints(nodeID int64, items []EndpointUpdate, confirmRetireAll bool) (*EndpointBatchResult, error) {
	ctx := context.Background()
	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	defer conn.ExecContext(ctx, "ROLLBACK")
	var retired int
	if err := conn.QueryRowContext(ctx, `SELECT retired FROM sources WHERE id=?`, nodeID).Scan(&retired); errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSourceNotFound
	} else if err != nil {
		return nil, err
	}
	if retired != 0 {
		return nil, fmt.Errorf("node %d 已退役", nodeID)
	}
	if len(items) == 0 && !confirmRetireAll {
		return nil, ErrEndpointRetireAllConfirm
	}

	rows, err := conn.QueryContext(ctx, `SELECT id,origin,enabled,preferred,tls_server_name
		FROM source_endpoints WHERE node_id=? AND instr(origin,'#retired-')=0 ORDER BY id`, nodeID)
	if err != nil {
		return nil, err
	}
	active := map[int64]activeEndpoint{}
	for rows.Next() {
		var e activeEndpoint
		var en, pr int
		if err := rows.Scan(&e.id, &e.origin, &en, &pr, &e.sni); err != nil {
			rows.Close()
			return nil, err
		}
		e.enabled, e.preferred = en != 0, pr != 0
		active[e.id] = e
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	var preferredBefore int64
	_ = conn.QueryRowContext(ctx, `SELECT id FROM source_endpoints
		WHERE node_id=? AND enabled=1 AND preferred=1 AND instr(origin,'#retired-')=0 ORDER BY id LIMIT 1`, nodeID).Scan(&preferredBefore)

	type planned struct {
		scheme, kind, host, origin string
		port                       int
		sni                        string
		enabled, preferred         bool
	}
	keep := map[int64]planned{}
	origins := map[string]bool{}
	var news []planned
	preferredCount := 0
	for _, it := range items {
		if it.Enabled == nil || it.Preferred == nil {
			return nil, fmt.Errorf("endpoint %d must submit explicit enabled and preferred", it.ID)
		}
		scheme, kind, host, port, origin, nerr := NormalizeEndpoint(it.URL)
		if nerr != nil {
			return nil, nerr
		}
		if aerr := CheckEndpointAdmission(origin); aerr != nil {
			return nil, aerr
		}
		sni, nerr := NormalizeTLSServerName(it.TLSServerName)
		if nerr != nil {
			return nil, nerr
		}
		if origins[origin] {
			return nil, ErrEndpointDuplicate
		}
		origins[origin] = true
		en, pr := boolValue(it.Enabled), boolValue(it.Preferred)
		if pr {
			if !en {
				return nil, ErrEndpointPreferredRequiresEnabled
			}
			preferredCount++
		}
		pl := planned{scheme, kind, host, origin, port, sni, en, pr}
		if it.ID == 0 {
			news = append(news, pl)
			continue
		}
		cur, ok := active[it.ID]
		if !ok {
			return nil, ErrEndpointNotFound
		}
		if !sameOrigin(cur.origin, origin) {
			return nil, fmt.Errorf("%w: id=%d", ErrEndpointIdentityChange, it.ID)
		}
		keep[it.ID] = pl
	}
	if preferredCount > 1 {
		return nil, ErrEndpointMultiplePreferred
	}
	if len(keep)+len(news) > MaxEndpointsPerNode {
		return nil, ErrEndpointQuota
	}
	// 写前在同一串行化事务内检查存量历史重复：preferred 唯一性不能只在
	// payload 内计数，否则一份合法 payload 会把历史重复静默归一为 1。
	if err := ensureSinglePreferred(ctx, conn, nodeID); err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	// 保留行：只有实际状态/SNI 变化才 bump 一次 gen。
	for id, pl := range keep {
		cur := active[id]
		if cur.enabled == pl.enabled && cur.preferred == pl.preferred && cur.sni == pl.sni {
			continue
		}
		if _, err := conn.ExecContext(ctx, `UPDATE source_endpoints
			SET enabled=?,preferred=?,tls_server_name=?,gen=gen+1,updated_at=? WHERE id=?`,
			boolToInt(pl.enabled), boolToInt(pl.preferred), pl.sni, now, id); err != nil {
			return nil, err
		}
		// SN-06：配置变化后立即失效旧代次的持久化探测结论；
		// health_scope 已按 gen 过滤，checks 无 gen 列，故直接删除。
		if _, err := conn.ExecContext(ctx, `DELETE FROM checks WHERE source_id=? AND endpoint_id=?`, nodeID, id); err != nil {
			return nil, err
		}
	}
	for id := range active {
		if keep[id].origin != "" {
			continue
		}
		if _, err := conn.ExecContext(ctx, `UPDATE source_endpoints SET enabled=0,preferred=0,gen=gen+1,
			origin=origin||'#retired-'||gen,updated_at=? WHERE id=?`, now, id); err != nil {
			return nil, err
		}
	}
	inserted := make([]int64, 0, len(news))
	insertedOrigins := make([]string, 0, len(news))
	for _, n := range news {
		res, err := conn.ExecContext(ctx, `INSERT INTO source_endpoints
			(node_id,scheme,address_kind,canonical_host,effective_port,origin,enabled,preferred,tls_server_name,gen,created_at,updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,1,?,?)`,
			nodeID, n.scheme, n.kind, n.host, n.port, n.origin,
			boolToInt(n.enabled), boolToInt(n.preferred), n.sni, now, now)
		if err != nil {
			return nil, err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return nil, err
		}
		inserted = append(inserted, id)
		insertedOrigins = append(insertedOrigins, n.origin)
	}
	init, err := initializeEndpointRealms(ctx, conn, nodeID, inserted, insertedOrigins, preferredBefore)
	if err != nil {
		return nil, err
	}
	if err := recomputeBaseURLConn(ctx, conn, nodeID, now); err != nil {
		return nil, err
	}
	var baseMirror string
	if err := conn.QueryRowContext(ctx, `SELECT base_url FROM sources WHERE id=?`, nodeID).Scan(&baseMirror); err != nil {
		return nil, err
	}
	var routableCount int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM source_endpoints
		WHERE node_id=? AND enabled=1 AND instr(origin,'#retired-')=0`, nodeID).Scan(&routableCount); err != nil {
		return nil, err
	}
	state, err := endpointBatchStateQ(ctx, conn, nodeID)
	if err != nil {
		return nil, err
	}
	state.PolicyInitialization = init
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return nil, err
	}
	conn.Close()
	s.invalidateMultiEndpointCache()
	return state, nil
}

// EndpointBatchState 返回 GET 用的只读派生状态，不写库。所有字段来自
// 同一只读事务快照，避免 Endpoint、健康、base_url 与 routable 相互漂移。
func (s *Store) EndpointBatchState(nodeID int64) (*EndpointBatchResult, error) {
	ctx := context.Background()
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN"); err != nil {
		return nil, err
	}
	defer conn.ExecContext(ctx, "ROLLBACK")
	state, err := endpointBatchStateQ(ctx, conn, nodeID)
	if err != nil {
		return nil, err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return nil, err
	}
	return state, nil
}

func endpointBatchStateQ(ctx context.Context, q endpointHealthQuerier, nodeID int64) (*EndpointBatchResult, error) {
	rows, err := q.QueryContext(ctx, `SELECT id,node_id,scheme,address_kind,canonical_host,effective_port,
		origin,enabled,preferred,tls_server_name,gen FROM source_endpoints
		WHERE node_id=? ORDER BY id`, nodeID)
	if err != nil {
		return nil, err
	}
	all := make([]Endpoint, 0)
	for rows.Next() {
		var e Endpoint
		var enabled, preferred int
		if err := rows.Scan(&e.ID, &e.NodeID, &e.Scheme, &e.AddressKind, &e.CanonicalHost,
			&e.EffectivePort, &e.Origin, &enabled, &preferred, &e.TLSServerName, &e.Gen); err != nil {
			rows.Close()
			return nil, err
		}
		e.Enabled = enabled != 0
		e.Preferred = preferred != 0
		all = append(all, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	health, err := loadEndpointHealthQ(ctx, q, nodeID)
	if err != nil {
		return nil, err
	}
	attachEndpointHealthSnapshots(all, health)

	eps := make([]Endpoint, 0, len(all))
	retiredIDs := make([]int64, 0)
	for _, e := range all {
		if strings.Contains(e.Origin, "#retired-") {
			retiredIDs = append(retiredIDs, e.ID)
			continue
		}
		eps = append(eps, e)
	}
	sort.Slice(retiredIDs, func(i, j int) bool { return retiredIDs[i] < retiredIDs[j] })
	var baseMirror string
	if err := q.QueryRowContext(ctx, `SELECT base_url FROM sources WHERE id=?`, nodeID).Scan(&baseMirror); err != nil {
		return nil, err
	}
	var route string
	routable := true
	if err := q.QueryRowContext(ctx, `SELECT e.origin FROM source_endpoints e
		WHERE e.node_id=? AND e.enabled=1 AND `+endpointUsable+`
		ORDER BY e.preferred DESC, e.id ASC LIMIT 1`, nodeID).Scan(&route); errors.Is(err, sql.ErrNoRows) {
		routable = false
	} else if err != nil {
		return nil, err
	}
	return &EndpointBatchResult{
		Endpoints:            eps,
		RetiredEndpointIDs:   retiredIDs,
		Routable:             routable,
		BaseURLMirror:        baseMirror,
		PolicyInitialization: PolicyInitialization{Status: "not_applicable"},
	}, nil
}

// initializeEndpointRealms 在同一个 *sql.Conn 上为新 Endpoint 初始化 Realm。
// Host 集合唯一来源是 source_host_caps（含 disabled）；继承只取当前 preferred，
// 不回退其它 Endpoint；无继承时用唯一默认策略 provider，缺策略则整笔失败。
func initializeEndpointRealms(ctx context.Context, conn *sql.Conn, nodeID int64, ids []int64, origins []string, preferredBefore int64) (PolicyInitialization, error) {
	result := PolicyInitialization{Status: "completed", Hosts: []RealmInitHost{}}
	if len(ids) == 0 {
		result.Status = "skipped_no_endpoint"
		return result, nil
	}
	hostRows, err := conn.QueryContext(ctx, `SELECT host FROM source_host_caps WHERE source_id=? ORDER BY host`, nodeID)
	if err != nil {
		return result, err
	}
	var hosts []string
	for hostRows.Next() {
		var h string
		if err := hostRows.Scan(&h); err != nil {
			hostRows.Close()
			return result, err
		}
		hosts = append(hosts, h)
	}
	if err := hostRows.Err(); err != nil {
		hostRows.Close()
		return result, err
	}
	hostRows.Close()
	if len(hosts) == 0 {
		// 所有者裁决：零 source_host_caps 按 R0.26 成功，但必须是显式、
		// 可审计的跳过状态；不得解释为“能力已获准”，也不绕过 GW-03。
		result.Status = "skipped_no_caps"
		return result, nil
	}
	var baseURL string
	if err := conn.QueryRowContext(ctx, `SELECT base_url FROM sources WHERE id=?`, nodeID).Scan(&baseURL); err != nil {
		return result, err
	}
	preferredID := preferredBefore
	if preferredID == 0 {
		_ = conn.QueryRowContext(ctx, `SELECT id FROM source_endpoints
			WHERE node_id=? AND enabled=1 AND preferred=1 AND instr(origin,'#retired-')=0 ORDER BY id LIMIT 1`, nodeID).Scan(&preferredID)
	}
	type seed struct {
		primary, extra string
		gen            int64
	}
	seeds := map[string]seed{}
	for _, h := range hosts {
		if preferredID != 0 {
			var sd seed
			err := conn.QueryRowContext(ctx, `SELECT primary_realm,extra_realms,policy_gen FROM source_realm_policy
				WHERE endpoint_id=? AND host=?`, preferredID, h).Scan(&sd.primary, &sd.extra, &sd.gen)
			if err == nil {
				primary, extra, verr := validatePolicyRealms(sd.primary, sd.extra)
				if verr != nil {
					return result, verr
				}
				sd.primary, sd.extra = primary, string(mustJSON(extra))
				seeds[h] = sd
				result.Hosts = append(result.Hosts, RealmInitHost{Host: h, Source: "preferred_endpoint", Gen: sd.gen})
				continue
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return result, err
			}
		}
		primary, extra, ok := defaultRealmSeed(h, baseURL)
		if !ok {
			return result, fmt.Errorf("%w: host=%s", ErrRealmPolicyMissing, h)
		}
		seeds[h] = seed{primary: primary, extra: string(mustJSON(extra)), gen: 1}
		result.Hosts = append(result.Hosts, RealmInitHost{Host: h, Source: "default", Gen: 1})
	}
	now := time.Now().Unix()
	for i, id := range ids {
		ep, err := endpoint.ParseOrigin(origins[i])
		if err != nil {
			return result, err
		}
		for _, h := range hosts {
			sd := seeds[h]
			primary, extra, err := normalizePolicyRealms(sd.primary, mustSlice(sd.extra), false, ep)
			if err != nil {
				return result, err
			}
			if _, err := conn.ExecContext(ctx, `INSERT INTO source_realm_policy
				(endpoint_id,host,primary_realm,extra_realms,policy_gen,updated_at)
				VALUES (?,?,?,?,?,?) ON CONFLICT(endpoint_id,host) DO NOTHING`,
				id, h, primary, string(mustJSON(extra)), sd.gen, now); err != nil {
				return result, err
			}
		}
	}
	return result, nil
}

// defaultRealmSeed 是 Realm 默认策略的唯一 provider；MCR 无 Challenge 特例集中在此。
// EP-006：BaseURL Host 与 registry Host 不同时，BaseURL Realm 为 primary，
// 官方默认 Realm 列入 extra；HTTPS 端口语义按当前冻结裁定保持 CanonicalHost。
func defaultRealmSeed(host, baseURL string) (string, []string, bool) {
	if host == "mcr.microsoft.com" {
		return "https://mcr.microsoft.com", nil, true
	}
	realms := v2auth.DefaultRealmsFor(host)
	if len(realms) == 0 {
		return "", nil, false
	}
	baseHost := hostFromBaseURL(baseURL)
	baseNormalized, _ := registryhost.Normalize(baseHost)
	hostNormalized, _ := registryhost.Normalize(host)
	if baseHost != "" && baseNormalized != "" && baseNormalized != hostNormalized {
		primary := "https://" + baseHost
		extra := appendUniqueRealms(nil, realms...)
		extra = removeRealm(extra, primary)
		if len(extra) > maxPolicyExtraRealms {
			extra = extra[:maxPolicyExtraRealms]
		}
		return primary, extra, true
	}
	return realms[0], realms[1:], true
}

func mustJSON(v []string) []byte {
	b, _ := json.Marshal(v)
	if len(v) == 0 {
		return []byte("[]")
	}
	return b
}

func mustSlice(raw string) []string {
	if raw == "" {
		return nil
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}

// ensureSinglePreferred 必须在写事务内调用：历史重复 preferred 明确报错，
// 不静默挑选、不自动改写。正常路径由调用方先清理/校验，写入后复检。
func ensureSinglePreferred(ctx context.Context, conn *sql.Conn, nodeID int64) error {
	var n int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM source_endpoints
		WHERE node_id=? AND enabled=1 AND preferred=1 AND instr(origin,'#retired-')=0`, nodeID).Scan(&n); err != nil {
		return err
	}
	if n > 1 {
		return ErrRealmPreferredConflict
	}
	return nil
}

func hasActivePreferred(active map[int64]activeEndpoint, keep map[int64]bool) bool {
	for id, e := range active {
		if keep[id] && e.enabled && e.preferred {
			return true
		}
	}
	return false
}

func sameOrigin(a, b string) bool {
	ua, ea := url.Parse(a)
	ub, eb := url.Parse(b)
	if ea != nil || eb != nil {
		return false
	}
	return strings.EqualFold(ua.Scheme, ub.Scheme) && strings.EqualFold(ua.Host, ub.Host)
}
