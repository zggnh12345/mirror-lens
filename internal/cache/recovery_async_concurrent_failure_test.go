package cache

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// RED：当前实现让两个 Wait 先接收同一个 error channel，第二个会收到关闭后的
// 零值 nil；后台失败后第一个等待者在 sticky 写入前也可能返回 nil。必须在完成
// 广播前把结果先写入 asyncErr，所有等待者再从 asyncMu 下读取持久化结果。
func TestRecoveryAsyncCheckpointConcurrentWaitFailureIsSticky(t *testing.T) {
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
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	s.recoveryHooks.metaSync = func(*os.File) error {
		once.Do(func() { close(started); <-release })
		return errors.New("concurrent async EIO")
	}
	if err := sess.CheckpointAsync(recoveryMetaFor(id, "", 5, 10, 1)); err != nil {
		t.Fatal(err)
	}
	<-started
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() { defer wg.Done(); errs[i] = sess.WaitAsyncCheckpoint() }()
	}
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()
	for i, err := range errs {
		if err == nil {
			t.Fatalf("并发 Wait %d 必须返回后台失败，实际 nil", i)
		}
	}
	if err := sess.Publish(filepath.Join(s.Root(), "never"), 5); err == nil {
		t.Fatal("后台失败必须永久阻止 Publish")
	}
}
