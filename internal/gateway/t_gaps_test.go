package gateway

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

func testGapStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

// T07：满额时排队，名额释放后等待者被唤醒（不必等到预算耗尽）。
func TestT07WaitReleaseWakeup(t *testing.T) {
	sch := scheduler.New(nil, scheduler.Config{Enabled: true, MaxPerSource: 1, Admission: "wait_then_fallback", WaitTimeout: time.Second})
	ctx := context.Background()
	first, err := sch.AcquireLease(ctx, 1, scheduler.KindNormal)
	if err != nil || first == nil {
		t.Fatalf("首个租约: %v", err)
	}
	deadline := time.Now().Add(500 * time.Millisecond)
	type res struct {
		l   *scheduler.Lease
		err error
		d   time.Duration
	}
	ch := make(chan res, 1)
	go func() {
		t0 := time.Now()
		l, err := sch.AcquireLeaseUntil(ctx, 1, scheduler.KindNormal, deadline)
		ch <- res{l, err, time.Since(t0)}
	}()
	time.Sleep(30 * time.Millisecond)
	first.Release(first.Token())
	r := <-ch
	if r.err != nil || r.l == nil {
		t.Fatalf("释放后应被唤醒: err=%v", r.err)
	}
	if r.d > 300*time.Millisecond {
		t.Fatalf("唤醒不应等满预算: %v", r.d)
	}
	r.l.Release(r.l.Token())
}

// T08：满额且预算耗尽时退化，返回等待超时而非静默阻塞。
func TestT08WaitTimeoutDegrade(t *testing.T) {
	sch := scheduler.New(nil, scheduler.Config{Enabled: true, MaxPerSource: 1, Admission: "wait_then_fallback", WaitTimeout: time.Second})
	ctx := context.Background()
	first, err := sch.AcquireLease(ctx, 1, scheduler.KindNormal)
	if err != nil || first == nil {
		t.Fatalf("首个租约: %v", err)
	}
	defer first.Release(first.Token())
	t0 := time.Now()
	l, err := sch.AcquireLeaseUntil(ctx, 1, scheduler.KindNormal, t0.Add(50*time.Millisecond))
	if !errors.Is(err, scheduler.ErrLeaseWaitTimeout) || l != nil {
		t.Fatalf("预算耗尽应退化: l=%v err=%v", l, err)
	}
	if d := time.Since(t0); d < 40*time.Millisecond || d > 400*time.Millisecond {
		t.Fatalf("等待时长应受预算约束: %v", d)
	}
}

// T09：接近同分的两源，首选满额时后备源仍可派发。
func TestT09NearTiedBackup(t *testing.T) {
	st := testGapStore(t)
	a := addSchedSource(t, st, "A", "https://a.example", 10, 1000)
	b := addSchedSource(t, st, "B", "https://b.example", 10, 1000)
	_, sch := g1aGW(t, st, scheduler.Config{Enabled: true, MaxCandidates: 3, MaxPerSource: 1, Admission: "non_blocking"})
	cands := sch.Candidates("github")
	if len(cands) < 2 {
		t.Fatalf("近同分两源都应入候选: %+v", cands)
	}
	la, err := sch.AcquireLease(context.Background(), a, scheduler.KindNormal)
	if err != nil || la == nil {
		t.Fatalf("首选租约: %v", err)
	}
	defer la.Release(la.Token())
	if l, _ := sch.TryAcquireLease(context.Background(), a, scheduler.KindNormal); l != nil {
		t.Fatal("首选满额后仍取得租约")
	}
	lb, err := sch.TryAcquireLease(context.Background(), b, scheduler.KindNormal)
	if err != nil || lb == nil {
		t.Fatalf("后备源应可派发: err=%v", err)
	}
	lb.Release(lb.Token())
}

// T10：无收益输入（小层/未知速度/无预算/后备更快）一律不触发额外等待。
func TestT10NoGainInputs(t *testing.T) {
	base := scheduler.WaitInputs{LayerBytes: 100 << 20, VPreferred: 10 << 20, VBackup: 1 << 20, WaitBudgetRemaining: 200 * time.Millisecond, EntryApplicable: true}
	cases := []struct {
		name string
		in   scheduler.WaitInputs
	}{
		{"small_layer", func() scheduler.WaitInputs { x := base; x.LayerBytes = (1 << 20) - 1; return x }()},
		{"no_speed", func() scheduler.WaitInputs { x := base; x.VPreferred = 0; return x }()},
		{"no_budget", func() scheduler.WaitInputs { x := base; x.WaitBudgetRemaining = 0; return x }()},
		{"backup_faster", func() scheduler.WaitInputs { x := base; x.VPreferred, x.VBackup = x.VBackup, x.VPreferred; return x }()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, trigger, reason := scheduler.AutoWaitBenefit(tc.in)
			if trigger {
				t.Fatalf("%s 不应触发等待: reason=%s", tc.name, reason)
			}
		})
	}
}

// T13：关键路径账本——命中/竞速/范围状态/并行预检各取一条既有真实断言链。
func TestT13PathLedger(t *testing.T) {
	t.Run("native_hit", TestMultiOriginNativeHit)
	t.Run("range_scope", TestRangeLedgerIsScopeLifetime)
	t.Run("race_release", TestRaceReleasesLeases)
	t.Run("parallel_preflight", TestParPreflightEarlyStopDoesNotWaitSlowSources)
}

// T15：内容完整性——坏 blob/谎报摘要/伪造摘要/格式异常均不得污染缓存。
func TestT15ContentIntegrity(t *testing.T) {
	t.Run("digest_mismatch", TestDigestMismatchEverywhereNotCached)
	t.Run("lying_self_digest", TestLyingSelfDigestRejected)
	t.Run("bogus_upstream_digest", TestBogusUpstreamDigestNotCached)
	t.Run("malformed_digest", TestMalformedDigestTreatedAsAbsent)
}

// T23：四种准入模式下租约语义（observe 观测、non_blocking 拒绝、wait_then_fallback 限时排队、blocking 等待释放）。
func TestT23FourModesLease(t *testing.T) {
	for _, mode := range []string{"observe", "non_blocking", "wait_then_fallback", "blocking"} {
		t.Run(mode, func(t *testing.T) {
			st := testGapStore(t)
			id := addSchedSource(t, st, "A", "https://a.example", 10, 1000)
			_, sch := g1aGW(t, st, scheduler.Config{Enabled: true, MaxPerSource: 1, Admission: mode, WaitTimeout: 40 * time.Millisecond})
			ctx := context.Background()
			first, err := sch.AcquireLease(ctx, id, scheduler.KindNormal)
			if err != nil || first == nil {
				t.Fatalf("首个租约: %v", err)
			}
			switch mode {
			case "observe":
				l, err := sch.AcquireLease(ctx, id, scheduler.KindNormal)
				if err != nil || l == nil {
					t.Fatalf("observe 模式应只记峰值不阻塞: err=%v", err)
				}
				l.Release(l.Token())
			case "non_blocking":
				if _, err := sch.AcquireLease(ctx, id, scheduler.KindNormal); !errors.Is(err, scheduler.ErrLeaseAtCap) {
					t.Fatalf("non_blocking 应拒绝: err=%v", err)
				}
			case "wait_then_fallback":
				if _, err := sch.AcquireLease(ctx, id, scheduler.KindNormal); !errors.Is(err, scheduler.ErrLeaseWaitTimeout) {
					t.Fatalf("wait_then_fallback 应限时后退化: err=%v", err)
				}
			case "blocking":
				ch := make(chan error, 1)
				go func() {
					l, err := sch.AcquireLease(ctx, id, scheduler.KindNormal)
					if err == nil && l != nil {
						l.Release(l.Token())
					}
					ch <- err
				}()
				time.Sleep(10 * time.Millisecond)
				first.Release(first.Token())
				if err := <-ch; err != nil {
					t.Fatalf("blocking 释放后应拿到租约: %v", err)
				}
				return
			}
			first.Release(first.Token())
		})
	}
}

// T24：成对墙钟节省——阈值内触发并给出节省量，反向不触发。
func TestT24FastWaitPairedWallclock(t *testing.T) {
	in := scheduler.WaitInputs{LayerBytes: 100 << 20, VPreferred: 10 << 20, VBackup: 1 << 20, WaitBudgetRemaining: 200 * time.Millisecond, EntryApplicable: true}
	saving, trigger, reason := scheduler.AutoWaitBenefit(in)
	if !trigger || reason != scheduler.DegradeNone || saving < 89*time.Second {
		t.Fatalf("成对墙钟应触发并节省≈89.8s: trigger=%v reason=%s saving=%v", trigger, reason, saving)
	}
	in.VPreferred, in.VBackup = in.VBackup, in.VPreferred
	if _, trigger, _ := scheduler.AutoWaitBenefit(in); trigger {
		t.Fatal("后备更快时不应触发")
	}
}

func TestT36UnknownLengthNoHead(t *testing.T) { TestT36LayerBytesUnknownNoProbe(t) }
func TestT37StaleSpeedUnits(t *testing.T)     { TestT37ProductionSpeedSampleAndMismatch(t) }

// T40：多源重叠——候选摘要一致性与第二源接管均保持既有断言。
func TestT40MultiLayerOverlap(t *testing.T) {
	t.Run("candidate_digest_cache", TestMultiOriginCandidateBlobDigestAndCache)
	t.Run("second_source_failover", TestMultiOriginSecondSourceFailoverKeepsDigest)
}

func TestT42DynamicScoreUnchanged(t *testing.T) {
	t.Run("below_threshold_fixed", TestB18DynamicBelowThresholdUsesFixed)
	t.Run("disabled_fixed", TestB18DynamicDisabledUsesFixed)
	t.Run("ready_and_order", TestB18DynamicReadyAndOrder)
	t.Run("sample_on_success", TestB18SampleCollectedOnSuccess)
	t.Run("official_no_sample", TestB18OfficialNoSample)
}

// L2-1 回归钉子：新补候选必须插在官方目标之前，否则官方目标一处理就返回，
// 尾链补位永远不可达。
func TestRefillReachableBeforeOfficial(t *testing.T) {
	st := testGapStore(t)
	a := addSchedSource(t, st, "A", "https://a.example", 10, 9000)
	addSchedSource(t, st, "B", "https://b.example", 20, 100)
	g, _ := g1aGW(t, st, scheduler.Config{Enabled: true, MaxCandidates: 3, MaxPerSource: 1, Admission: "non_blocking"})
	plan := g1aPlan(t, "https://upstream.example/v2/library/alpine/blobs/x", "github")
	existing := []fetchTarget{{c: &scheduler.Candidate{ID: a, Name: "A"}}, {u: plan.Upstream}}
	out := g.refillTargets(plan, nil, existing, map[int64]bool{a: true}, 0)
	if len(out) != 3 {
		t.Fatalf("应补入一个新候选: %+v", out)
	}
	if out[2].c != nil || out[2].u == nil || out[2].u.Host != plan.Upstream.Host {
		t.Fatalf("官方目标必须仍在链尾: %+v", out)
	}
	if out[1].c == nil || out[1].c.Name != "B" {
		t.Fatalf("新候选应插在官方之前: %+v", out)
	}
	// 已见候选不得重复补入。
	if again := g.refillTargets(plan, nil, out, map[int64]bool{a: true, out[1].c.ID: true}, 1); len(again) != len(out) {
		t.Fatalf("已见候选被重复补入: %+v", again)
	}
}

// refill 可达性见 TestRefillReachableBeforeOfficial。

// L1-F1 残留回归钉子：settleTarget 的提交后终止分支（父取消 / 不可接力 /
// 非源故障）既不 Report 也不 ReportOutcome，必须显式 ReleaseProbe 归还
// 半开探测资格，不能让它一直占到源被 Forget/成功结算才失效。
func TestSettleTerminalReleasesProbe(t *testing.T) {
	g, st, _, _, tok := newConsensusFixture(t)
	_, plan := stagePlan(t, g, tok, "/v2/library/alpine/manifests/latest")
	targets := g.targets(plan, nil)
	if len(targets) == 0 || targets[0].c == nil {
		t.Fatalf("夹具应有候选目标: %v", targets)
	}
	c := targets[0].c
	// 冷却设为 1ns：一次失败后立刻进入半开，可占用探测资格。
	g.SetScheduler(scheduler.New(st, scheduler.Config{Enabled: true, MaxCandidates: 3, FailCooldown: time.Nanosecond}))
	g.sched.Report(plan.Sched(), *c, false, time.Millisecond, scheduler.Hint{})
	time.Sleep(time.Millisecond)
	if !g.sched.ReserveProbe(context.Background(), plan.Sched(), c) {
		t.Fatalf("半开后应能占用探测资格: kind=%s id=%d", plan.Sched(), c.ID)
	}
	// 父 Context 已取消 → isTerminalTargetError 终止分支。
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	action, _, _, err := g.settleTarget(ctx, plan, targets[0], time.Now(), nil, false, 0, context.Canceled, relaySequential)
	if action != settleAbort || err == nil {
		t.Fatalf("取消应终止零后继: action=%v err=%v", action, err)
	}
	// 终止分支必须已归还探测资格：立刻能再次占用（否则要等源 Forget/成功结算）。
	if !g.sched.ReserveProbe(context.Background(), plan.Sched(), c) {
		t.Fatalf("终止分支未归还探测资格（只能等 ctx 或超时）: kind=%s id=%d", plan.Sched(), c.ID)
	}
}
