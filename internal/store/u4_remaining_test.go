package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// EP-P1-01：Merge 复制入口必须复用 FakeIP 准入，不得把 FakeIP 字面量带进保留源。
func TestU4MergeRejectsFakeIPEndpoint(t *testing.T) {
	st := openTest(t)
	keepID, err := st.AddSource(Source{Name: "keep", BaseURL: "https://same.example", Status: "usable", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	mergeID, err := st.AddSource(Source{Name: "merge", BaseURL: "https://merge.example", Status: "usable", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	// Merge 冲突检测按 Host 判定；本测试只验证 Endpoint 复制，先清掉两源
	// 默认 base_url 派生的 caps/policy，使判定集合一致。
	if _, err := st.db.Exec(`DELETE FROM source_realm_policy WHERE endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id IN (?,?))`, keepID, mergeID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`DELETE FROM source_host_caps WHERE source_id IN (?,?)`, keepID, mergeID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`DELETE FROM source_endpoints WHERE node_id IN (?,?)`, keepID, mergeID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`INSERT INTO source_endpoints
		(node_id,scheme,address_kind,canonical_host,effective_port,origin,enabled,preferred,tls_server_name,allow_plain_http,gen,created_at,updated_at)
		VALUES (?,?,?,?,?,?,1,0,'',0,1,1,1)`,
		mergeID, "https", "ipv4", "198.18.0.4", 443, "https://198.18.0.4:443"); err != nil {
		t.Fatal(err)
	}
	err = st.MergeNodes(keepID, mergeID)
	if !errors.Is(err, ErrEndpointInvalid) || !strings.Contains(err.Error(), "FakeIP") {
		t.Fatalf("Merge 必须拒绝 FakeIP Endpoint，得到 %v", err)
	}
	var n int
	if err := st.db.QueryRow(`SELECT count(*) FROM source_endpoints WHERE node_id=?`, keepID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("拒绝后不得迁移任何 Endpoint，实际 %d", n)
	}
}

// EP-P1-06：合并复制 Endpoint 后必须原子重算保留源 base_url。
func TestU4MergeRecomputesBaseURL(t *testing.T) {
	st := openTest(t)
	keepID, err := st.AddSource(Source{Name: "keep", BaseURL: "https://same.example", Status: "usable", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	mergeID, err := st.AddSource(Source{Name: "merge", BaseURL: "https://merge.example", Status: "usable", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	// Merge 冲突检测按 Host 判定；本测试只验证 Endpoint 复制，先清掉两源
	// 默认 base_url 派生的 caps/policy，使判定集合一致。
	if _, err := st.db.Exec(`DELETE FROM source_realm_policy WHERE endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id IN (?,?))`, keepID, mergeID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`DELETE FROM source_host_caps WHERE source_id IN (?,?)`, keepID, mergeID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`DELETE FROM source_endpoints WHERE node_id IN (?,?)`, keepID, mergeID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`INSERT INTO source_endpoints
		(node_id,scheme,address_kind,canonical_host,effective_port,origin,enabled,preferred,tls_server_name,allow_plain_http,gen,created_at,updated_at)
		VALUES (?,?,?,?,?,?,1,0,'',0,1,1,1)`,
		mergeID, "https", "domain", "merge.example", 443, "https://merge.example:443"); err != nil {
		t.Fatal(err)
	}
	if err := st.MergeNodes(keepID, mergeID); err != nil {
		t.Fatal(err)
	}
	var base string
	if err := st.db.QueryRow(`SELECT base_url FROM sources WHERE id=?`, keepID).Scan(&base); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(base, "merge.example") {
		t.Fatalf("合并后 base_url 必须重算到迁移 Endpoint，实际 %q", base)
	}
}

// G0-REALM-P1-02：Host 级策略没有活动 Endpoint 时必须显式失败。
func TestU4AddSourceHostNoActiveEndpointFails(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{Name: "s", BaseURL: "https://s.example", Status: "usable", Enabled: true, CreateInitialEndpoint: true})
	if err != nil {
		t.Fatal(err)
	}
	eid, _, _, ok, err := st.SourceRouteEndpointInfo(id)
	if err != nil || !ok {
		t.Fatalf("route info: %v %v", ok, err)
	}
	if err := st.RetireEndpoint(eid); err != nil {
		t.Fatal(err)
	}
	err = st.AddSourceHost(id, "quay.io", "https://quay.io", nil)
	if !errors.Is(err, ErrNoActiveEndpoint) {
		t.Fatalf("无活动 Endpoint 必须 ErrNoActiveEndpoint，得到 %v", err)
	}
}

// G0-REALM-P1-09：多 preferred 必须显式报冲突，不静默 LIMIT 1。
func TestU4RealmReadRejectsMultiplePreferred(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{Name: "s", BaseURL: "https://s.example", Status: "usable", Enabled: true, CreateInitialEndpoint: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddEndpoint(id, "https://s2.example", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`UPDATE source_endpoints SET preferred=1 WHERE node_id=?`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetRealmPolicy(id, "quay.io"); !errors.Is(err, ErrRealmPreferredConflict) {
		t.Fatalf("GetRealmPolicy 多 preferred 必须冲突，得到 %v", err)
	}
	_, err = NewStorePolicy(st).Resolve(context.Background(), id, "quay.io")
	if !errors.Is(err, ErrRealmPreferredConflict) {
		t.Fatalf("Resolve 多 preferred 必须冲突，得到 %v", err)
	}
}

// G0-REALM-P1-09：列表摘要必须带 endpoint_id 与明确 reason。
func TestU4RealmListShowsEndpointAndReason(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{Name: "s", BaseURL: "https://s.example", Status: "usable", Enabled: true, CreateInitialEndpoint: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddSourceHost(id, "quay.io", "https://quay.io", nil); err != nil {
		t.Fatal(err)
	}
	eid, _, _, ok, err := st.SourceRouteEndpointInfo(id)
	if err != nil || !ok {
		t.Fatalf("route info: %v %v", ok, err)
	}
	items, err := st.ListRealmPolicies("quay.io")
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, it := range items {
		if it.SourceID != id {
			continue
		}
		found = true
		if it.Policy == nil || it.Policy.EndpointID != eid {
			t.Fatalf("列表策略必须带 endpoint_id=%d: %+v", eid, it.Policy)
		}
	}
	if !found {
		t.Fatal("列表未返回该源")
	}
	// 删除唯一活动 Endpoint 后，列表应明确给出 no_preferred_enabled_endpoint。
	if err := st.RetireEndpoint(eid); err != nil {
		t.Fatal(err)
	}
	items, err = st.ListRealmPolicies("quay.io")
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.SourceID == id && it.Reason != "no_preferred_enabled_endpoint" {
			t.Fatalf("无活动 Endpoint 的 reason 不对: %q", it.Reason)
		}
	}
}

func TestU4ErrNoActiveEndpointString(t *testing.T) {
	if got := fmt.Sprint(ErrNoActiveEndpoint); got != "no_active_endpoint" {
		t.Fatalf("reason 字符串漂移: %q", got)
	}
}
