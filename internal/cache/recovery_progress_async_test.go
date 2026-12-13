package cache

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 后台进度写必须与生命周期排空耦合：Release 不能在已入队的 meta 写完成前
// 释放 flock/gate，否则后台写会脱离锁保护。
func TestRecoveryProgressAsyncDrainsBeforeRelease(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	if err := sess.Begin(10); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	gate := make(chan struct{})
	var closed bool
	defer func() {
		if !closed {
			close(gate)
		}
	}()
	s.recoveryHooks.rename = func(old, new string) error {
		<-gate
		return os.Rename(old, new)
	}
	if err := sess.SaveProgressAsync(recoveryMetaFor(id, "", 5, 10, 1)); err != nil {
		t.Fatal(err)
	}
	released := make(chan struct{})
	go func() {
		sess.Release()
		close(released)
	}()
	select {
	case <-released:
		t.Fatal("Release 不得在后台进度写完成前返回")
	case <-time.After(30 * time.Millisecond):
	}
	closed = true
	close(gate)
	select {
	case <-released:
	case <-time.After(2 * time.Second):
		t.Fatal("Release 未在后台进度写完成后返回")
	}
}

// 后台写失败必须粘住：后续 wait/Publish 都不能伪成功。
func TestRecoveryProgressAsyncFailureSticky(t *testing.T) {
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
	s.recoveryHooks.rename = func(string, string) error { return errors.New("progress rename EIO") }
	if err := sess.SaveProgressAsync(recoveryMetaFor(id, "", 5, 10, 1)); err != nil {
		t.Fatal(err)
	}
	if err := sess.waitProgress(); err == nil {
		t.Fatal("后台进度写失败必须被排空捕获")
	}
	if err := sess.Publish(filepath.Join(s.Root(), "published.bin"), 5); err == nil {
		t.Fatal("后台进度写失败后 Publish 必须拒绝")
	}
}

// Load 必须先排空后台进度写，避免读到 meta.have > part 长度的中间态。
func TestRecoveryLoadDrainsProgress(t *testing.T) {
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
	gate := make(chan struct{})
	var closed bool
	defer func() {
		if !closed {
			close(gate)
		}
	}()
	s.recoveryHooks.rename = func(old, new string) error {
		<-gate
		return os.Rename(old, new)
	}
	if err := sess.SaveProgressAsync(recoveryMetaFor(id, "", 5, 10, 1)); err != nil {
		t.Fatal(err)
	}
	type loadResult struct {
		m   *RecoveryMeta
		err error
	}
	done := make(chan loadResult, 1)
	go func() {
		m, r, err := sess.Load(id)
		if r != nil {
			r.Close()
		}
		done <- loadResult{m: m, err: err}
	}()
	select {
	case got := <-done:
		t.Fatalf("Load 不得在后台进度写完成前返回: m=%+v err=%v", got.m, got.err)
	case <-time.After(30 * time.Millisecond):
	}
	closed = true
	close(gate)
	select {
	case got := <-done:
		if got.err != nil || got.m == nil || got.m.Have != 5 {
			t.Fatalf("Load 结果不正确: m=%+v err=%v", got.m, got.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Load 未在后台进度写完成后返回")
	}
}
