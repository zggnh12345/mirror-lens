package store

import (
	"errors"
	"strings"
	"testing"
)

// SN-02：TLS ServerName 的规范化与准入契约。空串表示沿用 Origin Host；
// 非空必须是纯小写 DNS 名，带端口/scheme/IP 字面量/空标签/超长标签一律拒绝。
func TestSN02NormalizeTLSServerNameContract(t *testing.T) {
	tooLongLabel := "example." + strings.Repeat("a", 64)
	tooLongName := strings.Join([]string{
		strings.Repeat("a", 63),
		strings.Repeat("b", 63),
		strings.Repeat("c", 63),
		strings.Repeat("d", 63),
	}, ".") // 255 字节 > 253
	cases := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{name: "大写与尾点归一", in: "EXAMPLE.COM.", want: "example.com"},
		{name: "空串允许并沿用 Origin Host", in: "", want: ""},
		{name: "纯空白等价空串", in: "   ", want: ""},
		{name: "带端口拒绝", in: "example.com:443", wantErr: true},
		{name: "带 scheme 拒绝", in: "https://example.com", wantErr: true},
		{name: "IPv4 字面量拒绝", in: "1.2.3.4", wantErr: true},
		{name: "IPv6 字面量拒绝", in: "::1", wantErr: true},
		{name: "空标签拒绝", in: "a..b", wantErr: true},
		{name: "前导点拒绝", in: ".example.com", wantErr: true},
		{name: "双尾点拒绝", in: "example.com..", wantErr: true},
		{name: "下划线拒绝", in: "bad_name.example.com", wantErr: true},
		{name: "前导连字符拒绝", in: "-bad.example.com", wantErr: true},
		{name: "尾随连字符拒绝", in: "bad-.example.com", wantErr: true},
		{name: "单标签超长拒绝", in: tooLongLabel, wantErr: true},
		{name: "整体超长拒绝", in: tooLongName, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NormalizeTLSServerName(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("应拒绝 %q，实际返回 %q", tc.in, got)
				}
				if !errors.Is(err, ErrEndpointInvalid) {
					t.Fatalf("拒绝必须是 ErrEndpointInvalid，实际 %v", err)
				}
				if got != "" {
					t.Fatalf("拒绝时不得返回可用值，实际 %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("应接受 %q，实际 %v", tc.in, err)
			}
			if got != tc.want {
				t.Fatalf("规范化结果应为 %q，实际 %q", tc.want, got)
			}
		})
	}
}

// SN-02：批量写入口收到非法 SNI 必须整笔失败，且不得落库任何 Endpoint。
func TestSN02BatchUpdateRejectsInvalidSNIWithoutPersisting(t *testing.T) {
	s := openEndpointStore(t)
	n, _ := seedEndpointNode(t, s, "https://sni.example.org")

	var before int
	if err := s.db.QueryRow(`SELECT count(*) FROM source_endpoints WHERE node_id=?`, n).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if before != 1 {
		t.Fatalf("初始应只有一条 Endpoint，实际 %d", before)
	}

	_, err := s.BatchUpdateEndpoints(n, []EndpointUpdate{{
		ID:            0,
		URL:           "https://other.example.org",
		Enabled:       testBool(true),
		Preferred:     testBool(false),
		TLSServerName: "bad..sni",
	}}, false)
	if err == nil {
		t.Fatal("非法 SNI 必须拒绝整笔批量更新")
	}
	if !errors.Is(err, ErrEndpointInvalid) {
		t.Fatalf("非法 SNI 必须返回 ErrEndpointInvalid，实际 %v", err)
	}

	var after, badRows int
	if err := s.db.QueryRow(`SELECT count(*) FROM source_endpoints WHERE node_id=?`, n).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("失败后不得新增 Endpoint：before=%d after=%d", before, after)
	}
	if err := s.db.QueryRow(`SELECT count(*) FROM source_endpoints
		WHERE node_id=? AND (tls_server_name=? OR origin LIKE ?)`,
		n, "bad..sni", "https://other.example.org%").Scan(&badRows); err != nil {
		t.Fatal(err)
	}
	if badRows != 0 {
		t.Fatalf("失败请求不得落库，实际写入 %d 行", badRows)
	}
}
