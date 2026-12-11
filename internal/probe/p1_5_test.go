package probe

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/safehttp"
	"github.com/zggnh12345/mirror-lens/internal/testdns"
)

func TestP15TLSInfoUsesGuardDialAndKeepsDiagnosticRead(t *testing.T) {
	ConfigureForTestWithFakeIP(false, true, true, "v4")
	t.Cleanup(func() { Configure(false) })
	dns := testdns.Install(t, map[string][]netip.Addr{"probe-fakeip.test": {netip.MustParseAddr("127.0.0.1")}})
	hello := make(chan string, 1)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	srv.TLS = &tls.Config{GetConfigForClient: func(hi *tls.ClientHelloInfo) (*tls.Config, error) {
		hello <- hi.ServerName
		return nil, nil
	}}
	srv.StartTLS()
	defer srv.Close()
	tcp := srv.Listener.Addr().(*net.TCPAddr)
	target := "https://probe-fakeip.test:" + strconv.Itoa(tcp.Port)
	// The same local endpoint must be denied by the configured non-loopback
	// Guard before the explicit test-only loopback exception is enabled.
	ConfigureWithFakeIP(false, true, "v4")
	if _, _, err := tlsInfo(context.Background(), target); !errors.Is(err, safehttp.ErrBlocked) {
		t.Fatalf("TLS entry point bypassed configured Guard: %v", err)
	}
	select {
	case <-hello:
		t.Fatal("blocked TLS request reached listener")
	default:
	}
	ConfigureForTestWithFakeIP(false, true, true, "v4")
	ok, days, err := tlsInfo(context.Background(), target)
	var te *TLSError
	if ok || days <= 0 || !errors.As(err, &te) || te.Stage != "tls_verify" {
		t.Fatalf("expected independently untrusted leaf diagnostic: ok=%v days=%d err=%T %v", ok, days, err, err)
	}
	dns.AssertQueried(t, "probe-fakeip.test")
	select {
	case got := <-hello:
		if got != "probe-fakeip.test" {
			t.Fatalf("SNI=%q", got)
		}
	default:
		t.Fatal("TLS diagnostic did not reach real local TLS server")
	}
}

func TestP15TLSInfoResolveFailureDoesNotFallbackToDial(t *testing.T) {
	ConfigureForTest(false, false, "v4")
	t.Cleanup(func() { Configure(false) })
	dns := testdns.Install(t, map[string][]netip.Addr{})
	_, _, err := tlsInfo(context.Background(), "https://probe.test:443")
	var te *TLSError
	var de *net.DNSError
	if !errors.As(err, &te) || te.Stage != "tls_dial" || te.Code != "DNS_FAILED" || !errors.As(err, &de) || !de.IsNotFound {
		t.Fatalf("Guard must preserve NXDOMAIN, not fallback: got %T %v", err, err)
	}
	dns.AssertQueried(t, "probe.test")
}

// TestP15GuardDialHonorsIPFamily moved unchanged in name to package safehttp
// (p15_family_test.go), where private lookup/dial injection is available.
func TestP15GuardDialRejectsFakeIPLiteral(t *testing.T) {
	g := safehttp.New(safehttp.Options{AllowFakeIP: true, AllowLoopback: true})
	if c, err := g.DialContext(context.Background(), "tcp", "198.18.0.1:443"); !errors.Is(err, safehttp.ErrBlocked) {
		if c != nil {
			c.Close()
		}
		t.Fatalf("literal FakeIP must return ErrBlocked: %v", err)
	}
}
