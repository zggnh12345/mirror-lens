VERDICT=PASS
P0=0 P1=0 P2=4
审查对象：/opt/data/repos/mirror-lens 分支 release/3.5.38，HEAD b27f841；基线 v3.5.37；范围 203815b（C1）、39dee54（C2）、dac9d90（C3）、e3e12c3（C4）、b27f841（C5 docs-only）。
依据：任务书 R0.11 §2/§3.1/§3.2/§5.1/§5.2/§6、docs/3.5.38-plan.md、docs/evidence/3.5.38/g3/review-impl-r2-a.md。独立审查人 A（未参与实现，只读）。

## 上轮 P1 逐条核实
1. ①T38-14 RangeCap 断言恒真 → **已关闭**：auth_suppression_test.go:436-446 新增真实预检路径断言，用 httptest 401 上游 + `scheduler.Candidate{ID:1, RangeCap:-1, RangeAt:0}`（:442）调用 `g.probeTarget`（:443），随后断言 `c.RangeCap==-1 && c.RangeAt==0`（:444-446）。probeTarget（parallel.go:1331-1398）仅在 200（:1377）或 206（:1397）调用 `noteRangeCap`，401 走 :1357-1382 早退；若认证失败路径误写候选 RangeCap，该断言必捕获，非恒真。原 DB 子断言（:447-465）仍空转，降为 P2-1。
2. ②T38-05 未覆盖 Bearer/directBasic 两条传输路径 → **已关闭**：T38-05（auth_suppression_test.go:223-297）在 :271-296 新增两条真实传输路径 fixture：directBasic 经 `newPrivFixture` + `fb.do`（:272-276），断言 negCache 精确键 `%s|basic|registry|<scope>|pg0|cg1`（:278-281）；Bearer 经 `newPrivFixture` + `ft.do`（:282-286），在 `trt.neg.m` 中匹配 `|bearer_token_basic|`+scope+`|pg0|cg1`（:288-295）。符合 §5.1 T38-05「两条路径均覆盖」；Bearer 断言未含 realm 段与传输层跨 CredGen 隔离未直接演练，降为 P2-2。
3. ③历史提交 gateway.go 越白名单 + 74f0736 混提交导致 revert 冲突 → **已关闭**：历史已重排，`git log v3.5.37..HEAD -- internal/gateway/gateway.go` 为空，`git diff v3.5.37..HEAD -- internal/gateway/gateway.go | wc -l` = 0；74f0736 不在当前历史。逐提交 `git show --name-only` 与 plan §4 白名单完全一致：C1=203815b 仅 auth_suppression_test.go/authfail.go/registryprivate.go/metrics/auth.go；C2=39dee54 仅 4 个 store/runner 文件；C3=dac9d90 仅 stale_bench_test.go；C4=e3e12c3 仅 version.go/release_target_test.go/main_r4_test.go/gen_candidate_identity.py；C5=b27f841 仅 `docs/evidence/3.5.38/**`（非证据路径 0 个）。五个提交 `git show <c> | git apply -R --cached --check` 全部 OK（含 C5；工作区 `g4-04-test.json` 的 M 状态为 G4 后台并发写入，与提交无关，已排除）。

## 发现
[P2] internal/gateway/auth_suppression_test.go:447-465（T38-14 DB 子断言）— 仍恒真 — 证据：:451 新增的 `cap-src` source 未与被请求的 Host/PolicySnapshot（`registry.test`/denyRealmPolicy）绑定，请求路径不读写该行（gateway.go 无 sources 查询），:463-465 读回值必等于 :455 写入的 1/12345 — 修法：把 source 行绑定到请求实际命中的 sourceID，或删去该空转子断言、只保留 :442-446 的真实候选断言。

[P2] internal/gateway/auth_suppression_test.go:195-210（T38-04）、282-296（T38-05）— Bearer 路径 negCache 断言不含 realm 段，且传输层仅用单一代次（cg=1）未演练跨凭据上下文隔离 — 证据：:204 与 :290 只匹配 `|bearer_token_basic|`+scope+`|pg0|cg1`，旧格式 `host|mode|scope|pg|cg` 亦可通过；跨 CredGen 隔离仅由 :244-270 手造字符串键覆盖 — 修法：按 registryprivate.go 实际格式断言 `host|bearer_token_basic|<realm>|<scope>|pg0|cg1`，并补一组同 Host 不同 Generation 的 Bearer/directBasic 请求断言互不 blocked。

[P2] internal/gateway/auth_suppression_test.go:534-537（T38-16 跨 realm 隔离）— 负向断言空转 — 证据：只查未创建的 `authFailMainKey(sk, "https://other.example/token")` 不在 map 中，恒为真；未构造第二 realm 的真实写入/查询来验证不共享 — 修法：用另一 realm 写入后断言原 scope 不被误命中，或对同 scope 双 realm 逐 realm 查表。

[P2] docs/evidence/3.5.38/g1/PLAN-FREEZE-G1.txt:2 — 冻结记录 `frozen_at: $(date -Iseconds)` 为未展开字面量（非本轮 5 提交引入，b27f841 仅追加 :23 errata）— 证据：文件第 2 行字面保留 shell 替换串，无实际时间戳 — 修法：归档时回填真实 ISO 时间或注明生成方式。

## 已核实（PASS 项）
- 上轮 P1 ①（T38-14）、②（T38-05）、③（C1 白名单/混提交/revert）均确认关闭；本轮无新 P0/P1。
- 快速测试实测：`go test -count=1 -run '^TestAuthFail' ./internal/gateway` → `ok github.com/zggnh12345/mirror-lens/internal/gateway 1.489s`（未跑全量，遵守 G4 并行约束）。
- C1 提交内无 gateway.go；白名单 5 提交逐一核对与 plan §4 一致；C5 为 docs-only（19 个文件全在 `docs/evidence/3.5.38/**`），五个提交均可干净反向 apply（`--cached --check`）。
- F02 关键不变量未见回归：抑制键含 realm/scope/pg/cg（registryprivate.go negKey 与 directBasic 两处）、`auth_realm_denied_total` 首次+1 且抑制不双计（T38-16 :494-517）、跨 realm 条目主键含 realm（:518-533）、容量 256/TTL/singleflight 保持。
- F03（PruneSourceEvents 返回 error + runner 每日块接线日志）、C3 benchmark、C4 版本常量 3.5.38 与上轮一致，未见回归。
- 工作树状态：仅 `M docs/evidence/3.5.38/g4/g4-04-test.json`（G4 后台运行写入，本次审查未改动任何代码/提交）。

## NOT_VERIFIED
- 未跑全量 `go test`、`-race`、gofmt/vet/build、实际 revert 执行（仅 `git apply -R --cached --check` 干跑），由主控 G4 后台门禁覆盖。
- 生产环境 401/realm 拒绝 URL 与 allowlist 配置（无生产访问，同 G1 残余风险）。
