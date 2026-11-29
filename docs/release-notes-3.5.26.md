# Mirror Lens 3.5.26 发布说明（草稿 — 本地实施中，未发布）

**版本：** 3.5.26
**程序版本：** `internal/version/version.go` 为唯一权威来源，已设为 `3.5.26`。
**Schema：** 不变（Canonical DDL、Schema Version、迁移文件、运行时初始化逻辑均未改；不提供也不需要迁移）。
**发布状态：** 本地实施分支 `feat/3.5.26-maintenance-fix`，**未提交、未推送、未打 Tag、未创建 Release、未部署生产**。
**性质：** 维护修复版本，范围仅 F1–F9；不引入 Multi-Endpoint。

## 本版本变化

- F1/F4/F7：Endpoint 地址变更改为单一 `BEGIN IMMEDIATE` 事务，一次性读权威快照；删全部 Realm policy、按 F7 重置非 Mismatch Host 能力（`registry_prefix=0`）、写审计、删旧 checks 后整笔提交；blocked 保留封禁、archived 拒绝、地址未变零副作用。
- F2/F3：移除 PATCH 独立 `TouchProbe0` 与直接 `go RunSource`，全仓 `TouchProbe0` 清零；状态写入统一经 Engine 协调入口。
- F5：PATCH 响应新增 `endpoint_changed`；Web 按该字段显示冻结的最终提示文案；删除 blocked 行「解除封禁并复检」按钮（blocked 只读展示）。
- F8：`HostProbeJob.HasPolicyGen` 由生产构造置位，`CommitHostProbe` 对缺失策略快照（generation 0）也执行 CAS。
- F9：Hub 探测唯一提交入口 `CommitHubProbe` 单事务完成能力/health/历史证据/状态写入；内存归一化按冻结优先级 0→4，保护状态不被探测结果覆盖；Host 恢复态三路径读取统一。
- 管理入口协调：PATCH/归档/恢复/启用/加源统一经 Engine per-Source 槽位，COMMIT 成功后才递增代次/取消/失效 Round；新增 per-Source 槽位、代次、Round 屏障原语。
- 安全修复：禁用（`enabled=0`）源的在途探测结果在核心事务内整笔拒绝（`source_disabled`）；consensus 改为固定分母；ConsecutiveClean/Failures 补 `id DESC` 同秒排序。
- 版本：3.5.25 → 3.5.26（三段，发布门禁校验通过）。

## 升级说明

无 Schema 变更：按常规滚动更新镜像即可，无需离线迁移，不得运行 `db-migrate`。
生产切换未授权，尚未执行。

## 已知限制与披露

| 项目 | 状态 | 说明 |
| --- | --- | --- |
| G3 独立复核 | 未执行 | 当前文档为实施者自评，不是独立验收 |
| G5 真实环境验收 | `NEEDS_ENV` | 未执行，不伪造 |
| G6 性能与行为对照 | 未执行 | 依赖真实/隔离环境配对 |
| C1–C13 完整运行协调矩阵 | 部分完成 | per-Source 槽位/代次/Round 原语及管理入口已落地；探测入口级（Run/RunSource 准入、五检查点、Round 双向屏障、baseline 单一 in-flight）尚未全面接线，详见 `docs/3.5.26-acceptance.md` §5 |
| T1–T44 完整矩阵 | 部分完成 | 已覆盖 F1/F5/F8/F9/R12/C5/C7 专项断言，其余条目未逐一落测试 |
| 生产部署 / 发布 / 推送 | 未授权 | 未执行 |

---

## 办法三补实现后更新（2026-11-29）

- T42 Round 票据成员绑定、T43/T44 Engine 逐 Source 协调已补实现（14 文件改动，零越界）；T42 测试去 SKIP。
- 上表「C1–C13 完整运行协调矩阵」「T1–T44 完整矩阵」两行的「部分完成」已过时：办法三后 T1–T44 全部通过、全量门禁 + race + vet 全绿，日志 `docs/evidence/3.5.26/g4/g4-t42t44-final.log`。
- 整体仍 `NOT_READY`：剩余 G3 三项非阻断证据缺口、工作树未提交（48 项）、生产部署未授权。生产未部署、未 push/tag/release。详见 `docs/3.5.26-delivery-summary.md` 文末更新。
