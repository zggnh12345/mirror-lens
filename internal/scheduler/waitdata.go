// D-2/D-3/D-4/D-5 的合格速度环形表、收益判据与退化枚举。
//
// 本文件只处理「自动段额外等待所需的数据与公式」，不改 A 的评分、
// 信任、租约、配置代次语义。速度样本只保存 bytes/elapsed_ns 原值，
// 单位 bytes/s 只在比较时换算。任何缺值/过期/不可比/小层/零预算
// 都 fail-closed：wait_triggered=0，按原准入规则处理。
package scheduler

import (
	"math"
	"sync"
	"time"
)

// DegradeReason 是 D-5 的固定退化原因枚举。诊断只记枚举，
// 不记唯一标识或敏感头（C 单元再接观测）。
type DegradeReason string

const (
	DegradeNone         DegradeReason = ""
	DegradeMissing      DegradeReason = "missing"      // 无合格样本 / 层长未知
	DegradeUnitUnknown  DegradeReason = "unit_unknown" // 单位不明：bytes<=0 或 elapsed_ns<=0
	DegradeInsufficient DegradeReason = "insufficient" // 同键样本 <3
	DegradeStale        DegradeReason = "stale"        // 最新样本 >2min / 超 10min 绝对寿命
	DegradeGeneration   DegradeReason = "generation"   // 源代次或配置代次不符
	DegradeConcurrency  DegradeReason = "concurrency"  // 并发档不同，不可比
	DegradeUnstable     DegradeReason = "unstable"     // 中位数与最新偏离 >3 倍
	DegradeSmallLayer   DegradeReason = "small_layer"  // LayerBytes < 1MiB
	DegradeNoBudget     DegradeReason = "no_budget"    // 共享等待剩余预算 <=0
	DegradeCandidate    DegradeReason = "candidate"    // v_preferred < 2*v_backup，仅筛候选（D-4 rev1）
	DegradeEntry        DegradeReason = "entry"        // 非 wait_then_fallback 新层普通派发
	DegradeFormula      DegradeReason = "formula"      // 溢出/除零/负值
)

const (
	speedWindow       = 10 * time.Minute
	speedFresh        = 2 * time.Minute
	speedMaxSamples   = 16
	speedMinSamples   = 3
	speedMaxRatio     = 3.0
	minWaitLayerBytes = int64(1 << 20) // 1 MiB
	minWaitSavingNS   = int64(50e6)    // 50 ms
	// speedMaxEntries 限定键总数：Epoch/Gen 每次递增都会产生新键，
	// 必须有容量上限并按最久未写入淘汰，避免长跑内存无界增长。
	speedMaxEntries = 64
)

// ConcurrencyBucket 把「单流开始时该源在途任务数」映射为可比档：
// 0 / 1 / 2 / 3-4 / >=5。不同档不可比（“相近并发”不做模糊带）。
func ConcurrencyBucket(inflight int) int {
	switch {
	case inflight <= 0:
		return 0
	case inflight == 1:
		return 1
	case inflight == 2:
		return 2
	case inflight <= 4:
		return 3
	default:
		return 4
	}
}

// SpeedSample 是一条单流完整供数样本。只保存原值；
// persistence/log 记 bytes 与 elapsed_ns，不记换算后的速度。
type SpeedSample struct {
	Bytes     int64
	ElapsedNS int64
	At        time.Time
}

// speedKey 同源身份、同有效配置、同协议族、同并发档才可比较。
// 源身份代次（F11/Forget·Revive）与配置代次（schedEpoch）任一变化即整键作废。
type speedKey struct {
	SourceID int64
	Gen      uint64
	Kind     string
	Epoch    uint64
	Bucket   int
}

type speedEntry struct {
	samples []SpeedSample // 环形表，最多 speedMaxSamples 条
	next    int
	n       int
	lastSeq uint64
}

// SpeedTable 是有界内存环形表：每键最多 16 条，满则环覆盖；
// 键总数上限 speedMaxEntries，满时淘汰最久未写入的键，绝不无界增长。
// 重启后为空 → 自动等待不触发（fail-closed）。
type SpeedTable struct {
	mu      sync.Mutex
	now     func() time.Time
	entries map[speedKey]*speedEntry
	seq     uint64
}

func NewSpeedTable(now func() time.Time) *SpeedTable {
	if now == nil {
		now = time.Now
	}
	return &SpeedTable{now: now, entries: make(map[speedKey]*speedEntry, 16)}
}

// 包内唯一表；waitdata.go 不往 Scheduler 结构里塞字段，
// 因此不碰 A 冻结的 struct 布局与 epoch 校验。
var defaultSpeedTable = NewSpeedTable(time.Now)

// AddSample 写入一条合格单流样本。bytes<=0 或 elapsed_ns<=0 视为单位不明，
// 丢弃并记 DegradeUnitUnknown（调用方可据此记 sample_rejected）。
func (t *SpeedTable) AddSample(sourceID int64, gen uint64, kind string, epoch uint64, bucket int, bytes, elapsedNS int64) (bool, DegradeReason) {
	if bytes <= 0 || elapsedNS <= 0 {
		return false, DegradeUnitUnknown
	}
	if t == nil {
		return false, DegradeMissing
	}
	k := speedKey{SourceID: sourceID, Gen: gen, Kind: kind, Epoch: epoch, Bucket: bucket}
	at := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
	e := t.entries[k]
	if e == nil {
		if len(t.entries) >= speedMaxEntries {
			t.evictOldestEntryLocked()
		}
		e = &speedEntry{samples: make([]SpeedSample, speedMaxSamples)}
		t.entries[k] = e
	}
	e.samples[e.next] = SpeedSample{Bytes: bytes, ElapsedNS: elapsedNS, At: at}
	t.seq++
	e.lastSeq = t.seq
	e.next = (e.next + 1) % speedMaxSamples
	if e.n < speedMaxSamples {
		e.n++
	}
	return true, DegradeNone
}

// evictOldestEntryLocked 在键数达到上限时按写入顺序淘汰最旧的键。
// 调用方必须持有 t.mu。
func (t *SpeedTable) evictOldestEntryLocked() {
	var (
		oldest  speedKey
		oldestS uint64
		first   = true
	)
	for k, e := range t.entries {
		if first || e.lastSeq < oldestS {
			oldest, oldestS, first = k, e.lastSeq, false
		}
	}
	if !first {
		delete(t.entries, oldest)
	}
}

// Comparable 按 D-3 计算同源/同代次/同并发档的可比速度（bytes/s，取中位数）。
// 任一条件不满足即 ok=false 并给出固定退化原因。
func (t *SpeedTable) Comparable(sourceID int64, gen uint64, kind string, epoch uint64, bucket int) (float64, bool, DegradeReason) {
	if t == nil {
		return 0, false, DegradeMissing
	}
	k := speedKey{SourceID: sourceID, Gen: gen, Kind: kind, Epoch: epoch, Bucket: bucket}
	now := t.now()
	t.mu.Lock()
	e := t.entries[k]
	var picked []SpeedSample
	if e != nil {
		picked = make([]SpeedSample, 0, e.n)
		// 环形表中按时间从旧到新收集窗口内样本。
		start := (e.next - e.n + speedMaxSamples) % speedMaxSamples
		for i := 0; i < e.n; i++ {
			s := e.samples[(start+i)%speedMaxSamples]
			if s.At.Before(now.Add(-speedWindow)) || now.Sub(s.At) > speedWindow {
				continue
			}
			picked = append(picked, s)
		}
	}
	// 代次不符：键本身带 gen/epoch/bucket，查不到即视为不可比。
	t.mu.Unlock()

	if len(picked) == 0 {
		return 0, false, DegradeGeneration // 含代次/并发档不匹配导致的空键
	}
	if len(picked) < speedMinSamples {
		return 0, false, DegradeInsufficient
	}
	// 只取窗口内最近最多 16 条。
	if len(picked) > speedMaxSamples {
		picked = picked[len(picked)-speedMaxSamples:]
	}
	latest := picked[len(picked)-1]
	if now.Sub(latest.At) > speedFresh {
		return 0, false, DegradeStale
	}
	vs := make([]float64, 0, len(picked))
	for _, s := range picked {
		if s.Bytes <= 0 || s.ElapsedNS <= 0 {
			return 0, false, DegradeUnitUnknown
		}
		vs = append(vs, float64(s.Bytes)*1e9/float64(s.ElapsedNS))
	}
	median := medianOf(vs)
	if median <= 0 || math.IsNaN(median) || math.IsInf(median, 0) {
		return 0, false, DegradeFormula
	}
	last := vs[len(vs)-1]
	diff := math.Abs(last - median)
	if diff > speedMaxRatio*median {
		return 0, false, DegradeUnstable
	}
	return median, true, DegradeNone
}

func medianOf(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := make([]float64, len(v))
	copy(s, v)
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

// WaitInputs 是 D-4 的全部判据输入。LayerBytes<=0 表示 D-1 层长未知。
type WaitInputs struct {
	LayerBytes          int64
	VPreferred          float64       // bytes/s
	VBackup             float64       // bytes/s
	WaitBudgetRemaining time.Duration // 共享等待截止时间的剩余预算上界
	EntryApplicable     bool          // 入口为 wait_then_fallback 新层普通派发
}

// AutoWaitBenefit 实现 data.md D-4 的自动段唯一收益公式。
// 只有全部条件同时满足才 trigger=true；公式全程用 float64 秒，
// 量纲统一为「字节 ÷ (字节/秒) = 秒」。
func AutoWaitBenefit(in WaitInputs) (saving time.Duration, trigger bool, reason DegradeReason) {
	if !in.EntryApplicable {
		return 0, false, DegradeEntry
	}
	if in.LayerBytes < minWaitLayerBytes {
		return 0, false, DegradeSmallLayer
	}
	if in.VPreferred <= 0 || in.VBackup <= 0 || math.IsNaN(in.VPreferred) || math.IsNaN(in.VBackup) ||
		math.IsInf(in.VPreferred, 0) || math.IsInf(in.VBackup, 0) {
		return 0, false, DegradeMissing
	}
	if in.WaitBudgetRemaining <= 0 {
		return 0, false, DegradeNoBudget
	}
	// 候选筛选（D-4 rev1）：首选速度至少两倍于后备才进入充分判据。
	// 方向由 rev1 冻结提案反转；两倍差只是筛候选，不是充分条件。
	if in.VPreferred < 2*in.VBackup {
		return 0, false, DegradeCandidate
	}
	tPreferred := float64(in.LayerBytes) / in.VPreferred
	tBackup := float64(in.LayerBytes) / in.VBackup
	budget := in.WaitBudgetRemaining.Seconds()
	// 充分判据：budget + t_preferred < t_backup
	savingSec := tBackup - (budget + tPreferred)
	if savingSec <= 0 {
		return 0, false, DegradeFormula
	}
	if savingSec <= float64(minWaitSavingNS)/1e9 {
		return 0, false, DegradeInsufficient
	}
	saving = time.Duration(savingSec * float64(time.Second))
	return saving, true, DegradeNone
}

// AdmissionMode 暴露入口模式，供 D-4 判据判断入口适用性（只读，不改语义）。
func (s *Scheduler) AdmissionMode() string {
	if s == nil {
		return ""
	}
	return s.cfg.Admission
}

// 包级便捷函数，供网关在 B 白名单接线处调用。
func AddSpeedSample(sourceID int64, gen uint64, kind string, epoch uint64, bucket int, bytes, elapsedNS int64) (bool, DegradeReason) {
	return defaultSpeedTable.AddSample(sourceID, gen, kind, epoch, bucket, bytes, elapsedNS)
}

func SpeedComparable(sourceID int64, gen uint64, kind string, epoch uint64, bucket int) (float64, bool, DegradeReason) {
	return defaultSpeedTable.Comparable(sourceID, gen, kind, epoch, bucket)
}

func (t *SpeedTable) resetForTest() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.entries = make(map[speedKey]*speedEntry, 16)
	t.seq = 0
}
