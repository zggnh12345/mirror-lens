package gateway

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"

	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

// installSNIDialer 让同一 Transport 按请求 Context 里的 Endpoint 策略选择
// TLS SNI。为空时回退 URL Host，保持未配置 Endpoint 的旧行为。
func installSNIDialer(cli *http.Client) {
	tr, ok := cli.Transport.(*http.Transport)
	if !ok || tr == nil || tr.DialTLSContext != nil {
		return
	}
	dial := tr.DialContext
	if dial == nil {
		d := &net.Dialer{}
		dial = d.DialContext
	}
	tr.DialTLSContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		raw, err := dial(ctx, "tcp", addr)
		if err != nil {
			return nil, err
		}
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			raw.Close()
			return nil, err
		}
		serverName := host
		if p, ok := v2auth.PolicyFromContext(ctx); ok && p.TLSServerName != "" {
			serverName = p.TLSServerName
		}
		conn := tls.Client(raw, &tls.Config{ServerName: serverName, MinVersion: tls.VersionTLS12})
		if err := conn.HandshakeContext(ctx); err != nil {
			raw.Close()
			return nil, err
		}
		return conn, nil
	}
}
