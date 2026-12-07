package store

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/v2auth"
)

func realmSeedPolicy(t *testing.T, s *Store, node int64, host string) {
	t.Helper()
	eps, err := s.NodeEndpoints(node)
	if err != nil || len(eps) == 0 {
		t.Fatalf("NodeEndpoints: %v %+v", err, eps)
	}
	if _, err := s.db.Exec(`INSERT OR REPLACE INTO source_realm_policy
		(endpoint_id,host,primary_realm,extra_realms,policy_gen,updated_at) VALUES(?,?,?,'[]',1,?)`,
		eps[0].ID, host, "https://"+host, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
}

func TestRealmP203GetPolicyRejectsRetiredAndArchivedNode(t *testing.T) {
	for _, mode := range []string{"retired", "archived"} {
		t.Run(mode, func(t *testing.T) {
			s := openEndpointStore(t)
			n := seedNode(t, s, "https://node.example.org")
			realmSeedPolicy(t, s, n, "quay.io")
			if _, err := s.GetRealmPolicy(n, "quay.io"); err != nil {
				t.Fatalf("活动节点策略应可读: %v", err)
			}
			switch mode {
			case "retired":
				if _, err := s.db.Exec(`UPDATE sources SET retired=1 WHERE id=?`, n); err != nil {
					t.Fatal(err)
				}
			case "archived":
				if _, err := s.db.Exec(`UPDATE sources SET status='archived' WHERE id=?`, n); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := s.GetRealmPolicy(n, "quay.io"); !errors.Is(err, v2auth.ErrPolicyMissing) {
				t.Fatalf("%s 节点必须返回策略不存在，得到 %v", mode, err)
			}
		})
	}
}

func TestRealmP206ListExcludesRetiredNode(t *testing.T) {
	s := openEndpointStore(t)
	n := seedNode(t, s, "https://node.example.org")
	if _, err := s.db.Exec(`INSERT INTO source_host_caps
		(source_id,host,enabled,last_verdict,effective_status,registry_path_mode,registry_prefix)
		VALUES(?,?,1,'Inconclusive','Unknown','',0)`, n, "quay.io"); err != nil {
		t.Fatal(err)
	}
	realmSeedPolicy(t, s, n, "quay.io")
	before, err := s.ListRealmPolicies("quay.io")
	if err != nil || len(before) != 1 {
		t.Fatalf("活动节点应出现在列表: %v %+v", err, before)
	}
	if _, err := s.db.Exec(`UPDATE sources SET retired=1 WHERE id=?`, n); err != nil {
		t.Fatal(err)
	}
	after, err := s.ListRealmPolicies("quay.io")
	if err != nil || len(after) != 0 {
		t.Fatalf("退役节点必须从集合摘要排除: %v %+v", err, after)
	}
}

// P2-04：SetRepoHost 的 Realm 写入必须走 BEGIN IMMEDIATE 共享连接，
// 不得保留 s.db.Begin() 的普通事务路径。
func TestRealmP204SetRepoHostUsesImmediate(t *testing.T) {
	b, err := os.ReadFile("host.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	a := strings.Index(text, "func (s *Store) SetRepoHost(")
	b2 := strings.Index(text[a:], "// EndpointChangeResult") + a
	if a < 0 || b2 < a {
		t.Fatal("找不到 SetRepoHost 区段")
	}
	section := text[a:b2]
	if !strings.Contains(section, "withSourceLive(id, func(ctx context.Context, conn *sql.Conn)") ||
		!strings.Contains(text, "conn, err := beginImmediate(ctx, s.db)") {
		t.Fatal("SetRepoHost 必须经 BEGIN IMMEDIATE 共享连接")
	}
	if strings.Contains(section, "s.db.Begin()") || strings.Contains(section, "tx.Exec(") {
		t.Fatal("SetRepoHost 不得保留普通 db.Begin() 事务路径")
	}
	s := openEndpointStore(t)
	n := seedNode(t, s, "https://node.example.org")
	if err := s.SetRepoHost(n, "quay.io"); err != nil {
		t.Fatalf("SetRepoHost 应成功: %v", err)
	}
}
