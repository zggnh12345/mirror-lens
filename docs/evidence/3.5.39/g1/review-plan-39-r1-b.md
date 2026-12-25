VERDICT=CHANGES_REQUIRED P0=1 P1=2 P2=4
# 3.5.39 G1 计划复核 B（调用点/冻结件挑刺）r1

- 仓库：`/opt/data/repos/mirror-lens`，分支 `release/3.5.39`
- 复核 HEAD：`b4563c3`（docs-only 冻结件提交）；代码基线 `42fc904`（v3.5.38），`git diff --stat 42fc904..HEAD -- internal cmd main.go go.mod` 为空，代码锚点以 `42fc904` 树为准与 HEAD 一致
- 对象：`docs/3.5.39-plan.md`、任务书 R0.11、`docs/evidence/3.5.39/g1/{PLAN-FREEZE-3.5.39.txt,count20.cmd.txt,named-38.tsv,named-39.tsv}`、G0 `callgraph-39.md`
- 范围：F05 stage 逐调用点、`error_code` 可判定性；F06 DTO/guard/递增点；F07 调用点与 mode 枚举；冻结件计数实跑；`EXPECT_RUNS=55` 口径。本报告只新增本文件，未改其它文件、未提交。

## P0

### [P0-1] count20 的 NAMED_RE 只有 51 个成员，与冻结件自称的 EXPECT_RUNS=55 矛盾，G4-06 按任务书机械判据必 FAIL

- 实跑：`source docs/evidence/3.5.39/g1/count20.cmd.txt; echo $T` → `T=7300`；`printf '%s' "$NAMED_RE" | tr -cd '|' | wc -c` → `50`，即 51 个成员；Python 解析成员 51、唯一 51，与 `named-38.tsv`(24) ∪ `named-39.tsv`(27) 恰好相等，无多无少。
- 但冻结件 `docs/evidence/3.5.39/g1/PLAN-FREEZE-3.5.39.txt:8` 写 `n38=24 n39=27 total=51 EXPECT_RUNS=55`，`:9` 写 `count20.cmd.txt: NAMED_RE + T=7300`。任务书 G4-06 判据（`docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.11.md:755`）要求 `NAMED_RE` 55 个成员、单轮顶层 RUN 计数 == `EXPECT_RUNS`（55）；§6.5 生成命令（`:712-719`）规定 RE = 全部 51 具名 + 4 既有（`TestPrivateAuthWrongPasswordNegativeCache`、`TestCrossRunClosedLabels`、`TestStaleEventLedgerBounded`、`TestSourceCandidatesHistogram`），断言 54 个 `|`。该 4 个既有测试在当前代码真实存在：`internal/gateway/privateauth_test.go:355`、`internal/metrics/crossrun_test.go:9`、`internal/scheduler/g3_fix_test.go:243`、`internal/metrics/p0_test.go:40`，且 3.5.38 冻结件 `docs/evidence/3.5.38/g1/count20.cmd.txt:1` 的 RE 正是 55 成员/54 `|`，与本版 `count20.cmd.txt` 不一致。
- 后果：G4 按参数表取 `EXPECT_RUNS=55`（任务书 `:730`）而 `source` 本版 count20 后 RE 只有 51 成员，单轮 RUN 必为 51 ≠ 55，G4-06 机械 FAIL；若 G4 改用 51，又违反任务书冻结的 55 与 EXPECT_RUNS=55。冻结件自相矛盾，不能进入 G2/G4。
- 修法：按任务书 `:712-719` 生成命令重生成 `count20.cmd.txt`（51 具名 + 上述 4 既有，54 个 `|`、55 成员，`sort -u` 后与 `named-*.tsv` 并集之差恰为该 4 个），`wc -l`/成员断言复跑留证，并同步 `PLAN-FREEZE-3.5.39.txt:8-9` 的成员数表述；T=7300 保留与否按 G0 ELAPSED 口径另行核（本报告未复测耗时，不断言 T 对错）。

## P1

### [P1-1] F05 `error_code` 判定表有 4 个值在冻结签名下无法判定（cancel/lease_timeout/body/hash），且 connect 会误标 hash 路径

计划 `docs/3.5.39-plan.md:46` 冻结 `SourceResultStage(kind, stage, res, code, d)`，`:69` 只给 `Hint` 增加 `Stage`；判定表 `docs/3.5.39-plan.md:61-66` 按「网络/连接、ctx 取消、租约超时、正文校验、哈希校验」归类。但 scheduler 侧 `ReportOutcome` 实际输入只有 `(kind, Candidate, Outcome, d, hints[0].{Code,Mode,RetryAfter})`（`internal/scheduler/scheduler.go:1432-1443`），`Hint` 定义在 `internal/scheduler/scheduler.go:1363-1371`，冻结后仍无 err/ctx/错误类别字段。逐值核：

- 可判定：`http_5xx`（`code` 408/429/5xx，`:60`）、成功/中性落 `other`（`:58-59`）可由 `(res,code)` 推出。
- `cancel` 不可达：取消路径基本不进 `ReportOutcome`——`internal/gateway/fakeip_errors.go:48-53` 对 `IsNeutralEgressError`（含 `context.Canceled/DeadlineExceeded`，`:30-31`）只 `ReleaseProbe` 后 return；`internal/gateway/gateway.go:1514` 以 `ctx.Err()==nil` 守门才 `Report`；`internal/gateway/parallel.go:1345-1348` ctx 已取消直接 return 不上报。且 cancel 与 deadline 在 scheduler 无从区分。
- `lease_timeout` 无通道：`ErrLeaseWaitTimeout`（`internal/scheduler/lease.go:71`）在 `internal/gateway/parallel.go:1598-1601` 只记 `ParFillLeaseTimeout` 后 `continue` 换源、`internal/gateway/stream.go:601` 只赋 `lastErr` 后 `continue`，均不经 `ReportOutcome`，计划也未冻结在哪个叶子把 lease 错误转成 Hint 字段。
- `body`/`hash` 与 `connect` 不可分：`reportSourceError` 在 `internal/gateway/fakeip_errors.go:54` 丢弃 err 直接 `reportSource(kind,t,false,d,hints...)`，各叶子多数传空 hints（如 `internal/gateway/gateway.go:1383`、`internal/gateway/stream.go:682`、`internal/gateway/parallel.go:1350`），到 scheduler 只剩 `code=0, Outcome=fail`；而整份哈希校验失败路径 `internal/gateway/parallel.go:1030` 亦是 `reportSource(...,false,...)` 无 code。按计划表「`code==0` 且网络/连接错误 → connect」无判据区分这三类，G2 只能把 hash/body 全标 `connect`（指标语义造假）或全标 `other`（枚举值死代码），T39-08/T39-13（任务书 `:533-540`）也测不出该错误。
- 修法：二选一并冻结进计划与白名单：(a) 给 `Hint` 增加错误类别字段（如 `ErrKind`）并逐叶子登记赋值点（`reportSourceError` 由 err 经 `errors.Is` 派生 cancel/lease，hash/body 叶子显式设置，转发链 `reportSource:1539`/`fakeip:39,54` 不得丢弃），或 (b) 明确冻结「不可判定者落 `other`/`connect`」的实际映射与各枚举值的可达条件，并同步 T39-08/T39-13 断言。现状表不能原样冻结。

### [P1-2] F05 `fakeip_errors.go:44` 的 other 未冻结覆盖机制，叶子设的 fetch Stage 会穿透到 other 叶子

- 计划 `docs/3.5.39-plan.md:51` 冻结 `fakeip_errors.go:44` 为 `other`，但 `:53` 又冻结消费侧「取 `hint.Stage`（未设置→other）」，全文无「44 强制改写 Stage」条款（计划内 `fakeip` 仅 `:11,:51` 与白名单 `:99`）。
- 代码事实：`internal/gateway/fakeip_errors.go:44` 直接 `ReportOutcome(..., hints...)`，hints 来自 `reportSourceError` 的调用叶子；这些叶子在计划中归 `fetch`（如 `gateway.go:1383`、`stream.go:682`）。G2 若按计划在叶子设置 `Hint{Stage:"fetch"}`，44 出口原样透传，scheduler 将记 `fetch` 而非计划冻结的 `other`，OutcomeLocalEgress 样本与正文混算。3.5.38 冻结记录的 errata 已指出「:44 MUST force Stage=other, overriding any caller-supplied Hint.Stage」（`docs/evidence/3.5.38/g1/PLAN-FREEZE-G1.txt` errata 段），但 3.5.39 计划与冻结件均未收录该强制点。
- 另：`fakeip_errors.go:39` 的 `connect_control` 分支转发 `reportSource(false)`，其 stage 究竟随叶子 `fetch` 还是应归 `other`，计划未登记（G0 §2.4 亦只登记 `:44`）。
- 修法：在计划 §3.2 写死 44 处强制 `Stage="other"`（覆盖传入 Hint.Stage，建议在 44 调用前复制 hints 并改写或在 `ReportOutcome` 对 `OutcomeLocalEgress` 强制 other，二择一冻结其一），并登记 `:39` 的 stage 口径；T39-11/T39-13 stale/stage 子用例需含「LocalEgress 叶子传 fetch、出口断言 other」判别断言，现计划 `:53` 只写「并入 T39-11/T39-13 stale 子用例」未点明该穿透用例。

## 已核对通过（无 finding）

- **F05 stage 逐调用点表与代码对得上**（叶子行号逐个回源，`42fc904` 树）：probe 叶子 `parallel.go:1350/1370/1389`、`handover.go:294`、`registry.go:411/417/427/438/441` 与 fetch 叶子 `gateway.go:1383/1419/1443/1457/1516/1870/1935`、`registryrace.go:376/488`、`parallel.go:1030/1079/1084`、`midparallel.go:385/388`、`stream.go:682/694/708/954/1909/2033`，行内容与计划 `docs/3.5.39-plan.md:50-52` 逐行一致；生产 `metrics.SourceResult` 仅 `scheduler.go:1424`（stale，`reportStaleMetrics:1416-1425`）与 `:1575`（正常路径）两处，与计划 `:11` 一致；`reportSource` 统一出口 `parallel.go:1539`、`Report` 包装 `scheduler.go:1396` 的转发关系与 G0 §2.3 一致。分类集合无叶子遗漏（直接 `ReportOutcome` 生产叶子仅 `fakeip:44`、`gateway:1443/1457/1935`、`registryrace:488` 加转发器 `parallel:1539`，均已登记）。
- **F06 DTO 字段齐备、guard 路由可达、递增点无遗漏**：`StaleOutcomeEvent` 字段（`internal/scheduler/scheduler.go:129-139`：SourceID/Kind/Epoch/Gen/Outcome/Code/Rev/Token/At）覆盖计划 DTO `{source_id,kind,outcome,code,at,epoch,gen,rev}`（计划 `:75`），排除 `Token:137` 可实现；`StaleOutcomeEvents()`（`:142-151`）已加锁 copy 快照、无参签名可直接供 API；`guard` 为 `internal/api/api.go:194` 的 mux 内闭包，`/api/cross-runs` 在 `:278` 以 `guard(s.crossRuns)` 注册，新路由同位以 `guard(...)` 注册只读处理函数即可，`Server.sch` 在 `api.go:55` 已存在；`noteStaleOutcome`（`:1401-1414`）是唯一记录点，两个 stale 分支（旧代次 `:1502`、token/归属失效 `:1509`）都经它进入，在此递增 `stale_outcomes_total` 不遗漏分支（直调点仅测试 `g3_fix_test.go:246`）。
- **F07 仅两处调用、mode 与 Hint.Mode 不混用（结论成立）**：生产 `metrics.SourceCandidates` 全仓仅 `gateway.go:1159`（`targets()` 内）与 `:1215`（`parallelTargetsN()` 内）两处（`store.SourceCandidates` 是同名不同函数，不写指标）；计划 `:92-94` 冻结调用点标签 `{normal,parallel,other}` 并明示非 `Hint.Mode`，新函数名 `SourceCandidatesByMode` 与旧签名分离，枚举与 14 值（实际 10 值，见 P2-2）无混用通道。
- **冻结件计数 24/27 与任务书 §5 一致**：实跑 `wc -l named-38.tsv named-39.tsv` → 24/27；用任务书 §5.7/§6.5 的 awk 抽取命令对任务书原文复跑得 24/27，与两份 tsv 逐行一致；两表 ID 无交集、无重名；冻结件 `PLAN-FREEZE-3.5.39.txt:4-6` 的 taskbook_sha/plan sha256/baseline_commit 与实测 `sha256sum` 一致（任务书 `9717c95a…`、计划 `12e0b117…`、`42fc9042…`）。任务书冻结计数在 `:89-90,:567` 为 24/27/51，与冻结件一致——不一致的只有 count20 的 RE 成员数（P0-1）。

## P2

### [P2-1] 计划 `:49`「含 8 处 reportSourceError 正文转发点」计数错：实际调用叶子 7 处

`git grep reportSourceError(` 生产调用叶子为 `gateway.go:1383/1870`、`parallel.go:1350`、`registry.go:411`、`registryrace.go:376`、`stream.go:682/1909` 共 7 处（加定义 `fakeip_errors.go:34`）；3.5.38 冻结 errata 已登记「forward sites count is 7 (not 8)」，计划 `:49` 仍写 8 处，易误导 G2 按 8 处补 Stage 漏改其一。修法：改 `:49` 为 7 处并列明 7 个叶子。

### [P2-2] 计划 `:12` 的 Hint.Mode 全集 14 值与代码不符（混入 CredentialView.Mode 等）

计划称「实测 Hint.Mode 全部写入值」含 `basic`、`bearer_token_basic`、`manual`、`native`，但生产 `Hint{Mode:...}` 写入实测只有 10 值：`single`(gateway:1419/1443/1457)、`hedge`(gateway:1870)、`handover_probe`(handover:295)、`midparallel`(midparallel:386/389)、`parallel`(parallel:1080/1085)、`chunk`(parallel:1370/1389)、`head`(registry:411/418/428/439/442)、`race`(registryrace:376)、`stream`(stream:694/954)、`pass`(stream:1909/2033)，空串归 other（G0 `callgraph-39.md` §2.5 结论同为 10 值+空）。`basic/bearer_token_basic` 是 `CredentialView.Mode`（如 `auth_suppression_test.go:121`）、`manual` 是 SchedOrder.Mode、`native` 是 PathMode，均非 Hint.Mode。结论「不复用 Hint.Mode 作 F07 标签」仍成立，但冻结稿事实清单错误，修法：按 G0 §2.5 改为 10 值并注明其余字面量来源。

### [P2-3] F06 DTO 的 outcome/at 表示、limit 与 sch 为 nil 的返回形态未冻结

计划 `:75` 只列 DTO 字段名：`Outcome` 的 Go 类型是 int 枚举（`scheduler.go:1379-1388` 定为 `OutcomeOK=iota` 起），DTO `outcome` 输出整数、字符串标签（与指标映射表 `:78-83` 的 ok/fail/neutral/other 同串）还是混合，计划未定，两种实现都可能通过现有 T39-16/T39-21（任务书 `:547,:553` 只断言 guard/快照与无 Token）；`at` 的 JSON 形态、`limit` 查询参数（crossRuns 在 `crossregistry.go:124-130` 有 limit 且封顶 128）是否提供、`s.sch==nil` 时返回 `[]`/503 未登记。修法：冻结 DTO 的 outcome 为封闭枚举字符串、at 格式、limit 有无与上限、nil-scheduler 响应，并要求 T39-16 断言 outcome 取值域。

### [P2-4] F07 未写明 kind/mode 白名单归一在指标函数内还是调用点；计划中枢未给 SourceCandidatesByMode 的归一职责

计划 `:92-94` 冻结枚举与「未知→other」，但未指明由 `SourceCandidatesByMode(kind,mode,n)` 内部对入参做封闭枚举折叠，还是仅约定两个调用点传固定字面量。T39-24（任务书 `:560`「未知维度归固定 other」）与 T39-25 基数断言若按完整机门在 metrics 包直调新函数验证，未在函数内归一则测试对象落空；若仅约束调用点，函数仍是任意字符串入口，基数靠纪律。修法：写死「归一在 `SourceCandidatesByMode`/`NormalizeSourceKind` 内、未知入参折叠 other 且不新建标签序列」，并在 T39-24/25 注明直调入口。

## 任务书 §5 计数核对摘要

| 项 | 实跑结果 | 任务书口径 | 结论 |
|---|---|---|---|
| `wc -l named-38.tsv` | 24 | 24（`:567,:577`） | 一致 |
| `wc -l named-39.tsv` | 27 | 27（`:567,:577`） | 一致 |
| 任务书 awk 抽取复跑 | 24 / 27 | §5.7 同命令自产 | 一致 |
| count20 `source` 后 `T` | 7300（`count20.cmd.txt:2`） | G1 冻结整数秒 | 形式备齐，数值未复测 |
| count20 `NAMED_RE` 成员 | 51（50 个 `\|`） | 55 成员/54 `\|`（`:712-719,:755`） | **不一致 → P0-1** |
| `EXPECT_RUNS` | 冻结件称 55；count20 文件本身不含该行 | 参数表 55=27+24+4（`:730`） | 数值有源，但冻结件不含 +4 推导且 RE 缺 +4 |

## EXPECT_RUNS=55 与具名 51 的关系是否说清（专项结论）

- 任务书侧说清：参数表 `:730` 写 `55（27 + 24 保留 + 4 既有）`，生成命令 `:712-719` 点名 4 个既有测试，`EXPECT_RUNS=28`（3.5.38 侧）同理为 24+4。
- 计划/冻结件侧未说清：计划 `docs/3.5.39-plan.md:142,:149` 只说「`EXPECT_RUNS=55` 属 G4 参数表」「count20 只含 NAMED_RE 与 T」，未复述 55=51+4 的构成与 4 个既有测试名；冻结件 `PLAN-FREEZE-3.5.39.txt:8-9` 并列 `total=51 EXPECT_RUNS=55` 却不给推导行，更关键的是其指向的 `count20.cmd.txt` RE 只有 51 成员（P0-1），读者按冻结件执行必然在 G4-06 得到 51≠55。修法见 P0-1，并在冻结件补一行 `EXPECT_RUNS=55 = 具名51 + 既有4（名单）` 使三处（任务书/计划/冻结件）口径可机械互查。

## 汇总

- P0=1：P0-1（count20 RE 51 成员 vs EXPECT_RUNS=55/G4-06 55 成员判据）。
- P1=2：P1-1（error_code 四值不可判定）；P1-2（fakeip:44 other 覆盖机制未冻结）。
- P2=4：P2-1（8 处误计，实 7）；P2-2（Hint.Mode 14 值误列，实 10）；P2-3（F06 DTO 表示未冻结）；P2-4（F07 归一职责未写死）。
- 通过项：F05 叶子 stage 表与代码逐行对齐（probe 9 叶子/其余 fetch，SourceResult 两调用点无误）；F06 字段齐备、guard 注册方式可达、noteStaleOutcome 单点递增覆盖两分支；F07 两调用点穷尽、mode 新枚举与 Hint.Mode 分离；24/27 计数与三 SHA 实测一致。
- 建议：先修 P0-1 重生成 count20 并补 EXPECT 推导行，P1-1/P1-2 在计划 §3.2 补冻结条款（错误类别通道、44 强制 other），P2 四项同批订正后重新绑定计划 SHA 与冻结件，再送双审；本报告不构成 G1 PASS、不授权 G2。
