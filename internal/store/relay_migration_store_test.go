package store

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// BackfillRelayPinHost 只补 legacy 空 pin_host；重复调用或行已被迁移/非 confirmed 时 no-op。
func TestBackfillRelayPinHostConditionalNoop(t *testing.T) {
	st := migrationTestStore(t)
	id := migrationTestSource(t, st, "https://relay.example")
	if _, err := st.DB().Exec(`UPDATE sources SET pin_host='', pin_state='confirmed', pin_ipv4='1.1.1.1' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	ok, err := st.BackfillRelayPinHost(id, "relay.example:443")
	if err != nil || !ok {
		t.Fatalf("首次回填应成功: ok=%v err=%v", ok, err)
	}
	// 已不是 legacy 空行：不得再改（并发/重复都安全 no-op）。
	ok, err = st.BackfillRelayPinHost(id, "other.example:443")
	if err != nil || ok {
		t.Fatalf("重复回填必须 no-op: ok=%v err=%v", ok, err)
	}
	host, _, _ := migrationReadHostState(t, st, id)
	if host != "relay.example:443" {
		t.Fatalf("pin_host 被覆盖为 %q", host)
	}
}

// MigrateLegacyRelayPin 同样受 legacy 条件约束；状态或 host 变化后 no-op。
func TestMigrateLegacyRelayPinConditionalNoop(t *testing.T) {
	st := migrationTestStore(t)
	id := migrationTestSource(t, st, "https://relay.example")
	if _, err := st.DB().Exec(`UPDATE sources SET pin_host='', pin_state='confirmed', pin_ipv4='1.1.1.1' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	ok, err := st.MigrateLegacyRelayPin(id, "relay.example:443", "pending", "8.8.8.8", "", 0)
	if err != nil || !ok {
		t.Fatalf("首次迁移应成功: ok=%v err=%v", ok, err)
	}
	// 再调用必须 no-op，不覆盖首次结果。
	ok, err = st.MigrateLegacyRelayPin(id, "relay.example:443", "unresolved", "", "", 123)
	if err != nil || ok {
		t.Fatalf("重复迁移必须 no-op: ok=%v err=%v", ok, err)
	}
	host, state, v4 := migrationReadHostState(t, st, id)
	if host != "relay.example:443" || state != "pending" || v4 != "8.8.8.8" {
		t.Fatalf("首次迁移结果被覆盖: host=%q state=%q v4=%q", host, state, v4)
	}
	// 非 confirmed 的 legacy 空行也不得迁移。
	id2 := migrationTestSource(t, st, "https://relay2.example")
	if _, err := st.DB().Exec(`UPDATE sources SET pin_host='', pin_state='pending' WHERE id=?`, id2); err != nil {
		t.Fatal(err)
	}
	if ok, err := st.MigrateLegacyRelayPin(id2, "x.example", "pending", "8.8.8.8", "", 0); err != nil || ok {
		t.Fatalf("非 confirmed 行必须 no-op: ok=%v err=%v", ok, err)
	}
}

func migrationTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(t.TempDir() + "/m.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func migrationTestSource(t *testing.T, st *Store, baseURL string) int64 {
	t.Helper()
	id, err := st.AddSource(Source{Name: "relay", BaseURL: baseURL, Origin: "manual", Enabled: true, Status: "usable"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetSourceTrusted(id, true); err != nil {
		t.Fatal(err)
	}
	return id
}

func migrationReadHostState(t *testing.T, st *Store, id int64) (host, state, v4 string) {
	t.Helper()
	if err := st.DB().QueryRow(`SELECT pin_host, pin_state, pin_ipv4 FROM sources WHERE id=?`, id).Scan(&host, &state, &v4); err != nil {
		t.Fatal(err)
	}
	return
}

// 并发回填/迁移同一 legacy 行：SQL 条件更新保证只有第一个成功，其它 no-op 且不覆盖结果。
func TestRelayPinMigrationConcurrentSingleWinner(t *testing.T) {
	st := migrationTestStore(t)
	st.db.SetMaxOpenConns(1)
	id := migrationTestSource(t, st, "https://race.example")
	if _, err := st.DB().Exec(`UPDATE sources SET pin_host='', pin_state='confirmed', pin_ipv4='1.1.1.1' WHERE id=?`, id); err != nil {
		t.Fatal(err)
	}
	const n = 8
	var wg sync.WaitGroup
	var wins int64
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			var ok bool
			var err error
			if i%2 == 0 {
				ok, err = st.BackfillRelayPinHost(id, fmt.Sprintf("host%d.example:443", i))
			} else {
				ok, err = st.MigrateLegacyRelayPin(id, fmt.Sprintf("host%d.example:443", i), "pending", fmt.Sprintf("8.8.8.%d", i+1), "", 0)
			}
			if err != nil {
				errs <- err
				return
			}
			if ok {
				atomic.AddInt64(&wins, 1)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("并发迁移不应报错: %v", err)
	}
	if wins != 1 {
		t.Fatalf("并发迁移必须恰好一个成功，实际 wins=%d", wins)
	}
	host, state, v4 := migrationReadHostState(t, st, id)
	if !strings.HasPrefix(host, "host") || state == "" || (state == "confirmed" && v4 != "1.1.1.1") || (state == "pending" && !strings.HasPrefix(v4, "8.8.8.")) {
		t.Fatalf("并发结果不一致: host=%q state=%q v4=%q", host, state, v4)
	}
}
