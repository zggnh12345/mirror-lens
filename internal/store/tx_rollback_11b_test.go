package store

import (
	"testing"
	"time"
)

// §3.1：禁用/启用失败时，status 与 policy_gen 必须一起回滚。
func TestUpdateSourceRollsBackWhenPolicyBumpFails(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{
		BaseURL: "https://quay.example/", Name: "q", RepoHost: "quay.io",
		DockerCap: 1, Status: "usable", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	before, err := st.GetRealmPolicy(id, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`CREATE TRIGGER fail_policy_bump BEFORE UPDATE ON source_realm_policy
		BEGIN SELECT RAISE(ABORT, 'inject policy bump'); END`); err != nil {
		t.Fatal(err)
	}
	off := false
	if err := st.UpdateSource(id, &off, nil, nil, nil); err == nil {
		t.Fatal("注入策略递增失败时 UpdateSource 应失败")
	}
	s, err := st.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Enabled {
		t.Fatal("禁用失败后 enabled 应保持 1")
	}
	after, err := st.GetRealmPolicy(id, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if after.PolicyGen != before.PolicyGen {
		t.Fatalf("禁用失败后 policy_gen 应不变: %d -> %d", before.PolicyGen, after.PolicyGen)
	}
}

// §3.1：归档失败时，status 与 policy_gen 必须一起回滚。
func TestArchiveStaleRollsBackWhenPolicyBumpFails(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{
		BaseURL: "https://quay.example/", Name: "q", RepoHost: "quay.io",
		DockerCap: 1, Status: "dead", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-30 * 24 * time.Hour).Unix()
	if _, err := st.db.Exec(`UPDATE sources SET status_at=? WHERE id=?`, old, id); err != nil {
		t.Fatal(err)
	}
	before, err := st.GetRealmPolicy(id, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`CREATE TRIGGER fail_policy_bump BEFORE UPDATE ON source_realm_policy
		BEGIN SELECT RAISE(ABORT, 'inject policy bump'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ArchiveStale(time.Now().Add(-14 * 24 * time.Hour).Unix()); err == nil {
		t.Fatal("注入策略递增失败时 ArchiveStale 应失败")
	}
	s, err := st.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	if s.Status == "archived" {
		t.Fatal("归档失败后 status 不应变成 archived")
	}
	after, err := st.GetRealmPolicy(id, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if after.PolicyGen != before.PolicyGen {
		t.Fatalf("归档失败后 policy_gen 应不变: %d -> %d", before.PolicyGen, after.PolicyGen)
	}
}

// §3.1：删除 Source 失败时，源和策略都必须还在。
func TestDeleteSourceRollsBackWhenPolicyDeleteFails(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{
		BaseURL: "https://quay.example/", Name: "q", RepoHost: "quay.io",
		DockerCap: 1, Status: "usable", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`CREATE TRIGGER fail_policy_delete BEFORE DELETE ON source_realm_policy
		BEGIN SELECT RAISE(ABORT, 'inject policy delete'); END`); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteSource(id); err == nil {
		t.Fatal("注入策略删除失败时 DeleteSource 应失败")
	}
	var n int
	if err := st.db.QueryRow(`SELECT count(*) FROM sources WHERE id=?`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("删除失败后源应保留，实际 %d 条", n)
	}
	if err := st.db.QueryRow(`SELECT count(*) FROM source_realm_policy WHERE endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=?) AND host='quay.io'`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("删除失败后 quay.io 策略应保留，实际 %d 条", n)
	}
}

// §1/§3.1：同一次 UpdateSource 里 enabled 与 name 必须同一事务；
// name 更新失败时 enabled 和 policy_gen 都要回滚。
func TestUpdateSourceRollsBackMetadataWhenNameFails(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{
		BaseURL: "https://quay.example/", Name: "q", RepoHost: "quay.io",
		DockerCap: 1, Status: "usable", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	before, err := st.GetRealmPolicy(id, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`CREATE TRIGGER fail_name BEFORE UPDATE OF name ON sources
		BEGIN SELECT RAISE(ABORT, 'inject name'); END`); err != nil {
		t.Fatal(err)
	}
	off := false
	newName := "renamed"
	if err := st.UpdateSource(id, &off, &newName, nil, nil); err == nil {
		t.Fatal("注入 name 更新失败时 UpdateSource 应失败")
	}
	s, err := st.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Enabled {
		t.Fatal("name 更新失败后 enabled 应回滚为 1")
	}
	if s.Name != "q" {
		t.Fatalf("name 不应被写入，实际 %q", s.Name)
	}
	after, err := st.GetRealmPolicy(id, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if after.PolicyGen != before.PolicyGen {
		t.Fatalf("name 更新失败后 policy_gen 应回滚: %d -> %d", before.PolicyGen, after.PolicyGen)
	}
}

// ===== P2: 单源事务 trigger 注入回滚（设计 §3.1 / §5.1） =====

// 归档单源事务内 policy_gen 递增失败时，status/status_at/reason 必须
// 整笔回滚，不能留下「已归档但策略代次没变」的半提交状态。
func TestArchiveStaleSourceTxRollsBackWhenPolicyBumpFails(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{
		BaseURL: "https://quay.example/", Name: "q", RepoHost: "quay.io",
		DockerCap: 1, Status: "dead", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-30 * 24 * time.Hour).Unix()
	if _, err := st.db.Exec(`UPDATE sources SET status_at=? WHERE id=?`, old, id); err != nil {
		t.Fatal(err)
	}
	before, err := st.GetRealmPolicy(id, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	var ev0 int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM source_events WHERE source_id=? AND kind=?`,
		id, SourceEventPolicyChange).Scan(&ev0); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`CREATE TRIGGER fail_policy_bump_single BEFORE UPDATE ON source_realm_policy
		BEGIN SELECT RAISE(ABORT, 'inject policy bump'); END`); err != nil {
		t.Fatal(err)
	}
	beforeTS := time.Now().Add(-14 * 24 * time.Hour).Unix()
	now := time.Now().Unix()
	ok, err := st.ArchiveStaleSourceTx(id, beforeTS, now)
	if err == nil {
		t.Fatal("注入 policy bump 失败时 ArchiveStaleSourceTx 应失败")
	}
	if ok {
		t.Fatal("失败时 ok 必须为 false")
	}
	s, err := st.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	if s.Status == "archived" || s.StatusAt == now || s.StatusReason == "长时间不可用，自动归档" {
		t.Fatalf("归档失败后 status/status_at/reason 应原样回滚：%+v", s)
	}
	if s.Status != "dead" || s.StatusAt != old {
		t.Fatalf("归档失败后应保持 dead + 旧 status_at：%+v", s)
	}
	after, err := st.GetRealmPolicy(id, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if after.PolicyGen != before.PolicyGen {
		t.Fatalf("归档失败后 policy_gen 应不变：%d -> %d", before.PolicyGen, after.PolicyGen)
	}
	var ev1 int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM source_events WHERE source_id=? AND kind=?`,
		id, SourceEventPolicyChange).Scan(&ev1); err != nil {
		t.Fatal(err)
	}
	if ev1 != ev0 {
		t.Fatalf("归档失败后审计事件应回滚：%d -> %d", ev0, ev1)
	}
}

// 归档单源事务内审计事件写入失败时，status 与 policy_gen 必须一起回滚。
func TestArchiveStaleSourceTxRollsBackWhenAuditFails(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{
		BaseURL: "https://quay.example/", Name: "q", RepoHost: "quay.io",
		DockerCap: 1, Status: "blocked", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-30 * 24 * time.Hour).Unix()
	if _, err := st.db.Exec(`UPDATE sources SET status_at=? WHERE id=?`, old, id); err != nil {
		t.Fatal(err)
	}
	pol, err := st.GetRealmPolicy(id, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`CREATE TRIGGER fail_audit_single BEFORE INSERT ON source_events
		BEGIN SELECT RAISE(ABORT, 'inject audit'); END`); err != nil {
		t.Fatal(err)
	}
	ok, err := st.ArchiveStaleSourceTx(id, time.Now().Add(-14*24*time.Hour).Unix(), time.Now().Unix())
	if err == nil || ok {
		t.Fatalf("注入审计失败时 ArchiveStaleSourceTx 应失败：ok=%v err=%v", ok, err)
	}
	s, err := st.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != "blocked" || s.StatusAt != old {
		t.Fatalf("审计失败后 status/status_at 应回滚：%+v", s)
	}
	after, err := st.GetRealmPolicy(id, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if after.PolicyGen != pol.PolicyGen {
		t.Fatalf("审计失败后 policy_gen 应不变：%d -> %d", pol.PolicyGen, after.PolicyGen)
	}
}

// 清理单源事务内删审计事件失败时，源与所有附属行必须一起回滚。
func TestCleanupArchivedSourceTxRollsBackWhenPolicyDeleteFails(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{
		BaseURL: "https://quay.example/", Name: "q", RepoHost: "quay.io",
		DockerCap: 1, Status: "archived", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-400 * 24 * time.Hour).Unix()
	if _, err := st.db.Exec(`UPDATE sources SET status_at=? WHERE id=?`, old, id); err != nil {
		t.Fatal(err)
	}
	if err := st.AddCheck(Check{SourceID: id, Kind: "docker", Tier: 2, OK: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`CREATE TRIGGER fail_policy_delete_single BEFORE DELETE ON source_realm_policy
		BEGIN SELECT RAISE(ABORT, 'inject policy delete'); END`); err != nil {
		t.Fatal(err)
	}
	ok, err := st.CleanupArchivedSourceTx(id, time.Now().Add(-180*24*time.Hour).Unix())
	if err == nil || ok {
		t.Fatalf("注入删策略失败时 CleanupArchivedSourceTx 应失败：ok=%v err=%v", ok, err)
	}
	var n int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM sources WHERE id=?`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("清理失败后源应保留，实际 %d 条", n)
	}
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM source_realm_policy WHERE endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=?) AND host='quay.io'`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("清理失败后策略应保留，实际 %d 条", n)
	}
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM checks WHERE source_id=?`, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("清理失败后 checks 应保留，实际 %d 条", n)
	}
}
