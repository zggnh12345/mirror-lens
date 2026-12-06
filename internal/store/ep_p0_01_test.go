package store_test

import (
	"path/filepath"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

func p0_1Source(t *testing.T, st *store.Store) int64 {
	t.Helper()
	id, err := st.AddSource(store.Source{
		Name: "p0-1", BaseURL: "https://p01.example", Status: "usable", Enabled: true,
		DockerCap: 1, GithubCap: 1, GitCap: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// 零 Endpoint：候选为空，路由解析失败关闭，绝不回退 base_url。
func TestEP_P0_01_NoEndpointNotRoutable(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "p01a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	id := p0_1Source(t, st)
	if _, err := st.DB().Exec(`DELETE FROM source_endpoints WHERE node_id=?`, id); err != nil {
		t.Fatal(err)
	}
	cands, err := st.SourceCandidates("docker")
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) != 0 {
		t.Fatalf("zero endpoint must not be candidate: %+v", cands)
	}
	if origin, ok, err := st.SourceRouteOrigin(id); err != nil || ok {
		t.Fatalf("route must fail closed: origin=%q ok=%v err=%v", origin, ok, err)
	}
}

// 全部 disabled：候选为空；重新启用后才可路由。
func TestEP_P0_01_AllDisabledNotRoutable(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "p01b.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	id := p0_1Source(t, st)
	eps, err := st.ListEndpoints(id)
	if err != nil || len(eps) == 0 {
		t.Fatalf("fixture endpoints: %v len=%d", err, len(eps))
	}
	for _, ep := range eps {
		if err := st.SetEndpointEnabled(ep.ID, false); err != nil {
			t.Fatal(err)
		}
	}
	cands, err := st.SourceCandidates("docker")
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) != 0 {
		t.Fatalf("all disabled must not be candidate: %+v", cands)
	}
	if _, ok, err := st.SourceRouteOrigin(id); err != nil || ok {
		t.Fatalf("route must fail closed: ok=%v err=%v", ok, err)
	}
	if err := st.SetEndpointEnabled(eps[0].ID, true); err != nil {
		t.Fatal(err)
	}
	if origin, ok, err := st.SourceRouteOrigin(id); err != nil || !ok || origin == "" {
		t.Fatalf("re-enabled endpoint must route: origin=%q ok=%v err=%v", origin, ok, err)
	}
}

// disabled 的 preferred Endpoint 不参与选择；enabled 的次选 Endpoint 生效。
func TestEP_P0_01_DisabledPreferredIgnored(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "p01c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	id := p0_1Source(t, st)
	e1, err := st.AddEndpoint(id, "https://preferred.example", "")
	if err != nil {
		t.Fatal(err)
	}
	e2, err := st.AddEndpoint(id, "https://fallback.example", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetEndpointPreferred(e1, true); err != nil {
		t.Fatal(err)
	}
	all, err := st.ListEndpoints(id)
	if err != nil {
		t.Fatal(err)
	}
	for _, ep := range all {
		if ep.ID == e2 {
			continue
		}
		if err := st.SetEndpointEnabled(ep.ID, false); err != nil {
			t.Fatal(err)
		}
	}
	origin, ok, err := st.SourceRouteOrigin(id)
	if err != nil || !ok {
		t.Fatalf("route: %q %v %v", origin, ok, err)
	}
	if origin != "https://fallback.example:443" {
		t.Fatalf("disabled preferred must be ignored: got %q", origin)
	}
	ep2, _ := st.GetEndpoint(e2)
	if ep2 == nil {
		t.Fatal("fixture")
	}
}
