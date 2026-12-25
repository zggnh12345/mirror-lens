VERDICT=CHANGES_REQUIRED
P0=0 P1=3 P2=7
审查对象：/opt/data/repos/mirror-lens 分支 release/3.5.38，HEAD 74f073683202f5f85eeb268744066ed74d402a7e；基线 v3.5.37；范围 af4e38a、679c0b5、7f76948、0223898、74f0736。
依据：任务书 R0.11 §2/§3.1/§3.2/§5.1/§5.2/§6、docs/3.5.38-plan.md、docs/evidence/3.5.38/g3/review-impl-a.md。独立审查人 A（未参与实现，只读）。

## 上轮 P1 逐条核实
1. ①directBasic negKey 缺 realm → **已关闭**：registryprivate.go:869-870 现为 `fmt.Sprintf("%s|basic|%s|%s|pg%d|cg%d", normalizeHostKey(...), basicChallengeRealm(resp.Header.Get("Www-Authenticate")), basicScope, policy.PolicyGen, policy.CredGen)`，与 plan §3.1 L55 `host|basic|realm|scope|pg|cg` 一致；privUpstream 的 `Basic realm="registry"` 经 basicChallengeRealm（:240-256）+ normalizeRealmKey（:734-740）得 `registry`。
2. ②T38-04/T38-05 双路径 fixture 重复且无 negCache 断言 → **部分关闭（T38-04 已关，T38-05 未关）**：T38-04（auth_suppression_test.go:162-208）已拆成 directBasic（fb,:172-190）与 Bearer（ft,:193-207）两条真实传输路径并对 `trb.neg.m`/`trt.neg.m` 断言；T38-05（:220-261）仍只操作 authFailCache 与手造键字符串 `k1/k2`，未覆盖 Bearer/directBasic 两条传输路径，违反 §5.1 T38-05「两条路径均覆盖」。另 T38-04 断言未校验 realm 段（见 P2-1）。
3. ③T38-16 未断言 auth_realm_denied_total 不双计不吞计 → **已关闭**：metrics/auth.go:100-101 新增 `AuthRealmDeniedTotal()`；auth_suppression_test.go:446,451-453,462-464 断言首次拒绝 +1、抑制命中保持 +1 不变，并配 :454-457,:465-468 的 `AuthFailSuppressedCounts()` 断言；plan §7 要求的跨 realm 隔离与两处 negCache 键含 realm 断言仍未落在 T38-16（并入 P2-6）。
4. ④C1 含白名单外 gateway.go → **树级已关闭、提交级未关闭**：`git diff v3.5.37..HEAD -- internal/gateway/gateway.go` 为空（74f0736 删除 af4e38a 加的 `authFail: newAuthFailCache()`，改由 registryprivate.go:227-234 `authFailFor()`+`sync.Once` 惰性初始化）；但 af4e38a 与 74f0736 两个提交仍各自改动 gateway.go，plan §4 C1 白名单不含该文件，且 PLAN-FREEZE-G1.txt:23 增补 addendum 后 :25 又称「no longer needed」，自相矛盾。G4-11 逐提交 `git show --stat` 机械判定有失败风险（见 P1-2）。
5. ⑤T38-14 RangeCap 断言恒真 → **未关闭**：auth_suppression_test.go:398-417 仍是在独立新增 source 行 `cap-src` 上设 `range_cap=1, range_at=12345`（:402-408），随后请求指向 `registry.test`；gateway.go 全文件无 `ListSources`/sources 表读取（仅 :996 注释提及 base_url），该行与请求路径无关联，断言无论实现如何都恒真。仅把 `range_cap` 断言扩成 `range_cap+range_at` 未解决空转。
6. ⑥release_target_test 函数名未用冻结名 → **已关闭**：internal/version/release_target_test.go:9,19 现为 `TestReleaseTarget` / `TestReleaseTargetRejectsBaseline`，与 §6.3 一致；errata 已登记于 PLAN-FREEZE-G1.txt:24。

## 发现
[P1] internal/gateway/auth_suppression_test.go:220-261（T38-05）— 未关闭，T38-05 仍缺 Bearer 与 directBasic 两条传输路径覆盖 — 证据：:221-239 只测 authFailCache 的 CredGen/realm 隔离；:240-260 用 `newNegCache()` 与手造字符串 `k1/k2` 测 negCache 容量/过期/CredGen，未发起任何真实 Bearer 或 directBasic 请求（对比 T38-04 :172-207 已双路径），不满足 §5.1 T38-05「Bearer 与 directBasic 两条路径均覆盖」；修法：复用 T38-04 的 fixtures，构造同 Host 不同 `CredentialView.Generation`/凭据上下文，分别断言 Bearer 与 directBasic 两路径的 negCache 键与隔离（含 realm 段）。

[P1] internal/gateway/gateway.go（af4e38a:319 增、74f0736:319 删）、docs/evidence/3.5.38/g1/PLAN-FREEZE-G1.txt:23,25 — 提交级未关闭，C1 白名单与 errata 自相矛盾，G4-11 风险 — 证据：af4e38a 与 74f0736 的 `git show --stat` 均含 gateway.go，而 plan §4 C1 白名单仅列 authfail.go/registryprivate.go/metrics/auth.go/auth_suppression_test.go；errata L23 增补 gateway.go 为 C1 白名单，L25 又声明「whitelist addendum above no longer needed」，机械判据无法确定该提交是否越界；修法：保留 L23 作为持久 errata 并删去 L25 撤销句，明确「af4e38a 与 74f0736 中 gateway.go 的净效果为 0，按白名单例外登记」；或重排 C1 提交使 gateway.go 完全不出现（会改写已提交历史，需主控裁决）。

[P1] internal/gateway/auth_suppression_test.go:398-417（T38-14）— 未关闭，RangeCap 断言仍恒真 — 证据：:402 新增的 `cap-src` source 与 :409 请求所用策略上下文无绑定，请求路径不读写该行（gateway.go 无 sources 表查询），:410-416 读回 `range_cap/range_at` 必等于 :406 写入值；§5.1 T38-14 要求「认证失败不改写 Range 能力记录」须作用于被请求上下文对应的源；修法：把被请求 Host 绑定到该 source 行（或断言请求实际命中的 sourceID），并在认证失败路径前后对比该行 range_cap/range_at，必要时在认证失败分支加负面验证（故意写入错误值应被测试捕获）。

[P2] internal/gateway/auth_suppression_test.go:171-207（T38-04）— 新发现，negCache 断言未覆盖 realm 段 — 证据：:181 仅断言 `strings.Contains(k, "|basic|") && strings.Contains(k, scopeA) && strings.Contains(k, "|pg0|cg1")`、:201 仅断言 `|bearer_token_basic|`+scopeT+pg/cg；旧格式 `host|basic|scope|pg|cg` 同样满足这些条件，无法捕获 P1-1 回归；修法：按 :870 与 :437 的确切格式断言 `host|basic|<realm>|scope|pg|cg` 与 `host|<mode>|<realm>|scope|pg|cg`，并对同 scope 不同 realm 的键不互相 blocked 断言。

[P2] internal/gateway/registryprivate.go:429-431,464-465,529-530 与 :892-895 — 未关闭（部分修复），成功清除只在 directBasic 收窄为 `<400`，提交说明「成功清除仅 <400」与代码不符 — 证据：`authOutcomeSuccess`（:237）仅用于 directBasic（:892）；匿名 Bearer（:429 `!=401 && !=403`）、ModeBasic（:464 在 401/403 早退后无条件）、ModeBearer（:530 同理）在 404/410/5xx 后仍 `af.clear(scopeKey)`，与 plan §3.1 L53「404/410/5xx 不清除」冲突（计划状态表与 L53 本身有矛盾）；修法：四处统一使用 `authOutcomeSuccess(out.StatusCode)`，并补 5xx/404 不清除断言。

[P2] internal/gateway/registryprivate.go:259-269,312-316,366-367,385-397 — 未关闭（部分缓解），`hasCredFor` 判据与 `credential()` 门禁不等价且校正时机滞后 — 证据：:385-397 在 `authSnapshot` 后按真实 hasCred 校正 scopeKey 并复查 suppression，但唯一写抑制表的 `af.fail(scopeKey, ch.Realm)` 在 :367（realm 拒绝早退）先于校正；候选源/IdentityOfficial/RequireToken/四个 CredentialHostKey 不满足时 `hasCredFor` 仍可 true，导致 realm deny 写入含 cg 的匿名路径键；且校正复查发生在已发一次上游 401 之后，仍会漏一次探测；修法：将抑制键形态统一由 `authSnapshot` 的真实 hasCred 决定后再 `af.fail`，或让 `hasCredFor` 复用 `credential()` 判据。

[P2] internal/gateway/registryprivate.go:239-256,870 — 新发现，Basic realm 解析兜底常量与真实 realm 可能碰撞且解析口径与 Bearer 不一致 — 证据：Challenge 无 `realm=` 时 `basicChallengeRealm` 返回字面量 `"basic"`，而真实 `WWW-Authenticate: Basic realm="Basic"` 经 `normalizeRealmKey`（:734-740）小写归一也得到 `"basic"`，两类不同授权上下文共享 negKey；同时 Bearer 路径用 `v2auth.ParseChallenge`（internal/v2auth/auth.go:76-106）的 splitParams 解析，Basic 路径用独立正则式子串查找，未复用同一解析器；修法：缺失 realm 时用带前缀哨兵（如 `<no-realm>`）避免与合法 realm 碰撞，或统一 challenge 参数解析函数。

[P2] internal/gateway/authfail.go:120-139 — 未关闭，容量淘汰不同步 `c.idx` — 证据：`delete(c.m, oldestKey)` 后未清理 `c.idx[scope]` 中对应 realm，仅靠 `suppressed()`（:61-90）惰性自愈；`idx` 在淘汰后瞬时指向已删主键，scope 条目可能累积；修法：淘汰时同步删除 `c.idx` 中对应 realm，集合空时删 scope 键。

[P2] internal/gateway/auth_suppression_test.go:131-142（T38-02）、313-317（T38-09）、372-396（T38-13）、441-469（T38-16 额外项）、internal/runner/prune_source_events_test.go（T38-23）— 未关闭，多条具名测试断言弱于 §5.1/§5.2 — 证据：T38-02 仅单测 cache fail→clear，未经传输层验证有效凭据成功清除；T38-09 未断言 `metrics.SourceNeutral`；T38-13 未捕获日志，DB 仅 `ListSources` 非字节级 grep；T38-16 未断言跨 realm 隔离与 negCache 两处键含 realm（plan §7）；T38-23 直接调 `e.pruneDaily` 未断言 `Loop` 调用点；修法：按 §5.1/§5.2「必须断言」列逐项补齐。

[P2] internal/gateway/registryprivate.go:227-234 与 auth_suppression_test.go:126,287,308,380,429-431 — 新发现，惰性初始化与测试直接读 `tr.authFail` 并存 — 证据：`authFailFor()` 通过 `authFailOnce` 惰性写 `t.authFail`，生产路径均经 :317 初始化；但测试多处直接访问 `tr.authFail.m`（:380,431）或 `.len()`/`.suppressed()`（nil-safe，authfail.go:62,95,181），若未来新增未先调用 RoundTrip 的直接读将 nil panic，且并发读写字段无同步；修法：测试统一通过 `tr.authFailFor()` 获取指针，或在构造 transport 时于单测内显式初始化。

## 已核实（PASS 项）
- 上轮 P1 ①（directBasic 键含 realm）、③（auth_realm_denied_total 不双计不吞计）、⑥（release_target_test 冻结函数名）确已关闭；上轮 P2 scripts/gen_candidate_identity.py:78 `--tag` 默认值变更已由 PLAN-FREEZE-G1.txt:24 登记。
- 快速测试实测：`go test -count=1 -run '^TestAuthFail' ./internal/gateway` → `ok github.com/zggnh12345/mirror-lens/internal/gateway 0.484s`（未跑全量 go test，遵守 G4 并行约束）。
- 抑制检查点在 registryprivate.go:308-334，发任何上游请求之前；`policy.Allows` 判定（:366-369）未被跳过，抑制仅返回合成 401 `auth_backoff`；主 negKey（:437）含 `mode|realm|scope|pg|cg`，directBasic negKey（:870）含 `basic|realm|scope|pg|cg`，无 Host-wide 键残留；容量 256、30s→5m 退避、同键 singleflight（:317-334）与不写 RangeCap/源健康均保持。
- F03：`PruneSourceEvents() error`（store/sources.go）、runner 每日块接线与失败日志（runner.go）未见本轮回归；C3 benchmark（stale_bench_test.go）与 C4 版本常量 3.5.38 未见本轮回归。
- 工作树干净：`git status --porcelain -- . ':(exclude)docs/evidence'` 为空；新增指标 `auth_realm_denied_total` 读数接口无标签基数问题；未见明文凭据/Token 入键或日志。

## NOT_VERIFIED
- 未跑全量 go test、race、gofmt/vet、rollback 等 G4 门禁（主控后台执行中）；仅跑 `-run '^TestAuthFail'`。
- 生产环境 401/realm 拒绝 URL 与 allowlist 配置（无生产访问，同 G1 残余风险）。
- T38-14 修复后能否真正捕获对被请求源 RangeCap 的误写（当前测试无法捕获，需实现侧配合修改）。
