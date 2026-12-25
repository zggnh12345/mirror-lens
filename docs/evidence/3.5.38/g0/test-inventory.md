# G0 测试现状清单：F02 认证链 / F03 Source Events 清理（基线 3.5.38 = HEAD 2587700 / v3.5.37 55aa964）

仅列与 F02/F03 相关或受版本变更影响的现有测试。行号为基线源码行号。

---

## 1. F02 相关现有测试

### 1.1 认证传输 / Realm 白名单 / Token 缓存（`internal/gateway`）

| 测试 | 位置 | 断言摘要 |
| --- | --- | --- |
| `TestTokenCacheHardLimit` | `registryauth_test.go:24` | 写入 `c.max+80` 条未过期 token 后 `len(c.m) <= c.max`；最早到期条目被淘汰、最新写入保留（验证容量上限 1024 与按到期淘汰） |
| `TestBearerTransportAllowsGitLabRealm` | `registryauth_test.go:59` | `registry.gitlab.com` 的 Challenge Realm 为白名单 `https://gitlab.com`：返回 200、`tokenHits=1`、`manifestHits=2`（匿名 401 + Bearer 重发） |
| `TestBearerTransportRejectsUntrustedRealm` | `registryauth_test.go:96` | Realm `https://evil.example/token` 不在白名单：原样返回 401、`tokenHits=0`（不请求 Token、不放行） |
| `TestBearerTransportFailClosedWithoutPolicy` | `registryauth_test.go:121` | 缺策略快照时返回 503、`X-ML-Error=auth_policy_missing`，不向上游发请求 |
| `TestBearerTransportTokenCacheSeparatesSources` | `registryauth_test.go:142` | 同 Realm/Service/Scope、不同 `SourceID`：`tokenHits=2`，两次 `Authorization` 不同（token 不跨源复用） |
| `TestBearerTransportTokenCacheSeparatesPolicyGenerations` | `registryauth_test.go:191` | `PolicyGen` 1→2：`tokenHits=2`，两次 Authorization 不同 |
| `TestBearerTransportNonRegistryPassthrough` | `registryauth_test.go:404` | 非 Registry 请求不走认证 transport 逻辑（透传） |
| `TestBearerTransportRejectsMissingRealm` | `registryauth_test.go:419` | 401 无 `WWW-Authenticate`：原样 401、`tokenHits=0` |
| `TestBearerTransportRejectsMalformedRealm` | `registryauth_test.go:441` | Realm URL 非法：原样 401、`tokenHits=0` |
| `TestBearerTransportTokenRefreshErrorKeeps401` | `registryauth_test.go:465` | Token 端点 500：返回原始 401、`tokenHits=1`（刷新失败不吞掉 401） |
| `TestT65_DifferentEndpointRealmsNotShared` | `registryauth_test.go:496` | 不同 Endpoint Realm 各自向自身 Token 端点取一次，不互相覆盖（Realm 入 tokenKey） |
| `TestTokenKeyIncludesEndpoint` | `registryauth_test.go:561` | `EndpointID` 或 `EndpointGen` 变化产生不同 `tokenKey`（`tokenCacheKey`，gen 参数为 0） |
| `TestHTTPDeniedWithoutEndpointGrant` | `registryauth_test.go:583` | HTTP 回源无 `allow_plain_http` 授权时 `withRegistryPolicy` 返回 `ErrPolicyMissing`；授权后快照带 `AllowPlainHTTP/EndpointID/EndpointGen` |
| `TestTokenCachePrunesExpired` | `tokencache_test.go:16` | 预置 `c.max+40` 条已过期 token，`pruneLocked()` 后 map 清空 |
| `TestTokenCacheKeepsFresh` | `tokencache_test.go:34` | 未过期 token 在 `pruneLocked()` 后保留 |
| `TestTokenCacheSingleFlight` | `tokencache_test.go:53` | 16 个并发同 key `get` 只触发 1 次 Token 端点请求，全部拿到同一 token |
| `TestTokenCacheLeaderCancelDoesNotFailWaiters` | `tokencache_test.go:95` | leader 被取消后 follower 仍能成功取得 token（不继承 leader 取消错误） |
| `TestTokenCacheSeparatesHosts` | `tokencache_reuse_test.go:13` | 同 Source/Realm/Service/Scope、不同 `LogicalHost`：`tokenHits=2`，Authorization 不同 |
| `TestTokenCacheSeparatesCredGenerations` | `tokencache_reuse_test.go:62` | 同 Source/Host/PolicyGen、`CredGen` 1→2：`tokenHits=2`，Authorization 不同 |
| `TestTOKEN_GEN_KeyIncludesGuardTransportGen` | `token_gen_test.go:9` | `guardGen` 或 `transportGen` 变化产生不同 tokenKey；同代相等 |
| `TestTokenFlightOwnerCancelNotifiesFollowers` | `gateway_3530_test.go:311` | 同 key flight 的 owner 取消会通知 follower（并发取消语义） |
| `TestR14AuthCancelArbitration` | `gateway_3530_test.go:280` | 取消/预算裁决优先级（认证失败出口） |
| `TestRegistryAuthTransportHopStateNoReauthSkipsTokenFetch` | `g2_redirect_test.go:162` | `NoReauth` 跳不取 Token，直接透传 401 |
| `TestR02_NoReauthSkipsTokenFetch` | `g2_redirect_test.go:204` | 同上（重定向 B/C 跳语义） |
| `TestG0Cancel02AuthSnapshotCanceledBeforeStaleResolve` | `g0_cancel_02_test.go:15` | `authSnapshot` 遇 stale 且 ctx 已取消时不再重解析（取消优先） |
| `TestCandidateRegistryTokenUsesSourceIdentity` | `registry_source_auth_test.go:49` | 候选源 401 走 Source 身份 Token 流程：`tokenHits=1`、`mirrorHits=2`、Authorization 为 `Bearer candidate-token`、不回官方 |

### 1.2 私有认证 / 负缓存（`internal/gateway/privateauth_test.go`）

| 测试 | 位置 | 断言摘要 |
| --- | --- | --- |
| `TestPrivateAuthDirectBasicBypassesCache` | `:280` | Basic Challenge：先匿名（`up.anon>0`），再一次 Basic（`basicHits=1`）；响应 `X-ML-Cache=BYPASS`；第二次仍回源且共享缓存为空 |
| `TestPrivateAuthBearerTokenBasic` | `:317` | Bearer + Token 端点 Basic：`tokenHit=1`、Token 端点收 Basic、资源请求收 `Bearer tok-1` |
| `TestPrivateAuthTokenRefreshOnce` | `:339` | 前 2 个 Bearer token 被 401：刷新后成功，`tokenHit=2`（只重试一次，不循环） |
| `TestPrivateAuthWrongPasswordNegativeCache` | `:355` | 错误密码：首请求 401 `auth_failed`；30s 内第二请求 401 `auth_backoff` 且 `basicHits` 不增加（负缓存生效，**走 Basic Challenge/directBasic 路径**） |
| `TestPrivateAuthFailsClosedWithoutToken` | `:385` | `RequireToken=false`：401 `private_auth_requires_token`，不发送 Basic |
| `TestVerifyCredentialRequiresAccessToken` | `:403` | verify 入口要求 Access Token |
| `TestPrivateAuthCredentialStateErrorCode` | `:431` | 凭据 Pending：503 `auth_cred_pending`，不发送 Basic |
| `TestPrivateAuthCandidateNeverUsesCredentials` | `:450` | 候选身份即使 Host 有官方凭据也不得发送任何 Authorization（transport 门禁） |
| `TestPrivateAuthStaleGenerationFailsClosed` | `:490` | 快照 gen 与策略 gen 不一致：503 `auth_stale`，不发送凭据 |
| `TestPrivateAuthDisabledKeepsAnonymousCaching` | `:508` | 未启用私有认证：匿名 200，二次请求 `X-ML-Cache=HIT` |
| `TestPrivateAuthInvalidateOnCredentialChange` | `:664` | 只改密码不改 gen：改后仍 401（负缓存拦截）；调用 `InvalidateCredentialCaches` 后立即 200 |
| `TestPrivateAuthStaleReResolvesOnce` | `:712` | 策略解析后凭据换代：`Resolve` 调用 2 次（只重解析一次），发送一次 Basic，最终成功 |
| `TestPrivateAuthNonChallengeStatusDoesNotAuthenticate` | `:762` | 403/404/429：原样返回，`statusHits=1`、`basicHits=0`、`tokenHit=0`、BYPASS |
| `TestPrivateAuthNoReauthAfterCrossHostRedirect` | `:601` | 跨 Host 重定向后不重新认证 |
| `TestPrivateAuthResponseIsNoStore` | `:646` | 私有响应 `Cache-Control: no-store`、无 `Surrogate-Key` |
| `TestPrivateAuthDoesNotEchoSecrets` | `:555` | 响应不回显凭据 |
| `TestPrivateAuthBlobBypassesCache` | `:792` | Blob 与 Manifest 同认证/绕缓存路径 |
| `TestPrivateAuthHeadKeepsIdentityAndBypass` / `TestPrivateAuthRangeKeepsIdentityAndBypass` | `:951` / `:974` | HEAD/Range 保持私有身份与缓存绕过 |
| `TestRegistryCredentialViewUsesActualCredentialTargetHost` / `...DoesNotUseLogicalHost` | `:829` / `:855` | 凭据按 `CredentialTargetHost` 读取，不用 LogicalHost |

### 1.3 401/403 中性语义与预检分类（F02 约束）

| 测试 | 位置 | 断言摘要 |
| --- | --- | --- |
| `TestPreflightStatusIsSourceFailure` | `parallel_test.go:586` | 表驱动：401/403/404/410/501/505/506/508/510/511/400/425 等为 false；408/429/500/502/503/504/507 为 true |
| `TestParallelPreflightStatusClassification` | `parallel_test.go:634` | 预检 401/403/404/410/416/405/200 时 `SourceEvents` 的 `fail=0`；408/429/500/502/503/504 记 `fail=1`（401/403 不产生源故障事件） |
| `TestParallelPreflightContentRange` | `parallel_test.go:689` | 206 但 Content-Range 缺失/畸形/start 非 0/total 0 → 记故障；总长不一致不记 |
| `TestAuthDeniedFailsOverWithoutCooling` | `miss_test.go:112` | 镜像 403 换源成功；`SourceEvents` 记 `neutral=1`；源不进冷却；不增加 `source_miss_total` |
| `TestAllSourcesAuthDeniedReturns403` | `miss_test.go:156` | 全部源 403 时最终返回 403（不伪装 404） |
| `TestHeadAuthLeavesSourceUncooled` | `neutral_outcome_test.go:49` | 候选 401 后回官方 200；事件 `code=401/ok=1/neutral=1/kind=registry:quay.io`；无粘性、不进冷却、不污染 docker 候选族 |
| `TestBlobGetMirror401FallsBackOfficial` | `registry_head_test.go:273` | 候选 401 → 回官方 200；候选 401 记中性事件；不泄漏候选 Challenge |
| `TestBlobHeadMirror401FallsBackOfficial` | `registry_head_test.go:489` | 候选 401 → 回官方成功；记中性；401 不进冷却（下次仍先问镜像） |
| `TestBlobGetOfficial401PassesChallenge` / `TestBlobHeadOfficial401...` | `registry_head_test.go:309` / `:466` 附近 | 官方 401 的 `WWW-Authenticate` 原样透传给客户端 |
| `TestBlobGetMirror401Official5xxDoesNotLeakChallenge` | `registry_head_test.go:195` | 候选 401 + 官方 5xx：返回官方错误，不泄漏候选 Challenge |
| `TestManifestGetOfficial401PassesChallenge` | `registry_head_test.go:224` | Manifest GET 透传官方 401 挑战 |
| `TestMultiOriginFirstBatchCandidate401FallsBackOfficial` | `registry_multi_origin_test.go:377` | 多 Origin 首批候选 401 回官方成功 |
| `TestHeadMissLeavesSourceUncooled` | `neutral_outcome_test.go:11` | 404 中性事件、无粘性、不冷却（对照） |

### 1.4 F02 现有测试空白（G1/G2 需新增覆盖）

- 无测试覆盖 `negCache` 的容量上限、过期条目清理、成功认证后清除失败状态（现实现均缺失）。
- 无测试覆盖同一 Host 不同 Repository/Realm/scope 的负缓存隔离（现有键为 `host|mode|CredGen`，`TestPrivateAuthWrongPasswordNegativeCache` 只验证同 Host 拦截）。
- 无测试覆盖 `PolicyGen` 变化后负缓存失效（现 `negKey` 不含 `PolicyGen`）。
- 无测试覆盖 `directBasic` 与主 `ModeBasic` 两条 Basic 路径负缓存键共享/隔离边界（`TestPrivateAuthWrongPasswordNegativeCache` 覆盖 directBasic）。
- 无测试覆盖有凭据 Bearer 路径（`bearer_token_basic`/`bearer_token_none`）401/403 后的负缓存写入与 `auth_forbidden` 不写负缓存。
- 无测试覆盖 Realm 白名单拒绝后的抑制/不绕过语义（现有 `TestBearerTransportRejectsUntrustedRealm` 只断言单次 401 + 不取 Token；无 `X-ML-Auth-Error=auth_realm_denied` 或 `auth_realm_denied_total` 断言）。
- 无测试覆盖匿名 Bearer 路径 401 抑制（候选源 401 重复预检无任何缓存）。
- 无测试覆盖 `probeTarget` 对 401/403 不写源故障事件的负缓存联动（现有 `TestParallelPreflightStatusClassification` 只测单轮）。

---

## 2. F03 相关现有测试

| 测试 | 位置 | 断言摘要 |
| --- | --- | --- |
| `TestPruneBlobFailures` | `internal/store/blobfailure_test.go:58` | 179 天前与 181 天前各写 1 条；`PruneBlobFailures(now-180d)` 返回 nil；保留 179 天内 1 条且归因字段完整 |
| `TestSourceEventsLegacyCounts` | `internal/store/schema_neutral_test.go:190` | 历史无 neutral 列事件按状态码三态计数为 ok=1/neutral=3/fail=1（`SourceEvents` 读路径） |
| `TestRecordSourceEventKeepsCode` | `internal/store/rate429_test.go:110` | `RecordSourceEvent` 保留状态码 |
| `TestPolicyEventIsExcludedFromHealth` | `internal/store/policy_test.go:382` | `policy_change` 事件不计入健康统计 |

- **`PruneSourceEvents` 没有任何现有测试**（全仓 `*_test.go` 无引用）。
- **Runner 每日清理块（`runner.go:756-762`）没有任何测试**：现有 runner 测试未调用 `Loop` 或断言每日清理调用/错误日志。
- 相关错误处理现状：`Prune`、`PruneBlobFailures` 返回 error 但 Runner 用 `_ =` 丢弃（`runner.go:758,761`）；`PruneSessions` 无返回值（`store.go:1611-1613`）。无日志断言测试。
- F03 新增 7 项具名测试（任务书 §5.2）：`TestPruneSourceEvents7DayBoundary`、`TestPruneSourceEventsIdempotent`、`TestPruneSourceEventsReturnsSQLError`、`TestRunnerPruneSourceEventsLogsError`、`TestPruneSourceEventsLockContention`、`TestDailyMaintenanceCallsPruneSourceEvents`、`TestPruneSourceEventsNoCrossTableDeletion` 均为基线不存在的待新增测试。

---

## 3. 受影响既有测试（版本常量更新，G2 C4 / D7）

| 文件 | 当前函数与断言 | 基线状态 | 3.5.38 G2 要求 |
| --- | --- | --- | --- |
| `internal/version/release_target_test.go:9-16` | `TestReleaseTarget3535`：`Version != "3.5.37"` 报错；`strings.HasPrefix(Info(), "mirror-lens 3.5.37 ")` | 期望 3.5.37 | 函数改名 `TestReleaseTarget`，断言 `Version == "3.5.38"` 与 `Info()` 前缀 `mirror-lens 3.5.38 ` |
| `internal/version/release_target_test.go:19-26` | `TestReleaseTargetRejectsBaseline3530`：`Version == "3.5.30"` 报错；`Info()` 不含 `3.5.30` | 拒绝 3.5.30 | 函数改名 `TestReleaseTargetRejectsBaseline`，断言 `Version != "3.5.37"` 且 `Info()` 不含 `3.5.37` |
| `main_r4_test.go:9-13` | `TestR4ProductionVersion`：`version.Version != "3.5.37"` 报错 | 期望 3.5.37 | 期望值同步为 `3.5.38` |

- 两者属 test-only 例外：原件副本须先归档到 `g4/test-only-orig/` 并登记 `g4/SHA256SUMS`，只改期望值与函数名，保留其余断言（任务书 §6.3）。
- 注释旧版本 `internal/gateway/handover_controller.go:3` 不改，G4-08 作为已知注释命中登记（任务书 §6.3）。
- 基线 `internal/version/version.go` 当前 `Version = "3.5.37"`（待 C4 改为 `3.5.38`）。
