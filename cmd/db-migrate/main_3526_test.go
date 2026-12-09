package main

import (
	"crypto/sha256"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store/schema"
)

// 3.5.26 与 3.5.17 Canonical 同构（canonicalSameInputBaselines 中的
// bfc7f2f9...），sources 已无 docker_cap/ghcr_cap 旧列。迁移必须走
// 「Canonical 直复制」而不是旧版 V1 映射；validate() 与 host-caps 阶段
// 都必须识别 3.5.26，否则会报「缺少 docker_cap」或撞主键。
// 本测试覆盖真实 3.5.26→3.5.27 升级链（G8 P1-1 / §12.1）。
func build3526Fixture(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatalf("打开: %v", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(canonical3517DDL); err != nil {
		t.Fatalf("建 3.5.17 Canonical 空库: %v", err)
	}
	// 结构指纹必须等于冻结的 3.5.26 输入基线，否则测试自身先失败。
	h, err := schema.Hash(db)
	if err != nil {
		t.Fatalf("算指纹: %v", err)
	}
	if h != canonicalSameInputBaselines["3.5.26"] {
		t.Fatalf("fixture 结构不是 3.5.26 基线：实际=%s 期望=%s", h, canonicalSameInputBaselines["3.5.26"])
	}
	if _, err := db.Exec(`INSERT OR REPLACE INTO schema_meta(id, schema_version, schema_hash, baseline_version, applied_at)
		VALUES(1, '3.5.26', ?, 'test-3.5.26', 1700000000)`, h); err != nil {
		t.Fatalf("写 schema_meta: %v", err)
	}
	// 造带显式端口、http、不同 scheme 的多个 Node，覆盖 backfill 归一化。
	srcs := []struct {
		id        int
		url, name string
		enabled   int
	}{
		{1, "https://registry-1.docker.io", "dockerhub", 1},
		{2, "https://ghcr.io:8443", "ghcr-port", 1},
		{3, "http://mirror.example.org", "plain", 0},
		{4, "https://quay.io", "quay", 1},
	}
	for _, s := range srcs {
		if _, err := db.Exec(`INSERT INTO sources(id,base_url,name,enabled,status,created_at)
			VALUES(?,?,?,?,?,?)`, s.id, s.url, s.name, s.enabled, "Supported", 1700000000+s.id); err != nil {
			t.Fatalf("写源 %d: %v", s.id, err)
		}
		for j := 0; j < 2; j++ {
			if _, err := db.Exec(`INSERT INTO checks(source_id,kind,ts,tier,ok,latency_ms,digest,tls_ok,cert_days,http_code)
				VALUES(?,?,?,?,?,?,?,?,?,?)`, s.id, "probe", 1700000000+s.id*10+j, 1, 1, 42,
				fmt.Sprintf("sha256:abc%d", s.id), 1, 90, 200+j); err != nil {
				t.Fatalf("写 check: %v", err)
			}
		}
	}
	for _, s := range srcs {
		if _, err := db.Exec(`INSERT INTO source_health_scope(source_id,family,scope,gen,fails,ok_at,last_at)
			VALUES(?,?,?,?,?,?,?)`, s.id, "ipv4", "", 1, s.id-1, 1700000000, 1700000000); err != nil {
			t.Fatalf("写 scope: %v", err)
		}
	}
	if _, err := db.Exec(`INSERT INTO source_host_caps
		(source_id,host,enabled,last_verdict,effective_status,registry_path_mode,registry_prefix,diagnostics)
		VALUES(1,'registry-1.docker.io',1,'Supported','Supported','native',0,'')`); err != nil {
		t.Fatalf("写能力行: %v", err)
	}
}

func TestMigrate3526To3527EndToEnd(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src-3.5.26.db")
	build3526Fixture(t, src)

	before, _ := os.ReadFile(src)
	beforeSHA := sha256.Sum256(before)

	refPath := snapshotDB(t, src)

	// 这是修复前会失败的两个点：validate() 要求 docker_cap、host-caps 阶段
	// 再查 docker_cap。修复后必须整链成功。
	if err := runMigrate([]string{"--db", src, "--baseline", "3.5.26"}); err != nil {
		t.Fatalf("3.5.26→3.5.27 迁移失败: %v", err)
	}

	// 迁移前快照（回滚路径）字节不变；同库原地迁移只改写目标库本身。
	after, _ := os.ReadFile(refPath)
	if beforeSHA != sha256.Sum256(after) {
		t.Fatal("迁移前快照被修改")
	}

	dst, err := sql.Open("sqlite", src)
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	dst.SetMaxOpenConns(1)
	meta, err := schema.Verify(dst)
	if err != nil {
		t.Fatalf("目标库未通过 Canonical 校验: %v", err)
	}
	if meta.SchemaVersion != "3.5.27" || meta.BaselineVersion != "3.5.26" {
		t.Fatalf("版本/基线错误: %+v", meta)
	}

	var n int
	// sources 逐行保真 + 派生列。
	if err := dst.QueryRow(`SELECT count(*) FROM sources`).Scan(&n); err != nil || n != 4 {
		t.Fatalf("sources 行数: n=%d err=%v", n, err)
	}
	if err := dst.QueryRow(`SELECT count(*) FROM sources WHERE generation<>1 OR retired<>0 OR merged_into<>0`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("sources 派生列异常: n=%d err=%v", n, err)
	}
	// §3.9 镜像不变式：迁移后 sources.base_url 与 Endpoint origin 逐行同形。
	// 旧库的 https://registry-1.docker.io 必须升级为 https://registry-1.docker.io:443。
	var u string
	if err := dst.QueryRow(`SELECT base_url FROM sources WHERE id=1`).Scan(&u); err != nil || u != "https://registry-1.docker.io:443" {
		t.Fatalf("base_url 未规范化: %q err=%v", u, err)
	}
	if err := dst.QueryRow(`SELECT count(*) FROM sources s JOIN source_endpoints e ON e.node_id=s.id WHERE s.base_url<>e.origin`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("base_url 与 Endpoint origin 仍分叉: n=%d err=%v", n, err)
	}
	// checks / scope 行数保真，endpoint_id 回填为对应 Node 的 Endpoint。
	if err := dst.QueryRow(`SELECT count(*) FROM checks`).Scan(&n); err != nil || n != 8 {
		t.Fatalf("checks 行数: n=%d err=%v", n, err)
	}
	if err := dst.QueryRow(`SELECT count(*) FROM checks WHERE endpoint_id=0`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("checks.endpoint_id 未回填: n=%d err=%v", n, err)
	}
	if err := dst.QueryRow(`SELECT count(*) FROM source_health_scope`).Scan(&n); err != nil || n != 4 {
		t.Fatalf("scope 行数: n=%d err=%v", n, err)
	}
	var gen int
	if err := dst.QueryRow(`SELECT gen FROM source_health_scope WHERE source_id=2`).Scan(&gen); err != nil || gen != 1 {
		t.Fatalf("scope.gen 应保真: %d err=%v", gen, err)
	}
	// source_host_caps 权威数据不得被回填污染。
	if err := dst.QueryRow(`SELECT count(*) FROM source_host_caps`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("source_host_caps 被回填污染: n=%d err=%v", n, err)
	}
	// Endpoint：每 Node 一条，显式端口 8443 保留，gen=1，enabled=1。
	if err := dst.QueryRow(`SELECT count(*) FROM source_endpoints`).Scan(&n); err != nil || n != 4 {
		t.Fatalf("source_endpoints 行数: n=%d err=%v", n, err)
	}
	if err := dst.QueryRow(`SELECT effective_port FROM source_endpoints WHERE node_id=2`).Scan(&gen); err != nil || gen != 8443 {
		t.Fatalf("显式端口应保留: %d err=%v", gen, err)
	}
	if err := dst.QueryRow(`SELECT count(*) FROM source_endpoints WHERE gen<>1 OR enabled<>1`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("endpoint 派生列异常: n=%d err=%v", n, err)
	}
	// 序列高水位保留。
	if err := dst.QueryRow(`SELECT seq FROM sqlite_sequence WHERE name='sources'`).Scan(&gen); err != nil || gen < 4 {
		t.Fatalf("序列高水位回退: %d err=%v", gen, err)
	}
}
