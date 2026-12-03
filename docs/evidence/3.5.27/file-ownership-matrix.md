# 3.5.27 文件所有权矩阵（G1 #12 冻结）

- 依据：任务书 §12.2 L2112「不得多 Agent 同时修改同一核心文件」、实施顺序 A→F
- 原则：每个核心文件在同一时刻只有一个所有者；跨阶段交接需前一阶段提交后移交
- 当前实现分支：`feat/3.5.27-impl`（worktree 3.5.27-impl，基于 7a3985ca）

## 阶段 A：数据模型与迁移（已完成）
| 文件 | 所有者 | 状态 |
| --- | --- | --- |
| internal/store/schema/canonical.sql | 主控 | 已改（commit b8e7411） |
| internal/store/schema/schema.go | 主控 | 已改（Version/hash） |
| cmd/db-migrate/main.go | 主控 | 已改（backfillEndpoints/派生列等价） |
| cmd/db-migrate/main_*_test.go | 主控 | 已改（fixture/比对适配） |
| cmd/db-migrate/canonical_3.5.17.sql | 主控 | 新增（冻结 fixture DDL） |

## 阶段 B：Node/Endpoint Store 边界（已完成）
| 文件 | 所有者 | 状态 |
| --- | --- | --- |
| internal/store/endpoints.go | 主控 | 新增（commit fe57833/d2988e3） |
| internal/store/endpoints_test.go | 主控 | 新增 |
| internal/store/store.go | 主控（后续如改） | 未改 |

## 阶段 C：Endpoint 探测（未开始）
| 文件 | 所有者 | 状态 |
| --- | --- | --- |
| internal/runner/hostprobe.go | 待分配（串行） | 未改 |
| internal/store/hostcaps.go | 待分配（串行） | 未改 |
| internal/store/health.go / breaker | 待分配（串行） | 未改 |

## 阶段 D：Runner 协调（未开始，依赖 §6.7 终审）
| 文件 | 所有者 | 状态 |
| --- | --- | --- |
| internal/runner/coord.go | 待分配 | 未改（one-shot/gen 载入落点） |
| internal/runner/round_lifecycle.go | 待分配 | 未改 |
| internal/runner/round_invalidate.go | 待分配 | 未改 |
| internal/runner/manage.go | 待分配 | 未改 |
| internal/runner/runner.go | 待分配 | 未改 |

## 阶段 E：Gateway（未开始）
| 文件 | 所有者 | 状态 |
| --- | --- | --- |
| internal/gateway/* | 待分配 | 未改 |
| internal/v2auth/* | 待分配 | 未改 |
| internal/store/policy.go | 待分配 | 未改（Realm endpoint_id 主键落点） |

## 阶段 F：API/Web UI（未开始）
| 文件 | 所有者 | 状态 |
| --- | --- | --- |
| internal/api/* | 待分配 | 未改 |
| web/* | 待分配 | 未改 |

## 并发约束
- 同一阶段内若派多个 agent，按文件切分，禁止共享文件；主控负责合并。
- 核心文件（coord.go/store.go/policy.go/gateway 主文件）任何时刻仅主控或一个指定 agent 持有。
- 审计 worktree（9f54e9a）只读：不提交、不改生产代码/Schema/DB/权威任务书。

## 审计边界补充（2026-12-02，G3 #26）

| 包 / 目录 | 是否纳入 3.5.27 审计 | 边界说明 | 证据 |
| --- | --- | --- | --- |
| `internal/endpoint` | 是（既有包，只读兼容范围） | 未改生产逻辑；纳入全量 `go test ./...` 与依赖链检查 | `go test ./internal/endpoint` PASS；`go test ./...` PASS |
| `cmd/db-migrate` | 是（核心改造包） | 单事务迁移、T115/T118/T119/T120 均在此；本轮只改迁移提交后状态判定 | `cmd/db-migrate/main_inplace_test.go`、`g4/t119-af2ae52.log`、T118 三态测试 |
| `internal/runner` | 是 | Node 单票、Round ticket、Endpoint 代次、一次性提交 | T95/T98/T110、X05 具名测试 |
| `internal/store` | 是 | Schema/Endpoint/健康聚合/合并事务/锁等待 | T86/T112、T92、T106/T110、G6 锁等待测试 |
| `internal/api`、`internal/api/web` | 是 | diagnostics API、`endpoint_aggregate`、UI 双轨展示 | `t86_endpoint_diagnostics_test.go`、`ui/endpoint-health.md` |
| `internal/gateway`、`internal/v2auth` | 是（回归范围） | IPv6 Realm、跨 Endpoint token 隔离、TLS/DNS 防护；生产逻辑本轮仅在 `00358a2` 修 Realm | G5 隔离/真实外部证据、T65、Realm 测试 |
| 审计 worktree / 任务书 repo | 否（只读） | 不提交、不创建测试文件、不改权威任务书 | `G0-1-20261201/worktree-state.md`；任务书只读快照 `/opt/data/cache/scratch/taskbook-9f54.md` |

说明：本表是 G3 #26 要求的单文档边界声明；不扩大 §12.2 的文件所有权规则，也不把“纳入审计”解释为“已授权修改”。
