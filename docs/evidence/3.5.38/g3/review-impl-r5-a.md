VERDICT=PASS
P0=0  P1=0  P2=5（沿用 r4 测试深度项，不阻断）

审查人：独立审查 A（3.5.38 G3 第五轮·终审，未参与实施）
绑定 SHA：HEAD = 4127bb5（release/3.5.38；审查范围 v3.5.37..HEAD 的 5 个提交 f81fe1b C1、49e659f C2、6c85bef C3、a455939 C4、4127bb5 C5 docs-only）
基线：v3.5.37^{commit} = 55aa964bef6bdacef2730e6c18cabe5b4a387034
审查依据：任务书 R0.11 §2/§3.1/§3.2/§5.1/§5.2/§6、docs/3.5.38-plan.md（§3.1/§4/§7/§9）、docs/evidence/3.5.38/g3/review-impl-r4-a.md
实测范围：`TMPDIR=/tmp go test ./internal/gateway -run '^TestAuthFail' -count=1 -v` → 17 个 TestAuthFail 全 PASS（gateway ok 1.008s）；未跑全量 go test（G4 主控范围），未跑 -race。
相对 r4 变化：r4 绑定 4368718（历史重写后 SHA 变更，同为 5 主题）；生产代码 registryprivate.go 关键行（:429、:465、:532、:897）与 r4 审查状态一致，本轮实质改动集中在 `internal/gateway/auth_suppression_test.go`（623 行，r4 为 559 行）及 C5 证据归档。

====================================================================
一、r4 A 线清单逐条判定（① P1 + P2 三项）
====================================================================

[①→已关闭] P1-1 negCache 成功清除的传输层覆盖（directBasic 与 ModeBasic 主路径）
位置：internal/gateway/auth_suppression_test.go:330-340（directBasic）、:341-369（ModeBasic 主路径）；对应生产 internal/gateway/registryprivate.go:896-899、:464-467、:531-534。
结论：已关闭。三条路径的 `neg.clear(negKey)` 均有「先 401 写键 → 推进 neg.now 越过 TTL → 正确凭据请求 200 → 断言键已移除」的传输层断言。
证据：
- directBasic：T38-05 段（auth_suppression_test.go:298-340）以 wrong 密码首次请求，精确键 `wantBasic = host|basic|registry|scope|pg0|cg1`（:304，与 registryprivate.go:874 格式一致）在 negKeys 中存在（:305-313）；:331 前推 `trb.neg.now` 10 分钟，:332 `fb.creds.setPassword("right")`，:333-335 断言 200，:336-339 断言 `wantBasic` 不在 `negKeys(trb.neg)`。删除 registryprivate.go:897 该断言必红。
- ModeBasic 主路径：T38-05 段（:341-369）用 `privUpstream{challenge:true, token:"tok", basicUser:"robot", basicPass:"right"}` + `Mode:"basic"` 夹具，首次错误密码返回 401（:345-347），精确键 `wantM = host|basic|normalizeRealmKey(http://registry.test/token)|scope|pg0|cg1`（:350，与 registryprivate.go:437 格式一致）存在（:351-359）；:360 前推 `trm.neg.now`，:361 `setPassword("right")`，:362-364 断言 200，:365-368 断言键已移除。该键格式仅由 ModeBasic 分支（:437）产生（directBasic 的 realm 分量是 `registry`），因此证明请求确实经过 :464-467；删除 :465 该断言必红。r4 NOT_VERIFIED「:465 是否可达」由本测试实证可达并覆盖。
- BearerTokenBasic：:212-223（r4 已确认）继续覆盖 :531-534。
- 无新增生产代码；三处断言均在 `-run '^TestAuthFail'` 实测 PASS（17/17）。

[P2-1 → 已关闭] Bearer 段 `strings.Contains` 断言
位置：internal/gateway/auth_suppression_test.go:320-329（判定 :323）。
结论：已关闭。改为精确键 `wantT := fmt.Sprintf("%s|bearer_token_basic|%s|%s|pg0|cg1", ft.host, normalizeRealmKey("http://registry.test/token"), scopeT)`（:320）并 `k == wantT`（:323）。全文剩余 `strings.Contains` 均为非键格式断言：:187（不同 Repository 负向检查）、:490/:497/:502（secret 扫描）、:580（`|r=` realm 前缀检查），不构成键格式弱断言。

[P2-2 → 已关闭] T38-16 negCache 跨 realm 隔离断言
位置：internal/gateway/auth_suppression_test.go:573-612（authFail :573-604；negCache :605-612）。
结论：已关闭。authFail 侧断言主键含 `|r=` realm 且 `v.realm != ""`（:579-589）、不同 realm 主键不共享（:590-593）、第二 realm 写入后第一 realm 条目保留（:598-604）；negCache 侧对同 Host/scope、不同 realm 的 `kA`/`kB`（:607-608）断言 `n.blocked(kA) && !n.blocked(kB)`（:609-612），即 plan §7 要求的「两处键均含 realm、互不命中」行为断言。附注：negCache 段使用手工键构造的单元断言，但生产键含 realm 已由 :181/:202/:304/:350 四处精确键钉住，可接受。

[P2-3 → 已关闭（附非并发残留）] authFail.m 无锁遍历
位置：internal/gateway/auth_suppression_test.go:226-237（helper）、:489、:533、:579、:591、:602；残留 :266。
结论：已关闭。新增 `authFailEntries`（:226-237）持 `c.mu` 拷贝，所有传输层 `tr.authFail` 读取均改为经 helper（`grep -n '\.m\[' auth_suppression_test.go` 仅剩 :266）。:266 为对测试内局部 `c2 := newAuthFailCache()` 的单点读取，同 goroutine 无并发访问，不构成数据竞争；如需洁癖可改 `authFailEntries(c2)`，不单列 P2。

====================================================================
二、P0（0 条）
====================================================================
无。5 提交文件集仍与 plan §4 白名单一致（v3.5.37..HEAD 代码文件：authfail.go、registryprivate.go、metrics/auth.go、auth_suppression_test.go、store/sources.go、runner/runner.go、source_events_prune_test.go、prune_source_events_test.go、stale_bench_test.go、version.go、release_target_test.go、main_r4_test.go、gen_candidate_identity.py；C5 4127bb5 仅 11 个 docs/evidence 文件，docs-only 核实）。无越权放行、无绕过 policy.Allows/allowlist、无凭据落盘、清理失败不静默、RangeCap/源健康未被 401 污染。

====================================================================
三、P1（0 条）
====================================================================
无。r4 唯一 P1（P1-1）已关闭（见第一节）；本轮新增仅测试断言与文档，未发现新的 P0/P1。

====================================================================
四、P2（5 条，均为 r4 P2-4..P2-8 沿用，测试深度类）
====================================================================
[P2-4] auth_suppression_test.go:481-505（T38-13） — 仍无日志捕获、未对 DB 文件字节级 grep（仅序列化 `ListSources()`），但 `tr.authFail.m` 无锁遍历已改为 `authFailEntries`（:489） — 沿用。修法：捕获 logging 输出并 grep DB 原始字节。
[P2-5] auth_suppression_test.go:133-144、:372-383、:615-623（T38-02/06/17） — 仍为 `newAuthFailCache()` 纯单元断言，未走传输层验证成功 clear 与 CredGen/PolicyGen 失效 — 沿用。修法：以可切换 Generation/PolicyGen 的 fixture 走 `gw.ServeRegistry`。
[P2-6] auth_suppression_test.go:422-434（T38-09/10） — 仍只断言 `preflightStatusIsSourceFailure` 取值，未断言不写抑制表/不写 RangeCap — 沿用。
[P2-7] auth_suppression_test.go:454-479（T38-12） — :475-478 仍只断言 `w.Code != 200`（`== 200` 即 fail），未断言精确 401 + `X-ML-Auth-Error: auth_backoff` — 沿用。
[P2-8] auth_suppression_test.go:119-131、:385-403（T38-01/07） — `authFail.len()==0`/`suppressed(sk)` 仍不能区分「未写」与「写了又 clear」，且未覆盖 negCache — 沿用。

====================================================================
五、已核实（本机只读实测）
====================================================================
1. HEAD=4127bb5；`git log --oneline v3.5.37..HEAD` 顶部 5 提交为 f81fe1b/49e659f/6c85bef/a455939/4127bb5，标题与 C1..C5 对应；`git show --stat` 各提交文件均在 plan §4 白名单内（C1 4 文件、C2 4 文件、C3 1 文件、C4 4 文件、C5 11 个 docs 文件）。
2. C5 4127bb5 为 docs-only（PLAN-FREEZE-G1、review-taskbook-r0.11-a/b、g3 review-impl-a/b 及 r2/r3/r4 报告共 11 文件），无代码改动。
3. 生产代码（registryprivate.go:437/:465/:531-532/:874/:897-899、authfail.go 188 行）与 r4 审查绑定状态一致，未发现 r4 后新增生产逻辑；本轮为测试补强。
4. 受限测试集实测：17 个 TestAuthFail 全 PASS（gateway ok 1.008s）；未跑全量 go test/-race/-count=20（G4 范围）。
5. `grep -n '\.m\[' auth_suppression_test.go` 仅 :266（局部 cache，非并发）；`grep -n 'neg.clear\|neg.fail\|neg.blocked' registryprivate.go` 为 :438/:460/:465/:481/:507/:519/:532/:875/:892/:897，与测试覆盖一一对应（:465↔:365-368、:897↔:336-339、:532↔:219-223）。
6. 工作树存在未跟踪目录 `docs/evidence/3.5.38/g4/`（G4 主控产物），未纳入本轮提交；不影响判定，需主控在 G4 归档时确认。

====================================================================
六、NOT_VERIFIED
====================================================================
- 全量门禁（`go test ./...`、`-race`、`-count=20`、gofmt/vet、`scripts/check-version.sh`）：G4 主控范围，本轮按约束仅跑 `-run '^TestAuthFail'`。
- r3/r4 其余沿用 P2 未逐条复测：r3 P2-6（runner Loop→pruneDaily 边）、P2-7（T38-22 busy_timeout 依赖）、P2-8（authfail.go idx 容量/淘汰）、P2-9（singleflight follower 重复认证）、P2-10（metrics 测试钩子面）、P2-11（T38-20 用已 Close Store）、P2-13（basicChallengeRealm 解析脆弱性）——沿用前轮结论。
- 历史重写导致 r4 绑定 SHA 4368718 与当前 4127bb5 不可直接 diff；已按当前文件行号复核 r4 所有引用位置。
- 生产 realm/allowlist 实际配置与线上 401 观测：无生产访问。
