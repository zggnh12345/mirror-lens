package gateway

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// observeWriter 在首次正文字节写出时发信号，用于断言“尾部未到但前缀已发出”。
type observeWriter struct {
	inner  *httptest.ResponseRecorder
	served chan struct{}
	once   sync.Once
}

func newObserveWriter() *observeWriter {
	return &observeWriter{inner: httptest.NewRecorder(), served: make(chan struct{})}
}

func (w *observeWriter) Header() http.Header { return w.inner.Header() }
func (w *observeWriter) WriteHeader(c int)   { w.inner.WriteHeader(c) }
func (w *observeWriter) Write(p []byte) (int, error) {
	n, err := w.inner.Write(p)
	if n > 0 {
		w.once.Do(func() { close(w.served) })
	}
	return n, err
}

// TestRecoveryStreamsVerifiedPrefixBeforeTail 钉死方案 B 的首字节语义：
// 恢复引擎在 206 响应头通过 no-store/协议校验后，必须立刻把已校验前缀发给
// 客户端，而不是等尾部全部下载、全文摘要、发布完成后才写第一个字节。
// 上游尾部被 gate 卡住时，客户端应已收到 200 与 body[:have]。
func TestRecoveryStreamsVerifiedPrefixBeforeTail(t *testing.T) {
	g, _, up, tok := newStageBlobFixture(t)
	body := blobBytes
	have := len(body) / 2
	up.full, up.half = body, have
	up.setPhase(1)

	r, plan := stagePlan(t, g, tok, "/v2/library/alpine/blobs/"+"sha256:"+sha256Hex(body))
	q, ok := g.qualifyRecovery(r, plan)
	if !ok {
		t.Fatal("恢复资格校验失败")
	}
	sess, err := g.cache.AcquireRecovery(r.Context(), q.identity)
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.Begin(int64(len(body))); err != nil {
		t.Fatal(err)
	}
	if n, err := sess.Append(body[:have]); err != nil || n != have {
		t.Fatalf("写入前缀失败: n=%d err=%v", n, err)
	}
	cm := newRecoveryMetaFor(q, int64(len(body)), int64(have), "official", sha256Hex(body[:have]))
	if err := sess.Checkpoint(cm); err != nil {
		t.Fatal(err)
	}
	sess.Release()

	started := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock() // 失败路径也要放行尾部，避免 cleanup 等待卡住的 handler
	up.setTailGate(started, release)

	w := newObserveWriter()
	done := make(chan bool, 1)
	go func() { done <- g.tryRecovery(w, r, plan) }()

	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("恢复未向上游请求尾部")
	}
	// 尾部字节被 gate 卡住；此刻客户端应已读到已校验前缀。
	select {
	case <-w.served:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("尾部未返回时客户端还没收到已校验前缀（首字节被结构性推迟）")
	}
	if got := w.inner.Result().StatusCode; got != http.StatusOK {
		t.Fatalf("前缀阶段应已写 200，实际 %d", got)
	}
	if got := w.inner.Body.Bytes(); !bytes.Equal(got, body[:have]) {
		t.Fatalf("尾部未到时应只见已校验前缀: got=%d want=%d", len(got), have)
	}

	unblock()
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("恢复引擎应返回 true")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("释放尾部后恢复未完成")
	}
	if got := w.inner.Body.Bytes(); !bytes.Equal(got, body) {
		t.Fatalf("最终正文不符: got=%d want=%d", len(got), len(body))
	}
}

// flushCounter 记录 Flush 调用次数的确定性 ResponseWriter。
type flushCounter struct {
	header  http.Header
	body    bytes.Buffer
	code    int
	flushes int
}

func newFlushCounter() *flushCounter { return &flushCounter{header: make(http.Header)} }

func (w *flushCounter) Header() http.Header         { return w.header }
func (w *flushCounter) WriteHeader(c int)           { w.code = c }
func (w *flushCounter) Write(p []byte) (int, error) { return w.body.Write(p) }
func (w *flushCounter) Flush()                      { w.flushes++ }

// TestRecoveryStreamCommitFlushes 确定性断言：commit 写完 200 + 已校验前缀后
// 必须调用 Flush，防止小前缀（<4KB）被 net/http 写缓冲推迟到 handler 返回。
// 用 fake writer 直接数 Flush 次数，不依赖真实 socket 的缓冲时机。
func TestRecoveryStreamCommitFlushes(t *testing.T) {
	g, _, _, tok := newStageBlobFixture(t)
	body := bytes.Repeat([]byte("small-prefix-0123456789abcdef"), 4096)
	r, plan := stagePlan(t, g, tok, "/v2/library/alpine/blobs/"+"sha256:"+sha256Hex(body))
	q, ok := g.qualifyRecovery(r, plan)
	if !ok {
		t.Fatal("恢复资格校验失败")
	}
	const have = 1024 // < 4KB
	w := newFlushCounter()
	s := &recoveryStream{
		w:      w,
		plan:   plan,
		q:      q,
		total:  int64(len(body)),
		prefix: bytes.NewReader(body[:have]),
		have:   have,
	}
	if err := s.commit(g); err != nil {
		t.Fatal(err)
	}
	if w.code != http.StatusOK {
		t.Fatalf("commit 应写 200，实际 %d", w.code)
	}
	if w.body.Len() != have || !bytes.Equal(w.body.Bytes(), body[:have]) {
		t.Fatalf("commit 应发已校验前缀 %dB，实际 %dB", have, w.body.Len())
	}
	if w.flushes < 1 {
		t.Fatal("commit 未调用 Flush，小前缀首字节会被服务端缓冲推迟")
	}
	// commit 幂等：再次调用不得重复写头/重复冲刷。
	if err := s.commit(g); err != nil {
		t.Fatal(err)
	}
	if w.flushes != 1 || w.body.Len() != have {
		t.Fatalf("重复 commit 不应重复冲刷/写前缀: flushes=%d body=%d", w.flushes, w.body.Len())
	}
}
