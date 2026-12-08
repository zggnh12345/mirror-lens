package v2auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
)

type p110Policy struct {
	aURL       string
	targetURL  string
	targetSeen *url.URL
	resolveHit int32
	targetHit  int32
	withTarget bool
}

func (p *p110Policy) Resolve(_ context.Context, sourceID int64, host string) (PolicySnapshot, error) {
	atomic.AddInt32(&p.resolveHit, 1)
	return PolicySnapshot{SourceID: sourceID, LogicalHost: host, Realms: []string{p.aURL}}, nil
}

func (p *p110Policy) ResolveTarget(_ context.Context, sourceID int64, host string, target *url.URL) (PolicySnapshot, error) {
	atomic.AddInt32(&p.targetHit, 1)
	p.targetSeen = target
	if !p.withTarget {
		return PolicySnapshot{}, ErrPolicyMissing
	}
	return PolicySnapshot{SourceID: sourceID, LogicalHost: host, Realms: []string{p.targetURL}}, nil
}

func p110Server(t *testing.T, hits *int32) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"token":"tok"}`))
		default:
			atomic.AddInt32(hits, 1)
			if r.Header.Get("Authorization") != "Bearer tok" {
				w.Header().Set("Www-Authenticate", `Bearer realm="`+srv.URL+`/token",service="test"`)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.WriteHeader(http.StatusOK)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// G0-REALM-P1-10：候选源必须按实际请求目标解析策略，不能回退 Node 摘要。
func TestREALM_P1_10_AuthenticatorDoUsesTargetForCandidate(t *testing.T) {
	var hits int32
	srv := p110Server(t, &hits)
	p := &p110Policy{aURL: "https://node-summary.invalid", targetURL: srv.URL, withTarget: true}
	a := NewWithResolver(srv.Client(), p)
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v2/", nil)
	resp, err := a.Do(context.Background(), 77, "127.0.0.1", req, CredentialSnapshot{}, "")
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d，目标 Realm 未被使用", resp.StatusCode)
	}
	if p.targetSeen == nil || p.targetSeen.String() != req.URL.String() {
		t.Fatalf("ResolveTarget 必须收到实际请求 URL，得到 %v", p.targetSeen)
	}
	if atomic.LoadInt32(&p.resolveHit) != 0 || atomic.LoadInt32(&p.targetHit) != 1 {
		t.Fatalf("候选源不得调用 Resolve: resolve=%d target=%d", p.resolveHit, p.targetHit)
	}
}

// 没有 ResolveTarget 能力的解析器必须 fail closed，不发任何请求。
func TestREALM_P1_10_CandidateWithoutTargetResolverFailsClosed(t *testing.T) {
	var hits int32
	srv := p110Server(t, &hits)
	p := &p110Policy{aURL: "https://node-summary.invalid", withTarget: false}
	a := NewWithResolver(srv.Client(), p)
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v2/", nil)
	_, err := a.Do(context.Background(), 77, "127.0.0.1", req, CredentialSnapshot{}, "")
	if !errors.Is(err, ErrPolicyMissing) {
		t.Fatalf("必须 ErrPolicyMissing，得到 %v", err)
	}
	if atomic.LoadInt32(&hits) != 0 {
		t.Fatalf("fail closed 时不得发出任何请求，hits=%d", hits)
	}
}

// 只实现 Resolve 的解析器用于验证候选源不得回退。
type p110ResolveOnly struct {
	aURL       string
	resolveHit int32
}

func (p *p110ResolveOnly) Resolve(_ context.Context, sourceID int64, host string) (PolicySnapshot, error) {
	atomic.AddInt32(&p.resolveHit, 1)
	return PolicySnapshot{SourceID: sourceID, LogicalHost: host, Realms: []string{p.aURL}}, nil
}

// 候选源遇到不支持 ResolveTarget 的解析器必须 fail closed，不得回退 Resolve。
func TestREALM_P1_10_CandidateWithoutTargetCapabilityFailsClosed(t *testing.T) {
	var hits int32
	srv := p110Server(t, &hits)
	p := &p110ResolveOnly{aURL: srv.URL}
	a := NewWithResolver(srv.Client(), p)
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v2/", nil)
	_, err := a.Do(context.Background(), 77, "127.0.0.1", req, CredentialSnapshot{}, "")
	if !errors.Is(err, ErrPolicyMissing) {
		t.Fatalf("缺少 ResolveTarget 能力必须 ErrPolicyMissing，得到 %v", err)
	}
	if atomic.LoadInt32(&p.resolveHit) != 0 {
		t.Fatalf("不得回退 Resolve，resolve=%d", p.resolveHit)
	}
	if atomic.LoadInt32(&hits) != 0 {
		t.Fatalf("fail closed 时不得发出任何请求，hits=%d", hits)
	}
}

// 官方直连（sourceID=0）仍走 Resolve，行为不变。
func TestREALM_P1_10_OfficialStillUsesResolve(t *testing.T) {
	var hits int32
	srv := p110Server(t, &hits)
	p := &p110Policy{aURL: srv.URL, targetURL: srv.URL, withTarget: true}
	a := NewWithResolver(srv.Client(), p)
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v2/", nil)
	resp, err := a.Do(context.Background(), 0, "127.0.0.1", req, CredentialSnapshot{}, "")
	if err != nil {
		t.Fatalf("Do: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || atomic.LoadInt32(&p.resolveHit) != 1 || atomic.LoadInt32(&p.targetHit) != 0 {
		t.Fatalf("官方路径应保持 Resolve: status=%d resolve=%d target=%d", resp.StatusCode, p.resolveHit, p.targetHit)
	}
}
