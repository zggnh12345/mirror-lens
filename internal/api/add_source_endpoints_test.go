package api

import (
	"encoding/json"
	"testing"
)

// HTTP 双 IP：面板一次提交 endpoints[]，必须在同一 Node 下创建两个 Endpoint，
// 两个地址各自独立（端口可不同），且只有初始 Endpoint 是首选。
func TestAddSourceEndpointsCreatesDualIPOneNode(t *testing.T) {
	st, h := newTestServer(t)
	ck := setupPanel(t, h)
	body := `{"name":"dual-ip","endpoints":[` +
		`{"scheme":"http","address":"93.184.216.34:8080"},` +
		`{"scheme":"http","address":"[2606:4700:4700::1111]:8081"}]}`
	rec := postJSON(h, "/api/sources", body, ck)
	if rec.Code != 200 {
		t.Fatalf("双 IP 建源应 200，得到 %d %s", rec.Code, rec.Body.String())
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
	if src.BaseURL != "http://93.184.216.34:8080" {
		t.Fatalf("base_url 应取第一个地址: %q", src.BaseURL)
	}
	eps, err := st.ListEndpoints(out.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(eps) != 2 {
		t.Fatalf("应在同一 Node 下创建 2 个 Endpoint，实际 %d: %+v", len(eps), eps)
	}
	want := map[string]bool{
		"http://93.184.216.34:8080":          false,
		"http://[2606:4700:4700::1111]:8081": false,
	}
	preferred := 0
	for _, ep := range eps {
		if ep.NodeID != out.ID {
			t.Fatalf("Endpoint 必须属于同一 Node: ep.node_id=%d want=%d", ep.NodeID, out.ID)
		}
		if _, ok := want[ep.Origin]; !ok {
			t.Fatalf("意外的 Endpoint origin: %q", ep.Origin)
		}
		want[ep.Origin] = true
		if ep.Preferred {
			preferred++
		}
	}
	for origin, seen := range want {
		if !seen {
			t.Fatalf("缺少 Endpoint: %s", origin)
		}
	}
	if preferred != 1 {
		t.Fatalf("双 IP 节点应只有 1 个首选 Endpoint，实际 %d", preferred)
	}
}

func TestAddSourceEndpointsRejectsMoreThanTwo(t *testing.T) {
	_, h := newTestServer(t)
	ck := setupPanel(t, h)
	body := `{"name":"x","endpoints":[` +
		`{"scheme":"http","address":"93.184.216.34:80"},` +
		`{"scheme":"http","address":"[2606:4700:4700::1111]:80"},` +
		`{"scheme":"http","address":"1.1.1.1:80"}]}`
	if rec := postJSON(h, "/api/sources", body, ck); rec.Code != 400 {
		t.Fatalf("超过 2 个 Endpoint 应 400，得到 %d %s", rec.Code, rec.Body.String())
	}
}

func TestAddSourceEndpointsRejectsDuplicate(t *testing.T) {
	_, h := newTestServer(t)
	ck := setupPanel(t, h)
	body := `{"name":"x","endpoints":[` +
		`{"scheme":"http","address":"93.184.216.34:80"},` +
		`{"scheme":"http","address":"93.184.216.34:80"}]}`
	if rec := postJSON(h, "/api/sources", body, ck); rec.Code != 400 {
		t.Fatalf("重复地址应 400，得到 %d %s", rec.Code, rec.Body.String())
	}
}
