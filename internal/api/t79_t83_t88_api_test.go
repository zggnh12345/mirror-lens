package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// apiReq 是 get/post/put 的通用版本，供 PATCH/DELETE 具名 API 测试使用。
func apiReq(h http.Handler, method, path, body string, hdr map[string]string, ck *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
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

// T79（EP-P0-02 契约迁移）：旧 Node 级 PATCH 不得改址；同址提交幂等 200。
// 地址集合变更的唯一入口是 Endpoint 批量接口，由 EP-P1-08 覆盖。
func TestT79_EditEndpointAPI(t *testing.T) {
	st, h := newAuthServer(t, false)
	ck, tok := signedIn(t, st, h)
	hdr := map[string]string{"X-CSRF-Token": tok}
	keep, _ := addTwoNodes(t, h, ck, tok)

	body := `{"endpoint":{"scheme":"https","address":"edited.example.org:443"}}`
	rec := apiReq(h, http.MethodPatch, "/api/sources/"+strconv.FormatInt(keep, 10), body, hdr, ck)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "endpoint_change_requires_endpoints_api") {
		t.Fatalf("改址应 400，得到 %d %s", rec.Code, rec.Body.String())
	}

	eps := get(h, "/api/sources/"+strconv.FormatInt(keep, 10)+"/endpoints", nil, ck)
	if eps.Code != http.StatusOK {
		t.Fatalf("读取 Endpoint 应 200，得到 %d %s", eps.Code, eps.Body.String())
	}
	var list struct {
		Endpoints []struct {
			Origin  string `json:"origin"`
			Enabled bool   `json:"enabled"`
		} `json:"endpoints"`
	}
	if err := json.Unmarshal(eps.Body.Bytes(), &list); err != nil {
		t.Fatalf("Endpoint 列表 JSON: %v %s", err, eps.Body.String())
	}
	if len(list.Endpoints) == 0 {
		t.Fatal("fixture: 缺少 Endpoint")
	}
	for _, ep := range list.Endpoints {
		if ep.Origin == "https://edited.example.org:443" {
			t.Fatalf("被拒的改址不得产生新 Endpoint: %s", eps.Body.String())
		}
	}
}

// T83：删除 Node 经 API 走退役语义，旧 ID 继续返回 410，不能物理删除历史。
func TestT83_DeleteNodeAPI(t *testing.T) {
	st, h := newAuthServer(t, false)
	ck, tok := signedIn(t, st, h)
	hdr := map[string]string{"X-CSRF-Token": tok}
	keep, merge := addTwoNodes(t, h, ck, tok)
	_ = keep

	rec := apiReq(h, http.MethodDelete, "/api/nodes/"+strconv.FormatInt(merge, 10), "", hdr, ck)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"retired":true`) {
		t.Fatalf("删除 Node 应 200 retired=true，得到 %d %s", rec.Code, rec.Body.String())
	}
	old := get(h, "/api/nodes/"+strconv.FormatInt(merge, 10), nil, ck)
	if old.Code != http.StatusGone {
		t.Fatalf("已删除旧 ID 应 410，得到 %d %s", old.Code, old.Body.String())
	}
	if old.Header().Get("X-Retired") != "deleted" || !strings.Contains(old.Body.String(), `"deleted":true`) {
		t.Fatalf("已删除 Node 应标记 deleted，headers=%v body=%s", old.Header(), old.Body.String())
	}
}

// T88：两个并发编辑携带同一 expected_gen，只能一个成功，另一个必须 409。
func TestT88_ConcurrentEditConflictAPI(t *testing.T) {
	_, cs, h := newCredAPIFixture(t)
	ck := setupPanel(t, h)
	path := "/api/credentials/quay.io"

	first := credReq(h, http.MethodPut, path,
		`{"mode":"bearer_token_basic","username":"u","password":"p"}`, ck, true, true)
	if first.Code != http.StatusOK {
		t.Fatalf("初始化凭据应 200，得到 %d %s", first.Code, first.Body.String())
	}
	rec, ok, err := cs.Get("quay.io")
	if err != nil || !ok {
		t.Fatalf("凭据应可读: ok=%v err=%v", ok, err)
	}
	_ = rec

	var wg sync.WaitGroup
	statuses := make([]int, 2)
	for i := range statuses {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			body := `{"mode":"bearer_token_basic","username":"u2","password":"p2","expected_gen":1}`
			statuses[i] = credReq(h, http.MethodPut, path, body, ck, true, true).Code
		}(i)
	}
	wg.Wait()

	var okCount, conflictCount int
	for _, code := range statuses {
		switch code {
		case http.StatusOK:
			okCount++
		case http.StatusConflict:
			conflictCount++
		default:
			t.Fatalf("并发编辑出现非预期状态 %d", code)
		}
	}
	if okCount != 1 || conflictCount != 1 {
		t.Fatalf("并发编辑应 1 成功 1 冲突，得到 %v", statuses)
	}
}
