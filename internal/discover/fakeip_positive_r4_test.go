package discover

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/netip"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/safehttp"
	"github.com/zggnh12345/mirror-lens/internal/testdns"
)

// Controlled E2 coverage: FakeIP policy/provenance is evidenced by real numeric
// dial attempts, not a fabricated successful local FakeIP connection. Successful
// transparent FakeIP socket/HTTP coverage still requires the separate G5 E3 run.
func TestR4DiscoverPositiveFakeIPDomainCandidate(t *testing.T) {
	oldFeeds, oldGuard := feeds, currentFeedGuard()
	t.Cleanup(func() { feeds = oldFeeds; feedGuardMu.Lock(); feedGuard = oldGuard; feedGuardMu.Unlock() })
	dns := testdns.Install(t, map[string][]netip.Addr{
		"discover-fakeip.test": {netip.MustParseAddr("198.18.0.1")},
		"discover-local.test":  {netip.MustParseAddr("127.0.0.1")},
	})
	feeds = []feed{{name: "controlled FakeIP", url: "http://discover-fakeip.test:1/list", format: fmtMarkdown, kind: KindDocker}}
	for _, enabled := range []bool{false, true} {
		Configure(enabled, "v4")
		configured := currentFeedGuard()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{ConnectStart: func(_, addr string) { dns.RecordTarget(addr) }})
		got := fetchAll(ctx)
		cancel()
		if currentFeedGuard() != configured {
			t.Fatal("fetch changed configured Guard snapshot")
		}
		if len(got) != 0 {
			t.Fatalf("unreachable FakeIP returned fabricated candidates: %+v", got)
		}
		dns.AssertQueried(t, "discover-fakeip.test")
		attempts := dns.Targets()
		if enabled {
			if len(attempts) != 1 || attempts[0] != "198.18.0.1:1" {
				t.Fatalf("configured enabled Guard did not attempt exact DNS candidate: %v", attempts)
			}
		} else if len(attempts) != 0 {
			t.Fatalf("disabled Guard attempted FakeIP: %v", attempts)
		}
		// fetchAll deliberately hides feed errors; assert the configured client error
		// separately so an unrelated resolver/network error cannot satisfy 'off'.
		ctx, cancel = context.WithTimeout(context.Background(), time.Second)
		c := configured.Client()
		_, err := fetch(ctx, c, feeds[0])
		cancel()
		c.CloseIdleConnections()
		if !enabled && !errors.Is(err, safehttp.ErrBlocked) {
			t.Fatalf("disabled feed must return ErrBlocked: %v", err)
		}
		if enabled && (err == nil || errors.Is(err, safehttp.ErrBlocked)) {
			t.Fatalf("enabled feed must reach real dial failure, got %v", err)
		}
	}
	// Exercise successful parsing and the real HTTP request separately over a
	// loopback-only test Guard. This is NOT transparent FakeIP success evidence.
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Host != "discover-local.test:"+r.URL.Query().Get("port") || r.URL.Path != "/list" {
			t.Errorf("unexpected authority/path: %s %s", r.Host, r.URL)
		}
		_, _ = w.Write([]byte("https://positive-docker-fakeip.example.com\n"))
	}))
	defer srv.Close()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	feeds = []feed{{name: "controlled local", url: "http://discover-local.test:" + u.Port() + "/list?port=" + u.Port(), format: fmtMarkdown, kind: KindDocker}}
	feedGuardMu.Lock()
	feedGuard = safehttp.New(safehttp.Options{AllowLoopback: true, IPFamily: "v4"})
	feedGuardMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	got := fetchAll(ctx)
	if hits.Load() != 1 || len(got) != 1 || got[0].host != "positive-docker-fakeip.example.com" {
		t.Fatalf("real local feed request/parsing failed: hits=%d candidates=%+v", hits.Load(), got)
	}
	dns.AssertQueried(t, "discover-local.test")
}
