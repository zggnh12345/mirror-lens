VERDICT=PASS
P0=0  P1=0  P2=16（含 3 条沿用未复测）
审查人：独立审查 B（3.5.38 G3 第四轮，未参与实施）
绑定 SHA：HEAD = 4368718ba025ab79d6e05a22e2b7d9ac4257de13（release/3.5.38；审查范围 v3.5.37..HEAD 的 5 个提交 76f243d、903eef8、134736b、88e3c1e、4368718）
基线：v3.5.37^{commit} = 55aa964bef6bdacef2730e6c18cabe5b4a387034
审查依据：任务书 R0.11 §2/§3.1/§3.2/§5.1/§5.2/§6、docs/3.5.38-plan.md（§3.1/§3.2/§4 白名单/§5 不变量/§7 测试矩阵）、docs/evidence/3.5.38/g3/review-impl-r3-b.md
实测范围：仅 `TMPDIR=/tmp go test ./internal/gateway -run '^TestAuthFail' -count=1` → `ok github.com/zggnh12345/mirror-lens/internal/gateway 1.088s`；`-list '^TestAuthFail'` 输出 17 个具名测试 + 1 行 ok，与 §5.1 冻结名一致。未跑全量/race（G4 范围）。

====================================================================
一、第三轮 B 线 P1 清单逐条判定
====================================================================

[①→已关闭（核心缺陷），残留 3 项转 P2-14/P2-15/P2-16] Bearer negKey 仅 Contains、T38-16 无 tr.neg、clear(negKey) 无覆盖
已关闭部分（逐行）：
- Bearer 主路径键 realm 已被精确钉住：T38-04 `auth_suppression_test.go:201-211` 改为
  `wantT := fmt.Sprintf("%s|bearer_token_basic|%s|%s|pg0|cg1", ft.host, normalizeRealmKey("http://registry.test/token"), scopeT)`（:202）并以 `k == wantT`（:205）经持锁 helper `negKeys`（:226-234）判定；与 `registryprivate.go:437` 键格式 `host|mode|realm|scope|pg|pg|cg` 逐段一致。删掉 :437 的 `normalizeRealmKey(ch.Realm)` 该断言必红（第三轮缺陷已修）。
- 传输层成功清除已覆盖：T38-04 `:212-223` 先制造 401 写入 `wantT`，再推进 `trt.neg.now` 并令上游 `rejectTokens=0` 成功请求，断言 `negKeys(trt.neg)` 不再含 `wantT`（:219-223）；该路径经过 `registryprivate.go:531-534` 的 `t.neg.clear(negKey)`，删除该 clear 必红。
- directBasic 侧保持精确键：T38-04 `:181`、T38-05 `:291` 的 `host|basic|registry|scope|pg0|cg1` 与 `registryprivate.go:874` 一致，realm 分量（上游 `Basic realm="registry"`）被钉住。
- T38-16 已补 `tr.neg` 引用：`auth_suppression_test.go:538-541` 断言 realm 白名单拒绝路径不写 negCache（`negKeys(tr.neg)` 长度 0），与 `registryprivate.go:366-370` 拒绝分支只 `af.fail` 不碰 `t.neg` 一致。
残留（已降级为测试补全类 P2，不构成当前行为缺陷）：
- `registryprivate.go:464-467`（ModeBasic 分支）与 `:896-899`（directBasic）的 `neg.clear` 仍无传输层覆盖（见 P2-15）；
- T38-16 未构造两个 realm 的 negCache 隔离断言（plan §7 字面要求；见 P2-16），但键含 realm 已由 T38-04/05 精确键钉住，跨 realm 不共享由 map 精确查找结构保证；
- `authFail.m` 多处无锁读（见 P2-12）。

====================================================================
二、P0（0 条）
====================================================================
无。未发现越权放行、绕过 policy.Allows/allowlist、凭据/Token 入键或落盘、清理失败静默、RangeCap/源健康被 401 污染、下载行为回归。

====================================================================
三、P1（0 条）
====================================================================
无新增或遗留 P1。第三轮唯一 P1-1 的核心回归捕获能力（主路径键含 realm、传输层 clear）已落实。

====================================================================
四、P2（16 条）
====================================================================

上轮 P2 状态（P2-1..P2-16 编号沿用 r3-b）：
[P2-1] auth_suppression_test.go:126-130（T38-01） — 未关闭 — 仍仅 `tr.authFail.len()==0`，无法区分「未写」与「写了又 clear」。
[P2-2] auth_suppression_test.go:133-144、:331-349、:551-559（T38-02/06/17） — 未关闭 — T38-02/17 仍为 `newAuthFailCache()` 纯单元断言，未走传输层验证成功 clear 与 PolicyGen/CredGen 失效；T38-06 仅成功路径。
[P2-3] auth_suppression_test.go:368-380（T38-09/10） — 未关闭 — 仍只断言 `preflightStatusIsSourceFailure` 取值，未断言不写抑制表/不写 RangeCap。
[P2-4] auth_suppression_test.go:507-510（T38-12） — 未关闭 — 仍仅 `w2.Code == 200 → Fatal`，未断言精确 401 + `X-ML-Auth-Error: auth_backoff`。
[P2-5] auth_suppression_test.go:427-451（T38-13） — 未关闭 — 未捕获日志、未对 DB 文件字节级 grep（仅序列化 `ListSources()`），且 :435 无锁遍历 `tr.authFail.m`。
[P2-6] internal/runner/prune_source_events_test.go:38-52（T38-23） — 未关闭（沿用） — 未断言 `Loop` 每日分支到 `pruneDaily` 的边；本轮未复测。
[P2-7] internal/store/source_events_prune_test.go:66-97（T38-22） — 未关闭（沿用） — 锁竞争依赖 busy_timeout，未设 `_busy_timeout=0`/SQLITE_BUSY 断言；本轮未复测。
[P2-8] internal/gateway/authfail.go:102-106、:120-137 — 未关闭 — `fail()` 过期清理与容量淘汰只删 `c.m`，不删 `c.idx` 中对应 realm；`idx` 无独立容量上限，仅在 `suppressed()` 查询该 scope 时惰性清理。
[P2-9] internal/gateway/authfail.go:154-166 + registryprivate.go:322-334 — 未关闭 — singleflight 跟随者等待后若未被抑制仍各自发起完整匿名上游请求，与计划 §3.1「等待者复用结果」表述不符（未登记偏差）。
[P2-10] internal/metrics/auth.go:101、:129 — 未关闭 — 生产代码保留 `AuthRealmDeniedTotal()`/`AuthFailSuppressedCounts()` 测试钩子，测试靠全局差值规避串扰。
[P2-11] internal/store/source_events_prune_test.go:57-64（T38-20） — 未关闭（沿用） — 仍用已 Close 的 Store 触发 `sql: database is closed`；本轮未复测。
[P2-12→已关闭] registryprivate.go:464-467、:531-534、:896-899 — 已关闭 — 三处清除均已改为 `if authOutcomeSuccess(out.StatusCode)`（:237 `code < 400`），404/410/5xx 不再清除，语义一致。
[P2-13] internal/gateway/registryprivate.go:240-256 — 未关闭 — `basicChallengeRealm` 仍整串小写后取首个 `realm=`，多 Challenge/转义引号边界不完整，缺失时回退常量 `"basic"`。
[P2-14→已关闭] auth_suppression_test.go:453-466（T38-14） — 已关闭 — 恒真的 DB 第二段已删除；现仅保留真实候选 `probeTarget` 断言（`RangeCap==-1 && RangeAt==0`，:461-465）。
[P2-15→已关闭（neg 侧）] auth_suppression_test.go:183、:204、:293、:308 — 已关闭 — 全部改用持锁 `negKeys`（:226-234），不再无锁读 `tr.neg.m`。
[P2-16] 工作树 `?? docs/evidence/3.5.38/g4/` — 未关闭 — 审查时工作树存在未跟踪 G4 目录（上轮为 M 状态 g4-04-test.json），不影响 5 提交判定，但归档归属需明确。

本轮新增/残留：
[P2-12] auth_suppression_test.go:480、:523、:535、:546（另 :435 见 P2-5） — 新发现 — 持锁 helper 仅覆盖 `negCache`，`tr.authFail.m` 仍 5 处直接无锁读/遍历（`:435/:480/:523/:535/:546`），与并发用例组合在 `-race` 下脆弱 — 修法：新增持锁 `authFailKeys`/`authFailHas` helper。
[P2-15] internal/gateway/registryprivate.go:464-467、:896-899 + auth_suppression_test.go:164-224、:284-315 — 新发现（①残留） — 主路径 `:531-534` 的 clear 已由 T38-04 :212-223 覆盖，但 ModeBasic 分支（:464-467）与 directBasic（:896-899）的成功清除仍无传输层断言；删除这两处 `t.neg.clear(negKey)` 现有 17 项测试全 PASS — 修法：directBasic/ModeBasic 各补一条「先 401 写键、后正确凭据 200、断言 `negKeys` 不含旧键」断言。
[P2-16] auth_suppression_test.go:518-548（T38-16） — 新发现（①残留） — plan §7 要求 T38-16 断言 negCache 跨 realm 隔离；现仅 :538-541 断言拒绝路径不写 negCache，未构造两个 realm 的键/`blocked` 互斥断言 — 修法：按 `authFailMainKey` 风格构造两个 `host|mode|realm|scope|pg|cg` 键，断言不同 realm 键不相等且 `neg.blocked` 互不命中。

====================================================================
五、已核实（本机只读实测）
====================================================================
1. HEAD=4368718ba025ab79d6e05a22e2b7d9ac4257de13；`git status --porcelain` 仅 `?? docs/evidence/3.5.38/g4/`，5 个代码提交工作树干净。
2. 5 提交文件集与 plan §4 白名单 C1..C5 精确匹配：76f243d=C1（authfail.go/registryprivate.go/auth_suppression_test.go/metrics/auth.go 4 文件）；903eef8=C2（sources.go/runner.go + 2 测试 4 文件）；134736b=C3（stale_bench_test.go 1 文件）；88e3c1e=C4（version.go/release_target_test.go/main_r4_test.go/gen_candidate_identity.py 4 文件）；4368718=C5（9 个 `docs/evidence/3.5.38/**` 文件，docs-only）。无越权文件、无混提交。
3. 受限测试集实测 PASS：`-run '^TestAuthFail' -count=1` → gateway ok 1.088s；`-list '^TestAuthFail'` 17 个具名测试，与任务书 §5.1 冻结名一致（T38-01..17）。
4. `registryprivate.go:437` 主路径 negKey = `host|mode|normalizeRealmKey(ch.Realm)|pathScope|pg|pg|cg`，与 T38-04 :202 精确键格式一致；`:874` directBasic negKey 含 `basicChallengeRealm(...)`，与 :181/:291 精确键一致。
5. 清除点：`:464`、`:531`、`:896` 均为 `authOutcomeSuccess(code)`（:237 `code < 400`），404/410/5xx 不清除（P2-12 已关闭）。
6. `authfail.go:61-91` `suppressed` 查 scopeIdx 逐 realm 查主键、过期条目顺手删除；`:94-138` `fail` 指数退避 30s→5m、cap=256 淘汰最早到期；`:141-151` `clear` 清 scope 下全部 realm；`:154-178` singleflight enter/leave。
7. `registryprivate.go:318-334` 抑制检查在匿名上游请求之前，命中返回 401 `auth_backoff` 并计 `AuthFailSuppressed("realm_denied")`；`:366-370` `policy.Allows` 失败才 `af.fail` + `AuthRealmDenied()`，不写 `t.neg`。
8. T38-14（:453-466）为真实候选断言，probeTarget 401 分支不写 RangeCap；恒真 DB 段已删（P2-14 已关闭）。
9. `negCache` 键空间与 `authFailCache` 独立；键不含原始凭据/Token（`authFailEntry` 仅 realm/until/failures）。

====================================================================
六、NOT_VERIFIED
====================================================================
- 全量门禁（`go test ./...`、`-race`、`-count=20`、gofmt/vet、`scripts/check-version.sh`）：G4 范围，本次按约束仅跑 `-run '^TestAuthFail'`。
- C2（F03：`sources.go`/`runner.go` 及 T38-18..T38-24 测试内容）本轮未逐行复读，仅核对提交文件集与白名单一致；P2-6/P2-7/P2-11 沿用 r3-b 结论。
- C4（版本常量/身份断言）与 C3 benchmark 内容未逐行复读，仅核对文件集与提交统计。
- 上轮 P2-13 `basicChallengeRealm` 多 Challenge 场景未构造探针。
- 生产 realm/allowlist 配置与线上 401 观测：无生产访问。
- `g4/` 目录内容正确性与归档归属未审。
