package gateway

import (
	"context"
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
	"time"
)

// temp_budget.go — P2-B 原子预留双账本（任务书 §3.9，数值冻结）。
//
// 预算公式（不另立配置键）：
//   perRequestTempMax = min(total, max(workers×chunk, 2×chunk))
//   quotaBytes        = cache.max_gb << 30        （0 = 配额取消）
//   minFreeBytes      = cache.min_free_gb << 30
//   quotaHeadroom     = max_gb==0 ? ∞ : max(0, quotaBytes − cacheUsed)
//   diskHeadroom      = max(0, FSFree() − minFreeBytes)
//   globalTempMax     = min(quotaHeadroom, diskHeadroom)
//
// 双账本：配额账本（quotaBytes / cacheUsed）与物理账本（FSFree / minFreeBytes）
// 分别扣减、取最小值形成全局上限；再叠加单请求上限。任一超限即拒绝预留（降级）。
//
// 计量：reserved（未物化预留）+ materialized（已物化未交付）+ quarantined（QUARANTINED
// 未清理）；不含已提交前缀。账本内同一块单态原子切换（互斥、不双计）；
// 账本与文件统计存在有意保守重叠（写中窗口同字节被统计与预留各计一次，低估剩余、
// 不超额），事件处理后关闭窗口。预算快照在 mu 临界区内取一致值。

type budgetStats struct {
	cacheUsed int64
	fsFree    int64
	ok        bool // DiskUsage / FSFree 任一失败或统计不完整 → false
}

type budgetStatsFn func() budgetStats

type tempBudget struct {
	mu sync.Mutex

	// 冻结配置（由现行配置键派生，不另立键）
	total        int64
	chunk        int64
	workers      int
	quotaBytes   int64
	minFreeBytes int64
	statsFn      budgetStatsFn

	// 统计与派生上限（refresh 在临界区内一致更新）
	statsOK       bool
	cacheUsed     int64
	fsFree        int64
	quotaHeadroom int64
	diskHeadroom  int64
	globalMax     int64
	perRequestMax int64

	// 双账本
	reserved     int64 // 未物化预留
	materialized int64 // 已物化未交付
	quarantined  int64 // QUARANTINED 占用（计全局直至清理）

	// 按 generation（= 请求）汇总未交付实际 + 未物化预留，用于单请求上限；
	// pendingSeg 按 gen:seg 保存块级转换单位。
	reqReserved     map[string]int64 // genID → 未物化预留
	reqMaterialized map[string]int64 // genID → 已物化未交付
	pendingSeg      map[string]int64 // gen:seg → 该段尚未物化的预留额
	genQuarantined  map[string]int64 // genID → QUARANTINED 占用
	changed         chan struct{}    // 账本占用下降时唤醒等待预留的 worker（非阻塞发送）
}

type tempBudgetConfig struct {
	Total, Chunk, QuotaBytes, MinFreeBytes int64
	Workers                                int
	Stats                                  budgetStatsFn
}

func newTempBudget(cfg tempBudgetConfig) *tempBudget {
	if cfg.Stats == nil {
		cfg.Stats = func() budgetStats { return budgetStats{ok: false} }
	}
	b := &tempBudget{
		total:           cfg.Total,
		chunk:           cfg.Chunk,
		workers:         cfg.Workers,
		quotaBytes:      cfg.QuotaBytes,
		minFreeBytes:    cfg.MinFreeBytes,
		statsFn:         cfg.Stats,
		reqReserved:     make(map[string]int64),
		reqMaterialized: make(map[string]int64),
		pendingSeg:      make(map[string]int64),
		genQuarantined:  make(map[string]int64),
		changed:         make(chan struct{}, 1),
	}
	b.perRequestMax = computePerRequestMax(cfg.Total, cfg.Chunk, cfg.Workers)
	b.refresh()
	return b
}

func reqKey(genID, segID string) string { return genID + ":" + segID }

// errBudgetExhausted 触发停新预取；不豁免任何等待屏障（§3.3）。
var errBudgetExhausted = fmt.Errorf("并行预取预算耗尽或磁盘统计不可用，停新预取")

// gatewayBudgetStatsFn 把 cache.Store 的两个统计源接成账本快照函数；
// 任一失败即 ok=false，账本 fail-closed。
func gatewayBudgetStatsFn(diskUsage, fsFree func() (int64, error)) budgetStatsFn {
	return func() budgetStats {
		used, e1 := diskUsage()
		free, e2 := fsFree()
		return budgetStats{cacheUsed: used, fsFree: free, ok: e1 == nil && e2 == nil}
	}
}

// tempFileSize 读临时段已写字节数，供写失败/取消按已写结算。
func tempFileSize(f *os.File) int64 {
	if f == nil {
		return 0
	}
	if st, err := f.Stat(); err == nil {
		return st.Size()
	}
	return 0
}

func safeMul(a, b int64) int64 {
	if a > 0 && b > 0 && a > math.MaxInt64/b {
		return math.MaxInt64
	}
	return a * b
}

// computePerRequestMax 冻结公式 min(total, max(workers×chunk, 2×chunk))。
func computePerRequestMax(total, chunk int64, workers int) int64 {
	if chunk <= 0 {
		return max64(0, total)
	}
	w := int64(workers)
	if w < 2 {
		w = 2 // 2×chunk 保底
	}
	capBytes := safeMul(w, chunk)
	capBytes = max64(capBytes, safeMul(2, chunk))
	if total >= 0 && total < capBytes {
		capBytes = total
	}
	return capBytes
}

// computeGlobalMax 冻结公式，输入均为字节；GB 配置在调用方已 <<30。
func computeGlobalMax(quotaBytes, minFreeBytes, cacheUsed, fsFree int64) (quotaHeadroom, diskHeadroom, globalMax int64) {
	if quotaBytes > 0 {
		quotaHeadroom = quotaBytes - cacheUsed
		if quotaHeadroom < 0 {
			quotaHeadroom = 0
		}
	} else {
		quotaHeadroom = math.MaxInt64 // max_gb==0 只取消配额项
	}
	diskHeadroom = fsFree - minFreeBytes // 物理低水位项不取消
	if diskHeadroom < 0 {
		diskHeadroom = 0
	}
	globalMax = quotaHeadroom
	if diskHeadroom < globalMax {
		globalMax = diskHeadroom
	}
	return
}

// refresh 在账本临界区内取统计一致快照并重算双账本上限。
// FSFree / DiskUsage 失败或统计不完整 → statsOK=false → 禁新增预留（fail-closed）。
func (b *tempBudget) refresh() {
	s := b.statsFn()
	b.mu.Lock()
	defer b.mu.Unlock()
	b.cacheUsed = s.cacheUsed
	b.fsFree = s.fsFree
	b.statsOK = s.ok
	b.quotaHeadroom, b.diskHeadroom, b.globalMax = computeGlobalMax(
		b.quotaBytes, b.minFreeBytes, s.cacheUsed, s.fsFree)
	if !s.ok {
		// fail-closed：量不到就不给任何新增预留额度。
		b.globalMax = 0
	}
}

func (b *tempBudget) usedLocked() int64 {
	return b.reserved + b.materialized + b.quarantined
}

// reserve 原子预留：双额度（全局 + 单请求）同时检查，同一 (gen,seg) 至多一次。
func (b *tempBudget) reserve(genID, segID string, n int64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if n <= 0 || !b.statsOK {
		return false
	}
	k := reqKey(genID, segID)
	if _, dup := b.pendingSeg[k]; dup {
		return false
	}
	cur := b.reqReserved[genID] + b.reqMaterialized[genID]
	if cur > b.perRequestMax-n {
		return false
	}
	if b.usedLocked() > b.globalMax-n {
		return false
	}
	b.pendingSeg[k] = n
	b.reqReserved[genID] += n
	b.reserved += n
	return true
}

func (b *tempBudget) signal() {
	select {
	case b.changed <- struct{}{}:
	default:
	}
}

// reserveWait 在额度暂时被占满时等待交付释放再原子预留：有界后台等待，
// 持锁区间仍只做原子判定；取消/FSFree 失败即返回 false。等待不在 mu 内。
func (b *tempBudget) reserveWait(genID, segID string, n int64, ctx context.Context) bool {
	for {
		if b.reserve(genID, segID, n) {
			return true
		}
		b.mu.Lock()
		noStats := !b.statsOK
		b.mu.Unlock()
		if noStats || ctx.Err() != nil {
			return false
		}
		select {
		case <-b.changed:
		case <-ctx.Done():
			return false
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// canReserve 只检查不扣减，供派活前判断是否还有额度（停新预取，不豁免屏障）。
func (b *tempBudget) canReserve(n int64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if n <= 0 || !b.statsOK {
		return false
	}
	return b.usedLocked() <= b.globalMax-n
}

// materializeBlocks 把至多 n 字节从未物化预留原子转为已物化（块级转换）。
// 同一块在账本内单态、原子切换：reserved 减、materialized 增，总用量不变、不双计。
// 重复事件（块已转换）返回 0，幂等。
func (b *tempBudget) materializeBlocks(genID, segID string, n int64) int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	k := reqKey(genID, segID)
	pending := b.pendingSeg[k]
	if pending <= 0 {
		return 0
	}
	m := n
	if m <= 0 || m > pending {
		m = pending
	}
	b.pendingSeg[k] = pending - m
	if b.pendingSeg[k] == 0 {
		delete(b.pendingSeg, k)
	}
	b.reserved -= m
	b.materialized += m
	b.reqReserved[genID] -= m
	b.reqMaterialized[genID] += m
	return m
}

// materialize 把整段剩余预留转物化（交付循环处理写完事件的便捷入口）。
func (b *tempBudget) materialize(genID, segID string) int64 {
	return b.materializeBlocks(genID, segID, math.MaxInt64)
}

// settleFailed 写失败 / 取消按已写字节结算：释放未物化预留，按实际写入量
// 计已物化未交付（仍占全局直到清理）。
func (b *tempBudget) settleFailed(genID, segID string, actual int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	k := reqKey(genID, segID)
	if pending := b.pendingSeg[k]; pending > 0 {
		delete(b.pendingSeg, k)
		b.reserved -= pending
		b.reqReserved[genID] -= pending
	}
	if actual > 0 && b.reqMaterialized[genID] < actual {
		add := actual - b.reqMaterialized[genID]
		b.materialized += add
		b.reqMaterialized[genID] = actual
	}
	b.signal()
}

// releaseReservation 取消且尚未写入时整额释放预留。
func (b *tempBudget) releaseReservation(genID, segID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	k := reqKey(genID, segID)
	if pending := b.pendingSeg[k]; pending > 0 {
		delete(b.pendingSeg, k)
		b.reserved -= pending
		b.reqReserved[genID] -= pending
	}
	b.signal()
}

// commit 交付循环提交后释放该段账本占用：已提交前缀不计入预算。
func (b *tempBudget) commit(genID, segID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	k := reqKey(genID, segID)
	if pending := b.pendingSeg[k]; pending > 0 {
		delete(b.pendingSeg, k)
		b.reserved -= pending
		b.reqReserved[genID] -= pending
	}
	if mat := b.reqMaterialized[genID]; mat > 0 {
		b.materialized -= mat
		b.reqMaterialized[genID] = 0
	}
	b.signal()
}

// quarantineGeneration 把整代未物化 + 已物化搬到 QUARANTINED 桶；
// 占用转桶但继续计全局，直到 worker 全退后 releaseQuarantine。
func (b *tempBudget) quarantineGeneration(genID string) int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	p, m := b.reqReserved[genID], b.reqMaterialized[genID]
	q := p + m
	b.reserved -= p
	b.materialized -= m
	b.reqReserved[genID] = 0
	b.reqMaterialized[genID] = 0
	b.genQuarantined[genID] += q
	b.quarantined += q
	prefix := genID + ":"
	for k := range b.pendingSeg {
		if strings.HasPrefix(k, prefix) {
			delete(b.pendingSeg, k)
		}
	}
	b.signal()
	return q
}

// releaseQuarantine worker 退出、清理完成后释放 QUARANTINED 占用。
func (b *tempBudget) releaseQuarantine(genID string) int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	q := b.genQuarantined[genID]
	b.quarantined -= q
	delete(b.genQuarantined, genID)
	b.signal()
	return q
}

type tempBudgetSnapshot struct {
	QuotaBytes, MinFreeBytes    int64
	QuotaHeadroom, DiskHeadroom int64
	GlobalMax, PerRequestMax    int64
	Reserved, Materialized      int64
	Quarantined, Used           int64
	CacheUsed, FSFree           int64
	StatOK                      bool
	Requests                    int
}

// snapshot 在账本临界区内取一致快照（T23）。
func (b *tempBudget) snapshot() tempBudgetSnapshot {
	b.mu.Lock()
	defer b.mu.Unlock()
	return tempBudgetSnapshot{
		QuotaBytes:    b.quotaBytes,
		MinFreeBytes:  b.minFreeBytes,
		QuotaHeadroom: b.quotaHeadroom,
		DiskHeadroom:  b.diskHeadroom,
		GlobalMax:     b.globalMax,
		PerRequestMax: b.perRequestMax,
		Reserved:      b.reserved,
		Materialized:  b.materialized,
		Quarantined:   b.quarantined,
		Used:          b.usedLocked(),
		CacheUsed:     b.cacheUsed,
		FSFree:        b.fsFree,
		StatOK:        b.statsOK,
		Requests:      len(b.pendingSeg),
	}
}

func (s tempBudgetSnapshot) String() string {
	return fmt.Sprintf("globalMax=%d perRequestMax=%d used=%d(reserved=%d mat=%d quar=%d) statOK=%v",
		s.GlobalMax, s.PerRequestMax, s.Used, s.Reserved, s.Materialized, s.Quarantined, s.StatOK)
}
