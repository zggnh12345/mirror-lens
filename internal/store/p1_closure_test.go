package store

import (
	"database/sql"
	"errors"
	"testing"
)

// SN-05：地址变更必须保留原 Endpoint 的显式 SNI，ID 仍新建、旧行仍退役。
func TestSN05_AddressChangePreservesSNI(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{BaseURL: "https://lscr.io:8443", Name: "sn05", RepoHost: "lscr.io", Status: "usable", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`UPDATE source_endpoints SET tls_server_name='sni.sn05.example' WHERE node_id=?`, id); err != nil {
		t.Fatal(err)
	}
	res, err := st.ReplaceEndpoint(id, "https://lscr.io:9443")
	if err != nil {
		t.Fatalf("ReplaceEndpoint: %v", err)
	}
	if !res.Changed || !res.PersistedPending {
		t.Fatalf("地址变更结果 = %+v", res)
	}
	var sni string
	var newID int64
	if err := st.DB().QueryRow(`SELECT id, tls_server_name FROM source_endpoints
		WHERE node_id=? AND enabled=1 AND `+endpointActiveSQL, id).Scan(&newID, &sni); err != nil {
		t.Fatalf("读取新 Endpoint: %v", err)
	}
	if sni != "sni.sn05.example" {
		t.Fatalf("地址变更丢失 SNI: got %q，期望 %q", sni, "sni.sn05.example")
	}
	var retired int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM source_endpoints WHERE node_id=? AND enabled=0 AND origin LIKE '%#retired-%'`, id).Scan(&retired); err != nil {
		t.Fatal(err)
	}
	if retired != 1 {
		t.Fatalf("旧 Endpoint 退役行数 = %d，期望 1", retired)
	}
}

// G0-REALM-P1-03：HTTP Realm 窄例外只认活跃 Endpoint 的 Origin，
// sources.base_url 镜像分叉时不得授权。
func TestREALM_P1_03_HTTPRealmUsesEndpointOrigin(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{BaseURL: "https://lscr.io:443", Name: "p103", RepoHost: "lscr.io", Status: "usable", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddSourceHost(id, "lscr.io", "https://lscr.io", nil); err != nil {
		t.Fatal(err)
	}
	// 镜像分叉：base_url 被改成 http，但唯一活跃 Endpoint 仍是 https。
	if _, err := st.DB().Exec(`UPDATE sources SET base_url='http://lscr.io' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRealmPolicy(id, "lscr.io", "http://lscr.io", nil); err == nil {
		t.Fatal("Endpoint 为 https 时不得按 base_url 镜像授权 HTTP Realm")
	}
	// 反证：Endpoint 本身是 HTTP 且 Realm 全等时仍应放行。
	if _, err := st.DB().Exec(`UPDATE sources SET base_url='https://lscr.io:443' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`UPDATE source_endpoints SET scheme='http', origin='http://lscr.io:8080', allow_plain_http=1 WHERE node_id=?`, id); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRealmPolicy(id, "lscr.io", "http://lscr.io:8080", nil); err != nil {
		t.Fatalf("HTTP Endpoint 的完整 Origin Realm 应放行: %v", err)
	}
}

// G0-REALM-P1-04：删除 Realm 策略必须同时失效能力/健康/恢复结论，且使用
// BEGIN IMMEDIATE 事务（失败回滚不留下事件）。
func TestREALM_P1_04_DeleteInvalidatesVerdicts(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{BaseURL: "https://lscr.io:7443", Name: "p104", RepoHost: "lscr.io", Status: "usable", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddSourceHost(id, "lscr.io", "https://lscr.io", nil); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRealmPolicy(id, "lscr.io", "https://lscr.io", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`UPDATE source_host_caps SET effective_status='Supported', registry_path_mode='native'
		WHERE source_id=? AND host='lscr.io'`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`INSERT INTO source_health_scope(source_id,family,scope,gen,fails,last_at)
		VALUES(?,'registry','lscr.io',1,3,?)`, id, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`INSERT INTO registry_host_recovery
		(source_id,family,scope,state,gen,last_probe_at,last_success_at,next_probe_at,rec_failures,retry_failures,last_error,updated_at)
		VALUES(?,'registry','lscr.io','ready',0,0,0,0,0,0,'',0)
		ON CONFLICT(source_id,endpoint_id,family,scope) DO UPDATE SET state='ready'`, id); err != nil {
		t.Fatal(err)
	}

	if err := st.DeleteRealmPolicy(id, "lscr.io"); err != nil {
		t.Fatalf("DeleteRealmPolicy: %v", err)
	}

	var status, mode string
	if err := st.DB().QueryRow(`SELECT effective_status, registry_path_mode FROM source_host_caps
		WHERE source_id=? AND host='lscr.io'`, id).Scan(&status, &mode); err != nil {
		t.Fatal(err)
	}
	if status != HostStatusUnknown || mode != "" {
		t.Fatalf("删除后 caps 未失效: status=%q mode=%q", status, mode)
	}
	var scopes int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM source_health_scope WHERE source_id=? AND family='registry' AND scope='lscr.io'`, id).Scan(&scopes); err != nil {
		t.Fatal(err)
	}
	if scopes != 0 {
		t.Fatalf("删除后 scoped 健康结论残留 %d 行", scopes)
	}
	var state string
	if err := st.DB().QueryRow(`SELECT state FROM registry_host_recovery
		WHERE source_id=? AND family='registry' AND scope='lscr.io'`, id).Scan(&state); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			t.Fatal(err)
		}
	}
	if err == nil && state != "initial" {
		t.Fatalf("删除后恢复态未重置: %q", state)
	}
}
