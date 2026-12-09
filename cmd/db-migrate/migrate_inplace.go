package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/zggnh12345/mirror-lens/internal/registryhost"
	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/store/schema"
)

// legacyTablePrefix 是原地迁移期间旧表的临时名字前缀。旧表只在唯一事务内
// 存在，提交前全部 DROP；任何失败 ROLLBACK 都不会留下它们。
const legacyTablePrefix = "mlold_"

// migrationReport 是 migrate 的机器可读输出。
type migrationReport struct {
	OK              bool             `json:"ok"`
	From            string           `json:"from"`
	To              string           `json:"to"`
	Already         bool             `json:"already,omitempty"`
	Backup          string           `json:"backup,omitempty"`
	SchemaHash      string           `json:"schema_hash"`
	BaselineVersion string           `json:"baseline_version,omitempty"`
	Counts          map[string]int64 `json:"counts,omitempty"`
	Skipped         []string         `json:"skipped,omitempty"`
	PolicyRows      int              `json:"policy_rows,omitempty"`
	PolicyGaps      []PolicyGap      `json:"policy_gaps,omitempty"`
	Elapsed         string           `json:"elapsed"`
}

// runMigrate 把旧库同库原地升级到当前 Canonical Schema。
//
// 冻结模型（3.5.27 任务书）：
//   - 迁移前 VACUUM INTO 生成一致性备份，并校验备份的完整性与结构指纹；
//   - 事务外 PRAGMA foreign_keys=OFF；
//   - 唯一 BEGIN IMMEDIATE 事务内完成旧表重命名、Canonical DDL、数据复制、
//     回填、序列高水位重建和全部提交前校验；
//   - 提交后重新启用 foreign_keys 并重新打开库跑运行时 schema.Verify；
//   - 任意失败 ROLLBACK，原库保持旧版本可打开，备份保留。
//
// commitMigrateTx 是唯一提交点。生产路径直接调用 sql.Tx.Commit；测试可在
// 真实提交后注入错误，用来验证“提交返回错误但落盘结果已确定”的恢复分支。
var commitMigrateTx = func(tx *sql.Tx) error { return tx.Commit() }

// inspectMigratedDatabase 用独立只读连接核对落盘真实状态：
//   - new：结构 hash、schema_version、schema_meta.schema_hash 全部为 3.5.27；
//   - old：结构 hash 等于迁移前冻结指纹；
//   - 其它：状态不确定。
//
// 提交返回错误时不能凭错误文本猜事务是否落盘，必须用这个结果决定能否重试。
func inspectMigratedDatabase(path, oldHash string) (string, schema.Meta, map[string]int64, error) {
	vdb, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=query_only(1)")
	if err != nil {
		return "unknown", schema.Meta{}, nil, err
	}
	defer vdb.Close()
	vdb.SetMaxOpenConns(1)
	if err := checkIntegrity(vdb); err != nil {
		return "unknown", schema.Meta{}, nil, err
	}
	h, err := schema.Hash(vdb)
	if err != nil {
		return "unknown", schema.Meta{}, nil, err
	}
	meta, metaErr := schema.ReadMeta(vdb)
	if metaErr == nil && meta.SchemaVersion == schema.Version &&
		meta.SchemaHash == schema.CanonicalSchemaHash && h == schema.CanonicalSchemaHash {
		counts, err := tableCounts(vdb)
		if err != nil {
			return "unknown", schema.Meta{}, nil, err
		}
		return "new", meta, counts, nil
	}
	if h == schema.CanonicalSchemaHash {
		return "unknown", meta, nil, fmt.Errorf("结构已是 Canonical，但 schema_meta 不自洽（version=%q hash=%q）：不能确认迁移完整", meta.SchemaVersion, meta.SchemaHash)
	}
	if h == oldHash {
		return "old", meta, nil, nil
	}
	return "unknown", meta, nil, fmt.Errorf("结构 hash=%s，既不是 Canonical 也不是迁移前指纹 %s", h, oldHash)
}

func runMigrate(args []string) error {
	started := time.Now()
	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	dbPath := fs.String("db", "", "数据库路径（同库原地迁移）")
	inPath := fs.String("in", "", "已废弃别名：等价于 --db")
	outPath := fs.String("out", "", "已废弃：3.5.27 迁移为同库原地执行")
	baseline := fs.String("baseline", "", "旧库版本标识，例如 3.4.6 / 3.5.4 / 3.5.5 / 3.5.26")
	force := fs.Bool("force-baseline", false, "已废弃；不再绕过输入 Schema 指纹校验")
	policyReport := fs.String("policy-report", "", "可选：把 source_realm_policy 缺失报告写入该 JSON 文件")
	if err := fs.Parse(args); err != nil {
		return err
	}
	_ = force // 保留参数以拒绝旧脚本的“绕过”期待，但绝不改变校验路径。
	if *outPath != "" {
		return errors.New("已废弃：3.5.27 迁移为同库原地执行，--out 不再接受；请使用 --db <path>")
	}
	if *dbPath == "" {
		*dbPath = *inPath
	} else if *inPath != "" && *inPath != *dbPath {
		return fmt.Errorf("--in 与 --db 指向不同数据库（%q vs %q）；--in 只是 --db 的兼容别名", *inPath, *dbPath)
	}
	if *dbPath == "" || *baseline == "" {
		return errors.New("migrate 需要 --db（或兼容别名 --in）与 --baseline")
	}
	// 3.5.3 的 docker_cap=1 + repo_host='' 记录没有可恢复的身份事实。
	// 这条拒绝必须先于任何输入/输出操作，且 --force-baseline 不能绕过。
	if *baseline == "3.5.3" {
		return errors.New("3.5.3 是不支持的输入版本：缺少独立身份快照，docker_cap=1 且 repo_host='' 的 34 条记录会被静默归为无归属；--force-baseline 不能绕过")
	}
	expectedFingerprint, ok := inputFingerprint(*baseline)
	if !ok {
		return fmt.Errorf("未识别的 baseline %q；只接受已冻结 Schema 指纹的 3.4.6 / 3.5.4 / 3.5.5 / 3.5.7 / 3.5.11 / 3.5.14 / 3.5.26", *baseline)
	}
	if expectedFingerprint == "" {
		return fmt.Errorf("baseline %q 的 Schema 指纹尚未冻结", *baseline)
	}
	if _, err := os.Stat(*dbPath); err != nil {
		return fmt.Errorf("数据库不存在或不可读: %w", err)
	}
	if err := rejectDirtySidecars(*dbPath); err != nil {
		return err
	}

	db, err := sql.Open("sqlite", "file:"+*dbPath+"?mode=rw&_txlock=immediate")
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		return fmt.Errorf("打开数据库: %w", err)
	}

	// 幂等：已经是 3.5.27 且结构 hash 匹配 → 不迁移；hash 不匹配 → 拒绝。
	hasMeta, err := schemaMetaTableExists(db)
	if err != nil {
		return err
	}
	var srcMeta schema.Meta
	if hasMeta {
		srcMeta, err = readMetaRaw(db)
		if err != nil {
			return err
		}
		if srcMeta.SchemaVersion == schema.Version {
			if _, err := schema.Verify(db); err != nil {
				return fmt.Errorf("数据库声明为 %s，但未通过 Canonical 校验；拒绝重复迁移: %w", schema.Version, err)
			}
			counts, err := tableCounts(db)
			if err != nil {
				return err
			}
			return emitReport(migrationReport{
				OK: true, From: srcMeta.SchemaVersion, To: schema.Version, Already: true,
				SchemaHash: schema.CanonicalSchemaHash, BaselineVersion: srcMeta.BaselineVersion,
				Counts: counts, Elapsed: elapsed(started),
			}, *policyReport)
		}
	}

	// 迁移前校验输入结构指纹；--force-baseline 不能绕过。
	actualFingerprint, err := schema.Hash(db)
	if err != nil {
		return fmt.Errorf("计算输入 Schema 指纹: %w", err)
	}
	if actualFingerprint != expectedFingerprint {
		return fmt.Errorf("输入 Schema 指纹不匹配 baseline=%s：实际=%s，期望=%s；拒绝迁移未知结构（--force-baseline 不能绕过）",
			*baseline, actualFingerprint, expectedFingerprint)
	}
	hostMap, err := validateRegistryHosts(db, *baseline)
	if err != nil {
		return err
	}
	// 3.5.5/3.5.7 源库需要保留真实 baseline_version，不能被默认值覆盖。
	expectedBaseline := *baseline
	if *baseline == "3.5.5" || *baseline == "3.5.7" {
		if !hasMeta {
			return fmt.Errorf("%s 升级要求源库存在 schema_meta", *baseline)
		}
		if srcMeta.SchemaVersion != *baseline {
			return fmt.Errorf("%s 升级要求源 schema_version=%s，实际 %q", *baseline, *baseline, srcMeta.SchemaVersion)
		}
		expectedBaseline = srcMeta.BaselineVersion
	}

	fmt.Fprintln(os.Stderr, "step: backup")
	backup, err := createConsistentBackup(db, *dbPath, expectedFingerprint)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "step: backup %s\n", backup)

	// 事务外关闭外键；迁移期间的旧表重命名/DDL/回填由事务内校验兜底。
	if _, err := db.Exec(`PRAGMA foreign_keys=OFF`); err != nil {
		return err
	}
	if err := requireForeignKeySetting(db, 0); err != nil {
		return err
	}

	fmt.Fprintln(os.Stderr, "step: begin immediate")
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("BEGIN IMMEDIATE: %w", err)
	}
	plan, err := migrateInTx(tx, *baseline, expectedBaseline, hostMap)
	if err != nil {
		_ = tx.Rollback()
		_, _ = db.Exec(`PRAGMA foreign_keys=ON`)
		return err
	}
	commitErr := commitMigrateTx(tx)
	if commitErr != nil {
		_ = tx.Rollback()
		_, _ = db.Exec(`PRAGMA foreign_keys=ON`)
		_ = db.Close()

		state, meta, counts, inspectErr := inspectMigratedDatabase(*dbPath, expectedFingerprint)
		if inspectErr != nil {
			return fmt.Errorf("提交迁移事务失败（%v），且落盘状态不确定（%v）；禁止直接重跑，请先从备份恢复并人工核查", commitErr, inspectErr)
		}
		switch state {
		case "new":
			// COMMIT 的返回值不可靠时，以独立连接看到的完整 3.5.27 结构为准。
			fmt.Fprintf(os.Stderr, "警告: 提交返回错误，但独立校验确认落盘已是 3.5.27，按已提交处理: %v\n", commitErr)
			return emitReport(migrationReport{
				OK: true, From: *baseline, To: schema.Version, Backup: backup,
				SchemaHash: meta.SchemaHash, BaselineVersion: meta.BaselineVersion,
				Counts: counts, Skipped: plan.Skipped, PolicyRows: plan.PolicyRows,
				PolicyGaps: plan.PolicyGaps, Elapsed: elapsed(started),
			}, *policyReport)
		case "old":
			return fmt.Errorf("提交迁移事务失败（%v），已确认数据库仍为 %s；可安全重试", commitErr, *baseline)
		default:
			return fmt.Errorf("提交迁移事务失败（%v），落盘状态不确定；禁止直接重跑，请先从备份恢复并人工核查", commitErr)
		}
	}

	// 提交后重新启用并确认外键约束生效。
	if _, err := db.Exec(`PRAGMA foreign_keys=ON`); err != nil {
		return fmt.Errorf("提交后启用 foreign_keys: %w", err)
	}
	var fk int
	if err := db.QueryRow(`PRAGMA foreign_keys`).Scan(&fk); err != nil {
		return fmt.Errorf("提交后读取 foreign_keys: %w", err)
	}
	if postCommitFKHook != nil {
		postCommitFKHook(fk)
	}
	if fk != 1 {
		return fmt.Errorf("提交后 foreign_keys=%d，期望 1", fk)
	}
	if err := db.Close(); err != nil {
		return err
	}

	// 重开库跑运行时校验，证明落盘结果就是 Canonical。
	state, meta, counts, err := inspectMigratedDatabase(*dbPath, expectedFingerprint)
	if err != nil {
		return fmt.Errorf("迁移后独立校验失败: %w", err)
	}
	if state != "new" {
		return fmt.Errorf("迁移后数据库状态=%s，未达到 3.5.27 Canonical；拒绝报告成功", state)
	}
	return emitReport(migrationReport{
		OK: true, From: *baseline, To: schema.Version, Backup: backup,
		SchemaHash: meta.SchemaHash, BaselineVersion: meta.BaselineVersion,
		Counts: counts, Skipped: plan.Skipped, PolicyRows: plan.PolicyRows,
		PolicyGaps: plan.PolicyGaps, Elapsed: elapsed(started),
	}, *policyReport)
}

func elapsed(start time.Time) string {
	return time.Since(start).Round(time.Millisecond).String()
}

func emitReport(r migrationReport, policyPath string) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if policyPath != "" {
		if err := writePolicyReport(policyPath, b); err != nil {
			// 迁移已经提交，报告写失败不能反转结果，降级为警告。
			fmt.Fprintf(os.Stderr, "警告: 策略报告写入失败（迁移已提交）: %v\n", err)
		}
	}
	fmt.Println(string(b))
	return nil
}

// migrateInTx 是唯一事务的全部工作。调用方保证 tx 由 _txlock=immediate 的
// 连接以 BEGIN IMMEDIATE 打开；这里不再开启任何子事务。
func migrateInTx(tx *sql.Tx, baseline, expectedBaseline string, hostMap map[string]string) (*migrationPlan, error) {
	// a) 读取并保存迁移前 schema_meta（结构指纹已在外层用 schema.Hash 校验）。
	if _, _, err := readMetaTx(tx); err != nil {
		return nil, err
	}
	// b) 旧表改名。显式索引/触发器/视图必须先删：SQLite 重命名表不会改索引名，
	// 会与 Canonical DDL 的同名索引冲突；autoindex（sql IS NULL）随表自动改名。
	if err := detachLegacySchema(tx); err != nil {
		return nil, err
	}
	// c) Canonical DDL + schema_meta。ApplyTx 与 EnsureFresh 共用同一实现。
	if err := schema.ApplyTx(tx, expectedBaseline); err != nil {
		return nil, err
	}
	// d) 规划并复制。源表名统一为 mlold_<原名>。
	plan, err := buildPlanTx(tx, baseline, hostMap)
	if err != nil {
		return nil, err
	}
	if err := plan.validate(); err != nil {
		return nil, err
	}
	if err := copyAllTx(tx, plan); err != nil {
		return nil, err
	}
	// e) 回填全部在同一事务内执行。
	fmt.Fprintln(os.Stderr, "step: endpoints")
	if err := backfillEndpointsTx(tx); err != nil {
		return nil, err
	}
	// §3.9 镜像不变式：迁移把 sources.base_url 一并改写成与 Endpoint 相同的
	// 规范 origin（旧库可能是 https://host 无端口或大写 Host）。这是本事务内
	// 唯一一处有意的 sources 内容变更，故必须在回填后刷新其内容 hash，
	// 让提交前校验仍然有效，而不是把整张表标成 Mutated 逃过校验。
	if err := refreshTableContentHashTx(tx, plan, "sources"); err != nil {
		return nil, err
	}
	fmt.Fprintln(os.Stderr, "step: host-caps")
	if baseline != "3.5.14" && baseline != "3.5.26" {
		if err := backfillHostCapsTx(tx, baseline); err != nil {
			return nil, err
		}
		for _, t := range plan.Tables {
			if t.Name == "source_host_caps" {
				t.Mutated = true
			}
		}
	}
	fmt.Fprintln(os.Stderr, "step: policy")
	if err := plan.backfillPoliciesTx(tx); err != nil {
		return nil, err
	}
	fmt.Fprintln(os.Stderr, "step: trusted-mappings")
	if err := backfillTrustedMappingsTx(tx); err != nil {
		return nil, err
	}
	// Generation 行由回填写入，行数与 copy 时快照不同，内容 hash 也不再等价。
	for _, t := range plan.Tables {
		if t.Name == "trusted_mapping_generation" {
			t.Mutated = true
		}
	}
	// f) 序列高水位：seq_new = max(seq_old, max(id)_new)。
	fmt.Fprintln(os.Stderr, "step: sequences")
	if err := rebuildSequencesTx(tx, plan); err != nil {
		return nil, err
	}
	// g) 提交前校验：行数、内容 hash、主键唯一性、外键、完整性。
	fmt.Fprintln(os.Stderr, "step: verify")
	if err := verifyDataTx(tx, plan); err != nil {
		return nil, err
	}
	if err := checkForeignKeysTx(tx); err != nil {
		return nil, err
	}
	if err := checkIntegrityTx(tx); err != nil {
		return nil, err
	}
	// h) 删除旧表后校验实际结构与 schema_meta，再提交。
	fmt.Fprintln(os.Stderr, "step: drop legacy")
	if err := dropLegacyTables(tx); err != nil {
		return nil, err
	}
	if err := checkForeignKeysTx(tx); err != nil {
		return nil, err
	}
	if err := finalizeSchemaTx(tx, expectedBaseline); err != nil {
		return nil, err
	}
	if commitHook != nil {
		if err := commitHook(tx); err != nil {
			return nil, err
		}
	}
	return plan, nil
}

// schemaMetaTableExists 判断 schema_meta 是否存在；不存在时不能把它当成
// “0 行元数据”拒绝，因为 3.4.6/3.5.4 的真实库本来就没有这张表。
func schemaMetaTableExists(db *sql.DB) (bool, error) {
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='schema_meta'`).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

// readMetaTx 在事务内读取并校验 schema_meta。返回 found=false 表示旧库没有
// schema_meta（3.4.6/3.5.4），这不是错误。
func readMetaTx(tx *sql.Tx) (schema.Meta, bool, error) {
	var m schema.Meta
	var exists int
	if err := tx.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='schema_meta'`).Scan(&exists); err != nil {
		return m, false, err
	}
	if exists == 0 {
		return m, false, nil
	}
	var n int
	if err := tx.QueryRow(`SELECT count(*) FROM schema_meta`).Scan(&n); err != nil {
		return m, false, fmt.Errorf("读取 schema_meta: %w", err)
	}
	if n != 1 {
		return m, false, fmt.Errorf("schema_meta 必须恰好一行，实际 %d 行", n)
	}
	if err := tx.QueryRow(`SELECT schema_version,schema_hash,baseline_version,applied_at FROM schema_meta`).
		Scan(&m.SchemaVersion, &m.SchemaHash, &m.BaselineVersion, &m.AppliedAt); err != nil {
		return m, false, fmt.Errorf("读取 schema_meta: %w", err)
	}
	return m, true, nil
}

// createConsistentBackup 用 VACUUM INTO 生成一致性备份。目标已存在时换时间戳
// 后缀，绝不覆盖；备份必须通过 integrity_check 且结构指纹等于迁移前输入。
func createConsistentBackup(db *sql.DB, dbPath, wantHash string) (string, error) {
	base := dbPath + ".backup-" + strconv.FormatInt(time.Now().Unix(), 10)
	target := base
	for i := 1; ; i++ {
		_, err := os.Stat(target)
		if os.IsNotExist(err) {
			break
		}
		if err != nil {
			return "", err
		}
		if i > 10000 {
			return "", fmt.Errorf("无法为 %s 分配备份文件名", dbPath)
		}
		target = base + "-" + strconv.Itoa(i)
	}
	if _, err := db.Exec(`VACUUM INTO ` + sqlLiteral(target)); err != nil {
		return "", fmt.Errorf("VACUUM INTO 备份 %s: %w", target, err)
	}
	bdb, err := sql.Open("sqlite", "file:"+target+"?mode=ro&_pragma=query_only(1)")
	if err != nil {
		return "", fmt.Errorf("打开备份 %s: %w", target, err)
	}
	defer bdb.Close()
	bdb.SetMaxOpenConns(1)
	var ok string
	if err := bdb.QueryRow(`PRAGMA integrity_check`).Scan(&ok); err != nil {
		return "", fmt.Errorf("备份 integrity_check: %w", err)
	}
	if ok != "ok" {
		return "", fmt.Errorf("备份 integrity_check 失败: %s", ok)
	}
	h, err := schema.Hash(bdb)
	if err != nil {
		return "", fmt.Errorf("计算备份结构指纹: %w", err)
	}
	if h != wantHash {
		return "", fmt.Errorf("备份结构指纹=%s，期望迁移前输入=%s；拒绝在不一致备份上继续", h, wantHash)
	}
	return target, nil
}

func requireForeignKeySetting(db *sql.DB, want int) error {
	var v int
	if err := db.QueryRow(`PRAGMA foreign_keys`).Scan(&v); err != nil {
		return fmt.Errorf("读取 foreign_keys: %w", err)
	}
	if v != want {
		return fmt.Errorf("PRAGMA foreign_keys=%d，期望 %d", v, want)
	}
	return nil
}

// detachLegacySchema 删除与 Canonical 同名的显式索引/触发器/视图，然后把所有
// 用户表重命名为 mlold_<原名>。
func detachLegacySchema(tx *sql.Tx) error {
	type object struct{ typ, name string }
	rows, err := tx.Query(`SELECT type,name FROM sqlite_master
		WHERE type IN ('index','trigger','view') AND sql IS NOT NULL AND name NOT LIKE 'sqlite_%'
		ORDER BY type,name`)
	if err != nil {
		return fmt.Errorf("读取旧索引/触发器/视图: %w", err)
	}
	var objs []object
	for rows.Next() {
		var o object
		if err := rows.Scan(&o.typ, &o.name); err != nil {
			rows.Close()
			return err
		}
		objs = append(objs, o)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, o := range objs {
		var stmt string
		switch o.typ {
		case "index":
			stmt = `DROP INDEX ` + qcol(o.name)
		case "trigger":
			stmt = `DROP TRIGGER ` + qcol(o.name)
		case "view":
			stmt = `DROP VIEW ` + qcol(o.name)
		default:
			return fmt.Errorf("未知 sqlite_master 对象类型 %q", o.typ)
		}
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("删除旧 %s %s: %w", o.typ, o.name, err)
		}
	}

	names, err := legacySourceTables(tx)
	if err != nil {
		return err
	}
	for _, n := range names {
		if strings.HasPrefix(n, legacyTablePrefix) {
			return fmt.Errorf("数据库已存在残留表 %s；拒绝在疑似未完成迁移的库上继续", n)
		}
	}
	for _, n := range names {
		if _, err := tx.Exec(`ALTER TABLE ` + qcol(n) + ` RENAME TO ` + qcol(legacyTablePrefix+n)); err != nil {
			return fmt.Errorf("重命名旧表 %s: %w", n, err)
		}
	}
	return nil
}

// legacySourceTables 返回全部用户表（不含 sqlite_%）。
func legacySourceTables(tx *sql.Tx) ([]string, error) {
	rows, err := tx.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		names = append(names, n)
	}
	return names, rows.Err()
}

// canonicalTableNamesTx 返回 DDL 之后的 Canonical 表（排除 mlold_* 与 sqlite_%）。
func canonicalTableNamesTx(tx *sql.Tx) (map[string]bool, error) {
	rows, err := tx.Query(`SELECT name FROM sqlite_master
		WHERE type='table' AND name NOT LIKE 'sqlite_%' AND substr(name,1,6) <> 'mlold_'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out[n] = true
	}
	return out, rows.Err()
}

// legacyTableNamesTx 返回 mlold_<原名> 的逻辑原名集合。
func legacyTableNamesTx(tx *sql.Tx) (map[string]bool, error) {
	rows, err := tx.Query(`SELECT name FROM sqlite_master
		WHERE type='table' AND name NOT LIKE 'sqlite_%' AND substr(name,1,6) = 'mlold_'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out[strings.TrimPrefix(n, legacyTablePrefix)] = true
	}
	return out, rows.Err()
}

func buildPlanTx(tx *sql.Tx, baseline string, hostMap map[string]string) (*migrationPlan, error) {
	targetTables, err := canonicalTableNamesTx(tx)
	if err != nil {
		return nil, err
	}
	srcTables, err := legacyTableNamesTx(tx)
	if err != nil {
		return nil, err
	}
	p := &migrationPlan{Counts: map[string]int64{}, Baseline: baseline}
	names := make([]string, 0, len(targetTables))
	for name := range targetTables {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if name == "schema_meta" {
			continue
		}
		sourceName := name
		if name == "schema_migrations_audit" && !srcTables[name] && srcTables["schema_migrations"] {
			// 3.5.4 的历史表名是 schema_migrations；3.5.14/3.5.26 已经
			// 是 schema_migrations_audit，必须按原名复制。
			sourceName = "schema_migrations"
		}
		if !srcTables[sourceName] {
			if allowedMissingSourceTable(baseline, name) {
				p.Skipped = append(p.Skipped, name+"（旧库无此表，保留空表）")
				continue
			}
			return nil, fmt.Errorf("baseline=%s 缺少 Canonical 表 %s 的输入来源；拒绝把未知结构当成空库", baseline, name)
		}
		if name == "source_realm_policy" {
			// 3.5.27 策略物理归属改为 (endpoint_id,host)，由 backfillPolicies 重绑定。
			p.Skipped = append(p.Skipped, name+"（由 backfillPolicies 按 Endpoint 重绑定）")
			continue
		}
		tcols, err := columnsTx(tx, name)
		if err != nil {
			return nil, err
		}
		srcTable := legacyTablePrefix + sourceName
		scols, err := columnsTx(tx, srcTable)
		if err != nil {
			return nil, err
		}
		tp := &tablePlan{Name: name, SourceName: srcTable, SourceCols: map[string]bool{}}
		for _, c := range scols {
			tp.SourceCols[c] = true
		}
		for _, c := range scols {
			if !containsString(tcols, c) && !allowedSourceExtra(baseline, name, c) {
				return nil, fmt.Errorf("表 %s 的源端多余列 %s 不在明确忽略清单；拒绝静默丢弃", sourceName, c)
			}
		}
		for _, c := range tcols {
			expr, ok := columnExpr(baseline, name, c, tp.SourceCols, hostMap)
			if !ok {
				return nil, fmt.Errorf("表 %s 的目标列 %s 没有明确映射；拒绝依赖隐式默认值", name, c)
			}
			tp.TargetCols = append(tp.TargetCols, c)
			tp.Exprs = append(tp.Exprs, expr)
		}
		if len(tp.TargetCols) == 0 {
			return nil, fmt.Errorf("表 %s 没有可搬迁的列", name)
		}
		keyCols, err := primaryKeyTx(tx, name)
		if err != nil {
			return nil, err
		}
		if len(keyCols) == 0 {
			return nil, fmt.Errorf("表 %s 没有主键；无法做主键排序的确定性内容校验", name)
		}
		tp.KeyCols = keyCols
		for _, c := range keyCols {
			if !containsString(tp.TargetCols, c) {
				return nil, fmt.Errorf("表 %s 的主键列 %s 不在目标列映射中", name, c)
			}
			if !tp.SourceCols[c] {
				// 3.5.27 复合主键新增的 endpoint_id 在旧库不存在，统一合成 0；
				// 语义由迁移后的 endpoint 回填/运行时写入承担，不能猜具体 Endpoint。
				if e, ok := missingTargetExpr(baseline, name, c); ok && c == "endpoint_id" && e == "0" {
					// ORDER BY 里的裸 0 会被当成列序号；用表达式保证是常量。
					tp.KeyExprs = append(tp.KeyExprs, "0+0")
					continue
				}
				return nil, fmt.Errorf("表 %s 的源端缺少主键列 %s；拒绝用 rowid 猜测顺序", name, c)
			}
			tp.KeyExprs = append(tp.KeyExprs, qcol(c))
		}
		p.Tables = append(p.Tables, tp)
	}
	// 旧库中存在但 Canonical 没有的非空表必须报错，不能静默丢数据。
	for name := range srcTables {
		if name == "schema_meta" || name == "_writable" {
			continue
		}
		if name == "schema_migrations" && baseline == "3.5.4" {
			continue
		}
		if !targetTables[name] {
			n, err := countTable(tx, "main", legacyTablePrefix+name)
			if err != nil {
				return nil, err
			}
			if n > 0 {
				return nil, fmt.Errorf("旧库表 %s 有 %d 行，但 Canonical 目标没有对应表；拒绝静默丢弃", name, n)
			}
			p.Skipped = append(p.Skipped, name+"（旧库有表但为空，已忽略）")
		}
	}
	return p, nil
}

func copyAllTx(tx *sql.Tx, p *migrationPlan) error {
	for _, t := range p.Tables {
		srcCount, err := countTable(tx, "main", t.SourceName)
		if err != nil {
			return err
		}
		q := fmt.Sprintf(`INSERT INTO main.%s (%s) SELECT %s FROM main.%s`,
			qcol(t.Name), quoteList(t.TargetCols), strings.Join(t.Exprs, ","), qcol(t.SourceName))
		if _, err := tx.Exec(q); err != nil {
			return fmt.Errorf("复制 %s: %w", t.Name, err)
		}
		dstCount, err := countTable(tx, "main", t.Name)
		if err != nil {
			return err
		}
		if dstCount != srcCount {
			return fmt.Errorf("表 %s 行数不一致：旧=%d 新=%d", t.Name, srcCount, dstCount)
		}
		// 3.5.27 派生列不参与源/目标内容等价：只对源端已有的列做 hash。
		equivIdx := make([]int, 0, len(t.TargetCols))
		for i, c := range t.TargetCols {
			if srcHasDerivedColumn(t.Name, c) {
				continue
			}
			equivIdx = append(equivIdx, i)
		}
		srcExprs := make([]string, 0, len(equivIdx))
		dstCols := make([]string, 0, len(equivIdx))
		for _, i := range equivIdx {
			srcExprs = append(srcExprs, t.Exprs[i])
			dstCols = append(dstCols, qcol(t.TargetCols[i]))
		}
		srcHash, err := hashRows(tx, "main", t.SourceName, strings.Join(srcExprs, ","), len(srcExprs), t.KeyExprs)
		if err != nil {
			return fmt.Errorf("计算 %s 源端内容 hash: %w", t.Name, err)
		}
		dstHash, err := hashRows(tx, "main", t.Name, strings.Join(dstCols, ","), len(dstCols), t.KeyCols)
		if err != nil {
			return fmt.Errorf("计算 %s 目标端内容 hash: %w", t.Name, err)
		}
		if srcHash != dstHash {
			return fmt.Errorf("表 %s 内容 hash 不一致：源=%s 目标=%s", t.Name, srcHash, dstHash)
		}
		t.ContentHash = dstHash
		t.EquivCols = dstCols
		t.Count = dstCount
		p.Counts[t.Name] = dstCount
	}
	if copyAllHook != nil {
		if err := copyAllHook(); err != nil {
			return err
		}
	}
	return nil
}

func backfillEndpointsTx(tx *sql.Tx) error {
	rows, err := tx.Query(`SELECT id, base_url FROM sources ORDER BY id`)
	if err != nil {
		return fmt.Errorf("读取 sources: %w", err)
	}
	type srcRow struct {
		id  int64
		url string
	}
	var list []srcRow
	for rows.Next() {
		var r srcRow
		if err := rows.Scan(&r.id, &r.url); err != nil {
			rows.Close()
			return err
		}
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	now := time.Now().Unix()
	history := []string{
		"checks", "source_health", "source_health_scope", "breaker_state",
	}
	for _, r := range list {
		scheme, kind, host, pnum, origin, err := endpointFromLegacyBaseURL(r.url)
		if err != nil {
			return fmt.Errorf("source %d 的 base_url 非法: %w", r.id, err)
		}
		allowPlain := 0
		if scheme == "http" {
			allowPlain = 1
		}
		res, err := tx.Exec(`INSERT INTO source_endpoints
(node_id, scheme, address_kind, canonical_host, effective_port, origin, enabled, preferred, tls_server_name, allow_plain_http, gen, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, 1, 1, '', ?, 1, ?, ?)`,
			r.id, scheme, kind, host, pnum, origin, allowPlain, now, now)
		if err != nil {
			return fmt.Errorf("source %d 生成 endpoint: %w", r.id, err)
		}
		eid, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE sources SET base_url=? WHERE id=?`, origin, r.id); err != nil {
			return fmt.Errorf("source %d 规范化 base_url: %w", r.id, err)
		}
		for _, t := range history {
			if _, err := tx.Exec(`UPDATE `+qcol(t)+` SET endpoint_id=? WHERE source_id=?`, eid, r.id); err != nil {
				return fmt.Errorf("回填 %s.endpoint_id: %w", t, err)
			}
		}
	}
	return nil
}

// endpointFromLegacyBaseURL 让迁移回填复用在线写入的唯一规范化与准入规则
// （EP-P2-03）：不得用 net/url 自造解析，否则 userinfo/路径/query/FakeIP
// 会被静默接受或截断，迁移结果与运行时身份不一致。
func endpointFromLegacyBaseURL(raw string) (scheme, kind, host string, port int, origin string, err error) {
	scheme, kind, host, port, origin, err = store.NormalizeEndpoint(raw)
	if err != nil {
		return "", "", "", 0, "", err
	}
	if err := store.CheckEndpointAdmission(origin); err != nil {
		return "", "", "", 0, "", err
	}
	return scheme, kind, host, port, origin, nil
}

func backfillTrustedMappingsTx(tx *sql.Tx) error {
	rows, err := tx.Query(`SELECT DISTINCT host FROM source_host_caps WHERE host <> '' ORDER BY host`)
	if err != nil {
		return fmt.Errorf("读取候选 Host: %w", err)
	}
	var hosts []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			rows.Close()
			return err
		}
		hosts = append(hosts, h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, h := range hosts {
		if _, err := tx.Exec(`INSERT INTO trusted_mapping_generation(registry_host, generation)
			VALUES(?, 1) ON CONFLICT(registry_host) DO NOTHING`, h); err != nil {
			return fmt.Errorf("建 %s 的 Generation 行: %w", h, err)
		}
	}
	return nil
}

func backfillHostCapsTx(tx *sql.Tx, baseline string) error {
	cols := map[string]bool{}
	crows, err := tx.Query(`PRAGMA main.table_info(` + qcol(legacyTablePrefix+"sources") + `)`)
	if err != nil {
		return err
	}
	for crows.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt sql.NullString
		if err := crows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			crows.Close()
			return err
		}
		cols[name] = true
	}
	crows.Close()
	if err := crows.Err(); err != nil {
		return err
	}
	repoExpr := `CASE WHEN docker_cap=1 THEN 'docker.io' WHEN ghcr_cap=1 THEN 'ghcr.io' ELSE '' END`
	if cols["repo_host"] {
		repoExpr = `COALESCE(repo_host,'')`
	}
	prefixExpr := "0"
	if cols["ghcr_prefix"] {
		prefixExpr = "COALESCE(ghcr_prefix,0)"
	}
	regCapExpr := "-1"
	if cols["registry_cap"] {
		regCapExpr = "COALESCE(registry_cap,-1)"
	}
	regPathExpr := "''"
	if cols["registry_path_mode"] {
		regPathExpr = "COALESCE(registry_path_mode,'')"
	}
	regErrExpr := "''"
	if cols["registry_probe_error"] {
		regErrExpr = "COALESCE(registry_probe_error,'')"
	}
	q := fmt.Sprintf(`SELECT id, %s, COALESCE(docker_cap,-1), COALESCE(ghcr_cap,-1),
		%s, %s, %s, %s FROM main.%s ORDER BY id`, repoExpr, prefixExpr, regCapExpr, regPathExpr, regErrExpr, qcol(legacyTablePrefix+"sources"))
	type row struct {
		id       int64
		repoHost string
		docker   int
		ghcr     int
		prefix   int
		regCap   int
		regPath  string
		regErr   string
	}
	rows, err := tx.Query(q)
	if err != nil {
		return err
	}
	var src []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.repoHost, &r.docker, &r.ghcr, &r.prefix, &r.regCap, &r.regPath, &r.regErr); err != nil {
			rows.Close()
			return err
		}
		if r.docker < -1 || r.docker > 1 {
			rows.Close()
			return fmt.Errorf("source_id=%d docker_cap=%d 超出 1/0/-1，3.5.14 拒绝迁移", r.id, r.docker)
		}
		if r.ghcr < -1 || r.ghcr > 1 {
			rows.Close()
			return fmt.Errorf("source_id=%d ghcr_cap=%d 超出 1/0/-1，3.5.14 拒绝迁移", r.id, r.ghcr)
		}
		src = append(src, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	ins := `INSERT INTO source_host_caps
		(source_id,host,enabled,last_verdict,effective_status,registry_path_mode,registry_prefix,diagnostics)
		VALUES(?,?,?,?,?,?,?,?)`
	for _, r := range src {
		repoHost := r.repoHost
		if repoHost != "" {
			norm, err := registryhost.Check(repoHost)
			if err != nil {
				return fmt.Errorf("source_id=%d repo_host=%q 未通过 Registry Host 校验: %w", r.id, repoHost, err)
			}
			repoHost = norm
		}
		for _, h := range []struct {
			host string
			cap  int
			path string
			pre  int
		}{
			{"docker.io", r.docker, "native", 0},
			{"ghcr.io", r.ghcr, "native", r.prefix},
		} {
			last, effective := store.VerdictForCap(h.cap)
			mode := h.path
			if effective != store.HostStatusSupported {
				mode = ""
			}
			if _, err := tx.Exec(ins, r.id, h.host, 1, last, effective, mode, h.pre, ""); err != nil {
				return err
			}
		}
		if repoHost != "" && repoHost != "docker.io" && repoHost != "ghcr.io" {
			last, effective := store.VerdictForCap(r.regCap)
			mode := r.regPath
			if effective != store.HostStatusSupported || (mode != store.PathNative && mode != store.PathHostPrefix) {
				effective = store.HostStatusUnknown
				mode = ""
			}
			if _, err := tx.Exec(ins, r.id, repoHost, 1, last, effective, mode, 0, r.regErr); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *migrationPlan) backfillPoliciesTx(tx *sql.Tx) error {
	now := time.Now().Unix()

	// 1. 旧库已有策略：先按原 source_id 重绑定到该 Node 的每个 Endpoint。
	var oldTable int
	if err := tx.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?`,
		legacyTablePrefix+"source_realm_policy").Scan(&oldTable); err != nil {
		return fmt.Errorf("检查旧库 source_realm_policy: %w", err)
	}
	if oldTable > 0 {
		rows, err := tx.Query(`SELECT source_id, host, primary_realm, extra_realms, policy_gen, updated_at
			FROM main.` + qcol(legacyTablePrefix+"source_realm_policy") + ` ORDER BY source_id, host`)
		if err != nil {
			return fmt.Errorf("读取旧库 source_realm_policy: %w", err)
		}
		type oldPolicy struct {
			sourceID             int64
			host, primary, extra string
			policyGen, updatedAt int64
		}
		var old []oldPolicy
		for rows.Next() {
			var o oldPolicy
			if err := rows.Scan(&o.sourceID, &o.host, &o.primary, &o.extra, &o.policyGen, &o.updatedAt); err != nil {
				rows.Close()
				return err
			}
			old = append(old, o)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		for _, o := range old {
			if o.host == "" {
				continue
			}
			ids, err := endpointIDsTx(tx, o.sourceID)
			if err != nil {
				return err
			}
			if len(ids) == 0 {
				p.PolicyGaps = append(p.PolicyGaps, PolicyGap{
					SourceID: o.sourceID, Host: o.host,
					Reason: "Node 没有 Endpoint，无法绑定 Realm 策略",
				})
				continue
			}
			for _, endpointID := range ids {
				if _, err := tx.Exec(`INSERT INTO source_realm_policy
(endpoint_id, host, primary_realm, extra_realms, policy_gen, updated_at)
VALUES(?,?,?,?,?,?)
ON CONFLICT(endpoint_id, host) DO UPDATE SET
  primary_realm=excluded.primary_realm,
  extra_realms=excluded.extra_realms,
  policy_gen=excluded.policy_gen,
  updated_at=excluded.updated_at`,
					endpointID, o.host, o.primary, o.extra, o.policyGen, o.updatedAt); err != nil {
					return fmt.Errorf("复制 source_id=%d host=%s 到 endpoint=%d: %w", o.sourceID, o.host, endpointID, err)
				}
				p.PolicyRows++
				if p.PolicyRows == 1 && backfillPolicyHook != nil {
					if err := backfillPolicyHook(); err != nil {
						return err
					}
				}
			}
		}
	}

	// 2. 旧库没有策略（或个别 Host 缺行）：从权威 Host 能力行种子化。
	rows, err := tx.Query(`SELECT s.id, s.base_url, c.host
		FROM source_host_caps c
		JOIN sources s ON s.id=c.source_id
		WHERE c.host<>''
		  AND NOT EXISTS (SELECT 1 FROM source_realm_policy p
		                  JOIN source_endpoints e ON e.id=p.endpoint_id
		                  WHERE e.node_id=c.source_id AND p.host=c.host)
		ORDER BY s.id, c.host`)
	if err != nil {
		return err
	}
	type sourceRow struct {
		id      int64
		baseURL string
		host    string
	}
	var srcs []sourceRow
	for rows.Next() {
		var s sourceRow
		if err := rows.Scan(&s.id, &s.baseURL, &s.host); err != nil {
			rows.Close()
			return err
		}
		srcs = append(srcs, s)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	for _, s := range srcs {
		if s.host == "" {
			continue
		}
		ids, err := endpointIDsTx(tx, s.id)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			p.PolicyGaps = append(p.PolicyGaps, PolicyGap{
				SourceID: s.id, Host: s.host, BaseURL: s.baseURL,
				Reason: "Node 没有 Endpoint，无法绑定 Realm 策略",
			})
			continue
		}
		primary, extra, ok := store.SeedPolicyForSource(s.baseURL, s.host, false)
		if !ok {
			p.PolicyGaps = append(p.PolicyGaps, PolicyGap{
				SourceID: s.id, Host: s.host, BaseURL: s.baseURL,
				Reason: "Host 无内置 Realm，且不能安全猜测 BaseURL origin",
			})
			if _, err := tx.Exec(`UPDATE source_host_caps SET enabled=0 WHERE source_id=? AND host=?`, s.id, s.host); err != nil {
				return fmt.Errorf("停用无策略 source_id=%d host=%s: %w", s.id, s.host, err)
			}
			continue
		}
		extraJSON, err := json.Marshal(extra)
		if err != nil {
			return err
		}
		for _, endpointID := range ids {
			if _, err := tx.Exec(`INSERT INTO source_realm_policy
(endpoint_id, host, primary_realm, extra_realms, policy_gen, updated_at)
VALUES(?,?,?,?,1,?)`, endpointID, s.host, primary, string(extraJSON), now); err != nil {
				return fmt.Errorf("seed source_id=%d host=%s endpoint=%d: %w", s.id, s.host, endpointID, err)
			}
			p.PolicyRows++
			if p.PolicyRows == 1 && backfillPolicyHook != nil {
				if err := backfillPolicyHook(); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// rebuildSequencesTx 用高水位重建 sqlite_sequence：
//
//	seq_new = max(seq_old, max(id)_new)
//
// 重命名后旧序列行的名字已经是 mlold_*；先读出来再按 Canonical 表名写回。
func rebuildSequencesTx(tx *sql.Tx, p *migrationPlan) error {
	rows, err := tx.Query(`SELECT name FROM sqlite_master
		WHERE type='table' AND sql LIKE '%AUTOINCREMENT%' AND substr(name,1,6) <> 'mlold_'`)
	if err != nil {
		return err
	}
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return err
		}
		names = append(names, n)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	sort.Strings(names)

	oldSeq := map[string]int64{}
	var hasSeq int
	if err := tx.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='sqlite_sequence'`).Scan(&hasSeq); err != nil {
		return fmt.Errorf("探测 sqlite_sequence: %w", err)
	}
	if hasSeq > 0 {
		srows, err := tx.Query(`SELECT name, seq FROM sqlite_sequence`)
		if err != nil {
			return fmt.Errorf("读旧序列: %w", err)
		}
		for srows.Next() {
			var n string
			var seq int64
			if err := srows.Scan(&n, &seq); err != nil {
				srows.Close()
				return err
			}
			if strings.HasPrefix(n, legacyTablePrefix) {
				oldSeq[strings.TrimPrefix(n, legacyTablePrefix)] = seq
			}
		}
		srows.Close()
		if err := srows.Err(); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM sqlite_sequence`); err != nil {
			return err
		}
	}
	for _, n := range names {
		var max sql.NullInt64
		if err := tx.QueryRow(`SELECT max(id) FROM main.` + qcol(n)).Scan(&max); err != nil {
			return err
		}
		var seq int64
		if max.Valid {
			seq = max.Int64
		}
		if o, ok := oldSeq[n]; ok && o > seq {
			seq = o
		}
		if seq == 0 {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO sqlite_sequence(name,seq) VALUES(?,?)`, n, seq); err != nil {
			return fmt.Errorf("重建 %s 的 sqlite_sequence: %w", n, err)
		}
	}
	return nil
}

// refreshTableContentHashTx 在有意改写某张表后重算其内容 hash，保持提交前
// 校验仍然有效（对比：直接把表标 Mutated 会让该表完全跳过校验）。
func refreshTableContentHashTx(tx *sql.Tx, p *migrationPlan, name string) error {
	for _, t := range p.Tables {
		if t.Name != name || len(t.EquivCols) == 0 {
			continue
		}
		h, err := hashRows(tx, "main", t.Name, strings.Join(t.EquivCols, ","), len(t.EquivCols), t.KeyCols)
		if err != nil {
			return fmt.Errorf("重算 %s 内容 hash: %w", name, err)
		}
		t.ContentHash = h
	}
	return nil
}

// verifyDataTx 校验逐表行数/内容 hash/主键唯一性/序列高水位。
func verifyDataTx(tx *sql.Tx, p *migrationPlan) error {
	for _, t := range p.Tables {
		var total int64
		if err := tx.QueryRow(`SELECT count(*) FROM main.` + qcol(t.Name)).Scan(&total); err != nil {
			return err
		}
		if !t.Mutated {
			if total != t.Count {
				return fmt.Errorf("表 %s 提交前行数=%d，期望=%d", t.Name, total, t.Count)
			}
			if len(t.EquivCols) > 0 {
				h, err := hashRows(tx, "main", t.Name, strings.Join(t.EquivCols, ","), len(t.EquivCols), t.KeyCols)
				if err != nil {
					return fmt.Errorf("重算 %s 内容 hash: %w", t.Name, err)
				}
				if h != t.ContentHash {
					return fmt.Errorf("表 %s 提交前内容 hash 漂移：%s != %s", t.Name, h, t.ContentHash)
				}
			}
		}
		// 主键/唯一身份：行数必须等于 DISTINCT 主键数。
		var uniq int64
		if err := tx.QueryRow(`SELECT count(*) FROM (SELECT DISTINCT ` + quoteList(t.KeyCols) + ` FROM main.` + qcol(t.Name) + `)`).Scan(&uniq); err != nil {
			return fmt.Errorf("检查 %s 主键唯一性: %w", t.Name, err)
		}
		if uniq != total {
			return fmt.Errorf("表 %s 主键不唯一：行数=%d 唯一键=%d", t.Name, total, uniq)
		}
		// AUTOINCREMENT 高水位不得低于现存最大 id。
		var auto int
		if err := tx.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name=? AND sql LIKE '%AUTOINCREMENT%'`, t.Name).Scan(&auto); err != nil {
			return err
		}
		if auto > 0 && containsString(t.KeyCols, "id") {
			var maxID sql.NullInt64
			if err := tx.QueryRow(`SELECT max(id) FROM main.` + qcol(t.Name)).Scan(&maxID); err != nil {
				return err
			}
			var seq int64
			if err := tx.QueryRow(`SELECT seq FROM sqlite_sequence WHERE name=?`, t.Name).Scan(&seq); err != nil {
				if !errors.Is(err, sql.ErrNoRows) {
					return err
				}
			}
			if maxID.Valid && seq < maxID.Int64 {
				return fmt.Errorf("表 %s 序列回退：seq=%d < max(id)=%d", t.Name, seq, maxID.Int64)
			}
		}
	}
	return nil
}

func checkForeignKeysTx(tx *sql.Tx) error {
	rows, err := tx.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		return fmt.Errorf("foreign_key_check: %w", err)
	}
	defer rows.Close()
	if rows.Next() {
		var table, parent, fkid string
		var rowid sql.NullInt64
		if err := rows.Scan(&table, &rowid, &parent, &fkid); err != nil {
			return fmt.Errorf("读取 foreign_key_check 结果: %w", err)
		}
		return fmt.Errorf("foreign_key_check 发现孤儿记录: table=%s rowid=%v parent=%s fkid=%s", table, rowid, parent, fkid)
	}
	return rows.Err()
}

func checkIntegrityTx(tx *sql.Tx) error {
	var ok string
	if err := tx.QueryRow(`PRAGMA integrity_check`).Scan(&ok); err != nil {
		return fmt.Errorf("integrity_check: %w", err)
	}
	if ok != "ok" {
		return fmt.Errorf("integrity_check: %s", ok)
	}
	return nil
}

func dropLegacyTables(tx *sql.Tx) error {
	rows, err := tx.Query(`SELECT name FROM sqlite_master
		WHERE type='table' AND substr(name,1,6) = 'mlold_' ORDER BY name`)
	if err != nil {
		return err
	}
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return err
		}
		names = append(names, n)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, n := range names {
		if _, err := tx.Exec(`DROP TABLE main.` + qcol(n)); err != nil {
			return fmt.Errorf("删除旧表 %s: %w", n, err)
		}
	}
	var left int
	if err := tx.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND substr(name,1,6) = 'mlold_'`).Scan(&left); err != nil {
		return err
	}
	if left != 0 {
		return fmt.Errorf("提交前仍残留 %d 张 mlold_* 表", left)
	}
	return nil
}

// finalizeSchemaTx 校验提交前的最终结构、schema_meta 单行和版本/基线。
func finalizeSchemaTx(tx *sql.Tx, expectedBaseline string) error {
	h, err := schema.HashTx(tx)
	if err != nil {
		return err
	}
	if h != schema.CanonicalSchemaHash {
		return fmt.Errorf("迁移后结构 hash=%s 与冻结 Canonical hash=%s 不一致；拒绝提交", h, schema.CanonicalSchemaHash)
	}
	if _, err := tx.Exec(`UPDATE schema_meta SET schema_hash=? WHERE id=1`, h); err != nil {
		return fmt.Errorf("更新 schema_meta.schema_hash: %w", err)
	}
	var n int
	if err := tx.QueryRow(`SELECT count(*) FROM schema_meta`).Scan(&n); err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("schema_meta 必须恰好一行，实际 %d 行", n)
	}
	var ver, hash, bl string
	if err := tx.QueryRow(`SELECT schema_version,schema_hash,baseline_version FROM schema_meta`).Scan(&ver, &hash, &bl); err != nil {
		return err
	}
	if ver != schema.Version {
		return fmt.Errorf("schema_meta.schema_version=%q，期望 %q", ver, schema.Version)
	}
	if hash != schema.CanonicalSchemaHash {
		return fmt.Errorf("schema_meta.schema_hash=%s，期望 %s", hash, schema.CanonicalSchemaHash)
	}
	if bl != expectedBaseline {
		return fmt.Errorf("schema_meta.baseline_version=%q，期望 %q", bl, expectedBaseline)
	}
	return nil
}

// tableCounts 统计全部 Canonical 用户表行数，用于 JSON 报告。
func tableCounts(db *sql.DB) (map[string]int64, error) {
	names, err := tableNames(db, "main")
	if err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(names))
	ordered := make([]string, 0, len(names))
	for n := range names {
		ordered = append(ordered, n)
	}
	sort.Strings(ordered)
	for _, n := range ordered {
		var c int64
		if err := db.QueryRow(`SELECT count(*) FROM main.` + qcol(n)).Scan(&c); err != nil {
			return nil, err
		}
		out[n] = c
	}
	return out, nil
}

// columnsTx / primaryKeyTx 是事务内版本：迁移期间结构尚未提交，只能通过 tx 读。
func columnsTx(tx *sql.Tx, table string) ([]string, error) {
	rows, err := tx.Query(`PRAGMA main.table_info(` + qcol(table) + `)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

func primaryKeyTx(tx *sql.Tx, table string) ([]string, error) {
	rows, err := tx.Query(`PRAGMA main.table_info(` + qcol(table) + `)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type pkCol struct {
		seq  int
		name string
	}
	var cols []pkCol
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		if pk > 0 {
			cols = append(cols, pkCol{pk, name})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(cols, func(i, j int) bool { return cols[i].seq < cols[j].seq })
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = c.name
	}
	return out, nil
}
