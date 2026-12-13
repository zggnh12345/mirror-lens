package gateway

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/zggnh12345/mirror-lens/internal/cache"
)

// 只替换既有 IO 接缝，用来数正文期间是否发生持久化屏障。
func countSyncs(t *testing.T, cs *cache.Store) (*atomic.Int32, *atomic.Int32) {
	t.Helper()
	var data, meta atomic.Int32
	set := func(field string, fn any) {
		v := reflect.ValueOf(cs).Elem().FieldByName("recoveryHooks").FieldByName(field)
		reflect.NewAt(v.Type(), unsafe.Pointer(v.UnsafeAddr())).Elem().Set(reflect.ValueOf(fn))
	}
	set("dataSync", func(f *os.File) error { data.Add(1); return syscall.Fdatasync(int(f.Fd())) })
	set("metaSync", func(f *os.File) error { meta.Add(1); return f.Sync() })
	return &data, &meta
}

// 新契约（主流断点续传）：正文热路径不做持久化屏障。
// 唯一允许的一次 meta sync 是首次建立进度槽（容器初始化），之后正文期间不再落盘。
func TestColdStreamNoPersistenceBarrierDuringBody(t *testing.T) {
	g, _, tok := newRecoverySingleFixture(t)
	path := "/v2/library/alpine/blobs/sha256:" + sha256Hex(blobBytes)
	req, plan := stagePlan(t, g, tok, path)
	q, ok := g.qualifyRecovery(req, plan)
	if !ok {
		t.Fatal("qualification")
	}
	dataSyncs, metaSyncs := countSyncs(t, g.cache)
	body := &noBarrierBody{total: 100 << 20, block: bytes.Repeat([]byte("w"), 64<<10)}
	resp := &http.Response{StatusCode: 200, Header: http.Header{}, ContentLength: 100 << 20, Body: body}
	writer := &progressWriter{header: make(http.Header)}
	// 合成正文与注册表 digest 不符，收尾会判定校验失败并丢弃；这里只观测正文期间的屏障。
	g.streamBody(writer, req, plan, resp, nil, &fetchTarget{u: plan.Upstream}, 0)

	if dataSyncs.Load() != 0 {
		t.Errorf("正文热路径不得有 data sync，实际 %d 次", dataSyncs.Load())
	}
	if n := metaSyncs.Load(); n > 1 {
		t.Errorf("正文热路径最多允许 1 次槽初始化 meta sync，实际 %d 次", n)
	}
	_ = q
}

type noBarrierBody struct {
	total    int64
	block    []byte
	sent     int64
	metaPath string
}

func (b *noBarrierBody) Read(p []byte) (int, error) {
	if b.sent >= b.total {
		return 0, io.EOF
	}
	n := len(b.block)
	if rem := b.total - b.sent; int64(n) > rem {
		n = int(rem)
	}
	copy(p, b.block[:n])
	b.sent += int64(n)
	return n, nil
}

func (*noBarrierBody) Close() error { return nil }

// 进度按字节阈值保存：63MiB 不写 meta，跨过 64MiB 才写，且没有预测式提前量。
func TestColdRecoveryProgressPointAtByteThreshold(t *testing.T) {
	cs, err := cache.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	q := recoveryQualified{cacheKey: "progress", host: "h", repo: "r", digest: "sha256:" + sha256Hex(nil)}
	q.identity = cache.RecoveryIdentityFor(q.cacheKey, q.host, q.repo, q.digest)
	sess, err := cs.AcquireRecovery(nil, q.identity)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Release()
	if err := sess.Begin(256 << 20); err != nil {
		t.Fatal(err)
	}
	rec := newColdRecovery(sess, q, 256<<20)
	block := bytes.Repeat([]byte("p"), 1<<20)
	metaPath := filepath.Join(cs.Root(), "blob-recovery-v1", q.identity+".json")

	for i := 0; i < 32; i++ { // 32MiB
		rec.lastCheckpoint = time.Now()
		if err := rec.append(block); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(metaPath); !os.IsNotExist(err) {
		t.Fatalf("32MiB 不得提前写进度: %v", err)
	}
	for i := 0; i < 31; i++ { // 63MiB
		rec.lastCheckpoint = time.Now()
		if err := rec.append(block); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(metaPath); !os.IsNotExist(err) {
		t.Fatalf("63MiB 不得提前写进度: %v", err)
	}
	rec.lastCheckpoint = time.Now()
	if err := rec.append(block); err != nil { // 64MiB
		t.Fatal(err)
	}
	if rec.meta.Have != 64<<20 {
		t.Fatalf("跨过 64MiB 应保存进度: have=%d", rec.meta.Have)
	}
	m, err := cache.ReadRecoveryMetaSnapshot(metaPath, q.identity)
	if err != nil {
		t.Fatal(err)
	}
	if m.Have != 64<<20 || len(m.Samples) != 1 || m.Samples[0].Have != 64<<20 {
		t.Fatalf("进度点不符: have=%d samples=%+v", m.Have, m.Samples)
	}
}

// 时间阈值：1 秒后追加字节必须保存一次进度。
func TestColdRecoveryProgressPointAtTimeThreshold(t *testing.T) {
	cs, err := cache.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	q := recoveryQualified{cacheKey: "progress-time", host: "h", repo: "r", digest: "sha256:" + sha256Hex(nil)}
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
	if err := rec.append(bytes.Repeat([]byte("t"), 1<<20)); err != nil {
		t.Fatal(err)
	}
	if rec.since != 1<<20 {
		t.Fatalf("1MiB 内不应保存: since=%d", rec.since)
	}
	rec.lastCheckpoint = time.Now().Add(-2 * time.Second)
	if err := rec.append([]byte("t")); err != nil {
		t.Fatal(err)
	}
	if rec.since != 0 || rec.meta.Have != (1<<20)+1 {
		t.Fatalf("跨过 1 秒应保存进度: since=%d have=%d", rec.since, rec.meta.Have)
	}
}

type progressWriter struct {
	header http.Header
	sent   atomic.Int64
}

func (w *progressWriter) Header() http.Header         { return w.header }
func (*progressWriter) WriteHeader(int)               {}
func (w *progressWriter) Write(p []byte) (int, error) { w.sent.Add(int64(len(p))); return len(p), nil }
