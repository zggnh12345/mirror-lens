# REVIEW-G3B-A — P1-B 与 Endpoint/Realm/API 契约独立复核

- 仓库：`/opt/data/cache/scratch/3.5.27-impl`
- 分支：`feat/3.5.28-g2`
- 复核基线（仅此提交）：`eff5241620bf5f7d5c8bcd2e798e682a7cf12fc1`
- 方法：只读代码审查 + 现有测试 + 仓库外 overlay 探针（不修改工作树）；未读取其他复核线报告作为结论依据。
- 结论：**CHANGES_REQUIRED**

## 1. 逐项契约核对

| # | 契约项 | 结果 | 独立证据 |
|---|---|---|---|
| 1 | `GET /api/sources/{id}/endpoints` 仅返回未退役 Endpoint | PASS | `internal/store/endpoint_batch.go:288-296` 按 `#retired-` 过滤；API 探针 GET 在存在墓碑 `id=2` 时只返回 `id=1`；`TestEP_BATCH_GetStateSeparatesRetired` 通过 |
| 2 | `retired_endpoint_ids` 为该 Node 全部墓碑 ID 升序 | PASS | `endpoint_batch.go:289-297` 收集后 `sort.Slice`；探针先退役 `id=2`、再经批量路径退役 `id=3`，GET 返回 `[2,3]`；PUT 返回同样 `[2,3]` |
| 3 | GET 与 PUT 同一 DTO/语义 | **FAIL** | GET 元素是 `store.Endpoint`（键含 `origin`、`node_id`、`canonical_host`、`scheme`、`gen`、`health` 等），PUT 只接受 `id/url/enabled/preferred/tls_server_name`；`internal/api/endpoints.go:54` 严格拒绝未知字段，且 GET 根本不返回 `url` 键 |
| 4 | GET 原样 PUT 成功 | **FAIL** | 探针把 GET 的 `endpoints` 原样放回 PUT：`400 {"error":"unknown_field","field":"canonical_host","index":0}`；即使忽略未知字段，GET 也没有 `url`，会命中 `endpoints.go:69-71` 的 `缺少 url` |
| 5 | 无变化不增 gen | PASS | `endpoint_batch.go:212-223` 仅在 `enabled/preferred/sni` 实际变化时更新；`TestEP_BATCH_StateChangeBumpsGenOnce` 与 `TestEP_BATCH_GetStateSeparatesRetired` 通过；API 最小 DTO GET→PUT 探针 `gen` 保持 1 |
| 6 | 墓碑物理行 / Realm / 健康 / 审计未清理 | PASS | `RetireEndpoint` 与批量退役只 UPDATE `source_endpoints`，无 DELETE；探针退役后墓碑行仍在，`source_realm_policy`/`checks`/`source_health_scope`/`audit` 计数不变 |
| 7 | `EndpointBatchState` 的活动集合、墓碑 ID、`base_url_mirror`、`routable` 一致 | PASS（静态）/ P2 并发缺口 | 单线程下四字段与 DB 一致（探针核对 `base_url`、`routable=true`、墓碑全集）；但 GET 与 PUT 结果均由多次独立查询拼成，非同一快照，见 P2-01 |

## 2. Findings

### P1-01｜GET 与 PUT 的 Endpoint 元素 DTO 不同，GET 原样 PUT 必然 400

- **id**：`G3B-A-P1-01`
- **file_line**：`internal/api/endpoints.go:40-43,54-61,66-72`；`internal/store/endpoints.go:18-42`
- **why**：
  - GET 返回完整 `store.Endpoint`，地址键是 `origin`，并带 `node_id/scheme/address_kind/canonical_host/effective_port/gen/health/...`。
  - PUT 的严格字段白名单只有 `id/url/enabled/preferred/tls_server_name`（`endpoints.go:54`），且要求 `url` 非空（`:69-71`）。
  - 因此任何“GET 读回 → 原样 PUT 回去”的客户端都会先因未知字段 400；即使客户端删掉未知字段，也会因没有 `url` 键再次 400。P1-B 只修复了“活动集合不含墓碑”，没有修复 GET/PUT 同一 DTO 的往返契约。
- **fix**：
  - 定义一个 GET/PUT 共用的 wire DTO（建议元素字段：`id,url,enabled,preferred,tls_server_name,gen`；GET 用 `url` 表示规范化 origin），GET 与 PUT 都使用它；
  - 若必须保留 `origin/node_id/scheme/health` 等只读字段，PUT 白名单必须接受并忽略它们，且同时接受 `origin` 作为 `url` 的别名；
  - 不要让 GET 返回 PUT 会拒绝的键。`gen` 若出现在 GET 元素中，PUT 需接受（忽略或做乐观校验）。
- **test**：
  - 新增 HTTP 级 `TestEP_BATCH_GetStateRoundTrips`：GET 响应中的 `endpoints` 数组原样作为下一次 PUT body，断言 200、`gen` 不变；
  - 反向断言 GET 元素不含 PUT 白名单之外的键，或 PUT 能接受 GET 的全部键。

### P2-01｜GET/PUT 派生状态由多次独立查询拼成，不是同一快照

- **id**：`G3B-A-P2-01`
- **file_line**：`internal/store/endpoint_batch.go:283-310`；`internal/store/endpoint_batch.go:257-279`
- **why**：
  - `EndpointBatchState` 先 `ListEndpoints`，再单独查 `sources.base_url`，再 `SourceRouteOrigin`，三者在不同读快照上执行；并发批量写入时可能出现“活动集合/墓碑 ID/`base_url_mirror`/`routable` 互相矛盾”的 GET 响应。
  - `BatchUpdateEndpoints` 在事务内计算了 `baseMirror`/`routableCount`，但 COMMIT 后丢弃，改调 `EndpointBatchState`；PUT 响应的 `policy_initialization` 来自事务，其余派生态来自提交后的新查询，可能混合两个快照。
  - 这不改变单线程结果，但违反“GET/PUT 返回权威派生状态且口径一致”的并发语义。
- **fix**：让 `EndpointBatchState` 接受一个 `*sql.Conn`/`*sql.Tx`，在同一个只读事务（GET）或提交前（PUT）完成全部读取；PUT 直接返回事务内计算的 `Endpoints/RetiredEndpointIDs/Routable/BaseURLMirror`，不要提交后再读。
- **test**：并发批量写入下反复 GET，断言 `active ∩ retired = ∅`、`active ∪ retired = 该 Node 全部行`、`routable == (SourceRouteOrigin exists)`、`base_url_mirror` 与同快照 `sources.base_url` 一致；PUT 响应与紧随其后的 GET 在无并发写入时逐字段相等。

### P2-02｜对已退役 Endpoint 再次 DELETE 会改写墓碑并 bump gen

- **id**：`G3B-A-P2-02`
- **file_line**：`internal/store/endpoints.go:288-304`；`internal/api/endpoints.go:128-145`
- **why**：
  - `RetireEndpoint` 的 UPDATE 没有 `instr(origin,'#retired-')=0` 守卫；API 的 `GetEndpoint` 不过滤墓碑，因此对墓碑再次 DELETE 返回 200。
  - 实测：第一次退役后 `origin="https://m.example:443#retired-1" gen=2`；第二次 DELETE 返回 `nil`，变成 `"https://m.example:443#retired-1#retired-2" gen=3`。墓碑被二次改写，审计历史不再不可变。
- **fix**：UPDATE 增加 `AND instr(origin,'#retired-')=0`；`RowsAffected()==0` 时返回 `ErrEndpointNotFound`（或明确的已退役错误），API 返回 404/409，保证 DELETE 幂等且不改写墓碑。
- **test**：`TestRetireEndpointRejectsTombstone`：连续两次退役，第二次返回 `ErrEndpointNotFound`，并断言 origin/gen 与第一次完全一致；HTTP 级断言第二次 DELETE 为 404。

## 3. 探针与门禁证据

- 仓库外 overlay 探针（不修改仓库）：
  - `TestProbe_GETPUTRawRoundTrip`：GET 原样 PUT → `400 unknown_field canonical_host`。
  - `TestProbe_GETPUTMinimalRoundTrip`：仅传 PUT 白名单字段 → `200`，`gen` 不变。
  - `TestProbe_P1B_RetiredHistoryAndState`：`retired_endpoint_ids=[2,3]` 升序；活动集合无墓碑；墓碑物理行、Realm、`checks`、`source_health_scope`、`audit` 均保留；`base_url_mirror` 与 DB 一致；`routable=true`；无变化批量 PUT 不 bump gen。
  - `TestProbe_DoubleRetireMutatesTombstone`：第二次 DELETE 改写墓碑（见 P2-02）。
- 既有测试：
  - `go test ./internal/store ./internal/api -count=1` → 两包 `ok`。
  - `go test ./internal/store -run TestEP_BATCH -count=1` → `ok`。
  - `go test ./internal/api -run TestT13_RetireLastEndpointStateAPI -count=1` → `ok`。
  - `go vet ./internal/store ./internal/api` → 通过。
- 只读核验：未修改、未提交、未推送、未切换分支；HEAD 保持 `eff5241620bf5f7d5c8bcd2e798e682a7cf12fc1`，工作树干净。

## 4. 结论

P1-B 的“活动集合过滤 + 全量墓碑 ID 升序”已真实落地，墓碑历史保留也成立；但“GET 与 PUT 同一 DTO / GET 原样 PUT 成功”未实现，读-改-写客户端在第一次退役后即永久 400。故 **CHANGES_REQUIRED**，不得关闭 P1-B。
