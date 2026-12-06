# `tls_server_name`（SNI）与失效路径取证（3.5.28 G0）

- 代码基线：`a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8`
- HEAD：`d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`
- 任务书：`docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md`，Blob `f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb`
- 审查范围：`tls_server_name` 的写入、规范化、同 ID 更新、`gen+1`、诊断/探测失效，以及网关/探测实际 TLS 拨号是否使用该字段；对照任务书 `:529-531`、`:988`、`:1944`、`:2259-2265`。
- 方法：静态只读检索 + 逐行阅读 API/store/probe/gateway；未运行探测、未连接上游、未改 Schema。
- 限制：结论为静态代码事实；未执行 TLS 握手，未验证证书缓存实现（若存在）；测试只作代码覆盖证据，未运行。
- 生成日期：`2026-12-06`
- 作者：Hermes G0 subagent

## 1. 写入、读取、使用点总表

| # | 文件:行号 | 层 | 行为 | 判定 |
|---|---|---|---|---|
| 1 | `internal/store/schema/canonical.sql:76` | Schema | `tls_server_name TEXT NOT NULL DEFAULT ''` | CONFIRMED（字段存在） |
| 2 | `internal/api/endpoints.go:40-44` | API | `POST /api/sources/{id}/endpoints` 接收 `tls_server_name` | CONFIRMED |
| 3 | `internal/api/endpoints.go:63` | API | 仅 `strings.TrimSpace` 后传给 `AddEndpoint` | **CONTRADICTION**：无小写/合法性校验 |
| 4 | `internal/store/endpoints.go:164` | Store | `AddEndpoint(nodeID, rawURL, tlsServerName string)` | CONFIRMED |
| 5 | `internal/store/endpoints.go:198-201` | Store | INSERT 原样写入 `tls_server_name`，`gen=1` | **CONTRADICTION**：未规范化即持久化 |
| 6 | `internal/store/endpoints.go:148-151` | Store | `GetEndpoint` 读回 `TLSServerName` | CONFIRMED（只读展示） |
| 7 | `internal/api/endpoints.go:87-104` | API | `len(parts)==3` 仅允许 `DELETE` | CONFIRMED（无同 ID 更新） |
| 8 | `internal/api/endpoints.go:105-161` | API | `len(parts)==4` 仅 `diagnostics`/`enabled`/`preferred`，其余 404 | **CONTRADICTION**：不存在 SNI PUT/PATCH |
| 9 | `internal/store/host.go:255-258` | Store | `ReplaceEndpoint` 新建行 `tls_server_name=''`、新 ID、`gen=1` | **CONTRADICTION**：地址变更丢弃 SNI |
| 10 | `internal/probe/probe.go:236-263` | Probe | `tlsInfo(base)` 从 base 解析 Host，`ServerName: host` | **CONTRADICTION**：不使用 Endpoint SNI |
| 11 | `internal/probe/probe.go:283` | Probe | `verifyChain(cs, host)` 用 base Host 校验证书 | **CONTRADICTION**：SNI/证书名不来自 `tls_server_name` |
| 12 | `internal/probe/registryhost.go:214,226` | Probe | Endpoint 传输探测基址取 `p.BaseURL`（Origin），请求 `base+"/v2/"` | CONFIRMED（未使用 SNI） |
| 13 | `internal/probe/registryhost.go:234-235` | Probe | `&http.Client{Timeout: ...}` 默认 Transport | CONFIRMED（TLS SNI 由 URL Host 决定） |
| 14 | `internal/store/endpoint_probe.go:56-64,73` | Store | `DueEndpointProbe` 字段与 SQL 不含 `tls_server_name` | CONFIRMED（探测作业无 SNI 输入） |
| 15 | `internal/runner/hostprobe.go:432-441` | Runner | `endpointProbeBaseURL` 只用 `Origin`/`Scheme+Host+Port` | CONFIRMED（无 SNI） |
| 16 | `internal/store/endpoints.go:251-262` | Store | `BumpEndpointGen` 存在，但仅测试调用 | **CONTRADICTION**：无生产 SNI 更新触发 `gen+1` |
| 17 | `internal/runner/t3527_gap_b_test.go:834,846-847` | Test | 断言 SNI 字段保留且不改变 Origin | CONFIRMED（仅字段测试，不覆盖拨号） |

### 1.1 全仓使用面检索结论

- 非测试 Go 代码中 `TLSServerName` 只出现在 `internal/store/endpoints.go` 与 `internal/api/endpoints.go`（写入/读回/展示）；`internal/gateway`、`internal/probe`、`internal/runner`（非测试）、`internal/discover` 均无引用。
- 因此网关与探测的实际 TLS `ServerName` 由 URL Host 自动决定：`internal/gateway/gateway.go:1639-1644` 仅用 `u.String()` 构造请求；`internal/gateway/pin.go:226-235` 只定制 `DialContext`，未设置 `TLSClientConfig.ServerName`。

## 2. 发现清单

### SN-01（P1，CONTRADICTION）不存在同 ID 修改 `tls_server_name` 的 API

- 证据：Endpoint 子路由只有 `DELETE`（`internal/api/endpoints.go:87-100`）与 `diagnostics`/`enabled`/`preferred`（`:105-161`）；没有 `PUT`/`PATCH` 处理 SNI 的分支。
- 对照：任务书 `:530` 要求“同一 Endpoint ID 允许修改 `tls_server_name`”，并视为有效配置变化；`:1944` 将“同 ID 更新”列为必须核验项。
- 影响：用户只能删除后重建 Endpoint，必然产生新 ID，破坏 Endpoint 身份与历史关联。
- 方向：增加 Endpoint 级 SNI 更新入口，保持 ID 不变。

### SN-02（P1，CONTRADICTION）SNI 未规范化/未校验

- 证据：API 仅 `strings.TrimSpace`（`internal/api/endpoints.go:63`）；Store 原样 INSERT（`internal/store/endpoints.go:198-201`）。没有小写化，也没有拒绝 Scheme、Port、路径、空白或非法 DNS 名。
- 对照：任务书 `:529` 要求空串表示使用 Origin 主机名；非空必须规范化为合法 DNS 名（小写、无 Scheme/Port/路径/空白），否则整笔拒绝。
- 影响：`https://Host:443/x`、大写、带端口等值可直接入库，后续若接入拨号会产生不确定的 TLS 行为；也污染 UI/审计。
- 方向：在 API 或 Store 边界统一规范化并拒绝非法值；空串语义保持“使用 Origin”。

### SN-03（P1，CONTRADICTION）TLS 诊断/探测完全不使用 Endpoint SNI

- 证据：`tlsInfo` 从 base 解析 `host`，以 `ServerName: host` 拨号并用 `verifyChain(cs, host)` 校验（`internal/probe/probe.go:236-263,283`）；Endpoint 传输探测用 `p.BaseURL`/Origin 构造请求（`internal/probe/registryhost.go:214,226`）；Endpoint 探测作业字段不含 SNI（`internal/store/endpoint_probe.go:56-64,73`）；runner 基址只取 Origin（`internal/runner/hostprobe.go:432-441`）。
- 对照：任务书 `:530` 要求 SNI 修改使“TLS 诊断、探测结论、证书缓存和相关调度缓存失效”；`:988` 要求 TLS 诊断带显式 Endpoint ID；`:2259-2265` 将 SNI 与诊断/探测失效列为核验项。
- 影响：对 IP 字面量 Origin + 域名证书的 Endpoint，设置 `tls_server_name` 后诊断仍按 IP 校验，必然失败；反之也无法用 SNI 纠正证书主机名。
- 方向：诊断/探测入参增加 Endpoint 身份与 SNI；`ServerName` 与 `verifyChain` 使用规范化 SNI（为空回退 Origin Host）。

### SN-04（P1，CONTRADICTION）Gateway 回源不使用 Endpoint SNI

- 证据：`internal/gateway` 非测试代码无 `TLSServerName` 引用；回源请求由 `http.NewRequestWithContext(..., u.String(), ...)` 构造（`internal/gateway/gateway.go:1639`），TLS SNI 由 `u.Host` 决定；trusted relay 的自定义 Transport 也未设置 `TLSClientConfig`（`internal/gateway/pin.go:226-235`）。
- 对照：任务书 `:529-531` 将 `tls_server_name` 定义为 Endpoint 的传输安全配置，并要求其变更影响回源相关缓存/调度。
- 影响：即使数据库存了 SNI，普通回源与 Registry 回源都不会使用；该字段对数据面是死配置。
- 方向：在回源 Transport/请求上下文按 Endpoint 传入 SNI，或明确废弃该字段并从 API 移除。

### SN-05（P1，CONTRADICTION）旧地址变更路径静默清空 SNI 并新建 Endpoint ID

- 证据：`Store.ReplaceEndpoint` 的 INSERT 明确写 `tls_server_name=''`（`internal/store/host.go:255-258`），同时新建 ID 并退役旧 Endpoint（`:266-277`）；旧 Source PATCH 仍可达该路径（`internal/api/api.go:980-991` 按 `newBase != cur.BaseURL` 调用 `ChangeEndpoint`，`internal/runner/manage.go:91-95` 转 `ReplaceEndpoint`）。
- 对照：任务书 `:530-531` 要求 SNI 修改不新建 Endpoint ID、不改变 Origin；`:531` 要求仅改 SNI 不重算 `base_url`。虽然本条是“改地址”而非“仅改 SNI”，但 SNI 作为 Endpoint 配置被无提示丢弃，且用户无法在同 ID 上恢复。
- 影响：改地址后原 SNI 配置丢失，证书校验可能立刻失败；Endpoint 身份断裂。
- 方向：地址变更时复制/确认 SNI，或由独立 SNI 更新接口处理；至少显式提示并记录事件。

### SN-06（P2，CONTRADICTION）无 SNI 更新，因此无 `gen+1` 与缓存失效

- 证据：`AddEndpoint` 固定 `gen=1`（`internal/store/endpoints.go:198-201`）；`BumpEndpointGen`（`:251-262`）只有测试调用（`internal/store/endpoints_test.go:87`、`internal/store/endpoint_probe_test.go:74`）；没有 SNI 更新事务。
- 对照：任务书 `:530` 要求 SNI 修改 `gen+1` 并使 TLS 诊断、探测结论、证书缓存、调度缓存失效。
- 影响：不存在可失效的 SNI 变更；同时也没有任何“待重新验证”状态可供 UI 展示。
- 方向：实现同 ID 更新事务：写 SNI、`gen+1`、清理诊断/探测/证书缓存并标记待验证。

## 3. 已确认事实（不计发现）

- Schema 字段存在且默认空串：`internal/store/schema/canonical.sql:76`。
- `AddEndpoint` 会写入调用方提供的 SNI（不做校验）：`internal/store/endpoints.go:164,198-201`。
- UI/读回路径能看到 SNI：`internal/store/endpoints.go:148-151`；前端展示见 `internal/api/web/index.html:880`。
- 测试仅验证 SNI 不改变 Origin、字段保留：`internal/runner/t3527_gap_b_test.go:834,846-847`；没有拨号级断言。

## 4. 未验证 / 限制

- UNVERIFIED：是否存在独立证书缓存/调度缓存以 SNI 为键；本次只证明数据面无 SNI 引用，未证明缓存实现不存在。
- UNVERIFIED：实际 TLS 握手在使用 IP Origin 时的失败表现；未连接任何上游。
- UNVERIFIED：UI 是否允许编辑 SNI；仅确认后端无同 ID 更新入口，未逐行审查前端表单。

## 5. 计数

- P0：0
- P1：5（SN-01、SN-02、SN-03、SN-04、SN-05）
- P2：1（SN-06）
