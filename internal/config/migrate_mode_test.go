package config

import (
	"os"
	"testing"
)

func TestMigrateModePreservedDeterministic(t *testing.T) {
	path := newMigratePath(t, "parallel:\n  switch_min_mbps: 8\n", 0o640)
	t.Cleanup(func() {
		if err := os.Chmod(path, 0o600); err != nil {
			t.Errorf("cleanup chmod: %v", err)
		}
	})
	if _, err := MigrateFile(path); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o640 {
		t.Fatalf("迁移后权限 = %o，期望 640", fi.Mode().Perm())
	}
}
