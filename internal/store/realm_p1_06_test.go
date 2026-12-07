package store

import (
	"context"
	"strings"
	"testing"
)

// P1-06/EP-P1-05：统一 helper 对“有 caps 行但无默认策略”的未知 Host
// 必须返回 realm_policy_missing，且不得用 BaseURL 或任意值兜底。
func TestRealmP106UnknownHostFailsClosed(t *testing.T) {
	s := openEndpointStore(t)
	n, eid := seedEndpointNode(t, s, "https://mirror.example.org")
	ctx := context.Background()
	if _, err := s.db.Exec(`INSERT OR REPLACE INTO source_host_caps
		(source_id,host,last_verdict,effective_status,registry_path_mode,enabled) VALUES(?,?,'Supported','Supported','native',1)`, n, "no-default.example"); err != nil {
		t.Fatal(err)
	}
	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	defer rollbackConn(ctx, conn)
	var origin string
	if err := conn.QueryRowContext(ctx, `SELECT origin FROM source_endpoints WHERE id=?`, eid).Scan(&origin); err != nil {
		t.Fatal(err)
	}
	_, err = initializeEndpointRealms(ctx, conn, n, []int64{eid}, []string{origin}, 0)
	if err == nil || !strings.Contains(err.Error(), "realm_policy_missing") {
		t.Fatalf("未知 Host 必须 realm_policy_missing，得到 %v", err)
	}
	var rows int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM source_realm_policy
		WHERE endpoint_id=? AND host=?`, eid, "no-default.example").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 0 {
		t.Fatalf("失败时不得落任何 Realm 行，得到 %d", rows)
	}
}
