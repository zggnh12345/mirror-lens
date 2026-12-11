package gateway

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/adapter"
	"github.com/zggnh12345/mirror-lens/internal/scheduler"
	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/unified"
)

type fakeIPAttributionRT func(*http.Request) (*http.Response, error)

func (f fakeIPAttributionRT) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFakeIPLocalPreflightPersistentNeutral(t *testing.T) {
	for _, kind := range []string{"resolver_error", "canary_invalid", "authorization_error", "connect_control"} {
		t.Run(kind, func(t *testing.T) {
			st, err := store.Open(filepath.Join(t.TempDir(), "health.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			id := addSchedSource(t, st, "mirror", "https://mirror.example", 10, 9000)
			sched := scheduler.New(st, scheduler.Config{Enabled: true, MaxCandidates: 3, FailCooldown: time.Minute})
			cause := errors.New("dial tcp: connection refused")
			var injected error = &LocalEgressError{Kind: kind, Cause: cause}
			if kind == "connect_control" {
				ln, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				addr := ln.Addr().String()
				ln.Close()
				conn, err := net.DialTimeout("tcp", addr, time.Second)
				if conn != nil {
					conn.Close()
					t.Fatal("unexpected connect")
				}
				if err == nil {
					t.Fatal("missing kernel connect failure")
				}
				injected = err
			}
			g := &Gateway{st: st, sched: sched, cli: &http.Client{Transport: fakeIPAttributionRT(func(*http.Request) (*http.Response, error) { return nil, injected })}}
			u, _ := url.Parse("https://mirror.example/object")
			target := fetchTarget{u: u, c: &scheduler.Candidate{ID: id, Name: "mirror", BaseURL: u.String()}}
			plan := &adapter.Plan{Kind: "raw", Upstream: u}
			if p := g.probeTarget(context.Background(), plan, target); p.ok {
				t.Fatal("failed request became successful preflight")
			}
			okN, neutralN, failN, _, err := st.SourceEvents(id, 10)
			if err != nil {
				t.Fatal(err)
			}
			wantFail := 0
			if kind == "connect_control" {
				wantFail = 1
			}
			if okN != 0 || failN != wantFail {
				t.Errorf("persistent events ok=%d neutral=%d fail=%d want fail=%d", okN, neutralN, failN, wantFail)
			}
			if wantFail == 0 && neutralN != 1 {
				t.Errorf("missing neutral event: %d", neutralN)
			}
			if sched.StickyFor(plan.Sched()) != 0 {
				t.Error("local failure established sticky")
			}
			states, err := st.LoadBreakerStates()
			if err != nil {
				t.Fatal(err)
			}
			if wantFail == 0 && len(states) != 0 {
				t.Errorf("local failure persisted cooldown: %+v", states)
			}
			if wantFail == 1 && len(states) == 0 {
				t.Error("real connect failure did not persist cooldown")
			}
			ledger := &unified.Ledger{}
			ledger.Record(unified.AttemptResult{Outcome: classifyOutcome(0, injected), Err: injected})
			if got := ledger.Decide(); got.Outcome != classifyOutcome(0, injected) || !errors.Is(got.Err, injected) {
				t.Errorf("ledger lost category/cause: %+v", got)
			}
			outcome := classifyOutcome(0, fmt.Errorf("wrapped: %w", injected)).String()
			want := "local_egress"
			if wantFail == 1 {
				want = "fail"
			}
			if outcome != want {
				t.Errorf("ledger outcome=%s want %s", outcome, want)
			}
		})
	}
}

func TestLocalEgressPreservesContext(t *testing.T) {
	for _, cause := range []error{context.Canceled, context.DeadlineExceeded} {
		err := fmt.Errorf("http: %w", &LocalEgressError{Kind: "resolver_error", Cause: cause})
		if !errors.Is(err, cause) {
			t.Fatal("lost context cause")
		}
		if got := classifyOutcome(0, err).String(); got != "cancelled" {
			t.Fatalf("context outcome=%s", got)
		}
	}
}

func TestFakeIPLocalRacePreservesError(t *testing.T) {
	cause := &LocalEgressError{Kind: "resolver_error", Cause: errors.New("DNS unavailable")}
	g := &Gateway{cli: &http.Client{Transport: fakeIPAttributionRT(func(*http.Request) (*http.Response, error) { return nil, cause })}}
	u, _ := url.Parse("https://mirror.example/object")
	plan := &adapter.Plan{Kind: "raw", Upstream: u}
	_, _, _, err := g.raceManifest(context.Background(), plan, nil, []fetchTarget{{u: u}, {u: u}}, make([]bool, 2))
	if !errors.Is(err, cause) {
		t.Fatalf("race lost local error: %v", err)
	}
}
