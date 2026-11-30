# DEC-004 B 角色：node_gen/endpoint_gen 的并发 CAS 与 ABA 审查

- 审查角色：DEC4-B（并发、CAS 与 ABA），只读设计审查。
- 冻结代码基线：`7a3985cae60f6a3ff9374d0ddcc32224c007e88a`，worktree `/opt/data/cache/scratch/3.5.27-review/dec4-b`（detached）。
- 共同输入：`_inputs/TASKBOOK.md`、`_inputs/Q2-MATRIX.md`、`_inputs/G-DESIGN-RECORD.md`、`_inputs/DECISION-REGISTER.md`。
- 本轮边界：只读。不改代码 / Schema / DB，不提交，不改 DEC 状态。本报告只落 `DEC004-DESIGN-B.md` 一个文件。
- 标注约定：【代码事实(file:line)】= 冻结基线可核对事实；【设计建议】= 本审查提出的待实现方案；【待裁决】= 需 DEC-004 / DEC-005 / G 正式裁定，本审查不代替批准。
- 术语：`host_gen` 指 `registry_host_gen.gen`（Host 级凭据代次）；`node_gen`/`endpoint_gen` 是本轮审查对象，冻结代码**不存在**。

---

## 0. 一句话结论

冻结代码的线性化保证只覆盖「Host 凭据代次 + 摘要 + policy_gen + 能力行存在性」，且 Commit 与 Retry 的守卫强度不对等；`node_gen`/`endpoint_gen`/关系实例代次/attempt 全部是**待新增守卫**。删除后重建、停用后恢复、Endpoint 退役重建三类生命周期翻转存在真实 ABA 窗口，现有「事务原子性」不足以关闭它们。结论以【设计建议】和【待裁决】为主，不得以「BEGIN IMMEDIATE 保证原子性」代替逐守卫论证。

---

## 1. 步骤 1：Ticket 快照如何（以及为何无法）与当前 DB 状态比较

### 1.1 现状票据字段

【代码事实】`HostProbeCommit`（commit.go:42-64）现有字段：`SourceID, Host, Cap, PathMode, Reason, Transport, At, ErrText, Gen, CredDigest, HasCredential, PolicyGen, HasPolicyGen, TTL`。其中 `Gen` 是 Host 凭据代次，不是 Node/Endpoint generation；`PolicyGen` 是 Source×Host 策略代次。
【代码事实】`HostProbeRetry`（probe_retry.go:16-21）只有 `SourceID, Host, Gen, At` 四个字段，连 `PolicyGen`、`CredDigest` 都没有。
【代码事实】任务侧 `HostProbeJob` 有 `BaseURL`（hostprobe.go:31），但构造 `HostProbeCommit` 时（hostprobe.go:511-526）**未传入** BaseURL；票据里没有 endpoint_id、Node/Endpoint generation、关系实例 ID、attempt。
【代码事实】全仓对 `node_gen` / `endpoint_gen` 的关键字命中为 **0**（`grep -rn` 于冻结 worktree 的 `*.go`/`*.sql`）。它们不是现状机制，而是 DEC-004 待新增的守卫字段。Q2-MATRIX 亦记录同一事实（Q2-MATRIX.md:147「冻结代码 0 命中」）。

### 1.2 Commit 的 DB 比较点（事务内，线性化于写锁）

【代码事实】`CommitHostProbe` 在 `BEGIN IMMEDIATE`（commit.go:102）后调用 `commitHostProbeTx`（:112），事务内依次比较：
1. `sources.status` 存在且非 archived（:129-140）——身份存在性，无 generation；
2. `hostCapsConn` 行存在且 `enabled`（:141-151）——能力行存在性，无 generation；
3. `policy_gen` 快照比较（:152-165，`HasPolicyGen=true` 时）——这是唯一随管理操作递增的快照守卫；
4. Host 凭据代次三态：`curGen != p.Gen || curDigest != p.CredDigest` → `StaleSnapshot`（:167-190），缺行且有凭据或 p.Gen≠0 也拒绝（:174-178）；
5. 之后才写 `source_host_caps`（:217）、`source_health_scope`（:226-249）、读回（:255-258）、读旧 recovery（:266-283）、UPSERT `registry_host_recovery`（:334-346，冲突键 `(source_id,family,scope)`）。

【代码事实】注意 :141 的 `enabled` 检查读的是**当前 DB 值**，不是票据快照；因此「停用期间」旧任务会被挡（:148-151），但「停用后再启用」同一行恢复 `enabled=1` 后，旧任务在下一次提交时重新通过存在性检查——没有 generation 维度记录这次翻转。

### 1.3 Retry 的 DB 比较点（事务内，但守卫更弱）

【代码事实】`ScheduleHostProbeRetryClassified` 在 `BEGIN IMMEDIATE`（probe_retry.go:94）后：
- `SELECT retry_failures, next_probe_at`（:107-110），`next > r.At` → `CASLost`（:117-119）；
- `UPDATE ... WHERE source_id=? AND family='registry' AND scope=? AND gen=? AND next_probe_at<=? AND state<>'hard-excluded' AND EXISTS(registry_host_gen g.gen=?) AND EXISTS(sources enabled 非 archived) AND EXISTS(source_host_caps enabled)`（:129-149）；
- `RowsAffected()==0` 时走 `classifyRetryReject`（:169-195）分类。

【代码事实】Retry 的 `gen=?`（:139）与 `registry_host_gen g.gen=?`（:146）是**同一个 Host 凭据代次**，不是 node/endpoint 双代次；UPDATE 无 `policy_gen`、无 `CredDigest`、无 attempt、无关系实例 ID。Q2-MATRIX 已记录该事实（:86 W13、:158）。

### 1.4 判断

【设计建议】步骤 1 的目标语义应改为：票据携带 `node_id + node_gen + endpoint_id + endpoint_gen + relation_instance_id(relation_gen) + BaseURL 快照 + 规范化 Origin + credential gen/digest + policy_gen + attempt`；在**实际写入所在事务**内逐项读当前 DB 值比较，任一项不符即整笔拒绝，且不得修改 Recovery 的 `state/gen/next_probe_at/rec_failures/retry_failures/last_error/updated_at`（与 G-DESIGN-RECORD §6 冻结语义一致）。
【待裁决】`node_gen`/`endpoint_gen` 的存放载体（新增列 / 复用 `version` 列 / 独立表）、递增时机（删除重建 / 地址变更 / 停用启用 是否各 +1）、以及是否由 G 的 `relation_instance_id` 兼任关系生命周期代次，均需 DEC-004 明确，本审查不选定。

---

## 2. 步骤 2：Commit 与 Retry 是否在各自写入线性化点的同一事务内校验

【代码事实】Commit：是。`BEGIN IMMEDIATE` → 全部校验（:129-190）→ 全部写入（:217-346）→ `COMMIT`（:116-119 外层）。校验与 UPSERT 同事务、同 `*sql.Conn`，写锁从校验持续到 COMMIT。
【代码事实】Retry：是，但只在其**现有守卫集合**内成立。`BEGIN IMMEDIATE`（:94）→ SELECT → UPDATE 的 CAS 条件 → COMMIT（:160-164）。事务边界正确，问题在守卫内容缺失而非事务边界。

【设计建议】「事务保证原子性」只能证明：校验与写入不会被其他写事务插入交错；它**不能**证明：校验的字段足以识别「票据所属对象仍是当前对象」。CAS 的正确性 = 线性化点 + 完备的身份/代次谓词，二者缺一不可。因此结论必须写成：Commit/Retry 的事务边界已具备，谓词需补齐（见 §1.4），而不是「已有事务所以无 ABA」。

【待裁决】G-DESIGN-RECORD §6 要求 Commit 与 Retry 用「同一套完整守卫」。当前二者字段集差异显著（Commit 有 policy_gen/digest，Retry 两者皆无）。是让 Retry 直接复用 Commit 的守卫构造函数（推荐，避免两套谓词漂移），还是分别维护，需裁定；若分别维护，须以回归测试锁死两者等价。

---

## 3. 步骤 3：管理操作与旧任务 Commit 并发——各先后顺序结果

统一前提：SQLite `BEGIN IMMEDIATE` 是写互斥，管理事务与 Commit/Retry 之间等价串行，先后顺序由谁先拿到写锁决定。进程内 `sourceSlot.mu` 是第二层线性化点（coord.go:20、manage.go:73-79），但它**只在同进程有效**，且当前只覆盖 Node/Source 级任务。

### 时序表 T1：删除后未重建（旧 Commit 迟到）

| 步 | 旧任务 Commit | 管理操作 RemoveSourceHost | DB 结果 |
|---|---|---|---|
| 1 | 探测启动，快照 `policy_gen=1, host_gen=g, digest=d` | — | — |
| 2 | — | `BEGIN IMMEDIATE`，DELETE caps/policy/health_scope/recovery（hostcaps.go:522-545），COMMIT | 关系行消失 |
| 3 | `BEGIN IMMEDIATE`（commit.go:102）→ `hostCapsConn` 返回 nil（:141-147） | — | 返回 `HostCapsSourceChanged`，ROLLBACK，无写回 |

【代码事实】此路径**已经安全**：单纯删除由写事务串行化 + 能力行存在性检查挡住（对照 Q2-MATRIX §5.1 场景①）。但安全性只来自「行不存在」，不来自任何代次比较。

### 时序表 T2（ABA #1）：删除后同 Node×Host 重建 → 旧 Commit 通过

| 步 | 旧任务 Commit | 管理操作 | DB 状态 |
|---|---|---|---|
| 1 | 快照 `policy_gen=1, host_gen=g, digest=d` | — | caps/policy 存在，policy_gen=1 |
| 2 | — | `RemoveSourceHost`（hostcaps.go:487-554）DELETE 四表，COMMIT | 无行 |
| 3 | — | `AddSourceHost`（hostcaps.go:395-485）重建 caps；`source_realm_policy` 新建初值 **policy_gen=1**（:437）；recovery 重置 initial（:455-459/:470-475）；COMMIT | 新关系，policy_gen 又是 1，host_gen/digest 未变 |
| 4 | `BEGIN IMMEDIATE` → 行存在且 enabled（:141-151）→ `pg==1==p.PolicyGen`（:152-165）→ `curGen==g && curDigest==d`（:187）→ 全部通过 | — | **旧探测结果写入新关系的 Recovery**（UPSERT :334-346），`last_success_at` 被旧任务刷新 |

【代码事实】这是真实 ABA 窗口：`policy_gen` 复位为 1（hostcaps.go:437）与关系身份缺失叠加，使「旧票据」在重建后重新匹配。Q2-MATRIX §5.1 场景②③ 已独立记录同一结论。
【设计建议】引入跨删除存活、单调递增不可复用的关系实例 ID（G 的 `relation_instance_id`），票据携带 `relation_gen`，Commit 在 :141 之后增加「关系存在 && 当前 ID == 票据 ID」校验；删除重建必分配新 ID，旧票据恒不匹配。ID 只能在创建事务提交后发布给任务系统（G-DESIGN-RECORD §12.2 S7/硬规则）。
【待裁决】关系实例表 DDL、AUTOINCREMENT 序列修复（DEC-008，`rebuildSequences` main.go:1470-1509 未保留 `seq_old`）、以及 ID 是否进 Recovery 冲突键（G 裁决：不进，仍 `(endpoint_id,family,scope)`）需一并裁定。

### 时序表 T3（ABA #2）：删除后重建 → 旧 Retry 改新 Recovery 退避

| 步 | 旧任务 Retry | 管理操作 | DB 状态 |
|---|---|---|---|
| 1 | 本地执行失败，持有 `r.Gen=g` | — | 旧 recovery 行 retry_failures=n |
| 2 | — | RemoveSourceHost + AddSourceHost 重建（同 T2） | 新 recovery 行，gen=g，policy_gen=1，retry_failures=0 |
| 3 | `BEGIN IMMEDIATE`（probe_retry.go:94）→ SELECT 新行（:107）→ `next<=r.At` 通过（:117，新行 next=now 通常更小）→ UPDATE 的 `gen=g` 命中、`g.gen=g` 命中、caps/sources 存在（:129-149） | — | **旧 Retry 写回新行**：`next_probe_at` 与 `retry_failures` 被旧失败污染；`policy_gen` 完全没参与判定 |

【代码事实】Retry 的写集合只有 `next_probe_at/retry_failures/updated_at`（:130-131），它不改 `state/last_success_at`，因此危害是「让新关系继承旧退避」而非直接伪造成功结论；但足以延迟新关系恢复。Q2-MATRIX §5.1 场景④ 记录同一风险。
【设计建议】Retry 必须复用与 Commit 相同的守卫，至少补 `policy_gen` 快照比较与关系实例 ID 比较；并在 `UPDATE ... WHERE` 谓词中加入二者，而非事务外先读后写。`classifyRetryReject`（:169-195）的拒绝原因枚举需扩展，避免把「关系已换实例」误分类为 `cas_lost`/`gen_mismatch`，否则指标会掩盖 ABA。
【待裁决】退避字段是否允许被跨重建继承（G §7 明确「不得继承旧关系的退避、失败次数」），以及新关系初始 `retry_failures` 来源，需 DEC-004 与 G 对齐。

### 时序表 T4（安全）：凭据轮换并发旧 Commit

| 步 | 旧任务 Commit | 管理操作 ApplyCredWrite | DB 结果 |
|---|---|---|---|
| 1 | 快照 `gen=g, digest=d` | — | — |
| 2 | — | `BEGIN IMMEDIATE`（credwrite.go:56）→ `registry_host_gen.gen=g+1`（:132-135）→ recovery 重置 initial（:147-157）→ COMMIT | host_gen=g+1 |
| 3 | `BEGIN IMMEDIATE` → `curGen=g+1 != p.Gen=g`（commit.go:187） | — | `StaleSnapshot`，ROLLBACK，无写回 |

【代码事实】凭据维度已有可靠 CAS：Commit 校验 digest（:187），Retry 校验 `registry_host_gen.gen`（:146）。此路径安全。
【设计建议】保留该双维度；但注意它只覆盖凭据变更，不覆盖「同 gen 同 digest 下的关系删建」，不能据此宣称整体无 ABA。

### 时序表 T5（进程内安全，进程外未证）：slot 失效并发旧 Commit

| 步 | 旧任务 | 管理操作（ChangeEndpoint 等） | 结果 |
|---|---|---|---|
| 1 | `tryStartTicket` 取 `(gen=k, attempt=a)`（coord.go:67-82） | — | inflight=true |
| 2 | 网络阶段进行中 | `coordinateSource`（manage.go:50-86）持 `sl.mu` 调 fn 完成 DB COMMIT → 同锁内 `invalidateLocked()`：`gen++`、cancel、清 inflight（coord.go:109-118） | gen=k+1 |
| 3 | 进入提交：`commitIfValid(k, fn)`（coord.go:225-235）或 `commitIfRoundValid(k,a,tk,fn)`（:247-284） | — | `sl.gen != k` → 不执行 fn，旧结果被拒 |

【代码事实】进程内 slot 的 gen/attempt 双票据已经防住同进程内的 finish ABA 与提交 ABA（coord.go:80, :109-118, :209-220, :225-235, :247-284；manage.go:73-79）。
【待裁决】该 gen 是**进程内内存值**，进程重启即归零；G-DESIGN-RECORD §12.1/G-T7 明确要求「进程启动撤销旧 attempt 所有权」，依赖 DEC-005 的持久化 epoch/fencing token。跨进程/重启场景下旧票据复活必须用 DB 守卫关闭，不能用 slot gen 代替。

---

## 4. 步骤 4：Node 删除重建/停用恢复、Endpoint 退役重建是否 ABA

### 4.1 Node/关系删除重建
【代码事实】见 T2/T3：当前删除四表（hostcaps.go:522-545）不保留任何跨删除代次；重建时 `policy_gen=1`（:437）。属 ABA。
【待裁决】由 G 的 `relation_instance_id` 关闭，须与 DEC-004 的 node_gen 职责分工明确：node_gen 保护「Node 实体身份」，relation_instance_id 保护「Endpoint×Host 关系实例身份」，二者正交，不可互相替代（G §1/§8 第 8 条）。

### 4.2 Node 停用→恢复
【代码事实】Commit 在 :148-151 读当前 `caps.enabled`；停用期间旧任务被拒。但代码里没有记录「启用状态翻转次数」的字段，恢复启用后同一 Host 行的 `enabled=1`，旧票据的其它维度（host_gen/digest/policy_gen）在「只做启停」时完全不变。
【设计建议】停用→启用必须使 `node_gen`（及受影响的 `endpoint_gen`）递增，或在关系实例层重建（分配新 `relation_instance_id`）。G §4 冻结「Node/Endpoint 禁用启用不改变关系 ID；由对应 generation 守卫；禁用再启用不得让旧任务恢复写入权（依赖 DEC-004）」——因此**不能**用「重建关系」偷换，必须落到 generation。
【待裁决】生成元放在 Node 行还是 Endpoint 行、`SetSourceHostEnabled` 是否联动 bump、以及联动范围（只该 Host 还是整 Node），需 DEC-004 裁定。

### 4.3 Endpoint 退役重建 / 地址变更
【代码事实】票据无 `endpoint_id`、无 `BaseURL` 快照（commit.go:42-64；hostprobe.go:511-526 未传 BaseURL），因此「旧 Endpoint 结果写回新 Endpoint」在当前代码无法被识别——只要 `source_id/host/host_gen/policy_gen` 不变即通过。
【代码事实】`ChangeEndpoint`（manage.go:89-110）通过 `coordinateSource` 成功提交后 `invalidateLocked()` 使进程内 gen++，同进程可拒；但 DB 层无 endpoint 身份校验。
【设计建议】票据加入 `endpoint_id + endpoint_gen + BaseURL 快照 + 规范化 Origin`；Commit 事务内比较当前 Endpoint 身份/状态/endpoint_gen 与快照 BaseURL/Origin；退役重建分配新 endpoint_id 且新 endpoint_gen 从 1 起也不与旧票据冲突（因为 endpoint_id 已不同）。DEC-009 已批准「Endpoint 删除/地址变更走 tombstone+新身份」，可复用。
【待裁决】地址变更是否「同 ID bump endpoint_gen」（任务书 T113 提到两种选项）需 DEC-004 定；若选同 ID bump，则必须禁止 generation 回绕，并保证 bump 与 DB 写在同一事务。

### 4.4 ABA 路径汇总（供测试用例）
1. 删除后同 Node×Host 重建，`policy_gen` 复位 1 → 旧 Commit 写新 Recovery（T2）。
2. 删除后重建 → 旧 Retry 污染新 Recovery 退避（T3）。
3. 停用→启用（关系 ID 不变、host_gen/digest/policy_gen 均不变）→ 旧任务恢复写入权（§4.2，当前无 generation 守卫）。
4. Endpoint 退役重建 / 地址变更（新 endpoint_id/base_url）→ 旧票据无 endpoint 身份与 BaseURL 快照 → 旧结果写回（§4.3）。
5. 进程重启 / 多实例接管 → 进程内 slot gen 归零，若只靠内存 gen 则旧票据复活（§3 T5，依赖 DEC-005 fencing）。

---

## 5. 步骤 5：多 Endpoint/Host/Recovery family 并发时 generation 失效范围

【代码事实】当前代次与身份粒度：
- `registry_host_gen` 主键 `host`，Host 级；`applyCredChangeSQL` 按 host 批量重置所有相关 Node 的 recovery（credwrite.go:140-157）。
- `source_host_caps` / `source_realm_policy` 主键 `(source_id,host)`，Source×Host 级（Q2-MATRIX §4.1 表）。
- `registry_host_recovery` 主键 `(source_id,family,scope)`，其中 `scope=host`，即 Source×Host×family 级（Q2-MATRIX :123）。
- `sourceSlot` 按 `source_id` 懒创建（coord.go:30-48），一个 Source 一个槽、一个 inflight（:70-76），Node 级单飞。
- 进程内 `sourceSlot.gen/attempt` 只按 Source 失效（manage.go:75），无 Endpoint 维度。

### 5.1 失效过宽
【代码事实】凭据轮换按 Host 批量重置所有 Source 的 recovery（credwrite.go:147-157），且 `policy_gen` 是 Source×Host 单一值。若未来同 Node 的两个 Endpoint 指向不同版本/不同认证挑战，任一 Endpoint 的凭据变更都会把另一 Endpoint 的结论清成 initial。
【设计建议】「generation 必须与它保护的证据同粒度」（Q2-MATRIX.md:40 冻结原则）。若 Recovery 降为 Endpoint×Host，则凭据代次与 policy_gen 也须按同一身份维度拆分或明确「共享代次 + 按 Endpoint 快照」的读写规则；不得用一张 Host 级代次保护 Endpoint 级证据。
【待裁决】裁决 0（Recovery 身份粒度）是本节全部结论的前置；DEC-004 不得绕过它直接定义 endpoint_gen 作用域。

### 5.2 失效过窄
【代码事实】进程内 slot 按 Source 失效。若同 Node 多 Endpoint 并发探测，A Endpoint 的管理变更会使整个 Source 的 gen++，连带废掉 B Endpoint 的在途任务（过宽）；反过来，若将来把 slot 拆成 Endpoint 级而 DB 守卫仍按 Source×Host 比较，则 B Endpoint 的旧任务可能通过 DB 校验（过窄）。
【设计建议】进程内失效范围与 DB 谓词身份范围必须一致：slot 粒度、票据身份、Recovery 冲突键三者同维度；跨 Endpoint 的共享状态（caps/policy）另设聚合写入门禁，不能让单个 Endpoint 的旧结果直接覆盖共享能力（Q2-MATRIX §5.6 裁决 I）。
【待裁决】Endpoint 并发模型（M1/M2/M3）与 Node 单票保证见任务书 T94/T110；多 Endpoint 同时胜出时的「一次性提交权」尚未有原语（multi-endpoint-design-review §八.6），需 DEC-004 与 G 共同裁定。

### 5.3 Recovery family 维度
【代码事实】一条 `(source_id, family='registry', scope=host)` recovery 由 Commit 单事务派生（commit.go:266-346）；多 family 共用同一 `source_id/host` 但各自一行。
【设计建议】G §4 第 7 条冻结「多个 Recovery family 共用同一关系实例 ID」，G-T14 明确「不按 family 分配关系 ID」。因此 generation 失效应以关系实例为单位，一次失效同时覆盖该关系下所有 family；不得出现「registry family 已失效但另一 family 仍能用旧 relation_gen 提交」。
【待裁决】G §8 要求 credential/realm/node/endpoint 四类守卫独立，不得混为 relation_gen；它们与「关系实例 ID 统一」如何在票据中并存（多字段 vs 组合键），需 DEC-004 定字段规范。

---

## 6. 步骤 6：generation 与 G 的 relation_instance_id 如何共同防旧任务复活

【代码事实】G-DESIGN-RECORD 已冻结（但**未批准实现**）：关系实例 ID 唯一、DB 生成、单调递增不可复用（:9）；票据守卫字段 `relation_gen` 取其值（:10）；删除不重置序列（:18）；同 Endpoint 同 Host 删后重建必得新 ID（:19）；Endpoint 改址按 DEC-009 退役旧建新（:20/:49）；多 family 共用 ID（:21/:53）；Commit/Retry 同守卫同事务（:23/:63-66）；进程重启 attempt fencing 依赖 DEC-005（:25/:96-101）。

【设计建议】双层正交防线：
1. **身份/生命周期层（DB 持久化）**：`relation_instance_id` 判定「任务所属关系是否仍是当前活动关系」；`node_gen`/`endpoint_gen` 判定「实体身份/状态是否自票据签发后翻转」；`credential gen+digest` 与 `policy_gen` 判定「认证与策略快照是否过期」。全部在 Commit/Retry 的 `BEGIN IMMEDIATE` 事务内读当前值比较。任一项失败即拒，且不得触碰 Recovery 任何字段。
2. **执行所有权层（进程内 + 持久化）**：`sourceSlot.gen/attempt` 在同进程内防 finish/commit ABA；DEC-005 的持久化 epoch/fencing token 防进程重启 / 多实例接管后旧 goroutine 提交。G-T7 要求两维同时验证，缺一关闭。
3. 二者不可互相替代：关系 ID 无法感知「同关系内停用再启用」（G §4 第 50 行明示依赖 DEC-004）；进程内 gen 无法跨重启（coord.go:19-22 为内存态）。

【待裁决】
- 守卫字段全集与比较顺序（建议：关系存在 → endpoint/node 身份+gen → BaseURL/Origin 快照 → credential → policy → attempt/fencing → 写入）。
- `relation_instance_id` 序列修复（DEC-008 S1–S8）先行，否则 ABA 防线本身建立在可回退的序列上。
- 多实例运行模型（单活 / 多实例 / 主备），DEC-005 未定，G 不代选（G §12.1）。

---

## 7. 结论清单（逐条标注）

| 编号 | 结论 | 分类 |
|---|---|---|
| C1 | `node_gen`/`endpoint_gen` 在冻结代码 0 命中，是待新增守卫而非现状 | 【代码事实】commit.go:42-64 / probe_retry.go:16-21 / 全仓 grep |
| C2 | Commit 有 policy_gen + host_gen + digest + caps 存在性校验，与 UPSERT 同事务 | 【代码事实】commit.go:102/141-190/334-346 |
| C3 | Retry 有 BEGIN IMMEDIATE，但只校验 host_gen、caps/sources 存在性，无 policy_gen/digest | 【代码事实】probe_retry.go:94/129-149 |
| C4 | 事务边界正确 ≠ 谓词完备；不得用「原子性」代替 ABA 论证 | 【设计建议】§2 |
| C5 | 删除后未重建：旧 Commit 被存在性检查挡住，安全 | 【代码事实】commit.go:141-147 / Q2 §5.1① |
| C6 | 删除后重建（policy_gen 复位 1）：旧 Commit 可写新 Recovery，ABA 成立 | 【代码事实】hostcaps.go:437 + commit.go:152-190/334-346；【待裁决】补关系实例代次 |
| C7 | 删除后重建：旧 Retry 可污染新 Recovery 退避，ABA 成立 | 【代码事实】probe_retry.go:129-149；【待裁决】补 policy_gen + 关系守卫 |
| C8 | 凭据轮换并发：旧 Commit/Retry 被 host_gen CAS 拒绝，安全 | 【代码事实】commit.go:187 / credwrite.go:132-135 |
| C9 | 停用期间旧 Commit 被拒；停用再启用无 generation 记录，旧票据可恢复写入 | 【代码事实】commit.go:148-151；【设计建议】node_gen/endpoint_gen 递增；【待裁决】载体与联动范围 |
| C10 | Endpoint 退役重建/地址变更：票据无 endpoint_id/BaseURL 快照，DB 层无法识别，ABA 风险 | 【代码事实】commit.go:42-64 / hostprobe.go:511-526；【设计建议】补身份+快照守卫 |
| C11 | 进程内 slot gen/attempt 防同进程 ABA，但重启归零，不防跨进程复活 | 【代码事实】coord.go:19-22/109-118/225-284；【待裁决】DEC-005 fencing |
| C12 | 当前 host_gen 按 Host、caps/policy 按 Source×Host、slot 按 Source，与 Endpoint 级证据粒度不匹配 | 【代码事实】credwrite.go:147-157 / Q2 §4.1 / coord.go:30-48 |
| C13 | generation 失效范围须与证据同粒度：过宽会误废同 Node 其它 Endpoint，过窄会放过旧任务 | 【设计建议】§5.1/§5.2；【待裁决】裁决 0 |
| C14 | 多 family 共用同一关系实例 ID，失效以关系为单位覆盖全部 family | 【设计建议】G §4:21/:53 / G-T14；【待裁决】字段规范 |
| C15 | 防复活需 DB 身份层（relation_instance_id + node_gen/endpoint_gen + credential/policy 快照）+ 执行所有权层（slot attempt + DEC-005 fencing）双守卫 | 【设计建议】§6；【待裁决】DEC-004/005 + DEC-008 序列修复 |

---

## 8. 给裁决者的最小待办（本审查不执行）

1. DEC-004 先定义票据字段全集与 generation 载体/递增规则（C1/C9/C10/C15）。
2. 先关闭 DEC-008 `rebuildSequences` 未保留 `seq_old`（G-DESIGN-RECORD §8/§12.2），否则关系实例 ID 不可信（C6/C15）。
3. 决策裁决 0（Recovery 粒度）后才能确定 generation 作用域（C12/C13/C14）。
4. DEC-005 定运行模型与 fencing token，关闭跨重启 ABA（C11/C15）。
5. 验收矩阵至少覆盖 T1–T5 五组时序（T1/T4/T5 为安全对照组，T2/T3 为 ABA 反例），且 Commit/Retry 守卫等价性须有回归测试锁死（C3/C7）。

（本报告结束。仅本文件被创建，未改动代码、Schema、DB、DEC 状态。）
