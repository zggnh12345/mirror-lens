package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/endpoint"
	"github.com/zggnh12345/mirror-lens/internal/registryhost"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// SourceEventPolicyChange 是策略变更事件。它写进 source_events 以便和
// 策略行同一事务提交，但健康统计必须把它排除，否则一次管理操作会占用
// 最近样本并稀释源的可用率。
const SourceEventPolicyChange = "policy_change"

const maxPolicyExtraRealms = 3

// RealmPolicy 是 source_realm_policy 的一行。
var (
	ErrRealmPolicyExists      = errors.New("realm policy already exists")
	ErrRealmPolicyGenConflict = errors.New("realm policy gen conflict")
	ErrRealmEndpointRetired   = errors.New("endpoint retired")
)

type RealmPolicy struct {
	SourceID     int64    `json:"source_id"`
	EndpointID   int64    `json:"endpoint_id"`
	Host         string   `json:"host"`
	PrimaryRealm string   `json:"primary_realm"`
	ExtraRealms  []string `json:"extra_realms"`
	PolicyGen    int64    `json:"policy_gen"`
	UpdatedAt    int64    `json:"updated_at"`
	// Reason 仅用于“策略缺失/无法唯一选择”的只读摘要；正常策略为空。
	Reason string `json:"reason,omitempty"`
}

// StorePolicy 是运行时唯一允许的 sourceID>0 策略来源。
// 它不读旧 Host 白名单，也不做 Host 猜测。
type StorePolicy struct {
	s *Store
}

func NewStorePolicy(s *Store) *StorePolicy {
	return &StorePolicy{s: s}
}

func (p *StorePolicy) Resolve(ctx context.Context, sourceID int64, host string) (v2auth.PolicySnapshot, error) {
	if sourceID < 0 {
		return v2auth.PolicySnapshot{}, fmt.Errorf("%w: source_id=%d", v2auth.ErrPolicyMissing, sourceID)
	}
	if sourceID == 0 {
		// 官方直连策略必须带真实 generation：静态 OfficialPolicy 的
		// CredGen 恒为 0，会让轮换后的凭据继续通过门禁（P0-1）。
		return p.resolveOfficial(ctx, host)
	}
	logical, err := normalizePolicyHost(host)
	if err != nil {
		return v2auth.PolicySnapshot{}, fmt.Errorf("%w: %v", v2auth.ErrPolicyMissing, err)
	}
	// G0-REALM-P1-09：运行时解析也必须拒绝多 preferred，不能静默选第一行。
	var activeCount, preferredCount int
	if err := p.s.db.QueryRowContext(ctx, `SELECT count(*), COALESCE(SUM(preferred),0)
		FROM source_endpoints WHERE node_id=? AND enabled=1 AND `+endpointActiveSQL+``, sourceID).
		Scan(&activeCount, &preferredCount); err != nil {
		return v2auth.PolicySnapshot{}, err
	}
	if activeCount == 0 {
		return v2auth.PolicySnapshot{}, fmt.Errorf("%w: no_preferred_enabled_endpoint", v2auth.ErrPolicyMissing)
	}
	if preferredCount > 1 {
		return v2auth.PolicySnapshot{}, ErrRealmPreferredConflict
	}
	var primary, extraJSON, origin, tlsServerName string
	var policyGen, endpointID, endpointGen int64
	var allowPlain int
	err = p.s.db.QueryRowContext(ctx, `SELECT p.primary_realm, p.extra_realms, p.policy_gen,
			e.id, e.gen, e.allow_plain_http, e.origin, e.tls_server_name
		FROM source_realm_policy p
		JOIN source_endpoints e ON e.id=p.endpoint_id
		JOIN sources s ON s.id=e.node_id AND s.retired=0 AND s.status<>'archived'
		WHERE e.node_id=? AND p.host=? AND e.enabled=1 AND `+endpointActiveAliasSQL+`
		  AND e.id=(SELECT id FROM source_endpoints
		            WHERE node_id=? AND enabled=1 AND `+endpointActiveSQL+`
		            ORDER BY preferred DESC, id LIMIT 1)`, sourceID, logical, sourceID).
		Scan(&primary, &extraJSON, &policyGen, &endpointID, &endpointGen, &allowPlain, &origin, &tlsServerName)
	if errors.Is(err, sql.ErrNoRows) {
		return v2auth.PolicySnapshot{}, fmt.Errorf("%w: source_id=%d host=%s", v2auth.ErrPolicyMissing, sourceID, logical)
	}
	if err != nil {
		return v2auth.PolicySnapshot{}, err
	}
	primary, extras, err := validatePolicyRealms(primary, extraJSON)
	if err != nil {
		return v2auth.PolicySnapshot{}, fmt.Errorf("source_id=%d host=%s 的策略非法: %w", sourceID, logical, err)
	}
	var credGen int64
	if err := p.s.db.QueryRowContext(ctx, `SELECT gen FROM registry_host_gen WHERE host=?`, logical).Scan(&credGen); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return v2auth.PolicySnapshot{}, err
	}
	var sourceOrigin endpoint.Endpoint
	if allowPlain != 0 {
		if ep, perr := endpoint.Parse(origin); perr == nil && ep.Scheme() == endpoint.HTTP {
			sourceOrigin = ep
		} else {
			allowPlain = 0
		}
	}
	return v2auth.PolicySnapshot{
		SourceID:             sourceID,
		EndpointID:           endpointID,
		EndpointGen:          endpointGen,
		LogicalHost:          logical,
		CredentialTargetHost: logical,
		PolicyGen:            policyGen,
		CredGen:              credGen,
		Official:             false,
		AllowSameHost:        false,
		Scheme:               "https",
		Realms:               append([]string{primary}, extras...),
		AllowPlainHTTP:       allowPlain != 0,
		SourceOrigin:         sourceOrigin,
		TLSServerName:        tlsServerName,
	}, nil
}

// ResolveTarget 按实际回源 target 精确匹配 Endpoint，返回该 Endpoint 的
// 策略快照。origin 不匹配、Endpoint 被停用或没有策略都 fail closed。
func (p *StorePolicy) ResolveTarget(ctx context.Context, sourceID int64, host string, target *url.URL) (v2auth.PolicySnapshot, error) {
	if sourceID <= 0 {
		return p.Resolve(ctx, sourceID, host)
	}
	logical, err := normalizePolicyHost(host)
	if err != nil {
		return v2auth.PolicySnapshot{}, fmt.Errorf("%w: %v", v2auth.ErrPolicyMissing, err)
	}
	if target == nil {
		return v2auth.PolicySnapshot{}, fmt.Errorf("%w: source_id=%d host=%s 缺少回源 target", v2auth.ErrPolicyMissing, sourceID, logical)
	}
	te, err := endpoint.FromURL(target)
	if err != nil {
		return v2auth.PolicySnapshot{}, fmt.Errorf("%w: 回源 target 非法: %v", v2auth.ErrPolicyMissing, err)
	}
	var primary, extraJSON, origin, tlsServerName string
	var policyGen, endpointID, endpointGen int64
	var allowPlain int
	err = p.s.db.QueryRowContext(ctx, `SELECT p.primary_realm, p.extra_realms, p.policy_gen,
			e.id, e.gen, e.allow_plain_http, e.origin, e.tls_server_name
		FROM source_endpoints e
		JOIN source_realm_policy p ON p.endpoint_id=e.id AND p.host=?
		WHERE e.node_id=? AND e.origin=? AND e.enabled=1 AND `+endpointActiveAliasSQL+``,
		logical, sourceID, te.Origin()).
		Scan(&primary, &extraJSON, &policyGen, &endpointID, &endpointGen, &allowPlain, &origin, &tlsServerName)
	if errors.Is(err, sql.ErrNoRows) {
		return v2auth.PolicySnapshot{}, fmt.Errorf("%w: source_id=%d host=%s endpoint=%s", v2auth.ErrPolicyMissing, sourceID, logical, te.Origin())
	}
	if err != nil {
		return v2auth.PolicySnapshot{}, err
	}
	primary, extras, err := validatePolicyRealms(primary, extraJSON)
	if err != nil {
		return v2auth.PolicySnapshot{}, fmt.Errorf("source_id=%d host=%s 的策略非法: %w", sourceID, logical, err)
	}
	var credGen int64
	if err := p.s.db.QueryRowContext(ctx, `SELECT gen FROM registry_host_gen WHERE host=?`, logical).Scan(&credGen); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return v2auth.PolicySnapshot{}, err
	}
	var sourceOrigin endpoint.Endpoint
	if allowPlain != 0 {
		ep, perr := endpoint.Parse(origin)
		if perr != nil || ep.Scheme() != endpoint.HTTP {
			return v2auth.PolicySnapshot{}, fmt.Errorf("%w: endpoint=%s allow_plain_http 与 origin 不一致", v2auth.ErrPolicyMissing, te.Origin())
		}
		sourceOrigin = ep
	}
	return v2auth.PolicySnapshot{
		SourceID:             sourceID,
		EndpointID:           endpointID,
		EndpointGen:          endpointGen,
		LogicalHost:          logical,
		CredentialTargetHost: logical,
		PolicyGen:            policyGen,
		CredGen:              credGen,
		Official:             false,
		AllowSameHost:        false,
		Scheme:               "https",
		Realms:               append([]string{primary}, extras...),
		AllowPlainHTTP:       allowPlain != 0,
		SourceOrigin:         sourceOrigin,
		TLSServerName:        tlsServerName,
	}, nil
}

// EndpointOriginState 是目标 Origin 在某个 Node 生命周期中的唯一判定。
type EndpointOriginState uint8

const (
	EndpointOriginUnknown EndpointOriginState = iota
	EndpointOriginActive
	EndpointOriginDisabled
	EndpointOriginRetired
)

func (s EndpointOriginState) String() string {
	switch s {
	case EndpointOriginActive:
		return "active"
	case EndpointOriginDisabled:
		return "disabled"
	case EndpointOriginRetired:
		return "retired"
	default:
		return "unknown"
	}
}

// EndpointOriginMatch 是 ClassifyEndpointOrigin 的结果；Unknown 时 ID/Gen 为 0。
type EndpointOriginMatch struct {
	State        EndpointOriginState
	EndpointID   int64
	EndpointGen  int64
	StoredOrigin string
}

// ClassifyEndpointOrigin 只读判定目标 Origin 在同一 Node 内的生命周期。
// 一次查询该 Node 的全部 Endpoint 行（上限 16），在 Go 侧按
// Active > Disabled > Retired > Unknown 判定；Active 必须优先于同 Origin
// 的历史 tombstone。sourceID<=0 不属于候选 Endpoint 分类，直接拒绝。
func (p *StorePolicy) ClassifyEndpointOrigin(ctx context.Context, sourceID int64, origin string) (EndpointOriginMatch, error) {
	if sourceID <= 0 {
		return EndpointOriginMatch{}, fmt.Errorf("%w: 候选 Endpoint 分类需要正整数 source_id，实际 %d", v2auth.ErrPolicyMissing, sourceID)
	}
	if strings.TrimSpace(origin) == "" {
		return EndpointOriginMatch{}, fmt.Errorf("%w: 目标 Origin 为空", v2auth.ErrPolicyMissing)
	}
	want, err := endpoint.ParseOrigin(origin)
	if err != nil {
		return EndpointOriginMatch{}, fmt.Errorf("%w: 目标 Origin 非法: %v", v2auth.ErrPolicyMissing, err)
	}
	rows, err := p.s.db.QueryContext(ctx, `SELECT id, gen, enabled, origin FROM source_endpoints WHERE node_id=? ORDER BY id`, sourceID)
	if err != nil {
		return EndpointOriginMatch{}, err
	}
	defer rows.Close()

	var disabled, retired *EndpointOriginMatch
	for rows.Next() {
		var id, gen int64
		var enabled int
		var stored string
		if err := rows.Scan(&id, &gen, &enabled, &stored); err != nil {
			return EndpointOriginMatch{}, err
		}
		base := stored
		tombstone := false
		if i := strings.Index(base, "#retired-"); i >= 0 {
			base = base[:i]
			tombstone = true
		}
		if base != want.Origin() {
			continue
		}
		m := EndpointOriginMatch{EndpointID: id, EndpointGen: gen, StoredOrigin: stored}
		if !tombstone && enabled != 0 {
			m.State = EndpointOriginActive
			return m, nil
		}
		if tombstone {
			if retired == nil {
				m.State = EndpointOriginRetired
				retired = &m
			}
			continue
		}
		if disabled == nil {
			m.State = EndpointOriginDisabled
			disabled = &m
		}
	}
	if err := rows.Err(); err != nil {
		return EndpointOriginMatch{}, err
	}
	if disabled != nil {
		return *disabled, nil
	}
	if retired != nil {
		return *retired, nil
	}
	return EndpointOriginMatch{State: EndpointOriginUnknown}, nil
}

// resolveOfficial 是官方直连策略的唯一生产实现。
//
// Host 来自已解析 plan，可能是测试/内网地址；这里只做基本收敛，不做
// registryhost 白名单校验。generation 读取失败（DB 错误）必须 fail closed；
// 行缺失时 CredGenKnown=false，由 AuthorizeCredential 拒绝凭据认证，
// 匿名路径不受影响。
func (p *StorePolicy) resolveOfficial(ctx context.Context, host string) (v2auth.PolicySnapshot, error) {
	logical := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "/"))
	if logical == "" {
		return v2auth.PolicySnapshot{}, fmt.Errorf("%w: 官方 Host 为空", v2auth.ErrPolicyMissing)
	}
	snap := v2auth.PolicySnapshot{
		SourceID:             0,
		LogicalHost:          logical,
		CredentialTargetHost: logical,
		Official:             true,
		AllowSameHost:        true,
		Scheme:               "https",
		Realms:               append([]string(nil), v2auth.DefaultRealmsFor(logical)...),
	}
	var gen int64
	err := p.s.db.QueryRowContext(ctx, `SELECT gen FROM registry_host_gen WHERE host=?`, logical).Scan(&gen)
	switch {
	case err == nil:
		snap.CredGen = gen
		snap.CredGenKnown = true
	case errors.Is(err, sql.ErrNoRows):
		// 没有代次行：匿名可用，凭据认证会被门禁拒绝。
	default:
		return v2auth.PolicySnapshot{}, fmt.Errorf("读取官方凭据代次: %w", err)
	}
	return snap, nil
}

// GetRealmPolicy 读取一行策略；没有行时返回 ErrPolicyMissing 语义的错误。
func (s *Store) GetRealmPolicy(sourceID int64, rawHost string) (*RealmPolicy, error) {
	host, err := normalizePolicyHost(rawHost)
	if err != nil {
		return nil, err
	}
	// G0-REALM-P1-09：读取路径先确认“唯一可路由 Endpoint”，多 preferred
	// 必须显式报冲突，不能静默 LIMIT 1。
	var activeCount, preferredCount int
	if err := s.db.QueryRow(`SELECT count(*), COALESCE(SUM(preferred),0)
		FROM source_endpoints WHERE node_id=? AND enabled=1 AND `+endpointActiveSQL+``, sourceID).
		Scan(&activeCount, &preferredCount); err != nil {
		return nil, err
	}
	if activeCount == 0 {
		return nil, ErrNoActiveEndpoint
	}
	if preferredCount > 1 {
		return nil, ErrRealmPreferredConflict
	}
	var primary, extraJSON string
	var gen, updated, endpointID int64
	err = s.db.QueryRow(`SELECT p.primary_realm, p.extra_realms, p.policy_gen, p.updated_at, e.id
		FROM source_realm_policy p
		JOIN source_endpoints e ON e.id=p.endpoint_id
		JOIN sources s ON s.id=e.node_id AND s.retired=0 AND s.status<>'archived'
		WHERE e.node_id=? AND p.host=? AND e.enabled=1 AND `+endpointActiveAliasSQL+`
		  AND e.id=(SELECT id FROM source_endpoints
		            WHERE node_id=? AND enabled=1 AND `+endpointActiveSQL+`
		            ORDER BY preferred DESC, id LIMIT 1)`, sourceID, host, sourceID).
		Scan(&primary, &extraJSON, &gen, &updated, &endpointID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: realm_policy_missing", v2auth.ErrPolicyMissing)
	}
	if err != nil {
		return nil, err
	}
	primary, extras, err := validatePolicyRealms(primary, extraJSON)
	if err != nil {
		return nil, err
	}
	return &RealmPolicy{SourceID: sourceID, EndpointID: endpointID, Host: host, PrimaryRealm: primary, ExtraRealms: extras, PolicyGen: gen, UpdatedAt: updated}, nil
}

// SetRealmPolicy 显式替换一个 (source_id, host) 的策略并把 policy_gen 加一。
// 策略行和事件在同一事务里；主键冲突也走更新，不会覆盖另一行。
func (s *Store) SetRealmPolicy(sourceID int64, rawHost, primary string, extra []string) error {
	host, err := normalizePolicyHost(rawHost)
	if err != nil {
		return err
	}
	ctx := context.Background()
	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		return err
	}
	defer conn.Close()
	defer rollbackConn(ctx, conn)

	var one int
	var status string
	if err := conn.QueryRowContext(ctx, `SELECT 1, status FROM sources WHERE id=?`, sourceID).Scan(&one, &status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrSourceNotFound
		}
		return err
	}
	// HTTP Realm 窄例外只认该 Source 当前活跃 Endpoint 的完整 Origin；
	// sources.base_url 只是兼容镜像，多 Endpoint 下不作为授权来源。
	allowPlain, origin, err := endpointPlainOrigin(ctx, conn, sourceID)
	if err != nil {
		return err
	}
	primary, extra, err = normalizePolicyRealms(primary, extra, allowPlain, origin)
	if err != nil {
		return err
	}
	if status == "archived" {
		return ErrArchived
	}
	if err := conn.QueryRowContext(ctx, `SELECT 1 FROM source_host_caps WHERE source_id=? AND host=?`, sourceID, host).Scan(&one); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrHostCapsNotFound
		}
		return err
	}
	if err := setRealmPolicyConn(ctx, conn, sourceID, host, primary, extra, true); err != nil {
		return err
	}
	if err := invalidateRealmVerdictsConn(ctx, conn, sourceID, host); err != nil {
		return err
	}
	if err := recordPolicyChangeConn(ctx, conn, sourceID); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, "COMMIT")
	return err
}

// endpointPlainOrigin 返回该 Source 唯一活跃 Endpoint 的 HTTP 窄例外上下文。
// 多 Endpoint 或任一 Endpoint 非 HTTP 时 fail closed：不授权任何 HTTP Realm。
func endpointPlainOrigin(ctx context.Context, q sqlWriteQuerier, sourceID int64) (bool, endpoint.Endpoint, error) {
	rows, err := q.QueryContext(ctx, `SELECT origin FROM source_endpoints
		WHERE node_id=? AND enabled=1 AND `+endpointActiveSQL+` ORDER BY id`, sourceID)
	if err != nil {
		return false, endpoint.Endpoint{}, err
	}
	defer rows.Close()
	var origins []string
	for rows.Next() {
		var o string
		if err := rows.Scan(&o); err != nil {
			return false, endpoint.Endpoint{}, err
		}
		origins = append(origins, o)
	}
	if err := rows.Err(); err != nil {
		return false, endpoint.Endpoint{}, err
	}
	if len(origins) != 1 {
		return false, endpoint.Endpoint{}, nil
	}
	allow, ep := sourcePlainOrigin(origins[0])
	return allow, ep, nil
}

// invalidateRealmVerdictsConn 让认证 Realm 变更后的健康/能力/恢复结论失效。
func invalidateRealmVerdictsConn(ctx context.Context, q sqlWriteQuerier, sourceID int64, host string) error {
	now := time.Now().Unix()
	if _, err := q.ExecContext(ctx, `UPDATE source_host_caps SET enabled=1, effective_status=?, registry_path_mode=''
		WHERE source_id=? AND host=?`, HostStatusUnknown, sourceID, host); err != nil {
		return err
	}
	if _, err := q.ExecContext(ctx, `DELETE FROM source_health_scope
		WHERE source_id=? AND family='registry' AND scope=?`, sourceID, host); err != nil {
		return err
	}
	if host == "docker.io" || host == "ghcr.io" {
		fam := "docker"
		if host == "ghcr.io" {
			fam = "ghcr"
		}
		if _, err := q.ExecContext(ctx, `DELETE FROM source_health WHERE source_id=? AND family=?`, sourceID, fam); err != nil {
			return err
		}
	}
	_, err := q.ExecContext(ctx, `UPDATE registry_host_recovery
		SET state='initial', next_probe_at=?, rec_failures=0, retry_failures=0, last_error='', updated_at=?
		WHERE source_id=? AND family='registry' AND scope=?`, now, now, sourceID, host)
	return err
}

// sqlWriteQuerier 让同一段写逻辑同时接受 *sql.Tx 与 BEGIN IMMEDIATE 的 *sql.Conn。
type sqlWriteQuerier interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// setRealmPolicyTx 只接受事务，确保业务行、策略行和事件不会被拆开提交。
func setRealmPolicyTx(tx *sql.Tx, sourceID int64, host, primary string, extra []string, bump bool) error {
	return setRealmPolicyOn(context.Background(), tx, sourceID, host, primary, extra, bump)
}

// setRealmPolicyConn 是 BEGIN IMMEDIATE 同一连接上的策略写入。
func setRealmPolicyConn(ctx context.Context, conn *sql.Conn, sourceID int64, host, primary string, extra []string, bump bool) error {
	return setRealmPolicyOn(ctx, conn, sourceID, host, primary, extra, bump)
}

// bump=false 用于 AddSource 的初始行（policy_gen=1）。
// 策略物理归属 Endpoint：对 Node 的每个 Endpoint 各写一行；0 Endpoint
// 时跳过并依赖调用方记录，绝不伪造 endpoint_id=0。
func setRealmPolicyOn(ctx context.Context, q sqlWriteQuerier, sourceID int64, host, primary string, extra []string, bump bool) error {
	rows, err := q.QueryContext(ctx, `SELECT id FROM source_endpoints WHERE node_id=? AND enabled=1 AND `+endpointActiveSQL+` ORDER BY id`, sourceID)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if len(ids) == 0 {
		return nil
	}
	extraJSON, _ := json.Marshal(extra)
	now := time.Now().Unix()
	for _, endpointID := range ids {
		if bump {
			_, err = q.ExecContext(ctx, `INSERT INTO source_realm_policy
(endpoint_id, host, primary_realm, extra_realms, policy_gen, updated_at)
VALUES(?,?,?,?,1,?)
ON CONFLICT(endpoint_id, host) DO UPDATE SET
  primary_realm=excluded.primary_realm,
  extra_realms=excluded.extra_realms,
  policy_gen=source_realm_policy.policy_gen+1,
  updated_at=excluded.updated_at`,
				endpointID, host, primary, string(extraJSON), now)
		} else {
			_, err = q.ExecContext(ctx, `INSERT INTO source_realm_policy
(endpoint_id, host, primary_realm, extra_realms, policy_gen, updated_at)
VALUES(?,?,?,?,1,?)`, endpointID, host, primary, string(extraJSON), now)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func recordPolicyChangeTx(tx *sql.Tx, sourceID int64) error {
	return recordPolicyChangeOn(context.Background(), tx, sourceID)
}

func recordPolicyChangeOn(ctx context.Context, q sqlWriteQuerier, sourceID int64) error {
	_, err := q.ExecContext(ctx, `INSERT INTO source_events(source_id, kind, ts, ok, neutral, ms, code)
		VALUES(?,?,?,?,?,0,0)`, sourceID, SourceEventPolicyChange, time.Now().Unix(), 1, 1)
	return err
}

// recordPolicyChangeConn 是 BEGIN IMMEDIATE 专用连接版的策略变更审计写入，
// 与 recordPolicyChangeTx 写入完全相同的事件行，供 F1 ChangeEndpoint 单事务使用。
func recordPolicyChangeConn(ctx context.Context, conn *sql.Conn, sourceID int64) error {
	_, err := conn.ExecContext(ctx, `INSERT INTO source_events(source_id, kind, ts, ok, neutral, ms, code)
		VALUES(?,?,?,?,?,0,0)`, sourceID, SourceEventPolicyChange, time.Now().Unix(), 1, 1)
	return err
}

// policySeedForSource 生成首次策略。规则：
//   - 已知 repo_host 且 BaseURL Host 相同：使用官方默认 Realm；
//   - 已知 repo_host 但 BaseURL Host 不同（如 m.daocloud.io -> public.ecr.aws，
//     或 ghcr.dockerproxy.com -> ghcr.io）：BaseURL origin 为主，官方 Realm
//     作为额外白名单；镜像自身的 origin 必须能用，官方 Realm 是已知安全来源；
//   - 未知 Host 在迁移时返回 ok=false，进入报告并 fail closed；新源 allowUnknown
//     时使用 BaseURL origin，便于手工新增自定义源。
func SeedPolicyForSource(baseURL, repoHost string, allowUnknown bool) (primary string, extra []string, ok bool) {
	return policySeedForSource(baseURL, repoHost, allowUnknown)
}

func policySeedForSource(baseURL, repoHost string, allowUnknown bool) (primary string, extra []string, ok bool) {
	repoHost, err := registryhost.Normalize(repoHost)
	if err != nil || repoHost == "" {
		return "", nil, false
	}
	baseHost := hostFromBaseURL(baseURL)
	baseNormalized, _ := registryhost.Normalize(baseHost)

	if p, e, found := knownPolicySeed(repoHost); found {
		if baseNormalized != "" && baseNormalized != repoHost {
			primary = "https://" + baseHost
			// 已知官方 Realm 不能因为 BaseURL 换了镜像域名就丢掉：
			// 例如 ghcr.dockerproxy.com 的 token 端点仍是 ghcr.io。
			extra = appendUniqueRealms(extra, p)
			extra = appendUniqueRealms(extra, e...)
			extra = removeRealm(extra, primary)
			if len(extra) > maxPolicyExtraRealms {
				extra = extra[:maxPolicyExtraRealms]
			}
			return primary, extra, true
		}
		if baseHost != "" && baseNormalized == "" {
			return "https://" + baseHost, nil, true
		}
		return p, e, true
	}
	if !allowUnknown {
		return "", nil, false
	}
	if baseHost != "" {
		return "https://" + baseHost, nil, true
	}
	return "https://" + repoHost, nil, true
}

func appendUniqueRealms(dst []string, src ...string) []string {
	seen := make(map[string]bool, len(dst)+len(src))
	for _, x := range dst {
		seen[x] = true
	}
	for _, x := range src {
		if x != "" && !seen[x] {
			dst = append(dst, x)
			seen[x] = true
		}
	}
	return dst
}

func removeRealm(list []string, drop string) []string {
	out := list[:0]
	for _, x := range list {
		if x != drop {
			out = append(out, x)
		}
	}
	return out
}

func knownPolicySeed(repoHost string) (string, []string, bool) {
	realms := v2auth.DefaultRealmsFor(repoHost)
	if len(realms) == 0 {
		if registryhost.IsArtifactRegistry(repoHost) {
			return "https://" + repoHost, nil, true
		}
		return "", nil, false
	}
	primary := realms[0]
	var extra []string
	if len(realms) > 1 {
		extra = append(extra, realms[1:]...)
	}
	return primary, extra, true
}

func hostFromBaseURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	h, err := registryhost.Normalize(u.Hostname())
	if err != nil {
		return ""
	}
	return h
}

func normalizePolicyHost(raw string) (string, error) {
	h, err := registryhost.Normalize(raw)
	if err != nil {
		return "", err
	}
	if h == "" {
		return "", errors.New("策略 Host 不能为空")
	}
	return h, nil
}

func normalizePolicyRealms(primary string, extra []string, allowPlain bool, origin endpoint.Endpoint) (string, []string, error) {
	primary, err := normalizeRealm(primary, allowPlain, origin)
	if err != nil {
		return "", nil, err
	}
	if len(extra) > maxPolicyExtraRealms {
		return "", nil, fmt.Errorf("extra_realms 最多 %d 个，实际 %d", maxPolicyExtraRealms, len(extra))
	}
	seen := map[string]bool{primary: true}
	out := make([]string, 0, len(extra))
	for _, raw := range extra {
		r, err := normalizeRealm(raw, allowPlain, origin)
		if err != nil {
			return "", nil, err
		}
		if seen[r] {
			continue
		}
		seen[r] = true
		out = append(out, r)
	}
	return primary, out, nil
}

func validatePolicyRealms(primary, extraJSON string) (string, []string, error) {
	var extra []string
	if err := json.Unmarshal([]byte(extraJSON), &extra); err != nil {
		return "", nil, fmt.Errorf("extra_realms 不是 JSON 数组: %w", err)
	}
	// 读模式：允许读取已持久化的 HTTP Realm（写入路径已做过 Origin 校验）。
	return normalizePolicyRealms(primary, extra, true, endpoint.Endpoint{})
}

// sourcePlainOrigin 从 sources.base_url 派生 HTTP Realm 窄例外所需上下文。
// 非 HTTP 或解析失败时 allowPlain=false，HTTP Realm 一律拒绝。
func sourcePlainOrigin(baseURL string) (bool, endpoint.Endpoint) {
	ep, err := endpoint.Parse(baseURL)
	if err != nil || ep.Scheme() != endpoint.HTTP {
		return false, endpoint.Endpoint{}
	}
	return true, ep
}

// bracketLegacyIPv6Realm 兼容早期构建写入的无方括号 IPv6 Realm。
// 仅当整串是 https://<IPv6 字面量> 时才补方括号，带 path/query/端口
// 或非法 Host 一律保持原样交给后续校验拒绝。
func bracketLegacyIPv6Realm(raw string) string {
	trimmed := strings.TrimSpace(raw)
	const prefix = "https://"
	if !strings.HasPrefix(trimmed, prefix) {
		return raw
	}
	host := strings.TrimPrefix(trimmed, prefix)
	if host == "" || strings.ContainsAny(host, "/?#[]") || strings.Count(host, ":") < 2 {
		return raw
	}
	if ip := net.ParseIP(host); ip == nil || ip.To4() != nil {
		return raw
	}
	return prefix + "[" + host + "]"
}

// httpsRealmOrigin 生成不带端口的 HTTPS Realm 规范串。
// IPv6 字面量必须保留方括号，否则 "https://2001:db8::12" 不是合法 URL，
// 后续 endpoint.Parse 会失败，导致该 Realm 永远无法匹配 Challenge。
func httpsRealmOrigin(host string) string {
	if ip := net.ParseIP(host); ip != nil && ip.To4() == nil {
		return "https://[" + host + "]"
	}
	return "https://" + host
}

func normalizeRealm(raw string, allowPlain bool, sourceOrigin endpoint.Endpoint) (string, error) {
	raw = bracketLegacyIPv6Realm(raw)
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", fmt.Errorf("Realm 无法解析: %w", err)
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("Realm 必须是 https origin，不能带 userinfo/query/fragment: %q", raw)
	}
	if u.Path != "" && u.Path != "/" {
		return "", fmt.Errorf("Realm 不能带 path: %q", raw)
	}
	ep, err := endpoint.FromURL(u)
	if err != nil {
		return "", fmt.Errorf("Realm 无法解析: %w", err)
	}
	if ep.Scheme() != endpoint.HTTPS && ep.Scheme() != endpoint.HTTP {
		return "", fmt.Errorf("Realm 必须是 http(s) origin: %q", raw)
	}
	// 读模式（allowPlain 且无 SourceOrigin）：允许读回已持久化的值。
	if allowPlain && sourceOrigin.IsZero() {
		if ep.Scheme() == endpoint.HTTP {
			return ep.Origin(), nil
		}
		return httpsRealmOrigin(ep.Host()), nil
	}

	// HTTP 窄例外：只有该 Source 的 base_url 是 HTTP，且 Realm 与它
	// 完整 Origin（Scheme/Host/EffectivePort）全等时才放行。
	// 不同端口不会自动获得授权。
	if ep.Scheme() == endpoint.HTTP {
		if !allowPlain {
			return "", fmt.Errorf("Realm 必须是 https origin，不能带 userinfo/query/fragment: %q", raw)
		}
		if !ep.Equal(sourceOrigin) {
			return "", fmt.Errorf("HTTP Realm 必须与 SourceEndpoint 完整 Origin 一致: %q", raw)
		}
		return ep.Origin(), nil
	}

	// HTTPS Realm 身份按 CanonicalHost 比较，端口忽略（冻结裁定 ②）。
	// IP 字面量不参与 DNS 规范化，只允许精确匹配 SourceEndpoint 的 Host，
	// 防止同网段其它 IP 借 Realm 白名单获得凭据。
	if net.ParseIP(ep.Host()) != nil {
		if sourceOrigin.IsZero() || !strings.EqualFold(ep.Host(), sourceOrigin.Host()) {
			return "", fmt.Errorf("IP Realm 必须精确匹配 SourceEndpoint Host: %q", raw)
		}
		return httpsRealmOrigin(ep.Host()), nil
	}
	host, err := registryhost.Normalize(ep.Host())
	if err != nil {
		return "", err
	}
	if host == "" {
		return "", fmt.Errorf("Realm 缺 Host: %q", raw)
	}
	return "https://" + host, nil
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// PolicyListItem 是某个 Host 下的一条 Source 及其策略（策略可能缺失）。
type PolicyListItem struct {
	SourceID     int64        `json:"source_id"`
	Name         string       `json:"name"`
	BaseURL      string       `json:"base_url"`
	RepoHost     string       `json:"repo_host"`
	Enabled      bool         `json:"enabled"`
	Status       string       `json:"status"`
	RegistryCap  int          `json:"registry_cap"`
	RegistryPath string       `json:"registry_path_mode"`
	Policy       *RealmPolicy `json:"policy"`
	Reason       string       `json:"reason,omitempty"`
}

// ListRealmPolicies 返回某个 Host 下所有未归档 Source 及策略。
// host 为空返回空列表，调用方应先取 Host 汇总。
func (s *Store) ListRealmPolicies(rawHost string) ([]PolicyListItem, error) {
	host, err := normalizePolicyHost(rawHost)
	if err != nil {
		return nil, err
	}
	if host == "" {
		return nil, nil
	}
	rows, err := s.db.Query(`SELECT s.id, s.name, s.base_url, c.host, s.enabled, s.status,
		c.effective_status, c.registry_path_mode,
		(SELECT p.primary_realm FROM source_realm_policy p JOIN source_endpoints e ON e.id=p.endpoint_id
		 WHERE e.node_id=s.id AND p.host=c.host AND e.enabled=1 AND `+endpointActiveAliasSQL+`
		   AND e.id=(SELECT id FROM source_endpoints WHERE node_id=s.id AND enabled=1 AND `+endpointActiveSQL+` ORDER BY preferred DESC,id LIMIT 1)),
		(SELECT p.extra_realms FROM source_realm_policy p JOIN source_endpoints e ON e.id=p.endpoint_id
		 WHERE e.node_id=s.id AND p.host=c.host AND e.enabled=1 AND `+endpointActiveAliasSQL+`
		   AND e.id=(SELECT id FROM source_endpoints WHERE node_id=s.id AND enabled=1 AND `+endpointActiveSQL+` ORDER BY preferred DESC,id LIMIT 1)),
		(SELECT p.policy_gen FROM source_realm_policy p JOIN source_endpoints e ON e.id=p.endpoint_id
		 WHERE e.node_id=s.id AND p.host=c.host AND e.enabled=1 AND `+endpointActiveAliasSQL+`
		   AND e.id=(SELECT id FROM source_endpoints WHERE node_id=s.id AND enabled=1 AND `+endpointActiveSQL+` ORDER BY preferred DESC,id LIMIT 1)),
		(SELECT p.updated_at FROM source_realm_policy p JOIN source_endpoints e ON e.id=p.endpoint_id
		 WHERE e.node_id=s.id AND p.host=c.host AND e.enabled=1 AND `+endpointActiveAliasSQL+`
		   AND e.id=(SELECT id FROM source_endpoints WHERE node_id=s.id AND enabled=1 AND `+endpointActiveSQL+` ORDER BY preferred DESC,id LIMIT 1)),
		(SELECT e.id FROM source_endpoints e
		 WHERE e.node_id=s.id AND e.enabled=1 AND `+endpointActiveAliasSQL+`
		 ORDER BY e.preferred DESC,e.id LIMIT 1),
		CASE
		 WHEN NOT EXISTS (SELECT 1 FROM source_endpoints e WHERE e.node_id=s.id AND e.enabled=1 AND `+endpointActiveAliasSQL+`) THEN 'no_preferred_enabled_endpoint'
		 WHEN (SELECT count(*) FROM source_endpoints e WHERE e.node_id=s.id AND e.enabled=1 AND e.preferred=1 AND `+endpointActiveAliasSQL+`) > 1 THEN 'realm_preferred_conflict'
		 WHEN NOT EXISTS (SELECT 1 FROM source_realm_policy p JOIN source_endpoints e ON e.id=p.endpoint_id
		   WHERE e.node_id=s.id AND p.host=c.host AND e.enabled=1 AND `+endpointActiveAliasSQL+`
		     AND e.id=(SELECT id FROM source_endpoints WHERE node_id=s.id AND enabled=1 AND `+endpointActiveSQL+` ORDER BY preferred DESC,id LIMIT 1)) THEN 'realm_policy_missing'
		 ELSE ''
		END
		FROM source_host_caps c
		JOIN sources s ON s.id=c.source_id
		WHERE c.host=? AND s.status<>'archived' AND s.retired=0
		ORDER BY s.id`, host)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PolicyListItem
	for rows.Next() {
		var it PolicyListItem
		var primary, extra sql.NullString
		var gen, updated, endpointID sql.NullInt64
		var reason string
		var status string
		if err := rows.Scan(&it.SourceID, &it.Name, &it.BaseURL, &it.RepoHost, &it.Enabled, &it.Status,
			&status, &it.RegistryPath, &primary, &extra, &gen, &updated, &endpointID, &reason); err != nil {
			return nil, err
		}
		it.RegistryCap = capForStatus(status)
		it.Reason = reason
		if primary.Valid {
			extras, err := parseExtraRealms(extra.String)
			if err != nil {
				return nil, err
			}
			it.Policy = &RealmPolicy{
				SourceID: it.SourceID, EndpointID: endpointID.Int64, Host: it.RepoHost, PrimaryRealm: primary.String,
				ExtraRealms: extras, PolicyGen: gen.Int64, UpdatedAt: updated.Int64,
			}
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// PolicyHostSummary 是 Host 只读汇总的一行。
type PolicyHostSummary struct {
	Host       string `json:"host"`
	Sources    int    `json:"sources"`
	WithPolicy int    `json:"with_policy"`
}

// ListPolicyHosts 汇总当前有 Source 归属的 Host。
func (s *Store) ListPolicyHosts() ([]PolicyHostSummary, error) {
	rows, err := s.db.Query(`SELECT c.host,
		COUNT(*),
		SUM(CASE WHEN EXISTS (
			SELECT 1 FROM source_realm_policy p JOIN source_endpoints e ON e.id=p.endpoint_id
			WHERE e.node_id=c.source_id AND p.host=c.host AND e.enabled=1 AND ` + endpointActiveAliasSQL + `) THEN 1 ELSE 0 END)
		FROM source_host_caps c
		JOIN sources s ON s.id=c.source_id
		WHERE s.status<>'archived' AND s.retired=0
		GROUP BY c.host ORDER BY c.host`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PolicyHostSummary
	for rows.Next() {
		var x PolicyHostSummary
		if err := rows.Scan(&x.Host, &x.Sources, &x.WithPolicy); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// DeleteRealmPolicy 删除一行策略并记录事件。删除后运行时必须 fail closed。
func (s *Store) DeleteRealmPolicy(sourceID int64, rawHost string) error {
	host, err := normalizePolicyHost(rawHost)
	if err != nil {
		return err
	}
	ctx := context.Background()
	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		return err
	}
	defer conn.Close()
	defer rollbackConn(ctx, conn)
	res, err := conn.ExecContext(ctx, `DELETE FROM source_realm_policy
		WHERE host=? AND endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=?)`, host, sourceID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return v2auth.ErrPolicyMissing
	}
	if err := invalidateRealmVerdictsConn(ctx, conn, sourceID, host); err != nil {
		return err
	}
	if err := recordPolicyChangeConn(ctx, conn, sourceID); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, "COMMIT")
	return err
}

// PolicyEvent 是策略变更事件（source_events 的 policy_change 行）。
type PolicyEvent struct {
	ID       int64 `json:"id"`
	SourceID int64 `json:"source_id"`
	TS       int64 `json:"ts"`
	OK       bool  `json:"ok"`
}

// ListPolicyEvents 返回策略变更事件，sourceID=0 表示全部。
func (s *Store) ListPolicyEvents(sourceID int64, limit int) ([]PolicyEvent, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q := `SELECT id, source_id, ts, ok FROM source_events WHERE kind=?`
	args := []any{SourceEventPolicyChange}
	if sourceID > 0 {
		q += ` AND source_id=?`
		args = append(args, sourceID)
	}
	q += ` ORDER BY ts DESC, id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PolicyEvent
	for rows.Next() {
		var e PolicyEvent
		if err := rows.Scan(&e.ID, &e.SourceID, &e.TS, &e.OK); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func parseExtraRealms(raw string) ([]string, error) {
	if raw == "" {
		return nil, nil
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, err
	}
	return out, nil
}
