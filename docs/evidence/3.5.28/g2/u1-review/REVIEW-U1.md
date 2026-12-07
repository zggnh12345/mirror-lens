# REVIEW-U1 — G3C-A P2 独立只读复核

- 复核对象：U1（G3C-A-P2-01/02/03/04）
- 仓库：`/opt/data/cache/scratch/3.5.27-impl`
- 分支：`feat/3.5.28-g2`
- 代码提交：`f67fbe66153921bf587c5a9b3dc765b854f8af12`
- 文档提交 / HEAD：`e2bb9ed52b491888a836a7c5baba936855c9bdd9`
- 工作树：复核前后 `git status --porcelain` 均为空；仅写入本报告目录，未修改仓库。
- 环境：Go 1.27.3 linux/amd64；`TMPDIR=/tmp`；`GOTOOLCHAIN=local`；`GOFLAGS=-buildvcs=false`。
- 结论：**PASS**（P0=0，P1=0；P2 观察项见 §4，不阻断 U1 推进）。

## 1. 逐项核对

### G3C-A-P2-01：单一只读事务快照 + PUT 在写事务内返回状态 — PASS

代码证据：

- `internal/store/endpoint_batch.go:282-301`：GET 路径的 `EndpointBatchState` 从连接池取单一 `*sql.Conn`（:284），执行 `BEGIN`（:289），全部读取走同一个 `q`（:293），最后 `COMMIT`（:297）；不再调用会各自取连接的 `ListEndpoints`/`SourceRouteOrigin`。
- `internal/store/endpoint_batch.go:303-364`：`endpointBatchStateQ` 在同一 querier 上依次读取 Endpoint 行（:304-327）、健康（:328-332，经 `loadEndpointHealthQ`）、`sources.base_url`（:344-347）、routable（:348-356）。四处查询共用同一 `*sql.Conn`/事务，故为同一快照。
- `internal/store/health_aggregate.go:8-11`：新增 `endpointHealthQuerier` 接口；`:59-105` 的 `loadEndpointHealthQ` 与 `:117-151` 的 `attachEndpointHealthSnapshots` 让健康读取复用事务连接，不再直接走 `s.db`。
- PUT 路径：`internal/store/endpoint_batch.go:267-271` 在写事务内调用 `endpointBatchStateQ(ctx, conn, nodeID)` 并回填 `PolicyInitialization`，`:272` 才 `COMMIT`，`:277` 返回该 state；`git show f67fbe6` 显示已删除“COMMIT 后再调 `EndpointBatchState`”的旧路径。
- API 消费：`internal/api/endpoints.go:35-43`（GET）与 `:98-109`（PUT）均直接使用该状态。

测试证据（实跑通过）：

- `TestEP_BATCH_GetStateSeparatesRetired`（`internal/store/ep_batch_contract_test.go:91-137`）：GET 活动集合/墓碑分离，且 GET 活动集合原样 PUT 不递增 gen。
- `TestT13_GetPUTRoundTripDisabledEndpoint`（`internal/store/ep_batch_contract_test.go:299-334`）与 API 版 `TestT13_GetPUTRoundTripDisabledEndpointAPI`（`internal/api/t3527_gap_c_test.go:255-315`）：disabled 状态往返保持 gen 不变。

判定：同一只读事务快照成立；PUT 返回状态确在写事务内生成。PASS。

### G3C-A-P2-02：删除 `BatchUpdateEndpoints` 局部 `retiredIDs` 死代码 — PASS

- `git show f67fbe6 -- internal/store/endpoint_batch.go` 明确删除了 `retiredIDs := make([]int64, 0)` 以及退役循环内的 `retiredIDs = append(retiredIDs, id)`。
- 当前退役循环 `internal/store/endpoint_batch.go:224-232` 只执行 `UPDATE`（物理行保留），不再收集 ID。
- 当前 `retiredIDs` 仅在 `endpointBatchStateQ`（`internal/store/endpoint_batch.go:335,338,343,359`）生成：从全表按 `#retired-` 过滤并升序排序，PUT 与 GET 的 `retired_endpoint_ids` 口径统一，数据来源唯一。
- 编译、`go vet` 与全量测试均通过（§2）。

判定：PASS。

### G3C-A-P2-03：多墓碑升序、侧表保留、disabled 往返测试 — PASS

- `TestT13_RetiredIDsFullAscending`（`internal/store/ep_batch_contract_test.go:206-249`）：先两次单条退役、再一次批量全退役，产生 3 个墓碑；断言 `RetiredEndpointIDs` 长度为 3、逐位升序，且活动集合为空。
- `TestT13_TombstoneSideTablesRetained`（`:251-297`）：退役前后对比 `source_realm_policy`、`checks`、`source_health_scope`、`audit` 行数，断言全部保留。
- `TestT13_GetPUTRoundTripDisabledEndpoint`（`:299-334`）与 `TestT13_GetPUTRoundTripDisabledEndpointAPI`（`internal/api/t3527_gap_c_test.go:255-315`）：disabled 行 GET→PUT 后 `enabled=false` 且 gen 不变。
- 代码路径核对：单条退役 `internal/store/endpoints.go:288-317` 仅 `UPDATE`；批量退役 `internal/store/endpoint_batch.go:224-232` 同样仅 `UPDATE`，两条路径均无删除侧表的语句，测试与实现一致。
- 上述四个测试实跑全部 PASS（§2）。

判定：PASS，且测试为真实断言而非空跑。

### G3C-A-P2-04：全退役空集合确认门契约 — PASS

- `internal/store/endpoint_batch.go:126-128` 保留空集合 + 未确认 → `ErrEndpointRetireAllConfirm`（定义于 `:20-21`）。
- `internal/api/endpoints.go:65` 解析 `confirm_retire_all`，`:98` 传入 store；`endpointErrStatus` 在 `:374` 将该错误映射为 400。
- `TestT13_GetAllRetiredPUTRequiresConfirmation`（`internal/api/t3527_gap_c_test.go:317-352`）：先 DELETE 唯一 Endpoint 并 GET 得到空集合；不带确认的 PUT 断言 400 且响应体含 `endpoint_retire_all_confirmation_required`；带 `confirm_retire_all:true` 的 PUT 返回 200，最终活动集合为空。
- 实跑 PASS（§2）。

判定：PASS。

## 2. 实际运行记录（TMPDIR=/tmp）

| 命令 | 结果 |
|---|---|
| `go test ./internal/store -run 'TestEP_BATCH\|TestT13_' -count=1 -v` | 9 个测试全部 PASS |
| `go test ./internal/api -run '^(TestT13_GetPUTRoundTrip\|TestT13_GetPUTRoundTripDisabledEndpointAPI\|TestT13_GetAllRetiredPUTRequiresConfirmation\|TestT13_RetireLastEndpointStateAPI)$' -count=1 -v` | 4 个测试全部 PASS |
| `go test ./internal/store ./internal/api -count=1` | 两包 `ok`（store 23.165s / api 20.444s） |
| `go test ./... -count=1` | 全仓退出码 0，所有含测试包 `ok` |
| `go test -race ./internal/store -run 'TestEP_BATCH\|TestT13_' -count=1` | `ok`，无 race 报告 |
| `go vet ./internal/store ./internal/api` | 退出码 0 |
| `go build ./...` | 退出码 0 |
| `gofmt -l`（4 个改动文件） | 无输出 |
| `git diff --check` | 退出码 0 |

## 3. 关键代码摘录

- `internal/store/endpoint_batch.go:111-116`：`beginImmediate` 开启写事务，defer `ROLLBACK`/`Close`。
- `internal/store/endpoint_batch.go:224-232`：批量退役仅 `UPDATE source_endpoints`，不删物理行、不删侧表。
- `internal/store/endpoint_batch.go:267-277`：写事务内生成状态 → `COMMIT` → 关闭连接 → 失效缓存 → 返回状态。
- `internal/store/endpoint_batch.go:289-299`：GET 的 `BEGIN` → 单 querier 读取 → `COMMIT`。
- `internal/store/endpoint_batch.go:343`：`sort.Slice` 对全部墓碑 ID 升序。
- `internal/store/endpoint_batch.go:350-356`：routable 使用与 `SourceRouteOrigin`（`internal/store/endpoints.go:357-369`）相同的 `endpointUsable` 语义。

## 4. P2 观察（非阻断）

1. **P2-01 的并发维度无新增具名测试。** 现有测试覆盖往返一致性，未构造“GET 读取期间并发写入”的用例。快照一致性目前由代码结构保证：显式 `BEGIN` 固定单一 `*sql.Conn`，且 `Open` 设置 `db.SetMaxOpenConns(1)`（`internal/store/store.go:219-223`），其他请求在事务期间无法插入。建议后续补并发回归测试，但不影响本批闭合判定。
2. **`docs/evidence/3.5.28/g2/G2-ACCEPTANCE.md:57,59` 文案未同步。** 第 59 行仍写 “G3B-A P2（EndpointBatchState 多查询非同一快照）仍 OPEN”，与 `G2-FINDINGS-MATRIX.md:79-82` 的 `FIXED_PENDING_REVIEW` 及实际实现不符；`G2-ACCEPTANCE.md` 未包含在 e2bb9ed 的更新文件中。建议同步描述（状态可保持“待复核/未 CLOSED”，但“多查询非同一快照”已不成立）。
3. **`hasActivePreferred` 无调用。** `internal/store/endpoint_batch.go:504-511` 为残留死代码；它不属于 P2-02 指定的局部 `retiredIDs`，建议后续清理。

## 5. 复核边界

- 本次为只读复核，未修改仓库工作树。
- 未执行真实网络/凭据/部署路径；结论仅覆盖 U1 四项与相关单测/全量回归。
- 结论由代码、测试运行结果与本批 G2 执行文档独立得出，未采信历史审查结论。
