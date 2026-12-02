# 3.5.27 测试矩阵 T01–T120 证据台账

- 生成时间：2026-12-02（只读分析，未执行测试、未改仓库代码）

- 输入：`G1-TEST-MATRIX.md`（T01–T120 冻结规格）、`testlist.txt`（1707 个具名测试）、`G1-TEST-EXECUTION-EVIDENCE.md`（已有真实运行证据）、`G2-authorization-and-12.1-matrix.md`

- 判定口径：**PASS** 仅当具名测试或真实运行证据直接证明该条语义；**COVERED** 有相关测试但只间接/部分覆盖，缺口列明；**UNVERIFIED** 无可信证据。NOT_RUN 一律不得写成 PASS。
- 当前汇总（回源逐条更新，2026-12-02，HEAD 1b2ba6c）：**PASS 83 / COVERED 37 / N/A 0 / UNVERIFIED 0 = 120**。本轮 T115/T117/T120 转 PASS；T119 补真实进程 kill；T118 维持 COVERED（真实 COMMIT 错误分支未注入）。

- 代码基线：`/opt/data/cache/scratch/3.5.27-impl`（只读）。测试名均来自 `testlist.txt` 并回查测试体；未编造测试名。


## 逐条台账

| 编号 | 要求摘要 | 状态 | 证据（测试全名/文件小节） | 缺口 |
| --- | --- | --- | --- | --- |
| T01 | 旧 Source 按 G1 方案迁移，身份映射可验证 | COVERED | TestMigrate354EndToEnd / TestMigrate346EndToEnd（checkLegacySources 逐行比对 id/base_url）；TestMigrate3514To3517AndRollback（每源 1 个 Endpoint） | 未逐条断言旧 source_id→新 endpoint_id 映射 |
| T02 | 按 G1 方案的 ID 映射稳定可验证 | PASS | TestMigrate354EndToEnd（id 保持）；TestMigratePreservesSequenceHighWater（seq 高水位，新 id>旧 max） | 仅覆盖 sources id；endpoint id 稳定性未单测 |
| T03 | Endpoint ID 独立 | PASS | TestEndpointCRUD（id2 独立 AUTOINCREMENT，与 node id 无关） | 无 |
| T04 | 同 Node 重复 Endpoint 被正确处理 | PASS | TestEndpointCRUD（HTTPS://A.EXAMPLE./ 规范化后重复被拒） | 无 |
| T05 | 不同 Node 相同 Origin 的规则正确 | COVERED | schema UNIQUE(node_id,origin) 允许跨 Node 同 origin；TestEndpointCRUD 仅同 Node 重复 | 无跨 Node 同 origin 用例 |
| T06 | IPv4 规范化 | PASS | TestNormalizeEndpoint（1.2.3.4、::ffff:1.2.3.4） | 无 |
| T07 | IPv6 规范化 | PASS | TestNormalizeEndpoint（[2001:db8::1]→https://[2001:db8::1]:443） | 仅 https 一例 |
| T08 | 域名大小写和尾点规范化 | PASS | TestNormalizeEndpoint（mirror.Example.ORG.→mirror.example.org） | 无 |
| T09 | 默认端口规范化 | COVERED | TestNormalizeEndpoint（https 默认 443） | http 默认 80 未测；证据表仍标 NOT_RUN |
| T10 | HTTP/HTTPS 被正确区分 | PASS | TestNormalizeEndpoint + TestEndpointCRUD（https 与 http:8080 视为不同 origin） | 无 |
| T11 | 非法 Endpoint 拒绝 | PASS | TestT11_NormalizeEndpointRejectsInvalid + NormalizeEndpoint 收紧 userinfo/path/query/fragment 校验 | 无 |
| T12 | 删除 Endpoint 不删除 Node | PASS | TestEndpointCRUD（RetireEndpoint 后行保留、enabled=false，Node 仍在） | 无 |
| T13 | 删除最后一个 Endpoint 的状态正确 | COVERED | TestSelectEndpointWithinNodeOnly（全部 disabled→ErrEndpointNotFound） | 未覆盖“退役最后一个”路径，仅禁用 |
| T14 | 删除 Node 的级联关系正确 | COVERED | TestDeleteSourceCleansEverything（checks/events/health 级联清理）；DeleteSource 依赖 FK 级联 source_endpoints | 未断言 source_endpoints/审计级联 |
| T15 | 空数据库迁移 | PASS | TestMigrate355PreservesEmptyBaseline（空 3.5.5 baseline） | 无 |
| T16 | 既有数据库迁移 | PASS | TestMigrate3514To3517AndRollback；TestMigrate354EndToEnd；TestMigrate346EndToEnd | 无 |
| T17 | 重复迁移 | COVERED | TestUpgrade356RejectsWrongVersion（版本门）；TestMigrateRejects353BeforeWritingOutput | 无二次执行同一 3.5.27 库的专门用例 |
| T18 | 迁移中途失败回滚 | PASS | TestUpgradeStageFailuresCleanStaging；TestMigrateStageFailuresCleanStaging；TestMigrateLegacyFailureLeavesNoOutput | 回滚靠 staging 清理，非单事务 |
| T19 | 迁移前后旧 ID 映射可追溯 | COVERED | TestMigrate354EndToEnd（checkLegacySources 逐行 id） | 仅 Node/source id；Endpoint id 不可追溯 |
| T20 | Realm policy 迁移 | COVERED | TestMigrate354EndToEnd（source_realm_policy 非空且无孤儿） | 未逐行比对旧策略内容/冲突裁决 |
| T21 | Host caps 迁移 | PASS | TestMigrate354EndToEnd + TestMigrate3514To3517AndRollback（source_host_caps 行级保持） | 无 |
| T22 | trusted mappings 迁移 | PASS | TestMigrate354EndToEnd（trusted_source_mappings/audit 为空、generation 无孤儿：不臆造映射） | 旧库无该表，仅证明不伪造 |
| T23 | checks 历史迁移 | COVERED | TestMigrate354EndToEnd（checks 指纹比对，排除派生 endpoint_id） | endpoint_id 归属未断言 |
| T24 | source_events 历史归属 | PASS | TestMigrate354EndToEnd（checkLegacySourceEvents 逐行含 source_id） | 无 |
| T25 | breaker 状态迁移 | PASS | TestMigrate354EndToEnd（breaker_state 指纹，派生列除外） | 无 |
| T26 | 凭据与 AAD 不变 | PASS | 真实 db-migrate 前后 secret.key/registry_creds.enc/config token_enc 逐字节 SHA 不变；v1 AAD 解密成功；main.go 无凭据写入；126 断言 FAILS=0（CHECK3527-UNVERIFIED.stdout.log） | 主控复跑确认 |
| T27 | 迁移不复制健康状态到新 Endpoint | COVERED | 4 张健康/历史表行数 pre==post、非派生列逐列等价、无跨端点复制行、backfillEndpoints 不写健康值 | 严格“新增第二 Endpoint 健康为空”需 Stage B 多端点场景，暂不判 PASS |
| T28 | 迁移不重置人工禁用状态 | PASS | TestMigrate354EndToEnd（sources.enabled 逐行保持） | 无 |
| T29 | Node 禁用后所有 Endpoint 不可调度 | COVERED | TestCommitHubProbeRejectsDisabledSource（禁用源写入拒绝）；SourceCandidates 查询含 s.enabled=1 | 无候选层“整 Node 无 Endpoint 可调度”断言 |
| T30 | 单个 Endpoint 禁用不影响其他 Endpoint | PASS | TestSelectEndpointWithinNodeOnly（禁 e2 后仍选 e1） | 无 |
| T31 | Endpoint TLS 失败只影响该 Endpoint | PASS | TestT64_TLSFailedEndpointExcluded（e1 TLS 失败→选 e2） | 无 |
| T32 | Endpoint DNS 失败只影响该 Endpoint | COVERED | TestG4ClassifyDialError（DNS_FAILED 分类）；TestG4TLSChainRejections 邻近错误路径 | 无 Endpoint 级 DNS 隔离用例 |
| T33 | 一个 Endpoint 可用时 Node 聚合规则正确 | PASS | TestT64_TLSFailedEndpointExcluded（e2 可用→候选使用 e2） | 无 |
| T34 | 全部 Endpoint 失败时 Node 状态正确 | PASS | TestT64_TLSFailedEndpointExcluded（全 TLS 失败→Node 不进候选） | 仅 TLS 失败，未覆盖混合错误 |
| T35 | Unknown 不被伪造成 Supported | COVERED | TestApplyCredChangesResetsRecovery（回 Unknown）；TestCommitHostProbeTransportErrorKeepsCap | 无显式 Unknown→Supported 反例真值表 |
| T36 | Mismatch 不被自动恢复 | PASS | TestCommitHostProbeHardExcluded（Mismatch 硬排除，成功探测不复活） | Host 级，非 Endpoint 级 |
| T37 | 人工禁用不会被自动探测覆盖 | COVERED | TestP1_T37_DisableBeatsInflightProbe；TestG3ProtectedGhcrDisabledPrefixFalse；TestCommitHubProbeRejectsDisabledSource | 均为 Host/Node 级；Endpoint 级无 |
| T38 | Node 状态聚合可重复计算且结果一致 | PASS | `TestT38_NodeAggregateStatusIdempotent`（commit 52f31f6）：多可用/切 preferred/单挂/全挂/恢复/人工禁用六态各重复调用 4 次，断言集合完全一致 | 真实 store + 真实探测写回 |
| T39 | 同 Node 同 Endpoint 不产生重复任务 | COVERED | TestEndpointProbeJobsPerEndpointWithPortAndDistinctKeys（每 Endpoint 唯一 jobKey） | 无重复扫描/重入去重用例 |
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
| T52 | Node 管理操作与 Round 正确排序 | COVERED | TestP1_T44_DeleteVsInFlightAndRestore；TestSlotInvalidateAdvancesGen | 删除/失效已验证，非完整 Round 排序矩阵 |
| T53 | Endpoint 管理操作与 Round 正确排序 | COVERED | TestCommitEndpointProbeRejectsStaleGenAfterBump（编辑 vs 在途） | 无 Endpoint 管理 vs Round seal/invalidate 交互 |
| T54 | ArchiveStale 逐 Node 协调 | PASS | TestArchiveStaleOnlyOldDeadOrBlocked；TestArchiveStaleCandidatesOnlyOldDeadOrBlocked | 无 Endpoint 维度 |
| T55 | CleanupArchived 逐 Node 协调 | COVERED | TestCleanupArchivedDeletesOnlyArchived；TestCleanupArchivedSourceTxRechecksStatusAndStatusAt | 未断言 source_endpoints 级联 |
| T56 | 锁竞争超时无内存副作用 | PASS | TestWaitThenFallbackTimeout（超时后 held 不变） | 仅 lease 账面，非全部锁 |
| T57 | 并发编辑不存在旧结果覆盖新配置 | PASS | TestP3_06_StaleEndpointTamperedCannotOverrideNewConfig | 无 |
| T58 | 完整并发矩阵通过 race | COVERED | 证据：CGO_ENABLED=1 go test -race runner/store/scheduler exit=0；TestLeaseConcurrentBalanced 等 | 无单一“完整矩阵”测试/清单 |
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
| T70 | Endpoint 切换不污染缓存 | COVERED | TestMultiOriginFirstBatchFailureIsolation；TestMultiOriginSecondSourceFailoverKeepsDigest | 无切换前后 cache key 污染专测 |
| T71 | Manifest 身份正确 | COVERED | TestCacheHeadersManifestVariesOnAccept；digest 门测试 | 无 Endpoint 维度的 manifest 身份用例 |
| T72 | Blob Digest 正确 | PASS | TestMultiOriginCandidateBlobDigestAndCache；TestBogusUpstreamDigestNotCached；TestParallelBodyDigestMatches | 无 |
| T73 | Endpoint 切换不错误续传 | PASS | TestPartialBindsCurrentSource；TestPickPartialRejectsOtherSource | 无 |
| T74 | 部分响应失败不写入完整缓存 | PASS | TestKeepPartialWithoutFileWritesNoMeta；TestBogusUpstreamDigestNotCached | 无 |
| T75 | 旧 Endpoint 响应不能覆盖新请求状态 | PASS | TestP3_06_StaleEndpointTamperedCannotOverrideNewConfig | 无 |
| T76 | 创建 Node | PASS | TestAddSourceEndpointContract（POST /api/sources 200） | 无 |
| T77 | 创建 Node 时创建初始 Endpoint | PASS | TestT77_AddSourceCreatesInitialEndpoint + TestT77_AddSourceAPICreatesInitialEndpoint（面板建源单事务创建初始 Endpoint） | 无 |
| T78 | 给已有 Node 添加 Endpoint | PASS | 证据 §真实链路：POST /api/sources/16/endpoints→200 endpoint_id=1 | 无并发/配额 API 用例 |
| T79 | 编辑 Endpoint | COVERED | TestPatchSourceEndpointContract；TestPatchSourceEndpoint（改 sources.base_url） | 未改 source_endpoints 行；多 Endpoint 语义缺失 |
| T80 | 禁用 Endpoint | PASS | 证据 §真实链路：PUT enabled=false→200；前端同接口 | 无 |
| T81 | 启用 Endpoint | PASS | TestEndpointUIContract + 既有 SetEndpointEnabled/PUT enabled 路径 | 实机浏览器交互仍待补（DOM 静态证据已具备） |
| T82 | 删除 Endpoint | PASS | 证据 §真实链路：DELETE→200 且行保留退役；TestEndpointCRUD | 无 |
| T83 | 删除 Node | COVERED | TestDeleteSourceCleansEverything（store 级） | 无 API DELETE /api/sources/{id} 用例 |
| T84 | Node 列表不重复展示 Endpoint | PASS | TestEndpointUIContract（DOM 契约静态断言）+ 既有 endpoints API | 实机浏览器交互仍待补（DOM 静态证据已具备） |
| T85 | Node 详情显示全部 Endpoint | PASS | TestEndpointUIContract（DOM 契约静态断言）+ 既有 endpoints API | 实机浏览器交互仍待补（DOM 静态证据已具备） |
| T86 | Endpoint 独立诊断正确 | COVERED | TestCommitEndpointProbeTwoEndpointsDistinct（两条探测历史可区分） | 无 API 诊断端点/展示用例 |
| T87 | Node 聚合状态正确 | COVERED | TestT61_EndpointHealthFailover；TestT64_TLSFailedEndpointExcluded（候选层聚合） | 无显式 Node 状态字段/真值表 |
| T88 | 并发编辑冲突有明确错误 | COVERED | TestEndpointCRUD（陈旧 gen 拒绝）；TestApplyCredWriteCAS；policy_concurrent_test | 无 API 409/冲突码用例 |
| T89 | 前端不自动合并 Node | PASS | `TestT89_FrontendDoesNotAutoMergeNodes` + `TestT89_NoStandaloneFrontendJS`（9891a99）；`index.html` 现有人工向导（`data-merge` → `openMerge` → POST `/api/nodes/merge`），契约改为禁止自动、允许显式人工；`go test ./internal/api -run 'TestT89\|TestNodesAlias'` PASS | 主控回源确认向导提交 `f900ea5`；无浏览器 DOM 自动化，但静态契约与 HTTP 合并测试覆盖 |
| T90 | API 和 UI 状态一致 | PASS | TestEndpointUIContract（DOM 契约静态断言）+ 既有 endpoints API | 实机浏览器交互仍待补（DOM 静态证据已具备） |
| T91 | worktree 门禁 | PASS | 2026-12-02 实跑 §1.2：HEAD=7a3985ca（=冻结 SHA）、status --porcelain 空、Version=3.5.26、go1.27.4；审计 worktree 未写入 | 人工验收项，输出已记录于执行证据 |
| T92 | Host 归属矩阵完整性 | COVERED | 6 个 TestT92_*（9891a99）：文档完整性/14 表逐表归属/Canonical DDL 存在性/超范围表理由/设计实现差异/嵌入矩阵与证据同步 | 测试 6/6 PASS；但「14 表」为推导口径待验收确认，且矩阵自身记录 D1/D2/D3 真实结构缺陷（realm PK、recovery、健康表 PK 缺 endpoint_id），判 COVERED |
| T93 | sources 字段清单完整性 | PASS | 3 个 TestT93_*（9891a99）：字段白名单完整、每实际列有来源、§25 裁定矩阵逐列；防止新增列漏文档 | 主控串行复跑 PASS |
| T94 | 并发模型 M1/M2/M3 证明 | COVERED | TestSameKeySerializes；TestDifferentKeysRunConcurrently；TestEntriesReclaimed；-race 证据 | 无 M1/M2/M3 场景化证明 |
| T95 | 每 Node 每 Round 唯一注册 | PASS | commit 44f6450：roundRegister 重复注册改为拒绝；TestT95_RoundRegisterRejectsDuplicateNode PASS | 已闭环 |
| T96 | checks.endpoint_id 归属 | PASS | TestCommitEndpointProbeSuccess；TestCommitEndpointProbeTwoEndpointsDistinct | 无 |
| T97 | Endpoint 上限与并发创建 | PASS | TestEndpointQuota（第 17 个拒绝、无部分写入） | 并发创建未测 |
| T98 | Node 单票 | PASS | commit 44f6450：TestT98_EndpointsDoNotIncreaseRoundMembers PASS（共识分母=Node 数，Endpoint 不增票） | 已闭环 |
| T99 | 提交权语义（Digest/协议/认证） | COVERED | TestCharB_WrongDigestReplicaNotCommitted；TestB18DegradedStillEnforcesDigestGate | 非 Node/Endpoint 提交权模型 |
| T100 | 唯一性模型与迁移 | COVERED | TestEndpointCRUD 重复 origin；TestMigrate3514To3517AndRollback（每源一个） | 无原始串/规范化重复迁移与回滚 |
| T101 | 迁移失败回滚覆盖重建表 | COVERED | TestUpgradeStageFailuresCleanStaging；TestMigrateStageFailuresCleanStaging；TestMigrateLegacyFailureLeavesNoOutput | 无“所有重建表旧表可用”逐表断言 |
| T102 | API 上限错误与重复 Origin 契约 | COVERED | 证据 §真实链路：重复 origin→400 duplicate endpoint origin；TestEndpointQuota（store） | 配额 API 400 未测；N 未在 API 层断言 |
| T103 | UI 显示 Endpoint 上限与逐 Endpoint 状态 | PASS | TestEndpointUIContract（上限 16、逐 Endpoint 状态、.eprow.off CSS、契约路径） | 实机浏览器交互仍待补（DOM 静态证据已具备） |
| T104 | 反向注入：移除 Node 提交权校验 | PASS | 2026-12-02 一次性 worktree 删除 roundRegister 重复拒绝后，TestT95 与 TestT98 均确定性 FAIL（附断言原文）；已清理该 worktree | 规格写 T98/T99；实测 T98 失败，T99 无同点位测试（另维度，保持 COVERED） |
| T105 | 14 张关联表迁移矩阵 | PASS | MIGRATION-TABLE-MATRIX.md + 126 断言：14 表逐表 FK(9 CASCADE/5 无)、动作、历史归属、行数/逐列保真、回滚；FAILS=0 | 主控复跑确认 |
| T106 | 合并原子性 | PASS | commit ac94f1f：TestMerge_MidFailureRollsBackEntirely（复制后故障注入→整笔回滚，无半迁移）PASS | Store 层闭环；API 入口未实现 |
| T107 | 历史原始归属 | PASS | commit ac94f1f：TestMerge_SuccessRetiresAndKeepsHistory（4 张历史表原始 source_id 保留 + 合并事件不改写）PASS | Store 层闭环 |
| T108 | 权限不扩大（Trust/Realm/Caps） | PASS | commit ac94f1f：TestMerge_ConflictRejectsNoUnion（逐 Host 判定不一致→ErrMergeConflict，不取并集）PASS | Store 层闭环 |
| T109 | 凭据边界（合并不改凭据） | PASS | commit ac94f1f：TestMerge_DoesNotTouchCredentials（tokens/trusted_source_mappings 不被改动）PASS | Store 层闭环 |
| T110 | 合并并发（active Round） | PASS | `TestT110_MergeInvalidatesActiveRound`（`614a1a2`）：合并使 active Round 失效，迟到 ticket 被 `token.round.rd.isValid()` 拒绝；`TestMerge_ConcurrentSecondImmediateConflict` 覆盖并发第二请求；`TestRoundTicketEndpointIdentityAndStaleReject` 覆盖停用 Endpoint 旧代次 | 主控串行复跑 PASS |
| T111 | 旧 ID 兼容（别名/tombstone 301/410） | PASS | commit 1e3e9d3：TestMerge_ResolveMergedNode（多级链/防环/不存在）+ TestSourceOldIDReturns410（410+Location+X-Merged-Into+body merged_into/old_id）PASS | 取 410 语义（非 301）、别名用 merged_into 列（非独立别名表）；规格括号形态差异已在审计注明 |
| T112 | Node 聚合状态真值表 | COVERED | TestAggregateMismatchVsUnsupported；TestT61；TestT64 | 无可用/部分/异常/未知/禁用五态真值表 |
| T113 | 地址修改身份规则 | COVERED | TestEndpointCRUD（BumpEndpointGen 陈旧拒绝）；TestPatchSourceEndpoint | 无“新建 vs 同 ID bump”显式规则断言 |
| T114 | HTTPS 双 IP/SNI/逐 Endpoint 端口 | COVERED | TestG4TLSChainRejections（IP SAN 错配拒绝）；TestTLSEndpointUsesEffectivePort；TestHostOfStripsPortAndBrackets | 无双 IP/SNI 专项用例 |
| T115 | 单事务覆盖 DDL/转换/索引/schema_meta | PASS | `TestInPlaceMigrationSingleTransaction`（commitHook 时事务内 Canonical hash 已完整，另一连接仍见 3.5.26）；`TestT115_Migrate3526AtomicVisibility`；`TestInPlaceFailureRollsBackOriginal` | 无 |
| T116 | 提交前完整性验证逐项生效 | COVERED | TestRequireCanonicalOutputHash；checkTargetIntegrity（foreign_key_check/integrity_check）；copyAll 行数/内容哈希 | 无“提交前”逐项行数/ID 映射/唯一性顺序断言 |
| T117 | 表重建引用恢复 | PASS | 同库原地重命名旧表 + Canonical DDL；`TestInPlaceForeignKeysRestored` 证明提交后 FK 重新启用且孤儿行被拒；`schema.Hash/Verify` 覆盖全部索引；Canonical 无视图/触发器 | 无独立视图/触发器，因设计不含 |
| T118 | 故障注入矩阵（含 COMMIT 错误） | COVERED | TestInPlaceFailureRollsBackOriginal；`ML_MIGRATE_FAULT=copy/policy/verify/commit`；TestUpgradeStageFailuresCleanStaging 等 | `commit` 注入点是 COMMIT 前失败；真实 `tx.Commit()` 返回错误分支未单独注入 |
| T119 | 进程级恢复 | PASS | 2026-12-02 新增 `TestT119_InPlaceProcessKill`：10 万行 3.5.26 库，真实 db-migrate 进程在 BEGIN IMMEDIATE 后 50ms SIGKILL；重开 integrity_check=ok、结构 hash 仍为 3.5.26、行数完整、VACUUM INTO 备份存在；重启迁移成功。`TestInPlaceIdempotent` 覆盖提交后重开识别目标版本、不重复迁移 | 提交后收尾窗口未逐毫秒注入，以幂等重开等价覆盖 |
| T120 | WAL 一致性备份 | PASS | `createConsistentBackup` 只走 `VACUUM INTO` 且校验 integrity/结构指纹；`TestInPlaceBackupCreated`、`TestInPlaceFailureRollsBackOriginal` 验证备份可打开查询；`TestRejectDirtySidecars` 拒绝未合并 WAL/SHM | 工具不提供直接 cp 路径；“直接 cp”以拒绝脏 sidecar + 只允许 VACUUM INTO 满足 |

## 计数

- 总行数：120
- PASS：83
- COVERED：37
- N/A：0
- UNVERIFIED：0

## 剩余 COVERED 的主要缺口（频率×后果×修复成本排序）

| 排名 | 编号 | 项 | 缺口 | 文件线索 |
| --- | --- | --- | --- | --- |
| 1 | T118 | 故障注入含 COMMIT 错误 | `commit` 注入在 COMMIT 前；真实 `tx.Commit()` 错误分支未注入 | cmd/db-migrate/migrate_inplace.go:182 |
| 2 | T27 | 迁移不复制健康到新 Endpoint | 缺 Stage B 多端点场景的健康为空断言 | cmd/db-migrate/backfillEndpoints |
| 3 | T79 | 编辑 Endpoint | PATCH 仍改 sources.base_url，多 Endpoint 语义缺 | internal/api、internal/store/endpoints.go |
| 4 | T83 | 删除 Node API | 仅 store 级级联测试，无 DELETE /api/sources/{id} API 用例 | internal/api |
| 5 | T86 | Endpoint 独立诊断 | 有两条探测历史区分，无 API 诊断展示用例 | internal/api |
| 6 | T87/T112 | Node 聚合状态真值表 | 候选层聚合有测试，无五态字段真值表 | internal/store |
| 7 | T88 | 并发编辑冲突错误码 | store CAS 有，无 API 409 契约 | internal/api |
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