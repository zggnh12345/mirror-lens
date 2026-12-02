// T93：sources 字段清单完整性 —— schema 字段白名单具名测试。
//
// 冻结规格逐字（任务书 §13.8 / G1-TEST-MATRIX.md）：
//
//	「T93：`sources` 字段清单完整性——§2.6 列出的字段全部有裁定，缺一即失败；」
//
// 核对来源（本测试断言的权威输入）：
//   - 任务书 §2.6 L666 逐字字段清单（26 个字段）；
//   - 设计冻结 §25「`sources` 字段迁移裁定表 — FROZEN」（16 行条目，含
//     `pin_*` 通配，覆盖 26 个字段）；
//   - 实现分支 internal/store/schema/canonical.sql 的 `CREATE TABLE sources`；
//   - 任务书 §5.6「完整字段与候选规则」表（同为 26 字段）。
//
// 本测试做三件事，任一失败即判 T93 失败（对应「缺一即失败」）：
//  1. 真实执行 Canonical DDL，用 PRAGMA table_info(sources) 取出实际列集合；
//  2. 断言 §2.6 的 26 个字段全部存在于实际列（缺一即失败）；
//  3. 断言设计冻结 §25 对这 26 个字段逐字段都有非「待裁定/TO_VERIFY」的
//     归属结论（以本文件内 verdict 表为冻结裁定的机器可读镜像），且结论目标
//     属于 §2.3 统一分类口径（Node / Endpoint / Node+Endpoint / Node×Host /
//     Node 或 Host / Node 或 Endpoint / Node 聚合 / Endpoint.origin）。
//
// 严格边界：本测试只证明「字段清单完整性 + 裁定存在性」这一文档/契约命题，
// 不证明 §25 的裁定已在生产代码里逐字段实现（如 base_url 是否真的迁到
// source_endpoints.origin、status 是否真的重算）。实现落地属 T01–T28 等
// 迁移/行为测试，不在 T93 命题内。
package schema

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// t93Section26Fields 是任务书 §2.6 L666 的逐字字段清单（26 个，顺序照抄）。
var t93Section26Fields = []string{
	"id", "base_url", "name", "site_name", "origin", "enabled", "status", "note",
	"github_cap", "git_cap", "status_at", "status_reason", "probe_at", "created_at",
	"group_id", "preferred", "trusted", "range_at", "range_cap", "pin_state",
	"pin_ipv4", "pin_host", "pin_confirmed_at", "pin_grace_until", "pin_ipv6", "pin_at",
}

// t93FrozenSection25Verdict 是设计冻结 §25 的机器可读镜像。
// key = 字段名；value = §25「目标」列逐字取值（FROZEN，无待裁定项）。
// §25 用合并行表述的字段组在此按字段展开，规则列文本一并保留在注释中。
var t93FrozenSection25Verdict = map[string]string{
	"id":               "Node",            // 保留；合并时保留方 ID，另一方退役 merged_into
	"base_url":         "Endpoint.origin", // 迁到初始 Endpoint；partial unique
	"name":             "Node",            // name/site_name → 保留方
	"site_name":        "Node",            // name/site_name → 保留方
	"origin":           "Node",            // 保留 Source Provenance
	"enabled":          "Node+Endpoint",   // Node 用户确认，Endpoint 各自
	"status":           "Node 聚合",         // status/status_at/status_reason/probe_at → 重算不复制
	"status_at":        "Node 聚合",         // 同上
	"status_reason":    "Node 聚合",         // 同上
	"probe_at":         "Node 聚合",         // 同上
	"note":             "Node",            // 保留/用户输入
	"github_cap":       "Node 或 Host",     // github_cap/git_cap → 冲突逐 Host 确认
	"git_cap":          "Node 或 Host",     // 同上
	"created_at":       "Node",            // 取最早
	"group_id":         "Node",            // group_id/preferred → 冲突用户选，preferred 唯一
	"preferred":        "Node",            // 同上
	"trusted":          "Node×Host",       // 禁止并集，逐 Host 确认
	"range_at":         "Node 或 Endpoint", // range_at/range_cap → 冲突逐 Endpoint 确认
	"range_cap":        "Node 或 Endpoint", // 同上
	"pin_state":        "Endpoint",        // pin_* → 迁到对应 Endpoint（§2.6 共 7 个 pin_ 字段）
	"pin_ipv4":         "Endpoint",
	"pin_host":         "Endpoint",
	"pin_confirmed_at": "Endpoint",
	"pin_grace_until":  "Endpoint",
	"pin_ipv6":         "Endpoint",
	"pin_at":           "Endpoint",
}

// t93AllowedTargets 是设计冻结 §25 允许的「目标」取值全集。
// 若 §25 日后新增目标类别，须同步本白名单，避免悄悄放宽断言。
var t93AllowedTargets = map[string]bool{
	"Node": true, "Endpoint": true, "Endpoint.origin": true, "Node+Endpoint": true,
	"Node 聚合": true, "Node×Host": true, "Node 或 Host": true, "Node 或 Endpoint": true,
}

func t93OpenCanonical(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "t93.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := EnsureFresh(db, "fresh"); err != nil {
		t.Fatalf("执行 Canonical DDL 失败: %v", err)
	}
	return db
}

// t93ActualColumns 用 PRAGMA 读取真实建表后的 sources 列（不解析 SQL 文本，
// 因此与运行时实际结构一致）。
func t93ActualColumns(t *testing.T, db *sql.DB) map[string]bool {
	t.Helper()
	rows, err := db.Query(`PRAGMA table_info(sources)`)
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
	if len(cols) == 0 {
		t.Fatal("PRAGMA table_info(sources) 返回空，DDL 未生效")
	}
	return cols
}

// TestT93_SourcesFieldWhitelistCompleteness：§2.6 全部字段有裁定，缺一即失败。
func TestT93_SourcesFieldWhitelistCompleteness(t *testing.T) {
	// 防御：§2.6 清单自身不得重复或为空。
	if len(t93Section26Fields) != 26 {
		t.Fatalf("§2.6 字段清单应为 26 个，实际 %d", len(t93Section26Fields))
	}
	seen := map[string]bool{}
	for _, f := range t93Section26Fields {
		if seen[f] {
			t.Fatalf("§2.6 字段清单出现重复字段 %q", f)
		}
		seen[f] = true
	}

	// (1) 冻结裁定表必须覆盖 §2.6 的每一个字段，且每条都是有效结论。
	for _, f := range t93Section26Fields {
		verdict, ok := t93FrozenSection25Verdict[f]
		if !ok {
			t.Errorf("T93 缺裁定：§2.6 字段 %q 在设计冻结 §25 无归属结论", f)
			continue
		}
		if verdict == "" || verdict == "待裁定" || verdict == "TO_VERIFY" || verdict == "TBD" {
			t.Errorf("T93 字段 %q 的 §25 裁定仍为未决：%q", f, verdict)
		}
		if !t93AllowedTargets[verdict] {
			t.Errorf("T93 字段 %q 的 §25 目标 %q 不在冻结目标白名单内", f, verdict)
		}
	}
	// 反向：裁定表不得凭空多出 §2.6 之外的字段（避免把 §25 的合并行误展开错）。
	for f := range t93FrozenSection25Verdict {
		if !seen[f] {
			t.Errorf("T93 §25 裁定表含 §2.6 未列出的字段 %q", f)
		}
	}

	// (2) canonical.sql 的 sources 表必须真实含全部 26 个字段（缺一即失败）。
	db := t93OpenCanonical(t)
	cols := t93ActualColumns(t, db)
	for _, f := range t93Section26Fields {
		if !cols[f] {
			t.Errorf("T93 缺列：canonical.sql 的 sources 无 §2.6 字段 %q", f)
		}
	}

	// (3) 记录 3.5.27 新增的 Node 身份列（不在 §2.6 清单内，属方案 A 的
	//     §1 冻结新增列，不计入 T93 的 26 字段白名单，也不得被误判为「多余」）。
	for _, extra := range []string{"retired", "merged_into", "generation"} {
		if !cols[extra] {
			t.Errorf("方案 A §1 冻结新增列 %q 缺失（不计入 §2.6 白名单）", extra)
		}
	}

	t.Logf("T93: §2.6 26 字段全部有 §25 FROZEN 裁定；canonical.sql sources 实建 %d 列（含 §1 新增 3 列）", len(cols))
}

// TestT93_EveryActualColumnHasDocumentedOrigin：反向完整性——DDL 中任何一列
// 都必须能在 §2.6 清单或 §1 冻结新增列中找到出处，防止悄悄新增未裁定列。
func TestT93_EveryActualColumnHasDocumentedOrigin(t *testing.T) {
	db := t93OpenCanonical(t)
	documented := map[string]string{}
	for _, f := range t93Section26Fields {
		documented[f] = "§2.6/§25"
	}
	for _, f := range []string{"retired", "merged_into", "generation"} {
		documented[f] = "§1 方案 A 新增列"
	}
	for col := range t93ActualColumns(t, db) {
		if _, ok := documented[col]; !ok {
			t.Errorf("T93：canonical.sql sources 出现无出处列 %q（既非 §2.6 也非 §1 新增）", col)
		}
	}
}

// TestT93_Section25VerdictMatrix 逐字段打印裁定矩阵，便于证据核对；
// 同时断言 §25 的合并行（name/site_name、status*、github_cap/git_cap、
// group_id/preferred、range_*、pin_*）确实组内一致，没有把某个字段漏成空裁定。
func TestT93_Section25VerdictMatrix(t *testing.T) {
	groups := map[string][]string{
		"name/site_name": {"name", "site_name"},
		"status/status_at/status_reason/probe_at": {"status", "status_at", "status_reason", "probe_at"},
		"github_cap/git_cap":                      {"github_cap", "git_cap"},
		"group_id/preferred":                      {"group_id", "preferred"},
		"range_at/range_cap":                      {"range_at", "range_cap"},
		"pin_*": {
			"pin_state", "pin_ipv4", "pin_host", "pin_confirmed_at", "pin_grace_until",
			"pin_ipv6", "pin_at",
		},
	}
	for group, fields := range groups {
		var first string
		for i, f := range fields {
			v, ok := t93FrozenSection25Verdict[f]
			if !ok || v == "" {
				t.Errorf("§25 合并行 %q 的字段 %q 缺裁定", group, f)
				continue
			}
			if i == 0 {
				first = v
			} else if v != first {
				t.Errorf("§25 合并行 %q 内 %q 目标 %q != 首字段目标 %q", group, f, v, first)
			}
		}
	}
	for _, f := range t93Section26Fields {
		t.Log(fmt.Sprintf("  %-18s -> %s", f, t93FrozenSection25Verdict[f]))
	}
}
