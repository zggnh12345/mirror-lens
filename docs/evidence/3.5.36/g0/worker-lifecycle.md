# 3.5.36 G0 任务 C（二）：worker 生命周期与「2 秒 wait 不能作为 Release 许可」证明

- 基线：`89b077a31f0a483de9c39e6dd25c10cf2ebc8786`（BRIEF.md:4）；只读，未改 repo、未提交。
- 契约依据：taskbook §8.3（409-429 行）、§10 第 8 项（490 行）、§5.5（282-296 行）、§6.1（302-315 行）。
- 结论先行：**命题成立——现有 2 秒 `waitReaderDone` 不能作为 `RecoverySession.Release` 的许可**；见 §3 的 6 条独立证据。

---

## 1. 基线中实际存在的 goroutine 清单

| goroutine | 创建点（file:line） | 生命周期/退出条件 | 与 RecoverySession 的关系 |
|---|---|---|---|
| `streamBody` 上游 reader（每代一个） | `internal/gateway/stream.go:1264-1289` | 读 `resp.Body` 直到 err，或 `stop` 关闭时从发送 select 返回；`defer close(done)` / `defer close(ch)`（`:1265-1266`） | 不直接持有 `rec`/`sess`；但退出前未与 `Release` 建立屏障（见 §3） |
| `leaseBody.watch` 看门狗 | `internal/gateway/stream.go:618` `go lb.watch(90 * time.Second)`；实现 `internal/gateway/lease.go:40-68` | `<-b.done` 退出（`:52-53`）；或 90s 无进展后 `l.Reclaim("stall")` + `b.Close()`（`:55-65`） | 不触碰 session；只操作 Lease/底层 Body |
| `CheckpointAsync` 后台 checkpoint | `internal/cache/recovery.go:935-973` | `done` 在 `asyncMu` 下注册（`:923-934`），后台独立 FD 做 Sync/Close/stat/writeMeta；`defer` 写 `asyncErr` 后 `close(done)`（`:937-946`） | `Release` 必须 `waitAsyncCheckpoint()` 后才拆锁 FD/gate（`:471`） |
| `progressLoop` 后台进度写入 | `internal/cache/recovery.go:1038` `go sess.progressLoop(done)`；循环 `:1043-1069` | `progressPending==nil` 时 `close(done)` 并退出（`:1048-1053`）；写错时也 `close(done)` 退出（`:1056-1066`） | `Release` 必须 `waitProgress()`（`:470`） |
| 发布期两个目录 Sync | `internal/cache/recovery.go:1301-1302` | `errCh := make(chan error, 2)`，`<-errCh` 两次汇合（`:1300-1303`） | 位于 `publishRecoveryBlobResult` 路径；发布完成后 `rec.sess.Drop()` 在 `stream.go:1511` |

**A1 目标 probe reader / 目标 active reader / 重试派生 reader：基线中不存在**，`NOT_VERIFIED`。全仓 `go func` 在 `stream.go` 仅 `:1264` 一处（另一个 `go lb.watch` 在 `:618`），`blob_recovery.go` 无 `go func`（`grep -n 'go func'` 输出仅上述两行）。

---

## 2. `streamBody` 的 reader goroutine / `currentReaderDone` / 通道 buffer

### 2.1 reader 本体与逐代变量

```go
// internal/gateway/stream.go:1243-1290
1243| // 读上游放到独立 goroutine：主循环用 ticker 推进测速窗口，
1245| type upChunk struct {
1246|     b   []byte
1247|     err error
1248| }
1249| var (
1250|     up   chan upChunk
1251|     stop chan struct{}
1252| )
1253| restartReader = func() {
1254|     if stop != nil {
1255|         close(stop)                         // 关闭上一代 stop
1256|     }
1257|     // 必须按值捕获：stop 会被下一次换源覆盖，闭包读变量会监听错通道。
1258|     st := make(chan struct{})
1259|     stop = st
1260|     ch := make(chan upChunk, 4)             // 通道 buffer = 4
1261|     up = ch
1262|     done := make(chan struct{})
1263|     currentReaderDone = done                // 只覆盖为“当前”一代
1264|     go func(stop <-chan struct{}) {
1265|         defer close(done)
1266|         defer close(ch)
1267|         b := make([]byte, 64<<10)
1268|         for {
1269|             n, err := resp.Body.Read(b)     // resp 是外层共享变量！
1270|             if n > 0 {
1273|                 c := g.getBuf()[:n]
1274|                 copy(c, b[:n])
1275|                 select {
1276|                 case ch <- upChunk{b: c}:
1277|                 case <-stop:
1278|                     return
1279|                 }
1280|             }
1281|             if err != nil {
1282|                 select {
1283|                 case ch <- upChunk{err: err}:
1284|                 case <-stop:
1285|                 }
1286|                 return
1287|             }
1288|         }
1289|     }(st)
1290| }
1291| restartReader()
```

- `ch` 与 `done` 是 `restartReader` 每次调用内的局部变量（`:1260`/`:1262` 用 `:=`），因此每代 goroutine 各自固定捕获自己的 `ch`/`done`；`stop` 通过形参 `st` 按值捕获（`:1258-1259`/`:1264`）。**唯一未固定捕获的是 `resp`**（`:1269`）。
- `up` 与 `currentReaderDone` 是外层变量，被每次 `restartReader` 覆盖（`:1261`/`:1263`），只由主事件循环读取，语义上是「当前代」。
- 主循环消费：`case ck, ok := <-up:`（`:1303`），`!ok` 时 `up=nil` 并结束（`:1304-1307`）；`g.putBuf(ck.b)` 只在主循环成功消费后调用（`:1314`）。
- 退出时关闭 stop：`defer func(){ if stop != nil { close(stop) } }()`（`:1292-1296`）。

### 2.2 defer 执行顺序（决定 Release 与 Body.Close 的先后）

`streamBody` 内相关 defer 的**注册顺序**：`:804` unregBody → `:805` `resp.Body.Close()` → `:814` outcome/reportSource → `:972` `waitReaderDone` + `finalRec.release()` → `:984` task.finish → `:1003` 诊断 → `:1014` 跨源清理 → `:1292` `close(stop)` → `:1299` `tick.Stop()`。

按 LIFO **实际执行顺序**：`tick.Stop()` → `close(stop)` → 跨源清理 → 诊断 → task.finish → **`waitReaderDone` + `finalRec.release()`** → reportSource → **`resp.Body.Close()`** → unregBody。

```go
// internal/gateway/stream.go:965-977
 966| recoveryOwned := rec != nil
 967| if rec != nil {
 968|     // 固定捕获恢复对象：后续 failAndDrop 会把 rec 置 nil，但退出清理仍要
 969|     // 释放原会话的 shard gate 与锁 FD，否则同 shard 再请求会被占住。
 970|     // currentReaderDone 仍在退出时读当前变量，不能把最初的 nil 一并捕获。
 971|     finalRec := rec
 972|     defer func() {
 973|         // reader done 屏障：等读取 goroutine 真正退出后再最后 checkpoint。
 974|         waitReaderDone(currentReaderDone, 2*time.Second)
 975|         finalRec.release()
 976|     }()
 977| }
```

关键事实：**屏障在 `resp.Body.Close()` 之前执行**（`:974` 早于 `:805` 的 LIFO 顺序）。

---

## 3. 证明：现有 2 秒 wait 不能作为 Release 许可

`waitReaderDone` 的实际实现：

```go
// internal/gateway/blob_recovery.go:720-731
720| // waitReaderDone 在 reader done 屏障处有界等待读取 goroutine 退出。
721| func waitReaderDone(done <-chan struct{}, timeout time.Duration) bool {
722|     if done == nil {
723|         return true                  // nil 直接“成功”
724|     }
725|     select {
726|     case <-done:
727|         return true
728|     case <-time.After(timeout):
729|         return false                 // 超时只是“没等到”，不是“已退出”
730|     }
731| }
```

六条独立证据，逐条给出 file:line 与代码：

1. **返回值被丢弃，超时不阻断 Release**：`stream.go:974-975` 调用后未接收 `bool`，无论 `true/false` 都执行 `finalRec.release()`。`time.After` 分支返回 `false`（`blob_recovery.go:728-729`），代码无法区分「已退出」与「仍在运行」。

2. **等待发生在 Body.Close 之前，阻塞的 Read 不会被这段等待解除**：reader 的 `resp.Body.Read(b)` 在 `stream.go:1269`，不在任何 `select` 中；`stop` 只在发送 select 里被检查（`:1275-1279`/`:1282-1285`）。`close(stop)` 虽在 `:1292` 先执行，但无法打断已进入 `Read` 的 goroutine。能打断它的 `resp.Body.Close()` 在 defer 顺序中排在屏障之后（`:805`）。

3. **底层 Body 没有 Read 截止时间**：建连参数只设 `ResponseHeaderTimeout: 8 * time.Second` 与 `IdleConnTimeout`（`internal/gateway/pin.go:239-252`；`internal/safehttp/safehttp.go:45-46`），生产代码未见对响应 Body 设 `SetReadDeadline`（全仓 grep 仅命中测试 `internal/safehttp/source_test.go:170` 对 peer 连接设置）。因此 `Read` 可以无限期阻塞，2 秒超时必然可能命中。

4. **只追踪“当前”一代，旧代 goroutine 完全不在屏障内**：`currentReaderDone = done` 在每次 `restartReader` 覆盖（`stream.go:1263`）；换源时旧代只 `close(stop)`（`:1255`），从不等待旧代 `done`。退出时 `waitReaderDone(currentReaderDone, ...)`（`:974`）只看到最后一代。taskbook §8.3:411 明确要求「不能只增加一个 probeDone 就结束」，必须按 generation 管理。

5. **部分路径上 `currentReaderDone` 仍为 nil，`waitReaderDone` 直接返回 true**：`rec` 在 `stream.go:957` 建立，defer 在 `:972` 注册，但首次 `restartReader()` 在 `:1291` 才调用；其间任一返回（如前缀写失败 `:1031`、`writeChunk` 错误 `:1112`、206 回放失败 `:1213`、need<0 `:1235`、客户端取消 `:1378`）都会让 `:974` 以 `done==nil` 立即返回（`blob_recovery.go:722-724`），屏障完全空转。

6. **Release 拆除的是独占资源，必须在最后一个访问者退出后执行**：`RecoverySession.Release` 在 `internal/cache/recovery.go:461-479` 用 `releaseOnce`，依次 `released=true`（`:465-467`）、`waitProgress()`（`:470`）、`waitAsyncCheckpoint()`（`:471`）、`closeData()`（`:472`）、`LOCK_UN` + 关闭 lockFD（`:473-477`）、`gate.put()`（`:478`）。2 秒超时后仍可能有活着的 reader，此时 gate 与 flock 已归还（对应 taskbook §8.3.6-7:427-428 禁止的行为）。

**结论**：现有 2 秒 wait 只是一个「尽力而为的观测」，不是退出证明；把它当 Release 许可，等于在 `false` 分支下主动违反 §8.3.6/§8.3.7 与 G0 硬门禁（taskbook §10:503「无法确保旧 reader / probe / active reader 在 RecoverySession Release 前全部退出」）。

> 边界说明：当前基线的 reader 不直接 `Append`/`Release`，所以「超时后马上 Release」在**当前代码**中是否造成实际字节损坏，取决于是否仍存在对 session 的访问者；该实际损害 `NOT_VERIFIED`。但「不存在可证明的退出屏障」这一事实由上述 1–6 直接证明。

---

## 4. Body.Close / Context cancel / 通道 buffer 的生命周期细节

- **Body.Close 登记**：`stream.go:800-805`：`unregBody, _ = sc.TrackBody(func(){ resp.Body.Close() })`，`defer func(){ unregBody() }()`，`defer func(){ resp.Body.Close() }()`。Scope 耗尽时由 Scope 主动关闭未完成 Body（`:798-799` 注释）。
- **换源时的 Close**：`stream.go:1176-1181`：`resp.Body.Close()` → `resp = nresp` → `unregBody()` → 重新 `TrackBody`。旧 Body 关闭与新 Body 赋值相邻，但旧 reader goroutine 的 `resp.Body.Read(b)`（`:1269`）是运行时求值。
- **派生 Context**：主流 `doUpstream` 经 `withScopeCancel`（`gateway.go:2048-2062`）：`context.WithCancel(ctx)` + `context.AfterFunc(sc.Context(), cancel)` + `sc.RegisterCleanup`；`openUpstreamAs` 另有 `uctx, cancel := context.WithCancel(ctx)`（`gateway.go:2101`），Scope 耗尽 AfterFunc 在 `:2106`，清理在 `:2107-2109`。
- **Context cancel 对 reader 的作用**：reader goroutine 本身不监听 `ctx.Done()`（`:1264-1289`），只依赖底层 `http.Request` 的 ctx 取消使 `Read` 返回错误。因此「客户端取消」通过请求 ctx 间接生效，而不是通过 generation 级 stop。
- **通道 buffer**：`ch := make(chan upChunk, 4)`（`stream.go:1260`），每块最多 64 KiB（`:1267`），最多缓存 4 块 = 256 KiB；`done`/`stop`/`ch` 均非缓冲或由 reader 关闭（`:1265-1266`）。换源后旧 `ch` 不再被主循环读取（`:1303` 读的是 `up`），旧 goroutine 若选中 `ch <- ...` 会把块留在旧通道里，随后 `g.putBuf` 不会被调用（`:1314` 只对主循环消费的块调用）。
- **leaseBody.watch**：`stream.go:618` 启动，`lease.go:40-68`。`Close` 用 `sync.Once` 保证底层 Body、retire、Lease 释放只做一次（`lease.go:83-99`），`stopWatch` 用 `doneOnce` 关闭 `done`（`:76-81`）。

---

## 5. `coldRecovery` / `RecoverySession.Release` 的 goroutine 与锁生命周期

### 5.1 `coldRecovery` 层（`internal/gateway/blob_recovery.go`）

```go
// 659-678
 660| func (r *coldRecovery) append(b []byte) error {
 661|     n, err := r.sess.Append(b)
 662|     if n > 0 { r.have += int64(n); r.since += int64(n) }
 669|     if n != len(b) { return io.ErrShortWrite }
 674|     if r.have < r.meta.Total && (... ) { return r.saveProgress() }
// 700-718
 700| func (r *coldRecovery) failAndDrop() {
 705|     r.failed = true
 706|     _ = r.sess.Drop()
 710| func (r *coldRecovery) release() {
 714|     if !r.failed && r.have > 0 { _ = r.checkpoint() }
 717|     r.sess.Release()
```

- `saveProgress()`（`:604-626`）按 `r.asyncProgress` 选 `SaveProgressAsync`（`:615`）或 `SaveProgress`（`:617`），并更新 `r.meta`（`:622-624`）。
- `checkpoint()`（`:680-698`）从 `r.q` 重建完整身份 meta（`:685`），调用 `sess.Checkpoint(m)`（`:691`）。
- `failAndDrop()` 只设 `failed` 并 `sess.Drop()`，不释放 gate；gate 仍由 `release()` 的 `sess.Release()` 归还（`:717`）。
- `release()` 在 `stream.go:975` 由 defer 调用，执行时间见 §2.2。

### 5.2 `RecoverySession` 层的锁与后台 goroutine（`internal/cache/recovery.go`）

- 锁字段：`stateMu`、`asyncMu`、`asyncDone/asyncErr`、`progressMu/progressDone/progressErr/progressRunning`、`releaseOnce/released`（`:272-284`）。设计注释明确「前台持 `stateMu` 时可能等待后台」（`:270-271`）。
- `Append`：`stateMu.Lock()`（`:796-797`）→ `ensureActive()`（`:798`，内部 `asyncMu.Lock()` `:420-421`）→ 读 `asyncErr`（`:802-804`）→ `ensureData()`（`:808`）→ 按真实写入 n 更新 hasher/hashed（`:814-819`）。
- `SaveProgressAsync`：`stateMu` 下校验并在**同一临界区**完成快照+入队（`:990-1036`，注释 `:1017-1018` 说明防止 Release 在两者之间排空），`progressMu` 保护 `progressPending`；`go sess.progressLoop(done)` 在 `:1038`；`progressLoop` 逐条 `writeMetaWith`（`:1043-1069`）。
- `CheckpointAsync`：先 `waitProgress()`/`waitAsyncCheckpoint()`/`ensureActive()`（`:868-876`），再持 `stateMu` 做一致性校验（`:888-920`），在 `asyncMu` 下注册 `asyncDone` 并 `go func()`（`:922-974`）。后台 goroutine 用**独立 FD**（`:948`）Sync/Close/stat/writeMeta，不碰流式 `sess.data`（注释 `:947`）。
- `Release`（`:456-480`）：`releaseOnce.Do` → **先**在 `asyncMu` 下 `released=true`（`:465-467`，让注册前复核 `:926-929` 看到）→ **再** `stateMu.Lock()`（`:468-469`）→ `waitProgress()`（`:470`）→ `waitAsyncCheckpoint()`（`:471`）→ `closeData()`（`:472`）→ `LOCK_UN` + `lockFD.Close()`（`:473-477`）→ `gate.put()`（`:478`）。注意 `asyncMu` 在 `:467` 已释放，随后才取 `stateMu`，避免与 `Append`（`stateMu→asyncMu`）形成同时持锁的逆序。
- 发布路径的额外 goroutine：`errCh := make(chan error, 2)` + 两个 `go func(){ errCh <- h.doDirSync(...) }()`（`:1300-1302`），两次接收汇合（`:1303`）；`stream.go:1511` 在发布成功后 `rec.sess.Drop()`。

---

## 6. 每个 generation 必须固定捕获的变量 & 共享 `resp` 风险

### 6.1 必须按 generation 按值捕获（对照 taskbook §8.3:418/422）

| 变量 | 基线现状 | 需要固定捕获的理由 |
|---|---|---|
| `Body` | **未捕获**：`stream.go:1269` 直接读 `resp.Body.Read(b)` | 旧源/probe/active 每代必须读自己的 Body；否则旧代可能读到新代 Body（§6.2） |
| `stop` | 已按值捕获：`st := make(chan struct{})` → 形参 `stop`（`:1258-1259`/`:1264`） | 代码注释已说明会被覆盖（`:1257`） |
| `ch` / `done` | 已是 `restartReader` 每次调用的局部 `:=`（`:1260`/`:1262`），实际固定 | 供主循环 `up`/`currentReaderDone` 指向当前代；旧代不得关闭新代通道 |
| `ctx` / `cancel` | 无 generation 级 child ctx；只有派发 `ctx`（`gateway.go:2048-2062`/`:2101`） | A1 要求 `cancel(childCtx) → Close → wait → ReleaseProbe`（§8.2:405）；需每代独立 |
| Done 信号 | 仅有 `currentReaderDone`（`stream.go:919`/`:1263`），每代一个但只留最后一个 | 需保留所有仍活跃 generation 的 Done，全部退出才可 Release（§8.3.5:426） |
| 通道所有权 / 唯一关闭者 | `ch`/`done` 由 reader 的 defer 关闭（`:1265-1266`）；`stop` 由 `restartReader` 或退出 defer 关闭（`:1255`/`:1294`） | 多代并存时必须明确唯一关闭者，避免 double-close/向已关通道发送 |
| probe 相关（A1） | 无 | 需固定 probeOffset、targetBufferStart/End、candidate/ProbeTok、`probeSettlingBody` 指针、ring 引用（§5.1-5.5） |

### 6.2 共享 `resp` 变量风险（可复现的代码事实）

```go
// internal/gateway/stream.go:1176-1177（换源）
1176| resp.Body.Close()
1177| resp = nresp
// internal/gateway/stream.go:1269（reader goroutine，resp 是自由变量）
1269| n, err := resp.Body.Read(b)
```

- `resp` 是 `streamBody` 的参数/外层变量（`:797`），在 `onSlow` 换源时被重新赋值（`:1177`）；reader goroutine 每轮循环都重新求值 `resp.Body`（`:1269`），没有按值捕获。
- 换源时旧代 `stop` 被关闭（`:1255`），新代 goroutine 启动（`:1264`），但旧代 goroutine 只有在**发送 select**（`:1275-1279`/`:1282-1285`）才检查 `stop`；若它恰好在成功 `Read` 之后、下一次 `:1269` 之前经历 `resp = nresp`，它会把**新 Body** 当成自己的 Body 继续读取。
- 后果：新 Body 可能被两个 goroutine 并发 `Read`；旧代读到的字节进入旧 `ch`（主循环不再消费，`:1303` 读的是新 `up`），相当于从新流中"偷走"字节，客户端可能少字节。这与 taskbook §8.3.1:422「不得在 goroutine 内读取会被后续改写的共享 `resp` 变量」直接冲突。
- 另一个共享点：`defer func(){ resp.Body.Close() }()`（`:805`）在退出时关闭的是**当前** `resp`；若旧 Body 已经在 `:1176` 关闭，则不会重复关闭它。旧代 goroutine 若仍在旧 Body 的 Read 中，只有 `:1176` 的 Close 能打断它——这发生在换源时，而不是退出屏障处（与 §3.2 呼应）。

### 6.3 证据边界（`NOT_VERIFIED`）

- A1 的 probe worker / active worker 是否会产生第二个并发 Read owner、Probe→Active 状态转换是否安全：基线无实现，标 `NOT_VERIFIED`。
- 上述「旧代偷读新 Body」是否已在生产日志/测试中可复现：本次只读分析未运行 G5 socket 实验，标 `NOT_VERIFIED`；但代码层面的变量捕获缺陷由 `:1177` 与 `:1269` 直接证明。
- `currentReaderDone` 为 nil 时提前返回的具体路径是否真的能建立 `rec` 后立刻返回（而非编译期不可达）：由 `:957`→`:972`→`:1031`（及 `:1112`/`:1213`/`:1235`/`:1318`/`:1333`/`:1349`/`:1365`/`:1378`）的顺序证明可达；是否在生产中触发依赖运行时分支，标 `NOT_VERIFIED`。
