package gateway

import (
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/safehttp"
	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

const explicitSNIHandshakeTimeout = 10 * time.Second

// sniRoutedTransport preserves the ordinary guarded pool for default TLS
// identity and creates a fresh, non-reusable transport for each explicit
// Endpoint SNI request. The outer URL guard still runs for every request.
type sniRoutedTransport struct {
	outer safehttp.RoundTripper
	check func(*url.URL) error
	base  *http.Transport
}

func (t *sniRoutedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil {
		return nil, errors.New("nil request")
	}
	name, ok := explicitTLSName(req)
	if !ok {
		return t.outer.RoundTrip(req)
	}
	if err := t.check(req.URL); err != nil {
		return nil, err
	}
	baseConfig := t.base.TLSClientConfig
	if baseConfig == nil {
		baseConfig = &tls.Config{}
	}
	tr := &http.Transport{
		DialContext:           t.base.DialContext,
		Proxy:                 nil,
		DisableKeepAlives:     true,
		ForceAttemptHTTP2:     false,
		TLSNextProto:          map[string]func(string, *tls.Conn) http.RoundTripper{},
		TLSHandshakeTimeout:   explicitSNIHandshakeTimeout,
		ResponseHeaderTimeout: t.base.ResponseHeaderTimeout,
		IdleConnTimeout:       t.base.IdleConnTimeout,
		MaxIdleConnsPerHost:   t.base.MaxIdleConnsPerHost,
		TLSClientConfig:       &tls.Config{ServerName: name, MinVersion: tls.VersionTLS12, RootCAs: baseConfig.RootCAs},
	}
	resp, err := tr.RoundTrip(req)
	if err != nil {
		tr.CloseIdleConnections()
		return nil, err
	}
	resp.Body = &sniResponseBody{ReadCloser: resp.Body, transport: tr}
	return resp, nil
}

type sniResponseBody struct {
	io.ReadCloser
	transport *http.Transport
}

func (b *sniResponseBody) Close() error {
	err := b.ReadCloser.Close()
	b.transport.CloseIdleConnections()
	return err
}

func explicitTLSName(req *http.Request) (string, bool) {
	policy, ok := v2auth.PolicyFromContext(req.Context())
	if !ok || policy.TLSServerName == "" {
		return "", false
	}
	name := policy.TLSServerName
	if strings.ContainsAny(name, "\x00\r\n \t[]") || name == "." || strings.HasSuffix(name, ".") {
		return "", false
	}
	for _, label := range strings.Split(name, ".") {
		if label == "" {
			return "", false
		}
	}
	return name, true
}

func URLOrigin(req *http.Request) string {
	if req == nil || req.URL == nil {
		return ""
	}
	scheme := strings.ToLower(req.URL.Scheme)
	host := strings.ToLower(req.URL.Hostname())
	port := req.URL.Port()
	if port == "" {
		port = "443"
		if scheme != "https" {
			port = "80"
		}
	}
	return scheme + "://" + host + ":" + port
}

func installSNIDialer(cli *http.Client, guard *safehttp.Guard) {
	outer, ok := cli.Transport.(safehttp.RoundTripper)
	if !ok || outer == nil {
		return
	}
	guarded, ok := outer.(*safehttp.GuardedTransport)
	if !ok {
		return
	}
	base := guarded.UnderlyingTransport()
	cli.Transport = &sniRoutedTransport{outer: guarded, check: guarded.Check, base: base}
}
