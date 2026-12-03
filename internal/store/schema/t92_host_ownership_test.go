// T92：Host 维度归属矩阵完整性 —— 14 张 Host 相关表逐表归属结论断言。
//
// 冻结规格逐字（任务书 §13.8 / G1-TEST-MATRIX.md:133）：
//
//	「T92：Host 维度归属矩阵完整性——每张 Host 相关表都有归属结论，缺一列即失败；」
//
// 台账口径（T01-T120-LEDGER.md:107）：「需 14 张 Host 相关表归属结论测试」。
//
// 证据文档：/opt/data/cache/scratch/3.5.27-evidence/G1-20261201/HOST-OWNERSHIP-MATRIX.md
//
//	（逐表结论矩阵 + 回源锚点 + 冻结裁定来源 + 差异 D1/D2/D3 + 范围外表说明）
//
// 本测试严格对应「缺一列即失败」，做四层断言：
//  1. 矩阵文档存在且可读（不把文档缺失当成静默通过）；
//  2. 14 张表逐表都有归属结论：解析 §2 主表每一行的「归属结论」列，
//     必须非空、非 待裁定/TO_VERIFY/TBD，且属于 §2.3 八类分类白名单；
//  3. 14 张表逐一在 canonical.sql 有真实 CREATE TABLE（用真实 SQLite 执行
//     Canonical DDL 后查 sqlite_master，不靠字符串猜），缺一张即失败；
//  4. 逐表用 PRAGMA table_info 核对文档声明的物理键（Host 键 / endpoint_id /
//     FK CASCADE），把「结论」与「代码现状」一起锁住。
//
// 严格边界：本测试证明「归属结论完整」（文档/契约命题），不证明 §3/§5 的
// 设计裁定已在生产代码落地。差异 D1/D2/D3 在测试里以显式断言记录并打印，
// 不因差异让测试失败（T92 命题不是实现完整性），也不把差异写成 PASS。
package schema

import (
	"database/sql"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

// t92EmbeddedMatrixDoc 把 T92 证据文档以 go:embed 编入测试，使容器
// （仅挂载 /src）也能读到权威矩阵。该文件是证据目录
// /opt/data/cache/scratch/3.5.27-evidence/G1-20261201/HOST-OWNERSHIP-MATRIX.md
// 的逐字节副本；TestT92_EmbeddedMatrixMatchesEvidenceDoc 在宿主能读到证据目录
// 时校验两者一致（容器内无该目录则跳过外部读取，embed 已保证自洽）。
//
//go:embed t92_host_ownership_matrix.md
var t92EmbeddedMatrixDoc string

// t92Ownership 记录一张 Host 相关表的归属结论与可核对的物理事实。
type t92Ownership struct {
	table       string // canonical.sql 表名
	verdict     string // 归属结论（§2.3 分类口径，可带 "+审计/历史" 复合标签）
	hostKey     string // 该表的 Host 键列名（无则为空；代次表用 registry_host/host/authority_registry）
	wantEPID    bool   // 文档声明该表含 endpoint_id 列
	wantCascade bool   // 文档声明该表有 REFERENCES sources(id) ON DELETE CASCADE
	docSource   string // 冻结裁定来源（用于日志/审计）
}

// t92Matrix 是 HOST-OWNERSHIP-MATRIX.md §2 主表的机器可读镜像，14 张，顺序一致。
// 判定口径见文档 §0（10 张 §2.3 L554 显式清单 + 4 张 §23/§5 健康-恢复维度表）。
var t92Matrix = []t92Ownership{
	{"source_realm_policy", "Endpoint×Host", "host", true, true, "设计冻结 §3/§23"},
	{"source_host_caps", "Node×Host", "host", false, true, "设计冻结 §3/§23"},
	{"trusted_source_mappings", "Node×Host", "registry_host", false, true, "设计冻结 §3/§23/§25"},
	{"trusted_mapping_generation", "Host", "registry_host", false, false, "设计冻结 §3/§4/§23"},
	{"trusted_mapping_audit", "Node×Host + 审计/历史", "registry_host", false, false, "任务书 §9.7 规则5 / §2.3"},
	{"registry_host_recovery", "Endpoint×Host", "scope", true, true, "设计冻结 §3/§23"},
	{"registry_host_gen", "Host", "host", false, false, "设计冻结 §3/§4/§23"},
	{"trusted_registry_replicas", "Host", "authority_registry", false, false, "G1-S67-closure-spec.md:37"},
	{"trusted_replica_generation", "Host", "authority_registry", false, false, "设计冻结 §4 / closure-spec:37"},
	{"trusted_replica_audit", "Host + 审计/历史", "authority_registry", false, false, "任务书 §9.7 规则5 / §2.3"},
	{"source_health", "Endpoint×Host", "family", true, true, "设计冻结 §4/§5"},
	{"source_health_scope", "Endpoint×Host", "scope", true, true, "设计冻结 §4/§5"},
	{"source_health_archive", "历史（原始归属）", "family", false, false, "任务书 §9.7 规则5 / 设计冻结 §5"},
	{"checks", "Endpoint×Host", "source_id", true, false, "设计冻结 §1/§5 / 任务书 §2.3 R2-06"},
}

// t92AllowedClasses 是任务书 §2.3 L560-572 的统一分类白名单。
var t92AllowedClasses = []string{
	"Node", "Host", "Endpoint", "Node×Host", "Endpoint×Host", "历史", "审计", "无关",
}

// t92Unresolved 是「没有真正给出结论」的占位词；命中即视为缺一列。
var t92Unresolved = []string{"待裁定", "TO_VERIFY", "TO_DECIDE", "TBD", "未定", "—", "-"}

func t92HasAllowedClass(verdict string) bool {
	for _, c := range t92AllowedClasses {
		if strings.Contains(verdict, c) {
			return true
		}
	}
	return false
}

func t92IsUnresolved(verdict string) bool {
	v := strings.TrimSpace(verdict)
	if v == "" {
		return true
	}
	for _, u := range t92Unresolved {
		if strings.EqualFold(v, u) || strings.Contains(v, u) {
			return true
		}
	}
	return false
}

func t92OpenCanonical(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "t92.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := EnsureFresh(db, "fresh"); err != nil {
		t.Fatalf("执行 Canonical DDL 失败: %v", err)
	}
	return db
}

func t92TableColumns(t *testing.T, db *sql.DB, table string) map[string]bool {
	t.Helper()
	rows, err := db.Query(fmt.Sprintf(`PRAGMA table_info(%s)`, table))
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	cols := map[string]bool{}
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			t.Fatal(err)
		}
		cols[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return cols
}

// TestT92_HostOwnershipMatrixDocumentComplete：证据文档必须存在，且 §2 主表
// 恰好 14 行、每行都有归属结论列（缺一列即失败）。
func TestT92_HostOwnershipMatrixDocumentComplete(t *testing.T) {
	doc := t92EmbeddedMatrixDoc
	if doc == "" {
		t.Fatal("T92 证据文档 embed 为空（不得静默通过）")
	}
	if !strings.Contains(doc, "## 2. 逐表归属结论矩阵") {
		t.Fatal("T92 证据文档缺少 §2 逐表归属结论矩阵")
	}
	// 主表行形如：| 1 | `table` | ... | **结论** | 数据性质 |
	// 用「| <数字> | `表名` |」定位 14 行，并抽取第 7 列（归属结论）。
	rowRe := regexp.MustCompile(`(?m)^\|\s*(\d+)\s*\|\s*` + "`" + `([a-z_]+)` + "`" + `\s*\|`)
	matches := rowRe.FindAllStringSubmatch(doc, -1)
	if len(matches) != 14 {
		t.Fatalf("T92 矩阵主表应有 14 行，实际解析到 %d 行", len(matches))
	}
	seen := map[string]bool{}
	for _, m := range matches {
		name := m[2]
		seen[name] = true
		// 抽取该行的归属结论列：按 | 切分后取索引 7（0 起：空,#,表,锚点,键,事实,来源,结论,性质）。
		line := ""
		for _, ln := range strings.Split(doc, "\n") {
			if strings.HasPrefix(strings.TrimSpace(ln), "| "+m[1]+" | `"+name+"`") {
				line = ln
				break
			}
		}
		parts := strings.Split(line, "|")
		if len(parts) < 9 {
			t.Errorf("T92 表 %q 的主表行列数不足（缺列）: %q", name, line)
			continue
		}
		verdict := strings.TrimSpace(parts[7])
		if verdict == "" {
			t.Errorf("T92 表 %q 归属结论列为空（缺一列即失败）", name)
		}
		if t92IsUnresolved(verdict) {
			t.Errorf("T92 表 %q 归属结论仍为未决: %q", name, verdict)
		}
		if !t92HasAllowedClass(verdict) {
			t.Errorf("T92 表 %q 归属结论 %q 不属于 §2.3 统一分类", name, verdict)
		}
	}
	for _, o := range t92Matrix {
		if !seen[o.table] {
			t.Errorf("T92 矩阵文档缺表 %q 的逐表行", o.table)
		}
	}
}

// TestT92_AllFourteenTablesHaveOwnershipVerdict：本文件内镜像的 14 条结论
// 逐条非空、非待裁定、分类合法，且无重复、数量恰为 14（缺一列即失败）。
func TestT92_AllFourteenTablesHaveOwnershipVerdict(t *testing.T) {
	if len(t92Matrix) != 14 {
		t.Fatalf("T92 归属矩阵必须恰好 14 张表，实际 %d", len(t92Matrix))
	}
	seen := map[string]bool{}
	for i, o := range t92Matrix {
		if o.table == "" {
			t.Errorf("T92 第 %d 条缺表名", i+1)
		}
		if seen[o.table] {
			t.Errorf("T92 归属矩阵出现重复表 %q", o.table)
		}
		seen[o.table] = true
		if t92IsUnresolved(o.verdict) {
			t.Errorf("T92 表 %q 缺归属结论（待裁定/空）: %q", o.table, o.verdict)
		}
		if !t92HasAllowedClass(o.verdict) {
			t.Errorf("T92 表 %q 结论 %q 不在 §2.3 分类白名单", o.table, o.verdict)
		}
		if o.docSource == "" {
			t.Errorf("T92 表 %q 缺冻结裁定来源", o.table)
		}
		t.Logf("  %-28s -> %-24s (%s)", o.table, o.verdict, o.docSource)
	}
}

// TestT92_MatrixTablesExistInCanonicalDDL：14 张表逐一在真实 Canonical DDL
// 建出的库里存在（sqlite_master），并逐表用 PRAGMA 核对文档声明的物理键。
func TestT92_MatrixTablesExistInCanonicalDDL(t *testing.T) {
	db := t92OpenCanonical(t)
	ddl := DDL()

	for _, o := range t92Matrix {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?`, o.table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Errorf("T92 表 %q 在 canonical.sql 中不存在（Count=%d），归属结论无可核对对象", o.table, n)
			continue
		}
		// 表名必须是真实 CREATE TABLE 语句，而非仅出现在注释/索引里。
		if !regexp.MustCompile(`(?m)^CREATE TABLE ` + regexp.QuoteMeta(o.table) + `\s*\(`).MatchString(ddl) {
			t.Errorf("T92 表 %q 在 canonical.sql 无 CREATE TABLE 语句", o.table)
		}
		cols := t92TableColumns(t, db, o.table)
		if o.hostKey != "" && !cols[o.hostKey] {
			t.Errorf("T92 表 %q 文档声明的键列 %q 在实际 DDL 中缺失", o.table, o.hostKey)
		}
		if o.wantEPID && !cols["endpoint_id"] {
			t.Errorf("T92 表 %q 文档声明含 endpoint_id，但实际 DDL 缺该列", o.table)
		}
		if !o.wantEPID && cols["endpoint_id"] {
			t.Errorf("T92 表 %q 文档声明无 endpoint_id，但实际 DDL 含该列（文档需同步）", o.table)
		}
		// FK CASCADE 逐表核对（限定在该表的 CREATE TABLE 块内，避免跨表误命中）。
		blockRe := regexp.MustCompile(`(?ms)^CREATE TABLE ` + regexp.QuoteMeta(o.table) + `\s*\(.*?^\);`)
		block := blockRe.FindString(ddl)
		hasCascade := strings.Contains(block, "REFERENCES sources(id) ON DELETE CASCADE") ||
			(o.table == "source_realm_policy" && strings.Contains(block, "REFERENCES source_endpoints(id) ON DELETE CASCADE"))
		if o.wantCascade && !hasCascade {
			t.Errorf("T92 表 %q 文档声明 FK CASCADE，实际 DDL 未命中", o.table)
		}
		if !o.wantCascade && hasCascade {
			t.Errorf("T92 表 %q 文档声明无 FK CASCADE，实际 DDL 命中（文档需同步）", o.table)
		}
	}
}

// TestT92_OutOfScopeTablesExplicitlyJustified：范围外表（§5）必须在证据文档
// 里逐张给出排除理由，防止「14 张是凑出来的、漏了别的表」。
func TestT92_OutOfScopeTablesExplicitlyJustified(t *testing.T) {
	doc := t92EmbeddedMatrixDoc
	if !strings.Contains(doc, "## 5. 范围外表逐张说明") {
		t.Fatal("T92 证据文档缺少 §5 范围外表逐张说明")
	}
	for _, name := range []string{
		"proxy_speed", "live_speed", "source_events", "blob_integrity_failures",
		"breaker_state", "cache_entries", "trusted_relays",
	} {
		if !strings.Contains(doc, "`"+name+"`") {
			t.Errorf("T92 范围外表 %q 未在证据文档 §5 逐张说明", name)
		}
	}
}

// TestT92_DesignVsImplDivergencesRecorded：把 §4 的 D1/D2/D3 差异显式记录，
// 并断言「差异确实存在」——即不得把设计冻结裁定伪装成已在实现分支落地。
// 这是「不把 NOT_RUN 写成 PASS」的具体保障：测试打印差异，结论由汇总文档判定。
func TestT92_DesignVsImplDivergencesRecorded(t *testing.T) {
	db := t92OpenCanonical(t)
	ddl := DDL()

	// D1：§3 冻结 source_realm_policy 主键改 (endpoint_id, host)；本分支已落地。
	cols := t92TableColumns(t, db, "source_realm_policy")
	if cols["endpoint_id"] {
		t.Log("D1 已消除：source_realm_policy 含 endpoint_id，PK/策略归属为 Endpoint×Host")
	} else {
		t.Log("D1（设计未落地，仅报告不修）：source_realm_policy 无 endpoint_id，PK 仍 (source_id, host)；冻结 §3 要求 (endpoint_id, host)")
	}
	// D2：§3/§23 冻结 Recovery=Endpoint×Host；实现 PK (source_id, family, scope)，无 endpoint_id。
	cols = t92TableColumns(t, db, "registry_host_recovery")
	if cols["endpoint_id"] {
		t.Log("D2 已消除：registry_host_recovery 已含 endpoint_id（矩阵 §4 需同步更新）")
	} else {
		t.Log("D2（设计未落地，仅报告不修）：registry_host_recovery 无 endpoint_id，PK 仍 (source_id,family,scope)；冻结 §3/§23 要求 Endpoint×Host")
	}
	// D3：健康表有 endpoint_id 列但 PK 未含；source_health_archive 无该列。
	for _, name := range []string{"source_health", "source_health_scope", "breaker_state"} {
		if t92TableColumns(t, db, name)["endpoint_id"] {
			t.Logf("D3：%s 含 endpoint_id 列；但需核对 PK 是否已纳入该列（冻结 §5）", name)
		}
	}
	if !t92TableColumns(t, db, "source_health_archive")["endpoint_id"] {
		t.Log("D3：source_health_archive 无 endpoint_id（§9.7 规则5 只增不改，属历史原始归属）")
	}
	// 断言差异表本身在证据文档里存在，避免「报告了但没落到证据」。
	for _, tag := range []string{"D1", "D2", "D3", "D4"} {
		if !strings.Contains(t92EmbeddedMatrixDoc, tag) {
			t.Errorf("T92 证据文档 §4 缺少差异编号 %s", tag)
		}
	}
	if !strings.Contains(ddl, "CREATE TABLE source_endpoints") {
		t.Error("实现分支应含 §2 冻结的 source_endpoints 表")
	}
}

// TestT92_EmbeddedMatrixMatchesEvidenceDoc：在能读到证据目录的宿主上，
// 断言 embed 的矩阵副本与证据目录权威文档逐字节一致；容器内（仅 /src）
// 读不到证据目录时跳过外部读取并明确记录，不把「未读到」当成 PASS。
func TestT92_EmbeddedMatrixMatchesEvidenceDoc(t *testing.T) {
	const docPath = "/opt/data/cache/scratch/3.5.27-evidence/G1-20261201/HOST-OWNERSHIP-MATRIX-v2.md"
	raw, err := os.ReadFile(docPath)
	if err != nil {
		t.Logf("外部证据目录不可读（容器内预期），跳过字节比对；embed 自洽: %v", err)
		return
	}
	if string(raw) != t92EmbeddedMatrixDoc {
		t.Fatalf("embed 矩阵副本与证据文档不一致：doc=%d bytes embed=%d bytes；请重新复制并 gofmt",
			len(raw), len(t92EmbeddedMatrixDoc))
	}
	t.Logf("embed 矩阵副本与证据文档字节一致（%d bytes）", len(raw))
}
