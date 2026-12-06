# 3.5.28 G0 Redirect 路径分类取证（A/B/C/O）

| 项目 | 值 |
|---|---|
| 代码基线 | `a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8` |
| 取证 HEAD | `d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`（detached worktree） |
| 任务书 | `docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md` |
| 任务书 Git Blob | `f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb` |
| 审查范围 | `internal/gateway/gateway.go`、`internal/gateway/registryprivate.go`、`internal/v2auth/identity.go`、`internal/v2auth/policy.go`、`internal/safehttp/safehttp.go`、`internal/gateway/pin.go`、`main.go`、`internal/probe/probe.go` 及现有重定向测试 |
| 方法 | 只读静态审查：逐行核对调用链、Context 载体、跳数判断与既有测试断言；未修改生产代码/测试/Schema/配置/CI |
| 限制 | 未执行本轮运行时重定向抓包；未连接真实 CDN；FakeIP 运行时能力尚未实现；B/C 的实际认证行为只做代码路径判定。既有测试只作为覆盖证据，不把“测试存在”写成“本轮已执行通过” |
| 作者 | Hermes G0 subagent |
| 生成日期 | 2026-12-06 |

## 1. 结论表

| 编号 | 结论 | 状态 | 代码证据 |
|---|---|---|---|
| C-01 | Registry 请求的 `CheckRedirect` 只按请求进入时预置的 CDN 布尔值选择规则，不按本跳实际目标 Origin 分类 | **CONTRADICTION**（P0） | `internal/gateway/gateway.go:284-287`、`internal/gateway/gateway.go:688-697`、`internal/gateway/gateway.go:1613-1615` |
| C-02 | `applyRedirectPolicy()` 的实际顺序为：nil/via 检查 → `from` → 按 `cdn` 选 kind → `RedirectPolicy()` → 清头 → 可选 `recheckRedirectPolicy()`；没有目标分类步骤 | **CONFIRMED**（基线事实） | `internal/gateway/gateway.go:688-710` |
| C-03 | 不存在文档定义的 O/A/disabled/retired/B/C/Unknown 逐跳分类器；只存在 Registry/CDN 两类（Token 在独立路径） | **CONTRADICTION**（P1） | `internal/v2auth/identity.go:200-207`、`internal/gateway/gateway.go:693-696` |
| C-04 | A 类没有绑定目标 Endpoint 的 `PolicySnapshot`；复检虽解析出 `np`，但只用它做字段比较，随后丢弃 | **CONTRADICTION**（P1） | `internal/gateway/gateway.go:736-747` |
| C-05 | B 类（`cdn=true`）会清 `Authorization` 和 `Cookie`，且不做策略复检；但没有 no-reauth 状态，`RoundTrip()` 仍可能重新认证 | **CONTRADICTION**（P0/P1，详见 `redirect-auth-audit.md`） | `internal/gateway/gateway.go:701-709`、`internal/gateway/registryprivate.go:181-331` |
| C-06 | C 类没有独立语义；非 Blob 的外部 Host 走 Registry 规则（清 `Authorization`、保留 `Cookie`、强制 `recheckRedirectPolicy()`），Blob 的外部 Host 走 CDN 规则 | **CONTRADICTION**（P1） | `internal/gateway/gateway.go:693-709`、`internal/v2auth/identity.go:259-285` |
| C-07 | O 类没有初始官方快照，也没有“恢复到初始官方策略”的代码；官方跳转只是沿用原 Context 策略或解析后被丢弃 | **CONTRADICTION**（P1） | `internal/gateway/gateway.go:717-748`；全仓库无 `initialOfficialSnapshot` |
| C-08 | 重定向到非源 Host 时，Bearer/Token 路径仍会读取源 `PolicySnapshot`，可为目标 Host 的 Challenge 取 Token 并发送到目标 Host；Official Basic 因 Host 绑定被拒绝 | **CONTRADICTION**（P0） | `internal/gateway/registryprivate.go:186-257`、`:334-338`、`:377-388` |
| C-09 | `CheckRedirect` 没有用 `*r = *r.WithContext(...)` 写入逐跳状态；全仓库无 `RedirectHopState`/`WithHopState` | **CONTRADICTION**（P1） | `internal/gateway/gateway.go:284-292`、`:688-710`；符号检索无结果 |
| C-10 | `RoundTrip()` 在读取 `PolicyFromContext()` 之前不校验任何不可伪造状态；它先读策略，再发匿名请求 | **CONTRADICTION**（P1） | `internal/gateway/registryprivate.go:181-194` |
| C-11 | `logicalHostFor()` 的 fallback 合法且优先使用 `fbHost`；`openUpstreamAs()` 确有 `policyHost`/`identityHost` 两个参数，但 `identityHost` 只用于 Claim，不进入认证身份 | **CONFIRMED**（fallback）/ **CONTRADICTION**（身份分轴未落地） | `internal/gateway/gateway.go:630-655`、`:1609-1620`、`:1663` |
| C-12 | 不存在 `RegistryRequestIdentity`、`Valid()`、`OfficialOrigin`；只有 `v2auth.Identity`，且官方/候选由不同构造函数创建 | **UNVERIFIED / 缺失** | `internal/v2auth/identity.go:36-74`；全仓库无 `RegistryRequestIdentity` |
| C-13 | 不存在 Initial 与 Redirect 的阶段区分；`RoundTrip()` 无法判断当前是首跳还是重定向 | **CONTRADICTION** | `internal/gateway/registryprivate.go:181-190` |
| C-14 | allowlist 没有按初始 `LogicalHost` 选择；运行时不存在 Redirect trust allowlist | **UNVERIFIED / 缺失** | `internal/registryhost/registryhost.go:16-20`、`:137-166`；见 `redirect-trust-allowlist.md` |

## 2. 三类路径的实际分类

### 2.1 入口与预置标志

`openUpstreamAs()` 在建立认证 Context 之前，对所有 `isBlobPlan(plan)` 请求写入 CDN 标志：

- `internal/gateway/gateway.go:1613-1615`：`if isBlobPlan(plan) { ctx = withCDNRedirect(ctx) }`
- `internal/gateway/gateway.go:677-681`：`isBlobPlan()` 只看 `plan.Registry && plan.ResourceKind == adapter.ResourceBlob`
- `internal/gateway/gateway.go:666-675`：`cdnRedirectKey` 是普通 `context.WithValue`，没有签名、没有目标绑定

因此“是否 CDN”由资源类型在首跳预判，并随原始请求 Context 一直带到后续重定向。`CheckRedirect` 在 `internal/gateway/gateway.go:284-287` 直接读取该布尔值：

```go
if v2auth.IsRegistryRequest(r.Context()) {
    return applyRedirectPolicy(r, via, isCDNRedirect(r.Context()), policies)
}
```

结论：重定向到同一 Node 的另一个 Endpoint、真实 CDN、任意外部 HTTPS Host，只要首跳是 Blob，全部走同一条 CDN 分支。**C-01 成立（P0）**。

### 2.2 `applyRedirectPolicy()` 的分类顺序

`internal/gateway/gateway.go:688-710` 的实际顺序：

1. `:689-691` 校验 `r`/`via`；
2. `:692` 取 `from := via[len(via)-1].URL`；
3. `:693-696` 默认 `kind=RedirectRegistry`，`cdn=true` 时改为 `RedirectCDN`；
4. `:697` 调 `v2auth.RedirectPolicy(kind, r.Method, from, r.URL, len(via))`；
5. `:701-703` `d.StripAuth` 时删 `Authorization`；
6. `:704-706` 仅 `cdn` 时删 `Cookie`；
7. `:707-709` `d.RecheckPolicy` 时调 `recheckRedirectPolicy()`。

`RedirectPolicy()` 内部顺序（`internal/v2auth/identity.go:225-285`）：hop 上限（`:229-242`）→ userinfo 拒绝（`:243-245`）→ from/to 解析（`:246-253`）→ HTTPS 降级拒绝（`:254-257`）→ 按 kind 分支（Token `:260-273`、CDN `:274-281`、Registry `:282-285`）。

结论：顺序里没有 `to` 的 Origin 分类、没有 Endpoint 生命周期查询、没有 allowlist 查询。**C-02/C-03 成立**。

### 2.3 A 类：当前 Node 的有效 Endpoint

基线没有 A 类标签。一个指向同 Node 另一 Endpoint 的 302：

- Blob 请求：`cdn=true`，直接按 CDN 处理，不调用 `recheckRedirectPolicy()`（`internal/gateway/gateway.go:704-709`）。
- 非 Blob 请求：`cdn=false`，按 Registry 处理；`recheckRedirectPolicy()` 调 `resolver.Resolve(ctx, p.SourceID, toEP.Host())`（`:736`），只比较 `SourceID/CredGen/CredGenKnown`（`:740-742`）和同 Host 时的 `Official/LogicalHost`（`:743-747`），**没有** `ResolveTarget()`，**没有**把 `np` 写回 Context。

`np` 是局部变量，函数返回 `error` 后即丢弃。下一跳 `RoundTrip()` 仍读取原始 `PolicyFromContext()`（`internal/gateway/registryprivate.go:186`）。因此：

- A 类没有绑定目标 Endpoint 的 `PolicySnapshot`；
- A→A 也会沿用旧源策略；
- 目标 Endpoint 的 `EndpointID/EndpointGen/PolicyGen/AllowPlainHTTP/SourceOrigin` 没有进入下一跳。

**C-04 成立（P1）**。任务书要求见 `docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md:1487`、`:1584-1589`。

### 2.4 B 类：CDN

`cdn=true` 时：

- `RedirectPolicy(RedirectCDN, ...)` 只允许 GET/HEAD、HTTPS，返回 `StripAuth=true, RecheckPolicy=false`（`internal/v2auth/identity.go:274-281`）。
- `applyRedirectPolicy()` 删 `Authorization`（`internal/gateway/gateway.go:701-703`）和 `Cookie`（`:704-706`），保留签名 Query（未触碰 `r.URL.RawQuery`）。
- 不调用 `recheckRedirectPolicy()`（`d.RecheckPolicy=false`）。

但删头不等于 no-reauth：`registryAuthTransport.RoundTrip()` 仍会在目标 Host 上先发匿名请求，收到 401/403 后解析 Challenge、取 Token、重发（`internal/gateway/registryprivate.go:191-331`）。详见 `redirect-auth-audit.md`。**C-05 成立（P0/P1）**。

### 2.5 C 类：显式外部重定向

基线没有 `RedirectExternal` 常量，`RedirectKind` 只有 Registry/Token/CDN（`internal/v2auth/identity.go:200-207`）。实际行为按首跳资源类型分叉：

| 首跳类型 | 外部 Host 实际路径 | 清 `Authorization` | 清 `Cookie` | 策略复检 |
|---|---|---|---|---|
| Blob | CDN | 是（`gateway.go:701-703`） | 是（`:704-706`） | 否（`:707-709`） |
| Manifest/其他 Registry | Registry | 跨 Origin 是（`identity.go:282-285`） | **否** | 是（`gateway.go:707-708` → `:717-749`） |

因此 C 类不是“独立无认证外部重定向”：非 Blob 的外部 Host 仍被要求解析目标策略；解析不到就 fail closed，解析得到就沿用源认证身份进入 `RoundTrip()`。**C-06 成立（P1）**。

### 2.6 O 类：官方 Origin

基线没有 `initialOfficialSnapshot`，`withRegistryPolicy()` 只写当前解析出的 `PolicySnapshot`（`internal/gateway/gateway.go:771-794`、`:822`），没有保存“首次进入 Registry 数据面的官方快照”。

官方请求发生 302 时：

- 同 Origin：`RedirectPolicy(RedirectRegistry)` 返回 `StripAuth=false, RecheckPolicy=true`（`internal/v2auth/identity.go:282-285`），`recheckRedirectPolicy()` 用 `Resolve(ctx, 0, toEP.Host())` 解析目标官方 Host（`gateway.go:736`），但结果只用于比较，不写回 Context。
- 跨 Origin：清 `Authorization` 后仍用原官方策略进入 `RoundTrip()`；`recheck` 的 `np` 被丢弃。
- 没有“恢复初始官方快照”的代码路径。

**C-07 成立（P1）**。任务书 O 类要求见 `docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md:1486`、`:1576-1582`。

## 3. 非源 Host 是否错误套用源 Token

代码路径（静态确认）：

1. 重定向请求的 Context 来自原始入口请求，`v2auth.PolicyFromContext()` 仍返回源策略（`internal/gateway/registryprivate.go:186`）。
2. `RoundTrip()` 先克隆请求并删除 `Authorization`，发一次匿名请求（`:191-194`）。
3. 目标返回 401/403 且带 Bearer Challenge 时，解析 `ch.Realm`（`:201-221`），用**源策略**执行 `policy.Allows(ru)`（`:222-225`）。
4. 若 `ch.Realm` 命中源策略的 Realms（例如被重定向目标故意返回源 Registry 的 Realm），进入 Token 流程；匿名分支用 `t.tokens.get(..., t.base, key, ch, scope, nil)`（`:240-257`），`key.Host` 是源 `p.LogicalHost`（`:167-179`）。
5. `sendBearer()` 把 Token 写入 `Authorization` 并发往**当前请求的 URL（重定向目标 Host）**（`:334-338`）。

因此：

- Official Basic：`credential()` 先比较 `normalizeHostKey(targetHost) != normalizeHostKey(policy.LogicalHost)`，跨 Host 直接返回 `hasCredential=false`（`internal/gateway/registryprivate.go:382-388`），不会把 Basic 发到非源 Host；既有测试 `TestPrivateAuthNoReauthAfterCrossHostRedirect` 只覆盖了这一条（`internal/gateway/privateauth_test.go:559-601`）。
- Bearer/Token：没有同等 Host 绑定；只要目标 Challenge 的 Realm 命中源策略，就会为源 Realm 取 Token 并发给目标 Host。**这是“非源 Host 套用源 Token”的实际路径**。

**C-08 成立（P0）**。未做运行时复现，结论来自静态路径；没有真实 CDN 样本证明目标会返回该 Challenge，但代码没有阻止该组合。

## 4. 跳数上限

| 路径 | 配置/判断 | 实际允许 | 拒绝点 | 证据 |
|---|---|---|---|---|
| Registry Redirect | `RedirectPolicy` `limit=5`，`hop<1 \|\| hop>5` 拒绝 | 5 次重定向 | 第 6 跳（`len(via)=6`） | `internal/v2auth/identity.go:229-242`；`internal/gateway/gateway.go:697` |
| Token Redirect | `RedirectToken` `limit=3` | 3 次重定向 | 第 4 跳 | `internal/v2auth/identity.go:233-242`；`internal/gateway/registryauth.go:240-250` |
| Gateway SafeHTTP（仅非 Registry） | `MaxRedirects: 6`，`len(via) >= 6` | 5 次重定向 | 第 6 次 | `main.go:439`；`internal/safehttp/safehttp.go:303-311` |
| Probe SafeHTTP | `MaxRedirects: 8`，`len(via) >= 8` | 7 次重定向 | 第 8 次 | `internal/probe/probe.go:79`、`:102`；`internal/safehttp/safehttp.go:306` |
| Pin 独立 Guard | `len(via) >= 5` | 4 次重定向 | 第 5 次 | `internal/gateway/pin.go:239-241` |
| 项目自定义外层 10 跳 | 无 `len(via) > 10` 判断 | 不存在 | 不存在 | 全仓库检索无结果；标准库默认 `len(via) >= 10` 只在 `CheckRedirect==nil` 时生效 |

Registry 请求在 `internal/gateway/gateway.go:284-292` 使用自定义 `CheckRedirect`，不会调用 `baseCheck`；因此 Gateway SafeHTTP 的 6/5 上限不约束 Registry 链。Registry 的实际 5 跳来自 `identity.go`；Token 的 3 跳来自 `fetchToken()` 自己的 client。

**C-11（跳数）**：实际 5/3/5/7/4 与任务书登记一致；**外层 10 跳保护缺失**，见发现 R-08（P2）。

## 5. 发现清单（本文件新增，跨文件引用不重复计数）

### P0

| 编号 | 发现 | 证据 | 影响 |
|---|---|---|---|
| R-01 | 所有 Blob 请求在首跳被预置 CDN 标志，后续任意重定向目标都按 CDN 处理；没有按实际目标 Origin 的 O/A/disabled/retired/B/C/Unknown 分类，也没有 allowlist 门槛 | `internal/gateway/gateway.go:1613-1615`、`:284-287`、`:688-697`；`internal/v2auth/identity.go:274-281` | 同一 Node 的其他 Endpoint 被当成 CDN；任意外部 HTTPS Host 可接收 Blob 重定向并触发后续认证流程；与 R0.26 “不得按资源类型判类”正面冲突 |

### P1

| 编号 | 发现 | 证据 | 影响 |
|---|---|---|---|
| R-03 | 没有 O/A/disabled/retired/B/C/Unknown 分类；A 类不绑定目标 `PolicySnapshot`；`recheckRedirectPolicy()` 用 Node 级 `Resolve()`，解析结果被丢弃；disabled/retired 不参与分类 | `internal/gateway/gateway.go:693-697`、`:736-747`；`internal/v2auth/identity.go:200-207` | 目标 Endpoint 的 Realm/凭据/明文授权不生效；可能沿用旧 Endpoint 策略；disabled/退役目标可被当作有效 Registry 目标 |
| R-07 | 不存在 `RegistryRequestIdentity`、`Valid()`、`OfficialOrigin`；`openUpstreamAs()` 的 `identityHost` 只用于 Claim（`:1663`），不进入 `withRegistryPolicy()`（`:1620`）；认证身份仍由单一 `host` 构造（`:812-817`） | `internal/gateway/gateway.go:1609-1620`、`:1663`、`:812-822`；`internal/v2auth/identity.go:36-74` | allowlist/审计无法绑定“首次进入 Registry 的权威身份”；跨 Registry 副本的 `policyHost` 与 `identityHost` 无法分轴 |
| R-13 | 不存在初始官方快照；O 类无法恢复初始 `PolicySnapshot`；官方跳转只用当前 Context 策略，`recheck` 解析出的目标官方策略不写回 | `internal/gateway/gateway.go:771-794`、`:822`、`:736-747`；全仓库无 `initialOfficialSnapshot` | 官方多跳认证策略可能停留在旧快照；O 类要求无法验收 |

### P2

| 编号 | 发现 | 证据 | 影响 |
|---|---|---|---|
| R-08 | 自定义 `CheckRedirect` 没有显式 `len(via) > 10` 外层保护；Go 默认 10 跳保护只在 `CheckRedirect==nil` 时生效 | `internal/gateway/gateway.go:284-292`；`internal/safehttp/safehttp.go:303-311`；全仓库无 `len(via) > 10` | 当前有效上限 5/3/5/7/4 均低于 10，问题不可达；但任务书要求的独立外层防御不存在 |

## 6. 限制与未决

- 未执行 `go test`；本文件不声明任何重定向用例“本轮通过”。既有测试仅用于说明覆盖/缺口。
- 未构造真实 302 链验证 CDN 目标的 `WWW-Authenticate` 行为；C-08 是静态路径结论。
- 未验证真实 Registry/CDN 的 Host 分布；allowlist 取证见 `redirect-trust-allowlist.md`，该文件不虚构域名。
- 所有结论只对上述代码基线与 HEAD 成立；G2 实施后需按新符号重新取证。

## 编号说明

- 本取证线使用 R-01～R-11、R-13；R-12 未作为独立发现编号使用（已合并入相邻项，不单独计数）。
