package store

import "testing"

// G0-REALM-P1-02：AddSourceHost 的 Host 级 Realm fan-out 只能落到
// enabled 且未退役的 Endpoint。这里直接查 source_realm_policy 行，
// 而不是用 GetEndpointRealmPolicy 的读取守卫做断言——后者对退役
// Endpoint 天然报错，无法区分「没写行」与「写了但读不出」。
func TestG0_REALM_P1_02_AddSourceHostSkipsRetiredEndpoint(t *testing.T) {
	st := openTest(t)
	nodeID, err := st.AddSource(Source{
		Name: "realm-p1-02", BaseURL: "https://mirror.example",
		RepoHost: "quay.io", Status: "usable", Enabled: true,
	})
	if err != nil {
		t.Fatalf("AddSource: %v", err)
	}
	var activeID int64
	if err := st.db.QueryRow(`SELECT id FROM source_endpoints
		WHERE node_id=? AND enabled=1 AND preferred=1 AND instr(origin,'#retired-')=0`, nodeID).Scan(&activeID); err != nil {
		t.Fatalf("初始 active Endpoint: %v", err)
	}
	retiredID, err := st.AddEndpoint(nodeID, "https://retired.example", "")
	if err != nil {
		t.Fatalf("AddEndpoint: %v", err)
	}
	if err := st.RetireEndpoint(retiredID); err != nil {
		t.Fatalf("RetireEndpoint: %v", err)
	}
	// 前置校验：退役行仍在库中（tombstone），因此下面的「无策略行」
	// 断言只可能来自 fan-out 过滤，而不是 Endpoint 行被物理删除。
	var retiredRows int
	if err := st.db.QueryRow(`SELECT count(*) FROM source_endpoints
		WHERE id=? AND instr(origin,'#retired-')>0`, retiredID).Scan(&retiredRows); err != nil {
		t.Fatalf("查询退役 Endpoint: %v", err)
	}
	if retiredRows != 1 {
		t.Fatalf("退役 Endpoint 应保留 tombstone，实际 %d 行", retiredRows)
	}

	if err := st.AddSourceHost(nodeID, "registry.k8s.io", "https://registry.k8s.io", nil); err != nil {
		t.Fatalf("AddSourceHost: %v", err)
	}

	var activePolicyRows, retiredPolicyRows int
	if err := st.db.QueryRow(`SELECT count(*) FROM source_realm_policy
		WHERE endpoint_id=? AND host='registry.k8s.io'`, activeID).Scan(&activePolicyRows); err != nil {
		t.Fatalf("查询 active 策略行: %v", err)
	}
	if err := st.db.QueryRow(`SELECT count(*) FROM source_realm_policy
		WHERE endpoint_id=? AND host='registry.k8s.io'`, retiredID).Scan(&retiredPolicyRows); err != nil {
		t.Fatalf("查询 retired 策略行: %v", err)
	}
	if activePolicyRows != 1 {
		t.Fatalf("active Endpoint 应有 1 行策略，实际 %d 行", activePolicyRows)
	}
	if retiredPolicyRows != 0 {
		t.Fatalf("retired Endpoint 不应被 fan-out 写入策略，实际 %d 行", retiredPolicyRows)
	}
	var primary string
	if err := st.db.QueryRow(`SELECT primary_realm FROM source_realm_policy
		WHERE endpoint_id=? AND host='registry.k8s.io'`, activeID).Scan(&primary); err != nil {
		t.Fatalf("读取 active primary_realm: %v", err)
	}
	if primary != "https://registry.k8s.io" {
		t.Fatalf("active primary_realm=%q，期望 %q", primary, "https://registry.k8s.io")
	}
}
