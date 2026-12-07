package store

import "testing"

// P1-05：AddEndpoint 必须复用统一 Realm 初始化 helper，只继承 preferred 来源。
func TestRealmP105AddEndpointUsesSharedRealmInit(t *testing.T) {
	s := openEndpointStore(t)
	n, e1 := seedEndpointNode(t, s, "https://first.example.org")
	var host, primary string
	if err := s.db.QueryRow(`SELECT host,primary_realm FROM source_realm_policy WHERE endpoint_id=? LIMIT 1`, e1).Scan(&host, &primary); err != nil {
		t.Fatalf("seed 来源缺少 Realm 行: %v", err)
	}
	e2, err := s.AddEndpoint(n, "https://second.example.org", "")
	if err != nil {
		t.Fatalf("AddEndpoint: %v", err)
	}
	var got string
	if err := s.db.QueryRow(`SELECT primary_realm FROM source_realm_policy WHERE endpoint_id=? AND host=?`, e2, host).Scan(&got); err != nil {
		t.Fatalf("新 Endpoint 未继承 preferred 的 Realm: %v", err)
	}
	if got != primary {
		t.Fatalf("Realm 继承不一致: got=%q want=%q", got, primary)
	}
}
