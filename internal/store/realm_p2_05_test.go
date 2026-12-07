package store

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// P2-05：退役谓词必须在 Store 内唯一；非端点定义文件不得散写 instr(...)。
func TestRealmP205TombstonePredicateSingleSource(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") || f == "endpoints.go" {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "instr(") && strings.Contains(string(b), "#retired-") {
			t.Fatalf("%s 仍内联退役谓词，应复用 endpointActiveSQL", f)
		}
	}
	if _, err := os.Stat("merge.go"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile("merge.go")
	if !strings.Contains(string(b), "activeEndpointCountConn") {
		t.Fatal("mergeCopyEndpoints 必须使用统一活动计数 helper")
	}
}

func TestRealmP205ActiveCountConnIgnoresTombstone(t *testing.T) {
	s := openEndpointStore(t)
	n, e1 := seedEndpointNode(t, s, "https://count.example.org")
	e2, err := s.AddEndpoint(n, "https://count2.example.org", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RetireEndpoint(e2); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetEndpoint(e1); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	defer conn.ExecContext(ctx, "ROLLBACK")
	got, err := activeEndpointCountConn(ctx, conn, n)
	if err != nil || got != 1 {
		t.Fatalf("活动端点数应为 1，得到 %d err=%v", got, err)
	}
}

// P2-05：合并配额只看活动端点，墓碑不占 16 个名额。
func TestRealmP205MergeQuotaIgnoresTombstone(t *testing.T) {
	s := openEndpointStore(t)
	keep := seedNode(t, s, "https://keep.example.org")
	merge := seedNode(t, s, "https://merge.example.org")
	for i := 0; i < MaxEndpointsPerNode; i++ {
		id, err := s.AddEndpoint(keep, fmt.Sprintf("https://old%d.example.org", i), "")
		if err != nil {
			t.Fatalf("add retired %d: %v", i, err)
		}
		if err := s.RetireEndpoint(id); err != nil {
			t.Fatalf("retire %d: %v", i, err)
		}
	}
	ctx := context.Background()
	conn, err := beginImmediate(ctx, s.db)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	defer conn.ExecContext(ctx, "ROLLBACK")
	if err := mergeCopyEndpoints(ctx, conn, keep, merge); err != nil {
		t.Fatalf("墓碑不应占用合并配额: %v", err)
	}
	got, err := activeEndpointCountConn(ctx, conn, keep)
	if err != nil || got != 2 {
		t.Fatalf("合并后活动端点数应为 2（原 1 + 复制 1），得到 %d err=%v", got, err)
	}
}
