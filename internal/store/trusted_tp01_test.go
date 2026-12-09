package store

import "testing"

// TP-01：历史遗留行 trusted=1 但 pin_host=”，旧 pin_ipv4 仍非空且
// pin_state='confirmed'。生产读取入口 ListTrustedRelays 必须把这种行判为
// needs_reconfirmation 并清空返回的 pin 地址，绝不能沿用旧 IP 静默确认。
func TestTP01LegacyEmptyPinHostNeedsReconfirmation(t *testing.T) {
	st := openTest(t)
	id, err := st.AddSource(Source{
		Name: "legacy", BaseURL: "https://legacy.example:9443",
		Origin: "manual", Enabled: true, Status: "usable",
	})
	if err != nil {
		t.Fatal(err)
	}
	// 直接构造升级前的历史行：pin_host 为空，但旧 IP 与 confirmed 状态仍在。
	if _, err := st.DB().Exec(`UPDATE sources SET
		trusted=1, pin_host='', pin_ipv4='1.1.1.1,8.8.8.8', pin_ipv6='',
		pin_state='confirmed', pin_at=1700000000, pin_confirmed_at=1700000000,
		pin_grace_until=0 WHERE id=?`, id); err != nil {
		t.Fatalf("构造历史空 pin_host 行失败: %v", err)
	}

	list, err := st.ListTrustedRelays()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("应只有一条信任源，实际 %d", len(list))
	}
	got := list[0]
	if got.PinState != "needs_reconfirmation" {
		t.Fatalf("空 pin_host 的历史行必须要求重新确认，实际 pin_state=%q", got.PinState)
	}
	if got.PinIPv4 != "" || got.PinIPv6 != "" {
		t.Fatalf("重新确认前必须清空返回的 pin IP，实际 v4=%q v6=%q", got.PinIPv4, got.PinIPv6)
	}
	// Host 只能来自当前可路由 Endpoint 的 Origin，不能凭 base_url 直接放行。
	if got.PinHost != "legacy.example:9443" {
		t.Fatalf("pin_host 应绑定当前路由 Endpoint 的 Host，实际 %q", got.PinHost)
	}

	// 再读一次仍停在 needs_reconfirmation：读取路径不得把遗留行静默升级为
	// confirmed，也不得重新带回旧 IP。
	again, err := st.ListTrustedRelays()
	if err != nil {
		t.Fatal(err)
	}
	if again[0].PinState != "needs_reconfirmation" || again[0].PinIPv4 != "" || again[0].PinIPv6 != "" {
		t.Fatalf("遗留行不得被静默确认，第二次读取得到 %+v", again[0])
	}
}
