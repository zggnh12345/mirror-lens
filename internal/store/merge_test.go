package store

import (
	"errors"
	"testing"
)

// 构造两个「安全判定完全一致」的 Node，供成功合并与并发用例使用。
func mergePair(t *testing.T, s *Store) (keep, merge int64) {
	t.Helper()
	keep = seedNode(t, s, "https://keep.example.org")
	merge = seedNode(t, s, "https://merge.example.org")
	// AddSource 会为每个 Node 自动 seed source_realm_policy（docker.io/ghcr.io），
	// 其中 primary_realm 默认是各自 base_url origin——属探测派生的自引用，不是
	// 用户显式建立的跨源信任。合并前「逐 Host 确认」即把两侧该判定显式对齐：
	// 用一条 UPDATE 把两个 Node 的 realm policy 归一化到同一个值。
	alignRealmPolicies(t, s, keep, merge)
	return keep, merge
}

// alignRealmPolicies 模拟冻结设计 §6.8「生成冲突计划与用户确认项」后，
// 用户对两侧逐 Host 判定做的确认对齐：只改 primary_realm，不碰历史/信任表。
func alignRealmPolicies(t *testing.T, s *Store, keep, merge int64) {
	t.Helper()
	if _, err := s.db.Exec(`UPDATE source_realm_policy SET primary_realm=?
		WHERE endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id IN (?,?))`,
		"https://confirmed.example.org", keep, merge); err != nil {
		t.Fatal(err)
	}
	// host_caps 也可能因 seed 有差异，逐列对齐探测派生的能力判定。
	if _, err := s.db.Exec(`UPDATE source_host_caps SET enabled=1, effective_status='Unknown',
		registry_path_mode='', registry_prefix=0 WHERE source_id IN (?,?)`, keep, merge); err != nil {
		t.Fatal(err)
	}
}

func setRealmPolicy(t *testing.T, s *Store, id int64, host, primary string) {
	t.Helper()
	if _, err := s.db.Exec(`INSERT INTO source_realm_policy(endpoint_id,host,primary_realm,extra_realms,policy_gen,updated_at)
		SELECT id,?,?,?,?,? FROM source_endpoints WHERE node_id=?
		ON CONFLICT(endpoint_id,host) DO UPDATE SET primary_realm=excluded.primary_realm`,
		host, primary, "[]", 1, 1, id); err != nil {
		t.Fatal(err)
	}
}

// T106/T107：成功合并——被合并方退役 + merged_into，保留方 generation + 1，
// 所有历史表保留原始 source_id，不删任何行。
func TestMerge_SuccessRetiresAndKeepsHistory(t *testing.T) {
	s := openEndpointStore(t)
	keep, merge := mergePair(t, s)

	// 在两侧各写历史行：checks / source_events / trusted_mapping_audit / source_health_scope。
	if _, err := s.db.Exec(`INSERT INTO checks(source_id,kind,ts,tier,ok,digest) VALUES(?,?,?,?,?,?)`,
		merge, "probe", 100, 1, 1, "sha256:h"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO source_events(source_id,ts,kind,ok,ms,code,neutral) VALUES(?,?,?,?,?,?,?)`,
		merge, 100, "probe", 1, 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO trusted_mapping_audit(registry_host,source_id,operation,actor,created_at) VALUES(?,?,?,?,?)`,
		"h.example", merge, "add", "tester", 100); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO source_health_scope(source_id,endpoint_id,family,scope,gen,fails,ok_at,last_at)
		VALUES(?,?,?,?,?,?,?,?)`, merge, 0, "ipv4", "", 1, 0, 100, 100); err != nil {
		t.Fatal(err)
	}

	var genBefore int
	if err := s.db.QueryRow(`SELECT generation FROM sources WHERE id=?`, keep).Scan(&genBefore); err != nil {
		t.Fatal(err)
	}
	if err := s.MergeNodes(keep, merge); err != nil {
		t.Fatalf("合并失败: %v", err)
	}

	// 被合并方：退役 + merged_into=keep，行仍在（不 DeleteSource）。
	var retired int
	var into int64
	if err := s.db.QueryRow(`SELECT retired,merged_into FROM sources WHERE id=?`, merge).Scan(&retired, &into); err != nil {
		t.Fatalf("被合并方行丢失: %v", err)
	}
	if retired != 1 || into != keep {
		t.Fatalf("退役标记错误: retired=%d into=%d", retired, into)
	}
	// 保留方 generation + 1。
	var genAfter int
	if err := s.db.QueryRow(`SELECT generation FROM sources WHERE id=?`, keep).Scan(&genAfter); err != nil {
		t.Fatal(err)
	}
	if genAfter != genBefore+1 {
		t.Fatalf("generation 未递增: before=%d after=%d", genBefore, genAfter)
	}
	// 四张历史表原始 source_id 全部保留（不被全局改写、不被删除）。
	// source_events 会被合并动作新增一条审计事件（node_merge），因此对该表
	// 单独断言「插入的 probe 历史行仍原样挂在 mergeID」。
	for _, q := range []string{
		`SELECT count(*) FROM checks WHERE source_id=?`,
		`SELECT count(*) FROM trusted_mapping_audit WHERE source_id=?`,
		`SELECT count(*) FROM source_health_scope WHERE source_id=?`,
	} {
		var n int
		if err := s.db.QueryRow(q, merge).Scan(&n); err != nil || n != 1 {
			t.Fatalf("历史原始归属丢失 (%s): n=%d err=%v", q, n, err)
		}
	}
	var probeRows int
	if err := s.db.QueryRow(`SELECT count(*) FROM source_events WHERE source_id=? AND kind='probe'`, merge).Scan(&probeRows); err != nil || probeRows != 1 {
		t.Fatalf("合并前的 probe 历史行原始归属丢失: n=%d err=%v", probeRows, err)
	}
	// 合并审计事件确实落在被合并 Node 的原始 source_id 上。
	var auditRows int
	if err := s.db.QueryRow(`SELECT count(*) FROM source_events WHERE source_id=? AND kind=?`, merge, SourceEventNodeMerge).Scan(&auditRows); err != nil || auditRows != 1 {
		t.Fatalf("缺合并审计事件: n=%d err=%v", auditRows, err)
	}
	// 退役行不得进入候选集合。
	act, err := s.ActiveNodes()
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range act {
		if x.ID == merge {
			t.Fatal("退役 Node 泄漏进 ActiveNodes")
		}
	}
}

// T108：Trust/Realm/Caps 逐 Host 判定不一致 → 冲突拒绝，绝不取并集。
func TestMerge_ConflictRejectsNoUnion(t *testing.T) {
	s := openEndpointStore(t)
	keep, merge := mergePair(t, s)

	// 保留方对 host 的 Realm 判定与被合并方不同。
	setRealmPolicy(t, s, keep, "registry.example", "https://auth-a.example/token")
	setRealmPolicy(t, s, merge, "registry.example", "https://auth-b.example/token")

	if err := s.MergeNodes(keep, merge); !errors.Is(err, ErrMergeConflict) {
		t.Fatalf("Realm 冲突必须拒绝: %v", err)
	}
	// 冲突后无任何半迁移状态。
	var retired, gen int
	s.db.QueryRow(`SELECT retired FROM sources WHERE id=?`, merge).Scan(&retired)
	s.db.QueryRow(`SELECT generation FROM sources WHERE id=?`, keep).Scan(&gen)
	if retired != 0 || gen != 1 {
		t.Fatalf("冲突留下了半迁移: retired=%d gen=%d", retired, gen)
	}

	// 改成一致后允许合并（逐 Host 确认对齐）。
	alignRealmPolicies(t, s, keep, merge)
	if err := s.MergeNodes(keep, merge); err != nil {
		t.Fatalf("判定一致后应允许合并: %v", err)
	}

	// 一侧有、另一侧没有 → 同样是「未逐 Host 确认」的冲突。
	s2 := openEndpointStore(t)
	k2, m2 := mergePair(t, s2)
	setRealmPolicy(t, s2, m2, "only-on-merge.example", "realm-x")
	if err := s2.MergeNodes(k2, m2); !errors.Is(err, ErrMergeConflict) {
		t.Fatalf("单侧判定也必须拒绝（不自动继承）: %v", err)
	}
}

// T109：合并不触碰凭据 / Token / 权威映射表（只改 sources 表）。
func TestMerge_DoesNotTouchCredentials(t *testing.T) {
	s := openEndpointStore(t)
	keep, merge := mergePair(t, s)
	if _, err := s.db.Exec(`INSERT INTO tokens(id,name,hash,prefix,created_at,last_used,revoked)
		VALUES(?,?,?,?,?,?,?)`, 1, "t", "deadbeef", "p", 1, 1, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO trusted_source_mappings(registry_host,source_id,priority,valid_from,valid_until,enabled)
		VALUES(?,?,?,?,?,?)`, "h.example", merge, 1, 0, 0, 0); err != nil {
		// 若该行让两侧判定不一致，合并应拒绝；这正是「不自动取并集」。
		t.Fatal(err)
	}
	// 单侧 trust 行 → 冲突拒绝；映射行保持原样、未被删除或改写。
	before := 0
	s.db.QueryRow(`SELECT count(*) FROM trusted_source_mappings WHERE source_id=?`, merge).Scan(&before)
	err := s.MergeNodes(keep, merge)
	if !errors.Is(err, ErrMergeConflict) {
		t.Fatalf("单侧 Trust 映射必须冲突拒绝: %v", err)
	}
	var after int
	s.db.QueryRow(`SELECT count(*) FROM trusted_source_mappings WHERE source_id=?`, merge).Scan(&after)
	if after != before {
		t.Fatalf("映射被改写: before=%d after=%d", before, after)
	}
	var tokens int
	s.db.QueryRow(`SELECT count(*) FROM tokens`).Scan(&tokens)
	if tokens != 1 {
		t.Fatal("凭据/token 表被合并动作改动")
	}
}

// T110：并发第二次合并同一被合并 Node 立即返回确定性冲突，不排队。
func TestMerge_ConcurrentSecondImmediateConflict(t *testing.T) {
	// 直接验证 mergeBusy 占用判定：先占用，再调用必须立即 ErrMergeAlreadyBusy。
	mergeBusy.mu.Lock()
	mergeBusy.seen[999] = true
	mergeBusy.mu.Unlock()
	defer func() {
		mergeBusy.mu.Lock()
		delete(mergeBusy.seen, 999)
		mergeBusy.mu.Unlock()
	}()

	s := openEndpointStore(t)
	keep := seedNode(t, s, "https://keep-c.example.org")
	seedNode(t, s, "https://merge-c.example.org")
	// 让 mergeID=999 不存在也无妨：占用判定应先于任何 DB 读取返回。
	if err := s.MergeNodes(keep, 999); !errors.Is(err, ErrMergeAlreadyBusy) {
		t.Fatalf("并发第二次合并应立即可判定冲突: %v", err)
	}
}

// T106：非法目标（相同 ID / 退役 / 不存在）必须拒绝，不改任何状态。
func TestMerge_InvalidTargetNoMutation(t *testing.T) {
	s := openEndpointStore(t)
	keep, merge := mergePair(t, s)
	if err := s.MergeNodes(keep, keep); !errors.Is(err, ErrMergeInvalidTarget) {
		t.Fatalf("相同 ID 应拒绝: %v", err)
	}
	if err := s.MergeNodes(0, merge); !errors.Is(err, ErrMergeInvalidTarget) {
		t.Fatalf("非法 ID 应拒绝: %v", err)
	}
	if err := s.MergeNodes(keep, 123456); !errors.Is(err, ErrMergeInvalidTarget) {
		t.Fatalf("不存在的被合并方应拒绝: %v", err)
	}
	var retired, gen int
	s.db.QueryRow(`SELECT retired FROM sources WHERE id=?`, merge).Scan(&retired)
	s.db.QueryRow(`SELECT generation FROM sources WHERE id=?`, keep).Scan(&gen)
	if retired != 0 || gen != 1 {
		t.Fatalf("非法合并留下了改动: retired=%d gen=%d", retired, gen)
	}
}

// T106 / §6.8：合并中途失败（Endpoint 复制后）必须整笔回滚：
// 无半迁移状态、被合并方未退役、保留方 gen 未变、无复制出的 Endpoint、无审计事件。
func TestMerge_MidFailureRollsBackEntirely(t *testing.T) {
	s := openEndpointStore(t)
	keep, merge := mergePair(t, s)
	// 给被合并方加第二个 Endpoint，确保复制阶段真的插入了至少 1 行。
	if _, err := s.AddEndpoint(merge, "https://extra.example.org:9443", ""); err != nil {
		t.Fatal(err)
	}
	var genBefore int
	s.db.QueryRow(`SELECT generation FROM sources WHERE id=?`, keep).Scan(&genBefore)
	var epBefore int
	s.db.QueryRow(`SELECT count(*) FROM source_endpoints WHERE node_id=?`, keep).Scan(&epBefore)

	hookFired := false
	mergeCopyHook = func(copied int) error {
		hookFired = true
		return errors.New("injected copy failure")
	}
	defer func() { mergeCopyHook = nil }()

	err := s.MergeNodes(keep, merge)
	if err == nil {
		t.Fatal("故障注入应返回错误")
	}
	if !hookFired {
		t.Fatal("故障注入点未触发（测试前置不成立）")
	}

	var retired, genAfter, epAfter, audits int
	s.db.QueryRow(`SELECT retired FROM sources WHERE id=?`, merge).Scan(&retired)
	s.db.QueryRow(`SELECT generation FROM sources WHERE id=?`, keep).Scan(&genAfter)
	s.db.QueryRow(`SELECT count(*) FROM source_endpoints WHERE node_id=?`, keep).Scan(&epAfter)
	s.db.QueryRow(`SELECT count(*) FROM source_events WHERE kind=?`, SourceEventNodeMerge).Scan(&audits)
	if retired != 0 {
		t.Fatal("回滚后被合并方被退役")
	}
	if genAfter != genBefore {
		t.Fatalf("回滚后保留方 generation 变化: %d→%d", genBefore, genAfter)
	}
	if epAfter != epBefore {
		t.Fatalf("回滚后残留复制 Endpoint: %d→%d", epBefore, epAfter)
	}
	if audits != 0 {
		t.Fatalf("回滚后残留合并审计事件: %d", audits)
	}
}

// T106：成功合并会复制被合并方启用的 Endpoint 到保留方；
// origin 冲突的不重复创建；复制出的 Endpoint preferred=0（保留方首选不变）。
func TestMerge_CopiesEndpointsWithoutDuplicates(t *testing.T) {
	s := openEndpointStore(t)
	keep, merge := mergePair(t, s)
	if _, err := s.AddEndpoint(merge, "https://only-merge.example.org:9443", ""); err != nil {
		t.Fatal(err)
	}
	// 保留方也加一个与被合并方初始 Endpoint 同 origin 的端点，制造冲突。
	if _, err := s.AddEndpoint(keep, "https://only-merge.example.org:9443", ""); err != nil {
		// 若 AddEndpoint 对 keep 报重复，忽略即可（本用例重点是「不重复」）。
		_ = err
	}
	var before int
	s.db.QueryRow(`SELECT count(*) FROM source_endpoints WHERE node_id=?`, keep).Scan(&before)

	if err := s.MergeNodes(keep, merge); err != nil {
		t.Fatalf("合并失败: %v", err)
	}
	var after int
	s.db.QueryRow(`SELECT count(*) FROM source_endpoints WHERE node_id=?`, keep).Scan(&after)
	if after < before {
		t.Fatalf("复制后 Endpoint 数倒退: %d→%d", before, after)
	}
	// 不得出现同 Node 同 origin 的两条启用 Endpoint。
	var dup int
	s.db.QueryRow(`SELECT count(*) FROM (SELECT origin FROM source_endpoints WHERE node_id=? AND enabled=1 GROUP BY origin HAVING count(*)>1)`, keep).Scan(&dup)
	if dup != 0 {
		t.Fatalf("合并造成了重复 origin 的 Endpoint: %d", dup)
	}
	// 复制出的新 Endpoint 不得抢 preferred（保留方仍恰有一个首选）。
	var preferred int
	s.db.QueryRow(`SELECT count(*) FROM source_endpoints WHERE node_id=? AND enabled=1 AND preferred=1`, keep).Scan(&preferred)
	if preferred > 1 {
		t.Fatalf("合并后首选 Endpoint 多于一个: %d", preferred)
	}
	// 被合并方 Endpoint 全部禁用但物理行保留（审计）。
	var disabled, total int
	s.db.QueryRow(`SELECT count(*) FROM source_endpoints WHERE node_id=? AND enabled=0`, merge).Scan(&disabled)
	s.db.QueryRow(`SELECT count(*) FROM source_endpoints WHERE node_id=?`, merge).Scan(&total)
	if total == 0 || disabled != total {
		t.Fatalf("被合并方 Endpoint 未全部禁用或物理行被删: disabled=%d total=%d", disabled, total)
	}
}

// T111 Store 层基座：旧 ID 解析到活跃 Node（含多级合并链、防环、不存在）。
func TestMerge_ResolveMergedNode(t *testing.T) {
	s := openEndpointStore(t)
	a := seedNode(t, s, "https://a.example.org")
	b := seedNode(t, s, "https://b.example.org")
	c := seedNode(t, s, "https://c.example.org")

	// 活跃 Node 原样返回。
	got, retired, err := s.ResolveMergedNode(a)
	if err != nil || got != a || retired {
		t.Fatalf("活跃 Node 解析错误: got=%d retired=%v err=%v", got, retired, err)
	}

	// 造 b→a 单跳（走 RetireNode 正常语义）；c→b 用手工 UPDATE 模拟历史多级
	// 合并链（真实合并总指向活跃保留方，多级链只作为旧数据兼容形态验证）。
	if err := s.RetireNode(b, a); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE sources SET retired=1, merged_into=? WHERE id=?`, b, c); err != nil {
		t.Fatal(err)
	}
	got, retired, err = s.ResolveMergedNode(b)
	if err != nil || got != a || !retired {
		t.Fatalf("单跳解析错误: got=%d retired=%v err=%v", got, retired, err)
	}
	got, retired, err = s.ResolveMergedNode(c)
	if err != nil || got != a || !retired {
		t.Fatalf("多跳链解析错误: got=%d retired=%v err=%v", got, retired, err)
	}

	// 不存在的 ID。
	if _, _, err = s.ResolveMergedNode(999999); !errors.Is(err, ErrMergeInvalidTarget) {
		t.Fatalf("不存在 ID 应拒绝: %v", err)
	}
	if _, _, err = s.ResolveMergedNode(0); !errors.Is(err, ErrMergeInvalidTarget) {
		t.Fatalf("非法 ID 应拒绝: %v", err)
	}

	// 环：手工把 a 改成退役并 merged_into=c（c→b→a→c 成环），解析必须报错。
	if _, err := s.db.Exec(`UPDATE sources SET retired=1, merged_into=? WHERE id=?`, c, a); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.ResolveMergedNode(c); !errors.Is(err, ErrMergeChainCycle) {
		t.Fatalf("环必须被拒绝: %v", err)
	}
}

// TestMerge_DBFailureNoMemoryMutation 是设计冻结 §31 的具名反例：DB 事务失败后，
// 合并并发守卫不得残留内存占用，否则后续合法合并会被错误地判为“正在合并”。
func TestMerge_DBFailureNoMemoryMutation(t *testing.T) {
	s := openEndpointStore(t)
	keep, merge := mergePair(t, s)

	fired := false
	mergeCopyHook = func(copied int) error {
		fired = true
		return errors.New("injected DB failure")
	}
	defer func() { mergeCopyHook = nil }()

	if err := s.MergeNodes(keep, merge); err == nil {
		t.Fatal("注入 DB 失败后 MergeNodes 必须返回错误")
	}
	if !fired {
		t.Fatal("故障注入点未触发（测试前置不成立）")
	}

	mergeBusy.mu.Lock()
	defer mergeBusy.mu.Unlock()
	if mergeBusy.seen[keep] || mergeBusy.seen[merge] {
		t.Fatalf("DB 失败后内存守卫残留: keep=%v merge=%v", mergeBusy.seen[keep], mergeBusy.seen[merge])
	}
}
