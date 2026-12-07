package store

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func u3BaseURL(t *testing.T, s *Store, nodeID int64) string {
	t.Helper()
	var v string
	if err := s.db.QueryRow(`SELECT base_url FROM sources WHERE id=?`, nodeID).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func u3ActiveCount(t *testing.T, s *Store, nodeID int64) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM source_endpoints WHERE node_id=? AND instr(origin,'#retired-')=0`, nodeID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func u3InsertRealm(t *testing.T, s *Store, endpointID int64, host string) {
	t.Helper()
	_, err := s.db.Exec(`INSERT OR REPLACE INTO source_realm_policy
		(endpoint_id,host,primary_realm,extra_realms,policy_gen,updated_at) VALUES(?,?,?,'[]',1,?)`,
		endpointID, host, "https://auth."+host, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
}

func u3RealmCount(t *testing.T, s *Store, endpointID int64) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM source_realm_policy WHERE endpoint_id=?`, endpointID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func u3NewEndpointID(t *testing.T, s *Store, nodeID int64) int64 {
	t.Helper()
	var id int64
	if err := s.db.QueryRow(`SELECT id FROM source_endpoints WHERE node_id=? AND instr(origin,'#retired-')=0`, nodeID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// EP-P1-03：同址重放（原始字符串无端口）必须幂等，不新建、不 bump gen。
func TestEP_P1_03_ReplaceSameRawAddressIdempotent(t *testing.T) {
	s := openEndpointStore(t)
	n, e1 := seedEndpointNode(t, s, "https://same.example.org")
	origins, err := s.ActiveEndpointOrigins(n)
	if err != nil || len(origins) != 1 {
		t.Fatalf("origins: %v %v", origins, err)
	}
	raw := strings.TrimSuffix(origins[0], ":443")
	beforeBase := u3BaseURL(t, s, n)
	before, err := s.GetEndpoint(e1)
	if err != nil {
		t.Fatal(err)
	}
	res, err := s.ReplaceEndpoint(n, raw)
	if err != nil {
		t.Fatalf("同址重放不得失败: %v", err)
	}
	if res.Changed {
		t.Fatal("同址重放不得标记 Changed")
	}
	if got := u3ActiveCount(t, s, n); got != 1 {
		t.Fatalf("端点数应仍为 1，实际 %d", got)
	}
	after, _ := s.GetEndpoint(e1)
	if after.Gen != before.Gen {
		t.Fatalf("同址重放不得 bump gen: %d -> %d", before.Gen, after.Gen)
	}
	if u3BaseURL(t, s, n) != beforeBase {
		t.Fatal("同址重放不得改写 base_url")
	}
}

// EP-P1-03：多活跃 Endpoint 必须在任何写入前拒绝，不得静默压缩集合。
func TestEP_P1_03_ReplaceRejectsMultipleActiveBeforeAnyWrite(t *testing.T) {
	s := openEndpointStore(t)
	n, _ := seedEndpointNode(t, s, "https://a.example.org")
	if _, err := s.AddEndpoint(n, "https://b.example.org", ""); err != nil {
		t.Fatal(err)
	}
	originsBefore, _ := s.ActiveEndpointOrigins(n)
	baseBefore := u3BaseURL(t, s, n)
	_, err := s.ReplaceEndpoint(n, "https://c.example.org")
	if !errors.Is(err, ErrEndpointReplaceMultiActive) {
		t.Fatalf("多活跃必须硬拒绝，得到 %v", err)
	}
	originsAfter, _ := s.ActiveEndpointOrigins(n)
	if len(originsBefore) != 2 || len(originsAfter) != 2 || originsBefore[0] != originsAfter[0] || originsBefore[1] != originsAfter[1] {
		t.Fatalf("拒绝后地址集合不得变化: %v -> %v", originsBefore, originsAfter)
	}
	if u3BaseURL(t, s, n) != baseBefore {
		t.Fatal("拒绝后 base_url 不得变化")
	}
	var retired int
	if err := s.db.QueryRow(`SELECT count(*) FROM source_endpoints WHERE node_id=? AND instr(origin,'#retired-')>0`, n).Scan(&retired); err != nil || retired != 0 {
		t.Fatalf("拒绝后不得留下墓碑: retired=%d err=%v", retired, err)
	}
}

// EP-P1-04：唯一 preferred 来源的两行 Realm 必须完整复制到新 Endpoint。
func TestEP_P1_04_ReplaceCopiesRealmFromSinglePreferredSource(t *testing.T) {
	s := openEndpointStore(t)
	n, e1 := seedEndpointNode(t, s, "https://old.example.org")
	u3InsertRealm(t, s, e1, "docker.io")
	u3InsertRealm(t, s, e1, "ghcr.io")
	res, err := s.ReplaceEndpoint(n, "https://new.example.org")
	if err != nil || !res.Changed {
		t.Fatalf("replace: %+v err=%v", res, err)
	}
	newID := u3NewEndpointID(t, s, n)
	if got := u3RealmCount(t, s, newID); got != 2 {
		t.Fatalf("新 Endpoint 应继承两行 Realm，实际 %d", got)
	}
	var oldOrigin string
	if err := s.db.QueryRow(`SELECT origin FROM source_endpoints WHERE id=?`, e1).Scan(&oldOrigin); err != nil || !strings.Contains(oldOrigin, "#retired-") {
		t.Fatalf("旧 Endpoint 必须退役，得到 %q err=%v", oldOrigin, err)
	}
}

// EP-P1-04：非 preferred 来源不得猜测 Realm 策略，新 Endpoint 无 Realm 行。
func TestEP_P1_04_ReplaceDoesNotSeedFromNonPreferredSource(t *testing.T) {
	s := openEndpointStore(t)
	n, e1 := seedEndpointNode(t, s, "https://old.example.org")
	if err := s.SetEndpointPreferred(e1, false); err != nil {
		t.Fatal(err)
	}
	u3InsertRealm(t, s, e1, "docker.io")
	if _, err := s.ReplaceEndpoint(n, "https://new.example.org"); err != nil {
		t.Fatal(err)
	}
	if got := u3RealmCount(t, s, u3NewEndpointID(t, s, n)); got != 0 {
		t.Fatalf("非 preferred 来源不得复制 Realm，实际 %d 行", got)
	}
}

// EP-P1-03：FakeIP 字面量必须在事务外被拒绝且无写入。
func TestEP_P1_03_ReplaceRejectsFakeIPLiteral(t *testing.T) {
	for _, raw := range []string{"https://198.18.0.1", "https://[fc00::1]"} {
		t.Run(raw, func(t *testing.T) {
			s := openEndpointStore(t)
			n, _ := seedEndpointNode(t, s, "https://old.example.org")
			before := u3ActiveCount(t, s, n)
			_, err := s.ReplaceEndpoint(n, raw)
			if !errors.Is(err, ErrEndpointInvalid) {
				t.Fatalf("FakeIP 必须拒绝，得到 %v", err)
			}
			if u3ActiveCount(t, s, n) != before {
				t.Fatal("拒绝后不得写入 Endpoint")
			}
		})
	}
}
