# DEC5-A：Runner epoch 与执行所有权代次的生命周期语义（设计审查，非批准）

> 层级：任务书（1f72046f/blob 317d566b）> G 设计记录 §12.1 > DEC-004 附录 A5/B1-1 > 本报告。本报告只整理冻结代码事实与待裁决语义，不构成 DEC-005 批准、不解除 G1-5 阻断、不授权实现、不替代任务书。
> 冻结基线：`7a3985cae60f6a3ff9374d0ddcc32224c007e88a`（detached worktree，独立只读）。所有行号均回该基线 `git show` 复核。
> 依据类型标注：`【代码事实 file:line】` / `【设计建议】` / `【待裁决】` / `【任务书约束 §X】`（§X 指 1f72046f/blob 317d566b）/ `【G 记录 §X】`（`_inputs/G-DESIGN-RECORD.md`）/ `【DEC-004 记录 §X】`（`_inputs/DEC004-DESIGN-RECORD.md`）。

---

## 0. 术语界定（先把四个容易混淆的"代次/epoch"分开）

本轮审查对象 **DEC-005 Runner epoch / 执行所有权代次** 在冻结代码里 **不存在持久化实现**。冻结代码里有四个不同概念，不能混为一个：

| 概念 | 冻结代码位置 | 语义 | 存活性 |
|---|---|---|---|
| `sourceSlot.gen` | `coord.go:21` | 运行代次，管理变更成功提交后 +1 | 进程内 |
| `sourceSlot.attempt` | `coord.go:22` | 任务实例身份，每次 tryStart +1，用于 finish ABA | 进程内 |
| cache `epoch` | `main.go:300/329/332` | Registry **缓存命名空间**（`InitCacheEpoch`），与执行所有权无关 | 持久化（meta） |
| 本轮 DEC-005 的 Runner epoch/fencing | 冻结代码无 | 执行者身份/所有权代次 | 待设计 |

- 【代码事实 coord.go:8-16】文件头明确写"单实例部署假设：内存代次只保证单进程内顺序"——这是冻结基线自带的边界，不是已实现的多实例 fencing。
- 【代码事实 coord.go:22】`attempt` 注释自述"与 gen 正交"，即 attempt 是任务实例维度，不是所有权代次。
- 【代码事实 main.go:326-337】缓存 epoch 由 `st.InitCacheEpoch()` 在启动时取回/一次性切换，只用于键空间不可达；把它当 Runner fencing 会用错语义。
- 【DEC-004 记录 B1-1】主控已确认 `sourceSlot.gen` 非持久化 node_gen、进程重启丢失、attempt 与 gen 正交，不得将现有 slot generation 视作未来 Node generation。
- 【设计建议】本文下文"epoch"专指 DEC-005 的执行所有权代次；引用 `sourceSlot.gen/attempt` 时保留原名，绝不互指。

---

## 1. 当前哪些状态是进程内、重启或双进程重叠时会丢失什么

### 1.1 纯进程内状态（重启即归零/重建）

**Runner 协调层：**
- 【代码事实 coord.go:19-27】`sourceSlot` 的 `mu/gen/attempt/inflight/rerun/rerunTier/cancel` 全部是内存字段；`gen`、`attempt` 无落库路径。
- 【代码事实 coord.go:30-48】`sourceSlots.get(id)` 不存在时 `sl = &sourceSlot{}` 懒创建，零值即 `gen=0/attempt=0`。重启后第一个任务的票据是 `(gen=0, attempt=1)`，**与旧进程某次任务的票据可能完全相同**——这是 ABA 的直接来源。
- 【代码事实 coord.go:99-118】`invalidate()`/`invalidateLocked()` 只在内存里 `sl.gen++`、`cancel()`、`inflight=false`、`rerun=false`，不写库。
- 【代码事实 coord.go:194-220】`setCancelWithTicket`/`finishWithTicket` 的 `(gen, attempt)` 校验全部针对同一个内存 `sourceSlot` 实例。

**Round 层：**
- 【代码事实 runner.go:78-80】`roundGate`/`activeRound`/`roundSeq` 是 Engine 内存字段；`roundSeq` 重启从 0 开始，双进程各自从 1 发 Round ID，会碰撞。
- 【代码事实 coord.go:147-155】`round` 的 `id/candidates/ruleVersion/members/barrier/sealed/valid` 全在内存。
- 【代码事实 coord.go:179-185、p0_1_engine.go:71】`roundTicket` 与 `probeRunToken` 注释均"不落 Schema"，是进程内票据。

**Engine 生命周期层：**
- 【代码事实 runner.go:66-69】`mu/inflight/queued/lastRun` 内存。
- 【代码事实 runner.go:82-91】`lifecycleCtx/lifecycleCancel/state/closeDone/activeRuns` 由 `New()`（runner.go:132-144）用 `context.Background()` 重建，`state=engineRunning`。
- 【代码事实 p0_1_engine.go:16-39】`lease`/`acquireLease`/`release` 只做内存 `activeRuns.Add(1)/Done()`，`Closing/Closed` 拒绝新租约。
- 【代码事实 p0_1_engine.go:43-60】`Close()` 是唯一生命周期终止入口：`Running→Closing`，`lifecycleCancel()`，`activeRuns.Wait()`，`→Closed`，`close(closeDone)`。**注意 main.go 的退出路径（main.go:686-690）只 `srv.Shutdown`，未调用 `eng.Close()`**；Runner 的收敛靠 `Loop(ctx)` 观察 `ctx.Done()`（runner.go:681），不靠 Engine 三态。
- 【代码事实 hostprobe.go:97-112】`HostProbeRunner` 的 `state/guardTok/probeState.running` 也是进程内互斥标记，注释自述"只是进程内的执行互斥标记"，调度时间/失败计数在 `registry_host_recovery`。

### 1.2 重启丢失的具体后果

- 【代码事实 coord.go:67-82 + 39-48】重启后新进程不知道旧进程曾有在途任务；旧票据随进程消失，但**旧进程 kill 前已提交的部分 DB 写入不会被回滚**（`commitWithToken` 的 AddCheck/TouchProbe/CommitHubProbe 是三个写点，见 §1.4）。新进程无法从 DB 判断"这些写入属于哪个执行者代次"。
- 【代码事实 runner.go:666-673】`Loop` 启动后 2 秒无条件 `Run(2)`/`Run(3)`，重启即产生新一轮；无"接管前先确认旧所有权已废止"的 DB 步骤。
- 【设计建议】重启丢失的核心不是"内存变量归零"本身，而是 **"执行者身份不可从 DB 重建"**：任何跨进程迟到写入（旧进程 goroutine 未死、或旧进程已写了一半）都没有一个持久化的"执行者代次"可供比对。

### 1.3 双进程重叠时的缺口

- 【代码事实 dblock.go:25-54、main.go:216-220】冻结基线有数据目录 `flock`（`.mirror-lens.lock`，`LOCK_EX|LOCK_NB`，进程退出/OS 解锁自动释放），它阻止同一数据目录上的两个进程，但**不提供数据库内可校验的 epoch**，也不覆盖跨数据目录/共享同一 DB 的部署。
- 【代码事实 coord.go:8-16】"单实例部署假设"明确内存代次只保证单进程内顺序；两个 Engine 各有独立 `slots`/`roundSeq`/`activeRound`，彼此不可见。
- 【待裁决】若采用多实例/主备模型（G §12.1 要求 DEC-005 先裁决运行模型），当前代码没有任何跨进程写入权校验；两实例都会用各自的 `gen=0/attempt=1` 票据提交，Round ID 也可能重复。
- 【G 记录 §12.1】"新进程接管后旧进程未退出的 goroutine 不得提交"——这条在冻结代码里无实现支撑，只能靠持久化 fencing。

### 1.4 写入线性化点现状（决定 fencing 必须挂在哪里）

- 【代码事实 p0_1_pipeline.go:191-251】`commitWithToken` 三个写点分离：① `AddCheck`（独立 SQL，:211）② `TouchProbe`（独立 SQL，:231）③ `CommitHubProbe`（自身单事务，:246）。只有 ③ 开 `BEGIN IMMEDIATE`。
- 【代码事实 coord.go:247-284】当前唯一写准入是 `commitIfRoundValid`：持 `sl.mu` → 校验 `sl.gen==gen && sl.attempt==attempt`（:253）→ Round 身份/有效/成员票据/baseURL/gen（:267-277）→ 在同一持锁区间执行 `fn` 至 COMMIT。这是**进程内线性化**，不是 DB 线性化。
- 【DEC-004 记录 B1-5/B3】主控已确认"不得仅凭外围持 `sl.mu` 宣称数据库层全原子"，并要求按任务书两条提交路径（Node 级结果 / Endpoint 诊断 / Host Retry）分别在自己的 DB 事务内做完整守卫。
- 【设计建议】真正的 fencing 检查必须下沉到**实际写事务**内，不能复用 `sl.mu` 作为所有权线性化点。

---

## 2. Runner epoch 的启动 / 重启 / 崩溃恢复 / 所有权接管各需要什么代次语义

### 2.1 启动（首次）
- 【G 记录 §2:11】"进程启动必须撤销旧 attempt 所有权；此项依赖 DEC-005，不能声称由 relation_gen 单独解决。"
- 【设计建议】启动应在一个 DB 写事务内**原子取得执行所有权**：递增/初始化持久化 epoch、登记 owner 身份与租约状态、`COMMIT` 成功后才启动 `Loop`/派发任务。新进程的**进程内 `sourceSlot.gen` 初值必须取自该持久化 epoch**（而非当前 `&sourceSlot{}` 的 0），否则内存守卫与 DB 守卫口径不一致。
- 【设计建议】票据只能在所有权事务提交后派发（与 G §8 "关系实例 ID 只能在创建事务成功提交后发布"同构）；提交前不得产生任何带新 epoch 的可执行任务。
- 【待裁决】owner 身份是进程级单例还是每实例可多 owner（单活/多活/主备），见 §3、§5。

### 2.2 重启（正常重启 / 服务先停后起）
- 【代码事实 runner.go:132-144】当前 `New()` 无 epoch 入参，重启即全新内存态。
- 【设计建议】重启必须产生**严格大于**旧 epoch 的新值，使旧进程遗留的任何票据 `(old_epoch, *)` 在 DB 守卫处失败。关键不变量：**epoch 跨重启单调、不可回退、不可复用**；`attempt` 可在新 epoch 内重新从 1 计，但 `(epoch, attempt)` 二元组必须在进程历史中唯一。
- 【设计建议】重启不应改变 Node/Endpoint/关系身份（那些由 DEC-004/G 守卫）；只换执行者代次。

### 2.3 崩溃恢复（kill -9 / 事务中途终止）
- 【任务书约束 §9.3.1】进程级恢复要求以 DB 内 `schema_meta` 为准识别已提交版本，不重复迁移、不误判（任务书 :1888/T119 :2249）。该范式可推广到执行所有权：**以 DB 中持久化的 epoch/owner 记录为唯一事实源**。
- 【设计建议】崩溃恢复三步：(a) DB 事务的原子性保证半写回滚；(b) 重启后在新所有权事务中取新 epoch，使死进程在途票据自动失效；(c) 不依赖"旧进程已被杀"的外部证据——即使旧进程还活着，只要新 owner 的 epoch 已提交，旧票据在 DB 守卫处必失败。
- 【待裁决】崩溃发生在"epoch 已提交、任务尚未派发"窗口时是否需要补偿扫描；与 G §12.3 "关系缺失是失效而非普通失败、只在管理事务提交后重新读取" 对齐后定。
- 【代码事实 p0_1_pipeline.go:150-152】`commitAndFinish` 用 `e.lifecycleCtx.Err()` 放弃关闭期提交——这是内存信号，崩溃时不可靠，不能替代持久化 epoch 守卫。

### 2.4 所有权接管（handover / 单活切换 / 主备升主）
- 【G 记录 §12.1】DEC-005 必须先裁决运行模型：单活实例（DB 可验证独占所有权，启动时原子取得新 fencing epoch）；多实例（每实例独立身份、租约或所有权代次，提交时验证当前实例仍有有效写入权）；主备切换（新主取得更高 fencing token，旧主提交被 DB 守卫拒绝）。
- 【设计建议】三种模型共同的最小语义：**接管 = 一个 DB 线性化事件**，不是本地计数器自增。接管成功后，旧 owner 的后续写入必须在提交时因 `(票据 epoch != 当前有效 epoch)` 或 `(owner 租约失效)` 被拒绝；旧 owner 的 goroutine 可以仍在运行，但**不能再改库**。
- 【设计建议】接管不得依赖 `cancel()`（coord.go:111-113）或 `context.CancelFunc` 作为写入准入——任务书 §6.4 :1314 明确"不得只依赖 context.CancelFunc 作为写入准入机制"。
- 【待裁决】接管时是否同步 bump Node/Endpoint gen：**不应**（§5 正交）；接管只影响执行者维度。

### 2.5 与 attempt 的关系
- 【代码事实 coord.go:80-81、p0_1_engine.go:104】`attempt` 每次 `tryStartTicket` 递增，供 `finishWithTicket` 做 ABA（旧 finish 不更新新 inflight，任务书 §13.4 T44）。
- 【设计建议】attempt 保留为"epoch 内的一次执行尝试"；epoch 负责跨进程/跨重启，attempt 负责进程内同一执行者代次内的任务实例隔离。二者必须同时出现在票据与提交守卫中（DEC-004 A4 步骤 7、G §6）。

---

## 3. 为什么"每次进程启动递增同一全局 epoch"不能证明旧进程被 fencing（多实例误废止）

- 【G 记录 §12.1】"不得让每个进程启动时递增同一个全局 epoch——多合法实例共享数据库时，后启动实例会误废止先启动实例的有效任务。"
- 【DEC-004 记录 A5】"特别禁止'每个进程启动时递增同一全局 epoch'作为多实例方案（会误废止其他合法实例任务）。"
- 【设计建议】根因三点：
  1. **更大的数只证明"有人更晚启动"，不证明"旧 owner 已失去所有权"**。fencing 要证明的是旧执行者**确定不能写**，而不是产生了一个更大的数。旧进程若仍健康运行，单纯递增全局 epoch 不会停止它的 goroutine，只会让它的写入被拒——这是"废止令牌"，不是"完成所有权交接"。
  2. **多合法实例下会互相误杀**：A、B 同库同时启动，A 取到 epoch=1、B 取到 epoch=2；A 并未崩溃却因 epoch 落后被 B 废止，A 负责的任务全部失效。全局单计数器无法表达"两个实例同时合法"。
  3. **缺少线性化的取得/交接语义**：进程内 `sl.gen++`（coord.go:110）与"取得独占所有权"不是一回事；把全局 epoch 自增放在进程启动时，若没有 DB 事务里的 owner 判定与租约，多个启动者会并发读到同一个"当前值"，仍可能双主。
- 【代码事实 dblock.go:38-48】现有 `flock` 是 OS 级、数据目录级、进程生命周期级锁；它能在"同机同目录"场景挡住双开，但**不是 DB 内可校验的 epoch**，不能作为 fencing 的通用证明，也不能覆盖 G §12.1 要求裁决的多实例/主备模型。
- 【待裁决】运行模型（单活/多活/主备）决定 epoch 的"全局 vs 每实例"形状；未裁决前不得把"启动即递增单一全局 epoch"写成既定方案。
- 【设计建议】可证明 fencing 的最低条件：所有权取得/交接在 DB 事务内线性化 + 票据携带该 epoch + 写入守卫在实际写事务内比对"票据 epoch == 当前有效 epoch 且 owner 仍有效"。缺任一环都不成立。

---

## 4. 持久化 epoch 的候选线性化点（不指定物理表）

> 本节只给"逻辑线性化点"，不指定物理表/列/DDL（载体归 DEC-003，DEC-004 A1 已把物理 Schema 留 DEC-003）。

**L1 — 所有权取得（启动/重启/接管）：**
- 【设计建议】`BEGIN IMMEDIATE` → 读取当前 owner/epoch 状态 → 按运行模型判定是否允许取得（单活：检查旧 owner 是否释放/租约过期；多活：为本实例登记独立 owner 身份与代次；主备：升主取更高 fencing token）→ 递增并记录 epoch/owner/租约 → `COMMIT`。**只有 COMMIT 成功后**才允许启动 Loop、派发带新 epoch 的任务票据。

**L2 — 票据发布：**
- 【G 记录 §8】"关系实例 ID 只能在创建事务成功提交后向任务系统发布；任何提交前的 ID 不得成为可执行任务票据的一部分。"
- 【设计建议】同理，带 epoch 的任务票据只能在 L1 提交后构造；票据内 epoch 是 L1 读到的已提交值快照（与 Node gen/Endpoint gen/relation_instance_id/attempt 快照同批捕获）。

**L3 — 结果写入守卫（最关键）：**
- 【代码事实 coord.go:247-284 + p0_1_pipeline.go:163-166/191-251】当前写准入在 `commitIfRoundValid` 的 `sl.mu` 内，`commitWithToken` 的 AddCheck/TouchProbe 是独立 SQL、CommitHubProbe 才是单事务。
- 【设计建议】持久化 epoch/fencing 校验必须放进**实际写入所在的 `BEGIN IMMEDIATE` 事务**：比较 `票据.epoch` 与当前持久化有效 epoch（及 owner/租约有效性），并与 Node 身份+node_gen、Endpoint 身份+endpoint_gen、relation_instance_id、credential/policy 快照在**同一事务内**做完整比较（DEC-004 A4 步骤 1-8、G §6）；任一项失败则整笔拒绝，不改 Recovery 的 state/gen/next_probe_at/失败计数（G §6/DEC-004 A4）。
- 【任务书约束 §6.6 :1424】Node 级提交线性化点定义为 `commitIfRoundValid` 内 `(roundID, nodeID, nodeGen, endpointID, endpointGen, attempt)` 校验；DEC-005 应在此线性化点**扩展** epoch 维度，而不是另建第二套写路径。

**L4 — 过期/撤销/接管生效：**
- 【设计建议】租约到期、owner 主动释放、新主取得更高 token 都必须在 DB 事务内线性化，使旧 owner 的后续写入因 L3 守卫自动失败；不得靠内存 `cancel()`（coord.go:111-113）或 `lifecycleCtx.Err()`（p0_1_pipeline.go:150）判定。

**L5 — 与 DEC-008 迁移的衔接：**
- 【任务书约束 §9.3.1】若 epoch 载体用 AUTOINCREMENT 或新增整数列，必须遵守单轨/单库/单事务/原地重建，禁止多事务回填/staging/序列丢失（DEC-004 A6、G §8 S1–S8）。
- 【待裁决】epoch 计数器溢出/回绕处理（DEC-004 A3 已对 gen 冻结"达上限拒绝递增、禁止回绕"），epoch 是否沿用同一规则。

---

## 5. epoch 与 Node/Endpoint generation、relation_instance_id 的正交关系

- 【DEC-004 记录 A5】两类守卫必须同时存在、不互相替代：node_gen/endpoint_gen/relation_instance_id 保护实体与关系生命周期；Runner epoch/fencing token/attempt 保护执行者所有权。
- 【G 记录 §12.1】G-T7 必须同时验证 relation_gen 拒绝旧关系任务、持久化 Runner epoch 拒绝进程重启/所有权变更前的任务；"两维正交，不互相替代"。
- 【DEC-004 记录 A4 :123】Ticket 必须同时携带 node_id、endpoint_id、node_gen、endpoint_gen、BaseURL 快照、Origin、Host/scope、relation_instance_id、credential_gen+digest、Policy 快照、**Runner epoch/fencing token（DEC-005）**、attempt（DEC-005）。

**正交矩阵（各管一维，互不触发）：**

| 维度 | 保护什么 | 变化触发 | 变化是否触发 epoch | 变化是否触发 Node/Endpoint gen / relation ID |
|---|---|---|---|---|
| Runner epoch（DEC-005） | 哪个执行者 incarnation 有权写 | 进程启动/重启/崩溃恢复/接管/租约 | — | 否【设计建议】 |
| attempt（DEC-005/coord.go:22） | epoch 内的一次任务实例（finish ABA） | 每次 tryStart | 否 | 否 |
| node_gen（DEC-004） | Logical Node 身份/配置版本 | 改名/Host 集合/禁用/归档/删除等（A2/B2） | 否【设计建议】 | — |
| endpoint_gen（DEC-004） | 单 Endpoint 身份/地址/状态版本 | 禁用/归档/退役/改址等（A2） | 否【设计建议】 | 否 |
| relation_instance_id（G） | Endpoint×Host 关系实例身份 | 关系创建/删除重建/Endpoint 退役 | 否【设计建议】 | — |
| credential_gen / policy_gen | 凭据/Realm Policy 版本 | 轮换/策略修改 | 否 | 否（DEC-004 A2/B4） |
| cache epoch（main.go:300） | Registry 缓存命名空间 | 升级/私有 Host 集合变化（main.go:379-407） | 否 | 否 |

- 【设计建议】正交的具体含义：
  1. **一次重启/接管只 bump epoch**，不动 node_gen/endpoint_gen/relation_instance_id——新进程面对未变的实体状态，仍须携带正确的实体代次快照；旧进程的票据则因 epoch 失效被拒，即使实体代次没变。
  2. **一次管理变更（改名/改址/删关系）只 bump 对应实体/关系代次，不 bump epoch**（DEC-004 A2 的"不得增加"清单、G §4）——旧任务被拒是实体维度，不是执行者被驱逐。
  3. 提交守卫必须**同时**校验所有维度；任一维度缺失或不等于当前值即拒绝，不能用任一维度"代替"另一维度（任务书 §6.4 R2.3-17 :1316-1323；DEC-004 A5；G §2:8/§6）。
- 【待裁决】"管理变更已由 `invalidateLocked`（内存 gen）失效"与"持久化 epoch 失效"的协作顺序：G §12.3 要求管理事务提交后才重新规划；DEC-005 需明确内存 gen 是否保留为快速本地失效、还是完全由持久化 gen/epoch 取代（DEC-004 已决定 Node/Endpoint gen 持久化，但执行所有权内存槽位的去留未裁）。

---

## 6. 本轮结论清单（按依据类型）

**代码事实（冻结基线可回码复核）**
1. Runner 协调层全部状态进程内；重启后 slot 零值 `gen=0/attempt=0`（coord.go:19-27/30-48）。
2. `invalidateLocked` 只在内存 `gen++` + cancel + 清 inflight/rerun（coord.go:99-118）；源码自带"单实例部署假设"（coord.go:16）。
3. `commitIfRoundValid` 是持 `sl.mu` 的进程内写准入（coord.go:247-284）；`commitWithToken` 三写点分离，仅 CommitHubProbe 单事务（p0_1_pipeline.go:191-251）。
4. Engine `Close()`/`lease`/`state` 全内存（p0_1_engine.go:16-60/runner.go:82-91），main.go 退出未调用 `eng.Close()`（main.go:686-690）。
5. 现有 `flock` 是 OS/数据目录级单实例锁，非 DB 可校验 epoch（dblock.go:25-54/main.go:216-220）。
6. 缓存 epoch 是 Registry 命名空间，与执行所有权无关（main.go:300/326-337）。
7. 冻结 Schema 无 Runner epoch 列/持久化 attempt（`canonical.sql` 相关表仅有 policy_gen/registry_host_gen.gen 等实体/Host 级代次）。

**设计建议**
1. epoch 定义为 DB 持久、跨重启/接管单调、不可复用的执行所有权代次；`attempt` 降为 epoch 内的任务实例维度。
2. 启动/重启/接管各自对应一个 DB 线性化的所有权事务（L1），票据提交后发布（L2）。
3. fencing 校验必须下沉到实际写事务（L3），与 Node/Endpoint gen、relation_instance_id、credential/policy 快照同事务比较；撤销/租约到期也在 DB 线性化（L4）。
4. 新进程内存 slot.gen 初值取自持久化 epoch，避免内存与 DB 守卫分叉。
5. epoch 与实体/关系代次正交：重启只 bump epoch，管理变更只 bump 对应实体/关系代次，守卫同时全覆盖。

**待裁决（交 DEC-005 逐项裁定）**
1. 运行模型：单活 / 多活 / 主备（G §12.1 要求先裁）。
2. epoch 是全局单计数器还是每实例独立身份+租约/所有权代次（直接决定"全局 epoch 启动递增"是否被禁）。
3. owner 身份载体初值、递增规则、租约时长、溢出处理（不给物理表）。
4. 接管时内存 `invalidateLocked/gen` 与持久化 epoch/gen 的协作与顺序。
5. 崩溃窗口（epoch 已提交未派发）是否需补偿扫描；与 G §12.3 的衔接。

**任务书 / G / DEC-004 约束（只引用、不裁决）**
1. 【任务书约束 §6.1/§6.2】sourceSlot 是 Node 级单飞；M1/M2/M3 须逐项证明，M3 候选偏好非结论。
2. 【任务书约束 §6.4 :1314】不得只依赖 CancelFunc 作写入准入；§6.4 R2.3-17 双层代次不可互替。
3. 【任务书约束 §6.6 :1424-1425】两条提交路径与 `commitIfRoundValid` 线性化点。
4. 【任务书约束 §9.3.1/T119】进程级恢复以 DB 内事实源为准、不重复执行。
5. 【G 记录 §2:11/§9 T7/§12.1】进程启动撤销旧 attempt 所有权、重启旧票据必拒、双守卫、禁全局 epoch 启动递增、DEC-005 先裁运行模型。
6. 【DEC-004 记录 A4/A5/B1-1/B3】票据字段契约、两类守卫不互替代、sourceSlot.gen 非持久化、分路径完整守卫。

---

## 7. 边界声明
- 本轮为独立只读设计审查：未改代码/测试/Schema/DB，未改 DEC/G1 状态，未写 decision-register 或任何治理状态文件，未提交、未推送，未读其他 Agent 报告。
- 所有代码锚点以冻结基线 `7a3985ca` 为准；本报告不替代任务书，也不构成 DEC-005 批准或实现授权。
- 上述"设计建议"均为候选语义，需经用户逐项裁决；未裁决项保持 OPEN，不由本报告固化。
