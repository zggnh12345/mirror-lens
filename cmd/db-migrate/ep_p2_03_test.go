package main

import (
	"path/filepath"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store"
)

// EP-P2-03：迁移回填必须复用运行时唯一的规范化与准入规则，
// 不得用 net/url 自造解析把 userinfo/路径/FakeIP 静默带进新模型。
func TestEP_P2_03_BackfillUsesNormalizeAndAdmission(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{"default port explicit", "https://EXAMPLE.com", "https://example.com:443", false},
		{"trailing dot and slash", "https://Example.COM./", "https://example.com:443", false},
		{"explicit http port", "http://mirror.example:8080", "http://mirror.example:8080", false},
		{"userinfo rejected", "https://user:pass@mirror.example", "", true},
		{"path rejected", "https://mirror.example/v2/", "", true},
		{"query rejected", "https://mirror.example?x=1", "", true},
		{"fakeip rejected", "https://198.18.0.4", "", true},
		{"fakeip6 rejected", "https://[fc00::1]", "", true},
		{"bad scheme rejected", "ftp://mirror.example", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			scheme, kind, host, port, origin, err := endpointFromLegacyBaseURL(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("应拒绝 %q，得到 scheme=%s kind=%s host=%s port=%d origin=%s", tc.raw, scheme, kind, host, port, origin)
				}
				return
			}
			if err != nil {
				t.Fatalf("应接受 %q: %v", tc.raw, err)
			}
			if origin != tc.want {
				t.Fatalf("origin: got %q want %q", origin, tc.want)
			}
			if scheme == "" || kind == "" || host == "" || port == 0 {
				t.Fatalf("规范化字段不完整: scheme=%q kind=%q host=%q port=%d", scheme, kind, host, port)
			}
		})
	}
}

// 必须经过真实调用点 backfillEndpointsTx，而不是只测 helper：
// 若调用点回退为内联解析，本测试应重新变红。
func TestEP_P2_03_BackfillCallSiteRejectsAndCanonicalizes(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		wantErr bool
	}{
		{"valid canonicalized", "https://EXAMPLE.com", false},
		{"userinfo rejected", "https://user:pass@mirror.example", true},
		{"path rejected", "https://mirror.example/v2", true},
		{"fakeip rejected", "https://198.18.0.4", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st, err := store.Open(filepath.Join(t.TempDir(), "m.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			id, err := st.AddSource(store.Source{
				BaseURL: "https://ok.example", Name: "legacy", Status: "pending", Enabled: true,
			})
			if err != nil {
				t.Fatalf("fixture: %v", err)
			}
			// 还原成迁移前形态：只有 sources 行、没有 Endpoint，base_url 是原始字节。
			if _, err := st.DB().Exec(`DELETE FROM source_endpoints WHERE node_id=?`, id); err != nil {
				t.Fatal(err)
			}
			if _, err := st.DB().Exec(`UPDATE sources SET base_url=? WHERE id=?`, tc.raw, id); err != nil {
				t.Fatal(err)
			}
			tx, err := st.DB().Begin()
			if err != nil {
				t.Fatal(err)
			}
			err = backfillEndpointsTx(tx)
			var origin, baseURL string
			if err == nil {
				if qerr := tx.QueryRow(`SELECT origin FROM source_endpoints WHERE node_id=?`, id).Scan(&origin); qerr != nil {
					_ = tx.Rollback()
					t.Fatalf("读取回填 origin: %v", qerr)
				}
			}
			if qerr := tx.QueryRow(`SELECT base_url FROM sources WHERE id=?`, id).Scan(&baseURL); qerr != nil {
				_ = tx.Rollback()
				t.Fatalf("读取 sources.base_url: %v", qerr)
			}
			_ = tx.Rollback()
			if tc.wantErr {
				if err == nil {
					t.Fatalf("调用点必须拒绝 %q", tc.raw)
				}
				if baseURL != tc.raw {
					t.Fatalf("拒绝时不得改写 base_url: got %q want %q", baseURL, tc.raw)
				}
				return
			}
			if err != nil {
				t.Fatalf("调用点应接受 %q: %v", tc.raw, err)
			}
			if origin != "https://example.com:443" {
				t.Fatalf("回填 origin 未规范化: %q", origin)
			}
			if baseURL != origin {
				t.Fatalf("§3.9：sources.base_url 必须与 origin 同形: base_url=%q origin=%q", baseURL, origin)
			}
		})
	}
}
