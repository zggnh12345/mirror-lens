package store_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

func TestREALM_P1_08_HTTPRequiresPersistedPermission(t *testing.T) {
	for _, extraOnly := range []bool{false, true} {
		name := "Primary"
		if extraOnly {
			name = "Extra"
		}
		t.Run(name, func(t *testing.T) {
			st, id, _ := realmP0Fixture(t)
			t.Cleanup(func() { st.DB().Close() })
			ep, err := st.AddEndpoint(id, "http://plain.example:8080", "")
			if err != nil {
				t.Fatal(err)
			}
			var allow int
			if err := st.DB().QueryRow(`SELECT allow_plain_http FROM source_endpoints WHERE id=?`, ep).Scan(&allow); err != nil {
				t.Fatal(err)
			}
			if allow != 0 {
				t.Fatalf("new Endpoint must not implicitly authorize HTTP: %d", allow)
			}
			before, err := st.GetEndpointRealmPolicy(id, ep, "quay.io")
			if err != nil {
				t.Fatal(err)
			}
			primary := "http://plain.example:8080"
			var extras []string
			if extraOnly {
				primary = "https://quay.io"
				extras = []string{"http://plain.example:8080"}
			}
			_, err = st.PutEndpointRealmPolicy(context.Background(), id, ep, "quay.io", primary, extras, -1, false)
			if err == nil {
				t.Error("HTTP Realm without persisted permission must be rejected")
			}
			after, err := st.GetEndpointRealmPolicy(id, ep, "quay.io")
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(before, after) {
				t.Errorf("rejected write changed policy: before=%+v after=%+v", before, after)
			}
			if err := st.DB().QueryRow(`SELECT allow_plain_http FROM source_endpoints WHERE id=?`, ep).Scan(&allow); err != nil {
				t.Fatal(err)
			}
			if allow != 0 {
				t.Error("Realm writer must not change permission bit")
			}
		})
	}
}

func setAllowPlain(t *testing.T, st *store.Store, endpointID int64, v int) {
	t.Helper()
	if _, err := st.DB().Exec(`UPDATE source_endpoints SET allow_plain_http=? WHERE id=?`, v, endpointID); err != nil {
		t.Fatal(err)
	}
}

// 目标 HTTP + 持久化授权=1：精确 Origin 放行，且授权位不被改动。
func TestREALM_P1_08_HTTPWithPersistedPermissionAccepted(t *testing.T) {
	st, id, _ := realmP0Fixture(t)
	t.Cleanup(func() { st.DB().Close() })
	ep, err := st.AddEndpoint(id, "http://plain.example:8080", "")
	if err != nil {
		t.Fatal(err)
	}
	setAllowPlain(t, st, ep, 1)
	if _, err := st.PutEndpointRealmPolicy(context.Background(), id, ep, "quay.io", "http://plain.example:8080", nil, -1, false); err != nil {
		t.Fatalf("persisted HTTP permission must allow exact-origin Realm: %v", err)
	}
	got, err := st.GetEndpointRealmPolicy(id, ep, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if got.PrimaryRealm != "http://plain.example:8080" {
		t.Fatalf("primary realm mismatch: %+v", got)
	}
	var allow int
	if err := st.DB().QueryRow(`SELECT allow_plain_http FROM source_endpoints WHERE id=?`, ep).Scan(&allow); err != nil {
		t.Fatal(err)
	}
	if allow != 1 {
		t.Fatalf("permission bit must stay 1, got %d", allow)
	}
}

// 同一 Host 不同端口不得借用授权。
func TestREALM_P1_08_HTTPDifferentPortRejected(t *testing.T) {
	st, id, _ := realmP0Fixture(t)
	t.Cleanup(func() { st.DB().Close() })
	ep, err := st.AddEndpoint(id, "http://plain.example:8080", "")
	if err != nil {
		t.Fatal(err)
	}
	setAllowPlain(t, st, ep, 1)
	before, err := st.GetEndpointRealmPolicy(id, ep, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.PutEndpointRealmPolicy(context.Background(), id, ep, "quay.io", "http://plain.example:9999", nil, -1, false); err == nil {
		t.Error("different effective port must not reuse permission")
	}
	after, err := st.GetEndpointRealmPolicy(id, ep, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Errorf("rejected write changed policy: before=%+v after=%+v", before, after)
	}
}

// HTTPS 目标即使授权位被置 1，也不得接受 HTTP Realm。
func TestREALM_P1_08_HTTPSWithPermissionBitRejectsHTTPRealm(t *testing.T) {
	st, id, eps := realmP0Fixture(t)
	t.Cleanup(func() { st.DB().Close() })
	ep := eps[0].ID
	setAllowPlain(t, st, ep, 1)
	before, err := st.GetEndpointRealmPolicy(id, ep, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.PutEndpointRealmPolicy(context.Background(), id, ep, "quay.io", "http://second.example", nil, -1, false); err == nil {
		t.Error("HTTPS target must reject HTTP Realm even with permission bit")
	}
	after, err := st.GetEndpointRealmPolicy(id, ep, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Errorf("rejected write changed policy: before=%+v after=%+v", before, after)
	}
}

// 同 Node 其他 HTTP Endpoint 已授权，不能为未授权的目标放行。
func TestREALM_P1_08_NeighborPermissionNotBorrowed(t *testing.T) {
	st, id, _ := realmP0Fixture(t)
	t.Cleanup(func() { st.DB().Close() })
	auth, err := st.AddEndpoint(id, "http://authed.example:8080", "")
	if err != nil {
		t.Fatal(err)
	}
	setAllowPlain(t, st, auth, 1)
	target, err := st.AddEndpoint(id, "http://target.example:8080", "")
	if err != nil {
		t.Fatal(err)
	}
	before, err := st.GetEndpointRealmPolicy(id, target, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.PutEndpointRealmPolicy(context.Background(), id, target, "quay.io", "http://target.example:8080", nil, -1, false); err == nil {
		t.Error("permission of a neighbor Endpoint must not be borrowed")
	}
	after, err := st.GetEndpointRealmPolicy(id, target, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Errorf("rejected write changed policy: before=%+v after=%+v", before, after)
	}
}
