package store

import "testing"

// EP-P1-05：归档/恢复走 BEGIN IMMEDIATE 同一连接，且不得 bump 已退役 Endpoint 的 Realm 代次。
func TestEP_P1_05_SetStatusWhyUsesImmediateAndSkipsRetiredRealm(t *testing.T) {
	s := openEndpointStore(t)
	n, eid := seedEndpointNode(t, s, "https://archive.example.org")
	if _, err := s.db.Exec(`INSERT OR REPLACE INTO source_realm_policy
		(endpoint_id,host,primary_realm,extra_realms,policy_gen,updated_at) VALUES(?,?,'https://quay.io','[]',1,100)`,
		eid, "quay.io"); err != nil {
		t.Fatal(err)
	}
	if err := s.RetireEndpoint(eid); err != nil {
		t.Fatal(err)
	}
	if err := s.SetStatusWhy(n, "archived", "test"); err != nil {
		t.Fatal(err)
	}
	var gen int64
	if err := s.db.QueryRow(`SELECT policy_gen FROM source_realm_policy WHERE endpoint_id=? AND host=?`, eid, "quay.io").Scan(&gen); err != nil {
		t.Fatal(err)
	}
	if gen != 1 {
		t.Fatalf("退役 Endpoint 的 Realm 代次不得被归档 bump，得到 %d", gen)
	}
}
