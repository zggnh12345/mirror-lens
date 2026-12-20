# G3-D 独立复核报告 —— 5 项 P1 修复关闭验证 + 新死锁检查

- 角色：Mirror Lens 3.5.36 G3-D 独立复核人（修复后新轮，未参与实施，只读）
- 候选 commit：`6e440601a0963cca1dc12ffc5cc1209f21811d0b`（worktree `/opt/data/cache/scratch/ml-3.5.36/repo`，HEAD 与该 SHA 一致）
- 工作树状态：`?? docs/evidence/3.5.36/g4/test.log`（唯一未跟踪文件；未修改任何 repo 文件、未提交）
- 冻结任务书：`docs/3.5.36-unattended-delivery-R0.5.md`（重点 §4.3 line 240/281、§5.5、§8.1–§8.3）
- 前轮报告：`review-a.md`（D1/D2）、`review-b.md`（1.1/1.2/3.3）、`review-c.md`、`review-closure.md`
- 复核方式：静态逐行回源 + `git show`/`grep`。**本环境无 Go toolchain（`which go` 空、`gofmt` 未找到），未运行 `go test`/`-race`**；`docs/evidence/3.5.36/g4/test.log` 为未跟踪文件，无 HEAD banner，不能作为绑定本候选 SHA 的运行期证据（见"证据边界"）。
- 行号均指候选 commit `6e44060` 当前工作树。

---

## 总判定

**VERDICT = CHANGES_REQUIRED**

5 项 P1 中 4 项已关闭（D1、G3-B 1.1、G3-B 1.2、G3-B 3.3）；**D2（租约归还）未完全关闭**——`releaseLeaseOnce/stopAndWait` 只覆盖了部分退出路径，ACTIVE 态下 5 条主循环提前 `return` 路径既不归还 `KindHandover` 租约也不调用 `stopAndWait`，构成 P1 级资源泄漏（任务书 §4.3 line 240/493 要求"请求退出/最终结算时归还一次"）。未发现新死锁。

| 项 | 结论 | 证据锚点 |
|---|---|---|
| D1 激活边界竞态 | **已关闭** | `handover.go:522-528,529-545`；`stream.go:1345,1413-1430` |
| D2 租约 releaseLeaseOnce/stopAndWait | **未关闭（部分）** | 已覆盖：`handover.go:235-256,272,300`；`stream.go:1315,1446,1520,1531`。**遗漏**：`stream.go:1424,1454,1475,1491,1507` |
| G3-B 1.1 DEFERRED EOF 守卫 | **已关闭** | `parallel.go:1212,1220,1234`；`p1a_fix_test.go:88-97`；`handover_g3_test.go:43-56` |
| G3-B 1.2 fail 先结算后 cancel | **已关闭** | `handover.go:280-305,497-499`；`parallel.go:1275-1283`；`scheduler.go:666,1472-1478,1541-1543`；`handover_g3_test.go:22-41` |
| G3-B 3.3 ACTIVE worker 注册 generation + 屏障等 h.done | **已关闭** | `stream.go:928-951,1004-1010,1346-1353,1530-1532`；`handover.go:245-256,456` |

---

## 逐条复核

### D1 —— 激活边界竞态（worker buffer.append 失败后 state==1 转交 h.ch）：**已关闭**

修复落在 `handover.go` worker 读循环，分两个互补分支：

1. `handover.go:522-528`：读块后若 `h.state.Load() == 1`（激活已发生），直接把块拷贝后送入 `h.ch`，`select` 带 `<-h.reqCtx.Done()` 出口，不阻塞。
2. `handover.go:529-545`（原 D1 缺口点）：`buffer.append` 返回 `errProbeStopped` 后，二次判定状态：
   - `state==1`（`:532`）：把"已读未入缓冲"的块拷出送 `h.ch`（`:533-538`），同样带 reqCtx 出口；
   - `state==0`（`:539`）：`abandon("buffer_stopped")` 后退出；
   - `state==2`（`:542`）：静默退出。

**不重不漏验证**：
- `probeBuffer.append`（`handover.go:136-151`）在 `b.active||b.closed` 或 offset 不等时于 `copy`(`:148`) 之前返回，失败块**不会**进入 `b.n`；`buffer.activate`（`:168-178`）在 `b.mu` 下把 `[off-b.start:b.n)` 拷入 `pendingHO`。故失败块只会出现在 `h.ch`，不会与 `pendingHO` 重复。
- 顺序：`stream.go:1345` 把 `up = ho.ch`，主循环先喂 `pendingHO`（`stream.go:1413-1430`）再读 `up`（`:1432`），切换前快照字节先于切换后块，顺序保持。
- `h.ch` 容量 4（`handover.go:434`），worker 所有发送点均带 `reqCtx.Done()` 出口（`:524-528,534-538,554-557`），不永久阻塞；worker 从不 `close(h.ch)`，主循环靠 ACTIVE 错误块（`handover.go:555`）结束，无挂起。
- 背压唤醒路径（worker 阻塞在 `cond.Wait()`→激活 Broadcast→返回 errProbeStopped）由 `:532` 同一分支覆盖。

判定：D1 的两处入口（check-then-act 与 cond 唤醒）均已闭合，静态语义正确。**G5 真实 socket 长传仍须取证**（本报告不做运行期承诺）。

### D2 —— 租约 `releaseLeaseOnce/stopAndWait`：**未关闭（部分）**

**已修部分（成立）**：
- `handover.go:224,235-241`：`releaseOnce` 改为 `leaseOnce sync.Once`，新增 `releaseLeaseOnce()`，幂等归还 `h.lease`。
- `handover.go:245-256`：`stopAndWait()` 对 ACTIVE 态 cancel+Close Body、对 PROBING 态 `abandon`，随后 `<-h.done` 等 worker 退出（"Done 是唯一退出证明"），最后 `releaseLeaseOnce()`。
- `abandon`（`:272`）、`fail`（`:300`）统一走 `releaseLeaseOnce()`，重复归还被 `sync.Once` 吞掉。
- 主循环已把 4 个原 `abandon` 点替换为 `stopAndWait`：`stream.go:1315`（activate 失败）、`:1446`（ring 不连续）、`:1520`（客户端取消）、`:1531`（循环后正常收尾）；`activate`（`handover.go:371-374`）不再持有租约相关的遗漏。

**未闭合部分（P1）**：`activate()` 只 `releaseSlot`/`releaseMemory`（`handover.go:371-374`），**不归还租约**；任务书 §4.3 line 240/493 要求"接管成功后随 tgt 移交……在请求退出/最终结算时归还一次"。但以下 ACTIVE 态主循环提前 `return` 路径**未调用 `stopAndWait`、也未归还租约**：

| 路径 | file:line | 触发条件 |
|---|---|---|
| pendingHO 写客户端/落盘失败 | `stream.go:1424` | `writeChunk(pending)` 返回非 `errOverrun` 错误 |
| up 块写失败 | `stream.go:1454` | `writeChunk(ck.b)` 失败 |
| 预算耗尽（有字节） | `stream.go:1475` | `exhausted()` 真 |
| 预算耗尽（错误块） | `stream.go:1491` | `exhausted()` 真 |
| 目标供数非 EOF 错误 | `stream.go:1507` | `ck.err != nil` 且非 EOF（对应 worker 在 ACTIVE 读错误时投递的 err 块，`handover.go:555`） |

这些路径发生时 `ho.state==1`（`tryCompleteHO` 已 CAS 成功，`stream.go:1313`），租约仍 held。函数返回后运行的 defer（`stream.go:1004-1010`）只做 `closeAllReaderGens → waitAllReaderGens → finalRec.release`：它 cancel/Close 了 handover gen 的 Body（`stream.go:941-944`，`cancel: ho.cancel`），能唤醒 worker，但**不含 `releaseLeaseOnce()`**；`reportSource` defer（`stream.go:814-830`）只结算 breaker/sticky，也不归还租约。全仓 `releaseLease`/`releaseLeaseOnce` 调用点（`stream.go` 的 494/519/530/586/604/610 属其它函数；`handover.go:238,255,272,300`）无覆盖这些出口。

后果与 D2 原缺陷一致：`KindHandover` 租约名额永久占用（`lease.go:326-331` held 只增不减，`Release` 是唯一归还口 `lease.go:212-236`，无 ctx 自动回收），泄漏累积会占满该源交接名额乃至普通派发槽。属资源/账务 P1，与 `review-a.md:82-86` 同源。

**修复要求（P1）**：上述 5 条提前 `return` 之前补 `ho.stopAndWait()`（或把 `releaseLeaseOnce()` 纳入退出 defer 的幂等收尾，但要保证 Cancel/Close→等 Done→Release 顺序不被打破）；建议用单一 defer 统一覆盖 ACTIVE 所有出口并配具名测试（见证据边界）。

### G3-B 1.1 —— DEFERRED EOF 守卫：**已关闭**

- `parallel.go:1220`：`short := err == io.EOF && !b.done && b.mode == probeSettleAuto` —— 原无 mode 守卫的 EOF 自动结算点已补 `b.mode == probeSettleAuto`。
- 第一处自动结算 `parallel.go:1212`（`b.mode == probeSettleAuto`）与 `Close()` 结算 `parallel.go:1234`（`if b.mode == probeSettleAuto`）均已有守卫；DEFERRED 模式下 `settle()` 只能由显式调用触发（生产代码唯一显式调用为 `handover.go:270` 的中性放弃 `b.settle(false,true)`；成功结算走 `stream.go:829` 的 `reportSource`）。
- 具名测试：`p1a_fix_test.go:88-97` 补了第二次读到 EOF 的断言（DEFERRED 下 `settles/releases` 均为空，随后 `b.settle(true,false)` 才成功）；`handover_g3_test.go:43-56` 复现"读两次至 EOF"路径。静态语义正确，EOF 不再提前成功结算。

### G3-B 1.2 —— fail 先结算后 cancel：**已关闭**

- `handover.go:280-305`：`fail()` CAS(0,2) 后，`timer.Stop()`(`:285-287`) → 用携带 `ProbeTok` 的 `tgt.c = h.cand`(`:290-293`) → `reportSource(false, Hint{Code, Mode:"handover_probe", RetryAfter})`(`:294-295`) **先完成故障分类结算** → 才 `h.cancel()`(`:296`)→`b.Close()`(`:297-299`)→归还租约/槽/内存(`:300-303`)。取消与上报顺序已反转为"结算先于 cancel"。
- 令牌同一性：`startHandover`（`handover.go:428-431`）构造 `cand` 并置 `KeepProbe=true`，`run`（`:465`）经 `rangeReqCand`（`parallel.go:1253,1275-1283`）把**同一对象**注入 `ReserveProbe`，`c.ProbeTok` 写回该对象（`scheduler.go:662`）；`fail` 上报用的正是该对象。KeepProbe 使 `ReserveProbe` 不再注册 ctx 自动回收（`scheduler.go:666`），消除 AfterFunc 顺序竞态。
- `ReportOutcome`（`scheduler.go:1472-1478`）见到 `b.probing && c.ProbeTok != 0 && 匹配` → 不判 stale → `default` 分支 `fails++` 并写冷却（`:1528-1548`），`Hint.RetryAfter` 在 `:1541-1543` 生效；429 的 `Retry-After` 由 `handover.go:497-499` 解析填入。
- 具名测试 `handover_g3_test.go:22-41` 复现"cancel 后立即以无令牌候选上报 200/200 判 stale"的反例，修复后失败被记入熔断、`ReserveProbe` 应返回 false。静态链路正确；**测试实跑见证据边界**。

### G3-B 3.3 —— ACTIVE worker 注册 generation + 退出屏障等 h.done：**已关闭**

- `stream.go:1346-1353`：接管成功后 `genSeq++` 并 `gens = append(gens, &readerGen{id, body: ho.body.Load(), cancel: ho.cancel, stop: make(chan struct{}), done: ho.done, ch: ho.ch})`，`currentGen` 指向它。→ ACTIVE 目标 worker 进入注册表，其 `done` 就是 `ho.done`（worker 在 `handover.go:456` `defer close(h.done)`）。
- 退出屏障：`stream.go:1004-1010` 的 defer 顺序为 `closeAllReaderGens() → waitAllReaderGens() → finalRec.release()`，符合 §8.3 line 650/468；`waitAllReaderGens`（`:947-951`）对每个 gen 阻塞 `<-g.done`，含新注册的 handover gen。原重复的 `defer closeAllReaderGens()` 已删除（diff 移除 `stream.go` 原 `:1407` 一处），`body==nil` 已加保护（`:942-944`、`:1364-1366`）。
- 主循环 ACTIVE 不再漏管：`stream.go:1518-1521` 客户端取消分支由原 `ho.state.Load()==0` 才 abandon 改为无条件 `ho.stopAndWait()`；`:1530-1532` 循环后同样无条件调用。ACTIVE 态 cancel/Close→等 Done→Release 顺序成立。
- 原子 body 指针：`handover.go:209` `body atomic.Pointer[probeSettlingBody]`，写入点 `:505`、读取点 `:248/:268/:297` 与 `stream.go:1350` 均经 `Load()`，消除早期 abandon 的数据竞争。
- 与 G3-C P1-2 的联动：`startHandover` 改 `context.WithCancel`（`handover.go:427`），8s 改为仅 PROBING 生效的 `time.AfterFunc`（`:438-442`），ACTIVE 读错误一律向 `h.ch` 投递（`:551-558`）而非静默退出；ACTIVE 态无读截止导致的挂起被消除。

---

## 新死锁检查（4 项）

1. **`stopAndWait` 与 `closeAllReaderGens/waitAllReaderGens` 的 defer 顺序**：**无新死锁**。`stopAndWait`（`handover.go:245-256`）在主循环同步执行、先 cancel/Close 再 `<-h.done`；worker 所有可能阻塞点均有 reqCtx 出口——`resp.Body.Read` 由 `b.Close()` 或 reqCtx cancel 解除（`:248-250`），`h.ch` 发送由 `reqCtx.Done()` 解除（`:524-528,534-538,554-557`），`buffer.append` 的 `cond.Wait` 由 `buffer.close()` Broadcast 解除（`:273`）。defer 中 `waitAllReaderGens` 等待的 `ho.done` 此刻已关闭，不二次阻塞。重复调用 `stopAndWait`（如 `:1446` 后再次到 `:1531`）因 `sync.Once` 与已关闭通道而幂等无害。
2. **`h.ch` 背压**：**无新死锁**。容量 4，主循环 ACTIVE 时持续读 `up=ho.ch`；即使主循环提前 return，defer 的 `closeAllReaderGens` 会 `ho.cancel()` 使 worker 的 select 走 `<-reqCtx.Done()` 出口。注意：这一"能唤醒"依赖 `rec != nil` 时 defer 已注册（见下"证据边界"）；本轮 D2 泄漏正是该 defer 不归还租约所致，而非死锁。
3. **timer 取消时机**：**无新死锁**。`time.AfterFunc`（`handover.go:438-442`）回调只读 `state==0` 再 `fail`；`fail/abandon/activate`（`:264-266,285-287,368-370`）均 `timer.Stop()`。回调与 CAS 竞争由 `CompareAndSwap(0,2)`（`:281`）/`(0,1)`（`:365`）线性化：激活先赢则回调读 state==1 空操作；timer 先赢则激活 CAS 失败返回 `errProbeStopped`。`Stop()` 不等在飞回调，但回调的 CAS 失败分支是空操作，无副作用。
4. **原子 body 指针**：**无新死锁/无解引用空指针**。`atomic.Pointer` 读写均有 nil 检查（`handover.go:248,268,297`；`stream.go:942,1350`）；ACTIVE 态 `resp.Body` 必为 `probeSettlingBody`（`rangeReqCand` 对 200/206 包装，`parallel.go:1286-1300`，且 `validateHandoverResponse` 只接受 206，`handover.go:584`），故 `:505` 必然 Store，`:1350` 的 `body` 非 nil。

---

## 其它观察（非本轮 P1，记录不判）

- `stream.go:1004-1010` 的收尾 defer 仅在 `rec != nil`（`:999`）时注册；原无条件 `defer closeAllReaderGens()` 已在修复中删除。若某路径 `rec == nil` 但存在 reader gen，则无屏障等待——但 `tryCompleteHO` 要求 `rec != nil`（`stream.go:1305`）才能激活 handover，故 ACTIVE 态必有该 defer；非 handover 的普通 reader gen 依赖请求上下文收尾，属既有设计，不新增本轮判定。
- `handover.go:407-412` 的迟到 header Body 关闭 goroutine 读 `hdrCh` 一次，容量 1，不永久阻塞。

---

## 证据边界

- 本轮为静态只读复核，**未运行 `go test` / `-race`**（环境无 Go toolchain）。D1、D2、G3-B 3.3 无具名运行期测试直接证明（D1/2/3.3 仅静态链路）；G3-B 1.1/1.2 有具名测试落盘，但未能实跑复验。
- `docs/evidence/3.5.36/g4/test.log`（未跟踪，mtime 11:38:31 晚于 HEAD 11:36:30）显示全仓 `ok`，但**无 HEAD banner、无命令 argv/退出码绑定**，按冻结纪律不能作为绑定本候选 SHA 的 G4 证据；G4 须在新轮以绑定 `6e44060` 的方式重跑。
- 前轮 `review-a/b/c` 的 P1 编号为静态/运行期证据混合；本轮只按委托的 5 项逐条回源，未替 G3-C P1-1/P1-2 单独下结论（其修复链路见 G3-B 3.3 联动段与 D2 段引用）。
- 未修改仓库任何文件、未提交、未推进任何状态。

---

**VERDICT = CHANGES_REQUIRED**（P1 D2 未完全关闭；其余 4 项已关闭；无新死锁）
