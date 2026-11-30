# Q2 逐路径待裁决矩阵（registry_host_recovery 20 写 / 16 读）

> 性质：**只读事实矩阵 + 待裁决点**，不是设计裁决、不是 DEC 批准、不改 G1-5 状态。
> 基线：`recovery-semantic.json`（远端 HEAD 已提交版本，blob `03a3e4e9…`）的 20/16/9 分类；本矩阵不重新扫描、不重复统计。原始 20 写（W01–W20）+ 16 读（R01–R16）编号与可追溯关系完整保留。
> 冻结基线：代码 `7a3985ca`；任务书 `1f72046`/`317d566b`；隔离工作区 detached `a920cb1`。
> 事实口径：全部来自逐函数源码核实；无法确认的标「待核实」；`node_gen`/`endpoint_gen` 在冻结代码 **0 命中**（实测），一律不写成现状机制。
> **本版为复核修订版**（相对 `ad15c99`）：新增裁决 0、W10 ABA 四场景、修正 A/H/I 事实、补齐 B–J–K、建立来源标注。修订明细见 §8。

## 0. 权威层级与来源标注（本版新增）

### 0.1 权威层级（任务书最高）
- 《3.5.27 无人值守任务书》（commit `1f72046` / blob `317d566b`）是本版本**最高执行依据**。本矩阵此前的候选方案、技术裁决、D1/D2 中尚未批准的设计，**不得反过来覆盖任务书**。
- 与任务书冲突时以任务书为准；发现规范口径冲突时停在待裁决并报项目所有者，不采用对推进有利的解释。
- 任务书自身标注规则（§21 阶段边界，L157）：每条规则须区分「现状」（冻结基线代码已证明）、「已冻结不变量」（任务书冻结项）、「G1 待冻结」（需 G0/G1 取证裁定）；不得把 G1 待冻结事项写成已验证事实。
- 任务书 §0 设计假设（L100–L110）标注「优先设计假设，必须经过 G0/G1 验证后才能冻结」：方向性表述不等于已批准约束。

### 0.2 来源标注（每条事实/候选均带其一）
| 标签 | 含义 |
|---|---|
| 【任务书】 | 任务书原文条款，附章节与行号（行号基于冻结快照） |
| 【代码事实】 | 冻结代码 `7a3985ca` 逐函数实测，附 `path:line` |
| 【技术建议】 | 无任务书直接依据的分析/候选方案，需裁决，不得当作任务书要求 |
| 【待裁决】 | 需项目所有者裁决，本矩阵只并列方案与后果，不选择 |

凡无明确任务书依据的内容，一律标【技术建议】或【待裁决】，不伪装成任务书要求。

### 0.3 范围与排除（沿用基线）
- 生产访问路径 36 条 = 20 写（W01–W20）+ 16 读（R01–R16）。
- 9 条非访问项（cmd/db-migrate/main.go:957 等）不进入本矩阵；排除依据见 §6。
- 每条给出：编号、文件:行、函数、SQL、当前身份键、事务入口/持有者/边界、守卫、迁移待定、待裁决点（方案+影响）、证据状态。

## 1. 裁决 0：Recovery 身份粒度（前置裁决，本版新增）

> 这是 DEC-003 未决第 2 项的核心输入，也是裁决 B/D/G/H/J/K 的前置条件。**粒度未定前，本矩阵所有「Endpoint×Host」表述均为候选目标，不是已确定改造目标。**

### 1.1 任务书原文（最高依据）
| 条款 | 原文要点 | 标注 |
|---|---|---|
| §5.3 Q6（L1132） | `registry_host_recovery`/`registry_host_gen` 的失效边界是 Host 级、Node×Host 级还是 Endpoint×Host 级？——列为**待回答的设计问题** | 【任务书】待裁决 |
| §5.3 判定原则（L1139） | 「Recovery/generation 必须与它保护的证据表同粒度，不能一张 Host 级代次保护 Endpoint 级证据。」 | 【任务书】已冻结不变量（约束），但粒度值本身未定 |
| §5.3 判定原则（L1136–1138） | Host capabilities 优先 Host 级（同 Node 两 Endpoint 指向不同版本才允许 Endpoint×Host）；Realm policy 必须与实际认证挑战一致；Trusted mapping 保持 Node×Host，Endpoint 不自动继承 | 【任务书】约束：Realm/能力/信任与 Recovery **不得因某一粒度裁决而顺带统一** |
| §9.7 表 L1969 | `registry_host_recovery` 当前 PK `(source_id,family,scope)`；实体归属列写「Host×Endpoint」；迁移列「逐 Host/Endpoint 迁移」；待裁定列「待裁定」；不变量「保留恢复代次」 | 【任务书】归属列倾向 Endpoint，但待裁定列明确未决 |
| §5.1（L568–569） | 实体归属类别含 Host / Node×Host / Endpoint×Host 三类；L574「审计是数据性质标签，不与实体归属互斥」 | 【任务书】分类口径 |

**任务书结论**：三种粒度并列待裁定，任务书给出「必须与所保护证据同粒度」的约束，但**未选定具体粒度**。任何粒度都不得写成已批准结论。【待裁决】

### 1.2 D1 / D2 / DEC-003 逐项核对
| 材料 | 原文口径 | 与任务书关系 | 标注 |
|---|---|---|---|
| D1 §3.1 L52 / L74 | recovery 放 Registry Host 层、键 `(node_id,host)`「同一 Node 多 Endpoint 共享」；能力 `source_host_caps` 唯一键 `(node_id,host)` | Recovery 与任务书 §9.7 L1969「Host×Endpoint」**冲突**、与 §5.3 Q6 未决状态不符（写成共享既成事实）；能力映射与 §5.3 Q4 L1130（caps 主键待裁定）、L1136（能力优先 Host 级，仅同 Node 两 Endpoint 指向不同版本才允许 Endpoint×Host）**冲突** | 【待裁决】D1 为 G1-2 PROPOSED 产物，未批准，不作为实现依据 |
| D2 §3.2 表 #12（L83）/ 表 #2（L73） | #12 recovery PK→`(node_id,family,scope)`（按 Node×Host，**PROPOSED**）；#2 caps PK→`(node_id,host)`（**PROPOSED**）；旧 source_id→legacy_source_id | Recovery 与任务书 §9.7「Host×Endpoint」**冲突**；caps 与 §5.3 Q4 L1130、L1136 **冲突**；二者自身均标 PROPOSED | 【待裁决】同上，未批准 |
| DEC-003 未决第 2 项（登记表 L137） | 「`registry_host_recovery` 的 Node×Host 归属须与实际 Host 身份字段及恢复语义逐项核对」 | 与任务书 §5.3 Q6 一致：均为**未决、须核对**，非批准 | 【待裁决】DEC-003 状态 OPEN（暂缓） |
| 任务书 §5.3 Q3/Q4（L1129–1130） | `source_realm_policy` 主键 `(node_id,host)` 还是 `(endpoint_id,host)`？`source_host_caps` 主键 `(node_id,host)` 还是 `(endpoint_id,host)`？ | 二者均为**待裁定**；L1137 要求 Realm 与实际认证挑战一致、不得因同 Node 复用 | 【任务书】目标主键未定，不得把 D1/D2 提案写成已确认归属 |
| DEC-002 已批范围（登记表 L105–106） | 四角色：共识投票身份=Node、并发槽位=Node 主槽+Endpoint 子槽、**可信映射 `(node_id,host)`**、健康=Endpoint 级记录+Node 聚合投影 | **仅信任映射 Node×Host 已批准**；DEC-002 未批准 `source_host_caps`、`source_realm_policy` 的归属，也未批准 Recovery/generation 粒度 | 【任务书】信任 Node×Host 已批准；其余不得借用该结论 |
| 本矩阵 ad15c99 §3.1 | 把「目标 Endpoint×Host」写进粒度表 | **超前于决策状态**：把候选写成既定改造目标 | 【待裁决】本版已回退为候选目标 |

### 1.3 三种粒度的代码/迁移/并发影响（供裁决，不预选）
以下全部为【技术建议】+【待裁决】，**无任务书直接依据**，仅列后果。

| 粒度 | 保护的是什么证据 | 代码影响（冻结事实+推演） | 数据迁移影响 | 并发/失效语义 |
|---|---|---|---|---|
| Host 级 | 单个 Registry Host 的可用性，与 Node/Endpoint 无关 | recovery 退化为按 host 唯一；现状 UPSERT 冲突键 `(source_id,family,scope)` 须整体改为 host 键；W01–W20/R01–R16 全部按 host 重写 | 同 Host 多 Node/Endpoint 的行合并，须定义冲突处理与历史身份保留 | 任一 Endpoint 探测结果即代表 Host；无法区分同 Host 下不同 Endpoint 的失败；旧任务隔离按 host 代次 |
| Node×Host | 某 Node 对某 Host 的恢复关系（D1/D2 提案口径，未批准） | UPSERT 冲突键改 `(node_id,family,scope)`；**不预设** caps/policy 必然同粒度——任务书 §5.3 Q3/Q4（L1129–1130）把 Realm/caps 主键列为待裁定，L1136–1137 要求能力优先 Host 级、Realm 与实际认证挑战一致；仅当所保护证据经裁决确定按 Node×Host 时，L1139「同粒度」约束才指向此方案 | `source_id`→`node_id` 映射，DEC-001 A 方案下 old_id=new_node_id；同 Node 多 Endpoint 共享行 | 同 Node 多 Endpoint 共用退避/恢复状态，存在跨 Endpoint 污染风险（Q1 相关）；凭据变更按 Node×Host 重置 |
| Endpoint×Host | 单个 Endpoint 对某 Host 的恢复关系 | UPSERT 冲突键改 `(endpoint_id,family,scope)`；须新增 endpoint 身份票据与守卫（见裁决 A）；与共享能力表粒度不同，须分离写入条件 | 需为初始 Endpoint 建恢复行；`node_gen`/`endpoint_gen` 冻结代码 0 命中，须先由 DEC-004/005 定义 | 每 Endpoint 独立退避/恢复；凭据变更须定义有效/禁用/退役 Endpoint 的重置集合（裁决 B）；并发线性化须带 Endpoint 身份票据 |

**关键**：粒度裁决前，不得把任何一种写成已批准目标；也不得因 Recovery 选定某粒度就顺带把 Realm/能力/信任改成同一粒度（任务书 §5.3 L1136–1138 明确三者粒度判定不同）。【任务书约束】

## 2. 20 条生产写路径（编号与可追溯关系完整保留）

> 本表「迁移待定」列凡涉及 Endpoint×Host 的，均受裁决 0 约束——仅为候选目标的推演，非既定改造目标。A/H/I 相关行已按本版事实修正。

| 编号 | 位置 | 函数 | SQL 操作 | 当前身份键 | 事务入口/持有者/边界 | 当前守卫(CAS/gen/锁) | 迁移待定（受裁决0约束） | 待裁决问题(方案/影响) | 证据状态 |
|---|---|---|---|---|---|---|---|---|---|
| W01 | commit.go:335 | commitHostProbeTx | INSERT ... ON CONFLICT DO UPDATE (UPSERT) + 同函数内 source_host_caps(:220 diagnostics)/health_scope 写 | (source_id, family='registry', scope=host)；写 gen=p.Gen(来自 registry_host_gen) | 上层 CommitHostProbe(commit.go:102 BEGIN IMMEDIATE → :112 调本函数 → COMMIT/ROLLBACK defer)；持有者=*sql.Conn 传入 | 代次守卫 curGen!=p.Gen || curDigest!=p.CredDigest→StaleSnapshot(commit.go:187)；policy_gen 检查 | UPSERT 冲突键随裁决0定；p.Gen 仍 Host 凭据代次，不可重解释为 endpoint_gen；health_scope 与 recovery 同事务写回需一起改 | 裁决A（票据身份/地址快照/attempt 缺失，见 §5.2）；【代码事实】W01 亦写 source_host_caps，纳入裁决 I 共享能力入口全集 | 已核实 |
| W02 | credwrite.go:147 | applyCredChangeSQL | INSERT ... SELECT FROM source_host_caps ON CONFLICT DO UPDATE (批量重置 recovery 为 initial) | 按 host 批量：SELECT c.source_id→写 (source_id,family,scope=host)；gen=新 Host 代次 | 上层 ApplyCredWrite(credwrite.go:45,56 BEGIN IMMEDIATE) 包装；旧调用方 ApplyCredChanges 共用本函数 | CAS：registry_host_gen ON CONFLICT(host) DO UPDATE SET gen=gen+1；ExpectedGen 校验；幂等 digest 比较(credwrite.go:90-124) | 重置集合随裁决0/裁决B定；现状按 source_id 全量，不得无条件放大到「全部 Endpoint」 | 裁决B：凭据变更后重置哪些 Endpoint 的 recovery——须定义有效/禁用/退役 Endpoint 的明确集合，不得用模糊集合（见 §5.3） | 已核实(调用链已读) |
| W03 | host.go:98 | SetRepoHost | DELETE source_host_caps/realm_policy/health_scope/recovery WHERE source_id=? AND host NOT IN(...) | source_id + host(范围删除，非单条) | 函数内注释称单一 BEGIN IMMEDIATE，任一步失败 ROLLBACK；删除后 Source 置 pending | archived 拒绝；地址未变化不失效；具体 gen 守卫本函数内未见（待核实） | 清理键随裁决0定；须区分 Node×Host 关系变更与 Endpoint 地址变更（裁决C） | 裁决C：repo_host 变更时旧 Endpoint 的 recovery 是退役保留 tombstone 还是删除？与 DEC-009 退役语义、Q3 别名指向的一致性 | 部分核实(调用者未在仓库找到) |
| W04 | host.go:114 | SetRepoHost | DELETE ... WHERE source_id=? AND host NOT IN(...) AND host<>? (保留指定 host) | source_id + host 范围删除 | 同 W03，同一函数内事务 | 同 W03 | 同 W03 | 裁决C(同上) | 部分核实(同 W03) |
| W05 | host.go:176 | SetRepoHost | INSERT/UPDATE recovery 等 (新 repo_host 登记) | source_id + family + scope=新 host | 同 W03，同一函数内事务 | gen 取该 Host 当前代次 | 新恢复行初始状态与 gen 来源需与 DEC-004/005 票据一致 | 裁决D：初始 gen 取 host_gen 还是 sentinel——须区分「初始化来源」与「无探测证据」（见 §5.4） | 已核实 |
| W06 | host.go:561 | ResetHostCaps | UPDATE source_host_caps + UPDATE recovery(retry/next_probe) | source_id + host | 函数内 s.db.Begin()/defer Rollback()/Commit()；持有者=tx | policy_gen=policy_gen+1 充当探测 epoch；RowsAffected 判定 | policy_gen 作探测 epoch（当前与 Source×Host 的 caps/policy 行绑定）；目标归属待裁决（任务书 §5.3 Q3/Q4 L1129–1130） | 裁决E：Node×Host 共享能力重置是否连带重置各 Endpoint 局部恢复——待裁决的是「共享状态变更如何影响局部恢复/旧任务/重探」，非简单问 Host 启停归谁（见 §5.5） | 已核实 |
| W07 | hostcaps.go:364 | SetSourceHostEnabled | UPDATE source_host_caps enabled + policy_gen+1 + UPDATE/DELETE health_scope/recovery | source_id + host | beginImmediate(ctx,s.db) + committed 标志；持有者=conn | policy_gen+1 作 epoch；archived/status 检查 | 启停清理须带 endpoint 身份（随裁决0/裁决F） | 裁决F：host 启停作用域——须先定共享状态身份粒度，再定失效边界，与 Q1 15 处污染路径一并处理 | 已核实 |
| W08 | hostcaps.go:455 | AddSourceHost | INSERT source_host_caps/realm_policy ON CONFLICT DO UPDATE | source_id + host | beginImmediate + committed 标志；持有者=conn | ON CONFLICT(source_id,host)；policy_gen+1（**新建 policy 时初值=1，hostcaps.go:437**） | 新增关系不应复制 recovery 到同 Node 其它 Endpoint | 裁决F(同上)；裁决G：与 W10 ABA 相关，重建时 policy_gen 重置为 1 可能匹配旧任务（见 §5.1） | 已核实 |
| W09 | hostcaps.go:470 | AddSourceHost | INSERT/DELETE caps/policy + 清 health/recovery | source_id + host；DELETE health/recovery 按 source_id+family+scope | 同 W08 同一函数/事务 | 同 W08 | 同 W07 | 裁决F(同上) | 已核实 |
| W10 | hostcaps.go:543 | RemoveSourceHost | DELETE source_host_caps/realm_policy/health_scope/recovery WHERE source_id+host | source_id + host | beginImmediate + committed 标志；持有者=conn | archived 检查、caps 存在检查；**无跨删除存活的关系代次守卫** | 删除按裁决0定身份；无代次守卫的 ABA 窗口见 §5.1 | 裁决G：如何使旧任务无法重新获得已删除关系的写入资格；须覆盖删除后重建+迟到提交/重试（见 §5.1） | 已核实(无代次守卫为实证结论) |
| W11 | hostcaps.go:616 | ResetSourceHostVerdict | UPDATE caps effective_status + policy_gen+1 + health_scope DELETE + recovery UPDATE | source_id + host | beginImmediate + committed 标志；持有者=conn | policy_gen 作 epoch；注释明确重置前探测须失效 | 同 W06/E | 裁决E(同上) | 已核实 |
| W12 | policy.go:225 | SetRealmPolicy | UPDATE caps/policy + DELETE health + UPDATE recovery WHERE source_id+family+scope | source_id + host | s.db.Begin()/defer Rollback()/tx.Commit()；持有者=tx | source/caps 存在检查；policy_gen 相关 | 策略变更对局部恢复的影响需分离 | 裁决E/F(同上) | 已核实 |
| W13 | probe_retry.go:108 | ScheduleHostProbeRetryClassified | SELECT retry_failures,next_probe_at FROM recovery → UPDATE recovery | source_id + family + scope | BEGIN IMMEDIATE + committed 标志；持有者=conn | **事实修正**：UPDATE 的 `gen=?`(probe_retry.go:139) 与 `registry_host_gen g.gen=?`(:146) 是**同一个 Host 凭据代次 r.Gen**，不是 Node gen+Endpoint gen 双代次；**无 policy_gen 检查** | 退避写回身份随裁决0定；gen 仍 Host 凭据代次 | 裁决H：Retry SQL 缺 policy_gen 快照校验（ABA 相关，见 §5.1）；是否增加 Endpoint 维度随裁决0/裁决A | 已核实 |
| W14 | probe_retry.go:130 | ScheduleHostProbeRetryClassified | UPDATE recovery (退避计数/时间) | source_id + family + scope | 同 W13 同一函数/事务 | 同 W13（事实修正同） | 同 W13 | 裁决H(同上) | 已核实 |
| W15 | recovery_expire.go:28 | updateExpiredCAS | UPDATE recovery SET state=expired WHERE source_id+family+scope AND state='ok' AND last_success_at=? AND gen=? | source_id + family + scope + gen(CAS) | 同函数注释：一个 BEGIN IMMEDIATE 事务(读候选→逐行 CAS)；持有者=conn | gen=? CAS + state/last_success_at 条件 + RowsAffected | 到期物化 CAS 身份随裁决0定；gen 语义保持 Host 凭据代次 | 裁决H(同上) | 已核实 |
| W16 | store.go:544 | AddSource | INSERT recovery initial + caps/policy 写 | source_id + family + scope=host；gen=COALESCE(registry_host_gen.gen,0) | s.db.Begin()/defer Rollback()/Commit()；持有者=tx | ON CONFLICT(source_id,family,scope) DO UPDATE；RowsAffected | 初始恢复行身份随裁决0定；gen 缺行取 0 的语义须保留 | 裁决D：初始 gen 来源与「无探测证据」区别（见 §5.4） | 已核实 |
| W17 | store.go:649 | UpdateSource | UPDATE recovery next_probe_at/retry + policy_gen+1 | source_id + family(全 host) | s.db.Begin()/defer Rollback()/tx.Commit()；持有者=tx | enabled/status 检查；next_probe_at>? 条件 | 全量更新会跨 Endpoint；须随裁决0/F 定身份 | 裁决F(同上) | 已核实 |
| W18 | store.go:656 | UpdateSource | UPDATE recovery SET next_probe_at=? WHERE source_id+family+next_probe_at>? | source_id + family(全 host) | 同 W17 同一函数/事务 | 同 W17 | 同 W17 | 裁决F(同上) | 已核实 |
| W19 | store.go:736 | upsertHostCapsGuardedConn | UPDATE source_host_caps WHERE source_id+host AND enabled AND effective_status<>Mismatch AND NOT EXISTS(recovery hard-excluded) AND policy_gen=? | source_id + host(共享能力表写) | 上层 CommitHubProbe(hubcommit.go:205 调用)的 BEGIN IMMEDIATE 事务；持有者=conn 传入 | policy_gen 快照比较 + hard-excluded 守卫 + RowsAffected | 当前按 Source×Host 写共享能力表并读 recovery 作守卫；目标归属待裁决（§5.3 Q4 L1130），须明确哪类 Endpoint 结果有资格更新共享能力 | 裁决I：共享能力聚合规则——入口全集须含 W01+W19+管理入口（见 §5.6） | 已核实(调用链已读) |
| W20 | store.go:920 | SetStatusWhy | UPDATE sources/policy_gen/caps + DELETE health_scope/health | source_id(节点级状态变更) | s.db.Begin()/defer Rollback()/tx.Commit()；持有者=tx | status 检查；policy_gen+1 | Node 状态变更对局部恢复的影响需定义；不直接写 recovery 但级联清 health | 裁决E(同上) | 已核实 |

## 3. 16 条生产读取路径（编号与可追溯关系完整保留）

| 编号 | 位置 | 函数 | SQL 条件 | 当前身份键/关联表 | 调用链/事务上下文 | 依赖状态(源级/Host代次/共享能力) | 改造待定（受裁决0约束） | 待裁决项 | 证据状态 |
|---|---|---|---|---|---|---|---|---|---|
| R01 | commit.go:274 | commitHostProbeTx | SELECT recovery WHERE source_id+family+scope AND gen=? | (source_id,family,scope) | CommitHostProbe 事务内(conn) | gen/policy_gen/digest | probe 提交时读当前恢复状态决定 next_probe_at | 裁决A/H | 已核实 |
| R02 | host.go:200 | SetRepoHost | SELECT base_url FROM sources WHERE id=? | source_id | SetRepoHost 事务内(tx) | 无 gen 读 | 地址变更前取旧 base_url | 裁决C | 已核实 |
| R03 | host.go:621 | ListDueHostProbes | NOT EXISTS recovery state='hard-excluded' | source_id+scope=host | 只读(调度入口) | state 条件 | 到期探测候选筛选 | 裁决J：身份键随裁决0定，jobKey 去重键须同步（现 host\|sourceID） | 已核实 |
| R04 | host.go:624 | ListDueHostProbes | NOT EXISTS recovery 行(未探测) | source_id+scope=host | 只读 | 无 | 判断该 Source×Host 是否从未探测 | 裁决J(同上) | 已核实 |
| R05 | host.go:626 | ListDueHostProbes | EXISTS recovery next_probe_at<=? | source_id+scope=host | 只读 | next_probe_at | 到期判断 | 裁决J(同上) | 已核实 |
| R06 | host.go:660 | hostCaps | LEFT JOIN recovery ON source_id+family+scope | source_id+host | 只读 | 无 | 能力列表带出恢复状态 | 裁决I | 已核实 |
| R07 | hostcaps.go:189 | attachSourceCaps | LEFT JOIN recovery ON source_id+family+scope | source_id+host | 只读 | policy_gen 带出 | 附加能力信息 | 裁决I | 已核实 |
| R08 | hostcaps.go:264 | GetSourceHosts | LEFT JOIN recovery ON source_id+family+scope WHERE source_id=? | source_id+host | 只读 | 无 | 按 source 列 host | 裁决I | 已核实 |
| R09 | hostcaps.go:297 | GetSourceHost | LEFT JOIN recovery ON source_id+family+scope WHERE source_id+host | source_id+host | 只读 | 无 | 单 host 查询 | 裁决I | 已核实 |
| R10 | hubcommit.go:267 | readHostsConn | LEFT JOIN recovery ON source_id+family+scope | source_id+host | CommitHubProbe 事务内(conn) | policy_gen | Hub 提交读当前状态 | 裁决I | 已核实 |
| R11 | probe_retry.go:179 | classifyRetryReject | SELECT rec.gen,registry_host_gen.gen,caps.enabled,sources.status,state | source_id+scope+两个 gen 值 | 只读 | rowGen!=r.Gen\|\|hostGen!=r.Gen→stale；hard-excluded | 重试拒绝分类；两 gen 同为 Host 凭据代次维度（见 §5.2 H） | 裁决H | 已核实 |
| R12 | probe_retry.go:205 | CountRetryPending | SELECT COUNT(*) WHERE family='registry' AND retry_failures>0 AND next_probe_at>? | 无 source_id(全表) | 只读 | next_probe_at | 统计待重试 | 裁决J：统计 Recovery 行数，粒度变化后指标含义变化 | 已核实 |
| R13 | probe_retry.go:213 | HostProbeRetryState | SELECT retry_failures,next_probe_at WHERE source_id+family+scope | source_id+scope | 只读 | 无 | 重试状态查询 | 裁决H | 已核实 |
| R14 | recovery.go:59 | RecoveryState | SELECT recovery JOIN sources WHERE source_id+family+scope | source_id+family+scope | 只读 | 状态机 6 态派生 | fail-closed 读模型 | 裁决K：须区分历史可读与活动可用（见 §5.7） | 已核实 |
| R15 | recovery_expire.go:88 | MaterializeExpired | SELECT recovery JOIN caps WHERE state='ok' AND gen=? | source_id+scope+gen | BEGIN IMMEDIATE 事务(与 W15 同轮) | gen 比较 | 到期物化候选 | 裁决H | 已核实 |
| R16 | sources.go:363 | registryCandidatesRaw | JOIN recovery ON source_id+family+scope WHERE r.state='ok' | source_id+host | 只读 | state='ok' | Registry 候选筛选(依赖 Node 能力状态) | 裁决I/J | 已核实 |

## 4. 跨模块一致性核对

### 4.1 五类状态粒度（当前主键=代码事实；目标归属=各自按任务书规则标注，均不预设）
> 当前物理主键是可核对的代码事实；**目标归属不是当前主键的延续**——须按各自任务书条款单独裁决。DEC-002 仅批准「信任映射 Node×Host」，不得外推到能力/Realm/Recovery/gen。

| 状态 | 表 | 当前 PK / 粒度（代码事实） | 目标归属（按任务书规则标注） | 事实来源 |
|---|---|---|---|---|
| 局部恢复状态 | registry_host_recovery | `PRIMARY KEY(source_id,family,scope)` = Source×Host | **待裁决**：Host / Node×Host / Endpoint×Host（§5.3 Q6 L1132；L1139 冻结「与所保护证据同粒度」原则但未定具体粒度；§9.7 L1969 待裁定） | canonical.sql:289-303；任务书 §5.3/§9.7 |
| 能力状态 | source_host_caps | `PRIMARY KEY(source_id,host)` = Source×Host | **待裁决**：任务书 §5.3 Q4 L1130 列 `(node_id,host)` / `(endpoint_id,host)` 二选一；L1136 能力优先 Host 级，仅同 Node 两 Endpoint 指向不同版本才允许 Endpoint×Host。D1 L74 / D2 表#2 的 `(node_id,host)` 是 PROPOSED，未批准 | canonical.sql:77；任务书 §5.3 L1130/L1136；D1 L74；D2 表#2 L73 |
| Realm 策略状态 | source_realm_policy | policy_gen 列，作探测 epoch 守卫 | **待裁决**：任务书 §5.3 Q3 L1129 列 `(node_id,host)` / `(endpoint_id,host)` 二选一；L1137 要求与实际认证挑战一致、不得因同 Node 复用。DEC-002 未批准其归属 | 任务书 §5.3 L1129/L1137；W06/W07/W11/W12 源码 |
| 信任映射 | trusted_source_mappings | `(registry_host, source_id)` = Node×Host | **已批准 Node×Host**（DEC-002 L105–106）；任务书 §5.3 L1138 保持 Node×Host、Endpoint 不自动继承——这是四类中唯一已批准归属 | 任务书 §5.3 L1138；decision-register:105-106 |
| Host 级凭据代次 | registry_host_gen | `host TEXT PRIMARY KEY`，gen=gen+1（Host 级，代码事实） | **待裁决**：任务书 §5.3 Q6 L1132 将 recovery 与 gen **一起**列为待裁决对象；L1139「generation 必须与所保护证据同粒度」。当前主键是 Host，不等于目标须保持 Host 级 | canonical.sql；credwrite.go:147；任务书 §5.3 L1132/L1139 |

### 4.2 Q1 两表与 Recovery 的身份关联
- source_health `PK(source_id,family)`、source_health_scope `PK(source_id,family,scope,gen)`（canonical.sql:258/278）。
- commit.go:226-274 在同一 `BEGIN IMMEDIATE` 事务内写 health_scope 并 UPSERT recovery；两者共用 `(source_id,family,scope)` 身份、共用 `p.Gen`（Host 凭据代次）。【代码事实】
- 跨模块约束（本版新增）：若将来 source_health_scope 按 Endpoint 归属、Recovery 按 Node×Host 归属，**同一事务仍可保留，但身份键与写入条件不能机械统一**；须分别决定 Endpoint 证据写入条件，以及什么条件允许它影响 Node×Host 共享状态。【技术建议】【待裁决】
- 结论：Q1 的 health/scope Endpoint 化必须与 Recovery 改造放在同一事务视野内核对，但身份键是否统一取决于裁决0与 Q1 归属裁决，不得预设一致。【待裁决】

### 4.3 任务链一致性（入队/去重/到期/重试/提交/迟到写回）
| 环节 | 现状身份/代次 | 代码锚点 | 改造待定（受裁决0约束） |
|---|---|---|---|
| 入队 | ListDueHostProbes 按 source_id+scope=host 筛选 | host.go:608-649 | 身份键随裁决0定 |
| 去重/互斥 | `jobKey=Host+"\|"+SourceID`；claim 进程内互斥 | hostprobe.go:362-364,380-382 | 任务键须与 Node/Endpoint 身份和 attempt 对齐，保留 Node 级槽位与 Endpoint 子任务区别（裁决J） |
| 到期扫描 | MaterializeExpired/updateExpiredCAS 按 gen CAS | recovery_expire.go:28/88 | gen 语义保持 Host 凭据代次 |
| 重试 | ScheduleHostProbeRetryClassified gen 守卫（同为 Host 凭据代次）；无 policy_gen | probe_retry.go:108/130 | 退避身份随裁决0；补 policy_gen 校验（裁决H/§5.1） |
| 结果提交 | commitHostProbeTx UPSERT + gen/digest 校验 | commit.go:187/335 | 票据身份/地址快照/attempt（裁决A/§5.2） |
| 迟到写回 | `curGen!=p.Gen\|\|curDigest!=p.CredDigest`→StaleSnapshot | commit.go:175-195 | 删除后重建 ABA 须新增跨删除存活的关系代次（裁决G/§5.1） |

### 4.4 一致性结论
- 当前全链路身份键是 **Source×Host**，各表/任务环节一致（这是需改造的对象）。【代码事实】
- `node_gen`/`endpoint_gen` 冻结代码 0 命中——双层票据属 DEC-004/005 待定义，不得写成现状。【代码事实】
- 共享能力(source_host_caps)与局部恢复(recovery)在 commit.go 同事务写，但粒度不同；写入条件须分离，入口全集见 §5.6。【代码事实+技术建议】
- Node 聚合健康规则必须服从 DEC-010 的批准状态：DEC-010 OPEN，Endpoint 健康不能简单替代 Node 健康；本矩阵不预设聚合规则。【待裁决】

## 5. W10 ABA 反例与 A/H/I 事实修正（本版新增重点）

### 5.1 W10 删除后重建 ABA（裁决 G；四场景 → 验收测试要求）
【代码事实】已核实三条：
- RemoveSourceHost（hostcaps.go:543）DELETE 关系时未增加/保存跨删除存活的关系代次。
- AddSourceHost 重建 Realm policy 时使用 `policy_gen=1`（hostcaps.go:437）。
- CommitHostProbe 检查能力行存在性、policy_gen、Host 凭据代次与 digest（commit.go:146/175-195），但**没有关系生命周期代次**。
- ScheduleHostProbeRetryClassified 的 UPDATE 只检查 `gen`（Host 凭据代次）+ caps.enabled 存在性，**无 policy_gen 快照校验**（probe_retry.go:139/146）。

| 场景 | 机制 | 现有保护是否足够 |
|---|---|---|
| ① 删除后未重建 | RemoveSourceHost 在 BEGIN IMMEDIATE 内删除 caps/policy/health_scope/recovery；旧任务进 CommitHostProbe 同样取 BEGIN IMMEDIATE，commitHostProbeTx 重读 caps，关系不存在→返回 HostCapsSourceChanged，不写回 | 【代码事实】足够：SQLite 写事务串行化 + 提交入口能力行存在性检查挡住单纯删除 |
| ② 删除后同一 Node×Host 重建 | AddSourceHost 重建 caps、policy(`policy_gen=1`)、recovery；旧任务快照 policy_gen=1 **重新匹配**，host_gen/digest 未变 | 【代码事实】存在真实 ABA 窗口：旧任务可能通过现有守卫写入新关系 |
| ③ 旧任务迟到提交 | 场景②下 CommitHostProbe 通过守卫，UPSERT 写入新关系恢复状态 | 【待裁决】须新增跨删除存活的关系代次（或等价持久化身份），票据携带、提交入口校验，删除重建不得重置为旧值 |
| ④ 旧任务迟到重试写入 | ScheduleHostProbeRetryClassified 的 UPDATE 无 policy_gen 检查，删除重建后旧任务可修改新 recovery 行的退避状态 | 【待裁决】重试入口须同样校验关系代次/policy_gen 快照 |

**验收测试要求（不实际新增生产测试/不改代码；作为裁决 G/H 的验收条件）**【技术建议】【待裁决】：
- T1 删除后无重建：旧探测任务迟到提交被拒（预期 HostCapsSourceChanged），且无写回。
- T2 删除后重建：旧任务（携带删除前 policy_gen/关系代次）的提交被拒。
- T3 删除后重建：旧任务的迟到重试写入被拒（退避状态不落到新关系）。
- T4（反向）合法新任务在重建后能正常提交与重试，证明新关系代次未被旧任务污染。
- 关键：`endpoint_gen` 单独不能覆盖关系生命周期——被删除重建的是 Node×Host 关系，Endpoint 地址代次与关系生命周期不是同一维度；须由裁决0+裁决G共同定义票据维度。

### 5.2 A 项：HostProbeCommit 票据字段（事实修正）
【代码事实】commit.go:42-64 现有字段：`SourceID, Host, Cap, PathMode, Reason, Transport, At, ErrText, Gen, CredDigest, HasCredential, PolicyGen, HasPolicyGen, TTL`。
【代码事实】缺失：endpoint_id、node_gen、endpoint_gen、BaseURL 快照、attempt。HostProbeJob 有 `BaseURL`（hostprobe.go:31），但 runOne 构造 HostProbeCommit（hostprobe.go:511）时未传入。
【任务书】L486「Endpoint 选择信息属于该 Node 的探测任务票据，不扩大 Round 成员数量」；L405/L438/L1262 每种并发模型须分析 attempt、Node/Endpoint generation、票据可识别具体 Endpoint 任务、旧结果拒绝提交。
【待裁决】票据与提交守卫须结合 DEC-004/005 定义；不能只讨论「是否加 endpoint_gen」。

### 5.3 B 项：凭据变更与 Endpoint 集合（补齐）
【代码事实】现状按 Host 批量重置所有相关 Node 的 recovery（W02）。
【任务书】§5.3 L1137 Realm policy 必须与实际认证挑战一致；L1139 Recovery 与所保护证据同粒度。
【待裁决】若采用 Endpoint×Host：须定义有效、禁用、退役 Endpoint 的重置规则；不得用「所有 Endpoint」或「当前参与探测的 Endpoint」这类模糊集合。粒度依赖裁决0。

### 5.4 D 项：初始 gen 与「无探测证据」区别（补齐）
【代码事实】recovery.gen 是 Host 凭据代次；`initial` 状态、`last_probe_at=0` 表示尚无有效探测证据（W05/W16）。
【待裁决】用 sentinel 代替 host_gen 会改变字段语义；初始化来源与「无证据」是两个不同概念，不得合并成一个选择。具体取值依赖裁决0与 DEC-004/005。

### 5.5 E/F 项：共享状态与局部恢复的失效边界（补齐）
【代码事实】当前 caps/policy 表按 Source×Host 存储，`policy_gen` 作探测 epoch；它们不能被当成每个 Endpoint 各自独立的权威状态。
【任务书】归属本身是待裁决对象：能力主键 §5.3 Q4 L1130（优先 Host 级、L1136）、Realm 主键 Q3 L1129（与实际认证挑战一致、L1137），均不得借用 DEC-002 的信任 Node×Host 批准结论。【待裁决】真正待裁决的是共享状态变更如何影响 Endpoint 局部恢复、旧任务和重探，不是简单问 Host 启停属于 Node 还是 Endpoint；须结合 Q1 15 处污染路径与裁决0。Node 聚合规则服从 DEC-010 OPEN（§4.4）。

### 5.6 I 项：共享能力状态写入入口全集（事实修正）
【代码事实】共享能力写入入口不止 W19：
- W01 commitHostProbeTx 也写 source_host_caps（commit.go:220 `UPDATE source_host_caps SET diagnostics`）。
- W19 upsertHostCapsGuardedConn 写 source_host_caps（Hub 提交路径）。
- 管理入口 W06/W07/W08/W09/W10/W11/W12/W20 亦写 caps/policy。
【待裁决】聚合规则须覆盖上述全部写入口，不能只算 W19；且须受 DEC-010（Node 聚合健康）批准状态约束。

### 5.7 K/J 项：退役读取与调度统计（补齐）
【待裁决】
- K：退役 Endpoint 的历史 Recovery 可以保留，但不能进入到期调度、候选资格或路由；旧 Endpoint 的历史身份不能自动解析到新 Endpoint（与 Q3 退役语义一致）。
- J：`jobKey=Host\|SourceID`、进程内 claim 均为 Source×Host；目标任务键须与 Node/Endpoint 身份和 attempt 对齐，保留 Node 级槽位与 Endpoint 子任务区别。CountRetryPending（R12）统计 Recovery 行数，粒度变化后指标含义随之变化，须重新定义。

## 6. 9 条非访问项排除依据（沿用基线）
- cmd/db-migrate/main.go:957：`allowedMissingSourceTable` 字符串白名单常量，只判源表可缺失，不执行 SQL、不读取数据。
- gateway/registryprivate.go:535、gateway/registryrace.go:139：结果只用于凭据验证/运维展示的注释。
- runner/hostprobe.go:107、:381：解释调度时间来源的注释。
- store/commit.go:69、store/guard.go:31、store/hostcaps.go:38、store/recovery.go:21：说明性注释。
- 以上 9 条均无 SQL 动作（acts=引用/注释），不构成生产数据访问口，按基线排除。

## 7. 待裁决点汇总（供逐项裁决，本矩阵不选择）

### 7.1 裁决依赖顺序
1. **裁决0（Recovery 身份粒度）** → DEC-003 核心输入，决定 B/D/G/H/J/K 前置。
2. **裁决 G（W10 ABA）** → 补 §5.1 四场景测试。
3. **修正 A/H/I 事实** → §5.2/§5.6 与 W01/W13/W19 行已修正。
4. **B/D/E/F/H/J/K** → 依赖裁决0与 DEC-004/005/010。
5. **跨模块一致性（§4）** → 最后判断 Q2 是否具备设计冻结条件。

### 7.2 裁决清单（0 + A–K）
| 编号 | 裁决主题 | 涉及路径 | 前置依赖 |
|---|---|---|---|
| 裁决0 | Recovery 身份粒度（Host / Node×Host / Endpoint×Host） | 全矩阵；DEC-003 未决2 | 无（最高前置） |
| 裁决A | 票据身份/地址快照/attempt 缺失；如何纳入 UPSERT 键与守卫 | W01,R01 | 0；DEC-004/005 |
| 裁决B | 凭据变更后重置哪些 Endpoint 的 recovery（明确集合） | W02 | 0 |
| 裁决C | repo_host 变更时旧 Endpoint recovery 退役保留 vs 删除 | W03,W04,R02 | 0；DEC-009；Q3 |
| 裁决D | 新恢复行初始 gen 来源；与「无探测证据」区别 | W05,W16 | 0；DEC-004/005 |
| 裁决E | 共享状态变更如何影响 Endpoint 局部恢复/旧任务/重探（能力/Realm 归属本身待裁决） | W06,W11,W12,W20 | 0；Q1 |
| 裁决F | host 启停/策略作用域与失效边界（先定共享状态身份粒度） | W07,W08,W09,W17,W18 | 0；Q1 |
| 裁决G | 删除重建 ABA：跨删除存活的关系代次 + 迟到提交/重试隔离 | W10（+W08 重建） | 0；A |
| 裁决H | 退避/到期/读回 gen 守卫；Retry 缺 policy_gen 校验 | W13,W14,W15,R11,R13,R14,R15 | 0；A；G |
| 裁决I | 共享能力更新聚合规则（入口全集含 W01+W19+管理入口） | W01,W19,R06,R07,R08,R09,R10,R16 | 0；DEC-010 |
| 裁决J | 入队/去重/到期/统计的身份键一致性（含 jobKey、CountRetryPending） | R03,R04,R05,R12 | 0；A |
| 裁决K | 退役/tombstone Endpoint 的 recovery 读语义（历史可读 vs 活动可用） | R14 | 0；Q3 |

## 8. 本版修订明细（相对 ad15c99，便于逐项对照）
| # | 修订 | 依据 |
|---|---|---|
| 1 | 新增 §0 权威层级与来源标注（任务书最高；四类标签） | 项目所有者本轮修订要求 |
| 2 | 新增 §1 裁决0：Recovery 粒度，任务书原文+D1/D2/DEC-003 一致/冲突/未决表+三粒度影响 | 任务书 §5.3 L1132/1136-1139、§9.7 L1969；DEC-003 未决2 |
| 3 | §3.1 原「目标 Endpoint×Host」回退为候选目标 | 决策状态未批准 |
| 4 | W01 补写 source_host_caps 事实并纳入裁决 I | commit.go:220 实测 |
| 5 | W08 补 policy_gen=1 初值（ABA 根因） | hostcaps.go:437 实测 |
| 6 | W13/W14 修正「双代次守卫」错误描述；补无 policy_gen 检查 | probe_retry.go:139/146 实测 |
| 7 | W10 待裁决改为关系生命周期代次（非笼统 endpoint_gen） | 项目所有者复核 + 实测 |
| 8 | 新增 §5.1 W10 ABA 四场景 + T1–T4 验收测试要求 | 项目所有者复核 |
| 9 | 新增 §5.2–§5.7：A/B/D/E/F/I/K/J 补齐与事实修正 | 项目所有者复核 |
| 10 | §4.2 补跨模块约束（health_scope 与 Recovery 同事务但身份键不机械统一） | 项目所有者复核 |
| 11 | §4.4 补 DEC-010 对 Node 聚合规则的约束 | DEC-010 OPEN |
| 12 | §7 裁决依赖顺序与清单扩为 0+A–K | 项目所有者复核 |
| 13 | 消除身份粒度预设错误：§1.2 补 D1/D2 对 caps/Realm 的 Node×Host 提案及与 Q3/Q4、L1136–1137 的关系，并明确 DEC-002 仅批准信任 Node×Host；§1.3 Node×Host 候选不再以 caps/policy 必然同粒度为依据；§4.1 分开当前主键与目标归属，能力/Realm/Recovery/gen 各自标待裁决、信任标已批准；§5.5 与 W06/W19/裁决 E 改中性表述 | 项目所有者复核：DEC-002 未批能力/Realm 归属；任务书 §5.3 Q3/Q4 L1129–1130 待裁定、L1136–1137、Q6 L1132 |

## 9. 边界声明
- 本矩阵是事实与待裁决点的摊开，**不构成 Q2 设计闭合**，不改变 G1-5 BLOCKED，不计入 G1 阻断项减少。
- 所有方案仅为候选并列后果，**未替项目所有者选择**；不推进任何 DEC 状态。
- 本修订仅改 Q2-ENDPOINT-HOST-DECISION-MATRIX.md 单文件；未改生产代码、测试代码、Schema、数据库、任务书、设计文档、审计报告、三份状态文件、decision-register。
- 无任务书明确依据的内容已标【技术建议】/【待裁决】，未伪装成任务书要求。
- 证据缺口均标注「待核实/部分核实」；未把推测写成事实。
- 治理状态不变：DEC-003/DEC-010 OPEN，G1-5 BLOCKED，G1 未 PASS，无 G2 或生产实现授权。
