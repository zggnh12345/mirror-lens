package metrics

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func renderMetrics(t *testing.T) string {
	t.Helper()
	r := Enable()
	t.Cleanup(Disable)
	rec := httptest.NewRecorder()
	r.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	return rec.Body.String()
}

// sampleValue 取一条样本的数值；序列还不存在时返回 0（增量断言用）。
func sampleValue(t *testing.T, body, series string) uint64 {
	t.Helper()
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, prefix+series+" ") {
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
	}
	return 0
}

func hasSeries(body, series string) bool {
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, prefix+series) {
			return true
		}
	}
	return false
}

// 预检分母与分类必须同时导出：只有 capped 没有分母时，任何「未预检比例」
// 都算不出来，也无法区分容量不足与请求取消。
func TestPreflightCountersExported(t *testing.T) {
	before := renderMetrics(t)
	PreflightTargets(3)
	PreflightSkippedReason("known_off")
	PreflightSkippedReason("cancelled")
	PreflightProbe("no_range")
	PreflightProbe("range_ok")
	after := renderMetrics(t)

	if got := sampleValue(t, after, "preflight_targets_total") - sampleValue(t, before, "preflight_targets_total"); got != 3 {
		t.Fatalf("preflight_targets_total 增量=%d，期望 3", got)
	}
	if got := sampleValue(t, after, `preflight_skipped_total{reason="known_off"}`) -
		sampleValue(t, before, `preflight_skipped_total{reason="known_off"}`); got != 1 {
		t.Fatalf("known_off 增量=%d，期望 1", got)
	}
	if got := sampleValue(t, after, `preflight_skipped_total{reason="cancelled"}`) -
		sampleValue(t, before, `preflight_skipped_total{reason="cancelled"}`); got != 1 {
		t.Fatalf("cancelled 增量=%d，期望 1", got)
	}
	if got := sampleValue(t, after, `preflight_probe_total{result="no_range"}`) -
		sampleValue(t, before, `preflight_probe_total{result="no_range"}`); got != 1 {
		t.Fatalf("no_range 增量=%d，期望 1", got)
	}
	// 未知取值必须落进 other，不能凭空造标签。
	PreflightProbe("不存在的取值")
	if !hasSeries(renderMetrics(t), `preflight_probe_total{result="other"}`) {
		t.Fatal("未知 result 应归入 other，避免高基数标签")
	}
}

// 恢复阶段耗时：总耗时/哈希/同步/锁/发布必须分开导出，
// 否则「续传慢」只能看到一个混合数字，无法判断慢在磁盘、CPU 还是锁。
func TestRecoveryTimingExported(t *testing.T) {
	before := renderMetrics(t)
	RecoveryLoad(120*time.Millisecond, 1<<20, 30*time.Millisecond, 5*time.Millisecond)
	RecoveryLockWait(2 * time.Millisecond)
	RecoveryPublish(3 * time.Millisecond)
	RecoveryStatePreserved()
	after := renderMetrics(t)

	if got := sampleValue(t, after, "recovery_load_seconds_count") - sampleValue(t, before, "recovery_load_seconds_count"); got != 1 {
		t.Fatalf("recovery_load_seconds_count 增量=%d，期望 1", got)
	}
	if got := sampleValue(t, after, "recovery_load_hash_seconds_count") - sampleValue(t, before, "recovery_load_hash_seconds_count"); got != 1 {
		t.Fatalf("recovery_load_hash_seconds_count 增量=%d，期望 1", got)
	}
	if got := sampleValue(t, after, "recovery_load_sync_seconds_count") - sampleValue(t, before, "recovery_load_sync_seconds_count"); got != 1 {
		t.Fatalf("recovery_load_sync_seconds_count 增量=%d，期望 1", got)
	}
	if got := sampleValue(t, after, "recovery_lock_wait_seconds_count") - sampleValue(t, before, "recovery_lock_wait_seconds_count"); got != 1 {
		t.Fatalf("recovery_lock_wait_seconds_count 增量=%d，期望 1", got)
	}
	if got := sampleValue(t, after, "recovery_publish_seconds_count") - sampleValue(t, before, "recovery_publish_seconds_count"); got != 1 {
		t.Fatalf("recovery_publish_seconds_count 增量=%d，期望 1", got)
	}
	if got := sampleValue(t, after, "recovery_load_prefix_bytes_total") - sampleValue(t, before, "recovery_load_prefix_bytes_total"); got != 1<<20 {
		t.Fatalf("prefix bytes 增量=%d，期望 %d", got, 1<<20)
	}
	if got := sampleValue(t, after, "recovery_state_preserved_total") - sampleValue(t, before, "recovery_state_preserved_total"); got != 1 {
		t.Fatalf("state_preserved 增量=%d，期望 1", got)
	}
}

// 一次策略缺失事件只记一个原因，同时旧计数 +1（保持既有 dashboard 口径）。
func TestAuthPolicyMissingReasonSingleEvent(t *testing.T) {
	before := renderMetrics(t)
	beforeReasons := AuthPolicyMissingReasons()
	AuthPolicyMissingReason("policy_host_missing")
	after := renderMetrics(t)
	afterReasons := AuthPolicyMissingReasons()

	if got := sampleValue(t, after, "auth_policy_missing_total") - sampleValue(t, before, "auth_policy_missing_total"); got != 1 {
		t.Fatalf("旧计数增量=%d，期望 1", got)
	}
	if got := sampleValue(t, after, `auth_policy_missing_reason_total{reason="policy_host_missing"}`) -
		sampleValue(t, before, `auth_policy_missing_reason_total{reason="policy_host_missing"}`); got != 1 {
		t.Fatalf("reason 增量=%d，期望 1", got)
	}
	total := uint64(0)
	for _, v := range afterReasons {
		total += v
	}
	beforeTotal := uint64(0)
	for _, v := range beforeReasons {
		beforeTotal += v
	}
	if total-beforeTotal != 1 {
		t.Fatalf("reason 维度总增量=%d，期望 1（同一事件不得记两次）", total-beforeTotal)
	}
	if hasSeries(after, "auth_policy_missing_reason_total ") {
		t.Fatal("不得输出不带标签的同名序列（会与带标签版本形成不兼容的两套样本）")
	}
}

// reset 的原因必须是封闭集合：新增原因（restart_required）要能被记录，
// 未知取值落 other，不能造出高基数标签。
func TestRecoveryStateResetReasonsClosed(t *testing.T) {
	before := renderMetrics(t)
	RecoveryStateReset("restart_required")
	RecoveryStateReset("不存在的取值")
	after := renderMetrics(t)

	if got := sampleValue(t, after, `recovery_state_reset_total{reason="restart_required"}`) -
		sampleValue(t, before, `recovery_state_reset_total{reason="restart_required"}`); got != 1 {
		t.Fatalf("restart_required 增量=%d，期望 1", got)
	}
	if got := sampleValue(t, after, `recovery_state_reset_total{reason="other"}`) -
		sampleValue(t, before, `recovery_state_reset_total{reason="other"}`); got != 1 {
		t.Fatalf("未知原因应落 other，增量=%d", got)
	}
}
