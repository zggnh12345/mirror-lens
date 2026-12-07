# REVIEW-G3C-A — P1-B 最终修复独立复核（只读）

- 仓库：`/opt/data/cache/scratch/3.5.27-impl`
- 分支：`feat/3.5.28-g2`
- 最终基线 HEAD：`7b5f5d03cfa55a42df011e1be7dcc9fb522dc404`
- 生产代码快照：`40b838a3e6f061971636b0307d7d2f21bab49593`
- 方法：只读代码审查 + 仓库内既有测试 + 仓库外 overlay 探针（`go test -overlay`，未改动工作树）
- 未读取另外两线复核报告；工作树复核前后均干净。
- 结论：**PASS**（无 P0、无 P1；残留 P2 见下）

## 1. 逐项契约核对

| # | 契约项 | 结果 | 独立证据 |
|---|---|---|---|
| 1 | GET 只返回未退役 Endpoint | PASS | `internal/store/endpoint_batch.go:283-296` 按 `#retired-` 分流；`TestT13_GetPUTRoundTrip`；overlay API 探针：2 活动行 + 1 墓碑时 GET 只回 2 行 |
| 2 | GET 元素可原样 PUT（含 `origin` 别名/只读字段） | PASS | `internal/api/endpoints.go:45-62` `endpointWire` 覆盖 GET 全部键；`:72` 白名单；`:84-97` `url` 为空时回退 `origin`；overlay 探针把 GET `endpoints` 数组原样 PUT → 200；仓库测试 `TestT13_GetPUTRoundTrip`（`t3527_gap_c_test.go:223-253`）同样原样回传 |
| 3 | GET→PUT 无变化不增 gen | PASS | `internal/store/endpoint_batch.go:213-223` 仅 enabled/preferred/SNI 实际变化才 `gen+1`；`TestEP_BATCH_StateChangeBumpsGenOnce`、`TestEP_BATCH_GetStateSeparatesRetired`；overlay 探针两活动行与“禁用活动行”二次往返 gen 均不变 |
| 4 | `retired_endpoint_ids` 全量升序 | PASS | `internal/store/endpoint_batch.go:289-297` 收集全部墓碑后 `sort.Slice` 升序；overlay store 探针分别经单条 DELETE 与批量退役产生 3 个墓碑，GET/PUT 均返回 `[id1,id2,id3]` 升序 |
| 5 | 二次 DELETE 404 且墓碑 origin/gen 不变 | PASS | `internal/store/endpoints.go:297-303` UPDATE 增加 `instr(origin,'#retired-')=0` 且 `RowsAffected()!=1` 返回 `ErrEndpointNotFound`；API 映射 404（`endpoints.go:370-374`）；`TestT13_RetireLastEndpointStateAPI:173-188`；overlay 探针复核 origin/gen 完全一致 |
| 6 | 墓碑物理行 / Realm / 健康 / 审计保留 | PASS | `RetireEndpoint` 与批量退役仅 UPDATE `source_endpoints`，无 DELETE；`internal/store/endpoints.go:287-317`、`endpoint_batch.go:224-234`；overlay 探针对退役前后 `source_endpoints`/`source_realm_policy`/`checks`/`source_health_scope`/`audit` 计数逐项相等；既有 `TestT3527_T13_RetiringLastEndpointState` 覆盖物理行 |
| 7 | 新增测试确实覆盖最终修复 | PASS（存在 P2 覆盖缺口） | `TestT13_GetPUTRoundTrip` 覆盖原样往返与 gen 不变；`TestT13_RetireLastEndpointStateAPI` 新增二次 DELETE 与墓碑不变断言；但多墓碑升序、Realm/健康/审计保留、禁用活动行往返未进入仓库测试，见 P2-03 |

## 2. Findings

### P0

无。

### P1

无。

### P2-01｜GET/PUT 派生状态仍由多次独立查询拼成，非同一快照

- **id**：`G3C-A-P2-01`
- **file_line**：`internal/store/endpoint_batch.go:283-309`；`internal/store/endpoint_batch.go:269-279`
- **why**：`EndpointBatchState` 先查 Endpoint 行，再单独查 `sources.base_url`，再调 `SourceRouteOrigin`，三次读取不在同一只读事务；`BatchUpdateEndpoints` 提交后又重查该状态。并发写入时 GET/PUT 的活动集合、墓碑 ID、`base_url_mirror`、`routable` 可能来自不同快照。这是前次复核已记录的 P2，最终修复未改变。
- **fix**：让 `EndpointBatchState` 接受 `*sql.Conn`/`*sql.Tx`，在 GET 的单一只读事务、PUT 的写事务内完成全部读取；PUT 直接返回事务内已算出的派生字段。
- **test**：并发批量写入下循环 GET，断言 `active ∩ retired = ∅`、`active ∪ retired = 该 Node 全部行`、`routable == SourceRouteOrigin 存在`；无并发时 PUT 响应与紧随 GET 逐字段一致。

### P2-02｜`BatchUpdateEndpoints` 的局部 `retiredIDs` 已成为死代码

- **id**：`G3C-A-P2-02`
- **file_line**：`internal/store/endpoint_batch.go:224-234`
- **why**：切到 `EndpointBatchState` 后，返回值来自重查状态；局部 `retiredIDs` 只被 `append`，从未读取，容易让后续维护误以为返回值仍依赖它，且两套来源可能漂移。
- **fix**：删除局部 `retiredIDs` 及其 append，或显式用它构造返回结果并保持单一来源。
- **test**：`go vet`/编译通过 + 既有 `TestEP_BATCH_*` 回归即可。

### P2-03｜新增测试未锁定多墓碑升序与墓碑 Realm/健康/审计保留

- **id**：`G3C-A-P2-03`
- **file_line**：`internal/api/t3527_gap_c_test.go:147-188,223-253`；`internal/store/ep_batch_contract_test.go:91-137`
- **why**：仓库测试仅覆盖单个墓碑（`len(Retired)==1`）和 `source_endpoints` 物理行；未断言多墓碑全量升序，也未断言 `source_realm_policy`/`checks`/`source_health_scope`/`audit` 在退役后保留，禁用活动行的 GET→PUT 往返亦未覆盖。当前代码经 overlay 探针验证成立，但缺少回归护栏。
- **fix**：新增具名测试：构造 3 个墓碑（单条 DELETE + 批量两条路径混合）断言升序全集；退役前后比对 Realm/健康/审计计数；对 disabled 活动行原样 GET→PUT 断言 200 且 gen 不变。
- **test**：`TestT13_RetiredIDsFullAscending`、`TestT13_TombstoneSideTablesRetained`、`TestT13_GetPUTRoundTripDisabledEndpoint`。

### P2-04｜全退役状态下 GET 结果原样 PUT 仍 400（空集合确认门）

- **id**：`G3C-A-P2-04`
- **file_line**：`internal/api/endpoints.go:84-98`；`internal/store/endpoint_batch.go:126-128`；`internal/api/endpoints.go:374`
- **why**：全部退役后 GET 返回 `endpoints: []`；把该数组原样 PUT 会因未带 `confirm_retire_all` 命中 `ErrEndpointRetireAllConfirm` → 400。空集合确认是既有安全门，但“任意状态 GET 原样 PUT”在零活动集合边界上不成立；若 P1-B 验收要求所有状态往返 200，此处仍需处理。
- **fix**：明确契约边界（推荐保留确认门并在文档/UI 说明）；或 GET 顶层返回是否允许空集合的幂等标记，PUT 在“与当前活动集合完全一致且为空”时视为无变化而非退役全部。
- **test**：全退役后 GET→原样 PUT，断言按选定契约返回 400+`endpoint_retire_all_confirmation_required`，或 200 且 gen/墓碑不变。

## 3. 验证记录

- `go test ./internal/store ./internal/api -count=1` → 两包 `ok`（22.3s / 19.6s）。
- `go vet ./internal/store ./internal/api` → 退出码 0。
- overlay store 探针 `TestG3CStoreProbe` → PASS：三墓碑升序、双路径退役、二次退役 404 语义、墓碑不变、Realm/健康/审计计数不变、物理行保留。
- overlay API 探针 `TestG3CAPIProbe` → PASS：两活动行原样 GET→PUT 200 且 gen 不变；禁用行二次往返 gen 不变；退役后原样 PUT 200；二次 DELETE 404 且 origin/gen 不变；Realm/健康/审计保留。
- 只读确认：`git status --porcelain` 为空；HEAD 保持 `7b5f5d03cfa55a42df011e1be7dcc9fb522dc404`；未修改、未提交、未切换分支、未清理。

## 4. 结论

P1-B 最终修复已闭合前次 P1-01（GET/PUT DTO 往返）与 P2-02（二次 DELETE 改写墓碑）：
GET 活动集合可被 PUT 原样接受，无变化不增 gen；墓碑 ID 全量升序；二次 DELETE 返回 404 且墓碑 origin/gen 不变；墓碑物理行与 Realm/健康/审计均保留。

无阻断项，判定 **PASS**。P2-01（快照一致性）与 P2-03（测试护栏）建议后续批次处理，不降低本次 P1-B 结论。
