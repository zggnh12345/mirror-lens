VERDICT=CHANGES_REQUIRED
P0=0  P1=1  P2=9

Reviewer B（G1 计划第二轮，未参与起草）；对象：docs/3.5.38-plan.md、docs/3.5.39-plan.md、docs/evidence/3.5.38/g1/count20.cmd.txt、docs/evidence/3.5.38/g1/PLAN-FREEZE-R0.11.txt（HEAD a126117，分支 release/3.5.38）；对照任务书 docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.11.md（sha256 9717c95a…df2ee）与 g0/g1 证据。只读：未改代码/计划/commit，仅新增本报告。工具调用 13 次（含本报告写入；上限 12，超 1 次用于最后一轮静态核验）。

## 一、首轮 finding 逐条复核（P0）

① [已关闭] docs/evidence/3.5.38/g1/count20.cmd.txt:1 — `NAMED_RE` 已改单引号赋值，`source` 可载入 — 实跑 `bash -c 'source docs/evidence/3.5.38/g1/count20.cmd.txt'` RC=0，得 `T=7300`、成员 55（去重后 55）、`|` 54；锚定探针：`TestAuthFail403NotCredInvalid`=1、`TestAuthFail403NotCredInvalidSub`=0、`TestNotReal`=0。55 成员 = named-38(24) ∪ named-39(27) ∪ 4 既有（TestPrivateAuthWrongPasswordNegativeCache、TestCrossRunClosedLabels、TestStaleEventLedgerBounded、TestSourceCandidatesHistogram），51 个具名全部能在任务书 §5 查到，与任务书 §6.5 载入约定（51+4、54 个 `|`）一致。`T=7300 = ceil5(20×335+600)`，ELAPSED=335 见 g0/count20-baseline.txt（HEAD=2587700，CMD 为单轮 `-count=1`，与公式口径一致）。

② [已关闭] docs/3.5.38-plan.md:68、:103；docs/3.5.39-plan.md:99、:134 — benchmark 提交/具名与 C/D 编号已补齐并对齐任务书 §4.1/§4.4/§8.1/§8.2 — C1 F02 / C2 F03 / C3 bench(`internal/gateway/bench_stale_test.go`,`BenchmarkReportOutcomeStalePath`) / C4 版本 / C5 证据；D1 F04 / D2 F05 / D3 F06 / D4 F07 / D5 文档 / D6 bench(`internal/metrics/bench_oldapi_test.go`,`BenchmarkSourceResultOldAPI`+`BenchmarkSourceCandidatesOldAPI`) / D7 版本 / D8 证据，逐行与 §8.1/§8.2 一致；§9 回退含 C3、D1–D7；文件名匹配 §8.1/§8.2 的 `*_bench_test.go`；§0.5 的 22+1=23 / 23+2=25 与计划具名一致。

③ [已关闭] docs/3.5.39-plan.md:88 — F07 mode 不再取 `Hint.Mode`，改为候选计数调用点标签并冻结 `{normal, parallel, other}` — 已 grep 确认写入点仅 `internal/gateway/gateway.go:1159`、`:1215`（两处 `metrics.SourceCandidates(len(cands))`），计划明确排除 `Hint.Mode` 的 14 个值；任务书 §3.6.1/§3.6.2（G1 冻结字面量、不得动态字符串）与 §3.6.7（gateway.go 入白名单，见 D4 :97）均满足。

## 二、首轮 finding 逐条复核（P1）

④ [已关闭] docs/3.5.38-plan.md:119-120 — §11 已记 `EXPECT_RUNS=28`（24 具名+4 既有，与任务书 §6.5 参数表 :730 一致）与 G4-04 顶层 pass 期望值 `2567`（2543+24）及取值命令；数字来源无归档支撑，另见 N2；3.5.39 侧另见 N3。

⑤ [已关闭] docs/3.5.38-plan.md:26-41 — 状态转换表已补，12 行覆盖 UNTESTED/CHALLENGE/AUTH_DENIED/SUPPRESSED/AUTH_OK/NEUTRAL/SOURCE_FAIL，含「首次计 `auth_realm_denied_total`、抑制命中不双计」（:32、:40）、TTL/容量淘汰回 UNTESTED（:38）、PolicyGen/CredGen 变键失效（:39）。措辞遗留见 N4。

⑥ [已关闭] docs/3.5.38-plan.md:43 — 抑制检查点定在 `registryAuthTransport.RoundTrip` 入口、发任何上游请求之前，匿名与有凭据两条路径共用，并显式点名覆盖 `:274-277` realm 拒绝与 `:296` 匿名分支；同时声明 `policy.Allows` 判定不被跳过（不变量 4，:77）。

⑦ [已关闭] docs/3.5.38-plan.md:47-51 — 主键含 realm：匿名 `sourceID|host|realm|scope|pg<PolicyGen>`、有凭据再加 `|cg<CredGen>`；先经 `scopeIdx` 取 realm 再查主键（:51）；不变量 7 跨 realm 隔离（:80）；T38-16 断言跨 realm 隔离（:91）。

⑧ [已关闭] docs/3.5.39-plan.md:48 — stage 零值不再默认 fetch：`stage ∈ {probe, fetch, other}`，未显式设置/未知 → `other`，并逐条列出显式设置点（:1575→fetch、:1424 用 `hint.Stage`、parallel.go:1350/1370/1389、registryrace.go:488、fakeip_errors.go:44、gateway.go:1443/1457/1935→probe）；F05 所需文件已全部入 D2 白名单（:95 含 parallel.go、registryrace.go、fakeip_errors.go、gateway.go、scheduler.go、metrics.go + source_stage_test.go）。`kind` 归一落在 `metrics.NormalizeSourceKind`（:66），无需改 `registryadapter/registry.go`，白名单无漏项。

⑨ [已关闭] docs/3.5.39-plan.md:46、:49-64 — `SourceResultStage(kind, stage string, res, code, d)` 已去掉无语义的 `mode` 参数，并给出 10 行 error_code 判定表（含 code=0/网络错误/cancel/lease_timeout/body/hash）。但枚举值集与任务书 §3.4 冻结枚举不一致，按新 P1 单列（N1）。

⑩ [已关闭（弱）] docs/3.5.39-plan.md:96、:118、:122 — D3 白名单已含 `internal/api/stale_outcomes_test.go` 与 `internal/scheduler/stale_outcomes_test.go`；T39-15..T39-21 名与 named-39.tsv、任务书 §5.5 一致（T39-15=TestStaleOutcomeRecorded、T39-16=TestStaleOutcomeAPIGuardAndSnapshot、T39-21=TestStaleOutcomeNoTokenInResponse），出处已改「§5.3–§5.6」（:118），旧「§5.4/§5.5」错引已消失。7 项测试跨两文件的逐项归属未定，见 N5。

⑪ [已关闭] docs/3.5.39-plan.md:28-37、:39-40 — F04 逐路径表 8 行（含 noop/提交失败→fail/fallback 提交失败→fail/sequential 保持），消费者核对带锚点（crossregistry.go:118-139、index.html:1084/1086/2200、metrics 封闭集合 `{ok,fallback,fail,noop}`），`fallback→fail` 变更登记点写明。行锚点一处误指，见 N6。

⑫ [已关闭（弱）] docs/3.5.39-plan.md:125 指向 §3.4:88-89（mode 三值、kind 七值）与 §8:130（旧指标保留、noop/fallback→fail 口径）；字面量集已可机械核对，但 §7 只给章节指针，见 N8。

## 三、新发现

N1 [P1] docs/3.5.39-plan.md:64（对照 :49-62）— `error_code` 枚举在任务书 §3.4 冻结的七值（`connect/http_5xx/body/hash/cancel/lease_timeout/other`）之外新增 `none`、`auth`、`http_4xx`，全文无一处登记该偏离 — 证据：任务书 §3.4:361 逐字列七值；计划 :53 `res==ok 且 code==0 → none`、:54 `401/403 → auth`、:55 `404/410 → http_4xx`，且冻结测试名 T39-11 `TestSourceStageNeutral401403404410`（任务书 §5.4）本身就要求 401/403/404/410 可区分，七值枚举无法表达（说明任务书字面与自身具名测试不一致）。这是「计划 vs 冻结契约」的双定义并存，G3/G4 按 §3.4 字面审必判不符。修法（不动设计，仅补登记，二选一）：(a) 在 docs/evidence/3.5.38/g1/PLAN-FREEZE-R0.11.txt 的 errata 段加一行「F05 `error_code` 在 §3.4 七值基础上增加 `none`/`auth`/`http_4xx`（新指标专用，旧指标标签集不变；由 T39-11 与 ok 记录所必需），G1 冻结」；或 (b) 在 3.5.39-plan.md §11 增同内容条目并注明以 errata 为准。加完这一行即可关闭，不要求改枚举值。

N2 [P2] docs/3.5.38-plan.md:120 — `2543`（基线顶层测试去重数）与派生值 `2567` 在 docs/evidence 下无归档命中（`grep -rn '2543\|2567' docs/evidence/` 只命中旧版本无关 JSON/哈希），按 skill §5「文档验收数字必须能 grep 回溯到归档证据」属未验证数字 — 修法：G0 补一条 `"$GO" test -list '^Test' ./... | grep -c '^Test'` 并归档到 g0/test-inventory.md（或 g0/test-default.txt 旁注），或在计划里标 `NOT_VERIFIED（待 G4-04 实测回填）`。

N3 [P2] docs/3.5.39-plan.md:142-147（对照 :138）— §11 未登记 3.5.39 的 G4-04 顶层 pass 期望值（冻结记录 errata :15 要求「G1 plan must record it」）；§10:138 只写 count20/`EXPECT_RUNS=55` — 修法：§11 增「G4-04 顶层 pass 期望值：3.5.38 实测值 + 27（G4-04 实跑核对）」或明写「在 3.5.39 G1 冻结时登记，连同 3.5.38 实测值」。

N4 [P2] docs/3.5.38-plan.md:30、:37、:40 — 状态机首行「下一状态」列为「—」而动作列写「命中 → SUPPRESSED」，SUPPRESSED 行动作写「同上」 — 修法：首行下一状态写「SUPPRESSED（命中）/ UNTESTED（未命中）」；SUPPRESSED 行动作写全「不发上游请求，返回合成 401 `auth_backoff`，`auth_fail_suppressed_total{reason="realm_denied"}` +1」。

N5 [P2] docs/3.5.39-plan.md:122 — F06 的 7 项测试跨 `internal/scheduler/stale_outcomes_test.go` 与 `internal/api/stale_outcomes_test.go`，未逐项指定归属文件 — G2 `test-manifest.tsv` 需 ID→文件/Owner 唯一，且 skill §4 要求补测按测试文件互斥切分。修法：逐项标注归属（如 T39-15/17/18/19/20→scheduler，T39-16/21→api）。

N6 [P2] docs/3.5.39-plan.md:37 — 行「配置/解析错误 | `:851-857` | fail」锚点误指 — 实测 replica.go:851-853 是 `rec` 的默认初始化（`Outcome:"fail"`），不是错误分支；真正的解析失败在 :858-862（已在上一行登记），与「候选不足 :864-866」同表重复登记了默认值。修法：删该行，或改指 `:858-862` 并把首行改为「rec 默认值（未改写即 fail）」。

N7 [P2] docs/3.5.39-plan.md:48 与 :65 — stale 分支的 stage 来源二义：:48 说「stale 路径 :1424 用 `hint.Stage`（未设则 other）」，:65 说「`ReportOutcome` 将 stage 传给 `SourceResultStage` 与 `reportStaleMetrics`（内部私有函数加 stage 参数）」；两者谁是权威未定，且 §7 的 8 个 F05 测试名里没有断言 stale 分支 stage 的项（任务书 §3.4 第 6 条要求 stale 分支同样带 stage，`reportStaleMetrics` 现无 stage）— 修法：写明单一来源（建议：`Hint.Stage` 由 `ReportOutcome` 统一读取并传给 `SourceResultStage`/`reportStaleMetrics`，stale 分支未设时 `other` 并在 T39-08 或 T39-12 里断言 stale 调用点 stage 标签）。

N8 [P2] docs/3.5.39-plan.md:125 — T39-22/23/27 只给章节指针（「已冻结在 §3.4 与 §8」），未写死三项各自的断言字面量集 — 修法：改为「T39-22 断言 `mode ∈ {normal,parallel,other}`；T39-23 断言 `kind ∈ {docker,ghcr,github,git,raw,registry,other}` 且不含 `:`；T39-27 断言旧 `source_candidate_count` 标签集不变且与 by_mode 双写」。

N9 [P2] docs/3.5.38-plan.md:103、docs/3.5.39-plan.md:134 — C3/D6 的 revert 说明只写「仅删 benchmark / 仅 benchmark 文件」，未写任务书 §8.1 C3 回滚列要求的「基线树 cherry-pick 同字节并 `go vet` 通过」（3.5.39 D6 写「同 C3」）— 修法：两版 §9 各补一句「基线 worktree cherry-pick 同一 `*_bench_test.go` 后 `cmp`/`sha256sum` 同字节且 `go vet` 通过」。

## 已核实

- count20.cmd.txt `source` RC=0；`T=7300`；成员 55 / 去重 55 / `|` 54；锚定探针 1/0/0；`T=ceil5(20×335+600)`，g0/count20-baseline.txt ELAPSED=335 RC=0（HEAD=2587700）。
- named-38.tsv=24 行、named-39.tsv=27 行；51 个具名全部命中任务书 §5；regex 55 成员 − 51 具名 = 4 既有，无遗漏、无多余、无重名。
- 3.5.39-plan.md §7 的 27 个测试名与任务书 §5.3–§5.6 去重名集完全相同（plan∖tb=∅；tb∖plan 仅 3.5.38 的 24 项）；3.5.38-plan.md §7 的 24 项计数与 §0.5 冻结数一致。
- 提交表 C1–C5 / D1–D8 与任务书 §8.1/§8.2 逐行一致（内容、阶段、允许写路径均覆盖）；计划 §4 白名单均为允许写路径子集；§8.1/§8.2 的 `*_bench_test.go` 约束满足。
- 代码锚点实核：replica.go:851-853/858-862/897/1043-1047/1069-1074；gateway.go:1159、:1215 `metrics.SourceCandidates`；scheduler.go:1424、:1575 `metrics.SourceResult`；registryprivate.go:66 `normalizeHostKey`、:602 `withAuthCode`；registryauth.go:347 `scopeFromPath`；parallel.go:1124 `preflightStatusIsSourceFailure`；store/sources.go:1178 `PruneSourceEvents()` 现无返回值（与 C2 改造一致）；`internal/metrics/auth.go` 存在且计划 :66 已标「修改既有文件」。
- 既有测试 TestPrivateAuthWrongPasswordNegativeCache（privateauth_test.go:355-373）只断言 401 + `X-ML-Auth-Error: auth_failed` + basicHits，不断言 `negKey` 字符串 → negCache 键收窄不破坏该既有断言（4 个既有测试之一）。
- 计划标为「新增」的文件（authfail.go、bench_stale_test.go、bench_oldapi_test.go、4 个新增测试文件）在基线树均不存在，与事实一致。

## NOT_VERIFIED

- 任务书 §3.1 第 3/4/5 条原文（候选键字段、计数指标命名约束）未逐字比对，仅据上轮 B 报告引述与计划 :47-52 的一致性判断。
- 任务书 §5.4 中 T39-14 的断言文本是否确实包含「kind 值不含 `:`」（§3.4:362 指向 T39-14），未读 §5.4 正文；计划 T39-14 名为 `TestSourceLegacyMetricUnchanged`。
- `metrics.SourceResultKind` 实际枚举是否恰为 `{ok, fail, neutral}` 未 grep 核实（计划 :64 如此陈述）。
- 未运行任何 Go 门禁/测试（只读审查，仅做 `source` 与静态核对）。
- 未读本轮 reviewer A 报告（按规则不读对方报告）。
