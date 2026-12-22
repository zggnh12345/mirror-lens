package gateway

// OPEN-2：单一 Recovery writer / 单一 SHA owner 具名并发断言。
// 用生产 cache.Store.AcquireRecovery / TryAcquireRecovery + coldRecovery.append +
// RecoverySession.SnapshotDigestState 构造真实多 Worker 竞争、取消与接管，
// 通过互斥 owner 登记 + 原子峰值计数 + 哈希一致性断言「任一时刻仅一个 writer 与一个 SHA owner」。

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/cache"
)

type g5OwnerRegistry struct {
	mu           sync.Mutex
	owner        int64 // 当前持有者 token；0 表示无 owner
	writers      int32
	shaOwners    int32
	maxWriters   int32
	maxSHAOwners int32
	violations   atomic.Int32
}

func (r *g5OwnerRegistry) claim(tok int64, sha bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.owner != 0 {
		r.violations.Add(1)
	} else {
		r.owner = tok
	}
	r.writers++
	if r.writers > r.maxWriters {
		r.maxWriters = r.writers
	}
	if sha {
		r.shaOwners++
		if r.shaOwners > r.maxSHAOwners {
			r.maxSHAOwners = r.shaOwners
		}
	}
}

func (r *g5OwnerRegistry) release(tok int64, sha bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.owner != tok {
		r.violations.Add(1)
	} else {
		r.owner = 0
	}
	r.writers--
	if sha {
		r.shaOwners--
	}
}

func g5DigestStateSHA(t *testing.T, state []byte) string {
	t.Helper()
	h := sha256.New()
	if err := h.(encoding.BinaryUnmarshaler).UnmarshalBinary(state); err != nil {
		t.Fatalf("unmarshal digest state: %v", err)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func g5SingleOwnerQualify(t *testing.T, cs *cache.Store, full []byte) recoveryQualified {
	t.Helper()
	sha := sha256Hex(full)
	q := recoveryQualified{
		cacheKey: "g5-single-owner-key",
		host:     "registry.test",
		repo:     "library/g5-single-owner",
		digest:   "sha256:" + sha,
		sha:      sha,
		maxBytes: 64 << 20,
	}
	q.identity = cache.RecoveryIdentityFor(q.cacheKey, q.host, q.repo, q.digest)
	return q
}

func TestSingleRecoveryWriterAndSHAOwner(t *testing.T) {
	const total = 512 << 10
	const chunks = 16
	full := make([]byte, total)
	for i := range full {
		full[i] = byte((i*31 + 17) % 251)
	}
	wantSHA := sha256Hex(full)
	cs, err := cache.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	q := g5SingleOwnerQualify(t, cs, full)
	reg := &g5OwnerRegistry{}

	// Writer A：唯一持有恢复会话与 SHA owner；每写一_chunk 后校验快照 SHA 与已知前缀一致。
	ctxA, cancelA := context.WithCancel(context.Background())
	defer cancelA()
	sessA, err := cs.AcquireRecovery(ctxA, q.identity)
	if err != nil {
		t.Fatal(err)
	}
	if err := sessA.Begin(total); err != nil {
		t.Fatal(err)
	}
	recA := newColdRecovery(sessA, q, total)
	reg.claim(1, true)
	prefix := int(total / 2)
	step := prefix / chunks
	for i := 0; i < chunks; i++ {
		b := full[i*step : (i+1)*step]
		if aerr := recA.append(b); aerr != nil {
			t.Fatalf("writer A append[%d]: %v", i, aerr)
		}
		state, serr := sessA.SnapshotDigestState()
		if serr != nil {
			t.Fatalf("writer A snapshot[%d]: %v", i, serr)
		}
		if got := g5DigestStateSHA(t, state); got != sha256Hex(full[:int64(i+1)*int64(step)]) {
			t.Fatalf("writer A SHA owner consistency[%d]: got=%s", i, got)
		}
	}

	// 并发多 Worker 竞争同一 identity：TryAcquireRecovery 必须全部被拒，
	// 可取消 AcquireRecovery 必须随 ctx 取消返回，绝不产生第二个 writer / SHA owner。
	const contenders = 8
	var busyCount, canceledCount atomic.Int32
	var wg sync.WaitGroup
	stop := make(chan struct{})
	for i := 0; i < contenders; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 5; j++ {
				select {
				case <-stop:
					return
				default:
				}
				s, e := cs.TryAcquireRecovery(q.identity)
				if e == nil {
					reg.claim(int64(100+id), true)
					reg.release(int64(100+id), true)
					s.Release()
					t.Errorf("contender[%d] 不应在 A 持有时获得第二个 Recovery writer", id)
					return
				}
				if !errors.Is(e, cache.ErrRecoveryBusy) {
					t.Errorf("contender[%d] 非 busy 错误: %v", id, e)
					return
				}
				busyCount.Add(1)
			}
			if id == 0 {
				cctx, ccancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
				defer ccancel()
				s, e := cs.AcquireRecovery(cctx, q.identity)
				if e == nil {
					s.Release()
					t.Error("取消的等待者不得获得 Recovery writer")
					return
				}
				if errors.Is(e, context.Canceled) || errors.Is(e, context.DeadlineExceeded) {
					canceledCount.Add(1)
				}
			}
		}(i)
	}
	// A 在竞争期间继续写并持有 SHA owner，峰值计数必须恒为 1。
	for i := chunks; i < chunks+2; i++ {
		b := full[int(prefix)+(i-chunks)*step : int(prefix)+(i-chunks+1)*step]
		if aerr := recA.append(b); aerr != nil {
			t.Fatalf("writer A concurrent append[%d]: %v", i, aerr)
		}
		state, serr := sessA.SnapshotDigestState()
		if serr != nil {
			t.Fatalf("writer A concurrent snapshot[%d]: %v", i, serr)
		}
		if got := g5DigestStateSHA(t, state); got != sha256Hex(full[:int(prefix)+(i-chunks+1)*step]) {
			t.Fatalf("writer A concurrent SHA mismatch[%d]: got=%s", i, got)
		}
	}
	wg.Wait()
	close(stop)
	reg.release(1, true)
	recA.release()

	if busyCount.Load() < contenders {
		t.Fatalf("竞争样本不足: busy=%d want>=%d", busyCount.Load(), contenders)
	}
	if canceledCount.Load() != 1 {
		t.Fatalf("取消等待者样本不足: canceled=%d", canceledCount.Load())
	}

	// 接管：A 释放后唯一继任者 B 获得 writer/SHA owner，Load 恢复前缀 SHA 必须连续，
	// 写完剩余字节后整份摘要与 wantSHA 完全一致。
	ctxB, cancelB := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelB()
	sessB, err := cs.AcquireRecovery(ctxB, q.identity)
	if err != nil {
		t.Fatalf("successor acquire: %v", err)
	}
	recB := newColdRecovery(sessB, q, total)
	reg.claim(2, true)
	metaB, readerB, lerr := sessB.Load(q.identity)
	if lerr != nil {
		t.Fatalf("successor load: %v", lerr)
	}
	if readerB != nil {
		defer readerB.Close()
	}
	if metaB == nil || metaB.Have != int64(prefix+2*step) {
		t.Fatalf("successor checkpoint have mismatch: %+v want=%d", metaB, prefix+2*step)
	}
	stateB, serr := sessB.SnapshotDigestState()
	if serr != nil {
		t.Fatalf("successor snapshot: %v", serr)
	}
	if got := g5DigestStateSHA(t, stateB); got != sha256Hex(full[:metaB.Have]) {
		t.Fatalf("successor inherited SHA mismatch: got=%s want=%s", got, sha256Hex(full[:metaB.Have]))
	}
	rest := metaB.Have
	for rest < total {
		end := rest + int64(step)
		if end > total {
			end = total
		}
		if aerr := recB.append(full[rest:end]); aerr != nil {
			t.Fatalf("successor append: %v", aerr)
		}
		rest = end
	}
	sessDigest, derr := sessB.Digest()
	if derr != nil {
		t.Fatalf("successor digest: %v", derr)
	}
	stateEnd, serr := sessB.SnapshotDigestState()
	if serr != nil {
		t.Fatalf("successor final snapshot: %v", serr)
	}
	reg.release(2, true)
	recB.release()

	if sessDigest != wantSHA || g5DigestStateSHA(t, stateEnd) != wantSHA {
		t.Fatalf("接管后整份 SHA 不一致: digest=%s snapshot=%s want=%s",
			sessDigest, g5DigestStateSHA(t, stateEnd), wantSHA)
	}
	if reg.violations.Load() != 0 || reg.maxWriters != 1 || reg.maxSHAOwners != 1 {
		t.Fatalf("单一 owner 断言失败: violations=%d maxWriters=%d maxSHAOwners=%d",
			reg.violations.Load(), reg.maxWriters, reg.maxSHAOwners)
	}
	ents, rerr := os.ReadDir(filepath.Join(cs.Root(), "blob-recovery-v1"))
	if rerr != nil {
		t.Fatal(rerr)
	}
	partCount := 0
	for _, e := range ents {
		if filepath.Ext(e.Name()) == ".part" {
			partCount++
		}
	}
	if partCount != 1 {
		t.Fatalf("任一时刻应仅有一个 Recovery .part，残留=%d", partCount)
	}
	t.Logf("OPEN-2: busy=%d canceled=%d maxWriters=%d maxSHAOwners=%d violations=%d sha=%s",
		busyCount.Load(), canceledCount.Load(), reg.maxWriters, reg.maxSHAOwners,
		reg.violations.Load(), wantSHA[:16])
}

// 追加故障接管路径：append 失败时只把已提交部分的 SHA 状态移交给单一普通流 hasher，
// 移交窗口仍只有一个 SHA owner，且补写偏移与整份哈希一致。
func TestSingleSHAOwnerOnAppendFailureHandoff(t *testing.T) {
	const total = 64 << 10
	full := make([]byte, total)
	for i := range full {
		full[i] = byte((i*17 + 29) % 253)
	}
	want := sha256.Sum256(full)
	cs, sess, rec, q := hoc1NewCold(t, full)
	const prefix = 20 << 10
	if err := rec.append(full[:prefix]); err != nil {
		t.Fatal(err)
	}
	before := rec.have
	hoc1ReadOnlySessionData(t, sess, filepath.Join(cs.Root(), "blob-recovery-v1", q.identity+".part"))

	reg := &g5OwnerRegistry{}
	reg.claim(1, true)
	if err := rec.append(full[prefix:]); err == nil {
		t.Fatal("只读 FD 上的 append 必须失败")
	}
	state, serr := sess.SnapshotDigestState()
	if serr != nil {
		t.Fatal(serr)
	}
	extra, verr := p3AppendFailureHashTakeover(state, nil, nil, full[prefix:], before, rec.have)
	if verr != nil {
		t.Fatalf("摘要可接管时必须继续流式: %v", verr)
	}
	// 移交：放弃 Recovery writer，随后仅一个普通流 hasher 拥有 SHA。
	reg.release(1, true)
	rec.failAndDrop()
	rec = nil
	reg.claim(2, true)
	h := sha256.New()
	if uerr := h.(encoding.BinaryUnmarshaler).UnmarshalBinary(state); uerr != nil {
		t.Fatal(uerr)
	}
	if !bytes.Equal(extra, full[prefix:]) {
		t.Fatalf("补写字节偏移错误: got=%d want=%d", len(extra), len(full)-prefix)
	}
	_, _ = h.Write(extra)
	reg.release(2, true)
	if !bytes.Equal(h.Sum(nil), want[:]) {
		t.Fatal("SHA 移交后完整哈希错误")
	}
	if reg.violations.Load() != 0 || reg.maxWriters != 1 || reg.maxSHAOwners != 1 {
		t.Fatalf("SHA 移交期出现双 owner: violations=%d maxWriters=%d maxSHAOwners=%d",
			reg.violations.Load(), reg.maxWriters, reg.maxSHAOwners)
	}
	if _, err := os.Stat(filepath.Join(cs.Root(), "blob-recovery-v1", q.identity+".part")); !os.IsNotExist(err) {
		t.Fatalf("failAndDrop 后 Recovery part 未删除: %v", err)
	}
	t.Logf("OPEN-2-handoff: extra=%d maxSHAOwners=%d sha=%s", len(extra), reg.maxSHAOwners, fmt.Sprintf("%x", want[:12]))
}
