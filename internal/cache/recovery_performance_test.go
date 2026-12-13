package cache

import (
	"crypto/sha256"
	"encoding"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRecoveryImportLegacySyncFailureKeepsOldPair(t *testing.T) {
	s := newRecoveryStore(t)
	sess := newRecoverySession(t, s, testID())
	defer sess.Release()
	key := "legacy-sync-failure"
	part, meta := s.PartialPaths(key)
	if err := os.WriteFile(part, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := s.WritePartial(key, PartialMeta{Size: 9, Have: 3}); err != nil {
		t.Fatal(err)
	}
	injected := errors.New("data sync EIO")
	s.recoveryHooks.dataSync = func(*os.File) error { return injected }
	if _, err := sess.ImportLegacy(key, 9); !errors.Is(err, injected) {
		t.Fatalf("导入必须传播 data Sync 故障: %v", err)
	}
	for _, p := range []string{part, meta} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("Sync 失败不得删除旧配对: %s: %v", p, err)
		}
	}
	if _, err := os.Stat(sess.meta); !os.IsNotExist(err) {
		t.Fatalf("Sync 失败不得发布新 meta: %v", err)
	}
}

func TestRecoveryBeginDefersEmptyMetaAndKeepsResetAtomic(t *testing.T) {
	s := newRecoveryStore(t)
	sess := newRecoverySession(t, s, testID())
	defer sess.Release()
	calls := 0
	s.recoveryHooks.metaSync = func(f *os.File) error { calls++; return f.Sync() }
	if err := sess.Begin(9); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("Begin 不得同步空 meta: %d", calls)
	}
	if _, err := os.Stat(sess.meta); !os.IsNotExist(err) {
		t.Fatalf("Begin 只建 part，不发布空 meta: %v", err)
	}
	if _, err := sess.Append([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := sess.Checkpoint(recoveryMetaFor(testID(), "", 5, 9, 1)); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("真实进度 checkpoint 必须同步 meta: %d", calls)
	}
	injected := errors.New("remove EIO")
	s.recoveryHooks.remove = func(p string) error {
		if p == sess.meta {
			return injected
		}
		return os.Remove(p)
	}
	if err := sess.Begin(9); !errors.Is(err, injected) {
		t.Fatalf("Begin 必须保留撤 meta 失败原子性: %v", err)
	}
	data, err := os.ReadFile(sess.part)
	if err != nil || string(data) != "hello" {
		t.Fatalf("撤 meta 失败不得截断: %q %v", data, err)
	}
}

func TestRecoveryResetDetachesStalePublishedAlias(t *testing.T) {
	s := newRecoveryStore(t)
	sess := newRecoverySession(t, s, testID())
	defer sess.Release()
	dst := filepath.Join(s.root, "published")
	if err := os.WriteFile(dst, []byte("hello"), 0644); err != nil {
		t.Fatal(err)
	}
	// 只用于模拟崩溃后旧名字复现的防御性夹具；生产发布禁止 hardlink。
	if err := os.Link(dst, sess.part); err != nil {
		t.Fatal(err)
	}
	if err := sess.Begin(9); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("new")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(dst)
	if err != nil || string(data) != "hello" {
		t.Fatalf("Begin/Reset 不得截断已发布 inode: %q %v", data, err)
	}
}

func TestRecoverySnapshotDigestHandoffAfterAppendFailure(t *testing.T) {
	s := newRecoveryStore(t)
	sess := newRecoverySession(t, s, testID())
	defer sess.Release()
	if err := sess.Begin(10); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	// 已写成功前缀后发生本次 n=0 的真实 write 错误。
	if err := sess.data.Close(); err != nil {
		t.Fatal(err)
	}
	n, err := sess.Append([]byte("world"))
	if err == nil || n != 0 {
		t.Fatalf("必须实际 Append 失败: %d %v", n, err)
	}
	snapshot, ok := any(sess).(interface{ SnapshotDigestState() ([]byte, error) })
	if !ok {
		t.Fatal("缺少仅故障时 SHA 状态 handoff")
	}
	state, err := snapshot.SnapshotDigestState()
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	if err := h.(encoding.BinaryUnmarshaler).UnmarshalBinary(state); err != nil {
		t.Fatal(err)
	}
	_ = sess.Drop()
	_, _ = h.Write([]byte("world")[n:])
	if got := hex.EncodeToString(h.Sum(nil)); got != sha256Hex([]byte("helloworld")) {
		t.Fatalf("handoff 后漏算/重复本块字节: %s", got)
	}
}

func TestRecoveryLoadDiscardsOnlyUncheckpointedTail(t *testing.T) {
	s := newRecoveryStore(t)
	sess := newRecoverySession(t, s, testID())
	if err := sess.Begin(9); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := sess.Checkpoint(recoveryMetaFor(testID(), "", 5, 9, 1)); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("tail")); err != nil {
		t.Fatal(err)
	}
	sess.Release()
	next := newRecoverySession(t, s, testID())
	defer next.Release()
	m, r, err := next.Load(testID())
	if err != nil {
		t.Fatalf("崩溃尾部不得丢失已持久化前缀: %v", err)
	}
	if r != nil {
		r.Close()
	}
	if m == nil || m.Have != 5 {
		t.Fatalf("应只保留 checkpoint 前缀: %+v", m)
	}
	data, err := os.ReadFile(next.part)
	if err != nil || string(data) != "hello" {
		t.Fatalf("只截断未发布尾部: %q %v", data, err)
	}
	if _, err := next.Append([]byte("okay")); err != nil {
		t.Fatal(err)
	}
	sum, err := next.Digest()
	if err != nil || sum != sha256Hex([]byte("hellookay")) {
		t.Fatalf("尾部截断后摘要不符: %s %v", sum, err)
	}
}

func TestRecoverySessionPublishOwnsInodeAndSeals(t *testing.T) {
	for _, fault := range []string{"none", "data-sync", "close", "stat", "rename", "source-dir-sync", "dir-sync"} {
		t.Run(fault, func(t *testing.T) {
			s := newRecoveryStore(t)
			sess := newRecoverySession(t, s, testID())
			defer sess.Release()
			if err := sess.Begin(5); err != nil {
				t.Fatal(err)
			}
			if _, err := sess.Append([]byte("hello")); err != nil {
				t.Fatal(err)
			}
			if err := sess.Checkpoint(recoveryMetaFor(testID(), "", 5, 5, 1)); err != nil {
				t.Fatal(err)
			}
			pub, ok := any(sess).(interface {
				Publish(string, int64) error
				Digest() (string, error)
			})
			if !ok {
				t.Fatal("session 缺少唯一摘要/owned rename 发布原语")
			}
			sum, err := pub.Digest()
			if err != nil || sum != sha256Hex([]byte("hello")) {
				t.Fatalf("摘要不符: %s %v", sum, err)
			}
			before, err := os.Stat(sess.part)
			if err != nil {
				t.Fatal(err)
			}
			dst := filepath.Join(s.root, "blobs", "test", "hello")
			injected := errors.New("publish EIO")
			switch fault {
			case "data-sync":
				s.recoveryHooks.dataSync = func(*os.File) error { return injected }
			case "close":
				s.recoveryHooks.close = func(f *os.File) error { _ = f.Close(); return injected }
			case "stat":
				s.recoveryHooks.stat = func(string) (os.FileInfo, error) { return nil, injected }
			case "rename":
				s.recoveryHooks.rename = func(string, string) error { return injected }
			case "dir-sync":
				s.recoveryHooks.dirSync = func(dir string) error {
					if dir == filepath.Dir(dst) {
						return injected
					}
					return syncDir(dir)
				}
			case "source-dir-sync":
				s.recoveryHooks.dirSync = func(dir string) error {
					if dir == s.recoveryDir() {
						return injected
					}
					return syncDir(dir)
				}
			}
			err = pub.Publish(dst, 5)
			if fault != "none" && !errors.Is(err, injected) {
				t.Fatalf("必须传播故障: %v", err)
			}
			if fault == "none" && err != nil {
				t.Fatal(err)
			}
			published := fault == "none" || fault == "dir-sync" || fault == "source-dir-sync"
			if !published {
				if _, err := os.Stat(dst); !os.IsNotExist(err) {
					t.Fatalf("rename 前失败不得发布: %v", err)
				}
				return
			}
			after, err := os.Stat(dst)
			if err != nil || !os.SameFile(before, after) {
				t.Fatalf("必须 owned rename，不复制/硬链接: %v", err)
			}
			if _, err := os.Stat(sess.part); !os.IsNotExist(err) {
				t.Fatalf("发布后 part 路径必须消失: %v", err)
			}
			if _, err := sess.Append([]byte("!")); err == nil {
				t.Fatal("发布后不得 Append")
			}
			if err := sess.Begin(8); err == nil {
				t.Fatal("发布后同会话不得 Begin")
			}
			if err := sess.Reset(); err == nil {
				t.Fatal("发布后同会话不得 Reset")
			}
			sess.Release()
			s.recoveryHooks = recoveryHooks{}
			next := newRecoverySession(t, s, testID())
			defer next.Release()
			if _, r, err := next.Load(testID()); err == nil {
				if r != nil {
					r.Close()
				}
				t.Fatal("stale meta 必须被拒绝")
			}
			if err := next.Begin(8); err != nil {
				t.Fatal(err)
			}
			if err := next.Reset(); err != nil {
				t.Fatal(err)
			}
			if err := next.Drop(); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(dst)
			if err != nil || string(data) != "hello" {
				t.Fatalf("stale meta 不得损坏正式 blob: %q %v", data, err)
			}
		})
	}
}
