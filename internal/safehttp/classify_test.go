package safehttp

import (
	"net/netip"
	"testing"
)

// FI-CLS-001..004: category expectations are explicit, not a copied classifier.
func TestFakeIPClassify(t *testing.T) {
	tests := []struct {
		addr string
		want AddressClass
	}{
		{"", AddressInvalid},
		{"198.18.0.0", AddressFakeIP4}, {"198.19.255.255", AddressFakeIP4},
		{"::ffff:198.18.0.0", AddressFakeIP4}, {"::ffff:198.19.255.255", AddressFakeIP4},
		{"198.17.255.255", AddressPublic}, {"198.20.0.0", AddressPublic},
		{"fc00::", AddressFakeIP6}, {"fc00:3fff:ffff:ffff:ffff:ffff:ffff:ffff", AddressFakeIP6},
		{"fc00:4000::", AddressULA}, {"fd00::1", AddressULA},
		{"10.0.0.1", AddressRFC1918}, {"172.16.0.1", AddressRFC1918}, {"192.168.0.1", AddressRFC1918}, {"::ffff:192.168.0.1", AddressRFC1918},
		{"127.0.0.1", AddressLoopback}, {"::1", AddressLoopback},
		{"169.254.1.1", AddressLinkLocal}, {"fe80::1", AddressLinkLocal},
		{"100.64.0.0", AddressCGNAT}, {"100.127.255.255", AddressCGNAT},
		{"192.0.2.1", AddressDocumentation}, {"198.51.100.1", AddressDocumentation}, {"203.0.113.1", AddressDocumentation}, {"2001:db8::1", AddressDocumentation}, {"3fff::1", AddressDocumentation},
		{"2001:2::1", AddressBenchmark},
		{"0.0.0.0", AddressSpecial}, {"0.1.2.3", AddressSpecial}, {"::", AddressSpecial}, {"224.0.0.1", AddressSpecial}, {"240.0.0.1", AddressSpecial}, {"192.0.0.1", AddressSpecial}, {"192.88.99.1", AddressSpecial}, {"64:ff9b::1", AddressSpecial}, {"64:ff9b:1::1", AddressSpecial}, {"100::1", AddressSpecial}, {"2001::1", AddressSpecial}, {"2002::1", AddressSpecial}, {"5f00::1", AddressSpecial}, {"fec0::1", AddressSpecial}, {"ff02::1", AddressSpecial},
		{"8.8.8.8", AddressPublic}, {"2606:4700:4700::1111", AddressPublic},
	}
	for _, tt := range tests {
		t.Run(tt.addr, func(t *testing.T) {
			var ip netip.Addr
			if tt.addr != "" {
				ip = netip.MustParseAddr(tt.addr)
			}
			if got := ClassifyIP(ip); got != tt.want {
				t.Fatalf("ClassifyIP(%s)=%v want %v", ip, got, tt.want)
			}
			if got := IsFakeIP(ip); got != (tt.want == AddressFakeIP4 || tt.want == AddressFakeIP6) {
				t.Fatalf("IsFakeIP(%s)=%v", ip, got)
			}
		})
	}
}
