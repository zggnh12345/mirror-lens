# 出站路径与 PolicySnapshot 绑定清单（3.5.28 G0）

- 代码基线：`a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8`
- HEAD：`d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`
- 任务书：`docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md`，Blob `f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb`
- 审查范围：普通 Gateway（Git/Raw）、Registry、Token、Trusted relay、Probe、Discover 的出站客户端/Transport/连接池，以及是否携带 `PolicySnapshot`；对照 §5.7.2（`:1486-1513`）、§6.5（`:1912-1969`）。
- 方法：静态只读检索 + 逐行阅读；未抓包、未运行服务、未构造出站请求。
- 限制：静态事实；代理环境变量、DNS、连接池复用等运行时行为未实测；FakeIP 未启用，相关未来条款不纳入当前判定。
- 生成日期：`2026-12-06`
- 作者：Hermes G0 subagent

## 1. 出站入口清单

| # | 路径 | 入口/调用点 | 客户端与 Transport | 安全边界 | PolicySnapshot |
|---|---|---|---|---|---|
| 1 | 普通 Gateway（Git/Raw） | `internal/gateway/gateway.go:1620,1680` | `g.cli`，由 `guard.Client()` 构造（`:259`）；非 Registry 请求在 `registryAuthTransport.RoundTrip` 直接透传（`internal/gateway/registryprivate.go:182-184`） | SafeHTTP Guard 拨号；`CheckRedirect` 非 Registry 走 `baseCheck`（`gateway.go:288-291`） | **无**：`withRegistryPolicy` 在 `LogicalHost==""` 且非 Registry 时原样返回（`:764-769`） |
| 2 | Registry 回源 | `gateway.go:1620`、`stream.go:349`、`parallel.go:1001`、`registry.go:462`、`watch.go:465` | 同一个 `g.cli`，但 Transport 被替换为 `registryAuthTransport`，其 `base` 是 `PTransport`（`gateway.go:266-283`） | Guard + P 预算；Redirect 走 `applyRedirectPolicy`（`gateway.go:284-292`） | **有**：`withRegistryPolicy` 要求 `PolicyFromContext`；先 `Resolve` 再 `ResolveTarget`（`gateway.go:771,781`） |
| 3 | Registry Token | `internal/gateway/registryprivate.go:242,288` → `internal/gateway/registryauth.go:195-284` | `tokenCache.get` 使用 `rt=t.base`（`registryprivate.go:288`；`registryauth.go:238-239`），即 PTransport→Guard | `policy.Allows(realm)`（`registryprivate.go:222-225`）；Token Redirect 最多 3 跳且同源（`registryauth.go:240-249`） | **有**：`RoundTrip` 先从 Context 读策略（`registryprivate.go:186-190`）；Token key 含 `SourceID/EndpointID/EndpointGen/Host/CredGen/PolicyGen`（`internal/gateway/registryprivate.go:167-178`） |
| 4 | Trusted relay | `internal/gateway/private.go:234-259` | `g.clientFor(t)`：已 pin→`pinnedClient`，未 pin→`fallbackClient`（`pin.go:105-117`） | 已 pin：拨号域名绑定 + IP public-only + 重定向同 Origin（`pin.go:134-157,238-255`）；未 pin：`safehttp.Default().StrictClient()`（`pin.go:87-91`） | **无**：不读 `PolicyFromContext`，直接用 `plan` 的 URL/Headers |
| 5 | Probe TLS 诊断 | `internal/probe/probe.go:236-287`；调用方 `github.go:37`、`docker.go:99` | `currentGuard().Dialer()`（`probe.go:247-248`） | Guard 拨号；独立 `verifyChain(cs, host)`（`:283`） | **无** |
| 6 | Probe Endpoint HTTP 传输 | `internal/probe/registryhost.go:210-235` | `&http.Client{Timeout: p.Timeout}`（`:234`），**默认 Transport** | **无 SafeHTTP Guard**；未设置 `CheckRedirect` | **无** |
| 7 | Probe Host 级 HTTP | `internal/probe/registryhost.go` 其他路径 / `probe.go:121` | `currentGuard().Client()` | SafeHTTP Guard | **无** |
| 8 | Discover 候选源抓取 | `internal/discover/discover.go:19,100-141` | 包级 `feedGuard = safehttp.Default()`，`feedGuard.Client()`（`:100`） | SafeHTTP 默认严格策略；固定公网 feed | **无** |
| 9 | 凭据验证（Registry official） | `internal/gateway/registryprivate.go:570` | 复用 `g.cli`（经 `withRegistryPolicy(ctx, plan, 0, host, nil)`） | 身份/策略门禁；`target=nil` 官方入口 | **有**（官方快照） |
| 10 | 管理面手工 pin 解析 | `internal/api/relay_pin.go:19-21,153-176` | `net.DefaultResolver.LookupNetIP` | 结果逐个 `CheckIPStrict`（`:160-176`） | **无** |

## 2. PolicySnapshot 绑定矩阵

| 路径 | 读取策略的位置 | 缺失策略行为 | 是否随重定向更新 |
|---|---|---|---|
| 普通 Git/Raw | 不读取；`withRegistryPolicy` 直接返回（`gateway.go:764-769`） | 不适用（设计上无策略） | 不适用 |
| Registry | `withRegistryPolicy`（`gateway.go:771-822`）；`RoundTrip` 再读（`registryprivate.go:186`） | 503 `auth_policy_missing`（`registryprivate.go:186-190`） | Redirect 复核重新 `Resolve`（`gateway.go:736`），**未绑定目标快照** |
| Registry Token | `RoundTrip` 读取后传入 `authSnapshot`/`tokens.get`（`registryprivate.go:231-242`） | 同 Registry；Token 失败按 `tokenStatusFor` 映射 | key 固定本次策略；重定向后是否重取取决于新 Context 策略 |
| Trusted relay | 不读取 | 不适用 | 不适用（只做同 Origin 重定向） |
| Probe / Discover | 不读取 | 不适用 | 不适用 |

## 3. 发现清单

### OB-01（P1，CONTRADICTION）Endpoint HTTP 探测绕过 SafeHTTP Guard

- 证据：`internal/probe/registryhost.go:234-235` 直接构造 `&http.Client{Timeout: p.Timeout}`，使用默认 `http.Transport`；同包 Host 级探测用 `currentGuard().Client()`（`internal/probe/probe.go:121`），TLS 诊断用 `currentGuard().Dialer()`（`probe.go:247-248`）。
- 对照：`main.go:205-206` 以 `probe.Configure(cfg.Probe.AllowPrivate, ...)` 统一探测拨号策略；任务书 §6.5 要求核验“实际拨号”和 Probe 出站一致性（`:1912-1969`），并明确零 Endpoint/不可路由时探测必须失败关闭（`:978-979`）。
- 影响：Endpoint 地址由管理面配置；该路径可访问 Guard 本应拒绝的地址段，且默认客户端会跟随跨 Host 重定向（未设 `CheckRedirect`），构成与 Host 级探测不一致的出站面。
- 方向：Endpoint 传输探测复用同一 Guard 客户端/拨号器，或显式实现同等 IP/重定向门禁。

### OB-02（P1，CONTRADICTION）Blob 请求以 `isBlobPlan()` 预判 CDN，未按实际目标分类

- 证据：`internal/gateway/gateway.go:1613-1615` 在发请求前对所有 Blob plan 执行 `ctx = withCDNRedirect(ctx)`；`applyRedirectPolicy` 仅根据该 Context 标记选择 `RedirectCDN`（`gateway.go:688-697`）。
- 对照：任务书 `:1912-1969` 明确要求核验“`openUpstreamAs()` 是否仍以 `isBlobPlan()` 预判 CDN；`applyRedirectPolicy()` 是否按实际目标分类 O/A/disabled/retired/B/C/unknown”；`:1415` 要求 Redirect 每跳按实际 `to` 分类。
- 影响：实际目标 Host 未参与 CDN 判定；CDN 规则（只允许 GET/HEAD、HTTPS、清 Authorization/Cookie）可能被套用到非 CDN 目标，或反之漏判。
- 方向：把分类输入改为实际 `to` Origin + 不可变 Registry 身份；`isBlobPlan` 只能作为候选提示，不能直接决定策略。

### OB-03（P2，CONTRADICTION）Discover 使用进程默认 Guard，与可配置探测/网关 Guard 不一致

- 证据：`internal/discover/discover.go:19` 定义 `feedGuard = safehttp.Default()`；`discover.go:100` 用它构造客户端。网关使用 `safehttp.New(...AllowPrivate: cfg.Probe.AllowPrivate...)`（`main.go:439`）；探测通过 `probe.Configure` 配置（`main.go:206`）。
- 对照：任务书未要求 Discover 继承 `probe.allow_private`；但 §6.5 要求出站路径与配置边界可核对（`:1912-1969`）。当前行为是“永远 public-only”，与可配置 Guard 形成两套策略。
- 影响：自建/内网 feed 无法通过配置放行；若未来给 Discover 增加用户可控 URL，将出现配置预期与实际拦截不一致。
- 方向：明确 Discover 的安全模型（固定公网 feed 可保持默认 Guard），并在配置/文档中标注不可放宽；若允许自定义 feed，则复用统一 Guard。

## 4. 已确认事实（不计发现）

- Registry 与非 Registry 共用 `g.cli`；`registryAuthTransport` 对非 Registry 请求直接透传（`internal/gateway/registryprivate.go:182-184`）。
- Token 出站复用 `t.base`（PTransport→Guard），未建立独立 Guard/Transport/连接池：`internal/gateway/registryprivate.go:288`、`internal/gateway/registryauth.go:238-239`。任务书 `:1355-1367` 的“独立 Token Guard/Transport/连接池”位于 FakeIP 未来条款，当前未启用，故不计入当前矛盾。
- Trusted relay 会原样转发 `plan.Header`（含 `Authorization`）到中转：`internal/gateway/private.go:253-258`；代码注释明确中转可见 PAT（`private.go:18-19`），属于显式信任边界。
- 未 pin 中转使用 `safehttp.Default().StrictClient()`，忽略 `AllowPrivate/AllowLoopback`：`internal/gateway/pin.go:83-91`。
- Registry Token Redirect 只允许同源、最多 3 跳：`internal/gateway/registryauth.go:240-249`；Realm 必须通过 `policy.Allows`（`internal/gateway/registryprivate.go:222-225`）。
- 官方 `VerifyCredential` 以 `target=nil` 进入 `withRegistryPolicy`：`internal/gateway/registryprivate.go:570`。

## 5. 未验证 / 限制

- UNVERIFIED：`registryhost.go` Endpoint 探测路径在生产 runner 中的实际调用频率与目标集合；未运行服务。
- UNVERIFIED：默认 `http.Transport` 在部署环境是否经 `HTTP_PROXY` 出网；未检查环境变量。
- UNVERIFIED：Token 与 Gateway 共用连接池在高并发/TLS 会话复用下的实际影响；未做运行时测量。
- UNVERIFIED：Discover 是否还有除 `discover.go:100` 之外的客户端构造点；本次仅按检索到的 `feedGuard` 路径取证。

## 6. 计数

- P0：0
- P1：2（OB-01、OB-02）
- P2：1（OB-03）
