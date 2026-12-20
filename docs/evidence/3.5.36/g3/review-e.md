# G3 独立只读复核 E — 修复后新轮（G3-C 的 P1/P2 是否真正关闭）

- 角色：Mirror Lens 3.5.36 G3 独立复核人 E（修复后新轮；未参与实施；与 G3-D 互不可见）。
- 候选 commit：`6e440601a0963cca1dc12ffc5cc1209f21811d0b`（worktree `/opt/data/cache/scratch/ml-3.5.36/repo`）。
- 前轮报告：`docs/evidence/3.5.36/g3/review-c.md`、`review-closure.md`；冻结任务书 `docs/3.5.36-unattended-delivery-R0.5.md`（blob `4ea8bc46352fa8ac361a83d7a3593d640b19eb68`，已 `git hash-object` 复核一致）。
- 方法：纯只读回源（复核起始 HEAD=6e44060、工作树仅 1 个未跟踪 G4 日志）；另在 scratch 全量副本 `g3e-build` 用 `golang:1.27` 容器做 `go build ./...`（RC=0）、具名测试（全绿）与反事实探针。**未改候选 repo、未提交**。报告的 scratch 探针为静态/受控验证，不替代 G4 全门禁与 G5 真机长传。
- **复核期间 HEAD 漂移记录**：报告写作期间工作树 HEAD 由 `6e44060` 前进到 `7a7cb31`（`test(g4): 归档 G3 修复后全量 test/race 日志`），`git diff --name-only 6e44060..HEAD -- '*.go'` 为空 → 生产 Go 代码逐字一致，本报告结论对 6e44060 与 7a7cb31 同样成立；新增提交只归档 `docs/evidence/3.5.36/g4/{test,race}.log`（gateway 分别 128.750s / 217.938s，均 ok）。本次复核全程未向该工作树写入。

## 结论（先给判定）

| 复核项 | 判定 |
|---|---|
| P1-1 KeepProbe 经 rangeReqCand 注入同一候选 | **已关闭** |
| P1-2 8s deadline 仅 PROBING 生效 + ACTIVE 错误投递 h.ch | **已关闭** |
| P2-3 429 Retry-After Hint | **未关闭（部分）** — 健康源生效；**降级源被 token_mismatch 判 stale，冷却不生效** |
| P2-4 Content-Range 严格整串 | **已关闭** |
| P2-5 候选排序 | **已关闭** |
| P3 giveUp 解耦 | **已关闭** |
| G3-B 1.1 DEFERRED EOF 守卫（parallel.go） | **已关闭** |
| 新重复结算 / 令牌泄漏 | 主路径**未见**；但发现**新回归（见 P1-NEW）**：降级源在头部失败阶段的失败结算被确定性丢弃 |
| rangeReqCand 对既有调用者零行为变化 | **成立** |
| reserveProbe 令牌归属 / 结算恰好一次 | **在成功/中性/探测内失败路径成立**；头部失败路径**不成立**（见 P1-NEW） |

**VERDICT=CHANGES_REQUIRED**（原因：P1-NEW 为新引入的 P1 结算回归；P0/P1 必须修）。

---

## 逐条证据（file:line 均回源 HEAD=6e44060）

### P1-1 KeepProbe 注入同一候选 — 已关闭
- `handover.go:428-431`：`cand := *picked.c; cand.KeepProbe = true; h := &handoverProbe{... cand: &cand ...}`。
- `handover.go:465`：`rangeReqCand(h.reqCtx, ..., h.cand.ID, logical, h.cand)` 注入 `h.cand`。
- `parallel.go:1275` `cand := injected`；`:1276-1278` 仅在 `cand==nil` 时另建候选；`:1279-1283` 用该 `cand` 调 `ReserveProbe`；`:1296` `probeSettlingBody.cand = cand`（同一对象）。
- `scheduler.go:666`（`if ctx != nil && !c.KeepProbe`）→ KeepProbe=true 不注册 ctx AfterFunc 自动回收。
- `handover.go:504-505`：`psb.mode = probeSettleDeferred; h.body.Store(psb)`，**已删除**旧 `h.cand = psb.cand` 覆盖。
- 结算两侧：`handover.go:292`（`fail` 用 `tgt.c = h.cand`）、`stream.go:1328`（成功用 `tgt.c = ho.cand`）。
- 结论：ReserveProbe 与结算使用同一携带 `ProbeTok` 的候选对象；原 dead-write 已消除。具名测试 `TestHandoverFailureAccountedBeforeCancel` 实跑 PASS。

### P1-2 8s deadline 仅 PROBING + ACTIVE 错误投递 — 已关闭
- `handover.go:427`：`reqCtx, cancel := context.WithCancel(ctx)` — 请求 ctx 不再携带 8s  deadlines。
- `handover.go:438-442`：`time.AfterFunc(hoDeadline, func(){ if h.state.Load()==0 { h.fail("probe_timeout",0) } })` — 8s 仅在 state==0(PROBING) 触发；`activate()` 的 `handover.go:369` `h.timer.Stop()` 在切入 ACTIVE 时停表。
- `handover.go:551-558`：ACTIVE 下任意 `Read` 退出（含 8s 到期后的非 EOF 错误）经 `select { case h.ch <- handoverChunk{err: err}: case <-h.reqCtx.Done(): }` 投递给主循环，不再静默退出。
- `stream.go:1478-1500`：主循环 `case ck, ok := <-up` 对 `ck.err` 分流（EOF→finished；其他→outcomeFail + savePartial + abortBlobResponse）。
- `handover.go:477-491`：TTFB/父取消出口新增排水 goroutine 关闭迟到 Body（review-b 1.4 的 P3）。
- 结论：8s 不再绑定接管后的供数 Body；ACTIVE 故障不再令主循环挂起。（G5 真机长传仍需单独取证。）

### P2-3 429 Retry-After Hint — 未关闭（部分）
- 正向：`handover.go:497-499` 在 429 时 `h.retryAfter = retryAfterHeader(resp.Header)`；`:295` `Hint{Code: code, Mode:"handover_probe", RetryAfter: h.retryAfter}`；`scheduler.go:1541-1543` `if hints[0].RetryAfter > cool { cool = hints[0].RetryAfter }`。Hint 管线正确。
- 健康源可用：scratch 探针 `TestG3E429RetryAfterCooldown`（ReserveProbe→tok=0→fail 429/RetryAfter=120s）→ 二次 ReserveProbe 被阻断 = true。
- **缺口**：降级源（已有 breaker 条目、半开探测）在 429 上不成立。链路：
  1. `parallel.go:1285-1304` 的 `default` 分支（非 200/206，含 429）在 `rangeReqCand` 内**先** `g.sched.ReleaseProbe(kind, cand)`（`:1302`），此时 `b.probing=false, b.probeTok=0`，但 `cand.ProbeTok` 仍非 0。
  2. `run()` 收到响应后 `validateHandoverResponse` 失败 → `fail("bad_response",429)` → `reportSource` 用 `tgt.c=h.cand`（`:292`，携带已失效的 ProbeTok）。
  3. `scheduler.go:1475-1480`：`else if c.ProbeTok != 0` 命中，`b.probeTok(0) != c.ProbeTok(tok)` → `stale="token_mismatch"` → 走 `:1508-1512` 仅记 stale 事件，**不计失败、不延长冷却**。
- scratch 探针 `TestG3E429DegradedSource`：降级源 ReserveProbe 得 tok=1 → ReleaseProbe → `h.fail(429,RetryAfter=120s)` → 1.1s 后 ReserveProbe **成功**（blocked=false）→ 冷却未按 120s 生效。
- 对照 `TestG3EPrefixPathAccounted`：同序列但用 ProbeTok=0 候选上报（前轮 `fail()` 用 `h.target` 的形态）→ 1.1s 后 ReserveProbe 被阻断（blocked=true）→ **前轮此路径本可结算**。
- 影响：违反任务书 §8.1「429 → 按真实故障结算并沿用既有 Retry-After/冷却语义」与「真实故障…按既有源故障分类结算」；限流/降级源在半开探测中反复 429/5xx 时不进冷却。具名测试 `TestHandoverProbe429UsesRetryAfterCooldown` 仍直接调 `b.settle(false,false)`（未走 `rangeReqCand→fail→ReportOutcome`），覆盖不到该缺口。

### P2-4 Content-Range 严格整串 — 已关闭
- `handover.go:592-601`：`fmt.Sscanf` 解析后，`:599` `if cr[0] != fmt.Sprintf("bytes %d-%d/%d", start, end, size) { return false }` 以重建规范串比对，拒绝尾随垃圾、逗号多值、前导零等歧义头。
- `TestHandoverContentRangeRejectsTrailingGarbage`（"bytes 0-3/4, bytes 0-3/4"）实跑 PASS。

### P2-5 候选排序 — 已关闭
- `handover.go:398-415`：`fallback` 记录首个合格候选；对 `len(sp)>=3 && medianInt64(sp)*1000 >= maxBps(hoFloorBps, g.peerMedianBps(...))` 者立即 `picked` 并 break，否则回退 `fallback`。符合 §4.3「被豁免候选排在有新鲜完整样本且达标候选之后」。

### P3 giveUp 解耦 — 已关闭
- `watch.go:169-172`：`handoverProgressAllowed` 首条件已去掉 `w.giveUp ||`，现为 `if total < w.minFile || sent <= 0`。符合 §4.1「A1 不受 giveUp 约束」。

### G3-B 1.1 DEFERRED EOF 守卫 — 已关闭
- `parallel.go:1220`：`short := err == io.EOF && !b.done && b.mode == probeSettleAuto` — short-read 分支补 `mode == probeSettleAuto` 守卫；第一处自动结算（`:1212`）与 `:1196`/`:1234` 亦受 mode 约束。DEFERRED 下 `Read` 到 EOF 不再自动成功结算。
- `p1a_fix_test.go:88-92` 补「第二次读到 EOF」断言；`handover_g3_test.go:41-56` `TestHandoverDeferredEOFDoesNotAutoSettle`。两测试实跑 PASS。

---

## 新矛盾检查

1. **rangeReqCand 对既有调用者零行为变化 — 成立**。`parallel.go:1247-1249` `rangeReq(...)` 转为 `rangeReqCand(..., nil)`；`:1275-1283` 注入为 nil 时仍按旧逻辑 `cand = &Candidate{ID: sourceID}` 并 `ReserveProbe`；`:1286-1304` 的 200/206 包装与错误/非 200 释放与旧 `rangeReq` 逐字一致。既有 Parallel/恢复/预检调用点行为不变。

2. **reserveProbe 令牌归属 — 成功/探测内失败路径成立，头部失败路径不成立（见 P1-NEW）**。成功：`handover.go:292`/`stream.go:1328` 携带 `ProbeTok` 上报，`b.probing=true` 且令牌匹配 → `ReportOutcome` 正常结算（`scheduler.go:1465-1480,1516-1521`）。异常：429/401/403/5xx/dial_error 时令牌在 `rangeReqCand` 已释放，再以带令牌候选上报 → stale。

3. **结算恰好一次 — 主路径成立，未见重复结算/令牌泄漏**：
   - `abandon`/`fail`/`activate` 分别以 `CAS(0,2)`/`CAS(0,2)`/`CAS(0,1)` 互斥（`handover.go:261,281,365`）；`probeSettlingBody.settle` 有 mutex+done（`parallel.go:1188-1202`）；`releaseLeaseOnce`/`releaseSlot`/`releaseMemory` 均以 `sync.Once` 保护（`:235-241,227-233`）。
   - `handover.go:209` `body` 改 `atomic.Pointer`，`stream.go:942,1350` 读取侧有 nil 守卫；`stream.go:1007` 只保留一处 `closeAllReaderGens`（已删重复 defer），handover 注册 readerGen（`:1349-1353`）纳入退出屏障。未见重复 settle 或永久 probing。
   - 反例在头部失败见 P1-NEW（那里是「结算 0 次」而非重复）。

---

## P1-NEW（新引入 P1，必须修）

**降级源在头部阶段失败时，失败结算被确定性丢弃，429 Retry-After 冷却不生效。**

- 触发条件：目标为已有 breaker 条目（`b.fails>0`）的 Preferred+RangeCap=1 源 → 半开探测（ReserveProbe 发真令牌）→ 上游在头部阶段返回 429/401/403/5xx 或连接错误。
- 机制：`parallel.go:1302`（及 `:1289`）在 `rangeReqCand` 内先 `ReleaseProbe` 清掉 `b.probing/b.probeTok`，但 `cand.ProbeTok` 未清；`handover.go:292` 的 `fail()` 以该失效令牌候选上报 → `scheduler.go:1475-1480` 判 `token_mismatch` stale → `:1508-1512` 不计失败、不延长冷却。
- 与前轮对比：前轮 `fail()` 用无令牌的 `h.target`（ProbeTok=0）上报，反而命中 `scheduler.go:1528-1548` 正常失败记账；本轮「以令牌候选结算」的修复（针对 G3-B 1.2）与 `rangeReqCand` 的提前释放相互抵消，使该路径由「可结算」退化为「必 stale」。
- 违反：§8.1「429 → 沿用既有 Retry-After/冷却语义」「真实目标故障…按既有源故障分类结算」；且重新打开 G3-B 1.2 的失败记账问题（限流/降级源在半开探测中反复失败却不进冷却）。
- 建议方向（不在本复核实施）：使头部失败路径结算时携带与当前 breaker 状态匹配的令牌归属（例如 `rangeReqCand` 对注入的 KeepProbe 候选在 200/206 之外的失败不提前释放，交由 `fail()` 结算；或结算时清除已失效令牌后再上报），并为「降级源 429 Retry-After」补一条真正走 `rangeReqCand→fail→ReportOutcome` 的具名测试。现有 `TestHandoverFailureAccountedBeforeCancel` 与 `TestHandoverProbe429UsesRetryAfterCooldown` 均用健康源/直接 `settle`，覆盖不到此路径。

---

## 验证记录（scratch，只读于候选 repo）

- `git rev-parse HEAD` = `6e440601a0963cca1dc12ffc5cc1209f21811d0b`；`git status --short` 仅 `?? docs/evidence/3.5.36/g4/test.log`。
- scratch 副本 `g3e-build`：`go build ./...` → RC=0；具名测试 `TestHandoverContentRangeRejectsTrailingGarbage / TestHandoverFailureAccountedBeforeCancel / TestHandoverDeferredEOFDoesNotAutoSettle / TestProbeSettlingBodyDeferredModeDoesNotAutoSucceedOnFullRead / TestHandoverProbe429UsesRetryAfterCooldown` 全 PASS。
- 反事实探针：`TestG3E429RetryAfterCooldown`（健康源，PASS）、`TestG3E429DegradedSource`（降级源，冷却未生效）、`TestG3EControlLiveToken`（令牌未释放，冷却生效）、`TestG3EPrefixPathAccounted`（ProbeTok=0 上报，前轮形态可结算）。输出已随本报告记录于上文。
- 证据绑定说明：`docs/evidence/3.5.36/g4/gates-first-pass.txt` 记 `HEAD=de8e68c`，`test.log`/`race.log` 为未跟踪文件且未见与 6e44060 的 SHA 绑定记录；此为证据/收口留痕问题，不属本次代码复核结论，另请主控绑定最终代码 SHA 重跑 G4。

**VERDICT=CHANGES_REQUIRED**（P1-NEW 为 P1，必须修；修后须按冻结纪律重绑最终 SHA、重跑 G4 并另派独立复核）。
