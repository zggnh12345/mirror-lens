# TOKEN-GEN 决策独立顾问 A 报告

- 角色：只读顾问 A；本文件是唯一写入（不改项目、不提交）
- 代码基线：`beffcc24f34f0f4bbe508ef7505d9ffbac15d653`（工作树 `/opt/data/cache/scratch/3.5.27-impl`，`git status --short` 无输出）
- 方法：静态只读检索 + 逐行阅读；未运行 `go test`/`go vet`/`-race`，未启动服务，未做真实网络验证
- 结论性质：静态代码事实，不代表运行时行为

## 1. 判定总表

| # | 主张 | 判定 | 定级 | 一句话理由 |
|---|---|---|---|---|
| A1 | `tokenKey` 缺 Guard/Transport 代际，配置热切换后旧 Token 可能复用 | **CONFIRMED（要求未实现）**；可达性受限 | P2 | 字段确实缺失、违反已批准 DEC-FIP-011；但进程内**不存在** Guard/Transport 热切换入口，配置保存只热更日志级别，重启即销毁内存 tokenCache → 当前不可触发 |
| A2 | `authSnapshot` 仍用普通 `Resolve` | **CONFIRMED（偏离 target-first 契约，当前不可达）** | P2 | `registryprivate.go:372` 确用普通 Resolve；但该行只在 `credential()` 返回 `has=true` 时执行，而其门禁强制 `Official && SourceID==0`，且生产 `StorePolicy` 对 `sourceID<=0` 的 `ResolveTarget` 直接委托 `Resolve` → 今天无行为差异 |

整体裁定：**CONFIRMED**（两处代码事实均属实），但均为 P2 前瞻性合规缺口，须在 3.5.28 §5.9「配置代际热切换」落地**之前**补齐；届时若未补，A1 升级为 P1 可复现缺陷。

## 2. 证据

### A1 — tokenKey 缺 Guard/Transport 代际

- 字段表：`internal/gateway/registryauth.go:29-41` —— `SourceID / EndpointID / EndpointGen / Host / Realm / Service / Scope / CredGen / PolicyGen`，无 `GuardGen`、`TransportGen`、`ConfigGen`。
- 构造点：`internal/gateway/registryprivate.go:175` `tokenCacheKey(p, realm, service, scope)`（`:184` 的 `EndpointGen` 取自 ctx 策略快照而非重解析快照），调用点 `:253 makeKey(policy)`。
- 装配：`main.go:439`（Guard）、`main.go:441`（TokenGuard，注释「Token 端点用独立连接池与门禁，不继承 Registry 回源 Transport」）；`internal/gateway/gateway.go:261-267`（`tokenGuard` 缺省回落 `guard`）、`:286-289`（注入 `tokenRT`）。
- 要求来源：`docs/evidence/3.5.28/g1/DECISION-REGISTER.md:38` FIP-011 `APPROVED`「Token cache 绑定 Endpoint/Policy/Guard/Transport 代际」；`g1/G1-DEC-APPROVAL-REQUEST.md:36`；`docs/evidence/3.5.28/redirect-auth-audit.md:160` R-10；`g2/G2-ACCEPTANCE.md:41` 未闭合项「TOKEN-P1 的 Guard/Transport 代际失效」。

**可达性核查（为什么今天触发不了）**

- 全仓无 `SetGuard`/`SetTokenGuard`/换绑入口（仅测试直接赋 `g.cli`）；生产只在 `gateway.New` 构造一次。
- 配置热切换面：`internal/api/config.go:74-75`「除日志级别外都要重启：参数在启动时已拷进各子系统」；`saveConfig` 仅对 `logging.level` 调 `logging.Setup`（`:791-798`），其余字段 `Restart: true`。
- Guard 侧同理：`probe.Configure` 只在 `main.go:206` 启动时调用；`safehttp.New` 的 `AllowPrivate/IPFamily` 构造后不可变。
- `tokenCache` 是纯内存 map（`registryauth.go:197-206`），进程重启即清空 → 不存在「重启后复用旧代 Token」。
- 与凭据/策略相关的失效已另行覆盖：`InvalidateCredentialCaches`（`registry.go:206-221`，清 `tokens`+`neg`）+ key 内 `CredGen/PolicyGen`。
- 因此 A1 是**已批准要求未实现**，不是一条现存可利用路径；`docs/evidence/3.5.28/registry-token-path-inventory.md` §7 R-10 的「基线无独立 Guard，缺陷不可触发」在 `beffcc24` 已部分过时（batch 2 `e8bfdf1` 落了独立 TokenGuard/Transport），但**代际仍未实现**这一句依然成立。

### A2 — authSnapshot 用普通 Resolve

- `internal/gateway/registryprivate.go:359-396` `authSnapshot(ctx, policy, targetHost)`；`:372` `t.resolver.Resolve(ctx, policy.SourceID, policy.LogicalHost)`；`:378-379` 覆写 `LogicalHost/Scheme`；`:381` `ctx2 := v2auth.WithPolicy(ctx, p2)`。
- **不可达论证**：`:372` 只有在 `credential()` 返回 `has=true` 后才执行（`:361-363` 提前返回）；而 `credential()` 的 `:400` 门禁 `id.Kind() != IdentityOfficial || !policy.Official || policy.SourceID != 0` 直接让候选源 `has=false`；其后的 `verifyCtxKey`（`:410`）与 `RequireToken`（`:420`）分支都在 `:400` 之后 → `:372` 在 SourceID>0 时结构性不可达。
- **生产等价性**：`internal/store/policy.go:120-122` `if sourceID <= 0 { return p.Resolve(ctx, sourceID, host) }` → 官方路径 `ResolveTarget ≡ Resolve`，今天换写法行为不变。
- **未来风险**：一旦放宽 `:400` 门禁，Node 级 `Resolve` 按 `preferred DESC, id LIMIT 1` 选 Endpoint 且 SQL 无 `enabled=1`/退役过滤（`internal/store/policy.go:63-77`）→ `tokenKey` 用错 Endpoint 身份（跨 Endpoint 复用 Token）、且不复跑 `policy.Allows`，与 target-first 契约（`internal/v2auth/policy.go:56-58`「请求路径必须优先使用它」；G0 GW-01/GW-02）冲突。
- 既有 G0 判定一致：`docs/evidence/3.5.28/gateway-policy-callgraph.md:19`「CONFIRMED（有边界）：仅 official 路径；不得被候选源复用为 Node 级回退」。

## 3. 最小修复

### Fix-1（A1，必须）

1. `internal/gateway/registryauth.go:29-41` `tokenKey` += `GuardGen int64; TransportGen int64`。
2. `internal/gateway/registryprivate.go`：`registryAuthTransport`（`:157-165`）+= `guardGen, transportGen int64`；`tokenCacheKey`（`:175`）签名 += 两参；`makeKey`（`:251-253`）传 `t.guardGen, t.transportGen`。
3. `internal/gateway/gateway.go` `New()`（`:261-289`）：包级两个 `atomic.Int64` epoch，每次构造各取一个值；`tokenGuard == guard`（`:264-266`）时 `transportGen = guardGen`，避免同对象产生无意义分叉。
4. 换绑唯一入口（DEC 要求「定义旧代在途请求如何结束、旧连接池如何关闭」）：`(*registryAuthTransport).rebindTokenGuard(guardGen, transportGen int64, rt http.RoundTripper)` —— 持锁改代 + `t.tokens.clear()`，**禁止只换 Guard 指针而保留其他旧代对象**。今天无调用方，必须与 §5.9 配置代际同批落地并在 DEC 写明在途请求与旧池关闭规则。

### Fix-2（A2，小、前瞻）

- `authSnapshot`（`:359`）签名 += `target *url.URL`（调用点 `:245`、`:648` 均为 `req.URL`）。
- 新增 `(*registryAuthTransport).resolveFor(ctx, p, target)`：`SourceID == 0` → `resolver.Resolve`；`SourceID > 0` → 断言 `v2auth.TargetPolicyResolver`，能力缺失返回 `v2auth.ErrPolicyMissing`（fail closed，与 `gateway.go:856-860` 一致）；`:372` 改调它。
- 保留 `:378-379` 的 `LogicalHost/Scheme` 覆写；**不并入** `:381` `WithPolicy` 的移除（属 R0.19/R0.20 待办，单独裁定）。

## 4. 文件清单

- 改：`internal/gateway/registryauth.go`、`internal/gateway/registryprivate.go`、`internal/gateway/gateway.go`
- 测试改：`internal/gateway/registryauth_test.go`（`tokenCacheKey` 签名受影响，`:567-571`）
- 测试增：`internal/gateway/tokencache_gen_test.go`（新）或并入 `registryauth_test.go`
- 文档同步：`docs/evidence/3.5.28/registry-token-path-inventory.md` §7 R-10 措辞、`docs/evidence/3.5.28/g2/G2-ACCEPTANCE.md:41`、`g2/G2-LEDGER.md:36`
- 不改：`internal/v2auth`、`internal/store`、`internal/safehttp`、`internal/probe`

## 5. 测试

1. `TestTOKEN_GEN_KeyIncludesGuardTransportGen` —— 同一 policy/realm/service/scope，仅 GuardGen/TransportGen 不同 → `tokenKey` 必须不同（并列 `TestTokenKeyIncludesEndpoint`，`registryauth_test.go:561-581`）。
2. `TestTOKEN_GEN_ConstructionBindsEpoch` —— `gateway.New` 两次 → 两代各自递增；`TokenGuard` 未注入时 `guardGen == transportGen`。
3. `TestTOKEN_GEN_RebindClearsOldGeneration` —— 取到 Token 后 `rebindTokenGuard` 新代 → 旧 key 不可达（tokenFetch 计数 +1），旧条目被 `clear`。
4. `TestTOKEN_GEN_AuthSnapshotPrefersResolveTarget` —— 直接调 `resolveFor`：`SourceID>0` 断言只调 `ResolveTarget`（`Resolve` 调用计数 0）、缺接口断言 `ErrPolicyMissing`；`SourceID==0` 断言仍走 `Resolve`。
5. 回归必须全绿：`TestTokenCacheSeparatesHosts`、`TestTokenCacheSeparatesCredGenerations`（`tokencache_reuse_test.go`）、`TestT65_DifferentEndpointRealmsNotShared`、`TestPrivateAuthStaleReResolvesOnce`（`privateauth_test.go:661+`）、`TestHTTPDeniedWithoutEndpointGrant`（`registryauth_test.go:583-610`）。

## 6. 风险

- gen **只能**在真实换绑时递增；若按请求或每次读配置递增，会打爆 Token 端点（`negCache` 不受影响，`metrics.TokenFetch`/tokenFetchCount 会暴涨，可能触发 registry 限流/锁号）。
- 当前 gen 每进程为常量 → **行为零变化、无额外 miss**；Fix-1 的价值是先把 DEC 要求的绑定立住，单独不产生可观测收益，必须与换绑入口同批才有意义。
- key +16B，map 哈希开销可忽略；不改变 LRU/过期淘汰（`registryauth.go:61-92`、`pruneLocked`）。
- 不替代 FIP-009 独立 Token 连接池（`e8bfdf1` 已落）与 §5.9 热切换的在途请求/旧池关闭定义。
- 与 `InvalidateCredentialCaches`（`registry.go:206-221`）并存、职责不重叠（host 级凭据失效 vs 代际失效），不可互相替代。
- Fix-2 若未来放宽 `:400` 门禁，`ResolveTarget` 可能返回不同 `EndpointID` → 换 key → 多取一次 Token（受同 key flight 合并约束，`registryauth.go:117+`），属预期行为。
- `rebind` 必须与 `tokenRT` 读取（`:168-173`、`:186-190`、`:301-307`）共用同一把锁或原子快照，否则引入 data race（`go test -race` 会挂）。

## 7. 附带观察（不属本决策裁定，建议单独立项）

`tokenKey` 不区分「匿名取得」与「凭据取得」：同一 key 在 `internal/gateway/registryprivate.go:256`（`creds=nil`）与 `:302`（`creds` 非空）两个分支共用；`VerifyCredential`（`:568-602`）只校验 `privAuth.Enabled`（`:578`）与 `RequireToken`（`:583`），**不校验 host 是否在 `private_auth_hosts`**，且固定请求 `https://<host>/v2/`（`scope=""`）。→ 若该 host 有 Ready 凭据但不在 allowlist，verify 可能命中匿名 Token 而报 `ok` 假阳性，或把凭据 Token 通过匿名 `/v2/` 请求外发。静态结论、未实测，建议单独立项（暂记 P2）。

## 8. 限制

- 未重新执行 `go test` / `go vet` / `go test -race`；测试文件只作为覆盖证据阅读。
- 未验证真实网络重定向链、真实 DNS/TLS 拨号、真实凭据/Token 行为。
- 所有凭据/Token 值均未保留（测试材料按 `[REDACTED]` 处理）。
- 结论仅对 `beffcc24` 成立。
