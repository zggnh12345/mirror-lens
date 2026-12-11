package gateway

import (
	"context"
	"crypto/tls"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter/registryadapter"
	"github.com/zggnh12345/mirror-lens/internal/safehttp"
	"github.com/zggnh12345/mirror-lens/internal/unified"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

func TestR4TokenTransportCannotUseGatewayBase(t *testing.T) {
	guard := safehttp.New(safehttp.Options{AllowLoopback: true})
	gw := New(nil, Options{Guard: guard, TokenGuard: guard.Clone(), Registry: &registryadapter.Adapter{}})
	auth, ok := gw.cli.Transport.(*registryAuthTransport)
	if !ok {
		t.Fatalf("gateway Transport is %T, want registryAuthTransport", gw.cli.Transport)
	}
	if auth.tokenRT == nil || auth.tokenRT == auth.base {
		t.Fatal("Token must not use Gateway base Transport")
	}
	if gw.guard == gw.tokenGuard {
		t.Fatal("Token and Gateway must own independent Guards")
	}
}

func TestR4TokenTLSDoesNotInheritEndpointSNIOrGatewayConnection(t *testing.T) {
	f := newR4TLSFixture(t)
	guard := safehttp.New(safehttp.Options{AllowLoopback: true})
	gw := New(nil, Options{Guard: guard, TokenGuard: guard.Clone(), Registry: &registryadapter.Adapter{}})
	auth, ok := gw.cli.Transport.(*registryAuthTransport)
	if !ok {
		t.Fatalf("gateway Transport=%T", gw.cli.Transport)
	}
	meter, ok := auth.base.(*unified.PTransport)
	if !ok {
		t.Fatalf("gateway base=%T", auth.base)
	}
	routed, ok := meter.Base.(*sniRoutedTransport)
	if !ok {
		t.Fatalf("gateway metered base=%T, want SNI router", meter.Base)
	}
	tokenRT, ok := auth.tokenEndpoint().(*safehttp.GuardedTransport)
	if !ok {
		t.Fatalf("token Transport=%T, want independent guard without SNI router", auth.tokenEndpoint())
	}
	tokenBase := tokenRT.UnderlyingTransport()
	if tokenBase == routed.base || gw.guard == gw.tokenGuard {
		t.Fatal("Token shares Gateway pool or Guard")
	}
	routed.base.TLSClientConfig = &tls.Config{RootCAs: f.roots, MinVersion: tls.VersionTLS12}
	tokenBase.TLSClientConfig = &tls.Config{RootCAs: f.roots, MinVersion: tls.VersionTLS12}
	t.Cleanup(routed.base.CloseIdleConnections)
	t.Cleanup(tokenBase.CloseIdleConnections)
	gw.cli.Timeout = 5 * time.Second

	// This first request exercises only the non-Registry branch of
	// registryAuthTransport (which delegates to auth.base); the Registry
	// branch below is the production-shaped fail-closed path. It bypasses
	// registryAuthTransport entirely and calls the underlying PTransport
	// directly, so its outcome proves only the transport, not production.
	gatewayObs, err := r4TLSGet(context.Background(), &http.Client{Transport: meter}, f.url, r4SNINameA)
	if err != nil {
		t.Fatalf("real Gateway Endpoint TLS: %v", err)
	}
	if gatewayObs.SNI != r4SNINameA {
		t.Fatalf("Gateway did not exercise Endpoint SNI: %+v", gatewayObs)
	}
	// auth.base is PTransport -> sniRoutedTransport. The SNI path is only
	// reachable with an explicit policy; registryAuthTransport fail-closed
	// requires Registry + RedirectHopState as separate marker contexts.
	registryCtx, registryCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer registryCancel()
	registryCtx = v2auth.WithRegistry(registryCtx)
	registryCtx = v2auth.WithPolicy(registryCtx, v2auth.PolicySnapshot{TLSServerName: r4SNINameA})
	registryCtx = v2auth.WithRedirectHopState(registryCtx, v2auth.NewRedirectHopState(v2auth.RedirectStageInitial, 0, v2auth.RedirectTargetUnknown).WithPolicy(v2auth.PolicySnapshot{TLSServerName: r4SNINameA}).WithSnapshot(v2auth.PolicySnapshot{TLSServerName: r4SNINameA}))
	explicitObs, err := r4TLSGet(registryCtx, gw.cli, f.url, r4SNINameA)
	if err != nil {
		t.Fatalf("Gateway Registry Endpoint TLS: %v", err)
	}
	if explicitObs.SNI != r4SNINameA || explicitObs.ConnID == gatewayObs.ConnID {
		t.Fatalf("Gateway explicit path did not isolate connection: %+v", explicitObs)
	}
	// tokenCache.get deliberately preserves context values via WithoutCancel.
	// Passing Endpoint policy here catches accidentally installing the SNI router
	// on tokenRT, rather than hiding inheritance by removing context values.
	policy := v2auth.PolicySnapshot{TLSServerName: r4SNINameA}
	parent, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ctx := v2auth.WithPolicy(parent, policy)
	hop := v2auth.NewRedirectHopState(v2auth.RedirectStageInitial, 0, v2auth.RedirectTargetUnknown).WithPolicy(policy).WithSnapshot(policy)
	ctx = v2auth.WithRedirectHopState(ctx, hop)
	ctx = unified.WithScope(ctx, nil)
	for _, scope := range []string{"repository:first:pull", "repository:second:pull"} {
		key := tokenKey{Realm: f.url + "/token", Scope: scope}
		tok, err := auth.tokens.get(ctx, auth.tokenEndpoint(), key, v2auth.Challenge{Realm: f.url + "/token"}, scope, nil)
		if err != nil || tok != "r4-local-token" {
			t.Fatalf("verified Token TLS with Endpoint context: token=%q err=%v", tok, err)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) != 4 {
		t.Fatalf("want Gateway + explicit Registry + two uncached Token requests, got %+v", f.requests)
	}
	if f.requests[0].ConnID != gatewayObs.ConnID || f.requests[1].ConnID != explicitObs.ConnID {
		t.Fatalf("recorded Gateway identities do not match observations: %+v", f.requests[:2])
	}
	var tokenID string
	for _, obs := range f.requests[2:] {
		if obs.Path != "/token" || obs.SNI != "localhost" || obs.Host != strings.TrimPrefix(f.url, "https://") || obs.ConnID == "" || obs.ConnID == gatewayObs.ConnID {
			t.Fatalf("Token inherited Endpoint SNI, Host or Gateway connection: %+v; Gateway=%+v", obs, gatewayObs)
		}
		if obs.ProtoMajor != 2 {
			t.Fatalf("Token default TLS identity lost H2: %+v", obs)
		}
		if tokenID != "" && tokenID != obs.ConnID {
			t.Fatalf("independent Token default pool did not reuse connection: %s -> %s", tokenID, obs.ConnID)
		}
		tokenID = obs.ConnID
	}
	if len(f.hellos) != 3 || f.hellos[0] != r4SNINameA || f.hellos[1] != r4SNINameA || f.hellos[2] != "localhost" {
		t.Fatalf("want distinct Gateway/Token real handshakes, got %v", f.hellos)
	}
}
