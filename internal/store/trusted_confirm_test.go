package store

import (
	"strings"
	"testing"
)

// TP-05/06：显式确认新 Host；确认对象必须绑定 Endpoint ID/gen + Host，
// 旧 IP/grace 清空与独立审计同事务；对象变化后旧确认不能继续生效。
func TestConfirmTrustedHostBindsEndpointAndClearsPin(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{
		Name:                  "relay",
		BaseURL:               "https://relay.example.com:8443",
		Origin:                "manual",
		Enabled:               true,
		Status:                "usable",
		CreateInitialEndpoint: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := st.SetSourceTrusted(id, true); err != nil || !ok {
		t.Fatalf("SetSourceTrusted: %v %v", ok, err)
	}
	_, err = st.db.Exec(`UPDATE sources SET
		pin_host='old.example', pin_state='confirmed', pin_ipv4='3.3.3.3',
		pin_ipv6='2001:db8::1', pin_confirmed_at=1, pin_grace_until=1 WHERE id=?`, id)
	if err != nil {
		t.Fatal(err)
	}
	eid, egen, origin, ok, err := st.SourceRouteEndpointInfo(id)
	if err != nil || !ok {
		t.Fatalf("route info: %v %v", ok, err)
	}
	want := RelayHost(origin)
	ok, err = st.ConfirmTrustedHost(id, eid, egen, want, "admin", "127.0.0.1")
	if err != nil || !ok {
		t.Fatalf("ConfirmTrustedHost: %v %v", ok, err)
	}
	var pinHost, pinState, pin4, pin6 string
	var confirmedAt, graceUntil int64
	if err := st.db.QueryRow(`SELECT pin_host,pin_state,pin_ipv4,pin_ipv6,pin_confirmed_at,pin_grace_until
		FROM sources WHERE id=?`, id).Scan(&pinHost, &pinState, &pin4, &pin6, &confirmedAt, &graceUntil); err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(pinHost, want) || pinState != "" || pin4 != "" || pin6 != "" || confirmedAt != 0 || graceUntil != 0 {
		t.Fatalf("旧 IP/grace 未原子清空: host=%q state=%q v4=%q v6=%q confirmed=%d grace=%d", pinHost, pinState, pin4, pin6, confirmedAt, graceUntil)
	}
	n, err := st.CountAuditByAction("trust_host_reconfirm")
	if err != nil || n != 1 {
		t.Fatalf("独立审计未同事务落盘: n=%d err=%v", n, err)
	}
	// Endpoint 再次变化/旧确认不可继续生效：gen 不匹配即 fail closed。
	if ok, err := st.ConfirmTrustedHost(id, eid, egen+1, want, "admin", ""); err != nil || ok {
		t.Fatalf("过期确认必须被拒绝: ok=%v err=%v", ok, err)
	}
	if n2, _ := st.CountAuditByAction("trust_host_reconfirm"); n2 != n {
		t.Fatalf("被拒绝的确认不得写审计: %d→%d", n, n2)
	}
}
