package store

import (
	"errors"
	"testing"
)

func testBool(v bool) *bool { return &v }

func TestEP_BATCH_ExplicitStateSinglePreferred(t *testing.T) {
	st, _ := newTestStore(t)
	eps, _ := st.ListEndpoints(1)
	first := eps[0].Origin
	_, err := st.BatchUpdateEndpoints(1, []EndpointUpdate{
		{ID: eps[0].ID, URL: first, Enabled: testBool(true), Preferred: testBool(true)},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.BatchUpdateEndpoints(1, []EndpointUpdate{
		{ID: eps[0].ID, URL: first, Enabled: testBool(true), Preferred: testBool(true)},
		{URL: "https://two.example", Enabled: testBool(true), Preferred: testBool(true)},
	}, false); !errors.Is(err, ErrEndpointMultiplePreferred) {
		t.Fatalf("双 preferred 应拒绝，得到 %v", err)
	}
	if _, err := st.BatchUpdateEndpoints(1, []EndpointUpdate{
		{ID: eps[0].ID, URL: first, Enabled: testBool(false), Preferred: testBool(true)},
	}, false); !errors.Is(err, ErrEndpointPreferredRequiresEnabled) {
		t.Fatalf("preferred 未 enabled 应拒绝，得到 %v", err)
	}
}

func TestEP_BATCH_StateChangeBumpsGenOnce(t *testing.T) {
	st, _ := newTestStore(t)
	eps, _ := st.ListEndpoints(1)
	before := eps[0].Gen
	got, err := st.BatchUpdateEndpoints(1, []EndpointUpdate{{
		ID: eps[0].ID, URL: eps[0].Origin, Enabled: testBool(true), Preferred: testBool(false),
		TLSServerName: "probe.example",
	}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Endpoints[0].Gen != before+1 {
		t.Fatalf("同一 Endpoint 多字段变化只应 gen+1: before=%d after=%d", before, got.Endpoints[0].Gen)
	}
	got2, err := st.BatchUpdateEndpoints(1, []EndpointUpdate{{
		ID: eps[0].ID, URL: eps[0].Origin, Enabled: testBool(true), Preferred: testBool(false),
		TLSServerName: "probe.example",
	}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if got2.Endpoints[0].Gen != got.Endpoints[0].Gen {
		t.Fatalf("无变化不得 bump gen: %d -> %d", got.Endpoints[0].Gen, got2.Endpoints[0].Gen)
	}
}

func TestEP_BATCH_ResultDerivedFields(t *testing.T) {
	st, _ := newTestStore(t)
	got, err := st.BatchUpdateEndpoints(1, []EndpointUpdate{
		{URL: "https://new.example", Enabled: testBool(true), Preferred: testBool(false)},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Routable {
		t.Fatal("有 enabled Endpoint 时 routable 应为 true")
	}
	if got.BaseURLMirror == "" {
		t.Fatal("base_url_mirror 不应为空")
	}
	if got.PolicyInitialization.Status != "completed" {
		t.Fatalf("policy_initialization status=%s", got.PolicyInitialization.Status)
	}
	got2, err := st.BatchUpdateEndpoints(1, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if got2.Routable {
		t.Fatal("全部退役后 routable 应为 false")
	}
	if got2.BaseURLMirror == "" {
		t.Fatal("零 enabled 时最后一次 base_url 应保留")
	}
	if got2.PolicyInitialization.Status != "skipped_no_endpoint" {
		t.Fatalf("空集合应 skipped_no_endpoint，得到 %s", got2.PolicyInitialization.Status)
	}
}

func TestEP_BATCH_GetStateSeparatesRetired(t *testing.T) {
	st, _ := newTestStore(t)
	eps, _ := st.ListEndpoints(1)
	if _, err := st.AddEndpoint(1, "https://second.example:443", ""); err != nil {
		t.Fatal(err)
	}
	all, _ := st.ListEndpoints(1)
	var retiredID int64
	for _, e := range all {
		if e.ID != eps[0].ID {
			retiredID = e.ID
			break
		}
	}
	if retiredID == 0 {
		t.Fatal("missing second endpoint")
	}
	if err := st.RetireEndpoint(retiredID); err != nil {
		t.Fatal(err)
	}
	state, err := st.EndpointBatchState(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.RetiredEndpointIDs) != 1 || state.RetiredEndpointIDs[0] != retiredID {
		t.Fatalf("retired ids=%v want [%d]", state.RetiredEndpointIDs, retiredID)
	}
	for _, e := range state.Endpoints {
		if e.ID == retiredID {
			t.Fatalf("活动集合不得包含退役 Endpoint: %+v", e)
		}
	}
	// GET 的活动集合原样 PUT：无变化，gen 不得递增。
	items := make([]EndpointUpdate, 0, len(state.Endpoints))
	for _, e := range state.Endpoints {
		en, pr := e.Enabled, e.Preferred
		items = append(items, EndpointUpdate{ID: e.ID, URL: e.Origin, Enabled: &en, Preferred: &pr, TLSServerName: e.TLSServerName})
	}
	before := state.Endpoints[0].Gen
	got, err := st.BatchUpdateEndpoints(1, items, false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Endpoints[0].Gen != before {
		t.Fatalf("GET->PUT 无变化不得 bump gen: %d -> %d", before, got.Endpoints[0].Gen)
	}
}

func TestEP_BATCH_NewPreferredInheritsPolicy(t *testing.T) {
	st, _ := newTestStore(t)
	eps, _ := st.ListEndpoints(1)
	old := eps[0]
	if _, err := st.DB().Exec(`UPDATE source_endpoints SET preferred=1,enabled=1 WHERE id=?`, old.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`UPDATE source_realm_policy SET primary_realm='https://auth.example',policy_gen=7 WHERE endpoint_id=?`, old.ID); err != nil {
		t.Fatal(err)
	}
	got, err := st.BatchUpdateEndpoints(1, []EndpointUpdate{
		{ID: old.ID, URL: old.Origin, Enabled: testBool(true), Preferred: testBool(false)},
		{URL: "https://new-preferred.example", Enabled: testBool(true), Preferred: testBool(true)},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	var newID int64
	for _, e := range got.Endpoints {
		if e.Preferred {
			newID = e.ID
		}
	}
	if newID == 0 || newID == old.ID {
		t.Fatalf("新 preferred 未生效: %+v", got.Endpoints)
	}
	rows, err := st.DB().Query(`SELECT host,primary_realm,policy_gen FROM source_realm_policy WHERE endpoint_id=?`, newID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var h, pr string
		var gen int64
		if err := rows.Scan(&h, &pr, &gen); err != nil {
			t.Fatal(err)
		}
		n++
		if pr != "https://auth.example" || gen != 7 {
			t.Fatalf("host=%s 未继承旧 preferred 策略: primary=%q gen=%d", h, pr, gen)
		}
	}
	if n == 0 {
		t.Fatal("新 preferred 未初始化 Realm 策略")
	}
}

func TestEP_BATCH_MissingCapsRollsBack(t *testing.T) {
	st, _ := newTestStore(t)
	eps, _ := st.ListEndpoints(1)
	before := len(eps)
	if _, err := st.DB().Exec(`DELETE FROM source_host_caps WHERE source_id=1`); err != nil {
		t.Fatal(err)
	}
	_, err := st.BatchUpdateEndpoints(1, []EndpointUpdate{
		{URL: "https://no-caps.example", Enabled: testBool(true), Preferred: testBool(false)},
	}, false)
	if !errors.Is(err, ErrRealmPolicyMissing) {
		t.Fatalf("无 host caps 应返回 ErrRealmPolicyMissing，得到 %v", err)
	}
	after, _ := st.ListEndpoints(1)
	if len(after) != before {
		t.Fatalf("失败事务必须回滚，Endpoint %d -> %d", before, len(after))
	}
}
