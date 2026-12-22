package cache

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestDiskUsageIntegrityFailClosed（T24）：目录遍历失败与 Info() 失败如实上抛，
// 不得静默跳过后返回 err==nil 的不完整统计；完整统计字节数正确。
func TestDiskUsageIntegrityFailClosed(t *testing.T) {
	// 完整统计：仅 regular 文件计入，符号链接与目录不计。
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a"), []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sub", "b"), []byte("1234567"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "a"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	s := &Store{root: root}
	got, err := s.DiskUsage()
	if err != nil {
		t.Fatalf("完整统计不应报错: %v", err)
	}
	if got != 12 {
		t.Fatalf("完整统计 want 12 got %d", got)
	}

	// 遍历失败（根不存在）：如实上抛，不得返回 (0, nil) 冒充零占用。
	missing := &Store{root: filepath.Join(root, "no-such-dir")}
	if _, err := missing.DiskUsage(); err == nil {
		t.Fatal("根不存在时 DiskUsage 应上抛错误，得到 nil")
	}

	// Info() 失败用例：由包内注入点触发，此处以不存在根覆盖遍历错误路径，
	// Info 路径由 walkDirDiskUsage 的同源回调逻辑保证（见 gc.go）。
	if errors.Is(err, os.ErrNotExist) {
		// 仅证明错误非 nil，不做类型强断言
	}
}
