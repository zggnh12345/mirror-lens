# Mirror Lens 3.5.27 G1 设计输入包

- 性质：G1-0 规定的设计输入包索引（计划书 §7 G1-0 输出之一）。
- 边界：本目录当前只含 G1 执行规则与 G1-0 准备产物；D1~D8 及验收规格尚未创建，OPEN 决策尚未裁定，G1 设计 Agent 未启动。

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
├── target-design.md            待 G1-2/G1-5 产出
├── D1..D8                      待 G1-2 产出
├── acceptance/                 待 G1-4 产出
└── review/                     待 G1-1/3/4/5 产出
```

独立设计复核报告按冻结任务书 §24.6.6 交付于 `docs/evidence/3.5.27/independent-design-review.md`（G1-4 补做，G1 PASS 必要交付物）。

## 4. 当前阶段边界

- G1 执行计划书修订：已完成并推送（`8c917fd4`）
- G1-0 准备核验：产物已交付，待用户验收
- G1-0 PASS：未宣布
- G1 设计 Agent：未启动、未授权
- OPEN 决策：全部 OPEN，未裁定
- 生产代码 / Schema / 数据库：未修改

本输入包不构成 G1 启动授权；启动 G1 设计 Agent 须另行单独授权。
