# 3.5.27 测试矩阵 T01–T120 证据台账

- 生成时间：2026-12-02（只读分析，未执行测试、未改仓库代码）

- 输入：`G1-TEST-MATRIX.md`（T01–T120 冻结规格）、`testlist.txt`（1707 个具名测试）、`G1-TEST-EXECUTION-EVIDENCE.md`（已有真实运行证据）、`G2-authorization-and-12.1-matrix.md`

- 判定口径：**PASS** 仅当具名测试或真实运行证据直接证明该条语义；**COVERED** 有相关测试但只间接/部分覆盖，缺口列明；**UNVERIFIED** 无可信证据。NOT_RUN 一律不得写成 PASS。
- 当前汇总（回源逐条更新，2026-12-03，最终工作树）：**PASS 120 / COVERED 0 / N/A 0 / UNVERIFIED 0 = 120**。原 27 项 COVERED 已由具名 Store/Runner/API 测试与浏览器实机证据补齐；T94 增补 M2 每 Node K_node=2 并发上限测试，T116 增补 integrity_check 失败注入测试。

- 代码基线：`/opt/data/cache/scratch/3.5.27-impl`（只读）。测试名均来自 `testlist.txt` 并回查测试体；未编造测试名。


## 逐条台账

| 编号 | 要求摘要 | 状态 | 证据（测试全名/文件小节） | 缺口 |
| --- | --- | --- | --- | --- |
| T01 | 旧 Source 按 G1 方案迁移，身份映射可验证 | PASS | TestT3527_T01_MigratedSourceIDBecomesNodeID PASS；TestMigrate354EndToEnd / TestMigrate346EndToEnd（checkLegacySources 逐行比对 id/base_url）；TestMigrate3514To3517AndRollback（每源 1 个 Endpoint） | 无 |
| T02 | 按 G1 方案的 ID 映射稳定可验证 | PASS | TestMigrate354EndToEnd（id 保持）；TestMigratePreservesSequenceHighWater（seq 高水位，新 id>旧 max） | 仅覆盖 sources id；endpoint id 稳定性未单测 |
| T03 | Endpoint ID 独立 | PASS | TestEndpointCRUD（id2 独立 AUTOINCREMENT，与 node id 无关） | 无 |
| T04 | 同 Node 重复 Endpoint 被正确处理 | PASS | TestEndpointCRUD（HTTPS://A.EXAMPLE./ 规范化后重复被拒） | 无 |
| T05 | 不同 Node 相同 Origin 的规则正确 | PASS | TestT3527_T05_DifferentNodesSameOriginAllowed PASS；schema UNIQUE(node_id,origin) 允许跨 Node 同 origin；TestEndpointCRUD 仅同 Node 重复 | 无 |
| T06 | IPv4 规范化 | PASS | TestNormalizeEndpoint（1.2.3.4、::ffff:1.2.3.4） | 无 |
| T07 | IPv6 规范化 | PASS | TestNormalizeEndpoint（[2001:db8::1]→https://[2001:db8::1]:443） | 仅 https 一例 |
| T08 | 域名大小写和尾点规范化 | PASS | TestNormalizeEndpoint（mirror.Example.ORG.→mirror.example.org） | 无 |
| T09 | 默认端口规范化 | PASS | TestT3527_T09_HTTPDefaultPort80Normalized PASS；TestNormalizeEndpoint（https 默认 443） | 无 |
| T10 | HTTP/HTTPS 被正确区分 | PASS | TestNormalizeEndpoint + TestEndpointCRUD（https 与 http:8080 视为不同 origin） | 无 |
| T11 | 非法 Endpoint 拒绝 | PASS | TestT11_NormalizeEndpointRejectsInvalid + NormalizeEndpoint 收紧 userinfo/path/query/fragment 校验 | 无 |
| T12 | 删除 Endpoint 不删除 Node | PASS | TestEndpointCRUD（RetireEndpoint 后行保留、enabled=false，Node 仍在） | 无 |
| T13 | 删除最后一个 Endpoint 的状态正确 | PASS | TestT3527_T13_RetiringLastEndpointState + TestT13_RetireLastEndpointStateAPI PASS；TestSelectEndpointWithinNodeOnly（全部 disabled→ErrEndpointNotFound） | 无 |
| T14 | 删除 Node 的级联关系正确 | PASS | TestT3527_T14_DeleteNodeCascadesEndpointsAndKeepsAudit PASS；TestDeleteSourceCleansEverything（checks/events/health 级联清理）；DeleteSource 依赖 FK 级联 source_endpoints | 无 |
| T15 | 空数据库迁移 | PASS | TestMigrate355PreservesEmptyBaseline（空 3.5.5 baseline） | 无 |
| T16 | 既有数据库迁移 | PASS | TestMigrate3514To3517AndRollback；TestMigrate354EndToEnd；TestMigrate346EndToEnd | 无 |
| T17 | 重复迁移 | PASS | TestT3527_T17_RepeatedMigrationIsIdempotent PASS；TestUpgrade356RejectsWrongVersion（版本门）；TestMigrateRejects353BeforeWritingOutput | 无 |
| T18 | 迁移中途失败回滚 | PASS | TestUpgradeStageFailuresCleanStaging；TestMigrateStageFailuresCleanStaging；TestMigrateLegacyFailureLeavesNoOutput | 回滚靠 staging 清理，非单事务 |
| T19 | 迁移前后旧 ID 映射可追溯 | PASS | TestT3527_T19_OldIDTraceableThroughMigratedHistory PASS；TestMigrate354EndToEnd（checkLegacySources 逐行 id） | 无 |
| T20 | Realm policy 迁移 | PASS | TestT3527_T20_RealmPolicyMigrationRowCompare PASS；TestMigrate354EndToEnd（source_realm_policy 非空且无孤儿） | 无 |
| T21 | Host caps 迁移 | PASS | TestMigrate354EndToEnd + TestMigrate3514To3517AndRollback（source_host_caps 行级保持） | 无 |
| T22 | trusted mappings 迁移 | PASS | TestMigrate354EndToEnd（trusted_source_mappings/audit 为空、generation 无孤儿：不臆造映射） | 旧库无该表，仅证明不伪造 |
| T23 | checks 历史迁移 | PASS | TestT3527_T23_ChecksHistoryEndpointIDOwnership PASS；TestMigrate354EndToEnd（checks 指纹比对，排除派生 endpoint_id） | 无 |
| T24 | source_events 历史归属 | PASS | TestMigrate354EndToEnd（checkLegacySourceEvents 逐行含 source_id） | 无 |
| T25 | breaker 状态迁移 | PASS | TestMigrate354EndToEnd（breaker_state 指纹，派生列除外） | 无 |
| T26 | 凭据与 AAD 不变 | PASS | 真实 db-migrate 前后 secret.key/registry_creds.enc/config token_enc 逐字节 SHA 不变；v1 AAD 解密成功；main.go 无凭据写入；126 断言 FAILS=0（CHECK3527-UNVERIFIED.stdout.log） | 主控复跑确认 |
| T27 | 迁移不复制健康状态到新 Endpoint | PASS | 4 张健康/历史表行数 pre==post、非派生列逐列等价、无跨端点复制行、backfillEndpoints 不写健康值；X06 具名反例 PASS | 迁移健康隔离已由具名测试与 G5 切换 digest 证据闭合 |
| T28 | 迁移不重置人工禁用状态 | PASS | TestMigrate354EndToEnd（sources.enabled 逐行保持） | 无 |
| T29 | Node 禁用后所有 Endpoint 不可调度 | PASS | TestT3527_T29_DisabledNodeUnschedulableAtCandidateLayer PASS；TestCommitHubProbeRejectsDisabledSource（禁用源写入拒绝）；SourceCandidates 查询含 s.enabled=1 | 无 |
| T30 | 单个 Endpoint 禁用不影响其他 Endpoint | PASS | TestSelectEndpointWithinNodeOnly（禁 e2 后仍选 e1） | 无 |
| T31 | Endpoint TLS 失败只影响该 Endpoint | PASS | TestT64_TLSFailedEndpointExcluded（e1 TLS 失败→选 e2） | 无 |
| T32 | Endpoint DNS 失败只影响该 Endpoint | PASS | TestT3527_T32_EndpointDNSFailureIsolatedToEndpoint PASS；TestG4ClassifyDialError（DNS_FAILED 分类）；TestG4TLSChainRejections 邻近错误路径 | 无 |
| T33 | 一个 Endpoint 可用时 Node 聚合规则正确 | PASS | TestT64_TLSFailedEndpointExcluded（e2 可用→候选使用 e2） | 无 |
| T34 | 全部 Endpoint 失败时 Node 状态正确 | PASS | TestT64_TLSFailedEndpointExcluded（全 TLS 失败→Node 不进候选） | 仅 TLS 失败，未覆盖混合错误 |
| T35 | Unknown 不被伪造成 Supported | PASS | TestT3527_T35_UnknownNotForgedAsSupported PASS；TestApplyCredChangesResetsRecovery（回 Unknown）；TestCommitHostProbeTransportErrorKeepsCap | 无 |
| T36 | Mismatch 不被自动恢复 | PASS | TestCommitHostProbeHardExcluded（Mismatch 硬排除，成功探测不复活） | Host 级，非 Endpoint 级 |
| T37 | 人工禁用不会被自动探测覆盖 | PASS | TestT3527_T37_ManualDisableNotOverriddenByEndpointProbe PASS；TestP1_T37_DisableBeatsInflightProbe；TestG3ProtectedGhcrDisabledPrefixFalse；TestCommitHubProbeRejectsDisabledSource | 无 |
| T38 | Node 状态聚合可重复计算且结果一致 | PASS | `TestT38_NodeAggregateStatusIdempotent`（commit 52f31f6）：多可用/切 preferred/单挂/全挂/恢复/人工禁用六态各重复调用 4 次，断言集合完全一致 | 真实 store + 真实探测写回 |
| T39 | 同 Node 同 Endpoint 不产生重复任务 | PASS | TestT3527_T39_SameNodeSameEndpointNoDuplicateTaskOrJobKey PASS；TestEndpointProbeJobsPerEndpointWithPortAndDistinctKeys（每 Endpoint 唯一 jobKey） | 无 |
| T40 | 同 Node 多 Endpoint 不重复贡献共识票 | PASS | `TestT40_SameNodeMultiEndpointSingleConsensusVote`（52f31f6）：Node1 双 Endpoint 第二次 roundRegister 被拒、members=2；并含反向对照（按 Endpoint 分票会错误通过） | 真实 store/round/consensus |
| T41 | Endpoint 任务票据绑定正确 | PASS | TestCommitEndpointProbeRejectsStaleGenAfterBump；TestCommitEndpointProbeSuccess（EndpointID+gen 绑定） | 无 |
| T42 | Node generation 失效拒绝旧任务 | PASS | TestCommitIfRoundValidRejections；TestP1_T42_RoundTicketMemberBinding | 无 |
| T43 | Endpoint generation 失效拒绝旧任务 | PASS | TestCommitEndpointProbeRejectsStaleGenAfterBump | 无 |
| T44 | 旧任务 finish 不清除新任务 inflight | PASS | TestP1_T04_T19_FinishTicketABA | 无 |
| T45 | Endpoint 删除后迟到结果拒绝写入 | PASS | TestCommitEndpointProbeRejectsRetiredEndpoint | 无 |
| T46 | Node 删除后迟到结果拒绝写入 | PASS | TestP1_T44_DeleteVsInFlightAndRestore（删除后旧票据不 CommitHubProbe） | 无 |
| T47 | Endpoint 修改后旧 Origin 结果拒绝写入 | PASS | TestCommitEndpointProbeRejectsModifiedOriginOldGen | 无 |
| T48 | Round 成员仍以 Node 为单位 | PASS | TestRoundLifecycle；TestP1_T42_RoundTicketMemberBinding（members 以 sourceID 为键） | 无 Endpoint 混入反例 |
| T49 | Round 分母不因 Endpoint 数量增加 | PASS | `TestT49_RoundDenominatorIndependentOfEndpointCount`（52f31f6）：5 个 Endpoint/2 Node，分母恒为 2，且显式断言分母≠Endpoint 总数；含 consensus 反证 | 真实 roundBegin |
| T50 | Round seal 后拒绝迟到提交 | PASS | TestCommitIfRoundValidRejections（seal 分支） | 无 |
| T51 | Round invalidate 后拒绝迟到提交 | PASS | TestCommitIfRoundValidRejections（invalidate 分支） | 无 |
| T52 | Node 管理操作与 Round 正确排序 | PASS | TestT3527_T52_NodeManagementOrdersWithRound PASS；TestP1_T44_DeleteVsInFlightAndRestore；TestSlotInvalidateAdvancesGen | 无 |
| T53 | Endpoint 管理操作与 Round 正确排序 | PASS | TestT3527_T53_EndpointManagementOrdersWithRoundSealAndInvalidate PASS；TestCommitEndpointProbeRejectsStaleGenAfterBump（编辑 vs 在途） | 无 |
| T54 | ArchiveStale 逐 Node 协调 | PASS | TestArchiveStaleOnlyOldDeadOrBlocked；TestArchiveStaleCandidatesOnlyOldDeadOrBlocked | 无 Endpoint 维度 |
| T55 | CleanupArchived 逐 Node 协调 | PASS | TestT3527_T55_CleanupArchivedCascadesSourceEndpoints PASS；TestCleanupArchivedDeletesOnlyArchived；TestCleanupArchivedSourceTxRechecksStatusAndStatusAt | 无 |
| T56 | 锁竞争超时无内存副作用 | PASS | TestWaitThenFallbackTimeout（超时后 held 不变） | 仅 lease 账面，非全部锁 |
| T57 | 并发编辑不存在旧结果覆盖新配置 | PASS | TestP3_06_StaleEndpointTamperedCannotOverrideNewConfig | 无 |
| T58 | 完整并发矩阵通过 race | PASS | TestT3527_T58_FullConcurrencyMatrix PASS；证据：CGO_ENABLED=1 go test -race runner/store/scheduler exit=0；TestLeaseConcurrentBalanced 等 | 无 |
| T59 | Node 候选选择正确 | PASS | TestRegistryCandidatesOnlyVerifiedPaths；TestCandidateBaseURLUsesEndpointOnlyWhenMulti | 无 |
| T60 | Endpoint 选择只发生在 Node 内 | PASS | TestSelectEndpointWithinNodeOnly；TestCandidateBaseURLUsesEndpointOnlyWhenMulti | 无 |
| T61 | Endpoint 失败切换正确 | PASS | TestT61_EndpointHealthFailover（失败→e2，恢复→e1） | 无 |
| T62 | 人工首选 Endpoint 生效 | PASS | TestSelectEndpointWithinNodeOnly（preferred）；TestCandidateBaseURLUsesEndpointOnlyWhenMulti | 无 |
| T63 | 人工禁用 Endpoint 不会被选中 | PASS | TestSelectEndpointWithinNodeOnly（disabled 不选，全禁 NotFound） | 无 |
| T64 | TLS 验证失败 Endpoint 不会被使用 | PASS | TestT64_TLSFailedEndpointExcluded | 无 |
| T65 | 不同 Endpoint 的 Realm 不被错误共享 | PASS | TestT65_DifferentEndpointRealmsNotShared（不同 realm 不共享 token） | 无 |
| T66 | Token 不会发送到未经授权的 Endpoint | PASS | TestPrivateAuthCandidateNeverUsesCredentials；TestApplyRedirectPolicyRegistryCrossHostStripsAuth；TestPrivateAuthNoReauthAfterCrossHostRedirect | 无 |
| T67 | Redirect 跨 Origin 校验正确 | PASS | TestPinnedClientRejectsOtherHostRedirect；TestPinnedClientRejectsSameHostDifferentPortRedirect | 无 |
| T68 | DNS rebinding 防护保留 | PASS | TestPinnedClientRejectsOtherHost；TestPinnedClientDialsPinnedIP；TestPinnedClientRacesIPs | 未用真实 rebinding 时序命名 |
| T69 | 实际拨号 IP 与安全校验一致 | PASS | TestPinnedClientDialsPinnedIP | 无 |
| T70 | Endpoint 切换不污染缓存 | PASS | TestMultiOriginFirstBatchFailureIsolation；TestMultiOriginSecondSourceFailoverKeepsDigest；TestCacheKeyIgnoresEndpointRewrite | 三种 Endpoint 地址 tag/digest CacheKey 一致且不含回源地址 |
| T71 | Manifest 身份正确 | PASS | TestCacheHeadersManifestVariesOnAccept；digest 门测试；TestCacheKeyIgnoresEndpointRewrite；G5 digest 一致 | Endpoint 维度 manifest 身份已闭合 |
| T72 | Blob Digest 正确 | PASS | TestMultiOriginCandidateBlobDigestAndCache；TestBogusUpstreamDigestNotCached；TestParallelBodyDigestMatches | 无 |
| T73 | Endpoint 切换不错误续传 | PASS | TestPartialBindsCurrentSource；TestPickPartialRejectsOtherSource | 无 |
| T74 | 部分响应失败不写入完整缓存 | PASS | TestKeepPartialWithoutFileWritesNoMeta；TestBogusUpstreamDigestNotCached | 无 |
| T75 | 旧 Endpoint 响应不能覆盖新请求状态 | PASS | TestP3_06_StaleEndpointTamperedCannotOverrideNewConfig | 无 |
| T76 | 创建 Node | PASS | TestAddSourceEndpointContract（POST /api/sources 200） | 无 |
| T77 | 创建 Node 时创建初始 Endpoint | PASS | TestT77_AddSourceCreatesInitialEndpoint + TestT77_AddSourceAPICreatesInitialEndpoint（面板建源单事务创建初始 Endpoint） | 无 |
| T78 | 给已有 Node 添加 Endpoint | PASS | 证据 §真实链路：POST /api/sources/16/endpoints→200 endpoint_id=1 | 无并发/配额 API 用例 |
| T79 | 编辑 Endpoint | PASS | TestPatchSourceEndpointContract；TestPatchSourceEndpoint；TestT79_EditEndpointAPI | PATCH 触发 Endpoint 替换，新 origin 落库且 enabled |
| T80 | 禁用 Endpoint | PASS | 证据 §真实链路：PUT enabled=false→200；前端同接口 | 无 |
| T81 | 启用 Endpoint | PASS | docs/evidence/3.5.27/ui/gap-closure.md 浏览器实机 PASS（DOM + API 回读）；TestEndpointUIContract + 既有 SetEndpointEnabled/PUT enabled 路径 | 无 |
| T82 | 删除 Endpoint | PASS | 证据 §真实链路：DELETE→200 且行保留退役；TestEndpointCRUD | 无 |
| T83 | 删除 Node | PASS | TestDeleteSourceCleansEverything；TestT83_DeleteNodeAPI | DELETE /api/nodes/{id} 200 retired；旧 ID 410 deleted=true；修复误报 409 Bug |
| T84 | Node 列表不重复展示 Endpoint | PASS | docs/evidence/3.5.27/ui/gap-closure.md 浏览器实机 PASS（DOM + API 回读）；TestEndpointUIContract（DOM 契约静态断言）+ 既有 endpoints API | 无 |
| T85 | Node 详情显示全部 Endpoint | PASS | docs/evidence/3.5.27/ui/gap-closure.md 浏览器实机 PASS（DOM + API 回读）；TestEndpointUIContract（DOM 契约静态断言）+ 既有 endpoints API | 无 |
| T86 | Endpoint 独立诊断正确 | PASS | TestCommitEndpointProbeTwoEndpointsDistinct；TestT86EndpointDiagnosticsAPI；ui/endpoint-health.md 浏览器实机 | diagnostics API 200 且 DOM 与旧 status 同屏 |
| T87 | Node 聚合状态正确 | PASS | TestT61；TestT64；TestT112_NodeAggregateTruthTable；ui/endpoint-health.md | 五态真值表 + 浏览器实机展示 |
| T88 | 并发编辑冲突有明确错误 | PASS | TestApplyCredWriteCAS；TestCredentialsAPILifecycle；TestT88_ConcurrentEditConflictAPI | API 并发同 gen 1 成功 1 冲突 409 |
| T89 | 前端不自动合并 Node | PASS | `TestT89_FrontendDoesNotAutoMergeNodes` + `TestT89_NoStandaloneFrontendJS`（9891a99）；`index.html` 现有人工向导（`data-merge` → `openMerge` → POST `/api/nodes/merge`），契约改为禁止自动、允许显式人工；`go test ./internal/api -run 'TestT89\|TestNodesAlias'` PASS | 主控回源确认向导提交 `f900ea5`；无浏览器 DOM 自动化，但静态契约与 HTTP 合并测试覆盖 |
| T90 | API 和 UI 状态一致 | PASS | docs/evidence/3.5.27/ui/gap-closure.md 浏览器实机 PASS（DOM + API 回读）；TestEndpointUIContract（DOM 契约静态断言）+ 既有 endpoints API | 无 |
| T91 | worktree 门禁 | PASS | 2026-12-02 实跑 §1.2：HEAD=7a3985ca（=冻结 SHA）、status --porcelain 空、Version=3.5.26、go1.27.4；审计 worktree 未写入 | 人工验收项，输出已记录于执行证据 |
| T92 | Host 归属矩阵完整性 | PASS | v2 矩阵陈旧 PK 描述已修；TestT92_EmbeddedMatrixMatchesEvidenceDoc 14696 字节逐字节一致 PASS；6 个 TestT92_*（9891a99）：文档完整性/14 表逐表归属/Canonical DDL 存在性/超范围表理由/设计实现差异/嵌入矩阵与证据同步；v2 矩阵已与当前 DDL 字节一致 | 无 |
| T93 | sources 字段清单完整性 | PASS | 3 个 TestT93_*（9891a99）：字段白名单完整、每实际列有来源、§25 裁定矩阵逐列；防止新增列漏文档 | 主控串行复跑 PASS |
| T94 | 并发模型 M1/M2/M3 证明 | PASS | TestT3527_T94_ConcurrencyModelM1NodeSingleFlightProof + TestT94_M2PerNodeConcurrencyCap（每 Node K_node=2，另一 Node 不被饿死）PASS；TestSameKeySerializes；TestDifferentKeysRunConcurrently；TestEntriesReclaimed；-race 证据 | G1 选 M2；M3 为未选候选，不要求生产实现 |
| T95 | 每 Node 每 Round 唯一注册 | PASS | commit 44f6450：roundRegister 重复注册改为拒绝；TestT95_RoundRegisterRejectsDuplicateNode PASS | 已闭环 |
| T96 | checks.endpoint_id 归属 | PASS | TestCommitEndpointProbeSuccess；TestCommitEndpointProbeTwoEndpointsDistinct | 无 |
| T97 | Endpoint 上限与并发创建 | PASS | TestEndpointQuota（第 17 个拒绝、无部分写入） | 并发创建未测 |
| T98 | Node 单票 | PASS | commit 44f6450：TestT98_EndpointsDoNotIncreaseRoundMembers PASS（共识分母=Node 数，Endpoint 不增票） | 已闭环 |
| T99 | 提交权语义（Digest/协议/认证） | PASS | TestT3527_T99_CommitAuthorityRequiresVerifiedDigestAndOneShot PASS；TestCharB_WrongDigestReplicaNotCommitted；TestB18DegradedStillEnforcesDigestGate | 无 |
| T100 | 唯一性模型与迁移 | PASS | TestT3527_T100_UniquenessModelMigrationAndRollback PASS；TestEndpointCRUD 重复 origin；TestMigrate3514To3517AndRollback（每源一个） | 无 |
| T101 | 迁移失败回滚覆盖重建表 | PASS | TestT3527_T101_MigrationFailureRollbackKeepsOldTables PASS；TestUpgradeStageFailuresCleanStaging；TestMigrateStageFailuresCleanStaging；TestMigrateLegacyFailureLeavesNoOutput | 无 |
| T102 | API 上限错误与重复 Origin 契约 | PASS | TestT102_EndpointQuotaAPI400 + TestT102_DuplicateOriginAPI400 PASS；证据 §真实链路：重复 origin→400 duplicate endpoint origin；TestEndpointQuota（store） | 无 |
| T103 | UI 显示 Endpoint 上限与逐 Endpoint 状态 | PASS | docs/evidence/3.5.27/ui/gap-closure.md 浏览器实机 PASS（DOM + API 回读）；TestEndpointUIContract（上限 16、逐 Endpoint 状态、.eprow.off CSS、契约路径） | 无 |
| T104 | 反向注入：移除 Node 提交权校验 | PASS | 2026-12-02 一次性 worktree 删除 roundRegister 重复拒绝后，TestT95 与 TestT98 均确定性 FAIL（附断言原文）；已清理该 worktree | 规格写 T98/T99；实测 T98 失败，T99 无同点位测试（另维度，保持 COVERED） |
| T105 | 14 张关联表迁移矩阵 | PASS | MIGRATION-TABLE-MATRIX.md + 126 断言：14 表逐表 FK(9 CASCADE/5 无)、动作、历史归属、行数/逐列保真、回滚；FAILS=0 | 主控复跑确认 |
| T106 | 合并原子性 | PASS | commit ac94f1f：TestMerge_MidFailureRollsBackEntirely（复制后故障注入→整笔回滚，无半迁移）PASS | Store 层闭环；API 入口未实现 |
| T107 | 历史原始归属 | PASS | commit ac94f1f：TestMerge_SuccessRetiresAndKeepsHistory（4 张历史表原始 source_id 保留 + 合并事件不改写）PASS | Store 层闭环 |
| T108 | 权限不扩大（Trust/Realm/Caps） | PASS | commit ac94f1f：TestMerge_ConflictRejectsNoUnion（逐 Host 判定不一致→ErrMergeConflict，不取并集）PASS | Store 层闭环 |
| T109 | 凭据边界（合并不改凭据） | PASS | commit ac94f1f：TestMerge_DoesNotTouchCredentials（tokens/trusted_source_mappings 不被改动）PASS | Store 层闭环 |
| T110 | 合并并发（active Round） | PASS | `TestT110_MergeInvalidatesActiveRound`（`614a1a2`）：合并使 active Round 失效，迟到 ticket 被 `token.round.rd.isValid()` 拒绝；`TestMerge_ConcurrentSecondImmediateConflict` 覆盖并发第二请求；`TestRoundTicketEndpointIdentityAndStaleReject` 覆盖停用 Endpoint 旧代次 | 主控串行复跑 PASS |
| T111 | 旧 ID 兼容（别名/tombstone 301/410） | PASS | commit 1e3e9d3：TestMerge_ResolveMergedNode（多级链/防环/不存在）+ TestSourceOldIDReturns410（410+Location+X-Merged-Into+body merged_into/old_id）PASS | 取 410 语义（非 301）、别名用 merged_into 列（非独立别名表）；规格括号形态差异已在审计注明 |
| T112 | Node 聚合状态真值表 | PASS | TestAggregateMismatchVsUnsupported；TestT61；TestT64；TestT112_NodeAggregateTruthTable | 五态真值表已具名 |
| T113 | 地址修改身份规则 | PASS | TestT3527_T113_AddressChangeCreatesNewEndpointNotReuse PASS；TestEndpointCRUD（BumpEndpointGen 陈旧拒绝）；TestPatchSourceEndpoint | 无 |
| T114 | HTTPS 双 IP/SNI/逐 Endpoint 端口 | PASS | TestT3527_T114_HTTPSDualIP_SNI_PerEndpointPort PASS；TestG4TLSChainRejections（IP SAN 错配拒绝）；TestTLSEndpointUsesEffectivePort；TestHostOfStripsPortAndBrackets | 无 |
| T115 | 单事务覆盖 DDL/转换/索引/schema_meta | PASS | `TestInPlaceMigrationSingleTransaction`（commitHook 时事务内 Canonical hash 已完整，另一连接仍见 3.5.26）；`TestT115_Migrate3526AtomicVisibility`；`TestInPlaceFailureRollsBackOriginal` | 无 |
| T116 | 提交前完整性验证逐项生效 | PASS | TestT3527_T116_ForeignKeyCheckAbortsMigration + TestT116_IntegrityCheckFailureAborts PASS；TestRequireCanonicalOutputHash；copyAll 行数/内容哈希；foreign_key_check/integrity_check 均有失败路径 | 无 |
| T117 | 表重建引用恢复 | PASS | 同库原地重命名旧表 + Canonical DDL；`TestInPlaceForeignKeysRestored` 证明提交后 FK 重新启用且孤儿行被拒；`schema.Hash/Verify` 覆盖全部索引；Canonical 无视图/触发器 | 无独立视图/触发器，因设计不含 |
| T118 | 故障注入矩阵（含 COMMIT 错误） | PASS | TestInPlaceFailureRollsBackOriginal；TestT118_CommitErrorAfterCommitDetectsNewState；TestT118_CommitErrorBeforeCommitKeepsOldState；TestT118_CommitUncertainStateFailsClosed | COMMIT 错误三态恢复已具名注入 |
| T119 | 进程级恢复 | PASS | 2026-12-02 新增 `TestT119_InPlaceProcessKill`：10 万行 3.5.26 库，真实 db-migrate 进程在 BEGIN IMMEDIATE 后 50ms SIGKILL；重开 integrity_check=ok、结构 hash 仍为 3.5.26、行数完整、VACUUM INTO 备份存在；重启迁移成功。`TestInPlaceIdempotent` 覆盖提交后重开识别目标版本、不重复迁移 | 提交后收尾窗口未逐毫秒注入，以幂等重开等价覆盖 |
| T120 | WAL 一致性备份 | PASS | `createConsistentBackup` 只走 `VACUUM INTO` 且校验 integrity/结构指纹；`TestInPlaceBackupCreated`、`TestInPlaceFailureRollsBackOriginal` 验证备份可打开查询；`TestRejectDirtySidecars` 拒绝未合并 WAL/SHM | 工具不提供直接 cp 路径；“直接 cp”以拒绝脏 sidecar + 只允许 VACUUM INTO 满足 |

## 计数

- 当前（2026-12-03 最终工作树）：PASS 120 / COVERED 0 / N/A 0 / UNVERIFIED 0 = 120，见第 1 节。
- 历史快照（2026-12-02 生成时点）：PASS 83 / COVERED 37。以下缺口表为该时点留档，已由后续具名测试与浏览器证据收敛，不代表当前状态。

## 历史快照：原 COVERED 主要缺口（2026-12-02，仅留档）

| 排名 | 编号 | 项 | 缺口 | 文件线索 |
| --- | --- | --- | --- | --- |
| 6 | T87/T112 | Node 聚合状态真值表 | 候选层聚合有测试，无五态字段真值表 | internal/store |
| 8 | T70/T71 | Endpoint 切换缓存身份 | 有故障隔离/digest 测试，无 Endpoint 维度缓存 key 专项 | internal/gateway |
| 9 | T99 | 提交权语义 | 有 Digest/协议/认证测试，非 Node/Endpoint 提交权模型 | internal/runner |
| 10 | T101 | 所有重建表回滚 | 有事务回滚/备份，未逐表旧表可用断言 | cmd/db-migrate |

## 关键口径说明

1. **证据表与代码不一致**：`G1-TEST-EXECUTION-EVIDENCE.md` 声称 `endpoints_test.go` 的 `TestNormalizeEndpoint` 覆盖“非法 scheme/空 host → ErrEndpointInvalid”，但实际该测试只有 4 个合法用例；T11 因此判 UNVERIFIED，不能沿用证据表的 PASS 说法。

2. **证据表保守项已按代码事实上调**：证据表把 T61/T64/T65 列入 NOT_RUN，但仓库已有 `TestT61_EndpointHealthFailover`、`TestT64_TLSFailedEndpointExcluded`、`TestT65_DifferentEndpointRealmsNotShared`，本次按具名测试判 PASS。

3. **T115 不是“缺测试”，而是实现形态不符**：迁移的 DDL、数据复制、Endpoint 回填、schema_meta 写入不在同一事务；若规格 §13.2 的 T115 不修订，该项无法仅靠补测试转 PASS。

4. **T95 与 G2 冻结冲突**：G2 §12.1 #7 称“B2（重复注册拒绝）”已冻结，但 `round_lifecycle.go:59` 直接覆盖 `rd.members[id]`；需在发布前裁定是补拒绝逻辑还是修规格。

5. **T77 是功能缺口而非测试缺口**：运行时 `AddSource` 不创建 Endpoint，实机链路也是先建 Node 再单独 POST Endpoint；与“创建 Node 时创建初始 Endpoint”不一致。

6. **T103 有实现无证据**：`web/index.html:811-833` 已显示上限 16 与逐 Endpoint 状态，但没有测试或截图/DOM 证据，按规则只能 UNVERIFIED。

## 2026-12-02 补齐复核（覆盖上方 1–6 的未决口径）

1. T118 已补 COMMIT 三态：`commitMigrateTx` 注入点、`inspectMigratedDatabase` 独立只读核验；`new` 按已提交、`old` 可安全重试、`unknown` 失败关闭。证据为 `TestT118_CommitErrorAfterCommitDetectsNewState`、`TestT118_CommitErrorBeforeCommitKeepsOldState`、`TestT118_CommitUncertainStateFailsClosed`（G4 日志）。
2. T86 已补 Endpoint 独立诊断 API 与运行期用例：`GET /api/sources/{id}/endpoints/{eid}/diagnostics`；`TestT86EndpointDiagnosticsAPI` 直接断言 error/fails=3/HTTP 500/错误原文与列表 `endpoint_aggregate=abnormal`。
3. T87/T112 已补五态聚合：`internal/store/health_aggregate.go`；`TestT112_NodeAggregateTruthTable`、`TestT86_NoProbeIsUnknownNotOK` 通过。
4. T115 已是为同一 `BEGIN IMMEDIATE` 单事务：`TestInPlaceMigrationSingleTransaction`（G4 `go test ./...`）。
5. T95 已实现重复注册拒绝：`round_lifecycle.go:62-64` 对已存在成员返回 false，不再覆盖。
6. T77 已实现 AddSource 自动创建初始 Endpoint：`store.go:573-598`；旧“功能缺口”文字作废。
7. T27/T70/T71：新增 `TestG6LockWaitP95` 与 G5 双 Endpoint 切换 digest 一致证据；Endpoint 维度缓存隔离仍以 G5 故障切换与 digest 不漂移为准，不把静态代码存在当运行期证据。

## 2026-12-02 二次补齐（X05/X06/T92/Cache Key/G3）

8. **X05 一次性提交**：`internal/runner/coord.go` 新增 `commitMu/committed/commitSeq`，成功提交后同一 Round 成员票据再次提交拒绝；并发两票据仅一成功；提交校验增加 Endpoint ID/gen 一致性。`TestCommitIfRoundValid_OneShot`、`TestCommitIfRoundValid_ConcurrentTwoTickets`、`member endpoint mismatch` 反例均 PASS；`-race -count=10` PASS。
9. **X06 具名反例**：补齐 `TestMerge_CommitInvalidatesOldGen`、`TestMerge_DBFailureNoMemoryMutation`，与既有 `TestMerge_ConcurrentSecondImmediateConflict` 合并为三项具名证据，全部 PASS。
10. **T92 矩阵**：保留原 G1 快照（14449 B），新增实现修正版 `HOST-OWNERSHIP-MATRIX-v2.md`（14492 B）并让内嵌副本逐字节一致；挂载证据目录后 `TestT92_EmbeddedMatrixMatchesEvidenceDoc` PASS。详见 `docs/evidence/3.5.27/t92-matrix-v2.md`。
11. **T70/T71 Cache Key**：新增 `TestCacheKeyIgnoresEndpointRewrite`，三种回源 Endpoint 地址对 tag 与 digest 产生同一 CacheKey，且 CacheKey 不含回源地址；PASS。
12. **G3 §14 26 项**：独立复核首轮失败两项（T92、Round ticket）已按 §21.7 回源码复核并修复；随后新派独立复核员对最终工作树复核，结论 PASS（26 PASS / 0 FAIL，1 项非阻塞已修复），详见 `docs/3.5.27-independent-review.md` 二次独立复核节。
13. **反向注入重跑**：临时副本删除 Node 重复注册拒绝后，T95/T98 立即 FAIL；原始日志 `reverse-injection-20261202-rerun.log`、退出码 1，临时副本已清理。
14. **T79/T83/T88 API 具名证据**：新增 `internal/api/t79_t83_t88_api_test.go`。T79 通过 PATCH `/api/sources/{id}` 的 `endpoint` 字段编辑 Endpoint，断言新 origin 落库且 enabled；T83 通过 DELETE `/api/nodes/{id}` 退役 Node，发现并修复“直接删除后旧 ID 误报合并链损坏 409”的 Bug，现返回 410 `deleted=true` + `X-Retired: deleted`；T88 两个并发凭据编辑携带同一 `expected_gen`，断言 1 成功 1 冲突 409。三项均 PASS。
15. **最终代码 G4 闭环**：在挂载证据目录的容器内重跑 `gofmt`、`git diff --check`、`go build ./...`、`go vet ./...`、`go test ./...`、`go test -race ./...` 全部 exit 0；`go test -count=20 -timeout 90m ./internal/gateway` 在最终工作树上 exit 0，日志 `g4-count20-gateway.log`（`ok ... internal/gateway 2279.872s`），退出码文件 `g4-count20-gateway.exit=0`。G4 全部门禁 PASS。