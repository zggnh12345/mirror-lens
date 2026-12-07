# REVIEW-G3C-B — Gateway / Redirect / Token / Trust 独立复核（B 线）

- 复核编号：`REVIEW-G3C-B`
- 仓库：`/opt/data/cache/scratch/3.5.27-impl`
- 分支：`feat/3.5.28-g2`
- 被审 HEAD：`7b5f5d03cfa55a42df011e1be7dcc9fb522dc404`（代码提交 `40b838a3e6f061971636b0307d7d2f21bab49593`）
- 复核方式：只读；未修改仓库、未提交、未切换分支；未读取 A/C 两线报告。
- 结论：**CHANGES_REQUIRED**；`P0 = 0`，`P1 = 3`，`P2 = 3`。
- 定级说明：上一轮 B-P1 三项在 40b838a 上仍全部存在；`REDIRECT-RULING` 的 D1–D4 仍为 **BLOCKED**，本报告不把决策阻塞写成 PASS，也不把文档中的“待裁决”当成已实现。

---

## 1. 结论摘要

| 重点项 | 当前状态 | 关键证据 |
|---|---|---|
| 官方跨 Origin allowlist | **仍未实现（P1）** | `gateway.go:716-735` 官方分支直接按 CDN 放行；全仓无 `redirecttrust/RedirectTrust/redirectAllowlist/redirect_trust` 生产符号；`TestR01` 明确断言 `https://cdn.example` 放行 |
| 逐跳分类 / snapshot 写回 | **仍未实现（P1）** | `recheckRedirectPolicy` 仅候选源调用（`gateway.go:747`）；解析出的 `np` 被丢弃（`:778-788`）；官方分支 `:790-802` 仍不可达；无 O/A/disabled/retired/B/C 分类 |
| RegistryRequestIdentity / R-07 / R-13 | **仍未实现（P1）** | 无 `RegistryRequestIdentity`、`InitialOfficialSnapshot`、`OfficialOrigin` 类型或字段；身份仍在 `gateway.go:896-906` 由当前 Host 临时构造；`PolicySnapshot`（`policy.go:23-46`）无初始官方 Origin |
| Guard/Transport 代际 | **部分（P2）** | `tokenKey` 含 `GuardGen/TransportGen`；但 `gateway.go:272,297-298` 把同一个 `tokenGen` 同时写入两字段，无独立代际；无完整 §5.9 运行时切换 |
| A2 `authSnapshot` residual | **未实现（P2，latent）** | `registryprivate.go:372,389,397` 仍从 context 读策略并构造 `ctx2`；`PolicySnapshot` 无 `CredentialTargetHost`；候选源 `credential()` 仍直接 `has=false` |
| §5.9 完整配置代际 | **未实现（P2）** | 无 `GatewayRuntimeGeneration`、原子切换、旧连接池关闭/回滚、`negCache` 代际 |
| FakeIP Resolver/Dial | **仍关闭（无 P0/P1）** | `safehttp.go:68-69` 永久拒绝 FakeIP4/FakeIP6；Endpoint 准入拒绝 FakeIP 字面量；无 FakeIP Resolver/Dial 生产路径 |
| Trust/Pin（TP-03） | **未关闭，未在本次定级** | 台账仍 `OPEN_G2`；`trusted.go:156-163` 已对 Host 不一致清空旧 IP 并置 `needs_reconfirmation`，但本轮不以它作为放行依据 |

> 说明：本表按 `40b838a` 的实际代码与实跑测试判定；不采信 `G2-ACCEPTANCE` 或任务书中的“已修复”措辞。

---

## 2. 基线、只读与门禁证据

### 2.1 仓库状态

```text
HEAD=7b5f5d03cfa55a42df011e1be7dcc9fb522dc404
BRANCH=feat/3.5.28-g2
CODE=40b838a3e6f061971636b0307d7d2f21bab49593
git status --porcelain: 0 行
gofmt -l .: 0 行
go vet ./internal/gateway ./internal/v2auth: 通过（exit 0）
```

### 2.2 与上一轮 B 报告基线的差异

`eff52416..HEAD` 的生产代码差异只有 `internal/api/endpoints.go`、`internal/store/endpoints.go`（Endpoint 活动/退役），`internal/gateway` 与 `internal/v2auth` 生产代码 **零差异**。因此上一轮 `REVIEW-G3B-B` 的三项 P1 不会因后续提交自动消失；本轮仍逐项重新读码确认。

### 2.3 测试实跑（当前 HEAD）

- `go test ./internal/v2auth ./internal/gateway -count=1`：两包均 `ok`，exit 0。
- 既有测试通过并不能覆盖本报告的 P1：`TestR01_OfficialCrossOriginRedirectStripsAndMarksNoReauth` 正是“无 allowlist 也放行 `https://cdn.example`”的固化证据。
- 未运行真实 DNS/TLS/CDN 链路；结论来自当前代码、既有测试与只读静态核验。

---

## 3. P1 findings

### G3C-B-P1-01 官方跨 Origin 重定向仍无运行时 allowlist（原 B-P1-01 未修）

- **id**：`G3C-B-P1-01`
- **title**：官方直连跨 Origin 只做 CDN 语义清理，未按 `(scope, source_id, logical_host, kind)` 查空表默认拒绝的 allowlist
- **file_line**：`internal/gateway/gateway.go:716-735`；`internal/v2auth/identity.go:274-281`
- **why**：
  - `applyRedirectPolicy` 在 `p.SourceID == 0` 时，只要 `!sameOrigin` 就令 `kind = RedirectCDN`，随后 `RedirectPolicy` 只校验跳数、方法 GET/HEAD、目标 HTTPS、无 userinfo/降级，然后 `return nil`。
  - 官方分支没有任何 allowlist 读取、匹配或空表失败关闭；全仓 `internal/` 检索 `RedirectTrust|redirecttrust|redirect_trust|RedirectAllowlist|redirectAllowlist` 为 0 命中。
  - `TestR01`（`internal/gateway/g2_redirect_test.go:81-99`）直接把 `https://cdn.example/blob` 作为官方跨 Origin 目标并断言“应放行”，说明当前行为是任意公网 HTTPS GET/HEAD 均可出站，仅清 Authorization/Cookie 和打 no-reauth 标记。
  - 该缺口仍对应台账 `R-06 OPEN_G2`；`REDIRECT-RULING` 明确 D1 生产条目待所有者裁决，代码没有实现空表 fail-closed。
- **fix**：
  - 新增 `internal/redirecttrust`（或等价）空表默认拒绝的运行时结构，键至少含 `scope/source_id/logical_host/kind`；在官方跨 Origin 分支命中后才放行。
  - 规范化拒绝 IP 字面量（含 FakeIP 段）、userinfo、非 443 端口、非 HTTPS；读表失败/空表 fail closed。
  - 在 D1 裁决前保持拒绝，不得为通过测试虚构 CDN 条目。
- **test**：
  - `TestOfficialCrossOriginRedirectRequiresAllowlist`：`https://evil.example` 必须返回 `ErrPolicyMissing`/`redirect_target_untrusted`。
  - `TestRedirectTrustEmptyTableFailsClosed`。
  - `TestRedirectTrustKeyIsolation`：不同 `source_id`/`logical_host`/`kind` 不得互相命中。
  - `TestRedirectTrustRejectsFakeIPAndNon443`。
  - 修正 `TestR01`：官方跨 Origin 在 allowlist 未命中时应失败，而不是断言放行。

### G3C-B-P1-02 逐跳分类与 PolicySnapshot 写回仍不完整（原 B-P1-02 未修）

- **id**：`G3C-B-P1-02`
- **title**：无 O/A/disabled/retired/B/C 分类；候选源解析结果被丢弃，官方路径完全不重检
- **file_line**：`internal/gateway/gateway.go:747`；`internal/gateway/gateway.go:753-803`（尤其 `:788`、`:790-802`）
- **why**：
  - `recheckRedirectPolicy` 的唯一生产调用点是候选源同 Origin 分支 `:747`；官方分支 `:716-735` 已在调用前 `return nil`，因此 `:790-802` 的官方重解析分支仍不可达（死代码）。
  - 候选源路径虽然每跳调用 `ResolveTarget` 并比较 `EndpointID/EndpointGen/CredGen/CredGenKnown/PolicyGen/AllowPlainHTTP/SourceOrigin`，但比较成功后直接 `return nil`（`:778-788`），没有把 `np` 写回 context；下一跳仍读取首跳 `p`。当前字段全等使行为“失败关闭”，但“目标快照成为下一跳授权依据”并未成立。
  - 没有 R-03 要求的逐跳分类：官方只按 `sameOrigin` 二分 Registry/CDN；候选把 disabled/retired 一律退化为 `ErrPolicyMissing`，无法区分；不存在 B/C/Unknown 分类。
  - 该缺口仍对应台账 `R-03 OPEN_G2`；`REDIRECT-RULING` D4 明确完整 hop state 需单独 DEC，当前未实施。
- **fix**：
  - 抽出 `classifyRedirectTarget(ctx, from, to)` 返回 `{class, snapshot, error}`；放行前用返回 snapshot 覆盖 context（例如 `*r = *r.WithContext(v2auth.WithPolicy(...))`）。
  - 官方 O 类使用 initial official snapshot；disabled/retired 返回可区分错误；A 类按冻结口径继续拒绝，除非所有者放宽 D3。
  - 接线或删除 `:790-802`，消除不可达分支。
- **test**：
  - `TestClassifyCandidateDisabledAndRetiredDistinct`。
  - `TestOfficialRedirectUsesInitialSnapshot`。
  - `TestRedirectPolicyWritesResolvedSnapshotForNextHop`（断言下一跳 `PolicyFromContext` 已是目标快照）。
  - 保留并强化 `TestGW02_CandidateSameOriginBindsTargetSnapshot`、`TestGW02_CandidateCrossOriginRedirectRejected`。

### G3C-B-P1-03 仍无不可变 RegistryRequestIdentity / initialOfficialSnapshot（原 B-P1-03 未修）

- **id**：`G3C-B-P1-03`
- **title**：重定向身份由可变 `PolicySnapshot` 与当前 Host 临时推导，回初始官方 Origin 无法恢复 O 类与凭据
- **file_line**：`internal/gateway/gateway.go:810-906`（`:896-906`）；`internal/v2auth/policy.go:23-46`；`internal/gateway/gateway.go:790-802`
- **why**：
  - 全仓无 `RegistryRequestIdentity`/`InitialOfficialSnapshot`/`OfficialOrigin` 生产符号或字段；`withRegistryPolicy` 只在首次解析时 `NewOfficialIdentity(host)` 或 `NewCandidateIdentity(sourceID, host)`，身份只含 kind/host/sourceID，不含完整初始官方 Origin。
  - `PolicySnapshot` 没有初始官方 Origin 或初始快照；官方重定向离开初始 Origin 后永久按 CDN/no-reauth 处理。若后续跳回初始官方 Origin，代码不会识别为 O 类，也不会恢复初始快照与凭据。
  - allowlist 键、审计归因和“初始官方 Origin”边界缺少稳定事实源；对应 `R-07 OPEN_G2`、`R-13 OPEN_G2`。
  - 当前不直接泄露候选凭据（候选跨 Origin 被拒，官方跨 Origin 清头），故非 P0；但 R-07/R-13 实质未闭合。
- **fix**：
  - 在首次解析时构造并写入不可变 `RegistryRequestIdentity`（scope、source_id、logical_host、initial official origin），后续只读，不再从当前 Host 推导。
  - 增加 `initialOfficialSnapshot`；O 类恢复该快照并清除 no-reauth。
  - allowlist 查表使用身份中的稳定键，不用当前跳 `toEP` 临时值。
- **test**：
  - `TestRegistryRequestIdentityInvariants`：整条重定向链身份字段不变。
  - `TestOfficialRedirectRestoresInitialSnapshot`：离开再回到初始官方 Origin 时恢复 O 类与初始快照。
  - `TestApplyRedirectPolicyMissingIdentityFailsClosed`。
  - `TestRedirectAllowlistUsesStableIdentityKey`。

---

## 4. P2 findings

### G3C-B-P2-01 A2 `authSnapshot` 仍依赖 context 策略，缺 `CredentialTargetHost`（沿用 B-P2-01）

- **id**：`G3C-B-P2-01`
- **title**：`AuthorizeCredential` 仍从 context 读 `PolicySnapshot`，无显式策略参数与凭据目标 Host 契约
- **file_line**：`internal/gateway/registryprivate.go:367-403`（`:372`、`:389`、`:397`）；`internal/v2auth/identity.go:110-121`；`internal/v2auth/policy.go:23-46`
- **why**：
  - 第一次 `AuthorizeCredential(ctx, snap)` 与第二次 `AuthorizeCredential(ctx2, snap2)` 均从 `PolicyFromContext` 取策略；`ctx2 := v2auth.WithPolicy(ctx, p2)` 是 workaround，不是显式参数契约。
  - `PolicySnapshot` 无 `CredentialTargetHost`；目标 Host 仍由调用方另传，授权函数本身不校验“凭据只发往该 Host”。
  - 候选源 `credential()` 在 `SourceID != 0` 时直接 `has=false`，路径当前不可达，故为 latent P2，不是现实可利用漏洞；但 TOKEN-GEN-RULING 已明确 A2 未实施。
- **fix**：
  - 增加 `AuthorizeCredentialWithPolicy(ctx, snap, policy)` 或把 policy 作为显式参数，删除 `ctx2` hack。
  - 增加显式 `CredentialTargetHost`，在授权时校验 Host 一致。
  - 或在 DEC 中把 A2 标为候选源路径启用前必须完成的前置条件。
- **test**：
  - `TestAuthorizeCredentialUsesExplicitPolicy`：context 放旧策略、显式传新策略，必须按新策略裁决。
  - `TestAuthorizeCredentialRejectsCredentialTargetHostMismatch`。
  - 现有 `TestTokenGen_*` 与 gateway auth 测试保持通过。

### G3C-B-P2-02 §5.9 完整配置代际未实现；Guard/Transport 仅共享一个装配代次（沿用 B-P2-02）

- **id**：`G3C-B-P2-02`
- **title**：只有 token cache key 绑定 GuardGen/TransportGen，没有 `GatewayRuntimeGeneration` 与独立代际切换模型
- **file_line**：`internal/gateway/gateway.go:181-183`；`internal/gateway/gateway.go:272`；`internal/gateway/gateway.go:297-298`；`internal/gateway/registryprivate.go:70-136`
- **why**：
  - `tokenAssemblyGeneration.Add(1)` 的结果被同时赋给 `guardGen` 与 `transportGen`，二者不是独立代际；`tokenKey` 含两字段只保证不同 `Gateway.New` 实例不串缓存。
  - 无 `GatewayRuntimeGeneration`、配置快照原子切换、切换线性化点、旧连接池关闭/排空、失败回滚；`negCache` 没有代际字段。
  - 当前没有热切换入口且 token cache 为 per-Gateway，故为 latent P2；但台账 R-08/R-09/R-10/R-11 仍为 `PARTIAL_PENDING_REVIEW`，不能视为完整代际模型。
- **fix**：
  - 实现完整 `GatewayRuntimeGeneration`，或在 DEC 中明确“本版本不做热切换”，并把 `tokenAssemblyGeneration` 文档化为装配代际边界。
  - 若支持热切换：`negCache` 带代际，切换时关闭/排空旧 Transport 与连接池，失败回滚旧代际。
- **test**：
  - `TestTokenCacheNotReusedAcrossGuardGeneration`。
  - `TestTokenCacheNotReusedAcrossTransportGeneration`。
  - 若实现热切换：`TestRuntimeSwitchDrainsOldPoolAndRollsBack` + `-race` 并发切换测试。

### G3C-B-P2-03 策略层仍未拒绝 FakeIP 字面量（拨号层仍关闭，沿用 B-P2-03）

- **id**：`G3C-B-P2-03`
- **title**：初始 Realm 与 Token/CDN Redirect 未在 URL/策略层拒绝 FakeIP literal，仅依赖 safehttp 拨号层
- **file_line**：`internal/v2auth/policy.go:101-148`；`internal/v2auth/identity.go:240-286`；`internal/safehttp/safehttp.go:68-69`
- **why**：
  - `PolicySnapshot.Allows` 对 Realm 只校验 scheme/Origin/白名单 Host，不拒绝 `198.18.0.0/15` 或 `fc00::/18` 字面量。
  - `RedirectPolicy` 对 Token/CDN 只校验 scheme、方法、跳数、userinfo，不拒绝 FakeIP 字面量，也不强制 443。
  - safehttp 拨号层仍在 `extra` 中永久拒绝 FakeIP4/FakeIP6，Endpoint 准入也拒绝 FakeIP 字面量，因此当前没有可用的 FakeIP Resolver/Dial 生产路径；但 DEC-FIP-009 要求的策略层拒绝未实现，属防御纵深缺口。
- **fix**：
  - 在 `parseAllowedRealm`/`Allows` 与 `RedirectPolicy` 统一拒绝 FakeIP4/FakeIP6 字面量；Token/CDN 强制 443 或显式端口白名单。
  - 保持 safehttp 拨号层拒绝作为第二道防线。
- **test**：
  - `TestRealmAllowsRejectsFakeIPLiteral`。
  - `TestRedirectPolicyRejectsFakeIPTokenAndCDN`。
  - `TestTokenDialStillRejectsFakeIPWhenPolicyBypassed`。

---

## 5. 逐项核验详情

### 5.1 官方跨 Origin allowlist

- 代码：`gateway.go:716-735`，`kind` 只由 `sameOrigin` 决定，随后 `RedirectPolicy` 返回 `StripAuth=true, RecheckPolicy=false`，函数直接 `return nil`；无 allowlist 参数、无配置键、无表结构。
- 测试：`g2_redirect_test.go:81-99` 明确把 `https://cdn.example` 当合法官方目标。
- 结论：**仍未实现**；`R-06 OPEN_G2`。

### 5.2 逐跳分类 / snapshot 写回

- 候选：`:740-747` 跨 Origin 拒绝；同 Origin 调 `recheckRedirectPolicy`；`:772-788` `ResolveTarget` 后比较字段，成功 `return nil`，**未写回**。
- 官方：`:716-735` 不调用 `recheck`；`recheck` 内 `:790-802` 官方块无生产调用者，仍不可达。
- 分类：无 O/A/disabled/retired/B/C 枚举；disabled/retired 均表现 `ErrPolicyMissing`。
- 结论：**逐跳绑定仍不完整**；`R-03 OPEN_G2`。

### 5.3 RegistryRequestIdentity / R-07 / R-13

- 全仓检索 `RegistryRequestIdentity|InitialOfficialSnapshot|OfficialOrigin`：0 命中。
- `PolicySnapshot` 字段只有 SourceID/EndpointID/EndpointGen/LogicalHost/PolicyGen/CredGen/CredGenKnown/Official/AllowSameHost/Scheme/Realms/AllowPlainHTTP/SourceOrigin/TLSServerName，无初始官方 Origin。
- `withRegistryPolicy` 末尾 `WithIdentity(WithPolicy(ctx, p), id)` 写入的是当前解析结果；重定向链上无不可变身份。
- 结论：**仍未实现**；`R-07/R-13 OPEN_G2`。

### 5.4 Guard/Transport 代际

- `tokenKey` 含 `GuardGen`/`TransportGen`；`gateway.New` 用同一个 `tokenGen` 填两字段。
- `tokenAssemblyGeneration` 是包级 `atomic.Uint64`，只随 `New` 递增；无独立 Guard/Transport 代次，无热切换。
- 结论：**部分实现**；对应 P2 `G3C-B-P2-02`。

### 5.5 A2 / §5.9 residual

- A2：`authSnapshot` 仍 `AuthorizeCredential(ctx, snap)` + `ctx2` 注入；`PolicySnapshot` 无 `CredentialTargetHost`；候选源不可达。
- §5.9：无 `GatewayRuntimeGeneration`、无原子配置快照、无旧池关闭/回滚、无 `negCache` 代际。
- 结论：**A2 latent P2、§5.9 P2**；对应 `G3C-B-P2-01`、`G3C-B-P2-02`。

### 5.6 Trust/Pin（旁证，不定级）

- `internal/store/trusted.go:156-163`：重新勾选时若历史 `pin_host` 与当前来源 Host 不同，会置 `pin_state='needs_reconfirmation'` 并清空 `pin_ipv4/pin_ipv6`；`pinUsable` 对 `needs_reconfirmation` fail closed。
- 台账 TP-03 仍 `OPEN_G2`；本轮未将其作为新 finding 定级，也不因该局部改进判定 Trust/Pin 线通过。

### 5.7 FakeIP Resolver/Dial

- `safehttp.go:61-79` 的 `extra` 含 `198.18.0.0/15`、`fc00::/18`，无论放宽开关如何都拒绝。
- 全仓无 FakeIP Resolver 生产实现；Endpoint 准入拒绝 FakeIP 字面量。
- 结论：**Dial 仍关闭**；策略层缺失记 P2 `G3C-B-P2-03`，不升 P0。

---

## 6. 为什么不是 PASS

1. 官方跨 Origin 仍无 allowlist，代码和既有测试都证明 `https://cdn.example` 可直接放行；R-06 未闭合。
2. 官方路径没有逐跳重检/分类，候选路径的目标快照没有写回；R-03 未闭合。
3. 无可变请求身份与初始官方快照，回初始官方 Origin 无法恢复 O 类；R-07/R-13 未闭合。
4. 上述三项均为 P1；`P0=0` 只表示未发现可直接利用的凭据泄露/越权链，不表示 G2 可放行。
5. `REDIRECT-RULING` 的 D1–D4 仍是 BLOCKED；在所有者裁决前不能以“待裁决/生产无条目”判通过。

---

## 7. 证据限制

- 未使用真实网络、真实 DNS/TLS、真实 CDN 重定向链；结论来自当前 HEAD 代码、既有单元/集成测试与只读静态核验。
- 未读取 A/C 两线报告；未把文档声称当作通过依据。
- 已实跑 `go test ./internal/v2auth ./internal/gateway -count=1`（均 ok）、`gofmt -l .`（0 行）、`go vet ./internal/gateway ./internal/v2auth`（通过）；未宣称全仓 `-race` 在本轮重跑。
- 报告写入仓库外路径，仓库保持只读；`git status --porcelain` 为空。

---

## 8. 建议处置顺序

1. 先由所有者裁决 REDIRECT D1/D2/D3/D4；裁决前 allowlist 必须保持空表 fail-closed，不得为了通过测试放行。
2. 实现 `internal/redirecttrust` + `RegistryRequestIdentity` + `initialOfficialSnapshot`，并把 `recheckRedirectPolicy` 改为返回/写回目标快照。
3. 补 `TestOfficialCrossOriginRedirectRequiresAllowlist`、`TestOfficialRedirectRestoresInitialSnapshot`、`TestRegistryRequestIdentityInvariants`，并修正 `TestR01` 的放行断言。
4. P2（A2、§5.9、FakeIP 策略层）可在候选源路径启用前或热切换实现前完成；当前不构成 P0。
