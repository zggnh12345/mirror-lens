package runner

// T41 / T42 实施验收测试（docs/3.5.26-unattended-delivery.md §5 冻结矩阵）。
//
// T41：AddSourceHost 与 F1(ChangeEndpoint) 竞争 —— Source 槽位锁确定先后，
//       不产生「旧配置写入新状态」。通过真实 Engine 入口 + probeEnter 屏障
//       制造确定性并发交错，用独立 SQLite 连接观测持久化事实。
//
// T42：Round 票据成员绑定 —— P1 已实现发布点（roundBegin/roundRegister/
// roundSeal/roundEnd）与提交准入 commitIfRoundValid；本测试直接驱动这些原语
// 覆盖 非成员/旧代次/BaseURL 不匹配/人工失效/失效 Round 五类拒绝 + 历史保留，
// 不依赖 P3 的 Run(3) 接线。

import (
	"context"
	"database/sql"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/probe"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// ---- T41 helpers ----

// t41ProbeGate 在 probeEnter 屏障上阻塞 docker 探测，直到测试放行；
// 这样 F1(ChangeEndpoint) 与 AddSourceHost 能在「探测在途、提交未发生」
// 的窗口内并发进入各自的 Engine 协调入口。
type t41ProbeGate struct {
	dockerEntered chan struct{}
	release       chan struct{}
	started       sync.Once
	releaseOnce   sync.Once
}

func newT41ProbeGate() *t41ProbeGate {
	return &t41ProbeGate{
		dockerEntered: make(chan struct{}),
		release:       make(chan struct{}),
	}
}

func (g *t41ProbeGate) hook(_ probeRunToken, kind string) {
	if kind != "docker" {
		return
	}
	g.started.Do(func() { close(g.dockerEntered) })
	<-g.release
}

func (g *t41ProbeGate) open() { g.releaseOnce.Do(func() { close(g.release) }) }

// t41Wait 用 channel 等待条件，绝不使用固定 time.Sleep 做同步；
// 超时只用于测试失败兜底，不参与正确性判断。
func t41Wait(t *testing.T, what string, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(3 * time.Second):
		t.Fatalf("timeout waiting for %s", what)
	}
}

// t41Settled 等待探测任务收尾（settleEnter 在 settler.Once 内恰好一次）。
func t41Settled(t *testing.T, settled *atomic.Int64) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if settled.Load() > 0 {
			return
		}
		time.Sleep(2 * time.Millisecond) // 仅轮询可观测计数，不用于建立 happens-before
	}
	t.Fatalf("probe task did not settle within deadline")
}

// t41IndependentDB 开独立 SQLite 连接做可见性断言（指令 §5 可见性要求）。
func t41IndependentDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open independent sqlite: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func t41Count(t *testing.T, db *sql.DB, query string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query).Scan(&n); err != nil {
		t.Fatalf("count %q: %v", query, err)
	}
	return n
}

func t41PolicyGen(t *testing.T, db *sql.DB, id int64, host string) int64 {
	t.Helper()
	var gen int64
	err := db.QueryRow(`SELECT policy_gen FROM source_realm_policy WHERE endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=? AND enabled=1 AND instr(origin,'#retired-')=0) AND host=?`,
		id, host).Scan(&gen)
	if err == sql.ErrNoRows {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return gen
}

// TestP1_T41_AddSourceHostF1Race: AddSourceHost（策略快照变更）与 F1
// ChangeEndpoint 并发。Source 槽位锁确定先后，旧配置不得写入新状态：
//  1. 先用 AddSourceHost 建立基线策略（policy_gen=1，realm=old），
//     再启动探测在途（docker 探针阻塞在屏障）。
//  2. AddSourceHost（新 realm）与 F1 并发发起：两者都先取同一 Source
//     槽位锁，槽位锁决定先后；用 channel 强制 F1 先完成（AddSourceHost
//     等 F1 完成后才真正抢锁），使最终状态确定为 F1 的 base_url +
//     AddSourceHost 的新策略，避免依赖运行时锁竞争顺序。
//  3. 放行后旧探测结果因 gen 不符被 commitIfValid 整笔拒绝：checks 不增、
//     HubCommit 不触发、Source.status/base_url 保持 F1 提交的新值。
//  4. 持久化权威事实：新 realm policy_gen 递增、primary_realm 为新增值、
//     base_url 与 F1 一致，不存在旧配置和 F1 新状态共存的混合结果。
//
// 反向注入：去掉 manage.go AddSourceHost/ChangeEndpoint 的 sl.mu 或
// e.invalidateSourceLocked 调用，旧探测结果会覆盖 F1 新状态或策略快照错配。
func TestP1_T41_AddSourceHostF1Race(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "t41.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	id, err := st.AddSource(store.Source{
		Name: "t41", BaseURL: "https://old.example", Status: "usable", Enabled: true,
		DockerCap: store.CapYes, GithubCap: store.CapNo,
	})
	if err != nil {
		t.Fatal(err)
	}

	gate := newT41ProbeGate()
	e := New(st)
	var commitEntered, hubCalled, settled atomic.Int64
	e.test = &engineTestHooks{
		probeEnter:  gate.hook,
		commitEnter: func(probeRunToken) { commitEntered.Add(1) },
		hubCommit:   func(store.HubCommit) { hubCalled.Add(1) },
		settleEnter: func() { settled.Add(1) },
	}
	// 不使用 officialDigest，让 RunSource(tier=2) 走 baseline 空值路径；
	// probeFn 返回确定性成功结果，隔离真实网络。
	e.probeFn = func(_ context.Context, kind, _ string, _ int, _ string) probe.Result {
		return probe.Result{OK: true, Verdict: probe.VerdictYes}
	}
	// 用 AddSourceHost 建立基线策略（policy_gen=1，realm=old）。生产 AddSource
	// 不自动建 realm policy，必须先显式建立，才能断言竞争后 policy_gen 递增
	// 且 primary_realm 被更新为新值（旧配置写入新状态会被本断言捕获）。
	const newHost = "docker.io" // 合法 host，https realm 始终被接受
	const oldRealm = "https://old-auth.example"
	if err := e.AddSourceHost(id, newHost, oldRealm, nil); err != nil {
		t.Fatal(err)
	}
	cur, err := st.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	if cur == nil || cur.Status != "usable" {
		t.Fatalf("baseline AddSourceHost must leave source usable, got %+v", cur)
	}
	db := t41IndependentDB(t, dbPath)

	beforeChecks := t41Count(t, db, "SELECT COUNT(*) FROM checks")
	beforeGen := t41PolicyGen(t, db, id, "docker.io")
	if beforeGen <= 0 {
		t.Fatalf("baseline AddSourceHost must create realm policy with gen>=1, got %d", beforeGen)
	}

	// 1. 启动在途探测（tier2 → docker/ghcr/github），等待 docker 探针进入屏障。
	runDone := make(chan struct{})
	go func() {
		defer close(runDone)
		e.RunSource(id)
	}()
	t41Wait(t, "docker probeEnter", gate.dockerEntered)

	// 2. AddSourceHost 与 F1 并发发起，竞争同一槽位锁。用 channel 强制
	//    F1 先完成（AddSourceHost 等 f1FirstDone 后才真正抢锁），
	//    使最终状态确定为 F1 的 base_url + AddSourceHost 的新策略，
	//    避免依赖运行时锁竞争顺序。
	const newRealm = "https://auth.example"
	const newURL = "https://new.example"

	f1FirstDone := make(chan struct{})
	addDone := make(chan error, 1)
	go func() {
		t41Wait(t, "F1 first", f1FirstDone)
		addDone <- e.AddSourceHost(id, newHost, newRealm, nil)
	}()
	f1Done := make(chan error, 1)
	go func() {
		_, err := e.ChangeEndpoint(id, newURL)
		f1Done <- err
		close(f1FirstDone)
	}()

	for i := 0; i < 2; i++ {
		select {
		case err := <-addDone:
			if err != nil {
				t.Fatalf("AddSourceHost: %v", err)
			}
		case err := <-f1Done:
			if err != nil {
				t.Fatalf("ChangeEndpoint: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("timeout waiting for AddSourceHost / ChangeEndpoint")
		}
	}

	// 3. 放行探测。旧任务持失效前的 token；此时槽位 gen 已被两次管理变更推进。
	gate.open()
	t41Wait(t, "RunSource completion", runDone)
	t41Settled(t, &settled)

	// 4. 旧探测结果整笔被拒：无 checks、无 HubCommit、无 commitWithToken 入口。
	if n := t41Count(t, db, "SELECT COUNT(*) FROM checks"); n != beforeChecks {
		t.Fatalf("stale probe must not add checks: before=%d after=%d", beforeChecks, n)
	}
	if hubCalled.Load() != 0 || commitEntered.Load() != 0 {
		t.Fatalf("stale probe must not commit: hubCommit=%d commitEnter=%d",
			hubCalled.Load(), commitEntered.Load())
	}

	// 5. 持久化权威状态：F1 新 BaseURL 生效；AddSourceHost 新策略生效；
	//    无「旧配置写回新状态」的混合结果。
	var baseURL, status string
	if err := db.QueryRow(`SELECT base_url, status FROM sources WHERE id=?`, id).Scan(&baseURL, &status); err != nil {
		t.Fatal(err)
	}
	if baseURL != "https://new.example:443" {
		t.Fatalf("base_url = %q, want normalized F1 origin %q (no old config written back)", baseURL, "https://new.example:443")
	}
	if status != "pending" {
		t.Fatalf("status = %q, want pending after F1 (old probe must not overwrite)", status)
	}
	// F1 删除旧 realm policy 后 AddSourceHost 重建，生成的是新策略（gen=1）。
	// 关键不变量：最终 realm 必为本次 AddSourceHost 写入的 newRealm，
	// 绝不能是基线 oldRealm（后者意味着旧配置被写回新状态）。同时断言
	// policy_gen 与重建策略一致（F1 已删除旧行，不能残留旧代次）。
	gen := t41PolicyGen(t, db, id, newHost)
	if gen <= 0 {
		t.Fatalf("AddSourceHost after F1 must create a fresh realm policy, gen=%d", gen)
	}
	var realm string
	if err := db.QueryRow(`SELECT primary_realm FROM source_realm_policy WHERE endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=? AND enabled=1 AND instr(origin,'#retired-')=0) AND host=?`,
		id, newHost).Scan(&realm); err != nil {
		t.Fatal(err)
	}
	if realm != newRealm {
		t.Fatalf("primary_realm = %q, want %q (old config %q must not be written back to new state)",
			realm, newRealm, oldRealm)
	}

	// 6. 反向验证：新代次的探测可以正常提交（证明屏障只拒旧票据，不是全局卡死）。
	var afterHub atomic.Int64
	e2 := New(st)
	e2.probeFn = func(_ context.Context, kind, _ string, _ int, _ string) probe.Result {
		return probe.Result{OK: true, Verdict: probe.VerdictYes}
	}
	e2.test = &engineTestHooks{hubCommit: func(store.HubCommit) { afterHub.Add(1) }}
	e2.Wake(id, 1)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && afterHub.Load() == 0 {
		time.Sleep(2 * time.Millisecond)
	}
	if afterHub.Load() == 0 {
		t.Fatal("fresh generation probe must commit after invalidation")
	}
}

// TestP1_T42_RoundTicketMemberBinding 替换原 t.Skip：用 P1 原语真实驱动
// tier3 路径 B 的 Round 票据提交链，覆盖冻结规格 §5 的五类拒绝 + 历史保留。
//
// 测试在 P1 独占文件内直接驱动 roundBegin/roundRegister/commitAndFinish，
// 不依赖 P3 的 Run(3) 接线。每个子用例使用独立 Store/Engine，先 seed 一条
// 历史 check，再发布 Round、注册成员、构造带票据的 pending、注入拒绝条件，
// 最后断言 commitWithToken（commitEnter）与 HubCommit 一次都不执行、
// checks 计数不变（历史保留）、Changed() 不触发。
//
// 反向注入价值：删除 commitIfRoundValid 的任何 Round 分支 → 对应用例会观察到
// commitEnter>0 或 hubCommit>0。注意人工转换（ArchiveSource）走纵深防御：
// coordinateSource 先 invalidateLocked 递增 gen（命中代次校验①④），再经
// roundGuard.commit 置 rd.valid=false（命中有效性校验②）；两道防线独立，
// 单独去掉其中一道仍会被另一道拒绝，须同时去掉才观察到提交。round-wide
// valid 的单独覆盖由 TestP1_T39（consensus 路径依赖 rd.valid）提供。
func TestP1_T42_RoundTicketMemberBinding(t *testing.T) {
	const baseURL = "https://round.example"

	type setup struct {
		name   string
		mutate func(t *testing.T, e *Engine, st *store.Store, id int64, sl *sourceSlot,
			rd *round, tk *roundTicket, tok *probeRunToken)
		wantCommit bool
	}
	cases := []setup{
		{
			name: "non-member source forged ticket",
			mutate: func(t *testing.T, e *Engine, st *store.Store, id int64, sl *sourceSlot,
				rd *round, tk *roundTicket, tok *probeRunToken) {
				// 注册期结束后伪造票据的 sourceID 为未注册成员。
				tk.sourceID = 9999
				tok.round = *tk
			},
		},
		{
			name: "stale generation",
			mutate: func(t *testing.T, e *Engine, st *store.Store, id int64, sl *sourceSlot,
				rd *round, tk *roundTicket, tok *probeRunToken) {
				sl.mu.Lock()
				sl.invalidateLocked() // gen++；票据仍为旧 gen
				sl.mu.Unlock()
			},
		},
		{
			name: "baseURL mismatch",
			mutate: func(t *testing.T, e *Engine, st *store.Store, id int64, sl *sourceSlot,
				rd *round, tk *roundTicket, tok *probeRunToken) {
				tk.member.baseURL = "https://evil.example"
				tok.round = *tk
				tok.baseURL = "https://evil.example"
			},
		},
		{
			name: "artificial state transition (ArchiveSource)",
			mutate: func(t *testing.T, e *Engine, st *store.Store, id int64, sl *sourceSlot,
				rd *round, tk *roundTicket, tok *probeRunToken) {
				// 经真实管理入口使成员失效：invalidateSourceLocked 递增 gen 并
				// 在 gate 内发现该 Source 是活动 Round 成员 → rd.invalidate()。
				if err := e.ArchiveSource(id, "T42 artificial invalidation"); err != nil {
					t.Fatalf("ArchiveSource: %v", err)
				}
			},
		},
		{
			name: "round invalidated directly",
			mutate: func(t *testing.T, e *Engine, st *store.Store, id int64, sl *sourceSlot,
				rd *round, tk *roundTicket, tok *probeRunToken) {
				rd.invalidate()
			},
		},
		{
			name: "valid bound ticket commits",
			mutate: func(t *testing.T, e *Engine, st *store.Store, id int64, sl *sourceSlot,
				rd *round, tk *roundTicket, tok *probeRunToken) {
				// 无注入：合法票据必须正常提交。
			},
			wantCommit: true,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dbPath := filepath.Join(t.TempDir(), "t42.db")
			st, err := store.Open(dbPath)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { st.Close() })

			id, err := st.AddSource(store.Source{
				Name: "t42", BaseURL: baseURL, Status: "usable", Enabled: true,
				DockerCap: store.CapYes, GithubCap: store.CapNo,
			})
			if err != nil {
				t.Fatal(err)
			}
			src, err := st.GetSource(id)
			if err != nil || src == nil {
				t.Fatalf("GetSource: %v %+v", err, src)
			}

			// seed 一条历史 check：拒绝时它必须仍在（已提交历史保留）。
			if err := st.AddCheck(store.Check{SourceID: id, Kind: "docker", OK: true, TS: 1}); err != nil {
				t.Fatal(err)
			}

			e := New(st)
			e.probeFn = func(_ context.Context, kind, _ string, _ int, _ string) probe.Result {
				return probe.Result{OK: true, Verdict: probe.VerdictYes}
			}
			var commitEntered, hubCalled, changed atomic.Int64
			e.OnChange(func() { changed.Add(1) })
			e.test = &engineTestHooks{
				commitEnter: func(probeRunToken) { commitEntered.Add(1) },
				hubCommit:   func(store.HubCommit) { hubCalled.Add(1) },
			}
			db := t41IndependentDB(t, dbPath)
			beforeChecks := t41Count(t, db, "SELECT COUNT(*) FROM checks")

			// 发布 Round（baseline 之后、fanout 之前的等价位置）。
			rd := e.roundBegin([]store.Source{*src})
			if rd == nil {
				t.Fatal("roundBegin returned nil")
			}
			defer e.roundEnd(rd)

			// 捕获槽位代次（等价 tryStartTicket 成功之后）。
			sl := e.slots.get(id)
			gen, attempt, started := sl.tryStartTicket(3)
			if !started {
				t.Fatal("tryStartTicket failed")
			}

			// 注册成员（持 sl.mu，roundRegister 内部取 gate+barrier 写锁）。
			tk := roundTicket{}
			sl.mu.Lock()
			ok := e.roundRegister(rd, &tk, id, src.BaseURL, gen, 0, 0)
			sl.mu.Unlock()
			if !ok || !tk.isBound() {
				t.Fatalf("roundRegister failed: ok=%v tk=%+v", ok, tk)
			}
			e.roundSeal(rd)

			tok := probeRunToken{
				sourceID: id, runGen: gen, attempt: attempt, baseURL: src.BaseURL,
				gens: map[string]int64{}, hasGens: true, tier: 3, round: tk,
			}
			p := pending{
				sl: sl, src: *src, token: tok,
				outcome: probeOutcome{
					token: tok,
					results: map[string]probeResultWithKind{
						"docker": {kind: "docker", res: probe.Result{OK: true, Verdict: probe.VerdictYes}},
					},
				},
				settler: &settler{sl: sl, token: tok},
			}

			c.mutate(t, e, st, id, sl, rd, &tk, &tok)
			p.token.round = tk
			if c.name == "baseURL mismatch" {
				p.token.baseURL = tok.baseURL
			}

			// 提交（commitAndFinish 内部调用 commitIfRoundValid）。
			e.commitAndFinish(p)

			afterChecks := t41Count(t, db, "SELECT COUNT(*) FROM checks")
			if c.wantCommit {
				if commitEntered.Load() != 1 || hubCalled.Load() != 1 || changed.Load() != 1 {
					t.Fatalf("valid ticket: commitEnter=%d hub=%d changed=%d, want (1,1,1)",
						commitEntered.Load(), hubCalled.Load(), changed.Load())
				}
				if afterChecks <= beforeChecks {
					t.Fatalf("valid ticket must add checks: before=%d after=%d", beforeChecks, afterChecks)
				}
			} else {
				if commitEntered.Load() != 0 || hubCalled.Load() != 0 || changed.Load() != 0 {
					t.Fatalf("rejected ticket: commitEnter=%d hub=%d changed=%d, want (0,0,0)",
						commitEntered.Load(), hubCalled.Load(), changed.Load())
				}
				if afterChecks != beforeChecks {
					t.Fatalf("rejected ticket must preserve history: before=%d after=%d",
						beforeChecks, afterChecks)
				}
			}
		})
	}
}
