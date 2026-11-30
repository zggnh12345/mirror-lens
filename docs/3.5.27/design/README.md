# Mirror Lens 3.5.27 G1 设计输入包

> **当前阶段事实看这里**：本目录 `G1-DELIVERY-REPORT.md` —— NC-001 + G1-0~G1-5 的整合结论、BLOCKED 原因与待所有者拍板项。

## 0. 权威层级与分支治理（任务书为唯一流程入口）

- **唯一规范依据**：分支 `docs/3.5.27-unattended-delivery` 的 `docs/3.5.27-unattended-delivery.md`。流程、授权、阶段门禁均以其为准；未经明确授权不修改。
- **当前阶段事实**：本目录 `G1-DELIVERY-REPORT.md`。阶段报告、设计文档、审查证据都是任务书的交付物，不另行定义阶段状态或授权规则。
- **唯一动态任务状态登记处**：`docs/evidence/3.5.27/g1-execution-state.md`（任务书 §21.6）。README、交付报告、任务登记只做索引与结果记录，不维护第二套状态视图。
- **三条长期分支**（远端已收敛，不再新增）：

  | 分支 | 职责 | 管理原则 |
  | --- | --- | --- |
  | `docs/3.5.27-unattended-delivery` | 任务书、总流程、授权、阶段门禁 | 规范基线，未经明确授权不修改 |
  | `docs/3.5.27-review-evidence` | G0 原始证据及审查记录 | 归档保留，不承载 G1 后续开发 |
  | `docs/3.5.27-g1-planning` | G1 全部设计、审查、验收、交付报告 | 当前唯一活动工作分支 |

- 不再为每个阶段新建长期分支；G1-2~G1-5 均在本活动分支内按提交与目录隔离。
- Agent worktree 仅作临时执行隔离；完成后产物与原始提交 SHA 登记到执行状态文件。
- 不把 G1 设计分支合并进 main（G1 仍是设计阶段，DEC 未批准，G1-5 BLOCKED）。

- 性质：G1-0 规定的设计输入包索引（计划书 §7 G1-0 输出之一）。
- 边界：G1-2~G1-4 门禁 PASS，G1-5 BLOCKED，G1 未 PASS；DEC-001~011 全 OPEN；生产代码/Schema/数据库/部署未改。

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
├── G1-DELIVERY-REPORT.md       当前阶段事实汇总（先看这个）
├── G1-EXECUTION-PLAN.md        G1 执行规则（阶段/分工/模板/编号/决策状态机/门禁/PASS）
├── G1-0-READINESS-REPORT.md    G1-0 准备核验报告（PASS）
├── README.md                   本文件：设计输入包索引
├── terminology.md              术语表（只定义术语，不裁定 OPEN 决策）
├── decision-register.md        决策台账（DEC-001~011 全 OPEN + 21 项五字段追踪）
├── G1-TASK-REGISTRY.md         任务 ID 静态定义（G1-0 产物）；动态状态见 g1-execution-state.md
├── evidence/source-anchors.md  G0 问题→代码锚点索引
├── target-design.md            G1-2 初稿（D1~D8 导航，全 DEC OPEN；G1-5 BLOCKED，终稿未生成）
├── D1-node-endpoint-model.md   DM-xxx   Node/Endpoint 四层模型
├── D2-database-schema-migration.md DB-xxx 单轨单事务迁移 + R-09
├── D3-lifecycle-state-machine.md SM-xxx 生命周期与状态机
├── D4-concurrency-round-commit.md CC-xxx 并发/Round/一次性提交权
├── D5-consensus-health-aggregation.md CO-xxx 共识分母/双层健康
├── D6-security-auth-realm.md   SC-xxx   安全/凭据/Realm 隔离
├── D7-cache-proxy-protocol.md  CA-xxx   缓存/续传/协议
├── D8-api-web-observability.md API-xxx  API/Web/观测
├── cross-module-contracts.md   G1-3 跨模块统一契约（三 P0 联合方案）
├── acceptance/                 G1-4 五份验收规格
│   ├── acceptance-matrix.md      规则→用例映射 + §9 核对
│   ├── concurrency-counterexamples.md  并发反例六要素
│   ├── migration-failure-matrix.md     迁移失败注入 6 项
│   ├── security-test-matrix.md         安全 6 项
│   └── compatibility-matrix.md         兼容性 6 项
└── review/                     architecture-review（G1-1 PASS）、cross-module-review（G1-3）、G1-5-gate-blocked
```

独立设计复核报告按冻结任务书 §24.6.6 交付于 `docs/evidence/3.5.27/independent-design-review.md`（G1-4 补做，五项检查 PASS）。

## 4. 当前阶段边界（以 G1-DELIVERY-REPORT 为准）

| 阶段 | 结果 |
| --- | --- |
| G1-0 准备核验 | PASS（用户裁定） |
| G1-1 架构方案比较 | PASS（用户裁定，报告 `d818a04`） |
| NC-001 规范统一 | CLOSED（`cd9a6fc`，计划书 §5.3 精确等式） |
| G1-2 专项设计 | 门禁 PASS（D1~D8 + target-design 初稿） |
| G1-3 跨专项联合审查 | 门禁 PASS（三 P0 统一方案 + cross-module-contracts） |
| G1-4 反例验收规格 | 门禁 PASS（acceptance 五份 + §24.6.6 五项复核） |
| G1-5 冻结设计 | **BLOCKED**（进入条件"所有决策 APPROVED"不满足，DEC 全 OPEN；见 `review/G1-5-gate-blocked.md`） |

- G1 整体：未 PASS。解除 BLOCKED 需项目所有者逐项批准 DEC-001~011（指定 DEC ID 与方案版本）；详见 `G1-DELIVERY-REPORT.md` §6。
- DEC-001~011：全 OPEN，未经 REVIEWED，未获批准。
- 生产代码 / Schema / 数据库 / 部署：未修改；main 停在 `7a3985ca`。
- G1 PASS 不构成 G2 授权；启动任何 G2 实施须另行单独授权。
