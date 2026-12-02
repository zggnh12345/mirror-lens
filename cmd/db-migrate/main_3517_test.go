package main

import (
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/zggnh12345/mirror-lens/internal/store/schema"
)

//go:embed canonical_3.5.17.sql
var canonical3517DDL string

// 3.5.14 → 3.5.17 迁移与回滚演练（只在隔离临时库，不触碰生产）。
//
// 3.5.14 fixture 的构造方式：先建 3.5.17 Canonical 空库，再删掉 F08 三张表
// 与其索引，并把 schema_meta 写回 3.5.14 的版本/hash。这样得到的结构
// 必须与已冻结的 3.5.14 指纹逐字节一致——否则测试自己就先失败。
const (
	fingerprint3514 = "7e5d71a711609eeb3d5e0cc883f1b5163268ff84e904a79370a2af93e0c1e28c"
)

func build3514Fixture(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatalf("打开: %v", err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(canonical3517DDL); err != nil {
		db.Close()
		t.Fatalf("建空库: %v", err)
	}
	// 3.5.27 Stage A 新增列/表必须从 fixture 中剥除，
	// 才能得到与冻结的 3.5.14 指纹一致的结构。
	stmts := []string{
		`DROP INDEX idx_trusted_mapping_audit_host`,
		`DROP INDEX idx_trusted_source_mappings_lookup`,
		`DROP TABLE trusted_mapping_audit`,
		`DROP TABLE trusted_mapping_generation`,
		`DROP TABLE trusted_source_mappings`,
		// 3.5.17 的跨 Registry 副本三表同样是本轮新增，3.5.14 结构里没有。
		`DROP INDEX idx_trusted_replica_audit_authority`,
		`DROP INDEX idx_trusted_registry_replicas_lookup`,
		`DROP TABLE trusted_replica_audit`,
		`DROP TABLE trusted_replica_generation`,
		`DROP TABLE trusted_registry_replicas`,
		`INSERT OR REPLACE INTO schema_meta(id, schema_version, schema_hash, baseline_version, applied_at)
			VALUES(1, '3.5.14', ?, 'test-3.5.14', 1700000000)`,
	}
	for i, q := range stmts {
		var err error
		if i == len(stmts)-1 {
			_, err = db.Exec(q, fingerprint3514)
		} else {
			_, err = db.Exec(q)
		}
		if err != nil {
			db.Close()
			t.Fatalf("构造 3.5.14 fixture: %v（%s）", err, q)
		}
	}
	// 造一点业务数据，验证迁移后逐表保留。
	if _, err := db.Exec(`INSERT INTO sources(id, base_url, name, created_at) VALUES(1,'https://mirror.example.org','m',1)`); err != nil {
		db.Close()
		t.Fatalf("写源: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO source_host_caps
		(source_id, host, enabled, last_verdict, effective_status, registry_path_mode, registry_prefix, diagnostics)
		VALUES(1,'quay.io',1,'Supported','Supported','native',0,'')`); err != nil {
		db.Close()
		t.Fatalf("写能力行: %v", err)
	}
	h, err := schema.Hash(db)
	if err != nil {
		db.Close()
		t.Fatalf("算指纹: %v", err)
	}
	if h != fingerprint3514 {
		db.Close()
		t.Fatalf("fixture 结构不是 3.5.14：实际=%s 期望=%s", h, fingerprint3514)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestMigrate3514To3517AndRollback(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src-3.5.14.db")
	build3514Fixture(t, src)

	before, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	beforeSHA := sha256.Sum256(before)
	refPath := snapshotDB(t, src)

	if err := runMigrate([]string{"--db", src, "--baseline", "3.5.14"}); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}

	// 同库原地迁移会改写目标文件；迁移前快照的字节必须保持不变，
	// 这就是失败/回滚时继续使用旧库的依据。
	after, err := os.ReadFile(refPath)
	if err != nil {
		t.Fatal(err)
	}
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
	if meta.SchemaVersion != schema.Version {
		t.Fatalf("目标版本应为 %s，实得 %s", schema.Version, meta.SchemaVersion)
	}
	// 业务数据保留。
	var n int
	if err := dst.QueryRow(`SELECT count(*) FROM sources WHERE id=1`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("sources 未保留: n=%d err=%v", n, err)
	}
	if err := dst.QueryRow(`SELECT count(*) FROM source_host_caps WHERE host='quay.io'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("source_host_caps 未保留: n=%d err=%v", n, err)
	}
	// F08：Generation 按已配置 Host 建行；映射与审计为空（显式关系不能推断）。
	if err := dst.QueryRow(`SELECT generation FROM trusted_mapping_generation WHERE registry_host='quay.io'`).Scan(&n); err != nil {
		t.Fatalf("缺 Generation 行: %v", err)
	}
	if n < 1 {
		t.Fatalf("Generation 应 >=1，实得 %d", n)
	}
	if err := dst.QueryRow(`SELECT count(*) FROM trusted_source_mappings`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("映射迁移后应为空: n=%d err=%v", n, err)
	}
	if err := dst.QueryRow(`SELECT count(*) FROM trusted_mapping_audit`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("审计迁移后应为空: n=%d err=%v", n, err)
	}
	// 3.5.17 副本三张表：即使源库有 host caps，也不得推断出任何仓库→仓库映射。
	for _, q := range []string{
		`SELECT count(*) FROM trusted_registry_replicas`,
		`SELECT count(*) FROM trusted_replica_generation`,
		`SELECT count(*) FROM trusted_replica_audit`,
	} {
		if err := dst.QueryRow(q).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s 迁移后必须为空（不做事后推断）: n=%d err=%v", q, n, err)
		}
	}

	// 回滚演练：迁移前快照仍是 3.5.14 结构，新二进制对它会 fail closed
	// （版本不匹配），但数据可读、结构指纹未变——这就是「继续用旧库」的回滚路径。
	old, err := sql.Open("sqlite", refPath)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	h, err := schema.Hash(old)
	if err != nil {
		t.Fatal(err)
	}
	if h != fingerprint3514 {
		t.Fatalf("回滚后结构指纹变化: %s", h)
	}
	if _, err := schema.Verify(old); err == nil {
		t.Fatal("新二进制不应接受 3.5.14 库，必须 fail closed")
	}
	if err := old.QueryRow(`SELECT count(*) FROM sources`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("旧库数据不可读: n=%d err=%v", n, err)
	}
}

// TestMigratePreservesSequenceHighWater 验证 D2-08 §10.3 / AD-21 的序列高水位
// 等式 seq_new = max(seq_old, max(id)_new)：最大 ID 行迁移前被删除时，序列
// 不得回退，否则重建会重用旧 ID（ABA 窗口）。
func TestMigratePreservesSequenceHighWater(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src-seq.db")
	build3514Fixture(t, src)

	// 制造高水位：写入 id=2..5 后删除最大 id=5 → max(id)=4 而 sqlite_sequence=5。
	db, err := sql.Open("sqlite", src+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	for id := 2; id <= 5; id++ {
		if _, err := db.Exec(`INSERT INTO sources(id, base_url, name, created_at) VALUES(?,?,?,?)`,
			id, fmt.Sprintf("https://s%d.example.org", id), fmt.Sprintf("s%d", id), 1); err != nil {
			db.Close()
			t.Fatalf("写源 %d: %v", id, err)
		}
	}
	if _, err := db.Exec(`DELETE FROM sources WHERE id=5`); err != nil {
		db.Close()
		t.Fatal(err)
	}
	var mx sql.NullInt64
	var seqOld int64
	if err := db.QueryRow(`SELECT max(id) FROM sources`).Scan(&mx); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT seq FROM sqlite_sequence WHERE name='sources'`).Scan(&seqOld); err != nil {
		db.Close()
		t.Fatalf("读旧序列: %v", err)
	}
	if !mx.Valid || mx.Int64 != 4 || seqOld != 5 {
		db.Close()
		t.Fatalf("前置不满足: max(id)=%v seq=%d（期望 4/5）", mx, seqOld)
	}
	db.Close()

	out := src
	if err := runMigrate([]string{"--db", src, "--baseline", "3.5.14"}); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	dst, err := sql.Open("sqlite", out)
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	dst.SetMaxOpenConns(1)
	var seqNew int64
	if err := dst.QueryRow(`SELECT seq FROM sqlite_sequence WHERE name='sources'`).Scan(&seqNew); err != nil {
		t.Fatalf("读新序列: %v", err)
	}
	if seqNew < 5 {
		t.Fatalf("序列回退：新 seq=%d < 旧高水位 5（删除重建会重用 ID，ABA）", seqNew)
	}
	// 新插入的 ID 必须严格大于旧高水位，证明旧身份不被复用。
	res, err := dst.Exec(`INSERT INTO sources(base_url,name,created_at) VALUES('https://new.example.org','new',1)`)
	if err != nil {
		t.Fatalf("插入新源: %v", err)
	}
	nid, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if nid <= 5 {
		t.Fatalf("新 source id=%d 复用了旧 ID（ABA）", nid)
	}
}
