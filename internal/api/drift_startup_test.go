package api

import (
	"context"
	"net/netip"
	"path/filepath"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/config"
	"github.com/zggnh12345/mirror-lens/internal/gateway"
	"github.com/zggnh12345/mirror-lens/internal/runner"
	"github.com/zggnh12345/mirror-lens/internal/store"
)

// 启动后立即做一次只读漂移巡检（不是等 24h），且只告警不改 pin。
func TestConfirmedPinDriftCheckedAtStartup(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "d.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	id := addRelay(t, st, "https://relay.example:443")
	if err := st.SetRelayPin(id, "confirmed", "1.1.1.1", "", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`UPDATE sources SET pin_confirmed_at=123 WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	called := make(chan struct{}, 1)
	old := relayLookup
	relayLookup = func(ctx context.Context, host string) ([]netip.Addr, error) {
		select {
		case called <- struct{}{}:
		default:
		}
		return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
	}
	t.Cleanup(func() { relayLookup = old })

	gw := gateway.New(st, gateway.Options{})
	_ = New(st, runner.New(st), gw, nil, nil, WithConfig(config.Default(), filepath.Join(t.TempDir(), "config.yaml")))

	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("启动后未立即执行 confirmed pin 的只读漂移巡检")
	}
	time.Sleep(50 * time.Millisecond) // 等巡检完成比较（不改写）
	host, state, v4, v6, confirmedAt, _ := readPinRow(t, st, id)
	if host != "relay.example:443" || state != "confirmed" || v4 != "1.1.1.1" || v6 != "" || confirmedAt != 123 {
		t.Fatalf("漂移巡检不得自动改 pin: host=%q state=%q v4=%q v6=%q conf=%d", host, state, v4, v6, confirmedAt)
	}
}
