VERDICT=CHANGES_REQUIRED

# R0.5 §3.7 同源跨段样本窗口延续条款 — 独立 Reviewer B 复核

- 仓库：`/opt/data/cache/scratch/ml-3.5.36/repo`，HEAD `7eb5e07`，`git status --porcelain`：`M parallel.go / delivery_loop.go / handover_controller.go`、`?? frontier.go / frontier_deadzone_test.go / frontier_socket_test.go / frontier_transition_test.go / docs/...R0.5.md`。
- 方法：只读静态回源（read_file / search_files / terminal 只读命令）。未改仓库、未提交、未联网、未跑测试/构建/race。
- 对象：R0.4→R0.5 diff、`frontier.go`（snapshot/promote/attempt/sameMeasurementSource）、`watch.go`（slowMeasured/resetForOwnerPromotion）、`parallel.go`、`delivery_loop.go`、`handover_controller.go`、`frontier_deadzone_test.go`、`p3_named_test.go`，以及任务书全文与 `docs/evidence/3.5.37/g7/round4-slow-target/G7-round4.md`、`/opt/data/cache/scratch/g7-impl7/review-verdict.md`。

## 一、逐项核对表

| # | 核对项 | 结论 | 回源证据 |
|---|---|---|---|
| 1 | diff 仅三处 | PASS（三处：文首、§3.7 第 173 行、文末；文首块内含标题 1 行 + 状态/依据 2 行） | `diff -u R0.4 R0.5` 仅 3 个 hunk：`@@ -1,7 +1,7 @@`（L1、L3、L4）、`@@ -170,7 +170,7 @@`（L173）、`@@ -640,3 +640,5 @@`（文末追加 2 行）；无其他改动 |
| 1a | R0.4 字节未变 | PASS | 实测 SHA-256 `53d21f788765599359112ef51483a08076c4ae2f99a17f235aae94165c72a9c2`、blob `cf8b5b381a0d490b3a43d20ecdbea544b1712354`，与 R0.5 L3 登记一致；`git status --porcelain -- docs/` 仅 `?? R0.5`，无 M |
| 1b | R0.3 字节未变 | PASS | `f986db51…e66d` 与 R0.4/R0.5 登记一致；git 未修改 |
| 1c | R0.2 字节未变 | 无法本地核对（非阻塞） | 仓内无 `R0.2` 文件，仅有 SHA 常量 `0e270edc…9874`；只能核对常量未被改写（R0.4 与 R0.5 同值） |
| 2 | 「同一测量源」语义 | FAIL（未定义判定键） | 条款 L173 只用「测量源」一词，未定义身份谓词；实现 `frontier.go:151-166`：`c==nil` 双方→同源（忽略 URL）、`c.ID!=0` 且相等→同源、`c.ID==0` 永不视为同源（连同一对象也 false）、同候选 ID 不同 URL 视为同源（仅注释 `:153-154` 声明）。官方 c==nil 与候选 ID 0 的区分只存在于代码，任务书无字面 |
| 2a | 「连续跨段晋升」语义 | 实现确定，但测试不覆盖 | `promote`（`frontier.go:48-58`）只改 `owner` 与 `since`，保留 `sampled`；`snapshot`（`:168-187`）以 `sameMeasurementSource(prev,s.target)` 决定是否 `resetForOwnerPromotion`；连续时 `SetTarget` 更新但不清窗。指针相同则不触发比较（同源，等价） |
| 2b | 「换源」语义 | 部分确定（两条路径） | ①段内换源：owner writer 走 `parChunkInto` 另一源 → `attempt`（`:61-72`）更新 `s.target` 指针 → `snapshot` 判异源 → `resetForOwnerPromotion`（`watch.go:222-231`）；②A1 接管换源：`parallel.go:920-921` 无条件 `hoSW.resetForOwnerPromotion()`（新代 `loop.front==nil`，不再有晋升）。URL 变更是否算「换源」条款未定义，代码判为「不算」 |
| 2c | 「同段重试」语义 | FAIL（作用域歧义） | 条款 L173 未限定「当前 Owner 段」；实现 `attempt`（`frontier.go:66-70`）仅在 `f.owner == w.id` 且同源时清 `sampled`；预取段（非 owner）同源重试不清，晋升后窗口继续沿用重试前样本 → 与「同段重试时自该时刻从零重建」字面冲突 |
| 2d | 官方源 c==nil vs 候选 ID 0 | 实现有确定规则但未入条款；测试命名误导 | `frontier.go:159-165`；测试 `frontier_deadzone_test.go:83-91` 把 `mkTarget(0,"off-a")` 称 "official"（实为 c!=nil 的候选），真正官方（c==nil）只测 pure helper 且两侧 `u` 均为 nil，未测官方跨段延续与官方不同 URL 同源 |
| 2e | 预取/候选流量隔离 | 基本成立 | owner 网络块经 `submit(network=true)` 才 `sw.add`（`frontier.go:193-196`）；临时区提交 `network=false` 不计；接管缓冲探测字节 `parallel.go:78-90` 不计；换源后候选正文 `parallel.go:116` 计（已是新 Owner）。措辞「在途/已交付字节」与实现（仅已交付直供块计、在途不计）不符 |
| 2f | 晋升与前沿推进同临界区 | 满足（未改动） | `delivery_loop.go:126-129`：持 `d.mu` 先 `d.stored +=`（前沿推进）再 `promote` 取 `f.mu` 切 `owner`；`promote` 仅在 `stored%chunk==0` 动作。锁序 `d.mu→f.mu` 与既有冻结一致 |
| 3 | 新增测试 `TestT17SameSourceCrossSegmentSlow` | FAIL（判别力不足） | 详见 P1-3：同段重试断言用 `&&`（`:80`）且 roll 后 `winBytes` 恒 0；跨段 12s 全来自 seg0 单样本，且测试每次 promote 后手工把 `sw.winStart` 重置为 now（`:34-35,:58`），抹掉被验证的跨段时长累积；异源断言路径未隔离 |
| 4 | 需同步修改的其他条款/具名集/门禁 | FAIL（需同步） | 全文搜「样本窗口/重建/死区/自晋升/T17」命中 L1、L3、L4、L173、L275、L334、L596：`L334` T17 行仍写「样本自晋升起」、`L596` 清单仍写「样本自晋升」，与 R0.5 直接矛盾；T17 具名测试 `p3_named_test.go:304,329-335` 直接调用 `resetForOwnerPromotion` 断言旧语义。G4-07（`L295`）只抽表内测试名，新测试不破差集（24 项不变）——此点 R0.5 声明成立 |
| 4a | G6 性能对照歧义 | 无实质歧义 | `front` 仅在 `if g.zeroStallHandover` 内构造（`parallel.go:649-699`），开关关路径 `delivery_loop.go:127` 短路，G6 §8.4 开关关等价性与 9 项正式对照不受影响；新增 `*_test.go` 不改变 benchmark |
| 4b | G7 验收判据歧义 | FAIL（口径未同步） | §9.2-2（`L425`）要求「必须观测接管」；R0.5 未说明 r4 已归档 NOT_TRIGGERED 证据在 R0.5 语义下是否需重采，也未说明「同源连续」前提对 G7-2 场景的约束；且 r4 阻塞点与本条款无关（见 P1-4） |
| 5 | 问题清单 | P0×2 / P1×6 / P2×6 | 见下 |

## 二、问题清单

### P0（阻断冻结：条款不可机械判定 / 契约自相矛盾）

**P0-1 §3.7「同一测量源」未定义判定键，实现规则不可由条款推导**
- `docs/3.5.37-unattended-delivery-taskbook-R0.5.md:173` 只用「测量源」「换源」，未定义身份谓词。
- 实现 `internal/gateway/frontier.go:151-166`：官方 `c==nil` 与任何官方目标同源（URL 不同也同源）；候选按非零 `c.ID` 判等（`a.c.ID != 0 && a.c.ID == b.c.ID`）；`c.ID==0` 的候选连自身都判为异源；同候选 ID 不同 URL 视为同源（仅注释 `:153-154`）。
- 后果：G1/G3/G7 复核无法判定「换源」边界（URL 变更是换源？官方源重定向到另一 Host 是换源？），且 `c.ID==0` 若被任何路径构造（`parallel.go:1829`、`stream.go:806` 均以 `sourceID != 0` 守卫，当前不可达）会每段重置、死区复现。
- 要求：在 §3.7 冻结身份谓词（官方 `c==nil` 为单一测量源；候选以非零 `ID` 为键；URL 不参与；`ID==0` 视为无测量源/不可达），或改为条款引用函数名 + 语义表。

**P0-2 任务书内部互斥：T17 行/文末清单仍写「样本自晋升起」，与同源连续累积矛盾**
- `docs/3.5.37-unattended-delivery-taskbook-R0.5.md:334`（T17：`段交付完 Worker 晋升：唯一 Owner、样本自晋升起、判慢/A1 仍有效`）与 `:596`（`样本自晋升`）仍要求「自晋升起（重建）」。
- 同文件 `:173` 新措辞要求同源连续晋升时窗口「连续累积」（即不重建）。
- 具名测试 `internal/gateway/p3_named_test.go:304` 注释、`:330-335` 直接调用 `c.sw.resetForOwnerPromotion()` 并断言 `samples/winBytes` 清空——它既未经过 `frontier.snapshot`，也不能区分同源延续/异源重建，且其注释语义已过期。
- 后果：R0.5 声明「不改任何 T01–T24 具名测试」的同时，冻结契约两条判据互斥，G5 T17 复核与 G7 复核会各取一条得出相反结论。
- 要求：同步修订 T17 行与 `:596` 措辞（例如「异源/重试时重建，同源连续晋升时延续」），并注明 T17 具名测试断言的是「异源/重试重建」路径而非生产同源路径；或显式登记该具名测试为不再覆盖 §3.7 全部语义。

### P1（冻结前必须闭环）

**P1-1 `f.sampled` 跨锁读写，本改动使原有「隐式约定」变为可达 data race + 丢重置**
- `internal/gateway/frontier.go:169-175`：`snapshot` 仅在锁内读 `s`/`prev`，随后在**锁外**读 `s.target != f.sampled` 并写 `f.sampled = s.target`。
- `internal/gateway/frontier.go:62-70`：`attempt` 在 worker goroutine 持 `f.mu` 读 `w.f.sampled` 并置 `nil`（owner 重试路径）。
- 此前 `f.sampled` 仅由交付 goroutine 触碰（`review-verdict.md` S5/D5 据此判「当前无 race」）；新增 `attempt` 使其被 worker goroutine 并发读写。后果：`-race` 可达报红（G5 race 专项门禁）；且 `attempt` 的清零可被 `snapshot` 锁外写入覆盖 → 「同段重试重置」非确定。
- 要求：`snapshot` 在同一 `f.mu` 临界区内完成 `prev`/比较/`f.sampled` 更新（仅把 `ctrl.*` 调用留在锁外）。

**P1-2 「同段重试」作用域未定义，实现仅覆盖当前 Owner 段**
- 条款 `docs/...R0.5.md:173`；实现 `frontier.go:66-70`：`if w.f.owner == w.id && sameMeasurementSource(...) { sampled = nil }`。
- 非 owner 预取段同源重试（`parChunkInto` 每次尝试都调 `fw.attempt`，`parallel.go:1573-1583`）不重置；该段晋升后窗口继续沿用重试前样本，与「同段重试时自该时刻从零重建」字面冲突。
- 要求：条款明确「同段重试」仅指当前 Owner 段（预取段无测量，重试不构成 Owner 样本），或实现改为对任意段重试登记 `since` 并在晋升时按重试时刻重置。

**P1-3 `TestT17SameSourceCrossSegmentSlow` 判别力不足（多项断言近恒真）**
- 同段重试：`frontier_deadzone_test.go:76-82`，`add(4<<20)` 经 `roll` 后 `winBytes==0`；断言用 `winBytes != 0 && len(samples) != 0`，即使 `attempt` 未清 `sampled`（snapshot 因 `s.target` 新指针而走 continuing 分支、样本保留）也通过 → 该断言恒真，零判别力。
- 跨段累积：`:27-38` 三段各 `add(4<<20)`，只有 seg0 因 `since=base=now-12s` 落一条 `{4MiB,12s}` 样本；seg1/seg2 的 `el<1s` 不落样本，且测试在每次 `promote` 后手工 `c.sw.winStart = f.slots[seg].since`（`:34-35`、`:58`）把 `winStart` 重置为 now——生产 continuing 分支并不重置 `winStart`（`frontier.go:176-184` 只在 reset 分支写 `winStart`）。因此测试无法区分「保留 samples 但重置 winStart/winBytes」的错误实现，也未验证「时长跨段累积」这一死区核心。
- 异源重置：`:55-63` 同样手工 `winStart=now`，`dur<window` 路径与「重置生效」路径混在一起，判别依赖 `samples` 残留这一条间接信号。
- 官方源：`:83-91` 仅测 pure helper（两侧 `u==nil`），未测 `c==nil` 官方连续晋升延续、官方不同 URL 同源；`:89-90` 把 `mkTarget(0,…)` 称为 "official"（实为候选对象），命名误导。
- 未覆盖「换源」条款本身（只有异源 helper/快照，无 owner 段内换源/接管后重建断言）。
- 要求：用注入时钟或显式 `since/winStart` 构造跨段时长（seg0 4s + seg1 4s + seg2 4s，段间 `roll` 落样本），断言 `slowMeasured()` 由「跨段累积时长+字节」成立且单段实现必红；重试断言改为 `if winBytes != 0 || len(samples) != 0` 并断言 `slowMeasured()==false` 且 `winStart` 被置为重试时刻；补官方 `c==nil` 跨段与官方不同 URL 用例。

**P1-4 修订依据把 G7 r4 实测当作「生产判慢死区」证据，与归档证据不符；`review-verdict.md` 引用不在仓内**
- `docs/...R0.5.md:4`：称「独立终审 `review-verdict.md` D1 与 G7 真实上游实测（r4/星标轮）确认存在生产判慢死区」。
- 实测归档 `docs/evidence/3.5.37/g7/round4-slow-target/G7-round4.md:40`：r4「并行填充退回单流（3 台源里只有 0 台支持分片）」，即 `front=nil`、无晋升、不经过 `snapshot/promote` 路径；`:42,:77` 明确 r4「判慢窗已达仍零探测」归因为单流 A1 准入（最可能 `recoveryOwned`），不是 4MiB 段晋升重置死区。
- `review-verdict.md` 位于 `/opt/data/cache/scratch/g7-impl7/review-verdict.md`（非仓内路径），且其 D1 自述为「契约组合静态推演、非实测」，与「G7 真实上游实测确认」的表述不符。
- 要求：依据改写为「D1 静态推演（契约组合）+ 代码回源」，删除「G7 r4 实测确认死区」；若保留 `review-verdict.md` 引用，需入仓或给出可复核路径与 SHA。

**P1-5 残余死区未登记：多源交替晋升与「前沿跳至已预取段」仍不可触发**
- `parallel.go:723-750` `pick()` 按空闲/速度选源，多源场景相邻段常异源；`frontier.go:174-184` 异源即 `resetForOwnerPromotion` → 每段重置，10s 窗仍攒不满（源速 0.4–3 MiB/s）。
- `frontier.go:215`：`s.stored >= min(chunk, …)`（已完整预取的前沿段）直接返回，不 `tick`/不判慢；慢源通常只拥有首段（4 MiB），后续段由快源预取并整段交付 → 慢源段结束后不再参与判慢。
- 结论：R0.5「死区一起改，不留到 3.5.38」仅在「连续晋升段同属同一测量源」时成立；r4 那种「一慢源+一合格目标」子集下，快源预取后方段、慢源只供首段（若首段速率 ≥0.4 MiB/s 且 <3 MiB/s），G7-2 仍会 `NOT_TRIGGERED`。
- 要求：在条款/依据中显式限定适用域并登记残余死区（或补「跨段异源仍计时长/跨源累计」的裁决），否则 G7 复测预期与条款不一致。

**P1-6 G7 验收口径未随 R0.5 同步**
- `docs/...R0.5.md:425`（§9.2-2）「必须观测接管才 PASS，未发生记 `NOT_TRIGGERED`」；R0.5 未说明既有 r4 归档证据（`G7-round4.md:77,82`，G7-evidence FAIL）在 R0.5 语义下是否需重采、也未要求 G7-2 场景满足「连续晋升同源」前提。
- 后果：G7 evidence 判定在「旧归档证据 vs 新条款」间口径不明；R0.5 声称「既有门禁全部不变」但 G7-2 的可达性实际由 §3.7 语义变化决定。
- 要求：§9.2-2 或 §14 增一条：R0.5 语义下 G7-2 需重采（绑定新 HEAD），并注明同源连续前提与残余不可达场景的处置（如实记 NOT_TRIGGERED 的条件）。

### P2（登记即可，不阻断）

**P2-1 「按测量源重建」与「连续累积」字面自相矛盾** — `docs/...R0.5.md:173`（同源时既未重建也未重置）；建议改为「按 Owner 测量源延续或重建：同源连续晋升延续，换源/同段重试自该时刻从零重建」。

**P2-2 注释过期/重复** — `internal/gateway/parallel.go:920`「样本窗口自晋升起重建」与新条款不符；`internal/gateway/p3_named_test.go:304` 注释同上；`internal/gateway/frontier.go:60` 注释重复片段 `unchanged., even when its source ID is unchanged.`。

**P2-3 字节口径措辞与实现不符** — 条款「仅计该源 Owner 在途/已交付字节」（`:173`）vs `frontier.go:193-196` 仅在 `submit(network=true)` 时按已交付直供块 `sw.add`，在途字节不计；预取前缀交付时长经 `submit` 的 `addWrite`（`:202-204`）从窗口扣除。建议改为「仅计该源 Owner 经网络直供并已交付的字节」。

**P2-4 测试依赖未冻结默认值与真实时钟** — `frontier_deadzone_test.go:21,24,26,30` 硬编码 `10s/3/4MiB/8`、`base=time.Now().Add(-12s)`、`slots` 长度 4（`total=64MiB` 实为 16 段，若 promote 推进超 3 会越界 panic）。生产默认 `config.go:442,453-454` 未在任务书冻结（仅 §3.9 冻结 `chunk` 默认 4 MiB）；依据中的死区区间 `[0.4,3)` 依赖未冻结默认值，建议条款注明默认值来源或注入时钟/配置。

**P2-5 测试直接注入内部状态绕过生产唯一入口** — `frontier_deadzone_test.go:28-36,51-59,71-79` 手工写 `f.owner`、`f.slots[i]`、`c.sw.winStart/lastAt`，`newStreamWatch` 与 `parallelFrontier` 均非生产构造；`f.ctx/blocks/adm` 未置，`snapshot` 当前不依赖但脆弱。建议至少保留一条经 `deliver/submit` 的路径级用例。

**P2-6 新测试不覆盖「换源」重置的 owner 路径** — `frontier.go:61-72` 异源换源分支与 `parallel.go:921` 接管重建均无用例；R0.5 依据称「换源…从零重建」但测试集仅覆盖 helper 异源比较。建议补 owner 段内换源（`attempt` 异源 → `snapshot`）与接管后 `hoSW` 重建断言。

## 三、结论

- 条款方向正确、与现有 `snapshot/promote/attempt` 骨架可对齐，diff 范围与 R0.3/R0.4 字节保护符合声明（R0.2 仅常量可核）。
- 但存在 2 项 P0（测量源身份谓词未定义、T17 行/清单/具名测试与 §3.7 互斥）与 6 项 P1（`f.sampled` race、同段重试作用域、测试判别力、r4 证据误引、残余死区、G7 口径未同步），需修订后重送复核。
