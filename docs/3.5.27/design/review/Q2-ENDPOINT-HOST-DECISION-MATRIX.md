# Q2 逐路径待裁决矩阵（registry_host_recovery 20 写 / 16 读）

> 性质：**只读事实矩阵 + 待裁决点**，不是设计裁决、不是 DEC 批准、不改 G1-5 状态。
> 基线：`recovery-semantic.json`（远端 HEAD 已提交版本，blob `03a3e4e9…`）的 20/16/9 分类；本矩阵不重新扫描、不重复统计。
> 冻结基线：代码 `7a3985ca`；任务书 `1f72046`/`317d566b`；隔离工作区 detached `a920cb1`。
> 事实口径：全部来自逐函数源码核实；无法确认的标「待核实」；`node_gen`/`endpoint_gen` 在冻结代码 **0 命中**（实测），一律不写成现状机制。

## 0. 范围与排除
- 生产访问路径 36 条 = 20 写（W01–W20）+ 16 读（R01–R16）。
- 9 条非访问项（cmd/db-migrate/main.go:957 等）不进入本矩阵；排除依据见 §4。
- 每条给出：编号、文件:行、函数、SQL、当前身份键、事务入口/持有者/边界、守卫、迁移待定、待裁决点（方案+影响）、证据状态。

## 1. 20 条生产写路径
| 编号 | 位置 | 函数 | SQL 操作 | 当前身份键 | 事务入口/持有者/边界 | 当前守卫(CAS/gen/锁) | 迁移到 Endpoint×Host 待定 | 待裁决问题(方案/影响) | 证据状态 |
|---|---|---|---|---|---|---|---|---|---|
| W01 | commit.go:335 | commitHostProbeTx | INSERT ... ON CONFLICT DO UPDATE (UPSERT) + 同函数内 source_host_caps/health_scope 写 | (source_id, family='registry', scope=host)；写 gen=p.Gen(来自 registry_host_gen) | 上层 CommitHostProbe(commit.go:102 BEGIN IMMEDIATE → :112 调本函数 → COMMIT/ROLLBACK defer)；持有者=*sql.Conn 传入 | 代次守卫 curGen!=p.Gen || curDigest!=p.CredDigest→StaleSnapshot(commit.go:187)；policy_gen 检查;recovery gen=|scope 条件 | UPSERT 冲突键改 (endpoint_id,family,scope)；p.Gen 仍 Host 凭据代次，不可重解释为 endpoint_gen；health_scope 与 recovery 同事务写回需一起改 | 裁决A：票据是否新增 endpoint_gen 字段并纳入冲突键/守卫？方案1 仅 endpoint_id 入键+沿用 host gen(改动小，但 Endpoint 地址变更无独立失效)；方案2 新增 endpoint_gen(需 DEC-004/005 定义，改动大)。影响：迟到写回隔离强度。 | 已核实 |
| W02 | credwrite.go:147 | applyCredChangeSQL | INSERT ... SELECT FROM source_host_caps ON CONFLICT DO UPDATE (批量重置 recovery 为 initial) | 按 host 批量：SELECT c.source_id→写 (source_id,family,scope=host)；gen=新 Host 代次 | 上层 ApplyCredWrite(credwrite.go:45,56 BEGIN IMMEDIATE) 包装；旧调用方 ApplyCredChanges 共用本函数；持有者=credExec 接口 | CAS：registry_host_gen ON CONFLICT(host) DO UPDATE SET gen=gen+1；ExpectedGen 校验；幂等 digest 比较(credwrite.go:90-124) | 需裁决『同一 Host 下哪些 Endpoint 的 recovery 应被重置』——现状按 source_id 全量，Endpoint 化后不得无条件重置全部 | 裁决B：重置范围。方案1 该 Host 下所有有效 Endpoint(与现状等价但放大到多 Endpoint)；方案2 仅凭据配置实际关联的 Endpoint(需定义认证配置关联规则)；方案3 仅当前参与探测的 Endpoint。影响：凭据变更后误判 stale 的范围与探测量。 | 已核实(调用链已读) |
| W03 | host.go:98 | SetRepoHost | DELETE source_host_caps/realm_policy/health_scope/recovery WHERE source_id=? AND host NOT IN(...) | source_id + host(范围删除，非单条) | 函数内注释称单一 BEGIN IMMEDIATE，任一步失败 ROLLBACK；删除后 Source 置 pending；持有者=tx | archived 拒绝；地址未变化不失效；具体 gen 守卫本函数内未见（待核实） | 地址变更清理须按 endpoint_id 精确，不能按 node_id 清同 Node 全部 Endpoint | 裁决C：repo_host 变更时旧 Endpoint 的 recovery 是退役保留 tombstone 还是立即删除？影响：与 DEC-009 退役语义、Q3 别名指向的一致性。 | 部分核实(调用者未在仓库找到，为导出方法) |
| W04 | host.go:114 | SetRepoHost | DELETE ... WHERE source_id=? AND host NOT IN(...) AND host<>? (保留指定 host) | source_id + host 范围删除 | 同 W03，同一函数内事务 | 同 W03 | 同 W03 | 裁决C(同上) | 部分核实(同 W03) |
| W05 | host.go:176 | SetRepoHost | INSERT/UPDATE recovery 等 (新 repo_host 登记) | source_id + family + scope=新 host | 同 W03，同一函数内事务 | gen 取该 Host 当前代次(摘要已见) | 新 Endpoint×Host 恢复行初始状态与 gen 来源需与 DEC-004/005 票据一致 | 裁决D：新 Endpoint 的 recovery 初始 gen 取 host_gen 还是 sentinel？影响：与 W02 重置规则的衔接。 | 已核实 |
| W06 | host.go:561 | ResetHostCaps | UPDATE source_host_caps + UPDATE recovery(retry/next_probe) | source_id + host | 函数内 s.db.Begin()/defer Rollback()/Commit()；持有者=tx | policy_gen=policy_gen+1 充当探测 epoch，重置前旧探测因 policy_gen 不匹配 stale；RowsAffected 判定 | policy_gen 现为 Node×Host 策略代次；Endpoint 化后重置粒度与 Event 判断需重新定义 | 裁决E：Node×Host 共享能力重置时，是否连带重置该 Host 下每个 Endpoint 的局部 recovery？方案1 连带(简单，可能误清)；方案2 分离(需定义触发条件)。影响：共享能力与局部恢复的隔离。 | 已核实 |
| W07 | hostcaps.go:364 | SetSourceHostEnabled | UPDATE source_host_caps enabled + policy_gen+1 + UPDATE/DELETE health_scope/recovery | source_id + host | beginImmediate(ctx,s.db) + committed 标志；持有者=conn | policy_gen+1 作 epoch；archived/status 检查 | 启停某 Host 时清 health/recovery 需带 endpoint_id，否则误清同 Node 其它 Endpoint | 裁决F：host 启停的作用范围是 Node 级还是 Endpoint×Host 级？影响：与 Q1 15 处污染路径一并处理。 | 已核实 |
| W08 | hostcaps.go:455 | AddSourceHost | INSERT source_host_caps/realm_policy ON CONFLICT DO UPDATE | source_id + host | beginImmediate + committed 标志；持有者=conn | ON CONFLICT(source_id,host)；policy_gen+1 | 新增 host 关联不应复制 recovery 到同 Node 其它 Endpoint | 裁决F(同上) | 已核实 |
| W09 | hostcaps.go:470 | AddSourceHost | INSERT/DELETE caps/policy + 清 health/recovery | source_id + host；DELETE health/recovery 按 source_id+family+scope | 同 W08 同一函数/事务 | 同 W08 | 同 W07 | 裁决F(同上) | 已核实 |
| W10 | hostcaps.go:543 | RemoveSourceHost | DELETE source_host_caps/health/docker/ghcr/realm_policy/health_scope/recovery WHERE source_id+host | source_id + host | beginImmediate + committed 标志；持有者=conn | archived 检查、caps 存在检查；**无 gen/代次守卫**（逐函数核实：仅状态判断+DELETE） | 删除按 endpoint_id 精确；无代次守卫意味着在途探测可能写回已删除行，需定义隔离 | 裁决G：RemoveSourceHost 是否需要引入代次守卫以防迟到写回？方案1 依赖删除事务原子性(现状)；方案2 加 endpoint_gen 校验(需 DEC-004/005)。 | 已核实(无代次守卫为实证结论) |
| W11 | hostcaps.go:616 | ResetSourceHostVerdict | UPDATE caps effective_status + policy_gen+1 + health_scope DELETE + recovery UPDATE | source_id + host | beginImmediate + committed 标志；持有者=conn | policy_gen 作 epoch；注释明确重置前探测须失效 | 同 W06/E | 裁决E(同上) | 已核实 |
| W12 | policy.go:225 | SetRealmPolicy | UPDATE caps/policy + DELETE health + UPDATE recovery WHERE source_id+family+scope | source_id + host | s.db.Begin()/defer Rollback()/tx.Commit()；持有者=tx | source/caps 存在检查；policy_gen 相关 | 策略变更对 Endpoint 局部恢复的影响需分离 | 裁决E/F(同上) | 已核实 |
| W13 | probe_retry.go:108 | ScheduleHostProbeRetryClassified | SELECT retry_failures,next_probe_at FROM recovery → UPDATE recovery | source_id + family + scope | BEGIN IMMEDIATE + committed 标志；持有者=conn | AND gen=? AND state<>'hard-excluded' AND EXISTS(registry_host_gen g WHERE g.host=? AND g.gen=?) 双代次守卫 | 退避写回须按 endpoint_id+host；gen 仍 Host 凭据代次 | 裁决H：退避状态粒度改 Endpoint×Host 后，gen 守卫是否需增加 endpoint 维度？影响：同 Node 多 Endpoint 退避互不污染。 | 已核实 |
| W14 | probe_retry.go:130 | ScheduleHostProbeRetryClassified | UPDATE recovery (退避计数/时间) | source_id + family + scope | 同 W13 同一函数/事务 | 同 W13 | 同 W13 | 裁决H(同上) | 已核实 |
| W15 | recovery_expire.go:28 | updateExpiredCAS | UPDATE recovery SET state=expired WHERE source_id+family+scope AND state='ok' AND last_success_at=? AND gen=? | source_id + family + scope + gen(CAS) | 同函数注释：一个 BEGIN IMMEDIATE 事务(读候选→逐行 CAS)；持有者=conn | gen=? CAS + state/last_success_at 条件 + RowsAffected | 到期物化 CAS 须按 endpoint_id+host；gen 语义保持 Host 凭据代次 | 裁决H(同上) | 已核实 |
| W16 | store.go:544 | AddSource | INSERT recovery initial + caps/policy 写 | source_id + family + scope=host；gen=COALESCE(registry_host_gen.gen,0) | s.db.Begin()/defer Rollback()/Commit()；持有者=tx | ON CONFLICT(source_id,family,scope) DO UPDATE；RowsAffected | 建源时初始 Endpoint 的 recovery 初始化规则；gen 缺行取 0 的语义须保留 | 裁决D(同上) | 已核实 |
| W17 | store.go:649 | UpdateSource | UPDATE recovery next_probe_at/retry + policy_gen+1 | source_id + family(全 host) | s.db.Begin()/defer Rollback()/tx.Commit()；持有者=tx | enabled/status 检查；next_probe_at>? 条件 | 按 source_id 全量更新会跨 Endpoint；需按 endpoint_id 精确 | 裁决F(同上) | 已核实 |
| W18 | store.go:656 | UpdateSource | UPDATE recovery SET next_probe_at=? WHERE source_id+family+next_probe_at>? | source_id + family(全 host) | 同 W17 同一函数/事务 | 同 W17 | 同 W17 | 裁决F(同上) | 已核实 |
| W19 | store.go:736 | upsertHostCapsGuardedConn | UPDATE source_host_caps WHERE source_id+host AND enabled AND effective_status<>Mismatch AND NOT EXISTS(recovery hard-excluded) AND policy_gen=? | source_id + host(共享能力表写) | 上层 CommitHubProbe(hubcommit.go:205 调用)的 BEGIN IMMEDIATE 事务；持有者=conn 传入 | policy_gen 快照比较 + hard-excluded 守卫 + RowsAffected | 这是 Node×Host 共享能力写路径，读 recovery 作守卫；Endpoint 化后须明确哪类 Endpoint 结果有资格更新共享能力 | 裁决I：共享能力更新聚合规则。方案1 任一 Endpoint ok→Node ok；方案2 全部 Endpoint ok→Node ok；方案3 按优先级/权重。影响：局部失败是否影响全局候选。 | 已核实(调用链已读) |
| W20 | store.go:920 | SetStatusWhy | UPDATE sources/policy_gen/caps + DELETE health_scope/health | source_id(节点级状态变更) | s.db.Begin()/defer Rollback()/tx.Commit()；持有者=tx | status 检查；policy_gen+1 | Node 状态变更对 Endpoint 局部恢复的影响需定义；不直接写 recovery 但级联清 health | 裁决E(同上) | 已核实 |

## 2. 16 条生产读取路径
| 编号 | 位置 | 函数 | SQL 条件 | 当前身份键/关联表 | 调用链/事务上下文 | 依赖状态(源级/Host代次/共享能力) | Endpoint×Host 改造待定 | 待裁决项 | 证据状态 |
|---|---|---|---|---|---|---|---|---|---|
| R01 | commit.go:274 | commitHostProbeTx | SELECT recovery WHERE source_id+family+scope AND gen=? | (source_id,family,scope) | CommitHostProbe 事务内(conn) | gen/policy_gen/digest | probe 提交时读当前 recovery 状态决定 next_probe_at | 裁决A/H(票据与代次) | 已核实 |
| R02 | host.go:200 | SetRepoHost | SELECT base_url FROM sources WHERE id=? | source_id | SetRepoHost 事务内(tx) | 无 gen 读 | 地址变更前取旧 base_url | 裁决C | 已核实 |
| R03 | host.go:621 | ListDueHostProbes | NOT EXISTS recovery state='hard-excluded' | source_id+scope=host | 只读(调度入口) | state 条件 | 到期探测候选筛选 | 裁决J：到期查询身份键改 endpoint_id 后，jobKey 去重键须同步(现 host|sourceID) | 已核实 |
| R04 | host.go:624 | ListDueHostProbes | NOT EXISTS recovery 行(未探测) | source_id+scope=host | 只读 | 无 | 判断该 Source×Host 是否从未探测 | 裁决J(同上) | 已核实 |
| R05 | host.go:626 | ListDueHostProbes | EXISTS recovery next_probe_at<=? | source_id+scope=host | 只读 | next_probe_at | 到期判断 | 裁决J(同上) | 已核实 |
| R06 | host.go:660 | hostCaps | LEFT JOIN recovery ON source_id+family+scope | source_id+host | 只读 | 无 | 能力列表带出恢复状态 | 裁决I(共享状态读) | 已核实 |
| R07 | hostcaps.go:189 | attachSourceCaps | LEFT JOIN recovery ON source_id+family+scope | source_id+host | 只读 | policy_gen 带出 | 附加能力信息 | 裁决I | 已核实 |
| R08 | hostcaps.go:264 | GetSourceHosts | LEFT JOIN recovery ON source_id+family+scope WHERE source_id=? | source_id+host | 只读 | 无 | 按 source 列 host | 裁决I | 已核实 |
| R09 | hostcaps.go:297 | GetSourceHost | LEFT JOIN recovery ON source_id+family+scope WHERE source_id+host | source_id+host | 只读 | 无 | 单 host 查询 | 裁决I | 已核实 |
| R10 | hubcommit.go:267 | readHostsConn | LEFT JOIN recovery ON source_id+family+scope | source_id+host | CommitHubProbe 事务内(conn) | policy_gen | Hub 提交读当前状态 | 裁决I | 已核实 |
| R11 | probe_retry.go:179 | classifyRetryReject | SELECT rec.gen,registry_host_gen.gen,caps.enabled,sources.status,state | source_id+scope+双 gen | 只读 | rowGen!=r.Gen||hostGen!=r.Gen→stale；hard-excluded | 重试拒绝分类 | 裁决H | 已核实 |
| R12 | probe_retry.go:205 | CountRetryPending | SELECT COUNT(*) WHERE family='registry' AND retry_failures>0 AND next_probe_at>? | 无 source_id(全表) | 只读 | next_probe_at | 统计待重试 | 裁决J(全表扫描的 endpoint 化) | 已核实 |
| R13 | probe_retry.go:213 | HostProbeRetryState | SELECT retry_failures,next_probe_at WHERE source_id+family+scope | source_id+scope | 只读 | 无 | 重试状态查询 | 裁决H | 已核实 |
| R14 | recovery.go:59 | RecoveryState | SELECT recovery JOIN sources WHERE source_id+family+scope | source_id+family+scope | 只读 | 状态机 6 态派生 | fail-closed 读模型 | 裁决H/K：tombstone/退役 Endpoint 的读语义 | 已核实 |
| R15 | recovery_expire.go:88 | MaterializeExpired | SELECT recovery JOIN caps WHERE state='ok' AND gen=? | source_id+scope+gen |  BEGIN IMMEDIATE 事务(与 W15 同轮) | gen 比较 | 到期物化候选 | 裁决H | 已核实 |
| R16 | sources.go:363 | registryCandidatesRaw | JOIN recovery ON source_id+family+scope WHERE r.state='ok' | source_id+host | 只读 | state='ok' | Registry 候选筛选(依赖 Node 能力状态) | 裁决I/J | 已核实 |

## 3. 跨模块一致性核对

### 3.1 四类状态粒度（实测 DDL）
| 状态 | 表 | 当前 PK / 粒度 | 事实来源 |
|---|---|---|---|
| Endpoint×Host 局部恢复状态(目标) | registry_host_recovery | 现状 `PRIMARY KEY(source_id,family,scope)` = Source×Host；目标裁决 Endpoint×Host | canonical.sql:289-303；Q2 技术裁决 |
| Node×Host 共享能力状态 | source_host_caps | `PRIMARY KEY(source_id,host)`；DEC-002 已批信任/能力=Node×Host | canonical.sql:77；decision-register:95 |
| Host 级凭据代次 | registry_host_gen | `host TEXT PRIMARY KEY`，gen=gen+1 | canonical.sql registry_host_gen；credwrite.go:147 |
| Node×Host 策略代次 | source_realm_policy | policy_gen 列，作探测 epoch 守卫 | W06/W07/W11/W12 源码 |

### 3.2 Q1 两表与 Q2 Recovery 的身份关联
- source_health `PK(source_id,family)`、source_health_scope `PK(source_id,family,scope,gen)`（canonical.sql:258/278）。
- commit.go:226-274 在同一 `BEGIN IMMEDIATE` 事务内写 health_scope 并 UPSERT recovery；两者共用 `(source_id,family,scope)` 身份、共用 `p.Gen`（Host 凭据代次）。
- 结论：Q1 的 health/scope Endpoint 化必须与 Q2 recovery Endpoint×Host **同一事务同一身份键**改造，否则写回事务内两表身份不一致。

### 3.3 任务链一致性（入队/去重/到期/重试/提交/迟到写回）
| 环节 | 现状身份/代次 | 代码锚点 | Endpoint×Host 待裁决 |
|---|---|---|---|
| 入队 | ListDueHostProbes 按 source_id+scope=host 筛选 | host.go:608-649 | R03/R04/R05 改 endpoint_id |
| 去重/互斥 | `jobKey=Host+"|"+SourceID`；claim 进程内互斥 | hostprobe.go:362-364,380-382 | 去重键须与恢复身份键一致 |
| 到期扫描 | MaterializeExpired/updateExpiredCAS 按 gen CAS | recovery_expire.go:28/88 | gen 语义保持 Host 凭据代次 |
| 重试 | ScheduleHostProbeRetryClassified 双 gen 守卫 | probe_retry.go:108/130 | 退避粒度 Endpoint×Host |
| 结果提交 | commitHostProbeTx UPSERT + gen/digest 校验 | commit.go:187/335 | 裁决A/H |
| 迟到写回 | `curGen!=p.Gen||curDigest!=p.CredDigest`→StaleSnapshot | commit.go:175-195 | 需确认是否加 endpoint 维度票据(DEC-004/005) |

### 3.4 一致性结论
- 当前全链路身份键是 **Source×Host**，各表/任务环节一致（但这正是需改造的对象）。
- `node_gen`/`endpoint_gen` 冻结代码 0 命中——双层票据属 DEC-004/005 待定义，不得写成现状。
- 共享能力(source_host_caps)与局部恢复(recovery)在 commit.go 同事务写，但粒度不同；Endpoint 化后必须分离写入条件（裁决I）。

## 4. 9 条非访问项排除依据
- cmd/db-migrate/main.go:957：`allowedMissingSourceTable` 字符串白名单常量，只判源表可缺失，不执行 SQL、不读取数据。
- gateway/registryprivate.go:535、gateway/registryrace.go:139：结果只用于凭据验证/运维展示的注释。
- runner/hostprobe.go:107、:381：解释调度时间来源的注释。
- store/commit.go:69、store/guard.go:31、store/hostcaps.go:38、store/recovery.go:21：说明性注释。
- 以上 9 条均无 SQL 动作（acts=引用/注释），不构成生产数据访问口，按基线排除。

## 5. 待裁决点汇总（供逐项裁决，本矩阵不选择）
| 编号 | 裁决主题 | 涉及路径 |
|---|---|---|
| 裁决A | 票据是否新增 endpoint_gen 并纳入 UPSERT 键/守卫 | W01,R01 |
| 裁决B | 凭据变更后重置哪些 Endpoint 的 recovery | W02 |
| 裁决C | repo_host 变更时旧 Endpoint recovery 退役保留 vs 删除 | W03,W04,R02 |
| 裁决D | 新 Endpoint recovery 初始 gen 来源 | W05,W16 |
| 裁决E | Node×Host 共享能力重置是否连带重置各 Endpoint recovery | W06,W11,W12,W20 |
| 裁决F | host 启停/策略的作用范围(Node 级 vs Endpoint×Host) | W07,W08,W09,W17,W18 |
| 裁决G | RemoveSourceHost 是否引入代次守卫防迟到写回 | W10 |
| 裁决H | 退避/到期/读回的 gen 守卫是否增加 endpoint 维度 | W13,W14,W15,R11,R13,R14,R15 |
| 裁决I | 共享能力更新的聚合规则(任一 ok / 全部 ok / 加权) | W19,R06,R07,R08,R09,R10,R16 |
| 裁决J | 入队/去重/到期/统计的身份键一致性(含 jobKey) | R03,R04,R05,R12 |
| 裁决K | 退役/tombstone Endpoint 的 recovery 读语义 | R14 |

## 6. 边界声明
- 本矩阵是事实与待裁决点的摊开，**不构成 Q2 设计闭合**，不改变 G1-5 BLOCKED，不计入 G1 阻断项减少。
- 所有方案仅为候选并列后果，**未替项目所有者选择**；不推进任何 DEC 状态。
- 只读产物：未改生产代码、Schema、数据库、设计文档、审计报告、状态文件、decision-register；未提交、未推送。
- 证据缺口均标注「待核实/部分核实」；未把推测写成事实。
