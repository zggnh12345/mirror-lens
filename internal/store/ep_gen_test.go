package store

import "testing"

func epGen(t *testing.T, st *Store, id int64) Endpoint {
	t.Helper()
	e, err := st.GetEndpoint(id)
	if err != nil {
		t.Fatal(err)
	}
	return *e
}

func TestEP_GEN_PreferredIdempotent(t *testing.T) {
	st, _ := newTestStore(t)
	eps, _ := st.ListEndpoints(1)
	e := eps[0]
	if !e.Preferred {
		t.Fatalf("fixture first endpoint should be preferred: %+v", e)
	}
	if err := st.SetEndpointPreferred(e.ID, true); err != nil {
		t.Fatal(err)
	}
	if got := epGen(t, st, e.ID).Gen; got != e.Gen {
		t.Fatalf("重复设 preferred=true 不得 bump gen: %d -> %d", e.Gen, got)
	}
	if err := st.SetEndpointPreferred(e.ID, false); err != nil {
		t.Fatal(err)
	}
	after := epGen(t, st, e.ID)
	if after.Gen != e.Gen+1 {
		t.Fatalf("真实 preferred 1->0 应 +1: %d -> %d", e.Gen, after.Gen)
	}
	if err := st.SetEndpointPreferred(e.ID, false); err != nil {
		t.Fatal(err)
	}
	if got := epGen(t, st, e.ID).Gen; got != after.Gen {
		t.Fatalf("重复 preferred=false 不得 bump gen: %d -> %d", after.Gen, got)
	}
}

func TestEP_GEN_EnabledIdempotent(t *testing.T) {
	st, _ := newTestStore(t)
	eps, _ := st.ListEndpoints(1)
	e := eps[0]
	if err := st.SetEndpointEnabled(e.ID, true); err != nil {
		t.Fatal(err)
	}
	if got := epGen(t, st, e.ID).Gen; got != e.Gen {
		t.Fatalf("重复 enabled=true 不得 bump gen: %d -> %d", e.Gen, got)
	}
	if err := st.SetEndpointEnabled(e.ID, false); err != nil {
		t.Fatal(err)
	}
	after := epGen(t, st, e.ID)
	if after.Gen != e.Gen+1 {
		t.Fatalf("真实 enabled 1->0 应 +1: %d -> %d", e.Gen, after.Gen)
	}
	if after.Preferred {
		t.Fatal("停用必须清 preferred")
	}
	if err := st.SetEndpointEnabled(e.ID, false); err != nil {
		t.Fatal(err)
	}
	if got := epGen(t, st, e.ID).Gen; got != after.Gen {
		t.Fatalf("重复 enabled=false 不得 bump gen: %d -> %d", after.Gen, got)
	}
}
