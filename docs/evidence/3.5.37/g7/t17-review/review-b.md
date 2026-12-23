# T17 跨段接管（R0.4）只读审查 — review-b

- 仓库：`/opt/data/cache/scratch/ml-3.5.36/repo`，HEAD `7eb5e07662b18725deacbf489830e17f2d85809b`
- 基线：六文件 `source.sha256` 全部 `OK`（`sha256sum -c`，退出 0）
- 六文件：`parallel.go`(M)、`delivery_loop.go`(M)、`handover_controller.go`(M)、`frontier.go`(??)、`frontier_socket_test.go`(??)、`frontier_transition_test.go`(??)
- tracked diffstat：`3 files changed, 216 insertions(+), 101 deletions(-)`
- 方法：纯静态审阅（read/grep/git diff）。**未跑测试、未构建、未联网、未改仓**。所有"反例"是逻辑推演，不是实测结果。

---

## A. 测试判别力

### A1【高】`TestT17CompletePrefetch` 测不出 T06 护栏 —— 删掉 `!frontierPrefetched` 仍绿

- `frontier_transition_test.go:96-110` 用 `parFixture`，而 `parallel_test.go:142` 的 `g.par = ParOptions{Enabled, MinSize, ChunkSize, Workers}` **不含** `WatchWindow`/`WatchMBps` → `newStreamWatch` 回落 `window=10s`、`limitKB=3MiB/s`（`watch.go:58-63`）。
- 19MiB 回环下载远短于 10s，`slowMeasured()`（`watch.go:135-141` 要求 `dur >= w.window`）恒 false → `MaybeStart` 根本不会被调用，`Probes` 必然不变。
- **反例**：删除 `frontier.go:193` 的 `&& !frontierPrefetched(...)`，`TestT17CompletePrefetch` 仍然通过（`:107` 只断言 `Probes` 计数不变 + 正文相等）。
- 唯一直接测该谓词的 `TestPrefetchedFrontierCannotTriggerByHistory`（`p3_named_test.go:203-240`）只**两次调用纯函数** `frontierPrefetched`（`:227`、`:237`）。它构造的"历史速度"写进局部 `stats` 后，唯一用处是 `if sourceSpeed(stats, 0) <= 0 { t.Fatal }`（`:234-236`）——从未喂给 `MaybeStart`/`evaluate`。测试名里的 "CannotTrigger" **没有任何可失败的触发路径**。
- **缺口**：不存在任何测试在 `slowMeasured()==true` 的前提下走过 `evaluate()` 的 `slowMeasured && !frontierPrefetched` 组合分支（`frontier.go:191-196`）。

### A2【高】`TestT17Socket` 的 6s 预算只有把窗口压到 1s 才成立 —— 掩盖生产死区

- `frontier_socket_test.go:29-30` 强制 `WatchWindow = time.Second`、`WatchMBps = 1`；生产默认是 `WatchSec: 10` / `WatchMBps: 3`（`config.go:453-454`）。
- `:66-76`：6 秒拿不到响应即 `t.Errorf("...no takeover before gate release")`。
- **反例**：把 `WatchWindow` 改回生产值 `10*time.Second` 跑 `segment1`——该段 owner 阻塞在 `release` 通道（`:44-50`），`slowMeasured` 需要 `dur >= 10s`（`watch.go:137`），而断言只有 6s → 必然超时报错。
- **反例（segment0）**：owner 用 `p3SlowOwner`，节奏 64KiB/300ms ≈ 0.21MiB/s（`p3_wiring_test.go:21-26`），2MiB 段需 ~9.4s < 10s 窗口 → 生产窗口下段 0 永远不判慢，测试同样失效。
- 结论：该测试的通过**依赖非生产窗口参数**，不能作为"生产配置下能接管"的证据。

### A3【中】`TestT17ReadyAcrossBoundary` 魔数耦合 + 单条复合断言

- `frontier_transition_test.go:26-27` 同样强制 `WatchWindow=time.Second` / `WatchMBps=1`；`:44` 7s 阻塞、`:52` 5s 兜底、`:68-74` 2s 探测供数窗口——全部是调参出来的时序，任一改动即翻红或假绿。
- `:88` 把 4 个独立条件（`tryParallel` 返回值 / `start==prefix` / `commits` 增量 / 正文相等）塞进一个 `if`，失败时 `:89` 只打印 `probe/delivered/commits`，**不打印 `start` 是否等于 `prefix`**，`start` 字段缺失 → 定位信息不足。

### A4【低】开关关闭有覆盖，但无"新代码零副作用"断言

- 已有覆盖：`p3_equiv_test.go:47,79,92` 显式 `g.zeroStallHandover = false`（注释 `§8.4：开关关`）做字节等价；`handover_controller_test.go:140-142` 断言关闭时 `MaybeStart` 不置 `hoTried`。
- 缺口：`delivery_loop.go:127` 的 `if d.front != nil { d.front.promote(...) }` 在关闭路径上是否**从未**执行，只能靠 `p3_equiv` 的整体等价间接推断，没有针对 `d.front == nil` 的直接断言。

---

## B. 失败重试的实际源

### B1【高】探测面**没有重试**：`hoTried` 一次性闩，且在 `StartProbe` 之前置位

- `handover_controller.go:342` `c.hoTried = true` → `:344` `h := c.cmds.StartProbe(...)` → `:345` `c.ho = h`。`StartProbe` 返回 nil 时 `:359 return false`，**闩已落**。
- 全仓 grep `hoTried` 仅两处：字段声明 `:174` 与 `c.hoTried = true` `:342`。**没有任何复位点**。
- 重试闸门有两道且都永久关闭：`MaybeStart:336` 首个条件即 `c.hoTried`；`evaluate`（`frontier.go:191`）`if !c.hoTried` 才会再尝试。
- **反例（并发预算耗尽）**：`globalHandoverBudget.tryAcquire()`（`handover.go:57-66`）受 `hoMaxProbes = 4`（`handover.go:33`）限制。5 个并发慢请求里，第 5 个 `tryAcquire` 失败 → `startHandover` 返回 nil → `hoTried=true, ho=nil`。即使另外 4 个随后 `releaseSlot()`（`handover.go:68-74`），该请求也**永久**失去无感换源。
- **反例（候选资格瞬时不满足）**：`handoverCandidateEligible` 要求 `Preferred && RangeCap==1 && sourceIDFor 不同`（`handover.go` 1380 段）。任一瞬时条件不满足即消耗掉唯一一次机会。
- 与 `HANDOFF.md` 第 9 行"候选失败…恢复旧代继续供数"的对照：那句话只描述**数据面**（旧代确实继续供数），**探测面实际是一次即止，无重试源**。

### B2【高】`TryComplete` 的 `Activate` 失败同样不重试，且状态机自锁

- `handover_controller.go:399-405`：`Activate` 出错 → `StopAndWait()`、`admissionClosed=false`、`state=hoStateNormal`、`return false`。但 `c.ho` **未置 nil**、`hoTried` 仍 true。
- 下一轮 `evaluate`（`frontier.go:197`）`c.ho != nil` → 走 `:207 c.TryComplete()` → `:367 state != hoStatePrepare`（已是 `hoStateNormal`）→ 恒 false。
- **反例**：探测缓冲一次读错误（`errRingDiscontinuity`/`errRingOverflow`，`handover.go:44-45`）就让本请求永远无法接管，直到请求结束。

### B3【中】真正的"失败重试"只有正文失败这一条，且与写失败路径割裂

- 唯一重试：`parConsumeHandover` 返回 `errFrontierCandidate`（`parallel.go:101` 渠道关闭且未存满 / `:124` `ck.err != nil`）→ `parallel.go:930-946` `hoCtrl.StopProbe()` + `parRebuildFromFrontier`（T11 策略 B）。
- **不重试**：`submitOwnerBlock` 的错误在 `parallel.go:84/:111` 原样返回——偏移不连续（`delivery_loop.go:108`）、越界（`:111`）、`.part` 写失败（`:114`）、客户端写失败（`:123`）。这些**不**被 `errors.Is(err, errFrontierCandidate)` 命中 → `parallel.go:931` 直接 `abort()`。
- 重建后 `hoCtrl` 不重建、`hoTried` 仍 true → **重建出来的请求同样失去探测能力**（`hoCtrl.stats.Rebuilds` 只计数，不复位闩）。

### B4【中】`drain` 失败不回滚，与 `Activate` 失败不对称

- `handover_controller.go:415-418` `if !drain(oldGen) { return false }`：返回时 `:396 state=hoStateFreeze` → `:410 state=hoStateDrain`、`:397 admissionClosed=true`、`:409 invalidateCurrentGen()` **均已生效**，却不恢复准入、不复位 state。
- 后果：`TryComplete:367 state != hoStatePrepare` 恒 false；`beginWrite:465` 因 `admissionClosed` 恒拒 → 旧代全部 worker 以 `errAdmissionClosed` 失败，请求 fail-closed 中断。
- 对比 `:400-405` 的 `Activate` 失败是**恢复**的。`handover_controller.go:394-395` 注释"失败时不触碰旧代，恢复准入与旧代继续供数"**只对 Activate 成立，对 drain 不成立**，注释与实现不一致。

---

## C. 开关关闭行为

### C1【结论：结构上隔离正确，无 nil 调用、无新代码渗入】

逐条核对：

| 关闭时的新增点 | 关闭行为 | 依据 |
|---|---|---|
| `firstCtx`/`stopFirst` | 不创建；`defer stopFirst()` 在 `if` 块内，不注册 | `parallel.go:573-578` |
| `stopFirst()` 调用点 | 只在 `hoCtrl.drain` 闭包内（`:687`），闭包仅在 `:649 if g.zeroStallHandover` 内注册 | `parallel.go:684-691` |
| `front` / `hoCtrl` / `ownerDone` | 均不创建 | `parallel.go:645-700` |
| 第 0 段交付 | 走 `else` 分支原同步读 + `submitOwnerBlock` | `parallel.go:948-999` |
| 段序交付 | `:993 loop.deliverInOrder()` → `context.Background()`（`delivery_loop.go:197`），与改动前一致 | `delivery_loop.go:197-207` |
| `promote` | `delivery_loop.go:127 if d.front != nil` 短路 | — |
| `frontierPrefetched` | 只被 `evaluate`（`frontier.go:193`）调用，`evaluate` 只被 `front.deliver`（`frontier.go:289`）调用 → 关闭时不触达 | — |
| `MaybeStart` | `handover_controller.go:336` 首条件 `!c.gw.zeroStallHandover` 短路；`handover_controller_test.go:140-142` 已断言 | — |

`deliverInOrderContext` 的新 `ctx` 参数只被 `parRebuildFromFrontier:303` 使用（`parallel.go:303`，其 `ctx` 来自 `:162 context.WithCancel`），关闭路径走的 `deliverInOrder()`（`delivery_loop.go:197`）固定传 `context.Background()`，**行为零变化**。

### C2【中】默认关闭 —— 新代码在默认配置下根本不运行

- `main.go:447` 注释：「设置页『分片并行 → 无感换源』；**默认 false**，保存后需重启生效。」
- `config.go` Parallel 默认块（`:440-460`）**没有** `SeamlessSwitch` 项 → Go 零值 `false`。
- 也就是说 T17 全部新逻辑默认不执行；而唯一证明"关闭等价"的 `p3_equiv_test.go` 是**测试内**显式置 false，`main_wiring_r4_test.go:124` 只做 AST 级接线检查、不跑行为。
- **风险**：开/关两条路径的行为差异没有任何端到端测试同时覆盖（开：3 个 T17 测试；关：`p3_equiv`），两者共用的 `submitOwnerBlock`/`deliverInOrderContext` 改动只在关的一侧被回归保护。

### C3【低】`ctx` 语义在注释里被混淆

- `drain` 闭包里 `cancel()`（`parallel.go:688`）取消的是 `:633 context.WithCancel(ctx)` 的**子 ctx**，它同时是 `front.ctx`（`:697`）。
- 而 `TryComplete:422` 的 `c.parMode && c.ctx.Err() != nil` 检查的是 `c.ctx = watchCtx`（`parallel.go:694`），**不是**同一个 ctx。
- 两者取消时机不同：`front.ctx` 在 drain 开始即被取消，`watchCtx` 只在原请求 ctx 死亡（`parallel.go:533-534`）时取消。
- `handover_controller.go:420-421` 注释只写「Drain 后复查取消」，未点明是**另一个** ctx，容易被读成"drain 后复查同一个 ctx"。逻辑本身是 fail-closed 的（`:422` 返回 false → `evaluate` false → `frontier.go:292 f.ctx.Err()` 返回错误 → `parallel.go:896-900 abort()`），但注释与实现的对应关系需要补。

---

## D. 速度窗口 / 性能风险

### D1【高】生产窗口死区 `[chunk/WatchWindow, WatchMBps) = [0.4, 3) MiB/s` —— 该区间永不触发接管

推导链：

1. `slowMeasured()` 要求 `dur >= w.window`（`watch.go:137`），生产 `window = WatchSec = 10s`（`config.go:454` → `main.go:464`）。
2. `snapshot()` 在 owner 晋升后清空样本并把 `winStart` 钉到该 slot 的 `since`：`frontier.go:149-158`，其中 `:152 resetForOwnerPromotion()` 清 `samples/winBytes/blocked`（`watch.go:222-231`），`:153 sw.winStart = s.since`。
3. 触发重置的前提 `s.target != f.sampled` 由 `promote()` 保证：`frontier.go:55 f.sampled = nil`。
4. `promote()` 在 `stored % chunk == 0` 时才动作（`frontier.go:49`），由 `delivery_loop.go:127-129` 在每次 `submitOwnerBlock` 后调用 → **每交付一个 chunk 就重置一次窗口**，生产 `ChunkMB = 4`（`config.go:442`）。

**反例**：源速 1 MiB/s（< `WatchMBps=3`，按配置声明算"慢"，见 `config.go:451-453` 注释「10 秒窗口低于 3MB/s 视为慢」）。4MiB 段需 4s < 10s → 每段结束窗口被清零，`dur` 永远到不了 10s → `evaluate` 里 `c.MaybeStart()`（`frontier.go:194`）永不调用。

**有效触发下限 = chunk / WatchWindow = 4MiB / 10s = 0.4 MiB/s**，与配置声明的 3 MiB/s 相差约 7.5 倍。死区 = `[0.4, 3) MiB/s`。

**测试恰好绕开**：`frontier_socket_test.go:29`、`frontier_transition_test.go:26`、`p3_wiring_test.go:91` 全部把 `WatchWindow` 压到 `time.Second`，死区下界变成 `2MiB/1s = 2MiB/s`（测试 `ChunkSize=2MiB`），`p3SlowOwner` 的 0.21MiB/s 落在触发区外侧 → 测试绿。

### D2【中】`blocked` 时间与死区叠加，进一步推迟判慢

- `addWrite` 把每次落盘/写客户端耗时计入 `w.blocked`（`watch.go:85-89`）；`roll` 用 `d = el - blocked` 且 `d<0` 截断为 0（`watch.go:99-102`）；`windowStats` 用 `time.Since(winStart) - blocked`（`watch.go:126`）。
- 记账点：`f.submit` 在 `prev == f.owner` 时记（`frontier.go:175-177`），`parConsumeHandover` 每块记（`parallel.go:82`、`:109`）。
- **反例**：慢盘场景下 `blocked ≈ el` → 样本 `d ≈ 0` → `dur` 累积极慢 → 判慢进一步延后。这本是"下游慢 ≠ 源慢"的正确设计，但与 D1 的死区**同向叠加**：慢盘 + 中速源 = 完全不触发。
- 附带：`f.submit:171 prev := f.owner` 读于 `submitOwnerBlock` **之前**，`:175` 再读 `f.owner`——若该块恰好跨晋升边界，`prev != f.owner` → 这一块的写耗时**漏记** `addWrite`，窗口样本少一条。

### D3【中】无缓冲 `f.blocks` + 单 goroutine 交付的串行化（含 30s 阻塞窗口）

- `front = &parallelFrontier{blocks: make(chan frontierBlock), ...}`（`parallel.go:697`）——**无缓冲**。
- `WriteAt` 发块后必须等 `ack`（`frontier.go:101-115`），唯一消费者是 `deliver`（`frontier.go:299-303`），它同时承担：临时段回读（`:277-285`）、`.part` 写、客户端写、`evaluate()`。
- `evaluate()` → `TryComplete()` → `drain(oldGen)` 最长可阻塞 `drainTimeoutDefault = 30s`（`handover_controller.go:493-504`）。期间 `deliver` 不消费 `f.blocks`，`front.first()` 的 `WriteAt` 阻塞在 `f.blocks <- block`。
- **缓解（但不是无害）**：`drain` 闭包先 `cancel()`（`parallel.go:688`）使 `front.ctx` 完成，`WriteAt` 的 `case <-f.ctx.Done()`（`frontier.go:105`、`:112`）随即解除阻塞 → 不会真挂 30s，但第 0 段读取会以错误终止。
- **与关闭路径对比**：关闭时是 `resp0.Body.Read` → `submitOwnerBlock` 直写（`parallel.go:951-964`），同样串行 → **无回归**。开启后新增的是一层 64KiB 无缓冲握手 + ack 往返，块粒度 `deliveryBlockSize = 64<<10`（`delivery_loop.go:15`）。
- 另：`deliver()` 每轮（50ms ticker，`frontier.go:236`）调 `f.snapshot()` **两次**（`:266` 与 `evaluate` 内 `:187`），每次取 `f.mu`；`snapshot` 在 `s.target != f.sampled` 时还会调 `SetTarget`/`SetWinBucket` → `g.streamBucket` → `scheduler.ConcurrencyBucket(sched.InFlight(...))`（`stream.go:851`）。该分支每晋升一次才走一次，开销可接受。

### D4【中】`hoMaxOverlap` 与探测就绪时间的竞速，且放弃后不重试

- `hoMaxOverlap = hoProbeBufferBytes - hoLeadBytes = 3.5MiB`（`handover.go:40`）；`hoTTFB = 3s`、`hoDeadline = 8s`（`handover.go:36-37`）。
- `TryComplete:374-377`：`c.events.State()==0 && sent-ProbeOffset > hoMaxOverlap` → `Abandon("overlap_cap")`，其中 `sent` = `loop.frontiers()`（`parallel.go:653`）= 交付前沿。
- **反例**：探测发起后旧 Owner 继续以 2 MiB/s 供数 → 3.5MiB 预算 ~1.75s 耗尽；若探测在 `hoTTFB=3s` 内未就绪即被放弃。而 `hoTried` 已为 true（`handover_controller.go:342`）→ **该请求永久失去接管**（与 B1 同一根因）。
- 测试测不出：`frontier_transition_test.go:67-75` 的 backup 在收到探测请求后立刻 `close(probe)` 并在 2s 内供满 `chunk+prefix`，探测就绪远快于 overlap 耗尽；`WatchWindow=1s` 也压缩了发起时点。

### D5【低 / 需注意的隐式约定】`f.sampled` 的读写不同步

- `snapshot()` 在 `f.mu` **之外**读写 `f.sampled`（`frontier.go:149-150`、`:157`）。
- `promote()` 在 `f.mu` **之内**写 `f.sampled = nil`（`frontier.go:52-56`）。
- 我沿调用链追到的结论是：当前两者都由 `front.deliver()` 这一个 goroutine 驱动（`promote` 只经 `submitOwnerBlock` ← `f.submit` ← `deliver:282/300`），而 `parConsumeHandover`（`parallel.go:923`）是在 `front.deliver` 返回（`:895`）之后**同步**执行、且作用于 `parNewGeneration` 新建的 `loop`（`:919`，其 `front` 为 nil，`delivery_loop.go:127` 短路）→ 目前**不构成并发**。
- 但这是靠调用顺序推出来的**隐式约定，没有任何测试或断言保护**：一旦把 `parConsumeHandover` 改成 `go`，或让 `front.first()` 直接触碰 `f.sampled`，立刻变成 data race（`go test -race` 才会暴露）。建议 `snapshot()` 内一并持 `f.mu` 读写 `f.sampled`，成本可忽略。

### D6【已排除，记录以免重复报】

- `d.stored` 在 `deliver` 中无锁读（`frontier.go:245/267/277-279/282`）vs `submitOwnerBlock` 持 `d.mu` 写（`delivery_loop.go:102/126`）：`front != nil` 路径下两者同 goroutine，且 `deliverInOrder` 只在 `front == nil` 的 else 分支（`parallel.go:993`）或 `parRebuildFromFrontier`（`parallel.go:303`，独立 loop）被调用 → **无并发**。
- `d.events` 容量 `segments+1`（`delivery_loop.go:53`）：`front.deliver` 提前返回后，worker 仍会 `loop.notify`，容量刚好覆盖 `segments` 条完成事件 + `front.first` 的 1 条错误事件（`frontier.go:227`）→ **不会因无消费者死锁**，但余量为 0，若 worker 同时产生完成+失败两条事件会溢出阻塞。

---

## E. 汇总

| # | 类别 | 严重度 | 核心结论 |
|---|---|---|---|
| A1 | 判别力 | 高 | `TestT17CompletePrefetch` 在 `slowMeasured` 恒 false 下运行，删 T06 护栏仍绿；谓词单测从未触发 |
| A2 | 判别力 | 高 | `TestT17Socket` 依赖 `WatchWindow=1s` 才能满足 6s 断言，掩盖 D1 死区 |
| B1 | 重试源 | 高 | `hoTried` 在 `StartProbe` 前置位且永不复位 → 预算耗尽/资格瞬时缺失 = 永久失去接管 |
| B2 | 重试源 | 高 | `Activate` 失败后 `state` 回 `Normal` 但 `ho` 未清 → `TryComplete` 永久短路 |
| D1 | 速度窗口 | 高 | 生产死区 `[0.4, 3) MiB/s`：每 chunk 重置窗口使 `dur` 永远到不了 10s |
| B3 | 重试源 | 中 | 只有正文失败走 T11 重建；`.part`/客户端写失败直接 abort，重建后闩仍锁死 |
| B4 | 重试源 | 中 | `drain` 失败不回滚准入/state，与 `Activate` 失败不对称，注释只覆盖后者 |
| C2 | 开关关闭 | 中 | 默认 `false`（`main.go:447`），开/关两侧无端到端同时覆盖 |
| D2 | 性能 | 中 | `blocked` 扣除与死区同向叠加；跨晋升边界块漏记 `addWrite` |
| D3 | 性能 | 中 | 无缓冲 `f.blocks` + `drain` 最长 30s 阻塞 `deliver`，靠 `cancel()` 解除（以第 0 段错误为代价） |
| D4 | 速度窗口 | 中 | `hoMaxOverlap=3.5MiB` 竞速失败即 `Abandon`，叠加 B1 永不重试 |
| C1 | 开关关闭 | 低/通过 | 关闭路径结构隔离正确，无 nil 调用、新代码不渗入 |
| C3 | 开关关闭 | 低 | `TryComplete:422` 检查的 `watchCtx` 与 `drain` 取消的 ctx 不是同一个，注释未点明 |
| D5 | 并发 | 低 | `f.sampled` 跨锁读写目前靠调用顺序保证，无断言保护 |
| D6 | 并发 | 已排除 | `d.stored` 与 `d.events` 两条疑似问题经调用链核实不成立 |

**未覆盖 / 未验证**（受只读 + 禁测试/构建约束）：
- 所有结论均为静态推演，未跑 `go test`/`go vet`/`-race` 验证，未实测 D1 死区与 A2 反例。
- `HANDOFF.md` 自述的 `red.log`/`green-final.log`/`race-final.log` 退出码、57 项通过、0 跳过、偏移 2097152/131072/2228224 等**未独立验证**。
- `T17.diff` 内容未读取（仅 `source.sha256` 六文件哈希已核对全部 `OK`）。
- 未审查六文件之外的 `handover.go`/`watch.go`/`stream.go` 全文，仅按调用点抽查。
