package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

type epP02 struct {
	st  *store.Store
	h   http.Handler
	ck  *http.Cookie
	id  int64
	eps []store.Endpoint
}

func newEPP02(t *testing.T) *epP02 {
	t.Helper()
	st, h := newTestServer(t)
	f := &epP02{st: st, ck: setupPanel(t, h)}
	id, err := st.AddSource(store.Source{
		Name: "p02", BaseURL: "https://p02.example", Status: "usable", Enabled: true,
		DockerCap: store.CapYes, GithubCap: store.CapNo,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.id = id
	if _, err := st.AddEndpoint(id, "https://second.example", ""); err != nil {
		t.Fatal(err)
	}
	f.eps, err = st.ListEndpoints(id)
	if err != nil {
		t.Fatal(err)
	}
	f.h = h
	return f
}

func (f *epP02) origins(t *testing.T) map[string]bool {
	t.Helper()
	eps, err := f.st.ListEndpoints(f.id)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, ep := range eps {
		out[ep.Origin] = ep.Enabled
	}
	return out
}

// 多 Endpoint 时旧 PATCH 改址必须 400，集合与 base_url 不变。
func TestEP_P0_02_PatchRejectsAddressChangeMultiEndpoint(t *testing.T) {
	f := newEPP02(t)
	before := f.origins(t)
	srcBefore, _ := f.st.GetSource(f.id)
	rec := patchJSON(f.h, "/api/sources/"+itoa(f.id),
		`{"endpoint":{"scheme":"https","address":"third.example"}}`, f.ck)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "endpoint_change_requires_endpoints_api") {
		t.Fatalf("改址应 400，得到 %d %s", rec.Code, rec.Body.String())
	}
	after := f.origins(t)
	if len(after) != len(before) {
		t.Fatalf("Endpoint 集合被改写: before=%v after=%v", before, after)
	}
	for o, en := range before {
		if v, ok := after[o]; !ok || v != en {
			t.Fatalf("Endpoint 集合被改写: before=%v after=%v", before, after)
		}
	}
	srcAfter, _ := f.st.GetSource(f.id)
	if srcAfter.BaseURL != srcBefore.BaseURL {
		t.Fatalf("base_url 变化: %q -> %q", srcBefore.BaseURL, srcAfter.BaseURL)
	}
}

// disabled 但未退役的地址可幂等提交，且不得被重新启用。
func TestEP_P0_02_PatchIdempotentForDisabledActive(t *testing.T) {
	f := newEPP02(t)
	var target store.Endpoint
	for _, ep := range f.eps {
		if ep.Origin == "https://second.example:443" {
			target = ep
		}
	}
	if target.ID == 0 {
		t.Fatalf("fixture: %+v", f.eps)
	}
	if err := f.st.SetEndpointEnabled(target.ID, false); err != nil {
		t.Fatal(err)
	}
	rec := patchJSON(f.h, "/api/sources/"+itoa(f.id),
		`{"endpoint":{"scheme":"https","address":"second.example"}}`, f.ck)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"endpoint_changed":false`) {
		t.Fatalf("同址幂等应 200/false，得到 %d %s", rec.Code, rec.Body.String())
	}
	got, _ := f.st.GetEndpoint(target.ID)
	if got == nil || got.Enabled {
		t.Fatalf("disabled Endpoint 被复活: %+v", got)
	}
}

// 退役地址不得通过旧 PATCH 复活。
func TestEP_P0_02_PatchCannotReviveRetired(t *testing.T) {
	f := newEPP02(t)
	var retired store.Endpoint
	for _, ep := range f.eps {
		if ep.Origin == "https://second.example:443" {
			retired = ep
		}
	}
	if retired.ID == 0 {
		t.Fatal("fixture")
	}
	if err := f.st.RetireEndpoint(retired.ID); err != nil {
		t.Fatal(err)
	}
	rec := patchJSON(f.h, "/api/sources/"+itoa(f.id),
		`{"endpoint":{"scheme":"https","address":"second.example"}}`, f.ck)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("退役地址应 400，得到 %d %s", rec.Code, rec.Body.String())
	}
	eps, _ := f.st.ListEndpoints(f.id)
	for _, ep := range eps {
		if ep.ID == retired.ID && (ep.Enabled || !strings.Contains(ep.Origin, "#retired-")) {
			t.Fatalf("退役行被改写: %+v", ep)
		}
	}
}

// 纯元数据 PATCH 不受影响；nodes 别名同样拒绝改址。
func TestEP_P0_02_MetadataOnlyAndNodeAlias(t *testing.T) {
	f := newEPP02(t)
	before := f.origins(t)
	rec := patchJSON(f.h, "/api/sources/"+itoa(f.id), `{"name":"renamed"}`, f.ck)
	if rec.Code != http.StatusOK {
		t.Fatalf("元数据 PATCH 应 200，得到 %d %s", rec.Code, rec.Body.String())
	}
	after := f.origins(t)
	if len(after) != len(before) {
		t.Fatalf("元数据修改不得动 Endpoint: %v -> %v", before, after)
	}
	rec = patchJSON(f.h, "/api/nodes/"+itoa(f.id),
		`{"endpoint":{"scheme":"https","address":"alias.example"}}`, f.ck)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "endpoint_change_requires_endpoints_api") {
		t.Fatalf("nodes 别名改址应 400，得到 %d %s", rec.Code, rec.Body.String())
	}
}
