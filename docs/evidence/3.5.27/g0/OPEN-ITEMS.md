# G0 未决事项清单

本清单登记需 G1 冻结或后续阶段裁定的事项。G0 只固定事实，不冻结设计。

## A. G1 必须冻结的设计决策（当前未冻结）

1. `sources.id` 目标归属（方案 A：保留为 Node ID / 方案 B：转 Endpoint ID + 新 Node 父表）——依 §24.5 未预绑定，G1 裁定
2. `sources.base_url UNIQUE` 的替代约束（A 删约束迁子表 / B 改规范化 origin）——A-F01
3. 9 张 CASCADE 表的逐表迁移归属（保留/改挂 node_id/改挂 endpoint_id/双列）与 SQL 顺序——A-F02
4. Endpoint 地址变更身份规则（新建+退役 / 同 Endpoint bump generation）——A-F03
5. `legacy_alter_table` 两策略二选一的完整父表重建算法——A-F05
6. M1/M2/M3 探测模型最终选择（M1 仅为候选倾向）——A-F06/B-06
7. sources 26 列中网络/探测态在 A/B 下的归属（迁 Endpoint / 聚合 Node）——A-F07
8. Endpoint 持久化实体建模（值对象 vs DB 实体）——A-F08
9. 共识分母口径（参与集合产生、缺席/超时/失败/无效票语义、冻结快照）——B-01
10. Round 成员注册去重（每 Node 每轮一票，M2/M3 第二 Endpoint 注册拒绝或合并）——B-02
11. `commitIfRoundValid` 每 Round 一次性提交位——B-03
12. Node/Endpoint 双层代次提交守卫——B-04
13. Node/Endpoint 双层健康状态机与反向写回禁止——B-05
14. 三层并发配额上限——B-06
15. AddSourceHost 与 Round 屏障的线性化顺序——B-07
16. 取消与资源/配额/重跑信号回收语义——B-08
17. HTTP 逐 Endpoint 显式授权是否为持久化字段——C-F04
18. X-ML-Source 流式换源后的观测语义——C-F02

## B. 测试缺口（需补断言，非生产 bug）

- B-09：同 id 重注册、同 Round 双提交、冻结分母的竞态测试防线
- C-F01：origin 越界值拒绝断言
- C-F02：流式换源后 X-ML-Source 断言
- C-F04：服务端/API HTTP 授权断言

## C. 迁移实现前置（G2 前必须验证，属 G0 补充风险）

- R-01：单事务内 foreign_keys no-op、无 VerifyTx（提交前校验函数）
- R-02：提交前完整性校验与 schema_meta 更新是否在同一事务
- R-03：进程级崩溃恢复与故障注入证据（真实 kill 迁移进程后重开）
- R-05：停服务/独占窗口前提（WAL 下 BEGIN IMMEDIATE 不挡读连接）
- R-06：allowedSourceExtra 对未知新增列静默放行与冻结输入指纹的不对称
- R-09【提升｜迁移身份不变量，G1 必决】：`rebuildSequences` 用 `max(id)` 重建 sqlite_sequence，丢弃历史最大 ID，破坏 AUTOINCREMENT 不复用语义；`trusted_mapping_audit`（AUTOINCREMENT + source_id + 无 FK + 审计保留）存在 ID 重用导致的身份混淆风险；无回归断言。G1 须冻结 `seq_new >= max(seq_old, max(id)_new)`（空表亦不得省略旧序列值），并增加「删除最大 ID→迁移→新增不复用」及审计表无 ID 重用的测试
- R-11：14 张 source_id 表迁移顺序

## D. 证据不足项

无（本轮 21 项均有结论；无 BLOCKED/INSUFFICIENT_EVIDENCE 项被掩盖）。
