package api

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/auth"
	"github.com/zggnh12345/mirror-lens/internal/cache"
	"github.com/zggnh12345/mirror-lens/internal/gateway"
	"github.com/zggnh12345/mirror-lens/internal/runner"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// T04/T14/T45：调度顺序写口成功后发布 schedEpoch，最多保留 3 个去重有效项，
// 新请求快照立即生效。
func TestT04SchedOrderMax3AndPublish(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := auth.EnsureAdmin(st); err != nil {
		t.Fatal(err)
	}
	sch := scheduler.New(st, scheduler.Config{Enabled: true, ListTTL: 60 * time.Second, MaxCandidates: 3})
	eng := runner.New(st)
	eng.OnChange(sch.Invalidate)
	cs, err := cache.New(filepath.Join(dir, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	gw := gateway.New(st, gateway.Options{Cache: cs})
	h := New(st, eng, gw, nil, sch)
	ck := setupPanel(t, h)

	var ids []int64
	for i := 0; i < 4; i++ {
		id, err := st.AddSource(store.Source{
			Name: fmt.Sprintf("s%d", i), BaseURL: fmt.Sprintf("http://127.0.0.1:%d", 1+i),
			Status: "usable", Enabled: true, DockerCap: store.CapYes,
		})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	// 预热缓存。
	if got := sch.Candidates("docker"); len(got) != 3 {
		t.Fatalf("初始候选数不对: %d", len(got))
	}
	before := sch.Epoch()
	body := fmt.Sprintf(`{"mode":"manual","orders":{"docker":[%d,%d,%d,%d]}}`, ids[3], ids[2], ids[1], ids[0])
	rec := postJSON(h, "/api/sched-order", body, ck)
	if rec.Code != http.StatusOK {
		t.Fatalf("写顺序应 200，得到 %d: %s", rec.Code, rec.Body.String())
	}
	mo := st.GetSchedOrder()
	if len(mo.Orders["docker"]) != 3 {
		t.Fatalf("最多保留 3 个有效项，实际 %v", mo.Orders["docker"])
	}
	if sch.Epoch() <= before {
		t.Fatalf("发布点必须递增 schedEpoch: %d -> %d", before, sch.Epoch())
	}
	got := sch.Candidates("docker")
	if len(got) != 3 || got[0].ID != ids[3] {
		t.Fatalf("新请求应使用新手动顺序: %+v", got)
	}
}

// G2-A 公共夹具：带真实 scheduler 的 API server，返回 store / scheduler / engine / handler / 面板会话。
func g1aServer(t *testing.T) (*store.Store, *scheduler.Scheduler, *runner.Engine, http.Handler, *http.Cookie) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := auth.EnsureAdmin(st); err != nil {
		t.Fatal(err)
	}
	sch := scheduler.New(st, scheduler.Config{Enabled: true, ListTTL: time.Minute, MaxCandidates: 3, MaxPerSource: 2})
	eng := runner.New(st)
	eng.OnChange(sch.Invalidate)
	cs, err := cache.New(filepath.Join(dir, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	gw := gateway.New(st, gateway.Options{Cache: cs})
	h := New(st, eng, gw, nil, sch)
	return st, sch, eng, h, setupPanel(t, h)
}

func g1aSource(t *testing.T, st *store.Store, name string) int64 {
	t.Helper()
	id, err := st.AddSource(store.Source{
		Name: name, BaseURL: "https://" + name + ".example", Status: "usable",
		Enabled: true, DockerCap: store.CapYes, GithubCap: store.CapYes,
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// T14：顺序发布后新请求用新快照；失效的手动顺序与禁用源都不再被使用。
func TestT14ConfigPublishNewRequest(t *testing.T) {
	st, sch, eng, h, ck := g1aServer(t)
	x := g1aSource(t, st, "x")
	y := g1aSource(t, st, "y")

	if warm := sch.Candidates("docker"); len(warm) != 2 {
		t.Fatalf("预热应有 2 个候选，实际 %d", len(warm))
	}
	ep0 := sch.Epoch()
	body := fmt.Sprintf(`{"mode":"manual","orders":{"docker":[%d,%d]}}`, y, x)
	rec := postJSON(h, "/api/sched-order", body, ck)
	if rec.Code != http.StatusOK {
		t.Fatalf("发布顺序应 200，实际 %d: %s", rec.Code, rec.Body.String())
	}
	if sch.Epoch() <= ep0 {
		t.Fatalf("发布点应递增 schedEpoch: %d -> %d", ep0, sch.Epoch())
	}
	got := sch.Candidates("docker")
	if len(got) != 2 || got[0].ID != y {
		t.Fatalf("新请求应使用新手动顺序 y 开头: %+v", got)
	}

	// 禁用首选源并重新发布；新请求不得再用禁用源，也不得沿用旧顺序。
	off := false
	if err := eng.UpdateSource(y, &off, nil, nil, nil); err != nil {
		t.Fatalf("禁用源: %v", err)
	}
	sch.InvalidateLists()
	got2 := sch.Candidates("docker")
	if len(got2) == 0 {
		t.Fatal("禁用一个源后仍有候选")
	}
	for _, c := range got2 {
		if c.ID == y {
			t.Fatalf("禁用源 y 仍被新请求使用: %+v", got2)
		}
	}
}

// T18：诊断面板的 Snapshot 与派发并行，不消耗真实派发资格、不置探测。
func TestT18SnapshotNoDispatch(t *testing.T) {
	st, sch, _, h, ck := g1aServer(t)
	x := g1aSource(t, st, "x")

	l, err := sch.AcquireLease(context.Background(), x, scheduler.KindNormal)
	if err != nil || l == nil {
		t.Fatalf("申请真实名额失败: %v", err)
	}
	before := sch.LeaseHeld(x)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := get(h, "/api/accel/stats", nil, ck)
			if rec.Code != http.StatusOK {
				t.Errorf("面板快照应 200，实际 %d", rec.Code)
			}
		}()
	}
	wg.Wait()
	if got := sch.LeaseHeld(x); got != before {
		t.Fatalf("快照改变了在飞名额: %d -> %d", before, got)
	}
	for _, c := range sch.Candidates("docker") {
		if c.Probe {
			t.Fatalf("快照不应产生探测: %+v", c)
		}
	}
	l.Release(l.Token())
}

// T41：旧重建晚于配置变更返回时，新请求读回仍为新顺序。
func TestT41LateCacheRebuild(t *testing.T) {
	st, sch, _, h, ck := g1aServer(t)
	x := g1aSource(t, st, "x")
	y := g1aSource(t, st, "y")

	if err := st.SetSchedOrder(store.SchedOrder{Mode: "manual", Orders: map[string][]int64{"docker": {y, x}}}); err != nil {
		t.Fatal(err)
	}
	sch.InvalidateLists()
	if got := sch.Candidates("docker"); len(got) != 2 || got[0].ID != y {
		t.Fatalf("旧顺序应以 y 开头: %+v", got)
	}

	// 持续触发重建的同时发布新顺序 x,y。
	var wg sync.WaitGroup
	stop := make(chan struct{})
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					_ = sch.Candidates("docker")
				}
			}
		}()
	}
	body := fmt.Sprintf(`{"mode":"manual","orders":{"docker":[%d,%d]}}`, x, y)
	rec := postJSON(h, "/api/sched-order", body, ck)
	close(stop)
	wg.Wait()
	if rec.Code != http.StatusOK {
		t.Fatalf("发布新顺序应 200，实际 %d", rec.Code)
	}
	got := sch.Candidates("docker")
	if len(got) != 2 || got[0].ID != x {
		t.Fatalf("逆序读回应使用新顺序 x 开头: %+v", got)
	}
}

// T45：发布/提交双序下不误报耗尽、不跨轮释放、不越过手动首选。
func TestT45ConfigPublishCommitOrder(t *testing.T) {
	st, sch, _, h, ck := g1aServer(t)
	x := g1aSource(t, st, "x")
	y := g1aSource(t, st, "y")

	first := fmt.Sprintf(`{"mode":"manual","orders":{"docker":[%d,%d]}}`, x, y)
	if rec := postJSON(h, "/api/sched-order", first, ck); rec.Code != http.StatusOK {
		t.Fatalf("发布 x 首选应 200，实际 %d", rec.Code)
	}
	oldEpoch := sch.Epoch()
	lx, err := sch.AcquireLease(context.Background(), x, scheduler.KindNormal)
	if err != nil || lx == nil {
		t.Fatalf("旧轮取得名额失败: %v", err)
	}

	// 新轮发布 y 首选。
	second := fmt.Sprintf(`{"mode":"manual","orders":{"docker":[%d,%d]}}`, y, x)
	if rec := postJSON(h, "/api/sched-order", second, ck); rec.Code != http.StatusOK {
		t.Fatalf("发布 y 首选应 200，实际 %d", rec.Code)
	}
	if sch.Epoch() <= oldEpoch {
		t.Fatalf("配置变更应递增 schedEpoch: %d -> %d", oldEpoch, sch.Epoch())
	}

	// 不越过手动首选：旧轮 x 持有名额也不能让 x 顶到 y 前面。
	got := sch.Candidates("docker")
	if len(got) == 0 || got[0].ID != y {
		t.Fatalf("新轮必须按手动首选 y 开头: %+v", got)
	}
	// 不误报耗尽：仍能取得新名额。
	ly, err := sch.AcquireLease(context.Background(), y, scheduler.KindNormal)
	if err != nil || ly == nil {
		t.Fatalf("新轮应能取得 y 名额: %v", err)
	}
	// 不跨轮释放：旧轮名额仍由旧轮自己持有。
	if held := sch.LeaseHeld(x); held != 1 {
		t.Fatalf("旧轮名额被跨轮释放: held=%d", held)
	}
	// 旧代次结果只进事件账，不改写新轮状态。
	sch.ReportOutcome("docker", scheduler.Candidate{ID: y, Name: "y", Epoch: oldEpoch}, scheduler.OutcomeFail, time.Millisecond)
	got2 := sch.Candidates("docker")
	if len(got2) == 0 || got2[0].ID != y {
		t.Fatalf("旧轮结果污染了新轮首选: %+v", got2)
	}
	lx.Release(lx.Token())
	ly.Release(ly.Token())
}

// T26：等待期间配置代次变化后废弃旧链、按新顺序重选；旧轮占用不跨轮释放、预算不重开。
func TestT26ConfigDuringWaitReselect(t *testing.T) {
	st, sch, _, h, ck := g1aServer(t)
	var ids []int64
	for i := 1; i <= 3; i++ {
		id, err := st.AddSource(store.Source{
			Name: fmt.Sprintf("s%d", i), BaseURL: fmt.Sprintf("http://127.0.0.1:%d", 8000+i),
			Status: "usable", Enabled: true, DockerCap: store.CapYes,
		})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	// 旧轮：手动顺序 A→B→C，旧链已拿到 A 的租约（等待中）。
	first := fmt.Sprintf(`{"mode":"manual","orders":{"docker":[%d,%d,%d]}}`, ids[0], ids[1], ids[2])
	if rec := postJSON(h, "/api/sched-order", first, ck); rec.Code != http.StatusOK {
		t.Fatalf("旧顺序写入失败: %d %s", rec.Code, rec.Body.String())
	}
	oldEpoch := sch.Epoch()
	oldCands := sch.Candidates("docker")
	if len(oldCands) == 0 || oldCands[0].ID != ids[0] {
		t.Fatalf("旧顺序未生效: %+v", oldCands)
	}
	oldLease, err := sch.AcquireLease(context.Background(), ids[0], scheduler.KindNormal)
	if err != nil || oldLease == nil {
		t.Fatalf("旧轮占位失败: %v", err)
	}
	// 等待期间通过真实写口发布新顺序 B→C→A。
	second := fmt.Sprintf(`{"mode":"manual","orders":{"docker":[%d,%d,%d]}}`, ids[1], ids[2], ids[0])
	if rec := postJSON(h, "/api/sched-order", second, ck); rec.Code != http.StatusOK {
		t.Fatalf("新顺序发布失败: %d %s", rec.Code, rec.Body.String())
	}
	if sch.Epoch() <= oldEpoch {
		t.Fatalf("写口未发布 schedEpoch: %d -> %d", oldEpoch, sch.Epoch())
	}
	if sch.EpochValid(oldEpoch) {
		t.Fatal("旧配置代次仍有效，旧链未被废弃")
	}
	newCands := sch.Candidates("docker")
	if len(newCands) == 0 || newCands[0].ID != ids[1] {
		t.Fatalf("新请求未按新顺序重选: %+v", newCands)
	}
	for _, c := range newCands {
		if c.Epoch != 0 && !sch.EpochValid(c.Epoch) {
			t.Fatalf("新候选携带失效代次: %+v", c)
		}
	}
	// 旧轮租约仍归旧轮：发布/重选不得跨轮释放或重开预算。
	if held := sch.LeaseHeld(ids[0]); held != 1 {
		t.Fatalf("旧轮占位被跨轮释放: held=%d", held)
	}
	newLease, err := sch.AcquireLease(context.Background(), ids[1], scheduler.KindNormal)
	if err != nil || newLease == nil {
		t.Fatalf("新轮获取 B 预算失败: %v", err)
	}
	oldLease.Release(oldLease.Token())
	newLease.Release(newLease.Token())
	if sch.LeaseHeld(ids[0]) != 0 || sch.LeaseHeld(ids[1]) != 0 {
		t.Fatalf("收尾预算残留: A=%d B=%d", sch.LeaseHeld(ids[0]), sch.LeaseHeld(ids[1]))
	}
}
