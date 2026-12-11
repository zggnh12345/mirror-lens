package discover

import (
	"context"
	"net"
	"net/url"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/safehttp"
)

func TestR4DiscoverConfigureUsesConfiguredGuardSnapshot(t *testing.T) {
	Configure(false, "v4")
	t.Cleanup(func() { Configure(false, "auto") })
	if err := currentFeedGuard().Check(&url.URL{Scheme: "https", Host: "198.18.0.1"}); err != safehttp.ErrBlocked {
		t.Fatalf("literal FakeIP must remain rejected: %v", err)
	}
}

func TestR4PublicHostAdmissionFilterDoesNotResolve(t *testing.T) {
	old := net.DefaultResolver
	resolved := false
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
		resolved = true
		return nil, nil
	}}
	t.Cleanup(func() { net.DefaultResolver = old })
	Configure(true, "v4")
	t.Cleanup(func() { Configure(false, "auto") })
	if publicHost("198.18.0.1") {
		t.Fatal("literal FakeIP is invalid candidate and must be rejected")
	}
	if resolved {
		t.Fatal("admission filter resolved DNS unexpectedly")
	}
}
