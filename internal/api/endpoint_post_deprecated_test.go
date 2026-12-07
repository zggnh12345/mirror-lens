package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

// 所有者裁决 5a：POST /endpoints 废弃，首个 Endpoint 也必须走批量 PUT。
func TestEndpointAddPostDeprecated(t *testing.T) {
	st, h := newAuthServer(t, false)
	ck, tok := signedIn(t, st, h)
	hdr := map[string]string{"X-CSRF-Token": tok}
	keep, _ := addTwoNodes(t, h, ck, tok)
	base := "/api/sources/" + strconv.FormatInt(keep, 10) + "/endpoints"

	rec := post(h, base, `{"url":"https://added.example:443"}`, hdr, ck)
	if rec.Code != http.StatusMethodNotAllowed || !strings.Contains(rec.Body.String(), "endpoint_add_removed_use_batch") {
		t.Fatalf("POST 必须 405 且返回明确错误码，得到 %d %s", rec.Code, rec.Body.String())
	}
	if allow := rec.Header().Get("Allow"); !strings.Contains(allow, "PUT") || !strings.Contains(allow, "GET") {
		t.Fatalf("405 必须带 Allow: GET, PUT，得到 %q", allow)
	}

	cur := get(h, base, nil, ck)
	if cur.Code != http.StatusOK {
		t.Fatalf("读取 Endpoint 应 200，得到 %d %s", cur.Code, cur.Body.String())
	}
	var list struct {
		Endpoints []struct {
			ID            int64  `json:"id"`
			Origin        string `json:"origin"`
			Enabled       bool   `json:"enabled"`
			Preferred     bool   `json:"preferred"`
			TLSServerName string `json:"tls_server_name"`
		} `json:"endpoints"`
	}
	if err := json.Unmarshal(cur.Body.Bytes(), &list); err != nil {
		t.Fatalf("列表 JSON: %v %s", err, cur.Body.String())
	}
	items := make([]map[string]any, 0, len(list.Endpoints)+1)
	for _, e := range list.Endpoints {
		items = append(items, map[string]any{
			"id": e.ID, "url": e.Origin, "enabled": e.Enabled,
			"preferred": e.Preferred, "tls_server_name": e.TLSServerName,
		})
	}
	items = append(items, map[string]any{
		"id": 0, "url": "https://added.example:443", "enabled": true,
		"preferred": false, "tls_server_name": "",
	})
	body, _ := json.Marshal(map[string]any{"endpoints": items})
	putRec := put(h, base, string(body), hdr, ck)
	if putRec.Code != http.StatusOK {
		t.Fatalf("批量 PUT 新增首个/后续 Endpoint 应 200，得到 %d %s", putRec.Code, putRec.Body.String())
	}
	after := get(h, base, nil, ck)
	if after.Code != http.StatusOK || !strings.Contains(after.Body.String(), "added.example:443") {
		t.Fatalf("新 Endpoint 未写入: %d %s", after.Code, after.Body.String())
	}
}

// 库内已有重复 preferred 时，合法 payload（仅 1 个 preferred）也必须 409，
// 不得静默归一；API 契约与 store 的 ErrRealmPreferredConflict 对齐。
func TestEndpointBatchHistoricalPreferredConflict409(t *testing.T) {
	st, h := newAuthServer(t, false)
	ck, tok := signedIn(t, st, h)
	hdr := map[string]string{"X-CSRF-Token": tok}
	keep, _ := addTwoNodes(t, h, ck, tok)
	base := "/api/sources/" + strconv.FormatInt(keep, 10) + "/endpoints"

	cur := get(h, base, nil, ck)
	var list struct {
		Endpoints []struct {
			ID            int64  `json:"id"`
			Origin        string `json:"origin"`
			Enabled       bool   `json:"enabled"`
			Preferred     bool   `json:"preferred"`
			TLSServerName string `json:"tls_server_name"`
		} `json:"endpoints"`
	}
	if err := json.Unmarshal(cur.Body.Bytes(), &list); err != nil || len(list.Endpoints) == 0 {
		t.Fatalf("需要 Endpoint: %v %s", err, cur.Body.String())
	}
	if len(list.Endpoints) < 2 {
		seed := make([]map[string]any, 0, 2)
		for _, e := range list.Endpoints {
			seed = append(seed, map[string]any{"id": e.ID, "url": e.Origin,
				"enabled": e.Enabled, "preferred": e.Preferred, "tls_server_name": e.TLSServerName})
		}
		seed = append(seed, map[string]any{"id": 0, "url": "https://second.example:443",
			"enabled": true, "preferred": false, "tls_server_name": ""})
		seedBody, _ := json.Marshal(map[string]any{"endpoints": seed})
		if rec := put(h, base, string(seedBody), hdr, ck); rec.Code != http.StatusOK {
			t.Fatalf("预置第二个 Endpoint 失败: %d %s", rec.Code, rec.Body.String())
		}
		cur = get(h, base, nil, ck)
		if err := json.Unmarshal(cur.Body.Bytes(), &list); err != nil || len(list.Endpoints) < 2 {
			t.Fatalf("需要至少两个 Endpoint: %v %s", err, cur.Body.String())
		}
	}
	if _, err := st.DB().Exec(`UPDATE source_endpoints SET preferred=1
		WHERE node_id=? AND id IN (?,?)`, keep, list.Endpoints[0].ID, list.Endpoints[1].ID); err != nil {
		t.Fatal(err)
	}
	items := make([]map[string]any, 0, len(list.Endpoints))
	for i, e := range list.Endpoints {
		items = append(items, map[string]any{
			"id": e.ID, "url": e.Origin, "enabled": true,
			"preferred": i == 0, "tls_server_name": e.TLSServerName,
		})
	}
	body, _ := json.Marshal(map[string]any{"endpoints": items})
	rec := put(h, base, string(body), hdr, ck)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "realm_preferred_conflict") {
		t.Fatalf("历史重复 preferred 必须 409，得到 %d %s", rec.Code, rec.Body.String())
	}
}
