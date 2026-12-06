package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

// ErrEndpointRetireAllConfirm 表示提交了空集合但没有显式确认「退役全部」。
var ErrEndpointRetireAllConfirm = errors.New("endpoint_retire_all_confirmation_required")

// ErrEndpointIdentityChange 表示同一 Endpoint ID 的 Origin 被修改；地址变更
// 必须新建 Endpoint 并退役旧行。
var ErrEndpointIdentityChange = errors.New("endpoint_identity_change_requires_new_id")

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
type EndpointUpdate struct {
	ID            int64  `json:"id"`
	URL           string `json:"url"`
	TLSServerName string `json:"tls_server_name"`
}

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
func (s *Store) BatchUpdateEndpoints(nodeID int64, items []EndpointUpdate, confirmRetireAll bool) ([]Endpoint, error) {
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

	// 快照当前活跃集合与策略来源。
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

	type realmSeed struct{ primary, extra string }
	seeds := map[string]realmSeed{}
	prows, err := conn.QueryContext(ctx, `SELECT p.host,p.primary_realm,p.extra_realms
		FROM source_realm_policy p JOIN source_endpoints e ON e.id=p.endpoint_id
		WHERE e.node_id=? AND e.enabled=1 AND instr(e.origin,'#retired-')=0
		ORDER BY e.preferred DESC,e.id`, nodeID)
	if err != nil {
		return nil, err
	}
	for prows.Next() {
		var h string
		var sd realmSeed
		if err := prows.Scan(&h, &sd.primary, &sd.extra); err != nil {
			prows.Close()
			return nil, err
		}
		if _, ok := seeds[h]; !ok {
			seeds[h] = sd
		}
	}
	if err := prows.Err(); err != nil {
		prows.Close()
		return nil, err
	}
	prows.Close()

	keep := map[int64]bool{}
	origins := map[string]bool{}
	type plannedNew struct {
		scheme, kind, host, origin string
		port                       int
		sni                        string
	}
	var news []plannedNew
	for _, it := range items {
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
		if it.ID == 0 {
			news = append(news, plannedNew{scheme, kind, host, origin, port, sni})
			continue
		}
		cur, ok := active[it.ID]
		if !ok {
			return nil, ErrEndpointNotFound
		}
		if !sameOrigin(cur.origin, origin) {
			return nil, fmt.Errorf("%w: id=%d", ErrEndpointIdentityChange, it.ID)
		}
		keep[it.ID] = true
		// 保留行允许更新 SNI（同一身份），但不改 Origin/enabled/preferred。
		if sni != cur.sni {
			if _, err := conn.ExecContext(ctx, `UPDATE source_endpoints SET tls_server_name=?,gen=gen+1,updated_at=? WHERE id=?`,
				sni, time.Now().Unix(), it.ID); err != nil {
				return nil, err
			}
		}
	}
	if len(keep)+len(news) > MaxEndpointsPerNode {
		return nil, ErrEndpointQuota
	}
	now := time.Now().Unix()
	for id := range active {
		if keep[id] {
			continue
		}
		if _, err := conn.ExecContext(ctx, `UPDATE source_endpoints SET enabled=0,preferred=0,gen=gen+1,
			origin=origin||'#retired-'||gen,updated_at=? WHERE id=?`, now, id); err != nil {
			return nil, err
		}
	}
	inserted := make([]int64, 0, len(news))
	for i, n := range news {
		pref := 0
		if i == 0 && !hasActivePreferred(active, keep) {
			pref = 1
		}
		res, err := conn.ExecContext(ctx, `INSERT INTO source_endpoints
			(node_id,scheme,address_kind,canonical_host,effective_port,origin,enabled,preferred,tls_server_name,gen,created_at,updated_at)
			VALUES (?,?,?,?,?,?,1,?,?,1,?,?)`,
			nodeID, n.scheme, n.kind, n.host, n.port, n.origin, pref, n.sni, now, now)
		if err != nil {
			return nil, err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return nil, err
		}
		inserted = append(inserted, id)
		for h, sd := range seeds {
			if _, err := conn.ExecContext(ctx, `INSERT INTO source_realm_policy
				(endpoint_id,host,primary_realm,extra_realms,policy_gen,updated_at)
				VALUES (?,?,?,?,1,?) ON CONFLICT(endpoint_id,host) DO NOTHING`,
				id, h, sd.primary, sd.extra, now); err != nil {
				return nil, err
			}
		}
	}
	if err := recomputeBaseURLConn(ctx, conn, nodeID, now); err != nil {
		return nil, err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return nil, err
	}
	conn.Close()
	s.invalidateMultiEndpointCache()
	return s.ListEndpoints(nodeID)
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
