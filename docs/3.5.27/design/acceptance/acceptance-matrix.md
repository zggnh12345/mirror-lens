# 3.5.27 验收测试矩阵（G1-4，PROPOSED）

- 性质：G1-4 验收规格。所有 DEC 保持 OPEN；本矩阵不裁定方案、不批准、不执行。

## 1. 验收目标与原则

- 每条关键规则有对应验收用例（规则编号 → 用例编号 → 通过条件）。
- 失败注入用例必须能独立判定，不依赖"当前测试全绿"。
- 参数化覆盖 OPEN 决策分支（如 DEC-010 三分支），不自选单一分支。

## 2. 规则→用例映射

| 规则编号 | 用例编号 | 验证内容 | 通过条件 |
| --- | --- | --- | --- |
| DM-002 / CC-003 | ACC-001 | 一 Node 一票、按 Node 去重 | 同 Node 双 Endpoint 结果归并后只计 1 票 |
| CC-004 / CO-011 | ACC-002 | 一次性提交权 | 同票据第二次 `committed=false`、`fn calls=1` |
| CO-001/003/005 | ACC-003 | 分母冻结不缩小 | 参与集合中途失效，分母仍为 `roundBegin` 冻结值 |
| DB-013 | ACC-004 | 单轨单库单事务 | 迁移全程仅 1 个事务，无 staging/ATTACH/中间态 |
| DB-016 / R-09 | ACC-005 | 序列精确等式 | 全部 AUTOINCREMENT 表读回 `seq_new=max(seq_old,max(id)_new)` |
| DM-015 | ACC-006 | 投影列不权威写回 | 迁移后 status/trusted 由聚合重算，非旧值复制 |
| SM-003 / CC-006 | ACC-007 | 双层代次不可互替 | 改 Endpoint 不推进 Node gen；旧 gen 票据被拒 |
| SC-002 | ACC-008 | 凭据不复用 | Endpoint A→B 切换不携带 A 的凭据 |
| CA-001/002 | ACC-009 | 缓存/`.part` 隔离 | 缓存键不含身份、切换丢弃 `.part` |
| API-001/002 | ACC-010 | 双身份与状态来源唯一 | Node/Endpoint 双资源可解析，生命周期态≠健康态 |

## 3. G1 PASS 硬性标准核对（计划书 §9）

§9 共 16 条：G0 21 项均有关闭处理 → 见 decision-register §2；三个 P0 联合方案 → 见 cross-module-contracts §3；R-09 精确等式 → ACC-005；其余各专项规则 → ACC-001~010。**全部满足是 G1-5 的硬门禁，但 DEC 未 APPROVED 仍阻断 G1-5。**

## 4. 状态声明

PROPOSED 层，不批准任何 DEC。端到端断言由实施阶段执行，本矩阵只定义判定标准。
