package store

import (
	"testing"
)

func seedEndpointHealth(t *testing.T, s *Store, node int64, ep Endpoint, fails int, okAt int64, checkOK bool, latencyMS, httpCode, certDays int, tlsOK bool, errText string) {
	t.Helper()
	ts := int64(1000) + ep.ID
	if _, err := s.db.Exec(`INSERT INTO source_health_scope
		(source_id, endpoint_id, family, scope, gen, fails, ok_at, last_at)
		VALUES (?,?,?,?,?,?,?,?)`,
		node, ep.ID, "registry", "endpoint:"+ep.Origin, ep.Gen, fails, okAt, ts); err != nil {
		t.Fatal(err)
	}
	ok := 0
	if checkOK {
		ok = 1
	}
	tls := 0
	if tlsOK {
		tls = 1
	}
	if _, err := s.db.Exec(`INSERT INTO checks
		(source_id, endpoint_id, kind, ts, tier, ok, latency_ms, tls_ok, cert_days, http_code, error)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		node, ep.ID, "registry", ts, 1, ok, latencyMS, tls, certDays, httpCode, errText); err != nil {
		t.Fatal(err)
	}
}

func resetEndpointHealth(t *testing.T, s *Store, ep Endpoint) {
	t.Helper()
	if _, err := s.db.Exec(`DELETE FROM source_health_scope WHERE endpoint_id=?`, ep.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DELETE FROM checks WHERE endpoint_id=?`, ep.ID); err != nil {
		t.Fatal(err)
	}
}

func clearInitialEndpoints(t *testing.T, s *Store, node int64) {
	t.Helper()
	if _, err := s.db.Exec(`DELETE FROM source_endpoints WHERE node_id=?`, node); err != nil {
		t.Fatal(err)
	}
}

// TestT86_EndpointDiagnosticIndependent 证明同一 Node 下每个 Endpoint 的
// 诊断彼此独立：A 连续失败、B 正常时，不能把 A 的失败算到 B，也不能把
// B 的成功掩盖 A 的失败（T86）。
func TestT86_EndpointDiagnosticIndependent(t *testing.T) {
	s := openEndpointStore(t)
	node := seedNode(t, s, "https://node.example/")
	clearInitialEndpoints(t, s, node)
	aID, err := s.AddEndpoint(node, "https://a.example/", "")
	if err != nil {
		t.Fatal(err)
	}
	bID, err := s.AddEndpoint(node, "https://b.example/", "")
	if err != nil {
		t.Fatal(err)
	}
	a, _ := s.GetEndpoint(aID)
	b, _ := s.GetEndpoint(bID)
	seedEndpointHealth(t, s, node, *a, HealthFails, 0, false, 120, 503, 0, true, "a failed")
	seedEndpointHealth(t, s, node, *b, 0, 1000+b.ID, true, 20, 200, 30, true, "")

	eps, err := s.ListEndpoints(node)
	if err != nil {
		t.Fatal(err)
	}
	got := map[int64]Endpoint{}
	for _, e := range eps {
		got[e.ID] = e
	}
	ea, eb := got[aID], got[bID]
	if ea.Health != "error" || ea.Fails != HealthFails || ea.ErrorText != "a failed" {
		t.Fatalf("A 诊断错误: health=%q fails=%d error=%q", ea.Health, ea.Fails, ea.ErrorText)
	}
	if eb.Health != "ok" || eb.Fails != 0 || eb.LatencyMS != 20 || eb.CertDays != 30 || eb.HTTPCode != 200 {
		t.Fatalf("B 诊断错误: %+v", eb)
	}
	if eb.ErrorText != "" {
		t.Fatalf("B 不应继承 A 的错误: %q", eb.ErrorText)
	}
	agg, err := s.NodeAggregate(node)
	if err != nil {
		t.Fatal(err)
	}
	if agg != "partial" {
		t.Fatalf("一好一坏应聚合为 partial，实际 %q", agg)
	}
	diag, err := s.EndpointDiagnostic(node, aID)
	if err != nil {
		t.Fatal(err)
	}
	if diag.Health != "error" || diag.Fails != HealthFails {
		t.Fatalf("EndpointDiagnostic 与列表不一致: %+v", diag)
	}
}

// TestT112_NodeAggregateTruthTable 逐项验证 Node 五态聚合真值表。
func TestT112_NodeAggregateTruthTable(t *testing.T) {
	s := openEndpointStore(t)
	node := seedNode(t, s, "https://truth.example/")
	clearInitialEndpoints(t, s, node)

	check := func(want, when string) {
		t.Helper()
		got, err := s.NodeAggregate(node)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("%s：期望 %s，实际 %s", when, want, got)
		}
	}

	check("unknown", "零 Endpoint")

	aID, err := s.AddEndpoint(node, "https://a.example/", "")
	if err != nil {
		t.Fatal(err)
	}
	a, _ := s.GetEndpoint(aID)
	check("unknown", "有 Endpoint 但无探测证据")

	seedEndpointHealth(t, s, node, *a, HealthFails, 0, false, 50, 502, 0, true, "down")
	check("abnormal", "全部 enabled Endpoint 失败")

	resetEndpointHealth(t, s, *a)
	bID, err := s.AddEndpoint(node, "https://b.example/", "")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := s.GetEndpoint(bID)
	seedEndpointHealth(t, s, node, *a, 0, 1000+a.ID, true, 10, 200, 40, true, "")
	seedEndpointHealth(t, s, node, *b, HealthFails, 0, false, 80, 500, 0, true, "down")
	check("partial", "一好一坏")

	resetEndpointHealth(t, s, *b)
	seedEndpointHealth(t, s, node, *b, 0, 1000+b.ID, true, 20, 200, 40, true, "")
	check("available", "全部 ok")

	if err := s.SetEndpointEnabled(aID, false); err != nil {
		t.Fatal(err)
	}
	if err := s.SetEndpointEnabled(bID, false); err != nil {
		t.Fatal(err)
	}
	check("disabled", "全部 Endpoint 停用")

	if err := s.SetEndpointEnabled(aID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE sources SET enabled=0 WHERE id=?`, node); err != nil {
		t.Fatal(err)
	}
	check("disabled", "Node 停用")
}

// TestT86_NoProbeIsUnknownNotOK 证明缺少观测时不得伪造成成功。
func TestT86_NoProbeIsUnknownNotOK(t *testing.T) {
	s := openEndpointStore(t)
	node := seedNode(t, s, "https://unknown.example/")
	id, err := s.AddEndpoint(node, "https://only.example/", "")
	if err != nil {
		t.Fatal(err)
	}
	ep, err := s.EndpointDiagnostic(node, id)
	if err != nil {
		t.Fatal(err)
	}
	if ep.Health != "unknown" || ep.Fails != 0 {
		t.Fatalf("无探测证据应为 unknown，实际 %+v", ep)
	}
	agg, err := s.NodeAggregate(node)
	if err != nil {
		t.Fatal(err)
	}
	if agg != "unknown" {
		t.Fatalf("无探测证据的 Node 应为 unknown，实际 %q", agg)
	}
}
