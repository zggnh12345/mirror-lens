# G / RED-A — 独立只读反例审查：SQLite AUTOINCREMENT 序列在删除、全表清空、迁移重建、事务回滚后的不复用证明

- 角色：RED-A（挑战点 1 反例审查）
- 冻结基线：commit `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`（独立 worktree `/opt/data/cache/scratch/3.5.27-review/g-red-a`，detached，工作树干净）
- 取证方式：`git show <基线SHA>:<path>` + `git grep <基线SHA>`，仅用冻结代码自证；不读取其他审查 Agent 的中间报告，不照抄三方审查或裁决结论。设计记录 `G-DESIGN-RECORD.md` 仅作背景输入（本审查未据其结论）。
- 证据类型标注：**代码事实(file:line)** / **设计建议** / **待裁决**。
- 只读约束：未修改任何项目文件、未改 DEC 状态、未提交推送。

---

## 一、canonical.sql 中全部 AUTOINCREMENT 表穷尽清单

用 `git show <基线>:internal/store/schema/canonical.sql` 逐行提取 `CREATE TABLE` 与 `AUTOINCREMENT`，共 **12 张表**（**代码事实**，行号为 canonical.sql 行号）：

| # | 表名 | `id INTEGER PRIMARY KEY AUTOINCREMENT` 行号 |
|---|------|-------------------------------------------|
| 1 | `sources` | canonical.sql:33 |
| 2 | `trusted_mapping_audit` | canonical.sql:118 |
| 3 | `trusted_replica_audit` | canonical.sql:159 |
| 4 | `checks` | canonical.sql:174 |
| 5 | `proxy_speed` | canonical.sql:193 |
| 6 | `live_speed` | canonical.sql:202 |
| 7 | `tokens` | canonical.sql:211 |
| 8 | `source_events` | canonical.sql:248 |
| 9 | `blob_integrity_failures` | canonical.sql:327 |
| 10 | `source_groups` | canonical.sql:340 |
| 11 | `audit` | canonical.sql:356 |
| 12 | `trusted_relays` | canonical.sql:373 |

### sqlite_sequence 相关处理穷尽清单（**代码事实**）

1. **canonical.sql 无任何显式 `sqlite_sequence` DDL**（`git show ... | grep -i sqlite_sequence` 返回零行）——该表由 SQLite 随 AUTOINCREMENT 自动创建。
2. `cmd/db-migrate/main.go:823`：`buildPlan` 复制表时跳过 `schema_meta` 与 `sqlite_sequence`——**源库的高水位 seq_old 从不被复制到目标库**。
3. `cmd/db-migrate/main.go:887`：源库多余表检查时忽略 `sqlite_sequence` 与 `_writable`——源 seq 被静默丢弃，不报错。
4. `cmd/db-migrate/main.go:295` → `:1470-1509`：`rebuildSequences(target, plan)` 在迁移流程中调用（step: sequences，位于 `step: trusted-mappings` 之后、`step: fk`/`step: hash` 之前），其实现：
   - `:1472` 注释明确“不复制旧 sqlite_sequence 的滞后值”；
   - `:1474` 用 `SELECT name,sql FROM sqlite_master WHERE type='table' AND sql LIKE '%AUTOINCREMENT%'` 枚举目标库全部 AUTOINCREMENT 表（即上表 12 张，C 一旦新增关系实例表也会自动落入此枚举）；
   - `:1496` `DELETE FROM sqlite_sequence`——**无条件清空目标库全部序列高水位**；
   - `:1501` `SELECT max(id) FROM "<表>"`——**只读当前最大 id**；
   - `:1508` `INSERT INTO sqlite_sequence(name,seq) VALUES(?,?)`——**仅写入 max(id)**；
   - 全程**没有任何一处读取 seq_old**（`git grep -n 'sqlite_sequence' <基线>` 全树命中仅 main.go:823/887/1472/1496/1508/1509 与 schema.go:186 注释）。
5. `internal/store/schema/schema.go:186-187`：`schema.Hash` 明确排除 `sqlite_sequence`——“hash 不包含任何业务行，也不包含 schema_meta 里的值和 sqlite_sequence 的当前值”；`hashQuery` 的 SQL（`:192`）含 `name NOT LIKE 'sqlite_%'` 条件。**结构哈希门禁无法发现序列高水位被改写。**

---

## 二、逐场景反例推演

> 推演用隔离的进程内 SQLite（`:memory:`，未写任何文件）验证了 SQLite 原生语义；下列编号 P1–P4 为实测结果，归属 **代码事实/SQLite 语义实测**。

### 场景 1：普通 DELETE 关系行后序列高水位是否保留

- **SQLite 语义**：DELETE 单行不回退 `sqlite_sequence`。实测 P1：写入 3 行（seq=3），删除 `id=3` 后再插入得到 `id=4`、seq=4。
- **结论**：只要不触碰 `sqlite_sequence`，普通 DELETE 保留高水位，AUTOINCREMENT 保证**已分配过的 id 不复用**。**代码事实（SQLite AUTOINCREMENT 语义 + P1 实测）**。
- **对 C 的含义**：选择 C 后，若关系实例表用 AUTOINCREMENT 的 `relation_instance_id` 作 `relation_gen`，运行期的“删除关系→重建关系”不会复用 id，单靠普通 DELETE 无法构造反例。C 在挑战点 1 的风险不在此处，而在场景 2/3/4。

### 场景 2：DELETE FROM sqlite_sequence 后重建是否回退

- **SQLite 语义**：`DELETE FROM t`（全表清空）本身**保留** seq（实测 P2：清空后 seq=4，下一插入 id=5）；但删除 `sqlite_sequence` 中的高水位记录会让序列从头开始。实测 P2：删记录后再插入，新 id 从 1 重新计数（表中 id=5 行仍在，新插入得到 6，说明高水位被重置为 max(id)+1 而非原 seq）。
- **冻结代码**：`main.go:1496` 的 `DELETE FROM sqlite_sequence` 正是这个操作——它抹掉目标库全部 AUTOINCREMENT 表的高水位，再用 `max(id)` 重建。
- **结论**：只要表尾存在已删除的“空洞”（最高 id 的行被删过），`max(id)_new < seq_old`，重建后下一次插入就会复用已经发放过的 id。**代码事实（main.go:1496、:1501、:1508 + P2 实测）**。

### 场景 3：rebuildSequences 当前实现是否违反 DEC-008 等式

DEC-008 强制前置：`seq_new = max(seq_old, max(id)_new)`。

- 当前实现 `seq_new = max(id)_new`（`main.go:1508`），且 `seq_old` 从未被读取（源 `sqlite_sequence` 在 `:823` 与 `:887` 被跳过，目标 `sqlite_sequence` 在 `:1496` 被先删后建）。因此：
  - **当 `seq_old > max(id)_new`**（表尾有删除空洞、或曾发生回滚、或源库高水位因历史操作领先于当前行）时，`max(id)_new < max(seq_old, max(id)_new)` ⇒ **等式被破坏，SEQ 回退**。当 `seq_old <= max(id)_new` 时等式偶然成立，但这是数据依赖的巧合，不是机制保证。
- C 一旦把关系实例表建成 AUTOINCREMENT，`main.go:1474` 的 `LIKE '%AUTOINCREMENT%'` 枚举会自动把新表纳入 `rebuildSequences`，于是 `relation_instance_id` 作为 `relation_gen` 也会在迁移时被重置为 `max(id)`——**C 的 relation_gen 单调性在迁移路径上没有保障**。**代码事实（main.go:295, :823, :887, :1470-1509；canonical.sql AUTOINCREMENT 枚举）+ 设计判断**。
- 门禁失效放大：`schema.Hash` 排除 `sqlite_sequence`（schema.go:186-187, :192），因此 `requireCanonicalOutputHash`（main.go:302 附近）与 `schema.Verify` 都不会发现 seq 回退——**序列破坏可静默通过现有全部哈希门禁**。**代码事实**。

### 场景 4：未提交事务分配后回滚的 ID 是否可能被后续已提交关系复用并导致票据混淆

- **SQLite 语义**：`sqlite_sequence` 的更新受事务保护，随回滚撤销。实测 P3：事务内插入得到 `id=2`、seq 临时=2；`ROLLBACK` 后 seq 回到 1；随后新提交插入再次得到 `id=2`——**回滚分配的 id 被后续提交复用**。**代码事实（P3 实测）**。
- **冻结代码的相关事实**：`hostcaps.go:437` 的 `VALUES(?,?,?,?,1,?)` 把 `policy_gen` 初始化为 1，`:440` 的 UPSERT 用 `policy_gen=source_realm_policy.policy_gen+1`；`registry_host_recovery.source_id` 外键 `ON DELETE CASCADE`（canonical.sql:290），UPSERT 键 `(source_id,family,scope)`（canonical.sql:298）。这些都是按业务键/代次字段工作，**没有把 AUTOINCREMENT id 当作跨事务唯一的票据身份**——现行代码不依赖“id 回滚后不复用”这条不成立的性质。
- **对 C 的反例**：若 C 在关系实例创建事务内分配 `relation_instance_id` 并据此签发票据/令牌，而事务随后回滚，则该 id 可被后续已提交关系重新取得；旧票据里的 `relation_gen` 与新关系的 `relation_gen` 相同 ⇒ **票据混淆**。这是 AUTOINCREMENT 的固有语义，schema 层无法靠“加 AUTOINCREMENT”消除。**代码事实（P3 实测）+ 设计建议**。
- **处置属未裁定决策**：票据身份是否允许仅由 `relation_instance_id` 构成、还是必须叠加非复用随机分量/仅提交后签发，涉及 C 的身份模型语义，**待裁决**。

### 场景 5：达到整数上限行为

- **SQLite 语义**：AUTOINCREMENT 达到 `9223372036854775807`（最大 INTEGER）后，INSERT 报 `SQLITE_FULL: database or disk is full`（实测 P4）。AUTOINCREMENT 绝不回收表中较小的空闲 id，因此该表在耗尽后**永久拒绝新插入**，除非重建序列或改方案。**代码事实（P4 实测）**。
- **冻结代码**：`main.go:1508` 写入 `max(id)`，上限附近 `max(id)` 可取到 2^63-1；无接近上限的检测或降级逻辑（`git grep` 全树无相关阈值）。**代码事实**。
- **对 C 的含义**：若 `relation_instance_id` 是每次关系实例创建都递增的全局序列，长期运行会单调逼近上限；无监控/换代数机制时，到期后所有新建关系失败。**设计建议**。

---

## 三、G 选择 C 在该挑战点上的失败条件与必须补的门禁

### 3.1 失败条件（_FAIL，命中任一即 C 在本挑战点不成立_）

- **F-1 序列回退失败**：`main.go:1496` 的 `DELETE FROM sqlite_sequence` + `:1508` 仅写 `max(id)`，在表尾存在删除空洞时使 `seq_new = max(id)_new < seq_old`，违反 DEC-008 的 `seq_new = max(seq_old, max(id)_new)`。C 的关系实例表（AUTOINCREMENT）一旦经 `db-migrate` 重建，`relation_instance_id` / `relation_gen` 回退并可复用历史值。**代码事实（main.go:823, :887, :1496, :1501, :1508）**。
- **F-2 seq_old 不可得失败**：源 `sqlite_sequence` 在建计划时被跳过（main.go:823）且在多余表检查时被忽略（main.go:887），`migrationPlan`（main.go:773-780）也没有字段保存任何表的 `seq_old`——**实现 DEC-008 所需的最小值根本没有被采集**，不是“算错”而是“无输入”。**代码事实**。
- **F-3 门禁盲区失败**：`schema.Hash` 排除 `sqlite_sequence`（schema.go:186-187, :192），结构哈希与 `schema.Verify` 无法检测 seq 回退；`rebuildSequences` 所在的 step: sequences 位于 step: hash 之前，但 hash 不覆盖 seq，故“哈希通过”不等于“序列未被破坏”。**代码事实**。
- **F-4 回滚复用失败**：事务回滚会撤销 `sqlite_sequence` 的分配（P3），若 C 的票据身份只含 `relation_instance_id`，回滚 id 会被后续提交关系复用 ⇒ 票据混淆。**代码事实（P3 实测）+ 设计建议**。
- **F-5 枚举扩散失败**：`rebuildSequences` 用 `LIKE '%AUTOINCREMENT%'`（main.go:1474）枚举目标库全部 AUTOINCREMENT 表，C 新增的关系实例表会被自动纳入重建范围；C 若假设“新表序列独立、不受旧逻辑影响”，该假设不成立。**代码事实**。
- **F-6 级联与 UPSERT 键不匹配失败（C 特有）**：canonical.sql:290 的 `registry_host_recovery.source_id ... ON DELETE CASCADE` 与 Recovery UPSERT 键 `(endpoint_id,family,scope)`（canonical.sql:289-298 现为 `(source_id,family,scope)`）在删除/重建关系行时级联清掉恢复状态；若 C 用 AUTOINCREMENT id 作 `relation_gen` 且该 id 因 F-1/F-4 复用，则相同 `(endpoint_id,family,scope)` 键下会出现“新关系、旧 gen 值”，恢复/票据判定可能把陈旧结论当作当前结论。**代码事实（canonical.sql:290, :289-298）+ 设计建议；C 对键的精确改名语义 待裁决**。
- **F-7 上限耗尽失败**：AUTOINCREMENT 达 2^63-1 后 SQLITE_FULL（P4），无检测/换代机制时新建关系永久失败。**代码事实（P4）+ 设计建议**。

### 3.2 必须补的门禁（_GATE，缺一不可_）

- **G-1 DEC-008 精确等式门禁（强制前置）**：`rebuildSequences` 必须在 `DELETE FROM sqlite_sequence`（main.go:1496）之前，从源库读取每张 AUTOINCREMENT 表的 `seq_old`，按 `seq_new = max(seq_old, max(id)_new)` 计算并写回；迁移后逐表断言 `sqlite_sequence.seq == max(seq_old, max(id)_new)`，不等即失败并保留旧库。**依据类型：代码事实（等式要求的输入缺失于 main.go:823/887/773-780）+ 设计建议**。
- **G-2 seq_old 采集门禁**：源库 `sqlite_sequence` 不得被无条件跳过；需在 `buildPlan`（main.go:823）阶段把每张表的 `seq_old` 读入 `migrationPlan` 的新字段，或显式复制源 `sqlite_sequence` 后再校正。禁止用 `max(id)` 代替 `seq_old`。**依据类型：代码事实（main.go:823, :887, :773-780）+ 设计建议**。
- **G-3 高水位哨兵回归门禁**：新增仓库级回归测试：在源表插入一个高位 id 哨兵行再删除，迁移后断言下一次 AUTOINCREMENT 分配 `> 哨兵 id`；覆盖“表尾空洞”“全表清空后仍留 seq”“空表”三种形态。该断言必须能因 main.go:1496 的当前实现而失败（RED），修正后转 GREEN。**依据类型：设计建议**。
- **G-4 哈希门禁扩展 / 独立序列门禁**：承认 `schema.Hash` 按设计排除 `sqlite_sequence`（schema.go:186-187, :192），因此不得用“结构哈希一致”替代序列校验；须补独立的高水位断言（G-1/G-3），或把序列高水位作为受保护数据单独校验。**依据类型：代码事实（schema.go:186-187, :192）+ 设计建议**。
- **G-5 回滚复用门禁（C 身份模型）**：证明并固化“回滚分配的 id 会被复用”（P3），据此要求 C 的票据/令牌身份不得仅由 `relation_instance_id` 构成——要么票据只在事务提交后签发，要么身份叠加非复用随机量/复合键；配回归用例让“旧票据 gen 与新关系 gen 相同”可检测。**依据类型：代码事实（P3 实测）+ 设计建议；具体身份构成 待裁决**。
- **G-6 枚举扩散门禁**：C 新增关系实例表后，必须把该表加入 G-1/G-3 的逐表覆盖清单，并显式复核 `main.go:1474` 的 `LIKE '%AUTOINCREMENT%'` 自动纳入行为，不得假设新表序列“天然独立”。**依据类型：代码事实（main.go:1474）+ 设计建议**。
- **G-7 上限监控/换代门禁**：对每张承载 `relation_gen` 的 AUTOINCREMENT 表设置 seq 上限阈值（如接近 2^63-1 时 fail closed 并告警），并预先裁定换代/回收方案；无方案时 C 的该序列不能作为长期单调身份。**依据类型：代码事实（P4 实测）+ 设计建议；换代方案 待裁决**。
- **G-8 Recovery 键与 gen 一致性门禁**：在 C 的 `relation_gen` 全局代次下，验证 `(endpoint_id,family,scope)` UPSERT 与 `ON DELETE CASCADE`（canonical.sql:290）联动后，恢复状态/票据不因 gen 复用而把陈旧结论当当前结论。**依据类型：代码事实（canonical.sql:289-298）+ 设计建议；C 的最终键定义 待裁决**。

---

## 四、裁决意见

- **对挑战点 1 的结论：C 在该点上当前不成立（RED）**。冻结代码在迁移路径上系统性破坏 AUTOINCREMENT 高水位（main.go:823/887/1496/1501/1508），使“AUTOINCREMENT 的 relation_instance_id 作 relation_gen”的单调不复用性质**只在普通运行期成立、在迁移重建路径上失效**，且结构哈希门禁（schema.go:186-187, :192）对此盲区。事务回滚复用（P3）是额外的固有语义风险。
- **可转为 GREEN 的条件**：完整补齐 G-1 至 G-8 门禁，尤其是强制前置的 DEC-008 精确等式（G-1）与 seq_old 采集（G-2）；在补齐并有回归证据前，不应把“选择 C”视为已满足挑战点 1 的证明要求。
- **证据边界**：本报告为**代码级/ SQLite 语义级只读反例审查**，未执行 `go test`，不构成功能验收通过；`go build` 状态：**未执行**。所有“待裁决”项需 G 正式裁定后方可固化为冻结语义。
- 依据类型汇总：F-1/F-2/F-3/F-5 主体为**代码事实**；F-4/F-6/F-7 为代码事实 + 设计建议；G-1–G-8 为代码事实与**设计建议**的混合，标注见各条；C 的键改名/身份构成/换代方案三处为**待裁决**。
