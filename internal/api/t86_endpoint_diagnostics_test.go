package api

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

// TestT86EndpointDiagnosticsAPI 证明 API 能把单个 Endpoint 的独立诊断
// 暴露出来，并且 Node 聚合状态同步反映“全部失败”（T86/T87/T112）。
func TestT86EndpointDiagnosticsAPI(t *testing.T) {
	st, h := newAuthServer(t, false)
	ck, _ := signedIn(t, st, h)

	node, err := st.AddSource(store.Source{
		BaseURL: "https://diag.example/",
		Name:    "diag",
		Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	eps, err := st.ListEndpoints(node)
	if err != nil || len(eps) != 1 {
		t.Fatalf("初始 Endpoint: %v %+v", err, eps)
	}
	ep := eps[0]
	for i := 0; i < store.HealthFails; i++ {
		res, err := st.CommitEndpointProbe(store.EndpointProbeCommit{
			NodeID: node, EndpointID: ep.ID, Gen: ep.Gen,
			OK: false, At: int64(1000 + i), Kind: "registry",
			LatencyMS: 50, TLSOK: true, HTTPCode: 500, ErrorText: "upstream 500",
		})
		if err != nil || res != store.EndpointProbeCommitted {
			t.Fatalf("提交失败探测: res=%v err=%v", res, err)
		}
	}

	p := fmt.Sprintf("/api/sources/%d/endpoints/%d/diagnostics", node, ep.ID)
	r := get(h, p, nil, ck)
	if r.Code != 200 {
		t.Fatalf("diagnostics 应 200，得到 %d %s", r.Code, r.Body.String())
	}
	var resp struct {
		SourceID int64          `json:"source_id"`
		Endpoint store.Endpoint `json:"endpoint"`
	}
	if err := json.Unmarshal(r.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.SourceID != node || resp.Endpoint.ID != ep.ID {
		t.Fatalf("诊断身份不对: %+v", resp)
	}
	if resp.Endpoint.Health != "error" || resp.Endpoint.Fails != store.HealthFails {
		t.Fatalf("诊断应 error/fails=%d，实际 health=%q fails=%d",
			store.HealthFails, resp.Endpoint.Health, resp.Endpoint.Fails)
	}
	if resp.Endpoint.HTTPCode != 500 || resp.Endpoint.ErrorText != "upstream 500" {
		t.Fatalf("诊断未保留 HTTP/错误原文: %+v", resp.Endpoint)
	}

	// 列表也必须带同一聚合状态，避免 API 双轨。
	r = get(h, "/api/sources", nil, ck)
	if r.Code != 200 {
		t.Fatalf("sources 应 200，得到 %d %s", r.Code, r.Body.String())
	}
	var list struct {
		Sources []struct {
			ID                int64  `json:"id"`
			EndpointAggregate string `json:"endpoint_aggregate"`
		} `json:"sources"`
	}
	if err := json.Unmarshal(r.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	for _, x := range list.Sources {
		if x.ID == node {
			if x.EndpointAggregate != "abnormal" {
				t.Fatalf("全部 Endpoint 失败应聚合 abnormal，实际 %q", x.EndpointAggregate)
			}
			return
		}
	}
	t.Fatal("sources 列表未找到刚创建的 Node")
}
