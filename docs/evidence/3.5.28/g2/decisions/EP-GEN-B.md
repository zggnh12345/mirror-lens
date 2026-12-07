# EP-GEN 独立顾问 B — 决策意见

- 决策: EP-GEN（EP-007 幂等代际：`preferred` / `enabled` 与 gen）
- 基线 HEAD: `96753a43601f30251e076709de4054a60cb05041`（工作树 `/opt/data/cache/scratch/3.5.27-impl`，干净）
- 立场: 独立只读复核。未读顾问 A 报告；未读 task-0.log；未改任何项目文件；未提交。

## 问题陈述（同 A 独立重述）

`SetEndpointPreferred()` 与 `SetEndpointEnabled()` 写入时**无条件**执行 `gen=gen+1`，即使目标状态值未变化，也使 Endpoint 代次无效累积 bump —— 违反 EP-007 批准值（“仅有效状态变化 bump gen；同事务同一 Endpoint 多字段只递增一次”）。

## 根因（HEAD 锚点 file:line）

1. `internal/store/endpoints.go:514-515`（根因主点）：
   目标行 UPDATE 为 `SET preferred=?, gen=gen+1, updated_at=? WHERE id=? AND enabled=1`。
   `preferred` 与目标值相同即属 no-op，仍 +1。函数注释 `endpoints.go:491`“变更 bump gen”与实现不符。
2. `internal/store/endpoints.go:552` / `internal/store/endpoints.go:554`：
   `SetEndpointEnabled` 两分支（启用 `enabled=1,gen=gen+1…`，停用 `enabled=0,preferred=0,gen=gen+1…`）均无条件 bump。
3. `internal/store/endpoints.go:509-510`：
   清除旧 preferred 的 UPDATE 已带 `AND preferred=1`（只作用于真正变化的行），gen bump 本身有效，本次不改。

## 涉及文件

- 修复点: `internal/store/endpoints.go`（`SetEndpointPreferred` :492 / `SetEndpointEnabled` :534）
- 调用方语义: `internal/api/endpoints.go` enabled PUT `:162-184`（调用 `:174`）/ preferred PUT `:185+`(调用 `:197`)；本次最小修复不改 API 语义。
- 数据模型: `internal/store/schema/canonical.sql:74-78`（`enabled`/`preferred` NOT NULL CHECK、`gen NOT NULL`）。

## 独立最小修复方案（B 意见，仅方案、未动代码）

单语句 UPDATE 内 CASE 条件 bump，保留 `BEGIN IMMEDIATE`、ROLLBACK/COMMIT、retired 守卫、RowsAffected 判定、缓存失效：

- `SetEndpointPreferred` 目标行:
  `UPDATE source_endpoints SET preferred=?, gen=gen+CASE WHEN preferred<>? THEN 1 ELSE 0 END, updated_at=? WHERE id=? AND enabled=1`
- enable 分支: `SET enabled=1, gen=gen+CASE WHEN enabled<>1 THEN 1 ELSE 0 END, updated_at=? WHERE id=? AND instr(origin,'#retired-')=0`
- disable 分支（enabled+preferred 同事务多字段，单 CASE 联合判定、只 +1 一次）:
  `SET enabled=0, preferred=0, gen=gen+CASE WHEN enabled<>0 OR preferred<>0 THEN 1 ELSE 0 END, updated_at=? WHERE id=?`

效果: 任一生效字段变化才 +1；无变化 +0；一次多字段写只 +1。

## 测试

- 建议新增具名测试: `TestEP_Gen_SetPreferredIdempotent`、`TestEP_Gen_SetEnabledIdempotent`（`internal/store/endpoints_test.go`）。
- 既有用例复核: `TestEndpointCRUD`（:62，Gen==2 期望成立）、首选切换/禁用链路（`endpoint_probe_test.go:148-192`、`t3527_gap_b_test.go:236-277`）、Retire 路径（`endpoints_test.go:116,93`）。

## 风险

- sqlite3 `changes()` 对 value-identical UPDATE 仍返回 matched=1（实测 noop 更新 gen 未变、rowcount=1），RowsAffected 判定安全。
- 行为变化：no-op 不再失效在途 tickets/snapshots，属 EP-007 批准语义，实施前需 owner 放行（G1-UI-ENDPOINT BLOCKED 解除）。
- `RetireEndpoint` (:288-317) 与 `BumpEndpointGen` (:320-330) 未纳入本次最小修复；retire 对已 retired 行幂等保护待独立复核。
- preferred 唯一性仍为应用层不变量（schema 无 partial unique index），本次未扩大该风险面。

## B 独立结论

在不读 A 的前提下独立给出：根因集中在 `internal/store/endpoints.go` 目标 UPDATE 的无条件 `gen=gen+1`；最小修复采用单语句 CASE 条件 bump，一次事务多字段只递增一次，且不动 API/事务边界。建议随 EP-GEN 实施统一回归 `internal/store`、`internal/api`、`internal/runner` 相关端到端 gen 断言。
