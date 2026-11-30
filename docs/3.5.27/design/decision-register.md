# G1 决策登记表（G1-0 初始化，未裁定）

- 性质：G1-0 初始化的空台账，不含任何选定方案；所有决策状态为 `OPEN`。
- 状态机：`OPEN → PROPOSED → REVIEWED → APPROVED`（`APPROVED` 仅项目所有者可批准；详见计划书 §4.1）。
- 字段说明：字段 3（解决规则编号）与字段 5（验收证据）初始留空，按计划书 §4.5 标注"待 G1-2/G1-4 填充"。

## 1. 决策状态表

| 决策 ID | 主题 | 初始状态 | 负责专项 | 覆盖的 G0 问题 |
| --- | --- | --- | --- | --- |
| DEC-001 | A/B 数据模型选择 | OPEN | D1 | A-F01, A-F08 |
| DEC-002 | `sources.id` 归属 | OPEN | D1/D2 | A-F07 |
| DEC-003 | 9 张 CASCADE 表数据归属 | OPEN | D2 | A-F02, A-F06 |
| DEC-004 | Node / Endpoint generation | OPEN | D3/D4 | B-04 |
| DEC-005 | Round 一 Node 一票与分母口径 | OPEN | D4/D5 | B-01, B-02, B-03, B-06, B-07, B-08 |
| DEC-006 | Endpoint 认证与凭据隔离 | OPEN | D6 | C-F01, C-F04 |
| DEC-007 | 跨 Endpoint 缓存续传 | OPEN | D7 | C-F02, C-F03 |
| DEC-008 | AUTOINCREMENT 历史序列保留（R-09）与迁移不变量 | OPEN | D2 | A-F04, A-F05, R-09 |
| DEC-009 | Endpoint 生命周期与地址变更身份规则 | OPEN | D1/D3 | A-F03 |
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

文末声明：以上全部为 PROPOSED 层要点，所有 DEC 保持 `OPEN`，未经 `REVIEWED`，未获项目所有者批准，未进入 `APPROVED`，不构成 G2 实施依据。
