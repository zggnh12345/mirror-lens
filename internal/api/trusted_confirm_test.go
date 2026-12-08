package api

import (
	"net/http"
	"strings"
	"testing"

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
	// 既不可只给 confirm_host，也不可与普通信任/手工 IP 混用。
	if r := patchJSON(h, "/api/trusted/"+itoa(id), `{"confirm_host":true}`, ck); r.Code != http.StatusBadRequest {
		t.Fatalf("缺绑定字段必须 400: %d %s", r.Code, r.Body.String())
	}
	if r := patchJSON(h, "/api/trusted/"+itoa(id), `{"confirm_host":true,"trusted":true}`, ck); r.Code != http.StatusBadRequest {
		t.Fatalf("confirm_host 混用 trusted 必须 400: %d %s", r.Code, r.Body.String())
	}

	eid, egen, origin, ok, err := st.SourceRouteEndpointInfo(id)
	if err != nil || !ok {
		t.Fatalf("route info: %v %v", ok, err)
	}
	want := store.RelayHost(origin)
	body := `{"confirm_host":true,"endpoint_id":` + itoa(eid) + `,"endpoint_gen":` + itoa(egen) + `,"host":` + quoteJSON(want) + `}`
	// 请求 host 必须与当前路由一致；先验证旧 Host 被拒绝。
	if r := patchJSON(h, "/api/trusted/"+itoa(id), strings.Replace(body, quoteJSON(want), quoteJSON("old.example"), 1), ck); r.Code != http.StatusConflict {
		t.Fatalf("不一致 Host 必须 409: %d %s", r.Code, r.Body.String())
	}

	stubLookup(t, []string{"1.1.1.1"}, nil)
	if r := patchJSON(h, "/api/trusted/"+itoa(id), body, ck); r.Code != http.StatusOK {
		t.Fatalf("合法 confirm_host 必须 200: %d %s", r.Code, r.Body.String())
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
