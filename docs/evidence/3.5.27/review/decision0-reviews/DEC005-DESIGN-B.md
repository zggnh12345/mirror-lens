# DEC005-DESIGN-B — Owner fencing 与跨进程并发安全（设计审查，只读）

> 性质：DEC-005 独立只读设计审查。**不是** DEC 批准、不是实现授权、不改代码/测试/Schema/DB、不改 DEC/G1 状态、不提交推送、未读其他 Agent 报告。
> 冻结基线：`7a3985cae60f6a3ff9374d0ddcc32224c007e88a`（本 worktree `git rev-parse HEAD` 实测一致，detached）。
> 输入：`_inputs/TASKBOOK.md`（任务书 1f72046f/blob 317d566b）、`_inputs/DEC004-DESIGN-RECORD.md`、`_inputs/G-DESIGN-RECORD.md`。
> 标注约定：每条结论以 **【代码事实 file:line】** / **【设计建议】** / **【待裁决】** 之一开头；不指定物理表/列名（载体归 DEC-003）。

---

## 0. 一句话结论

**【代码事实】** 冻结基线只有**进程内**单飞/代次/票据（`sourceSlot.mu/gen/attempt` + `round.barrier`），加一个**数据目录级 flock**（`dblock`），**没有任何持久化执行所有权、fencing token、租约或跨进程 attempt**（全树 `node_gen`/`endpoint_gen`/`relation_instance_id`/`fencing_token`/`owner_epoch` 命中 0）。因此：单进程内旧任务被拒绝的机制是完整的；**一旦出现双进程重叠，现有机制挡不住旧进程对数据库的写入守卫拒绝**——旧进程的写入是否命中取决于 SQLite 写锁先后与它自己内存里的 gen，而新进程无法令旧进程的内存 gen 失效。
**【设计建议】** DEC-005 必须引入**数据库内单调递增、与实例身份绑定的 fencing token**，并把比较动作放进**实际写事务的 BEGIN IMMEDIATE 内**；不指定物理表。
**【待裁决】** 运行模型（单活 / 多实例 / 主备）未选；三种模型的语义在 §3 分别给出，本审查不预选。

---

## 1. 冻结代码事实：写事务边界与协调原语

### 1.1 三个 Store 提交入口各自的事务边界

| 写点 | 事务边界 | 守卫内容 |
|---|---|---|
| `CommitHostProbe` | `internal/store/commit.go:102` `BEGIN IMMEDIATE`，`:116 COMMIT`，`:106-110` 失败回滚 | Source 存在/未归档 `:129-140`、caps 行存在且 enabled `:141-151`、policy_gen `:152-165`、registry_host_gen 三态 `:167-190`；写 caps `:217`、health_scope `:231-248`、recovery `:334-347` |
| `ScheduleHostProbeRetry` | `internal/store/probe_retry.go:94 BEGIN IMMEDIATE`，`:160 COMMIT`，`:97-103` 回滚 | CAS UPDATE `:129-149`：`gen=?` + `next_probe_at<=?` + `state<>'hard-excluded'` + `registry_host_gen` 存在（`:136-137`）+ `sources.enabled=1 AND status<>'archived'`（`:138-140`）+ `source_host_caps.enabled=1`（`:141-142`）；只读分类 `:169-196` |
| `CommitHubProbe` | `internal/store/hubcommit.go:108 beginImmediate`（helper `internal/store/hostcaps.go:157-167`），`:249 COMMIT`，`:114-119` 回滚 | Source 存在/archived/enabled `:127-147`、BaseURL 快照 `:152-155`、Host 权威 `:162-171`、guarded caps `:189-212`、health `:225-234`、status `:243-247` |

**【代码事实】** 三个入口都**各自**开 `BEGIN IMMEDIATE`，都在事务内读守卫再写；这是正确的线性化形状。但守卫维度只有 Source/domain 状态、BaseURL 快照、policy_gen、credential gen/digest、host gen——**没有 attempt、没有进程身份、没有 fencing token、没有 relation_instance_id**。
**【代码事实】** `internal/store/store.go:202` `db.SetMaxOpenConns(1)`；这使**单进程内**多个 `BEGIN IMMEDIATE` 串行，但不能跨进程互斥。

### 1.2 commitWithToken 三写点的真实原子性

**【代码事实】** `internal/runner/p0_1_pipeline.go:187-250` `commitWithToken` 依次做：
- `AddCheck` — `internal/store/store.go:1276-1284`，`s.db.Exec` **独立 SQL，无显式事务**；
- `TouchProbe` — `internal/store/store.go:934-937`，`UPDATE sources SET probe_at=?` **独立 SQL，无守卫、无事务**；
- `CommitHubProbe` — 自身单事务（见 1.1）。

**【代码事实】** 三者被 `internal/runner/coord.go:247-284 commitIfRoundValid` 的 `sl.mu + barrier.RLock` 临界区包住（调用点 `p0_1_pipeline.go:163-166`），注释明确「全部写点线性化在 commitIfRoundValid 内」`:159-161`。**但进程内锁不等于数据库原子**：外围持锁只保证本进程内这三个写点不被本进程的失效方插入；DB 层 AddCheck 与 CommitHubProbe 是两个独立提交点。
**【代码事实】** 与 DEC-004 附录 B1-5 的既定事实一致，本审查复核确认。

### 1.3 attempt / gen / epoch 的来源与持久化

**【代码事实】** `internal/runner/coord.go:19-27` `sourceSlot{mu,gen,attempt,inflight,rerun,rerunTier,cancel}`：
- `gen` 只在 `invalidateLocked()` `:109-118` 递增（`sl.gen++` `:110`），由 `manage.go:73-79 coordinateSource` 在 Store COMMIT 成功后调用；**纯进程内存，重启丢失**（coord.go:16 注释「单实例部署假设」）；
- `attempt` 在 `tryStartTicket` 成功时 `sl.attempt++` `:80`，标识任务实例，与 gen 正交；**同样纯内存，不落库**；
- `finishWithTicket` `:209-220`、`commitIfValid` `:225-235`、`commitIfRoundValid` `:247-284` 都用 `(gen, attempt)` 做票据比较；
- `setCancelWithTicket` `:194-203` 票据不符立即 `c()` 取消网络阶段。

**【代码事实】** `internal/runner/p0_1_engine.go`：
- `lease` `:13-39` 是 `e.activeRuns` 计数租约，`Close()` `:43-60` 在进程内取消 + Wait；**只管本进程生命周期，不持久化，也不跨进程**；
- `probeRunToken` `:62-72` 携带 `sourceID/runGen/attempt/baseURL/gens/tier/round`——**无进程身份、无 fencing token、无 node/endpoint gen、无 relation_instance_id**；
- `settler` `:86-109` 用 `sync.Once` 保证恰好一次 `finishWithTicket`。

**【代码事实】** Round 屏障：`round_lifecycle.go:18-38 roundBegin` / `:45-66 roundRegister`（`:59` 以 sourceID 写 members，**重复注册覆盖**）/ `:70-79 roundSeal` / `:85-99 roundEnd`；`round_invalidate.go:44-67 acquireRoundGuard` 按 slot→gate→barrier 顺序取独占护栏，`commit()` `:71-76` 在事务提交后置 `valid=false`。

**【代码事实】** 管理入口 `internal/runner/manage.go:44-87 coordinateSource`：取 `sl.mu`（`:53`，5s deadline `tryLockSlot` `:22-34`）→ 可选 roundGuard（`:58-64`）→ `fn()`（Store 事务）→ **仅 changed && err==nil 时** `invalidateLocked()` + guard.commit()（`:65-79`）→ 解锁 → Forget/Changed。这是**进程内**正确顺序；下一节说明它跨进程失效的路径缺口。

### 1.4 已知旁路

**【代码事实】** `internal/api/hosts.go:88/115/145` 直接调 `s.st.AddSourceHost` / `RemoveSourceHost` / `SetSourceHostEnabled`，随后 `:96/123/153` 只调 `s.eng.Changed()`；**不经过 `Engine.AddSourceHost` 协调包装，不增 slot.gen、不使 Round 失效**。这与 DEC-004 附录 B1-2 一致，本审查复核确认。

**【代码事实】** 进程级跨进程互斥只有 `internal/dblock/dblock.go`：数据目录 `.mirror-lens.lock` 上 `FLOCK_EX|NB`（`:38`），`main.go:216-220` 在开库前取得、进程退出释放，锁文件内容仅写 PID 作诊断（`:49-52`）。这是**进程存活锁**，不是写所有权代次：持有者崩溃/被 SIGKILL 时 OS 自动释放，但旧进程若仍在运行（双活重叠）不会自动失权，也没有任何数据库写入口检查它是否还持锁。

---

## 2. Q1 — 旧 Owner 在新 Owner 接管后如何仍能 / 不能被数据库写入守卫拒绝：fencing token 比较模型

### 2.1 模型定义（逻辑，不指定物理表）

**【设计建议】** 定义三个逻辑量，均由数据库在写事务内维护，票据在启动时从数据库读取并随任务携带：

- `owner_id`：一次执行者独占期的身份（新进程/新接管必须取新值；不得复用旧值）。
- `fence`：单调递增令牌，只有**取得所有权**的写事务能推进它。比较规则只有一条：`ticket.fence >= current_fence` 才允许写；`ticket.fence < current_fence` 一律拒绝。
- `slot_key`：所有权作用域。单活=全局；多实例=per-instance；主备=per-leader 角色。具体粒度由 §3 运行模型裁决决定。

**【设计建议】** 与 DEC-004 已冻结的双守卫叠加，形成五维票据：

```
ticket = { node_id,node_gen, endpoint_id,endpoint_gen,
           relation_instance_id,        // G 已裁决；关系删建
           owner_id, fence, attempt }   // DEC-005 本轮
```

**【代码事实】** 现有票据 `probeRunToken`（`p0_1_engine.go:62-72`）只含 sourceID/runGen/attempt/baseURL/gens/tier/round，**缺少上表全部新增字段**，必须扩展。

### 2.2 旧 Owner 为什么"仍能写"（基于冻结代码的事实推演）

**【代码事实】** 假设进程 P_old 与 P_new 同时持有同一数据目录的数据库连接（只有 dblock flock 挡正常启动；若共享 DB 的异常场景出现重叠）：
1. P_old 在探测起点 `tryStartTicket` 得到 `(gen=g0,attempt=a0)`（`coord.go:67-82`），捕获 `baseURL/gens` 进 token（`p0_1_pipeline.go:113-116`）。
2. P_new 另起进程：它的 `sourceSlot` 是**全新内存对象**，`gen` 从 0 开始（coord.go:44 `&sourceSlot{}`）；P_new 无法递增 P_old 内存里的 `gen`（`invalidateLocked` 只作用于自己进程的 slot）。
3. P_old 的 `commitIfRoundValid` 在**自己进程**内看到 `sl.gen==g0`、`sl.attempt==a0`，校验通过（`coord.go:253-278`），执行 `commitWithToken`。
4. DB 层 `CommitHubProbe` 的守卫只查 archived/enabled/BaseURL/policy_gen/credential_gen/host_gen（`hubcommit.go:127-155`）——这些在 P_new 接管且不改配置时**都不变**；`AddCheck`/`TouchProbe` 更没有任何所有权守卫（`store.go:1276`、`store.go:934`）。
5. 结果：P_old 的迟到写入通过所有现有守卫并提交。**没有数据库内的 owner fencing，旧进程无法被守卫拒绝。**

**【代码事实】** 例外：若 P_new 的接管动作恰好是 `ChangeEndpoint`（改 base_url，`host.go:201-258`）或禁用 Source，则 BaseURL 快照/_enabled 守卫会拒（`hubcommit.go:144-155`）。但"接管"本身（例如主备切换、重启后重获探测权）**不必然改这些字段**，因此这不是可靠的 fencing。

### 2.3 加上 fencing 后的比较规则（设计建议）

**【设计建议】** 在票据进入 §4 的线性化点后、每个写点的 **同一 BEGIN IMMEDIATE 事务内**，先执行：

```
读当前 owner 状态: (cur_owner_id, cur_fence, expires_at?, slot_key)
拒绝条件（任一成立即 ROLLBACK，不写任何字段）:
  (a) ticket.owner_id != cur_owner_id          // 所有权已转移
  (b) ticket.fence < cur_fence                 // 令牌被超越（严格小于；等于且 owner 相同才放行）
  (c) 租约已过期 (now > expires_at)             // 若运行模型选择租约，见 §3
  (d) 当前 owner 状态缺失/不可解析/损坏         // fail closed，禁止默认 0
通过条件: ticket.fence == cur_fence && ticket.owner_id == cur_owner_id （且未过期）
```

**【设计建议】** 与 DEC-004 A4 / G §6 的关系：fencing 是**追加的一维守卫**，不替代 node_gen/endpoint_gen/relation_instance_id/credential_gen/policy_gen；任何一维失败均整笔回滚且**不得改 Recovery 的 state/gen/next_probe_at/rec_failures/retry_failures/last_error**（沿用 `probe_retry.go:66-73` 的"只改两个字段"边界与 `G-DESIGN-RECORD §6`）。
**【设计建议】** 与 G §12.1 对齐：**禁止"每个进程启动时递增同一个全局 epoch"**——那会让后启动的合法实例误废止在途任务。fence 只能随**明确的所有权转移事件**递增（接管、故障切换、租约到期重获），不能随普通启动递增；单活模型下"启动即接管"是唯一例外（见 §3.1）。

---

## 3. Q2 — 四种故障的交错时序（每种一张表）

记号：`P_old`=旧 Owner，`P_new`=新 Owner，`T_old/T_new`=各自票据，`F`=当前 fence，`DB-W`=写事务 BEGIN IMMEDIATE 的线性化时刻。`dt` 内字段为**同一写事务**内的读+比较+写。

### 3.1 双进程短暂重叠（两进程都在跑，未发生明确接管）

| 时刻 | P_old | P_new | 数据库 / fence | 结果（有 fencing） | 结果（冻结基线无 fencing） |
|---|---|---|---|---|---|
| t0 | 探测中，持 `T_old{F=1}`（内存 gen=g0,a0） | 也被调度，探测中 | `F=1, owner=P_old` | — | — |
| t1 | — | 未获所有权 → 不得启动探测（须先取 token） | `F=1` 不变 | P_new 阻塞/放弃 | 两进程都探测（coord.go:16 单实例假设被破坏） |
| t2 | `commitIfRoundValid` 校验本进程 `(g0,a0)` 通过 | — | `DB-W`：读 `F=1, owner=P_old` 与 T_old 相等 | P_old 写入成功，COMMIT | P_old 写入成功 |
| t3 | — | 若尝试写，`T_new` 无有效 fence（或 F 仍 1） | 拒绝 `owner_id!=P_old` 或 fence 无效 | P_new 被拒 | P_new 按自身内存 gen 也可能通过 → 双写覆盖 |
| 要点 | — | — | — | **只有持当前 fence 者可写；重叠不产生双提交** | **重叠期両进程都可能提交，无数据库层隔离** |

**【设计建议】** 重叠期必须把"取所有权"放在探测启动之前（`collectOne` 的 `tryStartTicket` 之前或同步），而不是只在提交时检查；否则 P_new 做了无效网络副作用。

### 3.2 强制退出（SIGKILL / 进程崩溃）

| 时刻 | 旧进程 | 数据库 | 新进程 | 结果 |
|---|---|---|---|---|
| t0 | 持有 fence=F=1，探测进行中 | `owner=P_old,F=1` | 未启动 | — |
| t1 | **SIGKILL**：flock 由 OS 释放；内存 slot/gen/attempt 全部丢失，无 defer、无 settle | `owner=P_old,F=1` 仍持久化，租约(if any)未主动释放 | — | 冻结基线：DB 中无任何"进程已死"证据；`probe_retry.go` 的退避行仍显示旧 gen |
| t2 | — | — | 启动，取 flock 成功；发现 owner=P_old 的租约已过期/if 单活则执行接管 | 接管事务内 `F := F+1` 或 `F := max(F,seq)+1`，`owner=P_new`（**同一 BEGIN IMMEDIATE**） |
| t3 | — | `owner=P_new,F=2` | 重新探测，票据 T_new{F=2} | 此后 P_old 不可能再产生新提交（进程已死） |
| 风险 | — | — | — | 若 t1 崩溃发生在**写事务进行中**：SQLite 事务回滚，fence 不被半途推进；重启后 F 仍=1，新进程接管到 2（依赖 §5 S7 高水位不回退） |

**【待裁决】** 崩溃后接管是否等租约到期（主备/多实例）还是立即接管（单活，flock 释放即视为失权）；见 §3 各模型。

### 3.3 超时（探测超时 / 租约到期）

| 时刻 | 任务 | 数据库 | 接管方 | 结果 |
|---|---|---|---|---|
| t0 | `collectOne` 派生 `ctx, cancel := context.WithTimeout(e.lifecycleCtx, e.opt.Timeout)`（`p0_1_pipeline.go:126`），票据 F=1 | `owner=P_old,F=1` | — | 网络阶段超时 → `probeAll` 返回空/部分结果 |
| t1 | settle 收尾 `finishWithTicket`（`p0_1_engine.go:104`）——**只清本进程内存 inflight** | DB 所有权**未变** | — | 冻结基线：内存租约 `lease.release()` 只 `activeRuns.Done()`，DB 无变化 |
| t2 | 因 `lifecycleCtx.Err()!=nil` 或空结果，`commitAndFinish` 放弃提交（`p0_1_pipeline.go:150-152, 228-230`） | `F=1` | — | 无写。这是正确行为，但依赖"恰好没写"而非守卫 |
| t3 | 若超时后迟到结果仍进入 commit（例如 ctx 超时信号与 probeAll 返回竞争） | 若已发生接管则 `F=2` | 新 owner 已接管 | **fencing 守卫 `(b) ticket.fence(1) < cur_fence(2)` 拒绝**；冻结基线无此守卫，会写 |
| 要点 | — | — | — | **context 取消绝不能当写入准入**（任务书 §6.4 `不得只依赖 context.CancelFunc`）；必须靠 fence 比较 |

**【设计建议】** 超时回收分两级：网络超时用 ctx 取消（只停网络），提交权失效用 fence 比较（数据库级）；两级独立，不互相推导。

### 3.4 旧进程迟到提交（接管已完成，旧进程仍存活并走到 commit）

| 时刻 | P_old | P_new | 数据库 fence | 守卫判定 |
|---|---|---|---|---|
| t0 | 探测起点捕获 `T_old{node_gen=1,endpoint_gen=1,rel=R1,fence=1,attempt=a0,baseURL=old}` | — | `owner=P_old,F=1,rel=R1` | — |
| t1 | 网络探测进行中（几十秒） | 管理/接管：禁用→启用（node_gen+1）、关系删建（rel=R2）、新 owner 接管 fence=2 | `owner=P_new,F=2,rel=R2,node_gen=2` | 三个维度同时变化 |
| t2 | 返回，`commitIfRoundValid` 在**本进程**看 `(g0,a0)` 仍匹配 → 进入 fn | — | `DB-W` 开启 | 内存锁校验通过（**冻结基线的漏洞点**） |
| t3 | `AddCheck` | — | 独立 SQL | 冻结基线：直接写入 checks；有 fencing：须在同一守卫通过后写 |
| t4 | `TouchProbe` | — | 独立 SQL | 同上 |
| t5 | `CommitHubProbe` | — | 事务内读当前状态 | `owner_id`≠P_old → 拒；`fence 1<2` → 拒；`rel R1≠R2` → 拒；`node_gen 1≠2` → 拒；**任一即 ROLLBACK，不写 caps/health/status** |
| t6 | Changed() 是否触发 | — | — | **只有 committed=true 才触发**（`p0_1_pipeline.go:173-175`），拒绝路径不通知 |

**【设计建议】** 迟到提交的拒绝必须发生在**写事务内**（DEC-004 A4 步骤 2-8 / G §6），不得发生在事务外的"先读当前值再决定"——`BEGIN IMMEDIATE` 之后读，避免 TOCTOU。
**【待裁决】** AddCheck/TouchProbe 是否也必须在同一守卫事务内，见 §5.2。

---

## 4. Q3 — 单活 / 多实例 / 主备三种运行模型各自需要的所有权与租约语义（不预选）

> 三者都满足 §2.2 的比较式；差别只在 **owner_id 语义、fence 何时推进、是否用租约过期、接管触发条件**。

### 4.1 单活实例（database-verifiable exclusive ownership）

| 维度 | 语义（设计建议） |
|---|---|
| 所有权 | 全局唯一 owner；新进程启动时在**单个 BEGIN IMMEDIATE** 内检查并取得所有权，`fence=fence+1`，`owner_id=new`；已完成才允许启动探测 |
| fence 推进 | **仅接管时**递增；普通重启若已有活 owner且未失权 → 拒绝启动或等待（不得无条件 +1） |
| 租约 | 非必需：进程存活由 dblock flock（`dblock.go:38`）保证；崩溃 OS 自动释放；接管以"flock 可取 + DB owner 标记为前任已退出"为条件 |
| 旧进程 | 若双活重叠（异常），旧进程因 `fence` 被新进程超越而在写入事务内被拒；其内存 gen 仍有效但 DB 守卫不认 |
| 依赖代码事实 | `dblock.go:25-54`、`main.go:216-220` 已有进程存活锁，但**无 DB owner 行**，需新增所有权状态（逻辑载体待 DEC-003） |
| 风险 | 脑裂时旧进程可能继续产生网络副作用（无写），需确保不写 |
| **【待裁决】** | 是否允许"无租约的纯 flock 单活"；若允许，崩溃后是否需要等 DB owner 标记清理 |

### 4.2 多实例（每实例独立身份 + 租约/所有权代次）

| 维度 | 语义（设计建议） |
|---|---|
| 所有权 | 每实例独立 `owner_id`；对**每个 slot_key**（如每 Source/Node）有一份当前 owner + fence + 租约到期时间；实例仅在持有该 slot 的有效租约时才能取 fence 并提交 |
| fence 推进 | 租约到期后另一实例可接管并 `fence=fence+1`；**禁止每实例启动时全局 +1**（G §12.1 明确禁止）；同实例续约不得推进 fence |
| 租约 | 必需：租约到期时间持久化；写入事务内比较 `now <= expires_at` 且 `owner_id` 匹配；续约需 CAS（仅当 owner 是当前实例且未过期） |
| 旧进程 | 租约到期后旧进程即使仍存活，提交时 `(c) 租约已过期` 或 `(a) owner 变更` 拒绝 |
| 依赖代码事实 | 冻结基线 `lease`（`p0_1_engine.go:13-39`）是进程内 `activeRuns` 计数，非持久化租约；`attempt` 纯内存（coord.go:22）；两者都不能承担多实例所有权 |
| 风险 | 时钟漂移、续约抖动、配额公平；须定义租约时长与宽限（取值 G1 冻结，本审查不预选） |
| **【待裁决】** | 是否真的允许多实例同时写同一 DB（涉及 `.mirror-lens.lock` 语义是否放宽）；若是，dblock 必须改为"迁移/恢复独占"而非"服务独占" |

### 4.3 主备切换（新主取更高 fencing token，旧主提交被数据库守卫拒绝）

| 维度 | 语义（设计建议） |
|---|---|
| 所有权 | owner 绑定"主"角色；备机平时不取 probe 任务；切换时同一事务内 `fence=fence+1` + `owner_id=新主` |
| fence 推进 | 由显式切换事件推进（人工或健康检测触发）；心跳/续约只维持当前主的有效性，不推进 fence |
| 租约 | 可选：主需持续续约；备机确认旧主租约过期或收到显式降级后才接管，避免两主 |
| 旧主 | 切换后旧主（若未死）提交时 `fence < cur_fence` 被拒；即使旧主自认为仍是主，DB 是唯一权威 |
| 依赖代码事实 | 冻结基线无主备概念（`dblock.go` 是单活 flock，`coord.go:16` 明写单实例假设）；需要在 DB 内持久化 owner/fence |
| 风险 | 切换决策本身必须线性化（谁先取写锁谁成为新主）；须防止"双主各自认为 fence 最高" |
| **【待裁决】** | 切换触发条件（人工/自动）、是否要求旧主显式降级、脑裂时的裁决方 |

### 4.4 三种模型的共同底线（设计建议 / 待裁决）

**【设计建议】** 无论选哪种：
1. 所有权状态必须在数据库内持久化，且**取所有权/推进 fence 与首个任务派发**线性化（先取到 fence 才发票据；未提交事务分配的 fence 不得进入票据，参照 G §12.2 RED-A 对 relation id 的同类约束）。
2. 进程重启必须作废旧 attempt 的所有权——但**不能靠每个进程启动 +1 全局 fence**（G §12.1）；靠 §2.2 的 owner_id 变更/租约过期。
3. 票据必须同时含关系实例身份与执行所有权身份；两维正交（G §12.1）。
4. fence 达整数上限失败关闭，不回绕（DEC-004 A3 同类约束）。

**【待裁决】** 本审查**不预选**模型；G1 须按任务书 §6.2 M1/M2/M3、G-DESIGN-RECORD §12.1 与 DEC-004 A5 综合裁定。

---

## 5. Q4 — fencing 守卫必须放在哪个线性化点（与 Node/Endpoint gen、relation_instance_id、attempt 的校验顺序）

### 5.1 唯一线性化点

**【设计建议】** fencing 守卫必须放在**该写入实际使用的 `BEGIN IMMEDIATE` 事务内**，且位于"最后一项校验通过"与"第一条写语句"之间，读与写在同一临界区，不允许事务外先读后写。具体落点按写入类型（沿用 DEC-004 附录 B3 的三条路径）：

| 写入 | 线性化事务 | fence 守卫位置 |
|---|---|---|
| Node 级 Round 结果提交 | `commitIfRoundValid` 内的写事务（`coord.go:247-284`）→ `CommitHubProbe` 事务（`hubcommit.go:108`） | `commitIfRoundValid` 校验通过后、`fn()` 内第一条写前；且 DB 写事务内再校验一次（见下） |
| Endpoint 诊断提交 | 独立 Endpoint 写事务 | 同事务内，先校验 endpoint 生命周期 + attempt，再校验 fence |
| Host Recovery Retry | `ScheduleHostProbeRetry` 的 `BEGIN IMMEDIATE`（`probe_retry.go:94`） | UPDATE CAS 条件内追加 owner/fence 谓词（现只有 gen/CAS/enabled/caps，`:129-149`） |

### 5.2 校验顺序（冻结建议）

**【设计建议】** 顺序必须固定为（与 DEC-004 A4 / G §6 对齐，fencing 作为第 7 步）：

```
1. Ticket 结构完整（node_id/endpoint_id/正 gen/baseURL/规范 host/关系身份/凭证摘要/policy presence 不缺失）
2. 进入实际写事务 BEGIN IMMEDIATE
3. Node 存在且可执行，node_gen == ticket.node_gen
4. Endpoint 存在且可执行，endpoint_gen == ticket.endpoint_gen；BaseURL/Origin 快照匹配
5. (endpoint_id, normalized_host) 活动关系存在，relation_instance_id == ticket.relation_gen
6. credential_gen + digest；Realm Policy 快照（Absent 必须显式比较）
7. ★ fencing：owner_id == ticket.owner_id && fence >= ticket.fence &&（租约未过期，如适用）
   —— attempt 校验与 fencing 同层：attempt 属执行所有权维度，随第 7 步一并比较
8. 全部通过才写 Recovery/caps/health/status/checks
```

**【代码事实】** 冻结基线现有顺序：`commitIfRoundValid` 先 slot.gen+attempt（`:253`），再 Round id/valid（`:267`），再成员 baseURL/gen（`:272`）与 m.gen==sl.gen（`:276`）；DB 事务内 `CommitHubProbe` 再查 archived/enabled/BaseURL/policy_gen/cred/host_gen（`hubcommit.go:127-190`）。**fencing 在这两条链的任一处都不存在。**

**【设计建议】** 为什么 fence 放在第 7 而不是第 3：Node/Endpoint gen 与 relation_instance_id 保护的是**实体与关系生命周期**，fence 保护的是**执行者所有权**；前者先判定可以缩小 DB 内比较范围，但**所有守卫必须在同一事务内**——顺序是逻辑判定顺序，不是跨多次事务的时序。任何一维失败不得产生部分写（DEC-004 A4 末条 / G §6）。

**【设计建议】** `attempt` 的跨进程化：`probeRunToken.attempt`（`p0_1_engine.go:66`）当前只在进程内递增；多实例下 attempt 必须与 owner_id/fence 组合成全局唯一任务身份，否则不同进程的 attempt=1 会相互混淆。

**【待裁决】**  fencing 比较用 `>=`（允许同 owner 同 fence 的幂等重试）还是严格 `>`（每次写入推进）——若选择幂等语义，需要额外定义"同一 fence 同一任务允许写几次"（与 AddCheck 重复插入的幂等性相关）。

---

## 6. Q5 — commitWithToken 三写点(AddCheck/TouchProbe/CommitHubProbe)分归属

**【代码事实】** 三写点的当前形态（复核 DEC-004 附录 B1-5）：
- `AddCheck`：`p0_1_pipeline.go:211` 每 kind 调一次 `e.st.AddCheck(c)`；底层 `store.go:1276-1284` 独立 INSERT，无事务、无守卫。失败收集进 `addErrs`，Tampered 结果走独立安全信号 `:216-227`。
- `TouchProbe`：`p0_1_pipeline.go:231` 调 `e.st.TouchProbe(s.ID)`；底层 `store.go:934-937` 独立 UPDATE `probe_at`，无守卫、无事务，错误只记日志。
- `CommitHubProbe`：`p0_1_pipeline.go:246` 调 `e.st.CommitHubProbe(hc)`；底层 `hubcommit.go:104-258` 自身单事务，有完整实体/快照守卫。

**【设计建议】** 按任务书 §6.6「两条提交路径」与 DEC-004 附录 B3 分归属：

| 写点 | 归属（建议） | 理由 | 守卫要求 |
|---|---|---|---|
| `AddCheck` | **Endpoint 诊断提交路径**（每 Endpoint/kind 独立记录，可多条） | 它是历史证据（checks），允许多 Endpoint/多 kind 各自记录；不是 Node 级唯一结果 | 必须在**同一写事务或同一 fencing 临界区**内做；每条 check 带完整票据（含 fence），迟到结果不得写入新关系/新 Endpoint 的历史。当前独立 SQL 无守卫是缺口 |
| `TouchProbe` | **Node 级（Source/Node 管理状态）**——`probe_at` 是 Node 属性（`store.go:42-43` 注释「最近一次探测尝试」） | 它记录"本 Node 有过探测尝试"，属 Node 级观测字段；不应由 Endpoint 诊断各自写 | 必须受 Node gen + fence 守卫；当前 `UPDATE sources SET probe_at=?` 无 `node_gen`/fence 谓词，迟到旧任务会刷新新 Node 的 probe_at（可掩盖"新 Node 从未探测"）。建议并入 CommitHubProbe 的同事务写入或加 CAS 谓词 |
| `CommitHubProbe` | **Node 级 Round 结果提交**（每 Round 每 Node 最多成功一次） | 事务内写 caps/health/status，正是 Node 级聚合与共识结果落点；已有最完整实体守卫 | 追加 §5.2 第 7 步 fencing；并且**Node 级提交成功后才允许**触发 `Changed()`（当前 `p0_1_pipeline.go:173-175` 已按 committed 判定，正确） |

**【设计建议】** 原子性边界：三写点目前在 DB 层是**三个提交点**；若 DEC-005 要求"迟到任务一笔都不能污染"，必须让三者共享同一个写事务或至少每个写点各自带完整守卫（§5.2 顺序），不能靠 `sl.mu` 外围持锁代替数据库守卫。
**【设计建议】** Endpoint 诊断（AddCheck）的成功不得反向证明 Node 成功；CommitHubProbe 的 `computeHubStatus` 在事务内读 checks（`hubcommit.go:236-241, 388-474`），因此 AddCheck 与 CommitHubProbe 之间的一致性必须在同一 fencing 上下文内，否则旧 check 可能被新 status 计算读走。

**【待裁决】** 是否把 AddCheck/TouchProbe 合并进 CommitHubProbe 的单事务（一次提交、一处 fence 比较），还是保留三事务但每个都带 fence 守卫——前者原子性更强但改动面大；后者改动小但需保证三个事务的 fence 一致（可能跨越接管窗口，产生"check 写入成功但 status 被拒"的部分效果）。**本审查不预选。**

---

## 7. 依赖与开放项汇总

| 项 | 状态 | 说明 |
|---|---|---|
| DEC-004 双层 generation | 已冻结（附录 A/B） | 本审查只消费，不改动；fencing 是追加第五维 |
| G relation_instance_id | 已裁决（G §1-§6） | 关系删建由它承担，fence 不替代 |
| 运行模型 M1/M2/M3 / 单活/多实例/主备 | **【待裁决】** | 本审查三模型并列，不预选；须 G1 按任务书 §6.2、G §12.1 裁定 |
| fencing token 物理载体、初值、递增规则 | **【待裁决】** | 归 DEC-003 Schema / DEC-008 AUTOINCREMENT 等式；本审查只冻结逻辑比较语义 |
| fence 用 `>=` 还是 `>` | **【待裁决】** | 影响幂等重试语义，见 §5.2 末 |
| 三写点合并单事务 vs 各自守卫 | **【待裁决】** | 见 §6 末 |
| 租约时长/宽限、接管触发条件 | **【待裁决】** | 取值归 G1，本审查不预选 |
| API 直写旁路（`hosts.go:88/115/145`） | **【代码事实】+【设计建议】** | 任何 fencing/持久化 generation 方案必须覆盖这条路径，否则管理变更不使旧票据失效 |

---

## 8. 边界声明（本轮）

- 本报告为**追加式只读审查产物**：未改代码/测试/Schema/DB/任务书/decision-register/任何治理状态文件；未改 DEC/G1 状态；未提交、未推送。
- 仅写入本文件 `/opt/data/cache/scratch/3.5.27-review/dec5-b/DEC005-DESIGN-B.md`；未读其他 Agent 报告。
- 治理状态沿用输入记录：DEC-003/004/005/010 相关状态按 `_inputs/` 记录，本审查不推进；DEC-005 仍为待裁决对象；G1/G2 不变；生产代码/测试/Schema/DB 继续冻结。
- 所有代码锚点以 `git show 7a3985ca:<path>` 取证，行号为冻结基线值；未使用工作树残留文件取证（worktree `git status --short` 仅有未跟踪 `_inputs/`）。
- 本报告的"设计建议"是候选约束，不是已批准结论；所有"待裁决"项必须由用户在逐项闸门上裁定，不由本审查代选。
