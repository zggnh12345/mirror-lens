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

func TestEP_BATCH_MissingCapsSucceedsWithSkippedStatus(t *testing.T) {
	st, _ := newTestStore(t)
	eps, _ := st.ListEndpoints(1)
	before := len(eps)
	if _, err := st.DB().Exec(`DELETE FROM source_host_caps WHERE source_id=1`); err != nil {
		t.Fatal(err)
	}
	res, err := st.BatchUpdateEndpoints(1, []EndpointUpdate{
		{URL: "https://no-caps.example", Enabled: testBool(true), Preferred: testBool(false)},
	}, false)
	if err != nil {
		t.Fatalf("零 host caps 必须按 R0.26 成功，得到 %v", err)
	}
	if res.PolicyInitialization.Status != "skipped_no_caps" {
		t.Fatalf("必须返回可审计的 skipped_no_caps，得到 %q", res.PolicyInitialization.Status)
	}
	after, _ := st.ListEndpoints(1)
	if len(after) != before+1 {
		t.Fatalf("Endpoint 必须写入，%d -> %d", before, len(after))
	}
	var realmRows int
	if err := st.DB().QueryRow(`SELECT count(*) FROM source_realm_policy
		WHERE endpoint_id=(SELECT id FROM source_endpoints WHERE node_id=1 AND origin='https://no-caps.example:443')`).Scan(&realmRows); err != nil {
		t.Fatal(err)
	}
	if realmRows != 0 {
		t.Fatalf("skipped_no_caps 不得写入 Realm 行，得到 %d", realmRows)
	}
}

func TestEP_BATCH_RejectsHistoricalMultiplePreferred(t *testing.T) {
	st, _ := newTestStore(t)
	eps, _ := st.ListEndpoints(1)
	if len(eps) == 0 {
		t.Fatal("测试夹具缺少 Endpoint")
	}
	second, err := st.AddEndpoint(1, "https://second.example:443", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`UPDATE source_endpoints SET preferred=1 WHERE id IN (?,?)`, eps[0].ID, second); err != nil {
		t.Fatal(err)
	}
	// payload 自身只带 1 个 preferred：错误必须来自库内历史重复，而不是
	// payload 计数；这样禁用事务内 ensureSinglePreferred 才会让本测试失败。
	_, err = st.BatchUpdateEndpoints(1, []EndpointUpdate{
		{ID: eps[0].ID, URL: eps[0].Origin, Enabled: testBool(true), Preferred: testBool(false)},
		{ID: second, URL: "https://second.example:443", Enabled: testBool(true), Preferred: testBool(true)},
	}, false)
	if !errors.Is(err, ErrRealmPreferredConflict) {
		t.Fatalf("库内历史重复 preferred 必须明确报错，得到 %v", err)
	}
	var n int
	if err := st.DB().QueryRow(`SELECT count(*) FROM source_endpoints WHERE node_id=1 AND preferred=1 AND instr(origin,'#retired-')=0`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("失败事务不得改写历史行，preferred=%d", n)
	}
}

func TestEP_SetPreferredRejectsHistoricalDuplicateWithoutRewrite(t *testing.T) {
	st, _ := newTestStore(t)
	eps, _ := st.ListEndpoints(1)
	if len(eps) == 0 {
		t.Fatal("测试夹具缺少 Endpoint")
	}
	second, err := st.AddEndpoint(1, "https://second.example:443", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`UPDATE source_endpoints SET preferred=1 WHERE id IN (?,?)`, eps[0].ID, second); err != nil {
		t.Fatal(err)
	}
	if err := st.SetEndpointPreferred(eps[0].ID, true); !errors.Is(err, ErrRealmPreferredConflict) {
		t.Fatalf("历史重复必须报错，得到 %v", err)
	}
	var n int
	if err := st.DB().QueryRow(`SELECT count(*) FROM source_endpoints WHERE node_id=1 AND preferred=1 AND instr(origin,'#retired-')=0`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("不得静默改写历史重复，preferred=%d", n)
	}
}

func TestT13_RetiredIDsFullAscending(t *testing.T) {
	st, _ := newTestStore(t)
	first, _ := st.ListEndpoints(1)
	second, err := st.AddEndpoint(1, "https://retire-b.example:443", "")
	if err != nil {
		t.Fatal(err)
	}
	third, err := st.AddEndpoint(1, "https://retire-c.example:443", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.RetireEndpoint(first[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := st.RetireEndpoint(second); err != nil {
		t.Fatal(err)
	}
	if _, err := st.BatchUpdateEndpoints(1, nil, true); err != nil {
		t.Fatal(err)
	}
	state, err := st.EndpointBatchState(1)
	if err != nil {
		t.Fatal(err)
	}
	want := []int64{first[0].ID, second, third}
	for i := 0; i < len(want); i++ {
		for j := i + 1; j < len(want); j++ {
			if want[j] < want[i] {
				want[i], want[j] = want[j], want[i]
			}
		}
	}
	if len(state.RetiredEndpointIDs) != 3 {
		t.Fatalf("墓碑 ID 应为 3 个，得到 %v", state.RetiredEndpointIDs)
	}
	for i := range want {
		if state.RetiredEndpointIDs[i] != want[i] {
			t.Fatalf("墓碑 ID 未全量升序: got=%v want=%v", state.RetiredEndpointIDs, want)
		}
	}
	if len(state.Endpoints) != 0 {
		t.Fatalf("全退役后活动集合应为空，得到 %+v", state.Endpoints)
	}
}

func TestT13_TombstoneSideTablesRetained(t *testing.T) {
	st, _ := newTestStore(t)
	eps, _ := st.ListEndpoints(1)
	ep := eps[0]
	count := func(query string, args ...any) int {
		t.Helper()
		var n int
		if err := st.DB().QueryRow(query, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if _, err := st.DB().Exec(`INSERT OR REPLACE INTO source_realm_policy
		(endpoint_id,host,primary_realm,updated_at) VALUES (?,?,?,?)`, ep.ID, "retain.example", "https://auth.example", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`INSERT INTO checks (source_id,endpoint_id,kind,ts,tier,ok) VALUES (1,?, 'retain',1,1,1)`, ep.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`INSERT INTO source_health_scope
		(source_id,endpoint_id,family,scope,gen,fails,last_at) VALUES (1,?, 'registry','',?,1,1)`, ep.ID, ep.Gen); err != nil {
		t.Fatal(err)
	}
	res, err := st.DB().Exec(`INSERT INTO audit (ts,action,target) VALUES (1,'retain-check',?)`, ep.Origin)
	if err != nil {
		t.Fatal(err)
	}
	auditID, _ := res.LastInsertId()
	beforePolicy := count(`SELECT count(*) FROM source_realm_policy WHERE endpoint_id=?`, ep.ID)
	beforeChecks := count(`SELECT count(*) FROM checks WHERE endpoint_id=?`, ep.ID)
	beforeHealth := count(`SELECT count(*) FROM source_health_scope WHERE endpoint_id=?`, ep.ID)
	if err := st.RetireEndpoint(ep.ID); err != nil {
		t.Fatal(err)
	}
	if got := count(`SELECT count(*) FROM source_realm_policy WHERE endpoint_id=?`, ep.ID); got != beforePolicy {
		t.Fatalf("退役后 Realm 策略被清理: %d -> %d", beforePolicy, got)
	}
	if got := count(`SELECT count(*) FROM checks WHERE endpoint_id=?`, ep.ID); got != beforeChecks {
		t.Fatalf("退役后健康检查被清理: %d -> %d", beforeChecks, got)
	}
	if got := count(`SELECT count(*) FROM source_health_scope WHERE endpoint_id=?`, ep.ID); got != beforeHealth {
		t.Fatalf("退役后健康 scope 被清理: %d -> %d", beforeHealth, got)
	}
	if got := count(`SELECT count(*) FROM audit WHERE id=?`, auditID); got != 1 {
		t.Fatalf("退役后审计记录丢失: id=%d count=%d", auditID, got)
	}
}

func TestT13_GetPUTRoundTripDisabledEndpoint(t *testing.T) {
	st, _ := newTestStore(t)
	state, err := st.EndpointBatchState(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Endpoints) != 1 {
		t.Fatalf("夹具应有 1 个 Endpoint，得到 %+v", state.Endpoints)
	}
	ep := state.Endpoints[0]
	got, err := st.BatchUpdateEndpoints(1, []EndpointUpdate{{
		ID: ep.ID, URL: ep.Origin, Enabled: testBool(false), Preferred: testBool(false),
	}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Endpoints) != 1 || got.Endpoints[0].Enabled {
		t.Fatalf("Endpoint 应处于禁用状态: %+v", got.Endpoints)
	}
	beforeGen := got.Endpoints[0].Gen
	items := make([]EndpointUpdate, 0, len(got.Endpoints))
	for _, e := range got.Endpoints {
		en, pr := e.Enabled, e.Preferred
		items = append(items, EndpointUpdate{ID: e.ID, URL: e.Origin, Enabled: &en, Preferred: &pr, TLSServerName: e.TLSServerName})
	}
	again, err := st.BatchUpdateEndpoints(1, items, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Endpoints) != 1 || again.Endpoints[0].Enabled {
		t.Fatalf("禁用行原样往返后状态改变: %+v", again.Endpoints)
	}
	if again.Endpoints[0].Gen != beforeGen {
		t.Fatalf("禁用行原样往返不得 bump gen: %d -> %d", beforeGen, again.Endpoints[0].Gen)
	}
}
