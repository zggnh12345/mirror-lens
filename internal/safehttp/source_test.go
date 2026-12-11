package safehttp

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"reflect"
	"sync"
	"testing"
	"time"
)

func TestSourceAPI(t *testing.T) {
	if _, ok := reflect.TypeOf(Options{}).FieldByName("AllowFakeIP"); !ok {
		t.Fatal("missing default-false AllowFakeIP option")
	}
	if _, ok := any(Default()).(interface {
		DialContext(context.Context, string, string) (net.Conn, error)
	}); !ok {
		t.Fatal("missing source-aware DialContext")
	}
}

// Instance-private seams model DNS answers and observe the numeric socket boundary;
// they do not claim to exercise a real transparent FakeIP network.
func TestSourceDNS(t *testing.T) {
	for _, mode := range []string{"auto", "v4", "v6"} {
		for _, enabled := range []bool{false, true} {
			t.Run(mode+map[bool]string{true: "-on", false: "-off"}[enabled], func(t *testing.T) {
				g := New(Options{AllowFakeIP: enabled, IPFamily: mode})
				lookups := 0
				var mu sync.Mutex
				var targets []string
				g.lookupNetIP = func(ctx context.Context, n, h string) ([]netip.Addr, error) {
					lookups++
					if n != "ip" || h != "source.invalid" {
						t.Errorf("lookup %s %s", n, h)
					}
					return []netip.Addr{netip.MustParseAddr("::ffff:198.18.0.1"), netip.MustParseAddr("198.18.0.1"), netip.MustParseAddr("fc00::1"), netip.MustParseAddr("10.0.0.1"), {}}, nil
				}
				g.dialIP = func(ctx context.Context, n, a string) (net.Conn, error) {
					mu.Lock()
					targets = append(targets, n+" "+a)
					mu.Unlock()
					x, y := net.Pipe()
					y.Close()
					return x, nil
				}
				c, err := g.DialContext(context.Background(), "tcp", "source.invalid:443")
				if c != nil {
					c.Close()
				}
				if enabled && err != nil {
					t.Fatal(err)
				}
				if !enabled && !errors.Is(err, ErrBlocked) {
					t.Fatalf("off error %v", err)
				}
				if lookups != 1 {
					t.Fatalf("lookups %d", lookups)
				}
				mu.Lock()
				defer mu.Unlock()
				for _, a := range targets {
					if a != "tcp4 198.18.0.1:443" && a != "tcp6 [fc00::1]:443" {
						t.Errorf("unexpected socket %q", a)
					}
				}
				if !enabled && len(targets) != 0 {
					t.Fatal(targets)
				}
			})
		}
	}
}

func TestSourceErrorsAndLiteral(t *testing.T) {
	g := New(Options{AllowFakeIP: true, AllowPrivate: true, AllowLoopback: true, IPFamily: "v4"})
	calls := 0
	g.dialIP = func(context.Context, string, string) (net.Conn, error) { calls++; return nil, errors.New("socket") }
	for _, ip := range []string{"198.18.0.0", "198.19.255.255", "fc00::", "fc00:3fff:ffff:ffff:ffff:ffff:ffff:ffff", "::ffff:198.18.0.1"} {
		p := netip.MustParseAddr(ip)
		for _, check := range []func(netip.Addr) error{g.CheckIP, g.CheckIPStrict} {
			if !errors.Is(check(p), ErrBlocked) {
				t.Fatal(ip)
			}
		}
		if _, err := g.DialContext(context.Background(), "tcp", net.JoinHostPort(ip, "443")); !errors.Is(err, ErrBlocked) {
			t.Fatal(err)
		}
		if err := g.Dialer().Control("tcp", net.JoinHostPort(ip, "443"), nil); !errors.Is(err, ErrBlocked) {
			t.Fatal(err)
		}
	}
	sentinel := errors.New("dns error")
	for _, dnsErr := range []error{sentinel, nil} {
		g.lookupNetIP = func(context.Context, string, string) ([]netip.Addr, error) {
			if dnsErr == nil {
				return nil, nil
			}
			return []netip.Addr{netip.MustParseAddr("198.18.0.1")}, dnsErr
		}
		if _, err := g.DialContext(context.Background(), "tcp", "source.invalid:443"); err == nil {
			t.Fatal("DNS error/empty accepted")
		}
	}
	g.lookupNetIP = func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("198.18.0.1")}, nil
	}
	if _, err := g.strictDialContext(context.Background(), "tcp", "source.invalid:443"); !errors.Is(err, ErrBlocked) {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("forbidden sockets %d", calls)
	}
	if !g.Clone().o.AllowFakeIP || g.Clone() == g {
		t.Fatal("clone lost config")
	}
}

func TestSourceBudgetAndLateConnection(t *testing.T) {
	g := New(Options{AllowFakeIP: true, DialTimeout: 80 * time.Millisecond})
	g.lookupNetIP = func(ctx context.Context, n, h string) ([]netip.Addr, error) {
		select {
		case <-time.After(40 * time.Millisecond):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return []netip.Addr{netip.MustParseAddr("198.18.0.1")}, nil
	}
	g.dialIP = func(ctx context.Context, n, a string) (net.Conn, error) { <-ctx.Done(); return nil, ctx.Err() }
	start := time.Now()
	_, err := g.DialContext(context.Background(), "tcp", "source.invalid:443")
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 250*time.Millisecond {
		t.Fatalf("shared budget %v %v", time.Since(start), err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := g.DialContext(ctx, "tcp", "source.invalid:443"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	g = New(Options{AllowFakeIP: true})
	g.lookupNetIP = func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("198.18.0.1"), netip.MustParseAddr("fc00::1")}, nil
	}
	late := make(chan net.Conn, 1)
	started := make(chan struct{})
	g.dialIP = func(ctx context.Context, n, a string) (net.Conn, error) {
		if n == "tcp4" {
			<-started
			x, y := net.Pipe()
			y.Close()
			return x, nil
		}
		close(started)
		<-ctx.Done()
		x, y := net.Pipe()
		late <- y
		return x, nil
	}
	c, err := g.DialContext(context.Background(), "tcp", "source.invalid:443")
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	select {
	case peer := <-late:
		defer peer.Close()
		peer.SetReadDeadline(time.Now().Add(time.Second))
		b := make([]byte, 1)
		if _, err := peer.Read(b); err == nil {
			t.Fatal("late conn not closed")
		} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
			t.Fatal("late connection remained open until read deadline")
		}
	case <-time.After(time.Second):
		t.Fatal("loser not canceled")
	}
}
