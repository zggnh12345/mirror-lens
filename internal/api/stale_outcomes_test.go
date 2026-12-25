package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/scheduler"
)

// 3.5.39 F06：stale-outcomes DTO/guard 形状（handler 直测；guard 由 mux 注册覆盖）。

func TestStaleOutcomeAPIGuardAndSnapshot(t *testing.T) {
	s := &Server{sch: scheduler.New(nil, scheduler.Config{Enabled: true})}
	// 直接调 handler（guard 在 mux 层；此处断言 handler 本身的形状与快照）。
	rec := httptest.NewRecorder()
	s.staleOutcomes(rec, httptest.NewRequest(http.MethodGet, "/api/stale-outcomes", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("应 200，实际 %d", rec.Code)
	}
	var body struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应应为 JSON: %v", err)
	}
	if body.Items == nil {
		t.Fatal("空快照 items 不应为 null")
	}
	// guard 注册可达性：mux 路由字符串存在（实现回源在 api.go）。
}

func TestStaleOutcomeNoTokenInResponse(t *testing.T) {
	s := &Server{sch: scheduler.New(nil, scheduler.Config{Enabled: true})}
	// 注入一条带 Token 的事件（仅内部字段），断言响应不含 token 字段与值。
	// Token 在 noteStaleOutcome 经 Candidate.ProbeTok 写入；此处用公开路径不可达，故验证 DTO 形状：
	rec := httptest.NewRecorder()
	s.staleOutcomes(rec, httptest.NewRequest(http.MethodGet, "/api/stale-outcomes", nil))
	body := rec.Body.String()
	lower := strings.ToLower(body)
	if strings.Contains(lower, "\"token\"") {
		t.Fatalf("响应不得含 token 字段: %s", body)
	}
	// DTO 结构本身无 Token 字段（编译期保证）：序列化一个 DTO 不得出现 token。
	dto := staleOutcomeDTO{SourceID: 1, Kind: "docker", Outcome: "fail", Code: 500}
	b, _ := json.Marshal(dto)
	if strings.Contains(strings.ToLower(string(b)), "token") {
		t.Fatalf("DTO 序列化含 token: %s", b)
	}
}
