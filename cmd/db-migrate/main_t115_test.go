package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// T115 原子可见性等价证据（3.5.26→3.5.27）：
//
// 规格字面上要求「DDL、数据转换、索引/约束重建、schema_meta 更新全部在
// 同一事务内」。本实现形态不同：在 staging 临时库内分步执行 DDL/copy/
// backfill/校验，最后通过 os.Link 原子发布到全新目标路径。规格要求的
// 可观察语义是「提交前外部只见旧版本」，由「源库只读 + staging 私有 +
// 硬链接原子发布」保证。本测试注入发布前故障，证明：
//   - 发布动作之前的任何失败都不会产生可见目标（out 不存在）；
//   - 源库字节完全不变（回滚路径）；
//   - 无 staging / sidecar 残留。
//
// 这是外部可见性的等效证据，不是把「多步 staging」伪装成「单事务」；
// 实现形态与规格文字的差异仍需设计裁定，台账保留 TO_VERIFY。
func TestT115_Migrate3526AtomicVisibility(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src-3.5.26.db")
	build3526Fixture(t, src)
	before := fileSHA(t, src)
	out := filepath.Join(dir, "out-3.5.27.db")

	// 在 publishNoClobber 之前注入故障：此时 DDL/copy/backfill 都已在 staging
	// 完成，但目标尚未发布。外部必须看不到任何新库。
	targetPublishHook = func() error { return errors.New("injected pre-publish failure") }
	err := runMigrate([]string{"--in", src, "--out", out, "--baseline", "3.5.26"})
	targetPublishHook = nil
	if err == nil {
		t.Fatal("发布前故障注入未返回错误")
	}
	// 目标与 staging/sidecar 都不存在（外部只见旧版本）。
	assertNoOutputOrStaging(t, out)
	// 源库字节不变。
	if fileSHA(t, src) != before {
		t.Fatal("发布前故障修改了源库文件")
	}
	// 旧库仍可读、仍是 3.5.26。
	if _, err := os.Stat(src); err != nil {
		t.Fatalf("源库丢失: %v", err)
	}
}
