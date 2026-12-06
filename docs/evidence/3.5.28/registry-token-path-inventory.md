# 3.5.28 G0 Registry Token 路径清单

| 项目 | 值 |
|---|---|
| 代码基线 | `a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8` |
| 取证 HEAD | `d50bbcd7aada0b36bf49430a341a9ff9a5699a9e` |
| 任务书 | `docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md` |
| 任务书 Git Blob | `f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb` |
| 审查范围 | Token 获取与重定向：`internal/gateway/registryauth.go`、`internal/gateway/registryprivate.go`、`internal/gateway/gateway.go`、`internal/v2auth/identity.go`、`internal/v2auth/policy.go` 及 Token 测试 |
| 方法 | 只读静态审查：逐段核对 `fetchToken()`、Token Redirect、Token cache、Authorization/Cookie、Transport 复用与身份构造 |
| 限制 | 未抓真实 Token 响应；未重新执行 `go test`；FakeIP 运行时分类未实现；结论只针对该代码基线/HEAD |
| 作者 | Hermes G0 subagent |
| 生成日期 | 2026-12-06 |

## 1. Token 路径总览

```
openUpstreamAs()
  └─ withRegistryPolicy(ctx, plan, sourceID, policyHost, upstream)   gateway.go:1620, :756-823
       ├─ policies.Resolve / ResolveTarget → PolicySnapshot           gateway.go:771-791
       ├─ v2auth.WithPolicy(WithIdentity(...))  → 写 Registry 标记    gateway.go:820-822, policy.go:200-203
       └─ identity 由 policyHost 构造                                  gateway.go:812-817
            ↓
registryAuthTransport.RoundTrip()                                      registryprivate.go:181-331
  ├─ IsRegistryRequest?                                                :182-184
  ├─ PolicyFromContext()（无策略 503）                                 :186-190
  ├─ 删 Authorization 后匿名请求                                      :191-194
  ├─ 401/403 → 解析 WWW-Authenticate                                   :198-235
  ├─ policy.Allows(ch.Realm) 复检                                      :222-225
  ├─ tokens.get / fetchToken                                           :240-257
  └─ sendBasic / sendBearer / sendToken 重发                          :269-327
```

## 2. `fetchToken()` 逐段清单

`internal/gateway/registryauth.go:195-284`：

| 步骤 | 代码 | 行为 |
|---|---|---|
| 1 | `:196-197` | `url.Parse(ch.Realm)`，解析失败视为拒绝 |
| 2 | `:200-206` | 拼 `service`、`scope` Query；**不带 Cookie、不带 Basic** |
| 3 | `:207` | `GET` |
| 4 | `:209-227` | 按 CredentialSnapshot 选择凭据：Official Basic、Official Bearer、Candidate Basic/Bearer |
| 5 | `:230-237` | 构造请求并写 `Authorization`（Basic/Bearer） |
| 6 | `:238-240` | `client = &http.Client{Transport: rt, CheckRedirect: ...}`，**复用 Gateway Transport** |
| 7 | `:241-250` | `CheckRedirect`：校验 `RedirectPolicy(RedirectToken, req.Method, via[i-1].URL, req.URL, i)`；上限 3 跳；失败拒绝 |
| 8 | `:251-260` | `client.Do`；401/403 报错；非 2xx 报错 |
| 9 | `:261-284` | 解析 `token/expires_in`；空 token 报错（`:266`；基线未校验 `Content-Type`，属缺口） |

Token Redirect 的实际规则（`internal/v2auth/identity.go:259-273`）：

- 同 Origin HTTPS 允许；同 Host HTTP 仅当 HTTP Realm 已被授权；
- 不同端口、跨 Host、HTTP→HTTPS、HTTPS→HTTP 一律拒绝；
- 只在 Host/scheme 变化时清 `Authorization`（`registryauth.go:246-249`）；
- **从不清 `Cookie`**（`fetchToken()` 本来也不携带 Cookie）。

## 3. Token Cache

`internal/gateway/registryauth.go:29-39` 的 `tokenKey`：

| 字段 | 绑定对象 |
|---|---|
| `SourceID` | 源身份（官方为 0，候选为 Source ID） |
| `EndpointID` / `EndpointGen` | Endpoint 及其代际 |
| `Host` | 源 `LogicalHost` |
| `Realm` / `Service` / `Scope` | Token 端点与授权范围 |
| `CredGen` | 凭据代际 |
| `PolicyGen` | 策略代际 |
| **Guard/Transport generation** | **不存在** |

缓存实现：

- `get()`：`registryauth.go:117-154`，命中校验 `valid`；失败退避由 `negCache` 实现（`registryprivate.go:70-87`）；
- `invalidate()`：`:157-187`；
- LRU 上限 `defaultTokenCacheMax=1024`：`registryauth.go:60`；
- 失败退避 30s→5m：`registryprivate.go:70-87`。

既有隔离测试：

- `TestTokenCacheSeparatesHosts`：`internal/gateway/tokencache_reuse_test.go:13-59`
- `TestTokenCacheSeparatesCredGenerations`：`internal/gateway/tokencache_reuse_test.go:62-109`
- `TestBearerTransportTokenCacheSeparatesSources`：`internal/gateway/registryauth_test.go:142-189`
- `TestTokenKeyIncludesEndpoint`：`internal/gateway/registryauth_test.go:561-581`
- `TestTokenCacheHardLimit`：`internal/gateway/registryauth_test.go:24`
- 现有测试只覆盖 Host/CredGen/Source/Endpoint/PolicyGen 隔离与 LRU，未覆盖 Guard/Transport generation 或 EndpointGen 的独立失效语义。

## 4. Authorization / Cookie 在 Token 路径上的行为

| 场景 | `Authorization` | `Cookie` | 证据 |
|---|---|---|---|
| Token 请求本身 | 按凭据类型写入 Basic/Bearer | 不写入 | `internal/gateway/registryauth.go:230-237` |
| Token Redirect 同 Host 同 scheme | 保留 | 不写入 | `internal/gateway/registryauth.go:243-249` |
| Token Redirect 跨 Host 或 scheme 变化 | 删除 | 不写入 | `internal/gateway/registryauth.go:246-249` |
| Registry 数据面跨 Origin 重定向 | 删除 | **保留** | `internal/gateway/gateway.go:701-706` |
| CDN（Blob）重定向 | 删除 | 删除 | `internal/gateway/gateway.go:701-706` |

## 5. Transport 复用

- `registryAuthTransport.base` 是唯一 Transport（`internal/gateway/registryprivate.go:157-165`，字段在 `:158`）。
- Gateway 装配：`cli.Transport → meter → base`（`internal/gateway/gateway.go:266-283`）。
- `fetchToken()` 使用参数 `rt`（`internal/gateway/registryauth.go:195,238-240`），该参数由 `t.base` 传入。
- `tokens.get(..., t.base, ...)` 与 `t.base.RoundTrip(req)` 使用同一对象（`internal/gateway/registryprivate.go:242`、`:288`）。
- Token 的 `CheckRedirect` 只做 `RedirectToken` 检查（`internal/gateway/registryauth.go:241-250`），不进入 Gateway 的 `CheckRedirect`（`internal/gateway/gateway.go:284-292`），因此 Token 跳既不受 CDN/Registry 分类约束，也没有独立 Guard。

结论：Token Guard/Transport/连接池与 Gateway **共用**，与任务书 `docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md:1355` 冲突（发现 R-05）。

## 6. 身份、LogicalHost 与 allowlist 结论表

| 编号 | 结论 | 状态 | 证据 |
|---|---|---|---|
| C-01 | 不存在 `RegistryRequestIdentity`；只有 `v2auth.Identity`，由 `WithIdentity` 写入 Context | **UNVERIFIED / 缺失** | `internal/v2auth/identity.go:36-74`；全仓库无该符号 |
| C-02 | 身份在首跳 `withRegistryPolicy()` 建立一次，`RoundTrip()` 与 `CheckRedirect()` 都不重建身份；重定向沿用原 Context 身份 | **CONFIRMED**（仅 `v2auth.Identity` 层面） | `internal/gateway/gateway.go:812-822`；`internal/gateway/registryprivate.go:181-186`；`internal/gateway/gateway.go:284-292` |
| C-03 | 没有 `Valid()`；零值身份在 `credential()` 的 `Kind==Unknown` 检查与 `AuthorizeCredential()` 中被拒绝，但没有专门的 `Valid()` 拒绝零值/负 SourceID | **CONFIRMED**（间接拒绝）/ **UNVERIFIED**（`Valid()` 不存在） | `internal/gateway/registryprivate.go:377-380`；`internal/v2auth/identity.go:36-74` |
| C-04 | 官方/候选身份不能互换：`NewOfficialIdentity` 固定 SourceID=0，`NewCandidateIdentity` 强制 SourceID>0，私有字段不可外部构造 | **CONFIRMED** | `internal/v2auth/identity.go:55-74` |
| C-05 | 没有 `OfficialOrigin`；官方身份只有 `LogicalHost`，与候选身份同构 | **CONTRADICTION**（P2） | `internal/v2auth/identity.go:39-74` |
| C-06 | `openUpstreamAs()` 同时接收 `policyHost` 与 `identityHost`，但 `identityHost` 只传给 `beginUnifiedAttemptAs()`（Claim），`withRegistryPolicy()` 只用 `policyHost` | **CONTRADICTION**（P1，见 `redirect-path-inventory.md` R-07） | `internal/gateway/gateway.go:1609-1620`、`:1663` |
| C-07 | `logicalHostFor()` 优先 `fbHost`，否则 `plan.LogicalHost`；fallback 请求的 `fbHost` 在 `fallbackTargets()` 中写入 | **CONFIRMED** | `internal/gateway/gateway.go:630-655`、`:924-936` |
| C-08 | 没有“只按初始 LogicalHost 选择 allowlist”的代码；allowlist 本身不存在 | **UNVERIFIED / 缺失** | 见 `redirect-trust-allowlist.md` |
| C-09 | Token cache 的 Host 使用源 `LogicalHost`，与 `identityHost` 无关 | **CONFIRMED** | `internal/gateway/registryprivate.go:167-178` |
| C-10 | `VerifyCredential()` 构造的 plan 没有 `LogicalUpstream`，且 `withRegistryPolicy(..., nil)` 传入 target=nil | **CONTRADICTION**（P2） | `internal/gateway/registryprivate.go:565-570` |

## 7. 发现清单（本文件新增；跨文件引用不重复计数）

### P2

| 编号 | 发现 | 证据 | 影响 |
|---|---|---|---|
| R-10 | `tokenKey` 缺少 Guard/Transport generation 绑定；当前 Token 与 Gateway 共用 Transport，未来引入独立 Guard 后缓存不会自动失效 | `internal/gateway/registryauth.go:29-39`、`internal/gateway/registryprivate.go:167-178` | 基线无独立 Guard，缺陷不可触发；但违反 R0.26 Token 缓存绑定要求（`docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md:1381`） |
| R-11 | `VerifyCredential()` 的 plan 只有 `Upstream`，缺 `LogicalUpstream`；`withRegistryPolicy()` 未按 `ResolveTarget()` 派生官方 Origin | `internal/gateway/registryprivate.go:565-570` | 影响凭据校验入口的 Host 身份一致性，不影响主请求路径 |

### 引用（详见其他文件，不重复计数）

- R-02（P0）：无 no-reauth/跳状态，Bearer/Token 可为非源 Host 取 Token。见 `redirect-auth-audit.md`。
- R-05（P1）：Token Transport/连接池与 Gateway 共用。见 `redirect-auth-audit.md`。
- R-07（P1）：无 `RegistryRequestIdentity`/`identityHost` 分轴。见 `redirect-path-inventory.md`。
- R-01（P0）：Blob 预判 CDN 导致任意目标按 CDN 处理。见 `redirect-path-inventory.md`。

## 8. 限制

- 未重新执行 `go test`；测试文件只作为覆盖证据。
- 未抓真实 Token/Challenge 响应；Bearer 跨 Host 取 Token 为静态路径结论。
- 未验证真实 CDN 是否返回源 Realm 的 Challenge。
