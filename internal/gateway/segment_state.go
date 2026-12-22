package gateway

import "sync"

// segment_state.go — P2-B 完整临时区段状态机（§3.8）。
//
// 状态：Downloading → Complete → Eligible → Committed
// 旁路：Downloading → Failed、Complete → Discarded、Downloading → Discarded
//
// 冻结不变量：
//  - 每段绑定 generation，任何推进都要求代次匹配且 genValid(id)==true（防 ABA）。
//  - Failed / Discarded / Committed 是终态，迟到通知绝不回退（T05/T14）。
//  - 同一 (segmentID, generationID) 的完成通知幂等：只推进一次、只发一次事件（T05）。
//  - Freeze 后旧代 Complete 段只能进 Discarded，不得进 Eligible（genValid 失效）。
//  - 本类型不自带锁：由调用方（tempArea.mu）在临界区内调用，避免双锁成环。

type segmentFSM struct {
	state    tempSegmentState
	genID    string
	genValid func(string) bool
}

func newSegmentFSM(genID string, genValid func(string) bool) *segmentFSM {
	if genValid == nil {
		genValid = func(id string) bool { return id == genID }
	}
	return &segmentFSM{state: segDownloading, genID: genID, genValid: genValid}
}

func (f *segmentFSM) current() tempSegmentState { return f.state }

func (f *segmentFSM) generation() string { return f.genID }

// bindingValid 判断给定代次是否仍可推进本段。
func (f *segmentFSM) bindingValid(genID string) bool {
	return f != nil && f.genID != "" && genID == f.genID && f.genValid(genID)
}

// legalSegmentTransition 是冻结的合法迁移表；终态无出边。
func legalSegmentTransition(from, to tempSegmentState) bool {
	switch from {
	case segDownloading:
		return to == segComplete || to == segFailed || to == segDiscarded
	case segComplete:
		return to == segEligible || to == segDiscarded
	case segEligible:
		return to == segCommitted || to == segDiscarded
	default: // Failed / Discarded / Committed / 空
		return false
	}
}

// transition 在持有外部锁的临界区内原子推进状态；代次无效、迁移非法一律拒绝。
func (f *segmentFSM) transition(to tempSegmentState, genID string) bool {
	if !f.bindingValid(genID) {
		return false
	}
	if !legalSegmentTransition(f.state, to) {
		return false
	}
	f.state = to
	return true
}

// isTerminal 判断是否为终态（不得再被任何通知推进）。
func (f *segmentFSM) isTerminal() bool {
	switch f.state {
	case segFailed, segDiscarded, segCommitted:
		return true
	default:
		return false
	}
}

// ---- §3.5 缓冲区所有权状态机 ----
//
// WORKER_OWNED → COORDINATOR_RESERVED → TEMP_STORED / DIRECT_DELIVERY / DISCARDED
// 单步、单转换、只在交付循环临界区裁定。WORKER_OWNED 缓冲不得复用/覆盖；
// 与 beginWrite 同一临界区先 RESERVED 再授权；终态前不得提前复用。

type bufferOwnership string

const (
	bufWorkerOwned         bufferOwnership = "WORKER_OWNED"
	bufCoordinatorReserved bufferOwnership = "COORDINATOR_RESERVED"
	bufTempStored          bufferOwnership = "TEMP_STORED"
	bufDirectDelivery      bufferOwnership = "DIRECT_DELIVERY"
	bufDiscarded           bufferOwnership = "DISCARDED"
)

type bufferOwner struct {
	mu       sync.Mutex
	state    bufferOwnership
	genID    string
	genValid func(string) bool
}

func newBufferOwner(genID string, genValid func(string) bool) *bufferOwner {
	if genValid == nil {
		genValid = func(id string) bool { return id == genID }
	}
	return &bufferOwner{state: bufWorkerOwned, genID: genID, genValid: genValid}
}

// reserve 与 beginWrite 同临界区：WORKER_OWNED → COORDINATOR_RESERVED。
func (b *bufferOwner) reserve(genID string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.state != bufWorkerOwned || genID != b.genID || !b.genValid(genID) {
		return false
	}
	b.state = bufCoordinatorReserved
	return true
}

// decide 唯一的归属裁定：COORDINATOR_RESERVED → 三个终态之一，单步不可逆。
// TEMP_STORED / DIRECT_DELIVERY 要求代次仍有效；DISCARDED 是 Freeze 后的统一
// 清理裁定，即使代次已关也必须能落到终态（否则缓冲泄漏、Drain 无法收口）。
func (b *bufferOwner) decide(genID string, to bufferOwnership) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.state != bufCoordinatorReserved || genID != b.genID {
		return false
	}
	switch to {
	case bufDiscarded:
		b.state = to
		return true
	case bufTempStored, bufDirectDelivery:
		if !b.genValid(genID) {
			return false
		}
		b.state = to
		return true
	default:
		return false
	}
}

func (b *bufferOwner) stateOf() bufferOwnership {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.state
}
