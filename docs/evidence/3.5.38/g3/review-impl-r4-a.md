VERDICT=CHANGES_REQUIRED
P0=0  P1=1  P2=8

审查人：独立审查 A（3.5.38 G3 第四轮，未参与实施）
绑定 SHA：HEAD = 4368718（release/3.5.38；审查范围 v3.5.37..HEAD 的 5 个提交 76f243d C1、903eef8 C2、134736b C3、88e3c1e C4、4368718 C5 docs-only）
基线：v3.5.37^{commit} = 55aa964bef6bdacef2730e6c18cabe5b4a387034
审查依据：任务书 R0.11 §2/§3.1/§3.2/§5.1/§5.2/§6、docs/3.5.38-plan.md（§3.1/§4/§7/§9）、docs/evidence/3.5.38/g3/review-impl-r3-b.md
实测范围：`TMPDIR=/tmp go test ./internal/gateway ./internal/version -run '^TestAuthFail|TestReleaseTarget' -count=1 -v` → 17 个 TestAuthFail 全 PASS，TestReleaseTarget/TestReleaseTargetRejectsBaseline PASS（gateway ok 0.428s、version ok 0.002s）；未跑全量 go test（G4 范围）。
本轮相对 r3（b27f841）实际改动：`git diff b27f841..HEAD` 仅 `internal/gateway/auth_suppression_test.go`、`internal/gateway/registryprivate.go`（另含历史重写导致的 g3/g4 证据文件差异）。生产代码改动共 4 处：`:429`、`:464-465`、`:531-532` 改为 `authOutcomeSuccess(...)` 守卫（见 P2 复核）。

====================================================================
一、r3 B 线 P1 清单逐条判定（①..③）
====================================================================

[①→已关闭（附 P2-1/P2-2 残留）] Bearer negKey 的 realm 断言 — 已关闭
证据：T38-04 的 Bearer 侧（auth_suppression_test.go:202）已改为精确键 `wantT := fmt.Sprintf("%s|bearer_token_basic|%s|%s|pg0|cg1", ft.host, normalizeRealmKey("http://registry.test/token"), scopeT)`，并在 `:204-208` 以 `k == wantT` 判定；上游 `privUpstream` 的 Bearer Challenge 为 `realm="http://registry.test/token"`，因此删掉 registryprivate.go:437 的 `normalizeRealmKey(ch.Realm)` 该断言必红（r3 缺陷已修）。
残留：T38-05 的 Bearer 侧（:308-315，判定在 :309）仍为 `strings.Contains(k,"|bearer_token_basic|") && strings.Contains(k,scopeT) && strings.Contains(k,"|pg0|cg1")`，未对齐精确键 → P2-1（因 T38-04 已钉住同一生产键格式，降为 P2）。

[②→部分关闭，保留 P1] T38-16 的 negCache 跨 realm 断言 — 未关闭
证据：plan §7（docs/3.5.38-plan.md:91）要求 T38-16 断言「跨 realm 隔离（authFailCache 与 negCache 两处键均含 realm）」。本轮在 :538-541 新增的是「realm 白名单拒绝路径不写 negCache（`negKeys(tr.neg)` 长度 0）」，以及 :542-548 的 authFail 第二 realm 写入；T38-16 全文仍无「两个 realm 写入 negCache 后键不同 / `blocked` 互不命中」的行为断言。negKey 含 realm 这一点由 T38-04 精确键间接钉住，故剩余缺口是行为级跨 realm 隔离未按 §7 落实 → 计 P2-2（不再是 P1 核心缺陷，但 §7 矩阵项未闭合）。
未关闭的 P1 部分见 ③。

[③→部分关闭，保留 P1] 生产 clear(negKey) 覆盖 — 未关闭（见 P1-1）
已落实：T38-04 新增传输层成功清除断言（:212-223）：`trt.neg.now` 前推 10 分钟后 `rejectTokens=0` 重发成功请求，断言 200 且 `wantT` 不在 `negKeys(trt.neg)`（:219-223）。该路径经过 registryprivate.go:531-532（ModeBearerTokenBasic 的 `t.neg.clear(negKey)`），删除 :532 该断言必红。
未落实：生产仍有两处 `neg.clear(negKey)` 零覆盖——registryprivate.go:465（ModeBasic 主路径）与 :897（directBasic 成功清除）。全部 17 项测试中无「directBasic 先 401 写 neg 键、再以正确凭据成功」的用例（T38-07 首次即成功，clear 为空操作；T38-04 的 directBasic 段只断言键存在 :182-193，不做成功清除）；:465 是否可达未在本轮构造探针（见 NOT_VERIFIED）。删除 :897 或 :465 的 clear 后 17 项测试仍全 PASS。

====================================================================
二、P0（0 条）
====================================================================
无。未发现越权放行、绕过 policy.Allows/allowlist、凭据落盘、清理失败静默、RangeCap/源健康被 401 污染、下载行为回归；5 提交文件集与 plan §4 白名单一致（v3.5.37..HEAD diff 仅白名单内代码与 docs/evidence 归档）。

====================================================================
三、P1（1 条）
====================================================================

[P1-1] internal/gateway/auth_suppression_test.go:164-224、:236-316 + internal/gateway/registryprivate.go:465、:897 — negCache 成功清除覆盖不完整：仅 BearerTokenBasic（:532）有传输层断言，directBasic（:897）与 ModeBasic 主路径（:465）的 `neg.clear(negKey)` 仍零覆盖 — 证据：T38-04 新断言 :212-223 的请求视图为 `Mode: "bearer_token_basic"`（:197），走 :531-532；T38-04 directBasic 段（:174-193）只查键 `wantB` 存在，未做失败后成功；T38-05（:236-316）同样只查键存在；`grep -n 'neg.clear' internal/gateway/auth_suppression_test.go` 无命中。删除 registryprivate.go:897（directBasic 的 `t.neg.clear(negKey)`）后 17 项测试全部 PASS，违反任务书 §3.1 第 6 条「认证成功后必须清除对应失败状态」在 directBasic 路径的回归保护。修法：在 T38-04 的 directBasic 段追加与 :212-223 对称的断言（`upB.basicPass` 改为动态可切换或用 `atomic` 标志，首次错密码 401 写键 → 推进 `trb.neg.now` → 正确密码请求 200 → 断言 `wantB` 已从 `negKeys(trb.neg)` 移除）；若确认 :465 可达，另在 ModeBasic 主路径补同样断言，否则在计划/注释中登记该分支不可达并删除死代码。

====================================================================
四、P2（8 条：本轮可证 8 条；r3 其余沿用项见第六节）
====================================================================

[P2-1] auth_suppression_test.go:308-315（T38-05 Bearer 段，判定 :309） — 仍用 `strings.Contains` 断言 `|bearer_token_basic|`/scope/`|pg0|cg1`，未对齐 T38-04:202 的精确键，realm 分量在该测试内不可证 — 未关闭（降级）。修法：复用 `wantT := fmt.Sprintf("%s|bearer_token_basic|%s|%s|pg0|cg1", ft.host, normalizeRealmKey("http://registry.test/token"), scopeT)` 并 `k == wantT`。

[P2-2] auth_suppression_test.go:538-548（T38-16） — 仅断言 realm 拒绝路径不写 negCache（:539-541），未按 plan §7 断言 negCache 跨 realm 隔离（两 realm 键不同、`blocked` 互不命中） — 未关闭。修法：对 `tr.neg` 直接 `fail` 两个不同 realm 的 negKey 或经 directBasic 构造两个 realm，断言键不同且互不 blocked。

[P2-3] auth_suppression_test.go:253、:435、:480、:523、:535、:546 — 无锁访问 `tr.authFail.m`（`range`/直接索引）仍存在；r3 P2-15 的 neg.m 4 处已全部改为 `negKeys(trb.neg)`（:183、:204、:293、:308） — neg 部分已关闭，authFail.m 部分未关闭。修法：为 authFailCache 增加持锁 helper（`keys()`/`has(key)`），测试统一调用。

[P2-4] auth_suppression_test.go:427-451（T38-13） — 仍无日志捕获、未对 DB 文件字节级 grep（只序列化 `ListSources()`），且 :435 无锁遍历 `tr.authFail.m` — 未关闭（沿用 r3 P2-5）。

[P2-5] auth_suppression_test.go:133-144、:318-329、:551-559（T38-02/06/17） — 仍为 `newAuthFailCache()` 纯单元断言，未走传输层验证成功 clear 与 CredGen/PolicyGen 失效 — 未关闭（沿用 r3 P2-2）。

[P2-6] auth_suppression_test.go:368-380（T38-09/10） — 仍只断言 `preflightStatusIsSourceFailure` 取值，未断言不写抑制表/不写 RangeCap — 未关闭（沿用 r3 P2-3）。

[P2-7] auth_suppression_test.go:400-425（T38-12） — 仍只断言 `w.Code != 200`，未断言精确 401 + `X-ML-Auth-Error: auth_backoff` — 未关闭（沿用 r3 P2-4）。

[P2-8] auth_suppression_test.go:119-131、:331-349（T38-01/07） — `authFail.len()==0` / `suppressed(sk)` 仍不能区分「未写」与「写了又 clear」，且 T38-01/07 未覆盖 negCache — 未关闭（沿用 r3 P2-1）。

====================================================================
五、已核实（本机只读实测）
====================================================================
1. HEAD=4368718；`git log --oneline v3.5.37..HEAD` 顶部 5 提交为 76f243d/903eef8/134736b/88e3c1e/4368718，标题与 C1..C5 对应；`git diff --stat v3.5.37..HEAD` 代码文件均落在 plan §4 白名单内（authfail.go、registryprivate.go、metrics/auth.go、auth_suppression_test.go、store/sources.go、runner/runner.go、两个 prune 测试、stale_bench_test.go、version.go、release_target_test.go、main_r4_test.go、scripts/gen_candidate_identity.py），无越权文件。
2. `git diff b27f841..HEAD -- internal/gateway/registryprivate.go` 仅 4 处：`:429`、`:464-465`、`:531-532` 由 `!=401 && !=403` 改为 `if authOutcomeSuccess(out.StatusCode)`；`authOutcomeSuccess`（:236-237）为 `code < 400`，与 plan §3.1「404/410/5xx 不清除」一致。→ r3 P2-12 已关闭。
3. r3 P2-14（T38-14 DB 恒真子断言）已删除：auth_suppression_test.go:453-466 仅保留真实候选 `probeTarget` 断言（:455-465）→ 已关闭。
4. r3 P2-15（neg.m 无锁遍历 4 处）已全部改为 `negKeys(...)`（:183、:204、:293、:308），helper 在 :226-234 持锁 → neg 部分已关闭（authFail.m 残留见 P2-3）。
5. T38-04 Bearer 精确键 :202/:205 与 directBasic 精确键 :181/:184 均与 registryprivate.go:437/:874 格式 `host|mode|realm|scope|pg|cg` 一致；`normalizeRealmKey` 断言依赖上游 `Bearer realm="http://registry.test/token"` 与 `Basic realm="registry"`（privateauth_test.go 既有 fixture）。
6. T38-04 新增 clear 断言 :212-223 实测 PASS，且对应生产 :531-532 路径；`trt.neg.now` 前推 10 分钟足以越过 negCache TTL（测试 200 成功返回）。
7. 受限测试集实测：17 个 TestAuthFail 全 PASS（gateway ok 0.428s），version 包 `TestReleaseTarget`/`TestReleaseTargetRejectsBaseline` PASS（ok 0.002s）。
8. 未发现新增 P0；除 P1-1 外未发现新增 P1。

====================================================================
六、NOT_VERIFIED
====================================================================
- 全量门禁（`go test ./...`、`-race`、`-count=20`、gofmt/vet、`scripts/check-version.sh`）：G4 范围，本次仅跑受限 `-run` 集。
- registryprivate.go:465（ModeBasic 主路径）是否可达：未构造探针（RoundTrip 前置 :356 已对 basic 模式调用 directBasic，:465 可能为防御性分支），需实施方确认或补测试。
- r3 其余 P2 沿用未逐条复测：P2-6（runner Loop→pruneDaily 边，prune_source_events_test.go:38-52）、P2-7（T38-22 锁竞争依赖 busy_timeout，source_events_prune_test.go:66-97）、P2-8（authfail.go idx 容量/淘汰）、P2-9（singleflight follower 重复认证）、P2-10（metrics 测试钩子面）、P2-11（T38-20 用已 Close Store）、P2-13（basicChallengeRealm 解析脆弱性）——工具预算用尽，按 r3 结论沿用。
- 工作树是否干净（r3 P2-16 的 g4 归档态）与 g4 证据内容：未检查。
- 历史重写：r3 报告绑定 b27f841，本轮绑定 4368718，两者提交 SHA 不同（同为 5 个主题）；`git diff b27f841..HEAD` 显示 g4 证据文件被移除，属历史/归档差异，不影响代码判定，但需主控确认 G4 证据归档路径。
- 生产 realm/allowlist 实际配置与线上 401 观测：无生产访问。
