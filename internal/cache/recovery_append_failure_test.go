package cache

import (
	"bytes"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 追加写失败（这里用数据 FD 关闭后 part 路径被目录占位强制 ensureData 失败）
// 必须保持增量摘要与真实落盘字节一致，并在 Release 后释放 gate 与锁 FD。
func TestRecoveryAppendWriteErrorKeepsDigestAndReleases(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)

	if err := sess.Begin(9); err != nil {
		t.Fatalf("Begin: %v", err)
	}
	n, err := sess.Append([]byte("abcd"))
	if err != nil || n != 4 {
		t.Fatalf("首次 Append n=%d err=%v，期望 4,nil", n, err)
	}
	if sess.hashed != 4 {
		t.Fatalf("成功后 hashed=%d，期望 4", sess.hashed)
	}
	if got := hexSum(sess); got != sha256Hex([]byte("abcd")) {
		t.Fatalf("成功后增量摘要=%s，期望 %s", got, sha256Hex([]byte("abcd")))
	}

	if err := sess.closeData(); err != nil {
		t.Fatalf("closeData: %v", err)
	}
	if err := os.Remove(sess.part); err != nil {
		t.Fatalf("移除 part: %v", err)
	}
	if err := os.Mkdir(sess.part, 0o755); err != nil {
		t.Fatalf("用目录占位 part: %v", err)
	}

	n, err = sess.Append([]byte("efgh"))
	if err == nil {
		t.Fatal("part 被目录占位时 Append 必须失败")
	}
	if n != 0 {
		t.Fatalf("失败 Append n=%d，期望 0", n)
	}
	if sess.hashed != 4 {
		t.Fatalf("失败追加改动了摘要覆盖长度: hashed=%d，期望 4", sess.hashed)
	}
	if got := hexSum(sess); got != sha256Hex([]byte("abcd")) {
		t.Fatalf("失败追加污染了增量摘要: %s，期望 %s", got, sha256Hex([]byte("abcd")))
	}

	sess.Release()
	if !sess.released || sess.lockFD != nil {
		t.Fatalf("Release 后状态未复位: released=%v lockFD=%v", sess.released, sess.lockFD)
	}

	again, err := s.TryAcquireRecovery(id)
	if err != nil {
		t.Fatalf("追加失败后同 identity 无法重新获取（锁/session 泄漏）: %v", err)
	}
	again.Release()
}

// ImportLegacy 建立的前缀摘要必须能和后续 Append/Checkpoint 连续衔接，
// 重开后 Load 仍通过前缀校验并读到完整内容。
func TestRecoveryImportLegacyThenAppendCheckpoint(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)

	cacheKey := "legacy:append"
	oldPart, _ := s.PartialPaths(cacheKey)
	if err := os.MkdirAll(filepath.Dir(oldPart), 0o755); err != nil {
		t.Fatalf("建旧 partial 目录: %v", err)
	}
	prefix := []byte("hello-")
	if err := os.WriteFile(oldPart, prefix, 0o644); err != nil {
		t.Fatalf("写旧 partial: %v", err)
	}
	total := int64(len(prefix) + len("world"))

	m, err := sess.ImportLegacy(cacheKey, total)
	if err != nil {
		t.Fatalf("ImportLegacy: %v", err)
	}
	if m.Have != int64(len(prefix)) || m.PrefixSHA256 != sha256Hex(prefix) {
		t.Fatalf("导入后 meta have=%d prefix=%s，期望 %d/%s", m.Have, m.PrefixSHA256, len(prefix), sha256Hex(prefix))
	}

	n, err := sess.Append([]byte("world"))
	if err != nil || n != 5 {
		t.Fatalf("导入后 Append n=%d err=%v，期望 5,nil", n, err)
	}
	if err := sess.Checkpoint(recoveryMetaFor(id, "", total, total, time.Now().Unix())); err != nil {
		t.Fatalf("导入后完整 Checkpoint: %v", err)
	}
	if sess.hashed != total {
		t.Fatalf("Checkpoint 后 hashed=%d，期望 %d", sess.hashed, total)
	}
	sess.Release()

	sess2 := newRecoverySession(t, s, id)
	defer sess2.Release()
	m2, rc, err := sess2.Load(id)
	if err != nil {
		t.Fatalf("重开 Load: %v", err)
	}
	if rc == nil {
		t.Fatal("重开 Load 未返回读取器")
	}
	data, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil {
		t.Fatalf("读取恢复内容: %v", err)
	}
	if string(data) != "hello-world" {
		t.Fatalf("恢复内容=%q，期望 hello-world", string(data))
	}
	if m2.Have != total || m2.PrefixSHA256 != sha256Hex([]byte("hello-world")) {
		t.Fatalf("重开 meta have=%d prefix=%s，期望 %d/%s", m2.Have, m2.PrefixSHA256, total, sha256Hex([]byte("hello-world")))
	}
}

// Load 校验已有前缀后继续追加并 checkpoint，必须得到整段正确的增量摘要；
// 重开再 Load 必须能通过前缀校验并读到完整数据。
func TestRecoveryLoadThenAppendCheckpoint(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	const total = 2 << 20
	const half = total / 2
	data := filledBlob(total)

	s1 := newRecoverySession(t, s, id)
	if err := s1.Begin(total); err != nil {
		t.Fatalf("Begin: %v", err)
	}
	if n, err := s1.Append(data[:half]); err != nil || n != half {
		t.Fatalf("首段 Append n=%d err=%v", n, err)
	}
	if err := s1.Checkpoint(recoveryMetaFor(id, "", half, total, time.Now().Unix())); err != nil {
		t.Fatalf("首段 Checkpoint: %v", err)
	}
	s1.Release()

	s2 := newRecoverySession(t, s, id)
	m, rc, err := s2.Load(id)
	if err != nil || rc == nil {
		t.Fatalf("Load 已有前缀: meta=%v rc=%v err=%v", m, rc, err)
	}
	prefix, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil {
		t.Fatalf("读已有前缀: %v", err)
	}
	if !bytes.Equal(prefix, data[:half]) {
		t.Fatalf("Load 前缀长度/内容不符: %d", len(prefix))
	}
	if n, err := s2.Append(data[half:]); err != nil || n != total-half {
		t.Fatalf("续传 Append n=%d err=%v", n, err)
	}
	if err := s2.Checkpoint(recoveryMetaFor(id, "", total, total, time.Now().Unix())); err != nil {
		t.Fatalf("续传后 Checkpoint: %v", err)
	}
	s2.Release()

	s3 := newRecoverySession(t, s, id)
	defer s3.Release()
	m3, rc3, err := s3.Load(id)
	if err != nil || rc3 == nil {
		t.Fatalf("最终 Load: meta=%v rc=%v err=%v", m3, rc3, err)
	}
	full, err := io.ReadAll(rc3)
	_ = rc3.Close()
	if err != nil {
		t.Fatalf("读完整恢复内容: %v", err)
	}
	if !bytes.Equal(full, data) {
		t.Fatalf("最终恢复内容不符: 长度 %d", len(full))
	}
	if m3.Have != total || m3.PrefixSHA256 != sha256Hex(data) {
		t.Fatalf("最终 meta have=%d prefix=%s", m3.Have, m3.PrefixSHA256)
	}
}

func hexSum(sess *RecoverySession) string {
	return hex.EncodeToString(sess.hasher.Sum(nil))
}
