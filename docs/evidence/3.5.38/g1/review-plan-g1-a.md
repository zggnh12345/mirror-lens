VERDICT=CHANGES_REQUIRED
P0=0 P1=7 P2=12
reviewer: 独立审查人 A（G1 计划审查，未参与起草）
scope: docs/3.5.38-plan.md、docs/3.5.39-plan.md（commit 4315497）、g1/PLAN-FREEZE-R0.11.txt、g1/count20.cmd.txt
baseline: docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.11.md（sha256 9717c95a8c60489180037f3f713b4166a97a8621335ccd67be7e6937265df2ee，实测一致）
method: 只读；file:line 逐条回源到 v3.5.37 工作树（55aa964）

## P1

- [P1] 3.5.38-plan.md §4/§9/§11、3.5.39-plan.md §4 — **两版计划都漏掉 benchmark 提交，且提交编号与任务书 §8.1/§8.2 错位**。任务书 §8.1 定义 C3=新增 benchmark（`BenchmarkReportOutcomeStalePath`，仅 `_test.go`，放版本 bump 之前，进回滚清单）、C4=版本常量、C5=docs-only；§8.2 定义 D6=benchmark、D7=版本、D8=evidence。计划 3.5.38 只有 C1 F02 / C2 F03 / C3 版本常量 / C4 evidence；计划 3.5.39 只有 D1–D4 功能 / D5 文档 / D6 版本 / D7 evidence。证据：`grep -rn '^func Benchmark' --include='*_test.go' . | wc -l` = 22（基线存量），全仓无 `BenchmarkReportOutcomeStalePath`；`grep -n benchmark docs/3.5.38-plan.md docs/3.5.39-plan.md` 0 命中。缺该提交则 §0.5（23 / 25 个 benchmark）、§6.7 第 2 项、§4.1/§4.4「G6 前置」与 §8.1/§8.2 回滚列无落点。修法：补 3.5.38 的 benchmark 提交（`*_bench_test.go`）与 3.5.39 的两个 benchmark 提交，按任务书编号重排 C1–C5 / D1–D8，并把 benchmark 文件写入白名单与回退节。

- [P1] 3.5.38-plan.md §11 — **未兑现冻结记录 errata 指派给 G1 计划的数值义务，也未记 `EXPECT_RUNS=28`**。`g1/PLAN-FREEZE-R0.11.txt:15` 写明「G4-04 top-level pass count expected value: G1 plan must record it (equals total top-level tests in passed packages)」，任务书 §6.5 参数表 3.5.38 `EXPECT_RUNS=28`（24 具名 + 4 既有）。计划 §11 只列了 `NAMED_RE`（55 成员）、`T=7300`、两个 tsv 与双审报告，全文无 `EXPECT_RUNS`、无顶层通过数期望值。G4-04 与 G4-06 因此无可机械判定的期望值。修法：§11 增 `EXPECT_RUNS=28` 与 G4-04 顶层 pass 期望值（写出口径与复算命令）。

- [P1] 3.5.38-plan.md §3.1 — **缺任务书 §3.1 强制要求的「状态转换表」**（任务书 L318：「G1 必须给出状态转换表、缓存键、失效规则、并发规则、TTL、容量上限和异常处置」）。计划给了键格式、TTL/上限（30s→5m、cap=256）、singleflight、失效与异常条目，但没有状态/转换表：首次 401+Challenge → 协商 → 成功 `clear`、`policy.Allows` 拒绝 → `fail(key, realm)`、抑制命中 → 合成 401、TTL/淘汰 → 重新认证，以及每条转换的写入点/清除点（file:line）都未成表。修法：补状态转换表（状态 | 触发 | 动作 | 写入/清除点 file:line）。

- [P1] 3.5.38-plan.md §3.1 L31 — **抑制检查点与覆盖路径未写明，按字面只在匿名分支检查会漏掉有凭据的 realm 拒绝**。计划只写「在 `registryAuthTransport.RoundTrip` 发出匿名上游请求前检查 `blocked(key)`」，但有凭据路径同样经过 `RoundTrip`，且 `policy.Allows(ru)` 拒绝发生在 hasCred 分支之前（实测 `internal/gateway/registryprivate.go:274-277`，`:296` 才是匿名分支）。若检查点落在 `:296` 之内，`hasCred=true` 的 realm-denied 不会被抑制（该路径在基线也从不经过 `negCache`，见 g0/findings.md:14-15）。修法：明确「在 `RoundTrip` 入口、任何 `t.base.RoundTrip` 之前对匿名与有凭据两路都检查」，并写出插入点行号。

- [P1] 3.5.39-plan.md §3.2/§6 与 §4 D2 — **stage 默认值自相矛盾，且与任务书 §3.4/T39-14 冲突；F05 未覆盖全部 `ReportOutcome` 调用点**。计划 §3.2 写 `scheduler.Hint` 新增 `Stage string`「零值 = `fetch`」，§6 又写「旧调用点未显式传 stage 时按 `fetch`」；任务书 §3.4 规定「未知归 `other`」，T39-14 断言「未知 `stage`/`error_code`/`kind` 归一为 `other`」。同时计划 §1 F05 只登记了 `parallel.go` 的 `probeTarget` 路径，任务书 §1.4 点名的其余调用点在两份计划中零命中（`grep -n 'registryrace\|fakeip' docs/3.5.39-plan.md` 空）：实测 `internal/gateway/registryrace.go:488`（race 预检结果）、`internal/gateway/fakeip_errors.go:44`（LocalEgress）、`internal/gateway/gateway.go:1443/1457/1935`（正文），且这些文件不在 D2 白名单内。按「零值=fetch」落地会把 race 预检失败计进正文失败，违背任务书 §3.4 第 2 条「预检失败不得被误读为正文下载失败」。修法：给出逐调用点分类表（file:line → probe/fetch/other），空值与未知一律归 `other`（或显式写 stage 判据），并把需改的调用点文件纳入 D2 白名单。

- [P1] 3.5.39-plan.md §4 D3 与 §7 — **F06 的测试与白名单/包归属不匹配，3 个具名测试按现设计无法落地**。计划把 T39-15..T39-21 全部放进 `internal/api/stale_outcomes_test.go`，D3 白名单无 `internal/scheduler/*_test.go`。但 T39-15（进 256 条事件账 + `stale_outcomes_total` 枚举）、T39-17（第 257 条覆盖最旧）、T39-18（快照顺序/无重复）测的是 `Scheduler` 环形缓冲（实测 `internal/scheduler/scheduler.go:129-151`、`:1401-1414`，`staleEventMax=256`），写入入口 `noteStaleOutcome` 未导出，`internal/api` 包内测试无法驱动。修法：为 F06 增列 scheduler 包内测试文件并把 T39-15/17/18 归属到该文件（或写明通过哪个导出入口驱动、保留全部断言）。

- [P1] 3.5.39-plan.md §3.1 — **F04 的 `noop` 路径登记不完整，`fallback→fail` 变更的消费者影响未登记**。任务书 §3.3 要求「具体哪些返回路径属于 `noop`，必须逐路径登记，不得将所有提前返回一律改成 noop」；计划只登记 `len(targets) < 2`（`internal/gateway/replica.go:864-866`），未列出 `replicaTargets` 失败分支（`:858-862`）之外的其他退出路径，也未登记把 `:1043-1047`（race 胜者）与 `:1071-1075`（权威兜底）由 `ok`/`fallback` 改为 `fail` 后对消费者（`metrics.go:428` outcomes 集合、`crossrun.go` ring、`/api/cross-runs`、`index.html`）的影响与对应断言。证据：实测 `:1045-1048`、`:1072-1075` 只设 `CachePut=rejected` 不改 `Outcome`。修法：补逐路径表（file:line → ok/fallback/fail/noop + 依据）并写明该语义变更由 T39-05/T39-06 哪些断言覆盖。

## P2

- [P2] 3.5.39-plan.md §7 L78 — 「具名见任务书 §5.4/§5.5」错：27 项分布为 §5.3（F04 6）、§5.4（F05 8）、§5.5（F06 7）、§5.6（F07 6）。修法：改「§5.3–§5.6」。

- [P2] 3.5.39-plan.md §3.3 — `stale_outcomes_total{outcome}` 的 `outcome ∈ {ok,fail,neutral,other}` 未给映射表。实测 `Outcome` 枚举为 `OutcomeOK/OutcomeMiss/OutcomeAuth/OutcomeFail/OutcomeLocalEgress`（`internal/scheduler/scheduler.go:1375-1387`），`Miss`/`Auth`/`LocalEgress` 归哪档未写（`LocalEgress` 归 `neutral` 还是 `other` 未定义）。修法：补 5→4 映射表，或改为无标签计数（任务书 §3.5 允许）。

- [P2] 3.5.39-plan.md §3.2 — 新增 `source_request_stage_duration_seconds{stage,result}` histogram 超出任务书 §3.4 定义的契约（只列 `source_requests_by_stage_total`），未给必要性论证。修法：删除，或在计划与 D5 `docs/3.5.39-metrics-compat.md` 登记为新增指标并说明基数与用途。

- [P2] 3.5.38-plan.md §3.1 L29 — 键的 `scope` 取 `scopeFromPath(req.URL.Path, policy.LogicalHost)`；实测 `internal/gateway/registryauth.go:347-364` 对非 `/manifests/`、`/blobs/` 路径返回 `""`，此时键退化为 `sourceID|host||pg`（同源 host 级），与任务书 §3.1 第 13 条「不得保留任何 Host 维度负缓存」字面冲突；且真实 scope 在 `registryprivate.go:278-281` 优先取 `ch.Scope`，计划键不使用它。修法：空 scope 拒绝入键或加显式 `noscope` 段并登记，键的 scope 计算与 `:278-281` 同序。

- [P2] 3.5.38-plan.md §3.1 L27-29 — 键不含 `realm`（任务书 §3.1 第 3 条候选键含 realm）。计划给了理由（请求前未知 realm），但未写「同 host+scope+pg 不同 realm 共享抑制」的影响评估与 T38-16 的对应断言。修法：补一段影响说明 + 断言映射。

- [P2] 3.5.38-plan.md §3.2 — 未回应 G0 待决项「G1 需冻结 T38-18 的时钟策略」（`docs/evidence/3.5.38/g0/findings.md:53`）。计划把 cutoff 写成 `time.Now().AddDate(0,0,-7)` 字面量，T38-18 边界断言用注入时钟还是相对时间口径未冻结。修法：写明时钟口径与注入方式。

- [P2] 3.5.38-plan.md §3.1 L31 — `metrics.AuthFailSuppressed("realm_denied")` 固定 `realm_denied`，而枚举定义含 `cred_failed|other`；哪条路径记哪个 reason、抑制命中与首次拒绝的 reason 口径未定义。

- [P2] 3.5.39-plan.md §3.4 L50 — F07 `mode ∈ {normal, parallel}` 是调用点派生的新字面量，任务书 §1.6 明确警告 `normal` 是既有 `LeaseKind` 字符串且不得沿用未核实值；计划应写明它与 `Hint.Mode`（single/stream/chunk/parallel/midparallel/head/race/hedge/handover_probe/pass）的关系，避免被读成按 `Hint.Mode` 分档。

- [P2] 3.5.39-plan.md §7 — 未就地回填任务书 §6.2 第 7 项要求的 T39-22/23 枚举字面量与 T39-27 兼容方案（值散落在 §3.4：`{normal,parallel}`、`NormalizeSourceKind`、保留旧指标）；建议 §7 复述一行并标「按 §3.4 冻结」。

- [P2] docs/evidence/3.5.39/g0 — 目录只有 `callgraph-39.md`、`findings.md`、`test-inventory.md`，缺任务书 §6.1「G0 交付」列的 `code-baseline.txt`、`file-blobs.txt`、`toolchain.txt`、5 份门禁日志、`count20-baseline.txt`。3.5.39 基线是 3.5.38 候选、可在 G8 后补，但计划 §10 应显式登记该缺口与补做时点，否则 3.5.39 G1 冻结时「G0 证据引用」不成立。

- [P2] 工作树残留 — `docs/evidence/3.5.38/g4/` 已有未跟踪的提前产物（`missing-38.txt`、`named-38.names.txt`、`named-38.tsv` 等，`git status` 显示 `?? docs/evidence/3.5.38/g4/`）。G4 规则是「已存在的记录拒绝覆盖」，应在 G4 前清理或登记为 PRE_GATE_DIAGNOSTIC。另 `docs/evidence/3.5.38/g1/review-taskbook-r0.11-a.md`/`-b.md` 仍为未跟踪文件（`PLAN-FREEZE-R0.11.txt:10-11` 引用了它们），须随 C5/docs-only 提交入仓。

- [P2] `g1/PLAN-FREEZE-R0.11.txt` errata 段 — 只有 2 条，未登记「任务书 §5.2 写 `runner.go:756-761`、实测每日清理块为 `:756-762`」这项事实勘误（3.5.38-plan.md §1 L18 与 §10 L89 已两处重复登记，处置正确但未落入冻结记录 errata）。

## 已核实

- 任务书 sha256 `9717c95a…`、git blob `b4b0dfc8…`、commit `20912e4…` 与冻结记录一致；基线 `v3.5.37^{commit}` = `55aa964…`。
- 两计划各 11 节（§1–§11），与任务书 §6.2 十一项逐项对应；§6.2 第 11 项 `g1/count20.cmd.txt` 已在 3.5.38 侧产出。
- `g1/count20.cmd.txt`：`NAMED_RE` 55 成员、54 个 `|`、无重名；`T=7300` = `ceil5(20×335+600)`，与 `g0/count20-baseline.txt`（ELAPSED=335 RC=0）及 `g0/VERDICT.txt` 一致。
- `g1/named-38.tsv` 24 行、`g1/named-39.tsv` 27 行，与任务书 §5.1/§5.2 抽取一致；计划 §7 的 24/27 计数与 T38-01..24 / T39-01..27 的具名归属（含 T38-04/05 覆盖 Bearer+directBasic、T38-14/15/16/17 断言点）与任务书一致。
- 计划引用锚点实测命中：`registryprivate.go:206`（`registryAuthTransport.RoundTrip`）、`:274-277`（realm 拒绝）、`:296-320`（匿名 Bearer）、`:324`（`negKey`）、`:752`（`directBasic`）；`runner.go:756-762`（每日清理块，闭括号 762）；`sources.go:1178`（`PruneSourceEvents`，`_, _ = Exec` 吞错）；`parallel.go:1124`（`preflightStatusIsSourceFailure`）；`metrics.go:428`（outcomes 集合）、`:700`（`SourceCandidates`）、`:1124-1127`（`source_requests_total`）；`scheduler.go:129-139`/`:137`（`Token`）、`:142-151`、`:1363-1371`（`Hint`）、`:1401-1414`、`:1424`/`:1575`（`SourceResult` 仅两处调用）；`replica.go:851`/`:864-866`/`:897`/`:1043-1047`/`:1071-1075`；`gateway.go:1159`/`:1215`（`SourceCandidates` 两处调用）、`:1443`/`:1457`/`:1935`；`api.go:55`/`:278`；`crossregistry.go:118`；`p0_test.go:40-57`。
- `PruneSourceEvents` 全仓 0 调用者；`negCache` 无容量上限/过期清理/并发合并且 `clear(key)` 无调用者（`g0/findings.md:18`）；`g0/test-inventory.md:84-91,104` 证实无 negCache 容量/过期/隔离/PolicyGen 与 `PruneSourceEvents` 测试。
- 基线存量 benchmark 22 个；全仓无 `BenchmarkReportOutcomeStalePath`（属待新增）。
- 计划安全/兼容约束与任务书一致：不绕过 `policy.Allows`（§3.1、不变量 4）、不 host-wide（两处键收窄，见 P2 空 scope 例外）、不改 RangeCap（不变量 3）、旧指标不变（3.5.39 §3.2/§5.1）、有限枚举（stage/error_code/kind/mode/outcome）、不新建表（F06 复用 256 环形）、F06 `guard()` + DTO 排除 `Token`、F04 仅 `len(targets)<2` 记 noop 且提交失败置 fail、无新增配置键/无 Schema 变更。
- `g0/VERDICT.txt`：G0 PASS，gofmt/vet/build/test-default/race 全 RC=0，证据文件齐备（3.5.38 侧）。

## NOT_VERIFIED

- G4-04 顶层 pass 期望值、3.5.38 `EXPECT_RUNS` 期望值（计划未给，无法核）。
- 3.5.39 的 g0 基线门禁/工具链/文件 blob 证据（文件不存在，计划 §10 未登记补做时点）。
- 新增测试在计划指定包/文件内的可编译与可运行性（仅静态判断，未编译）。
- 3.5.39 G1 冻结产物（`PLAN-FREEZE-3.5.39.txt`、3.5.39 的 `count20.cmd.txt`/`EXPECT_RUNS=55`）按任务书 §0.4 延后到 3.5.38 G8 之后，未产。
- 生产 realm/allowlist 配置与线上 401 观测（无生产访问，计划已标 NOT_VERIFIED）。
- F02 改 `RoundTrip` 认证路径对 G6 性能的量化影响（未采样）。
