package main

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store/schema"
)

// T115 原子可见性等价证据（3.5.26→3.5.27）：
//
// 冻结模型要求 DDL、数据转换、索引/约束重建、schema_meta 更新全部在同一个
// BEGIN IMMEDIATE 事务内。这里在提交前注入故障，证明：
//   - 事务内已完成的重命名/DDL/复制/回填全部随 ROLLBACK 消失；
//   - 外部重新打开库仍只见 3.5.26（结构指纹与版本都未变）；
//   - 无 mlold_* 残留；
//   - VACUUM INTO 备份保留，可用于回滚。
func TestT115_Migrate3526AtomicVisibility(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src-3.5.26.db")
	build3526Fixture(t, src)

	commitHook = func(*sql.Tx) error { return errors.New("injected pre-commit failure") }
	err := runMigrate([]string{"--db", src, "--baseline", "3.5.26"})
	commitHook = nil
	if err == nil {
		t.Fatal("提交前故障注入未返回错误")
	}

	// 原库仍可打开，且仍是 3.5.26。
	db, err := sql.Open("sqlite", "file:"+src+"?mode=ro&_pragma=query_only(1)")
	if err != nil {
		t.Fatalf("原库丢失: %v", err)
	}
	defer db.Close()
	h, err := schema.Hash(db)
	if err != nil {
		t.Fatalf("原库不可读: %v", err)
	}
	if h != canonicalSameInputBaselines["3.5.26"] {
		t.Fatalf("提交前故障改变了原库结构: %s", h)
	}
	var ver string
	if err := db.QueryRow(`SELECT schema_version FROM schema_meta`).Scan(&ver); err != nil {
		t.Fatal(err)
	}
	if ver != "3.5.26" {
		t.Fatalf("提交前故障后版本=%q，期望 3.5.26", ver)
	}
	assertNoLegacyTables(t, src)
	if got := backupFiles(t, src); len(got) != 1 {
		t.Fatalf("失败后应保留 1 份备份，实际 %v", got)
	}
}
