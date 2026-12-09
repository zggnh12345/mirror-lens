package discover

import "testing"

// EP-P2-01：自动发现/种子建源的 base_url 必须与初始 Endpoint 的规范 origin 同形，
// 不得把未规范化字节写进 sources.base_url。
func TestEP_P2_01_CanonicalSourceBaseURL(t *testing.T) {
	cases := []struct{ host, want string }{
		{"quay.io", "https://quay.io:443"},
		{"Quay.IO.", "https://quay.io:443"},
		{"m.example:8443", "https://m.example:8443"},
	}
	for _, tc := range cases {
		if got := canonicalSourceBaseURL(tc.host); got != tc.want {
			t.Fatalf("canonicalSourceBaseURL(%q)=%q want %q", tc.host, got, tc.want)
		}
	}
	// 无法解析时保留原样，不吞掉错误也不猜测。
	if got := canonicalSourceBaseURL("bad host"); got != "https://bad host" {
		t.Fatalf("invalid host fallback=%q", got)
	}
}
