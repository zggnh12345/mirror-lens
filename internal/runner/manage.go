package runner

import (
	"fmt"
	"runtime"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

// manage.go — 3.5.26 Engine 管理入口统一协调（冻结任务书 C6/C10/C12/C13）。
//
// 所有生产状态写入必须经 Engine 协调入口，禁止 API/Store 绕过。统一提交后
// 失效顺序（R17-2）：取锁 → Store 原子事务 → COMMIT 成功 → 代次失效/取消/
// Round 失效 → 释放锁 → Forget（删除类）→ Changed。事务失败时所有运行期
// 内存动作保持原样。

// roundGuardDeadline 是管理入口统一的 5 秒锁等待上限（C6-5）。三把锁
// （sl.mu / roundGate / barrier）共用一次计时；超时发生在 Store 事务开始前。
const roundGuardDeadline = 5 * time.Second

// tryLockSlot 以统一 deadline 轮询 sl.mu.TryLock；Gosched + 微小 sleep 退避。
func tryLockSlot(sl *sourceSlot, deadline time.Time) bool {
	for {
		if sl.mu.TryLock() {
			return true
		}
		if !time.Now().Before(deadline) {
			return false
		}
		runtime.Gosched()
		time.Sleep(100 * time.Microsecond)
	}
}

// coordinateSource 是所有「Source 生命周期写入」的唯一骨架（方案 §3.3）。
// 持 sl.mu 由它负责；withRound=true 时先取 roundGuard（slot → gate →
// barrier）；fn 在持 sl.mu + guard 期间执行 Store 原子事务。withRound=false
// 只用于 AddSourceHost（C8 明确不取 Round 共享许可）。
//
// 仅在 changed && err==nil 时做 gen 失效/Round 失效/Forget；notify 控制是否
// 在解锁/Forget 后调用 Changed()——保留各入口原有的唤醒口径（如 ChangeEndpoint
// 只在 PersistedPending 时唤醒，blocked 状态变更不唤醒）。
func (e *Engine) coordinateSource(
	id int64,
	withRound bool,
	forget bool,
	notify bool,
	fn func() (changed bool, err error),
) (bool, error) {
	deadline := time.Now().Add(roundGuardDeadline)
	sl := e.slots.get(id)
	if !tryLockSlot(sl, deadline) {
		return false, fmt.Errorf("源 %d 协调锁等待超时", id)
	}
	var guard roundGuard
	guardOK := true
	if withRound {
		guard, guardOK = e.acquireRoundGuard(id, deadline)
		if !guardOK {
			sl.mu.Unlock()
			return false, fmt.Errorf("源 %d Round 护栏等待超时", id)
		}
	}
	changed, err := fn()
	if err != nil || !changed {
		if withRound && guardOK {
			guard.abort()
		}
		sl.mu.Unlock()
		return changed, err
	}
	// COMMIT 成功且实际变更：同一 sl.mu 内推进 gen/取消旧网络，再让 guard
	// 在 barrier 写锁内置 valid=false（若该 Source 是成员）。
	sl.invalidateLocked()
	if withRound && guardOK {
		guard.commit()
	}
	sl.mu.Unlock()
	if forget {
		e.slots.forget(id)
	}
	if notify {
		e.ConfigChanged()
	}
	return true, nil
}

// ChangeEndpoint 是 F1 的唯一协调入口。SUCCESS 且实际变更才做代次失效；
// 地址未变、archived 拒绝、事务失败均不产生任何运行期副作用。
func (e *Engine) ChangeEndpoint(id int64, baseURL string) (store.EndpointChangeResult, error) {
	var res store.EndpointChangeResult
	changed, err := e.coordinateSource(id, true, false, false, func() (bool, error) {
		var err error
		res, err = e.st.ReplaceEndpoint(id, baseURL)
		if err != nil {
			return false, err
		}
		return res.Changed, nil
	})
	if err != nil {
		return res, err
	}
	if !changed {
		return res, nil // 地址未变化：不失效、不登记、不唤醒
	}
	// 保持原语义：仅 PersistedPending 时通知；blocked 保留封禁不唤醒。
	if res.PersistedPending {
		e.ConfigChanged()
	}
	return res, nil
}

// SetSourcePending 是管理员 pending 转换入口（C10）：仅 dead/usable/pending
// 且 enabled=1 可转；blocked/archived 拒绝。成功后代次失效并唤醒。
func (e *Engine) SetSourcePending(id int64, reason string) error {
	ok, err := e.coordinateSource(id, true, false, true, func() (bool, error) {
		return e.st.SetSourcePendingTx(id, reason)
	})
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("源状态不允许转 pending（仅 usable/dead/pending 且启用）")
	}
	return nil
}

// ArchiveSource 走统一归档协调：Store 归档事务成功后代次失效/取消/Round 失效，
// 不通知、不登记重跑（保持原 ArchiveSource 语义）。
func (e *Engine) ArchiveSource(id int64, reason string) error {
	_, err := e.coordinateSource(id, true, false, false, func() (bool, error) {
		if err := e.st.SetStatusWhy(id, "archived", reason); err != nil {
			return false, err
		}
		return true, nil
	})
	return err
}

// RestoreSource 是显式 archived→pending 恢复（C10）：Store 层 SetStatusWhy
// 的归档恢复事务含 caps/health/recovery 重置。
func (e *Engine) RestoreSource(id int64, reason string) error {
	changed, err := e.coordinateSource(id, true, false, true, func() (bool, error) {
		cur, err := e.st.GetSource(id)
		if err != nil || cur == nil || cur.Status != "archived" {
			return false, fmt.Errorf("只有 archived 源可恢复")
		}
		if err := e.st.SetStatusWhy(id, "pending", reason); err != nil {
			return false, err
		}
		return true, nil
	})
	if err != nil {
		return err
	}
	if !changed {
		return fmt.Errorf("只有 archived 源可恢复")
	}
	return nil
}

// Wake 是 API 唤醒的统一入口（C6-3/C9）：不直接起 goroutine，只经 per-Source
// 槽位登记待重跑请求并通知调度器。已在途则合并为一次 rerun，不创建并发任务。
func (e *Engine) Wake(id int64, tier int) {
	sl := e.slots.get(id)
	sl.mu.Lock()
	if sl.markRerunLocked(tier) {
		// inflight=true：已合并为 rerun，解锁后通知；不直接派发。
		sl.mu.Unlock()
		e.Changed()
		return
	}
	// inflight=false：解锁后按独立根入口派发（DR6-02 租约在锁外同步取得，
	// 成功后才起 goroutine 并交子租约；Wake 由 API 同步调用，不能阻塞 HTTP handler）。
	sl.mu.Unlock()
	e.Changed()
	// launchProbe 在派发点同步 acquireLease，失败（Closing/Closed）时丢弃信号，
	// 靠持久化状态 + 周期扫描兜底，不启动任何探测。
	e.launchProbe(id, tier)
}

// DeleteSource 走统一删除协调，但 3.5.27 起为「退役」而非物理删除：
// 行、历史、凭据保留，retired=1；成功后调度器 Forget（forget=true）。
func (e *Engine) DeleteSource(id int64) error {
	_, err := e.coordinateSource(id, true, true, true, func() (bool, error) {
		if err := e.st.RetireNode(id, 0); err != nil {
			return false, err
		}
		return true, nil
	})
	return err
}

// AddSourceHost 纳入同一 Source 槽位协调（C8）：持锁调用 Store，事务内
// BEGIN IMMEDIATE 与读取由 Store 保留，不取 Round 共享许可（withRound=false）。
func (e *Engine) AddSourceHost(id int64, host, primary string, extra []string) error {
	_, err := e.coordinateSource(id, false, false, false, func() (bool, error) {
		if err := e.st.AddSourceHost(id, host, primary, extra); err != nil {
			return false, err
		}
		return true, nil
	})
	return err
}

// UpdateSource 是 enabled/name/note/preferred 的统一协调入口（C10：
// SetSourceEnabled）。只在 PATCH 真正带 enabled 字段时才视为硬开关变更。
func (e *Engine) UpdateSource(id int64, enabled *bool, name, note *string, preferred *bool) error {
	changed, err := e.coordinateSource(id, true, false, false, func() (bool, error) {
		if err := e.st.UpdateSource(id, enabled, name, note, preferred); err != nil {
			return false, err
		}
		return true, nil
	})
	if err != nil || !changed {
		return err
	}
	if enabled != nil && *enabled {
		e.ConfigChanged()
	}
	return nil
}
