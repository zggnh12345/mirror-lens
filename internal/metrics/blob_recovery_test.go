package metrics

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

// 计数器是进程级累计值，测试一律用前后快照做增量断言，不假设从 0 开始。
func TestBlobRecoveryCountersIncrement(t *testing.T) {
	before := BlobRecoveryCountersSnapshot()
	BlobRecoveryDigestMismatch()
	BlobRecoveryServe()
	BlobRecoveryServe()
	BlobRecoveryBytes(17)
	BlobRecoveryBytes(25)
	BlobRecoveryBytes(0)  // 零不记
	BlobRecoveryBytes(-9) // 负数不记，避免无符号回绕
	after := BlobRecoveryCountersSnapshot()
	if got, want := after.DigestMismatch-before.DigestMismatch, uint64(1); got != want {
		t.Fatalf("digest mismatch 增量=%d，期望 %d", got, want)
	}
	if got, want := after.Serve-before.Serve, uint64(2); got != want {
		t.Fatalf("serve 增量=%d，期望 %d", got, want)
	}
	if got, want := after.Bytes-before.Bytes, uint64(42); got != want {
		t.Fatalf("bytes 增量=%d，期望 %d", got, want)
	}
}

func blobCounterLine(t *testing.T, body, name string) string {
	t.Helper()
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, prefix+name+" ") {
			return line
		}
	}
	t.Fatalf("/metrics 缺少 %s%s 的样本行", prefix, name)
	return ""
}

func blobCounterValue(t *testing.T, line string) uint64 {
	t.Helper()
	var v uint64
	fields := strings.Fields(line)
	if len(fields) != 2 {
		t.Fatalf("样本行格式错误: %q", line)
	}
	if _, err := fmt.Sscanf(fields[1], "%d", &v); err != nil {
		t.Fatalf("样本行 %q 无法解析: %v", line, err)
	}
	return v
}

// exporter 参照 writeMidfill 接线，三个计数在 /metrics 可见且不带动态 label。
func TestBlobRecoveryCountersExportedWithoutLabels(t *testing.T) {
	r := Enable()
	t.Cleanup(Disable)

	render := func() string {
		rec := httptest.NewRecorder()
		r.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
		return rec.Body.String()
	}
	before := render()

	BlobRecoveryDigestMismatch()
	BlobRecoveryServe()
	BlobRecoveryBytes(2048)
	after := render()

	for _, tc := range []struct {
		name string
		want uint64
	}{
		{"blob_recovery_digest_mismatch_total", 1},
		{"blob_recovery_serve_total", 1},
		{"blob_recovery_bytes_total", 2048},
	} {
		bLine, aLine := blobCounterLine(t, before, tc.name), blobCounterLine(t, after, tc.name)
		if strings.Contains(aLine, "{") {
			t.Fatalf("%s 不应带动态 label: %q", tc.name, aLine)
		}
		if !strings.Contains(after, "# TYPE "+prefix+tc.name+" counter\n") {
			t.Fatalf("%s 缺少 counter 类型声明", tc.name)
		}
		if got := blobCounterValue(t, aLine) - blobCounterValue(t, bLine); got != tc.want {
			t.Fatalf("%s 增量=%d，期望 %d（前后: %q / %q）", tc.name, got, tc.want, bLine, aLine)
		}
	}
}
