package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

func makeLegacyEmptyPin(t *testing.T, st *store.Store, id int64, ipv4, ipv6 string) {
	t.Helper()
	if err := st.SetRelayPin(id, "confirmed", ipv4, ipv6, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`UPDATE sources SET pin_host='', pin_confirmed_at=123 WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
}

func readPinRow(t *testing.T, st *store.Store, id int64) (host, state, v4, v6 string, confirmedAt, grace int64) {
	t.Helper()
	if err := st.DB().QueryRow(`SELECT pin_host, pin_state, pin_ipv4, pin_ipv6, pin_confirmed_at, pin_grace_until FROM sources WHERE id=?`, id).
		Scan(&host, &state, &v4, &v6, &confirmedAt, &grace); err != nil {
		t.Fatal(err)
	}
	return
}

// 遗留空 pin_host + confirmed：旧 IP 严格公网且当前解析仍命中 → 只补 host，
// 保留 confirmed 与旧 IP/确认时间。
func TestLegacyEmptyPinHostMigratesWhenIPVerified(t *testing.T) {
	st, _ := newTestServer(t)
	stubLookup(t, []string{"1.1.1.1", "8.8.8.8"}, nil)
	s, _ := newPinServer(t, st)
	id := addRelay(t, st, "https://relay.example")
	makeLegacyEmptyPin(t, st, id, "1.1.1.1", "")

	if err := s.syncTrusted(); err != nil {
		t.Fatal(err)
	}
	host, state, v4, v6, confirmedAt, _ := readPinRow(t, st, id)
	if host != "relay.example:443" || state != "confirmed" || v4 != "1.1.1.1" || v6 != "" {
		t.Fatalf("迁移结果不符: host=%q state=%q v4=%q v6=%q", host, state, v4, v6)
	}
	if confirmedAt != 123 {
		t.Fatalf("verified 迁移不得改动 pin_confirmed_at，实际 %d", confirmedAt)
	}
}

// 旧 IP 与当前解析不一致：不沿用旧 IP，清空旧值并按新解析转 pending。
func TestLegacyEmptyPinHostMigrationFailsClosedOnMismatch(t *testing.T) {
	st, _ := newTestServer(t)
	stubLookup(t, []string{"8.8.8.8"}, nil)
	s, _ := newPinServer(t, st)
	id := addRelay(t, st, "https://relay.example")
	makeLegacyEmptyPin(t, st, id, "1.1.1.1", "")

	if err := s.syncTrusted(); err != nil {
		t.Fatal(err)
	}
	host, state, v4, v6, confirmedAt, _ := readPinRow(t, st, id)
	if host != "relay.example:443" || state != "pending" || v4 != "8.8.8.8" || v6 != "" {
		t.Fatalf("不一致时应清空旧 IP 转 pending: host=%q state=%q v4=%q v6=%q", host, state, v4, v6)
	}
	if confirmedAt != 0 {
		t.Fatalf("pending 必须清 pin_confirmed_at，实际 %d", confirmedAt)
	}
}

// 旧 IP 校验失败且解析失败：补 host 后进入 unresolved 迁移窗口（不静默放行旧 IP）。
func TestLegacyEmptyPinHostMigrationEntersGraceWindowOnResolveFailure(t *testing.T) {
	st, _ := newTestServer(t)
	stubLookup(t, nil, errors.New("dns down"))
	s, _ := newPinServer(t, st)
	id := addRelay(t, st, "https://relay.example")
	makeLegacyEmptyPin(t, st, id, "10.0.0.5", "") // 非公网旧 IP

	if err := s.syncTrusted(); err != nil {
		t.Fatal(err)
	}
	host, state, v4, v6, confirmedAt, grace := readPinRow(t, st, id)
	if host != "relay.example:443" || state != "unresolved" || v4 != "" || v6 != "" {
		t.Fatalf("解析失败应进入 unresolved 且不保留旧 IP: host=%q state=%q v4=%q v6=%q", host, state, v4, v6)
	}
	if confirmedAt != 0 || grace <= time.Now().Unix() {
		t.Fatalf("迁移窗口/确认时间不符: confirmedAt=%d grace=%d", confirmedAt, grace)
	}
}

// confirmed pin 的 DNS 漂移巡检只告警，不改 pin/IP/状态、不阻断拨号。
func TestConfirmedPinNotAutoReparsedOnDNSDrift(t *testing.T) {
	st, _ := newTestServer(t)
	stubLookup(t, []string{"8.8.8.8"}, nil)
	s, _ := newPinServer(t, st)
	id := addRelay(t, st, "https://relay.example")
	if err := st.SetRelayPin(id, "confirmed", "1.1.1.1", "", 0); err != nil {
		t.Fatal(err)
	}
	// addRelay 首次勾选会把 pin_host 设为 origin host；确保是 relay.example。
	host0, state0, v40, _, _, _ := readPinRow(t, st, id)
	if host0 != "relay.example:443" || state0 != "confirmed" || v40 != "1.1.1.1" {
		t.Fatalf("前置状态不符: host=%q state=%q v4=%q", host0, state0, v40)
	}
	s.checkConfirmedPinDriftOnce()
	host, state, v4, v6, _, _ := readPinRow(t, st, id)
	if host != "relay.example:443" || state != "confirmed" || v4 != "1.1.1.1" || v6 != "" {
		t.Fatalf("漂移巡检不得改 pin/状态: host=%q state=%q v4=%q v6=%q", host, state, v4, v6)
	}
	if s.pinDriftDetail(id) == "" {
		t.Fatal("漂移应记录告警详情供面板展示")
	}
	// 解析恢复一致后告警清除。
	stubLookup(t, []string{"1.1.1.1"}, nil)
	s.checkConfirmedPinDriftOnce()
	if s.pinDriftDetail(id) != "" {
		t.Fatalf("一致后应清除漂移告警: %s", s.pinDriftDetail(id))
	}
}

// 信任中转暂停必须在 /api/trusted 的 alerts 与总览/设置页面上可见。
func TestRelayPausedVisibleInOverviewAPI(t *testing.T) {
	st, h := newTestServer(t)
	ck := setupPanel(t, h)
	id := addRelay(t, st, "https://relay.example")
	if err := st.SetRelayPin(id, "unresolved", "", "", time.Now().Add(-time.Minute).Unix()); err != nil {
		t.Fatal(err)
	}
	rec := get(h, "/api/trusted", nil, ck)
	if rec.Code != 200 {
		t.Fatalf("状态码 %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Alerts []struct {
			ID     int64  `json:"id"`
			Name   string `json:"name"`
			Reason string `json:"reason"`
		} `json:"alerts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Alerts) != 1 || out.Alerts[0].ID != id || out.Alerts[0].Reason == "" {
		t.Fatalf("alerts 应包含暂停的信任中转: %+v", out.Alerts)
	}
	page := get(h, "/", nil, ck)
	if page.Code != 200 || !containsAll(page.Body.String(), "id=\"relayAlert\"", "loadRelayAlerts", "信任中转已暂停") {
		t.Fatalf("总览页缺少信任中转告警位: code=%d", page.Code)
	}
	setrec := get(h, "/settings", nil, ck)
	if setrec.Code != 200 || !containsAll(setrec.Body.String(), "id=\"trAlert\"") {
		t.Fatalf("设置页缺少信任中转告警位: code=%d", setrec.Code)
	}
}

func containsAll(s string, subs ...string) bool {
	for _, sub := range subs {
		if !strings.Contains(s, sub) {
			return false
		}
	}
	return true
}

// 旧 IP 非公网但解析成功：不沿用旧 IP，清空并按当前解析写 pending 并告警。
func TestLegacyEmptyPinHostNonPublicOldIPBecomesPending(t *testing.T) {
	st, _ := newTestServer(t)
	stubLookup(t, []string{"8.8.8.8"}, nil)
	s, _ := newPinServer(t, st)
	id := addRelay(t, st, "https://relay.example:443")
	makeLegacyEmptyPin(t, st, id, "10.0.0.5", "")

	if err := s.syncTrusted(); err != nil {
		t.Fatal(err)
	}
	host, state, v4, v6, confirmedAt, _ := readPinRow(t, st, id)
	if host != "relay.example:443" || state != "pending" || v4 != "8.8.8.8" || v6 != "" || confirmedAt != 0 {
		t.Fatalf("非公网旧 IP 应被清空并转 pending: host=%q state=%q v4=%q v6=%q conf=%d", host, state, v4, v6, confirmedAt)
	}
}

// 迁移失败路径必须输出 WARN 级日志（不是被标准库 log 映射成 INFO）。
func TestLegacyMigrationEmitsWarnOnMismatch(t *testing.T) {
	oldDefault := slog.Default()
	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(oldDefault) })

	st, _ := newTestServer(t)
	stubLookup(t, []string{"8.8.8.8"}, nil)
	s, _ := newPinServer(t, st)
	id := addRelay(t, st, "https://relay.example:443")
	makeLegacyEmptyPin(t, st, id, "1.1.1.1", "")
	if err := s.syncTrusted(); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "level=WARN") || !strings.Contains(out, "pending") {
		t.Fatalf("迁移不一致应写 WARN 日志，实际: %q", out)
	}
}

// 迁移窗口内的 unresolved 仍是 warning（沿用系统解析），不能标成 paused 已暂停。
func TestUnresolvedGraceWindowIsWarningNotPaused(t *testing.T) {
	st, h := newTestServer(t)
	ck := setupPanel(t, h)
	id := addRelay(t, st, "https://relay.example:443")
	if err := st.SetRelayPin(id, "unresolved", "", "", time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	rec := get(h, "/api/trusted", nil, ck)
	if rec.Code != 200 {
		t.Fatalf("状态码 %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Alerts []struct {
			ID     int64  `json:"id"`
			Level  string `json:"level"`
			Reason string `json:"reason"`
		} `json:"alerts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Alerts) != 1 || out.Alerts[0].Level != "warning" || !strings.Contains(out.Alerts[0].Reason, "迁移窗口") {
		t.Fatalf("窗口内 unresolved 应为 warning 语义: %+v", out.Alerts)
	}
}
