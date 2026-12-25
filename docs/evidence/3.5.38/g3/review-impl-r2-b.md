VERDICT=CHANGES_REQUIRED
P0=0  P1=3  P2=13
审查人：独立审查 B（3.5.38 G3 第二轮，未参与实施）
绑定 SHA：HEAD = 74f073683202f5f85eeb268744066ed74d402a7e（release/3.5.38；相对 v3.5.37 的提交 af4e38a、679c0b5、7f76948、0223898、74f0736）
基线：v3.5.37^{commit} = 55aa964bef6bdacef2730e6c18cabe5b4a387034
审查依据：任务书 R0.11 §2/§3.1/§3.2/§5.1/§5.2/§6、docs/3.5.38-plan.md、上轮报告 docs/evidence/3.5.38/g3/review-impl-b.md
实测范围：仅 `TMPDIR=/tmp go test ./internal/gateway ./internal/version -run '^TestAuthFail|TestReleaseTarget' -count=1 -v`（17+2 项全 PASS；gateway 1.197s / version 0.001s）；未跑全量 go test（G4 范围）。

====================================================================
一、上轮 P1 逐条判定（①..⑥）
====================================================================

[P1-1] 上轮① internal/gateway/registryprivate.go:870（74f0736） — 已关闭（代码）；测试守卫缺口另见 P2-3 — 证据：directBasic `negKey := fmt.Sprintf("%s|basic|%s|%s|pg%d|cg%d", normalizeHostKey(policy.LogicalHost), basicChallengeRealm(resp.Header.Get("Www-Authenticate")), basicScope, policy.PolicyGen, policy.CredGen)`，realm 分量已并入（`basicChallengeRealm` :240-256，缺失回退 "basic"；主路径 :437 已含 `normalizeRealmKey(ch.Realm)`）。与计划 §3.1 冻结键 `host|basic|realm|scope|pg|cg` 一致。修法：无（代码层）。

[P1-2] 上轮② internal/gateway/auth_suppression_test.go:162-208,220-261（74f0736） — 未关闭（部分）：negCache 断言已补但仍缺 realm 隔离与成功清除，且关键断言不能守住 P1-1 的 realm 修复 — 证据：① 新增 directBasic/Bearer 两条真实传输路径 fixture（:171-190 与 :192-207），不再重复同一 fixture，且 T38-05 补了 `negCache` 的 CredGen 隔离（:241-247）、TTL 过期（:248-252）、容量上限（:254-260）；但 ② :181 断言仅 `strings.Contains(k, "|basic|") && strings.Contains(k, scopeA) && strings.Contains(k, "|pg0|cg1")`，**未断言 realm 分量**——把 :870 的 realm 删掉该断言仍通过；③ 无「同 Host 不同 realm 的 negKey 互不命中」断言（计划 §7 明确要求 T38-16 断言「跨 realm 隔离（authFailCache 与 negCache 两处键均含 realm）」），T38-16（:441-469）完全未触及 negCache；④ 无 negCache 成功 `clear(negKey)` 断言（`registryprivate.go:464,529,893` 三处 clear 仍零覆盖）；⑤ :180/:200 直接遍历 `trb.neg.m` 未持 `neg.mu`（顺序执行暂不构成 race，但为无锁访问内部 map）。修法：断言键第 3 段等于真实 realm 且改为 `tr.neg.blocked(真实 negKey)` 行为断言（同 Host 不同 repo/不同 CredGen/不同 realm 互不命中）；补一次成功请求后 `neg.m` 不含旧键的断言；T38-16 补 authFailCache 与 negCache 两处跨 realm 断言；读取 `neg.m` 改经持锁 helper（已有 `negKeys` 可用）。

[P1-3] 上轮③ internal/metrics/auth.go:101 + internal/gateway/auth_suppression_test.go:446-464（74f0736） — 已关闭 — 证据：新增 `AuthRealmDeniedTotal() uint64 { return authRealmDenied.Load() }`（与 /metrics 文本 `mirrorlens_auth_realm_denied_total` 同源，metrics/auth.go:29,189-191）；T38-16 断言首次拒绝 `deniedBefore+1`、抑制命中后仍等于 `deniedBefore+1`（不双计、不吞计），实测 PASS。

[P1-4] 上轮④ internal/gateway/gateway.go（af4e38a 与 74f0736）+ 新提交 74f0736 文件集 — 未关闭（部分），并引入新 P1-5 — 证据：① 净 diff `git diff v3.5.37..HEAD --stat -- internal/gateway/gateway.go` 为空（74f0736 已删 `authFail: newAuthFailCache()`，改由 registryprivate.go:181-182,227-234 `authFailOnce` 惰性初始化），但 **af4e38a 的 `git show --stat` 仍含 `internal/gateway/gateway.go | 1 +`，74f0736 自身也改 gateway.go**；② PLAN-FREEZE-G1.txt:23 加了 gateway.go 白名单 addendum，:25 又写「whitelist addendum above no longer needed」，两条 errata 自相矛盾，G4-11「逐提交 `git show --stat <sha>`」机械判定无法据此放行 af4e38a/74f0736 的 gateway.go；③ 74f0736 同一提交混入 C1（authfail 相关 3 文件）、C4（internal/version/release_target_test.go）、C5（PLAN-FREEZE-G1.txt）三类归属，不满足任务书 §6.3「每个提交只包含其冻结白名单内文件」与 §8 提交表。修法：二选一并写入 G4 说明——(a) 保留 :23 addendum 并删除 :25 的「no longer needed」，明确 gateway.go 在 C1（af4e38a/74f0736）内被白名单覆盖；或 (b) 若坚持惰性初始化，则需在 G4-11 判据中登记 af4e38a/74f0736 的 gateway.go 为历史例外。74f0736 的混合归属与 P1-5 一并处置。

[P1-5] internal/version/release_target_test.go + internal/gateway/registryprivate.go / auth_suppression_test.go（74f0736） — 新发现：回退独立性（G4-12 / 计划 §9）被 74f0736 破坏 — 证据：在 scratch 共享克隆 HEAD=74f0736 实测 `git revert --no-commit`：`0223898` rc=1（`UU internal/version/release_target_test.go`，因 74f0736 把 `TestReleaseTarget3538` 又改成 `TestReleaseTarget`）；`af4e38a` rc=1（`UU internal/gateway/registryprivate.go` + `UD internal/gateway/auth_suppression_test.go`，因 74f0736 重写了同一批 hunk）；`679c0b5` rc=0、`7f76948` rc=0。上轮四提交两两独立可 revert 的结论已失效，G4-12「按 C4→C1 逆序演练」与 §8「各提交独立可 revert」必红。修法：把 74f0736 的修复按归属拆回对应提交或追加可独立 revert 的修正提交并重跑回退演练；最简为将 C1 修复并入 af4e38a（或新建仅含 C1 文件的 C1b）与 C4 修复并入 0223898（或仅含 C4 的 C4b），并在计划/errata 登记提交表增补。

[P1-6] 上轮⑤ internal/gateway/auth_suppression_test.go:398-417（T38-14 RangeCap） — 未关闭：断言仍恒真 — 证据：测试仍 `f.st.AddSource(store.Source{Name:"cap-src",...})` 建一行与请求无关的 source（`denyRealmPolicy.Resolve` 返回 `SourceID: 0`，:32-39；`registryadapter.New` 无 Store，请求路径不读写该行），随后只 `UPDATE sources SET range_cap=1, range_at=12345` 再读回；任何实现（含真实改写 RangeCap 的实现）都不可能命中该行，新增 `range_at` 读取不改变恒真性质。修法：让 source 行与请求实际绑定的 SourceID 对齐（策略 `SourceID` 指向该行并让 adapter/策略按该 ID 解析），或对 `sources` 表做前后快照/行数+全列比对（`SELECT *` 全列不变）+ 断言未写 `SourceEvents` 401 中性事件；仅读 `range_cap/range_at` 两列仍不足。

[P1-7] 上轮⑥ internal/version/release_target_test.go:9,19（74f0736） — 已关闭 — 证据：`func TestReleaseTarget` / `func TestReleaseTargetRejectsBaseline` 与任务书 §6.3 冻结名一致；实测两测试 PASS；`TestReleaseTarget3538`/`...3537` 已无残留（`grep -n 'func TestReleaseTarget'` 仅两行）。test-only 原件归档仍属 G4 阶段（NOT_VERIFIED）。

====================================================================
二、P0（0 条）
====================================================================
无。未发现越权放行、绕过 allowlist、凭据落盘、清理失败静默或下载行为回归。

====================================================================
三、P1 汇总（3 条，去重后）
====================================================================
[P1-A] 上轮④+新：C1/C4 提交归属与回退独立性（见 P1-4、P1-5） — 未关闭 — af4e38a/74f0736 仍含白名单外 gateway.go 且 errata 自相矛盾；74f0736 混合 C1/C4/C5；实测 revert 0223898 与 af4e38a 冲突（rc=1）。
[P1-B] 上轮②：T38-04/T38-05/T38-16 对 negCache 的 realm 与成功清除仍零断言，且现有关键断言去掉 realm 仍通过（见 P1-2）。
[P1-C] 上轮⑤：T38-14 RangeCap 断言恒真（见 P1-6）。

====================================================================
四、P2（13 条：上轮遗留 11 条 + 本轮新增 2 条）
====================================================================
上轮遗留（74f0736 未触及，逐项复核仍成立）：
[P2-1] auth_suppression_test.go:126-128（T38-01） — `tr.authFail.len()==0` 仍不能区分「未写」与「写了又 clear」（成功终态会 clear） — 未关闭。
[P2-2] :131-142,263-274,471-479（T38-02/06/17） — 仍为 `newAuthFailCache()` 纯单元断言，未走传输层验证成功 clear 与 CredGen/PolicyGen 失效 — 未关闭。
[P2-3] :313-325（T38-09/10） — 仍只重复 `preflightStatusIsSourceFailure` 取值断言，未断言不写抑制表/不写 RangeCap — 未关闭。
[P2-4] :458-461（T38-12） — 「不绕过 allowlist」仍只 `w2.Code == 200 → Fatal`，未断言精确 401 + `auth_backoff`/`auth_realm_denied` 与上游 anon 命中数不变 — 未关闭。
[P2-5] :372-396（T38-13） — 仍未捕获日志、未对 DB 文件做字节级 grep（仅序列化 `ListSources()`），secret 仅在 fakeCreds 内存 — 未关闭。
[P2-6] internal/runner/prune_source_events_test.go:38-52（T38-23） — 仍只断言 `e.pruneDaily`，未断言 `Loop` 每日分支到该 helper 的边（计划外抽取未登记） — 未关闭。
[P2-7] internal/store/source_events_prune_test.go:66-97（T38-22） — 锁竞争仍依赖 SQLite busy_timeout 等待（上轮实测 5.15s，G4-06 -count=20 放大），未设 `_busy_timeout=0` 与 SQLITE_BUSY 错误码断言 — 未关闭。
[P2-8] internal/gateway/authfail.go:63-118,128-165 — `idx` 仍无容量上限/淘汰清理，`fail()` 淘汰 `m` 不删 `idx` — 未关闭。
[P2-9] authfail.go:171-186 + registryprivate.go:290-305 — singleflight 成功路径 follower 仍各自发起完整上游认证，与计划 §3.1「等待者复用结果」表述不符（未登记偏差） — 未关闭。
[P2-10] internal/metrics/auth.go:101 + authfail.go:180-188 — 生产代码测试钩子面继续扩大（本轮新增导出 `AuthRealmDeniedTotal`），全局可变计数靠前后差值规避串扰 — 未关闭。
[P2-11] internal/store/source_events_prune_test.go:57-64（T38-20） — 仍用已 Close 的 Store 触发 `sql: database is closed`，未覆盖 DROP TABLE/只读库类 SQL 执行错误 — 未关闭。
（上轮 P2-10 gen_candidate_identity.py 默认 `--tag=3.5.38` 已在 PLAN-FREEZE-G1.txt:24 登记，视为关闭；脚本仍无 `--tag` 必传校验。）

本轮新增：
[P2-12] internal/gateway/registryprivate.go:429-431,464-465,529-530 — 成功清除语义不一致：本轮仅在 directBasic（:892-895，经 `authOutcomeSuccess(code)=code<400`）落实「404/410/5xx 不清除（避免放大重认证）」，主路径（匿名 Bearer :429-431、ModeBasic :464-465、BearerToken :529-530）仍在 `!=401 && !=403` 时 `clear`，即 404/410/5xx 仍会清除抑制，与计划 §3.1 该条及 :236 新注释自述相悖 — 修法：主路径统一改用 `authOutcomeSuccess(out.StatusCode)`，或修订计划文字并在注释说明差异。
[P2-13] internal/gateway/registryprivate.go:240-256 — `basicChallengeRealm` 解析脆弱：对整串 `Www-Authenticate` 小写后找首个 `realm=`（多 Challenge 如 `Bearer realm=..., Basic realm=...` 会取错段），带转义引号/参数大小写混合时边界处理不完整；缺 realm 时以常量 `"basic"` 入键，可能与真实 realm `basic` 碰撞 — 结论：不构成越权（仅键区分度），建议用 `v2auth.ParseChallenge`/按 scheme 分块解析，回退值改为空串并显式登记。

====================================================================
五、已核实（本机只读实测）
====================================================================
1. 74f0736 变更文件：docs/evidence/3.5.38/g1/PLAN-FREEZE-G1.txt(+3)、internal/gateway/auth_suppression_test.go(+84/-21 左右)、internal/gateway/gateway.go(-1)、internal/gateway/registryprivate.go(+60/-11)、internal/metrics/auth.go(+11/-8)、internal/version/release_target_test.go(改名 2 处)。
2. 受限测试集实测 PASS：`TMPDIR=/tmp go test ./internal/gateway ./internal/version -run '^TestAuthFail|TestReleaseTarget' -count=1 -v` → gateway 17 项（TestAuthFail*）全 PASS（1.197s），version 2 项（TestReleaseTarget / TestReleaseTargetRejectsBaseline）全 PASS（0.001s）；具名集 `go test ./internal/gateway -list '^TestAuthFail'` 输出 17 行，与 §5.1 冻结名一致。
3. `TestAuthFailRealmDeniedSuppressNoBypass` 现在实际断言 `AuthRealmDeniedTotal` 首拒 +1、抑制命中不变（:446-464），与 /metrics 文本同源（metrics/auth.go:29,189-191）。
4. `TestAuthFailIsolatedPerRepository` 走真实 401 传输路径（basic 与 bearer_token_basic 各一套 fixture），断言键含 `|basic|`/`|bearer_token_basic|`+scope+`|pg0|cg1`；`TestAuthFailIsolatedPerCredContext` 断言 negCache CredGen 隔离/TTL/cap=2 生效（均 PASS）。
5. 净 diff 中 `internal/gateway/gateway.go` 为空；registryprivate.go 惰性初始化 `authFailOnce`（:181-182,227-234）无数据竞争路径，生产代码仅经 `authFailFor()` 访问 `authFail`。
6. 回退实测（scratch 克隆 HEAD=74f0736，`git revert --no-commit`）：0223898 rc=1（UU release_target_test.go）、af4e38a rc=1（UU registryprivate.go / UD auth_suppression_test.go）、679c0b5 rc=0、7f76948 rc=0。
7. 上轮 P1 ①③⑥ 的修复代码/测试均真实存在且测试通过；P0 无新增；`authOutcomeSuccess` 仅在 directBasic 使用，主路径未同步（P2-12）。

====================================================================
六、NOT_VERIFIED
====================================================================
- 全量门禁（`go test ./...`、`-race`、`-count=20`、gofmt/vet 全仓、`scripts/check-version.sh`）：属 G4 范围，本次未跑（按任务约束仅跑受限 -run 集）。
- `g4/test-only-orig/` 原件归档与 `g4/SHA256SUMS` 登记：G4 阶段产物，尚未生成。
- 生产 realm/allowlist 实际配置与线上 401 观测：无生产访问。
- T38-11/T38-22 并发用例在 `-race` 与高负载下稳定性、store 锁竞争耗时：未测（见 P2-7）。
- 74f0736 是否被 G4-11/G4-12 判为独立提交白名单例外：取决于主控对 PLAN-FREEZE errata :23/:25 矛盾的裁定，本次仅按机械判据给出 P1。
