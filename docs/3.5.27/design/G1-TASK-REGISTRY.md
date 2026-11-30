# G1 设计任务登记（任务 ID 静态定义，G1-0 产物）

- 动态任务状态以 `docs/evidence/3.5.27/g1-execution-state.md` 为唯一登记处；本文件只保留任务 ID 定义与 Agent 绑定，不维护第二套时点状态。
- 字段依据：任务书 §21.6（唯一任务 ID / Agent / worktree / 任务书 commit SHA / 任务书 Blob SHA / 代码基线 SHA / 状态）。
- 状态机（§21.6）：`PENDING` / `RUNNING` / `BLOCKED` / `DONE`。`BLOCKED` 仅表示状态不确定或前置未满足，不等于失败，不得据此直接重派。
- 证据归档：登记信息写独立证据暂存目录，不写入审计 worktree；恢复时先核验证据与 worktree 状态，不直接重派、不覆盖。

冻结基线：commit=`1f72046f272b85e3551765f6a9647d6756d9ab18` blob=`317d566b3aede8eea37b324cdc3bd71c509abb3d` code=`7a3985cae60f6a3ff9374d0ddcc32224c007e88a`

| 任务 ID | Agent | 负责专项 | worktree | 任务书 commit SHA | 任务书 Blob SHA | 代码基线 SHA | 状态 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 3.5.27-G1-A | Agent A（数据模型/Schema/迁移） | D1/D2 | wt-g1-a → 已归档 | 1f72046f | 317d566b | 7a3985ca | DONE (commit 9c3efe4) |
| 3.5.27-G1-B | Agent B（并发/Round/状态机/共识） | D3/D4/D5 | wt-g1-b → 已归档 | 1f72046f | 317d566b | 7a3985ca | DONE (commit 59bac1d) |
| 3.5.27-G1-C | Agent C（安全/协议/缓存/API/Web） | D6/D7/D8 | wt-g1-c → 已归档 | 1f72046f | 317d566b | 7a3985ca | DONE (commit baf5058) |

独立性：三个 Agent 为不同执行进程与独立 worktree、证据隔离；使用同一基础模型，属流程隔离而非模型独立。各 Agent 只提 PROPOSED，无权批准。

停止边界：本登记不授权 G1/G2、不修改代码/Schema/数据库、不部署。恢复协议见 docs/evidence/3.5.27/g1-execution-state.md；G1-5 已 BLOCKED（DEC 全 OPEN），见 review/G1-5-gate-blocked.md。
