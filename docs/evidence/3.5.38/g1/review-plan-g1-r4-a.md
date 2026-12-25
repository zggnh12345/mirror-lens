VERDICT=PASS
P0=0  P1=0  P2=5（1 条部分未关闭 + 4 条新发现）
审查对象：`docs/3.5.38-plan.md`、`docs/3.5.39-plan.md`、`docs/evidence/3.5.38/g1/PLAN-FREEZE-R0.11.txt`（HEAD `eba6a25`，工作树干净：`git status --porcelain -- . ':(exclude)docs/evidence'` 空）
对照：任务书 R0.11（sha256 `9717c95a…df2ee`）、`docs/evidence/3.5.39/g0/callgraph-39.md` §2.4
只读审查，未改任何计划/代码/提交；本报告为唯一写入物。

## 一、第三轮 finding 逐条判定

- [P1][已关闭] D2 白名单缺 midparallel.go/registry.go/stream.go/handover.go — `docs/3.5.39-plan.md:99` 现列 `parallel.go`、`registryrace.go`、`fakeip_errors.go`、`gateway.go`、`midparallel.go`、`registry.go`、`stream.go`、`handover.go` + 新增 `source_stage_test.go`；与 §3.2（`:52`）枚举的全部 fetch 调用点逐文件对齐（gateway 7 / registryrace 2 / parallel 3 / midparallel 2 / stream 6），无越界、无遗漏。
- [P1][已关闭] T39-09/T39-10 放 metrics 包会成导入环 — `docs/3.5.39-plan.md:125` 明确 T39-07..T39-14 **全部**落 `internal/gateway/source_stage_test.go`（"不放入 `internal/metrics` 以避免 gateway→metrics→gateway 导入环"），D2 白名单（`:99`）含该测试文件；`PLAN-FREEZE-R0.11.txt:18` errata 已登记同一处置。
- [P1][已关闭] stage 分类与 G0 §2.4 矛盾 — `docs/3.5.39-plan.md:50-52` 现与 `callgraph-39.md` §2.4（`:174-196`）逐行一致：probe = `parallel.go:1350/1370/1389`、`handover.go:294`、`registry.go:411/417/427/438/441`（HEAD，G1 冻结为 probe，见 `PLAN-FREEZE-R0.11.txt:18`）；other = `fakeip_errors.go:44`（OutcomeLocalEgress）；fetch = `registryrace.go:376/488`、`gateway.go:1383/1419/1443/1457/1516/1870/1935`、`parallel.go:1030/1079/1084`、`midparallel.go:385/388`、`stream.go:682/694/708/954/1909/2033`。G0 §2.4 中"归 probe 或 other 需 G1 冻结"的 `registry.go` HEAD 已落定并在冻结记录 errata 登记；`parallel.go:1079/1084` 未被误归为 probe（G0 `:198` 明确其为正文分片）。逐点核对无残留矛盾。（余留计数措辞问题见 N1）
- [P2][未关闭（部分）] top-level-count 日志头缺 RC/env/cwd — 实测 `docs/evidence/3.5.38/g0/top-level-count.txt` 首部已有 `HEAD=40fc4c1…`、`CMD=`、`CWD=`、`ENV=`、`RC=0`（已补齐），但**仍缺起止时间（START/END）**；任务书 §6.5（`taskbook:710`）要求"每条日志头写 `HEAD=`、完整 `argv`、`cwd`、起止时间、退出码、env 白名单"。修法：补 START/END 两行（可另存 `top-level-count.txt` 同目录新文件并登记，不改已封存字节），并在 `docs/3.5.38-plan.md:121` 注明该证据的头字段齐备要求。数值本身已核实：`2543 + 24 = 2567`（`3.5.38-plan.md:121`）算术正确、来源文件存在。
- [P2][已关闭] stale stage 来源双写 — `docs/3.5.39-plan.md:53`（"`scheduler.go:1575` 与 stale 分支 `:1424` 均取 `hint.Stage`"）、`:69`（"`ReportOutcome` 将 stage 传给 `SourceResultStage` 与 `reportStaleMetrics`（内部私有函数加 stage 参数）"）、`:118`（"stale 分支 stage 唯一来源为 `ReportOutcome` 传入的 `hint.Stage`"）三处一致，无双写。
- [P2][已关闭] bench 文件名不符 `*_bench_test.go` — `docs/3.5.38-plan.md:68` = `internal/gateway/stale_bench_test.go`（`BenchmarkReportOutcomeStalePath`）；`docs/3.5.39-plan.md:103` = `internal/metrics/oldapi_bench_test.go`（`BenchmarkSourceResultOldAPI`、`BenchmarkSourceCandidatesOldAPI`）；均符合任务书 §8.1/§8.2 允许写路径 `*_bench_test.go`，且与具名测试文件分离（任务书 §6.7 `:790`）。
- [P2][已关闭] C5/D8 未入回退清单 — `docs/3.5.38-plan.md:105`（C5 revert：仅删 `docs/evidence/3.5.38/**`）、`docs/3.5.39-plan.md:138`（D1–D8，D8 仅删 `docs/evidence/3.5.39/**`）已补；演练序 `C4→C1`（`3.5.38-plan.md:106`）与任务书 G4-12 一致（只演练代码提交）。（措辞与任务书 §8.1 的差异见 N3）
- [P2][已关闭] 408/429 归 `http_5xx` 命名折中未登记 — `docs/3.5.39-plan.md:118`（"408/429 归 `http_5xx` 为冻结枚举内命名折中（errata 已登记）"）与 `PLAN-FREEZE-R0.11.txt:18` 双向登记；判定表 `3.5.39-plan.md:60` 与任务书 §3.4 的 7 值枚举一致，未扩展枚举。

## 二、新发现

- [P2] `docs/3.5.39-plan.md:49` — 计数措辞错误：写"含 8 处 `reportSourceError` 正文转发点"，实测 `grep -rn 'reportSourceError(' internal/gateway/*.go`（非测试）为 **7 处调用点**（`gateway.go:1383`、`gateway.go:1870`、`parallel.go:1350`、`registry.go:411`、`registryrace.go:376`、`stream.go:682`、`stream.go:1909`）+ 定义 `fakeip_errors.go:34`，与 G0 §2.3（`callgraph-39.md:164-170`）一致为 7。枚举清单本身（`:50-52`）正确无缺项，仅数字需改 7（或改写"7 处转发点 + 1 处本地出站点"）。建议以计划 errata 或下一版计划文字修正，不动任务书字节。
- [P2] `docs/3.5.39-plan.md:51` / `:69` — `reportSourceError` 两分支的 stage 覆盖规则未写明：`fakeip_errors.go:44`（`OutcomeLocalEgress`）应强制 `other` 并**覆盖**调用方传入的 `hints`，而 `:39/:54` 转发到 `reportSource` 时沿用调用方 `Hint.Stage`（`callgraph-39.md:130`、`:160`）。若 `:44` 分支沿用上游 fetch 调用点（如 `gateway.go:1383`）传入的 `Hint{Stage:"fetch"}`，本地出站失败会被误标为 `fetch`，与 §3.2 `:51` 的冻结分类冲突。修法：在 §3.2 增一句分支规则（`:44` 构造自有 `Hint{Stage:"other"}`；`:39/:54` 透传调用方 hints），并让 T39-07..T39-13 覆盖该分支。
- [P2] `docs/3.5.38-plan.md:105` — C5 回退措辞与任务书 §8.1（`taskbook:870`）"不参与代码摘要；回滚不动它"口径不一致：计划写成"仅删 `docs/evidence/3.5.38/**` 证据"。建议改为"C5 不参与回滚演练、不动它（docs-only，不移动代码摘要）"，避免 G4-12/G8 执行者据计划去 revert 证据提交（revert 证据提交会移动 docs 树并触发 SHA256SUMS 重封存）。
- [P2][NOT_VERIFIED] `docs/3.5.38-plan.md:66` — C1 白名单只含既有文件 `internal/metrics/auth.go`（新增计数器 `mirrorlens_auth_fail_suppressed_total{reason}` 落此文件，见 `:52`），未核实该文件是否足以完成指标注册与导出（若 `internal/metrics/metrics.go` 的导出/键枚举需同步改动，则 C1 实施会超白名单）。修法：实施前在 G1 追加一句"若导出需改 `metrics.go`，C1 白名单同步列入并在计划 errata 登记"。

## 三、已核实

- 冻结记录 `PLAN-FREEZE-R0.11.txt:1-18` 与任务书 sha256（`9717c95a8c60489180037f3f713b4166a97a8621335ccd67be7e6937265df2ee`）、基线 `v3.5.37`=`55aa964…` 与两版计划头部（`3.5.38-plan.md:3-5`、`3.5.39-plan.md:3-5`）一致；`errata:16` 已写明"计划 §4 白名单即 G4-11 依据"，`errata:15` 已指派 G4-04 顶层期望值由计划登记（`3.5.38-plan.md:121` 已填 2567）。
- 3.5.38 参数：`count20.cmd.txt` 实读 `NAMED_RE` 成员 **55 个**（逐个点数：17+6+7+2+5+1+1+1+7+1+7 = 55），`T=7300 = ceil5(20×335+600)`；`EXPECT_RUNS=28 = 24+4`（`3.5.38-plan.md:120`）；与任务书 §6.5 参数表（`taskbook:730`）一致。
- 3.5.39 计划 §3.2 的 `error_code` 判定表（`:56-66`）、§3.3 的 `Outcome` 映射（`:78-83`）、§3.4 的 `mode` 标签语义（`:92`，明确是调用点标签、非 `Hint.Mode` 14 值）均与任务书 §3.4/§3.5/§3.6 及 G0 §2.5（`callgraph-39.md:243-245`）一致，未知值统一落 `other`。
- 3.5.39 §4 白名单 D1–D8（`:98-105`）与任务书 §8.2 提交表（`taskbook:880-887`）逐条对齐：D1–D4 功能、D5 文档、D6 benchmark、D7 版本、D8 证据；D3 含 `internal/api/api.go`（`guard()` 在 `api.go:194-220`）、`internal/api/crossregistry.go`。
- 3.5.38 §3.2 每日块行号 `runner.go:756-762`（`3.5.38-plan.md:61`、`:113`）与实测偏差已在计划登记，按实测执行，未回改任务书。

## 四、NOT_VERIFIED

- `internal/metrics/auth.go` 是否可独立承载新计数器导出（见 N4）——未读该文件，工具预算内未核实。
- 两版计划未核验 `internal/api/web/index.html` 对 `noop` 是否需要文案映射（计划 `3.5.39-plan.md:40` 断言 `esc(r.outcome)` 原样显示、无需改前端；该断言来源为 G0 §1.4 `callgraph-39.md:75`，本轮未复读前端源码）。
- 生产 401 观测、realm/allowlist 配置（`3.5.38-plan.md:110`）仍为 NOT_VERIFIED，与本轮范围一致。
