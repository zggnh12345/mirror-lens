package cache

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// readRChar 返回本进程累计读入字节数（/proc/self/io rchar）。只用来量取
// 单次同步调用区间内的文件读取量，作为“常规 checkpoint 不重读前缀”的
// 确定性计数证据，而不是拿耗时或整轮进程总 read() 做判断。
func readRChar(t *testing.T) int64 {
	t.Helper()
	b, err := os.ReadFile("/proc/self/io")
	if err != nil {
		t.Skipf("无 /proc/self/io，跳过读取量检查: %v", err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "rchar:") {
			v, err := strconv.ParseInt(strings.TrimSpace(strings.TrimPrefix(line, "rchar:")), 10, 64)
			if err != nil {
				t.Fatalf("解析 rchar 失败: %v", err)
			}
			return v
		}
	}
	t.Skip("未找到 rchar")
	return 0
}

func filledBlob(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*131 + 7)
	}
	return b
}

// 常规 checkpoint 只应依赖增量摘要，不得从文件头重读整个已下载前缀。
// 旧实现在下层 Checkpoint 里无条件 hashFilePrefix(part, Have)：
// 对 4MiB 前缀会读满 4MiB，rchar 增量远超阈值，本用例明确失败。
// Load 与最终校验允许保留线性读取，不在此约束内。
func TestRegularCheckpointDoesNotRereadPrefix(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	defer sess.Release()

	const total = 4 << 20
	const chunk = 1 << 20
	data := filledBlob(total)
	if err := sess.Begin(total); err != nil {
		t.Fatal(err)
	}
	for off := 0; off < total; off += chunk {
		n, err := sess.Append(data[off : off+chunk])
		if err != nil || n != chunk {
			t.Fatalf("append off=%d n=%d err=%v", off, n, err)
		}
	}

	meta := recoveryMetaFor(id, "", total, total, time.Now().Unix())
	before := readRChar(t)
	if err := sess.Checkpoint(meta); err != nil {
		t.Fatalf("checkpoint: %v", err)
	}
	delta := readRChar(t) - before
	// 允许少量杂项读取；旧实现会读 ~total 字节，必超阈值。
	if delta > 512<<10 {
		t.Fatalf("常规 checkpoint 重读了已下载前缀：读取 %d 字节 (Have=%d)", delta, total)
	}

	got, err := readRecoveryMetaStrict(s.recoveryMetaPath(id), id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Have != total || got.Total != total {
		t.Fatalf("meta 长度不符: have=%d total=%d", got.Have, got.Total)
	}
	if want := sha256Hex(data); got.PrefixSHA256 != want {
		t.Fatalf("增量摘要与数据不符: got %s want %s", got.PrefixSHA256, want)
	}
}

// checkpoint 会 Close/重开数据 FD；增量摘要状态必须跨重开延续，
// 后续追加后再次 checkpoint 仍得到整段正确摘要。
func TestCheckpointIncrementalContinuesAcrossReopen(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	defer sess.Release()

	const total = 2 << 20
	const half = total / 2
	data := filledBlob(total)
	if err := sess.Begin(total); err != nil {
		t.Fatal(err)
	}
	if n, err := sess.Append(data[:half]); err != nil || n != half {
		t.Fatalf("append half n=%d err=%v", n, err)
	}
	if err := sess.Checkpoint(recoveryMetaFor(id, "", half, total, time.Now().Unix())); err != nil {
		t.Fatalf("checkpoint half: %v", err)
	}
	if n, err := sess.Append(data[half:]); err != nil || n != total-half {
		t.Fatalf("append rest n=%d err=%v", n, err)
	}
	if err := sess.Checkpoint(recoveryMetaFor(id, "", total, total, time.Now().Unix())); err != nil {
		t.Fatalf("checkpoint full: %v", err)
	}

	got, err := readRecoveryMetaStrict(s.recoveryMetaPath(id), id)
	if err != nil {
		t.Fatal(err)
	}
	if want := sha256Hex(data); got.PrefixSHA256 != want {
		t.Fatalf("跨重开增量摘要不符: got %s want %s", got.PrefixSHA256, want)
	}
}

// 调用方给的摘要只作一致性检查，不能被当成事实：与增量摘要不符时必须拒绝。
func TestCheckpointRejectsForgedPrefixHash(t *testing.T) {
	s := newRecoveryStore(t)
	id := testID()
	sess := newRecoverySession(t, s, id)
	defer sess.Release()

	const total = 64 << 10
	data := filledBlob(total)
	if err := sess.Begin(total); err != nil {
		t.Fatal(err)
	}
	if _, err := sess.Append(data); err != nil {
		t.Fatal(err)
	}
	forged := recoveryMetaFor(id, strings.Repeat("0", 64), total, total, time.Now().Unix())
	if err := sess.Checkpoint(forged); err == nil {
		t.Fatalf("伪造的 prefix hash 应被拒绝")
	}
}
