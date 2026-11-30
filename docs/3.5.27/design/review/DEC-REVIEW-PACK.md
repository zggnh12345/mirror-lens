# DEC-001～011 逐项决策审阅包（只读审阅材料，不改 DEC 状态）

- 生成时间：2026-11-30（CST）
- 性质：**决策审阅材料**。供项目所有者逐项作出批准/拒绝/暂缓决定；本文件不推进任何 DEC 状态，不构成批准，不修改 `decision-register.md`。
- 权威依据：冻结任务书 `1f72046`/`317d566b`（根本）、代码基线 `7a3985ca`、`decision-register.md`（11 项全 OPEN）、`D1~D8`、`cross-module-contracts.md`、`acceptance/*`。
- 状态事实：DEC-001~011 全部 `OPEN`，未 REVIEWED、未 APPROVED；G1-5 因"所有决策 APPROVED"不满足而 BLOCKED。
- 代码依据口径：下列行号均已回到冻结代码 `7a3985ca` 直接复核（`git show <基线>:<path>`），不依赖报告转述。
- 推荐方案仅为 Hermes 的建议，**不代替用户决定**；每项最终结论以项目所有者明示为准。

---

## 0. 决策依赖图（先读，避免先批后被推翻）

```
DEC-001 (A/B 数据模型) ──┬─→ DEC-002 (sources.id 归属)
                         ├─→ DEC-003 (9 张 CASCADE 归属)
                         ├─→ DEC-004 (双层 gen)
                         ├─→ DEC-005 (投票/分母，Node 键 A/B 条件性)
                         ├─→ DEC-009 (Endpoint 身份) ──→ DEC-010 (健康聚合)
                         └─→ DEC-006/007 (安全/缓存条件式落点)

DEC-008 (R-09 序列) 独立，但属"单轨单事务"迁移不变量，与 DEC-003 迁移同批审。
DEC-011 (竞态测试防线) 依赖 DEC-004/005/009 的最终语义——它们定了才能写断言。
```

**审阅顺序约束**：DEC-001（A/B 选择）是多个决策的前置条件。若先批准 DEC-005/009 等"条件性"决策再回过头选 A/B，可能推翻其中 Node 键与身份落点。建议第一批内先定 DEC-001，再定依赖它的 DEC-002/003/008/009；第二批 DEC-004/005/010；第三批 DEC-006/007/011。

---

## 第一批：数据模型与迁移（DEC-001/002/003/008/009）

### DEC-001 — A/B 数据模型选择

- **当前状态**：OPEN
- **决策问题**：Node/Endpoint 映射采用 A（保留 `sources.id` 为 Node，新增 `source_endpoints` 子表）还是 B（新增 `logical_nodes`，旧 `sources.id` 转 Endpoint + `source_id_aliases` 别名表）？
- **推荐方案（≠决定）**：倾向 **A**——迁移面更小（不动 `sources.id` 主键语义），与现有 14 张 `source_id` 外键表的兼容成本最低；但这是成本取向，不是架构正确性结论，需你裁定。
- **备选方案**：
  - **B**：语义更干净（Node 与 Endpoint 身份彻底分离），但需新增 `logical_nodes` 并改写全部 `sources.id` 外键指向，迁移风险与回归面更大。
  - C1（JSON 多地址列）/ C2（无 Node 层）：已由 `architecture-review.md §4` 硬约束排除，不具备实际意义，仅列明以示已审。
- **代码依据（冻结基线）**：`internal/store/schema/canonical.sql:59` `UNIQUE(base_url)`；`sources` 表 26 列（其中 13 列网络/探测态）；`internal/endpoint.Endpoint` 值对象无 DB ID。
- **影响范围**：Schema（全表主键/外键）、迁移、API 身份语义、所有下游 DEC 的落点。
- **决策后果**：
  - 批准 A：锁定低迁移面路线，DEC-002/003/005/009 的 Node 键取 `sources.id`。
  - 批准 B：锁定语义清晰路线，须同步重排 DEC-002/003 的外键改写方案。
  - 暂缓：所有条件性决策（DEC-002/003/005/006/007/009）保持条件式，无法进入最终设计。
- **关联**：**前置决策**，决定 DEC-002/003/004/005/006/007/009 的具体落点。

### DEC-002 — `sources.id` 归属

- **当前状态**：OPEN
- **决策问题**：旧 `sources.id` 在投票/槽位/信任/健康四个角色中分别归 Node 还是 Endpoint？
- **推荐方案（≠决定）**：四角色逐项归属——投票=Node；槽位=Node 主槽+Endpoint 子槽；信任=`(node_id,host)`；健康=Endpoint+Node 投影；旧 ID 进只读 `source_id_aliases`。
- **备选方案**：
  - 单一 `source_id` 继续承担四角色：被 A-F07 否定（13 列网络态混在身份列，根因未除）。
  - 用 Endpoint ID 作投票键：破坏"一 Node 一票"，导致多 Endpoint 加权。
- **代码依据（冻结基线）**：`sources` 26 列（13 网络/探测态）；`internal/store/schema/canonical.sql:59` `UNIQUE(base_url)`；`internal/runner/round_lifecycle.go:59` `rd.members[id]` 以单 ID 为键。
- **影响范围**：身份模型、共识投票键、槽位、信任/Realm、健康归属。
- **决策后果**：
  - 批准：四角色绑定确定，DEC-005 的 Node 键、DEC-006 的信任粒度可定稿。
  - 拒绝/暂缓：A-F07 根因保留，DEC-005 投票键与 DEC-006 信任模型持续悬空。
- **关联**：**依赖 DEC-001**（A 下 Node=`sources.id`，B 下 Node=`node_id`）；被 DEC-005/006 依赖。

### DEC-003 — 9 张 CASCADE 表数据归属

- **当前状态**：OPEN
- **决策问题**：14 张 `source_id` 表（9 张 `ON DELETE CASCADE` + 5 张无 FK）在删旧行/换身份时数据归谁、如何避免级联误删？
- **推荐方案（≠决定）**：逐表动作矩阵——先改挂后删旧行；同 Node 多 Endpoint 的 Realm/能力/信任共用 `(node_id,host)` 一行；5 张无 FK 表保留原始主体且只增不改；Node×Host 三表共用一行。
- **备选方案**：
  - 全部改挂 Node ID：破坏审计表原始主体（`trusted_mapping_audit` 等）。
  - 只给 `checks` 加 `endpoint_id`：删旧行仍级联，未解决 A-F02。
  - 每 Endpoint 一行映射：G0 SQLite 实测有级联风险。
- **代码依据（冻结基线）**：`canonical.sql` 9 处 `ON DELETE CASCADE`（L65/78/98/175/194 等，实测计数=9，含 `source_realm_policy` L64/65、`checks` L175、`source_health` L258 区）；`store.go:1245` `sourceDeleteSQL`；`store.go:198` `_pragma=foreign_keys(1)`；`store.go:990/1083` archived 清理触发级联。
- **影响范围**：Schema、迁移事务、审计数据完整性、缓存/信任/健康归属。
- **决策后果**：
  - 批准：9+5 表逐表动作冻结，迁移可写确定性方案。
  - 拒绝/暂缓：A-F02 级联误删风险保留，迁移不变量无法证明。
- **关联**：**依赖 DEC-001/002**；与 DEC-008 同属迁移批次；DEC-009 删除/换端点会触发本表的级联边界。

### DEC-008 — AUTOINCREMENT 历史序列保留（R-09）与迁移不变量

- **当前状态**：OPEN
- **决策问题**：单轨单库单事务迁移中，如何让 AUTOINCREMENT 表在迁移后不重用已删最大 ID、且覆盖空表？
- **推荐方案（≠决定）**：精确等式 `seq_new = max(seq_old, max(id)_new)`，覆盖全部 AUTOINCREMENT 表含空表；`max(id)_new` 表非空取迁移后最大值、空表取 0；`seq_old` 有 sqlite_sequence 记录取 seq、无记录取 0；禁止 NULL 参与；单事务内逐表读回验证。（该公式已由授权 A 写入计划书 §5.3，NC-001 CLOSED）
- **备选方案**：沿用 `rebuildSequences` 的 `DELETE FROM sqlite_sequence` + `max(id)` 旧算法——被否决：会重用已删最大 ID、漏空表与无 sqlite_sequence 记录的表。
- **代码依据（冻结基线）**：`cmd/db-migrate/main.go:1470` `rebuildSequences`（现状 `DELETE FROM sqlite_sequence` 后按 max(id) 重建）；`:247` `EnsureFresh` 独立事务；`:546` `publishNoClobber`；`canonical.sql:117-125` `trusted_mapping_audit`（AUTOINCREMENT + source_id + 无 FK，不被 `sourceDeleteSQL` 删）。
- **影响范围**：迁移事务、身份单调性、审计表、所有 AUTOINCREMENT 表。
- **决策后果**：
  - 批准：迁移序列不变量冻结，G1-4 迁移失败矩阵可对账。
  - 拒绝/暂缓：R-09 保持 G0 时的设计缺口，迁移后存在 ID 重用风险。
- **关联**：相对独立；但与 DEC-003 同属"单轨单事务"迁移，建议同批审以免迁移方案反复。

### DEC-009 — Endpoint 生命周期与地址变更身份规则

- **当前状态**：OPEN
- **决策问题**：Endpoint 删除或地址变更时，身份是原地复用还是退役重建？
- **推荐方案（≠决定）**：走 tombstone + 全新身份——旧 Endpoint 退役、新 Endpoint 建立并分配新 Endpoint gen；旧 ID 进 `source_id_aliases`；不触发按 `source_id` 的 CASCADE 误删 Node/其它 Endpoint；生命周期态与健康态分离。
- **备选方案**：
  - 原地 `UPDATE base_url` 保留 checks/策略：A-F03 证明现有 `ChangeEndpoint` 是破坏性替换（删 realm policy、删 checks、重置 caps），会误删历史。
  - 物理删 Endpoint 行：health/PK 无 endpoint 维度，无法区分归属。
- **代码依据（冻结基线）**：`internal/store/host.go:201` `ChangeEndpoint`，`:235` `UPDATE sources SET base_url`，`:239/:251` `DELETE FROM source_realm_policy`/`DELETE FROM checks` + 重置 host caps。
- **影响范围**：身份稳定性、凭据/Realm/信任/缓存继承规则、生命周期状态机、DEC-010 健康归属。
- **决策后果**：
  - 批准：地址变更=新身份冻结，凭据/Realm/Caps/缓存不自动继承成为硬边界。
  - 拒绝/暂缓：A-F03 破坏性替换风险保留，DEC-010 健康归属无法定稿。
- **关联**：**依赖 DEC-001/002**（身份模型）；**被 DEC-010 依赖**；触发 DEC-003 的级联边界。

---

## 第二批：并发与状态管理（DEC-004/005/010）

### DEC-004 — Node / Endpoint generation

- **当前状态**：OPEN
- **决策问题**：Node gen 与 Endpoint gen 是共用单层还是各自独立单调？
- **推荐方案（≠决定）**：双层 gen 独立单调、不可互替；Node 事件只推 Node gen，Endpoint 事件只推 Endpoint gen；提交票据同时携带两层快照且含 Endpoint 选择身份（不能只用 baseURL）。
- **备选方案**：
  - 共用单 gen：B-04 证明只查一层会放行另一层迟到结果。
  - 由地址字符串派生 gen：`BaseURLSnapshot` 无法区分删后重加的同址 Endpoint。
- **代码依据（冻结基线）**：单层 source generation + policy generation；`internal/runner/coord.go:289` `epochSnapshot`（当前单层代次快照）；`coord.go:247` `commitIfRoundValid` 校验链 L253(gen/attempt)/L272(baseURL/gen 与票据一致)/L276(gen 相等)。
- **影响范围**：并发一致性、提交票据、缓存/凭据失效代次、DEC-005 提交位。
- **决策后果**：
  - 批准：双层代次冻结，提交票据可防迟到结果。
  - 拒绝/暂缓：B-04 缺口保留，DEC-005 一次性提交与 DEC-011 竞态断言缺乏代次基础。
- **关联**：**依赖 DEC-001/002**；**被 DEC-005/011 依赖**。

### DEC-005 — Round 一 Node 一票与分母口径

- **当前状态**：OPEN（含 4 个 G1-3 留决分歧）
- **决策问题**：Round 共识的分母如何冻结、一票如何定义、注册去重与一次性提交如何保证？
- **推荐方案（≠决定）**：分母取 `roundBegin` 冻结的按 Node 去重集合、缺席不缩小分母、票与分母同快照；一 Node 一票（Endpoint 结果先归并）；`roundRegister` 每 Node 每轮只注册一次先到先得；`CommitCount(Round,Node)<=1` 一次性提交位。
- **备选方案 / 留决分歧**（须你逐项拍板）：
  - B-02 注册去重：先到先得（推荐）vs 票据加 endpoint 维度（须解决先注册票据 baseURL 被后注册覆盖的误杀）。
  - B-01 缺席/失败/超时票语义：仅冻结"分母不缩小、一 Node 一票"，具体分类口径待定。
  - B-07 `AddSourceHost` 是否取 Round 屏障：维持 `withRound=false` 须证明 `policy_gen`+`BaseURLSnapshot` 对所有写路径等价覆盖，否则须取屏障。
  - 投票键 Node 归属 A=`sources.id`/B=`node_id`：依赖 DEC-001。
- **代码依据（冻结基线）**：`internal/runner/runner.go:610` `consensus`（分母 `len(items)`，空票只 continue）；`:385` `expected = consensus(votes,...)`；`round_lifecycle.go:45` `roundRegister`、`:59` `rd.members[id]` 覆盖写；`:18` `roundBegin(candidates)` 冻结候选；`coord.go:247` `commitIfRoundValid` 无 committed 一次性状态（双提交探针 `fn calls=2`）；`coord.go:289` `epochSnapshot` 预筛改变分母。
- **影响范围**：共识正确性、并发注册、提交唯一性、取消/释放回收（B-08）、竞态测试。
- **决策后果**：
  - 批准：共识口径冻结，A-F/G0 的 2/4 误通过风险关闭。
  - 拒绝/暂缓：B-01/02/03 设计缺口保留，DEC-011 竞态断言无法定稿。
- **关联**：**依赖 DEC-001/002/004**；**被 DEC-011 依赖**。

### DEC-010 — 双层健康聚合与反向写回禁止

- **当前状态**：OPEN（G1-3 留决分歧 B-05）
- **决策问题**：Node 层健康如何从 Endpoint 健康派生，是否允许 Node 聚合反向写回 Endpoint？
- **推荐方案（≠决定）**：保持中性三分支并列（Endpoint 聚合派生 / Node 独立持久化不回写 / 受控回写需收敛证明），**默认禁止 Node 聚合反向写回 Endpoint**；A 失败 B 成功不得简单判 Node 失败。
- **备选方案 / 留决分歧**（须你拍板）：
  - 分支一：Node 健康仅由 Endpoint 聚合派生（不独立持久化）。
  - 分支二：Node 独立持久化但不回写 Endpoint。
  - 分支三：受控反向写回，须给出收敛证明与条件。
  - 拒绝：直接复用 `source_health` 当 Endpoint 健康（B-05 跨 Endpoint 污染）；简单判 Node 失败（A 失败 B 成功无法表达）。
- **代码依据（冻结基线）**：`source_health` / `source_health_scope` / `source_health_archive` / `breaker_state` 均为 source 维度、无 endpoint 维度；`internal/store/schema/canonical.sql` 相关行。
- **影响范围**：健康状态模型、故障判定、反向写回安全、API/Web 观测。
- **决策后果**：
  - 批准（含分支选择）：健康归属冻结，观测与告警口径可定稿。
  - 拒绝/暂缓：B-05 反向写回风险保留，D5/D8 观测契约悬空。
- **关联**：**依赖 DEC-001/002/009**（身份与生命周期定后才能谈归属）。

---

## 第三批：安全、缓存与接口（DEC-006/007/011）

### DEC-006 — Endpoint 认证与凭据隔离

- **当前状态**：OPEN
- **决策问题**：Node/Endpoint 模型下，凭据与权限如何隔离，HTTP 显式授权如何防止 API 绕过？
- **推荐方案（≠决定）**：四项独立判定互不推导——凭据合并≠权限合并、逐 Host 独立审查冲突拒绝、不因同 Node 共享凭据、外部凭据文件不入 SQLite 事务；加逐 Endpoint 持久化授权位（API/Web 同路径）+ origin 写入守卫 + DDL CHECK + 合并冲突拒绝。
- **备选方案**：
  - 仅升级 Web confirm 文案、不加服务端授权位：API 直连仍可绕过，C-F04 不关闭。
  - 凭据移入 SQLite 随合并事务原子提交：外部文件无法被 SQLite 事务保证同步回滚。
  - 同 Node 的 HTTPS Endpoint 自动为 HTTP Endpoint 背书：违反 §0.5 不变量 7 与 C-F04。
- **代码依据（冻结基线）**：`store.go:34` `Source.Origin` 取值域注释；`:458-461` `AddSource` 仅判空、`:523` 落库；`:242-247` `scanSource` 读回无校验；`canonical.sql:37` 无 CHECK；`api.go:658-664` 固定写 manual；`index.html:1517` confirm（服务端无授权位）。
- **影响范围**：安全、凭据/Realm 隔离、合并边界、API/Web 契约、DDL CHECK。
- **决策后果**：
  - 批准：凭据隔离硬边界冻结，C-F01/C-F04 关闭。
  - 拒绝/暂缓：凭据越界与 API 绕过风险保留，DEC-011 安全断言无法定稿。
- **关联**：**依赖 DEC-001/002**；对外契约部分落 D8；与 DEC-009"凭据不自动继承"一致。

### DEC-007 — 跨 Endpoint 缓存续传

- **当前状态**：OPEN
- **决策问题**：跨 Endpoint 场景下缓存键、续传、可观测性如何冻结？
- **推荐方案（≠决定）**：缓存键不含 Node/Endpoint ID（由 RegistryIdentity/Manifest Key 决定）、`.part` 严格绑定当前 Endpoint、验证器严格复用、切换丢弃 `.part`、合成 digest 有意兼容、X-ML-Source 保持现状 + 最终 Endpoint 可判定观测（新字段须批准）。
- **备选方案**：
  - 把 Endpoint id 加入 Manifest 缓存键：相同内容误判为不同，违反既有口径。
  - 自动跨 Endpoint 拼接/续传：任务书禁止，且 `switchAcceptable` 只保证同 URL 换源。
  - 流式换源后直接改写 X-ML-Source 响应头：HTTP 头 `WriteHeader` 后不可变，且属 G1 待冻结项。
- **代码依据（冻结基线）**：`internal/gateway/stream.go:552` `h.Set("X-ML-Source",...)`、`:1183` `w.Header().Set("X-ML-Source",src)`；`:1165-1181` 合成 digest；`TestRegistryBlobRangeSynthesizesDigest` PASS（现状有意兼容）。
- **影响范围**：缓存身份、续传隔离、协议可观测性、API/Web 观测字段。
- **决策后果**：
  - 批准：缓存/续传/观测口径冻结，C-F02/F03 关闭。
  - 拒绝/暂缓：跨 Endpoint 缓存污染与观测缺口保留。
- **关联**：**依赖 DEC-001/002**；对外契约部分落 D8；观测字段新增需单独批准。

### DEC-011 — 竞态测试防线

- **当前状态**：OPEN
- **决策问题**：用哪些可执行的竞态/反例测试守住并发与身份不变量？
- **推荐方案（≠决定）**：以 D4 并发反例与 G1-4 验收矩阵为防线——覆盖 roundRegister 注册去重、一次性提交、consensus 分母快照、双层 gen 迟到结果、AddressChange 身份、健康反向写回等，每项映射到实际测试名并做反向注入验证断言有效。
- **备选方案**：仅靠单元覆盖不变量组合、不做端到端反例——不足：G0 证据已限定为"函数组合探针 + 静态调用点"，非端到端，防线需 explicit。
- **代码依据（冻结基线）**：`coord.go:67` `tryStartTicket`、`:247` `commitIfRoundValid`；`round_lifecycle.go:45/59` `roundRegister`；`runner.go:610` `consensus`；`turn_lifecycle`/取消释放路径（B-08）。
- **影响范围**：测试矩阵、并发/身份/健康不变量的回归防线。
- **决策后果**：
  - 批准：测试防线冻结为验收门禁。
  - 拒绝/暂缓：B-09 测试缺口保留，G1-4 反例规格无法转为验收门禁。
- **关联**：**依赖 DEC-004/005/009/010**——这些定了才能写出确定性断言，故排在第三批最后。

---

## 审阅操作提示

1. 每项由你明确回复"批准 / 拒绝 / 暂缓"；批准需指定方案版本（如"DEC-001 批准 A"）。沉默、未反对、阶段授权均不构成批准。
2. 依赖顺序建议：第一批先 DEC-001，再 002/003/008/009；第二批 004/005/010；第三批 006/007/011。
3. 暂缓某项时，依赖它的下游项应一并暂缓或保持条件式，避免先批后被推翻。
4. 本审阅包不改任何 DEC 状态、不修改 `decision-register.md`、不合并、不碰生产。全部决策完成后才按"更新登记表 → 检查设计一致性 → 必要修订与独立复核 → 重跑 G1-5 门禁"顺序解除 BLOCKED；DEC 全批准 ≠ G1 PASS。
