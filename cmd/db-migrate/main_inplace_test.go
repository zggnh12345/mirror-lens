package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store/schema"
)

func captureStdout(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	defer func() { os.Stdout = old }()
	runErr := fn()
	_ = w.Close()
	b, readErr := io.ReadAll(r)
	os.Stdout = old
	if readErr != nil {
		t.Fatal(readErr)
	}
	return string(b), runErr
}

func openRO(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=query_only(1)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// TestMigrateCLICompatAndDeprecatedOut 证明 --in 仍是 --db 的兼容别名，
// 而 --out 在创建任何输出前被明确拒绝。
func TestMigrateCLICompatAndDeprecatedOut(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src-3.5.5.db")
	build355Fixture(t, src)
	if err := runMigrate([]string{"--in", src, "--baseline", "3.5.5"}); err != nil {
		t.Fatalf("--in 兼容别名失败: %v", err)
	}
	db := openRO(t, src)
	if _, err := schema.Verify(db); err != nil {
		t.Fatalf("--in 迁移结果未通过校验: %v", err)
	}

	src2 := filepath.Join(t.TempDir(), "src2-3.5.5.db")
	build355Fixture(t, src2)
	out := filepath.Join(t.TempDir(), "must-not-exist.db")
	err := runMigrate([]string{"--in", src2, "--out", out, "--baseline", "3.5.5"})
	if err == nil || !strings.Contains(err.Error(), "已废弃") {
		t.Fatalf("--out 应被明确拒绝，实际 err=%v", err)
	}
	if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
		t.Fatalf("--out 拒绝路径创建了文件: %v", statErr)
	}
	if got, _ := filepath.Glob(src2 + ".backup-*"); len(got) != 0 {
		t.Fatalf("--out 拒绝路径创建了备份: %v", got)
	}
}

// TestT118_CommitErrorAfterCommitDetectsNewState 证明 COMMIT 返回错误不能直接
// 当成“未提交”：只要独立连接确认落盘是完整 3.5.27，就按已提交处理。
func TestT118_CommitErrorAfterCommitDetectsNewState(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src-3.5.26.db")
	build3526Fixture(t, src)

	commitMigrateTx = func(tx *sql.Tx) error {
		if err := tx.Commit(); err != nil {
			return err
		}
		return errors.New("injected error after real commit")
	}
	t.Cleanup(func() { commitMigrateTx = func(tx *sql.Tx) error { return tx.Commit() } })

	if err := runMigrate([]string{"--db", src, "--baseline", "3.5.26"}); err != nil {
		t.Fatalf("提交已落盘时应按成功处理，实际: %v", err)
	}
	db := openRO(t, src)
	if _, err := schema.Verify(db); err != nil {
		t.Fatalf("落盘结果不是 Canonical: %v", err)
	}
}

// TestT118_CommitErrorBeforeCommitKeepsOldState 证明真正的未提交错误会回到
// 旧版本，并明确告诉调用方可以重试。
func TestT118_CommitErrorBeforeCommitKeepsOldState(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src-3.5.26.db")
	build3526Fixture(t, src)

	commitMigrateTx = func(*sql.Tx) error { return errors.New("injected commit failure") }
	t.Cleanup(func() { commitMigrateTx = func(tx *sql.Tx) error { return tx.Commit() } })

	err := runMigrate([]string{"--db", src, "--baseline", "3.5.26"})
	if err == nil || !strings.Contains(err.Error(), "可安全重试") {
		t.Fatalf("未提交错误应提示可重试，实际 err=%v", err)
	}
	db := openRO(t, src)
	h, err := schema.Hash(db)
	if err != nil {
		t.Fatalf("失败后原库不可读: %v", err)
	}
	if h != canonicalSameInputBaselines["3.5.26"] {
		t.Fatalf("失败后结构 hash=%s，期望 3.5.26", h)
	}
	var ver string
	if err := db.QueryRow(`SELECT schema_version FROM schema_meta`).Scan(&ver); err != nil {
		t.Fatal(err)
	}
	if ver != "3.5.26" {
		t.Fatalf("失败后版本=%q，期望 3.5.26", ver)
	}
}

// TestT118_CommitUncertainStateFailsClosed 证明结构已提交但元数据不自洽时
// 必须判为不确定，不能报告成功，也不能建议直接重跑。
func TestT118_CommitUncertainStateFailsClosed(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src-3.5.26.db")
	build3526Fixture(t, src)

	commitMigrateTx = func(tx *sql.Tx) error {
		if err := tx.Commit(); err != nil {
			return err
		}
		// tx 已提交结束，不能再借用它；用独立连接篡改元数据，
		// 模拟“结构已落盘但 schema_meta 不自洽”的不确定状态。
		db, err := sql.Open("sqlite", "file:"+src+"?_pragma=busy_timeout(5000)")
		if err != nil {
			return err
		}
		defer db.Close()
		db.SetMaxOpenConns(1)
		if _, err := db.Exec(`UPDATE schema_meta SET schema_hash='tampered' WHERE id=1`); err != nil {
			return err
		}
		return errors.New("injected error after commit with bad metadata")
	}
	t.Cleanup(func() { commitMigrateTx = func(tx *sql.Tx) error { return tx.Commit() } })

	err := runMigrate([]string{"--db", src, "--baseline", "3.5.26"})
	if err == nil || !strings.Contains(err.Error(), "状态不确定") {
		t.Fatalf("元数据不自洽必须失败关闭，实际 err=%v", err)
	}
	if strings.Contains(err.Error(), "可安全重试") {
		t.Fatalf("状态不确定时不得建议直接重跑: %v", err)
	}
}

// TestInPlaceMigrationSingleTransaction 证明迁移只有一个提交点：
// 在 commitHook（COMMIT 之前）时，事务内已经能看到完整 Canonical 结构，
// 但另一个连接仍只能看到旧的 3.5.26 结构。
func TestInPlaceMigrationSingleTransaction(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src-3.5.26.db")
	build3526Fixture(t, src)

	var sawNewInTx, sawOldOutside bool
	commitHook = func(tx *sql.Tx) error {
		h, err := schema.HashTx(tx)
		if err != nil {
			return err
		}
		if h != schema.CanonicalSchemaHash {
			t.Fatalf("事务内结构 hash=%s，期望 Canonical=%s", h, schema.CanonicalSchemaHash)
		}
		sawNewInTx = true

		// 未提交的 DDL 对其它连接不可见：外部必须仍看到 3.5.26。
		outside := openRO(t, src)
		h2, err := schema.Hash(outside)
		if err != nil {
			return err
		}
		if h2 != canonicalSameInputBaselines["3.5.26"] {
			t.Fatalf("提交前外部连接看到了新结构: %s", h2)
		}
		var ver string
		if err := outside.QueryRow(`SELECT schema_version FROM schema_meta`).Scan(&ver); err != nil {
			return err
		}
		if ver != "3.5.26" {
			t.Fatalf("提交前外部连接看到版本 %q", ver)
		}
		sawOldOutside = true
		return nil
	}
	defer func() { commitHook = nil }()

	if err := runMigrate([]string{"--db", src, "--baseline", "3.5.26"}); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	if !sawNewInTx || !sawOldOutside {
		t.Fatalf("事务内/外可见性断言未执行: inTx=%v outside=%v", sawNewInTx, sawOldOutside)
	}
	db := openRO(t, src)
	if _, err := schema.Verify(db); err != nil {
		t.Fatalf("提交后校验失败: %v", err)
	}
}

// TestInPlaceFailureRollsBackOriginal 证明任意事务内错误都会回滚到旧版本。
func TestInPlaceFailureRollsBackOriginal(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src-3.5.26.db")
	build3526Fixture(t, src)

	copyAllHook = func() error { return errors.New("injected copy failure") }
	defer func() { copyAllHook = nil }()
	if err := runMigrate([]string{"--db", src, "--baseline", "3.5.26"}); err == nil {
		t.Fatal("copy 故障未返回错误")
	}

	db := openRO(t, src)
	h, err := schema.Hash(db)
	if err != nil {
		t.Fatalf("失败后原库不可读: %v", err)
	}
	if h != canonicalSameInputBaselines["3.5.26"] {
		t.Fatalf("失败后原库结构=%s，期望 3.5.26", h)
	}
	var ver, bl string
	if err := db.QueryRow(`SELECT schema_version, baseline_version FROM schema_meta`).Scan(&ver, &bl); err != nil {
		t.Fatal(err)
	}
	if ver != "3.5.26" {
		t.Fatalf("失败后版本=%q，期望 3.5.26", ver)
	}
	assertNoLegacyTables(t, src)

	backups := backupFiles(t, src)
	if len(backups) != 1 {
		t.Fatalf("失败后应保留 1 份备份，实际 %v", backups)
	}
	bdb := openRO(t, backups[0])
	bh, err := schema.Hash(bdb)
	if err != nil {
		t.Fatalf("备份不可读: %v", err)
	}
	if bh != canonicalSameInputBaselines["3.5.26"] {
		t.Fatalf("备份结构=%s，期望 3.5.26", bh)
	}
	var ok string
	if err := bdb.QueryRow(`PRAGMA integrity_check`).Scan(&ok); err != nil || ok != "ok" {
		t.Fatalf("备份 integrity_check=%q err=%v", ok, err)
	}
}

// TestInPlaceBackupCreated 证明迁移前生成 <db>.backup-<unix> 一致性备份，
// JSON 输出包含 backup 路径。
func TestInPlaceBackupCreated(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src-3.5.26.db")
	build3526Fixture(t, src)

	out, err := captureStdout(t, func() error {
		return runMigrate([]string{"--db", src, "--baseline", "3.5.26"})
	})
	if err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	var report map[string]any
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("迁移输出不是 JSON: %v\n%s", err, out)
	}
	backup, _ := report["backup"].(string)
	if backup == "" {
		t.Fatalf("JSON 输出缺少 backup: %s", out)
	}
	if !strings.HasPrefix(filepath.Base(backup), filepath.Base(src)+".backup-") {
		t.Fatalf("备份命名不符合 <db>.backup-<unix>: %s", backup)
	}
	if _, err := os.Stat(backup); err != nil {
		t.Fatalf("备份文件不存在: %v", err)
	}
	bdb := openRO(t, backup)
	h, err := schema.Hash(bdb)
	if err != nil {
		t.Fatal(err)
	}
	if h != canonicalSameInputBaselines["3.5.26"] {
		t.Fatalf("备份结构=%s，期望迁移前 3.5.26", h)
	}
	var ok string
	if err := bdb.QueryRow(`PRAGMA integrity_check`).Scan(&ok); err != nil || ok != "ok" {
		t.Fatalf("备份 integrity_check=%q err=%v", ok, err)
	}
	// 迁移后目标库本身也是 Canonical。
	db := openRO(t, src)
	if _, err := schema.Verify(db); err != nil {
		t.Fatal(err)
	}
}

// TestInPlaceIdempotent 证明已是 3.5.27 且 hash 匹配时不迁移、不重复备份。
func TestInPlaceIdempotent(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src-3.5.26.db")
	build3526Fixture(t, src)
	if err := runMigrate([]string{"--db", src, "--baseline", "3.5.26"}); err != nil {
		t.Fatalf("首次迁移失败: %v", err)
	}
	backups := backupFiles(t, src)
	if len(backups) != 1 {
		t.Fatalf("首次迁移应生成 1 份备份，实际 %v", backups)
	}
	before := fileSHA(t, src)

	out, err := captureStdout(t, func() error {
		return runMigrate([]string{"--db", src, "--baseline", "3.5.26"})
	})
	if err != nil {
		t.Fatalf("幂等重跑失败: %v", err)
	}
	var report map[string]any
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("幂等输出不是 JSON: %v\n%s", err, out)
	}
	if report["ok"] != true || report["already"] != true {
		t.Fatalf("幂等输出应为 ok=true already=true: %v", report)
	}
	if report["schema_hash"] != schema.CanonicalSchemaHash {
		t.Fatalf("幂等输出 hash 错误: %v", report["schema_hash"])
	}
	if got := backupFiles(t, src); len(got) != 1 {
		t.Fatalf("幂等重跑不应新增备份: %v", got)
	}
	if fileSHA(t, src) != before {
		t.Fatal("幂等重跑改写了数据库文件")
	}
}

// TestInPlaceForeignKeysRestored 证明提交后 PRAGMA foreign_keys 被重新启用
// 并实际生效（孤儿行被拒绝）。
func TestInPlaceForeignKeysRestored(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src-3.5.26.db")
	build3526Fixture(t, src)

	var observed int = -1
	postCommitFKHook = func(v int) { observed = v }
	defer func() { postCommitFKHook = nil }()
	if err := runMigrate([]string{"--db", src, "--baseline", "3.5.26"}); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	if observed != 1 {
		t.Fatalf("提交后 foreign_keys=%d，期望 1", observed)
	}

	db, err := sql.Open("sqlite", "file:"+src+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var fk int
	if err := db.QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil {
		t.Fatal(err)
	}
	if fk != 1 {
		t.Fatalf("重开库 foreign_keys=%d，期望 1", fk)
	}
	if _, err := db.Exec(`INSERT INTO checks(source_id,ts,tier,ok) VALUES(999999,1,1,1)`); err == nil {
		t.Fatal("外键未生效：孤儿 checks 行被接受")
	}
}
