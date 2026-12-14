package gateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/redirecttrust"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// officialBlobCtxAt 构造任意官方 Registry 身份下的 blob 重定向夹具。
// 与 officialRedirectFixture 的区别只是逻辑 Host/Origin 可指定，
// 用于验证生产表按 Registry 键隔离。
func officialBlobCtxAt(t *testing.T, logicalHost, origin, from, to string) (*http.Request, *http.Request) {
	t.Helper()
	p := v2auth.PolicySnapshot{
		SourceID: 0, LogicalHost: logicalHost, Official: true,
		CredGen: 1, CredGenKnown: true, Realms: []string{"https://auth.example"},
	}
	ctx := withOfficialIdentity(context.Background(), logicalHost, origin)
	ctx = withInitialHopStateForTest(ctx, p)
	ctx = v2auth.WithInitialOfficialSnapshot(ctx, p)
	ctx = withInitialRedirectHop(ctx, p)
	prev := httptest.NewRequest(http.MethodGet, from, nil)
	req := httptest.NewRequest(http.MethodGet, to, nil).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer secret")
	req.Header.Set("Cookie", "s=1")
	return prev, req
}

// 生产表放行 Docker Hub 官方 CDN：命中后必须剥凭据、标记 CDN、保留签名 query。
func TestProductionAllowlistDockerHubCDNHit(t *testing.T) {
	prev, req := officialBlobCtxAt(t,
		"docker.io", "https://registry-1.docker.io",
		"https://registry-1.docker.io/v2/x/blobs/1",
		"https://production.cloudfront.docker.com/x/blobs/1?sig=abc")
	if err := applyRedirectPolicy(req, []*http.Request{prev}, false, nil); err != nil {
		t.Fatalf("已批准的 Docker Hub CDN 必须放行，得到 %v", err)
	}
	if req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
		t.Fatal("CDN 跳必须清除 Authorization/Cookie")
	}
	if got := req.URL.RawQuery; got != "sig=abc" {
		t.Fatalf("签名 query 必须原样保留，得到 %q", got)
	}
	st, ok := v2auth.RedirectHopStateFromContext(req.Context())
	if !ok || st.Class() != v2auth.RedirectTargetCDN || !st.NoReauth() {
		t.Fatalf("必须分类为 CDN 无认证跳，得到 %+v ok=%v", st, ok)
	}
	if st.Basis() != v2auth.RedirectBasisCDNAllowlist {
		t.Fatalf("依据必须是 cdn_allowlist，得到 %q", st.Basis())
	}
}

// 生产表放行 GHCR 官方 CDN。
func TestProductionAllowlistGHCRCDNHit(t *testing.T) {
	prev, req := officialBlobCtxAt(t,
		"ghcr.io", "https://ghcr.io",
		"https://ghcr.io/v2/x/blobs/1",
		"https://pkg-containers.githubusercontent.com/x/blobs/1?sig=abc")
	if err := applyRedirectPolicy(req, []*http.Request{prev}, false, nil); err != nil {
		t.Fatalf("已批准的 GHCR CDN 必须放行，得到 %v", err)
	}
	if req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
		t.Fatal("CDN 跳必须清除 Authorization/Cookie")
	}
}

// 同一 CloudFront 域下的其它主机名不得因存在 *.cloudfront.docker.com 证书而放行。
func TestProductionAllowlistRejectsSiblingCloudFrontHost(t *testing.T) {
	prev, req := officialBlobCtxAt(t,
		"docker.io", "https://registry-1.docker.io",
		"https://registry-1.docker.io/v2/x/blobs/1",
		"https://evil.cloudfront.docker.com/x/blobs/1")
	err := applyRedirectPolicy(req, []*http.Request{prev}, false, nil)
	if !errors.Is(err, ErrRedirectTargetUntrusted) {
		t.Fatalf("同域未列主机必须拒绝，得到 %v", err)
	}
	var deny *redirecttrust.DenyError
	if !errors.As(err, &deny) || deny.Reason != redirecttrust.DenyNoMatch {
		t.Fatalf("拒绝原因应为 no_match，得到 %v", err)
	}
}

// 条目按 Registry 键隔离：docker.io 不得借用 ghcr.io 的 CDN，反之亦然。
func TestProductionAllowlistIsPerRegistry(t *testing.T) {
	cases := []struct{ host, origin, to string }{
		{"docker.io", "https://registry-1.docker.io", "https://pkg-containers.githubusercontent.com/x/blobs/1"},
		{"ghcr.io", "https://ghcr.io", "https://production.cloudfront.docker.com/x/blobs/1"},
	}
	for _, c := range cases {
		prev, req := officialBlobCtxAt(t, c.host, c.origin, c.origin+"/v2/x/blobs/1", c.to)
		if err := applyRedirectPolicy(req, []*http.Request{prev}, false, nil); !errors.Is(err, ErrRedirectTargetUntrusted) {
			t.Fatalf("%s 不得命中其它 Registry 的 CDN 条目，得到 %v", c.host, err)
		}
	}
}

// 多跳语义不变：即使首跳命中生产表，第二跳未列 Host 仍必须拒绝。
func TestProductionAllowlistMultiHopStillFailsClosed(t *testing.T) {
	prev, first := officialBlobCtxAt(t,
		"docker.io", "https://registry-1.docker.io",
		"https://registry-1.docker.io/v2/x/blobs/1",
		"https://production.cloudfront.docker.com/x/blobs/1")
	if err := applyRedirectPolicy(first, []*http.Request{prev}, false, nil); err != nil {
		t.Fatalf("首跳命中应放行: %v", err)
	}
	second := httptest.NewRequest(http.MethodGet, "https://other.example/blob", nil).WithContext(first.Context())
	err := applyRedirectPolicy(second, []*http.Request{prev, first}, false, nil)
	if !errors.Is(err, ErrRedirectTargetUntrusted) {
		t.Fatalf("第二跳未列 Host 必须拒绝，得到 %v", err)
	}
}
