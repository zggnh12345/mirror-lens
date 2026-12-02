package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
)

// §7 Node 资源面：/api/nodes 与 /api/sources 必须同语义，/api/nodes/merge
// 必须与 /api/sources/{keep}/merge 共用 Store 判定与错误码。
func TestNodesAliasResourceSurface(t *testing.T) {
	st, h := newAuthServer(t, false)
	ck, tok := signedIn(t, st, h)
	hdr := map[string]string{"X-CSRF-Token": tok}
	keep, merge := addTwoNodes(t, h, ck, tok)

	// 1. GET /api/nodes 与 GET /api/sources 返回同一集合（按 id 计数）。
	r1 := get(h, "/api/nodes", nil, ck)
	r2 := get(h, "/api/sources", nil, ck)
	if r1.Code != 200 || r2.Code != 200 {
		t.Fatalf("列表应 200，得到 nodes=%d sources=%d", r1.Code, r2.Code)
	}
	var a, b struct {
		Sources []struct {
			ID int64 `json:"id"`
		} `json:"sources"`
	}
	if err := json.Unmarshal(r1.Body.Bytes(), &a); err != nil {
		t.Fatalf("nodes 列表 JSON: %v %s", err, r1.Body.String())
	}
	if err := json.Unmarshal(r2.Body.Bytes(), &b); err != nil {
		t.Fatalf("sources 列表 JSON: %v %s", err, r2.Body.String())
	}
	if len(a.Sources) != len(b.Sources) || len(a.Sources) < 2 {
		t.Fatalf("两套路由集合不一致：nodes=%d sources=%d", len(a.Sources), len(b.Sources))
	}

	// 2. /api/nodes/{id}/endpoints 必须与 sources 子资源一致。
	p := "/api/nodes/" + strconv.FormatInt(keep, 10) + "/endpoints"
	if r := get(h, p, nil, ck); r.Code != 200 {
		t.Fatalf("nodes endpoints 应 200，得到 %d %s", r.Code, r.Body.String())
	}

	// 3. POST /api/nodes/merge 无 CSRF → 403。
	body := `{"keep_id":` + strconv.FormatInt(keep, 10) + `,"merge_id":` + strconv.FormatInt(merge, 10) + `,"confirm":true}`
	if r := post(h, "/api/nodes/merge", body, nil, ck); r.Code != 403 {
		t.Fatalf("无 CSRF 应 403，得到 %d %s", r.Code, r.Body.String())
	}
	// 4. 未确认 → 400。
	bodyNoConfirm := `{"keep_id":` + strconv.FormatInt(keep, 10) + `,"merge_id":` + strconv.FormatInt(merge, 10) + `}`
	if r := post(h, "/api/nodes/merge", bodyNoConfirm, hdr, ck); r.Code != 400 {
		t.Fatalf("未确认应 400，得到 %d %s", r.Code, r.Body.String())
	}
	// 5. keep_id == merge_id → 400。
	same := `{"keep_id":` + strconv.FormatInt(keep, 10) + `,"merge_id":` + strconv.FormatInt(keep, 10) + `,"confirm":true}`
	if r := post(h, "/api/nodes/merge", same, hdr, ck); r.Code != 400 {
		t.Fatalf("相同 id 应 400，得到 %d %s", r.Code, r.Body.String())
	}
	// 6. 两个真实 Node 逐 Host 判定不一致 → 与 /api/sources 相同的 409（不取并集）。
	if r := post(h, "/api/nodes/merge", body, hdr, ck); r.Code != 409 {
		t.Fatalf("逐 Host 不一致应 409，得到 %d %s", r.Code, r.Body.String())
	}
	// 7. 用真实退役语义造旧 ID；/api/nodes 下同样 410 + X-Merged-Into。
	if err := st.RetireNode(merge, keep); err != nil {
		t.Fatalf("退役旧 Node: %v", err)
	}
	r := get(h, "/api/nodes/"+strconv.FormatInt(merge, 10), nil, ck)
	if r.Code != http.StatusGone {
		t.Fatalf("旧 ID 应 410，得到 %d %s", r.Code, r.Body.String())
	}
	if r.Header().Get("X-Merged-Into") != strconv.FormatInt(keep, 10) {
		t.Fatalf("X-Merged-Into 应为 %d，得到 %q", keep, r.Header().Get("X-Merged-Into"))
	}
}
