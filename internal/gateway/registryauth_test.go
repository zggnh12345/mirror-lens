package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/endpoint"
	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// 全都没过期时也必须封顶：key 带 scope，仓库一多就会无限长。
func TestTokenCacheHardLimit(t *testing.T) {
	c := newTokenCache()
	now := time.Now()
	for i := 0; i < c.max+80; i++ {
		c.mu.Lock()
		c.pruneLocked()
		c.m[tokenKey{Host: fmt.Sprintf("k%d", i)}] = tokenEntry{tok: "t", exp: now.Add(time.Duration(i+1) * time.Hour)}
		c.mu.Unlock()
	}
	if n := len(c.m); n > c.max {
		t.Fatalf("token 缓存应封顶 %d，实际 %d", c.max, n)
	}
	// 淘汰的是最早到期的那批，最新写入的必须还在。
	if _, ok := c.m[tokenKey{Host: "k0"}]; ok {
		t.Fatal("最早到期的条目应被淘汰")
	}
	if _, ok := c.m[tokenKey{Host: fmt.Sprintf("k%d", c.max+79)}]; !ok {
		t.Fatal("最新写入的条目不该被淘汰")
	}
}

func authResponse(status int, body string, hdr map[string]string) *http.Response {
	h := make(http.Header)
	for k, v := range hdr {
		h.Set(k, v)
	}
	return &http.Response{
		StatusCode: status,
		Header:     h,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

// GitLab 的 Challenge Realm 是 gitlab.com，而请求 Host 是
// registry.gitlab.com。不能因为跨 Host 就把 401 直接透传给客户端。
func TestBearerTransportAllowsGitLabRealm(t *testing.T) {
	var tokenHits, manifestHits int
	base := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Host {
		case "registry.gitlab.com":
			manifestHits++
			if req.Header.Get("Authorization") == "" {
				return authResponse(http.StatusUnauthorized, "", map[string]string{
					"WWW-Authenticate": `Bearer realm="https://gitlab.com/jwt/auth",service="container_registry",scope="repository:group/project:pull"`,
				}), nil
			}
			return authResponse(http.StatusOK, `{"ok":true}`, nil), nil
		case "gitlab.com":
			tokenHits++
			if req.URL.Query().Get("service") != "container_registry" ||
				req.URL.Query().Get("scope") != "repository:group/project:pull" {
				t.Fatalf("token 请求参数不对: %s", req.URL.RawQuery)
			}
			return authResponse(http.StatusOK, `{"token":"tok"}`, nil), nil
		default:
			return authResponse(http.StatusBadGateway, "unexpected host "+req.URL.Host, nil), nil
		}
	})
	bt := &bearerTransport{base: base, tokens: newTokenCache()}
	req := httptest.NewRequest(http.MethodGet, "https://registry.gitlab.com/v2/group/project/manifests/latest", nil)
	req = req.WithContext(v2auth.WithPolicy(req.Context(), v2auth.PolicySnapshot{LogicalHost: "registry.gitlab.com", AllowSameHost: true, Scheme: "https", Realms: []string{"https://gitlab.com"}}))
	resp, err := bt.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || tokenHits != 1 || manifestHits != 2 {
		t.Fatalf("status=%d tokenHits=%d manifestHits=%d", resp.StatusCode, tokenHits, manifestHits)
	}
}

// 非内置白名单的跨 Host Realm 仍然拒绝，不能把凭据交给任意第三方。
func TestBearerTransportRejectsUntrustedRealm(t *testing.T) {
	var tokenHits int
	base := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "evil.example" {
			tokenHits++
			return authResponse(http.StatusOK, `{"token":"bad"}`, nil), nil
		}
		return authResponse(http.StatusUnauthorized, "", map[string]string{
			"WWW-Authenticate": `Bearer realm="https://evil.example/token",service="x"`,
		}), nil
	})
	bt := &bearerTransport{base: base, tokens: newTokenCache()}
	req := httptest.NewRequest(http.MethodGet, "https://registry.gitlab.com/v2/group/project/manifests/latest", nil)
	req = req.WithContext(v2auth.WithPolicy(req.Context(), v2auth.PolicySnapshot{LogicalHost: "registry.gitlab.com", AllowSameHost: true, Scheme: "https", Realms: []string{"https://gitlab.com"}}))
	resp, err := bt.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized || tokenHits != 0 {
		t.Fatalf("status=%d tokenHits=%d，应原样返回 401 且不请求 token", resp.StatusCode, tokenHits)
	}
}

// 没有策略快照时必须 fail closed 成 503，不能伪装成 401 或退回按 Host 查表。
func TestBearerTransportFailClosedWithoutPolicy(t *testing.T) {
	bt := &bearerTransport{base: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		t.Fatal("没有策略时不应发上游请求")
		return nil, nil
	}), tokens: newTokenCache()}
	req := httptest.NewRequest(http.MethodGet, "https://registry.example/v2/g/p/manifests/latest", nil)
	req = req.WithContext(v2auth.WithRegistry(req.Context()))
	resp, err := bt.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status=%d，应为 503", resp.StatusCode)
	}
	if got := resp.Header.Get("X-ML-Error"); got != "auth_policy_missing" {
		t.Fatalf("X-ML-Error=%q", got)
	}
}

// 同一个 realm/service/scope 但不同 Source 必须各自换 token，不能跨源复用。
func TestBearerTransportTokenCacheSeparatesSources(t *testing.T) {
	var tokenHits int
	var auths []string
	base := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Host {
		case "auth.example":
			tokenHits++
			return authResponse(http.StatusOK, fmt.Sprintf(`{"token":"t%d"}`, tokenHits), nil), nil
		case "registry.example":
			if req.Header.Get("Authorization") == "" {
				return authResponse(http.StatusUnauthorized, "", map[string]string{
					"WWW-Authenticate": `Bearer realm="https://auth.example/token",service="registry",scope="repository:g/p:pull"`,
				}), nil
			}
			auths = append(auths, req.Header.Get("Authorization"))
			return authResponse(http.StatusOK, `{"ok":true}`, nil), nil
		default:
			return authResponse(http.StatusBadGateway, "unexpected host "+req.URL.Host, nil), nil
		}
	})
	bt := &bearerTransport{base: base, tokens: newTokenCache()}

	do := func(sourceID int64) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "https://registry.example/v2/g/p/manifests/latest", nil)
		req = req.WithContext(v2auth.WithPolicy(req.Context(), v2auth.PolicySnapshot{
			SourceID: sourceID, LogicalHost: "registry.example", Scheme: "https",
			Realms: []string{"https://auth.example"},
		}))
		resp, err := bt.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("source=%d status=%d", sourceID, resp.StatusCode)
		}
	}
	do(1)
	do(2)

	if tokenHits != 2 {
		t.Fatalf("不同 Source 应各换一次 token，tokenHits=%d", tokenHits)
	}
	if len(auths) != 2 || auths[0] == auths[1] {
		t.Fatalf("不同 Source 不应复用同一个 token: %v", auths)
	}
}

func TestBearerTransportTokenCacheSeparatesPolicyGenerations(t *testing.T) {
	var tokenHits int
	var auths []string
	base := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Host {
		case "auth.example":
			tokenHits++
			return authResponse(http.StatusOK, fmt.Sprintf(`{"token":"g%d"}`, tokenHits), nil), nil
		case "registry.example":
			if req.Header.Get("Authorization") == "" {
				return authResponse(http.StatusUnauthorized, "", map[string]string{
					"WWW-Authenticate": `Bearer realm="https://auth.example/token",service="registry",scope="repository:g/p:pull"`,
				}), nil
			}
			auths = append(auths, req.Header.Get("Authorization"))
			return authResponse(http.StatusOK, `{"ok":true}`, nil), nil
		default:
			return authResponse(http.StatusBadGateway, "unexpected host "+req.URL.Host, nil), nil
		}
	})
	bt := &bearerTransport{base: base, tokens: newTokenCache()}
	do := func(gen int64) {
		req := httptest.NewRequest(http.MethodGet, "https://registry.example/v2/g/p/manifests/latest", nil)
		req = req.WithContext(v2auth.WithPolicy(req.Context(), v2auth.PolicySnapshot{
			SourceID: 1, LogicalHost: "registry.example", Scheme: "https", PolicyGen: gen,
			Realms: []string{"https://auth.example"},
		}))
		resp, err := bt.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("gen=%d status=%d", gen, resp.StatusCode)
		}
	}
	do(1)
	do(2)
	if tokenHits != 2 {
		t.Fatalf("不同 policy_gen 应各换一次 token，tokenHits=%d", tokenHits)
	}
	if len(auths) != 2 || auths[0] == auths[1] {
		t.Fatalf("不同 policy_gen 不应复用同一个 token: %v", auths)
	}
}

// 只有策略缺失才打 X-ML-Error，普通上游错误不能误标。
func TestMarkPolicyMissing(t *testing.T) {
	w := httptest.NewRecorder()
	markPolicyMissing(w, fmt.Errorf("wrap: %w", v2auth.ErrPolicyMissing))
	if got := w.Header().Get("X-ML-Error"); got != "auth_policy_missing" {
		t.Fatalf("策略缺失未标记: %q", got)
	}
	w2 := httptest.NewRecorder()
	markPolicyMissing(w2, errors.New("upstream 500"))
	if got := w2.Header().Get("X-ML-Error"); got != "" {
		t.Fatalf("普通上游错误不应标记: %q", got)
	}
}

func TestGatewayStorePolicyMissingFailsClosed(t *testing.T) {
	st := openTestStore(t)
	g := New(st, Options{Policies: store.NewStorePolicy(st)})
	_, err := g.withRegistryPolicy(context.Background(), &adapter.Plan{
		Registry: true, LogicalHost: "quay.io", Upstream: &url.URL{Scheme: "https"},
	}, 42, "", &url.URL{Scheme: "https", Host: "quay.io"})
	if !errors.Is(err, v2auth.ErrPolicyMissing) {
		t.Fatalf("无策略 Source 必须返回 ErrPolicyMissing，实际 %v", err)
	}
}

func TestGatewayStorePolicyResolvesSource(t *testing.T) {
	st := openTestStore(t)
	id, err := st.AddSource(store.Source{
		BaseURL: "https://quay.example/", Name: "q", RepoHost: "quay.io",
		DockerCap: 1, Status: "usable", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	g := New(st, Options{Policies: store.NewStorePolicy(st)})
	ctx, err := g.withRegistryPolicy(context.Background(), &adapter.Plan{
		Registry: true, LogicalHost: "quay.io", Upstream: &url.URL{Scheme: "https"},
	}, id, "", &url.URL{Scheme: "https", Host: "quay.example"})
	if err != nil {
		t.Fatal(err)
	}
	p, ok := v2auth.PolicyFromContext(ctx)
	if !ok || p.SourceID != id || p.PolicyGen != 1 || p.Official {
		t.Fatalf("StorePolicy 快照不正确: %+v", p)
	}
	if err := p.Allows(mustURL(t, "https://quay.example/token")); err != nil {
		t.Fatalf("源自身 origin 应放行: %v", err)
	}
}

func TestScopeFromPathStripsHostPrefix(t *testing.T) {
	cases := []struct {
		path, host, want string
	}{
		{"/v2/library/alpine/manifests/latest", "registry.k8s.io", "repository:library/alpine:pull"},
		{"/v2/registry.k8s.io/pause/manifests/3.9", "registry.k8s.io", "repository:pause:pull"},
		{"/v2/registry.k8s.io/pause/blobs/sha256:abc", "registry.k8s.io", "repository:pause:pull"},
		{"/v2/", "registry.k8s.io", ""},
	}
	for _, c := range cases {
		if got := scopeFromPath(c.path, c.host); got != c.want {
			t.Errorf("scopeFromPath(%q, %q)=%q，应为 %q", c.path, c.host, got, c.want)
		}
	}
}

func TestWithRegistryPolicyRejectsRegistryPlanWithoutLogicalHost(t *testing.T) {
	_, err := (&Gateway{}).withRegistryPolicy(context.Background(), &adapter.Plan{Registry: true}, 7, "", nil)
	if err == nil || !errors.Is(err, v2auth.ErrPolicyMissing) {
		t.Fatalf("Registry plan 缺少 LogicalHost 应返回 ErrPolicyMissing，实际 %v", err)
	}
}

func TestWithRegistryPolicyNilPlan(t *testing.T) {
	ctx := context.Background()
	got, err := (&Gateway{}).withRegistryPolicy(ctx, nil, 0, "", nil)
	if err != nil || got != ctx {
		t.Fatalf("nil plan 应原样返回 context: got=%v err=%v", got, err)
	}
	if _, ok := v2auth.PolicyFromContext(got); ok {
		t.Fatal("nil plan 不应写入策略")
	}
}

type failingPolicy struct{}

func (failingPolicy) Resolve(context.Context, int64, string) (v2auth.PolicySnapshot, error) {
	return v2auth.PolicySnapshot{}, errors.New("policy backend down")
}

type canceledPolicy struct{}

func (canceledPolicy) Resolve(context.Context, int64, string) (v2auth.PolicySnapshot, error) {
	return v2auth.PolicySnapshot{}, context.Canceled
}

func TestWithRegistryPolicyResolverError(t *testing.T) {
	g := &Gateway{policies: failingPolicy{}}
	_, err := g.withRegistryPolicy(context.Background(), &adapter.Plan{Registry: true, LogicalHost: "registry.example"}, 3, "", nil)
	if !errors.Is(err, v2auth.ErrPolicyMissing) {
		t.Fatalf("resolver 失败必须包装成 ErrPolicyMissing，实际 %v", err)
	}
}

func TestWithRegistryPolicyCanceledContextIsNotPolicyMissing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	g := &Gateway{policies: failingPolicy{}}
	_, err := g.withRegistryPolicy(ctx, &adapter.Plan{Registry: true, LogicalHost: "registry.example"}, 3, "", nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("已取消的 context 必须原样返回 context.Canceled，实际 %v", err)
	}
	if errors.Is(err, v2auth.ErrPolicyMissing) {
		t.Fatalf("取消不能被包装成 ErrPolicyMissing: %v", err)
	}
}

func TestWithRegistryPolicyCanceledResolverIsNotPolicyMissing(t *testing.T) {
	g := &Gateway{policies: canceledPolicy{}}
	_, err := g.withRegistryPolicy(context.Background(), &adapter.Plan{Registry: true, LogicalHost: "registry.example"}, 3, "", nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("resolver 返回 context.Canceled 时必须原样返回，实际 %v", err)
	}
	if errors.Is(err, v2auth.ErrPolicyMissing) {
		t.Fatalf("resolver 取消不能被包装成 ErrPolicyMissing: %v", err)
	}
}

func TestWithRegistryPolicyUsesLogicalSchemeAndSourceOrigin(t *testing.T) {
	g := &Gateway{policies: testGatewayPolicy}
	plan := &adapter.Plan{LogicalHost: "docker.io", Upstream: &url.URL{Scheme: "http", Host: "docker.io"}}
	ctx, err := g.withRegistryPolicy(context.Background(), plan, 9, "", &url.URL{Scheme: "http", Host: "docker.io"})
	if err != nil {
		t.Fatal(err)
	}
	p, ok := v2auth.PolicyFromContext(ctx)
	if !ok || p.Scheme != "https" {
		t.Fatalf("策略 scheme 应保持逻辑 https，得到 %+v ok=%v", p, ok)
	}
	if !p.AllowPlainHTTP {
		t.Fatalf("sources.base_url=http 应派生 AllowPlainHTTP=true，得到 %+v", p)
	}
	if got := p.SourceOrigin.Origin(); got != "http://docker.io:80" {
		t.Fatalf("SourceOrigin=%q，期望 http://docker.io:80", got)
	}
}

func TestWithRegistryPolicyUsesActualTargetOrigin(t *testing.T) {
	// P0 回归：SourceOrigin/AllowPlainHTTP 必须来自本次实际回源目标，
	// 不能读逻辑 plan.Upstream，否则 HTTP 镜像源的 Realm 例外永远不生效。
	g := &Gateway{policies: testGatewayPolicy}
	plan := &adapter.Plan{
		LogicalHost: "docker.io",
		Upstream:    &url.URL{Scheme: "https", Host: "docker.io"},
	}
	target := &url.URL{Scheme: "http", Host: "mirror.internal:5000"}
	ctx, err := g.withRegistryPolicy(context.Background(), plan, 9, "", target)
	if err != nil {
		t.Fatal(err)
	}
	p, ok := v2auth.PolicyFromContext(ctx)
	if !ok {
		t.Fatal("缺少策略快照")
	}
	if p.Scheme != "https" {
		t.Fatalf("逻辑 Scheme 应保持 https，得到 %q", p.Scheme)
	}
	if !p.AllowPlainHTTP {
		t.Fatalf("实际目标为 http 时应 AllowPlainHTTP=true，得到 %+v", p)
	}
	if got := p.SourceOrigin.Origin(); got != "http://mirror.internal:5000" {
		t.Fatalf("SourceOrigin=%q，期望 http://mirror.internal:5000", got)
	}
}

func TestWithRegistryPolicyCarriesSourceAndLogicalHost(t *testing.T) {
	g := &Gateway{policies: testGatewayPolicy}
	plan := &adapter.Plan{LogicalHost: "docker.io"}
	ctx, err := g.withRegistryPolicy(context.Background(), plan, 9, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	p, ok := v2auth.PolicyFromContext(ctx)
	if !ok || p.SourceID != 9 || p.LogicalHost != "docker.io" || p.Official {
		t.Fatalf("策略身份不对: %+v ok=%v", p, ok)
	}
	ctx, err = g.withRegistryPolicy(context.Background(), plan, 9, "ghcr.io", nil)
	if err != nil {
		t.Fatal(err)
	}
	p, _ = v2auth.PolicyFromContext(ctx)
	if p.LogicalHost != "ghcr.io" {
		t.Fatalf("fallback 逻辑 Host 应为 ghcr.io，实际 %q", p.LogicalHost)
	}
}

// Git/Private/Raw 共用 cli，但没有 Registry 标记时必须原样透传，不能被 503 掉。
func TestBearerTransportNonRegistryPassthrough(t *testing.T) {
	bt := &bearerTransport{base: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return authResponse(http.StatusOK, "git", nil), nil
	}), tokens: newTokenCache()}
	req := httptest.NewRequest(http.MethodGet, "https://git.example/repo/info/refs", nil)
	resp, err := bt.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("非 Registry 请求被改写: %d", resp.StatusCode)
	}
}

func TestBearerTransportRejectsMissingRealm(t *testing.T) {
	var tokenHits int
	bt := &bearerTransport{base: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "auth.example" {
			tokenHits++
		}
		return authResponse(http.StatusUnauthorized, "", nil), nil
	}), tokens: newTokenCache()}
	req := httptest.NewRequest(http.MethodGet, "https://registry.example/v2/g/p/manifests/latest", nil)
	req = req.WithContext(v2auth.WithPolicy(req.Context(), v2auth.PolicySnapshot{
		LogicalHost: "registry.example", AllowSameHost: true, Scheme: "https", Realms: []string{"https://auth.example"},
	}))
	resp, err := bt.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized || tokenHits != 0 {
		t.Fatalf("status=%d tokenHits=%d，无 Realm 不应请求 token", resp.StatusCode, tokenHits)
	}
}

func TestBearerTransportRejectsMalformedRealm(t *testing.T) {
	var tokenHits int
	bt := &bearerTransport{base: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host == "auth.example" {
			tokenHits++
		}
		return authResponse(http.StatusUnauthorized, "", map[string]string{
			"WWW-Authenticate": `Bearer realm="http://[::1",service="registry"`,
		}), nil
	}), tokens: newTokenCache()}
	req := httptest.NewRequest(http.MethodGet, "https://registry.example/v2/g/p/manifests/latest", nil)
	req = req.WithContext(v2auth.WithPolicy(req.Context(), v2auth.PolicySnapshot{
		LogicalHost: "registry.example", AllowSameHost: true, Scheme: "https", Realms: []string{"https://auth.example"},
	}))
	resp, err := bt.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized || tokenHits != 0 {
		t.Fatalf("status=%d tokenHits=%d，坏 Realm 不应请求 token", resp.StatusCode, tokenHits)
	}
}

func TestBearerTransportTokenRefreshErrorKeeps401(t *testing.T) {
	var tokenHits int
	bt := &bearerTransport{base: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Host {
		case "registry.example":
			return authResponse(http.StatusUnauthorized, "", map[string]string{
				"WWW-Authenticate": `Bearer realm="https://auth.example/token",service="registry",scope="repository:g/p:pull"`,
			}), nil
		case "auth.example":
			tokenHits++
			return authResponse(http.StatusInternalServerError, "down", nil), nil
		default:
			return authResponse(http.StatusBadGateway, "unexpected", nil), nil
		}
	}), tokens: newTokenCache()}
	req := httptest.NewRequest(http.MethodGet, "https://registry.example/v2/g/p/manifests/latest", nil)
	req = req.WithContext(v2auth.WithPolicy(req.Context(), v2auth.PolicySnapshot{
		LogicalHost: "registry.example", AllowSameHost: true, Scheme: "https", Realms: []string{"https://auth.example"},
	}))
	resp, err := bt.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized || tokenHits != 1 {
		t.Fatalf("status=%d tokenHits=%d，刷新失败应原样返回 401", resp.StatusCode, tokenHits)
	}
}

// T65：不同 Endpoint 的 Realm 不得错误共享 Token。Realm 是 tokenKey 的组成部分，
// 两个 Realm 必须各自向自己的 Token 端点取一次，且互不覆盖。
func TestT65_DifferentEndpointRealmsNotShared(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"token":      "tok-" + strings.TrimPrefix(r.URL.Path, "/"),
			"expires_in": 3600,
		})
	}))
	defer srv.Close()

	c := newTokenCache(16)
	mk := func(realm string) (tokenKey, v2auth.Challenge) {
		ch := v2auth.Challenge{Realm: realm, Service: "svc"}
		return tokenKey{SourceID: 1, Host: "registry.example", Realm: normalizeRealmKey(realm), Service: "svc", Scope: "repository:x:pull"}, ch
	}
	kA, chA := mk(srv.URL + "/realm-a")
	kB, chB := mk(srv.URL + "/realm-b")

	ta, err := c.get(context.Background(), http.DefaultTransport, kA, chA, "repository:x:pull", nil)
	if err != nil {
		t.Fatalf("realm A: %v", err)
	}
	tb, err := c.get(context.Background(), http.DefaultTransport, kB, chB, "repository:x:pull", nil)
	if err != nil {
		t.Fatalf("realm B: %v", err)
	}
	if ta == tb {
		t.Fatalf("different realms shared one token: %q", ta)
	}
	if got := atomic.LoadInt32(&hits); got != 2 {
		t.Fatalf("different realms must fetch separately: hits=%d want 2", got)
	}
	// 同 Realm 复用，不再增加命中。
	if ta2, err := c.get(context.Background(), http.DefaultTransport, kA, chA, "repository:x:pull", nil); err != nil || ta2 != ta {
		t.Fatalf("same realm cache reuse: tok=%q err=%v", ta2, err)
	}
	if got := atomic.LoadInt32(&hits); got != 2 {
		t.Fatalf("same realm must hit cache: hits=%d want 2", got)
	}
}

type endpointGrantPolicy struct {
	snap  v2auth.PolicySnapshot
	grant bool
}

func (p *endpointGrantPolicy) Resolve(context.Context, int64, string) (v2auth.PolicySnapshot, error) {
	return p.snap, nil
}

func (p *endpointGrantPolicy) ResolveTarget(_ context.Context, _ int64, _ string, target *url.URL) (v2auth.PolicySnapshot, error) {
	s := p.snap
	if p.grant && target != nil {
		ep, err := endpoint.FromURL(target)
		if err != nil {
			return v2auth.PolicySnapshot{}, err
		}
		s.AllowPlainHTTP = true
		s.SourceOrigin = ep
	}
	return s, nil
}

func TestTokenKeyIncludesEndpoint(t *testing.T) {
	p := v2auth.PolicySnapshot{
		SourceID: 7, EndpointID: 11, EndpointGen: 1, LogicalHost: "registry.example",
		CredGen: 3, PolicyGen: 4,
	}
	realm, service, scope := "https://auth.example/token", "registry", "repository:g/p:pull"
	a := tokenCacheKey(p, realm, service, scope)
	p.EndpointID = 12
	b := tokenCacheKey(p, realm, service, scope)
	p.EndpointID, p.EndpointGen = 11, 2
	c := tokenCacheKey(p, realm, service, scope)
	if a == b {
		t.Fatal("不同 Endpoint 必须得到不同 tokenKey")
	}
	if a == c {
		t.Fatal("EndpointGen 变化必须换 tokenKey")
	}
	if b == c {
		t.Fatal("Endpoint 与 EndpointGen 必须共同参与 tokenKey")
	}
}

func TestHTTPDeniedWithoutEndpointGrant(t *testing.T) {
	target, err := url.Parse("http://plain.example:8080/v2/")
	if err != nil {
		t.Fatal(err)
	}
	base := v2auth.PolicySnapshot{
		SourceID: 7, EndpointID: 11, EndpointGen: 1, LogicalHost: "docker.io",
		Realms: []string{"https://auth.example/token"},
	}
	plan := &adapter.Plan{Registry: true, LogicalHost: "docker.io"}

	denied := &endpointGrantPolicy{snap: base}
	gw := &Gateway{policies: denied}
	if _, err := gw.withRegistryPolicy(context.Background(), plan, 7, "docker.io", target); !errors.Is(err, v2auth.ErrPolicyMissing) {
		t.Fatalf("allow_plain_http=0 的 HTTP 回源必须拒绝，实际 err=%v", err)
	}

	allowed := &endpointGrantPolicy{snap: base, grant: true}
	gw = &Gateway{policies: allowed}
	ctx, err := gw.withRegistryPolicy(context.Background(), plan, 7, "docker.io", target)
	if err != nil {
		t.Fatalf("allow_plain_http=1 应放行: %v", err)
	}
	p, ok := v2auth.PolicyFromContext(ctx)
	if !ok || !p.AllowPlainHTTP || p.EndpointID != 11 || p.EndpointGen != 1 {
		t.Fatalf("放行快照缺 Endpoint 身份/明文授权: %+v ok=%v", p, ok)
	}
}
