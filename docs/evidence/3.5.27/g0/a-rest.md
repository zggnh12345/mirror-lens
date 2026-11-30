# G0 全仓代码取证 — A 线其余 5 项（F04–F08）与迁移事务深挖

- 取证员：G0 A-rest（只读事实取证）。
- 审计 worktree：`/opt/data/cache/scratch/3.5.27-review/wt-g0-a-rest`。
- 基线核验：`git -C <wt> rev-parse HEAD` → `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`（与任务书唯一基线一致）；启动 `git status --porcelain` 空输出（干净）。收尾复核见第 6 节。
- 冻结任务书：`/opt/data/cache/scratch/3.5.27-review/taskbook-frozen.md`（主锚点 §9.3/§9.3.1 行 1814–1914、§5.6 行 1199–1239、§24.7.1 行 3125–3127）。A 线原报告：`/opt/data/cache/scratch/3.5.27-review/line-A/report.md`（F-04…F-08 为其主张，本报告独立复验，不继承其结论）。清单：`g0/VERIFY-CHECKLIST.md`。
- 工具链：`go` 不在 PATH（`command -v go` 无输出），**未执行** `go build/vet/test/-race`；Python `/opt/hermes/.venv/bin/python3` 3.14，sqlite3 模块 3.53.1 可用，仅做只读 sqlite/文本解析。任务书证据目录 `/opt/data/cache/scratch/ml-3.5.27-taskbook/docs/evidence/3.5.27/` 以只读方式读取，未写入。
- 分类口径：本任务是 G0 设计阶段取证，**设计差异 ≠ 生产 Bug**。以下凡涉及“当前代码与冻结目标模型不一致”均分类为 `设计缺口 / 冻结项与基线差异`，不是对 3.5.26 生产代码的缺陷定性。

## 0. 结论摘要

| 项 | 结论 | 分类 |
| --- | --- | --- |
| A-F04 | **成立**（基线事实与 §9.3.1 冻结模型直接冲突；冲突本身是设计差异） | 设计缺口（非生产 Bug） |
| A-F05 | **部分成立**（机制成立；代码中确无相关处理，但“未处理”是待冻结设计项而非已实现缺陷；两策略实测证据真实存在） | 设计待冻结 |
| A-F06 | **成立**（archived 退役行在保留期后会被删除并触发级联；但属未冻结的 M1 候选风险） | 设计缺口（候选风险） |
| A-F07 | **部分成立**（物理列清单可证；A/B 归属冲突属 G1 待冻结，非事实冲突） | 设计待冻结 |
| A-F08 | **成立**（值对象无 DB ID 可证；实体混淆风险为 G1 命名/建模待冻结项） | 设计待冻结 |

补充深挖发现 12 项风险（R-01…R-12），详见第 4 节，其中 R-01（单事务内无法开启外键/无 VerifyTx）、R-02（提交前校验不在同一事务）、R-03（进程崩溃无进程级恢复证据）、R-05（迁移期非独占窗口）、R-06（allowedSourceExtra 对未知新增列静默放行）优先。

## 1. A-F04 [P1] — cmd/db-migrate 实际迁移路径 vs §9.3.1 单轨单库单事务原地重建

### 1.1 来源与逐行核实

- 来源：A 线报告 F-04（行 75–83）；任务书 §9.3.1（行 1836–1914）；`cmd/db-migrate/main.go`。
- 文件头自述（`main.go:1–5`）：“只读打开旧库，新建 Canonical 目标库……运行时不会调用这里的任何逻辑；服务启动只接受带 schema_meta 的 Canonical 库”。这与“旧库只读保护”现状一致，与冻结的“以可写方式打开原数据库、原地重建”（§9.3.1 行 1846）相反。
- 旧库只读打开：`main.go:187` `sql.Open("sqlite", "file:"+*in+"?mode=ro&_pragma=query_only(1)")`，`:193–199` `Ping()` + `PRAGMA query_only=ON` 并保持连接全程。
- staging 库：`main.go:229–241` `tmp := fmt.Sprintf("%s.tmp-%d", *out, os.Getpid())` → `sql.Open("sqlite", "file:"+tmp+"?mode=rwc")`；defer 无论成功失败都 `removeSQLiteSidecars(tmp)` + `os.Remove(tmp)`。
- `PRAGMA foreign_keys=OFF`：`main.go:243`，事务外；`EnsureFresh` 独立事务：`main.go:247` → `schema.EnsureFresh`（`internal/store/schema/schema.go:57–85`，其 `db.Begin()` 在 :65，`INSERT schema_meta` 在 :77，提交 :81）。
- `ATTACH DATABASE ... AS src`：`main.go:251`（`"file:"+*in+"?mode=ro"`），`DETACH` 由 defer 在 :255 完成。
- `copyAll` 独立事务：`main.go:1060–1106`，`db.Begin()` :1061；逐表 `INSERT INTO main."X" SELECT ... FROM src."X"`（:1073–1075），逐表源/目标行数比对（:1067–1084）与按主键排序的内容哈希（:1085–1096），`copyAllHook` 注入点 :1100–1104，`tx.Commit()` :1105。这是跨库 `ATTACH` 复制，明确命中 §9.3.1 行 1853 禁止项。
- 回填各自独立事务：`backfillTrustedMappings` `db.Begin()` `main.go:1134`，提交 :1145；`backfillHostCaps` `db.Begin()` :1232，提交 :1279；`plan.backfillPolicies` `db.Begin()` :1312，提交 :1351；`rebuildSequences` `db.Begin()` :1491，提交 :1512。共 6 处生产代码 `db.Begin()`/`target.Begin()`（:638、1061、1134、1232、1312、1491），其中 :638 属 `upgrade356`，:1061/1134/1232/1312/1491 属 `runMigrate`。全树 `grep 'BEGIN IMMEDIATE' cmd/db-migrate/` 无结果（`cmd/db-migrate/*.go` 中生产代码只用 `db.Begin()`）。
- `PRAGMA foreign_keys=ON`：`main.go:299`，仍在事务外（所有事务此时均提交完毕）。
- `checkIntegrity`：`main.go:1515–1532`，`SELECT ... FROM pragma_foreign_key_check`（:1517，检查返回集非空 → 报错 :1521–1523）；`PRAGMA integrity_check`（:1525，非 "ok" → 报错 :1528）。调用点 `main.go:302`，在 `BEGIN IMMEDIATE` **之外**。
- `schema.Hash`/`requireCanonicalOutputHash`/`finalizeTargetMeta`/`schema.Verify`：`main.go:306–319`，全部在事务外；`finalizeTargetMeta`（:377–386）是一条隐式事务的 `UPDATE schema_meta`。
- `publishNoClobber`：`main.go:331`，定义 :546–568：`syncFile(tmp)`（:552）→ `os.Link(tmp,out)`（:555，硬链接 no-clobber）→ `os.Remove(tmp)`（:561）→ `syncDir(parent)`（:564）。这是文件系统原子发布，不是数据库事务的一部分。

### 1.2 状态转换与调用链

```
runMigrate(main.go:151)
 → 旧库 fingerprint 校验(200-208) + validateRegistryHosts(209)
 → 创建 staging tmp(229) → EnsureFresh 独立事务(247)
 → ATTACH src(251) → copyAll 独立事务(266→1061)
 → backfillHostCaps 独立事务(273→1232)
 → backfillPolicies 独立事务(277→1312)
 → backfillTrustedMappings 独立事务(282→1134)
 → rebuildSequences 独立事务(295→1491)
 → foreign_keys=ON(299) → checkIntegrity(302) → schema.Hash + 冻结 hash 守卫(306-313)
 → finalizeTargetMeta(314) → schema.Verify(317)
 → target.Close(325) → 清 sidecar(328) → publishNoClobber(331)
```
失败语义：任一步 `return err` → defer 删除 staging 与 sidecar；旧库只读、字节不变。成功语义：新文件经硬链接原子出现。

### 1.3 设计缺口证据（与 §9.3.1 逐条对照）

| §9.3.1 冻结要求 | 当前代码事实 | 差异 |
| --- | --- | --- |
| 单库原地、可写打开（行 1842, 1846） | 旧库 `mode=ro&query_only`，新建 `<out>.tmp-<pid>`（:187,229-231） | 相反 |
| 唯一 `BEGIN IMMEDIATE`（行 1847） | 5 处 `db.Begin()`，无 `BEGIN IMMEDIATE`（:1061 等） | 相反 |
| 同一事务内 DDL + 数据 + 索引 + `schema_meta` + 校验（行 1848–1849） | DDL/DDL 元数据在 EnsureFresh 事务；copy/各回填/序列各自事务；校验全在事务外（:247,1061,1134,1232,1312,1491,302,317） | 相反 |
| `ROLLBACK` 后旧库完整（行 1850） | 回滚粒度是丢弃 staging；旧库从未写入（:187,197） | 结果等价，机制不同 |
| 事务外重开外键并验证为 1（行 1851, 1872） | 仅在同一连接 `PRAGMA foreign_keys=ON`（:299）；未重开连接读回 | 部分缺 |
| 禁止 staging / ATTACH / 多阶段 / 多事务回填 / `publishNoClobber`（行 1853） | 五项全部存在（:229,251,266,273,277,331） | 全部命中禁止项 |

- 任务书自身已把当前路径定性为“当前基线的事实，不是 3.5.27 采用的迁移模型”（§9.3.1 行 1914）；§9.3.1 行 1857 也明确“放弃迁移期间旧库只读保护”是采用单事务必须显式接受的安全属性变化。
- 结论：**成立**。这是 G1 待冻结目标模型与冻结基线代码的设计差异，证据支持“若 3.5.27 涉及 Schema 变更，当前工具不可直接沿用”。分类：设计缺口（非生产 Bug）。必须把当前路径标为 `BASELINE_FACT`，不得当作已实现目标模型。
- 触发条件/影响范围：G1 冻结单事务模型且 3.5.27 实际改 Canonical Schema（新表/`endpoint_id`/唯一约束任一）时；影响 G2 迁移工具实现与 §9.6/§9.3.1 验收。
- 测试事实：现有测试仅覆盖当前 staging 路径：`TestMigrateStageFailuresCleanStaging`、`TestUpgradeStageFailuresCleanStaging`（`cmd/db-migrate/main_atomic_test.go:175,212`）、`TestMigrate355Fidelity`（`main_test.go:340`）、`TestMigrate346EndToEnd`/`TestMigrate354EndToEnd`（`main_migrate_legacy_test.go:31,35`）。这些测试不证明单事务路径；`go` 不可用，未运行。

## 2. A-F05 [P1] — 表重建 `legacy_alter_table` 两策略

### 2.1 来源与代码事实

- 来源：A 线报告 F-05（行 85–95）；任务书 §9.3.1 行 1882–1884、R2.3-15/16 修订记录行 3178–3179；实测证据（只读）`docs/evidence/3.5.27/sqlite-migration-probe.log` 与 `migration-transaction-boundary-evidence.md`。
- 代码核实：`grep -R 'legacy_alter_table' cmd/db-migrate/ internal/store/` → 无匹配（生产代码与测试均无）。`cmd/db-migrate/main.go` 仅出现两次 `PRAGMA foreign_keys`（:243 OFF、:299 ON）。整仓 `grep` 仅任务书与证据文档命中。即：**代码中没有任何 `legacy_alter_table` 设置、读回或引用处理**。
- 当前 `cmd/db-migrate` 也没有任何 `CREATE TABLE ... → DROP → ALTER TABLE RENAME` 的表重建路径（全树生产代码无 `ALTER TABLE`）；因此“未处理”不是已实现算法的缺陷，而是目标算法尚未落入代码。

### 2.2 实测证据引用（只读，来自任务书 worktree）

`/opt/data/cache/scratch/ml-3.5.27-taskbook/docs/evidence/3.5.27/sqlite-migration-probe.log`：
- 环境（:1–4）：Python 3.14.9，SQLite 3.53.1；`compile_options` 完整列于 :6–52。
- CASE 6（:73–87）：
  - 默认库读回 `legacy_alter_table actual: 0`（:74）；RENAME 后 `child.after` 变为 `REFERENCES "parent_new"(id)`（:78），`view.after` 变为 `FROM "parent_new" p`（:79），`trg.after` 的 `INSERT INTO log SELECT id FROM "parent_new"`（:80）。
  - legacy 库读回 `actual: 1`（:81）；RENAME 后 child/view/trg 三者均保持 `parent`（:85–87）。
  - 证据文档明确（evidence md :37）CASE 6 只测单纯 RENAME，不是完整父表重建。
- 其他相关：CASE 2（:57–60）事务内设置 foreign_keys=ON 实际仍为 0；CASE 3（:62–64）事务内 DETACH 报 `database src is locked`；CASE 5（:70–71）事务内 `foreign_key_check` 返回 `[('ch',1,'pa',0)]`；CASE 9（:99–101）integrity=`ok` 但 fk_check 有违规；CASE 10（:103–106）WAL 下 cp 主库 `no such table`、VACUUM INTO 完整。

### 2.3 状态转换/影响与结论

- 若 G2 按“新建表 → 复制 → DROP 旧表 → RENAME 新表”实现 `sources` 唯一约束变更或新表，默认 `legacy_alter_table=0` 会把 9 张 CASCADE 子表外键、视图、触发器引用改写到 `"parent_new"`（或本项目对应临时名），提交前若无 `foreign_key_check` + 显式枚举恢复，会产出“结构上自洽但引用错误表”的库；`schema.Hash` 因覆盖 `PRAGMA foreign_key_list` 的 parent 名（`schema.go:274–286`）能检出结构差异，但仅在提交前校验被执行时才有效。
- 结论：**部分成立**。机制与“代码无处理”均为事实；但“两种策略必须冻结”是 G1 设计待办，且当前代码根本不执行表重建，不能定性为生产 Bug。分类：设计待冻结。
- 触发条件/影响范围：G2 实现任何涉及 `sources` 唯一约束、`checks.endpoint_id`、Endpoint 新表的表重建时。
- 修订建议（设计侧）：二选一并固化：事务外 `PRAGMA legacy_alter_table=ON` 且读回实际值 =1；或事务内显式枚举并恢复全部索引/触发器/视图。提交前两条策略都必须跑 `foreign_key_check` + `integrity_check` + 行数/ID/唯一性校验。当前 `checkIntegrity`（`main.go:1515–1532`）的 SQL 形式可复用，但必须移入同一事务（见 R-02）。
- 不确定性：未对真实 14 张表组合做完整重建+恢复演练；本项不宣称完整算法已验证。

## 3. A-F06 / A-F07 / A-F08 逐项核实

### 3.1 A-F06 [P1] — M1 退役行陷阱

- 来源：A 线报告 F-06（行 97–105）；任务书 §24.7.1 行 3127。
- 代码事实（逐行）：
  - `CleanupArchivedCandidates`（`internal/store/store.go:990–1009`）：SQL 在 :991–992，`WHERE status='archived' AND status_at>0 AND status_at<=? ORDER BY id`，只读候选。
  - `CleanupArchivedSourceTx`（`store.go:1083–1118`）：`beginImmediate`（:1085）→ 事务内复核 `status='archived' && statusAt>0 && statusAt<=before`（:1099–1108）→ `deleteSourceRowsConn`（:1110）→ `COMMIT`（:1113）。
  - `CleanupArchived`（`store.go:1178–1225`）：候选 SQL :1179，事务内二次复核 :1205–1215，`deleteSourceRows` :1216。
  - `sourceDeleteSQL`（`store.go:1245–1254`）8 条 DELETE：events / realm_policy / breaker_state / checks / health / health_archive / blob_integrity_failures / sources。删除 `sources` 行会由 `ON DELETE CASCADE` 连带删除 9 张子表（含 `checks:175`、`proxy_speed:194`、`live_speed:203`、`source_health:279`、`source_realm_policy:65`、`source_host_caps:78`、`trusted_source_mappings:98`、`registry_host_recovery:290`、`source_health_scope:279` 等；见 A 线报告的 CASCADE 清单，本次复核 `canonical.sql:173–208` 中 checks/proxy_speed/live_speed 均带 `REFERENCES sources(id) ON DELETE CASCADE`）。
  - 自动调度闭环：`internal/runner/maintain.go:34–64` `Engine.CleanupArchived` 调候选查询 + 逐源 `cleanupArchivedOne` → `CleanupArchivedSourceTx`；`internal/runner/runner.go:714–727` `maintain` 每小时调用，`CleanupAfter>0` 时执行清理。
  - 状态字段无 CHECK 约束限制（DDL `status TEXT NOT NULL DEFAULT 'pending'`，`canonical.sql:39`；整表 DDL `sources` :32–60 无 status CHECK），因此 `retired` 等自定义状态在 DDL 层可写入，不存在“只能用 archived”的物理强制；但全仓生产代码查找 `status='retired'` 无匹配，说明尚无独立退役状态实现。
- 测试与结果：`internal/store/lifecycle_test.go:420–472` `TestCleanupArchivedSourceTxRechecksStatusAndStatusAt` 显式验证“旧 archived（400 天前）会被删、checks 归零”（:437–471）；`TestCleanupArchivedCandidatesOnlyOldArchived`（:245–273）验证候选 SQL；`tx_rollback_11b_test.go:271–304` 验证删除失败整体回滚。均**未运行**（无 go 工具链），仅作代码级证据引用。
- 状态转换链：M1 若写 `status='archived'` + `status_at=now` → `ArchiveStale` 语义（自动归档）被复用；`now - CleanupAfter <= status_at` 后候选命中 → janitor 自动删除 → CASCADE 清空 9 张子表历史 → “保留旧 ID 以追溯”失效。
- 结论：**成立**。但性质是“未冻结的 M1 候选设计风险”，非现行生产 Bug。分类：设计缺口（候选风险，G1 待冻结）。
- 触发条件/影响范围：M1（保留退役行）采用 `archived` 表达退役，且 Retail 时间超过 `CleanupAfter`；影响所有 CASCADE 历史与审计可追溯性。M2 不受此陷阱直接影响但受 F-02 级联影响。
- 修订建议：冻结独立状态（如 `retired`）与独立清理策略，或让清理候选显式排除退役 ID；G1 冻结 D1 时一并确定。

### 3.2 A-F07 [P2] — sources 26 列网络/探测状态与 A/B 归属

- 来源：A 线报告 F-07（行 106–113）；任务书 §5.6（行 1199–1239）。
- 物理列清单（实测脚本解析 `canonical.sql`，仅读文件）：文件 SHA-256 `543412137c54500e8cf03ef5279691e2f1760fbea59e7d41ac13dae390950591`；`sources` 共 **26 列**（`id:33, base_url:34, name:35, site_name:36, origin:37, enabled:38, status:39, note:40, github_cap:41, git_cap:42, status_at:43, status_reason:44, probe_at:45, created_at:46, group_id:47, preferred:48, trusted:49, range_at:50, range_cap:51, pin_state:52, pin_ipv4:53, pin_host:54, pin_confirmed_at:55, pin_grace_until:56, pin_ipv6:57, pin_at:58`），`UNIQUE(base_url)` 在 :59。
- 网络/探测状态相关列（按功能划分，共 15 列，非 A 线所称“约 13 列”的精确数字；A 线原表列法把 `probe_at/range_*` 等计入，属计数口径差异）：`status, status_at, status_reason, probe_at, github_cap, git_cap, range_at, range_cap, pin_state, pin_ipv4, pin_host, pin_confirmed_at, pin_grace_until, pin_ipv6, pin_at`（外加 `base_url` 为网络入口，共 16 列带网络/状态语义）。任务书 §5.6 明确给出候选归属：`status/status_at/status_reason/probe_at` → Node 聚合且**重新计算不复制**；`range_at/range_cap` → Node 或 Endpoint **待裁定**；`pin_*` 7 列 → **Endpoint**；`github_cap/git_cap` → Node 或 Host；`base_url` → 初始 Endpoint；`enabled` → Node+Endpoint；`trusted` → Node×Host 禁止并集；`preferred` → Node 不得双首选；`origin` → Node（Source Provenance，**不是** Endpoint Origin）。
- 代码事实：`srcCols`（`store.go:238`）一次 SELECT 17 列单结构：`id,base_url,name,origin,enabled,status,note,github_cap,git_cap,preferred,status_at,status_reason,probe_at,created_at,site_name,group_id,trusted`；`pin_*` 与 `range_*` 不在 `srcCols`，说明状态列的读取路径分散、不存在统一聚合抽象。
- 结论：**部分成立**。物理列清单与“这些列不能原样复制成一层”的担忧可证；但“A/B 归属冲突”不是代码事实冲突，而是 §5.6 明示的 G1 待冻结项（该表标题即“G1 必须逐字段裁定”，规则 :1238 “该表未冻结前，不得创建 source_endpoints 最终 Schema”）。分类：设计待冻结。不得把未裁定写成当前 Bug。
- 触发条件/影响范围：G1 冻结 `source_endpoints` 与字段映射时；方案 A 若不拆这些列，Node 层与 Endpoint 层健康/延迟/熔断状态无处安放；方案 B 若整表留给 Endpoint，Node 聚合状态与 `enabled/preferred/trusted` 归属无着落。
- 修订建议：逐字段给出“旧列 → Node/Endpoint/Host 关系”映射，`status` 类标注为重新计算；未裁定项保持 `TO_VERIFY`，禁止“保留 A 全部字段、B 只贡献地址”的简化。

### 3.3 A-F08 [P2] — `internal/endpoint.Endpoint` 值对象无 DB ID

- 来源：A 线报告 F-08（行 115–122）；任务书 §2.1 行 346–351。
- 代码事实：`internal/endpoint/endpoint.go:1–10` 包注释明确本包只做解析与规范化、不做网络访问/白名单；四个概念边界含 RegistryIdentity（纯 Host，归 `internal/registryhost`）、Endpoint（Scheme+CanonicalHost+EffectivePort）、Authority、Origin（:3–7）。结构定义 `endpoint.go:45–51` 只有 `scheme/host/port` 三个私有字段；`IsZero` :63、`Equal` :66、`Authority` :69、`Origin` :77、`New` :88、`Parse` :108。**无 ID、无 generation、无健康状态、无生命周期方法、无数据库标签**。
- 现有生产调用链均为解析/规范化用途，不持久化：`internal/v2auth/policy.go:122,146`（Realm 白名单/策略 Host 规范化）、`internal/v2auth/identity.go:271`（同源重定向）、`internal/store/epoch.go:124–133`（缓存键身份）、`internal/probe/probe.go:305–311`、`internal/store/policy.go:417–460`、`internal/api/strict_fields.go:68`、`internal/gateway/gateway.go:715`。以上均无写库动作。
- 实体侧事实：`checks`（`canonical.sql:173–190`）只有 `source_id`（:175），无 `endpoint_id`；与任务书 §9.4 行 1932 的 R1-06 冻结要求（`checks` 必须具备 Endpoint 维度）对照，当前 Schema 无该维度。
- 结论：**成立**。“值对象无 DB ID”是代码事实；“M1/M2/M3 混淆身份风险”是 G1 建模/命名风险而非现行 Bug。分类：设计待冻结。
- 触发条件/影响范围：G1 定义持久化 Endpoint 实体时若直接复用 `internal/endpoint.Endpoint`（或其 JSON/变量名），会把“地址值”与“有 ID/代次/健康的实体”混为一层；影响新表设计、Store API、M1/M2/M3 取舍、缓存身份隔离。
- 修订建议：为持久化实体另命名（如 `SourceEndpoint` / `EndpointRow`），显式持有 ID/generation/health/lifecycle；`checks.endpoint_id` 冻结为必答项（§9.4 R1-06）；值对象继续只做解析/规范化。

## 4. 补充：迁移事务 / 唯一约束 / 外键 / 失败恢复 / 升级兼容性 / schema_meta 版本 hash 守卫的其他风险

分类说明：以下为 G0 阶段发现的设计/实现风险与证据缺口。凡未落地的目标能力记为“设计缺口/测试缺口”；凡现有代码可证明的机制差异记为“基线事实”。均**不**等同于 3.5.27 生产 Bug（目标版本尚未实现）。

### R-01 [高] 单事务模型缺两项基础能力：`foreign_keys` 事务内 no-op、无 `VerifyTx`
- 来源：任务书 §9.3.1 行 1847–1851、1861、1872；证据 log CASE 2（:57–60）、CASE 8（:94–97）；代码 `cmd/db-migrate/main.go:243,299`、`internal/store/schema/schema.go:109–128,187`。
- 事实：事务内 `PRAGMA foreign_keys=ON` 实测仍为 0，因此单事务路径必须“事务外 OFF → 事务内不做 FK 操作 → 提交后新连接验证=1”。当前 `schema.Verify(db *sql.DB)` / `Hash(db *sql.DB)` 只接受 `*sql.DB`（`schema.go:109,187`），不能在唯一 `BEGIN IMMEDIATE` 事务内读取未提交的 DDL；`queryer` 接口（:191–193）虽允许 `*sql.Tx`，但对外 API 未暴露 `VerifyTx`。当前 `runMigrate` 的 Verify 在 `target.Close()` 之前/`publishNoClobber` 之前但**在事务之外**（`main.go:317`）。
- 影响：若 G2 直接照搬 `schema.Verify` 做“提交前校验”，会读不到未提交结构；若忽略提交后重开连接验证，则连接池可能复用外键仍关闭的连接（CASE 8）。
- 结论：设计缺口（目标能力未实现）。冻结要求：`VerifyTx(*sql.Tx)` 或等价接口 + 提交后新连接读回 `foreign_keys=1`。

### R-02 [高] 提交前完整性校验与 `schema_hash`/元数据更新分散在事务外
- 来源：`cmd/db-migrate/main.go:302–319`；`checkIntegrity` :1515–1532；`finalizeTargetMeta` :377–386；任务书 §9.3.1 行 1849、1863–1870、§9.6 行 1950。
- 事实：`foreign_key_check` + `integrity_check` 在 `checkIntegrity`（:302），`schema.Hash`/`requireCanonicalOutputHash`（:306–313）、`finalizeTargetMeta`（:314）、`schema.Verify`（:317）全部不在任何显式事务中；`copyAll` 的行数/内容哈希校验虽在其事务内（:1067–1096），但只覆盖 copy 阶段，不覆盖后续回填/序列重建后的最终态。§9.3.1 要求“逐项检查返回集、非空即中止”“目标 Schema 结构与预期版本比对”“唯一索引冲突检查”“CHECK/NOT NULL 验证”全部在提交前同事务完成。
- 影响：多事务之间出现半成品状态（虽在 staging 文件内不可见）；单事务目标模型下若不在提交前执行这些校验，违规数据会随 `COMMIT` 落入目标库。
- 结论：设计缺口（基线事实：当前校验全在事务外）。

### R-03 [高] 缺进程级崩溃恢复与故障注入证据
- 来源：任务书 §9.3.1 行 1886–1888；代码 `cmd/db-migrate/main.go:34–50`（`ML_MIGRATE_FAULT` 4 个 hook）、`:410–424`（hook 定义）；测试 `main_atomic_test.go:175,212`。
- 事实：现有 hook 覆盖 `copy`/`policy`/`verify`/`publish` 四阶段，均为**进程内主动返回错误**，不是强制杀进程；任务书要求“第一次 DDL 后、数据复制中途、主键映射校验失败、索引创建失败、外键检查发现违规、元数据更新后且提交前”六类注入，以及（a）事务中杀进程后重启恢复旧版本、（b）提交成功但“重开外键 + 最终验证”前崩溃后按 `schema_meta` 识别目标版本、不重复迁移、不误判失败。全树无杀进程/重启演练脚本。
- 影响：无法证明“无中间态”在进程级成立；提交后崩溃的幂等性无代码依据（当前 `runMigrate` 每次都要求目标文件不存在 `:175–179`，但崩溃点若在发布后、报告写入前，重启会因目标已存在直接失败——对外结果正确，但“已迁移”状态靠文件存在性而非 `schema_meta` 判定）。
- 结论：测试/证据缺口（目标能力未验证）。

### R-04 [中] 文件系统发布与数据库事务的边界被混淆的风险
- 来源：`cmd/db-migrate/main.go:546–568`；任务书 §9.3.1 行 1853、§9.3 行 1832。
- 事实：`publishNoClobber` 用 `os.Link` 原子发布并 `syncFile`/`syncDir`；这是文件系统级原子性，不能替代单事务 DB 内部原子性。任务书 §9.3 第 13 项明确“此处是数据库内部事务级表替换，不是 §9.3.1 禁止的文件系统原子发布”。
- 影响：若 G2 把现有 `publishNoClobber` 保留为“提交前验证通过后的发布手段”，即形成 §9.3.1 禁止项；必须显式二选一。现状 `errPublishedButCleanupFailed`（:523–526）允许“已发布但收尾失败”降级为警告，这是当前 staging 模型的正确语义，但不能平移到单事务原地模型。
- 结论：设计差异（非 Bug）。

### R-05 [中] 单事务模型放弃旧库只读保护与独占窗口前提
- 来源：任务书 §9.3.1 行 1844、1855–1857、1880；证据 log CASE 7（:89–92，writer=99 reader=1）。
- 事实：WAL 下 `BEGIN IMMEDIATE` 只阻塞写连接、不阻塞读连接；当前工具以 `mode=ro&query_only` 保证旧库不被写（`main.go:187,197`）。冻结模型改为原地可写打开，必须显式接受安全属性变化，并以“停服 + 独占迁移窗口 + 最终验证后才解除维护”作为必要条件。
- 影响：迁移窗口不独占时，外部读连接可观察到事务未提交的物理页/WAL 内容（任务书“无中间态”第 1 层允许、第 2 层禁止），且并发写会冲突。这不是代码缺陷，是冻结模型的安全前提。
- 结论：设计约束（需 G1 显式记录）。

### R-06 [中] `allowedSourceExtra` 对未知新增列静默放行，与“冻结输入指纹”防线不对称
- 来源：`cmd/db-migrate/main.go:969–980`（`allowedSourceExtra`）、`:797–805`（`inputSchemaFingerprints`）、`:170–208`（baseline 强制校验）。
- 事实：输入结构通过 `schema.Hash` 逐字节匹配 6 个冻结指纹（`:200–208`），`--force-baseline` 不能绕过；但 `buildPlan` 在 :850–853 对目标表缺失的源列，只要命中 `allowedSourceExtra` 的 `sources` 八列白名单（`repo_host/docker_cap/ghcr_cap/ghcr_prefix/registry_cap/registry_path_mode/registry_probe_at/registry_probe_error`）与 `3.5.4 + registry_identity_state` 即跳过。指纹校验与列忽略是两个独立防线，前者已锁定结构时后者主要影响可维护性/未来新 baseline。
- 影响：若将来新增 baseline 指纹但复用同一忽略清单，未在清单中的新列会报错（fail closed），清单中的旧列会静默丢弃；前者安全，后者需确认该列无 Canonical 语义。
- 结论：低-中风险（当前有指纹兜底，未构成生产 Bug）。分类：升级兼容性注意事项。

### R-07 [中] 3.5.5 源 `baseline_version=''` 与元数据守卫的完整性
- 来源：`cmd/db-migrate/main.go:214–227`（指针区分 nil/空串）、`:377–386`（`finalizeTargetMeta`）、`internal/store/schema/schema.go:87–128`（ReadMeta/Verify）。
- 事实：源 `schema_meta` 通过 `readMetaRaw`（:356–370）要求恰好一行、版本等于 baseline；3.5.5/3.5.7 源把 `BaselineVersion` 以非 nil 指针传给 `finalizeTargetMeta`（:383–384），空串按原值写入；`schema_meta` DDL 用 `id INTEGER PRIMARY KEY CHECK(id=1)` 在结构层拒绝第二行（`canonical.sql:13–20`）。运行时 `Verify` 四重校验：一行（:92–97）、`version==Version`（:114）、实际结构 hash == Canonical（:117–123）、元数据声明 hash == Canonical（:124–126）。测试：`TestMigrate355PreservesEmptyBaseline`、`TestMigrate355RejectsWrongMetaRowCount`、`TestVerifyRejectsSelfConsistentNonCanonical`、`TestVerifyRejectsTamperedMetadataHash`、`TestVerifyRejectsWrongVersion`、`TestOpenRejectsSelfConsistentNonCanonicalSchema`（均存在，未运行）。
- 结论：守卫设计完整；**未发现新的守卫缺口**。保留本条作为“已核实无缺口”的证据条目，避免 G1 重复取证。

### R-08 [中] `schema_hash` 字面量重复（但语义不同，非缺陷）
- 事实：`canonical hash` 唯一定义为 `schema.CanonicalSchemaHash`（`schema.go:25`，`bfc7f2f9…4ae`）；`cmd/db-migrate` 另有 `legacy357SchemaHash`（`main.go:400`，`7b984881…e8f51e`），用于 3.5.6→3.5.7 metadata-only 升级的冻结 3.5.7 结构。两者服务于不同 schema 版本，不是重复定义。3.5.27 若新增 schema 必须重算并冻结新 hash，不得把 3.5.7 或 3.5.17 的 hash 套到新结构上。
- 结论：当前无缺口；R2.3-14/17 已冻结该区分（任务书行 3177–3181）。

### R-09 [高｜迁移身份不变量风险] `sqlite_sequence` 重建使用 `max(id)`，破坏 AUTOINCREMENT 历史 ID 不复用语义
- 来源：`cmd/db-migrate/main.go:1470–1513`（`rebuildSequences`）。
- 代码事实（G0 主控独立核对冻结基线）：`rebuildSequences` 先 `DELETE FROM sqlite_sequence`（:1496），再对每张表 `SELECT max(id)`（:1501）并 `INSERT INTO sqlite_sequence(name,seq) VALUES(n, max.Int64)`（:1508）；注释明确“不复制旧库 sqlite_sequence 的滞后值”（:1471–1472）。
- AUTOINCREMENT 语义：SQLite 的 `sqlite_sequence.seq` 记录该表**历史上曾分配的最大 ROWID**，用于防止已删除记录的 ROWID 被重新使用；它不是“当前最大 id”。若迁移前曾分配 ID 100、后删除该行、当前 `max(id)=99`，则旧 `seq=100`；重建后 `seq=99`，后续分配可能重用 ID 100。
- 身份混淆放大面：`trusted_mapping_audit`（`canonical.sql:117–125`）为 `id INTEGER PRIMARY KEY AUTOINCREMENT`，含 `source_id`，无外键，是追加式审计表；`sourceDeleteSQL`（`store.go:1245–1253`）**不删除**该表以保留审计历史。若 Source ID 被重新分配，历史审计记录中的 `source_id` 可能指向新 Source，造成身份混淆。
- 测试覆盖缺口：`TestMigrate355Fidelity`（`cmd/db-migrate/main_test.go:340–443`）函数体内**无任何** `sqlite_sequence`/`AUTOINCREMENT`/`seq` 断言；全仓迁移测试目录 grep `sqlite_sequence` 仅命中 `main.go` 实现行，无断言。该行为目前无回归测试保护。
- 结论：**成立（迁移身份不变量风险，P1 级）**。原“注意事项/未构成可复现故障”定性偏轻，予以提升。分类：迁移风险 + 测试缺口。
- G1 必须冻结的不变量：`seq_new >= max(seq_old, max(id)_new)`；空表也不得省略旧序列值；须增加“删除最大 ID → 执行迁移 → 新增记录不复用该 ID”的回归测试；对 `trusted_mapping_audit` 等保留历史引用的表验证迁移后无 ID 重用。**此项必须进入 G1 设计决策，不得留到 G2 写迁移代码时临时处理。**

### R-10 [中] `checkIntegrity` 在 `foreign_keys=ON` 之后但连接级 pragma 不持久化
- 事实：`main.go:299` 打开外键、`:302` 校验；但 `publishNoClobber` 只是文件链接，目标文件没有持久化 `foreign_keys` 设置（CASE 8：新连接读回 0）。应用侧 `Store.Open` 显式带 `_pragma=foreign_keys(1)`（`store.go:196–198`），因此生产运行时正确；迁移工具 `runVerify` 以 `mode=ro&query_only` 打开（`main.go:704`）只做结构 Verify，不检查外键。
- 影响：若迁移后直接用未带 pragma 的客户端写目标库，级联会失效。当前部署链依赖应用侧 pragma。
- 结论：基线事实 + 运维注意事项，非 Bug。

### R-11 [中] `trusted_source_mappings` 等 14 张 `source_id` 表的迁移顺序风险
- 来源：任务书 §9.7（行 1952–1985）；代码 `cmd/db-migrate/main.go:807–905`（`buildPlan` 按目标表名排序，未显式区分父子/级联顺序）、`:1066–1099`（`copyAll` 按 `p.Tables` 顺序插入）。
- 事实：`copyAll` 在 `foreign_keys=OFF`（`main.go:243`）下插入，顺序由 `sort.Strings(names)`（`main.go:821`）决定，不按依赖排序；插入后 `checkIntegrity`（:302）在 `foreign_keys=ON` 下做 `foreign_key_check`，能检出孤儿（CASE 5/9 证明可发现违规），但不自动修复。3.5.27 若改挂 9 张 CASCADE 表，必须先改挂再删旧行；当前工具没有“按依赖排序 + 改挂”逻辑。
- 结论：设计缺口（迁移映射未冻结）；CASCADE 校验机制本身可用。

### R-12 [低] 证据归档与 G0 只读边界
- 事实：任务书 §1.2/§1.5 行 225,297–299 要求审计 worktree 全程零写入、`docs/evidence/3.5.27/...` 仅为最终交付路径。本次取证全程只读：未在 `wt-g0-a-rest` 写入；只读访问 `/opt/data/cache/scratch/ml-3.5.27-taskbook/docs/evidence/3.5.27/`；报告写入 `g0/a-rest.md`（证据暂存目录，非 worktree）。
- 结论：符合只读边界；无缺口。

## 5. 证据标准核对（每项五要素）

| 项 | 来源 | 文件:行号+函数 | 调用链/状态转换 | Schema/SQL/事务边界 | 测试结果 | 触发/影响 | 结论 | 分类 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| F04 | A线F04+§9.3.1 | main.go:1-5,187,197,229-255,266,331,546-568；schema.go:57-85 | runMigrate 五事务+FS 发布 | staging/ATTACH 跨库；事务外校验 | 现有 staging 测试存在，go 未执行 | G2 复用工具即偏离冻结 | 成立 | 设计缺口 |
| F05 | A线F05+CASE6 | main.go:243,299（无 legacy） | 未实现表重建 | 引用改写实测 0/1 对照 | probe.log 108 行原始输出，已读 | G2 表重建时 | 部分成立 | 设计待冻结 |
| F06 | A线F06+§24.7.1 | store.go:990,1083,1178,1245；maintain.go:34-64；runner.go:714-727 | archived→超时→deleteSourceRows→CASCADE | sourceDeleteSQL 8 条 + 9 CASCADE | lifecycle_test.go:420-472（未运行） | M1 用 archived 表达退役 | 成立 | 设计缺口（候选） |
| F07 | A线F07+§5.6 | canonical.sql:32-60；store.go:238；taskbook:1199-1239 | srcCols 17 列单结构 | 26 列+UNIQUE(base_url) | Python 只读解析 26 列，实测 | G1 字段映射时 | 部分成立 | 设计待冻结 |
| F08 | A线F08+§2.1 | endpoint.go:1-10,45-51,63-108；canonical.sql:175 | 仅解析/调用，无写库 | Endpoint 无 ID；checks 无 endpoint_id | 生产调用链逐条核实 | G1 实体命名时 | 成立 | 设计待冻结 |

## 6. 收尾门禁与未执行事项

- 收尾 `git -C <wt> status --porcelain`：空（干净）；`git -C <wt> rev-parse HEAD` 仍为 `7a3985c…`。报告只写在 `/opt/data/cache/scratch/3.5.27-review/g0/a-rest.md`，未写入任何 worktree。
- 未执行：`go build ./...`、`go vet ./...`、`go test ./...`、`go test -race ./...`（`go` 不在 PATH）；任务书 §9.3.1 要求的进程级故障注入/真实杀进程恢复演练、WAL 副本端到端迁移、14 张表真实组合表重建演练（均属 G1/G2 且需授权）。
- 未读取 B/C 线中间报告；本结论仅基于冻结代码、任务书与只读证据日志。
- 严格区分：上述 5 项中的设计差异与 12 项补充风险均按“基线事实 / 设计缺口 / 待冻结 / 测试缺口”分类，**没有一项被定性为 3.5.26 生产代码 Bug**；3.5.27 尚未实施（G2 未授权）。
