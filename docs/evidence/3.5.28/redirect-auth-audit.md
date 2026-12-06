# 3.5.28 G0 Redirect 认证审计（RoundTrip / Basic / Bearer / Token / no-reauth）

| 项目 | 值 |
|---|---|
| 代码基线 | `a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8` |
| 取证 HEAD | `d50bbcd7aada0b36bf49430a341a9ff9a5699a9e` |
| 任务书 | `docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md` |
| 任务书 Git Blob | `f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb` |
| 审查范围 | `internal/gateway/registryprivate.go`、`internal/gateway/registryauth.go`、`internal/gateway/gateway.go`、`internal/gateway/policy.go`、`internal/v2auth/policy.go`、`internal/v2auth/identity.go` 及相关测试 |
| 方法 | 只读静态审查 `RoundTrip()` 分支顺序、Context 标记、Challenge 处理与 Token/凭据流动路径；既有测试仅作覆盖证据，不声称本轮已执行 |
| 限制 | 未做运行时重定向抓包；未连接真实 CDN；未重新运行 `go test`。认证行为的“错误套用”结论为静态路径判定，运行时可行性未实测 |
| 作者 | Hermes G0 subagent |
| 生成日期 | 2026-12-06 |

## 1. `RoundTrip()` 的实际顺序

`registryAuthTransport.RoundTrip()`（`internal/gateway/registryprivate.go:181-331`）：

| 步骤 | 代码 | 说明 |
|---|---|---|
| 1 | `:181-182` | 调用方传入的 `IsRegistryRequest(req.Context())` 只决定是否进入该 Transport |
| 2 | `:183-184` | 无 Registry 标记直接 `rt.RoundTrip` |
| 3 | `:186` | **读取 `PolicyFromContext()`**，无策略则 503 `auth_policy_missing`（`:187-190`） |
| 4 | `:191-194` | 克隆请求、删除 `Authorization`，发匿名请求 |
| 5 | `:195-235` | 非 401/403 直接返回；401/403 才解析 WWW-Authenticate |
| 6 | `:219` | 无 Challenge 视为拒绝 |
| 7 | `:222-225` | `policy.Allows(Challenge Realm)` 复检 |
| 8 | `:226-235` | scope 校验、`authSnapshot()` |
| 9 | `:269-327` | 按 Challenge 类型走 Basic / Bearer / Token，再次发请求 |
| 10 | `:328-331` | 记录挑战 |

关键结论：**读取 `PolicySnapshot` 之前没有任何状态校验**；没有 Initial/Redirect 区分，也没有 `RedirectHopState`。与任务书要求的

```
IsRegistryRequest → 状态校验 → no-reauth 短路 → PolicyFromContext → 认证流程
```

（`docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md:1616-1633`）不一致。

## 2. 结论表

| 编号 | 结论 | 状态 | 证据 |
|---|---|---|---|
| C-01 | `RoundTrip()` 在读取 `PolicySnapshot` 前不校验不可伪造状态 | **CONTRADICTION** | `internal/gateway/registryprivate.go:186` |
| C-02 | 不存在 Initial/Redirect 阶段区分；无法判断本跳是首跳还是重定向 | **CONTRADICTION** | `internal/gateway/registryprivate.go:181-190` |
| C-03 | `CheckRedirect` 不写逐跳状态；无 `WithHopState`/`HopStateFromContext`/`NoReauthFromContext` | **CONTRADICTION** | `internal/gateway/gateway.go:284-292`；全仓库符号检索无结果 |
| C-04 | B/C 目标没有 no-reauth 短路：仍会匿名 → 401/403 → 重新认证 | **CONTRADICTION**（P0） | `internal/gateway/registryprivate.go:191-331` |
| C-05 | B/C 无策略时不会“只发一次匿名请求”，而是 503 拒绝 | **CONTRADICTION** | `internal/gateway/registryprivate.go:186-190` |
| C-06 | Basic / Bearer / Token 均无 no-reauth 短路；任何 401/403 都会触发认证流程 | **CONTRADICTION** | `internal/gateway/registryprivate.go:198-235`、`:269-327` |
| C-07 | 非源 Host 上 Bearer/Token 会用源策略取 Token 并发给目标 Host | **CONTRADICTION**（P0） | `internal/gateway/registryprivate.go:186-257`、`:334-338` |
| C-08 | Official Basic 因 Host 绑定被拒绝，不会跨 Host | **CONFIRMED** | `internal/gateway/registryprivate.go:382-388`；测试 `internal/gateway/privateauth_test.go:559-601` |
| C-09 | Registry 跨 Origin 重定向清 `Authorization`，不清 `Cookie`；CDN 才清 `Cookie` | **CONTRADICTION**（P1） | `internal/gateway/gateway.go:701-706` |
| C-10 | Token Redirect 清 `Authorization` 仅在 Host/scheme 变化时；从不清 `Cookie` | **CONFIRMED**（按任务书规则的缺口） | `internal/gateway/registryauth.go:246-249` |
| C-11 | Token Transport 不独立：`fetchToken()` 直接复用 Gateway 的 `t.base` 与同一连接池，Token 跳只检查 Token 3 跳上限 | **CONTRADICTION**（P1） | `internal/gateway/registryauth.go:238-251`、`:286-289`；`internal/gateway/gateway.go:266-283` |
| C-12 | Token cache 缺少 `Guard`/`Transport` generation 绑定 | **CONTRADICTION**（P2） | `internal/gateway/registryauth.go:29-39`、`internal/gateway/registryprivate.go:167-178` |
| C-13 | `VerifyCredential()` 构造的 plan 只有 `Upstream`，没有 `LogicalUpstream`；也未传 `ResolveTarget` 派生的官方 Origin | **CONTRADICTION**（P2） | `internal/gateway/registryprivate.go:565-570`、`:570` |
| C-14 | `withRegistryPolicy()` 委托 `v2auth.WithPolicy()`，由其隐式写入 `WithRegistry` 标记；没有独立的 `WithHopState` 写入口 | **CONFIRMED**（标记已写）/ **UNVERIFIED**（结构契约） | `internal/gateway/gateway.go:771-823`；`internal/v2auth/policy.go:200-203` |

## 3. 非源 Host 的 Token 流动

### 3.1 路径

`openUpstreamAs()` 写入源策略（`internal/gateway/gateway.go:1620`），Context 随请求进入重定向。重定向后的请求仍带源 `PolicySnapshot`：

1. `registryAuthTransport.RoundTrip()` 读到源策略（`internal/gateway/registryprivate.go:186`）。
2. 删除 `Authorization`，发匿名请求（`:191-194`）。
3. 目标 Host 返回 401 + `Bearer realm=...`（`:198-221`）。
4. `policy.Allows(realm)`（`:222-225`）判断的是**源策略**；若 `ch.Realm` 落在源 Realm 集合，放行。
5. `t.tokens.get(..., t.base, key, ch, scope, nil)`（`:240-257`），`key.Host` 为源 `p.LogicalHost`（`:167-179`）。
6. `sendBearer()` 将 Token 写入 `Authorization` 并 `t.base.RoundTrip(req)` 发到**当前目标 Host**（`:334-338`）。

### 3.2 对照：Basic

`credential()` 要求 `normalizeHostKey(targetHost) == normalizeHostKey(policy.LogicalHost)`（`internal/gateway/registryprivate.go:382-388`）。重定向到 `evil.example` 时 `hasCredential=false`，`directBasic()` 与后续流程都不发 Basic。既有测试只覆盖了这一条（`internal/gateway/privateauth_test.go:559-601`）。

### 3.3 结论

- Basic 跨 Host：**被拒绝**（CONFIRMED）。
- Bearer/Token 跨 Host：**源策略取 Token 后发给目标 Host**（CONTRADICTION，P0）。没有任何 `NoReauth`/hop state 在 `redirected==true` 时短路 `:269-327`。
- 未做运行时复现；静态路径确定存在。任务书 R0.26 要求 B/C 在 `NoReauth=true` 时跳过认证流程（`docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md:1623-1631`），当前代码无此分支。

## 4. Basic / Bearer / Token 短路

任务书要求（同上文件 `:1623-1631`）：

- no-reauth → Basic/Bearer/Token 全部直接返回匿名响应；
- 无策略：A/O/B 继续认证；C/Unknown 只发一次匿名请求。

实际代码：

- `:186` 无策略即 503，匿名请求都发不出；
- `:198` 只按响应状态码进入 Challenge 解析，没有 `NoReauthFromContext()`；
- `:210-213` / `:269-327` 三条认证分支都不看跳状态。

因此三类认证都没有短路。

## 5. Authorization / Cookie 处理

| 场景 | `Authorization` | `Cookie` | 证据 |
|---|---|---|---|
| Registry 跨 Origin | 删除 | **保留** | `internal/gateway/gateway.go:701-703`；`internal/v2auth/identity.go:282-285` |
| CDN（Blob） | 删除 | 删除 | `internal/gateway/gateway.go:701-706` |
| Token Redirect 跨 Host/scheme | 删除 | 保留 | `internal/gateway/registryauth.go:246-249` |
| Token Redirect 同 Host 同 scheme | 保留 | 保留 | `internal/gateway/registryauth.go:243-249` |
| 匿名首请求 | 预先删除 | 不处理 | `internal/gateway/registryprivate.go:191-194` |

`Plan.Header` 可携带 Cookie（`internal/gateway/gateway.go:1647-1651`），因此 Registry 跨 Origin 转发 Cookie 是可达路径。

## 6. Token Transport 复用

- `registryAuthTransport` 只有一个 `base RoundTripper` 字段（`internal/gateway/registryprivate.go:157-165`，字段在 `:158`）。
- `fetchToken()` 使用参数 `rt`（由 `t.base` 传入）新建 `http.Client`（`internal/gateway/registryauth.go:195,238-251`）。
- `tokens.get(..., t.base, ...)` 与 `t.base.RoundTrip(req)` 复用同一 Transport（`internal/gateway/registryprivate.go:242`、`:288`）。
- `t.base = meter`，而 `meter` 包在 `cli.Transport` 上（`internal/gateway/gateway.go:266-283`），即 Gateway 与 Token 共用同一连接池。
- Token 的 `CheckRedirect` 只校验 `RedirectToken` 3 跳与同 Origin（`internal/gateway/registryauth.go:240-250`），不走 Gateway 的 `CheckRedirect`，因此也不受 CDN/Registry 分类影响。

结论：Token Transport 与 Gateway Transport 同池，Token Guard 独立性未实现。

## 7. Token Cache 与凭据身份

`tokenKey`（`internal/gateway/registryauth.go:29-39`）绑定：

`SourceID / EndpointID / EndpointGen / Host / Realm / Service / Scope / CredGen / PolicyGen`

- `CredGen` 与 `Host` 的隔离测试存在（`internal/gateway/tokencache_reuse_test.go:13-109`）；未覆盖 Guard/Transport generation 或 EndpointGen 独立失效语义。
- `EndpointGen` 与 `PolicyGen` 使策略/凭据变更后失效。
- **缺少 Guard/Transport generation**（任务书 `docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md:1381`）。

已有隔离测试：

- `TestTokenCacheSeparatesHosts`：`internal/gateway/tokencache_reuse_test.go:13-59`
- `TestTokenCacheSeparatesCredGenerations`：`internal/gateway/tokencache_reuse_test.go:62-109`
- `TestBearerTransportTokenCacheSeparatesSources`：`internal/gateway/registryauth_test.go:142-189`
- `TestTokenKeyIncludesEndpoint`：`internal/gateway/registryauth_test.go:561-581`
- `TestTokenCacheHardLimit`：`internal/gateway/registryauth_test.go:24`

这些测试覆盖 Host/CredGen/Source/Endpoint/PolicyGen 隔离与 LRU，未覆盖 Guard/Transport generation，也未覆盖 B/C no-reauth。

## 8. 发现清单（新增 R-02/R-04/R-05；其余为交叉引用）

### P0

| 编号 | 发现 | 证据 | 影响 |
|---|---|---|---|
| R-02 | 没有 `RedirectHopState`/no-reauth 机制；`RoundTrip()` 无条件读源策略并进入认证流程。重定向到非源 Host 后，Bearer/Token 仍可能为源 Realm 取 Token 并发给目标 Host | `internal/gateway/registryprivate.go:186-257`、`:334-338`；`internal/gateway/gateway.go:284-292`、`:701-709` | 认证身份与重定向目标解耦：源 Registry 的 Token 可被送入 CDN/外部 Host 的 401 Challenge；B/C 的“单次匿名、不认证”保证不存在 |

### P1

| 编号 | 发现 | 证据 | 影响 |
|---|---|---|---|
| R-04 | Registry 跨 Origin 重定向不清 `Cookie`；Token Redirect 从不清 `Cookie` | `internal/gateway/gateway.go:701-706`；`internal/gateway/registryauth.go:243-249` | 跨 Origin 转发会泄露随 `Plan.Header` 传入的 Cookie；与任务书跨源清认证和 Cookie 要求（`docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md:1680`，另见 `:1588`、`:1602`）冲突 |
| R-05 | Token Transport/连接池与 Gateway 共用；Token 跳没有独立 Guard，只用 `RedirectToken` 3 跳与同 Origin 检查 | `internal/gateway/registryauth.go:238-251`、`:286-289`；`internal/gateway/gateway.go:266-283` | Token 请求受 Gateway Transport/Pool 的限制、观测和故障域影响；任务书“Token Guard/Transport/连接池始终独立”（`:1355`）未实现 |

### P2

以下两条在 `registry-token-path-inventory.md` 中登记为新增发现，此处仅交叉引用，不重复计数：

| 编号 | 发现 | 证据 |
|---|---|---|
| R-10 | Token cache key 缺少 Guard/Transport generation | `internal/gateway/registryauth.go:29-39`、`internal/gateway/registryprivate.go:167-178` |
| R-11 | `VerifyCredential()` 的 plan 缺少 `LogicalUpstream`，未按 `ResolveTarget()` 派生官方 Origin | `internal/gateway/registryprivate.go:565-570` |

## 9. 限制

- 未重新执行 `go test`；上述“既有测试”只表示测试代码存在且与结论相关。
- 未做真实重定向认证抓包；C-07 为静态路径结论。
- `FakeIP` 字面量与 Canary 分族不在本文件验证范围，相关能力在基线中尚未实现。
