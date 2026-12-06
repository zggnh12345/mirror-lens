package store_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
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

// P1-01：首选 Endpoint 无策略时不得跨行回退到其他 Endpoint 的策略。
func TestREALM_P1_01_NoFallbackFromPreferred(t *testing.T) {
	st, id, eps := realmP0Fixture(t)
	preferred := eps[0]
	if !preferred.Preferred {
		t.Fatalf("fixture 第一个 Endpoint 应为 preferred: %+v", preferred)
	}
	if _, err := st.DB().Exec(`DELETE FROM source_realm_policy WHERE endpoint_id=? AND host='quay.io'`, preferred.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.PutEndpointRealmPolicy(context.Background(), id, eps[1].ID, "quay.io", "https://quay.io", nil, -1, false); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetRealmPolicy(id, "quay.io"); !errors.Is(err, v2auth.ErrPolicyMissing) {
		t.Fatalf("首选缺策略必须 missing，不得回退其他行，得到 %v", err)
	}
}

// P1-02：Host 级策略写入不得 fan-out 到退役 Endpoint。
func TestREALM_P1_02_NoFanoutToRetired(t *testing.T) {
	st, id, eps := realmP0Fixture(t)
	retired := eps[1]
	if err := st.RetireEndpoint(retired.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSourceHost(id, "lscr.io", "https://ghcr.io", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetEndpointRealmPolicy(id, retired.ID, "lscr.io"); !errors.Is(err, store.ErrRealmEndpointRetired) {
		t.Fatalf("退役 Endpoint 读取应为 ErrRealmEndpointRetired，得到 %v", err)
	}
}

// REALM-GET：跨 Node 读取必须拒绝，不能靠 API 前置校验作为唯一防线。
func TestREALM_GET_CrossNodeRejected(t *testing.T) {
	st, id, eps := realmP0Fixture(t)
	otherID, err := st.AddSource(store.Source{
		Name: "other", BaseURL: "https://other.example", Status: "usable", Enabled: true,
		RepoHost: "quay.io",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetEndpointRealmPolicy(otherID, eps[0].ID, "quay.io"); !errors.Is(err, store.ErrEndpointNotFound) {
		t.Fatalf("跨 Node GET 应 ErrEndpointNotFound，得到 %v", err)
	}
	if _, err := st.GetEndpointRealmPolicy(id+9999, eps[0].ID, "quay.io"); !errors.Is(err, store.ErrSourceNotFound) {
		t.Fatalf("不存在 Node GET 应 ErrSourceNotFound，得到 %v", err)
	}
}
