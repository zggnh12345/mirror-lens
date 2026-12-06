# Trusted pin 生命周期取证（3.5.28 G0）

- 代码基线：`a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8`
- HEAD：`d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`
- 任务书：`docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md`，Blob `f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb`
- 审查范围：`trusted.pin_host` 的空值、Host 漂移、IP 复用、重新确认、取消信任、历史空 pin；对照任务书 §3.9（`:979-988`）、§3.10（`:1011-1044`）、§6.5（`:1912-1969`）。
- 方法：静态只读检索 + 逐行阅读 store/API/gateway 相关路径；未运行测试、未改配置/数据库。
- 限制：结论为静态代码事实；未执行 DNS、未构造历史空 pin 数据库行，运行期状态机行为未被实测。
- 生成日期：`2026-12-06`
- 作者：Hermes G0 subagent

## 1. 调用点与状态链

| # | 文件:行号 | 函数/入口 | 输入 | 行为 | 判定 |
|---|---|---|---|---|---|
| 1 | `internal/api/trusted_api.go:92-160` | `trustedItem`（`PATCH /api/trusted/{id}`） | `trusted` / `pin_ipv4` / `pin_ipv6` | 手工 pin 走 `UpdateRelayPin`（`:130`）；否则 `SetSourceTrusted`（`:147`），随后 `syncTrusted`（`:156`） | CONFIRMED |
| 2 | `internal/store/trusted.go:113-130` | `SetSourceTrusted` | `id, on` | 读取 `sources.base_url`（`:115`）；`on` 时仅当 `pin_host=''` 写 `RelayHost(base_url)`（`:122-126`）；`off` 时只置 `trusted=0`（`:128`） | **CONTRADICTION**：绑定 Node `base_url`，不绑定 Endpoint；无漂移检测 |
| 3 | `internal/store/trusted.go:30-55` | `ListTrustedRelays` | 无 | 只取 `trusted=1 AND enabled=1`（`:34`）；空 `PinHost` 在内存用 `RelayHost(t.URL)` 回填（`:47-51`） | **CONTRADICTION**：历史空 pin 被静默回填 |
| 4 | `internal/api/trusted_api.go:17-35` | `syncTrusted` | 无 | `ListTrustedRelays` → `ensurePins` → 再列 → `gateway.SetTrusted` | CONFIRMED |
| 5 | `internal/api/relay_pin.go:44-101` | `ensurePins` | 信任列表 | 空/pending/confirmed/stale/expired 直接跳过或保持（`:61-63`）；`unresolved` 窗口到期转 `expired`（`:64-71`）；其余解析 `PinHost` 并写 `pending`（`:77-84`） | CONFIRMED（状态机实现） |
| 6 | `internal/api/relay_pin.go:133-180` | `resolveRelayHost` | `PinHost` | 只保留 `CheckIPStrict` 通过的地址（`:160-176`） | CONFIRMED |
| 7 | `internal/gateway/private.go:234-259` | `doTrusted` | `plan, TrustedRelay` | 拼 relay URL 后 `g.clientFor(t).Do`（`:241-259`） | CONFIRMED |
| 8 | `internal/gateway/pin.go:67-81` | `pinUsable` | `TrustedRelay` | `expired` 拒绝（`:69-70`）；`''`/`unresolved` 返回 `false,nil`（`:71-75`）；无 IP 拒绝（`:77-79`） | **CONTRADICTION（部分）**：`pin_state=''` 未失败关闭，走回落 |
| 9 | `internal/gateway/pin.go:105-117` | `clientFor` | `TrustedRelay` | 未 pin 走 `fallbackClient()`（严格 public-only、系统 DNS）；已 pin 走 `pinnedClient` | CONFIRMED（严格客户端） |
| 10 | `internal/gateway/pin.go:121-259` | `pinnedClient` | `TrustedRelay` | 拨号域名必须等于 `PinHost`（`:134-136`）；每个候选 IP 过 `checkPinIP`（`:150-157`）；重定向最多 5 跳且必须同 Origin（`:238-253`） | CONFIRMED |
| 11 | `internal/store/trusted.go:66-80` | `UpdateRelayPin` | `id, ipv4, ipv6` | 直接写 `pin_state='confirmed'` 并覆盖两族 IP（`:68-74`） | CONFIRMED（手工确认入口） |

## 2. 发现清单

### TP-01（P1，CONTRADICTION）历史空 `pin_host` 被自动回填并钉住当前 `base_url` Host

- 证据：`internal/store/trusted.go:47-51` 当 `PinHost==""` 时用 `RelayHost(t.URL)` 回填，回填源是 `base_url`；随后 `ensurePins` 会对该 Host 解析并写 `pending`（`internal/api/relay_pin.go:77-84`）。
- 对照：任务书 `:1039` 承认基线可能存在 `trusted=1 AND pin_host=''`；`:1035` 要求再次勾选且 Host 与历史 pin 不一致时走重新确认，不得因 `pin_host != ''` 跳过；`:1026` 禁止静默改写 `pin_host` 后继续放行。
- 影响：升级后历史空 pin 行会按当前 `base_url` 自动形成信任锚，旧 Host 的信任被迁移到当前 Host，没有用户确认。
- 方向：空 `pin_host` 视为 `trust_needs_reconfirmation`，不得用 `base_url` 回填后直接钉住。

### TP-02（P1，CONTRADICTION）无 Host 漂移检测与 `trust_needs_reconfirmation`

- 证据：`internal/store/trusted.go:113-126` 只处理 `pin_host` 为空的情况；非空时完全不动，也不与当前 Endpoint/`base_url` 比较。全仓非测试 Go 代码检索不到 `trust_needs_reconfirmation`。
- 对照：任务书 `:1024` 要求每次信任状态检查比较当前镜像来源 Endpoint 的 `RelayHost(origin)` 与持久化 `pin_host`；`:1025-1027` 要求零 Endpoint/零 enabled 或 Host 不一致时标记 `trust_needs_reconfirmation` 并 fail closed，不得按旧 pin 放行。
- 影响：`base_url`/Endpoint 改变后旧 pin 继续生效，静默信任漂移。
- 方向：在信任加载/拨号前比较当前路由来源 Endpoint 的 Origin Host；漂移即拒绝并要求重新确认。

### TP-03（P1，CONTRADICTION）取消信任保留 pin，重新勾选直接复用旧 pin/IP

- 证据：`internal/store/trusted.go:128` 取消时只写 `trusted=0`，不清 `pin_host/pin_ipv4/pin_ipv6`；重新勾选 `:122-126` 因 `pin_host != ''` 不更新，旧 IP 原样复用。
- 对照：任务书 `:1033` 要求 `trusted=0` 立即 fail closed；`:1034` 保留历史字段但“不得被下一次勾选直接复用”；`:1035` 再次勾选 Host 不一致时必须走重新确认。
- 影响：用户取消信任再重新勾选，不会重新确认新 Host，也不会清空旧钉 IP。
- 方向：重新勾选时比较历史 `pin_host` 与当前来源 Host；不一致则进入确认流程并清空旧 IP。

### TP-04（P1，CONTRADICTION）`pin_host` 来源是 `sources.base_url`，不是可路由 Endpoint

- 证据：`internal/store/trusted.go:113-125` 直接 `SELECT base_url FROM sources`；`RelayHost` 只解析该 URL（`:57-64`）；整个过程没有查询 `source_endpoints` 的 preferred/enabled/退役状态。
- 对照：任务书 `:987` 要求 `pin_host` 来自 preferred enabled，否则最小 ID enabled；不可路由时拒绝设置信任；`:1019` 要求 `pin_host = RelayHost(该 Endpoint origin)`；`:1025` 要求零 Endpoint/零 enabled 时 fail closed。
- 影响：多 Endpoint 或零 enabled Node 的 `base_url` 镜像可能过期；信任可以绑定到没有可拨号 Endpoint 的 Node。
- 方向：在 `SetSourceTrusted` 与信任检查中按 Endpoint 选择规则解析来源，失败返回可识别错误。

### TP-05（P2，CONTRADICTION）没有“重新确认清空旧 IP”的流程

- 证据：API 仅支持 `trusted` 与手工 `pin_ipv4/pin_ipv6`（`internal/api/trusted_api.go:102-145`）；`UpdateRelayPin` 由管理员手工覆盖（`internal/store/trusted.go:68-74`）；不存在自动重新确认入口，也就没有清空旧 IP 的代码。
- 对照：任务书 `:1028` 要求用户显式确认新 Host 后更新 `pin_host`，确认时清空旧的 `pin_ipv4/pin_ipv6`，避免把旧 Host 的钉 IP 套到新 Host。
- 影响：若未来补上确认入口而复用现有 `UpdateRelayPin`，旧 IP 是否清空取决于调用方是否显式传空串。
- 方向：重新确认事务内同时更新 `pin_host` 并清空两族 IP。

### TP-06（P2，CONTRADICTION）`pin_state=''` 不失败关闭，回落系统解析

- 证据：`internal/gateway/pin.go:71-75` 对空状态与 `unresolved` 返回 `pinned=false, nil`；`clientFor` 随即使用 `fallbackClient()`（`:105-109`），该客户端虽严格 public-only，但按系统 DNS 当前解析拨号，不使用持久化 pin。
- 对照：任务书 `:1027` 要求 `trust_needs_reconfirmation` 时拨号/探测 fail closed；`:1039` 对历史空 pin 行要求重新确认，而不是继续按系统解析放行。
- 影响：历史/异常空状态会在 `ensurePins` 完成前（或解析失败窗口内）以未钉住方式出网。
- 方向：`trusted=1` 且状态为空时按待确认处理并拒绝拨号；仅明确迁移窗口可例外，且需可观察计数。

## 3. 已确认的有效保护（不计发现）

- `trusted=0` 立即不再进入网关白名单：`internal/store/trusted.go:34` 的 `trusted=1 AND enabled=1` 过滤，`syncTrusted` 重新推送列表（`internal/api/trusted_api.go:17-35`）。
- `expired` 明确拒绝拨号：`internal/gateway/pin.go:69-70`。
- 已 pin 中转的拨号域名绑定与 public-only 校验：`internal/gateway/pin.go:134-157`。
- 已 pin 中转重定向最多 5 跳、必须同 Origin、逐跳过 `safehttp.CheckStrict`：`internal/gateway/pin.go:238-255`。
- 手工确认入口只允许公网地址：`internal/api/relay_pin.go:105-128`。

## 4. 未验证 / 限制

- UNVERIFIED：数据库中是否真实存在 `trusted=1 AND pin_host=''` 的历史行；本次未查库。
- UNVERIFIED：DNS 失败进入 `unresolved` 24h 窗口时的实际出网流量与告警；未运行服务。
- UNVERIFIED：`ensurePins` 与 `syncTrusted` 并发/重启时的状态机竞态；仅静态阅读。

## 5. 计数

- P0：0
- P1：4（TP-01、TP-02、TP-03、TP-04）
- P2：2（TP-05、TP-06）
