package store

import (
	"context"
	"errors"
	"testing"
)

// G0-REALM-P2-01：同一 Host 多 Endpoint Realm 差异不能被单值 Map 覆盖；
// preferred/更高 id 不得获胜，任一差异令整笔合并拒绝。
func TestRealmP201MergeSameHostDifferingRealmNotHidden(t *testing.T) {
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
	insertCaps(keep)
	insertCaps(merge)
	for _, sourceID := range []int64{keep, merge} {
		if _, err := s.db.Exec(`DELETE FROM source_realm_policy WHERE host=? AND endpoint_id IN
			(SELECT id FROM source_endpoints WHERE node_id=?)`, h, sourceID); err != nil {
			t.Fatal(err)
		}
	}

	keepEps, _ := s.ListEndpoints(keep)
	if len(keepEps) == 0 {
		t.Fatal("keep 缺少 Endpoint")
	}
	keepEndpoint := keepEps[0].ID
	if _, err := s.db.Exec(`INSERT INTO source_realm_policy(endpoint_id,host,primary_realm,extra_realms,policy_gen,updated_at)
		VALUES(?,?,?,'[]',1,1)`, keepEndpoint, h, alpha); err != nil {
		t.Fatal(err)
	}

	mergeEps, _ := s.ListEndpoints(merge)
	if len(mergeEps) == 0 {
		t.Fatal("merge 缺少 Endpoint")
	}
	eidLow := mergeEps[0].ID
	if _, err := s.db.Exec(`INSERT INTO source_realm_policy(endpoint_id,host,primary_realm,extra_realms,policy_gen,updated_at)
		VALUES(?,?,?,'[]',1,1)`, eidLow, h, beta); err != nil {
		t.Fatal(err)
	}

	eidHigh, err := s.AddEndpoint(merge, "https://merge-extra.example.org", "")
	if err != nil {
		t.Fatalf("AddEndpoint: %v", err)
	}
	if _, err := s.db.Exec(`UPDATE source_realm_policy SET primary_realm=? WHERE endpoint_id=? AND host=?`, alpha, eidHigh, h); err != nil {
		t.Fatal(err)
	}

	kv, err := readHostVerdicts(context.Background(), s.db, keep)
	if err != nil {
		t.Fatal(err)
	}
	mv, err := readHostVerdicts(context.Background(), s.db, merge)
	if err != nil {
		t.Fatal(err)
	}
	if len(mv[h].realms) != 2 || realmSetEqual(kv[h].realms, mv[h].realms) {
		t.Fatalf("测试前提不成立：keep=%+v merge=%+v", kv[h].realms, mv[h].realms)
	}

	plan, err := s.MergeHostPlan(keep, merge)
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Conflict {
		t.Fatal("MergeHostPlan 必须报告冲突")
	}
	foundPlan := false
	for _, ph := range plan.Hosts {
		if ph.Host == h {
			foundPlan = true
			if !ph.Conflict || len(ph.Merge.Realms) != 2 {
				t.Fatalf("逐 Host Realm 列表不完整: %+v", ph)
			}
		}
	}
	if !foundPlan {
		t.Fatalf("缺少 Host %s plan: %+v", h, plan)
	}

	if err := s.MergeNodes(keep, merge); !errors.Is(err, ErrMergeConflict) {
		t.Fatalf("同 Host 多 Endpoint Realm 差异必须拒绝，得到 %v", err)
	}
	var retired int
	if err := s.db.QueryRow(`SELECT retired FROM sources WHERE id=?`, merge).Scan(&retired); err != nil {
		t.Fatal(err)
	}
	if retired != 0 {
		t.Fatal("冲突后不得退役/部分合并")
	}
}
