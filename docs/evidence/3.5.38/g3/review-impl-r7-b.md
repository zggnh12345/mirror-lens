VERDICT=PASS P0=0 P1=0 P2=4

# G3 r7-B 独立挑刺复核：r6 P1/P2 修复与并发/取消语义

- 审查人：独立审查 B（未参与实施，只读复核；仅写本报告，探针放 `/opt/data/cache/scratch` 用 `go test -overlay` 执行，未改仓库代码）
- 仓库：`/opt/data/repos/mirror-lens`，分支 `release/3.5.38`，HEAD=`42fc904`，C1=`47e48f7`
- 工作树 `git diff 47e48f7 -- internal/gateway/{authfail.go,registryprivate.go,auth_suppression_test.go}` 为空：本轮审查对象即 C1 中 r6 修复后的 4 文件实现
- 依据：任务书 R0.11 §3.1/§5.1/§8.1、`docs/3.5.38-plan.md` §3.1/§4/§6、`docs/evidence/3.5.38/g3/review-impl-r6-a.md`、`review-impl-r6-b.md`
- 实跑命令（仓库根目录，`PATH=/opt/data/tools/go/bin:$PATH TMPDIR=/tmp GOTOOLCHAIN=local GOFLAGS=-buildvcs=false`）：
  - `go test ./internal/gateway -run '^TestAuthFail' -count=1` → **21/21 PASS，`ok … 2.151s`，RC=0**
  - `go test -race ./internal/gateway -run '^TestAuthFail' -count=1` → PASS（`3.179s`）
  - `gofmt -l` 三文件 → 空；`go vet ./internal/gateway` → RC=0
  - `git show --name-only 47e48f7` → `internal/gateway/authfail.go`、`internal/gateway/registryprivate.go`、`internal/gateway/auth_suppression_test.go`、`internal/metrics/auth.go`，与 plan §4 C1 白名单逐项一致，无越权文件

## 一、结论摘要

r6 两条 P1 已实质修复且经 overlay 探针实测确认：等待者 ctx 取消可及时返回；同 scope 不再逐请求串行。r6 的 `dropLocked` + `goodUntil` + `normRealmCached` 修复未引入死锁、丢唤醒、重复 close、数据竞争或 allowlist 绕过；T38-11 并发 singleflight 与 T38-12 退避/淘汰未破坏。剩余 4 条均为非阻断 P2，集中在「指数退避修复对真实路径无效及其测试不具鉴别力」「goodUntil 1024 满后无淘汰」「4 个新单测未覆盖 P1-1/P1-2 回归」「缓存无淘汰」。`P0=0 P1=0`，判定 PASS。

## 二、重点项逐条核实

### 1) 死锁 / 丢唤醒 / 重复 close（`authfail.go:210-236`）
- `enter` 与 `leave` 全程持 `c.mu`；`leave` 在 `close(f.done)` 同一临界区内 `delete(c.inflight, sc)`，因此后续 `enter` 只会拿到新 `authFailFlight`，同一 channel 不可能被 close 两次（`authfail.go:218-234`）。
- follower 在 `enter` 中取得 `f.done` 后才释放 `c.mu` 进入 `select`（`registryprivate.go:420-426`）；若 leader 的 `leave` 先发生则 channel 已关闭、select 立即就绪，若后发生则 `close` 唤醒等待者；不存在丢唤醒。
- `defer af.leave(scopeKey)`（`registryprivate.go:432`）在 leader 返回/取消/panic 时均释放 inflight；defer 实参在注册时求值，后续 `scopeKey = realKey`（`:491`）不会造成 `leave` 键错配而遗留 inflight。锁序无环：`c.mu`、`keyMu`、`neg.mu` 从不嵌套持有。`-race` 子集 PASS。

### 2) ctx 取消是否及时返回（r6 P1-1）— 已修
- `registryprivate.go:421-426` `select { case <-wait: case <-req.Context().Done(): return nil, req.Context().Err() }`；follower 取消时不调用 `leave`，不阻塞 leader 释放。
- 探针 `TestR7BProbeFollowerCancel`（leader 持 inflight 阻塞）：follower 60ms 超时后 `elapsed=60.43ms` 立即返回（Gateway 层 502），未等待 leader。r6-A/B P1-1 已关闭。

### 3) 同 scope 并发不串行（r6 P1-2）— 已修
- 新 `enter/leave` 只让 leader 持 inflight，`leave` 关闭 `wait` 后所有 follower 并发放行；`good(scopeKey)` 直通进一步跳过 gate（`registryprivate.go:418-434`）。
- 探针 `TestR7BProbeConcurrentPublic200`（4 个同 scope 不同 tag、上游 80ms、无 401 challenge）：`elapsed=187ms, maxInflight=3, srvHits=4`（旧 Cond 实现为 `402ms, maxInflight=1`）。
- 探针 `TestR7BProbeGoodAfterAuthSuccess`（预置 good）：`elapsed=106ms, maxInflight=4, srvHits=4`。r6-A/B P1-2 已关闭。
- 注意：纯 200 匿名路径从不调用 `af.clear`（`clear` 仅在 401 challenge 后的 `:530/:566/:633/:998`），故 `goodUntil` 不置位，但每个并发突发仅有一个 leader 等待，其余在 leader `leave` 后并发放行，不构成逐请求串行。

### 4) good 标记与 fail 的竞态 / 安全语义
- `af.suppressed(scopeKey)` 在 `af.good(scopeKey)` 之前执行（`registryprivate.go:414` vs `:419`），抑制期内不会因 good=true 绕过；follower 唤醒后也重查 `af.suppressed`（`:427`）。
- 唯一 `af.fail` 调用点在 `policy.Allows(ru)` 拒绝之后（`registryprivate.go:466-467`）。good 直通或唤醒后的请求仍会执行匿名预检与 `policy.Allows` 判定；`directBasic` 路径不写 authFail 表且仍走凭据门禁（`:960-1000`）。因此不存在绕过 allowlist 放行。
- 并发窗口：A 走 good 直通放行后，B 对同 scope 写入 `fail`，A 仍会多发一次上游预检；随后 A 自身 realm 判定仍拒绝并叠加 `fail`。属于有界重复探测，不改变终态安全语义。`clear(sc)` 清空 scope 下全部 realm 并置 good（`authfail.go:195-208`）可能清掉另一 denied realm 的条目（沿用 r6-B P2-4），后续请求重新 `policy.Allows` 拒绝并重新抑制，fail-safe。

### 5) cap 上限与内存
- `fail` 先清过期再按 `until` 最早淘汰，且 `dropLocked` 同步清理 `idx`（`authfail.go:85-93, 146-192`）；`suppressed` 过期清理亦走 `dropLocked`（`:119`）。`len(c.m) ≤ cap=256`，且 `idx` 中每个 realm 均对应 `m` 中的条目（`TestAuthFailIdxCleanedOnEviction:647-662` 实测 `idxLen ≤ 2`），r6-A/B P2-1 已关闭。
- `goodUntil` ≤1024、`scopeCache/negKeyCache` ≤1024、`realmNormCache` ≤256、`negCache` ≤256，内存有界；但多个表均只计数截断不淘汰（见 P2-2/P2-4）。

### 6) T38-11 / T38-12 未破坏
- `TestAuthFailConcurrentSingleflight`（`auth_suppression_test.go:436-452`）：8 并发同上下文 realm 拒绝，`up.anon == 1` PASS；`TestAuthFailEvictionReauthOnly`（`:454-479`）：TTL 过期/容量淘汰后仅重新认证、不返回 200 PASS。
- `normRealmCached`（`registryprivate.go:270-288`）为 `negKeyCached`（`:291-310`）提供归一化 realm 作为 map key，等价 realm 变体共享槽位；`normalizeRealmKey` 为纯函数，输出字符串与旧实现一致，r6-B P2-3 的归一化重复占槽已修复。

## 三、Findings（P2）

**[P2-1] 「指数退避修复」对真实 RoundTrip 路径无效，新增测试不具鉴别力**
- 位置：`internal/gateway/authfail.go:155-161, 191`；`internal/gateway/registryprivate.go:414, 467`；`internal/gateway/auth_suppression_test.go:626-645`
- 证据：`fail` 先读旧 `e := c.m[k]`（`:156`）确可保留 TTL 内的 `failures`，但真实路径每次 `fail` 前必经 `af.suppressed(scopeKey)`（`registryprivate.go:414`），而 `suppressed` 对过期条目调用 `dropLocked` 删除主键（`authfail.go:119`）；因此跨 30s TTL 后的下一次失败仍读到零值 `failures=1`，退避恒为 30s。探针 `TestR7BProbeBackoffAcrossTTL` 实测：`after TTL expiry + suppressed + fail: failures=1 until-base=30s`。新增 `TestAuthFailBackoffEscalates` 在冻结时钟下连续两次 `fail`、不调用 `suppressed`，旧 C1 的「先删过期再读」实现同样可通过，未验证该修复。
- 影响：plan §6「TTL 过期 → 重新认证」允许过期后重探测，故不阻断放行语义；但「30s→5m 指数退避」在跨 TTL 连续失败场景未生效，且测试给出虚假覆盖。修法：若需跨 TTL 累计退避，在 `suppressed` 过期清理时保留 `failures` 计数（或 `fail` 从独立失败计数表读取）；同时补经 `suppressed` 的集成测试。

**[P2-2] `goodUntil` 1024 上限无淘汰，冷 scope 过期后永久占位使直通失效**
- 位置：`internal/gateway/authfail.go:128-143, 205-207`
- 证据：`clear` 仅在 `len(c.goodUntil) < 1024` 时写入（`:205`）；过期条目只在 `good(sc)` 被同一 scope 查询时删除（`:141`）或 `fail(sc)` 时删除（`:191`）。冷 scope 过期后不再被查询便永久占位。探针 `TestR7BProbeGoodUntilSaturation`：写入 1024 个 scope、时钟推进 1 小时后对新 scope `clear` → `good=false`，`len(goodUntil)=1024`。
- 影响：内存仍有界（≤1024），但达到 1024 后新成功 scope 永久拿不到 recent-success 直通，退化为每次走 `enter/leave` gate；在 30s 内超过 1024 个不同 scope 成功的高基数场景下可复现。修法：插入前按 `until` 清理过期项或按过期时间淘汰最早条目。

**[P2-3] 4 个新增单测仅为 cache 内部方法断言，缺少 r6 两条 P1 修复的回归守卫**
- 位置：`internal/gateway/auth_suppression_test.go:626-707`（`TestAuthFailBackoffEscalates` / `IdxCleanedOnEviction` / `GoodSkipsGateAndClearsOnFail` / `WaitChannelClosesOnLeave`）
- 证据：`^TestAuthFail` 全套件无 `req.Context().Done()` 取消断言、无同 scope 并发重叠断言、无 `good` 在 `RoundTrip` 中直通 gate 的断言（grep `Context().Done|WithTimeout|WithCancel` 在 `auth_suppression_test.go` 仅命中 `enter` 单测）。r6-A/B P2-8 关于「缺并发取消/串行化断言」只被部分关闭（`TestAuthFailConcurrentSingleflight` 仍覆盖 deny 路径）。
- 影响：探针已证明当前实现正确，但未来把 `enter` 改回不可取消或串行化不会被冻结测试捕获。修法：将探针场景固化为具名测试（follower 在 leader 阻塞时取消应立即返回；4 同 scope 成功请求 `maxInflight > 1`）。

**[P2-4] `normRealmCached` 等热路径缓存仍只计数截断、无淘汰与字节上限（沿用 r6-B P2-2）**
- 位置：`internal/gateway/registryprivate.go:249-267, 270-288, 291-310`
- 证据：`realmNormCache` 256 槽、`scopeCache`/`negKeyCache` 1024 槽，满后仅跳过写入（`if len(...) < N`），无 LRU/TTL；`raw realm` 来自上游 `WWW-Authenticate`、path 来自请求 URL，单条字节数无上限。
- 影响：正确性无问题（归一化纯函数、缓存键已覆盖全部输入），但早期冷门/长值占满后热路径优化失效，且上游可通过超长 realm 放大常驻内存。修法：过期/LRU 淘汰并限制入键长度。

## 四、已核实（只读实测）

1. HEAD=`42fc904`，C1=`47e48f7`；C1 白名单 4 文件与 plan §4 完全一致。
2. `go test ./internal/gateway -run '^TestAuthFail' -count=1` 21/21 PASS；`-race` 同范围 PASS；gofmt/vet 干净。
3. `enter/leave` 无死锁、无丢唤醒、无重复 close；`authFailPtr` CAS 初始化无竞争；`idx` 随 `m` 同步清理，cap 生效。
4. 等待者 ctx 取消及时返回（探针 60.43ms）；同 scope 并发请求不逐请求串行（探针 `maxInflight=3`/`4`）。
5. good 直通不会绕过 `policy.Allows` 或 `af.suppressed`；`fail` 与 `good/clear` 交错仅导致有界重探测，不放行鉴权。
6. T38-11 并发 singleflight、T38-12 淘汰/过期只重认证均保持 PASS。

## 五、NOT_VERIFIED

- 全量门禁（`go test ./...`、`-count=20`、全量 `-race`、静态构建、身份脚本）属 G4 范围，未跑。
- G6 性能基准（allocs/op、并发吞吐）属 G6 范围，未跑。
- 工作树已有的 `docs/evidence/3.5.38/g4/*` 未提交改动、未跟踪 `config.yaml` 与 `docs/evidence/3.5.38/g6/` 与 C1 代码无关，未纳入本轮判定。
