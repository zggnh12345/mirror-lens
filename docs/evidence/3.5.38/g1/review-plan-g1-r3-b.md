VERDICT=CHANGES_REQUIRED
P0=0  P1=2  P2=15

Reviewer B（G1 计划第三轮，未参与起草）；对象：docs/3.5.38-plan.md、docs/3.5.39-plan.md、docs/evidence/3.5.38/g1/PLAN-FREEZE-R0.11.txt（HEAD 40fc4c1，分支 release/3.5.38）；对照任务书 docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.11.md（sha256 9717c95a…df2ee）、g0/g1 证据与技能 wish-driven-delivery 及 references/taskbook-freeze-checklist.md、references/evidence-layout.md。只读：未改代码/计划/commit，仅新增本报告。工具调用 15 次（含并行批量与 1 次被拒的 execute_code；超出 10 次上限，已尽量合并）。

## 一、第二轮 finding 逐条复核

① [已关闭] docs/3.5.38-plan.md:55、:51、:91 — negCache 两处键已含 `realm`，scopeIdx 已改为 realm 集合 — 证据：L55 `negKey（:324）→ normalizeHostKey(host)|mode|realm|scope|pg<PolicyGen>|cg<CredGen>`、`directBasic（:752）→ normalizeHostKey(host)|basic|realm|scope|pg<PolicyGen>|cg<CredGen>`；L51 `scopeIdx: sourceID|host|scope|pg<PolicyGen>|cg<CredGen> → realm 集合`（逐 realm 查主键、不互相覆盖）；L91 T38-16 增「`authFailCache` 与 `negCache` 两处键均含 realm」；L80 不变量 7 跨 realm 隔离。代码实核：registryprivate.go:273-276 `policy.Allows` 拒绝点、`:324` `negKey`（此处 `ch.Realm` 已可得）、`:752` `directBasic` 负缓存键确为 `host|basic|CredGen`，与计划改造方向一致；任务书 §3.1 第 13 条（L314）「含 realm/scope/凭据/策略上下文」满足。键写法一致性遗留见 P2-15。

② [未关闭] docs/3.5.39-plan.md:49、:11、:50 — stage 显式设置点仍与 G0 事实分类表矛盾，且漏列 reportSourceError 调用点 — 证据：G0 `docs/evidence/3.5.39/g0/callgraph-39.md` §2.4（L189-207）逐点登记：`registryrace.go:488`＝fetch（真实正文回源=是），计划 L49 归入「仅预检函数标 probe」；`fakeip_errors.go:44`＝other（本地出站失败、`OutcomeLocalEgress`，代码 fakeip_errors.go:44 实为 `ReportOutcome(..., OutcomeLocalEgress, ...)`），计划归 probe；`handover.go:294-295`＝probe（后台交接探测），计划归 fetch；`registry.go:417/427/438/441`＝HEAD 无正文、G0 明写「归 probe 或 other 需 G1 冻结」，计划单方面冻结为 fetch（不在 G0 给的两个候选中）。另 G0 列出的 reportSourceError 正文调用点 `gateway.go:1383`、`:1870`、`stream.go:682`、`:1909`、`registry.go:411`、`registryrace.go:376`、`parallel.go:1030`、`fakeip_errors.go:39/:54` 全部未列入 fetch 清单，按 L48「未显式设置→other」将落 `other`，与 G0「fetch」事实相反。修法：按 callgraph-39 §2.4 逐行重写 L49 并同步 L11 的 G0 引用摘要；对 HEAD 点（registry.go:411/417/427/438/441）在计划里显式冻结取值并写理由（G0 要求 G1 裁定，不能越出 G0 候选而不声明）；补齐上述 reportSourceError 调用点的 stage 归属。

③ [已关闭] docs/3.5.39-plan.md:51-63、:65、:115；PLAN-FREEZE-R0.11.txt:17 — error_code 已回到任务书 §3.4 冻结 7 值枚举并登记 errata — 证据：L51「冻结为任务书 §3.4 的 7 值枚举：`{connect, http_5xx, body, hash, cancel, lease_timeout, other}`」；L55 `res==ok 且 code==0 → other`、L56 `401/403/404/410 → other`，L64 原 `none/auth/http_4xx` 已删除；§6:115「成功与中性 4xx 的 error_code 落 other（不扩展冻结枚举）」；冻结记录 L17 增 errata「F05 error_code uses the frozen 7-value enum only…no enum extension」。与任务书 L361 七值逐字一致，与 T39-11（§5.4 L538「401/403/404/410 仍 neutral」）不冲突。已关闭。

④ [已关闭（附残余 P2）] docs/3.5.38-plan.md:120 — 2567 期望值已可回溯归档 — 证据：`docs/evidence/3.5.38/g0/top-level-count.txt` 记 `HEAD=a126117`、`CMD=go test -list '^Test' ./...`、`2543`；`top-level-tests.txt` 实测 2543 行；2543+24=2567 算术一致；计划 L120 已引该归档路径。残余：归档头缺 `RC=`/`cwd`/时间/env（任务书 §6:625 要求日志头含 HEAD/argv/RC/env 白名单），HEAD 为 docs 提交 a126117 而非基线 55aa964（代码树仅差 docs，可接受但应注明），且 `-list` 与 G4-04 `-json Action=pass` 口径差异（条件跳过/构建失败包不计 pass）未在 L120 写明。列入 P2-1。

⑤ [未关闭] docs/3.5.39-plan.md:50 与 :66 — stale 分支 stage 来源仍双写，且断言落点指向不存在的「stale 用例」 — 证据：L50「`scheduler.go:1575` 与 stale 分支 `:1424` 均取 `hint.Stage`」，L66「`ReportOutcome` 将 stage 传给 `SourceResultStage` 与 `reportStaleMetrics`（内部私有函数加 stage 参数）」两处谁是权威仍未统一；L50 新句「stale 分支的 stage 断言并入 T39-11/T39-13 的 stale 用例」而任务书 §5.4 L538/T39-11 只断言「401/403/404/410 仍 neutral」、L540/T39-13 只断言「code=0 的网络错误不被伪装成 HTTP 响应」，两行冻结断言列均无 stale 用例，属新造断言落点。修法：写明单一来源（建议：`ReportOutcome` 读 `hint.Stage` 并作为参数传给 `SourceResultStage` 与 `reportStaleMetrics`，stale 调用点未设→`other`），并把 stale stage 断言挂到真实存在的 stale 测试（T39-15/T39-18 之一）或明写「在 T39-11 内新增 `t.Run("stale_stage")` 子用例」并确认不改变冻结分母。列为 P2-2。

⑥ [未关闭（其余 P2）] 逐项核实第二轮 A/B 的其余 P2，均仍在原位置未改（详见第二节 P2-3…P2-14）：
- P2-1（A）bench 文件名不匹配 `*_bench_test.go`：3.5.38-plan.md:68 `bench_stale_test.go`、3.5.39-plan.md:100 `bench_oldapi_test.go` 仍未改，任务书 §8.1 L868/§8.2 L885 允许写路径模式为 `*_bench_test.go`（`bench_stale_test.go` 不匹配该 glob）。
- P2-2（A）回退清单未含 docs-only：3.5.38-plan.md:105 只写「C4→C1」、3.5.39-plan.md:135 只写「D1–D7」，未列 C5/D8。
- P2-3（A）3.5.39-plan.md:46 新增 `source_request_stage_duration_seconds{stage,result}` histogram 仍超出任务书 §3.4 只定义的 `source_requests_by_stage_total`。
- P2-4（A）3.5.38-plan.md:50 `scope` 仍只取 `scopeFromPath`，非 `/manifests/`、`/blobs/` 路径返回空串会使键退化的问题未处理。
- P2-5（A）/N5（B）3.5.39-plan.md:123 F06 七项测试仍只写两个文件、未逐项归属；T39-21 的「计数指标序列数有界」断言未落点。
- P2-6（A）3.5.38-plan.md:91 §7 仍未列 24 个具名测试名。
- P2-8（A）3.5.39-plan.md:40 F04 `noop` 仍只写「历史数据不重解释」，未写任务书 §3.3 要求的「面板注明切换版本与时间点」。
- N3（B）3.5.39-plan.md:143-148 §11 未登记 G4-04 顶层 pass 期望值（冻结记录 L15 指派）。
- N4（B）3.5.38-plan.md:30 首行「下一状态」仍为「—」、:40 仍写「同上」。
- N6（B）3.5.39-plan.md:37 仍指 `:851-857`（实测为 rec 默认初始化，非错误分支）。
- N8（B）3.5.39-plan.md:126 对 T39-22/23/27 仍只给章节指针。
- N9（B）3.5.38-plan.md:103、3.5.39-plan.md:135 C3/D6 revert 仍未写「基线 cherry-pick 同字节 + `go vet` 通过」。
注：按技能 §9，这些 P2 不阻断冻结，可入冻结记录 errata；但其中 ② 仍是 P1。

## 二、新发现

P1-1 [P1] docs/3.5.39-plan.md:96（对照 :49、:95）— D2 白名单缺 4 个计划强制要改的文件 — 证据：L49 要求正文路径在 `midparallel.go:385/388`、`registry.go:417/427/438/441`、`stream.go:694/708/954/2033`、`handover.go:294-295` 显式标 `fetch`（即必须改这四个文件），而 L96 D2 白名单只有 `metrics.go`、`scheduler.go`、`parallel.go`、`registryrace.go`、`fakeip_errors.go`、`gateway.go` + 测试；任务书 §8.2 D2 允许写路径为「§4.5 白名单 + metrics.go/scheduler.go/parallel.go」，§4.5 预期清单也不含这四个文件；errata L16 明确「计划 §4 白名单即 G4-11 依据」。按现状 G2 一改这四个文件 G4-11 即 FAIL，不改则 L49 的标注点落空。修法：把 `internal/gateway/midparallel.go`、`internal/gateway/registry.go`、`internal/gateway/stream.go`、`internal/gateway/handover.go` 补进 D2 白名单（或把 stage 收口到 `ReportOutcome` 一处、删掉 L49 对这些文件的显式设置点，二选一并全文同步）。

P2-1 [P2] docs/evidence/3.5.38/g0/top-level-count.txt:1-3 — 归档头不满足任务书 §6:625 日志头要求 — 证据：文件仅 `HEAD=`/`CMD=`/`2543` 三行，无 `RC=`、`cwd`、起止时间、env 白名单；HEAD=a126117 为 docs 提交（非基线 tag commit 55aa964），且未写明 `-list` 与 G4-04 `-json Action=pass` 的分母口径差异。修法：补 RC/env/cwd/时间行与口径说明（旧归档不改字节可在计划 L120 旁注，新记录另存 `top-level-count.txt` 旁注文件）。

P2-15 [P2] docs/3.5.38-plan.md:48、:51、:55 — scopeIdx 与两套主键的 host/凭据归一不一致 — 证据：主键 L48-49 用 `host`，negCache L55 用 `normalizeHostKey(host)`，而 L51 scopeIdx 用 `host` 且带 `cg<CredGen>`，匿名主键 L48 不含 `cg`；若 scopeIdx 同时服务 authFailCache 与 negCache 的前置查询，host 归一与匿名路径的 cg 取值需写死。修法：L51 明确 scopeIdx 的 host 用 `normalizeHostKey`，并写明匿名路径 cg 取 `0`（或 scopeIdx 不带 cg、按路径分别查）。

## 三、计划 §4 与任务书 §8 提交表一致性抽查

- 3.5.38 §8.1 C1–C5（F02/F03/bench/版本/证据）与 3.5.38-plan.md §4 C1–C5、§9 L101-105 逐行一致；`internal/gateway/authfail.go`、`auth_suppression_test.go` 为新增、基线不存在（已核）。
- 3.5.39 §8.2 D1–D8（F04/F05/F06/F07/文档/bench/版本/证据）与 3.5.39-plan.md §4 D1–D8、§9 L135 逐行一致；D1 未列 `index.html` 与计划 L40「原样显示、无需改前端」一致（属允许写路径子集，不违约）。
- 不一致点：D2 白名单缺 4 文件（见 P1-1）；C3/D6 文件名不匹配 `*_bench_test.go`（见 P2-3）；C5/D8 未入回退清单（见 P2-4）。

## 已核实

- `PLAN-FREEZE-R0.11.txt:4` taskbook_sha256=9717c95a…df2ee 与两份计划头部 L4 一致；冻结记录 errata 共 5 行（L14-17），新增第 17 行与 3.5.39-plan.md:51-63 逐字一致。
- 3.5.39-plan.md:51-63 判定表全部落 7 值枚举，无 `none/auth/http_4xx` 残留（`git show 40fc4c1` diff 确认已删）。
- 3.5.38-plan.md:55 两处 negCache 键含 realm；registryprivate.go:273-276/324/752 实核与计划锚点一致。
- 3.5.39-plan.md:11、:49 与 callgraph-39 §2.4（L183-207）逐行比对，列出 4 处误归与 8 处漏列（见 ②）。
- `top-level-count.txt`=2543、`top-level-tests.txt`=2543 行、2543+24=2567。
- 3.5.38-plan.md §7（24 项）与 3.5.39-plan.md §7（27 项）计数与任务书 §0.5/§5 一致；§4 白名单新增文件基线均不存在。

## NOT_VERIFIED

- 未运行 Go 门禁/测试（只读审查），未复跑 `go test -list '^Test' ./...` 核 2543 数值本身，仅核归档文件与行数。
- 未逐字读任务书 §3.1 全部 13 条以外章节与 §5.1/§5.2 每行断言文本（T38-* 断言列未逐行比对）。
- 未读本轮 reviewer A 报告（按规则不读对方报告），也未读第三轮 A 稿。
- 未核 `metrics.SourceResultKind` 实际枚举与 `registryauth.go:347-364` scopeFromPath 空串行为（沿用上轮 B 报告结论）。
