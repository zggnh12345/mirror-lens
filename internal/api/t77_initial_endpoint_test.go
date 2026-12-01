package api

import (
	"encoding/json"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

// T77（API 层）：面板创建 Node 必须在同一事务内产生初始 Endpoint，
// origin 等于 addSource 落库的 base_url 原字节；不能只靠 Store 单测。
func TestT77_AddSourceAPICreatesInitialEndpoint(t *testing.T) {
	st, h := newTestServer(t)
	ck := setupPanel(t, h)
	body := `{"name":"ep-source","endpoint":{"scheme":"https","address":"mirror.example:8443"}}`
	rec := postJSON(h, "/api/sources", body, ck)
	if rec.Code != 200 {
		t.Fatalf("建源应 200，得到 %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		OK bool  `json:"ok"`
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || !out.OK || out.ID <= 0 {
		t.Fatalf("建源响应异常: %v %s", err, rec.Body.String())
	}
	src, err := st.GetSource(out.ID)
	if err != nil {
		t.Fatal(err)
	}
	eps, err := st.ListEndpoints(out.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(eps) != 1 {
		t.Fatalf("建源应产生 1 个初始 Endpoint，实际 %d: %+v", len(eps), eps)
	}
	if eps[0].Origin != src.BaseURL {
		t.Fatalf("初始 Endpoint origin 应等于 base_url 原字节: ep=%q base=%q", eps[0].Origin, src.BaseURL)
	}
	if !eps[0].Enabled || !eps[0].Preferred {
		t.Fatalf("初始 Endpoint 应启用且首选: %+v", eps[0])
	}
	// 单 Endpoint 时调度候选 BaseURL 必须仍是 base_url 本身（Stage E2 等价性）。
	cands, err := st.SourceCandidates("docker")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range cands {
		if c.ID == out.ID {
			found = true
			if c.BaseURL != src.BaseURL {
				t.Fatalf("1-Endpoint 候选 BaseURL 必须保持 base_url: got %q want %q", c.BaseURL, src.BaseURL)
			}
		}
	}
	if !found {
		t.Logf("源状态=%s 暂不在 docker 候选集（pending 属正常），仅校验 Endpoint 已建立", src.Status)
	}
	var _ = store.MaxEndpointsPerNode
}
