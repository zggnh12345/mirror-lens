# D2 独立顾问 A 报告：Redirect Host 规范化与 IDNA 决策

| 项目 | 值 |
|---|---|
| 仓库 | `/opt/data/cache/scratch/3.5.27-impl` |
| 分支 | `feat/3.5.28-g2` |
| HEAD | `e2bb9ed52b491888a836a7c5baba936855c9bdd9` |
| 代码快照 | `f67fbe66153921bf587c5a9b3dc765b854f8af12` |
| 快照差异 | `f67fbe6..e2bb9ed` 仅 4 个 `docs/evidence/3.5.28/g2/*` 文档变更，生产代码无差异 |
| 生成日期 | 2026-12-07 |
| 角色 | D2 独立顾问 A（只读，不裁决） |
| 约束 | 未修改生产代码、`go.mod`、配置或测试；未读取另一顾问报告 |

## 0. 结论摘要（建议，非裁定）

**建议本轮保持 ASCII-only fail-closed（方案 B），不引入 `golang.org/x/net/idna`。** 若所有者要求落实任务书的 IDNA ToASCII 管道，应把方案 A 作为**独立获批批次**实施，并且只允许“U-label 输入 → 单一边界规范化为 A-label”，禁止 U-label 进入 SNI、证书校验、allowlist、存储或 Token/Realm 身份。

理由按权重排序：

1. **G2 授权边界**：当前 `go.mod` 无 `golang.org/x/net`；`REDIRECT-RULING.md:12` 明确“新增依赖超出当前 G2 文件级授权”，`G2-EXECUTION-QUEUE.md:44` 把“新增依赖”列为自动停止项。现在加依赖会越过授权。
2. **功能并不缺失 IDN 通路**：IDN 在 DNS/TLS 线路上的规范形式是 A-label（`xn--...`），现有 ASCII-only 规则已经接受 A-label（`endpoint.go:238-244` 只接受 `a-z0-9-`）。被拒绝的只是 U-label 输入（如 `例子.测试`），属于可用性/输入形态问题，不是 IDN Registry 无法访问。
3. **改动范围远大于“Redirect Host”**：一致地允许 Unicode 必须同时改动 `endpoint.CanonicalHost`、`registryhost.Normalize/checkHost`、`NormalizeTLSServerName`、adapter 路由与 allowlist 匹配，并重写 URL Host 才能让 SNI/证书匹配成功；只改重定向一处会制造“同一 Host 在不同入口有不同身份”的分裂。
4. **安全收益不明确、风险确定**：IDNA 不能消除同形异义（homograph）；错误使用 `idna.ToASCII`（它只是 Punycode 包装，见 §3.4）或忽略其“错误仍返回半成品字符串”的语义，会把当前干净的硬拒绝变成新的 fail-open 面。

该建议与任务书 R0.28 的 IDNA 管道要求存在**显式偏差**：任务书要求“含非 ASCII：IDNA ToASCII 严格转换”（`docs/drafts/3.5.28-r28/3.5.28-版本总任务书-R0.28.md:1551-1552`），方案 B 则要求非 ASCII 一律拒绝。是否接受该偏差必须由所有者裁决，不属于顾问权限。

## 1. 问题界定

D2 的问题不是“要不要支持中文域名”这一句口号，而是四个互相绑定的决策：

1. **依赖决策**：是否允许 `go.mod`/`go.sum` 新增 `golang.org/x/net`（及其传递依赖 `golang.org/x/text`）。
2. **身份决策**：Registry/Redirect 的权威 Host 是否接受 U-label，以及以何种形式（原始 Unicode 还是 A-label）进入比较、缓存键、策略快照和日志。
3. **传输决策**：SNI、DNS、证书 SAN 校验使用什么字符串；U-label 是否允许进入 `http.Transport`/`crypto/tls`。
4. **信任决策**：allowlist（B/C 类）和候选 Endpoint（A 类）的匹配，是否在规范化之后进行，以及规范化是否只有一条管道。

本报告只比较方案与风险，不替所有者裁决。

## 2. 现状取证

### 2.1 依赖现状

`go.mod:5-10` 的直接依赖只有 `go.uber.org/goleak`、`golang.org/x/crypto`、`gopkg.in/yaml.v3`、`modernc.org/sqlite`；`go.mod:12-23` 的间接依赖含 `golang.org/x/sys`，但**没有** `golang.org/x/net` 或 `golang.org/x/text`。`go.sum` 中同样没有这两个模块（已检索，0 命中）。全仓库 Go 代码没有 `idna`/`punycode`/`xn--` 实现（`rg` 0 命中，`internal/probe/registryhost.go` 的 `NAME_INVALID` 只是上游错误文本匹配，不是 IDNA）。

### 2.2 Host 规范化的实际规则

`internal/endpoint/endpoint.go:171-204` 的 `CanonicalHost` 是重定向 Origin 比较的底层：

- 域名先 `strings.ToLower`、去一个尾点（`:219-221`）；
- 总长 ≤253、标签 1–63、首尾不得为 `-`、空标签拒绝（`:225-237`）；
- 逐**字节**只允许 `a-z`、`0-9`、`-`（`:238-244`）。任何 UTF-8 字节 ≥0x80 都落入 `Host 含非法字符`，因此 U-label 被硬拒绝。

`internal/registryhost/registryhost.go` 对 Registry 逻辑 Host 采用同类规则：

- `Normalize` 先小写、去一个尾点（`:37-39`），再做别名映射（`:41-46`）；
- `checkHost` 拒绝 `/\\@?#`、空白、端口、IP、超长/空标签，并逐 rune 只允许 `a-z0-9-`（`:54-82`，字符判定在 `:75-79`）。

因此 Registry 路由侧的 `ghcr.io`、`docker.io` 等身份天然是 ASCII，U-label 在路径 Host 上会被 `hostAllowed`/白名单拒绝（`internal/adapter/registryadapter/registry.go:77-92`、`:121-128`）。

另有两个**较弱**的 Host 规范化点，值得在 D2 中特别警惕：

- `internal/gateway/registryprivate.go:66-68` 的 `normalizeHostKey` 只做 `TrimSpace`、`ToLower`、去尾斜杠；它不做标签/IDNA 校验，却被用于凭据 Host 比较（`:411-415`、`:577`、`:665`）。
- `internal/v2auth/identity.go:72-74` 的 `normalizeIdentityHost` 同样只做 `TrimSpace`/`ToLower`/去尾斜杠，却被 `AuthorizeCredential` 用来比较快照、策略和身份 Host（`:125-129`）。

这两个函数正是任务书要求后续用 `CredentialHostKey()` 取代的对象（R0.28:1491、:2367/S-39）。如果 D2 引入 IDNA 而在这两处各自再做一次转换，就会出现三套规范化语义。

### 2.3 重定向路径

`applyRedirectPolicy` 是 Registry 重定向的唯一裁决入口（`internal/gateway/gateway.go:688-748`）：

- 对 `from`/`to` 都调用 `endpoint.FromURL`（`:706-713`）；
- `FromURL` 内部经 `u.Hostname()` → `New` → `CanonicalHost`（`endpoint.go:133-169`）；
- 任一解析失败即返回 `ErrPolicyMissing`（`:707-712`），属于 fail-closed；
- 官方跨 Origin 走 CDN 语义（`:716-735`），候选源跨 Origin 一律拒绝（`:738-743`）；
- 候选同 Origin 再走 `RedirectPolicy(RedirectRegistry,...)`（`:744`）与 `recheckRedirectPolicy`（`:753-789`）。

`v2auth.RedirectPolicy` 本身只做 hop、userinfo、scheme、HTTPS 降级与 method 校验（`internal/v2auth/identity.go:225-287`），Host 的规范化全部委托给 `endpoint.FromURL`。**结论：当前重定向目标若是 U-label，会在 `endpoint.FromURL` 处被拒绝，不会进入拨号。**

### 2.4 SNI 与 TLS

`internal/gateway/sni.go:24-43` 的自定义 `DialTLSContext`：

- 从拨号地址 `addr` 取 `host`（`:29`）；这是 `http.Transport` 根据请求 URL Host 生成的地址；
- 若 Context 里有 `PolicySnapshot.TLSServerName`，就覆盖 `serverName`（`:34-37`）；
- `tls.Client` 使用 `ServerName: serverName`（`:38`），未设置 `InsecureSkipVerify`。

因此 **SNI 字符串就是 URL Host 或显式 `TLSServerName` 的原样值**，没有任何 IDNA 转换。显式 SNI 的写入侧同样是 ASCII-only：`internal/store/endpoint_batch.go:34-62` 的 `NormalizeTLSServerName` 逐 rune 只允许 `a-z0-9-`（`:55-59`）。

### 2.5 测试现状

- `internal/endpoint/endpoint_test.go:80` 明确把 `https://例子.测试` 列为**应拒绝**，注释为“既有规则不接受非 ASCII”。
- `internal/v2auth/redirect_origin_test.go:17-105` 的冻结矩阵覆盖 HTTP/HTTPS、端口、Token/CDN、非法 scheme，但**没有**任何 Unicode/IDNA 用例。
- 全仓库测试仅 `endpoint_test.go:80` 一处涉及非 ASCII Host（`rg` 结果），重定向层没有“U-label 被拒绝且不泄露认证”的断言。

### 2.6 其他入口的不一致（须纳入 D2 视野）

通用 HTTP 前缀代理 `/http/<URL>` 直接 `url.Parse` 后接受非空 Host（`internal/adapter/httpadapter/http.go:91-126`，Host 检查在 `:105-108`），`safehttp.checkURL` 只校验 scheme/userinfo，并在 Host 是 IP 字面量时做 IP 分类，**不对域名做 IDNA/字符校验**（`internal/safehttp/safehttp.go:107-125`）。这意味着：

- “ASCII-only fail-closed”目前并不是全产品统一事实；`/http/` 可能把 U-label 原样交给 `http.Transport`（通常会在 DNS/SNI/证书环节失败，但失败点与错误语义不同于 Registry 路径）。
- 若 D2 只改 Redirect，而不定义全局 Unicode 策略，产品会出现“Registry 拒绝、Raw 代理可能尝试、重定向接受/拒绝”三套行为。

## 3. 方案 A：引入 `golang.org/x/net/idna`，接受 U-label 输入并规范化为 A-label

### 3.1 方案定义（推荐的 A 形态）

“允许 Unicode Host”应严格限定为：**入口接受 U-label，但在进入任何身份/传输/存储之前，统一用固定 IDNA profile 转成 A-label；后续只认 A-label。** 不允许 U-label 原样进入：

- `endpoint.Endpoint.Host()` / `CanonicalHost`；
- `PolicySnapshot.LogicalHost` / `CredentialTargetHost`；
- `http.Transport` 的 URL Host；
- `tls.Config.ServerName` / `TLSServerName`；
- allowlist 条目与匹配函数；
- Token/Realm 比较与 token cache key；
- 日志中的权威身份字段（日志可另用 `idna.Display` 展示，但不得回写身份）。

若“允许 Unicode Host”被理解为 U-label 端到端保留（SNI 也发 Unicode），则该形态**不应采纳**：它违反 SNI 的 ASCII/punycode 线路约束，也无法与 A-label 证书 SAN 匹配（详见 §7）。

### 3.2 依赖边界

按 2026-12-07、`go1.27.3` 的模块代理实验解析（仅用于边界评估，不代表应锁定该版本）：

- 新增 `golang.org/x/net v0.63.0`；
- 传递新增 `golang.org/x/text v0.44.0`；
- `x/net/idna` 直接 import `golang.org/x/text/secure/bidirule`、`golang.org/x/text/unicode/bidi`、`golang.org/x/text/unicode/norm`。

因此这不是“一个包”，而是 **2 个模块、`go.mod` 两个 require 区变化、`go.sum` 一批哈希**。两者均为 BSD-3-Clause，与现有 `golang.org/x/crypto` 同属一个组织，供应链信任门槛相对可控；但仍需：

- 明确版本锁定与升级策略（Unicode 表随版本更新，规范化结果可能变化）；
- 确认 `go mod tidy`/`go mod verify` 与离线构建（`GOPROXY`）流程；
- 评估二进制体积与构建时间增量；
- 记录依赖引入的 DEC/授权（当前没有）。

### 3.3 实现边界（仅靠加依赖不够）

必须新增**唯一**的 `normalizeRedirectHost(raw string) (string, error)`（名称可调整），并按任务书 `R0.28:1551-1567` 的顺序执行：

1. 拒绝 userinfo（在 `url.URL` 层，先于 Host 处理）；
2. 要求 `https`；
3. 基于**原始 URL** 校验有效端口仅 443（不得先丢弃端口再匹配）；
4. 取 `Hostname()`，去掉**恰好一个**尾点，拒绝空 Host；
5. 仅 ASCII：小写；含非 ASCII：固定 profile 的 IDNA ToASCII；
6. IDNA 失败、空标签、非法连字符、超长标签一律拒绝；
7. 拒绝 IP literal；
8. 用规范化后的 A-label 执行 exact / 显式 `*.` 匹配（按 DNS 标签边界）。

调用点至少包括：

- `endpoint.CanonicalHost`（`endpoint.go:171-204`）：接受 U-label 时先 ToASCII，再做长度/标签校验；
- `registryhost.Normalize/checkHost`（`registryhost.go:37-82`）：Registry 逻辑 Host 与目标 Host 的边界要明确分离（任务书明确禁止复用宽规则，见 `R0.28:1559-1561`）；
- `NormalizeTLSServerName`（`endpoint_batch.go:34-62`）：若要允许用户配置 Unicode SNI，需同样 ToASCII 后再存；
- `registryadapter.parseRepo/PlanParsed`（`registry.go:96-128`、`:300-343`）：路径 Host 的身份必须与规范化后的 A-label 一致；
- `applyRedirectPolicy`/`recheckRedirectPolicy`（`gateway.go:694-789`）：分类与复检都用 A-label；
- `PolicySnapshot.Allows`（`policy.go:101-148`）：Realm 的 CanonicalHost 比较同样只能看到 A-label；
- allowlist 匹配：只接收规范化 Host 与 pattern，调用方不得自行 `TrimSuffix`/`ToLower`/`SplitHostPort`（`R0.28:1561-1563`）；
- **URL 重写**：在真正 `Do` 之前把 `r.URL.Host` 改为 A-label，或显式设置正确的 A-label `TLSServerName`，否则 SNI/证书仍会拿到 U-label。

### 3.4 关键实现陷阱（实验取证）

在 `go1.27.3` + `golang.org/x/net v0.63.0` 下实测：

1. **`idna.ToASCII` 不是严格 IDNA。** 包文档明确写 `ToASCII is a wrapper for Punycode.ToASCII`。实测 `idna.ToASCII("exa mple.com")` 返回 `"exa mple.com", nil`；`idna.ToASCII("a_b.example")` 返回原串且无错；不会小写。直接用它会把空格、下划线等非法字符放进来。
2. **必须用命名 profile 并固定选项。** `idna.Lookup.ToASCII` 会做小写与 UTS#46 映射，但包注释说明 `Lookup` profile 的配置“may change over time”。建议显式 `idna.New(idna.MapForLookup(), idna.Transitional(false), idna.VerifyDNSLength(true), idna.StrictDomainName(true), idna.CheckHyphens(true), idna.ValidateLabels(true), idna.BidiRule())`，把行为钉死。
3. **`Lookup` 默认不校验 DNS 长度。** 实测 64 字符标签在 `idna.Lookup.ToASCII` 下无错；必须加 `VerifyDNSLength(true)` 或自行复核长度。
4. **错误时仍返回“半成品字符串”。** 包注释明确“will return a sanitized domain name in case of errors”。实测 `idna.Lookup.ToASCII("xn--invalid-")` 返回 `"invalid"` 且带 error。实现必须**先判 err 并丢弃返回值**，绝不能“用了返回值再看 err”。
5. **尾点不会被自动去掉。** 实测 `"example.com."` 原样返回；严格 profile 会报 `invalid label`。必须在 ToASCII 前按任务书去掉恰好一个尾点，并单独拒绝 `..`/多尾点。
6. **全角/表意句点会被映射。** 实测 `ｅｘａｍｐｌｅ.com` → `example.com`，`例子。测试` → `xn--fsqu00a.xn--0zwm56d`。这是 IDNA 的预期行为，但会改变“看起来不同”的输入身份，必须在日志/审计与 UI 展示上单独设计。
7. **`Transitional` 会改变等价类。** `faß.de` 在非过渡模式下是 `xn--fa-hia.de`，过渡模式会映射为 `fass.de`。必须显式选择并写入测试，否则后续依赖升级可能悄悄改变 allowlist 命中。

### 3.5 优点与代价

**优点**

- 与任务书 R0.28 的 IDNA ToASCII 要求一致（`:1551-1552`、`:2362` S-34）；
- 用户可直接输入中文/IDN，规范化后仍以 A-label 进入信任边界；
- 若实现正确，allowlist/Endpoint 比较只有一套 A-label 语义，长期可维护性优于“多处各自判断非 ASCII”。

**代价**

- 越过当前 G2 授权，触发自动停止；
- 需要同时改动 7+ 个调用点，且必须完成 SNI/证书/URL 重写，否则是“半可用 + 新失败模式”；
- 需要更新既有拒绝测试 `endpoint_test.go:80`，属于行为边界变化，必须按 `docs/3.5.24-unattended-delivery-task.md:211` 提供“不改变既有允许/拒绝边界”的回归证明或明确批准偏差；
- 需要新增 IDNA/profile 版本锁定、Unicode 更新策略与 fuzz/回归测试；
- 引入同形异义展示风险与更复杂的日志审计。

## 4. 方案 B：保持 ASCII-only fail-closed（维持现状）

### 4.1 行为定义

- 只接受 ASCII 域名标签：`a-z`、`0-9`、`-`，大小写归一为小写，去一个尾点；
- **A-label（`xn--...`）继续接受**，因为它是 ASCII；
- **U-label（任何非 ASCII）一律拒绝**，错误在 `endpoint.CanonicalHost`/`registryhost.checkHost` 处稳定产生；
- 不做任何 Unicode 映射、宽度折叠、NFC/NFD 归一；
- 重定向目标若是 U-label，`applyRedirectPolicy` 在 `endpoint.FromURL` 处返回 `ErrPolicyMissing`，不拨号、不发送 `Authorization`/`Cookie`。

### 4.2 优点与代价

**优点**

- 零依赖、零 `go.mod`/`go.sum` 变更，不触发 G2 自动停止；
- 与 `REDIRECT-RULING.md:12` 当前“暂不允许 Unicode Host，保持 fail-closed”一致；
- SNI/证书天然正确：Host 已是 A-label，`tls.Config.ServerName` 与证书 SAN 都是 ASCII，exact match 无歧义；
- 不改变既有允许/拒绝边界，不需要改 `endpoint_test.go:80`；
- 无同形异义、宽度折叠、NFC/NFD、`Transitional` 等新语义；
- 回滚成本为零（本批不改代码）。

**代价**

- 不满足任务书 R0.28 的“含非 ASCII：IDNA ToASCII”子要求，R-09/C-07 的“IDNA 规范化后比较”仍为未实现/偏差状态，不能标记关闭；
- 用户不能直接输入 U-label；必须由客户端/上游先给 A-label（DNS 线路本来也要求 A-label，所以功能影响主要是输入友好性）；
- 日志/错误信息中若出现 U-label，仍需展示策略（当前直接拒绝，风险低）。

## 5. 方案 C（不推荐）：仓库内自实现 Punycode/IDNA

不建议。RFC 3492 Punycode、UTS#46 映射、Bidi 规则、ContextJ、NFC 归一与 Unicode 表维护都容易出错；自实现会引入比 `x/net/idna` 更大的正确性与供应链审计负担，且无法复用成熟测试向量。若因授权不能加依赖，方案 B 比方案 C 更安全。

## 6. 方案对比

| 维度 | A：x/net/idna，U-label→A-label | B：ASCII-only fail-closed |
|---|---|---|
| 依赖 | 新增 `x/net` + `x/text` 两个模块 | 无 |
| G2 授权 | 越界，需新 DEC/批准 | 与当前裁定一致 |
| 任务书一致性 | 符合 R0.28 IDNA ToASCII | 显式偏差，需所有者接受 |
| 已接受 Host 形态 | ASCII + U-label（规范化为 A-label） | ASCII（含 A-label） |
| SNI/证书 | 必须先把 URL Host/ServerName 改为 A-label，否则握手/校验失败 | 天然正确 |
| 重定向分类 | 规范化后 exact/suffix，单一管道 | 现有 `endpoint.FromURL` 硬拒绝 U-label |
| 同形异义 | IDNA 不消除；需展示/审计策略 | 非 ASCII 直接拒绝，风险最低 |
| 实现面 | endpoint、registryhost、SNI、adapter、allowlist、policy、URL 重写 | 0 代码改动（可加防御测试） |
| 测试 | 需改既有拒绝测试 + 新增大量 IDNA/SNI/allowlist 用例 | 保留既有测试，新增拒绝路径断言 |
| 回滚 | 代码回退；已存 A-label 仍被 B 接受，数据可回滚 | 无操作 |
| 主要风险 | 半实现导致分裂身份/握手失败；`idna.ToASCII` 误用 fail-open | 不满足 IDNA 子要求；输入不便 |

## 7. SNI / 证书匹配专章

### 7.1 现状（方案 B）

- `sni.go:29-38` 的 `serverName` 来自拨号地址 Host 或显式 `TLSServerName`；
- `TLSServerName` 写入侧 `NormalizeTLSServerName` 只允许 ASCII（`endpoint_batch.go:55-59`）；
- Registry 逻辑 Host 与 Endpoint Host 也都被 ASCII 规则约束（`registryhost.go:75-79`、`endpoint.go:238-244`）；
- 因此 SNI、DNS 查询名、证书 SAN 三者都是 A-label/ASCII，`crypto/x509` 的 DNS 名校验可直接按 SAN 做大小写不敏感匹配。

### 7.2 方案 A 的必要条件

TLS 线路与证书体系不认 U-label：

- TLS SNI（RFC 6066）要求 ASCII/punycode；Go `crypto/tls` 不会替调用方做 IDNA；
- 证书 SAN 的 `dNSName` 是 A-label；Go `crypto/x509` 的 `VerifyHostname` 不做 IDNA 转换；
- 因此若 `ServerName` 仍是 U-label，而证书是 A-label，校验必然失败；若为了“让它通过”而设置 `InsecureSkipVerify`，则是明确的安全回退，必须禁止。

**结论**：方案 A 必须在 `http.Client.Do` 之前把 `r.URL.Host` 重写为 A-label（或保证 Transport 使用 A-label `ServerName`），且不能让 U-label 进入 `net.Dialer` 的解析名。仅改 `endpoint.CanonicalHost` 的比较逻辑而不改 URL，属于**不可接受的部分实现**。

### 7.3 证书链与根信任

仓库检索未发现生产代码设置 `InsecureSkipVerify`；仅测试用 `RootCAs` 注入测试 CA（如 `internal/gateway/redirect_policy_test.go:194-216`）。方案 A 不应改变这一事实；测试必须继续验证真实证书链，而不是关闭校验。

## 8. 安全风险清单

| 编号 | 风险 | 严重度 | 说明与缓解 |
|---|---|---|---|
| R1 | 越过 G2 依赖授权、触发自动停止 | 高 | `REDIRECT-RULING.md:12`、`G2-EXECUTION-QUEUE.md:44`；A 必须先获 DEC |
| R2 | 规范化分裂：endpoint / registryhost / normalizeHostKey / normalizeIdentityHost / allowlist 各自一套 | 高 | 现有已有 5 处 Host 处理（`endpoint.go:171`、`registryhost.go:37`、`registryprivate.go:66`、`identity.go:72`、`endpoint_batch.go:36`）；A 必须收敛为单一函数并禁止旁路 |
| R3 | SNI/证书不匹配：只改比较、不改 URL/ServerName | 高 | `sni.go:29-38`；U-label 不能进 `tls.Config.ServerName`；禁止 `InsecureSkipVerify` |
| R4 | `idna.ToASCII` 误用导致 fail-open（空格/下划线/超长标签被放行） | 高 | 实测 `ToASCII` 只是 Punycode 包装；必须用固定 profile + `VerifyDNSLength` + 检查 err 并丢弃返回值 |
| R5 | 错误返回半成品字符串被继续使用 | 高 | `idna` 包注释明确 sanitized-on-error；实现先判 err，再使用返回值 |
| R6 | profile 漂移：`idna.Lookup` 配置可能随版本变化；`Transitional` 改变等价类 | 中 | 显式 `idna.New(...)` 固定选项，锁定依赖版本，测试 `faß.de` 等边界 |
| R7 | 同形异义/同形字攻击与日志误导 | 中 | IDNA 不消除 homograph；allowlist 只存 A-label，UI/日志展示策略需单独设计 |
| R8 | 多入口不一致：`/http/` 仍可能把 U-label 交给 Transport | 中 | `httpadapter/http.go:105-108`、`safehttp.go:107-125`；需明确全局策略，不能只改 Redirect |
| R9 | 既有测试边界被改写却无批准 | 中 | `endpoint_test.go:80` 明确拒绝非 ASCII；`docs/3.5.24-unattended-delivery-task.md:211` 要求回归证明 |
| R10 | Token/Realm 身份分裂：Unicode Host 进入 `p.LogicalHost` 但 Realm 用 A-label | 中 | `policy.go:101-148` 通过 `endpoint.FromURL` 比较；必须统一 A-label 后再进 token cache key（`registryauth.go:29-39`） |

## 9. 测试要求

### 9.1 若选方案 B（本批可做，不改生产逻辑）

必须新增（仅测试，需另获测试文件授权；本报告不修改）：

1. **重定向层 U-label 拒绝**：官方/候选/CDN 三类，构造 `Location: https://例子.测试/...`，断言 `CheckRedirect` 返回 `ErrPolicyMissing`，且未发出第二跳请求、未携带 `Authorization`/`Cookie`。
2. **A-label 正例**：`https://xn--fsqu00a.xn--0zwm56d/...` 能通过 `endpoint.Parse` 与 `RedirectPolicy`（证明 IDN Registry 仍可通过 A-label 访问）。
3. **规范化一致性**：对同一输入，`endpoint.CanonicalHost`、`registryhost.Normalize`、`normalizeRedirectHost`（若存在）结论一致；大小写、尾点、空标签、64 字符标签、`..`、`-bad`、`bad-`、`_`、空格全部拒绝。
4. **允许/拒绝边界回归**：保留 `endpoint_test.go:80`，新增断言说明这是有意 fail-closed，不是遗漏。
5. **无认证泄露**：U-label 被拒绝时，确保 `Plan.Header` 中的敏感头未进入任何上游请求（可复用现有 `redirect_policy_test` 的请求记录器模式）。

### 9.2 若选方案 A（需独立批次）

除上述 B 的拒绝/一致性用例外，还必须：

1. **IDNA 单元测试**：U-label→A-label、NFC/NFD、全角、表意句点、`faß.de`（Transitional 固定）、大写 A-label、A-label 幂等、尾点、`..`、64 字符标签、>253、`_`/空格/非法连字符、Bidi/joiner。
2. **错误语义**：`ToASCII` 返回 error 时**不得**使用返回串；构造返回半成品字符串的用例（如 `xn--invalid-`）。
3. **SNI/证书集成**：`httptest` TLS 证书 SAN 为 A-label；请求 U-label Host；断言拨号前 Host 已重写为 A-label，`tls.ConnectionState.ServerName`（或服务端看到的 SNI）为 A-label，证书校验成功；再断言 U-label SAN 不被接受。
4. **allowlist 边界**：exact、显式 `*.`、根域不匹配、`badexample.com` 不匹配 `*.example.com`、非 443 端口、IP literal、空/缺失 allowlist fail closed、A-label/U-label 等价。
5. **重定向全链路**：官方跨 Origin→CDN；候选同 Origin→A；候选跨 Origin 拒绝；disabled/retired（若已实现）不被 U-label 绕过；每跳重新规范化，不能继承旧 Host。
6. **回归**：更新 `endpoint_test.go:80` 前必须有所有者批准；提供“只扩大 U-label 输入、不扩大可拨号目标集合”的证明。
7. **门禁**：`gofmt`、`go build`、`go vet`、普通测试、`-race`、集成/隔离网络测试；不得复用旧基线 PASS。

## 10. 回滚设计

### 10.1 方案 B

- 无代码/依赖变更，回滚为零操作。
- 若未来从 B 切 A，再按 A 的回滚方案设计。

### 10.2 方案 A

- **代码回滚**：revert `go.mod`/`go.sum` 与规范化改动即可；
- **数据兼容**：如果 A 只把 U-label 规范化为 A-label 后存储（推荐），回滚到 B 后这些 A-label 仍满足 ASCII 规则，**无需数据迁移**；
- **禁止**在存储/缓存键/策略快照中保留原始 U-label；否则回滚后旧数据会变成不可解析身份；
- **建议特性开关**：`redirect.idna`（默认 off）或等价编译期开关，关闭时完全走 B 的 ASCII-only 分支；开关只影响“是否接受 U-label 输入”，不影响已存在的 A-label 数据；
- **审计回滚**：保留规范化前后的映射日志（脱敏、限长），便于回滚后定位曾接受过的 U-label；
- **不可回滚点**：一旦 allowlist/Endpoint 数据以 U-label 形式落库，回滚将失败；因此必须在写入前强制 A-label。

## 11. G2 授权边界与任务书冲突

| 依据 | 内容 | 对 D2 的含义 |
|---|---|---|
| `docs/evidence/3.5.28/g2/decisions/REDIRECT-RULING.md:12` | “B 线确认 `go.mod` 无 `golang.org/x/net`；新增依赖超出当前 G2 文件级授权。暂不允许 Unicode Host，保持 fail-closed；是否加依赖待裁决。” | A 现在不可实施；B 是当前冻结行为 |
| `docs/evidence/3.5.28/g2/G2-EXECUTION-QUEUE.md:25-32` | U3 是 D1–D4 只读裁决包，所有者未裁决前 U4 不启动 | D2 只能出方案/证据，不能落代码 |
| `docs/evidence/3.5.28/g2/G2-EXECUTION-QUEUE.md:44` | “新增 Schema/依赖”属于自动停止项 | 加 `x/net` 触发停止 |
| `docs/3.5.24-unattended-delivery-task.md:211` | IDNA 沿用既有域名规范化规则；调整必须回归证明不改变既有允许/拒绝边界 | A 要改 `endpoint_test.go:80`，必须证明/批准 |
| `docs/drafts/3.5.28-r28/3.5.28-版本总任务书-R0.28.md:1551-1552` | “仅 ASCII：转小写；含非 ASCII：IDNA ToASCII 严格转换；IDNA 失败、空标签、非法连字符、超长标签一律拒绝” | B 是该要求的**保守偏差**（直接拒绝而非转换），需所有者确认 |
| `docs/drafts/3.5.28-r28/3.5.28-版本总任务书-R0.28.md:2362`（S-34） | allowlist 唯一管道要求“小写/严格 IDNA ToASCII” | B 未实现 IDNA 分支，R-09/C-07 保持 OPEN/偏差 |
| `docs/evidence/3.5.28/redirect-trust-allowlist.md:25`、`:102` | 现状无 IDNA/去尾点/exact/suffix 匹配；R-09 P2 | D2 不是单纯依赖问题，allowlist 管道仍缺失 |

**判断**：A 与 B 都需要所有者动作——A 需要“批准新增依赖 + 批准行为边界变化”；B 需要“确认接受任务书 IDNA 子要求的阶段性偏差”。不存在“顾问可直接选一个就实施”的路径。

## 12. 需要所有者裁决的点（顾问不代裁）

1. **依赖授权**：是否批准 `golang.org/x/net` + `golang.org/x/text` 进入 `go.mod`；若批准，版本锁定与升级责任人是谁。
2. **任务书偏差**：若选 B，是否正式接受 R0.28:1551-1552 / S-34 的 IDNA 分支暂不实现，并把 R-09/C-07 标为“已知偏差/延期”，而不是关闭。
3. **身份形态**：若选 A，是否确认“只接受 U-label 输入、统一存 A-label”，并禁止 U-label 进入 SNI/证书/allowlist/日志权威字段。
4. **改动范围**：A 是否只改 Redirect，还是同步改 `registryhost`、`endpoint`、`SNI`、adapter、`/http/`；若只改 Redirect，是否接受多入口不一致。
5. **回滚承诺**：是否要求特性开关、A-label-only 存储、以及回滚演练。
6. **测试授权**：是否批准修改 `endpoint_test.go:80`（行为边界变化）与新增 IDNA/SNI 集成测试。
7. **D1/D3/D4 联动**：D2 的 Host 规范化结果会被 D1 allowlist、D3 候选跨 Origin、D4 逐跳快照共同使用；A 的“单管道”必须在这些批次之前定稿，否则会出现四套实现。

## 13. 代码证据索引

| 文件:行 | 证据 |
|---|---|
| `go.mod:5-10` | 直接依赖无 `golang.org/x/net` |
| `go.mod:12-23` | 间接依赖无 `x/net`/`x/text`；仅 `x/sys` |
| `internal/endpoint/endpoint.go:171-204` | `CanonicalHost` 总入口 |
| `internal/endpoint/endpoint.go:219-244` | 小写/尾点/长度/标签/逐字节 ASCII 限制 |
| `internal/endpoint/endpoint.go:133-169` | `FromURL` 用于重定向 Origin 比较 |
| `internal/endpoint/endpoint_test.go:80` | 明确拒绝 `https://例子.测试` |
| `internal/registryhost/registryhost.go:37-52` | `Normalize` 别名与小写/尾点 |
| `internal/registryhost/registryhost.go:54-82` | `checkHost` 逐 rune ASCII-only |
| `internal/registryhost/registryhost.go:137-166` | `Match`/`Allowed`，仅 ASCII 精确/`*.pkg.dev` |
| `internal/gateway/gateway.go:688-748` | `applyRedirectPolicy` 唯一重定向裁决入口 |
| `internal/gateway/gateway.go:706-713` | `from`/`to` 经 `endpoint.FromURL`，失败即 fail closed |
| `internal/gateway/gateway.go:753-789` | `recheckRedirectPolicy` 逐跳复检 |
| `internal/v2auth/identity.go:225-287` | `RedirectPolicy` 规则；Host 委托 endpoint |
| `internal/v2auth/identity.go:72-74` | `normalizeIdentityHost` 弱规范化 |
| `internal/v2auth/identity.go:125-129` | 凭据门禁用弱规范化比较 Host |
| `internal/v2auth/policy.go:101-148` | `Allows` 经 `endpoint.FromURL` 比较 Realm |
| `internal/v2auth/policy.go:177-186` | `canonicalPolicyHost` 回落为小写字符串 |
| `internal/gateway/sni.go:24-43` | SNI 取拨号 Host 或 `TLSServerName`，无 IDNA |
| `internal/store/endpoint_batch.go:34-62` | `NormalizeTLSServerName` ASCII-only |
| `internal/gateway/registryprivate.go:66-68` | `normalizeHostKey` 仅 lower/trim/去尾斜杠 |
| `internal/gateway/registryprivate.go:411-415` | 凭据 Host 比较使用弱规范化 |
| `internal/safehttp/safehttp.go:107-125` | URL 检查只做 scheme/userinfo，无域名 IDNA |
| `internal/safehttp/safehttp.go:300-311` | 非 Registry 重定向逐跳 `check` |
| `internal/adapter/httpadapter/http.go:91-126` | `/http/` 直接接受 URL Host |
| `internal/adapter/registryadapter/registry.go:96-128` | `parseRepo` 小写 + 白名单 |
| `internal/adapter/registryadapter/registry.go:300-343` | `PlanParsed` 用逻辑 Host 构造上游 |
| `docs/evidence/3.5.28/g2/decisions/REDIRECT-RULING.md:12` | D2 当前裁定：无依赖、暂不许 Unicode、待裁决 |
| `docs/evidence/3.5.28/g2/G2-EXECUTION-QUEUE.md:25-32` | U3 只读裁决包 |
| `docs/evidence/3.5.28/g2/G2-EXECUTION-QUEUE.md:44` | 新增依赖自动停止 |
| `docs/3.5.24-unattended-delivery-task.md:211` | IDNA 沿用既有规则，调整需回归证明 |
| `docs/drafts/3.5.28-r28/3.5.28-版本总任务书-R0.28.md:1551-1567` | allowlist 唯一规范化管道与 IDNA ToASCII |
| `docs/drafts/3.5.28-r28/3.5.28-版本总任务书-R0.28.md:2362` | S-34 测试边界 |
| `docs/drafts/3.5.28-r28/3.5.28-版本总任务书-R0.28.md:2367` | S-39 `CredentialHostKey` 与 IDNA 失败映射 |
| `docs/evidence/3.5.28/redirect-trust-allowlist.md:25` | C-07：无 IDNA/去尾点/exact/suffix |
| `docs/evidence/3.5.28/redirect-trust-allowlist.md:102` | R-09：目标规范化/匹配流水线缺失 |

## 14. 方法与限制

- 只读静态审查 + 两个隔离探针：
  - `go1.27.3` 下 `net/url` 行为（U-label 原样保留、A-label 为 ASCII）；
  - `golang.org/x/net v0.63.0` 的 `idna` profile 行为（仅在 `/opt/data/cache/scratch/redirect-decisions/d2-a/probe`，未写入仓库）。
- 已运行 `go test ./internal/endpoint/ ./internal/v2auth/`（均 `ok`），未修改生产代码/测试。
- 未做真实 Registry/CDN 抓包；未验证真实 IDN Registry 的 CDN Location 形态；未评估 `x/net/idna` 的 CVE 历史与具体版本锁定（需依赖审批时单独做）。
- 未读取 `REDIRECT-B.md` 或任何另一顾问报告；本报告结论仅基于仓库代码、任务书与上述探针。
- 本报告是 D2 的顾问输入，不构成裁定；最终选择由所有者作出。
