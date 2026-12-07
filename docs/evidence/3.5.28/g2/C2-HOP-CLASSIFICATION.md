# C2 逐跳分类与 snapshot 写回（3.5.28 G2）

- 代码提交：`fe62e21526eed44cef0243d9535bec9ff17e6ef1`（C2 初始实施）
- 最终代码/测试：`e2789f655d8ef466ca41d01f8819953bca5075af`（第二轮 `R2-P1-01` 修复；第三轮两路独立复核 `PASS`，`R-03` 在 C2 范围转 `CLOSED`）
- 复核修复提交：`91573b7e1844886430e4d659648aae2663412d65`（首轮修复基线，关闭首轮两路复核的 P1/P2 证据缺口）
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
- **R-03 口径**：C2 覆盖 O/A/disabled/retired/Unknown 分类、A 快照写回、O 初始快照恢复及 B legacy 无认证状态；C/External allowlist 属 `R-06`/C3，不属于 R-03 关闭范围。R-03 仅在 C2 范围关闭，且必须在独立复核通过并绑定最终 SHA 后。
- **R-06**：继续 `OPEN_G2`。
- **关闭范围裁决**：首轮两路复核建议拆分 R-03a/R-03b。按所有者已生效的 D3/D4 裁决，不再新增 Finding ID：R-03 的验收语义已排除“违反 GW-02 的跨 Origin 可达性”，其关闭范围为 C2 的逐跳分类/写回/拒绝路径；C/External allowlist 明确留在 R-06/C3。第二轮独立复核须对这一范围逐项判定，不得把 R-03 整体扩张到 C3。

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
- `TestOfficialBackToOriginStripsHeaders`
- `TestRegistryAuthTransportHopStateNoReauthSkipsTokenFetch`
- `TestRedirectHopStateRejectsInvalidNoReauthCombinations`
- `TestD3CandidateCrossOriginDenialObservation`（复核后纳入具名日志）

具名测试日志：`logs/c2-r2-named-tests.log`，21/21 PASS、0 FAIL，SHA-256 `27d742f17d66d10db6fb28a66c034f4b57c7cd8ea87cc4050d9cdfdc76a528fe`。完整门禁：`logs/c2-r2-gate.log`（SHA-256 `0ec2dc63d0d1c5d6fe12c2b9afcd0ad57a5e1844c882d656581e770ee3a7b47f`，6 项 EXIT 0、0 FAIL）。首轮日志 `logs/c2-named-tests.log`（17/17）与 `logs/c2-gate.log` 保留为 `fe62e21` 时点原始证据，不覆盖。

## 3.1 首轮独立复核修复（`91573b7`）

首轮两路独立复核 P0=0；安全/契约 P2=4，证据/验收 P1=2/P2=4。报告归档 `c2-review/REVIEW-C2-SECURITY-R1.md`（SHA-256 `ba73fffdc7399c3132dde61ca9ecc62afccd429f34a1e2d5aabbc57564902197`）与 `c2-review/REVIEW-C2-EVIDENCE-R1.md`（SHA-256 `6aa9c40d13b7996ac376aa2c985fd7634686ed7136889dc3846996d504b10e33`）。逐项处置：

- `SEC-C2-01`：O 跳不再丢弃 `RedirectPolicy` 决策；按 `StripAuth`/`!sameOrigin` 清除 `Authorization`/`Cookie`，新增 `TestOfficialBackToOriginStripsHeaders`。
- `SEC-C2-02` / 证据 P1-02：新增 `TestRegistryAuthTransportHopStateNoReauthSkipsTokenFetch`，直接覆盖 hop-state no-reauth 主路径（一次透传、不取 Token、不写缓存、清认证头/Cookie）；`TestR02_NoReauthSkipsTokenFetch` 保留为旧兼容分支回归。
- `SEC-C2-03`：D3 跨 Origin 拒绝测试改用带生命周期分类的 resolver，断言 `target_class=active`、`target_endpoint_id=9`，并纳入具名日志。
- `SEC-C2-04`：为 `recheckRedirectPolicy`/`isBlobPlan` 加明确非生产路径注释，禁止把旧 Node 级 `Resolve` 回退当 C2 生产路径。
- 证据 P1-01：链载体测试改用首跳前保存的初始 context，真实模拟标准库重定向，不再用上一跳被修改后的本地 context。
- 证据 P2-01：`TestClassifyRedirectTargetOfficialOriginWins` 让初始快照与当前 ctx policy 的 `CredGen`/`Realms` 明显不同并断言读回初始快照。
- 证据 P2-02：`G2-FINDINGS-MATRIX.md` 六个 `CLOSED` 行补齐第 9 列状态单元格。
- 证据 P2-03：验收文档 `R-04` 改为 `PARTIAL_PENDING_REVIEW`、`R-06` 为 `OPEN_G2`。
- 证据 P2-04：`C2-HOP-CLASSIFICATION.md` 与矩阵明确 C/External allowlist 属 `R-06`/C3，不属于 R-03 关闭范围。
- 新增 `TestRedirectHopStateRejectsInvalidNoReauthCombinations` 覆盖 B/C 非法组合的 `Validate()` 拒绝。

## 3.2 第二轮独立复核修复（`e2789f6`）

第二轮安全/契约复核 `PASS`（P0=0/P1=0/P2=0，报告 `c2-review/REVIEW-C2-SECURITY-R2.md`，SHA-256 `adde97dce6749654c010cfe34efbc6afad9f9264d90250163312de131f5e7844`）；证据/验收复核 `CHANGES_REQUIRED`，唯一未闭合项 `R2-P1-01`（报告 `c2-review/REVIEW-C2-EVIDENCE-R2.md`，SHA-256 `5d5e14dd65d21122db3504160436f2fc755cce0f60c5fb40cce2765833bb1438`）。

- **问题**：`91573b7` 虽把链测试改为首跳前保存的 `initialCtx`，但夹具没有按生产形态预置 `Initial` 跳状态，`initialCtx` 内没有共享链；把 `WithRedirectHopState` 退化为“每跳新建链”后，21 项具名测试仍全 PASS，说明断言对链共享没有判别力。
- **修复**：新增测试辅助 `withInitialRedirectHop`，按 `withRegistryPolicy` 的生产形态写入 `RedirectStageInitial`、hop 0、Policy+Snapshot；`officialRedirectFixture` 与 `candidateCtx` 均改用该辅助。`TestOfficialLegacyCDNChainContinuesWithoutPolicy` 与 `TestRedirectChainHolderSurvivesNextHop` 在第二跳 `applyRedirectPolicy` **之前**断言 `RedirectChainStateFromContext` 已读回首跳状态（`Redirect`/hop 1/CDN 或 Candidate）；disabled/retired 用例改为断言链仍停留在 `Initial`/hop 0。
- **反事实验证**：只读 overlay 将 `WithRedirectHopState` 改为每跳新建链后，上述两项具名测试均 FAIL（`COUNTERFACTUAL_RESULT=EXPECTED_FAIL`），证明测试已能区分“共享链 holder”与“每跳新建链”。
- **验证日志**：`logs/c2-r3-named-tests.log`（21/21 PASS，SHA-256 `7edc3b1e97a385c7ff7ceedd0013cd2539dea7f337dd2c1d8d9c21ef79b8a9d7`）与 `logs/c2-r3-gate.log`（6 项 EXIT 0，SHA-256 `a7ea6dfca1df2829b2f05803cce0b4ebc81764f2e5177b6352745bcdb065da57`）；反事实日志 `logs/c2-r3-counterfactual-perhop-chain.log`（SHA-256 `1e9920b4d25d822dd624708ba928fec77a08f7629cdc94621c0d3f36f94e052e`）。`R-03` 已经第三轮两路独立复核（`c2-review/REVIEW-C2-SECURITY-R3.md` SHA-256 `95546033e0916adaf7eec06795a5b9e6788453d890d6e81ba75f77c27b52198c`、`c2-review/REVIEW-C2-EVIDENCE-R3.md` SHA-256 `526dc852d2a59cafb222746ebe9ed6b9a93fb3179d4066ee2521bff247206df8`，P0=P1=P2=0）在 C2 范围转 `CLOSED`。

## 4. 回滚

整块回退 `internal/gateway/redirect_classify.go`、`internal/gateway/redirect_c2_test.go`、`internal/store/classify_origin_test.go`，还原 `gateway.go` 的 `applyRedirectPolicy`/初始 hop 状态、`store/policy.go` 的 `ClassifyEndpointOrigin`、`v2auth/redirect_state.go`/`policy.go` 的 hop 载体与读取逻辑，以及四处 C1 测试夹具修改。不得只回退单个分支，避免 O/A 与 B 状态半迁移。