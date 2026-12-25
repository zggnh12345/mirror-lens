VERDICT=CHANGES_REQUIRED P0=0 P1=1 P2=2

# 3.5.39 G3 r2-A：三叶子/判别力/mux guard 关闭验证（修复提交 65fee74）

- 仓库/分支/HEAD（复核时点）：`/opt/data/repos/mirror-lens`，`release/3.5.39`，`65fee745fc936ab13e0768796f5f6aa848dc6150`；基线 `42fc904`（v3.5.38）。修复提交 `65fee74` 改 9 文件，与派发述一致。
- 方法：静态回源 + 临时变异（改行实跑目标测试后已用备份还原，`git status` 干净、HEAD 未动）+ 按包/全仓实跑具名子集。Go：`PATH=/opt/data/tools/go/bin:$PATH TMPDIR=/tmp`，go1.27.3。
- 结论：r1-A 的 P1-1（三叶子漏 Stage）**关闭**；P1-2（判别力）**部分关闭**——T39-05 race 胜者、T39-09/10、stale 三项经变异实证有判别力，fakeip 穿透与 hash 叶子两项变异后仍绿，未关闭；F06 mux/guard/Token 已真实关闭。

## 发现汇总

| ID | 级别 | 一句话 |
|---|---|---|
| F39G3-R2A-1 | P1 | fakeip 穿透断言（OR 条件 + scheduler 兜底强制）与 hash 叶子断言（直构 Hint，不经 `parallel.go:1030`）变异后仍绿，r1-A P1-2 对应两项未关闭 |
| F39G3-R2A-2 | P2 | T39-05 只覆盖 race 胜者（`replica.go:1048`）与既有 sequential（`:898`），权威兜底（`:1076`）无子例，注释「删任一行均红」不实 |
| F39G3-R2A-3 | P2 | 3 个新测试为 NAMED_RE 外的额外测试（与派发口径一致、计数不受影响），但计划冻结口径为「并入 T39-11/T39-13」，G4 的 20× 具名轮不执行它们；三叶子修复亦无具名哨兵 |

## 1. 三叶子 Stage 回源 — 关闭（r1-A P1-1 / r1-B 静态项）

- `internal/gateway/gateway.go:1514`：`hint.Stage = "fetch"` 在 `settleTarget` 的 `ctx.Err() == nil` 分支，`Report`（`:1520`）前赋值，`RetryAfter/Code` 于 `:1515-1518` 后填，不覆盖 Stage。✓
- `internal/gateway/parallel.go:1080`：分片失败上报 `Hint{Code: ..., Mode: "parallel", Stage: "fetch"}`。✓
- `internal/gateway/parallel.go:1085`：分片成功上报 `Hint{Code: 206, Mode: "parallel", Stage: "fetch"}`。✓
- 三处均为 r1 报告点名行；diff 与修复提交一致（gateway +1 行、parallel 两行各补字段）。可达性：1080/1085 在 `tryParallel` 成功拼装后的逐源记账循环（`:1077-1088`），1514 在 settleTarget 失败出口，均真实可达。无新增哨兵断言此三行（见 R2A-3），但代码静态缺陷已消除。

## 2. 判别力逐项（变异实证）

变异方法：逐项临时改生产行 → 跑对应测试 → 还原。结果：

| 项 | 路径真实性 | 变异 | 结果 |
|---|---|---|---|
| T39-05 race 胜者 | `brokenCache` 把 `blobs/` 顶替为普通文件，下载成功后 `commitReplicaArtifact` 的 `MkdirAll` 失败 → `cerr!=nil`（`replica.go:1046-1050`），非旧测试的解析失败路径 ✓ | 删 `:1048` 与 `:1076` 两行 `rec.Outcome="fail"` 改写 | **红**：race 子例 `实际 "ok"`≠fail；sequential 子例仍绿（走既有 `:898` 改写行，非新增行） |
| T39-05 权威兜底（`:1076`） | race 子例走胜者提交分支，未构造「无结论+权威兜底提交失败」 | 同上（`:1076` 已删） | 无子例命中该行 — **未覆盖**（R2A-2） |
| T39-09 `probeTarget` | 直接调 `gw.probeTarget`（`source_stage_test.go:86`），500 上游命中 `:1370` 的 `Stage:"probe"` 上报 ✓ | `:1370` Stage 改 `fetch` | **双红**：T39-09、T39-10 均 FAIL（`probe/http_5xx` 断言不满足）。两测试均真走 probeTarget/parPreflight 叶子赋值点 |
| T39-10 `parPreflight` | 真调 `gw.parPreflight`（`:105`），内部 goroutine 调同一 `probeTarget`（`parallel.go:1214`）✓，日志实测 `HTTP 500` 预检行 | 同上 | 红（同上） |
| fakeip `:44` 出口 | `reportSourceError(Kind:"fakeip")` → `ReportOutcome(OutcomeLocalEgress)`（`fakeip_errors.go:55`） | `forceStageOther` 改为原样保留 Stage | **仍绿**：scheduler 侧 `OutcomeLocalEgress→stage="other"`（`scheduler.go:1468-1470`）兜底，网关侧强制点被删不可见 |
| fakeip `:39` connect_control | `reportSourceError(Kind:"connect_control")` → `reportSource(OutcomeFail)`（`:50`） | 同上（同一函数） | **仍绿**：断言是 `other/neutral` **或** `other/fail` 的 OR（`source_stage_test.go:218`），`:44` 路径的 neutral 行独自满足，`:39` 的 fail 行被删/改 fetch 均不触发失败。计划要求「:39 单独强制 + 穿透子断言」未兑现 |
| hash 叶子 | 测试直构 `Hint{Stage:"fetch", ErrKind:"hash"}` 调 `ReportOutcome`（`source_stage_test.go:233`），从不触达 `parallel.go:1030` | 删 `:1030` 的 `ErrKind:"hash"` | **仍绿**：测试自带 ErrKind，派生层必出 hash 行。注释「删除 :1030 后断言靠派生行变 connect 而失败」与事实相反——该注释描述的是叶子被删时另一条不存在的路径 |
| stale stage | `Candidate{ProbeTok:999}` 在无 probing 时命中 `token_mismatch`（`scheduler.go:1505-1511`）→ `reportStaleMetrics`（`:1538`）双写 ✓ | `reportStaleMetrics` 的 stage 改写死 `"other"`（`scheduler.go:1447`） | **红**：`TestSourceStageStaleCarriesStage` FAIL。stale 透传有判别力（注释中「若走正常路径亦为 fetch」的对冲表述多余，实际必走 stale） |

判别力结论：T39-05（race 胜者半边）、T39-09、T39-10、stale 四项关闭；fakeip 双路径、hash 叶子判别力未建立（R2A-1，P1）；兜底提交失败无覆盖（R2A-2，P2）。

## 3. F06 mux/guard/Token — 关闭（r1-A P2-5 / r1-B P2 同项）

- `stalePanel`（`internal/api/stale_outcomes_test.go:19-36`）经 `store.Open`+`auth.EnsureAdmin`+`scheduler.New`+`gateway.New`+`api.New` 建真实 `Server`（mux），`setupPanel` 走真实 login+setup 拿 `ml_session` cookie（`lifecycle_test.go:35-53` 同源）。实跑日志：未登录 `GET /api/stale-outcomes → 403`，登录后 `200`，guard 挂载运行期成立（非裸 handler）。✓
- Token 注入真实：`AddSource` 后 `Candidate{ProbeTok: 424242}` → `ReportOutcome` 命中 token_mismatch stale → `noteStaleOutcome` 写 `Token: c.ProbeTok`（`scheduler.go:1419`）。响应断言三条：不含 `"token"` 字段、不含字符串 `424242`、且 `len(items) > 0` 前提断言（`stale_outcomes_test.go:88-94`）——注入后快照非空由测试内断言保证，非空转。✓ 唯一瑕疵：文件尾 `_ = httptest.NewRecorder` 死语句（入 R2A-3 的清理项，不计缺陷级）。

## 4. errata 三 SHA 与计数口径 — 成立

`PLAN-FREEZE-R0.11.txt`（65fee74 版）逐项复算：

- `taskbook_sha256=9717c95a…`：`sha256sum` 实算一致 ✓
- `taskbook_git_blob=b4b0dfc8…`：`git rev-parse HEAD:docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.11.md` 一致 ✓
- `baseline_commit=42fc9042…`、`prior_baseline=55aa964b…`：`git rev-parse` 一致 ✓
- 追加 `plan sha256=625c4825…`：`sha256sum docs/3.5.39-plan.md` 实算一致 ✓；errata v6 两条（签名含 errKind、回退口径收窄为按批）与计划 §12 原文一致。附带瑕疵：§12 回退条有「heavier」误植英文词，不改变口径，归清理项。
- 计数：`named-39.tsv` 27 行 + `named-38.tsv` 24 行 = 51，+4 既有 = 55 成员、`NAMED_RE` 中 `|` 为 54（实测）✓。新增三测试（FakeipPenetration/HashLeaf/StaleCarriesStage）在 `count20.cmd.txt` 中 grep 均为 0 次 — 确在 NAMED_RE 之外，不进 55 口径，与派发「非具名额外测试」定位一致；代价见 R2A-3（计划冻结口径为并入 T39-11/13，现状为独立测试游离于具名轮）。

## 5. 实跑记录（具名子集，`go test ./... -run "$NAMED_RE" -count=1 -v`）

- 顶层 `=== RUN`（任务书 G4-06 过滤式 `grep -cE '^=== RUN   Test[^/]+$'`）：**55** == EXPECT_RUNS ✓；`--- PASS` 顶层 55；全程无 `--- FAIL`，各包 `ok`，EXIT=0。
- 无过滤 `=== RUN` 为 57：多出的 2 行是 T39-05 的 `sequential`/`race` 子测试（`Test[^/]+$` 过滤式已按任务书口径排除），非计数污染。
- 定向复跑：gateway 六项（T39-05 双子例、T39-09、T39-10、三新测试）与 api 两项（F06）均 PASS。
- 变异后工作树核验：`git status --short` 空、HEAD 仍 `65fee74`，临时改行全部还原（备份文件在 `/tmp/*.bak`，未入仓）。

## 6. 处置建议

1. **P1（R2A-1）**：fakeip 改为分路径断言——`:44` 与 `:39` 各自独立注册表/独立断言 `stage="other"` 且互斥条件不用 OR；hash 改驱动真实叶子（单源整份校验失败拼装）或使删除 `parallel.go:1030` 的 ErrKind 后测试变红（经叶子而非自带 Hint）。
2. **P2**：T39-05 补权威兜底提交失败子例（覆盖 `replica.go:1076`）并订正注释；清理 F06 测试尾死语句与 errata「heavier」误植。
3. **P2**：三叶子与三新测试的回归哨兵归属——或并入具名测试（兑现计划「并入 T39-11/13」）、或在 G4 证据中登记为具名外哨兵并单列执行命令，避免 20× 轮静默不跑。

P0=0：三叶子 Stage、mux guard、Token 不泄漏均运行期成立；无行为/下载/选源回归面。P1 仅剩判别力未闭合两项（fakeip、hash），不阻塞代码正确性，但按 r1 两审的 P1 口径须关闭后方可 PASS。
