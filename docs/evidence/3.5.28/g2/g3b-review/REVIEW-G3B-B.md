# REVIEW-G3B-B — Gateway / Redirect / Token / Trust 安全边界独立复核（B 线）

- 复核编号：`REVIEW-G3B-B`
- 仓库：`/opt/data/cache/scratch/3.5.27-impl`
- 分支：`feat/3.5.28-g2`
- 被审 HEAD：`eff5241620bf5f7d5c8bcd2e798e682a7cf12fc1`
- 基线说明：上一轮 G3 报告基线 `6e17cb4` 已过期，本轮全部结论只绑定 `eff52416`；`6e17cb4` 仅用于 diff 对照。
- 复核方式：只读。未修改仓库文件、未提交、未推送、未切换分支；未读取 A/C 两线报告。
- 结论：**CHANGES_REQUIRED**；`P0 = 0`，`P1 = 3`，`P2 = 3`。

---

## 1. 结论摘要

| 重点项 | 状态 | 关键证据 |
|---|---|---|
| redirect 逐跳授权 | **部分** | 候选源同 Origin 每跳 `ResolveTarget` 已实现；官方源跨 Origin 无 allowlist、无逐跳重解析/分类；官方重检分支不可达 |
| 跨 Endpoint 候选 | **已实现（按冻结口径）** | 候选源跨 Origin 一律拒绝；同 Origin 必须命中当前 Endpoint 的 ID/Gen/PolicyGen/CredGen/Origin；未放宽到同 Node 其他 Endpoint |
| allowlist 运行时 | **未实现** | `internal/` 无 `redirecttrust`/`RedirectTrust`/`redirectAllowlist` 代码；官方跨 Origin 任意 HTTPS GET/HEAD 放行 |
| no-reauth 测试是否空转 | **否，已非空转** | HEAD 已补 `Realms`；变异删除 `WithNoReauth` 后 `TestR02` 以 `baseCalls=2` 失败；`TestR01` 覆盖清头与标记 |
| Guard/Transport 代际 | **部分** | `tokenKey` 已含 `GuardGen`/`TransportGen`；`gateway.New` 把同一个 `tokenGen` 同时写入两字段；无完整运行时切换代际 |
| A2 `authSnapshot` | **未实现（latent P2）** | 仍用 `AuthorizeCredential(ctx, snap)` 从 context 读策略；无 `CredentialTargetHost`；候选源路径不可达 |
| §5.9 完整配置代际 | **未实现（P2）** | 无 `GatewayRuntimeGeneration`、原子切换、旧连接池关闭、`negCache` 代际；仅 token cache key 绑定 |
| FakeIP Resolver/Dial | **保持关闭（已实现）** | safehttp 永久拒绝 FakeIP4/FakeIP6 段；Endpoint 准入拒绝 FakeIP 字面量；无 FakeIP Resolver 生产路径；拨号层仍拒绝 |
| P1-B 活动/退役 Endpoint | **已实现** | `retired_endpoint_ids` 单独返回；活动集合 SQL 排除 `#retired-`；GET→PUT 原样不 bump gen；定向/全量测试通过 |

> 说明：本表只按当前代码与实际测试判定，不采信文档中的“已修复”字样。文档中的 `G2-ACCEPTANCE` 结论本身也是“未通过 G2 全量验收”。

---

## 2. 基线、只读与门禁证据

### 2.1 仓库状态

```text
HEAD=eff5241620bf5f7d5c8bcd2e798e682a7cf12fc1
BRANCH=feat/3.5.28-g2
git status --porcelain: 0 行
gofmt -l .: 0 行
git diff --check: OK
go vet ./...: 通过
go build ./...: 通过
```

### 2.2 测试

- `go test ./... -count=1`（当前 HEAD）：全部包 `ok`，退出码 `0`。完整日志：`/opt/data/cache/scratch/g3b-review-line-b-fulltest.log`。
- `go test -race -count=1 ./internal/store ./internal/api ./internal/gateway`（当前 HEAD）：三包全部 `ok`，退出码 `0`。日志：`/opt/data/cache/scratch/g3b-review-line-b-race.log`。
- 另运行：`go test -count=1 ./internal/v2auth ./internal/safehttp ./internal/endpoint ./internal/gateway`，全部 `ok`。
- P1-B 定向：`go test -count=1 ./internal/store -run 'TestEP_BATCH|TestEP_P1|TestEP_P0|TestRetire|TestT13'` 与 `./internal/api -run TestT13`，全部 `ok`。

### 2.3 与旧基线的差异

`6e17cb4..eff52416` 只有 12 个文件变化；`internal/gateway` 生产代码无差异，唯一 gateway 差异是 `internal/gateway/g2_redirect_test.go` 增加 2 行 `Realms`。因此本轮 Gateway/Redirect/Token 相关生产结论与旧 G3 基线相同，但**不能**直接沿用旧报告结论；以下均按当前 HEAD 重新读码与测试。

---

## 3. P1 findings

### B-P1-01 官方跨 Origin 重定向没有运行时 allowlist

- **id**：`B-P1-01`
- **title**：官方直连跨 Origin 重定向只做 CDN 语义清理，未按 `(scope, source_id, logical_host, kind)` 查运行时 allowlist
- **file_line**：`internal/gateway/gateway.go:716-735`；`internal/v2auth/identity.go:274-281`
- **why**：
  - `applyRedirectPolicy` 在 `p.SourceID == 0` 时，只要目标不是同 Origin，就统一按 `RedirectCDN` 处理。
  - `RedirectPolicy(RedirectCDN, ...)` 只检查：跳数、目标非空、无 userinfo、非 HTTPS 降级、目标必须 HTTPS、方法必须 GET/HEAD。
  - 没有读取任何 allowlist；`internal/` 下也不存在 `redirecttrust`、`RedirectTrust`、`redirectAllowlist`、`redirect_trust` 的生产代码。
  - 结果是：任意官方源响应一个 `Location: https://任意公网 HTTPS 主机/...`，都会被放行到拨号层；认证头/Cookie 被清除且标记 no-reauth，但这仍扩大了出站信任边界，违反 FIP-010/§9.4 的“空 allowlist 必须失败关闭”。
  - 该缺口对应台账 `R-06 OPEN_G2`，且 `REDIRECT-RULING` 已明确 D1 allowlist 生产条目尚未裁决；本轮代码没有把它实现。
- **fix**：
  - 新增空表默认拒绝的 `internal/redirecttrust`，键至少包含 `scope/source_id/logical_host/kind`；官方跨 Origin 必须命中条目才放行。
  - 条目规范化必须拒绝 IP 字面量（含 FakeIP 段）、userinfo、非 443 端口、非 HTTPS；空表/读表失败 fail closed。
  - 在 `applyRedirectPolicy` 官方分支调用 allowlist，而不是直接返回 `nil`。
- **test**：
  - `TestOfficialCrossOriginRedirectRequiresAllowlist`：`https://evil.example` 必须返回 `ErrPolicyMissing`/`redirect_target_untrusted`。
  - `TestRedirectTrustEmptyTableFailsClosed`。
  - `TestRedirectTrustKeyIsolation`：不同 `source_id`/`logical_host`/`kind` 不得互相命中。
  - `TestRedirectTrustRejectsFakeIPAndNon443`。

### B-P1-02 逐跳目标分类与 PolicySnapshot 写回不完整（R-03）

- **id**：`B-P1-02`
- **title**：`recheckRedirectPolicy` 只比较并丢弃解析结果；无 O/A/disabled/retired/B/C 分类，官方路径完全没有逐跳重检
- **file_line**：`internal/gateway/gateway.go:747`；`internal/gateway/gateway.go:772-788`
- **why**：
  - 候选源同 Origin 的每跳会调用 `ResolveTarget`，并比较 `EndpointID/EndpointGen/CredGen/CredGenKnown/PolicyGen/AllowPlainHTTP/SourceOrigin`；这部分是已实现的。
  - 但 `recheckRedirectPolicy` 解析出 `np` 后只做比较，成功时 `return nil`，**没有把 `np` 写回 context**；下一跳 `applyRedirectPolicy` 仍从 context 读首跳的 `p`。当前因字段必须相等而属于“失败关闭”，但“目标快照成为下一跳授权依据”并未成立。
  - 没有实现 R-03 要求的逐跳分类：O（初始官方 Origin）、A（同 Node 其他 enabled Endpoint）、disabled、retired、B/C、Unknown。官方路径只按 `sameOrigin` 分成 Registry/CDN 二元；候选路径把 disabled/retired 都退化为 `ErrPolicyMissing`，无法区分。
  - 官方路径在 `:716-735` 直接返回；`recheckRedirectPolicy` 内的官方分支 `:790-802` 实际不可达（调用点只有候选源 `:747`），即官方逐跳重解析/分类没有接线。
  - 影响：R-03 仍未闭合；未来若引入“同 Node 其他 Endpoint 可达”或按分类恢复初始官方凭据，当前实现没有安全的分类与快照传递基础。
- **fix**：
  - 抽出 `classifyRedirectTarget(ctx, from, to)`，返回 `{class, snapshot, error}`；`applyRedirectPolicy` 用返回的 snapshot 覆盖 context 后再放行。
  - 官方 O 类使用 initial official snapshot；disabled/retired 返回可区分错误；候选 A 类按冻结规则继续拒绝，除非 DEC 放宽。
  - 删除或接线 `:790-802` 的官方重检分支，避免“看起来有、实际不可达”。
- **test**：
  - `TestClassifyCandidateDisabledAndRetiredDistinct`。
  - `TestOfficialRedirectUsesInitialSnapshot`。
  - `TestRedirectPolicyWritesResolvedSnapshotForNextHop`。
  - 保留 `TestGW02_CandidateSameOriginBindsTargetSnapshot` 与 `TestGW02_CandidateCrossOriginRedirectRejected`。

### B-P1-03 没有不可变 RegistryRequestIdentity / initialOfficialSnapshot（R-07/R-13）

- **id**：`B-P1-03`
- **title**：重定向身份由可变 `PolicySnapshot` 与当前 Host 临时推导，缺 initial official origin，回到初始官方 Origin 会被当作 CDN 且不恢复凭据
- **file_line**：`internal/gateway/gateway.go:701`；`internal/gateway/gateway.go:894-906`；`internal/gateway/gateway.go:790-802`
- **why**：
  - `applyRedirectPolicy` 每跳从 `r.Context()` 取 `PolicySnapshot`；`withRegistryPolicy` 只构造 `NewOfficialIdentity(host)` / `NewCandidateIdentity(sourceID, host)`，身份里没有初始官方完整 Origin，也没有不可变 `RegistryRequestIdentity`。
  - `PolicySnapshot` 没有 `OfficialOrigin`/`InitialOfficialSnapshot` 字段；官方重定向一旦离开初始 Origin，就永久按 CDN/no-reauth 处理。若后续跳回初始官方 Origin，代码不会识别为 O 类，也不会恢复初始快照与凭据。
  - 这使 allowlist 的键、审计归因和“初始官方 Origin”边界都缺少稳定事实源；对应 R-07 `OPEN_G2`、R-13 `OPEN_G2`。
  - 当前不会直接泄露候选源凭据（候选跨 Origin 在 `:740-743` 被拒绝，官方跨 Origin 清头），所以不是 P0；但它是 R-07/R-13 未闭合的实质缺口。
- **fix**：
  - 在 `withRegistryPolicy` 首次解析时构造并写入不可变 `RegistryRequestIdentity`（scope、source_id、logical_host、initial official origin），后续只读身份，不再从 Host 推导。
  - 增加 `initialOfficialSnapshot`；O 类恢复该快照并清除 no-reauth。
  - allowlist 查表使用身份中的稳定键，不使用当前跳的 `toEP` 临时值。
- **test**：
  - `TestRegistryRequestIdentityInvariants`：重定向链中身份字段不变。
  - `TestOfficialRedirectRestoresInitialSnapshot`：离开再回到初始官方 Origin 时恢复 O 类与初始快照。
  - `TestApplyRedirectPolicyMissingIdentityFailsClosed`。

---

## 4. P2 findings

### B-P2-01 A2 `authSnapshot` 仍从 context 读策略，未显式传策略（latent）

- **id**：`B-P2-01`
- **title**：`AuthorizeCredential` 仍依赖 context 中的 PolicySnapshot；缺 `CredentialTargetHost` 显式参数
- **file_line**：`internal/gateway/registryprivate.go:372`；`internal/gateway/registryprivate.go:389`；`internal/gateway/registryprivate.go:397`
- **why**：
  - `authSnapshot` 第一次调用 `v2auth.AuthorizeCredential(ctx, snap)`，第二次调用 `AuthorizeCredential(ctx2, snap2)`；策略来自 `PolicyFromContext`，而不是函数参数。
  - 为让第二次读取新策略，代码构造 `ctx2 := v2auth.WithPolicy(ctx, p2)`；这是 workaround，不是显式策略契约。
  - `PolicySnapshot` 没有 `CredentialTargetHost`；凭据目标 Host 仍由调用方另行传入。
  - `TOKEN-GEN-RULING` 已明确 A2 不实施；且 `credential()` 在 `SourceID != 0` 时直接返回 `has=false`，候选源路径不可达，因此当前是 latent P2，不是现实可利用漏洞。
- **fix**：
  - 增加 `AuthorizeCredentialWithPolicy(ctx, snap, policy)` 或把 policy 作为显式参数传入；删除 `ctx2` hack。
  - 增加显式 `CredentialTargetHost`，在授权时校验凭据只发往该 Host。
  - 或在 DEC 中明确将 A2 标为“候选源路径启用前必须完成”的前置条件。
- **test**：
  - `TestAuthorizeCredentialUsesExplicitPolicy`：context 中放旧策略、显式传新策略，必须按新策略裁决。
  - `TestAuthorizeCredentialRejectsCredentialTargetHostMismatch`。
  - 现有 `TestTokenGen_*` 与 gateway auth 测试保持通过。

### B-P2-02 §5.9 完整配置代际未实现；Guard/Transport 仅 token key 字段

- **id**：`B-P2-02`
- **title**：只有 token cache key 绑定 `GuardGen/TransportGen`，没有完整的 GatewayRuntimeGeneration 切换模型
- **file_line**：`internal/gateway/gateway.go:271-272`；`internal/gateway/gateway.go:297-298`；`internal/gateway/registryauth.go:29-41`
- **why**：
  - `tokenKey` 已含 `GuardGen`/`TransportGen`，`registryAuthTransport` 持有这两个字段；这是 TOKEN-GEN M1 的已实现部分。
  - `tokenGen := tokenAssemblyGeneration.Add(1)` 是包级 `atomic.Uint64`；`guardGen` 与 `transportGen` 被赋同一个值，二者不是独立代际。
  - 没有 `GatewayRuntimeGeneration`、配置快照原子切换、切换线性化点、旧连接池关闭/排空、失败回滚、`negCache` 代际。
  - 当前没有热切换入口，且 token cache 是 per-Gateway，所以是 latent P2；但台账 R-08/R-09/R-11 仍 `OPEN_G2`，R-10 `PARTIAL_PENDING_REVIEW`，不能视为完整代际模型。
- **fix**：
  - 实现完整 `GatewayRuntimeGeneration` 或由 DEC 明确“本版本不做热切换”，并把 `tokenAssemblyGeneration` 重命名为装配代际、文档化其边界。
  - 若未来支持热切换，`negCache` 也必须带代际，切换时关闭/排空旧 Transport 与旧连接池，失败回滚到旧代际。
- **test**：
  - `TestTokenCacheNotReusedAcrossGuardGeneration`（注入不同代际）。
  - `TestTokenCacheNotReusedAcrossTransportGeneration`。
  - 若实现热切换：`TestRuntimeSwitchDrainsOldPoolAndRollsBack` + `-race` 并发切换测试。

### B-P2-03 Token Realm 策略层未拒绝 FakeIP 字面量（拨号层仍关闭）

- **id**：`B-P2-03`
- **title**：初始 Realm 与 Token Redirect 未在 URL/策略层拒绝 FakeIP literal，仅依赖 safehttp 拨号层
- **file_line**：`internal/v2auth/policy.go:132-146`；`internal/v2auth/identity.go:243-281`；`internal/safehttp/safehttp.go:61-69`
- **why**：
  - `PolicySnapshot.Allows` 对 Realm 只校验 scheme/Origin/白名单 Host，不拒绝 `198.18.0.0/15` 或 `fc00::/18` 字面量。
  - `RedirectPolicy` 对 Token/CDN 只校验 scheme、方法、跳数、userinfo，不拒绝 FakeIP 字面量，也不强制 443。
  - 拨号层 `safehttp` 在 `:61-69` 永久拒绝 FakeIP4/FakeIP6 段，且 Endpoint 准入 `CheckEndpointAdmission` 拒绝 FakeIP 字面量；因此当前**没有可用的 FakeIP Resolver/Dial 路径**，连接仍会失败关闭。
  - 但 `DEC-FIP-009` 明确要求“初始 Realm URL 拒绝 FakeIP literal”和“每次 Token Redirect 拒绝 FakeIP literal”；当前只做到拨号层，属防御纵深缺口，定为 P2。
- **fix**：
  - 在 `parseAllowedRealm`/`Allows` 和 `RedirectPolicy` 统一拒绝 FakeIP4/FakeIP6 字面量；Token/CDN 强制 443（或显式允许的端口）。
  - 保持 safehttp 拨号层拒绝作为第二道防线，不回退 FakeIP Transport。
- **test**：
  - `TestRealmAllowsRejectsFakeIPLiteral`。
  - `TestRedirectPolicyRejectsFakeIPTokenAndCDN`。
  - `TestTokenDialStillRejectsFakeIPWhenPolicyBypassed`（确认第二道防线）。

---

## 5. 逐项核验详情

### 5.1 redirect 逐跳授权

- 候选源：`applyRedirectPolicy` 在 `:740-743` 拒绝跨 Origin；同 Origin 在 `:747` 调用 `recheckRedirectPolicy`，`:772-788` 每跳 `ResolveTarget` 并比较快照。判定：**同 Origin 逐跳已实现**。
- 官方源：`:716-735` 仅按 `sameOrigin` 选择 Registry/CDN；无 allowlist、无逐跳 `Resolve`、无目标分类。判定：**部分/未闭合**。
- 官方重检函数 `:790-802` 不可达；调用点只有候选分支。判定：**死代码/未接线**。
- 无 O/A/disabled/retired/B/C 分类；disabled/retired 均表现为 `ErrPolicyMissing`。判定：**R-03 未闭合**。

### 5.2 跨 Endpoint 候选

- `StorePolicy.ResolveTarget`（`internal/store/policy.go:119-181`）以 `endpoint.FromURL(target).Origin()` 精确匹配 `source_endpoints.origin`，条件包含 `enabled=1` 且排除 `#retired-`；返回 `EndpointID/EndpointGen/PolicyGen/CredGen/AllowPlainHTTP/SourceOrigin/TLSServerName`。
- 候选源跨 Origin 在 gateway 层直接拒绝，不会回退 Node 摘要或其他 Endpoint。
- 当前没有实现“同 Node 其他 enabled Endpoint 可达”的放宽；这符合 `GW-02` 冻结规则。`REDIRECT-RULING` 的 D3 candidate A 跨 Origin 仍需所有者裁决，不能据此判通过，也不能据此判代码缺陷。
- 判定：**已实现（冻结口径）**；无 P0/P1 新增。

### 5.3 allowlist 运行时是否存在

- `rg` 全 `internal/` 搜索 `RedirectTrust|redirecttrust|redirect_trust|RedirectAllowlist|redirectAllowlist`：0 命中。
- `main.go` 中的 allowlist 是私有认证 Host allowlist（`quay.io`/`gcr.io`），不是 Redirect CDN allowlist；不能混用。
- 生产代码没有 allowlist 表、没有加载器、没有匹配函数、没有空表失败关闭。
- 判定：**未实现**；对应 P1 `B-P1-01`。

### 5.4 no-reauth 测试是否可能空转

- HEAD 的 `TestR02` 在 `PolicySnapshot` 中新增了 `Realms: []string{"https://auth.example"}`；这使 401 challenge 的 Realm 能通过 `PolicySnapshot.Allows`，从而让“取 Token”路径真实可达。
- 只读变异验证（在 `/opt/data/cache/scratch` 的临时副本中，不动仓库）：
  - 删除 `WithNoReauth(...)`、保留 `Realms` 后运行 `TestR02`：失败，`baseCalls=2`。
  - 说明该测试现在能捕获“no-reauth 标记缺失”的回归，**不是空转**。
- `TestR01` 覆盖 `applyRedirectPolicy` 对官方跨 Origin 的清 `Authorization`/`Cookie` 与 `IsNoReauth` 标记。
- 残余：两个测试是拆分单测，没有通过真实 `http.Client` 走完整 302 链；不构成当前 P1，建议后续补端到端测试。
- 判定：**非空转，已实现**。

### 5.5 Guard/Transport 代际

- `tokenKey` 字段：`SourceID/EndpointID/EndpointGen/Host/Realm/Service/Scope/CredGen/PolicyGen/GuardGen/TransportGen`。
- `gateway.New`：`tokenGen := tokenAssemblyGeneration.Add(1)`；`guardGen: tokenGen`、`transportGen: tokenGen`。
- 无完整 `GatewayRuntimeGeneration`，无热切换、旧连接池关闭、回滚、`negCache` 代际。
- 判定：**部分**；M1 已实现，R-08/R-09/R-11 仍 OPEN，R-10 PARTIAL；对应 P2 `B-P2-02`。

### 5.6 A2 `authSnapshot` 与 §5.9 residual

- A2：`authSnapshot` 仍 `AuthorizeCredential(ctx, snap)`；`p2` 通过 `WithPolicy(ctx, p2)` 注入；无显式 policy 参数、无 `CredentialTargetHost`。候选源 `credential()` 直接 `has=false`，路径不可达。
- §5.9：只有 token key 代际字段；无完整配置代际切换。
- 判定：**A2 未实现（latent P2）**；**§5.9 未实现（P2）**；对应 `B-P2-01`、`B-P2-02`。

### 5.7 FakeIP Resolver/Dial 是否仍关闭

- `internal/safehttp/safehttp.go:61-69`：`198.18.0.0/15`（FakeIP4）与 `fc00::/18`（FakeIP6）在 `extra` 中，无论 `AllowPrivate`/`AllowLoopback` 如何都拒绝。
- `internal/store/endpoints.go:166-179`：`CheckEndpointAdmission` 拒绝 FakeIP4/FakeIP6 字面量作为 Endpoint。
- 全仓 `.go` 搜索 `fakeip|fake-ip|fake_ip`：仅 safehttp 拒绝逻辑、测试、config 注释、discover 注释、store 准入；没有 FakeIP Resolver 生产实现，也没有 FakeIP Dial 放行路径。
- 策略层未显式拒绝字面量（P2 `B-P2-03`），但拨号层关闭，因此结论仍是 **Dial 保持关闭**。
- 判定：**已实现关闭**；无 P0/P1。

### 5.8 P1-B 活动/退役 Endpoint

- `endpoint_batch.go`：活动 SQL 排除 `#retired-`；`retiredEndpointIDs` 单独收集；GET 返回 `retired_endpoint_ids`；GET 活动集合原样 PUT 不 bump gen。
- 定向测试与全量 `internal/store` / `internal/api` 通过；`-race` 通过。
- 判定：**已实现**；未发现 P0/P1。

### 5.9 Trust/Pin

- 本轮重点中的 “Trust” 指 redirect trust/allowlist，已在 `B-P1-01` 覆盖。
- 台账 `TP-03`（Trust/Pin 取消信任后复用旧 pin）仍为 `OPEN_G2`；它不在本轮 Redirect/Token 重点内，本轮未将其作为新 finding 定级，也不因此判定 G2 通过。若需要 Trust/Pin 线独立复核，应由对应线处理。

---

## 6. 为什么不判 PASS

1. `R-06` allowlist 运行时不存在：官方跨 Origin 任意公网 HTTPS GET/HEAD 可出站。代码没有 allowlist，不能靠文档中的“待裁决”判通过。
2. `R-03` 逐跳分类不完整：官方路径无重检、无分类；候选路径虽有同 Origin 快照比较，但解析结果未写回，disabled/retired 不可区分。
3. `R-07/R-13` 无可变身份/初始官方快照：重定向身份由可变策略与当前 Host 推导，回初始官方 Origin 无法恢复 O 类。
4. 上述三项都是 P1；`P0=0` 只表示未发现可直接利用的凭据泄露/越权链，不表示 G2 可放行。

---

## 7. 证据限制

- 未使用真实网络、真实 DNS/TLS、真实 CDN 重定向链；所有结论来自当前 HEAD 代码、单元/集成测试与只读变异验证。
- 未读取 A/C 两线报告；未把文档声称当作通过依据。
- `go test ./...` 与定向 `-race` 已在当前 HEAD 实际执行并通过；未执行完整 `go test -race ./...`（全仓 race 未在本轮重跑），因此不宣称全仓 race 通过。
- 报告写入仓库外路径，仓库保持只读；`git status --porcelain` 为空。

---

## 8. 建议处置顺序

1. 先由所有者裁决 REDIRECT D1/D2/D3/D4；在裁决前，`B-P1-01` 保持空表/拒绝，不能以“生产没有 CDN 条目”放行。
2. 实现 `internal/redirecttrust` + `RegistryRequestIdentity` + `initialOfficialSnapshot`，并把 `recheckRedirectPolicy` 改成返回/写回目标快照。
3. 补 `TestOfficialCrossOriginRedirectRequiresAllowlist`、`TestOfficialRedirectRestoresInitialSnapshot`、`TestRegistryRequestIdentityInvariants`。
4. P2 项（A2、§5.9、FakeIP 策略层）可在候选源路径启用前或热切换实现前完成；当前不构成 P0。
