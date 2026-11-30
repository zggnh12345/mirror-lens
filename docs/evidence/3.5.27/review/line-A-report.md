# Mirror Lens 3.5.27 三线独立审查 — A 线（架构与数据模型）报告

- 审查员：A 线，架构与数据模型（Logical Node / Endpoint 身份、数据迁移、Schema、唯一约束、14 张 source_id 关联表、方案 A/B 映射、迁移原子性与回滚、M1/M2/M3 数据模型影响）。
- 工作树：`/opt/data/cache/scratch/3.5.27-review/wt-A`（HEAD 冻结于 `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`）。
- 证据与临时产物：`/opt/data/cache/scratch/3.5.27-review/line-A/`（不写 worktree）。
- Python：`/opt/hermes/.venv/bin/python3`。容器中 `go` 不在 PATH（`go: not found`），因此本报告不能提供 `go build/vet/test` 的真实执行结果；未把任何"应该能编译/测试通过"写成已验证事实。
- 取证方式：所有结论基于冻结代码、DDL、真实 git 命令输出及本地 SQLite 实测；任务书只用于审查输入，不代替代码事实。

## 1. 启动报告

### 1.1 三 SHA 核验

| 项目 | 期望 | 实测 | 结果 |
| --- | --- | --- | --- |
| 任务书 commit SHA | `1f72046f272b85e3551765f6a9647d6756d9ab18` | `git -C <wt-A> rev-parse 1f72046f272b85e3551765f6a9647d6756d9ab18^{commit}` → `1f72046f272b85e3551765f6a9647d6756d9ab18` | OK |
| 任务书 Blob SHA | `317d566b3aede8eea37b324cdc3bd71c509abb3d` | `git -C <wt-A> ls-tree -r 1f72046...` → `100644 blob 317d566b3aede8eea37b324cdc3bd71c509abb3d  docs/3.5.27-unattended-delivery.md`; `git hash-object taskbook-frozen.md` → `317d566b3aede8eea37b324cdc3bd71c509abb3d` | OK |
| 代码基线 SHA | `7a3985cae60f6a3ff9374d0ddcc32224c007e88a` | `git -C <wt-A> rev-parse HEAD` → `7a3985cae60f6a3ff9374d0ddcc32224c007e88a` | OK |

三项全部通过。任务书 Blob 读取确认：`git cat-file -p 317d566b... | head -1` → `# Mirror Lens 3.5.27 无人值守交付任务书`；冻结副本 sha256 = `eb2717335ae11adf2a02f65b81ed21b34dbff3023956498dd92d4b21e1cd3e9b`（前缀 `eb2717335ae11adf2a02` 匹配）。原始输出见 `line-A/sha-verify.txt`。未读取任何 B/C 线中间报告。

worktree 状态：启动与收尾两次 `git -C <wt-A> status --porcelain=v1` 均为空输出（干净）。只读边界保持：未修改、未提交、未切换 worktree 任何文件。

### 1.2 独立性声明（原文照抄）

「本线实现执行隔离与证据隔离，不读取其他线中间报告；不宣称三个不同模型独立，同一模型可能存在共同判断偏差。」

## 2. 验证过的基线事实（CODE_PROVEN）

### 2.1 Schema 清单（证据：`line-A/schema-inventory.txt`；脚本解析 `internal/store/schema/canonical.sql`）

- `canonical.sql` 共 33 张 `CREATE TABLE`（不含索引）。`sources` 定义于第 32–60 行，共 26 个业务列：`id, base_url, name, site_name, origin, enabled, status, note, github_cap, git_cap, status_at, status_reason, probe_at, created_at, group_id, preferred, trusted, range_at, range_cap, pin_state, pin_ipv4, pin_host, pin_confirmed_at, pin_grace_until, pin_ipv6, pin_at`；第 59 行 `UNIQUE(base_url)`。与任务书 §2.3/§9.7 描述的 26 列和唯一约束一致。
- 14 张含 `source_id` 列的表已逐张定位（表名:行号）：CASCADE 9 张 = `source_realm_policy:65`、`source_host_caps:78`、`trusted_source_mappings:98`、`checks:175`、`proxy_speed:194`、`live_speed:203`、`source_health:259`、`source_health_scope:279`、`registry_host_recovery:290`；无 FK 5 张 = `trusted_mapping_audit:120`、`source_events:249`、`source_health_archive:268`、`blob_integrity_failures:332`、`breaker_state:382`。其中 `blob_integrity_failures.source_id` 还是唯一一个允许 NULL 的列（`source_id INTEGER,`，第 332 行）。
- `schema.Version = "3.5.17"`（`internal/store/schema/schema.go:19`），`CanonicalSchemaHash = bfc7f2f9...4ae`（同文件 :23）；应用版本常量是 `3.5.26`（任务书 §9.3.1 引用）。两者不同，不可混用。

### 2.2 Source 身份的既有语义（决定 A/B 真实冲突面）

- `sources.base_url` 不是纯展示字段：`Store.ByURL` 用 `WHERE base_url=?` 唯一定位 Source（`internal/store/store.go:447`）；`AddSource` 用 `INSERT OR IGNORE ...` + `RowsAffected==0 → ErrExists`（:523, :535）；`Store.Open` 启动时执行 DDL/校验（`store.go:195-224`），明确"运行时不迁移、不补列、不回填"（:204-207）。
- `ChangeEndpoint`（`internal/store/host.go:201-258`）在单一 `BEGIN IMMEDIATE` 事务里同时：改 `sources.base_url/probe_at/status`（:235）、删全部 `source_realm_policy`（:239）、重置 host caps（:243-246）、记录策略变更（:248）、`DELETE FROM checks WHERE source_id=?`（:251）。它是"地址变更=身份失活+历史清理"的现有语义，与 3.5.27 的"新增 Endpoint 不应清理同 Node 其它历史/策略"方向冲突（见 F-03）。
- `CommitHubProbe` 用 `BaseURLSnapshot` 守卫旧结果：`in.BaseURLSnapshot != cur.BaseURL → base_url_changed`（`internal/store/hubcommit.go:58, :152-153`）。多 Endpoint 若仍把 `base_url` 当作唯一网络入口，快照语义必须重新定义。
- `Runner.Run` 先按 Source 聚合（`internal/runner/runner.go:289-302` 注释与实现），`roundBegin` 的 `candidates` 是 `[]int64` 的 Source ID（`internal/runner/round_lifecycle.go:18-30`），`roundRegister` 以 Source ID 写 `members[id]`（`round_lifecycle.go:40-66`），`consensus` 的分母是 `len(items)`（`runner.go:610-634`）。`tryStartTicket` 在 `inflight` 时不并发启动，只合并 rerun（`internal/runner/coord.go:67-80`）。以上均为 B 线并发主责范围，本报告只从数据模型影响角度引用，不替代 B 线结论。
- `internal/endpoint.Endpoint` 是不可变值对象（scheme/host/port，无 DB ID、无生命周期，`internal/endpoint/endpoint.go:35-77`），与任务书要求的"持久化 Endpoint 实体"不是同一概念。G1 若直接复用该类型做数据库实体会造成命名与语义混淆。
- 凭据按 Host 存于文件：`credsDoc.Hosts map[string]cipherRecord`（`internal/secret/creds.go:66-72`）；DB 只存代次/摘要（`registry_host_gen`，`canonical.sql:305-310`）。凭据文件不在 SQLite 事务边界内。

## 3. 问题清单

### F-01 — P0 — `sources.base_url UNIQUE` 与"一 Node 多 Endpoint"直接互斥；A/B 都必须改唯一约束，但 §24.5 未预绑定 `sources.id` 归属，G1 需先裁定才能定 DDL

- **文件:行号**：`internal/store/schema/canonical.sql:32-60`（`UNIQUE(base_url)` 在 :59）；`internal/store/store.go:447, :523, :535`；任务书 §2.3(行 610-620)、§4.1/§4.2(行 810-850)、§5.2.1(行 1100-1120)、§24.5(行 2960-2995)。
- **执行路径与状态转换**：现状 `AddSource` 以 `base_url` 为唯一键：`INSERT OR IGNORE` 命中唯一约束 → `RowsAffected=0` → `ErrExists`；`ByURL` 反查。3.5.27 要求同一 Logical Node 下并存 `https://203.0.113.10:5000` 与 `https://[2001:db8::10]:5000`，它们是不同 `base_url`。只要唯一约束仍在 `sources.base_url`，方案 A（sources=Node）就必须把地址迁到子表并删/改该 UNIQUE；方案 B（sources=Endpoint）则可为每个地址保留一行，但必须新增 Node 父表并决定旧 `sources.id` 是 Endpoint ID 还是新建 Node ID。
- **证据**：
  - `grep -n 'UNIQUE(base_url)' internal/store/schema/canonical.sql` → `59:  UNIQUE(base_url)`；解析输出：`SOURCES_COLS` 26 列，`UNIQUE [(59,...)]`。
  - `Store.ByURL`：`SELECT ... FROM sources WHERE base_url=?`（store.go:447）；`AddSource`：`INSERT OR IGNORE INTO sources(base_url,...)`, `n==0 → ErrExists`（store.go:523,535）。
- **影响范围**：所有以 `base_url` 作身份/去重的管理入口（`api/add_source`、discover 导入）与 SQLite 约束；A/B 两方案都会触发表重建与幂等/回滚设计。`§5.2.1` 第 6/7 条还要求"规范化 Origin 去重"和"跨 Node 相同 Origin 待裁定"，目前 DDL 只对原始字符串唯一，规范化 Origin 无助记/无索引。
- **修订建议**：G1 先冻结 `sources.id` 归属，再二选一并写进 DDL：A=删除 `sources.base_url UNIQUE`，新增 `source_endpoints(origin UNIQUE, ...)`；B=保留 `sources` 为 Endpoint（可放宽/改唯一到规范化 origin），新增 `logical_nodes` 与 `node_id` FK。无论哪种，唯一约束都不能留在"Node 表 + base_url"上；迁移必须含"重复/规范化冲突行中止"分支（§9.3.1 要求）。
- **不确定性**：G1 尚未裁定 A/B 与跨 Node 共享 Origin 策略；本报告不预设 `sources.id` 是 Node ID 还是 Endpoint ID（遵守 §24.5）。

### F-02 — P0 — 14 张 source_id 关联表中 9 张 CASCADE：方案 B 若删除旧 Source 行保存活 Endpoint，CASCADE 会删掉历史/策略/健康；方案 A 也必须重新定义"删除 Node"的级联边界

- **文件:行号**：`canonical.sql:65,78,98,175,194,203,259,279,290`（CASCADE）；`canonical.sql:120,249,268,332,382`（无 FK）；`internal/store/store.go:1239-1271`（`sourceDeleteSQL` 显式删除 8 张表）；`internal/store/host.go:239,251`（改地址删策略/checks）；任务书 §9.7(行 1930-1985)、§24.7.1 M-01/X03(行 3120-3140)。
- **执行路径与状态转换**：SQLite 外键 `ON DELETE CASCADE` 在 `Store.Open` 中被打开（`store.go:195` `_pragma=foreign_keys(1)`）。现状 `DeleteSource` 只删 8 张表（`store.go:1245-1253`），其余依赖 CASCADE。`checks` 既有 CASCADE 又被显式 `DELETE`（注释 :1241-1243："checks 有 CASCADE，但老库可能没开 foreign_keys，也一并清掉"）。M2（删除旧行）下：若旧 `sources.id` 仍被 9 张表引用且删旧 Source，CASCADE 立即删除 `checks`、`source_realm_policy`、`source_host_caps`、`trusted_source_mappings`、`source_health`、`source_health_scope`、`registry_host_recovery`、`proxy_speed`、`live_speed`。必须先把这些行改挂到新 Node/Endpoint 或调整 FK；仅 `endpoint_id` 加列不足（§9.7 规则 4）。无 FK 的 5 张表（`trusted_mapping_audit`、`source_events`、`source_health_archive`、`blob_integrity_failures`、`breaker_state`）不会被级联，但也不会被 `sourceDeleteSQL` 全部覆盖（例如 `breaker_state` 只在 `sourceDeleteSQL` 中显式删；`trusted_mapping_audit`、`source_health_archive` 不删，作为历史保留），迁移必须逐表决定保留/改挂/新增映射。
- **证据**：`schema-inventory.txt` 输出逐表列出 9 CASCADE / 5 NO_FK；`git grep` 显示 `sourceDeleteSQL` 8 条 DELETE 语句（store.go:1245-1253）。`blob_integrity_failures.source_id INTEGER`（可 NULL）是其特殊点。
- **影响范围**：A/B 两方案的全部历史与审计；M1（保留退役行）看似规避 CASCADE，但退役行若复用 `status='archived'`，会被 `CleanupArchivedCandidates`/`CleanupArchivedSourceTx` 在保留期后删除（`store.go:990, :1083`），同样触发级联；这是 §24.7.1 明确点名的 M1 陷阱。
- **修订建议**：输出逐表迁移矩阵：每张表标注"保留原 source_id / 改挂 node_id / 改挂 endpoint_id / 双列"，并为 9 张 CASCADE 表给出"先改挂再删旧行"的 SQL 顺序；对无 FK 表给出显式处理。M1 退役身份不得用 `archived` 状态；若用，必须证明清理流程不会命中。
- **不确定性**：旧行是否物理删除（M1/M2）仍未冻结；"历史只保留原 ID"和"查询层聚合"的边界属 G1，未确认。

### F-03 — P0 — `ChangeEndpoint` 把"改地址"实现为删策略+清 checks+重置 caps；直接复用为 3.5.27 的 `UpdateEndpoint` 会破坏 Endpoint 独立历史和 Host 级授权，且与"新增 Endpoint"语义相反

- **文件:行号**：`internal/store/host.go:196-258`（函数注释与实现，DELETE policy :239、DELETE checks :251、caps 重置 :243-246）；`internal/store/hubcommit.go:58,152-153`（BaseURLSnapshot 守卫）；任务书 §24.7.1 X09(行 3138)、§6.8(行 1400-1460)、§9.4(行 1890-1920)。
- **执行路径与状态转换**：API `PATCH` → `Engine.ChangeEndpoint`（`internal/runner/manage.go:91-95`）→ `Store.ChangeEndpoint`（事务）：读 status/base_url → 若 `archived` 拒绝 → 若未变直接返回 → `UPDATE sources SET base_url=?,probe_at=0,status=?` → `DELETE source_realm_policy` → 更新 caps → `DELETE checks` → COMMIT → 回到 `coordinateSource` 做 `invalidateLocked` + Round guard.commit（`manage.go:44-87`）。即"地址变更"是破坏性身份替换：历史清零、授权清零。
- **证据**：`grep -n 'DELETE FROM checks\|DELETE FROM source_realm_policy\|UPDATE sources SET base_url' internal/store/host.go` → `235,239,251`；`hubcommit.go:152-153` 快照守卫。
- **影响范围**：方案 A 若把新 Endpoint 加到 `source_endpoints`，则"编辑 Endpoint 地址"应只影响该 Endpoint；直接复用现有 `ChangeEndpoint` 会把整个 Node 的 Realm policy 与 checks 清空。方案 B 下旧 `sources.id` 变 Endpoint ID 时，"旧 Source 的 edits"更不能复用为 Node 级更新。X09 已被任务书列首个阻断项，本线从数据模型侧独立证实其必要性。
- **修订建议**：新增 Endpoint 级"地址变更/退役重建"原语：明确"新建 Endpoint + 退役旧 Endpoint"或"同 Endpoint bump generation + 地址历史"（§5.2.1 第 8 条待 G1 二选一）；`ChangeEndpoint` 保留为 legacy/单 Endpoint 场景，禁止包装成 `UpdateEndpoint`。审计/历史不得随地址编辑删除。
- **不确定性**：G1 未冻结地址变更身份规则；B/C 线可能对同一代码有语义层结论，本线只陈述物理副作用，不替 C 线裁定权限语义。

### F-04 — P1 — `cmd/db-migrate` 当前是 staging + ATTACH + publishNoClobber 的多事务路径，与 §9.3.1 冻结的单库单事务原地重建直接冲突；任务书必须把它标为"待实现目标"，不能当作现状

- **文件:行号**：`cmd/db-migrate/main.go:1-5`（文件头自述只读旧库、新建目标库）、`:187,197`（旧库 `mode=ro&query_only(1)`）、`:227-241`（建 `tmp` staging，`mode=rwc`）、`:243` `foreign_keys=OFF`、`:247` `EnsureFresh`、`:251` `ATTACH DATABASE ... AS src`、`:299` `foreign_keys=ON`、`:317` Verify、`:331` `publishNoClobber`；事务切分 `:638,1061,1134,1232,1312,1491`（6 处 `db.Begin()`/`target.Begin()`，无 `BEGIN IMMEDIATE`）；`publishNoClobber` 定义 `:546-570`。任务书 §9.3.1(行 1800-1900)。
- **执行路径与状态转换**：`runMigrate` 顺序：校验旧库指纹 → 只读打开旧库 → 创建 `<out>.tmp-<pid>` → `EnsureFresh`（独立事务，建 DDL + schema_meta）→ `ATTACH src` → `copyAll`（独立事务，跨库 INSERT SELECT，逐表行数/content hash 校验）→ `backfillHostCaps`（独立事务）→ `backfillPolicies`（独立事务）→ `backfillTrustedMappings`（独立事务）→ `rebuildSequences`（独立事务）→ `foreign_keys=ON` → `checkIntegrity` → `schema.Hash`/`Verify` → `finalizeTargetMeta`（无显式事务的 UPDATE）→ `target.Close()` → `publishNoClobber`（sync + os.Link + 清理）。任意一步失败只删 tmp，旧库未被写入。
- **证据**：`line-A/migration-path.txt` 真实输出列出上述阶段与 6 处事务边界；`grep -rn 'BEGIN IMMEDIATE' cmd/db-migrate/` 无结果。`publishNoClobber` 用 `os.Link(tmp,out)` 原子发布（main.go:546-570）。
- **影响范围**：这是"迁移执行模型"层面的 P1：冻结文本要求单库原地、唯一 `BEGIN IMMEDIATE`、同一事务内 DDL+转换+校验+schema_meta、禁止 staging/ATTACH/publishNoClobber。当前工具全部相反。若 3.5.27 复用该工具而不重写，G2 会产出"与冻结规范不同"的迁移；若 G1 按冻结文本重写，需补：事务内表重建（含 legacy_alter_table 策略）、提交前 `foreign_key_check`/`integrity_check`/行数/映射/唯一性、进程级故障注入与恢复。
- **任务书自身的边界**：§9.3.1 同时明确"单事务只保证 DB 内部原子性"；凭据文件（Host 级，见 §2.2）、缓存目录、运行状态、secret.key 等外部副作用不在 DB 事务内。旧 staging 路径的旧库只读保护（`main.go:187,197`）在原地可写模型下被放弃，任务书已把它列为必须显式接受的安全属性变化；这不是代码 bug，而是设计约束，须在 G1 冻结结论中记录。
- **修订建议**：G1 冻结结论中把 `cmd/db-migrate` 现状标为 BASELINE_FACT（不是目标模型），给出新工具/新模式的完整执行顺序与备份策略（`VACUUM INTO` 或 SQLite backup API，禁止 `cp` 主库），并单独列外部副作用清单（凭据/缓存/secret.key/服务停止窗口）。
- **不确定性**：§9.3.1 的 SQLite 实测证据文档位于最终 `docs/evidence/3.5.27/` 路径，冻结基线中并无该目录；只能核实代码事实，不能核实任务书所称的原始实测归档（该归档属 G0/G1 交付物）。

### F-05 — P1 — 表重建算法中 `legacy_alter_table` 两种策略必须显式冻结；实测证明 `foreign_keys=OFF` 下默认 RENAME 仍改写子表 FK 与视图引用

- **文件:行号**：任务书 §9.3.1 "表重建算法"段（行 1840-1865）；`cmd/db-migrate/main.go:243,299`（仅操作 `foreign_keys`，无 `legacy_alter_table` 设置）；`internal/store/schema/canonical.sql` 中 9 张 CASCADE 子表（见 F-02 行号）。
- **执行路径与状态转换**：若 G2 采用"新建表 → 复制 → DROP 旧表 → RENAME 新表"路径且沿用当前代码的 `PRAGMA foreign_keys=OFF`，默认 `legacy_alter_table=0` 会让 SQLite 在 RENAME 时改写其它对象的引用。本地实测（`line-A/probes.txt`）：legacy=0 时 `child` 的 `REFERENCES parent(id)` 变成 `REFERENCES "parent_new"(id)`，视图 `v` 同步变成 `SELECT id FROM "parent_new"`；legacy=1 时两者均保持 `parent`。这与任务书 §9.3.1 CASE 6 结论一致。注意该实测只覆盖单纯 RENAME，不覆盖完整重建+索引/触发器恢复；后者仍是 G0/G1 待冻结项。
- **证据**：`probes.txt` 输出：
  - `legacy=0 readback=(0,)` → `child CREATE TABLE child(pid INTEGER REFERENCES "parent_new"(id))`、`v CREATE VIEW v AS SELECT id FROM "parent_new"`。
  - `legacy=1 readback=(1,)` → 两者均保持 `parent`。
  - 当前代码 `grep 'legacy_alter_table' cmd/db-migrate/` → 无结果。
- **影响范围**：所有涉及 `sources` 唯一约束、新增 `source_endpoints`/`logical_nodes` 的表重建；9 张 CASCADE 子表加索引（`idx_checks_src_ts` 等 `canonical.sql:397-399`）与任何视图/触发器。若策略未冻结，实施者可能写出"外键静默指向错误表"的迁移。
- **修订建议**：G1 明确二选一并在代码中固化：事务外 `PRAGMA legacy_alter_table=ON`（读回实际值为 1）或事务内显式枚举/恢复全部索引/视图/触发器定义；提交前 `PRAGMA foreign_key_check` + `integrity_check` 双检（当前 `checkIntegrity` 在 `main.go:1515-1528` 已检查两项，可复用其 SQL 形式但须移入同一事务）。
- **不确定性**：未对完整 14 张表组合做逐表 RENAME 演练（需 G0 真实库）；本报告只证明 RENAME 引用改写机制，不宣称完整算法已验证。

### F-06 — P1 — M1 候选倾向在数据模型上有"退役行清理"陷阱：复用 `status='archived'` 会让保留的旧 Source 被现有归档清理流程删除并触发 CASCADE

- **文件:行号**：`internal/store/store.go:990-998`（`CleanupArchivedCandidates` `WHERE status='archived' AND status_at>0`）、`:1016-1076`（`ArchiveStaleSourceTx` 写 archived）、`:1083-1110`（`CleanupArchivedSourceTx` 复核后调 `deleteSourceRows`）、`:1178-1215`（`CleanupArchived`）、`:1245-1253`（`sourceDeleteSQL`）；任务书 §24.7.1 M1 段（行 3128-3134）、§4.5 D1(行 900-1000)、§2.2 M1 定位(行 430-435)。
- **执行路径与状态转换**：若合并采用 M1"保留退役行"，且把旧 Source 标记为 `status='archived'`，则后台 janitor/清理流程按 `status_at <= before` 选中它 → `CleanupArchivedSourceTx` 在同一事务复核后执行 `deleteSourceRows` → 删除 `sources` 行 → CASCADE 删除 9 张子表历史（F-02）。即"保留旧 ID 以便追溯"被现有清理策略静默撤销。
- **证据**：`store.go:992` SQL 原文 `WHERE status='archived' AND status_at>0 AND status_at<=? ORDER BY id`；`store.go:1083-1105` 事务内复核并删除；`sourceDeleteSQL` 8 条 DELETE。
- **影响范围**：M1 与 D1 的"保留退役行"分支；所有 9 张 CASCADE 历史；审计可追溯性。M2（删除旧行+别名表）不受此陷阱影响，但需 F-02 的先改挂。
- **修订建议**：为退役定义独立状态（如 `status='retired'`）和独立清理策略，或修改清理候选查询显式排除退役 ID；禁止用 `archived` 表达"合并后保留的旧身份"。G1 冻结 D1 时一并冻结退役身份与清理边界。
- **不确定性**：janitor 的调度周期与调用入口未逐行追踪（属运维/清理线），本报告只证明"一旦写成 archived 就会命中候选 SQL"。

### F-07 — P2 — `sources` 26 列中约 13 列为网络/探测状态，方案 A 若不拆分会造成 Node 级与 Endpoint 级状态混淆；方案 B 需决定这些列是迁往 Endpoint 还是聚合到 Node

- **文件:行号**：`canonical.sql:32-60`（字段列表）；任务书 §5.6 sources 字段迁移裁定表(行 1195-1240)、§5.4(行 1160-1175)。
- **执行路径与状态转换**：现状 `sources` 单表同时承载：Node 类配置（`name/site_name/origin/group_id/preferred/trusted/enabled`）、网络入口（`base_url`）、网络/探测状态（`status/status_at/status_reason/probe_at/github_cap/git_cap/range_at/range_cap/pin_*`）。`srcCols`（`store.go:238`）一次 SELECT 把 17 列扫进一个 `Source` 结构；`ListSources` 再把 checks/events 按 Source ID 聚合（`store.go:244-370`）。若方案 A 仅新增 `source_endpoints` 子表而不拆分这些列，"同 Node 两个 Endpoint 的健康/延迟/熔断"仍无处安放；若方案 B 把全部列留给 Endpoint，Node 的聚合状态与 `enabled/preferred/trusted` 归属需新建列。
- **证据**：26 列解析输出（F-01）；`srcCols` 原文 `id,base_url,name,origin,enabled,status,note,github_cap,git_cap,preferred,status_at,status_reason,probe_at,created_at,site_name,group_id,trusted`。
- **影响范围**：Store API 草案（`CreateNode`/`AddEndpoint`/`AggregateNodeStatus`）字段来源；UI 展示；迁移映射表 §5.6。
- **修订建议**：按 §5.6 逐字段给出"旧列 → Node 列 / Endpoint 列 / Host 关系"映射，并标明 `status` 类为聚合重新计算而非复制；未裁定字段标 `TO_VERIFY`，不得用"保留 A 全部字段、B 只贡献地址"的简化规则。
- **不确定性**：G1 未冻结字段裁定；本报告只给出物理列清单与现有读取路径，不替 C 线裁定信任/Realm 语义。

### F-08 — P2 — `internal/endpoint.Endpoint` 是值对象、无 DB ID；M1/M2/M3 若直接把它当持久化实体会混淆身份层，且 3 种模型对数据模型的要求不同

- **文件:行号**：`internal/endpoint/endpoint.go:1-14`（包注释明确四概念边界）、`:35-77`（`Endpoint` 结构只有 scheme/host/port）、`:78-90`（`Origin()` 规范化）；任务书 §2.1(行 150-180)、§2.2 B(行 405-435)、§5.2.1(行 1090-1125)。
- **执行路径与状态转换**：现状 `endpoint.Parse` 类函数只做地址规范化，无持久化；Runner/Store 的探测对象来自 `store.Source` + `base_url` 字符串。M1（Node 级单飞 + Endpoint 顺序探测）对数据模型要求最低：仍需 Endpoint 主键、归属 Node、状态/历史维度；M2（每 Endpoint 独立槽位）要求 `endpoint_id` 出现在 checks/health/breaker/ticket；M3（Node 内有限并发）还要求新的提交权原语与票据维度。无论哪个模型，`checks` 没有 `endpoint_id` 就无法追踪实际入口（任务书 §9.4 R1-06 已冻结该要求），当前 `checks` 只有 `source_id`（`canonical.sql:175`）。
- **证据**：`endpoint.go` 结构定义（无 ID 字段）；`canonical.sql:173-191` `checks` 列无 `endpoint_id`；`runner.go:610-634` consensus 分母按 items 长度。
- **影响范围**：Schema 新表设计、Store API 草案、M1/M2/M3 取舍。
- **修订建议**：为持久化实体另命名（如 `SourceEndpoint` / `EndpointRow`，ID/generation/health/lifecycle），与 `internal/endpoint.Endpoint` 值对象分离；M1 候选倾向不能免除 `endpoint_id` 与 Node 单票守卫。
- **不确定性**：M1/M2/M3 的并发证据属 B 线主责；本线只陈述其对 Schema 的最小需求，不评价并发安全性。

## 4. 无法确认的事项（不猜测填充）

- G0/G1 尚未执行：A/B 方案、旧 `sources.id` 归属、M1/M2/M3 选择、`N`（Endpoint 上限）、跨 Node 相同 Origin 是否允许、Realm policy / Host caps 主键归属（Node×Host 还是 Endpoint×Host）均为任务书标注的 `TO_VERIFY`/`G1 待冻结`，本报告不裁定。§24.5 已解除预绑定，`sources.id` 在本报告中始终按"现有 Source ID，目标归属待 G1"处理。
- 任务书 §9.3.1 引用的 SQLite 实测证据（`docs/evidence/3.5.27/migration-transaction-boundary-evidence.md`、`sqlite-migration-probe.py/.log`）不在冻结代码基线中；不能核实其原始输出，只能核实任务书文字与本地独立实测的 RENAME 机制（F-05）。
- `go` 未安装：`go build ./...`、`go vet ./...`、`go test ./...`、`go test -race ./...` 未执行；不能声称基线可构建/测试通过或失败。
- 真实生产数据的行数、重复 Origin 情况、孤儿记录数量未检查（需单独授权；本报告只用 DDL 与代码路径）。
- 凭据文件与 secret.key 的落盘/轮换具体路径未做完整调用链审计（属 C/运维边界）；本报告只确认凭据按 Host 存文件、不在 SQLite 事务内（§2.2）。
- 未读取 B/C 线任何中间报告；若后续交叉复核发现与物理结构事实冲突，按 §24.6.5 标 `BLOCKED_DESIGN_CONFLICT` 交由汇总者处理。

## 5. 结论摘要

- 冻结三 SHA 全部 OK，worktree 干净，独立性与只读边界保持。
- 基线物理事实已 CODE_PROVEN：33 张表、`sources` 26 列 + `UNIQUE(base_url)`、14 张 `source_id` 表（9 CASCADE/5 无 FK）、`ChangeEndpoint` 的破坏性状态转换、多事务 staging 迁移、`Endpoint` 值对象、M1 退役行清理陷阱。
- 问题统计：P0 3 条（F-01/F-02/F-03）、P1 3 条（F-04/F-05/F-06）、P2 2 条（F-07/F-08），合计 8 条。
- 本线不宣称 A/B 已有最优解；所有未冻结事项保持 `TO_VERIFY`，等待 G0/G1 与交叉复核。
