VERDICT=CHANGES_REQUIRED P0=0 P1=2 P2=8

# G3 实现审查（r6-A）：3.5.38 候选 C1 性能修复后复核

- 审查人：独立审查 A（未参与实施，只读复核）
- 仓库：`/opt/data/repos/mirror-lens`，分支 `release/3.5.38`，HEAD=`c2a6184`
- 代码基线：`v3.5.37` = `55aa964bef6bdacef2730e6c18cabe5b4a387034`
- 审查对象：C1 性能修复后 amend 的 `ed6fb56`（`feat(3.5.38): F02 认证失败抑制…+ negCache 键收窄`，4 文件）；对照 rebase 前旧 C1 `f81fe1b`（dangling object，`git diff f81fe1b ed6fb56` 用于识别性能修复引入的回归）
- 依据：任务书 R0.11 §3.1/§4.2/§5.1、`docs/3.5.38-plan.md` §3.1/§4/§5/§6/§7/§9、`docs/evidence/3.5.38/g3/review-impl-r5-a.md`
- 实测命令（均在仓库根目录，`PATH=/opt/data/tools/go/bin:$PATH TMPDIR=/tmp GOTOOLCHAIN=local GOFLAGS=-buildvcs=false`）：
  - `go test ./internal/gateway -run '^TestAuthFail' -count=1 -v` → **17/17 PASS，`ok … 0.569s`，RC=0**
  - `go test -race ./internal/gateway -run '^TestAuthFail' -count=1` → `ok … 3.218s`，RC=0
  - `gofmt -l internal/gateway/authfail.go internal/gateway/registryprivate.go internal/metrics/auth.go internal/gateway/auth_suppression_test.go` → 无输出，RC=0
  - `go vet ./internal/gateway ./internal/metrics` → 无输出，RC=0
  - 未跑全量 `go test ./...`（按任务约束留给主控 G4）

## 一、结论摘要

- **P0=0**：未发现绕过 `policy.Allows`/realm allowlist、凭据或 Token 落键/落指标/落日志、Host-wide 负缓存残留、RangeCap/源健康污染、白名单外提交。
- **P1=2**：均由本次「热路径优化」（`sync.Cond` 重写 singleflight）引入，是对旧 C1 `f81fe1b` 已有正确行为的回归，且违反计划 §6：
  1. **P1-1**：`enter()` 用 `sync.Cond.Wait()` 等待且不接收 `ctx`，等待者无法被取消（旧实现用 `channel + select ctx.Done()`）。
  2. **P1-2**：`for inflight>0 { Wait() }` + `Broadcast` 只放行一个，导致**同 scope 所有 Registry 请求严格串行**（含正常 200 请求），并发分片下载退化，属正常行为改变。
- **P2=8**：其中 3 条为 r3 遗留未关闭（idx 无界、follower 不复用结果、`basicChallengeRealm` 脆弱），1 条退避实际不升级，1 条 `hasCredFor` 键形态边界，1 条热路径优化未闭合，1 条 negKey 缓存键未归一化，1 条测试深度沿用 + 缺并发取消/串行化断言。

## 二、逐项复核（对应任务 1–5）

### 1) 语义与任务书 §3.1 / F02 对照

| 契约 | 判定 | 证据 |
| --- | --- | --- |
| 键按授权上下文 + realm 隔离 | **基本符合（有边界，见 P2-5）** | `authfail.go:18-30`（`authFailScope{SourceID,Host,Scope,PolicyGen,CredGen,Anon}` + `Realm`）；`registryprivate.go:504`、`:941` negKey 含 `host|mode|realm|scope|pg|cg` |
| 匿名不含 CredGen | **基本符合（边界见 P2-5）** | `authfail.go:69-72` `Anon:true` 且不填 CredGen；但 `registryprivate.go:388` 用启发式 `hasCredFor` 选形态，`fail` 写在 `:434`，早于权威 `authSnapshot` `:443` |
| 有界 256 | **主表符合，索引不满足（P2-1）** | `authfail.go:58` `cap:256`；`fail` 淘汰 `:138-150` 只删 `c.m`，`idx`（`:42`）不删；`negCache.cap` `registryprivate.go:88`、淘汰 `:130-141` 有效 |
| 30s→5m 退避 | **形式上存在，实际不升级（P2-4）** | `authfail.go:129-136` 计算 `base=30s`、`limit=5m`；但 `:119-123` 先清过期条目再 `:126` 读 `c.m[k]`，串行失败 `failures` 永远从 0 起算 → 恒 30s |
| singleflight | **实现存在但回归（P1-1/P1-2）；等待者不复用结果（P2-2）** | `authfail.go:172-196`；`registryprivate.go:396-397` |
| 仅 realm 白名单拒绝写表 | **符合** | 全仓仅 `registryprivate.go:434` 调 `af.fail`；`negCache.fail` 仅在有凭据失败分支 `:527/:548/:574/:586` 与 directBasic `:959`，键空间独立 |
| 认证成功 / 代次变化失效 | **符合** | `clear` 调用 `:497`（匿名 Bearer）、`:533`（ModeBasic）、`:600`（Bearer）、`:965`（directBasic）；键含 `PolicyGen/CredGen`；T38-06/T38-17 断言 |
| 不绕过 `policy.Allows` | **符合** | 抑制命中在 `:392-395`、`:398-401`、`:459-463` 直接返回合成 401 `auth_backoff`（fail-closed）；未命中仍走 `:429-437` `policy.Allows` 判定 |
| 不泄露凭据/Token | **符合** | `authFailKey/Entry` 仅 host/scope/policyGen/credGen/realm/until/failures（`authfail.go:18-36`）；negKey 无凭据；T38-13 断言指标/源记录/表键无 secret |
| 指标口径不双计不吞计 | **符合** | `metrics/auth.go:100-101` 暴露 `AuthRealmDeniedTotal`；`:108-137` 新增 `AuthFailSuppressed`/`AuthFailSuppressedCounts`（reason 封闭枚举 `realm_denied|other`）；`:207-223` 仅导出 `auth_fail_suppressed_total{reason}`；首次拒绝只计 `AuthRealmDenied`（`:435`），抑制命中只计 `AuthFailSuppressed`（`:393/:399/:461`） |
| 不写 RangeCap/源健康 | **符合** | 抑制路径不触达 Range 记录；T38-14 覆盖 |

### 2) 并发正确性

- **锁与 map 访问**：`authfail.go` 中 `suppressed(:79-109)`、`fail(:112-156)`、`clear(:159-169)`、`enter(:172-182)`、`leave(:184-196)`、`len(:199-206)` 均全程持 `c.mu`；`idx` 只在这些持锁函数内读写，未发现无锁访问。`registryprivate.go` 的 `scopeCache/negKeyCache` 均持 `keyMu`（`:251-265`、`:272-286`），`neg` 自有 `mu`，`authFailPtr` 用 `atomic.Pointer` + CAS（`:230-239`）无竞争。`-race` 子集实测 PASS。
- **Cond 死锁/丢唤醒**：`enter` 在持锁状态下检查谓词并 `Wait`（Wait 原子释放/重获锁），`leave` 在持锁下 `Broadcast`，谓词循环重查，**未发现丢唤醒或锁序死锁**；`cond` 由 `newAuthFailCache` 初始化（`:60`），生产无零值 `authFailCache{}` 字面量（全仓 grep 仅 `authfail.go:51` 构造）。
- **阻塞 ctx 取消**：**不满足（P1-1）**。`enter(sc)` 无 ctx 参数，`cond.Wait()` 只能被 `leave` 的 `Broadcast` 唤醒；调用点 `registryprivate.go:396-397` 也未传 ctx。计划 §6 明确「inflight 等待者按 ctx 取消处理」，旧 C1 `f81fe1b` 曾用 `select { case <-ch: case <-req.Context().Done(): return nil, req.Context().Err() }` 实现，本次性能修复删除了该能力。
- **并发粒度**：**不满足（P1-2）**。`for c.inflight[sc] > 0 { c.cond.Wait() }`（`:177-179`）每次只允许一个请求进入；leader `leave` 后 `Broadcast` 唤醒所有等待者，但只有一个能通过循环成为下一个 leader，其余重新等待 → 同 scope 严格串行。旧实现 follower 在 leader 结束后一次性并发放行。由于 `registryprivate.go:396-397` 对所有 Registry 请求（含正常 200）执行 enter/leave，且 `scopeFromPath` 对同一 repository 返回同一 scope（`registryauth.go:347-364`），`parallel.go:1842` 的分片 Range 请求与 `gateway.go:2165` 回源请求会被逐请求串行，正常并发度退化。
- **容量上限**：主表 `len(c.m) ≤ 256` 成立；但 `idx` 无界（P2-1），见下。

### 3) 性能优化是否改变行为

- **negKey 缓存键用未归一化 realm**：`registryprivate.go:271` 用原始 `realm` 作 `negKeyParts` map key，`:278` 输出值才 `normalizeRealmKey`。与旧 `fmt.Sprintf(..., normalizeRealmKey(ch.Realm), ...)` 的**最终键字符串完全一致**，无行为变化；副作用是等价 realm 的不同大小写/尾斜杠会占多个缓存条目（上限 1024，P2-7）。
- **`basicChallengeRealm` 改为零分配扫描**：`registryprivate.go:316-332` 现在返回原始 `rest`（旧版返回 `normalizeRealmKey(rest)`），但其唯一调用点是 `:941` 的 `negKeyCached`，后者 `:278` 会归一化，故最终 negKey 不变。解析脆弱性仍在（P2-3）。
- **`scopeFromPathCached`**：仅 `directBasic:940` 使用；`RoundTrip:386` 与 `:440` 仍调用未缓存的 `scopeFromPath`，热路径每请求仍产生该分配（P2-6）。
- **`clear`/`fail` 路径**：`fail` 仍只在 realm 白名单拒绝 `:434`；`clear` 在四条成功路径（`:497/:533/:600/:965`）保持；directBasic 的 negKey/clear 公式与旧版一致（`basic|realm|scope|pg|cg`），测试 `auth_suppression_test.go:181/:304` 精确钉住。
- **键结构体化**：`authFailScope` 用 `Anon` 布尔区分匿名与有凭据（`authfail.go:18-25`），避免匿名与 `CredGen=0` 碰撞；`authFailKey` 直接含 `Realm`（`:27-30`），比旧 `scopeKey+"|r="+realm` 少分隔符碰撞风险，语义等价。
- **`authFailFor` 原子指针**：`registryprivate.go:230-239` 并发首次创建 CAS 安全，无行为变化。
- **剩余热路径开销**：`hasCredFor`（`:335-345`）每请求调用一次 `CredentialView`，且每请求有 3 次全局 `af.mu` 加锁（`:392/:396/:397/:398`）；`scopeFromPath` 每请求计算（`:386`）。相对基线（仅在 401 Challenge 后才算 scope/读凭据）仍有额外开销，G6 的 `BenchmarkRegistryPrivateBypass` 需主控复测确认是否已回到基线（P2-6）。

### 4) 白名单与提交拆分

- `git show --name-only ed6fb56`：`internal/gateway/authfail.go`、`internal/gateway/registryprivate.go`、`internal/metrics/auth.go`、`internal/gateway/auth_suppression_test.go` → 与 plan §4 C1 白名单逐项一致。
- `31d67de`（C2）：`internal/runner/prune_source_events_test.go`、`internal/runner/runner.go`、`internal/store/source_events_prune_test.go`、`internal/store/sources.go` → 与 C2 白名单一致。
- `f51b496`（C3）：`internal/gateway/stale_bench_test.go` → 与 C3 白名单一致。
- `1163f5c`（C4）：`internal/version/release_target_test.go`、`internal/version/version.go`、`main_r4_test.go`、`scripts/gen_candidate_identity.py` → 与 C4 白名单一致。
- C5 及之后：`63c5e70`、`569ff04`、`2c408a7`、`10598c8`、`c2a6184` 的 `--name-only` 全部为 `docs/evidence/3.5.38/**`（另有 `docs/3.5.38-plan.md` 等更早的 G1 文档提交），**docs-only 成立**。
- 全区间 `git diff --name-only v3.5.37..HEAD -- . ':(exclude)docs/evidence'` 仅包含：任务书/计划 4 类 docs + C1–C4 白名单 13 个代码/测试/脚本文件，无白名单外代码改动。
- **工作树观察（非提交问题）**：`git status --porcelain -- . ':(exclude)docs/evidence'` 显示根目录未跟踪 `config.yaml`；`docs/evidence/3.5.38/g4/` 有大量未提交修改/删除，`docs/evidence/3.5.38/g6/` 未跟踪。未进入任何提交，但建议主控在归档前清理/确认，避免 `config.yaml` 被误提交。

### 5) 测试实跑

- 命令：`PATH=/opt/data/tools/go/bin:$PATH TMPDIR=/tmp GOTOOLCHAIN=local GOFLAGS=-buildvcs=false go test ./internal/gateway -run '^TestAuthFail' -count=1 -v`
- 结果：17 个冻结具名测试（T38-01..T38-17）**全部 PASS**，`ok github.com/zggnh12345/mirror-lens/internal/gateway 0.569s`，RC=0。
- 附加：同子集 `-race` PASS（3.218s，RC=0）；gofmt/vet 干净。
- 未跑全量 `go test ./...`（G4 主控范围）。

## 三、Findings

### P1

**[P1-1] `sync.Cond` singleflight 等待不可取消（相对旧 C1 回归，违反计划 §6）**
- 位置：`internal/gateway/authfail.go:172-182`（`enter` 无 ctx，`cond.Wait()` 于 `:178`）；调用点 `internal/gateway/registryprivate.go:396-397`。
- 证据：`git diff f81fe1b ed6fb56` 显示旧 C1 为 `enter(scopeKey) (chan struct{}, bool)` + `select { case <-ch: case <-req.Context().Done(): return nil, req.Context().Err() }`；新实现改为 `for c.inflight[sc] > 0 { c.cond.Wait() }`，完全丢弃 ctx 取消分支。计划 §6 明确要求「inflight 等待者按 ctx 取消处理」。
- 影响：leader 上游慢/挂起时，同 scope 等待请求忽略自身 `ctx` 取消与 deadline，客户端断开无法释放等待 goroutine；高并发下可造成请求堆积。
- 修法：`enter` 接收 `ctx`，在等待循环中响应取消（例如保留 channel 或 ctx 取消时 `Broadcast` 并在醒来后返回 `ctx.Err()`）；补测试：leader 阻塞时 follower 的 ctx 取消应在短时间内返回。

**[P1-2] Cond 循环把同 scope 所有 Registry 请求严格串行化（正常并发行为回归）**
- 位置：`internal/gateway/authfail.go:177-179`、`:184-196`；`internal/gateway/registryprivate.go:396-397`。
- 证据：旧实现 follower 在 leader `leave` 关闭 channel 后一次性并发放行；新实现 `Broadcast` 后仅一个等待者通过 `inflight>0` 循环，其余重新 `Wait`，等价于按 scope 的全局互斥锁。`enter/leave` 包裹 `RoundTrip` 全部请求（含正常 200 成功请求），而 `scopeFromPath`（`registryauth.go:347-364`）对同一 repository 的 manifest/blob/分片返回同一 `repository:<name>:pull`；`parallel.go:1842`、`gateway.go:2165` 均经 `g.cli.Do` 进入该 transport。
- 影响：同一仓库的并发分片 Range/回源请求被逐个串行，正常下载并发度与尾延迟退化；属任务书允许范围外的行为变化，且 G6 单线程 benchmark 无法覆盖。
- 修法：singleflight 仅包裹认证协商/失败判定阶段，或至少恢复旧语义（等待一次后并发放行），不要用循环抢锁串行化；补并发测试断言两个同 scope 成功请求可重叠执行。

### P2

**[P2-1] `authFailCache.idx` 无容量上限，淘汰/过期不清理 idx（r3 P2-8 未关闭）**
- 位置：`internal/gateway/authfail.go:42`（`idx map[authFailScope]map[string]struct{}`）、`:119-123`（过期清理只删 `c.m`）、`:138-150`（容量淘汰只删 `c.m`）、`:152-155`（只增不删）；仅 `suppressed:79-109` 在查询该 scope 时自愈。
- 影响：`cap=256` 只约束主表；不同 scope 的 `idx` 条目在不再被查询时永久保留，长期运行内存不受 256 约束，不符合「有界」语义。
- 修法：淘汰/清理 `c.m` 时同步从 `idx` 移除对应 realm，空 scope 删除 idx 项；补 `cap` 下 idx 大小断言。

**[P2-2] singleflight follower 不复用 leader 结果（r3 P2-9 未关闭）**
- 位置：`internal/gateway/authfail.go:172-196`；`internal/gateway/registryprivate.go:396-401`。
- 证据：leader 成功后不写抑制表，follower 醒来后重新执行完整匿名/认证上游流程；计划 §3.1 写「等待者复用结果，不重复发上游认证」，实现只做到「等待 + 重查抑制」，且新实现还串行化。建议登记偏差或缓存成功结果/合并认证阶段。

**[P2-3] `basicChallengeRealm`/`indexRealmParam` 解析脆弱（r3 P2-13 未关闭）**
- 位置：`internal/gateway/registryprivate.go:294-332`。
- 证据：`indexRealmParam` 在整串任意位置匹配 `realm=`，不校验参数边界（空格/逗号）与是否位于其他引号参数值内；多 Challenge、`scope="...realm=..."` 或转义引号会取错 realm；缺失回退常量 `"basic"`（`:331`）可能与真实 realm `"basic"` 碰撞。仅影响 `directBasic` 的 negCache realm 分量隔离（`:941`）。

**[P2-4] 指数退避实际不升级，串行失败恒为 30s**
- 位置：`internal/gateway/authfail.go:119-126`（先删过期条目再读 `c.m[k]`）；`internal/gateway/registryprivate.go:114-119`（`negCache.fail` 同构）。
- 证据：条目过期后被删除，下一次 `fail` 读到零值 `failures=1`，永远返回 `base=30s`；只有 TTL 内并发多次失败才会翻倍。与注释/计划「30s 起指数退避到 5m」描述不符（计划称复用 negCache 语义，故记 P2）。

**[P2-5] `hasCredFor` 启发式与真实 `hasCred` 可能不一致，拒绝条目键形态偏差**
- 位置：`internal/gateway/registryprivate.go:335-345`（只查 `hostEnabled` + `HasCredential`）、`:386-390`、`:433-437`（`fail` 写于 `authSnapshot` 之前）、`:452-464`（`realKey` 修正仅影响后续检查）。
- 证据：当 Host 有存储凭据但本请求实际按匿名处理（如 `policy.Official=false`、身份不匹配、Host 绑定不符）时，`scopeKey` 走含 `CredGen` 形态，realm 拒绝条目以 CredGen 入键，与 `authfail.go:11/69`「匿名不含 CredGen」注释不符；成功 `clear` 使用修正后的键可能清不掉已写入的旧条目（靠 TTL 过期）。无放行风险。

**[P2-6] 热路径优化未闭合，仍有每请求额外开销**
- 位置：`internal/gateway/registryprivate.go:386`、`:440` 仍调用未缓存 `scopeFromPath`（新增 `scopeFromPathCached:249-267` 仅 `directBasic:940` 使用）；`:335-345` `hasCredFor` 每请求调 `CredentialView`（`:388`）；`:392/:396/:397/:398` 每请求多次全局 `af.mu` 加锁。
- 影响：相对基线（仅 401 后计算 scope/读凭据），正常 200 请求多出路径解析、凭据查询与锁操作；G6 `BenchmarkRegistryPrivateBypass` 需主控复测确认残余 allocs/op 是否已回到基线。

**[P2-7] `negKeyCached` 缓存键用未归一化 realm，缓存无淘汰**
- 位置：`internal/gateway/registryprivate.go:271`（map key 用原始 realm）、`:278`（值才归一化）、`:262-264`/`:283-285`（1024 上限只截断不淘汰）。
- 影响：无正确性问题（输出字符串等价）；等价 realm 的不同大小写/尾斜杠产生重复缓存条目；前 1024 个冷门 path 可占满缓存，后续热 path 永不缓存。建议键也用 `normalizeRealmKey(realm)`，并考虑简单淘汰/重置策略。

**[P2-8] 测试深度沿用 r5 P2-4..P2-8，且缺并发取消/串行化断言**
- 位置：`internal/gateway/auth_suppression_test.go:119-131`、`:133-144`、`:372-383`、`:385-403`、`:422-434`、`:454-479`、`:481-506`、`:616-624`。
- 证据：17 项测试全 PASS，但 (a) 无测试验证 singleflight 等待者 ctx 取消或同 scope 成功请求并发不串行（P1-1/P1-2 因此漏出）；(b) T38-13 未捕获日志、未对 DB 文件字节 grep；(c) T38-02/06/17 为纯单元断言；(d) T38-09/10 仅断言 `preflightStatusIsSourceFailure`；(e) T38-12 仅断言 `w.Code != 200`；(f) T38-01/07 无法区分「未写」与「写了又清」。

## 四、已核实（只读实测）

1. HEAD=`c2a6184`，`ed6fb56` 是其祖先（`git merge-base --is-ancestor ed6fb56 HEAD` RC=0）；`f81fe1b` 为 rebase 前旧 C1（dangling），本次 diff 用于识别性能修复回归。
2. 四个提交文件集均与 plan §4 白名单一致；C5 五个提交全部 docs-only；全区间代码改动仅白名单文件。
3. 17 个 `TestAuthFail*` 具名测试与任务书 §5.1 T38-01..T38-17 一一对应且全 PASS；`-race` 子集 PASS；gofmt/vet 干净。
4. `authFailCache`/`negCache` 所有 map 访问均持锁；Cond 无丢唤醒/锁序死锁；`authFailFor` CAS 初始化无竞争。
5. 指标不双计不吞计：首次 realm 拒绝 `AuthRealmDenied` +1，抑制命中仅 `AuthFailSuppressed("realm_denied")` +1（`metrics/auth.go:100-137`；测试 `auth_suppression_test.go:546-614`）。
6. 凭据/Token 不进入抑制键、negKey、指标或源记录（`authfail.go:18-36`；`registryprivate.go:270-288`；测试 T38-13）。

## 五、NOT_VERIFIED

- 全量门禁（`go test ./...`、`-count=20`、全量 `-race`、静态构建、镜像/版本身份脚本）：按约束留给主控 G4。
- G6 性能复测（尤其 `BenchmarkRegistryPrivateBypass` 的 allocs/op 与 B/op 是否回到基线、以及并发场景下 P1-2 的影响）：主控 G6 范围。
- 生产 realm/allowlist 配置与线上 401 观测：无生产访问。
- 工作树中未跟踪的根目录 `config.yaml` 与 `docs/evidence/3.5.38/g4`、`g6` 未提交变更的来源与处置：需主控确认，未纳入本轮判定。
