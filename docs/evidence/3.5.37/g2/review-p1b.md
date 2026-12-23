# P1-b 只读审查报告（对冻结契约 §5.1 / §3.2）

审查对象: P1-b 提交 `980890ca42c1fd5abbaa9e43a3d106f5c4e6a3c6`（fix(3.5.37): P1-b 抽前沿控制器 至 handover_controller.go），父提交 `3f47d56`（P1-a）。基线锚点: 冻结任务书 `docs/3.5.37-unattended-delivery-taskbook.md` §5.1（第 252-257 行）、§3.2（第 134-145 行）、§3.3-3.4 Drain/准入；G0-A §4 的 26 项闭包状态清单（`docs/evidence/3.5.37/g0/A-single-stream-handover.md:206-239`）。

审查方法: 对着冻结契约逐条核，不信实施自述。工具: `read_file`/`search_files`/`terminal` 类实测（`git diff/show`、`grep`、`go test`）。全程只读，未改仓库；HEAD 在审查期间为 `980890c`，`git status --short` 空（P1-b 提交已落盘，工作树干净）。等待开始时 HEAD=`3f47d56` 且仅未提交的 `stream.go`/`handover_controller.go`/`handover_controller_test.go` 在工作树；等到提交出现后才审。

## 结论: CHANGES_REQUIRED

核心逻辑迁移（门闩、资格谓词、三线接口、速度门槛、diff 范围、gateway 全包测试）基本守约，但**线性化点（审查项③）不合 §3.2**：控制器在 `DRAIN` 状态之后**未等待旧代 reader 退出**即进 `COMMIT`（屏障推迟到退出 defer），且六态只是字符串标签（`FREEZE`/`DRAIN`/`COMMIT` 之间无任何等待/确认动作）。按冻结契约 §3.2 第 142 行「HANDOVER_COMMIT（线性化点）：旧代写入停止、前沿固定、恢复会话与双前沿一致性确认的时刻」与 §3.3 第 149-151 行「屏障后才清理/提交」、§3.4 第 155 行「准入关闭且活动归零前不得清理旧代、不得启动新代写入」，`TryComplete` 的顺序（activate → invalidateCurrentGen 同步 cancel/Close → 立即 COMMIT → 注册新代）**未满足**。

另有 2 项 P1 结构问题（控制器直接持有 `*handoverProbe` 并写其字段/调用其方法，三线接口被绕过；`currentBody/currentStop` 仍留在闭包内），与「真实解耦」要求（审查项②）不符。

---

## ① 26 项写项是否全部有控制器字段承载 —— PASS（附注 1 项观察）

G0-A §4 列 26 项，其中写项 13 项（表第 239 行）。逐项核 `handover_controller.go` 的 `handoverController` 结构体（第 140-161 行）与 `stream.go` 接线：

| # | 变量(G0-A) | 控制器字段/承载 | 证据 |
|---|---|---|---|
| 1 | `g` | `gw *Gateway` | `handover_controller.go:141` |
| 2 | `r` (`r.Context()`/`r.Method`/`r.Header.Get("Range")`) | `ctx`/`method`/`rangeHeader`（标量快照，不存 `*http.Request`） | `:142-144`, `:169` |
| 3 | `plan` | `plan *adapter.Plan`；`Upstream`/`Source` 写由 `SetPlanSource` | `:145`, `:191-195` |
| 4 | `tgt` | `tgt *fetchTarget`；`SetTarget`/`Target()` | `:146`, `:178-190` |
| 5 | `sent` | `obs.Sent()` 只读观测（主循环仍是 `sent` 本地计数，所有权仍在供数循环） | `:69`, `stream.go:1090` |
| 6 | `total` | `total int64` | `:147` |
| 7 | `sw` | `sw *streamWatch`；`afterSwitch` 经 `c.sw.afterSwitch()` | `:148`, `:275` |
| 8 | `ho` | `ho *handoverProbe` + `events handoverEvents` | `:149`, `:159` |
| 9 | `hoTried` | `hoTried bool` | `:150` |
| 10 | `blobHandoverEligible`（闭包） | 方法 `blobHandoverEligible()`，谓词逐字保留 | `:202-208` |
| 11 | `exhausted`（闭包） | `obs.Exhausted()` | `:70`, `:212` |
| 12 | `rec` / `rec.meta` | 只读视图 `handoverRecoveryView`（`Present/Healthy/Have`）+ 标量命令 `UpdateRecoveryMeta(handoverRecoveryMeta)`；控制器不存 `*coldRecovery` | `:61-65`, `:77-83`, `:88-89`, `:241-246`, `:277-282` |
| 13 | `crossSource` | `obs.CrossSource()` | `:71`, `:242` |
| 14 | `pendingHO` | `pendingHO []byte`；`NextPendingHO(max)` | `:151`, `:360-371` |
| 15 | `up` | `up chan upChunk`；`Up()` 返回 `<-chan upChunk`，`CloseUp()` | `:152`, `:374-376` |
| 16 | `currentGen` | `currentGen *readerGen`；`invalidateCurrentGen()` | `:153`, `:302-314` |
| 17 | `gens` | `gens []*readerGen`；`Append`/注册 | `:154`, `:288-292`, `:347-357` |
| 18 | `genSeq` | `genSeq uint64` | `:155`, `:287`, `:352` |
| 19 | `win` | `win *sampleWindow`；`restart`/`bucket` | `:156`, `:273-274` |
| 20 | `blobIntegrity` | `obs.Eligibility().BlobIntegrity` | `:51`, `:204` |
| 21 | `recoveryOwned` | `obs.Eligibility().RecoveryOwned` | `:52`, `:204` |
| 22 | `have` | `obs.Eligibility().Have` | `:54`, `:205` |
| 23 | `cacheable` | `obs.Eligibility().Cacheable` | `:55`, `:206` |
| 24 | `resp`（`recoveryCacheControlForbidden(resp.Header)`） | `obs.Eligibility().RecoveryCacheControlForbidden`（bool 快照） | `:56`, `:206` |
| 25 | `pm`（`pm == nil`） | `obs.Eligibility().PartialMetaPresent` | `:57`, `:206` |
| 26 | `closeGenStop`（闭包） | 方法 `closeGenStop`/`CloseGenStop` | `:298-321` |

缺项: **无**。13 项写项（`hoTried`/`ho`/`pendingHO`/`up`/`tgt`/`currentGen`/`gens`/`genSeq`/`win`/`rec.meta` 及 `plan.Upstream/Source`/`sw` 内部状态/`win.bucket`）全部有控制器字段或受控命令承载。G0-A §4 结论（第 239 行）要求的「覆盖全部写项」满足。

附注（观察，非缺项）:
- `sent`（#5）的写所有权留在主循环（`stream.go:1090` 闭包返回本地 `sent`），控制器仅 `obs.Sent()` 只读。冻结契约 §5.1 第 255 行要求「必须覆盖 26 项隐式状态全部写项（…）」，`sent` 在基线中由主循环写、由闭包读，P1-b 以观测线承载读、写仍归供数循环 —— 与「控制器持有全部写状态」字面要求有差距，但与 §3.6「对外可见状态只由交付循环在临界区推进」的域划分一致（供数循环即交付循环）。不列为阻断项，建议在 G3 时由主控裁定是否接受此读承载形态。
- `currentBody`/`currentStop`（非 G0-A 26 项，为 `restartReader` 在 `rec==nil && !zeroStallHandover` 时的非代次回退句柄）仍留在 `streamBody` 闭包内（`stream.go:935-936`, `:1306-1312`）。见 ② 的 P1-3。

## ② 三类线接口是否真实解耦 —— CHANGES_REQUIRED（P1-1, P1-2, P1-3）

### ② 做得对的

- 三类接口确实存在且互不相同: `handoverObservation`（`handover_controller.go:68-75`，`Sent/Exhausted/CrossSource/Eligibility/Recovery/Bucket`，全只读标量）、`handoverCommands`（`:86-89`，仅 `StartProbe` 与 `UpdateRecoveryMeta` 两条命令）、`handoverEvents`（`:92-97`，`State/Ready/Chunks/Done`，其中 `Chunks()` 返回 `<-chan upChunk` 只读方向）。结构体字段 `obs/cmds/events`（`:157-159`）。测试 `TestHandoverControllerWireInterfacesAndOwnership`（`handover_controller_test.go:18-52`）以反射断言三接口两两不同、20 个迁移字段齐全、禁止字段类型（`http.ResponseWriter`/`cache.RecoverySession`）未出现、禁止 send-only channel —— 实跑 PASS。
- `grep -n "ResponseWriter\|RecoverySession\|coldRecovery\|os\.File" handover_controller.go` 仅命中注释第 13 行（声明）与局部变量 `rec`（`handoverRecoveryView` 值，`:242,246`），**无** `*coldRecovery`、无 `http.ResponseWriter` 字段、无临时文件句柄字段。
- `rec.meta` 的写经标量命令 `UpdateRecoveryMeta(handoverRecoveryMeta{...})`（`:277-282`）→ `stream.go` 的 `streamHandoverCommands.updateRecoveryMeta` 闭包写 `rec.meta.*`；控制器不接触 Session。资格谓词 `blobHandoverEligible` 逐字保留（`:202-208` 对照基线 `stream.go:1116-1121`，含 `blobIntegrity && recoveryOwned ... && !g.lowDisk() && r.Method==GET && Range==""`，`have==0`、`total>0`、`cacheable`、`!RecoveryCacheControlForbidden`、`pm==nil` 全保留）。

### ② P1-1: 控制器直接持有并写 `*handoverProbe`，事件线被绕过（结构解耦不真实）

`handoverController.ho *handoverProbe`（`:149`）使控制器绕过 `handoverEvents` 接口直接读写 probe 内部:

- 读: `c.ho.probeOffset`（`:234`）、`c.ho.ring`（`:249`）、`c.ho.cand`（`:269`）、`c.ho.target`（`:268`）、`c.ho.ch`（`:284`, `:290`）、`c.ho.done`（`:290`）、`c.ho.body.Load()`（`:289`）、`c.ho.cancel`（`:289`）、`c.ho.buffer.end()`（`:294`）。
- 写/调用: `c.ho.abandon("overlap_cap")`（`:235`）、`c.ho.readyFor(c.ho.ring, ...)`（`:249`）、`pending, err := c.ho.activate(handoverOffset)`（`:253`，这是 LINEARIZATION 之前的关键副作用）、`c.ho.stopAndWait()`（`:255`, `:384`, `:392`）、`c.ho.ring.append(...)`（`:383`）、`c.ho.releaseLeaseOnce()`（`:399`）。

`handoverEvents` 接口（`:92-97`）只暴露 `State/Ready/Chunks/Done` 四个只读方法且在 `MaybeStart` 成功后才赋值（`:223`），但 `TryComplete` 全程不经该接口取状态（`:234` 直接用 `c.ho.probeOffset`，`:249` 直接调 `c.ho.readyFor`，`:253` 直接调 `c.ho.activate`）。即「异步事件线」是装饰：真实耦合是控制器 ↔ `*handoverProbe` 具体类型。冻结契约 §5.1 第 255 行:「线接口三类（观测输入／控制命令／异步事件，缺一不算解耦）；控制器不得持有 … 临时句柄或 Worker 可写引用」。`handoverProbe` 是探测 Worker 的可写句柄（其 `ch` 为双向 channel `:106` 适配后仍在控制器内以 `chan upChunk` 字段 `up` 持有、且 `c.ho.ch` 在 `:284` 直接赋给 `c.up`），控制器持有该可写引用并驱动 `activate/abandon/stopAndWait`，不满足「不得持有 Worker 可写引用」的字面要求。

整改方向（不改行为）: 把 probe 的写操作收敛为 `handoverCommands` 的命令（如 `Activate(offset) (pending []byte, err error)`、`Abandon(reason)`、`StopAndWait()`、`ReleaseLease()`、`AppendRing(off,b) error`）或扩 `handoverEvents` 为含状态快照的方法集（`ProbeOffset()/Ring()/BufferEnd()/Body()/Cancel()/Done()/Chunks()`），控制器不再出现 `*handoverProbe` 字段类型；`probeEventView` 适配器留在 `stream.go` 接线侧。

严重度 P1: 三线接口的「缺一不算解耦」在形式上齐备，但事件线无实际承载作用；G3 复核按字面 grep 即可判 FAIL。

### ② P1-2: `pendingHO`/`up`/新代注册在 COMMIT 之后同步执行，`activate` 副作用先于 FREEZE（次序问题，与 ③ 同根）

见 ③。`c.ho.activate(handoverOffset)`（`:253`）在 `invalidateCurrentGen()`（`:262`）之前执行，即缓冲所有权已转移、probe 已进入 taken 状态，而旧代尚未失效。基线顺序亦是 activate 先于 invalidate（基线 `stream.go:1333` → `:1339-1346`，G0-A §2 第 121 行），P1-b 原样保留。按 §3.2 的 FREEZE→DRAIN→COMMIT 顺序，activate 应在 FREEZE 关准入之后或至少与 FREEZE 同临界区，而非在 FREEZE 之前。此问题归入 ③ 的统一整改，不单列计数。

### ② P1-3: `currentBody`/`currentStop` 仍在 `streamBody` 闭包，未迁入控制器

`stream.go:935-936` 仍声明 `var currentBody io.ReadCloser` / `var currentStop chan struct{}`，`restartReader` 的 else 分支（`rec==nil && !zeroStallHandover` 普通路径）仍在闭包内关闭它们（`:1306-1312`）。该回退路径下 `PrepareReader(register=false, ...)`（`handover_controller.go:348-357`）不登记新代、只 `invalidateCurrentGen()` + 设 `c.up`，旧 `currentBody/currentStop` 的关闭责任留在主循环。严格按 §5.1「与供数无关控制器」+「覆盖 26 项全部写项」的精神，这两个句柄应归控制器（`PrepareReader` 的 `register=false` 分支应接管 `body/stop` 的关闭）。属 P1 结构遗漏（非 G0-A 26 项，但与②「临时句柄」条款相关）。

附注: `PrepareReader` 的签名含 `body io.ReadCloser`/`stop,done chan struct{}`/`up chan upChunk`（`:348`），控制器在此持有临时句柄参数并存入 `readerGen`（`:353`）。这是代次登记的合理承载（基线 `gens` 本就存这些字段），不在禁止之列；禁止的是「持有 Worker 可写引用」——`up` 为双向 `chan upChunk`（`:152`）由控制器向主循环 `select` 消费（`stream.go:1366` 经 `ctrl.Up()` 返回 `<-chan`），方向上可接受，但与 P1-1 同源，建议一并收敛为只读通道字段。

## ③ 线性化点是否按 §3.2（COMMIT 为点、activate 不算完成）—— CHANGES_REQUIRED（P1-4，阻断本项）

### ③ 形式上对齐、实质上未达

`TryComplete`（`handover_controller.go:229-296`）确有六态标签流转: `hoStatePrepare`（`MaybeStart:219`）→ `activate`（`:253`，注释 `:252` 称属 PREPARE）→ `hoStateFreeze`（`:261`）→ `invalidateCurrentGen()`（`:262`）→ `hoStateDrain`（`:263`）→ `hoStateCommit`（`:267`，注释 `:265-266` 称线性化点）→ 写 `tgt/plan/win/sw/meta`（`:268-282`）→ `pendingHO/up`（`:283-284`）→ 注册新代（`:287-292`）→ `hoStateNewGeneration`（`:293`）。注释与状态命名与 §3.2 第 136-143 行的六态序一致，`activate` 不再被当作完成点（`:252` 明示）。

但按冻结契约的机械判据，**DRAIN 没有等旧代退出**:

- §3.2 第 141 行: `HANDOVER_DRAIN：等 activeWrites==0 且旧代全部退出`。
- §3.2 第 142 行（COMMIT 定义）: `旧代写入停止、前沿固定、恢复会话与双前沿一致性确认的时刻`。
- §3.3 第 149 行: 终态「③等 Drain（`activeWrites==0` 且旧代全退）；④屏障后才关临时区文件 → Recovery checkpoint/Drop → 按代清理」。
- §3.4 第 155 行: `准入关闭且活动归零前不得清理旧代、不得启动新代写入`。

而 `TryComplete` 的实际动作（`:253-267`）:

```
pending, err := c.ho.activate(handoverOffset)   // :253 —— PREPARE 副作用，先于 FREEZE
c.state = hoStateFreeze                          // :261
c.invalidateCurrentGen()                         // :262 —— 同步 cancel/Close（:302-314）
c.state = hoStateDrain                           // :263 —— 仅仅改标签
c.state = hoStateCommit                          // :267 —— 紧接着进 COMMIT，无任何等待
```

`invalidateCurrentGen`（`:302-314`）同步执行 `closeGenStop`/`cancel()`/`body.Close()` 后置 `currentGen=nil`，**不等待旧代 reader goroutine 退出**（即不读 `<-currentGen.done`）；`DRAIN` 标签（`:263`）下一行即 `COMMIT`（`:267`），中间无屏障。代码注释自认此点（`:258-260`）:「单流主循环是唯一写入者，在完整 writeChunk 后的安全边界同步关闭旧代（cancel/Close），无并发写入待排空；旧代 reader goroutine 的退出由 streamBody 退出屏障 waitAllReaderGens 等待」——即 drain 被推迟到 `streamBody` 退出 defer 的 `WaitAllReaderGens()`（`stream.go:996`，控制器方法 `handover_controller.go:338-345`），而非在 COMMIT 之前。

判定: 这正是 G0-A §9 F-P1-3（第 582 行）与任务书 §1.1（第 72 行）要求 P1「显式裁定对齐计划定义，禁止两定义并存」的对象。P1-b 选择了基线行为（同步 cancel/Close 即视为旧代失效）并改称/commit 注释对齐 §3.2，但**机械判据不满足**: COMMIT 时刻旧代 reader goroutine 未确认退出（`done` 未被等待）、`activeWrites` 概念不存在（单流路径确实无并发写者，但冻结契约要求的是「旧代全部退出」的屏障证明，而非「单写者所以无需等待」的论证）。T07（任务书 §7.2 第 324 行 `TestProbeSuccessDrainTimeoutNoEarlyCommit`，断言「探测成功旧代超时：不提前截断/启动新代，线性化点在 DRAIN 后」）按现实现无法通过——新代在 COMMIT 紧后即注册（`:288-292`），无 drain 等待点可供阻塞注入。

整改方向: 在 `invalidateCurrentGen()` 与 `hoStateCommit` 之间插入真实屏障: 等 `<-oldGen.done`（旧代 reader 退出）并确认 `activeWrites==0`（单流实现中该计数可建模为恒真谓词，但须有显式等待 `<-done` 的代码路径供 T07 注入阻塞），超时按 §3.3 进 `QUARANTINED`（30s 冻结值 + `freezeAt` 时钟起点 + fake clock 注入）。若主控裁定「单流主循环同步边界即 drain 屏障」，须在冻结任务书另起修订（R0.x）改写 §3.2 第 141-142 行与 T07 判据，不得在 P1-b 提交内以注释自证合规。

附带影响: `CONTROLLER` 的 `state` 字段（`:160`）仅为字符串标签，无状态机转移校验（`TryComplete` 可从任意状态进入，`MaybeStart` 仅置 `Prepare`）；`CloseAllReaderGens`/`WaitAllReaderGens`（`:323-345`）在退出路径无条件调用，与六态无关。六态在此实现中不构成可机械判定的状态机。

## ④ 两套门槛是否分别保留且数值未变 —— PASS

`handover.go`/`watch.go` 在 `3f47d56..980890c` 的 diff 为 0 行（`git diff ... -- handover.go watch.go | wc -l` = 0）。两道速度门槛、两套样本门槛原样保留在原文件，控制器仅调用未改数值:

- 完成路径动态门槛: `readyFor → speedOK`（`handover.go:347-361`, `:339-345`，阈值 `max(baseBps, currentBps*12/10)` 第 341 行，字节样本 `h.bytes.Load() >= hoMinSpeedSample` 第 344 行）；控制器调用点 `handover_controller.go:249` `c.ho.readyFor(c.ho.ring, handoverOffset, curKB*1024)`，与基线 `stream.go:1330` 一致。注释 `:247-248` 明示保留。
- Worker 侧 `ready` 置位门槛: `handover.go:550` `h.speedBps.Load() >= h.baseBps`（仅 `baseBps`，不含 C×1.2）—— 未改、未合并进完成路径。
- 候选选择历史样本门槛: `handover.go:408` `len(sp) >= 3 && median*1000 >= maxBps(hoFloorBps, peerMedian)` —— 未改。
- 数值常量: `hoMinSpeedSample = 512<<10`（`handover.go:35`）、`hoFloorBps = 1<<20`（`:38`）、`hoMaxOverlap = hoProbeBufferBytes - hoLeadBytes`（`:40`）均未变；`baseBps = max(peer/13*10, hoFloorBps)`（`:447-450`）未变。
- 判慢双谓词: `slowMeasured`（`watch.go:133-141`）+ `handoverProgressAllowed`（`watch.go:167-175`，0.8×total 进度上限）经 `MaybeStart`（`handover_controller.go:215`）与基线 `stream.go:1126` 逐字一致；`handoverProgressAllowed` 的 `total/10*8+(total%10)*8/10` 式未改。测试 `TestHandoverControllerMaybeStartGates`（`handover_controller_test.go:103-144`）覆盖窗口未满、进度 0.9×total、exhausted、开关关四种拦截，PASS。
- `hoMaxOverlap` 三处强制保留: `handover.go:324`（`verifyOverlap`）、`:351`（`readyFor`）、控制器 `:234`（`sent-probeOffset > hoMaxOverlap` 时 `abandon("overlap_cap")`，与基线 `stream.go:1318` 一致）。测试 `TestHandoverControllerNextPendingHOAndOverlapCap`（`handover_controller_test.go:226-249`）断言超限 abandon，PASS。

结论: 两套门槛分别保留、数值未变。任务书 §1.1 第 73-74 行与 §14 F-P2-1/2 的「两道速度门槛、两套样本门槛并存，不得合并」满足。

## ⑤ diff 是否越界改文件 —— PASS

`git diff 3f47d56..980890c --name-status` 仅三文件:

```
A  internal/gateway/handover_controller.go      (+400)
A  internal/gateway/handover_controller_test.go (+249)
M  internal/gateway/stream.go                   (+101/-211)
```

与任务书 §5.1 第 256 行白名单逐项对照:

| 白名单项 | 实际 | 判定 |
|---|---|---|
| 新增 `internal/gateway/handover_controller.go` | 新增 400 行 | ✅ |
| `internal/gateway/stream.go`（仅抽取相关闭包） | 仅 `maybeStartHO/tryCompleteHO/readerGen` 注册表/门闩三处抽离 + 接线替换（`ctrl.MaybeStart/TryComplete/PrepareReader/NextPendingHO/Up/AppendRing/StopProbe/ReleaseLease`）；`writeChunk` 三步顺序、普通换源 `onSlow` 逻辑、`savePartialOrDrop` 等未改语义（变量改称 `initTgt→ctrl.Target()`、新增 `currentTarget()` 闭包） | ✅（行为等价，见下注） |
| `handover.go` 仅接线 | **未改**（diff 0 行） | ✅（更保守） |
| 对应 `*_test.go` | 新增 `handover_controller_test.go` | ✅ |
| `internal/cache/gc.go`（仅 P1-a） | P1-b 未碰（`git diff --stat` 无 cache 文件） | ✅ |
| 禁改 `internal/cache/` 其他文件、`internal/config/`、`internal/store/`、Schema、`go.mod/go.sum` | `git diff 3f47d56..980890c -- internal/cache internal/config internal/store go.mod go.sum` 为空 | ✅ |
| 冻结任务书 `docs/3.5.37-...taskbook.md` | 未改 | ✅ |

附注（行为等价性观察，非越界）:

- `restartReader` 的 `body` 捕获由局部变量改为直接传 `resp.Body`（`stream.go:1317` `PrepareReader(..., resp.Body, st, done, ch)` 与 `:1344` goroutine 参数 `(st, resp.Body)`）。基线注释要求「Body 按值捕获，goroutine 内不得读会被换源改写的 resp」（基线 `stream.go:1403` 附近，P1-b 后注释保留）。`resp.Body` 在调用点求值时传入、goroutine 形参数值捕获，语义等价。
- `onSlow` 换源路径的 `plan.Upstream/Source` 写、`win.restart/bucket`、`sw.afterSwitch` 改经 `ctrl.SetPlanSource/SetWinBucket/ctrl.Watch()`（`stream.go:1244-1257`），与基线逐行对应；`tgt==nil` 中途并行收尾改经 `ctrl.SetTarget(nil)`（`:1226`）与 `ctrl.Target()==nil` 判断（`:1461`），等价。
- `defer` 退出屏障顺序保持: `CloseAllReaderGens → WaitAllReaderGens → ReleaseLease → finalRec.release()`（`stream.go:995-998`），与基线一致。

## ⑥ gateway 全包 `-count=1` 复验 —— PASS

在 HEAD `980890c`、工作树干净下实跑（`TMPDIR=/tmp GOTOOLCHAIN=local GOFLAGS=-buildvcs=false go test ./internal/gateway -count=1`，go1.27.3）:

```
ok  github.com/zggnh12345/mirror-lens/internal/gateway  233.350s
RC=0
```

基线单轮 240.222s（任务书 §0.3 第 49 行，HEAD `7fe8d62`）→ P1-b 后 233.350s，无数量级回归。控制器定向测试四项全 PASS（`TestHandoverControllerWireInterfacesAndOwnership`/`MaybeStartGates`/`TryCompleteLinearization`/`NextPendingHOAndOverlapCap`，0.004s）。全包绿证明抽取行为等价（单流交接测试集、旧换源、恢复进度用例均未回归）；但测试绿不证明 ③ 的线性化点合规（既有单流测试无 T07 式 drain 阻塞注入断言，该断言属新增 T07，G5 才落）。

## 发现汇总（按冻结契约编号）

| 编号 | 级别 | 发现 | 证据 |
|---|---|---|---|
| P1-1 | P1 | 控制器直接持有 `*handoverProbe` 并绕事件线读写（`probeOffset/ring/cand/target/ch/done/body/cancel/buffer` 读；`abandon/readyFor/activate/stopAndWait/ring.append/releaseLeaseOnce` 写），`handoverEvents` 接口形存实亡；违反 §5.1「不得持有 Worker 可写引用」 | `handover_controller.go:149`, `:234-235`, `:249`, `:253-255`, `:268-270`, `:283-290`, `:294`, `:383-384`, `:392`, `:399`；接口定义 `:92-97` 仅 4 只读方法且 `TryComplete` 不用 |
| P1-3 | P1 | `currentBody/currentStop` 普通路径回退句柄仍在 `streamBody` 闭包，未归控制器 | `stream.go:935-936`, `:1306-1312` vs `handover_controller.go:348-357` |
| P1-4 | P1 | 线性化点不合 §3.2: `DRAIN` 仅改标签（`:263`）紧接 `COMMIT`（`:267`），`invalidateCurrentGen` 同步 cancel/Close 不等读旧代 `<-done`，旧代退出屏障推迟到退出 defer；`activate`（`:253`）先于 FREEZE（`:261`）。T07 按此实现不可过 | `handover_controller.go:252-267`, `:302-314`；契约 `taskbook.md:141-142,149,155`；等待仅在 `:338-345` 的退出路径 |
| 观察-1 | P2 | `sent` 写所有权留主循环、以 `obs.Sent()` 只读承载，与 §5.1「全部写项归控制器」字面有差，但与 §3.6 域划分一致，建议 G3 裁定记录 | `handover_controller.go:69`, `stream.go:1090` |
| 观察-2 | P2 | 六态为字符串标签无转移校验，`state` 仅供测试断言读出 | `handover_controller.go:40-47`, `:160`, `:184-189` |

P0: 0（无行为回归、无越界、无数值漂移）。P1: 3（P1-1/P1-3/P1-4，其中 P1-4 为对冻结契约 §3.2 的直接不合规）。P2 观察: 2。

## 整改要求（达 PASS 的最小集）

1. 线性化屏障真实化（P1-4）: `TryComplete` 在进 `COMMIT` 前等旧代退出（`<checkpoint> <-oldGen.done` + `activeWrites==0` 谓词），超时按 §3.3 冻结值（30s/`freezeAt`/fake clock）进 `QUARANTINED`；`activate` 移至 FREEZE 之后（关准入临界区内）。若坚持现行为，须另起任务书修订改写 §3.2 与 T07，不得以注释代替屏障。
2. probe 解耦（P1-1）: 控制器字段去掉 `*handoverProbe` 类型，对 probe 的写收敛为 `handoverCommands` 命令或扩 `handoverEvents` 快照方法；`probeEventView` 留接线文件。
3. 句柄归位（P1-3）: `currentBody/currentStop` 迁入控制器，`PrepareReader(register=false)` 接管其关闭；`up` 字段方向改为 `<-chan upChunk` 或在命令线内创建。

以上三项均为结构/次序整改，不要求改任何门槛数值与行为语义；整改后重跑 ⑥ 全包须仍绿，并补 T07 式 drain 阻塞注入用例（或按修订后契约）再审。

（报告完。审查基线: `980890c`；对照: 冻结任务书 §5.1/§3.2-3.4 + G0-A §4；禁改仓库已遵守，`git status --short` 审查前后均为空，HEAD 未变。）
