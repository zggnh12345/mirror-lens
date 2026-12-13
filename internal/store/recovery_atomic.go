package store

import (
	"fmt"
	"time"
)

// cachePutRecoveryFault 是恢复专用原子写入的故障注入点，仅供具名单测使用；
// 生产路径必须为 nil。它不执行 SQL，只是让事务在提交前按阶段失败，从而
// 验证“第二条 SQL 失败回滚”和“commit 失败回滚”都留下零有效索引。
var cachePutRecoveryFault func(stage string) error

const (
	cachePutRecoveryFaultBlob   = "blobs"
	cachePutRecoveryFaultCommit = "commit"
)

// CachePutRecoveryAtomic 在单个 DB 事务里同时写 cache_entries 与 blob 引用。
//
// 恢复发布的身份索引：任一条 SQL 失败或提交失败都整体回滚，不留下可被
// 命中的半截索引。绝不调用 BlobUpsert —— 本 Store 只有一条连接，在事务里
// 再走 s.db.Exec 会自锁。旧 CachePut 的两条自动提交语义保持原样。
func (s *Store) CachePutRecoveryAtomic(e CacheEntry) error {
	if e.Verify == "" {
		e.Verify = VerifyUnverified
	}
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("recovery atomic: begin: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	if _, err := tx.Exec(`INSERT INTO cache_entries(key, sha256, size, content_type, etag, last_modified, upstream, created_at, last_hit, hits, ttl, verify)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(key) DO UPDATE SET
			sha256=excluded.sha256, size=excluded.size, content_type=excluded.content_type,
			etag=excluded.etag, last_modified=excluded.last_modified, upstream=excluded.upstream,
			created_at=excluded.created_at, ttl=excluded.ttl, verify=excluded.verify`,
		e.Key, e.SHA256, e.Size, e.ContentType, e.ETag, e.LastModified, e.Upstream,
		e.CreatedAt, e.LastHit, e.Hits, e.TTL, e.Verify); err != nil {
		return fmt.Errorf("recovery atomic: cache_entries: %w", err)
	}

	if hook := cachePutRecoveryFault; hook != nil {
		if err := hook(cachePutRecoveryFaultBlob); err != nil {
			return fmt.Errorf("recovery atomic: blobs: %w", err)
		}
	}

	// 与 CachePut 相同的登记口径：verify=verified 才升级 blob 状态，
	// unknown 不洗掉已有 verified；mismatch/failed 终态由同一 SQL 保留。
	st := BlobUnknown
	if e.Verify == VerifyVerified {
		st = BlobVerified
	}
	var verifiedAt int64
	if st == BlobVerified {
		verifiedAt = time.Now().Unix()
	}
	if _, err := tx.Exec(`INSERT INTO blobs(sha256, size, integrity_status, expected_digest, actual_digest,
		digest_source, digest_algorithm, verified_at, verification_error)
		VALUES(?,?,?,?,?,?,?,?,?)
		ON CONFLICT(sha256) DO UPDATE SET
			size=CASE WHEN excluded.size>0 THEN excluded.size ELSE blobs.size END,
			integrity_status=CASE
				WHEN excluded.integrity_status IN ('mismatch','failed') THEN excluded.integrity_status
				WHEN blobs.integrity_status IN ('mismatch','failed') THEN blobs.integrity_status
				WHEN excluded.integrity_status='verified' THEN 'verified'
				ELSE blobs.integrity_status END,
			expected_digest=CASE WHEN excluded.expected_digest<>'' THEN excluded.expected_digest ELSE blobs.expected_digest END,
			actual_digest=CASE WHEN excluded.actual_digest<>'' THEN excluded.actual_digest ELSE blobs.actual_digest END,
			digest_source=CASE WHEN excluded.digest_source<>'' THEN excluded.digest_source ELSE blobs.digest_source END,
			digest_algorithm=CASE WHEN excluded.digest_algorithm<>'' THEN excluded.digest_algorithm ELSE blobs.digest_algorithm END,
			verified_at=CASE WHEN excluded.verified_at>0 THEN excluded.verified_at ELSE blobs.verified_at END,
			verification_error=excluded.verification_error`,
		e.SHA256, e.Size, st, "", e.SHA256, DigestSourceContent, "", verifiedAt, ""); err != nil {
		return fmt.Errorf("recovery atomic: blobs: %w", err)
	}

	if hook := cachePutRecoveryFault; hook != nil {
		if err := hook(cachePutRecoveryFaultCommit); err != nil {
			return fmt.Errorf("recovery atomic: commit: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("recovery atomic: commit: %w", err)
	}
	committed = true
	return nil
}
