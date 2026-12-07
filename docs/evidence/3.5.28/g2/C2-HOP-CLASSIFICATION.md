# C2 逐跳分类与 snapshot 写回（3.5.28 G2）

- 代码提交：`fe62e21526eed44cef0243d9535bec9ff17e6ef1`
- 分支：`feat/3.5.28-g2`
- 范围：`R-03` 的逐跳分类、A 目标快照写回、O 初始官方快照恢复、disabled/retired/Unknown 失败关闭；官方跨 Origin 在 C2 仍按 `provisional legacy CDN (B)` 放行，不实现 allowlist。
- 明确不做：C3 的 allowlist、ASCII-only 规范化、空表/未命中拒绝、C/External 生产分类；不新增 Schema、配置、依赖，不改凭据/Realm/Token/SNI 语义。

## 1. 生产实现

### 1.1 Store 生命周期分类

`internal/store/policy.go` 新增 `ClassifyEndpointOrigin(ctx, sourceID, origin)`：

- 一次查询该 Node 全部 `source_endpoints` 行（上限 `MaxEndpointsPerNode = 16`），包含 `enabled=0` 与 `#retired-<gen>` tombstone。
- Go 侧先剥离 `#retired-` 后缀，再按 `Active > Disabled > Retired > Unknown` 判定；Active 优先于同 Origin 历史 tombstone。
- `sourceID<=0`、空 Origin、非法 Origin 均返回包裹 `v2auth.ErrPolicyMissing` 的错误；未登记 Origin 返回 `EndpointOriginUnknown`，由 Gateway 失败关闭。
- 未新增 SQL 表/列；只读查询，不调用 `Resolve`/`ResolveTarget`。

### 1.2 Gateway 分类器

新增 `internal/gateway/redirect_classify.go`：

- `classifyOfficialRedirect`：官方身份必须有效且 `SourceID==0`；目标完整 Origin 精确等于 `RegistryRequestIdentity.OfficialOrigin()` 才判 O，并从 context 读回 `InitialOfficialSnapshot`。非 O 官方目标返回 `legacy_cdn`，不接 allowlist。
- `classifyCandidateRedirect`：候选身份必须有效且与逐跳 `PolicySnapshot.SourceID` 一致；只接受同 Node 的 `Active` Endpoint。`Disabled`/`Retired`/`Unknown` 分别返回可区分错误并失败关闭，不调用 `ResolveTarget`、不写状态。
- `Active` 才调用 `ResolveTarget`，并校验分类结果与解析结果的 `EndpointID/EndpointGen` 一致；之后由 `sameEndpointPolicy` 保留原有 Endpoint/凭据/策略代次比较。

### 1.3 状态写回与多跳载体

`internal/v2auth/redirect_state.go` 扩展：

- `RedirectHopState` 增加 `Basis`、`NoReauth`、`Cleared`、`Policy`、`Snapshot`。
- O/A 状态必须同时带 `Policy` + `Snapshot`；B/C 状态必须 `NoReauth=true`、`Cleared=true`、带 `Basis`，且不得带认证策略或快照；Disabled/Retired 禁止写入状态。
- `WithRedirectHopState` 在写入请求本地状态的同时更新整条重定向链共享 holder；`PolicyFromContext` 在 Redirect 阶段以链上最新状态为唯一权威来源，B/C 不得回退父 context 的源策略。
- `withRegistryPolicy` 初始状态改为 `Initial + Policy + Snapshot`，不再只写空 stage。

`internal/gateway/gateway.go`：

- `applyRedirectPolicy` 按 `p.SourceID` 区分官方/候选，不再用首跳快照代表全部跳。
- 官方 O：恢复 `InitialOfficialSnapshot`，清零 no-reauth，不调用分类器/`ResolveTarget`。
- 官方非 O：保持现有 CDN 安全规则（HTTPS、GET/HEAD、跳数、认证与 Cookie 清理），写入 `legacy_cdn` 的 B 状态并记录 `matched_rule=legacy.cdn.official`。
- 候选跨 Origin：维持 GW-02 拒绝；只做只读生命周期分类用于 `target_class` 观测，不调用 `ResolveTarget`、不写 snapshot。
- 候选同 Origin：Active 才写回目标 `PolicySnapshot`；Disabled/Retired/Unknown fail closed。
- B/C 之后继续 CDN 多跳时，无策略仍按无认证语义继续，不把标准 CDN 第二跳误判为策略缺失。

### 1.4 读取方迁移

- `internal/gateway/registryprivate.go`：有 hop state 时先校验并执行 B/C 无认证短路；无 hop state 才保留旧 `IsNoReauth` 兼容路径。
- `internal/gateway/sni.go` 继续经 `PolicyFromContext` 读取，但该函数已优先从重定向链最新状态取策略；A 的 target `TLSServerName` 因此按跳生效。

## 2. 明确边界

- **D1**：C2 不实现空表/未命中拒绝，也不填任何 CDN allowlist。官方跨 Origin 仍是 provisional legacy CDN，属于 C3 前的过渡风险；`production.cloudfront.docker.com`、`pkg-containers.githubusercontent.com` 仅为取证线索，本批未加入任何允许清单。
- **D2**：未引入 IDNA 或任何隐式 Host 规范化；沿用现有 ASCII 检查与 `endpoint.ParseOrigin` 规范化。
- **D3**：GW-02 候选跨 Origin 拒绝规则未改。观测新增 `target_class` 与可选 `target_endpoint_id`；不记录 Token、凭据、请求头或签名 query。
- **D4**：C2 不实现 C3 的 allowlist/规范化/拒绝规则；C 类（真实 CDN 允许）留给 C3。
- **R-03 口径**：C2 覆盖 O/A/disabled/retired/Unknown 分类、A 快照写回、O 初始快照恢复及 B legacy 无认证状态；R-03 的 C 类 allowlist 语义随 C3。Finding 在独立复核通过前只能记 `FIXED_PENDING_REVIEW`，不得直接关闭。
- **R-06**：继续 `OPEN_G2`。

## 3. 具名测试

Store：

- `TestClassifyEndpointOriginLifecycleStates`
- `TestClassifyEndpointOriginUnknownAndScope`
- `TestClassifyEndpointOriginNodeIsolation`

Gateway：

- `TestClassifyRedirectTargetOfficialOriginWins`
- `TestClassifyRedirectTargetOfficialNonOriginRemainsLegacyCDN`
- `TestClassifyRedirectTargetCandidateActiveBindsTargetSnapshot`
- `TestClassifyRedirectTargetDisabledAndRetired`
- `TestClassifyRedirectTargetUnknownFailsClosed`
- `TestOfficialLegacyCDNChainContinuesWithoutPolicy`
- `TestRedirectChainHolderSurvivesNextHop`
- `TestGW02_CandidateCrossOriginRedirectRejected`
- `TestGW02_CandidateSameOriginBindsTargetSnapshot`
- `TestR01_OfficialCrossOriginRedirectStripsAndMarksNoReauth`
- `TestR02_NoReauthSkipsTokenFetch`
- `TestD3CandidateSameOriginNotCrossOriginDenied`
- `TestD3CrossOriginDenialWithoutAuthorityDoesNotFallback`

v2auth：

- `TestRedirectHopStateValidationAndRoundTrip`

具名测试日志：`logs/c2-named-tests.log`，17/17 PASS、0 FAIL，SHA-256 `ebf53df83d80f2599214b6899e23b6d9ee00ee81d6ffa184cfb7df89725caa11`。完整门禁：`logs/c2-gate.log`，6 项 `EXIT: 0`、0 FAIL，SHA-256 `585bbab527737fde27f8c4038db10001f3af353468d3418bba03348772797427`。

## 4. 回滚

整块回退 `internal/gateway/redirect_classify.go`、`internal/gateway/redirect_c2_test.go`、`internal/store/classify_origin_test.go`，还原 `gateway.go` 的 `applyRedirectPolicy`/初始 hop 状态、`store/policy.go` 的 `ClassifyEndpointOrigin`、`v2auth/redirect_state.go`/`policy.go` 的 hop 载体与读取逻辑，以及四处 C1 测试夹具修改。不得只回退单个分支，避免 O/A 与 B 状态半迁移。
