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
