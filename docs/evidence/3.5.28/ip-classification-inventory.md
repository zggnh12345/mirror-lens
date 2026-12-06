# 3.5.28 G0 IP 分类与 AllowPrivate 证据

- 代码基线：`a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8`
- 取证 HEAD：`d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`
- 任务书：`docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md`，Blob `f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb`
- 审查范围：`internal/safehttp` 的地址分类与 AllowPrivate/URL literal/Unmap/Strict 路径；`internal/probe`、`internal/gateway/pin.go`、`internal/api/relay_pin.go`、`internal/discover` 对分类器的复用与隔离；任务书 §5.2 地址分类目标、§5.4 分族规则。
- 方法：逐行阅读 `safehttp.go` 的分类与拨号代码；用 `grep` 枚举全部 `CheckIP*`/`StrictClient`/`CheckStrict` 调用点；不运行 `go test`，仅引用 `baseline-test-report.md` 的全量测试结果与既有 `netip` 边界探针断言；不改生产代码、测试、Schema、配置、CI。
- 限制：这是静态分类审查，不是运行时攻击测试；`netip.IsPrivate()` 的语义按 Go 1.27.3 标准库行为记录，未对每个 Go 版本回归。FakeIP 生产 Resolver/Canary 不存在，故 FakeIP 授权链只能做“缺失”取证。
- 生成日期：2026-12-06
- 作者：Hermes G0 subagent

## 1. 结论摘要

- 任务书要求的“统一分类器”不存在。唯一网段表是 `internal/safehttp/safehttp.go:61-87` 的 `extra`，分类结果是布尔放行/拒绝，没有 `FakeIP4/FakeIP6/RFC1918/ULA/...` 类别输出。
- FakeIP4 `198.18.0.0/15` 已被 `extra` 覆盖，任何开关下都拒绝；URL literal 与 IPv4-mapped IPv6 都能正确拦截。
- FakeIP6 `fc00::/18` 没有任何独立条目，完全落入 `fc00::/7` 的 `IsPrivate()`；`AllowPrivate=true` 时会被当作普通 ULA 放行，URL literal 也一样。这与任务书 `:1267`、`:1272-1276` 直接冲突。
- 本文件关联发现：P1-1、P1-2、P1-3、P1-6（定义见第 7 节）；P0=0。

## 2. 任务书目标 vs 当前实现

| 任务书要求（行号） | 当前实现 | 判定 |
|---|---|---|
| 先 `Unmap()` 再分类（`:1266`） | `checkIP` 第一行 `ip = ip.Unmap()`（`internal/safehttp/safehttp.go:139`） | CONFIRMED |
| FakeIP4 独立识别 `198.18.0.0/15`（`:1262`） | `extra` 含 `"198.18.0.0/15"`（`safehttp.go:68`），先于 Loopback/IsPrivate 命中（`:143-147`） | CONFIRMED |
| FakeIP6 独立识别 `fc00::/18`（`:1263`） | `extra` 无 `fc00::/18`；`fc00::/18` 被 `IsPrivate()` 覆盖（`:154`） | CONTRADICTION（P1-2） |
| FakeIP4/FakeIP6 从 RFC1918/ULA 中独立识别（`:1267`） | 只有“特殊网段/私网”二值判断；无类别枚举，无 FakeIP6 分支 | CONTRADICTION（P1-2） |
| 只有一个事实源（`:1268`） | 网段表只在 `safehttp.go:61-87`；Gateway/Probe/Pin/Discover 均调用同一 Guard，未复制网段表 | CONFIRMED（但事实源本身不完整） |
| 输出至少 11 类（`:1269`） | 无分类结果类型，只有 `error/nil` | CONFIRMED（未实现） |
| FakeIP4/FakeIP6 不得经通用 `AllowPrivate` 放行（`:1272`） | FakeIP4 被 `extra` 拦住；FakeIP6 被 `IsPrivate` + `allowPrivate` 放行（`:154-159`） | CONTRADICTION（P1-3） |
| URL literal 永远拒绝（FakeIP 语义，`:1273`） | `198.18.0.4` literal 拒绝；`fc00::1` literal 在 `AllowPrivate=true` 时放行 | CONTRADICTION（P1-3） |
| 普通 ULA 仍按既有 AllowPrivate 规则（`:1275`） | `fd00::/8`、`fc00:4000::/…` 等普通 ULA 在 `AllowPrivate=true` 时放行（`:154-159`） | CONFIRMED |
| FakeIP6 分类优先于普通 ULA（`:1276`） | 无 FakeIP6 分类，`IsPrivate` 先吞掉整个 `fc00::/7` | CONTRADICTION（P1-2） |
| Probe 不接入 Gateway Resolver/Canary（`:1279`） | Probe 有自己的 Guard，无 Resolver/Canary 注入（`internal/probe/probe.go:77-106`） | CONFIRMED |
| `probe.allow_private=true` 普通 ULA 兼容语义回归（`:1280`） | `AllowPrivate` 直接传给 `checkIP`，ULA 放行（`probe.go:95-106`、`safehttp.go:154-159`） | CONFIRMED |
| `probe.tlsInfo()` 两条系统 DNS 路径单独审计（`:1282`） | 两条路径存在且行为不一致（见 `resolver-callgraph.md` P1-5） | CONTRADICTION（P1-5，跨文件） |

## 3. 分类规则逐行表

| 文件:行号 | 函数 | 行为 | 判定 |
|---|---|---|---|
| `internal/safehttp/safehttp.go:61-87` | `extra` | 固定拒绝表：`0.0.0.0/8`、`100.64.0.0/10`（CGNAT）、`169.254.0.0/16`、`192.0.0.0/24`、`192.0.2.0/24`、`192.88.99.0/24`、`198.18.0.0/15`、`198.51.100.0/24`、`203.0.113.0/24`、`224.0.0.0/4`、`240.0.0.0/4`、`255.255.255.255/32`、`::/128`、`64:ff9b::/96`、`64:ff9b:1::/48`、`100::/64`、`2001::/23`、`2001:2::/48`、`2001:db8::/32`、`2002::/16`、`3fff::/20`、`5f00::/16`、`fe80::/10`、`fec0::/10`、`ff00::/8` | CONFIRMED |
| `internal/safehttp/safehttp.go:68` | `extra` | 仅有 `"198.18.0.0/15" // 基准测试 / FakeIP`；没有 `fc00::/18` | CONTRADICTION（P1-2） |
| `internal/safehttp/safehttp.go:139` | `checkIP` | `ip = ip.Unmap()`，IPv4-mapped IPv6 在分类前还原为 v4 | CONFIRMED |
| `internal/safehttp/safehttp.go:140-142` | `checkIP` | 无效地址直接 `errBlocked` | CONFIRMED |
| `internal/safehttp/safehttp.go:143-147` | `checkIP` | `extra` 命中即拒绝，优先级最高；`AllowPrivate`/`AllowLoopback` 均不能放行 | CONFIRMED |
| `internal/safehttp/safehttp.go:148-153` | `checkIP` | Loopback 仅 `allowLoopback` 放行 | CONFIRMED |
| `internal/safehttp/safehttp.go:154-159` | `checkIP` | `ip.IsPrivate()`（RFC1918 + `fc00::/7` ULA）仅 `allowPrivate` 放行 | CONFIRMED（但吞掉 FakeIP6） |
| `internal/safehttp/safehttp.go:160-164` | `checkIP` | 未指定、组播、链路本地单播/组播一律拒绝 | CONFIRMED |
| `internal/safehttp/safehttp.go:120-122` | `checkURL` | host 可解析为 IP 时立即按同一 check 判定；域名留给拨号层 | CONFIRMED |
| `internal/safehttp/safehttp.go:101-104` | `Check` / `CheckStrict` | `Check` 用 `CheckIP`（尊重开关）；`CheckStrict` 用 `CheckIPStrict`（忽略开关） | CONFIRMED |
| `internal/safehttp/safehttp.go:131-136` | `CheckIP` / `CheckIPStrict` | `CheckIPStrict` 固定 `allowPrivate=false, allowLoopback=false` | CONFIRMED |
| `internal/safehttp/safehttp.go:168-172` | `Dialer` / `StrictDialer` | `Dialer` 用 `CheckIP`；`StrictDialer` 用 `CheckIPStrict` | CONFIRMED |
| `internal/safehttp/safehttp.go:183-193` | `dialerFor.Control` | 对实际 `address` 的 host 再次 `ParseAddr` 并 `check`；无法解析按阻断处理 | CONFIRMED |
| `internal/safehttp/safehttp.go:207-229` | `orderIPs` | 逐个 `Unmap` 后按 `Is4/Is6` 分族；`v4`/`v6` 过滤，`auto` v4 优先拼接 | CONFIRMED |
| `internal/safehttp/safehttp.go:290-292` | `StrictClient` | 拨号与重定向都使用 strict check | CONFIRMED |

## 4. 输入/输出分类矩阵

说明：`AllowPrivate=false` 同时意味着 `AllowLoopback=false`（生产 Probe/Gateway 默认）；下表“结果”为静态代码事实 + 既有测试断言；定向 `go test` 命令细节未留存日志（`UNVERIFIED`）。

| 输入 | 任务书期望 | 实际代码结果 | 判定 |
|---|---|---|---|
| `198.18.0.4`（URL literal，默认 Guard） | 拒绝 | 拒绝（`extra` 命中） | CONFIRMED |
| `198.18.0.4`（`AllowPrivate=true`） | 拒绝 | 拒绝（`extra` 优先于 `IsPrivate`；`p2_2_red_test.go:16`） | CONFIRMED |
| `::ffff:198.18.0.4`（`AllowPrivate=true`） | 拒绝 | `Unmap` 为 `198.18.0.4`，拒绝（`p2_2_red_test.go:32`） | CONFIRMED |
| `198.18.0.0`、`198.19.255.255` | 拒绝（/15 边界内） | 拒绝（`p2_2_red_test.go:98-99`） | CONFIRMED |
| `198.20.0.1` | 允许（公网） | 允许 | CONFIRMED |
| `100.64.0.1`（CGNAT） | 拒绝 | 拒绝（`extra`） | CONFIRMED |
| `169.254.169.254` | 拒绝 | 拒绝（`extra`） | CONFIRMED |
| `10.0.0.1` / `192.168.1.1`（`AllowPrivate=false`） | 拒绝 | 拒绝（`IsPrivate`） | CONFIRMED |
| `10.0.0.1` / `192.168.1.1`（`AllowPrivate=true`） | 允许 | 允许（`p2_2_red_test.go:42-50`） | CONFIRMED |
| `fd12:3456::1`（普通 ULA，`AllowPrivate=true`） | 允许 | 允许（`p2_2_red_test.go:46`） | CONFIRMED |
| `fc00::1`（FakeIP6 范围内，`AllowPrivate=false`） | 拒绝 | 拒绝（`IsPrivate`） | CONFIRMED |
| `fc00::1`（FakeIP6 范围内，`AllowPrivate=true`） | 拒绝（FakeIP6 不得经 AllowPrivate 放行） | 允许（`IsPrivate` + allowPrivate；测试 `p2_2_red_test.go:46` 期望允许） | CONTRADICTION（P1-3） |
| `fc00:3fff::1`（`fc00::/18` 上边界内，`AllowPrivate=true`） | 拒绝 | 允许 | CONTRADICTION（P1-3） |
| `fc00:4000::1`（`/18` 外、普通 ULA，`AllowPrivate=true`） | 允许（普通 ULA） | 允许 | CONFIRMED |
| `2001:db8::1`（文档段） | 拒绝 | 拒绝（`extra`） | CONFIRMED |
| `3fff::1`（文档段） | 拒绝 | 拒绝（`extra`） | CONFIRMED |
| `::1`（`AllowPrivate=true`, `AllowLoopback=false`） | 拒绝 | 拒绝（`p2_2_red_test.go:57-69`） | CONFIRMED |
| `fe80::1`（链路本地） | 拒绝 | 拒绝（`extra` 与 `IsLinkLocalUnicast`） | CONFIRMED |
| `2001:2::1`（基准测试） | 拒绝 | 拒绝（`extra`） | CONFIRMED |

引用 `baseline-test-report.md` 中全量测试的相关通过项；本文件未留存定向 `go test` 命令日志（UNVERIFIED）。现有断言中 `TestAllowPrivateStillAllowsRFC1918AndULA` 的 `fc00::1` 断言与任务书目标相反，见 P1-3。

## 5. AllowPrivate / URL literal / Strict 语义

### 5.1 AllowPrivate

- 定义：`AllowPrivate` 仅放行 RFC1918（`10/8`、`172.16/12`、`192.168/16`）和 IPv6 ULA（`fc00::/7`），见 Options 注释 `internal/safehttp/safehttp.go:20-24` 与实现 `:154-159`。
- `AllowPrivate` 不隐含 `AllowLoopback`：`checkIP` 在 `IsPrivate` 之前独立判断 `IsLoopback`（`:148-153`），`TestLoopbackNeedsItsOwnSwitch`（`p2_2_red_test.go:57-69`）覆盖。
- `AllowPrivate` 不能放行 `extra` 中的 CGNAT/文档段/FakeIP4/链路本地（`:143-147`）；`TestAllowPrivateDoesNotAllowSpecialPurpose`（`p2_2_red_test.go:12-39`）覆盖。
- 生产装配只把 `cfg.Probe.AllowPrivate` 同时传给 Probe 与 Gateway（`main.go:205-209`、`:439`），没有独立 Gateway 私网开关。

### 5.2 URL literal

- `checkURL` 对 host 做 `netip.ParseAddr`，成功即调用同一 check（`safehttp.go:120-122`），不做 DNS 解析。
- `198.18.0.4` 与 `::ffff:198.18.0.4` literal 在默认 Guard 和 `AllowPrivate=true` 下均拒绝（`TestCheckURLRejectsFakeIPLiteral`，`p2_2_red_test.go:72-87`）。
- `fc00::1` literal 在 `AllowPrivate=true` 下被放行，因为 `fc00::/18` 没有独立分类；这是 P1-3 的直接复现路径。

### 5.3 CheckStrict / StrictDialer / StrictClient

| 文件:行号 | 符号 | 语义 | 使用点 |
|---|---|---|---|
| `internal/safehttp/safehttp.go:104` | `CheckStrict` | URL 检查忽略 `AllowPrivate/AllowLoopback` | Pin 重定向逐跳（`internal/gateway/pin.go:256`） |
| `internal/safehttp/safehttp.go:136` | `CheckIPStrict` | 地址检查固定 public-only | `internal/gateway/pin.go:32`、`internal/api/relay_pin.go:28`、`:166` |
| `internal/safehttp/safehttp.go:171` | `StrictDialer` | 拨号 Control 使用 `CheckIPStrict` | 生产代码未直接调用（`grep` 无命中）；Pin 自建 Dialer 使用 `checkPinIP` |
| `internal/safehttp/safehttp.go:290-292` | `StrictClient` | 拨号+重定向都 strict | `internal/gateway/pin.go:87-92` 未钉住中转回落 |
| `internal/safehttp/safehttp.go:294-313` | `clientFor` | 两种 Client 共用实现，仅注入不同 dial/check | Gateway/Probe/Discover/Pin |

判定：CONFIRMED。Strict 系列不复用 `g.o.AllowPrivate`，因此即使生产 Gateway Guard 开了内网，Pin 的 public-only 裁定仍成立。

## 6. Probe / Pin / Discover 的隔离

| 路径 | 使用的 Guard/客户端 | 是否可放宽私网 | 是否使用系统 DNS | 分类判定 | 判定 |
|---|---|---|---|---|---|
| Gateway 普通请求 | `main.go:439` 构造的 Guard.Client() | 是，跟随 `probe.allow_private` | 是（auto 交 net.Dialer） | 与 Probe 共用 `checkIP` | CONFIRMED |
| Probe HTTP/GitHub/Docker | `probe.currentGuard().Client()`（`probe.go:120-124`） | 是，`Configure` 注入 | 是 | 同上 | CONFIRMED |
| Probe TLS `tlsInfo` | `currentGuard().Dialer()` | 是 | 是，且可能两次 | 同上，但族过滤绕过 | CONTRADICTION（P1-5） |
| Probe EndpointMode | 裸 `http.Client`（`registryhost.go:234`） | **完全绕过** | 是 | 不使用分类器 | CONTRADICTION（P1-1） |
| Pin 未钉住回落 | `safehttp.Default().StrictClient()` | 否，强制 public-only | 是 | `CheckIPStrict` | CONFIRMED |
| Pin 已钉住 | 自建 Dialer + `checkPinIP`（`pin.go:28-34`、`:145-153`、`:179-189`） | 否 | 否（只拨存储 literal） | `CheckIPStrict` | CONFIRMED |
| Relay Pin 解析 | `safehttp.Default().CheckIPStrict`（`relay_pin.go:166`） | 否 | 是 | `CheckIPStrict` | CONFIRMED |
| Discover feed | `safehttp.Default().Client()`（`discover.go:19`） | 否 | 是 | `Check` | CONFIRMED |
| Discover 候选准入 | `safehttp.Default().Check(u)`（`filter.go:107`） | 否 | 否（只查 literal） | `Check` | CONFIRMED |

要点：Probe 与 Gateway 的“隔离”只体现在 Guard 实例不同、超时/重定向上限不同（Probe 8、Gateway 6）；分类器是同一份 `checkIP`，允许私网的开关也是同一个 `cfg.Probe.AllowPrivate`，不存在 Probe 独立的 ULA 策略。

## 7. 发现清单（本文件相关）

### P0

- 无。

### P1

- **P1-1 ENDPOINT_PROBE_NO_GUARD**：`EndpointMode` 走裸客户端，绕过全部分类与 `allow_private`（`internal/probe/registryhost.go:207-235`、`internal/runner/hostprobe.go:563`）；与 `config.example.yaml:248-249` 的公网承诺冲突。见 `resolver-callgraph.md` P1-1。
- **P1-2 NO_UNIFIED_CLASSIFIER_FAKEIP6**：无统一分类器/类别输出；`extra` 缺 `fc00::/18`，FakeIP6 被 `IsPrivate()` 吞并（`safehttp.go:61-87`、`:154-159`；任务书 `:1265-1269`、`:1276`）。后果：无法在分类层区分 FakeIP6 与普通 ULA，未来 FakeIP 授权无法安全落地。
- **P1-3 ALLOWPRIVATE_ALLOWS_FAKEIP6**：`AllowPrivate=true` 时 `fc00::/18` 的地址（含 URL literal `[fc00::1]`）被放行，违反任务书 `:1272-1273`；测试 `internal/safehttp/p2_2_red_test.go:42-50` 把 `fc00::1` 固化为“应放行”，与目标语义相反。FakeIP4 不受影响。
- **P1-6 ENDPOINT_POST_NO_ADMISSION**：Endpoint POST 直接 `Store.AddEndpoint`（`internal/api/endpoints.go:63`），后者只做 `NormalizeEndpoint`（`internal/store/endpoints.go:164-166`、`:55-102`），不调用 `probe.CheckURL`，没有 FakeIP literal/私网准入；与 AddSource 初始端点会调用 `probe.CheckURL`（`internal/api/api.go:683-688`）不一致，正是任务书 §6.5 `:1958` 要求回答的“只做 Normalize 而没有 FakeIP literal 准入”入口。

### P2

- 本文件无独立新增 P2；`network.ip_family` 文档矛盾见 `config-inventory.md` P2-2。

## 8. 未验证项

- `UNVERIFIED`：Go 标准库 `netip.Addr.IsPrivate()` 在目标版本对 `fc00::/18` 的返回值已按 Go 1.27.3 的 `netip` 探针记录，但未对更低版本做回归。
- `UNVERIFIED`：`fc00::/18` 之外、`fc00::/7` 之内的其他 ULA 子段是否存在“应视为 FakeIP”的部署约定；任务书只给出 `fc00::/18`。
- `UNVERIFIED`：`StrictDialer` 是否有测试专用调用；生产 `grep` 无命中，但不能排除生成代码/构建标签路径。
- `UNVERIFIED`：EndpointMode 的 SSRF 可达性取决于 API 鉴权，未审计鉴权中间件。
