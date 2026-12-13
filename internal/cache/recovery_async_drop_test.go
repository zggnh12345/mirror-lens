package cache

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRecoveryAsyncFailureDropStillCleans(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	defer sess.Release()
	if err := sess.Begin(10); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	// Leave a previously valid checkpoint which must not be reused next session.
	if err := sess.Checkpoint(recoveryMetaFor(id, "", 5, 10, 1)); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("async meta failure")
	s.recoveryHooks.metaSync = func(*os.File) error { return boom }
	if err := sess.CheckpointAsync(recoveryMetaFor(id, "", 5, 10, 1)); err != nil {
		t.Fatal(err)
	}
	if err := sess.WaitAsyncCheckpoint(); !errors.Is(err, boom) {
		t.Fatalf("wait: %v", err)
	}
	if err := sess.Drop(); !errors.Is(err, boom) {
		t.Fatalf("Drop must retain async error: %v", err)
	}
	for _, p := range []string{sess.meta, sess.part, sess.meta + ".tmp"} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("Drop left %s: %v", p, err)
		}
	}
	if err := sess.Publish(filepath.Join(s.Root(), "never"), 5); !errors.Is(err, boom) {
		t.Fatalf("Publish must fail closed: %v", err)
	}
	sess.Release()
	again := newRecoverySession(t, s, id)
	defer again.Release()
	m, r, err := again.Load(id)
	if r != nil {
		r.Close()
	}
	if err != nil || m != nil {
		t.Fatalf("next session loaded discarded state: %+v %v", m, err)
	}
}
