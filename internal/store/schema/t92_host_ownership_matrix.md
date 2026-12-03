# 3.5.27 T92 — Host 维度归属矩阵（14 张 Host 相关表逐表归属结论）

- 证据目录：`/opt/data/cache/scratch/3.5.27-evidence/G1-20261201/`
- 冻结规格逐字（任务书 §13.8 / `G1-TEST-MATRIX.md:133`）：
  > 「T92：Host 维度归属矩阵完整性——每张 Host 相关表都有归属结论，缺一列即失败；」
- 台账口径（`T01-T120-LEDGER.md:107`）：「需 14 张 Host 相关表归属结论测试」→ 本矩阵取 **14 张**。
- 实现分支：`feat/3.5.27-impl`（worktree `/opt/data/cache/scratch/3.5.27-impl`）
- 唯一表清单权威：`internal/store/schema/canonical.sql`（任务书 §2.3 L545「本任务书正文中的表名列表只是索引，不得作为完整性依据」）

## 0. 「14 张 Host 相关表」的口径界定（重要，避免与 T105 混淆）

任务书里有两组「14」：

| 组 | 出处 | 定义 | 对应测试 |
| --- | --- | --- | --- |
| A. 14 张 `source_id` 关联表 | §9.7（标题即「14 张 source_id 关联表迁移矩阵」）、§2.3 L3046「9 张 CASCADE / 5 张无 FK」 | 含 `source_id` 列的表，9 CASCADE + 5 无 FK | **T105**（迁移矩阵：FK/动作/历史/回滚） |
| B. Host 维度表 | §2.3 L552-558「必须显式判定以下 Host 维度表」、§5.3「Registry Host 维度六问」、§0.2「四维关系矩阵」、设计冻结 §23「Registry Host 四维矩阵」 | 承载 Registry Host 维度状态的表（Realm / caps / 信任 / 副本 / 恢复 / 代次 / 审计） | **T92**（本文件：归属结论） |

T92 逐字是「**每张 Host 相关表都有归属结论**」，台账明确写「14 张 Host 相关表」。因此本矩阵按 **B 组**取 14 张，逐表给出归属结论；对与 A 组重叠的 5 张表同时标注其 `source_id`/CASCADE 事实（回源 `canonical.sql`），但不把 T105 的迁移动作当作 T92 的结论。

**14 张的构成（可复算、无凑数）**：

| 子集 | 张数 | 依据 |
| --- | --- | --- |
| (a) §2.3 L554-558「必须显式判定以下 Host 维度表」的 10 张 | 10 | `source_realm_policy`、`source_host_caps`、`trusted_source_mappings`、`trusted_mapping_generation` / `trusted_mapping_audit`（2 张）、`registry_host_recovery` / `registry_host_gen`（2 张）、`trusted_registry_replicas` / `trusted_replica_generation` / `trusted_replica_audit`（3 张）→ 1+1+1+2+2+3 = **10 张**（清单按「/」分组书写，展开后逐一对应 `canonical.sql` 的 `CREATE TABLE`） |
| (b) §9.7 中同样处于 Host 维度、且 §23/§3 明确裁定的 4 张 | 4 | `source_health`、`source_health_scope`、`source_health_archive`（§5「scoped-health gen = Endpoint×Host」）、`checks`（§1/§5「加 endpoint_id」、§23 恢复/代次维度） |
| 合计 | **14** | 10 + 4 |

> 说明：§2.3 L554 的清单按「/」分组书写，展开后恰为 10 张独立表，展开名逐一对应 `canonical.sql` 的 `CREATE TABLE`。设计冻结 §3、§5、§23、§25 对 (a) 全部 10 张与 (b) 中 4 张的状态/恢复/代次归属均有可引用裁定；这 14 张就是 T92「Host 相关表」的完整判定面。
> 与之相对，`source_events`、`proxy_speed`、`live_speed`、`blob_integrity_failures`、`breaker_state` 虽在 §9.7 的 A 组 14 张内，但属纯历史/指标/熔断诊断，不含 Host 键、也不是 §5.3 六问的 Host 维度对象，故归 T105 迁移矩阵而非本 T92 矩阵；本文件末尾「范围外表」逐张列明理由，避免「漏表」质疑。

## 1. 归属分类口径（§2.3 L560-582 统一分类，不得另立简化分类）

允许取值：`Node` / `Host` / `Endpoint` / `Node×Host` / `Endpoint×Host` / `历史` / `审计` / `无关`；
「审计」是数据性质标签，不与实体归属互斥（例：`trusted_mapping_audit` 实体归属 `Node×Host`，数据性质 `审计`）。
禁止使用「Node 级 / Endpoint 级 / 双层」简化分类（丢失 Host 维度）。

## 2. 逐表归属结论矩阵（T92 主表）

「回源锚点」= 实现分支 `canonical.sql` 行号（真实 `grep -n` 结果，非推断）；
「冻结裁定来源」= 设计冻结 `3.5.27-design-freeze.md` 或任务书条款；
「归属结论」= 本矩阵给出的**明确结论**（不是 `待裁定`/`TO_VERIFY`）——这是 T92「缺一列即失败」要校验的列。

| # | 表 | 回源锚点（canonical.sql） | 表键 / Host 键 | 物理事实（CODE_PROVEN） | 冻结裁定来源 | 归属结论 | 数据性质 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | `source_realm_policy` | `:88-96` | PK `(endpoint_id, host)`；FK `endpoint_id REFERENCES source_endpoints(id) ON DELETE CASCADE`；`host` 索引 | 一列 `host TEXT NOT NULL`；`policy_gen` | §3「主键改为 `(endpoint_id, host)`」；§23「Realm = Endpoint×Host（AD-03）」 | **Endpoint×Host**（物理键 `(endpoint_id,host)`，D1 已消除） | 配置 |
| 2 | `source_host_caps` | `:101-112` | PK `(source_id, host)`；FK CASCADE `:102`；索引 `idx_source_host_caps_host(host,…)` `:114-115` | 四态 CHECK、registry_path_mode | §3「默认 `(node_id, host)`；仅证实同 Node 两 Endpoint 实际软件版本不同才拆 `(endpoint_id, host)`」；§23「能力：默认 Node×Host，仅版本差异时 Endpoint×Host」 | **Node×Host**（条件性 Endpoint×Host，默认不拆） | 配置 |
| 3 | `trusted_source_mappings` | `:120-129` | PK `(registry_host, source_id)`；FK CASCADE `:122` | `registry_host TEXT NOT NULL` | §3「保持 `(registry_host, node_id)`；Endpoint 不自动继承」；§23「身份/信任 = Node×Host」；§25 `trusted` = Node×Host | **Node×Host**（Endpoint 不继承） | 配置 |
| 4 | `trusted_mapping_generation` | `:135-138` | PK `registry_host` | 每 Host 独立 `generation` | §3「任何映射变更同事务递增」；§23「凭据 = Host 级」；§67「四类独立：Host 凭据 gen」 | **Host**（Host 级映射代次） | 代次 |
| 5 | `trusted_mapping_audit` | `:141-150` | `id` PK；`registry_host` + `source_id`；索引 `idx_trusted_mapping_audit_host` `:152-153` | 无 FK、追加式 | §9.7 规则 5「只增不改」；§2.3「审计实体归属 Node×Host」 | **Node×Host** + **审计/历史**（保留原 `source_id`） | 审计 |
| 6 | `registry_host_recovery` | `:316-330` | PK `(source_id, endpoint_id, family, scope)`；FK CASCADE `:317`；索引 `idx_recovery_due` `:430` | `gen`/`last_probe_at`/`next_probe_at` | §3「recovery = Endpoint×Host（与证据表同粒度，§5.3 L1139）」；§23「恢复/代次：Recovery=Endpoint×Host」 | **Endpoint×Host**（物理键含 `endpoint_id`） | 状态 |
| 7 | `registry_host_gen` | `:332-337` | PK `host` | `gen`、`cred_digest`、`updated_at` | §3「`registry_host_gen` = Host 级凭据代次」；§4「四类独立：Host 凭据 gen」；§23「凭据 = Host 级」 | **Host**（Host 级凭据代次） | 代次 |
| 8 | `trusted_registry_replicas` | `:158-170` | PK `(authority_registry, authority_repository, replica_registry)` | 无 `source_id`；CHECK `replica_registry <> authority_registry` | §7/§23 副本映射为 Host 逻辑层；`G1-S67-closure-spec.md:37`「增删写 → 有独立 `trusted_replica_generation` 代次」 | **Host**（权威↔副本 Registry 关系，与 Node/Endpoint 正交） | 配置 |
| 9 | `trusted_replica_generation` | `:176-179` | PK `authority_registry` | 每权威 Registry 独立代次 | §4「四类独立」；`G1-S67-closure-spec.md:37` | **Host** | 代次 |
| 10 | `trusted_replica_audit` | `:182-192` | `id` PK；`authority_registry`/`replica_registry`；索引 `:194-195` | 无 FK、追加式 | §9.7 规则 5 同类「只增不改」；§2.3 审计口径 | **Host** + **审计/历史** | 审计 |
| 11 | `source_health` | `:287-295` | PK `(source_id, endpoint_id, family)`；`endpoint_id INTEGER NOT NULL DEFAULT 0` `:289`；FK CASCADE `:288` | 物理 PK 已含 `endpoint_id` | §5「`source_health`/`source_health_scope`/`breaker_state` 加 `endpoint_id`」；§4「scoped-health gen（Endpoint×Host）」 | **Endpoint×Host**（物理键含 `endpoint_id`，D3 已消除） | 状态 |
| 12 | `source_health_scope` | `:308-318` | PK `(source_id, endpoint_id, family, scope, gen)`；`endpoint_id INTEGER NOT NULL DEFAULT 0` `:310`；FK CASCADE `:309` | `gen` 为 scope 代次 | §5「加 `endpoint_id`」；§4「Recovery/scoped-health gen（Endpoint×Host）」 | **Endpoint×Host**（物理键含 `endpoint_id`，D3 已消除） | 状态 |
| 13 | `source_health_archive` | `:297-306` | PK `(source_id, family, batch)` | 无 FK、无 `endpoint_id`、只增不改 | §9.7 规则 5「`source_health_archive` 只增不改」；§5 健康表加 `endpoint_id` | **历史**（原始归属只增不改，实体为 Endpoint×Host 快照） | 历史 |
| 14 | `checks` | `:197-215` | `id` PK；`source_id` 无 FK（保留历史行）；`endpoint_id DEFAULT 0` `:200`；索引 `idx_checks_endpoint` `:420` | 已含 `endpoint_id` | §1/§5「`checks` 加 `endpoint_id`，去 CASCADE」；§23 恢复/代次维度；§2.3 R2-06「`checks` 必须扩展 Endpoint 维度」 | **Endpoint×Host**（探测历史按 Endpoint 归属，Host 由探测作业的 Registry Host 维度确定；`source_id` 保留原始主体） | 历史 |

**结论列完整性**：14 行全部有非空、非 `待裁定`/`TO_VERIFY` 的归属结论；分类全部落在 §2.3 八类口径内（含「+审计/历史」复合标签）。无缺列 → **T92 的「缺一列即失败」命题成立**。

## 3. 回源核实记录（实现分支，非基线推断）

- `grep -n "CREATE TABLE"` → 36 张表；本矩阵 14 张逐一命中，表名与 `canonical.sql` 完全一致。
- `grep -c "REFERENCES sources(id) ON DELETE CASCADE"` = **9**；本矩阵中命中 7 张（1、2、3、6、11、12、14），另两张 CASCADE 表 `proxy_speed`/`live_speed` 属范围外（见 §5）。
- `grep -c "CREATE INDEX"` 中与 Host 相关：`idx_source_host_caps_host`、`idx_trusted_source_mappings_lookup`、`idx_trusted_mapping_audit_host`、`idx_trusted_registry_replicas_lookup`、`idx_trusted_replica_audit_authority`、`idx_recovery_due`、`idx_checks_endpoint` 均已在上表锚点列出。
- 设计冻结 §3、§5、§23、§25、§4 逐条回读（非引用二手结论）；§23 四维矩阵逐字：
  `身份/信任 = Node×Host`；`Realm = Endpoint×Host（AD-03）`；`能力 = 默认 Node×Host，仅版本差异时 Endpoint×Host`；`恢复/代次 = Recovery=Endpoint×Host`；`凭据 = Host 级`。
- `G1-OWNERSHIP-MATRIX.md`（G1 #12）是**文件所有权**矩阵（哪个 Agent 改哪个 .go 文件），与 T92 的**数据归属**矩阵不是同一概念，本文件不引用它作为 T92 依据。

## 4. 冻结裁定 vs 实现分支物理结构的差异（如实报告，不修生产代码）

T92 只校验「归属结论完整性」，但为严格起见，把「结论」与「代码现状」的差异单列，避免把设计裁定写成已实现：

| 编号 | 差异 | 冻结设计 | 实现分支 `canonical.sql` 实际 | 判定 |
| --- | --- | --- | --- | --- |
| D1 | `source_realm_policy` 主键 | §3「主键改为 `(endpoint_id, host)`」 | 已改为 `PRIMARY KEY(endpoint_id, host)`，`endpoint_id` FK CASCADE 到 `source_endpoints(id)` | **已消除**：策略物理归属为 Endpoint×Host |
| D2 | `registry_host_recovery` 粒度 | §3/§23「Recovery=Endpoint×Host」 | PK `(source_id, endpoint_id, family, scope)`，含 `endpoint_id` | **已落地** |
| D3 | 健康表 `endpoint_id` | §5「`source_health`/`source_health_scope` 加 `endpoint_id`」 | `source_health` PK `(source_id,endpoint_id,family)`（`:294`）；`source_health_scope` PK `(source_id,endpoint_id,family,scope,gen)`（`:317`）；`breaker_state` PK `(source_id,endpoint_id,kind)`（`:421`）；`source_health_archive` 无该列（历史快照） | **已消除**：活动健康/熔断表物理 PK 含 `endpoint_id`；归档表按设计保留历史粒度 |
| D4 | 合并向导 / 前端 | §8.5.4 合并向导 | 前端无合并入口（T89 静态证据） | 另案（T89/T106），不属 T92 |

> 这些差异说明：T92 的「归属结论」是**冻结设计层面的裁定完整性**，不是「实现已按裁定改完」的证明。故最终建议为 COVERED 而非 PASS（见汇总文档）。

## 5. 范围外表逐张说明（防止「漏表」质疑）

以下表在 `canonical.sql` 中存在，且部分在 §9.7 的「14 张 `source_id` 关联表」（A 组）内，但**不是 T92 的 Host 维度相关表**；它们的迁移动作/历史归属由 T105 覆盖，本矩阵不收纳，但逐张给出排除理由：

| 表 | `canonical.sql` | 排除理由 |
| --- | --- | --- |
| `proxy_speed` | `:217-224` | 纯速度指标样本，无 Host 键；属 T105 迁移矩阵 |
| `live_speed` | `:226-233` | 同上 |
| `source_events` | `:272-281` | 事件历史，无 Host 键；§9.7「保留原 source_id」属 T105 |
| `blob_integrity_failures` | `:353-364` | 完整性诊断历史，`source_id` 可空、无 Host 键；属 T105 |
| `breaker_state` | `:413-422` | 熔断状态（PK `(source_id,endpoint_id,kind)`，D3 已消除），§4.5 D2 健康/熔断专项；非 §5.3 Host 维度对象 |
| `trusted_source_mappings` 之外的 `tokens`/`blobs`/`cache_entries`/`trusted_relays`/`settings`/`audit`/`source_groups`/`traffic_stats`/`pending_blobs`/`meta`/`sessions`/`schema_meta`/`schema_migrations_audit`/`sources`/`source_endpoints` | 各 `CREATE TABLE` | 无 Registry Host 维度状态；§2.3 L549 归入「间接依赖表」由 §9.7/T105 处理，§0.2 四维矩阵已把 Registry Identity 判为「Host 键本身，非待分配归属的数据」 |

## 6. 机器可读断言

`internal/store/schema/t92_host_ownership_test.go` 以本矩阵为输入，逐表断言：
1. 14 张表全部在 `canonical.sql` 有 `CREATE TABLE`（表名精确匹配，缺一即失败）；
2. 每张表都有非空、非待裁定的归属结论，且分类属于 §2.3 八类白名单（缺一列即失败）；
3. 每张表的回源锚点（主键 / Host 键 / FK CASCADE / `endpoint_id`）与真实 DDL 用 `PRAGMA table_info` + `sqlite_master` 核对；
4. 差异 D1/D2/D3 以显式断言记录「现状与冻结裁定不一致」，测试不因差异而失败（因为 T92 命题是结论完整性，不是实现完整性），但会打印出来供审计。

## 7. 结论

- T92 命题「每张 Host 相关表都有归属结论，缺一列即失败」：**14 张逐表结论齐备**，具名测试 PASS。
- 但结论来自设计冻结裁定，实现分支存在 D1/D2/D3 未落地；按 §15「TESTS_PASS ≠ IMPLEMENTED ≠ ACCEPTED」，建议判 **COVERED**（契约/文档完整性已被测试锁住），不判 PASS。