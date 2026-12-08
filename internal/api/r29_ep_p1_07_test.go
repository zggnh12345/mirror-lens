package api

import (
	"net/http"
	"strings"
	"testing"
)

// EP-P1-07：旧 PATCH 的地址幂等判断必须对照该 Node 的完整未退役 Origin 集合，
// 而不是只对照 sources.base_url 或 preferred Endpoint。
func TestEP_P1_07_PatchComparesWholeOriginSet(t *testing.T) {
	f := newEPP02(t)
	srcBefore, err := f.st.GetSource(f.id)
	if err != nil {
		t.Fatal(err)
	}
	before := f.origins(t)
	if !before["https://second.example:443"] {
		t.Fatalf("fixture: 非首选 Endpoint 应 enabled: %v", before)
	}
	if strings.Contains(srcBefore.BaseURL, "second.example") {
		t.Fatalf("fixture: base_url 不应是次要地址，实际 %q", srcBefore.BaseURL)
	}
	rec := patchJSON(f.h, "/api/sources/"+itoa(f.id),
		`{"endpoint":{"scheme":"https","address":"second.example"}}`, f.ck)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"endpoint_changed":false`) {
		t.Fatalf("非首选但活动地址应幂等 200/false，得到 %d %s", rec.Code, rec.Body.String())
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
	srcAfter, err := f.st.GetSource(f.id)
	if err != nil {
		t.Fatal(err)
	}
	if srcAfter.BaseURL != srcBefore.BaseURL {
		t.Fatalf("base_url 变化: %q -> %q", srcBefore.BaseURL, srcAfter.BaseURL)
	}
}
