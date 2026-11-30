# 3.5.27 G1 无人值守执行状态（主控登记，任务书 §21.6）

- RUN_ID: run-3.5.27-g1-20261130T000000Z-cd9a6fc
- 登记时间: 2026-11-30（CST）
- 授权来源: 用户消息「两项授权明确如下」（授权 A NC-001 规范统一 + 授权 B G1-1~G1-5 连续无人值守执行）
- TASKBOOK_COMMIT_SHA: 1f72046f272b85e3551765f6a9647d6756d9ab18
- TASKBOOK_BLOB_SHA: 317d566b3aede8eea37b324cdc3bd71c509abb3d
- CODE_BASE_SHA: 7a3985cae60f6a3ff9374d0ddcc32224c007e88a
- G1 分支起点（授权 A 完成后）: cd9a6fc2117dc20cc8841a0740dee4a606aacb4b
- 当前阶段: G1-5 BLOCKED（进入条件不满足：DEC 全 OPEN，APPROVED 仅项目所有者可授予）
- 版本常量校验: 三个 worktree 均 internal/version/version.go = 3.5.26（与冻结基线一致）
- 代码差异校验: git diff 7a3985ca..cd9a6fc -- cmd internal go.mod go.sum 为空（G1 分支仅文档变更）

## 任务登记（§21.6 唯一任务 ID + 状态机 PENDING/RUNNING/BLOCKED/DONE）

| 任务 ID | Agent | worktree 路径 | 分支 | 负责产物 | HEAD（登记时） | 工作树 | 三 SHA 已核验 | 状态 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| G1-2-A | A | /opt/data/cache/scratch/3.5.27-review/wt-g1-a | g1-work-a | D1, D2 | cd9a6fc | 干净 | 是 | DONE |
| G1-2-B | B | /opt/data/cache/scratch/3.5.27-review/wt-g1-b | g1-work-b | D3, D4, D5 | cd9a6fc | 干净 | 是 | DONE |
| G1-2-C | C | /opt/data/cache/scratch/3.5.27-review/wt-g1-c | g1-work-c | D6, D7, D8 | cd9a6fc | 干净 | 是 | DONE |
| G1-3 | 主控 | 主工作树（集成） | docs/3.5.27-g1-planning | cross-module-contracts, cross-module-review, 三 P0 联合方案 | a1c57fb | 干净 | 是 | DONE |
| G1-4 | 主控 | 主工作树（集成） | docs/3.5.27-g1-planning | acceptance/* 五份 + independent-design-review | c54191b | 干净 | 是 | DONE |
| G1-5 | 主控 | 主工作树（集成） | docs/3.5.27-g1-planning | target-design 终稿, freeze-record, design-validation | c44cbfd | 干净 | 是 | BLOCKED |

> 三个 Agent worktree（wt-g1-a/b/c）及本地分支引用 g1-work-a/b/c 均为临时执行隔离，已清理；原始提交为孤儿提交，内容已并入 `55308c4`。远端无 g1-work 前缀分支。

## 独立性声明

三个 Agent 为不同执行进程与独立 worktree、证据隔离；使用同一基础模型，属流程隔离而非模型独立，不宣称不同模型交叉验证或独立人员保证（任务书 §21.3、G1 计划书 §6.1）。

## 停止条件检查（任务书 §20，进入每阶段前逐条核对）

- G0 干净审计 worktree / HEAD 与冻结 SHA / 工作树空：G0 阶段历史已通过；本轮 G1 设计 worktree 新建且干净。**不触碰 wt-A/wt-B/wt-C/wt-G0/wt-g0-***。
- A/B 比较预绑定（§20 第 30 项）：G1-1 architecture-review 已中立通过用户复核；授权 A 仅改 NC-001 规范，未改比较结论。
- 授权边界（§20 第 20 项）：授权 B 明确禁止推进 DEC 到 APPROVED、禁止改生产代码/Schema/数据库、禁止合并 main/部署。
- 其余 §20 第 1–39 项：随 G1-3/G1-4 联合评审逐项核对后再判，不在本登记中预判通过。

## 已知结构性门禁（先登记，不预判）

G1 计划书 §7 G1-5 进入条件 = 「所有决策 APPROVED；无未处理 P0/P1；§9 PASS 全部满足」，§9 第 16 条 = 「所有决策均为 APPROVED」。授权 B 明确「DEC-001~011 只能推进至 REVIEWED；每项仍须由项目所有者明确批准后才能进入 APPROVED；不得推定批准」。因此在 DEC 未经项目所有者逐项批准前，G1-5 的进入条件必然不满足 —— 这将按 §21.6 置为 BLOCKED 并保留证据，不伪造通过、不绕过门禁。这不是执行失败，而是授权边界与冻结门禁的如实交汇点。

## 恢复协议（§21.6）

若主控中断/重启：先核对本文件、三个 worktree 的 HEAD 与工作树状态、三 SHA，再决定任务去向；RUNNING 但无完成证据 → BLOCKED（记录原因），不猜测续跑、不覆盖已有证据；DONE 且证据完整不得无理由重跑；恢复后重验三 SHA 与工作树完整性。所有状态变更追加到本文件，保留审计记录。
