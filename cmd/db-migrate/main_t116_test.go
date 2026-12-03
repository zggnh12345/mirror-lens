package main

import (
	"database/sql"
	"errors"
	"strings"
	"testing"
)

// T116：提交前完整性验证必须逐项生效。foreign_key_check、结构 hash、
// 行数/内容 hash 已有独立测试；本用例补页级损坏（PRAGMA integrity_check
// 非 ok）这一条无法用正常 SQL 构造的失败路径，证明失败会中止而不是放行。
func TestT116_IntegrityCheckFailureAborts(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	integrityCheckHook = func() error { return errors.New("injected page corruption") }
	defer func() { integrityCheckHook = nil }()

	err = checkIntegrity(db)
	if err == nil {
		t.Fatal("integrity_check 失败必须返回错误")
	}
	if !strings.Contains(err.Error(), "integrity_check") {
		t.Fatalf("错误应标明 integrity_check，实际 %v", err)
	}
}
