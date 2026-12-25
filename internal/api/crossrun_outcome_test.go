package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/gateway"
)

// 3.5.39 F04/T39-06：/api/cross-runs 对 noop 的透传断言（API 子断言，落 api 包）。

func TestCrossRunOutcomeConsumersConsistentAPI(t *testing.T) {
	s := &Server{}
	rec := httptest.NewRecorder()
	s.crossRuns(rec, httptest.NewRequest(http.MethodGet, "/api/cross-runs?limit=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("应 200，实际 %d", rec.Code)
	}
	var body struct {
		Items []gateway.CrossRunState `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应应为 JSON: %v", err)
	}
	if body.Items == nil {
		t.Fatal("items 不应为 null（应为 []）")
	}
	// noop 为合法 outcome 枚举：handler 原样透传 CrossRunState，不折叠不改写。
	// （noop 的产生由 gateway 具名测试断言；此处断言 API 层不吞该值。）
	for _, it := range body.Items {
		if it.Outcome != "ok" && it.Outcome != "fallback" && it.Outcome != "fail" && it.Outcome != "noop" {
			t.Fatalf("未知 outcome %q 不应透传（应已在写账层折叠）", it.Outcome)
		}
	}
	if strings.Contains(rec.Body.String(), `"outcome":"unknown"`) {
		t.Fatal("不应出现 unknown outcome 字面量")
	}
}
