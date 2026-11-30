# G 关系实例身份载体设计裁决记录（DEC 待登记，非批准）

- 层级：任务书（1f72046f/blob 317d566b）> 本记录。本记录是 G 正式裁决的设计记录，不构成任何 DEC 批准、不解除 G1-5 阻断、不授权实现。
- 冻结基线：代码 7a3985ca；Q2 矩阵 fd8b2bc；A 记录 decision0-reviews/A-DESIGN-RECORD.md；G 三方审查 A/B/C + 汇总（deleg_3d52397c）。
- 治理状态：DEC-003/004/005/010 OPEN；DEC-008 APPROVED 但实现不一致待修复；DEC-009 APPROVED；G1-5 BLOCKED；G1 未 PASS；G2/生产/Schema/DB 未授权。

## 1. 裁决结论
G 选择 **C：独立 Endpoint×Host 关系实例身份序列**。
- 当前活动关系具有唯一、数据库生成、单调递增、不可复用的 `relation_instance_id`（AUTOINCREMENT）。
- A 票据的逻辑守卫字段 `relation_gen` 取当前活动关系的 `relation_instance_id`。
- 不采用 A（墓碑，受 CASCADE 与清理影响）、B（每对 per-pair 永久计数，误删/清理/重建风险）、D（Recovery 自身 gen 已被删建场景证伪）。
- 前置：`seq_new = max(seq_old, max(id)_new)`（DEC-008 L71/L127）必须正确实现；现有 `rebuildSequences`（main.go:1470-1509）未保留 `seq_old` 的缺陷必须先独立关闭。

## 2. 冻结语义（12 条）
1. 一个活动关系对应一个关系实例 ID。
2. 创建新关系分配新的已提交唯一 ID。
3. 重复添加已有关系必须幂等，保留原 ID（否则管理重试会使在途任务失效）。
4. 删除关系时删除活动关系记录，但不重置或清理 AUTOINCREMENT 序列。
5. 同 Endpoint ID、同规范化 Host 删除后重建，必须取得新 ID。
6. Endpoint 地址变化遵循 DEC-009：旧 Endpoint 退役，新 Endpoint 使用新身份。
7. 多个 Recovery family 共用同一关系实例 ID。
8. Credential、Realm、Node、Endpoint 状态各用独立守卫，不得混为 relation_gen。
9. Commit、Retry、关系删除与重建必须在数据库事务内保证线性化；保留并扩展现有 BEGIN IMMEDIATE，不得退化为事务外先读后写。
10. 事务失败时关系状态及所有事务内变更整体回滚；不得提前派发新任务。
11. 进程启动必须撤销旧 attempt 所有权；此项依赖 DEC-005，不能声称由 relation_gen 单独解决。
12. Recovery 旧状态不得被重建后关系继承；物理保留、清理或过滤交由 DEC-003。

## 3. 载体逻辑契约（非已批准 DDL）
| 属性 | 语义 |
|---|---|
| relation_instance_id | 数据库分配的唯一、单调递增身份 |
| endpoint_id | 所属 Endpoint |
| normalized_scope | 规范化 Registry Host |
| 唯一约束 | (endpoint_id, normalized_scope) |

- `relation_gen` 是票据逻辑守卫，值取当前活动关系的 `relation_instance_id`。
- `relation_instance_id` 不进入 Recovery UPSERT 冲突键；Recovery 唯一键仍为 `(endpoint_id, family, scope)`（A 裁决不变）。
- 活动关系不存在，或 ID 与票据不一致，票据必须拒绝。

## 4. 关系生命周期规则
| 操作 | relation instance ID |
|---|---|
| 首次创建 | 分配新 ID |
| 重复添加已有关系 | 保留原 ID，幂等 |
| 删除 | 删除活动记录，不重置序列 |
| 同 Endpoint 同 Host 删后重建 | 分配新 ID |
| 同一事务内删后建 | 创建新 ID，旧票据失效 |
| Endpoint 退役并新建 | 新 Endpoint ID + 新关系实例 ID |
| Endpoint 改址 | 按 DEC-009 退役旧、建新 |
| Node/Endpoint 禁用启用 | 不改变关系 ID；由对应 generation 守卫；禁用再启用不得让旧任务恢复写入权（依赖 DEC-004） |
| Credential 轮换 | 不改变关系 ID；由 credential gen/digest 处理 |
| Realm policy 修改 | 不改变关系 ID；由 policy snapshot 处理 |
| 多 Recovery family | 共用同一关系实例 ID |

关键区别：关系删除后重建属于新生命周期；Endpoint/Node 禁用启用不自动等于删建，但必须靠 node_gen/endpoint_gen 防止旧任务复活（DEC-004）。

## 5. 删除重建事务线性化（核心证明）
三场景来自裁决，均为设计契约：
- 场景一 Commit 先取写事务：读关系 R1、校验票据 R1、写 Recovery、COMMIT；删除事务随后清理。Commit 在线性顺序上先于删除，允许成功。
- 场景二 删除+重建先完成：旧 Commit 读当前 R2、票据 R1、R1≠R2、拒绝、ROLLBACK。旧 Retry 用完全相同守卫，不得绕过。
- 场景三 删除与 Commit 竞争：谁先取写锁谁先线性化；无"事务外读 R1→删建 R2→事务内按 R1 写"窗口。

## 6. Commit / Retry 共同守卫
两者必须用 A 同一套完整守卫，且在实际写入所在的 BEGIN IMMEDIATE 事务内验证：Node 身份+node_gen；Endpoint 身份/状态+endpoint_gen；完整 BaseURL 快照；规范化 Origin；当前活动关系 relation_instance_id；Realm policy snapshot；Credential gen+digest；当前有效 attempt。
任一项失败，不得修改 Recovery 的 state/gen/next_probe_at/rec_failures/retry_failures/last_error/updated_at。
特别指出：现有 Retry 虽有 BEGIN IMMEDIATE，但守卫弱于 Commit；事务存在≠票据验证完整，必须补齐守卫。

## 7. Recovery 旧状态隔离
- 删除关系时，其活动 Recovery 状态在同一事务中删除，或转为不可参与活动读取的历史状态。
- 重建后旧 Recovery 不得作为新关系当前状态；物理保留的须能识别 relation_gen 不匹配并从调度/到期/重试统计排除。
- 不得继承旧关系的退避、失败次数、恢复状态。
- 具体 FK/显式清理/非键 relation_gen 字段由 DEC-003 决定，G 不擅自批准字段与 FK。

## 8. DEC-008 强制前置
- 不复用依赖 SQLite AUTOINCREMENT 不变量：`seq_new = max(seq_old, max(id)_new)`。
- 空表 `max(id)_new=0`；无旧序列记录 `seq_old=0`；禁止 NULL；覆盖全部 AUTOINCREMENT 表；唯一迁移事务内逐表读回验证。
- `rebuildSequences`（main.go:1496 `DELETE FROM sqlite_sequence`，1508 仅按 max(id) 插入）未保留 seq_old，必须先关闭。
- 禁止普通删除/重建清空关系实例序列；删记录后高水位仍保留；已提交 ID 永不重新分配；达整数上限失败关闭，不回绕。
- 未提交事务分配后回滚的 ID 可被 SQLite 再用（无已提交实例或有效票据引用）；新票据只能在创建事务提交后派发。
- 在 seq 修复、独立测试与逐表读回证据完成前，不得实施依赖该序列的迁移。

## 9. G-T1..T14 裁决后预期
T1 取得非零新 ID；T2 旧 Commit/Retry 因关系不存在拒绝；T3 新 ID≠旧 ID；T4 旧 Retry 不改新 Recovery；T5 同事务写锁决定先后、等价串行；T6 旧 ID/attempt 不匹配拒绝；T7 进程重启旧票据必须拒绝（靠 DEC-005 持久化 attempt/epoch，不能只靠 relation ID）；T8 关系记录+关联状态+事务内序列分配整体回滚；T9 新 Endpoint 不继承旧关系 ID/Recovery；T10 凭据守卫拒绝、不改 relation ID；T11 policy snapshot 守卫拒绝；T12 状态+generation 守卫拒绝；T13 规范化等价映射同一 scope 不重复建关系；T14 多 family 共享 ID、不按 family 分配关系 ID。

## 10. 本轮独立反例审查（授权范围）
派独立只读审查挑战 5 点：AUTOINCREMENT 在删除/全表清空/迁移重建/回滚后的不复用证明；删除重建与 Commit/Retry 事务线性化；G-T7 进程重启 attempt fencing；一个关系 ID 是否被所有 family 统一使用；Recovery 旧数据能否被新关系错误读取。审查结论另落 `G-RED-TEAM-*.md`，不由本记录预断。

## 11. 边界声明
- 本记录只是 G 设计裁决记录；G 选择 C 不扩展解释为 DEC-003/004/005 已 APPROVED。
- 候选均为设计契约，未进入实现；不写 decision-register、不改 DEC 状态、不提交推送。
- 所有代码锚点以冻结基线 7a3985ca 为准；本记录不替代任务书。

## 12. 本轮验收裁决补充约束（G 验收通过后冻结，均不扩展为 DEC 批准）
用户已验收 G 设计裁决（2026-11-30），接受以下补充约束：

### 12.1 G-T7 双守卫与多实例运行模型（归 DEC-005，G 仅冻结要求）
- G-T7 必须同时验证：relation_gen 拒绝旧 Endpoint×Host 关系任务；持久化 Runner epoch/fencing token 拒绝进程重启或执行所有权变更前的任务。两维正交，不互相替代。
- 不得让每个进程启动时递增同一个全局 epoch——多合法实例共享数据库时，后启动实例会误废止先启动实例的有效任务。
- DEC-005 必须先裁决运行模型：单活实例（数据库可验证独占所有权，启动时原子取得新 fencing epoch）；多实例（每实例独立身份、租约或所有权代次，提交时验证当前实例仍有有效写入权）；主备切换（新主取得更高 fencing token，旧主提交被数据库守卫拒绝）。
- 任务票据必须同时包含关系实例身份与执行所有权身份；新进程接管后旧进程未退出的 goroutine 不得提交。
- G 已冻结"双守卫"要求，但未替 DEC-005 选择单活/多实例方案。

### 12.2 RED-A 八项门禁 → DEC-008 修复验收清单（强制）
| 编号 | 门禁 | 必须满足的条件 |
| S1 | 采集旧序列 | 重建前逐表读取并保留 seq_old |
| S2 | 精确计算 | 严格执行 seq_new = max(seq_old, max(id)_new) |
| S3 | 完整覆盖 | 覆盖全部 AUTOINCREMENT 表，含关系身份表 |
| S4 | 独立序列检查 | 独立检查 sqlite_sequence，不依赖 schema.Hash |
| S5 | 逐表读回 | 重建后逐表读取并核对预期序列值 |
| S6 | 高水位哨兵测试 | 删除历史最大 ID 对应记录后，重建不得降低序列 |
| S7 | 事务回滚测试 | 失败回滚不得产生已发布的关系身份或任务票据 |
| S8 | 边界回归 | 覆盖空表、无旧序列行、数据库重启、迁移重建、整数上限 |
- 行为区分：已提交 ID 不得复用；未提交事务回滚产生的 ID 可以复用。
- 硬规则：关系实例 ID 只能在创建事务成功提交后向任务系统发布；任何提交前的 ID 不得成为可执行任务票据的一部分（RED-A 内存 SQLite 实测回滚使序列 2→1，验证了此约束不可省）。
- sqlite_sequence 是运行时序列状态，不混入静态 schema.Hash；采用独立序列完整性门禁。

### 12.3 五处新增边界归属裁决
| 新发现 | 裁决 | 归属 |
| schema.Hash 未覆盖 sqlite_sequence | 增加独立序列完整性检查 | DEC-008 |
| SourceChanged 导致调用方重排 | 只允许管理事务提交后重新读取当前关系；关系不存在时不得派发任务 | G + DEC-005 |
| HasPolicyGen=false 跳过检查 | 禁止旁路；显式 Absent 必须参与快照比较 | A 已冻结，Realm 规则由 Q3 承接 |
| 多实例 epoch | 必须裁决实例所有权、租约和 fencing | DEC-005 |
| Docker/GHCR 无明确 scope | 不得虚构空 scope、哨兵 scope 或绕过关系身份守卫 | DEC-003 及 Host/Registry scope 规则 |

#### 特别裁定：SourceChanged 重排
- 关系缺失是当前任务失效，不是普通探测失败。
- 只有管理事务成功提交后，才允许触发重新规划。
- 重新规划必须重新读取当前 Endpoint、Host 关系和地址快照。
- 关系仍不存在时，不派发任务。
- 关系已重新建立时，必须生成新关系 ID 和新任务票据。
- 旧票据不得通过 rerun、Retry 或任务去重恢复有效性。

#### 特别裁定：Docker / GHCR scope
- 不能因 Docker Hub / GHCR 有特殊官方路径，就假设其不需要关系身份。
- scope 是 Recovery 的逻辑身份组成部分；空字符串、固定伪值或免检分支都不能擅自加入。
- 具体哪些探测 family 适用 Endpoint×Host Recovery、官方入口如何表达 Host scope，仍需对照任务书和 DEC-003 裁决；没有明确定义之前，不创建缺乏逻辑身份的 Recovery 记录。
