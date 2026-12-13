package cache

import (
	"errors"
	"os"
	"testing"
)

func TestRecoveryAsyncFailureAppendFailsClosed(t *testing.T) {
	s := newRecoveryStore(t)
	sess := newRecoverySession(t, s, testID())
	defer sess.Release()
	if err := sess.Begin(10); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("sticky IO")
	s.recoveryHooks.dataSync = func(*os.File) error { return boom }
	if err := sess.CheckpointAsync(recoveryMetaFor(testID(), "", 5, 10, 1)); err != nil {
		t.Fatal(err)
	}
	if err := sess.WaitAsyncCheckpoint(); !errors.Is(err, boom) {
		t.Fatal(err)
	}
	if n, err := sess.Append([]byte("!")); n != 0 || !errors.Is(err, boom) {
		t.Fatalf("Append after failure: n=%d err=%v", n, err)
	}
	// Hash handoff must remain available after IO failure, before Drop.
	if _, err := sess.SnapshotDigestState(); err != nil {
		t.Fatalf("handoff unavailable: %v", err)
	}
}
