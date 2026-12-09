package gateway

import (
	"context"
	"errors"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/metrics"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
	"github.com/zggnh12345/mirror-lens/internal/v2auth/v2authtest"
)

func TestC1OfficialOriginRequiresLogicalUpstream(t *testing.T) {
	for _, name := range []string{"upstream", "target"} {
		t.Run(name, func(t *testing.T) {
			g := &Gateway{policies: v2authtest.New(nil, true)}
			plan := &adapter.Plan{Registry: true, LogicalHost: "registry.k8s.io"}
			fallback := &url.URL{Scheme: "https", Host: "registry.k8s.io"}
			var target *url.URL
			if name == "upstream" {
				plan.Upstream = fallback
			} else {
				target = fallback
			}
			ctx, err := g.withRegistryPolicy(context.Background(), plan, 0, "registry.k8s.io", "registry.k8s.io", target)
			if !errors.Is(err, v2auth.ErrPolicyMissing) || ctx != nil {
				t.Fatalf("missing LogicalUpstream accepted fallback: ctx=%v err=%v", ctx, err)
			}
		})
	}
}

// Coverage of existing rejection/metric behavior; no new production semantics.
func TestC1OfficialOriginMetricBoundaries(t *testing.T) {
	count := func() uint64 {
		t.Helper()
		rec := httptest.NewRecorder()
		metrics.New().Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
		for _, line := range strings.Split(rec.Body.String(), "\n") {
			fields := strings.Fields(line)
			if len(fields) == 2 && fields[0] == "mirrorlens_auth_policy_missing_total" {
				n, err := strconv.ParseUint(fields[1], 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				return n
			}
		}
		t.Fatal("missing auth_policy_missing metric")
		return 0
	}
	for _, name := range []string{"missing", "invalid", "valid", "canceled"} {
		t.Run(name, func(t *testing.T) {
			g := &Gateway{policies: v2authtest.New(nil, true)}
			plan := &adapter.Plan{Registry: true, LogicalHost: "registry.k8s.io",
				Upstream: &url.URL{Scheme: "https", Host: "registry.k8s.io"},
			}
			target := &url.URL{Scheme: "https", Host: "registry.k8s.io"}
			var wantDelta uint64 = 1
			input := context.Background()
			switch name {
			case "invalid":
				plan.LogicalUpstream = &url.URL{Scheme: "ftp", Host: "registry.k8s.io"}
			case "valid":
				plan.LogicalUpstream = &url.URL{Scheme: "https", Host: "registry.k8s.io"}
				wantDelta = 0
			case "canceled":
				var cancel context.CancelFunc
				input, cancel = context.WithCancel(input)
				cancel()
				wantDelta = 0
			}
			before := count()
			ctx, err := g.withRegistryPolicy(input, plan, 0, "registry.k8s.io", "registry.k8s.io", target)
			delta := count() - before
			if delta != wantDelta {
				t.Errorf("metric delta=%d want %d", delta, wantDelta)
			}
			switch name {
			case "valid":
				if err != nil || ctx == nil {
					t.Fatalf("valid origin rejected: ctx=%v err=%v", ctx, err)
				}
			case "canceled":
				if ctx != nil || err != context.Canceled || errors.Is(err, v2auth.ErrPolicyMissing) {
					t.Fatalf("cancellation changed: ctx=%v err=%v", ctx, err)
				}
			default:
				if ctx != nil || !errors.Is(err, v2auth.ErrPolicyMissing) {
					t.Fatalf("invalid origin accepted fallback: ctx=%v err=%v", ctx, err)
				}
			}
		})
	}
}

func TestC1OfficialOriginUsesOnlyLogicalUpstream(t *testing.T) {
	g := &Gateway{policies: v2authtest.New(nil, true)}
	// C1 asserted a non-default-port official origin (`registry.k8s.io:5443`).
	// The stronger C2 identity contract makes official hosts domain-only with a
	// pure crash-on-port boundary, so the fixture cannot be imported verbatim.
	// Keep the default port and assert a literal oracle independent of the
	// production endpoint helper: the origin must come from LogicalUpstream and
	// must not be the upstream/target fallbacks.
	plan := &adapter.Plan{Registry: true, LogicalHost: "registry.k8s.io",
		LogicalUpstream: &url.URL{Scheme: "https", Host: "registry.k8s.io"},
		Upstream:        &url.URL{Scheme: "https", Host: "upstream.example:7443"},
	}
	target := &url.URL{Scheme: "https", Host: "target.example:8443"}
	ctx, err := g.withRegistryPolicy(context.Background(), plan, 0, "registry.k8s.io", "registry.k8s.io", target)
	if err != nil {
		t.Fatal(err)
	}
	id := v2auth.IdentityFromContext(ctx)
	const want = "https://registry.k8s.io:443"
	if !id.Valid() || !id.Official() || id.OfficialOrigin().Origin() != want {
		t.Fatalf("official origin must follow LogicalUpstream only: id=%+v want=%s", id, want)
	}
}

// TestC1OfficialOriginFollowsLogicalUpstreamScheme pins the remaining
// source-discrimination dimension. NewOfficialIdentity requires the official
// Origin host to equal the identity host, so under C2 the host cannot
// distinguish "origin from LogicalUpstream" from "origin from identityHost";
// scheme and effective port are the only observable provenance left. An
// idHost-derived https fallback would yield https://registry.k8s.io:443 and
// must fail against this http fixture. This pins Origin provenance only; the
// candidate plaintext gate (sourceID>0) is unchanged.
func TestC1OfficialOriginFollowsLogicalUpstreamScheme(t *testing.T) {
	g := &Gateway{policies: v2authtest.New(nil, true)}
	plan := &adapter.Plan{Registry: true, LogicalHost: "registry.k8s.io",
		LogicalUpstream: &url.URL{Scheme: "http", Host: "registry.k8s.io"},
		Upstream:        &url.URL{Scheme: "https", Host: "upstream.example:7443"},
	}
	target := &url.URL{Scheme: "https", Host: "target.example:8443"}
	ctx, err := g.withRegistryPolicy(context.Background(), plan, 0, "registry.k8s.io", "registry.k8s.io", target)
	if err != nil {
		t.Fatal(err)
	}
	id := v2auth.IdentityFromContext(ctx)
	const want = "http://registry.k8s.io:80"
	if !id.Valid() || !id.Official() || id.OfficialOrigin().Origin() != want {
		t.Fatalf("official origin must follow LogicalUpstream scheme: id=%+v want=%s", id, want)
	}
}

// TestC1OfficialOriginRejectsNonDefaultPort records the C1->C2 cross-version
// incompatibility: C1 allowed an official origin carrying a non-default port,
// while the C2 identity contract rejects any port-bearing official host
// (see internal/v2auth/TestRegistryRequestIdentityAuthorityAndValidity
// "official-ip-port"). Fail closed rather than silently strand a credential.
func TestC1OfficialOriginRejectsNonDefaultPort(t *testing.T) {
	g := &Gateway{policies: v2authtest.New(nil, true)}
	plan := &adapter.Plan{Registry: true, LogicalHost: "registry.k8s.io",
		LogicalUpstream: &url.URL{Scheme: "https", Host: "registry.k8s.io:5443"},
	}
	target := &url.URL{Scheme: "https", Host: "registry.k8s.io:5443"}
	ctx, err := g.withRegistryPolicy(context.Background(), plan, 0, "registry.k8s.io", "registry.k8s.io", target)
	if err == nil || ctx != nil || !errors.Is(err, v2auth.ErrPolicyMissing) {
		t.Fatalf("non-default-port official origin must fail closed as policy-missing: ctx=%v err=%v", ctx, err)
	}
}
