package cache

import (
	"os"
	"sync"
	"testing"
	"time"
)

// Unlike randomized teardown stress, this test cannot pass without a worker.
func TestRecoveryRegisteredWorkerReleaseBarrier(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	if err := sess.Begin(100); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	entered, resume := make(chan struct{}), make(chan struct{})
	var enteredOnce sync.Once
	s.recoveryHooks.metaSync = func(f *os.File) error {
		// Block the async worker's first metadata Sync (the initial publish).
		enteredOnce.Do(func() { close(entered); <-resume })
		return f.Sync()
	}
	if err := sess.CheckpointAsync(recoveryMetaFor(id, "", 5, 100, 1)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("no registered worker executed meta IO")
	}
	sess.asyncMu.Lock()
	done := sess.asyncDone
	sess.asyncMu.Unlock()
	if done == nil {
		t.Fatal("worker was not registered")
	}
	released := make(chan struct{})
	go func() { sess.Release(); close(released) }()
	select {
	case <-released:
		t.Fatal("Release returned before registered IO")
	case <-time.After(20 * time.Millisecond):
	}
	close(resume)
	select {
	case <-released:
	case <-time.After(5 * time.Second):
		t.Fatal("Release deadlocked")
	}
	select {
	case <-done:
	default:
		t.Fatal("Release left registered worker alive")
	}
	again := newRecoverySession(t, s, id)
	defer again.Release()
	m, r, err := again.Load(id)
	if r != nil {
		r.Close()
	}
	if err != nil || m == nil || m.Have != 5 {
		t.Fatalf("fresh durable Load: %+v %v", m, err)
	}
}
