# G2 实施台账（3.5.28）

- 分支：`feat/3.5.28-g2`，起点 `7c13c3e`，授权见 `G2-AUTHORIZATION.md`。
- 口径：G0 底层 7 P0 / 49 P1 / 25 P2（跨文件未去重），本台账按 finding 关闭；仅代码改动或单测断言不足以关闭，须具名测试或运行期证据。
- 状态：`OPEN` / `FIXED_PENDING_REVIEW` / `CLOSED`（CLOSED 仅由独立复核确认）。

## P0

| ID | 缺口 | 实施决策 | 改动文件 | 关闭证据 | 状态 |
|---|---|---|---|---|---|
| EP-P0-01 | 零 Endpoint/零 enabled 未 fail closed，base_url 仍拨号 | 候选只取 enabled+可用 Endpoint，0 个即不路由；Runner 入口同闸；不回退 base_url | `internal/store/sources.go`、`internal/store/endpoints.go`、`internal/runner/p0_1_pipeline.go`、`internal/store/ep_p0_01_test.go`、`internal/store/endpoints_test.go` | `TestEP_P0_01_NoEndpointNotRoutable`、`TestEP_P0_01_AllDisabledNotRoutable`、`TestEP_P0_01_DisabledPreferredIgnored`、`TestCandidateBaseURLComesFromEnabledEndpointOnly` | FIXED_PENDING_REVIEW |
| EP-P0-02 | 旧 PATCH 改址压扁多 Endpoint | PATCH 仅允许命中现有未退役 Origin；否则 400 `endpoint_change_requires_endpoints_api`，改址唯一入口留给批量接口 | `internal/api/api.go`、`internal/store/endpoints.go`、`internal/api/ep_p0_02_test.go`、`internal/api/{add_source,f5_endpoint,p1_2_uiapi,t79_t83_t88_api}_test.go` | `TestEP_P0_02_*`（4 项） | FIXED_PENDING_REVIEW |
| G0-REALM-P0-01 | 旧 Node 级 Realm 写入 fan-out | 旧 Node 级 PUT/PATCH/DELETE 一律 409 `legacy_policy_endpoint_required`；新增 Endpoint 级 `realm-policy` GET/PUT/PATCH/DELETE（BEGIN IMMEDIATE、CAS、只动目标行、不复活 disabled Host）；UI 改为先选 Endpoint | `internal/api/policy.go`、`internal/api/endpoints.go`、`internal/store/endpoint_realm.go`、`internal/store/policy.go`、`internal/api/web/settings.html`、`internal/api/policy_test.go`、`internal/store/ep_realm_p0_test.go` | `TestPolicyAPISourceLevel`、`TestREALM_P0_NoFanOutAndNoHostRevival`、`TestREALM_P0_DeleteOnlyTargetRow`、`TestREALM_P0_GenConflict`、`TestREALM_P0_RetiredEndpointRejected` | FIXED_PENDING_REVIEW |
| GW-01 | target 已知仍先 Node Resolve | 候选路径 target-first：只按实际回源 target 调 `ResolveTarget`，删除前置 Node Resolve；target 缺失/解析器无 Endpoint 能力一律 ErrPolicyMissing 失败关闭；ctx 取消/超时原样返回不计数；官方路径保持 Resolve | `internal/gateway/gateway.go`、`internal/gateway/gw01_policy_target_test.go`、`internal/gateway/registryauth_test.go`、`internal/gateway/registry_source_auth_test.go` | `TestGW01_*`（5 项） | FIXED_PENDING_REVIEW |
| GW-02 | Redirect 复核只用 Host 级 Resolve | 每跳按目标 Origin 分类：候选源只允许同 Origin 且 ResolveTarget 绑定 Endpoint ID/gen；跨 Origin 拒绝；官方跨 Origin 走 CDN 语义并 no-reauth | `internal/gateway/gateway.go`、`internal/gateway/g2_redirect_test.go`、`internal/gateway/redirect_policy_test.go` | `TestGW02_*`（2 项） | FIXED_PENDING_REVIEW |
| R-01 | Blob 首跳预置 CDN，无逐跳分类 | 删除首跳 `withCDNRedirect` 预置；每跳按 PolicySnapshot+目标 Origin 判定。候选跨 Origin 一律 fail closed；官方跨 Origin 保持 CDN 语义（清认证/Cookie、GET/HEAD、HTTPS、跳数）。残留：R-06 运行时 allowlist 未实现；当前官方跨 Origin 仍默认放行，空表 fail-closed 尚未落地 | `internal/gateway/gateway.go`、`internal/gateway/g2_redirect_test.go`、`internal/gateway/redirect_policy_test.go` | `TestR01_*` | FIXED_PENDING_REVIEW |
| R-02 | 无 RedirectHopState / no-reauth | 新增 `v2auth.WithNoReauth/IsNoReauth`；跨 Origin 跳转标记并清认证头，`registryAuthTransport` 在 no-reauth 下直接透传，不取 Token/不重试；候选跨 Origin 已由 GW-02 拒绝 | `internal/v2auth/hop.go`、`internal/gateway/registryprivate.go`、`internal/gateway/gateway.go`、`internal/gateway/g2_redirect_test.go` | `TestR02_NoReauthSkipsTokenFetch` | FIXED_PENDING_REVIEW |

## P1（49）

按取证线分批：Endpoint 10、Realm 11、Gateway/Trust/SNI/Outbound/Cancel 16、Redirect/Token/Allowlist 6、Resolver/IP/Config 6。每批双顾问→主控裁定→实施→具名测试；明细见实施提交与 `G2-ACCEPTANCE.md`。

### P1 实施批次（状态均为 FIXED_PENDING_REVIEW，未独立关闭）

- batch 1 `ce21441`：EP-P1-01（Store 准入/FakeIP）、EP-P1-02（tombstone 配额）、EP-P1-05（Endpoint 写事务改用 BEGIN IMMEDIATE）、EP-P1-06（集合变化重算 base_url）、EP-P1-08（批量 PUT）、EP-P1-10（退役不可启用）、RESOLVER-P1-6（Endpoint POST 准入）。
- batch 1 同批：TP-01/02/04（Trust 只认当前可路由 Endpoint，空 pin/Host 漂移需重确认）、OB-01（Probe 走 Guard）、RESOLVER-P1-1/P1-2/P1-3/P1-5。
- batch 2 `e8bfdf1`：SN-01/02/03/04（Endpoint SNI 规范化、批量更新、Gateway 与 Probe 消费）、SN-05（批量入口保留 SNI）、R-05（Token 独立 Guard/Transport）、TOKEN-P1 部分（Token 连接池隔离）、GW-04（重定向快照 PolicyGen/AllowPlainHTTP/SourceOrigin 校验）、GW-02 跳数上限 5。
- batch 3 `71b594a`：G0-CANCEL-02（stale 凭据重解析前后原样返回 context 取消/超时）。
- batch 4 `367150a`：G0-REALM-P1-01/P1-09 读取绑定单一 preferred Enabled Endpoint，首选缺策略不再跨行回退；具名测试 `TestREALM_P1_01_NoFallbackFromPreferred`。
- batch 5 `dfbb4f3`：G0-REALM-P1-02 Host 策略只写 enabled 且未退役 Endpoint；具名测试 `TestREALM_P1_02_NoFanoutToRetired`。
| 批次 | Commit | 生产/测试文件 | 具名测试 | 残留 |
|---|---|---|---|---|
| 6 | `4cc5a79` | `internal/store/endpoint_realm.go`、`internal/store/ep_realm_p0_test.go` | `TestREALM_GET_CrossNodeRejected` | HTTPS 完整 Origin/端口语义仍 BLOCKED |
| 7 | `7d90eda` | `internal/store/store.go`、`internal/store/policy.go`、`internal/store/add_source_endpoints_test.go` | `TestAddSourceRejectsFakeIPLiteral`、`TestAddSourceUsesBeginImmediate`、`TestAddSourceRealmHostsFromCaps` | 无 |
| 8 | `41c4052` | `internal/store/endpoint_batch.go`、`internal/api/endpoints.go`、`internal/api/strict_fields.go`、`internal/store/ep_batch_contract_test.go`、`internal/store/ep_p1_test.go` | `TestEP_BATCH_ExplicitStateSinglePreferred`、`TestEP_BATCH_StateChangeBumpsGenOnce`、`TestEP_BATCH_ResultDerivedFields` | 无 |
| 9 | `beffcc2` | `internal/store/endpoints.go`、`internal/store/ep_gen_test.go` | `TestEP_GEN_PreferredIdempotent`、`TestEP_GEN_EnabledIdempotent` | 无 |
| 10 | `075bc72` | 仅 `docs/evidence/3.5.28/g2/decisions/REDIRECT-*.md` | — | R-03/R-06/R-07/R-13 BLOCKED，未改代码 |
| 11 | `6e17cb4` | `internal/gateway/gateway.go`、`registryauth.go`、`registryprivate.go`、`internal/gateway/token_gen_test.go` | `TestTOKEN_GEN_KeyIncludesGuardTransportGen` | A2 authSnapshot、§5.9 完整配置代际/旧池关闭/负缓存代际未实施 |
| 12 | `7b52dab` | `internal/store/endpoint_batch.go`、`internal/gateway/g2_redirect_test.go`、G3 证据 | `TestR02_NoReauthSkipsTokenFetch` | P1-A/P1-C 无新增测试，由 batch 15 补测；旧 G3 基线 `6e17cb4` |
| 13 | `aee15a3` | `internal/store/endpoint_batch.go`、`internal/api/endpoints.go`、`internal/api/t3527_gap_c_test.go`、`internal/store/ep_batch_contract_test.go` | `TestEP_BATCH_GetStateSeparatesRetired`、`TestT13_RetireLastEndpointStateAPI` | GET/PUT DTO 往返仍未闭合 |
| 14 | `40b838a` | `internal/api/endpoints.go`、`internal/api/t3527_gap_c_test.go`、`internal/store/endpoints.go` | `TestT13_GetPUTRoundTrip`、`TestT13_RetireLastEndpointStateAPI`（含二次退役） | G3C-A 已判 PASS，P2 快照项仍 OPEN |
| 15 | `87b1c64` | `internal/store/ep_batch_contract_test.go` | `TestEP_BATCH_NewPreferredInheritsPolicy`、`TestEP_BATCH_MissingCapsRollsBack` | 仅补 P1-A/P1-C 回归测试，不改生产代码 |
| 16 | `f67fbe6` | `internal/store/endpoint_batch.go`、`internal/store/health_aggregate.go`、`internal/store/ep_batch_contract_test.go`、`internal/api/t3527_gap_c_test.go` | `TestT13_RetiredIDsFullAscending`、`TestT13_TombstoneSideTablesRetained`、`TestT13_GetPUTRoundTripDisabledEndpoint`、`TestT13_GetPUTRoundTripDisabledEndpointAPI`、`TestT13_GetAllRetiredPUTRequiresConfirmation` | `REVIEW-U1` PASS（HEAD `e2bb9ed`，P0=0/P1=0；报告 SHA-256 `56a508371e878de803e601c24b8b0143cb613431bdd7cb393b78937d53bd98c0`）；`EP-P2-01`～`04` 关闭；P2-04 保留确认门 |
| 17 | `7d42fb4` | `internal/v2auth/identity.go`、`internal/v2auth/policy.go`、`internal/v2auth/redirect_state.go`、`internal/store/policy.go`、`internal/gateway/gateway.go`、`internal/gateway/registryprivate.go`、`internal/metrics/auth.go` | `TestC1OfficialCarriers`、`TestC1CandidateCarriers`、`TestC1OfficialWithoutOriginFailsClosed`、`TestInitialOfficialSnapshotIsImmutable`、`TestRedirectHopStateValidationAndRoundTrip`、`TestD3CandidateCrossOriginDenialObservation`、`TestD3CandidateSameOriginNotCrossOriginDenied` | D4-C1（R-07/R-13）+ D3 拒绝观测；6 项门禁 EXIT 0，日志 `logs/c1-d3-gate.log` SHA-256 `e7724ae14883c88ff5c1ec059fcceb728960ff82927b758ad19ecc616130f1aa`；首轮独立复核 `CHANGES_REQUIRED` |
| 18 | `00ad537` | `internal/v2auth/identity.go`、`internal/v2auth/redirect_state.go`、`internal/gateway/gateway.go`、`internal/gateway/registryprivate.go` 及定向测试 | `TestC1OfficialUpstreamAloneFailsClosed`、`TestC1RegistryPlanRequiresIdentityHost`、`TestC1IdentityRejectsInvalidHostAndOriginMismatch`、`TestInitialOfficialSnapshotIsImmutable`、`TestD3CandidateCrossOriginDenialObservation`、`TestD3CandidateSameOriginNotCrossOriginDenied` | 修复首轮两项复核 P1/P2：Origin 唯一来源、Host/Origin 绑定、逐跳候选身份、凭据前置检查、快照 clone、D3 同 Origin 真 Resolver；6 项门禁 EXIT 0，日志 `logs/c1-d3-fix-gate.log` SHA-256 `d1386404f8a9298782e1ec8e4ae131b81d823f9cb1262f632d4202c89cae8336`；`R-07/R-13` 仍 `FIXED_PENDING_REVIEW` |
| 19 | `2642dbb` | `internal/v2auth/identity.go`、`internal/v2auth/policy.go`、`internal/gateway/gateway.go`、`internal/gateway/registryprivate.go`、`internal/gateway/c1_redirect_carrier_test.go`、`internal/gateway/d3_cross_origin_observation_test.go`、`internal/v2auth/c1_identity_state_test.go` | `TestCredentialHostKeyASCIIOnlyAndExactPort`、`TestC1CandidateIdentityUsesPolicyHostNotIdentityHost`、`TestC1AuthorizeCredentialWithPolicyIgnoresContextPolicy`、`TestPolicyFromContextIsImmutable`、`TestC1IdentityRejectsInvalidHostAndOriginMismatch`、`TestD3CandidateCrossOriginDenialObservation` | 第二轮 P2：`CredentialHostKey` error/别名、显式策略门禁、`CredentialView` 实际 Host、policy clone、D3 身份/`request_id` 断言；6 项门禁 EXIT 0，日志 `logs/c1-d3-r2-gate.log` SHA-256 `7f8195d21239d1d34b1564d3620bcb56dc659bae9f95fdbf29b7165a2f8b28ce`；具名测试日志 `logs/c1-d3-r2-named-tests.log` 13/13 PASS；仍未独立复核 |
| 20 | `cbb0751` | `internal/v2auth/identity.go`、`internal/v2auth/c1_identity_state_test.go`、`internal/gateway/privateauth_test.go` | `TestCredentialHostKeyASCIIOnlyAndExactPort`、`TestC1IdentityRejectsInvalidHostAndOriginMismatch`、`TestPrivate*` | `R2-P2-01` 冻结契约冲突按方案 A 裁定：`CredentialHostKey` 严格拒绝 IP/端口；私有认证夹具改逻辑域名 `registry.test` + 测试专用回环 transport；生产 `gateway.go`/`safehttp` 语义不变；3 文件 `+44/-19` |
| 21 | `140f31b` | `internal/v2auth/registry_identity.go`、`internal/gateway/gateway.go`、`internal/gateway/c1_redirect_carrier_test.go`、`internal/gateway/d3_cross_origin_observation_test.go`、`internal/v2auth/c1_identity_state_test.go` | `TestRegistryRequestIdentityAuthorityAndValidity`、`TestC1OfficialCarriers`、`TestC1CandidateCarriers`、`TestD3CandidateCrossOriginDenialObservation` | `R2-P2-05`：独立 `RegistryRequestIdentity` 承载权威 `identityHost`/SourceID/官方 Origin；逐跳 `Identity` 仅用于凭据 `policyHost`；D3 日志只读权威身份，禁止回退逐跳 Host；具备具名测试；门禁 `logs/c1-d3-r4-gate.log` 6 项 EXIT 0（SHA-256 `fda6ef599118d3674c1fc120539027ffaa892e531df648edfd90335c84454778`），具名 `logs/c1-d3-r4-named-tests.log` 16/16 PASS（SHA-256 `03e9ecaef94d8b38a594a8ef502521b278589f5abf8738d70ba7c833d069a64a`）；仍未独立复核 |

- batch 15 仅补测试；生产代码快照仍为 `40b838a`，最终测试 HEAD 为 `87b1c64`。
- batch 16 将 `EndpointBatchState` 改为单只读事务快照，PUT 在写事务内生成返回状态；删除局部 `retiredIDs`；补 P2 回归与全退役确认门测试。
- `REVIEW-U1` 独立复核 `PASS`，报告归档 `docs/evidence/3.5.28/g2/u1-review/REVIEW-U1.md`，仅关闭 `EP-P2-01`～`EP-P2-04`，不扩大为 Endpoint 工作包通过。

## P2（25）

同上，随相关 P1 同批处理；不单独降低 P0/P1 验收标准。
