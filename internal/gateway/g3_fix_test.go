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
