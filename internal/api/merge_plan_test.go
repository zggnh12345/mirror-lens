package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

func TestMergePlanAPIRoute(t *testing.T) {
	st, h := newTestServer(t)
	ck := setupPanel(t, h)
	a, err := st.AddSource(store.Source{Name: "a", BaseURL: "https://a.example", Status: "usable", Enabled: true, CreateInitialEndpoint: true})
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.AddSource(store.Source{Name: "b", BaseURL: "https://b.example", Status: "usable", Enabled: true, CreateInitialEndpoint: true})
	if err != nil {
		t.Fatal(err)
	}
	if r := get(h, "/api/merge/plan", nil, ck); r.Code != http.StatusBadRequest {
		t.Fatalf("缺参数应 400: %d %s", r.Code, r.Body.String())
	}
	if r := get(h, "/api/merge/plan?keep_id="+itoa(a)+"&merge_id="+itoa(b), nil, ck); r.Code != http.StatusOK {
		t.Fatalf("GET plan: %d %s", r.Code, r.Body.String())
	} else if !strings.Contains(r.Body.String(), `"hosts"`) || !strings.Contains(r.Body.String(), `"conflict"`) {
		t.Fatalf("plan 响应字段不完整: %s", r.Body.String())
	}
	if r := get(h, "/api/merge/plan?keep_id="+itoa(a)+"&merge_id=9999999", nil, ck); r.Code != http.StatusNotFound {
		t.Fatalf("不存在 Node 应 404: %d %s", r.Code, r.Body.String())
	}
}
