# 3.5.27 只读整合审计：Q1/Q2/Q3 合并审查稿与 14 表证据矩阵

> 性质：设计审计与文档一致性审查的只读产物，依用户 2026-11-30 授权在隔离工作区生成。**不提交、不推送、不改三份状态文件/decision-register、不改生产代码/Schema/数据库、不升级 DEC 状态、不推进 G1 PASS/G2。**
> 冻结基线：代码 `7a3985ca`、任务书 commit `1f72046f`/blob `317d566b`、活动分支 HEAD `a920cb1`。所有代码事实用表名在 `canonical.sql` 定位实测，非照抄报告行号。
> 结论定位：**技术裁决 ≠ DEC 批准**。DEC-003 OPEN（暂缓）、DEC-010 OPEN、G1-5 BLOCKED、G1 未 PASS、无 G2 授权。

## 0. 审查范围与方法
- 只读整合：合并 Q1/Q2/Q3 三项技术裁决，逐项标记「已批准 / 技术裁决 / 仍开放 / 存在冲突 / 证据不足」。
- 逐表核验：14 张 `source_id` 表（D2 §3.3 + 任务书 §9.7 为基准），检 DDL/PK/FK/归属/迁移映射/读写入口/删除入口/并发保护/测试覆盖，每条带代码或文档锚点。
- 跨模块：Node/Endpoint/Host 三粒度是否混用；Q1 15 处跨 Endpoint 清理；Q2 Recovery 迁移/调度/退避/写回；Q3 别名解析原始 Endpoint 身份。
- 跨文档：D1/D2/D3、任务书、cross-module-contracts、DEC 登记间的字段名/表名/SQL/生命周期术语/决策状态一致性。
- 取证脚本：`_audit_parse_ddl.py`（DDL 实测）、`_audit_access.py`（全仓访问口统计），均在隔离工作区，输出 `_audit_access.json`。

## 1. 合并裁决总表（五分类）

| 项 | 用户裁决 | 分类 | 对 DEC-003 的影响 |
|---|---|---|---|
| DEC-001/002/008/009 | 已 APPROVED（commit a920cb1） | 已批准 | 不重开；后续文档须与此一致 |
| Q1-1 source_health/scope 归属 Endpoint | 采纳 | 技术裁决 | 待 DEC-003 批准 |
| Q1-2 archive 选 A（旧 PK 永久保留） | 采纳 | 技术裁决 | 待 DEC-003 批准；D2:81 冲突需修订 |
| Q1-3 停删 archive | 采纳 | 技术裁决 | 待 DEC-003；不改生产写入路径 |
| Q1-4 breaker 无 FK+显式清理、ClearBreakerStates 入退役事务 | 采纳 | 技术裁决 | 待 DEC-003；接口须改 Endpoint 级 |
| Q1-5 scope 显式删除、15 处跨 Endpoint 清理 | 采纳 | 技术裁决 | 待 DEC-003；并发票据归 DEC-004/005 |
| Q2 recovery Endpoint×Host + 四链路 | 采纳 | 技术裁决 | 待 DEC-003；D1/D2 Node×Host 提案未批 |
| Q3-1 (a)+kind 受控枚举 | 采纳 | 技术裁决 | 待 DEC-003；D1:67/D2:54/162–166 须统一 |
| Q3-2 identity_alias概念/source_id_aliases表 | 采纳 | 技术裁决 | 概念名≠已批表名 |
| Q3-3 old_id 单列主键/一ID一行/无AUTOINCREMENT/WITHOUT ROWID或严格写入 | 采纳 | 技术裁决 | 待 DEC-003；old_id=new_node_id 不变量 |
| Q3-4 只读解析/先Node后Endpoint/失败关闭/禁回落sources | 采纳 | 技术裁决 | F5 store.go:446 属 D1/D8 缺口 |
| Q3-5 退役保留原Endpoint映射/不转同Node新Endpoint | 采纳 | 冻结技术原则 | 待 DEC-003 |
| Q3-6 新建Endpoint不建别名 | 采纳 | 技术裁决 | 待 DEC-003 |
| Q3-7 301/410 不裁决，修 D8:170 | 保留开放 | 仍开放 | DEC-002 已批四角色≠HTTP响应语义 |
| Q3-8 FK删除策略/别名物理保留 | 保留开放 | 仍开放 | DEC-009 排除物理清理 |
| Q3-9 并发解析安全（线性化+旧票据失效） | 冻结前阻塞 | 仍开放/阻塞 | 依赖 DEC-004/005 票据 |
| Q1 并发票据结构 | 依赖 DEC-004/005 | 仍开放/阻塞 | 不提前冻结 |
| Q1 Node聚合健康算法 | 依赖 DEC-010 | 仍开放/阻塞 | 不提前冻结 |
| Q2 Host capabilities 归属 | 未决 | 仍开放 | 进入 Q1 联合评审 |
| F3 kind='initial' 被 D2:162 依赖 | 实证成立 | 冲突(须修订) | (a) 无 kind 将丢迁移分支依据 |
| F4 D8:170 固定410 vs 301/410二选一 | 实证成立 | 冲突(须修订) | 需改条件描述 |
| F5 store.go:446 单行QueryRow vs 候选集合 | 实证成立 | 证据不足(实现缺口) | 归 D1/D8，不属 Q3 |

## 2. 14 表逐表核验矩阵（DDL 实测 + 归属/冲突/待裁决）

| # | 表 | DDL行 | 现PK | FK/ON DELETE | 需endpoint_id | 业务归属 | 分类/待裁决 |
|---|---|---|---|---|---|---|---|
| source_realm_policy | 64 | (source_id,host) | CASCADE→sources(id) | 否(D2:71共用一行) | Node×Host(信任) | Node×Host授权已批(DEC-002四角色中的信任=Node×Host)；Endpoint归属细节仍OPEN |
| source_host_caps | 77 | (source_id,host) | CASCADE→sources(id) | 否(共用一行) | Node×Host(共享能力/待裁决) | Node×Host授权已批(DEC-002四角色中的信任=Node×Host)；Endpoint归属细节仍OPEN |
| trusted_source_mappings | 96 | (registry_host,source_id) | CASCADE→sources(id) | 否 | Node×Host(信任) | Node×Host授权已批(DEC-002四角色中的信任=Node×Host)；Endpoint归属细节仍OPEN |
| trusted_mapping_audit | 117 | id AUTOINCREMENT | 无FK | 可选 | 历史/审计 | 技术裁决(只增不改+legacy保留)；endpoint_id可选待DEC-003 |
| checks | 173 | id AUTOINCREMENT | CASCADE→sources(id) | 是(R1-06) | Endpoint历史 | 技术裁决(R1-06必填endpoint_id)；DEC-003 OPEN |
| proxy_speed | 192 | id AUTOINCREMENT | CASCADE→sources(id) | 是(候选) | Endpoint指标 | 部分技术裁决(Endpoint指标)；需endpoint_id候选待DEC-003 |
| live_speed | 201 | id AUTOINCREMENT | CASCADE→sources(id) | 是(候选) | Endpoint指标 | 部分技术裁决(Endpoint指标)；需endpoint_id候选待DEC-003 |
| source_events | 247 | id AUTOINCREMENT | 无FK | 可选 | 历史/事件 | 技术裁决(只增不改+legacy保留)；endpoint_id可选待DEC-003 |
| source_health | 258 | (source_id,family) | CASCADE→sources(id) | 是(候选) | Endpoint健康状态 | 技术裁决(Q1 Endpoint归属)；DEC-003 OPEN |
| source_health_archive | 267 | (source_id,family,batch) | 无FK | 是(候选) | 永久历史归档 | 技术裁决(Q1选A保留旧PK)；DEC-003 OPEN |
| source_health_scope | 278 | (source_id,family,scope,gen) | CASCADE→sources(id) | 是(候选) | Endpoint×Scope×Host代次 | 技术裁决(Q1 Endpoint归属)；DEC-003 OPEN |
| registry_host_recovery | 289 | (source_id,family,scope) | CASCADE→sources(id) | 否(Host级) | Endpoint×Host(技术裁决) | 技术裁决(Q2 Endpoint×Host)；DEC-003 OPEN |
| blob_integrity_failures | 326 | id AUTOINCREMENT | 无FK(source_id可NULL) | 可选 | 历史/诊断 | 技术裁决(只增不改+legacy保留)；endpoint_id可选待DEC-003 |
| breaker_state | 381 | (source_id,kind) | 无FK | 是(候选) | Endpoint活动熔断状态 | 技术裁决(Q1 Endpoint归属)；DEC-003 OPEN |

### 2.1 实测校验结论
- 14 表计数与 D2 §3.3 / 任务书 §9.7 一致：**9 CASCADE + 5 无 FK**。
- `source_id_aliases` / `identity_alias` 在 `canonical.sql` **0 命中**——纯设计对象。
- **R-09 覆盖缺口（新发现）**：实测全库 12 张 AUTOINCREMENT 表：`sources`、`trusted_mapping_audit`、`trusted_replica_audit`、`checks`、`proxy_speed`、`live_speed`、`tokens`、`source_events`、`blob_integrity_failures`、`source_groups`、`audit`、`trusted_relays`。D2:190「覆盖全部」清单列 14 项，**漏 `tokens`**（canonical.sql:210，且 `cmd/db-migrate/main.go` 无 tokens 命中）；末项 `source_id_aliases` 按 Q3-3 裁决已不用 AUTOINCREMENT，须移除。D2:190 还需加 B 方案新表 `logical_nodes`/`source_endpoints`。这是「覆盖全部 AUTOINCREMENT 表」声明与清单不一致的证据缺口，列为**冲突(须修订)**。
- 逐表访问口实测（排除 `_test.go`/docs）：`registry_host_recovery` 45 命中/16 文件（远超 Q2 报告子集，印证「14 函数/18 写删非完整清单」）；`source_host_caps` 73/14；`source_health_scope` 19/9；`breaker_state` 8/4；`source_health_archive` 3/2（INSERT=0，仅 1 DELETE，印证「无生产写入路径」）。完整清单见 `_audit_access.json`。

## 3. 跨模块契约核验
1. **三粒度是否混用**：已批准 DEC-002 信任=`(node_id,host)`；Q2 裁决 recovery=Endpoint×Host；`source_host_caps` 归属用户明确「保留未决」。矩阵中 #1/#2/#3 标 Node×Host、#12 标 Endpoint×Host 属不同粒度有意设计（任务书 §0.2/§5.3），但 D2 §3.3 #12 仍写 Node×Host（PROPOSED）、D1 §3.1 同——**未批准提案与目标裁决冲突**，列为文档修订项。
2. **Q1 15 处跨 Endpoint 清理**：实测裸 `source_id` 删除路径分布：`hostcaps.go` 4 处、`policy.go` 1 处、`host.go` 3 处（scope 侧）+ `hostcaps.go` 4 处、`policy.go` 1 处、`host.go` 1/`store.go` 2 处（health 侧）。用户汇总口径「15 处（9+2+4）」与实测逐路径的口径维度不同（报告按 INSERT/DELETE/SELECT 分类，本审计按 DELETE 语句+source_id 同现统计）；**结论一致：全部须改 endpoint_id 限定**，口径差异仅汇总方式，不影响裁决。
3. **Q2 Recovery 四链路**：`ListDueHostProbes`（hostprobe.go/host.go/recovery_expire.go）、`BumpHostGen`（host.go）、`CommitHostProbe`（commit.go 等 5 文件）、互斥/退避（jobKey 3 处在 hostprobe.go，`host|sourceID` 键）。实测 45 命中/16 文件，**完整改造面大于已列链路**，须按全仓访问口闭合，不能只改主键。
4. **Q3 别名原始 Endpoint 身份**：`source_id_aliases` 冻结代码 0 命中；Q3-5 冻结「退役保留原映射、不转同 Node 新 Endpoint」；F5 store.go:446 ByURL 单行返回属独立 D1/D8 缺口。

## 4. 跨文档一致性检查
| 检查项 | 结论 | 锚点 |
|---|---|---|
| 字段名两套（a）vs（b） | 冲突：任务书 L1765/cross-module L11/66 用(a)；D1:67/D2:54 用(b)；须按 Q3-1 统一 (a)+kind | 任务书:1765, D1:67, D2:54 |
| kind='initial' 依赖 | 冲突：D2:162-166 依赖 kind，采纳(a) 若不补 kind 则回填无依据 | D2:162-166 |
| D8:170 固定410 | 冲突：与 D8 L57/86/273「301/410二选一」互斥 | D8:57/86/170/273 |
| recovery 归属 | 冲突：D1 §3.1/D2 §3.3 #12 Node×Host(PROPOSED) vs Q2 Endpoint×Host 裁决 | D1:§3.1, D2:§3.3#12 |
| archive PK | 冲突：D2:81 `(endpoint_id,family,batch)` vs Q1-2 选A `(legacy_source_id,family,batch)` | D2:81, 任务书:§9.7 |
| R-09 清单 | 冲突：D2:190 漏 tokens、含已裁决不用AUTOINCREMENT的 source_id_aliases | D2:190, canonical.sql:210 |
| DEC-002 状态措辞 | 注意：Q3 报告称「301/410 属 DEC-002 OPEN」不改变 DEC-002 已批四角色事实 | decision-register:103-105 |
| 状态文件三份 | 保持原样（未提交工作树修改），本审查未触碰 | — |

## 5. 未决事项清单（冻结前阻塞，只记录不裁决）
1. **Q3 字段契约**：(a)+kind 受控枚举；D1:67/D2:54/D2:162-166 统一；reason 不替代 kind。
2. **Q3 并发安全**：补 4 类验收场景（解析先于退役/退役先于解析/交错代次冲突/A退役后旧票据写回），线性化点+旧票据校验；依赖 DEC-004/005 票据（冻结代码无 node_gen/endpoint_gen，不得写成现状）。
3. **Q3 物理删除**：FK 策略 RESTRICT/SET NULL/NO ACTION/CASCADE 仍开放；别名物理保留策略仍开放。
4. **Q3 HTTP 兼容**：301/410 不裁决；修 D8:170 为条件描述。
5. **Q1 并发票据**：依赖 DEC-004/005 双层身份票据。
6. **Q1 Node 聚合健康**：依赖 DEC-010。
7. **Q2 Recovery**：Endpoint×Host 归属、迁移、调度、退避、写回须在 14 表矩阵完整闭合（实测 45 命中/16 文件）。
8. **Q2 Host capabilities 归属**：保留未决，进入 Q1 联合评审。
9. **R-09 覆盖清单**：补 tokens、移除 source_id_aliases（若确认不用 AUTOINCREMENT）、加 B 新表；「覆盖全部」声明与清单不一致须修订。
10. **F5 ByURL**：store.go:446 单行返回 vs 候选集合，归 D1/D8 实现缺口。

## 6. 治理状态（审查前后不变）
DEC-003 OPEN（暂缓）、DEC-010 OPEN、DEC-001/002/008/009 APPROVED、G1-5 BLOCKED、G1 未 PASS、无 G2 授权。三份未提交状态文件保持原样；未改 decision-register；未提交/推送；未改生产代码/Schema/数据库。

## 7. 边界声明
本稿为只读整合审计产物，所有结论来自冻结基线的代码实测与文档锚点；技术裁决为项目所有者已给的方向，非 DEC 批准；任何需要改变设计语义处只记录阻塞，不自行裁决或改文件。
