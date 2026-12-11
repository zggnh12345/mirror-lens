package gateway

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/safehttp"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// SN-04：回源 TLS 必须使用 Endpoint 策略里的 tls_server_name，而不是只靠 URL Host。
func TestU4GatewayUsesEndpointSNI(t *testing.T) {
	sniCh := make(chan string, 1)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	srv.TLS = &tls.Config{GetConfigForClient: func(hi *tls.ClientHelloInfo) (*tls.Config, error) {
		select {
		case sniCh <- hi.ServerName:
		default:
		}
		return nil, nil
	}}
	srv.StartTLS()
	defer srv.Close()

	cli := safehttp.New(safehttp.Options{AllowLoopback: true}).Client()
	installSNIDialer(cli, safehttp.New(safehttp.Options{AllowLoopback: true}))
	req, err := http.NewRequestWithContext(v2auth.WithPolicy(context.Background(), v2auth.PolicySnapshot{TLSServerName: "sni.example"}), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	// 自签证书会令握手失败；本测试只验证 ClientHello 的 SNI。
	_, _ = cli.Do(req)
	select {
	case got := <-sniCh:
		if got != "sni.example" {
			t.Fatalf("回源 SNI=%q，期望 sni.example", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("未观察到 TLS ClientHello；SNI 拨号未生效")
	}
}
