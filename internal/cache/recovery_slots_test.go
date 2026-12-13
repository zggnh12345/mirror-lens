package cache

import (
	"bytes"
	"io"
	"os"
	"testing"
)

func TestRecoveryStableMetadataAvoidsSteadyNamespaceBarrier(t *testing.T) {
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
	before, err := os.Stat(s.recoveryMetaPath(id))
	if err != nil {
		t.Fatal(err)
	}
	// Snapshot slot 0 (confirmed after the first checkpoint) for byte-identity check.
	firstMeta, err := os.ReadFile(s.recoveryMetaPath(id))
	if err != nil {
		t.Fatal(err)
	}
	slot0Before := append([]byte(nil), firstMeta[:recoverySlotBytes]...)
	var metasyncs int
	s.recoveryHooks.metaSync = func(f *os.File) error {
		metasyncs++
		return f.Sync()
	}
	var renames, dirsyncs int
	s.recoveryHooks.rename = func(old, new string) error {
		renames++
		return os.Rename(old, new)
	}
	s.recoveryHooks.dirSync = func(dir string) error {
		dirsyncs++
		return syncDir(dir)
	}
	if _, err := sess.Append([]byte("world")); err != nil {
		t.Fatal(err)
	}
	if err := sess.Checkpoint(recoveryMetaFor(id, "", 10, 10, 2)); err != nil {
		t.Fatal(err)
	}
	if renames != 0 || dirsyncs != 0 {
		t.Fatalf("steady checkpoint must not replace metadata or sync its directory: rename=%d dirsync=%d", renames, dirsyncs)
	}
	if metasyncs != 1 {
		t.Fatalf("steady checkpoint must do exactly one meta File.Sync, got %d", metasyncs)
	}
	afterMeta, err := os.ReadFile(s.recoveryMetaPath(id))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(slot0Before, afterMeta[:recoverySlotBytes]) {
		t.Fatal("steady checkpoint must not modify the confirmed slot")
	}
	after, err := os.Stat(s.recoveryMetaPath(id))
	if err != nil || !os.SameFile(before, after) {
		t.Fatalf("steady metadata inode must remain stable: %v", err)
	}
	sess.Release()
	s.recoveryHooks = recoveryHooks{}
	next := newRecoverySession(t, s, id)
	defer next.Release()
	meta, reader, err := next.Load(id)
	if err != nil || meta == nil || meta.Have != 10 {
		t.Fatalf("next real session must recover newest complete checkpoint: %+v %v", meta, err)
	}
	defer reader.Close()
	body, err := io.ReadAll(reader)
	if err != nil || string(body) != "helloworld" || meta.PrefixSHA256 != sha256Hex(body) {
		t.Fatalf("recovered data/hash: %q %v", body, err)
	}
}
