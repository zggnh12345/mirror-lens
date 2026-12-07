package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// EndpointProbeCommit 是一次 Endpoint 级探测结果的写回输入。
// EndpointID+Gen 构成票据身份：事务内校验二者与当前行一致才允许写入，
// 退役/修改/删除都会 bump gen 或置 enabled=0，从而拒绝旧票据迟到写。
type EndpointProbeCommit struct {
	NodeID     int64
	EndpointID int64
	Gen        int64
	// OK=true 表示本次探测成功；false 表示失败（fails+1）。
	OK     bool
	At     int64
	Kind   string // checks.kind，空则 "registry"
	Digest string // 可选内容摘要，仅在 OK 且已校验时写
	// TLS/DNS/延迟诊断字段，写 checks 行。
	LatencyMS int64
	TLSOK     bool
	CertDays  int
	HTTPCode  int
	ErrorText string
}

// EndpointProbeCommitResult 是写回结果。
type EndpointProbeCommitResult int

const (
	// EndpointProbeCommitted 已写入。
	EndpointProbeCommitted EndpointProbeCommitResult = iota
	// EndpointProbeStaleGen：票据 gen 与当前行不符（退役/修改/删除后）。
	EndpointProbeStaleGen
	// EndpointProbeUnavailable：Endpoint 不存在或已禁用。
	EndpointProbeUnavailable
)

func (r EndpointProbeCommitResult) String() string {
	switch r {
	case EndpointProbeCommitted:
		return "committed"
	case EndpointProbeStaleGen:
		return "stale_gen"
	case EndpointProbeUnavailable:
		return "unavailable"
	default:
		return "unknown"
	}
}

// DueEndpointProbe 是一条到期的 Endpoint 级探测作业输入。
type DueEndpointProbe struct {
	SourceID      int64
	EndpointID    int64
	Gen           int64
	Origin        string
	Scheme        string
	Host          string
	Port          int
	TLSServerName string
}

// ListDueEndpointProbes 列出到期的 Endpoint 探测作业。
// 到期判据与 Host 级一致：无 health_scope 行，或最新行的 next 已到期
// （这里用 source_health_scope.last_at + 恢复退避的简化口径由调用方 now 控制；
// 真正 next_probe_at 由 registry_host_recovery 的 endpoint scope 承担，
// 本阶段先以「有 Endpoint 且未禁用」为入口，由 probe 结果写回驱动状态）。
func (s *Store) ListDueEndpointProbes(now int64) ([]DueEndpointProbe, error) {
	rows, err := s.db.Query(`
SELECT e.node_id, e.id, e.gen, e.origin, e.scheme, e.canonical_host, e.effective_port, e.tls_server_name
FROM source_endpoints e
JOIN sources s ON s.id=e.node_id
WHERE s.status<>'archived' AND s.enabled=1 AND e.enabled=1
  AND NOT EXISTS (SELECT 1 FROM source_health_scope h
                  WHERE h.source_id=e.node_id AND h.endpoint_id=e.id AND h.gen=e.gen
                    AND h.fails=0 AND h.ok_at>0 AND h.last_at >= ? - 86400)
ORDER BY e.node_id, e.id`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DueEndpointProbe
	for rows.Next() {
		var x DueEndpointProbe
		if err := rows.Scan(&x.SourceID, &x.EndpointID, &x.Gen, &x.Origin, &x.Scheme, &x.Host, &x.Port, &x.TLSServerName); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// CommitEndpointProbe 是 Endpoint 探测结果写回的唯一入口。
//
// 一个 BEGIN IMMEDIATE 事务内完成：
//  1. Endpoint 归属校验（node_id 匹配）与 enabled 校验；
//  2. (id, gen) CAS——gen 不等即拒绝，保留行审计；
//  3. 写 source_health_scope（带 endpoint_id）与 checks（带 endpoint_id）；
//  4. 任一失败整体回滚，无部分副作用。
//
// 这关闭 T43（gen 失效拒绝）、T45（删除后迟到拒绝）、T47（修改后旧 Origin 拒绝）
// 与 T96（checks.endpoint_id 归属可区分）。
func (s *Store) CommitEndpointProbe(p EndpointProbeCommit) (EndpointProbeCommitResult, error) {
	if p.EndpointID <= 0 || p.Gen <= 0 {
		return EndpointProbeUnavailable, errors.New("endpoint_id/gen 必须为正")
	}
	kind := p.Kind
	if kind == "" {
		kind = "registry"
	}
	ctx := context.Background()
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return EndpointProbeUnavailable, err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return EndpointProbeUnavailable, err
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(ctx, "ROLLBACK")
		}
	}()

	res, err := commitEndpointProbeTx(ctx, conn, p, kind)
	if err != nil {
		return res, err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return EndpointProbeUnavailable, err
	}
	committed = true
	return res, nil
}

func commitEndpointProbeTx(ctx context.Context, conn *sql.Conn, p EndpointProbeCommit, kind string) (EndpointProbeCommitResult, error) {
	// 1+2. Endpoint 身份与代次 CAS。
	var nodeID, gen int64
	var enabled int
	err := conn.QueryRowContext(ctx,
		`SELECT node_id, gen, enabled FROM source_endpoints WHERE id=?`, p.EndpointID).
		Scan(&nodeID, &gen, &enabled)
	if errors.Is(err, sql.ErrNoRows) {
		// 物理删除（D1 硬禁，但越权时防御）：无行即拒绝。
		return EndpointProbeUnavailable, nil
	}
	if err != nil {
		return EndpointProbeUnavailable, err
	}
	if nodeID != p.NodeID || enabled == 0 {
		return EndpointProbeUnavailable, nil
	}
	if gen != p.Gen {
		return EndpointProbeStaleGen, nil
	}

	// 3a. source_health_scope：按 (source_id, family, scope, gen) 归属，
	// scope 用 endpoint_id 字符串，endpoint_id 列显式写入，供按 Endpoint 查询。
	scope := fmt.Sprintf("endpoint:%d", p.EndpointID)
	if p.OK {
		if _, err := conn.ExecContext(ctx,
			`INSERT INTO source_health_scope(source_id, endpoint_id, family, scope, gen, fails, ok_at, last_at)
			 VALUES(?,?,?,?,?,0,?,?)
			 ON CONFLICT(source_id, endpoint_id, family, scope, gen)
			 DO UPDATE SET fails=0, ok_at=excluded.ok_at, last_at=excluded.last_at`,
			p.NodeID, p.EndpointID, kind, scope, p.Gen, p.At, p.At); err != nil {
			return EndpointProbeUnavailable, err
		}
	} else {
		if _, err := conn.ExecContext(ctx,
			`INSERT INTO source_health_scope(source_id, endpoint_id, family, scope, gen, fails, last_at)
			 VALUES(?,?,?,?,?,1,?)
			 ON CONFLICT(source_id, endpoint_id, family, scope, gen)
			 DO UPDATE SET fails=fails+1, last_at=excluded.last_at`,
			p.NodeID, p.EndpointID, kind, scope, p.Gen, p.At); err != nil {
			return EndpointProbeUnavailable, err
		}
	}

	// 3b. checks 行带 endpoint_id，使两个 Endpoint 的探测历史可区分（T96）。
	if _, err := conn.ExecContext(ctx,
		`INSERT INTO checks(source_id, endpoint_id, kind, ts, tier, ok, digest, tls_ok, cert_days, http_code, error, latency_ms)
		 VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		p.NodeID, p.EndpointID, kind, p.At, 0, boolToInt(p.OK), p.Digest,
		boolToInt(p.TLSOK), p.CertDays, p.HTTPCode, clipProbeNote(p.ErrorText), p.LatencyMS); err != nil {
		return EndpointProbeUnavailable, err
	}
	return EndpointProbeCommitted, nil
}
