package cache

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestRecoveryMetaSizeBoundV2 校验 v2 元数据在最坏现实输入下仍不超过
// 16KiB 冻结上限（任务书 §2：metadata v1 字段表 ≤16KiB；v2 仅追加 samples）。
func TestRecoveryMetaSizeBoundV2(t *testing.T) {
	id := strings.Repeat("a", 64)
	total := int64(1 << 40)
	m := &RecoveryMeta{
		Version:        RecoveryVersion,
		IdentitySHA256: id,
		CacheKey:       strings.Repeat("k", 2048),
		LogicalHost:    strings.Repeat("h", 253),
		Repo:           strings.Repeat("r", 255),
		Digest:         "sha256:" + strings.Repeat("d", 64),
		Total:          total,
		LastSourceKind: "candidate",
		LastSourceID:   1<<62 - 1,
		LastEndpointID: 1<<62 - 1,
	}
	for i := 1; i <= recoverySampleLimit; i++ {
		m.Samples = append(m.Samples, RecoverySample{
			Have:         int64(i) * (total / recoverySampleLimit),
			PrefixSHA256: strings.Repeat("b", 64),
		})
	}
	last := m.Samples[len(m.Samples)-1]
	m.Have = last.Have
	m.PrefixSHA256 = last.PrefixSHA256

	if err := validateRecoveryMeta(m, id); err != nil {
		t.Fatalf("夹具本身应通过校验: %v", err)
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) > recoveryMaxMeta {
		t.Fatalf("meta 序列化 %d 字节，超过上限 %d", len(b), recoveryMaxMeta)
	}
	t.Logf("最坏现实输入 meta 大小 = %d 字节（上限 %d，余量 %d）", len(b), recoveryMaxMeta, recoveryMaxMeta-len(b))
}
