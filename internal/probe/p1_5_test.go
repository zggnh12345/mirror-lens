package probe

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/safehttp"
)

// P1-5：TLS 证书探测只解析一次，并拨解析出的字面量；失败不得回退成
// “把域名再交给系统解析一次”。
func TestP15TLSInfoResolvesOnceAndDialsLiteral(t *testing.T) {
	ConfigureForTest(true, true)
	defer ConfigureForTest(true, true)

	oldLookup := lookupNetIP
	t.Cleanup(func() { lookupNetIP = oldLookup })
	var calls atomic.Int32
	var gotHost atomic.Value
	lookupNetIP = func(ctx context.Context, network, host string) ([]netip.Addr, error) {
		calls.Add(1)
		gotHost.Store(host)
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}

	var hellos atomic.Int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	srv.TLS = &tls.Config{GetConfigForClient: func(hi *tls.ClientHelloInfo) (*tls.Config, error) {
		hellos.Add(1)
		return nil, nil
	}}
	srv.StartTLS()
	defer srv.Close()

	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = tlsInfo(context.Background(), "https://probe.test:"+u.Port())
	if err == nil {
		t.Fatal("自签证书应判为不可信，实际 nil")
	}
	if calls.Load() != 1 {
		t.Fatalf("lookup 调用次数=%d，期望恰好 1 次", calls.Load())
	}
	if got, _ := gotHost.Load().(string); got != "probe.test" {
		t.Fatalf("解析 Host=%q，期望 probe.test", got)
	}
	if hellos.Load() != 1 {
		t.Fatalf("TLS 握手次数=%d，期望 1 次；说明未拨解析出的字面量", hellos.Load())
	}
}

func TestP15TLSInfoResolveFailureDoesNotFallbackToDial(t *testing.T) {
	oldLookup := lookupNetIP
	t.Cleanup(func() { lookupNetIP = oldLookup })
	lookupNetIP = func(ctx context.Context, network, host string) ([]netip.Addr, error) {
		return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
	}
	_, _, err := tlsInfo(context.Background(), "https://probe.test:443")
	var te *TLSError
	if !errors.As(err, &te) {
		t.Fatalf("期望结构化 TLSError，得到 %T %v", err, err)
	}
	if te.Stage != "tls_resolve" {
		t.Fatalf("失败阶段=%q，期望 tls_resolve（不得回退为域名拨号）", te.Stage)
	}
}

func TestP15TLSDialTargetHonorsIPFamily(t *testing.T) {
	g4 := safehttp.New(safehttp.Options{IPFamily: "v4"})
	g6 := safehttp.New(safehttp.Options{IPFamily: "v6"})
	oldLookup := lookupNetIP
	t.Cleanup(func() { lookupNetIP = oldLookup })
	lookupNetIP = func(ctx context.Context, network, host string) ([]netip.Addr, error) {
		return []netip.Addr{
			netip.MustParseAddr("8.8.8.8"),
			netip.MustParseAddr("2001:4860:4860::8888"),
		}, nil
	}
	got4, err := tlsDialTarget(context.Background(), "probe.test", 443, g4)
	if err != nil || got4 != "8.8.8.8:443" {
		t.Fatalf("v4 target=%q err=%v，期望 8.8.8.8:443", got4, err)
	}
	got6, err := tlsDialTarget(context.Background(), "probe.test", 443, g6)
	if err != nil || !strings.HasPrefix(got6, "[2001:4860:4860::8888]:443") {
		t.Fatalf("v6 target=%q err=%v，期望 v6 字面量", got6, err)
	}
}

func TestP15TLSDialTargetEmptyAfterFamilyFilterFails(t *testing.T) {
	g6 := safehttp.New(safehttp.Options{IPFamily: "v6"})
	oldLookup := lookupNetIP
	t.Cleanup(func() { lookupNetIP = oldLookup })
	lookupNetIP = func(ctx context.Context, network, host string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
	}
	if target, err := tlsDialTarget(context.Background(), "probe.test", 443, g6); err == nil {
		t.Fatalf("族过滤为空必须报错，实际 target=%q", target)
	}
}
