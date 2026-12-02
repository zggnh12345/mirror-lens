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
