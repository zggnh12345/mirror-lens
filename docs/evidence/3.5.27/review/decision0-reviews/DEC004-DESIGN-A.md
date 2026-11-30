# DEC4-A 生命周期事件矩阵：Node / Endpoint generation 与递增语义审查

- 角色：DEC4-A（生命周期与递增语义），3.5.27 DEC-004 设计审查，只读产物。
- 冻结代码基线：`7a3985cae60f6a3ff9374d0ddcc32224c007e88a`（独立 worktree `/opt/data/cache/scratch/3.5.27-review/dec4-a`，detached）。
- 输入：`_inputs/TASKBOOK.md`（commit `1f72046f`）、`_inputs/DECISION-REGISTER.md`、`_inputs/Q2-MATRIX.md`、`_inputs/G-DESIGN-RECORD.md`。
- 既有裁决（前提，不重复裁）：DEC-001 `sources.id`=Logical Node + Endpoint 独立子实体；DEC-002 仅批可信映射 Node×Host；DEC-009 Endpoint 改址=旧退役新 ID 不继承状态；G=C `relation_instance_id` 独立关系身份。
- 本轮边界：只读；不改代码/Schema/DB；不提交；不改任何 DEC 状态。DEC-003/005/010 保持 OPEN，不提前裁决。
- 标注约定：**【代码事实 file:line】**（`git show <基线SHA>:<path>` 实证）/ **【设计建议】**（DEC4-A 技术建议，非批准）/ **【待裁决】**（归 DEC-004/005/010 等后续层）。

---

## 0. 冻结代码事实总览（generation 现状）

1. **冻结代码中 `node_gen` / `endpoint_gen` 全树 0 命中**（含测试、SQL、`*.go`；`git grep -n -iE 'node_gen|endpoint_gen' <SHA> -- .` 无输出）。因此本报告一切 Node/Endpoint gen 需求均为**目标设计建议**，不是现状机制。**【代码事实】** 与 Q2-MATRIX L6/L147 一致。
2. 冻结代码只有一个进程内 `sourceSlot.gen`（`uint64`），每 Source（当前=Node 粒度）一个槽位；**【代码事实 internal/runner/coord.go:19-27】**：
   - `tryStartTicket` 成功启动递增 `attempt`，`gen` 不自增（`coord.go:65-82`）；
   - 失效只在 `invalidateLocked()` 中 `sl.gen++`，并取消在途网络、清 `inflight`/`rerun`（`coord.go:105-118`）；
   - 写准入 `commitIfValid`（`coord.go:225-235`）与 `commitIfRoundValid`（`coord.go:247-284`）校验 `sl.gen`/`attempt`，后者还校验 Round 成员 `baseURL`/`gen`（`coord.go:272-277`）；
   - 单实例假设明写于 `coord.go:16`（内存代次只保证单进程顺序）。**【代码事实】**
3. 管理变更的统一骨架 `coordinateSource`（`internal/runner/manage.go:44-87`）：取 `sl.mu`（5s deadline）→ 可选取 `roundGuard` → `fn()` 内 Store 事务 → **仅 `changed && err==nil` 才** `sl.invalidateLocked()` + `guard.commit()` + 解锁 + `forget` + `Changed`（`manage.go:65-86`）。事务失败/未变更不产生任何运行期副作用。**【代码事实】**
4. 真正持久化的「代次」有三类，**都不能重解释为 node_gen/endpoint_gen**：
   - `source_realm_policy.policy_gen`（Realm 策略/探测 epoch；**【代码事实 canonical.sql:69】，policy.go:166/238-258**）；
   - `registry_host_gen.gen` + `cred_digest`（Host 凭据代次，**【代码事实 canonical.sql:305-307】，host.go:387-430/454-488，credwrite.go:135-160**）；
   - `registry_host_recovery.gen` 与 `source_health_scope.gen`（均为 Host 凭据代次的投影，**【代码事实 canonical.sql:282/294】，Q2-MATRIX L130/140**；Q2-MATRIX L147 已纠正“双代次守卫”误述：probe_retry.go:139 与 :146 是同一个 Host 凭据代次）。
5. Round 成员身份当前是 `sourceID` 单键（`rd.members[id] = roundMember{baseURL, gen}`，**【代码事实 round_lifecycle.go:59，TASKBOOK L484】**）；同 Node 多 Endpoint 分别注册会覆盖、误杀先注册任务。**【代码事实 TASKBOOK L484-486】**

---

## 1. 生命周期事件矩阵（核心交付）

_gen 列记号：`N+`=必须增 node_gen；`E+`=必须增 endpoint_gen；`—`=不应增；`待裁决`=须由后续 DEC 定；括号内容为受影响实体/范围建议。每条均给触发实体、失效范围、代码入口、事务边界。

| # | 事件（触发实体） | gen 变化 | 失效范围（建议） | 代码入口 file:line（冻结基线） | 事务边界（代码事实） |
|---|---|---|---|---|---|
| E01 | **新增 Node/Source**（Node 创建） | `N+`（新 Node 初值）； Endpoint 随建则 `E+`（新 Endpoint 初值）【设计建议】 | 仅该新 Node/其 Endpoint；不得影响其它 Node | `api.go:658`→`store.go:458 AddSource` | `store.go:518-609` 单 `Begin`：INSERT sources + recovery + policy_gen=1 + caps + 审计，同提交 **【代码事实】**；管理入口 `coordinateSource` 此处未被 API 走（api.go 直接调 Store） |
| E02 | **Node 更新 name/note/preferred**（无 enabled/生命周期变化） | `—`【设计建议】 | 无失效；仅 UI 展示变更 | `manage.go:208`→`store.go:618 UpdateSource` | `store.go:624-687` 单事务；`changed` 恒 true→`invalidateLocked()`（`manage.go:65-75`）**【代码事实】**：现行会无差别 ++slot.gen，建议修订为纯展示字段不增 gen【设计建议】 |
| E03 | **Node 启用开关 0→1（disable→enable）** | `N+`【设计建议】；该 Node 下 Endpoint 是否 `E+` **待裁决**（DEC-004/005） | 该 Node 在途任务/其 Endpoint 子任务；policy_gen 已 ++ 是探测 epoch，不可充当 node_gen | `store.go:643-669`（enabled 分支 + `policy_gen+1`）→`manage.go:218-220` | `store.go:624-687` 同事务含 enabled 与 policy_gen **【代码事实】** |
| E04 | **Node 禁用 1→0** | `N+`（并作废在途）【设计建议】 | 该 Node 全部在途任务与结果 | 同 E03（`store.go:643`，`boolToInt(*enabled)!=wasEnabled` 分支） | 同上；`manage.go:75` 统一失效 **【代码事实】** |
| E05 | **管理员转 pending**（SetSourcePending） | `N+`【设计建议】 | 该 Node 在途任务；probes 重置 `probe_at=0` | `manage.go:116`→`store.go:862 SetSourcePendingTx` | 条件 UPDATE 单 SQL，无独立事务（`store.go:864-874`）；经 `coordinateSource` 失效 **【代码事实】** |
| E06 | **归档 ArchiveSource（手动）** | `N+`【设计建议】；Endpoint 是否 `E+` **待裁决** | 该 Node 在途任务+取消网络+Round 失效；不通知、不登记重跑（`manage.go:129-131`） | `manage.go:131`→`store.go:879 SetStatusWhy` | `store.go:880-931` 单事务：status + `policy_gen+1` + 审计；`old!=status` 且涉及 archived 才 ++policy_gen **【代码事实】** |
| E07 | **自动归档 ArchiveStale** | `N+`【设计建议】 | 逐 Node 串行失效；`ArchiveStaleCandidates` 只读候选在事务外 | `maintain.go:15/55`→`store.go:1016 ArchiveStaleSourceTx`；旧路径 `store.go:1122 ArchiveStale` | `store.go:1016-1076` 单 BEGIN IMMEDIATE（复核+status+policy_gen+1+事件）**【代码事实】**；经 `coordinateSource(id,true,false,true)`（`maintain.go:56`） |
| E08 | **恢复 RestoreSource（archived→pending）** | `N+`【设计建议】；恢复清所有 caps/health/recovery 证据——Endpoint gen 是否 ++ **待裁决** | 该 Node 在途；旧 archived 前证据必须失效 | `manage.go:143`→`store.go:879`（`old=="archived"` 分支 909-925） | `store.go:880-931` 同事务清 caps/health/health_scope/recovery + policy_gen+1 **【代码事实】**；仅 archived 可恢复（`manage.go:145-148`） |
| E09 | **物理删除 Node（DeleteSource）** | Node 消失，gen 无载体；并发控制须靠「删除可见性 + relation_instance_id」（G 已裁），不得复用旧 gen **【设计建议】** | 该 Node 所有 Endpoint/关系/证据；`forget` 槽位 | `manage.go:184`→`store.go:1227 DeleteSource`→`deleteSourceRows` | `store.go:1228-1237` 单事务；`sourceDeleteSQL`（`store.go:1245-1254`）显式删 8 张无 FK/老库表 + sources；CASCADE 表由 FK **【代码事实】**；经 `coordinateSource(forget=true)` |
| E10 | **清理归档 CleanupArchived（物理删除）** | 同 E09；不得把 gen 重置或复用为初值 **【设计建议】** | 同上 | `maintain.go:36/61`→`store.go:1083 CleanupArchivedSourceTx`；旧路径 `store.go:1178` | `store.go:1083-1118` 单 BEGIN IMMEDIATE 双条件复核后 deleteSourceRowsConn **【代码事实】** |
| E11 | **Endpoint 地址变更 ChangeEndpoint** | `E+`（新 Endpoint 身份）且**旧 Endpoint 退役**；Node 身份不变，`N—`（禁止为掩盖 Endpoint 变更增 node_gen）【设计建议，依 DEC-009】 | 旧 Endpoint 的 Realm policy/checks/caps 全清；新 Endpoint 不继承健康/探测/.part；退役不触发 Node 或其它 Endpoint 级联 | `manage.go:91`→`store.go:201 ChangeEndpoint` | `store.go:204-258` 单 BEGIN IMMEDIATE：base_url/probe_at/status 一 SQL + DELETE realm policy + caps 重置 + 审计 + DELETE checks + COMMIT；archived 拒绝、地址未变不失效 **【代码事实】**；`changed` 才 `invalidateLocked()`（`manage.go:93-106`） |
| E12 | **Endpoint 退役（逻辑 tombstone，DEC-009 目标）** | `E+`（旧 Endpoint 转退役态）；`N—`【设计建议】 | 仅该 Endpoint；不得 CASCADE 到 Node/兄弟 Endpoint | 冻结代码**无独立 tombstone 入口**；现状 `store.go:201` 原地改址（DEC-009 已判定破坏性） | 【代码事实】现状无此路径； tombstone 事务边界 **待裁决**（DEC-003 关联表/历史身份未定，DEC-009 已裁「退役≠物理删」） |
| E13 | **新 Endpoint 创建（同一 Node 下）** | `E+`（新 ID 初值）；`N—`【设计建议】 | 只新 Endpoint 的任务/关系 | 冻结代码无独立 Endpoint 实体（DEC-001=A 待实现）；相近写口 `hostcaps.go:395 AddSourceHost` | `hostcaps.go:401-484` 单 BEGIN IMMEDIATE：caps + policy_gen + 健康/recovery 重置 **【代码事实】** |
| E14 | **Endpoint 重新启用 / 恢复（disable→enable）** | `E+`【设计建议】；禁止靠降 gen 或复用旧 gen 复活旧任务 | 该 Endpoint 在途任务与子槽；旧票据必须失效 | 冻结代码无 Endpoint 级启停；近似 Node 级 `store.go:646-660`（0→1 清 retry_failures） | 【代码事实】Node 级同事务；Endpoint 级 **待裁决** |
| E15 | **Node×Host 关系新增 AddSourceHost** | `—`（关系是独立身份 G，node/endpoint gen 不因“加关系”而增）【设计建议，依 G=C】 | 新关系取得新 `relation_instance_id`；旧任务不得利用新关系 | `manage.go:196`→`hostcaps.go:395 AddSourceHost` | `hostcaps.go:401-484` BEGIN IMMEDIATE；`withRound=false` 不取 Round 许可（`manage.go:194-198`）**【代码事实】** |
| E16 | **Node×Host 关系删除 RemoveSourceHost（含 ABA 删除重建）** | `—`（关系身份由 relation_instance_id 保证跨删除存活；不得用 endpoint_gen 代偿）【设计建议，依 G=C】 | 旧关系的 Commit/Retry 必须拒；新关系新 ID | `api/hosts.go:115`→`hostcaps.go:488 RemoveSourceHost` | `hostcaps.go:494-553` BEGIN IMMEDIATE 删 caps/health/policy/health_scope/recovery + 事件；无跨删除关系代次守卫 **【代码事实】**；ABA **待裁决（G/DEC-005）** |
| E17 | **Host 归属变更 SetRepoHost** | `—`（Host 关系维度）；若按 DEC-009 改址语义则另走 E11 的 `E+`【设计建议】 | 旧 Host 的 caps/policy/health/recovery 全清；新 Host 重建 | `host.go:78 SetRepoHost`→`withSourceLive` | `host.go:83-185` 单事务经 withSourceLive（`host.go:269-291`）**【代码事实】** |
| E18 | **Host 凭据轮换 ApplyCredChanges / ApplyCredWrite** | `—`（Host 凭据代次 `registry_host_gen.gen+1`，非 node/endpoint gen）【代码事实 host.go:454-488；credwrite.go:135-160】 | 该 Host 下所有 Node/Endpoint 的能力结论/recovery 重置为 initial | `host.go:454/490`；`credwrite.go:147` | `host.go:464-487` BEGIN IMMEDIATE；credwrite 同事务 CAS gen+1 **【代码事实】** |
| E19 | **Host 级启停 SetSourceHostEnabled** | `—`（不应增 node_gen；是否增 endpoint_gen **待裁决**）【设计建议】 | 该 Node×Host 子槽；enable 时 policy_gen+1 + 健康/recovery 清 | `hostcaps.go:311 SetSourceHostEnabled` | `hostcaps.go:317-391` BEGIN IMMEDIATE **【代码事实】**；不经 `coordinateSource`（api/hosts.go:145 直调），存在 gen 失效缺口 **【待裁决】** |
| E20 | **重置 Host 判定 ResetSourceHostVerdict / ResetHostCaps** | `—`（policy_gen 充当探测 epoch 已 ++；非 node/endpoint gen）【设计建议】 | 该 Node×Host 的旧探测结果失效 | `hostcaps.go:557`；`host.go:536 ResetHostCaps` | 各为单事务（`hostcaps.go:563-628`；`host.go:537-573`）**【代码事实】** |
| E21 | **探测结果写回 CommitHostProbe / SetCapsLive / NoteProbe** | `—`（明确禁止：健康观测/探测结果/吞吐量不得增 gen）【设计建议】 | 只更新证据行；已被 gen/凭据/策略快照守卫拒绝迟到结果 | `sources.go:107/117`；`store.go:752 SetCapsLive`；`commit.go:123 commitHostProbeTx` | `commit.go:102-120` BEGIN IMMEDIATE；守卫见 commit.go:152-190、upsertHostCapsGuardedConn `store.go:721-750` **【代码事实】** |
| E22 | **回源吞吐/熔断/普通事件写回 AddProxySpeed/AddLiveSpeed/RecordOutcome/SourceEvents** | `—`（严禁增 gen）【设计建议】 | 无失效；仅观测/熔断状态 | `sources.go:637/647/910/1001 ClearBreakerStates` | `sources.go:923-967` 单事务 + rev 守卫 **【代码事实】** |
| E23 | **到期物化 MaterializeExpired / 重试退避 ScheduleHostProbeRetryClassified** | `—`（写回用 Host 凭据代次 CAS，不是 gen 递增事件）【设计建议】 | 按 Host 代次 CAS 拒绝旧证据；Retry 缺 policy_gen 校验 **待裁决** | `recovery_expire.go:26/49`；`probe_retry.go:82` | `recovery_expire.go` 单 BEGIN IMMEDIATE；`probe_retry.go` BEGIN IMMEDIATE **【代码事实】**；Q2-MATRIX L158/245 已列缺口 |
| E24 | **Wake / 合并 rerun（调度侧）** | `—`（attempt ++ 属任务实例身份，不是 gen）【代码事实 coord.go:80；manage.go:165-181】 | 仅任务去重/唤醒，不改生命周期代次 | `manage.go:165 Wake` | 无 Store 事务；经槽位 markRerunLocked **【代码事实】** |

矩阵事件数：**24**（E01–E24）。

---

## 2. 逐事件 gen 判定归总

- **必须增 node_gen**：E01（初值）、E03/E04（Node 启停）、E05（转 pending）、E06/E07（归档）、E08（恢复）、E09/E10（物理删除→旧 gen 必须失效且不得复用）。**【设计建议】**
- **必须增 endpoint_gen**：E01（新 Endpoint 初值）、E11（改址→新 Endpoint）、E12（退役）、E13（新建）、E14（重启用）。**【设计建议】**
- **两者都不增**：E15/E16（关系增删，身份归 `relation_instance_id`）、E17/E18（Host 归属/凭据，归 Host 凭据代次）、E19/E20（Host 级启停/判定重置，归 policy_gen/Host 代次）、E21–E24（探测/吞吐/熔断/退避/调度）。**【设计建议】**
- **不应增的明确清单（任务书“健康观测/探测结果/吞吐量”硬约束）**：`NoteProbe`/`NoteProbeScoped`（`sources.go:107/117`）、`AddProxySpeed`/`AddLiveSpeed`（`sources.go:637/647`）、`RecordOutcome`/`SourceEvents`（`sources.go:910/1010`）、`CommitHostProbe`（`commit.go:123`）、`MaterializeExpired`/`ScheduleHostProbeRetryClassified`（`recovery_expire.go:49`/`probe_retry.go:82`）。若这些路径增 gen，会造成每次探测作废全部在途任务并自我触发的失效风暴。**【设计建议】**

---

## 3. 同一 Node 多 Endpoint 的影响范围

- **Node 级变化**（启停/归档/恢复/删除，E03–E10）：影响该 Node 下**全部 Endpoint** 的在途任务与写入准入——node_gen 一旦 ++，所有携带旧 node_gen 的 Endpoint 子任务都应被拒。**【设计建议】**
- **Endpoint 级变化**（改址/退役/新建/重启用，E11–E14）：原则上只失效**该 Endpoint** 的任务与关系；**不得连带增 node_gen**，否则一个 Endpoint 故障会无差别作废同 Node 其它 Endpoint 的合法任务。此为「为覆盖关系增删而无差别增 Node/Endpoint gen」的严禁项。**【设计建议】**
- **一票语义不得被 gen 改变**：Round 成员永远是 Node、每 Node 每轮最多注册一次（**【代码事实 TASKBOOK L484-486】**；DEC-002 已裁投票身份=Node）。node_gen/endpoint_gen 仅作提交权/失效守卫，**不得进入分母计算或改变“一 Node 一票”**。E11 改址即便换 Endpoint 身份，也不得使该 Node 在 Round 中多注册一票。**【设计建议，归属 DEC-005/010 保持 OPEN】**
- **并发模型未定**：M1/M2/M3 尚未冻结（TASKBOOK L430-440）；current `sourceSlot` 是 Node 级单飞（L428）。endpoint_gen 的物理载体（是否每 Endpoint 独立槽位/独立计数）**待裁决（DEC-004/005）**，本报告只定逻辑语义。

---

## 4. DEC-009 旧 Endpoint 退役 → 新 Endpoint 创建 与 generation 衔接

- **DEC-009 已裁**：地址变化=旧 Endpoint 退役（tombstone 保留身份与历史）+ 新地址创建全新 Endpoint ID；新 Endpoint 不继承旧健康/探测/.part；退役不触发 Node/其它 Endpoint CASCADE；物理删除与逻辑退役分离（DECISION-REGISTER L114-123）。**【代码事实：裁决原文】**
- **冻结代码实况**：`ChangeEndpoint`（`host.go:201-259`）是原地 `UPDATE base_url` + 删 Realm policy + 删 checks + caps 重置（**【代码事实 host.go:235/239/243/251】**），正是 DEC-009 拒绝的破坏性替换；无 tombstone/新 ID。**【代码事实】**
- **generation 衔接建议**【设计建议】：
  1. 旧 Endpoint 退役时 `E+`（旧 Endpoint 代次推进到退役态，携带旧 `endpoint_gen` 的在途任务全部拒绝）；
  2. 新 Endpoint 创建分配**全新 Endpoint ID + 新 `endpoint_gen` 初值**，与新 `relation_instance_id`（G=C）一一对应；
  3. **node_gen 不变**——改址是 Endpoint 身份替换，不是 Node 生命周期事件；严禁为掩盖关系增删而 ++node_gen；
  4. 新 Endpoint **不继承**旧 Relationship 的 `relation_instance_id`/Recovery/退避/policy snapshot，符合 G 冻结语义 §4/§7（G-DESIGN-RECORD L41-52/68-73）；
  5. 退役/新建必须在**同一 BEGIN IMMEDIATE 事务**内线性化，COMMIT 成功后才派发新任务（G-DESIGN-RECORD §8/L114 硬规则）。
- **禁止互替**：不得用 `endpoint_gen` 取代 `relation_instance_id` 来覆盖删除重建 ABA（G-DESIGN-RECORD L172 明指 endpoint_gen 与关系生命周期不是同一维度）；退役后立即拆分仍属 DEC-003 未决的关联表迁移边界。**【待裁决】**

---

## 5. 严禁项逐条核对

| 严禁项 | 本报告的守卫 |
|---|---|
| node_gen 取代 endpoint_gen | §2/§3 分层：E11–E14 只 `E+`，明写 `N—`；禁止用 node_gen 作废同 Node 其它 Endpoint。 |
| endpoint_gen 取代 relation_instance_id | §4.5 与 E16：关系增删 `—`，ABA 由 relation_instance_id 承担，明引 G-DESIGN-RECORD L172。 |
| 为覆盖关系增删而无差别增 Node/Endpoint gen | §2「不增」清单、§3 影响范围段、E15/E16。 |
| gen 改变 Node 一票语义 | §3 末段：gen 不入分母/注册位；Round 成员=Node（TASKBOOK L484-486）。 |

---

## 6. 待裁决与 OPEN 项（本轮不裁）

- **DEC-004（本 DEC）**：node_gen/endpoint_gen 的**物理载体、初值、递增原子性、票据字段与校验点**——本报告只定「哪些事件增/不增」的逻辑语义，载体实现留 DEC-004 定案。**【待裁决】**
- **DEC-005**：多实例/fencing（G-DESIGN-RECORD §12.1）、Round 去重与分母口径、重试守卫（G-T7 双守卫）、E19（Host 直调不经 coordinateSource）的 gen 失效缺口。**【待裁决】**
- **DEC-010**：Endpoint→Node 健康聚合反向写回禁止；E21/E22 的健康观测不得触发 gen。**【待裁决】**
- **DEC-003**：退役 tombstone 与 9 CASCADE 表的历史身份/物理清理边界，退役触发 CASCADE 的禁止兑现。**【待裁决，保持 OPEN】**
- **DEC-008**：`rebuildSequences`（`cmd/db-migrate/main.go:1470-1513`）未保留 `seq_old`（`:1496 DELETE FROM sqlite_sequence`、`:1508 仅按 max(id) 插入），须先修复才能承载任何依赖 AUTOINCREMENT 的关系身份/Endpoint 新 ID。**【代码事实 + G-DESIGN-RECORD L12/L74-81】**

---

## 7. 边界声明

- 本报告为 DEC4-A 独立只读审查产物；不构成任何 DEC 批准，不推进 DEC 状态，不解除 G1-5 BLOCKED，不授权实现。
- 所有代码锚点以冻结基线 `7a3985ca` 为准，行号来自 `git show <SHA>:<path>`；每条结论已标注【代码事实】/【设计建议】/【待裁决】。
- 交付仅本文件；未改代码、Schema、DB，未提交。
