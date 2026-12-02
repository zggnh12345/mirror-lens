// db-migrate 是 Mirror Lens 的离线数据库搬迁工具。
//
// 它只读打开旧库，新建 Canonical 目标库，按明确映射复制数据并校验。
// 运行时不会调用这里的任何逻辑；服务启动只接受带 schema_meta 的 Canonical 库。
package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/zggnh12345/mirror-lens/internal/registryhost"
	"github.com/zggnh12345/mirror-lens/internal/store"
	"github.com/zggnh12345/mirror-lens/internal/store/schema"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	// ML_MIGRATE_FAULT 仅供 11b 验收：在真实备份库上确定性注入四个
	// 迁移阶段的失败，验证失败后不留半成品。不设置时所有 hook 保持 nil，
	// 生产路径完全不受影响（v1.6 §2.4）。
	if f := os.Getenv("ML_MIGRATE_FAULT"); f != "" {
		switch f {
		case "copy":
			copyAllHook = func() error { return errors.New("fault injection: copy 完成后失败") }
		case "policy":
			backfillPolicyHook = func() error { return errors.New("fault injection: backfill 写入后失败") }
		case "verify":
			targetVerifyHook = func(*sql.DB) error { return errors.New("fault injection: finalize 前失败") }
		case "publish":
			targetPublishHook = func() error { return errors.New("fault injection: publish 失败") }
		default:
			fmt.Fprintf(os.Stderr, "db-migrate: 未知 ML_MIGRATE_FAULT=%q\n", f)
			os.Exit(2)
		}
	}
	var err error
	switch os.Args[1] {
	case "migrate":
		err = runMigrate(os.Args[2:])
	case "verify":
		err = runVerify(os.Args[2:])
	case "inspect":
		err = runInspect(os.Args[2:])
	case "init":
		err = runInit(os.Args[2:])
	case "checkpoint":
		err = runCheckpoint(os.Args[2:])
	case "upgrade356":
		err = runUpgrade356(os.Args[2:])
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "db-migrate:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `用法:
  db-migrate init       --out 新库 [--baseline fresh]
  db-migrate checkpoint --db 副本数据库
  db-migrate migrate    --in 旧库 --out 新库 --baseline 3.4.6|3.5.4|3.5.5|3.5.7|3.5.11|3.5.14
  db-migrate upgrade356 --in 3.5.6库 --out 新库
  db-migrate verify     --db 数据库
  db-migrate inspect    --db 数据库

迁移前必须停服务，并确保旧库没有未合并的 -wal。工具会拒绝覆盖已存在的目标文件。
migrate 的输入库必须匹配已冻结的 3.4.6/3.5.4/3.5.5/3.5.7/3.5.11/3.5.14 Schema 指纹；--force-baseline 不再绕过结构校验。
upgrade356 要求源库为 3.5.6 Canonical（结构 hash 已等于 3.5.7 Canonical），只改版本标签。`)
	os.Exit(2)
}

func runCheckpoint(args []string) error {
	fs := flag.NewFlagSet("checkpoint", flag.ContinueOnError)
	path := fs.String("db", "", "数据库路径（会写 WAL，仅用于副本）")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *path == "" {
		return errors.New("checkpoint 需要 --db")
	}
	db, err := sql.Open("sqlite", "file:"+*path+"?mode=rw")
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var busy, logFrames, checkpointed int
	if err := db.QueryRow("PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &logFrames, &checkpointed); err != nil {
		return err
	}
	if busy != 0 {
		return fmt.Errorf("wal_checkpoint 被占用：busy=%d", busy)
	}
	fmt.Printf("checkpoint ok: %s frames=%d checkpointed=%d\n", *path, logFrames, checkpointed)
	return nil
}

func runInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	out := fs.String("out", "", "新数据库路径")
	baseline := fs.String("baseline", "fresh", "baseline 审计标识")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *out == "" {
		return errors.New("init 需要 --out")
	}
	if _, err := os.Stat(*out); err == nil {
		return fmt.Errorf("目标已存在，拒绝覆盖: %s", *out)
	} else if !os.IsNotExist(err) {
		return err
	}
	db, err := sql.Open("sqlite", "file:"+*out+"?mode=rwc")
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := schema.EnsureFresh(db, *baseline); err != nil {
		return err
	}
	if _, err := schema.Verify(db); err != nil {
		return err
	}
	h, err := schema.Hash(db)
	if err != nil {
		return err
	}
	fmt.Printf("created %s schema_version=%s schema_hash=%s baseline=%s\n", *out, schema.Version, h, *baseline)
	return nil
}

func runMigrate(args []string) error {
	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	in := fs.String("in", "", "旧数据库路径（只读）")
	out := fs.String("out", "", "新数据库路径")
	baseline := fs.String("baseline", "", "旧库版本标识，例如 3.4.6 / 3.5.4 / 3.5.5")
	force := fs.Bool("force-baseline", false, "已废弃；不再绕过输入 Schema 指纹校验")
	policyReport := fs.String("policy-report", "", "可选：把 source_realm_policy 缺失报告写入该 JSON 文件")
	if err := fs.Parse(args); err != nil {
		return err
	}
	_ = force // 保留参数以拒绝旧脚本的“绕过”期待，但绝不改变校验路径。
	if *in == "" || *out == "" || *baseline == "" {
		return errors.New("migrate 需要 --in、--out、--baseline")
	}
	// 3.5.3 的 docker_cap=1 + repo_host='' 记录没有可恢复的身份事实。
	// 这条拒绝必须先于任何输入/输出操作，且 --force-baseline 不能绕过。
	if *baseline == "3.5.3" {
		return errors.New("3.5.3 是不支持的输入版本：缺少独立身份快照，docker_cap=1 且 repo_host='' 的 34 条记录会被静默归为无归属；--force-baseline 不能绕过")
	}
	if expected, ok := inputFingerprint(*baseline); !ok {
		return fmt.Errorf("未识别的 baseline %q；只接受已冻结 Schema 指纹的 3.4.6 / 3.5.4 / 3.5.5 / 3.5.7", *baseline)
	} else if expected == "" {
		return fmt.Errorf("baseline %q 的 Schema 指纹尚未冻结", *baseline)
	}
	if _, err := os.Stat(*out); err == nil {
		return fmt.Errorf("目标已存在，拒绝覆盖: %s", *out)
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := rejectDirtySidecars(*in); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		return err
	}

	src, err := sql.Open("sqlite", "file:"+*in+"?mode=ro&_pragma=query_only(1)")
	if err != nil {
		return err
	}
	defer src.Close()
	src.SetMaxOpenConns(1)
	if err := src.Ping(); err != nil {
		return fmt.Errorf("打开旧库: %w", err)
	}
	// 旧库只读：显式再开一次 query_only，并在整个搬迁期间保持该连接。
	if _, err := src.Exec("PRAGMA query_only=ON"); err != nil {
		return err
	}
	actualFingerprint, err := schema.Hash(src)
	if err != nil {
		return fmt.Errorf("计算输入 Schema 指纹: %w", err)
	}
	expectedFingerprint, _ := inputFingerprint(*baseline)
	if actualFingerprint != expectedFingerprint {
		return fmt.Errorf("输入 Schema 指纹不匹配 baseline=%s：实际=%s，期望=%s；拒绝迁移未知结构（--force-baseline 不能绕过）",
			*baseline, actualFingerprint, expectedFingerprint)
	}
	hostMap, err := validateRegistryHosts(src, *baseline)
	if err != nil {
		return err
	}

	// 3.5.5 源库需要读取并保留其真实 baseline_version，不能让 EnsureFresh 的默认值覆盖。
	// 用指针区分“非 3.5.5 路径没有源值”（nil）和“3.5.5 源值就是空字符串”（非 nil 指向 ""）。
	var srcBaselineVersion *string
	if *baseline == "3.5.5" || *baseline == "3.5.7" {
		srcMeta, err := readMetaRaw(src)
		if err != nil {
			return fmt.Errorf("读取 %s 源元数据: %w", *baseline, err)
		}
		if srcMeta.SchemaVersion != *baseline {
			return fmt.Errorf("%s 升级要求源 schema_version=%s，实际 %q", *baseline, *baseline, srcMeta.SchemaVersion)
		}
		v := srcMeta.BaselineVersion
		srcBaselineVersion = &v
	}

	tmp := fmt.Sprintf("%s.tmp-%d", *out, os.Getpid())
	_ = os.Remove(tmp)
	target, err := sql.Open("sqlite", "file:"+tmp+"?mode=rwc")
	if err != nil {
		return err
	}
	defer func() {
		target.Close()
		// 无论成功或失败都清掉 staging 及其 sidecar：失败不留半成品，
		// 成功时兜底 publishNoClobber 收尾删除 staging 的漏网情形。
		_ = removeSQLiteSidecars(tmp)
		_ = os.Remove(tmp)
	}()
	target.SetMaxOpenConns(1)
	if _, err := target.Exec("PRAGMA foreign_keys=OFF"); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "step: canonical ddl")
	if err := schema.EnsureFresh(target, *baseline); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "step: attach")
	if _, err := target.Exec("ATTACH DATABASE ? AS src", "file:"+*in+"?mode=ro"); err != nil {
		return fmt.Errorf("只读挂载旧库: %w", err)
	}
	fmt.Fprintln(os.Stderr, "step: attached")
	defer target.Exec("DETACH DATABASE src")

	plan, err := buildPlan(target, src, *baseline, hostMap)
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "step: plan", len(plan.Tables))
	if err := plan.validate(); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "step: copy")
	if err := copyAll(target, plan); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "step: endpoints")
	if err := backfillEndpoints(target); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "step: host-caps")
	// 3.5.14 起的 source_host_caps 已经是权威数据（3.5.26 与 3.5.17
	// Canonical 同构），不再从旧能力列重推；但 source_realm_policy 因
	// 3.5.27 改为 Endpoint 归属，所有基线都必须重绑定。
	if *baseline != "3.5.14" && *baseline != "3.5.26" {
		if err := backfillHostCaps(target, *baseline); err != nil {
			return err
		}
	}
	fmt.Fprintln(os.Stderr, "step: policy")
	if err := plan.backfillPolicies(target, src); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "step: trusted-mappings")
	if err := backfillTrustedMappings(target); err != nil {
		return err
	}
	// copyAll 的 Counts 是回填前的快照；这两张表在回填后行数会变，报告必须
	// 反映最终库，否则会把 194 行误报成 40 行。
	for _, t := range []string{"source_host_caps", "source_realm_policy", "trusted_mapping_generation"} {
		var n int64
		if err := target.QueryRow(`SELECT count(*) FROM "` + t + `"`).Scan(&n); err != nil {
			return fmt.Errorf("统计回填后 %s: %w", t, err)
		}
		plan.Counts[t] = n
	}
	fmt.Fprintln(os.Stderr, "step: sequences")
	if err := rebuildSequences(target, plan); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "step: fk")
	if _, err := target.Exec("PRAGMA foreign_keys=ON"); err != nil {
		return err
	}
	if err := checkIntegrity(target); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "step: hash")
	h, err := schema.Hash(target)
	if err != nil {
		return err
	}
	// 实际输出结构必须等于冻结的 Canonical 哈希，而不只是与 schema_meta 自洽。
	if err := requireCanonicalOutputHash(h); err != nil {
		return err
	}
	if err := finalizeTargetMeta(target, h, srcBaselineVersion); err != nil {
		return err
	}
	if _, err := schema.Verify(target); err != nil {
		return fmt.Errorf("迁移后校验失败: %w", err)
	}
	if targetVerifyHook != nil {
		if err := targetVerifyHook(target); err != nil {
			return err
		}
	}
	if err := target.Close(); err != nil {
		return err
	}
	if err := removeSQLiteSidecars(tmp); err != nil {
		return fmt.Errorf("清理 staging sidecar: %w", err)
	}
	if err := publishNoClobber(tmp, *out); err != nil {
		if errors.Is(err, errPublishedButCleanupFailed) {
			// 硬链接已建立，目标已发布；收尾失败不能反转迁移结果。
			fmt.Fprintf(os.Stderr, "警告: %v\n", err)
		} else {
			return err
		}
	}
	report := map[string]any{
		"ok": true, "baseline": *baseline, "schema_hash": h,
		"tables": plan.Counts, "skipped": plan.Skipped,
		"policy_rows": plan.PolicyRows, "policy_gaps": plan.PolicyGaps,
	}
	b, _ := json.MarshalIndent(report, "", "  ")
	if *policyReport != "" {
		if err := writePolicyReport(*policyReport, b); err != nil {
			// 目标库已发布，报告写失败不能反转迁移结果，降级为警告。
			fmt.Fprintf(os.Stderr, "警告: 策略报告写入失败（目标库已发布）: %v\n", err)
		}
	}
	fmt.Println(string(b))
	return nil
}

// readMetaRaw 读取 schema_meta 的当前值，不强制目标版本；用于读取尚未升级的源库元数据。
func readMetaRaw(db *sql.DB) (schema.Meta, error) {
	var m schema.Meta
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM schema_meta`).Scan(&n); err != nil {
		return m, fmt.Errorf("数据库缺少 schema_meta: %w", err)
	}
	if n != 1 {
		return m, fmt.Errorf("schema_meta 必须恰好一行，实际 %d 行", n)
	}
	if err := db.QueryRow(`SELECT schema_version, schema_hash, baseline_version, applied_at FROM schema_meta`).
		Scan(&m.SchemaVersion, &m.SchemaHash, &m.BaselineVersion, &m.AppliedAt); err != nil {
		return m, fmt.Errorf("读取 schema_meta: %w", err)
	}
	return m, nil
}

// finalizeTargetMeta 写入升级后的 schema_meta。
// srcBaseline 为 nil 时（3.4.6/3.5.4 路径）只刷新 schema_hash/applied_at，
// 保留 EnsureFresh 写入的 baseline_version；
// 非 nil 时（3.5.5 路径）用源库真实 baseline_version 显式覆盖，
// 空字符串也是合法源值，必须原样写入。
func finalizeTargetMeta(target *sql.DB, h string, srcBaseline *string) error {
	if srcBaseline == nil {
		_, err := target.Exec(`UPDATE schema_meta SET schema_hash=?, applied_at=? WHERE schema_version=?`,
			h, time.Now().Unix(), schema.Version)
		return err
	}
	_, err := target.Exec(`UPDATE schema_meta SET schema_version=?, schema_hash=?, baseline_version=?, applied_at=? WHERE id=1`,
		schema.Version, h, *srcBaseline, time.Now().Unix())
	return err
}

// requireCanonicalOutputHash 校验输出库的实际结构哈希必须等于冻结的 Canonical 哈希。
// 仅自洽校验（实际哈希 == schema_meta.schema_hash）不能证明输出符合冻结的 3.5.7 结构。
func requireCanonicalOutputHash(h string) error {
	if h != schema.CanonicalSchemaHash {
		return fmt.Errorf("输出结构 hash=%s 与冻结的 Canonical hash=%s 不一致；拒绝发布", h, schema.CanonicalSchemaHash)
	}
	return nil
}

// legacy357SchemaHash 是 3.5.7 Canonical DDL 的冻结结构指纹。
// upgrade356 只把 3.5.6 标签改成 3.5.7；它不能写成当前 3.5.11 的 hash，
// 否则会把没有 source_realm_policy 的库伪装成新结构。
const legacy357SchemaHash = "7b984881e7875f712b9a71162cc9d3615690efe42a6f5db1185c1e5138e8f51e"

// requireLegacy357MetadataHash 校验 3.5.6 源元数据中声明的 3.5.7 结构哈希。
func requireLegacy357MetadataHash(h string) error {
	if h != legacy357SchemaHash {
		return fmt.Errorf("源元数据 schema_hash=%s 与 3.5.7 hash=%s 不一致；拒绝升级", h, legacy357SchemaHash)
	}
	return nil
}

// copyFileWriteHook 是仅供测试的复制中断注入点；生产为 nil。
// 设置后，copyFile 每次最多写入 4 KiB，并在每次写入后调用钩子，
// 使测试能确定性触发“发生部分写入后失败”。
var copyFileWriteHook func(written int64) error

// targetVerifyHook / targetPublishHook / upgradeCommitHook 是仅供测试的
// 故障注入点；生产均为 nil。它们分别覆盖校验、发布和事务提交阶段，
// 让清理路径可以在不破坏生产逻辑的前提下被确定性验证。
var (
	targetVerifyHook   func(*sql.DB) error
	targetPublishHook  func() error
	upgradeCommitHook  func(*sql.Tx) error
	copyAllHook        func() error // copy 完成后、backfill 前
	backfillPolicyHook func() error // backfill 写入第一行后
)

type copyHookWriter struct {
	dst     io.Writer
	written int64
}

func (w *copyHookWriter) Write(p []byte) (int, error) {
	written := 0
	for written < len(p) {
		chunk := p[written:]
		if len(chunk) > 4096 {
			chunk = chunk[:4096]
		}
		n, err := w.dst.Write(chunk)
		if n > 0 {
			written += n
			w.written += int64(n)
		}
		if err != nil {
			return written, err
		}
		if n == 0 {
			return written, io.ErrShortWrite
		}
		if copyFileWriteHook != nil {
			if herr := copyFileWriteHook(w.written); herr != nil {
				return written, herr
			}
		}
	}
	return written, nil
}

// copyFile 逐字节复制文件，用于 metadata-only 升级的 staging 拷贝。
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	w := io.Writer(out)
	if copyFileWriteHook != nil {
		w = &copyHookWriter{dst: out}
	}
	if _, err := io.Copy(w, in); err != nil {
		return err
	}
	return out.Sync()
}

// rejectDirtySidecars 明确冻结旧库 sidecar 策略：只要 -wal 或 -shm 非空，
// 就拒绝迁移。离线工具不在一个有活跃/未合并写入的库上“猜”一致性。
func rejectDirtySidecars(path string) error {
	for _, suffix := range []string{"-wal", "-shm"} {
		info, err := os.Stat(path + suffix)
		if err == nil && info.Size() > 0 {
			return fmt.Errorf("旧库存在非空 %s（%d 字节）；请先停服务并在副本上 checkpoint/清理 sidecar", path+suffix, info.Size())
		}
		if err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// removeSQLiteSidecars 只删除 staging 的 WAL/SHM，不触碰源库。
func removeSQLiteSidecars(path string) error {
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.Remove(path + suffix); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func syncFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

func syncDir(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

// errPublishedButCleanupFailed 表示硬链接已建立（目标已发布），只是收尾失败。
// 它不是迁移失败：调用方必须降级为警告，避免出现「已发布却报失败」的过渡态，
// 否则重试会撞 no-clobber 拒绝。
var errPublishedButCleanupFailed = errors.New("目标已发布但收尾失败")

// writePolicyReport 原子写策略报告，避免失败留下半个 JSON 文件。
func writePolicyReport(path string, data []byte) error {
	tmp := fmt.Sprintf("%s.tmp-%d", path, os.Getpid())
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// publishNoClobber 用硬链接完成原子、no-clobber 发布：
// - 目标已存在时 Link 返回 EEXIST，不会覆盖；
// - 同目录临时文件的硬链接与 rename 一样是原子可见的；
// - 发布后再删除临时名，并同步父目录。
// 单纯 os.Stat + os.Rename 存在并发创建目标文件的竞争窗口，不能使用。
func publishNoClobber(tmp, out string) error {
	if targetPublishHook != nil {
		if err := targetPublishHook(); err != nil {
			return err
		}
	}
	if err := syncFile(tmp); err != nil {
		return fmt.Errorf("同步 staging: %w", err)
	}
	if err := os.Link(tmp, out); err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("目标已存在，拒绝覆盖: %s", out)
		}
		return fmt.Errorf("发布迁移结果: %w", err)
	}
	if err := os.Remove(tmp); err != nil {
		return fmt.Errorf("%w: 清理 staging: %v", errPublishedButCleanupFailed, err)
	}
	if err := syncDir(filepath.Dir(out)); err != nil {
		return fmt.Errorf("%w: 同步目标父目录: %v", errPublishedButCleanupFailed, err)
	}
	return nil
}

// runUpgrade356 是 3.5.6 → 3.5.7 的 metadata-only 升级：源库已经是 Canonical 结构
// （hash == schema.CanonicalSchemaHash，仅 schema_version=3.5.6），不涉及 DDL 变化。
// 它只把版本标签从 3.5.6 改为 3.5.7，schema_hash / baseline_version / applied_at 原值保留。
// 升级在 staging 副本上完成，校验通过后才原子替换，失败可完整回滚。
func runUpgrade356(args []string) error {
	fs := flag.NewFlagSet("upgrade356", flag.ContinueOnError)
	in := fs.String("in", "", "3.5.6 Canonical 数据库路径（只读）")
	out := fs.String("out", "", "新数据库路径")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *in == "" || *out == "" {
		return errors.New("upgrade356 需要 --in、--out")
	}
	if _, err := os.Stat(*out); err == nil {
		return fmt.Errorf("目标已存在，拒绝覆盖: %s", *out)
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := rejectDirtySidecars(*in); err != nil {
		return err
	}
	src, err := sql.Open("sqlite", "file:"+*in+"?mode=ro&_pragma=query_only(1)")
	if err != nil {
		return err
	}
	defer src.Close()
	src.SetMaxOpenConns(1)
	if err := src.Ping(); err != nil {
		return fmt.Errorf("打开旧库: %w", err)
	}
	if _, err := src.Exec("PRAGMA query_only=ON"); err != nil {
		return err
	}
	m, err := readMetaRaw(src)
	if err != nil {
		return fmt.Errorf("读取源元数据: %w", err)
	}
	if m.SchemaVersion != "3.5.6" {
		return fmt.Errorf("upgrade356 要求源 schema_version=3.5.6，实际 %q", m.SchemaVersion)
	}
	// 元数据声明的结构哈希必须等于 Canonical；与 VerifyStructure（实际结构）分别验证，不能互相替代。
	if err := requireLegacy357MetadataHash(m.SchemaHash); err != nil {
		return err
	}
	if err := schema.VerifyStructure(src, legacy357SchemaHash); err != nil {
		return fmt.Errorf("源结构不是 Canonical（3.5.7, hash=%s）: %w", legacy357SchemaHash, err)
	}
	tmp := fmt.Sprintf("%s.tmp-%d", *out, os.Getpid())
	_ = os.Remove(tmp)
	// 必须在第一次写 staging 之前注册清理；copyFile 中途失败时也要删掉本次的精确临时路径，
	// 并且无论成功或失败都清掉 staging 的 -wal/-shm。
	defer func() {
		_ = removeSQLiteSidecars(tmp)
		_ = os.Remove(tmp)
	}()
	if err := copyFile(*in, tmp); err != nil {
		return fmt.Errorf("复制源库到 staging: %w", err)
	}
	target, err := sql.Open("sqlite", "file:"+tmp+"?mode=rwc")
	if err != nil {
		return err
	}
	defer target.Close()
	target.SetMaxOpenConns(1)
	if _, err := target.Exec("PRAGMA foreign_keys=OFF"); err != nil {
		return err
	}
	tx, err := target.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE schema_meta SET schema_version='3.5.7' WHERE id=1`); err != nil {
		tx.Rollback()
		return err
	}
	if upgradeCommitHook != nil {
		if err := upgradeCommitHook(tx); err != nil {
			tx.Rollback()
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if _, err := target.Exec("PRAGMA foreign_keys=ON"); err != nil {
		return err
	}
	if err := checkIntegrity(target); err != nil {
		return err
	}
	if err := schema.VerifyStructure(target, legacy357SchemaHash); err != nil {
		return fmt.Errorf("升级后校验失败（3.5.7 结构）: %w", err)
	}
	if targetVerifyHook != nil {
		if err := targetVerifyHook(target); err != nil {
			return err
		}
	}
	if err := target.Close(); err != nil {
		return err
	}
	if err := removeSQLiteSidecars(tmp); err != nil {
		return fmt.Errorf("清理 staging sidecar: %w", err)
	}
	if err := publishNoClobber(tmp, *out); err != nil {
		if errors.Is(err, errPublishedButCleanupFailed) {
			fmt.Fprintf(os.Stderr, "警告: %v\n", err)
		} else {
			return err
		}
	}
	report := map[string]any{
		"ok":                   true,
		"from":                 "3.5.6",
		"to":                   "3.5.7",
		"schema_hash":          m.SchemaHash,
		"baseline_version":     m.BaselineVersion,
		"applied_at_unchanged": m.AppliedAt,
	}
	b, _ := json.MarshalIndent(report, "", "  ")
	fmt.Println(string(b))
	return nil
}

func runVerify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	dbPath := fs.String("db", "", "数据库路径")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dbPath == "" {
		return errors.New("verify 需要 --db")
	}
	db, err := sql.Open("sqlite", "file:"+*dbPath+"?mode=ro&_pragma=query_only(1)")
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	m, err := schema.Verify(db)
	if err != nil {
		return err
	}
	fmt.Printf("ok schema_version=%s baseline=%s hash=%s\n", m.SchemaVersion, m.BaselineVersion, m.SchemaHash)
	return nil
}

func runInspect(args []string) error {
	fs := flag.NewFlagSet("inspect", flag.ContinueOnError)
	dbPath := fs.String("db", "", "数据库路径")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dbPath == "" {
		return errors.New("inspect 需要 --db")
	}
	db, err := sql.Open("sqlite", "file:"+*dbPath+"?mode=ro&_pragma=query_only(1)")
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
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
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, n := range names {
		var c int
		if err := db.QueryRow(`SELECT count(*) FROM "` + strings.ReplaceAll(n, `"`, `""`) + `"`).Scan(&c); err != nil {
			return err
		}
		fmt.Printf("%-30s %d\n", n, c)
	}
	return nil
}

type tablePlan struct {
	Name        string
	SourceName  string
	SourceCols  map[string]bool
	TargetCols  []string
	Exprs       []string
	KeyCols     []string
	KeyExprs    []string
	Count       int64
	ContentHash string
}

type migrationPlan struct {
	Tables     []*tablePlan
	Counts     map[string]int64
	Skipped    []string
	PolicyRows int
	PolicyGaps []PolicyGap
	// Baseline 是本次迁移的输入基线，validate 据此选择列要求。
	Baseline string
}

// PolicyGap 是迁移时无法自动种子化的 Source×Host。它不阻断迁移，
// 但必须出现在报告中，由操作者决定是否补策略。
type PolicyGap struct {
	SourceID int64  `json:"source_id"`
	Host     string `json:"host"`
	BaseURL  string `json:"base_url"`
	Reason   string `json:"reason"`
}

// inputSchemaFingerprints 是真实历史副本的 Schema 指纹。
// 它们由 schema.Hash 生成，包含表、列、主键、索引、触发器和外键定义；不包含业务行。
// 迁移前必须逐字节匹配，--force-baseline 不能绕过。
//
// 这些值必须与 docs/3.5.6-migration-hardening.md / 3.5.7 升级说明中的冻结值一致。
var inputSchemaFingerprints = map[string]string{
	"3.4.6":  "972db548d1eac569aec7ae11d859cdfbcd9114a0ee2dd1217ca085ca5a4d835f",
	"3.5.4":  "4af3f62e273685b10493cafdeb7c6745b8d98d87e017dc1445b42ca66308cffb",
	"3.5.5":  "0842cd1efa4b7330cf53a7f9d98491597481cfcec80d1b5560bf8f9f0ef81170",
	"3.5.7":  "7b984881e7875f712b9a71162cc9d3615690efe42a6f5db1185c1e5138e8f51e",
	"3.5.11": "e39e119719633ea8565bfba60f03f34e525259aa177235f97145bca9569f2611",
	// 3.5.14 是 3.5.17 的直接上游：只新增 F08 三张表，不改既有表语义。
	"3.5.14": "7e5d71a711609eeb3d5e0cc883f1b5163268ff84e904a79370a2af93e0c1e28c",
}

// canonicalSameInputBaselines 是 Canonical 结构与 3.5.17 相同、仅应用版本不同的输入基线。
// 它们单独维护，不进入冻结的历史输入指纹表 inputSchemaFingerprints。
var canonicalSameInputBaselines = map[string]string{
	"3.5.26": "bfc7f2f9e1c1e489c294ac8ee4b7f7d463017e789f14e703ff3e4e6e400bb4ae",
}

func inputFingerprint(baseline string) (string, bool) {
	if h, ok := inputSchemaFingerprints[baseline]; ok {
		return h, true
	}
	if h, ok := canonicalSameInputBaselines[baseline]; ok {
		return h, true
	}
	return "", false
}

func buildPlan(target, src *sql.DB, baseline string, hostMap map[string]string) (*migrationPlan, error) {
	targetTables, err := tableNames(target, "main")
	if err != nil {
		return nil, err
	}
	srcTables, err := tableNames(src, "main")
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
		if name == "schema_meta" || name == "sqlite_sequence" {
			continue
		}
		sourceName := name
		if name == "schema_migrations_audit" {
			// 3.5.4 的历史表名是 schema_migrations；3.4.6 没有该表。
			sourceName = "schema_migrations"
		}
		if !srcTables[sourceName] {
			if name == "schema_migrations_audit" || allowedMissingSourceTable(baseline, name) {
				p.Skipped = append(p.Skipped, name+"（旧库无此表，保留空表）")
				continue
			}
			return nil, fmt.Errorf("baseline=%s 缺少 Canonical 表 %s 的输入来源；拒绝把未知结构当成空库", baseline, name)
		}
		if name == "source_realm_policy" {
			// 3.5.27 策略物理归属改为 (endpoint_id,host)。旧表的 source_id
			// 无法在 copy 时映射到尚未回填的 Endpoint，因此不直接复制，
			// 由 backfillPolicies 在 Endpoint 建好后逐行重绑定。
			p.Skipped = append(p.Skipped, name+"（由 backfillPolicies 按 Endpoint 重绑定）")
			continue
		}
		tcols, err := columns(target, "main", name)
		if err != nil {
			return nil, err
		}
		scols, err := columns(src, "main", sourceName)
		if err != nil {
			return nil, err
		}
		tp := &tablePlan{Name: name, SourceName: sourceName, SourceCols: map[string]bool{}}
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
		keyCols, err := primaryKey(target, "main", name)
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
				return nil, fmt.Errorf("表 %s 的源端缺少主键列 %s；拒绝用 rowid 猜测顺序", name, c)
			}
			tp.KeyExprs = append(tp.KeyExprs, qcol(c))
		}
		p.Tables = append(p.Tables, tp)
	}
	// 旧库中存在但目标没有的非空表必须报错，不能静默丢数据。
	for name := range srcTables {
		if name == "sqlite_sequence" || name == "_writable" {
			continue
		}
		if name == "schema_migrations" && baseline == "3.5.4" {
			// 已由 schema_migrations_audit 专项保留。
			continue
		}
		if !targetTables[name] {
			var n int64
			if err := src.QueryRow(`SELECT count(*) FROM "` + strings.ReplaceAll(name, `"`, `""`) + `"`).Scan(&n); err != nil {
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

func (p *migrationPlan) validate() error {
	for _, t := range p.Tables {
		if t.Name == "sources" {
			// 3.5.14 起 sources 已是 Canonical 形态（14c 已删旧能力列），
			// 3.5.26 与 3.5.17 Canonical 同构，只需「直接复制」而不是旧列映射，
			// 因此不要求 docker_cap/ghcr_cap；3.5.27 新列由 missingTargetExpr 派生。
			if p.Baseline == "3.5.14" || p.Baseline == "3.5.26" {
				for _, c := range []string{"id", "base_url", "github_cap"} {
					if !t.SourceCols[c] {
						return fmt.Errorf("sources 缺少必要列 %s", c)
					}
				}
				continue
			}
			for _, c := range []string{"id", "base_url", "docker_cap", "ghcr_cap", "github_cap"} {
				if !t.SourceCols[c] {
					return fmt.Errorf("sources 缺少必要列 %s；该旧版本需要单独的 V1 映射，不在本工具支持范围", c)
				}
			}
		}
		if t.Name == "checks" && !t.SourceCols["kind"] {
			return fmt.Errorf("checks 缺少 kind；该旧版本需要先执行 V1 的 _v1kind 映射，禁止静默填空")
		}
	}
	return nil
}

// allowedMissingSourceTable 列出各 baseline 明确没有、Canonical 允许以空表补齐的表。
// 3.5.4 不应缺少任何 Canonical 业务表；缺少就拒绝。
func allowedMissingSourceTable(baseline, table string) bool {
	// 3.5.27 Stage A 新表：所有旧库都没有，迁移后由 backfillEndpoints 从 sources.base_url 生成。
	if table == "source_endpoints" {
		return true
	}
	// 所有旧 baseline 都没有策略表；3.5.11 的统一迁移负责 seed/报告。
	if table == "source_realm_policy" {
		return true
	}
	// 3.5.14a 新表：旧库没有，迁移后由 backfillHostCaps 填充。
	if table == "source_host_caps" {
		return true
	}
	// 3.5.17 F08 三张表：所有旧库都没有，迁移后由 backfillTrustedMappings 建 Generation 行。
	switch table {
	case "trusted_source_mappings", "trusted_mapping_generation", "trusted_mapping_audit":
		return true
	}
	// 3.5.17 跨 Registry 副本：旧库没有，只能管理员显式录入，不做事后推断。
	switch table {
	case "trusted_registry_replicas", "trusted_replica_generation", "trusted_replica_audit":
		return true
	}
	if baseline == "3.4.6" {
		switch table {
		case "breaker_state", "registry_host_gen", "registry_host_recovery",
			"source_health_archive", "source_health_scope", "schema_migrations_audit":
			return true
		}
	}
	// 3.5.5 Canonical 业务表已与 3.5.7 完全一致，仅缺 schema_migrations_audit（升级后保持空表）。
	if baseline == "3.5.5" && table == "schema_migrations_audit" {
		return true
	}
	return false
}

// allowedSourceExtra 是源端多余列的显式忽略清单。只允许已经确认没有 Canonical
// 语义的列；任何新出现的多余列都必须先经过人工判断。
func allowedSourceExtra(baseline, table, col string) bool {
	if table == "sources" {
		switch col {
		case "repo_host", "docker_cap", "ghcr_cap", "ghcr_prefix",
			"registry_cap", "registry_path_mode", "registry_probe_at", "registry_probe_error":
			return true
		}
	}
	return baseline == "3.5.4" && table == "sources" && col == "registry_identity_state"
}

// missingTargetExpr 是 3.4.6 缺失目标列的显式默认映射。不是“省略让 SQLite
// 自己填”，而是把默认值写进 copy 的 SELECT，参与逐行内容校验。
//
// 3.4.6 没有 repo_host，但 docker_cap/ghcr_cap 已经表达了源的服务能力：
// docker_cap=1 的 34 条历史记录就是 Docker Hub 镜像源；仅 ghcr_cap=1 的
// 2 条是 GHCR 源；其余保持空串（没有 Registry 归属）。不能统一写空串，
// 否则 Canonical 的 docker/ghcr 候选查询会把它们全部排除。
func missingTargetExpr(baseline, table, col string) (string, bool) {
	// 3.5.27 Stage A 新增列：派生字段不参与迁移内容等价 hash，
	// 由 backfillEndpoints / schema 约束单独验证。
	if table == "sources" {
		switch col {
		case "retired", "merged_into":
			return "0", true
		case "generation":
			return "1", true
		}
	}
	if col == "endpoint_id" {
		return "0", true
	}
	if baseline != "3.4.6" {
		return "", false
	}
	switch table + "." + col {
	case "sources.repo_host":
		return `CASE WHEN "docker_cap" = 1 THEN 'docker.io' WHEN "ghcr_cap" = 1 THEN 'ghcr.io' ELSE '' END`, true
	case "sources.registry_cap":
		return "-1", true
	case "sources.registry_path_mode":
		return "''", true
	case "sources.registry_probe_at":
		return "0", true
	case "sources.registry_probe_error":
		return "''", true
	case "source_events.neutral":
		return "0", true
	}
	return "", false
}

// srcHasDerivedColumn 判断目标列是否为本轮迁移显式派生的新列。
// 这些列在旧库没有对应语义，不参与源/目标逐行内容等价。
func srcHasDerivedColumn(table, col string) bool {
	if table == "sources" {
		switch col {
		case "retired", "merged_into", "generation":
			return true
		}
	}
	return col == "endpoint_id"
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// validateRegistryHosts 对旧库 sources.repo_host 的每个非空值调用
// registryhost.Check。空串是 3.5.4 的合法“无归属”，保持为空。
// 这里不猜测历史 Hub 语义，也不把未知 Host 静默写成空串。
func validateRegistryHosts(db *sql.DB, baseline string) (map[string]string, error) {
	out := map[string]string{}
	// 这里传入的是旧库连接（迁移主流程里是 src 自身，不是 target）；
	// 因此 main 就是旧库，repo_host 仍存在。
	cols, err := columns(db, "main", "sources")
	if err != nil {
		return nil, fmt.Errorf("读取源库 sources 列: %w", err)
	}
	if !containsString(cols, "repo_host") {
		// 3.4.6 没有 repo_host；目标库在 missingTargetExpr 中按能力做显式映射，
		// 不存在需要校验的旧非空 Host。
		return out, nil
	}
	rows, err := db.Query(`SELECT DISTINCT repo_host FROM sources`)
	if err != nil {
		return nil, fmt.Errorf("读取 sources.repo_host: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		if raw == "" {
			continue
		}
		norm, err := registryhost.Check(raw)
		if err != nil {
			return nil, fmt.Errorf("baseline=%s 的 sources.repo_host %q 未通过 Registry Host 校验: %w", baseline, raw, err)
		}
		out[raw] = norm
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func copyAll(db *sql.DB, p *migrationPlan) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, t := range p.Tables {
		srcCount, err := countTable(tx, "src", t.SourceName)
		if err != nil {
			return err
		}
		cols := quoteList(t.TargetCols)
		exprs := strings.Join(t.Exprs, ",")
		q := fmt.Sprintf(`INSERT INTO main."%s" (%s) SELECT %s FROM src."%s"`,
			strings.ReplaceAll(t.Name, `"`, `""`), cols, exprs, strings.ReplaceAll(t.SourceName, `"`, `""`))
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
		srcHash, err := hashRows(tx, "src", t.SourceName, strings.Join(srcExprs, ","), len(srcExprs), t.KeyExprs)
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
		t.Count = dstCount
		p.Counts[t.Name] = dstCount
	}
	if copyAllHook != nil {
		if err := copyAllHook(); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// backfillHostCaps 从旧 sources 能力列生成 source_host_caps。
// 规则与 docs/3.5.14-freeze.md §3.2 一致：
//   - 每个 Source 都生成 docker.io 和 ghcr.io 行；
//   - 原 repo_host 是非 Hub Host 时生成一行 Foreign；
//
// backfillTrustedMappings 为「已配置过能力的每个 Registry Host」建一行
// generation=1。映射本身不从旧结构推断：F08 是显式可信关系，只能管理员
// 录入，迁移不能凭 repo_host 或 probes 猜出一份「看起来可信」的映射。
// backfillEndpoints 是 3.5.27 Stage A 的数据迁移：为每个 Source 从其 base_url
// 生成唯一的 Endpoint，并把历史表行的 endpoint_id 回填到该 Endpoint。
// 单 Endpoint 场景下这与旧行为等价；多 Endpoint 选择在后续阶段接入。
func backfillEndpoints(db *sql.DB) error {
	rows, err := db.Query(`SELECT id, base_url FROM sources ORDER BY id`)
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
		u, err := url.Parse(r.url)
		if err != nil || u.Host == "" {
			return fmt.Errorf("source %d 的 base_url 无法解析: %q", r.id, r.url)
		}
		scheme := strings.ToLower(u.Scheme)
		if scheme == "" {
			scheme = "https"
		}
		if scheme != "http" && scheme != "https" {
			return fmt.Errorf("source %d 的 base_url scheme 非法: %q", r.id, r.url)
		}
		host := u.Hostname()
		port := u.Port()
		if port == "" {
			if scheme == "https" {
				port = "443"
			} else {
				port = "80"
			}
		}
		var pnum int
		if _, err := fmt.Sscanf(port, "%d", &pnum); err != nil || pnum <= 0 || pnum > 65535 {
			return fmt.Errorf("source %d 的 base_url 端口非法: %q", r.id, r.url)
		}
		kind := "domain"
		if ip := net.ParseIP(host); ip != nil {
			if ip.To4() != nil {
				kind = "ipv4"
			} else {
				kind = "ipv6"
			}
		}
		origin := scheme + "://" + net.JoinHostPort(host, port)
		allowPlain := 0
		if scheme == "http" {
			allowPlain = 1
		}
		res, err := db.Exec(`INSERT INTO source_endpoints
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
		for _, t := range history {
			if _, err := db.Exec(`UPDATE "`+t+`" SET endpoint_id=? WHERE source_id=?`, eid, r.id); err != nil {
				return fmt.Errorf("回填 %s.endpoint_id: %w", t, err)
			}
		}
	}
	return nil
}

func backfillTrustedMappings(db *sql.DB) error {
	rows, err := db.Query(`SELECT DISTINCT host FROM source_host_caps WHERE host <> '' ORDER BY host`)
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
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, h := range hosts {
		if _, err := tx.Exec(`INSERT INTO trusted_mapping_generation(registry_host, generation)
			VALUES(?, 1) ON CONFLICT(registry_host) DO NOTHING`, h); err != nil {
			return fmt.Errorf("建 %s 的 Generation 行: %w", h, err)
		}
	}
	return tx.Commit()
}

// 规则与 docs/3.5.14-freeze.md §3.2 一致：
//   - 每个 Source 都生成 docker.io 和 ghcr.io 行；
//   - 原 repo_host 是非 Hub Host 时生成一行 Foreign；
//   - repo_host 为空不生成 Foreign 行，也不从 base_url 猜 Host；
//   - docker/ghcr 只接受 1/0/-1，出现 2 直接 fail closed；
//   - Supported 必须有合法 path_mode，否则降为 Unknown（旧候选查询本来也会排除它）。
func backfillHostCaps(db *sql.DB, baseline string) error {
	// 旧列只存在于源库；目标库 14c 已删除，所以必须从 ATTACH 的 src 读。
	cols := map[string]bool{}
	crows, err := db.Query(`PRAGMA src.table_info(sources)`)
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
		%s, %s, %s, %s FROM src.sources ORDER BY id`, repoExpr, prefixExpr, regCapExpr, regPathExpr, regErrExpr)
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
	rows, err := db.Query(q)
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
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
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
	return tx.Commit()
}
func (p *migrationPlan) backfillPolicies(db, src *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().Unix()

	// 1. 旧库已有策略：先按原 source_id 重绑定到该 Node 的每个 Endpoint。
	var oldTable int
	if err := src.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='source_realm_policy'`).Scan(&oldTable); err != nil {
		return fmt.Errorf("检查旧库 source_realm_policy: %w", err)
	}
	if oldTable > 0 {
		rows, err := src.Query(`SELECT source_id, host, primary_realm, extra_realms, policy_gen, updated_at
			FROM source_realm_policy ORDER BY source_id, host`)
		if err != nil {
			return fmt.Errorf("读取旧库 source_realm_policy: %w", err)
		}
		type oldPolicy struct {
			sourceID                    int64
			host, primary, extra        string
			policyGen, updatedAt        int64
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
			// 没有策略的 Host 必须同时停用，避免 UI/调度看到 enabled=1 的
			// 半可用状态；candidate 本来会 fail-closed，这里把状态也对齐。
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
	return tx.Commit()
}

func endpointIDsTx(tx *sql.Tx, sourceID int64) ([]int64, error) {
	rows, err := tx.Query(`SELECT id FROM source_endpoints WHERE node_id=? ORDER BY id`, sourceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// hashRows 流式计算一张表在指定列上的内容 hash。列顺序固定，主键排序固定；
// NULL、整数、浮点、字符串和 blob 都带类型与长度前缀，避免 "1" 与 1 混淆。
func hashRows(tx *sql.Tx, schemaName, table, colsSQL string, ncols int, keyExprs []string) (string, error) {
	q := `SELECT ` + colsSQL + ` FROM ` + schemaName + "." + qcol(table)
	if len(keyExprs) > 0 {
		q += ` ORDER BY ` + strings.Join(keyExprs, ",")
	}
	rows, err := tx.Query(q)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	h := sha256.New()
	var n int64
	for rows.Next() {
		vals := make([]any, ncols)
		ptrs := make([]any, ncols)
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return "", err
		}
		for _, v := range vals {
			writeHashValue(h, v)
		}
		h.Write([]byte{0x1e})
		n++
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	h.Write([]byte(fmt.Sprintf("count=%d", n)))
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func writeHashValue(h interface{ Write([]byte) (int, error) }, v any) {
	switch x := v.(type) {
	case nil:
		h.Write([]byte{'N'})
	case int64:
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], uint64(x))
		h.Write([]byte{'I'})
		h.Write(b[:])
	case int:
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], uint64(x))
		h.Write([]byte{'I'})
		h.Write(b[:])
	case float64:
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], mathFloat64bits(x))
		h.Write([]byte{'F'})
		h.Write(b[:])
	case bool:
		if x {
			h.Write([]byte{'B', 1})
		} else {
			h.Write([]byte{'B', 0})
		}
	case string:
		writeHashBytes(h, 'S', []byte(x))
	case []byte:
		writeHashBytes(h, 'Y', x)
	default:
		writeHashBytes(h, 'X', []byte(fmt.Sprintf("%T:%v", x, x)))
	}
}

func writeHashBytes(h interface{ Write([]byte) (int, error) }, tag byte, b []byte) {
	var n [8]byte
	binary.BigEndian.PutUint64(n[:], uint64(len(b)))
	h.Write([]byte{tag})
	h.Write(n[:])
	h.Write(b)
}

func mathFloat64bits(f float64) uint64 {
	return math.Float64bits(f)
}

func primaryKey(db *sql.DB, schemaName, table string) ([]string, error) {
	q := `PRAGMA ` + schemaName + `.table_info(` + qcol(table) + `)`
	rows, err := db.Query(q)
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

func rebuildSequences(db *sql.DB, p *migrationPlan) error {
	// 只处理真正带 AUTOINCREMENT 的表。序列取高水位：
	//   seq_new = max(seq_old, max(id)_new)
	// 防止「最大 ID 行迁移前已删除」时序列回退、ID 重用（ABA 窗口）。
	// AD-21 §1/§5 要求删除后身份不复用；D2-08 §10.3 给出同一等式。
	// src 以只读 ATTACH 且 target.SetMaxOpenConns(1)，故可在同一连接读旧库序列。
	var names []string
	rows, err := db.Query(`SELECT name,sql FROM sqlite_master WHERE type='table' AND sql LIKE '%AUTOINCREMENT%'`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var n, s string
		if err := rows.Scan(&n, &s); err != nil {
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

	// 读旧库高水位。旧库可能无 AUTOINCREMENT 表而不存在 sqlite_sequence，
	// 此时视为无旧序列（高水位为 0）。
	oldSeq := make(map[string]int64)
	var hasSeq int
	if err := db.QueryRow(`SELECT count(*) FROM src.sqlite_master WHERE type='table' AND name='sqlite_sequence'`).Scan(&hasSeq); err != nil {
		return fmt.Errorf("探测旧库 sqlite_sequence: %w", err)
	}
	if hasSeq > 0 {
		srows, err := db.Query(`SELECT name, seq FROM src.sqlite_sequence`)
		if err != nil {
			return fmt.Errorf("读旧库序列: %w", err)
		}
		for srows.Next() {
			var n string
			var seq int64
			if err := srows.Scan(&n, &seq); err != nil {
				srows.Close()
				return err
			}
			oldSeq[n] = seq
		}
		srows.Close()
		if err := srows.Err(); err != nil {
			return err
		}
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM sqlite_sequence`); err != nil {
		return err
	}
	for _, n := range names {
		var max sql.NullInt64
		q := `SELECT max(id) FROM "` + strings.ReplaceAll(n, `"`, `""`) + `"`
		if err := tx.QueryRow(q).Scan(&max); err != nil {
			return err
		}
		var seq int64
		if max.Valid {
			seq = max.Int64
		}
		// 高水位保留：旧序列更大时保留旧序列，防删除后回退。
		if o, ok := oldSeq[n]; ok && o > seq {
			seq = o
		}
		// 空表且无旧序列：省略 sqlite_sequence 行（D2-08 §10.3 边界 5）。
		if seq == 0 {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO sqlite_sequence(name,seq) VALUES(?,?)`, n, seq); err != nil {
			return fmt.Errorf("重建 %s 的 sqlite_sequence: %w", n, err)
		}
	}
	return tx.Commit()
}

func checkIntegrity(db *sql.DB) error {
	var fk sql.NullString
	err := db.QueryRow(`SELECT group_concat("table" || ':' || rowid) FROM pragma_foreign_key_check`).Scan(&fk)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("foreign_key_check: %w", err)
	}
	if fk.Valid && fk.String != "" {
		return fmt.Errorf("foreign_key_check 发现孤儿记录: %s", fk.String)
	}
	var ok string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&ok); err != nil {
		return fmt.Errorf("integrity_check: %w", err)
	}
	if ok != "ok" {
		return fmt.Errorf("integrity_check: %s", ok)
	}
	return nil
}

func columnExpr(baseline, table, col string, src map[string]bool, hostMap map[string]string) (string, bool) {
	if src[col] {
		if table == "sources" && col == "repo_host" && baseline == "3.5.4" && len(hostMap) > 0 {
			var changed []string
			for raw, norm := range hostMap {
				if raw != norm {
					changed = append(changed, sqlLiteral(raw)+" THEN "+sqlLiteral(norm))
				}
			}
			if len(changed) > 0 {
				sort.Strings(changed)
				return "CASE " + qcol(col) + " WHEN " + strings.Join(changed, " WHEN ") + " ELSE " + qcol(col) + " END", true
			}
		}
		return qcol(col), true
	}
	return missingTargetExpr(baseline, table, col)
}

func sqlLiteral(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func qcol(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

func quoteList(cols []string) string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = qcol(c)
	}
	return strings.Join(out, ",")
}

func columns(db *sql.DB, schemaName, table string) ([]string, error) {
	q := `PRAGMA ` + schemaName + `.table_info(` + qcol(table) + `)`
	rows, err := db.Query(q)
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

func tableNames(db *sql.DB, schemaName string) (map[string]bool, error) {
	q := `SELECT name FROM ` + schemaName + `.sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'`
	rows, err := db.Query(q)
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

func countTable(tx *sql.Tx, schemaName, table string) (int64, error) {
	var n int64
	q := `SELECT count(*) FROM ` + schemaName + `."` + strings.ReplaceAll(table, `"`, `""`) + `"`
	err := tx.QueryRow(q).Scan(&n)
	return n, err
}
