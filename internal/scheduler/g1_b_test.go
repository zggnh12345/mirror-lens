package scheduler

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

func approxB(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// T01：普通评分分项冻结为 R=3.5.31 权重 (OK+1)/(N+2), 1/(1+lat/800),
// 饱和点 12000 KB/s；面板共用 ScoreOf，不借用实测速度样本。
func TestT01ScoreFormulaAndPanel(t *testing.T) {
	st := store.SourceStat{OK: 3, Samples: 4, SpeedKBps: 6000, LatencyMS: 800}
	okRate := (3.0 + 1.0) / (4.0 + 2.0)
	lat := 1.0 / (1.0 + 800.0/800.0)
	spd12 := 6000.0 / 12000.0
	want := 0.5*okRate + 0.25*lat + 0.25*spd12
	if got := ScoreOf(st, 12000); !approxB(got, want) {
		t.Fatalf("默认饱和点公式分应为 %v，实际 %v", want, got)
	}
	spd24 := 6000.0 / 24000.0
	want24 := 0.5*okRate + 0.25*lat + 0.25*spd24
	if got := ScoreOf(st, 24000); !approxB(got, want24) {
		t.Fatalf("非默认饱和点公式分应为 %v，实际 %v", want24, got)
	}
	// 缺速度样本给中性 0.5（评分退化），不得搬到等待判据。
	neutral := ScoreOf(store.SourceStat{OK: 3, Samples: 4, LatencyMS: 800}, 12000)
	wantNeutral := 0.5*okRate + 0.25*lat + 0.25*0.5
	if !approxB(neutral, wantNeutral) {
		t.Fatalf("缺样本中性分应为 %v，实际 %v", wantNeutral, neutral)
	}
}

// T23（核心差分）：固定 GroupRank/Preferred/Score(+临时调整)/Trust/InFlight/ID，
// 仅翻转 atCap，orderN 输出必须逐位相同。用两台 held 相同但 dispatch 上限
// 不同的 Scheduler 让 InFlight 一致、atCap 不同，避免同分轴被 InFlight 污染。
// 基线（capAt 仍在比较器）下本例会翻转顺序，本测试即具名反例（红→修）。
func TestT23RankDifferential(t *testing.T) {
	newPair := func(maxPer int) (*Scheduler, func()) {
		s := New(nil, Config{Enabled: true, MaxCandidates: 10, MaxPerSource: maxPer})
		s.now = func() time.Time { return time.Unix(1000, 0) }
		rel, err := s.Acquire(context.Background(), 1)
		if err != nil || rel == nil {
			t.Fatalf("占满名额失败: %v", err)
		}
		return s, rel
	}
	// MaxPerSource=2 → dispatch=1，held=1 ⇒ atCap=true；
	// MaxPerSource=3 → dispatch=2，held=1 ⇒ atCap=false；两者 InFlight 均为 1。
	sAtCap, relA := newPair(2)
	defer relA()
	sFree, relB := newPair(3)
	defer relB()
	if !sAtCap.atCap(1) || sFree.atCap(1) {
		t.Fatalf("夹具未形成 atCap 翻转: atCap=%v free=%v", sAtCap.atCap(1), sFree.atCap(1))
	}
	cands := []Candidate{
		{ID: 1, Name: "pinned", GroupRank: 1, Preferred: true, Score: 0.5, Trust: 2},
		{ID: 2, Name: "other", GroupRank: 1, Preferred: false, Score: 0.5, Trust: 2},
	}
	a := sAtCap.orderN("docker", cands, 10, true)
	b := sFree.orderN("docker", cands, 10, true)
	if len(a) != len(b) {
		t.Fatalf("长度不同: %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i].ID != b[i].ID {
			t.Fatalf("只翻转 atCap 不得改变排名：第 %d 位 %d vs %d", i, a[i].ID, b[i].ID)
		}
	}
	// 星标仍应排在同组非星标之前，证明 D2 只移走 capAt，未动 Preferred。
	if a[0].ID != 1 || b[0].ID != 1 {
		t.Fatalf("D2 不得改变星标顺位: %v / %v", idsOf(a), idsOf(b))
	}
}

func idsOf(in []Candidate) []int64 {
	out := make([]int64, len(in))
	for i, c := range in {
		out[i] = c.ID
	}
	return out
}

// T02/T03 的 A 版断言的是旧容量排序；B 版仅验证 D2 后
// 「组序压过评分」「组内星标优先」两个仍冻结的键未受影响。
func TestT02GroupRankAndDegradeB2(t *testing.T) {
	s := New(nil, Config{Enabled: true, MaxCandidates: 5, MaxPerSource: 2})
	s.now = func() time.Time { return time.Unix(1000, 0) }
	out := s.order("docker", []Candidate{
		{ID: 1, Name: "low-group-high-score", Score: 0.99, GroupRank: 2},
		{ID: 2, Name: "g1-low-score", Score: 0.10, GroupRank: 1},
		{ID: 3, Name: "g1-high-score", Score: 0.05, GroupRank: 1},
	})
	if got := idsOf(out); got[0] != 2 || got[1] != 3 || got[2] != 1 {
		t.Fatalf("组序必须压过评分，且 D2 后组内按评分: got %v", got)
	}
}

func TestT03PreferredWithinGroupB2(t *testing.T) {
	s := New(nil, Config{Enabled: true, MaxCandidates: 5})
	s.now = func() time.Time { return time.Unix(1000, 0) }
	out := s.order("docker", []Candidate{
		{ID: 1, Name: "g1-normal", Score: 0.50, GroupRank: 1},
		{ID: 2, Name: "g1-preferred", Score: 0.20, GroupRank: 1, Preferred: true},
		{ID: 3, Name: "g2-preferred", Score: 0.99, GroupRank: 2, Preferred: true},
	})
	if got := idsOf(out); got[0] != 2 || got[1] != 1 || got[2] != 3 {
		t.Fatalf("组内星标优先但不得越组: got %v", got)
	}
}

// T37：陈旧、单位不明、并发档不可比三种样本都不得产生可比速度。
func TestT37SpeedStaleUnitUnknownConcurrency(t *testing.T) {
	base := time.Unix(1000, 0)
	tbl := NewSpeedTable(func() time.Time { return base })
	add := func(id int64, bucket int, bytes, ns int64, at time.Time) {
		orig := tbl.now
		tbl.now = func() time.Time { return at }
		_, _ = tbl.AddSample(id, 1, "registry:h", 1, bucket, bytes, ns)
		tbl.now = orig
	}
	// 单位不明：bytes<=0 或 elapsed_ns<=0 直接拒收。
	if ok, r := tbl.AddSample(10, 1, "registry:h", 1, 2, 100, 0); ok || r != DegradeUnitUnknown {
		t.Fatalf("单位不明样本应拒收: ok=%v reason=%s", ok, r)
	}
	// 同键三条，其中两条陈旧 → 窗口内仅 1 条，样本不足。
	add(11, 2, 1<<20, 1<<30, base.Add(-11*time.Minute))
	add(11, 2, 1<<20, 1<<30, base.Add(-12*time.Minute))
	add(11, 2, 1<<20, 1<<30, base.Add(-1*time.Second))
	if _, ok, r := tbl.Comparable(11, 1, "registry:h", 1, 2); ok || r != DegradeInsufficient {
		t.Fatalf("陈旧样本应判样本不足: ok=%v reason=%s", ok, r)
	}
	// 全部新鲜但最新一条超 2 分钟 → stale。
	add(12, 2, 1<<20, 1<<30, base.Add(-5*time.Minute))
	add(12, 2, 1<<20, 1<<30, base.Add(-4*time.Minute))
	add(12, 2, 1<<20, 1<<30, base.Add(-3*time.Minute))
	if _, ok, r := tbl.Comparable(12, 1, "registry:h", 1, 2); ok || r != DegradeStale {
		t.Fatalf("最新样本超 2min 应判陈旧: ok=%v reason=%s", ok, r)
	}
	// 三条新鲜但并发档不同 → 不可比（键不同）。
	add(13, 1, 1<<20, 1<<30, base)
	add(13, 1, 1<<20, 1<<30, base)
	add(13, 1, 1<<20, 1<<30, base)
	if _, ok, r := tbl.Comparable(13, 1, "registry:h", 1, 4); ok || r != DegradeGeneration {
		t.Fatalf("并发档不同应不可比: ok=%v reason=%s", ok, r)
	}
	// 代次不符同样 fail-closed。
	if _, ok, _ := tbl.Comparable(13, 2, "registry:h", 1, 1); ok {
		t.Fatal("源代次不符不得取到可比速度")
	}
	if _, ok, _ := tbl.Comparable(13, 1, "registry:h", 99, 1); ok {
		t.Fatal("配置代次不符不得取到可比速度")
	}
}

// 具名别名（任务书中文名），与上面的实现共用同一断言体。
func TestT37SpeedStale单位不明并发不可比(t *testing.T) {
	TestT37SpeedStaleUnitUnknownConcurrency(t)
}

// T10：小层（<1 MiB）不触发额外等待，且退化原因固定为 small_layer。
func TestT10SmallLayerNoExtraWait(t *testing.T) {
	in := WaitInputs{
		LayerBytes:          (1 << 20) - 1,
		VPreferred:          1e6,
		VBackup:             1e7,
		WaitBudgetRemaining: 2 * time.Second,
		EntryApplicable:     true,
	}
	if _, trigger, r := AutoWaitBenefit(in); trigger || r != DegradeSmallLayer {
		t.Fatalf("小层不得等待: trigger=%v reason=%s", trigger, r)
	}
}

// T24（D-4 rev1）：正例——L=100MiB、vp=10MiB/s、vb=1MiB/s、预算 200ms，
// 候选筛选通过（vp≥2vb）且充分判据成立，trigger=true，节省≈89.8s；
// 反例——后备更快（vp<2vb）时 wait_triggered=0。其余阈值逐字保留。
func TestT24PairedBenefit(t *testing.T) {
	base := WaitInputs{
		LayerBytes:          100 << 20,
		VPreferred:          10 << 20,
		VBackup:             1 << 20,
		WaitBudgetRemaining: 200 * time.Millisecond,
		EntryApplicable:     true,
	}
	saving, t1, r1 := AutoWaitBenefit(base)
	if !t1 || r1 != DegradeNone {
		t.Fatalf("rev1 正例应触发: trigger=%v reason=%s", t1, r1)
	}
	want := time.Duration(89.8 * float64(time.Second))
	if saving < want-200*time.Millisecond || saving > want+200*time.Millisecond {
		t.Fatalf("节省应≈89.8s，实际 %v", saving)
	}
	// 反例：后备更快，候选筛选不通过 → 不等待。
	reverse := base
	reverse.VPreferred, reverse.VBackup = base.VBackup, base.VPreferred
	_, t2, r2 := AutoWaitBenefit(reverse)
	if t2 || r2 != DegradeCandidate {
		t.Fatalf("后备更快时不得等待: %v %s", t2, r2)
	}
	// 小层对照：退化原因改判 small_layer，不借 rev1 放宽。
	small := base
	small.LayerBytes = (1 << 20) - 1
	_, t3, r3 := AutoWaitBenefit(small)
	if t3 || r3 != DegradeSmallLayer {
		t.Fatalf("小层应改判 small_layer: %v %s", t3, r3)
	}
}

// T25：故障/代次漂移下的配对断言——任一代次变化即 fail-closed，
// 不额外等待，也不把估算失败当源故障上报。
func TestT25FaultFailClosedPair(t *testing.T) {
	base := time.Unix(1000, 0)
	tbl := NewSpeedTable(func() time.Time { return base })
	for i := 0; i < 3; i++ {
		_, _ = tbl.AddSample(20, 1, "registry:h", 1, 2, 1<<20, 1<<30)
	}
	v, ok, _ := tbl.Comparable(20, 1, "registry:h", 1, 2)
	if !ok || v <= 0 {
		t.Fatal("夹具应先产生可比速度")
	}
	if _, ok2, _ := tbl.Comparable(20, 2, "registry:h", 1, 2); ok2 {
		t.Fatal("源代次漂移后不得再触发等待")
	}
	if _, ok3, _ := tbl.Comparable(20, 1, "registry:h", 2, 2); ok3 {
		t.Fatal("配置代次漂移后不得再触发等待")
	}
}
