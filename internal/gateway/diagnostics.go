// Package gateway 的只读诊断：低开销汇总 + 按需明细采样。
//
// 设计冻结：acceptance.md §1 T16 / §5、paths.md §2、ownership.md O-1/O-2。
// 硬约束：
//   - 指标标签是固定集合（源/协议/结局/退化原因），request/layer/attempt
//     唯一标识一律折叠为 other，绝不进标签维度。
//   - 明细脱敏：只记固定维度与字节数，不记凭据、签名地址、敏感头、URL。
//   - 不新增配置项、持久化字段、上游请求；不改派发/缓存/租约/epoch/D1/D2/D4。
//   - 退化原因复用 scheduler.DegradeReason 冻结枚举，不自造第二套。
package gateway

import (
	"net/url"
	"sync"
	"sync/atomic"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
)

// diagLevel 是诊断开关：off=完全不记；default=低开销汇总；detail=汇总+明细采样。
// 生产默认 default。开关只是只读观测，任何取值都不改变派发结果。
type diagLevel int32

const (
	diagOff     diagLevel = 0
	diagDefault diagLevel = 1
	diagDetail  diagLevel = 2
)

// diagDetailRing 是明细环形表上界：明细按需采样且有界，绝不无界增长。
const diagDetailRing = 64

// 普通 int32 + atomic，保证零分配热路径（仅为一次原子读）。
var diagLevelValue int32 = int32(diagDefault)

func diagLevelNow() diagLevel { return diagLevel(atomic.LoadInt32(&diagLevelValue)) }

// setDiagLevelForTest 仅供具名测试切换三态，返回恢复闭包。
func setDiagLevelForTest(l diagLevel) func() {
	old := atomic.SwapInt32(&diagLevelValue, int32(l))
	return func() { atomic.StoreInt32(&diagLevelValue, old) }
}

// 固定标签集合：未知值一律折叠为 other，外部输入无法撑开标签维度。
var (
	diagProtocols = map[string]bool{"registry": true, "http": true, "git": true, "ghcr": true, "other": true}
	diagOutcomes  = map[string]bool{"ok": true, "miss": true, "auth": true, "error": true, "neutral": true, "cancel": true, "degrade": true, "other": true}
	diagDegrades  = map[string]bool{
		"none":                           true,
		string(scheduler.DegradeMissing): true, string(scheduler.DegradeUnitUnknown): true,
		string(scheduler.DegradeInsufficient): true, string(scheduler.DegradeStale): true,
		string(scheduler.DegradeGeneration): true, string(scheduler.DegradeConcurrency): true,
		string(scheduler.DegradeUnstable): true, string(scheduler.DegradeSmallLayer): true,
		string(scheduler.DegradeNoBudget): true, string(scheduler.DegradeCandidate): true,
		string(scheduler.DegradeEntry): true, string(scheduler.DegradeFormula): true,
		"other": true,
	}
)

// diagFoldLabel 把任意值折叠进固定标签集合；唯一标识/deviate 值落 other，
// 因此 request/layer/attempt 唯一标识永远不会成为指标标签。
func diagFoldLabel(v, kind string) string {
	var set map[string]bool
	switch kind {
	case "protocol":
		set = diagProtocols
	case "outcome":
		set = diagOutcomes
	case "degrade":
		set = diagDegrades
	default:
		return "other"
	}
	if set[v] {
		return v
	}
	return "other"
}

// diagRedact 把地址剥成可进明细的骨架：去 userinfo、查询串、片段。
// 签名地址（X-Amz-Signature 等）、凭据、token 都在查询串/userinfo 里，一并抹除。
func diagRedact(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := urlParse(raw)
	if err != nil || u == nil || u.Host == "" {
		return "[redacted]"
	}
	u.User = nil
	u.RawQuery = ""
	u.ForceQuery = false
	u.Fragment = ""
	u.RawFragment = ""
	return u.String()
}

// DiagDetail 是一条脱敏明细，只含固定维度与字节数，不含任何唯一标识/地址/头。
type DiagDetail struct {
	Protocol string
	Outcome  string
	Degrade  string
	Bytes    int64
}

// DiagSnapshot 是汇总的只读快照，供具名测试差分；不暴露可变内部状态。
type DiagSnapshot struct {
	Level             diagLevel
	Objects           uint64
	ObjectLength      uint64
	PrefixBytes       uint64
	WinnerBytes       uint64
	DiscardedBytes    uint64
	DuplicateBytes    uint64
	ExtraBytes        uint64
	Reconciled        uint64
	ReconcileMismatch uint64
	ByProtocol        map[string]uint64
	ByOutcome         map[string]uint64
	ByDegrade         map[string]uint64
	DetailSampled     uint64
	DetailDropped     uint64
	Details           []DiagDetail
}

type diagAgg struct {
	mu                sync.Mutex
	objects           uint64
	objectLength      uint64
	prefixBytes       uint64
	winnerBytes       uint64
	discardedBytes    uint64
	duplicateBytes    uint64
	extraBytes        uint64
	reconciled        uint64
	reconcileMismatch uint64
	byProtocol        map[string]uint64
	byOutcome         map[string]uint64
	byDegrade         map[string]uint64
	detailSampled     uint64
	detailDropped     uint64
	details           []DiagDetail
	detailNext        int
}

var diagState = newDiagAgg()

func newDiagAgg() *diagAgg {
	return &diagAgg{
		byProtocol: make(map[string]uint64, 4),
		byOutcome:  make(map[string]uint64, 8),
		byDegrade:  make(map[string]uint64, 16),
		details:    make([]DiagDetail, 0, diagDetailRing),
	}
}

// DiagnosticsSnapshot 返回当前汇总的深拷贝快照（只读）。
func DiagnosticsSnapshot() DiagSnapshot {
	diagState.mu.Lock()
	defer diagState.mu.Unlock()
	s := DiagSnapshot{
		Level:             diagLevelNow(),
		Objects:           diagState.objects,
		ObjectLength:      diagState.objectLength,
		PrefixBytes:       diagState.prefixBytes,
		WinnerBytes:       diagState.winnerBytes,
		DiscardedBytes:    diagState.discardedBytes,
		DuplicateBytes:    diagState.duplicateBytes,
		ExtraBytes:        diagState.extraBytes,
		Reconciled:        diagState.reconciled,
		ReconcileMismatch: diagState.reconcileMismatch,
		ByProtocol:        make(map[string]uint64, len(diagState.byProtocol)),
		ByOutcome:         make(map[string]uint64, len(diagState.byOutcome)),
		ByDegrade:         make(map[string]uint64, len(diagState.byDegrade)),
		DetailSampled:     diagState.detailSampled,
		DetailDropped:     diagState.detailDropped,
		Details:           append([]DiagDetail(nil), diagState.details...),
	}
	for k, v := range diagState.byProtocol {
		s.ByProtocol[k] = v
	}
	for k, v := range diagState.byOutcome {
		s.ByOutcome[k] = v
	}
	for k, v := range diagState.byDegrade {
		s.ByDegrade[k] = v
	}
	return s
}

// diagObserveDegrade 记录一次退化原因（只读钩子）。走固定枚举，不记唯一标识。
// 无诊断增量态（off）时仅一次原子读即返回，零锁开销。
func diagObserveDegrade(plan *adapter.Plan, reason scheduler.DegradeReason) {
	if diagLevelNow() == diagOff {
		return
	}
	// outcome 固定为 "degrade"（封闭集合），明细态会采一条脱敏样本。
	diagObserveDetail(plan, "degrade", 0, reason)
}

// diagObserveDetail 记一条脱敏明细样本（仅 detail 态生效，环形有界）。
// bytes 与 reason 都是聚合值/固定枚举，不含请求/层/尝试唯一标识。
func diagObserveDetail(plan *adapter.Plan, outcome string, bytes int64, reason scheduler.DegradeReason) {
	lvl := diagLevelNow()
	if lvl == diagOff {
		return
	}
	protocol := "other"
	if plan != nil && plan.Kind != "" {
		protocol = diagFoldLabel(plan.Kind, "protocol")
	}
	d := string(reason)
	if d == "" {
		d = "none"
	}
	diagState.mu.Lock()
	if lvl != diagDetail {
		// 默认态：只做固定标签汇总，不采明细。
		diagState.byProtocol[protocol]++
		diagState.byOutcome[diagFoldLabel(outcome, "outcome")]++
		diagState.byDegrade[diagFoldLabel(d, "degrade")]++
		diagState.mu.Unlock()
		return
	}
	rec := DiagDetail{
		Protocol: protocol,
		Outcome:  diagFoldLabel(outcome, "outcome"),
		Degrade:  diagFoldLabel(d, "degrade"),
		Bytes:    bytes,
	}
	if len(diagState.details) < diagDetailRing {
		diagState.details = append(diagState.details, rec)
	} else {
		diagState.details[diagState.detailNext] = rec
		diagState.detailNext = (diagState.detailNext + 1) % diagDetailRing
	}
	diagState.detailSampled++
	diagState.byProtocol[protocol]++
	diagState.byOutcome[rec.Outcome]++
	diagState.byDegrade[rec.Degrade]++
	diagState.mu.Unlock()
}

// diagRecordObject 记录一个成功对象的字节账：
//
//	本地有效前缀(prefix) + Σ各源去重有效贡献(contributions) = 成功对象长度(objectLength)
//
// 竞速丢弃(discarded)、重复(duplicate)、额外传输(extra)单列，不进等式。
// 等式不成立只记 reconcileMismatch，绝不改派发或声明成功。
func diagRecordObject(prefix int64, contributions map[string]int64, objectLength, discarded, duplicate, extra int64) {
	if diagLevelNow() == diagOff {
		return
	}
	var winner int64
	for _, v := range contributions {
		if v > 0 {
			winner += v
		}
	}
	ok := prefix >= 0 && objectLength >= 0 && prefix+winner == objectLength
	diagState.mu.Lock()
	diagState.objects++
	diagState.objectLength += uint64(max64(objectLength, 0))
	diagState.prefixBytes += uint64(max64(prefix, 0))
	diagState.winnerBytes += uint64(max64(winner, 0))
	diagState.discardedBytes += uint64(max64(discarded, 0))
	diagState.duplicateBytes += uint64(max64(duplicate, 0))
	diagState.extraBytes += uint64(max64(extra, 0))
	if ok {
		diagState.reconciled++
	} else {
		diagState.reconcileMismatch++
	}
	diagState.mu.Unlock()
}

func max64(v, floor int64) int64 {
	if v < floor {
		return floor
	}
	return v
}

// resetDiagnosticsForTest 清空全部汇总并把开关复位为 default，仅供具名测试。
func resetDiagnosticsForTest() {
	atomic.StoreInt32(&diagLevelValue, int32(diagDefault))
	fresh := newDiagAgg()
	diagState.mu.Lock()
	defer diagState.mu.Unlock()
	// 只重置字段，不覆盖 mu：否则 defer 的 Unlock 解的是新拷贝的未锁互斥量。
	diagState.objects, diagState.objectLength = 0, 0
	diagState.prefixBytes, diagState.winnerBytes = 0, 0
	diagState.discardedBytes, diagState.duplicateBytes, diagState.extraBytes = 0, 0, 0
	diagState.reconciled, diagState.reconcileMismatch = 0, 0
	diagState.byProtocol, diagState.byOutcome, diagState.byDegrade = fresh.byProtocol, fresh.byOutcome, fresh.byDegrade
	diagState.detailSampled, diagState.detailDropped, diagState.detailNext = 0, 0, 0
	diagState.details = fresh.details
}

// urlParse 是 url.Parse 的小包装，便于脱敏逻辑单点复用。
func urlParse(raw string) (*url.URL, error) { return url.Parse(raw) }
