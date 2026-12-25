VERDICT=CHANGES_REQUIRED
P0=0 P1=3 P2=6
审查对象：/opt/data/repos/mirror-lens 分支 release/3.5.38，HEAD 02238987785dad4b144fd0a32f6edb98334d7ee9
基线：v3.5.37（55aa964bef6bdacef2730e6c18cabe5b4a387034）；范围 af4e38a(C1)、679c0b5(C2)、7f76948(C3)、0223898(C4)
依据：任务书 R0.11 §2/§3.1/§3.2/§5.1/§5.2/§6、docs/3.5.38-plan.md、g0/callgraph-38.md、g1 冻结记录（含 errata）
独立审查人 A（未参与实现，只读）

## 发现

[P1] internal/gateway/registryprivate.go:823（directBasic negKey）— 冻结计划明确要求两处 negCache 键均含 realm，directBasic 键实际缺 realm，跨 realm 隔离契约未落实 — 证据：plan §3.1 L55 规定 `directBasic` 键为 `normalizeHostKey(host)|basic|realm|scope|pg<PolicyGen>|cg<CredGen>`，代码为 `fmt.Sprintf("%s|basic|%s|pg%d|cg%d", host, scopeFromPath(...), policy.PolicyGen, policy.CredGen)`（无 `normalizeRealmKey(realm)`）；而同函数上游 Challenge 已解析（resp 含 WWW-Authenticate），realm 可得。影响：同 Host 同 scope 不同 realm 的 directBasic 负缓存互相命中，违反任务书 §3.1 第 3/13 条。修法：在 directBasic 入口解析 Challenge 取 realm 并写入键（与主 negKey 同格式 `host|basic|realm|scope|pg|cg`），同步补断言（见 P1-2/P1-3）。

[P1] internal/gateway/auth_suppression_test.go:161-206（T38-04 `TestAuthFailIsolatedPerRepository`、T38-05 `TestAuthFailIsolatedPerCredContext`）— 任务书 §5.1 要求两测均覆盖 Bearer 与 directBasic 两条路径并验证「现有 host-wide negCache 键已收窄」，实际两测只测 authFailCache，循环对两条路径是空转，且从不检查 `t.neg` 键 — 证据：T38-04 L170-182 `for _, mode := range []string{"bearer","basic"}` 循环体内 fixture 完全相同（`up` 均设 basicUser → 上游只发 Basic Challenge，两次都走 directBasic），`mode` 仅用于报错文案；循环只手工 `tr.authFail.fail(keyA)` 再查 `suppressed(keyB)`，未读/断言 `tr.neg.m` 或 negKey 格式；T38-05 L185-206 亦仅操作 `authFailCache`。因此 directBasic 缺 realm（P1-1）与 negCache 收窄未被任何具名测试捕获。修法：T38-04/T38-05 分别构造 Bearer Token 模式（ModeBearerTokenBasic/None）与 directBasic 两条真实请求路径，断言 `t.neg` 键含 realm/scope/pg/cg 且同 Host 不同 repo/凭据不互相 `blocked`；T38-16 补两键含 realm 断言。

[P1] internal/gateway/auth_suppression_test.go:385-406（T38-16 `TestAuthFailRealmDeniedSuppressNoBypass`）— 任务书 §5.1 要求断言「`auth_realm_denied_total` 计数口径明确（不双计不吞计）」，测试只断言 `auth_fail_suppressed_total`，从未读取 `auth_realm_denied_total` — 证据：L389/394/402 仅比较 `metrics.AuthFailSuppressedCounts()["realm_denied"]`；`metrics.AuthRealmDenied()`（registryprivate.go:335）无任何测试断言；plan §7 还要求 T38-16 覆盖跨 realm 隔离与两处键含 realm，亦未覆盖。修法：在首次拒绝与抑制命中前后分别读取 `auth_realm_denied_total`（可经 /metrics 输出或新增只读计数访问器），断言首次 +1、抑制命中 +0（不双计不吞计）；补同 scope 不同 realm 的隔离断言。

[P2] internal/gateway/registryprivate.go:226-236（`hasCredFor`）— 选择「匿名键不含 cg / 有凭据键含 cg」的判据与实际 `credential()`（:548-596）门禁不等价，匿名路径在边界场景会带上 CredGen，偏离任务书 §3.1 第 11 条 — 证据：`credential()` 要求 `IdentityOfficial && id.Valid() && policy.Official && policy.SourceID==0`、四个 `CredentialHostKey` 全等、`RequireToken`、`raw.Host` 绑定校验；`hasCredFor` 只查 `priv.Creds != nil && hostEnabled(policy.LogicalHost) && CredentialView(CredentialTargetHost).HasCredential`。候选源（sourceID>0, Official=false）或 host-key 不等/RequireToken=false 时 `credential()` 返回 hasCred=false，但 `hasCredFor` 可返回 true → `authFailScopeKey`（含 cg）被用于匿名路径。无越权放行，但键形态与冻结契约不一致。修法：让 `hasCredFor` 复用 `credential()` 的判定（或直接以 `credential()` 结果决定键形态），并补一条候选源/匿名+cg 隔离断言。

[P2] internal/gateway/registryprivate.go:386-388, 426-427, 484-485, 844-845 — `clear()` 在任意非 401/403（含 404/410/5xx）响应后清除抑制状态，与 plan §3.1 L53「404/410/5xx 不清除（避免放大重认证）」冲突（plan 自身状态表行又写「非 401/403 → clear」，属计划内矛盾）— 证据：匿名分支 `if out.StatusCode != 401 && != 403 { t.authFail.clear(scopeKey) }`；ModeBasic/Bearer/directBasic 同样在 401/403 分支之后无条件 clear。任务书 §3.1 要求 404/410 中性、408/429/5xx 不与认证状态混用。修法：将 clear 收窄为认证成功终态（2xx/3xx，或明确排除 404/410/408/429/5xx），或在 G1 errata 登记「非 401/403 即视为 AUTH_OK」并同步任务书语义说明；补 5xx/404 不清除的断言。

[P2] internal/gateway/auth_suppression_test.go（T38-02:130-141、T38-09:258-262、T38-13:316-340、T38-14:342-361、T38-23 runner test:45-60）— 多条具名测试断言弱于任务书 §5.1/§5.2「必须断言」列 — 证据：T38-02 仅对 `authFailCache` 做 fail→clear 单测，未经传输层验证「有效凭据成功清除失败状态」；T38-09 只断言 `preflightStatusIsSourceFailure(404/410)==false`，未断言任务书点名的 `metrics.SourceNeutral`；T38-13 未捕获日志（无 slog/日志断言）、DB 仅查 `ListSources` 而非字节级 grep；T38-14 改的是与官方直连请求无关的另一条 source 行的 `range_cap`，断言近乎空转；T38-23 直接调用 `e.pruneDaily`，未断言 `Loop` 每日块调用点。修法：按表逐项补齐断言（传输层成功清除、SourceNeutral、日志/DB/指标字节级检查、被请求路径相关源、Loop 调用点断言）。

[P2] internal/version/release_target_test.go:9-24 — 函数名偏离冻结任务书 §6.3 且未登记 errata — 证据：任务书 §6.3 L682 指定正例改名 `TestReleaseTarget`、负例 `TestReleaseTargetRejectsBaseline`；实现为 `TestReleaseTarget3538` / `TestReleaseTargetRejectsBaseline3537`；PLAN-FREEZE-R0.11/G1 errata 均无此偏离登记（断言值本身正确：正例 `Version=="3.5.38"` 且 `Info()` 前缀、负例拒 `3.5.37`）。修法：改为冻结名，或在 G1 冻结记录 errata 登记「保留版本后缀命名」并说明 G4-08/§6.3 判据。

[P2] scripts/gen_candidate_identity.py:78 — `--tag` 默认值由 `3.5.30` 改为 `3.5.38`，未在 errata/计划登记；`--baseline` 默认占位仍为 `<workdir>/ml3529` — 证据：任务书 §6.3 规定调用必须显式传 `--tag/--baseline`，「脚本默认值是否删除不在本任务书范围，如删须在 C4/D7 明列」；改动虽在 C4 白名单内，但属未登记的行为变更，且 3.5.39 需再次改默认值。修法：在 G1 errata 或 C4 提交说明登记该默认值变更，或回退默认值仅保留显式传参用法。

[P2] internal/gateway/authfail.go:135-149（`fail` 容量淘汰）— 淘汰 oldest 时只删 `c.m[oldestKey]`，未从 `c.idx` 删除对应 realm 集合项，`idx` 残留指向已删主键的 realm，直到该 scope 下次 `suppressed()` 才惰性清理 — 证据：`delete(c.m, oldestKey)` 后无 idx 维护；`suppressed()` :84-92 的 `delete(realms, r)` 可自愈，故 `len(m)` 有界但 `idx` 瞬时与淘汰不一致、存在无界 scope 键残留风险（仅容量上限不约束 idx 的 scope 数？实际每个 scope 键由被淘汰后残留，可能累积）。修法：淘汰时同步从 `c.idx` 删除该条目对应 realm 并在集合空时删 scope 键；或 `fail` 内定期重建 idx。

## 已核实（PASS 项）
- F02 抑制检查点位于 `registryAuthTransport.RoundTrip` 入口、任何上游请求之前（registryprivate.go:276-305），匿名/有凭据共用；`policy.Allows` 判定本身未跳过，抑制只跳过重复上游请求（T38-16 验证不放行），键含 sourceID|host|scope|pg(+cg) 且主键含 realm；匿名键构造函数 `authFailScopeKeyAnon` 不含 cg（选择判据问题见 P2-1）。
- 抑制表不写 RangeCap/源健康/熔断（仅在 authFailCache 内写，T38-14 实测 range_cap 不变）；容量 256（`cap` 字段，T38-12 验证上限 2 生效）、base 30s→limit 5m 指数退避、同键 singleflight（`inflight`，T38-11 并发 8 请求上游仅 1 次，实测通过）；`clear` 只在认证成功路径调用（T38-02/T38-07 通过）。
- 现有 negCache 两处键均已收窄并含 scope/pg/cg（主 negKey 含 realm；directBasic 缺 realm 见 P1-1）；`clearHost` 前缀 `host|` 与新键格式兼容；容量 256 + fail 时过期清理已补；`InvalidateCredentialCaches` 路径未破坏。
- 指标：新增 `auth_fail_suppressed_total{reason}` 封闭枚举 `{realm_denied, other}`，未知值落 `other`；`auth_realm_denied_total` 仅 policy.Allows 失败时计一次，抑制命中不重复计（代码路径核实；断言缺失见 P1-3）。
- F03：`PruneSourceEvents() error` 使用 `s.nowTime()`（SetClock 可注入，统一时钟），SQL 错误返回；runner `pruneDaily` 调用并在失败时 `logging.Errorf("runner: 清理 source_events 失败: %v", err)`（slog.Error，可捕获），不吞错、不中断 Loop 其余步骤；保留 7 天 `ts < cut`、不触碰其他表（T38-18..T38-24 实测 7 项全过；锁竞争测试耗时 ~5s 后返回 error，PASS）。
- 24 个具名测试在 HEAD 树中各存在 1 个、`go test -list` 计数=24；实测 `go test -count=1 -run` 24 项全部 PASS（gateway 17、store 5、runner 2）；版本/身份测试 `TestReleaseTarget*`、`TestR4ProductionVersion` PASS；`go test -run '^$' -bench '^$' ./internal/gateway` 编译通过。
- 凭据/Token 不泄露：diff 中无明文凭据/Token 写入日志、DB、指标或缓存键（grep `password|token|authorization|secret` 新增行无命中；键仅 host/realm/scope/数值代次）；T38-13 通过。
- Benchmark（C3）仅调用基线 v3.5.37 已有入口：`store.Open`、`scheduler.New(st, Config{Enabled,MaxPerSource,Admission})`、`scheduler.ReportOutcome(kind, Candidate, Outcome, duration, ...Hint)`、`Candidate{ID,Name,Epoch}`、`Hint{Code,Mode}` 均在 v3.5.37 存在且签名一致（3.5.37..HEAD 未改 scheduler）；`Epoch=999999` 触发 stale 分支，与函数名相符。
- 版本 bump 一致：version.go=3.5.38、release_target_test/main_r4_test 期望 3.5.38、脚本 `--tag` 默认 3.5.38；`grep -rn '3\.5\.37' --include='*.go'` 仅剩 handover_controller.go:3 注释（任务书 §6.3 允许）、stale_bench_test.go 注释、release_target_test 负例断言（预期）。
- 白名单：C1（auth_suppression_test.go/authfail.go/gateway.go/registryprivate.go/metrics/auth.go）、C2（runner 测试/runner.go/store 测试/sources.go）、C3（stale_bench_test.go）、C4（version 三文件+脚本）逐提交核对，均在 plan §4 白名单内；gateway.go 接线已在 PLAN-FREEZE-G1 errata 登记。工作树干净（`git status --porcelain -- . ':(exclude)docs/evidence'` 为空）。

## NOT_VERIFIED
- 生产环境实际 401/realm 拒绝 URL 与 allowlist 配置（无生产访问，同 G1 残余风险）。
- 3.5.38 全量 G4 门禁矩阵（gofmt/vet/全量 test/race/rollback）未在本审查中执行，仅跑了 24 具名测试 + 版本测试 + benchmark 编译；归 G4。
- `hasCredFor` 在真实候选源+私有凭据组合下的实际触发频率（仅静态推导路径可达，未构造实机数据）。
