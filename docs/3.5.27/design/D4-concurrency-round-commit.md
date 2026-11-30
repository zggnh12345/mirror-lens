# D4 — 并发、Round 与提交权设计（G1-2 · Agent B · PROPOSED）

- 文档性质：**专项设计 PROPOSED 层产物**。本文件提出规则与反例，不裁定任何 OPEN 决策，不批准任何 DEC。
- 冻结基线：任务书 commit `1f72046f…` / blob `317d566b…` / 代码基线 `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`（本 worktree HEAD 以该基线为祖先，未改生产代码/Schema/数据库/G0 证据/冻结任务书）。
- 上游输入：`docs/evidence/3.5.27/g0/`（VERIFY-MATRIX.md、b.md、OPEN-ITEMS.md）、`G1-EXECUTION-PLAN.md` §2/§3/§4/§8/§9、`review/architecture-review.md`、`terminology.md`、`decision-register.md`。
- 方案边界：A（Node=`sources`，提交/投票键可能用 `sources.id`）与 B（Node=`logical_nodes`，投票键用 `node_id`）双轨并列；凡依赖 DEC-002/004/005/010 者条件化表述，不预选。

---

## 1. 设计目标

**解决**：在引入 Endpoint 维度后，保证"一 Node 一票、每 Round 每 Node 至多一次提交、Node 参与集合冻结、代次双层校验、三层并发配额"五项运行时一致性；把 G0 已核实的 B-01/B-02/B-03/B-04/B-06/B-07/B-08 设计缺口转化为可验证的规则与反例。

**不解决**：
- 不冻结 A/B 数据模型与 `sources.id` 归属（DEC-001/002）。
- 不冻结共识函数内部的取值语义与 Node 健康聚合口径（D5/DEC-005/010）；本文件只定义"进入共识的票集合如何按 Node 去重、分母来自哪个冻结集合"。
- 不写迁移 SQL（D2）、不写状态机细节（D3）、不写健康聚合（D5）。

---

## 2. G0 现状事实

| 编号 | 现状事实 | 证据来源与代码锚点 |
| --- | --- | --- |
| G0-B-03 | `commitIfRoundValid` 四步校验（①gen+attempt ②rd.id/valid ③成员票据 baseURL/gen ④m.gen==sl.gen）中**无"该 (Round,Node) 是否已提交"检查**；同一票据双次提交 `fn calls=2` | VERIFY-MATRIX B-03（成立）；b.md §B-03；`coord.go:247-284`；round 结构无 committed/voted 集合（`coord.go:147-155`） |
| G0-B-02 | `roundRegister` 以 `sourceID` 为 key 无条件写 `rd.members[id]=...`，后者覆盖前者；先注册票据的 baseURL 与最终成员不符（第③步会误杀） | VERIFY-MATRIX B-02（成立）；b.md §B-02；`round_lifecycle.go:45-66`（:59）；`p0_1_pipeline.go:100-103` |
| G0-B-01 | `consensus` 分母 `len(items)`；调用方用 `epochSnapshot` 预筛使分母缩小；`rd.candidates` 生产零读取 | VERIFY-MATRIX B-01（部分成立，证据强度限定：函数组合探针+静态调用点）；b.md §B-01；`runner.go:610-634,375-385`；`round_lifecycle.go:18-38` |
| G0-B-04 | 单层 `source gen + attempt + host policy_gen`，无 Endpoint ID/gen；`roundMember{baseURL,gen}` 无 Endpoint 选择身份 | VERIFY-MATRIX B-04（成立）；b.md §B-04；`coord.go:19-27,135-139`；`internal/endpoint/endpoint.go:45-51` |
| G0-B-06 | 只有 Run fanout sem（默认 8）与 HostProbe sem（默认 2）两套预算；`launchProbe`/`dispatchRerun` 不经 sem；无 Node/Endpoint 层配额 | VERIFY-MATRIX B-06（成立）；b.md §B-06；`runner.go:34,49-51,351,358-365`；`hostprobe.go:47,128-129,210-224`；`p0_1_engine.go:123-175` |
| G0-B-07 | `AddSourceHost` 唯一 `withRound=false`，提交后 `invalidateLocked` 但不取 barrier、不置 `rd.valid=false` | VERIFY-MATRIX B-07（部分成立）；b.md §B-07；`manage.go:36-39,44-87,194-204`；`hostcaps.go:395-460` |
| G0-B-08 | `invalidateLocked` 即时 `inflight=false` 并清 rerun；`launchProbe`/`dispatchRerun` 用生命周期租约 `activeRuns`，不是配额 | VERIFY-MATRIX B-08（部分成立）；b.md §B-08；`coord.go:109-118`；`p0_1_engine.go:86-109,123-175` |
| G0-B-09 | 无同 id 重注册、无同票据双提交、无调用方分母冻结断言 | VERIFY-MATRIX B-09（成立）；b.md §B-09 |
| 既定事实 | `tryStartTicket` 在 `inflight` 时只合并 rerun 返回 `false`，同一 Node 同时只一个探测任务 | `coord.go:67-82`（不可推翻） |
| 既定事实 | `checks` 无 endpoint 维度；健康/scope/archive/breaker PK 不含 `endpoint_id` | `canonical.sql:173,258-287,381-389`；b.md §B-05 |

---

## 3. 目标模型

目标模型为**冻结 Round + 一次性提交位 + 双层代次票据 + 三层配额**：

- **Round**：`roundBegin(参与集合)` → `roundRegister` → `roundSeal` → `consensus` → `roundEnd`。参与集合（分母来源）在 `roundBegin` 冻结；`members` 按 Node 维度去重，一个 Node 在 Round 内最多一个成员。
- **票据**：探测任务携带 Node gen、Endpoint gen、attempt、baseURL/Endpoint 选择身份、Round ID 与成员票据；提交守卫在 `sl.mu + barrier.RLock` 内校验全部维度。
- **一次性提交位**：Round 内维护 `CommitCount(Round,Node)`，提交成功后置 1；第二次持同一票据（或同 Node 另一票据）调用时，即使通过 gen/attempt/Round/成员校验，也因 `CommitCount` 已达 1 被拒。
- **配额**：`N_global`（全局在途上限）、`K_node`（每 Node 候选并发上限，G0 倾向 2，实际值待 DEC-005 冻结）、`Q_endpoint`（单 Endpoint 上限 1）。取消不等于释放：旧 goroutine 未退出时仍占配额，直至其生命周期租约释放。
- **A/B 条件化**：
  - **若 DEC-002 将 `sources.id` 定为 Node ID（A）**：members 键、投票键、`CommitCount` 的 Node 键沿用 `sources.id`；Endpoint 结果在 append 进票集合前必须按该 Node 键归并。
  - **若 DEC-002 将 `sources.id` 定为 Endpoint ID（B）**：Node 键用 `logical_nodes.node_id`；members 注册键、投票键、`CommitCount` 键统一用 `node_id`，禁止用 Endpoint id 提交或投票。

---

## 4. 规则定义

| 规则 ID | 规则 | 依赖决策 |
| --- | --- | --- |
| CC-001 | 同一 Node 同时仅一个探测任务：`tryStartTicket` 在 `inflight` 时只合并 rerun 并返回 `false`；NodeSlot→EndpointSlots 从属，EndpointSlot 不得自行准入第二个任务 | 既定事实，不推翻 |
| CC-002 | `roundRegister` 以 **Node 维度键**为 map key；同一 Node 在一个 Round 内第二次注册必须返回 `false`（先到先得），不得覆盖先注册成员的 baseURL/gen | DEC-005；裁定一：见 §11 |
| CC-003 | 参与集合在 `roundBegin` 冻结为按 Node 去重的集合；共识分母来自该冻结集合，不因调用方预筛或 Endpoint 结果 append 而漂移 | DEC-005 |
| CC-004 | `CommitCount(Round,Node)<=1` 为一次性提交权硬约束；提交成功后置位，第二次提交（即使票据合法）必须被拒且不执行 `fn` | DEC-005 |
| CC-005 | 提交守卫校验顺序：① Node gen + attempt ② Round ID + valid ③ 成员票据（Node 键、Endpoint 选择身份/baseURL、Endpoint gen）④ 冻结成员 gen == 当前 Node gen ⑤ `CommitCount` 未达上限；全部通过才在 `sl.mu + barrier.RLock` 内执行写入至 COMMIT | DEC-004/005 |
| CC-006 | Node gen 与 Endpoint gen 双层校验不可互替：节点级事件只推 Node gen，Endpoint 级事件只推 Endpoint gen；只用其中一层校验的票据不得提交 | DEC-004；B-04 |
| CC-007 | 票据必须含 Endpoint 选择身份（不能只靠 baseURL 字符串）：同 Origin 删后重加的新 Endpoint 必须被视为不同身份，旧票据失效 | DEC-004/009 |
| CC-008 | 一 Node 一票：多个 Endpoint 的结果在进入 `consensus(votes, digest)` 前必须按 Node 键归并为**一票**（或等价地，按 Node 去重后再 append）；禁止每个 Endpoint 各 append 一票 | DEC-005；B-01 |
| CC-009 | Endpoint 修改期间旧任务返回的票据（Node gen/Endpoint gen/attempt/选择身份任一不符）必须被所有写入口拒绝，且不消费 rerun | DEC-004/005 |
| CC-010 | 三层配额独立计数：`N_global`、`K_node`、`Q_endpoint`；取消只取消网络，不立即释放配额；旧 goroutine 退出前仍计入配额 | DEC-005/DEC-011；B-06/B-08 |
| CC-011 | `launchProbe`/`dispatchRerun` 起的 goroutine 必须纳入统一配额记账，不得绕过 sem；生命周期租约 `activeRuns` 仅用于 Close 收敛，不能替代配额 | DEC-005；B-06 |
| CC-012 | 失效方与提交方必须共享线性化点：`AddSourceHost` 当前 `withRound=false`；若 DEC-005 维持 C8，则必须证明 `policy_gen`+`BaseURLSnapshot` 对所有写入路径等价覆盖 Round 屏障，否则该路径须取 Round 屏障 | DEC-005；B-07（条件性） |
| CC-013 | Round 成员注册必须在 `barrier` 写锁内完成；seal 后 members 只读；`roundEnd` 置 `valid=false` 防迟到提交 | 既有语义继承 |
| CC-014 | 取消/崩溃后：票据失效、rerun 清除、超时收尾；配额在 goroutine 真正退出时释放（`defer` 记账），不是取消时立即释放 | DEC-005/DEC-011；B-08 |

---

## 5. 状态转换

每行按"前态 → 事件 → 后态 → 数据变化 → 代次变化 → 任务失效 → 通知"给出。

| 规则 | 前态 | 事件 | 后态 | 数据变化 | 代次变化 | 任务失效 | 通知 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| CC-001 | NodeSlot `inflight=false` | `tryStartTicket(tier)` | `inflight=true`，attempt++ | 无 DB 写入 | Node gen 不变，attempt++ | 无 | 无 |
| CC-001 | NodeSlot `inflight=true` | 第二次 `tryStartTicket` | 仍 `inflight=true` | 仅 `rerun=true, rerunTier=max` | 不变 | 不创建第二个任务 | 无 |
| CC-002 | Round 未 seal，Node 未注册 | `roundRegister(Node K)` | `members[K]` 写入 | `members[K]={Endpoint选择身份, Endpoint gen, Node gen}` | 不变 | 无 | 无 |
| CC-002 | Round 未 seal，Node 已注册 | 同 Node 第二次 `roundRegister` | 拒绝，返回 `false` | `members[K]` 不变（先到先得） | 不变 | 第二个 Endpoint 的任务不绑定 Round | 无 |
| CC-004/005 | 票据合法，`CommitCount=0` | `commitIfRoundValid` 成功 | `CommitCount(Round,Node)=1` | 执行 `fn` 写入至 COMMIT | 不变 | 后续同 Node 票据失效 | 通知提交成功 |
| CC-004 | 票据合法，`CommitCount=1` | 再次 `commitIfRoundValid` | 拒绝，`fn` 不执行 | 无写入 | 不变 | — | 无 |
| CC-006/009 | Endpoint gen 变化 | 旧任务返回 | 写入口拒绝 | 无写入 | Endpoint gen 已在管理侧递增 | 旧票据失效 | 无 |
| CC-010 | goroutine 启动 | 取配额 | 计数 +1 | 无 | 无 | — | 无 |
| CC-014 | goroutine 退出（含超时） | `defer` 释放配额 | 计数 -1 | 无 | 无 | — | 无 |
| CC-013 | fanout 完成 | `roundSeal` | `sealed=true` | members 只读 | 无 | — | 无 |
| CC-013 | phase2 结束 | `roundEnd` | `valid=false`，清 activeRound | 无 | 无 | 迟到提交被拒 | 无 |

---

## 6. 事务边界

1. **提交原子性**：`fn`（AddCheck/TouchProbe/CommitHubProbe 至 COMMIT）必须在同一 `sl.mu + barrier.RLock` 临界区内完成；`CommitCount` 置位与 `fn` 的 DB 写入必须在同一逻辑临界区——若 `fn` 失败，不得置位（允许重试）；若 `fn` 成功而置位失败（内存异常），以"宁可多拒不可多写"为原则，禁止第二次写入。
2. **注册原子性**：`roundRegister` 在 `roundGate → barrier.Lock` 内完成"查重 + 写入 + 票据回写"；禁止先查后写分离。
3. **失效原子性**：管理变更 COMMIT 成功后在同一 `sl.mu` 内推进 gen 并置 `rd.valid=false`（若DEC-005 决定取 Round 屏障）；禁止提交与失效之间留窗口。
4. **禁止在事务外**：投票归并后的共识结果写回、状态通知、配额释放记账（须随 goroutine 生命周期）。
5. **不变量**：任何路径不得出现"同 Round 同 Node 两次成功提交"或"分母 ≠ 冻结参与集合"。

---

## 7. 并发语义

- **同 Node 双 Endpoint 同时提交**：两者各自 `tryStartTicket` 竞争，先到者占位、后者只置 rerun；即使都拿到票据，`roundRegister` 先到先得（CC-002）使后者不绑定；`CommitCount`（CC-004）保证至多一次写入。
- **同票据重复提交**：第二次调用在 CC-005 第⑤步被 `CommitCount` 拒绝，`fn` 不执行。
- **Node 参与集合中途变化**：分母取 `roundBegin` 冻结集合（CC-003）；失效 Node 的票按"缺席"处理（不缩小分母），具体缺席语义由 DEC-005 冻结；调用方不得用 `epochSnapshot` 预筛后重算分母。
- **Endpoint 修改期间旧任务返回**：票据带 Endpoint gen + 选择身份 + attempt（CC-006/007/009），任一不符即整票拒绝。
- **失效方 vs 提交方**：以 `sl.mu` 为线性化点；`AddSourceHost` 的例外按 CC-012 条件化处理。

---

## 8. 失败处理

- **提交 `fn` 失败**：不置 `CommitCount`，票据仍有效，允许重试或下一轮重探；必须保证无部分写入（依赖 D2 单事务）。
- **Round 失效（`rd.valid=false`）**：所有未提交票据被拒；靠下一轮 `Run` 重新发现。
- **goroutine panic**：`settler.once` 保证收尾恰好一次；`defer` 释放配额；不误派发 rerun（继承 B-08 已验证语义）。
- **管理事务回滚**：gen 不推进，票据仍有效；不置 Round 失效。
- **崩溃恢复**：内存 `CommitCount` / `members` 丢失，重启后 Round 不存在，旧票据全部失效；持久化层不得依赖内存提交位作为唯一真相（与 D3 SM-013 一致）。

---

## 9. 兼容策略

- **A 分支**：若 DEC-002 定 `sources.id` 为 Node ID，则 `members` 键、投票键、`CommitCount` 键沿用 `sources.id`；多个 Endpoint 的结果必须在该键下归并为一票。"投票键可能用 sources.id"是条件性结论，不是预选。
- **B 分支**：若 DEC-002 定 `sources.id` 为 Endpoint ID，则统一使用 `logical_nodes.node_id` 作为上述三类键；旧 `sources.id` 只在 Endpoint 层使用，禁止用于投票。
- **旧票据格式**：3.5.26 票据无 Endpoint 维度；迁移后旧票据因缺少 Endpoint gen/选择身份而全部失效，靠下一轮重探重建——禁止"兼容旧票据"放行无双层校验的写入。
- **旧缓存/测试注入缝**：`e.test`/`probeFn`（`runner.go:96-100`）仍是测试注入点，生产必须为 nil；本文件不新增绕过配额的入口。

---

## 10. 测试规格

场景 ID `CX-D4-01..04` 见附录 A；G1-4 须映射到 `acceptance/concurrency-counterexamples.md` 与 `acceptance/acceptance-matrix.md` 的具体条目。必测断言：

1. 同 id 二次 `roundRegister` 返回 `false` 且 `members` 仍为先到者（B-02 缺口）。
2. 同票据二次 `commitIfRoundValid` 第二次 `committed=false` 且 `fn calls=1`（B-03 缺口）。
3. 冻结分母断言：调用方预筛后送入 consensus 的集合分母等于 `roundBegin` 冻结集合大小（B-01 缺口，须端到端断言而非仅函数内单测）。
4. 同 Node 多 Endpoint 结果不放大分母/权重（B-01 关联）。
5. `K_node`/`N_global`/`Q_endpoint` 三层的并发上限与取消不释放、退出释放（B-06/B-08）。
6. 双层 gen 同时校验的守卫（B-04）。
7. `go test -race` 全量通过，但不得把"全绿"当作缺失断言场景的通过证据（B-09）。

---

## 11. 决策记录

| 决策 ID | 本文件 PROPOSED 要点 | 拒绝的其它方案与理由 | 状态 |
| --- | --- | --- | --- |
| DEC-005（B-02） | **裁定一：每 Node 每轮只注册一次、先到先得**——同一 Node 第二次 `roundRegister` 返回 `false`；"票据加 endpoint 维度"方案保留作备选但需解决"先注册票据 baseURL 被后注册覆盖"的误杀（B-02）。A 下 Node 键可能用 `sources.id`，B 下用 `node_id`，均条件性 | 拒绝"无条件覆盖写"：B-02 证实会误杀先注册票据且结合 B-03 可双提交 | PROPOSED（未批准） |
| DEC-005（B-03） | `CommitCount(Round,Node)<=1` 一次性提交位；与 `fn` 写入同临界区 | 拒绝"仅靠 `sl.mu` 串行化"：G0 证实 `sl.mu` 不阻止串行重复提交 | PROPOSED（未批准） |
| DEC-005（B-01） | 分母取 `roundBegin` 冻结的按 Node 去重集合；缺席不缩小分母；Endpoint 结果按 Node 归并为一票 | 拒绝"沿用调用方 `epochSnapshot` 预筛后 `len(votes)`"：B-01 证实分母漂移；拒绝"直接接 `rd.candidates` 但不与票集合同快照"：B-01 补充风险 5 会换入口复现 | PROPOSED（未批准） |
| DEC-004（B-04） | 双层 gen 独立、票据双层校验、Endpoint 选择身份不可只用 baseURL | 拒绝"共用单 gen"：B-04 证实会放行另一层迟到结果 | PROPOSED（未批准） |
| DEC-005（B-06/B-08） | 三层配额，取消不释放、退出释放；`launchProbe`/`dispatchRerun` 纳入统一记账 | 拒绝"用 `activeRuns` 当配额"：B-06 证实它只用于 Close 收敛 | PROPOSED（未批准） |
| DEC-005（B-07） | `AddSourceHost` 的 Round 屏障例外由 DEC-005 联合评审；本文件保持两种分支 | 拒绝"无条件认为 policy_gen 等价覆盖"：B-07 限定影响范围仅为已测路径 | PROPOSED（未批准） |

---

## 12. 交叉约束

- **D3（SM-xxx）**：CC-001/CC-014 继承 SM-004 单 Node 单任务与 SM-011 取消语义；CC-006/007/009 与 SM-003/SM-006/SM-010 双层失效一致。
- **D5（CO-xxx）**：CC-003/CC-008 提供"分母=冻结参与集合、按 Node 去重"的输入给 CO-001..；Node 聚合状态取值属 DEC-010，本文件不预设。
- **D1/D2**：Node 键（`sources.id` 或 `node_id`）的最终归属必须与 D1 字段归属表、D2 迁移一致（DEC-002/003/008）。
- **D6/D7**：Endpoint 选择身份用于区分删后重加的 Endpoint，凭据与 `.part` 隔离由 D6/D7 实现。
- **acceptance/DEC-011**：本文件所有 `CX-D4-xx` 须由竞态测试防线覆盖；`go test -race` 与 overlay 探针为函数级证据，端到端断言不可省略。
- **规则编号**：`CC-xxx` 全局唯一；不与 `SC-`/`CO-`/`AC-` 混用。

---

## 附录 A：计划书 §8 反例场景规格（D4）

### CX-D4-01 两个 Endpoint 同时提交

- **初始数据**：Node N1 下 E1、E2 均 `active`；Round R 未 seal，N1 尚未注册；两 Endpoint 各有独立 gen（g1、g2）与票据。
- **操作顺序**：① 两个 Endpoint 的探测任务并发调用 `tryStartTicket`；② 各自调用 `roundRegister`；③ 各自尝试 `commitIfRoundValid`。
- **预期结果**：仅一个任务 `started=true`（CC-001）；仅一个 `roundRegister` 成功（CC-002，先到先得）；仅一次提交成功，`CommitCount(R,Node)=1`。
- **必须保持的不变量**：CC-001/002/004；不重复投票、不覆盖成员快照。
- **测试方法**：两个 goroutine 同时发起，用 barrier/channel 对齐起跑；`go test -race`；断言 `members` 中只有一个键、`fn calls=1`。
- **验收条件**：若出现两个 `started=true`、或两个注册成功、或 `fn calls>1`，判失败。

### CX-D4-02 同一票据重复提交

- **初始数据**：Node N1 的合法票据 tk，Round R 有效，`CommitCount(R,N1)=0`。
- **操作顺序**：① 用 tk 调用 `commitIfRoundValid` 一次；② 再次用同一 tk 调用；③ 检查 `fn` 执行次数与写入行数。
- **预期结果**：第一次 `committed=true`，第二次 `committed=false` 且 `fn` 不执行；`fn calls=1`。
- **必须保持的不变量**：CC-004 `CommitCount<=1`；票据合法也不得突破一次性提交权。
- **测试方法**：直接对生产函数连续两次调用（G0 overlay 探针 `TestG0ForensicDoubleCommit` 已证实现状 `fn calls=2`，本设计为修复目标）；断言第二次无写入。
- **验收条件**：第二次 `committed=false` 且写入计数为 0；若 `fn calls=2` 判失败。

### CX-D4-03 Node 参与集合中途变化

- **初始数据**：Round R 冻结候选集合 `{N1,N2,N3,N4}`（分母 4）；探测期间 N2、N3 被管理操作失效。
- **操作顺序**：① `roundBegin({N1..N4})`；② 失效 N2/N3；③ N1、N4 返回有效票；④ 调用 `consensus` 前按 CC-003 取冻结集合，按 CC-008 按 Node 去重归并。
- **预期结果**：分母仍为 4（而非 2）；2 票不构成严格多数，共识返回空；不因预筛或 append 缩小分母。
- **必须保持的不变量**：CC-003 分母冻结、CC-008 一 Node 一票；"分子与分母基于同一份冻结参与集合"。
- **测试方法**：端到端断言送入 consensus 的集合分母等于冻结集合大小；用 G0 探针的同型构造（`consensus([A,A])` 会因分母 2 误通过，而冻结分母 4 应拒绝）；禁止仅用 `TestConsensusFixedDenominatorNoShrinking` 函数内单测替代。
- **验收条件**：consensus 输出为空（按当前严格多数语义）；若输出非空或分母变化判失败。缺席票语义以 DEC-005 冻结为准，本反例不预选。

### CX-D4-04 Endpoint 修改期间旧任务返回

- **初始数据**：Node N1，E_A=`active`（gen=g_A，baseURL=URL_A）；旧票据 tk_A 含 Node gen、Endpoint gen=g_A、attempt、选择身份；E_A 在途任务。
- **操作顺序**：① 管理事务内切换 E_A→E_B（或改 E_A 地址），提交后 Endpoint gen 变为 g_B；② 旧任务 tk_A 返回并调用 `commitIfRoundValid`；③ 检查写入与 rerun。
- **预期结果**：tk_A 被拒（`committed=false`），无写入、不消费 rerun；新任务可用 E_B 正常提交。
- **必须保持的不变量**：CC-006/007/009 双层 gen 校验、Endpoint 选择身份、旧票据不污染新状态。
- **测试方法**：`go test -race` 并发改 Endpoint 与旧任务提交；断言旧写入计数为 0、新任务提交成功；生成同 Origin 删后重加的新 Endpoint 验证选择身份区分（CC-007）。
- **验收条件**：旧写入为 0 且新写入为 1；若旧票据通过或同址新 Endpoint 被误认为旧身份，判失败。

---

## 文末声明（PROPOSED 层产物）

本文件为 **G1-2 Agent B 的 PROPOSED 层设计产物**。相关 DEC（DEC-004、DEC-005，及关联 DEC-002/010）保持 **OPEN/PROPOSED**，均**未**经 REVIEWED，**未**获项目所有者批准，**未**进入 APPROVED，不构成 G2 实施依据。文中 A/B 分支均为条件性表述；`roundRegister` 去重裁定为 PROPOSED 方案，须经主控联合评审与项目所有者批准方可冻结。未裁定任何批准结论。
