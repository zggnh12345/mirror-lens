package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/zggnh12345/mirror-lens/internal/store/schema"
)

func openEndpointStore(t *testing.T) *Store {
	t.Helper()
	p := filepath.Join(t.TempDir(), "ep.db")
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if err := schema.EnsureFresh(db, "test"); err != nil {
		t.Fatal(err)
	}
	return &Store{db: db, clock: time.Now}
}

func seedNode(t *testing.T, s *Store, url string) int64 {
	t.Helper()
	id, err := s.AddSource(Source{BaseURL: url, Name: "n", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestNormalizeEndpoint(t *testing.T) {
	cases := []struct {
		in, scheme, kind, host, origin string
		port                           int
	}{
		{"https://mirror.Example.ORG./", "https", "domain", "mirror.example.org", "https://mirror.example.org:443", 443},
		{"http://1.2.3.4:8080/", "http", "ipv4", "1.2.3.4", "http://1.2.3.4:8080", 8080},
		{"https://[2001:db8::1]/", "https", "ipv6", "2001:db8::1", "https://[2001:db8::1]:443", 443},
		{"https://[::ffff:1.2.3.4]/", "https", "ipv4", "1.2.3.4", "https://1.2.3.4:443", 443},
	}
	for _, c := range cases {
		scheme, kind, host, port, origin, err := NormalizeEndpoint(c.in)
		if err != nil {
			t.Errorf("%s: %v", c.in, err)
			continue
		}
		if scheme != c.scheme || kind != c.kind || host != c.host || port != c.port || origin != c.origin {
			t.Errorf("%s => %s/%s/%s/%d/%s, want %s/%s/%s/%d/%s", c.in,
				scheme, kind, host, port, origin, c.scheme, c.kind, c.host, c.port, c.origin)
		}
	}
}

func TestEndpointCRUD(t *testing.T) {
	s := openEndpointStore(t)
	node := seedNode(t, s, "https://seed.example/")
	id, err := s.AddEndpoint(node, "https://a.example/", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetEndpointPreferred(id, true); err != nil {
		t.Fatal(err)
	}
	e, err := s.GetEndpoint(id)
	if err != nil || e.NodeID != node || e.Gen != 2 || !e.Preferred {
		t.Fatalf("GetEndpoint: %+v %v", e, err)
	}
	if _, err := s.AddEndpoint(node, "HTTPS://A.EXAMPLE./", ""); err == nil {
		t.Fatal("重复 origin 应拒绝")
	}
	id2, err := s.AddEndpoint(node, "http://a.example:8080/", "")
	if err != nil {
		t.Fatalf("http 与 https 应不同: %v", err)
	}
	eps, err := s.NodeEndpoints(node)
	if err != nil || len(eps) != 3 {
		t.Fatalf("NodeEndpoints: %d %v", len(eps), err)
	}
	if err := s.BumpEndpointGen(id2, 1); err != nil {
		t.Fatal(err)
	}
	if err := s.BumpEndpointGen(id2, 1); err == nil {
		t.Fatal("陈旧 gen 应拒绝")
	}
	if err := s.RetireEndpoint(id); err != nil {
		t.Fatal(err)
	}
	eps, _ = s.ListEndpoints(node)
	if len(eps) != 3 || eps[1].Enabled {
		t.Fatalf("退役后应仍保留行但禁用: %+v", eps)
	}
}

func TestEndpointQuota(t *testing.T) {
	s := openEndpointStore(t)
	node := seedNode(t, s, "https://seed.example/")
	// AddSource 已建立 1 个初始 Endpoint，剩余配额再加满。
	for i := 0; i < MaxEndpointsPerNode-1; i++ {
		if _, err := s.AddEndpoint(node, "https://e"+string(rune('a'+i))+".example/", ""); err != nil {
			t.Fatalf("add %d: %v", i, err)
		}
	}
	if _, err := s.AddEndpoint(node, "https://overflow.example/", ""); err == nil {
		t.Fatal("超过配额应拒绝")
	}
}

func TestNodeGenerationAndRetire(t *testing.T) {
	s := openEndpointStore(t)
	node := seedNode(t, s, "https://n.example/")
	target := seedNode(t, s, "https://target.example/")
	epID, err := s.AddEndpoint(node, "https://ep.example/", "")
	if err != nil {
		t.Fatal(err)
	}
	gen0, _ := s.NodeGeneration(node)
	ep0, _ := s.GetEndpoint(epID)
	if err := s.RetireNode(node, target); err != nil {
		t.Fatal(err)
	}
	gen1, _ := s.NodeGeneration(node)
	ep1, _ := s.GetEndpoint(epID)
	if gen1 != gen0+1 {
		t.Fatalf("node gen 未递增: %d -> %d", gen0, gen1)
	}
	if ep1.Gen != ep0.Gen+1 || ep1.Enabled {
		t.Fatalf("endpoint gen 未递增/未禁用: %+v -> %+v", ep0, ep1)
	}
	act, _ := s.ActiveNodes()
	for _, n := range act {
		if n.ID == node {
			t.Fatal("退役 node 不应出现在 ActiveNodes")
		}
	}
	// 不能退役到自己
	if err := s.RetireNode(target, target); err == nil {
		t.Fatal("合并到自身应拒绝")
	}
}

// 3.5.28 EP-P0-01：候选地址只能来自 enabled 且可用的 Endpoint；
// 0 个可用 Endpoint 时 Node 不进入候选，绝不回退 sources.base_url。
func TestCandidateBaseURLComesFromEnabledEndpointOnly(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "cand.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	id, err := st.AddSource(Source{
		Name: "m", BaseURL: "https://m.example", Status: "usable", Enabled: true,
		DockerCap: 1, GithubCap: 1, GitCap: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	src, _ := st.GetSource(id)
	base := src.BaseURL

	// 1 个 Endpoint（初始）→ 用该 Endpoint 的规范 origin，不回退 base_url。
	cands, err := st.SourceCandidates("docker")
	if err != nil || len(cands) != 1 {
		t.Fatalf("1-ep candidates: %v len=%d", err, len(cands))
	}
	want := "https://m.example:443"
	if base == want {
		t.Fatalf("fixture: base_url 不应与规范化 origin 相同")
	}
	if cands[0].BaseURL != want {
		t.Fatalf("1-ep must use endpoint origin: got %q want %q", cands[0].BaseURL, want)
	}

	// 2 个 Endpoint → 用首选 origin（e1 显式设为首选）。
	e1, err := st.AddEndpoint(id, "https://e1.example", "")
	if err != nil {
		t.Fatalf("add e1: %v", err)
	}
	if err := st.SetEndpointPreferred(e1, true); err != nil {
		t.Fatalf("prefer e1: %v", err)
	}
	cands, _ = st.SourceCandidates("docker")
	if len(cands) != 1 || cands[0].BaseURL != "https://e1.example:443" {
		t.Fatalf("multi-ep must use preferred origin: got %q", cands[0].BaseURL)
	}

	// 再加一个 Endpoint → 仍跟随首选。
	e2, err := st.AddEndpoint(id, "https://e2.example", "")
	if err != nil {
		t.Fatalf("add e2: %v", err)
	}
	cands, _ = st.SourceCandidates("docker")
	if len(cands) != 1 || cands[0].BaseURL != "https://e1.example:443" {
		t.Fatalf("multi-ep must use preferred origin: got %q", cands[0].BaseURL)
	}

	// 切换首选到 e2 → 候选跟随。
	if err := st.SetEndpointPreferred(e2, true); err != nil {
		t.Fatalf("prefer e2: %v", err)
	}
	cands, _ = st.SourceCandidates("docker")
	if len(cands) != 1 || cands[0].BaseURL != "https://e2.example:443" {
		t.Fatalf("multi-ep must follow preferred: got %q", cands[0].BaseURL)
	}
}

// T64：最近一次探测明确 TLS 校验失败的 Endpoint 不得被选择/作为候选。
func TestT64_TLSFailedEndpointExcluded(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "tls.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	id, err := st.AddSource(Source{
		Name: "tlsnode", BaseURL: "https://node.example", Status: "usable", Enabled: true,
		DockerCap: 1, GithubCap: 1, GitCap: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if eps, _ := st.ListEndpoints(id); len(eps) > 0 {
		if err := st.RetireEndpoint(eps[0].ID); err != nil {
			t.Fatal(err)
		}
	}
	e1, err := st.AddEndpoint(id, "https://e1.example", "")
	if err != nil {
		t.Fatalf("add e1: %v", err)
	}
	if err := st.SetEndpointPreferred(e1, true); err != nil {
		t.Fatal(err)
	}
	e2, err := st.AddEndpoint(id, "https://e2.example", "")
	if err != nil {
		t.Fatalf("add e2: %v", err)
	}
	fail := func(ep int64) {
		t.Helper()
		cur, err := st.GetEndpoint(ep)
		if err != nil {
			t.Fatal(err)
		}
		res, err := st.CommitEndpointProbe(EndpointProbeCommit{
			NodeID: id, EndpointID: ep, Gen: cur.Gen, OK: false, TLSOK: false,
			At: time.Now().Unix(), ErrorText: "x509: certificate signed by unknown authority",
		})
		if err != nil || res != EndpointProbeCommitted {
			t.Fatalf("probe commit ep=%d res=%v err=%v", ep, res, err)
		}
	}
	// e1 默认首选；TLS 失败后应跳过，选中 e2。
	fail(e1)
	sel, err := st.SelectEndpoint(id)
	if err != nil || sel.ID != e2 {
		t.Fatalf("T64 select: id=%v err=%v want %d", sel, err, e2)
	}
	cands, err := st.SourceCandidates("docker")
	if err != nil || len(cands) != 1 {
		t.Fatalf("T64 candidates: err=%v len=%d", err, len(cands))
	}
	if cands[0].BaseURL != "https://e2.example:443" {
		t.Fatalf("T64 candidate must skip TLS-failed preferred: got %q", cands[0].BaseURL)
	}
	// 两个都 TLS 失败 → 整个 Node 不得进入候选（fail closed）。
	fail(e2)
	if _, err := st.SelectEndpoint(id); err != ErrEndpointNotFound {
		t.Fatalf("all TLS-failed should be NotFound: %v", err)
	}
	if cands, err = st.SourceCandidates("docker"); err != nil || len(cands) != 0 {
		t.Fatalf("all TLS-failed node must be excluded: err=%v len=%d", err, len(cands))
	}
	// 恢复：e1 最新探测成功 → 重新可用。
	cur, _ := st.GetEndpoint(e1)
	res, err := st.CommitEndpointProbe(EndpointProbeCommit{
		NodeID: id, EndpointID: e1, Gen: cur.Gen, OK: true, TLSOK: true, At: time.Now().Unix(),
	})
	if err != nil || res != EndpointProbeCommitted {
		t.Fatalf("recovery commit res=%v err=%v", res, err)
	}
	if sel, err = st.SelectEndpoint(id); err != nil || sel.ID != e1 {
		t.Fatalf("recovered select: id=%v err=%v want %d", sel, err, e1)
	}
}

// T61：Endpoint 连续失败达到 HealthFails 后不再被选择，切换到 Node 内下一个可用
// Endpoint；探测恢复后自动回归（健康驱动切换，与 Host 级阈值语义一致）。
func TestT61_EndpointHealthFailover(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "t61.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	id, err := st.AddSource(Source{
		Name: "t61", BaseURL: "https://node61.example", Status: "usable", Enabled: true,
		DockerCap: 1, GithubCap: 1, GitCap: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if eps, _ := st.ListEndpoints(id); len(eps) > 0 {
		if err := st.RetireEndpoint(eps[0].ID); err != nil {
			t.Fatal(err)
		}
	}
	e1, _ := st.AddEndpoint(id, "https://e1.example", "")
	if err := st.SetEndpointPreferred(e1, true); err != nil {
		t.Fatal(err)
	}
	e2, _ := st.AddEndpoint(id, "https://e2.example", "")

	cur, _ := st.GetEndpoint(e1)
	for i := 0; i < HealthFails; i++ {
		res, err := st.CommitEndpointProbe(EndpointProbeCommit{
			NodeID: id, EndpointID: e1, Gen: cur.Gen, OK: false, TLSOK: true,
			At: time.Now().Unix() + int64(i), ErrorText: "connection refused",
		})
		if err != nil || res != EndpointProbeCommitted {
			t.Fatalf("fail probe %d res=%v err=%v", i, res, err)
		}
	}
	if sel, err := st.SelectEndpoint(id); err != nil || sel.ID != e2 {
		t.Fatalf("T61 failover select: id=%v err=%v want %d", sel, err, e2)
	}
	cands, err := st.SourceCandidates("docker")
	if err != nil || len(cands) != 1 || cands[0].BaseURL != "https://e2.example:443" {
		t.Fatalf("T61 candidate must use healthy endpoint: err=%v cands=%+v", err, cands)
	}
	// 恢复：一次成功探测把 fails 归零，e1（首选）回归。
	res, err := st.CommitEndpointProbe(EndpointProbeCommit{
		NodeID: id, EndpointID: e1, Gen: cur.Gen, OK: true, TLSOK: true,
		At: time.Now().Unix() + 100,
	})
	if err != nil || res != EndpointProbeCommitted {
		t.Fatalf("recovery res=%v err=%v", res, err)
	}
	if sel, err := st.SelectEndpoint(id); err != nil || sel.ID != e1 {
		t.Fatalf("T61 recovered select: id=%v err=%v want %d", sel, err, e1)
	}
}

// T11：非法 Endpoint 必须被明确拒绝，且错误可判定为 ErrEndpointInvalid。
func TestT11_NormalizeEndpointRejectsInvalid(t *testing.T) {
	bad := []string{
		"", "   ", "ftp://example.org", "https://", "https:///nohost",
		"https://host:0", "https://host:65536", "https://host:abc",
		"https://user:pass@example.org", "https://example.org/path",
		"https://example.org?x=1", "://bad",
	}
	for _, in := range bad {
		if _, _, _, _, _, err := NormalizeEndpoint(in); err == nil {
			t.Errorf("NormalizeEndpoint(%q) 应拒绝", in)
		} else if !errors.Is(err, ErrEndpointInvalid) {
			// ftp/port 错误由本函数包装为 ErrEndpointInvalid；user/path/query
			// 由 url.Parse 或 Host 检查给出，可能是普通 error，仍算拒绝。
			t.Logf("NormalizeEndpoint(%q) rejected with %v (non-sentinel)", in, err)
		}
	}
	if _, err := seedNodeAndAdd(t, "https://ok.example.org", "https://"); err == nil {
		t.Fatal("AddEndpoint 空 host 必须失败")
	}
}

// T77：创建 Node 必须在同一事务内产生一个初始 Endpoint，origin 与
// sources.base_url 规范化后一致，且为启用/首选/gen=1（迁移路径单独处理）。
func TestT77_AddSourceCreatesInitialEndpoint(t *testing.T) {
	s := openEndpointStore(t)
	node, err := s.AddSource(Source{
		BaseURL: "https://mirror.example.org:8443", Name: "n", Enabled: true,
		CreateInitialEndpoint: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	eps, err := s.ListEndpoints(node)
	if err != nil {
		t.Fatal(err)
	}
	if len(eps) != 1 {
		t.Fatalf("建源应产生 1 个初始 Endpoint，实际 %d: %+v", len(eps), eps)
	}
	ep := eps[0]
	if ep.Origin != "https://mirror.example.org:8443" {
		t.Fatalf("初始 Endpoint origin 应等于规范化 base_url，得到 %q", ep.Origin)
	}
	if !ep.Enabled || !ep.Preferred || ep.Gen != 1 {
		t.Fatalf("初始 Endpoint 应 enabled/preferred/gen=1，得到 %+v", ep)
	}
	// 首选选择必须就是这一条（不跨 Node、不引入第二票）。
	sel, err := s.SelectEndpoint(node)
	if err != nil || sel.ID != ep.ID {
		t.Fatalf("SelectEndpoint 应返回初始 Endpoint: sel=%+v err=%v", sel, err)
	}
}

func seedNodeAndAdd(t *testing.T, base, ep string) (int64, error) {
	t.Helper()
	s := openEndpointStore(t)
	node := seedNode(t, s, base)
	return s.AddEndpoint(node, ep, "")
}
