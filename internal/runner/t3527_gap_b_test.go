package runner

// t3527_gap_b_test.go — 3.5.27 ledger 覆盖项 T29/T32/T35/T37/T39/T52/T53/
// T58/T94/T99/T113/T114 的直接具名测试。只新增本文件，不改生产代码与其它测试。
//
// 复用 internal/runner 既有 helper：openT384049Store / addT384049Node
// （见 t38_t40_t49_node_aggregate_test.go）。

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/probe"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// commit3527EndpointProbe 写一次 Endpoint 级探测结果，可带诊断文本（DNS/TLS）。
func commit3527EndpointProbe(t *testing.T, st *store.Store, nodeID, endpointID, gen int64, ok, tlsOK bool, errText string) store.EndpointProbeCommitResult {
	t.Helper()
	res, err := st.CommitEndpointProbe(store.EndpointProbeCommit{
		NodeID: nodeID, EndpointID: endpointID, Gen: gen,
		OK: ok, At: time.Now().Unix(), Kind: "registry",
		TLSOK: tlsOK, HTTPCode: 200, ErrorText: errText,
	})
	if err != nil {
		t.Fatalf("CommitEndpointProbe(node=%d ep=%d ok=%v): %v", nodeID, endpointID, ok, err)
	}
	return res
}

// register3527Member 在活动 Round 中以 Node 为唯一键注册一个成员，并返回票据。
func register3527Member(t *testing.T, e *Engine, rd *round, id int64, baseURL string, epID, epGen int64) (roundTicket, uint64, uint64) {
	t.Helper()
	sl := e.slotForSource(id)
	gen, attempt, started := sl.tryStartTicket(3)
	if !started {
		t.Fatalf("Node %d tryStartTicket 未启动", id)
	}
	sl.mu.Lock()
	tk := roundTicket{}
	if !e.roundRegister(rd, &tk, id, baseURL, gen, epID, uint64(epGen)) {
		sl.mu.Unlock()
		t.Fatalf("Node %d roundRegister 失败", id)
	}
	sl.mu.Unlock()
	return tk, gen, attempt
}

func endpoint3527ByID(eps []store.Endpoint, id int64) (store.Endpoint, bool) {
	for _, ep := range eps {
		if ep.ID == id {
			return ep, true
		}
	}
	return store.Endpoint{}, false
}

func contains3527(ids []int64, id int64) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

// T29：Node 禁用后，其所有 Endpoint 在候选层（EnabledSources / 到期探测队列）
// 全部不可调度，且 Node 聚合为 disabled。
func TestT3527_T29_DisabledNodeUnschedulableAtCandidateLayer(t *testing.T) {
	st := openT384049Store(t)
	defer st.Close()

	id := addT384049Node(t, st, "https://t3527-t29.example", "t3527-t29")
	if _, err := st.AddEndpoint(id, "https://t3527-t29-b.example", ""); err != nil {
		t.Fatalf("AddEndpoint: %v", err)
	}

	before, err := st.EnabledSources()
	if err != nil || len(before) != 1 || before[0].ID != id {
		t.Fatalf("禁用前候选集 = %v, %v", before, err)
	}
	dueBefore, err := st.ListDueEndpointProbes(time.Now().Unix())
	if err != nil {
		t.Fatalf("ListDueEndpointProbes(前): %v", err)
	}
	if n := count3527Due(dueBefore, id); n != 2 {
		t.Fatalf("禁用前该 Node 到期 Endpoint 应为 2，实际 %d", n)
	}

	e := New(st)
	off := false
	if err := e.UpdateSource(id, &off, nil, nil, nil); err != nil {
		t.Fatalf("UpdateSource(disable): %v", err)
	}

	after, err := st.EnabledSources()
	if err != nil {
		t.Fatalf("EnabledSources(后): %v", err)
	}
	for _, s := range after {
		if s.ID == id {
			t.Fatalf("已禁用 Node %d 仍进入候选层", id)
		}
	}
	dueAfter, err := st.ListDueEndpointProbes(time.Now().Unix())
	if err != nil {
		t.Fatalf("ListDueEndpointProbes(后): %v", err)
	}
	if n := count3527Due(dueAfter, id); n != 0 {
		t.Fatalf("Node 禁用后所有 Endpoint 都应不可调度，实际仍有 %d 个", n)
	}
	agg, err := st.NodeAggregate(id)
	if err != nil || agg != "disabled" {
		t.Fatalf("NodeAggregate = %q, %v，期望 disabled", agg, err)
	}
}

func count3527Due(due []store.DueEndpointProbe, nodeID int64) int {
	n := 0
	for _, d := range due {
		if d.SourceID == nodeID {
			n++
		}
	}
	return n
}

// T32：Endpoint DNS 失败只影响该 Endpoint；另一 Endpoint 不被污染、不被排除。
func TestT3527_T32_EndpointDNSFailureIsolatedToEndpoint(t *testing.T) {
	st := openT384049Store(t)
	defer st.Close()

	id := addT384049Node(t, st, "https://t3527-t32.example", "t3527-t32")
	eps, err := st.ListEndpoints(id)
	if err != nil || len(eps) != 1 {
		t.Fatalf("初始 Endpoint: %v len=%d", err, len(eps))
	}
	a := eps[0]
	bID, err := st.AddEndpoint(id, "https://t3527-t32-b.example", "")
	if err != nil {
		t.Fatalf("AddEndpoint: %v", err)
	}

	// 只给 Endpoint A 连续写入 DNS 解析失败。
	for i := 0; i < store.HealthFails; i++ {
		if res := commit3527EndpointProbe(t, st, id, a.ID, a.Gen, false, true, "DNS 解析失败: no such host"); res != store.EndpointProbeCommitted {
			t.Fatalf("第 %d 次 DNS 失败未写入: %v", i+1, res)
		}
	}

	eps, err = st.ListEndpoints(id)
	if err != nil {
		t.Fatalf("ListEndpoints: %v", err)
	}
	fa, ok := endpoint3527ByID(eps, a.ID)
	if !ok || fa.Health != "error" {
		t.Fatalf("DNS 失败的 Endpoint 应为 error，实际 %+v", fa)
	}
	fb, ok := endpoint3527ByID(eps, bID)
	if !ok || fb.Health != "unknown" {
		t.Fatalf("未探测的 Endpoint 应保持 unknown，实际 %+v", fb)
	}
	if fb.ErrorText != "" || fb.Fails != 0 {
		t.Fatalf("DNS 失败串到另一 Endpoint: error=%q fails=%d", fb.ErrorText, fb.Fails)
	}

	usable, err := st.NodeEndpoints(id)
	if err != nil {
		t.Fatalf("NodeEndpoints: %v", err)
	}
	ids := endpointIDsT384049(usable)
	if contains3527(ids, a.ID) {
		t.Fatalf("DNS 失败的 Endpoint %d 仍可调度", a.ID)
	}
	if !contains3527(ids, bID) {
		t.Fatalf("未失败的 Endpoint %d 被错误排除", bID)
	}
	// 一失败一未知不得被伪造成全部可用。
	agg, err := st.NodeAggregate(id)
	if err != nil || agg == "available" {
		t.Fatalf("NodeAggregate = %q, %v，不得为 available", agg, err)
	}
}

// T35：Unknown 不得被伪造成 Supported。
func TestT3527_T35_UnknownNotForgedAsSupported(t *testing.T) {
	t.Run("unknown_cap_maps_to_unknown_status", func(t *testing.T) {
		last, eff := store.VerdictForCap(store.RegistryCapUnknown)
		if last != store.HostVerdictInconclusive || eff != store.HostStatusUnknown {
			t.Fatalf("VerdictForCap(Unknown) = (%q,%q)，期望 (%q,%q)",
				last, eff, store.HostVerdictInconclusive, store.HostStatusUnknown)
		}
		if eff == store.HostStatusSupported {
			t.Fatal("Unknown 能力不得映射为 Supported")
		}
		if got := store.CapForStatusForTest(store.HostStatusUnknown); got != store.RegistryCapUnknown {
			t.Fatalf("CapForStatus(Unknown) = %d，期望 %d", got, store.RegistryCapUnknown)
		}
	})

	t.Run("no_probe_stays_unknown_at_node_and_endpoint", func(t *testing.T) {
		st := openT384049Store(t)
		defer st.Close()
		id := addT384049Node(t, st, "https://t3527-t35.example", "t3527-t35")
		agg, err := st.NodeAggregate(id)
		if err != nil || agg != "unknown" {
			t.Fatalf("无探测时 NodeAggregate = %q, %v，期望 unknown", agg, err)
		}
		eps, err := st.ListEndpoints(id)
		if err != nil || len(eps) != 1 || eps[0].Health != "unknown" {
			t.Fatalf("无探测时 Endpoint 健康 = %+v, %v，期望 unknown", eps, err)
		}
	})
}

// T37：人工禁用不会被 Endpoint 探测自动恢复。
func TestT3527_T37_ManualDisableNotOverriddenByEndpointProbe(t *testing.T) {
	st := openT384049Store(t)
	defer st.Close()

	id := addT384049Node(t, st, "https://t3527-t37.example", "t3527-t37")
	eps, err := st.ListEndpoints(id)
	if err != nil || len(eps) != 1 {
		t.Fatalf("初始 Endpoint: %v len=%d", err, len(eps))
	}
	a := eps[0]
	bID, err := st.AddEndpoint(id, "https://t3527-t37-b.example", "")
	if err != nil {
		t.Fatalf("AddEndpoint: %v", err)
	}

	if err := st.SetEndpointEnabled(a.ID, false); err != nil {
		t.Fatalf("SetEndpointEnabled(false): %v", err)
	}
	eps, err = st.ListEndpoints(id)
	if err != nil {
		t.Fatalf("ListEndpoints: %v", err)
	}
	a2, ok := endpoint3527ByID(eps, a.ID)
	if !ok || a2.Enabled || a2.Health != "disabled" {
		t.Fatalf("人工禁用后状态 = %+v", a2)
	}
	if a2.Gen <= a.Gen {
		t.Fatalf("禁用应 bump gen：%d -> %d", a.Gen, a2.Gen)
	}

	// 即使写入一次「成功」探测，也不能把人工禁用覆盖回来。
	// 禁用检查先于 gen 检查，旧 gen 与新 gen 都必须是 Unavailable。
	if res := commit3527EndpointProbe(t, st, id, a.ID, a.Gen, true, true, ""); res != store.EndpointProbeUnavailable {
		t.Fatalf("旧 gen 探测被接受: %v", res)
	}
	if res := commit3527EndpointProbe(t, st, id, a.ID, a2.Gen, true, true, ""); res != store.EndpointProbeUnavailable {
		t.Fatalf("人工禁用后成功探测被接受: %v", res)
	}

	eps, err = st.ListEndpoints(id)
	if err != nil {
		t.Fatalf("ListEndpoints(后): %v", err)
	}
	a3, _ := endpoint3527ByID(eps, a.ID)
	if a3.Enabled || a3.Health != "disabled" {
		t.Fatalf("成功探测覆盖了人工禁用: %+v", a3)
	}
	usable, err := st.NodeEndpoints(id)
	if err != nil {
		t.Fatalf("NodeEndpoints: %v", err)
	}
	ids := endpointIDsT384049(usable)
	if contains3527(ids, a.ID) || !contains3527(ids, bID) {
		t.Fatalf("人工禁用 Endpoint 不应可调度，另一 Endpoint 应保留: %v", ids)
	}
	// 人工禁用优先于人工首选：不可把禁用项重新设为 preferred。
	if err := st.SetEndpointPreferred(a.ID, true); !errors.Is(err, store.ErrEndpointNotFound) {
		t.Fatalf("禁用 Endpoint 设首选应失败，实际 %v", err)
	}
}

// T39：同 Node 同 Endpoint 不产生重复任务 / 重复 job key。
func TestT3527_T39_SameNodeSameEndpointNoDuplicateTaskOrJobKey(t *testing.T) {
	t.Run("job_key_per_endpoint_and_claim_single_flight", func(t *testing.T) {
		j := HostProbeJob{SourceID: 7, Host: "mirror.example", EndpointID: 11}
		key := jobKey(j)
		if key != jobKey(j) {
			t.Fatal("同一 (node,endpoint) 的 jobKey 必须稳定")
		}
		otherEP := j
		otherEP.EndpointID = 12
		if key == jobKey(otherEP) {
			t.Fatalf("同 Node 不同 Endpoint 的 jobKey 必须不同: %q", key)
		}
		hostLevel := j
		hostLevel.EndpointID = 0
		if key == jobKey(hostLevel) {
			t.Fatal("Endpoint 作业与 Host 作业的 key 必须可区分")
		}

		r := &HostProbeRunner{state: map[string]*probeState{}}
		if !r.claim(key) {
			t.Fatal("首次 claim 应成功")
		}
		if r.claim(key) {
			t.Fatal("同一 key 的第二次 claim 必须被拒（不产生重复任务）")
		}
		r.release(key)
		if !r.claim(key) {
			t.Fatal("release 后应能再次 claim")
		}
	})

	t.Run("slot_single_flight_merges_rerun", func(t *testing.T) {
		e := New(nil)
		sl := e.slots.get(39)
		gen, attempt, started := sl.tryStartTicket(3)
		if !started || attempt != 1 {
			t.Fatalf("首次 tryStartTicket: gen=%d attempt=%d started=%v", gen, attempt, started)
		}
		gen2, attempt2, started2 := sl.tryStartTicket(3)
		if started2 || gen2 != 0 || attempt2 != 0 {
			t.Fatalf("同 Node 同 Endpoint 不应启动第二个任务: gen=%d attempt=%d started=%v", gen2, attempt2, started2)
		}
		if sl.attempt != 1 {
			t.Fatalf("重复启动不应推进 attempt，实际 %d", sl.attempt)
		}
		sl.mu.Lock()
		rerun, tier := sl.rerun, sl.rerunTier
		sl.mu.Unlock()
		if !rerun || tier != 3 {
			t.Fatalf("重复请求应合并为一次 tier3 rerun: rerun=%v tier=%d", rerun, tier)
		}
		rr, rt, ok := sl.finishWithTicket(gen, attempt)
		if !ok || !rr || rt != 3 {
			t.Fatalf("收尾应消费合并的 rerun: rr=%v rt=%d ok=%v", rr, rt, ok)
		}
		_, attempt3, started3 := sl.tryStartTicket(3)
		if !started3 || attempt3 != 2 {
			t.Fatalf("收尾后新任务 attempt 应为 2: attempt=%d started=%v", attempt3, started3)
		}
	})
}

// T52：Node 管理操作与 Round 的排序——事务成功才失效 slot gen 与 Round，
// 事务未变更/失败时不得产生任何运行期副作用。
func TestT3527_T52_NodeManagementOrdersWithRound(t *testing.T) {
	t.Run("committed_change_invalidates_slot_and_round", func(t *testing.T) {
		st := openT384049Store(t)
		defer st.Close()
		id := addT384049Node(t, st, "https://t3527-t52.example", "t3527-t52")
		eps, _ := st.ListEndpoints(id)

		e := New(st)
		rd := &round{id: 52, candidates: []int64{id}, members: map[int64]roundMember{}, valid: true}
		e.activeRound = rd
		tk, gen, attempt := register3527Member(t, e, rd, id, eps[0].Origin, eps[0].ID, eps[0].Gen)
		sl := e.slotForSource(id)

		newName := "t3527-t52-renamed"
		if err := e.UpdateSource(id, nil, &newName, nil, nil); err != nil {
			t.Fatalf("UpdateSource: %v", err)
		}
		src, err := st.GetSource(id)
		if err != nil || src.Name != newName {
			t.Fatalf("管理变更未落库: %+v, %v", src, err)
		}
		if sl.gen <= gen {
			t.Fatalf("COMMIT 成功后 slot gen 必须递增: %d -> %d", gen, sl.gen)
		}
		if rd.isValid() {
			t.Fatal("COMMIT 成功后活动 Round 必须失效")
		}
		fnCalls := int32(0)
		acc, com, err := sl.commitIfRoundValid(gen, attempt, tk, func() error {
			atomic.AddInt32(&fnCalls, 1)
			return nil
		})
		if acc || com || err != nil || atomic.LoadInt32(&fnCalls) != 0 {
			t.Fatalf("管理变更后旧票据仍被准入: acc=%v com=%v err=%v calls=%d", acc, com, err, fnCalls)
		}
	})

	t.Run("unchanged_transaction_keeps_slot_and_round", func(t *testing.T) {
		st := openT384049Store(t)
		defer st.Close()
		id := addT384049Node(t, st, "https://t3527-t52b.example", "t3527-t52b")
		eps, _ := st.ListEndpoints(id)

		e := New(st)
		rd := &round{id: 53, candidates: []int64{id}, members: map[int64]roundMember{}, valid: true}
		e.activeRound = rd
		_, gen, _ := register3527Member(t, e, rd, id, eps[0].Origin, eps[0].ID, eps[0].Gen)
		sl := e.slotForSource(id)

		changed, err := e.coordinateSource(id, true, false, false, func() (bool, error) {
			return false, nil // 模拟事务未产生变更
		})
		if err != nil || changed {
			t.Fatalf("coordinateSource: changed=%v err=%v", changed, err)
		}
		if sl.gen != gen {
			t.Fatalf("未变更不得推进 gen: %d -> %d", gen, sl.gen)
		}
		if !rd.isValid() {
			t.Fatal("未变更不得使 Round 失效")
		}
	})
}

// T53：Endpoint 管理操作与 Round seal/invalidate 的排序。
func TestT3527_T53_EndpointManagementOrdersWithRoundSealAndInvalidate(t *testing.T) {
	t.Run("seal_blocks_register_but_not_valid_commit", func(t *testing.T) {
		st := openT384049Store(t)
		defer st.Close()
		id := addT384049Node(t, st, "https://t3527-t53.example", "t3527-t53")
		eps, _ := st.ListEndpoints(id)
		e := New(st)
		rd := &round{id: 531, candidates: []int64{id}, members: map[int64]roundMember{}, valid: true}
		e.activeRound = rd
		tk, gen, attempt := register3527Member(t, e, rd, id, eps[0].Origin, eps[0].ID, eps[0].Gen)
		sl := e.slotForSource(id)

		e.roundSeal(rd)
		sl.mu.Lock()
		tk2 := roundTicket{}
		ok2 := e.roundRegister(rd, &tk2, id, "https://other.example", gen, 0, 0)
		sl.mu.Unlock()
		if ok2 || tk2.isBound() {
			t.Fatal("seal 后任何注册都必须被拒绝")
		}
		if len(rd.members) != 1 {
			t.Fatalf("seal 后 members 不得改变，实际 %d", len(rd.members))
		}

		calls := int32(0)
		acc, com, err := sl.commitIfRoundValid(gen, attempt, tk, func() error {
			atomic.AddInt32(&calls, 1)
			return nil
		})
		if !acc || !com || err != nil || atomic.LoadInt32(&calls) != 1 {
			t.Fatalf("seal 后合法票据仍应能提交: acc=%v com=%v err=%v calls=%d", acc, com, err, calls)
		}
	})

	t.Run("endpoint_disable_rejects_old_ticket", func(t *testing.T) {
		st := openT384049Store(t)
		defer st.Close()
		id := addT384049Node(t, st, "https://t3527-t53b.example", "t3527-t53b")
		eps, _ := st.ListEndpoints(id)
		src, _ := st.GetSource(id)

		e := New(st)
		rd := &round{id: 532, candidates: []int64{id}, members: map[int64]roundMember{}, valid: true}
		e.activeRound = rd
		tk, _, _ := register3527Member(t, e, rd, id, eps[0].Origin, eps[0].ID, eps[0].Gen)

		if err := st.SetEndpointEnabled(eps[0].ID, false); err != nil {
			t.Fatalf("SetEndpointEnabled: %v", err)
		}
		err := e.commitWithToken(*src, probeOutcome{}, probeRunToken{sourceID: id, round: tk})
		if err == nil || !strings.Contains(err.Error(), "已失效") {
			t.Fatalf("Endpoint 管理变更后旧票据必须被拒，得到 err=%v", err)
		}
	})

	t.Run("round_invalidate_rejects_commit", func(t *testing.T) {
		st := openT384049Store(t)
		defer st.Close()
		id := addT384049Node(t, st, "https://t3527-t53c.example", "t3527-t53c")
		eps, _ := st.ListEndpoints(id)
		e := New(st)
		rd := &round{id: 533, candidates: []int64{id}, members: map[int64]roundMember{}, valid: true}
		e.activeRound = rd
		tk, gen, attempt := register3527Member(t, e, rd, id, eps[0].Origin, eps[0].ID, eps[0].Gen)
		sl := e.slotForSource(id)

		rd.invalidate()
		calls := int32(0)
		acc, com, err := sl.commitIfRoundValid(gen, attempt, tk, func() error {
			atomic.AddInt32(&calls, 1)
			return nil
		})
		if acc || com || err != nil || atomic.LoadInt32(&calls) != 0 {
			t.Fatalf("Round 失效后不得提交: acc=%v com=%v err=%v calls=%d", acc, com, err, calls)
		}
	})
}

// T58：完整并发矩阵的逻辑不变量（slot 单飞、Round 单成员、一次性提交、
// 管理失效、job claim 互斥）。
//
// TO_VERIFY T58-RACE-RUN：race detector 的实际执行是 CI 命令（go test -race）；
// 本测试在无 race 标志下也断言全部逻辑不变量，但数据竞争检测需由 race 运行完成。
func TestT3527_T58_FullConcurrencyMatrix(t *testing.T) {
	const (
		starters   = 48
		registrars = 8
		committers = 16
		invalidors = 8
		claimers   = 16
	)
	e := New(nil)
	id := int64(9058)
	sl := e.slots.get(id)

	// ① 并发 tryStart：每 Node 至多一个任务实例。
	var startedN int32
	winner := make(chan struct {
		gen, attempt uint64
	}, 1)
	var wg sync.WaitGroup
	for i := 0; i < starters; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			g, a, started := sl.tryStartTicket(3)
			if started {
				atomic.AddInt32(&startedN, 1)
				select {
				case winner <- struct{ gen, attempt uint64 }{g, a}:
				default:
				}
			}
		}()
	}
	wg.Wait()
	if got := atomic.LoadInt32(&startedN); got != 1 {
		t.Fatalf("并发启动成功了 %d 个任务，期望恰好 1 个", got)
	}
	if sl.attempt != 1 {
		t.Fatalf("并发启动后 attempt = %d，期望 1", sl.attempt)
	}
	w := <-winner

	// ② 并发 roundRegister：同 Node 只允许一个共识成员。
	rd := &round{id: 58, candidates: []int64{id}, members: map[int64]roundMember{}, valid: true}
	e.activeRound = rd
	var registeredN int32
	winnerTK := make(chan roundTicket, 1)
	for i := 0; i < registrars; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sl.mu.Lock()
			tk := roundTicket{}
			if e.roundRegister(rd, &tk, id, "https://t58.example", w.gen, 1, 1) {
				atomic.AddInt32(&registeredN, 1)
				select {
				case winnerTK <- tk:
				default:
				}
			}
			sl.mu.Unlock()
		}()
	}
	wg.Wait()
	if got := atomic.LoadInt32(&registeredN); got != 1 {
		t.Fatalf("并发注册成功了 %d 个成员，期望 1 个", got)
	}
	tk := <-winnerTK
	if len(rd.members) != 1 {
		t.Fatalf("members = %d，期望 1", len(rd.members))
	}

	// ③ 并发 commitIfRoundValid：同一成员票据只允许成功提交一次。
	var committedN, fnCalls int32
	for i := 0; i < committers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			acc, com, err := sl.commitIfRoundValid(w.gen, w.attempt, tk, func() error {
				atomic.AddInt32(&fnCalls, 1)
				return nil
			})
			if err == nil && acc && com {
				atomic.AddInt32(&committedN, 1)
			}
		}()
	}
	wg.Wait()
	if got := atomic.LoadInt32(&committedN); got != 1 {
		t.Fatalf("并发提交成功 %d 次，期望 1 次", got)
	}
	if got := atomic.LoadInt32(&fnCalls); got != 1 {
		t.Fatalf("写入回调执行 %d 次，期望 1 次", got)
	}

	// ④ 并发管理失效：每次 invalidate 原子推进 gen。
	genBefore := sl.gen
	for i := 0; i < invalidors; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sl.invalidate()
		}()
	}
	wg.Wait()
	if got := sl.gen; got != genBefore+invalidors {
		t.Fatalf("并发失效后 gen = %d，期望 %d", got, genBefore+invalidors)
	}

	// ⑤ 并发 job claim：同一 (node,endpoint) 只允许一个在途探测。
	r := &HostProbeRunner{state: map[string]*probeState{}}
	key := jobKey(HostProbeJob{SourceID: id, Host: "t58.example", EndpointID: 58})
	var claimedN int32
	for i := 0; i < claimers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if r.claim(key) {
				atomic.AddInt32(&claimedN, 1)
			}
		}()
	}
	wg.Wait()
	if got := atomic.LoadInt32(&claimedN); got != 1 {
		t.Fatalf("并发 claim 成功 %d 次，期望 1 次", got)
	}
}

// T94：并发模型证明。当前实现冻结为 M1（Node 级单飞 + Endpoint 顺序探测），
// 这里证明其最大并发、取消、generation、attempt 四项断言。
//
// TO_VERIFY T94-M2/M3：M2（Endpoint 级独立 slot）与 M3（有限并发竞争）是 G1
// 设计候选，生产代码未实现 EndpointSlot/提交权维度；无法在不改生产代码的前提
// 下用测试证明它们的最大并发/取消/gen/attempt，须待 G1 冻结后补测。
func TestT3527_T94_ConcurrencyModelM1NodeSingleFlightProof(t *testing.T) {
	e := New(nil)
	id := int64(7094)
	sl := e.slots.get(id)

	// 最大并发：同一 Node 第二个 tryStart 不启动，只合并 rerun。
	gen1, attempt1, started := sl.tryStartTicket(3)
	if !started || attempt1 != 1 {
		t.Fatalf("首次启动: gen=%d attempt=%d started=%v", gen1, attempt1, started)
	}
	if _, _, second := sl.tryStartTicket(3); second {
		t.Fatal("M1 要求每 Node 最大并发为 1，第二个任务不应启动")
	}

	// 取消：invalidate 必须调用已登记的网络取消函数。
	var canceled int32
	if !sl.setCancelWithTicket(gen1, attempt1, func() { atomic.StoreInt32(&canceled, 1) }) {
		t.Fatal("合法票据应能登记取消函数")
	}
	sl.invalidate()
	if atomic.LoadInt32(&canceled) != 1 {
		t.Fatal("invalidate 必须取消在途网络阶段")
	}
	if sl.gen != gen1+1 {
		t.Fatalf("invalidate 应推进 gen: %d -> %d", gen1, sl.gen)
	}
	if sl.inflight {
		t.Fatal("invalidate 后旧任务所有权必须解除")
	}

	// generation + attempt：新任务使用新 gen、attempt 递增；旧 finish 不得清新 inflight。
	gen2, attempt2, started := sl.tryStartTicket(3)
	if !started || gen2 != gen1+1 || attempt2 != 2 {
		t.Fatalf("新任务 gen/attempt 错误: gen=%d attempt=%d started=%v", gen2, attempt2, started)
	}
	if _, _, ok := sl.finishWithTicket(gen1, attempt1); ok {
		t.Fatal("旧票据 finish 不得成功")
	}
	sl.mu.Lock()
	stillInflight := sl.inflight
	sl.mu.Unlock()
	if !stillInflight {
		t.Fatal("旧任务 finish 清除了新任务的 inflight")
	}
	if _, _, ok := sl.finishWithTicket(gen2, attempt2); !ok {
		t.Fatal("新票据 finish 应成功")
	}
}

// T99：提交权语义——先通过共识得到已验证 digest，Round 成员票据一次性提交；
// 未通过校验的票不产生权威，迟到/失效票据不得抢先占位。
//
// TO_VERIFY T99-DIGEST-DEPTH：T99 按探测类型冻结校验对象/深度；完整端到端的
// Digest/协议/认证校验需 Runner.Run 注入真实 probe 并配合 G1 冻结的任务类型。
// 本测试覆盖共识门槛与提交的一次性/失效守卫，不声称所有探测都做 Blob 全量 Digest。
func TestT3527_T99_CommitAuthorityRequiresVerifiedDigestAndOneShot(t *testing.T) {
	digestOf := func(v vote) string { return v.res.Digest }

	t.Run("unverified_early_result_cannot_form_authority", func(t *testing.T) {
		agree := []vote{
			{kind: "docker", res: probe.Result{OK: true, Digest: "sha256:good", DigestOK: 1}},
			{kind: "docker", res: probe.Result{OK: true, Digest: "sha256:good", DigestOK: 1}},
		}
		if got := consensus(agree, digestOf); got != "sha256:good" {
			t.Fatalf("两票一致应产生权威 digest，实际 %q", got)
		}
		// 较早返回但未通过 digest 校验（空 digest）不得凑权威。
		early := []vote{
			{kind: "docker", res: probe.Result{OK: false, Digest: "", DigestOK: 0}},
			{kind: "docker", res: probe.Result{OK: true, Digest: "sha256:good", DigestOK: 1}},
		}
		if got := consensus(early, digestOf); got != "" {
			t.Fatalf("未验证票不得产生权威 digest，实际 %q", got)
		}
		// 协议/内容不匹配（不同 digest）同样不产生权威。
		split := []vote{
			{kind: "docker", res: probe.Result{Digest: "sha256:good"}},
			{kind: "docker", res: probe.Result{Digest: "sha256:other"}},
		}
		if got := consensus(split, digestOf); got != "" {
			t.Fatalf("digest 不一致不得产生权威，实际 %q", got)
		}
	})

	t.Run("one_shot_commit_and_stale_round_reject", func(t *testing.T) {
		st := openT384049Store(t)
		defer st.Close()
		id := addT384049Node(t, st, "https://t3527-t99.example", "t3527-t99")
		eps, _ := st.ListEndpoints(id)
		e := New(st)
		rd := &round{id: 99, candidates: []int64{id}, members: map[int64]roundMember{}, valid: true}
		e.activeRound = rd
		tk, gen, attempt := register3527Member(t, e, rd, id, eps[0].Origin, eps[0].ID, eps[0].Gen)
		sl := e.slotForSource(id)

		calls := int32(0)
		fn := func() error { atomic.AddInt32(&calls, 1); return nil }
		acc, com, err := sl.commitIfRoundValid(gen, attempt, tk, fn)
		if !acc || !com || err != nil {
			t.Fatalf("合法票据首次提交应成功: acc=%v com=%v err=%v", acc, com, err)
		}
		acc, com, err = sl.commitIfRoundValid(gen, attempt, tk, fn)
		if acc || com || err != nil || atomic.LoadInt32(&calls) != 1 {
			t.Fatalf("同一成员不得二次提交: acc=%v com=%v err=%v calls=%d", acc, com, err, calls)
		}

		rd.invalidate()
		acc, com, err = sl.commitIfRoundValid(gen, attempt, tk, fn)
		if acc || com || err != nil || atomic.LoadInt32(&calls) != 1 {
			t.Fatalf("Round 失效后迟到提交应被拒: acc=%v com=%v err=%v calls=%d", acc, com, err, calls)
		}
	})
}

// T113：地址修改身份规则——新建 Endpoint + 退役旧 Endpoint，ID 不复用；
// 旧票据因 gen/启用状态变化被拒；规范化 Origin 重复检测生效。
func TestT3527_T113_AddressChangeCreatesNewEndpointNotReuse(t *testing.T) {
	st := openT384049Store(t)
	defer st.Close()

	id := addT384049Node(t, st, "https://t3527-t113.example", "t3527-t113")
	eps, err := st.ListEndpoints(id)
	if err != nil || len(eps) != 1 {
		t.Fatalf("初始 Endpoint: %v len=%d", err, len(eps))
	}
	old := eps[0]

	res, err := st.ReplaceEndpoint(id, "https://changed.example:8443")
	if err != nil {
		t.Fatalf("ReplaceEndpoint: %v", err)
	}
	if !res.Changed || !res.PersistedPending {
		t.Fatalf("地址变更结果 = %+v", res)
	}

	eps, err = st.ListEndpoints(id)
	if err != nil || len(eps) != 2 {
		t.Fatalf("改址后应保留旧行并新建一行: %v len=%d", err, len(eps))
	}
	oldAfter, ok := endpoint3527ByID(eps, old.ID)
	if !ok {
		t.Fatal("旧 Endpoint 审计行应保留")
	}
	var fresh store.Endpoint
	for _, ep := range eps {
		if ep.ID != old.ID {
			fresh = ep
			break
		}
	}
	if fresh.ID == 0 || fresh.ID == old.ID {
		t.Fatal("地址变更必须新建 Endpoint（ID 不复用）")
	}
	if oldAfter.Enabled || !strings.Contains(oldAfter.Origin, "#retired-") || oldAfter.Gen <= old.Gen {
		t.Fatalf("旧 Endpoint 应退役并 bump gen: %+v", oldAfter)
	}
	if !fresh.Enabled || fresh.Origin != "https://changed.example:8443" || fresh.Gen != 1 {
		t.Fatalf("新 Endpoint 状态错误: %+v", fresh)
	}

	eid, egen, err := st.EndpointIdentity(id, fresh.Origin)
	if err != nil || eid != fresh.ID || egen != fresh.Gen {
		t.Fatalf("EndpointIdentity = (%d,%d,%v)，期望 (%d,%d)", eid, egen, err, fresh.ID, fresh.Gen)
	}
	if ok, _ := st.EndpointCurrent(old.ID, old.Gen); ok {
		t.Fatal("旧 Endpoint 旧 gen 不应仍为 current")
	}
	if ok, _ := st.EndpointCurrent(fresh.ID, fresh.Gen); !ok {
		t.Fatal("新 Endpoint 应为 current")
	}
	// 旧票据写回必须被拒。
	if r := commit3527EndpointProbe(t, st, id, old.ID, old.Gen, true, true, ""); r == store.EndpointProbeCommitted {
		t.Fatal("改址后旧 Endpoint 票据仍被接受")
	}
	// 重复检测按规范化 Origin：大小写/尾点/尾斜杠/默认端口不得造出第二个 Endpoint。
	if _, err := st.AddEndpoint(id, "https://CHANGED.example.:8443/", ""); !errors.Is(err, store.ErrEndpointDuplicate) {
		t.Fatalf("规范化 Origin 重复应被拒，实际 %v", err)
	}
}

// T114：HTTPS 双 IP / SNI / 逐 Endpoint 端口——两个 IP 各自独立 Endpoint，
// 端口可不同，SNI 是传输配置不进入 Origin。
//
// TO_VERIFY T114-TLS-HANDSHAKE：证书按 IP SAN 验证且 SNI 不放宽校验属于
// internal/probe 的 TLS 拨号路径；在 runner 包内无法不改生产代码地驱动真实
// 握手。本测试锁定 Endpoint 身份层（双 IP、独立端口、SNI 分离、去重）与
// 探测基址保留端口，握手层由 probe 包测试覆盖。
func TestT3527_T114_HTTPSDualIP_SNI_PerEndpointPort(t *testing.T) {
	st := openT384049Store(t)
	defer st.Close()

	id := addT384049Node(t, st, "https://t3527-t114.example", "t3527-t114")
	ipv4ID, err := st.AddEndpoint(id, "https://203.0.113.10:5000", "")
	if err != nil {
		t.Fatalf("AddEndpoint(ipv4): %v", err)
	}
	ipv6ID, err := st.AddEndpoint(id, "https://[2001:db8::10]:5001", "registry.example")
	if err != nil {
		t.Fatalf("AddEndpoint(ipv6): %v", err)
	}

	v4, err := st.GetEndpoint(ipv4ID)
	if err != nil {
		t.Fatalf("GetEndpoint(ipv4): %v", err)
	}
	if v4.Scheme != "https" || v4.AddressKind != "ipv4" || v4.CanonicalHost != "203.0.113.10" ||
		v4.EffectivePort != 5000 || v4.Origin != "https://203.0.113.10:5000" || v4.TLSServerName != "" {
		t.Fatalf("IPv4 Endpoint 身份错误: %+v", v4)
	}
	v6, err := st.GetEndpoint(ipv6ID)
	if err != nil {
		t.Fatalf("GetEndpoint(ipv6): %v", err)
	}
	if v6.Scheme != "https" || v6.AddressKind != "ipv6" || v6.CanonicalHost != "2001:db8::10" ||
		v6.EffectivePort != 5001 || v6.Origin != "https://[2001:db8::10]:5001" {
		t.Fatalf("IPv6 Endpoint 身份错误: %+v", v6)
	}
	// SNI 只作为传输配置保存，不得混入 Origin（不得因此放宽/改变身份）。
	if v6.TLSServerName != "registry.example" || strings.Contains(v6.Origin, "registry.example") {
		t.Fatalf("SNI 不得改变 Origin: origin=%q sni=%q", v6.Origin, v6.TLSServerName)
	}
	if v4.EffectivePort == v6.EffectivePort {
		t.Fatal("双 IP Endpoint 必须允许逐 Endpoint 不同端口")
	}
	if v4.ID == v6.ID {
		t.Fatal("双 IP 必须是两个独立 Endpoint")
	}

	// IPv4-mapped IPv6 视为同一 IPv4 Endpoint，不得创建第二个。
	_, _, _, _, origin, err := store.NormalizeEndpoint("https://[::ffff:203.0.113.10]:5000")
	if err != nil || origin != v4.Origin {
		t.Fatalf("IPv4-mapped IPv6 规范化 = %q, %v，期望 %q", origin, err, v4.Origin)
	}
	if _, err := st.AddEndpoint(id, "https://[::ffff:203.0.113.10]:5000", ""); !errors.Is(err, store.ErrEndpointDuplicate) {
		t.Fatalf("等价 IP 形式不得建重复 Endpoint，实际 %v", err)
	}

	// 探测基址与 job key 都保留逐 Endpoint 端口/身份。
	if got := endpointProbeBaseURL(store.DueEndpointProbe{Origin: v6.Origin}); got != v6.Origin {
		t.Fatalf("探测基址丢失显式端口: %q，期望 %q", got, v6.Origin)
	}
	k4 := jobKey(HostProbeJob{SourceID: id, Host: v4.CanonicalHost, EndpointID: v4.ID})
	k6 := jobKey(HostProbeJob{SourceID: id, Host: v6.CanonicalHost, EndpointID: v6.ID})
	if k4 == k6 {
		t.Fatal("双 IP Endpoint 不得共用同一 job key")
	}
}
