package store

import (
	"testing"
)

// seedEndpointNode 建一个带初始 Endpoint 的 Node，返回 (nodeID, endpointID)。
func seedEndpointNode(t *testing.T, s *Store, url string) (int64, int64) {
	t.Helper()
	n := seedNode(t, s, url)
	eid, err := s.AddEndpoint(n, url, "")
	if err != nil {
		t.Fatalf("AddEndpoint: %v", err)
	}
	return n, eid
}

func TestListDueEndpointProbes(t *testing.T) {
	s := openEndpointStore(t)
	n, eid := seedEndpointNode(t, s, "https://due.example.org")
	got, err := s.ListDueEndpointProbes(1000)
	if err != nil {
		t.Fatalf("ListDueEndpointProbes: %v", err)
	}
	found := false
	for _, x := range got {
		if x.EndpointID == eid && x.SourceID == n && x.Gen == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("due endpoint not listed: %+v", got)
	}
	// 成功探测（fails=0, ok_at>0, 近 24h）后不再到期。
	if _, err := s.CommitEndpointProbe(EndpointProbeCommit{NodeID: n, EndpointID: eid, Gen: 1, OK: true, At: 1000}); err != nil {
		t.Fatalf("commit: %v", err)
	}
	got2, err := s.ListDueEndpointProbes(2000)
	if err != nil {
		t.Fatalf("ListDue after ok: %v", err)
	}
	for _, x := range got2 {
		if x.EndpointID == eid {
			t.Fatalf("healthy endpoint still due: %+v", x)
		}
	}
}

func TestCommitEndpointProbeSuccess(t *testing.T) {
	s := openEndpointStore(t)
	n, eid := seedEndpointNode(t, s, "https://a.example.org")
	res, err := s.CommitEndpointProbe(EndpointProbeCommit{
		NodeID: n, EndpointID: eid, Gen: 1, OK: true, At: 100, TLSOK: true, CertDays: 30,
	})
	if err != nil || res != EndpointProbeCommitted {
		t.Fatalf("commit: res=%v err=%v", res, err)
	}
	// checks.endpoint_id 归属（T96）。
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM checks WHERE source_id=? AND endpoint_id=?`, n, eid).Scan(&count); err != nil || count != 1 {
		t.Fatalf("checks endpoint_id: count=%d err=%v", count, err)
	}
	// health_scope 带 endpoint_id 与 gen。
	var fails, gen int
	if err := s.db.QueryRow(`SELECT fails, gen FROM source_health_scope WHERE source_id=? AND endpoint_id=?`, n, eid).Scan(&fails, &gen); err != nil || fails != 0 || gen != 1 {
		t.Fatalf("health scope: fails=%d gen=%d err=%v", fails, gen, err)
	}
}

func TestCommitEndpointProbeRejectsStaleGenAfterBump(t *testing.T) {
	// T43：gen 失效拒绝旧任务。
	s := openEndpointStore(t)
	n, eid := seedEndpointNode(t, s, "https://b.example.org")
	if err := s.BumpEndpointGen(eid, 1); err != nil {
		t.Fatalf("bump: %v", err)
	}
	res, err := s.CommitEndpointProbe(EndpointProbeCommit{NodeID: n, EndpointID: eid, Gen: 1, OK: true, At: 100})
	if err != nil || res != EndpointProbeStaleGen {
		t.Fatalf("stale gen should reject: res=%v err=%v", res, err)
	}
	var count int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM checks WHERE endpoint_id=?`, eid).Scan(&count)
	if count != 0 {
		t.Fatalf("stale gen wrote %d checks", count)
	}
}

func TestCommitEndpointProbeRejectsRetiredEndpoint(t *testing.T) {
	// T45：删除/退役后迟到结果拒绝写入。
	s := openEndpointStore(t)
	n, eid := seedEndpointNode(t, s, "https://c.example.org")
	if err := s.RetireEndpoint(eid); err != nil {
		t.Fatalf("retire: %v", err)
	}
	res, err := s.CommitEndpointProbe(EndpointProbeCommit{NodeID: n, EndpointID: eid, Gen: 1, OK: true, At: 100})
	if err != nil || res != EndpointProbeUnavailable {
		t.Fatalf("retired should reject: res=%v err=%v", res, err)
	}
}

func TestCommitEndpointProbeRejectsModifiedOriginOldGen(t *testing.T) {
	// T47：修改后旧 Origin 结果拒绝（修改=bump gen，旧票据 gen 失效）。
	s := openEndpointStore(t)
	n, eid := seedEndpointNode(t, s, "https://d.example.org")
	newID, err := s.AddEndpoint(n, "https://d2.example.org", "")
	if err != nil {
		t.Fatalf("add new endpoint: %v", err)
	}
	// 旧 Endpoint 退役（gen 2），新 Endpoint gen 1；旧票据 (eid,1) 必须拒绝。
	if err := s.RetireEndpoint(eid); err != nil {
		t.Fatalf("retire old: %v", err)
	}
	res, err := s.CommitEndpointProbe(EndpointProbeCommit{NodeID: n, EndpointID: eid, Gen: 1, OK: true, At: 100})
	if err != nil || res != EndpointProbeUnavailable {
		t.Fatalf("old origin stale: res=%v err=%v", res, err)
	}
	// 新 Endpoint 用自己 gen=1 可正常写。
	res2, err := s.CommitEndpointProbe(EndpointProbeCommit{NodeID: n, EndpointID: newID, Gen: 1, OK: true, At: 101})
	if err != nil || res2 != EndpointProbeCommitted {
		t.Fatalf("new endpoint commit: res=%v err=%v", res2, err)
	}
}

func TestCommitEndpointProbeTwoEndpointsDistinct(t *testing.T) {
	// T96：两个 Endpoint 探测历史可区分，不串写。
	s := openEndpointStore(t)
	n, e1 := seedEndpointNode(t, s, "https://e1.example.org")
	e2, err := s.AddEndpoint(n, "https://e2.example.org", "")
	if err != nil {
		t.Fatalf("add e2: %v", err)
	}
	for _, id := range []int64{e1, e2} {
		if _, err := s.CommitEndpointProbe(EndpointProbeCommit{NodeID: n, EndpointID: id, Gen: 1, OK: true, At: 200, TLSOK: true}); err != nil {
			t.Fatalf("commit %d: %v", id, err)
		}
	}
	var c1, c2 int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM checks WHERE endpoint_id=?`, e1).Scan(&c1)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM checks WHERE endpoint_id=?`, e2).Scan(&c2)
	if c1 != 1 || c2 != 1 {
		t.Fatalf("endpoint checks not distinct: e1=%d e2=%d", c1, c2)
	}
}
