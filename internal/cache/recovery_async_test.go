package cache

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// RED 基线（第一轮实现）：没有 CheckpointAsync/WaitAsyncCheckpoint，
// 以下用例根本无法编译；同步 Checkpoint 会阻塞等 dataSync。
// GREEN：异步 offload 后，CheckpointAsync 必须立即返回，meta 仍在
// data Sync 完成之后才发布，且所有生命周期入口都先等待后台任务。

func TestRecoveryAsyncCheckpointDoesNotBlockAppend(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	defer sess.Release()
	if err := sess.Begin(1 << 20); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	gate := make(chan struct{})
	s.recoveryHooks.dataSync = func(*os.File) error { <-gate; return nil }
	start := time.Now()
	if err := sess.CheckpointAsync(recoveryMetaFor(id, "", 5, 1<<20, 1)); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 50*time.Millisecond {
		t.Fatalf("CheckpointAsync 不应等 fsync，实际阻塞 %v", d)
	}
	// 后台任务未放行前，meta 不得提前发布（data Sync → meta 顺序）。
	if _, err := os.Stat(s.recoveryMetaPath(id)); !os.IsNotExist(err) {
		t.Fatalf("data Sync 完成前不得发布 meta: %v", err)
	}
	close(gate)
	if err := sess.WaitAsyncCheckpoint(); err != nil {
		t.Fatal(err)
	}
	m, r, err := sess.Load(id)
	if err != nil || m == nil || m.Have != 5 || m.PrefixSHA256 != sha256Hex([]byte("hello")) {
		t.Fatalf("后台 checkpoint meta 不正确: m=%+v err=%v", m, err)
	}
	if r != nil {
		b, _ := io.ReadAll(r)
		r.Close()
		if string(b) != "hello" {
			t.Fatalf("数据不符: %q", b)
		}
	}
}

func TestRecoveryAsyncCheckpointFailureSticky(t *testing.T) {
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
	s.recoveryHooks.metaSync = func(*os.File) error { return errors.New("async meta EIO") }
	if err := sess.CheckpointAsync(recoveryMetaFor(id, "", 5, 10, 1)); err != nil {
		t.Fatal(err)
	}
	if err := sess.WaitAsyncCheckpoint(); err == nil {
		t.Fatal("后台 meta Sync 失败必须被 Wait 捕获")
	}
	// 首个异步失败粘住：后续任何持久化入口都必须失败，不能伪成功。
	if err := sess.Checkpoint(recoveryMetaFor(id, "", 5, 10, 1)); err == nil {
		t.Fatal("后台失败后同步 Checkpoint 必须继续失败")
	}
	if err := sess.Publish(filepath.Join(s.Root(), "x"), 5); err == nil {
		t.Fatal("后台失败后 Publish 必须拒绝")
	}
}

func TestRecoveryAsyncCheckpointReleaseWaits(t *testing.T) {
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
	s.recoveryHooks.dataSync = func(*os.File) error { <-gate; return nil }
	if err := sess.CheckpointAsync(recoveryMetaFor(id, "", 5, 10, 1)); err != nil {
		t.Fatal(err)
	}
	released := make(chan struct{})
	go func() { sess.Release(); close(released) }()
	select {
	case <-released:
		t.Fatal("Release 不得在后台 checkpoint 完成前返回")
	case <-time.After(20 * time.Millisecond):
	}
	close(gate)
	select {
	case <-released:
	case <-time.After(2 * time.Second):
		t.Fatal("Release 未在后台 checkpoint 完成后返回")
	}
	// 后台 meta 已发布，且同 identity 可被重新获取（gate/锁 FD 回稳）。
	got, err := os.ReadFile(s.recoveryMetaPath(id))
	if err != nil || len(got) == 0 {
		t.Fatalf("Release 等待后 meta 应已发布: %v", err)
	}
	again := newRecoverySession(t, s, id)
	again.Release()
}
