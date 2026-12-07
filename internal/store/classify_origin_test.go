package store

import (
	"context"
	"errors"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

func TestClassifyEndpointOriginLifecycleStates(t *testing.T) {
	s := openEndpointStore(t)
	node := seedNode(t, s, "https://seed.example/")
	id, err := s.AddEndpoint(node, "https://a.example/", "")
	if err != nil {
		t.Fatal(err)
	}
	pol := NewStorePolicy(s)

	m, err := pol.ClassifyEndpointOrigin(context.Background(), node, "https://a.example:443")
	if err != nil || m.State != EndpointOriginActive || m.EndpointID != id {
		t.Fatalf("Active: %+v err=%v", m, err)
	}

	if err := s.SetEndpointEnabled(id, false); err != nil {
		t.Fatal(err)
	}
	if m, err = pol.ClassifyEndpointOrigin(context.Background(), node, "https://a.example:443"); err != nil || m.State != EndpointOriginDisabled {
		t.Fatalf("Disabled: %+v err=%v", m, err)
	}

	if err := s.RetireEndpoint(id); err != nil {
		t.Fatal(err)
	}
	if m, err = pol.ClassifyEndpointOrigin(context.Background(), node, "https://a.example:443"); err != nil || m.State != EndpointOriginRetired {
		t.Fatalf("Retired: %+v err=%v", m, err)
	}

	if _, err := s.AddEndpoint(node, "https://a.example/", ""); err != nil {
		t.Fatalf("退役后同 Origin 应可重新登记: %v", err)
	}
	if m, err = pol.ClassifyEndpointOrigin(context.Background(), node, "https://a.example:443"); err != nil || m.State != EndpointOriginActive {
		t.Fatalf("Active 必须优先于同 Origin tombstone: %+v err=%v", m, err)
	}
}

func TestClassifyEndpointOriginUnknownAndScope(t *testing.T) {
	s := openEndpointStore(t)
	node := seedNode(t, s, "https://seed.example/")
	pol := NewStorePolicy(s)

	m, err := pol.ClassifyEndpointOrigin(context.Background(), node, "https://absent.example:443")
	if err != nil || m.State != EndpointOriginUnknown || m.EndpointID != 0 {
		t.Fatalf("未登记 Origin 应为 Unknown: %+v err=%v", m, err)
	}
	if _, err := pol.ClassifyEndpointOrigin(context.Background(), 0, "https://a.example:443"); !errors.Is(err, v2auth.ErrPolicyMissing) {
		t.Fatalf("sourceID=0 必须拒绝，得到 %v", err)
	}
	if _, err := pol.ClassifyEndpointOrigin(context.Background(), node, "not-an-origin"); !errors.Is(err, v2auth.ErrPolicyMissing) {
		t.Fatalf("非法 Origin 必须拒绝，得到 %v", err)
	}
}

func TestClassifyEndpointOriginNodeIsolation(t *testing.T) {
	s := openEndpointStore(t)
	a := seedNode(t, s, "https://a-seed.example/")
	b := seedNode(t, s, "https://b-seed.example/")
	if _, err := s.AddEndpoint(a, "https://only-a.example/", ""); err != nil {
		t.Fatal(err)
	}
	pol := NewStorePolicy(s)
	m, err := pol.ClassifyEndpointOrigin(context.Background(), b, "https://only-a.example:443")
	if err != nil || m.State != EndpointOriginUnknown || m.EndpointID != 0 {
		t.Fatalf("跨 Node 不得命中他人 Endpoint: %+v err=%v", m, err)
	}
}
