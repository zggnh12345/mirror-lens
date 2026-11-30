# DEC-004 Node/Endpoint generation 拟议设计记录（待裁决，非批准）

- 层级：任务书（1f72046f）> 本记录。本记录只整理拟议语义，不构成 DEC-004 批准、不解除 G1-5 阻断、不授权实现。
- 冻结输入：代码 7a3985ca；任务书 1f72046f/blob 317d566b；设计文档 61c1fa4；G 记录 c58fddaf；Q2 矩阵 3e943618。
- 来源：DEC4-A/B/C 三方独立审查 + 主控抽查（详见 DEC004-DESIGN-SUMMARY.md）。
- 状态：DEC-004 = OPEN。不得提前解决 DEC-003/005/010。

## 1. 裁决目标（严格限定）
DEC-004 只解决两层 generation 的语义与失效边界：
- node_gen：Logical Node 的版本身份及失效边界。
- endpoint_gen：单个 Endpoint 的版本身份及失效边界。
必须回答：generation 在什么状态变化时递增、由哪个事务保证递增、旧任务在哪及如何被拒绝、是否存在删除重建/停用恢复 ABA。

## 2. 已证实基线（代码事实）
- 冻结代码 node_gen/endpoint_gen 全树 0 命中；无 Node/Endpoint 独立实体表（主控 git grep 核实）。
- 现有代次均为 Host 级/凭据级/进程内：registry_host_gen、source_realm_policy.policy_gen、sourceSlot.gen/attempt、Scheduler s.gen[id]。
- 现有 ABA 实证：删除重建 policy_gen=1 复位、旧 Retry 无 policy_gen 校验、停用再启用 gen 不变、Endpoint 退役票据无 endpoint_id/BaseURL 快照。
- 现有缺值默认 0 先例不安全（COALESCE 0、policy_gen=1、缺凭据行 gen=0 放行、HasPolicyGen=false 旁路）。
- 用户冻结约束：缺失 generation 不得未经证明默认 0（来源：用户 DEC-004 授权规格"语义隔离"节 + G-DESIGN-RECORD §8 fail-closed 范式，非任务书单行逐字原文）；generation 不改变 Node 一票语义、不把多 Endpoint 变多投票主体；node_gen/endpoint_gen/relation_instance_id/credential_gen/policy_gen 各司其职不可互替；关系增删由 relation_instance_id 承担。

## 3. 拟议语义隔离（待裁决，不批准）
| 身份/版本 | 语义 | 归属 |
|---|---|---|
| node_gen | Logical Node 版本，Node 级实质变化递增，影响该 Node 全部 Endpoint | DEC-004（本记录） |
| endpoint_gen | 单 Endpoint 版本，Endpoint 级实质变化递增 | DEC-004（本记录） |
| relation_instance_id | Endpoint×Host 关系实例身份 | G 已裁决，不替代 |
| credential_gen | 凭证版本 | 独立语义，不借用 |
| policy_gen | Host Realm Policy 版本 | 独立语义，不借用 |
| Runner epoch / attempt | 执行器世代与一次执行尝试 | DEC-005，不提前裁 |

## 4. 拟议事件矩阵原则（A 的 24 条事件归纳，待裁决）
- 必须增 node_gen：Node 级身份/配置实质变化、影响全部 Endpoint 的管理变更。
- 必须增 endpoint_gen：单 Endpoint 身份/地址/状态实质变化（DEC-009 退役旧 Endpoint 的 gen 终值）。
- 不应增 gen：健康观测、探测结果、吞吐量变化、普通探测调度、关系增删（由 relation_instance_id 承担）。
- DEC-009 衔接：改址=旧 Endpoint 退役（endpoint_gen 终值、ID 不复用）+ 新 Endpoint ID；node_gen 不变。
- 影响范围：Node 级变化影响该 Node 全部 Endpoint；Endpoint 级变化不得连带增 node_gen；不得改变一 Node 一票。
- 完整 24 条逐事件矩阵见 DEC004-DESIGN-A.md（原文保留）。

## 5. 拟议并发守卫（B 的 5 组交错时序，待裁决）
- Commit/Retry 各自 BEGIN IMMEDIATE 覆盖校验到 UPSERT，线性化边界正确；谓词缺 node/endpoint gen、Retry 缺 policy_gen/摘要。
- 拟议：票据携带 node_gen/endpoint_gen 快照；在写入事务内与当前 DB 状态比较，不等即拒绝。
- 双守卫（不替代、不合并）：DB 身份层 relation_instance_id + node_gen + endpoint_gen + credential/policy 快照；执行所有权层 attempt + DEC-005 fencing。
- 三组以上交错时序与 ABA 路径详见 DEC004-DESIGN-B.md（原文保留）。

## 6. 拟议持久化候选（C 的 C1/C2/C3，均为候选、不确认 Schema）
- C1：sources/新 Endpoint 实体加整数列，随实体生命周期持久化并保留删除后高水位。
- C2：独立 node_generation/endpoint_generation 表，实体删行但高水位行保留。
- C3：从 relation_instance_id 维度派生守卫，node/endpoint gen 仍独立表示实体维度。
- 三候选不写 decision-register、不确认为已批准 Schema；表归属/FK/CASCADE 归 DEC-003。

## 7. 初始化与异常（待裁决）
- 缺失 gen 不作合法 0；须 fail-closed 显式初始化。
- 可复用范式：CredGenKnown/commit 三态、gen 不等即拒绝、HasCredential||Gen!=0 时缺行即拒绝。
- 不可安全推导：Node/Endpoint 实体代次、跨删除高水位、退役旧身份终值、gen=0 语义、进程内代次（详见 DEC004-DESIGN-C.md 10 类案例）。
- 溢出：整数上限须检查，禁止回绕（冻结代码生产路径当前无此检查）。

## 8. 依赖（仅约束，不裁决）
- DEC-003：表归属、FK、CASCADE、Recovery 历史隔离——本记录只提依赖，不定义。
- DEC-005：Runner epoch、attempt、多实例 fencing、进程重启——本记录只指向，不设计。
- DEC-008：新增 gen 载体若用 AUTOINCREMENT，须并入任务书 §9.3.1 单库单事务原地迁移与 S1–S8 门禁；不得新增第二套迁移事务。
- A 票据契约：A-DESIGN-RECORD §1.1 冻结唯一 UPSERT 键 (endpoint_id,family,scope)，G-DESIGN-RECORD §3:37 重申不变；node_gen/endpoint_gen 作守卫字段，不改该键与字段契约。

## 9. 待裁决清单（交用户逐项裁定）
1. 载体：C1/C2/C3 或组合；是否引入独立 Endpoint 实体表（DEC-001 边界：sources.id=Logical Node、Endpoint 独立子实体、不引入 logical_nodes）。
2. 事件→gen 精确映射：禁用/恢复/归档/恢复/重命名等哪些增 gen。
3. 初始值策略：缺失 gen 的 fail-closed 初始化、gen=0 语义、存量可推导范围。
4. 与 relation_instance_id 的校验顺序、事务边界、票据字段契约（不改 A 的键）。
5. 是否需要独立于 DEC-005 的最小 fencing 约定（当前只能指向 DEC-005）。
6. DEC-003/005/010 接口依赖如何表达为约束而非裁决。

## 10. 边界声明
- 本记录是 DEC-004 待裁决设计记录，不标 APPROVED、不写 decision-register、不改任何 DEC/G1 状态、不进入实现。
- 未改代码/测试/Schema/DB/任务书/decision-register/三份状态文件；未提交推送。
- 治理状态：DEC-003/004/005/010 OPEN；DEC-008 设计闭合 PASS（S1–S8 NOT RUN、代码未授权）；DEC-009 APPROVED；G=C 已验收；G1-5 BLOCKED；G1 未 PASS；G2/生产/测试/Schema/DB 未授权。

---

# 附录 A：DEC-004 最终设计裁决（追加式决议，2026-11-30）

> 本附录记录用户最终裁决。上方 §1–§10 为裁决前设计记录，原样保留不重写。本附录是**设计语义批准**，不是实现授权，不解除 G1-5、不构成 G2、不进 DEC-005。

**总裁决：DEC-004 六项设计闭合 PASS。** 采用 Node 与 Endpoint 分别承载 generation 的双层模型；generation 只负责实体生命周期与执行配置失效，不取代关系实例身份、凭证版本、Realm Policy 版本或 Runner 执行所有权。

## A1. 持久化载体：C1+C2 组合
- Logical Node：现有 `sources` 记录承载 `node_gen`。
- Endpoint：独立 Endpoint 实体（目标名 `source_endpoints`）承载 `endpoint_gen`。
- 必须有独立 Endpoint 实体身份，Endpoint 不再只是 sources 上的可变 URL 字段。
- 不新增 `logical_nodes` 表（DEC-001：sources.id 继续代表 Logical Node）。
- 不采用一张通用 side-table 同时承载 Node/Endpoint generation。
- 不改变 Node 为投票主体、多 Endpoint 仍属同一 Node 的语义。
- 边界：这是**逻辑载体裁决，非 Schema 批准**；列定义、外键、唯一约束、删除策略、迁移算法归 DEC-003。

## A2. 事件→generation 精确映射（冻结）
| 事件 | generation 处理 | 失效范围 |
|---|---|---|
| Node 禁用 / 重新启用 / 归档 / 从可恢复归档恢复 | node_gen + 1 | 该 Node 全部 Endpoint 的旧任务 |
| Endpoint 禁用 / 重新启用 / 可恢复归档的归档与恢复 | 每次已提交状态变化 endpoint_gen + 1 | 该 Endpoint 的旧任务 |
| Endpoint 退役 | 旧 Endpoint 的 endpoint_gen + 1 | 旧 Endpoint 全部旧任务 |
| Endpoint 地址变化 | 旧 Endpoint 退役；新建 Endpoint ID，初始 endpoint_gen=1 | 旧 Endpoint 全部旧任务 |
| Node/Endpoint 执行相关配置变化 | 对应实体 generation + 1 | 对应实体任务 |

补充约束：
- Endpoint 退役是终态，不得按 DEC-009 退役的原地恢复为活动；重新加入须新建 Endpoint ID。
- 地址变更禁止原地改旧 Endpoint 的 BaseURL，必须退役旧 Endpoint 再新建。
- 凡 Runner 使用且属于 Node/Endpoint 的执行相关字段变化，须由所属实体 generation 保护；仅展示类元数据（如名称）不增 gen。
- 一个管理事务内同一实体多个需失效字段只增一次 gen；事务回滚则 gen 变化一并回滚。
- Node 物理删除后旧任务因 Node 不存在而拒绝；新建 Node 必须新身份；已提交 Node/Endpoint 身份 ID 永不复用。

**不得增加 node_gen/endpoint_gen 的变化**（各由自身状态/版本守卫负责）：Probe 结果、健康状态、连续成功/失败次数、代理速度与吞吐样本、Recovery 状态变化、Credential 轮换、Realm Policy 修改、Endpoint×Host 关系创建/删除/重建。关系变更必须用 G 已裁决的 relation_instance_id，不得用 Node/Endpoint gen 代替。

## A3. 缺失 generation、初始化与 gen=0
- 有效 generation 必须为正整数；gen=0 不是有效运行状态。
- 新建 Node：node_gen=1；新建 Endpoint：endpoint_gen=1。
- 有效运行记录：generation 必须存在且 > 0。
- 缺列、缺值、NULL、零值、负值、无法解析：fail closed。
- 运行时禁止 `COALESCE(gen, 0)`、禁止缺失值默认 0、禁止 `HasGeneration=false` 跳过守卫。
- 禁止普通读取/任务启动/Commit/Retry 路径静默修复 generation。
- 达到存储整数上限后拒绝递增，禁止回绕/截断/复用旧值。
- 存量迁移：仅当旧记录到 Node/Endpoint 身份映射已证明无歧义，才在正式迁移事务初始化为 1（表示新版本基线，非历史变化次数）；映射歧义或无法证明则迁移失败关闭；旧任务票据缺新 gen 一律不得 Commit/Retry。
- 迁移必须遵守任务书 §9.3.1 单轨/单库/单事务/原地重建；禁止多事务回填、staging、兼容中间态。具体 DB 约束归 DEC-003。

## A4. Ticket 字段与验证顺序
Ticket 必须包含的身份快照（语义契约，不强制 Go 字段名）：node_id、endpoint_id、node_gen、endpoint_gen、完整 BaseURL 快照、规范化 Origin、规范化 Registry Host/scope、relation_gen（值取 relation_instance_id）、credential_gen+digest、Realm Policy 快照（区分存在与明确 Absent）、Runner epoch/fencing token（DEC-005）、attempt（DEC-005）。
- relation_gen 与 relation_instance_id 是同一关系身份的票据表达，不得生成两个独立计数器。

Commit/Retry 共同验证规则（冻结）：
1. 先验证 Ticket 结构完整（Node/Endpoint ID、正 gen、BaseURL、规范化 Host、关系身份、凭证摘要、Policy presence 状态不缺失）。
2. 进入实际写入所用的 BEGIN IMMEDIATE 事务。
3. 验证 Node 当前存在且可执行，node_gen 与 Ticket 精确相等。
4. 验证 Endpoint 当前存在且可执行，endpoint_gen 与 Ticket 精确相等；完整 BaseURL 与 Origin 快照匹配。
5. 验证 (endpoint_id, normalized_host) 当前活动关系存在，relation_instance_id 与 Ticket 精确相等。
6. 验证 Credential generation+digest；Realm Policy 快照，Absent 作为明确状态比较，不得由 HasPolicyGen=false 绕过。
7. 验证 Runner epoch/fencing/attempt（规则由 DEC-005 冻结）。
8. 全部守卫通过后才能写 Recovery 或其他任务结果。
- 所有守卫在同一写事务内完成；Retry 用与 Commit 相同的完整守卫，不得少任何一项。
- 任一项失败：不得改动 Recovery 的状态、代次、退避时间、失败计数或错误记录。

Recovery 旧状态隔离：
- UPSERT 冲突键仍为 `(endpoint_id, family, scope)`（G 已裁决），relation_instance_id 不加入该键。
- 旧 Recovery 必须能与创建它的关系实例对应；关系删后重建时，旧 Recovery 不得作为新关系当前状态；被保留旧记录须能经关系实例身份识别并排除在活动读取/调度/到期/重试统计外；新关系不得继承旧关系退避、失败次数、恢复状态。
- 不改 Recovery 主键；物理字段/外键/清理方式归 DEC-003。与 G-DESIGN-RECORD §3/§6/§7 一致。

## A5. 不新增独立 Runner fencing（交 DEC-005）
- 两类守卫必须同时存在、不互相替代：
  - node_gen/endpoint_gen/relation_instance_id：保护实体与关系生命周期，阻止实体改变或关系删建后旧任务写入。
  - Runner epoch/fencing token/attempt：保护执行者所有权，阻止进程重启、执行权转移、多实例竞争后旧执行者写入。
- DEC-004 只冻结接口要求：所有任务写入必须消费 DEC-005 提供的有效执行所有权守卫；不自定义第二套 epoch；不提前选择单活/多活/主备模型。遵守 G-DESIGN-RECORD §12.1。
- 特别禁止"每个进程启动时递增同一全局 epoch"作为多实例方案（会误废止其他合法实例任务）。

## A6. 下游依赖边界（强制约束，不代替裁决）
| 下游 | 必须满足的接口约束 | 不属于 DEC-004 的裁决 |
|---|---|---|
| DEC-003 | 为 Node/Endpoint 提供各自持久化 generation 实体载体；支持原子递增与事务内精确比较；关系与 Recovery 能识别关系实例身份 | 具体 DDL、外键、CASCADE、清理、数据映射、迁移结构 |
| DEC-005 | Ticket 同时携带 Node/Endpoint gen、关系实例身份、执行所有权身份；Commit/Retry 用完整守卫 | Runner epoch、实例所有权、租约、attempt 生命周期、取消与进程重启 |
| DEC-010 | Node 健康是 Endpoint 健康的聚合投影；健康观测不增 Node/Endpoint gen；一个 Node 仍最多一票 | 聚合算法、健康状态归属、状态权重、调度策略 |

既有 DEC 约束继续有效：DEC-001（Node/Endpoint 身份分离）、DEC-009（改址旧退役+新 ID）、DEC-008（AUTOINCREMENT 序列恢复等式；凡 Node/Endpoint/关系身份用 AUTOINCREMENT 须纳入覆盖与逐表验证，迁移重建不降低已提交高水位）。

## A7. 最终状态与边界
- DEC-004 六项设计闭合：PASS（设计语义批准，非实现授权）。
- Node/Endpoint 双层 generation 语义：已冻结。Ticket 与关系实例双守卫：已冻结。
- Runner fencing：留 DEC-005；物理 Schema 与迁移：留 DEC-003；Node 健康聚合：留 DEC-010。
- DEC-005 启动：尚未授权。生产代码/测试/Schema/DB：继续冻结。G1/G2：状态不变，未获新授权。
- 记录动作：仅追加本附录并更新 SHA256SUMS 当前哈希；A/B/C 原始报告、SUMMARY、RECHECK 原文未重写；未提交、未推送；未改 decision-register 或其他治理状态文件；未进入 DEC-005。
- 证据边界：用户 PASS 是对六项设计裁决及约束一致性的判断，基于可读取的冻结任务书与 G 设计记录及 RECHECK 结论；七份本地未提交文件未提供远端 blob 供用户逐字复核，不表述为用户亲逐字复核。

---

# 附录 B：补充裁决与代码事实边界（追加式，2026-11-30）

> 本附录记录用户对冻结代码与任务书重新核对后的补充裁决。**覆盖关系**：本附录覆盖附录 A §A2 中"仅展示类元数据（如名称）不增 gen"的宽泛表述——Node 名称属于影响失效的身份字段，必须增 node_gen。其余核心决定（C1+C2 双载体、缺 gen fail-closed、关系实例 ID 独立、fencing 留 DEC-005、身份隔离）保留不变。本附录仍是设计语义记录，不是实现授权。

## B1. 主控抽查确认的代码事实（冻结基线 7a3985ca）
1. **sourceSlot.gen 非持久化 node_gen**：`internal/runner/coord.go:19-27` 的 `gen uint64`（注释"运行代次：管理变更成功提交后 +1"）仅存进程内存，管理事务提交后由 `invalidateLocked()` 递增，进程重启丢失；`attempt` 为任务实例身份，与 gen 正交。不得将现有 slot generation 视作未来 Node generation，也不得只依赖 Engine 内存锁保护持久化状态。
2. **Host 管理 API 直写 Store、绕过协调器**：`internal/api/hosts.go:88/115/145` 分别直接调用 `s.st.AddSourceHost` / `RemoveSourceHost` / `SetSourceHostEnabled`，其后 `:96/123/153` 仅调 `s.eng.Changed()`（缓存失效通知，不增 sourceSlot.gen、不使 Round 失效）。Engine.AddSourceHost 协调包装未被该 API 路径调用。结论：未来必须由数据库持久化 generation 和事务内守卫覆盖所有写入入口，不得假定 Engine 协调器已覆盖全部管理操作。
3. **Round 成员按 Source ID 注册、重复注册覆盖**：`internal/runner/round_lifecycle.go:59` 执行 `rd.members[id] = roundMember{baseURL, gen}`，非重复拒绝机制；第二个 Endpoint 独立注册同一 Node 会覆盖先前的 baseURL/gen。任务书"一 Node 一 Round 成员"必须由注册与提交流程共同保证为结构约束。
4. **冻结 Schema 无 Node/Endpoint generation**：`internal/store/schema/canonical.sql:32-43` 的 `sources` 表 `id INTEGER PRIMARY KEY AUTOINCREMENT`、`node_gen` 命中 0；无持久化 `source_endpoints` 表；`internal/endpoint.Endpoint` 仅为 Scheme/Host/Port 值对象，不含持久化 ID、生命周期或 generation。
5. **commitWithToken 三写点分离**：`internal/runner/p0_1_pipeline.go:187-246` 中 AddCheck（独立 SQL）、TouchProbe（独立 SQL）、CommitHubProbe（自身单事务）分开执行，仅 CommitHubProbe 开 `BEGIN IMMEDIATE`；不得仅凭外围持 `sl.mu` 宣称数据库层全原子。

任务书核对：`§6.4`（L1292-1309）明确要求分析"修改 Node 名称/Host 集合/删除/禁用"是否使旧任务失效；`§6.6`（L1415-1429）R1-08/R2-09 明确拆分两条提交路径与各自守卫。以上均为冻结版本 1f72046f/blob 317d566b 原文。

## B2. Node 改名规则修正（覆盖 A2 宽泛表述）
Node 的 name 属于影响失效的身份字段，不再是"不影响身份的普通展示元数据"。冻结规则：

| 变化 | 处理 |
|---|---|
| Node 的 name 实际变化 | node_gen + 1 |
| Node Host 集合新增或删除 | node_gen + 1 |
| Node Host 启用/禁用，改变其有效 Host 集合 | node_gen + 1 |
| Node 禁用/重新启用 | node_gen + 1 |
| Node 归档/恢复 | node_gen + 1 |
| Node 物理删除 | 通过 Node 行不存在拒绝旧票据，不要求对即将删除的行保留递增结果 |
| 纯备注等不影响 Node 身份、调度、候选资格、Host 集合或执行输入的字段 | 不增加 |
| Host 凭证变化 | 只走 credential_gen |
| Realm Policy 变化 | 只走 policy_gen |
| Host 探测结果或能力结论重置 | 不冒用 node_gen |

**事务要求**：Host 集合相关的 generation 更新必须进入对应的 Store 写事务。特别是 B1-2 查到的 API 直写路径，不能只在事务提交后依赖内存 `sourceSlot.gen` 补救——持久化 generation 递增与守卫必须在同一写事务内完成。

## B3. Commit / Endpoint 诊断 / Retry 分路径定义
任务书 §6.6 拆分两条提交路径，A4 的"Commit 与 Retry 都做完整守卫"精确解释为：

**每一种持久化写入，都必须在自己的数据库写入线性化事务中，检查该写入所需的完整身份与版本守卫。** 不得把 Node 级 Round 结果、Endpoint 诊断、Host Recovery Retry 混成一个无区分的通用 Commit。

- **Node 级结果提交**：每 Round 每 Node 最多成功一次；线性化点为 `commitIfRoundValid` 内 `BEGIN IMMEDIATE` 事务中 `(roundID, nodeID, nodeGen, endpointID, endpointGen, attempt)` 校验。
- **Endpoint 诊断提交**：允许多个 Endpoint 各自记录诊断结果，但必须有独立的 Endpoint 生命周期与 attempt 守卫；不得覆盖 Node 级结果，不得把失败 Endpoint 写成健康；迟到结果不得重复投票或覆盖已提交诊断，除非通过独立 Endpoint 诊断守卫。
- **Host Recovery Retry**：在自身写事务中按 G/DEC-004 关系实例与执行所有权守卫校验，不得复用 Node 级 Round 提交守卫。

结合 B1-5：未来须按任务书两条提交路径重新明确 commitWithToken 每个写点（AddCheck / TouchProbe / CommitHubProbe）的归属与守卫，而非仅凭外围持锁宣称原子。

## B4. 其余不得混淆的边界
- `policy_gen=1` 是 Realm Policy 行创建初始值，删除再创建会重新从 1 开始，不能承担关系 ABA 防护。
- `credential_gen` 缺行按 0 是现有凭证路径独立语义，不得复制给 Node/Endpoint generation（后者 fail-closed，gen=0 无效）。
- `relation_instance_id` 仍是 Endpoint×Host 关系实例身份，既非 Endpoint generation 也非 Node generation。
- Endpoint 地址变化仍遵守 DEC-009：旧 Endpoint 退役、新 Endpoint ID，不得原地修改旧 Endpoint 模拟新身份。
- Node 删除依靠行不存在拒绝旧任务，新 Node 不复用旧 ID；AUTOINCREMENT 高水位仍受 DEC-008 约束。
- Endpoint 切换不得再次注册同一 Node 的 Round 成员（禁止增加 Round 分母）；只能更新该 Node 任务票据中的 Endpoint 身份。

## B5. 状态边界（本轮）
| 项目 | 状态 |
|---|---|
| DEC-004 双层 generation 核心模型 | 保留 |
| Node 改名规则 | 本轮明确修正（覆盖 A2 宽泛表述） |
| Host 管理写入路径 | 必须纳入持久化 generation 守卫与生命周期/事务边界证据 |
| Node / Endpoint / 关系身份隔离 | 保留 |
| DEC-005 | 未启动、未授权 |
| DEC-003 Schema | 未批准 |
| 生产代码 / 测试 / Schema / DB | 继续冻结 |
| G1 / G2 | 不变 |

本轮为追加式记录：未改 A/B/C 原始报告、SUMMARY、RECHECK 原文；未改 decision-register 或任何治理状态文件；未提交、未推送；未进入 DEC-005。在把本补充裁决追加到设计记录并完成哈希复核前，不把 DEC-004 记录称为与任务书完全一致的最终实现规格。
