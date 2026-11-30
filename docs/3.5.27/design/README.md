# Mirror Lens 3.5.27 G1 设计输入包

> **总报告（先看这个）**：本目录 `G1-DELIVERY-REPORT.md` —— NC-001 + G1-0~G1-5 连续执行的整合结论、各阶段结果、BLOCKED 原因与待所有者拍板项。

- 性质：G1-0 规定的设计输入包索引（计划书 §7 G1-0 输出之一）。
- 边界：本目录含 G1 执行规则、G1-0/G1-1 产物与 G1-2 专项设计；D1~D8 已由三 Agent 产出（PROPOSED），G1-3 联合评审、G1-4 反例验收、G1-5 冻结尚未完成；所有 DEC 仍 OPEN，未裁定。

## 1. 冻结输入（唯一基线，不得沿用旧 SHA）

| 项目 | SHA |
| --- | --- |
| 任务书 commit | `1f72046f272b85e3551765f6a9647d6756d9ab18` |
| 任务书 Blob | `317d566b3aede8eea37b324cdc3bd71c509abb3d` |
| 代码基线 | `7a3985cae60f6a3ff9374d0ddcc32224c007e88a` |
| G1 执行计划书 | 以本分支 `docs/3.5.27/design/G1-EXECUTION-PLAN.md` 当前 HEAD 版本为准（NC-001 统一后计划书已修订，不再写死旧 blob；旧绑定值 `158ee57f…` 已失效） |

任务书若发生任何变化，G1 须按任务书 §21.2 重新确认版本，旧设计结论不得自动适配新版本。

## 2. G0 证据入口

位于 `docs/evidence/3.5.27/g0/`（G0 PASS 交付，16 份文件，本分支可见）：

- 总报告：`G0-REPORT.md`；21 项核验矩阵：`VERIFY-MATRIX.md`；未决事项：`OPEN-ITEMS.md`；核验清单：`VERIFY-CHECKLIST.md`；证据索引：`EVIDENCE-INDEX.md`
- 分线取证：`a-p0.md`（P0 深挖）、`a-rest.md`（A 线其余）、`b.md`（并发）、`c.md`（安全与协议）
- 测试与探针：`test-run3.log`（7 核心包全绿）、`probe-rerun.log`、`g0_probe_test.go`、`g0_overlay.json`、`g0_overlay_container.json`

21 项 G0 问题到报告/代码锚点的映射见本目录 `evidence/source-anchors.md`。三线审查证据见 `docs/evidence/3.5.27/review/`。

## 3. 设计文件结构

```
docs/3.5.27/design/
├── G1-EXECUTION-PLAN.md        G1 执行规则（阶段/分工/模板/编号/决策状态机/门禁/PASS）
├── G1-0-READINESS-REPORT.md    G1-0 准备核验报告
├── README.md                   本文件：设计输入包索引
├── terminology.md              术语表（只定义术语，不裁定 OPEN 决策）
├── decision-register.md        决策台账（DEC-001~011 全 OPEN + 21 项五字段追踪）
├── G1-TASK-REGISTRY.md         任务登记（A/B/C 全 PENDING，未建 worktree）
├── evidence/source-anchors.md  G0 问题→代码锚点索引
├── target-design.md            G1-2 初稿（D1~D8 导航，全 DEC OPEN，待 G1-5 冻结）
├── D1-node-endpoint-model.md   DM-xxx   Node/Endpoint 四层模型
├── D2-database-schema-migration.md DB-xxx 单轨单事务迁移 + R-09
├── D3-lifecycle-state-machine.md SM-xxx 生命周期与状态机
├── D4-concurrency-round-commit.md CC-xxx 并发/Round/一次性提交权
├── D5-consensus-health-aggregation.md CO-xxx 共识分母/双层健康
├── D6-security-auth-realm.md   SC-xxx   安全/凭据/Realm 隔离
├── D7-cache-proxy-protocol.md  CA-xxx   缓存/续传/协议
├── D8-api-web-observability.md API-xxx  API/Web/观测
├── cross-module-contracts.md     G1-3 跨模块统一契约（三 P0 联合方案）
├── acceptance/                 G1-4 五份验收规格
│   ├── acceptance-matrix.md      规则→用例映射 + §9 核对
│   ├── concurrency-counterexamples.md  并发反例六要素
│   ├── migration-failure-matrix.md     迁移失败注入 6 项
│   ├── security-test-matrix.md         安全 6 项
│   └── compatibility-matrix.md         兼容性 6 项
└── review/                     G1-1、G1-3 联合审查、G1-5-gate-blocked 已产出；G1-5 冻结未生成
```

独立设计复核报告按冻结任务书 §24.6.6 交付于 `docs/evidence/3.5.27/independent-design-review.md`（G1-4 补做，G1 PASS 必要交付物）。

## 4. 当前阶段边界（G1-2 完成后）

- G1-0 准备核验：PASS（用户裁定）；G1-1 架构比较：PASS（用户裁定，报告 `d818a04`）。
- NC-001 规范统一：CLOSED（`cd9a6fc`，计划书 §5.3 精确等式）。
- G1-2 专项设计：三 Agent 已产出 D1~D8 + target-design 初稿（PROPOSED），主控合并并统一 decision-register；待 G1-3 联合评审。
- G1-3 跨专项联合审查：三 P0 统一方案 + cross-module-contracts + 联合审查报告已产出，门禁 PASS；待 G1-4。
- G1-4 反例验收规格 + 独立设计复核报告（§24.6.6 五项）：已产出，门禁 PASS；待 G1-5。
- G1-5：BLOCKED（进入条件"所有决策 APPROVED"不满足，DEC 全 OPEN；见 review/G1-5-gate-blocked.md）。
- G1 整体：未 PASS；解除需项目所有者逐项批准 DEC-001~011。
- OPEN 决策：DEC-001~011 全部 OPEN，未裁定。
- 生产代码 / Schema / 数据库 / 部署：未修改。

G1 PASS 不构成 G2 授权；启动任何 G2 实施须另行单独授权。
