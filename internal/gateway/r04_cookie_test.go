package gateway

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// R-04：所有可达跨 Origin 路径都必须清除 Cookie。
func TestR04_OfficialToCDNStripsCookie(t *testing.T) {
	prev, req := officialBlobCtx(t, "https://registry-1.docker.io/v2/x/blobs/1", "https://cdn.example/blob")
	if err := applyRedirectPolicyWithTrust(req, []*http.Request{prev}, false, nil, testTrust(t, "cdn.example")); err != nil {
		t.Fatalf("命中 allowlist 应放行: %v", err)
	}
	if got := req.Header.Get("Cookie"); got != "" {
		t.Fatalf("O→B 必须清 Cookie，得到 %q", got)
	}
}

func TestR04_BackToOfficialStripsCookie(t *testing.T) {
	prev, req, resolver := officialRedirectFixture(t,
		"https://cdn1.example/blob",
		"https://registry-1.docker.io/v2/x/blobs/2")
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("Cookie", "session=1")
	if err := applyRedirectPolicy(req, []*http.Request{prev}, false, resolver); err != nil {
		t.Fatalf("B→O 应放行: %v", err)
	}
	if req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" {
		t.Fatalf("B→O 必须清 Cookie/Authorization: cookie=%q auth=%q",
			req.Header.Get("Cookie"), req.Header.Get("Authorization"))
	}
}

func TestR04_TokenCrossOriginRedirectRejected(t *testing.T) {
	from, err := url.Parse("https://registry.example/token")
	if err != nil {
		t.Fatal(err)
	}
	to, err := url.Parse("https://evil.example/token")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v2auth.RedirectPolicy(v2auth.RedirectToken, http.MethodGet, from, to, 1); err == nil {
		t.Fatal("Token 跨 Origin 重定向必须拒绝")
	}
}
