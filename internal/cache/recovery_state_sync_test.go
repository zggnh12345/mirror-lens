package cache

import (
	"hash"
	"sync/atomic"
	"testing"
	"time"
)

// Hold the real Append in its digest update, after the file write succeeded.
type recoveryHeldHash struct {
	hash.Hash
	entered    chan struct{}
	resume     chan struct{}
	writing    atomic.Bool
	overlapped atomic.Bool
}

func (h *recoveryHeldHash) Write(p []byte) (int, error) {
	h.writing.Store(true)
	close(h.entered)
	<-h.resume
	n, err := h.Hash.Write(p)
	h.writing.Store(false)
	return n, err
}
func (h *recoveryHeldHash) Sum(p []byte) []byte {
	if h.writing.Load() {
		h.overlapped.Store(true)
		return p
	}
	return h.Hash.Sum(p)
}

func TestRecoveryStateAppendDigestSerialized(t *testing.T) {
	s := newRecoveryStore(t)
	sess := newRecoverySession(t, s, testID())
	defer sess.Release()
	if err := sess.Begin(10); err != nil {
		t.Fatal(err)
	}
	h := &recoveryHeldHash{Hash: sess.hasher, entered: make(chan struct{}), resume: make(chan struct{})}
	sess.hasher = h
	appended := make(chan error, 1)
	go func() { _, err := sess.Append([]byte("hello")); appended <- err }()
	<-h.entered
	digested := make(chan error, 1)
	go func() { _, err := sess.Digest(); digested <- err }()
	select {
	case <-digested:
		close(h.resume)
		<-appended
		t.Fatal("Digest passed an in-flight Append digest update")
	case <-time.After(30 * time.Millisecond):
	}
	close(h.resume)
	if err := <-appended; err != nil {
		t.Fatal(err)
	}
	if err := <-digested; err != nil {
		t.Fatal(err)
	}
	if h.overlapped.Load() {
		t.Fatal("Sum overlapped Write")
	}
}

func TestRecoveryStateReleaseWaitsForAppend(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	defer sess.Release()
	if err := sess.Begin(10); err != nil {
		t.Fatal(err)
	}
	h := &recoveryHeldHash{Hash: sess.hasher, entered: make(chan struct{}), resume: make(chan struct{})}
	sess.hasher = h
	appended := make(chan error, 1)
	go func() { _, err := sess.Append([]byte("hello")); appended <- err }()
	<-h.entered
	released := make(chan struct{})
	go func() { sess.Release(); close(released) }()
	select {
	case <-released:
		close(h.resume)
		<-appended
		t.Fatal("Release returned ownership before Append completed")
	case <-time.After(30 * time.Millisecond):
	}
	close(h.resume)
	if err := <-appended; err != nil {
		t.Fatal(err)
	}
	<-released
	if _, err := sess.Append([]byte("!")); err == nil {
		t.Fatal("Append after Release succeeded")
	}
	again := newRecoverySession(t, s, id)
	again.Release()
}
