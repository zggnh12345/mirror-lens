package store

import (
	"errors"
	"testing"
	"time"
)

func setCachePutRecoveryFault(t *testing.T, stage string) error {
	t.Helper()
	injected := errors.New("injected failure at " + stage)
	cachePutRecoveryFault = func(got string) error {
		if got == stage {
			return injected
		}
		return nil
	}
	t.Cleanup(func() { cachePutRecoveryFault = nil })
	return injected
}

func TestCachePutRecoveryAtomicWritesBothIndexRows(t *testing.T) {
	s := openBlobTest(t)
	e := CacheEntry{
		Key: "blob:recovered", SHA256: "recovered-sha", Size: 42,
		ContentType: "application/octet-stream", CreatedAt: 10,
		TTL: 300, Verify: VerifyVerified,
	}
	if err := s.CachePutRecoveryAtomic(e); err != nil {
		t.Fatalf("原子写入失败: %v", err)
	}
	got, err := s.CacheGet(e.Key)
	if err != nil || got == nil {
		t.Fatalf("cache_entries 未写入: got=%+v err=%v", got, err)
	}
	if got.SHA256 != e.SHA256 || got.Size != e.Size || got.Verify != VerifyVerified {
		t.Fatalf("cache_entries 内容不符: %+v", got)
	}
	b, err := s.BlobGet(e.SHA256)
	if err != nil || b == nil {
		t.Fatalf("blobs 未写入: b=%+v err=%v", b, err)
	}
	if b.IntegrityStatus != BlobVerified || b.Size != e.Size ||
		b.ActualDigest != e.SHA256 || b.DigestSource != DigestSourceContent || b.VerifiedAt <= 0 {
		t.Fatalf("blob 引用内容不符: %+v", b)
	}

	// 同一 key 再写一次：仍是单行 upsert，blob 也不重复。
	e.Size = 84
	if err := s.CachePutRecoveryAtomic(e); err != nil {
		t.Fatalf("upsert 失败: %v", err)
	}
	if got, _ = s.CacheGet(e.Key); got == nil || got.Size != 84 {
		t.Fatalf("cache_entries upsert 未生效: %+v", got)
	}
	if b, _ = s.BlobGet(e.SHA256); b == nil || b.Size != 84 {
		t.Fatalf("blobs upsert 未生效: %+v", b)
	}
	if n, _ := s.CacheCountSHA(e.SHA256); n != 1 {
		t.Fatalf("同一 sha 应只有一条索引，实得 %d", n)
	}
}

// 第二条 SQL 失败：第一条已写入的 cache_entries 必须回滚，零有效索引。
func TestCachePutRecoveryAtomicRollsBackOnBlobStatementFailure(t *testing.T) {
	s := openBlobTest(t)
	injected := setCachePutRecoveryFault(t, cachePutRecoveryFaultBlob)
	e := CacheEntry{Key: "blob:rollback-blob", SHA256: "rollback-sha", Size: 1,
		CreatedAt: time.Now().Unix(), TTL: 300, Verify: VerifyVerified}
	err := s.CachePutRecoveryAtomic(e)
	if !errors.Is(err, injected) {
		t.Fatalf("期望注入错误，实得 %v", err)
	}
	if got, dbErr := s.CacheGet(e.Key); dbErr != nil || got != nil {
		t.Fatalf("失败后仍有有效索引: got=%+v err=%v", got, dbErr)
	}
	if b, dbErr := s.BlobGet(e.SHA256); dbErr != nil || b != nil {
		t.Fatalf("失败后仍残留 blob 引用: b=%+v err=%v", b, dbErr)
	}
	if n, _ := s.CacheCountSHA(e.SHA256); n != 0 {
		t.Fatalf("失败后计数应为 0，实得 %d", n)
	}
}

// commit 失败：两条 SQL 都已执行，但仍必须一起回滚。
func TestCachePutRecoveryAtomicRollsBackOnCommitFailure(t *testing.T) {
	s := openBlobTest(t)
	injected := setCachePutRecoveryFault(t, cachePutRecoveryFaultCommit)
	e := CacheEntry{Key: "blob:rollback-commit", SHA256: "commit-sha", Size: 2,
		CreatedAt: time.Now().Unix(), TTL: 300, Verify: VerifyVerified}
	err := s.CachePutRecoveryAtomic(e)
	if !errors.Is(err, injected) {
		t.Fatalf("期望注入错误，实得 %v", err)
	}
	if got, dbErr := s.CacheGet(e.Key); dbErr != nil || got != nil {
		t.Fatalf("commit 失败后仍有有效索引: got=%+v err=%v", got, dbErr)
	}
	if b, dbErr := s.BlobGet(e.SHA256); dbErr != nil || b != nil {
		t.Fatalf("commit 失败后仍残留 blob 引用: b=%+v err=%v", b, dbErr)
	}
	// 回滚后同一 key 仍可正常写入，证明事务没有把单连接锁死。
	cachePutRecoveryFault = nil
	if err := s.CachePutRecoveryAtomic(CacheEntry{Key: e.Key, SHA256: e.SHA256,
		Size: 3, CreatedAt: 1, TTL: 300, Verify: VerifyUnverified}); err != nil {
		t.Fatalf("回滚后重试失败: %v", err)
	}
}

// 旧 CachePut 的两条自动提交与 BlobUpsert 终态规则不受新方法影响。
func TestCachePutRecoveryAtomicLeavesLegacyCachePutUnchanged(t *testing.T) {
	s := openBlobTest(t)
	if err := s.BlobUpsert(Blob{SHA256: "legacy-sha", IntegrityStatus: BlobMismatch,
		ExpectedDigest: "expected", ActualDigest: "bad"}); err != nil {
		t.Fatal(err)
	}
	e := CacheEntry{Key: "legacy:key", SHA256: "legacy-sha", Size: 7,
		CreatedAt: 1, TTL: 300, Verify: VerifyVerified}
	if err := s.CachePut(e); err != nil {
		t.Fatalf("旧 CachePut 失败: %v", err)
	}
	if got, err := s.CacheGet(e.Key); err != nil || got == nil || got.Verify != VerifyVerified {
		t.Fatalf("旧 CachePut 未写索引: got=%+v err=%v", got, err)
	}
	// mismatch 是终态：旧 CachePut 走 BlobUpsert，不能被 verified 洗白。
	if b, err := s.BlobGet(e.SHA256); err != nil || b == nil || b.IntegrityStatus != BlobMismatch {
		t.Fatalf("旧 CachePut 语义变了: b=%+v err=%v", b, err)
	}
	// 新方法沿用同一终态规则，不会无效地“修复”坏 blob。
	if err := s.CachePutRecoveryAtomic(e); err != nil {
		t.Fatalf("新方法写入失败: %v", err)
	}
	if b, err := s.BlobGet(e.SHA256); err != nil || b == nil || b.IntegrityStatus != BlobMismatch {
		t.Fatalf("终态被新方法洗白: b=%+v err=%v", b, err)
	}
}
