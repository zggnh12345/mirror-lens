package gateway

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/cache"
	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

func TestColdRecoveryBatchesAndSkipsNoProgress(t *testing.T) {
	cs, err := cache.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	q := recoveryQualified{cacheKey: "batch", host: "h", repo: "r", digest: "sha256:" + sha256Hex(nil)}
	q.identity = cache.RecoveryIdentityFor(q.cacheKey, q.host, q.repo, q.digest)
	sess, err := cs.AcquireRecovery(nil, q.identity)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Release()
	if err := sess.Begin(64 << 20); err != nil {
		t.Fatal(err)
	}
	rec := newColdRecovery(sess, q, 64<<20)
	if err := rec.append(bytes.Repeat([]byte("x"), 1<<20)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cs.Root(), "blob-recovery-v1", q.identity+".json")); !os.IsNotExist(err) {
		t.Fatalf("1MiB 不得触发字节阈值或发布空 meta: %v", err)
	}
	if err := rec.checkpoint(); err != nil {
		t.Fatal(err)
	}
	last := rec.lastCheckpoint
	if err := rec.checkpoint(); err != nil {
		t.Fatal(err)
	}
	if rec.lastCheckpoint != last {
		t.Fatal("无进度 checkpoint 必须直接去重")
	}
	rec.lastCheckpoint = time.Now().Add(-2 * time.Second)
	if err := rec.append([]byte("y")); err != nil {
		t.Fatal(err)
	}
	if rec.since != 0 {
		t.Fatal("1秒时间阈值必须 flush 新进度")
	}
	if err := rec.append([]byte("z")); err != nil {
		t.Fatal(err)
	}
	rec.release()
	loaded, err := cs.AcquireRecovery(nil, q.identity)
	if err != nil {
		t.Fatal(err)
	}
	defer loaded.Release()
	m, r, err := loaded.Load(q.identity)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if m.Have != (1<<20)+2 {
		t.Fatalf("低于阈值的退出进度未最终 flush: %+v", m)
	}
}

func TestColdRecoveryShortEOFFinalFlush(t *testing.T) {
	g, _, tok := newRecoverySingleFixture(t)
	path := "/v2/library/alpine/blobs/sha256:" + sha256Hex(blobBytes)
	r, plan := stagePlan(t, g, tok, path)
	q, ok := g.qualifyRecovery(r, plan)
	if !ok {
		t.Fatal("qualification")
	}
	half := len(blobBytes) / 2
	resp := &http.Response{StatusCode: 200, Header: http.Header{}, ContentLength: int64(len(blobBytes)), Body: io.NopCloser(bytes.NewReader(blobBytes[:half]))}
	g.streamBody(httptest.NewRecorder(), r, plan, resp, nil, &fetchTarget{u: plan.Upstream}, 0)
	sess, err := g.cache.TryAcquireRecovery(q.identity)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Release()
	m, reader, err := sess.Load(q.identity)
	if err != nil {
		t.Fatal(err)
	}
	if reader != nil {
		reader.Close()
	}
	if m == nil || m.Have != int64(half) {
		t.Fatalf("短 EOF 未达阈值也必须最终 flush: %+v", m)
	}
}

func TestRecoveryPublishDirSyncFailureNoIndex(t *testing.T) {
	g, _, tok := newRecoverySingleFixture(t)
	path := "/v2/library/alpine/blobs/sha256:" + sha256Hex(blobBytes)
	r, plan := stagePlan(t, g, tok, path)
	q, ok := g.qualifyRecovery(r, plan)
	if !ok {
		t.Fatal("qualification")
	}
	part := filepath.Join(t.TempDir(), "handmade-part")
	if err := os.WriteFile(part, blobBytes, 0644); err != nil {
		t.Fatal(err)
	}
	orig := recoverySyncDir
	recoverySyncDir = func(string) error { return errors.New("dir Sync EIO") }
	defer func() { recoverySyncDir = orig }()
	w := httptest.NewRecorder()
	f, published := g.publishRecoveryBlob(w, plan, q, part, int64(len(blobBytes)))
	if f != nil {
		f.Close()
	}
	if published {
		t.Fatal("目录 Sync 错误不得发布索引")
	}
	if w.Code != http.StatusInsufficientStorage {
		t.Fatalf("want 507 got %d", w.Code)
	}
	if e, _ := g.st.CacheGet(plan.CacheKey); e != nil {
		t.Fatalf("失败不得建立有效索引: %+v", e)
	}
}

type recoveryInterruptBody struct{ *bytes.Reader }

func (b recoveryInterruptBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	if err == io.EOF {
		return n, io.ErrUnexpectedEOF
	}
	return n, err
}
func (b recoveryInterruptBody) Close() error { return nil }

func TestRecoveryInterruptedTailFinalCheckpoint(t *testing.T) {
	g, _, tok := newRecoverySingleFixture(t)
	path := "/v2/library/alpine/blobs/sha256:" + sha256Hex(blobBytes)
	r, plan := stagePlan(t, g, tok, path)
	q, ok := g.qualifyRecovery(r, plan)
	if !ok {
		t.Fatal("qualification")
	}
	total := int64(4 << 20)
	sess, err := g.cache.AcquireRecovery(r.Context(), q.identity)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Release()
	if err := sess.Begin(total); err != nil {
		t.Fatal(err)
	}
	meta := newRecoveryMetaFor(q, total, 0, "official", "")
	prefix := bytes.Repeat([]byte("x"), (1<<20)+(512<<10))
	g.cli.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, ContentLength: total, Body: recoveryInterruptBody{bytes.NewReader(prefix)}}, nil
	})
	_, err = g.recoveryFetchLoop(httptest.NewRecorder(), r, plan, q, sess, 0, total, meta, nil)
	if err == nil {
		t.Fatal("断流必须报错")
	}
	m, reader, err := sess.Load(q.identity)
	if err != nil {
		t.Fatalf("未达阈值断流必须最终 flush: %v", err)
	}
	if reader != nil {
		reader.Close()
	}
	if m == nil || m.Have != int64(len(prefix)) {
		t.Fatalf("最后进度不符: %+v", m)
	}
}

type recoveryObservingWriter struct {
	*httptest.ResponseRecorder
	check   func()
	headers int
}

func (w *recoveryObservingWriter) Write(p []byte) (int, error) {
	if w.check != nil {
		w.check()
	}
	return w.ResponseRecorder.Write(p)
}
func (w *recoveryObservingWriter) WriteHeader(code int) {
	w.headers++
	w.ResponseRecorder.WriteHeader(code)
}

func TestColdRecoverySingleWriterAndCorruptDedupNoSecondResponse(t *testing.T) {
	g, _, tok := newRecoverySingleFixture(t)
	path := "/v2/library/alpine/blobs/sha256:" + sha256Hex(blobBytes)
	r, plan := stagePlan(t, g, tok, path)
	q, ok := g.qualifyRecovery(r, plan)
	if !ok {
		t.Fatal("qualification")
	}
	dst := g.cache.BlobPath(q.sha)
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		t.Fatal(err)
	}
	bad := bytes.Repeat([]byte("!"), len(blobBytes))
	if err := os.WriteFile(dst, bad, 0444); err != nil {
		t.Fatal(err)
	}
	legacy, _ := g.cache.PartialPaths(plan.CacheKey)
	observed := false
	w := &recoveryObservingWriter{ResponseRecorder: httptest.NewRecorder()}
	w.check = func() {
		observed = true
		if _, err := os.Stat(legacy); !os.IsNotExist(err) {
			t.Errorf("session 已建立时不得有 legacy 双写: %v", err)
		}
		if _, err := os.Stat(g.recoveryPartPath(q.identity)); err != nil {
			t.Errorf("写客户端前 session 数据应存在: %v", err)
		}
	}
	resp := &http.Response{StatusCode: 200, Header: http.Header{}, ContentLength: int64(len(blobBytes)), Body: io.NopCloser(bytes.NewReader(blobBytes))}
	g.streamBody(w, r, plan, resp, nil, &fetchTarget{u: plan.Upstream}, 0)
	if !observed {
		t.Fatal("未实际流式写出")
	}
	if w.headers != 1 || !bytes.Equal(w.Body.Bytes(), blobBytes) {
		t.Fatalf("发布失败不得二次响应: headers=%d body=%q", w.headers, w.Body.Bytes())
	}
	if e, _ := g.st.CacheGet(plan.CacheKey); e != nil {
		t.Fatalf("等长损坏目标不得建立索引: %+v", e)
	}
	got, err := os.ReadFile(dst)
	if err != nil || !bytes.Equal(got, bad) {
		t.Fatal("不得覆盖损坏共享目标")
	}
}

type recoveryGatedBody struct {
	data   []byte
	gate   chan struct{}
	offset int
}

func (b *recoveryGatedBody) Read(p []byte) (int, error) {
	if b.offset == 1 {
		<-b.gate
	}
	if b.offset == len(b.data) {
		return 0, io.EOF
	}
	p[0] = b.data[b.offset]
	b.offset++
	return 1, nil
}
func (b *recoveryGatedBody) Close() error { return nil }

func TestColdRecoveryWriteFailureRetainsNetworkIntegrity(t *testing.T) {
	g, _, tok := newRecoverySingleFixture(t)
	path := "/v2/library/alpine/blobs/sha256:" + sha256Hex(blobBytes)
	r, plan := stagePlan(t, g, tok, path)
	r = r.WithContext(context.WithValue(r.Context(), http.ServerContextKey, &http.Server{}))
	q, ok := g.qualifyRecovery(r, plan)
	if !ok {
		t.Fatal("qualification")
	}
	bad := append([]byte(nil), blobBytes...)
	bad[len(bad)-1] ^= 1
	body := &recoveryGatedBody{data: bad, gate: make(chan struct{})}
	legacy, _ := g.cache.PartialPaths(plan.CacheKey)
	w := &recoveryObservingWriter{ResponseRecorder: httptest.NewRecorder()}
	first := true
	w.check = func() {
		if _, err := os.Stat(legacy); !os.IsNotExist(err) {
			t.Errorf("写盘失败后不得中段启动 legacy: %v", err)
		}
		if first {
			first = false
			if err := os.Remove(g.recoveryPartPath(q.identity)); err != nil {
				t.Fatal(err)
			}
			time.Sleep(1050 * time.Millisecond) // 下一字节触发真实 checkpoint stat 故障
			close(body.gate)
		}
	}
	before := g.verifyFail.Load()
	resp := &http.Response{StatusCode: 200, Header: http.Header{}, ContentLength: int64(len(bad)), Body: body}
	var aborted any
	func() {
		defer func() { aborted = recover() }()
		g.streamBody(w, r, plan, resp, nil, &fetchTarget{u: plan.Upstream}, 0)
	}()
	if aborted != http.ErrAbortHandler {
		t.Fatalf("session 失败后坏摘要仍必须异常终止: %v", aborted)
	}
	if g.verifyFail.Load() != before+1 {
		t.Fatal("network integrity 检查未命中")
	}
	if w.headers != 1 {
		t.Fatalf("不得第二响应: %d", w.headers)
	}
	if e, _ := g.st.CacheGet(plan.CacheKey); e != nil {
		t.Fatalf("不得建立坏内容索引: %+v", e)
	}
	next, err := g.cache.TryAcquireRecovery(q.identity)
	if err != nil {
		t.Fatalf("失败会话锁未释放: %v", err)
	}
	next.Release()
}

func TestRecoveryPublishDBFailureLeavesNoIndex(t *testing.T) {
	g, _, tok := newRecoverySingleFixture(t)
	path := "/v2/library/alpine/blobs/sha256:" + sha256Hex(blobBytes)
	r, plan := stagePlan(t, g, tok, path)
	q, ok := g.qualifyRecovery(r, plan)
	if !ok {
		t.Fatal("qualification")
	}
	sess, err := g.cache.AcquireRecovery(r.Context(), q.identity)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Release()
	if err := sess.Begin(int64(len(blobBytes))); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append(blobBytes); err != nil {
		t.Fatal(err)
	}
	if err := g.st.Close(); err != nil {
		t.Fatal(err)
	}
	f, err := g.publishRecoveryBlobResult(plan, q, g.recoveryPartPath(q.identity), int64(len(blobBytes)), sess, nil)
	if f != nil {
		f.Close()
	}
	if err == nil {
		t.Fatal("DB 失败必须返回错误")
	}
	check, err := store.Open(filepath.Join(filepath.Dir(g.CacheRoot()), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer check.Close()
	if entry, err := check.CacheGet(plan.CacheKey); err != nil || entry != nil {
		t.Fatalf("重开 DB 不得有有效索引: %+v %v", entry, err)
	}
	// 关闭 DB 阻止任何索引事务；rename 已发生，只能遗留无索引 GC 孤儿。
	got, err := os.ReadFile(g.cache.BlobPath(q.sha))
	if err != nil || !bytes.Equal(got, blobBytes) {
		t.Fatalf("应保留完整无索引孤儿: %v", err)
	}
	if _, err := sess.Append([]byte("!")); err == nil {
		t.Fatal("DB 失败后亦不得改已发布数据")
	}
}

// 崩溃丢尾后从较早进度点回退续传，必须 200 交付并落索引，不得 507 整份重下。
func TestRecoveryRewindAfterTruncatedTailServesFull(t *testing.T) {
	g, _, tok := newRecoverySingleFixture(t)
	path := "/v2/library/alpine/blobs/sha256:" + sha256Hex(blobBytes)
	r, plan := stagePlan(t, g, tok, path)
	q, ok := g.qualifyRecovery(r, plan)
	if !ok {
		t.Fatal("qualification")
	}
	total := int64(len(blobBytes))
	sess, err := g.cache.AcquireRecovery(nil, q.identity)
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.Begin(total); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append(blobBytes[:10]); err != nil {
		t.Fatal(err)
	}
	if err := sess.SaveProgress(newRecoveryMetaFor(q, total, 10, "official", "")); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append(blobBytes[10:20]); err != nil {
		t.Fatal(err)
	}
	if err := sess.SaveProgress(newRecoveryMetaFor(q, total, 20, "official", "")); err != nil {
		t.Fatal(err)
	}
	sess.Release()
	if err := os.Truncate(g.recoveryPartPath(q.identity), 10); err != nil {
		t.Fatal(err)
	}

	g.cli.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		body := blobBytes[10:]
		h := http.Header{}
		h.Set("Content-Range", fmt.Sprintf("bytes 10-%d/%d", total-1, total))
		return &http.Response{StatusCode: http.StatusPartialContent, Header: h,
			ContentLength: int64(len(body)), Body: io.NopCloser(bytes.NewReader(body))}, nil
	})
	w := httptest.NewRecorder()
	if !g.tryRecovery(w, r, plan) {
		t.Fatal("tryRecovery 未处理")
	}
	if w.Code != http.StatusOK {
		t.Fatalf("回退续传应 200，实际 %d: %s", w.Code, w.Body.String())
	}
	if !bytes.Equal(w.Body.Bytes(), blobBytes) {
		t.Fatalf("回退续传内容不符: %q", w.Body.Bytes())
	}
	entry, err := g.st.CacheGet(plan.CacheKey)
	if err != nil || entry == nil {
		t.Fatalf("回退续传应落索引: %+v %v", entry, err)
	}
}

func TestRecoveryTargetRelayableCandidatePolicyMissing(t *testing.T) {
	errPolicy := fmt.Errorf("%w: 候选源跨 Origin 重定向未授权", v2auth.ErrPolicyMissing)
	if !recoveryTargetRelayable(context.Background(), 7, errPolicy) {
		t.Fatal("候选源的跨 Origin 拒绝必须可接力到下一个目标")
	}
	if recoveryTargetRelayable(context.Background(), 0, errPolicy) {
		t.Fatal("官方目标缺策略不应按候选源故障接力")
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if recoveryTargetRelayable(canceled, 7, errPolicy) {
		t.Fatal("父上下文取消必须终止，不得把取消包装成候选源故障接力")
	}
	if recoveryTargetRelayable(context.Background(), 7, fmt.Errorf("%w: 源被删除", v2auth.ErrPolicyMissing)) != true {
		t.Fatal("候选源自身策略缺失属于该源不可用，应接力下一个目标")
	}
}
