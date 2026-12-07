package store

import "testing"

// EP-P2-05：G0 把“按 preferred 升序”的注释误读为比较器语义。
// 实际比较器是 preferred-first（true 在前），再按 ID 升序。
func TestEP_P2_05_SelectEndpointReturnsPreferredFirst(t *testing.T) {
	s := openEndpointStore(t)
	n, e1 := seedEndpointNode(t, s, "https://n1.example.org")
	e2, err := s.AddEndpoint(n, "https://n2.example.org", "")
	if err != nil {
		t.Fatalf("add e2: %v", err)
	}
	if err := s.SetEndpointPreferred(e1, false); err != nil {
		t.Fatalf("clear e1: %v", err)
	}
	if err := s.SetEndpointPreferred(e2, true); err != nil {
		t.Fatalf("prefer e2: %v", err)
	}
	eps, err := s.NodeEndpoints(n)
	if err != nil || len(eps) == 0 {
		t.Fatalf("NodeEndpoints: %v %+v", err, eps)
	}
	if eps[0].ID != e2 {
		t.Fatalf("NodeEndpoints 首项必须 preferred，得到 id=%d want %d", eps[0].ID, e2)
	}
	sel, err := s.SelectEndpoint(n)
	if err != nil || sel.ID != e2 {
		t.Fatalf("SelectEndpoint 必须返回 preferred，得到 id=%d err=%v want %d", sel.ID, err, e2)
	}
}

func TestEP_P2_05_NoPreferredFallsBackToSmallestID(t *testing.T) {
	s := openEndpointStore(t)
	n, e1 := seedEndpointNode(t, s, "https://n1.example.org")
	if _, err := s.AddEndpoint(n, "https://n2.example.org", ""); err != nil {
		t.Fatalf("add e2: %v", err)
	}
	if err := s.SetEndpointPreferred(e1, false); err != nil {
		t.Fatalf("clear e1: %v", err)
	}
	eps, err := s.NodeEndpoints(n)
	if err != nil || len(eps) == 0 {
		t.Fatalf("NodeEndpoints: %v %+v", err, eps)
	}
	if eps[0].ID != e1 {
		t.Fatalf("无 preferred 时首项应为最小 ID，得到 %d want %d", eps[0].ID, e1)
	}
	sel, err := s.SelectEndpoint(n)
	if err != nil || sel.ID != e1 {
		t.Fatalf("无 preferred 时应选最小 ID，得到 %d err=%v want %d", sel.ID, err, e1)
	}
}
