# G0 测试清单（3.5.39 F04-F07 相关既有测试，42fc904 重做）

- 代码基线 commit：`42fc9042a108cd9f399fecfdc224c8613a9d4e86`（v3.5.38 代码候选；F04-F07 文件与旧基线 55aa964 同 blob，测试文件同步核对）
- 本文件只登记既有测试与断言摘要，**未运行**（任务禁止重测试，避免与后台基线计时冲突）；行号均指向 42fc904 工作树
- 任务书 T39-01..27 均为新增测试，在 42fc904 源码 grep 无命中（TestCrossRunNoopInsufficientCandidates 等 0 命中），对照表见文末


## F04 CrossRun

| 测试 | 位置 | 断言摘要 |
| --- | --- | --- |
| `TestCrossRunRingBoundedNewestFirst` | `internal/gateway/crossrun_test.go:10` | 容量 3 写 7 条后快照 3 条，最新在前（`rg,rf,re`），`Seq` 递减，`limit=2` 截断取最新。 |
| `TestCrossRunSanitizeHint` | `internal/gateway/crossrun_test.go:33` | 去查询串（含 `?token=SECRET`）、去 `?sig=`、截断 120；结果不含 `?`。 |
| `TestCrossRunRecordNilSafeWithZeroTime` | `internal/gateway/crossrun_test.go:51` | `&Gateway{}` 调 `recordCrossRun` 不 panic、快照为空；有 ring 时自动填 `At` 且接近当前时间。 |
| `TestCrossRunClosedLabels` | `internal/metrics/crossrun_test.go:9` | 合法标签 `race/ok/confirmed`、`sequential/fallback/authority_compare` 正常记录；未知 `attacker-controlled-host/weird/evil` 折叠为 `other/other/none`；序列总数恒为 3；输出不含原始高基数值。 |
| `TestCrossRunDisabledNoop` | `internal/metrics/crossrun_test.go:34` | `Disable()` 后 `CrossRun` 空操作不 panic。 |
| `TestCrossRunsAPI` | `internal/api/crossruns_test.go:12` | 匿名读被拒（401/403）；登录后 200 且 `items` 为非 null 空数组；PUT 返回 405。 |
| `TestCrossRunsLimitBounded` | `internal/api/crossruns_test.go:44` | `limit=99999` 不报错，服务端收敛到上限返回 200。 |
| `TestWebCrossRunsAuditPanel` | `internal/api/web_crossruns_test.go:10` | `index.html` 含 `id="crossRuns"`、`id="crossRunsBody"`、`loadCrossRuns()`、`api('/api/cross-runs?limit=30')`；展示 `vote_state/authority/cache_put/backfill/canceled/nested`；`api.go` 含 `mux.HandleFunc("/api/cross-runs", guard(s.crossRuns))`。 |
| `TestReplicaRaceConfirmsOnAgreement` 等 replica 测试 | `internal/gateway/replica_test.go:191-723` | 覆盖 `crossRegistryManifest` 的成功/回退/跳过路径，但**未断言 `CrossRunState.Outcome`**（不检查 ring 或 `cross_run_total`）。 |
| `TestB18*` | `internal/gateway/b_candidate_model_test.go:31/73/98/126` | 断言 `handled`、实际请求副本、Digest 门禁；未断言 Outcome。 |
| `TestCharB_*` 等 | `internal/gateway/nested_phase1_test.go:153-232` | 断言 `handled`/返回错误/提交结果；未断言 Outcome。 |

F04 缺口：无测试断言“候选不足 → noop”“配置错误 → fail”“提交失败 → fail/非 noop”“ring 与 metrics 与 API/Web 对 noop 一致”；`TestCrossRunClosedLabels` 需扩展封闭集合（新增 `noop`）且确认未知仍折叠。

---

## F05 源请求阶段隔离

| 测试 | 位置 | 断言摘要 |
| --- | --- | --- |
| `TestSourceMetrics` | `internal/metrics/metrics_test.go:86` | `SourceResult` 写 `source_requests_total{kind,result}`、`source_429_total`、`source_fetch_duration_seconds{kind,mode}`（`docker/single` 2 次、`github/chunk` 1 次）。 |
| `Test429DenominatorCountsOnlyRealResponses` | `internal/metrics/metrics_test.go:115` | 3 次 Fail（429、0、0）→ `source_429_total=1`、`source_http_responses_total=1`（仅 code>0）、`source_requests_total{result="fail"}=3`。 |
| `TestNeutralResultNotIn429Denominator` | `internal/metrics/neutral_test.go:10` | `registry:quay.io` 的 200/429/404/410/401/403 → 分母 2、429 1、neutral 4、ok 1、fail 1。 |
| `TestNeutralStatsIsolatedByKind` | `internal/metrics/neutral_test.go:40` | `docker` 分母 1；全中性 `registry:quay.io` 无分母序列。 |
| `TestMissIsNeutral` | `internal/scheduler/outcome_test.go:12` | 404 不建熔断/粘性，结果记事件。 |
| `TestAuthIsNeutral` | `internal/scheduler/outcome_test.go:51` | 401 中性，不罚源。 |
| `TestNeutralKeepsBreaker` | `internal/scheduler/outcome_test.go:76` | 中性结果不清既有熔断。 |
| `TestRateLimitedStillCoolsWithRetryAfter` | `internal/scheduler/outcome_test.go:105` | 429 + RetryAfter 进入冷却。 |
| `TestNeutralIsIsolatedByKind` | `internal/scheduler/outcome_test.go:123` | `registry:quay.io` 与 `registry:ghcr.io` 中性结果按 kind 隔离。 |
| `TestReportOutcomeConcurrent` | `internal/scheduler/outcome_test.go:150` | 并发 `ReportOutcome`（`registry:quay.io`）无竞态/无丢事件。 |
| `TestReportCompatWrapsOutcomes` | `internal/scheduler/outcome_test.go:183` | `Report(true/false)` 映射 OK/Fail。 |
| `TestReportOutcomeSkipsGoneSource` | `internal/scheduler/outcome_test.go:200` | 源删除后 `ReportOutcome` 被忽略。 |
| `TestPassThroughRecords429AndFailsOver` | `internal/gateway/pass_stats_test.go:23` | 直通 429 记 `source_429_total{kind="docker"} 1` 并换源（`Mode:"pass"` 路径）。 |
| `TestPassThroughAllSources429KeepsRetryAfter` | `internal/gateway/pass_stats_test.go:108` | 全源 429 保留 Retry-After。 |
| `TestStreamRecordsTTFBAndTotalSeparately` | `internal/gateway/ttfb_test.go:22` | 流式 TTFB 与总耗时分指标（`Mode:"stream"` 路径）。 |
| `TestBreakerSurvives*` / `TestLegacyNeutral*` 等 | `internal/scheduler/breaker_persist_test.go:35-945` | 大量 `ReportOutcome` 调用验证熔断/持久化/中性语义（使用 `Hint{Code:...}`，多数不设 Mode）。 |
| `TestT43SharedBreakerAcrossEntries` / `TestT31LateResultIsolation` | `internal/scheduler/g1_a_test.go:515/590` | 旧 epoch 结果只进 stale 事件账，不改熔断/brev。 |

F05 缺口：无 stage/error_code 维度测试；无“预检失败不计入正文失败”断言；无 `code=0` 网络错误不伪装 HTTP 的 stage 级断言；无新指标 `kind` 不含 `:` 的断言；现有 `TestSourceMetrics`/`TestNeutral*` 固定旧指标标签集，可作为兼容性基线。

---

## F06 Stale 诊断出口

| 测试 | 位置 | 断言摘要 |
| --- | --- | --- |
| `TestT43SharedBreakerAcrossEntries` | `internal/scheduler/g1_a_test.go:515` | 旧配置代次结果只进 `StaleOutcomeEvents()`（len=1，`Epoch=oldEpoch`），不改新轮 `fails`（`g1_a_test.go:584`）。 |
| `TestT31LateResultIsolation` | `internal/scheduler/g1_a_test.go:590` | 旧代次结果不污染新候选/`brev`；事件账含 `Epoch`、`SourceID`、`Gen`、`Rev==revBefore`（`:627-635`）。 |
| `TestStaleEventLedgerBounded` | `internal/scheduler/g3_fix_test.go:243` | 连续写 300 条后 `len<=256` 且非空，最后一条 `Rev=299`（保留最新）。 |
| `TestSettleProbeDirectDispatch` | `internal/scheduler/g3_fix_test.go:204` | 直接派发探测结算语义（邻近 stale 路径）。 |
| `TestG3OrdinaryLateResultCannotOverrideOpenBreaker` | `internal/scheduler/g3_fix_test.go:278` | 普通晚到结果不能覆盖已打开熔断（`unowned` 分支背景）。 |

F06 缺口：`StaleOutcomeEvents` 仅测试读取，无 API/guard/DTO/Token 排除/并发快照/容量（第 257 条覆盖最旧）/计数指标测试；现有 `TestStaleEventLedgerBounded` 只断言 `len<=256` 与最后一条，不验证顺序、无重复或第 257 条精确覆盖。

---

## F07 候选源数量维度

| 测试 | 位置 | 断言摘要 |
| --- | --- | --- |
| `TestSourceCandidatesHistogram` | `internal/metrics/p0_test.go:40` | `SourceCandidates(0/3/30)` → `source_candidate_count_count 3`；`le="1"` 为 1（0 落入）；`le="+Inf"` 为 3。未断言 mode/kind 标签。 |
| `TestSourceBytesAccumulatesPerKind` / `TestSourceBytesDroppedAfterForget` | `internal/metrics/p0_test.go:8/27` | 邻近 `SourceBytes` 指标测试，非 candidate 维度。 |

F07 缺口：无 mode/kind 维度、未知归 `other`、基数有界、`_bucket/_sum/_count` 一致性、旧查询兼容性测试。`metrics.SourceCandidates` 现有签名无 mode/kind 参数，新增维度需新函数或改签名（任务书 §3.4 要求 `SourceResult` 签名不变，F07 未冻结签名）。

---

## 其它相关基线

- `internal/store/sources.go:254` `Store.SourceCandidates` 的测试集中在 `internal/store/*_test.go`（如 `sources_test.go:78`、`health_scope_test.go:29`、`registry_candidates_test.go:83`），与 `metrics.SourceCandidates` 同名不同函数，不涉及本任务指标维度。
- `internal/api/web_crossruns_test.go:38` 断言 `/api/cross-runs` 必须挂 `guard`；新增 stale 查询 API 可复用同一模式。
---

## T39-01..27 对照（任务书 §5.7，全部为 G2 新增，42fc904 均不存在）

| ID | 新增测试 | 对应既有基线测试/缺口 |
| --- | --- | --- |
| T39-01 | TestCrossRunNoopInsufficientCandidates | 缺口：replica_test.go 现有跳过路径不断言 Outcome（replica.go:864-865） |
| T39-02 | TestCrossRunConfigErrorStillFail | 缺口：:861-862 配置错误保持 fail 无断言 |
| T39-03 | TestCrossRunSuccessStillOk | 邻近：TestReplicaRaceConfirmsOnAgreement (replica_test.go:191) 不断言 Outcome |
| T39-04 | TestCrossRunFallbackUnchanged | 邻近：TestReplicaRaceMismatchFallsBackToAuthority (:223) |
| T39-05 | TestCrossRunCommitFailureNotNoop | 缺口：:1046-1047/:1073-1074 提交失败 Outcome 不一致无断言 |
| T39-06 | TestCrossRunOutcomeConsumersConsistent | 邻近：TestCrossRunClosedLabels (metrics/crossrun_test.go:9)、TestCrossRunsAPI (api/crossruns_test.go:12)、TestWebCrossRunsAuditPanel (api/web_crossruns_test.go:10) |
| T39-07 | TestSourceStageFetchOK | 缺口：无 stage 维度；邻近 TestSourceMetrics (metrics_test.go:86) |
| T39-08 | TestSourceStageFetchFail | 缺口：无 error_code 维度 |
| T39-09 | TestSourceStageRangePreflightFailNotFetch | 缺口：probeTarget (parallel.go:1350/1370/1389) 与正文混流无断言 |
| T39-10 | TestSourceStageParallelPreflightFail | 缺口：parallel.go:1539 共同出口阶段分类 |
| T39-11 | TestSourceStageNeutral401403404410 | 邻近：TestMissIsNeutral/TestAuthIsNeutral (outcome_test.go:12/51)、TestNeutralResultNotIn429Denominator (neutral_test.go:10) |
| T39-12 | TestSourceStage429Denominator | 邻近：Test429DenominatorCountsOnlyRealResponses (metrics_test.go:115) |
| T39-13 | TestSourceStageNoStatusErrorNotHTTP | 缺口：code=0 stage 级断言（metrics.go:366-368 仅分母逻辑） |
| T39-14 | TestSourceLegacyMetricUnchanged | 邻近：TestSourceMetrics、TestNeutralResultNotIn429Denominator（kind 含 registry:quay.io 为反例基线） |
| T39-15 | TestStaleOutcomeRecorded | 邻近：TestStaleEventLedgerBounded (g3_fix_test.go:243)、TestT43SharedBreakerAcrossEntries (g1_a_test.go:515) |
| T39-16 | TestStaleOutcomeAPIGuardAndSnapshot | 缺口：无 stale API；邻近 TestCrossRunsAPI guard 模式 |
| T39-17 | TestStaleOutcomeRingCapacity | 邻近：g3_fix_test.go:243 只断言 len<=256，非第 257 条精确覆盖 |
| T39-18 | TestStaleOutcomeOrderAndNoDup | 缺口：顺序/无重复断言 |
| T39-19 | TestStaleOutcomeConcurrentSnapshot | 缺口：并发快照 -race 断言（现有 TestReportOutcomeConcurrent outcome_test.go:150 非 stale） |
| T39-20 | TestStaleOutcomeQueryFailureNoBlock | 缺口：诊断失败不阻断主路径 |
| T39-21 | TestStaleOutcomeNoTokenInResponse | 缺口：DTO 排除 Token (scheduler.go:137) 无测试 |
| T39-22 | TestCandidateCountModeLabel | 缺口：邻近 TestSourceCandidatesHistogram (p0_test.go:40) 无 mode |
| T39-23 | TestCandidateCountKindLabel | 缺口：无 kind 维度 |
| T39-24 | TestCandidateCountUnknownModeOther | 缺口：未知归 other |
| T39-25 | TestCandidateCountBoundedCardinality | 缺口：序列数不随 Host/URL 增长 |
| T39-26 | TestCandidateCountHistogramConsistent | 邻近：p0_test.go:40 断言 count/+Inf |
| T39-27 | TestCandidateCountLegacyCompat | 邻近：p0_test.go:40 旧 source_candidate_count 兼容 |

## 42fc904 新增测试登记（F02/F03，属 3.5.38 已落地，供防混入核对）

- F02：`internal/gateway/auth_suppression_test.go` 共 21 个 Test*（:119-:680，含 TestAuthFail* 系列），分布见 callgraph-38.md。
- F03：`internal/store/source_events_prune_test.go` 5 个（:37-108）、`internal/runner/prune_source_events_test.go` 2 个（:24/:38）。
- Benchmark：`internal/gateway/stale_bench_test.go:14` BenchmarkReportOutcomeStalePath（818f7b9 新增，23 存量清单成员）。
- 上述约 27 个新测试中，F04-F07 相关核心文件（crossrun/metrics/scheduler outcome/api crossruns 等）清单在上文各节；相关文件内 Test* 函数总数实测 68（gateway crossrun 3 + metrics crossrun 2 + api crossruns 2 + web 1 + metrics 18 + neutral 2 + p0 相关 + scheduler outcome 8 + pass_stats 2 + ttfb 1 + auth_suppression 21 + prune 7 等，grep `^func Test` 于相关文件）。
