# 3.5.28 G0 Config 清单与 Gateway/Probe 耦合证据

- 代码基线：`a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8`
- 取证 HEAD：`d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`
- 任务书：`docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md`，Blob `f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb`
- 审查范围：`internal/config/config.go`、`internal/config/file.go`、`internal/config/docs.go`、`config.example.yaml`，以及 `main.go` 的配置加载/覆盖/校验与 Gateway/Probe 初始化；只覆盖与 Dial/IP/Resolver/FakeIP 相关的字段与耦合。
- 方法：逐段阅读 `Config`/`Default`/`Load`/`Validate`，用 `grep` 核对字段、默认值、校验与使用点；对照任务书 §5.3、§5.9 和 §6.3；不修改配置、Schema 或生产代码。
- 限制：未启动服务做配置热加载测试；结论来自静态调用图与默认值表。`UNVERIFIED` 项单列。
- 生成日期：2026-12-06
- 作者：Hermes G0 subagent

## 1. 结论摘要

- 顶层 `Config` 没有 `Gateway` 段，也没有 `fakeip_resolver`/`fakeip_canary`；FakeIP 相关配置在基线上完全不存在。
- `Relay` 只有 `pin_grace_hours` 与 `resolver_timeout`；注释和示例暗示的“钉住解析专用 DNS（Resolver）”字段不存在，Relay Pin 实际永远走 `net.DefaultResolver`。
- 配置只在启动时加载/校验一次；`probe.Configure` 与 Gateway Guard 都只构造一次，没有 Resolver/Guard/Transport generation，也没有热切换。
- Gateway 与 Probe 共用 `cfg.Probe.AllowPrivate` 和 `cfg.Network.IPFamily`，但重定向上限不同（Probe 8、Gateway 6）。
- 本文件关联发现：P0=0、P1=2（P1-1、P1-4）、P2=4（P2-1、P2-2、P2-4、P2-6）。全局计数以三份文件合并后为准。

## 2. 顶层结构与加载顺序

| 文件:行号 | 符号 | 行为 | 判定 |
|---|---|---|---|
| `internal/config/config.go:1-2` | 包注释 | 声明优先级“命令行 > 环境变量 > 配置文件 > 内置默认” | CONFIRMED |
| `internal/config/config.go:293-317` | `Config` | 聚合 `Raw/Git/Registry/GitHub/Network/Sources/Parallel/Private/Relay/Hedge/Probe/Auth/Limits/Metrics/Access/Backup/CDN/Logging`；**无 Gateway 字段** | CONFIRMED |
| `internal/config/config.go:377-489` | `Default` | 构造全部默认值；`Network.IPFamily="auto"`（`:455`）、`Relay.PinGraceHours=24`/`ResolverTimeout=5s`（`:461-464`）、`Probe.AllowPrivate=false`（`:466`） | CONFIRMED |
| `internal/config/config.go:493-508` | `RequireHostProbeFields` | 已有配置文件缺三个 Host Probe 字段时 fail-fast，不从默认值补齐 | CONFIRMED |
| `internal/config/config.go:510-542` | `Load` | `Default()` → 读文件（不存在且非必需则返回默认）→ 清空 `HostProbeRepos` → `yaml.Unmarshal` → `Validate()` → 未知键仅告警 | CONFIRMED |
| `internal/config/config.go:536-538` | `Load` | 未知 YAML 键只 `log.Printf("配置警告…已忽略")`，不阻止启动 | CONFIRMED |
| `internal/config/config.go:585-` | `Validate` | 先 `validateHostProbe`，再校验 addr/data/logging/access/cache/relay/network 等 | CONFIRMED |
| `internal/config/config.go:673-677` | `Validate` | `PinGraceHours`、`ResolverTimeout` 不得为负 | CONFIRMED |
| `internal/config/config.go:679-685` | `Validate` | `network.ip_family` 仅接受 `""/auto/v4/v6`；空归一为 `auto`；其余报错 | CONFIRMED |
| `main.go:127-136` | `main` | 只定义 `-config`、`-addr`、`-data`、`-no-seed`（另有 `-version` 早退） | CONFIRMED |
| `main.go:146-160` | `main` | 默认优先 `/config/config.yaml`（目录存在时），否则 `./config.yaml`；`MigrateFile` 在 `Load` 前执行 | CONFIRMED |
| `main.go:166-191` | `main` | `Load` → `WriteTemplate`（首次缺文件时写默认模板）→ `applyOverrides`（env 后 flag）→ 再 `Validate` | CONFIRMED |
| `main.go:698-721` | `applyOverrides` | 先 `ADDR/DATA_DIR/CACHE_DIR`，再显式 flag 覆盖；flag 用 `flag.Visit` 判断是否真的出现 | CONFIRMED |
| `internal/config/file.go:87-` | `WriteTemplate` | 用默认值生成完整模板并补字段注释；首次启动落盘 | CONFIRMED |
| `internal/config/docs.go:5-140` | `fieldDocs` | 每个 YAML 叶子的中文说明；`network.ip_family` 在 `:51`，`relay.resolver_timeout` 在 `:105`，`probe.allow_private` 在 `:106`；**无 fakeip 键** | CONFIRMED |

## 3. Dial/IP/Resolver 相关字段清单

| 配置键 | 结构定义 | 默认值 | 校验 | 示例/文档 | 实际使用点 | 判定 |
|---|---|---|---|---|---|---|
| `network.ip_family` | `internal/config/config.go:168-169` | `auto`（`:455`） | `auto/v4/v6`，空→auto（`:679-685`） | `config.example.yaml:130-133`；`docs.go:51` | `main.go:206`（Probe）、`main.go:439`（Gateway） | CONFIRMED |
| `probe.allow_private` | `config.go:357-358` | `false`（`:466`） | 布尔，无额外校验 | `config.example.yaml:251-253`；`docs.go:106` | `main.go:206`、`main.go:439`；`internal/probe/probe.go:95-106` | CONFIRMED |
| `probe.interval_sec` | `config.go:360` | `30`（`:467`） | 正值检查在 runner/上层 | `config.example.yaml:255` | `main.go:537` | CONFIRMED |
| `probe.concurrency` | `config.go:361` | `8`（`:467`） | 同上 | `config.example.yaml:256` | `main.go:538` | CONFIRMED |
| `probe.timeout_sec` | `config.go:362` | `45`（`:467`） | 同上 | `config.example.yaml:257` | `main.go:539`、`:565` | CONFIRMED |
| `probe.sample_mib` | `config.go:363` | `4`（`:467`） | 同上 | `config.example.yaml:258` | `main.go:532` | CONFIRMED |
| `probe.host_probe_repos` | `config.go:368` | 内置 9 个 Host 映射（`:468-480`） | 非空、仅 `*.pkg.dev` 通配、规范化去重（`:544-582`） | `config.example.yaml:259-269` | `main.go:561` | CONFIRMED |
| `probe.host_probe_interval_sec` | `config.go:371` | `21600` | 正数且不溢出（`:544-557`） | `config.example.yaml:271` | `main.go:563` | CONFIRMED |
| `probe.host_probe_scan_sec` | `config.go:373` | `30` | 正数且不溢出 | `config.example.yaml:272` | `main.go:564` | CONFIRMED |
| `relay.pin_grace_hours` | `config.go:267` | `24`（`:462`） | 非负（`:673-675`） | `config.example.yaml:221-223`；`docs.go:104` | `internal/api/relay_pin.go:54-56` | CONFIRMED |
| `relay.resolver_timeout` | `config.go:269` | `5s`（`:463`） | 非负（`:676-678`） | `config.example.yaml:226-227`；`docs.go:105` | `internal/api/relay_pin.go:50-53` | CONFIRMED |
| `relay.resolver`（注释声称） | **不存在**；`Relay` 在 `config.go:272` 结束 | — | — | `config.go:270-271`、`config.example.yaml:224-225` 以注释/提示形式出现 | 无 | CONTRADICTION（P2-1） |
| `gateway.fakeip_resolver` | **不存在** | — | — | 仅任务书 `:1287` | 无 | CONFIRMED（未实现；P2-4） |
| `gateway.fakeip_canary` | **不存在** | — | — | 仅任务书 `:1288` | 无 | CONFIRMED（未实现；P2-4） |

## 4. Gateway / Probe 初始化耦合

| 文件:行号 | 行为 | 判定 |
|---|---|---|
| `main.go:205-209` | 注释“探测与网关共用安全拨号”；`probe.Configure(cfg.Probe.AllowPrivate, cfg.Network.IPFamily)`；`allow_private=true` 时打印“仅限自建源场景” | CONFIRMED |
| `main.go:421-439` | `gateway.New` 的 `Options.Guard = safehttp.New(safehttp.Options{MaxRedirects: 6, AllowPrivate: cfg.Probe.AllowPrivate, IPFamily: cfg.Network.IPFamily})` | CONFIRMED |
| `internal/probe/probe.go:77-80` | Probe 包级 Guard 默认 `MaxRedirects: 8` | CONFIRMED |
| `internal/probe/probe.go:95-106` | `configure` 用 `AllowPrivate`、`AllowLoopback=false`、`IPFamily` 重建 Guard；`guardMu` 保护 | CONFIRMED |
| `main.go:532-566` | Probe 采样、周期、并发、超时、Host Probe 仓库/周期均来自 `cfg.Probe` | CONFIRMED |
| `main.go:439` | Gateway 没有独立的 `gateway.allow_private`；同一个 `probe.allow_private` 同时打开 Probe 与 Gateway 的内网访问 | CONFIRMED（耦合） |
| `main.go:190-193` | 覆盖后的配置再 `Validate()`；之后各组件只读该快照 | CONFIRMED |
| `internal/api/config.go:407-408` | 设置页可改 `relay.resolver_timeout`；没有 Resolver 地址字段 | CONFIRMED |
| 全局 grep `probe.Configure` | 生产仅 `main.go:206` 一处；其余均为测试 | CONFIRMED |

### 4.1 耦合后果

1. `probe.allow_private=true` 会同时允许 Gateway 回源到 RFC1918/ULA（`main.go:439`），不是只影响探测；配置文档把它描述为“源就架在自己局域网时才打开”，没有说明它同时放宽 Gateway（`config.example.yaml:252`）。
2. 二者共用 `network.ip_family`：Probe 的 `tlsInfo` 在族过滤上还有独立缺陷（P1-5），但 Gateway 走 `safehttp.dialContextFor` 的 `v4/v6` 分支。
3. Gateway 的 `MaxRedirects=6` 与 Probe 的 `MaxRedirects=8` 不同，但都由同一份 SafeHTTP 实现计数（实际分别 5/7 跳），任务书 `:1953` 已按此预期记录。

## 5. 配置代际与热加载

| 任务书 §5.9 要求 | 代码事实 | 判定 |
|---|---|---|
| Resolver 代际 | 无 Resolver 字段/对象 | CONFIRMED（未实现） |
| Canary 结果代际 | 无 Canary | CONFIRMED（未实现） |
| FakeIP4/6 授权状态 | 无 | CONFIRMED（未实现） |
| Guard 代际 | `probe.Configure` 只在启动/测试调用；Gateway Guard 在 `main.go:439` 构造一次；无 generation 字段 | CONFIRMED（未实现） |
| HTTP/Registry/Token Transport 代际 | 每个 Client 一个 Transport；Registry/Token 共用 base；无代际切换 | CONTRADICTION（Token 部分，P1-4） |
| Token cache 绑定代际 | `tokenKey` 含 `SourceID/EndpointID/EndpointGen/Host/Realm/Service/Scope/CredGen/PolicyGen`（`internal/gateway/registryauth.go`），不含 Guard/Transport generation | CONTRADICTION（P1-4 的一部分） |
| 新代完整构造后线性切换、旧池关闭 | 无配置热加载；进程重启才生效（`config.example.yaml:11-12` 说明“除日志级别外需重启”） | CONFIRMED（未实现） |

## 6. 文档/示例与代码的矛盾

### 6.1 `relay.resolver` 只存在于注释（P2-1）

- `internal/config/config.go:270-271` 注释：“`Resolver` 指定钉住解析专用的 DNS（如 `223.5.5.5:53`），空 = 系统解析。”
- 同一结构体 `:272` 已结束，没有 `Resolver` 字段；`config.example.yaml:224-225` 也在 `resolver_timeout` 上方写“钉住解析专用 DNS，如 …；留空用系统解析”，但没有 `resolver:` 键。
- 实际 `relayLookup` 固定 `net.DefaultResolver.LookupNetIP`（`internal/api/relay_pin.go:19-21`），`relay.resolver_timeout` 只限制这次系统解析（`:50-53`）。
- 判定：CONTRADICTION。用户按示例配置 `relay.resolver: 223.5.5.5:53` 会被 `Load` 当作未知键告警并忽略（`config.go:536-538`）。

### 6.2 `network.ip_family` 语义（P2-2）

- `config.example.yaml:132`：“auto = IPv4 优先、连不上回退 IPv6；v4 / v6 = 只用该族”。
- `internal/config/config.go:166-167` 与 `internal/config/docs.go:51` 均写“auto = 双栈竞速，先握手成功者优先”。
- `internal/safehttp/safehttp.go:25-37`、`:254-261` 的实现是 `net.Dialer` Happy Eyeballs，`FallbackDelay=1ms`，不是“v4 优先失败后回退”。
- 判定：CONTRADICTION。示例会把运维引向错误的容量/故障预期。

### 6.3 Probe 公网承诺（P1-1，跨文件）

- `config.example.yaml:248-249`：“探测会请求用户填的源地址，默认只放行公网：域名解析到内网、重定向到内网、Docker 认证地址指向内网，都会被安全拨号层拦下。”
- `probeEndpointTransport` 对所有 `EndpointID>0` 的作业使用裸 `http.Client`（`internal/probe/registryhost.go:234-235`、`internal/runner/hostprobe.go:563`），不经过安全拨号层。
- 判定：CONTRADICTION（P1-1）。详见 `resolver-callgraph.md` 与 `ip-classification-inventory.md`。

## 7. FakeIP 配置缺口

| 项 | 现状 | 判定 |
|---|---|---|
| `gateway` 配置段 | `Config` 无该字段（`config.go:293-317`） | CONFIRMED（未实现） |
| `fakeip_resolver` | 全仓生产代码无命中；无 Resolver 地址解析/连接代码 | CONFIRMED（未实现） |
| `fakeip_canary` | 全仓生产代码无 `canary` 命中（仅注释提及 fakeip） | CONFIRMED（未实现） |
| “仅配置一项 = 配置错误” | 未知键只告警（`config.go:536-538`），当前无法表达该错误 | CONTRADICTION（P2-4） |
| Resolver 必须 IP:port、不得 DNS 解析 | 无字段可校验 | CONFIRMED（未实现） |
| 配置代际（§5.9） | 无热加载/代际对象 | CONFIRMED（未实现；P2-6） |

## 8. main.go 初始化时序

1. `-version` 早退（`main.go:138-142`），不读配置/数据库。
2. 解析配置路径（`main.go:144-160`），先 `MigrateFile` 再做 `Load`（`:161-170`）。
3. `Load` 自带一次 `Validate`（`config.go:531-533`）；`main` 在 `applyOverrides` 后再 `Validate`（`main.go:191-193`），保证 env/flag 覆盖后的值合法。
4. 首次缺文件时 `WriteTemplate` 写默认模板（`main.go:170-178`），模板值不受 env/flag 影响。
5. `probe.Configure`（`main.go:206`）在所有 Guard 构造之前执行，建立 Probe 的包级 Guard。
6. `gateway.New`（`main.go:421`）独立构造 Gateway Guard（`:439`），不复用 Probe Guard 实例，但复用同样的 `AllowPrivate/IPFamily` 配置。
7. 配置在进程内不再重载；修改 `network.ip_family`、`probe.allow_private`、`relay.*` 需重启（与 `config.example.yaml:11-12` 一致）。

## 9. 发现清单（本文件相关）

### P0

- 无。

### P1

- **P1-1 ENDPOINT_PROBE_NO_GUARD**：示例承诺的“探测默认只放行公网”在 EndpointMode 下不成立（`config.example.yaml:248-249` vs `internal/probe/registryhost.go:234-235`、`internal/runner/hostprobe.go:563`）。
- **P1-4 TOKEN_TRANSPORT_SHARED**：Token 与 Gateway 共用 Transport/连接池（`internal/gateway/gateway.go:275-282`、`internal/gateway/registryauth.go:195-251`），且 token cache key 不含 Guard/Transport generation；违反任务书 §5.6/§5.9。

### P2

- **P2-1 RELAY_RESOLVER_DOC_ONLY**：`Relay.Resolver` 注释与示例存在、字段不存在；实际始终系统 DNS（`internal/config/config.go:270-272`、`config.example.yaml:224-225`、`internal/api/relay_pin.go:19-21`）。
- **P2-2 IP_FAMILY_DOC_MISMATCH**：示例写“IPv4 优先、连不上回退 IPv6”，代码/字段文档写“双栈竞速”（`config.example.yaml:132` vs `internal/config/config.go:164-167`、`internal/config/docs.go:51`、`internal/safehttp/safehttp.go:254-261`）。
- **P2-4 NO_GATEWAY_FAKEIP_CONFIG**：无 `gateway` 配置段与 `fakeip_resolver`/`fakeip_canary`；未知键只告警，无法实现“仅配置一项即错误”（`internal/config/config.go:293-317`、`:536-538`；任务书 `:1286-1292`）。
- **P2-6 NO_CONFIG_GENERATION**：配置只在启动加载，Guard/Transport/Token cache 无 generation 或热切换（`main.go:190-193`、`:206`、`:439`；任务书 `:1752-1765`）。

## 10. 未验证项

- `UNVERIFIED`：`WriteTemplate` 生成的模板是否与 `fieldDocs` 全量一致；本次只读 `docs.go` 与关键 YAML 段，未逐键 diff 生成文件。
- `UNVERIFIED`：设置页保存路径是否会把未知 `gateway.*` 键原样写回；`internal/api/config.go` 仅按白名单字段读写，未做全量审计。
- `UNVERIFIED`：进程收到 SIGHUP 或文件变更时是否有隐藏重载；全仓 grep 未见 `SIGHUP`/reload 逻辑，但未审计部署脚本。
- `UNVERIFIED`：`relay.resolver_timeout` 在 DNS 查询超时之外的连接超时语义；仅见 `internal/api/relay_pin.go:50-53` 的 context 超时。
