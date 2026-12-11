package safehttp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"time"
)

// sourceDial keeps the DNS provenance local to this invocation. Only validated
// numeric candidates reach dial; no external context value can grant permission.
func (g *Guard) sourceDial(parent context.Context, network, address string, strict bool) (net.Conn, error) {
	if network != "tcp" && network != "tcp4" && network != "tcp6" {
		return nil, fmt.Errorf("unsupported network %q", network)
	}
	ctx, cancel := context.WithTimeout(parent, g.o.DialTimeout)
	defer cancel()
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	check := g.CheckIP
	if strict {
		check = g.CheckIPStrict
	}
	var ips []netip.Addr
	if ip, e := netip.ParseAddr(host); e == nil {
		if err := check(ip); err != nil {
			return nil, err
		}
		ips = []netip.Addr{ip}
	} else {
		lookup := g.lookupNetIP
		if lookup == nil {
			lookup = net.DefaultResolver.LookupNetIP
		}
		ips, err = lookup(ctx, "ip", host)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, errors.New("DNS returned no addresses")
		}
		var valid []netip.Addr
		for _, ip := range ips {
			ip = ip.Unmap()
			if !strict && g.o.AllowFakeIP && IsFakeIP(ip) {
				valid = append(valid, ip)
			} else if check(ip) == nil {
				valid = append(valid, ip)
			}
		}
		ips = valid
	}
	var families [2][]netip.Addr
	seen := make(map[netip.Addr]bool)
	for _, ip := range g.orderIPs(ips) {
		if ip.Zone() != "" || seen[ip] {
			continue
		}
		seen[ip] = true
		if ip.Is4() && network != "tcp6" {
			families[0] = append(families[0], ip)
		}
		if ip.Is6() && network != "tcp4" {
			families[1] = append(families[1], ip)
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	dial := g.dialIP
	if dial == nil {
		d := &net.Dialer{KeepAlive: 30 * time.Second}
		dial = d.DialContext
	}
	type result struct {
		conn net.Conn
		err  error
	}
	results := make(chan result) // ownership transfer, never abandon a buffered conn
	workers := 0
	for index, list := range families {
		if len(list) == 0 {
			continue
		}
		workers++
		go func(index int, list []netip.Addr) {
			var last error
			// Start IPv6 after the configured fallback delay only when IPv4 exists.
			if index == 1 && len(families[0]) > 0 {
				delay := g.o.FallbackDelay
				if delay <= 0 {
					delay = time.Millisecond
				}
				timer := time.NewTimer(delay)
				select {
				case <-timer.C:
				case <-ctx.Done():
					timer.Stop()
					return
				}
			}
			for _, ip := range list {
				if ctx.Err() != nil {
					return
				}
				n := "tcp6"
				if ip.Is4() {
					n = "tcp4"
				}
				c, e := dial(ctx, n, net.JoinHostPort(ip.String(), port))
				if e != nil {
					if c != nil {
						c.Close()
					}
					last = e
					continue
				}
				if c == nil {
					last = errors.New("dial returned nil connection")
					continue
				}
				if ctx.Err() != nil {
					c.Close()
					return
				}
				select {
				case results <- result{conn: c}:
				case <-ctx.Done():
					c.Close()
				}
				return
			}
			select {
			case results <- result{err: last}:
			case <-ctx.Done():
			}
		}(index, list)
	}
	if workers == 0 {
		return nil, errBlocked
	}
	var failures []error
	for i := 0; i < workers; i++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case r := <-results:
			if ctx.Err() != nil {
				if r.conn != nil {
					r.conn.Close()
				}
				return nil, ctx.Err()
			}
			if r.conn != nil {
				return r.conn, nil
			}
			failures = append(failures, r.err)
		}
	}
	return nil, errors.Join(failures...)
}
