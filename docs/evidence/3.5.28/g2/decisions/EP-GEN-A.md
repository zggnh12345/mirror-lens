# EP-GEN 独立顾问 A 裁决（HEAD 96753a）

## 结论
CONFIRMED（P1）：`SetEndpointPreferred` / `SetEndpointEnabled` 在 `enabled`/`preferred` 实际未变化时仍 `gen=gen+1`，违反已批准的 EP-007「仅有效状态变化 bump gen；同事务同一 Endpoint 多字段只递增一次」（`docs/evidence/3.5.28/g1/DECISION-REGISTER.md:27`）。建议在 `internal/store/endpoints.go` 内做局部修复，不动 API 层与批量接口。

## 根因（file:line）
- `internal/store/endpoints.go:514-515` — `SetEndpointPreferred` 目标行 UPDATE 固定 `gen=gen+1`，无 `preferred<>?` 守卫；重复设同一值仍递增。
- `internal/store/endpoints.go:508-512` — 清其他首选的 UPDATE 已带 `preferred=1` 谓词（只作用于真实 1→0 行，且 `id<>?` 排除目标），本身不重复递增目标；但若目标已是首选，整段调用仍会被 514 行无谓 bump。
- `internal/store/endpoints.go:550-555` — `SetEndpointEnabled` 两个分支均固定 `gen=gen+1`，无「状态是否真的变化」判断；对已启用调 `true`、对已停用调 `false` 均空转递增。
- `internal/store/endpoints.go:549-554` — 停用分支同时改 `enabled`、`preferred` 两个字段，目前靠单条 UPDATE 只 bump 一次（正确），修复必须保持单条 UPDATE，不得拆成两条各自 bump。

## 最小修复（仅 internal/store/endpoints.go）
思路：把已有的 existence pre-SELECT 扩展为读取当前 `enabled`/`preferred`（以及 enabled 分支需要的 retired 标记）；仅当存在有效状态变化时才执行那条**唯一的** UPDATE。保持原 `ErrEndpointNotFound` 语义（缺行、非 enabled 目标设首选、退役行重新启用）。

1. `SetEndpointPreferred`：`SELECT node_id` → `SELECT node_id, preferred, enabled ... WHERE id=? AND instr(origin,'#retired-')=0`；`curEnabled==0` 返回 `ErrEndpointNotFound`；用 `curPreferred != bint(preferred)` 包住 508-521 的清其他首选 + 目标 UPDATE；无变化时不执行任何写，直接走 `recomputeBaseURLConn` 与 COMMIT。
2. `SetEndpointEnabled`：`SELECT node_id` → `SELECT node_id, enabled, preferred, CASE WHEN instr(origin,'#retired-')>0 THEN 1 ELSE 0 END ... WHERE id=?`；`enabled==true && retired!=0` 返回 `ErrEndpointNotFound`（保住 `TestEP_P1_10_EnableRetiredRejected`）；有效变化条件为 `curEnabled != bint(enabled) || (!enabled && curPreferred != 0)`；仅在该条件内执行原有单条 `stmt`（`gen=gen+1` 仍只出现一次），保留 `RowsAffected()!=1 → ErrEndpointNotFound`。
3. 两条路径的 `recomputeBaseURLConn` / `COMMIT` / `invalidateMultiEndpointCache` 保持不变；no-op 时 `sources.base_url` 重算为同值，无副作用。

切换首选时旧首选（1→0）与新首选（0→1）各自 bump 一次，符合 EP-007「切换旧/新两端 gen 失效」；同一 Endpoint 因 `enabled`+`preferred` 同时变化仍只 bump 一次。

## 测试（建议新增 internal/store/endpoints_test.go 或 ep_p1_test.go）
- `TestEP_GEN_PreferredIdempotent`：已 `preferred=false` 再设 false、已 `preferred=true` 再设 true，gen 均不变；真实 0→1 / 1→0 各 +1。
- `TestEP_GEN_EnabledIdempotent`：已 enabled 再设 true、已 disabled 再设 false，gen 不变；真实翻转 +1。
- `TestEP_GEN_PreferredSwitchBumpsEachOnce`：A 首选→切到 B，`A.gen+1 && B.gen+1`；对 B 重复设 true 后两者 gen 均不变（验证清其他首选不会双重 bump）。
- `TestEP_GEN_DisablePreferredSingleBump`：preferred+enabled 行调 `SetEndpointEnabled(false)`，gen 恰好 +1（两字段变化只算一次）。
- 回归必须保留：`TestEndpointCRUD`（`endpoints_test.go:69-74`，首次真实设首选仍期望 Gen==2）、`TestSelectEndpointWithinNodeOnly`（`endpoint_probe_test.go:159-173`）、`TestEP_P1_10_EnableRetiredRejected`、`TestT3527_T279`（`t3527_gap_b_test.go:277`，禁用 Endpoint 设首选仍 `ErrEndpointNotFound`）。

## 风险
- 行为变更：重复 PUT 不再刷新 gen/updated_at；API 层 `internal/api/endpoints.go:159,186` 已无条件 `eng.InvalidateSource(id)`，缓存失效不受影响，但在途票据不再被重复保存误伤（这正是修复目的）。
- 并发：两个 setter 都在 `BEGIN IMMEDIATE` 内，pre-SELECT 与后续 UPDATE 同事务，不存在 TOCTOU；不要移到事务外。
- 不变量破损的遗留数据（同 Node 出现两个 `preferred=1`）：目标已是首选时本修复会跳过清其他首选，残留重复首选；常规写入路径不会产生该状态，若需自愈应另立工单，不并入本次最小修复。
- 退役行 disable：原逻辑会对 tombstone 再 bump 一次，修复后 no-op 返回 nil；退役行由 `RetireEndpoint` 已置 `enabled=0,preferred=0`，语义无损失。
- 未覆盖：`BatchUpdateEndpoints` 的 SNI 变更 bump 与退役 bump 未改；EP-007 提到单项/批量统一，但本任务边界是 `SetEndpointPreferred`/`SetEndpointEnabled`，批量口径建议另案核对。

报告文件：`/opt/data/cache/scratch/g2-phase3/advisors/A/EP-GEN.md`（唯一写入；未修改项目、未提交）。
