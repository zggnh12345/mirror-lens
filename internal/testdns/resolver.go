// Package testdns supplies controlled DNS wire responses over real loopback UDP.
// It is test support only; callers must not run in parallel while installed.
package testdns

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"sync"
	"testing"
)

type Server struct {
	mu      sync.Mutex
	dials   int
	queries map[string]int
	targets []string
	dnsAddr string
	qtypes  map[string]int
}

// Install replaces the system resolver and restores it at test cleanup. Unknown
// names get NXDOMAIN, never an external DNS fallback. Empty records mean NODATA.
func Install(t *testing.T, records map[string][]netip.Addr) *Server {
	t.Helper()
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{queries: make(map[string]int), qtypes: make(map[string]int), dnsAddr: conn.LocalAddr().String()}
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 4096)
		for {
			n, peer, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			response, host, typ, err := answer(buf[:n], records)
			if err != nil {
				continue
			}
			s.mu.Lock()
			s.queries[host]++
			s.qtypes[fmt.Sprintf("%s/%d", host, typ)]++
			s.mu.Unlock()
			_, _ = conn.WriteTo(response, peer)
		}
	}()
	old := net.DefaultResolver
	net.DefaultResolver = &net.Resolver{PreferGo: true, StrictErrors: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		s.mu.Lock()
		s.dials++
		s.mu.Unlock()
		return (&net.Dialer{}).DialContext(ctx, "udp4", conn.LocalAddr().String())
	}}
	t.Cleanup(func() { net.DefaultResolver = old; conn.Close(); <-done })
	return s
}

func (s *Server) RecordTarget(addr string) {
	if addr == s.dnsAddr {
		return // ConnectStart also reports the UDP DNS socket; callers assert target TCP only.
	}
	s.mu.Lock()
	s.targets = append(s.targets, addr)
	s.mu.Unlock()
}

func (s *Server) Targets() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.targets...)
}

func (s *Server) AssertQueried(t *testing.T, host string) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dials == 0 || s.queries[strings.ToLower(host)] == 0 {
		t.Fatalf("controlled resolver not used for %q: dials=%d queries=%v", host, s.dials, s.queries)
	}
}

func answer(q []byte, records map[string][]netip.Addr) ([]byte, string, uint16, error) {
	if len(q) < 12 || binary.BigEndian.Uint16(q[4:6]) != 1 {
		return nil, "", 0, fmt.Errorf("invalid question")
	}
	off := 12
	var labels []string
	for {
		if off >= len(q) {
			return nil, "", 0, fmt.Errorf("short name")
		}
		n := int(q[off])
		off++
		if n == 0 {
			break
		}
		if n > 63 || off+n > len(q) {
			return nil, "", 0, fmt.Errorf("invalid label")
		}
		labels = append(labels, string(q[off:off+n]))
		off += n
	}
	if off+4 > len(q) {
		return nil, "", 0, fmt.Errorf("short question")
	}
	typ := binary.BigEndian.Uint16(q[off : off+2])
	off += 4
	host := strings.ToLower(strings.Join(labels, "."))
	ips, exists := records[host]
	out := append([]byte(nil), q[:off]...)
	binary.BigEndian.PutUint16(out[2:4], 0x8180)
	if !exists {
		binary.BigEndian.PutUint16(out[2:4], 0x8183)
	}
	for i := 6; i < 12; i++ {
		out[i] = 0
	}
	count := uint16(0)
	for _, ip := range ips {
		ip = ip.Unmap()
		var data []byte
		if typ == 1 && ip.Is4() {
			a := ip.As4()
			data = a[:]
		}
		if typ == 28 && ip.Is6() {
			a := ip.As16()
			data = a[:]
		}
		if data == nil {
			continue
		}
		out = append(out, 0xc0, 0x0c, byte(typ>>8), byte(typ), 0, 1, 0, 0, 0, 0, 0, byte(len(data)))
		out = append(out, data...)
		count++
	}
	binary.BigEndian.PutUint16(out[6:8], count)
	return out, host, typ, nil
}
