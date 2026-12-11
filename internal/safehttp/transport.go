package safehttp

import (
	"errors"
	"net/http"
	"net/url"
)

// GuardedTransport validates every request, including direct RoundTrip and pool
// hits. Configure the underlying transport before first use, not concurrently.
// Its accessor is for trusted TLS/SNI adapters; requests must use this wrapper.
type RoundTripper = http.RoundTripper

type GuardedTransport struct {
	transport *http.Transport
	check     func(*url.URL) error
}

// Check runs outer URL admission without dialing. SNI adapters use it before
// creating their isolated per-request transport.
func (t *GuardedTransport) Check(u *url.URL) error { return t.check(u) }

// NewGuardedTransport wraps an existing Guard in a caller-owned Transport. Used
// only by trusted TLS/SNI adapters that need to keep URL admission intact while
// running an isolated per-request transport.
func NewGuardedTransport(g *Guard, tr *http.Transport) *GuardedTransport {
	return &GuardedTransport{transport: tr, check: g.Check}
}

func (t *GuardedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil {
		return nil, errors.New("nil request")
	}
	if err := t.check(req.URL); err != nil {
		return nil, err
	}
	return t.transport.RoundTrip(req)
}

// UnderlyingTransport exposes the owned pool for trusted TLS/SNI configuration.
func (t *GuardedTransport) UnderlyingTransport() *http.Transport { return t.transport }
func (t *GuardedTransport) CloseIdleConnections()                { t.transport.CloseIdleConnections() }
