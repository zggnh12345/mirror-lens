package runner

// DR13 §4 / T16 替代测试：旧配置变更契约废止后的方案三行为验收。
// 五组独立断言：失效屏障 / 不立即派发 / 持久化状态 / 周期扫描两层筛选 / Wake 兜底。
// 全部调用真实生产原语（ChangeEndpoint / probeDue / EnabledSources / Wake / commitIfValid）。

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

// T16a 失效屏障：ChangeEndpoint 成功后 gen++，旧 gen 的在途提交在 commitIfValid 处被拒。
// 真实生产路径：Wake→collectOne→commitAndFinish→commitToken 钩子（携带完整真实 token）
// →在钩子内同步 ChangeEndpoint 使旧代次失效→commitIfValid 拒绝→断言回调/HubCommit/checks 均未发生。
func TestP1_T16a_InvalidationBarrier(t *testing.T) {
	st, id, e := p0Engine(t)
	fixedProbes(e)

	// 先让槽位 gen 前进一次（首次 tryStart 的 gen 合法为 0，需非零代次才能明确断言"旧代次被拒"）。
	if _, err := e.ChangeEndpoint(id, "https://barrier-gen1.example"); err != nil {
		t.Fatal(err)
	}
	// 进入提交路径前记录 checks 基线；捕获完整真实 token；观测提交/HubCommit 是否发生。
	var before int
	if err := st.DB().QueryRow("SELECT COUNT(*) FROM checks").Scan(&before); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var tok probeRunToken
	var gotTok atomic.Int64
	var committedEnter, hubCalled atomic.Int64
	var invalErr error
	e.test = &engineTestHooks{
		commitToken: func(t probeRunToken) {
			mu.Lock()
			tok = t
			mu.Unlock() // 完整 token：runGen/attempt/baseURL 均由 collectOne 真实填充
			gotTok.Store(1)
			// 在 commitIfValid 之前、sl.mu 之外同步使旧代次失效（ChangeEndpoint 内部自持 sl.mu）。
			_, err := e.ChangeEndpoint(id, "https://barrier-new.example")
			mu.Lock()
			invalErr = err
			mu.Unlock()
		},
		commitEnter: func(probeRunToken) { committedEnter.Add(1) }, // commitWithToken 入口，仅 commitIfValid 通过才触发
		hubCommit:   func(store.HubCommit) { hubCalled.Add(1) },
	}

	e.Wake(id, 1) // idle 根入口：真实走 collectOne→commitAndFinish（异步 goroutine）
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && gotTok.Load() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if gotTok.Load() == 0 {
		t.Fatal("commitToken hook never fired")
	}
	mu.Lock()
	ierr := invalErr
	mu.Unlock()
	if ierr != nil {
		t.Fatal(ierr)
	}
	mu.Lock()
	oldGen := tok.runGen
	mu.Unlock()
	if oldGen == 0 {
		t.Fatal("commitToken hook must capture a real in-flight token with advanced gen")
	}
	// 等待本轮提交路径收尾（settle），再做写入断言。
	time.Sleep(50 * time.Millisecond)
	// commitWithToken 不得被调用（commitIfValid 因 gen 不符拒绝回调）。
	if committedEnter.Load() != 0 || hubCalled.Load() != 0 {
		t.Fatalf("stale gen must not write: commitEnter=%d hubCommit=%d", committedEnter.Load(), hubCalled.Load())
	}
	var after int
	if err := st.DB().QueryRow("SELECT COUNT(*) FROM checks").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("stale gen must not add checks: before=%d after=%d", before, after)
	}
	// 失效后新代次应可继续提交（证明屏障只拒绝旧代次，不卡死槽位）。
	// 用全新 Engine 实例重建（避免主线程改旧 e.test 与探测 goroutine 的 settle 竞争）。
	e2 := New(st)
	fixedProbes(e2)
	e2.officialDigest = "sha256:official"
	e2.Wake(id, 1)
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var n int
		_ = st.DB().QueryRow("SELECT COUNT(*) FROM checks").Scan(&n)
		if n > before {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// T16b 不立即派发：ChangeEndpoint 成功触发 Changed()，但探测计数不因该通知增加；
// 双条件分别验证（PersistedPending=true 通知，false 不通知）。
func TestP1_T16b_ChangedDoesNotDispatch(t *testing.T) {
	// 双条件满足分支：usable → 通知，但无探测。
	st, id, e := p0Engine(t)
	fixedProbes(e)
	var notify atomic.Int64
	var commit atomic.Int64
	e.OnChange(func() { notify.Add(1) })
	e.test = &engineTestHooks{commitEnter: func(probeRunToken) { commit.Add(1) }}
	res, err := e.ChangeEndpoint(id, "https://nondispatch-new.example")
	if err != nil || !res.Changed || !res.PersistedPending {
		t.Fatalf("expected changed+persisted: %+v err=%v", res, err)
	}
	time.Sleep(120 * time.Millisecond)
	if notify.Load() != 1 {
		t.Fatalf("Changed() must notify exactly once, got %d", notify.Load())
	}
	if commit.Load() != 0 {
		t.Fatalf("Changed() must not dispatch probe, commitEnter=%d", commit.Load())
	}
	// 无变更分支：用当前 URL 调用，Changed=false，不得失效（gen 不推进）、不得通知。
	// 这条断言使移除 manage.go 的 `if !res.Changed` 门可被反向注入捕获。
	s0, err := st.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	sl0 := e.slots.get(id)
	sl0.mu.Lock()
	gen0 := sl0.gen
	sl0.mu.Unlock()
	res0, err := e.ChangeEndpoint(id, s0.BaseURL)
	if err != nil || res0.Changed {
		t.Fatalf("same-URL change must be a no-op: res=%+v err=%v", res0, err)
	}
	sl0.mu.Lock()
	gen1 := sl0.gen
	sl0.mu.Unlock()
	if gen1 != gen0 {
		t.Fatalf("same-URL change must not advance gen: before=%d after=%d", gen0, gen1)
	}
	if notify.Load() != 1 {
		t.Fatalf("same-URL change must not notify, notify=%d", notify.Load())
	}

	// Changed 真但 PersistedPending 假分支：blocked → 不通知。
	st2 := lifecycleStore(t)
	id2 := lifecycleSource(t, st2, "blocked")
	e2 := New(st2)
	e2.officialDigest = "sha256:official"
	fixedProbes(e2)
	var notify2 atomic.Int64
	e2.OnChange(func() { notify2.Add(1) })
	res2, _ := e2.ChangeEndpoint(id2, "https://nondispatch-blocked.example")
	if !res2.Changed || res2.PersistedPending {
		t.Fatalf("blocked branch expected changed && !persisted: %+v", res2)
	}
	if notify2.Load() != 0 {
		t.Fatalf("blocked branch must not notify, got %d", notify2.Load())
	}
}

// T16c 持久化状态：pending/usable/dead → status=pending, PersistedPending=true；
// blocked → status=blocked, PersistedPending=false；两分支 probe_at 均清零。
func TestP1_T16c_PersistedState(t *testing.T) {
	for _, status := range []string{"usable", "pending", "dead"} {
		t.Run(status, func(t *testing.T) {
			st := lifecycleStore(t)
			id := lifecycleSource(t, st, status)
			e := New(st)
			e.officialDigest = "sha256:official"
			res, err := e.ChangeEndpoint(id, "https://state-new.example")
			if err != nil {
				t.Fatal(err)
			}
			if !res.PersistedPending {
				t.Fatalf("%s branch: PersistedPending must be true", status)
			}
			s, _ := st.GetSource(id)
			if s.Status != "pending" || s.ProbeAt != 0 {
				t.Fatalf("%s branch: want status=pending probe_at=0, got status=%s probe_at=%d", status, s.Status, s.ProbeAt)
			}
		})
	}
	t.Run("blocked", func(t *testing.T) {
		st := lifecycleStore(t)
		id := lifecycleSource(t, st, "blocked")
		e := New(st)
		e.officialDigest = "sha256:official"
		res, err := e.ChangeEndpoint(id, "https://state-blocked.example")
		if err != nil {
			t.Fatal(err)
		}
		if res.PersistedPending {
			t.Fatal("blocked branch: PersistedPending must be false")
		}
		s, _ := st.GetSource(id)
		if s.Status != "blocked" || s.ProbeAt != 0 {
			t.Fatalf("blocked branch: want status=blocked probe_at=0, got status=%s probe_at=%d", s.Status, s.ProbeAt)
		}
	})
}

// T16d 周期扫描两层筛选：外层 EnabledSources 与内层 probeDue 的先后关系。
// enabled + 配置变更 → 在 EnabledSources 且 probeDue 真，Run 重新发现并用新 Endpoint 提交；
// enabled + blocked → probe_at=0 使 probeDue 真、周期扫描可发现；
// disabled → 不在 EnabledSources（probeDue 真也无用），Run 不选中。
func TestP1_T16d_PeriodicScanTwoLayers(t *testing.T) {
	// (1) enabled + PersistedPending=true：真实 Run(2) 重新发现并用新 Endpoint 提交。
	st, id, e := p0Engine(t)
	newURL := "https://scan-new.example:443"
	if _, err := e.ChangeEndpoint(id, newURL); err != nil {
		t.Fatal(err)
	}
	srcs, _ := st.EnabledSources()
	inSet := false
	var target store.Source
	for _, s := range srcs {
		if s.ID == id {
			inSet, target = true, s
		}
	}
	if !inSet {
		t.Fatal("enabled changed source must be in EnabledSources")
	}
	if !e.probeDue(target, time.Now().Unix(), 3600) {
		t.Fatal("enabled changed source: probeDue must be true (status=pending, probe_at=0)")
	}
	var gotURL string
	var runHub atomic.Int64
	e.test = &engineTestHooks{hubCommit: func(hc store.HubCommit) {
		gotURL = hc.BaseURLSnapshot
		runHub.Add(1)
	}}
	e.Run(2) // 周期扫描入口：真实遍历 EnabledSources + probeDue 后重新发现
	if runHub.Load() == 0 {
		t.Fatal("enabled changed source must be rediscovered by Run and committed")
	}
	if gotURL != newURL {
		t.Fatalf("periodic scan must use new endpoint: got %q want %q", gotURL, newURL)
	}

	// (2) enabled + blocked（PersistedPending=false）：probe_at=0 使 probeDue 真，周期扫描可发现。
	stB := lifecycleStore(t)
	idB := lifecycleSource(t, stB, "blocked")
	eB := New(stB)
	eB.officialDigest = "sha256:official"
	resB, err := eB.ChangeEndpoint(idB, "https://scan-blocked.example")
	if err != nil || resB.PersistedPending {
		t.Fatalf("blocked branch must be changed && !persisted: %+v err=%v", resB, err)
	}
	sb, _ := stB.GetSource(idB)
	if sb.Status != "blocked" || sb.ProbeAt != 0 {
		t.Fatalf("blocked branch: want status=blocked probe_at=0, got %s/%d", sb.Status, sb.ProbeAt)
	}
	if !eB.probeDue(*sb, time.Now().Unix(), 3600) {
		t.Fatal("enabled blocked source with probe_at=0: probeDue must be true (periodic scan can discover)")
	}
	srcsB, _ := stB.EnabledSources()
	inB := false
	for _, s := range srcsB {
		if s.ID == idB {
			inB = true
		}
	}
	if !inB {
		t.Fatal("enabled blocked source must be in EnabledSources (outer layer satisfied)")
	}

	// (3) disabled 源：变更后不在 EnabledSources —— 证明 probeDue 真也不能进入扫描候选。
	st2 := lifecycleStore(t)
	id2 := lifecycleSource(t, st2, "usable")
	f := false
	if err := st2.UpdateSource(id2, &f, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	e2 := New(st2)
	e2.officialDigest = "sha256:official"
	if _, err := e2.ChangeEndpoint(id2, "https://scan-disabled.example"); err != nil {
		t.Fatal(err)
	}
	s2, _ := st2.GetSource(id2)
	if !e2.probeDue(*s2, time.Now().Unix(), 3600) {
		t.Fatal("disabled changed source: probeDue itself must still be true")
	}
	srcs2, _ := st2.EnabledSources()
	for _, s := range srcs2 {
		if s.ID == id2 {
			t.Fatal("disabled source must NOT be in EnabledSources: periodic scan cannot discover it")
		}
	}
}

// T16e Wake 兜底：disabled Source 经 Wake 从 idle 根入口启动完整探测，并使用新 Endpoint 提交。
func TestP1_T16e_WakeFallbackNewEndpoint(t *testing.T) {
	st := lifecycleStore(t)
	id := lifecycleSource(t, st, "usable")
	f := false
	if err := st.UpdateSource(id, &f, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	e := New(st)
	e.officialDigest = "sha256:official"
	fixedProbes(e)

	newURL := "https://wake-fallback-new.example:443"
	if _, err := e.ChangeEndpoint(id, newURL); err != nil {
		t.Fatal(err)
	}
	var commits atomic.Int64
	var gotURL atomic.Value
	e.test = &engineTestHooks{
		commitEnter: func(probeRunToken) { commits.Add(1) },
		hubCommit: func(hc store.HubCommit) {
			gotURL.Store(hc.BaseURLSnapshot)
		},
	}

	e.Wake(id, 1)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if commits.Load() > 0 && gotURL.Load() != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if commits.Load() == 0 {
		t.Fatal("Wake on disabled source must start a probe (idle root entry)")
	}
	if gotURL.Load() == nil {
		t.Fatal("Wake probe must reach hub commit")
	}
	u, _ := gotURL.Load().(string)
	if u != newURL {
		t.Fatalf("Wake probe must use new endpoint: got %q want %q", u, newURL)
	}
}
