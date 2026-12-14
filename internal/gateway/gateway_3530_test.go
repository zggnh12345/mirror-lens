package gateway

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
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
	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/unified"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// ---- R01 P1 局部错误接力分类 ----

func TestR01P1RelayClassification(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name  string
		err   error
		relay bool
	}{
		{"网络错误可接力", errors.New("dial tcp: connection refused"), true},
		{"redirect untrusted 可接力", fmt.Errorf("%w: %w: cdn", v2auth.ErrPolicyMissing, ErrRedirectTargetUntrusted), true},
		{"redirect disabled 可接力", fmt.Errorf("%w: %w: ep", v2auth.ErrPolicyMissing, ErrRedirectTargetDisabled), true},
		{"redirect retired 可接力", fmt.Errorf("%w: %w: ep", v2auth.ErrPolicyMissing, ErrRedirectTargetRetired), true},
		{"一般 policy missing 不接力", fmt.Errorf("%w: 缺策略", v2auth.ErrPolicyMissing), false},
		{"localError 不接力", local(errors.New("磁盘满")), false},
		{"tooLarge 不接力", &tooLargeError{Max: 1 << 20}, false},
		{"context canceled 不接力", context.Canceled, false},
		{"budget 不接力", &unified.ExhaustedError{Kind: "P", Max: unified.PMax}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isRelayableTargetError(ctx, tc.err); got != tc.relay {
				t.Fatalf("relay=%v，期望 %v (err=%v)", got, tc.relay, tc.err)
			}
		})
	}
	// 父取消优先级最高：即使是可接力的网络错误也不接力。
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if isRelayableTargetError(cctx, errors.New("dial error")) {
		t.Fatal("父取消后不应接力")
	}
}

// ---- R05 私有 claim 资格边界 ----

func TestR05RecoveryClaimBoundary(t *testing.T) {
	g, st, up, _, tok := newConsensusFixture(t)
	_ = st
	_ = up
	path := "/v2/library/alpine/blobs/" + up.blobDigest()
	r := httptest.NewRequest(http.MethodGet, "http://gw"+path, nil)
	r.SetBasicAuth("x", tok)
	r = r.WithContext(v2auth.WithRegistry(r.Context()))
	plan, err := g.regAd.PlanParsed(r, mustParsed(t, g, path))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := g.qualifyRecovery(r, plan); !ok {
		t.Fatal("合法 blob GET 应通过资格校验")
	}
	// 篡改 Plan 字段：Repo 不符 → 零资格。
	bad := *plan
	bad.Repo = "other/repo"
	if _, ok := g.qualifyRecovery(r, &bad); ok {
		t.Fatal("Repo 被改后不应通过资格校验")
	}
	// 非 GET：零资格。
	r.Method = http.MethodHead
	if _, ok := g.qualifyRecovery(r, plan); ok {
		t.Fatal("HEAD 不应通过资格校验")
	}
	// 客户端 Range：零资格。
	r.Method = http.MethodGet
	r.Header.Set("Range", "bytes=0-10")
	if _, ok := g.qualifyRecovery(r, plan); ok {
		t.Fatal("客户端 Range 不应通过资格校验")
	}
}

func mustParsed(t *testing.T, g *Gateway, path string) registryadapter.ParsedPath {
	t.Helper()
	parsed, err := g.regAd.ParsePath(path)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

// ---- R07/R09/R10/R11 恢复响应头严格校验 ----

func TestR07CrossSourceRangeValidation(t *testing.T) {
	const total = int64(100)
	have := int64(40)
	good := http.Header{}
	good.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", have, total-1, total))
	good.Set("Content-Length", fmt.Sprintf("%d", total-have))
	good.Set("Content-Encoding", "identity")
	if v := validateRecoveryResponse(http.StatusPartialContent, good, have, total); v != recoveryAccept {
		t.Fatalf("严格 206 应接受，实际 %v", v)
	}
	// start 错位 → 协议错误，零追加。
	bad := good.Clone()
	bad.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", have+1, total-1, total))
	if v := validateRecoveryResponse(http.StatusPartialContent, bad, have, total); v != recoveryProtocolError {
		t.Fatalf("错位 206 应拒绝，实际 %v", v)
	}
	// CL 不等于 remaining → 协议错误。
	bad = good.Clone()
	bad.Set("Content-Length", "999")
	if v := validateRecoveryResponse(http.StatusPartialContent, bad, have, total); v != recoveryProtocolError {
		t.Fatalf("错 CL 应拒绝，实际 %v", v)
	}
	// multipart → 协议错误。
	bad = good.Clone()
	bad.Set("Content-Type", "multipart/byteranges; boundary=x")
	if v := validateRecoveryResponse(http.StatusPartialContent, bad, have, total); v != recoveryProtocolError {
		t.Fatalf("multipart 应拒绝，实际 %v", v)
	}
}

func TestR09HaveZeroFullResponses(t *testing.T) {
	const total = int64(64)
	full := http.Header{}
	full.Set("Content-Length", "64")
	if v := validateRecoveryResponse(http.StatusOK, full, 0, total); v != recoveryAccept {
		t.Fatalf("have0 完整 200 应接受，实际 %v", v)
	}
	full206 := http.Header{}
	full206.Set("Content-Range", "bytes 0-63/64")
	full206.Set("Content-Length", "64")
	if v := validateRecoveryResponse(http.StatusPartialContent, full206, 0, total); v != recoveryAccept {
		t.Fatalf("have0 完整 206 应接受，实际 %v", v)
	}
	// have0 的 200 CL 不符 → 协议错误。
	bad := full.Clone()
	bad.Set("Content-Length", "10")
	if v := validateRecoveryResponse(http.StatusOK, bad, 0, total); v != recoveryProtocolError {
		t.Fatalf("have0 CL 不符应拒绝，实际 %v", v)
	}
	// have>0 的 200 只作 restart-required，不 append。
	bad.Set("Content-Length", "64")
	if v := validateRecoveryResponse(http.StatusOK, bad, 10, total); v != recoveryRestartTarget {
		t.Fatalf("have>0 的 200 应 restart-required，实际 %v", v)
	}
}

func TestR10RestartRequired(t *testing.T) {
	const total = int64(100)
	have := int64(40)
	h412 := http.Header{}
	if v := validateRecoveryResponse(http.StatusPreconditionFailed, h412, have, total); v != recoveryRestartTarget {
		t.Fatalf("412 应 restart-required，实际 %v", v)
	}
	h416 := http.Header{}
	h416.Set("Content-Range", fmt.Sprintf("bytes */%d", have-1))
	if v := validateRecoveryResponse(http.StatusRequestedRangeNotSatisfiable, h416, have, total); v != recoveryRestartTarget {
		t.Fatalf("合法 416 N<=Have 应 restart-required，实际 %v", v)
	}
	// N>Have → 协议错误。
	h416.Set("Content-Range", fmt.Sprintf("bytes */%d", have+1))
	if v := validateRecoveryResponse(http.StatusRequestedRangeNotSatisfiable, h416, have, total); v != recoveryProtocolError {
		t.Fatalf("416 N>Have 应协议错误，实际 %v", v)
	}
	// 缺 Content-Range → 协议错误。
	if v := validateRecoveryResponse(http.StatusRequestedRangeNotSatisfiable, http.Header{}, have, total); v != recoveryProtocolError {
		t.Fatalf("416 缺头应协议错误，实际 %v", v)
	}
}

func TestR11NoStoreAndEncodingBounds(t *testing.T) {
	good := http.Header{}
	if v := validateRecoveryResponse(http.StatusOK, good, 0, 10); v != recoveryAccept {
		t.Fatalf("基线应接受: %v", v)
	}
	ns := good.Clone()
	ns.Set("Cache-Control", "no-store")
	if v := validateRecoveryResponse(http.StatusOK, ns, 0, 10); v != recoveryNoStore {
		t.Fatalf("no-store 应拒绝且不持久化: %v", v)
	}
	pr := good.Clone()
	pr.Set("Cache-Control", "private")
	if v := validateRecoveryResponse(http.StatusOK, pr, 0, 10); v != recoveryNoStore {
		t.Fatalf("private 应拒绝: %v", v)
	}
	gz := good.Clone()
	gz.Set("Content-Encoding", "gzip")
	if v := validateRecoveryResponse(http.StatusOK, gz, 0, 10); v != recoveryProtocolError {
		t.Fatalf("gzip 应拒绝: %v", v)
	}
}

// ---- R12 摘要错零成功字节 / no-store 错误头 ----

func TestR12DigestMismatchNoSuccessAndNoStore(t *testing.T) {
	g, _, _, _, _ := newConsensusFixture(t)
	w := httptest.NewRecorder()
	writeRecoveryError(w, http.StatusBadGateway, "502 恢复内容摘要不符")
	if w.Code != http.StatusBadGateway {
		t.Fatalf("状态码 %d", w.Code)
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control=%q，期望 no-store", got)
	}
	for _, k := range []string{"Content-Length", "ETag", "Last-Modified", "Content-Range", "Docker-Content-Digest"} {
		if w.Header().Get(k) != "" {
			t.Fatalf("残留成功头 %s", k)
		}
	}
	// 摘要比较函数：错摘要零字节进入缓存。
	body := []byte("trusted-layer")
	sum := sha256.Sum256(body)
	good := hex.EncodeToString(sum[:])
	if !bytesEqualDigest(body, good) {
		t.Fatal("正确摘要应相等")
	}
	if bytesEqualDigest(body, strings.Repeat("0", 64)) {
		t.Fatal("错误摘要不应相等")
	}
	_ = g
}

func TestR12PublishDedupRejectsCorruptTarget(t *testing.T) {
	g, _, _, _, tok := newConsensusFixture(t)
	body := []byte("layer-for-dedup")
	sha := sha256Hex(body)
	digest := "sha256:" + sha
	// 预先在 blob 路径放一个等长但损坏的目标文件。
	dst := g.cache.BlobPath(sha)
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("XXXX-for-dedup"), 0o444); err != nil {
		t.Fatal(err)
	}
	path := "/v2/library/alpine/blobs/" + digest
	r := httptest.NewRequest(http.MethodGet, "http://gw"+path, nil)
	r.SetBasicAuth("x", tok)
	r = r.WithContext(v2auth.WithRegistry(r.Context()))
	plan, err := g.regAd.PlanParsed(r, mustParsed(t, g, path))
	if err != nil {
		t.Fatal(err)
	}
	q, ok := g.qualifyRecovery(r, plan)
	if !ok {
		t.Fatal("资格校验失败")
	}
	w := httptest.NewRecorder()
	if _, ok := g.publishRecoveryBlob(w, plan, q, "/nonexistent-part", int64(len(body))); ok {
		t.Fatal("损坏目标必须 fail closed，不得复用")
	}
	if w.Code != http.StatusBadGateway {
		t.Fatalf("状态码 %d，期望 502", w.Code)
	}
}

// ---- R14 认证取消仲裁 ----

func TestR14AuthCancelArbitration(t *testing.T) {
	// attempt 取消但父仍活 → 保留 attempt 原因。
	actx, cancel := context.WithCancel(context.Background())
	if d := authCancelArbitration(actx, errors.New("auth error")); d != nil {
		t.Fatalf("未取消应返回 nil，实际 %v", d)
	}
	cancel()
	if d := authCancelArbitration(actx, errors.New("auth error")); !errors.Is(d, context.Canceled) {
		t.Fatalf("attempt 取消应保留错误链，实际 %v", d)
	}
	// budget 最高优先级。
	if d := authCancelArbitration(context.Background(), &unified.ExhaustedError{Kind: "P", Max: unified.PMax}); !unified.IsBudgetExhausted(d) {
		t.Fatalf("budget 应冒泡，实际 %v", d)
	}
	// 父取消优先于 attempt：scope 由已取消父 context 派生，用 scope 的真实原因。
	pctx, pcancel := context.WithCancelCause(context.Background())
	pcancel(fmt.Errorf("父取消原因"))
	sc, nerr := unified.NewScope(pctx, unified.ScopeConfig{}, nil)
	if nerr != nil {
		t.Fatal(nerr)
	}
	defer sc.Close()
	sctx := unified.WithScope(sc.Context(), sc)
	d := authCancelArbitration(sctx, errors.New("auth error"))
	if d == nil || !strings.Contains(fmt.Sprint(d), "父取消原因") {
		t.Fatalf("父取消应返回父 context 原因，实际 %v", d)
	}
}

// ---- token flight owner 可取消 ----

func TestTokenFlightOwnerCancelNotifiesFollowers(t *testing.T) {
	c := newTokenCache(8)
	key := tokenKey{Host: "registry.test", Scope: "repository:x:pull"}
	ch := v2auth.Challenge{Realm: "http://127.0.0.1:1/token", Service: "registry.test"}
	var calls atomic.Int32
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if calls.Add(1) == 1 {
			// leader：阻塞直到 owner 被取消。
			<-r.Context().Done()
			return nil, r.Context().Err()
		}
		// follower 重新竞争后的新 flight：快速结束，证明它不再被旧 owner 拖住。
		return nil, errors.New("token endpoint unavailable")
	})
	leaderCtx, cancel := context.WithCancel(context.Background())
	leaderDone := make(chan error, 1)
	go func() {
		_, err := c.get(leaderCtx, rt, key, ch, "repository:x:pull", nil)
		leaderDone <- err
	}()
	// 等 leader 真正进入 flight 并阻塞在 token 端点。
	deadline := time.Now().Add(2 * time.Second)
	for {
		c.mu.Lock()
		_, inFlight := c.flights[key]
		c.mu.Unlock()
		if inFlight || time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	followerCtx := context.Background()
	followerDone := make(chan error, 1)
	go func() {
		_, err := c.get(followerCtx, rt, key, ch, "repository:x:pull", nil)
		followerDone <- err
	}()
	// leader 父取消 → owner 取消 → follower 应快速被通知，不被 30s 拖住。
	cancel()
	select {
	case <-leaderDone:
	case <-time.After(3 * time.Second):
		t.Fatal("leader 未在取消后返回")
	}
	select {
	case <-followerDone:
	case <-time.After(3 * time.Second):
		t.Fatal("follower 未被及时通知")
	}
}

// newRecoverySingleFixture 起一个只有官方源、无镜像候选的 fixture：
// 保证冷流走单源且 total>0，真正建立恢复点。
func newRecoverySingleFixture(t *testing.T) (*Gateway, *regUpstream, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	cs, err := cache.New(filepath.Join(dir, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	up := &regUpstream{}
	srv := httptest.NewServer(up)
	t.Cleanup(srv.Close)
	ad := registryadapter.New("registry.test", 4<<30, 5*time.Minute)
	ad.Scheme = "http"
	ad.CacheOrigin = "registry.test"
	g := New(st, Options{
		Policies: testGatewayPolicy,
		Cache:    cs,
		MaxBytes: 256 << 20,
		Registry: ad,
		Guard:    safehttp.New(safehttp.Options{AllowLoopback: true}),
	})
	installLoopbackRoute(t, g, "registry.test", srv.URL[len("http://"):])
	plain, _, err := st.CreateToken("docker")
	if err != nil {
		t.Fatal(err)
	}
	return g, up, plain
}

// ---- R03 冷流建立 partial ----

func TestR03ColdStreamCreatesRecovery(t *testing.T) {
	g, up, tok := newRecoverySingleFixture(t)
	path := "/v2/library/alpine/blobs/" + up.blobDigest()
	w := blobGet(g, tok, path)
	if w.Code != http.StatusOK || w.Body.String() != string(blobBytes) {
		t.Fatalf("冷流失败：code=%d body=%q CL=%q", w.Code, w.Body.String(), w.Header().Get("Content-Length"))
	}
	// 完整冷下载已经全文校验并发布；不得留下重复恢复配对。
	dir := filepath.Join(g.CacheRoot(), "blob-recovery-v1")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读取恢复目录失败: %v (dir=%s)", err, dir)
	}
	var part, meta bool
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".part") {
			part = true
		}
		if strings.HasSuffix(e.Name(), ".json") {
			meta = true
		}
	}
	if part || meta {
		t.Fatalf("完整冷流不得残留恢复配对: part=%v meta=%v entries=%v", part, meta, entries)
	}
	_, plan := stagePlan(t, g, tok, path)
	e, err := g.st.CacheGet(plan.CacheKey)
	if err != nil || e == nil || e.SHA256 != sha256Hex(blobBytes) || e.Verify != store.VerifyVerified {
		t.Fatalf("完整冷流应建立可信索引: e=%+v err=%v", e, err)
	}
	got, err := os.ReadFile(g.cache.BlobPath(e.SHA256))
	if err != nil || string(got) != string(blobBytes) {
		t.Fatalf("完整 blob 不符: %q %v", got, err)
	}
}

// ---- R04 H2 失败终止（panic(http.ErrAbortHandler) 在 ServeHTTP goroutine） ----

func TestR04H2AbortHandler(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("partial"))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		// 真实 http.Server 下：无 hijack（H2）→ panic ErrAbortHandler。
		abortBlobResponse(w, r)
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()

	cli := &http.Client{Transport: &http.Transport{ForceAttemptHTTP2: true}}
	resp, err := cli.Get(srv.URL)
	if err != nil {
		// 服务端在首字节前 panic 时客户端直接拿到 transport 错误，也算非成功终止。
		return
	}
	defer resp.Body.Close()
	_, err = io.ReadAll(resp.Body)
	if err == nil {
		t.Fatal("读取被中止的 H2 响应必须得到非 nil 错误")
	}
	if errors.Is(err, io.EOF) {
		t.Fatal("不得是纯 EOF 成功")
	}
}

// ---- R07 跨源 Range 完整正确 / 不外发旧条件头 ----

func TestR07CrossSourceRangeRecovery(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	cs, err := cache.New(filepath.Join(dir, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	body := []byte("cross-source-layer-bytes-0123456789")
	sha := sha256Hex(body)
	half := len(body) / 2
	var seenRange, seenIfRange, seenAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/token") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"token":"tok123","expires_in":300}`)
			return
		}
		seenRange = r.Header.Get("Range")
		seenIfRange = r.Header.Get("If-Range")
		seenAuth = r.Header.Get("If-None-Match") + r.Header.Get("If-Modified-Since")
		want := fmt.Sprintf("bytes=%d-", half)
		if seenRange != want {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", half, len(body)-1, len(body)))
		w.Header().Set("Content-Length", strconv.Itoa(len(body)-half))
		w.Header().Set("Content-Encoding", "identity")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(body[half:])
	}))
	defer srv.Close()
	ad := registryadapter.New("registry.test", 4<<30, 5*time.Minute)
	ad.Scheme = "http"
	ad.CacheOrigin = "registry.test"
	g := New(st, Options{
		Policies: testGatewayPolicyOfficialOnly{},
		Cache:    cs,
		MaxBytes: 256 << 20,
		Registry: ad,
		Guard:    safehttp.New(safehttp.Options{AllowLoopback: true}),
	})
	installLoopbackRoute(t, g, "registry.test", srv.URL[len("http://"):])
	token, _, err := st.CreateToken("docker")
	if err != nil {
		t.Fatal(err)
	}

	p := "/v2/library/alpine/blobs/sha256:" + sha
	r := httptest.NewRequest(http.MethodGet, "http://gw"+p, nil)
	r.SetBasicAuth("x", token)
	r = r.WithContext(v2auth.WithRegistry(r.Context()))
	plan, err := g.regAd.PlanParsed(r, mustParsed(t, g, p))
	if err != nil {
		t.Fatal(err)
	}
	q, ok := g.qualifyRecovery(r, plan)
	if !ok {
		t.Fatal("资格校验失败")
	}
	// 造一个具有合法前缀的新 namespace partial。
	sess, err := g.cache.AcquireRecovery(r.Context(), q.identity)
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.Begin(int64(len(body))); err != nil {
		t.Fatal(err)
	}
	if n, err := sess.Append(body[:half]); err != nil || n != half {
		t.Fatalf("Append: n=%d err=%v", n, err)
	}
	if err := sess.Checkpoint(&cache.RecoveryMeta{
		IdentitySHA256: q.identity,
		CacheKey:       q.cacheKey,
		LogicalHost:    q.host,
		Repo:           q.repo,
		Digest:         q.digest,
		Total:          int64(len(body)),
		Have:           int64(half),
		PrefixSHA256:   sha256Hex(body[:half]),
	}); err != nil {
		t.Fatal(err)
	}
	sess.Release()

	w := httptest.NewRecorder()
	if !g.tryRecovery(w, r, plan) {
		t.Fatal("已有 partial 应进入恢复引擎")
	}
	if w.Code != http.StatusOK || w.Body.String() != string(body) {
		t.Fatalf("恢复结果: code=%d body=%q", w.Code, w.Body.String())
	}
	if seenRange != fmt.Sprintf("bytes=%d-", half) {
		t.Fatalf("Range=%q，期望 bytes=%d-", seenRange, half)
	}
	if seenIfRange != "" || seenAuth != "" {
		t.Fatalf("外发了旧条件头: If-Range=%q If-None/Mod=%q", seenIfRange, seenAuth)
	}
	if e, _ := st.CacheGet(plan.CacheKey); e == nil || e.SHA256 != sha {
		t.Fatalf("恢复后索引不正确: %+v", e)
	}
}

// testGatewayPolicyOfficialOnly 让官方直连（sourceID=0）可解析，候选不参与。
type testGatewayPolicyOfficialOnly struct{}

func (testGatewayPolicyOfficialOnly) Resolve(ctx context.Context, sourceID int64, host string) (v2auth.PolicySnapshot, error) {
	return v2auth.OfficialPolicy{}.Resolve(ctx, sourceID, host)
}

// ---- R12/R22 指标增量 ----

func TestR22RecoveryMetricsIncrement(t *testing.T) {
	before := metrics.BlobRecoveryCountersSnapshot()
	metrics.BlobRecoveryDigestMismatch()
	metrics.BlobRecoveryServe()
	metrics.BlobRecoveryBytes(42)
	metrics.BlobRecoveryStreamTruncated()
	after := metrics.BlobRecoveryCountersSnapshot()
	if after.DigestMismatch != before.DigestMismatch+1 {
		t.Fatal("摘要不符计数未增量")
	}
	if after.Serve != before.Serve+1 {
		t.Fatal("恢复服务计数未增量")
	}
	if after.Bytes != before.Bytes+42 {
		t.Fatal("恢复字节计数未增量")
	}
	if after.StreamTruncated != before.StreamTruncated+1 {
		t.Fatal("流式截断计数未增量")
	}
}

// ---- 去重 meta 字段一致性 ----

func TestRecoveryMetaMatchesIdentity(t *testing.T) {
	q := recoveryQualified{
		cacheKey: "docker:blob:sha256:abc",
		identity: strings.Repeat("a", 64),
		host:     "registry.test",
		repo:     "library/alpine",
		digest:   "sha256:" + strings.Repeat("b", 64),
		maxBytes: 1 << 30,
	}
	good := &cache.RecoveryMeta{
		CacheKey:    q.cacheKey,
		LogicalHost: q.host,
		Repo:        q.repo,
		Digest:      q.digest,
		Total:       100,
		Have:        40,
	}
	if !recoveryMetaMatches(good, q) {
		t.Fatal("一致的 meta 应匹配")
	}
	bad := *good
	bad.Repo = "other"
	if recoveryMetaMatches(&bad, q) {
		t.Fatal("repo 不符应拒绝")
	}
	bad = *good
	bad.Have = bad.Total + 1
	if recoveryMetaMatches(&bad, q) {
		t.Fatal("越界 have 应拒绝")
	}
}

var _ = adapter.ResourceBlob

// ---- G3 复核修复：具名回归测试（跨请求 RED / R06 legacy / SEC-G3-01/02/03） ----

// stageBlobUpstream 是两阶段 blob 源：phase0 声明全长但只吐前半段后直接断开
// socket（真实断流，建立 partial）；phase1 严格按 Range 吐 206 余下字节；
// phase2 返回多值 Cache-Control（第二行 no-store）的完整 200。
type stageBlobUpstream struct {
	mu       sync.Mutex
	full     []byte
	half     int
	phase    int
	ranges   []string
	ifRanges []string
	// 可选尾部 gate：phase1 写完 206 头后通知 tailStarted，再等 tailRelease
	// 才写尾部字节。nil 时行为不变。
	tailStarted chan struct{}
	tailRelease chan struct{}
}

func (u *stageBlobUpstream) setTailGate(started, release chan struct{}) {
	u.mu.Lock()
	u.tailStarted, u.tailRelease = started, release
	u.mu.Unlock()
}

func (u *stageBlobUpstream) setPhase(p int) {
	u.mu.Lock()
	u.phase = p
	u.mu.Unlock()
}

func (u *stageBlobUpstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/v2/" {
		_, _ = io.WriteString(w, "{}")
		return
	}
	if !strings.Contains(r.URL.Path, "/blobs/") {
		http.NotFound(w, r)
		return
	}
	u.mu.Lock()
	u.ranges = append(u.ranges, r.Header.Get("Range"))
	u.ifRanges = append(u.ifRanges, r.Header.Get("If-Range")+"|"+r.Header.Get("If-None-Match"))
	phase := u.phase
	u.mu.Unlock()
	digest := "sha256:" + sha256Hex(u.full)
	switch phase {
	case 0: // 真实断流：声明全长，只写前半段，随后 hijack 直接关连接。
		w.Header().Set("Content-Length", strconv.Itoa(len(u.full)))
		w.Header().Set("Docker-Content-Digest", digest)
		w.Header().Set("ETag", `"stage-etag"`)
		w.Header().Set("Last-Modified", time.Unix(1700000000, 0).UTC().Format(http.TimeFormat))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(u.full[:u.half])
		// 不写满声明的 Content-Length：net/http 会在 handler 返回后关闭连接，
		// 客户端读到前半段后得到 io.ErrUnexpectedEOF（真实断流）。
	case 2: // 多值 Cache-Control：第一行 public，第二行 no-store。
		w.Header().Add("Cache-Control", "public")
		w.Header().Add("Cache-Control", "no-store")
		w.Header().Set("Content-Length", strconv.Itoa(len(u.full)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(u.full)
	default: // phase1：严格 206 余下字节。
		want := fmt.Sprintf("bytes=%d-", u.half)
		if r.Header.Get("Range") != want {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", u.half, len(u.full)-1, len(u.full)))
		w.Header().Set("Content-Length", strconv.Itoa(len(u.full)-u.half))
		w.Header().Set("Content-Encoding", "identity")
		w.WriteHeader(http.StatusPartialContent)
		// 显式 flush，让客户端在尾部字节到达前就能拿到 206 响应头；
		// 否则 net/http 会把头缓冲到首次 Write，gate 卡住时客户端一直等头。
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		u.mu.Lock()
		started, release := u.tailStarted, u.tailRelease
		u.mu.Unlock()
		if started != nil {
			close(started)
		}
		if release != nil {
			<-release
		}
		_, _ = w.Write(u.full[u.half:])
	}
}

func newStageBlobFixture(t *testing.T) (*Gateway, *store.Store, *stageBlobUpstream, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	cs, err := cache.New(filepath.Join(dir, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	up := &stageBlobUpstream{full: blobBytes, half: len(blobBytes) / 2}
	srv := httptest.NewServer(up)
	t.Cleanup(srv.Close)
	ad := registryadapter.New("registry.test", 4<<30, 5*time.Minute)
	ad.Scheme = "http"
	ad.CacheOrigin = "registry.test"
	g := New(st, Options{
		Policies: testGatewayPolicy,
		Cache:    cs,
		MaxBytes: 256 << 20,
		Registry: ad,
		Guard:    safehttp.New(safehttp.Options{AllowLoopback: true}),
	})
	installLoopbackRoute(t, g, "registry.test", srv.URL[len("http://"):])
	plain, _, err := st.CreateToken("docker")
	if err != nil {
		t.Fatal(err)
	}
	return g, st, up, plain
}

// stagePlan 为给定请求构造资格 Plan，供测试直接塞 partial / 校验身份。
func stagePlan(t *testing.T, g *Gateway, tok, path string) (*http.Request, *adapter.Plan) {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "http://gw"+path, nil)
	r.SetBasicAuth("x", tok)
	r = r.WithContext(v2auth.WithRegistry(r.Context()))
	plan, err := g.regAd.PlanParsed(r, mustParsed(t, g, path))
	if err != nil {
		t.Fatal(err)
	}
	return r, plan
}

func stageRecoveryFiles(g *Gateway) (dir string, metas []string) {
	dir = filepath.Join(g.CacheRoot(), "blob-recovery-v1")
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".json") {
			metas = append(metas, filepath.Join(dir, e.Name()))
		}
	}
	return dir, metas
}

// TestR03CrossRequestColdRecoveryResume 是 G3-B1 的跨请求真实 RED：
// 第一次 cold GET 由上游真实断流建立 partial；第二次真实 GET 必须命中恢复
// 引擎（不是手工塞 meta），断言 X-ML-Cache 为恢复/续传标记、未回退 MISS、
// 且 partial 未被误 Drop。冷建 meta 缺身份字段时本用例必 FAIL。
func TestR03CrossRequestColdRecoveryResume(t *testing.T) {
	g, _, up, tok := newStageBlobFixture(t)
	path := "/v2/library/alpine/blobs/" + "sha256:" + sha256Hex(blobBytes)

	// 第一次：真实断流（phase0）。
	w1 := blobGet(g, tok, path)
	if w1.Code != http.StatusOK {
		t.Fatalf("首次断流前状态码=%d", w1.Code)
	}
	_, metas := stageRecoveryFiles(g)
	if len(metas) != 1 {
		t.Fatalf("首次断流应恰好建立一个新 namespace meta，实际 %d", len(metas))
	}
	cold, err := cache.ReadRecoveryMetaSnapshot(metas[0], strings.TrimSuffix(filepath.Base(metas[0]), ".json"))
	if err != nil {
		t.Fatal(err)
	}
	if cold == nil {
		t.Fatal("首次断流 meta 快照为空")
	}
	// P0 核心断言：冷建 meta 必须带完整身份字段，否则下次请求必然不匹配。
	if cold.CacheKey == "" || cold.LogicalHost == "" || cold.Repo == "" || cold.Digest == "" {
		t.Fatalf("冷建 meta 缺身份字段，跨请求恢复必失效: %+v", cold)
	}
	if cold.Have <= 0 || cold.Have >= cold.Total {
		t.Fatalf("首次断流应留下部分进度: %+v", cold)
	}

	// 第二次：上游改为严格 206 续传（phase1），真实 GET 必须命中恢复。
	before := metrics.BlobRecoveryCountersSnapshot()
	up.setPhase(1)
	w2 := blobGet(g, tok, path)
	after := metrics.BlobRecoveryCountersSnapshot()
	if w2.Code != http.StatusOK || w2.Body.String() != string(blobBytes) {
		t.Fatalf("第二次恢复结果: code=%d body=%q", w2.Code, w2.Body.String())
	}
	if after.Serve != before.Serve+1 {
		t.Fatalf("第二次 GET 未命中恢复引擎（Serve 未增量）: before=%+v after=%+v", before, after)
	}
	// X-ML-Cache=RESUME/RECOVER（续传命中），绝不能是 MISS（说明 partial 被 Drop 后重下）。
	if got := w2.Header().Get("X-ML-Cache"); got != "RECOVER" && got != "RESUME" {
		t.Fatalf("第二次 GET 应命中恢复/续传，X-ML-Cache=%q", got)
	}
	up.mu.Lock()
	ranges := append([]string(nil), up.ranges...)
	ifRanges := append([]string(nil), up.ifRanges...)
	up.mu.Unlock()
	if len(ranges) != 2 || ranges[1] != fmt.Sprintf("bytes=%d-", up.half) {
		t.Fatalf("恢复请求应只发 Range=bytes=%d-，实际 ranges=%v", up.half, ranges)
	}
	if ifRanges[1] != "|" {
		t.Fatalf("恢复不得外发旧 If-Range/If-None-Match: %v", ifRanges)
	}
}

// TestR06LegacyProvisionalImport 是 G3-B2 的 serveBlob 层具名测试：
// 旧 3.5.29 partial 作为不可信 provisional 字节被导入新身份 session，
// 只按新身份补足并做全文可信 SHA 才交付；旧 metadata URL 绝不拨号。
func TestR06LegacyProvisionalImport(t *testing.T) {
	g, st, up, tok := newStageBlobFixture(t)
	up.setPhase(1)
	var legacyHits atomic.Int32
	legacySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		legacyHits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer legacySrv.Close()

	path := "/v2/library/alpine/blobs/" + "sha256:" + sha256Hex(blobBytes)
	_, plan := stagePlan(t, g, tok, path)

	// 造旧 partial 与其 metadata（URL 指向计数服务，用于证明零拨号）。
	partPath, metaPath := g.cache.PartialPaths(plan.CacheKey)
	if err := os.MkdirAll(filepath.Dir(partPath), 0o755); err != nil {
		t.Fatal(err)
	}
	half := len(blobBytes) / 2
	if err := os.WriteFile(partPath, blobBytes[:half], 0o644); err != nil {
		t.Fatal(err)
	}
	oldMeta := cache.PartialMeta{
		URL:     legacySrv.URL + "/legacy-metadata.json",
		ETag:    `"legacy-etag"`,
		Size:    int64(len(blobBytes)),
		Have:    int64(half),
		Updated: time.Now().Unix(),
	}
	b, err := json.Marshal(oldMeta)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(metaPath, b, 0o644); err != nil {
		t.Fatal(err)
	}

	before := metrics.BlobRecoveryCountersSnapshot()
	w := blobGet(g, tok, path)
	after := metrics.BlobRecoveryCountersSnapshot()
	if w.Code != http.StatusOK || w.Body.String() != string(blobBytes) {
		t.Fatalf("legacy 恢复结果: code=%d body=%q", w.Code, w.Body.String())
	}
	if after.Serve != before.Serve+1 {
		t.Fatalf("legacy 字节须经恢复引擎全文校验后交付: before=%+v after=%+v", before, after)
	}
	if n := legacyHits.Load(); n != 0 {
		t.Fatalf("旧 metadata URL 被拨号 %d 次，必须为零", n)
	}
	// 导入成功后旧配对必须被删除。
	if _, err := os.Stat(partPath); !os.IsNotExist(err) {
		t.Fatalf("旧 partial 应在导入成功后删除: err=%v", err)
	}
	if e, _ := st.CacheGet(plan.CacheKey); e == nil || e.SHA256 != sha256Hex(blobBytes) {
		t.Fatalf("legacy 恢复后索引不正确: %+v", e)
	}
	up.mu.Lock()
	ranges := append([]string(nil), up.ranges...)
	up.mu.Unlock()
	if len(ranges) != 1 || ranges[0] != fmt.Sprintf("bytes=%d-", half) {
		t.Fatalf("恢复应只按 Range=bytes=%d- 补足余下字节，实际 %v", half, ranges)
	}
}

// TestG3MultiValueNoStoreNoRecoveryRecord 是 SEC-G3-03 的真实响应反例：
// 上游返回两行 Cache-Control（public + no-store），恢复引擎必须零追加、
// 零持久化、502 no-store，并清理本 Identity 的恢复记录。
func TestG3MultiValueNoStoreNoRecoveryRecord(t *testing.T) {
	// 纯函数层先钉死多值解析。
	h := http.Header{}
	h.Add("Cache-Control", "public")
	h.Add("Cache-Control", "no-store")
	if v := validateRecoveryResponse(http.StatusOK, h, 0, 10); v != recoveryNoStore {
		t.Fatalf("多值 Cache-Control 的 no-store 必须被检出，实际 %v", v)
	}

	g, st, up, tok := newStageBlobFixture(t)
	up.setPhase(2) // 真实多值响应
	path := "/v2/library/alpine/blobs/" + "sha256:" + sha256Hex(blobBytes)
	r, plan := stagePlan(t, g, tok, path)
	q, ok := g.qualifyRecovery(r, plan)
	if !ok {
		t.Fatal("资格校验失败")
	}

	// 造一个具有合法前缀的新 namespace partial，使第二次进入恢复引擎。
	sess, err := g.cache.AcquireRecovery(r.Context(), q.identity)
	if err != nil {
		t.Fatal(err)
	}
	half := len(blobBytes) / 2
	if err := sess.Begin(int64(len(blobBytes))); err != nil {
		t.Fatal(err)
	}
	if n, err := sess.Append(blobBytes[:half]); err != nil || n != half {
		t.Fatalf("Append: n=%d err=%v", n, err)
	}
	cm := newRecoveryMetaFor(q, int64(len(blobBytes)), int64(half), "official", sha256Hex(blobBytes[:half]))
	if err := sess.Checkpoint(cm); err != nil {
		t.Fatal(err)
	}
	sess.Release()

	w := blobGet(g, tok, path)
	if w.Code != http.StatusBadGateway {
		t.Fatalf("多值 no-store 应 502，实际 %d", w.Code)
	}
	if got := w.Header().Get("X-ML-Cache"); got != "" {
		t.Fatalf("失败响应不得残留成功头 X-ML-Cache=%q", got)
	}
	// 零持久化：不得写缓存索引，且本 Identity 恢复记录被清理。
	if e, _ := st.CacheGet(plan.CacheKey); e != nil {
		t.Fatalf("no-store 响应不得写缓存索引: %+v", e)
	}
	_, metas := stageRecoveryFiles(g)
	if len(metas) != 0 {
		t.Fatalf("no-store 应清理本 Identity 的恢复记录，残留 %d 个", len(metas))
	}
}

// TestG3LocalEgressNeverRelay 钉死 SEC-G3-01：LocalEgressError（含 Unwrap 链）
// 在流式与 settleTarget 两条路径都不得被当作可接力错误。
func TestG3LocalEgressNeverRelay(t *testing.T) {
	ctx := context.Background()
	for _, err := range []error{
		localAuthorization("missing independent token transport"),
		fmt.Errorf("doUpstream: %w", localAuthorization("wrapped")),
	} {
		if isRelayableTargetError(ctx, err) {
			t.Fatalf("LocalEgressError 不得接力: %v", err)
		}
		if !isTerminalTargetError(ctx, err) {
			t.Fatalf("LocalEgressError 应判为最高优先级终止: %v", err)
		}
	}
}

// TestG3TerminalBeatsGeneralPolicyZeroSuccessor 钉死 SEC-G3-02：
// 父取消/budget/local error 与 generalPolicy 同时出现时终止优先，零后继拨号。
func TestG3TerminalBeatsGeneralPolicyZeroSuccessor(t *testing.T) {
	// 流式路径：local+budget 叠加一般 policy missing，只拨首个目标。
	{
		g, _, _, _, tok := newConsensusFixture(t)
		g.sched = nil // 排除 lease 干扰，targets 仍含候选+官方。
		var calls atomic.Int32
		g.cli.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls.Add(1)
			return nil, fmt.Errorf("%w: %w", v2auth.ErrPolicyMissing, localAuthorization("no transport"))
		})
		path := "/v2/library/alpine/manifests/latest"
		r := httptest.NewRequest(http.MethodGet, "http://gw"+path, nil)
		r.SetBasicAuth("x", tok)
		r = r.WithContext(v2auth.WithRegistry(r.Context()))
		plan, err := g.regAd.PlanParsed(r, mustParsed(t, g, path))
		if err != nil {
			t.Fatal(err)
		}
		_, _, _, err = g.upstreamRequestFrom(r.Context(), plan, nil, nil)
		if err == nil {
			t.Fatal("应返回终止错误")
		}
		if n := calls.Load(); n != 1 {
			t.Fatalf("local+policy 叠加必须零后继拨号，实际拨号 %d 次", n)
		}
	}
	// budget+policy 叠加：同样零后继。
	{
		g, _, _, _, tok := newConsensusFixture(t)
		g.sched = nil
		var calls atomic.Int32
		g.cli.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls.Add(1)
			return nil, fmt.Errorf("%w: %w", v2auth.ErrPolicyMissing,
				&unified.ExhaustedError{Kind: "P", Max: unified.PMax})
		})
		path := "/v2/library/alpine/manifests/latest"
		r := httptest.NewRequest(http.MethodGet, "http://gw"+path, nil)
		r.SetBasicAuth("x", tok)
		r = r.WithContext(v2auth.WithRegistry(r.Context()))
		plan, err := g.regAd.PlanParsed(r, mustParsed(t, g, path))
		if err != nil {
			t.Fatal(err)
		}
		_, _, _, err = g.upstreamRequestFrom(r.Context(), plan, nil, nil)
		if err == nil {
			t.Fatal("应返回终止错误")
		}
		if n := calls.Load(); n != 1 {
			t.Fatalf("budget+policy 叠加必须零后继拨号，实际拨号 %d 次", n)
		}
	}
	// settleTarget 路径：父取消+policy 叠加必须 settleAbort 而非 settleNext。
	{
		g, _, _, _, tok := newConsensusFixture(t)
		path := "/v2/library/alpine/manifests/latest"
		r := httptest.NewRequest(http.MethodGet, "http://gw"+path, nil)
		r.SetBasicAuth("x", tok)
		plan, err := g.regAd.PlanParsed(r, mustParsed(t, g, path))
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		combo := fmt.Errorf("%w: 父取消", v2auth.ErrPolicyMissing)
		action, _, _, _ := g.settleTarget(ctx, plan, fetchTarget{u: plan.Upstream}, time.Now(), nil, false, 0, combo, relaySequential)
		if action != settleAbort {
			t.Fatalf("父取消+policy 叠加应 settleAbort，实际 %v", action)
		}
	}
}
