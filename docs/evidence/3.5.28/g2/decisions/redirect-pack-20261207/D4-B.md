# D4 独立顾问 B 报告：完整 RedirectHopState 的范围与依赖

- 仓库：`/opt/data/cache/scratch/3.5.27-impl`
- 分支：`feat/3.5.28-g2`
- HEAD：`e2bb9ed52b491888a836a7c5baba936855c9bdd9`
- 代码快照：`f67fbe66153921bf587c5a9b3dc765b854f8af12`
- 差异核验：`git diff --stat f67fbe6..HEAD` 仅 4 个 `docs/evidence/3.5.28/g2/*` 文件，生产代码零差异；本报告结论对两者均成立。
- 方式：只读静态分析；未修改代码、测试、配置或分支；未读取 `REDIRECT-A.md` / `REDIRECT-B.md` 等其他顾问报告。读取了 `REDIRECT-RULING.md`、`REVIEW-G3C-B.md`、任务书与 gateway/redirect/auth 生产代码。
- 定位：本报告是顾问建议，不是所有者裁决。`REDIRECT-RULING.md:7-14` 的 **D4 仍为 BLOCKED**；D1/D2/D3 同样未决。以下不改变任何冻结语义，也不扩大当前文件级授权。

---

## 1. 结论摘要

**建议拆分，但不建议按题述「最小 initialOfficialSnapshot + 逐跳分类」两批原样拆。**

- **完整 RedirectHopState 单批：不建议。** 它同时包含 R-02/R-03/R-07/R-13、SNI/凭据重取、7 处生产 `withRegistryPolicy()`、4 个策略构造器、20 个测试调用点迁移，并直接撞上尚未裁决的 D1（allowlist）、D2（IDNA 依赖）、D3（候选跨 Origin 的 A 类）。单批既超出当前授权，也无法把 D1–D3 的风险隔离。
- **题述两批原样：存在依赖倒置。** 只做「最小 initialOfficialSnapshot」而没有不可变 `RegistryRequestIdentity`，O 类无法精确匹配官方 Origin，B/C allowlist 也没有稳定选择键；只有「逐跳分类」而没有 HopState 载体和 snapshot 写回，分类结果不能驱动下一跳的 SNI/凭据/Token，且会被迫从 `from`/`to` 临时推导身份，违反 R-07 的禁止条款。
- **建议改为三批（与 `G2-EXECUTION-QUEUE.md:34-36` 的 U4 拆分一致）：**
  1. **基础批**：不可变 `RegistryRequestIdentity` + `initialOfficialSnapshot` + `RedirectHopState`/`WithHopState`/hop-aware `PolicyFromContext`/`NoReauthFromContext` + `RoundTrip` 状态校验与 no-reauth 顺序 + 双 Host 签名与调用点迁移。此批只建立载体和门禁，**不改变现有分类行为**，可独立测试和回滚。
  2. **分类与写回批**：O/A/disabled/retired/unknown 逐跳分类，目标 `PolicySnapshot` 写回，O 恢复初始快照并清 no-reauth，SNI/凭据/Token 随逐跳策略生效。A 类跨 Origin 仍受 D3 阻塞。
  3. **allowlist 批**：B/C 独立 allowlist、唯一规范化管道、空表 fail-closed、审计与来源隔离。受 D1/D2 阻塞。

若所有者坚持两批，至少应改成「身份+初始快照+HopState 载体」为第一批、「分类+写回」为第二批；不能把 initial snapshot 单独放在没有身份和 HopState 的第一批。

---

## 2. 完整 RedirectHopState 的实际范围

任务书把完整范围定义为以下互相咬合的部分，而不是一个孤立结构体：

1. **不可变入口身份**：`RegistryRequestIdentity`，含 `sourceID`、规范化 `logicalHost`、官方完整 `officialOrigin`；字段私有、有 `Valid()`、跨跳只读。见任务书 `:1462-1504`、`:2354`、`:2365`。
2. **初始官方快照**：`SourceID=0` 首次进入 Registry 数据面时保存不可变 `initialOfficialSnapshot`，与身份同级、独立 context key，不被 A/B/C 覆盖。见 `:1495`、`:1603-1604`、`:1692`。
3. **逐跳状态载体**：`RedirectHopState{Stage,Hop,Class,NoReauth,Policy,Cleared,Snapshot}`，以及 `WithHopState`、`HopStateFromContext`、hop-aware `PolicyFromContext`、`NoReauthFromContext`；必须放 `internal/gateway`，不能放 `v2auth`。见 `:1655-1685`。
4. **逐跳分类**：O/A/disabled/retired/B/C/Unknown 按实际目标 Origin、Endpoint 生命周期、绑定逻辑 Host 的 allowlist 逐跳判定；A 绑定目标 Endpoint 快照。见 `:1505-1524`、`:1599-1629`。
5. **写回与认证**：分类结果必须在 `CheckRedirect` 写回请求 Context；`RoundTrip` 依次做状态校验 → no-reauth 短路 → 策略读取 → 认证。见 `:1641-1653`、`:1687-1704`。
6. **SNI/凭据/Token 重取**：目标 `PolicySnapshot` 的 `TLSServerName`、`CredentialTargetHost`、`EndpointID/Gen/PolicyGen/CredGen` 必须作用于下一跳的拨号、凭据门禁和 Token cache。
7. **多调用点**：7 处生产 `withRegistryPolicy()`、2 处生产 `AuthorizeCredential()`、4 个生产 `PolicySnapshot` 构造器、11+9 个测试调用点、5 个共享夹具、3 个 `RoundTrip` 级测试。见任务书 `:2380-2422`。

### 2.1 当前代码这些符号均不存在

全仓检索 `RedirectHopState|WithHopState|HopStateFromContext|NoReauthFromContext|RegistryRequestIdentity|initialOfficialSnapshot|OfficialOrigin` 在生产代码 0 命中。现行实现只有：

- `v2auth.PolicySnapshot`，字段仅到 `TLSServerName`，无官方完整 Origin、无 `CredentialTargetHost`：`internal/v2auth/policy.go:23-46`。
- `v2auth.Identity`，只有私有 `kind/host/sourceID`，无官方 Origin、无 `Valid()`：`internal/v2auth/identity.go:36-74`。
- `v2auth.WithNoReauth`/`IsNoReauth`，只是一个 bool，只能置 true，没有清除 API，也没有 Stage/Hop/Class/Snapshot：`internal/v2auth/hop.go:5-15`。
- `v2auth.WithPolicy`/`PolicyFromContext`，无逐跳遮蔽语义：`internal/v2auth/policy.go:202-211`。

---

## 3. R-03 / R-07 / R-13 的依赖关系

| 发现 | 要解决的问题 | 直接依赖 | 被谁消费 | 若单独实施会怎样 |
|---|---|---|---|---|
| **R-07** | 建立不可变 `RegistryRequestIdentity`：权威 Registry 逻辑 Host + 官方完整 Origin；区分 `identityHost` 与逐跳 `policyHost` | 无（基础） | R-13 的官方 Origin 匹配；R-03 的 allowlist 选择键；审计/Claim | 可独立实现和测试，但只有身份、没有消费者时不能关闭 R-03/R-13 |
| **R-13** | 保存 `initialOfficialSnapshot`；O 类恢复初始策略并清 no-reauth；禁止旧快照滞留 | R-07（officialOrigin/身份）、HopState 载体 | R-03 的 O 分类 | 只存快照而无 O 分类，是无读者的死数据；只做 O 分类而无快照，只能继续沿用当前逐跳旧策略 |
| **R-03** | 逐跳 O/A/disabled/retired/B/C/Unknown 分类；A 绑定目标快照；snapshot 写回；驱动 SNI/凭据/Token | R-07（身份/allowlist 键）、R-13（O 快照）、HopState（写回）、D1/D2/D3 | R-02 的 no-reauth 语义、SNI/凭据/Tokencache | 若用 `from`/`to`/当前 `PolicySnapshot` 临时推导身份，直接违反 R-07 `:1501`；若只分类不写回，下一跳仍用旧策略 |

**依赖方向是 R-07 → R-13 → R-03**（HopState 载体横跨三者）。因此：

- **R-03 不能先于 R-07/R-13 完成。** A 类的目标快照、O 类的官方快照、B/C 的 allowlist 键都要求不可变身份和初始快照；现实现 `recheckRedirectPolicy()` 在候选路径解析出 `np` 后直接 `return nil`，`np` 被丢弃（`gateway.go:778-788`），官方分支 `:790-802` 无生产调用者，正是这一依赖未建立的证据。
- **R-13 不能只有存储。** 任务书要求 O 类用 `Policy=&initialOfficialSnapshot`、`NoReauth=false` 覆盖 B/C 的匿名状态（`:1604`、`:1692`）；没有 R-03 的 O 分类，快照不会生效。
- **R-07 可以单独先行，但必须与 HopState 载体同批**，否则任何写入点都只能继续用 `v2auth.WithPolicy`，随后还要二次迁移。当前 `withRegistryPolicy()` 末尾 `return v2auth.WithIdentity(v2auth.WithPolicy(ctx, p), id)`（`gateway.go:906`）把身份和逐跳策略绑在一个旧写入口；`WithPolicy` 还会顺带写 `WithRegistry`（`policy.go:203-204`），与任务书要求的显式 `WithRegistry` → `WithIdentity` → `WithHopState` 顺序不一致（`:1687-1688`）。

### 3.1 R-03 同时被 D3 阻塞，不只是 D1

完整 R-03 的 A 类是「当前 Node 的有效 Endpoint」（任务书 `:1510`、`:1607-1612`）。现行候选路径在 `gateway.go:740-742` 对任何跨 Origin 候选目标直接 `ErrPolicyMissing`，`recheckRedirectPolicy()` 又要求目标 `EndpointID/EndpointGen` 与当前快照完全相等（`:782-787`）。这与 `REDIRECT-RULING.md:13` 记录的 D3 冲突一致：**A 类跨 Endpoint 与 GW-02「候选跨 Origin 一律拒绝」正面冲突**。因此完整逐跳分类不是只等 D1 allowlist；它同时等 D3。任何声称「先做完整 R-03、只把 allowlist 留空」的方案都不成立。

### 3.2 R-03 的 B/C 还被 D1/D2 阻塞

- D1：`REDIRECT-RULING.md:11` 明确空 allowlist 的生产策略未裁决；`redirect-trust-allowlist.md` 没有可放行真实条目。B/C 分类要实现，必须至少能以空表 fail-closed 运行，而当前 `TestR01` 明确断言 `https://cdn.example` 放行（`g2_redirect_test.go:81-99`），与空表语义冲突（`REVIEW-G3C-B.md:65`）。
- D2：任务书 `:1543-1557` 要求 B/C Host 走严格 IDNA ToASCII；`go.mod`/`go.sum` 检索 `golang.org/x/net` 无命中，新增依赖超出当前 G2 文件级授权（`REDIRECT-RULING.md:12`）。完整 B/C 规范化在当前依赖下不可完成，只能 fail-closed 或先不做 B/C。

---

## 4. 身份不可变要求

任务书 `:1464-1504` 的要求可归纳为五条硬约束：

1. **入口一次建立、跨跳只读**：`RegistryRequestIdentity` 在首次进入 Registry 数据面建立；不得用 `from.Host`、`to.Host`、`r.URL.Host`、当前/上一跳 `PolicySnapshot.LogicalHost` 推导身份（`:1501`）。
2. **双 Host 分轴**：`identityHost` 用于 allowlist/审计/Claim；`policyHost` 用于逐跳 Realm、认证、凭据 target。二者可不同，禁止压成一个值（`:1466-1469`、`:1487-1490`）。
3. **官方 Origin 唯一来源**：`officialOrigin` 只能从 `plan.LogicalUpstream` 的规范完整 Origin 推导；禁止从可变的 `plan.Upstream`、`target`、`plan.LogicalHost` 或请求头推导（`:1487`、`:1496`）。
4. **有效性可运行时拒绝**：`Valid()` 必须拒绝零值、负 `sourceID`、空/非法 `logicalHost`、official 缺 `officialOrigin`、candidate 携带非空 `officialOrigin`（`:1494`、`:2365`）。
5. **规范化唯一**：official identity 与 `RegistryRequestIdentity.LogicalHost()` 共用 `registryhost.Normalize()`；`NewCandidateIdentity` 用逐跳 `policyHost` 的 `v2auth.normalizeIdentityHost()`；目标 Host 另走独立 `normalizeRedirectHost()`（`:1499`、`:1559`）。

**当前缺口证据：**

- `Identity` 只有 `kind/host/sourceID`（`identity.go:39-43`），没有 `officialOrigin`、没有 `Valid()`；`NewOfficialIdentity` 只 trim/lower 去尾斜杠（`:47-53`、`:72-74`），不是 `registryhost.Normalize()`。
- `withRegistryPolicy()` 只有一个 `logicalHost` 参数（`gateway.go:810`），官方/候选身份都从同一个 `host` 构造（`:896-900`）。`openUpstreamAs()` 虽已接收 `policyHost, identityHost`（`:1693`），但调用 `withRegistryPolicy()` 时只传 `policyHost`（`:1701`），`identityHost` 只用于 Claim（`:1744`），没有进入认证身份。
- `PolicySnapshot` 没有 `CredentialTargetHost`（`policy.go:23-46`），凭据 target 仍靠 `normalizeHostKey(targetHost) == normalizeHostKey(policy.LogicalHost)` 临时比较（`registryprivate.go:415`）。这既不能表达「identityHost 与 policyHost 不同」，也不能满足任务书 `:1490` 的显式字段要求。

**结论：** 身份不可变不是「加一个字段」；它要求签名、构造器、context 写入顺序和凭据比较键一起改。若先做「最小 initialOfficialSnapshot」而不做身份，后续 O 类匹配和 allowlist 选择会再次返工。

---

## 5. B/C → O 恢复语义

任务书 `:1603-1604`、`:1692` 要求：

- B/C 跳：`Class=B/C`、`Policy=nil`、`Cleared=true`、`NoReauth=true`、`Snapshot=nil`；hop-aware `PolicyFromContext()` 必须返回 false，不得回退父 Context 的旧策略（`:1618`、`:1626`）。
- 当下一跳目标精确匹配不可变 `RegistryRequestIdentity.OfficialOrigin()` 时判 O：`Policy=&initialOfficialSnapshot`、`Snapshot=&initialOfficialSnapshot`、`Cleared=false`、`NoReauth=false`。
- **必须清除 B/C 的 no-reauth**；不得保留匿名状态（`:1604`、`:1692`）。
- B/C→B/C 只更新 Hop/Class，仍保持匿名；B/C→A 恢复目标 A 快照（`:1693`、`:2357`）。

**当前代码无法表达这个恢复：**

- `v2auth.WithNoReauth` 只能设置 true（`hop.go:7-10`），没有 `WithoutNoReauth` 或状态对象可把 false 写回；而 Go context 的父值会继续存在，单靠再写一个 bool 不能可靠覆盖。
- `applyRedirectPolicy()` 官方跨 Origin 只做 `*r = *r.WithContext(v2auth.WithNoReauth(r.Context()))`（`gateway.go:731-734`），没有写回策略，也没有分类；下一跳若回到官方 Origin，仍按 `p.SourceID==0 && !sameOrigin` 判 CDN，不会恢复 O。
- 当前 `recheckRedirectPolicy()` 的官方块 `:790-802` 无生产调用者；即使被调用，也只比较 `SourceID/CredGen/CredGenKnown/Official/LogicalHost`，没有 `initialOfficialSnapshot`，也没有写 Context。

**依赖结论：** B/C→O 同时依赖 R-07 的 `OfficialOrigin`、R-13 的初始快照、R-03 的 O 分类和 HopState 的显式清除位。它是三者合一的验收点（S-40），不能在任何单批「最小快照」中独立完成。

---

## 6. no-reauth 与 SNI / 凭据 / Token 重取

### 6.1 no-reauth 顺序

任务书 `:1641-1653` 固定顺序：

```text
IsRegistryRequest?
  -> 否：base.RoundTrip
  -> 是：校验 RedirectHopState（存在、类型、Stage、Hop、Class、Snapshot 一致性）
  -> no-reauth 短路（删 Authorization/Cookie，只发一次匿名请求，直接返回 401/403）
  -> PolicyFromContext
  -> Basic/Bearer/Token 认证流程
```

当前 `RoundTrip()` 的顺序部分正确：先 `IsRegistryRequest`（`registryprivate.go:197-201`），再 `IsNoReauth`（`:202-207`），再 `PolicyFromContext`（`:208-212`）。但**没有 RedirectHopState 校验**，也没有 `Stage/Hop/Class/Snapshot` 一致性检查；`IsNoReauth` 是普通 bool，无法证明当前跳是合法 B/C，也无法阻止伪造/遗漏状态。任务书 `:1697-1704` 明确要求状态校验先于 no-reauth，且 `RoundTrip` 不从 URL 反推状态。

### 6.2 SNI 是逐跳策略的隐式消费者

- `installSNIDialer()` 在 `DialTLSContext` 中读取 `v2auth.PolicyFromContext(ctx)` 的 `TLSServerName`（`sni.go:24-43`，尤其 `:35-37`）；为空才回退 URL Host。
- 当前 `recheckRedirectPolicy()` 解析出 `np` 后没有写回（`gateway.go:778-788`），所以候选 A→A 的下一跳仍使用首跳 `p.TLSServerName`；若目标 Endpoint 的 SNI 不同，拨号会用错 SNI。
- 更严重的是 B/C：`applyRedirectPolicy()` 不清除 Context 中的旧策略，RoundTrip 因 no-reauth 短路不读策略，但 SNI dialer 仍会读旧策略，把源 Endpoint 的 `TLSServerName` 带到 CDN/外部 Host。虽然没有直接发凭据，但这是错误的逐跳状态传播，会导致 TLS 失败或内部 Host 名外泄，必须在完整方案中改为 hop-aware `PolicyFromContext`，B/C 返回 false 后回退 URL Host。

### 6.3 凭据与 stale 重解析

- `credential()` 在 `id.Kind()!=Official || !policy.Official || policy.SourceID!=0` 时匿名（`registryprivate.go:407-410`），再用 `normalizeHostKey(targetHost)==normalizeHostKey(policy.LogicalHost)` 绑定目标（`:411-417`），最后读 `CredentialView(host)`（`:432`）。
- `authSnapshot()` stale 时重解析 `p2`，但用 `ctx2 := v2auth.WithPolicy(ctx, p2)` 写回旧式策略（`:389`），再调 `AuthorizeCredential(ctx2, snap2)`（`:397`）。任务书 `:1695-1696` 要求删除这条路径，改用显式 `AuthorizeCredentialWithPolicy(ctx, p2, snap2)`，并显式设置 `p2.CredentialTargetHost`；stale 重解析不是 HTTP hop，不得改变 `Stage/Hop/Class/NoReauth/Snapshot`。
- 当前 `PolicySnapshot` 无 `CredentialTargetHost`，所以无论 A 类目标快照写回还是 B/C→O 恢复，都无法表达「凭据只发往该 Host」的完整契约；只靠 `LogicalHost` 会在 `identityHost != policyHost` 的跨 Registry 副本场景失效。

### 6.4 Token cache 与 Token 端点

- `tokenCacheKeyWithGen()` 的 key 含 `SourceID/EndpointID/EndpointGen/Host/Realm/Service/Scope/CredGen/PolicyGen/GuardGen/TransportGen`（`registryprivate.go:181-194`）。逐跳目标快照变化会改变 key；B/C 无策略则不应进入 token 获取。
- `tokenCache.get()` 用 `context.WithoutCancel(ctx)` 派生 30s 超时（`registryauth.go:140-143`），`fetchToken()` 用该 ctx 发 Token 请求（`:197`、`:232`）。因此 Token 端点的 SNI 也隐式依赖 Context 中的策略。若 O 恢复只写 `Policy` 而没写回请求 Context，Token 端点可能继续用 B/C 或旧跳的 SNI。
- 当前 no-reauth 短路能阻止 B/C 取 Token（`registryprivate.go:202-207`），但前提是旧 `v2auth.WithNoReauth` 被正确设置；完整实现必须由 `RedirectHopState.NoReauth` 统一驱动，且 B/C 必须 `Policy=nil`，不得让 `RoundTrip` 在 no-reauth 之前读到旧策略。

---

## 7. 多调用点与迁移面

### 7.1 生产调用点

`withRegistryPolicy()` 生产调用共 7 处：

| 位置 | 当前形态 | 完整方案需要 |
|---|---|---|
| `internal/gateway/parallel.go:1001` | `(ctx, plan, sourceID, logicalHost, u)` | 显式 `policyHost, identityHost` |
| `internal/gateway/stream.go:349` | 同上 | 同上 |
| `internal/gateway/stream.go:1097` | 同上 | 同上 |
| `internal/gateway/watch.go:465` | 同上 | 同上 |
| `internal/gateway/registry.go:462` | 同上 | 同上 |
| `internal/gateway/gateway.go:1701` (`openUpstreamAs`) | 只传 `policyHost`，已有 `identityHost` 却未传入 | 分传两个 Host；`identityHost` 不能只给 Claim |
| `internal/gateway/registryprivate.go:599` (`VerifyCredential`) | 单 `host`、`target=nil`、plan 无 `LogicalUpstream` | 从 `plan.LogicalUpstream` 推导 officialOrigin；`policyHost`/`identityHost` 分别赋值 |

`AuthorizeCredential()` 生产调用 2 处：`registryprivate.go:372`、`:397`；完整方案要迁移到 `AuthorizeCredentialWithPolicy(ctx, policy, snap)`，并删除 `ctx2`（任务书 `:1695`、`:2392`）。

另有 4 个生产 `PolicySnapshot` 构造器需要补 `CredentialTargetHost`：`StorePolicy.Resolve`（`store/policy.go:100-114`）、`StorePolicy.ResolveTarget`（`:166-180`）、`StorePolicy.resolveOfficial`（`:194-214`）、`OfficialPolicy.Resolve`（`v2auth/policy.go:80-87`）。

### 7.2 测试迁移面

任务书 `:2378-2422` 已给出完整清单：

- **11 处** `withRegistryPolicy()` 测试调用；
- **9 处** `AuthorizeCredential()` 测试调用（`identity_test.go`）；
- **5 个**共享夹具/字面量补 `CredentialTargetHost`；
- **3 个** `RoundTrip()` 级测试注入 Initial/Redirect 状态；
- 新增 S-17～S-44，其中 S-32a–S-32c、S-37、S-38、S-40、S-44 直接覆盖本报告范围。

现有测试还会因 B/C 空 allowlist 改变行为：

- `TestR01_OfficialCrossOriginRedirectStripsAndMarksNoReauth` 当前断言 `cdn.example` 放行（`g2_redirect_test.go:81-99`）；
- `TestApplyRedirectPolicyCDN`（`redirect_policy_test.go:124-143`）；
- `TestRedirectCDN302Fixture`（`:195-246`）；
- `TestOpenUpstreamCDN302`（`:249-305`）。

这些测试在空 allowlist fail-closed 后必须改为「未命中 allowlist 应拒绝」或注入测试用 allowlist 条目；不能在实现中为通过测试虚构 CDN 域名（`REDIRECT-RULING.md:11`、`REVIEW-G3C-B.md:68-76`）。

---

## 8. 选项比较

### 选项 A：完整 RedirectHopState 单批

**范围**：第 2 节全部 7 项一次实施。

**优点**
- 语义原子：R-07/R-13/R-03/R-02 一次性对齐，不留「有快照无消费者」「有分类无载体」的中间态。
- 只需一次独立复核和一次最终 SHA，减少多批之间的契约漂移。

**缺点 / 风险**
- 同时触碰 D1/D2/D3，当前授权不足；D3 直接决定 A 类能否实现，D1 决定 B/C 是否存在，D2 决定 B/C 规范化能否完成。
- 生产代码 7 个调用点 + 4 个构造器 + 20 个测试调用点 + 5 个夹具 + 3 个 RoundTrip 测试一次改完，diff 面过大，独立复核难以覆盖状态传播、SNI、凭据、Token cache 四条链。
- 回滚是全有或全无；任一处状态写错都可能导致 B/C 取 Token 或 A 类用错 SNI/凭据，定位成本高。
- 现有 4 个 CDN 测试与 `TestR01` 必须同时改写，测试变更与实现变更混在一个批次，难以区分回归与预期语义变化。

**结论：不建议在当前 BLOCKED 状态下单批实施。**

### 选项 B：题述两批「最小 initialOfficialSnapshot + 逐跳分类」

**范围**：B1 只加初始官方快照；B2 再做逐跳分类。

**优点**
- 把快照与分类分开，单批 diff 比 A 小。
- B1 可先验证官方快照的解析与存储。

**缺点 / 风险**
- **依赖倒置**：B1 没有 `RegistryRequestIdentity`，无法提供 `OfficialOrigin` 和稳定 `logicalHost`；O 类匹配、B/C allowlist 选择都没有键。任务书明确 initial snapshot 与身份同级、O 只能从身份精确匹配（`:1495`、`:1501`、`:1609`）。
- B1 的 `initialOfficialSnapshot` 没有消费者，无法端到端验收 R-13；B2 仍需补身份和 HopState，等于把 B1 的一部分重做。
- B2 的逐跳分类仍同时受 D1/D2/D3 阻塞；如果为了先跑通分类而从 `from`/`to` 推导身份，直接违反 R-07。
- 没有 HopState 载体，B2 的分类结果无法安全写回；若用 `v2auth.WithPolicy` 临时写回，又会与 B/C 的 `Policy=nil` 遮蔽、O 的 no-reauth 清除冲突。

**结论：不建议按原样两批。若必须两批，应改为「身份+快照+HopState 载体」为第一批，分类+写回为第二批，且第二批仍需 D1–D3 解锁。**

### 选项 C：三批（建议）

| 批次 | 内容 | 依赖 | 可关闭 | 不可关闭 |
|---|---|---|---|---|
| C1 基础 | `RegistryRequestIdentity` + `initialOfficialSnapshot` + `RedirectHopState`/`WithHopState`/hop-aware `PolicyFromContext`/`NoReauthFromContext` + `RoundTrip` 状态校验/no-reauth 顺序 + 双 Host 签名与 7 生产/20 测试调用点迁移 | 无（但需所有者批准 D4 范围） | R-07；R-13 的「快照存储」；R-02 的载体部分 | R-13 的 O 恢复（需 C2）；R-03 |
| C2 分类写回 | O/A/disabled/retired/unknown 分类；A/O snapshot 写回；O 恢复初始快照并清 no-reauth；SNI/凭据/Token 随逐跳策略 | C1；A 跨 Origin 需 D3；O 需 C1 快照 | R-03 的非 B/C 部分；R-13 的 O 恢复；R-02 的 no-reauth 行为 | B/C（需 C3）；A 跨 Origin（D3） |
| C3 allowlist | B/C 独立 allowlist、唯一规范化管道、空表 fail-closed、来源/审计隔离、测试迁移 | C1/C2；D1、D2 | R-03 的 B/C 部分；R-06 | 无（若 D1/D2 未决则保持 fail-closed） |

**优点**
- 依赖顺序正确：身份和载体先于分类，快照先于 O 恢复。
- C1 可以做到行为等价：只把现有 `v2auth.WithPolicy` 调用迁移为 `WithHopState`，分类逻辑暂不改变；现有测试可在注入 Initial 状态后继续通过，回滚只回 C1。
- D1/D2/D3 被隔离在 C2/C3，不会污染身份/载体批次；每批可独立复核、独立回滚。
- 与 `G2-EXECUTION-QUEUE.md:34-36` 的 U4 三批一致，不需要另造流程。

**缺点**
- 总周期比单批长，C1 的机械迁移面仍然很大（7 生产 + 20 测试 + 4 构造器 + VerifyCredential）。
- C1 需要严格的「行为不变」验收，否则会把分类变化偷偷带入基础批。
- C2 在 D3 未决前只能完成 O/disabled/retired/unknown 和同 Origin A；A 跨 Endpoint 必须继续 fail-closed，不能宣称 R-03 全闭。

**结论：建议采用 C，作为对题述两批的修正，而不是裁决 D1–D4。**

---

## 9. 测试、迁移与回滚影响

### 9.1 测试影响

- **C1 必测**：S-29（身份跨多跳不变）、S-32a/S-32b/S-32c（Initial/Redirect 状态与非法状态）、S-37（身份 Valid/零值）、S-43（显式策略门禁）、S-44（WithHopState 保留 Registry 标记）；并迁移 11+9 个旧调用点、5 个夹具、3 个 RoundTrip 测试。
- **C2 必测**：S-17（A 绑定目标快照）、S-20（Blob 不得预置 CDN）、S-21/S-22/S-23（disabled/retired/tombstone）、S-26（逐跳重分类）、S-32（A/B/C/O 写回与 B/C→O）、S-40（O 与 B/C→O）。A 跨 Origin 的 S-17 变体在 D3 未决前只能断言 fail-closed。
- **C3 必测**：S-18/S-19（B/C）、S-24（未命中拒绝）、S-25（scope/source_id/logical_host/kind 隔离）、S-27（B/C 401/403 不取 Token）、S-28（C 类边界）、S-34（规范化）、S-35（空表/唯一数据源）、S-36（GHCR 大层源选择不变）。
- **现有测试**：`TestR01`、`TestApplyRedirectPolicyCDN`、`TestRedirectCDN302Fixture`、`TestOpenUpstreamCDN302` 在 C3 空表 fail-closed 后必须改写；C1 阶段应保持它们通过（通过注入 Initial 状态而非改语义），以证明基础批行为等价。

### 9.2 迁移影响

- **无 Schema/DB 迁移**：`RegistryRequestIdentity`、`initialOfficialSnapshot`、`RedirectHopState` 都是进程内 Context 数据；allowlist 是版本化代码数据；无新增表、无数据回填。
- **有签名/调用点迁移**：`withRegistryPolicy()` 从 5 参数变 6 参数（`policyHost, identityHost`）影响 7 个生产调用点和 11 个测试调用点；`VerifyCredential` 需补 `plan.LogicalUpstream`；`PolicySnapshot` 增加 `CredentialTargetHost` 影响 4 个生产构造器和 5 个测试夹具；`AuthorizeCredential` 迁移到显式策略版本影响 2 生产 + 9 测试。
- **无持久化 Token 迁移**：token cache 是 per-Gateway 内存，重启即清；但 key 含 `PolicyGen/CredGen/EndpointGen`，逐跳快照变化会让旧 key 自然失效，不需要数据迁移。
- **allowlist 无生产条目**：C3 只能以空表 fail-closed 上线，或等待 D1 提供真实证据；不得为测试虚构 CDN 域名。

### 9.3 回滚影响

- 每批都是纯代码/测试变更，可用 `git revert` 回滚；无 DB 迁移、无持久化配置变更，回滚不需要数据修复。
- C1 回滚风险最低：行为不变，失败只影响新状态载体和签名；C2 回滚会恢复旧分类/旧 no-reauth 行为；C3 回滚会恢复「无 allowlist 也放行 CDN」的旧风险，但这是当前已知 BLOCKED 状态，不应把 C3 回滚当成安全回退。
- 不建议单批全量回滚：会同时丢失身份、快照、no-reauth 和 allowlist 四层，无法定位是 SNI、凭据还是 Token 回归。

---

## 10. 主要风险清单

1. **D3 未决导致 A 类无法完整实现**：当前候选跨 Origin 一律拒绝（`gateway.go:740-742`），与任务书 A 类「同 Node 其他有效 Endpoint」冲突；完整 R-03 不能绕过。
2. **D1 未决导致 B/C 只能空表 fail-closed**：现有 `TestR01` 断言 `cdn.example` 放行，改空表会改变可观察行为并可能使 GHCR/Docker Hub 大层 503；需所有者接受。
3. **D2 未决导致严格 IDNA 无法实现**：无 `golang.org/x/net`，S-34 不能完成；B/C 只能保持拒绝或使用不完整规范化，不能宣称闭合。
4. **no-reauth 状态遗漏导致取 Token**：若 `RoundTrip` 未先校验 HopState 或 B/C 未写 `Policy=nil`，401/403 可能触发 Token 获取/重发；这是凭据泄露方向的高风险回归。
5. **SNI 传播错误**：`sni.go:35` 读旧 `v2auth.PolicyFromContext`；若分类不写回或 B/C 不遮蔽，CDN/外部目标可能收到源 Endpoint SNI，或 A 类目标用错 SNI 导致 TLS 失败。
6. **凭据 target 错配**：`PolicySnapshot` 无 `CredentialTargetHost`，当前只比较 `LogicalHost`；跨 Registry 副本 `identityHost != policyHost` 时可能匿名失败或错误绑定。完整方案必须显式字段 + `CredentialHostKey`。
7. **Token cache 串用**：逐跳 `PolicyGen/EndpointGen/CredGen` 变化未反映到请求 Context 时，旧 key 可能复用源 Token；B/C 无策略时必须完全不进入 token 路径。
8. **多调用点漏迁**：7 个生产 `withRegistryPolicy`、`VerifyCredential`、4 个构造器、20 个测试点任一遗漏，轻则编译失败，重则混用旧 `WithPolicy` 导致状态不一致。
9. **Registry 标记丢失**：`WithPolicy` 当前顺带写 `WithRegistry`（`policy.go:203-204`）；改为 `WithHopState` 后若忘记显式 `WithRegistry`，`RoundTrip` 会把 Registry 请求当普通请求透传，绕过认证门禁。
10. **中间态死代码**：只做 initial snapshot 或只做分类，会产生无消费者/无载体的代码，增加复核与回滚难度；这是不建议题述两批的核心理由。
11. **测试语义混淆**：C1 的行为不变测试与 C2/C3 的新语义测试若混在同一批，无法区分「回归」与「预期变更」；必须按批分开验收。
12. **回滚不彻底**：allowlist、身份、HopState 分散在多文件；单批全量回滚可能留下测试/夹具半迁移状态，必须按批提交、按批回滚。

---

## 11. 代码与规范证据索引

### 11.1 生产代码

| 文件:行 | 证据 |
|---|---|
| `internal/gateway/gateway.go:694-748` | `applyRedirectPolicy()` 唯一入口；官方分支 `:716-735` 只按 `sameOrigin` 二分 Registry/CDN，跨 Origin 直接 `return nil`；候选跨 Origin 在 `:740-742` 拒绝；`:747` 调 `recheckRedirectPolicy()` |
| `internal/gateway/gateway.go:750-803` | `recheckRedirectPolicy()`；`:778` 解析 `np`，`:782-787` 比较后 `:788 return nil` 丢弃目标快照；`:790-802` 官方块无生产调用者 |
| `internal/gateway/gateway.go:810-907` | `withRegistryPolicy()` 单 Host 参数；`:896-900` 构造 Identity；`:906` 仅 `WithIdentity(WithPolicy(ctx,p),id)`；无初始快照/HopState |
| `internal/gateway/gateway.go:272,297-298` | `guardGen` 与 `transportGen` 共用同一个 `tokenGen` |
| `internal/gateway/gateway.go:1693-1701,1744` | `openUpstreamAs` 有 `identityHost`，但只把 `policyHost` 传给 `withRegistryPolicy`；`identityHost` 只用于 Claim |
| `internal/v2auth/policy.go:23-46` | `PolicySnapshot` 无 `OfficialOrigin`/`CredentialTargetHost`/初始快照字段 |
| `internal/v2auth/policy.go:202-211` | `WithPolicy` 同时写 Registry 标记；`PolicyFromContext` 无 `Cleared` 遮蔽 |
| `internal/v2auth/identity.go:36-74` | `Identity` 仅 `kind/host/sourceID`；无 `officialOrigin`、无 `Valid()` |
| `internal/v2auth/identity.go:110-141` | `AuthorizeCredential` 从 Context 读策略，非显式参数 |
| `internal/v2auth/identity.go:225-287` | `RedirectPolicy` Registry 分支固定 `RecheckPolicy=true`（`:285`） |
| `internal/v2auth/hop.go:5-15` | `WithNoReauth`/`IsNoReauth` 仅 bool，只能置 true，无清除/Stage/Hop/Class |
| `internal/gateway/sni.go:24-43` | `DialTLSContext` 读 `v2auth.PolicyFromContext` 的 `TLSServerName`；B/C 旧策略会泄漏 SNI |
| `internal/gateway/registryprivate.go:197-212` | `RoundTrip` 先 `IsRegistryRequest`，再 `IsNoReauth`，再 `PolicyFromContext`；无 HopState 校验 |
| `internal/gateway/registryprivate.go:367-403` | `authSnapshot()` stale 重解析用 `ctx2 := v2auth.WithPolicy(ctx,p2)`；无 `CredentialTargetHost` |
| `internal/gateway/registryprivate.go:406-453` | `credential()` 用 `normalizeHostKey(targetHost)==normalizeHostKey(policy.LogicalHost)` 绑定凭据；无显式凭据 target 字段 |
| `internal/gateway/registryauth.go:119-155,181-194,197-232` | Token cache key 含逐跳元数据；`get()` 用 `WithoutCancel(ctx)`；`fetchToken()` 用 ctx，SNI/policy 隐式传播 |
| `internal/gateway/registryprivate.go:594-599` | `VerifyCredential` 的 plan 只有 `Upstream`，无 `LogicalUpstream`；单 `host` 传 `withRegistryPolicy` |
| `internal/store/policy.go:100-114,166-180,194-214` | 三个 `StorePolicy` 构造器均无 `CredentialTargetHost` |
| `internal/v2auth/policy.go:80-87` | `OfficialPolicy.Resolve` 构造器无 `CredentialTargetHost` |
| `internal/gateway/g2_redirect_test.go:81-99` | `TestR01` 用 `cdn.example` 断言官方跨 Origin 放行 |
| `internal/gateway/g2_redirect_test.go:101-127` | `TestR02` 直接使用 `v2auth.WithPolicy`/`WithNoReauth`，无 HopState |
| `internal/gateway/redirect_policy_test.go:124-158` | CDN/不安全重定向测试用旧策略 Context |
| `internal/gateway/redirect_policy_test.go:195-305` | 两个 302 fixture 依赖 `cdn.example` 放行 |

### 11.2 规范与决策

| 文件:行 | 证据 |
|---|---|
| `docs/evidence/3.5.28/g2/decisions/REDIRECT-RULING.md:9-14` | D4 仍 BLOCKED；D1/D2/D3 未决；本批不改代码 |
| `docs/evidence/3.5.28/g2/g3c-review/REVIEW-G3C-B.md:78-116` | R-03/07/13 三项 P1 仍未实现；`:242-247` 建议顺序 |
| `docs/evidence/3.5.28/g2/G2-EXECUTION-QUEUE.md:25-36` | U3 只读裁决包；U4 三个子批次：身份与初始快照 / 分类与 snapshot 写回 / allowlist |
| `docs/drafts/3.5.28-r28/3.5.28-版本总任务书-R0.28.md:1462-1504` | 不可变 RegistryRequestIdentity、初始官方快照、双 Host 分轴 |
| 同上 `:1505-1537` | O/A/disabled/retired/B/C/Unknown 分类顺序；B/C allowlist 键 |
| 同上 `:1559` | 目标 Host 独立严格管道；不得复用 registryhost.Normalize |
| 同上 `:1599-1629` | O/A/B/C 的策略、no-reauth、清头/保留 Query |
| 同上 `:1641-1704` | RoundTrip 顺序、no-reauth、HopState、CheckRedirect 写回 |
| 同上 `:1714-1725` | 每跳独立分类；Registry 5 跳 |
| 同上 `:2310-2311` | 追踪矩阵；RoundTrip 接受/拒绝状态 |
| 同上 `:2357-2372` | S-32/S-37/S-40/S-43/S-44 验收 |
| 同上 `:2378-2422` | 11+9 测试调用点、5 夹具、3 RoundTrip 测试迁移清单 |

---

## 12. 边界声明

- 本报告未裁决 D1/D2/D3/D4；D4 仍以 `REDIRECT-RULING.md` 的 BLOCKED 为准。
- 本报告不主张修改冻结语义，不建议为通过测试虚构 allowlist 条目，不建议新增 `golang.org/x/net` 或扩大授权。
- 本报告未运行真实 DNS/TLS/CDN 链路；只做了只读静态核验和定向单测：`go test ./internal/gateway ./internal/v2auth -run 'TestR01|TestR02|TestGW02|TestRecheckRedirectPolicy|TestApplyRedirectPolicy' -count=1`，两包均 `ok`（v2auth 无匹配测试）。该结果只证明基线行为，不证明 D4 任何目标已实现。
- 仓库保持只读；本报告写入仓库外 `/opt/data/cache/scratch/redirect-decisions/d4-b/`。
