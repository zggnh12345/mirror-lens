VERDICT=CHANGES_REQUIRED P0=0 P1=5 P2=6

# 3.5.39 G1 计划复核 A（design-review-plan-39-r1-a）

- 对象：`docs/3.5.39-plan.md` sha256 `12e0b117c2c787b94915470bb4154e00f2d72addfcd93c25165ff99bb023a6ed`（151 行，G1 设计冻结稿 v2）
- 权威：`docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.11.md` sha256 `9717c95a…df2ee`（998 行，§3 约束、§5 具名、§8 所有权、§6.5 G4-06）
- 冻结件：`docs/evidence/3.5.39/g1/{PLAN-FREEZE-3.5.39.txt,count20.cmd.txt,named-38.tsv,named-39.tsv}`（机械核验结果见 §3）
- 基线：当前树 `/opt/data/repos/mirror-lens` HEAD `b4563c3`（仅新增 g1 四件，`git diff 42fc904..HEAD -- internal/ cmd/ main.go go.mod scripts/` 为空）；代码基线 `v3.5.38`=42fc9042a108cd9f399fecfdc224c8613a9d4e86（`git rev-parse v3.5.38^{commit}` 实测一致）；逻辑与 G0（55aa964 blob）同树，行号抽查全部回读于当前树。
- G0 证据：`docs/evidence/3.5.39/g0/{callgraph-39.md,test-inventory.md,findings.md}`

## P1（5）— 阻断冻结

### P1-1 count20 NAMED_RE 成员数 51 ≠ 冻结常量 55（G4-06 必 FAIL）
- `docs/evidence/3.5.39/g1/count20.cmd.txt:1` 实测 51 成员、50 个 `|`，与任务书 `docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.11.md:712-719`（生成式：51 具名 + 4 既有，断言 54 个 `|` / 55 成员）及同文件 `:730`（3.5.39 `EXPECT_RUNS=55`）矛盾；`PLAN-FREEZE-3.5.39.txt:8` 自报 `EXPECT_RUNS=55` 与其引用的 count20 不自洽。
- 缺失的 4 个既有成员（任务书 `:715` 与 `docs/evidence/3.5.38/g1/count20.cmd.txt` 均含）：`TestCrossRunClosedLabels`、`TestPrivateAuthWrongPasswordNegativeCache`、`TestSourceCandidatesHistogram`、`TestStaleEventLedgerBounded`。39 版文件 = 38 版文件去掉此 4 项（diff 实测仅此差异）。
- G4-06 机械判据（任务书 `:760` 附近表：`NAMED_RE` 55 成员 + 顶层 RUN == `EXPECT_RUNS`）下，照现文件正式门必红。属 fail-closed（不会假绿），但冻结件本身错误、须重生成并重绑（errata 旧→新值，不得静默改字节后仍称同一冻结）。
- 正：引号、`^(…)$`、可 `source`、`T=7300` 形式均成立（见 §3）；`T=7300 == ceil5(20×335+600)`，335 来自 `docs/evidence/3.5.38/g0/count20-baseline.txt` ELAPSED=335s（但见 P2-5）。

### P1-2 冻结文件名与三 SHA 定义不合任务书
- 任务书多处指定冻结记录路径为 `g1/PLAN-FREEZE-R0.11.txt`：`:3`、`:12`、`:38`（基线三 SHA 定义含任务书 Git Blob）、`:73` 及 `:602`、`:670`、`:727`、`:735`、`:876`（G4 `BASE` 读取约定）。现冻结件名为 `docs/evidence/3.5.39/g1/PLAN-FREEZE-3.5.39.txt`，计划 `docs/3.5.39-plan.md:148` 亦自报此名，但未登记与任务书路径的偏差裁决；先例为 3.5.38 实际并存 `PLAN-FREEZE-G1.txt` + `PLAN-FREEZE-R0.11.txt`（`docs/evidence/3.5.38/g1/` 实测双文件）。
- 三 SHA 回读一致的部分：任务书 sha256、计划 sha256、基线 42fc904 三项与 `sha256sum`/`git rev-parse` 实测一致（§3）。缺失：任务书 Git Blob（实测 `b4b0dfc8321dc30785719569ea9b97d9049454ab`，38 版 `PLAN-FREEZE-R0.11.txt` 有登记）、taskbook_commit、取代关系与复审报告路径（任务书 `:73` 要求）。修正路径：补 `PLAN-FREEZE-R0.11.txt`（或在冻结记录登记改名裁决并同步 G4 读取点），并补 blob + 复审路径（本报告落盘后）。

### P1-3 基线依赖锚点在树内不存在
- `PLAN-FREEZE-3.5.39.txt:10` 称 `3.5.38 CANDIDATE_READY (g8/final-review-r2.md CANDIDATE_READY_3.5.38=PASS)`。当前树实测：`docs/evidence/3.5.38/g8/` 目录不存在、无 `final/` 目录；基线 commit 42fc904 本身是 `docs(3.5.38): G5-real 真机验收 PASS`（`git show --stat 42fc904`），同树 `docs/evidence/3.5.38/G5-STATUS.txt:2` 写 `next: G6 performance comparison -> G7 archive -> G8 cleanup`。即“已 CANDIDATE_READY”在本树无对应证据锚点、且现有状态行指向 G5 刚过时点。
- 任务书 `:73` 要求 3.5.39 冻结记录在 3.5.38 候选验收（G8）之后写入。需补可回源的验收锚（实际文件路径 + 机器标记行实测摘录）或更正为与树内证据一致的依赖表述；在此之前本冻结件的基线前提不可独立复核。

### P1-4 F05 error_code 无输入来源（签名内不可派生 4/7 值）
- 计划 `docs/3.5.39-plan.md:46` 冻结 `SourceResultStage(kind, stage, res, code, d)`，`:54-66` 判定表含 `connect/body/hash/cancel/lease_timeout`；但 `:69` 传递路径只新增 `Hint.Stage`，`internal/scheduler/scheduler.go:1363-1371` 现 `Hint` 仅 `Code/Mode/RetryAfter`，`ReportOutcome`（`:1432-1443`）不接收 err 对象。仅凭 `(res, code)` 无法区分 code=0 的 connect/cancel/lease_timeout、正文 body/hash 校验失败（多为 200/206）——四值在冻结签名下不可达，T39-08（`TestSourceStageFetchFail` 要求“且带 error_code”，任务书 `:534`）只能落 other/connect。
- 与任务书 `:364`（G1 冻结函数名与参数）及 `:361` 七值枚举冲突。需在计划补 error 分类输入（如 `Hint` 增 error_code 字段及各调用点取值规则，或明确四值经 `code`+`res` 的可达子集并登记降级）后重审；白名单文件（scheduler/gateway/metrics）已涵盖可落点，属计划补全而非扩围。

### P1-5 fakeip :44 的强制 other 未冻结、:39 分支未分类
- 3.5.38 冻结 errata（`docs/evidence/3.5.38/g1/PLAN-FREEZE-G1.txt:19`）已裁定 `fakeip_errors.go:44 MUST force Stage="other", overriding any caller-supplied Hint.Stage`。计划 `:49-53`、`:69` 的机制是“消费侧取 `hint.Stage`”，未写强制覆盖；若调用方（如经 `reportSourceError` 转发、原 Hint 带 Stage=probe/fetch）命中 `:44`（`internal/gateway/fakeip_errors.go:44` 实测 `OutcomeLocalEgress` 直报），stage 将被原样带入，与 errata 互斥。
- 同文件 `:39`（`connect_control` 分支转发 `g.reportSource(..., hints...)`）在计划逐调用点表（`:50-52`）中无归属行；其 stage 只能继承调用方 Hint，实现者无冻结依据。需补两行：:44 强制 other（不取 Hint）、:39 归属（建议随 :44 同为 other，或明示继承规则与理由）。

## P2（6）— 须登记修正，不单独阻断语义

### P2-1 Hint.Mode 全集转述错误
计划 `:12` 与 `:92` 称 Hint.Mode 实测值含 `basic/bearer_token_basic/manual/native` 共 14 值。当前树生产字面量全仓枚举（gateway+scheduler）仅 10 值 + 空串：`single/stream/chunk/parallel/midparallel/head/race/hedge/handover_probe/pass`（如 `gateway.go:1419/1443`、`parallel.go:1079-1389`、`stream.go:694-2033`），与 G0 `findings.md:27`、`callgraph-39.md:243` 一致；`basic` 等非 Hint.Mode 字面量（`auto/fixed/sequential` 属 store 结构体 Mode，`internal/store/crossconfig.go:94-100`、`schedorder.go:24`）。不影响 F07 结论（mode 取调用点而非 Hint.Mode，见 §1），但冻结稿证据行须更正为 10+空串并注明出处。

### P2-2 “8 处 reportSourceError 转发点”应为 7
计划 `:49` 写“含 8 处 `reportSourceError` 正文转发点”；`callgraph-39.md:164-170` 及当前树 grep 实测外部调用点为 7（`gateway.go:1383/1870`、`parallel.go:1350`、`registry.go:411`、`registryrace.go:376`、`stream.go:682/1909`），与 3.5.38 冻结 errata（`PLAN-FREEZE-G1.txt:18` “count is 7 (not 8)”）一致。计划未吸收该 errata，须改 7 并区分 `fakeip_errors.go:39/54` 内部转发（2 处，非调用点计数）。

### P2-3 F04 逐路径表缺 4 条默认 fail 路径
计划 `:28-37` 表未登记 G0 `callgraph-39.md:37-44` 的四条路径：`replica.go:908`（sequential 全副本失败，默认 fail）、`:1022`（race 胜者下标越界）、`:1031`（可变 Tag 与权威不一致）、`:1081`（竞速无结论无兜底）。四条均靠 `:851` 默认 `"fail"` + `:854` defer 落账，结论不变（fail，非 noop，符合任务书 `:344` 逐路径登记与 `:349` 不吞真实错误），但表题“逐路径登记”不完整，须补四行明确“保持 fail（默认）”。

### P2-4 Outcome 常量与 index.html 两处锚点瑕疵
- 计划 `:76` 写常量位于 `scheduler.go:1379-1390`；实测 const 块 `:1377-1388`（`OutcomeOK` 起 `:1379`，`OutcomeLocalEgress` 止 `:1387`，块终 `:1388`）。映射表本身（ok/fail/neutral/other，`:78-83`）与常量语义一致，仅行号偏 2。
- 计划 `:10/:40` 称 `index.html:1084/1086/2200` 用 `esc(r.outcome)`；实测 `:1084`（`recent.outcome||'已调度'`，无 esc）、`:1086`（`esc(r.outcome||'—')`）、`:2200`（`r.outcome||'-'`，无 esc）、另 `:2096` 同样有 `esc(r.outcome)` 而三行清单漏列（任务书 `:527` Web 锚点本就只列 1084/1086/2200，以任务书为准不增删；但“无需改前端、原样显示”结论不受影响——outcome 为内部枚举字符串）。须更正 esc 描述。

### P2-5 T=7300 来源链在 39 冻结件未引用
数值正确（`ceil5(20×335+600)=7300`，ELAPSED=335 见 `docs/evidence/3.5.38/g0/count20-baseline.txt`，RC=0），但 39 版 `docs/evidence/3.5.39/g0/` 仅三件（callgraph/test-inventory/findings），无 `count20-baseline.txt`、无基线门禁日志——任务书 `:650` G0 PASS 要求五份日志 + ELAPSED 均在 g0，本版 G0 交付与 3.5.38 G0 共用同一基线树（`internal/` 同 blob）可辩护，但计划/冻结件未写明复用依据与 ELAPSED 出处，复核须跨版追溯到 `docs/evidence/3.5.38/g0/count20-baseline.txt` 才能闭合。须在冻结记录 errata 补一行来源引用。

### P2-6 T39-06 断言落点无法覆盖 API/Web、F05 持续时间直方图与 429 分母口径欠细化
- T39-06（任务书 `:527`）要求 ring/metrics/`/api/cross-runs`/Web/注释五消费者一致；计划 `:124` 将六项 F04 测试全落 `internal/gateway/crossrun_noop_test.go`，gateway 包无法直测 `internal/api` handler（api→gateway 单向依赖），API 原样透传（`crossregistry.go:118-139`）与 Web 展示无测试落点；既有 `TestWebCrossRunsAuditPanel`（`web_crossruns_test.go:10`）只断 guard 字符串。需在 api 包补子断言或在计划明示以既有测试 + 代码回源替代并登记覆盖缺口。
- 计划 `:46` 新增 `source_request_stage_duration_seconds{stage,result}`（任务书 §3.4/§7.2 未要求，属增益项，桶沿用的 `durBuckets`（`metrics.go:23`）无版本问题）；但未写 429 分母在新指标下如何对应（现逻辑 `metrics.go:364-371` 只进旧指标），T39-12（任务书 `:538`）实现时易漂移。建议计划补一行：旧 `SourceResult` 双写不变、新 counter 的 429 行以 `code==429→http_5xx`（`:60`）表达，不另立分母。

## §1 设计核对（计划 §3 vs 任务书 §3.3–§3.6、§5）

结论：四项语义与任务书对应条款一致，缺口集中在 P1-4/P1-5（F05 输入侧）与 P2-3（F04 表完整性），无方向性错误。

- **F04（计划 `:26-41`）**：候选不足 `len(targets)<2`（`replica.go:864-866`）→`noop`，与任务书 `:342` 定义及 T39-01（`:522`）一致；配置错误保持 fail（T39-02）、成功 ok、回退 fallback 不变（T39-03/04）一致。两处强化（race 提交失败 `:1047` 由 ok→fail、权威兜底提交失败 `:1074` 由 fallback→fail）与 sequential `:897` 对齐，G0 `findings.md:10` 已实证现状不一致，T39-05（任务书 `:526` 只断“不改写为 noop”）以 fail 断言强于字面、方向正确。`metrics.go:428` 封闭集补 noop、未知折叠 other（`:39`）满足 T39-06 一致性要求；`crossrun.go:25` 注释、内存态无历史迁移（`callgraph-39.md:93`）处理与任务书 `:351-352` 一致。缺四路径登记见 P2-3。
- **F05（计划 `:43-70`）**：stage`{probe,fetch,other}`、未知/未设→other 不默认 fetch、error_code 七值、kind 归一（`registry:<host>`→`registry`，计划 `:70`，锚点 `registryadapter/registry.go:447-452` 实测相符）、保留 `SourceResult` 签名与旧指标双写，均与任务书 `:356-375` 及 T39-07..14（`:533-540`）逐项对应；HEAD（`registry.go:411/417/427/438/441`）冻结 probe、408/429→http_5xx、成功/中性 4xx→other 三项折中已在计划 `:118` 与 38 冻结 errata 登记，属枚举内命名妥协非越界。逐调用点清单经全仓 grep 复核完整（正文 fetch 20 + probe 9 + other 1，§4），唯 fakeip :39 缺行（P1-5）且 error_code 无来源（P1-4）。
- **F06（计划 `:72-86`）**：复用 256 条有界切片（`scheduler.go:1401-1414`：`staleEventMax=256` at `:1404`）、`GET /api/stale-outcomes` 挂 `guard()`（先例 `api.go:278`）、DTO 排除 `Token`（`scheduler.go:137`）、`stale_outcomes_total{outcome}` 映射表与任务书 `:379-386` 及 T39-15..21（`:546-552`）一致。DTO 字段集 `{source_id,kind,outcome,code,at,epoch,gen,rev}` 覆盖事件账全部非 Token 字段，无 reason 捏造，与 `:189` 事实一致。
- **F07（计划 `:88-94`）**：mode 为调用点标签 `{normal,parallel,other}`（`gateway.go:1159`→normal、`:1215`→parallel），非 Hint.Mode，系 G0“写入点仅两处”事实（`findings.md:39`）下的合理冻结，直接回应任务书 `:392`（字面量 G1 冻结、不得沿用未核实 R0.2 值）与 T39-22/23/24/27（`:558-563`）；旧 `source_candidate_count` 保留 + 新 `source_candidate_count_by_mode{kind,mode}` 符合 §7.2 第 8 项优先选项（任务书 `:851`）。kind 枚举七值（含 other 兜底）与 T39-25 有界性断言相容。转述错误仅在 Hint.Mode 全集行（P2-1），不影响本冻结取值。

## §2 白名单核对（计划 §4 D1–D8 vs 任务书 §8.2 / §4.5）

结论：D2–D8 与任务书 §8.2 允许写路径相容且更精确；D1 比任务书允许集窄（可接受，但见下）；无越界文件。任务书为准项已在各条标注。

| 段 | 计划（:98-105） | 任务书 §8.2（:880-887）允许 | 判定 |
|---|---|---|---|
| D1 F04 | replica/crossrun/metrics + `crossrun_noop_test.go` | §4.5 + metrics + `internal/api/*` + web/index.html | 计划窄于允许集：窄化本身不越界（§8 为上限）且 G0 已证 api/web 原样透传（`crossregistry.go:118-139` 无 outcome 裁剪、index.html 纯展示），故不强制改前端成立；但计划须补“api/web 零改动依据”一行并解决 T39-06 落点（P2-6） |
| D2 F05 | metrics/scheduler + gateway 八文件（parallel/registryrace/fakeip/gateway/midparallel/registry/stream/handover）+ `source_stage_test.go` | §4.5 + metrics/scheduler/parallel | 八文件与 grep 实测调用点文件集完全一致（§4），精确化合法；测试落 gateway 包避导入环有 errata 依据（38 冻结 `PLAN-FREEZE-G1.txt:22`） |
| D3 F06 | crossregistry/api/scheduler/metrics + api/scheduler 两测试新文件 | §4.5 + api/scheduler/metrics | handler 落 crossregistry.go 或 api.go 均在集内；DTO/路由两端齐备 |
| D4 F07 | metrics/gateway + `source_candidates_mode_test.go` | §4.5 + gateway/metrics | 一致；旧 `SourceCandidates` 保留使 `internal/metrics/p0_test.go:40-57` 无需 test-only 改动，计划未将其列入白名单正确（任务书 `:698` 的例外仅在“改旧指标标签”时触发，本计划不触发） |
| D5 | `docs/3.5.39-metrics-compat.md` | 同 | 一致（任务书 `:884`） |
| D6 | `internal/metrics/oldapi_bench_test.go`（2 benchmark，旧签名） | 新增 `*_bench_test.go` | 一致；基线可编译性由旧签名保留保证；与具名测试分文件满足 `:790` 拆分要求 |
| D7 | version 四文件 | 同四文件 | 一致（任务书 `:886`） |
| D8 | `docs/evidence/3.5.39/**` | 同 | 一致 |

未见计划外必需文件：F05 的 stage 设置点全在 D2 八文件内；`ReportOutcome` 的 stage 透传在 scheduler（D2/D3 共列）；metrics 新函数/归一在 metrics.go（各段共列）。`scripts/gen_candidate_identity.py` 默认值改动属 D7 内任务书 `:687-689` 已允许项（须显式 `--tag`），计划未提不构成缺口。

## §3 冻结件机械核验（实测）

- **named 两表**：用任务书 §5.7 awk 式（`:574-575`）从任务书正文重抽，与 `named-38.tsv`（24 行）/`named-39.tsv`（27 行）`diff` 均为空（逐字节一致）；列数恒 2、ID 连续 T38-01..24 / T39-01..27、无重名、两表无交集、合计 51。与任务书 §5.1（`:488-516`）/§5.3-5.6（`:522-563`）逐行一致。**此项 PASS。**
- **count20.cmd.txt**：`bash -c 'source …'` 成功（RC=0），`NAMED_RE='^(…)$'` 引号闭合、成员排序、唯一；`T=7300` 整数行。**成员数 51/pipes 50 与冻结常量 55/54 不符 → P1-1。** 不含 EXPECT_RUNS 符合 §6.2 第 11 项（仅 NAMED_RE+T 两行），计划位于 `docs/3.5.39-plan.md:142` 已说明 EXPECT 属 G4 参数表，正确；问题在成员生成漏 4 项而非文件格式。
- **三 SHA 回读**：`sha256sum` 任务书=`9717c95a…`、计划=`12e0b117…`，与 `PLAN-FREEZE-3.5.39.txt:5-6` 一致；`git rev-parse v3.5.38^{commit}=42fc904…` 与 `:7` 一致；`v3.5.38` tag 存在且指向同 commit。缺 Git Blob 一项 → P1-2。

## §4 不变量与失败处理自洽性（计划 §5/§6 vs 任务书 §3.4/§7.2）

- 旧指标不变 + 新旧不可相加（`:109`）与任务书 `:358/:363/:848` 一致；新指标双写由旧签名 `SourceResult`（`metrics.go:353-379`）原样保留保证，`source_requests_total` 标签集（`:1123-1128`）不动。
- 未知→other 且不新建标签、kind 不含 `:`（`:110`）与 `:362/:846` 一致；F07 同规则（`:120`）。
- stage 未设→other 而非默认 fetch（`:48/:118`）内部自洽且防“存量调用点静默冒充正文”——代价是 20 处 fetch 调用点必须显式设 Stage=fetch，D2 白名单已覆盖全部落点；stale 分支唯一来源 `hint.Stage`（`:118`）与 `:53` 一致，唯 `:44` 强制覆盖缺失（P1-5）使该条在 fakeip 路径上不成立。
- F04 真实错误保持 fail（`:117`）、历史不重解释、fallback→fail 仅提交失败样本（`:134`）与 §7.2 第 6 项兼容登记一致；环形容量 256（`:113`）、空快照返回 `[]`+200（`:119`）与 F06 契约相容。
- 唯一不自洽点：error_code 判定表（`:56-66`）所需的区分信息不在冻结签名/传递路径内（P1-4）；另 408 归 http_5xx 一行为冻结枚举内折中，已登记 errata 与 `:118`，可接受。

## §5 行号证据抽查（当前树 42fc904 代码侧，HEAD=b4563c3 diff 为空）

计划引用的 replica/scheduler/metrics/gateway 锚点全部成立（抽查 34 处，摘列关键）：

- replica：`:851` 默认 fail、`:854` defer、`:861` 配置错误 fail、`:864-865` noop 目标、`:897` sequential 提交 fail、`:901` ok、`:1043` race ok、`:1046-1047` race 提交失败只改 CachePut、`:1069` fallback、`:1073-1074` 兜底提交失败保留 fallback —— 与计划 `:10/:28-37` 一致。
- scheduler：`StaleOutcomeEvent:129-139`（Token `:137`）、`StaleOutcomeEvents:142-151`、`Hint:1363-1371`、`noteStaleOutcome:1401-1414`（256 at `:1404`）、`reportStaleMetrics→SourceResult:1424`、stale 出口 `:1504/:1511`、`SourceResult:1575` —— 与计划 `:11/:13` 一致。
- metrics：封闭集 `:428`（折叠 `:433-434`）、`SourceCandidates:700-708`、桶 `:55`={1,2,3,5,8,12,20}、`source_candidate_count` 导出 `:1284-1296`、旧指标导出 `:1123-1128`、`durBuckets:23` —— 一致。
- gateway：`SourceCandidates` 两写点 `:1159/:1215`（计划 `:14/:92`）；F05 全调用点（gateway 1383/1419/1443/1457/1516/1870/1935、parallel 1030/1079/1084/1350/1370/1389、registry 411/417/427/438/441、registryrace 376/488、midparallel 385/388、stream 682/694/708/954/1909/2033、handover 294-295、fakeip 44）与 `grep` 实测逐一相等，计划 `:52` 清单无漏无多（fakeip :39 的归属问题见 P1-5，非行号错误）。
- api/adapter：`api.go:55` 持有 sch、`:278` guard 路由；`crossregistry.go:118-139`；`registryadapter/registry.go:447-452` sched() 返回 `registry:+host`；`crossrun.go:25` Outcome 注释、`37/88-98` ring/record —— 均成立。
- 行号瑕疵仅 P2-4 两处（Outcome 常量块偏 2、index.html esc 描述），不影响任何语义结论。

## 结论与修复清单（按序）

1. 重生成 count20（补 4 既有成员 → 55/54），冻结件 errata 登记旧→新并重算/重绑（P1-1）。
2. 补 `PLAN-FREEZE-R0.11.txt` 或登记改名裁决；补任务书 Blob `b4b0dfc…`、taskbook_commit、复审路径（P1-2）。
3. 更正/补强基线依赖锚点，使 CANDIDATE_READY 在树内可回源（P1-3）。
4. 计划补 F05 error_code 输入定义（Hint 字段或可达子集登记）（P1-4）；补 fakeip :44 强制 other 与 :39 归属（P1-5）。
5. 计划订正六处 P2 转述（Mode 全集、7 处计数、四路径登记、两锚点瑕疵、T 来源引用、T39-06 落点/429 口径）。
以上修复均属计划与冻结件订正，不涉及扩大白名单（P1-4 的 scheduler Hint 增字段在 D2 既有文件内）；订正后计划 sha 必然变化，须以新 sha 重绑冻结并由新实例复核，不得以本报告覆盖原冻结件冒充通过。
