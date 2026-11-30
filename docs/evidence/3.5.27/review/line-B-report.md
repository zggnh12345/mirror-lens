# Mirror Lens 3.5.27 三线独立只读审查 — B 线（并发与状态机）

审查对象：`/opt/data/cache/scratch/3.5.27-review/wt-B`（HEAD `7a3985cae60f6a3ff9374d0ddcc32224c007e88a`）
审查范围：调度、代次、Slot、Round、共识分母、提交权、取消、超时、竞态、Node/Endpoint 双层健康状态机、M1/M2/M3 并发模型
性质：**只读取证**；未在 worktree 创建/修改任何文件，未执行任何 git 写操作，未写库。临时产物仅写 `/opt/data/cache/scratch/3.5.27-review/line-B/`。

---

## 1. 启动报告：三 SHA 核验

| 项 | 冻结值 | 核验命令 | 真实输出 | 结论 |
| --- | --- | --- | --- | --- |
| 任务书 commit SHA | `1f72046f272b85e3551765f6a9647d6756d9ab18` | `git -C <wt-B> cat-file -t 1f7204…` | `commit` | **OK** |
| 任务书 Blob SHA | `317d566b3aede8eea37b324cdc3bd71c509abb3d` | `git -C <wt-B> cat-file -t 317d56…` / `git hash-object taskbook-frozen.md` | `blob` / `317d566b3aede8eea37b324cdc3bd71c509abb3d` | **OK** |
| 代码基线 SHA | `7a3985cae60f6a3ff9374d0ddcc32224c007e88a` | `git -C <wt-B> rev-parse HEAD` | `7a3985cae60f6a3ff9374d0ddcc32224c007e88a` | **OK** |

- 冻结副本 sha256：`sha256sum taskbook-frozen.md` → `eb2717335ae11adf2a02f65b81ed21b34dbff3023956498dd92d4b21e1cd3e9b`（前缀 `eb2717335ae11adf2a02`，OK）。
- 任务书 commit 内容：`docs(3.5.27): 补齐 R2.3-18 版本登记（文件头与 §22），不启动三线`（与冻结记录一致）。
- worktree 状态：`git status --porcelain=v1` → **空**（干净）。测试与全部取证后再次核验仍为空。
- 三 SHA **全部通过**，无 BLOCKED，审查继续。

## 2. 独立性声明（原文照抄）

> 本线实现执行隔离与证据隔离，不读取其他线中间报告；不宣称三个不同模型独立，同一模型可能存在共同判断偏差。

---

## 3. 交付物：锁序图、状态机、M1/M2/M3 比较

### 3.1 锁序图（生产路径，文件:行号为证）

```
① Source 协调（管理侧，manage.go:44-87 coordinateSource）
   sl.mu.TryLock (deadline 5s, manage.go:51-55)
     → roundGate.TryLock (withRound=true, round_invalidate.go:46)
       → [仅活动 Round 成员] rd.barrier.Lock (round_invalidate.go:60)
         → Store BEGIN IMMEDIATE 事务（fn）
         → COMMIT 成功后：sl.invalidateLocked() (coord.go:109)
           → guard.commit() 置 rd.valid=false (round_invalidate.go:71-76)
         → 释放 barrier → 释放 gate → 释放 sl.mu
         → slots.forget(id)（删除类，manage.go:80-82）→ Changed()

② Round 生命周期（round_lifecycle.go）
   roundBegin/Seal/End:  roundGate → [rd.barrier 写锁] →（仅 End）短暂 e.mu（93-96）
   roundRegister:        [调用方持 sl.mu] → roundGate → rd.barrier 写锁 → members[id]
   注意：roundRegister 从不取 e.mu；activeRound 的所有读写都只在 roundGate 下。
   roundEnd: gate → barrier → valid=false → (gate 内) e.mu → activeRound=nil → 解锁

③ Round 提交（p0_1_pipeline.go:163 → coord.go:247-284 commitIfRoundValid）
   sl.mu → 校验 (gen, attempt) → [票据绑定] rd.barrier.RLock → 校验
   (rd.id, rd.valid, memberTicket, baseURL, gen, m.gen==sl.gen) → fn(AddCheck/
   TouchProbe/CommitHubProbe 至 COMMIT，全程持 sl.mu + barrier.RLock) → 释放

④ 探测（收集阶段，p0_1_pipeline.go:83-141 collectOneWithRound）
   无任何锁做网络：sl.tryStartTicket（瞬时 sl.mu）→ 注册成员（瞬时 sl.mu→gate→barrier）
   → setCancelWithTicket（瞬时 sl.mu）→ probeAll（无 sl.mu，ctx 超时 e.opt.Timeout）
   → 返回 pending；提交走 ③。
```

**锁序结论**：③ 的 `sl.mu → barrier.RLock` 与 ① 的 `sl.mu → gate → barrier.Lock` 方向一致，无 `barrier → sl.mu` 反向路径；Round 生命周期与 Source 槽位无互持。网络阶段不持 sl.mu（p0_1_pipeline.go:19/133），事务阶段不等待网络（fn 内只有同步 SQL）。死锁审计**未发现反向锁序**。但见 B-07（`AddSourceHost` 主动放弃 Round guard）与 B-08（配额绕过）。

### 3.2 状态机

**SourceSlot（coord.go:19-27）**
```
(gen=G, attempt=A, inflight=false, rerun=false)
  tryStartTicket(67)  ── inflight=true, attempt++ ──▶ (G, A+1, inflight=true)
  setCancelWithTicket(194) ── 登记 cancel（票据不符立即执行 c() 并拒绝）
  probeAll(133) ── 网络阶段，持 (G,A+1) 票据
  ├─ 正常：finishWithTicket(209) ── gen/attempt 匹配 → inflight=false，消费 rerun
  ├─ 异常/panic：settler.settle(96) ── Once 保证恰好一次收尾
  └─ 管理变更：coordinateSource → invalidateLocked(109) ── gen++, cancel(),
        inflight=false, rerun=false（旧票据 finish/commit 因 gen 不符 no-op）
  commitIfRoundValid(247) ── 线性化提交点（见 ③）
```

**Round（coord.go:147-155, round_lifecycle.go）**
```
roundBegin(18): activeRound=nil → roundSeq++ → rd{valid=true, sealed=false, members={}}
  → roundRegister(45): activeRound==rd && !sealed && valid → members[id]={baseURL,gen}
  → roundSeal(70): sealed=true（members 只读）
  → roundEnd(85)/管理侧 commit(): valid=false → activeRound=nil
  任何注册/提交在 sealed 或 !valid 后返回 false。
```

### 3.3 M1/M2/M3 对现有并发屏障的影响比较

| 模型 | 任务书定义（§6.2） | 与现状的关系 | B 线裁定 |
| --- | --- | --- | --- |
| M1 | Node 单飞 + Endpoint 顺序探测，每 Node 1 | **最接近现状**：`sourceSlot.inflight` 就是 Node(=Source) 级单飞（coord.go:70-81），`probeAll` 内按 kind 并发（p0_1_pipeline.go:36-58）而非按 Endpoint。但现状**没有 Endpoint 概念**，无 Endpoint 顺序探测逻辑 | 候选倾向可保留，但必须先补 Endpoint 选择与顺序、失败切换时序（§6.5 R2.1-02）、旧迟到拒绝，不可直接宣称"现状即 M1" |
| M2 | Node 协调 + Endpoint 独立 slot，每 Endpoint 1 | 现状无 EndpointSlot；`sourceSlots` 按 SourceID 懒创建（coord.go:39-48） | **被 B-02/B-03/B-04 阻断**：roundRegister 覆盖注册、无 committed 一次性提交、双层代次未分，均须先冻结 |
| M3 | Node 协调 + 有限并发竞争，每 Node K | 现状 `e.opt.Concurrency` 是**全局** goroutine 上限（runner.go:351，默认 8），无 `K_node`、无单票原语 | **被 B-01/B-02/B-03/B-04 + B-09 阻断**：动态分母 + 覆盖注册 + 无提交位会让多任务竞争产生双票 |

任务书 §6.2 明确 M3 是候选偏好、未证明前不得采用；§24.6.3 要求 M1/M2/M3 比较与竞态断言只写报告。B 线结论：**当前基线只验证了"单 Source 单飞 + Round 单成员 + 票据化提交"，尚不足以支撑任何多 Endpoint 模型冻结**。

---

## 4. 问题清单

---

### B-01 【P1】consensus 分母被调用方预筛动态缩小，冻结参与集合 `rd.candidates` 是死数据

- **文件:行号**：`internal/runner/runner.go:610-634`（consensus）、`runner.go:375-385`（调用方预筛）、`runner.go:626-630`（自述）、`round_lifecycle.go:25-31`（`rd.candidates` 构造）；`coord.go:289-293`（`epochSnapshot`）。
- **执行路径与状态转换**：`Run(tier>=3)` → `roundBegin(selected)` 冻结 `rd.candidates` → phase1 fanout → `roundSeal` → 共识阶段 `runner.go:381` 对 `pendings` 逐项 `p.sl.epochSnapshot() == p.token.runGen` 预筛，**失效 Source 整票不进入 `votes`** → `consensus(votes, …)` 用 `len(votes)` 作分母 → `bestN*2 > len(items)` 判定。
- **证据（命令 + 真实输出）**：
  - `grep -rn '\.candidates' internal/runner/*.go | grep -v _test.go` → 只有注释、`coord.go:149` 声明、`round_lifecycle.go:25/26/31` 构造，**生产代码无任何读取**。
  - `/opt/data/cache/tools/go/bin/go run line-B/denominator_demo.go`（镜像 `runner.go:610-634` 语义）：
    ```
    consensus([A,A,"",""]) = ""  (denominator=4, threshold=3)
    consensus([A,A])       = "A" (denominator=2, threshold=2)
    frozen-denominator check: candidates=4 votesA=2 accepted=false (needs 3)
    ```
- **影响范围**：任务书 §6.6 冻结清单第 5 条要求"分子与分母必须基于**同一份冻结参与集合**"。现状 `consensus()` 内部分母 `len(items)` 被 3.5.26 冻结，但调用方把 `items` 从冻结的 `rd.candidates` 缩成动态通过预筛的票数 → 4 候选中 2 个探测期间失效、剩 2 票相同即被钉死（`2*2>2`），而按冻结分母 4 应拒绝（`2*2=4<=4`）。`consensus_fixed_test.go` 只在函数内部固定分母，无法拦截调用方的缩小。M2/M3 多 Endpoint 时若一个 Node 的多 Endpoint 结果分别进入 `votes`，分母/分子会进一步漂移，直接破坏"一 Node 一票"。
- **修订建议**：冻结参与集合口径——把分母固定为 `rd.candidates`（或明确的"参与票集合"快照），分子只在该集合内计数；缺席/超时/失败/无效票的语义须按 §6.6 清单第 3 条先分类再定分母。让 `consensus` 接受"冻结集合 + 票映射"而非可变的 `items` 切片。删除或真正使用 `rd.candidates`。
- **不确定性**：`epochSnapshot` 预筛是 3.5.26 已验收的"局部有效性"语义（`runner.go:627-630` 自述），任务书将其列为"已冻结现状"；本条是**相对 §6.6 G1 冻结清单的设计缺口**，而非 3.5.26 既有 bug。跨 Source 原子快照本就不在 3.5.26 承诺内。

---

### B-02 【P1】`roundRegister` 以 sourceID 为 key 无条件覆盖先注册成员，违背"每 Node 每 Round 一次注册"

- **文件:行号**：`internal/runner/round_lifecycle.go:59`（`rd.members[id] = roundMember{...}`）、`round_lifecycle.go:45-66`（全文）；调用点 `p0_1_pipeline.go:100-103`。
- **执行路径与状态转换**：`collectOneWithRound` → `tryStartTicket` 成功（attempt++）→ 持 `sl.mu` 调 `roundRegister` → `activeRound==rd && !sealed && valid` → **无条件写 `members[id]` 并 `tk.bound=true` 返回 true**。同一 id 第二次注册不会检测 `members[id]` 已存在，直接覆盖。
- **证据（命令 + 真实输出）**：`read_file round_lifecycle.go:45-66` 显示无 `if _, exists := rd.members[id]; exists { return false }`；`grep -n 'members' internal/runner/*.go | grep -v _test.go` → 生产仅 `coord.go:173`（读）与 `round_lifecycle.go:59`（无条件写）。现有 `coord_test.go:275-316 TestRoundLifecycle` 只注册 id=1 与 id=2（不同 id），`coord_test.go:145-191` 七类拒绝**无"已注册成员再注册"用例**。
- **可复现竞态场景（只写报告，不建 `_test.go`）**：
  1. Round R 未 seal，Node N 的成员 `members[N]={baseURL_old, gen=G}` 已由任务 T1 注册，T1 在 `probeAll` 网络阶段。
  2. 管理侧对 N 提交变更 → `invalidateLocked`（coord.go:109）`gen++`、`cancel()`、`inflight=false`，但 T1 goroutine 尚未退出（ctx cancel 不保证立即返回）。
  3. `Wake`/`dispatchRerun` 触发 T2：`tryStartTicket` 成功（attempt++），再次 `roundRegister(R, N, baseURL_new, gen=G+1)` → **覆盖 `members[N]`**，返回 true。
  4. T1 提交时 `commitIfRoundValid` 第③步 `m.gen != tk.member.gen`（G+1≠G）拒绝 T1 —— 这一层安全；但 T2 票据成为唯一成员。
  5. 若覆盖发生在 `gen` 相同、`attempt` 不同（rerun 在 seal 前被派发）的路径，`m.gen==tk.member.gen && m.baseURL==tk.member.baseURL`，**T1/T2 两个票据都能通过第③步**，且 `commitIfRoundValid` 不比较 `attempt` 是否已提交 → 同一 Round 双次提交。
- **影响范围**：任务书 §6.5 R2-10 要求"第二个 Endpoint 的注册必须返回 false"，§6.6"每 Node 每轮最多一个成员"。现状在单飞下同 id 双注册罕见，但 M2 多 Endpoint 并发注册会直接触发；结合 B-03 破坏 Node 单票。
- **修订建议**：`roundRegister` 加 `if _, exists := rd.members[id]; exists { return false }`（先注册优先）；把 `attempt` 纳入成员票据，提交守卫校验 `tk.attempt` 与成员绑定的唯一任务身份。明确注册发生在 Endpoint 选择之前还是之后（§6.5 R2.1-02）。
- **不确定性**：3.5.26 单飞 + `invalidateLocked` 清 `inflight` 使窗口较窄；未构造能稳定触发"同 gen 不同 attempt 在 seal 前双注册"的现成测试（属 G1 待冻结场景）。

---

### B-03 【P1】`commitIfRoundValid` 无 Node 级"每 Round 已提交"一次性状态

- **文件:行号**：`internal/runner/coord.go:247-284`（全文）、`coord.go:147-155`（`round` 结构）、`round_lifecycle.go:29-38`（构造）。
- **执行路径与状态转换**：`commitAndFinish`（`p0_1_pipeline.go:145-179`）→ `p.sl.commitIfRoundValid(gen, attempt, tk, fn)` → ① `sl.gen==gen && sl.attempt==attempt` ② `rd.id==tk.id && rd.valid` ③ `memberTicket(tk.sourceID)` 且 baseURL/gen 匹配 ④ `m.gen==sl.gen` → 执行 `fn`（AddCheck/TouchProbe/CommitHubProbe 至 COMMIT）。`round` 结构字段：id/candidates/ruleVersion/members/barrier/sealed/valid —— **无 committed/voted 集合，无 per-member 提交位**。
- **证据（命令 + 真实输出）**：`grep -n 'committed\|committedOnce\|voted' internal/runner/coord.go internal/runner/round_lifecycle.go` → 仅 `commitIfRoundValid` 的返回值命名（`accepted/committed`），无状态位；`coord_test.go:195-229 TestCommitIfRoundValidAccepts` 只测单次调用 `calls==1`，无二次提交测试。
- **影响范围**：任务书 §6.6 1415-1424"Node 级结果提交：每 Round 只能成功一次；线性化点为 `commitIfRoundValid`"。当前线性化点只校验身份/代次/票据，**不校验是否已提交**。在 B-02 覆盖场景或 M3 竞争下，两个有效票据可各自提交 → 同一 Round 重复投票、重复写 checks/health/status。这是"一 Node 一票"的核心缺口。
- **修订建议**：在 `round`（或成员票据）增加 `committed map[int64]bool`（barrier 写锁保护），`commitIfRoundValid` 在 barrier 临界区内检查并置位，保证每 Node 每 Round 恰好一次线性化提交；提交位与 `attempt` 绑定，旧任务不得清除新任务提交位。
- **不确定性**：3.5.26 路径中 `settler.once` 保证单任务只提交一次，且 `finishWithTicket` 防 ABA，故单任务不会双提交；缺口只在"多任务同 Node 同 Round"时暴露——这正是 M2/M3 要引入的场景。

---

### B-04 【P1】Node/Endpoint 双层代次不可互替未实现：提交守卫只有单层 Source gen + Host policy_gen

- **文件:行号**：`internal/runner/coord.go:19-27`（`sourceSlot` 单 gen/attempt）、`coord.go:135-139`（`roundMember{baseURL,gen}`）、`coord.go:177-185`（`roundTicket{rd,id,sourceID,member,bound}`）、`coord.go:252-278`（守卫四步）；`internal/store/hubcommit.go:149-155`（BaseURL 守卫）、`hubcommit.go:720-749`（policy_gen 守卫）；`internal/endpoint/endpoint.go:45-51`（Endpoint 无 ID/gen）；`internal/store/schema/canonical.sql`（无 endpoint/node 表）。
- **执行路径与状态转换**：票据身份 = `(sourceID, runGen, attempt, baseURL, gens{host→policy_gen}, roundTicket{rd,id,sourceID,member{baseURL,gen},bound})`。`commitIfRoundValid` 同时验证：槽位 gen/attempt（Node=Source 层）、Round 成员 baseURL/gen（地址层）、Store 事务内 `BaseURLSnapshot==cur.BaseURL` 与 `policy_gen` 匹配（Host 层）。**没有独立 Endpoint ID / Endpoint generation 维度**。
- **证据（命令 + 真实输出）**：
  - `grep -rn 'endpoint_gen\|node_gen\|node generation\|Endpoint generation' internal/` → 无匹配（仅任务书/文档有）。
  - `grep -n 'Version =' internal/version/version.go` → `const Version = "3.5.26"`；`canonical.sql` 中 `grep -i 'endpoint|node'` → 0 匹配。
- **影响范围**：任务书 §6.4/§6.5 要求五层身份（Node gen、Endpoint gen、task attempt、Round ID、Endpoint selection identity），提交守卫须**同时**验证 Node 身份+Node gen 与 Endpoint 身份+Endpoint gen。现状若 M2 让 Node 与 Endpoint 共用 `slot.gen`：只检查 Node gen 会放行"被删除/改址 Endpoint 的迟到结果"（§6.4 明确禁止）；只检查 Endpoint gen 会放行"Node 整体状态变化后的旧结果"。Store 层 `BaseURLSnapshot` 是字符串地址快照，无法区分"同 Origin 删后重加的新 Endpoint"。
- **修订建议**：引入独立 NodeSlot/EndpointSlot（任务书 §6.3），票据扩展 NodeID/NodeGen/EndpointID/EndpointGen/EndpointOrigin/TaskAttempt/Bound（§6.5）；`commitIfRoundValid` 线性化校验改为同时覆盖两层身份与代次。不得用 `context.CancelFunc` 代替写入准入（现状已遵守，coord.go:13）。
- **不确定性**：任务书 §6.4 自述"本条为 G1 待冻结的设计不变量，不是 3.5.26 既有实现事实（现状仅见 sourceSlot 的 Node 级 gen/attempt）"——本条按"G1 必答缺口"记录，非既有生产 bug。

---

### B-05 【P2】Node/Endpoint 双层健康状态机不存在，M2 复用现有表存在反向写回风险

- **文件:行号**：`internal/store/sources.go:80-82`（`HealthFails`）、`sources.go:124-180`（`source_health`/`source_health_scope` 写入与读取）、`internal/store/commit.go:225-234`（`CommitHubProbe` 内 health 写入）、`hubcommit.go:240-257`（Node 级 status 计算）。
- **执行路径与状态转换**：`CommitHubProbe` 对 `in.Results` 每个 kind 调 `noteProbeConn(sourceID, Family(k), r.OK, now)` → 写 `source_health`（Source 级 + family/scope）；`computeHubStatus` 按 Source 聚合算最终 status。**无 Endpoint 级健康表、无 Node 聚合层**。
- **证据（命令 + 真实输出）**：`grep -rn 'health' internal/store/schema/canonical.sql` → `source_health`、`source_health_scope`、`source_health_archive` 均为 Source 维度；`endpoint` 包只做解析（`endpoint.go:9` "本包只做解析与规范化，不做网络访问"）。
- **影响范围**：任务书 §4.5 D2/§11 要求 Endpoint 独立健康 + Node 聚合健康两层，禁止 Node 聚合反向写回 Endpoint。M2 若直接把 `source_health` 当 Endpoint 健康复用，Node 聚合状态会被写回 Endpoint，造成状态污染；"A 失败 B 成功不得简单判 Node 失败"无法表达。
- **修订建议**：设计独立 Endpoint 健康表与 Node 聚合规则（哪些 Endpoint 结果影响 Node、独立门槛、实时/持久化）；明确禁止 Node 聚合写回 Endpoint 的代码契约。
- **不确定性**：属 G1 待冻结设计项，非 3.5.26 缺陷。

---

### B-06 【P2】M1/M2/M3 并发配额三层未落地，全局/Node/Endpoint 上限无证明

- **文件:行号**：`internal/runner/runner.go:351`（`sem := make(chan struct{}, e.opt.Concurrency)`，默认 8，见 `runner.go:49-51`）、`coord.go:70-81`（`tryStartTicket` 单飞）、`p0_1_pipeline.go:36-58`（`probeAll` 按 kind 并发）、`p0_1_engine.go:123-175`（`launchProbe`/`dispatchRerun`）。
- **执行路径与状态转换**：`Run` fanout 受 `e.opt.Concurrency` 全局信号量约束；`launchProbe`/`dispatchRerun` 走独立 goroutine，**不经 sem**；per-Source 单飞由 `inflight` 保证。
- **证据（命令 + 真实输出）**：`grep -n 'Concurrency\|sem :=' internal/runner/runner.go` → `runner.go:34` 注释、`49-51` 默认 8、`351` sem；`p0_1_engine.go:128/156` 直接 `go func(l lease)`。
- **影响范围**：任务书 §6.2 三层配额（`N_global` 全局、 `K_node` 候选 2、单 Endpoint 1）均未实现；"一个 Node 的多个 Endpoint 不挤占其他 Node 的调度公平性"、"多 Node 同时故障切换有全局 fanout 限制"无法证明。现状接近 M1 的 Node 单飞，但缺 Endpoint 维度。
- **修订建议**：按三层模型分别定义获取/释放/失效语义；全局配额在**所有**入口（含 Wake/rerun）统一获取，且"取消不等于释放"（goroutine 实际退出后才释放）。
- **不确定性**：属 G1 待冻结；3.5.26 单 Source 模型下 `Concurrency` 只约束 Run fanout，是已知简化。

---

### B-07 【P2】`AddSourceHost` 主动放弃 Round guard，管理侧与 Round 屏障不构成完整线性化顺序

- **文件:行号**：`internal/runner/manage.go:194-203`（`coordinateSource(id, false, …)`）、`manage.go:36-39`（注释 C8）、`internal/store/store.go:901`（`policy_gen=policy_gen+1`）、`hubcommit.go:742-744`（policy_gen 守卫）。
- **执行路径与状态转换**：`AddSourceHost` → `coordinateSource(withRound=false)` → 持 `sl.mu` 执行 Store 事务（`policy_gen++`）→ `invalidateLocked()`（gen++/cancel/清 inflight）→ **不取 roundGate/barrier** → 不置 `rd.valid=false`。而提交方 `commitIfRoundValid` 走 `sl.mu → barrier.RLock`，不取 gate。
- **证据（命令 + 真实输出）**：`grep -n 'withRound' internal/runner/manage.go` → `AddSourceHost` 行 197 传 `false`（唯一 false 入口）。
- **影响范围**：Round 成员的 Host 策略在探测期间被 `AddSourceHost` 改变时，内存侧 Round 仍 `valid=true`；Store 层 `policy_gen` guarded UPDATE 与 `BaseURLSnapshot` 兜底能拒绝 caps 写入，但 `rd.valid` 未失效意味着其他不依赖 policy_gen 的写入路径缺少屏障。任务书 §6.7 要求"失效方和提交方存在明确的线性化顺序"，此处顺序不完整。
- **修订建议**：评估 `AddSourceHost` 改为 `withRound=true`（C8 原裁定需复核）；或在 Store 守卫外补内存侧 Round 失效，保证任何改变身份/策略的管理操作都经 barrier 写锁。
- **不确定性**：C8 裁定明确"不取 Round 共享许可"，可能有 Store 层兜底的等价性论证，B 线未读取该裁定全文，标为待确认。

---

### B-08 【P2】取消不等于释放：旧任务 goroutine 与配额/重跑信号回收不完整

- **文件:行号**：`internal/runner/coord.go:109-118`（`invalidateLocked` 立即 `inflight=false, rerun=false, cancel()`）、`p0_1_pipeline.go:126-133`（`ctx` 超时 + `setCancelWithTicket`）、`p0_1_engine.go:96-108`（`settler.settle`）、`manage.go:165-181`（`Wake`）、`p0_1_engine.go:123-175`（`launchProbe`/`dispatchRerun`）。
- **执行路径与状态转换**：管理变更 → `invalidateLocked` 取消 ctx 并立即释放 slot 所有权（`inflight=false`），旧 goroutine 可能仍在 `probeAll` 网络阶段；新任务可立即 `tryStartTicket` 启动。`finishWithTicket` 对旧票据 no-op（gen 不符），旧任务的 `rerun` 被清，不会误派发——这部分正确。但旧 goroutine 仍占 Run fanout 的 sem 直到退出；`launchProbe`/`dispatchRerun` 起的 goroutine 则不占 sem。
- **证据（命令 + 真实输出）**：`read_file coord.go:109-118` 显示失效立即清 `inflight`；`p0_1_engine.go:128/156` 独立 goroutine 无 sem。
- **影响范围**：任务书 §6.2"旧任务失效但 goroutine 未退出时仍计入配额"、"取消不等于释放"未完全满足；M3 有限竞争下可能出现实际并发超过 `K_node`。
- **修订建议**：配额释放点绑定到 goroutine 实际退出（而非 cancel 调用）；所有入口统一经过全局配额原语。
- **不确定性**：ctx cancel 后网络返回通常很快，但无硬上限；未构造超时注入场景量化。

---

### B-09 【P2】关键竞态场景缺少测试防线（同 id 重注册、同 Round 双提交、冻结分母）

- **文件:行号**：`internal/runner/coord_test.go:275-316`（`TestRoundLifecycle` 仅不同 id）、`coord_test.go:145-229`（七类拒绝/单次提交）、`consensus_fixed_test.go:9-25`（仅函数内分母）、`consensus_test.go:7-30`。
- **证据（命令 + 真实输出）**：`go test ./internal/runner/ -run 'TestConsensus|TestRound|TestCommitIfRoundValid|TestTryStart|TestSlot' -count=1` → `ok ... 0.038s`；`go test -race ./internal/runner/ -run 'TestCommitIfRoundValid|TestRoundLifecycle|TestP0_1' -count=1` → `ok ... 1.640s`（现有测试通过，但不覆盖上述竞态）。
- **影响范围**：B-01/B-02/B-03 的缺口不会被现有门禁拦截；M2/M3 实施后无回归保护。
- **修订建议**：在 G1/G2 增补报告所列竞态断言（只写报告、不建 `_test.go` 由本线执行）；重点：同 id 二次注册返回 false、同 Round 二次提交被拒、冻结参与集合分母。
- **不确定性**：任务书 §24.6.3 明确本线不创建 `_test.go`，故仅记录断言建议。

---

## 5. 无法确认事项（单列）

1. **3.5.27 生产实现是否存在**：代码基线版本常量为 `3.5.26`（`internal/version/version.go:13`），Schema 无 Node/Endpoint 表，Runner 无 EndpointSlot。任务书 §0.5/§157 明确"设计修订阶段，尚不能据此认定 3.5.27 生产实现存在新增代码缺陷"。**本线全部发现均为"设计缺口 / G1 待冻结"，不能等同于 3.5.27 生产 bug。**
2. **C8 裁定的完整等价性论证**：`AddSourceHost` 不走 Round guard 是否由 Store 层 policy_gen 守卫完全等价覆盖（B-07），未读取裁定全文。
3. **多 Endpoint 模型的实际时序**：Endpoint 选择在注册前还是后（§6.5 R2.1-02）尚未冻结，B-02 的"同 gen 不同 attempt 双注册"场景依赖具体时序，无法在当前代码上稳定复现。
4. **双层代次/健康的具体字段与归属**：Node/Endpoint ID、gen 的存储层设计属 G1 冻结产物，当前无代码可验证。
5. **跨进程一致性**：单实例部署假设（coord.go:16）下内存代次只保证单进程顺序；多实例/多进程部署的提交守卫行为无法从本基线证明。
6. **未读取 A/C 线任何中间报告**；本线结论仅基于冻结任务书 §6/§13.4/§24.6.3 与 wt-B 真实代码。

---

## 6. 验证命令汇总（全部只读，worktree 保持干净）

```
git -C <wt-B> rev-parse HEAD                      → 7a3985cae60f6a3ff9374d0ddcc32224c007e88a
git -C <wt-B> cat-file -t 1f72046… / 317d566…    → commit / blob
git -C <wt-B> hash-object taskbook-frozen.md      → 317d566b3aede8eea37b324cdc3bd71c509abb3d
sha256sum taskbook-frozen.md                      → eb2717335ae11adf2a02…
git -C <wt-B> status --porcelain=v1               → 空（多次核验）
go test ./internal/runner/ -count=1               → ok (7.715s)
go test -race ./internal/runner/ -run 'TestCommitIfRoundValid|TestRoundLifecycle|TestP0_1' -count=1 → ok (1.640s)
go run line-B/denominator_demo.go                 → 见 B-01 输出
```

（Go 路径：`/opt/data/cache/tools/go/bin/go`，go1.27.3 linux/amd64；由 `line-B/` 独立目录运行，产物不落 worktree。）

**问题等级统计：P0=0，P1=4（B-01…B-04），P2=5（B-05…B-09）。**
