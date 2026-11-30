# DEC004-DESIGN-C — Node/Endpoint generation 持久化与兼容性审查

- 角色：DEC4-C（持久化、初始化与兼容性）。冻结基线：代码 `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`（只读 worktree `/opt/data/cache/scratch/3.5.27-review/dec4-c`，detached）。
- 输入：`_inputs/TASKBOOK.md`、`_inputs/Q2-MATRIX.md`、`_inputs/G-DESIGN-RECORD.md`、`_inputs/DECISION-REGISTER.md` + 冻结代码全仓取证。
- 性质：本轮只读；不修改代码/Schema/DB、不提交、不改 DEC 状态。可提物理载体/Schema 候选，但**均不确认为已批准 Schema**；DEC-003 存储关系/FK/CASCADE 职责边界保留；DEC-008 服从任务书 §9.3.1 单库单事务原地迁移。不得提前解决 DEC-003/005/010。
- 标注约定：**代码事实(file:line)**：**冻结基线上可核实的实现/语义**；**设计建议**：本审查提出的候选或约束（未批准）；**待裁决**：须由 DEC-003/004/005 联合评审与项目所有者裁定。

## 0. 结论摘要

1. 冻结代码中**不存在**名为 `node_gen`/`endpoint_gen` 的字段或机制，也不存在 Node/Endpoint 实体表（`sources` 仍是单表、无 Endpoint 子实体）。现有“代次”全部是 Host 级凭据代次 `registry_host_gen.gen` 与 Source×Host 策略代次 `source_realm_policy.policy_gen`，以及进程内 Scheduler 代次 `s.gen[id]`（掉电即丢）。**代码事实**：`internal/store/schema/canonical.sql:32-60`（sources）、`:64-72`（policy_gen）、`:305-310`（registry_host_gen）；`Q2-MATRIX.md:6/147`；`internal/scheduler/scheduler.go:316-360`。
2. **设计建议**：node_gen/endpoint_gen 的物理载体仅是候选，须满足“单调递增、删除/重建/退役/恢复不复用、票据提交时数据库内可验证”。候选见 §1。**待裁决**：载体形态（列/独立表/关系实例 ID 派生），不可由本审查确认。
3. 冻结代码已有正确的“**未知不得默认 0**”范式可复用：**代码事实** `internal/v2auth/identity.go:133-135`（`CredGenKnown=false` 拒绝）、`internal/store/commit.go:167-190`（缺行三态处理）、`internal/store/policy.go:128-137`（缺行 CredGenKnown=false）、`internal/store/recovery.go:117-120`（gen 不等不采信旧证据）。但既有 `AddSourceHost` 初始化 recovery 用 `COALESCE(...gen...,0)`（`hostcaps.go:470-473`）、`registry_host_gen` 缺行按 0 插入（`commit.go:179-183`）、初始 `policy_gen=1` 重建（`hostcaps.go:435-441`）是**不安全初值候选**：不得作为新 generation 的默认来源。
4. **代码事实**：`RemoveSourceHost` 硬删 caps/policy/health_scope/recovery（`hostcaps.go:537-545`），且重建 policy_gen 从 1 起（`hostcaps.go:437`），故 W10 ABA 窗口真实存在（`Q2-MATRIX.md:161-165`）。**设计建议**：generation 不得随关系删除/重建/退役/恢复重置；**待裁决**：ABA 最终归 DEC-004 与 G 裁决关系代次共同处理，不由本审查提前解决。
5. **代码事实**：`cmd/db-migrate/main.go:1470-1513` 的 `rebuildSequences` 执行 `DELETE FROM sqlite_sequence` 后仅按 `max(id)` 重建，丢 `seq_old`；与 DEC-008 精确等式 `seq_new=max(seq_old,max(id)_new)` 冲突（`G-DESIGN-RECORD.md:12/77`、`DECISION-REGISTER.md:125-132`）。迁移各步骤非同一事务（`db-migrate/main.go:257-314`：copy→backfill→sequences→fk→hash→meta 各自成事务）。若新增 generation 载体，必须并入 DEC-008 的单事务覆盖与 S1–S8 门禁；**不新增第二套迁移事务**。

## 1. generation 持久化候选载体及生命周期（可提方案、不确认 Schema）

- **代码事实**：现有权威“代次”语义分三类：① Host 级凭据代次 `registry_host_gen(host PRIMARY KEY, gen DEFAULT 0 CHECK(gen>=1))`（`canonical.sql:305-310`），递增唯一实现 `applyCredChangeSQL`（`credwrite.go:124-160`，INSERT 初值 1 + ON CONFLICT gen=gen+1）；② Source×Host 策略代次 `source_realm_policy.policy_gen`（`canonical.sql:69`，默认 1、CHECK>0），由 Add/Remove/Enable/Reset 等路径递增（`hostcaps.go:440`、`store.go:663`、`hostcaps.go:598`）；③ Scheduler 内存代次 `s.gen[id]`（`scheduler.go:325/417/1072`，进程重启即清零、不持久化）。
- **代码事实**：`relation_instance_id` 语义已在 G 记录中冻结为“当前活动 Endpoint×Host 关系实例的数据库分配、单调递增、不可复用身份”（`G-DESIGN-RECORD.md:8-12/28-38`），但属于设计契约、非已批准 DDL；DEC-003 仍 OPEN（`DECISION-REGISTER.md:134-145`）。
- **设计建议（候选载体，均待裁决）**：
  - C1：`sources`/新 Endpoint 实体上增加 `node_gen`、`endpoint_gen` 整数列，随实体生命周期持久化，删除实体后随墓碑保留高水位。优点：提交时同表读取、事务内 CAS 简单；风险：与 DEC-003 的实体拆分/列迁移强耦合。
  - C2：独立 `node_generation(node_id, gen)` / `endpoint_generation(endpoint_id, gen)` 表（类比 `trusted_mapping_generation`，`canonical.sql:111-114`），实体删行但 generation 行保留。优点：高水位独立于实体行、天然保留；风险：FK/CASCADE 归属须由 DEC-003 裁决。
  - C3：从 G 的 `relation_instance_id` 派生关系维度守卫，node_gen/endpoint_gen 仍独立表示实体维度，三维正交、互不替代（对齐 `G-DESIGN-RECORD.md:28-38` 与任务书“双层代次不可互替” R2.3-17：`TASKBOOK.md:1722`）。
  - 共同生命周期契约（建议）：首次分配有可审计起点；每次“实质失效事件”同事务递增；删除/重建/退役/恢复后**不得重置**为旧值；达整数上限失败关闭、不回绕（对齐 G 对序列上限的要求 `G-DESIGN-RECORD.md:78`）。
  - **待裁决**：上述载体仅是物理候选；实际字段、PK/FK/CASCADE、所在表均由 DEC-003 与 DEC-004 联合裁决，本审查不确认任何 Schema。

## 2. 初始值 / 递增 / 溢出 / 缺失值 / 损坏值处理

- **代码事实（可复用范式）**：
  - 递增：`gen=gen+1` 在 INSERT ON CONFLICT 的同一 SQL 内完成（`credwrite.go:127-135`、`hostcaps.go:440`、`store.go:663`）。
  - 缺失值三态：有凭据/Gen≠0 但缺 `registry_host_gen` 行 → `StaleSnapshot` 拒绝；无凭据且 Gen=0 才 `INSERT OR IGNORE ... gen=0` 建行（`commit.go:173-183`）。官方策略缺行 → `CredGenKnown=false`，凭据认证被门禁拒绝（`policy.go:134-135`、`identity.go:133-135`）。代次读取遇 DB 错误一律 fail closed（`policy.go:136-137`、`commit.go:184-185`）。
  - gen 不等即旧证据：recovery CAS `gen=?` 且 `EXISTS(registry_host_gen g WHERE g.gen=?)`（`probe_retry.go:129-149`）；派生 `recCurrent/scopedCurrent` 要求 gen 相等（`recovery.go:117-120`）；到期扫描 curGen!=c.Gen 跳过（`recovery_expire.go:113-126`）。
  - CHECK 约束：`registry_host_gen.gen>=1`、`policy_gen>0`，阻止部分损坏值写入（`canonical.sql:113/69`）。
- **代码事实（不安全初值/旁路，须列为反例）**：
  - `AddSourceHost` 重建 recovery 用 `COALESCE((SELECT gen FROM registry_host_gen WHERE host=?),0)`（`hostcaps.go:470-473`），缺行默认 0。
  - `recovery.gen` 缺行按 0（`recovery_expire.go:117-118`、`recovery.go:81-82`）；`classifyRetryReject` 缺行按 -1（`probe_retry.go:173-175`）。
  - 重建 policy_gen=1（`hostcaps.go:437`）在 W10 ABA 中与旧票据快照重新匹配（`Q2-MATRIX.md:163-164`）。
  - `HasPolicyGen=false` 跳过 policy 校验（`commit.go:152-165`；票据字段 `commit.go:56-59`），G 补充裁定禁止此旁路（`G-DESIGN-RECORD.md:121`）。
  - `gen=gen+1` 无上限检查；冻结代码无 MaxInt64/round-trip 防护（全仓 `overflow` 0 命中生产代码）。
- **设计建议**：
  - 初始值必须来自可审计的权威分配点（如新建实体时数据库分配的新身份/新代次），而非 `COALESCE(...,0)` 或 magic 1；“缺行”“未知”“无证据”须用独立标志表达（如已有的 `CredGenKnown`），不得压成 0。
  - 缺失/损坏（NULL、负数、越界、类型错误、无权威来源）一律 **拒绝写入并 fail closed**，不得默认 0；读取路径显式区分 `ErrNoRows` 与 DB error。
  - 递增在单事务内 `gen=gen+1 ... RETURNING` 并带回读验证；预检 `gen < MaxInt64`，溢出则拒绝操作、单调递增不回绕。
  - **待裁决**：具体初值/哨兵取值、是否用 NULL、溢出错误码与恢复流程，须 DEC-004 定稿并由 DEC-005 票据维度对齐。

## 3. 删除 / 重建 / 退役 / 恢复后是否重置导致 ABA

- **代码事实**：
  - `RemoveSourceHost` 在单 `BEGIN IMMEDIATE` 内 `DELETE` caps/policy/health_scope/recovery（`hostcaps.go:537-549`）；无跨删除存活的 generation，删除后重建进入同一套初值（`hostcaps.go:435-473`）。
  - W10 ABA 四场景：`Q2-MATRIX.md:151-165` 确认单纯删除由写事务串行化 + caps 存在性检查挡住（场景①），但删除后同 Node×Host 重建时旧票据 `policy_gen=1` 重新匹配（场景②③），迟到 Retry 无 policy_gen 校验（场景④，`probe_retry.go:129-149`）。
  - 退役/恢复路径：`ChangeEndpoint` 删除 policy、重置 caps、不重置 recovery（`host.go:196-258`）；`SetSourceEnabled` 0→1 只清 retry_failures/next_probe_at 并递增 policy_gen（`store.go:643-668`），无独立 node/endpoint gen；`RemoveSourceHost`/`AddSourceHost` 未区分逻辑退役与物理删除（DEC-009 已批准 tombstone+新身份，但冻结代码仍是原地 DELETE，`DECISION-REGISTER.md:114-123`）。
  - 进程内 Scheduler 代次 `s.gen[id]` 在 `Forget`/`Revive` 递增（`scheduler.go:325/417`），但重启清零，不能跨进程存活。
- **设计建议**：generation 高水位必须与实体/关系的逻辑生命周期绑定：删除关系仅移除活动记录并保留 generation 高水位；重建分配新代次；节点/端点禁用→启用按状态守卫拒绝旧任务，但**不得把禁用再启用视为删建**（`G-DESIGN-RECORD.md:55`），仅当身份真实替换（DEC-009 退役建新）或关系删建时才产生新代次。ABA 的跨删除守卫须由 G 关系实例代次 + node_gen/endpoint_gen 联合保证；不得用单一 policy_gen=1 复位。
- **待裁决**：禁用/启用、退役/恢复、同事务删建是否算“新生命周期”及是否重置代次；归 DEC-004 + DEC-009/DEC-005 + G 联合裁决，本审查不提前确认。

## 4. 读取 / 写入 / 验证路径如何证明 generation 真实有效

- **代码事实（读写验证链）**：
  - 写入起点快照：探测入队读取 `registry_host_gen` 的 `(gen, digest)` 元数据用于提交 CAS（`hostprobe.go:23/446`）；`HostProbeCommit.Gen/CredDigest/HasCredential` 必须来自 Creds.Snapshot，事务内不重新推导（`commit.go:39-63`）。
  - 提交事务内校验：`commitHostProbeTx` 在 `BEGIN IMMEDIATE` 内重读 sources.status、caps 存在/启用、policy_gen（若 `HasPolicyGen` 才校验）、`registry_host_gen` 三态（`commit.go:123-190`），全通过才 UPSERT recovery（`commit.go:334-345`）。
  - Retry 校验：SQL 中 `gen=? AND EXISTS(registry_host_gen g WHERE g.gen=?)` 且 caps/sources 启用（`probe_retry.go:129-149`）；拒绝时 `classifyRetryReject` 比对 rowGen/hostGen（`probe_retry.go:167-190`）。
  - 读取侧采信：`DeriveState` 要求 `RecoveryGen==CurrentGen && LastProbeAt>0` 与 `ScopedGen==CurrentGen` 才采信证据（`recovery.go:117-131`）；到期扫描重读 curGen 比较（`recovery_expire.go:113-126`）。
  - 认证侧：`AuthorizeCredential` 要求 `CredGenKnown && snap.Generation==policy.CredGen`（`identity.go:101-140`）。
  - 审计表：`trusted_mapping_generation`/`trusted_replica_generation` 的递增与审计同事务（`trustedmap.go:16`、`main.go:1140-1145`）；但 `sqlite_sequence` 不进 schema.Hash，需独立门禁（`G-DESIGN-RECORD.md:115`）。
- **设计建议**：
  - generation 有效性证明须闭环：①票据包含的节点/端点代次与提交时数据库当前值相等（或匹配的权威快照）；②缺失/未知显式失败；③代次高水位持久化且只在权威事务中递增；④提交与读取在同一 write 事务线性化点内，拒绝时不得修改任何恢复状态字段（对齐 `G-DESIGN-RECORD.md:63-66`）。Retry 必须补齐与 Commit 等价的完整守卫（G 记录 `:66` 已指出差异）。
  - 验收侵入测试：移除 generation 校验，相关测试必须失败（`TASKBOOK.md:855-856`）；覆盖删除后迟到提交/重试（`Q2-MATRIX.md:167-171`）；高水位哨兵、事务回滚、整数上限（`G-DESIGN-RECORD.md:103-115`）。
- **待裁决**：完整票据字段集（是否含 attempt、BaseURL 快照、Endpoint 选择身份）属 DEC-005/DEC-004 联合裁决；本审查不定义票据结构。

## 5. 对 DEC-003 存储关系 / FK / CASCADE 的依赖

- **代码事实**：冻结 schema 中 9 张 CASCADE 表以 `sources(id)` 为父（`canonical.sql:65/78/98/175/194/203/259/279/290`，均 `ON DELETE CASCADE`）；`registry_host_gen`（`:305`）与 `trusted_*_generation`（`:111/152`）为独立主键表、无 FK；`registry_host_recovery` 主键 `(source_id, family, scope)`（`:302`）。删除 Source 会级联清掉恢复/能力/策略行，代次表行保留。DEC-003 仍 OPEN，三项未决（健康表 Endpoint 级键、registry_host_recovery 的 Node×Host 归属、source_id_aliases 约束）见 `DECISION-REGISTER.md:134-145`。
- **设计建议**：node_gen/endpoint_gen 载体不得独立于 DEC-003 自定 PK/FK/CASCADE。若采用 C2 独立表，须明确：代次行是否随实体物理删除而删（不建议删高水位）、是否受 CASCADE 波及、别名/tombstone 如何解析旧代次。G 的 relation_instance_id 依赖 `(endpoint_id, normalized_scope)` 唯一约束（`G-DESIGN-RECORD.md:34`），不得由本审查确认该约束的迁移形态。
- **待裁决**：所有载体表的 PK/FK/CASCADE/唯一约束与 14 张关联表迁移矩阵（`TASKBOOK.md:895`）归 DEC-003；DEC-004 仅提出代次语义需求，不越界裁决。

## 6. 对 DEC-008 单事务迁移约束的影响

- **代码事实**：
  - DEC-008 已批准精确等式 `seq_new=max(seq_old,max(id)_new)`，覆盖全部 AUTOINCREMENT 表，空表 max=0、无旧序列行 seq_old=0、禁止 NULL、单事务逐表读回（`DECISION-REGISTER.md:125-132`）。
  - 现行 `rebuildSequences` 反例：`DELETE FROM sqlite_sequence` 后仅按 `max(id)` 重建，丢 seq_old（`main.go:1496/1508`）；G 记录要求其缺陷先独立关闭（`G-DESIGN-RECORD.md:12/77`）。
  - 迁移流程分步各自成事务（`db-migrate/main.go:257-314`）；`backfillTrustedMappings` 为已有 Host 建 generation=1 行（`main.go:1116-1145`），属“无旧结构可推断时只建显式起点”的既有先例。
- **设计建议**：
  - 新增任何 generation 载体/序列依赖，必须并入 DEC-008 的**同一迁移事务**与 S1–S8 门禁（`G-DESIGN-RECORD.md:103-115`），不得新建第二套迁移事务或 staging 中间库（服从任务书 §9.3.1 单库单事务原地迁移）。
  - 若 generation 借 AUTOINCREMENT 身份（C3 关系实例 ID），必须保证 `seq_new=max(seq_old,max(id)_new)` 正确；回滚后未提交 ID 可复用但不得进入票据（`:113-114`）。
  - `sqlite_sequence` 不混入 schema.Hash，须独立序列完整性检查（`:115`）。
- **待裁决**：generation 载体是否含 AUTOINCREMENT 列、是否纳入 DEC-008 逐表读回清单，待载体形态裁决后由 DEC-008 修复验收确认。

## 7. 现有数据如何初始化 generation，哪些无法安全推导

- **代码事实（现有可映射来源）**：
  - `registry_host_gen.gen` 是 Host 级凭据代次，可由旧库直接复制（迁移 copyAll 原样搬表），已有 Host 的当前值即权威起点。
  - `trusted_mapping_generation`/`trusted_replica_generation` 在旧库不存在，现有迁移按“配置过能力的 Host”建 generation=1（`main.go:1116-1145`），映射本身不推断。
  - `source_realm_policy.policy_gen` 随旧表复制（`main.go` copy 步）；既有 policy 行保留当前代次。
  - recovery 行 `gen` 随 `registry_host_recovery` 复制；若旧库缺行则按 0/-1 处理（`recovery_expire.go:117-118`、`probe_retry.go:175`）。
- **无法安全推导、必须显式裁决/人工输入的项**：
  - Node/Endpoint 实体拆分后的 node_gen/endpoint_gen：冻结库没有这些字段，也无 Node/Endpoint 实体表；无法从旧 `sources.id`/base_url 推算“实体维度的当前代次”。**待裁决**：新建实体时从何起点、能否一律用一个权威分配点，不得默认 0。
  - 删除/重建历史：审计/事件表只记录动作（`recordSourceHostEventTx`），不保存跨删除的关系实例高水位；无法从现存数据重建已删关系的代次序列。**待裁决**：是否引入持久高水位及起点。
  - 退役/改址的 Endpoint 新旧身份：`ChangeEndpoint` 原地 UPDATE base_url 且删 policy（`host.go:235-251`），未记录旧身份的 generation 终值；DEC-009 已批准 tombstone+新身份但代码未落地（`DECISION-REGISTER.md:114-123`）。旧代次无法从当前行反推。
  - 凭据代次==0 的行语义：`registry_host_gen` schema CHECK gen>=1（`canonical.sql:113`），但 commit 会插入 gen=0 行（`commit.go:179-183`），历史库可能存在 gen=0；“0 是合法初值还是缺失哨兵”不可从数据本身判定。**待裁决**。
  - 进程内 `s.gen[id]` 无持久化，重启后无法恢复历史代次。**待裁决**：是否需把持久化代次作为唯一权威（DEC-005 运行模型未决）。
- **设计建议**：新增 generation 的初始化采用“显式权威分配 + 回读验证”，不采用从旧字段智能推断；对无法推导的实体，定义 fail-closed 引导流程（无权威代次则不派发任务），而非填 0/1 了事。

## 8. 不安全初始化案例清单（供机器校验数组）

1. `AddSourceHost` 重建 recovery 用 `COALESCE((SELECT gen FROM registry_host_gen WHERE host=?),0)`：缺行默认 0（`hostcaps.go:470-473`）。
2. `AddSourceHost` 重建 policy_gen=1 与旧票据重新匹配，形成 W10 ABA（`hostcaps.go:435-441`；`Q2-MATRIX.md:163-164`）。
3. `commitHostProbeTx` 缺 registry_host_gen 行且无凭据/Gen=0 时 `INSERT OR IGNORE ... gen=0`：把“无代次”当作 0 合法值（`commit.go:173-183`）。
4. `HasPolicyGen=false` 跳过 policy_gen 校验：票据可绕过策略代次守卫（`commit.go:56-59/152-165`；G 补充裁定禁止，`G-DESIGN-RECORD.md:121`）。
5. `registry_host_gen` 缺行在 `recovery_expire.go:117-118`/`recovery.go:81-82` 按 0、在 `probe_retry.go:175` 按 -1：缺失值被折算成可比较整数。
6. Scheduler `s.gen[id]` 与墓碑仅内存、重启清零：不能作为跨进程存活的 generation 权威（`scheduler.go:316-360`）。
7. 无任何 generation 递增的整数上限检查，溢出回绕未防（全仓生产代码无 MaxInt64/gen 溢出分支）。
8. `SetSourceEnabled` 禁用→启用只递增 policy_gen、清 retry_failures/next_probe_at，不维护独立 endpoint gen，旧任务可能在启用后通过 policy 重新匹配（`store.go:643-668`；行为边界待裁决）。
9. `rebuildSequences` 丢 `seq_old`：若 AUTOINCREMENT 承载关系/实体身份，删除高水位行后迁移可降低序列（`main.go:1496/1508`；`G-DESIGN-RECORD.md:77`）。
10. `backfillTrustedMappings` 以 generation=1 作起点：作为“无旧结构可推断”的先例可以，但不得据此把 node/endpoint generation 也默认 1（`main.go:1140-1145`）。

## 9. 边界声明

- 本报告不修改任何代码、Schema、DB、DEC 状态；不提交；未确认任何 Schema 或 DEC 批准。
- 不替 DEC-003 裁决存储关系/FK/CASCADE，不替 DEC-005 裁决运行模型/票据，不替 DEC-010 裁决健康聚合，不替 DEC-008 确认迁移实现；G 的 relation_instance_id 语义按冻结记录引用，不扩展解释。
- 标注“设计建议/待裁决”的条目在 DEC-004 正式通过前均不得作为实现依据。
