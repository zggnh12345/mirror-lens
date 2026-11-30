# DEC-005 Runner 执行所有权/fencing 拟议设计记录（待裁决，非批准）

- 层级：任务书（1f72046f）> 本记录。本记录只整理拟议语义，不构成 DEC-005 批准、不解除 G1-5、不授权实现。
- 冻结输入：代码 7a3985ca；任务书 1f72046f/blob 317d566b；DEC-004 定稿（含附录 A/B）；G 设计记录。来源：DEC5-A/B/C 三方独立审查 + 主控抽查（详见 DEC005-DESIGN-SUMMARY.md）。
- 状态：DEC-005 = OPEN。不得提前裁决 DEC-003/010（DEC-004 已裁决 PASS 但状态文件未改）。

## 1. 裁决目标（严格限定）
DEC-005 聚焦 Runner 执行所有权、持久化 epoch、任务 fencing 与跨进程并发安全。根本问题：当前 `sourceSlot.gen`、`attempt`、`Engine.activeRound`、`roundSeq` 均为进程内状态，进程重启或双进程短暂重叠时无法证明旧任务已失去数据库写入资格。必须逐项覆盖：Runner epoch 生命周期、Owner fencing、Task attempt、Round 生命周期、Node 单票、Endpoint 票据、Retry、进程级故障。不得提前指定物理表结构；先比较所有权与 fencing 模型，再裁定载体与线性化点。

## 2. 已证实基线（代码事实）
- 进程内状态全量：sourceSlot.gen/attempt/inflight/rerun/cancel（coord.go:19-27）、roundGate/activeRound/roundSeq（runner.go:78-80）、Engine 三态/lease（p0_1_engine.go:16-60）、HostProbe probeState（hostprobe.go:105-112）；coord.go:16 明示单实例假设；flock 非 DB 可校验 epoch。
- 无持久化执行所有权：fencing/node_gen/endpoint_gen/relation_instance_id 在 Runner 写路径 0 命中；owner 命中属 Gateway 调度层，非 Runner 执行所有权。
- 写守卫不一致：finishWithTicket(gen,attempt) 与 commitIfRoundValid(gen,attempt,...) 双维校验；commitIfValid(gen,fn) 只校验 gen（coord.go:225-235），非 Round 路径缺口。
- Round：sealed 只封注册、valid 才管提交（round_lifecycle.go:56/59）；roundRegister 覆盖式赋值，Node 单票靠三层结构保证。
- Endpoint 删除重建 ABA 未闭合：票据/Schema 无 endpointID/gen/origin/relation_instance_id；api/hosts.go:88/115/145 直写绕过协调器。
- Retry：BEGIN IMMEDIATE 与 rec.gen+registry_host_gen.gen 已有，缺 policy_gen/digest/endpoint/relation/attempt；两 gen 同源于 r.Gen，不构成双代次守卫。
- commitWithToken 三写点分离（AddCheck/TouchProbe/CommitHubProbe），仅 CommitHubProbe 单事务。

## 3. 拟议语义隔离（待裁决，不批准）
| 身份/版本 | 语义 | 归属 |
|---|---|---|
| Runner epoch | DB 持久、跨重启单调不可复用的执行所有权代次 | DEC-005（本记录） |
| fencing token | 写事务内比较，拒绝旧 owner 提交 | DEC-005（本记录） |
| attempt | epoch 内任务实例身份，防 finish ABA | DEC-005（本记录） |
| node_gen / endpoint_gen | 实体生命周期版本 | DEC-004 已冻结 |
| relation_instance_id | Endpoint×Host 关系实例身份 | G 已冻结 |
| credential_gen / policy_gen | 凭证/Realm Policy 版本 | 独立语义 |

各维度互不触发、互不替代；提交守卫同时全覆盖。

## 4. epoch 生命周期（A 的 L1–L5，待裁决）
- L1 所有权取得：DB 线性化事务；启动/重启/崩溃恢复/接管各需一次显式取得。
- L2 票据发布：所有权事务提交后发布；提交前 ID/token 不得进入票据。
- L3 结果写入守卫：与实际写事务 BEGIN IMMEDIATE 绑定，与 node_gen/endpoint_gen/relation_instance_id/credential/policy 同事务完整比较。
- L4 撤销/租约到期：fence 推进，旧 owner 后续提交被拒。
- L5 DEC-008 迁移约束：承载 epoch/fence 的表若用 AUTOINCREMENT 须纳入序列门禁。
- 禁止：每进程启动递增全局 epoch 而不证明旧 owner 已 fencing（会误废止其他合法实例，G §12.1 / DEC-004 A5）。

## 5. fencing 模型（B，待裁决）
- 逻辑比较：`ticket.fence >= cur_fence` 且 `owner_id` 匹配；`>=` vs `>` 幂等语义待裁决。
- 线性化点：实际写事务 BEGIN IMMEDIATE 内。
- 校验顺序：票据完整 → 进入事务 → node_gen → endpoint_gen+快照 → relation_instance_id → credential/policy → fencing+attempt → 写入。
- 三写点归属（待裁决）：AddCheck→Endpoint 诊断路径（现无守卫）；TouchProbe→Node 级 probe_at（现无 CAS）；CommitHubProbe→Node 级 Round 结果提交（追加 fence）。
- 四类故障交错时序（B 已给表）：双进程重叠、SIGKILL 强退、超时、旧进程迟到提交——每种须证明有 fencing 与无 fencing 的结果差异。

## 6. 运行模型候选（B 的三选一，不预选）
- 单活：DB 可验证独占所有权；flock + 启动接管，fence 仅接管时递增。
- 多实例：per-slot owner + 租约；提交时验证当前实例仍有有效写入权；需放宽 dblock 语义。
- 主备：显式切换推进 fence；旧主提交被 DB 守卫拒绝。

## 7. attempt/Round/票据（C，待裁决）
- finish ABA：finishWithTicket(gen,attempt) 双维 no-op 挡住旧任务清新 inflight；commitIfValid 只校验 gen 是不一致缺口，是否统一双维待裁决。
- Round sealed vs valid：sealed 只封注册、valid 才管提交；迟到提交由 gen 门 + rd.id/valid + 成员票据回验 + barrier.RLock 覆盖到 COMMIT 两道门拒绝。Epoch 变化/Owner 丢失时旧 Round 迟到结果如何被拒须冻结。
- Node 单票：roundRegister 覆盖式赋值本身不保证单票；靠 tryStartTicket 单飞 + fanout 单 goroutine + 提交时成员回验三层结构；须冻结为可验收条款。
- Endpoint 切换/删除/重建：改址/删除即时迟到提交被 BaseURL 快照 + gen++ + Round 失效挡住；删除后重建 ABA 未闭合（票据/Schema 缺维度）；API hosts.go 直写路径须纳入 fencing 覆盖。
- Retry：不得绕过 epoch/Node-Endpoint gen/关系守卫；补齐 policy_gen/digest/endpoint/relation/attempt；两 gen 同源不构成双代次。

## 8. 待裁决清单（交用户逐项裁定）
1. 运行模型：单活/多实例/主备（或按部署模式分别定义）。
2. fence 载体与语义：全局单调 vs 每实例+租约；初值、溢出、`>=`/`>` 幂等。
3. fencing 线性化点与 DEC-004 A4 八项守卫顺序。
4. 三写点归属：合并单事务 vs 各自守卫。
5. 非 Round commitIfValid 是否补 attempt；finish ABA 双维是否统一。
6. Round 生命周期：epoch/Owner 丢失与 sealed/valid 关系。
7. Node 单票结构约束如何冻结为验收条款。
8. Endpoint 删除重建 ABA 与 hosts.go 直写路径纳入 fencing。
9. 进程级故障补偿扫描与租约参数。
10. DEC-003/008 依赖边界表达为约束而非裁决。

## 9. 边界声明
- 本记录是 DEC-005 待裁决设计记录，不标 APPROVED、不写 decision-register、不改 DEC/G1 状态、不进入实现。
- 未改代码/测试/Schema/DB/任务书/decision-register/三份状态文件；未提交推送。
- 治理状态：DEC-003/004/005/010 状态文件未改；DEC-008 设计闭合 PASS（S1–S8 NOT RUN）；DEC-009 APPROVED；G=C 已验收；G1-5 BLOCKED；G1 未 PASS；G2/生产/测试/Schema/DB 未授权。

---

# 附录 A：DEC-005 十项设计裁决（追加式决议，2026-11-30）

> 本附录记录用户最终裁决。上方 §1–§9 为裁决前拟议记录，原样保留不重写。**语义方向批准，不登记 APPROVED**；不授权实现，不解除 G1-5、不构成 G2、不进 DEC-003。裁决基线：任务书 1f72046f/blob 317d566b、代码 7a3985ca，遵守任务书 §6.4–§6.8/§9.3.1/§21–§22 及 DEC-004 A4/B3。执行所有权守卫与 DEC-004 Node/Endpoint/关系身份守卫不得混同。

**总裁决：采用"单活 Runner + 持久化全局 fencing epoch + 租约接管"模型，不采用多活 Runner。**

## A1. 运行模型：单活 + Active/Standby
- 一个数据库对应一个逻辑 Runner 所有者；多进程可竞争，但任何时刻仅一个持有有效所有权。
- 备用进程在取得所有权前不得启动探测、派发任务或提交 Runner 结果；普通 API 管理操作不依赖 Runner 所有权，但须遵循持久化 generation 与关系身份约束。
- 边界：同一 NAS 主机、同一 SQLite 数据库文件的多进程竞争；不扩展为跨主机分布式集群，不把 SQLite 网络文件系统共享视为已支持部署。
- 理由：coord.go 明示单实例假设，sourceSlot/Round/attempt 均进程内，无 Active/Active 持久化协调基础。

## A2. Fencing 载体：全局 runner_epoch + owner_id + lease_until
每数据库一个全局所有权状态（不采用每实例独立 epoch）。逻辑持久化三项：runner_epoch（单调递增所有权世代）、owner_id（每次成功取得时新生成的唯一随机 Session ID，不得只用 PID/主机名/固定实例 ID）、lease_until（当前 Owner 租约截止）。
- 初始无 Owner：epoch=0；首次取得→1。
- 仅当无有效 Owner/主动释放/旧租约过期才允许取得；每次成功取得 epoch=old+1 并生成新 owner_id。
- 续租只延长 lease_until，不增 epoch；正常释放清空 Owner 与租约信息、保留 epoch。
- 进程启动本身不增 epoch；发现有效租约只能 Standby。
- epoch/owner_id/attempt 均按精确相等验证，禁止 `>=` 放行；lease_until > now 才有效，等于截止即过期。
- epoch/attempt 达存储整数上限 fail closed，禁止溢出/回绕/截断/复用。
- 明确拒绝"每进程启动递增全局 epoch"（会误废止合法持租约 Runner）。

## A3. Fencing 线性化：严格保留 DEC-004 A4 八步顺序，fencing 在第 7 步
不重排/提前插入 A4。顺序冻结：① 事务前校验 Ticket 结构完整（含 Owner token/attempt 合法结构）→ ② 进入实际写事务 BEGIN IMMEDIATE → ③ node_gen 精确相等 → ④ endpoint_gen+完整 BaseURL/Origin 快照 → ⑤ relation_instance_id → ⑥ credential_gen+digest 与 Policy 快照（Absent 独立比较）→ ⑦ Runner epoch/Owner 身份/租约有效性/当前 attempt → ⑧ 全部通过才写入。
- Commit 与 Retry 同序，Retry 不得少任何身份或执行所有权守卫。
- 成功 COMMIT 是结果写入线性化点。BEGIN IMMEDIATE 后 Owner 接管事务与 Runner 写事务不能交错：旧写事务先通过守卫则先提交，之后新 Owner 才能接管；新 Owner 先提交则旧 Runner epoch/Owner 校验失败。
- Runner 写事务不得含网络请求、不得持库事务等网络；进程内锁只管本进程，DB 事务内持久化 Owner 检查才是跨进程 fencing 权威。

## A4. 三个写点：分职责、独立线性化点，不无差别合并
| 写点 | 归属 | 守卫/语义 |
|---|---|---|
| AddCheck | Endpoint 诊断记录 | 允许多 Endpoint 独立记录；绑定 Endpoint 身份、endpoint_gen、attempt、Runner Owner |
| TouchProbe | Node 探测尝试时间 | 仅记录实际发生的探测尝试，不代表 Node 投票成功；绑定当前 Node 任务、attempt、Runner Owner |
| CommitHubProbe | Node 级结果提交 | 每 Round 每 Node 最多成功一次；Node 级提交守卫 + 结构性单票 |
- AddCheck 诊断不自行成为 Node 级投票；TouchProbe 不作 Node 健康结论、不绕过 Node 提交守卫。
- CommitHubProbe 须将 Node 单票状态变更与该次 Node 级健康/能力/状态写入放同一事务。
- 三写点各自在自己的写事务检查完整守卫；外围 sl.mu 不代替 DB 守卫。
- 保留 Tampered 双通道：AddCheck 失败但命中 Tampered 的结果可作独立安全信号交 Node 级事务，但不绕过 Node 级 Owner/身份守卫。
- Node 聚合不得直接消费所有 Endpoint 诊断历史（否则输掉单票的 Endpoint 诊断会污染 Node 状态），聚合口径与 DEC-010 一致。

## A5. 非 Round commitIfValid：补 attempt
- 统一：非 Round 检查 generation+attempt+Runner epoch+适用实体身份守卫；Round 额外检查 Round ID/有效性/Node 成员/单票资格。
- attempt 每次成功启动新任务递增，同 epoch 内不复用；比较在 A4 第 7 步，由 slot 锁覆盖写事务至 COMMIT。
- 新 Owner 用新 epoch；进程重启后 attempt 可从初始值重新起算（旧 attempt 必被旧 epoch 拒）；attempt 达上限拒绝启动新任务、不回绕。
- 不因此合并 NodeSlot/EndpointSlot；任务书 §6.4 身份层次保留。

## A6. Round 生命周期：epoch 绑定、成员先冻结、Endpoint 后选择
- Round ID = (runner_epoch, round_seq)；round_seq 为当前 Owner 内递增序号，换 Owner 后可从 1 起，非 AUTOINCREMENT 数据库身份。
- 状态：OPEN → SEALED → COMPLETE；OPEN/SEALED → INVALID。
- roundBegin 捕获候选 Logical Node 集合；先每 Node 注册一次成员（键仅 NodeID，含 Node generation），全部注册后 seal。
- 只有 SEALED && valid && runner_epoch 仍有效的 Round 可提交 Node 级结果；SEALED 后不得增删/覆盖成员。
- Endpoint 选择在 Node 成员注册之后；Endpoint A 失败可在同一 Node 成员内切 B，但须更新 Ticket 的 Endpoint 身份并递增 attempt；切换不是第二次 roundRegister，不增分母。
- 同一 Node 第二次独立注册返回 false、拒绝覆盖。
- Owner 丢失：停止派发、取消在途、本地 Round 标无效；旧 Ticket 因 epoch 不匹配/租约失效不能提交；新 Owner 必须新建 Round，不得恢复旧 Round。
- Node generation 变化只使对应 Node 旧 Ticket 失效，不动态删成员/缩小分母/临时加成员；失败/缺席/超时/无效票共识口径由任务书 §6.6 管，DEC-005 不重定义。

## A7. Node 单票：数据库结构性约束兜底
拒绝仅靠 Go map。逻辑约束（不指定物理表名）：
- Round 成员唯一身份 (runner_epoch, round_id, node_id)；同 Round 同 Node 只注册一次；Endpoint ID 不入成员唯一键。
- Node 级结果只能 pending→committed 原子转换一次，条件更新检查 RowsAffected == 1；或等价 DB 唯一约束保证同 Round 同 Node 不能写第二份有效投票。
- 单票状态转换与 Node 级结果写入同事务；唯一约束冲突/转换失败整笔拒绝。
- 验收须证明：同 Node 两 Endpoint 并发成功至多一个 Node 级结果被接受；Endpoint B 迟到结果不覆盖 Node 状态；Endpoint B 仍可经独立诊断守卫记录诊断；第二次 Node 注册不能覆盖；seal 后新增成员失败；分子分母同源于冻结候选集合，诊断条数不改分母。

## A8. Endpoint 删除重建 ABA 与 hosts.go 直写
两类失效并存，不以 Runner epoch 代替实体/关系 generation。
- Endpoint 删除/退役后 ID 不复用；相同 Origin 重新添加获新 Endpoint ID + 新关系身份；新建 endpoint_gen=1；旧健康/探测/.part 不继承；旧 Ticket 受 Endpoint ID + gen + relation_instance_id 三重守卫。
- hosts.go 直写 Store 的 Add/Remove/Enabled 必须纳入 generation-aware 持久化事务；Host 集合变化按 DEC-004 附录 B 递增 node_gen；关系增删用 relation_instance_id；Node 改名增 node_gen、Endpoint 改址遵 DEC-009。
- 边界：管理 API 不必持有 Runner Owner lease；它们属控制面写入，安全性来自同库事务内 generation/关系身份变化及 Runner 提交时 A4 守卫。Engine.Changed() 仅负责缓存通知，不再承担安全失效职责。

## A9. 进程故障与租约参数
首版固定参数（不开放 Web 配置）：Owner Lease TTL 30 秒、Heartbeat 10 秒；续租条件 owner_id+epoch 精确匹配且原租约未过期；接管条件无 Owner/显式释放/旧租约过期。调整须依据实际 DB 锁等待与故障测试证据。
- 正常关闭：停接收、取消在途、收尾后释放 Owner。
- 异常退出：Owner 保留至租约过期，新进程只能等过期后取新 epoch。
- 双进程同启：BEGIN IMMEDIATE 串行竞争，一者取得、另一者 Standby。
- 续租失败/不确定：立即停派发、取消在途、本地 Round 失效，不假定续租成功。
- 租约未过期且 DB 确认原 Owner 有效：可重确认所有权，但被取消旧任务不得恢复、须新 attempt。
- 租约过期：旧 Owner 不得续活旧 epoch，再取得须重新 Claim 产新 epoch+owner_id。
- 旧进程在新 Owner 接管后恢复：所有旧写入被拒。
- COMMIT 前崩溃由 SQLite 回滚未提交写入；COMMIT 成功不做事后补偿/反向删除。
- SQLite 边界：旧进程仍持 BEGIN IMMEDIATE 写锁时，新 Owner 不能仅凭租约到期强夺，必须等旧事务释放；租约管接管资格，DB 写锁+epoch 管互斥与 fencing；写事务必须短小、严禁网络，卡死事务有独立进程级监测与退出处理。

## A10. DEC-003 / DEC-008 依赖边界
- DEC-005 冻结执行所有权与 Round 约束，不指定物理表/字段归属/FK/CASCADE。DEC-003 后续须承接：Runner Owner 状态（epoch/owner_id/lease）、Round epoch 身份与单票约束、Node/Endpoint 两层 generation 独立载体、关系实例身份持久化与 ABA 防护、管理变更与 Runner 提交的事务内串行化。不预设表名、不提前裁定 DEC-003 的 14 张关联表迁移。
- DEC-008：runner_epoch 为 Owner 状态内单调标量、不用 AUTOINCREMENT；round_seq 不用 AUTOINCREMENT；attempt 为进程内 slot 序号、不引入独立 AUTOINCREMENT；未来 source_endpoints/关系实例表若用 AUTOINCREMENT 须纳入序列恢复覆盖与逐表验证；不改变已批准序列恢复等式、不新增第二套迁移事务；所有 Schema 变更遵守 §9.3.1 单轨/单库/单事务/原地重建。

## A11. 五项三方分歧 → 裁决条款对应表
| 分歧（RECHECK §3 五项） | 三方原始立场 | 本次裁决条款 | 结论 |
|---|---|---|---|
| 1 运行模型 单活/多实例/主备 | A/B/C 并列未选 | A1 单活 + Active/Standby，拒绝 Active/Active | 已关闭 |
| 2 fence 全局 vs 每实例+租约 | B 每实例+租约并列、A/C 未定 | A2 全局 runner_epoch + owner_id + lease（全局指本 DB 所有权域） | 已关闭 |
| 3 `>=` vs `>` 幂等 | B 用 >= 但明确待裁决、A/C 未定 | A2 epoch/owner_id/attempt 精确相等，禁止 >= 放行 | 已关闭 |
| 4 三写点合并 vs 独立 | B 不预选、A/C 分路径 | A4 三职责三独立线性化点，不无差别合并 | 已关闭 |
| 5 非 Round commitIfValid attempt 缺口 | C 建议补但待裁决、A 未提、B 记录差异不裁 | A5 必须补 attempt，与非 Round 统一双维 | 已关闭 |
五项全部落在十项裁决范围内，按本裁决关闭，不重跑三方设计审查。无超出十项范围的争议需保留 OPEN。

A11-3 精确定义（四项条件分别表达不同语义，不得笼统写成"统一用 >"）：
- 提交准入：`ticket_epoch == current_epoch`，禁止用 `ticket_epoch >= current_epoch` 放行旧票据。
- Owner 身份：`ticket_owner_id == current_owner_id`。
- 租约有效：`lease_until > now`；到期时刻相等（`lease_until == now`）即视为过期。
- 允许接管：`lease_until <= now`，或当前 Owner 已明确释放。
以上四项与 A2、A3 的裁决一致，是对第 3 项分歧"精确相等"语义的展开，不改变其余四项结论。

## A12. 最终状态与边界
- 十项设计裁决已给出；**正式 DEC-005 状态不登记 APPROVED**（用户裁定：五项分歧仅给数量、七份未提交原件未作本轮附件，用户未声称逐条审读消解，故由本对应表补齐后交用户复核）。
- 本附录为设计语义裁决记录，不授权生产代码/测试/Schema/DB/迁移实现。
- DEC-003 仍 OPEN（本裁决只给逻辑接口约束，未裁定物理载体与 14 张关联表迁移）；DEC-008 状态不变；G1-5 仍 BLOCKED、G1 未 PASS、G2 未授权；main/release/部署授权不变。
- 记录动作：仅追加本附录并更新 SHA256SUMS 当前哈希；A/B/C/SUMMARY/RECHECK 原文未重写；未改 decision-register 或任何治理状态文件；未提交推送。

---

# 附录 B：Owner 覆盖范围补充裁决（追加式，2026-11-30）

> 本附录为独立补充节，不改写附录 A、不重跑五项分歧审查。冻结基线复核：main 7a3985ca、文档提交 d69fecd（父 a5f2011）、任务书 blob 317d566b、coord.go blob 6c69eae4、p0_1_pipeline.go blob e5c1c885，均与冻结代码一致，本次文档提交未带入新生产代码。A11 五项对应关系复核通过、第三项四条件无混用。用户本轮仅审阅远端代码与任务书，未改文件、未提交。

**补充起因**：冻结代码存在两条独立后台 Runner 启动路径，且 Engine 有独立于 Run() 的维护入口，原附录 A 的 Owner 覆盖描述未把这些后台执行器明确纳入统一 Owner 管理。这不改变十项裁决，仅补齐 Owner 边界。

## B1. 已核实的代码事实（冻结基线）
1. 双启动路径：`main.go:555` 启动 `eng.Loop(ctx)`；`main.go:558-576` 独立启动 `NewHostProbeRunner(...).Run(ctx)`。后者不是 Engine 子任务，有独立 HostProbeRunner 与进程内执行状态，不经过 Engine.acquireLease()。
2. HostProbeRunner 写路径：周期启动与扫描 `hostprobe.go:155-223`；Recovery 过期物化 `MaterializeExpired`（:190-203/:198）；仓库配置对账 `ResetHostCaps`（:261-294/:284）；Host 探测 `CommitHostProbe`（:440-533/:511）；Retry 写回 `ScheduleHostProbeRetryClassified`（:558-567/:562）。
3. 写事务与守卫缺口：`CommitHostProbe` 在 hubcommit.go 经 BEGIN IMMEDIATE 执行；`ScheduleHostProbeRetryClassified` 在 probe_retry.go:82 起经 BEGIN IMMEDIATE 执行；两者当前都没有持久化 Runner epoch/Owner 身份校验。
4. Engine 维护入口：`runner.go:666-672` Loop 启动阶段先 `e.maintain()` 再 `e.Run()`；`:697-706` 每小时维护/数据库清理；`maintain()` 执行 `ArchiveStale()` 与 `CleanupArchived()`（:714-726）。这些入口不经过 Run() 内的 acquireLease()。任务书 §6.7 明确要求审计 ArchiveStale/CleanupArchived 与 Runner 的锁序及失效关系。
5. 两个不同 lease：`p0_1_engine.go:13-36` 的 lease 是 `activeRuns.Add/Done`，用于 Engine.Close() 生命周期收敛（:48-50 Wait），不是数据库级 Runner Owner，不可作跨进程 fencing。
6. Gateway Owner 边界：`internal/scheduler/lease.go`、`internal/unified/claim.go` 的 owner 属 Gateway 调度层，不能代替 Runner Owner，也不因 DEC-005 混用。

**风险**：即使 Engine.Run() 未来受持久化 Owner 控制，若 Standby 仍启动 HostProbeRunner.Run()，它可与活动 Owner 重复执行 Host 探测、修改 Host 能力与 Recovery 状态、执行旧任务 Retry 写回、在接管后让迟到任务继续写入。这与 A1"备用进程取得所有权前不得启动探测、派发任务或提交 Runner 结果"不相容。

## B2. Owner 覆盖范围（冻结）
一个数据库只有一个逻辑 Runner Owner，其范围必须覆盖：
- Engine.Loop、Engine.Run、RunSource 等探测任务；
- HostProbeRunner.Run、Once、runOne；
- Host Probe 的 Commit 与 Retry；
- Runner 调度的 ArchiveStale / CleanupArchived 维护任务。
不得只给 Engine 加持久化 Owner 而让 HostProbeRunner 成为另一个未受控后台执行器。

## B3. Owner 取得与后台启动顺序
- 必须先取得持久化 Owner，再启动上述后台 Runner；Standby 不得启动这些工作循环。
- Owner 丢失或续租结果不确定时，统一停止派发、取消在途任务。
- 取消不是写入准入机制；实际写入仍必须通过数据库 Owner 守卫（A3 的 A4 八步顺序与第 7 步 fencing 不变）。

## B4. HostProbe 写入单独 fencing（冻结）
- `CommitHostProbe`、`ScheduleHostProbeRetryClassified`：必须在各自 BEGIN IMMEDIATE 事务中校验当前 Owner epoch、Owner ID、租约有效性，以及该任务适用的 attempt 和 DEC-004/G 身份守卫。
- `ResetHostCaps`、`MaterializeExpired`：要么明确属于 Owner 独占的后台维护（受 B2/B3 的启动顺序与 Owner 守卫约束），要么给出独立、可证明的跨进程安全性与事务条件。不能只因其具有 SQL 事务就默认安全。
- 以上与 A4 三写点分工一致：HostProbe 的 Commit/Retry 是本补充新增的第四、第五写入职责，沿用同样的分职责、独立线性化点原则。

## B5. 两处边界澄清
- p0_1_engine.go 的 lease（activeRuns.Add/Done）是 Engine.Close 生命周期收敛，不是 DB Runner Owner，不作跨进程 fencing。
- Gateway 调度层 owner（scheduler/lease.go、unified/claim.go）不并入 Runner Owner，不混用。

## B6. 保留为 G1 工作的三项（本轮不冻结）
1. **Endpoint 单飞模型未定**：任务书 §6.2 要求比较 M1（Node 单飞+Endpoint 顺序）、M2（Node 协调+Endpoint 独立 Slot）、M3（Node 协调+有限并发竞争）。DEC-005 选的是进程级单活所有权，没有选 M1；A5 中 attempt 的具体归属、M2/M3 并发下每 Endpoint 任务 attempt 的区分仍需 G1 证明。
2. **§6.7 完整锁序图未完成**：至少覆盖 NodeSlot、EndpointSlot、Round gate/barrier、Engine mutex、Store 事务锁、Endpoint 删除、Node 删除、ArchiveStale、CleanupArchived。数据库 Owner fencing 解决不了所有进程内锁序问题。
3. **30 秒 TTL / 10 秒 Heartbeat 是参数候选**：须实际验证 DB 写锁竞争、心跳续租延迟、进程强退、租约过期、旧任务迟到提交等场景，才能作为 G1 冻结参数。

## B7. 状态边界（本轮）
- A11 五项分歧：确认关闭，不重跑三方审查。
- DEC-005 十项设计：保留，不推翻单活/全局 epoch/A4 八步/三写点。
- DEC-005 Owner 覆盖范围：本补充节补齐；正式状态继续 OPEN，不登记 APPROVED。
- DEC-003：暂不进入物理 Schema 裁决，先补齐所有 Runner 后台执行入口的 Owner 边界；DEC-008、G1-5、G1、G2 状态均不变。
- 本节初稿形成时（2026-11-30）未提交推送；该状态已于提交 `40c3d971` 推送至 docs/3.5.27-g1-planning 后失效。本节仅追加记录与更新哈希，未改附录 A、未重跑审查、未改状态文件。

## B8. 范围排除与例外：Engine.Loop 的三项历史数据清理
用户复核冻结代码 `internal/runner/runner.go:701-706` 发现，除 ArchiveStale/CleanupArchived 外，Loop 还周期性执行三项删除：`e.st.Prune(now-30d)`（清理超过 30 天的 checks，:703）、`e.st.PruneSessions()`（清理过期 sessions，:704）、`e.st.PruneBlobFailures(now-180d)`（清理超过 180 天的完整性失败记录，:706）。主控回源 `7a3985ca` 核实属实。

这三项**不机械并入 Runner fencing**，作如下分类（不推翻 B2 的四类核心覆盖，也不改十项裁决）：
- **性质**：属于历史数据保留清理，不是 Runner 任务派发、探测结果提交、Host Recovery 或身份状态迁移；不属于 B2 四类核心 Runner 结果写入。
- **承载边界**：仍由 Owner 控制的 Engine.Loop 承载；Standby 不得另行启动 Runner Loop 来执行它们（与 B2/B3 一致）。
- **写入限制**：只允许执行固定截止时间的幂等清理，不得修改当前 Node、Endpoint、关系身份、Recovery、Round 或 Owner 状态。
- **Owner 丢失行为**：未开始的清理不得继续派发；已开始的清理即使完成，也只能产生上述历史数据删除效果。
- **例外兜底**：若未来实现不能证明"仅限历史数据删除"这一限制，则必须将对应 Store 写事务纳入 Owner fencing，按 B4 同一跨进程守卫标准处理。

这样既不把所有数据库维护混成 Runner Owner，也不留下旧进程借清理任务继续改变 Runner 状态的模糊地带。本项只补充分类，不改变 DEC-005 OPEN、附录 A/A11 与 B1–B7 的任何裁决。
