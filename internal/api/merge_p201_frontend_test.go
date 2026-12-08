package api

import (
	"strings"
	"testing"
)

// G0-REALM-P2-01 复核 P2-3/P2-5：前端必须逐 Host 展示可判别的 Caps/Trust 原始字段，
// 并在冲突时禁用确认按钮；不依赖隐藏字段的视觉巧合。
func TestMergeP201FrontendPlanContract(t *testing.T) {
	raw, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	index := string(raw)
	must := []string{
		`id="mergePlan"`,
		`api('/api/merge/plan?keep_id='`,
		`MERGE_CONFLICT = !!d.conflict`,
		`document.getElementById('mergeGo').disabled = MERGE_CONFLICT || !checked`,
		`h.conflict`,
		`side.cap_status`,
		`side.cap_path_mode`,
		`side.cap_prefix`,
		`side.trust_priority`,
		`side.trust_from`,
		`side.trust_until`,
	}
	for _, m := range must {
		if !strings.Contains(index, m) {
			t.Errorf("合并计划前端契约缺失 %q", m)
		}
	}
	if strings.Count(index, `/api/nodes/merge`) > 1 {
		t.Error("合并提交入口只允许出现一次")
	}
}
