# 3.5.28 G0 Resolver / Dial 调用图证据

- 代码基线：`a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8`
- 取证 HEAD：`d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`
- 任务书：`docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md`，Blob `f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb`
- 审查范围：`internal/safehttp`、`internal/probe`、`internal/gateway`（含 Pin/Registry/Token）、`internal/api/relay_pin.go`、`internal/discover`、`internal/v2auth`、`internal/config` 中与 DNS/Resolver/Dial/Redirect/连接池相关的只读路径，以及 `main.go` 装配。
- 方法：逐文件静态阅读 + `grep` 定位全部 `net.DefaultResolver`/`LookupNetIP`/`DialContext`/`CheckRedirect` 调用点；仅做静态核对，未运行 `go test`；不修改任何生产代码、测试、Schema、配置或 CI。
- 限制：未做真实网络拨号、未构造 FakeIP Resolver/Canary、未做运行时 DNS 注入；结论是代码事实与设计文本的对照，不等于运行时验收。`UNVERIFIED` 项均单列。
- 生成日期：2026-12-06
- 作者：Hermes G0 subagent

## 1. 结论摘要

- 当前生产代码只有系统 DNS 一条链路：`net.DefaultResolver` 仅出现在 3 处（`internal/safehttp/safehttp.go:260`、`internal/probe/probe.go:254`、`internal/api/relay_pin.go:20`），`auto` 档的解析发生在标准库 `net.Dialer` 内部，代码不显式持有解析结果。
- 不存在专用 Resolver、Canary、FakeIP 授权上下文、`selectedIP`、Guard/Transport generation 的生产实现；任务书 §5.3/§5.4/§5.8/§5.9 所描述的对象在本基线均为“未实现”。
- 本文件关联发现：P0=0、P1=3（`P1-1`、`P1-4`、`P1-5`）、P2=4（`P2-1`、`P2-3`、`P2-5`、`P2-6`）。其余发现见另两份文件。

## 2. Resolver / Dial / Redirect 调用点总表

| 文件:行号 | 函数 | 行为 | 判定 |
|---|---|---|---|
| `internal/safehttp/safehttp.go:1-5` | 包注释 | 明确检查放在拨号层 `Dialer.Control`，用于闭合 DNS Rebinding；域名不在 URL 检查阶段解析 | CONFIRMED |
| `internal/safehttp/safehttp.go:49-95` | `New` | 默认 `DialTimeout=10s`、`HeaderTimeout=20s`、`MaxRedirects=5`；装载 `extra` 特殊网段 | CONFIRMED |
| `internal/safehttp/safehttp.go:101-124` | `Check` / `CheckStrict` / `checkURL` | 只校验 scheme、userinfo、host 与 IP literal；域名直接放行到拨号层 | CONFIRMED |
| `internal/safehttp/safehttp.go:138-164` | `checkIP` | 先 `ip.Unmap()`，再按 `extra` 网段 → Loopback → `IsPrivate` → 未指定/组播/链路本地顺序拒绝 | CONFIRMED |
| `internal/safehttp/safehttp.go:173-195` | `dialerFor` | `Control`（`:183-193`）对实际连接地址再次 `ParseAddr` + `check(ip)`；默认 `FallbackDelay=1ms`（`:177-183`） | CONFIRMED |
| `internal/safehttp/safehttp.go:243-282` | `dialContextFor` | literal 先 `check`；`auto` 不预解析，交 `net.Dialer` 双栈竞速；`v4/v6` 用 `LookupNetIP` + `orderIPs` 后逐个 literal 拨号 | CONFIRMED |
| `internal/safehttp/safehttp.go:294-313` | `clientFor` | 每 Client 一个 `http.Transport`（`IdleConnTimeout=60s`、`MaxIdleConnsPerHost=8`）；`CheckRedirect` 到 `len(via)>=MaxRedirects` 拒绝并逐跳 `check` | CONFIRMED |
| `internal/probe/probe.go:77-80` | 包级 `guard` | Probe 默认 `safehttp.New(Options{MaxRedirects: 8})` | CONFIRMED |
| `internal/probe/probe.go:85-106` | `Configure` / `configure` | `main.go` 注入 `AllowPrivate` 与 `IPFamily`；永不打开 `AllowLoopback` | CONFIRMED |
| `internal/probe/probe.go:120-124` | `newClient` | 每次取 `currentGuard().Client()` 并设置整体 Timeout；每次调用生成独立 Transport/连接池 | CONFIRMED |
| `internal/probe/probe.go:236-289` | `tlsInfo` | 取当前 Guard 的 `Dialer()`；用系统 DNS 预解析并按 `OrderIPs` 取首个地址；`tls.Dialer` 使用 `InsecureSkipVerify` 后独立验链 | CONFIRMED |
| `internal/probe/probe.go:254` | `tlsInfo` | `net.DefaultResolver.LookupNetIP(ctx,"ip",host)`；查询失败被静默忽略 | CONFIRMED |
| `internal/probe/probe.go:255-260` | `tlsInfo` | 只有解析成功且 `OrderIPs` 非空时才把 target 换成选中 IP；否则保留域名 | CONFIRMED |
| `internal/probe/probe.go:262-267` | `tlsInfo` | 直接 `td.DialContext`，不经过 `Guard.dialContextFor` 的 `v4/v6` 过滤 | CONTRADICTION（P1-5） |
| `internal/probe/registryhost.go:157-160` | `ProbeRegistryHost` | `EndpointMode` 直接 `return probeEndpointTransport` | CONFIRMED |
| `internal/probe/registryhost.go:207-235` | `probeEndpointTransport` | 裸 `&http.Client{Timeout: p.Timeout}` + `client.Do(req)`，无 SafeHTTP Dialer/Redirect 检查 | CONTRADICTION（P1-1） |
| `internal/probe/registryhost.go:196` | `ProbeRegistryHost` | 非 Endpoint 模式用 `v2auth.NewWithResolver(newClient(...), policy)`，HTTP 客户端受 Guard 保护 | CONFIRMED |
| `internal/probe/docker.go:108` / `internal/probe/github.go:46` | Docker/GitHub 探测 | 均使用 `newClient(...)`，走 Probe Guard | CONFIRMED |
| `internal/discover/discover.go:19` / `:100` / `:111` / `:141` | `feedGuard` / `fetchAll` / `fetch` | 发现 feed 用 `safehttp.Default().Client()` 抓取，受 Guard 保护 | CONFIRMED |
| `internal/discover/filter.go:98-120` | `publicHost` | 只做 URL/IP literal 字面检查，并显式声明域名解析交给拨号层 | CONFIRMED |
| `internal/api/relay_pin.go:19-21` | `relayLookup` | 变量默认 `net.DefaultResolver.LookupNetIP(ctx,"ip",host)`，可被测试替换 | CONFIRMED |
| `internal/api/relay_pin.go:44-104` | `ensurePins` | 启动/面板改动时推进状态机；超时取 `cfg.Relay.ResolverTimeout`，缺省 5s；失败进入 `unresolved` 迁移窗口 | CONFIRMED |
| `internal/api/relay_pin.go:133-181` | `resolveRelayHost` | literal 与 DNS 结果均 `CheckIPStrict`，逐个 `Unmap` 后按 `Is4` 分 v4/v6；空结果报错 | CONFIRMED |
| `internal/gateway/gateway.go:236-259` | `New` | 默认 Guard 为 `safehttp.Default()`；`cli := guard.Client()` | CONFIRMED |
| `internal/gateway/gateway.go:275-292` | `New` | `registryAuthTransport` 包裹 `unified.PTransport`，底层仍是 `cli.Transport`；非 Registry 请求回退 `baseCheck` | CONFIRMED |
| `internal/gateway/gateway.go:672-715` | `applyRedirectPolicy` | Registry/CDN 请求用 `v2auth.RedirectPolicy`；`RecheckPolicy` 时调用 `recheckRedirectPolicy` | CONFIRMED |
| `internal/gateway/gateway.go:717-754` | `recheckRedirectPolicy` | 用 `resolver.Resolve(ctx, p.SourceID, toEP.Host())` 重查策略；失败 fail closed | CONFIRMED |
| `internal/gateway/gateway.go:756-` | `withRegistryPolicy` | 解析当前逻辑 Host 策略，target 已知时尝试 `ResolveTarget` | CONFIRMED |
| `internal/gateway/registryprivate.go:181-` | `registryAuthTransport.RoundTrip` | 匿名优先、401/403 后按 Realm 白名单取 Token；最终仍走 `g.cli` 的 Transport | CONFIRMED |
| `internal/gateway/registryauth.go:195-251` | `fetchToken` | 新建 `http.Client{Transport: rt}`，`rt` 即 Gateway 的 base Transport；Redirect 用 `v2auth.RedirectToken` | CONTRADICTION（P1-4） |
| `internal/gateway/pin.go:87-92` | `fallbackClient` | 未钉住中转固定用 `safehttp.Default().StrictClient()`，拨号与重定向均 public-only | CONFIRMED |
| `internal/gateway/pin.go:105-117` | `clientFor` | 已钉住走 `pinnedClient`，未钉住走 `fallbackClient` | CONFIRMED |
| `internal/gateway/pin.go:121-160` | `pinnedClient` | 只拨 `PinHost`；候选逐个 `ParseAddr` → `Unmap` → `checkPinIP`；每 1ms 起一条并发竞速 | CONFIRMED |
| `internal/gateway/pin.go:176-191` | `pinnedClient.dial` | `net.Dialer.Control` 对实际地址 `actual.Unmap()` 再 `checkPinIP`，使用 literal 拨号，无二次 DNS | CONFIRMED |
| `internal/gateway/pin.go:238-256` | `CheckRedirect` | 最多 5 跳；要求 `sameOrigin(via[0], req.URL)`；逐跳 `safehttp.Default().CheckStrict` | CONFIRMED |
| `internal/v2auth/auth.go:140-147` | `NewWithResolver` | `client==nil` 时退回 `http.DefaultClient`；生产 Probe 传入的是受 Guard 保护的 client | CONFIRMED（风险：默认值本身无 Guard） |
| `internal/v2auth/identity.go:225-287` | `RedirectPolicy` | Token 3 跳、Registry/CDN 5 跳；拒绝 HTTPS→HTTP；Token 仅同源；CDN 仅 GET/HEAD + HTTPS | CONFIRMED |
| `main.go:205-209` | 启动装配 | `probe.Configure(cfg.Probe.AllowPrivate, cfg.Network.IPFamily)`，探测与网关共用放行策略 | CONFIRMED |
| `main.go:421-439` | Gateway 构造 | `gateway.New` 注入 `safehttp.New(Options{MaxRedirects:6, AllowPrivate:cfg.Probe.AllowPrivate, IPFamily:cfg.Network.IPFamily})` | CONFIRMED |
| `internal/config/config.go:510-542` | `Load` | 先 `Default()`，读文件、反序列化、`Validate()`；未知键只告警 | CONFIRMED |
| `internal/config/config.go:264-272` | `Relay` | 只有 `pin_grace_hours`、`resolver_timeout` 字段；注释提到的 `Resolver` 字段不存在 | CONTRADICTION（P2-1） |

## 3. 关键链路分析

### 3.1 SafeHTTP：分类、Check、Dialer、Client、Transport、Redirect

- 分类入口唯一：`checkIP` 在 `internal/safehttp/safehttp.go:138-164` 先 `Unmap`，再遍历 `extra`（`:61-87`），随后 `IsLoopback`、`IsPrivate`、未指定/组播/链路本地。`Check`/`CheckStrict` 只决定传入哪组开关（`:101-104`），`Dialer`/`StrictDialer` 只在 `Control` 中使用对应 check（`:168-195`）。
- URL literal：`checkURL` 对 `netip.ParseAddr(host)` 成功时立即 `check(ip)`（`:120-122`），因此 `198.18.0.4`、`::ffff:198.18.0.4` 在 URL 阶段即被拒绝；域名不在 URL 阶段解析。
- IPv4-mapped IPv6：`checkIP` 第一行 `ip = ip.Unmap()`（`:139`），`::ffff:198.18.0.4` 会进入 `198.18.0.0/15` 的 `extra` 命中；`p2_2_red_test.go:32` 覆盖该输入。
- `AllowPrivate`：仅对 `IsPrivate()` 生效（`:154-159`）；`198.18.0.0/15` 属于 `extra`，先于 `IsPrivate` 命中，故不会被 `AllowPrivate` 放行。`fc00::/18` 不在 `extra`，会落入 `IsPrivate`，被 `AllowPrivate` 放行（见 `ip-classification-inventory.md`）。
- Redirect：`clientFor` 的 `CheckRedirect` 以 `len(via) >= MaxRedirects` 拒绝（`:306-308`），所以配置 6 实际允许 5 跳、配置 8 实际允许 7 跳，与任务书 `:1953` 的预期一致；每跳执行 `check(req.URL)`（`:310`）。
- Transport：`clientFor` 每次构造新的 `http.Transport`（`:295-303`），`Client()`/`StrictClient()` 各自独立；`IdleConnTimeout=60s`、`MaxIdleConnsPerHost=8`，没有跨 Guard/配置代际共享。

### 3.2 Probe：Guard 与 `tlsInfo` 的两条系统 DNS 路径

- 生产 `Configure` 只设置 `AllowPrivate` 与 `IPFamily`，`AllowLoopback=false`（`internal/probe/probe.go:85-106`），`CheckURL` 与 `newClient` 都用当前 Guard（`:116-124`）。
- `tlsInfo` 先 `g.Dialer()`（`:247-249`），再 `net.DefaultResolver.LookupNetIP`（`:254`）取候选，`g.OrderIPs` 后取第一个（`:255-259`）；随后 `tls.Dialer` 对**该 literal**拨号（`:262-267`）。当查询失败或过滤后为空时，`target` 保持域名，`td.DialContext` 会再次触发系统解析。这就是任务书 `:1282` 要求单独审计的“两条路径”。
- `tlsInfo` 未调用 `Guard.dialContextFor`，因此 `v4/v6` 的族过滤只作用于预选；若预选为空（例如 `ip_family=v4` 但只有 AAAA），最终拨号仍可能走 v6，且 Probe 结论与 Gateway 回源族不一致（P1-5）。
- `probeEndpointTransport` 完全另起裸客户端（`internal/probe/registryhost.go:234-235`），不经任何 Guard；`EndpointMode` 对所有 `EndpointID>0` 的作业生效（`internal/runner/hostprobe.go:563`）。测试 `internal/probe/endpoint_mode_test.go:13-32` 明确期望 `127.0.0.1` 可达，说明这是既成设计，但与 `config.example.yaml:248-249` “默认只放行公网、域名解析到内网会被安全拨号层拦下”的承诺冲突（P1-1）。

### 3.3 Pin：解析、Unmap、严格回落与重定向

- `resolveRelayHost` 对 literal 与 DNS 结果都走 `safehttp.Default().CheckIPStrict`（`internal/api/relay_pin.go:141-170`），逐个 `Unmap` 后分族；空结果直接失败（`:171-173`）。
- `ensurePins` 用 `relayLookup` 系统解析并受 `ResolverTimeout` 约束（`:44-58`、`:133-139`），解析结果写库并钉住；`unresolved` 窗口内 `pinUsable` 返回 false（`internal/gateway/pin.go:67-81`），`clientFor` 改用 `StrictClient` 回落（`:87-92`、`:105-117`）。
- `pinnedClient` 对存储的 IP 再 `Unmap` + `checkPinIP`（`:145-153`），`Control` 对实际地址复查（`:179-189`），且只拨 literal（`:191`），不会二次解析；1ms 起跑竞速（`:158-171`），赢家取消其余连接。
- 重定向只允许 `sameOrigin(via[0], req.URL)` 且逐跳 `CheckStrict`（`:238-256`），不复用 Gateway 的放宽 Guard。

### 3.4 Discover

- Feed 使用 `safehttp.Default()` 的 Client（`internal/discover/discover.go:19`、`:100`），重定向和拨号均受 Guard 约束；`publicHost` 只对候选做字面检查（`internal/discover/filter.go:98-120`），域名解析留给拨号层，符合禁 SSRF 的意图。

### 3.5 Gateway / Registry / Token

- 普通 `g.cli` 来自 `guard.Client()`（`internal/gateway/gateway.go:259`），所有 `g.cli.Do`（如 `git.go:136`、`registry.go:477`、`stream.go:379`）共享同一 Transport。
- Registry 场景把 `registryAuthTransport` 包在 `unified.PTransport{Base: cli.Transport}` 外（`gateway.go:275-282`），`fetchToken` 又用同一个 `rt` 新建 `http.Client`（`registryauth.go:195-251`），因此 Token 请求与 Gateway 共用拨号器、连接池和 TLS 会话缓存，违反任务书 §5.6 `:1355-1365` 的“独立 Token Guard/Transport/连接池”（P1-4）。
- Registry Redirect 由 `applyRedirectPolicy` → `v2auth.RedirectPolicy` → `recheckRedirectPolicy` 组成（`gateway.go:688-754`），限制 5 跳、拒绝 HTTPS→HTTP、跨 Origin 清 Authorization、CDN 清 Cookie；Token Redirect 用 `RedirectToken`（`identity.go:260-273`），限制 3 跳且仅同源。

### 3.6 API / Relay

- `relayLookup` 是唯一可替换的 DNS 注入点（`internal/api/relay_pin.go:19-21`）；`resolveRelayHost` 的所有路径均落 `CheckIPStrict`（`:133-181`），没有第二套网段表。
- `ensurePins` 只在启动和面板改动时运行，不参与每次拨号；`pinnedClient` 的 `Control` 是 DNS Rebinding 的最终闸门。

### 3.7 main.go 初始化

- `probe.Configure` 在 `main.go:206` 先于 Gateway 构造执行，Probe Guard 与 Gateway Guard 分别构造：Probe `MaxRedirects=8`（`probe.go:79`），Gateway `MaxRedirects=6`（`main.go:439`）。
- 两者共享 `AllowPrivate=cfg.Probe.AllowPrivate` 与 `IPFamily=cfg.Network.IPFamily`（`main.go:205-209`、`:439`），即“探测能连的，回源也能连”的显式耦合；Gateway 没有独立的私网开关，也没有独立的 FakeIP Resolver/Canary 注入点。

## 4. 任务书 §5.3 / §5.8 / §5.9 对照

| 任务书要求 | 代码事实 | 判定 |
|---|---|---|
| `gateway.fakeip_resolver` / `gateway.fakeip_canary` 两个配置项 | `internal/config/config.go:293-317` 无 Gateway 段；`config.example.yaml` 无该键；全仓生产代码 grep 无命中 | CONFIRMED（未实现） |
| 两项同时不存在则 FakeIP 不启用 | 当前没有任何 FakeIP 解析路径，天然满足 | CONFIRMED |
| 仅配置一项为配置错误 | `Load` 对未知 YAML 键只 `log.Printf` 告警（`config.go:536-538`），不会报错；前提字段也不存在 | CONTRADICTION（P2-4） |
| Resolver 必须 IP:port，地址本身不得 DNS 解析 | 无 Resolver 字段/构造代码 | CONFIRMED（未实现） |
| 不可用时不回退系统 DNS | 现网所有路径均系统 DNS；`tlsInfo` 在解析失败时还会回落域名再次系统解析（`probe.go:253-260`） | CONFIRMED（未实现 FakeIP） |
| `auto/v4/v6` 全部使用专用 Resolver | `auto` 交 `net.Dialer` 内部系统解析；`v4/v6` 用 `net.DefaultResolver`（`safehttp.go:243-282`） | CONFIRMED（使用系统 Resolver） |
| 解析、选择、拨号使用同一结果、不得二次解析 | SafeHTTP `v4/v6` 用 literal 二次拨号（无再解析）；`auto` 无显式解析结果；`tlsInfo` 可能二次解析（P1-5） | CONTRADICTION（P1-5，仅 Probe） |
| Canary 分族与同 Resolver 实例 | 无 Canary 代码 | CONFIRMED（未实现） |
| DNS 混合策略（含 FakeIP 即整组校验） | 无 FakeIP 结果进入拨号层 | CONFIRMED（未实现） |
| 完整 Dial 授权上下文字段 | `Guard.dialContextFor` 只接收 `network/addr/check`（`safehttp.go:243`）；Client 不携带 URL Host、Endpoint、selectedIP、generation | CONFIRMED（未实现；P2-6） |
| selectedIP 属于 resolvedIPs 且实际拨号 IP 等于 selectedIP | `auto` 无 selectedIP；`v4/v6` 只在循环内选首个成功 literal，未记录；`tlsInfo` 的预选与最终拨号可能不同 | CONTRADICTION（P1-5）；Gateway 侧 UNVERIFIED |
| 每次 Redirect 重建授权上下文、连接池不跨 generation | `CheckRedirect` 只重跑 URL check；Transport 与 Client 无 generation 维度 | CONFIRMED（未实现；P2-6） |

## 5. DNS 错误与故障分类

| 文件:行号 | 函数 | 行为 | 判定 |
|---|---|---|---|
| `internal/safehttp/safehttp.go:260-262` | `dialContextFor` | `LookupNetIP` 错误原样返回，不包装为 DNS 类别 | CONFIRMED |
| `internal/probe/probe.go:190-212` | `classifyDialError` | `*net.DNSError`→`DNS_FAILED`；`net.Error.Timeout()`→`TIMEOUT`；`net.OpError.Op=="dial"`→`CONNECT_FAILED`；其余→`TLS_HANDSHAKE_FAILED` | CONFIRMED |
| `internal/probe/registryhost.go:651-665` | `classifyErr` | `context.DeadlineExceeded`/`net.Error.Timeout()` 先于 `*net.DNSError` 判断，DNS 超时会被归为 `TransportTimeout` 而非 `TransportDNS` | CONFIRMED（P2-5 记录） |
| `internal/probe/registryhost.go:662-665` | `classifyErr` | NXDOMAIN/SERVFAIL 等非超时 `*net.DNSError` 归为 `TransportDNS` | CONFIRMED |

当前没有对 NXDOMAIN、SERVFAIL、DNS timeout 做差异化重试或降级；所有路径失败即返回，由上层按通用 transport 错误处理。任务书要求的 Resolver degraded 标记不存在。

## 6. selectedIP、DNS Rebinding、连接池与 generation

- **DNS Rebinding**：SafeHTTP 在 `Control` 用实际连接地址复查（`internal/safehttp/safehttp.go:183-193`），Pin 在 `Control` 对 `actual.Unmap()` 复查（`internal/gateway/pin.go:179-189`），两条路径都不依赖首次解析结果，因此“先公网后内网”的重绑定在拨号时会被拦截。这个结论仅覆盖“最终地址必须公网”，不覆盖“最终地址必须等于 selectedIP”。
- **selectedIP**：`auto` 档由标准库完成双栈竞速，代码没有拿到最终 IP；`v4/v6` 档在 `dialContextFor` 循环里逐个拨 literal，成功即返回，但没有把 IP 写入任何上下文（`safehttp.go:243-282`）。Gateway 的 `g.cli` 也不暴露拨号结果。任务书 §5.8 `:1731-1744` 要求的 `resolvedIPs/selectedIP/实际拨号 IP` 无法从现有代码取得。
- **连接池**：SafeHTTP 每个 `Client` 一个 Transport（`safehttp.go:294-303`）；Gateway 全局复用 `g.cli`（`gateway.go:259`），Registry 与 Token 共用底层 `cli.Transport`，Pin 另有独立 Transport（`pin.go:229-246`），Probe 每次 `newClient` 新建 Transport（`probe.go:120-124`）。没有按 Guard/配置代际分池的机制。
- **generation**：`internal/safehttp`、`internal/probe`、`internal/config` 中不存在 Resolver/Guard/Transport generation 字段或切换逻辑；`main.go:108` 的 `Generation` 是凭据快照字段，与此无关。任务书 §5.9 的“新代完整构造后切换、旧池关闭、Token cache 失效”均未实现。
- **双栈竞速**：`auto` 使用 `net.Dialer` 的 Happy Eyeballs（`safehttp.go:254-261`），`FallbackDelay` 被压到 1ms（`:177-183`）；`OrderIPs` 在 `auto` 仍按 v4 优先排序（`:207-229`），仅用于 `tlsInfo` 这类自己握手的场景，不参与 Gateway 拨号。

## 7. 发现清单（本文件相关）

### P0

- 无。说明：`EndpointMode` 裸客户端具备 SSRF 面，但既有测试 `internal/probe/endpoint_mode_test.go:13-32` 明确把它当设计行为，故按 P1 记录；若 `/api/sources` 及其 Endpoint 写接口对非管理员可达，应升级为 P0。

### P1

- **P1-1 ENDPOINT_PROBE_NO_GUARD**：`probeEndpointTransport` 使用裸 `&http.Client{Timeout: p.Timeout}`（`internal/probe/registryhost.go:234-235`），对所有 `EndpointID>0` 的探测生效（`internal/runner/hostprobe.go:563`），绕过 `probe.allow_private`、SafeHTTP `Control` 与 Redirect 检查；与 `config.example.yaml:248-249` 的“默认只放行公网”承诺冲突。证据：`internal/probe/endpoint_mode_test.go:13-32` 证明 `127.0.0.1` 在 EndpointMode 下预期可达。
- **P1-4 TOKEN_TRANSPORT_SHARED**：`fetchToken` 只用新 `http.Client` 包住既有 `rt`（`internal/gateway/registryauth.go:236-251`），`rt` 来自 `registryAuthTransport.base`，最终是 `cli.Transport`（`internal/gateway/gateway.go:275-282`），Token 与 Gateway 共用拨号器/连接池；违反任务书 `:1355-1365`、`:1381`、`:1761-1762` 的独立 Token Guard/Transport/连接池与代际绑定要求。
- **P1-5 TLSINFO_DOUBLE_RESOLVE**：`tlsInfo` 先系统解析并用 `OrderIPs` 选首个（`internal/probe/probe.go:254-260`），失败/为空时回退域名让 `tls.Dialer` 再次系统解析（`:262-267`）；且未走 `Guard.dialContextFor`，`v4/v6` 档可能拨到另一族。与任务书 `:1282` 的两条系统 DNS 路径审计要求、以及 `network.ip_family` 的“只用该族”语义冲突。

### P2

- **P2-1 RELAY_RESOLVER_DOC_ONLY**：`Relay` 注释声称有 `Resolver` 字段（`internal/config/config.go:270-271`），`config.example.yaml:224-225` 也提示“钉住解析专用 DNS”，但结构体在 `:272` 直接结束，没有该字段；`relayLookup` 固定系统解析（`internal/api/relay_pin.go:19-21`）。
- **P2-3 PIN_COMMENT_STALE**：`pin.go:65-66` 注释称未钉住走 `g.privClient`（系统解析），实际 `clientFor` 走 `fallbackClient()` 的 `StrictClient`（`pin.go:105-117`）；`privClient` 仅在 `gateway.go:116` 声明、`:342` 赋值，无读取点，是死字段。
- **P2-5 DNS_TIMEOUT_MISCLASSIFIED**：`classifyErr` 先判断 `context.DeadlineExceeded`/`net.Error.Timeout()` 再判断 `*net.DNSError`，DNS 超时会被归为 `TransportTimeout` 而非 `TransportDNS`（`internal/probe/registryhost.go:651-665`；本项记录在 §5 表格 `:132`，原 §7 摘要漏列）。
- **P2-6 NO_DIAL_CONTEXT_GENERATION**：无 `selectedIP`、`resolvedIPs`、Resolver identity/generation、Guard generation、Transport 类型字段；连接池无代际隔离（`safehttp.go:243-282`、`:294-313`）。

## 8. 未验证项

- `UNVERIFIED`：真实 DNS Rebinding 攻击下的拨号行为未做运行时注入；结论仅基于 `Control` 静态路径。
- `UNVERIFIED`：`auto` 档 `net.Dialer` 在目标平台的 RFC 6724 排序与 1ms `FallbackDelay` 的实际竞速结果；未做跨平台实测。
- `UNVERIFIED`：Registry/CDN Redirect 在真实 3xx 链上的完整跳数与凭据清理；仅按 `v2auth.RedirectPolicy` 静态阅读。
- `UNVERIFIED`：`probeEndpointTransport` 的 SSRF 可达性取决于面板/API 鉴权边界，本次未审计鉴权中间件。
