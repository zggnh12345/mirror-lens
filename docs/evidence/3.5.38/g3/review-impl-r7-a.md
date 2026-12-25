VERDICT=PASS P0=0 P1=0 P2=10

# G3 实现审查（r7-A）：C1 amend 47e48f7 后复核（ctx 取消 + recent-success 直通 + P2 修复）

- 审查人：独立审查 A（未参与实施，只读复核；仅写本报告）
- 仓库/分支：`/opt/data/repos/mirror-lens`，`release/3.5.38`；HEAD=`42fc904`，C1=`47e48f7`（父 `ed6fb56`，旧 C1 `f81fe1b` 仅作行为对照）
- 代码基线：`v3.5.37` = `55aa964bef6bdacef2730e6c18cabe5b4a387034`
- 依据：任务书 R0.11 §3.1/§4.2/§8.1、`docs/3.5.38-plan.md` §3.1/§6、`docs/evidence/3.5.38/g3/review-impl-r6-a.md`、`review-impl-r6-b.md`
- 实跑命令（仓库根，`PATH=/opt/data/tools/go/bin:$PATH TMPDIR=/tmp GOTOOLCHAIN=local GOFLAGS=-buildvcs=false`）：
  - `go test ./internal/gateway -run '^TestAuthFail' -count=1` → `ok github.com/zggnh12345/mirror-lens/internal/gateway 0.530s`，RC=0（21/21 PASS，含 17 冻结具名 + 4 新增具名）
  - `go test -race ./internal/gateway -run '^TestAuthFail' -count=1` → `ok ... 3.149s`，RC=0
  - `gofmt -l internal/gateway` → 空输出，RC=0；`go vet ./internal/gateway ./internal/metrics` → 空输出，RC=0
  - 独立 overlay 探针（scratch `/opt/data/cache/scratch/r7_probe_test.go`，未改仓库）：`go test -overlay=... -race ./internal/gateway -run '^TestR7Probe' -count=1 -v` → 3/3 PASS，RC=0

## 一、结论

r6-A/B 两条 P1 均已真正关闭，无新增 P0/P1：

1. **P1-1（ctx 取消）已关闭**：`sync.Cond` 已移除，`enter(sc)` 返回 `(leader bool, wait <-chan struct{})`（`internal/gateway/authfail.go:212-224`），`leave` 在 `c.mu` 下 `close(f.done)` 并删除 inflight（`:226-236`）；`RoundTrip` 等待者以 `select { case <-wait: case <-req.Context().Done(): return nil, req.Context().Err() }` 响应取消，取消时不 `defer leave`（`internal/gateway/registryprivate.go:419-434`）。探针实测：leader 持 flight 阻塞期间，follower 在 40ms 取消 ctx，`elapsed=40.46ms err=context canceled`，立即返回。
2. **P1-2（同 scope 严格串行）已关闭**：`leave` 关闭 channel 后全部同 flight 等待者同时唤醒（`authfail.go:226-236`），不再有 `for inflight>0 { Wait() }` 逐请求抢锁链；`goodUntil` 30s recent-success 直通进一步跳过 gate（`authfail.go:128-143`、`:195-208`；`registryprivate.go:418-434`）。探针实测：先 `clear` 标记 good 后 4 并发同 scope `maxInflight=3`；即使未标记 good 的 4 并发直接 200 也达到 `maxInflight=2`（首波等 leader 一次 RTT，随后并发放行），不再出现 r6 的 `maxInflight=1` 全串行。

P2 修复核验：`dropLocked` 同步清理 `idx`（`authfail.go:84-93`），`fail` 过期清理/容量淘汰均走 `dropLocked`（`:157-161`、`:183`）、`suppressed` 过期清理亦同（`:119`），`idx` 与 `m` 维持双射、`len(idx) ≤ len(m) ≤ cap(256)`；`fail` 先读旧条目再清其他过期项，连续同键退避 30s→60s→…→5m（`:152-172`）；`negKeyCached` 引入 `normRealmCached` 归一化 realm 作缓存键与输出（`registryprivate.go:270-310`），r6-a P2-7 关闭。4 个新增具名测试见 `auth_suppression_test.go:626-707`。

## 二、ctx 取消 / leader-follower 唤醒 / good 标记竞态

- **无丢唤醒/双重关闭**：`enter` 与 `leave` 均在 `c.mu` 下操作 `c.inflight`；`leave` 关闭后即刻 `delete`，同一 flight 只可能关闭一次；新 leader 建新 channel，旧 waiter 持有已关闭旧 channel，唤醒后并发继续（`authfail.go:212-236`）。
- **取消路径正确**：`select` 命中 `req.Context().Done()` 时直接 `return nil, req.Context().Err()`，不调用 `leave`，不干扰 leader 的 inflight（`registryprivate.go:422-426`）。
- **good 标记竞态无放行风险**：`good` 与 `clear`/`fail` 均持 `c.mu`（`authfail.go:128-143`、`:191`、`:195-208`）；`clear` 置 `goodUntil` 并清 m/idx，`fail` 撤销 `goodUntil`。若请求在 `good` 返回 true 后 leader 才 `fail`，该请求仍先过 `suppressed` 检查（`registryprivate.go:414`），未命中则自发上游并进入 `policy.Allows` 判定（`:466-469`），不会绕过 realm 白名单。follower 唤醒后也再查一次 `suppressed`（`:427-430`），失败波次不会重复打上游。
- **`-race` 探针**：`TestR7ProbeGoodRace` 8 goroutine × 200 轮并发 `clear/fail/good/enter/leave/suppressed` 无数据竞争、无死锁。
- **并发粒度与指标**：`metrics/auth.go` 在 `ed6fb56..47e48f7` 未变，首次 realm 拒绝计 `AuthRealmDenied`、抑制命中计 `AuthFailSuppressed("realm_denied")` 的口径保持；键/值不含凭据或 Token。

## 三、idx 与 cap

- `authFailCache.m` cap=256（`authfail.go:65`），新键且满时按最早 `until` 淘汰并 `dropLocked`（`:173-186`）；`suppressed` 过期清理（`:107-120`）、`fail` 过期清理（`:157-161`）、`clear`（`:201-204`）均同步维护 `idx`。`TestAuthFailIdxCleanedOnEviction`（`auth_suppression_test.go:647-662`）实测 cap=2、6 不同 scope 后 `len(m)≤2 && len(idx)≤2`。r6-a P2-1 / r6-b P2-1 关闭。
- `negCache.cap=256` 与 `scopeCache/negKeyCache` 1024、`realmNormCache` 256 均为计数有界（见 P2-7）。

## 四、白名单与实跑

- `git show --format= --name-only 47e48f7`：`internal/gateway/authfail.go`、`internal/gateway/registryprivate.go`、`internal/gateway/auth_suppression_test.go`、`internal/metrics/auth.go` —— 与 `docs/3.5.38-plan.md` §4 C1 白名单逐项一致，无越权文件。
- `git diff --name-only ed6fb56 47e48f7` 仅前 3 个文件（均在白名单内）；`47e48f7..HEAD` 的非证据改动为 C2/C3/C4 白名单文件（r6-a 已核）。工作树非证据区仅未跟踪 `config.yaml`（未提交，沿用观察）。
- 实跑如上：21/21 `TestAuthFail*` PASS，`-race` PASS，`gofmt -l internal/gateway` 空输出。

## 五、Findings（P0=0, P1=0, P2=10）

**[P2-1][新] 非 Challenge 的 200 直通路径不置 recent-success**
- 位置：`internal/gateway/registryprivate.go:442-444`（`resp.StatusCode != 401 && != 403` 直接 `return resp, nil`）；`af.clear` 仅在 `:530`、`:566`、`:633`、`:998` 调用。
- 证据：探针 `TestR7ProbeCancelAndNoSerialization` 中 leader 直接 200 返回后 `af.good(sc)==false`。公开/匿名 200 直通的 Registry 永不标记 good，每批请求仍须经 `enter/leave` 等一次 leader RTT（`good()`+`suppressed()`+`enter()` 每次加 `c.mu`）。因 channel flight 会同时放行 followers，不构成 P1 串行，但直通优化对该路径失效。修法：在 `:442-444` 对成功响应补 `af.clear(scopeKey)`（注意匿名/有凭据键形态）。

**[P2-2][新] `goodUntil` 满 1024 后无淘汰，新 scope 永久失去直通**
- 位置：`internal/gateway/authfail.go:128-143`、`:205-207`（`if len(c.goodUntil) < 1024`）。
- 证据：过期 `goodUntil` 只在该 scope 再次调用 `good(sc)` 或 `fail(sc, ...)` 时删除；`m` 的容量淘汰与 `clear` 不回收其他 scope 的 `goodUntil`。超过 1024 个曾成功但不再访问的 scope 后，新 scope 的 `clear` 无法写入 good 标记，退化为总是走 gate（内存有界但功能退化）。修法：写前按 `until` 清理过期项或改有界 LRU。

**[P2-3][新] good 直通下并发拒绝波次会快速顶满退避**
- 位置：`internal/gateway/authfail.go:146-192`（`e.failures++` 按每次调用累加）；`internal/gateway/registryprivate.go:419-434`、`:466-469`。
- 证据：good 标记跳过 gate 后，若上游 realm 轮换导致同波 N 个并发请求同时被 `policy.Allows` 拒绝，N 次 `fail` 在同一 wave 内把 `failures` 推到 ≥5，退避直接到 5m 上限（有 gate 时仅 leader 一次失败=30s）。fail-closed 无放行风险，但抑制时长过度放大。修法：按时间窗/波次去重 failures 计数或让被抑制 follower 不再调用 `fail`。

**[P2-4][新] 4 个新增测试为纯单元级，未覆盖 RoundTrip 取消/并发不串行**
- 位置：`internal/gateway/auth_suppression_test.go:626-707`（`TestAuthFailBackoffEscalates`/`IdxCleanedOnEviction`/`GoodSkipsGateAndClearsOnFail`/`WaitChannelClosesOnLeave`）。
- 证据：仅断言 `authFailCache` 内部状态；未断言 leader 阻塞时 follower 的 `RoundTrip` 返回 `ctx.Err()` 或同 scope 成功请求可重叠。本轮由 scratch overlay 探针补齐验证，但仓库测试矩阵未覆盖。修法：补 2 项 RoundTrip 级并发/取消测试。

**[P2-5][沿用 r6-b P2-5] `scopeKey` 启发式与 `authSnapshot` 修正后键可能不一致**
- 位置：`internal/gateway/registryprivate.go:409-412`、`:466-469`（`af.fail` 早于 `authSnapshot` `:476`）、`:486-497`（仅重查 `suppressed`，未按 realKey 重入 gate；`defer af.leave(scopeKey)` 捕获旧键）。

**[P2-6][沿用 r6-a P2-3 / r6-b P2-6] `basicChallengeRealm`/`indexRealmParam` 解析脆弱**
- 位置：`internal/gateway/registryprivate.go:315-354`（任意位置匹配 `realm=`、不识别 `realm =`、转义引号、缺 realm 回落 `"basic"`）。

**[P2-7][沿用 r6-b P2-2 / r6-a P2-6] 三个缓存有计数上限但无淘汰/字节上限**
- 位置：`internal/gateway/registryprivate.go:249-310`（`scopeCache` 1024、`negKeyCache` 1024、`realmNormCache` 256）；满后只跳过写入，早期冷门/长 path 长期占槽。

**[P2-8][沿用 r6-b P2-4] `clear(sc)` 清除该 scope 下全部 realm**
- 位置：`internal/gateway/authfail.go:195-208`；同 scope 不同 realm 的抑制条目可能被成功路径连带清掉（fail-safe，仅多一次重探测）。

**[P2-9][沿用 r6-a P2-6] 热路径残余开销**
- 位置：`internal/gateway/registryprivate.go:408`、`:473` 仍调用未缓存 `scopeFromPath`；`:410` 每请求 `hasCredFor`；`:414`/`:419`/`:420` 多次 `c.mu` 加锁。G6 性能对照仍由主控复测。

**[P2-10][沿用 r6-b P2-8/P2-9/P2-10] 既有口径细节**
- 位置：`registryprivate.go:537`/`:974` `negKey` 不含 `SourceID`（遵循 plan §3.1 冻结格式）；`internal/metrics/auth.go:101`、`:129` 保留测试钩子；`registryprivate.go:312-313` `authOutcomeSuccess(code<400)` 对 3xx 亦 clear。

## 六、NOT_VERIFIED

- 全量门禁（`go test ./...`、`-count=20`、全量 `-race`、静态构建、镜像与版本身份脚本）：G4 主控范围。
- G6 性能复测（含 `BenchmarkRegistryPrivateBypass` 与并发场景）：主控范围。
- 生产 realm/allowlist 配置与线上 401 观测：无生产访问。
- 工作树未跟踪 `config.yaml` 及 `docs/evidence/3.5.38/g4`、`g6` 未提交变更来源与处置：沿用观察，不纳入本轮判定。
