# G0 取证：F02 认证完整调用链 + F03 Source Events 清理（mirror-lens 3.5.38）

基线：branch `release/3.5.38`，HEAD `2587700`，基线 tag `v3.5.37` = `55aa964`。
本文件只读源码取证，所有结论带 `file:line`。

---

## 1. F02 认证调用链（并行预检入口 → 最终响应）

### 1.1 入口与策略注入

```
unifiedwire.go:358/365  parPreflight(...)
parallel.go:1149        func (g *Gateway) parPreflight(...)
parallel.go:1213        p := g.probeTarget(ctx, plan, t)
parallel.go:1331        func (g *Gateway) probeTarget(...)
parallel.go:1342        resp, err := g.rangeReq(ctx, plan, t.u, 0, 0, sourceIDFor(t), logicalHostFor(t, plan))
parallel.go:1804        func (g *Gateway) rangeReq(...) → rangeReqCand(..., injected=nil)
parallel.go:1810        func (g *Gateway) rangeReqCand(...)
parallel.go:1815        ctx, err := g.withRegistryPolicy(ctx, plan, sourceID, logicalHost, logicalHost, u)
parallel.go:1842        resp, err := g.cli.Do(req)
gateway.go:932          func (g *Gateway) withRegistryPolicy(...)
gateway.go:1076-1086    WithRegistry + WithPolicy + WithIdentity + WithRegistryRequestIdentity + RedirectHopState
gateway.go:316-326      cli.Transport = &registryAuthTransport{base: meter, tokenRT, tokens, priv, neg, resolver, guardGen, transportGen}
registryprivate.go:206  func (t *registryAuthTransport) RoundTrip(req)
```

- `sourceIDFor(t)`：候选源取 `t.c.ID`，官方直连为 0（`gateway.go:686-691`）。
- `logicalHostFor(t, plan)`：优先 `t.fbHost`，否则 `plan.LogicalHost`（`gateway.go:695-703`）。
- `withRegistryPolicy` 在 `sourceID==0` 时用 `OfficialPolicy`/`StorePolicy.resolveOfficial`，`sourceID>0` 时强制 `TargetPolicyResolver.ResolveTarget`（`gateway.go:959-1022`）；快照写入请求 context（`gateway.go:1076-1086`）。其它写入点：`stream.go:762,1878`、`blob_recovery.go:1134`、`watch.go:500`、`midparallel.go:151`、`official_parallel.go:42,210,256`、`parallel.go:180,583,1625`，最终都经过同一 `registryAuthTransport.RoundTrip`。

### 1.2 `registryAuthTransport.RoundTrip` 全流程（`registryprivate.go:206-419`）

| 步骤 | 位置 | 行为 |
| --- | --- | --- |
| 非 Registry 透传 | `:207-210` | `!v2auth.IsRegistryRequest(ctx)` 直接走 `t.base` |
| 逐跳状态缺失 | `:213-221` | `RedirectHopStateFromContext` 缺失/`Validate()` 失败 → `AuthIdentityMissing` + 503 `auth_policy_missing` |
| Initial 快照缺失 | `:222-231` | 无 Policy 或无 Snapshot → 503 `auth_policy_missing` |
| NoReauth 跳 | `:232-237` | 删 `Authorization`/`Cookie`，直接 `t.base.RoundTrip` |
| 策略快照 | `:238-242` | `PolicyFromContext` 失败 → 503 `auth_policy_missing` |
| 匿名探测 | `:243-249` | 克隆请求、删 `Authorization`，先发一次匿名上游请求 |
| 非 401/403 | `:250-252` | 原样返回 |
| 403 无 Challenge | `:255-258` | 原样返回 403，不重试 |
| 无 scheme | `:259-261` | `withAuthCode(resp, "auth_challenge_missing")`，状态码保持 401/403 |
| Basic Challenge | `:262-265` | 转 `directBasic(req, resp, policy)` |
| 解析 Challenge | `:266-273` | `ParseChallenge`；`Realm==""` 或 `url.Parse` 失败 → `auth_challenge_missing` |
| **Realm 白名单** | `:270-277` | `url.Parse(ch.Realm)` 后 `policy.Allows(ru)` 失败 → `metrics.AuthRealmDenied()` + `withAuthCode(resp, "auth_realm_denied")` 原样返回 |
| scope 推导 | `:278-281` | `normalizeScope(ch.Scope)`；空则 `scopeFromPath(req.URL.Path, policy.LogicalHost)` |
| 凭据门禁/快照 | `:283-291` | `authSnapshot(ctx, policy, req.URL.Host)`；错误按取消裁决或 `authErrorResponse(authStatusFor, authCodeFor)` |
| token key 构造 | `:292-295` | `tokenCacheKeyWithGen(p, ch.Realm, ch.Service, scope, t.guardGen, t.transportGen)` |
| **匿名分支** | `:296-320` | `!hasCred`：`tokens.get(..., creds=nil)`，见 §2.1 |
| **有凭据分支** | `:322-418` | `negKey` 检查 + `mode` 分派，见 §2.2 |

`authSnapshot`（`:432-473`）：读取凭据并执行 `AuthorizeCredentialWithPolicy`；若 `ErrCredentialStale` 且 resolver 非 nil，取消/超时优先，否则重解析一次（`p2, err := t.resolver.Resolve(ctx, policy.SourceID, policy.LogicalHost)`，`:445`），要求 `p2.CredentialTargetHost != ""`（`:457`），重新读凭据并再过门禁（`:460-470`）；第二次仍失败则 fail closed。

`credential`（`:476-536`）返回 `hasCred=false` 的所有条件：
- 非 Official 身份 / 身份无效 / `!policy.Official` / `policy.SourceID != 0`（`:478-480`）；
- `CredentialHostKey` 比较失败：`policy.LogicalHost`、`policy.CredentialTargetHost`、`id.Host()`、`targetHost` 四者规范化后必须全等且非空（`:482-493`）；
- 非 verify 入口时 `!t.priv.hostEnabled(credentialHost)`（`:502-504`）或 `!t.priv.RequireToken` 返回 `ErrCredentialUnavailable`（`:506-508`）；
- `Creds == nil`（verify 分支 `:498-500`；非 verify 时由 `hostEnabled` 保证 `Creds != nil`，`:59-64`）；
- `CredentialView` 返回 `HasCredential=false`（`:515-517`）或返回 Host 与目标 Host 不一致（`:519-522`）；
- 凭据读取错误（Pending/未对账/Quarantined）返回 error，不回退匿名（`:511-513`）。

**关键事实：候选源（`sourceID>0`）在 `withRegistryPolicy` 里构造的是 `CandidateIdentity`（`gateway.go:1063-1066`），且 `StorePolicy` 给候选源的 `Official=false`（`store/policy.go:124,191`），因此 `credential()` 必然返回 `hasCred=false`；候选源只走匿名 Bearer 路径，永远不会进入 `negCache`。** `negCache` 当前只作用于官方直连 + 私有认证（`sourceID=0, Official=true, priv.hostEnabled`）的请求。

### 1.3 Realm 白名单匹配规则（`v2auth/policy.go:105-152`）

`PolicySnapshot.Allows(realm *url.URL)`：
1. `realm==nil || Scheme=="" || Host==""` → `ErrNoRealm`（`:106-108`）；
2. 带 `User`（userinfo）→ `ErrRealmDenied`（`:109-111`）；
3. `endpoint.FromURL(realm)` 失败 → `ErrRealmDenied`（`:112-115`）；
4. HTTP Realm 窄例外统一门禁：必须 `AllowPlainHTTP && !SourceOrigin.IsZero() && re.Equal(SourceOrigin)`（完整 Origin：scheme/host/port），否则拒绝（`:121-126`）；
5. 同 Host：`AllowSameHost && haveLogical && EqualFold(re.Host(), logical)` 且 scheme 等于 `p.Scheme`（缺省 https）→ 放行（`:127-135`）；
6. 显式白名单 `p.Realms`：逐条 `parseAllowedRealm`，HTTPS 按 `CanonicalHost`（端口忽略）+ scheme 比较；HTTP 条目在此分支跳过（`:136-150`）；
7. 否则 `ErrRealmDenied`（`:151`）。

白名单来源：候选源 `StorePolicy.Resolve/ResolveTarget` 读 `source_realm_policy.primary_realm/extra_realms`（`store/policy.go:84-93,154-160,116-131,183-198`）；官方源 `resolveOfficial` 使用 `v2auth.DefaultRealmsFor(logical)`（`store/policy.go:305-330`，`v2auth/auth.go:151-174`）。默认内置白名单只覆盖已知 Registry 官方认证端点（`v2auth/auth.go:150-174`）。

### 1.4 三条路径分别核实

#### 路径 A：匿名 Bearer（`hasCred=false`）

- 位置：`registryprivate.go:296-320`。
- 不检查 `negCache`：`negKey` 检查在 `:324-329`，位于 `if !hasCred { ... return }` 之后。
- 成功：`tokens.get(ctx, tokenEndpoint, key, ch, scope, nil)`（`:298`）→ 删除旧 `Authorization`、设置 `Bearer <tok>` 重发一次（`:315-319`）→ **不再检查第二次 401**，直接返回上游响应。
- Token 获取失败（`:299-314`）：
  1. `authCancelArbitration` 返回取消/预算裁决则优先返回（`:302-305`）；
  2. 否则 `metrics.TokenRefreshError()`（`:306`）；
  3. `unified.IsBudgetExhausted(terr) || IsLocalEgressError(terr)` → 返回 error（`:309-312`）；
  4. 其它错误 → 返回最初那次 401/403 匿名响应（`:313`），不写负缓存。
- 401/403 最终如何分类：回到 `probeTarget`，见 §1.5；不进入任何负缓存。

#### 路径 B：有凭据 Bearer/Basic（`hasCred=true`）

- 前置：仅官方直连 + 私有认证 Host 启用 + `RequireToken=true`（`credential` `:478-509`）。
- `mode := snap.Credentials.AuthMode()`（`:322`；取值 `basic` / `bearer_token_basic` / `bearer_token_none` / `""`，`v2auth/identity.go:364-387`）。
- **负缓存键 1**：`negKey := fmt.Sprintf("%s|%s|%d", normalizeHostKey(policy.LogicalHost), mode, policy.CredGen)`（`:324`）。
  - `t.neg.blocked(negKey)` → `drainClose(resp)`、`metrics.AuthNegativeHit()`、返回合成 401 `auth_backoff`（`:325-329`）。
- `switch mode`（`:331-418`）：
  - `ModeBasic`（`:332-351`）：`drainClose(resp)`；克隆请求 `SetBasicAuth` 直发 Registry origin（`:335-338`）；传输错误直接返回（`:339-341`）；`401/403` 且非取消 → `t.neg.fail(negKey)` + `metrics.AuthFailed()` + `withAuthCode(out, "auth_failed")`（`:342-350`）。
  - `ModeBearerTokenBasic` / `ModeBearerTokenNone`（`:352-414`）：`tokens.get(..., creds=&snap.Credentials)`（`:354`）；失败时取消裁决优先，budget/本地 egress 优先，否则 `t.neg.fail(negKey)` + `AuthFailed` + `authErrorResponse(tokenStatusFor(terr), tokenCodeFor(terr))`（`:355-367`）；成功则 `sendBearer`（`:369`）；`401` 时 `tokens.invalidate(key)` → 重取一次 → 重试一次（`:373-397`）；第二次仍 `401` → `t.neg.fail(negKey)` + `AuthFailed` + `auth_failed`（`:398-405`）；`403` → `AuthFailed` + `auth_forbidden`，**不写 negCache**（`:407-413`）。
  - `default`（`:415-417`）：503 `auth_mode_invalid`。
- **负缓存键 2（directBasic）**：`negKey := fmt.Sprintf("%s|basic|%d", normalizeHostKey(policy.LogicalHost), policy.CredGen)`（`:752`）。
  - 入口：Challenge scheme 为 `basic`（`:262-265`）→ `directBasic`（`:739-775`）。
  - `authSnapshot` 失败 → 取消裁决或 `authErrorResponse`（`:740-747`）。
  - `!hasCred || AuthMode()!=ModeBasic` → 401 `auth_challenge_missing`（`:748-751`）。
  - `blocked` → `AuthNegativeHit` + 401 `auth_backoff`（`:753-757`）。
  - 发送 Basic 到 Registry origin；传输错误中本地 egress 透传、其它转 502 `auth_transport_error`（`:758-768`）。
  - `401/403` → `t.neg.fail(negKey)` + `AuthFailed` + `auth_failed`（`:769-773`）。
  - 注意：`ModeBasic` 在 `RoundTrip` 主分支（`:332`）与 `directBasic`（`:752`）使用**同一格式** `host|basic|CredGen`，共享同一个负缓存键。

#### 路径 C：Realm 白名单拒绝

- 位置：`registryprivate.go:270-277`，发生在 `authSnapshot`（`:283`）与 `negCache` 检查（`:324`）**之前**。
- 行为：`policy.Allows(ru)` 失败 → `metrics.AuthRealmDenied()`（`metrics/auth.go:98`）→ `withAuthCode(resp, "auth_realm_denied")` 返回原始上游 401/403 响应，仅附加 `X-ML-Auth-Error: auth_realm_denied`（`withAuthCode` `:602-611`）。
- 不进入 `negCache`，无任何抑制；每次预检都会重新匿名请求上游、重新解析 Challenge、重新被拒。
- 不绕过白名单：没有自动放行或降级分支（`v2auth/policy.go:151` 一律拒绝）。

### 1.5 401/403 在预检与结果分类中的处理

- `preflightStatusIsSourceFailure`（`parallel.go:1124-1140`）：
  - `408`、`429` → true；
  - `501/505/506/508/510/511` → false；
  - 其余 `500-599` → true；
  - **401、403 不在任何 true 分支 → false**。
- `probeTarget`（`parallel.go:1331-1398`）：
  - 非 206 时只有 `preflightStatusIsSourceFailure` 为 true 才 `reportSource(...false...)`（`:1360-1371`）；
  - 401/403 不记源故障，只走 `metrics.PreflightProbe("http_fail")` 并返回空 `parProbe`（`:1379-1382`）；
  - 200 且无 `Content-Range` → `noteRangeCap(t, 0)`（`:1372-1378`）；
  - 206 但 `Content-Range` 非法/start!=0/tot<=0 → `reportSource(false)`（`:1384-1394`）。
- `reportSource`（`parallel.go:1521-1540`）：`isMiss(code)` → `OutcomeMiss`，`isAuthDenied(code)` → `OutcomeAuth`，即 401/403 为中性结果（不进冷却、不建粘性、不计故障），与 `miss_test.go:112`、`neutral_outcome_test.go:49` 一致。
- 因此认证失败抑制（F02）必须独立于源健康度与 RangeCap；`probeTarget` 对 401/403 不产生 `source_events` 故障行。

### 1.6 negCache 实现与全部写入点/失效点

定义 `registryprivate.go:70-147`：
- `newNegCache()`：`base=30s`、`limit=5m`、`now=time.Now`、`m=map[string]negEntry{}`（`:85-87`）。
- `blocked(key)`（`:89-103`）：加锁读 map；仅当 `now < until` 返回 true；**过期条目不删除**，留在 map 中。
- `fail(key)`（`:105-124`）：`failures++`；从 30s 起每次翻倍直到 5m（`:113-120`）；`until = now + d`；写回 map；`metrics.AuthNegativeCache(len(c.m))`（`:123`）。
- `clear(key)`（`:126-133`）：删除单 key；**全仓无调用者**（grep `\.clear\(` 仅定义）。
- `clearHost(host)`（`:135-147`）：按前缀 `host+"|"` 删除该 Host 所有模式。
- **无容量上限**、**无过期条目清理**、**无 singleflight/并发合并**、**认证成功不清除旧失败条目**（成功路径未调用 `clear`/`clearHost`；失败计数只在 key 过期后自然失效但 `failures` 仍保留）。

全部键与写入/检查/失效点：

| 键格式 | 检查 | 写入（fail） | 失效/清理 |
| --- | --- | --- | --- |
| `host|mode|CredGen`（`:324`） | `:325` | `:347`（ModeBasic 401/403）、`:364`（token 获取失败）、`:390`（二次刷新失败）、`:402`（重试后仍 401） | `clearHost`（`:136-147`）由 `Gateway.InvalidateCredentialCaches` 调用（`registry.go:206-221`，`:219`）；`clear(key)` 无调用者 |
| `host|basic|CredGen`（`:752`） | `:753` | `:770`（directBasic 401/403） | 同上 `clearHost` |

- `normalizeHostKey` 只做 `TrimSpace`/`ToLower`/去尾 `/`（`:66-68`）；键只含 `LogicalHost`，**不含 SourceID、Realm、Service/Scope、repository、PolicyGen、EndpointID/EndpointGen**。
- 因此两处键都是 Host-wide：同一 Host 下不同仓库/Realm/scope 共享同一失败状态；`PolicyGen` 未入键，策略（allowlist）代次变化不会使旧负缓存失效。
- 当前 `clearHost` 依赖前缀 `host+"|"`；键收窄后（若前缀不再以 host 开头或格式变化）必须同步调整失效逻辑。

### 1.7 tokenCache 键、TTL、并发、容量

定义 `internal/gateway/registryauth.go`：
- `tokenKey` 字段（`:30-42`）：`SourceID, EndpointID, EndpointGen, Host, Realm, Service, Scope, CredGen, PolicyGen, GuardGen, TransportGen`。
- 构造 `tokenCacheKeyWithGen`（`registryprivate.go:190-204`）：
  - `SourceID/EndpointID/EndpointGen/CredGen/PolicyGen` 取自 `PolicySnapshot`（`:192-200`）；
  - `Host = p.LogicalHost`（`:195`）；
  - `Realm = normalizeRealmKey(realm)`（`:196`；规范化见 `:617-623`：`scheme://host[:port]` 小写 + `EscapedPath` 去尾 `/`，query 不入键）；
  - `Service = service`（`:197`，即 `ch.Service`，`registryprivate.go:293`）；
  - `Scope = scope`（`:198`，来自 `normalizeScope(ch.Scope)` 或 `scopeFromPath`，`registryprivate.go:278-281`；`normalizeScope` 排序去重去空并用 `\x1f` 连接，`:626-643`）；
  - `GuardGen = guardGen`、`TransportGen = transportGen`（`:201-202`）。
- `guardGen`/`transportGen` 来源：`Gateway.New` 中 `tokenGen := tokenAssemblyGeneration.Add(1)`（`gateway.go:294`），两者都赋为 `tokenGen`（`gateway.go:324-325`）；`tokenAssemblyGeneration` 是进程内全局原子代次（`gateway.go:183-185`）。生产路径两者恒相等，仅用于隔离装配代次。
- `tokenCacheKey`（`registryprivate.go:186-188`）以 `guardGen=0, transportGen=0` 调用；仅测试使用（`registryauth_test.go:567`）。
- TTL（`fetchToken` `registryauth.go:308-316`）：`expires_in` 秒；`<=0` 回退 60s；若 `ttl > 45s` 提前 30s 过期（`ttl -= 30s`）。写入 `tokenEntry{tok, exp: now.Add(ttl)}`（`:171`）；命中判断 `time.Now().Before(e.exp)`（`:127`）。
- 并发合并（`:124-180`）：`flights map[tokenKey]*tokenFlight`（`:60-65`）；同 key 只有一个 leader 请求 Token 端点；follower `select` 等 `ctx.Done()` 或 `f.done`（`:137-147`）；leader 因自身 ctx 取消时标记 `f.canceled`，仍存活的 follower 可重新竞争（`:143-145`）；leader 请求上下文 `context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)`（`:155`），`context.AfterFunc` 在调用方 ctx 结束时取消 owner 并标记 canceled（`:156-163`）。
- 容量（`:67-119`）：默认 `defaultTokenCacheMax = 1024`（`:67`，可由 `newTokenCache(max)` 覆盖 `:69-77`）；`pruneLocked`（`:81-119`）仅在 `len(m) >= max` 时触发：先删所有已过期条目，若仍 `>= max` 按到期时间排序只保留 `max*3/4`（淘汰最早到期）；记录 `TokenCacheEvicted/TokenCacheEntries` 指标。
- 失效：`invalidate(key)`（`:183-188`，401 刷新路径 `registryprivate.go:379` 调用，记 `PrivateTokenInvalidated`）；`invalidateHost(host)`（`:191-205`，按 `k.Host == host` 清全部 token，由 `registry.go:216` 调用）；`clear()`（`:208-213`，全清）**无生产调用者**（grep 仅定义）。
- Token 端点规则（`fetchToken` `:215-317`）：GET；`service`/`scope` 入 query；`ModeBearerTokenBasic` 对 Token 端点加 Basic + `account=<username>`；`ModeBasic` 走 Token 端点直接报错；`TokenMethod=POST` 拒绝（`ErrTokenMethodUnsupported`）；最多 3 跳且只允许同源 HTTPS（`CheckRedirect` `:269-282`，`v2auth.RedirectPolicy(RedirectToken,...)`）。

### 1.8 凭据/策略代次（CredGen / PolicyGen）识别机制

- **CredGen（凭据代次）**：
  - 来源：`registry_host_gen.gen`。
  - 策略侧：`StorePolicy.Resolve` 查询 `SELECT gen FROM registry_host_gen WHERE host=?`（`store/policy.go:104-107`）；`ResolveTarget` 同样（`store/policy.go:171-174`）；官方 `resolveOfficial`（`store/policy.go:319-330`）读不到行时 `CredGenKnown=false`（`CredGen=0`），读库错误 fail closed。
  - 凭据侧：`CredentialView.Generation`（`registryprivate.go:35-45`），经 `credential()` 组装为 `CredentialSnapshot.Generation`（`:523-535`）。
  - 门禁：`v2auth.AuthorizeCredentialWithPolicy`（`v2auth/identity.go:300-332`）要求 `IdentityKind=Official`、`policy.Official`、`SourceID=0`、四个 Host key 相等、`HasCredential=true`、`CredGenKnown=true`、`snap.Generation == policy.CredGen`，否则 `ErrCredentialStale`（`:324-330`）。
  - 读取后防御性校验：`authSnapshot` 遇 `ErrCredentialStale` 重解析一次并重新读凭据（`registryprivate.go:437-470`）。
  - 变更后失效：管理 API 写入/删除凭据成功后调用 `gw.InvalidateCredentialCaches(host)`（`api/credentials.go:213-215, 251-253`）→ `tokens.invalidateHost(host)` + `neg.clearHost(host)`（`registry.go:206-221`）。另外 `CredGen` 递增会使旧 `tokenKey`/旧 `negKey` 自然不可达。
- **PolicyGen（策略代次）**：
  - 来源：`source_realm_policy.policy_gen`（`store/policy.go:84-93,154-160,122,189`）。
  - 递增：`SetRealmPolicy` → `setRealmPolicyConn` → `setRealmPolicyOn` 的 upsert `policy_gen=source_realm_policy.policy_gen+1`（`store/policy.go:419-420, 505-549`，`:531-538`）；`DeleteRealmPolicy` 删除行（`store/policy.go:936-968`）；并发 CAS 语义见 `store/policy_concurrent_test.go`。
  - 生效：`tokenKey.PolicyGen` 参与键（`registryprivate.go:200`），策略代次变化后旧 token 不再命中；但 **`negKey` 不含 `PolicyGen`**（`registryprivate.go:324,752`），且 Realm 策略写入只做 DB 侧判定失效 `invalidateRealmVerdictsConn`（`store/policy.go:459-483`），没有调用 `InvalidateCredentialCaches` 清 token/neg。策略变化后旧 neg 条目在 TTL（最长 5m）内仍有效。
- **EndpointID / EndpointGen**：来自 `source_endpoints`（`store/policy.go:84-93,154-160`），参与 `tokenKey`（`registryprivate.go:193-194`），不参与 `negKey`。
- **GuardGen / TransportGen**：见 §1.7，进程装配代次，只参与 `tokenKey`。

### 1.9 对键收窄的影响面（§3.1 第 13 条）

- 现有 Host 维度负缓存键只有两处：`:324` 与 `:752`，写入点共 5 处（`:347,364,390,402,770`）。
- 实际触达面：仅 `hasCred=true` 的官方直连私有认证请求；候选源与匿名 Bearer 不经过 `negCache`；Realm 白名单拒绝在 `negCache` 之前直接返回。
- 收窄键（加入 SourceID/Realm/Service/Scope/PolicyGen/EndpointGen 或拆分 per-context 键）时需同步：
  1. `:324`、`:752` 键构造；
  2. `clearHost` 前缀匹配（`:136-147`）及 `InvalidateCredentialCaches`（`registry.go:219`）；
  3. `negCache` 补齐容量上限与过期条目清理（当前 `blocked` 不删除过期项，`fail` 只增不减）；
  4. 认证成功清除对应失败状态（当前成功路径无 `clear` 调用）；
  5. 策略代次变化失效（`negKey` 增 `PolicyGen` 或接入失效调用）。

---

## 2. F03 Source Events 清理

### 2.1 定义

- `internal/store/sources.go:1177-1181`：
  ```go
  // PruneSourceEvents 只保留最近 7 天，避免事件表无限长。
  func (s *Store) PruneSourceEvents() {
      cut := time.Now().AddDate(0, 0, -7).Unix()
      _, _ = s.db.Exec(`DELETE FROM source_events WHERE ts < ?`, cut)
  }
  ```
- 问题：无返回值；`s.db.Exec` 错误被 `_, _ =` 丢弃；cutoff 使用本地时区 `time.Now().AddDate(0,0,-7).Unix()`（Unix 秒本身与 tz 无关，但依赖进程时钟，无注入时钟）。
- `internal/discover/sources.go` 是内置发现源 `feeds` 列表（57 行），**与 `PruneSourceEvents` 无关**；任务书所指定义位于 `internal/store/sources.go:1178`。
- `source_events` 表结构：`internal/store/schema/canonical.sql:276-286`（`id, source_id, kind, ts, ok, ms, code, neutral`）。

### 2.2 全仓调用者

- 对 `*.go`（排除 docs）全仓检索 `PruneSourceEvents`：仅命中定义处 `internal/store/sources.go:1178` 与注释 `:1177`；**无任何调用者**（生产代码与测试均无）。
- 相关但不同的清理函数：
  - `Store.Prune(before int64) error`：`internal/store/store.go:1529`；
  - `Store.PruneSessions()`：`internal/store/store.go:1611-1613`（无返回值，内部 `s.db.Exec` 错误丢弃）；
  - `Store.PruneBlobFailures(before int64) error`：`internal/store/accel.go:237`。

### 2.3 Runner 每日清理块与错误处理

`internal/runner/runner.go:721-765` `Engine.Loop`：
- `lastPrune := time.Now()`（`:732`）；
- 每 30s tick（默认 `Interval`，`:47-50`）；`if now.Sub(lastPrune) > 24*time.Hour`（`:756`）：
  - `lastPrune = now`（`:757`）
  - `_ = e.st.Prune(now.AddDate(0, 0, -30).Unix())`（`:758`，错误丢弃）
  - `e.st.PruneSessions()`（`:759`，无返回值，内部错误丢弃）
  - 注释（`:760`）
  - `_ = e.st.PruneBlobFailures(now.AddDate(0, 0, -180).Unix())`（`:761`，错误丢弃）
  - `}`（`:762`）
- 任务书引用 `runner.go:756-761`；实际完整块为 **756-762**（`:762` 为闭括号）。
- **未调用 `PruneSourceEvents`**。
- 错误记录方式：`runner.go` 已导入 `logging`（`:10`），`maintain` 中使用 `logging.Errorf("runner: 归档失败: %v", err)`（`:771`）与 `logging.Errorf("runner: 清理归档源失败: %v", err)`（`:777`）。每日清理块目前没有任何错误日志。
- 首次执行时机：`lastPrune` 初始化为启动时刻（`:732`），故首次每日清理在启动 24h 后，不在启动时立即执行。

### 2.4 修复点（供 G1/G2）

1. `internal/store/sources.go:1178`：`PruneSourceEvents` 改为返回 `error`（例如 `func (s *Store) PruneSourceEvents() error`），`_, err := s.db.Exec(...)`，返回 `err`；保留 7 天窗口与 `ts < cut` 条件。
2. `internal/runner/runner.go:756-762`：在每日清理块内调用 `e.st.PruneSourceEvents()`；失败通过 `logging.Errorf("runner: 清理源事件失败: %v", err)`（与 `:771/:777` 同风格）记录，不把失败当成功、不中断后续清理与下载服务。
3. 清理失败不影响事件写入与查询；不删除 cutoff 之后的行；不触碰其它事件表（`source_events` 单表 `DELETE`）。
4. 测试需要可控 cutoff/时钟：现 `PruneSourceEvents` 直接 `time.Now()`，T38-18 边界测试要么用相对当前时间造数据，要么给 Store 注入时钟（注意 `Store` 已有 `nowTime` 用于 registry 恢复 TTL，可核查是否复用；本 G0 不修改代码）。
5. 幂等性：重复 `DELETE ... WHERE ts < ?` 天然幂等；锁竞争/SQL 错误由返回 error 暴露给 Runner 日志与测试。
