package gateway

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/cache"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// G6 共享 fixture（任务书 §15.1，候选树内提交 G6F）：跨版本正式对照的
// 流式 benchmark。本文件只依赖基线 89b077a 已存在的生产符号，禁止引用
// 3.5.36 新增符号，同一份字节必须能在基线树与候选树分别编译运行。
//
// BenchmarkStreamBodySingleSourceNoHandover 测的是功能开关
// ZeroStallBlobHandoverEnabled 关闭（生产默认）时的普通单源 blob 流式
// 路径：响应头提交 → reader generation goroutine → 64KiB 分块主循环
// （writeChunk、maybeStartHO/tryCompleteHO 每块评估）→ BYPASS 收尾
// （不落盘、不建恢复会话、不记源账）。正文为固定 1 MiB，写出端是
// 计数型 ResponseWriter（不做网络/磁盘 IO），使两树样本只差生产代码本身。

// g6StreamBody 是固定 1 MiB 正文；字节由本文件内容决定，两树必须逐字节
// 一致（cmp + sha256sum 核验，见 docs/evidence/3.5.36/g6/PLAN-G6-FREEZE.txt）。
var g6StreamBody = func() []byte {
	p := make([]byte, 64)
	for i := range p {
		p[i] = byte('A' + i%26)
	}
	return bytes.Repeat(p, (1<<20)/len(p))
}()

// g6StreamDigest 仅作 URL 形参与日志身份；BYPASS 路径在摘要校验之前早退，
// ExpectSHA 留空。
const g6StreamDigest = "sha256:0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f0f"

// g6DiscardWriter 是只记字节数的 ResponseWriter，实现 http.Flusher 以保留
// 生产路径上每块 flush 的分支。
type g6DiscardWriter struct {
	header http.Header
	code   int
	n      int64
}

func (w *g6DiscardWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *g6DiscardWriter) WriteHeader(code int) {
	if w.code == 0 {
		w.code = code
	}
}

func (w *g6DiscardWriter) Write(p []byte) (int, error) {
	w.n += int64(len(p))
	return len(p), nil
}

func (w *g6DiscardWriter) Flush() {}

// BenchmarkStreamBodySingleSourceNoHandover 是 G6 跨版本正式对照 9 项之一
// （共享 fixture，冻结名见任务书 §15.2）。不引用 3.5.36 新增生产符号。
func BenchmarkStreamBodySingleSourceNoHandover(b *testing.B) {
	dir := b.TempDir()
	st, err := store.Open(filepath.Join(dir, "g6.db"))
	if err != nil {
		b.Fatalf("打开 store: %v", err)
	}
	b.Cleanup(func() { _ = st.Close() })
	cs, err := cache.New(filepath.Join(dir, "cache"))
	if err != nil {
		b.Fatalf("打开 cache: %v", err)
	}
	gw := New(st, Options{Cache: cs, MaxBytes: 256 << 20})

	up, err := url.Parse("http://registry.test/v2/library/alpine/blobs/" + g6StreamDigest)
	if err != nil {
		b.Fatalf("上游 URL: %v", err)
	}
	plan := &adapter.Plan{
		Kind:         "registry",
		ResourceKind: adapter.ResourceBlob,
		SchedKey:     "registry:registry.test",
		LogicalHost:  "registry.test",
		Repo:         "library/alpine",
		Ref:          "v1",
		Registry:     true,
		Upstream:     up,
		CacheKey:     "registry|blob|registry.test:library/alpine@" + g6StreamDigest + "|accept=x",
		Cacheable:    false,
		TTL:          5 * time.Minute,
	}
	req := httptest.NewRequest(http.MethodGet, "http://gw.test/v2/library/alpine/blobs/"+g6StreamDigest, nil)
	tgt := &fetchTarget{u: up}

	b.SetBytes(int64(len(g6StreamBody)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := &g6DiscardWriter{}
		resp := &http.Response{
			StatusCode:    http.StatusOK,
			Header:        http.Header{"Content-Type": []string{"application/octet-stream"}},
			ContentLength: int64(len(g6StreamBody)),
			Body:          io.NopCloser(bytes.NewReader(g6StreamBody)),
		}
		gw.streamBody(w, req, plan, resp, nil, tgt, 0)
		if w.code != http.StatusOK || w.n != int64(len(g6StreamBody)) {
			b.Fatalf("单源流未完整写出: code=%d n=%d want=%d", w.code, w.n, len(g6StreamBody))
		}
	}
}
