# G3 独立只读审查 C — 调度 / 协议 / 安全策略

审查人角色：Mirror Lens 3.5.36 G3 独立审查人 C（未参与实施）。
候选 commit：`de8e68cf2b15d037fd9260f9ce56291586509c82`（stack：39f6bd2 P0 → aa91401 P1a → de8e68c P1b/P2）。
冻结任务书：`docs/3.5.36-unattended-delivery-R0.5.md`（blob `4ea8bc46352fa8ac361a83d7a3593d640b19eb68`）。
审查方式：纯只读（git show / read_file / grep），未改 repo、未提交。当前环境无 Go toolchain，以下均为静态代码审查结论；未做运行期复现，涉及运行期的判断标注为「静态推定」而非「已实测」。

## 总判定

| 审查项 | 结论 |
|---|---|
| (1) P0 调度改动 | 口径/排序键/无 Schema 配置变化/非 Blob 变化声明 **PASS**（详见 1） |
| (2) A1 目标准入 | 准入条件本身 **PASS**；但探测令牌 KeepProbe 落地 **FAIL（P1-1）** |
| (3) 响应/Digest 校验 | 校验规则基本 **PASS**；Content-Range 严格性有缺口 **P2-4** |
| (4) 结算分类 | 四类框架 **PASS**；429 Retry-After 未传递 **P2-3**，具名测试空转 |
| (5) 开关默认 false | **PASS，可机械判定**（详见 5） |
| 额外发现 | 8s 探测 deadline 绑定接管后供数 Body，worker 静默退出导致主循环空转 **FAIL（P1-2）** |

阻断项：**P1-1、P1-2**（均只在开关打开时生效，不影响生产默认关闭路径，但在候选实现中属真实缺陷）。

---

## (1) P0 改动（internal/scheduler/scheduler.go、internal/store/sources.go）

### 1.1 Sticky 条件 — PASS
- `internal/scheduler/scheduler.go:996-998`：原 `Score += 0.5` 增加 `&& c.StickyEligible`。
- `internal/scheduler/scheduler.go:1834-1851` `speedTierFlags()`：`SpeedRecentN < minN` → 返回 `(false,false)`（未知速度不奖励、不判慢）；`SpeedRecentKBps*1000 >= blobFloorP0Bps` → `(true,false)`；否则 `(false,true)`。
- `internal/scheduler/scheduler.go:1838` `blobFloorP0Bps = 1<<20` 固定常量，未读配置键（符合任务书 §4.1 第 186 行）。
- 结论：未知速度与已证实慢源均不拿 Sticky，符合 §10.4 第 2 条。

### 1.2 degraded 层与排序键 — PASS
- `scheduler.go:1027-1031` 在 `manualRank` 之后、`groupKey` 之前插入 `perfTier`；`scheduler.go:1853-1859` `perfTier()` 只认 `SpeedDegraded`。
- 完整比较器 `scheduler.go:1023-1051`：`manualRank → tier → groupKey → Preferred → Score → Trust(降) → InFlight(升) → ID(升)`，与冻结的 §4.1 第 190 行逐字一致。
- `candidatesN` 在 `scheduler.go:874-884` 构造候选时写入 `StickyEligible/SpeedDegraded`，字段 `json:"-"`（`:111-114`）。

### 1.3 minN / 16MiB / 7 天口径 — PASS（附口径说明）
- `internal/store/sources.go:624-630`：SQL 过滤 `kind = ?`、`ms > 0`、`bytes >= minProxySpeedBytes`、`ts >= now - proxySpeedMaxAgeSec`；按 `ts DESC` 取每源最近 ≤20 条。常量位于 `sources.go:15-18`、`42-44`，即 16 MiB / 7 天。
- `sources.go:644-678`：按 ts 降序维护最近 ≤5 条并算中位速度（b/ms）；`sources.go:687-697` 回填 `spdN`（过滤后的样本条数，受 SQL rn≤20 上限）与 `spdMed`（最近 5 条中位数）。
- `sources.go:683-686` `minN=3`、`ghcr=2`，与调度侧 `speedTierFlags` 一致。
- `SourceCandidates/capsCandidates/registryCandidatesRaw` 三处均回填（`sources.go:322/382/467`）。
- 口径说明（非缺陷）：`SpeedRecentN` 计的是过滤后全部样本（≤20），中位数只取最近 5 条；任务书 §4.1 第 181 行写「参与上述统计的样本条数（proxySpeedBatch 已过滤…）」，实现取前者，`minN`(3/2) 小于 5，语义稳定。

### 1.4 无 Schema / 配置变化 — PASS
- `git diff --name-only 3e0bab7..de8e68c` 无任何 schema/migration/config/`version.go` 文件。
- 新增字段均为 Go 结构体字段且 `json:"-"`，不进 API 响应；`blobFloorP0Bps` 为编译期常量。
- `internal/gateway/digest.go` 未改动（通用 `digestFromHeader()` 语义保持）。

### 1.5 非 Blob 全局行为变化是否已声明 — PASS（已声明，且代码与声明一致）
任务书 §4.1 第 192 行、§18 第 538 行、`implementation-summary.md` 已逐项声明，代码落点核实如下：
1. P0 全局排序（Sticky 条件化 + degraded 层，影响全部 kind）：`scheduler.go:996-998/1027-1031`。
2. `out.Write` 短写检查：`p1_fix.go:5-13` `checkedWrite()`，`stream.go:1153` 无条件调用。
3. `part.Write` 短写：`stream.go:1161` 同一 `checkedWrite()`。
4. reader generation 注册表 + 退出屏障：`stream.go:927-1005`（`Close → 等全部 Done → checkpoint → Release`，2 秒超时不作许可）、`:1362-1395`。
5. `slow()` 结构拆分：`watch.go:135-179`（`slowMeasured`/`switchAllowed`/`slow`），具名测试 `p1a_fix_test.go:122`。
上述 5 项均不挂 `ZeroStallBlobHandoverEnabled` 开关，符合 §10.5 第一批要求。

---

## (2) A1 目标准入

### 2.1 Preferred / RangeCap==1 — PASS
`handover.go:335-344` `handoverCandidateEligible()`：`t.c != nil`、`t.c.Preferred`、`t.c.RangeCap == 1`、`sourceIDFor(t) != 0`、且目标 != 当前源。`switchCandidates()`（`watch.go:336-353`）已预过滤 `RangeCap != 1`。`trySwitchWithSpeed` 的 `len(sp) < 3` 门槛（`watch.go:441-446`）不被 `startHandover` 经过，符合「显式豁免」。

### 2.2 leaseFor(KindHandover) — PASS
`handover.go:367-372`：`g.leaseFor(ctx, *picked, scheduler.KindHandover)`；失败时释放预算并中性返回，不发请求。

### 2.3 rangeReq 复用 Registry policy / RedirectTrust — PASS
`handover.go:405` 调 `g.rangeReq(...)`；`parallel.go:1245-1254` `rangeReq` 内部经 `g.withRegistryPolicy(ctx, plan, ...)`，使用既有 `g.cli`，未新建放松校验的 HTTP client。`logicalHostFor`（`handover.go:398`）沿用既有 Host 信任推导。无绕过 `withRegistryPolicy()` 的拨号路径。

### 2.4 P1-1【真实缺陷 / P1】KeepProbe=true 未真正作用于 ReserveProbe（探测令牌仍依赖 ctx 自动回收）
- 证据链：
  - `handover.go:374-375`：`cand := *picked.c; cand.KeepProbe = true`，但该局部副本只被赋给 `h.cand`。
  - `handover.go:432`：`h.cand = psb.cand`，把 `h.cand` 覆盖成 `rangeReq` 内部新建的候选。
  - `parallel.go:1267-1273`：`rangeReq` 自行构造 `cand = &scheduler.Candidate{ID: sourceID}`（`KeepProbe` 为零值 false）并传给 `ReserveProbe`。
  - `scheduler.go:664-671`：`if ctx != nil && !c.KeepProbe { context.AfterFunc(ctx, releaseProbeToken) }` → 自动回收被注册；传入的 ctx 正是 8s 的 `h.reqCtx`。
- 违反冻结契约 §4.3 第 241 行 / §10.5 第 622 行「目标探测必须设置 `Candidate.KeepProbe = true` 并自持探测令牌，禁止依赖 ctx 自动回收」。
- 静态推定的后果：对半开源（有熔断条目）的目标，`probeTok` 在 `h.reqCtx` 到期时被 `AfterFunc` 清掉；接管成功后 `stream.go:1325-1327` 把带旧令牌的 `ho.cand` 赋给 `tgt.c`，收尾 `stream.go:829` 的成功 `reportSource` 会被 `scheduler.go:1479-1486` 判 `token_mismatch` → 只记事件、不写 Sticky、不清熔断。即「完整正文结束才成功结算」的冻结语义失效。
- `KeepProbe = true` 这一行是 dead write，没有任何路径把它传给 `ReserveProbe`。

### 2.5 P2-5【契约偏差 / P2】豁免候选未排在有新鲜完整样本且达标候选之后
- `handover.go:352-361` 直接取 `switchCandidates(plan)` 中第一个 `handoverCandidateEligible` 的目标，未按样本可用性/达标情况排序；`watch.go:336-353` 仅过滤 `RangeCap`，不排序。
- 违反 §4.3 第 239 行「被豁免的候选排在有新鲜完整样本且达标的候选之后」。因单请求单目标、无重试，该顺序直接影响 A1 命中率。
- 无具名测试覆盖（grep 未发现相关用例）。

### 2.6 P3-6【契约偏差 / P3】handoverProgressAllowed 仍受 giveUp 约束
- `watch.go:169-174` 首条件为 `if w.giveUp || ...`，与 §4.1 第 199 行「A1 不受 … giveUp 约束」字面冲突。
- 实际影响有限：`stream.go:1199-1202` 对 Blob（`blobLegacySwitchForbidden`）在 `onSlow` 中先调 `maybeStartHO()` 后 return，`setGiveUp()` 只在 `:1211` 的非 Blob 路径调用，故当前 Blob 路径不会置位 giveUp。记为契约偏差而非可复现故障。

---

## (3) validateHandoverResponse / validateBlobDigest

### 3.1 PASS 项（逐条核对 §5.2 / §7.1 / §7.3）
`handover.go:496-531`：
- 仅 206：`:497` `resp.StatusCode != http.StatusPartialContent` → 拒绝。
- Content-Range 唯一：`:500-503` `len(cr) != 1` → 拒绝；`:504-510` 解析并严格比对 `start=probeOffset, end=total-1, size=total`。
- Content-Length 唯一且等长：`:511-513` `len(cl) > 1 || resp.ContentLength != total-probeOffset`（缺失时 Go 置 ContentLength=-1，亦被拒）。
- Content-Encoding：`:515-520` 非 identity 非空拒绝；重复值拒绝。
- multipart：`:521-523` `multipart/` 前缀拒绝。
- no-store/private：`:524-529` Cache-Control/Pragma 含 `private`/`no-store` 拒绝。
- Docker digest：`validateBlobDigest()` `:534-550`——`Header.Values()` 取全部值（`:530`），恰好 1 个值、`sha256:` 前缀、64 位 hex、`hex.DecodeString` 合法、`expectSHA` 非空；`want` 由 `expectSHA` 去前缀并小写后 `EqualFold` 比对。符合 §7.1「唯一、规范、与 ExpectSHA 一致」，且未改通用 `digestFromHeader()`。
- ExpectSHA 来源：`handover.go:379` 取 `plan.ExpectSHA`；该值由冻结的严格 `ParsePath()` Claim 路径产生，本改动不改写它（§4.3/§10.6）。未在 handover 内重新解析 `BlobClaim`/`plan.Ref`，属沿用既有可信路径，不构成缺陷。
- 所有校验在数据写客户端前完成：`run()` `:423` 先校验，`:430-434` 才进入读循环。

### 3.2 P2-4【健壮性缺口 / P2】Content-Range 解析未拒绝尾随/歧义内容
- `handover.go:505`：`fmt.Sscanf(cr[0], "bytes %d-%d/%d", &start, &end, &size)`。`fmt.Sscanf` 只按格式消费指定项，不要求吃完整串；形如 `bytes 0-99/100, bytes 0-99/100` 或带尾随垃圾的值仍会得到 `err=nil`、三项数值正确，从而通过 `:508` 比对。
- 冻结契约 §5.2 第 284 行、§7.3 第 411/414 行要求「唯一且严格匹配」「重复或歧义的头拒绝」。
- 说明：本环境无 Go toolchain，未执行 `Sscanf` 探针；结论依据 `fmt.Sscanf` 的既定语义（不校验尾部输入）。属静态判定，建议以具名反例测试钉死。

---

## (4) 结算分类（§8.1）

### 4.1 PASS 项
- 中性放弃：`handover.go:235-251` `abandon()` — `CAS(0,2)` → `cancel()` → `body.Close()` → `body.settle(false, true)`（`parallel.go:1188-1202` 走 `ReleaseProbe`，中性）→ `releaseLease` → `buffer.close` → 归还并发槽/内存；不调 `reportSource`。
- 真实故障：`handover.go:254-271` `fail()` — 存原因码 → `cancel` → `Close` → `reportSource(..., false, Hint{Code, Mode:"handover_probe"})` → 归还租约/槽；`reportSource`（`parallel.go:987-1005`）在 ok=false 时一律 `OutcomeFail`，不写 Sticky。
- 探测阶段不写样本/Sticky：`handover.go` 无 `AddProxySpeed` / `ReportOutcome(OutcomeOK)` 调用（`grep` 核实）；成功只在全文结束后由 `stream.go:814-830` 的 defer `reportSource(outcome==outcomeOK)` 结算；`win.restart(handoverOffset)`（`stream.go:1332`）确保只把接管后字节归因目标，`noteSpeedWithBucket`（`:1530`）仅在 `sent==total` 时落 `proxy_speed`。
- 状态分类：任何非 206（`handover.go:423-428`）→ `fail("bad_response", respStatus)` → `OutcomeFail`。401/403 按真实故障、不重试（单目标、放弃后不换目标，`:303` 语义）；404/410、429、5xx 同样进真实故障；均未归入中性放弃。
- 超时 vs 客户端取消可分：`run():473-481` `parent.Err()!=nil` → abandon；`DeadlineExceeded`/`reqCtx.Err()` → fail。

### 4.2 P2-3【真实缺陷 / P2】429 的 Retry-After 未传入调度，具名测试空转
- `handover.go:263` 的 `Hint{Code: code, Mode: "handover_probe"}` 未设置 `RetryAfter`；`handover.go:427` 调 `fail(..., respStatus(resp))` 时也未从 `resp.Header` 解析 `Retry-After`。`scheduler.go:1541-1543` 只在 `Hint.RetryAfter > cool` 时延长冷却，因此 A1 探测到的 429 只走本地退避。
- 违反 §8.1 第 438 行「429 → … 沿用既有 Retry-After / 冷却语义」。仓库既有路径均正确传值：如 `parallel.go:836`、`stream.go:1947`、`gateway.go:2202`（`retryAfterHeader()`，`gateway.go:2589`）。
- 具名测试 `handover_named2_test.go:175-184` `TestHandoverProbe429UsesRetryAfterCooldown` 实际只调用 `probeSettlingBody.settle(false,false)` 断言 `SettleProbe(false)`，**完全未涉及 Retry-After，也未经过 `handoverProbe.fail()` / `validateHandoverResponse`**，属空转证据，不应作为该条已验证。

### 4.3 P1-2【真实缺陷 / P1】8s 探测 deadline 绑定到接管后供数 Body，worker 静默退出
- `handover.go:373`：`reqCtx, cancel := context.WithTimeout(ctx, hoDeadline)`（8s，自探测启动计时）；`:405` 把它传给 `rangeReq`，`parallel.go:1254` 用它建 `http.NewRequestWithContext`。
- 成功接管后（`handover.go:450-484` state=1 分支）仍由同一 worker 读同一 `resp.Body`，并把后续字节送 `h.ch`；`stream.go:1343` 把主循环 `up` 切到 `ho.ch`，`:1420-1518` 主循环靠 `<-up` 取数。
- 关键缺口：ACTIVE 状态下若 `Read` 返回非 EOF 错误（reqCtx 8s 到期必然发生），`:475-482` 调用 `h.fail(...)`，而 `fail()` 的 `CAS(0,2)` 因 state==1 失败并返回空操作，且**没有向 `h.ch` 发送 EOF/错误，也没有 close(h.ch)**（`run()` 只 `defer close(h.done)`，`:396`）。主循环于是永久停在 `tick` 分支（`sent < total`、`finished=false`），直到客户端断开。
- 违反 §5.2「probeDeadline 为探测时限（自探测启动计时）」+「同一 Body 在切换后继续作为实际供数 Body，不重新拨号」以及 §5.5 第 7–8 条（目标后续数据经同一 Body/唯一 writer）。
- 影响范围：仅开关打开时；任何不能在 8s 内传完的目标（实际大 Blob 均如此）会在接管后停滞。属静态推定，需 G5 真实 socket 长传验证，但代码路径本身明确。

---

## (5) Gateway.Options.ZeroStallBlobHandoverEnabled 默认 false 可机械判定 — PASS
- `internal/gateway/gateway.go:238`：裸 `bool` 字段，无任何初始化/赋值 true；注释明确默认 false、生产改 true 属外部授权边界。
- `gateway.go:360`：`zeroStallHandover: o.ZeroStallBlobHandoverEnabled` 直通赋值，无取反/默认值注入。
- 具名测试 `handover_test.go:11-18` `TestZeroStallBlobHandoverDisabledByDefault`：断言 `Options{}` 与 `New(nil, o)` 后 `g.zeroStallHandover` 均为 false。
- 任务书 §13.1 第 892 行的机械判据（`grep` 无 `= true`、`TestZeroStallBlobHandoverDisabledByDefault` 存在）成立。

---

## 建议收口顺序
1. 修 P1-1：让 `startHandover` 直接把带 `KeepProbe=true` 的候选传入 `ReserveProbe`（需 `rangeReq` 支持注入候选或在 A1 专用拨号路径复用同一候选），并删除 `handover.go:432` 的覆盖或保证 psb.cand 继承 KeepProbe/Gen/Epoch。
2. 修 P1-2：将 8s deadline 仅用于「等响应头 + 探测阶段」；接管成功后解除/替换 reqCtx，且 ACTIVE 分支任何 `Read` 退出都必须向 `h.ch` 送 EOF/错误或 close 通道。
3. 修 P2-3：`fail()` 从 `resp.Header` 取 `Retry-After`（`retryAfterHeader`）写入 `Hint`；补真正走 `handoverProbe.fail()` 的具名测试（429 Retry-After 120s 压过本地退避）。
4. 修 P2-4：把 Content-Range 改为严格整串解析（拒绝尾随/逗号多值），补反例测试。
5. P2-5 / P3-6：按 §4.3/§4.1 对齐候选排序与 giveUp 解耦。

上述 P0/P1 修复均会改变候选代码 SHA，须按冻结规则重跑绑定门禁并重新派发独立复核；本审查报告只针对当前 HEAD `de8e68c`，不构成任何阶段 PASS 或授权。
