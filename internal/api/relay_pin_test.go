package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/config"
	"github.com/zggnh12345/mirror-lens/internal/gateway"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

func stubLookup(t *testing.T, addrs []string, err error) {
	t.Helper()
	old := relayLookup
	relayLookup = func(ctx context.Context, host string) ([]netip.Addr, error) {
		if err != nil {
			return nil, err
		}
		out := make([]netip.Addr, 0, len(addrs))
		for _, s := range addrs {
			out = append(out, netip.MustParseAddr(s))
		}
		return out, nil
	}
	t.Cleanup(func() { relayLookup = old })
}

func newPinServer(t *testing.T, st *store.Store) (*Server, *gateway.Gateway) {
	t.Helper()
	gw := gateway.New(st, gateway.Options{})
	s := &Server{st: st, gw: gw}
	s.cfg.Store(config.Default())
	return s, gw
}

func addRelay(t *testing.T, st *store.Store, url string) int64 {
	t.Helper()
	id, err := st.AddSource(store.Source{Name: "relay", BaseURL: url, Origin: "manual", Enabled: true, Status: "usable"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetSourceTrusted(id, true); err != nil {
		t.Fatal(err)
	}
	return id
}

func pinsOf(t *testing.T, st *store.Store) store.TrustedRelay {
	t.Helper()
	list, err := st.ListTrustedRelays()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("应有 1 条信任源，实际 %d", len(list))
	}
	return list[0]
}

// TP-06：空状态不再被 ensurePins 自动重钉；必须经显式确认入口。
func TestEnsurePinsEmptyStateRequiresConfirmation(t *testing.T) {
	st, _ := newTestServer(t)
	stubLookup(t, []string{"1.1.1.1", "8.8.8.8", "2606:4700::1111"}, nil)
	s, _ := newPinServer(t, st)
	addRelay(t, st, "https://relay.example:8443")

	if err := s.syncTrusted(); err != nil {
		t.Fatal(err)
	}
	p := pinsOf(t, st)
	if p.PinState != "" {
		t.Fatalf("空状态不得被自动重钉，实际 %q", p.PinState)
	}
	if p.PinIPv4 != "" || p.PinIPv6 != "" {
		t.Fatalf("未经确认不得写入地址：%q / %q", p.PinIPv4, p.PinIPv6)
	}
	if p.PinAt != 0 {
		t.Fatal("未经确认不得记录 pin_at")
	}
}

// TP-06：显式确认后的重新解析落到内网 → 拒绝；不回退系统 DNS，不写 pin。
func TestRepinConfirmedHostPrivateResultRejected(t *testing.T) {
	st, _ := newTestServer(t)
	stubLookup(t, []string{"10.0.0.5"}, nil)
	s, _ := newPinServer(t, st)
	id := addRelay(t, st, "https://relay.example")

	if err := s.repinConfirmedHost(id); err == nil {
		t.Fatal("内网结果必须被拒绝")
	}
	p := pinsOf(t, st)
	if p.PinState != "" || p.PinIPv4 != "" || p.PinIPv6 != "" {
		t.Fatalf("内网结果不得留下 pin：state=%q v4=%q v6=%q", p.PinState, p.PinIPv4, p.PinIPv6)
	}
}

// 窗口到期仍未解析成功 → expired，网关不再拨这个站。
func TestEnsurePinsExpiresAfterWindow(t *testing.T) {
	st, _ := newTestServer(t)
	s, _ := newPinServer(t, st)
	id := addRelay(t, st, "https://relay.example")
	if err := st.SetRelayPin(id, "unresolved", "", "", time.Now().Add(-time.Minute).Unix()); err != nil {
		t.Fatal(err)
	}
	if err := s.syncTrusted(); err != nil {
		t.Fatal(err)
	}
	if p := pinsOf(t, st); p.PinState != "expired" {
		t.Fatalf("应 expired，实际 %q", p.PinState)
	}
}

// 窗口内反复解析失败不能续期，否则就成了永久豁免。
func TestEnsurePinsDoesNotExtendWindow(t *testing.T) {
	st, _ := newTestServer(t)
	stubLookup(t, nil, errors.New("dns down"))
	s, _ := newPinServer(t, st)
	id := addRelay(t, st, "https://relay.example")
	until := time.Now().Add(3 * time.Hour).Unix()
	if err := st.SetRelayPin(id, "unresolved", "", "", until); err != nil {
		t.Fatal(err)
	}
	if err := s.syncTrusted(); err != nil {
		t.Fatal(err)
	}
	p := pinsOf(t, st)
	if p.PinGraceUntil != until {
		t.Fatalf("窗口不该被续期：%d → %d", until, p.PinGraceUntil)
	}
}

// 已经钉住的站不再做 DNS：解析器被调用就失败。
func TestEnsurePinsSkipsPinned(t *testing.T) {
	st, _ := newTestServer(t)
	called := false
	old := relayLookup
	relayLookup = func(ctx context.Context, host string) ([]netip.Addr, error) {
		called = true
		return nil, errors.New("不该解析")
	}
	t.Cleanup(func() { relayLookup = old })

	s, _ := newPinServer(t, st)
	id := addRelay(t, st, "https://relay.example")
	if err := st.SetRelayPin(id, "confirmed", "1.1.1.1", "2606:4700::1111", 0); err != nil {
		t.Fatal(err)
	}
	if err := s.syncTrusted(); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("confirmed 的站不该再解析")
	}
}

// 窗口到期后即使没重新同步，面板也要显示 expired（网关已按此拒绝拨号）。
func TestTrustedListShowsEffectiveExpired(t *testing.T) {
	st, h := newTestServer(t)
	ck := setupPanel(t, h)
	id := addRelay(t, st, "https://relay.example")
	if err := st.SetRelayPin(id, "unresolved", "", "", time.Now().Add(-time.Minute).Unix()); err != nil {
		t.Fatal(err)
	}
	rec := get(h, "/api/trusted", nil, ck)
	if rec.Code != 200 {
		t.Fatalf("状态码 %d", rec.Code)
	}
	var out struct {
		Sources []struct {
			PinState string `json:"pin_state"`
		} `json:"sources"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Sources) != 1 || out.Sources[0].PinState != "expired" {
		t.Fatalf("应显示 expired，实际 %+v", out.Sources)
	}
}

// fakeip 的 198.18/15、ULA fc00::/7 这类地址不是中转的真实地址，
// 钉住只会把拨号钉死，解析阶段就得丢掉。
func TestResolveRelayHostDropsBogusAddrs(t *testing.T) {
	old := relayLookup
	defer func() { relayLookup = old }()
	relayLookup = func(ctx context.Context, host string) ([]netip.Addr, error) {
		return []netip.Addr{
			netip.MustParseAddr("198.18.0.58"),
			netip.MustParseAddr("fc00::3b"),
			netip.MustParseAddr("203.0.113.9"),
			netip.MustParseAddr("140.245.70.117"),
			netip.MustParseAddr("2603:c024:10:d9ee:0:3982:3cdf:d2e9"),
		}, nil
	}
	v4, v6, err := resolveRelayHost("gp.example.org", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if len(v4) != 1 || v4[0] != "140.245.70.117" {
		t.Fatalf("v4 过滤不对: %v", v4)
	}
	if len(v6) != 1 || v6[0] != "2603:c024:10:d9ee:0:3982:3cdf:d2e9" {
		t.Fatalf("v6 过滤不对: %v", v6)
	}
}

// 全是伪造地址时要报错，而不是“钉住一个假的”。
func TestResolveRelayHostAllBogusFails(t *testing.T) {
	old := relayLookup
	defer func() { relayLookup = old }()
	relayLookup = func(ctx context.Context, host string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("198.18.0.58"), netip.MustParseAddr("fc00::3b")}, nil
	}
	if _, _, err := resolveRelayHost("fakeip.example.org", time.Second); err == nil {
		t.Fatal("全是伪造地址却解析成功了")
	}
}

func TestBogusPinAddr(t *testing.T) {
	bad := []string{"198.18.0.1", "198.19.255.255", "fc00::1", "fd12:3456::1", "100.64.0.1", "169.254.1.1", "203.0.113.5", "fe80::1", "ff02::1"}
	for _, s := range bad {
		if bogusPinAddr(netip.MustParseAddr(s)) == "" {
			t.Errorf("%s 应该被判定为伪造/保留", s)
		}
	}
	good := []string{"140.245.70.117", "2603:c024:10:d9ee:0:3982:3cdf:d2e9", "1.1.1.1", "2606:4700:4700::1111"}
	for _, s := range good {
		if r := bogusPinAddr(netip.MustParseAddr(s)); r != "" {
			t.Errorf("%s 被误判为 %s", s, r)
		}
	}
}
