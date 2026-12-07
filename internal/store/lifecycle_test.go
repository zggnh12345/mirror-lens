package store

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

func openLifecycle(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func addLifecycleSource(t *testing.T, st *Store, name, status string, enabled bool) int64 {
	t.Helper()
	id, err := st.AddSource(Source{
		Name: name, BaseURL: "https://" + name + ".example", Status: status, Enabled: enabled,
		DockerCap: CapYes, GithubCap: CapNo,
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// status_at 只在状态真的变化时更新：否则常年 dead 的源每轮探测都把
// 「坏了多久」清零，永远到不了归档条件。
func TestSetStatusWhyKeepsTransitionTime(t *testing.T) {
	st := openLifecycle(t)
	id := addLifecycleSource(t, st, "a", "usable", true)

	if err := st.SetStatusWhy(id, "dead", "连续 3 次探测失败"); err != nil {
		t.Fatal(err)
	}
	s, err := st.GetSource(id)
	if err != nil {
		t.Fatal(err)
	}
	if s.StatusAt == 0 || s.StatusReason != "连续 3 次探测失败" {
		t.Fatalf("状态切换要记时间和原因，实际 %+v", s)
	}
	first := s.StatusAt

	time.Sleep(1100 * time.Millisecond) // unix 秒级精度
	if err := st.SetStatusWhy(id, "dead", "又失败一次"); err != nil {
		t.Fatal(err)
	}
	s, _ = st.GetSource(id)
	if s.StatusAt != first {
		t.Fatalf("状态没变不该动 status_at：%d → %d", first, s.StatusAt)
	}
	if s.StatusReason != "连续 3 次探测失败" {
		t.Fatalf("状态没变不该改原因，实际 %q", s.StatusReason)
	}

	if err := st.SetStatusWhy(id, "usable", ""); err != nil {
		t.Fatal(err)
	}
	s, _ = st.GetSource(id)
	if s.StatusAt <= first {
		t.Fatalf("状态变了要刷新 status_at：%d → %d", first, s.StatusAt)
	}
	if s.StatusReason != "" {
		t.Fatalf("恢复可用要清空原因，实际 %q", s.StatusReason)
	}
}

func TestArchiveStaleOnlyOldDeadOrBlocked(t *testing.T) {
	st := openLifecycle(t)
	oldDead := addLifecycleSource(t, st, "old-dead", "dead", true)
	freshDead := addLifecycleSource(t, st, "fresh-dead", "dead", true)
	oldBlocked := addLifecycleSource(t, st, "old-blocked", "blocked", true)
	oldUsable := addLifecycleSource(t, st, "old-usable", "usable", true)
	oldDisabled := addLifecycleSource(t, st, "old-disabled", "dead", false)

	old := time.Now().Add(-30 * 24 * time.Hour).Unix()
	fresh := time.Now().Add(-time.Hour).Unix()
	for id, at := range map[int64]int64{
		oldDead: old, oldBlocked: old, oldUsable: old, oldDisabled: old, freshDead: fresh,
	} {
		if _, err := st.db.Exec(`UPDATE sources SET status_at=? WHERE id=?`, at, id); err != nil {
			t.Fatal(err)
		}
	}

	n, err := st.ArchiveStale(time.Now().Add(-14 * 24 * time.Hour).Unix())
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("只该归档 old-dead 和 old-blocked，实际 %d", n)
	}
	want := map[int64]string{
		oldDead: "archived", oldBlocked: "archived",
		freshDead: "dead", oldUsable: "usable", oldDisabled: "dead",
	}
	for id, w := range want {
		s, err := st.GetSource(id)
		if err != nil {
			t.Fatal(err)
		}
		if s.Status != w {
			t.Fatalf("源 %d 状态应为 %s，实际 %s", id, w, s.Status)
		}
	}
}

func TestCleanupArchivedDeletesOnlyArchived(t *testing.T) {
	st := openLifecycle(t)
	gone := addLifecycleSource(t, st, "gone", "archived", true)
	keep := addLifecycleSource(t, st, "keep", "archived", true)
	dead := addLifecycleSource(t, st, "dead", "dead", true)

	old := time.Now().Add(-400 * 24 * time.Hour).Unix()
	recent := time.Now().Add(-time.Hour).Unix()
	if _, err := st.db.Exec(`UPDATE sources SET status_at=? WHERE id IN (?,?)`, old, gone, dead); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`UPDATE sources SET status_at=? WHERE id=?`, recent, keep); err != nil {
		t.Fatal(err)
	}
	// 检测记录和调度事件要跟着删，不能留孤儿。
	if err := st.AddCheck(Check{SourceID: gone, Kind: "docker", Tier: 2, OK: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`INSERT INTO source_events(source_id,kind,ts,ok,ms,code) VALUES(?,?,?,?,?,?)`,
		gone, "docker", time.Now().Unix(), 1, 10, 200); err != nil {
		t.Fatal(err)
	}

	n, err := st.CleanupArchived(time.Now().Add(-180 * 24 * time.Hour).Unix())
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("只该删 gone，实际 %d", n)
	}
	if _, err := st.GetSource(gone); err == nil {
		t.Fatal("gone 应该已被删除")
	}
	var checks, events int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM checks WHERE source_id=?`, gone).Scan(&checks); err != nil {
		t.Fatal(err)
	}
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM source_events WHERE source_id=?`, gone).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if checks != 0 || events != 0 {
		t.Fatalf("删源要连带清理记录：checks=%d events=%d", checks, events)
	}
	for _, id := range []int64{keep, dead} {
		if _, err := st.GetSource(id); err != nil {
			t.Fatalf("源 %d 不该被删: %v", id, err)
		}
	}
}

func TestEnabledSourcesSkipsArchived(t *testing.T) {
	st := openLifecycle(t)
	live := addLifecycleSource(t, st, "live", "usable", true)
	arch := addLifecycleSource(t, st, "arch", "archived", true)

	list, err := st.EnabledSources()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != live {
		t.Fatalf("归档源不该进探测列表，实际 %+v", list)
	}
	_ = arch
}

func TestConsecutiveClean(t *testing.T) {
	st := openLifecycle(t)
	id := addLifecycleSource(t, st, "c", "blocked", true)

	// 最近两次干净、再往前一次是脏的 → 2。
	// ts 显式递增，别让同一秒内的插入顺序决定结论。
	for i, c := range []struct {
		ok       bool
		digestOK int
	}{{true, 0}, {true, 1}, {true, 1}} {
		if err := st.AddCheck(Check{SourceID: id, Kind: "docker", Tier: 2, OK: c.ok, DigestOK: c.digestOK, TS: 1000 + int64(i)}); err != nil {
			t.Fatal(err)
		}
	}
	if n := st.ConsecutiveClean(id, "docker"); n != 2 {
		t.Fatalf("应为 2，实际 %d", n)
	}
	// L1 探测不算证据
	if err := st.AddCheck(Check{SourceID: id, Kind: "docker", Tier: 1, OK: true, DigestOK: 1, TS: 2000}); err != nil {
		t.Fatal(err)
	}
	if n := st.ConsecutiveClean(id, "docker"); n != 2 {
		t.Fatalf("tier1 不该计入，实际 %d", n)
	}
}

// ===== P2: 候选查询与单源事务（设计 §3.1） =====

func TestArchiveStaleCandidatesOnlyOldDeadOrBlocked(t *testing.T) {
	st := openLifecycle(t)
	oldDead := addLifecycleSource(t, st, "old-dead", "dead", true)
	freshDead := addLifecycleSource(t, st, "fresh-dead", "dead", true)
	oldBlocked := addLifecycleSource(t, st, "old-blocked", "blocked", true)
	oldUsable := addLifecycleSource(t, st, "old-usable", "usable", true)
	oldDisabled := addLifecycleSource(t, st, "old-disabled", "dead", false)
	oldArchived := addLifecycleSource(t, st, "old-archived", "archived", true)

	old := time.Now().Add(-30 * 24 * time.Hour).Unix()
	fresh := time.Now().Add(-time.Hour).Unix()
	for id, at := range map[int64]int64{
		oldDead: old, oldBlocked: old, oldUsable: old, oldDisabled: old,
		oldArchived: old, freshDead: fresh,
	} {
		if _, err := st.db.Exec(`UPDATE sources SET status_at=? WHERE id=?`, at, id); err != nil {
			t.Fatal(err)
		}
	}
	before := time.Now().Add(-14 * 24 * time.Hour).Unix()
	ids, err := st.ArchiveStaleCandidates(before)
	if err != nil {
		t.Fatal(err)
	}
	// 候选查询必须只读：调用前后所有源状态不变。
	if len(ids) != 2 || ids[0] != oldDead || ids[1] != oldBlocked {
		t.Fatalf("候选应只有 old-dead(%d) 与 old-blocked(%d)，实际 %v", oldDead, oldBlocked, ids)
	}
	for _, id := range ids {
		s, err := st.GetSource(id)
		if err != nil {
			t.Fatal(err)
		}
		if s.Status == "archived" {
			t.Fatalf("候选查询不应改状态：源 %d 被归档", id)
		}
	}
}

func TestCleanupArchivedCandidatesOnlyOldArchived(t *testing.T) {
	st := openLifecycle(t)
	oldArchived := addLifecycleSource(t, st, "old-archived", "archived", true)
	freshArchived := addLifecycleSource(t, st, "fresh-archived", "archived", true)
	oldDead := addLifecycleSource(t, st, "old-dead", "dead", true)
	zeroAt := addLifecycleSource(t, st, "zero-at", "archived", true)

	old := time.Now().Add(-400 * 24 * time.Hour).Unix()
	fresh := time.Now().Add(-time.Hour).Unix()
	for id, at := range map[int64]int64{oldArchived: old, oldDead: old, zeroAt: 0} {
		if _, err := st.db.Exec(`UPDATE sources SET status_at=? WHERE id=?`, at, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.db.Exec(`UPDATE sources SET status_at=? WHERE id=?`, fresh, freshArchived); err != nil {
		t.Fatal(err)
	}
	before := time.Now().Add(-180 * 24 * time.Hour).Unix()
	ids, err := st.CleanupArchivedCandidates(before)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != oldArchived {
		t.Fatalf("候选应只有 old-archived(%d)，实际 %v", oldArchived, ids)
	}
	if _, err := st.GetSource(oldArchived); err != nil {
		t.Fatalf("候选查询不应删源: %v", err)
	}
}

func TestArchiveStaleSourceTxRechecksInsideTransaction(t *testing.T) {
	st := openLifecycle(t)
	oldDead := addLifecycleSource(t, st, "old-dead", "dead", true)
	freshDead := addLifecycleSource(t, st, "fresh-dead", "dead", true)
	oldUsable := addLifecycleSource(t, st, "old-usable", "usable", true)
	oldDisabled := addLifecycleSource(t, st, "old-disabled", "dead", false)
	oldArchived := addLifecycleSource(t, st, "old-archived", "archived", true)

	old := time.Now().Add(-30 * 24 * time.Hour).Unix()
	fresh := time.Now().Add(-time.Hour).Unix()
	for id, at := range map[int64]int64{
		oldDead: old, oldUsable: old, oldDisabled: old, oldArchived: old, freshDead: fresh,
	} {
		if _, err := st.db.Exec(`UPDATE sources SET status_at=? WHERE id=?`, at, id); err != nil {
			t.Fatal(err)
		}
	}
	before := time.Now().Add(-14 * 24 * time.Hour).Unix()
	now := time.Now().Unix()

	// 合法源归档成功：status_at 被刷新为 now，policy_gen+1，审计 +1。
	pol, err := st.GetRealmPolicy(oldDead, "docker.io")
	if err != nil {
		t.Fatal(err)
	}
	gen0 := pol.PolicyGen
	var ev0 int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM source_events WHERE source_id=? AND kind=?`,
		oldDead, SourceEventPolicyChange).Scan(&ev0); err != nil {
		t.Fatal(err)
	}
	ok, err := st.ArchiveStaleSourceTx(oldDead, before, now)
	if err != nil || !ok {
		t.Fatalf("合法源应归档成功：ok=%v err=%v", ok, err)
	}
	s, err := st.GetSource(oldDead)
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != "archived" || s.StatusAt != now || s.StatusReason != "长时间不可用，自动归档" {
		t.Fatalf("归档结果不符：%+v", s)
	}
	// R0.26 §3.8：归档 Node 的策略读接口必须 404；gen 增长直接查持久行。
	if _, err := st.GetRealmPolicy(oldDead, "docker.io"); !errors.Is(err, v2auth.ErrPolicyMissing) {
		t.Fatalf("归档 Node 不得再读策略，得到 %v", err)
	}
	var gen1 int64
	if err := st.db.QueryRow(`SELECT MAX(p.policy_gen) FROM source_realm_policy p
		JOIN source_endpoints e ON e.id=p.endpoint_id
		WHERE e.node_id=? AND p.host='docker.io'`, oldDead).Scan(&gen1); err != nil {
		t.Fatal(err)
	}
	if gen1 != gen0+1 {
		t.Fatalf("policy_gen 应 +1：%d -> %d", gen0, gen1)
	}
	var ev1 int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM source_events WHERE source_id=? AND kind=?`,
		oldDead, SourceEventPolicyChange).Scan(&ev1); err != nil {
		t.Fatal(err)
	}
	if ev1 != ev0+1 {
		t.Fatalf("审计事件应 +1：%d -> %d", ev0, ev1)
	}

	// 事务内复核：新鲜 dead / usable / disabled / 已归档 都必须拒绝。
	for _, id := range []int64{freshDead, oldUsable, oldDisabled, oldArchived} {
		ok, err := st.ArchiveStaleSourceTx(id, before, now)
		if err != nil || ok {
			t.Fatalf("源 %d 应被事务内复核拒绝：ok=%v err=%v", id, ok, err)
		}
		s, err := st.GetSource(id)
		if err != nil {
			t.Fatal(err)
		}
		want := map[int64]string{freshDead: "dead", oldUsable: "usable", oldDisabled: "dead", oldArchived: "archived"}[id]
		if s.Status != want {
			t.Fatalf("源 %d 被错误改动：want %s got %s", id, want, s.Status)
		}
	}
}

func TestArchiveStaleSourceTxDoesNotTouchCapsHealthRecovery(t *testing.T) {
	st := openLifecycle(t)
	id, err := st.AddSource(Source{
		BaseURL: "https://q.example/", Name: "q", RepoHost: "quay.io",
		DockerCap: CapYes, Status: "dead", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-30 * 24 * time.Hour).Unix()
	if _, err := st.db.Exec(`UPDATE sources SET status_at=? WHERE id=?`, old, id); err != nil {
		t.Fatal(err)
	}
	// 写入健康证据与恢复代次，归档后这些附属表必须原样不动。
	if _, err := st.db.Exec(`INSERT INTO source_health(source_id,family,fails,last_at) VALUES(?,'registry',2,12345)`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`INSERT INTO source_health_scope(source_id,family,scope,gen,fails,last_at)
		VALUES(?,'registry','quay.io',3,1,12345)`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`UPDATE registry_host_recovery SET gen=9, state='recovering' WHERE source_id=?`, id); err != nil {
		t.Fatal(err)
	}

	var capsBefore, healthBefore, scopeBefore, recoveryBefore int
	for _, c := range []struct {
		q string
		n *int
	}{
		{`SELECT COUNT(*) FROM source_host_caps WHERE source_id=?`, &capsBefore},
		{`SELECT COUNT(*) FROM source_health WHERE source_id=?`, &healthBefore},
		{`SELECT COUNT(*) FROM source_health_scope WHERE source_id=?`, &scopeBefore},
		{`SELECT COUNT(*) FROM registry_host_recovery WHERE source_id=?`, &recoveryBefore},
	} {
		if err := st.db.QueryRow(c.q, id).Scan(c.n); err != nil {
			t.Fatal(err)
		}
	}
	before := time.Now().Add(-14 * 24 * time.Hour).Unix()
	ok, err := st.ArchiveStaleSourceTx(id, before, time.Now().Unix())
	if err != nil || !ok {
		t.Fatalf("归档失败：ok=%v err=%v", ok, err)
	}
	for _, c := range []struct {
		q    string
		want int
	}{
		{`SELECT COUNT(*) FROM source_host_caps WHERE source_id=?`, capsBefore},
		{`SELECT COUNT(*) FROM source_health WHERE source_id=?`, healthBefore},
		{`SELECT COUNT(*) FROM source_health_scope WHERE source_id=?`, scopeBefore},
		{`SELECT COUNT(*) FROM registry_host_recovery WHERE source_id=?`, recoveryBefore},
	} {
		var got int
		if err := st.db.QueryRow(c.q, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Fatalf("归档不应触碰附属表 %q：%d -> %d", c.q, c.want, got)
		}
	}
	var gen int
	if err := st.db.QueryRow(`SELECT gen FROM registry_host_recovery WHERE source_id=?`, id).Scan(&gen); err != nil {
		t.Fatal(err)
	}
	if gen != 9 {
		t.Fatalf("恢复代次应不变：got %d want 9", gen)
	}
}

func TestCleanupArchivedSourceTxRechecksStatusAndStatusAt(t *testing.T) {
	st := openLifecycle(t)
	oldArchived := addLifecycleSource(t, st, "old-archived", "archived", true)
	freshArchived := addLifecycleSource(t, st, "fresh-archived", "archived", true)
	oldDead := addLifecycleSource(t, st, "old-dead", "dead", true)
	zeroAt := addLifecycleSource(t, st, "zero-at", "archived", true)

	old := time.Now().Add(-400 * 24 * time.Hour).Unix()
	fresh := time.Now().Add(-time.Hour).Unix()
	for id, at := range map[int64]int64{oldArchived: old, oldDead: old, zeroAt: 0} {
		if _, err := st.db.Exec(`UPDATE sources SET status_at=? WHERE id=?`, at, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.db.Exec(`UPDATE sources SET status_at=? WHERE id=?`, fresh, freshArchived); err != nil {
		t.Fatal(err)
	}
	if err := st.AddCheck(Check{SourceID: oldArchived, Kind: "docker", Tier: 2, OK: true}); err != nil {
		t.Fatal(err)
	}
	before := time.Now().Add(-180 * 24 * time.Hour).Unix()

	// 新鲜 archived 必须因 status_at 条件被拒（R17-4 双条件）。
	ok, err := st.CleanupArchivedSourceTx(freshArchived, before)
	if err != nil || ok {
		t.Fatalf("新鲜归档源不应被清理：ok=%v err=%v", ok, err)
	}
	// 旧 dead 必须因 status 条件被拒。
	ok, err = st.CleanupArchivedSourceTx(oldDead, before)
	if err != nil || ok {
		t.Fatalf("非归档源不应被清理：ok=%v err=%v", ok, err)
	}
	// status_at=0 必须被拒。
	ok, err = st.CleanupArchivedSourceTx(zeroAt, before)
	if err != nil || ok {
		t.Fatalf("status_at=0 不应被清理：ok=%v err=%v", ok, err)
	}

	ok, err = st.CleanupArchivedSourceTx(oldArchived, before)
	if err != nil || !ok {
		t.Fatalf("过期归档源应被清理：ok=%v err=%v", ok, err)
	}
	if _, err := st.GetSource(oldArchived); err == nil {
		t.Fatal("过期归档源应已删除")
	}
	var checks int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM checks WHERE source_id=?`, oldArchived).Scan(&checks); err != nil {
		t.Fatal(err)
	}
	if checks != 0 {
		t.Fatalf("删源应连带清理 checks，残留 %d", checks)
	}
}

func TestCleanupArchivedRechecksStatusAtInsideTx(t *testing.T) {
	st := openLifecycle(t)
	keep := addLifecycleSource(t, st, "keep", "archived", true)
	old := time.Now().Add(-400 * 24 * time.Hour).Unix()
	fresh := time.Now().Add(-time.Hour).Unix()
	if _, err := st.db.Exec(`UPDATE sources SET status_at=? WHERE id=?`, fresh, keep); err != nil {
		t.Fatal(err)
	}
	// 候选查询（事务外）会看到 status='archived' 的 keep，但事务内
	// status_at 复核必须拒绝删除。先把它设成旧值让候选选出，随后在事务
	// 开始前把 status_at 改新——模拟读后写的窗口。
	if _, err := st.db.Exec(`UPDATE sources SET status_at=? WHERE id=?`, old, keep); err != nil {
		t.Fatal(err)
	}
	before := time.Now().Add(-180 * 24 * time.Hour).Unix()
	ids, err := st.CleanupArchivedCandidates(before)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != keep {
		t.Fatalf("候选应包含 keep，实际 %v", ids)
	}
	// 模拟窗口：候选查询后 status_at 被刷新为近期（例如 Restore 后再归档）。
	if _, err := st.db.Exec(`UPDATE sources SET status_at=? WHERE id=?`, fresh, keep); err != nil {
		t.Fatal(err)
	}
	n, err := st.CleanupArchived(before)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("事务内 status_at 复核应拒绝删除，实际删了 %d 条", n)
	}
	if _, err := st.GetSource(keep); err != nil {
		t.Fatalf("源应保留: %v", err)
	}
}
