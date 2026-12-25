VERDICT=CHANGES_REQUIRED P0=0 P1=2 P2=3

# 3.5.39 G3 r1-A：D1–D7 实现一致性审查

- 仓库/分支/HEAD（复核时点）：`/opt/data/repos/mirror-lens`，`release/3.5.39`，`09f3b355bd5a666589ba9fb8310788d7f423f4237b55`（与派发一致）；基线 `42fc904`（v3.5.38）。
- 对照计划：`docs/3.5.39-plan.md` v5（§3 设计、§4 白名单 D1–D8、§5 不变量、§7 测试矩阵）。
- 范围：静态回源 F04/F05/F06/F07 代码与具名测试体；按包实跑具名子集（见 §5）。未跑全量、未改代码、未提交。
- 结论口径：代码静态正确 ≠ 具名测试有判别力。下文 P1-2 专指测试判别力缺口（删除对应实现行后测试仍绿），与代码静态结论分列。

## 发现汇总

| ID | 级别 | 一句话 |
|---|---|---|
| F39G3-A1 | P1 | F05 三个 fetch 叶子漏赋 `Stage`，运行期落 `stage="other"`，与计划 fetch 清单不符 |
| F39G3-A2 | P1 | 多个具名测试无判别力：F04 T39-05 未触达提交失败、F05 T39-09/10 为合成上报且 T39-10 空转、fakeip 穿透/hash/stale-stage 无断言 |
| F39G3-A3 | P2 | `SourceResultStage` 实际签名比计划 §3.2 第 51 行冻结签名多 `errKind` 参数（计划第 77 行又要求透传 errkind），计划内部不一致，缺 errata |
| F39G3-A4 | P2 | 提交归属偏离：F06 计数与 F07 双写落在 D2 提交 `9f14ff3`，D3/D4 提交不自包含，与计划 §9「每个提交独立可 revert」表述不符（文件集本身在白名单内） |
| F39G3-A5 | P2 | F06 API 测试未走 mux guard、未注入带 Token 事件（空快照直调 handler）；guard 与 DTO 无 Token 由静态回源成立，运行期证据弱 |

## 1. F04（noop / 提交失败 fail / metrics 封闭集）

代码静态成立：

- `noop` 唯一新增落点：`internal/gateway/replica.go:865`，仅在 `len(targets) < 2` 分支置 `rec.Outcome = "noop"` 后返回；`replicaTargets` 解析失败仍 `fail`（`replica.go:861`），配置错误不改写 noop。
- race 胜者提交失败：`replica.go:1048` 在 `cerr != nil` 分支将先置的 `ok` 改为 `fail`；权威兜底提交失败：`replica.go:1076` 将 `fallback` 改为 `fail`。两处均在 `rec.CachePut = "rejected"` 同分支，与 sequential 既有 `replica.go:898` 对齐。半成功路径（提交成功）保持 `ok`/`fallback` 已回源核对。
- metrics 封闭集：`internal/metrics/metrics.go:530` `outcomes := {ok, fallback, fail, noop}`；未知值 `metrics.go:534-536` 折叠 `other`。
- `crossrun.go:25` Outcome 注释同步为 `ok / fallback / fail / noop`。
- 消费者：`internal/api/crossregistry.go:118-139` 区域原样透传 `CrossRunState`，API 层不折叠 noop（静态成立）。

具名测试（`internal/gateway/crossrun_noop_test.go`，共 6 个 + API 1 个）：

- T39-01 `TestCrossRunNoopInsufficientCandidates`：删映射后断言 ring `noop`，有判别力。
- T39-02 `TestCrossRunConfigErrorStillFail`：关 store 后断言 `fail`，有判别力（日志显示走副本候选解析失败路径）。
- T39-03 `TestCrossRunSuccessStillOk`、T39-04 `TestCrossRunFallbackUnchanged`：分别断言 `ok`/`fallback` 且校验交付正文，有判别力。
- T39-05 `TestCrossRunCommitFailureNotNoop`：**无判别力（P1-2 的一部分）**。测试先 `f.st.Close()` 再调用，日志实测为「副本候选解析失败」WARN（`replica.go:858-862` 解析失败→`fail` 分支），从未触达 `commitReplicaArtifact` 的 `cerr` 分支；删除 `replica.go:1048` 与 `:1076` 两行新代码后该测试仍绿。race/fallback 提交失败的 fail 语义目前只有静态证据，无具名运行期证据。
- T39-06 `TestCrossRunOutcomeConsumersConsistent`（gateway 侧）：只断言 ring 为 `noop` 且非空串，未触达 metrics 封闭集；API 侧 `TestCrossRunOutcomeConsumersConsistentAPI` 用空 `Server{}`、空 items 循环枚举校验，未产生 noop 样本透传。noop 经 API 透传与 metrics 不折叠均无运行期断言（静态成立）。

## 2. F05（SourceResultStage 签名与导出 / 双写 / Hint 透传 / fakeip / hash 唯一点 / 逐叶子 Stage）

成立项：

- 导出与双写：`metrics.SourceResultStage`（`metrics.go:458`）、`NormalizeSourceKind`（`metrics.go:406`）均导出。新 counter `source_requests_by_stage_total{kind,stage,result,error_code}`（导出 `metrics.go:1283-1286`）与 histogram `source_request_stage_duration_seconds{stage,result}` 同步；旧 `SourceResult`/`source_requests_total` 路径未改语义，T39-14 实测旧指标 kind 原样 `registry:registry.k8s.io`、新指标归一 `registry` 且无冒号，通过。
- `ReportOutcome` 两路透传：正常路径在 `scheduler.go:1604-1605` 双写 `SourceResult` + `SourceResultStage(kind, stage, res, code, errKind, d)`；两条 stale 分支（`scheduler.go:1531-1532`、`1538-1539`）均调用 `reportStaleMetrics(kind, o, code, mode, d, stage, errKind)`，其内部 `scheduler.go:1446-1447` 双写。`Report`（`scheduler.go:1398-1405`）透传 hints 至 `ReportOutcome`，不丢 `Stage/ErrKind`。
- `Hint.Stage/ErrKind` 新增字段（`scheduler.go:1371-1376`），`ReportOutcome` 从 `hints[0]` 取值（`scheduler.go:1463-1466`）；`OutcomeLocalEgress` 时在 scheduler 侧强制 `stage="other"`（`scheduler.go:1468-1471`），与 gateway 侧双保险。
- fakeip 两落点：`forceStageOther`（`fakeip_errors.go:35-42`）复制 hints 写死 `Stage="other"`、保留其余字段（含 ErrKind）；`:39 connect_control` 分支单独强制（`fakeip_errors.go:50`，经 `reportSource`，不经 :44 出口），`:44` LocalEgress 出口强制（`fakeip_errors.go:55`）。两处落点与计划 §3.2 一致。**但计划要求的穿透子断言（叶子传 fetch、出口记 other，含 :39 子断言）无具名测试覆盖（P1-2）。**
- hash 唯一写入点：全仓生产代码 `ErrKind:` 仅一处——`parallel.go:1030` `Hint{Stage: "fetch", ErrKind: "hash"}`，且仅 `len(srcs) == 1` 时上报，符合计划可达子集冻结。**但无具名测试断言 hash 行出现（P1-2）。**
- probe 叶子全覆盖：`parallel.go:1350/1370/1389`（3）、`handover.go:295`（1）、`registry.go:411/418/428/439/442`（5）均为 `Stage: "probe"`。
- fetch 叶子抽查成立：`gateway.go:1385/1421/1445/1459/1872` 与变量 hint `gateway.go:1926`（`hint.Stage = "fetch"`）、`stream.go:682/694/708/954/1909/2033`、`registryrace.go:376/488`、`midparallel.go:386/389`、`parallel.go:1030` 均为 fetch。

不符合项（P1-1）——三个 fetch 叶子漏赋 Stage，运行期落 `other` 而非计划冻结的 `fetch`：

| 叶子 | 计划清单 | 实际代码 |
|---|---|---|
| `internal/gateway/gateway.go:1518` `settleTarget` 失败 `g.sched.Report(..., hint)` | fetch（计划 `gateway.go:1516`，行号偏移 +2） | `var hint scheduler.Hint` 仅设 `RetryAfter/Code`（`gateway.go:1513-1517`），无 `Stage` → `other` |
| `internal/gateway/parallel.go:1079-1080` 并行分片失败记账 | fetch（计划 `parallel.go:1079`） | `Hint{Code: ..., Mode: "parallel"}` 无 `Stage` → `other` |
| `internal/gateway/parallel.go:1084-1085` 并行分片成功记账 | fetch（计划 `parallel.go:1084`） | `Hint{Code: 206, Mode: "parallel"}` 无 `Stage` → `other` |

影响：并行填充主路径成功/失败样本与 settleTarget 失败样本在新指标中记为 `stage="other"`，与 probe/other 语义混杂；旧指标计数不变（无下载行为变化），属观测维度缺陷。修复为三处补 `Stage: "fetch"`（均为 D2 已授权文件，无白名单障碍）。

具名测试判别力（P1-2 的组成部分，`internal/gateway/source_stage_test.go`）：

- T39-07/08/11/12/13 直接以合成 `Hint{Stage: "fetch"}` 调 `ReportOutcome` 断言派生行（ok→other、503→http_5xx、401/403/404/410→neutral/other、429→http_5xx、code=0→connect），对 `deriveErrorCode`/`normStage` 有判别力，但不经过任何叶子赋值点——P1-1 的三处漏赋删改对这组测试不可见。
- T39-09 `TestSourceStageRangePreflightFailNotFetch`：构造 `plan`/`srv` 后未使用（`_ = plan`），实际以 `Candidate{ID: 1}` + 合成 probe hint 上报；未驱动真实 `probeTarget`。
- T39-10 `TestSourceStageParallelPreflightFail`：只渲染注册表并断言不含 `stage="fetch"`，无任何上报动作，空转（恒绿）。
- stale 分支 stage 断言（计划要求并入 T39-11/T39-13 的 stale 子用例）：两测试均走正常路径，未构造 stale 候选，`reportStaleMetrics` 的 stage 透传无运行期断言（代码静态成立）。

签名偏差（P2-1）：计划 §3.2 第 51 行冻结 `SourceResultStage(kind, stage string, res SourceResultKind, code int, d time.Duration)`，实现为 `SourceResultStage(kind, stage string, res SourceResultKind, code int, errKind string, d time.Duration)`（`metrics.go:458`）。计划第 77 行又要求 `ReportOutcome` 将 `stage/errkind` 传给 `SourceResultStage`，两处冻结口径互斥；实现选择了第 77 行口径（功能必需，`hash` 显式分类须有入参通道）。建议补 errata 登记签名变更，不建议回退实现。

## 3. F06（DTO 无 Token / guard 同位 / noteStaleOutcome 单点递增 / 256 上限）

成立项：

- DTO 无 Token（编译期）：`internal/api/crossregistry.go:144-153` `staleOutcomeDTO` 字段仅 `source_id/kind/outcome/code/at/epoch/gen/rev`，无 Token 字段；handler 显式逐字段拷贝（`crossregistry.go:180-183`），不透传 `StaleOutcomeEvent.Token`。编译期即不可能输出 Token。
- guard 同位：`internal/api/api.go:278-279`，`/api/cross-runs` 与 `/api/stale-outcomes` 相邻同级，均 `guard(...)` 包裹；stale 为只读 GET，无 csrf（与 cross-runs 同模式）。
- 单点递增：`metrics.StaleOutcomeInc(staleOutcomeLabel(o))` 仅在 `noteStaleOutcome`（`scheduler.go:1416`）一处调用；`noteStaleOutcome` 全仓仅两个调用点（`scheduler.go:1531`、`1538`，即两条 stale 分支），正常路径不经此函数。映射 `ok/fail/neutral/other` 与计划 §3.3 表一致（`scheduler.go:1424-1436`），导出 `stale_outcomes_total{outcome}`（`metrics.go:1456-1460`）；`StaleOutcomeInc` 内部再折叠未知值为 `other`（`metrics.go:833-842`）。
- 256 上限：`scheduler.go:1411` `const staleEventMax = 256`，超限左移覆盖最旧；`StaleOutcomeEvents()` 返回拷贝快照。T39-17 实测 300 条写入后保留后段记录，通过。

弱项（P2-2/P2-5）：

- F06 计数落点提交归属在 D2（`9f14ff3` 的 `scheduler.go` diff 首行即 `StaleOutcomeInc`），D3 提交 `e12cdb5` 仅含 api 两文件 + 两测试文件。净树正确，但 D3 提交单独不可独立 revert 出完整 F06（见 §4）。
- `TestStaleOutcomeAPIGuardAndSnapshot` 直调 handler，未经 mux，不证明 guard 挂载（注释亦自认）；`TestStaleOutcomeNoTokenInResponse` 用空调度器，唯一事件未注入，未以带 Token 的 `StaleOutcomeEvent` 验证响应不含 token 值——仅 DTO 形状断言。两测试对 guard/Token 的判别力弱于测试名承诺；静态证据（api.go:279 注册行 + DTO 字段集）成立。
- `staleOutcomeLabel` 在 scheduler 与 api 两包各一份重复实现（`scheduler.go:1425`、`crossregistry.go:155`），逻辑当前一致，属维护重复（非缺陷）。

## 4. F07（gateway 双写两处 / mode 枚举 / kind 归一）

成立项：

- 仅两处生产双写：`gateway.go:1159-1160`（`targets` → `SourceCandidates` + `SourceCandidatesByMode(..., "normal", ...)`）、`gateway.go:1216-1217`（`parallelTargetsN` → 旧指标 + `..., "parallel", ...`）。全仓 grep `SourceCandidatesByMode` 生产调用仅此两处（计划称行号 1159/1215，现行 1216 为 +1 偏移）。
- mode 封闭集：`metrics.go:808` `candModeEnums = {normal, parallel, other}`，未知/空折叠 `other`（`metrics.go:810-815`）；Hint.Mode 值不进入该标签（T39-24 以 `stream`/空串断言折叠，通过）。
- kind 归一不含冒号：`NormalizeSourceKind`（`metrics.go:406-415`）对 `registry:<host>` 前缀剥离为 `registry`，已知协议族 {docker, ghcr, github, git, raw, registry} 原样，其余（含任意含冒号输入）→ `other`。输出标签值不可能含 `:`。
- 旧指标兼容：`SourceCandidates` 本体未改（`metrics.go:849-857`），T39-27 通过。

## 5. 白名单与提交序列 + 实跑记录

文件集核对（`git show --name-only` 逐提交与计划 §4 比对）：

| 提交 | 内容归属 | 文件集 vs 白名单 |
|---|---|---|
| `ebc8725` D1 | F04 | 恰 D1 五文件（replica/crossrun/metrics + 两测试）✓ |
| `9f14ff3` D2 | F05 + F06 计数 + F07 双写 | 恰 D2 十一文件 ✓（文件在单内，但含跨批内容，见 P2-2） |
| `0c50c64` | F07 测试 | D4 测试文件单独成提交 ✓ |
| `e12cdb5` D3 | F06 api + scheduler/api 两测试 | D3 四文件子集（scheduler/metrics 改动已在 D2 落地）✓ 文件集，属性未自包含 |
| `2b1626f` D5 | 文档 | 恰 `docs/3.5.39-metrics-compat.md` ✓ |
| `d8943be` D6 | benchmark | 恰 `internal/metrics/oldapi_bench_test.go` ✓ |
| `09f3b35` D7 | 版本 | 恰四文件（version/release_target/main_r4/gen_candidate_identity）✓ |

判定：文件集层面无越界（§4 白名单 union 全覆盖，无第五类文件）；`gateway.go` 的 F07 双写属 D4 同文件、在 D2 提交内，可接受——同一文件已由 D2 授权修改，D4 授权同文件同函数域，不构成越界。但计划 §9「每个提交独立可 revert（D1–D8）」的字面主张不成立：单独 revert `e12cdb5` 会留下无 API 出口的 `StaleOutcomeInc` 计数，单独 revert `9f14ff3` 会同时撤掉 F05/F06计数/F07 三项。建议以 errata 将「独立可 revert」收窄为「按文件集可按批回退」或后续重排提交（P2-2）。

实跑（按包分开，`PATH=/opt/data/tools/go/bin:$PATH TMPDIR=/tmp`，go1.27.3，`-count=1 -v`）：

| 命令 | 结果 |
|---|---|
| `go test ./internal/gateway -run '^(TestCrossRun\|TestSourceStage\|TestSourceLegacy)' -count=1 -v` | PASS（17 跑：CrossRun 9 含既有 Ring/Sanitize/NilSafe 3 个、SourceStage 7、Legacy 1；RC=0） |
| `go test ./internal/metrics -run '^TestCandidateCount' -count=1 -v` | PASS（6/6；RC=0） |
| `go test ./internal/scheduler -run '^TestStaleOutcome' -count=1 -v` | PASS（5/5；RC=0） |
| `go test ./internal/api -run '^(TestStaleOutcome\|TestCrossRunOutcome)' -count=1 -v` | PASS（3/3；RC=0） |

注：派发给出的四包合写命令语法不成立（多 `-run` 冲突），已按「按包分开跑」口径执行等价命令，未跑全量。

## 6. 处置建议（按优先级）

1. **P1-1**：`gateway.go:1518` hint 补 `Stage: "fetch"`；`parallel.go:1080/1085` 两 hint 补 `Stage: "fetch"`。均为 D2 文件。
2. **P1-2**：补具名判别力测试——(a) F04 race 与 fallback 两条提交失败路径各一例（使构建在提交点失败而非解析点）；(b) fakeip `:39` 与 `:44` 穿透子测（叶子传 fetch、出口记 other）；(c) 单源 hash 叶子断言 `error_code="hash"`；(d) stale 候选 stage 透传断言；(e) T39-09/T39-10 改驱动真实 `probeTarget` 或如实降格为派生规则测试。
3. **P2**：签名 errata（P2-1）；提交可回退表述 errata 或重排（P2-2）；F06 API 测试走 mux 验 guard 并注入带 Token 事件（P2-5）。

P0=0：无下载/选源/调度/缓存行为改变，无凭据/Token 输出面；F04 提交失败改 fail 与 F05/F06/F07 新旧双写主体代码静态成立。
