package gateway

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/safehttp"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

const (
	r4SNINameA = "a.r4.test"
	r4SNINameB = "b.r4.test"
)

type r4TLSConnKey struct{}

type r4TLSObservation struct {
	SNI, Host, ConnID, Path string
	ProtoMajor              int
}

type r4TLSFixture struct {
	url      string
	roots    *x509.CertPool
	mu       sync.Mutex
	requests []r4TLSObservation
	hellos   []string
	arrived  chan string
	release  chan struct{}
}

// All names are verified against this test-only certificate. localhost resolves
// normally and connects to the real loopback listener; no mocked dial or TLS.
func newR4TLSFixture(t *testing.T) *r4TLSFixture {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "R4 local TLS"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		DNSNames: []string{"localhost", r4SNINameA, r4SNINameB},
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := tls.X509KeyPair(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}))
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	f := &r4TLSFixture{roots: x509.NewCertPool(), arrived: make(chan string, 2), release: make(chan struct{})}
	f.roots.AddCert(leaf)
	var nextID int
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		obs := r4TLSObservation{SNI: r.TLS.ServerName, Host: r.Host, ConnID: r.Context().Value(r4TLSConnKey{}).(string), Path: r.URL.Path, ProtoMajor: r.ProtoMajor}
		f.mu.Lock()
		f.requests = append(f.requests, obs)
		f.mu.Unlock()
		if r.URL.Path == "/concurrent" {
			select {
			case f.arrived <- obs.SNI:
			case <-r.Context().Done():
				return
			}
			select {
			case <-f.release:
			case <-r.Context().Done():
				return
			}
		}
		w.Header().Set("X-Conn-ID", obs.ConnID)
		w.Header().Set("X-Seen-SNI", obs.SNI)
		w.Header().Set("X-Seen-Host", obs.Host)
		if r.URL.Path == "/token" {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"token":"r4-local-token","expires_in":120}`)
			return
		}
		fmt.Fprint(w, "r4-real-tls")
	}))
	srv.EnableHTTP2 = true
	srv.Config.ConnContext = func(ctx context.Context, _ net.Conn) context.Context {
		nextID++ // net/http invokes ConnContext serially from its accept loop.
		return context.WithValue(ctx, r4TLSConnKey{}, strconv.Itoa(nextID))
	}
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12,
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			f.mu.Lock()
			f.hellos = append(f.hellos, hello.ServerName)
			f.mu.Unlock()
			return nil, nil
		}}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	f.url = "https://localhost:" + port
	return f
}

func r4SNIClient(t *testing.T, f *r4TLSFixture) *http.Client {
	t.Helper()
	guard := safehttp.New(safehttp.Options{AllowLoopback: true})
	cli := guard.Client()
	installSNIDialer(cli, guard)
	base := cli.Transport.(*sniRoutedTransport).base
	base.TLSClientConfig = &tls.Config{RootCAs: f.roots, MinVersion: tls.VersionTLS12}
	t.Cleanup(base.CloseIdleConnections)
	cli.Timeout = 5 * time.Second
	return cli
}

func r4TLSGet(ctx context.Context, cli *http.Client, target, name string) (r4TLSObservation, error) {
	if name != "" {
		ctx = v2auth.WithPolicy(ctx, v2auth.PolicySnapshot{TLSServerName: name})
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return r4TLSObservation{}, err
	}
	resp, err := cli.Do(req)
	if err != nil {
		return r4TLSObservation{}, err
	}
	_, readErr := io.Copy(io.Discard, resp.Body)
	closeErr := resp.Body.Close()
	if readErr != nil {
		return r4TLSObservation{}, readErr
	}
	if closeErr != nil {
		return r4TLSObservation{}, closeErr
	}
	if resp.StatusCode != http.StatusOK {
		return r4TLSObservation{}, fmt.Errorf("HTTP status %d", resp.StatusCode)
	}
	return r4TLSObservation{SNI: resp.Header.Get("X-Seen-SNI"), Host: resp.Header.Get("X-Seen-Host"), ConnID: resp.Header.Get("X-Conn-ID"), ProtoMajor: resp.ProtoMajor}, nil
}

func TestR4GuardedGatewayEndpointSNIUsesIsolatedConnections(t *testing.T) {
	f := newR4TLSFixture(t)
	cli := r4SNIClient(t, f)
	ids := map[string]bool{}
	for _, name := range []string{r4SNINameA, r4SNINameB, r4SNINameA} {
		obs, err := r4TLSGet(context.Background(), cli, f.url, name)
		if err != nil {
			t.Fatalf("verified TLS for %s: %v", name, err)
		}
		if obs.SNI != name || obs.Host != strings.TrimPrefix(f.url, "https://") || obs.ConnID == "" {
			t.Fatalf("wrong TLS/HTTP identity for %s: %+v", name, obs)
		}
		if ids[obs.ConnID] {
			t.Fatalf("explicit identity %s reused connection %s", name, obs.ConnID)
		}
		ids[obs.ConnID] = true
	}
	if _, err := r4TLSGet(context.Background(), cli, f.url, "wrong.r4.test"); err == nil {
		t.Fatal("certificate for a different SNI identity was accepted")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	want := []string{r4SNINameA, r4SNINameB, r4SNINameA, "wrong.r4.test"}
	if strings.Join(f.hellos, ",") != strings.Join(want, ",") {
		t.Fatalf("real ClientHello SNI=%v, want %v", f.hellos, want)
	}
}

func TestR4ConcurrentEndpointSNIIdentitiesUseSeparateConnections(t *testing.T) {
	f := newR4TLSFixture(t)
	cli := r4SNIClient(t, f)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	type result struct {
		name string
		obs  r4TLSObservation
		err  error
	}
	results := make(chan result, 2)
	for _, name := range []string{r4SNINameA, r4SNINameB} {
		go func(name string) {
			obs, err := r4TLSGet(ctx, cli, f.url+"/concurrent", name)
			results <- result{name, obs, err}
		}(name)
	}
	// Both server handlers must be in flight before either response is released.
	arrivals := map[string]bool{}
	for i := 0; i < 2; i++ {
		select {
		case name := <-f.arrived:
			arrivals[name] = true
		case <-ctx.Done():
			t.Fatal("A/B did not both reach the real TLS server concurrently")
		}
	}
	close(f.release)
	if !arrivals[r4SNINameA] || !arrivals[r4SNINameB] {
		t.Fatalf("concurrent server SNI identities=%v", arrivals)
	}
	ids := map[string]bool{}
	for i := 0; i < 2; i++ {
		select {
		case got := <-results:
			if got.err != nil {
				t.Fatalf("concurrent %s: %v", got.name, got.err)
			}
			if got.obs.SNI != got.name || got.obs.Host != strings.TrimPrefix(f.url, "https://") || got.obs.ConnID == "" || ids[got.obs.ConnID] {
				t.Fatalf("concurrent identities shared or changed TLS/Host: %+v", got)
			}
			ids[got.obs.ConnID] = true
		case <-ctx.Done():
			t.Fatal("concurrent requests did not finish")
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.hellos) != 2 {
		t.Fatalf("concurrent A/B require separate handshakes, got %v", f.hellos)
	}
}

func TestR4DefaultTLSIdentityPreservesHTTP2AndConnectionReuse(t *testing.T) {
	f := newR4TLSFixture(t)
	cli := r4SNIClient(t, f)
	var firstID string
	for i := 0; i < 3; i++ {
		obs, err := r4TLSGet(context.Background(), cli, f.url, "")
		if err != nil {
			t.Fatalf("default TLS request %d: %v", i, err)
		}
		if obs.ProtoMajor != 2 || obs.SNI != "localhost" || obs.ConnID == "" {
			t.Fatalf("default identity lost H2 or URL identity: %+v", obs)
		}
		if i == 0 {
			firstID = obs.ConnID
		} else if obs.ConnID != firstID {
			t.Fatalf("default identity did not reuse H2 connection: %s -> %s", firstID, obs.ConnID)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.hellos) != 1 || f.hellos[0] != "localhost" {
		t.Fatalf("default pool must use one verified handshake: %v", f.hellos)
	}
}
