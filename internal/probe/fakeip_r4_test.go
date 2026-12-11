package probe

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"net/url"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/safehttp"
	"github.com/zggnh12345/mirror-lens/internal/testdns"
)

func fakeDNS(t *testing.T) *testdns.Server {
	t.Helper()
	return testdns.Install(t, map[string][]netip.Addr{"probe-fakeip.test": {netip.MustParseAddr("198.18.0.1")}})
}

func TestR4HTTPFakeIPSwitchRequiresDomainDNSProvenance(t *testing.T) {
	dns := fakeDNS(t)
	t.Cleanup(func() { ConfigureWithFakeIP(false, false) })
	for _, enabled := range []bool{false, true} {
		ConfigureWithFakeIP(false, enabled, "v4")
		if err := currentGuard().Check(mustURL(t, "http://198.18.0.1:1/")); !errors.Is(err, safehttp.ErrBlocked) {
			t.Fatalf("literal FakeIP must stay blocked: %v", err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{ConnectStart: func(_, addr string) { dns.RecordTarget(addr) }})
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://probe-fakeip.test:1/", nil)
		if err != nil {
			t.Fatal(err)
		}
		c := newClient(time.Second)
		resp, err := c.Do(req)
		cancel()
		if resp != nil {
			resp.Body.Close()
		}
		c.CloseIdleConnections()
		dns.AssertQueried(t, "probe-fakeip.test")
		got := dns.Targets()
		if !enabled {
			if !errors.Is(err, safehttp.ErrBlocked) || len(got) != 0 {
				t.Fatalf("disabled guard must reject before TCP: err=%v targets=%v", err, got)
			}
		} else {
			if len(got) != 1 || got[0] != "198.18.0.1:1" {
				t.Fatalf("source-aware HTTP must attempt exact numeric candidate: %v (err=%v)", got, err)
			}
			assertFakeIPDialFailure(t, err)
		}
	}
}

func TestR4TLSFakeIPSwitchKeepsOriginalHostnameForDial(t *testing.T) {
	dns := fakeDNS(t)
	t.Cleanup(func() { ConfigureWithFakeIP(false, false) })
	for _, enabled := range []bool{false, true} {
		ConfigureWithFakeIP(false, enabled, "v4")
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		_, _, err := tlsInfo(ctx, "https://probe-fakeip.test:1")
		cancel()
		dns.AssertQueried(t, "probe-fakeip.test")
		var te *TLSError
		if !errors.As(err, &te) || te.Stage != "tls_dial" {
			t.Fatalf("expected Guard dial diagnostic, got %T %v", err, err)
		}
		if !enabled {
			if !errors.Is(err, safehttp.ErrBlocked) {
				t.Fatalf("disabled configured TLS guard did not reject FakeIP: %v", err)
			}
		} else {
			assertFakeIPDialFailure(t, err)
		}
	}
}

func TestR4TLSFakeIPLiteralRemainsBlockedWhenEnabled(t *testing.T) {
	ConfigureWithFakeIP(false, true, "v4")
	t.Cleanup(func() { ConfigureWithFakeIP(false, false) })
	_, _, err := tlsInfo(context.Background(), "https://198.18.0.1:1")
	if !errors.Is(err, safehttp.ErrBlocked) {
		t.Fatalf("literal FakeIP must remain blocked, got %v", err)
	}
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}
