package safehttp

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestSourceTransportLiteralAndBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "http://198.18.0.1/", 302)
			return
		}
		if r.Host != "source.invalid" {
			t.Errorf("Host changed %q", r.Host)
		}
		w.Write([]byte("begin"))
		w.(http.Flusher).Flush()
		time.Sleep(100 * time.Millisecond)
		w.Write([]byte("end"))
	}))
	defer srv.Close()
	g := New(Options{AllowFakeIP: true, DialTimeout: 40 * time.Millisecond})
	g.lookupNetIP = func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("198.18.0.1")}, nil
	}
	sockets := 0
	g.dialIP = func(ctx context.Context, n, a string) (net.Conn, error) {
		sockets++
		return (&net.Dialer{}).DialContext(ctx, "tcp", strings.TrimPrefix(srv.URL, "http://"))
	}
	client := g.Client()
	defer client.CloseIdleConnections()
	accessor, ok := client.Transport.(interface{ UnderlyingTransport() *http.Transport })
	if !ok {
		t.Fatal("missing guarded transport and explicit accessor")
	}
	tr := accessor.UnderlyingTransport()
	if tr.Proxy != nil || !tr.ForceAttemptHTTP2 || tr.DisableKeepAlives {
		t.Fatal("default transport policy changed")
	}
	for _, raw := range []string{"http://198.18.0.1/", "http://[fc00::1]/", "http://[::ffff:198.18.0.1]/"} {
		req, _ := http.NewRequest("GET", raw, nil)
		if _, err := client.Transport.RoundTrip(req); !errors.Is(err, ErrBlocked) {
			t.Fatalf("direct RT %s %v", raw, err)
		}
		if _, err := client.Get(raw); !errors.Is(err, ErrBlocked) {
			t.Fatal(err)
		}
	}
	if sockets != 0 {
		t.Fatal("literal socket")
	}
	for i := 0; i < 2; i++ {
		resp, err := client.Get("http://source.invalid/")
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || string(b) != "beginend" {
			t.Fatalf("body %s %v", b, err)
		}
	}
	if sockets != 1 {
		t.Fatalf("pool not reused: %d", sockets)
	}
	if _, err := client.Get("http://source.invalid/redirect"); !errors.Is(err, ErrBlocked) {
		t.Fatal(err)
	}
	if sockets != 1 {
		t.Fatal("redirect opened socket")
	}
	strict := g.StrictClient()
	defer strict.CloseIdleConnections()
	if _, err := strict.Get("http://source.invalid/"); !errors.Is(err, ErrBlocked) {
		t.Fatal(err)
	}
}
