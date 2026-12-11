package safehttp

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"testing"
)

// Moved from internal/probe/p1_5_test.go: TestP15GuardDialHonorsIPFamily.
// Keep its stable test name; private injection must live in package safehttp.
func TestP15GuardDialHonorsIPFamily(t *testing.T) {
	for _, tc := range []struct {
		family, network, target string
		fakeAllowed             bool
	}{
		{"v4", "tcp4", "198.18.0.1:443", true},
		{"v6", "tcp6", "::1:443", false},
	} {
		t.Run(tc.family, func(t *testing.T) {
			g := New(Options{IPFamily: tc.family, AllowFakeIP: tc.fakeAllowed, AllowLoopback: true})
			var mu sync.Mutex
			lookups := 0
			var attempts []string
			var peers []net.Conn
			defer func() {
				for _, c := range peers {
					c.Close()
				}
			}()
			g.lookupNetIP = func(_ context.Context, network, host string) ([]netip.Addr, error) {
				mu.Lock()
				lookups++
				mu.Unlock()
				if network != "ip" || host != "probe.test" {
					t.Errorf("lookup lost domain provenance: %s %s", network, host)
				}
				return []netip.Addr{netip.MustParseAddr("::1"), netip.MustParseAddr("198.18.0.1")}, nil
			}
			g.dialIP = func(_ context.Context, network, addr string) (net.Conn, error) {
				mu.Lock()
				defer mu.Unlock()
				attempts = append(attempts, network+" "+addr)
				// net.Pipe is an injection-boundary test only, not real socket evidence.
				a, b := net.Pipe()
				peers = append(peers, b)
				return a, nil
			}
			c, err := g.DialContext(context.Background(), "tcp", "probe.test:443")
			if err != nil {
				t.Fatal(err)
			}
			c.Close()
			target := tc.target
			if tc.family == "v6" {
				target = "[::1]:443"
			}
			mu.Lock()
			defer mu.Unlock()
			if lookups != 1 || len(attempts) != 1 || attempts[0] != tc.network+" "+target {
				t.Fatalf("family=%s lookups=%d numeric dials=%v", tc.family, lookups, attempts)
			}
		})
	}
}
