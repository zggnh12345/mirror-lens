package store

import (
	"context"
	"database/sql"
)

type endpointHealthQuerier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// endpointHealthSnapshot 是一个 Endpoint 当前代次的最新运行期事实。
type endpointHealthSnapshot struct {
	endpointID int64
	enabled    bool
	fails      int
	okAt       int64
	lastAt     int64
	hasCheck   bool
	checkOK    bool
	checkTS    int64
	latencyMS  int64
	tlsOK      bool
	certDays   int
	httpCode   int
	errorText  string
}

// classifyEndpointHealth 把「最近一次健康窗口 + 最近一次探测」归到五态：
// ok / degraded / error / unknown / disabled。这里不把单次失败夸大成
// 连续失败，也不把缺少观测当成成功（T86）。
func classifyEndpointHealth(x endpointHealthSnapshot) string {
	if !x.enabled {
		return "disabled"
	}
	if x.fails >= HealthFails || (x.hasCheck && !x.tlsOK) {
		return "error"
	}
	if x.fails > 0 {
		return "degraded"
	}
	if x.okAt > 0 {
		return "ok"
	}
	if x.hasCheck {
		if x.checkOK {
			return "ok"
		}
		return "degraded"
	}
	return "unknown"
}

func (s *Store) loadEndpointHealth(nodeID int64) (map[int64]endpointHealthSnapshot, error) {
	return loadEndpointHealthQ(context.Background(), s.db, nodeID)
}

func loadEndpointHealthQ(ctx context.Context, q endpointHealthQuerier, nodeID int64) (map[int64]endpointHealthSnapshot, error) {
	rows, err := q.QueryContext(ctx, `
SELECT e.id, e.enabled,
       COALESCE((SELECT h.fails FROM source_health_scope h
                 WHERE h.source_id=e.node_id AND h.endpoint_id=e.id
                   AND h.family='registry' AND h.gen=e.gen
                 ORDER BY h.last_at DESC LIMIT 1), -1),
       COALESCE((SELECT h.ok_at FROM source_health_scope h
                 WHERE h.source_id=e.node_id AND h.endpoint_id=e.id
                   AND h.family='registry' AND h.gen=e.gen
                 ORDER BY h.last_at DESC LIMIT 1), 0),
       COALESCE((SELECT h.last_at FROM source_health_scope h
                 WHERE h.source_id=e.node_id AND h.endpoint_id=e.id
                   AND h.family='registry' AND h.gen=e.gen
                 ORDER BY h.last_at DESC LIMIT 1), 0),
       COALESCE(c.ts, 0), COALESCE(c.ok, 0), COALESCE(c.latency_ms, 0),
       COALESCE(c.tls_ok, 1), COALESCE(c.cert_days, 0), COALESCE(c.http_code, 0),
       COALESCE(c.error, ''), c.id IS NOT NULL
FROM source_endpoints e
LEFT JOIN checks c ON c.id=(
  SELECT id FROM checks
  WHERE source_id=e.node_id AND endpoint_id=e.id
  ORDER BY ts DESC, id DESC LIMIT 1)
WHERE e.node_id=?
ORDER BY e.id`, nodeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[int64]endpointHealthSnapshot{}
	for rows.Next() {
		var x endpointHealthSnapshot
		var enabled, checkOK, tlsOK, hasCheck int
		if err := rows.Scan(&x.endpointID, &enabled, &x.fails, &x.okAt, &x.lastAt,
			&x.checkTS, &checkOK, &x.latencyMS, &tlsOK, &x.certDays, &x.httpCode,
			&x.errorText, &hasCheck); err != nil {
			return nil, err
		}
		x.enabled = enabled != 0
		x.checkOK = checkOK != 0
		x.tlsOK = tlsOK != 0
		x.hasCheck = hasCheck != 0
		out[x.endpointID] = x
	}
	return out, rows.Err()
}

// attachEndpointHealth 给 ListEndpoints 的返回值补上派生诊断字段。
func (s *Store) attachEndpointHealth(nodeID int64, eps []Endpoint) error {
	health, err := s.loadEndpointHealth(nodeID)
	if err != nil {
		return err
	}
	attachEndpointHealthSnapshots(eps, health)
	return nil
}

func attachEndpointHealthSnapshots(eps []Endpoint, health map[int64]endpointHealthSnapshot) {
	for i := range eps {
		h, ok := health[eps[i].ID]
		if !ok {
			eps[i].Health = "unknown"
			continue
		}
		eps[i].Health = classifyEndpointHealth(h)
		if h.checkTS > h.lastAt {
			eps[i].LastProbeAt = h.checkTS
		} else {
			eps[i].LastProbeAt = h.lastAt
		}
		if h.fails > 0 {
			eps[i].Fails = h.fails
		}
		eps[i].LatencyMS = h.latencyMS
		eps[i].TLSOK = h.tlsOK
		eps[i].CertDays = h.certDays
		eps[i].HTTPCode = h.httpCode
		eps[i].ErrorText = h.errorText
		if eps[i].ErrorText == "" {
			switch eps[i].Health {
			case "error":
				if !h.tlsOK {
					eps[i].ErrorText = "TLS 证书校验失败"
				} else {
					eps[i].ErrorText = "连续探测失败"
				}
			case "degraded":
				eps[i].ErrorText = "最近探测失败"
			}
		}
	}
}

// endpointAggregateFromSnapshots 实现 Node 五态真值表（T87/T112）：
//   - disabled：Node 停用，或至少有一个 endpoint 且全部停用/退役；
//   - unknown：没有 enabled endpoint，或没有任何可用/失败证据；
//   - abnormal：全部 enabled endpoint 都失败；
//   - available：全部 enabled endpoint 都 ok；
//   - partial：至少一个可用，但不是全部 ok。
func endpointAggregateFromSnapshots(nodeEnabled bool, snaps []endpointHealthSnapshot) string {
	if !nodeEnabled {
		return "disabled"
	}
	if len(snaps) == 0 {
		return "unknown"
	}
	enabled, okN, usable, failed := 0, 0, 0, 0
	for _, x := range snaps {
		if !x.enabled {
			continue
		}
		enabled++
		switch classifyEndpointHealth(x) {
		case "ok":
			okN++
			usable++
		case "degraded":
			usable++
		case "error":
			failed++
		}
	}
	if enabled == 0 {
		return "disabled"
	}
	if usable == 0 {
		if failed == enabled {
			return "abnormal"
		}
		return "unknown"
	}
	if usable == enabled && okN == enabled {
		return "available"
	}
	return "partial"
}

func (s *Store) queryEndpointAggregates(where string, args ...interface{}) (map[int64]string, error) {
	q := `SELECT s.id, s.enabled, e.id, COALESCE(e.enabled,0),
       COALESCE((SELECT h.fails FROM source_health_scope h
                 WHERE h.source_id=s.id AND h.endpoint_id=e.id
                   AND h.family='registry' AND h.gen=e.gen
                 ORDER BY h.last_at DESC LIMIT 1), -1),
       COALESCE((SELECT h.ok_at FROM source_health_scope h
                 WHERE h.source_id=s.id AND h.endpoint_id=e.id
                   AND h.family='registry' AND h.gen=e.gen
                 ORDER BY h.last_at DESC LIMIT 1), 0),
       COALESCE((SELECT h.last_at FROM source_health_scope h
                 WHERE h.source_id=s.id AND h.endpoint_id=e.id
                   AND h.family='registry' AND h.gen=e.gen
                 ORDER BY h.last_at DESC LIMIT 1), 0),
       COALESCE(c.ts, 0), COALESCE(c.ok, 0), COALESCE(c.latency_ms, 0),
       COALESCE(c.tls_ok, 1), COALESCE(c.cert_days, 0), COALESCE(c.http_code, 0),
       COALESCE(c.error, ''), c.id IS NOT NULL
FROM sources s
LEFT JOIN source_endpoints e ON e.node_id=s.id
LEFT JOIN checks c ON c.id=(
  SELECT id FROM checks
  WHERE source_id=s.id AND endpoint_id=e.id
  ORDER BY ts DESC, id DESC LIMIT 1)
WHERE s.retired=0` + where + `
ORDER BY s.id, e.id`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byNode := map[int64][]endpointHealthSnapshot{}
	nodeEnabled := map[int64]bool{}
	for rows.Next() {
		var nodeID, enabled int64
		var epID sql.NullInt64
		var eEnabled, checkOK, tlsOK, hasCheck int
		var x endpointHealthSnapshot
		if err := rows.Scan(&nodeID, &enabled, &epID, &eEnabled, &x.fails, &x.okAt, &x.lastAt,
			&x.checkTS, &checkOK, &x.latencyMS, &tlsOK, &x.certDays, &x.httpCode,
			&x.errorText, &hasCheck); err != nil {
			return nil, err
		}
		nodeEnabled[nodeID] = enabled != 0
		if !epID.Valid {
			continue
		}
		x.endpointID = epID.Int64
		x.enabled = eEnabled != 0
		x.checkOK = checkOK != 0
		x.tlsOK = tlsOK != 0
		x.hasCheck = hasCheck != 0
		byNode[nodeID] = append(byNode[nodeID], x)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make(map[int64]string, len(nodeEnabled))
	for id, on := range nodeEnabled {
		out[id] = endpointAggregateFromSnapshots(on, byNode[id])
	}
	return out, nil
}

// attachEndpointAggregates 给 /api/sources 列表里的每个 Source 填聚合状态。
func (s *Store) attachEndpointAggregates(list []Source) error {
	if len(list) == 0 {
		return nil
	}
	aggs, err := s.queryEndpointAggregates("")
	if err != nil {
		return err
	}
	for i := range list {
		list[i].EndpointAggregate = aggs[list[i].ID]
	}
	return nil
}

// NodeAggregate 返回单个 Node 的 Endpoint 聚合状态。
func (s *Store) NodeAggregate(nodeID int64) (string, error) {
	aggs, err := s.queryEndpointAggregates(" AND s.id=?", nodeID)
	if err != nil {
		return "", err
	}
	if v, ok := aggs[nodeID]; ok {
		return v, nil
	}
	return "unknown", nil
}

// EndpointDiagnostic 返回单个 Endpoint 的独立诊断（T86）。
func (s *Store) EndpointDiagnostic(nodeID, endpointID int64) (*Endpoint, error) {
	eps, err := s.ListEndpoints(nodeID)
	if err != nil {
		return nil, err
	}
	for i := range eps {
		if eps[i].ID == endpointID {
			return &eps[i], nil
		}
	}
	return nil, ErrEndpointNotFound
}
