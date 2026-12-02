package probe

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Endpoint 地址可以是 IP 字面量，不能套 Registry Host 白名单。
func TestEndpointModeAcceptsIPLiteral(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	out := ProbeRegistryHost(context.Background(), RegistryHostProbe{
		BaseURL:      srv.URL,
		Host:         "127.0.0.1",
		EndpointMode: true,
		Timeout:      5 * time.Second,
	})
	if out.Native.HTTPCode != http.StatusOK {
		t.Fatalf("IP Endpoint 应可达 200，实际 %d err=%s", out.Native.HTTPCode, out.Native.Error)
	}
	if out.Reason != "" || out.Transport != "" {
		t.Fatalf("成功探测不应带失败归因: reason=%q transport=%q", out.Reason, out.Transport)
	}
	if out.Cap != capUnknown || out.Selected != "" {
		t.Fatalf("Endpoint 模式不得产出 Host 能力结论: cap=%d selected=%q", out.Cap, out.Selected)
	}
}

func TestEndpointModeTransportFailureIsClassified(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	base := srv.URL
	srv.Close()
	out := ProbeRegistryHost(context.Background(), RegistryHostProbe{
		BaseURL:      base,
		Host:         "127.0.0.1",
		EndpointMode: true,
		Timeout:      2 * time.Second,
	})
	if out.Reason != ReasonTransportError || out.Transport == "" {
		t.Fatalf("连接失败必须归为 transport_error，实际 reason=%q transport=%q err=%s",
			out.Reason, out.Transport, out.Native.Error)
	}
	if !strings.Contains(out.Native.Error, "connection refused") {
		t.Logf("transport error: %s", out.Native.Error)
	}
}
