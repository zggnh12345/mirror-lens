package safehttp

import (
	"context"
	"net"
	"net/netip"
)

func (g *Guard) LookupNetIP() func(context.Context, string, string) ([]netip.Addr, error) {
	return g.lookupNetIP
}

func (g *Guard) SetLookupNetIP(f func(context.Context, string, string) ([]netip.Addr, error)) {
	g.lookupNetIP = f
}

func (g *Guard) SetDialIP(f func(context.Context, string, string) (net.Conn, error)) {
	g.dialIP = f
}

func (g *Guard) OptionsForTest() Options {
	return g.o
}
