package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

// t3527CreateNode 走面板建源接口创建 Node；AddSource 同事务创建 1 个初始 Endpoint。
func t3527CreateNode(t *testing.T, h http.Handler, ck *http.Cookie, tok, name, address string) int64 {
	t.Helper()
	body := `{"name":"` + name + `","endpoint":{"scheme":"https","address":"` + address + `"}}`
	rec := post(h, "/api/sources", body, map[string]string{"X-CSRF-Token": tok}, ck)
	if rec.Code != http.StatusOK {
		t.Fatalf("建源应 200，得到 %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.ID <= 0 {
		t.Fatalf("建源应返回 id：%s", rec.Body.String())
	}
	return out.ID
}

func t3527EndpointsPath(node int64) string {
	return "/api/sources/" + strconv.FormatInt(node, 10) + "/endpoints"
}

func t3527ListEndpoints(t *testing.T, h http.Handler, node int64, ck *http.Cookie) []store.Endpoint {
	t.Helper()
	rec := get(h, t3527EndpointsPath(node), nil, ck)
	if rec.Code != http.StatusOK {
		t.Fatalf("读取 Endpoint 应 200，得到 %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Endpoints []store.Endpoint `json:"endpoints"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("Endpoint 列表 JSON: %v %s", err, rec.Body.String())
	}
	return out.Endpoints
}

// t3527AddEndpoint 通过批量 PUT 追加一个 Endpoint（POST 已按 5a 废弃）。
func t3527AddEndpoint(t *testing.T, h http.Handler, path string, ck *http.Cookie, tok, url string) *httptest.ResponseRecorder {
	t.Helper()
	eps := t3527ListEndpoints(t, h, nodeIDFromPath(t, path), ck)
	items := make([]map[string]any, 0, len(eps)+1)
	for _, e := range eps {
		items = append(items, map[string]any{
			"id": e.ID, "url": e.Origin, "enabled": e.Enabled,
			"preferred": e.Preferred, "tls_server_name": e.TLSServerName,
		})
	}
	items = append(items, map[string]any{
		"id": 0, "url": url, "enabled": true, "preferred": false, "tls_server_name": "",
	})
	body, _ := json.Marshal(map[string]any{"endpoints": items})
	return put(h, path, string(body), map[string]string{"X-CSRF-Token": tok}, ck)
}

func nodeIDFromPath(t *testing.T, path string) int64 {
	t.Helper()
	parts := strings.Split(strings.Trim(path, "/"), "/")
	id, err := strconv.ParseInt(parts[len(parts)-2], 10, 64)
	if err != nil {
		t.Fatalf("路径中缺少 node id: %s", path)
	}
	return id
}

// T102：Endpoint 配额错误的 API 契约。批量 PUT 超过冻结上限
// N(=store.MaxEndpointsPerNode，不在测试里硬编码) 必须 400，错误体明确为
// endpoint quota exceeded，且不得部分写入（Endpoint 数仍为 N）。
func TestT102_EndpointQuotaAPI400(t *testing.T) {
	st, h := newAuthServer(t, false)
	ck, tok := signedIn(t, st, h)

	node := t3527CreateNode(t, h, ck, tok, "quota-node", "quota.example")
	path := t3527EndpointsPath(node)

	// AddSource 已建立 1 个初始 Endpoint，剩余配额逐个加满，每个都应 200。
	for i := 0; i < store.MaxEndpointsPerNode-1; i++ {
		if rec := t3527AddEndpoint(t, h, path, ck, tok, "https://quota-ep-"+strconv.Itoa(i)+".example"); rec.Code != http.StatusOK {
			t.Fatalf("填充第 %d 个 Endpoint 应 200，得到 %d %s", i, rec.Code, rec.Body.String())
		}
	}
	if got := len(t3527ListEndpoints(t, h, node, ck)); got != store.MaxEndpointsPerNode {
		t.Fatalf("加满后 Endpoint 数应为 N=%d，实际 %d", store.MaxEndpointsPerNode, got)
	}

	// 已达上限，再来一个必须 400 + endpoint quota exceeded。
	over := t3527AddEndpoint(t, h, path, ck, tok, "https://quota-overflow.example")
	if over.Code != http.StatusBadRequest {
		t.Fatalf("超配额应 400，得到 %d %s", over.Code, over.Body.String())
	}
	if !strings.Contains(over.Body.String(), store.ErrEndpointQuota.Error()) {
		t.Fatalf("超配额错误体应含 %q，得到 %s", store.ErrEndpointQuota.Error(), over.Body.String())
	}

	// 状态：拒绝请求没有留下部分写入，Endpoint 数仍为 N。
	if got := len(t3527ListEndpoints(t, h, node, ck)); got != store.MaxEndpointsPerNode {
		t.Fatalf("拒绝后 Endpoint 数应仍为 N=%d，实际 %d（存在部分写入）", store.MaxEndpointsPerNode, got)
	}
}

// T102：重复 Origin 的 API 契约。以规范化等价（大写+尾点+显式默认端口）
// 的写法再次添加已存在的 origin，必须 400 + duplicate endpoint origin，
// 且不新增任何 Endpoint 行。
func TestT102_DuplicateOriginAPI400(t *testing.T) {
	st, h := newAuthServer(t, false)
	ck, tok := signedIn(t, st, h)

	node := t3527CreateNode(t, h, ck, tok, "dup-node", "dup.example")
	path := t3527EndpointsPath(node)
	// 初始 Endpoint origin = https://dup.example:443。
	if got := len(t3527ListEndpoints(t, h, node, ck)); got != 1 {
		t.Fatalf("建源应只有 1 个初始 Endpoint，实际 %d", got)
	}

	// 规范化后与初始 origin 相同：HTTPS://DUP.EXAMPLE.:443 → https://dup.example:443。
	dup := t3527AddEndpoint(t, h, path, ck, tok, "HTTPS://DUP.EXAMPLE.:443")
	if dup.Code != http.StatusBadRequest {
		t.Fatalf("重复 origin 应 400，得到 %d %s", dup.Code, dup.Body.String())
	}
	if !strings.Contains(dup.Body.String(), store.ErrEndpointDuplicate.Error()) {
		t.Fatalf("重复错误体应含 %q，得到 %s", store.ErrEndpointDuplicate.Error(), dup.Body.String())
	}

	// 状态：重复被拒后仍只有 1 个 Endpoint（无部分写入、无重复行）。
	if got := len(t3527ListEndpoints(t, h, node, ck)); got != 1 {
		t.Fatalf("重复被拒后 Endpoint 数应仍为 1，实际 %d", got)
	}
}

// T13：退役最后一个 Endpoint 后的状态。通过 DELETE /api/sources/{id}/endpoints/{eid}
// 退役 Node 下唯一的 Endpoint：Node 仍存活、Endpoint 物理行保留但禁用且带
// 退役后缀、无可选 Endpoint、Node 聚合状态为 disabled。
func TestT13_RetireLastEndpointStateAPI(t *testing.T) {
	st, h := newAuthServer(t, false)
	ck, tok := signedIn(t, st, h)
	hdr := map[string]string{"X-CSRF-Token": tok}

	node := t3527CreateNode(t, h, ck, tok, "t13-node", "t13.example")
	path := t3527EndpointsPath(node)

	before := t3527ListEndpoints(t, h, node, ck)
	if len(before) != 1 || !before[0].Enabled {
		t.Fatalf("建源应有 1 个启用初始 Endpoint，实际 %+v", before)
	}
	ep := before[0]

	// 经 API 退役最后一个 Endpoint。
	del := apiReq(h, http.MethodDelete, path+"/"+strconv.FormatInt(ep.ID, 10), "", hdr, ck)
	if del.Code != http.StatusOK || !strings.Contains(del.Body.String(), `"ok":true`) {
		t.Fatalf("退役最后一个 Endpoint 应 200 ok=true，得到 %d %s", del.Code, del.Body.String())
	}

	// 状态 1：Node 未随最后一个 Endpoint 一起被删除（退役 Endpoint != 删 Node）。
	// 注意 /api/sources/{id} 没有 GET 方法（只有 PATCH/DELETE），这里用 store 直接断言状态；
	// 上面 GET /api/sources/{id}/endpoints 返回 200 本身也已证明 Node 未被删。
	if src, err := st.GetSource(node); err != nil || src == nil {
		t.Fatalf("退役最后一个 Endpoint 后 Node 应仍存在，err=%v", err)
	}

	// 状态 2：活动集合不返回墓碑；墓碑 ID 单独返回；数据库物理行仍保留。
	after := t3527ListEndpoints(t, h, node, ck)
	if len(after) != 0 {
		t.Fatalf("活动集合不应包含退役行，得到 %+v", after)
	}
	rec := get(h, path, nil, ck)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET endpoints 应 200，得到 %d %s", rec.Code, rec.Body.String())
	}
	var state struct {
		Retired []int64 `json:"retired_endpoint_ids"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatalf("GET endpoints JSON: %v", err)
	}
	if len(state.Retired) != 1 || state.Retired[0] != ep.ID {
		t.Fatalf("retired_endpoint_ids 应包含 %d，实际 %v", ep.ID, state.Retired)
	}
	var origin string
	var enabled, preferred int
	if err := st.DB().QueryRow(`SELECT origin,enabled,preferred FROM source_endpoints WHERE id=?`, ep.ID).Scan(&origin, &enabled, &preferred); err != nil {
		t.Fatalf("墓碑物理行应保留: %v", err)
	}
	if enabled != 0 || preferred != 0 || !strings.Contains(origin, "#retired-") {
		t.Fatalf("墓碑行状态错误: origin=%q enabled=%d preferred=%d", origin, enabled, preferred)
	}
	var gen int64
	if err := st.DB().QueryRow(`SELECT gen FROM source_endpoints WHERE id=?`, ep.ID).Scan(&gen); err != nil {
		t.Fatal(err)
	}
	del2 := apiReq(h, http.MethodDelete, path+"/"+strconv.FormatInt(ep.ID, 10), "", hdr, ck)
	if del2.Code != http.StatusNotFound {
		t.Fatalf("再次退役墓碑应 404，得到 %d %s", del2.Code, del2.Body.String())
	}
	var origin2 string
	var gen2 int64
	if err := st.DB().QueryRow(`SELECT origin,gen FROM source_endpoints WHERE id=?`, ep.ID).Scan(&origin2, &gen2); err != nil {
		t.Fatal(err)
	}
	if origin2 != origin || gen2 != gen {
		t.Fatalf("墓碑被二次改写: origin %q->%q gen %d->%d", origin, origin2, gen, gen2)
	}

	// 状态 3：Node 下已无可选 Endpoint（与仅禁用路径等价的最终语义）。
	if _, err := st.SelectEndpoint(node); !errors.Is(err, store.ErrEndpointNotFound) {
		t.Fatalf("退役最后一个 Endpoint 后应无可选 Endpoint，得到 %v", err)
	}

	// 状态 4：列表聚合状态为 disabled，API 与存储状态一致。
	list := get(h, "/api/sources", nil, ck)
	if list.Code != http.StatusOK {
		t.Fatalf("sources 列表应 200，得到 %d %s", list.Code, list.Body.String())
	}
	var out struct {
		Sources []struct {
			ID                int64  `json:"id"`
			EndpointAggregate string `json:"endpoint_aggregate"`
		} `json:"sources"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &out); err != nil {
		t.Fatalf("sources 列表 JSON: %v %s", err, list.Body.String())
	}
	found := false
	for _, x := range out.Sources {
		if x.ID == node {
			found = true
			if x.EndpointAggregate != "disabled" {
				t.Fatalf("无可用 Endpoint 时聚合应为 disabled，实际 %q", x.EndpointAggregate)
			}
		}
	}
	if !found {
		t.Fatal("sources 列表未找到刚创建的 Node")
	}
}

func TestT13_GetPUTRoundTrip(t *testing.T) {
	st, h := newAuthServer(t, false)
	ck, tok := signedIn(t, st, h)
	hdr := map[string]string{"X-CSRF-Token": tok}
	node := t3527CreateNode(t, h, ck, tok, "roundtrip-node", "roundtrip.example")
	path := t3527EndpointsPath(node)

	rec := get(h, path, nil, ck)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET 应 200，得到 %d %s", rec.Code, rec.Body.String())
	}
	var state struct {
		Endpoints []json.RawMessage `json:"endpoints"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	before := t3527ListEndpoints(t, h, node, ck)
	if len(before) != 1 || len(state.Endpoints) != 1 {
		t.Fatalf("夹具应有 1 个活动 Endpoint，state=%d", len(state.Endpoints))
	}
	body, _ := json.Marshal(map[string]any{"endpoints": state.Endpoints})
	rec = put(h, path, string(body), hdr, ck)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET 原样 PUT 应 200，得到 %d %s", rec.Code, rec.Body.String())
	}
	after := t3527ListEndpoints(t, h, node, ck)
	if len(after) != 1 || after[0].Gen != before[0].Gen {
		t.Fatalf("往返不得改变活动集合或 gen: before=%+v after=%+v", before, after)
	}
}

func TestT13_GetPUTRoundTripDisabledEndpointAPI(t *testing.T) {
	st, h := newAuthServer(t, false)
	ck, tok := signedIn(t, st, h)
	hdr := map[string]string{"X-CSRF-Token": tok}
	node := t3527CreateNode(t, h, ck, tok, "disabled-roundtrip-node", "disabled-roundtrip.example")
	path := t3527EndpointsPath(node)

	rec := get(h, path, nil, ck)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET 应 200，得到 %d %s", rec.Code, rec.Body.String())
	}
	var state struct {
		Endpoints []map[string]any `json:"endpoints"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if len(state.Endpoints) != 1 {
		t.Fatalf("夹具应有 1 个 Endpoint，得到 %d", len(state.Endpoints))
	}
	state.Endpoints[0]["enabled"] = false
	state.Endpoints[0]["preferred"] = false
	body, _ := json.Marshal(map[string]any{"endpoints": state.Endpoints})
	rec = put(h, path, string(body), hdr, ck)
	if rec.Code != http.StatusOK {
		t.Fatalf("禁用 Endpoint 应 200，得到 %d %s", rec.Code, rec.Body.String())
	}
	var after struct {
		Endpoints []struct {
			ID      int64 `json:"id"`
			Enabled bool  `json:"enabled"`
			Gen     int64 `json:"gen"`
		} `json:"endpoints"`
	}
	rec = get(h, path, nil, ck)
	if rec.Code != http.StatusOK {
		t.Fatalf("禁用后 GET 应 200，得到 %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &after); err != nil {
		t.Fatal(err)
	}
	if len(after.Endpoints) != 1 || after.Endpoints[0].Enabled {
		t.Fatalf("Endpoint 应处于禁用状态: %+v", after.Endpoints)
	}
	gen := after.Endpoints[0].Gen
	var raw struct {
		Endpoints []json.RawMessage `json:"endpoints"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	body, _ = json.Marshal(map[string]any{"endpoints": raw.Endpoints})
	rec = put(h, path, string(body), hdr, ck)
	if rec.Code != http.StatusOK {
		t.Fatalf("禁用 Endpoint 原样 PUT 应 200，得到 %d %s", rec.Code, rec.Body.String())
	}
	again := t3527ListEndpoints(t, h, node, ck)
	if len(again) != 1 || again[0].Gen != gen || again[0].Enabled {
		t.Fatalf("禁用行往返不得改变状态/gen: gen %d -> %+v", gen, again)
	}
}

func TestT13_GetAllRetiredPUTRequiresConfirmation(t *testing.T) {
	st, h := newAuthServer(t, false)
	ck, tok := signedIn(t, st, h)
	hdr := map[string]string{"X-CSRF-Token": tok}
	node := t3527CreateNode(t, h, ck, tok, "retire-all-gate-node", "retire-all-gate.example")
	path := t3527EndpointsPath(node)
	eps := t3527ListEndpoints(t, h, node, ck)
	if len(eps) != 1 {
		t.Fatalf("夹具应有 1 个 Endpoint，得到 %d", len(eps))
	}
	del := apiReq(h, http.MethodDelete, path+"/"+strconv.FormatInt(eps[0].ID, 10), "", hdr, ck)
	if del.Code != http.StatusOK {
		t.Fatalf("退役应 200，得到 %d %s", del.Code, del.Body.String())
	}
	rec := get(h, path, nil, ck)
	var state struct {
		Endpoints []json.RawMessage `json:"endpoints"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"endpoints": state.Endpoints})
	rec = put(h, path, string(body), hdr, ck)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), store.ErrEndpointRetireAllConfirm.Error()) {
		t.Fatalf("全退役空集合未确认应 400 %s，得到 %d %s", store.ErrEndpointRetireAllConfirm, rec.Code, rec.Body.String())
	}
	body, _ = json.Marshal(map[string]any{"endpoints": []any{}, "confirm_retire_all": true})
	rec = put(h, path, string(body), hdr, ck)
	if rec.Code != http.StatusOK {
		t.Fatalf("显式确认空集合应 200，得到 %d %s", rec.Code, rec.Body.String())
	}
	retired := t3527ListEndpoints(t, h, node, ck)
	if len(retired) != 0 {
		t.Fatalf("全退役后活动集合应为空，得到 %+v", retired)
	}
}
