package store_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

func epP1Store(t *testing.T) (*store.Store, int64) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "ep-p1.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	id, err := st.AddSource(store.Source{
		Name: "ep-p1", BaseURL: "https://ep-p1.example", Status: "usable", Enabled: true,
		DockerCap: 1, GithubCap: 1, GitCap: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	return st, id
}

func TestEP_P1_01_EndpointRejectsFakeIPLiteral(t *testing.T) {
	st, id := epP1Store(t)
	for _, u := range []string{"https://198.18.0.4:443", "https://[fc00::1]:443", "https://[fc00:3fff::1]:443"} {
		if _, err := st.AddEndpoint(id, u, ""); !errors.Is(err, store.ErrEndpointInvalid) {
			t.Fatalf("%s 必须拒绝 FakeIP 字面量，得到 %v", u, err)
		}
	}
	if _, err := st.AddEndpoint(id, "https://ok.example:443", ""); err != nil {
		t.Fatalf("普通域名应允许: %v", err)
	}
}

func TestEP_P1_02_QuotaExcludesTombstone(t *testing.T) {
	st, id := epP1Store(t)
	eps, err := st.ListEndpoints(id)
	if err != nil || len(eps) != 1 {
		t.Fatalf("fixture: %v %d", err, len(eps))
	}
	// 当前 1 个，再补到 16。
	for i := len(eps); i < store.MaxEndpointsPerNode; i++ {
		if _, err := st.AddEndpoint(id, "https://q"+string(rune('a'+i))+".example:443", ""); err != nil {
			t.Fatalf("add %d: %v", i, err)
		}
	}
	if _, err := st.AddEndpoint(id, "https://over.example:443", ""); !errors.Is(err, store.ErrEndpointQuota) {
		t.Fatalf("配额应满，得到 %v", err)
	}
	if err := st.RetireEndpoint(eps[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddEndpoint(id, "https://after-retire.example:443", ""); err != nil {
		t.Fatalf("tombstone 不应占配额: %v", err)
	}
}

func TestEP_P1_10_EnableRetiredRejected(t *testing.T) {
	st, id := epP1Store(t)
	eps, _ := st.ListEndpoints(id)
	if err := st.RetireEndpoint(eps[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := st.SetEndpointEnabled(eps[0].ID, true); !errors.Is(err, store.ErrEndpointNotFound) {
		t.Fatalf("退役行不可重新启用，得到 %v", err)
	}
}

func TestEP_P1_10_BatchUpdateCannotReviveRetired(t *testing.T) {
	st, id := epP1Store(t)
	eps, _ := st.ListEndpoints(id)
	origin := eps[0].Origin
	if err := st.RetireEndpoint(eps[0].ID); err != nil {
		t.Fatal(err)
	}
	trueVal := true
	_, err := st.BatchUpdateEndpoints(id, []store.EndpointUpdate{{ID: eps[0].ID, URL: origin, Enabled: &trueVal, Preferred: &trueVal}}, false)
	if !errors.Is(err, store.ErrEndpointNotFound) {
		t.Fatalf("批量更新不得复活 tombstone，得到 %v", err)
	}
}

func TestEP_P1_08_BatchSwapRetiresThenInserts(t *testing.T) {
	st, id := epP1Store(t)
	eps, _ := st.ListEndpoints(id)
	first := eps[0].Origin
	if _, err := st.AddEndpoint(id, "https://second.example:443", ""); err != nil {
		t.Fatal(err)
	}
	trueVal := true
	falseVal := false
	got, err := st.BatchUpdateEndpoints(id, []store.EndpointUpdate{
		{URL: "https://second.example:443", Enabled: &trueVal, Preferred: &trueVal},
		{URL: first, Enabled: &trueVal, Preferred: &falseVal},
	}, false)
	if err != nil {
		t.Fatalf("批量互换地址应成功: %v", err)
	}
	active := 0
	for _, e := range got.Endpoints {
		if e.Enabled {
			active++
		}
	}
	if active != 2 {
		t.Fatalf("应保留两个新活跃 Endpoint，得到 %d", active)
	}
}

func TestEP_P1_08_EmptyRequiresConfirm(t *testing.T) {
	st, id := epP1Store(t)
	if _, err := st.BatchUpdateEndpoints(id, nil, false); !errors.Is(err, store.ErrEndpointRetireAllConfirm) {
		t.Fatalf("空集合必须要求确认，得到 %v", err)
	}
	got, err := st.BatchUpdateEndpoints(id, nil, true)
	if err != nil {
		t.Fatalf("确认后应退役全部: %v", err)
	}
	for _, e := range got.Endpoints {
		if e.Enabled {
			t.Fatalf("仍有启用 Endpoint: %+v", e)
		}
	}
	if _, ok, err := st.SourceRouteOrigin(id); err != nil || ok {
		t.Fatalf("全部退役后必须不可路由: ok=%v err=%v", ok, err)
	}
}

func TestEP_P1_08_IdentityChangeRejected(t *testing.T) {
	st, id := epP1Store(t)
	eps, _ := st.ListEndpoints(id)
	trueVal := true
	falseVal := false
	if _, err := st.BatchUpdateEndpoints(id, []store.EndpointUpdate{{ID: eps[0].ID, URL: "https://changed.example:443", Enabled: &trueVal, Preferred: &falseVal}}, false); !errors.Is(err, store.ErrEndpointIdentityChange) {
		t.Fatalf("同 ID 改 Origin 必须拒绝，得到 %v", err)
	}
}
