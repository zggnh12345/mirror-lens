package registryadapter

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
)

const claimDigest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// claim 字段与 claim 类型都必须私有：包外无法用 ParsedPath{...} 字面量
// 伪造一个带 claim 的 blob 解析结果。这里用反射钉死这一点（编译期无法写
// 一个“外部包不能设置未导出字段”的可运行用例）。
func TestBlobClaimFieldIsUnexportedAndOpaque(t *testing.T) {
	pt := reflect.TypeOf(ParsedPath{})
	f, ok := pt.FieldByName("claim")
	if !ok {
		t.Fatal("ParsedPath 缺少私有字段 claim")
	}
	if f.IsExported() || f.PkgPath == "" {
		t.Fatalf("claim 必须是未导出字段，实得 %+v", f)
	}
	if want := reflect.TypeOf((*blobClaim)(nil)); f.Type != want {
		t.Fatalf("claim 类型=%v，期望 %v", f.Type, want)
	}
	bt := reflect.TypeOf(blobClaim{})
	for _, name := range []string{"host", "repo", "digest"} {
		bf, ok := bt.FieldByName(name)
		if !ok || bf.IsExported() || bf.PkgPath == "" {
			t.Fatalf("blobClaim.%s 必须是未导出字段，实得 %+v", name, bf)
		}
	}
	h, r, d, ok := (ParsedPath{}).BlobClaim()
	if ok || h != "" || r != "" || d != "" {
		t.Fatalf("零值访问器=(%q,%q,%q,%v)，期望全空且 ok=false", h, r, d, ok)
	}
}

// claim 只能由 ParsePath 的严格 blob digest 分支产生；伪造的导出字段
// 字面量、值复制后的改动、以及非 blob 的合法解析都不得带出 claim。
func TestBlobClaimOnlyOnStrictDigest(t *testing.T) {
	a := New("registry-1.docker.io", 0, time.Minute)
	cases := []struct {
		name   string
		path   string
		kind   Kind
		wantOK bool
		host   string
		repo   string
		digest string
	}{
		{"ping", "/v2", KindPing, false, "", "", ""},
		{"ping slash", "/v2/", KindPing, false, "", "", ""},
		{"write", "/v2/library/nginx/blobs/uploads/", KindWrite, false, "", "", ""},
		{"manifest tag", "/v2/library/nginx/manifests/latest", KindManifest, false, "", "", ""},
		{"manifest digest", "/v2/library/nginx/manifests/" + claimDigest, KindManifest, false, "", "", ""},
		{"referrers", "/v2/library/nginx/referrers/" + claimDigest, KindReferrers, false, "", "", ""},
		{"blob hub", "/v2/library/nginx/blobs/" + claimDigest, KindBlob, true,
			"registry-1.docker.io", "library/nginx", claimDigest},
		{"blob ghcr", "/v2/ghcr.io/org/repo/blobs/" + claimDigest, KindBlob, true,
			"ghcr.io", "org/repo", claimDigest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, err := a.ParsePath(tc.path)
			if err != nil {
				t.Fatalf("ParsePath(%q): %v", tc.path, err)
			}
			if p.Kind != tc.kind {
				t.Fatalf("Kind=%v，期望 %v", p.Kind, tc.kind)
			}
			h, r, d, ok := p.BlobClaim()
			if ok != tc.wantOK || h != tc.host || r != tc.repo || d != tc.digest {
				t.Fatalf("BlobClaim()=(%q,%q,%q,%v)，期望 (%q,%q,%q,%v)",
					h, r, d, ok, tc.host, tc.repo, tc.digest, tc.wantOK)
			}
			if tc.wantOK {
				if h != p.Host || r != p.Name || d != p.Ref {
					t.Fatalf("claim 快照与导出字段不一致：claim=(%q,%q,%q) path=(Host=%q,Name=%q,Ref=%q,Repo=%q)",
						h, r, d, p.Host, p.Name, p.Ref, p.Repo)
				}
			}
		})
	}
}

// 非法 digest 分支直接失败，不能留下半截 claim。
func TestBlobClaimRejectsNonStrictDigests(t *testing.T) {
	a := New("registry-1.docker.io", 0, time.Minute)
	for _, path := range []string{
		"/v2/library/nginx/blobs/sha256:short",
		"/v2/library/nginx/blobs/" + strings.ToUpper(claimDigest),
		"/v2/library/nginx/blobs/sha256-" + strings.TrimPrefix(claimDigest, "sha256:"),
		"/v2/library/nginx/blobs/sha512:" + strings.Repeat("a", 128),
		"/v2/library/nginx/blobs/",
		"/v2/library/../nginx/blobs/" + claimDigest,
	} {
		p, err := a.ParsePath(path)
		if err == nil {
			t.Errorf("ParsePath(%q) 不应成功，实得 %+v", path, p)
		}
		if h, r, d, ok := p.BlobClaim(); ok || h != "" || r != "" || d != "" {
			t.Errorf("ParsePath(%q) 失败却带出 claim=(%q,%q,%q,%v)", path, h, r, d, ok)
		}
	}
}

// 同进程复制值有效，但改导出字段不能改 claim，也不能用导出字面量伪造。
func TestBlobClaimCopyAndTamper(t *testing.T) {
	a := New("registry-1.docker.io", 0, time.Minute)
	p, err := a.ParsePath("/v2/ghcr.io/org/repo/blobs/" + claimDigest)
	if err != nil {
		t.Fatal(err)
	}
	wantHost, wantRepo, wantDigest, ok := p.BlobClaim()
	if !ok {
		t.Fatal("严格 blob 路径应带 claim")
	}
	copied := p
	copied.Host = "evil.example"
	copied.Repo = "evil/repo"
	copied.Ref = "sha256:" + strings.Repeat("0", 64)
	gotHost, gotRepo, gotDigest, ok := copied.BlobClaim()
	if !ok || gotHost != wantHost || gotRepo != wantRepo || gotDigest != wantDigest {
		t.Fatalf("改动导出字段后 claim 变了：(%q,%q,%q,%v)", gotHost, gotRepo, gotDigest, ok)
	}
	gotHost, gotRepo, gotDigest, ok = p.BlobClaim()
	if !ok || gotHost != wantHost || gotRepo != wantRepo || gotDigest != wantDigest {
		t.Fatalf("原值 claim 被副本影响：(%q,%q,%q,%v)", gotHost, gotRepo, gotDigest, ok)
	}
	// 包外/测试里用导出字段拼出的 blob ParsedPath 没有 claim。
	forged := ParsedPath{Kind: KindBlob, Host: wantHost, Repo: wantRepo, Name: "org/repo", Ref: wantDigest}
	if h, r, d, ok := forged.BlobClaim(); ok || h != "" || r != "" || d != "" {
		t.Fatalf("字面量伪造出了 claim=(%q,%q,%q,%v)", h, r, d, ok)
	}
}

// blob Plan 必须补 Repo=name、Ref=完整 digest，与 claim 三方一致。
func TestBlobPlanCarriesRepoAndFullDigest(t *testing.T) {
	a := New("registry-1.docker.io", 0, time.Minute)
	for _, tc := range []struct {
		path string
		name string
		host string
	}{
		{"/v2/library/nginx/blobs/" + claimDigest, "library/nginx", "registry-1.docker.io"},
		{"/v2/ghcr.io/org/repo/blobs/" + claimDigest, "org/repo", "ghcr.io"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := a.ParsePath(tc.path)
			if err != nil {
				t.Fatal(err)
			}
			r, err := http.NewRequest(http.MethodGet, "http://gw"+tc.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			plan, err := a.PlanParsed(r, p)
			if err != nil {
				t.Fatal(err)
			}
			if plan.ResourceKind != adapter.ResourceBlob {
				t.Fatalf("ResourceKind=%v，期望 ResourceBlob", plan.ResourceKind)
			}
			if plan.Repo != tc.name {
				t.Fatalf("Plan.Repo=%q，期望 %q", plan.Repo, tc.name)
			}
			if plan.Ref != claimDigest {
				t.Fatalf("Plan.Ref=%q，期望完整 digest %q", plan.Ref, claimDigest)
			}
			if plan.ExpectSHA != strings.TrimPrefix(claimDigest, "sha256:") {
				t.Fatalf("Plan.ExpectSHA=%q", plan.ExpectSHA)
			}
			if !plan.Immutable || !plan.Cacheable {
				t.Fatalf("blob 必须不可变且可缓存：%v/%v", plan.Immutable, plan.Cacheable)
			}
			h, repo, dig, ok := p.BlobClaim()
			if !ok || h != plan.LogicalHost || repo != plan.Repo || dig != plan.Ref {
				t.Fatalf("claim/Plan 不一致：claim=(%q,%q,%q,%v) plan=(%q,%q,%q)",
					h, repo, dig, ok, plan.LogicalHost, plan.Repo, plan.Ref)
			}
			if h != tc.host {
				t.Fatalf("claim host=%q，期望 %q", h, tc.host)
			}
		})
	}
}
