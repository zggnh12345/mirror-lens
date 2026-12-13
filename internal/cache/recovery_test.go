package cache

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// ---------- helpers ----------

func newRecoveryStore(t *testing.T) *Store {
	t.Helper()
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func testID() string { return RecoveryIdentityFor("ck-1", "reg.example", "repo", "sha256:abc") }

func newRecoverySession(t *testing.T, s *Store, id string) *RecoverySession {
	t.Helper()
	sess, err := s.TryAcquireRecovery(id)
	if err != nil {
		t.Fatal(err)
	}
	return sess
}

func recoveryMetaFor(id, prefix string, have, total, updated int64) *RecoveryMeta {
	return &RecoveryMeta{
		Version:        RecoveryVersion,
		IdentitySHA256: id,
		CacheKey:       "ck-1",
		LogicalHost:    "reg.example",
		Repo:           "repo",
		Digest:         "sha256:" + strings.Repeat("a", 64),
		Total:          total,
		Have:           have,
		PrefixSHA256:   prefix,
		UpdatedUnix:    updated,
		LastSourceKind: "candidate",
		LastSourceID:   7,
		LastEndpointID: 9,
		Mixed:          false,
	}
}

func waitForFile(path string, dur time.Duration) error {
	deadline := time.Now().Add(dur)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return nil
		}
		time.Sleep(5 * time.Millisecond)
	}
	return fmt.Errorf("等待文件 %s 超时", path)
}

type fakeInfo struct {
	name string
	size int64
	mode os.FileMode
	mod  time.Time
}

func (f fakeInfo) Name() string       { return f.name }
func (f fakeInfo) Size() int64        { return f.size }
func (f fakeInfo) Mode() os.FileMode  { return f.mode }
func (f fakeInfo) ModTime() time.Time { return f.mod }
func (f fakeInfo) IsDir() bool        { return f.mode.IsDir() }
func (f fakeInfo) Sys() any           { return nil }

// ---------- R16: identity ----------

func TestRecoveryIdentityForStableAndIsolated(t *testing.T) {
	id := RecoveryIdentityFor("ck", "host", "repo", "sha256:digest")
	if id != RecoveryIdentityFor("ck", "host", "repo", "sha256:digest") {
		t.Fatal("同一组参数 identity 不稳定")
	}
	if !validSha(id) || id != strings.ToLower(id) {
		t.Fatalf("identity 必须是 64 位小写 hex: %q", id)
	}
	// 独立算法交叉验证长度前缀编码
	var b bytes.Buffer
	for _, s := range []string{"ck", "host", "repo", "sha256:digest"} {
		var lb [8]byte
		binary.BigEndian.PutUint64(lb[:], uint64(len(s)))
		b.Write(lb[:])
		b.WriteString(s)
	}
	want := hex.EncodeToString(func() []byte { s := sha256.Sum256(b.Bytes()); return s[:] }())
	if id != want {
		t.Fatalf("identity 编码不符: got %s want %s", id, want)
	}

	cases := [][4]string{
		{"ck2", "host", "repo", "sha256:digest"},
		{"ck", "host2", "repo", "sha256:digest"},
		{"ck", "host", "repo2", "sha256:digest"},
		{"ck", "host", "repo", "sha256:digest2"},
		{"ckhost", "repo", "sha256:digest", ""}, // 无分隔符拼接会产生歧义
	}
	seen := map[string]bool{id: true}
	for _, c := range cases {
		other := RecoveryIdentityFor(c[0], c[1], c[2], c[3])
		if seen[other] {
			t.Fatalf("不同参数产生了相同 identity: %v -> %s", c, other)
		}
		seen[other] = true
	}
}

// ---------- R16: locks ----------

func TestRecoveryLocksBusyErrorUnsupportedAndRelease(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()

	sess1 := newRecoverySession(t, s, id)
	if _, err := s.TryAcquireRecovery(id); !errors.Is(err, ErrRecoveryBusy) {
		t.Fatalf("Try 应返回 busy: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	if _, err := s.AcquireRecovery(ctx, id); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Acquire 应随 ctx 超时: %v", err)
	}

	// 独立 FD：锁 FD 与数据 FD 不能是同一个 open description
	if err := sess1.Begin(3); err != nil {
		t.Fatal(err)
	}
	if sess1.lockFD == nil || sess1.data == nil || sess1.lockFD.Fd() == sess1.data.Fd() {
		t.Fatal("锁 FD 与数据 FD 必须独立")
	}

	// 重复 Release 安全，且释放后 gate/flock 都归还
	sess1.Release()
	sess1.Release()
	sess2, err := s.TryAcquireRecovery(id)
	if err != nil {
		t.Fatalf("释放后应可重新获取: %v", err)
	}
	sess2.Release()

	// flock unsupported → fail closed，且与 busy 区分
	s.recoveryHooks.flock = func(int, int) error { return syscall.ENOTSUP }
	if _, err := s.TryAcquireRecovery(id); !errors.Is(err, ErrRecoveryUnsupported) || errors.Is(err, ErrRecoveryBusy) {
		t.Fatalf("unsupported 应 fail closed 且不报 busy: %v", err)
	}
	// EWOULDBLOCK → busy
	s.recoveryHooks.flock = func(int, int) error { return syscall.EWOULDBLOCK }
	if _, err := s.TryAcquireRecovery(id); !errors.Is(err, ErrRecoveryBusy) {
		t.Fatalf("EWOULDBLOCK 应报 busy: %v", err)
	}
	// 真实 IO 错误单独一类
	eio := errors.New("simulated EIO")
	s.recoveryHooks.flock = func(int, int) error { return eio }
	if _, err := s.TryAcquireRecovery(id); err == nil || errors.Is(err, ErrRecoveryBusy) || errors.Is(err, ErrRecoveryUnsupported) || !errors.Is(err, eio) {
		t.Fatalf("IO 错误应原样包装且不混为 busy/unsupported: %v", err)
	}
	s.recoveryHooks.flock = nil

	// 非法 identity 不能 panic，也不能拿到会话
	for _, bad := range []string{"", "abc", strings.Repeat("A", 64), strings.Repeat("g", 64)} {
		if _, err := s.TryAcquireRecovery(bad); !errors.Is(err, ErrRecoveryInvalidID) {
			t.Fatalf("非法 id %q 应报错: %v", bad, err)
		}
	}
}

// TestRecoveryLockChildHelper 只在子进程模式下做事；正常 go test 中直接返回。
func TestRecoveryLockChildHelper(t *testing.T) {
	if os.Getenv("ML_RECOVERY_CHILD") != "1" {
		return
	}
	root := os.Getenv("ML_RECOVERY_ROOT")
	id := os.Getenv("ML_RECOVERY_ID")
	ready := os.Getenv("ML_RECOVERY_READY")
	release := os.Getenv("ML_RECOVERY_RELEASE")
	s, err := New(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "child New:", err)
		os.Exit(2)
	}
	sess, err := s.TryAcquireRecovery(id)
	if err != nil {
		fmt.Fprintln(os.Stderr, "child TryAcquire:", err)
		os.Exit(3)
	}
	if err := os.WriteFile(ready, []byte("1"), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "child ready:", err)
		os.Exit(4)
	}
	if err := waitForFile(release, 15*time.Second); err != nil {
		fmt.Fprintln(os.Stderr, "child wait:", err)
		os.Exit(5)
	}
	sess.Release()
	os.Exit(0)
}

func TestRecoveryLocksCrossProcessSingleWriter(t *testing.T) {
	root := t.TempDir()
	s, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	id := testID()
	ready := filepath.Join(root, "child.ready")
	release := filepath.Join(root, "child.release")

	cmd := exec.Command(os.Args[0], "-test.run=^TestRecoveryLockChildHelper$", "-test.v")
	cmd.Env = append(os.Environ(),
		"ML_RECOVERY_CHILD=1",
		"ML_RECOVERY_ROOT="+root,
		"ML_RECOVERY_ID="+id,
		"ML_RECOVERY_READY="+ready,
		"ML_RECOVERY_RELEASE="+release,
	)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if err := waitForFile(ready, 15*time.Second); err != nil {
		_ = cmd.Process.Kill()
		t.Fatalf("子进程未拿到锁: %v; output=%s", err, out.String())
	}

	if _, err := s.TryAcquireRecovery(id); !errors.Is(err, ErrRecoveryBusy) {
		t.Fatalf("跨进程持锁期间 Try 应 busy: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	if _, err := s.AcquireRecovery(ctx, id); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("跨进程持锁期间 Acquire 应超时: %v", err)
	}
	cancel()

	if err := os.WriteFile(release, []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("子进程异常退出: %v; output=%s", err, out.String())
		}
	case <-time.After(15 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatalf("子进程未退出: output=%s", out.String())
	}

	sess, err := s.TryAcquireRecovery(id)
	if err != nil {
		t.Fatalf("子进程释放后父进程应能拿到锁: %v; output=%s", err, out.String())
	}
	sess.Release()
}

// ---------- meta 严格格式 ----------

func TestRecoveryMetaStrictRejectsBadForms(t *testing.T) {
	id := testID()
	s := newRecoveryStore(t)
	part := s.recoveryPartPath(id)
	if err := os.WriteFile(part, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	good := recoveryMetaFor(id, sha256Hex([]byte("hello")), 5, 10, time.Now().Unix())
	b, _ := json.Marshal(good)
	goodJSON := string(b)
	badVersion := strings.Replace(goodJSON, `"version":2`, `"version":3`, 1)
	zeroVersion := strings.Replace(goodJSON, `"version":2`, `"version":0`, 1)
	unknownField := goodJSON[:len(goodJSON)-1] + `,"url":"https://relay.example/secret?token=x"` + "}"
	oversize := recoveryMetaFor(id, sha256Hex([]byte("hello")), 5, 10, time.Now().Unix())
	oversize.CacheKey = strings.Repeat("x", recoveryMaxMeta+100)
	ovBytes, _ := json.Marshal(oversize)
	hashMismatch := recoveryMetaFor(id, strings.Repeat("0", 64), 5, 10, time.Now().Unix())
	hmBytes, _ := json.Marshal(hashMismatch)
	lenMismatch := recoveryMetaFor(id, sha256Hex([]byte("hello")), 6, 10, time.Now().Unix())
	lmBytes, _ := json.Marshal(lenMismatch)
	_ = lmBytes // 该形态改由 TestRecoveryLoadClampsShortenedPart 覆盖
	badSource := recoveryMetaFor(id, sha256Hex([]byte("hello")), 5, 10, time.Now().Unix())
	badSource.LastSourceKind = "untrusted"
	bsBytes, _ := json.Marshal(badSource)
	trailing := goodJSON + ` {}`

	cases := []struct {
		name string
		raw  string
		sym  bool
	}{
		{"unknown-version", badVersion, false},
		{"zero-version", zeroVersion, false},
		{"unknown-field-url", unknownField, false},
		{"oversize", string(ovBytes), false},
		{"hash-mismatch", string(hmBytes), false},
		{"bad-source-kind", string(bsBytes), false},
		{"trailing-data", trailing, false},
		{"symlink-meta", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			meta := s.recoveryMetaPath(id)
			_ = os.Remove(meta)
			if tc.sym {
				target := filepath.Join(t.TempDir(), "target")
				if err := os.WriteFile(target, []byte(goodJSON), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, meta); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.WriteFile(meta, []byte(tc.raw), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			sess := newRecoverySession(t, s, id)
			defer sess.Release()
			m, r, err := sess.Load(id)
			if m != nil || r != nil {
				if r != nil {
					r.Close()
				}
				t.Fatalf("畸形 meta 应放弃续传: m=%v err=%v", m, err)
			}
		})
	}

	// 非普通 part 同样拒绝（先清掉上一段留下的 meta 符号链接）
	_ = os.Remove(s.recoveryMetaPath(id))
	_ = os.Remove(part)
	if err := os.Symlink(filepath.Join(t.TempDir(), "target"), part); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.recoveryMetaPath(id), []byte(goodJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	sess := newRecoverySession(t, s, id)
	defer sess.Release()
	if _, _, err := sess.Load(id); err == nil {
		t.Fatal("符号链接 part 应被拒绝")
	}
}

// ---------- Load 前缀 hash 校验 ----------

func TestRecoveryLoadVerifiesPrefixHashAndStreams(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	if err := sess.Begin(5); err != nil {
		t.Fatal(err)
	}
	if n, err := sess.Append([]byte("hello")); err != nil || n != 5 {
		t.Fatalf("Append: n=%d err=%v", n, err)
	}
	m := recoveryMetaFor(id, "", 5, 5, time.Now().Unix())
	if err := sess.Checkpoint(m); err != nil {
		t.Fatal(err)
	}
	sess.Release()

	sess2 := newRecoverySession(t, s, id)
	loaded, r, err := sess2.Load(id)
	if err != nil || loaded == nil || r == nil {
		t.Fatalf("合法 pair 应可 Load: err=%v", err)
	}
	got, _ := io.ReadAll(r)
	r.Close()
	if string(got) != "hello" || loaded.Have != 5 || loaded.PrefixSHA256 != sha256Hex([]byte("hello")) {
		t.Fatalf("Load 内容不符: %q %+v", got, loaded)
	}
	sess2.Release()

	// 篡改数据字节但保留 meta → 前缀 hash 不符
	if err := os.WriteFile(s.recoveryPartPath(id), []byte("hwllo"), 0o644); err != nil {
		t.Fatal(err)
	}
	sess3 := newRecoverySession(t, s, id)
	defer sess3.Release()
	if m, r, _ := sess3.Load(id); m != nil || r != nil {
		if r != nil {
			r.Close()
		}
		t.Fatalf("篡改数据应丢弃进度: m=%v", m)
	}
}

// ---------- Checkpoint 崩溃点 ----------

func TestRecoveryCheckpointCrashPoints(t *testing.T) {
	type tc struct {
		name string
		hook func(s *Store, calls *int)
		// metaChanged 表示旧 JSON 转换在注入错误前是否已完成 rename。
		metaChanged bool
		hookCalls   int
	}
	cases := []tc{
		{"data-sync", func(s *Store, calls *int) {
			s.recoveryHooks.dataSync = func(*os.File) error {
				*calls = *calls + 1
				return errors.New("data EIO")
			}
		}, false, 1},
		{"data-close", func(s *Store, calls *int) {
			s.recoveryHooks.close = func(f *os.File) error {
				*calls = *calls + 1
				_ = f.Close()
				return errors.New("close EIO")
			}
		}, false, 1},
		{"reopen-stat", func(s *Store, calls *int) {
			s.recoveryHooks.stat = func(p string) (os.FileInfo, error) {
				*calls = *calls + 1
				if *calls == 2 {
					return fakeInfo{name: "part", size: 999, mode: 0o644, mod: time.Now()}, nil
				}
				return os.Stat(p)
			}
		}, false, 2},
		{"meta-tmp-sync", func(s *Store, calls *int) {
			s.recoveryHooks.metaSync = func(*os.File) error {
				*calls = *calls + 1
				return errors.New("meta EIO")
			}
		}, false, 1},
		{"rename", func(s *Store, calls *int) {
			s.recoveryHooks.rename = func(string, string) error {
				*calls = *calls + 1
				return errors.New("rename EIO")
			}
		}, false, 1},
		{"dir-sync", func(s *Store, calls *int) {
			s.recoveryHooks.dirSync = func(string) error {
				*calls = *calls + 1
				return errors.New("dirsync EIO")
			}
		}, true, 1},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newRecoveryStore(t)
			id := testID()
			sess := newRecoverySession(t, s, id)
			defer sess.Release()
			if err := sess.Begin(5); err != nil {
				t.Fatal(err)
			}
			// 先 checkpoint 真实前缀，再把同一条 logical v1 记录写回旧 JSON。
			// 后续故障覆盖的是 JSON -> 双槽容器转换，不是无 rename 的稳态更新。
			if n, err := sess.Append([]byte("he")); err != nil || n != 2 {
				t.Fatalf("Append 旧前缀: n=%d err=%v", n, err)
			}
			oldMeta := recoveryMetaFor(id, sha256Hex([]byte("he")), 2, 5, 1)
			if err := sess.Checkpoint(oldMeta); err != nil {
				t.Fatal(err)
			}
			legacyJSON, err := json.Marshal(oldMeta)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(s.recoveryMetaPath(id), legacyJSON, 0o644); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(s.recoveryMetaPath(id))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, legacyJSON) {
				t.Fatal("转换夹具必须是原路径上的旧 v1 JSON")
			}
			if n, err := sess.Append([]byte("llo")); err != nil || n != 3 {
				t.Fatalf("Append 新尾部: n=%d err=%v", n, err)
			}
			m := recoveryMetaFor(id, "", 5, 5, time.Now().Unix())
			calls := 0
			c.hook(s, &calls)
			if err := sess.Checkpoint(m); err == nil {
				t.Fatal("注入故障后 Checkpoint 应报错")
			}
			if calls != c.hookCalls {
				t.Fatalf("故障点必须实际命中: hook calls=%d want=%d", calls, c.hookCalls)
			}
			after, err := os.ReadFile(s.recoveryMetaPath(id))
			if err != nil {
				t.Fatalf("meta 不应消失: %v", err)
			}
			if c.metaChanged {
				if bytes.Equal(before, after) {
					t.Fatal("dirsync 失败发生在 rename 之后，meta 应已更新")
				}
				if len(after) != recoveryContainerBytes {
					t.Fatalf("rename 后应为完整双槽容器: size=%d", len(after))
				}
			} else if !bytes.Equal(before, after) {
				t.Fatal("转换 rename 之前的失败必须逐字节保留旧 JSON")
			}

			// 持久化错误会 sticky：先 Release，不能清 hooks 后在原会话重试。
			sess.Release()
			s.recoveryHooks = recoveryHooks{}
			restarted := newRecoverySession(t, s, id)
			defer restarted.Release()
			loaded, r, err := restarted.Load(id)
			if err != nil || loaded == nil || r == nil {
				t.Fatalf("故障后新会话应可 Load 已发布前缀: meta=%+v err=%v", loaded, err)
			}
			data, readErr := io.ReadAll(r)
			closeErr := r.Close()
			if readErr != nil || closeErr != nil {
				t.Fatalf("读取恢复前缀: read=%v close=%v", readErr, closeErr)
			}
			wantHave := int64(2)
			if c.metaChanged {
				wantHave = 5
			}
			if loaded.Have != wantHave {
				t.Fatalf("崩溃点恢复进度不符: have=%d want=%d", loaded.Have, wantHave)
			}
			full := []byte("hello")
			prefix := full[:loaded.Have]
			if !bytes.Equal(data, prefix) || loaded.PrefixSHA256 != sha256Hex(prefix) {
				t.Fatalf("故障后前缀内容/hash 不符: %q %+v", data, loaded)
			}
			// Load 会丢弃未发布尾部；只能按实际 Have 补齐，不能盲目重写 llo。
			remaining := full[loaded.Have:]
			if n, err := restarted.Append(remaining); err != nil || n != len(remaining) {
				t.Fatalf("恢复后 Append: n=%d want=%d err=%v", n, len(remaining), err)
			}
			if err := restarted.Checkpoint(m); err != nil {
				t.Fatalf("故障撤销后新会话 checkpoint 应成功: %v", err)
			}
			restarted.Release()

			verified := newRecoverySession(t, s, id)
			defer verified.Release()
			loaded, r, err = verified.Load(id)
			if err != nil || loaded == nil || r == nil {
				t.Fatalf("重试后 Load 失败: %v", err)
			}
			data, readErr = io.ReadAll(r)
			closeErr = r.Close()
			if readErr != nil || closeErr != nil {
				t.Fatalf("读取完整恢复数据: read=%v close=%v", readErr, closeErr)
			}
			if !bytes.Equal(data, full) || loaded.Have != 5 || loaded.PrefixSHA256 != sha256Hex(full) {
				t.Fatalf("重试后数据不符: %q %+v", data, loaded)
			}
		})
	}
}

// ---------- Reset / Drop 顺序 ----------

func TestRecoveryResetAndDropOrder(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	defer sess.Release()
	if err := sess.Begin(5); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := sess.Checkpoint(recoveryMetaFor(id, "", 5, 5, time.Now().Unix())); err != nil {
		t.Fatal(err)
	}

	metaPath, partPath := s.recoveryMetaPath(id), s.recoveryPartPath(id)
	removeErr := errors.New("remove blocked")
	s.recoveryHooks.remove = func(p string) error {
		if p == metaPath {
			return removeErr
		}
		return os.Remove(p)
	}
	if err := sess.Reset(); !errors.Is(err, removeErr) {
		t.Fatalf("meta 删除失败应中止 Reset: %v", err)
	}
	if fi, err := os.Stat(partPath); err != nil || fi.Size() != 5 {
		t.Fatalf("meta 未撤掉时不得截断 part: fi=%v err=%v", fi, err)
	}

	s.recoveryHooks.remove = nil
	if err := sess.Reset(); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(partPath); err != nil || fi.Size() != 0 {
		t.Fatalf("Reset 后 part 应为空: fi=%v err=%v", fi, err)
	}
	if _, err := os.Stat(metaPath); !os.IsNotExist(err) {
		t.Fatal("Reset 后 meta 应已撤掉")
	}

	// Drop 配对删；meta 删除失败时 part 保留
	if _, err := sess.Append([]byte("xyz")); err != nil {
		t.Fatal(err)
	}
	if err := sess.Checkpoint(recoveryMetaFor(id, "", 3, 3, time.Now().Unix())); err != nil {
		t.Fatal(err)
	}
	s.recoveryHooks.remove = func(p string) error {
		if p == metaPath {
			return removeErr
		}
		return os.Remove(p)
	}
	if err := sess.Drop(); !errors.Is(err, removeErr) {
		t.Fatalf("Drop 应报告 meta 删除失败: %v", err)
	}
	if _, err := os.Stat(partPath); err != nil {
		t.Fatal("meta 未删掉时 part 必须保留")
	}
	s.recoveryHooks.remove = nil
	if err := sess.Drop(); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{metaPath, partPath} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("Drop 后仍存在 %s: %v", p, err)
		}
	}
}

// ---------- SweepRecovery ----------

func countRecoveryLocks(s *Store) int {
	entries, _ := os.ReadDir(s.recoveryDir())
	n := 0
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".lock-") {
			n++
		}
	}
	return n
}

func TestRecoverySweepSkipsActiveAndCleansOrphans(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	if err := sess.Begin(4); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("abcd")); err != nil {
		t.Fatal(err)
	}
	// 进度时间很旧，但会话仍持锁 → 不能删
	if err := sess.Checkpoint(recoveryMetaFor(id, "", 4, 4, 1)); err != nil {
		t.Fatal(err)
	}
	locksBefore := countRecoveryLocks(s)
	future := time.Now().Unix() + 1000
	if files, _, err := s.SweepRecovery(future); err != nil || files != 0 {
		t.Fatalf("活跃会话不应被清: files=%d err=%v", files, err)
	}
	sess.Release()
	if files, freed, err := s.SweepRecovery(future); err != nil || files != 2 || freed <= 0 {
		t.Fatalf("释放后应删除 meta+part: files=%d freed=%d err=%v", files, freed, err)
	}
	if countRecoveryLocks(s) != locksBefore || locksBefore != recoveryShards {
		t.Fatalf("稳定锁文件被误删: before=%d after=%d", locksBefore, countRecoveryLocks(s))
	}
	for _, p := range []string{s.recoveryMetaPath(id), s.recoveryPartPath(id)} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("文件仍存在 %s: %v", p, err)
		}
	}

	// 孤儿 part（无 meta、mtime 很旧）用 mtime 回退清掉
	orphan := RecoveryIdentityFor("orphan", "h", "r", "d")
	op := s.recoveryPartPath(orphan)
	if err := os.WriteFile(op, make([]byte, 17), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Unix(time.Now().Unix()-10000, 0)
	if err := os.Chtimes(op, old, old); err != nil {
		t.Fatal(err)
	}
	if files, freed, err := s.SweepRecovery(future); err != nil || files != 1 || freed != 17 {
		t.Fatalf("孤儿 part 应被清: files=%d freed=%d err=%v", files, freed, err)
	}
	if _, err := os.Stat(op); !os.IsNotExist(err) {
		t.Fatal("孤儿 part 仍在")
	}
	if countRecoveryLocks(s) != recoveryShards {
		t.Fatal("稳定锁文件在孤儿清理后应保持不变")
	}
}

func TestRecoverySweepUsesProgressTimeNotMtime(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	if err := sess.Begin(3); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("xyz")); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	if err := sess.Checkpoint(recoveryMetaFor(id, "", 3, 3, now)); err != nil {
		t.Fatal(err)
	}
	sess.Release()

	// 文件 mtime 很旧，但进度时间是 now → 按进度时间判定为新鲜
	old := time.Unix(now-10000, 0)
	for _, p := range []string{s.recoveryPartPath(id), s.recoveryMetaPath(id)} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if files, _, err := s.SweepRecovery(now - 100); err != nil || files != 0 {
		t.Fatalf("新鲜进度不应被 mtime 误删: files=%d err=%v", files, err)
	}

	// 把进度时间调旧，同样的文件应被清掉
	stale := recoveryMetaFor(id, sha256Hex([]byte("xyz")), 3, 3, now-10000)
	b, _ := json.Marshal(stale)
	if err := os.WriteFile(s.recoveryMetaPath(id), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if files, _, err := s.SweepRecovery(now - 100); err != nil || files != 2 {
		t.Fatalf("旧进度 pair 应被清: files=%d err=%v", files, err)
	}
}

func TestRecoverySweepPartialDelegatesToRecoveryNamespace(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	// 新 namespace 孤儿
	op := s.recoveryPartPath(id)
	if err := os.WriteFile(op, make([]byte, 9), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Unix(time.Now().Unix()-10000, 0)
	if err := os.Chtimes(op, old, old); err != nil {
		t.Fatal(err)
	}
	// 旧 namespace 孤儿
	legacy := "http:https://example.com/legacy.bin"
	lp, _ := s.PartialPaths(legacy)
	if err := os.WriteFile(lp, make([]byte, 4), 0o644); err != nil {
		t.Fatal(err)
	}
	if files, _, err := s.SweepPartial(time.Now().Unix() + 1000); err != nil || files != 2 {
		t.Fatalf("SweepPartial 应同时委托清理新 namespace: files=%d err=%v", files, err)
	}
	if _, err := os.Stat(op); !os.IsNotExist(err) {
		t.Fatal("新 namespace 孤儿未被 SweepPartial 清理")
	}
	if _, err := os.Stat(lp); !os.IsNotExist(err) {
		t.Fatal("旧 namespace 孤儿未被清理")
	}
}

// ---------- ImportLegacy ----------

func TestRecoveryImportLegacyDoubleLockAndNoURLDial(t *testing.T) {
	var dials atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dials.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	defer sess.Release()

	cacheKey := "legacy:blob:1"
	oldPart, oldMeta := s.PartialPaths(cacheKey)
	provisional := []byte("provisional-bytes")
	if err := os.WriteFile(oldPart, provisional, 0o644); err != nil {
		t.Fatal(err)
	}
	// 旧 metadata 里埋一个会暴露凭据的 URL；导入过程绝不能解析/拨号它。
	if err := s.WritePartial(cacheKey, PartialMeta{
		URL:          srv.URL + "/secret?token=DO_NOT_DIAL",
		ETag:         `"weak-but-never-read"`,
		LastModified: "Wed, 21 Oct 2026 07:28:00 GMT",
		Size:         int64(len(provisional) + 100),
		Have:         int64(len(provisional)),
	}); err != nil {
		t.Fatal(err)
	}

	// 旧 part 被外部 FD 持严格 flock → 导入必须 busy，且旧配对原样保留
	guard, err := os.OpenFile(oldPart, os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(guard.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.ImportLegacy(cacheKey, 1000); !errors.Is(err, ErrRecoveryBusy) {
		t.Fatalf("旧 part 被锁时应 busy: %v", err)
	}
	if _, err := os.Stat(oldPart); err != nil {
		t.Fatal("busy 失败不得删旧 part")
	}
	if _, err := os.Stat(oldMeta); err != nil {
		t.Fatal("busy 失败不得删旧 meta")
	}
	if _, err := os.Stat(s.recoveryMetaPath(id)); !os.IsNotExist(err) {
		t.Fatal("busy 失败不得发布新 meta")
	}
	if n := len(s.fills); n != 0 {
		t.Fatalf("BeginFill 登记未释放: fills=%d", n)
	}
	_ = syscall.Flock(int(guard.Fd()), syscall.LOCK_UN)
	guard.Close()

	m, err := sess.ImportLegacy(cacheKey, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if m.Have != int64(len(provisional)) || m.PrefixSHA256 != sha256Hex(provisional) || m.CacheKey != cacheKey {
		t.Fatalf("导入 meta 不符: %+v", m)
	}
	if _, err := os.Stat(oldPart); !os.IsNotExist(err) {
		t.Fatal("成功后旧 part 应删除")
	}
	if _, err := os.Stat(oldMeta); !os.IsNotExist(err) {
		t.Fatal("成功后旧 meta 应删除")
	}
	if dials.Load() != 0 {
		t.Fatalf("导入过程不应拨号旧 URL，实际拨号 %d 次", dials.Load())
	}

	// 新会话 Load 可读到导入字节，且 meta 中没有 URL 字段
	sess.Release()
	sess2 := newRecoverySession(t, s, id)
	defer sess2.Release()
	loaded, r, err := sess2.Load(id)
	if err != nil || loaded == nil {
		t.Fatalf("导入后 Load 失败: %v", err)
	}
	data, _ := io.ReadAll(r)
	r.Close()
	if string(data) != string(provisional) {
		t.Fatalf("导入字节不符: %q", data)
	}
	raw, _ := os.ReadFile(s.recoveryMetaPath(id))
	for _, needle := range []string{"DO_NOT_DIAL", srv.URL, "etag", "last_modified", "url"} {
		if bytes.Contains(raw, []byte(needle)) {
			t.Fatalf("新 meta 不应保存 %q: %s", needle, raw)
		}
	}
}

func TestRecoveryImportLegacyUnsupportedFlockFailsClosed(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	defer sess.Release()
	cacheKey := "legacy:unsupported"
	oldPart, _ := s.PartialPaths(cacheKey)
	if err := os.WriteFile(oldPart, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	// 让旧 part 的严格 flock 报不支持：fail closed，旧配对保留。
	s.recoveryHooks.flock = func(fd int, how int) error {
		// 新会话自己的 flock 已完成；这里只影响 ImportLegacy 的旧 part flock
		if fd != int(sess.lockFD.Fd()) {
			return syscall.ENOTSUP
		}
		return syscall.Flock(fd, how)
	}
	if _, err := sess.ImportLegacy(cacheKey, 100); !errors.Is(err, ErrRecoveryUnsupported) {
		t.Fatalf("不支持 flock 应 fail closed: %v", err)
	}
	if _, err := os.Stat(oldPart); err != nil {
		t.Fatal("fail closed 后旧 part 必须保留")
	}
}

// 核验不过就丢弃进度：meta 记录 Have 大于实际文件长度时无法验证剩余前缀，
// Load 返回「无恢复点」，上层 Drop 后整份重下（不报错）。
func TestRecoveryLoadDiscardsShortenedPart(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	if err := sess.Begin(10); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	m := recoveryMetaFor(id, "", 5, 10, time.Now().Unix())
	if err := sess.Checkpoint(m); err != nil {
		t.Fatal(err)
	}
	sess.Release()

	// 模拟崩溃：meta 仍写 Have=8，实际数据只剩 5 字节。
	m8 := recoveryMetaFor(id, sha256Hex([]byte("hello")), 8, 10, time.Now().Unix())
	writeSlotMetaForTest(t, s, id, m8)
	sess2 := newRecoverySession(t, s, id)
	defer sess2.Release()
	loaded, r, err := sess2.Load(id)
	if err != nil || loaded != nil || r != nil {
		if r != nil {
			r.Close()
		}
		t.Fatalf("丢尾应丢弃进度而不是续传: loaded=%v err=%v", loaded, err)
	}
}

// writeSlotMetaForTest 直接写一个双槽容器，用于构造「记录比实际数据长」的崩溃现场。
func writeSlotMetaForTest(t *testing.T, s *Store, id string, m *RecoveryMeta) {
	t.Helper()
	fi, err := os.Lstat(s.recoveryPartPath(id))
	if err != nil {
		t.Fatal(err)
	}
	dev, ino, err := dataInode(fi)
	if err != nil {
		t.Fatal(err)
	}
	var epoch [16]byte
	for i := range epoch {
		epoch[i] = 0xAB
	}
	b, err := encodeRecoverySlot(recoverySlot{index: 0, seq: 1, epoch: epoch, dev: dev, ino: ino, meta: m})
	if err != nil {
		t.Fatal(err)
	}
	c := make([]byte, recoveryContainerBytes)
	copy(c, b)
	if err := os.WriteFile(s.recoveryMetaPath(id), c, 0o644); err != nil {
		t.Fatal(err)
	}
}

// 崩溃丢尾时从「最后一个文件覆盖得到且校验通过」的进度点续传，而不是整份重下；
// 若没有任何进度点覆盖得到，则丢弃进度。
func TestRecoveryLoadResumesFromOlderVerifiedSample(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	if err := sess.Begin(10); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := sess.SaveProgress(recoveryMetaFor(id, "", 5, 10, time.Now().Unix())); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("world")); err != nil {
		t.Fatal(err)
	}
	if err := sess.SaveProgress(recoveryMetaFor(id, "", 10, 10, time.Now().Unix())); err != nil {
		t.Fatal(err)
	}
	sess.Release()

	loaded0, err := ReadRecoveryMetaSnapshot(s.recoveryMetaPath(id), id)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded0.Samples) != 2 || loaded0.Samples[1].Have != 10 {
		t.Fatalf("应保留两个进度点: %+v", loaded0.Samples)
	}

	// 崩溃：文件只剩前 5 字节，最新进度点(10)覆盖不到。
	if err := os.Truncate(s.recoveryPartPath(id), 5); err != nil {
		t.Fatal(err)
	}
	sess2 := newRecoverySession(t, s, id)
	loaded, r, err := sess2.Load(id)
	if err != nil || loaded == nil || r == nil {
		t.Fatalf("应回退到较早进度点续传: err=%v", err)
	}
	body, _ := io.ReadAll(r)
	r.Close()
	if string(body) != "hello" || loaded.Have != 5 || loaded.PrefixSHA256 != sha256Hex([]byte("hello")) {
		t.Fatalf("续传点不符: have=%d body=%q", loaded.Have, body)
	}
	if len(loaded.Samples) != 1 || loaded.Samples[0].Have != 5 {
		t.Fatalf("回退后应丢弃超出进度点: %+v", loaded.Samples)
	}
	sess2.Release()

	// 再截到 3 字节：没有进度点覆盖得到 → 丢弃进度。
	if err := os.Truncate(s.recoveryPartPath(id), 3); err != nil {
		t.Fatal(err)
	}
	sess3 := newRecoverySession(t, s, id)
	defer sess3.Release()
	m3, r3, err3 := sess3.Load(id)
	if err3 != nil {
		t.Fatalf("无覆盖进度点应静默丢弃而非报错: %v", err3)
	}
	if m3 != nil || r3 != nil {
		if r3 != nil {
			r3.Close()
		}
		t.Fatalf("无覆盖进度点时应丢弃: %v", m3)
	}
}

// 回退到较早进度点后必须还能继续保存进度并完成 checkpoint；否则丢尾崩溃
// 的续传会在写进度时因槽代际校验失败而被迫整份重下。
func TestRecoveryLoadRewindThenContinueProgress(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	if err := sess.Begin(10); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := sess.SaveProgress(recoveryMetaFor(id, "", 5, 10, time.Now().Unix())); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("world")); err != nil {
		t.Fatal(err)
	}
	if err := sess.SaveProgress(recoveryMetaFor(id, "", 10, 10, time.Now().Unix())); err != nil {
		t.Fatal(err)
	}
	sess.Release()

	if err := os.Truncate(s.recoveryPartPath(id), 5); err != nil {
		t.Fatal(err)
	}
	sess2 := newRecoverySession(t, s, id)
	loaded, r, err := sess2.Load(id)
	if err != nil || loaded == nil || r == nil {
		t.Fatalf("应回退到较早进度点: err=%v", err)
	}
	if loaded.Have != 5 {
		t.Fatalf("回退点不符: have=%d", loaded.Have)
	}
	if _, err := io.Copy(io.Discard, r); err != nil {
		t.Fatal(err)
	}
	r.Close()
	if _, err := sess2.Append([]byte("world")); err != nil {
		t.Fatal(err)
	}
	if err := sess2.SaveProgress(recoveryMetaFor(id, "", 10, 10, time.Now().Unix())); err != nil {
		t.Fatalf("回退后保存进度失败: %v", err)
	}
	if err := sess2.Checkpoint(recoveryMetaFor(id, "", 10, 10, time.Now().Unix())); err != nil {
		t.Fatalf("回退后 checkpoint 失败: %v", err)
	}
	sess2.Release()

	sess3 := newRecoverySession(t, s, id)
	defer sess3.Release()
	m, r3, err := sess3.Load(id)
	if err != nil {
		t.Fatalf("回退续传后再次加载失败: %v", err)
	}
	if m == nil || r3 == nil {
		t.Fatal("回退续传后应能继续恢复")
	}
	defer r3.Close()
	body, _ := io.ReadAll(r3)
	if string(body) != "helloworld" || m.Have != 10 {
		t.Fatalf("回退续传结果不符: have=%d body=%q", m.Have, body)
	}
}

// v2 代码必须能读 v1 meta（没有 samples，退化为单点）。
func TestRecoveryLoadAcceptsV1SinglePoint(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	if err := sess.Begin(10); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	m := recoveryMetaFor(id, "", 5, 10, time.Now().Unix())
	if err := sess.SaveProgress(m); err != nil {
		t.Fatal(err)
	}
	sess.Release()

	// 改写成 v1 形态：版本 1、无 samples。
	v1 := recoveryMetaFor(id, sha256Hex([]byte("hello")), 5, 10, time.Now().Unix())
	v1.Version = 1
	v1.Samples = nil
	writeSlotMetaForTest(t, s, id, v1)

	sess2 := newRecoverySession(t, s, id)
	defer sess2.Release()
	loaded, r, err := sess2.Load(id)
	if err != nil || loaded == nil || r == nil {
		t.Fatalf("v1 meta 应可读: err=%v", err)
	}
	body, _ := io.ReadAll(r)
	r.Close()
	if string(body) != "hello" || loaded.Have != 5 {
		t.Fatalf("v1 单点续传不符: have=%d body=%q", loaded.Have, body)
	}
}
