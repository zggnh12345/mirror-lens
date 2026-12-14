package metrics

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// 恢复（断点续传）冷路径的阶段耗时。
//
// 3.5.30 只有 blob_recovery_* 三个计数（摘要不符/成功服务/字节数），
// 它们回答不了「续传为什么慢」：慢在等锁、读盘重算前缀哈希、fsync，
// 还是发布 rename？四种原因的处置完全不同，必须先分开计量。
//
// 全部是固定桶直方图 + 两个计数，不带任何 identity/digest/host 标签。
var (
	rtMu          sync.Mutex
	rtLoad        = newHist(durBuckets)
	rtLoadHash    = newHist(durBuckets)
	rtLockWait    = newHist(durBuckets)
	rtPublish     = newHist(durBuckets)
	rtSync        = newHist(durBuckets)
	rtPrefixBytes uint64
	rtPreserved   uint64
)

// RecoveryLoad 记一次 Load：总耗时、重算前缀的字节数、其中哈希耗时、
// 以及三处 fsync 的合计耗时。
func RecoveryLoad(total time.Duration, prefixBytes int64, hash, sync time.Duration) {
	rtMu.Lock()
	rtLoad.observe(total.Seconds(), durBuckets)
	if hash > 0 {
		rtLoadHash.observe(hash.Seconds(), durBuckets)
	}
	if sync > 0 {
		rtSync.observe(sync.Seconds(), durBuckets)
	}
	if prefixBytes > 0 {
		rtPrefixBytes += uint64(prefixBytes)
	}
	rtMu.Unlock()
}

// RecoveryLockWait 记一次等待恢复会话（进程内 shard gate + 跨进程 flock）的耗时。
func RecoveryLockWait(d time.Duration) {
	if d < 0 {
		return
	}
	rtMu.Lock()
	rtLockWait.observe(d.Seconds(), durBuckets)
	rtMu.Unlock()
}

// RecoveryPublish 记一次 Publish（data sync → rename → 目录 sync）的耗时。
func RecoveryPublish(d time.Duration) {
	if d < 0 {
		return
	}
	rtMu.Lock()
	rtPublish.observe(d.Seconds(), durBuckets)
	rtMu.Unlock()
}

// RecoveryStatePreserved 记一次「持锁后发现已有有效恢复状态、因此不重置 part」。
// 它替代 3.5.30 的隐式覆盖行为：数值上升说明并发同 Blob 的竞态真实发生。
func RecoveryStatePreserved() {
	rtMu.Lock()
	rtPreserved++
	rtMu.Unlock()
}

// RecoveryTimingSnapshot 是一次读取的快照，供具名单测做增量断言。
type RecoveryTimingSnapshot struct {
	LoadCount      uint64
	LoadSum        float64
	HashCount      uint64
	HashSum        float64
	LockCount      uint64
	LockSum        float64
	PublishCount   uint64
	PublishSum     float64
	SyncCount      uint64
	SyncSum        float64
	PrefixBytes    uint64
	StatePreserved uint64
}

// RecoveryTimingCounters 读取累计值；导出文本与快照同源。
func RecoveryTimingCounters() RecoveryTimingSnapshot {
	rtMu.Lock()
	defer rtMu.Unlock()
	return RecoveryTimingSnapshot{
		LoadCount:      rtLoad.n,
		LoadSum:        rtLoad.sum,
		HashCount:      rtLoadHash.n,
		HashSum:        rtLoadHash.sum,
		LockCount:      rtLockWait.n,
		LockSum:        rtLockWait.sum,
		PublishCount:   rtPublish.n,
		PublishSum:     rtPublish.sum,
		SyncCount:      rtSync.n,
		SyncSum:        rtSync.sum,
		PrefixBytes:    rtPrefixBytes,
		StatePreserved: rtPreserved,
	}
}

func (r *Registry) writeRecoveryTiming(b *strings.Builder) {
	rtMu.Lock()
	load, hash, lock, pub, sync := rtLoad, rtLoadHash, rtLockWait, rtPublish, rtSync
	prefixBytes, preserved := rtPrefixBytes, rtPreserved
	rtMu.Unlock()
	if load.n == 0 && lock.n == 0 && pub.n == 0 && prefixBytes == 0 && preserved == 0 {
		return
	}
	writePlainHist(b, "recovery_load_seconds",
		"恢复 Load 总耗时（秒）：读 meta + 选进度点 + 校验 + 截断 + sync", load)
	writePlainHist(b, "recovery_load_hash_seconds",
		"恢复 Load 中重算已下载前缀 SHA256 的耗时（秒）", hash)
	writePlainHist(b, "recovery_load_sync_seconds",
		"恢复 Load 中 data/meta/目录 fsync 的合计耗时（秒）", sync)
	writePlainHist(b, "recovery_lock_wait_seconds",
		"等待恢复会话（shard gate + 跨进程 flock）的耗时（秒）", lock)
	writePlainHist(b, "recovery_publish_seconds",
		"恢复 Publish（data sync → rename → 目录 sync）的耗时（秒）", pub)
	b.WriteString("# HELP " + prefix + "recovery_load_prefix_bytes_total 恢复 Load 重算哈希累计读取的字节数\n")
	b.WriteString("# TYPE " + prefix + "recovery_load_prefix_bytes_total counter\n")
	fmt.Fprintf(b, "%srecovery_load_prefix_bytes_total %d\n", prefix, prefixBytes)
	b.WriteString("# HELP " + prefix + "recovery_state_preserved_total 持锁后发现已有有效恢复状态、未重置 part 的次数\n")
	b.WriteString("# TYPE " + prefix + "recovery_state_preserved_total counter\n")
	fmt.Fprintf(b, "%srecovery_state_preserved_total %d\n", prefix, preserved)
}

// writePlainHist 输出不带标签的固定桶直方图（格式与带标签版本一致）。
func writePlainHist(b *strings.Builder, name, help string, h *hist) {
	if h == nil || h.n == 0 {
		return
	}
	b.WriteString("# HELP " + prefix + name + " " + help + "\n")
	b.WriteString("# TYPE " + prefix + name + " histogram\n")
	var cum uint64
	for i, le := range durBuckets {
		cum += h.counts[i]
		fmt.Fprintf(b, "%s%s_bucket{le=%q} %d\n", prefix, name, trimFloat(le), cum)
	}
	cum += h.counts[len(durBuckets)]
	fmt.Fprintf(b, "%s%s_bucket{le=\"+Inf\"} %d\n", prefix, name, cum)
	fmt.Fprintf(b, "%s%s_sum %s\n", prefix, name, trimFloat(h.sum))
	fmt.Fprintf(b, "%s%s_count %d\n", prefix, name, h.n)
}
