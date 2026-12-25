VERDICT=PASS
P0=0  P1=0  P2=4

Reviewer B（G1 计划第四轮，未参与起草）；对象：docs/3.5.38-plan.md、docs/3.5.39-plan.md、docs/evidence/3.5.38/g1/PLAN-FREEZE-R0.11.txt（HEAD eba6a25，分支 release/3.5.38）；对照任务书 docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.11.md（sha256 9717c95a…df2ee）、g0/callgraph-39.md §2.4 与技能 wish-driven-delivery 及 references/taskbook-freeze-checklist.md、references/evidence-layout.md。只读：未改代码/计划/commit，仅新增本报告。

## 一、第三轮 finding 逐条复核

① [已关闭] docs/3.5.39-plan.md:99（对照 :50、:52）— D2 白名单已补齐 4 个强制要改的 gateway 文件 — 证据：L99 D2 现列 `internal/gateway/parallel.go`、`registryrace.go`、`fakeip_errors.go`、`gateway.go`、`midparallel.go`、`registry.go`、`stream.go`、`handover.go` 及 `metrics.go`/`scheduler.go`/新增 `source_stage_test.go`，与 L50/L52 要求显式设置 stage 的调用点文件一一对应；errata（PLAN-FREEZE-R0.11.txt:16）「计划 §4 白名单即 G4-11 依据」，G4-11（任务书:760）为「计划白名单 ∪ §8 允许路径」，union 覆盖这 4 个文件。原 P1 关闭。

② [已关闭] docs/3.5.39-plan.md:125；PLAN-FREEZE-R0.11.txt:18 — T39-09/T39-10 导入环已消除 — 证据：L125 明确 T39-07..T39-14 全部落 `internal/gateway/source_stage_test.go`，并写明「不放入 internal/metrics 以避免 gateway→metrics→gateway 导入环」；任务书 §5.3-§5.6（:533-540）未限定测试包，T39-09/10 断言对象（parallel.go:1539 / probeTarget 路径）均在 gateway 包内可达；errata L18 同步登记落点。原 P1 关闭。

③ [已关闭] docs/3.5.39-plan.md:50-52、:11 — stage 分类已与 G0 §2.4 一致 — 证据：逐行比对 callgraph-39.md §2.4（:189-196）：probe=`parallel.go:1350/1370/1389`、`handover.go:294`、`registry.go:411/417/427/438/441`（G0 明写 HEAD「归 probe 或 other 需 G1 冻结」，L50 显式冻结为 probe，在 G0 候选中）；other=`fakeip_errors.go:44`；fetch 清单（gateway.go:1383/1419/1443/1457/1516/1870/1935、registryrace.go:376/488、parallel.go:1030/1079/1084、midparallel.go:385/388、stream.go:682/694/708/954/1909/2033）与 G0 表中全部 fetch 行逐项一致，原漏列的 reportSourceError 调用点（gateway.go:1383/:1870、stream.go:682/:1909、registryrace.go:376、parallel.go:1030）均已入 fetch；L11 摘要与 L50-52 同步。原 P1 关闭。

④ [已关闭，附 P2-4] docs/evidence/3.5.38/g0/top-level-count.txt:1-5；docs/3.5.38-plan.md:121 — 日志头已补 CWD/ENV/COUNT — 证据：实读文件头 `HEAD=40fc4c1…`、`CMD=go test -list '^Test' ./... | grep '^Test' | sort -u | wc -l`、`CWD=/opt/data/repos/mirror-lens`、`ENV=PATH=/opt/data/tools/go/bin TMPDIR=/tmp GOTOOLCHAIN=local GOFLAGS=-buildvcs=false`、`COUNT=2543`（2543+24=2567 算术一致，L121 引归档路径）；残余（HEAD 为 docs 提交而非基线、`-list` 与 G4-04 `-json Action=pass` 口径差异、RC/时间未在已读前 5 行确认）见 P2-4。

⑤ [已关闭，附 P2-3] docs/3.5.39-plan.md:69、:118、:53 — stale 分支 stage 已统一为单一来源 — 证据：L69「ReportOutcome 将 stage 传给 SourceResultStage 与 reportStaleMetrics（内部私有函数加 stage 参数）」、L118「stale 分支 stage 唯一来源为 ReportOutcome 传入的 hint.Stage（未设置 → other）」，两处口径一致，无双写歧义；L53 已声明断言作子用例并入、不新增具名测试（落点问题见 P2-3）。

⑥ [已关闭] docs/3.5.38-plan.md:68；docs/3.5.39-plan.md:103 — benchmark 文件名已匹配任务书 `*_bench_test.go` — 证据：C3 改为 `internal/gateway/stale_bench_test.go`（任务书 §8.1），D6 改为 `internal/metrics/oldapi_bench_test.go`（§8.2），glob 匹配；两文件均已入各自 §4 白名单。

⑦ [已关闭] docs/3.5.38-plan.md:105；docs/3.5.39-plan.md:138 — C5/D8 已进入回退清单 — 证据：L105「C5 revert：仅删 docs/evidence/3.5.38/** 证据，不影响代码与摘要」；L138「D8 仅删 docs/evidence/3.5.39/**」；与 §4 C5/D8 白名单一致。

⑧ [已关闭] docs/evidence/3.5.38/g1/PLAN-FREEZE-R0.11.txt:18；docs/3.5.39-plan.md:118 — 408/429→http_5xx 折中已登记 errata — 证据：冻结记录 L18「408/429 -> http_5xx is a naming compromise inside the frozen 7-value enum」；计划 §6 L118「408/429 归 http_5xx 为冻结枚举内命名折中（errata 已登记）」，与 §3.2 L54-66 的 7 值枚举（任务书 §3.4）一致，未扩枚举。

## 二、新发现（均为 P2，不阻断冻结）

P2-1 [P2] docs/3.5.39-plan.md:146-151 — 3.5.39 §11 未登记 G4-04 顶层 pass 期望值 — 证据：冻结记录 L15 errata 指派「G4-04 top-level pass count expected value: G1 plan must record it」；3.5.38-plan.md:121 已记 2543+24=2567，3.5.39 §11 仅记 `EXPECT_RUNS=55`，按 2567+27 应为 2594。修法：在 3.5.39 §11（或 G4 参数表）写死 2594 并注明口径；3.5.39 G1 记录本就在 3.5.38 G8 后另立（L142/L148），可在该时点补记，不阻断本次 3.5.38 冻结。

P2-2 [P2] docs/3.5.39-plan.md:49 — 「8 处 reportSourceError 正文转发点」计数与 G0 §2.3 不符 — 证据：callgraph-39.md §2.3（:164-170）列出 reportSourceError 调用点 7 处（gateway.go:1383/:1870、parallel.go:1350、registry.go:411、registryrace.go:376、stream.go:682/:1909）；L52 fetch 清单已全部覆盖这些行，仅叙述计数写成 8。修法：改为 7 处或补第 8 处行号。

P2-3 [P2] docs/3.5.39-plan.md:53 — stale stage 子用例仍挂 T39-11/T39-13（非 stale 语义测试）且未写 `t.Run` 子用例名 — 证据：任务书 §5.4（:538/:540）T39-11 断言 401/403/404/410 仍 neutral、T39-13 断言 code=0 网络错误不伪装 HTTP，均非 stale 分支（scheduler.go:1424/:1503/:1510）；L53 只写「stale 子用例」。修法：改挂 T39-15/T39-18 或写明 `t.Run("stale_stage")`；不改变冻结分母。

P2-4 [P2] docs/evidence/3.5.38/g0/top-level-count.txt:1-5；docs/3.5.38-plan.md:121 — 归档头 HEAD 为 docs 提交 40fc4c1（非基线 55aa964），计划未注明源码树等同基线与 `-list`/`-json Action=pass` 分母口径差异；RC/起止时间未在已读前 5 行确认（NOT_VERIFIED） — 修法：在计划 L121 旁注口径与 HEAD 说明；归档字节不改。

## 三、结论

第三轮 P1 三项（①D2 白名单、②T39-09/T39-10 导入环、③stage 分类）与 P2 五项（④⑤⑥⑦⑧）全部已关闭；未发现新的 P0/P1。P2 四项按技能 §9 记入冻结记录 errata，不为此再起版本。

## 已核实

- 任务书 sha256=9717c95a…df2ee 与两份计划头部 L4、冻结记录 L4 一致；HEAD=eba6a25，工作树仅余未跟踪的 review-taskbook-r0.11-{a,b}.md 与 g4/ 目录，计划/任务书无脏改。
- eba6a25 改动仅 3.5.38-plan.md（3 行）、3.5.39-plan.md（19 行）、top-level-count.txt、PLAN-FREEZE-R0.11.txt（+1 行 errata）、两份 r3 报告。
- 3.5.39-plan.md:50-52 与 callgraph-39.md §2.4 全部调用点逐项对齐（probe 9 处、other 1 处、fetch 20 处）。
- 3.5.38-plan.md:118 count20 `NAMED_RE` 55 成员、`T=7300`=ceil5(20×335+600) 算术一致；`top-level-count.txt` COUNT=2543、`top-level-tests.txt` 88112 字节归档在盘。
- 3.5.38-plan.md §4/§9 与任务书 §8.1 C1–C5、3.5.39-plan.md §4/§9 与 §8.2 D1–D8 逐行一致（D2 四文件已补齐、C3/D6 文件名匹配、C5/D8 回退已列）。

## NOT_VERIFIED

- 未运行 Go 门禁/测试，未复跑 `go test -list '^Test' ./...` 核 2543 数值本身。
- top-level-count.txt 第 6 行起（RC/起止时间）未读取，文件 297 字节，仅确认前 5 行。
- 未逐行比对任务书 §5.1/§5.2 的 T38-* 断言列与 §4.5 白名单原文（仅核 §5.3–§5.6 与 §8）。
- 未读本轮 reviewer A 报告（按规则不读对方报告）。
