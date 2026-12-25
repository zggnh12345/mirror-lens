VERDICT=CHANGES_REQUIRED
P0=3 P1=4 P2=8
Reviewer B（独立计划审查，未参与起草）；对象：docs/3.5.38-plan.md、docs/3.5.39-plan.md（HEAD 4315497）、g1/PLAN-FREEZE-R0.11.txt、g1/count20.cmd.txt；对照任务书 R0.11（sha256 9717c95a...）与 g0/g1 证据。只读审查，未改代码/计划/提交。

## P0
[P0] docs/evidence/3.5.38/g1/count20.cmd.txt:1 — `NAMED_RE` 未加单引号，`source` 直接语法失败，G4-06 无法载入 `NAMED_RE`/`T` — 实跑 `bash -c 'source docs/evidence/3.5.38/g1/count20.cmd.txt'` 返回 rc=2：`syntax error near unexpected token '('`，`T`/`NAMED_RE` 均为空；任务书 §6.5 载入约定要求两行 `NAMED_RE='^(Test...|...)$'` 与 `T=<整数秒>`。修法：首行改为单引号赋值（成员/管道数不变），重跑 `source` 断言 `55 成员/54 个 |` 与 `T=7300` 后再冻结。
[P0] docs/3.5.38-plan.md:46-51、78-82；docs/3.5.39-plan.md:53-61、87-89 — 两版计划均遗漏 benchmark 提交与冻结 benchmark 名，提交编号/回滚表与任务书 §4/§8 不一致 — 任务书 §0.5 冻结 3.5.38 `22 存量 + BenchmarkReportOutcomeStalePath = 23`、3.5.39 `23 存量 + BenchmarkSourceResultOldAPI + BenchmarkSourceCandidatesOldAPI = 25`；§4.1/§8.1 有 C3 benchmark（版本 bump 为 C4、证据为 C5），§4.4/§8.2 有 D6 benchmark（版本为 D7、证据为 D8）。计划把 C3 写成版本常量、无 C5；3.5.39 把 D6 写成版本、D7 写成证据、无 D8；§4 白名单无 `*_bench_test.go`，§9 回退无 benchmark revert。G0 实测 `grep -c 'func Benchmark'` = 22，三个新 benchmark 名全不存在。修法：按任务书补 C3/D6 独立 `_test.go` 提交与回滚行，补三个具名 benchmark（只调用基线已有导出入口），按 §8 重排 C1–C5/D1–D8。
[P0] docs/3.5.39-plan.md:50 — F07 `mode` 枚举写成 `{normal, parallel}`，与 G0 枚举和任务书 §3.6 冲突 — g0/callgraph-39.md:147-150 记录实际 `Hint.Mode` 写入值为 `parallel`、`chunk`、`midparallel`，:121 记录 `mode==""` 归 `other`；`normal` 无 G0 来源，`chunk`/`midparallel` 被漏掉。任务书 §3.6.1/P1-07 明确要求 G0 枚举全部写入点后由 G1 冻结，禁止沿用未核实字面量。修法：逐写入点列出完整 `Hint.Mode` 集合与未知值→`other`，冻结为 F07 标签枚举，并据此回填 T39-22/T39-24 断言。

## P1
[P1] docs/3.5.39-plan.md:80 — 测试矩阵把 T39-15/16/21 的职责全部对错位，且引用章节错误 — 任务书 §5.5 与 g1/named-39.tsv 实际映射：T39-15=`TestStaleOutcomeRecorded`、T39-16=`TestStaleOutcomeAPIGuardAndSnapshot`、T39-17=`TestStaleOutcomeRingCapacity`、T39-21=`TestStaleOutcomeNoTokenInResponse`；计划写「T39-15 鉴权、T39-16 无 Token、T39-21 环形覆盖」，并把 27 项矩阵出处写成「§5.4/§5.5」（应为 §5.3–§5.6）。修法：按 §5.3–§5.6 逐项重列，确保 T-ID↔测试名↔断言一致。
[P1] docs/3.5.38-plan.md:26-29 — 认证失败抑制键不含 `realm`，偏离任务书 §3.1 第 3 条候选键，且无跨 realm 隔离测试 — 任务书候选键为 `(source_id, host, realm, service/scope, PolicyGen, CredGen)`，G0 亦确认 `tokenKey` 含 `Realm`（registryauth.go:30-42）；计划键为 `sourceID|host|scope|pg|cg`、realm 仅作值，且 `policy.Allows` 失败点已拿到 realm。后果：同 Host/同 scope 下不同 realm 共享抑制，TTL 内可能抑制本应放行的 realm 预检；T38-04/05/16/17 均未断言跨 realm 隔离。修法：在可知 realm 的失败点按 realm 入键（或明确分层键并在计划/测试登记），补跨 realm 隔离断言。
[P1] docs/3.5.39-plan.md:35-37 — F05 新增函数参数含未使用 `mode string`，且 `error_code` 从 `code`/错误到封闭枚举的派生规则未冻结 — 新指标标签为 `source_requests_by_stage_total{kind,stage,result,error_code}` 与 `source_request_stage_duration_seconds{stage,result}`，均不含 `mode`；`SourceResultStage(kind, stage string, res SourceResultKind, code int, mode string, d time.Duration)` 中 mode 无语义。任务书 §3.4 要求 G1 冻结函数名与参数、T39-08/T39-13 断言 `error_code` 与 `code=0` 分类，但计划只列枚举未给映射。修法：冻结 `error_code` 判定表（含 code=0/网络错误/cancel/lease_timeout）并删除或说明 `mode` 参数。
[P1] docs/3.5.39-plan.md:29、55 — D1 声称「ring/API/Web 无需改结构，展示层直接显示 noop」但无 G0 file:line 支撑，且 D1 白名单不含 `internal/api/*`、`internal/api/web/index.html` — 任务书 §3.3/T39-06 要求 ring、`/api/cross-runs`、Web（index.html:1084/1086/2200）、metrics 枚举一致，§8.2 D1 允许 api/web 路径；若前端按 `ok/fallback` 映射文案，`noop` 会被显示为失败。修法：引用 G0 中 index.html/crossregistry 的实际渲染代码证明无需改，或把相关文件纳入 D1 白名单并补展示映射。

## P2
[P2] docs/3.5.38-plan.md:48、31 — `internal/metrics/auth.go` 被标为「新增」，该文件实际已存在（3.5.11a 认证指标）；新增计数器 `reason` 枚举含 `cred_failed|other`，但只定义了 `realm_denied` 的递增点，另两个值无产生点/测试。修法：改标「修改既有文件」，逐个 reason 定义递增点或删掉未用枚举值。
[P2] docs/3.5.38-plan.md:33 — 「认证成功（任何非 401/403 终态）→ clear(key)」会把 404/410 中性态和 5xx 也当成功清除，宽于任务书 §3.1「认证成功后清除」；虽不绕过鉴权但会放大重认证。修法：限定为认证成功终态，或补测试说明中性/5xx 清除是刻意行为。
[P2] docs/3.5.39-plan.md:78-80 — §6.2 第 7 项要求的「T39-22/23/27 枚举与兼容方案回填」未在 §7 明写（枚举/兼容散落在 §3.4、§8）；修法：§7 显式登记 T39-22/23/27 的字面量来源与旧指标保留+双写方案，便于 G4-07/G3 核对。
[P2] docs/3.5.39-plan.md:93、99 — 称 `g1/count20.cmd.txt` 含 `T` 与 `EXPECT_RUNS=55`；任务书 §6.5 该文件只冻结 `NAMED_RE` 与 `T`，`EXPECT_RUNS` 属 G4 参数表。§11 的 `g1/PLAN-FREEZE-3.5.39.txt` 未写明完整路径 `docs/evidence/3.5.39/g1/`。修法：更正文件内容说明与完整路径。
[P2] docs/3.5.38-plan.md:9-12、docs/evidence/3.5.38/g0 — 任务书 §6.1 G0 交付物含 `callgraph-39.md`，3.5.38/g0 无此文件（仅 docs/evidence/3.5.39/g0/callgraph-39.md 存在）；3.5.39 计划 §1 写 `g0/callgraph-39.md` 未标版本根。修法：明确归属并在 3.5.38 G0 记录/引用，或说明 callgraph-39 归 3.5.39 G0。
[P2] docs/3.5.38-plan.md:48-50、docs/3.5.39-plan.md:55-61 — 计划新增文件（authfail.go、各新增测试、benchmark 文件）只在计划 §4 白名单出现；任务书 §4.2 要求新文件「在 G1 任务书修订中登记完整路径」，但 R0.11 已冻结无修订。修法：在 G1 冻结记录 errata 明确「计划 §4 白名单即 G4-11 依据」，并逐文件列全路径。
[P2] docs/3.5.39-plan.md:44 — `stale_outcomes_total{outcome}` 枚举 `{ok, fail, neutral, other}` 未回源到 `Outcome` 常量全集（G0 出现 `OutcomeAuth` 等值），需确认映射封闭且未知归 `other`；同时登记到 `docs/3.5.39-metrics-compat.md`（D5）。
[P2] docs/3.5.38-plan.md:42-44 — T38-18 的 7 天边界测试依赖可注入时钟，G0 findings §2 明确「G1 需冻结 T38-18 的时钟策略」；计划只写 `time.Now().AddDate(0,0,-7)`，未说明测试如何注入 Store 时钟（如 `s.nowTime()`）。修法：冻结时钟注入点与边界用例口径。

## 已核实
- 任务书 sha256=9717c95a8c60489180037f3f713b4166a97a8621335ccd67be7e6937265df2ee，与两份计划头及 PLAN-FREEZE-R0.11.txt 一致；当前 HEAD=4315497。
- `count20.cmd.txt` 的 `NAMED_RE` 55 成员、54 个 `|`、去重 55；`named-38.tsv`/`named-39.tsv` 与任务书 awk 抽取命令输出逐字节一致（24/27，合计 51），另含 4 个既有相关测试，符合 §6.5。
- `T=7300` 与 g0/count20-baseline.txt `ELAPSED=335` 及公式 `ceil5(20×335+600)` 一致；G0 五份基线日志 RC=0 已在 VERDICT.txt 记录。
- 计划 §1–§11 与任务书 §6.2 十一项逐项对应，结构齐备（P0/P1 指出的内容缺陷除外）。
- 抽查 3 处路径/符号：`registryprivate.go:206 RoundTrip`、`:324 negKey`、`:752 directBasic`、`scopeFromPath`（registryauth.go:347）、`withAuthCode`（registryprivate.go:602）均存在；`store/sources.go:1178 PruneSourceEvents` 无返回值且 7 天窗口；`runner.go:756-762` 每日清理块与计划「实测 756-762」一致（任务书 756-761 少一行，计划已登记）；`version.go:13 = 3.5.37`、`main_r4_test.go:10`、`release_target_test.go:10` 与计划 C3 白名单相符；新增文件路径均落在现有包目录、命名可行。

## NOT_VERIFIED
- PLAN-FREEZE-R0.11.txt 的 `taskbook_commit` 20912e4 与 `taskbook_git_blob` b4b0dfc 未做祖先/blob 回读（本轮只核 sha256 与工作树）。
- G0 五份门禁日志的 HEAD/env 白名单头与 g0 SHA256SUMS 未逐份复核；3.5.38/g0 是否缺 SHA256SUMS（G7 再封存）。
- `Outcome` 常量全集与 `index.html` 对 `noop` 的实际渲染未读源码确认。
- 生产 401 观测、realm/allowlist 配置与 G5/G6 实机结果均为 NOT_VERIFIED（与计划一致，无生产访问）。
