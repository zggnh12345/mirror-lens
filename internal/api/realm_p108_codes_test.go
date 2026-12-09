package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// G0-REALM-P1-08：任务书 §3.8.8 的 8 个稳定错误码必须可从 handler 返回，
// 客户端不得依赖人类可读文本分支。
func TestG0_REALM_P1_08_StableRealmErrorCodes(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		code   string
		status int
	}{
		{"endpoint missing", store.ErrEndpointNotFound, "realm_endpoint_not_found", 404},
		{"source missing", store.ErrSourceNotFound, "realm_endpoint_not_found", 404},
		{"endpoint retired", store.ErrRealmEndpointRetired, "realm_endpoint_retired", 409},
		{"host not in caps", store.ErrHostCapsNotFound, "realm_host_not_in_caps", 400},
		{"policy row missing", v2auth.ErrPolicyMissing, "realm_policy_not_found", 404},
		{"policy missing sentinel", store.ErrRealmPolicyMissing, "realm_policy_not_found", 404},
		{"gen conflict", store.ErrRealmPolicyGenConflict, "realm_policy_gen_conflict", 409},
		{"put create conflict", store.ErrRealmPolicyExists, "realm_policy_gen_conflict", 409},
		{"preferred conflict", store.ErrRealmPreferredConflict, "realm_preferred_conflict", 500},
		{"invalid realm", store.ErrEndpointInvalid, "realm_invalid", 400},
		{"unknown", errors.New("boom"), "realm_invalid", 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := realmPolicyErrCode(tc.err); got != tc.code {
				t.Fatalf("code: got %q want %q", got, tc.code)
			}
			if got := realmPolicyErrStatus(tc.err); got != tc.status {
				t.Fatalf("status: got %d want %d", got, tc.status)
			}
		})
	}
}

func assertRealmCode(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status: got %d want %d body=%s", rec.Code, status, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body 不是 JSON: %v %s", err, rec.Body.String())
	}
	if got, _ := body["error"].(string); got != code {
		t.Fatalf("error code: got %q want %q body=%s", got, code, rec.Body.String())
	}
}

// 真实 HTTP 出口必须带稳定码，而不只是映射函数本身正确。
func TestG0_REALM_P1_08_HTTPStableCodes(t *testing.T) {
	st, h, ck, id, ep, path := r29RealmFixture(t)

	// 建源会为 caps Host 预置策略；先删掉目标行以覆盖「策略不存在」出口。
	if _, err := st.DB().Exec(`DELETE FROM source_realm_policy WHERE endpoint_id=?`, ep); err != nil {
		t.Fatalf("清空策略: %v", err)
	}
	assertRealmCode(t, policyReq(h, http.MethodGet, path, "", ck, false), 404, "realm_policy_not_found")

	created := policyReq(h, http.MethodPut, path, `{"primary_realm":"https://r.example"}`, ck, true)
	if created.Code != http.StatusOK && created.Code != http.StatusCreated {
		t.Fatalf("创建策略: %d %s", created.Code, created.Body.String())
	}
	assertRealmCode(t, policyReq(h, http.MethodPatch, path, `{}`, ck, true), 400, "realm_invalid")
	assertRealmCode(t, policyReq(h, http.MethodPut, path,
		`{"primary_realm":"https://r.example","expected_policy_gen":-1}`, ck, true), 400, "realm_invalid")

	absent := "/api/sources/" + itoa(id) + "/endpoints/" + itoa(ep) + "/realm-policy?host=absent.example"
	assertRealmCode(t, policyReq(h, http.MethodGet, absent, "", ck, false), 400, "realm_host_not_in_caps")

	missing := "/api/sources/" + itoa(id) + "/endpoints/" + itoa(ep+999) + "/realm-policy?host=quay.io"
	assertRealmCode(t, policyReq(h, http.MethodGet, missing, "", ck, false), 404, "realm_endpoint_not_found")

	assertRealmCode(t, policyReq(h, http.MethodPut, path,
		`{"primary_realm":"https://r2.example","expected_policy_gen":99}`, ck, true), 409, "realm_policy_gen_conflict")

	if err := st.RetireEndpoint(ep); err != nil {
		t.Fatalf("retire: %v", err)
	}
	assertRealmCode(t, policyReq(h, http.MethodGet, path, "", ck, false), 409, "realm_endpoint_retired")
}

// 集合摘要发现多个有效 preferred 时必须 500，不得 409/400 或静默择一。
func TestG0_REALM_P1_08_SummaryPreferredConflictIs500(t *testing.T) {
	st, h, ck, id, _, _ := r29RealmFixture(t)
	second, err := st.AddEndpoint(id, "https://mirror2.example", "")
	if err != nil {
		t.Fatalf("add endpoint: %v", err)
	}
	if _, err := st.DB().Exec(`UPDATE source_endpoints SET preferred=1 WHERE id=?`, second); err != nil {
		t.Fatalf("制造多 preferred: %v", err)
	}
	assertRealmCode(t, policyReq(h, http.MethodGet, "/api/policies?host=quay.io", "", ck, false), 500, "realm_preferred_conflict")
}

// 旧单条路由 GET 也必须把多 preferred 映射为 500 + 稳定码。
func TestG0_REALM_P1_08_LegacySingleRouteConflictIs500(t *testing.T) {
	st, h, ck, id, _, _ := r29RealmFixture(t)
	second, err := st.AddEndpoint(id, "https://mirror2.example", "")
	if err != nil {
		t.Fatalf("add endpoint: %v", err)
	}
	if _, err := st.DB().Exec(`UPDATE source_endpoints SET preferred=1 WHERE id=?`, second); err != nil {
		t.Fatalf("制造多 preferred: %v", err)
	}
	legacy := "/api/policies/" + itoa(id) + "?host=quay.io"
	assertRealmCode(t, policyReq(h, http.MethodGet, legacy, "", ck, false), 500, "realm_preferred_conflict")
}

// DELETE 缺 confirm 属 realm_invalid，且旧 Node 级写仍必须是 legacy 409。
func TestG0_REALM_P1_08_DeleteConfirmAndLegacyWrite(t *testing.T) {
	_, h, ck, id, _, path := r29RealmFixture(t)
	assertRealmCode(t, policyReq(h, http.MethodDelete, path, "", ck, true), 400, "realm_invalid")
	legacy := "/api/policies/" + itoa(id) + "?host=quay.io"
	assertRealmCode(t, policyReq(h, http.MethodPut, legacy, `{"primary_realm":"https://x.example"}`, ck, true), 409, "legacy_policy_endpoint_required")
}
