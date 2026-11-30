# G1-1 架构方案比较（中立，不裁定）

- 阶段：G1-1（计划书 §7）；性质：**架构方案比较报告**，只做中立比较与证据核对，不冻结设计、不裁定任何 DEC。
- 进入条件核验：G1-0 准备核验已完成；G1-0 PASS 由项目所有者在本轮裁定（用户消息"G1-0：PASS"）；三 SHA 远端核验一致。
- 冻结基线：任务书 commit `1f72046f…` / blob `317d566b…` / 代码基线 `7a3985ca…`；计划书 blob `158ee57f…`。
- 上游证据：`docs/evidence/3.5.27/g0/`（21 项矩阵、a-p0.md、b.md、OPEN-ITEMS.md 等）；任务书 §4.1/§4.2/§4.3、§9.3.1、§24.5。
- 中立性约束（任务书 R2-02、中立性约束 R2.1-01）：A/B 使用同一组维度、同一权重；不因"符合首选方向"加分；不得为维护某假设缩小取证范围；不得用 §9.1 映射图示预选方案。
- 本报告为 PROPOSED 层产物：所有结论供项目所有者与联合评审参考，任何 DEC 仍为 OPEN，须经正式流程批准才能进入 APPROVED。

## 1. 比较对象

| 方案 | 定义（任务书） | 结构 |
| --- | --- | --- |
| A | §4.1 保留 sources 为 Node，新增 Endpoint 子表 | `sources → source_endpoints`；`sources.id` 保留，新增 Endpoint ID |
| B | §4.2 将 sources 转为 Endpoint，新增 Logical Node 父表 | `logical_nodes → sources(Endpoint)`；旧 Source ID 去向须说明 |
| C | §4.3 其他方案 | 允许提出，须与 A、B 逐项比较，不得仅以"实现更简单"采纳 |

## 2. 评价维度与权重（A/B 同组同权）

| 维度 | 权重 | 取值依据 |
| --- | --- | --- |
| D1 身份稳定性（含 `sources.id` 归属、外部 API 兼容） | 20% | G0 A-F01/F07/F08、任务书 §24.5 |
| D2 数据归属与迁移风险（含 9 张 CASCADE、5 张无 FK） | 25% | G0 A-F02、A-F06、9.3.1 |
| D3 并发/共识语义（含一 Node 一票、代次、提交权） | 20% | G0 B-01~B-04、任务书 §6.6 |
| D4 变更破坏性（ChangeEndpoint 语义、地址变更身份） | 15% | G0 A-F03 |
| D5 R-09 与单轨单事务迁移可行性 | 10% | G0 R-09、任务书 §9.3.1 |
| D6 历史/审计保留与 ID 不重用 | 10% | G0 A-F02、R-09、5 张无 FK 表 |

评分采用统一量纲：对每个维度给出 A/B 的定性结论（优/劣/相当/待定）与证据，不在本阶段给出加权总分或"胜出方案"——因为 D1 中 `sources.id` 归属、D3 中投票口径均属 OPEN（DEC-002/DEC-005），在决策冻结前计算总分会产生隐含预绑定。总表留待项目所有者批准各 DEC 后形成。

## 3. 三个 P0 的中立比较（必覆盖）

### 3.1 P0-1 身份唯一键冲突（A-F01）

G0 事实：`canonical.sql:59` `sources.base_url UNIQUE`；`Store.ByURL`/`AddSource` 以 base_url 为身份入口；`api.normalizeURL` 不补齐默认端口/不做大小写归一；无规范化 origin 索引（`a-p0.md:12-55`）。两方案都必须改唯一约束，且共同前置是冻结 `sources.id` 归属与"跨 Node 相同 Origin 是否允许"（DEC-002/DEC-001）。

| | 方案 A | 方案 B |
| --- | --- | --- |
| 改法 | 地址迁到 `source_endpoints`，删除 `sources.base_url UNIQUE`（按 §9.3.1 单事务表重建） | 保留逐地址行，放宽/移除 `UNIQUE(base_url)` 或改为规范化 origin 唯一；新增 `logical_nodes` 父表与 `node_id` |
| 优点（条件性） | 若 DEC-002 冻结 `sources.id` 为 Node ID，则可信映射/审计/API 身份较易保持、投票单位可能更稳定；该收益在 DEC-002 冻结前不成立 | 若采用逐地址一行且 DEC-002 明确 Endpoint 身份，则 Origin 规范化可在 Endpoint 层统一；属方案推论，非既定优势 |
| 代价/风险 | 大量 `source_id` 字段需逐项判断归属（14 张表）；Source 级状态需拆分 | 必须决定旧 `sources.id` 是 Endpoint ID 还是新 Node ID；若一个逻辑节点被拆成多个投票者，须修正并保证一 Node 一票 |
| 反例 | 若把 base_url 唯一约束直接下移到 `source_endpoints(base_url)`，同 Node 多 Endpoint 仍被唯一键挡住——必须按规范化 origin 与 Node 归属联合定义唯一 | 若按 `sources.id` 作投票单位且旧 Source 即 Endpoint，则同 Node 的两个 Endpoint 可能各投一票，破坏"一 Node 一票"（任务书 §4.2 第 877 行点名的风险） |

中立结论：两方案都能解决，但解决的落点不同（A 在"删唯一+端点表"，B 在"放宽唯一+父表"）。选边取决于 DEC-002 与"跨 Node 相同 Origin"决策，本报告不预选。

### 3.2 P0-2 九张 CASCADE 表数据归属（A-F02）

G0 事实（实测）：9 张 CASCADE 子表——`source_realm_policy`(64)、`source_host_caps`(77)、`trusted_source_mappings`(96)、`checks`(173)、`proxy_speed`(192)、`live_speed`(201)、`source_health`(258)、`source_health_scope`(278)、`registry_host_recovery`(289)；5 张无 FK 表——`trusted_mapping_audit`(117)、`source_events`(247)、`source_health_archive`(267)、`blob_integrity_failures`(326)、`breaker_state`。删旧 Source 行 → 9 张 CASCADE 全部丢失，5 张无 FK 保留（`a-p0.md:63-110`）。

| | 方案 A | 方案 B |
| --- | --- | --- |
| 归属倾向 | `sources` 保留为 Node，9 张表的 `source_id` 多数可继续指向 Node；但按内容可能部分应归属 Endpoint（如 host_caps、health 按 host/family） | `sources` 变 Endpoint，9 张表须逐表决定改指 Node 还是 Endpoint；`logical_nodes` 新 ID 需分发 |
| 关键风险（条件性） | 若 DEC-003 不加区分地把 9 张表全挂 Node，Endpoint 级健康/能力将无法独立表达（与 B-05 双层健康相关） | 该风险有前提：仅当迁移方案实际删除旧 Source 行、且重建表/FK 时旧 `sources.id` 仍为 CASCADE 目标才会触发（实测后果属特定错误迁移操作，非方案 B 固有缺陷）；"仅给 checks 加 endpoint_id 不足"在该前提下成立 |
| 反例 | 迁移后删除一个 Endpoint，若策略表 FK 仍指 Node 而非 Endpoint，会误删整个 Node 的策略 | 迁移中为建父表而删旧 Source 行，若未先重建 FK 指向，9 张历史/信任/健康数据全部丢失——违反"不允许迁移时静默丢弃无法映射的数据" |

中立结论：这是两方案共同的迁移高风险点，不是 A 或 B 的专属缺陷；差别在于归属判定的方向（A 偏"Node 保留、判断是否下移"，B 偏"Endpoint 保留、判断是否上移"）。归属规则必须联合设计（DEC-003），不得由单 Agent 定案。

### 3.3 P0-3 ChangeEndpoint 破坏性语义（A-F03）

G0 事实：`ChangeEndpoint`（`host.go:201-258`）执行 `UPDATE sources SET base_url=?`（:235），并删除 realm policy、checks、重置 host caps（:239/251），是破坏性替换而非普通更新（`a-p0.md:131-176`）。

| | 方案 A | 方案 B |
| --- | --- | --- |
| 语义落点 | "改地址"变成 Node 下 Endpoint 的更新/替换；Node 身份不变，需定义是改 Endpoint 行还是删旧建新 | "改地址"更接近替换 Endpoint 行；Node 通过 `node_id` 保持，需定义 Endpoint 身份是否随地址变化 |
| 优点 | Node 身份稳定，地址变更不必动 Node 级信任/审计 | Endpoint 与地址一一对应，替换语义直观 |
| 代价/风险 | 必须防止"改地址误删 Node 级策略/审计"；需明确哪些数据随 Endpoint 变更失效 | 若实现为删旧 Endpoint 行再插新行，且 9 张表 FK 指该 Endpoint，同样触发级联丢失 |
| 反例 | 若保留现有 `ChangeEndpoint` 直接套到 Endpoint 子表，改地址仍会删光该 Endpoint 的 checks/策略——破坏性未消除 | 若把地址变更做成"删 Endpoint + 建 Endpoint"，旧 Endpoint 的历史/健康/信任映射被级联清除，且 Node 投票身份可能漂移 |

中立结论：两方案都必须重新定义 Endpoint 变更的状态机（DEC-009/DEC-004），不能把现有破坏性替换原样搬入新模型。

### 3.4 R-09 与单轨单事务迁移

- 共同硬约束（任务书 §9.3.1）：单轨、单库、单事务、原地重建；禁止 staging 执行模型、跨库 ATTACH 复制、分阶段发布、多事务回填、文件原子发布替代事务、兼容期、可观察中间态；停服务+独占窗口为必要条件。
- R-09 不变量（G1 冻结精确等式口径）：`seq_new = max(seq_old, max(id)_new)`，覆盖所有 AUTOINCREMENT 表含空表（空表也不得省略旧序列值）。G0 `OPEN-ITEMS.md:40` 记录的下界式 `>=` 是取证阶段表述；G1 设计阶段已收紧为精确等式，本报告以 G1 冻结口径为准。
- A 的迁移要点：删 `base_url UNIQUE` 需按 §9.3.1 表重建（建新表→复制→删旧→RENAME→恢复索引/触发器/视图→foreign_key_check+integrity_check，单 `BEGIN IMMEDIATE`）；新增 `source_endpoints` 表并迁移地址。
- B 的迁移要点：新增 `logical_nodes` 父表并分配 Node ID；旧 `sources` 保留为 Endpoint，须重建 9 张 CASCADE 表的 FK 指向（防删旧行级联）；旧 Source ID 去向须冻结（DEC-002）。
- 两方案共同风险：表重建中 RENAME 引用残留（T117）、序列重置导致 ID 重用、FK 在建表阶段指向旧名。均须在单事务内完成并以 foreign_key_check/integrity_check 收尾。
- 反例：任一方案若采用"删旧行→插新行→回填"的多事务流程，或依赖 `publishNoClobber` 文件替换替代 DB 事务，即违反冻结模型，直接淘汰——这与选 A/B 无关。

### 3.5 状态机与并发约束

G0 B 线事实：`consensus` 分母 `len(items)`（runner.go:610-634）；`roundRegister` 以 sourceID 覆盖写（round_lifecycle.go:45-66）：59）；`commitIfRoundValid` 无一次性提交位（coord.go:247-284）；单层 generation（B-04）。

| 维度 | 对 A 的影响 | 对 B 的影响 |
| --- | --- | --- |
| 一 Node 一票 | Node=sources 天然稳定；但多 Endpoint 结果不得放大分母 | 须显式按 `node_id` 聚合，防止一 Node 多 Endpoint 多票（任务书 §4.2 第 877 行点名） |
| 双层代次 | Node gen 与 Endpoint gen 分离落在 sources + source_endpoints | 落在 logical_nodes + sources(Endpoint) |
| 提交权 | `CommitCount(Round,Node)<=1` 的 Node 键为 sources.id | Node 键为 node_id，需防止用 Endpoint id 提交 |
| 反例 | 若用 Endpoint gen 校验 Node 级提交，旧任务可能在新 Endpoint 上误提交 | 若投票键误用 Endpoint id，多 Endpoint Node 获得多票 |

中立结论：并发语义的复杂度两方案都存在；差别在"稳定投票键"来自既有 sources（A）还是新建 node_id（B）。最终口径属 DEC-004/DEC-005。

## 4. 方案 C 与其他可能

任务书 §4.3 允许第三方案，须说明数据模型、身份稳定性、迁移成本、并发模型、API 契约、回滚方案，并与 A/B 逐项比较，且不得仅以"实现更简单"采纳。

不能把"C 尚未提出"等同于"C 不存在"。本轮按同一组六维度考察过的候选方向与排除依据如下：

| 候选方向 | 与 A/B 的实质差异 | 考察结论 |
| --- | --- | --- |
| 保持现有单表 `sources`，仅新增 Endpoint 值对象列（如多地址 JSON 列） | 不新增关系子表也无父表，身份键仍为 sources.id | 排除：地址与独立健康/代次无法按 Endpoint 粒度建模，B-01/B-04/B-05 的多 Endpoint 并发与健康问题无解；迁移仍受 `UNIQUE(base_url)` 制约 |
| 完全重写为"每个地址一条无 Node 概念"的扁平模型 | 取消 Node 层，投票按 Endpoint | 排除：直接违反任务书"一 Node 一票"与 Logical Node 共识单位（任务书 §0.1/§4.2 第 877 行），且外部 API 身份与可信映射无归属 |
| 外部身份服务/独立注册表承载 Node 身份，DB 仅存 Endpoint | 引入 DB 外的身份权威 | 排除：超出冻结代码基线与 §9.3.1 单库单事务迁移边界，引入外部一致性边界，且 G0 证据未涉及；不得为降低实现难度引入新组件 |

排除理由均为基于 G0 已核实证据与冻结任务书约束的判断，不是对任何未来 C 方案的封禁：若 G1-2 设计阶段有 Agent 提出与 A/B 有实质差异的第三方案，须按 §2 同一组六维度与权重完整比较，并说明身份稳定性、迁移成本、并发模型、API 契约与回滚方案。本报告不因上述排除而预选 A 或 B。

## 5. 影响面与取舍依据汇总

| 维度 | A | B | 说明 |
| --- | --- | --- | --- |
| D1 身份稳定 | 条件性：若 DEC-002 冻结 sources.id 为 Node ID，则迁移成本较低 | 条件性：旧 ID 去向未决，取决于 DEC-002 | 取决于 DEC-002 |
| D2 迁移/数据归属 | 待定（14 表归属判断） | 条件性：仅当迁移删除旧 Source 行且 FK 仍指向旧 ID 时触发级联丢失（特定错误操作后果，非固有缺陷） | 两方案均需 DEC-003 联合设计 |
| D3 并发/共识 | 条件性：若以 sources.id 为投票键则 Node 键现成，取决于 DEC-005 | 条件性：若投票键误用 Endpoint id 则有多票风险，取决于 DEC-005 | 取决于 DEC-004/005 |
| D4 变更破坏性 | 需重定义 | 需重定义 | 均需 DEC-009 |
| D5 迁移可行性 | 均可行但均高风险 | 同左 | 单轨单事务为共同硬约束 |
| D6 历史/ID 不重用 | 同左 | 同左 | R-09 为共同硬约束 |

本报告不给出总分或胜出方案：D1、D3 的关键输入仍是 OPEN 决策，提前打分构成预绑定。

## 6. 开放问题与移交

- 交由联合评审（G1-3）与项目所有者裁定：DEC-001（A/B）、DEC-002（sources.id 归属）、DEC-003（9 表归属）、DEC-004/005（代次/投票）、DEC-009（Endpoint 生命周期）。
- 本报告不修改任何 DEC 状态；不创建 D1~D8；不启动 A/B/C 设计 Agent；不改生产代码/Schema/数据库。
- G1-1 退出后须先提交项目所有者核验（中立性、证据覆盖、隐含预设、遗漏决策、未经批准的设计结论），通过后才进入 G1-2。

## 7. 中立性声明

A/B 使用同一组维度与权重；未因任何方案"符合首选方向"加分；未用 §9.1 映射图示预选；未把"表结构更直观"当采纳理由；三个 P0、R-09、单轨单事务、状态机与并发均在两方案下分别比较并给出反例。本报告是 PROPOSED 层比较，不含任何获批设计结论。
