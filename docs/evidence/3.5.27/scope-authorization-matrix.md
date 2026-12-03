# 3.5.27 功能扩展授权矩阵

- 依据：任务书 R2.3-20（commit `9f54e9a1` / blob `a13ff547bfed53b19675ee8faa952fef51e248b0`）；设计冻结 `docs/3.5.27-design-freeze.md`（SHA-256 `e72643a6...`）。
- 目的：证明本轮新增/修改的 API、Store 字段和 UI 展示均能映射到冻结范围，不存在未经授权的功能扩展。
- 口径：`授权`只表示设计/任务书允许；`PASS` 另需测试或运行期证据。

| 新增或变更 | 授权条文 | 实现位置 | 证据 | 结论 |
| --- | --- | --- | --- | --- |
| Endpoint 独立健康诊断 API `GET /api/sources/{id}/endpoints/{eid}/diagnostics` | 任务书 T86；设计 §7/§8 | `internal/api/endpoints.go` | `internal/api/t86_endpoint_diagnostics_test.go` PASS，`ui/endpoint-health.md` 浏览器实机 DOM | PASS |
| Node 五态聚合字段 `endpoint_aggregate` | 任务书 T87/T112；设计 §7 | `internal/store/health_aggregate.go`、`internal/store/store.go:117` | `TestT112_NodeAggregateTruthTable`、`TestT86_NoProbeIsUnknownNotOK` PASS | PASS |
| UI `EPT`/`EPH` 健康 chip 与旧 `status` 兼容层 | 设计 §7/§8；不得吞掉旧状态 | `internal/api/web/index.html:535-559,864,887` | 浏览器实机截图 `ui/endpoint-health.png`；同屏显示旧 `待检测` 与新 `Endpoint 异常` | PASS |
| T118 COMMIT 错误三态恢复 | 任务书 R2.3-15 / T118 | `cmd/db-migrate/migrate_inplace.go` | `TestT118_*` 三项 PASS | PASS |
| Round 成员一次性提交 `committed/commitSeq` | 设计冻结 §14、AD-21、X05 | `internal/runner/coord.go` | `TestCommitIfRoundValid_OneShot`、`_ConcurrentTwoTickets`（`-race -count=10`）PASS | PASS |
| T92 矩阵 v2 | 任务书 §14 第 2/20 项；设计 §3/§5 | `docs/evidence/3.5.27/t92-matrix-v2.md`；测试指向 v2 | 挂载证据目录后逐字节 PASS | PASS |
| G5 真实外部双 Endpoint 切换 | 任务书 §16 G5；设计 §10 | 运行配置，不改生产代码 | `g5/final-ghcr.md` DNS/TLS/Challenge/缓存/Manifest/blob 原始输出 | PASS_WITH_BOUNDARY（自有 GHCR；TCP 代理故障注入） |

## 明确未扩展的边界

- 未改凭据格式、AEAD AAD、缓存身份与 Digest 语义；相关语义由既有 `registry_canonical_key_test.go`、T26/T70/T71 证据约束。
- 未把 Node 多 Endpoint 当成多个共识成员；T95/T98 反例 PASS。
- 未在网络请求期间持有数据库事务；Store/Runner 事务边界测试 PASS。
- 未修改生产配置、生产数据库、main 分支或发布 Tag；全部变更位于临时实现分支与证据目录。

## 限制

此矩阵证明“新增项均有授权映射”，不等于每项已逐条达到 PASS。G3 26 项已由二次独立复核判定 PASS（1 项非阻塞已修复），逐项证据见 `3.5.27-independent-review.md` 二次独立复核节。