# G0 关键结论（3.5.39 F04-F07）

- 代码基线 commit：`42fc9042a108cd9f399fecfdc224c8613a9d4e86`（v3.5.38 代码候选；tag v3.5.38=8f50afc 为 docs-only 后代，internal diff 为空）
- 旧基线 v3.5.37=`55aa964bef6bdacef2730e6c18cabe5b4a387034` 为祖先，F04-F07 文件同 blob（见 code-baseline-notes.txt）；F02/F03 已在 42fc904 落地（见 callgraph-38.md），不改变 F04-F07 结论
- 只读取证，未运行 go test，未访问生产容器/数据库
## 关键结论

1. **F04 缺陷点确认，且存在额外的 Outcome 不一致路径**
   - 候选不足路径 `internal/gateway/replica.go:864-865` 直接返回，`rec.Outcome` 仍是默认 `"fail"`（默认值设于 `:851`，`defer` 在 `:854` 统一记录）。
   - 显式写入 Outcome 的位置只有 `:861`（配置错误 fail）、`:897`（sequential 提交失败 fail）、`:901`（成功 ok）、`:1043`（race 胜者 ok）、`:1069`（权威兜底 fallback）。
   - **新发现**：race 胜者先置 `Outcome="ok"`（`:1043`），随后 `commitReplicaArtifact` 失败只改 `CachePut="rejected"`（`:1046-1047`）并返回错误，Outcome 仍为 `"ok"`；权威兜底提交失败（`:1073-1074`）也保留 `"fallback"`。与 sequential 提交失败显式记 `"fail"`（`:897`）不一致，T39-05 需要覆盖此路径。
   - `replica.go:842` 的早期返回发生在 `rec` 创建之前，不产生任何记录（符合“未进入 CrossRun 不补记 noop”）。
   - sequential 全部副本失败（`:908`）与 race 无结论（`:1081`）保持默认 `"fail"`，是否归 `noop` 需 G1 冻结（按任务书定义应属真实尝试失败）。

2. **F04 全部消费者已定位，`metrics` 封闭集合是当前唯一硬编码枚举**
   - ring：`internal/gateway/crossrun.go:37-86`；`recordCrossRun` `:88-98`（`:97` 调 `metrics.CrossRun`，与 ring 同源）；`CrossRunSnapshot` `:101-106`；Gateway 初始化 `gateway.go:383`（容量 128）。
   - API：`internal/api/crossregistry.go:118-139`（`/api/cross-runs`，`limit` 上限 128，原样 JSON 输出）；路由 `api.go:278` + `guard` `api.go:194-220`。`/api/cross-registry`（`crossregistry.go:25-116`）不消费 outcome。
   - Web：`index.html:1078`（`limit=8` 概览）、`:1084`（`recent.outcome`）、`:1086`/`:2096`（逐条 outcome）、`:2188-2208`（审计面板 `limit=30`，`:2200` 显示 `r.outcome`）。Web 不做枚举校验，`noop` 可直接展示。
   - Metrics：`internal/metrics/metrics.go:426-445`，outcomes 封闭集合在 `:428` 仅 `{ok, fallback, fail}`；未知折叠为 `"other"`（`:430-432`）；导出 `cross_run_total{mode,outcome,vote}` 在 `:1196-1207`。**若不改 `:428`，`noop` 会在指标里变成 `outcome="other"`，而 API/Web 显示 `noop`，直接违反 T39-06 一致性。**
   - `CrossRunState.Outcome` 注释 `crossrun.go:25` 也只列 `ok / fallback / fail`，需同步。CrossRun 仅内存态，无历史持久化/迁移问题。

3. **F05 `SourceResult` 仅两个生产调用点，但预检与正文在调度层完全混流**
   - `metrics.SourceResult` 定义 `metrics.go:353-379`；旧指标导出 `:1123-1128`（`source_requests_total{kind,result}`）；`source_fetch_duration_seconds{kind,mode}` 导出 `:1222-1227`、`:1384-1429`。
   - 仅两处生产调用：`scheduler.go:1424`（`reportStaleMetrics`，由 stale 分支 `:1503/:1510` 调用）与 `scheduler.go:1575`（`ReportOutcome` 正常路径）。`reportStaleMetrics` 仍计入旧 `source_requests_total` 及 429 分母（`:366-371`）。
   - 全部 `ReportOutcome` 入口：`scheduler.go:1396`（`Report` 包装，来自 `gateway.go:1419/1516`）、`fakeip_errors.go:44`、`registryrace.go:488`、`gateway.go:1443/1457/1935`、`parallel.go:1539`（`reportSource` 统一出口）。`reportSource`/`reportSourceError` 的调用方清单见 `callgraph-39.md` §2.3。
   - **预检混流关键路径**：`parallel.go:1331` `probeTarget` 的 Range 预检失败经 `reportSourceError`（`:1350`）与 `reportSource`（`:1370/:1389`）走与正文相同的 `ReportOutcome → SourceResult`；`:1370/:1389` 还把 `Mode` 写成 `"chunk"`，与正文分片不可区分。`parallel.go:1079/1084` 则是正文分片结果（非预检）。
   - `Hint`（`scheduler.go:1363-1371`）只有 `Code`/`Mode`/`RetryAfter`，**无 stage 字段**；`ReportOutcome` 在 `:1437-1443` 取 `hints[0].Mode`，空串归一为 `"other"`。
   - `Hint.Mode` 实测写入值全集：`single`、`stream`、`chunk`、`parallel`、`midparallel`、`head`、`race`、`hedge`、`handover_probe`、`pass`，加空串（→`other`）。未发现 `normal`/`mid`；`normal`/`handover` 仅存在于 `scheduler/lease.go:39/41` 的 `LeaseKind`，不是 `Hint.Mode`。
   - `kind` 可为 `registry:<host>`：`Plan.Sched()`（`adapter.go:164-169`）返回 `SchedKey`；`registryadapter/registry.go:447-452` 对多源 foreign Host 返回 `SchedKey="registry:"+host`，并在 `:375/:415` 写入 Plan；`ReportOutcome` 全部以 `plan.Sched()` 为 kind。现有 `source_requests_total` 已带 Host（`neutral_test.go:13-18`），新指标必须归一为封闭协议族，不能直接复用。

4. **F06 Stale 只有内存账，无任何生产消费者/API/持久化/指标**
   - 事件结构 `scheduler.go:129-139`，字段 `SourceID/Kind/Epoch/Gen/Outcome/Code/Rev/Token/At`，**`Token` 在 `:137`，无 `reason`**。
   - 记录入口 `noteStaleOutcome` `:1401-1414`：`staleEventMax=256`（`:1404`），满后保留最后 255 条再 append（`:1405-1412`），顺序旧→新、无 TTL、`staleMu` 保护（`:203-204`）。快照 `StaleOutcomeEvents` `:142-151`。
   - 触发点：旧配置代次 `:1492-1505` 与归属/令牌失效 `:1467-1491`、`:1506-1512`；两分支都只调用 `noteStaleOutcome` + `reportStaleMetrics` 后 return，**不调用 `persist`（`scheduler.go:1585`，落库函数 `store.RecordOutcome`，`scheduler.go:306`），因此 Stale 结果不进持久化 `source_events`**。
   - `StaleOutcomeEvents` 全仓仅测试调用（`g1_a_test.go:584/627`、`g3_fix_test.go:248`），生产无调用者。`api.Server` 已持有 `sch *scheduler.Scheduler`（`api.go:55`，`New` 在 `:98`），但 `internal/api` 无 stale 路由。
   - 当前无 `stale_outcomes_total` 或任何 stale 指标；`reportStaleMetrics` 只写旧 `SourceResult`。

5. **F07 写入点仅两处，且当前无任何维度参数**
   - `metrics.SourceCandidates(n int)` `metrics.go:700-708`；直方图字段 `:137`、初始化 `:239`、桶 `:55`（`{1,2,3,5,8,12,20}`）；导出 `:1284-1296` 只有 `le` 标签。
   - 生产调用仅 `gateway.go:1159`（`targets()`，`:1146`，`Candidates(plan.Sched())` 后计数）与 `gateway.go:1215`（`parallelTargetsN()`，`:1193`，`CandidatesN(plan.Sched(), n)` 后计数）。
   - 两处 `kind` 实参都是 `plan.Sched()`（可能 `registry:<host>`），当前未传入 `SourceCandidates`；`mode` 无现成实参，`Hint.Mode` 有 10 个值 + 空串，直接使用会产生未收敛标签。`store.Store.SourceCandidates`（`store/sources.go:254`）同名但无关。

## 对 G1 的直接影响（待冻结）

- F04：`noop` 只应赋给 `replica.go:865`（候选不足）；建议同时修正 `:1047/:1074` 提交失败时的 Outcome（至少改为 `fail`），并同步 `metrics.go:428`、`crossrun.go:25` 注释、`index.html` 文案/图例。`:908/:1081` 的默认 `fail` 保留与否需明确登记。
- F05：新指标需显式传入 stage（`Hint` 无 stage 字段，可选新增字段或新函数）；`probeTarget` 的 `:1370/:1389` 当前 `Mode="chunk"` 会污染 mode 维度，需要单独识别预检阶段；`kind` 需将 `registry:<host>` 归一为 `registry`；`SourceResult` 签名必须保持不变（任务书 §3.4）。
- F06：复用 256 条切片即可满足有界，但实现是“copy+append”而非索引环，注意并发快照与顺序；新 API 需从 `api.Server.sch` 取快照、复用 `guard()`、DTO 排除 `Token`（`:137`）；若加 `stale_outcomes_total{outcome}`，取值只能来自现有 `Outcome` 封闭集合（`scheduler.go:1377-1388`：OK/Miss/Auth/Fail/LocalEgress）。
- F07：维度来源与枚举需在 G1 冻结；若保持旧 `SourceCandidates` 签名，需新增函数或在调用点传入 `plan.Sched()` 归一后的 kind 与模式；调用点白名单应包含 `gateway.go:1159` 与 `:1215`。

## NOT_VERIFIED

- 未访问生产容器、生产数据库或生产配置；线上 `metrics.require_token`、实际抓取器、stale 结果出现频率与 Realm 拒绝等运行态事实均未核实（本任务范围外，G5-real 取证）。
- 按任务要求未运行 `go test` / `go vet` / `go build`，所有“测试通过/失败”结论均未实测；测试断言摘要来自源码静态阅读。
- 未执行 `git ls-remote` 远端引用核验；本文件只记录本地 `git rev-parse` / `git diff` 结果。
- `Hint.Mode` 取值来自生产代码字面量 grep，未穷举测试代码或运行时动态构造；未验证外部调用方是否通过其他方式构造 `Hint`。
- `source_events` 是否包含 Stale 结果基于 `ReportOutcome` 控制流（stale 分支提前 return、不调用 `persist`）静态推断，未查库验证。
- F05 各调用点的“阶段”归类为 G0 事实登记；HEAD 无 stage 字段，`probe/fetch/other` 的最终归类及 `registry.go` HEAD 路径的归属需 G1 冻结。
## 42fc904 复核增补（风险项定位）

- `registry:<host>` 风险：`internal/adapter/adapter.go:164-169` `Plan.Sched()` 返回 SchedKey；`internal/adapter/registryadapter/registry.go:447-452`（`sched()` 函数）在 `multiOriginHost && foreign && !isGhcrHost` 时返回 kind=`registry`、SchedKey=`registry:<host>`，`:375/:415` 写入 Plan。全部 `ReportOutcome`/`SourceCandidates` 调用点传 `plan.Sched()`，故旧指标 `source_requests_total{kind}` 已带 Host（`internal/metrics/neutral_test.go:13-18` 直用 `registry:quay.io`）；新指标若直用 kind 将按 Host 增基数，必须归一 `registry:<host>->registry`、未知->`other`。
- Hint.Mode 全集（生产字面量实测，见 callgraph-39.md §2.5）：`single, stream, chunk, parallel, midparallel, head, race, hedge, handover_probe, pass` + 空串（`scheduler.go:1441-1443` 归一 `other`）。注意 `parallel.go:1370/:1389` 预检以 `chunk` 冒充正文分片。
- 指标清单（相关）：`source_requests_total{kind,result}` metrics.go:1124-1127；`source_429_total{kind}` :1131-1136；`source_miss_total{kind,code}` :1138-1143；`cross_run_total{mode,outcome,vote}` :1197-1207（封闭集 :427-429）；`source_http_responses_total{kind}` :1216-1220（429 分母）；`source_fetch_duration_seconds{kind,mode}` :1222-1227；`source_candidate_count{le}` :1285-1295（桶 :55 `{1,2,3,5,8,12,20}`）；preflight 三指标 `internal/metrics/preflight.go` writePreflight（`targets=skipped+capped+probe` 不变量见文件头注释）。全仓无 `stale_outcomes_total`、无 stage/error_code 维度指标。
- CrossRun fallback 依据：仅 `replica.go:1069` 权威兜底路径置 `Outcome="fallback"`，前提是权威槽 `authArt.tmp!="" && authArt.sha!=""`（已校验正文，:1061-1068）且 `commitReplicaArtifact` 成功才记 `CachePut="committed"` 返回；提交失败（:1073-1074）只置 `CachePut="rejected"` 仍记 fallback（与 sequential 提交失败 :897 显式 fail 不一致，T39-05 需覆盖）。race 胜者路径 :1043 先置 ok、:1046-1047 提交失败同样不回写 Outcome。
- StaleEvent Token 风险：`scheduler.go:129-139` 字段区中 `Token uint64` 在 `:137`，`noteStaleOutcome`（:1401-1414，:1411 `Token: c.ProbeTok`）写入，`StaleOutcomeEvents()`（:142-151）整结构体 copy 返回、无脱敏；当前仅测试调用（g1_a_test.go:584/627、g3_fix_test.go:248），生产无消费者。一旦经 API 导出必须建 DTO 排除 Token 并断言响应不含 token 值（T39-21），否则探测令牌可被读取方用于伪造结算归属（`ReportOutcome` :1473-1491 以 ProbeTok 做归属校验）。
- F02 已落地对 F05 的影响：`authfail.go` 抑制只在 registryAuthTransport 层（见 callgraph-38.md），不写 Hint/SourceResult，401/403 在 scheduler 仍为中性（OutcomeAuth），F05 阶段隔离无需感知抑制表；但预检 401/403 仍不进 source-failure（parallel.go:1124-1139），重复探测由 transport 抑制而非调度侧。

## NOT_VERIFIED（增补）

- 未访问生产 DB/配置：线上 `registry:<host>` 实际 Host 集合、stale 事件频率、realm 拒绝 URL 均 NOT_VERIFIED。
- 未运行任何测试；T39-01..27 在 42fc904 源码中均不存在（grep 无命中），为 G2 新增测试，见 test-inventory.md。
