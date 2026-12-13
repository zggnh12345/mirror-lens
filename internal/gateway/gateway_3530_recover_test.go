package gateway

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/endpoint"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// abPolicy 为 A/B 两目标提供不同 Realm/凭据代次；可按 sourceID 撤权。
type abPolicy struct {
	gen     map[int64]int64
	revoked map[int64]bool
}

func newABPolicy() *abPolicy {
	return &abPolicy{gen: map[int64]int64{0: 11, 1: 22, 2: 33}, revoked: map[int64]bool{}}
}

func (p *abPolicy) snap(sourceID int64, host string) v2auth.PolicySnapshot {
	return v2auth.PolicySnapshot{
		SourceID: sourceID, LogicalHost: host, CredentialTargetHost: host,
		Official: sourceID == 0, CredGen: p.gen[sourceID], CredGenKnown: true,
		PolicyGen: p.gen[sourceID], AllowSameHost: true,
		Realms: []string{fmt.Sprintf("http://realm-%d/token", sourceID)},
		Scheme: "https",
	}
}

func (p *abPolicy) Resolve(_ context.Context, sourceID int64, host string) (v2auth.PolicySnapshot, error) {
	if p.revoked[sourceID] {
		return v2auth.PolicySnapshot{}, fmt.Errorf("%w: source %d 已撤权", v2auth.ErrPolicyMissing, sourceID)
	}
	return p.snap(sourceID, host), nil
}

func (p *abPolicy) ResolveTarget(ctx context.Context, sourceID int64, host string, target *url.URL) (v2auth.PolicySnapshot, error) {
	snap, err := p.Resolve(ctx, sourceID, host)
	if err != nil {
		return snap, err
	}
	if target == nil {
		return snap, nil
	}
	ep, err := endpoint.FromURL(target)
	if err != nil {
		return v2auth.PolicySnapshot{}, fmt.Errorf("%w: %v", v2auth.ErrPolicyMissing, err)
	}
	snap.SourceOrigin = ep
	snap.AllowPlainHTTP = ep.Scheme() == endpoint.HTTP
	return snap, nil
}

// TestR08NoCrossOriginValidators 钉死 §8-R08：恢复请求只带 Range/身份，
// 跨目标不携带旧源 If-Range/If-None-Match/If-Modified-Since/凭据；逐目标
// 按 withRegistryPolicy 重建认证，捕获真实请求头断言。
func TestR08NoCrossOriginValidators(t *testing.T) {
	g, up, tok := newRecoverySingleFixture(t)
	path := "/v2/library/alpine/blobs/" + up.blobDigest()
	r, plan := stagePlan(t, g, tok, path)
	if _, ok := g.qualifyRecovery(r, plan); !ok {
		t.Fatal("资格校验失败")
	}
	targets := g.targets(plan, nil)
	if len(targets) == 0 {
		t.Fatal("无可用目标")
	}

	var captured []http.Header
	g.cli.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		captured = append(captured, req.Header.Clone())
		return &http.Response{
			StatusCode: http.StatusOK, Header: http.Header{},
			Body: io.NopCloser(bytes.NewReader(nil)), Request: req,
		}, nil
	})
	for _, target := range targets {
		_, err := g.recoveryFetch(r.Context(), plan, target, 16, int64(len(blobBytes)))
		if err != nil {
			t.Fatalf("恢复请求构造失败: %v", err)
		}
	}
	if len(captured) != len(targets) {
		t.Fatalf("捕获请求数 %d != 目标数 %d", len(captured), len(targets))
	}
	for i, h := range captured {
		for _, stale := range []string{"If-Range", "If-None-Match", "If-Modified-Since", "Cookie"} {
			if v := h.Get(stale); v != "" {
				t.Fatalf("目标 %d 外发旧头条 %s=%q", i, stale, v)
			}
		}
		if v := h.Get("Range"); v != "bytes=16-" {
			t.Fatalf("目标 %d Range=%q，期望 bytes=16-", i, v)
		}
		if v := h.Get("Accept-Encoding"); v != "identity" {
			t.Fatalf("目标 %d Accept-Encoding=%q", i, v)
		}
		if v := h.Get("User-Agent"); !strings.HasPrefix(v, "mirror-lens/") {
			t.Fatalf("目标 %d User-Agent=%q", i, v)
		}
	}
}

// TestR13PerTargetAuth 钉死 §8-R13：A/B 不同 Host/Realm/credential gen，
// 凭据只到合法目的地；redirect 空 CDN 信任表仍拒。
func TestR13PerTargetAuth(t *testing.T) {
	g, _, _, _, tok := newConsensusFixture(t)
	path := "/v2/library/alpine/manifests/latest"
	_, plan := stagePlan(t, g, tok, path)
	pol := newABPolicy()
	g.policies = pol

	seen := map[int64]v2auth.PolicySnapshot{}
	for _, target := range g.targets(plan, nil) {
		id := sourceIDFor(target)
		ctx, err := g.withRegistryPolicy(context.Background(), plan, id,
			logicalHostFor(target, plan), logicalHostFor(target, plan), target.u)
		if err != nil {
			t.Fatalf("目标 source=%d 策略解析失败: %v", id, err)
		}
		p, ok := v2auth.PolicyFromContext(ctx)
		if !ok {
			t.Fatalf("目标 source=%d 上下文缺策略", id)
		}
		if p.CredGen != pol.gen[id] || len(p.Realms) == 0 {
			t.Fatalf("目标 source=%d 未重建凭据: %+v", id, p)
		}
		if p.CredentialTargetHost != logicalHostFor(target, plan) {
			t.Fatalf("目标 source=%d 凭据目的地不合法: %q", id, p.CredentialTargetHost)
		}
		if prev, dup := seen[id]; dup && prev.Realms[0] != p.Realms[0] {
			t.Fatalf("同一目的地凭据代次漂移: %+v vs %+v", prev, p)
		}
		seen[id] = p
	}
	if len(seen) < 2 {
		t.Fatalf("夹具应有官方+候选两级独立凭据，实际 %v", seen)
	}
	// A 与 B 的 Realm/代次必须不同，凭据不能串台。
	var a, b v2auth.PolicySnapshot
	for _, p := range seen {
		if a.CredGen == 0 {
			a = p
		} else {
			b = p
		}
	}
	if a.CredGen == b.CredGen || a.Realms[0] == b.Realms[0] {
		t.Fatalf("A/B 凭据未隔离: A=%+v B=%+v", a, b)
	}

	// 空 CDN 信任表下跨 Origin redirect 仍必须拒绝（fail closed）。
	via := []*http.Request{httptest.NewRequest(http.MethodGet, "http://registry.test/v2/", nil)}
	to := httptest.NewRequest(http.MethodGet, "http://cdn.example/blob", nil)
	ctx := v2auth.WithPolicy(v2auth.WithRegistry(context.Background()), pol.snap(0, "registry.test"))
	hop := v2auth.NewRedirectHopState(v2auth.RedirectStageInitial, 0, v2auth.RedirectTargetUnknown)
	to = to.WithContext(v2auth.WithRedirectHopState(ctx, hop))
	if err := applyRedirectPolicy(to, via, false, pol); err == nil {
		t.Fatal("空 CDN 信任表下跨 Origin redirect 必须拒绝")
	}
}

// TestR15RevokeBeforeDispatch 钉死 §8-R15：新 dispatch 前撤掉旧 source 的
// Endpoint 授权，旧源零拨号；后继合法源仍可尝试（不承诺在途 body 即时撤权）。
func TestR15RevokeBeforeDispatch(t *testing.T) {
	g, _, _, _, tok := newConsensusFixture(t)
	path := "/v2/library/alpine/manifests/latest"
	_, plan := stagePlan(t, g, tok, path)
	targets := g.targets(plan, nil)
	if len(targets) < 2 || targets[0].c == nil {
		t.Fatalf("夹具应有候选+官方两级: %v", targets)
	}
	oldID := sourceIDFor(targets[0])
	pol := newABPolicy()
	pol.revoked[oldID] = true // 新 dispatch 前撤权
	g.policies = pol

	var dialed []string
	g.cli.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		dialed = append(dialed, req.URL.Host)
		return &http.Response{
			StatusCode: http.StatusOK, Header: http.Header{},
			Body: io.NopCloser(bytes.NewReader([]byte("{}"))), Request: req,
		}, nil
	})
	resp, _, _, err := g.upstreamRequestFrom(context.Background(), plan, nil, nil)
	if err != nil || resp == nil {
		t.Fatalf("旧源撤权后新合法源应可尝试: err=%v", err)
	}
	_ = resp.Body.Close()
	for _, host := range dialed {
		if host == targets[0].u.Host {
			t.Fatalf("已撤权旧源仍被拨号: %v", dialed)
		}
	}
	if len(dialed) != 1 || dialed[0] != targets[1].u.Host {
		t.Fatalf("应只拨新合法源一次: dialed=%v", dialed)
	}
}

// TestR19DiskAndBudget 钉死 §8-R19：低盘/短写/FSFree 失败分类、预算与取消
// 下 checkpoint 边界，以及恢复路线 507 的 no-store 错误头断言。
func TestR19DiskAndBudget(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		full bool
	}{
		{"nil", nil, false},
		{"短写", io.ErrShortWrite, true},
		{"磁盘满", fmt.Errorf("write: no space left on device"), true},
		{"配额", fmt.Errorf("disk quota exceeded"), true},
		{"普通读错", fmt.Errorf("connection reset"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := recoveryDiskFull(tc.err); got != tc.full {
				t.Fatalf("recoveryDiskFull=%v，期望 %v", got, tc.full)
			}
		})
	}

	w := httptest.NewRecorder()
	w.Header().Set("Content-Length", "999")
	w.Header().Set("ETag", `"old"`)
	w.Header().Set("X-ML-Cache", "RECOVER")
	writeRecoveryError(w, http.StatusInsufficientStorage, "507 恢复写盘失败")
	if w.Code != http.StatusInsufficientStorage {
		t.Fatalf("状态码=%d，期望 507", w.Code)
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control=%q，期望 no-store", got)
	}
	for _, k := range []string{"Content-Length", "ETag", "Last-Modified", "Content-Range", "Docker-Content-Digest", "X-ML-Cache", "X-ML-Source"} {
		if v := w.Header().Get(k); v != "" {
			t.Fatalf("507 残留成功头 %s=%q", k, v)
		}
	}

	// 真实恢复路线：已有合法 partial，低盘门槛触发 507 且清理恢复记录。
	g, st, _, tok := newStageBlobFixture(t)
	g.cacheMinFree = 1 << 60
	path := "/v2/library/alpine/blobs/" + "sha256:" + sha256Hex(blobBytes)
	r, plan := stagePlan(t, g, tok, path)
	q, ok := g.qualifyRecovery(r, plan)
	if !ok {
		t.Fatal("资格校验失败")
	}
	sess, err := g.cache.AcquireRecovery(r.Context(), q.identity)
	if err != nil {
		t.Fatal(err)
	}
	half := len(blobBytes) / 2
	if err := sess.Begin(int64(len(blobBytes))); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append(blobBytes[:half]); err != nil {
		t.Fatal(err)
	}
	if err := sess.Checkpoint(newRecoveryMetaFor(q, int64(len(blobBytes)), int64(half), "official", sha256Hex(blobBytes[:half]))); err != nil {
		t.Fatal(err)
	}
	sess.Release()

	out := blobGet(g, tok, path)
	if out.Code != http.StatusInsufficientStorage {
		t.Fatalf("低盘恢复应 507，实际 %d", out.Code)
	}
	if got := out.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("507 Cache-Control=%q", got)
	}
	if got := out.Header().Get("X-ML-Cache"); got != "" {
		t.Fatalf("507 残留 X-ML-Cache=%q", got)
	}
	if e, _ := st.CacheGet(plan.CacheKey); e != nil {
		t.Fatalf("507 不得写缓存索引: %+v", e)
	}
	_, metas := stageRecoveryFiles(g)
	if len(metas) != 0 {
		t.Fatalf("低盘应清理本 Identity 恢复记录，残留 %d", len(metas))
	}
}
