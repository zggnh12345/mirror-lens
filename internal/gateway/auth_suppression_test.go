package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/adapter/registryadapter"
	"github.com/zggnh12345/mirror-lens/internal/cache"
	"github.com/zggnh12345/mirror-lens/internal/metrics"
	"github.com/zggnh12345/mirror-lens/internal/safehttp"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// denyRealmPolicy 让 realm 白名单必然拒绝：AllowSameHost=false 且 Realms 不含上游 Realm。
type denyRealmPolicy struct {
	gen       int64
	policyGen int64
}

func (p denyRealmPolicy) Resolve(_ context.Context, sourceID int64, host string) (v2auth.PolicySnapshot, error) {
	return v2auth.PolicySnapshot{
		SourceID: sourceID, LogicalHost: host, CredentialTargetHost: host,
		Official: true, AllowSameHost: false, Scheme: "https",
		CredGen: p.gen, CredGenKnown: true, PolicyGen: p.policyGen,
		Realms: []string{"https://allowed.example/token"},
	}, nil
}

func (p denyRealmPolicy) ResolveTarget(ctx context.Context, sourceID int64, host string, _ *url.URL) (v2auth.PolicySnapshot, error) {
	return p.Resolve(ctx, sourceID, host)
}

type denyFixture struct {
	gw    *Gateway
	st    *store.Store
	up    *privUpstream
	host  string
	token string
	creds *fakeCreds
}

func newDenyFixture(t testing.TB, up *privUpstream, view CredentialView, enabled, requireToken bool, gen, policyGen int64) *denyFixture {
	t.Helper()
	if !up.challenge && up.basicUser == "" && up.token == "" && up.status == 0 {
		// 默认返回 401 + Bearer Challenge，才能进入 realm 白名单判定。
		up.challenge = true
		up.token = "tok"
	}
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	cs, err := cache.New(filepath.Join(dir, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(up)
	t.Cleanup(srv.Close)
	addr := strings.TrimPrefix(srv.URL, "http://")
	const host = "registry.test"
	ad := registryadapter.New(host, 4<<30, 5*time.Minute)
	ad.Scheme = "http"
	ad.CacheOrigin = host

	opts := PrivateAuthOptions{Enabled: enabled, Hosts: map[string]bool{host: true}, RequireToken: requireToken}
	var fc *fakeCreds
	if view.Host != "" {
		view.Host = host
		fc = &fakeCreds{host: host, view: view}
		opts.Creds = fc
	}
	gw := New(st, Options{
		Policies:     denyRealmPolicy{gen: gen, policyGen: policyGen},
		Cache:        cs,
		MaxBytes:     256 << 20,
		Registry:     ad,
		Guard:        safehttp.New(safehttp.Options{AllowLoopback: true}),
		RequireToken: requireToken,
		PrivateAuth:  opts,
	})
	installLoopbackRoute(t, gw, host, addr)
	plain, _, err := st.CreateToken("docker")
	if err != nil {
		t.Fatal(err)
	}
	return &denyFixture{gw: gw, st: st, up: up, host: host, token: plain, creds: fc}
}

func (f *denyFixture) do(t testing.TB, target string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "http://gw"+target, nil)
	r.SetBasicAuth("x", f.token)
	r.Header.Set("Accept", manifestsAccept)
	w := httptest.NewRecorder()
	f.gw.ServeRegistry(w, r)
	return w
}

func (f *denyFixture) authTransport() *registryAuthTransport {
	return f.gw.cli.Transport.(*registryAuthTransport)
}

func TestAuthFailChallengeNotFinalFailure(t *testing.T) {
	up := &privUpstream{basicUser: "robot", basicPass: "s3cret"}
	view := CredentialView{Host: "x", Generation: 1, HasCredential: true, Username: "robot", Password: "s3cret", Mode: "basic"}
	f := newPrivFixture(t, up, view, true, true)
	w := f.do(t, http.MethodGet, "/v2/library/alpine/manifests/latest", map[string]string{"Accept": manifestsAccept})
	if w.Code != http.StatusOK {
		t.Fatalf("合法凭据应成功，实际 %d", w.Code)
	}
	tr := f.gw.cli.Transport.(*registryAuthTransport)
	if tr.authFailFor().len() != 0 {
		t.Fatalf("Challenge 协商成功不应写认证失败状态，实际 %d 条", tr.authFailFor().len())
	}
}

func TestAuthFailClearedOnAuthSuccess(t *testing.T) {
	c := newAuthFailCache()
	sk := authFailScopeKey(1, "registry.test", "library/alpine", 1, 1)
	c.fail(sk, "https://auth.example/token")
	if !c.suppressed(sk) {
		t.Fatal("失败后应处于抑制期")
	}
	c.clear(sk)
	if c.suppressed(sk) {
		t.Fatal("认证成功后应清除失败状态")
	}
}

func TestAuthFailSuppressRepeatedInvalidPreflight(t *testing.T) {
	up := &privUpstream{}
	view := CredentialView{Host: "x", Generation: 1, HasCredential: true, Username: "u", Password: "p", Mode: "basic"}
	f := newDenyFixture(t, up, view, true, true, 1, 1)
	w1 := f.do(t, "/v2/library/alpine/manifests/latest")
	if w1.Code != http.StatusUnauthorized || w1.Header().Get("X-ML-Auth-Error") != "auth_realm_denied" {
		t.Fatalf("首次应 auth_realm_denied，实际 %d/%q", w1.Code, w1.Header().Get("X-ML-Auth-Error"))
	}
	hits := atomic.LoadInt32(&up.anon)
	w2 := f.do(t, "/v2/library/alpine/manifests/latest")
	if w2.Code != http.StatusUnauthorized || w2.Header().Get("X-ML-Auth-Error") != "auth_backoff" {
		t.Fatalf("抑制期应 auth_backoff，实际 %d/%q", w2.Code, w2.Header().Get("X-ML-Auth-Error"))
	}
	if atomic.LoadInt32(&up.anon) != hits {
		t.Fatal("抑制期内不应再次发起上游预检")
	}
}

func TestAuthFailIsolatedPerRepository(t *testing.T) {
	c := newAuthFailCache()
	a := authFailScopeKey(1, "registry.test", "library/alpine", 1, 1)
	b := authFailScopeKey(1, "registry.test", "library/nginx", 1, 1)
	c.fail(a, "https://auth.example/token")
	if c.suppressed(b) {
		t.Fatal("同 Host 不同 Repository 不应互相污染")
	}

	// directBasic 路径：negCache 键含 realm/scope/pg/cg，不同 Repository 不共享。
	upB := &privUpstream{basicUser: "robot", basicPass: "right"}
	viewB := CredentialView{Host: "x", Generation: 1, HasCredential: true, Username: "robot", Password: "wrong", Mode: "basic"}
	fb := newPrivFixture(t, upB, viewB, true, true)
	_ = fb.do(t, http.MethodGet, "/v2/library/alpine/manifests/latest", map[string]string{"Accept": manifestsAccept})
	trb := fb.gw.cli.Transport.(*registryAuthTransport)
	scopeA := scopeFromPath("/v2/library/alpine/manifests/latest", fb.host)
	scopeN := scopeFromPath("/v2/library/nginx/manifests/latest", fb.host)
	wantB := fmt.Sprintf("%s|basic|registry|%s|pg0|cg1", fb.host, scopeA)
	found := false
	for _, k := range negKeys(trb.neg) {
		if k == wantB {
			found = true
		}
		if strings.Contains(k, scopeN) {
			t.Fatalf("不同 Repository 不应共享 negCache 键：%s", k)
		}
	}
	if !found {
		t.Fatalf("directBasic negCache 键应含 realm/scope/pg/cg（期望 %q），实际键集 %v", wantB, negKeys(trb.neg))
	}

	// Bearer 路径：negCache 键含 bearer 模式与 scope/pg/cg。
	upT := &privUpstream{challenge: true, token: "tok", rejectTokens: 3, tokenUser: "u", tokenPass: "p"}
	viewT := CredentialView{Host: "x", Generation: 1, HasCredential: true, Username: "u", Password: "p", Mode: "bearer_token_basic"}
	ft := newPrivFixture(t, upT, viewT, true, true)
	_ = ft.do(t, http.MethodGet, "/v2/library/alpine/manifests/latest", map[string]string{"Accept": manifestsAccept})
	trt := ft.gw.cli.Transport.(*registryAuthTransport)
	scopeT := scopeFromPath("/v2/library/alpine/manifests/latest", ft.host)
	wantT := fmt.Sprintf("%s|bearer_token_basic|%s|%s|pg0|cg1", ft.host, normalizeRealmKey("http://registry.test/token"), scopeT)
	found = false
	for _, k := range negKeys(trt.neg) {
		if k == wantT {
			found = true
		}
	}
	if !found {
		t.Fatalf("Bearer negCache 键应含 realm/模式/scope/pg/cg（期望 %q），实际键集 %v", wantT, negKeys(trt.neg))
	}
	// 成功后 clear(negKey)：过期后成功请求应清除负缓存条目。
	trt.neg.now = func() time.Time { return time.Now().Add(10 * time.Minute) }
	atomic.StoreInt32(&upT.rejectTokens, 0)
	wok := ft.do(t, http.MethodGet, "/v2/library/alpine/manifests/latest", map[string]string{"Accept": manifestsAccept})
	if wok.Code != http.StatusOK {
		t.Fatalf("负缓存过期后成功请求应 200，实际 %d", wok.Code)
	}
	for _, k := range negKeys(trt.neg) {
		if k == wantT {
			t.Fatal("认证成功后应 clear(negKey)")
		}
	}
}

func authFailEntries(c *authFailCache) map[authFailKey]authFailEntry {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[authFailKey]authFailEntry, len(c.m))
	for k, v := range c.m {
		out[k] = v
	}
	return out
}

func negKeys(n *negCache) []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := make([]string, 0, len(n.m))
	for k := range n.m {
		out = append(out, k)
	}
	return out
}

func TestAuthFailIsolatedPerCredContext(t *testing.T) {
	c := newAuthFailCache()
	a := authFailScopeKey(1, "registry.test", "library/alpine", 1, 1)
	b := authFailScopeKey(1, "registry.test", "library/alpine", 1, 2)
	if a == b {
		t.Fatal("不同 CredGen 必须产生不同键")
	}
	c.fail(a, "https://auth.example/token")
	if c.suppressed(b) {
		t.Fatal("不同凭据上下文不应共享抑制")
	}
	c2 := newAuthFailCache()
	sk := authFailScopeKey(1, "registry.test", "library/alpine", 1, 1)
	c2.fail(sk, "https://auth-a.example/token")
	if c2.suppressed(sk) != true {
		t.Fatal("同 scope 已拒绝 realm 应被抑制")
	}
	if _, ok := c2.m[authFailMainKey(sk, "https://auth-b.example/token")]; ok {
		t.Fatal("不同 realm 不应共享条目")
	}
	// negCache 键含 pg/cg，且不同凭据上下文隔离；容量 256 + 过期清理生效。
	n := newNegCache()
	k1 := "registry.test|basic|registry|repository:library/alpine:pull|pg1|cg1"
	k2 := "registry.test|basic|registry|repository:library/alpine:pull|pg1|cg2"
	n.fail(k1)
	if !n.blocked(k1) || n.blocked(k2) {
		t.Fatal("negCache 不同 CredGen 不应共享负缓存")
	}
	base := time.Now()
	n.now = func() time.Time { return base.Add(10 * time.Minute) }
	if n.blocked(k1) {
		t.Fatal("negCache 过期后应失效")
	}
	n.now = func() time.Time { return base }
	n.cap = 2
	for i := 0; i < 5; i++ {
		n.fail(fmt.Sprintf("registry.test|basic|registry|repository:r%d:pull|pg1|cg1", i))
	}
	if len(negKeys(n)) > 2 {
		t.Fatalf("negCache 容量上限应为 2，实际 %d", len(negKeys(n)))
	}
	// 成功 clear：清除后不再拦截。
	n.cap = 256
	n.fail(k1)
	n.clear(k1)
	if n.blocked(k1) {
		t.Fatal("成功后 clear 应移除负缓存")
	}
	// 两条传输路径的凭据上下文隔离：directBasic 与 Bearer 键分别含各自模式与 cg。
	upB := &privUpstream{basicUser: "robot", basicPass: "right"}
	viewB := CredentialView{Host: "x", Generation: 1, HasCredential: true, Username: "robot", Password: "wrong", Mode: "basic"}
	fb := newPrivFixture(t, upB, viewB, true, true)
	_ = fb.do(t, http.MethodGet, "/v2/library/alpine/manifests/latest", map[string]string{"Accept": manifestsAccept})
	trb := fb.gw.cli.Transport.(*registryAuthTransport)
	scopeB := scopeFromPath("/v2/library/alpine/manifests/latest", fb.host)
	wantBasic := fmt.Sprintf("%s|basic|registry|%s|pg0|cg1", fb.host, scopeB)
	hasBasic := false
	for _, k := range negKeys(trb.neg) {
		if k == wantBasic {
			hasBasic = true
		}
	}
	if !hasBasic {
		t.Fatalf("directBasic 负缓存键应含 realm+scope+pg+cg（期望 %v），实际 %v", wantBasic, negKeys(trb.neg))
	}
	upT := &privUpstream{challenge: true, token: "tok", rejectTokens: 3, tokenUser: "u", tokenPass: "p"}
	viewT := CredentialView{Host: "x", Generation: 1, HasCredential: true, Username: "u", Password: "p", Mode: "bearer_token_basic"}
	ft := newPrivFixture(t, upT, viewT, true, true)
	_ = ft.do(t, http.MethodGet, "/v2/library/alpine/manifests/latest", map[string]string{"Accept": manifestsAccept})
	trt := ft.gw.cli.Transport.(*registryAuthTransport)
	scopeT := scopeFromPath("/v2/library/alpine/manifests/latest", ft.host)
	wantT := fmt.Sprintf("%s|bearer_token_basic|%s|%s|pg0|cg1", ft.host, normalizeRealmKey("http://registry.test/token"), scopeT)
	foundT := false
	for _, k := range negKeys(trt.neg) {
		if k == wantT {
			foundT = true
		}
	}
	if !foundT {
		t.Fatalf("Bearer 负缓存键应含 realm+模式+scope+pg+cg（期望 %v），实际 %v", wantT, negKeys(trt.neg))
	}
	// directBasic 成功清除 negKey：过期后用正确密码请求应 200 且键被清除。
	trb.neg.now = func() time.Time { return time.Now().Add(10 * time.Minute) }
	fb.creds.setPassword("right")
	if w := fb.do(t, http.MethodGet, "/v2/library/alpine/manifests/latest", map[string]string{"Accept": manifestsAccept}); w.Code != http.StatusOK {
		t.Fatalf("directBasic 负缓存过期后正确密码应 200，实际 %d", w.Code)
	}
	for _, k := range negKeys(trb.neg) {
		if k == wantBasic {
			t.Fatal("directBasic 认证成功后应 clear(negKey)")
		}
	}
	// ModeBasic 主路径成功清除 negKey：Bearer Challenge + basic 凭据。
	upM := &privUpstream{challenge: true, token: "tok", basicUser: "robot", basicPass: "right"}
	viewM := CredentialView{Host: "x", Generation: 1, HasCredential: true, Username: "robot", Password: "wrong", Mode: "basic"}
	fm := newPrivFixture(t, upM, viewM, true, true)
	if w := fm.do(t, http.MethodGet, "/v2/library/alpine/manifests/latest", map[string]string{"Accept": manifestsAccept}); w.Code != http.StatusUnauthorized {
		t.Fatalf("ModeBasic 错误密码应 401，实际 %d", w.Code)
	}
	trm := fm.gw.cli.Transport.(*registryAuthTransport)
	scopeM := scopeFromPath("/v2/library/alpine/manifests/latest", fm.host)
	wantM := fmt.Sprintf("%s|basic|%s|%s|pg0|cg1", fm.host, normalizeRealmKey("http://registry.test/token"), scopeM)
	foundM := false
	for _, k := range negKeys(trm.neg) {
		if k == wantM {
			foundM = true
		}
	}
	if !foundM {
		t.Fatalf("ModeBasic 负缓存键应含 realm+scope+pg+cg（期望 %v），实际 %v", wantM, negKeys(trm.neg))
	}
	trm.neg.now = func() time.Time { return time.Now().Add(10 * time.Minute) }
	fm.creds.setPassword("right")
	if w := fm.do(t, http.MethodGet, "/v2/library/alpine/manifests/latest", map[string]string{"Accept": manifestsAccept}); w.Code != http.StatusOK {
		t.Fatalf("ModeBasic 负缓存过期后正确密码应 200，实际 %d", w.Code)
	}
	for _, k := range negKeys(trm.neg) {
		if k == wantM {
			t.Fatal("ModeBasic 认证成功后应 clear(negKey)")
		}
	}
}

func TestAuthFailInvalidatedOnCredChange(t *testing.T) {
	c := newAuthFailCache()
	oldKey := authFailScopeKey(1, "registry.test", "library/alpine", 1, 1)
	newKey := authFailScopeKey(1, "registry.test", "library/alpine", 1, 2)
	c.fail(oldKey, "https://auth.example/token")
	if c.suppressed(oldKey) != true {
		t.Fatal("旧凭据上下文应被抑制")
	}
	if c.suppressed(newKey) {
		t.Fatal("凭据更新后新上下文不应被旧抑制阻断")
	}
}

func TestAuthFailNoBlockAfterSuccess(t *testing.T) {
	up := &privUpstream{basicUser: "robot", basicPass: "right"}
	view := CredentialView{Host: "x", Generation: 1, HasCredential: true, Username: "robot", Password: "right", Mode: "basic"}
	f := newPrivFixture(t, up, view, true, true)
	tr := f.gw.cli.Transport.(*registryAuthTransport)
	scope := scopeFromPath("/v2/library/alpine/manifests/latest", f.host)
	sk := authFailScopeKey(0, f.host, scope, 0, 1)
	w1 := f.do(t, http.MethodGet, "/v2/library/alpine/manifests/latest", map[string]string{"Accept": manifestsAccept})
	if w1.Code != http.StatusOK {
		t.Fatalf("首次认证应成功，实际 %d", w1.Code)
	}
	if tr.authFailFor().suppressed(sk) || tr.authFailFor().len() != 0 {
		t.Fatal("认证成功后不应留下失败状态")
	}
	w2 := f.do(t, http.MethodGet, "/v2/library/alpine/manifests/latest", map[string]string{"Accept": manifestsAccept})
	if w2.Code != http.StatusOK {
		t.Fatalf("成功后再次请求不应被阻断，实际 %d", w2.Code)
	}
}

func TestAuthFail403NotCredInvalid(t *testing.T) {
	up := &privUpstream{status: http.StatusForbidden}
	view := CredentialView{Host: "x", Generation: 1, HasCredential: true, Username: "robot", Password: "p", Mode: "basic"}
	f := newPrivFixture(t, up, view, true, true)
	w := f.do(t, http.MethodGet, "/v2/library/alpine/manifests/latest", map[string]string{"Accept": manifestsAccept})
	if w.Code != http.StatusForbidden {
		t.Fatalf("403 应原样返回，实际 %d", w.Code)
	}
	if got := w.Header().Get("X-ML-Auth-Error"); got == "auth_failed" {
		t.Fatal("403 不应被归类为凭据无效")
	}
	tr := f.gw.cli.Transport.(*registryAuthTransport)
	if tr.authFailFor().len() != 0 {
		t.Fatal("403 不应写入认证失败抑制表")
	}
}

func TestAuthFail404410Neutral(t *testing.T) {
	if preflightStatusIsSourceFailure(http.StatusNotFound) || preflightStatusIsSourceFailure(http.StatusGone) {
		t.Fatal("404/410 必须保持中性")
	}
}

func TestAuthFail4084295xxUnchanged(t *testing.T) {
	for _, code := range []int{http.StatusRequestTimeout, http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable} {
		if !preflightStatusIsSourceFailure(code) {
			t.Fatalf("%d 仍应视为源故障", code)
		}
	}
}

func TestAuthFailConcurrentSingleflight(t *testing.T) {
	up := &privUpstream{}
	view := CredentialView{Host: "x", Generation: 1, HasCredential: true, Username: "u", Password: "p", Mode: "basic"}
	f := newDenyFixture(t, up, view, true, true, 1, 1)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f.do(t, "/v2/library/alpine/manifests/latest")
		}()
	}
	wg.Wait()
	if hits := atomic.LoadInt32(&up.anon); hits != 1 {
		t.Fatalf("并发同上下文只应发起一次上游认证，实际 %d", hits)
	}
}

func TestAuthFailEvictionReauthOnly(t *testing.T) {
	c := newAuthFailCache()
	c.cap = 2
	for i := 0; i < 4; i++ {
		c.fail(authFailScopeKey(int64(i), "registry.test", "library/alpine", 1, 1), "https://auth.example/token")
	}
	if c.len() > 2 {
		t.Fatalf("容量上限 2，实际 %d", c.len())
	}
	// 淘汰只导致重新认证（suppressed=false），不放行鉴权：传输层仍拒绝。
	up := &privUpstream{}
	view := CredentialView{Host: "x", Generation: 1, HasCredential: true, Username: "u", Password: "p", Mode: "basic"}
	f := newDenyFixture(t, up, view, true, true, 1, 1)
	tr := f.authTransport()
	af := tr.authFailFor()
	sk := authFailScopeKey(0, f.host, "library/alpine", 1, 1)
	af.fail(sk, "https://auth.example/token")
	af.now = func() time.Time { return time.Now().Add(10 * time.Minute) }
	if af.suppressed(sk) {
		t.Fatal("TTL 过期后不应继续抑制")
	}
	w := f.do(t, "/v2/library/alpine/manifests/latest")
	if w.Code == http.StatusOK {
		t.Fatal("TTL 过期只应重新认证，不得绕过鉴权")
	}
}

func TestAuthFailNoSecretInLogsDBMetrics(t *testing.T) {
	const secret = "super-secret-password-xyz"
	up := &privUpstream{basicUser: "robot", basicPass: "right"}
	view := CredentialView{Host: "x", Generation: 1, HasCredential: true, Username: "robot", Password: secret, Mode: "basic"}
	f := newPrivFixture(t, up, view, true, true)
	w := f.do(t, http.MethodGet, "/v2/library/alpine/manifests/latest", map[string]string{"Accept": manifestsAccept})
	_ = w
	tr := f.gw.cli.Transport.(*registryAuthTransport)
	for k, v := range authFailEntries(tr.authFailFor()) {
		if strings.Contains(k.Scope.Host, secret) || strings.Contains(k.Scope.Scope, secret) ||
			strings.Contains(k.Realm, secret) || strings.Contains(v.realm, secret) {
			t.Fatal("抑制表键/值不得包含原始凭据")
		}
	}
	rec := httptest.NewRecorder()
	metrics.New().Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body, _ := io.ReadAll(rec.Body)
	if strings.Contains(string(body), secret) {
		t.Fatal("指标输出不得包含原始凭据")
	}
	srcs, _ := f.st.ListSources()
	b, _ := json.Marshal(srcs)
	if strings.Contains(string(b), secret) {
		t.Fatal("源记录不得包含原始凭据")
	}
}

func TestAuthFailRangeCapIsolated(t *testing.T) {
	// 真实预检路径：401 认证失败不得改写候选的 Range 能力记录。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="http://registry.test/token"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	g := &Gateway{par: ParOptions{RangeTTL: time.Hour}, cli: srv.Client()}
	c := &scheduler.Candidate{ID: 1, RangeCap: -1, RangeAt: 0}
	_ = g.probeTarget(context.Background(), &adapter.Plan{}, fetchTarget{u: mustURL(t, srv.URL), c: c})
	if c.RangeCap != -1 || c.RangeAt != 0 {
		t.Fatalf("认证失败不得改写 Range 能力记录，实际 cap=%d at=%d", c.RangeCap, c.RangeAt)
	}
}

func TestAuthFailAnonymousPathIsolated(t *testing.T) {
	up := &privUpstream{challenge: true, token: "tok"}
	f := newDenyFixture(t, up, CredentialView{}, false, false, 1, 1)
	w1 := f.do(t, "/v2/library/alpine/manifests/latest")
	if w1.Code != http.StatusUnauthorized {
		t.Fatalf("匿名路径 realm 拒绝应 401，实际 %d", w1.Code)
	}
	tr := f.authTransport()
	skA := authFailScopeKeyAnon(0, f.host, scopeFromPath("/v2/library/alpine/manifests/latest", f.host), 1)
	skB := authFailScopeKeyAnon(0, f.host, scopeFromPath("/v2/library/nginx/manifests/latest", f.host), 1)
	if !tr.authFailFor().suppressed(skA) {
		entries := authFailEntries(tr.authFailFor())
		keys := make([]string, 0, len(entries))
		for k := range entries {
			keys = append(keys, fmt.Sprint(k))
		}
		t.Fatalf("匿名路径拒绝后应进入抑制；skA=%v entries=%v", skA, keys)
	}
	if tr.authFailFor().suppressed(skB) {
		t.Fatal("匿名路径不同 Repository 不应共享抑制")
	}
}

func TestAuthFailRealmDeniedSuppressNoBypass(t *testing.T) {
	up := &privUpstream{}
	view := CredentialView{Host: "x", Generation: 1, HasCredential: true, Username: "u", Password: "p", Mode: "basic"}
	f := newDenyFixture(t, up, view, true, true, 1, 1)
	before := metrics.AuthFailSuppressedCounts()["realm_denied"]
	deniedBefore := metrics.AuthRealmDeniedTotal()
	w1 := f.do(t, "/v2/library/alpine/manifests/latest")
	if w1.Code != http.StatusUnauthorized || w1.Header().Get("X-ML-Auth-Error") != "auth_realm_denied" {
		t.Fatalf("首次应 auth_realm_denied，实际 %d/%q", w1.Code, w1.Header().Get("X-ML-Auth-Error"))
	}
	if got := metrics.AuthRealmDeniedTotal(); got != deniedBefore+1 {
		t.Fatalf("首次拒绝应计一次 auth_realm_denied_total，实际 %d -> %d", deniedBefore, got)
	}
	mid := metrics.AuthFailSuppressedCounts()["realm_denied"]
	if mid != before {
		t.Fatal("首次拒绝不应计入抑制命中")
	}
	w2 := f.do(t, "/v2/library/alpine/manifests/latest")
	if w2.Code == http.StatusOK {
		t.Fatal("抑制不得绕过 allowlist 放行")
	}
	if got := metrics.AuthRealmDeniedTotal(); got != deniedBefore+1 {
		t.Fatalf("抑制命中不得重复计 auth_realm_denied_total，实际 %d", got)
	}
	after := metrics.AuthFailSuppressedCounts()["realm_denied"]
	if after != mid+1 {
		t.Fatalf("抑制命中应 +1，实际 %d -> %d", mid, after)
	}
	// 跨 realm 隔离：抑制条目按 realm 入主键，不同 realm 不共享条目。
	tr := f.authTransport()
	scope := scopeFromPath("/v2/library/alpine/manifests/latest", f.host)
	sk := authFailScopeKey(0, f.host, scope, 1, 1)
	af := tr.authFailFor()
	entries := 0
	for k, v := range authFailEntries(af) {
		if k.Realm == normalizeRealmKey("http://registry.test/token") {
			entries++
			if v.realm == "" {
				t.Fatal("条目应记录 realm")
			}
		}
	}
	if entries == 0 {
		t.Fatalf("抑制主键应包含 realm（scope=%v），实际 %v", sk, authFailEntries(af))
	}
	other := authFailMainKey(sk, "https://other.example/token")
	if _, ok := authFailEntries(af)[other]; ok {
		t.Fatal("不同 realm 不应共享抑制条目")
	}
	// realm 拒绝路径不写 negCache；跨 realm 写入另一个条目后仍互不影响。
	if keys := negKeys(tr.neg); len(keys) != 0 {
		t.Fatalf("realm 白名单拒绝不应写入 negCache：%v", keys)
	}
	af.fail(sk, "https://other.example/token")
	if !af.suppressed(sk) {
		t.Fatal("第二个 realm 条目应存在")
	}
	if _, ok := authFailEntries(af)[authFailMainKey(sk, "http://registry.test/token")]; !ok {
		t.Fatal("第一个 realm 条目应仍保留（按 realm 隔离而非覆盖）")
	}
	// negCache 跨 realm 隔离：同 Host/scope 不同 realm 的负缓存键互不共享。
	n := newNegCache()
	kA := fmt.Sprintf("%s|bearer_token_basic|%s|%s|pg0|cg1", f.host, normalizeRealmKey("http://registry.test/token"), scope)
	kB := fmt.Sprintf("%s|bearer_token_basic|%s|%s|pg0|cg1", f.host, normalizeRealmKey("https://other.example/token"), scope)
	n.fail(kA)
	if !n.blocked(kA) || n.blocked(kB) {
		t.Fatal("negCache 跨 realm 应隔离")
	}
}

func TestAuthFailRealmDeniedInvalidatedOnPolicyGen(t *testing.T) {
	c := newAuthFailCache()
	oldKey := authFailScopeKey(1, "registry.test", "library/alpine", 1, 1)
	newKey := authFailScopeKey(1, "registry.test", "library/alpine", 2, 1)
	c.fail(oldKey, "https://auth.example/token")
	if c.suppressed(newKey) {
		t.Fatal("PolicyGen 变化后旧拒绝抑制应失效")
	}
}

func TestAuthFailBackoffEscalates(t *testing.T) {
	c := newAuthFailCache()
	base := time.Unix(1000, 0)
	c.now = func() time.Time { return base }
	sc := authFailScopeKey(1, "registry.test", "repository:library/alpine:pull", 1, 1)
	c.fail(sc, "https://auth.example/token")
	k := authFailMainKey(sc, "https://auth.example/token")
	e1, ok := authFailEntries(c)[k]
	if !ok {
		t.Fatal("首次失败应写入条目")
	}
	if d := e1.until.Sub(base); d != 30*time.Second {
		t.Fatalf("首次退避应为 30s，实际 %v", d)
	}
	c.fail(sc, "https://auth.example/token")
	e2 := authFailEntries(c)[k]
	if d := e2.until.Sub(base); d != 60*time.Second {
		t.Fatalf("连续失败应升级到 60s，实际 %v", d)
	}
}

func TestAuthFailIdxCleanedOnEviction(t *testing.T) {
	c := newAuthFailCache()
	c.cap = 2
	for i := 0; i < 6; i++ {
		c.fail(authFailScopeKey(int64(i), "registry.test", "repository:library/alpine:pull", 1, 1), "https://auth.example/token")
	}
	if c.len() > 2 {
		t.Fatalf("条目数应受 cap 限制，实际 %d", c.len())
	}
	c.mu.Lock()
	idxLen := len(c.idx)
	c.mu.Unlock()
	if idxLen > 2 {
		t.Fatalf("idx 应随淘汰同步清理，实际 %d", idxLen)
	}
}

func TestAuthFailGoodSkipsGateAndClearsOnFail(t *testing.T) {
	c := newAuthFailCache()
	sc := authFailScopeKey(1, "registry.test", "repository:library/alpine:pull", 1, 1)
	if c.good(sc) {
		t.Fatal("初始不应是 recent-success")
	}
	c.clear(sc)
	if !c.good(sc) {
		t.Fatal("认证成功后应标记 recent-success 以跳过 singleflight")
	}
	c.fail(sc, "https://auth.example/token")
	if c.good(sc) {
		t.Fatal("失败后应撤销 recent-success")
	}
}

func TestAuthFailWaitChannelClosesOnLeave(t *testing.T) {
	c := newAuthFailCache()
	sc := authFailScopeKey(1, "registry.test", "repository:library/alpine:pull", 1, 1)
	leader, wait := c.enter(sc)
	if !leader || wait != nil {
		t.Fatal("首个请求应为 leader")
	}
	leader2, wait2 := c.enter(sc)
	if leader2 || wait2 == nil {
		t.Fatal("并发同 scope 应返回等待通道")
	}
	done := make(chan struct{})
	go func() {
		<-wait2
		close(done)
	}()
	c.leave(sc)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("leave 应关闭等待通道")
	}
	leader3, _ := c.enter(sc)
	if !leader3 {
		t.Fatal("leader 离开后新请求应可成为 leader")
	}
	c.leave(sc)
}
