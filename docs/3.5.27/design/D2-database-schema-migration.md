# D2 — Schema 与单轨单事务迁移（G1-2，Agent A，PROPOSED）

- 文档性质：**专项设计提案（PROPOSED 层）**。只提出迁移规格与算法，不批准任何 DEC；A/B 双轨要点并列，不预选。
- 冻结基线：任务书 blob `317d566b3aede8eea37b324cdc3bd71c509abb3d` / 代码基线 `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`。**唯一 Schema 权威** `internal/store/schema/canonical.sql`（基线 402 行、33 张 `CREATE TABLE`），本文所有表名/PK/FK 均以该文件为准。
- 输入依据：G1 计划书 §2/§3/§5.3（R-09 精确等式）/§7/§8/§9；`D1-node-endpoint-model.md`（身份/字段映射输入）；G0 `a-p0.md`（A-F01/02/03）、`a-rest.md`（A-F04/05/06、R-01~R-11）、`OPEN-ITEMS.md`（R-09 等）；冻结任务书 §9.3.1/§9.4/§9.5/§9.6/§9.7/§24.5；`review/architecture-review.md §3.4`。
- 规则前缀：本文统一使用 `DB-xxx`（数据库 Schema 与迁移域）；数据模型规则引用 D1 的 `DM-xxx`，不跨域混用。
- 中立性：方案 A（删 `base_url UNIQUE`、新增 `source_endpoints`）与方案 B（新增 `logical_nodes`、旧 `sources` 转 Endpoint）在 §3 分别给出迁移要点；两方案共用 §4 的 14 表动作矩阵（动作方向按 A/B 列区分）。

---

## 1. 设计目标

**解决什么**

1. 给出 `canonical.sql` 中 **14 张含 `source_id` 的表逐表迁移动作**（PK / FK / ON DELETE / 行数对照 / 冲突处理），覆盖 9 张 CASCADE 与 5 张无 FK（A-F02）。
2. 给出**完整可执行单事务序列**：每步输入状态、SQL、成功后状态、失败回滚行为、必须保持的数据不变量、禁止事务外执行的操作（计划书 §2 补充要求、任务书 §9.3.1）。
3. 落实 R-09 精确等式 `seq_new = max(seq_old, max(id)_new)`，覆盖**所有 AUTOINCREMENT 表含空表**，禁止 SQL NULL 参与（计划书 §5.3）。
4. 冻结表重建算法的引用保留策略（A-F05：默认 `legacy_alter_table=0` 会改写子表 FK/视图/触发器引用；二选一并冻结）。
5. 保证 M1 退役行不被 `CleanupArchived*` 误删触发级联（A-F06）、WAL 备份不破坏原库、进程被杀可恢复。

**不解决什么**

- 不裁定 A/B、M1/M2、跨 Node 同 Origin 的最终值（DEC-001/002/003/008/009 仍 OPEN/PROPOSED）。
- 不定义运行时状态机、投票/代次算法、安全授权与缓存键实现（D3~D8）。
- 不改生产代码/Schema/数据库、不执行迁移、不授权 G2、不修改冻结任务书与 G0 证据。

---

## 2. G0 现状事实（证据编号 + 代码锚点）

| 事实 | G0 证据编号 | 锚点 | 结论 |
| --- | --- | --- | --- |
| `sources.base_url UNIQUE`；删除冲突中止；表重建必需 | A-F01 | `canonical.sql:59`；`store.go:446-537`；`a-p0.md §A-F01` | 删 UNIQUE 触发表重建（SQLite 无 `ALTER TABLE DROP CONSTRAINT`） |
| 9 张 CASCADE / 5 张无 FK；删 `sources` 行 9 张全丢 | A-F02 | `canonical.sql:64/77/96/173/192/201/258/278/289`（CASCADE）与 `:117/247/267/326/381`（无 FK）；`store.go:1245-1254`；`a-p0.md §A-F02` 实测 | 必须先改挂再删旧行；无 FK 表须显式处理 |
| 当前迁移工具是 staging+ATTACH+多事务+文件发布，与 §9.3.1 相反 | A-F04 | `cmd/db-migrate/main.go:187/229/243/247/251/1061/1134/1232/1312/1491/299/302/331/546-568`；`a-rest.md §1` | 标为 `BASELINE_FACT`，不可直接沿用 |
| 代码无 `legacy_alter_table` 处理；默认 RENAME 改写引用 | A-F05（部分成立） | `a-rest.md §2`；探针 CASE 6（默认 0→改写 `parent_new`，legacy 1→保持 `parent`） | 必须二选一冻结 |
| archived 退役行过保留期被删并级联 | A-F06 | `store.go:990/1083/1178/1245`；`maintain.go:34-64`；`runner.go:714-727`；`a-rest.md §3.1` | 退役行不得用 `archived` |
| `rebuildSequences` 先 DELETE 再按 `max(id)` 重建；无回归断言 | R-09（P1） | `cmd/db-migrate/main.go:1470-1513`；`canonical.sql:117-125 trusted_mapping_audit`；`a-rest.md §4 R-09` | 破坏 AUTOINCREMENT 不复用语义，审计 `source_id` 有身份混淆风险 |
| 14 表迁移顺序未冻结；`copyAll` 按表名排序、在 `foreign_keys=OFF` 下插入 | R-11 | `main.go:807-905/1066-1099`；`a-rest.md §4 R-11` | 必须按"父表→无 FK 表→CASCADE 子表"依赖顺序 |
| 事务内 `PRAGMA foreign_keys=ON` 实测仍为 0；无 `VerifyTx` | R-01/R-02 | `main.go:243/299/302-319`；`schema.go:109-128/187`；探针 CASE 2/5/8/9 | 事务外设 OFF、提交后新连接读回 1 |
| WAL 下 `BEGIN IMMEDIATE` 不挡读；`cp` 主库得到不完整库 | R-05/CASE 10 | 探针 CASE 7/10；`a-rest.md §4` | 停服+独占窗口为必要条件；备份用 `VACUUM INTO`/backup API |

---

## 3. 目标模型与逐表迁移动作

### 3.1 Schema 变更总表（A/B 并列）

| 变更项 | 方案 A | 方案 B | 规则 |
| --- | --- | --- | --- |
| Node 表 | `sources` 复用为 Node（去 `base_url UNIQUE`，去掉/迁出 Endpoint 级字段） | 新增 `logical_nodes`（`node_id` AUTOINCREMENT 或显式 ID，`name/origin/provenance/...`） | DB-001 |
| Endpoint 表 | 新增 `source_endpoints`（`endpoint_id`、`node_id`、`normalized_origin`、`endpoint_variant`、`endpoint_gen`、`pin_*`、`range_*`） | `sources` 复用为 Endpoint（保留旧 `sources.id` 为 `endpoint_id`），新增 `node_id` 列 | DB-002 |
| 旧 ID | `legacy_source_id = sources.id = node_id` | `legacy_source_id = 旧 sources.id = endpoint_id`；`node_id` 新建 | DB-003 |
| 身份别名 | `source_id_aliases(legacy_source_id, node_id, endpoint_id, kind, created_at)`，A 下 endpoint_id 为初始 Endpoint，B 下 node_id 为新父表 ID | 同左 | DB-004 |
| `base_url UNIQUE` | 删除；改 `(node_id, normalized_origin, endpoint_variant)` 唯一（在 Endpoint 表） | 同左（在复用 `sources` 的 Endpoint 表）；不可只删约束不建新唯一键 | DB-005 |
| `checks.endpoint_id` | 新增必填列，旧行只映射初始 Endpoint，不复制 | 同左 | DB-006 |
| 代次列 | Node 表 `node_gen`、Endpoint 表 `endpoint_gen`；Host 代次表保持按 Host | 同左 | DB-007 |
| 投影列 | `status/status_at/status_reason/probe_at/trusted` 迁移时不作为权威复制，按 D1 §3.4 重算 | 同左 | DB-008 |

### 3.2 表重建策略冻结（A-F05 必答）

**PROPOSED：选择"事务外 `PRAGMA legacy_alter_table=ON` + 读回实际值=1"路径**，即重建 `sources` 前在事务外设置并验证 `legacy_alter_table=1`，使 `ALTER TABLE ... RENAME TO sources` 不改写其它对象的引用；事务内仍显式枚举并恢复全部索引/触发器/视图定义作为二次保障。理由：探针 CASE 6 已实测两条路径有效，legacy 路径减少需要枚举的对象数量、降低漏恢复风险；但**提交前 `foreign_key_check` + `integrity_check` 两条路径都必须执行**，且必须按父子组合逐一演练（含本文 §3.3 涉及的 9 张 CASCADE 表）。此项仍属待联合评审确认的 PROPOSED，不得写成已冻结事实（DB-009）。

若联合评审改选"事务内显式枚举恢复"路径，则必须把每个视图/触发器/索引的原定义纳入迁移输入指纹，且在 RENAME 后逐项核对 `sqlite_master`；禁止笼统写"关闭外键即可"（任务书 §9.3.1:1884）。

### 3.3 14 张 `source_id` 表逐表动作矩阵（A/B 列分别给出）

表头说明：**现 PK/FK** 来自 `canonical.sql`；**动作** 是迁移事务内对旧 `source_id` 的处理；`legacy_source_id` 表示保留原始身份值（审计用）；`node_id`/`endpoint_id` 表示按 D1 §3.2 映射后的新外键。所有动作**先于删除旧 Source 行**执行（DB-010）。

| # | 表（行号） | 现 PK | FK/ON DELETE | 方案 A 动作 | 方案 B 动作 | 需 endpoint_id | 历史语义/冲突处理 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | `source_realm_policy`(:64) | `(source_id,host)` | CASCADE (:65) | 加/改 `node_id`，PK→`(node_id,host)`；`source_id`→`legacy_source_id` 保留；FK→`sources(id)`(Node) | 加 `node_id`，PK→`(node_id,host)`；旧 `source_id`→`legacy_source_id`；同 `(node_id,host)` 两行内容一致折叠、冲突中止 | 否（D1 DM-006 共用一行） | 逐 Host 确认，禁止并集；冲突即中止事务 |
| 2 | `source_host_caps`(:77) | `(source_id,host)` | CASCADE (:78) | 同 #1，PK→`(node_id,host)`；CHK 列原样保留 | 同 #1（B 侧重命名 `node_id` 来自新父表） | 否（共用一行） | 保留原 Host 判定；不因 Endpoint 增加复制 |
| 3 | `trusted_source_mappings`(:96) | `(registry_host,source_id)` | CASCADE (:98) | PK→`(registry_host,node_id)`；旧 `source_id`→`legacy_source_id` | 同 A；两旧 ID 折叠同一 `(host,node_id)` 时内容一致才折叠，冲突中止 | 否（任务书 §9.7 明确"否"） | 禁止并集；`priority/valid_*` 保留 |
| 4 | `trusted_mapping_audit`(:117) | `id` AUTOINCREMENT | 无 FK | 原行不动：`source_id`→改名 `legacy_source_id`；补 `node_id`/`endpoint_id` 可空查询列；ID 序列按 DB-016 恢复 | 同 A（旧 ID 即 Endpoint ID；`legacy_source_id` 不重写） | 可选 | **只增不改**；无 FK 故不受级联；ID 重用风险最高（R-09） |
| 5 | `checks`(:173) | `id` AUTOINCREMENT | CASCADE (:175) | 新增必填 `endpoint_id`；旧 `source_id` 改挂为 Node FK（或保留 legacy + 新 `node_id`）；旧行只映射初始 Endpoint | 新增必填 `endpoint_id`（旧 `sources.id`）；新增 `node_id` FK 指向父表；旧 `source_id` 即 `endpoint_id` | **是（R1-06）** | 旧行只归初始 Endpoint，禁止复制到后加 Endpoint；先改挂再删旧行 |
| 6 | `proxy_speed`(:192) | `id` AUTOINCREMENT | CASCADE (:194) | `endpoint_id` 填初始 Endpoint；`source_id` 改挂 Node 或保留 legacy | 旧 `source_id` 即 `endpoint_id`；补 `node_id` | 是（候选，PROPOSED 填） | 保留原 Endpoint 指标归属 |
| 7 | `live_speed`(:201) | `id` AUTOINCREMENT | CASCADE (:203) | 同 #6 | 同 #6 | 是（候选，PROPOSED 填） | 同上 |
| 8 | `source_events`(:247) | `id` AUTOINCREMENT | 无 FK | 原 `source_id` 改名 `legacy_source_id`；补 `node_id`/`endpoint_id` 可空；不删不改 | 同 A | 可选 | **只增不改**；事件发生时身份不可变 |
| 9 | `source_health`(:258) | `(source_id,family)` | CASCADE (:259) | PK→`(endpoint_id,family)`（PROPOSED）；`source_id`→`node_id` 或 `legacy_source_id`；Node 健康为投影不建权威行 | PK→`(endpoint_id,family)`；旧 `source_id` 即 `endpoint_id`；补 `node_id` 可空 | 是（候选） | 保留原 Endpoint 状态；禁止复制健康到新 Endpoint |
| 10 | `source_health_archive`(:267) | `(source_id,family,batch)` | 无 FK | 旧 `source_id`→`legacy_source_id`；加 `endpoint_id` 到 PK（PROPOSED `(endpoint_id,family,batch)`）；原行不动 | 同 A | 是（候选） | **只增不改**；不改变原始归属 |
| 11 | `source_health_scope`(:278) | `(source_id,family,scope,gen)` | CASCADE (:279) | PK→`(endpoint_id,family,scope,gen)`；`gen` 语义交 D3/D4 | 同 A，旧 `source_id` 即 `endpoint_id` | 是（候选） | 保留 scope 语义与代次 |
| 12 | `registry_host_recovery`(:289) | `(source_id,family,scope)` | CASCADE (:290) | PK→`(node_id,family,scope)`（Host 级恢复按 Node×Host，PROPOSED）；旧 `source_id`→`legacy_source_id` | 同 A（`node_id` 来自新父表） | 否（Host 级） | 保留恢复代次；按 Host 逐项迁移 |
| 13 | `blob_integrity_failures`(:326) | `id` AUTOINCREMENT | 无 FK（`source_id INTEGER` 可 NULL） | `source_id` 改名 `legacy_source_id`（NULL 原样保留）；补 `node_id`/`endpoint_id` 可空；不删不改 | 同 A | 可选 | **只增不改**；NULL 不得被强制填值 |
| 14 | `breaker_state`(:381) | `(source_id,kind)` | 无 FK | PK→`(endpoint_id,kind)`（PROPOSED）；`source_id`→`legacy_source_id` | 同 A | 是（候选） | 保留原熔断状态；不依赖级联 |

补充风险提示：`trusted_mapping_audit`/`source_events`/`source_health_archive`/`blob_integrity_failures` 四张只增不改表与新别名表一起构成历史身份链；`sourceDeleteSQL`（`store.go:1245-1254`）显式删的 8 张中，有 3 张是 CASCADE 表（policy/checks/health），迁移后删除 Endpoint 时凡 FK 指向 Node/Endpoint 的表要按新 PK 重算级联目标（DB-011）。

### 3.4 字段拆分映射

严格采用 D1 §3.4 的 26 列归类表。`base_url` → 初始 Endpoint 的 `normalized_origin`+`endpoint_variant`（Node 展示名保留在 `name`）；`pin_*` 七列与 `range_at/range_cap` → 初始 Endpoint；`status/status_at/status_reason/probe_at/trusted` 为投影，迁移时重算不复制；`origin` → Node provenance（不是 Endpoint Origin）。冲突数据（双首选、不可折叠的 `(node_id,host)` 映射、未知 origin 枚举）一律中止事务（DB-012），不得静默丢弃（任务书 §9.3.1:1896）。

---

## 4. 规则定义

| 编号 | 规则 | 依据 |
| --- | --- | --- |
| DB-001 | Node 表与 Endpoint 表按 A/B 方案分别创建/复用；`sources` 语义必须在迁移后唯一确定，不允许一张表同时表示两层。 | D1 DM-001/011；A-F01 |
| DB-002 | Endpoint 持久化实体必须有 `endpoint_id` 与 `endpoint_gen`；值对象 `internal/endpoint.Endpoint` 不写库。 | A-F08；任务书 §9.4 |
| DB-003 | 旧 `sources.id` 按 A/B 映射为 `node_id` 或 `endpoint_id`；另一层 ID 新建；关系写入 `source_id_aliases`。 | D1 §3.2；任务书 §24.5 |
| DB-004 | `source_id_aliases` 与实体行在同一事务写入；别名只读，不构成双轨可写层。 | 任务书 §9.3.1 双轨三定义 |
| DB-005 | `UNIQUE(base_url)` 必须删除，替换为 `(node_id, normalized_origin, endpoint_variant)`；不同 Node 可共享 Origin。 | A-F01；D1 §3.5 |
| DB-006 | `checks` 必须具备非空 `endpoint_id`；旧行仅映射初始 Endpoint，禁止复制。 | 任务书 §9.4 R1-06；A-F02 |
| DB-007 | Node/Endpoint/Host 代次列按 D1 §3.6 落表；RENAME 后 FK/索引/触发器/视图引用逐项校验。 | B-04；A-F05 |
| DB-008 | 投影列迁移时不复制权威值；Node 状态由 D5 重算。 | 任务书 §5.6；D1 DM-015 |
| DB-009 | 表重建引用保留策略 PROPOSED 为事务外 `legacy_alter_table=ON` + 读回=1，且事务内显式恢复索引/触发器/视图；与显式枚举策略二选一，禁止二者都不做。 | A-F05；探针 CASE 6 |
| DB-010 | 9 张 CASCADE 表必须先改挂 `source_id` 到新 Node/Endpoint（或调整 FK）再删除旧行；5 张无 FK 表显式处理，不依赖级联。 | 任务书 §9.7 规则 3/4；A-F02 实测 |
| DB-011 | 删除 Endpoint 时 CASCADE 目标按迁移后 PK/FK 重新核对；不得误删 Node×Host 共享映射行。 | A-F02/R-05 |
| DB-012 | 任意数据冲突、无效地址、无法映射记录、唯一性冲突一律中止事务；禁止静默合并/丢弃。 | 任务书 §9.3.1:1896 |
| DB-013 | 迁移执行模型唯一：单轨、单库、单事务、原地重建；禁止 staging/ATTACH/分阶段/多事务回填/`publishNoClobber`/兼容期/可观察中间态。 | 任务书 §9.3.1；A-F04 |
| DB-014 | 唯一 `BEGIN IMMEDIATE`；事务外设 `foreign_keys=OFF`；提交后新连接读回 `foreign_keys=1`；`VerifyTx(*sql.Tx)` 或等价接口在事务内校验。 | R-01/R-02；探针 CASE 2/8 |
| DB-015 | 提交前同事务执行六项校验：foreign_key_check、integrity_check、行数/ID 映射、唯一索引、CHECK/NOT NULL、schema 结构/版本比对；逐项检查返回集非空即中止。 | 任务书 §9.3.1:1863-1870 |
| DB-016 | R-09：`seq_new = max(seq_old, max(id)_new)` 覆盖所有 AUTOINCREMENT 表含空表；`max(id)_new` 非空取迁移后最大值、空表取 0；`seq_old` 有记录取 seq、无记录取 0；禁止 SQL NULL 参与。 | 计划书 §5.3；NC-001 |
| DB-017 | 备份用 `VACUUM INTO` 或 SQLite backup API，禁止 `cp` 主库；备份后实际打开验证；journal_mode 不在事务内切换。 | CASE 10；任务书 §9.3.1:1892 |
| DB-018 | M1 退役行用独立状态（如 `retired`）并排除 `CleanupArchived*` 候选；不得用 `status='archived'`。 | A-F06；`store.go:990/1083/1178` |
| DB-019 | 迁移失败首要恢复机制是事务回滚；备份恢复仅用于提交后故障/外部损坏的灾难恢复。 | 任务书 §9.3.1:1857 |
| DB-020 | 故障注入必须覆盖六类 SQL 错误 + 两类进程级场景；真实杀进程后重开检查，不得只主动 ROLLBACK。 | 任务书 §9.3.1:1888；R-03 |

---

## 5. 状态转换与完整可执行事务序列（D2 核心）

### 5.1 状态转换（数据库视角）

`迁移前完整旧版本` →（停服 + 独占窗口 + 备份校验）→ `事务前准备态（foreign_keys=OFF）` → `BEGIN IMMEDIATE` → `事务内 DDL/改挂/回填/序列/校验` → 成功 `COMMIT` → `提交后验证态（foreign_keys 重开=1）` → `迁移后完整目标版本`；任一步失败 → `ROLLBACK` → `迁移前完整旧版本（字节级可验证）`。无第三态（DB-013）。

### 5.2 事务序列（每步：输入 → SQL → 成功后状态 → 失败回滚 → 不变量 → 禁止事务外操作）

**步骤 0（事务外，前置）**：停服、确认无其它读写连接、独占窗口；备份：

```sql
VACUUM INTO '<backup_path>';
```

打开备份做 `PRAGMA integrity_check` + 行数抽检（DB-017）。输入=旧库完整；成功=可验证备份存在；失败=中止迁移，不进入步骤 1。**禁止**在此时切换 `journal_mode`。

**步骤 1（事务外）**：以**可写**方式打开原库；设置并读回：

```sql
PRAGMA foreign_keys = OFF;
PRAGMA legacy_alter_table = ON;   -- DB-009，读回实际值必须为 1
```

确认 `PRAGMA foreign_keys` 读回 0、`legacy_alter_table` 读回 1；不满足即中止。**禁止**在事务内再做这两个设置（事务内 no-op，R-01）。

**步骤 2**：唯一写事务开始：

```sql
BEGIN IMMEDIATE;
```

成功后进入唯一事务；失败（如 busy）中止，旧库未变。此后直到 COMMIT/ROLLBACK 不出现第二个事务。

**步骤 3（DDL：Node/Endpoint 表与列）**：按 §3.1 的 A/B 分支执行 `CREATE TABLE`/`ALTER TABLE ... ADD COLUMN`/重建 `sources` 去 UNIQUE。采用"创建新表 → 复制 → DROP 旧表 → `ALTER TABLE 新表 RENAME TO 目标名` → 恢复索引/触发器/视图"顺序（任务书 §9.3.1:1884）。成功后新结构与目标 Schema 一致；失败即 `ROLLBACK`，旧表名/引用全部复原。不变量：所有子表 FK/视图/触发器引用仍指向最终表名（DB-007/009）。**禁止**把步骤 3~7 拆成多个事务。

**步骤 4（存量数据转换：14 表改挂，按依赖顺序）**：顺序固定为 ①Node/Endpoint 父表及 `source_id_aliases` → ②无 FK 历史表（#4/#8/#10/#13 原样改名+补列） → ③9 张 CASCADE 子表逐表改挂（#1/#2/#3/#5/#6/#7/#9/#11/#12）。SQL 形态（以 #5 `checks` 为例，A/B 差异仅在 `node_id` 来源）：

```sql
-- A: sources.id 即 node_id；endpoint_id 取初始 Endpoint 映射
UPDATE checks SET node_id = source_id,
                  endpoint_id = (SELECT endpoint_id FROM source_id_aliases
                                 WHERE legacy_source_id = checks.source_id AND kind = 'initial');
-- B: node_id 来自 logical_nodes 映射；endpoint_id 即旧 source_id
UPDATE checks SET node_id = (SELECT node_id FROM source_id_aliases
                             WHERE legacy_source_id = checks.source_id),
                  endpoint_id = source_id;
```

成功后每张表 `legacy_source_id`/`node_id`/`endpoint_id` 映射齐备、行数不减；失败即 ROLLBACK。不变量：先改挂后删旧行（DB-010）；只增不改表原值不被改写（DB-013）；冲突中止（DB-012）。**禁止**在事务外执行任何回填或 `DELETE FROM sources`。

**步骤 5（唯一约束/冲突检查）**：建 `(node_id, normalized_origin, endpoint_variant)` 唯一索引；如存在重复，SQL 会失败 → ROLLBACK（DB-005/012）。成功即唯一性成立。

**步骤 6（序列恢复，R-09）**：对每个 AUTOINCREMENT 表 `t` 计算：

```
seq_old  = COALESCE((SELECT seq FROM sqlite_sequence WHERE name = 't'), 0)
max_new  = COALESCE((SELECT MAX(id) FROM t), 0)
seq_new  = MAX(seq_old, max_new)        -- DB-016 精确等式，禁止 NULL 参与
```

SQL 形态（对每张表逐条，含空表）：

```sql
-- 先 DELETE + 重插，保证历史 seq 不丢失
DELETE FROM sqlite_sequence WHERE name = 't';
INSERT INTO sqlite_sequence(name, seq) VALUES ('t', <seq_new>);
```

实现须用临时变量在程序内计算两个有效数值（SQL `COALESCE` 可用于取值，但最终等式不得让 NULL 参与；空表 `MAX(id)` 为 NULL 时取 0）。**覆盖全部 AUTOINCREMENT 表**：`sources`（A 下 Node 表/ B 下 Endpoint 表或新表）、`trusted_mapping_audit`、`trusted_replica_audit`、`checks`、`proxy_speed`、`live_speed`、`source_events`、`blob_integrity_failures`、`source_groups`、`audit`、`trusted_relays`、`logical_nodes`（B 新增）、`source_endpoints`（A 新增）、`source_id_aliases`（若用 AUTOINCREMENT ID）。成功后逐表读回与等式一致；失败 ROLLBACK。不变量：不复用任何历史最大 ID（DB-016）。**禁止**只修 `trusted_mapping_audit` 或用 `DELETE sqlite_sequence` + `max(id)` 旧算法。

**步骤 7（元数据）**：在同一事务更新 `schema_meta` 的 `schema_version`/`schema_hash`/`baseline_version`/`applied_at`（目标常量由 G2 按新 Schema 计算，不在本文预填），成功即目标版本记录存在；失败 ROLLBACK。禁止 `finalizeTargetMeta` 式的隐式独立事务（A-F04 R-02）。

**步骤 8（提交前校验，同事务）**：执行 DB-015 六项：

```sql
SELECT * FROM pragma_foreign_key_check;   -- 返回集必须为空
PRAGMA integrity_check;                   -- 必须等于 'ok'
-- 关键表行数/ID 映射、唯一索引、CHECK/NOT NULL、目标 schema 版本与结构比对
```

任何一项非空/不符 → `ROLLBACK`（失败回滚）；全部通过 → `COMMIT`。不变量：对外只有旧版本或完整目标版本（DB-013）。`schema.Verify`/`Hash` 需 `VerifyTx(*sql.Tx)` 等价接口才能在事务内读未提交 DDL（R-01）。

**步骤 9（事务外，提交后）**：新连接读回 `PRAGMA foreign_keys = 1`，重开库做最终 `Verify`（版本+结构 hash+元数据 hash 三重校验）；全部通过才解除维护状态并启动目标服务。若此时崩溃：按 `schema_meta` 识别已完整迁移，不重复迁移、不误判失败（任务书 §9.3.1:1888 场景 b）。**禁止**用 `publishNoClobber` 文件替换替代本步骤或步骤 8（DB-013）。

### 5.3 A/B 迁移要点差异（不预选）

- **A**：删 `UNIQUE(base_url)` 的 `sources` 重建 + 新 `source_endpoints`；旧 ID 保留为 `node_id`，14 表中 #1/#2/#3/#12 归属 Node×Host，#5~#11/#14 归属 Endpoint；序列覆盖旧 `sources` 与新 `source_endpoints`。
- **B**：新增 `logical_nodes` 与 `node_id`；旧 `sources` 转 Endpoint 并重建其 FK 语义；**绝不先删旧行**（否则 A-F02 实测 9 表全丢）；#1/#2/#3/#12 改挂新 `node_id`，#5~#11/#14 留 Endpoint 身份；序列覆盖旧 `sources`（Endpoint）与新 `logical_nodes`。
- 两方案共同：R-09 算法、单事务序列、14 表逐表动作、M1 退役状态约束、WAL 备份与故障注入。

---

## 6. 事务边界与失败处理（补充）

1. 唯一写事务从步骤 2 到步骤 8 的 `COMMIT`；步骤 0/1/9 在事务外，但步骤 1 的 pragma 必须在事务前设置、步骤 9 的 pragma 必须在提交后新连接设置。
2. 失败回滚粒度：步骤 3~8 任一步失败 → 整笔 ROLLBACK，旧库完整；步骤 0/1 失败 → 未进入事务，旧库未被写；步骤 9 失败 → 数据库已是目标版本，按 `schema_meta` 判定，不做反向迁移。
3. 重试策略：同一步失败后不得"跳过失败步继续"；修正输入后从步骤 0 重新执行完整序列（备份重新生成）。
4. 超时：迁移窗口内禁止服务连接；`BEGIN IMMEDIATE` 遇 busy 立即中止，不重试占用窗口。
5. 备份恢复不是常规回滚路径（DB-019）。

---

## 7. 并发语义

- 迁移期间停服且独占窗口；WAL 下其它读连接仍可能观察到未提交页，故"独占窗口 + 最终验证后解除维护"是必要条件（任务书 §9.3.1:1880）。
- `BEGIN IMMEDIATE` 阻塞其它写连接，不阻塞读；迁移中不切换 journal_mode。
- 提交后新连接的外键 pragma 不持久化（CASE 8），必须确保应用连接串带 `_pragma=foreign_keys(1)`（`store.go:196-198` 现状已如此，迁移后保持）。

---

## 8. 反例场景（每项均含：初始数据 / 操作顺序 / 预期结果 / 不变量 / 测试方法 / 验收条件）

### 8.1 删旧行级联（迁移视角）

| 要素 | 内容 |
| --- | --- |
| 初始数据 | 方案 B 下 1 Node 对应 2 个旧 Source 行，9 张 CASCADE 表各 2 行、5 张无 FK 表各 2 行，FK 尚未改挂。 |
| 操作顺序 | 迁移事务中先执行 `DELETE FROM sources WHERE id IN (s1,s2)`，再尝试建 `logical_nodes`。 |
| 预期结果 | 违反 DB-010：9 张 CASCADE 表被清空。正确顺序必须先执行 §5.2 步骤 4 的逐表改挂，使 FK 指向新 Node/Endpoint，再删除或复用旧行。 |
| 必须保持的不变量 | 9 张表迁移前后行数一致；5 张无 FK 表原值不变；`legacy_source_id` 保留原始主体。 |
| 测试方法 | 在副本库按 G0 `a-p0.md §A-F02` 桩数据执行错误顺序与正确顺序两组，逐表 `SELECT COUNT(*)` 对照；提交前 `foreign_key_check`。 |
| 验收条件 | 错误顺序在校验步骤被拦并 ROLLBACK；正确顺序零丢失；登记到 `acceptance/migration-failure-matrix.md`。 |

### 8.2 迁移中途 SQL 失败

| 要素 | 内容 |
| --- | --- |
| 初始数据 | 含 14 表代表性行的合法旧库，备份已验证。 |
| 操作顺序 | 唯一事务内，步骤 4 改挂 `checks` 时注入 SQL 错误（触发器 BEFORE INSERT 失败或语法/约束违规）。 |
| 预期结果 | 整笔 ROLLBACK；旧库逐字节/逐表回到迁移前状态；`schema_meta` 仍为旧版本。 |
| 必须保持的不变量 | DB-013 无中间态；DB-019 回滚是首要恢复机制；无残留新表/列/索引。 |
| 测试方法 | 六类故障注入点（第一次 DDL 后、复制中途、主键映射校验失败、索引创建失败、外键检查违规、元数据更新后提交前）逐一执行，重开库按锚点断言。 |
| 验收条件 | 六类全部整体回滚；无半成品 Schema；证据写入 `acceptance/migration-failure-matrix.md`。 |

### 8.3 迁移进程被杀

| 要素 | 内容 |
| --- | --- |
| 初始数据 | 同 8.2，事务进行到步骤 4 中途。 |
| 操作顺序 | 用 `SIGKILL` 终止迁移进程（非主动调用 ROLLBACK），重启后重开数据库。 |
| 预期结果 | 场景 (a)：事务未提交 → SQLite 自动恢复完整旧版本；场景 (b)：已 COMMIT 但步骤 9 未完成 → 按 `schema_meta` 识别目标版本，不重复迁移、不误判失败。 |
| 必须保持的不变量 | 无中间态；旧库可启动；提交后状态可由 `schema_meta` 单独判定。 |
| 测试方法 | 真实杀进程各 3 次（事务中/提交后），重开库检查 `schema_meta`、14 表行数、外键 pragma。 |
| 验收条件 | 六次均恢复到可验证状态；满足任务书 §9.3.1:1888 (a)(b)；R-03 缺口被关闭。 |

### 8.4 WAL 模式迁移

| 要素 | 内容 |
| --- | --- |
| 初始数据 | `journal_mode=WAL`、WAL 有未 checkpoint 帧的旧库。 |
| 操作顺序 | 直接 `cp` 主库 `.db`（错误示范）→ 观察备份不可用；改用 `VACUUM INTO` 备份并验证 → 单事务迁移，不切换 journal_mode。 |
| 预期结果 | `cp` 备份出现 CASE 10 的 `no such table`，不得作为备份方案；`VACUUM INTO` 备份完整可查询；迁移后原库未被破坏。 |
| 必须保持的不变量 | DB-017；备份不是第二条迁移轨道；journal_mode 不变。 |
| 测试方法 | 对两种备份分别打开做 `integrity_check` + 关键表计数；迁移前后比对 WAL 文件状态。 |
| 验收条件 | 仅 `VACUUM INTO`/backup API 路径通过；迁移后 schema 三重校验通过。 |

### 8.5 最大 ID 被删除后迁移（R-09）

| 要素 | 内容 |
| --- | --- |
| 初始数据 | `sources` 曾分配 id=100 后删除（当前 max=99）；`trusted_mapping_audit` 有 id=100 的历史行且 `source_id=100`；若干 AUTOINCREMENT 表为空、无 `sqlite_sequence` 记录。 |
| 操作顺序 | 按 DB-016 对每张 AUTOINCREMENT 表计算 `seq_new=max(seq_old,max(id)_new)` 并写回；迁移后各插入一行新记录。 |
| 预期结果 | 新 `sources`/`checks`/`trusted_mapping_audit` 等 ID 均不复用 100；空表 `seq_new=0` 且首次插入从 1 开始；审计行 `source_id=100` 仍可经 `source_id_aliases` 解析。 |
| 必须保持的不变量 | 精确等式覆盖全部 AUTOINCREMENT 表含空表；无 SQL NULL 参与；历史 ID 不重用。 |
| 测试方法 | 迁移前后逐表读 `sqlite_sequence.seq` 与等式右值比对；插入新行验证 ID 递增；重点验 `trusted_mapping_audit` 与空表。 |
| 验收条件 | 所有表读回值相等；无 ID 100 复用；`acceptance/migration-failure-matrix.md` 记录回归断言。 |

### 8.6 Endpoint A 切换到 B（迁移/身份视角）

| 要素 | 内容 |
| --- | --- |
| 初始数据 | 迁移后 Node N 有 Endpoint A（旧 `sources.id=a`），A 有 checks/健康/凭据；同 Node 已有 `(node_id,ghcr.io)` 共享策略行；`source_id_aliases(a→N,A)`。 |
| 操作顺序 | 迁移完成后在目标模型执行 A→B 切换（新建 Endpoint B、旧 A retired），随后再尝试运行一次迁移工具。 |
| 预期结果 | B 不复用 A 的凭据/历史/`.part`；共享策略行仍 1 行；再次运行迁移工具按 `schema_meta` 识别目标版本并拒绝重复迁移，不破坏已切换身份。 |
| 必须保持的不变量 | DB-004 别名只读；DB-011 不误删 Node×Host 行；D1 DM-018；缓存键不变（D7）。 |
| 测试方法 | 建 B、查 A 历史归属、查策略行数、重启迁移工具检查幂等性；Credential/`.part` 路径交 D6/D7 联合断言。 |
| 验收条件 | B 无 A 历史假象；策略行数不变；重复迁移被识别为已完成；跨模块评审确认。 |

---

## 9. 兼容策略

1. **老数据**：按 §3.3 逐表迁移；只增不改表保留原值并补 `legacy_source_id`；`source_id_aliases` 永久映射旧 ID；退役行用独立 `retired` 状态（DB-018）。
2. **老 API**：迁移后旧 `sources.id` 由 `source_id_aliases` 解析（细节 D8）；迁移工具不再接受旧 staging 输入模型。
3. **旧缓存/cache_entries**：缓存键、blob digest 不作为迁移对象（任务书 §10.1），但 `cache_entries` 中可能含旧 source URL 的 metadata 由 D7 处理；本文不改写其内容。
4. **无兼容期/双轨**：迁移提交后只有目标 Schema 可写（DB-013）；`store.Open` 保持零迁移语义（`store.go:204`）；运行时不补列、不回填。
5. **回退**：整体回退 = 代码 + 数据库副本 + 密钥恢复，不存在"代码回退但数据保持"（任务书 §9.3.1:1904）；迁移失败时回滚优先，备份仅灾难恢复（DB-019）。

---

## 10. 测试规格（引用验收矩阵编号；编号由 G1-4 分配）

| 测试目标 | 规则 | 验收文件/编号（G1-4 分配） | 判定 |
| --- | --- | --- | --- |
| 单事务序列与六项提交前校验 | DB-013/014/015 | `acceptance/migration-failure-matrix.md` | 逐步验证事务数=1、校验非空即中止 |
| 14 表逐表动作与行数/主键/FK/唯一性对照 | DB-006/010/011 | `acceptance/migration-failure-matrix.md`（逐表用例） | 迁移前后逐表对照，9 CASCADE 零丢失、5 无 FK 零改写 |
| R-09 全表序列等式（含空表） | DB-016 | `acceptance/migration-failure-matrix.md`（最大 ID 删除用例） | 逐表读回等式 + 新插入不复用 |
| 表重建引用保留 | DB-007/009 | `acceptance/migration-failure-matrix.md`（legacy_alter_table 用例） | RENAME 后子表 FK/视图/触发器引用指向最终表 |
| 进程崩溃两场景 | DB-020 | `acceptance/migration-failure-matrix.md`（杀进程用例） | 真实 SIGKILL 后重开，按 `schema_meta` 判定 |
| WAL 备份 | DB-017 | `acceptance/migration-failure-matrix.md`（WAL 用例） | `VACUUM INTO` 备份可用，`cp` 备份被拒 |
| M1 退役行不被 archived 清理 | DB-018 | `acceptance/compatibility-matrix.md` | 退役行经 `CleanupArchivedCandidates` 不被选中 |
| A/B 双轨迁移要点一致性 | DB-001~005 | `review/cross-module-review.md`（G1-3） | 与 D1 §3.2/§3.3 双轨映射逐项核对 |

---

## 11. 决策记录（仅 PROPOSED，不批准）

| DEC | 本文 PROPOSED 要点 | 拒绝/保留的其它方案与理由 | 仍 OPEN 的分歧点 |
| --- | --- | --- | --- |
| DEC-003（9 张 CASCADE 表数据归属） | 逐表动作矩阵给出 14 表（9 CASCADE+5 无 FK）在 A/B 下的 PK/FK/endpoint_id 动作；先改挂后删旧行；只增不改表保留原始身份；Node×Host 三表共用一行。 | 拒绝"全部改挂 Node ID"（破坏审计原始主体）、拒绝"只给 checks 加 endpoint_id"（删旧行仍级联）、拒绝"每 Endpoint 一行映射"（A-F02 实测级联风险）。 | #9/#10/#11/#14 的 PK 是否加 `endpoint_id`（候选）须联合评审拍板；#12 按 Node×Host vs Endpoint×Host 归属；B 下折叠规则 |
| DEC-008（R-09 与迁移不变量） | 精确等式 `seq_new=max(seq_old,max(id)_new)` 覆盖全部 AUTOINCREMENT 表含空表，禁止 NULL 参与；步骤 6 给出可执行算法与逐表读回验证。 | 拒绝 `rebuildSequences` 的 `DELETE sqlite_sequence`+`max(id)` 旧算法（会重用已删最大 ID）；拒绝只修审计表。 | 目标 `schema_meta.schema_version/hash` 常量值由 G2 按新 Schema 计算（本文不预填）；`source_id_aliases` 是否用 AUTOINCREMENT 影响序列清单 |
| DEC-001（A/B 数据模型，关联） | 两套迁移要点完整并列：A 重建 `sources`+新 `source_endpoints`；B 新增 `logical_nodes`+旧 `sources` 转 Endpoint 且绝不先删旧行。 | 拒绝 C1/C2 硬约束排除、C3 范围排除（见 `architecture-review.md §4`）；拒绝把当前 staging 工具平移到目标模型。 | 最终 A/B 由项目所有者裁定；A-F05 引用保留策略两路径须联合确认 |
| DEC-002（`sources.id` 归属，关联） | A 旧 ID→Node；B 旧 ID→Endpoint + 新 `node_id`；两者均写 `source_id_aliases`；14 表动作按该映射区分。 | 拒绝单一 `source_id` 继续承担四角色。 | B 下新 `node_id` 分配规则、别名表结构仍 OPEN |

---

## 12. 交叉约束（显式交叉引用）

- **D1**：本文 §3 的 Node/Endpoint 表动作与 §3.4 字段拆分完全依赖 D1 §3.2（四角色映射）/§3.3（共享 Host 行）/§3.4（26 列归类）/§3.5（Origin 唯一键）；D1 的 `DM-xxx` 与本文 `DB-xxx` 不得冲突。
- **D3/D4**：代次列（`node_gen`/`endpoint_gen`/`policy_gen`/`host_gen`）落表与 §5.2 步骤 4 的 `gen` 字段迁移须与 D3/D4 冻结的递增规则一致；`checks`/`source_health_scope` 的 gen 语义不得被迁移改写。
- **D5**：投影列（`status` 等）迁移不复制，Node 健康由 D5 聚合重算；本文不建 Node 健康权威行。
- **D6/D7**：`trusted_source_mappings` 改挂 `(node_id,host)` 后授权粒度与 D6 一致；缓存身份不随迁移改变（D7）。
- **D8**：旧 ID 经 `source_id_aliases` 解析；重复迁移按 `schema_meta` 幂等识别。
- **acceptance/**：本文 §8 六反例与 §10 测试规格须落入 G1-4 的 `migration-failure-matrix.md` 与 `compatibility-matrix.md`，编号由 G1-4 分配。
- **G1 计划书 §5.3 / NC-001**：R-09 精确等式以计划书为准；G0 `OPEN-ITEMS.md:40` 的历史下界式 `>=` 保留原样，本文不改写历史证据。
- **review/architecture-review.md §3.4**：A/B 中立迁移要点保持一致，本文不引用其 §9.1 映射图预选方案。

---

**文件层级声明**：本文件为 **PROPOSED 层产物**。涉及的 DEC-001、DEC-002、DEC-003、DEC-008 在 `decision-register.md` 中保持 OPEN/PROPOSED，未标记为 REVIEWED 或 APPROVED；本文不裁定 A/B、不批准任何迁移方案，不构成 G2 实施依据，未执行任何迁移、未修改生产代码/Schema/数据库。
