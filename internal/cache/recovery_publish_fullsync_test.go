package cache

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRecoveryPublishFullSyncAfterChmod(t *testing.T) {
	s := newRecoveryStore(t)
	sess := newRecoverySession(t, s, testID())
	defer sess.Release()
	if err := sess.Begin(5); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	dataCalls := 0
	s.recoveryHooks.dataSync = func(f *os.File) error { dataCalls++; return nil }
	if err := sess.Checkpoint(recoveryMetaFor(testID(), "", 5, 5, 1)); err != nil {
		t.Fatal(err)
	}
	if dataCalls != 1 {
		t.Fatalf("checkpoint must retain fdatasync seam: %d", dataCalls)
	}
	boom := errors.New("full inode fsync failure")
	fullCalls := 0
	// metaSync is the full-file Sync seam (metadata JSON or chmod'ed part).
	s.recoveryHooks.metaSync = func(f *os.File) error {
		if f.Name() != sess.part {
			t.Fatalf("unexpected full sync: %s", f.Name())
		}
		fi, err := f.Stat()
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0444 {
			t.Fatalf("full sync before chmod: %o", fi.Mode().Perm())
		}
		fullCalls++
		return boom
	}
	dst := filepath.Join(s.Root(), "publish-test")
	if err := sess.Publish(dst, 5); !errors.Is(err, boom) {
		t.Fatalf("Publish did not propagate final full fsync: %v", err)
	}
	if fullCalls != 1 || dataCalls != 2 {
		t.Fatalf("sync calls full=%d data=%d", fullCalls, dataCalls)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatalf("published after failed full fsync: %v", err)
	}
}
