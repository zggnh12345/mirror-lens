VERDICT=PASS

# R0.5 终核（Reviewer B3）：任务书与实现可验证性只读复核

- 审查对象：`/opt/data/cache/scratch/ml-3.5.36/repo/docs/3.5.37-unattended-delivery-taskbook-R0.5.md`，实测 SHA-256 `4ca3a50c8f34cf1fd85656894520d487694f570dac6f1ecf3d3e5c9ef5dbd721`、646 行（与送审声明逐位一致）；HEAD `7eb5e07`（另有既有未提交实现改动与新增 `frontier*.go` 等，未参与编辑）。
- 基线核对：R0.4 SHA `53d21f788765599359112ef51483a08076c4ae2f99a17f235aae94165c72a9c2`、R0.3 `f986db513cdd768aac746c5b14721658a2d5a8f51a548439824be2413630e66d` 实测与 `:3` 登记一致；仓内 `docs/evidence/3.5.37/g7/t17-review/review-verdict.md` SHA `e70a49867e97a35a73a9a45538100b023be7608ca39bf1b8eaf3b68eb46ea182` 与 `:4` 登记一致；`internal/config/config.go:442,453-454` 实测 `ChunkMB: 4`、`WatchMBps: 3`、`WatchSec: 10` 与 `:4` 一致。
- 纪律：全程只读（read_file / search_files / terminal 只读命令 / write_file 仅落本报告），未改仓、未提交、未联网、未跑 `go test`/构建/race/benchmark。负向对照仅回源核对既有文件与 diff，未复跑。
- 计数：**P0=0，P1=0，P2=5，合计 5**。按任务书 §13 ②「双复核 P0/P1=0」口径，本席判 PASS（P2 仅登记，不阻断）。

## 一、B2 与 A2 条目逐条闭环核验

### 1. review-B2.md（P1-A / P1-B 与 P2-A..H）

| 编号 | 要求要点 | 结论 | 回源证据 |
|---|---|---|---|
| P1-A | T17 断言列「同源跨段延续」无具名测试背书；须移交附加回归并注明 | **CLOSED** | 任务书 `:334` T17 断言列改为「唯一 Owner、晋升后历史样本隔离清零（换源/同段重试重建与同源跨段延续由 §7.4 附加回归覆盖，不占 T01–T24 计数）、判慢/A1 仍有效」。与 `p3_named_test.go:307-336` 实测内容一致（`MaybeStart`/`TryComplete`/`State`/`Promotions`/`win.base` + `:330-334` 注入后直调 `resetForOwnerPromotion` 断言清空）；延续断言由 `:60-83` 承载并在 `:365` 登记。具名测试自身的「判慢/A1」亦有 `MaybeStart()==true`、`TryComplete()==true` 断言 |
| P1-B | `evaluate` 已预取段刷新/清窗分支零覆盖；补用例或登记 | **CLOSED**（测试残留恒真子断言记 P2-2） | 新增 `TestFrontierPrefetchedFrontierWindowPaused`（`frontier_deadzone_test.go:160-187`）真实调用 `f.evaluate()`（`:172`），断言返回 false、`slowMeasured()==false`、`len(samples)==1`、`winBytes==0`、`blocked==0`、`winStart` 刷新（`:172-186`）。预置 `winBytes=8MiB` 与 `winStart=-12s` 使「不清 `winBytes`」与「不刷新 `winStart`」变异必红；`control-eval.log` 中该用例单独 FAIL，与仅删 `frontier.go:220-227` 内层刷新块的 `frontier_control_eval.go` 一致（见第三节） |
| P2-A | `evaluate` 只清时长不清 `winBytes/blocked` → `blocked` 无界增长、`d` 夹 0 | **CLOSED** | `frontier.go:223-226` 现同清 `winStart/lastAt/winBytes/blocked`（保留 `samples`）；任务书 `:173` 同步写「不计字节与时长，未落样本的当前累计一并清零，既有 samples 保留」。实现与条款字面一致，B2 所述 `d=0` 脱钩副作用消除（排空循环期间 `addWrite` 累积的 `blocked` 在回到 `evaluate` 时清零，见第二节句 8 说明） |
| P2-B | 跨段测试未同时锁住字节与时长累积（仅 `slowMeasured` + 12s 预老化） | **CLOSED**（构造仍含人工回拨 `winStart`，并入 P2-4） | `frontier_deadzone_test.go:67-79` 三段各 4MiB，seg>0 时 `winStart -= 4s` 再 `driveOwnerSegment`，随后 `c.sw.tick()` 并断言 `windowStats()` 的 `b >= 8<<20 && d >= 10*time.Second`，另断言 `slowMeasured()`（`:80`）。若晋升重置 `winStart`，`snapshot` 会把 `winStart` 覆写为 `s.since`（晋升时刻），`dur` 仅余 seg0 的一个 ~4s 样本（见 `control-r04.log` 该例 FAIL）→ 字节/时长双侧均受约束 |
| P2-C | 测试硬编码未冻结默认值与真实时钟 | 基本闭环 / 残留并入 P2-4 | 默认值来源与「未冻结，变更时须同步测试」已写入任务书 `:4`（与 A2 B-P2-4 判定一致），`:19` 测试注释同步；`:133`、`:184` 仍保留 `time.Since(winStart) > time.Second` 真实时钟上界（仅极端 >1s 调度停顿才抖动，正常为 µs 级） |
| P2-D | `release()` 在 `b.mu` 下读 `f.slots[id].stored`（写端在 `f.mu`） | **CLOSED** | `frontier.go:363-369` 改为先 `f.mu.Lock()` 读 `stored := f.slots[id].stored` 并 `f.mu.Unlock()`，再 `b.mu.Lock()` 进入账本结算。两把锁串行先后获取、不嵌套，既消跨锁数据竞争又不产生新锁序环（`f.mu → b.mu` 方向与既有 `WriteAt:99` `materializeBlocks` 在 `f.mu` 内取 `b.mu` 一致，全仓无持 `b.mu` 再取 `f.mu` 路径） |
| P2-E | `watch.go` 注释过期（仍写晋升一律重建） | **CLOSED** | `watch.go:219-222` 改为「按测量源决定窗口重建或延续（§3.7 R0.5）：换源或当前 Owner 段内同段重试调用本函数从零重建；同一测量源连续跨段晋升时窗口连续累积…」。`parallel.go:920`（「接管换源后样本窗口从零重建」）与 `p3_named_test.go:302-303` 亦同步 |
| P2-F | 「已交付」字节计数时点早于写后端/客户端完成 | **CLOSED** | 条款 `:173` 现写「经网络直供并已交付循环接手的块字节」，`submit`（`frontier.go:197-200`）确为交付循环接手时即 `sw.add`、随后 `submitOwnerBlock`，措辞与计数时点一致 |
| P2-G | 文首范围声明与实际 diff 不一致 | **REOPEN → 本轮 P2-1** | 本轮 `:3`/`:646` 枚举仍未列入新改的 §7.1 G5 谓词（`:310`），且 `:646` 声称「其余逐字节一致」不成立（实测 R0.4→R0.5 有 8 个 hunk，含 `:310`） |
| P2-H | 新增 `TestT17*` 与 T17 具名测试混淆 | **CLOSED** | 6 个新增用例统一改名 `TestFrontier*`（`frontier_deadzone_test.go:60,86,113,139,160,190`），与 T17 具名 `TestOwnerPromotionAtFrontierBoundary` 明确区分，且正好落入 §7.1 G5 谓词的 `TestFrontier*` 口径。既有 `frontier_transition_test.go` 的 `TestT17*` 为历史命名、不在本轮范围 |

### 2. review-A2.md（P1-1 与 P2-1..6；A2 首轮映射项亦抽检无回退）

| 编号 | 要求要点 | 结论 | 回源证据 |
|---|---|---|---|
| P1-1 | §7.1 G5 机制 PASS 谓词括注只写 HTTP/2/tailHold，漏 §7.4 新增附加回归行 | **CLOSED** | `:310` 已改「§7.4 全部具名覆盖（HTTP/2、tailHold 及 R0.5 附加回归 `TestFrontier*`）全绿」。把新增用例并入合取式 PASS 谓词是**收紧**门禁而非放宽；G4-07 实测正则抽取 §7.2 仍 24 行（T17 断言列内现已不含 `Test…` 名称，不会干扰抽取） |
| P2-1 | §7.4 引言「两项」与实有三行不符 | **CLOSED** | `:359` 改为「…的两项在此落点（关 R-A-P1-3 / R-B-P1-2）；另登记 R0.5 附加回归一行（见下表第三行）」 |
| P2-2 | `:173` 内「已完整预取的前沿段不判慢」重复出现 | **CLOSED**（衍生指代微瑕记 P2-5） | `:173` 全文检索「已完整预取的前沿段不判慢」仅剩 1 次（第 3 分句）；后一处已改为「该类前沿段交付期间窗口不累积（不计字节与时长，未落样本的当前累计一并清零，既有 samples 保留）」 |
| P2-3 | `:4`「既有门禁全部不变」与 §9.2-2 注记张力 | **CLOSED** | `:4` 改为「门禁判据全部不变（§9.2-2 仅增 R0.5 重采注记）」；唯 §7.1 谓词新增附加回归一项未在该括注中反映，属范围枚举遗漏，并入 P2-1（性质为收紧判据，不属改松） |
| P2-4 | T17 行把重建归给直调 helper 的具名测试 | **CLOSED** | `:334` 断言列与具名测试实测一一对应（见 P1-A 行），路径级换源/重试/延续均显式移交 §7.4 |
| P2-5 | 附加回归直改内部状态，生产入口覆盖不完整 | **未闭环（PARTIAL，维持 P2 级）→ 本轮 P2-4** | 现状与 A2 所述一致：直填 `f.slots[i]`、回拨 `c.sw.winStart`、`:164-168` 直写 `f.sampled/samples/winBytes`；字节流已走 `f.submit` → `submitOwnerBlock` → `promote` 生产路径，`attempt` 真实调用仅重试用例一处（`:128`）。A2 原判即 P2（不阻断），B3 维持 P2 登记 |
| P2-6 | §7.4 新行未列全 6 名、落点非代码路径 | **CLOSED** | `:365` 首列已完整列出 6 个测试全名（逐一与 `frontier_deadzone_test.go:60,86,113,139,160,190` 同名核对无误），落点列含 `internal/gateway/frontier_deadzone_test.go` |

抽检 A2 首轮已 CLOSED 项未见回退：`:3` 具名集差集声明、`:4` 静态推演/r4 非实测证据声明、`:426` G7-2 重采注记、`:511` `F-R05-1`、`:598` P1-3 口径、具名集抽取 24 均与 A2 记录一致。

## 二、§3.7（任务书 `:173`）逐句 → 实现映射与竞态/副作用审查

`:173` 全文拆为 10 个分句逐条映射（`frontier.go` 行号为当前工作区实测）：

| # | 条款分句 | 实现映射（file:line） | 判定 |
|---|---|---|---|
| 1 | Frontier Owner 随前沿移动、不固定第 0 段 | `delivery_loop.go:126-128`（`d.stored` 推进后按 `stored/chunk` 晋升）；`frontier.go:53` `f.owner = int(stored / f.chunk)` | 一致 |
| 2 | 前沿段未完成且阻塞时该段在途请求即 Owner 并参与判慢 | `promote:48-58`（`stored%chunk != 0` 即段未完整时不晋升，仍归当前 owner）；`evaluate:230-235` `c.sw.tick()` + `c.sw.slowMeasured()` + `!frontierPrefetched` → `MaybeStart()` | 一致（`MaybeStart` 内部另有进度/资格闸门 `handover_controller.go:336-339`，为 §3.2 既有规则） |
| 3 | 已完整预取的前沿段不判慢 | `evaluate:219,228` `s.stored >= min(f.chunk, f.loop.total - int64(f.owner)*f.chunk)` 时 `return false`（位于 `c.sw.tick/slowMeasured/MaybeStart` 之前）；末段以 `total-owner*chunk` 修正段长，无越界 | 一致 |
| 4 | 预取段成当前前沿晋升为 Owner，样本窗口按 Owner 测量源决定重建或延续 | `promote:48-58` 保留 `f.sampled`（`:55-56` 注释同步）；`snapshot:168-191` 比较 `prev` 与 `s.target`：`continuing` 真则不动窗口，假则 `:182-187` 清窗并重置 | 一致 |
| 5 | 同一测量源连续跨段晋升窗口连续累积；仅计该源 Owner 经网络直供并已交付循环接手的块字节，在途未交付/预取临时区已落盘字节/候选探测流量不混入 | `snapshot:179-180` `continuing = sameMeasurementSource(prev, s.target)`，为真时不调 `resetForOwnerPromotion`、不改 `winStart/lastAt/winBytes`；字节入口仅 `submit:197-200` 的 `if network` 分支调 `sw.add`，`network=true` 唯一来源为 `deliver:339` 消费 `f.blocks`（来自 `WriteAt:108` 的 direct 块）；预取回读 `deliver:321` 传 `network=false` 不计 `winBytes`；接管缓冲 `parConsumeHandover` 不经 `submit` 计字节 | 一致 |
| 6 | 换源或当前 Owner 段内同段重试自该时刻从零重建（非 Owner 预取段重试不构成 Owner 测量，晋升后按本节处理） | 换源：`snapshot:181-187` `!continuing` → 清 `samples/winBytes/blocked`，`winStart = lastAt = s.since`。同段重试：`attempt:66-70` 守卫 `w.f.owner == w.id && sameMeasurementSource(w.f.sampled, &t)` → 清 `f.sampled`，使下次 `snapshot:171` `changed=true`、`prev=nil`、`continuing=false` 走重建，`winStart = s.since`（即 `attempt:65` 写的 `time.Now()`）。非 Owner 重试：`w.f.owner != w.id` 不碰 `f.sampled`，仅更新本槽 `target/since`，晋升时按句 5/6 判定 | 一致（换源若由非 Owner 晋升触发，`winStart = promote` 时刻，与「自该时刻重建」语义相符） |
| 7 | 测量源以候选源 ID 判等：`c==nil` 官方直连同一源（URL 不参与），候选以非零 ID 为键，ID 0 候选不参与延续（每次晋升重建），同候选不同 URL 同源 | `sameMeasurementSource:155-166`：`a==nil||b==nil` false → 双 `c==nil` true → 单侧 `c==nil` false → `a.c.ID != 0 && a.c.ID == b.c.ID`。ID 0 恒 false，故每次 `changed` 后 `continuing` 必假 → 重建 | 一致（边界：`s.target == nil` 时 `changed` 为假不清窗，但 `evaluate:219` 对 `s.target == nil` 直接早退不判慢，无判慢泄漏；生产中 Worker 均先经 `parChunkInto:1582` `fw.attempt(t)` 登记 `target` 再写数据，slot 0 初值 `target` 非空 `parallel.go:697`） |
| 8 | 该类前沿段（=句 3 的已完整预取前沿段）交付期间窗口不累积：不计字节与时长，未落样本当前累计一并清零，既有 samples 保留 | `evaluate:219-229`：进入分支后 `if s.target != nil && c.sw != nil` 写 `winStart=time.Now()`、`lastAt=winStart`、`winBytes=0`、`blocked=0`（`samples` 不触碰），随后 `return false`（不 `tick`、不 `roll`，samples 不增长也不被淘汰）。`deliver:321` 预取字节 `submit(...,false)` 本就不 `add` | 行为一致，无竞态。**两点精确核验（非缺陷）**：① 内层排空循环 `deliver:316-324` 在一次连续排空期间不调用 `evaluate`，重置发生在每个排空突发返回外层循环后的 `evaluate:328`（其间 `winBytes` 未增、`addWrite` 的 `blocked` 在下一次 `evaluate` 被清零，而 `slowMeasured()` 只在 `evaluate` 内计算，故无外部可观测的判慢窗口）；② 指代词「该类前沿段」与前文所指之间隔了句 7 的候选 ID 谓词，建议写全（P2-5） |
| 9 | 同一时刻至多一个 Owner，晋升与前沿推进同临界区（先推 `dataFrontier` 再切指针） | `delivery_loop.go:102-103` `submitOwnerBlock` 全程持 `d.mu`（defer Unlock），`:126` 先 `d.stored += len(p)`，`:127-128` 再 `d.front.promote` → `promote` 内取 `f.mu` 切 `f.owner`。`WriteAt:87,97`、`reserve:134` 读 `f.owner` 均持 `f.mu` | 一致；`d.stored` 与 `f.owner` 在同一把 `d.mu` 内顺序更新，锁序 `d.mu → f.mu` 与既有代码一致 |
| 10 | 无可晋升 Worker 时按需派专用 Owner 请求，不得用预取历史速度冒充（T17） | `reserve:128-149` 旁路（owner 段 reserve 返回 false → 直供路径）；`evaluate:232` 保留 `!frontierPrefetched(...)` 闸门；`frontierPrefetched` 纯函数未被本轮修改 | 一致（既有逻辑未改） |

**锁与并发补充核查**
- `f.mu` 纪律：`attempt`（`:62-71`）、`promote`（`:52-57`）、`snapshot`（`:169-177`）、`release`（`:364-366`）对共享字段的读写均在 `f.mu` 内；`snapshot` 的 `SetTarget/resetForOwnerPromotion/win.restart/SetWinBucket` 全部在 `f.mu` 释放后执行（`:177-188`）。`SetWinBucket` 经 `gw.streamBucket` 空安全（`stream.go:851-853`），测试 fixture 下无 panic。
- `c.sw` 无锁访问：只发生在交付 goroutine（`front.deliver` 与其调用的 `submit/snapshot/evaluate/TryComplete/MaybeStart`）。核查 `c.sw` 外部引用：`StartProbe` → `startHandover`（`handover.go:391-395`）形参 `sw` 函数体内未使用（`grep sw handover.go` 仅命中签名）；`Watch()`（`handover_controller.go:270`）无调用方；`stream.go:1223` 的 `ctrl` 是单流路径独立实例，不与 `parallel.go:682` 的 `hoCtrl` 共享。`front.first` 协程只调 `WriteAt`（不触 `c.sw`）。故 `evaluate` 新增对 `c.sw` 四个字段的无锁写在当前调用拓扑下**不构成数据竞争**（注意其正确性依赖「`c.sw` 仅交付 goroutine 触碰」这一隐含不变量，值得后续维护时保持）。

## 三、7 个测试判别力、覆盖与负向对照审查

| 测试（位置） | 生产路径覆盖 | 判别力分析 | 结论 |
|---|---|---|---|
| `TestFrontierSameSourceCrossSegmentSlow`（`:60-83`） | `f.submit`（network=true）→ `snapshot`（continuing 分支）→ `submitOwnerBlock` → `promote`；末尾 `tick/windowStats/slowMeasured` | 断言 `b≥8MiB && d≥10s`（`:77`）+ `slowMeasured`（`:80`），无恒真。R0.4 恒重置下 `snapshot` 把回拨后的 `winStart` 覆写为晋升时刻，`dur` 仅余 seg0 首块 `roll` 产生的 ~4s 样本 → 红（`control-r04.log:1` FAIL 佐证）。时长累积主要由人工回拨 `winStart` 构造（P2-4），但判别机制真实有效 | 有效 |
| `TestFrontierOwnerSourceChangeResetsWindow`（`:86-110`） | 3 段同源延续 + 第 4 段异源晋升 → `snapshot` `!continuing` 清窗路径（`resetForOwnerPromotion/win.restart/SetWinBucket`） | 先断言前置 `slowMeasured`（`:99`），再断言换源后 `!slowMeasured && len(samples)==0`（`:104,107`），非恒真。静态验证：若 `continuing` 被误改为恒 true，seg3 后窗口仍含 12s+ 样本与 ~16MiB 字节（rate ~1MiB/s < 3MB/s）→ `slowMeasured` 为真、在 `:105` 失败。`control-r04.log:2` 的红发生在前置断言 `:100`（同源未判慢），未直接压测换源断言本身（记 P2-3，判别力本身静态成立） | 有效（对照证据间接） |
| `TestFrontierOwnerRetrySameSourceResetsWindow`（`:113-136`） | `f.submit` 半段 → 真实 `frontierWriter.attempt`（`:127-128`）→ `f.snapshot` | 前置 `slowMeasured`（`:123`）；`:130` 用 `\|\|` 组合断言 `samples!=0 \|\| winBytes!=0 \|\| slowMeasured` 非恒真；`:133` 校验 `winStart` 刷新。`control-retry.log:3` 单独 FAIL 且其余 5 例 PASS，与仅删 `attempt` 清 `sampled` 的变异精确对应 → 直接证明该守卫判别力 | 有效 |
| `TestFrontierOfficialSourceCrossSegmentSlow`（`:139-157`） | 官方 `c=nil`（slot2 换异 URL `u1`）跨 3 段 `submit`/`promote` | 断言末尾 `slowMeasured`（`:153`）；若官方源按 URL 判异源或被判异源，seg1/seg2 重建 → `dur` 不满 10s → 红。`control-r04.log:4` FAIL 佐证 | 有效 |
| `TestFrontierPrefetchedFrontierWindowPaused`（`:160-187`） | `f.evaluate()` 已预取分支（`:172`） | `winBytes=8MiB`（`:166`）使「不清 `winBytes`」变异必在 `:181` 红；`winStart=-12s` 使不刷新必在 `:184` 红；`samples` 长度 1 校验保留。`control-eval.log:5` 单独 FAIL 对应 `frontier_control_eval.go` 删整个内层刷新块。**瑕疵**：`:167` 预置 `c.sw.blocked = 0`、`:181` 又断言 `c.sw.blocked != 0` 报错 → 该子断言恒真（P2-2） | 主判别有效；`blocked` 子断言恒真 |
| `TestFrontierMeasurementSourceIdentity`（`:190-211`） | 直接调 `sameMeasurementSource`（生产谓词本体） | 6 组正反断言覆盖官方同源/异 URL、官方 vs 候选、同 ID 异 URL、异 ID、ID 0 双不同/双同名，覆盖谓词全部分支。属 helper 级镜像（不独立走 `snapshot`），但与实现逐行对应、无恒真 | 有效（helper 级） |
| `TestOwnerPromotionAtFrontierBoundary`（`p3_named_test.go:307-336`） | `MaybeStart`/`TryComplete` 控制器路径 + 直调 `resetForOwnerPromotion` | 断言 `State==NEW_GENERATION`、`Promotions==1`、`win.base==frontier`、`samples==0 && winBytes==0`；与 T17 新断言列（`:334`）字面一致。其局限（直调 helper、不区分延续/重建路径）已由 T17 行显式移交 §7.4 化解，不再构成文实不符 | 与 T17 行一致 |

**未覆盖分支清单（静态核对）**
1. `evaluate:220` `s.target == nil` 子分支（`s.target==nil` 时不清窗直接 `return false`）：无测试触达。该路径本身逻辑安全（不判慢），但 `TestFrontierPrefetchedFrontierWindowPaused` 只覆盖 `s.target != nil` 一侧（并入 P2-2 覆盖注记）。
2. `evaluate` 普通判慢分支（`:230-246`）无新增单测直接调用，但既有集成用例 `TestT17ReadyAcrossBoundary`（`frontier_transition_test.go:18-94`，`zeroStallHandover=true`、慢源、`WatchWindow=1s`）经 `front.deliver` 驱动 `evaluate` → `MaybeStart`/`TryComplete`，具备间接端到端覆盖。
3. `attempt` 非 Owner 守卫另一侧（`w.f.owner != w.id` 不清 `sampled`）无直接单测；代码仅一行守卫、语义直观，风险低，作为观察并入 P2-2 覆盖注记、不另计问题数。

### 负向对照外部证据回源核对（未复跑）
- 文件与对象对应：`/opt/data/cache/scratch/g7-r05/{overlay_r04.json,overlay_retry.json,overlay_eval.json}` 均以整文件替换同一 `frontier.go` 为对应 `frontier_control_*.go`。
- 变异纯度（`diff -u` 实测，对照基文件 mtime `22:24:38`，控制文件生成于 `22:25:52`、日志落盘 `22:25–22:26`，均为当前测试名与当前实现之后）：
  - `frontier_control_r04.go`：仅把 `snapshot` 中 `continuing := sameMeasurementSource(prev, s.target)` 改为 `_ = prev; continuing := false`（R0.4 恒重建）。
  - `frontier_control_retry.go`：仅删 `attempt` 内清 `w.f.sampled = nil` 的 5 行守卫块。
  - `frontier_control_eval.go`：仅删 `evaluate` 已预取分支内 8 行刷新/清零块（保留 `return false`）。
- 日志结果模式与变异效应**一一自洽**：r04 使跨段延续 2 例 + 以延续为前置的换源例 FAIL（重试、暂停、身份谓词 3 例 PASS）；retry 仅重试例 FAIL；eval 仅已预取暂停例 FAIL。无任何对照出现「预期目标测试仍绿」的反证。
- 证据形态说明（观察，不计问题）：三份 `.log` 均只有 6 行过滤后的 `--- PASS/FAIL: Test…` 摘要（358 字节），不含 `t.Fatalf` 的 `bytes/dur/winBytes` 明细与包级 `ok/FAIL` 行，故只能核到「哪几个用例红/绿」，不能核失败原因文本；建议归档证据时保留未过滤的 `go test -v` 全文。另 G5 谓词的 `TestFrontier*` 前缀模式也会匹配 T18 的 `TestFrontierStreamsBeforeWholeSegmentComplete`（`p2a_delivery_test.go:118`），因 T18 本就在 T01–T24 合取项内，属无害超集、不削弱门禁。

## 四、G6 性能对照（开关关路径）、T06 与锁序影响

1. **G6 开关关路径**：`parallelFrontier` 仅在 `if g.zeroStallHandover`（`parallel.go:649-697`）分支构造并赋给 `loop.front`（`:692`）；开关关时 `d.front == nil`，`submitOwnerBlock:127` 的 `if d.front != nil` 短路，不执行 `promote`/`snapshot`/`evaluate`/`release` 的任何新代码；legacy `deliverInOrder` 路径未改。新增 6 个 `*_test.go` 用例不进入非测试二进制、也不改变 benchmark 函数体。因此 G6（A/A、ns/op P50 5%、B/op 1%、allocs 中位、MW+Holm、基准基线 `fb25614`）的开关关测量路径零扰动。
2. **开关开性能副作用**：`evaluate` 在已预取分支每轮多做 1 次 `time.Now()` 与 4 个字段写（原先亦有 `winStart` 刷新与 `time.Now()`，增量仅 `winBytes/blocked` 清零），相对 64KiB 网络/磁盘 I/O 可忽略；`release` 新增一次短暂的 `f.mu` 加解锁（每完成段仅一次），无热路径放大。
3. **T06**：具名测试 `TestPrefetchedFrontierCannotTriggerByHistory`（`p3_named_test.go:202-239`）只断言 `frontierPrefetched` 纯函数，代码与测试均未改。生产语义上，已预取分支仍在 `MaybeStart` 之前 `return false`（`:228`），且清窗使旧源样本只保留不增长，方向上进一步防止「用预取/历史速度触发」，与 T06 一致、未放宽。
4. **锁序**：锁序边仅有 `d.mu → f.mu`（`submitOwnerBlock` 内 `promote`）、`f.mu → b.mu`（`WriteAt:96-102` 内 `materializeBlocks`）。`release` 改为 `f.mu`（释放）后再 `b.mu`，**不嵌套**，未引入 `b.mu → f.mu` 反向边；`snapshot` 的 `ctrl.*` 调用在 `f.mu` 外。`submit` 先调 `snapshot`（锁 `f.mu` 后释放）再进 `submitOwnerBlock`（锁 `d.mu`），不构成 `f.mu → d.mu` 嵌套。无新死锁环。

## 五、问题清单

### P0
无。

### P1
无（B2 的 P1-A/P1-B、A2 的 P1-1 均已闭环）。

### P2（登记即可，不阻断冻结；共 5 项）

**P2-1 文首 `:3`/`:4` 与文末 `:646` 的范围/不变性声明漏列本轮 §7.1 G5 PASS 谓词改动（`:310`）**
- 实测 `diff -u R0.4 R0.5` 共 8 个 hunk，落点含 `:310`（§7.1 机制 PASS 谓词新增「R0.5 附加回归 `TestFrontier*`」）与 `:359`（§7.4 引言）；而 `:646` 仍写「仅修订 §3.7 第 173 行一句并同步文首…、T17…、P1-3…、§7.4 附加回归登记、§9.2-2…、§14…及文末，**其余逐字节一致**」，`:3` 同步枚举同样未列 §7.1。另 `:4`「门禁判据全部不变（§9.2-2 仅增…）」未反映 G5 PASS 谓词刚被收紧（增补必过测试项）。
- 建议：`:3` 与 `:646` 同步项补「§7.1 G5 谓词（增补 §7.4 附加回归必查）及 §7.4 引言」，`:4` 改为「门禁判据不放宽（§9.2-2 仅增 R0.5 重采注记；§7.1 G5 谓词增补 §7.4 附加回归必查）」或等价表述。

**P2-2 `TestFrontierPrefetchedFrontierWindowPaused` 的 `blocked` 清零断言恒真，且个别低概率分支无直接用例**
- `frontier_deadzone_test.go:167` 先写 `c.sw.blocked = 0`，`:181` 再判 `c.sw.blocked != 0` → 无论 `evaluate` 是否清 `blocked` 都不会触发该失败。建议预置非零值（如 `c.sw.blocked = 2 * time.Second`，此时前置 `windowStats` 的 `d=12s-2s+4s=14s≥10s`，判慢前置仍成立），即可让该断言具备真实判别力。
- 覆盖附记（不另立条）：`evaluate:219` 的 `s.target == nil` 不清窗早退分支、`attempt:66` 非 Owner 重试（`w.f.owner != w.id`）不清 `sampled` 分支无直接用例；两者实现静态正确、风险低。

**P2-3 「换源重建」缺少直接命中的负向对照日志，且三份对照日志为无明细的过滤摘要**
- `control-r04.log` 中 `TestFrontierOwnerSourceChangeResetsWindow` 的红源于其前置断言（`frontier_deadzone_test.go:99-100` 同源 3 段判慢在恒重置下失败），未直接压测 `:104` 的换源重建断言；静态推演已证明该断言对 `continuing=true` 变异敏感（第二、三节已论证），故仅属证据完备性建议。
- 三份 `control-*.log` 各仅 6 行 `--- PASS/FAIL` 摘要，无失败消息文本与包级结果行。建议后续归档补一份 `continuing := true`（换源不重建）变异对照，并保留 `go test -v` 未过滤输出（含退出码）。

**P2-4 附加回归仍直改内部状态构造时长，并依赖真实时钟阈值（A2 P2-5 残留延续）**
- `frontier_deadzone_test.go:62-66,88-92,101-102,143-145` 直写 `f.slots[i]`，`:71,95,102,148` 回拨 `c.sw.winStart`，`:164-168` 直写 `f.sampled/samples/winBytes`；未像 `TestFrontierOwnerRetrySameSourceResetsWindow` 那样逐例经 `attempt` 登记目标。
- `:133` 与 `:184` 的 `time.Since(c.sw.winStart) > time.Second` 使用真实时钟，极端 >1s 停顿下可能误报（正常执行微秒级，风险低）；`10s/3MBps/4MiB/8MiB` 硬编码依赖未冻结默认值（任务书 `:4` 已显式声明未冻结并提示同步测试，部分缓解）。可在后续版本引入可注入时钟；本版登记即可。

**P2-5 §3.7 窗口暂停分句的指代词「该类前沿段」紧邻上文是测量源 ID 谓词，指代需跨句回溯**
- 任务书 `:173`：句 7 末尾讨论「ID 为 0 的候选…同一候选源的不同 URL」，紧接的句 8 以「该类前沿段交付期间窗口不累积…」起句；虽然从语义（窗口暂停只适用于已完整预取前沿段）可唯一推断「该类」指句 3 的已完整预取前沿段，但字面主语衔接不紧凑，机械逐句复核易生歧义。
- 建议把句 8 开头「该类前沿段」直接写全为「已完整预取的前沿段」（句 3 是「不判慢」义务、句 8 是「窗口不累积」义务，即使短语复现也不构成 A2 P2-2 的同义规则重复）。
