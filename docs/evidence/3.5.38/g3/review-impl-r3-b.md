VERDICT=CHANGES_REQUIRED
P0=0  P1=1  P2=16
审查人：独立审查 B（3.5.38 G3 第三轮，未参与实施）
绑定 SHA：HEAD = b27f8412c0dcd4a503ae9b78d8f008f8ef1469e2（release/3.5.38；审查范围 v3.5.37..HEAD 的 5 个提交 203815b、39dee54、dac9d90、e3e12c3、b27f841）
基线：v3.5.37^{commit} = 55aa964bef6bdacef2730e6c18cabe5b4a387034
审查依据：任务书 R0.11 §2/§3.1/§3.2/§5.1/§5.2/§6、docs/3.5.38-plan.md（§4 白名单/§7 测试矩阵/§9 回退）、docs/evidence/3.5.38/g3/review-impl-r2-b.md
实测范围：仅 `TMPDIR=/tmp go test ./internal/gateway ./internal/version -run '^TestAuthFail|TestReleaseTarget' -count=1`（gateway ok 0.544s / version ok 0.001s；`-list '^TestAuthFail'` 17 个具名测试 + 1 行 ok = 18 行，与 §5.1 冻结名一致）；未跑全量 go test（G4 范围）。

====================================================================
一、第二轮 P1 清单逐条判定（①..③）
====================================================================

[①→已关闭] 历史提交越白名单 / 混提交 / revert 冲突 — 已关闭（代码与提交图层面）
证据（`git show --stat <sha>` 逐提交，对照 docs/3.5.38-plan.md:64-70 白名单）：
- 203815b → internal/gateway/{authfail.go,registryprivate.go,auth_suppression_test.go} + internal/metrics/auth.go，恰为 C1（4 文件），**不含 gateway.go**；
- 39dee54 → internal/store/sources.go + internal/runner/runner.go + 两个新增测试，恰为 C2（4 文件）；
- dac9d90 → internal/gateway/stale_bench_test.go，恰为 C3（1 文件，`BenchmarkReportOutcomeStalePath`，仅调用基线导出 `ReportOutcome`）；
- e3e12c3 → internal/version/{version.go,release_target_test.go} + main_r4_test.go + scripts/gen_candidate_identity.py，恰为 C4（4 文件）；`version.go:13 const Version = "3.5.38"`；
- b27f841 → 仅 `docs/evidence/3.5.38/**`（19 文件，含 g1/PLAN-FREEZE-G1.txt 追加 1 行 errata），`git show --name-only b27f841 | grep -v '^docs/'` 为空，恰为 C5。
- 提交表无 C1/C4/C5 混提交；上轮 af4e38a/74f0736 的 gateway.go 越权与 errata :23/:25 自相矛盾在当前历史中已不存在（C1 全量改动走 registryprivate.go 惰性初始化，PLAN-FREEZE-G1.txt 仅 25 行、无 addendum 冲突项）。
- 回退独立性实测（scratch 克隆 /opt/data/cache/scratch/rv3b，HEAD=b27f841，`git revert --no-commit`）：b27f841 rc=0、e3e12c3 rc=0、dac9d90 rc=0、39dee54 rc=0、203815b rc=0，无 UU/UD；C4→C1 逆序演练可机械通过 G4-12。
修法：无。

[②→部分关闭，保留 P1] T38-04/05 的 realm 分量与成功 clear、T38-16 的跨 realm 断言 — 未关闭（见 P1-1）
已落实部分（逐行）：
- T38-04（auth_suppression_test.go:164-211）：directBasic 侧改为**精确键相等**断言，`wantB := fmt.Sprintf("%s|basic|registry|%s|pg0|cg1", fb.host, scopeA)`（:181），并在 `:186-189` 以 `k == wantB` 判定；上游 fixture 的 Basic Challenge 为 `Basic realm="registry"`（privateauth_test.go:181），因此 realm 分量被真实钉住——删掉 registryprivate.go:870 的 `basicChallengeRealm(...)` 该断言必红（上轮缺陷已修）。
- T38-05（:223-297）：directBasic 侧同样用精确键 `trb.neg.m[wantBasic]`（:279-285），realm 同样被钉住；并新增 `n.fail(k1); n.clear(k1); if n.blocked(k1)`（:275-281）。
- T38-16（:490-538）：新增 authFailCache 跨 realm 断言——按 `|r=` + `normalizeRealmKey("http://registry.test/token")` 统计条目（:519-527），并以 `authFailMainKey(sk,"https://other.example/token")` 不在表中断言不共享（:533-536）；`AuthRealmDeniedTotal` 首拒 +1 / 抑制命中不双计（:497-518）仍成立，实测 PASS。
未落实部分（即 P1-1）：Bearer/主路径 negKey（registryprivate.go:437）的 realm 分量仍无任何断言；T38-16 完全未触及 `tr.neg`；生产三处 `clear(negKey)`（:464、:529、:893）仍零覆盖。

[③→已关闭（附 P2-14 残留）] T38-14 恒真 — 已关闭
证据：TestAuthFailRangeCapIsolated（:434-466）第一段改为真实候选断言：`g.probeTarget(ctx, &adapter.Plan{}, fetchTarget{u: srv.URL, c: &scheduler.Candidate{ID:1, RangeCap:-1, RangeAt:0}})`（:441），上游 401 + `Bearer realm="http://registry.test/token"`，随后断言 `c.RangeCap == -1 && c.RangeAt == 0`（:443-445）。probeTarget（parallel.go:1331-1377）在非 206 且非 200 的 401 分支不调用 `noteRangeCap`（唯一写入点 parallel.go:1377/:1397 仅 200 与 206 分支），故该断言可被「401 时误写 noteRangeCap(t,0)」的回归证伪，不再恒真。第二段（:447-465）仍为自建无关 source 行 + UPDATE/SELECT 回读，见 P2-14。

====================================================================
二、P0（0 条）
====================================================================
无。未发现越权放行、绕过 policy.Allows/allowlist、凭据落盘、清理失败静默、RangeCap/源健康被 401 污染、下载行为回归；5 提交均在冻结白名单内。

====================================================================
三、P1（1 条）
====================================================================

[P1-1] internal/gateway/auth_suppression_test.go:200-210、:293-298、:519-537 + internal/gateway/registryprivate.go:437、:464-465、:529-530、:893 — negCache 守卫仍不完整：主路径 negKey 的 realm 分量零断言、T38-16 缺 negCache 跨 realm、生产三处 clear 零覆盖 — 证据：① 主路径 `negKey := fmt.Sprintf("%s|%s|%s|%s|pg%d|cg%d", normalizeHostKey(...), mode, normalizeRealmKey(ch.Realm), pathScope, policy.PolicyGen, policy.CredGen)`（registryprivate.go:437）是 Bearer 与 BearerTokenBasic 两条真实路径唯一写键点，而 T38-04 的 Bearer 断言（:203-207）与 T38-05 的 Bearer 断言（:293-298）仍只 `strings.Contains(k, "|bearer_token_basic|") && strings.Contains(k, scope) && strings.Contains(k, "|pg0|cg1")`——把 :437 的 `normalizeRealmKey(ch.Realm)` 删掉（即 3.5.38 的 F02 键收窄核心）全部断言仍通过；directBasic 侧的 realm 已由 :181/:279 精确键钉住，主路径未对齐。② plan §7（docs/3.5.38-plan.md:91）明确要求 T38-16 断言「跨 realm 隔离（authFailCache 与 negCache 两处键均含 realm）」，T38-16（:490-538）只断言 `tr.authFail.m`，全文无 `tr.neg` 引用（`grep -n 'neg' internal/gateway/auth_suppression_test.go` 在 :490 之后无命中）。③ 成功清除：本轮只加了 `newNegCache()` 纯单元断言 `n.clear(k1)`（:275-281），并不经过传输层；若删除 :464、:529 或 :893 的 `t.neg.clear(negKey)`，17 项测试全部仍 PASS（T38-06 只断言 `tr.authFail.len()==0`，不查 neg）——上轮要求的「成功请求后 neg.m 不含旧键」未达成。修法：T38-04/T38-05 的 Bearer 分支改为精确键（`host|bearer_token_basic|<normalizeRealmKey(ch.Realm)>|scope|pg0|cg1`，与 :437 同格式），或补 `tr.neg.blocked(wantNegKey)` 行为断言；T38-16 补 negCache 跨 realm 两条断言（`|r=` 段不同 → 不同键、`blocked` 互不命中）；补一条传输层成功清除断言（先 401 写 neg 键，再以正确凭据成功，断言 `negKeys(tr.neg)` 不含旧键且 `blocked(oldKey)==false`）。

====================================================================
四、P2（16 条：上轮 13 条沿用 + 本轮新增 3 条）
====================================================================
（上轮 P2-1..P2-5 本轮已重读测试文件确认仍成立；P2-6..P2-13 未逐条复测，按上轮结论沿用并在第六节标注。）

[P2-1] auth_suppression_test.go:126-128（T38-01） — `tr.authFail.len()==0` 仍不能区分「未写」与「写了又 clear」 — 未关闭。
[P2-2] :131-144、:299-330、:540-547（T38-02/06/17） — 仍为 `newAuthFailCache()` 纯单元断言，未走传输层验证成功 clear 与 CredGen/PolicyGen 失效 — 未关闭。
[P2-3] :349-361（T38-09/10） — 仍只断言 `preflightStatusIsSourceFailure` 取值，未断言不写抑制表/不写 RangeCap — 未关闭。
[P2-4] :504-506（T38-12） — 「不绕过 allowlist」仍只 `w2.Code == 200 → Fatal`，未断言精确 401 + `auth_backoff`（本轮该测试已补计数与 realm 断言，但未补 header 精确值） — 未关闭。
[P2-5] :408-432（T38-13） — 仍未捕获日志、未对 DB 文件字节级 grep（仅序列化 `ListSources()`），且 `for k, v := range tr.authFail.m` 无锁 — 未关闭。
[P2-6] internal/runner/prune_source_events_test.go:38-52（T38-23） — 仍未断言 `Loop` 每日分支到 `pruneDaily` 的边 — 未关闭（沿用）。
[P2-7] internal/store/source_events_prune_test.go:66-97（T38-22） — 锁竞争仍依赖 SQLite busy_timeout（-count=20 放大），未设 `_busy_timeout=0` 与 SQLITE_BUSY 断言 — 未关闭（沿用）。
[P2-8] internal/gateway/authfail.go:63-118、:128-165 — `idx` 无容量上限/淘汰清理，`fail()` 淘汰 `m` 不删 `idx` — 未关闭（沿用）。
[P2-9] authfail.go:171-186 + registryprivate.go:290-305 — singleflight 成功路径 follower 仍各自发起完整上游认证，与计划 §3.1「等待者复用结果」表述不符（未登记偏差） — 未关闭（沿用）。
[P2-10] internal/metrics/auth.go:101 + authfail.go:180-188 — 生产代码导出测试钩子面（`AuthRealmDeniedTotal`）继续存在，全局可变计数靠差值规避串扰 — 未关闭。
[P2-11] internal/store/source_events_prune_test.go:57-64（T38-20） — 仍用已 Close 的 Store 触发 `sql: database is closed`，未覆盖 DROP TABLE/只读库类错误 — 未关闭（沿用）。
[P2-12] internal/gateway/registryprivate.go:464-465、:529-530 vs :892-895 — 成功清除语义仍不一致：directBasic 用 `authOutcomeSuccess(code)=code<400`，主路径（匿名 Bearer/ModeBasic/BearerToken）仍在 `!=401 && !=403` 时 `clear`，即 404/410/5xx 仍清除抑制，与 :236 注释自述相悖 — 未关闭（本轮复核仍成立）。
[P2-13] internal/gateway/registryprivate.go:240-256 — `basicChallengeRealm` 仍按整串小写后取首个 `realm=`，多 Challenge/转义引号边界处理不完整，缺 realm 时回退常量 "basic" 可能与真实 realm 碰撞 — 未关闭（沿用）。
[P2-14] auth_suppression_test.go:447-465（T38-14 第二段） — DB 侧断言仍恒真：`f.st.AddSource(store.Source{Name:"cap-src",...})` 建的行与请求无关联（`denyRealmPolicy.Resolve` 返回调用方传入的 sourceID，请求路径不读写该行；`registryadapter.New` 无 Store，且 401 分支不调用 `noteRangeCap`），UPDATE 后原样读回对任何实现都成立 — 新增。修法：删除该段，或改为 `SELECT * FROM sources` 全列前后快照比对 + 断言未写 `SourceEvents` 401 中性事件，或让策略 `SourceID` 指向该行。
[P2-15] auth_suppression_test.go:180、:203、:258、:293 — 已有持锁 helper `negKeys`（:213-221）却仍 4 处直接 `range tr.neg.m` / `tr.neg.m[k]` 无锁访问内部 map（顺序执行暂不构成 race，但 `-race` 与并发用例组合脆弱） — 新增。修法：改为 `negKeys(tr.neg)` / 新增 `negHas(n, key) bool` 持锁 helper。
[P2-16] 工作树 `M docs/evidence/3.5.38/g4/g4-04-test.json` — 审查时工作树非干净（G4 后台产物未提交），不影响 5 提交判定，但 G4 归档需在收尾提交/或明确不入库 — 新增。

====================================================================
五、已核实（本机只读实测）
====================================================================
1. HEAD=b27f841；`git log --oneline v3.5.37..HEAD` 含 5 个代码/文档提交 + 前置 G1 docs 提交（4315497..0953080），后者属 G1 计划冻结范围。
2. 5 提交文件集与 plan §4 白名单 C1..C5 逐一精确匹配（见 §一①），无混提交、无越权文件、无 gateway.go 变更。
3. 回退独立性实测（scratch 克隆，逐个 `git revert --no-commit`）：5 个提交 rc=0，无冲突标记。
4. 受限测试集实测 PASS：`TMPDIR=/tmp go test ./internal/gateway ./internal/version -run '^TestAuthFail|TestReleaseTarget' -count=1` → gateway ok 0.544s、version ok 0.001s；`go test ./internal/gateway -list '^TestAuthFail'` 输出 18 行（17 测试 + ok）。
5. T38-04/T38-05 directBasic 精确键断言（:181、:279）已真实钉住 realm 分量（上游 `Basic realm="registry"`，privateauth_test.go:181）；registryprivate.go:870 键格式 `host|basic|realm|scope|pg|cg` 与计划 §3.1 一致。
6. T38-16 已断言 authFailCache 跨 realm 隔离（:519-537）与 `AuthRealmDeniedTotal` 首拒 +1/抑制不双计（:497-518）。
7. T38-14 第一段（:436-446）为真实候选断言，probeTarget 401 分支不调用 noteRangeCap（parallel.go:1331-1377 唯一写入点 :1377/:1397 为 200/206 分支），不再恒真。
8. registryprivate.go 清除点复核：:464、:529 无 `authOutcomeSuccess` 守卫（仅排除 401/403），:892-895 有守卫 → P2-12 成立。
9. version.go:13 = "3.5.38"；C3 benchmark 仅调用基线导出 `ReportOutcome`；b27f841 无非 docs 文件改动。
10. 未发现新增 P0；除 P1-1 外未发现新增 P1。

====================================================================
六、NOT_VERIFIED
====================================================================
- 全量门禁（`go test ./...`、`-race`、`-count=20`、gofmt/vet 全仓、`scripts/check-version.sh`）：G4 范围，本次按约束仅跑受限 `-run` 集。
- 上轮 P2-6..P2-13 未逐条复测（本轮工具预算 12 次调用用尽），仅按 r2 结论沿用；其中 P2-12 已由本轮直接读码复核成立。
- `g4/` 归档（g4-04-test.json 5407 行、named-38/39.tsv、SHA256SUMS、test-only 原件）：G4 阶段产物，未审内容正确性；且 g4-04-test.json 当前工作树为修改态。
- T38-11/T38-22 并发用例在 `-race` 与高负载下稳定性、store 锁竞争耗时：未测（见 P2-7）。
- 生产 realm/allowlist 实际配置与线上 401 观测：无生产访问。
- 上轮 P2-13 `basicChallengeRealm` 解析脆弱性的实际多 Challenge 场景：本轮未构造探针，沿用 r2 结论。
