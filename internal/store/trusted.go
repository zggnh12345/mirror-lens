package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
)

// TrustedRelay 是勾了「信任」的源：带 PAT 的私有请求只会发给这些地址，
// 多个之间并发竞速。白名单只存标记，地址本身仍由「源管理」维护。
//
// Pin* 是拨号时唯一允许使用的地址集合。它们来自首次解析（TOFU）或
// 管理员手填，之后不再随 DNS 变化，防止同一域名被重新解析到内网。
type TrustedRelay struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	URL            string `json:"url"`
	PinHost        string `json:"pin_host"`
	PinIPv4        string `json:"pin_ipv4"`
	PinIPv6        string `json:"pin_ipv6"`
	PinState       string `json:"pin_state"`
	PinAt          int64  `json:"pin_at"`
	PinConfirmedAt int64  `json:"pin_confirmed_at"`
	PinGraceUntil  int64  `json:"pin_grace_until"`
}

// ListTrustedRelays 返回当前生效的白名单：勾了信任、并且源本身是启用的。
func (s *Store) ListTrustedRelays() ([]TrustedRelay, error) {
	rows, err := s.db.Query(`SELECT id, name, base_url,
		pin_host, pin_ipv4, pin_ipv6, pin_state, pin_at, pin_confirmed_at, pin_grace_until
		FROM sources WHERE trusted = 1 AND enabled = 1 ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TrustedRelay, 0, 4)
	for rows.Next() {
		var t TrustedRelay
		if err := rows.Scan(&t.ID, &t.Name, &t.URL,
			&t.PinHost, &t.PinIPv4, &t.PinIPv6, &t.PinState,
			&t.PinAt, &t.PinConfirmedAt, &t.PinGraceUntil); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	// 只允许把可信流量发往当前可路由 Endpoint；历史空 pin_host 或 Host
	// 漂移都要求重新确认，绝不静默信任 base_url。必须在关闭 rows 后再查，
	// 否则 MaxOpenConns=1 会自锁。
	for i := range out {
		t := &out[i]
		origin, ok, rerr := s.SourceRouteOrigin(t.ID)
		if rerr != nil {
			return nil, rerr
		}
		if !ok {
			t.PinState = "source_not_routable"
			t.PinIPv4, t.PinIPv6 = "", ""
			t.URL = ""
			continue
		}
		t.URL = origin
		want := RelayHost(origin)
		if t.PinHost == "" || !strings.EqualFold(t.PinHost, want) {
			t.PinState = "needs_reconfirmation"
			t.PinIPv4, t.PinIPv6 = "", ""
			t.PinHost = want
		}
	}
	return out, nil
}

// RelayHost 从源的 base_url 取规范化主机（含端口），作为钉住记录的键。
func RelayHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.ToLower(u.Host)
}

// LegacyConfirmedEmptyPinRelay 是旧版遗留的「已确认但没记 Host」的信任源行。
type LegacyConfirmedEmptyPinRelay struct {
	ID      int64
	Name    string
	PinIPv4 string
	PinIPv6 string
}

// LegacyConfirmedEmptyPinRelays 列出需要自动迁移的遗留行：已信任、启用、
// pin_host 为空且状态仍为 confirmed。只读，不改变任何字段。
func (s *Store) LegacyConfirmedEmptyPinRelays() ([]LegacyConfirmedEmptyPinRelay, error) {
	rows, err := s.db.Query(`SELECT id, name, pin_ipv4, pin_ipv6
		FROM sources
		WHERE trusted = 1 AND enabled = 1 AND pin_host = '' AND pin_state = 'confirmed'
		ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LegacyConfirmedEmptyPinRelay
	for rows.Next() {
		var r LegacyConfirmedEmptyPinRelay
		if err := rows.Scan(&r.ID, &r.Name, &r.PinIPv4, &r.PinIPv6); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// BackfillRelayPinHost 只补写 legacy 空 pin_host，保留 confirmed 与旧 IP。
// 条件带上 pin_host=” 与 pin_state='confirmed'，并发变化时安全 no-op。
func (s *Store) BackfillRelayPinHost(id int64, host string) (bool, error) {
	res, err := s.db.Exec(`UPDATE sources SET pin_host=?
		WHERE id=? AND trusted=1 AND enabled=1 AND pin_host='' AND pin_state='confirmed'`,
		host, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// MigrateLegacyRelayPin 把 legacy 空 pin_host 行迁移到已重新解析的状态：
// 写 host/state/新 IP/迁移窗口，并清 pin_confirmed_at（仍需管理员确认）。
func (s *Store) MigrateLegacyRelayPin(id int64, host, state, ipv4, ipv6 string, graceUntil int64) (bool, error) {
	now := time.Now().Unix()
	res, err := s.db.Exec(`UPDATE sources SET pin_host=?, pin_state=?, pin_ipv4=?, pin_ipv6=?,
		pin_at=CASE WHEN pin_at=0 AND ?<>'' THEN ? ELSE pin_at END,
		pin_confirmed_at=0, pin_grace_until=?
		WHERE id=? AND trusted=1 AND enabled=1 AND pin_host='' AND pin_state='confirmed'`,
		host, state, strings.TrimSpace(ipv4), strings.TrimSpace(ipv6), state, now, graceUntil, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// UpdateRelayPin 由管理员显式写入钉住的 IP 集合，直接进入 confirmed。
// 传空串表示清掉该家族的钉住地址。
func (s *Store) UpdateRelayPin(id int64, ipv4, ipv6 string) (bool, error) {
	now := time.Now().Unix()
	res, err := s.db.Exec(`UPDATE sources SET
		pin_ipv4=?, pin_ipv6=?, pin_state='confirmed',
		pin_at=CASE WHEN pin_at=0 THEN ? ELSE pin_at END,
		pin_confirmed_at=?, pin_grace_until=0
		WHERE id=? AND trusted=1`, strings.TrimSpace(ipv4), strings.TrimSpace(ipv6), now, now, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// SetRelayPin 写入状态机结果。pending/confirmed/stale 才带 IP；
// unresolved 只带到期时间；expired 保留最后已知 IP 供排查。
func (s *Store) SetRelayPin(id int64, state, ipv4, ipv6 string, graceUntil int64) error {
	now := time.Now().Unix()
	_, err := s.db.Exec(`UPDATE sources SET
		pin_state=?, pin_ipv4=?, pin_ipv6=?,
		pin_at=CASE WHEN pin_at=0 AND ?<>'' THEN ? ELSE pin_at END,
		pin_grace_until=?
		WHERE id=?`, state, strings.TrimSpace(ipv4), strings.TrimSpace(ipv6),
		state, now, graceUntil, id)
	return err
}

// RelayPinIPs 把逗号分隔的钉住地址拆开，过滤掉非法值。
func RelayPinIPs(list string) []string {
	if strings.TrimSpace(list) == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(list, ",") {
		p = strings.TrimSpace(p)
		if p == "" || net.ParseIP(p) == nil {
			continue
		}
		out = append(out, p)
	}
	return out
}

func (s *Store) SourceRouteEndpointInfo(id int64) (endpointID, endpointGen int64, origin string, ok bool, err error) {
	err = s.db.QueryRow(`SELECT e.id,e.gen,e.origin FROM source_endpoints e
		WHERE e.node_id=? AND e.enabled=1 AND `+endpointUsable+`
		ORDER BY e.preferred DESC,e.id ASC LIMIT 1`, id).Scan(&endpointID, &endpointGen, &origin)
	if err == sql.ErrNoRows {
		return 0, 0, "", false, nil
	}
	if err != nil {
		return 0, 0, "", false, err
	}
	return endpointID, endpointGen, origin, true, nil
}

// ConfirmTrustedHost TP-05/06：显式确认当前路由来源 Host。
// 确认对象绑定 sourceID + EndpointID + EndpointGen + newHost；服务端在同一
// BEGIN IMMEDIATE 事务内重读当前路由来源，任何变化都 fail closed。旧 IP/
// pin_confirmed_at/pin_grace_until 与 pin_state 被原子清空，独立审计与更新
// 同事务落盘。不引入 Schema。
func (s *Store) ConfirmTrustedHost(id, expectEndpointID, expectEndpointGen int64, expectHost, actor, ip string) (bool, error) {
	ctx := context.Background()
	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	defer conn.ExecContext(ctx, "ROLLBACK")

	var endpointID, endpointGen int64
	var origin, curPin, pinState, pin4, pin6 string
	var confirmedAt int64
	var pinGraceUntil int64
	err = conn.QueryRowContext(ctx, `SELECT e.id,e.gen,e.origin,s.pin_host,s.pin_state,
			s.pin_ipv4,s.pin_ipv6,s.pin_confirmed_at,s.pin_grace_until
		FROM source_endpoints e JOIN sources s ON s.id=e.node_id
		WHERE e.node_id=? AND s.trusted=1 AND s.enabled=1 AND e.enabled=1 AND `+endpointUsable+`
		ORDER BY e.preferred DESC,e.id ASC LIMIT 1`, id).
		Scan(&endpointID, &endpointGen, &origin, &curPin, &pinState, &pin4, &pin6, &confirmedAt, &pinGraceUntil)
	if err == sql.ErrNoRows {
		detail := fmt.Sprintf("reason=not_routable_or_untrusted want_endpoint_id=%d want_host=%s", expectEndpointID, strings.TrimSpace(expectHost))
		if err := auditTxConn(ctx, conn, ip, actor, "trust_host_reconfirm_denied", fmt.Sprintf("%d", id), detail); err != nil {
			return false, err
		}
		if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
			return false, err
		}
		return false, nil
	}
	if err != nil {
		return false, err
	}
	want := RelayHost(origin)
	if endpointID != expectEndpointID || endpointGen != expectEndpointGen || !strings.EqualFold(strings.TrimSpace(expectHost), want) {
		// TP-01：拒绝也必须留独立审计，包含原因和实际/期望的 Endpoint 绑定。
		detail := fmt.Sprintf("reason=endpoint_or_host_mismatch got_endpoint_id=%d got_endpoint_gen=%d got_host=%s want_endpoint_id=%d want_endpoint_gen=%d want_host=%s",
			endpointID, endpointGen, want, expectEndpointID, expectEndpointGen, strings.TrimSpace(expectHost))
		if err := auditTxConn(ctx, conn, ip, actor, "trust_host_reconfirm_denied", fmt.Sprintf("%d", id), detail); err != nil {
			return false, err
		}
		if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
			return false, err
		}
		return false, nil
	}
	// 幂等：当前 Host 已确认且确实有 pin，不写库也不重复产生审计。
	if strings.EqualFold(curPin, want) && pinState == "confirmed" && confirmedAt != 0 && (pin4 != "" || pin6 != "") {
		return true, nil
	}
	res, err := conn.ExecContext(ctx, `UPDATE sources SET
		pin_host=?, pin_state='', pin_ipv4='', pin_ipv6='',
		pin_confirmed_at=0, pin_grace_until=0
		WHERE id=? AND trusted=1`, want, id)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil
	}
	detail := fmt.Sprintf("endpoint_id=%d endpoint_gen=%d from=%s to=%s", endpointID, endpointGen, curPin, want)
	if err := auditTxConn(ctx, conn, ip, actor, "trust_host_reconfirm", fmt.Sprintf("%d", id), detail); err != nil {
		return false, err
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return false, err
	}
	return true, nil
}

// SetSourceTrusted 勾选或取消某个源的信任标记。
// 勾选时顺手记下 base_url 的域名（pin_host），作为后续解析与钉 IP 的键。
func (s *Store) SetSourceTrusted(id int64, on bool) (bool, error) {
	if !on {
		_, err := s.db.Exec(`UPDATE sources SET trusted = 0 WHERE id = ?`, id)
		return err == nil, err
	}
	origin, ok, err := s.SourceRouteOrigin(id)
	if err != nil {
		return false, err
	}
	if !ok {
		// 没有可路由 Endpoint 就不允许开启信任：base_url 不是地址来源。
		return false, nil
	}
	ctx := context.Background()
	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		return false, err
	}
	defer conn.Close()
	defer conn.ExecContext(ctx, "ROLLBACK")
	var cur, state string
	var trusted int
	var confirmedAt int64
	var pin4, pin6 string
	var graceUntil int64
	err = conn.QueryRowContext(ctx, `SELECT pin_host, pin_state, pin_confirmed_at, pin_ipv4, pin_ipv6, pin_grace_until, trusted
		FROM sources WHERE id=?`, id).Scan(&cur, &state, &confirmedAt, &pin4, &pin6, &graceUntil, &trusted)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	want := RelayHost(origin)
	// 只有「已信任 + Host 未变 + pin 已确认」才是幂等调用，不清空已确认的 pin。
	// 仅凭 cur != "" 判断会让 pin_host 为空但旧 IP 仍 confirmed 的遗留行复用旧 IP。
	if trusted != 0 && strings.EqualFold(cur, want) && state == "confirmed" && confirmedAt != 0 {
		return true, nil
	}
	hasPin := cur != "" || state != "" || confirmedAt != 0 || pin4 != "" || pin6 != "" || graceUntil != 0
	var res sql.Result
	if hasPin {
		// 重新勾选（含同 Host、遗留空 pin_host）必须原子清空旧 IP 并重新确认，禁止复用旧 pin。
		res, err = conn.ExecContext(ctx, `UPDATE sources SET trusted=1, pin_host=?, pin_state='needs_reconfirmation',
			pin_ipv4='', pin_ipv6='', pin_confirmed_at=0, pin_grace_until=0 WHERE id=?`, want, id)
	} else {
		// 首次勾选：只记录 Host，状态由后续探测决定。
		res, err = conn.ExecContext(ctx, `UPDATE sources SET trusted=1, pin_host=? WHERE id=?`, want, id)
	}
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return false, err
	}
	return true, nil
}
