package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/zggnh12345/mirror-lens/internal/store/schema"
)

func fileSHA(t *testing.T, path string) [32]byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return sha256.Sum256(b)
}

// snapshotDB 在迁移前保存一份字节副本，供迁移后与旧结构逐表比对。
// 同库原地迁移会改写目标文件，不能再拿原路径当“迁移前”基准。
func snapshotDB(t *testing.T, src string) string {
	t.Helper()
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "pre-migration-snapshot.db")
	if err := os.WriteFile(dst, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return dst
}

func assertNoLegacyTables(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=query_only(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND substr(name,1,6)='mlold_'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("迁移后残留 %d 张 mlold_* 表", n)
	}
}

func assertNoSidecars(t *testing.T, path string) {
	t.Helper()
	for _, suffix := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(path + suffix); !os.IsNotExist(err) {
			t.Fatalf("%s 不应存在 %s: %v", path, suffix, err)
		}
	}
}

func backupFiles(t *testing.T, dbPath string) []string {
	t.Helper()
	matches, err := filepath.Glob(dbPath + ".backup-*")
	if err != nil {
		t.Fatal(err)
	}
	return matches
}

// assertNoOutputOrStaging 仅用于仍采用 staging 发布的 upgrade356。
func assertNoOutputOrStaging(t *testing.T, out string) {
	t.Helper()
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("失败后仍存在目标: %v", err)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(out + suffix); !os.IsNotExist(err) {
			t.Fatalf("失败后仍存在目标 sidecar %s: %v", suffix, err)
		}
	}
	matches, err := filepath.Glob(out + ".tmp-*")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("失败后仍存在 staging: %v", matches)
	}
}

// C1：非空 -wal / -shm 必须在任何备份/写入之前拒绝。
func TestRejectDirtySidecars(t *testing.T) {
	for _, kind := range []struct {
		name, suffix string
	}{
		{"wal", "-wal"},
		{"shm", "-shm"},
	} {
		t.Run("migrate-"+kind.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "src.db")
			build355Fixture(t, src)
			if err := os.WriteFile(src+kind.suffix, []byte("dirty"), 0o600); err != nil {
				t.Fatal(err)
			}
			before := fileSHA(t, src)
			if err := runMigrate([]string{"--db", src, "--baseline", "3.5.5"}); err == nil {
				t.Fatal("非空 sidecar 时迁移应失败")
			}
			if fileSHA(t, src) != before {
				t.Fatal("拒绝路径修改了源文件")
			}
			if b, err := os.ReadFile(src + kind.suffix); err != nil || string(b) != "dirty" {
				t.Fatalf("拒绝路径改动了输入 sidecar: %q err=%v", b, err)
			}
			if got := backupFiles(t, src); len(got) != 0 {
				t.Fatalf("拒绝路径不应生成备份: %v", got)
			}
		})
		t.Run("upgrade-"+kind.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "src.db")
			build356Fixture(t, src)
			if err := os.WriteFile(src+kind.suffix, []byte("dirty"), 0o600); err != nil {
				t.Fatal(err)
			}
			before := fileSHA(t, src)
			out := filepath.Join(t.TempDir(), "out.db")
			if err := runUpgrade356([]string{"--in", src, "--out", out}); err == nil {
				t.Fatal("非空 sidecar 时升级应失败")
			}
			assertNoOutputOrStaging(t, out)
			if fileSHA(t, src) != before {
				t.Fatal("拒绝路径修改了源文件")
			}
			if b, err := os.ReadFile(src + kind.suffix); err != nil || string(b) != "dirty" {
				t.Fatalf("拒绝路径改动了输入 sidecar: %q err=%v", b, err)
			}
		})
	}
}

// C2：迁移成功后目标库不得留下 -wal/-shm、mlold_* 或 tmp 名；upgrade356 的
// staging 收尾语义保持不变。
func TestStagingHasNoWALOrSHM(t *testing.T) {
	t.Run("migrate-355", func(t *testing.T) {
		src := filepath.Join(t.TempDir(), "src.db")
		build355Fixture(t, src)
		if err := runMigrate([]string{"--db", src, "--baseline", "3.5.5"}); err != nil {
			t.Fatal(err)
		}
		assertNoSidecars(t, src)
		assertNoLegacyTables(t, src)
		matches, err := filepath.Glob(src + ".tmp-*")
		if err != nil {
			t.Fatal(err)
		}
		if len(matches) != 0 {
			t.Fatalf("成功后仍残留 staging: %v", matches)
		}
	})
	t.Run("upgrade-356", func(t *testing.T) {
		src := filepath.Join(t.TempDir(), "src.db")
		build356Fixture(t, src)
		out := filepath.Join(t.TempDir(), "out.db")
		if err := runUpgrade356([]string{"--in", src, "--out", out}); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(out); err != nil {
			t.Fatalf("目标不存在: %v", err)
		}
		assertNoSidecars(t, out)
		assertNoSidecars(t, src)
		matches, err := filepath.Glob(out + ".tmp-*")
		if err != nil {
			t.Fatal(err)
		}
		if len(matches) != 0 {
			t.Fatalf("成功后仍残留 staging: %v", matches)
		}
	})
}

// C3：硬链接发布必须具备真正的 no-clobber 语义（upgrade356 仍在用）。
func TestPublishNoClobber(t *testing.T) {
	dir := t.TempDir()
	tmp := filepath.Join(dir, "tmp.db")
	out := filepath.Join(dir, "out.db")
	if err := os.WriteFile(tmp, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := publishNoClobber(tmp, out); err == nil {
		t.Fatal("目标已存在时必须拒绝发布")
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "old" {
		t.Fatalf("发布失败覆盖了已有目标: %q", got)
	}
	if err := os.Remove(out); err != nil {
		t.Fatal(err)
	}
	if err := publishNoClobber(tmp, out); err != nil {
		t.Fatal(err)
	}
	got, err = os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new" {
		t.Fatalf("发布内容错误: %q", got)
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Fatalf("发布成功后 staging 应删除: %v", err)
	}
}

// C4：提交、校验、发布阶段故障都必须清理 staging、保留源文件。
func TestUpgradeStageFailuresCleanStaging(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(func() error)
	}{
		{"commit", func(f func() error) {
			upgradeCommitHook = func(*sql.Tx) error { return f() }
		}},
		{"verify", func(f func() error) {
			targetVerifyHook = func(*sql.DB) error { return f() }
		}},
		{"publish", func(f func() error) {
			targetPublishHook = func() error { return f() }
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "src.db")
			build356Fixture(t, src)
			before := fileSHA(t, src)
			out := filepath.Join(t.TempDir(), "out.db")
			tc.set(func() error { return errors.New("injected " + tc.name) })
			err := runUpgrade356([]string{"--in", src, "--out", out})
			upgradeCommitHook = nil
			targetVerifyHook = nil
			targetPublishHook = nil
			if err == nil {
				t.Fatalf("%s 故障未返回错误", tc.name)
			}
			assertNoOutputOrStaging(t, out)
			if fileSHA(t, src) != before {
				t.Fatalf("%s 故障修改了源文件", tc.name)
			}
		})
	}
}

// runMigrate 的注入点在唯一事务内触发：任意失败都必须 ROLLBACK，
// 原库保持旧版本可打开、无 mlold_* 残留，备份保留。
func TestMigrateStageFailuresCleanStaging(t *testing.T) {
	for _, tc := range []struct {
		name string
		set  func(func() error)
	}{
		{"copy", func(f func() error) {
			copyAllHook = func() error { return f() }
		}},
		{"policy", func(f func() error) {
			backfillPolicyHook = func() error { return f() }
		}},
		{"commit", func(f func() error) {
			commitHook = func(*sql.Tx) error { return f() }
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "src.db")
			build355Fixture(t, src)
			tc.set(func() error { return errors.New("injected " + tc.name) })
			defer func() {
				copyAllHook = nil
				backfillPolicyHook = nil
				commitHook = nil
			}()
			if err := runMigrate([]string{"--db", src, "--baseline", "3.5.5"}); err == nil {
				t.Fatalf("%s 故障未返回错误", tc.name)
			}
			assertNoLegacyTables(t, src)
			if got := backupFiles(t, src); len(got) != 1 {
				t.Fatalf("%s 故障后应保留 1 份备份，实际 %v", tc.name, got)
			}
			db, err := sql.Open("sqlite", "file:"+src+"?mode=ro&_pragma=query_only(1)")
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			h, err := schema.Hash(db)
			if err != nil {
				t.Fatalf("失败后原库不可读: %v", err)
			}
			if h != inputSchemaFingerprints["3.5.5"] {
				t.Fatalf("%s 故障后原库结构已变: %s", tc.name, h)
			}
			var ver string
			if err := db.QueryRow(`SELECT schema_version FROM schema_meta`).Scan(&ver); err != nil {
				t.Fatal(err)
			}
			if ver != "3.5.5" {
				t.Fatalf("%s 故障后版本=%q，期望 3.5.5", tc.name, ver)
			}
		})
	}
}

// --policy-report 必须落一份完整 JSON；写失败时不能反转已提交的迁移结果。
func TestMigrateWritesPolicyReport(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src.db")
	build355Fixture(t, src)
	report := filepath.Join(t.TempDir(), "policy.json")
	if err := runMigrate([]string{"--db", src, "--baseline", "3.5.5", "--policy-report", report}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(report)
	if err != nil {
		t.Fatalf("策略报告未生成: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("策略报告不是完整 JSON: %v", err)
	}
	if got["ok"] != true {
		t.Fatalf("策略报告内容异常: %v", got)
	}

	// 报告路径不可写时，迁移已经提交，不能因为报告失败报迁移失败。
	badSrc := filepath.Join(t.TempDir(), "bad-src.db")
	build355Fixture(t, badSrc)
	badReport := filepath.Join(t.TempDir(), "no-such-dir", "policy.json")
	if err := runMigrate([]string{"--db", badSrc, "--baseline", "3.5.5", "--policy-report", badReport}); err != nil {
		t.Fatalf("报告写失败不应反转已提交的迁移: %v", err)
	}
	db, err := sql.Open("sqlite", "file:"+badSrc+"?mode=ro&_pragma=query_only(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := schema.Verify(db); err != nil {
		t.Fatalf("报告写失败时迁移仍应完成: %v", err)
	}
}
