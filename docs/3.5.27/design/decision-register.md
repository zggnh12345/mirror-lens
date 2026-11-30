# G1 决策登记表

- 性质：G1 决策台账。G1-0 初始化时全部 `OPEN`；2026-11-30 第一批登记后 DEC-001/002/008/009 为 `APPROVED`，其余保持 `OPEN`（详见第 5 节）。第 1 节状态表反映当前状态。
- 状态机：`OPEN → PROPOSED → REVIEWED → APPROVED`（`APPROVED` 仅项目所有者可批准；详见计划书 §4.1）。状态只取这四个枚举值，不新增 `DEFERRED` 等状态词；"暂缓"作为处理意见记入备注/证据，不改变 `OPEN` 状态。
- 字段说明：字段 3（解决规则编号）与字段 5（验收证据）初始留空，按计划书 §4.5 标注"待 G1-2/G1-4 填充"。

## 1. 决策状态表

| 决策 ID | 主题 | 当前状态 | 负责专项 | 覆盖的 G0 问题 |
| --- | --- | --- | --- | --- |
| DEC-001 | A/B 数据模型选择 | APPROVED | D1 | A-F01, A-F08 |
| DEC-002 | `sources.id` 归属 | APPROVED | D1/D2 | A-F07 |
| DEC-003 | 9 张 CASCADE 表数据归属 | OPEN | D2 | A-F02, A-F06 |
| DEC-004 | Node / Endpoint generation | OPEN | D3/D4 | B-04 |
| DEC-005 | Round 一 Node 一票与分母口径 | OPEN | D4/D5 | B-01, B-02, B-03, B-06, B-07, B-08 |
| DEC-006 | Endpoint 认证与凭据隔离 | OPEN | D6 | C-F01, C-F04 |
| DEC-007 | 跨 Endpoint 缓存续传 | OPEN | D7 | C-F02, C-F03 |
| DEC-008 | AUTOINCREMENT 历史序列保留（R-09）与迁移不变量 | APPROVED | D2 | A-F04, A-F05, R-09 |
| DEC-009 | Endpoint 生命周期与地址变更身份规则 | APPROVED | D1/D3 | A-F03 |
| DEC-010 | 双层健康聚合与反向写回禁止 | OPEN | D5 | B-05 |
| DEC-011 | 竞态测试防线 | OPEN | acceptance | B-09 |

## 2. 问题关闭追踪（21 项，逐项五字段）

字段 1=G0 问题 ID；2=对应 DEC；3=解决规则编号；4=处理状态；5=验收证据。

| G0 问题 ID | 对应 DEC | 解决规则编号 | 处理状态 | 验收证据 |
| --- | --- | --- | --- | --- |
| A-F01 | DEC-001 | 待 G1-2 填充 | OPEN | 待 G1-4 填充 |
| A-F02 | DEC-003 | 待 G1-2 填充 | OPEN | 待 G1-4 填充 |
| A-F03 | DEC-009 | 待 G1-2 填充 | OPEN | 待 G1-4 填充 |
| A-F04 | DEC-008 | 待 G1-2 填充 | OPEN | 待 G1-4 填充 |
| A-F05 | DEC-008 | 待 G1-2 填充 | OPEN | 待 G1-4 填充 |
| A-F06 | DEC-003 | 待 G1-2 填充 | OPEN | 待 G1-4 填充 |
| A-F07 | DEC-002 | 待 G1-2 填充 | OPEN | 待 G1-4 填充 |
| A-F08 | DEC-001 | 待 G1-2 填充 | OPEN | 待 G1-4 填充 |
| B-01 | DEC-005 | 待 G1-2 填充 | OPEN | 待 G1-4 填充 |
| B-02 | DEC-005 | 待 G1-2 填充 | OPEN | 待 G1-4 填充 |
| B-03 | DEC-005 | 待 G1-2 填充 | OPEN | 待 G1-4 填充 |
| B-04 | DEC-004 | 待 G1-2 填充 | OPEN | 待 G1-4 填充 |
| B-05 | DEC-010 | 待 G1-2 填充 | OPEN | 待 G1-4 填充 |
| B-06 | DEC-005 | 待 G1-2 填充 | OPEN | 待 G1-4 填充 |
| B-07 | DEC-005 | 待 G1-2 填充 | OPEN | 待 G1-4 填充 |
| B-08 | DEC-005 | 待 G1-2 填充 | OPEN | 待 G1-4 填充 |
| B-09 | DEC-011 | 待 G1-2 填充 | OPEN | 待 G1-4 填充 |
| C-F01 | DEC-006 | 待 G1-2 填充 | OPEN | 待 G1-4 填充 |
| C-F02 | DEC-007 | 待 G1-2 填充 | OPEN | 待 G1-4 填充 |
| C-F03 | DEC-007 | 待 G1-2 填充 | OPEN | 待 G1-4 填充 |
| C-F04 | DEC-006 | 待 G1-2 填充 | OPEN | 待 G1-4 填充 |

## 3. 批准权边界（引自计划书 §4.1/§4.3）

- `REVIEWED` 不得自动转换为 `APPROVED`。
- 项目所有者必须明确批准具体 DEC ID 和对应方案版本；沉默、未反对、阶段授权均不构成批准。
- 主控只能登记批准结果、批准依据和绑定的设计 SHA，不得代替项目所有者批准，也不得批量推定未明确批准的 DEC。
- DEC 修改了已批准方案的实质内容，原批准不得自动沿用，必须重新提交批准。

## 4. G1-2 PROPOSED 要点汇总（三 Agent 提案，未改变任何 DEC 状态）

性质：以下为 G1-2 三名 Agent（A/B/C）在各自专项设计中的 PROPOSED 层要点，由主控汇总。**第 1 节决策状态表全部保持 `OPEN`**，状态推进留待 G1-3 联合评审后按 §4.1 登记。本汇总不构成批准，不含任何 `REVIEWED`/`APPROVED`。来源：`D1..D8` 各文件 §11/文末声明。

| DEC ID | PROPOSED 要点（一句话） | 来源 |
| --- | --- | --- |
| DEC-001 | A/B 双轨映射并列：A 保留 `sources.id` 为 Node 并新增 `source_endpoints`，B 新增 `logical_nodes`、旧 `sources.id` 转 Endpoint，均不预选。 | D1/D2 §11 |
| DEC-002 | `sources.id` 四角色逐项归属提案：投票=Node、槽位=Node 主槽+Endpoint 子槽、信任=`(node_id,host)`、健康=Endpoint+Node 投影，旧 ID 进只读 `identity_alias`。 | D1/D2 §11 |
| DEC-003 | 9 张 CASCADE 表逐表先改挂后删旧行；同 Node 多 Endpoint 的 Realm/能力/信任共用 `(node_id,host)` 一行；5 张无 FK 表保留原始主体且只增不改。 | D1/D2 §11 |
| DEC-004 | Node gen 与 Endpoint gen 独立单调、不可互替，提交票据必须双层校验且含 Endpoint 选择身份（不能只用 baseURL）。 | D3 SM-003、D4 CC-006/007 |
| DEC-005 | 分母取 `roundBegin` 冻结的按 Node 去重集合；一 Node 一票（Endpoint 结果先归并）；roundRegister 每 Node 每轮只注册一次先到先得；`CommitCount(Round,Node)<=1` 一次性提交位。 | D4 CC-002/003、D5 |
| DEC-006 | 四项安全判定互不推导：凭据合并≠权限合并、逐 Host 独立审查冲突拒绝、不因同 Node 共享凭据、外部凭据文件不入 SQLite 事务。 | D6 SC-xxx |
| DEC-007 | 跨 Endpoint 缓存键不含 Node/Endpoint ID、切换丢弃 `.part`、合成 digest 有意兼容、X-ML-Source 流式换源可观测。 | D7 CA-xxx |
| DEC-008 | R-09 采用精确等式 `seq_new = max(seq_old, max(id)_new)`，覆盖所有 AUTOINCREMENT 表含空表、禁止 NULL 参与，单事务内逐表读回验证。 | D2 DB-016 |
| DEC-009 | Endpoint 删除/地址变更走 tombstone+新身份，旧 ID 进 `identity_alias`；不触发按 `source_id` 的 CASCADE 误删 Node/其它 Endpoint。 | D1/D3 |
| DEC-010 | 健康侧保持中性三分支（Endpoint 聚合派生 / Node 独立持久化不回写 / 受控回写需收敛证明），默认禁止 Node 聚合反向写回 Endpoint，A 失败 B 成功不得简单判 Node 失败。 | D5 CO-007~010 |
| DEC-011 | 竞态测试防线规则见 D4 并发反例与 G1-4 验收矩阵（待填充）。 | D4、acceptance |

### 4.1 留待 G1-3 联合评审拍板的分歧点

1. DEC-005/B-02：`roundRegister` 去重采用"每 Node 每轮先到先得"还是"票据加 endpoint 维度"（后者须解决先注册票据被覆盖误杀）。Agent B PROPOSED 前者。
2. DEC-005/B-07：`AddSourceHost` 维持 `withRound=false` 须证明 `policy_gen`+`BaseURLSnapshot` 对所有写入路径等价覆盖 Round 屏障，否则须取屏障。
3. DEC-010/B-05：Node 健康三分支、是否独立持久化、是否允许受控反向写回及其收敛条件。
4. DEC-005/B-01：缺席/失败/超时票的具体分类语义（仅冻结"分母不缩小、一 Node 一票"，不预选缺席口径）。

文末声明：第 4 节为 G1-2 三 Agent 的 PROPOSED 层要点（历史提案，其性质不因后续批准而改变）。当前状态以第 1 节状态表与第 5 节登记为准：DEC-001/002/008/009 已获项目所有者批准进入 `APPROVED`，其余 7 项保持 `OPEN`（DEC-003 处理意见为"暂缓"但状态仍为 `OPEN`）。任何 `APPROVED` 均不构成 G2 实施依据。


## 5. 第一批登记记录（2026-11-30，项目所有者正式授权登记）

- 授权来源：项目所有者消息「授权按上述裁决登记 DEC-001、DEC-002、DEC-008、DEC-009 为 APPROVED；DEC-003 保持 OPEN，在备注和证据中记录暂缓原因，不新增 DEFERRED 状态」。
- 冻结三 SHA：任务书 commit `1f72046` / blob `317d566b` / 代码基线 `7a3985ca`；设计基线 HEAD `94f1815`（D1 §3.4 统计行修订后）。
- 登记顺序按依赖：先 DEC-001，再 DEC-002、DEC-009，最后 DEC-008。每项独立登记，不因同批其它项获批而自动批准。
- 状态词严格限定为计划书 §4.1 四枚举值；"暂缓"作为处理意见记入备注，不改变 OPEN 状态。

### DEC-001 — APPROVED（方案版本：A / Logical Node + 独立 Endpoint）

- 选定方案：A——保留 `sources.id` 作为 Logical Node 身份，新增 `source_endpoints` Endpoint 实体及独立 ID；不采用 B（不新增 `logical_nodes`、不把旧 `sources.id` 整体重解释为 Endpoint ID）。
- 决策依据：保留现有 Node 主键语义、减少全仓引用迁移；无需把旧 Source ID 整体重新分配为 Endpoint ID；旧关联数据归属迁移更易建立明确映射；与单轨单事务兼容，不引入长期双身份体系。A 仍须拆分 Endpoint 历史、Realm、能力、健康归属，不得描述为简单加一张表。
- 拒绝 B 的理由：B 使 `sources.id` 身份语义转换，扩大迁移面与回滚复杂度；除非出现 A 无法满足的明确硬约束，否则不承担该风险。
- 影响范围：Schema（`sources`/`source_endpoints`）、迁移、API 身份、投票身份、全部下游 DEC 的 Node 键落点。
- 依赖/被依赖：本项是 DEC-002/003/004/005/006/007/009 的前置；无上游依赖。
- 相关 G0 证据：A-F01、A-F08；代码锚点 `canonical.sql:59` `UNIQUE(base_url)`、`internal/endpoint.Endpoint` 值对象。
- 批准依据：项目所有者对本 DEC ID 与方案版本 A 的明确批准。

### DEC-002 — APPROVED（方案版本：A 对应四角色拆分）

- 选定方案：以 DEC-001=A 为前提，四角色分别归属——共识投票身份=Logical Node（`sources.id`）；并发任务槽位=Node 主槽 + Endpoint 网络尝试子槽；可信映射=`(node_id, host)`；健康历史=Endpoint 级记录，Node 健康为聚合投影（非另一套独立事实来源）。
- 决策依据：四种身份必须解耦——同一 Node 多 Endpoint 不得被算作多个投票者；多 Endpoint 不得绕过 Node 级并发限制；信任属 Node 对 Host 的关系，不因 Endpoint 数复制投票；健康归属 Endpoint、Node 仅聚合投影。
- 边界约束：旧 ID 别名只用于历史追溯与旧 API 兼容解析，不得形成迁移后的双写、双读权威身份体系。
- 拒绝理由：拒绝单一 `source_id` 继续承担四角色（A-F07 根本问题）；拒绝以 Endpoint ID 作投票键（一 Node 多票）。
- 影响范围：身份模型、共识投票键、并发槽位、信任/Realm 粒度、健康归属。
- 依赖：依赖 DEC-001=A（Node 键取 `sources.id`）；被 DEC-005/006 依赖。
- 相关 G0 证据：A-F07；代码锚点 `round_lifecycle.go:59` `rd.members[id]`（当前单 ID 键）。
- 批准依据：项目所有者对本 DEC ID 与"A 对应四角色拆分"方案版本的明确批准。

### DEC-009 — APPROVED（方案版本：tombstone + 新 Endpoint 身份）

- 选定方案：地址变化属身份替换而非原地修改——旧 Endpoint 退役（tombstone，保留身份与历史），新地址创建全新 Endpoint ID；新 Endpoint 不继承旧 Endpoint 的健康、探测结果与 `.part` 状态；退役不触发 Node 或其它 Endpoint 的级联删除；物理删除与逻辑退役分开定义。
- 决策依据：现有 `ChangeEndpoint` 会删 Realm policy、删 checks、重置 Host caps，证明原地修改存在破坏性副作用；新地址不得继承旧健康/探测/.part。
- 边界约束：退役不等于物理删除——若退役仍触发旧 `source_id` 的 CASCADE 删除，即违背本决策核心目的；生命周期状态与健康状态分离。
- 拒绝理由：拒绝原地 `UPDATE base_url` 保留 checks/策略（A-F03 破坏性替换）；拒绝将地址变更实现为物理删除旧 Endpoint 行——地址变更必须采用逻辑退役并建立新 Endpoint 身份；独立的后续物理清理策略不属于本 DEC 的批准范围。
- 影响范围：身份稳定性、凭据/Realm/信任/缓存继承规则、生命周期状态机、DEC-010 健康归属。
- 依赖：依赖 DEC-001=A、DEC-002（身份模型）；被 DEC-010 依赖；触发 DEC-003 的级联边界（DEC-003 仍 OPEN，见下）。
- 相关 G0 证据：A-F03；代码锚点 `host.go:201` `ChangeEndpoint`、`:235` `UPDATE sources SET base_url`、`:239/:251` 删除 realm policy/checks。
- 批准依据：项目所有者对本 DEC ID 与"tombstone + 新 Endpoint 身份"方案版本的明确批准。

### DEC-008 — APPROVED（方案版本：NC-001 精确等式）

- 选定方案（按 NC-001 原文，不改变既定边界）：`seq_new = max(seq_old, max(id)_new)`。边界固定：迁移后表为空则 `max(id)_new = 0`；迁移前无 `sqlite_sequence` 记录则 `seq_old = 0`；禁止 SQL NULL 参与计算；适用于全部 AUTOINCREMENT 表；在唯一迁移事务中写入并逐表读回验证。
- 决策依据：NC-001 已由项目所有者明确批准该公式与空表边界；本次批准是对既定不变量的确认，不产生另一套序列算法。不采用 `>=` 作为规范表达（不能精确规定最终序列值）。G0 历史证据中的原始 `>=` 不追溯改写。
- 影响范围：迁移事务、身份单调性、审计表、全部 AUTOINCREMENT 表。
- 依赖：相对独立；与 DEC-003 同属"单轨单事务"迁移批次，二者不得相互绕过。
- 相关 G0 证据：A-F04、A-F05、R-09；代码锚点 `cmd/db-migrate/main.go:1470` `rebuildSequences`。
- 批准依据：项目所有者对本 DEC ID 与"NC-001 既定精确等式"方案版本的明确批准。

### DEC-003 — OPEN（处理意见：暂缓，不批准）

- 状态：`OPEN`（未新增 `DEFERRED` 状态词；冻结状态机只有 OPEN → PROPOSED → REVIEWED → APPROVED）。处理意见"暂缓"仅记入本备注与证据。
- 不批准理由：方向正确但具体规则未封闭，不能只批准"先改挂、后删除"原则而把未决字段留给实现阶段。三项未决内容：
  1. `source_health`、`source_health_archive`、`source_health_scope`、`breaker_state` 四张健康/熔断相关表的 Endpoint 级主键与唯一约束未完全定案。
  2. `registry_host_recovery` 的 Node×Host 归属须与实际 Host 身份字段及恢复语义逐项核对。
  3. `source_id_aliases` 的唯一约束、引用关系与生命周期未完全定案。
- 已排除的历史场景："多个旧 Source 合并到同一 Node"的 Realm/能力/可信映射折叠判定属 B 方案场景；DEC-001 已批准 A（old_source_id 与 node_id 一一对应、天然共用，无此折叠），该项不再列为 A 方案下的未决问题。
- 禁止绕过约束：DEC-003 未解决前，不得通过其他 DEC（含已批准的 DEC-001/002/008/009）绕过其尚未解决的关联数据迁移问题；不得宣称全部设计决策完成；不得解除 G1-5 的阻塞。
- 影响范围：14 张关联表（9 CASCADE + 5 无 FK）的 PK/FK 与迁移动作、冲突中止规则、历史身份保留。
- 相关 G0 证据：A-F02、A-F06。
- 重新审查条件：上述三项逐表最终 PK/FK、冲突处理与历史身份保留规则补齐后，重新提交审查与批准。

### 第 5 节边界声明

- 本次 DEC 登记操作仅修改 `decision-register.md` 及本记录；该操作本身未修改 D1~D8 等设计方案、未修改生产代码/Schema/数据库、未合并、未提交、未推送（除另行授权）。同一累计未提交工作树中的 D1/D3 状态同步属于另行授权的文档修订，不在本次 DEC 登记操作范围内。
- 当前 DEC 状态：APPROVED=4（001/002/008/009）、OPEN=7（003/004/005/006/007/010/011）、REVIEWED=0。
- 计划书 §4.3 要求每个 APPROVED 决策在 `review/freeze-record.md` 留痕。本批 DEC 登记时，该文件尚不存在，且当时的登记授权未包含新建，因此登记操作本身未创建该文件。该文件随后已依据项目所有者另行授权创建，批准留痕见 `review/freeze-record.md`。
- DEC 未全部 APPROVED，G1-5 保持 BLOCKED，未获 G1 PASS；本登记不构成 G2 授权。
