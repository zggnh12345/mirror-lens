package cache

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"testing"
)

func slotBytesAt(t *testing.T, path string, index int) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	start := index * recoverySlotBytes
	return b[start : start+recoverySlotBytes]
}

func TestRecoveryTornTargetSlotFallsBackToConfirmedSlot(t *testing.T) {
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
	good := append([]byte(nil), slotBytesAt(t, sess.meta, 0)...)
	// Corrupt only the target (index 1) slot's checksum region.
	b, _ := os.ReadFile(sess.meta)
	b[recoverySlotBytes+recoverySlotBytes-1] ^= 0xff
	os.WriteFile(sess.meta, b, 0o644)
	sess.Release()
	next := newRecoverySession(t, s, id)
	defer next.Release()
	m, r, err := next.Load(id)
	if r != nil {
		defer r.Close()
	}
	if err != nil || m == nil || m.Have != 5 {
		t.Fatalf("torn slot must fall back: %+v %v", m, err)
	}
	if !bytes.Equal(good[:8], b[:8]) {
		t.Fatal("confirmed slot was modified")
	}
}

func TestRecoveryConfirmedSlotTornAfterOverwriteStillRecovers(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	if err := sess.Begin(10); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := sess.Checkpoint(recoveryMetaFor(id, "", 5, 10, 1)); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("world")); err != nil {
		t.Fatal(err)
	}
	if err := sess.Checkpoint(recoveryMetaFor(id, "", 10, 10, 2)); err != nil {
		t.Fatal(err)
	}
	// Tear the newest confirmed slot (index 1); recovery must fall back to slot 0.
	b, _ := os.ReadFile(sess.meta)
	b[2*recoverySlotBytes-1] ^= 0xff
	os.WriteFile(sess.meta, b, 0o644)
	sess.Release()
	next := newRecoverySession(t, s, id)
	defer next.Release()
	m, r, err := next.Load(id)
	if r != nil {
		r.Close()
	}
	if err != nil || m == nil || m.Have != 5 {
		t.Fatalf("torn newest slot must fall back to confirmed: %+v %v", m, err)
	}
}

func TestRecoveryTwoConflictingCompleteSlotsRejected(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	if err := sess.Begin(10); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := sess.Checkpoint(recoveryMetaFor(id, "", 5, 10, 1)); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("world")); err != nil {
		t.Fatal(err)
	}
	if err := sess.Checkpoint(recoveryMetaFor(id, "", 10, 10, 2)); err != nil {
		t.Fatal(err)
	}
	// Make both slots complete and valid but with an identical seq and
	// different Have; the reader must refuse ambiguous selection.
	raw, _ := os.ReadFile(sess.meta)
	s0, _ := decodeRecoverySlot(raw[:recoverySlotBytes], 0, id)
	s1, _ := decodeRecoverySlot(raw[recoverySlotBytes:], 1, id)
	if s0 == nil || s1 == nil {
		t.Fatal("expected two complete slots before injection")
	}
	s0.seq = s1.seq
	b0, _ := encodeRecoverySlot(*s0)
	b1, _ := encodeRecoverySlot(*s1)
	container := make([]byte, recoveryContainerBytes)
	copy(container[:recoverySlotBytes], b0)
	copy(container[recoverySlotBytes:], b1)
	os.WriteFile(sess.meta, container, 0o644)
	sess.Release()
	next := newRecoverySession(t, s, id)
	defer next.Release()
	if _, _, err := next.Load(id); err == nil {
		t.Fatal("conflicting complete slots must fail closed")
	}
}

func TestRecoveryV1JSONIncrementalImport(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	if err := sess.Begin(10); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := sess.Checkpoint(recoveryMetaFor(id, "", 5, 10, 1)); err != nil {
		t.Fatal(err)
	}
	// Write the confirmed progress back as strict v1 JSON; next checkpoint must convert.
	m, err := ReadRecoveryMetaSnapshot(sess.meta, id)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(m)
	os.WriteFile(sess.meta, b, 0o644)
	sess.Release()
	next := newRecoverySession(t, s, id)
	defer next.Release()
	loaded, r, err := next.Load(id)
	if r != nil {
		r.Close()
	}
	if err != nil || loaded == nil || loaded.Have != 5 {
		t.Fatalf("v1 JSON import: %+v %v", loaded, err)
	}
	if _, err := next.Append([]byte("world")); err != nil {
		t.Fatal(err)
	}
	if err := next.Checkpoint(recoveryMetaFor(id, "", 10, 10, 2)); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(next.meta)
	if fi.Size() != recoveryContainerBytes {
		t.Fatalf("checkpoint must convert to container, size=%d", fi.Size())
	}
	next.Release()
	final := newRecoverySession(t, s, id)
	defer final.Release()
	m2, r2, err := final.Load(id)
	if r2 != nil {
		defer r2.Close()
	}
	data, _ := io.ReadAll(r2)
	if err != nil || m2.Have != 10 || string(data) != "helloworld" {
		t.Fatalf("post-conversion recovery: %+v %q %v", m2, data, err)
	}
}
