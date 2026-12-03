package runner

import (
	"context"
	"sync"
)

// coord.go — 3.5.26 F9 Engine 协调层原语（冻结任务书 C1/C4/C8/C9/C11）。
//
// 设计边界（与冻结口径一致）：
//   - per-Source 槽位是单 Source 的线性化点：代次有效性检查与实际写入必须
//     在持有同一槽位 mu 的临界区内连续完成；失效方也在同一 mu 内递增代次。
//   - context.CancelFunc 只用于取消网络探测阶段，不作为写入准入机制。
//   - roundLifecycleGate 长期存在，不随某轮结束销毁；activeRound 是最多一个
//     的活动轮次引用。Round 自身的 barrier 独立于生命周期准入。
//   - 单实例部署假设：内存代次只保证单进程内顺序。

// sourceSlot 是单个 Source 的协调槽位。mu 是写线性化锁。
type sourceSlot struct {
	mu        sync.Mutex         // 持有它完成 gen 检查 + 实际写入；失效方也持它递增 gen
	gen       uint64             // 运行代次：管理变更成功提交后 +1
	attempt   uint64             // 任务实例身份（P0-1 §2.1）：每次 tryStart 成功 +1，用于 finish ABA 防护；与 gen 正交
	inflight  bool               // 是否有一个探测任务在执行
	rerun     bool               // 合并的待重跑请求（至多一个）
	rerunTier int                // 待重跑请求的最高 tier
	cancel    context.CancelFunc // 取消在途网络探测阶段（非写入准入）
}

// sourceSlots 是所有 Source 槽位的注册表，按 ID 懒创建。
type sourceSlots struct {
	mu   sync.Mutex
	byID map[int64]*sourceSlot
}

func newSourceSlots() *sourceSlots {
	return &sourceSlots{byID: map[int64]*sourceSlot{}}
}

// getWithGen 在槽位**首次创建**时用持久化代次初始化 gen（Stage D / §7.6 #1）。
// 已存在的槽位不动：运行期 gen 由 invalidateLocked 单调递增，是本进程权威；
// 若已存在的槽是测试/管理路径建的零值槽，强行提升会破坏其相对代次语义。
// dbGen<=0 视为无效来源，返回 ok=false，调用方不得启动任务/不得建槽。
func (ss *sourceSlots) getWithGen(id int64, dbGen int64) (*sourceSlot, bool) {
	if dbGen <= 0 {
		return nil, false
	}
	ss.mu.Lock()
	defer ss.mu.Unlock()
	sl := ss.byID[id]
	if sl == nil {
		sl = &sourceSlot{gen: uint64(dbGen)}
		ss.byID[id] = sl
	}
	return sl, true
}

func (ss *sourceSlots) get(id int64) *sourceSlot {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	sl := ss.byID[id]
	if sl == nil {
		sl = &sourceSlot{}
		ss.byID[id] = sl
	}
	return sl
}

// forget 删除一个 Source 的槽位（DeleteSource 成功后调用）。
func (ss *sourceSlots) forget(id int64) {
	ss.mu.Lock()
	delete(ss.byID, id)
	ss.mu.Unlock()
}

// tryStart 尝试启动一个任务，返回本次必须捕获的运行代次。
// 若已有任务在途：合并一个待重跑请求（取最高 tier），返回 started=false，
// 调用方不得创建第二个并发任务。保留为 P0-3 旧签名，委托 tryStartTicket。
func (sl *sourceSlot) tryStart(tier int) (gen uint64, started bool) {
	gen, _, started = sl.tryStartTicket(tier)
	return gen, started
}

// tryStartTicket 是 P0-1 §3.2 的票据化启动原语：返回 (gen, attempt, started)。
// 成功启动递增 attempt（任务实例身份），gen 不自增（只在 invalidateLocked 中 ++）。
func (sl *sourceSlot) tryStartTicket(tier int) (gen, attempt uint64, started bool) {
	sl.mu.Lock()
	defer sl.mu.Unlock()
	if sl.inflight {
		if tier > sl.rerunTier {
			sl.rerunTier = tier
		}
		sl.rerun = true
		return 0, 0, false
	}
	sl.inflight = true
	sl.rerun = false
	sl.rerunTier = 0
	sl.attempt++ // P0-1 §2.1：attempt 每次成功 tryStart 递增，标识任务实例
	return sl.gen, sl.attempt, true
}

// setCancel 登记在途任务网络阶段的取消函数。
func (sl *sourceSlot) setCancel(c context.CancelFunc) {
	sl.mu.Lock()
	sl.cancel = c
	sl.mu.Unlock()
}

// valid 报告捕获的代次是否仍为当前值。调用方必须持有 sl.mu（与写入线性化）。
func (sl *sourceSlot) valid(gen uint64) bool {
	return sl.gen == gen
}

// invalidate 递增代次并取消在途网络阶段。管理变更成功提交后调用。
// 它只推进代次/取消网络，不等待在途写入——在途写入会在持槽位锁做最终
// 检查时发现代次不等而整笔拒绝（C4）。
func (sl *sourceSlot) invalidate() {
	sl.mu.Lock()
	defer sl.mu.Unlock()
	sl.invalidateLocked()
}

// invalidateLocked 是 invalidate 的持锁版本：调用方必须已持有 sl.mu。
// P0-1 §3.1 / DR10-01 方案三：失效时在同一 sl.mu 内推进 gen、取消旧网络、
// 解除旧任务 inflight/cancel 所有权并清除 rerun（不保留、不派发），使槽位
// 立即回到可准入状态。旧票据的 finishWithTicket/commitIfValid 因票据不符 no-op。
func (sl *sourceSlot) invalidateLocked() {
	sl.gen++
	if sl.cancel != nil {
		sl.cancel()
		sl.cancel = nil
	}
	sl.inflight = false // 解除旧任务所有权（方案 A）
	sl.rerun = false    // 失效清除 rerun（方案三：不保留、不派发）
	sl.rerunTier = 0
}

// finish 结束当前任务，返回是否有合并的待重跑请求及其 tier。
func (sl *sourceSlot) finish() (rerun bool, tier int) {
	sl.mu.Lock()
	defer sl.mu.Unlock()
	sl.inflight = false
	sl.cancel = nil
	if sl.rerun {
		sl.rerun = false
		t := sl.rerunTier
		sl.rerunTier = 0
		return true, t
	}
	return false, 0
}

// roundMember 是 Round 发布时冻结的不可变成员票据（C11，不落 Schema）。
type roundMember struct {
	baseURL     string
	gen         uint64
	endpointID  int64
	endpointGen uint64
}

// round 是一轮 tier3 探测的有效性屏障。barrier 独立于生命周期准入对象：
// 共享许可供 consensus 消费者从有效性检查覆盖到 COMMIT；独占许可供管理
// 变更使整轮失效。valid 由 barrier 保护读写。
// candidates 是冻结的候选 ID 集合（consensus 固定分母）；ruleVersion 是
// 共识规则版本快照（本版固定为 1）；sealed 表示注册期已结束。这三个字段
// 在发布前填好或由 barrier 写锁保护，seal 后均为只读。
type round struct {
	id          uint64
	candidates  []int64
	ruleVersion uint64
	members     map[int64]roundMember
	barrier     sync.RWMutex
	sealed      bool // barrier 写锁保护
	valid       bool // barrier 写锁置 false；读锁读取

	// commitMu 保护 committed / commitSeq：同一成员票据只允许成功提交一次。
	// 不并入 barrier，避免把 fn 的数据库写放大成整轮串行。
	commitMu  sync.Mutex
	committed map[int64]bool
	commitSeq uint64
}

func (r *round) isValid() bool {
	r.barrier.RLock()
	defer r.barrier.RUnlock()
	return r.valid
}

// invalidate 以独占屏障使整轮失效。
func (r *round) invalidate() {
	r.barrier.Lock()
	r.valid = false
	r.barrier.Unlock()
}

// memberTicket 返回成员的冻结票据。调用方须先持共享屏障读锁以保证票据
// 与后续写入之间 Round 不被失效（由调用方在共享许可临界区内完成）。
func (r *round) memberTicket(id int64) (roundMember, bool) {
	m, ok := r.members[id]
	return m, ok
}

// roundTicket 是随探测任务传递的不可变 Round 成员票据（不落 Schema）。
// bound=false / rd=nil 表示该任务未绑定 Round（非 tier3 路径 B）。
type roundTicket struct {
	rd       *round
	id       uint64 // 冻结的 Round ID
	sourceID int64
	member   roundMember // {baseURL, gen}，注册时冻结
	bound    bool
}

// isBound 报告票据是否完整绑定到一个 Round 成员。
func (t roundTicket) isBound() bool { return t.bound && t.rd != nil }

// ===== P0-1 新增原语（G1 冻结设计 §2/§3/§4）=====

// setCancelWithTicket 带票据登记网络取消函数。票据不符则拒绝登记，并立即
// 执行传入的 c（DR1-03：调用方不得在无槽位所有权时启动网络探测）。
func (sl *sourceSlot) setCancelWithTicket(gen, attempt uint64, c context.CancelFunc) bool {
	sl.mu.Lock()
	defer sl.mu.Unlock()
	if sl.gen != gen || sl.attempt != attempt || !sl.inflight {
		c() // 票据不符：立即取消，杜绝无所有权的网络探测
		return false
	}
	sl.cancel = c
	return true
}

// finishWithTicket 是 P0-1 §3.3 的票据化收尾（修复 finish ABA，D-01）。
// 仅当 (gen, attempt) 都匹配时清 inflight/cancel 并消费 rerun；否则 no-op
// 并返回 ok=false，调用方不得消费 rerun 或触发派发。
// 返回 (rerun, tier, ok)。
func (sl *sourceSlot) finishWithTicket(gen, attempt uint64) (rerun bool, tier int, ok bool) {
	sl.mu.Lock()
	defer sl.mu.Unlock()
	if sl.gen != gen || sl.attempt != attempt {
		return false, 0, false // 已被失效或已被新任务取代：不得触碰槽位
	}
	sl.inflight = false
	sl.cancel = nil
	rr, rt := sl.rerun, sl.rerunTier
	sl.rerun, sl.rerunTier = false, 0
	return rr, rt, true
}

// commitIfValid 是 P0-1 §3.4 的唯一写准入原语（DR1-01）。持 sl.mu →
// 校验 gen → 匹配则在同一持锁区间执行 fn（全部写入到 COMMIT）→ 释放锁。
// 不匹配则不执行 fn，返回 (false, nil)。error 原样传播。禁止在 fn 内重入 sl.mu。
func (sl *sourceSlot) commitIfValid(gen uint64, fn func() error) (bool, error) {
	sl.mu.Lock()
	defer sl.mu.Unlock()
	if sl.gen != gen {
		return false, nil
	}
	if err := fn(); err != nil {
		return true, err
	}
	return true, nil
}

// commitIfRoundValid 是 Round 路径（tier3 路径 B）的唯一写准入原语。
// 持 sl.mu → 校验 gen → 若票据绑定则持 round.barrier.RLock →
// 校验 rd.id / rd.valid / 成员票据 / baseURL / gen → 全部通过才在
// 同一持锁区间执行 fn（AddCheck/TouchProbe/CommitHubProbe 至 COMMIT）。
// 返回 (accepted, committed, err)：accepted=false 表示准入被拒（未执行 fn），
// committed=false 表示 fn 未成功提交。禁止在 fn 内重入 sl.mu、barrier 写锁
// 或调用 invalidateSourceLocked（会死锁/锁升级）。
//
// 读锁从最后一次有效性检查一直覆盖到 fn 的 COMMIT：管理侧要先取 barrier
// 写锁才能失效，两者严格排序，不存在「检查通过后写入前被失效」的窗口。
func (sl *sourceSlot) commitIfRoundValid(
	gen uint64, attempt uint64, tk roundTicket, fn func() error,
) (accepted bool, committed bool, err error) {
	sl.mu.Lock()
	defer sl.mu.Unlock()
	// ① 代次校验：与非 Round 路径 commitIfValid 完全同语义。
	if sl.gen != gen || sl.attempt != attempt {
		return false, false, nil
	}
	if !tk.isBound() {
		// 未绑定 Round 的任务（路径 A / tier1/2 / 非 Round 入口）：沿用原语义。
		if err := fn(); err != nil {
			return true, false, err
		}
		return true, true, nil
	}
	rd := tk.rd
	rd.barrier.RLock()
	defer rd.barrier.RUnlock()
	// ② Round 身份与有效性校验。
	if rd.id != tk.id || !rd.valid {
		return false, false, nil
	}
	// ③ 成员票据校验：必须是冻结成员，且 baseURL/gen/Endpoint 身份与票据一致。
	m, ok := rd.memberTicket(tk.sourceID)
	if !ok || m.baseURL != tk.member.baseURL || m.gen != tk.member.gen ||
		m.endpointID != tk.member.endpointID || m.endpointGen != tk.member.endpointGen {
		return false, false, nil
	}
	// ④ 冻结成员 gen 必须仍等于当前槽位 gen（与管理侧 invalidateLocked 叠加）。
	if m.gen != sl.gen {
		return false, false, nil
	}
	// ⑤ 成员票据一次性：同一 Round 成员成功提交后，重复调用一律拒绝。
	// sl.mu 已串行化同一 Source，不会出现两次检查都通过的并发窗口。
	rd.commitMu.Lock()
	already := rd.committed[tk.sourceID]
	rd.commitMu.Unlock()
	if already {
		return false, false, nil
	}
	// 全部通过：在同一 sl.mu + barrier.RLock 临界区内执行写入至 COMMIT。
	if err := fn(); err != nil {
		return true, false, err
	}
	rd.commitMu.Lock()
	if rd.committed == nil {
		rd.committed = make(map[int64]bool)
	}
	rd.committed[tk.sourceID] = true
	rd.commitSeq++
	rd.commitMu.Unlock()
	return true, true, nil
}

// epochSnapshot 是 P0-1 §5.3a 的只读代次快照（DR2-02）。仅在持 sl.mu
// 临界区内读当前 gen 标量，不写入、不调用 valid、不构成准入；供 consensus
// 逐 Source 局部过滤使用（返回值使用瞬间可能过时，不得描述为跨 Source 快照）。
func (sl *sourceSlot) epochSnapshot() uint64 {
	sl.mu.Lock()
	defer sl.mu.Unlock()
	return sl.gen
}

// markRerunLocked 是 P0-1 §7.1 的显式探测请求 rerun 登记（仅 Wake inflight
// 分支等显式请求调用；通知类管理方法禁止调用，DR10-01 方案三）。调用方须
// 已持有 sl.mu。返回是否成功合并（无在途则不登记，交由根入口处理）。
func (sl *sourceSlot) markRerunLocked(tier int) bool {
	if !sl.inflight {
		return false
	}
	if tier > sl.rerunTier {
		sl.rerunTier = tier
	}
	sl.rerun = true
	return true
}
