package main

import "testing"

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
