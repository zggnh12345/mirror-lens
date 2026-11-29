package runner

// maintain.go — 3.5.26 T43 / T44 / P3：Engine 逐 Source 归档/清理协调（方案 §3.4）。
//
// 候选 ID 在事务外只读查询，之后逐个串行处理；任何时刻最多持一个 sl.mu
// （第一个处理完并解锁后才取下一个），避免批量归档时跨槽位互等死锁。
// 每个单源事务由 Store 复核全部状态条件（含 status_at 双条件），写准入与
// 失效经 coordinateSource 统一骨架：slot → gate → barrier → Store tx →
// COMMIT → gen++ / Round 失效 → 释放 → Forget（清理）→ Changed。

import "time"

// ArchiveStale 归档长期不可用的 Source：候选只读查询后逐 Source 串行协调。
// 返回实际归档条数；单源错误记录后继续（与 maintain 原日志语义一致）。
func (e *Engine) ArchiveStale(now time.Time) (int64, error) {
	before := now.Add(-e.opt.ArchiveAfter).Unix()
	ids, err := e.st.ArchiveStaleCandidates(before)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, id := range ids {
		changed, err := e.archiveStaleOne(id, before, now.Unix())
		if err != nil {
			return total, err
		}
		if changed {
			total++
		}
	}
	return total, nil
}

// CleanupArchived 清理归档超期的 Source：候选只读查询后逐 Source 串行协调。
// forget=true：删除后调度器遗忘该 Source 槽位；旧槽位票据因 gen 失效无法提交。
func (e *Engine) CleanupArchived(now time.Time) (int64, error) {
	before := now.Add(-e.opt.CleanupAfter).Unix()
	ids, err := e.st.CleanupArchivedCandidates(before)
	if err != nil {
		return 0, err
	}
	var total int64
	for _, id := range ids {
		changed, err := e.cleanupArchivedOne(id, before)
		if err != nil {
			return total, err
		}
		if changed {
			total++
		}
	}
	return total, nil
}

func (e *Engine) archiveStaleOne(id int64, before, now int64) (bool, error) {
	return e.coordinateSource(id, true, false, true, func() (bool, error) {
		return e.st.ArchiveStaleSourceTx(id, before, now)
	})
}

func (e *Engine) cleanupArchivedOne(id int64, before int64) (bool, error) {
	return e.coordinateSource(id, true, true, true, func() (bool, error) {
		return e.st.CleanupArchivedSourceTx(id, before)
	})
}
