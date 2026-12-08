package probe

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestU4EndpointProbeRejectsPrivateWithoutOptIn(t *testing.T) {
	ConfigureForTest(false, false)
	defer ConfigureForTest(true, true)
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits++ }))
	defer srv.Close()
	out := probeEndpointTransport(context.Background(), RegistryHostProbe{BaseURL: srv.URL, Timeout: 2 * time.Second})
	if out.Native.Error == "" {
		t.Fatalf("未放行私网时 Endpoint 探测必须失败，实际 outcome=%+v", out.Native)
	}
	if hits != 0 {
		t.Fatalf("Guard 应在拨号前拒绝，实际请求到达 %d 次", hits)
	}
}

func TestU4ProbeUsesEndpointSNI(t *testing.T) {
	ConfigureForTest(true, true)
	defer ConfigureForTest(true, true)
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

	out := probeEndpointTransport(context.Background(), RegistryHostProbe{
		BaseURL:       srv.URL,
		TLSServerName: "sni.example",
		Timeout:       3 * time.Second,
	})
	if out.Native.Error == "" {
		t.Fatalf("自签证书握手应失败，实际 outcome=%+v", out.Native)
	}
	select {
	case got := <-sniCh:
		if got != "sni.example" {
			t.Fatalf("探测 SNI=%q，期望 sni.example", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("未观察到 TLS ClientHello；探测未使用 Endpoint SNI")
	}
}
