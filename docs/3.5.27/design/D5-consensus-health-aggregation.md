# D5 — 共识算法与双层健康聚合设计（G1-2 · Agent B · PROPOSED）

- 文档性质：**专项设计 PROPOSED 层产物**。本文件提出规则与反例，不裁定任何 OPEN 决策，不批准任何 DEC。
- 冻结基线：任务书 commit `1f72046f…` / blob `317d566b…` / 代码基线 `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`（本 worktree HEAD 以该基线为祖先，未改生产代码/Schema/数据库/G0 证据/冻结任务书）。
- 上游输入：`docs/evidence/3.5.27/g0/`（VERIFY-MATRIX.md、b.md、OPEN-ITEMS.md）、`G1-EXECUTION-PLAN.md` §2/§3/§4/§8/§9、`review/architecture-review.md`、`terminology.md`、`decision-register.md`。
- 方案边界：A（Node=`sources`，投票键可能用 `sources.id`）与 B（Node=`logical_nodes`，投票键用 `node_id`）双轨并列；凡依赖 DEC-002/004/005/010 者条件化表述，不预选。

---

## 1. 设计目标

**解决**：冻结共识的分子/分母口径（一 Node 一票、分母=冻结参与集合、缺席/失败票语义），并给出 Endpoint 健康 → Node 聚合健康的两层模型及其与反向写回的关系，使"一 Node 多 Endpoint"与"Endpoint 全失效"在共识与健康两侧有一致结果。

**不解决**：
- 不写并发/Round 提交权的具体实现（D4/CC-xxx）；本文件消费 D4 提供的"按 Node 去重后的票集合"与冻结分母。
- 不冻结 A/B 数据模型与 `sources.id` 归属（DEC-001/002）。
- **不预设** Node 健康是否由 Endpoint 聚合、是否独立持久化、是否允许反向写回——全部属 DEC-010（OPEN），本文件按中性分支展开。
- 不写迁移 SQL（D2）、不写认证/缓存/API（D6/D7/D8）。

---

## 2. G0 现状事实

| 编号 | 现状事实 | 证据来源与代码锚点 |
| --- | --- | --- |
| G0-B-01 | `consensus[T](items,digest)` 分母 `len(items)`；空票 `d==""` 只 `continue` 不缩小分母；阈值 `bestN*2>len(items)` 且 `bestN>=2` | VERIFY-MATRIX B-01（部分成立）；b.md §B-01；`runner.go:610-634`；`consensus_fixed_test.go:9-25` 只固定函数内分母 |
| G0-B-01 调用方 | `Run` 在 tier3 用 `epochSnapshot()` 逐 Source 预筛后 append 进 `votes`，分母被缩小（2 of 4 场景误通过）；`rd.candidates` 生产零读取 | b.md §B-01；`runner.go:375-385`；`coord.go:286-293`；`round_lifecycle.go:18-38` |
| G0-B-01 证据强度 | 预筛缩小分母的结论来自生产函数组合探针 + 静态调用点，**非端到端**；不得描述为完整调用链动态验证 | b.md §B-01"证据强度限定" |
| G0-B-05 | `source_health` PK `(source_id,family)`、`source_health_scope` PK `(source_id,family,scope,gen)`、`source_health_archive` PK `(source_id,family,batch)`、`breaker_state` PK `(source_id,kind)`、`registry_host_recovery` PK `(source_id,family,scope)`——全为 Source 维度，**无 `endpoint_id`** | VERIFY-MATRIX B-05（成立）；b.md §B-05；`canonical.sql:258-287,381-389,289-303` |
| G0-B-05 调用链 | `noteProbeConn` 写 Source 级 health，`computeHubStatus` 按 Source 聚合 status；`AddSourceHost` 内 `DELETE FROM source_health_scope ...` 按 Host 清 scope | b.md §B-05；`hubcommit.go:354-370,481+`；`commit.go:225-260`；`hostcaps.go:451-454` |
| G0-B-05 风险 | 任务书 §4.5/§11 要求 Endpoint 独立健康 + Node 聚合健康两层，并禁止 Node 聚合反向写回 Endpoint 健康；当前无法表达"A 失败 B 成功不得简单判 Node 失败" | VERIFY-MATRIX B-05（成立）；b.md §B-05；OPEN-ITEMS §A.13 |
| G0-B-03/B-02 关联 | 无一次性提交位、roundRegister 覆盖写 → 同 Node 可能重复投票 | VERIFY-MATRIX B-03/B-02；b.md §B-03/B-02 |
| 既定事实 | `consensus` 分母是 `len(items)`；items 必须按 Node ID 去重后再调用，否则 Endpoint 结果 append 进去自动加权 | G0 B-01；任务书 B 负责领域既定事实 |

---

## 3. 目标模型

目标模型为**冻结分母的 Node 级共识 + 双层健康（条件化）**：

### 3.1 共识侧

- 输入：`roundBegin` 冻结的按 Node 去重参与集合 `F`，以及每个 Node 归并后的一票（D4/CC-003/CC-008 提供）。
- 分母：`D = |F|`，与 `consensus` 收到的 items 长度一致；缺席/失败/无效票保留在 items 中作为空票（不缩小分母），或等价地由 consensus 接收显式分母参数——具体接口形态由 DEC-005 冻结，但**必须**保证"分子分母同一集合"。
- 阈值：`bestN*2 > D` 且 `bestN>=2`（继承 G0 严格多数语义，属 3.5.26 已验收口径；若 DEC-005 修改阈值须显式记录，不默认沿用）。

### 3.2 健康侧（DEC-010 中性分支）

- Endpoint 健康：每个 Endpoint 的健康事实（连通/失败/超时等）为独立维度。是否独立持久化、存储键是否含 `endpoint_id`、取值集合——属 DEC-010，**本文件不预设**。
- Node 聚合健康：Node 级健康状态。三种候选分支并列，本文件均给出完整规则：
  - **分支 1（聚合派生）**：Node 健康 = 由 Endpoint 健康按冻结函数聚合得出，不独立持久化。
  - **分支 2（独立持久化）**：Node 健康独立存于 Node 维度表，聚合结果写入该表，但不回写 Endpoint。
  - **分支 3（混合）**：Node 健康独立持久化 + 允许受控反向写回（如熔断联动）——该分支须显式定义回写收敛条件，否则禁止。
- **反向写回禁令**：任务书 §4.5/§11 明确禁止"Node 聚合健康反向写回 Endpoint 健康造成状态污染"。本文件在 DEC-010 冻结前保持中性：若 DEC-010 选择允许回写，必须给出收敛性证明与防污染不变量；否则默认禁止。**不预设**最终选择。
- `checks` 表无 endpoint 维度、健康/scope/archive/breaker PK 无 `endpoint_id`（B-05）是 A/B 两方案共同的前置事实；任何分支都必须说明这些表的归属改造（D2/DEC-003）或旁路策略。

### 3.3 A/B 条件化

- **若 DEC-002 将 `sources.id` 定为 Node ID（A）**：投票键 = `sources.id`（可能）；Node 健康落 `sources` 维度，Endpoint 健康落新子表。
- **若 DEC-002 将 `sources.id` 定为 Endpoint ID（B）**：投票键 = `logical_nodes.node_id`；Node 健康落新父表，Endpoint 健康落 `sources` 维度。
- 两分支下"投票键必须 Node 粒度、不可 Endpoint 粒度"是不变的硬约束。

---

## 4. 规则定义

| 规则 ID | 规则 | 依赖决策 |
| --- | --- | --- |
| CO-001 | 共识分母 `D` = `roundBegin` 冻结的按 Node 去重参与集合大小；禁止用调用方 `epochSnapshot` 预筛后的 `len(votes)` 作分母 | DEC-005；B-01 |
| CO-002 | 一 Node 一票：同一 Node 的多个 Endpoint 结果必须先归并为**一票**再进入 consensus；禁止逐 Endpoint append 造成自动加权 | DEC-005；B-01 |
| CO-003 | 空票语义：digest 为空的票计入分母但不计分子；缺席/失败/超时票按同一规则处理，具体分类由 DEC-005 冻结 | DEC-005 |
| CO-004 | 严格多数阈值：默认 `bestN*2 > D` 且 `bestN>=2`；若 DEC-005 改阈值须显式记录版本 | DEC-005 |
| CO-005 | 共识输入必须与 Round 参与集合同快照：禁止"票来自预筛集合、分母来自冻结集合"的混合口径 | DEC-005；B-01 补充风险 5 |
| CO-006 | Node 参与集合在 Round 内冻结；中途失效的 Node 以"缺席票"计入分母，不缩小 D | DEC-005 |
| CO-007 | 健康事实按 Endpoint 维度记录：A 失败、B 成功不得简单判 Node 失败；具体存储键归属由 DEC-010/DEC-003 冻结 | DEC-010；B-05 |
| CO-008 | Node 聚合状态是冻结规则的输出：若 DEC-010 选分支 1/2，Node 状态由 Endpoint 健康按冻结函数聚合得出；若选分支 3，须给出回写收敛证明，否则按分支 1/2 处理 | DEC-010 |
| CO-009 | 反向写回：DEC-010 冻结前默认**禁止** Node 聚合健康写回 Endpoint 健康；任何允许回写的方案必须有防污染不变量并经联合评审 | DEC-010；B-05 |
| CO-010 | 健康写入不得因 Host 级操作按 `source_id` 误清其它 Endpoint 的 health_scope（B-05 的 `hostcaps.go:451-454` 风险）；清 scope 必须限定到明确的 Endpoint/Host 维度 | DEC-003/010；B-05 |
| CO-011 | 共识结果（expected digest）的写回按 D4 提交权执行：每 Round 每 Node 至多一次，一致性与 D4/CC-004 相同 | DEC-005 |
| CO-012 | 健康数据不得作为写入准入依据：`ctx.CancelFunc`/健康状态只影响调度与呈现，不替代 gen/票据守卫 | 既定事实继承 |

---

## 5. 状态转换

| 规则 | 前态 | 事件 | 后态 | 数据变化 | 代次变化 | 任务失效 | 通知 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| CO-001/005 | Round R 冻结集合 F | 探测结果返回 | 票集合按 F 归并 | 无 DB 写入 | 不变 | 无 | 无 |
| CO-002 | 同 Node 两 Endpoint 结果 | 归并为一票 | 一票 | 无 | 不变 | 两个 Endpoint 结果不产生两个权重 | 无 |
| CO-003 | 票 digest 空 | consensus 计算 | 分子不增、分母不变 | 无 | 无 | — | 无 |
| CO-004 | `bestN*2>D` 且 `bestN>=2` | consensus 通过 | expected=best | expected 写回按 CO-011 | 无 | — | 发共识成功事件 |
| CO-006 | Node N2 在探测中失效 | 缺席 | N2 计空票，D 不变 | 无 | Endpoint gen 按 D3 变化 | 旧票据失效 | 发缺席事件 |
| CO-007 | Endpoint E1 探测失败、E2 成功 | 健康事实写入 | E1/E2 各自健康态 | 按 DEC-010 落表 | 不变 | 无 | 发 Endpoint 健康事件 |
| CO-008 | 各 Endpoint 健康态 | Node 聚合 | Node 健康态（分支 1/2/3 之一） | 按 DEC-010 分支写或不写 Node 表 | 不变 | 无 | 发 Node 健康事件 |
| CO-009 | Node 健康态变化 | 试图回写 Endpoint | **默认禁止**；若 DEC-010 允许则须收敛证明 | 不写 Endpoint 健康（默认） | 不变 | 无 | 无 |
| CO-010 | Host 级操作 | 清 health_scope | 仅清目标维度 | 限定键范围 | 不变 | 无 | 无 |

---

## 6. 事务边界

1. **共识计算不跨事务边界**：票集合收集、归并、分母冻结、阈值判定在内存中完成；`expected` 写回须走 D4 提交权（每 Round 每 Node 至多一次），不在本文件定义新事务。
2. **健康写入原子性**：Endpoint 健康事实的写入（及 DEC-010 分支 2/3 下的 Node 聚合写）须在单事务内完成；分支 1（纯聚合派生）不写 Node 表，则无额外事务。
3. **禁止事务外**：健康状态通知、共识结果写回绕过 `CommitCount`、按 `source_id` 的跨 Endpoint 清理。
4. **B-05 归属前置**：`checks` / `source_health*` / `breaker_state` 无 endpoint 维度，任何健康分支的落表改造须由 D2（DEC-003）在单轨单事务内处理；本文件只冻结语义，不写 SQL。

---

## 7. 并发语义

- **票归并竞争**：同 Node 多 Endpoint 结果并发到达时，归并函数必须按 Node 键幂等（每 Node 恰好一票）；后到者不得覆盖已归并票造成权重变化。
- **分母稳定性**：参与集合中途变化时，分母仍取冻结值；缺席票占位。
- **健康聚合竞争**：多个 Endpoint 健康事实并发更新时，Node 聚合须基于同一批已提交事实计算（或明确最终一致性窗口，由 DEC-010 冻结）；禁止聚合结果与任一 Endpoint 事实矛盾。
- **反向写回竞争**：默认禁止回写（CO-009）；若 DEC-010 允许，回写必须有单调收敛条件，禁止两个方向互相触发的振荡。

---

## 8. 失败处理

- **票缺失/超时**：按 CO-003 计空票、分母不变；不得重算分母。
- **共识不通过**：`expected` 保持空，按 D4 规则处理（不写回 DigestOK），下一轮重探。
- **健康写入失败**：整笔回滚；不得留下"Endpoint 健康已写、Node 聚合未写"的中间态（分支 2/3）。
- **聚合输入不一致**：若 DEC-010 分支 1/2 下两个 Endpoint 事实互相矛盾（如 A=失败、B=成功），按冻结聚合函数输出；不得简单判 Node 失败（B-05）。
- **反向写回违反**：任何观测到 Node 聚合写回 Endpoint 的路径视为设计违规，须在验收中判失败（CO-009）。

---

## 9. 兼容策略

- **A 分支**：投票键可能用 `sources.id`（若 DEC-002 定其为 Node ID）；Node 健康沿用 `sources` 维度，Endpoint 健康新增子表；旧 `source_health` 数据按 DEC-003 归属迁移。
- **B 分支**：投票键用 `node_id`；旧 `source_health` 数据落到 Endpoint 维度，Node 健康落新父表；禁止用旧 `sources.id` 作投票键。
- **旧 `consensus` 函数语义**：`len(items)` 分母、空票不缩分母、严格多数——默认沿用，除非 DEC-005 显式改版；任何版本变化须在 CO-004 记录版本。
- **旧健康数据无 endpoint 维度**：DEC-010 分支确定前，不把旧 `source_health` 直接当 Endpoint 健康复用，避免污染（B-05）。

---

## 10. 测试规格

场景 ID `CX-D5-01..03` 见附录 A；G1-4 须映射到 `acceptance/acceptance-matrix.md` 与 `acceptance/concurrency-counterexamples.md`。必测断言：

1. 分母断言：调用方预筛 4→2 后，consensus 实际分母仍为冻结值 4（B-01 端到端缺口，不能用函数内单测替代）。
2. 一 Node 一票：同 Node 两 Endpoint 结果只贡献一票，分母与分子均不放大（B-01 关联）。
3. Node 聚合：A 失败、B 成功时 Node 状态符合 DEC-010 冻结规则（当前为 OPEN，测试须按冻结后的规则参数化）。
4. 反向写回：断言不存在 Node 聚合写回 Endpoint 健康的路径（若 DEC-010 允许则断言收敛性）。
5. 缺席票：探测中 Node 失效后分母不变、共识结果符合 CO-003/CO-006。

---

## 11. 决策记录

| 决策 ID | 本文件 PROPOSED 要点 | 拒绝的其它方案与理由 | 状态 |
| --- | --- | --- | --- |
| DEC-005（B-01 分母） | 分母 = 冻结参与集合 `F`，按 Node 去重；禁止调用方预筛缩小；票与分母同快照 | 拒绝"沿用 `len(votes)` 预筛"：B-01 证实 2/4 误通过；拒绝"仅接 `rd.candidates` 不做同快照"：B-01 补充风险 5 会换入口复现 | PROPOSED（未批准） |
| DEC-005（B-01 投票） | 一 Node 一票，Endpoint 结果先归并；Node 键 A 可能 `sources.id` / B 用 `node_id`，条件性 | 拒绝"每 Endpoint append 一票"：自动加权破坏一 Node 一票 | PROPOSED（未批准） |
| DEC-010（B-05 健康） | 三分支（聚合派生 / 独立持久化不回写 / 受控回写需证明）并列，本文件保持中性；默认禁止反向写回 | 拒绝"直接复用 `source_health` 当 Endpoint 健康"：B-05 证实会跨 Endpoint 污染；拒绝"简单判 Node 失败"：A 失败 B 成功无法正确表达 | PROPOSED（未批准，须主控联合评审拍板） |
| DEC-003（关联） | 健康/checks 表的 endpoint 维度归属由 D2 单事务迁移处理 | 拒绝"不迁移、共用 Source 维度"：B-05/A-F02 证实无法区分 Endpoint | PROPOSED（关联，主责 D2） |

---

## 12. 交叉约束

- **D4（CC-xxx）**：CO-001/002/005/006 消费 CC-003/CC-008 的"按 Node 去重票集合 + 冻结分母"；CO-011 与 CC-004 共用一次性提交权。
- **D3（SM-xxx）**：CO-007/008 与 SM-008（Node 全部 Endpoint 失效）、SM-012（生命周期态与健康态分离）一致；Endpoint 生命周期变化不改变健康代次归属（DEC-010）。
- **D1/D2（DEC-001/002/003/008）**：健康表的 endpoint 维度改造与 Node/Endpoint 主键落表须一致；R-09 `seq_new = max(seq_old, max(id)_new)` 覆盖所有 AUTOINCREMENT 表含空表，属 D2 硬约束。
- **D8/API**：Node 聚合状态对外呈现须注明其来源分支（DEC-010），避免把聚合值误标为 Endpoint 直接测量值。
- **acceptance/DEC-011**：所有 `CX-D5-xx` 须进入验收矩阵；`TestConsensusFixedDenominatorNoShrinking` 仅测函数内分母，不构成端到端通过证据（B-09）。
- **规则编号**：`CO-xxx` 全局唯一；不与 `SC-`/`CC-`/`AC-` 混用。

---

## 附录 A：计划书 §8 反例场景规格（D5）

### CX-D5-01 Node 聚合状态

- **初始数据**：Node N1 下 E1、E2 均 `active`；E1 健康事实=失败，E2 健康事实=成功；Node 聚合状态按 DEC-010 分支计算（当前 OPEN，测试须参数化覆盖三分支）。
- **操作顺序**：① E1 探测失败写入健康事实；② E2 探测成功写入健康事实；③ 观察 Node 聚合状态；④ 断言是否存在 Node→Endpoint 的反向写回。
- **预期结果**：E1、E2 各自健康态独立保留；Node 聚合状态符合 DEC-010 冻结规则（分支 1：派生值；分支 2：独立表值；分支 3：受控回写需收敛证明）；默认分支下无反向写回。
- **必须保持的不变量**：CO-007（A 失败 B 成功不得简单判 Node 失败）、CO-009（禁止反向写回，除非 DEC-010 批准受控分支）、CO-010（不误清其它 Endpoint 的 health_scope）。
- **测试方法**：逐 Endpoint 断言健康事实；断言 Node 聚合值；在 `hostcaps.go:451-454` 的同型路径上执行 Host 级操作，断言 E2 的 health_scope 未被误清；`go test -race`。
- **验收条件**：任一 Endpoint 健康被 Node 聚合覆盖（默认分支）或 E2 scope 被误清，判失败；若 DEC-010 冻结分支 3，须额外验证回写收敛性。

### CX-D5-02 共识分母（冻结参与集合）

- **初始数据**：Round R 冻结候选 `{N1,N2,N3,N4}`（D=4）；N2、N3 在探测中被失效。
- **操作顺序**：① `roundBegin` 冻结 F；② N1、N4 返回相同有效 digest；③ 按 CC-003 归并后送入 consensus；④ 断言实际分母与输出。
- **预期结果**：分母=4（非 2）；按 CO-004 严格多数 `2*2=4<=4` 不通过，输出空；缺席票计入分母。
- **必须保持的不变量**：CO-001/003/005/006；分子与分母基于同一冻结参与集合。
- **测试方法**：端到端断言送入 consensus 的 items 长度 = 4；用 G0 同型探针对照（`consensus([A,A])` 以分母 2 会误通过，冻结分母 4 应拒绝）；禁止仅用 `TestConsensusFixedDenominatorNoShrinking`。
- **验收条件**：输出为空且分母为 4；若输出非空或分母变化判失败。缺席票语义以 DEC-005 冻结为准。

### CX-D5-03 同 Node 多 Endpoint 不放大权重

- **初始数据**：Node N1 下 E1、E2 均返回 digest "A"；另有 Node N2 返回 "B"；冻结集合 F={N1,N2}（D=2）。
- **操作顺序**：① 两个 Endpoint 结果分别 append（错误做法）与按 Node 归并（正确做法）对比；② 调用 consensus；③ 断言分子与分母。
- **预期结果**：正确做法下 N1 贡献 1 票（A），N2 贡献 1 票（B），`bestN=1, D=2`，严格多数不通过，输出空；错误做法下 A 得 2 票会误通过——必须被设计拦截。
- **必须保持的不变量**：CO-002 一 Node 一票、CO-001 分母冻结、CC-008 归并；不因 Endpoint 数量放大权重。
- **测试方法**：断言归并函数按 Node 键幂等（同 Node 多结果只产一票）；断言 consensus 输入长度为 2 而非 3。
- **验收条件**：输出为空且输入长度为 2；若 A 因双 Endpoint 误通过判失败。

---

## 文末声明（PROPOSED 层产物）

本文件为 **G1-2 Agent B 的 PROPOSED 层设计产物**。相关 DEC（DEC-010 主责；DEC-005 关联，DEC-002/003 条件依赖）保持 **OPEN/PROPOSED**，均**未**经 REVIEWED，**未**获项目所有者批准，**未**进入 APPROVED，不构成 G2 实施依据。Node 健康是否聚合、是否独立持久化、是否允许反向写回均未预设，属 DEC-010 待联合评审拍板。文中 A/B 分支均为条件性表述，未裁定任何批准结论。
