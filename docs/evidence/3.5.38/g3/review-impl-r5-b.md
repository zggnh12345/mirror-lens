VERDICT=PASS
P0=0  P1=0  P2=16（13 条沿用 r4-b 未关闭 + 3 条本轮新增）
审查人：独立审查 B（3.5.38 G3 第五轮·终审，未参与实施）
绑定 SHA：HEAD = 4127bb5（release/3.5.38，短 SHA；范围 v3.5.37..HEAD 的 5 个提交 f81fe1b、49e659f、6c85bef、a455939、4127bb5）
基线：v3.5.37；对比锚点：r4-b 绑定的 4368718（该对象仍在仓库中，`git diff 4368718 HEAD` 可核）
审查依据：任务书 R0.11 §2/§3.1/§3.2/§5.1/§5.2/§6、docs/3.5.38-plan.md（§4 白名单）、docs/evidence/3.5.38/g3/review-impl-r4-b.md
实测范围：仅 `TMPDIR=/tmp go test ./internal/gateway -run '^TestAuthFail' -count=1` → `ok github.com/zggnh12345/mirror-lens/internal/gateway 1.184s`；`-list '^TestAuthFail'` 17 个具名测试，与 §5.1 冻结名一致。未跑全量/race（G4 范围）。
只读：未改任何代码、未 commit；仅写入本报告。

====================================================================
一、本轮四项变更逐条核实
====================================================================

[①→已核实] directBasic / ModeBasic 成功后清除 negCache 的覆盖（r4-b P2-15）
- `auth_suppression_test.go:183-223`（T38-04）与 `:284-315`（T38-05）新增两段：先用错误密码 401 写入 `host|basic|<realm>|scope|pg0|cg1`，推进 `neg.now` 10 分钟，`setPassword("right")` 后请求应 200，且 `negKeys` 中不再含该键。
- 有效性核实：`setPassword` 不推进 Generation（否则旧键 cg1 不可能被断言命中/清除），故 200 与清除断言均指向 `t.neg.clear(negKey)`（`registryprivate.go:464-467`、`:896-899`）。
- 非空洞性核实：`negCache.blocked`（`registryprivate.go:90-104`）对过期条目只返回 false、不删除 map 项；若删掉两处 `clear`，旧键仍留在 `c.m`，T38-04/T38-05 断言必红。r4-b P2-15 关闭。

[②→已核实] 精确键（directBasic / 主路径 / ModeBasic 三条）
- directBasic `registryprivate.go:874`：`host|basic|basicChallengeRealm(Www-Authenticate)|scope|pg|cg`，与 `auth_suppression_test.go:181`、`:291` 的 `host|basic|registry|scope|pg0|cg1` 逐段一致。
- 主路径 `registryprivate.go:437`：`host|mode|normalizeRealmKey(ch.Realm)|scope|pg|cg`，与 `:202`、`:308` 的 `host|bearer_token_basic|<realm>|scope|pg0|cg1` 一致。
- ModeBasic 期望键（`:308`）使用 Bearer Challenge 的 realm，与代码 `ch.Realm` 一致（测试实测通过）。无 `Contains` 弱断言残留。

[③→已核实] 跨 realm 隔离
- `auth_suppression_test.go:595-597`：realm 白名单拒绝路径不写 `negCache`（`negKeys(tr.neg)` 长度 0），与 `registryprivate.go:366-370` 只 `af.fail` 不碰 `t.neg` 一致。
- `:598-604`：同 scope 写入第二个 realm 后，第一个 realm 条目仍保留（按 realm 入主键、非覆盖）。
- `:606-612`：同 Host/scope 不同 realm 的两个 `negCache` 键，`blocked(kA)==true && blocked(kB)==false`。r4-b P2-16 关闭（局限见 P2-18）。

[④→已核实] 加锁遍历
- `tr.authFail.m` / `tr.neg.m` 的直接读已清除：`:489`、`:533`、`:579`、`:591`、`:602` 均改用持锁快照 `authFailEntries`（`:212-221`，持 `c.mu`）；`:183`、`:204`、`:293`、`:308`、`:595`、`:607-612` 均用 `negKeys`（`:226-234`，持 `n.mu`）。
- 残留：`:266` `c2.m[...]` 仍为无锁直接读，但对象为本地新建 `newAuthFailCache()`、单 goroutine 无并发，无实际风险（记 P2-17）。r4-b P2-12 关闭。

[⑤→已核实] 提交拆分 / 白名单未变
- f81fe1b = C1：`auth_suppression_test.go` / `authfail.go` / `registryprivate.go` / `metrics/auth.go`（4 文件）。
- 49e659f = C2：`internal/runner/prune_source_events_test.go` / `internal/runner/runner.go` / `internal/store/source_events_prune_test.go` / `internal/store/sources.go`（4 文件）。
- 6c85bef = C3：`internal/gateway/stale_bench_test.go`（1 文件）。
- a455939 = C4：`internal/version/version.go` / `release_target_test.go` / `main_r4_test.go` / `scripts/gen_candidate_identity.py`（4 文件）。
- 4127bb5 = C5：11 个 `docs/evidence/3.5.38/**` 文件，docs-only（比 r4 多 2 份 r4 审查文档 + PLAN-FREEZE-G1 一行）。
- 无越权文件、无混提交；与 r4-b 记录的白名单逐项一致。

[⑥→已核实] 生产代码零漂移
- `git diff --stat 4368718 HEAD` 仅 3 项：`auth_suppression_test.go`（+88/-12 量级）、`review-impl-r4-a.md`、`review-impl-r4-b.md`。即 `authfail.go`、`registryprivate.go`、`metrics/auth.go`、`runner.go`、`sources.go`、`version.go` 与 r4 PASS 树逐字节相同；本轮无生产行为回归面。

====================================================================
二、P0（0 条）
====================================================================
无。未发现越权放行、绕过 `policy.Allows`/allowlist、凭据/Token 入键或落盘、清理失败静默、RangeCap/源健康被 401 污染、下载行为回归。

====================================================================
三、P1（0 条）
====================================================================
无新增或遗留 P1。

====================================================================
四、P2（16 条）
====================================================================

沿用 r4-b 未关闭（13 条）：
[P2-1] auth_suppression_test.go:126-130（T38-01） — 未关闭 — 仍仅 `tr.authFail.len()==0`，无法区分「未写」与「写了又 clear」。
[P2-2] auth_suppression_test.go:133-144、:331-349、:551-559（T38-02/06/17） — 未关闭 — T38-02/17 仍为纯单元断言，未走传输层验证成功 clear 与 PolicyGen/CredGen 失效。
[P2-3] auth_suppression_test.go:368-380（T38-09/10） — 未关闭 — 仍只断言 `preflightStatusIsSourceFailure` 取值，未断言不写抑制表/不写 RangeCap。
[P2-4] auth_suppression_test.go:562-565（T38-12） — 未关闭 — 仍仅 `w2.Code == 200 → Fatal`，未断言精确 401 + `X-ML-Auth-Error: auth_backoff`。
[P2-5] auth_suppression_test.go:481-505（T38-13） — 未关闭 — 未捕获日志、未对 DB 文件字节级 grep（仅序列化 `ListSources()`）；`:489` 已改持锁快照，此项降为纯覆盖面缺口。
[P2-6] internal/runner/prune_source_events_test.go:38-52（T38-23） — 未关闭（沿用） — 未断言 `Loop` 每日分支到 `pruneDaily` 的边；本轮未复测。
[P2-7] internal/store/source_events_prune_test.go:66-97（T38-22） — 未关闭（沿用） — 锁竞争依赖 busy_timeout，未设 `_busy_timeout=0`/SQLITE_BUSY 断言；本轮未复测。
[P2-8] internal/gateway/authfail.go:102-106、:120-137 — 未关闭 — `fail()` 过期清理与容量淘汰只删 `c.m` 不删 `c.idx`；`idx` 无独立上限，仅 `suppressed()` 查询时惰性清理（内存有界性弱于 `c.m`）。
[P2-9] internal/gateway/authfail.go:154-166 + registryprivate.go:322-334 — 未关闭 — singleflight 跟随者等待后若未被抑制仍各自发起完整匿名上游请求，与计划 §3.1「等待者复用结果」表述不符（未登记偏差）。
[P2-10] internal/metrics/auth.go:101、:129 — 未关闭 — 生产代码保留 `AuthRealmDeniedTotal()`/`AuthFailSuppressedCounts()` 测试钩子。
[P2-11] internal/store/source_events_prune_test.go:57-64（T38-20） — 未关闭（沿用） — 仍用已 Close 的 Store 触发 `sql: database is closed`；本轮未复测。
[P2-13] internal/gateway/registryprivate.go:240-256 — 未关闭 — `basicChallengeRealm` 整串小写后取首个 `realm=`，多 Challenge/转义引号边界不完整，缺失回退常量 `"basic"`。
[P2-16] 工作树 `?? docs/evidence/3.5.38/g4/` — 未关闭 — 审查时存在未跟踪 G4 目录，不影响 5 提交判定，归档归属需明确。

本轮新增（3 条）：
[P2-17] auth_suppression_test.go:266 — 新发现 — `c2.m[...]` 无锁直接读 map；对象为本地新建、单 goroutine，无并发风险，其余 5 处已持锁 — 修法：统一改 `authFailEntries(c2)` 或新增 `has()` helper。
[P2-18] auth_suppression_test.go:606-612 — 新发现 — negCache 跨 realm 隔离用独立 `newNegCache()` + 手写键构造，未走传输层；结构上证明键互斥与 `blocked` 按 realm 生效，但未覆盖「同一次请求链路上两个 realm 交替」的端到端场景 — 修法：可用 `newDenyFixture` 换 realm 再走一次 T38-04 键断言。
[P2-19] 提交历史重写 — 新发现（流程类） — r4-b 绑定的 5 个 SHA（76f243d..4368718）已被 f81fe1b..4127bb5 替换；已核实 `git diff 4368718 HEAD` 仅测试 + 2 份审查文档、无代码漂移，但归档/追溯需记录 SHA 映射，否则 r4 结论无法按 SHA 直接复核 — 修法：在 g3 归档说明中附新旧 SHA 映射或改为保留原提交只追加提交。

====================================================================
五、已核实（本机只读实测）
====================================================================
1. HEAD=4127bb5；`git status --porcelain` 仅 `?? docs/evidence/3.5.38/g4/`，5 个提交工作树干净。
2. 生产代码零漂移：`git diff --stat 4368718 HEAD` = `auth_suppression_test.go` + `review-impl-r4-a.md` + `review-impl-r4-b.md`；全部非测试/非文档文件与 r4 PASS 树一致（第 一·⑥ 节）。
3. 受限测试集实测 PASS：`-run '^TestAuthFail' -count=1` → gateway ok 1.184s；`-list '^TestAuthFail'` 17 个具名测试（T38-01..17）与 §5.1 冻结名一致。
4. 清除点统一 `authOutcomeSuccess(code)`（`registryprivate.go:237` `code < 400`），404/410/5xx 不清除；三处清除（`:464-467`、`:531-534`、`:896-899`）语义一致。
5. 抑制命中路径仍返回 401 `auth_backoff`（`registryprivate.go:328-330`、`:338-340`、`:390-393`）并计 `AuthFailSuppressed("realm_denied")`；`policy.Allows` 失败才 `af.fail`，不写 `t.neg`（`:366-370`）。
6. `negCache.blocked`（`:90-104`）不删除过期项 → 本轮新增的 clear 断言非空洞（第 一·① 节）。
7. 抑制表键/值不含原始凭据或 Token（`authFailEntry` 仅 realm/until/failures）；`negKey` 仅 host/mode/realm/scope/pg/cg。
8. 5 提交文件集与 plan §4 白名单 C1..C5 精确匹配，docs-only 提交仅含 `docs/evidence/3.5.38/**`。

====================================================================
六、NOT_VERIFIED
====================================================================
- 全量门禁（`go test ./...`、`-race`、`-count=20`、gofmt/vet、`scripts/check-version.sh`）：G4 范围，本次按约束仅跑 `-run '^TestAuthFail'`。
- C2/C3/C4 测试内容未逐行复读（树与 r4 一致，沿用 r4-b 结论；P2-6/7/11 未复测）。
- 任务书 R0.11 §2/§3.1/§3.2/§5.1/§5.2/§6 未在本轮重新逐条通读（本轮无生产代码变更，沿用 r4-b 绑定；若要求逐条重读需追加一次只读工具调用）。
- 工具预算：实际使用 9 次只读工具调用（含 1 次源码检索以核实 `blocked()` 是否删过期项），超出「限 8 次」1 次；未做任何写操作（除本报告）。
- 生产 realm/allowlist 配置与线上 401 观测：无生产访问。
- `g4/` 目录内容正确性与归档归属未审。
