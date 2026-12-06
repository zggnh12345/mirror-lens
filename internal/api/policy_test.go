package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

func policyReq(h http.Handler, method, path, body string, ck *http.Cookie, csrf bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if csrf {
		req.Header.Set("X-CSRF-Token", testCSRF)
	}
	if ck != nil {
		req.AddCookie(ck)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// 12c（G0-REALM-P0-01 契约迁移）：旧 Node 级写接口 409；
// 读写改删全部走 Endpoint 级 realm-policy。
func TestPolicyAPISourceLevel(t *testing.T) {
	st, h := newTestServer(t)
	ck := setupPanel(t, h)

	id, err := st.AddSource(store.Source{
		Name: "quay-mirror", BaseURL: "https://mirror.example", Status: "usable",
		Enabled: true, RepoHost: "quay.io",
	})
	if err != nil {
		t.Fatal(err)
	}
	eps, err := st.ListEndpoints(id)
	if err != nil || len(eps) == 0 {
		t.Fatalf("fixture endpoints: %v len=%d", err, len(eps))
	}
	eid := eps[0].ID
	base := "/api/sources/" + itoa(id) + "/endpoints/" + itoa(eid) + "/realm-policy?host=quay.io"

	rec := get(h, "/api/policies", nil, ck)
	if rec.Code != http.StatusOK {
		t.Fatalf("Host 汇总应 200，得到 %d %s", rec.Code, rec.Body.String())
	}
	rec = get(h, "/api/policies?host=quay.io", nil, ck)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "primary_realm") {
		t.Fatalf("策略列表不对: %d %s", rec.Code, rec.Body.String())
	}

	body := `{"primary_realm":"https://quay.io","extra_realms":["https://mirror.example"]}`
	rec = policyReq(h, http.MethodPut, "/api/policies/"+itoa(id)+"?host=quay.io", body, ck, true)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "legacy_policy_endpoint_required") {
		t.Fatalf("旧 Node 级写应 409，得到 %d %s", rec.Code, rec.Body.String())
	}
	rec = policyReq(h, http.MethodDelete, "/api/policies/"+itoa(id)+"?host=quay.io", "", ck, true)
	if rec.Code != http.StatusConflict {
		t.Fatalf("旧 Node 级删应 409，得到 %d %s", rec.Code, rec.Body.String())
	}

	rec = policyReq(h, http.MethodPut, base, body, ck, true)
	if rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
		t.Fatalf("Endpoint 级写入应成功，得到 %d %s", rec.Code, rec.Body.String())
	}
	p, err := st.GetEndpointRealmPolicy(id, eid, "quay.io")
	if err != nil {
		t.Fatal(err)
	}
	if p.PrimaryRealm != "https://quay.io" || len(p.ExtraRealms) != 1 || p.ExtraRealms[0] != "https://mirror.example" {
		t.Fatalf("策略未落库: %+v", p)
	}
	before := p.PolicyGen

	rec = policyReq(h, http.MethodPatch, base, `{"extra_realms":[]}`, ck, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("Endpoint 级 PATCH 应 200，得到 %d %s", rec.Code, rec.Body.String())
	}
	p2, _ := st.GetEndpointRealmPolicy(id, eid, "quay.io")
	if p2.PolicyGen != before+1 || len(p2.ExtraRealms) != 0 || p2.PrimaryRealm != "https://quay.io" {
		t.Fatalf("PATCH 语义不对: %+v", p2)
	}

	rec = get(h, "/api/policy-audit?source_id="+itoa(id), nil, ck)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "source_id") {
		t.Fatalf("策略审计应可读: %d %s", rec.Code, rec.Body.String())
	}

	rec = policyReq(h, http.MethodDelete, base, "", ck, true)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("删除须 confirm=true，得到 %d %s", rec.Code, rec.Body.String())
	}
	rec = policyReq(h, http.MethodDelete, base+"&confirm=true", "", ck, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("Endpoint 级删除应 200，得到 %d %s", rec.Code, rec.Body.String())
	}
	if _, err := st.GetEndpointRealmPolicy(id, eid, "quay.io"); !errors.Is(err, v2auth.ErrPolicyMissing) {
		t.Fatalf("删除后应查不到策略，得到 %v", err)
	}
	// 运行时必须 fail closed，不能退回不受约束的 Realm。
	if _, err := store.NewStorePolicy(st).Resolve(context.Background(), id, "quay.io"); !errors.Is(err, v2auth.ErrPolicyMissing) {
		t.Fatalf("删除策略后运行时必须 fail closed，得到 %v", err)
	}
}

func TestPolicyAPIDeniesMissingCSRF(t *testing.T) {
	st, h := newTestServer(t)
	ck := setupPanel(t, h)
	id, err := st.AddSource(store.Source{
		Name: "q", BaseURL: "https://mirror.example", Status: "usable",
		Enabled: true, RepoHost: "quay.io",
	})
	if err != nil {
		t.Fatal(err)
	}
	eps, err := st.ListEndpoints(id)
	if err != nil || len(eps) == 0 {
		t.Fatalf("fixture endpoints: %v len=%d", err, len(eps))
	}
	body := `{"primary_realm":"https://quay.io","extra_realms":[]}`
	path := "/api/sources/" + itoa(id) + "/endpoints/" + itoa(eps[0].ID) + "/realm-policy?host=quay.io"
	rec := policyReq(h, http.MethodPut, path, body, ck, false)
	if rec.Code == http.StatusOK || rec.Code == http.StatusCreated {
		t.Fatalf("无 CSRF 的策略修改不应成功: %d %s", rec.Code, rec.Body.String())
	}
}
