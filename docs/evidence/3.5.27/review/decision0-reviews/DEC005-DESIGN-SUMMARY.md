# DEC-005 Runner 执行所有权/fencing 三方审查综合汇总（供裁决，非批准）

- 冻结输入：代码 7a3985ca；任务书 1f72046f/blob 317d566b（正文 sha256 eb2717335ae11adf）；DEC-004 定稿记录（含附录 A/B，git blob 08d28ae4…，sha256 ab157043…）；G 设计记录（git blob c58fddaf…，sha256 ee23c410…）。共同输入三 worktree 哈希一致，代码树=基线。
- 编排：3 个独立 worktree（dec5-a/b/c），detached 冻结基线，互不读报告。主控抽查要害锚点（见 §2），不以自报为验收。
- 原始报告归档：dec5-archive/DEC005-DESIGN-A/B/C.md（复制前后 SHA 一致）；共同输入快照 dec5-archive/inputs/。
- 边界：只做设计审查与记录；未改代码/测试/Schema/DB、未改 DEC/G1 状态、未提交推送。DEC-003/004/010 保持 OPEN（DEC-004 设计已 PASS 但状态文件未改）。

## 1. 一句话结论
冻结代码没有任何持久化执行所有权：`sourceSlot.gen/attempt`、`roundGate/activeRound/roundSeq`、Engine 三态/lease、HostProbe probeState 全为进程内状态；源码 coord.go:16 明示"单实例部署假设"。 fencing/node_gen/endpoint_gen/relation_instance_id 在 Runner 写路径 0 命中（裸 `fencing` 全树 1 命中在 docs/3.5.2-a2-design.md:262 历史设计文档、非 Runner 代码；`owner` 命中属 Gateway 调度层 lease/claim，与 Runner 执行所有权不是同一概念）。双进程重叠或重启后，旧进程票据可越过现有 DB 守卫写入。DEC-005 须定义 DB 持久、跨重启单调不可复用的执行所有权代次与写事务内 fencing 守卫，与 DEC-004 的 Node/Endpoint generation、G 的 relation_instance_id 正交叠加。

## 2. 主控抽查（实际执行）
| 断言 | 方式 | 结果 |
|---|---|---|
| 进程内状态 + 单实例假设 | `git show 7a3985ca:internal/runner/coord.go` 16/19-27 | 属实：coord.go:16 单实例假设；gen/attempt/inflight/rerun/cancel 均为进程内 |
| 持久化执行所有权守卫 0 命中 | `git grep fencing/node_gen/endpoint_gen/relation_instance_id` | 属实：Runner 写路径 0 命中；裸 `fencing` 全树 1 命中在 docs/3.5.2-a2-design.md:262（历史设计文档，非 Runner 代码）；owner 命中属 Gateway 层（scheduler/lease、unified/claim），非 Runner 执行所有权 |
| commitIfValid 只校验 gen | coord.go:225-235 | 属实：仅 `sl.gen != gen`；而 commitIfRoundValid:247-255 同时校验 gen+attempt（两路径守卫不一致） |
| roundRegister 覆盖式赋值 | round_lifecycle.go:56/59 | 属实：`rd.members[id] = roundMember{...}`，sealed/valid 在 :56 检查；单票靠结构约束非注册函数 |
| 三份报告落盘、SHA 一致、worktree 仍在基线 | ls + sha256 + git rev-parse | 属实 |

## 3. 三方交付
| Agent | 报告 | 核心 |
|---|---|---|
| A 生命周期 | DEC005-DESIGN-A.md（23KB） | 进程内状态清单；epoch 启动/重启/崩溃恢复/接管语义；L1–L5 线性化点；全局 epoch 启动递增被否；正交关系 |
| B fencing | DEC005-DESIGN-B.md（30KB） | fencing token 比较模型；四类交错时序表；单活/多实例/主备三模型并列；三写点归属；19 代码事实/19 设计建议/15 待裁决 |
| C attempt/Round | DEC005-DESIGN-C.md（38KB） | finish ABA；sealed vs valid 区分；Node 单票三层结构保证；Endpoint 删除重建 ABA 未闭合；Retry 守卫缺口；§6.6 映射表 |

## 4. 已证实事实（代码事实，冻结基线）
1. 进程内状态全量：`sourceSlot.gen/attempt/inflight/rerun/cancel`（coord.go:19-27）、`roundGate/activeRound/roundSeq`（runner.go:78-80）、Engine 三态/lease（p0_1_engine.go:16-60）、HostProbe probeState（hostprobe.go:105-112）；重启后 slot 归零 gen=0/attempt=0，与旧票据构成 ABA。
2. 源码明示单实例假设：coord.go:16"内存代次只保证单进程内顺序"；dblock 的 flock 是 OS/目录级锁，非 DB 可校验 epoch。
3. 无持久化执行所有权：fencing/node_gen/endpoint_gen/relation_instance_id 在 Runner 写路径 0 命中；owner 命中为 Gateway 调度层。
4. 写守卫不一致：`finishWithTicket(gen,attempt)`（coord.go:209-214）和 `commitIfRoundValid`（:247-255）双维校验；但 `commitIfValid(gen, fn)`（:225-235）只校验 gen、不校验 attempt（非 Round 路径缺口）。
5. Round seal 语义：`sealed` 只封注册、`valid` 才管提交；`commitIfRoundValid` 不读 sealed（round_lifecycle.go:56/59）；迟到提交由 gen 门 + rd.id/valid + 成员票据回验 + barrier.RLock 覆盖到 COMMIT 拒绝。
6. Node 单票非注册函数保证：roundRegister 覆盖式赋值（:59）；实际靠 tryStartTicket 单飞 + fanout 单 goroutine + 提交时成员回验三层结构。
7. Endpoint 删除重建 ABA 未闭合：票据/Schema 均无 endpointID/gen/origin/relation_instance_id；api/hosts.go:88/115/145 三条管理 API 直写 Store 绕过协调器（内存 gen 不增）。
8. Retry 守卫缺口：`BEGIN IMMEDIATE` 线性化与 rec.gen+registry_host_gen.gen 已有，但缺 policy_gen/digest/endpoint/relation/attempt；两个 gen 变量共用同一 r.Gen 来源不构成双代次守卫。
9. commitWithToken 三写点分离：AddCheck（独立 SQL）/TouchProbe（独立 SQL）/CommitHubProbe（自身单事务）分开执行，仅后者开 BEGIN IMMEDIATE，外围 sl.mu 不能代替 DB 守卫（DEC-004 附录 B B1-5 已记）。

## 5. 候选模型（设计建议，均未确认）
### 5.1 运行模型（三选一，主控不预选）
- 单活：flock + 启动接管，fence 仅接管时递增；需 DB 可验证独占所有权。
- 多实例：per-slot owner + 租约，需放宽 dblock 语义；提交时验证当前实例仍有有效写入权。
- 主备：显式切换推进 fence，旧主提交被 DB 守卫拒绝。
- 共同底线：fencing token 必须 DB 持久、跨重启单调、不可复用；禁止"每进程启动全局 +1"（G §12.1 / DEC-004 A5）。

### 5.2 epoch 生命周期（A）
- L1 所有权取得（DB 线性化事务）→ L2 票据发布（提交后）→ L3 结果写入守卫（与 node_gen/endpoint_gen/relation_instance_id/credential/policy 同事务完整比较）→ L4 撤销/租约到期 → L5 DEC-008 迁移约束。
- epoch 与 Node/Endpoint gen、relation_instance_id 互不触发、互不替代，提交守卫同时全覆盖。

### 5.3 fencing 守卫（B）
- 逻辑比较 `ticket.fence >= cur_fence` 且 `owner_id` 匹配（`>=` vs `>` 幂等语义待裁决），与实际写事务 `BEGIN IMMEDIATE` 内。
- 校验顺序：票据完整 → 进入事务 → node_gen → endpoint_gen+快照 → relation_instance_id → credential/policy → fencing+attempt → 写入。
- 三写点归属：AddCheck→Endpoint 诊断路径（现无守卫，缺口）；TouchProbe→Node 级 probe_at（现无 CAS）；CommitHubProbe→Node 级 Round 结果提交（追加 fence）。

## 6. 冲突与分歧
1. **运行模型**：单活 vs 多实例 vs 主备——主控不预选，待裁决。
2. **fence 粒度**：全局 epoch vs 每实例+租约——影响多实例误废止与接管正确性。
3. **幂等语义**：`fence >= cur` vs `> cur`——影响同 owner 内重试幂等与跨 owner 严格性。
4. **三写点处理**：合并单事务 vs 各自独立守卫——影响原子性主张与实现成本。
5. **非 Round 路径 attempt 缺口**：commitIfValid 只校验 gen（代码事实），是否统一双维待裁决。
6. **物理载体**：fence/owner/lease 载体归 DEC-003、AUTOINCREMENT 表纳入 DEC-008 S1–S8；本轮不指定表结构。

## 7. 待裁决问题（交用户）
1. 运行模型：单活/多实例/主备选哪个（或按部署模式分别定义）。
2. fence 载体与语义：全局单调 vs 每实例+租约；初值、溢出、`>=`/`>` 幂等。
3. fencing 守卫线性化点：与实际写事务 BEGIN IMMEDIATE 的绑定；与 DEC-004 A4 八项守卫的顺序。
4. 三写点归属：AddCheck/TouchProbe/CommitHubProbe 是否合并单事务、各自守卫集合。
5. 非 Round 路径 commitIfValid 是否补 attempt 校验；finish ABA 的双维是否统一。
6. Round 生命周期：epoch 变化/Owner 丢失与 sealed/valid 的关系；迟到结果拒绝链。
7. Node 单票结构约束如何冻结为可验收条款（覆盖式注册 + 三层保证）。
8. Endpoint 删除重建 ABA 与 API hosts.go 直写路径如何纳入 fencing 覆盖。
9. 进程级故障（强制退出/超时/迟到提交/双进程重叠）的补偿扫描与租约参数。
10. DEC-003/008 依赖边界：fence 物理载体与 AUTOINCREMENT 纳入门禁如何表达为约束而非裁决。

## 8. 边界声明
- SUMMARY 只综合三方证据，不选择运行模型、不形成 DEC 批准、不进入实现。
- A/B/C 原始报告只读保留；未改代码/测试/Schema/DB/任务书/decision-register/三份状态文件；未提交推送。
- 治理状态：DEC-003/004/005/010 状态文件未改（DEC-004 设计闭合 PASS 已裁决但未写状态文件）；DEC-008 设计闭合 PASS（S1–S8 NOT RUN、代码未授权）；DEC-009 APPROVED；G=C 已验收；G1-5 BLOCKED；G1 未 PASS；G2/生产/测试/Schema/DB 未授权。
