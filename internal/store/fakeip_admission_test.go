package store

import (
	"errors"
	"net"
	"testing"
)

// FI-LIT-Store: all exact endpoints, neighbors and mapped forms use the existing admission entry.
func TestFakeIPAdmissionBoundaries(t *testing.T) {
	for _, s := range []string{"198.18.0.0", "198.19.255.255", "::ffff:198.18.0.0", "::ffff:198.19.255.255", "fc00::", "fc00:3fff:ffff:ffff:ffff:ffff:ffff:ffff"} {
		if err := CheckEndpointAdmission("https://" + net.JoinHostPort(s, "443")); !errors.Is(err, ErrEndpointInvalid) {
			t.Errorf("%s admitted: %v", s, err)
		}
	}
	for _, s := range []string{"198.17.255.255", "198.20.0.0", "fc00:4000::", "fd00::1"} {
		if err := CheckEndpointAdmission("https://" + net.JoinHostPort(s, "443")); err != nil {
			t.Errorf("%s falsely identified as FakeIP: %v", s, err)
		}
	}
}
