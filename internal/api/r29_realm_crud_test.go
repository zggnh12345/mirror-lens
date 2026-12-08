package api

import (
	"context"
	"errors"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

func r29RealmFixture(t *testing.T) (*store.Store, http.Handler, *http.Cookie, int64, int64, string) {
	t.Helper()
	st, h := newTestServer(t)
	ck := setupPanel(t, h)
	id, err := st.AddSource(store.Source{Name: "realm-crud", BaseURL: "https://mirror.example", Status: "usable", Enabled: true, RepoHost: "quay.io"})
	if err != nil {
		t.Fatal(err)
	}
	eps, err := st.ListEndpoints(id)
	if err != nil || len(eps) != 1 {
		t.Fatalf("fixture endpoints: %v %v", eps, err)
	}
	ep := eps[0].ID
	path := "/api/sources/" + itoa(id) + "/endpoints/" + itoa(ep) + "/realm-policy?host=quay.io"
	return st, h, ck, id, ep, path
}

func r29RealmSnapshot(t *testing.T, st *store.Store, id, ep int64) map[string][][]any {
	t.Helper()
	out := map[string][][]any{}
	for _, table := range []string{"source_realm_policy", "source_host_caps", "source_health_scope", "source_health", "registry_host_recovery", "source_events"} {
		filter, arg := "source_id", id
		if table == "source_realm_policy" {
			filter, arg = "endpoint_id", ep
		}
		rows, err := st.DB().Query("SELECT * FROM "+table+" WHERE "+filter+"=? ORDER BY rowid", arg)
		if err != nil {
			t.Fatal(err)
		}
		cols, err := rows.Columns()
		if err != nil {
			rows.Close()
			t.Fatal(err)
		}
		for rows.Next() {
			v := make([]any, len(cols))
			ptr := make([]any, len(cols))
			for i := range v {
				ptr[i] = &v[i]
			}
			if err := rows.Scan(ptr...); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			for i, x := range v {
				if b, ok := x.([]byte); ok {
					v[i] = append([]byte(nil), b...)
				}
			}
			out[table] = append(out[table], v)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		rows.Close()
	}
	return out
}

func TestREALM_P1_04_DeleteInvalidGenerationNoWrites(t *testing.T) {
	st, h, ck, id, ep, path := r29RealmFixture(t)
	before := r29RealmSnapshot(t, st, id, ep)
	for _, q := range []string{"", "-1", "bad", "9223372036854775808", "1&expected_policy_gen=2"} {
		rec := policyReq(h, http.MethodDelete, path+"&confirm=true&expected_policy_gen="+q, "", ck, true)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("invalid generation %q: %d %s", q, rec.Code, rec.Body.String())
		}
		if after := r29RealmSnapshot(t, st, id, ep); !reflect.DeepEqual(before, after) {
			t.Fatalf("invalid generation %q changed state", q)
		}
	}
}

func TestREALM_P1_04_DeleteMalformedQueryNoWrites(t *testing.T) {
	for _, q := range []string{"%ZZ", "1;bad"} {
		t.Run(q, func(t *testing.T) {
			st, h, ck, id, ep, path := r29RealmFixture(t)
			before := r29RealmSnapshot(t, st, id, ep)
			rec := policyReq(h, http.MethodDelete, path+"&confirm=true&expected_policy_gen="+q, "", ck, true)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("malformed query must fail closed: %d %s", rec.Code, rec.Body.String())
			}
			if after := r29RealmSnapshot(t, st, id, ep); !reflect.DeepEqual(before, after) {
				t.Fatal("malformed query changed state")
			}
		})
	}
}

func TestREALM_P1_04_DeleteRollbackAndDisabledCaps(t *testing.T) {
	st, h, ck, id, ep, path := r29RealmFixture(t)
	if _, err := st.DB().Exec(`UPDATE source_host_caps SET enabled=0,effective_status='Supported',registry_path_mode='native' WHERE source_id=? AND host='quay.io'`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`INSERT INTO source_health_scope(source_id,endpoint_id,family,scope,gen,fails,ok_at,last_at) VALUES(?,?,'registry','quay.io',3,2,10,20)`, id, ep); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`INSERT OR REPLACE INTO registry_host_recovery(source_id,endpoint_id,family,scope,state,gen,next_probe_at,rec_failures,retry_failures,last_error) VALUES(?,?,'registry','quay.io','backoff',3,999,4,5,'before')`, id, ep); err != nil {
		t.Fatal(err)
	}
	before := r29RealmSnapshot(t, st, id, ep)
	if _, err := st.DB().Exec(`CREATE TRIGGER r29_reject_policy_event BEFORE INSERT ON source_events WHEN NEW.kind='policy_change' BEGIN SELECT RAISE(ABORT,'r29 injected event failure'); END`); err != nil {
		t.Fatal(err)
	}
	rec := policyReq(h, http.MethodDelete, path+"&confirm=true", "", ck, true)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "r29 injected event failure") {
		t.Fatalf("expected injected event failure, got %d %s", rec.Code, rec.Body.String())
	}
	if after := r29RealmSnapshot(t, st, id, ep); !reflect.DeepEqual(before, after) {
		t.Fatalf("failed delete changed state: before=%v after=%v", before, after)
	}
	if _, err := st.DB().Exec(`DROP TRIGGER r29_reject_policy_event`); err != nil {
		t.Fatal(err)
	}
	rec = policyReq(h, http.MethodDelete, path+"&confirm=true", "", ck, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("disabled host must allow delete: %d %s", rec.Code, rec.Body.String())
	}
	var enabled int
	if err := st.DB().QueryRow(`SELECT enabled FROM source_host_caps WHERE source_id=? AND host='quay.io'`, id).Scan(&enabled); err != nil || enabled != 0 {
		t.Fatalf("disabled caps revived: %d %v", enabled, err)
	}
}

func TestREALM_P1_08_GetDeleteRequireHostCaps(t *testing.T) {
	st, h, ck, id, ep, path := r29RealmFixture(t)
	var before string
	if err := st.DB().QueryRow(`SELECT primary_realm FROM source_realm_policy WHERE endpoint_id=? AND host='quay.io'`, ep).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`DELETE FROM source_host_caps WHERE source_id=? AND host='quay.io'`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetEndpointRealmPolicy(id, ep, "quay.io"); !errors.Is(err, store.ErrHostCapsNotFound) {
		t.Errorf("GET must reject missing caps, got %v", err)
	}
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		rec := policyReq(h, method, path+"&confirm=true", "", ck, true)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s missing caps: got %d %s", method, rec.Code, rec.Body.String())
		}
	}
	if err := st.DeleteEndpointRealmPolicy(context.Background(), id, ep, "quay.io"); !errors.Is(err, store.ErrHostCapsNotFound) {
		t.Errorf("DELETE must reject missing caps, got %v", err)
	}
	var after string
	if err := st.DB().QueryRow(`SELECT primary_realm FROM source_realm_policy WHERE endpoint_id=? AND host='quay.io'`, ep).Scan(&after); err != nil || after != before {
		t.Fatalf("rejected delete changed row: %q -> %q err=%v", before, after, err)
	}
}

func TestREALM_P1_08_PutRejectsConflictingHosts(t *testing.T) {
	st, h, ck, id, ep, path := r29RealmFixture(t)
	if err := st.AddSourceHost(id, "ghcr.io", "https://ghcr.io", nil); err != nil {
		t.Fatal(err)
	}
	before := r29RealmSnapshot(t, st, id, ep)
	rec := policyReq(h, http.MethodPut, path, `{"host":"ghcr.io","primary_realm":"https://ghcr.io","extra_realms":[]}`, ck, true)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("host conflict must be rejected: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "host") {
		t.Errorf("expected Host validation error, got %s", rec.Body.String())
	}
	if after := r29RealmSnapshot(t, st, id, ep); !reflect.DeepEqual(before, after) {
		t.Fatal("host conflict changed state")
	}
}

func TestREALM_P1_08_PutPatchRejectNegativeGeneration(t *testing.T) {
	for _, method := range []string{http.MethodPut, http.MethodPatch} {
		t.Run(method, func(t *testing.T) {
			st, h, ck, id, ep, path := r29RealmFixture(t)
			before := r29RealmSnapshot(t, st, id, ep)
			rec := policyReq(h, method, path, `{"primary_realm":"https://quay.io","expected_policy_gen":-1}`, ck, true)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("negative explicit generation must reject: %d %s", rec.Code, rec.Body.String())
			}
			if after := r29RealmSnapshot(t, st, id, ep); !reflect.DeepEqual(before, after) {
				t.Fatal("negative generation changed state")
			}
		})
	}
}

func TestREALM_P1_08_RetiredNodeNotFound(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			st, h, ck, id, ep, path := r29RealmFixture(t)
			if _, err := st.DB().Exec(`UPDATE sources SET retired=1 WHERE id=?`, id); err != nil {
				t.Fatal(err)
			}
			before := r29RealmSnapshot(t, st, id, ep)
			rec := policyReq(h, method, path+"&confirm=true", `{"primary_realm":"https://quay.io"}`, ck, true)
			if rec.Code != http.StatusNotFound {
				t.Errorf("retired Node must be 404: %d %s", rec.Code, rec.Body.String())
			}
			if after := r29RealmSnapshot(t, st, id, ep); !reflect.DeepEqual(before, after) {
				t.Fatal("retired Node request changed state")
			}
		})
	}
}

func TestREALM_P1_04_DeleteExpectedGeneration(t *testing.T) {
	st, h, ck, id, ep, path := r29RealmFixture(t)
	before, err := st.GetEndpointRealmPolicy(id, ep, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	snapshot := r29RealmSnapshot(t, st, id, ep)
	rec := policyReq(h, http.MethodDelete, path+"&confirm=true&expected_policy_gen="+itoa(before.PolicyGen+1), "", ck, true)
	if rec.Code != http.StatusConflict {
		t.Errorf("stale delete must conflict, got %d %s", rec.Code, rec.Body.String())
	}
	after, err := st.GetEndpointRealmPolicy(id, ep, "quay.io")
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("conflict changed policy: before=%+v after=%+v err=%v", before, after, err)
	}
	if after := r29RealmSnapshot(t, st, id, ep); !reflect.DeepEqual(snapshot, after) {
		t.Fatal("stale delete changed side effects")
	}
	rec = policyReq(h, http.MethodDelete, path+"&confirm=true&expected_policy_gen="+itoa(before.PolicyGen), "", ck, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("matching delete must succeed: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := st.GetEndpointRealmPolicy(id, ep, "quay.io"); !errors.Is(err, v2auth.ErrPolicyMissing) {
		t.Fatalf("successful delete left policy: %v", err)
	}
}
