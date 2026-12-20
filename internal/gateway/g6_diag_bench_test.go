package gateway

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/cache"
)

// G6 候选专属诊断 benchmark（任务书 §15.1/§15.2）：三项都引用 3.5.36 新增
// 生产符号（checkedWrite、overlapRing、probeBuffer），无法在基线 89b077a
// 树编译，因此只进候选树，只做候选侧 A/A 噪声门 + 绝对预算，不作跨版本
// 对照；预算上界冻结在 docs/evidence/3.5.36/g6/PLAN-G6-FREEZE.txt。

const g6DiagDigestHex = "deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef"

// BenchmarkRecoveryOwnedWriteChunk 覆盖 §15.5 的 RecoverySession Append
// 热路径：开关关闭时 recoveryOwned 写块 = rec.append（sess.Append 先写盘
// 再增量 SHA）+ checkedWrite（P1a 短写检查）写客户端。每 512 块（32MiB）
// 用 StopTimer 排除的 sess.Begin 重置滚动窗口，避免无限写盘；窗口内
// lastCheckpoint 被重置，saveProgress 的 1 秒时间阈值不会触发，单块成本
// 与轮次无关（生产为 1 秒一次，摊薄差异 <0.01%）。
func BenchmarkRecoveryOwnedWriteChunk(b *testing.B) {
	dir := b.TempDir()
	cs, err := cache.New(dir + "/cache")
	if err != nil {
		b.Fatalf("cache: %v", err)
	}
	const total = 8 << 30
	q := recoveryQualified{
		cacheKey: "registry|blob|g6.test:library/alpine@sha256:" + g6DiagDigestHex + "|accept=x",
		host:     "g6.test",
		repo:     "library/alpine",
		digest:   "sha256:" + g6DiagDigestHex,
		sha:      g6DiagDigestHex,
		maxBytes: total,
	}
	q.identity = cache.RecoveryIdentityFor(q.cacheKey, q.host, q.repo, q.digest)
	sess, err := cs.AcquireRecovery(context.Background(), q.identity)
	if err != nil {
		b.Fatalf("AcquireRecovery: %v", err)
	}
	defer func() { sess.Release() }()
	if err := sess.Begin(total); err != nil {
		b.Fatalf("Begin: %v", err)
	}
	rec := newColdRecovery(sess, q, total)
	chunk := make([]byte, hoChunk)
	for i := range chunk {
		chunk[i] = byte(i)
	}
	sink := &g6DiscardWriter{}
	b.SetBytes(int64(len(chunk)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := rec.append(chunk); err != nil {
			b.Fatalf("rec.append: %v", err)
		}
		if _, err := checkedWrite(sink, chunk); err != nil {
			b.Fatalf("checkedWrite: %v", err)
		}
		if i%512 == 511 {
			b.StopTimer()
			if err := sess.Begin(total); err != nil {
				b.Fatalf("窗口重置: %v", err)
			}
			rec.have, rec.since = 0, 0
			rec.lastCheckpoint = time.Now()
			b.StartTimer()
		}
	}
}

// BenchmarkHandoverRingAppendAndCompare 覆盖重叠 ring 的追加与逐字节比对：
// 交接期主循环把已写成功的块 append 进 overlapRing，verifyOverlap 再把
// ring 内容与目标缓冲逐字节比对。ring 容量 4MiB（hoRingBytes），写满后
// 重置窗口重新计数。
func BenchmarkHandoverRingAppendAndCompare(b *testing.B) {
	const chunk = hoChunk
	ring := newOverlapRing(0)
	src := make([]byte, chunk)
	for i := range src {
		src[i] = byte(i * 7)
	}
	b.SetBytes(chunk)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if ring.n+chunk > len(ring.data) {
			ring.n = 0
		}
		off := ring.start + int64(ring.n)
		if err := ring.append(off, src); err != nil {
			b.Fatalf("ring.append: %v", err)
		}
		got, ok := ring.bytesAt(off, chunk)
		if !ok || !bytes.Equal(got, src) {
			b.Fatalf("ring 比对失败 i=%d ok=%v", i, ok)
		}
	}
}

// BenchmarkProbeBufferAppendAndDrain 覆盖目标缓冲的追加与排空：探测 worker
// 每块加锁 append（满则 cond 背压），每 64 块（4MiB，hoProbeBufferBytes）
// 用 activate 一次性排空给主循环（含整段拷贝分配），随后重置窗口。
func BenchmarkProbeBufferAppendAndDrain(b *testing.B) {
	const chunk = hoChunk
	const perWindow = int(hoProbeBufferBytes) / chunk
	buf := newProbeBuffer(0)
	src := make([]byte, chunk)
	for i := range src {
		src[i] = byte(i * 13)
	}
	b.SetBytes(chunk)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i%perWindow == 0 {
			buf.n = 0
			buf.active = false
		}
		off := buf.start + int64(buf.n)
		if err := buf.append(off, src); err != nil {
			b.Fatalf("probe.append: %v", err)
		}
		if i%perWindow == perWindow-1 {
			out, err := buf.activate(buf.start)
			if err != nil {
				b.Fatalf("probe.activate: %v", err)
			}
			if len(out) != perWindow*chunk || out[0] != src[0] || out[len(out)-1] != src[chunk-1] {
				b.Fatalf("probe 排空内容不符: len=%d", len(out))
			}
		}
	}
}
