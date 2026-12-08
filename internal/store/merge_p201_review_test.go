package store

import (
	"errors"
	"testing"
)

// G0-REALM-P2-01 复核 P1：同一 Host 两侧各有多个 Endpoint，且 Realm 集合相同
// 但都多于一个值时，仍必须拒绝；不能因为集合相等就替用户挑一个权威 Realm。
func TestMergeP201_InternalDivergenceRejected(t *testing.T) {
	s := openEndpointStore(t)
	keep, merge := mergePair(t, s)
	const h = "registry.example"
	const alpha = "https://auth-a.example"
	const beta = "https://auth-b.example"

	insertCaps := func(sourceID int64) {
		if _, err := s.db.Exec(`INSERT OR REPLACE INTO source_host_caps
			(source_id,host,last_verdict,effective_status,registry_path_mode,registry_prefix,enabled)
			VALUES(?,?,'Inconclusive','Unknown','',0,1)`, sourceID, h); err != nil {
			t.Fatal(err)
		}
	}

	kEps, err := s.ListEndpoints(keep)
	if err != nil || len(kEps) == 0 {
		t.Fatalf("keep 缺少 Endpoint: %v", err)
	}
	mEps, err := s.ListEndpoints(merge)
	if err != nil || len(mEps) == 0 {
		t.Fatalf("merge 缺少 Endpoint: %v", err)
	}
	k2, err := s.AddEndpoint(keep, "https://keep-2.example.org", "")
	if err != nil {
		t.Fatalf("AddEndpoint keep: %v", err)
	}
	m2, err := s.AddEndpoint(merge, "https://merge-2.example.org", "")
	if err != nil {
		t.Fatalf("AddEndpoint merge: %v", err)
	}
	insertCaps(keep)
	insertCaps(merge)

	insertRealm := func(endpointID int64, realm string) {
		if _, err := s.db.Exec(`INSERT INTO source_realm_policy
			(endpoint_id,host,primary_realm,extra_realms,policy_gen,updated_at)
			VALUES(?,?,?,'[]',1,1)
			ON CONFLICT(endpoint_id,host) DO UPDATE SET primary_realm=excluded.primary_realm`,
			endpointID, h, realm); err != nil {
			t.Fatal(err)
		}
	}
	insertRealm(kEps[0].ID, alpha)
	insertRealm(k2, beta)
	insertRealm(mEps[0].ID, alpha)
	insertRealm(m2, beta)

	kv, err := readHostVerdicts(t.Context(), s.db, keep)
	if err != nil {
		t.Fatal(err)
	}
	mv, err := readHostVerdicts(t.Context(), s.db, merge)
	if err != nil {
		t.Fatal(err)
	}
	if len(kv[h].realms) != 2 || len(mv[h].realms) != 2 {
		t.Fatalf("测试前提不成立：keep=%v merge=%v", kv[h].realms, mv[h].realms)
	}
	for key := range kv[h].realms {
		if !mv[h].realms[key] {
			t.Fatalf("测试前提不成立：两侧 Realm 集合应相同: keep=%v merge=%v", kv[h].realms, mv[h].realms)
		}
	}

	tables := []string{"sources", "source_endpoints", "source_realm_policy", "source_host_caps", "trusted_source_mappings", "source_events"}
	count := func(table string) int {
		var n int
		if err := s.db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := make([]int, len(tables))
	for i, table := range tables {
		before[i] = count(table)
	}
	var genBefore int
	if err := s.db.QueryRow(`SELECT coalesce(sum(generation),0) FROM sources`).Scan(&genBefore); err != nil {
		t.Fatal(err)
	}

	if err := s.MergeNodes(keep, merge); !errors.Is(err, ErrMergeConflict) {
		t.Fatalf("同一 Host 集合内多值必须拒绝，得到 %v", err)
	}
	var retired int
	if err := s.db.QueryRow(`SELECT retired FROM sources WHERE id=?`, merge).Scan(&retired); err != nil {
		t.Fatal(err)
	}
	if retired != 0 {
		t.Fatal("冲突后不得退役/部分合并")
	}
	var genAfter int
	if err := s.db.QueryRow(`SELECT coalesce(sum(generation),0) FROM sources`).Scan(&genAfter); err != nil {
		t.Fatal(err)
	}
	if genAfter != genBefore {
		t.Fatalf("冲突不得 bump generation: %d -> %d", genBefore, genAfter)
	}
	for i, table := range tables {
		if got := count(table); got != before[i] {
			t.Fatalf("冲突后 %s 行数变化: %d -> %d", table, before[i], got)
		}
	}
}

// G0-REALM-P2-01 复核 P2-1：preferred Endpoint 的 Realm 恰好与保留方一致时，
// 也绝不能遮蔽同一 Node 另一个 Endpoint 的差异值。
func TestMergeP201_PreferredRealmDoesNotOverrideConflict(t *testing.T) {
	s := openEndpointStore(t)
	keep, merge := mergePair(t, s)
	const h = "registry.example"
	const alpha = "https://auth-a.example"
	const beta = "https://auth-b.example"

	kEps, err := s.ListEndpoints(keep)
	if err != nil || len(kEps) == 0 {
		t.Fatalf("keep 缺少 Endpoint: %v", err)
	}
	mEps, err := s.ListEndpoints(merge)
	if err != nil || len(mEps) == 0 {
		t.Fatalf("merge 缺少 Endpoint: %v", err)
	}
	mLow := mEps[0].ID
	mHigh, err := s.AddEndpoint(merge, "https://merge-extra.example.org", "")
	if err != nil {
		t.Fatalf("AddEndpoint merge: %v", err)
	}
	for _, id := range []int64{keep, merge} {
		if _, err := s.db.Exec(`INSERT OR REPLACE INTO source_host_caps
			(source_id,host,last_verdict,effective_status,registry_path_mode,registry_prefix,enabled)
			VALUES(?,?,'Inconclusive','Unknown','',0,1)`, id, h); err != nil {
			t.Fatal(err)
		}
	}
	insertRealm := func(endpointID int64, realm string) {
		if _, err := s.db.Exec(`INSERT INTO source_realm_policy
			(endpoint_id,host,primary_realm,extra_realms,policy_gen,updated_at)
			VALUES(?,?,?,'[]',1,1)
			ON CONFLICT(endpoint_id,host) DO UPDATE SET primary_realm=excluded.primary_realm`,
			endpointID, h, realm); err != nil {
			t.Fatal(err)
		}
	}
	insertRealm(kEps[0].ID, alpha)
	insertRealm(mLow, beta)
	insertRealm(mHigh, alpha)

	if _, err := s.db.Exec(`UPDATE source_endpoints SET preferred=0 WHERE node_id=?`, merge); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE source_endpoints SET preferred=1 WHERE id=?`, mHigh); err != nil {
		t.Fatal(err)
	}

	var realmRows int
	if err := s.db.QueryRow(`SELECT count(*) FROM source_realm_policy p
		JOIN source_endpoints e ON e.id=p.endpoint_id
		WHERE e.node_id=? AND p.host=?`, merge, h).Scan(&realmRows); err != nil {
		t.Fatal(err)
	}
	if realmRows != 2 {
		t.Fatalf("测试前提不成立：merge 应有 2 行 Realm，实际 %d", realmRows)
	}

	if err := s.MergeNodes(keep, merge); !errors.Is(err, ErrMergeConflict) {
		t.Fatalf("preferred 差异值不得遮蔽冲突，得到 %v", err)
	}
	var retired int
	if err := s.db.QueryRow(`SELECT retired FROM sources WHERE id=?`, merge).Scan(&retired); err != nil {
		t.Fatal(err)
	}
	if retired != 0 {
		t.Fatal("冲突后不得退役/部分合并")
	}
}

// G0-REALM-P2-01 复核 P2-2：plan 对不存在或已退役 Node 必须返回 ErrMergeInvalidTarget，
// 不能把空 map 当成“两个空 Node”的合法计划。
func TestMergeP201_PlanRejectsMissingOrRetired(t *testing.T) {
	s := openEndpointStore(t)
	keep, merge := mergePair(t, s)
	if _, err := s.MergeHostPlan(keep, 9999999); !errors.Is(err, ErrMergeInvalidTarget) {
		t.Fatalf("不存在 Node 必须 ErrMergeInvalidTarget，得到 %v", err)
	}
	if _, err := s.MergeHostPlan(keep, merge); err != nil {
		t.Fatalf("有效 Node 基线 plan 失败: %v", err)
	}
	if _, err := s.db.Exec(`UPDATE sources SET retired=1 WHERE id=?`, merge); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MergeHostPlan(keep, merge); !errors.Is(err, ErrMergeInvalidTarget) {
		t.Fatalf("已退役 Node 必须 ErrMergeInvalidTarget，得到 %v", err)
	}
}

// G0-REALM-P2-01 复核 P2-5：MergeHostPlan 必须只读，计划前后配置表与 generation 不变。
func TestMergeP201_PlanReadOnly(t *testing.T) {
	s := openEndpointStore(t)
	keep, merge := mergePair(t, s)
	tables := []string{"sources", "source_endpoints", "source_realm_policy", "source_host_caps", "trusted_source_mappings", "source_events"}
	count := func(table string) int {
		var n int
		if err := s.db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := make([]int, len(tables))
	for i, table := range tables {
		before[i] = count(table)
	}
	var genBefore int
	if err := s.db.QueryRow(`SELECT coalesce(sum(generation),0) FROM sources`).Scan(&genBefore); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MergeHostPlan(keep, merge); err != nil {
		t.Fatalf("MergeHostPlan: %v", err)
	}
	var genAfter int
	if err := s.db.QueryRow(`SELECT coalesce(sum(generation),0) FROM sources`).Scan(&genAfter); err != nil {
		t.Fatal(err)
	}
	if genAfter != genBefore {
		t.Fatalf("只读 plan 不得 bump generation: %d -> %d", genBefore, genAfter)
	}
	for i, table := range tables {
		if got := count(table); got != before[i] {
			t.Fatalf("只读 plan 后 %s 行数变化: %d -> %d", table, before[i], got)
		}
	}
}
