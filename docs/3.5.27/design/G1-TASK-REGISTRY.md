# G1 设计任务登记（G1-0 初始化，全部 PENDING）

- 性质：任务登记骨架，未派发、未建 worktree、未启动任何 Agent。
- 字段依据：任务书 §21.6（唯一任务 ID / Agent / worktree / 任务书 commit SHA / 任务书 Blob SHA / 代码基线 SHA / 状态）。
- 状态机（§21.6）：`PENDING` / `RUNNING` / `BLOCKED` / `DONE`。`BLOCKED` 仅表示状态不确定或前置未满足，不等于失败，不得据此直接重派。
- 证据归档：登记信息写独立证据暂存目录，不写入审计 worktree；恢复时先核验证据与 worktree 状态，不直接重派、不覆盖。

冻结基线：commit=`1f72046f272b85e3551765f6a9647d6756d9ab18` blob=`317d566b3aede8eea37b324cdc3bd71c509abb3d` code=`7a3985cae60f6a3ff9374d0ddcc32224c007e88a`

| 任务 ID | Agent | 负责专项 | worktree | 任务书 commit SHA | 任务书 Blob SHA | 代码基线 SHA | 状态 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 3.5.27-G1-A | Agent A（数据模型/Schema/迁移） | D1/D2 | 未创建 | 1f72046f | 317d566b | 7a3985ca | PENDING |
| 3.5.27-G1-B | Agent B（并发/Round/状态机/共识） | D3/D4/D5 | 未创建 | 1f72046f | 317d566b | 7a3985ca | PENDING |
| 3.5.27-G1-C | Agent C（安全/协议/缓存/API/Web） | D6/D7/D8 | 未创建 | 1f72046f | 317d566b | 7a3985ca | PENDING |

独立性要求（计划启动后生效）：执行隔离 + 证据隔离，不宣称模型独立；各 Agent 只提 PROPOSED，无权批准。

停止边界：本登记不授权启动 Agent、不授权 G1/G2、不修改代码/Schema/数据库、不部署。任务启动须另行授权。
