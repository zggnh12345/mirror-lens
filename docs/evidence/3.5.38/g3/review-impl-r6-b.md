VERDICT=CHANGES_REQUIRED P0=0 P1=2 P2=11
审查人：独立审查 B（3.5.38 G3 第六轮 r6-B「挑刺」复核，未参与实施）
绑定 SHA：HEAD = c2a6184（release/3.5.38）；C1 热路径 amend = ed6fb56（父 0953080；旧 C1 = f81fe1b 仅作行为对照）
基线：v3.5.37 = 55aa964bef6bdacef2730e6c18cabe5b4a387034
审查依据：任务书 R0.11 §3.1/§4.2/§8.1/§8.2、docs/3.5.38-plan.md §3.1/§4/§5/§6、docs/evidence/3.5.38/g3/review-impl-r5-b.md（沿用项对照）
只读：未修改仓库代码、未 commit；探针用 `go test -overlay` 放 scratch，仅写本报告。

====================================================================
零、结论摘要
====================================================================
本轮 amend 的零分配键（authFailScope/authFailKey 结构体）、sync.Cond singleflight、scope/negKey 1024 缓存、basicChallengeRealm 零分配，未引入数据竞争、死锁、越权放行、凭据/Token 入键或日志/指标泄露；C1 白名单与 17 个 TestAuthFail、gofmt 均通过。

但 sync.Cond 改造带来 2 条新增 P1：
- P1-1：`enter()` 等待不可取消，删除了旧实现的 `select ctx.Done`，直接违反冻结计划 §6「inflight 等待者按 ctx 取消处理」。
- P1-2：`enter()` 从「仅 leader 持锁、follower 结束后并发」变成「同 scope 全请求严格串行」，覆盖认证成功/匿名公开路径，造成同一仓库并发请求队头阻塞（实测 4 并发 402ms、maxInflight=1）。

====================================================================
一、问题 1：新的 P0/P1 排查（竞争/死锁/无界内存/键隔离/凭据泄露）
====================================================================
1.1 数据竞争：无新增（P0=0）
- `authFailCache` 所有字段访问均在 `c.mu` 下（internal/gateway/authfail.go:79-109、:112-156、:159-169、:172-196、:199-206）；`authFailPtr` 用 `atomic.Pointer` + CAS 惰性初始化（internal/gateway/registryprivate.go:183、:230-239）。
- `scopeCache`/`negKeyCache` 的读写均在 `keyMu` RWMutex 下（internal/gateway/registryprivate.go:184-186、:249-288）；`negCache` 在 `c.mu` 下（:91-167）；`metrics.authFailSup` 在 `authFailSupMu` 下（internal/metrics/auth.go:110-136、:207-221）。
- 锁序无环：`keyMu`、`c.mu`、`authFailSupMu` 从不嵌套持有；`negCache.fail` 持锁只调 `metrics.AuthNegativeCache`（atomic store，internal/metrics/auth.go:106）。
- 实测 `go test ./internal/gateway -run '^TestAuthFail' -count=1 -race` → `ok ... 3.192s`。测试内 `af.now = ...`（auth_suppression_test.go:471）等为无并发单测赋值，非生产竞争。

1.2 死锁：无锁序死锁；但 cond 等待不可取消/串行化构成 P1（见问题 2、P1-1/P1-2）
- `enter`(authfail.go:172-182) 在 `c.mu` 下调用 `cond.Wait()`（Wait 会释放 mu），`leave`(:184-196) 持 mu 改 `inflight` 后 `Broadcast`，无丢失唤醒；`RoundTrip` 用 `defer af.leave(scopeKey)`(registryprivate.go:396-397) 保证 panic/提前返回都释放。
- 无重入：`tokenEndpoint()`(registryprivate.go:194-202) 与 `t.base` 均不是本 transport；`directBasic`(:927) 调用的 `authFailFor().clear`(:965) 只短暂取 `c.mu`，此时 `enter` 已释放锁。

1.3 无界内存：无「新增」无界结构；沿用未修 P2-1
- `authFailCache.m` cap=256（authfail.go:58、:138-151），`negCache` cap=256（registryprivate.go:88、:130-142），`scopeCache`/`negKeyCache` 各 1024 条上限（:262、:283）——均为计数有界。
- 但 `authFailCache.idx` 无独立上限，且不随 `m` 过期/容量淘汰回收（authfail.go:119-123、:138-155）；仅在 `suppressed()`(:79-109) 或 `clear()`(:159-169) 针对同一 scope 时惰性清理。探针实测 `cap=2`、10 个不同 scope 后 `len(m)=2 len(idx)=10`。沿用 r5-b P2-8，本轮未恶化也未修，记 P2-1。
- `scopeCache`/`negKeyCache` 只限条目数不限字节、且满后不淘汰（问题 3 详述），记 P2-2。

1.4 键隔离：核心维度齐全，无 host/realm/scope/anon/CredGen/PolicyGen 缺失（P1=0）
- `authFailScope{SourceID,Host,Scope,PolicyGen,CredGen,Anon}`（authfail.go:18-25）+ `authFailKey.Scope/Realm`（:27-30）；`Host` 经 `normalizeHostKey`(:66、:71)，`Realm` 经 `normalizeRealmKey`(:75、:124)；匿名键 `Anon=true, CredGen=0` 与有凭据键结构不同，不会串扰。
- `negKey` 输出 `host|mode|normalizeRealmKey(realm)|scope|pg%d|cg%d`（registryprivate.go:278），两处调用 :504、:941 均含 realm/scope/pg/cg；不含 `SourceID`（与任务书 §3.1 第 3 条候选键有差距，但 plan §3.1 冻结格式如此），记 P2-8。
- `realm`/`scope` 参与 `|` 拼接未转义，理论上有键碰撞面（P2-3）；`clear(scope)` 清该 scope 下全部 realm，与跨 realm 隔离有张力（P2-4）。

1.5 凭据/Token 泄露：无（P0=0）
- 键、值只含 SourceID、归一化 host/realm、path 派生 scope、PolicyGen/CredGen；`authFailEntry.realm` 为归一化 realm（authfail.go:32-36、:127）；`metrics.AuthFailSuppressed(reason)` 为封闭枚举 `{realm_denied, other}`（internal/metrics/auth.go:114-126），`writeAuth` 只输出该枚举标签（:207-221）。新增代码无日志语句引用凭据/Token。
- `auth_suppression_test.go:481-506`（T38-13）扫描抑制表、指标输出、源记录无 `super-secret-password-xyz`，实测 PASS。

====================================================================
二、问题 2：sync.Cond 等待不可取消是否构成阻塞缺陷 → 是（P1-1），且额外引入串行化（P1-2）
====================================================================
[P1-1] 等待不可取消，违反冻结计划 §6
- 位置：internal/gateway/authfail.go:171-182（`enter` 无 ctx 参数，`for c.inflight[sc] > 0 { c.cond.Wait() }`）；internal/gateway/registryprivate.go:396-397（无条件 `af.enter(scopeKey)` + `defer af.leave(scopeKey)`）。
- 对照：旧 C1 f81fe1b `enter` 返回 `(ch, true/false)`，RoundTrip 跟随者用 `select { case <-ch: case <-req.Context().Done(): return nil, req.Context().Err() }`；冻结计划 docs/3.5.38-plan.md §6 明文「`inflight` 等待者按 `ctx` 取消处理」。
- 后果：客户端断开/请求超时/budget 耗尽后，跟随者 goroutine 与关联请求资源仍须等到 leader 的整次 `RoundTrip`（含匿名预检 + token 刷新 + 重试，最多受上游超时约束）结束才返回；leader 长期挂起时等待者无界堆积，且可能延迟优雅关闭。
- 实测（overlay 探针 `TestR6ProbeCancelWait`，scratch 未改仓库）：leader 持锁 300ms，跟随者在 ~60ms 取消 ctx，实际 `elapsed=571.088456ms err=<nil>`（等待段 ≈240ms 不可取消，之后仍照常发上游并返回 200）；旧实现应在取消瞬间返回 `context.Canceled`。
- 修法：`enter(ctx, sc) error` 在 `cond.Wait()` 循环前后检查 `ctx.Err()`；因 `sync.Cond` 本身不可 select，需用可取消 channel/context-aware cond（唤醒路径同时关 channel）或恢复按 scope 的 channel + ctx select，且返回 `ctx.Err()` 时不 `defer leave`。

[P1-2] 同 scope 全流程严格串行化（新引入队头阻塞）
- 位置：internal/gateway/registryprivate.go:396-397 + authfail.go:172-196。
- 语义对比：旧 C1 只有 leader 持 inflight，跟随者等 leader 的 `ch` 关闭后全部**并发**继续；新实现 `for c.inflight[sc] > 0 { Wait() }` 使每个请求都必须独占 `inflight` 直到自己整次 `RoundTrip` 返回，再放行下一个。
- 影响面：`enter` 在任何上游请求前无条件调用，覆盖所有 Registry 请求（匿名公开路径 + 有凭据路径），且 `scopeKey` 是仓库级 `scopeFromPath`（`repository:<name>:pull`，registryprivate.go:386、:440），不是单次请求级。同一仓库的并发 manifest/blob 拉取、私有仓库的并发层下载被串行化，每次都要重复完整「匿名 401 → token/直接 Basic → 重试」链路（认证成功不写抑制，故无法在 `suppressed` 处短路）。吞吐从 O(1) 降为 O(N) 倍单次认证 RTT。
- 实测（overlay 探针 `TestR6ProbeSerialization`）：base 固定 100ms 返回 200，4 个同 scope 并发请求 `elapsed=402.261322ms maxInflight=1`；旧实现 maxInflight 应 >1、总耗时约 100ms。
- 修法：singleflight 应只合并「认证探测/失败判定」阶段而非整次 RoundTrip；或仅在 `suppressed` 可能写入的上下文（如已判定过 realm 拒绝风险）加锁，成功路径放行并发；并保留结果复用（r5-b P2-9）而非串行重放。

====================================================================
三、问题 3：缓存上限满后的行为与分配；negKeyCached raw realm 键 / 归一化输出
====================================================================
3.1 `scopeFromPathCached`（registryprivate.go:249-267）
- key = `scopeCacheKey{logicalHost, path}`；miss 时 `scopeFromPath` 计算，在 `keyMu.Lock()` 下 `if len(t.scopeCache) < 1024 { t.scopeCache[k] = s }`；**满后不再写入，也无淘汰/LRU**，后续所有新 path 每次都重新 `scopeFromPath`（字符串切片拼接 `"repository:"+...+":pull"`，registryauth.go:347-364，会产生分配），命中旧 1024 项仍零分配。
- 正确性：键覆盖 `scopeFromPath` 的全部入参（path、logicalHost），纯函数，无错误缓存。

3.2 `negKeyCached`（registryprivate.go:270-288）
- key = `negKeyParts{host: normalizeHostKey(host), mode, realm: raw, scope, policyGen, credGen}`；miss 时 `fmt.Sprintf("%s|%s|%s|%s|pg%d|cg%d", k.host, k.mode, normalizeRealmKey(realm), k.scope, ...)`，满 1024 后同样**只跳过写入、不淘汰**，新键退化为每次 `fmt.Sprintf` 分配。
- 「raw realm 作缓存键、输出归一化 realm」**功能正确**：`normalizeRealmKey`（registryprivate.go:805-811）是纯函数（url.Parse + 小写化 + 去尾斜杠/query），对同一 raw realm 输出恒定；不同 raw realm 即使归一化到相同值，也只会得到相同字符串结果，不存在把 A 的键错配给 B 的问题（归一化在输出侧，未参与 key 相等性判断）。
- 代价（P2-2/P2-3）：`realm="X"` 与 `realm="x/"` 等归一化等价变体在缓存中占多个槽，1024 槽被无淘汰的早期变体/罕见 path 长期占用，满后热路径优化对合法新键失效；且缓存条目字节数无上限（raw realm 来自上游 WWW-Authenticate，path 来自请求 URL），只限 1024 条。

3.3 `authFailCache` 与 `negCache` 满后行为
- `authFailCache.fail`（authfail.go:118-155）：先清过期 `c.m`，若新键且 `len(c.m) >= cap(256)` 则按 `until` 最早淘汰一条，再写新键，键内 `failures` 重新从 1 计；淘汰仅导致重新认证，不放行（`suppressed` 返回 false），符合任务书 §3.1 第 9 条。残留 `idx` 见 P2-1。
- `negCache.fail`（registryprivate.go:113-143）：同样先清过期，再按 `until` 最早淘汰，最后 `metrics.AuthNegativeCache(len(c.m))`；`blocked` 对过期条目只返回 false、不删（:91-105），由后续 `fail` 清理。

====================================================================
四、问题 4：既有行为回归核对
====================================================================
4.1 directBasic realm 提取（registryprivate.go:294-332、:940-941）
- 引号：`Basic realm="Registry"` → `indexRealmParam` 定位 `realm=`，TrimSpace 后去首引号、截首个尾引号 → `Registry`；`realm="a,b"` 正确保留逗号；缺失/空值 → 回退 `"basic"`；未加引号按 `,`/空格截断。
- 与旧行为差异：旧键 `host|basic|cg`（f81fe1b:... / 3.5.37 基线）不依赖 realm；新键含 `basicChallengeRealm(Www-Authenticate)`，是 plan §3.1 与任务书 §3.1 第 13 条强制收窄。若上游对同一 realm 返回大小写/尾斜杠变体，输出经 `normalizeRealmKey` 归一后键仍相同（`negKeyCached` 输出侧归一化），不会漏命中；若上游真实轮换 realm 字符串则负缓存自然失效（fail-safe，可能增加认证次数）。
- 边界缺陷（沿用 r5-b P2-13，记 P2-6）：`indexRealmParam` 在全串任意位置匹配 `realm=`（可命中 `foo="realm=x"` 等参数值内部），不识别 `realm = "..."`；转义引号/无闭合引号时截断不完备；`realm=""` 与缺失 realm 均回落常量 `"basic"`，与真实名为 `basic` 的 realm 不可区分。

4.2 basicScope 缓存（registryprivate.go:940、:249-267）
- `basicScope := t.scopeFromPathCached(req.URL.Path, policy.LogicalHost)` 与 RoundTrip `pathScope := scopeFromPath(req.URL.Path, policy.LogicalHost)`(:386) 对同一请求等价；`directBasic` 成功 clear 时使用 `authFailScopeKey(policy.SourceID, policy.LogicalHost, basicScope, policy.PolicyGen, policy.CredGen)`(:965)，与 `scopeKey` 形态一致。无回归。

4.3 authOutcomeSuccess clear 路径（registryprivate.go:290-291、:496-498、:531-534、:598-601、:963-966）
- `authOutcomeSuccess(code) = code < 400` 与 f81fe1b:237 逐字节一致；404/410/401/403/5xx 不 clear，2xx/3xx clear，符合 plan §3.1「认证成功终态（非 401/403）」但注释「非 4xx/5xx」与 3xx 也 clear 微妙不一致（记 P2-10）。
- 四处 clear 均在 `rerr != nil` 与 401/403 判定之后；`directBasic` 成功同时 `neg.clear(negKey)` 与 `af.clear(...)`。无回归；但 `af.clear(scope)` 清该 scope 下全部 realm，见 P2-4。

====================================================================
五、问题 5：实跑与格式化
====================================================================
命令：`PATH=/opt/data/tools/go/bin:$PATH TMPDIR=/tmp GOTOOLCHAIN=local GOFLAGS=-buildvcs=false go test ./internal/gateway -run '^TestAuthFail' -count=1`
结果：17/17 PASS，`ok github.com/zggnh12345/mirror-lens/internal/gateway 0.593s`；列表：TestAuthFailChallengeNotFinalFailure、ClearedOnAuthSuccess、SuppressRepeatedInvalidPreflight、IsolatedPerRepository、IsolatedPerCredContext、InvalidatedOnCredChange、NoBlockAfterSuccess、403NotCredInvalid、404410Neutral、4084295xxUnchanged、ConcurrentSingleflight、EvictionReauthOnly、NoSecretInLogsDBMetrics、RangeCapIsolated、AnonymousPathIsolated、RealmDeniedSuppressNoBypass、RealmDeniedInvalidatedOnPolicyGen。
附加：`-race` 同范围 PASS（`3.192s`）。
`gofmt -l internal/gateway internal/metrics` → 空输出（退出码 0），无格式问题。

====================================================================
六、问题 6：git show ed6fb56 与 C1 白名单对照
====================================================================
`git show --stat ed6fb56` 4 文件：
- internal/gateway/authfail.go（新增）
- internal/gateway/registryprivate.go（修改）
- internal/gateway/auth_suppression_test.go（新增）
- internal/metrics/auth.go（修改）
对照 docs/3.5.38-plan.md §4「C1（F02）：internal/gateway/authfail.go（新增）、internal/gateway/registryprivate.go、internal/metrics/auth.go（修改既有文件）、新增测试 internal/gateway/auth_suppression_test.go」与 docs/evidence/3.5.38/g1/PLAN-FREEZE-R0.11.txt errata（计划 §4 白名单即 G4-11 依据，新文件全路径已登记）→ **完全一致，无越权文件**；任务书 §8.1 C1 定义「F02 + 其新增测试」亦一致。
相对旧 C1 f81fe1b，`git diff --stat f81fe1b ed6fb56` 仅上述前 3 个文件（195+/109-），metrics/auth.go 未变；ed6fb56 之后的 8 个提交均属 C2/C3/C4/C5 与文档，未改动本轮审查的认证热路径生产代码。

====================================================================
七、P2 清单
====================================================================
[P2-1] internal/gateway/authfail.go:119-123、:138-155、:159-169 — `fail()` 过期清理与容量淘汰只删 `c.m`，不删 `c.idx`，`idx` 无独立上限，仅 `suppressed()`/`clear()` 惰性清理；探针 `len(m)=2 len(idx)=10` 证实可超 cap 增长。沿用 r5-b P2-8。修法：淘汰/过期时同步删 `c.idx[oldest.Scope][oldest.Realm]` 并清空空 scope 项，或给 `idx` 独立上限。
[P2-2] internal/gateway/registryprivate.go:249-267、:270-288 — `scopeCache`/`negKeyCache` 上限 1024 条但无淘汰、无字节上限；满后新键每次 `scopeFromPath` / `fmt.Sprintf` 分配，且长 path/raw realm 长期驻留；修法：LRU/TTL 或按字节预算淘汰、限制入键长度。
[P2-3] internal/gateway/registryprivate.go:271、:278 — `negKeyCached` 以 raw realm 作缓存键、输出 `normalizeRealmKey(realm)`：正确性成立但归一化等价变体重复占槽；同时 `%s|...` 未转义，realm/scope 含 `|` 时两元组可拼出相同字符串（理论跨 repo 误抑制，不放行鉴权）；修法：缓存键改用归一化 realm，字段长度前缀或 `\x1f` 分隔符。
[P2-4] internal/gateway/authfail.go:159-169（调用点 registryprivate.go:497、:533、:600、:965）— `clear(sc)` 清除 scope 下全部 realm 的抑制条目；同 scope 上 allowed realm 成功会连带清掉 denied realm 的条目，与「不同 realm 不共享抑制条目」有张力（仅多一次重探测，fail-safe）；修法：按 `(scope, realm)` 精确 clear 或仅在成功 realm 上 clear。
[P2-5] internal/gateway/registryprivate.go:386-397、:433-436、:453-464 — realm 拒绝 `af.fail` 在 `authSnapshot` 之前，使用 `hasCredFor` 推断的 scopeKey；若 `authSnapshot` 重解析后 `realKey != scopeKey`，`enter` 持有的 inflight 仍是旧键且 `defer af.leave(scopeKey)` 捕获旧值，未按新键 singleflight；应按真实键重入或收窄不一致窗口。
[P2-6] internal/gateway/registryprivate.go:294-332 — `basicChallengeRealm` 边界解析不完整（任意位置匹配 `realm=`、`realm =`、转义引号、末尾无闭合引号、缺 realm 回落 `"basic"`）；沿用 r5-b P2-13。
[P2-7] internal/gateway/authfail.go:40、:194 — 单一 `sync.Cond` 覆盖所有 scope，任一 scope `leave` 都 `Broadcast`，等待其他 scope 的 goroutine 被全量唤醒后重睡（惊群 CPU 开销）；修法：按 scope 独立 cond/channel。
[P2-8] internal/gateway/registryprivate.go:243-246、:270-278、:504、:941 — `negKey` 不含 `SourceID`，与任务书 §3.1 第 3/13 条候选键空间有差距；gateway 级共享 `negCache`（gateway.go:308、:316），同 LogicalHost 多源同 pg/cg 时可能互扰（生产凭据按 host 共享，实际影响有限；遵循 plan §3.1 冻结格式）。
[P2-9] internal/metrics/auth.go:101、:129 — 生产代码保留 `AuthRealmDeniedTotal()` / `AuthFailSuppressedCounts()` 测试钩子；沿用 r5-b P2-10。
[P2-10] internal/gateway/registryprivate.go:290-291、:496-498、:531-534、:598-601、:963-966 — `authOutcomeSuccess(code<400)` 对 3xx 也 clear 抑制/负缓存，与注释「响应非 4xx/5xx」及「认证成功终态」语义略松；沿用既有定义，非本轮新增。
[P2-11] 流程/覆盖面沿用 — r5-b 绑定的 SHA 已被 amend 重写（4127bb5 → c2a6184 链，历史映射需登记，r5-b P2-19）；r5-b P2-1..7、P2-11、P2-16..18 测试深度与工作树噪声项本轮未逐一复测（本轮按指派仅实跑 `^TestAuthFail` 与 gofmt）；工作树存在 `docs/evidence/3.5.38/g4/*` 大量未提交改动与未跟踪 `config.yaml`、`g6/`，与本轮 C1 代码审查无关。

====================================================================
八、整改优先级建议
====================================================================
1. 必须（P1-1）：`enter` 支持 ctx 取消，恢复 `select ctx.Done` 语义并满足计划 §6。
2. 必须（P1-2）：避免对同 scope 成功请求全流程串行化；singleflight 仅覆盖认证探测/失败判定，或改为结果复用 + 并发放行。
3. 建议同步处理 P2-1（`idx` 随淘汰回收）与 P2-2/P2-3（缓存淘汰与归一化键），以免热路径优化换取长期内存与命中率退化。
