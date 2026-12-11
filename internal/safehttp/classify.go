package safehttp

import "net/netip"

// AddressClass describes an address, not permission to connect to it.
// FakeIP has precedence over the containing benchmark/ULA categories.
type AddressClass uint8

const (
	AddressInvalid AddressClass = iota
	AddressFakeIP4
	AddressFakeIP6
	AddressRFC1918
	AddressULA
	AddressLoopback
	AddressLinkLocal
	AddressCGNAT
	AddressDocumentation
	AddressBenchmark
	AddressSpecial
	AddressPublic
)

// These are the sole production definitions of the FakeIP ranges.
var (
	fakeIP4       = netip.MustParsePrefix("198.18.0.0/15")
	fakeIP6       = netip.MustParsePrefix("fc00::/18")
	cgnat         = netip.MustParsePrefix("100.64.0.0/10")
	benchmark6    = netip.MustParsePrefix("2001:2::/48")
	documentation = []netip.Prefix{
		netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("198.51.100.0/24"),
		netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("3fff::/20"),
	}
	// Keep the historical Guard's other special-purpose ranges unchanged.
	special = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("192.0.0.0/24"),
		netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("224.0.0.0/4"),
		netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("64:ff9b::/96"),
		netip.MustParsePrefix("64:ff9b:1::/48"), netip.MustParsePrefix("100::/64"),
		netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2002::/16"),
		netip.MustParsePrefix("5f00::/16"), netip.MustParsePrefix("fec0::/10"),
	}
)

// ClassifyIP unmaps IPv4-mapped addresses before classifying them.
// Invalid addresses must never be interpreted as public.
func ClassifyIP(ip netip.Addr) AddressClass {
	ip = ip.Unmap()
	switch {
	case !ip.IsValid():
		return AddressInvalid
	case fakeIP4.Contains(ip):
		return AddressFakeIP4
	case fakeIP6.Contains(ip):
		return AddressFakeIP6
	case ip.IsLoopback():
		return AddressLoopback
	case ip.IsLinkLocalUnicast():
		return AddressLinkLocal
	case cgnat.Contains(ip):
		return AddressCGNAT
	}
	for _, p := range documentation {
		if p.Contains(ip) {
			return AddressDocumentation
		}
	}
	if benchmark6.Contains(ip) {
		return AddressBenchmark
	}
	if ip.IsUnspecified() || ip.IsMulticast() {
		return AddressSpecial
	}
	for _, p := range special {
		if p.Contains(ip) {
			return AddressSpecial
		}
	}
	if ip.IsPrivate() {
		if ip.Is4() {
			return AddressRFC1918
		}
		return AddressULA
	}
	return AddressPublic
}

// IsFakeIP uses the same classification as Guard, Store and dedicated resolvers.
func IsFakeIP(ip netip.Addr) bool {
	c := ClassifyIP(ip)
	return c == AddressFakeIP4 || c == AddressFakeIP6
}
