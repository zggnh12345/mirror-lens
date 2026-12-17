package gateway

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// G3 第2线 F2：手动段即使层长已知/未知、自动收益公式不成立，也必须走等待判定。
func TestG3ManualKnownLayerTriggersWait(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	idA := addSchedSource(t, st, "A", "https://a.example", 10, 9000)
	idB := addSchedSource(t, st, "B", "https://b.example", 20, 8000)
	idC := addSchedSource(t, st, "C", "https://c.example", 30, 7000)
	if err := st.SetSchedOrder(store.SchedOrder{Mode: "manual", Orders: map[string][]int64{
		"github": {idA, idB, idC},
	}}); err != nil {
		t.Fatal(err)
	}
	g, sch := g1aGW(t, st, scheduler.Config{
		Enabled: true, MaxCandidates: 3, MaxPerSource: 1, WaitTimeout: time.Second, Admission: "wait_then_fallback",
	})
	cs := sch.Candidates("github")
	if len(cs) != 3 || cs[0].ID != idA {
		t.Fatalf("手动前三未加载: %+v", cs)
	}
	targets := []fetchTarget{{c: &cs[0]}, {c: &cs[1]}}
	for _, layer := range []int64{1 << 20, 0} {
		plan := &adapter.Plan{Kind: "raw", SchedKey: "github", ResourceKind: adapter.ResourceBlob, LayerBytes: layer}
		trig, eval, reason := g.evaluateLayerWait(plan, targets)
		if !trig || !eval || reason != scheduler.DegradeNone {
			t.Fatalf("手动段应触发等待（层长 %d）: trigger=%v evaluated=%v reason=%s", layer, trig, eval, reason)
		}
	}
}

// G3 第2线 F4：普通候选已提交尝试数达到上限后，refill 不得再派发第 4 个镜像源。
func TestG3RefillStopsAtSubmittedAttemptsCap(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var h0, h1, h2, h3, h4 int32
	s1 := g1aSrv(t, "", 500, &h1)
	s2 := g1aSrv(t, "", 500, &h2)
	s3 := g1aSrv(t, "", 500, &h3)
	s4 := g1aSrv(t, "", 500, &h4)
	origin := g1aSrv(t, "", 500, &h0)
	defer s1.Close()
	defer s2.Close()
	defer s3.Close()
	defer s4.Close()
	defer origin.Close()
	addSchedSource(t, st, "s1", s1.URL, 10, 9000)
	addSchedSource(t, st, "s2", s2.URL, 20, 8000)
	addSchedSource(t, st, "s3", s3.URL, 30, 7000)
	addSchedSource(t, st, "s4", s4.URL, 40, 1000)
	g, sch := g1aGW(t, st, scheduler.Config{
		Enabled: true, MaxCandidates: 3, MaxPerSource: 1, WaitTimeout: 20 * time.Millisecond, Admission: "non_blocking",
	})
	if cs := sch.Candidates("github"); len(cs) != 3 {
		t.Fatalf("首轮候选应为 3: %+v", cs)
	}
	plan := g1aPlan(t, origin.URL+"/a.txt", "github")
	_, _, _, _ = g.upstreamRequestFrom(context.Background(), plan, nil, nil)
	if atomic.LoadInt32(&h1) == 0 || atomic.LoadInt32(&h2) == 0 || atomic.LoadInt32(&h3) == 0 {
		t.Fatalf("前三候选应各尝试一次: %d/%d/%d", h1, h2, h3)
	}
	if atomic.LoadInt32(&h0) == 0 {
		t.Fatal("官方兜底应仍被尝试")
	}
	if got := atomic.LoadInt32(&h4); got != 0 {
		t.Fatalf("已提交尝试数达上限后不得再派发第 4 源，实际命中 %d", got)
	}
}

// 第1线二轮：A 因半开探测已被占用在提交前失格（不占 attempts）；
// B/C 提交后失格但 attempts 未到上限，官方目标处理前必须补入 D 并实际派发。
func TestG3RefillDispatchedBeforeOfficialAfterPreCommitFailures(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var hA, hB, hC, hD, hO int32
	aSrv := g1aSrv(t, "A-body", 0, &hA)
	bSrv := g1aSrv(t, "", 500, &hB)
	cSrv := g1aSrv(t, "", 500, &hC)
	dSrv := g1aSrv(t, "D-body", 0, &hD)
	oSrv := g1aSrv(t, "official-body", 0, &hO)
	defer aSrv.Close()
	defer bSrv.Close()
	defer cSrv.Close()
	defer dSrv.Close()
	defer oSrv.Close()
	idA := addSchedSource(t, st, "A", aSrv.URL, 10, 9000)
	addSchedSource(t, st, "B", bSrv.URL, 20, 8000)
	addSchedSource(t, st, "C", cSrv.URL, 30, 7000)
	addSchedSource(t, st, "D-refill", dSrv.URL, 40, 1000)
	g, sch := g1aGW(t, st, scheduler.Config{
		Enabled: true, MaxCandidates: 3, MaxPerSource: 1, WaitTimeout: 20 * time.Millisecond,
		Admission: "non_blocking", FailCooldown: time.Nanosecond,
	})
	// 让 A 进入半开并由另一路占住探测资格：本次请求对 A 是提交前失格。
	cs0 := sch.Candidates("github")
	if len(cs0) == 0 || cs0[0].ID != idA {
		t.Fatalf("测试夹具：A 应为首候选: %+v", cs0)
	}
	ca := cs0[0]
	sch.Report("github", ca, false, 0)
	time.Sleep(time.Millisecond)
	ca = sch.Candidates("github")[0]
	holdCtx, holdCancel := context.WithCancel(context.Background())
	defer holdCancel()
	if !sch.ReserveProbe(holdCtx, "github", &ca) {
		t.Fatalf("测试夹具：应能占住 A 的半开探测资格: %+v", ca)
	}
	plan := g1aPlan(t, oSrv.URL+"/a.txt", "github")
	resp, _, _, err := g.upstreamRequestFrom(context.Background(), plan, nil, nil)
	if err != nil {
		t.Fatalf("refill 后应由 D 供数，得到错误: %v", err)
	}
	if got := g1aBody(t, resp); got != "D-body" {
		t.Fatalf("正文应来自补位 D: %q", got)
	}
	if atomic.LoadInt32(&hA) != 0 {
		t.Fatalf("A 半开占用中不应被派发: %d", hA)
	}
	if atomic.LoadInt32(&hB) != 1 || atomic.LoadInt32(&hC) != 1 {
		t.Fatalf("B/C 应各尝试一次: B=%d C=%d", hB, hC)
	}
	if atomic.LoadInt32(&hD) != 1 {
		t.Fatalf("补位 D 应被实际派发一次: %d", hD)
	}
	if atomic.LoadInt32(&hO) != 0 {
		t.Fatalf("补位成功时不应落到官方源: %d", hO)
	}
}
