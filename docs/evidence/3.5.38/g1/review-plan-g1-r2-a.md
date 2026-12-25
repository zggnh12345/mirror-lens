VERDICT=CHANGES_REQUIRED
P0=0 P1=3 P2=8
reviewer: 独立审查人 A（G1 计划第二轮，未参与起草）
scope: docs/3.5.38-plan.md、docs/3.5.39-plan.md、g1/count20.cmd.txt、g1/PLAN-FREEZE-R0.11.txt（commit a126117）
baseline: docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.11.md（sha256 9717c95a8c60489180037f3f713b4166a97a8621335ccd67be7e6937265df2ee，实测与计划/冻结记录一致）
method: 只读；逐条对照首轮 finding 与任务书 R0.11，源码行号回源到 v3.5.37 工作树

## P0

- [P0-① 已关闭] docs/evidence/3.5.38/g1/count20.cmd.txt:1 — `NAMED_RE` 已改为单引号包裹，`source` 实测 rc=0，55 个成员、54 个 `|`，`T=7300`。证据：`bash -c 'source docs/evidence/3.5.38/g1/count20.cmd.txt; echo rc=$?'` → rc=0；成员数与任务书 §6.5 L712-719 一致。
- [P0-② 已关闭] 3.5.38-plan.md:68,99-105、3.5.39-plan.md:99,132-134 — benchmark 提交与名称已补齐：3.5.38 C3=`bench_stale_test.go`/`BenchmarkReportOutcomeStalePath`（L68），3.5.39 D6=`bench_oldapi_test.go`/`BenchmarkSourceResultOldAPI`+`BenchmarkSourceCandidatesOldAPI`（L99）；C1–C5 / D1–D8 编号与任务书 §8.1/§8.2 对齐（3.5.38 C3 benchmark、C4 版本、C5 evidence；3.5.39 D6 benchmark、D7 版本、D8 evidence）；§9 已写 benchmark 回退（3.5.38 L103；3.5.39 L134）。残留 P2 见 P2-1/P2-2。
- [P0-③ 已关闭] 3.5.39-plan.md:88 — F07 `mode` 已明确为候选计数调用点标签 `{normal, parallel, other}`，并明写「非 `Hint.Mode`；`Hint.Mode` 14 个值不进入本标签」；G0 调用点 `gateway.go:1159`/`:1215` 实测确为仅有的两处 `SourceCandidates` 调用。与 G0 `Hint.Mode` 枚举冲突已解除。

## P1

- [P1-⑦ 未关闭] 3.5.38-plan.md:55 — **`negCache` 两处收窄键仍不含 `realm`，违反任务书 §3.1 第 13 条**（任务书 L314 要求收窄为「含仓库/realm/scope/凭据/策略上下文」的键）。计划 L55 写 `negKey → normalizeHostKey(host)|mode|scope|pg<PolicyGen>|cg<CredGen>`、`directBasic → host|basic|scope|pg|cg`，均无 `realm`；只有新增 `authFailCache` 主键（L47-51）含 realm。证据：`registryprivate.go:324` 的 `negKey` 与 `:752` 的 `directBasic` 键当前确无 realm，且 realm `ch.Realm` 在 `:270` 已解析、`:274-277` 可用。修法：两处 negCache 键都加入 `realm`（与 authFailCache 同一套键空间），并同步 T38-04/T38-05/T38-16 的跨 realm 断言。另 `scopeIdx`（L51）键 `sourceID|host|scope|pg|cg → realm` 也不含 realm，同 host+scope 出现多 realm 时会互相覆盖；需把 realm 纳入索引或明确 fail-closed。
- [P1-⑧ 未关闭/新发现] 3.5.39-plan.md:11,48 — **F05 stage 分类把正文回源调用点误归 `probe`，且 `scheduler.go:1575` 的「正常路径 → fetch」与 `Hint.Stage`/未知归 `other` 自相矛盾**。计划 L48 把 `gateway.go:1443/1457/1935` 列入「预检失败 → probe」，但实测这些行是正文结果：`:1443` 为 `OutcomeMiss`（`isMiss(ue.Code)`、`Hint{Mode:"single"}`）、`:1457` 为 `OutcomeAuth`（`isAuthDenied`、`Mode:"single"`）、`:1935` 为带 `hint` 的正文结果（与 `parallel.go:1370/1389` 预检用 `Mode:"chunk"` 不同）；首轮 G0 复核也把这些行标为「正文」。把它们记成 `probe` 会让正文 404/401/失败被统计为预检，直接违反任务书 §3.4 第 2 条「预检失败不得被误读为正文下载失败」及 T39-07/T39-08。另 L48 同时写「未显式设置/未知 → other」「stale `:1424` 用 `hint.Stage`」「`:1575` 正常路径 → fetch」：若 `:1575` 强制 fetch，则 `registryrace.go:488`、`fakeip_errors.go:44` 等经 `ReportOutcome` 正常路径上报的 probe 结果会丢失 `hint.Stage="probe"`，变成 fetch；若 `:1575` 读取 `hint.Stage`，则「正常路径 → fetch」的表述错误。修法：`:1424` 与 `:1575` 统一读取 `hint.Stage`（空值/未知 → `other`）；逐调用点显式写 `Stage`：`gateway.go:1443/1457/1935` → `fetch`（其中 404/410 对应 `error_code=http_4xx`），`parallel.go:1350/1370/1389`、`registryrace.go:488`、`fakeip_errors.go:44` → `probe`；并同步 §1 L11 的清单。
- [P1-⑨ 新发现] 3.5.39-plan.md:51-64 — **`error_code` 枚举超出冻结任务书 §3.4 的 7 值枚举**。任务书 L361 明确 `error_code ∈ {connect, http_5xx, body, hash, cancel, lease_timeout, other}`；计划 L64 冻结为 `{none, auth, http_4xx, http_5xx, connect, cancel, lease_timeout, body, hash, other}`，新增 `none`/`auth`/`http_4xx`（映射表 L53-55 还会对 401/403/404/410 产出 `auth`/`http_4xx`）。这是与已冻结任务书的指标契约冲突，G4/G5 按任务书核对会判不一致。修法：G1 计划按任务书 7 值枚举落地（401/403/404/410 的 neutral 结果按任务书归 `other`，或明确不采集该维度），若确需新增 `none/auth/http_4xx` 则必须另起任务书 R0.12 并重新双审，不能由计划单方扩展。

## P2

- [P2-1 未关闭] 3.5.38-plan.md:68、3.5.39-plan.md:99 — benchmark 文件名为 `bench_stale_test.go` / `bench_oldapi_test.go`，不匹配任务书 §8.1/§8.2 C3/D6 的允许写路径模式 `*_bench_test.go`（任务书 L868/L885）。虽然 G4-11 取「计划白名单 ∪ 任务书允许路径」，计划 §4 已列全路径可放行，但命名与任务书字面不一致；建议改名或由主控在冻结 errata 登记。
- [P2-2 未关闭] 3.5.38-plan.md:105、3.5.39-plan.md:134 — 回退清单未覆盖 docs-only 提交：3.5.38 只写「按 C4→C1 逆序」，未列 C5；3.5.39 只写「D1–D7」，未列 D8（任务书 §8.2 D8 回滚为「同 C5」）。建议补「C5/D8 为 docs-only，不参与代码摘要，不进入代码 revert 演练」。
- [P2-3 未关闭] 3.5.39-plan.md:46 — 新增 `source_request_stage_duration_seconds{stage,result}` histogram 超出任务书 §3.4 只定义的 `source_requests_by_stage_total`（首轮 P2 仍在）。需删除，或在 §3.2/§8 与 D5 `docs/3.5.39-metrics-compat.md` 登记必要性、基数与用途。
- [P2-4 未关闭] 3.5.38-plan.md:50 — 抑制键的 `scope` 仍取 `scopeFromPath(req.URL.Path, policy.LogicalHost)`；首轮已指出非 `/manifests/`、`/blobs/` 路径该函数返回空串（`registryauth.go:347-364`），键会退化为 `sourceID|host||pg`，与任务书 §3.1 第 13 条「不得保留任何 Host 维度负缓存」字面冲突；且 `registryprivate.go:278-281` 实际优先取 `ch.Scope`。计划未写明空 scope 处理或与 `ch.Scope` 的同序规则。建议空 scope 不入键/fail-closed，并改用 `ch.Scope` 优先。
- [P2-5 未关闭] 3.5.39-plan.md:122 — T39-15..21 只笼统写「`internal/scheduler/stale_outcomes_test.go` + `internal/api/stale_outcomes_test.go`」，未逐测试标明所属包；且 T39-21 在任务书中含「计数指标序列数有界」断言（任务书 L552），计划 §3.3/§7 未把该断言落到具体测试文件/断言点。建议补逐测试归属表，并在 T39-21 或 T39-15 明写序列数有界断言。
- [P2-6 未关闭] 3.5.38-plan.md:89-91 — §7 只写 T38-01..17 / T38-18..24 的范围与少数断言映射，未列出 24 个具名测试名（3.5.39 §7 已逐项列出 27 个）。建议补具名清单或明确「按任务书 §5.1/§5.2 冻结，不另列」，避免 G1 计划测试矩阵缺项。
- [P2-7 未关闭/NOT_VERIFIED] 3.5.38-plan.md:120 — G4-04 顶层 pass 期望值写「基线 `go test -list '^Test' ./...` 去重 2543 + 新增 24 = 2567」。2543 未在本轮复核中实跑核对；且 `go test -list` 列出的测试数与 `-json` 的 `"Action":"pass"` 顶层通过数口径不同（跳过/条件跳过/构建失败包不计 pass）。需在 G4-04 前用 G0 基线实跑或归档日志核对 2543，并写清分母口径。
- [P2-8 未关闭] 3.5.39-plan.md:40,130 — F04 `noop` 的文档/面板切换说明只写「历史数据不重解释」并写入 `docs/3.5.39-metrics-compat.md`；任务书 §3.3 要求「文档/面板注明切换版本与时间点」。计划明写 `index.html` 无需改前端，但未明确面板或文档中的切换时间点落点。建议在 D5 文档与 T39-06 断言/证据中登记版本切换时间点。

## 已核实

- 任务书 sha256 `9717c95a…`、冻结记录 `PLAN-FREEZE-R0.11.txt` 的 taskbook_commit `20912e4…` / blob `b4b0dfc8…` 与计划引用一致；基线 `v3.5.37^{commit}` = `55aa964…`；当前 HEAD `a126117`。
- `g1/count20.cmd.txt`：source rc=0，`NAMED_RE` 55 成员、54 个 `|`，`T=7300`（`ceil5(20×335+600)`）；`g1/named-38.tsv` 24 行、`g1/named-39.tsv` 27 行，与任务书 §5.1/§5.2 的 24/27 一致。
- 源码锚点回源命中：`registryprivate.go:206`（`RoundTrip`）、`:270`/`:274-277`（realm 解析/拒绝）、`:296-320`（匿名 Bearer）、`:324`（`negKey`）、`:752`（`directBasic`）；`replica.go:851`/`:858-866`/`:897`/`:1043-1047`/`:1071-1075`；`scheduler.go:129-139`/`:137`（Token）、`:142-151`、`:1363-1371`（Hint）、`:1379-1387`（Outcome 常量）、`:1401-1414`（`staleEventMax=256`）、`:1424`/`:1575`（SourceResult 两处调用）；`gateway.go:1159`/`:1215`（SourceCandidates 两处调用）、`:1443`/`:1457`/`:1935`（正文结果，非预检）；`parallel.go:1350`/`:1370`/`:1389`（预检）；`registryrace.go:488`；`fakeip_errors.go:44`；`metrics.go:428`（outcomes 集合）、`:700`（SourceCandidates）、`:1284-1296`（导出）；`api.go:55`/`:278`（guard 挂载）；`crossregistry.go:118`；`runner.go:756-762`；`sources.go:1178`（吞错）。
- `internal/metrics/auth.go` 已存在（计划 §4 L66「修改既有文件」成立）；`internal/gateway/authfail.go`、`bench_stale_test.go`、`bench_oldapi_test.go`、`docs/3.5.39-metrics-compat.md` 尚未创建（属待实施产物）；`docs/evidence/3.5.39/g0/callgraph-39.md` 存在（计划 L6 归属正确）。
- 计划安全/兼容约束与任务书一致：不绕过 `policy.Allows`、两处 negCache 收窄方向（除缺 realm 见 P1-⑦）、不改 RangeCap、旧指标不变、有限枚举、F06 复用 256 环形且 `guard()` + DTO 排除 Token、F04 仅候选不足记 noop、无新增配置键/Schema。

## NOT_VERIFIED

- G4-04 基线顶层测试数 2543 与候选期望 2567（未实跑 `go test -list`，见 P2-7）。
- 3.5.39 的 G0 基线门禁/工具链/文件 blob 证据（`docs/evidence/3.5.39/g0/` 仅有 callgraph/test-inventory/findings，计划 L138/L144 已把补做时点放到 3.5.38 G8 后）。
- 新增测试在计划指定包/文件内的实际编译与运行（仅静态核对，未编译）；F05 `error_code`/`stage` 的运行时行为与 G6 性能影响未采样。
- 生产 realm/allowlist 配置与线上 401 观测（无生产访问，计划已标 NOT_VERIFIED）。
- 3.5.39 G1 冻结产物 `PLAN-FREEZE-3.5.39.txt`、`3.5.39/g1/count20.cmd.txt`（按任务书 §0.4 延后到 3.5.38 G8 后，尚未生成）。
