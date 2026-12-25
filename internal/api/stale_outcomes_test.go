package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/auth"
	"github.com/zggnh12345/mirror-lens/internal/cache"
	"github.com/zggnh12345/mirror-lens/internal/gateway"
	"github.com/zggnh12345/mirror-lens/internal/runner"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// 3.5.39 F06：stale-outcomes 走真实 mux（guard 鉴权）+ 带 Token 事件注入。

func stalePanel(t *testing.T) (http.Handler, *store.Store, *scheduler.Scheduler) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := auth.EnsureAdmin(st); err != nil {
		t.Fatal(err)
	}
	sch := scheduler.New(st, scheduler.Config{Enabled: true, ListTTL: 60 * time.Second, MaxCandidates: 3})
	eng := runner.New(st)
	eng.OnChange(sch.Invalidate)
	cs, err := cache.New(filepath.Join(dir, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	gw := gateway.New(st, gateway.Options{Cache: cs})
	h := New(st, eng, gw, nil, sch)
	return h, st, sch
}

func TestStaleOutcomeAPIGuardAndSnapshot(t *testing.T) {
	h, _, _ := stalePanel(t)
	// 未登录经真实 mux：guard 应回 401/403（证明 guard 已挂载，非裸 handler）。
	anon := get(h, "/api/stale-outcomes", nil, nil)
	if anon.Code == http.StatusOK {
		t.Fatalf("未登录不应 200（guard 未挂载？）: %d", anon.Code)
	}
	ck := setupPanel(t, h)
	rec := get(h, "/api/stale-outcomes", nil, ck)
	if rec.Code != http.StatusOK {
		t.Fatalf("登录后应 200，实际 %d: %s", rec.Code, rec.Body.String())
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
}

func TestStaleOutcomeNoTokenInResponse(t *testing.T) {
	h, st, sch := stalePanel(t)
	ck := setupPanel(t, h)
	// 注入带 ProbeTok 的真实源并经 ReportOutcome 产生 stale 事件：
	// 用旧 epoch 候选走 stale 分支（token_mismatch），其 Token=424242。
	id, err := st.AddSource(store.Source{BaseURL: "http://127.0.0.1:9", Name: "stale-src", Status: "usable", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	c := scheduler.Candidate{ID: id, ProbeTok: 424242}
	sch.ReportOutcome("docker", c, scheduler.OutcomeFail, time.Millisecond, scheduler.Hint{Code: 503, Mode: "single"})
	rec := get(h, "/api/stale-outcomes", nil, ck)
	if rec.Code != http.StatusOK {
		t.Fatalf("应 200，实际 %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(strings.ToLower(body), "\"token\"") {
		t.Fatalf("响应不得含 token 字段: %s", body)
	}
	if strings.Contains(body, "424242") {
		t.Fatalf("响应不得含探针令牌值: %s", body)
	}
	// 事件确实产生（否则上两条断言空转）：items 应非空。
	var parsed struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.Items) == 0 {
		t.Fatalf("注入后快照应非空（断言前提）: %s", body)
	}
	_ = httptest.NewRecorder
}
