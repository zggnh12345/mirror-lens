package store_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

func realmP0Fixture(t *testing.T) (*store.Store, int64, []store.Endpoint) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "realm.db"))
	if err != nil {
		t.Fatal(err)
	}
	id, err := st.AddSource(store.Source{
		Name: "r", BaseURL: "https://mirror.example", Status: "usable", Enabled: true,
		RepoHost: "quay.io",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddEndpoint(id, "https://second.example", ""); err != nil {
		t.Fatal(err)
	}
	eps, err := st.ListEndpoints(id)
	if err != nil || len(eps) < 2 {
		t.Fatalf("fixture endpoints: %v %d", err, len(eps))
	}
	return st, id, eps
}

// 写单个 Endpoint 不得 fan-out 到同 Node 其他 Endpoint，也不得复活 disabled Host。
func TestREALM_P0_NoFanOutAndNoHostRevival(t *testing.T) {
	st, id, eps := realmP0Fixture(t)
	ctx := context.Background()
	if _, err := st.DB().Exec(`UPDATE source_host_caps SET enabled=0 WHERE source_id=? AND host='quay.io'`, id); err != nil {
		t.Fatal(err)
	}
	otherBefore, err := st.GetEndpointRealmPolicy(id, eps[1].ID, "quay.io")
	if err != nil {
		t.Fatalf("其他 Endpoint 初始策略: %v", err)
	}
	if _, err := st.PutEndpointRealmPolicy(ctx, id, eps[0].ID, "quay.io", "https://quay.io", []string{"https://mirror.example"}, -1, false); err != nil {
		t.Fatal(err)
	}
	otherAfter, err := st.GetEndpointRealmPolicy(id, eps[1].ID, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if otherAfter.PolicyGen != otherBefore.PolicyGen || otherAfter.PrimaryRealm != otherBefore.PrimaryRealm {
		t.Fatalf("发生 fan-out: before=%+v after=%+v", otherBefore, otherAfter)
	}
	var enabled int
	if err := st.DB().QueryRow(`SELECT enabled FROM source_host_caps WHERE source_id=? AND host='quay.io'`, id).Scan(&enabled); err != nil {
		t.Fatal(err)
	}
	if enabled != 0 {
		t.Fatalf("disabled Host 被复活")
	}
}

// 只有目标 (endpoint_id,host) 行被删除，其他 Endpoint 不受影响。
func TestREALM_P0_DeleteOnlyTargetRow(t *testing.T) {
	st, id, eps := realmP0Fixture(t)
	ctx := context.Background()
	if err := st.DeleteEndpointRealmPolicy(ctx, id, eps[0].ID, "quay.io"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetEndpointRealmPolicy(id, eps[0].ID, "quay.io"); err == nil {
		t.Fatal("目标行未删除")
	}
	if _, err := st.GetEndpointRealmPolicy(id, eps[1].ID, "quay.io"); err != nil {
		t.Fatalf("非目标 Endpoint 行被连带删除: %v", err)
	}
}

// 代次 CAS：过期 expected_gen 必须冲突且不写入。
func TestREALM_P0_GenConflict(t *testing.T) {
	st, id, eps := realmP0Fixture(t)
	ctx := context.Background()
	p, err := st.GetEndpointRealmPolicy(id, eps[0].ID, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.PutEndpointRealmPolicy(ctx, id, eps[0].ID, "quay.io", "https://quay.io", nil, p.PolicyGen+1, false); err == nil {
		t.Fatal("过期代次应冲突")
	}
	after, _ := st.GetEndpointRealmPolicy(id, eps[0].ID, "quay.io")
	if after.PolicyGen != p.PolicyGen {
		t.Fatalf("冲突请求不应写入: %+v", after)
	}
}

// 退役 Endpoint 拒绝写入。
func TestREALM_P0_RetiredEndpointRejected(t *testing.T) {
	st, id, eps := realmP0Fixture(t)
	if err := st.RetireEndpoint(eps[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.PutEndpointRealmPolicy(context.Background(), id, eps[0].ID, "quay.io", "https://quay.io", nil, -1, false); err == nil {
		t.Fatal("退役 Endpoint 应拒绝写入")
	}
}
