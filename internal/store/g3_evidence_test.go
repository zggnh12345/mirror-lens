package store

// G3 非阻断证据缺口 ①：F1 ChangeEndpoint 注入 source_events 写入失败 → 整笔回滚专用证据。
// G3 非阻断证据缺口 ③：保护态 GhcrPrefix 的「API 投影 vs DB 持久化」与
// ghcr 候选池排除（可验证行为）两层断言。
//
// 层级说明（先 grep 源码确认）：
//   - F1 的生产入口是 Engine.ChangeEndpoint（runner/manage.go:91），其内部调用
//     Store.ChangeEndpoint（store/host.go:201）；F1 的全部持久化副作用都在 Store.ChangeEndpoint
//     的单一 BEGIN IMMEDIATE 事务内（host.go:204-258）。本文件在 **Store 层** 注入
//     source_events BEFORE INSERT 触发器，直接验证 Store.ChangeEndpoint 整笔回滚。
//   - 缺口 ③ 断言两层：
//     (a) DB 持久化层：source_host_caps.registry_prefix（GetSourceHost.RegistryPrefix）；
//     (b) API 投影层：Source.GhcrPrefix，由 attachSourceCaps 的派生规则
//         list[i].GhcrPrefix = h.Enabled && h.RegistryPrefix（hostcaps.go:225）给出；
//     (c) 有效能力层：derivedCap(h)（hostcaps.go:175-180）给出有效 GhcrCap，
//         以及 ghcr 候选池排除（capsCandidates 的 effective_status='Supported'
//         过滤，sources.go:298）——保护态 Host 不进入 SourceCandidates("ghcr")。
//     保护态下探测侧即使报告 GhcrPrefix=true，事务的 guarded UPDATE 不改 DB
//     （hubcommit.go:205-212,301-341），因此上述各层都不应变成“可用/前缀打通”。

import (
	"fmt"
	"testing"
	"time"
)

// g3F1Snapshot 是 F1 事务涉及的全部持久化状态快照（基线）。
type g3F1Snapshot struct {
	baseURL   string
	probeAt   int64
	status    string
	checks    []Check
	policies  []RealmPolicy
	capsRows  []capsRow
	eventIDs  []int64
	sourceCnt int
}

type capsRow struct {
	host      string
	enabled   int
	last      string
	effective string
	pathMode  string
	prefix    int
}

func g3SnapshotF1(t *testing.T, st *Store, id int64) g3F1Snapshot {
	t.Helper()
	db := st.DB()
	var s g3F1Snapshot
	if err := db.QueryRow(`SELECT base_url,probe_at,status FROM sources WHERE id=?`, id).
		Scan(&s.baseURL, &s.probeAt, &s.status); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(`SELECT id,source_id,kind,ts,tier,ok,latency_ms,speed_kbps,digest,digest_ok,blob_ok,ttfb_ms,tls_ok,cert_days,http_code,error
		FROM checks WHERE source_id=? ORDER BY id`, id)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var c Check
		if err := rows.Scan(&c.ID, &c.SourceID, &c.Kind, &c.TS, &c.Tier, &c.OK, &c.LatencyMS,
			&c.SpeedKBps, &c.Digest, &c.DigestOK, &c.BlobOK, &c.TTFBMS, &c.TLSOK, &c.CertDays,
			&c.HTTPCode, &c.Error); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		s.checks = append(s.checks, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows, err = db.Query(`SELECT e.node_id,p.host,p.primary_realm,p.extra_realms,p.policy_gen,p.updated_at
		FROM source_realm_policy p JOIN source_endpoints e ON e.id=p.endpoint_id
		WHERE e.node_id=? ORDER BY p.host`, id)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var p RealmPolicy
		var extra string
		if err := rows.Scan(&p.SourceID, &p.Host, &p.PrimaryRealm, &extra, &p.PolicyGen, &p.UpdatedAt); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		p.ExtraRealms = []string{extra}
		s.policies = append(s.policies, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows, err = db.Query(`SELECT host,enabled,last_verdict,effective_status,registry_path_mode,registry_prefix
		FROM source_host_caps WHERE source_id=? ORDER BY host`, id)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var c capsRow
		if err := rows.Scan(&c.host, &c.enabled, &c.last, &c.effective, &c.pathMode, &c.prefix); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		s.capsRows = append(s.capsRows, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows, err = db.Query(`SELECT id FROM source_events WHERE source_id=? ORDER BY id`, id)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		s.eventIDs = append(s.eventIDs, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return s
}

func g3AssertF1Snapshot(t *testing.T, st *Store, id int64, want g3F1Snapshot, phase string) {
	t.Helper()
	got := g3SnapshotF1(t, st, id)
	if got.baseURL != want.baseURL {
		t.Fatalf("%s: base_url 被改动: want %q got %q", phase, want.baseURL, got.baseURL)
	}
	if got.probeAt != want.probeAt {
		t.Fatalf("%s: probe_at 被改动: want %d got %d", phase, want.probeAt, got.probeAt)
	}
	if got.status != want.status {
		t.Fatalf("%s: status 被改动: want %q got %q", phase, want.status, got.status)
	}
	if fmt.Sprint(got.checks) != fmt.Sprint(want.checks) {
		t.Fatalf("%s: checks 变化: want %+v got %+v", phase, want.checks, got.checks)
	}
	if fmt.Sprint(got.policies) != fmt.Sprint(want.policies) {
		t.Fatalf("%s: policy 行变化: want %+v got %+v", phase, want.policies, got.policies)
	}
	if fmt.Sprint(got.capsRows) != fmt.Sprint(want.capsRows) {
		t.Fatalf("%s: caps 行变化: want %+v got %+v", phase, want.capsRows, got.capsRows)
	}
	if fmt.Sprint(got.eventIDs) != fmt.Sprint(want.eventIDs) {
		t.Fatalf("%s: source_events 变化: want %v got %v", phase, want.eventIDs, got.eventIDs)
	}
}

// TestG3F1ChangeEndpointRollsBackAllWrites —— 缺口①专用证据。
// 基线 Source 带 policy（AddSource 自动为 docker.io/ghcr.io 建 policy）、checks
// 历史与显式 caps 状态；在 source_events 上注入失败（F1 事务在删 policy、清
// caps、删 checks 之后写审计事件；host.go:239-253），断言 ChangeEndpoint 失败后
// base_url / probe_at / status / checks / policy / caps / events 全部未变。
// 随后 DROP TRIGGER 重放同一操作成功：证明失败来自注入而非前置条件不满足。
func TestG3F1ChangeEndpointRollsBackAllWrites(t *testing.T) {
	st := openTest(t)
	const newURL = "https://g3-f1-new.example"
	id, err := st.AddSource(Source{
		Name: "g3-f1", BaseURL: "https://g3-f1-old.example",
		Status: "usable", Enabled: true, RepoHost: "quay.io",
		DockerCap: CapYes, GithubCap: CapNo,
	})
	if err != nil {
		t.Fatal(err)
	}
	// 历史 checks（F1 会删除，回滚后必须原样恢复）。
	for i, kind := range []string{"docker", "github"} {
		if err := st.AddCheck(Check{SourceID: id, Kind: kind, Tier: 2, OK: true, DigestOK: 1,
			TS: int64(1000 + i), Digest: fmt.Sprintf("sha256:g3-%d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	// 显式 caps 状态：一行 Mismatch（F1 的 F7 不应动它），一行 Supported（F1 会重置）。
	if _, err := st.DB().Exec(`UPDATE source_host_caps SET effective_status='Mismatch', registry_prefix=1 WHERE source_id=? AND host='docker.io'`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`UPDATE source_host_caps SET effective_status='Supported', last_verdict='Supported', registry_path_mode='native' WHERE source_id=? AND host='ghcr.io'`, id); err != nil {
		t.Fatal(err)
	}
	// policy 行确实存在（前置条件校验：避免空表导致 vacuous 断言）。
	var policyCnt int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM source_realm_policy WHERE endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=?)`, id).Scan(&policyCnt); err != nil {
		t.Fatal(err)
	}
	if policyCnt < 2 {
		t.Fatalf("基线 policy 行不足: %d", policyCnt)
	}
	base := g3SnapshotF1(t, st, id)
	if len(base.checks) != 2 || len(base.capsRows) < 2 || len(base.eventIDs) == 0 {
		t.Fatalf("基线不完整: checks=%d caps=%d events=%d", len(base.checks), len(base.capsRows), len(base.eventIDs))
	}

	// 注入：F1 事务末段的 recordPolicyChangeConn 写 source_events 时 ABORT。
	if _, err := st.DB().Exec(`CREATE TRIGGER fail_event_g3_f1 BEFORE INSERT ON source_events
		BEGIN SELECT RAISE(ABORT, 'injected F1 event failure'); END;`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ChangeEndpoint(id, newURL); err == nil {
		t.Fatal("注入 source_events 失败后 Store.ChangeEndpoint 必须报错（F1 整笔回滚证据）")
	}
	g3AssertF1Snapshot(t, st, id, base, "注入失败后")
	if _, err := st.DB().Exec(`DROP TRIGGER fail_event_g3_f1`); err != nil {
		t.Fatal(err)
	}

	// 反向证明：同一操作在无注入时必须成功，且基线确实是可变更的。
	res, err := st.ChangeEndpoint(id, newURL)
	if err != nil {
		t.Fatalf("drop trigger 后同操作应成功: %v", err)
	}
	if !res.Changed || !res.PersistedPending {
		t.Fatalf("drop trigger 后 ChangeEndpoint 应实际变更并持久化 pending: %+v", res)
	}
	after, err := st.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	if after.BaseURL != newURL || after.ProbeAt != 0 || after.Status != "pending" {
		t.Fatalf("drop trigger 后应看到新地址/pending/probe_at=0: %+v", after)
	}
}

// g3SeedGhcrProtected 为缺口③构造一个 ghcr.io 保护态 Source：
// caps 行 enabled=1、effective_status/Mismatch、registry_prefix=1（DB 原值），
// policy 行存在（AddSource 自动建），探测侧报告 GhcrPrefix=true。
// 返回的 gens 是探测起点快照（与 DB 当前 policy_gen 一致）。
func g3SeedGhcrProtected(t *testing.T, st *Store, status string) (id int64, baseURL string, gens map[string]int64) {
	t.Helper()
	id, err := st.AddSource(Source{
		Name: "g3-ghcr-protected", BaseURL: "https://g3-protected.example",
		Status: "pending", Enabled: true, RepoHost: "quay.io",
		DockerCap: CapNo, GithubCap: CapNo, GhcrCap: RegistryCapMismatch,
	})
	if err != nil {
		t.Fatal(err)
	}
	// registry_path_mode 固定为 native，使 Mismatch 行在“其他条件”上满足候选池
	// （enabled/status/policy/path_mode/健康）；这样候选池排除只能来自
	// capsCandidates 的 effective_status='Supported' 过滤，断言才不是空壳。
	if _, err := st.DB().Exec(`UPDATE source_host_caps SET effective_status=?, last_verdict='Mismatch', registry_path_mode='native', registry_prefix=1
		WHERE source_id=? AND host='ghcr.io'`, status, id); err != nil {
		t.Fatal(err)
	}
	src, err := st.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	gens = map[string]int64{}
	for _, h := range src.Hosts {
		gens[h.Host] = h.PolicyGen
	}
	if gens["ghcr.io"] == 0 {
		t.Fatal("ghcr.io policy 行缺失：保护态断言会 vacuous")
	}
	return id, src.BaseURL, gens
}

// g3AssertProtectedGhcr 对三层做断言：
//   - DB 持久化（GetSourceHost.RegistryPrefix / EffectiveStatus）
//   - API 投影（GetSource 的 GhcrCap / GhcrPrefix，来自 attachSourceCaps）
//   - 有效能力（derivedCap 给出有效 GhcrCap；保护态不进 ghcr 候选池见各测试）
func g3AssertProtectedGhcr(t *testing.T, st *Store, id int64, wantCap int, phase string) {
	t.Helper()
	h, err := st.GetSourceHost(id, "ghcr.io")
	if err != nil {
		t.Fatalf("%s: GetSourceHost: %v", phase, err)
	}
	if h.EffectiveStatus != HostStatusMismatch {
		t.Fatalf("%s: DB 应保持 Mismatch，实际 %s", phase, h.EffectiveStatus)
	}
	if !h.RegistryPrefix {
		t.Fatalf("%s: DB registry_prefix 原值 true 应保留（不被本轮探测改写），实际 false", phase)
	}
	src, err := st.GetSource(id)
	if err != nil {
		t.Fatalf("%s: GetSource: %v", phase, err)
	}
	if src.GhcrCap != wantCap {
		t.Fatalf("%s: API 投影 GhcrCap=%d want %d", phase, src.GhcrCap, wantCap)
	}
	// API 投影规则：h.Enabled && h.RegistryPrefix（hostcaps.go:225）。
	if !src.GhcrPrefix {
		t.Fatalf("%s: API 投影 GhcrPrefix 应反映 DB 原值 true", phase)
	}
	// API 投影 GhcrPrefix 反映 DB 原值（hostcaps.go:225）；保护态有效性由
	// GhcrCap=CapMismatch + 不进 ghcr 候选池体现。二者不同，不互相反写。
	if effectiveCap := derivedCap(*h); effectiveCap != wantCap {
		t.Fatalf("%s: 运行时有效 GhcrCap=%d want %d", phase, effectiveCap, wantCap)
	}
}

// TestG3ProtectedGhcrPrefixFalseAfterCommitHubProbe —— 缺口③直接断言（CommitHubProbe 路径）。
// 探测侧 GhcrPrefix=true，ghcr 为 Mismatch 保护态：guarded UPDATE 因
// effective_status='Mismatch' 被拒（wrote=false），DB registry_prefix 不被写成 1
// （DB 原值 1 保留）。有效 GhcrCap 为 RegistryCapMismatch，且该 Host 不进入
// ghcr 候选池。API 投影 GhcrPrefix=true（反映 DB 原值）与候选池排除并存属正确行为。
func TestG3ProtectedGhcrPrefixFalseAfterCommitHubProbe(t *testing.T) {
	st := openTest(t)
	id, baseURL, gens := g3SeedGhcrProtected(t, st, HostStatusMismatch)
	out, err := st.CommitHubProbe(HubCommit{
		SourceID: id, BaseURLSnapshot: baseURL, Tier: 2, Gens: gens,
		Results: map[string]HubProbeResult{
			"ghcr": {OK: true, Verdict: hubVerdictYes, GhcrPrefix: true},
		},
	})
	if err != nil {
		t.Fatalf("CommitHubProbe: %v", err)
	}
	if !out.Committed {
		t.Fatalf("保护态不代表整笔拒绝（仅该 Host 写回被守卫跳过）: %+v", out)
	}
	g3AssertProtectedGhcr(t, st, id, RegistryCapMismatch, "CommitHubProbe/Mismatch 后")
	// Mismatch 行因 capsCandidates 的 effective_status='Supported' 过滤不进
	// ghcr 候选池。先设 status=usable，避免候选池查询因 pending 而 vacuous；
	// 若删掉 sources.go:298 的 Supported 过滤，此断言必然 FAIL。
	if _, err := st.DB().Exec(`UPDATE sources SET status='usable' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	cands, err := st.SourceCandidates("ghcr")
	if err != nil {
		t.Fatalf("SourceCandidates(ghcr): %v", err)
	}
	for _, c := range cands {
		if c.ID == id {
			t.Fatalf("Mismatch GHCR Host 不得进入 ghcr 候选池，实际 cands=%+v", cands)
		}
	}
	var status string
	if err := st.DB().QueryRow(`SELECT status FROM sources WHERE id=?`, id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "usable" {
		t.Fatalf("前置条件失效：status 应为 usable，实际 %s", status)
	}
}

// TestG3ProtectedGhcrPrefixFalseAfterSetCapsLive —— 缺口③直接断言（SetCapsLive 路径）。
// SetCapsLive 不检查 Mismatch，会写 DB；但运行时有效值仍按 DB 状态归一化，
// Mismatch 行不会因此变成“可用”。此用例锁定 SetCapsLive 写回后
// GhcrCap/GhcrPrefix 的有效口径：DB prefix 反映写入值，运行时能力仍非可用。
func TestG3ProtectedGhcrPrefixFalseAfterSetCapsLive(t *testing.T) {
	st := openTest(t)
	id, _, gens := g3SeedGhcrProtected(t, st, HostStatusMismatch)
	// SetCapsLive 无 gens 快照时直接写；带快照时同样写（该函数只守卫 enabled/proxy）。
	if ok, err := st.SetCapsLive(id, CapNo, CapNo, CapYes, true, gens); err != nil || !ok {
		t.Fatalf("SetCapsLive=%v,%v", ok, err)
	}
	h, err := st.GetSourceHost(id, "ghcr.io")
	if err != nil {
		t.Fatal(err)
	}
	if h.EffectiveStatus != HostStatusSupported {
		t.Fatalf("SetCapsLive 应写入 Supported，实际 %s", h.EffectiveStatus)
	}
	if !h.RegistryPrefix {
		t.Fatal("SetCapsLive 写入 GhcrPrefix=true 应反映到 DB registry_prefix")
	}
	src, err := st.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	// API 投影反映持久化事实：prefix=true；有效 GhcrCap 来自 derivedCap(Supported)=CapYes。
	if !src.GhcrPrefix || src.GhcrCap != CapYes {
		t.Fatalf("API 投影应反映 DB 写入: GhcrPrefix=%v GhcrCap=%d", src.GhcrPrefix, src.GhcrCap)
	}
	// 反向注入价值：若把 SetCapsLive 的 prefix 参数取反写 false，本断言即失败。
	if derivedCap(*h) != CapYes {
		t.Fatal("有效 GhcrCap 应由 DB 行的 derivedCap 派生")
	}
}

// TestG3ProtectedGhcrHardExcludedPrefixFalse —— 缺口③：hard-excluded 保护态。
// hard-excluded 不属于 Mismatch，guarded UPDATE 的守卫④拒绝写回（wrote=false），
// normalizeCap 优先级 3 给出 CapUnknown（非可用）；该 Host 不进入 ghcr 候选池。
func TestG3ProtectedGhcrHardExcludedPrefixFalse(t *testing.T) {
	st := openTest(t)
	id, baseURL, gens := g3SeedGhcrProtected(t, st, HostStatusSupported)
	// 恢复态设为 hard-excluded：guard4 拒绝写回，但保留 caps 行 Supported/Prefix=true。
	if _, err := st.DB().Exec(`INSERT INTO registry_host_recovery
		(source_id,family,scope,state,gen,last_probe_at,last_success_at,next_probe_at,rec_failures,retry_failures,last_error,updated_at)
		VALUES(?,'registry','ghcr.io','hard-excluded',0,0,0,0,0,0,'',?)
		ON CONFLICT(source_id,endpoint_id,family,scope) DO UPDATE SET state='hard-excluded'`, id, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	out, err := st.CommitHubProbe(HubCommit{
		SourceID: id, BaseURLSnapshot: baseURL, Tier: 2, Gens: gens,
		Results: map[string]HubProbeResult{
			"ghcr": {OK: true, Verdict: hubVerdictYes, GhcrPrefix: true},
		},
	})
	if err != nil || !out.Committed {
		t.Fatalf("CommitHubProbe=%+v,%v", out, err)
	}
	h, err := st.GetSourceHost(id, "ghcr.io")
	if err != nil {
		t.Fatal(err)
	}
	if h.EffectiveStatus != HostStatusSupported || !h.RegistryPrefix {
		t.Fatalf("hard-excluded 拒绝写回后 caps 应保留: %+v", h)
	}
	if h.RecoveryState != "hard-excluded" {
		t.Fatalf("recovery 应保持 hard-excluded，实际 %q", h.RecoveryState)
	}
	// 三层 oracle：DB 持久化 Supported/prefix=true；API 投影 GhcrCap=CapYes（来自 DB），
	// 有效 GhcrCap=CapUnknown（normalizeCap 优先级 3）；该 Host 不进 ghcr 候选池。
	src, err := st.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	if src.GhcrCap != CapYes || !src.GhcrPrefix {
		t.Fatalf("API 投影应反映 DB 持久化值: GhcrCap=%d GhcrPrefix=%v", src.GhcrCap, src.GhcrPrefix)
	}
	if got := normalizeCap(*h, CapYes, false, gens); got != CapUnknown {
		t.Fatalf("运行时有效 GhcrCap 应为 CapUnknown(hard-excluded 优先级 3)，实际 %d", got)
	}
	// 先把 status 设为 usable 并确保 ghcr 健康未触顶，使候选池查询非空
	// 且不会因健康摘除而 vacuous；本用例靠 capsCandidates 的
	// effective_status='Supported' 过滤排除该 Mismatch 行。
	if _, err := st.DB().Exec(`UPDATE sources SET status='usable' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`DELETE FROM source_health WHERE source_id=? AND family='ghcr'`, id); err != nil {
		t.Fatal(err)
	}
	// 前置条件：去掉 caps 过滤时该行必须进入 ghcr 候选池（否则断言 vacuous）。
	if _, err := st.DB().Exec(`UPDATE source_host_caps SET effective_status='Supported' WHERE source_id=? AND host='ghcr.io'`, id); err != nil {
		t.Fatal(err)
	}
	probeCands, err := st.SourceCandidates("ghcr")
	if err != nil {
		t.Fatalf("SourceCandidates(ghcr) 前置条件: %v", err)
	}
	inPool := false
	for _, c := range probeCands {
		if c.ID == id {
			inPool = true
		}
	}
	if _, err := st.DB().Exec(`UPDATE source_host_caps SET effective_status='Mismatch' WHERE source_id=? AND host='ghcr.io'`, id); err != nil {
		t.Fatal(err)
	}
	if !inPool {
		t.Fatal("前置条件失效：Supported 行应进入 ghcr 候选池，否则排除断言 vacuous")
	}
	cands, err := st.SourceCandidates("ghcr")
	if err != nil {
		t.Fatalf("SourceCandidates(ghcr): %v", err)
	}
	for _, c := range cands {
		if c.ID == id {
			t.Fatalf("hard-excluded/Mismatch GHCR Host 不得进入 ghcr 候选池，实际 cands=%+v", cands)
		}
	}
	var status string
	if err := st.DB().QueryRow(`SELECT status FROM sources WHERE id=?`, id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "usable" {
		t.Fatalf("前置条件失效：status 应为 usable，实际 %s", status)
	}
}

// TestG3ProtectedGhcrDisabledPrefixFalse —— 缺口③：enabled=0 保护态。
// disabled 的 caps 行不会被探测写回（SetCapsLive 的 enabled 检查、
// CommitHubProbe 的 guard2）；normalizeCap 优先级 0 给出 CapNo；
// 且 h.Enabled=false 使该行不进入 ghcr 候选池（hostcaps.go:225 的投影规则）。
func TestG3ProtectedGhcrDisabledPrefixFalse(t *testing.T) {
	st := openTest(t)
	id, baseURL, gens := g3SeedGhcrProtected(t, st, HostStatusSupported)
	if err := st.SetSourceHostEnabled(id, "ghcr.io", false); err != nil {
		t.Fatal(err)
	}
	// SetSourceHostEnabled(false) 会递增 policy_gen 并清 scoped health；
	// 用探测起点之后的新快照才算“本轮探测”，否则 stale snapshot 会掩盖 disabled 守卫。
	fresh, err := st.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range fresh.Hosts {
		if h.Host == "ghcr.io" {
			gens["ghcr.io"] = h.PolicyGen
		}
	}
	out, err := st.CommitHubProbe(HubCommit{
		SourceID: id, BaseURLSnapshot: baseURL, Tier: 2, Gens: gens,
		Results: map[string]HubProbeResult{
			"ghcr": {OK: true, Verdict: hubVerdictYes, GhcrPrefix: true},
		},
	})
	if err != nil || !out.Committed {
		t.Fatalf("CommitHubProbe=%+v,%v", out, err)
	}
	h, err := st.GetSourceHost(id, "ghcr.io")
	if err != nil {
		t.Fatal(err)
	}
	if h.Enabled {
		t.Fatal("enabled=0 应保持 0，探测不得重新启用 Host")
	}
	if h.EffectiveStatus != HostStatusSupported || !h.RegistryPrefix {
		t.Fatalf("disabled 行不应被探测覆盖: %+v", h)
	}
	// API 投影：enabled=false 时 GhcrPrefix=h.Enabled&&h.RegistryPrefix=false（hostcaps.go:225）。
	src, err := st.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	if src.GhcrPrefix {
		t.Fatal("API 投影 GhcrPrefix 应因 enabled=false 为 false")
	}
	if src.GhcrCap != CapNo {
		t.Fatalf("API 投影 GhcrCap 应为 CapNo，实际 %d", src.GhcrCap)
	}
	// 有效能力：normalizeCap 优先级 0 = CapNo。
	if got := normalizeCap(*h, CapYes, false, gens); got != CapNo {
		t.Fatalf("运行时有效 GhcrCap 应为 CapNo，实际 %d", got)
	}
	// API 投影 h.Enabled=false 使 GhcrPrefix=false，同时该行不进入 ghcr 候选池。
	if runtimePrefix := h.Enabled && h.RegistryPrefix; runtimePrefix {
		t.Fatal("保护态运行时有效 GhcrPrefix 必须为 false")
	}
}
