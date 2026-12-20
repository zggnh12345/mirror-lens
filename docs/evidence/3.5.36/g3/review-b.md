# G3-B 独立审查报告 — 并发、取消与资源生命周期

- **审查人**：独立审查人 B（未参与实施）
- **候选 commit**：`de8e68cf2b15d037fd9260f9ce56291586509c82`（worktree `/opt/data/cache/scratch/ml-3.5.36/repo`，HEAD 与该 SHA 一致，工作树干净）
- **冻结任务书**：`docs/3.5.36-unattended-delivery-R0.5.md`（重点 §8.1–§8.4、§5.5、§6）
- **审查方式**：静态逐行 + 在 scratch 副本（`g3/verify-repo`，未改动候选 repo）加临时具名测试，用 `golang:1.27` 容器实跑取证。
- **结论摘要**：发现 **2 项运行期已复现的 P1**、**3 项静态确认的 P2**、若干 P3；**不建议以当前候选直接判 G3-B PASS**。

---

## 1. `handover.go` — `handoverProbe.run` / 取消顺序 / DEFERRED 结算

### 1.1 `probeSettlingBody` DEFERRED 在“读满到 EOF”时仍自动成功结算（P1，运行期已复现）

- **位置**：`internal/gateway/parallel.go:1218-1226`（`Read` 的 short-read 分支未受 `mode` 约束）；对照 `:1212`（第一处 auto 结算**有** `mode == probeSettleAuto` 守卫）。
- **现象**：`probeSettlingBody.Read` 的第一处 auto-settle 被 `DEFERRED` 正确屏蔽，但 `short := err == io.EOF && !b.done` 触发的 `settleLegacy(!known || remain <= 0)` **没有 mode 守卫**。当探测 Body 被完整读到 EOF（`remain` 归零）时，`settleLegacy(true)` → `SettleProbe(true)` → `scheduler.go:706-708 delete(s.brk, k)`，即**在探测/正文刚读完时就成功结算**，早于主循环的最终摘要校验（`stream.go:1595`）。
- **违反冻结条款**：§8.2“A1 读满探测段**不**结算，只在接管并最终完成全文后成功结算”；§8.1“探测阶段只允许中性 `ReleaseProbe`，不得 `ReportOutcome(OutcomeOK)`”。
- **连带效应**：`SettleProbe(true)` 删掉 breaker 后，`tgt.c = ho.cand`（`stream.go:1325-1327`，携带同一 `ProbeTok`）在收尾 `reportSource(OutcomeOK)`（`stream.go:829`）会被 `scheduler.go:1479-1486` 判为 `token_mismatch` 而降级为 stale —— **最终成功既不写 Sticky，也不记成功样本**。
- **测试盲区**：`p1a_fix_test.go:72-95` 的 `TestProbeSettlingBodyDeferredModeDoesNotAutoSucceedOnFullRead` 只 `Read` 一次（`bytes.Reader` 返回 `(4, nil)`，非 EOF），从未触发 EOF 分支，因此假绿。`handover_named2_test.go:84-92/94-105` 等同样只直接调 `settle()`，不覆盖真实 EOF 路径。
- **复现证据**（scratch 副本具名测试 `TestG3DeferredEOFAutoSettle`，读两次至 EOF）：
  ```
  after full read to EOF: settles=[true] releases=[] done=true
  DEFERRED mode MUST NOT settle on full read+EOF, but settles=[true] releases=[]
  --- FAIL: TestG3DeferredEOFAutoSettle (0.00s)
  ```
- **结论**：**真实缺陷，P1**。`settle()` 本身（mutex + done，`parallel.go:1188-1202`）确为 exactly-once，但其**触发时机**在 DEFERRED 模式下被 EOF 分支绕过，导致探测阶段提前成功结算。

### 1.2 `fail()` 先 cancel 再上报，真实故障经常不计入熔断（P1，运行期已复现）

- **位置**：`internal/gateway/handover.go:254-271`，尤其 `:259 h.cancel()` 早于 `:263 reportSource(false, ...)`；候选错配见 `:263` 用 `h.target`（`ProbeTok=0`）而令牌在 `rangeReq` 的本地 cand（`parallel.go:1267-1272`）上。
- **机制**：`rangeReq` 用 `cand = &scheduler.Candidate{ID: sourceID}`（KeepProbe 默认 false）`ReserveProbe`，`scheduler.go:666-671` 注册 `context.AfterFunc(reqCtx, releaseProbeToken)`。`fail()` 先 `cancel()` 触发该**异步**回调；随后 `reportSource(false)` 用的是 `h.target.c`（无令牌）。
  - 若 AfterFunc 尚未跑完：`ReportOutcome` 见 `b.probing=true, c.ProbeTok=0` → `scheduler.go:1472-1473 stale="unowned"` → 走 `:1506-1511` 仅记 stale 事件，**`fails` 不增、冷却不生效**。
  - 若 AfterFunc 已跑完：才走 `:1528-1548` 正常失败记账。
- **违反冻结条款**：§8.2“真实协议/字节校验失败必须先确定失败分类并完成 settlement，再执行 close；**不得先 cancel 使错误变成中性释放**”；§8.1“真实故障按既有源故障分类结算”。
- **复现证据**（scratch 副本具名测试，模拟 `cancel()` 后立即以无令牌候选上报，200 次）：
  ```
  accounted=0 stale=200 (out of 200)
  failure accounting is racy: 200/200 reports were stale
  ```
  对照实验：在 `cancel()` 后 `time.Sleep(10ms)` 再上报则 `fails=2 probing=false`（失败被正确记账）——证明纯属**取消/上报顺序竞态**。
- **结论**：**真实缺陷，P1**。真实目标故障（dial_error / ttfb_timeout / bad_response / body_error / probe_timeout 中的非 EOF 分支）在实战顺序下大概率丢失熔断记账，故障源会被反复选中。

### 1.3 `abandon` 未等待 worker 退出即释放资源（P2，静态确认）

- **位置**：`handover.go:235-251`。顺序为 `cancel → body.Close → body.settle(false,true) → releaseLease → buffer.close → releaseSlot → releaseMemory`。
- **冻结要求**（§8.2 第 4 条 / §8.3 第 5 条）：`cancel(childCtx) → Body.Close() → 等待 probe worker 退出 → 释放资源/ReleaseProbe`。
- **缺口**：`h.done`（`handover.go:211`，`run` 在 `:396 defer close(h.done)`）**全仓无任何等待点**（grep 仅见定义与 close）。当 `abandon` 由主循环触发（`stream.go:1435 ring_discontinuity` / `:1509 client_cancel` / `:1520 old_source_completed`）时，worker 仍在 `Read`/发送，资源与令牌已先归还，未等其退出。
- **结论**：冻结顺序未实现，P2。`abandon` 由 worker 自身调用的路径（`:458/:474/:476/:478/:480`）不受影响。

### 1.4 header goroutine 的迟到响应 Body 未关闭（P3，静态确认）

- **位置**：`handover.go:404-407` 的 `go func(){ resp,err := rangeReq(...); hdrCh <- hdr{...} }()`，`hdrCh` 容量 1。
- **现象**：`run` 在 TTFB 超时（`:416-418`）或父取消（`:419-421`）时提前 return，不再读 `hdrCh`；若 `rangeReq` 随后返回带 Body 的响应，该 Body 被送入缓冲 channel 后无人关闭（`cancel()` 不会自动关闭已返回 header 的 Body）。
- **结论**：连接/Body 泄漏窗口，P3；无 goroutine 永久阻塞（buffered ch 可容纳一次发送）。

---

## 2. 预算 `tryAcquire` / `releaseSlot` / `releaseMemory` 归还时点

### 2.1 正常路径无重复归还、无永久占用（PASS）

- `tryAcquire` 原子加锁（`handover.go:57-66`）；`h.releaseSlot`/`h.releaseMemory` 分别由 `slotOnce`/`memOnce` 保护（`:220-231`），与 `activate` 的调用互斥重复；`startHandover` 早期返回（`:363-371`）成对归还 slot+memory。放弃（`abandon :248-249`）、失败（`fail :268-269`）、ACTIVE（`activate :327/:330`）均归还。**未发现重复归还**。

### 2.2 `activate` 出错分支永久占用 8 MiB 预算（P2，静态确认，正常流程不可达）

- **位置**：`handover.go:323-333`：`activate` 先 `CompareAndSwap(0,1)` 并 `releaseSlot()`（`:327`），但 `releaseMemory()` 只在 `buffer.activate` 成功时调用（`:329-331`）。若 `buffer.activate` 返回 err（`:171-173`），state 已为 1，内存未归还。
- **后果**：`stream.go:1311-1315` 随即便 `ho.abandon("activate_failed")`，但 `abandon` 的 `CAS(0,2)` 因 state==1 失败而直接 return，**不再补还 memory**。`memOnce` 永不触发 → 全局 `bytes` 永久 +8 MiB；累计 4 次即令 `tryAcquire` 恒失败（`:60 32MiB 上限`）。
- **可达性**：正常调用下 `readyFor`（`:306-320`）已保证 `off ∈ [start, start+n]`，该 err 分支实际不可达；属**潜在缺陷/健壮性**问题，P2（非运行期复现）。

### 2.3 ACTIVE 时提前归还内存记账（P3，设计权衡）

- `activate` 成功后即 `releaseMemory()`（`handover.go:330`），但 `probeBuffer`(4MiB) 与 `overlapRing`(4MiB) 的实际分配到请求退出才释放。4 个并发 ACTIVE + 4 个新探测时物理内存可达 64 MiB，超过 32 MiB 预算口径。属冻结口径（探测预算）与物理内存的差异，P3 记录、不判缺陷。

---

## 3. `stream.go` reader generation 注册表 / 退出屏障

### 3.1 按值捕获 Body（PASS）

- `stream.go:1362`（`gen.body = resp.Body`）、`:1366`（`body := resp.Body`）、`:1392`（goroutine 以形参接收）均在调用点捕获；`onSlow` 的 `resp = nresp`（`:1232`）发生在 `restartReader()`（`:1295`）之前，goroutine 内不读共享 `resp`。**符合 §8.3 第 1 条**。

### 3.2 退出屏障顺序与 2 秒超时（PASS，含一处冗余）

- `stream.go:1002-1008` 的 defer 顺序为 `closeAllReaderGens() → waitAllReaderGens() → finalRec.release()`，符合 §8.3 第 6 条。
- `waitAllReaderGens`（`:945-949`）用阻塞 `<-g.done`，**未使用 2 秒超时**；`blob_recovery.go:721-731` 的 `waitReaderDone(done, timeout)` 已成**死代码**（全仓无调用点）。**2 秒超时未被误用为 Release 许可，符合 §8.3 第 7 条**。
- 冗余：`defer closeAllReaderGens()` 同时出现在 `:1008` 和 `:1395`，LIFO 导致 `closeAllReaderGens()` 被调用两次（所有 Body 被 Close 两次）。对 http/probeSettlingBody 幂等，P3，但属冻结“唯一关闭者”语义的噪声。

### 3.3 handover worker 未纳入 generation 注册表（P1，静态确认）

- **位置**：`stream.go:1343 up = ho.ch` 接管后，`tryCompleteHO` 未为 handover worker 新增 `readerGen`；`gens` 只在 `restartReader`（`:1362-1364`）追加旧源 reader。`h.run` goroutine 及其 Body（`h.body`，`probeSettlingBody`）始终不在 `gens` 中。
- **后果**：
  - 主循环退出时 `closeAllReaderGens`/`waitAllReaderGens` 不覆盖 handover worker；
  - `r.Context().Done()` 分支（`:1507-1510`）与循环后（`:1519-1521`）仅在 `ho.state.Load() == 0`（PROBING）时 `abandon`，**ACTIVE(state=1) 时既不 `cancel()` 也不 `Close` 也不等待**；
  - worker 可能阻塞在 `resp.Body.Read`（无读截止，`handover.go:439`）或 `h.ch <-`（`:453`，最长等 `reqCtx` 8s 截止），而 `finalRec.release()`（`:1007`）已执行 —— 仍有访问者时归还锁。
- **违反冻结条款**：§5.5 第 5 步、§8.3 第 4/5/6/8 条（“接管后目标 reader 仍保持同一 generation”“请求退出时 cancel/Close 所有仍活跃 worker，等待全部 Done 后才能 release”）。
- **结论**：**真实缺陷，P1**。`h.done` 通道存在却从未被请求退出路径等待，generation 注册表对 ACTIVE 交接是空集。

---

## 4. Race 隐患

| 项 | 位置 | 级别 | 结论 |
|---|---|---|---|
| `probeBuffer` cond | `handover.go:120-185` | — | `mu`+`cond`，`append/activate/close` 均在锁内并在状态变更时 `Broadcast`；`bytesAt` 返回拷贝。**未见竞态/死锁**（单块 64KiB ≪ 4MiB，不会永久 Wait）。 |
| atomic 字段 | `handover.go:212-219`（`state/ready/bytes/firstByte/speedBps/failCode`） | — | 跨 goroutine 可变字段均已 atomic；单次写入的 `start/baseBps/reqCtx/cancel` 在 `go h.run` 前赋值。**未见问题**。 |
| 共享 `resp` 残留 | `stream.go:1232/1295/1362/1366/1392` | — | goroutine 按值捕获 Body，不读共享 `resp`。**符合 §8.3 第 1 条**。 |
| `h.cand`/`h.body` 跨 goroutine 读写 | 写：`handover.go:432-433`（worker）；读：`stream.go:1325-1327`、`handover.go:240-250`（主循环） | **P2** | 字段非 atomic、无显式同步。happy path 可经 `ready.Store/Load`（`:462`/`:1300`）建立 happens-before；但主循环在 `ready` 之前调用 `abandon`（`stream.go:1435/1509/1520`）时，`abandon` 日志读 `h.cand.Name`、清理读 `h.body` 与 worker 写入无同步 → **窄窗口数据竞争**。静态确认（未做 `-race` 运行期复现，因需完整 Gateway 集成夹具）。 |

---

## 5. 判定与建议

- **G3-B 判定**：**CHANGES_REQUIRED**。阻塞项为 §1.1（DEFERRED EOF 提前成功结算）、§1.2（fail 先取消导致故障记账丢失）、§3.3（ACTIVE handover worker 不在 generation 注册表、退出屏障漏等）。
- **最小修复方向**（供实施者参考，本审查不改代码）：
  1. `probeSettlingBody.Read` 的 short-read 分支同样受 `mode == probeSettleAuto` 约束；DEFERRED 模式下 EOF 不自动结算，成功结算只在收尾 verified-completion 显式进行；补一条“读满到 EOF”的具名测试（现有测试只读一次，不覆盖）。
  2. `handoverProbe.fail()` 先完成失败分类与 `body.settle(false,false)`/令牌结算，再 `cancel()`/`Close()`；或用携带 `ProbeTok` 的候选上报，消除 AfterFunc 顺序竞态。补“cancel 后立即上报”的具名回归（本报告的 200 次反例可直接转为 RED 测试）。
  3. 把 ACTIVE 后的 handover worker 登记为 reader generation（含 `cancel`/`done`/Body），请求退出路径统一 `cancel/Close → wait Done → checkpoint → Release`；ACTIVE 分支也必须触发。
  4. `activate` 出错时补 `releaseMemory()` 并显式清理 worker；消除双 `closeAllReaderGens` defer。
- **证据边界**：§1.1、§1.2 为运行期具名测试实测（scratch 副本 `g3/verify-repo/internal/gateway/g3_verify_test.go`、`internal/scheduler/g3_verify_test.go`，未改动候选 repo）；其余为逐行静态分析，未声称 `-race` 运行期复现。原候选 commit 及工作树保持未改、未提交。
