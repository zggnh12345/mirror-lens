package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/gateway"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

func TestConfirmHostAPIBoundConfirmation(t *testing.T) {
	st, h := newTestServer(t)
	ck := setupPanel(t, h)
	id, err := st.AddSource(store.Source{
		Name:                  "relay",
		BaseURL:               "https://relay.example:8443",
		Status:                "usable",
		Enabled:               true,
		CreateInitialEndpoint: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if r := patchJSON(h, "/api/trusted/"+itoa(id), `{"trusted":true}`, ck); r.Code != http.StatusOK {
		t.Fatalf("trusted=true: %d %s", r.Code, r.Body.String())
	}
	eid, egen, origin, ok, err := st.SourceRouteEndpointInfo(id)
	if err != nil || !ok {
		t.Fatalf("route info: %v %v", ok, err)
	}
	want := store.RelayHost(origin)
	body := `{"confirm_host":true,"endpoint_id":` + itoa(eid) + `,"endpoint_gen":` + itoa(egen) + `,"host":` + quoteJSON(want) + `}`
	// 既不可只给 confirm_host，也不可与普通信任/手工 IP 混用；混用测试
	// 必须带完整绑定字段，否则只是被绑定校验拒绝，测不到混用分支。
	if r := patchJSON(h, "/api/trusted/"+itoa(id), `{"confirm_host":true}`, ck); r.Code != http.StatusBadRequest {
		t.Fatalf("缺绑定字段必须 400: %d %s", r.Code, r.Body.String())
	}
	mixed := strings.Replace(body, `}`, `,"trusted":true}`, 1)
	if r := patchJSON(h, "/api/trusted/"+itoa(id), mixed, ck); r.Code != http.StatusBadRequest {
		t.Fatalf("带完整绑定的 confirm_host 混用 trusted 必须 400: %d %s", r.Code, r.Body.String())
	}

	// 请求 host 必须与当前路由一致；先验证旧 Host 被拒绝。
	if r := patchJSON(h, "/api/trusted/"+itoa(id), strings.Replace(body, quoteJSON(want), quoteJSON("old.example"), 1), ck); r.Code != http.StatusConflict {
		t.Fatalf("不一致 Host 必须 409: %d %s", r.Code, r.Body.String())
	}
	// endpoint_id 也必须绑定；只改 id 的错误请求不能被放行。
	wrongID := strings.Replace(body, `"endpoint_id":`+itoa(eid), `"endpoint_id":`+itoa(eid+1), 1)
	if r := patchJSON(h, "/api/trusted/"+itoa(id), wrongID, ck); r.Code != http.StatusConflict {
		t.Fatalf("不一致 Endpoint ID 必须 409: %d %s", r.Code, r.Body.String())
	}

	stubLookup(t, []string{"1.1.1.1"}, nil)
	if r := patchJSON(h, "/api/trusted/"+itoa(id), body, ck); r.Code != http.StatusOK {
		t.Fatalf("合法 confirm_host 必须 200: %d %s", r.Code, r.Body.String())
	}
}

func TestConfirmHostAPIConfirmedIsIdempotent(t *testing.T) {
	st, h := newTestServer(t)
	ck := setupPanel(t, h)
	id, err := st.AddSource(store.Source{
		Name:                  "relay",
		BaseURL:               "https://relay.example",
		Status:                "usable",
		Enabled:               true,
		CreateInitialEndpoint: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if r := patchJSON(h, "/api/trusted/"+itoa(id), `{"trusted":true}`, ck); r.Code != http.StatusOK {
		t.Fatalf("trusted=true: %d %s", r.Code, r.Body.String())
	}
	eid, egen, origin, ok, err := st.SourceRouteEndpointInfo(id)
	if err != nil || !ok {
		t.Fatalf("route info: %v %v", ok, err)
	}
	want := store.RelayHost(origin)
	if ok, err := st.UpdateRelayPin(id, "3.3.3.3", ""); err != nil || !ok {
		t.Fatalf("UpdateRelayPin: %v %v", ok, err)
	}
	body := `{"confirm_host":true,"endpoint_id":` + itoa(eid) + `,"endpoint_gen":` + itoa(egen) + `,"host":` + quoteJSON(want) + `}`
	if r := patchJSON(h, "/api/trusted/"+itoa(id), body, ck); r.Code != http.StatusOK {
		t.Fatalf("同一 Host 已 confirmed 的再次确认应幂等 200: %d %s", r.Code, r.Body.String())
	}
}

func TestConfirmHostAPIClearsGatewayPinOnRepinFailure(t *testing.T) {
	st, h := newTestServer(t)
	ck := setupPanel(t, h)
	id, err := st.AddSource(store.Source{
		Name:                  "relay",
		BaseURL:               "https://old.example",
		Status:                "usable",
		Enabled:               true,
		CreateInitialEndpoint: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if r := patchJSON(h, "/api/trusted/"+itoa(id), `{"trusted":true}`, ck); r.Code != http.StatusOK {
		t.Fatalf("trusted=true: %d %s", r.Code, r.Body.String())
	}
	_, _, oldOrigin, ok, err := st.SourceRouteEndpointInfo(id)
	if err != nil || !ok {
		t.Fatalf("old route info: %v %v", ok, err)
	}
	if ok, err := st.UpdateRelayPin(id, "3.3.3.3", ""); err != nil || !ok {
		t.Fatalf("UpdateRelayPin: %v %v", ok, err)
	}
	newID, err := st.AddEndpoint(id, "https://relay.example", "")
	if err != nil {
		t.Fatalf("add endpoint: %v", err)
	}
	if err := st.SetEndpointPreferred(newID, true); err != nil {
		t.Fatalf("prefer new endpoint: %v", err)
	}
	eid, egen, origin, ok, err := st.SourceRouteEndpointInfo(id)
	if err != nil || !ok {
		t.Fatalf("route info: %v %v", ok, err)
	}
	if eid != newID {
		t.Fatalf("确认对象应为新 Endpoint %d，实际 %d", newID, eid)
	}
	want := store.RelayHost(origin)
	oldHost := store.RelayHost(oldOrigin)
	srv := h.(*Server)
	srv.gw.SetTrusted([]gateway.TrustedRelay{{
		ID: id, Name: "relay", URL: oldOrigin, PinHost: oldHost,
		PinIPv4: "3.3.3.3", PinState: "confirmed",
	}})
	stubLookup(t, []string{"10.0.0.5"}, nil)
	body := `{"confirm_host":true,"endpoint_id":` + itoa(eid) + `,"endpoint_gen":` + itoa(egen) + `,"host":` + quoteJSON(want) + `}`
	if r := patchJSON(h, "/api/trusted/"+itoa(id), body, ck); r.Code != http.StatusInternalServerError {
		t.Fatalf("重新解析落到内网必须 500: %d %s", r.Code, r.Body.String())
	}
	for _, tr := range srv.gw.TrustedList() {
		if tr.ID == id {
			t.Fatalf("重新解析失败后网关仍保留旧 pin: %+v", tr)
		}
	}
}

func TestConfirmHostAPIRejectionIsAudited(t *testing.T) {
	st, h := newTestServer(t)
	ck := setupPanel(t, h)
	id, err := st.AddSource(store.Source{
		Name: "relay", BaseURL: "https://relay.example", Status: "usable",
		Enabled: true, CreateInitialEndpoint: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if r := patchJSON(h, "/api/trusted/"+itoa(id), `{"trusted":true}`, ck); r.Code != http.StatusOK {
		t.Fatalf("trusted=true: %d %s", r.Code, r.Body.String())
	}
	eid, egen, _, ok, err := st.SourceRouteEndpointInfo(id)
	if err != nil || !ok {
		t.Fatalf("route info: %v %v", ok, err)
	}
	body := `{"confirm_host":true,"endpoint_id":` + itoa(eid) + `,"endpoint_gen":` + itoa(egen) + `,"host":"old.example"}`
	if r := patchJSON(h, "/api/trusted/"+itoa(id), body, ck); r.Code != http.StatusConflict {
		t.Fatalf("错误 Host 必须 409: %d %s", r.Code, r.Body.String())
	}
	var action, detail string
	if err := st.DB().QueryRow(`SELECT action,detail FROM audit WHERE target=? ORDER BY id DESC LIMIT 1`, itoa(id)).Scan(&action, &detail); err != nil {
		t.Fatal(err)
	}
	if action != "trust_host_reconfirm_denied" || !strings.Contains(detail, "endpoint_or_host_mismatch") || !strings.Contains(detail, "endpoint_id=") {
		t.Fatalf("拒绝确认必须独立审计且含原因/endpoint: action=%q detail=%q", action, detail)
	}
}

func TestEndpointRouteChangeRefreshesTrustedSnapshot(t *testing.T) {
	st, h := newTestServer(t)
	ck := setupPanel(t, h)
	id, err := st.AddSource(store.Source{
		Name: "relay", BaseURL: "https://old.example", Status: "usable",
		Enabled: true, CreateInitialEndpoint: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if r := patchJSON(h, "/api/trusted/"+itoa(id), `{"trusted":true}`, ck); r.Code != http.StatusOK {
		t.Fatalf("trusted=true: %d %s", r.Code, r.Body.String())
	}
	oldID, _, _, ok, err := st.SourceRouteEndpointInfo(id)
	if err != nil || !ok {
		t.Fatalf("route info: %v %v", ok, err)
	}
	if ok, err := st.UpdateRelayPin(id, "3.3.3.3", ""); err != nil || !ok {
		t.Fatalf("UpdateRelayPin: %v %v", ok, err)
	}
	srv := h.(*Server)
	if err := srv.syncTrusted(); err != nil {
		t.Fatal(err)
	}
	stubLookup(t, []string{"1.1.1.1"}, nil)
	body := `{"confirm_retire_all":false,"endpoints":[` +
		`{"id":` + itoa(oldID) + `,"url":"https://old.example","enabled":true,"preferred":false},` +
		`{"id":0,"url":"https://new.example","enabled":true,"preferred":true}]}`
	r := putJSON(h, "/api/sources/"+itoa(id)+"/endpoints", body, ck)
	if r.Code != http.StatusOK {
		t.Fatalf("batch add/prefer: %d %s", r.Code, r.Body.String())
	}
	for _, tr := range srv.gw.TrustedList() {
		if tr.ID != id {
			continue
		}
		if !strings.Contains(tr.URL, "new.example") || strings.Contains(tr.URL, "old.example") {
			t.Fatalf("Endpoint 路由变更后网关仍是旧 URL: %q", tr.URL)
		}
		if tr.PinState == "confirmed" || tr.PinIPv4 == "3.3.3.3" {
			t.Fatalf("路由变更后旧确认 pin 未失效: state=%q v4=%q", tr.PinState, tr.PinIPv4)
		}
		return
	}
	t.Fatal("Endpoint 路由变更后网关信任快照里找不到该源")
}

func TestSourceDisableRefreshesTrustedSnapshot(t *testing.T) {
	st, h := newTestServer(t)
	ck := setupPanel(t, h)
	id, err := st.AddSource(store.Source{
		Name: "relay", BaseURL: "https://relay.example", Status: "usable",
		Enabled: true, CreateInitialEndpoint: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if r := patchJSON(h, "/api/trusted/"+itoa(id), `{"trusted":true}`, ck); r.Code != http.StatusOK {
		t.Fatalf("trusted=true: %d %s", r.Code, r.Body.String())
	}
	srv := h.(*Server)
	if err := srv.syncTrusted(); err != nil {
		t.Fatal(err)
	}
	if r := patchJSON(h, "/api/sources/"+itoa(id), `{"enabled":false}`, ck); r.Code != http.StatusOK {
		t.Fatalf("disable source: %d %s", r.Code, r.Body.String())
	}
	for _, tr := range srv.gw.TrustedList() {
		if tr.ID == id {
			t.Fatalf("源停用后网关仍保留信任快照: %+v", tr)
		}
	}
}

func TestTrustedUIHidesConfirmForDisabledSource(t *testing.T) {
	b, err := webFS.ReadFile("web/settings.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "if (x.enabled && (x.pin_state === 'needs_reconfirmation'") {
		t.Fatal("停用的源不得显示“确认新 Host”按钮")
	}
}

func quoteJSON(s string) string {
	// host 为 RelayHost 输出（小写 host[:port]），不含引号/反斜杠；仍做最小 JSON 引用。
	return `"` + s + `"`
}

func TestEnsurePinsSkipsUnconfirmedStates(t *testing.T) {
	for _, state := range []string{"", "needs_reconfirmation", "source_not_routable"} {
		st, _ := newTestServer(t)
		stubLookup(t, []string{"1.1.1.1"}, nil)
		s, _ := newPinServer(t, st)
		id := addRelay(t, st, "https://relay.example")
		if err := st.SetRelayPin(id, state, "", "", 0); err != nil {
			t.Fatal(err)
		}
		if err := s.syncTrusted(); err != nil {
			t.Fatal(err)
		}
		p := pinsOf(t, st)
		if p.PinState == "pending" || p.PinIPv4 != "" || p.PinIPv6 != "" {
			t.Fatalf("state=%q 不得自动重钉，得到 state=%q v4=%q v6=%q", state, p.PinState, p.PinIPv4, p.PinIPv6)
		}
	}
}
