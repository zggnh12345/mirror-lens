package safehttp

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"testing"
)

// FI-CLS-001/002/005: preserve the existing public guard behavior before refactoring.
func TestFakeIPGuardBoundaries(t *testing.T) {
	fake := []string{"198.18.0.0", "198.19.255.255", "::ffff:198.18.0.0", "::ffff:198.19.255.255", "fc00::", "fc00:3fff:ffff:ffff:ffff:ffff:ffff:ffff"}
	for _, private := range []bool{false, true} {
		for _, loop := range []bool{false, true} {
			g := New(Options{AllowPrivate: private, AllowLoopback: loop})
			for _, s := range fake {
				t.Run(fmt.Sprintf("%s/%v/%v", s, private, loop), func(t *testing.T) {
					ip := netip.MustParseAddr(s)
					u := &url.URL{Scheme: "https", Host: netip.AddrPortFrom(ip, 443).String()}
					for _, err := range []error{g.CheckIP(ip), g.CheckIPStrict(ip), g.Check(u), g.CheckStrict(u)} {
						if !errors.Is(err, ErrBlocked) {
							t.Fatalf("FakeIP allowed: %v", err)
						}
					}
				})
			}
			for _, s := range []string{"198.17.255.255", "198.20.0.0", "8.8.8.8"} {
				if err := g.CheckIP(netip.MustParseAddr(s)); err != nil {
					t.Errorf("public neighbor %s: %v", s, err)
				}
			}
			for _, s := range []string{"fc00:4000::", "fd00::1", "10.1.2.3"} {
				if err := g.CheckIP(netip.MustParseAddr(s)); (err == nil) != private {
					t.Errorf("private %s: %v", s, err)
				}
			}
			for _, s := range []string{"127.0.0.1", "::1"} {
				if err := g.CheckIP(netip.MustParseAddr(s)); (err == nil) != loop {
					t.Errorf("loopback %s: %v", s, err)
				}
			}
		}
	}
}
