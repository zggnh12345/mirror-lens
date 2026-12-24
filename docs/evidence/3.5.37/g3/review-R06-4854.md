VERDICT=PASS

# G3 独立复核 R06（候选 4854f72，只读回源，未参与实施，未跑测试，未改仓库，未联网）

范围：对上一轮 G3（`review-G3-R06-final.md`，被复核候选 fa17de1，判 CHANGES_REQUIRED P1×3/P2×5）的三条 P1 与五类 P2 在新候选 `4854f7206296442d83fed44a5f743ae5ea31b006` 上的处置做独立判定。仅使用 read_file/search_files/terminal/write_file；只读 git rev-parse/log/show/diff/grep 与 sha256sum；未运行任何测试（派工禁止），故下文判别力均为静态推演，作者关于测试/race 通过的声称不予采信。

## 实测身份

| 项 | 实测 | 判定 |
|---|---|---|
| `git rev-parse HEAD`（工作树） | `d6937675b72f86ca83a85123430c90eabd5f5d95`（与派发文档 HEAD 一致） | PASS |
| `git rev-parse 4854f72` | `4854f7206296442d83fed44a5f743ae5ea31b006`；父 = `b37c784d189ca6d9d090382e5847d742a906203d` | PASS |
| `git status --porcelain` | 空输出，工作树干净 | PASS |
| 候选三文件与工作树一致性 | `git diff 4854f72 -- internal/gateway/frontier.go parallel.go frontier_locks_test.go` 均为 0 行；下文行号即候选行号 | PASS |
| `git show --stat 4854f72` | 3 files, +153/-10：`frontier.go +45/-?`、`parallel.go +6/-1`、`frontier_locks_test.go +112`（新增） | PASS |
| `4854f72..d693767` 生产差异 | 118 files 全为 docs/evidence（G4/G5/G6/G7 证据归档），internal/ 零差异；复核 4854f72 即复核当前 HEAD 生产代码 | PASS |
| 任务书 R0.6 `sha256sum` | `5ae2e17b8685fe4285119e403f991bc8df5631e8a2bdf22e2d22f13d1da336ca`，§3.7「该类前沿段交付期间窗口不累积（不计字节与时长，未落样本的当前累计一并清零，既有 samples 保留）」在 `docs/3.5.37-unattended-delivery-taskbook-R0.6.md:173` | PASS |
| 文件 sha256（候选=工作树） | `frontier.go ad03ea3d…0209b`、`parallel.go 6d623cbc…54f52a5`、`frontier_locks_test.go 3b15492d…b9ec82d96c4be9` | — |

## 逐项核验表

| # | 核验项 | 结论 | 证据（候选 4854f72 文件:行号） |
|---|---|---|---|
| 1 | P1-1 预取语义：`snapshotOwner` 对已完整预取段是否真不写 sampled、不 reset、不触发清 samples | **关闭** | `frontier.go:175-188`：`prefetched := s.stored >= min(chunk, total-idx*chunk)`（:182），`changed := target!=nil && !prefetched && target != sampled`（:183）；已完整预取时 `changed=false`，既不 `f.sampled = s.target`（:187）也不进解锁后 reset 分支（:189-200）。与 §3.7「不计字节与时长、未落样本清零、既有 samples 保留、预取不得混入测量源」逐条对应 |
| 2 | P1-1 重复 tick（50ms）下窗口不判慢、samples 不丢 | **关闭** | `frontier.go:242-258` evaluate 预取分支每轮 `winStart=now,lastAt=now,winBytes=0,blocked=0` 后 return false，不调 `tick/MaybeStart/TryComplete`（:260-275 在分支之后）；`deliver` 每轮 evaluate（:355）+50ms ticker（:302,363）。因每轮推进 winStart，`watch.go:115-132 windowStats` 的当前未落段时长恒 <1s 且 winBytes=0，不入汇总、不会在 `watch.go:94-111 roll` 落入 0 字节样本；samples 数组本身从不被该分支触碰。旧 G3 所指「每次清窗吞掉同源跨段时长」在新语义下正是 §3.7 明文要求（预取交付期时长不计、既有 samples 保留供后续段延续），剩余 samples 时长不丢失 |
| 3 | P1-1 后继段延续正确性 | **关闭**（附 P2 测试形态） | 预取段 srcB 不污染 sampled；晋升至下一段后 snapshotOwner 以其 target 与 sampled(srcA) 按 `sameMeasurementSource`（`frontier.go:155-166`）判延续/重置：同源则不 reset（样本续接）、异源则 `resetForOwnerPromotion`（`watch.go:223-233`）。预取源 srcB 本身被跳过判定是正确的——其字节从未进入窗口，不应与 srcA 样本比较延续 |
| 4 | P1-1 旧测试 `TestFrontierPrefetchedFrontierWindowPaused` 的 `f.sampled=src` 手塞是否仍掩盖生产路径 | 旧测试单独看仍掩盖，**已被新测试补齐判别** | 旧测试 `frontier_deadzone_test.go:163-164`：`sampled=src` 与 slot target 同指针同源，旧实现 `changed=(target != sampled)=false`，测不出污染 bug（G3 P2-B1 属实）。新测试 `frontier_locks_test.go:16-18` 构造 `sampled=srcA(101)`、预取段 `target=srcB(102),stored=chunk`，4 次 evaluate 循环（:28-49）断言 samples 原样、winBytes/blocked 清零、dur<9s，后续 `promote+submit(network=true)`（:54-70）断言 samples 保留 2 条、`winBytes==len(blk)`、`sampled==srcA`。若 snapshotOwner 恢复旧行为（写 sampled=srcB 并 reset），中段 samples 断言与末段 len 断言必红，判别链静态成立。残余：两测试均手塞 owner/sampled/slots 未经 `attempt()`（构造状态与生产 attempt(非Owner)+WriteAt(temp) 终态等价，但未经 attempt 入口证明），且新测试末段复用同一 srcA 指针走指针相等捷径、未走 ID 判等延续分支——记 P2-1，不掩盖 P1-1 本体 |
| 5 | P1-2 全量 grep：`f.owner`/`f.slots[].stored` 无锁直读残留 | **关闭** | 生产代码（非测试）逐点回源：promote 写在 `f.mu` 内（`frontier.go:48-58`）；attempt 读 owner/sampled 在 `f.mu` 内（:61-72）；WriteAt 的 owner/stored 读改均在 `f.mu` 段内（:87,97,100）；reserve 在 `f.mu` 内读（:134）；release 锁内快照（:392）；snapshotOwner 同锁取 idx+槽拷贝（:177-178）。原三处无锁点全部消除：submit 改 `currentOwner()`×2（:226,230）、evaluate 改同锁 `ownerIdx`（:242-243）、deliver 改 `i,s := snapshotOwner()` 原子对（:330，删除旧 :302 无锁读+二次 snapshot 的错位一拍）、worker 完成判定改 `front.slotStored(i)`（`parallel.go:832`，同修旧 P2-A4）。唯一 unlocked `.slots` 写为 `parallel.go:702` front 构造期初始化（发布前、go 启动前，happens-before 成立） |
| 6 | P1-2 附带面：`f.loop.stored` 在锁外读取 | 无并发写者，登记核过 | `frontier.go:197,239,269` 与 deliver/parallel 多处读 `loop.stored` 均无 f.mu；其写者只有 deliver 协程自身（submitOwnerBlock/deliverInOrder，`delivery_loop.go:126,190`）与 sequential 的 parConsume 路径；snapshotOwner 仅由 deliver 协程调用链（submit/evaluate/deliver）进入，worker 从不调用。故无数据竞态，与 G3 原 P1-2 的 owner 面已分离 |
| 7 | P1-3 `parConsumeHandover`/`parRebuildFromFrontier` 关路径可达性断言 | **关闭**（且 G3 原前提经回源不成立） | 4854f72：两调用点 `parallel.go:927,940` 均在 `if front != nil`（:897）块内；front 唯一赋值在 `if g.zeroStallHandover`（:653）块内 :701。6c5a497 回源：调用点在 `if hoCtrl != nil`（:829）内，hoCtrl 唯一赋值在 `if g.zeroStallHandover`（:621）内 :654——即在旧基线同样不可达。G3 报告「旧 TryComplete 失败后仍走 parRebuild 故关路径吃到 (a)-(d)」的前提不成立：TryComplete 在 6c5 仅于该守卫块内被调用（grep 全量确认无第二调用点）。故 ba17de1 对两函数体的收紧（策略B段数/Content-Range 强校验/freeze-drain-retire/短读强判）仅在开路径生效，关路径与 6c5 等价成立；4854f72 仅加可达性注释（`parallel.go:70-72`）与本项结论一致。附注：函数体内无自我守卫、靠调用点纪律，测试 `p3_named_test.go:285` 直调 parRebuild 属测试面可达——记 P2-5 |
| 8 | P2-A2 submit 双计量面 | 登记核过，维持 | `frontier.go:222-209` snapshot 先行后 add+AppendRing 顺序未变，非 4854 引入，无新问题 |
| 9 | P2-A1 `since` 锁外使用 | 未改，注记级残留 | `frontier.go:190-196` 解锁后用拷贝 `s.since` 回拨 `winStart/lastAt/win.at`；s 为值拷贝，promote 对槽 `since` 的后续写不覆盖拷贝，无数据竞态，语义即捕获段 since。见 P2-3 |
| 10 | P2-A3 TryComplete ctx 拒绝悬挂注释 | 未改，残留 | `handover_controller.go:420-424` FREEZE/DRAIN 后 ctx 拒绝 return false 的状态收口归属仍无注释；行为 fail-closed 未变。见 P2-4 |
| 11 | P2-A4 worker stored 无锁读 | **关闭** | `parallel.go:832 front.slotStored(i)` 锁内快照（方法 `frontier.go:211-215`） |
| 12 | P2-A5 parRebuild segments 双写 / WithCancel 契约 | 未改，残留 | `parallel.go:162-185,232`：`loop.segments` 双写同值仍无守卫绑定；`WithCancel+defer cancel()`（:166-167 一带）返回即冻结契约仍无注释。见 P2-5 |
| 13 | P2-B1/B2/B3 测试形态 | B1 已补（#4）；B2/B3 维持注记 | `frontier_deadzone_test.go:71,95,102,148` 手工回拨 winStart 替代真实 since 链未变；`p3_named_test.go:327-333` 手写样本+直调 resetForOwnerPromotion 未变；socket/transition 端到端组承接真实时序，缺口登记不升级 |
| 14 | 新引入：恒真断言/竞态/死锁（snapshotOwner 在 deliver 主循环与 submit 并发锁序） | 无 P1；两处 P2 见清单 | 锁序回源：snapshotOwner/currentOwner/slotStored 均只短持 f.mu、锁内不调外部代码（:175-203）；解锁后 reset 分支（:189-200）不重入 f.mu。submit 序列为 snapshot(锁)→add(无锁)→currentOwner(锁)→submitOwnerBlock（d.mu 内 promote 再锁 f.mu，既有 d.mu→f.mu 序）→currentOwner(锁)，全程不持 f.mu 跨调用，无锁序反转。deliver 与 worker（attempt/WriteAt/reserve）对 f.mu 的竞争为既有短临界区，新快照方法不延长持有、不新增嵌套（release 仍 f.mu 快照后释放再取 b.mu，:391-395）。死锁面无新增。`submit` 两次 currentOwner 间 owner 单调前进（promote 仅由 stored 增长驱动），TOCTOU 不产生错误归属，仅 addWrite 时长归属精度问题，与旧实现同构 |

## 问题清单

### P0：0 项

### P1：0 项

上一轮 P1-1/P1-2/P1-3 在 4854f72 均已关闭（证据见表 #1–#7）。其中 P1-3 的关闭依据是回源否定 G3 原可达性前提（6c5 与 4854 两基线调用点均在开路径守卫内），而非采信作者注释。第 #14 行锁序/竞态面逐点回源后无新引入 P1。

### P2：5 项

- **P2-1 预取两测试仍手工塞状态、末段走指针相等捷径**：`frontier_locks_test.go:16-18` 与 `frontier_deadzone_test.go:163-164` 均直写 `f.owner/f.sampled/f.slots`，未经生产 `attempt()`（非 Owner 段登记 target/since）入口；新测试 :54-63 复用同一 `srcA` 指针，`snapshotOwner:183` 指针相等使 `changed=false`，未经 `sameMeasurementSource` 的 ID 判等延续分支（该分支由 `TestFrontierMeasurementSourceIdentity` 与跨段组承接）。判别力对污染/清 samples 情形成立（#4），仅生产调用形不完整。
- **P2-2 新增锁测试含死桩、未真正压 owner 并发**：`frontier_locks_test.go:73-112` 的 writer 协程注释明示「不在这里改 f.owner」（:97），`srcB` 声明后仅 `_ = srcB`（:111）收尾，promised 的「同时写 owner 竞争压力」段实际不存在；2000 次循环断言（:100-107）在 owner 恒定下对原子对错配的判别力弱，仅在 -race 下对 stored 读写的锁缺失有检出价值（本复核未跑测试，该价值未经实测）。
- **P2-3 P2-A1 未处置（注记级）**：`since` 锁外用拷贝值（`frontier.go:190-196`），无竞态但抗漂移依赖「拷贝即晋升时刻」的隐含约定，无注释绑定。
- **P2-4 P2-A3 未处置**：`handover_controller.go:420-424` ctx 拒绝后悬挂态收口归属仍无注释说明，行为 fail-closed 不变。
- **P2-5 P2-A5 未处置 + P1-3 注释措辞过强**：`parallel.go` parRebuildFromFrontier 的 segments 双写无守卫、WithCancel 返回即冻结无契约注释（:162-185,232）；新增注释（:70-72）称「唯一调用点」，但 `p3_named_test.go:285` 存在测试直调，且两被调函数体内无守卫——可达性靠调用点纪律维持，建议改措辞为「生产唯一调用点」并登记函数契约。

## 结论

- 上一轮三条 P1 全部关闭，两条相关 P2（A4、B1）关闭，余 P2 为未处置注记/测试形态项（A1/A3/A5/B2/B3 与本轮新引入的两处测试形态问题），均不构成关路径不等价、数据面错误或竞态/死锁风险。
- **VERDICT=PASS**：P0=0，P1=0，P2=5。本 verdict 适用于候选 `4854f7206296442d83fed44a5f743ae5ea31b006`，且因 `4854f72..d693767` 零生产差异（#身份表），同时适用于当前 HEAD `d6937675b72f86ca83a85123430c90eabd5f5d95`。
- 保留声明：本复核未运行测试、未联网；新测试的通过性与 -race 结果仅作静态判别推演，运行证据以 G4/G5 门禁日志为准，不在本报告背书范围内。
