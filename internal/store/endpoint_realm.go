package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/endpoint"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// Endpoint 级 Realm 策略：唯一生产写入口（3.5.28 G0-REALM-P0-01）。
// 所有读写都在一个 BEGIN IMMEDIATE 事务内完成，只触碰目标 (endpoint_id,host) 行；
// 禁止 Node 级 fan-out，禁止借策略编辑复活 disabled Host。

// realmQueryRower 让归属校验同时接受 *sql.Conn 与 *sql.DB；只读路径无需单独占用连接。
type realmQueryRower interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// GetEndpointRealmPolicy 读取单条 Endpoint 级策略。
func (s *Store) GetEndpointRealmPolicy(nodeID, endpointID int64, rawHost string) (*RealmPolicy, error) {
	host, err := normalizePolicyHost(rawHost)
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	// 归属、Host 能力和策略来自同一只读事务快照。
	if _, _, err := endpointRealmTarget(ctx, tx, nodeID, endpointID); err != nil {
		return nil, err
	}
	if err := endpointRealmHostCaps(ctx, tx, nodeID, host); err != nil {
		return nil, err
	}
	var primary, extraJSON string
	var gen, updated int64
	err = tx.QueryRowContext(ctx, `SELECT primary_realm, extra_realms, policy_gen, updated_at
		FROM source_realm_policy WHERE endpoint_id=? AND host=?`, endpointID, host).
		Scan(&primary, &extraJSON, &gen, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, v2authErrPolicyMissing()
	}
	if err != nil {
		return nil, err
	}
	var extra []string
	if extraJSON != "" {
		if err := json.Unmarshal([]byte(extraJSON), &extra); err != nil {
			return nil, err
		}
	}
	return &RealmPolicy{SourceID: nodeID, Host: host, PrimaryRealm: primary, ExtraRealms: extra, PolicyGen: gen, UpdatedAt: updated}, nil
}

// PutEndpointRealmPolicy 创建或替换目标 Endpoint 的 (host) 策略。
// expectedGen<0 表示不做代次校验；createOnly 用于 PUT 语义（已存在返回冲突）。
func (s *Store) PutEndpointRealmPolicy(ctx context.Context, nodeID, endpointID int64, rawHost, primary string, extra []string, expectedGen int64, createOnly bool) (*RealmPolicy, error) {
	host, err := normalizePolicyHost(rawHost)
	if err != nil {
		return nil, err
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return nil, err
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()

	_, origin, err := endpointRealmTarget(ctx, conn, nodeID, endpointID)
	if err != nil {
		return nil, err
	}
	// 明文授权只来自目标 Endpoint 的持久化位，在同一事务内读取。
	var allowPlain int
	if err := conn.QueryRowContext(ctx, `SELECT allow_plain_http FROM source_endpoints WHERE id=?`, endpointID).Scan(&allowPlain); err != nil {
		return nil, err
	}
	if err := endpointRealmHostCaps(ctx, conn, nodeID, host); err != nil {
		return nil, err
	}
	epOrigin, perr := endpoint.ParseOrigin(origin)
	if perr != nil {
		return nil, perr
	}
	primary, extra, err = normalizePolicyRealms(primary, extra, epOrigin.Scheme() == endpoint.HTTP && allowPlain == 1, epOrigin)
	if err != nil {
		return nil, err
	}

	var oldGen int64
	gerr := conn.QueryRowContext(ctx, `SELECT policy_gen FROM source_realm_policy WHERE endpoint_id=? AND host=?`, endpointID, host).Scan(&oldGen)
	exists := gerr == nil
	if gerr != nil && !errors.Is(gerr, sql.ErrNoRows) {
		return nil, gerr
	}
	if createOnly && exists {
		return nil, ErrRealmPolicyExists
	}
	if expectedGen >= 0 {
		if exists && oldGen != expectedGen {
			return nil, ErrRealmPolicyGenConflict
		}
		if !exists && expectedGen != 0 {
			return nil, ErrRealmPolicyGenConflict
		}
	}

	extraJSON, _ := json.Marshal(extra)
	now := time.Now().Unix()
	if _, err := conn.ExecContext(ctx, `INSERT INTO source_realm_policy
(endpoint_id, host, primary_realm, extra_realms, policy_gen, updated_at)
VALUES(?,?,?,?,1,?)
ON CONFLICT(endpoint_id, host) DO UPDATE SET
  primary_realm=excluded.primary_realm,
  extra_realms=excluded.extra_realms,
  policy_gen=source_realm_policy.policy_gen+1,
  updated_at=excluded.updated_at`,
		endpointID, host, primary, string(extraJSON), now); err != nil {
		return nil, err
	}
	if err := realmPolicySideEffects(ctx, conn, nodeID, host); err != nil {
		return nil, err
	}
	if err := recordPolicyChangeConn(ctx, conn, nodeID); err != nil {
		return nil, err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return nil, err
	}
	committed = true

	var gen int64
	if err := conn.QueryRowContext(ctx, `SELECT policy_gen FROM source_realm_policy WHERE endpoint_id=? AND host=?`, endpointID, host).Scan(&gen); err != nil {
		return nil, err
	}
	return &RealmPolicy{SourceID: nodeID, Host: host, PrimaryRealm: primary, ExtraRealms: extra, PolicyGen: gen, UpdatedAt: now}, nil
}

// DeleteEndpointRealmPolicy 只删除目标 Endpoint 的 (host) 策略行。
func (s *Store) DeleteEndpointRealmPolicy(ctx context.Context, nodeID, endpointID int64, rawHost string) error {
	return s.DeleteEndpointRealmPolicyAtGen(ctx, nodeID, endpointID, rawHost, -1)
}

// DeleteEndpointRealmPolicyAtGen 在同一写事务内校验可选代次；负值表示未提供。
func (s *Store) DeleteEndpointRealmPolicyAtGen(ctx context.Context, nodeID, endpointID int64, rawHost string, expectedGen int64) error {
	host, err := normalizePolicyHost(rawHost)
	if err != nil {
		return err
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()
	if _, _, err := endpointRealmTarget(ctx, conn, nodeID, endpointID); err != nil {
		return err
	}
	if err := endpointRealmHostCaps(ctx, conn, nodeID, host); err != nil {
		return err
	}
	var currentGen int64
	if err := conn.QueryRowContext(ctx, `SELECT policy_gen FROM source_realm_policy WHERE endpoint_id=? AND host=?`, endpointID, host).Scan(&currentGen); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return v2authErrPolicyMissing()
		}
		return err
	}
	if expectedGen >= 0 && currentGen != expectedGen {
		return ErrRealmPolicyGenConflict
	}
	res, err := conn.ExecContext(ctx, `DELETE FROM source_realm_policy WHERE endpoint_id=? AND host=?`, endpointID, host)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return v2authErrPolicyMissing()
	}
	if err := realmPolicySideEffects(ctx, conn, nodeID, host); err != nil {
		return err
	}
	if err := recordPolicyChangeConn(ctx, conn, nodeID); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return err
	}
	committed = true
	return nil
}

func endpointRealmHostCaps(ctx context.Context, q realmQueryRower, nodeID int64, host string) error {
	var one int
	err := q.QueryRowContext(ctx, `SELECT 1 FROM source_host_caps WHERE source_id=? AND host=?`, nodeID, host).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrHostCapsNotFound
	}
	return err
}

func endpointRealmTarget(ctx context.Context, q realmQueryRower, nodeID, endpointID int64) (scheme, origin string, err error) {
	var retired int
	if err := q.QueryRowContext(ctx, `SELECT retired FROM sources WHERE id=?`, nodeID).Scan(&retired); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", "", ErrSourceNotFound
		}
		return "", "", err
	}
	if retired != 0 {
		return "", "", ErrSourceNotFound
	}
	var node int64
	err = q.QueryRowContext(ctx, `SELECT node_id, scheme, origin FROM source_endpoints WHERE id=?`, endpointID).
		Scan(&node, &scheme, &origin)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrEndpointNotFound
	}
	if err != nil {
		return "", "", err
	}
	if node != nodeID {
		return "", "", ErrEndpointNotFound
	}
	if strings.Contains(origin, "#retired-") {
		return "", "", ErrRealmEndpointRetired
	}
	return scheme, origin, nil
}

func realmPolicySideEffects(ctx context.Context, conn *sql.Conn, nodeID int64, host string) error {
	now := time.Now().Unix()
	if _, err := conn.ExecContext(ctx, `UPDATE source_host_caps
		SET effective_status=?, registry_path_mode=''
		WHERE source_id=? AND host=?`, HostStatusUnknown, nodeID, host); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, `DELETE FROM source_health_scope
		WHERE source_id=? AND family='registry' AND scope=?`, nodeID, host); err != nil {
		return err
	}
	if host == "docker.io" || host == "ghcr.io" {
		fam := "docker"
		if host == "ghcr.io" {
			fam = "ghcr"
		}
		if _, err := conn.ExecContext(ctx, `DELETE FROM source_health WHERE source_id=? AND family=?`, nodeID, fam); err != nil {
			return err
		}
	}
	_, err := conn.ExecContext(ctx, `UPDATE registry_host_recovery
		SET state='initial', next_probe_at=?, rec_failures=0, retry_failures=0, last_error='', updated_at=?
		WHERE source_id=? AND family='registry' AND scope=?`, now, now, nodeID, host)
	return err
}

func v2authErrPolicyMissing() error { return fmt.Errorf("%w", v2auth.ErrPolicyMissing) }
