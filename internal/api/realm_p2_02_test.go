package api

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

// P2-02：Endpoint 级 Realm 写入审计必须含 endpoint/host/代次/新旧 Realm，
// 且不写凭据明文。
func TestRealmP202AuditContainsEndpointHostGenOldNew(t *testing.T) {
	st, h := newTestServer(t)
	ck := setupPanel(t, h)
	id, err := st.AddSource(store.Source{
		Name: "audit-mirror", BaseURL: "https://mirror.example", Status: "usable",
		Enabled: true, RepoHost: "quay.io",
	})
	if err != nil {
		t.Fatal(err)
	}
	eps, err := st.ListEndpoints(id)
	if err != nil || len(eps) == 0 {
		t.Fatalf("fixture endpoints: %v %+v", err, eps)
	}
	eid := eps[0].ID
	base := "/api/sources/" + itoa(id) + "/endpoints/" + itoa(eid) + "/realm-policy?host=quay.io"
	body := `{"primary_realm":"https://quay.io","extra_realms":["https://mirror.example"]}`
	rec := policyReq(h, http.MethodPut, base, body, ck, true)
	if rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
		t.Fatalf("PUT 应成功，得到 %d %s", rec.Code, rec.Body.String())
	}
	var detail string
	for i := 0; i < 50 && detail == ""; i++ {
		entries, err := st.ListAudit(100)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if e.Action == "endpoint_policy_update" {
				detail = e.Detail
			}
		}
		if detail == "" {
			time.Sleep(10 * time.Millisecond)
		}
	}
	for _, want := range []string{"endpoint=" + itoa(eid), "host=quay.io", "gen=", "old=", "new=", "https://quay.io"} {
		if !strings.Contains(detail, want) {
			t.Fatalf("审计明细缺 %q: %q", want, detail)
		}
	}
	if strings.Contains(strings.ToLower(detail), "token=") || strings.Contains(strings.ToLower(detail), "password=") {
		t.Fatalf("审计明细不得包含凭据: %q", detail)
	}
}
