# G7 T17 跨段接管独立终审 — review-verdict

- 仓库：`/opt/data/cache/scratch/ml-3.5.36/repo`，HEAD `7eb5e07`（`7eb5e07662b18725deacbf489830e17f2d85809b`），六文件 `source.sha256` 已全部 `OK`（`sha256sum -c`，退出 0）。
- 审查对象：`parallel.go`(M)、`delivery_loop.go`(M)、`handover_controller.go`(M)、`frontier.go`(??)、`frontier_socket_test.go`(??)、`frontier_transition_test.go(??)`，及契约 `docs/3.5.37-unattended-delivery-taskbook-R0.4.md §3` 与支撑文件 `temp_budget.go`、`write_admission.go`、`watch.go`、`handover.go`、`config.go`、`main.go`。
- 方法：纯静态回源（read/grep），**未跑测试、未构建、未联网、未改仓、未访问生产**。主控「全仓普通及 race 全绿」为外部报告，本终审未复跑，不作为本人验证结论。
- 本报告为唯一新增文件（`/opt/data/cache/scratch/g7-impl7/review-verdict.md`）；未提交、未改动仓库任何文件。

## 0. review-a 状态说明

`/opt/data/cache/scratch/g7-impl7/review-a.md` **从未落盘**：前序 R0.4 §3 只读审查阶段在写文件前即被中断，本终审期间（含多次间隔复查，至 20:27）该文件在 `g7-impl7/`、`/opt/workspace/2026-12-23/g7-impl7/` 及整个 scratch/workspace 中均不存在（仅存在与本任务无关的 3.5.36/g3 历史同名文件）。因此不存在可逐条复核的 review-a finding 文本；§2 为该审查的**完成版**（本次终审亲自回源后成文的 finding 清单），§3 对 review-b 的 19 条 finding 逐条裁决。若调用方持有另一份 review-a 文本，请补入后再做一次差集复核。

## 1. 总判定

- **确认阻塞缺陷：0。**
- **判定：CLOSED / REVIEWED**（正确性、并发、失败路径维度）——review-b 全部 19 条 finding 无一构成阻塞缺陷（§3）；§2 自审 11 项均闭合或降级为非阻塞备注。
- **不随之成立的声明**：本判定不证明性能无回退、不证明 G7 提速、不证明生产窗口下的接管触发覆盖；相关证据缺口（§4）如实列出。

## 2. 终审自审 finding（原 R0.4 §3 任务，按维度）

按任务书 §3 六态状态机（`handover_controller.go:364-457`）、终止态清理（§3.3）、准入协议（§3.4）、三游标（§3.6）、Owner 晋升（§3.7）逐维度回源：

| # | 维度 | 结论 | 回源证据 |
|---|---|---|---|
| S1 | 临时写晋升交错 | 闭合，无双记/无缺口 | `frontier.go:79-117`：`direct` 在写盘前后各采样一次；后验 `direct==true` 时跳过 `materializeBlocks`/`slots.stored` 记账并改走 `f.blocks` 通道直投。混合段：已计数前缀 `[0,X)` 连续落临时区，交付回读仅到 `off+slots.stored`（`frontier.go:267-285`），通道块从 `cursor`（含临时字节）续接（`frontier.go:162-180` 提交偏移 = `d.stored` 单调推进），不重不漏。`promote` 后 owner 只增不减（`delivery_loop.go:126-129` 仅在 `stored%chunk==0` 时动作，`stored` 单调），「reserve 后才晋升」交错同样闭合：临时文件走 discard+release（`frontier.go:253-256`）。 |
| S2 | 顺序预留闸 × 预算 | 无死锁 | `parallel.go:705-727` 闸门 `reservedNext` 与 `front.reserve` 顺序一致；`reserve` 预算满时等 `budget.changed`（`frontier.go:122-143`），释放点在交付循环按序 `release→signal`（`frontier.go:324-337`、`temp_budget.go`），且 `frontier.go:138` 有 `ctx.Err()` 兜底、90s 看门狗（`parallel.go:527-549`）最终解除。worker 卡死场景由看门狗→`watchCtx` 取消→`f.ctx` 取消链闭合（见 S6）。 |
| S3 | 事件通道容量 | 恰好覆盖，无阻塞 | `delivery_loop.go:53` 容量 `segments+1`；每段至多一条完成/失败事件（worker 失败即 return，`parallel.go:803-834`），加 `front.first()` 一条（`frontier.go:227/231`），总量 ≤ segments。deliver 提前返回后残留事件被丢弃（loop 随即销毁）。 |
| S4 | 锁序 | 单向，无环 | `d.mu → f.mu`（`submitOwnerBlock` 持 `d.mu` 调 `promote`，`delivery_loop.go:101-131`；`promote` 取 `f.mu`，`frontier.go:48-57`）；反向不存在：`WriteAt` 在取 `f.mu` 前已释放、`snapshot` 释放锁后才调 `ctrl.*`（`frontier.go:145-160`），`deliver` 提交时不持 `f.mu`。符合 §3.4 锁序冻结。 |
| S5 | `f.sampled` 跨锁读写 | 当前无 race，属隐式约定 | `snapshot` 在锁外读写 `f.sampled`（`frontier.go:149-157`），`promote` 在锁内置 nil（`:52-56`）；两者现均由 `front.deliver` 单 goroutine 驱动（`promote` 只经 `f.submit`；`parConsumeHandover` 在 `deliver` 返回后同步执行且作用于新 loop、`front==nil`）。与主控 race 全绿一致。建议（非阻塞）：`snapshot` 内一并持 `f.mu`。= review-b D5。 |
| S6 | 取消链 | 分层正确，fail-closed | `r.Context → watchCtx`（`parallel.go:533/551`）→ `WithCancel` 子 ctx（`:633`）= `front.ctx`（`:697`）；`hoCtrl.ctx = watchCtx`（`:694`）。`drain` 的 `cancel()`（`:688`）只取消 `front.ctx`（停止 first/worker），不污染 `TryComplete:422` 对 `c.ctx=watchCtx` 的复查；客户端断连/看门狗经 `watchCtx` 同时终止两者。`abort` 顺序 `stopFirst→freeze→cancel→wg.Wait→<-ownerDone`（`:760-770`）无悬挂：`first()` 的发送/等待均有 `<-f.ctx.Done()` 分支（`frontier.go:99-115`）。 |
| S7 | Drain 屏障 | 与 §3.2/§3.3 一致 | `freezeAt` 定在 FREEZE 关准入线性化点（`handover_controller.go:396-398`）；`parDrain` 等 `activeWrites==0 + workersDone + oldDone`（`:556-607`），全部超时分支置 `hoStateQuarantined`（`:594/:598`），先成功判定后超时判定，绝不带病 COMMIT。T17 新增 `:422` 复查发生在屏障通过之后、COMMIT 之前，取消即放弃且旧代已全退。附加观察（非阻塞）：`drainWaitForGenDone:528-536` 与 `parDrain:593` 在 `activeWrites==0` 但旧代 reader 未退时也进 QUARANTINED，与 §3.3 字面谓词（两条件同真）不完全一致，但方向 fail-closed、且 §3.2 第 4 项要求旧代全退才 COMMIT，属契约意图内。 |
| S8 | 租约 | 未见泄漏路径 | 段 0：`l0=leaseFor(KindNormal)` → `wrapLease(resp0)`，`first()` `defer body.Close()`（`frontier.go:211-213`），`ownerDone` 在成功（`:902`）与 abort（`:760+`）均被等待；探测：`startHandover` 取 `KindHandover` 租约（`handover.go:421`），失败路径 `releaseSlot+releaseMemory+return nil`（`:416-425`），成功路径由 `defer hoCtrl.StopProbe()`（`parallel.go:696`）→`stopAndWait`→`releaseLeaseOnce` 收尾，覆盖 COMMIT 后与全部放弃路径。 |
| S9 | 预算账本 | 三态守恒，无全局泄漏 | `reserve`→`pendingSeg/reserved`；`materializeBlocks` 段内转换；`release` 按 `pendingSeg` 与 `slots[id].stored` 精确回冲（`frontier.go:324-337` vs `temp_budget.go:52-103`）——全预取、晋升混合（仅回冲已物化部分）、直供段（全零 no-op）三情形均守恒。worker 失败不 `settleFailed`，但该错误必致 deliver 返回→abort→fill 结束，budget 为请求级对象随请求销毁（`parallel.go:477/500-525`），无跨请求/全局影响。§3.9 原子预留与结算语义相符。 |
| S10 | 状态残留（探测面） | 字面偏差，无数据面影响 | `MaybeStart` 先置 `state=PREPARE`（`:343`）再 `StartProbe`，返回 nil 时既不回退 `NORMAL` 也不清 `hoTried`（`:342-359`），与 §3.2:145「PREPARE 探测失败 → 恢复 NORMAL」字面不符；实际后果仅是本请求失去接管（`TryComplete:370` 要求 `ho!=nil`、`:367` 要求 PREPARE，二者永不再同时满足），旧代继续供数（fail-open）。与 review-b B1/B2 同根因，判定非阻塞（见 §3）。 |
| S11 | 关闭路径隔离 | 结构隔离成立 | `firstCtx/stopFirst/defer`（`parallel.go:573-578`）、`front/hoCtrl/ownerDone`（`:649-700`）均在 `if g.zeroStallHandover` 内；`promote` 由 `d.front != nil` 短路（`delivery_loop.go:127`）；关闭路径走 `deliverInOrder()→context.Background()`（`delivery_loop.go:197`）零变化；`MaybeStart` 首条件 `!c.gw.zeroStallHandover`（`handover_controller.go:336`）。= review-b C1（其一处引用不完整，见 §3）。 |

HANDOFF「未完与边界」建议的五个复核点对应：晋升恰逢 WriteAt 未返回→S1；重试换源→§3 B1/B2/B3；预算隔离→S9；Drain 超时收尾→S7；启用态每块交接成本→**未测**（禁测试/构建，不作任何性能结论）。

## 3. review-b finding 逐条裁决

裁决口径：**确认-缺陷**（阻塞）/ **确认-测试缺口** / **确认-现象（非阻塞，契约组合或设计选择）** / **部分确认** / **误报**。

| # | review-b 主张 | 裁决 | 回源核验 |
|---|---|---|---|
| A1 | `TestT17CompletePrefetch` 测不出 T06 护栏，删 `frontier.go:193` 仍绿 | **确认-测试缺口** | `parallel_test.go:142` `ParOptions{Enabled,MinSize,ChunkSize,Workers}` 无 `WatchWindow`→`watch.go:58-59` 回落 10s；19MiB 回环远短于 10s→`slowMeasured`（`watch.go:137` 需 `dur≥window`）恒 false→`MaybeStart` 不被调用。附加核验：该测试 `cand` 未设 `Preferred/RangeCap`（`parPlan` 只给 ID/Name/BaseURL，`parallel_test.go:157-173`），即便判慢也因 `handoverCandidateEligible`（`handover.go:379-382`）返回 nil→`Probes` 不变——反例比 review-b 所述还多一道独立屏障。`p3_named_test.go:203-240` 确为两次纯函数调用（`:227/:237`），`stats` 仅用于 `:234-236` 构造检查，从未进 `MaybeStart/evaluate`。缺口成立，非代码缺陷。 |
| A2 | `TestT17Socket` 依赖 `WatchWindow=1s` 才满足 6s 断言，掩盖生产死区 | **确认-测试缺口** | `frontier_socket_test.go:29-30` 压缩窗口、`:68` 6s 门、`:44-50` 段1阻塞、`:41` 段0 `p3SlowOwner` 全部核对无误；生产 `config.go:453-454` `WatchMBps=3/WatchSec=10`。反例成立：段1在生产窗口下 `dur` 需 ≥10s>6s 必红；段0 `64KiB/300ms≈0.21MiB/s`（`p3_wiring_test.go:39-51`）→2MiB≈9.6s<10s，段内 `dur` 永远到不了 10s 必红。测试确不外推生产触发面。 |
| A3 | `TestT17ReadyAcrossBoundary` 魔数耦合+单条复合断言，失败打印缺 `start` 对比 | **确认-测试缺口（低）** | `:26-27/:44(7s)/:52(5s)/:68-74(2s)/:88(四条件合一)/:89(打印 probe/delivered/commits，不含 prefix 对比)` 行号全部属实。 |
| A4 | 开关关有覆盖但无 `d.front==nil` 直接断言 | **确认（低，结论通过）** | `p3_equiv_test.go:47/79/92`、`handover_controller_test.go:140-142` 属实；全仓确无 `d.front==nil` 直接断言，短路由 `delivery_loop.go:127` 结构保证。 |
| B1 | `hoTried` 在 `StartProbe` 前置位且永不复位→预算耗尽/资格瞬时缺失=永久失去接管 | **确认-现象（非阻塞）+ 状态残留备注** | `hoTried` 全仓唯一赋值 `handover_controller.go:342`（无复位，grep 证实）；`MaybeStart:336` 首条件、`evaluate:191` 均核对无误；`startHandover` 三条 nil 路径（`handover.go:392/416-419/421-425`）均 `releaseSlot+releaseMemory`（无预算泄漏）；`hoMaxProbes=4`（`handover.go:33`）。契约 §3.2:145 只要求「探测失败→恢复 NORMAL」，**未要求重试**，一次性闩是设计选择；但 `:343` 先置 PREPARE、失败不回退，与「恢复 NORMAL」字面不符（§2 S10）。数据面旧代继续供数，无正确性影响。缺探测启动失败注入测试（测试缺口）。 |
| B2 | `Activate` 失败后 `state` 回 NORMAL 但 `ho` 未清→`TryComplete` 永久短路（状态机自锁） | **确认-现象（非阻塞），「自锁」定性降级** | `handover_controller.go:399-405`（`StopAndWait`+`admissionClosed=false`+`state=NORMAL`+`return false`，`c.ho` 确未清）、`frontier.go:197`→`TryComplete:367` 链条属实。但该失败属 FREEZE 线性化点回滚：恢复准入+旧代继续供数正是 §3.2:145 的 fail-open 语义，探测线已 `StopAndWait` 无租约残留（`handover.go` stopAndWait→`releaseLeaseOnce`）。后果仅是本请求失去接管，数据面无损。缺 Activate 失败注入测试（测试缺口）。 |
| B3 | 只有正文失败走 T11 重建；`.part`/客户端写失败直接 abort，重建后闩仍锁死 | **部分确认 / 误报** | 机制属实：重建分支仅 `errors.Is(err, errFrontierCandidate)`（`parallel.go:930-946`），`submitOwnerBlock` 四类错误不命中→`abort`（`delivery_loop.go:101-131`）。但这些是数据面/客户端错误，§3.1 失败处置明确要求 abort（fail-closed），**不重试是正确行为**，作为缺陷报出为误报。「重建后失去探测能力」实际无影响（moot）：重建后经 `deliverInOrderContext`（`parallel.go:303`）顺序消费，不再有 `front.deliver/evaluate/TryComplete` 调用点，探测面在该路径本就不启用。 |
| B4 | `drain` 失败不回滚，state 停 DRAIN、准入不恢复，注释与实现不一致 | **误报** | `drain` 返回 false 的唯一来源 `parDrain`（`parallel.go:690`）全部超时分支置 `c.state = hoStateQuarantined`（`handover_controller.go:594/598`；`drainWaitForGenDone:524/534` 同）——**state 不停在 DRAIN**。`admissionClosed` 保持 true 是 §3.4「QUARANTINED 同样拒写」（`write_admission.go:460`）的冻结要求；`invalidateCurrentGen` 在 FREEZE 段执行是 §3.2 第 3 项「取消旧代全部任务上下文」；`:416` 注释与实现一致，`:394-395` 注释作用域仅 Activate。worker 收 `errAdmissionClosed` 是 drain 预期收束，请求 fail-closed 与 §3.3 终止语义一致。 |
| C1 | 关闭路径结构隔离正确 | **确认（结论成立），一处引用不完整** | `firstCtx/stopFirst/defer`（`parallel.go:573-578`）、`front/hoCtrl/ownerDone`（`:649-700`）、else 分支原样读、`deliverInOrder→context.Background`（`delivery_loop.go:197`）、`frontierPrefetched` 仅被 `evaluate` 调用、`MaybeStart:336` 短路——全部核对无误。**订正**：`stopFirst()` 调用点不止 drain 闭包 `:687`——`abort` 内 `:762` 亦调用（受 `front != nil` 守卫）且 `:577` 有 defer；不影响关闭路径隔离结论。 |
| C2 | 默认 false，开/关两侧无端到端同时覆盖 | **确认-测试缺口（中）** | `main.go:447-448`、`config.go` 默认块 `:439-460` 无 `SeamlessSwitch`（零值 false；字段在 `:234` 存在，`config_test.go:58-66` 断言默认 false）、`main_wiring_r4_test.go:124` AST 检查——全部属实。开（3 个 T17 测试）/关（`p3_equiv`）确无同一端到端双侧覆盖。属性为覆盖缺口，非缺陷。 |
| C3 | `TryComplete:422` 检查的 ctx 与 drain 取消的 ctx 不是同一个，注释未点明 | **确认（低，注释问题）** | `hoCtrl.ctx=watchCtx`（`parallel.go:694`）、`front.ctx=:633` 子 ctx（`:697`）、`cancel()`（`:688`）、`:422` 检查 `c.ctx`——链条属实；逻辑 fail-closed（`:422` false→`evaluate` false→`frontier.go:292 f.ctx.Err()`→`abort`）。 |
| D1 | 生产死区 `[0.4, 3) MiB/s`：每 chunk 重置窗口使 `dur` 到不了 10s；测试压窗绕开 | **确认-现象（非阻塞）；根因=冻结契约组合，非实现缺陷** | 机制全链核对无误：`promote` 每 chunk 边界动作（`frontier.go:49-55`，`sampled=nil`）→ `snapshot:149-158` 见 `target!=sampled` 即 `resetForOwnerPromotion`+`winStart=s.since`（`watch.go:222-231`）→ `slowMeasured` 需 `dur≥10s`（`watch.go:137`）→ 段内可积累时长 = `chunk/v`，触发要求 `v ≤ chunk/10s = 0.4MiB/s`；`config.go:442/453-454`（ChunkMB=4、3、10）代入死区 `[0.4,3)` 成立。**但** §3.7（任务书 `:173`）冻结要求「样本窗口自晋升起重建」、§3.2 判慢规则「不变」——死区是两条冻结条款+4MiB 分片的结构性后果，实现无违规；单流路径无晋升、行为不变（不退化纯单流）。裁决：真实触发覆盖缺口，测试（1s 窗口）只测机制不测生产触发面；**不得据现有测试声称生产接管触发性能**。 |
| D2 | `blocked` 扣除与死区同向叠加；跨晋升边界块漏记 `addWrite` | **确认（低）** | `watch.go:85-89/99-102/126` 扣除逻辑属实；`frontier.go:171` 读 `prev:=f.owner`、`:172` 提交内 `promote` 可能改 owner、`:175` 比较不等→该块 `addWrite` 漏记——确有其事，影响为 `blocked` 少计一条、判慢略延后，与 D1 同向，非独立缺陷。 |
| D3 | 无缓冲 `f.blocks`+drain 最长 30s 阻塞 deliver，靠 `cancel()` 解除（以第 0 段错误为代价） | **确认-现象（非阻塞，结构/性能描述）** | `parallel.go:697` 无缓冲、`frontier.go:99-115` 等 ack、`frontier.go:236` 50ms tick、`:266/:187` 每轮两次 `snapshot`、`TryComplete→drain` 最长 30s、`:688 cancel()` 解除——全部属实。补充闭合：drain 时刻 `first()` 被取消退出是无害的——COMMIT 已定，其已交付字节均计入 `stored`（`handoverOffset`），未发送块因无缓冲从未离开 `first()`，候选从 `stored` 接续不重不漏；关闭路径同为串行直写，新增成本仅 64KiB 握手往返。成本高低**未测**，不作性能结论。 |
| D4 | `hoMaxOverlap=3.5MiB` 与探测就绪竞速，放弃后不重试（叠 B1） | **确认-现象（非阻塞，触发面风险）** | `handover.go:36-40`（hoTTFB=3s/hoDeadline=8s/hoMaxOverlap=4MiB−512KiB=3.5MiB）、`TryComplete:374-377` `overlap_cap` 弃、`evaluate:201-205` 同源分支——属实。旧 owner 2MiB/s 时 3.5MiB≈1.75s 耗尽，探测零字节且首字节晚于该时刻即放弃且闩不复位；`frontier_transition_test.go:60-76` backup 收到请求即 `close(probe)` 并 2s 内供满，测不出该竞速。真实触发面风险，数据面旧代继续供数，非正确性缺陷。 |
| D5 | `f.sampled` 跨锁读写靠调用顺序保证，无断言保护 | **确认（低）** | = S5，核对无误。race 全绿（外部报告）与静态推演一致；建议 snapshot 内持锁（非阻塞）。 |
| D6 | `d.stored`/`d.events` 两条疑似问题排除 | **确认排除** | 与 S3/S4 一致：`d.stored` 写者仅交付 goroutine（`submitOwnerBlock` 只经 `f.submit`/顺序消费路径进入）；`events` 容量恰好覆盖（每段一条+first 一条），worker 单段至多一条事件，结构上无双事件溢出。 |

### 汇总表

| 裁决 | 条目 |
|---|---|
| 确认-阻塞缺陷 | **（无）** |
| 确认-测试缺口 | A1、A2、A3、A4、B1(测试面)、B2(测试面)、C2 |
| 确认-现象（非阻塞：契约组合/设计选择/低危备注） | B1(闩+状态残留)、B2(降级)、C1(含一处引用订正)、C3、D1、D2、D3、D4、D5 |
| 部分确认 / 误报 | B3（机制属实但「不重试」为 fail-closed 正确行为、重建后后果 moot）、B4（前提不成立：state 实进 QUARANTINED，注释与实现一致） |
| 确认排除 | D6 |

## 4. 证据边界（不声明事项）

- 未跑任何测试/构建/竞态检测；「主控复测全仓普通及 race 均全绿」为外部报告，未独立复跑，`green-final.log`/`race-final.log`/`red.log`/`transition.log` 正文未逐行核验。
- **不声称**：性能无回退、G7 提速、生产窗口（10s/3MiB/s）下接管触发覆盖、发布通过。
- 已识别但不阻塞的证据缺口：生产触发死区（D1）无任何测试覆盖；探测启动失败/Activate 失败/drain 超时在**并行入口**无注入测试（既有 T07/T20 为控制器单测）；开/关双端到端无同场景对照（C2）；每块交接成本未测（D3）。
- review-a finding 文本缺失（§0），若补入需做一次差集复核。

## 5. 结论

**CLOSED / REVIEWED**：T17 跨段接管的并发（晋升交错、锁序、通道容量、预留闸）、失败路径（探测闩、Activate/drain 失败、正文失败重建、客户端断连）、取消链、Drain 屏障、租约与预算账本，经逐条回源未发现阻塞缺陷；review-b 19 条 finding 全部裁决完毕（7 条测试缺口、9 条非阻塞现象/备注、2 条误报或降级、1 条排除），无一条构成正确性或资源安全阻塞项。测试缺口与触发面风险（尤其 D1/A2）如实记录，不随本判定转为已证明。
