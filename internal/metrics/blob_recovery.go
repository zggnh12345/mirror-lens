package metrics

import (
	"fmt"
	"strings"
	"sync/atomic"
)

// 跨源 blob 恢复的固定低基数计数器。
//
// 只有三个封闭集合的计数：摘要不符、恢复成功服务、恢复字节数。不设任何
// 动态 label，不保存 URL / CacheKey / Identity / Host / digest —— 这些值
// 的基数会随请求增长，也会把路径和凭据碎片带进指标。
var (
	blobRecoveryDigestMismatch  atomic.Uint64
	blobRecoveryServe           atomic.Uint64
	blobRecoveryBytes           atomic.Uint64
	blobRecoveryStreamTruncated atomic.Uint64
)

// BlobRecoveryDigestMismatch 记一次已恢复字节全文摘要与目标不符。
func BlobRecoveryDigestMismatch() { blobRecoveryDigestMismatch.Add(1) }

// BlobRecoveryStreamTruncated 记一次已写 200 后因补尾/摘要/发布失败而
// 截断连接（首字节已流式发出，无法回退状态码，靠客户端校验重试兜底）。
func BlobRecoveryStreamTruncated() { blobRecoveryStreamTruncated.Add(1) }

// BlobRecoveryServe 记一次恢复校验通过后成功服务客户端。
func BlobRecoveryServe() { blobRecoveryServe.Add(1) }

// BlobRecoveryBytes 累计恢复写入的字节数；负数与 0 忽略。
func BlobRecoveryBytes(n int64) {
	if n > 0 {
		blobRecoveryBytes.Add(uint64(n))
	}
}

// BlobRecoveryCounters 是一次读取的快照，供具名单测做增量断言。
type BlobRecoveryCounters struct {
	DigestMismatch  uint64
	Serve           uint64
	Bytes           uint64
	StreamTruncated uint64
}

// BlobRecoveryCountersSnapshot 读取累计值；导出文本与快照同源。
func BlobRecoveryCountersSnapshot() BlobRecoveryCounters {
	return BlobRecoveryCounters{
		DigestMismatch:  blobRecoveryDigestMismatch.Load(),
		Serve:           blobRecoveryServe.Load(),
		Bytes:           blobRecoveryBytes.Load(),
		StreamTruncated: blobRecoveryStreamTruncated.Load(),
	}
}

// writeBlobRecovery 接线到 /metrics，接入方式与 writeMidfill 一致。
func (r *Registry) writeBlobRecovery(b *strings.Builder) {
	b.WriteString("# HELP " + prefix + "blob_recovery_digest_mismatch_total 恢复字节全文摘要与目标不符的次数\n")
	b.WriteString("# TYPE " + prefix + "blob_recovery_digest_mismatch_total counter\n")
	fmt.Fprintf(b, "%sblob_recovery_digest_mismatch_total %d\n", prefix, blobRecoveryDigestMismatch.Load())
	b.WriteString("# HELP " + prefix + "blob_recovery_serve_total 跨源 blob 恢复校验通过后成功服务的次数\n")
	b.WriteString("# TYPE " + prefix + "blob_recovery_serve_total counter\n")
	fmt.Fprintf(b, "%sblob_recovery_serve_total %d\n", prefix, blobRecoveryServe.Load())
	b.WriteString("# HELP " + prefix + "blob_recovery_bytes_total 跨源 blob 恢复写入的字节数\n")
	b.WriteString("# TYPE " + prefix + "blob_recovery_bytes_total counter\n")
	fmt.Fprintf(b, "%sblob_recovery_bytes_total %d\n", prefix, blobRecoveryBytes.Load())
	b.WriteString("# HELP " + prefix + "blob_recovery_stream_truncated_total 已发首字节后因补尾/校验/发布失败而截断的连接数\n")
	b.WriteString("# TYPE " + prefix + "blob_recovery_stream_truncated_total counter\n")
	fmt.Fprintf(b, "%sblob_recovery_stream_truncated_total %d\n", prefix, blobRecoveryStreamTruncated.Load())
}
