# G0 取证 D：磁盘预算与测试清单（3.5.37）

- 仓库：`/opt/data/cache/scratch/ml-3.5.36/repo`，基线 `7fe8d62beb98496f0a3fee77350da617a151286d`（分支 `feat/3.5.37-parallel-handover`）
- 简报：`g0-evidence/BRIEF.md`（sha256 计划见简报第 3 行）
- 铁律：只读；下列每条结论均带 `文件:行号`（相对仓库根）；搜索未命中或无法从代码判定的标 `NOT_VERIFIED`。
- 取证方式：`search_files` 全仓枚举 + `read_file`/`grep -n` 逐条核对。原始枚举落盘在同目录 `_raw_*.txt` / `_raw_all.json`。

---

## 1. DiskUsage：定义与全部调用方

### 1.1 定义
| 项 | 位置 | 说明 |
|---|---|---|
| `func (s *Store) DiskUsage() (int64, error)` | `internal/cache/gc.go:17` | 注释在 `internal/cache/gc.go:15-16` |
| 实现要害 | `internal/cache/gc.go:19-33` | `filepath.WalkDir(s.root, cb)`；回调里 `err != nil` → `return nil`（:20-22），`d.IsDir()` 或符号链接 → `return nil`（:23-25），`d.Info()` 失败或非 regular → `return nil`（:26-29），仅对 regular 文件 `total += info.Size()`（:30），最后 `return total, err`（:33） |

**完整性缺陷（计划已冻结为 P1-14 / T24）**：`internal/cache/gc.go:20-22` 与 `:26-29` 的静默跳过使 `WalkDir` 根级 `err` 可能被覆盖为 nil，漏统计与完整统计不可区分；`docs/3.5.37-parallel-handover-remediation-plan.md:139` 明确"不得直接以其返回值作预算基线"，须先修复并补 T24 注入测试（计划 `:246`）。

### 1.2 全部调用方（源码，去重）
| 调用点 | 所在函数 | 用法 |
|---|---|---|
| `internal/janitor/janitor.go:179` | `func (j *Janitor) Once() Stats` | `if used, err := j.cs.DiskUsage(); err == nil {` |
| `internal/api/metrics_api.go:21` | `func (s *Server) metricsView(...)` | `if used, err := cs.DiskUsage(); err == nil {` |
| `internal/api/accel.go:151` | `func (s *Server) accelStats(...)` | `if disk, err := cs.DiskUsage(); err == nil {` |
| `internal/api/accel.go:273` | `func (s *Server) accelPurge(...)` | `if used, err := cs.DiskUsage(); err == nil {` |

- 源码调用方共 **4 处**（`internal/janitor/janitor.go:179`、`internal/api/metrics_api.go:21`、`internal/api/accel.go:151`、`internal/api/accel.go:273`）。
- 全仓 `DiskUsage` 命中 16 条，其余 12 条为 `docs/` 文本（计划 `:3/:138/:139/:246/:277`；`docs/evidence/3.5.30*/g1/taskbook-r5.md:86` 等），非代码调用。
- `Gateway` 未对 `DiskUsage` 做包装（对比 `FSFree` 有 `Gateway.FSFree()` 包装，见 §2.3）——`NOT_VERIFIED`（全仓搜索无 `func (g *Gateway) DiskUsage`）。
- 现有测试对 `DiskUsage()` 直接断言：`NOT_VERIFIED`（`_raw_DiskUsage.txt` 中无 `*_test.go` 命中；`taskbook-r5.md:86` 仅文档提及"DiskUsage 不重复"）。

---

## 2. diskguard：`lowDisk` / `DiskLow` / `FSFree`

### 2.1 `lowDisk()`
- 定义：`internal/gateway/diskguard.go:9` `func (g *Gateway) lowDisk() bool`；注释 `:5-8`（配额 `max_gb` 与物理低水位独立）。
- 语义：`g.cacheMinFree <= 0 || g.cache == nil` → false（:10-12）；`g.cache.FSFree()` 失败 → false（:13-17，注释"量不到就别拦"）；`low := free < g.cacheMinFree`（:18）；跨阈值用 `diskLowFlag.CompareAndSwap` 打日志（:20-26）；返回 `low`（:27）。

全部调用方（源码）：
| 调用点 | 文件:行号 |
|---|---|
| `parallel.go` 并行准入 | `internal/gateway/parallel.go:74` |
| `gateway.go` 落盘准入（两处） | `internal/gateway/gateway.go:536`、`internal/gateway/gateway.go:592` |
| `stream.go` 流式缓存判定 | `internal/gateway/stream.go:844` |
| `stream.go` 二次 lowDisk 分支 | `internal/gateway/stream.go:851` |
| `stream.go` 冷恢复建立条件 | `internal/gateway/stream.go:961` |
| `stream.go` 交接/切换条件 | `internal/gateway/stream.go:1120` |
| `blob_recovery.go` 低盘失败分支 | `internal/gateway/blob_recovery.go:834` |
| `git.go` 缓存准入 | `internal/gateway/git.go:50` |
| `midparallel.go` 中段并行准入（两处） | `internal/gateway/midparallel.go:54`、`internal/gateway/midparallel.go:56` |

源码调用方共 **11 处**（`parallel.go:74`；`gateway.go:536,592`；`stream.go:844,851,961,1120`；`blob_recovery.go:834`；`git.go:50`；`midparallel.go:54,56`）。其余 `lowDisk` 命中在 `docs/`（计划 `:134/:136/:141/:277`，`docs/3.5.36-unattended-delivery-R0.2~R0.8.md`，`docs/evidence/3.5.36/g0/*`）。

### 2.2 `DiskLow()`
- 定义：`internal/gateway/diskguard.go:31` `func (g *Gateway) DiskLow() bool`；注释 `:30`（供面板/探针查询）。
- 语义：`g.cacheMinFree <= 0 || g.cache == nil` → false（:32-34）；`free, err := g.cache.FSFree()`；`return err == nil && free < g.cacheMinFree`（:35-36）。**与 `lowDisk` 不同**：`DiskLow` 在 `FSFree()` 失败时返回 false（不告警），`lowDisk` 同样"量不到不拦"，但后者带跨阈值日志。
- 调用方（源码）：`internal/api/accel.go:181`（`func (s *Server) accelStats(...)` 中 `cache["disk_low"] = s.gw.DiskLow()`）。
- 测试断言：`internal/gateway/diskguard_test.go:24`、`internal/gateway/diskguard_test.go:38`（`TestLowDiskServesButDoesNotCache` / `TestNoMinFreeKeepsCaching`）。
- 计划引用：`docs/3.5.37-parallel-handover-remediation-plan.md:136`（"lowDisk()/DiskLow() 分别只看 min_free_gb"）。

### 2.3 `FSFree()`
- **底层定义**：`internal/cache/gc.go:66` `func (s *Store) FSFree() (int64, error)`；注释 `:65`（与配额是两件事）。实现 `syscall.Statfs(s.root, &st)`（:68），失败返回 `0, err`（:69），成功返回 `int64(st.Bavail) * int64(st.Bsize)`（:71）。
- **Gateway 包装**：`internal/gateway/gateway.go:633` `func (g *Gateway) FSFree() (int64, error)`；注释 `:632`（供 `/readyz`）；委托 `g.cache.FSFree()`（:637）。

全部调用方（源码，含包装内部调用）：
| 调用点 | 所在函数/位置 |
|---|---|
| `internal/gateway/gateway.go:637` | `Gateway.FSFre()` 内 `return g.cache.FSFree()` |
| `internal/gateway/diskguard.go:13` | `Gateway.lowDisk()` |
| `internal/gateway/diskguard.go:35` | `Gateway.DiskLow()` |
| `internal/api/readyz.go:72` | `free, err := s.gw.FSFree()` |
| `internal/janitor/janitor.go:205` | `if f, err := j.cs.FSFree(); err == nil {` |
| `internal/api/metrics_api.go:26` | `if f, err := cs.FSFree(); err == nil {` |
| `internal/api/accel.go:154` | `if free, err := cs.FSFree(); err == nil {` |
| `internal/api/accel.go:279` | `if f, err := cs.FSFree(); err == nil {` |

源码调用方共 **8 处**（含 `gateway.go:637` 包装内部委托）。测试注释提及：`internal/gateway/gateway_3530_recover_test.go:209`（`TestR19DiskAndBudget` 钉死"FSFree 失败分类"）。计划引用：`docs/3.5.37-parallel-handover-remediation-plan.md:136/:137/:138/:141/:245/:277`。

---

## 3. 配置键解析点（5 个键）

说明：`internal/config/config.go` 为 YAML 结构体字段 + 默认值 + `Load` 校验；`internal/api/config.go` 为面板/API 字段描述符（可写范围）；`internal/config/docs.go` 为文档键说明；`config.example.yaml` 为样例值。

| 配置键 | YAML 字段定义 | 默认值 | Load 校验 | API 描述符 | docs 说明 | 样例值 |
|---|---|---|---|---|---|---|
| `parallel.chunk_mb` | `internal/config/config.go:211` `ChunkMB int64 \`yaml:"chunk_mb"\`` | `internal/config/config.go:442` `ChunkMB: 4` | `internal/config/config.go:729-730`（`<=0` 报错，受 `c.Parallel.Enabled` 门控 `:728`） | `internal/api/config.go:264`（Min:1, HasMin, Restart） | `internal/config/docs.go:81` | `config.example.yaml:213` `chunk_mb: 4` |
| `parallel.workers` | `internal/config/config.go:212` `Workers int \`yaml:"workers"\`` | `internal/config/config.go:445` `Workers: 4` | `internal/config/config.go:732-733`（`2~16`，受 `:728` 门控） | `internal/api/config.go:267`（Min:2, Max:16, Restart） | `internal/config/docs.go:82` | `config.example.yaml:215` `workers: 4` |
| `parallel.min_size_mb` | `internal/config/config.go:210` `MinSizeMB int64 \`yaml:"min_size_mb"\`` | `internal/config/config.go:441` `MinSizeMB: 8` | `internal/config/config.go:729-730`（`<0` 报错，与 chunk_mb 同一 if） | `internal/api/config.go:262`（Min:0, HasMin, Restart） | `internal/config/docs.go:79` | `config.example.yaml:191` `min_size_mb: 8` |
| `cache.max_gb` | `internal/config/config.go:69` `MaxGB int64 \`yaml:"max_gb"\`` | `internal/config/config.go:390` `MaxGB: 100` | `internal/config/config.go:636`（`MaxGB < 0` 报错） | `internal/api/config.go:100`（Min:0, HasMin, Restart） | `internal/config/docs.go:33` | `config.example.yaml:34` `max_gb: 100` |
| `cache.min_free_gb` | `internal/config/config.go:70` `MinFreeGB int64 \`yaml:"min_free_gb"\`` | `NOT_VERIFIED`（`:390` 附近未出现 `MinFreeGB` 默认值；默认 0 由零值提供，源码未显式赋值） | `internal/config/config.go:636`（`MinFreeGB < 0` 报错） | `NOT_VERIFIED`（`internal/api/config.go` 未命中 `cache.min_free_gb` 描述符；`grep` 仅见 `cache.max_gb` 于 `:100`） | `internal/config/docs.go:34` | `config.example.yaml:39` `min_free_gb: 10` |

补充：
- `parallel` 段整体开关字段 `c.Parallel.Enabled` 的门控在 `internal/config/config.go:728`。
- `cache.min_free_gb` 运行时消费点即 `g.cacheMinFree`（`internal/gateway/diskguard.go:10/:18/:32/:36`）；`cache.max_gb` 运行时消费点见 `internal/janitor/janitor.go:179` 与 `internal/api/accel.go:151/:273`（经 `DiskUsage()`）。
- 计划冻结："不得另立第二套配置键"——`docs/3.5.37-parallel-handover-remediation-plan.md:134/:277`。

---

## 4. 交接/并行相关测试文件与测试名清单（gateway 包）

枚举口径：`internal/gateway/*_test.go` 中文件名含 `parallel|handover|midpar|seamless|ho_missing|par_|chunk|lease|ttfb|g6|speed|switch` 者，逐文件 `grep '^func (Test|Benchmark)'`。文件名清单共 **37 个**；下列为逐文件测试名（`函数名 @ 行号`）。

### 4.1 handover 核心
- `handover_test.go`（22 个 Test）：`TestZeroStallBlobHandoverDisabledByDefault@11`、`TestHandoverRingRequiresContiguousChunks@22`、`TestHandoverRejectsOverlapRingOverflow@39`、`TestHandoverRejectsOverlapMismatch@47`、`TestHandoverLeadMustCoverCurrentOffset@63`、`TestHandoverTargetBufferFullBackpressuresWithoutBlockingOldSource@81`、`TestHandoverProbeGlobalBudgetFullDoesNotWait@106`、`TestHandoverRequiresHTTP206@137`、`TestHandoverRejectsWrongContentRangeStart@143`、`TestHandoverRejectsWrongContentRangeEndOrTotal@149`、`TestHandoverRejectsWrongContentLength@158`、`TestHandoverRejectsMissingContentLength@164`、`TestHandoverRejectsDuplicateRangeHeaders@170`、`TestHandoverRejectsDuplicateContentLength@178`、`TestHandoverRejectsNonIdentityEncoding@186`、`TestHandoverRejectsMultipartContentType@194`、`TestHandoverRejectsNoStoreTarget@202`、`TestBlobHandoverRequiresSingleDockerContentDigest@210`、`TestBlobHandoverRejectsMissingDockerContentDigest@216`、`TestBlobHandoverRejectsDuplicateDockerContentDigest@222`、`TestBlobHandoverRejectsWrongAlgorithmOrMalformedDigest@228`、`TestBlobHandoverRejectsDigestMismatch@237`
  - **注意**：`handover_test.go:106` `TestHandoverProbeGlobalBudgetFullDoesNotWait` 是现行"预算满不等待"语义，与新计划的 fail-closed/原子预留（`计划:137/:141`）存在口径差异，须在 P1/P2 实现时裁定。
- `handover_named_test.go`（19 个 Test）：`TestHandoverRequiresPreferredTarget@23`、`TestHandoverRequiresRangeCapOne@29`、`TestHandoverRejectsRange200@38`、`TestBlobHandoverRetainsFinalExpectSHAValidation@44`、`TestHandoverTriggerNotDisabledBySwitchMaxZero@58`、`TestHandoverTriggerIgnoresMaxSent@69`、`TestHandoverTriggerRespectsMinFileAndProgressGate@76`、`TestStreamWatchSlowBehaviorUnchanged@89`、`TestHandoverRingCopiesBeforeBufferReuse@102`、`TestHandoverRingSkipsErrorChunk@113`、`TestHandoverDropsOnlyVerifiedDuplicatePrefix@122`、`TestHandoverFeedsLeadInBoundedChunks@136`、`TestHandoverNoDuplicateOrMissingBytes@153`、`TestHandoverReleasesProbeSlotAfterActivation@168`、`TestHandoverReleasesBuffersAfterActivation@188`、`TestTargetBelowOneMiBPerSecondIsRejected@207`、`TestTargetRelativeFasterButBelowAbsoluteFloorIsRejected@216`、`TestTargetAboveDynamicThresholdCanCatchUp@225`、`TestHandoverProbeBodyReadCloseSettlementExactlyOnce@234`
- `handover_named2_test.go`（19 个 Test）：`TestWriteChunkShortWritePreventsHandover@26`、`TestWriteChunkPartShortWriteIsFailure@32`、`TestNonBlobShortWriteBehaviorChangeDeclared@38`、`TestHandoverAbandonReleasesProbeToken@45`、`TestHandoverProbeCancelBeforeCloseReleasesProbeNeutral@55`、`TestHandoverProbeFailureSettlesExactlyOnce@66`、`TestHandoverProbeUsesKeepProbe@77`、`TestHandoverSuccessSettlesProbeTokenAtCompletion@84`、`TestHandoverProbeDoesNotWriteProxySpeedSample@94`、`TestHandoverProbeDoesNotCallReportOutcomeOK@107`、`TestHandoverProbeTimeoutClassifiedAsFailure@117`、`TestHandoverProbeClientCancelIsNeutral@134`、`TestHandoverProbeOldSourceCompletedIsNeutralAbandon@144`、`TestHandoverProbeShortReadSettlesFailure@154`、`TestHandoverProbeDigestMismatchSettlesFailure@160`、`TestHandoverProbeOverlapMismatchSettlesFailure@166`、`TestHandoverProbe429UsesRetryAfterCooldown@175`、`TestHandoverProbeAuthRejectSettlesFailure@186`、`TestHandoverProbe5xxSettlesFailure@192`
- `handover_g3_test.go`（3 个 Test）：`TestHandoverContentRangeRejectsTrailingGarbage@15`、`TestHandoverFailureAccountedBeforeCancel@22`、`TestHandoverDeferredEOFDoesNotAutoSettle@43`

### 4.2 ho_missing 系列（历史缺口补测）
- `ho_missing_a_test.go`（5）：`TestHandoverSafeBoundaryRequiresRecoveryHaveEqualsSent@515`、`TestHandoverDoesNotRunInsideWriteChunk@568`、`TestHandoverOffsetUsesRecoveryHave@626`、`TestHandoverTargetBufferCannotHoldLeadAbandons@645`、`TestHandoverSingleClientWriterUnderRace@685`
- `ho_missing_a2_test.go`（12）：`TestBlobHandoverUsesRegistryPolicyAndRedirectTrust@131`、`TestHandoverProbeSlowButValidIsNeutralAbandon@219`、`TestHandoverProbeActiveBodyHasSingleReader@306`、`TestHandoverProbeAcquiresAndReleasesHandoverLease@387`、`TestHandoverProbeLeaseFailureAbandonsNeutrally@431`、`TestHandoverProbeFailureRecordsFailureOnHealthySource@494`、`TestHandoverProbeFailureDoesNotCreateSticky@526`、`TestHandoverProbeSuccessDoesNotCreateStickyOrSuccessSample@559`、`TestHandoverAtMostOneProbePerRequest@621`、`TestBlobRequestReachesHandoverTriggerWhileLegacySwitchForbidden@659`、`TestHandoverUnknownSpeedTargetProbedOnce@711`、`TestOldSourceBeyondOverlapCapAbandonsProbe@752`
- `ho_missing_b_test.go`（17）：`TestOldSourceContinuesWritingWhileTargetHeadersDelayed@383`、`TestOldSourceContinuesWritingWhileTargetBodySlow@428`、`TestTargetNoLeadAbandonsWithoutBlockingOldSource@476`、`TestTargetProbeDoesNotIncreaseOldSourceFailureCount@529`、`TestTargetSwitchThenFailureAbortsBlobResponse@561`、`TestBlobIntegrityRemainsEnabledAfterHandoverEligibilitySplit@611`、`TestBlobLegacySwitchRemainsBlockedAfterSplit@631`、`TestColdRecoveryEligibleUnchangedByHandoverEligibility@671`、`TestBlobIntegrityUnaffectedByHandoverEligibility@695`、`TestBlobDisconnectStillAbortsResponse@715`、`TestBlobLengthMismatchStillAbortsResponse@739`、`TestBlobFinalDigestMismatchStillAbortsResponse@757`、`TestBlobFailedHandoverDoesNotPublishCache@776`、`TestBlobSuccessfulHandoverPublishesOnlyAfterFinalDigest@833`、`TestNonBlobExistingSwitchBehaviorUnchanged@901`、`TestMidFillNotInvokedByBlobHandover@952`、`TestOldTrySwitchNotInvokedByBlobHandover@995`
- `ho_missing_c1_test.go`（9）：`TestRecoveryOwnedHandoverUsesSingleAppendWriter@137`、`TestRecoveryOwnedHandoverUpdatesMixedSourceMetadata@184`、`TestRecoveryOwnedProbeAbandonLeavesMetadataUnchanged@249`、`TestRecoveryOwnedHandoverCheckpointPreservesSourceIdentity@291`、`TestRecoveryOwnedHandoverFinalDigestAndPublish@331`、`TestRecoveryOwnedAppendFailureDisablesHandover@367`、`TestRecoveryOwnedSnapshotPreservedAfterAppendFailure@403`、`TestRecoveryOwnedSnapshotPreservedAtPartNilTail@444`、`TestRecoveryOwnedSnapshotDigestHandoffUnchanged@483`
- `ho_missing_c2_test.go`（8）：`TestRecoveryReleaseWaitsForAllReaderGenerations@144`、`TestRecoveryReleaseClosesBodyBeforeWait@203`、`TestRecoveryReleaseNeverRunsWithReaderBlockedInRead@246`、`TestRecoveryReleaseWhenReaderDoneNil@291`、`TestRecoveryReleaseNeverRunsWithProbeActive@338`、`TestRecoveryReleaseNeverRunsWithSourceReaderActive@415`、`TestRecoveryHandoverDoesNotChangeRecoveryVersion@501`、`TestTryRecoverySequentialAppendBehaviorUnchanged@560`
- `ho_missing_d1_test.go`（5）：`TestProbeSettlingBodySettlementExactlyOnceUnderRace@61`、`TestRecoveryFetchProbeSettlementUnchanged@136`、`TestReaderGenerationCapturesOwnBody@627`、`TestReaderSwitchDoesNotStealBytesFromNewBody@648`、`TestHandoverOldGenerationChunkCannotEnterWriteChunk@767`
- `ho_missing_d2_test.go`（5）：`TestHandoverDoesNotBlockOnOldReaderExit@183`、`TestHandoverGateRequiresHealthyRecoverySession@239`、`TestHandoverResetsWatchWindowAndSampleBase@293`、`TestHandoverSpeedSampleAttributesOnlyPostHandoverBytes@313`、`TestHandoverFailedAfterSuccessKeepsRecoveryCheckpoint@341`

### 4.3 并行分片 / 中段填充
- `parallel_test.go`（20 个 Test，行号）：`TestParallelWaitsForChunksOnClientGone@193`、`TestParallelAssemblesInOrder@237`、`TestParallelYieldsToPreferredSource@280`、`TestStarTooSlowAndCooldown@298`、`TestProbeSkipsKnownRangeOff@352`、`TestParallelRequiresDigest@380`、`TestParallelFallsBackWithoutRange@396`、`TestParallelRejectsWrongContent@423`、`TestParallelRetriesOriginOnChunkError@461`、`TestParallelExcludesMismatchedTotal@496`、`TestParallelStatsExposed@509`、`TestParallelBodyDigestMatches@543`、`TestParChunkIgnoresCancellation@559`、`TestPreflightStatusIsSourceFailure@586`、`TestParallelPreflightStatusClassification@634`、`TestParallelPreflightContentRange@689`、`TestParChunkFailsOverToOtherMirror@732`、`TestParallelDynamicBalancing@811`、`TestPreferMirrorsPutsOfficialLast@866`、`TestParPreflightCapsSlowOfficial@893`
- `official_parallel_test.go`（1）：`TestOfficialParallelSegments@21`
- `official_parallel_recover_test.go`（4）：`TestOfficialParallelRetriesTruncatedSegment@99`、`TestOfficialParallelFallsBackToSingleStream@116`、`TestOfficialParallelFirstSegmentFailureFallsBack@138`、`TestOfficialParallelSingleStreamResumes@152`
- `midparallel_test.go`（1）：`TestMidChunks@5`
- `midparallel_integration_test.go`（4）：`TestMidFillFromOffset@152`、`TestMidFillChecksumMismatch@175`、`TestMidFillNoSources@188`、`TestMidFillSingleSource@218`
- `midparallel_lease_integration_test.go`（1）：`TestMidFillSameSourceLeaseBodyClose@20`
- `parallel_early_stop_test.go`（1）：`TestParPreflightEarlyStopDoesNotWaitSlowSources@17`
- `parallel_rangecache_test.go`（6）：`TestNoteRangeCapRestoresTimestampAfterStatusRecovery@62`、`TestNoteRangeCapRefreshesExpiredConclusion@99`、`TestNoteRangeCapSkipsFreshConclusion@115`、`TestNoteRangeCapWritesOnCapChange@132`、`TestPreflightSkipsKnownOffBeforePermit@156`、`TestNoteRangeCapDoesNotWriteWhenTTLDisabled@186`
- `parallel_tail_test.go`（3）：`TestParallelHoldsTailWhenHashMismatch@13`、`TestParallelTailVerifyDeliversWholeBody@39`、`TestParallelTailVerifyCanBeDisabled@60`
- `seamless_parallel_test.go`（1）：`TestSeamlessHandoverCandidateGatesParallel@14`
- `par_chunk_lease_test.go`（5）：`TestParChunkLeaseLifecycle@25`、`TestParChunkBodiesCounted@135`、`TestParChunkClosesBodyWithoutLease@191`、`TestChunkLeaseAttachFailureClosesBody@243`、`TestParChunkLogsRangeMismatch@271`
- `parlease_test.go`（1）：`TestParChunkLeaseTimeoutFallsBack@18`
- `leasebody_test.go`（3）：`TestLeaseBodyCloseWithNilDone@17`、`TestLeaseBodyCloseIsIdempotent@39`、`TestLeaseBodyWatchCloseIsOnce@63`

### 4.4 切换/速度/TTFB/预算相关
- `switch_eligibility_test.go`（6）：`TestEligibilityT1RangeCapZeroNotTakenOver@69`、`TestEligibilityT2RangeCapUnknownNotTakenOver@88`、`TestEligibilityT3BadPeerExcludedFromMedian@109`、`TestEligibilityT4QualifiedCandidateTakenOver@126`、`TestEligibilityT6Current200Candidate206Allowed@161`、`TestEligibilityT7NoQualifiedCandidateKeepsCurrent@183`
- `switch_dynamic_test.go`（10）：`TestDynamicThresholdBps@24`、`TestPeerMedianRejectsCandidateByP@49`、`TestPeerExclusionRecomputesAfterFailedCandidate@86`、`TestSwitchProgressGate@147`、`TestReplayBudget@175`、`TestDiscardNCancellable@189`、`TestDiscardWithDeadlineClosesBlockingBody@218`、`TestSwitchBodyWithContentLength@235`、`TestSwitchBodyNoContentLength@247`、`TestSwitchAcceptableAsymmetricVerifier@263`
- `switch_flow_test.go`（1）：`TestTrySwitchVersionBoundary@18`
- `switch_median_test.go`（1）：`TestSwitchSpeedOKUsesMedian@6`
- `stream_switch_test.go`（6）：`TestStreamSwitchToVerifiedSource@190`、`TestStreamSwitchRejectsVersionChange@210`、`TestStreamSwitchUnverifiedDropPartial@227`、`TestStreamSwitchDropsPartialAfterVerifiedSwitch@247`、`TestStreamSwitch200FirstBlockBeyondSent@273`、`TestStreamSwitchByDigestOnly@295`
- `watch_switch_test.go`（4）：`TestSwitchAcceptable@18`、`TestWatchIrregularIntervalUsesRealTime@133`、`TestWatchStallTriggersSlow@152`、`TestWatchWriteBlockNotCountedAsSlow@162`
- `exp_switch_gate_test.go`（3）：`TestExp1_SlowCurrentFastCandidate@174`、`TestExp2_FastCurrentSlowerCandidate@186`、`TestExp3_CandidateBelowFloor@196`
- `speed_sample_test.go`（1）：`TestNoteSpeedDropsClientBound@14`
- `ttfb_test.go`（1）：`TestStreamRecordsTTFBAndTotalSeparately@22`
- `cold_preflight_ttfb_test.go`（2）：`TestColdPreflightImpossiblePair@12`、`TestColdPreflightExpiredRangeOff@34`
- `registry_host_switch_test.go`（4）：`TestRegistryDisabledHostAdmission@27`、`TestRegistryForeignHostNotBoundToDockerSwitch@53`、`TestRegistryDisabledHostBlocksCache@70`、`TestRegistryDisabledHostHEAD@88`

### 4.5 磁盘/预算守卫测试（与 §1-§2 直接相关）
- `diskguard_test.go`（2）：`TestLowDiskServesButDoesNotCache@10`、`TestNoMinFreeKeepsCaching@36`（`DiskLow()` 断言在 `:24`、`:38`）
- `gateway_3530_recover_test.go`（4 Test，其中预算相关 1）：`TestR08NoCrossOriginValidators@65`、`TestR13PerTargetAuth@114`、`TestR15RevokeBeforeDispatch@173`、`TestR19DiskAndBudget@211`（注释 `:209` 钉死"低盘/短写/FSFree 失败分类、预算与取消"）
- `g6_diag_bench_test.go`、`stream_g6_bench_test.go`、`replica_bench_test.go`、`privateauth_test.go` 的 Test/Benchmark 见 §5。

> 计数说明：以上括号内数量与逐条列出的函数名一致（按 `grep -nE '^func (Test|Benchmark)'` 命中逐条核对）；文件名清单共 37 个（`find ... | grep -iE 'parallel|handover|midpar|seamless|ho_missing|par_|chunk|lease|ttfb|g6|speed|switch' | wc -l` = 37），但其中 `g6_diag_bench_test.go`/`stream_g6_bench_test.go`/`replica_bench_test.go`/`speed_sample_test.go` 等以 Benchmark 为主，Test 名已按实际枚举列出。全量原始输出未做删减。

---

## 5. Benchmark 夹具清单

### 5.1 冻结文档
- `docs/evidence/3.5.36/g6/PLAN-G6-FREEZE.txt:10-16`：共享跨版本 fixture 文件 `internal/gateway/stream_g6_bench_test.go`，SHA-256 `6fd7b8d60f3be08c7a9afcc8526fe7e12d3b1d82166f968e05e8e6b401f0ffff`，副本在 `g6/fixture/`，只引用基线 `89b077a` 已有生产符号，唯一跨版本流式 benchmark 为 `BenchmarkStreamBodySingleSourceNoHandover`。
- 正式对照集 9 项（`:18-33`）：`BenchmarkAddSourceHostG6`、`BenchmarkDockerCandidates300`、`BenchmarkLegacyPerSourceSamples300`、`BenchmarkRegistryCandidates300`（以上 internal/store）；`BenchmarkRegistryAnonymousCacheHit`、`BenchmarkRegistryPrivateBypass`、`BenchmarkReplicaTargetsFourReplicas`、`BenchmarkStreamBodySingleSourceNoHandover`（以上 internal/gateway）；`BenchmarkG6RoundLifecycle100`（internal/runner）。
- 候选专属诊断集 3 项（`:35-44`）：`BenchmarkRecoveryOwnedWriteChunk`、`BenchmarkHandoverRingAppendAndCompare`、`BenchmarkProbeBufferAppendAndDrain`；绝对预算分别为 ns/op ≤ 120000/B ≤ 1024/allocs ≤ 2、≤ 10000/≤ 1024/≤ 2、≤ 20000/≤ 131072/≤ 2。

### 5.2 gateway 包 benchmark 函数（逐文件）
| Benchmark | 文件:行号 | 夹具/依赖符号 |
|---|---|---|
| `BenchmarkRecoveryOwnedWriteChunk` | `internal/gateway/g6_diag_bench_test.go:25` | `g6DiagDigestHex@17`、`recoveryQualified`、`newColdRecovery`、`hoChunk`、`sess.Begin`、`checkedWrite`、`g6DiscardWriter`（借用 `stream_g6_bench_test.go:45`）、每 512 块窗口重置（`:64-71`） |
| `BenchmarkHandoverRingAppendAndCompare` | `internal/gateway/g6_diag_bench_test.go:80` | `newOverlapRing(0)`、`hoChunk`、`ring.append/bytesAt`、`hoRingBytes`（注释 `:78`） |
| `BenchmarkProbeBufferAppendAndDrain` | `internal/gateway/g6_diag_bench_test.go:107` | `newProbeBuffer(0)`、`hoChunk`、`hoProbeBufferBytes`（注释 `:105-106`）、`buf.append/activate` |
| `BenchmarkStreamBodySingleSourceNoHandover` | `internal/gateway/stream_g6_bench_test.go:73` | `g6StreamBody`（1MiB 固定正文，`:31-37`）、`g6StreamDigest@41`、`g6DiscardWriter@45`（`Header/WriteHeader/Write/Flush` 在 `:51-69`）、`store.Open`+`cache.New`+`New(...MaxBytes: 256<<20)`（`:74-84`）、`adapter.Plan@90-102`、`fetchTarget{u: up}@104` |
| `BenchmarkRegistryAnonymousCacheHit` | `internal/gateway/privateauth_test.go:573` | `newPrivFixture(b, &privUpstream{}, CredentialView{}, false, true)`、`target` manifest URL、`manifestsAccept` |
| `BenchmarkRegistryPrivateBypass` | `internal/gateway/privateauth_test.go:587` | `CredentialView{Host:"x",...}`、`newPrivFixture(b, &privUpstream{basicUser:"robot",basicPass:"p"}, view, true, true)` |
| `BenchmarkReplicaTargetsNoSelection` | `internal/gateway/replica_bench_test.go:94` | `benchReplicaGateway@18`、`benchReplicaPlan@81` |
| `BenchmarkReplicaTargetsFourReplicas` | `internal/gateway/replica_bench_test.go:106` | 同上（`replicas=4`） |

- gateway 包 benchmark 合计 **8 个**（`g6_diag_bench_test.go` 3 + `stream_g6_bench_test.go` 1 + `privateauth_test.go` 2 + `replica_bench_test.go` 2）；其中进入正式对照集 4 个、候选专属 3 个，`BenchmarkReplicaTargetsNoSelection` 为冻结文档未列的额外 benchmark。
- 全仓其他 benchmark（非 gateway）：`internal/store/g6_3527_bench_test.go`、`internal/store/g6_bench_test.go`、`internal/store/perf_test.go`、`internal/runner/coord_test.go`（`grep -rln '^func Benchmark'` 结果）；具体函数名未逐条核对 → `NOT_VERIFIED`（仅文件级命中）。

---

## 6. P0 / P1 / P2 计数

计数口径：以冻结计划 `docs/3.5.37-parallel-handover-remediation-plan.md` 中带编号的评审项 `P0-xx` / `P1-xx` / `P2-xx` 去重计数（`grep -oE 'P[012]-[0-9]+' | sort -u`）。阶段划分 `P1/P2-A/P2-B/P3/P4`（计划 `:11/:183-205`）是实施阶段、非优先级，不计入。

| 级别 | 计数 | 编号明细（计划行号） |
|---|---|---|
| **P0** | **0** | 计划中无 `P0-xx` 编号项（`NOT_VERIFIED`：全仓搜索无 P0 编号；如父任务另有 P0 定义需另行指定） |
| **P1** | **8** | `P1-02@124`、`P1-05@66,118`、`P1-06@75`、`P1-07@73`、`P1-09@47`、`P1-13@137`、`P1-14@139`、`P1-15@82` |
| **P2** | **4** | `P2-05@81`、`P2-09@82`、`P2-10@82`、`P2-13@138` |

合计带编号评审项 **12 个**（P0=0、P1=8、P2=4）。其中与本取证主题（磁盘预算）直接相关的为：`P1-13`（原子预留协议，`:137`）、`P1-14`（DiskUsage 完整性，`:139`）、`P2-13`（未物化预留计量，`:138`）。

---

## 7. 未验证项汇总（NOT_VERIFIED）
1. `Gateway.DiskUsage()` 包装是否存在 —— 无，全仓无此符号（§1.2）。
2. 现有测试对 `DiskUsage()` 的直接完整性断言 —— 无测试文件命中（§1.2）。
3. `cache.min_free_gb` 显式默认值赋值与 API 描述符 —— 源码未见显式默认值与 `cache.min_free_gb` descriptor（§3）。
4. 非 gateway 包 benchmark 的具体函数名（§5.2）。
5. P0 编号项 —— 计划中不存在（§6）。
