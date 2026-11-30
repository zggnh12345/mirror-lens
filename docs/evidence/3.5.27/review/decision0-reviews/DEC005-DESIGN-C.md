# DEC005-DESIGN-C — DEC-005 设计审查：attempt / Round 生命周期 / 票据 / 故障分路径

> **审查性质**：独立只读设计审查。不改代码/测试/Schema/DB，不改 DEC 状态与 G1 状态，不提交、不推送，不读其它 Agent 报告。本报告是审查材料，不是批准记录。
>
> **证据锚点**：冻结代码基线 `7a3985ca`（`git show 7a3985ca:<path>` 回源复核）；任务书 commit `1f72046f` / blob `317d566b`，原文快照 `_inputs/TASKBOOK.md`；`_inputs/DEC004-DESIGN-RECORD.md`、`_inputs/G-DESIGN-RECORD.md`。所有代码行号均来自冻结基线，不引用活动分支。
>
> **标注约定**：每条结论按四段标注 —— **代码事实**（file:line，冻结基线可回源核验）/ **任务书约束**（章节与行号）/ **设计建议**（审查方技术判断，非既定结论）/ **待裁决**（必须交项目所有者定案，本审查不代裁）。

---

## 0. 范围与总体判断（先行结论）

| 维度 | 冻结代码现状（一句话） | 与任务书目标模型的关系 |
| --- | --- | --- |
| attempt | `sourceSlot.attempt` 每次 `tryStartTicket` 成功 +1，与 gen 正交 | 具备"任务实例身份"原语，但单进程内与 gen 绑定推进，独立价值待 DEC-005 定义 |
| Round 生命周期 | `roundBegin/Register/Seal/End` 完整，barrier RLock 覆盖到 COMMIT | 与 §6.6 线性化点方向一致，但票据缺 Endpoint/关系维度 |
| Node 单票 | 靠"单飞 + fanout 单 goroutine + 提交时成员回验"实现，非靠 `roundRegister` 拒绝 | 覆盖式注册（round_lifecycle.go:59）本身不保证单票 |
| 票据 | `roundTicket` 只有 {rd,id,sourceID,member{basenURL,gen},bound} | 任务书 §6.5 候选字段与 DEC-004/G 完整守卫**均未落地**，属 G1 待冻结不变量 |
| Retry | `ScheduleHostProbeRetry` 带 rec.gen + registry_host_gen.gen + 状态守卫 | 缺 policy_gen/digest/endpoint/relation/attempt，绕守卫风险未闭合 |
| 进程级故障 | 全部协调状态在进程内存，注释明确"单实例部署假设" | 四类故障均需 DEC-005 裁决，冻结代码无跨进程 fencing |

**总判断**：冻结基线提供了正确的**进程内线性化骨架**（slot 单飞、attempt、Round barrier、管理侧先事务后失效），但没有提供任务书 §6.4–§6.6 与 DEC-004/G 要求的**持久化身份/关系/Endpoint 维度**。本轮只做设计审查，下列所有"设计建议"均不构成实现授权。

---

## 1. attempt 作为任务实例身份：如何防旧任务收尾/提交影响新任务（finish ABA：gen 同 epoch 不同 attempt）

### 代码事实

- `internal/runner/coord.go:19-27`：`sourceSlot` 有 `gen uint64`（运行代次，管理变更提交后 +1）、`attempt uint64`（任务实例身份，每次 `tryStart` 成功 +1，与 gen 正交）、`inflight`、`rerun`、`rerunTier`、`cancel`。
- `internal/runner/coord.go:67-82` `tryStartTicket`：`sl.inflight` 为真时不启动第二个任务，合并 rerun（取最高 tier），返回 `(0,0,false)`；否则 `inflight=true`，`rerun=false`，`sl.attempt++`，返回 `(sl.gen, sl.attempt, true)`。
- `internal/runner/coord.go:209-220` `finishWithTicket(gen,attempt)`：**仅当 `sl.gen==gen && sl.attempt==attempt`** 才清 `inflight/cancel` 并消费 rerun；不符则 `return false,0,false`（no-op，不得触碰槽位）。这是 finish ABA 的直接修复点。
- `internal/runner/coord.go:121-133` `finish()` 为无票据旧版，无条件清 `inflight/cancel`；生产路径已不调用它（全仓 grep 仅定义处出现）。
- `internal/runner/p0_1_engine.go:62-72` `probeRunToken` 携带 `runGen/attempt/baseURL/gens/tier/round`；`:86-92` `settler{sl,token,once}` 绑定捕获的 sl 与 token；`:96-108` `settle()` 用 `sync.Once` 保证恰好一次 `finishWithTicket(token.runGen, token.attempt)`，仅 `ok&&rerun` 才派发。
- `internal/runner/p0_1_pipeline.go:113-124`：token 在 `tryStartTicket` 成功后一次性构造，settler 建立即完整绑定，defer 覆盖此后任一 panic；`:104-111` `roundRegister` 失败分支用同一 token 构造 `st0` 并立即 settle。
- `internal/runner/coord.go:225-235` `commitIfValid(gen,fn)` 只校验 gen，**不校验 attempt**；`:247-284` `commitIfRoundValid(gen,attempt,tk,fn)` 在 ① 同时校验 gen 与 attempt。
- `internal/runner/coord.go:16` 注释明示："单实例部署假设：内存代次只保证单进程内顺序。"

### ABA 时序推演（基于冻结代码的确定性结论）

1. T1：`tryStartTicket` → `(gen=5,attempt=10)`，`inflight=true`；token 绑定 T1。
2. 管理变更成功提交 → `coordinateSource`（manage.go:73-79）在同一 `sl.mu` 内 `invalidateLocked()`：`gen++→6`、cancel 旧网络、`inflight=false`、`rerun=false`（coord.go:109-118）。槽位立即重新可准入。
3. T2：`tryStartTicket` → `(gen=6,attempt=11)`，`inflight=true`，新 token 绑定 T2。
4. T1 迟到 settle：`finishWithTicket(5,10)` 见 `sl.gen=6≠5` → no-op，`ok=false` → **不清 T2 的 inflight、不消费 T2 的 rerun、不派发**。旧任务无法影响新任务。
5. T1 迟到 commit：走 `commitIfRoundValid` 时 ① `sl.gen!=token.runGen` → `accepted=false`，`fn`（三写点）完全不执行（coord.go:253-255）。

**关键澄清（审查发现）**：在冻结单进程实现里，attempt 与 gen **绑定推进**——`attempt++` 的前提是 `!inflight`，而 `inflight` 被非本任务清除的唯一路径是 `invalidateLocked`，它必然同时 `gen++`。因此"gen 相同、attempt 不同"在单进程内只有一种产生方式：前序任务**正常收尾**（`finishWithTicket` 成功）后再启动新任务；而 `settler.once` 保证前序任务不会第二次 settle。结论：

- finish ABA 的实际防护力在当前代码里主要由 **gen 单调递增**承担，attempt 是正交冗余加固；
- attempt 的独立价值（同一 epoch 内执行权转移、进程重启后旧实例票据拒绝）**在冻结代码里尚未实现**，它正是 DEC-005 要裁决的 fencing 语义。不得把"attempt 已存在"表述成"DEC-005 执行所有权守卫已落地"。

### 任务书约束

- §6.6 L1424：Node 级结果提交每 Round 只成功一次，线性化点为 `commitIfRoundValid` 内的 `(roundID, nodeID, nodeGen, endpointID, endpointGen, attempt)` 校验（任务书 §6.6 / L1424）。
- §6.5 L1350：必须证明"旧任务 finish 不会清除新任务的 inflight"。
- §6.4 L1292-1300 / L1321：task attempt 是与 Node/Endpoint generation 并列的独立身份；同一 Endpoint 新旧任务竞争时结合 attempt 判定提交权。
- §6.1 L1248：现状 `sourceSlot` 已核实含 gen/attempt/inflight/rerun/cancel，`tryStartTicket` 单飞；§6.4 L1323 明确这是**待冻结设计不变量，不是既有实现事实**。
- §6.2 L1270：单 Endpoint 同时任务上限 1；"attempt 递增后旧结果拒绝提交"。
- DEC004-DESIGN-RECORD.md:42：双守卫分层 —— DB 身份层（relation_instance_id + node_gen + endpoint_gen + 凭据/策略快照）与执行所有权层（attempt + DEC-005 fencing），不得互相替代。
- G-DESIGN-RECORD.md:100：新进程接管后旧进程未退出的 goroutine 不得提交。

### 设计建议（非既定结论）

1. 保留 `finishWithTicket(gen,attempt)` 的双维度 no-op 语义，并把同一双维度校验推广到**所有**会改槽位所有权/派发 rerun 的入口；特别是 `commitIfValid`（coord.go:225-235）目前只校验 gen，建议补 attempt 参数，使非 Round 路径与 Round 路径 ① 的守卫集合一致。
2. 把"attempt 递增"从"每次 tryStart 成功"扩展为 DEC-005 冻结的"每次执行权取得"语义：进程重启、主备切换、单活实例租约续期失败都必须产生新 attempt/epoch，且须可持久化验证，不能只靠内存计数。
3. 文档口径修正：把"attempt 防 finish ABA"限定为**进程内**防护；跨进程/重启的防护写"依赖 DEC-005 fencing，尚未冻结"。

### 待裁决

1. attempt 是否由 DB 持久化、初值、递增规则、删除重建后的存活语义（DEC-005 核心问题，G §12.1 已点名但未选择方案）。
2. 是否需要取消 `commitIfValid` 的无 attempt 语义（涉及 tier1/2 与 `RunSource`/`launchProbe`/`dispatchRerun` 全部非 Round 调用点，须统一裁决）。
3. 单活 / 多实例 / 主备三种运行模型的取舍（G-DESIGN-RECORD.md:99 明确归 DEC-005，本审查不预选）。

---

## 2. epoch 变化 / Owner 丢失与 Round seal 的关系——旧 Round 迟到结果如何被拒

### 代码事实

- `internal/runner/round_lifecycle.go:18-38` `roundBegin`：`activeRound!=nil` → 返回 nil；否则 `roundSeq++`，构造 `round{id:roundSeq,candidates,ruleVersion:1,members:map,valid:true}` 并发布 `activeRound`。全程只持 `roundGate`，不取 slot 锁。
- `internal/runner/round_lifecycle.go:45-66` `roundRegister`：先校验 `e.activeRound==rd`（:51）与 `!rd.sealed && rd.valid`（:56），通过才 `rd.members[id]=roundMember{baseURL,gen}`（:59）并绑定 ticket（:60-64）。
- `internal/runner/round_lifecycle.go:70-79` `roundSeal`：只置 `rd.sealed=true`；**不检查 valid、不改 members**。
- `internal/runner/round_lifecycle.go:85-99` `roundEnd`：置 `rd.valid=false`（:91），若 `activeRound==rd` 则清引用（:93-97）。
- `internal/runner/coord.go:141-168`：`round.sealed/valid` 由 barrier 写锁保护，`isValid()` 读锁，`invalidate()` 独占置 `valid=false`。
- `internal/runner/coord.go:247-284` `commitIfRoundValid` 校验链：持 `sl.mu` → ① `sl.gen==gen && sl.attempt==attempt`（:253）→ 若票据未绑定退化为 `commitIfValid` 语义（:256-262）→ 持 `rd.barrier.RLock`（:264-265）→ ② `rd.id==tk.id && rd.valid`（:267）→ ③ `memberTicket(tk.sourceID)` 存在且 `baseURL/gen` 与 `tk.member` 相等（:271-273）→ ④ `m.gen==sl.gen`（:276）→ 才在同一 `sl.mu + barrier.RLock` 临界区执行 `fn` 至 COMMIT（:279-283）。读锁从最后检查覆盖到 COMMIT。
- `internal/runner/round_invalidate.go:41-67` `acquireRoundGuard` 按 slot（调用方已持）→ gate → barrier 顺序取锁；`:69-76` `commit()` 仅在持 barrier（成员）时置 `rd.valid=false`；`:78-90` `abort/release` 失败时只放锁、不改内存状态。
- `internal/runner/manage.go:44-87` `coordinateSource`：持 `sl.mu` → `fn()` 执行 Store 事务 → **仅当 `changed && err==nil`**（:66）才在同一 `sl.mu` 内 `sl.invalidateLocked()`（:75）并 `guard.commit()`（:77，barrier 写锁内置 `valid=false`）→ 解锁 → Forget → Changed。事务失败/无变更时 `guard.abort()`，零内存副作用。
- `internal/runner/runner.go:330-371`：tier3 在 baseline 之后 fanout 之前 `roundBegin`，`defer roundEnd`；fanout 完成后 consensus 之前 `roundSeal`；`:409-413` 阶段2 逐个 `commitAndFinish`。
- 冻结代码里"epoch 变化"=`sourceSlot.gen++`（内存），"Owner 丢失"=`invalidateLocked` 清 cancel/inflight/rerun，"Round 失效"=`guard.commit()` 或 `roundEnd()` 置 `valid=false`。三者由 `coordinateSource` 在 `sl.mu + barrier` 写锁内原子完成，线性化点是 **Store 事务 COMMIT 成功之后**。

### 关键区分（审查澄清）

**`sealed` 不是提交拒绝条件，`valid` 才是。**

- `roundSeal` 只封注册入口（round_lifecycle.go:56 在 `roundRegister` 内检查 sealed），`commitIfRoundValid` 全文不读 `sealed`（coord.go:263-278）。
- 因此任务书 T50"Round seal 后拒绝迟到提交"在冻结代码里的准确含义是：**seal 后未注册的任务不能补注册并取得提交权**；对已注册成员，seal 后仍可提交（这正是"首个有效结果胜出"的前提）。已注册成员的迟到提交由 `rd.valid=false`（失效/结束）拒绝。
- 若把 sealed 误当提交守卫，会错误禁止正常 Round 的 phase2 提交（runner.go:369-371 seal 后才 commit）。此语义必须在 G1 冻结文本里写清。

### 旧 Round 迟到结果被拒的两道独立门

1. **代次门**：`sl.gen != token.runGen` 或 `sl.attempt != token.attempt` → 拒绝（coord.go:253）。管理变更 COMMIT 后 `invalidateLocked` 已 `gen++`。
2. **Round 门**：`rd.id != tk.id` 或 `!rd.valid` → 拒绝（coord.go:267）；再叠加成员票据回验（:271-273）与 `m.gen==sl.gen`（:276）。`guard.commit()` 与 `roundEnd()` 都置 `valid=false`，且前者在 barrier 写锁内、后者在 barrier 写锁内，与提交的 `barrier.RLock` 严格排序，不存在"检查通过后在写入前被失效"的窗口（coord.go:245-246）。

### 任务书约束

- §6.6 L1399：G1 必须设计"结果提交与 Round seal 的排序"。
- §6.6 L1415-1427：R1-08/R2-09 提交语义拆分；Node 级提交每 Round 只能成功一次；禁止迟到结果覆盖已提交 Node 结果。
- §6.5 L1352：必须证明"Round 失效后不会出现迟到提交"。
- §6.8 L1493：旧 generation/attempt 的迟到结果不得写入；L1506：active Round 时"拒绝合并或先失效 Round，二者择一冻结"。
- §6.7 L1455/L1458：失效方与提交方有明确线性化顺序；锁超时不产生部分内存副作用。
- 验收 T50/T51（任务书 L2279-2280）：Round seal 后 / invalidate 后拒绝迟到提交。
- DEC004-DESIGN-RECORD.md:174：`sourceSlot.gen` 是**非持久化** node_gen，进程重启丢失；不得当作未来 Node generation。

### 设计建议（非既定结论）

1. 在 G1 冻结文本中把 `sealed` 与 `valid` 的职责分开写死：`sealed` 仅管注册，`valid` 管提交准入；把 T50 的断言写成"seal 后未注册者不得注册/提交，已注册者按 valid 门判定"。
2. 保留 `coordinateSource` 的"事务 COMMIT 成功后才做内存失效"顺序；任何绕过协调器的管理入口（见 §4 的 api/hosts.go）必须补齐同一顺序，否则 Round 迟到门形同虚设。
3. `roundEnd` 当前只置 `valid=false` 并清引用；建议明确"Round 对象不可复用、roundSeq 单调"作为不变量写入设计（冻结代码已满足 roundSeq++，但重启后重置属 DEC-005 范围）。

### 待裁决

1. 进程重启后 Round ID 序列从何恢复；跨进程是否需要全局 Round 身份（当前 `roundSeq` 是内存值，runner.go:80）。
2. active Round 期间管理操作的策略：拒绝合并 vs 先失效 Round（任务书 L1506 要求二选一冻结），冻结代码选的是"失效 Round"（manage.go:77 guard.commit()），需用户确认是否采纳为该冻结取值。

---

## 3. Node 单票：一个 Node 每 Round 一次有效结果，覆盖式注册（round_lifecycle.go:59）如何被结构约束保证

### 代码事实

- `internal/runner/round_lifecycle.go:59`：`rd.members[id] = roundMember{baseURL, gen}` —— map 赋值，**覆盖式**，`id` 相同时后者覆盖前者；代码里没有"若已存在则返回 false"的分支。
- `internal/runner/coord.go:67-82` `tryStartTicket`：同一 SourceID 的 `inflight` 单飞，第二个任务返回 `started=false`；`internal/runner/p0_1_pipeline.go:93-95` 见 `!started` 立即 `return pending{},false`，**根本不会走到 roundRegister**。
- `internal/runner/runner.go:352-366`：fanout 对 `selected` 中每个 Source 只起一个 goroutine、只调一次 `collectOneWithRound`；`tk` 在 goroutine 外构造（:353-356），每个 Source 一份。
- `internal/runner/p0_1_pipeline.go:100-112`：`roundRegister` 只在 `tk.rd != nil`（tier3 路径 B）时调用，且调用前再次持 `sl.mu`。
- `internal/runner/coord.go:247-284` `commitIfRoundValid` ③（:271-273）：提交时按 `tk.sourceID` 取当前 `rd.members[id]`，要求 `baseURL` 与 `gen` 都与 `tk.member` 精确相等。若 members[id] 被后来者覆盖，先注册者的 token 与最新成员不符 → 拒绝提交。
- `internal/runner/runner.go:375-403`：consensus 投票按 pending 逐 Source 收集，每 Source 最多一个 docker 票；`epochSnapshot()`（coord.go:289-293）只做逐 Source 局部过滤。
- `internal/runner/coord.go:135-139` `roundMember{model: baseURL string, gen uint64}` —— **没有 endpointID、endpointGen、origin** 字段。

### 结构约束推导（审查核心结论）

覆盖式 `roundRegister` 本身**不保证**单票；单票由三层结构共同保证：

1. **入口层单飞**：`tryStartTicket` 的 `inflight` 守卫使同一 SourceID 同时只有一个 started=true 的任务；第二个任务在 `collectOneWithRound:93` 被挡回，不产生第二次注册。
2. **调度层单实例**：`Run` 的 fanout 对每个 selected Node 只起一个 goroutine（runner.go:352-366），结构上不可能对同一 Node 并发两次 `roundRegister`。
3. **提交层回验**：即使 members[id] 因失效后重注册而被覆盖，旧 token 的 `{baseURL,gen}` 与当前 members[id] 不符 → `commitIfRoundValid` ③ 拒绝（coord.go:271-273）。即"覆盖"会使旧票失效，而不是让旧票复得提交权。

**限制**：这是"一个 **Source** 每 Round 一次注册 + 一次提交"的保证，还不是任务书设计的"Node 成员 + Endpoint 票据"模型：冻结代码里 Source 直接充当 Node，roundMember 无 Endpoint 维度，因此无法表达"同 Node 多 Endpoint 竞争、失败切换后只更新票据 endpoint 维度而不二次注册"（任务书 §6.5 R2.1-02 / L1369-1376）。

### 任务书约束

- §6.6 L1382-1390：候选成员以 Logical Node 为单位；每轮最多一个共识成员；多 Endpoint 不增加分母、不作为多票；Endpoint 选择失败/重试不得制造额外成员。
- §6.5 L1355 R1-05 冻结：Round 成员以 Node 为唯一键，每 Node 每轮最多一次；Endpoint 选择信息属于任务票据，不扩大成员数量。
- §6.5 L1357-1366 R2-10：第二次注册必须返回 `false`；Node 成员不变时只更新票据 endpoint 维度；本轮已 seal 时注册返回 false。
- §6.5 L1369-1376 R2.1-02：必须给出"每 Node 每 Round 最多一次 roundRegister + 首 Endpoint 失败可切换 + 旧 Endpoint 迟到结果不能提交 + Node 单票"的具体时序。
- §6.6 L1406：一 Node 一票，不因去重之外的 append 放大分母。
- DEC004-DESIGN-RECORD.md:176 已指出："round_lifecycle.go:59 是覆盖式注册，非重复拒绝机制；任务书'一 Node 一 Round 成员'必须由注册与提交流程共同保证为结构约束" —— 本报告 §3 的三层推导正是对该要求的回应。
- DEC004-DESIGN-RECORD.md:217：Endpoint 切换不得再次注册同一 Node 的 Round 成员；只能更新票据 Endpoint 身份。

### 设计建议（非既定结论）

1. 把"单票"从"单飞副作用"提升为**显式结构不变量**：在 Node 级协调对象上维护"本 Round 已注册成员"状态，`roundRegister` 对同 Node 第二次调用显式返回 false（任务书 R2-10），而不是依赖 slot 单飞间接保证。
2. 把 `roundMember`/`roundTicket` 扩展出 endpointID、endpointGen、origin 维度（任务书 §6.5 候选字段）；Endpoint 切换走"重绑票据"路径，禁止二次 `roundRegister`，使"覆盖式注册"在 G1 语义下不再发生。
3. 成员集合的冻结点在 `roundSeal`（runner.go:369-371），建议明确"seal 后 members 只读"作为提交前置断言；当前靠 `roundRegister` 的 sealed 检查（round_lifecycle.go:56）实现，需在契约层写明。

### 待裁决

1. 并发模型 M1/M2/M3 的选择（任务书 §6.2 L1254-1262：M3 是候选偏好非默认结论，未证明前不得采用）；它决定 `inflight` 放 Node 还是 Endpoint、attempt 归属。
2. 同 Node 多 Endpoint 时"首个有效结果胜出"的选取规则与切换时序（§6.6 L1394-1400 / §6.5 L1369-1376），冻结代码无对应实现，须用户冻结。

---

## 4. Endpoint 票据切换 / 删除 / 重建后旧任务不能复得提交权（DEC-009 + relation_instance_id）

### 代码事实

- `internal/runner/coord.go:177-185` `roundTicket` 字段：`rd / id / sourceID / member{baseURL,gen} / bound`。**无 endpointID、endpointGen、origin、relation_instance_id**，`id` 是 Round ID 而非 Endpoint 身份。
- `internal/runner/p0_1_engine.go:62-72` `probeRunToken`：`sourceID/runGen/attempt/baseURL/gens/hasGens/tier/round`。同样无 Endpoint/关系维度。
- `internal/runner/p0_1_pipeline.go:234-242` `HubCommit` 由 token 快照构造：`BaseURLSnapshot=token.baseURL`，`Gens=token.gens`（探测起点策略快照，不重读 cur）。
- `internal/store/hubcommit.go:126-155`：事务内重读 Source 权威状态；`archived`（:137-140）、`enabled=0`（:143-147）、`cur.BaseURL != in.BaseURLSnapshot`（:152-155）均整笔拒绝。
- `internal/store/hubcommit.go:332-335` `snapshotMismatch`（:343-350）：policy_gen 快照不符 → `CapUnknown`，不采用探测结果。
- `internal/runner/manage.go:89-112` `ChangeEndpoint`：`coordinateSource(id,true,false,false,...)` → Store 事务成功后 `invalidateLocked()` + `guard.commit()`（valid=false）；地址未变化时无副作用。
- `internal/api/hosts.go:88 / 115 / 145`：Host 增/删/启停 API **直接调用** `s.st.AddSourceHost / RemoveSourceHost / SetSourceHostEnabled`，其后 `:96 / 123 / 153` 仅 `s.eng.Changed()`（缓存失效）——不增 `sourceSlot.gen`、不使 Round 失效、不走 `coordinateSource`。DEC004-DESIGN-RECORD.md:175 已记录此事实。
- `internal/store/schema/canonical.sql:305-310`：`registry_host_gen(host PRIMARY KEY, gen DEFAULT 0)`；全 Schema 无 `relation_instance_id`、无 endpoint 代次列。
- `internal/store/probe_retry.go:129-149`：Retry UPDATE 谓词含 `gen=?`、`registry_host_gen.gen=?` 等，但无 policy_gen/digest/endpoint/relation/attempt。

### 三类场景的当前防护力（严格区分"已具备"与"缺失"）

| 场景 | 冻结代码的拒绝路径 | 是否闭合 |
| --- | --- | --- |
| Endpoint 改址（ChangeEndpoint） | BaseURL 快照守卫（hubcommit.go:152）+ `gen++` 使旧 token 失配 + Round `valid=false` | **进程内闭合；跨重启不闭合**（gen 内存值） |
| Endpoint 删除（DeleteSource） | `gen++` + Round 失效 + Store 侧 `source_unavailable`（hubcommit.go:129-132） | **进程内闭合；跨重启不闭合** |
| 删除后重建同一 ID/Origin | 无持久化关系身份；若新进程 gen 复位、BaseURL 相同，旧票据可重新匹配 → **ABA 未闭合** | **不闭合** |

**结论**：冻结代码能挡"改址/删除"的即时迟到提交，但**不能**证明"删除后重建旧任务不复发提交权"。任务书 §6.5 L1351、§6.4 L1312、G 裁决 T3（G-DESIGN-RECORD.md:83）、DEC004 补充裁决 B（DEC004-DESIGN-RECORD.md:211-215）要求的 `relation_instance_id` 在冻结 Schema 与票据中均不存在；这是**设计缺口，不是实现细节**。

DEC-009 语义（改址=旧 Endpoint 退役 + 终值 endpoint_gen + 新 Endpoint ID）在当前代码里只能用 BaseURL 快照近似，无法用 endpointID 精确拒绝"被退役 Endpoint 的迟到结果"。

### 任务书约束

- §6.5 L1346-1353：票据不可被旧 Endpoint 任务复用、不能跨 Node、Endpoint/Node 变更可精确拒绝旧任务、Endpoint 删除后不得迟到写入。
- §6.4 L1307/1312：删除 Endpoint 是否取消网络探测；删除后重新添加相同 Origin 是否用新 Endpoint ID/generation。
- §6.4 L1316-1323 双层代次不可互替：只检查 Node gen 会放行被删除/改址 Endpoint 的迟到结果；提交时须同时验证 Node 身份+gen 与 Endpoint 身份+gen，约束点落在 `commitIfRoundValid`。
- DEC-009（经 DEC004-DESIGN-RECORD.md:35/103/215 转述）：改址=旧 Endpoint 退役（终态、ID 不复用）+ 新 Endpoint ID，node_gen 不变；退役不得原地恢复。
- G-DESIGN-RECORD.md:9-10 / :31-37：活动关系须有唯一、DB 生成、单调递增、不可复用的 `relation_instance_id`（AUTOINCREMENT），票据的 `relation_gen` 取其值；不进 Recovery UPSERT 冲突键。
- G-DESIGN-RECORD.md:64：Commit/Retry 在同一 BEGIN IMMEDIATE 内验证 Node 身份+node_gen、Endpoint 身份/状态+endpoint_gen、完整 BaseURL、规范化 Origin、当前活动关系 relation_instance_id、Realm policy snapshot、Credential gen+digest、当前有效 attempt。
- DEC004-DESIGN-RECORD.md:123：Ticket 必须含 node_id/endpoint_id/node_gen/endpoint_gen/BaseURL/Origin/Host/scope/relation_gen/credential_gen+digest/Policy 快照/Runner epoch+attempt（语义契约，不强制 Go 字段名）。
- 验收 T45/T47（任务书 L2274/2276）：Endpoint 删除后迟到结果拒绝写入；Endpoint 修改后旧 Origin 结果拒绝写入。

### 设计建议（非既定结论）

1. 票据身份必须补 endpointID/endpointGen/origin/relation_instance_id；提交守卫在 `commitIfRoundValid` 的同一线性化临界区内同时校验这些维度，缺一拒绝。
2. `relation_instance_id` 的载体必须跨删除存活、重建产生**不同新值**、与关系状态变更同事务原子、不被 FK CASCADE 抹掉；禁止用 `policy_gen=1`（删建复位）或随关系行删除消失的墓碑充当（DEC004-DESIGN-RECORD.md:212/214）。
3. 把 `api/hosts.go:88/115/145` 三条直写 Store 的管理路径并入统一协调入口（或在其事务内持久化 gen 并触发 Round 失效），否则 DB 状态变了、内存 gen 未变，Round 迟到门失效。
4. 把"删除未重建 / 删除后重建 / 迟到提交 / 迟到重试写回"拆成四个独立验收场景，当前冻结代码只能覆盖其中一部分（见上表）。

### 待裁决

1. `relation_instance_id` 的物理载体、初值、递增规则、删除重建语义（G 已冻结"独立关系实例身份"要求，但载体实现归 DEC-003/DEC-004 后续层；本审查不预选）。
2. 删除后重建是否允许复用 Endpoint ID（DEC-009 已裁决"ID 不复用"，需在 G1 设计中落为提交守卫断言）。
3. 管理 API 直写 Store 的路径是否纳入 DEC-005 协调边界（涉及 api 层改动授权，本轮不决）。

---

## 5. Retry 不得绕过 epoch / Node-Endpoint gen / 关系守卫

### 代码事实

- `internal/store/probe_retry.go:74-165` `ScheduleHostProbeRetryClassified`：`BEGIN IMMEDIATE`（:94）→ SELECT `retry_failures,next_probe_at`（:107-110）→ `next>r.At` 则 `cas_lost`（:117）→ UPDATE（:129-149）谓词为：
  - `gen=?`（`rec.gen`，:133）
  - `next_probe_at<=?`（:134）
  - `state<>'hard-excluded'`（:135）
  - `EXISTS(registry_host_gen g WHERE g.host=? AND g.gen=?)`（:136-137）
  - `EXISTS(sources src WHERE src.id=? AND enabled=1 AND status<>'archived')`（:138-140）
  - `EXISTS(source_host_caps c WHERE c.source_id=? AND c.host=? AND c.enabled=1)`（:141-142）
  - 参数 `r.Gen` 同时用于 `rec.gen` 与 `registry_host_gen.gen`（:145/:147）。
- `internal/store/probe_retry.go:79-82`：分类 SELECT 与 UPDATE 在同一 `BEGIN IMMEDIATE` 内，只读不改；`:167-196` `classifyRetryReject` 按同一组条件判因（`rowGen != r.Gen || hostGen != r.Gen` → gen_mismatch，:189）。
- `internal/runner/hostprobe.go:558-567` `scheduleRetry(j, snap.Generation, why)`：`Gen` 来自本次执行起点的 credential 快照代次；`:520-533` 写回失败/`:545-548` stale snapshot 分支均调用它。
- **谓词缺失项**（逐个核对冻结 SQL）：无 `policy_gen`、无 credential digest、无 endpointID/endpointGen、无 relation_instance_id、无 attempt/epoch、无 BaseURL 快照。
- `internal/store/schema/canonical.sql:69`：`policy_gen INTEGER NOT NULL DEFAULT 1`（删建复位，DEC004-DESIGN-RECORD.md:212 已证明不能承担关系 ABA）。
- `internal/runner/coord.go:247-284` `commitIfRoundValid` 的守卫集合与 Retry 的守卫集合**完全不同**，两者不共享线性化点。

### 结论（严格分层）

1. **已具备**：Retry 写回在自己的 `BEGIN IMMEDIATE` 内做"读—比较—写"线性化，携带 Host 凭据代次（`registry_host_gen.gen`）与 recovery 行代次；能满足"普通删除/代次变化后旧 Retry 不写回"。
2. **未具备**：G/DEC-004 要求的完整守卫集合未落地 —— 缺 policy_gen 快照、credential digest、endpoint/relation 身份、attempt/epoch。因此"Retry 不得绕过 epoch/Node-Endpoint gen/关系守卫"在当前冻结代码里**只是部分满足**。DEC004-DESIGN-RECORD.md:17 记录的"旧 Retry 无 policy_gen 校验"与冻结 SQL 一致。
3. **代次命名澄清（避免虚构"双层代次"）**：`rec.gen` 与 `registry_host_gen.gen` 虽是两个变量，但冻结代码都用同一个 `r.Gen`（来自 `snap.Generation`，即 Host 凭据代次），两者**不是**独立的"recovery 代次 + Node 代次"。不能据字段名把它描述为"双代次守卫"；按 skill 约定须追赋值点后再命名。
4. 任务书 §6.6 L1415-1427 只定义"Node 级提交"与"Endpoint 诊断提交"两条 Round 内路径；Retry 属 Host Recovery 写路径，不能复用 Node 提交守卫（DEC004-DESIGN-RECORD.md:207 明确），必须独立定义。

### 任务书约束

- §6.5 L1353 / §6.6 L1427：迟到结果不得覆盖已提交记录；Endpoint 诊断须有独立守卫。
- §6.8 L1493：旧 generation/attempt 的迟到结果不得写入（适用于所有写入口，含 Retry）。
- DEC004-DESIGN-RECORD.md:203：每一种持久化写入，都必须在自己的数据库写入线性化事务中检查完整身份与版本守卫；不得把 Node 级 Round 结果、Endpoint 诊断、Host Recovery Retry 混成一个通用 Commit。
- DEC004-DESIGN-RECORD.md:206-207：Endpoint 诊断提交须独立守卫；Host Recovery Retry 按 G/DEC-004 关系实例与执行所有权守卫校验，不得复用 Node 级 Round 提交守卫。
- G-DESIGN-RECORD.md:64：Commit 与 Retry 用**同一套完整守卫**，且在实际写入的 BEGIN IMMEDIATE 内验证（含 relation_instance_id、policy snapshot、credential gen+digest、当前有效 attempt）。
- G 验收 T4（G-DESIGN-RECORD.md:83）：旧 Retry 不改新 Recovery。
- mirror-lens-unattended-governance skill：迟到任务写回要同时覆盖正常提交口和 Retry 写回口，逐个核对守卫集合；"读取守卫—比较—写入"须在同一事务线性化边界内。

### 设计建议（非既定结论）

1. 为 Retry 定义独立的完整守卫集合：在现有 `BEGIN IMMEDIATE` 中补 policy_gen 快照比较、credential digest、endpointID/endpointGen、当前活动 relation_instance_id、attempt/epoch；任何一项不符整笔拒绝、不写退避字段。
2. 明确区分 `rec.gen` 与 `registry_host_gen.gen` 的语义来源；若目标模型需要独立 recovery 代次与 Host 凭据代次，应显式拆成两个快照字段，不得继续共用一个 `r.Gen` 却称"双守卫"。
3. 把 Retry 的"拒绝原因分类"扩展覆盖新增守卫，保持分类与谓词一一对应（现有 `classifyRetryReject` 的设计方向可延续）。

### 待裁决

1. Retry 写回是否需要持久化 epoch/fencing（归 DEC-005），以及它与 Node 级 Round 提交 fencing 是否共用同一执行所有权身份。
2. relation_instance_id 进入 Retry 谓词后，Recovery UPSERT 冲突键是否保持不变（G 已冻结 `(endpoint_id,family,scope)` 不加入 relation_instance_id，需在设计中重申）。

---

## 6. 四类进程级故障的开放问题

> 本节按用户列出的四类故障逐项列"代码事实 / 任务书约束 / 设计建议 / 待裁决"。冻结代码注释已明示单实例假设（coord.go:16），以下开放问题均需 DEC-005 裁决，本审查不预选方案。

### 6.1 强制退出（SIGKILL / 进程崩溃）

- **代码事实**：`sourceSlot.gen/attempt/inflight/rerun/cancel`（coord.go:19-27）与 `roundGate/activeRound/roundSeq`（runner.go:78-80）全为进程内存，重启即复位。正常关闭路径 `Engine.Close()`（p0_1_engine.go:43-60）走三态 Running→Closing→Closed、`lifecycleCancel()` + `activeRuns.Wait()` + `closeDone`；SIGKILL 不触发该路径。Round barrier 与 members 随进程消失。
- **任务书约束**：§9.3.1 / L1886 的进程级恢复只覆盖**迁移事务**（T119），未给 Runner 进程崩溃后的 fencing 规则；G-DESIGN-RECORD.md:97/100 要求持久化 Runner epoch/fencing 拒绝进程重启前的任务、新进程接管后旧 goroutine 不得提交。
- **设计建议**：DEC-005 必须定义"进程启动时原子取得新执行所有权"的持久化协议，使重启后旧票据（任意残留 goroutine）在 DB 提交守卫处被拒，而非依赖内存 gen 复位。
- **待裁决**：持久化 epoch 的载体与递增规则；是否单活实例独占；崩溃后未完成事务的票据是否允许被新实例接管。

### 6.2 超时（网络超时 / 锁超时 / 切换超时）

- **代码事实**：网络层 `context.WithTimeout(e.lifecycleCtx, e.opt.Timeout)`（p0_1_pipeline.go:126），`setCancelWithTicket`（coord.go:194-203）票据不符时立即调用 `c()`。管理锁 `roundGuardDeadline=5s`（manage.go:20），`tryLockSlot`/`tryLockUntil` 超时返回 false；`roundGuard.abort()`（round_invalidate.go:78-90）只放锁、不改内存。coord.go:13 明确"`context.CancelFunc` 只用于取消网络探测阶段，不作为写入准入机制"。
- **任务书约束**：§6.7 L1458 锁超时不产生部分内存副作用（冻结代码已满足）；L440 要求"Round 超时与切换超时协调"；§6.6 L1399 结果提交与 seal 排序；§6.2 L1268 配额"取消不等于释放"。
- **设计建议**：把三类超时（网络、锁、Round/切换）的时钟与失效动作分开冻结；明确"超时本身不改变 gen/valid，只通过既有守卫拒绝迟到写入"，避免把 cancel 当准入机制。
- **待裁决**：Round 超时后参与集合是否冻结、缺席/超时/失败票是否计入分母（任务书 §6.6 L1408 要求逐项冻结，冻结代码无对应规则）。

### 6.3 旧进程迟到提交

- **代码事实**：进程内由 `commitIfRoundValid` ①② 与 Round valid 门拒绝（coord.go:247-284）；但 api/hosts.go:88/115/145 直写 Store 绕过 `invalidateLocked`，内存 gen 不增；跨进程无共享 fencing，且 gen 重启复位。
- **任务书约束**：§6.5 L1346-1352（票据不可复用、删除后无迟到写入）；§6.8 L1493；G §12.1（新进程接管后旧 goroutine 不得提交，持久化 epoch 与 relation_gen 双守卫正交不可互替）。
- **设计建议**：提交口必须在 DB 事务内验证持久化执行所有权，不能只靠内存 slot；把所有管理写入口纳入同一失效链。
- **待裁决**：旧进程的 in-flight 任务在接管时是"立即失效"还是"等待自然结束"，以及所有权移交的原子点。

### 6.4 双进程重叠（两个合法实例同时运行）

- **代码事实**：coord.go:16 明示"单实例部署假设：内存代次只保证单进程内顺序"。两进程各有独立 `roundSeq=0` 起点、`activeRound`、`members`；DB 侧只有 BaseURL/policy_gen/状态守卫，无 epoch 守卫 → 两进程可各自 Begin Round、各自注册、各自通过 `commitIfRoundValid`（因为各自内存 gen 都匹配自己的 token），并都向同一 DB 提交。冻结代码**没有任何跨进程互斥、租约或 fencing**。
- **任务书约束**：G-DESIGN-RECORD.md:98-101 明确禁止"每个进程启动时递增同一个全局 epoch"（会误废止先启动实例的有效任务），并要求 DEC-005 先裁决单活/多活/主备模型；DEC004-DESIGN-RECORD.md:147 DEC-004 不自定义第二套 epoch、不预选运行模型。
- **设计建议**：运行模型裁决前，不实现任何跨进程 fencing；裁决后在票据中携带实例身份 + 所有权代次，提交时由 DB 验证"当前实例仍有有效写入权"，与 relation_instance_id 双守卫并存。
- **待裁决**：单活 / 多实例 / 主备三选一（G-DESIGN-RECORD.md:99）；若多活，"同 Node 一票"如何跨实例汇总（当前 members 是进程内 map，无 DB 表示）。

---

## 7. 汇总：§6.6（L1415-1429）逐条映射

| §6.6 条款 | 冻结代码对应 | 覆盖状态 | 主要缺口 / 归属 |
| --- | --- | --- | --- |
| L1415-1421 提交语义拆分（Node 级 vs Endpoint 诊断） | `commitWithToken` 三个写点（p0_1_pipeline.go:187-251）；`HubCommit` 单事务（hubcommit.go:104-258） | 部分 | 只有一套 Node 级提交路径；无独立 Endpoint 诊断守卫与 Endpoint 身份维度（§3/§4） |
| L1424 Node 级提交每 Round 一次、线性化点 `(roundID,nodeID,nodeGen,endpointID,endpointGen,attempt)` | `commitIfRoundValid`（coord.go:247-284）持 `sl.mu + barrier.RLock`，校验 gen/attempt/rd.id/valid/成员票据/m.gen | 部分 | 有 roundID/sourceID/gen/attempt/baseURL；**缺 endpointID/endpointGen/relation**（coord.go:177-185） |
| L1425 Endpoint 诊断可多写、禁止覆盖 Node 结果/写成健康 | 无独立 Endpoint 诊断提交路径 | 未覆盖 | 待 G1 冻结；不得把 `commitWithToken` 当通用提交口（DEC004:203-207） |
| L1427 一 Endpoint 取得提交权后另一 Endpoint 迟到结果不能重复投票/覆盖 | `tryStartTicket` 单飞 + `commitIfRoundValid` 成员回验（coord.go:271-273） | 部分 | 无 Endpoint 维度，无法按 Endpoint 判定"迟到"（§3） |
| L1422-1423 两条路径的票据传递 | `probeRunToken.round`（p0_1_engine.go:71）+ `roundTicket`（coord.go:179-185） | 部分 | roundTicket 缺 §6.5 候选字段与 A/G 完整守卫（§4） |
| L1406 一 Node 一票、不放大分母 | fanout 单 goroutine（runner.go:352-366）+ consensus 逐 Source 收集（:375-403） | 部分 | 靠单飞间接保证，非显式结构不变量（§3） |
| L1399 结果提交与 seal 排序 | fanout Wait → roundSeal → consensus → commit（runner.go:367-413） | 已具备 | 需在契约中明确 sealed≠提交守卫（§2） |
| L1408 缺席/超时/失败/无效票口径 | `consensus` 空票规则（任务书冻结现状），无分类口径 | 未覆盖 | 属 §6.6 R2.3-17 冻结清单，本审查不裁决 |

---

## 8. 只读声明与交付边界

- 本轮未修改生产代码、测试、Schema、数据库或迁移脚本；冻结 worktree `/opt/data/cache/scratch/3.5.27-review/dec5-c` 的 `internal/`、`cmd/` 相对基线零差异。
- 未改 `decision-register.md`、DEC/G1 执行状态文件；所有 DEC 状态保持原样，本报告不构成批准或实现授权。
- 未提交、未推送、未读其它 Agent 报告；仅写本文件 `DEC005-DESIGN-C.md`。
- 本报告所有"代码事实"均可用 `git show 7a3985ca:<path>` 复核；所有"设计建议"为审查方技术判断，所有"待裁决"须交项目所有者逐项定案。
