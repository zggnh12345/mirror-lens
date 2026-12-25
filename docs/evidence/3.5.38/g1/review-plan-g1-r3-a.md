VERDICT=CHANGES_REQUIRED

P0=0  P1=2  P2=6

审查对象：docs/3.5.38-plan.md（121 行）、docs/3.5.39-plan.md（148 行）、docs/evidence/3.5.38/g1/PLAN-FREEZE-R0.11.txt（17 行）
绑定提交：40fc4c1（计划 v3）；任务书 R0.11 sha256 9717c95a…df2ee（与计划 :4、冻结记录 :4 一致，已核对）
依据：任务书 §3.4 / §5、G0 证据、wish-driven-delivery 技能 + references/taskbook-freeze-checklist.md §9

## 一、第二轮 finding 逐条判关闭

① [已关闭] docs/3.5.38-plan.md:51,55 — negKey 与 directBasic 两处键均改为含 `realm`（`:55` `normalizeHostKey(host)|mode|realm|scope|pg<PolicyGen>|cg<CredGen>`、`…|basic|realm|…`），`scopeIdx` 改为「realm 集合，逐 realm 查主键、不互相覆盖」（`:51`）；`§5` 不变量 7（`:80`）与 T38-16 断言（`:91`）同步。原「同 host+scope 多 realm 互相覆盖」的机制已消除。残余键不一致见 N3。

② [已关闭（文本口径）] docs/3.5.39-plan.md:48-50 — 原误归 probe 的 `gateway.go:1443/1457/1935`（及 `:1516`）已移入「正文路径标 fetch」清单（`:49`），probe 仅保留 `parallel.go:1350/1370/1389`、`registryrace.go:488`、`fakeip_errors.go:44`；`scheduler.go:1575` 与 stale `:1424` 统一取 `hint.Stage`，**未显式设置/未知 → `other`**（`:48`、`:50`、`:115`），与「正常路径→fetch」的旧说法不再并存，`§6`（`:115`）与 `§3.2` 一致。文本矛盾关闭；但标注点扩到 4 个未入白名单的文件，见 N1（P1）。

③ [已关闭] docs/3.5.39-plan.md:51-63,115 — `error_code` 冻结为任务书 §3.4:361 的 7 值 `{connect, http_5xx, body, hash, cancel, lease_timeout, other}`；`:55`（`res==ok`→`other`）、`:56`（401/403/404/410→`other`）明确不扩枚举，`§6`（`:115`）复述一致；冻结记录 errata `PLAN-FREEZE-R0.11.txt:17` 同步登记「no enum extension」。超集 `none/auth/http_4xx` 已删除。残余命名问题见 N6。

④ [已关闭] docs/3.5.38-plan.md:120 — 期望值有归档来源：`docs/evidence/3.5.38/g0/top-level-count.txt` 记 `2543`，`top-level-tests.txt` 实测 2543 行（本轮 `wc -l` 复核 = 2543）；`2543 + 24 = 2567` 与计划一致。原「无归档来源」关闭。归属键瑕疵见 N4。

⑤ [部分关闭] docs/3.5.39-plan.md:50 — stage 来源已收为单一说法（`hint.Stage`，`:1424` 与 `:1575` 同源），但「stale 分支 stage 断言并入 T39-11/T39-13」（`:50`）与这两个测试名语义不符（`TestSourceStageNeutral401403404410`、`TestSourceStageNoStatusErrorNotHTTP`，`:122`），落点不可核 → 见 N5（P2，保留）。

⑥ [NOT_VERIFIED] docs/evidence/3.5.38/g1/review-plan-g1-r2-a.md:20-30 — r2-a 报告 P2 段其余条目本轮未逐条回读（工具额度），仅按简报所列 ④⑤ 核销；除下文 N3–N8 外是否还有未关闭 P2 无法判定。

## 二、本轮 P1

N1 [P1] docs/3.5.39-plan.md:49 vs :96 — 结论：stage 标注点与 §4 白名单自相矛盾，G4-11 白名单门必然卡住。证据：`:49` 要求标 `fetch` 的上报点含 `midparallel.go:385/388`、`registry.go:417/427/438/441`、`stream.go:694/708/954/2033`、`handover.go:294-295`，且 `:66` 规定「旧 `SourceResult` 调用点双写（旧指标 + 新指标）」，这四处文件必须改；而 D2 白名单（`:96`）只列 `internal/metrics/metrics.go`、`internal/scheduler/scheduler.go`、`internal/gateway/parallel.go`、`internal/gateway/registryrace.go`、`internal/gateway/fakeip_errors.go`、`internal/gateway/gateway.go`。冻结记录 errata `:16` 明确「计划 §4 白名单即 G4-11 依据」，改白名单外文件即越界、不改则 `:49` 的标注点缺失。修法：D2 白名单补 `internal/gateway/midparallel.go`、`internal/gateway/registry.go`、`internal/gateway/stream.go`、`internal/gateway/handover.go`，并在冻结记录 errata 同步（只改计划字节，不回改任务书）。

N2 [P1] docs/3.5.39-plan.md:122（对照 :96）— 结论：T39-09/T39-10 指定的测试文件无法触达被断言路径，只能退化成占位断言。证据：`:122` 把 T39-07..T39-14 全部落在 `internal/metrics/source_stage_test.go`，其中 T39-09 `TestSourceStageRangePreflightFailNotFetch`、T39-10 `TestSourceStageParallelPreflightFail` 断言的是 gateway 预检上报点（`parallel.go:1350/1370/1389`、`registryrace.go:488`、`fakeip_errors.go:44`，`:49`）；`internal/gateway` 导入 `internal/metrics`（`gateway.go:1159` 调 `metrics.SourceCandidates`，`:14`），故 `package metrics` 的测试不能 import `internal/gateway`（导入环），只能直调 `metrics.SourceResultStage` 自造入参 —— 按技能 §4 属「只断言同义包装、不触达被修路径」的零产出测试。修法：T39-09/T39-10（以及需走真实正文路径的 T39-07/T39-08，若如此实现）改挂 `internal/gateway/` 下测试文件并写入 D2 白名单；保留 `internal/metrics/source_stage_test.go` 只做枚举归一/标签基数类断言。

## 三、本轮 P2

N3 [P2] docs/3.5.38-plan.md:48,51 — 结论：匿名主键与请求前索引键的维度不一致，匿名抑制可能静默失效。证据：`:48` 匿名主键 `sourceID|host|realm|scope|pg<PolicyGen>`（无 `cg`），`:49` 有凭据主键含 `cg<CredGen>`，而 `:51` 的 `scopeIdx` 键一律为 `sourceID|host|scope|pg<PolicyGen>|cg<CredGen>`。匿名路径无 `CredGen` 时按该键查不到自己的索引行（除非约定 cg 写死 0，但计划未写），表现为 realm 拒绝条目写入后永不被命中。修法：写明匿名条目索引键为 `sourceID|host|scope|pg<PolicyGen>`（无 cg），或显式规定匿名路径 cg 取值常量。

N4 [P2] docs/3.5.38-plan.md:120 / docs/evidence/3.5.38/g0/top-level-count.txt:1 — 结论：2567 的来源归档绑定在 `HEAD=a126117`（计划 v2 提交），不是基线 `55aa964`（计划 `:3`、冻结记录 `:7`）。证据：`top-level-count.txt` 头行 `HEAD=a12611709ea3…`。期望值必须归属基线代码摘要；若 a126117 与基线仅差 `docs/`（代码摘要相同）应写明一句，否则 2567 只能记为非基线 HEAD 的实测。修法：在计划 `:120` 或 G0 归档说明注明两提交代码摘要一致（或按基线 worktree 重取计数）。

N5 [P2] docs/3.5.39-plan.md:50,122 — 结论：stale 分支 stage 断言的落点与测试名语义不符，核销时无法点数。证据：`:50` 把 stale 断言并入 T39-11（neutral 401/403/404/410）与 T39-13（无状态码错误）；`:122` 两项测试名与 stale 无关键词，任务书 §5 对应行（533–540 区间）本轮未核到 stale 子用例。修法：改挂 stale 具名测试（T39-15 `TestStaleOutcomeRecorded` 或新增 `TestSourceStageStaleBranch`，新增则需重算 `named-39.tsv` 与 `EXPECT_RUNS=55`），或在任务书修订版 §5 对应行写明 stale 子用例。

N6 [P2] docs/3.5.39-plan.md:57 — 结论：`code==408/429/5xx → http_5xx` 与标签字面语义冲突（429 是限流、408 是超时），枚举内无 `http_4xx`/`rate_limit` 时该折叠是唯一选择，但需声明为命名妥协，否则实现期会各自发明（如把 429 归 `cancel`）。修法：`:57` 加一句「枚举无 4xx 专属值，408/429 折叠进 `http_5xx`，属冻结枚举内妥协；T39-12 分母口径按此」。

N7 [P2] docs/3.5.38-plan.md:1 / docs/3.5.39-plan.md:1 — 结论：两份计划标题仍写「G1 设计冻结稿 v2」，而本轮修订提交为「计划 v3」（40fc4c1），版本自指落后一版（checklist §1）。修法：标题改 v3（或写「v3（取代 v2）」），全文 `grep -n 'v2'` 回查。

N8 [P2] docs/3.5.39-plan.md:146 — 结论：3.5.39 G1 只登记 `NAMED_RE`/`T`/`EXPECT_RUNS=55`，未登记 G4-04 顶层 pass 期望值，会重演本轮 ④。修法：在 `:146` 写明 3.5.39 G1 记录须登记顶层 pass 期望值 `2567 + 27 = 2594`（若 3.5.38 新增具名测试数变化则随之重算）。

## 已核实（本轮实跑）

- `git log --oneline -5`：HEAD=40fc4c1「计划 v3」，其上 a126117 / 4315497 / e7cdeea / 2587700。
- `git show --stat 40fc4c1`：改动仅 docs（两份计划 8/17 行、g0/top-level-{count,tests}.txt、PLAN-FREEZE 1 行、r2 两份报告），无代码改动。
- `wc -l docs/evidence/3.5.38/g0/top-level-tests.txt` = 2543；`top-level-count.txt` 记 2543；`2543+24=2567` 成立。
- 任务书 `:361` error_code 7 值枚举与计划 `:51` 逐值一致；`docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.11.md` sha256 与计划 `:4`、冻结记录 `:4` 一致。
- `docs/evidence/3.5.38/g1/named-39.tsv` 27 行，与计划 `:121-124` 的 T39-01..T39-27 逐条对齐；`EXPECT_RUNS` 28=24+4 与 `:119` 自洽。
- 冻结记录 `:17` errata 已含 F05 error_code 不扩枚举。

## NOT_VERIFIED

- r2-a 报告 P2 段（`review-plan-g1-r2-a.md:20-30`）除 ④⑤ 外的其余条目（工具额度）。
- 代码行号未逐行回读：`gateway.go:1443/1457/1935/1516`、`scheduler.go:1424/1504/1511/1575`、`registryprivate.go:274-277/324/752`、`metrics.go:1159`；这些行号沿用计划与 G0 引用，未在源码上复核。
- `a126117` 与基线 `55aa964` 的代码摘要是否一致（是否仅差 `docs/`）。
- 任务书 §5 T39-11/T39-13 描述是否已含 stale 子用例。
- `EXPECT_RUNS=28` 中「4 既有」的具体测试名来源。
