package cache

import (
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Entry-level stress of the actual contract: independent metadata values,
// two checkpoint registrars, SHA readers, Append and lifecycle teardown.
func TestRecoveryConcurrentStateLifecycle(t *testing.T) {
	for round := 0; round < 12; round++ {
		s := newRecoveryStore(t)
		id := testID()
		sess := newRecoverySession(t, s, id)
		if err := sess.Begin(100); err != nil {
			t.Fatal(err)
		}
		if _, err := sess.Append([]byte("hello")); err != nil {
			t.Fatal(err)
		}
		var running atomic.Int32
		var overlap atomic.Bool
		s.recoveryHooks.dataSync = func(f *os.File) error {
			if running.Add(1) != 1 {
				overlap.Store(true)
			}
			time.Sleep(time.Millisecond)
			err := f.Sync()
			running.Add(-1)
			return err
		}
		start := make(chan struct{})
		var wg sync.WaitGroup
		ops := []func(){
			func() { _ = sess.CheckpointAsync(recoveryMetaFor(id, "", 5, 100, 1)) },
			func() { _ = sess.CheckpointAsync(recoveryMetaFor(id, "", 5, 100, 1)) },
			func() { _, _ = sess.Digest() }, func() { _, _ = sess.SnapshotDigestState() },
			func() { _, _ = sess.Append([]byte("!")) },
			func() { _ = sess.WaitAsyncCheckpoint() }, func() { sess.Release() },
		}
		for _, op := range ops {
			wg.Add(1)
			go func(f func()) { defer wg.Done(); <-start; f() }(op)
		}
		close(start)
		wg.Wait()
		sess.Release()
		if overlap.Load() {
			t.Fatal("concurrent checkpoint workers overlapped")
		}
		if running.Load() != 0 {
			t.Fatal("Release left a worker running")
		}
		again := newRecoverySession(t, s, id)
		again.Release()
	}
}
