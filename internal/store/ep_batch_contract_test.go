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
