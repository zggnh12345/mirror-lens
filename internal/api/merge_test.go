package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// addTwoNodes 用面板建源接口建两个 Node（返回各自 source id）。
func addTwoNodes(t *testing.T, h http.Handler, ck *http.Cookie, tok string) (int64, int64) {
	t.Helper()
	type endpoint struct {
		Scheme  string `json:"scheme"`
		Address string `json:"address"`
	}
	type one struct {
		Name     string   `json:"name"`
		Endpoint endpoint `json:"endpoint"`
	}
	mk := func(name, host string) int64 {
		var b one
		b.Name = name
		b.Endpoint.Scheme = "https"
		b.Endpoint.Address = host
		body, _ := json.Marshal(b)
		r := post(h, "/api/sources", string(body), map[string]string{"X-CSRF-Token": tok}, ck)
		if r.Code != 200 {
			t.Fatalf("建源应 200，得到 %d %s", r.Code, r.Body.String())
		}
		var out struct {
			ID int64 `json:"id"`
		}
		if err := json.Unmarshal(r.Body.Bytes(), &out); err != nil || out.ID <= 0 {
			t.Fatalf("建源返回应带 id：%s", r.Body.String())
		}
		return out.ID
	}
	return mk("keep-node", "keep.example.org"), mk("merge-node", "merge.example.org")
}

func patchReq(h http.Handler, path, body string, hdr map[string]string, ck *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	if ck != nil {
		req.AddCookie(ck)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func mergePath(keep int64) string { return "/api/sources/" + strconv.FormatInt(keep, 10) + "/merge" }
func itemPath(id int64) string    { return "/api/sources/" + strconv.FormatInt(id, 10) }

// T106–T111 / §31：合并入口的 HTTP 契约（登录+CSRF+显式确认+逐 Host 冲突拒绝）。
func TestSourceMergeHTTPContract(t *testing.T) {
	st, h := newAuthServer(t, false)
	ck, tok := signedIn(t, st, h)
	keep, merge := addTwoNodes(t, h, ck, tok)
	hdr := map[string]string{"X-CSRF-Token": tok}

	// 1. 无 CSRF → 403。
	if r := post(h, mergePath(keep),
		`{"merge_id":`+strconv.FormatInt(merge, 10)+`,"confirm":true}`, nil, ck); r.Code != 403 {
		t.Fatalf("无 CSRF 应 403，得到 %d %s", r.Code, r.Body.String())
	}
	// 2. confirm 缺省 → 400。
	if r := post(h, mergePath(keep),
		`{"merge_id":`+strconv.FormatInt(merge, 10)+`}`, hdr, ck); r.Code != 400 {
		t.Fatalf("未确认应 400，得到 %d %s", r.Code, r.Body.String())
	}
	// 3. merge_id 非法/等于保留方 → 400。
	if r := post(h, mergePath(keep), `{"merge_id":0,"confirm":true}`, hdr, ck); r.Code != 400 {
		t.Fatalf("非法 merge_id 应 400，得到 %d", r.Code)
	}
	if r := post(h, mergePath(keep),
		`{"merge_id":`+strconv.FormatInt(keep, 10)+`,"confirm":true}`, hdr, ck); r.Code != 400 {
		t.Fatalf("merge_id==keep 应 400，得到 %d", r.Code)
	}
	// 4. 不存在的 Node → 404（ErrMergeInvalidTarget 映射）。
	if r := post(h, mergePath(keep), `{"merge_id":999999,"confirm":true}`, hdr, ck); r.Code != 404 {
		t.Fatalf("不存在应 404，得到 %d %s", r.Code, r.Body.String())
	}
	// 5. 两个真实 Node 逐 Host Realm/Caps 判定不一致 → 409（不自动取并集）。
	r := post(h, mergePath(keep),
		`{"merge_id":`+strconv.FormatInt(merge, 10)+`,"confirm":true}`, hdr, ck)
	if r.Code != 409 {
		t.Fatalf("逐 Host 判定不一致应 409，得到 %d %s", r.Code, r.Body.String())
	}
	// 冲突后双方仍存活（无半合并）：ListSources 只列活跃 Node。
	list, err := st.ListSources()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[int64]bool{}
	for _, x := range list {
		seen[x.ID] = true
	}
	if !seen[keep] || !seen[merge] {
		t.Fatalf("冲突拒绝后双方都应存活：keep=%v merge=%v list=%v", seen[keep], seen[merge], list)
	}
}

// T111：旧 ID（退役合并方）在 /api/sources/{old} 上返回 410 + merged_into/Location。
func TestSourceOldIDReturns410(t *testing.T) {
	st, h := newAuthServer(t, false)
	ck, tok := signedIn(t, st, h)
	keep, merge := addTwoNodes(t, h, ck, tok)

	// 用公开 RetireNode 造退役合并行（真实合并的终态语义）。
	if err := st.RetireNode(merge, keep); err != nil {
		t.Fatal(err)
	}

	hdr := map[string]string{"X-CSRF-Token": tok}
	// PATCH 旧 ID → 410。
	r := patchReq(h, itemPath(merge), `{"name":"should-not-apply"}`, hdr, ck)
	if r.Code != 410 {
		t.Fatalf("退役旧 ID 应 410，得到 %d %s", r.Code, r.Body.String())
	}
	if got := r.Header().Get("Location"); got != itemPath(keep) {
		t.Fatalf("Location 应指向保留方，得到 %q", got)
	}
	if got := r.Header().Get("X-Merged-Into"); got != strconv.FormatInt(keep, 10) {
		t.Fatalf("X-Merged-Into 应为保留方 id，得到 %q", got)
	}
	var body struct {
		MergedInto int64 `json:"merged_into"`
		OldID      int64 `json:"old_id"`
	}
	if err := json.Unmarshal(r.Body.Bytes(), &body); err != nil || body.MergedInto != keep || body.OldID != merge {
		t.Fatalf("410 body 应含 merged_into/old_id：%s", r.Body.String())
	}
	// 保留方 ID 仍可用（不被 410 拦截）。
	r2 := patchReq(h, itemPath(keep), `{"name":"still-usable"}`, hdr, ck)
	if r2.Code == 410 {
		t.Fatalf("活跃保留方不应 410")
	}
}
