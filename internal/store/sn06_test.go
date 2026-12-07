package store

import (
	"testing"
	"time"
)

// SN-06：SNI 同 ID 更新会 bump gen；旧代次的健康成功不得继续抑制重探。
func TestSN06_SNITouchSchedulesImmediateProbe(t *testing.T) {
	s := openEndpointStore(t)
	n, eid := seedEndpointNode(t, s, "https://sni.example.org")
	ep, err := s.GetEndpoint(eid)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	if _, err := s.db.Exec(`INSERT OR REPLACE INTO source_health_scope
		(source_id,endpoint_id,family,scope,gen,fails,ok_at,last_at) VALUES(?,?,'registry','',?,0,?,?)`,
		n, eid, ep.Gen, now, now); err != nil {
		t.Fatal(err)
	}
	due, err := s.ListDueEndpointProbes(now)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range due {
		if d.EndpointID == eid {
			t.Fatal("同代次健康成功时不应入探测队列")
		}
	}
	// 同 ID SNI 更新走生产 batch 路径：gen+1 后旧 health_scope 必须失效。
	if _, err := s.BatchUpdateEndpoints(n, []EndpointUpdate{{
		ID: eid, URL: ep.Origin, Enabled: testBool(true), Preferred: testBool(true),
		TLSServerName: "sni-new.example.org",
	}}, false); err != nil {
		t.Fatal(err)
	}
	due, err = s.ListDueEndpointProbes(now)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, d := range due {
		if d.EndpointID == eid {
			found = true
		}
	}
	if !found {
		t.Fatal("SNI 变更后旧代次健康记录不得抑制重探")
	}
}

// SN-06：旧代次的 TLS 失败结论不得继续把 Endpoint 排除在调度之外。
func TestSN06_SNITouchInvalidatesOldTLSFailure(t *testing.T) {
	s := openEndpointStore(t)
	n, eid := seedEndpointNode(t, s, "https://sni.example.org")
	ts := time.Now().Unix()
	if _, err := s.db.Exec(`INSERT INTO checks
		(source_id,endpoint_id,kind,ts,tier,ok,tls_ok,error) VALUES(?,?,'blob',?,1,0,0,'old tls failure')`,
		n, eid, ts); err != nil {
		t.Fatal(err)
	}
	before, err := s.endpointUnusable(n)
	if err != nil || !before[eid] {
		t.Fatalf("旧代次 TLS 失败应暂时排除端点: %v %v", before, err)
	}
	ep, err := s.GetEndpoint(eid)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.BatchUpdateEndpoints(n, []EndpointUpdate{{
		ID: eid, URL: ep.Origin, Enabled: testBool(true), Preferred: testBool(true),
		TLSServerName: "sni-new.example.org",
	}}, false); err != nil {
		t.Fatal(err)
	}
	var remaining int
	if err := s.db.QueryRow(`SELECT count(*) FROM checks WHERE endpoint_id=?`, eid).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("SNI 变更后旧 checks 必须删除: remaining=%d err=%v", remaining, err)
	}
	after, err := s.endpointUnusable(n)
	if err != nil || after[eid] {
		t.Fatalf("SNI 变更后旧 TLS 失败不得继续排除端点: %v %v", after, err)
	}
	snap, err := s.loadEndpointHealth(n)
	if err != nil {
		t.Fatal(err)
	}
	if h, ok := snap[eid]; !ok || !h.tlsOK {
		t.Fatalf("旧 checks 不得进入新代次健康快照: %+v ok=%v", h, ok)
	}
}
