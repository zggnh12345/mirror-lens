package runner

// round_lifecycle.go — 3.5.26 T42 / P1：Round 生命周期发布点。
// 冻结依据：T42-T44 实施方案 §2.3 / §6(P1) / §8。
//
// 锁序（与方案 §4.1 一致）：
//   roundBegin/Seal/End：roundGate → (barrier 写锁) → 短暂 Engine.mu（仅 End）
//   roundRegister：调用方持 Source slot → roundGate → barrier 写锁 → members
// Round 生命周期函数从不获取任何 Source 槽位锁，避免 gate↔slot 反向依赖。

import (
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// roundBegin 在 Run(3) phase1 fanout 之前调用（baseline 之后，避免持 gate 做网络）。
// 只持 e.roundGate：确认 activeRound==nil → roundSeq++ → 构造不可变元数据 →
// 发布 activeRound。绝不取任何 Source 槽位锁。已有活动 Round 时返回 nil。
func (e *Engine) roundBegin(candidates []store.Source) *round {
	e.roundGate.Lock()
	defer e.roundGate.Unlock()
	if e.activeRound != nil {
		return nil // Run 的 inflight 保证不会发生；防御性拒绝
	}
	e.roundSeq++
	ids := make([]int64, len(candidates))
	for i, s := range candidates {
		ids[i] = s.ID
	}
	rd := &round{
		id:          e.roundSeq,
		candidates:  ids,
		ruleVersion: 1, // 本版共识规则版本固定为 1
		members:     make(map[int64]roundMember, len(candidates)),
		valid:       true,
	}
	e.activeRound = rd
	return rd
}

// roundRegister 由 collectOneWithRound 在持 sl.mu、tryStartTicket 成功之后调用。
// 顺序：sl.mu（调用方持有）→ e.roundGate → rd.barrier.Lock() → 写 members[id]。
// 若 rd 已 seal / 已失效 / 不再是 activeRound，返回 false：
// 调用方必须放弃该任务绑定（settler 仍收尾，不提交），靠下一轮 Run 重新发现。
// 成功时把成员票据 {baseURL, gen} 写回传入的 ticket。
func (e *Engine) roundRegister(rd *round, tk *roundTicket, id int64, baseURL string, gen uint64, endpointID int64, endpointGen uint64) bool {
	if rd == nil || tk == nil {
		return false
	}
	e.roundGate.Lock()
	defer e.roundGate.Unlock()
	if e.activeRound != rd {
		return false
	}
	rd.barrier.Lock()
	defer rd.barrier.Unlock()
	if rd.sealed || !rd.valid {
		return false
	}
	// §11 / T95：每 (Round, Node) 只允许注册一次。第二个 Endpoint 是同一
	// Node 的执行载体，不得二次 roundRegister、不得覆盖已绑定成员的
	// baseURL/gen（否则旧 Endpoint 的迟到结果会抢先占位）。
	if _, exists := rd.members[id]; exists {
		return false
	}
	rd.members[id] = roundMember{baseURL: baseURL, gen: gen, endpointID: endpointID, endpointGen: endpointGen}
	tk.rd = rd
	tk.id = rd.id
	tk.sourceID = id
	tk.member = roundMember{baseURL: baseURL, gen: gen, endpointID: endpointID, endpointGen: endpointGen}
	tk.bound = true
	return true
}

// roundSeal 在 phase1 fanout 完成之后、consensus 之前调用：
// gate → barrier.Lock → sealed=true。seal 后不再接受注册，members 变为只读。
func (e *Engine) roundSeal(rd *round) {
	if rd == nil {
		return
	}
	e.roundGate.Lock()
	defer e.roundGate.Unlock()
	rd.barrier.Lock()
	rd.sealed = true
	rd.barrier.Unlock()
}

// roundEnd 在 phase2 提交结束（含 panic 路径）调用：
// gate → barrier.Lock → valid=false（关闭即失效，防迟到提交）→
// 若 activeRound==rd 则清引用 → 释放。短暂取 Engine.mu 仅用于引用清理
// （gate → Engine.mu，无 Engine.mu→gate 反向路径）。
func (e *Engine) roundEnd(rd *round) {
	if rd == nil {
		return
	}
	e.roundGate.Lock()
	rd.barrier.Lock()
	rd.valid = false
	rd.barrier.Unlock()
	if e.activeRound == rd {
		e.mu.Lock()
		e.activeRound = nil
		e.mu.Unlock()
	}
	e.roundGate.Unlock()
}
