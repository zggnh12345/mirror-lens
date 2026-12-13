package cache

import (
	"os"
	"sync/atomic"
	"testing"
)

// RED：CheckpointAsync 的校验与 asyncDone 注册不原子。doStat 阻塞期间并发
// Release 完成（released=true、gate 归还）后，旧实现在释放后仍注册后台
// goroutine 并发布 meta。注册前必须在 asyncMu 下重新确认会话仍 active，
// Release 也必须先在 asyncMu 下置 released 再等待/拆除。
func TestRecoveryAsyncCheckpointRegistrationExcludesRelease(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)

	if err := sess.Begin(10); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("hello")); err != nil {
		t.Fatal(err)
	}

	started := make(chan struct{})
	releaseHook := make(chan struct{})
	var calls atomic.Int32
	realStat := s.recoveryHooks.stat
	s.recoveryHooks.stat = func(p string) (os.FileInfo, error) {
		if calls.Add(1) == 1 {
			close(started)
			<-releaseHook
		}
		if realStat != nil {
			return realStat(p)
		}
		return os.Stat(p)
	}

	errC := make(chan error, 1)
	go func() {
		errC <- sess.CheckpointAsync(recoveryMetaFor(id, "", 5, 10, 1))
	}()
	<-started
	sess.Release()
	close(releaseHook)

	if err := <-errC; err == nil {
		t.Fatal("会话已释放后 CheckpointAsync 必须返回错误")
	}
	if _, err := os.Stat(sess.meta); err == nil {
		t.Fatal("Release 之后不得再发布 meta")
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
