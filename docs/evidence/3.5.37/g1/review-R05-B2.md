VERDICT=CHANGES_REQUIRED

# R0.5 修订稿（§3.7 同源跨段样本窗口延续）与实现可验证性 — 独立 Reviewer B2 复核

- 仓库：`/opt/data/cache/scratch/ml-3.5.36/repo`，HEAD `7eb5e07`，`git status --porcelain`：`M delivery_loop.go / handover_controller.go / p3_named_test.go / parallel.go`、`?? frontier.go / frontier_deadzone_test.go / frontier_socket_test.go / frontier_transition_test.go / docs/...R0.5.md / docs/evidence/3.5.37/g7/t17-review/`。
- 被审对象：`docs/3.5.37-unattended-delivery-taskbook-R0.5.md`，实测 SHA-256 `cb8ccfb283025c0dfeae3e10a8cefd90cf9edbf8b6dd70bc5c46ad30de540624`，645 行（与送审声明一致）。
- 方法：只读静态回源（read_file / search_files / terminal 只读）。未改仓、未提交、未联网、未跑测试/构建/race。负向对照日志仅作外部报告回源核对（`/opt/data/cache/scratch/g7-r05/{control-r04.log,control-retry.log,overlay_r04.json,overlay_retry.json,frontier_control_r04.go,frontier_control_retry.go}`），未复跑。
- 参照：首轮 `/opt/data/cache/scratch/g7-r05/review-B.md`（102 行）。

## 一、首轮 review-B.md 逐条闭环核对（P0×2 / P1×6 / P2×6）

| 首轮编号 | 要求要点 | 结论 | 回源证据 |
|---|---|---|---|
| P0-1 | §3.7 冻结测量源身份谓词 | 已闭环 | `docs/...R0.5.md:173` 新增整段：「测量源以候选源 ID 判等：`c==nil` 的官方直连为同一官方源（URL 不参与判等），候选目标以非零源 ID 为键，ID 为 0 的候选不参与延续（每次晋升重建），同一候选源的不同 URL 视为同一测量源」；与 `frontier.go:155-166` 四条分支逐条等价（`a.c==nil&&b.c==nil→true`；一侧 nil→false；`a.c.ID!=0 && a.c.ID==b.c.ID`）。条款已可机械判定，无需引用函数名 |
| P0-2 | T17 行 / `:596` 清单与 §3.7 互斥 | 部分闭环（残留见 P1-A） | `:334` 已改为「唯一 Owner、同源跨段样本窗口延续/换源或同段重试自零重建（§3.7）」；`:597` 改为「样本窗口按测量源重建或延续（§3.7）」；`p3_named_test.go:304-305` 注释已同步。**但** T17「断言（机械）」列现声称具名测试覆盖「同源跨段样本窗口延续」，而 `TestOwnerPromotionAtFrontierBoundary`（`p3_named_test.go:307-336`）只 `c.sw.samples=…` 后直调 `resetForOwnerPromotion()` 断言清空，无法断言延续；首轮要求的「注明具名测试仅断言异源/重试重建路径」未写入，附加测试与该断言的对应关系也未在 §7.2/T17 行登记 |
| P1-1 | `f.sampled` 跨锁读写（race） | 已闭环 | `frontier.go:169-177`：`s`/`changed`/`prev`/`f.sampled` 写入全在同一 `f.mu` 临界区；`attempt`（`:62-71`）同锁读 `w.f.sampled` 并置 nil；锁外只剩 `ctrl.*`（`:178-189`）。全仓 `f.sampled` 仅此三处（`grep` 确认），无锁外访问；`c.sw` 侧仅交付 goroutine 触碰（`startHandover` 收 `sw` 形参但不使用，`handover.go:391-457` 无 `sw` 引用；`handover_controller.go:344` 传入后探针不读），故新 `evaluate` 写 `winStart` 亦无并发读者 |
| P1-2 | 同段重试作用域 | 已闭环 | 条款 `:173`「换源或**当前 Owner 段内**同段重试时自该时刻从零重建（非 Owner 预取段的重试不构成 Owner 测量，晋升后按本节规则处理）」；实现 `frontier.go:66-70` 仅 `f.owner == w.id && sameMeasurementSource(...)` 清 `sampled`，非 owner 段只更新 `target/since`，晋升时由 `snapshot` 按同源继续处理——字面与实现一致。异源重试虽不清 `sampled`，但 `snapshot:179` 判 `continuing=false` 仍走重置，无漏洞 |
| P1-3 | 测试判别力（恒真断言） | 主判别已闭环；跨段时长/字节累积未验（残留见 P2-B） | 5 个测试全经 `f.submit` 生产路径驱动（`frontier_deadzone_test.go:45-55,66-68`）；同段重试断言改 `len(samples)!=0 \|\| winBytes!=0 \|\| slowMeasured()`（`:116`），不再恒真；异源/重试/官方分支各自独立用例，无「`&&` 恒真」残留；负向对照复核成立（见第三节） |
| P1-4 | 依据与仓内证据路径 SHA | 已闭环 | `:4` 改为「独立终审 `docs/evidence/3.5.37/g7/t17-review/review-verdict.md`（SHA-256 `e70a4986…ea182`）D1 **静态推演（条款组合 + 代码回源，非实测）**」，实测该仓内文件 SHA-256 = `e70a49867e97a35a73a9a45538100b023be7608ca39bf1b8eaf3b68eb46ea182` 一致；删除「G7 实测确认死区」，并显式写「既有 G7 r4 归档证据为退回单流路径（`front=nil`，无晋升），不作为该死区的实测证据」；默认值回源 `config.go:442`(ChunkMB=4)、`:453-454`(WatchMBps=3、WatchSec=10) 实测行号准确 |
| P1-5 | 残余死区登记 | 已闭环 | `:510` 新增 §14 行 `F-R05-1`（多源交替 / 前沿跳至已完整预取段 / 慢源仅拥有首段；处置「登记为已知残余限制…G7 遇此如实记 `NOT_TRIGGERED`，不得造慢源或改门槛」）；`:4` 与 `:173` 均写明适用域限于「同一测量源连续跨段晋升」 |
| P1-6 | G7 口径 §9.2-2 | 已闭环 | `:425` 追加「（R0.5 语义下 G7-2 须以新 HEAD 重采；仅当测量源连续跨段且满足判慢条件时可触发，残余不可达场景见 §14 F-R05-1，未发生如实记 `NOT_TRIGGERED`）」 |
| P2-1 | 「按测量源重建」字面自相矛盾 | 已闭环 | `:173` 改为「按 Owner 测量源决定重建或延续：…连续累积…换源或当前 Owner 段内同段重试时自该时刻从零重建」 |
| P2-2 | 注释过期/重复 | 大部分闭环（残留见 P2-E） | `parallel.go:920`、`p3_named_test.go:304`、`frontier.go:60` 均已改；`watch.go:219-221` 仍写「预取段晋升为 Frontier Owner 时，样本窗口自晋升起重建」，未扫净 |
| P2-3 | 字节口径措辞 | 已闭环（细微残留见 P2-F） | `:173` 改为「仅计该源 Owner 经网络直供并已交付的字节，在途未交付、预取临时区已落盘字节及候选探测流量不得混入」，与 `submit(network=true)`→`sw.add`（`frontier.go:197-200`）、预取前缀 `submit(...,false)` 不计（`:318`）、接管缓冲不 `add`（`parallel.go:74-90`）一致 |
| P2-4 | 依赖未冻结默认值与真实时钟 | 部分闭环（残留见 P2-C） | 依据段已给出 `config.go:442,453-454` 默认值来源；测试仍硬编码 `10s/3/4MiB/8`（`frontier_deadzone_test.go:21,31`）且用真实时钟；§3.9 仍未冻结 `WatchSec/WatchMBps`。`slots` 越界隐患已消（`total = segments*chunk`，`promote` 有 `stored>=total` 守卫） |
| P2-5 | 绕过生产唯一入口 | 已闭环 | 5 个用例全部经 `f.submit`（网络直供路径）驱动，`driveOwnerSegment` 逐块 64KiB；`snapshot/promote/attempt/slowMeasured` 均为生产函数；`attempt` 用真实 `frontierWriter.attempt` |
| P2-6 | 不覆盖换源 owner 路径 | 已闭环 | 新增 `TestT17OwnerSourceChangeResetsWindow`（`:76-96`，经 promote→snapshot 判异源）；`TestT17OwnerRetrySameSourceResetsWindow`（`:99-122`）覆盖同段重试；接管后 `hoSW` 重建（`parallel.go:921`）仍无直接用例（首轮也未要求，属可接受） |

## 二、§3.7（`docs/...R0.5.md:173`）逐句 → 实现映射

| # | 条款句 | 实现 | 判定 |
|---|---|---|---|
| a | 预取段成当前前沿时晋升为 Owner，样本窗口按 Owner 测量源决定重建或延续 | `delivery_loop.go:126-129`（`stored +=` 后 `promote`）；`frontier.go:48-58` promote 只切 `owner` 与 `since`，保留 `sampled`；`snapshot:171-189` 以 `sameMeasurementSource(prev, s.target)` 二分支 | 一致，无歧义 |
| b | 同一测量源连续跨段晋升时窗口连续累积 | `snapshot:178-189`：`continuing=true` 时不 `resetForOwnerPromotion`、不写 `winStart/lastAt`、不 `win.restart` | 一致 |
| c | 仅计该源 Owner 经网络直供并已交付的字节；在途未交付/预取临时区已落盘/候选探测流量不得混入 | `submit:197-200`（仅 `network==true`）；预取前缀 `submit(...,false)`（`:318`）；`WriteAt` 仅在 direct 时经 `blocks` 交给交付循环（`:107-121`）；接管缓冲 `parConsumeHandover:74-90` 只 `addWrite` 不 `add` | 一致（细节残留 P2-F） |
| d | 换源时自该时刻从零重建 | `attempt:64-65` 写 `s.target/since`；`snapshot:179` 判 `continuing=false` → `resetForOwnerPromotion()`（`watch.go:222-231`）+ `winStart = s.since` | 一致 |
| e | 当前 Owner 段内同段重试时自该时刻从零重建 | `attempt:66-70` 清 `f.sampled` → `snapshot:171` `changed=true`、`prev=nil` → `continuing=false` → 重置；`winStart = s.since`（= attempt 时刻） | 一致 |
| f | 非 Owner 预取段的重试不构成 Owner 测量，晋升后按本节规则处理 | `attempt:66` 的 `owner == w.id` 守卫；晋升时按 (b)/(d) 判定 | 一致 |
| g | `c==nil` 官方直连为同一官方源（URL 不参与判等） | `sameMeasurementSource:159-161` | 一致 |
| h | 候选以非零源 ID 为键；同一候选源不同 URL 同源 | `:165`（`a.c.ID != 0 && a.c.ID == b.c.ID`） | 一致 |
| i | ID 为 0 的候选不参与延续（每次晋升重建） | `:165` 恒 false；晋升时 `s.target` 由 `attempt` 每次新建指针（`parallel.go:1574-1578`、`parallel.go:1574` 处 `t := fetchTarget{...}`；`attempt` 取 `&t`），故 `changed` 必真 → 重置。**边界**：若某槽位从未 `attempt`（`s.target==nil`）即被晋升，`snapshot:171` `changed=false`，既不清窗也不 `SetTarget`；`evaluate:219` 以 `s.target==nil` 早退不判慢，故无「ID 0 延续」泄漏，但条款「每次晋升重建」严格说依赖「每次晋升前有 attempt」这一实现事实 | 一致（措辞可再收紧，P2 级） |
| j | 已完整预取的前沿段不判慢，其交付期间不向窗口计入字节与时长 | `evaluate:219-225`：`s.stored >= min(chunk, total-owner*chunk)` 早退，且新增刷新 `winStart/lastAt=now`；其交付走 `submit(...,false)` 不计字节 | 行为满足；**副作用见 P2-A**（保留 `winBytes/blocked` 不清，字节与时长脱钩） |
| k | 同一时刻至多一个 Owner，晋升与前沿推进同临界区（先推 `dataFrontier` 再切指针） | `delivery_loop.go:126-129`，锁序 `d.mu→f.mu` 未变 | 一致 |
| l | 无可晋升 Worker 时按需派专用 Owner 请求，不得用预取历史速度冒充（T17） | `reserve:128-149` 旁路路径 + `frontierPrefetched`（`parallel.go:53-68`）闸门 | 一致（既有，未改） |

锁序复核：`promote`（持 `d.mu` 取 `f.mu`）、`snapshot/attempt`（只取 `f.mu`，`ctrl.*` 调用在锁外）、`submit`（先 `snapshot` 再 `d.mu`）——无反向嵌套，未引入新锁序；`evaluate` 新增写 `c.sw.winStart` 不持锁，且 `c.sw` 在并行路径只有交付 goroutine 触碰（见 P1-1 行回源）。`parallel.go:921` 的 `hoSW.resetForOwnerPromotion()` 在同一 goroutine 内、先于新代交付循环与 `parConsumeHandover`，无并发。

## 三、新测试 5 项判别力与负向对照复核

| 测试 | 判别对象 | 判别力 | 备注 |
|---|---|---|---|
| `TestT17SameSourceCrossSegmentSlow`（`:59-73`） | 同源跨段不重建 | 有效：R0.4「每次晋升重建」下 `samples=0,dur≈µs` 必红（`control-r04.log:2` 实测 `bytes=4194304 dur=7.848µs samples=0`） | 12s 全来自 `slots[0].since=now-12s` 的人工预老化，非段内真实累积；见 P2-B |
| `TestT17OwnerSourceChangeResetsWindow`（`:76-96`） | 换源重建 | 有效：不重建时旧 12s 样本保留 → `slowMeasured()==true` 必红（`control-r04.log:3-5` 前置失败即为对照效应）；`:93` 另断言 `samples==0` | 前置断言在对照下先红，信号仍明确 |
| `TestT17OwnerRetrySameSourceResetsWindow`（`:99-122`） | 同段重试重建 | 有效：去掉 `attempt` 清 `sampled` 后走 continuing 分支 → `samples=1 winBytes=2031616 slow=true` 必红（`control-retry.log:4-5`） | `:119` `time.Since(winStart) > 1s` 依赖真实时钟，负载下可能抖动（P2-C） |
| `TestT17OfficialSourceCrossSegmentSlow`（`:125-139`） | 官方 `c==nil` 跨段延续、URL 不参与判等 | 有效：若官方异 URL 判异源，seg1/seg2 重置 → 必红（`control-r04.log:6-8`） | 无「`mkTarget(0,…)` 冒充 official」问题，命名已更正 |
| `TestT17MeasurementSourceIdentity`（`:142-163`） | 身份谓词四分支 + ID 0 自反为假 | 有效但为 helper 镜像（与实现同构，回归可捕、不能独立证伪条款） | ID 0 只测 helper，未走 `snapshot` 生产路径 |

恒真断言复核：未再发现 `A && B` 型恒真断言；`TestT17SameSourceCrossSegmentSlow` 仅断言 `slowMeasured()`，其成立依赖 12s 样本（非恒真）。依赖未冻结默认值：`WatchWindow:10s / WatchMBps:3 / chunk=4MiB / SwitchMinFileMiB:8` 硬编码于 `frontier_deadzone_test.go:21,31`，与 `config.go:442,453-454` 默认一致但未在 §3.9 冻结（P2-C）。

负向对照回源核对（不要求复跑，仅核对其真实性）：`overlay_r04.json` 以整文件替换 `frontier.go` 为 `frontier_control_r04.go`，diff 显示仅改 `continuing := false // CONTROL: R0.4 always reset`（并顺带删掉 `evaluate` 刷新块，因测试不调 `evaluate`，不影响结论）；`overlay_retry.json` 仅删 `attempt` 的 `sampled=nil` 五行。两份日志的失败项与预期一一对应，且失败信息中的 `samples/dur/winBytes` 与当前实现语义自洽 → 对照有效、非伪造。

## 四、新引入问题审查

1. `evaluate` 刷新 `winStart`（`frontier.go:220-224`）
   - 不破坏 T06：T06 具名测试只断言 `frontierPrefetched` 纯函数（`p3_named_test.go:203-240`），且刷新只会降低判慢概率，方向保守。
   - 不破坏判慢门槛：`slowMeasured`（`watch.go:135-141`）与 `windowStats`（`:115-131`）未改；刷新只把 `el` 归零，不改 `window/limitKB`。
   - 不破坏 G6：`front` 仅在 `if g.zeroStallHandover`（`parallel.go:649`）内构造，开关关路径 `delivery_loop.go:127` 短路；新增 `*_test.go` 不改 benchmark。开销为每轮 `evaluate` 两次 `time.Now()`，且仅开关开。
   - **副作用（P2-A）**：只清时长不清 `winBytes/blocked`。已预取段交付期间 `submit(...,false)` 仍 `addWrite`（`frontier.go:206-208`）累积 `blocked`，而 `winStart` 被反复重置 → `blocked` 无界增长且永不 `roll` 清零；下一个未预取段首次 `roll` 时 `d = el - blocked` 被夹到 0，产出 `{bytes, 0s}` 样本。同时上一 Owner 段未 roll 的 ≤1s 时长被丢弃、其 `winBytes` 以近零时长计入 → 速率被高估（保守方向，不会误触发，但违背「字节与时长同源」）。条款「不向窗口计入字节与时长」字面未覆盖该副作用。
   - **覆盖（P1-B）**：全仓无任何测试调用 `evaluate()`（`grep` 确认），该新增分支零覆盖；若被误改为无条件刷新，判慢会被静默关闭而无测试可发现。
2. 锁序/竞态：见上，无新引入。
3. `release()` 读 `f.slots[id].stored` 在 `b.mu` 下（`frontier.go:369`），写端在 `f.mu` 下（`:100`）——与 P1-1 同类锁纪律不一致（非本次新引入，但仍在新增文件内，见 P2-D）。

## 五、问题清单

### P0
无。

### P1（冻结前必须闭环）

**P1-A T17 行断言列声称具名测试覆盖「同源跨段样本窗口延续」，具名测试实际未断言（首轮 P0-2 要求未落实）**
- `docs/3.5.37-unattended-delivery-taskbook-R0.5.md:334`：「断言（机械）」列现为「唯一 Owner、同源跨段样本窗口延续/换源或同段重试自零重建（§3.7）、判慢/A1 仍有效」。
- `internal/gateway/p3_named_test.go:307-336`：`TestOwnerPromotionAtFrontierBoundary` 只断言 `State/Promotions/win.base` 与「`resetForOwnerPromotion()` 后 `samples/winBytes` 清空」，既不经 `snapshot` 也不存在任何延续断言；`frontier_deadzone_test.go:59-73` 才是延续断言所在，但 §7.2（`:312-314`）与 T17 行均未登记该对应关系（文首 `:4` 仅泛称「T17 关联附加回归测试」）。
- 后果：G5 T17 机械复核按断言列核对具名测试会得到「延续未断言」，与首轮 P0-2「注明具名测试仅断言异源/重试重建路径」的要求相抵；G1 双复核亦会就此再开条。
- 要求：在 T17 行或 §7.2 注写明「同源跨段延续由附加回归 `TestT17SameSourceCrossSegmentSlow` 覆盖（不占 T01–T24 计数，G4-07 恒 24）；`TestOwnerPromotionAtFrontierBoundary` 只断言换源/同段重试重建路径」，或将断言列的「延续」改为引用附加测试名。

**P1-B 新增 `evaluate` 已预取段 `winStart` 刷新无任何测试覆盖**
- `internal/gateway/frontier.go:220-224` 为本次修订新增的生产行为（条款 `:173`「其交付期间不向窗口计入字节与时长」的唯一实现点），全仓 `*_test.go` 无 `evaluate(` 调用。
- 风险：该分支若误改为无条件刷新（或连带清 `winBytes`），判慢会被静默关闭，5 个新测试与 T06 具名测试都仍绿；F-R05-1 的可达性描述也以该行为为前提。
- 要求：补一条 `evaluate` 级用例（构造 `slots[owner].stored >= chunk` 的前沿段，断言 `winStart` 被刷新、`slowMeasured()==false`、`samples` 不被清），或在 §14/T17 处显式登记该分支为未覆盖并说明理由。

### P2（登记即可，不阻断）

**P2-A `evaluate` 只清时长不清 `winBytes/blocked`，字节与时长脱钩**
- `internal/gateway/frontier.go:220-224`（只写 `winStart/lastAt`）＋ `:206-208`（已预取段交付仍 `addWrite`）＋ `watch.go:94-112`（`blocked` 只在 `roll` 清零）。
- 后果：已预取段交付期间 `blocked` 无界累积；下一未预取段首次 `roll` 得 `d=0` 样本，`windowStats` 以近零时长计入保留字节，速率被高估（保守）；上一 Owner 段未 roll 的 ≤1s 时长被丢弃。与 `:173`「不向窗口计入字节与时长」字面不完全一致。
- 建议：刷新处同时 `winBytes=0; blocked=0`（并在条款补「该段交付期间窗口不累积、已计入的未落样本字节与时长一并清零」），或至少补注该副作用。

**P2-B 跨段「时长累积」与「字节累积」未被测试验证**
- `internal/gateway/frontier_deadzone_test.go:61,66-68`：12s 全部来自 `slots[0].since = now-12s` 的人工预老化，seg1/seg2 实际耗时仅微秒且不 `roll`。因此继续分支若把 `winBytes` 清零（或重置 `winStart`），测试仍绿（12s 样本足以让 `slowMeasured()` 成立）。
- 建议：按首轮 P1-3 原意构造三段各 4s（注入时钟或分段设置 `slots[i].since` 并显式 `roll`），断言 `windowStats()` 的 `bytes≥8MiB && dur≥10s`，以同时锁住字节与时长两侧。

**P2-C 测试依赖未冻结默认值与真实时钟**
- `frontier_deadzone_test.go:21,31` 硬编码 `4MiB / 10s / 3MBps / 8MiB`；`:119-120` `time.Since(winStart) > 1s` 用真实时钟（负载下抖动风险）。
- 依据段已给出 `config.go:442,453-454` 默认值来源，但 §3.9 仍未冻结 `WatchSec/WatchMBps`，默认值变更时测试会静默改义。建议 §3.9 登记测试所依赖默认值，或改注入时钟/配置。

**P2-D `release()` 读 `f.slots[id].stored` 未持 `f.mu`**
- `internal/gateway/frontier.go:369`（`b.mu` 内）vs `:100`（`f.mu` 内写同一字段）。与 P1-1 同类锁纪律不一致，`-race` 下若出现晚到 Worker 与释放并发可报红。建议统一到 `f.mu`（或在 `release` 内先取 `f.mu` 再取 `b.mu`，保持既有锁序）。

**P2-E 注释未扫净**
- `internal/gateway/watch.go:219-221` 仍写「预取段晋升为 Frontier Owner 时，样本窗口自晋升起重建」，与 `:173` 新语义不符（该函数现只服务换源/重试重建路径）。

**P2-F 「已交付」字节口径的计数时点**
- `internal/gateway/frontier.go:197-208`：`sw.add` 在 `loop.submitOwnerBlock` 之前，写客户端/落盘失败时字节仍已计入；`addWrite` 仅在 `prev == f.owner` 时扣时。条款「已交付」宜写为「交付循环已接手并计入的直供块字节」。

**P2-G 文首范围声明与实际 diff 不一致**
- `:3` 称「仅…修订 §3.7 第 173 行一句，并同步 T17 具名测试行与 P1-3 的样本窗口口径描述」，实际 diff（`diff -u R0.4 R0.5`）另有 4 处：`:425` §9.2-2、`:510` §14 F-R05-1、`:597` 检查表 P1-3、文末 2 行；文末 `:645` 已列全，建议 `:3` 同步为「及 §9.2-2/§14/检查表/文末」。R0.4 SHA `53d21f78…a9c2` 与登记一致，diff 范围本身可核。

**P2-H 新测试命名空间与 T17 具名测试混淆**
- `frontier_deadzone_test.go:59,76,99,125,142` 与既有 `frontier_transition_test.go:18,96`、`frontier_socket_test.go:17` 均以 `TestT17` 前缀，而 T17 具名测试是 `TestOwnerPromotionAtFrontierBoundary`。G4-07 只抽表行（`:295`，正则 `^\| T[0-9]+ \| .Test…`），计数恒 24 不受影响；但人工/G5 复核易把 `TestT17*` 误当 T17 具名测试，建议改名或加注。

## 六、结论

- §3.7 已可机械判定（身份谓词、重试作用域、字节口径、已预取段、官方源全部字面化），与 `frontier.go:snapshot/promote/attempt/evaluate`、`watch.go:slowMeasured/resetForOwnerPromotion`、`delivery_loop.go:126-129`、`parallel.go:920-921` 逐句一致，无矛盾；锁序未变，`f.sampled` 竞态已按锁内修复。
- 首轮 2 项 P0 中 1 项（P0-1）完全闭环，另 1 项（P0-2）与 P1-3 残留「T17 断言列无具名测试背书」；6 项 P1 中 5 项闭环（P1-3 主判别成立、跨段时长/字节累积未验）。
- 仍有 2 项 P1（T17 断言列与具名测试不符；`evaluate` 新增分支零覆盖）与 8 项 P2，需补条款注记与一条用例后重送复核。
