package store

import (
	"errors"
	"os"
	"strings"
	"testing"
)

// 第二个 Endpoint 失败时，整笔 AddSource 必须回滚，不能留下半建 Node。
func TestAddSourceAdditionalEndpointRollback(t *testing.T) {
	st, _ := newTestStore(t)
	before, err := st.ListSources()
	if err != nil {
		t.Fatal(err)
	}
	base := "http://93.184.216.34:8080"
	_, err = st.AddSource(Source{
		Name: "dual-rollback", BaseURL: base, Status: "pending", Enabled: true,
		CreateInitialEndpoint: true,
		AdditionalEndpoints:   []string{base},
	})
	if !errors.Is(err, ErrEndpointDuplicate) {
		t.Fatalf("重复附加 Endpoint 应返回 ErrEndpointDuplicate，得到 %v", err)
	}
	after, err := st.ListSources()
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Fatalf("失败后不应留下 Node：before=%d after=%d", len(before), len(after))
	}
}

// EP-TX：AddSource 的初始/附加 Endpoint 必须在 Store 边界拒绝 FakeIP 字面量。
func TestAddSourceRejectsFakeIPLiteral(t *testing.T) {
	for _, raw := range []string{"https://198.18.0.4", "https://[fc00::1]", "http://[::ffff:198.18.0.5]"} {
		st, _ := newTestStore(t)
		var before int
		if err := st.db.QueryRow(`SELECT count(*) FROM sources`).Scan(&before); err != nil {
			t.Fatal(err)
		}
		_, err := st.AddSource(Source{
			Name: "fakeip", BaseURL: raw, Status: "pending", Enabled: true,
			CreateInitialEndpoint: true,
		})
		if !errors.Is(err, ErrEndpointInvalid) {
			t.Fatalf("初始 Endpoint %s 应 ErrEndpointInvalid，得到 %v", raw, err)
		}
		var n int
		if err := st.db.QueryRow(`SELECT count(*) FROM sources`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != before {
			t.Fatalf("FakeIP 建源失败后 sources 不应有残留，before=%d after=%d", before, n)
		}
	}
	st, _ := newTestStore(t)
	_, err := st.AddSource(Source{
		Name: "fakeip-additional", BaseURL: "https://mirror.example", Status: "pending", Enabled: true,
		CreateInitialEndpoint: true, AdditionalEndpoints: []string{"https://[fc00::1]"},
	})
	if !errors.Is(err, ErrEndpointInvalid) {
		t.Fatalf("附加 Endpoint FakeIP 应 ErrEndpointInvalid，得到 %v", err)
	}
}

// EP-TX：AddSource 必须使用 BEGIN IMMEDIATE 的同一 *sql.Conn；静态守卫防回退。
func TestAddSourceUsesBeginImmediate(t *testing.T) {
	b, err := os.ReadFile("store.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	start := strings.Index(s, "func (s *Store) AddSource(")
	if start < 0 {
		t.Fatal("AddSource not found")
	}
	end := strings.Index(s[start:], "\nfunc ")
	if end < 0 {
		end = len(s)
	}
	body := s[start : start+end]
	if !strings.Contains(body, "beginImmediate(ctx, s.db)") {
		t.Fatal("AddSource 未使用 beginImmediate")
	}
	if strings.Contains(body, "s.db.Begin()") {
		t.Fatal("AddSource 仍使用普通 db.Begin")
	}
	if !strings.Contains(body, "CheckEndpointAdmission") {
		t.Fatal("AddSource 未调用 CheckEndpointAdmission")
	}
}

// EP-TX：Realm Host 集合必须来自 source_host_caps，且 caps 写入先于 Realm。
func TestAddSourceRealmHostsFromCaps(t *testing.T) {
	st, _ := newTestStore(t)
	id, err := st.AddSource(Source{
		Name: "caps-realm", BaseURL: "https://mirror.example", RepoHost: "quay.io",
		Status: "pending", Enabled: true, CreateInitialEndpoint: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := st.db.Query(`SELECT host FROM source_host_caps WHERE source_id=? ORDER BY host`, id)
	if err != nil {
		t.Fatal(err)
	}
	var capsHosts []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			t.Fatal(err)
		}
		capsHosts = append(capsHosts, h)
	}
	rows.Close()
	if len(capsHosts) == 0 {
		t.Fatal("caps 不应为空")
	}
	for _, h := range capsHosts {
		var n int
		if err := st.db.QueryRow(`SELECT count(*) FROM source_realm_policy p JOIN source_endpoints e ON e.id=p.endpoint_id WHERE e.node_id=? AND p.host=?`, id, h).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			t.Fatalf("caps host %s 缺少 Realm 策略", h)
		}
	}
}
