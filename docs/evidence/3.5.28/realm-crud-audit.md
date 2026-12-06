# 3.5.28 G0 Realm CRUD 与旧 API 专项取证

- 项目：`mirror-lens`
- 版本：`3.5.28`
- G0 ID：`G0-3.5.28-20261206`
- 代码基线：`a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8`
- G0 HEAD：`d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`
- 工作树：`/opt/data/cache/scratch/g0-baseline`
- 任务书：`docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md`
- 任务书 Blob：`f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb`
- 审查范围：任务书 §3.8.1-§3.8.8、§6.5 `:1938-1940`；代码范围 `internal/api/api.go`、`internal/api/policy.go`、`internal/api/endpoints.go`、`internal/api/web/settings.html`、`internal/store/policy.go`、`internal/store/endpoints.go`、`internal/store/hostcaps.go`、`internal/store/schema/canonical.sql`。
- 方法：只读静态代码审查；逐路由、逐 handler、逐 Store 方法、逐错误码对照任务书；每条结论给出 `文件:行号`；不把设计文字当实现事实；不把静态审查写成运行时测试通过。未修改生产代码、测试、Schema、配置、CI；未提交、未推送。
- 判定口径：结论表的 `CONFIRMED` 表示该行“审查命题”成立，`CONTRADICTION` 表示命题被代码反证，`UNVERIFIED` 表示静态审查无法证明；发现清单的 `CONTRADICTION` 表示代码与任务书要求冲突。
- 限制：未执行真实 HTTP 请求；未启动服务；未构造数据库异常。状态码结论来自 handler 的 `writeJSON` 分支。行号为 HEAD `d50bbcd...`，`git diff a5be2d4..HEAD -- internal cmd` 为空。
- 生成日期：`2026-12-06`
- 作者：`Hermes G0 subagent`

## 1. 结论总表

| 编号 | 审查命题 | 判定 | 任务书要求 | 代码锚点 |
|---|---|---|---|---|
| RCA-01 | 存在 Endpoint 级 Realm CRUD 路径 `/api/sources/{id}/endpoints/{eid}/realm-policy` | `CONTRADICTION` | 必须提供 GET/PUT/PATCH/DELETE | `internal/api/endpoints.go:105-161`；任务书 `:772-781` |
| RCA-02 | Endpoint 子资源仍只有 `diagnostics`/`enabled`/`preferred` | `CONFIRMED` | 不得用 Node 级写接口替代 | `internal/api/endpoints.go:105-161` |
| RCA-03 | 对 `/realm-policy` 的实际请求返回明确 404，而不是 Endpoint 级错误码 | `CONFIRMED` | 404 `realm_endpoint_not_found` 等稳定错误码 | `internal/api/endpoints.go:159-160` |
| RCA-04 | 旧 `/api/policies/{id}` PUT/PATCH/DELETE 仍注册且可执行 | `CONFIRMED` | 必须统一返回 409 `legacy_policy_endpoint_required` | `internal/api/api.go:244-245`；`internal/api/policy.go:81-110` |
| RCA-05 | `internal/api/policy.go` 写分支仍调用 Node 级 `SetRealmPolicy()`/`DeleteRealmPolicy()` | `CONFIRMED` | 必须删除或改为拒绝，不得 fan-out | `internal/api/policy.go:91`、`:100` |
| RCA-06 | 旧 PUT/PATCH/DELETE 返回 200 成功，而不是 409 拒绝 | `CONFIRMED` | 409 | `internal/api/policy.go:97`、`:110` |
| RCA-07 | 旧写接口请求体不含 `endpoint_id`、`expected_policy_gen` | `CONFIRMED` | Endpoint ID 必填/可校验；`expected_policy_gen` 可选 | `internal/api/policy.go:81-89` |
| RCA-08 | 旧写接口响应不含 `endpoint_id`、`policy_gen`、`reason` | `CONFIRMED` | 响应必须带 `endpoint_id`，旧响应不得省略投影来源 | `internal/api/policy.go:80`、`:97`、`:110`；`internal/store/policy.go:26-34` |
| RCA-09 | `SetRealmPolicy()` 只校验 Node `archived`，不校验 Endpoint 归属/退役 | `CONFIRMED` | 事务内校验 Node 未退役、Endpoint 归属、Endpoint 未退役 | `internal/store/policy.go:247-268`；任务书 `:805-807` |
| RCA-10 | `SetRealmPolicy()` 只校验 Host cap 存在，不校验 Host cap `enabled` | `CONFIRMED` | `enabled=0` 允许编辑但不得改为 1 | `internal/store/policy.go:263-277`；任务书 `:808-809` |
| RCA-11 | 无 `expected_policy_gen` 校验或 CAS | `CONFIRMED` | 不匹配返回 409 `realm_policy_gen_conflict` | `internal/api/policy.go:81-89`；`internal/store/policy.go:235-300`；全仓搜索 0 命中 |
| RCA-12 | `DeleteRealmPolicy()` 不校验 Node 状态、Endpoint 归属、Endpoint 退役、Host cap | `CONFIRMED` | 全部必须在同一 `BEGIN IMMEDIATE` 内重验 | `internal/store/policy.go:716-742` |
| RCA-13 | `SetRealmPolicy()` 的 Host cap 副作用会强制 `enabled=1`，复活 disabled Host | `CONFIRMED` | `enabled` 必须保持原值 | `internal/store/policy.go:275-277`；任务书 `:848` |
| RCA-14 | `DeleteRealmPolicy()` 缺少 caps/health/recovery 副作用 | `CONFIRMED` | 必须补齐 | `internal/store/policy.go:726-741`；任务书 `:858` |
| RCA-15 | 旧写接口的审计明细无 Endpoint ID/`policy_gen` | `CONFIRMED` | 审计必须记录 `endpoint_id`、`host`、动作、旧/新 Realm、`policy_gen`、操作者 | `internal/api/policy.go:135-152`；任务书 `:853` |
| RCA-16 | 旧写接口成功只调 `Engine.Changed()`，未调 `Engine.InvalidateSource()` | `CONFIRMED` | COMMIT 后必须失效 Node 在途票据/当前 Round | `internal/api/policy.go:95`、`:108`；`internal/runner/runner.go:126-145`；任务书 `:854` |
| RCA-17 | UI 仍直接调用旧 `/api/policies/{id}` PUT/DELETE | `CONFIRMED` | 旧 Node 级写接口不得保留旁路 | `internal/api/web/settings.html:530-533`、`:544`；任务书 `:894` |
| RCA-18 | Endpoint 级错误码全部未实现 | `CONFIRMED` | 8 个稳定错误码 | `internal` 全仓搜索 0 命中；任务书 `:899-908` |
| RCA-19 | 旧接口把 Store 错误一律映射 400/404，没有稳定 `error` code 字段 | `CONFIRMED` | 稳定错误码 + 指定 HTTP | `internal/api/policy.go:72-74`、`:92`、`:101-106` |
| RCA-20 | Endpoint 级 Realm 写入的完整副作用不存在 | `CONFIRMED` | 策略行、caps、health、recovery、事件、缓存同一事务 | `internal/api/endpoints.go:105-161`；任务书 `:845-856` |

## 2. 路由与入口清单

### 2.1 已注册路由

`internal/api/api.go:234-245`：

```go
mux.HandleFunc("/api/sources", guard(csrf(s.sources)))
mux.HandleFunc("/api/sources/", guard(csrf(s.sourceItem)))
mux.HandleFunc("/api/nodes", guard(csrf(s.nodes)))
mux.HandleFunc("/api/nodes/", guard(csrf(s.nodesItem)))
mux.HandleFunc("/api/policies", guard(csrf(s.policies)))
mux.HandleFunc("/api/policies/", guard(csrf(s.policyItem)))
mux.HandleFunc("/api/policy-audit", guard(s.policyAudit))
```

- `/api/policies` 只允许 GET：`internal/api/policy.go:17-19` 对其他方法返回 405。
- `/api/policies/` 的 handler `policyItem` 处理 GET/PUT/PATCH/DELETE：`internal/api/policy.go:69-113`。
- 没有 `/api/sources/{id}/endpoints/{eid}/realm-policy` 注册；`sourceItem` 分流到 `sourceEndpoints` 后，`parts[3]` 的 switch 没有 `realm-policy` 分支（`internal/api/endpoints.go:105-161`）。

### 2.2 Endpoint 子资源实际允许的操作

`internal/api/endpoints.go:31-75`：

- `GET /api/sources/{id}/endpoints`：`ListEndpoints(id)`；
- `POST /api/sources/{id}/endpoints`：请求体仅 `url`、`tls_server_name`（`:41-44`），调用 `AddEndpoint`（`:63`）；
- 没有 `PUT` 批量更新分支，`default` 返回 405（`:71-72`）。

`internal/api/endpoints.go:87-100`：

- `DELETE /api/sources/{id}/endpoints/{eid}`：调用 `RetireEndpoint(eid)`（`:92`）。

`internal/api/endpoints.go:105-161`：

- `diagnostics`：GET；
- `enabled`：PUT；
- `preferred`：PUT；
- `default`：404 `{"error":"not found"}`（`:159-160`）。

因此，`PUT /api/sources/1/endpoints/2/realm-policy?host=docker.io` 会进入 `parts[3]=="realm-policy"` 的 `default`，返回 **404 `not found`**，不是 `realm_policy_not_found`，也不是 405。该行为由 `internal/api/endpoints.go:159-160` 直接确定。

判定：Endpoint 级 Realm CRUD 入口不存在；任务书 `:772-781` 未实现。`CONTRADICTION`。

## 3. 旧 Node 级写接口

### 3.1 请求前置校验

`internal/api/policy.go:48-68`：

```go
id := ...
host := ...
if host == "" { 400 }
if r.Method != http.MethodGet {
    if _, serr := s.st.GetSource(id); serr != nil { 404 "Source 不存在" }
    if _, herr := s.st.GetSourceHost(id, host); herr != nil { 400 "host 不属于该 Source" }
}
```

- 非 GET 才做 `GetSource`/`GetSourceHost`。
- 两个查询在 handler 中、事务外执行（`:60`、`:64`）；Store 写方法不会复用这两个结果，也没有 Endpoint 身份。
- GET 不做 Source 状态校验（`:59-68` 的条件只覆盖非 GET）。

### 3.2 PUT/PATCH

`internal/api/policy.go:81-97`：

```go
case http.MethodPut, http.MethodPatch:
    var in struct {
        PrimaryRealm string   `json:"primary_realm"`
        ExtraRealms  []string `json:"extra_realms"`
    }
    decode ...
    old, _ := s.st.GetRealmPolicy(id, host)
    if err := s.st.SetRealmPolicy(id, host, in.PrimaryRealm, in.ExtraRealms); err != nil {
        400
    }
    s.eng.Changed()
    s.audit(...)
    200 {"ok": true}
```

事实：

- 请求体没有 `endpoint_id`、没有 `expected_policy_gen`、没有 `confirm`。
- `host` 只来自 query；请求体不能带 `host`，也没有 query/body 冲突检查。
- 调用的是 Node 级 `SetRealmPolicy(id, host, ...)`（`:91`），不是 Endpoint 级方法。
- 错误全部 400（`:92`），没有 409 `legacy_policy_endpoint_required`，没有 `realm_policy_gen_conflict`。
- 成功只 `s.eng.Changed()`（`:95`），没有 `InvalidateSource(id)`。
- 审计 `policyAuditDetail(host, old, ...)` 只写 Host 和旧/新 Realm（`:96`、`:135-152`）。

### 3.3 DELETE

`internal/api/policy.go:98-110`：

```go
case http.MethodDelete:
    old, _ := s.st.GetRealmPolicy(id, host)
    if err := s.st.DeleteRealmPolicy(id, host); err != nil {
        if ErrPolicyMissing { 404 }
        400
    }
    s.eng.Changed()
    s.audit(...)
    200 {"ok": true}
```

- 没有 `confirm=true` 要求；DELETE 删除 Node 下该 Host 的全部 Endpoint 策略行（`internal/store/policy.go:726-727`）。
- 成功 200，不是 409 `legacy_policy_endpoint_required`。
- 错误 404/400，无稳定错误码字段。
- 审计无 `endpoint_id`、无 `policy_gen`（`internal/api/policy.go:109`、`:135-152`）。

### 3.4 旧接口仍被 UI 调用

`internal/api/web/settings.html:525-537`：

```js
await api('/api/policies/' + POL.edit + '?host=' + encodeURIComponent(POL.host), {
  method: 'PUT',
  body: JSON.stringify({ primary_realm: ..., extra_realms: extra })
});
```

`internal/api/web/settings.html:540-549`：

```js
await api('/api/policies/' + POL.edit + '?host=' + encodeURIComponent(POL.host), {method:'DELETE'});
```

因此不是“新 UI 不调用、旧 API 仍可写”的纯遗留旁路；基线 UI 自己仍在使用 Node 级写接口（任务书 `:894` 明确禁止）。

## 4. Store 方法校验解剖

### 4.1 `SetRealmPolicy()`

`internal/store/policy.go:235-300`：

| 步骤 | 代码事实 | 是否在事务内 | 是否符合任务书 |
|---|---|---|---|
| host 规范化 | `normalizePolicyHost(rawHost)`（`:236`） | 事务外 | 基本符合 |
| 开事务 | `s.db.Begin()`（`:240`） | — | `CONTRADICTION`：必须 `BEGIN IMMEDIATE` |
| 读 Node | `SELECT 1,status,base_url FROM sources WHERE id=?`（`:247`） | 是 | 只查存在/archived/HTTP |
| 拒绝 archived | `status=="archived"` → `ErrArchived`（`:260-262`） | 是 | 只覆盖 archived，不覆盖 retired |
| 读 Host cap | `SELECT 1 FROM source_host_caps WHERE source_id=? AND host=?`（`:263`） | 是 | 只查存在，不查 `enabled` |
| 读 Endpoint | 无 | — | 缺失：无 `endpoint_id`、无归属、无退役 |
| 读策略行 | 无目标行读取 | — | 缺失：无 `expected_policy_gen` |
| 写入 | `setRealmPolicyTx(tx, sourceID, host, ...)`（`:269`） | 是 | Node×Host fan-out，不是目标行 |
| caps 副作用 | `UPDATE source_host_caps SET enabled=1,...`（`:275-277`） | 是 | `enabled` 错误 |
| scoped health | `DELETE FROM source_health_scope ...`（`:279-282`） | 是 | 存在，Node×Host |
| docker/ghcr health | `DELETE FROM source_health ...`（`:283-291`） | 是 | 存在，Node 级 family |
| recovery | `UPDATE registry_host_recovery ...`（`:292-296`） | 是 | 存在，Node×Host |
| 事件 | `recordPolicyChangeTx(tx, sourceID)`（`:297`） | 是 | 存在，Node 级无 Endpoint 明细 |
| 提交 | `tx.Commit()`（`:300`） | — | 普通事务 |

关键缺失：

- 没有 `endpoint_id` 参数，因此“Endpoint 归属”“Endpoint 退役”“目标 `(endpoint_id, host)` 行”在签名层面就不可能校验。
- 没有 `expected_policy_gen` 参数，无法做并发 CAS。
- Host cap 的 `enabled` 未读取；`enabled=0` 的 Host 可被编辑，并在 `:275` 被改回 1。
- `status` 只拒绝 `archived`（`:260`），不检查 `sources.retired`；`RetireNode()` 只把 `retired` 置 1（`internal/store/endpoints.go:466-476`），不一定把 `status` 改为 `archived`。
- HTTP Realm 例外使用 `sources.base_url`（`:247`、`:255`、`:512-518`），不是目标 Endpoint 的 `origin`/`allow_plain_http`。
- 所有校验在普通 `*sql.Tx` 中，不是 `*sql.Conn + BEGIN IMMEDIATE`。

### 4.2 `DeleteRealmPolicy()`

`internal/store/policy.go:716-742`：

| 步骤 | 代码事实 | 是否符合任务书 |
|---|---|---|
| host 规范化 | `normalizePolicyHost`（`:717`） | 基本 |
| 开事务 | `s.db.Begin()`（`:721`） | `CONTRADICTION` |
| 读 Node | 无 | 缺失：不校验存在/archived/retired |
| 读 Endpoint | 无 | 缺失：不校验归属/退役 |
| 读 Host cap | 无 | 缺失：不校验 `source_host_caps` |
| 读策略行/代次 | 无 | 缺失：无 `expected_policy_gen` |
| 删除 | `DELETE ... WHERE host=? AND endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=?)`（`:726-727`） | Node×Host 全删，非目标行 |
| 行数 | `n==0` → `ErrPolicyMissing`（`:735-737`） | 存在 |
| 事件 | `recordPolicyChangeTx`（`:738`） | 存在，Node 级 |
| caps/health/recovery | 无 | 缺失 |
| 提交 | `tx.Commit()`（`:741`） | 普通事务 |

### 4.3 `AddSourceHost()` 不是 Endpoint 级 Realm CRUD

`internal/store/hostcaps.go:411-501` 使用 `beginImmediate()`（`:417`），但：

- 它写的是 `(source_id, host)` 的 Host 关系（`:445-448`）；
- Realm 写入为 `INSERT ... SELECT id ... FROM source_endpoints WHERE node_id=?`（`:451-457`），是 Node 下全部 Endpoint 的 fan-out，不是目标 `(endpoint_id, host)`；
- 它把 caps `enabled=1`（`:445-448`），与“策略编辑不得重新授权 Host”冲突（任务书 `:809`）。
- 因此它不能作为 Endpoint 级 CRUD 的替代入口。

## 5. 任务书错误码对照

任务书 `:899-908` 的 8 个错误码在 `internal` 生产代码中的命中情况：

| 任务书错误码 | HTTP | 代码命中 | 实际行为 |
|---|---|---|---|
| `realm_endpoint_not_found` | 404 | 0 | `/realm-policy` 子路径直接 404 `not found` |
| `realm_endpoint_retired` | 409 | 0 | 无 Endpoint ID 校验，无法返回 |
| `realm_host_not_in_caps` | 400 | 0 | 旧接口返回中文 `host 不属于该 Source` 或 Store 错误字符串 |
| `realm_policy_not_found` | 404 | 0 | 旧 GET 返回中文 `策略不存在`；DELETE 同 |
| `realm_policy_gen_conflict` | 409 | 0 | 无 `expected_policy_gen` |
| `legacy_policy_endpoint_required` | 409 | 0 | 旧写接口仍 200 成功 |
| `realm_invalid` | 400 | 0 | Realm 校验错误由 `normalizePolicyRealms` 返回普通错误，handler 统一 400 |
| `realm_preferred_conflict` | 500 | 0 | 多个 preferred 静默 `LIMIT 1`（见 `realm-summary-audit.md`） |

搜索方式：`search_files(pattern='realm_endpoint_not_found|realm_endpoint_retired|realm_host_not_in_caps|realm_policy_not_found|realm_policy_gen_conflict|legacy_policy_endpoint_required|realm_invalid|realm_preferred_conflict|expected_policy_gen', path='internal')`，`total_count: 0`。

注意：`realm_policy_missing`/`no_preferred_enabled_endpoint` 也不在错误码表中，但它们是摘要 `reason`，搜索同样 0 命中；这说明摘要 DTO 也未实现。

## 6. Endpoint 级写入副作用核对

任务书 §3.8.4 `:845-856` 要求 Endpoint 级 PUT/PATCH/DELETE 在同一 `BEGIN IMMEDIATE` 内完成：

| 副作用 | 任务书要求 | 基线 Endpoint 级 | 基线旧 Node 级 `SetRealmPolicy()` | 基线旧 Node 级 `DeleteRealmPolicy()` |
|---|---|---|---|---|
| 策略行 | 只改目标 `(endpoint_id,host)` | 无入口 | Node 下全部 Endpoint 行（`internal/store/policy.go:269`、`:307-350`） | Node×Host 全删（`:726-727`） |
| `policy_gen` | 写入 bump 目标行 | 无入口 | 全部 Endpoint 行各自 +1（`:332-340`） | 不涉及 |
| caps `effective_status`/`path` | 置 Unknown/空 | 无入口 | 是（`:275-277`） | 否 |
| caps `enabled` | 保持原值 | 无入口 | 强制 1（`:275`） | 否 |
| `source_health_scope` | 删除 Node×Host | 无入口 | 是（`:279-282`） | 否 |
| `source_health` docker/ghcr | 条件删除 | 无入口 | 是（`:283-291`） | 否 |
| `registry_host_recovery` | 重置 | 无入口 | 是（`:292-296`） | 否 |
| `source_events` | 每次成功一条 | 无入口 | 是，Node 级（`:297`、`:354-358`） | 是，Node 级（`:738`） |
| 审计 | `endpoint_id`/host/动作/旧新/`policy_gen`/操作者 | 无入口 | 仅 host/旧新（`internal/api/policy.go:135-152`） | 仅 host/旧新 |
| 缓存 | COMMIT 后 `InvalidateSource(node_id)` | 无入口 | `Changed()`（`internal/api/policy.go:95`） | `Changed()`（`:108`） |

结论：

- 旧 `SetRealmPolicy()` 的副作用“数量”较完整，但作用域是 Node×Host、`enabled` 会复活、审计缺 Endpoint、缓存粒度错。
- 旧 `DeleteRealmPolicy()` 只有策略行和事件，缺 caps/health/recovery/审计明细/缓存失效。
- Endpoint 级写入完全不存在，无法“补齐副作用且不复活 disabled Host”。

## 7. §6.5 `:1938-1940` 逐项回答

| 任务书行 | 问题 | 结论 | 证据 |
|---|---|---|---|
| `:1938` | `DeleteRealmPolicy()` 是否仍按 Node×Host 删除全部 Endpoint 行 | `CONFIRMED`：是 | `internal/store/policy.go:726-727` |
| `:1938` | 是否缺少健康/能力/恢复副作用 | `CONFIRMED`：是 | `internal/store/policy.go:738-741`；无 caps/health/recovery SQL |
| `:1939` | API 是否存在按 Endpoint 编辑 Realm 的入口 | `CONTRADICTION`：不存在 | `internal/api/endpoints.go:105-161`；`internal/api/api.go:234-245` |
| `:1939` | `internal/api/policy.go` 是否仍调用 Node 级 `SetRealmPolicy()` | `CONFIRMED`：是 | `internal/api/policy.go:91` |
| `:1939` | 旧 `/api/policies/{id}` 的 PUT/PATCH/DELETE 是否仍可执行 | `CONFIRMED`：是，且返回 200 | `internal/api/policy.go:81-110`；`internal/api/api.go:244-245` |
| `:1940` | Endpoint 级 Realm 错误码是否在事务内校验 | `CONTRADICTION`：错误码全无 | `internal` 搜索 0 命中；任务书 `:899-908` |
| `:1940` | Endpoint 归属是否在事务内校验 | `CONTRADICTION`：无 `endpoint_id` 参数 | `internal/store/policy.go:235`；`internal/api/policy.go:81-89` |
| `:1940` | Endpoint 退役是否在事务内校验 | `CONTRADICTION`：无 | `internal/store/policy.go:247-268` |
| `:1940` | Host cap 是否在事务内校验 | `CONFIRMED`（仅存在性）：`SetRealmPolicy()` 是；`DeleteRealmPolicy()` 否 | `internal/store/policy.go:263-268`、`:716-742` |
| `:1940` | `expected_policy_gen` 是否在事务内校验 | `CONTRADICTION`：全仓 0 命中 | `internal/api/policy.go:81-89`；`internal/store/policy.go:235-300` |
| `:892` | 旧 PUT/PATCH/DELETE 是否统一 409 `legacy_policy_endpoint_required` | `CONTRADICTION`：200 成功 | `internal/api/policy.go:97`、`:110` |
| `:893` | `SetRealmPolicy()`/`DeleteRealmPolicy()` 生产调用是否为零 | `CONTRADICTION`：`policyItem` 仍调用，UI 仍调用 | `internal/api/policy.go:91`、`:100`；`internal/api/web/settings.html:530`、`:544` |
| `:894` | `policyItem` 写分支是否删除或改为拒绝 | `CONTRADICTION`：保留完整写分支 | `internal/api/policy.go:81-110` |
| `:798` | 旧响应是否带 `endpoint_id` | `CONTRADICTION`：`RealmPolicy` 无该字段 | `internal/store/policy.go:26-34`；`internal/api/policy.go:80` |

## 8. 发现清单

### P1

#### G0-REALM-P1-08 Endpoint 级 Realm CRUD 完全缺失，旧 Node 级写接口仍生产可达且无 Endpoint 级校验/错误码

- 事实：无 `/api/sources/{id}/endpoints/{eid}/realm-policy` 分支（`internal/api/endpoints.go:105-161`）；旧 `/api/policies/{id}` PUT/PATCH/DELETE 仍执行（`internal/api/policy.go:81-110`），调用 Node 级 `SetRealmPolicy()`/`DeleteRealmPolicy()`（`:91`、`:100`），返回 200 而非 409（`:97`、`:110`）；UI 仍调用旧接口（`internal/api/web/settings.html:530-533`、`:544`）。
- 事实：`SetRealmPolicy()` 签名只有 `sourceID/host/primary/extra`（`internal/store/policy.go:235`）；无 Endpoint 归属/退役读取（`:247-268`）；Host cap 只查存在（`:263`）；无 `expected_policy_gen`（全仓 0 命中）；`DeleteRealmPolicy()` 无任何 Node/Endpoint/Host 校验（`:716-742`）；8 个稳定错误码全无（任务书 `:899-908`）。
- 影响：无法按 Endpoint 编辑；旧接口继续 fan-out 覆盖 Node 内独立策略，并可复活 disabled Host（`internal/store/policy.go:275-277`）；Node 内非目标 Endpoint、退役 Endpoint 均会被旧 API 路径写入；并发编辑无 CAS；错误只能靠中文文本，无法稳定客户端处理。
- 任务书：`:772-781`、`:801-812`、`:892-908`、`:1939-1940`。
- 判定：`CONTRADICTION`；P1。

### P2

#### G0-REALM-P2-02 API 审计缺少 Endpoint ID/策略代次，UI 仍调用旧写接口

- 事实：`policyAuditDetail()` 只拼 Host 与 Realm 字符串（`internal/api/policy.go:135-152`）；事件表只写 Node 级 `policy_change`（`internal/store/policy.go:354-358`）；UI 的 `savePolicy`/`deletePolicy` 仍调用 `/api/policies/{id}`（`internal/api/web/settings.html:530-533`、`:544`）。
- 影响：审计无法回答“哪个 Endpoint 的哪一代策略被改”；旧 UI 旁路持续存在。
- 任务书：`:852-853`、`:894`。
- 判定：`CONTRADICTION`；P2。

## 9. 未决/未验证

- `UNVERIFIED`：旧 PUT/PATCH/DELETE 在实际 HTTP 层是否被 CSRF/权限中间件额外拒绝；本次只核对 handler 分支，`guard(csrf(...))` 不改变“方法可执行”的结论（`internal/api/api.go:244-245`）。
- `UNVERIFIED`：`SetRealmPolicy()` 在 `source_host_caps.enabled=0` 时是否一定把 Host 复活；SQL 明确 `SET enabled=1`（`internal/store/policy.go:275`），但未做运行时验证该 Host 是否会被后续调度器立即使用。
- `UNVERIFIED`：`DeleteRealmPolicy()` 删除全部 Endpoint 行后，运行时是否立即 fail closed；`ResolveTarget()` 在无行时返回 `ErrPolicyMissing`（`internal/store/policy.go:135-137`），静态方向是 fail closed，未做运行时测试。
