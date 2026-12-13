package cache

import (
	"errors"
	"os"
	"testing"
)

func TestRecoveryValidationErrorDoesNotPoisonSession(t *testing.T) {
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
	// meta have != real data length: pure argument validation, before any barrier.
	if err := sess.Checkpoint(recoveryMetaFor(id, "", 3, 10, 1)); err == nil {
		t.Fatal("mismatched Have must be rejected")
	}
	if _, err := sess.Append([]byte("world")); err != nil {
		t.Fatalf("validation error must not poison session: %v", err)
	}
	if err := sess.Checkpoint(recoveryMetaFor(id, "", 10, 10, 2)); err != nil {
		t.Fatalf("checkpoint after validation error must succeed: %v", err)
	}
}

func TestRecoveryDropRevocationFailurePreservesData(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	defer sess.Release()
	if err := sess.Begin(5); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := sess.Checkpoint(recoveryMetaFor(id, "", 5, 5, 1)); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("Drop directory EIO")
	s.recoveryHooks.dirSync = func(string) error { return boom }
	if err := sess.Drop(); !errors.Is(err, boom) {
		t.Fatalf("Drop must report revocation barrier failure: %v", err)
	}
	b, err := os.ReadFile(sess.part)
	if err != nil || string(b) != "hello" {
		t.Fatalf("failed Drop revocation destroyed data: %q %v", b, err)
	}
}

func TestRecoverySynchronousCheckpointIOFailureIsSticky(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	defer sess.Release()
	if err := sess.Begin(9); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("sync checkpoint EIO")
	s.recoveryHooks.metaSync = func(*os.File) error { return boom }
	if err := sess.Checkpoint(recoveryMetaFor(id, "", 5, 9, 1)); !errors.Is(err, boom) {
		t.Fatalf("initial error: %v", err)
	}
	s.recoveryHooks.metaSync = nil
	if _, err := sess.Append([]byte("x")); !errors.Is(err, boom) {
		t.Fatalf("Append must retain sync failure: %v", err)
	}
	if err := sess.Checkpoint(recoveryMetaFor(id, "", 5, 9, 1)); !errors.Is(err, boom) {
		t.Fatalf("Checkpoint must retain sync failure: %v", err)
	}
}

func TestRecoveryLoadReestablishesNamespaceDurability(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	if err := sess.Begin(9); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := sess.Checkpoint(recoveryMetaFor(id, "", 5, 9, 1)); err != nil {
		t.Fatal(err)
	}
	sess.Release()
	next := newRecoverySession(t, s, id)
	defer next.Release()
	boom := errors.New("Load directory EIO")
	s.recoveryHooks.dirSync = func(string) error { return boom }
	meta, reader, err := next.Load(id)
	if reader != nil {
		reader.Close()
	}
	if !errors.Is(err, boom) || meta != nil || reader != nil {
		t.Fatalf("Load must not grant recovered progress before namespace barrier: %+v reader=%v err=%v", meta, reader != nil, err)
	}
}

func TestRecoveryResetFailureCannotBypassRevocationAfterReacquire(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	defer sess.Release()
	if err := sess.Begin(9); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := sess.Checkpoint(recoveryMetaFor(id, "", 5, 9, 1)); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(sess.part)
	if err != nil {
		t.Fatal(err)
	}
	boom := errors.New("revocation directory EIO")
	s.recoveryHooks.dirSync = func(string) error { return boom }
	if err := sess.Reset(); !errors.Is(err, boom) {
		t.Fatalf("Reset must report revocation barrier failure: %v", err)
	}
	data, err := os.ReadFile(sess.part)
	if err != nil || string(data) != "hello" {
		t.Fatalf("failed revocation touched data: %q %v", data, err)
	}
	sess.Release()
	next := newRecoverySession(t, s, id)
	defer next.Release()
	if err := next.Begin(9); !errors.Is(err, boom) {
		t.Fatalf("missing meta after failed revocation must not bypass directory barrier: %v", err)
	}
	after, err := os.Stat(next.part)
	if err != nil || !os.SameFile(before, after) || after.Size() != 5 {
		t.Fatalf("reacquire replaced unrevoked data: %v", err)
	}
}
