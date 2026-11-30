# 3.5.27 合并审查稿复核记录（第二轮）

> 对已提交 `9af0b71` 的 CONSOLIDATED-AUDIT.md（Blob `23d71fa9…`）的复核记录。**不修改已提交审查稿**，本记录为新产物，位于隔离工作区，未提交未推送。
> 治理状态不变：DEC-003 OPEN、DEC-010 OPEN、G1-5 BLOCKED、G1 未 PASS、无 G2 或生产实现授权。

## 1. 复核结论
审查稿可作为下一轮审计底稿；其中"实测"统计未经语义级核验，不能直接作为设计冻结依据。用户指出三项审计质量问题，逐项核对全部成立。

## 2. 三项审计质量问题（已核对成立）

### 2.1 R-09 新增表清单存在方案混淆
- 审查稿 §2.1 原文："D2:190 还需加 B 方案新表 `logical_nodes`/`source_endpoints`"——**不准确**。
- 实证（decision-register.md:95）：DEC-001 已批准 A——保留 `sources.id` 为 Logical Node、新增 `source_endpoints`；不采用 B（不新增 `logical_nodes`）。
- 纠正：
  - `logical_nodes`：B 方案表，**不得进入当前 A 方案的无条件实施清单**；
  - `source_endpoints`：A 方案表，须纳入设计核查，但是否 AUTOINCREMENT 取决于最终 DDL，不能并列称为"B 方案新表"。
  - `tokens`：漏列是事实，但须拆成两问——(a) 全库 AUTOINCREMENT 表清单是否完整（实测 12 张含 tokens）；(b) R-09 迁移规则是否实际覆盖 tokens。迁移工具无命中既不能证明应迁移，也不能证明无需处理，须回 R-09 原始定义（D2:114/DB-016、计划书 §5.3）确认覆盖范围。
- 处理：列入冻结前阻塞项，不在本轮改审查稿。

### 2.2 Recovery 45 命中不是 45 个独立访问口
- `_audit_access.py` 核心是逐行 `re.search` 文本匹配，`classify()` 按行内关键字判动作，非 Go AST / SQL 语句级分析。
- 限制实证成立：注释行命中、多行 SQL 动作关键字不在表名行、同一 SQL 多命中、命中数≠独立访问口数。
- 结论：45 命中/16 文件只能证明 Recovery 文本引用分布比原报告广，不能作为完整性验收标准。须按真实调用路径、SQL 语句、事务边界做语义级核验（见配套 `RECOVERY-SEMANTIC-AUDIT.md`）。

### 2.3 取证脚本可复现性不足
- `_audit_parse_ddl.py:7`、`_audit_access.py:7,79` 均硬编码 `/opt/data/cache/scratch/3.5.27-review/consolidated-audit` 绝对路径。
- 结论：不是拿到 GitHub 仓库即可独立运行的审计工具；须绑定记录的隔离工作区、原始冻结代码与运行环境才能复现。不影响作为历史证据留档，但审计方法必须明确限定。

## 3. 综合判断（用户结论，原样登记）
| 审查项目 | 结论 |
|---|---|
| 提交与审查稿可读取 | 通过 |
| 14 表 DDL 事实 | 可作核验底稿，解析器仍需人工交叉验证 |
| 9 CASCADE + 5 无 FK | 暂予接受，不能据此冻结目标 Schema |
| Q1 15 处清理结论 | 不撤回 |
| Q2 Recovery 全链路 | 尚未完成语义级访问口闭合 |
| Q3 字段契约 | (a)+kind 技术方向不变 |
| Q3 并发安全 | 仍是冻结前阻塞 |
| R-09 | 需纠正方案混淆并明确覆盖定义 |
| DEC 状态 | 不变 |

## 4. 下一步与边界
- 先落本复核记录 + Recovery 语义级核验报告（本轮完成）。
- 不直接修改合并审查稿、不开始生产实现。
- 后续统一矩阵须继续保持四类分开：当前 DDL 事实 / 已批准身份归属 / 技术裁决 / 未批准目标 Schema。
- Node×Host 粒度（source_host_caps/source_realm_policy/trusted_source_mappings）不等于其 Endpoint 相关行为已裁决；Q2 Recovery 的 Endpoint×Host 不自动推导其它共享能力表改 Endpoint×Host。
