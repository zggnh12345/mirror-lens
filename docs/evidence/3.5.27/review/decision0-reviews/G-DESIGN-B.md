# G-B 独立只读审查 — 并发竞态、ABA、Commit/Retry 统一守卫与事务线性化

> 性质：G 层设计裁决 B 的独立只读技术审查。只取证、不裁决、不预选载体、不推进 DEC/G1。
> 代码基线：`/opt/data/cache/scratch/3.5.27-review/consolidated-audit`（detached，HEAD=a920cb1a；`git diff 7a3985ca -- internal/ main.go cmd/` 为空，代码树等于冻结 7a3985ca；`git status --porcelain` 仅列历史审计产物，未跟踪）。
> 必读证据已逐一读原文：commit.go / probe_retry.go / hostcaps.go / hostprobe.go / coord.go / taskbook-frozen.md（L405/438/486、R2.3-17 L1316-1320、§6.5/§6.6 L1424）、A-DESIGN-RECORD.md、Q2 矩阵 v2 §5.1、canonical.sql。
> 证据分层标签：`【代码事实】` 本次独立从冻结代码读取；`【任务书】` 任务书原文约束；`【已批准 DEC】` 已批裁决（仅作前提，不外推）；`【技术建议】` 本次审查提出的待审方案；`【待裁决】` 属 G 或后续 DEC，本文件不选定。

## 0. 一句话结论

`【代码事实】` 当前 Commit 与 Retry 各自都在 `BEGIN IMMEDIATE` 事务内完成「读—比—写」，DB 层写者串行化成立；但两套守卫**不同一套**（Retry 缺 policy_gen 校验、二者都无 relation_gen / Endpoint 身份 / attempt），关系代次字段**完全不存在**。因此：单纯删除能被挡住，删除后重建（ABA）的迟到 Commit 与迟到 Retry 都挡不住；HostProbe 写路径没有接入 coord.go 已有的 attempt 线性化原语。`【待裁决】` 关系代次的载体、初值、递增、删除重建不得重置、票据携带与 Commit/Retry 统一守卫，属裁决 G。

---

## 1. 所有旧任务写入入口追踪（全部带 path:line）

### 1.1 正常 Commit 入口链
| 环节 | 代码事实（path:line） |
|---|---|
| 唯一写回入口 | `internal/store/commit.go:72` `CommitHostProbe`；事务外壳 `:95-121` |
| BEGIN IMMEDIATE | `commit.go:102`；未提交标志 `:105`；defer ROLLBACK `:106-110`；COMMIT `:116`，成功标志 `:119` |
| 事务体 | `commit.go:123` `commitHostProbeTx`；由 `:112` 在持写锁连接上调用 |
| 票据结构 | `commit.go:42-64` `HostProbeCommit`：SourceID/Host/Cap/PathMode/Reason/Transport/At/ErrText/Gen/CredDigest/HasCredential/PolicyGen/HasPolicyGen/TTL。**无** endpoint_id / node_gen / endpoint_gen / relation_gen / BaseURL 快照 / attempt |
| 源存在/未归档 | `commit.go:129-140`（status 查询、archived → SourceUnavailable） |
| caps 存在性 | `commit.go:141-146`（`hostCapsConn`；无行 → `HostCapsSourceChanged`）；enabled 检查 `:148-151` |
| policy_gen 校验 | `commit.go:152-165`（`HasPolicyGen=true` 才校验，`false` 跳过；缺行折算 pg=0 at `:156-157`；不等 → `HostCapsStaleSnapshot` `:161-164`） |
| gen/digest 三态与 stale | `commit.go:167-190`：缺行且（有凭据或 gen≠0）→ Stale `:174-178`；缺行且无凭据 gen=0 → `INSERT OR IGNORE ... gen=0` `:179-183`；有行则 `curGen!=p.Gen || curDigest!=p.CredDigest` → Stale `:186-189` |
| 能力写回 | `commit.go:217` `upsertHostCapsConn`；诊断 `:220-223` |
| scoped 健康 | `commit.go:228-249`（`INSERT ... ON CONFLICT ... gen=p.Gen`）；读回 `:251-264` |
| 读旧 recovery | `commit.go:266-283`（`_ = hasRecovery` at `:283`——hasRecovery 被丢弃，DeriveInput 恒传 `HasRecovery:true` at `:303`） |
| 派生 | `commit.go:288-332` → `internal/store/recovery.go:104-141` `DeriveState` |
| Recovery UPSERT | `commit.go:334-345`（`ON CONFLICT(source_id,family,scope) DO UPDATE`，写 state/gen/next/rec_failures 等；`gen` 写 `p.Gen` at `:344`） |

### 1.2 Retry 入口链
| 环节 | 代码事实（path:line） |
|---|---|
| 票据结构 | `internal/store/probe_retry.go:16-21` `HostProbeRetry`：SourceID/Host/Gen/At。**无** policy_gen / relation_gen / Endpoint 身份 / attempt |
| 公开入口 | `probe_retry.go:74-77` `ScheduleHostProbeRetry` → `:82` `ScheduleHostProbeRetryClassified` |
| BEGIN IMMEDIATE | `probe_retry.go:94`；defer ROLLBACK `:97-103`（用 Background ctx 放写锁）；COMMIT `:160`，成功标志 `:163` |
| 读 CAS 前值 | `probe_retry.go:107-110`（retry_failures, next_probe_at）；`next > At` → CASLost `:117-119` |
| UPDATE（ blindness 关键） | `probe_retry.go:129-149`：只 SET `next_probe_at/retry_failures/updated_at`；WHERE 仅含 `gen=?`（`:133/145`，Host 凭据代次）、`next_probe_at<=?`、`state<>'hard-excluded'`、`registry_host_gen g.gen=?`（`:136-137`）、`sources enabled & 未归档`（`:138-140`）、`source_host_caps enabled EXISTS`（`:141-142`）。**无 policy_gen、无关取代次、无 Endpoint 身份** |
| 拒绝分类 | `probe_retry.go:169-196` `classifyRetryReject`（只按 rec.gen/hostGen/enabled/status/hasCaps/state 分类，`:189-194`） |
| 退避计数 | `probe_retry.go:23-52`（15s 起、7 次封顶、10m 上限） |
| Gauge 统计 | `probe_retry.go:198-207` `CountRetryPending`（`retry_failures>0 AND next_probe_at>?`）；诊断读 `:211-222` |
| 调用点 | `internal/runner/hostprobe.go:558-579` `scheduleRetry`；触发原因 `:404-423`（stale/cancel 不排程，`:417-422`） |

`【代码事实】` 更正一处常见笼统表述：Retry **并非事务外写**——`:94` 确实在 `BEGIN IMMEDIATE` 内；缺口在**守卫集合弱于 Commit**，不是缺事务。

### 1.3 任务创建 / 入队 / 去重 / claim / release
| 环节 | 代码事实（path:line） |
|---|---|
| 入队唯一权威 | `internal/store/host.go:598-644` `ListDueHostProbes`（JOIN caps、LEFT JOIN `registry_host_gen`/`source_realm_policy`；条件 `s.status<>'archived'` `:615`、`c.enabled=1` `:619`、`effective_status<>'Mismatch'` `:620`、无 hard-excluded `:621-623`、recovery 缺行或 next 到期 `:624-628`；投影 `COALESCE(g.gen,0), COALESCE(p.policy_gen,0)` `:610`） |
| 任务结构 | `internal/runner/hostprobe.go:20-34` `HostProbeJob`（SourceID/Host/Gen/PolicyGen/HasPolicyGen/BaseURL/Repo/Tag） |
| 构造 | `hostprobe.go:298-348` `jobs()`；白名单过滤 `:349-360` |
| 主循环 | `hostprobe.go:190-236` `Once()`；物化过期 `:197-203`；并发闸门 `:210-224` |
| 去重键 | `hostprobe.go:362-364` `jobKey = Host + "|" + SourceID`（**无 Endpoint 维度**） |
| claim（进程内） | `hostprobe.go:382-390`（`r.mu` 保护的 `r.state[key]` map，仅挡本进程同 key 并发） |
| release（进程内） | `hostprobe.go:394-398`（`delete(r.state,key)`，runOne 的 defer at `:442`） |
| slot 层去重 | `internal/runner/coord.go:67-82` `tryStartTicket`（inflight 时合并 rerun、不建第二个任务 `:70-76`；成功启动 `attempt++` `:80`）；`:209-220` `finishWithTicket`（gen+attempt 双匹配才清 inflight）；`:109-118` `invalidateLocked`（gen++、cancel、清 inflight/rerun） |
| 迟到保护原语 | `coord.go:225-235` `commitIfValid`；`coord.go:247-284` `commitIfRoundValid`（持 sl.mu → 校验 gen+attempt → 持 barrier.RLock → 校验 Round 身份/成员票据/baseURL/gen → **同一持锁区间内执行 fn 至 COMMIT**，`:245-246` 注释明确读锁覆盖到 COMMIT） |
| 再入队 | Retry 写 `next_probe_at` → 下一轮 `ListDueHostProbes:628` 重新捞起（`:556-557` 注释） |

`【代码事实】` **关键分叉**：HostProbe 写回在 `hostprobe.go:511-526` **直接调用** `Store.CommitHostProbe`，全程**没有**经过 `commitIfValid` / `commitIfRoundValid`；`coord.go` 的原语服务于 Hub / consensus 路径（`coord.go:240` 注释列举 AddCheck/TouchProbe/CommitHubProbe）。这些原语在 `p0_1_*_test.go` 有覆盖，但 HostProbe 路径不在其内。

### 1.4 关系删除 / 重建 / Endpoint 退役
| 环节 | 代码事实（path:line） |
|---|---|
| 删除 | `internal/store/hostcaps.go:488-554` `RemoveSourceHost`：`beginImmediate` `:494`；archived 拒 `:512-514`；caps 存在检查 `:515-521`；DELETE caps `:522`、docker/ghcr health `:527-536`、realm policy `:537`、health_scope `:540`、recovery `:543`、事件 `:546`；COMMIT `:549`，defer rollback `:499-504`。**全程无关系代次递增/留存** |
| 重建 | `hostcaps.go:395-485` `AddSourceHost`：`beginImmediate` `:401`；caps INSERT/启用 `:429-432`；policy INSERT **`policy_gen=1`** `:435-441`（已存在则 +1）；清 caps 状态 `:446-449`；删 scope `:451-454`；recovery 重置 initial `:455-459`；recovery INSERT 的 `gen = COALESCE((SELECT gen FROM registry_host_gen WHERE host=?),0)` `:469-475` —— **取的是未变的 Host 凭据代次**；事件 `:477`；COMMIT `:480` |
| Endpoint 改址 | `internal/store/host.go:197+` `ChangeEndpoint`：单事务改 base_url/status、删 policy/能力/旧 checks；`:198-201` 注释明确**不重置 registry_host_recovery**。同样不推进任何关系代次 |
| 退役 | `commit.go:138-140`、`hostcaps.go:421-423`、`probe_retry.go:138-140`（源 enabled/archived 门）、`host.go:615`（调度排除） |
| 代次本体 | `internal/store/schema/canonical.sql:305-309`：`registry_host_gen(host TEXT PRIMARY KEY, gen, cred_digest, ...)` —— **Host 级**；`:289-303`：`registry_host_recovery PRIMARY KEY(source_id,family,scope)`；`:64-72`：`source_realm_policy PK(source_id,host)`；`:77-91`：`source_host_caps PK(source_id,host)` |

### 1.5 事务提交 / 回滚汇总
| 入口 | BEGIN | COMMIT | ROLLBACK 保证 |
|---|---|---|---|
| CommitHostProbe | `commit.go:102` | `:116` | `:106-110` defer，靠 `committed` 标志；tx 体报错 `:112-115` 时未置标志 → 回滚 |
| ScheduleHostProbeRetryClassified | `probe_retry.go:94` | `:160` | `:97-103` defer，Background ctx 保证即使上层取消也放锁 |
| AddSourceHost | `hostcaps.go:401` | `:480` | `:407-411` defer rollbackConn |
| RemoveSourceHost | `hostcaps.go:494` | `:549` | `:499-504` defer rollbackConn |

---

## 2. 关系代次的读取—比较—Recovery 写入是否在同一事务线性化边界内

### 2.1 当前已线性化的部分（正结论）
`【代码事实】` `CommitHostProbe` 在 `BEGIN IMMEDIATE`（`commit.go:102`）到 `COMMIT`（`:116`）之间，顺序完成：caps 存在性 `:141-146` → policy_gen 比较 `:152-165` → Host gen/digest 三态比较 `:167-190` → scoped 写 `:228-249` → recovery 读 `:266-283` → recovery UPSERT `:334-345`。SQLite `BEGIN IMMEDIATE` 取写锁，故这些**被检查字段**的「读—比—写」确实在单一写事务线性化点内；任一失败经 defer 回滚，无部分写入。`【代码事实】` Retry 同理：`:94`→`:160` 内完成 SELECT `:107-110`、UPDATE `:129-149`、COMMIT。

### 2.2 缺口：事务外检查 / 盲目写入定位
`【代码事实】` 逐项列出当前**不在线性化边界内**或**根本没有守卫**的步骤：

1. **关系代次完全缺席**：`HostProbeCommit`（`commit.go:42-64`）、`HostProbeRetry`（`probe_retry.go:16-21`）、`HostProbeJob`（`hostprobe.go:20-34`）均无 relation_gen；canonical.sql 无任何关系代次列；RemoveSourceHost（`:522-545`）删除时不写、AddSourceHost（`:435-441/470-475`）重建时不继承。Recovery UPSERT（`commit.go:334-345`）的 `gen` 写的是 `p.Gen`（Host 凭据代次，`commit.go:344`），**写入时并不携带"这是哪个关系实例"的身份**——这是盲目写入，不是关系级 CAS。
2. **Endpoint / Node 身份与代次在事务外且不存在**：票据无相应字段；`runOne`（`hostprobe.go:511-526`）构造提交时只用 `j.*` 与 `snap.*`（`snap` 来自 `HostGenState` at `:449`，只含 Host gen/digest）。`【任务书】` R2.3-17（`taskbook-frozen.md:1316-1320`）要求提交时**同时**验证 Node 身份+Node gen 与 Endpoint 身份+Endpoint gen，约束点落在 `commitIfRoundValid`（`:1320`、L1424）；HostProbe 路径未满足。
3. **attempt 未进入 HostProbe 写准入**：`coord.go:247-284` 原语正确，但 `hostprobe.go:511` 不经过它；HostProbe 的互斥是进程内 `claim/release`（`:382-398`）。`【任务书】` L405/L438 要求分析 attempt；A 记录 §3/§4 要求 attempt 校验与最终写入线性化、不得先校验后释放锁再写库（TOCTOU）。当前 HostProbe 无 attempt 可校验。
4. **context 取消不是线性化点**：`hostprobe.go:487/505` 两次 `parent.Err()` 检查，`:504` 注释自述「这不是原子的取消保证」；`coord.go:13` 明确 CancelFunc「不作为写入准入机制」。进程退出/取消后 goroutine 仍可能提交。
5. **policy_gen 旁路在事务内被显式跳过**：`commit.go:152` `if p.HasPolicyGen`，false 时整段不校验；`hostprobe.go:523-524` 直接透传 `j.HasPolicyGen`。A 记录 §7 已裁决废止该旁路，当前代码未落实。
6. **policy 只比数值不比内容**：`commit.go:154-155` 只 SELECT `policy_gen`；无 policy digest 字段。A 记录 §2/§11(7) 要求 PolicyDigest 守卫。
7. **Recovery.gen 是凭据代次的镜像，不是独立记忆**：`commit.go:302/304/310` 的 `CurrentGen/RecoveryGen/ScopedGen` 全为 `p.Gen`；`recovery.go:119-120` 要求三者相等才判当前代次。`AddSourceHost` 重建时把 recovery.gen 填回**未变的** Host gen（`hostcaps.go:472`），所以"新关系"与"旧任务"在 DB 看来 gen 相同。

### 2.3 结论
`【代码事实】` 能满足 A 记录 §3「读取、比较、Recovery 写入同事务」的，仅限它**已经拥有的那几个字段**（caps 存在性、policy_gen 数值、Host gen/digest）。`【待裁决】` G 要引入的关系代次若要成立，其读取、与票据快照的比较、以及 Recovery UPSERT 必须落在**同一个** `BEGIN IMMEDIATE` 区间内（与 `commit.go:102-116` 同形），且 Commit 与 Retry 必须共用同一套守卫；否则会重现「Commit 拒绝、Retry 写回」的弱守卫旁路（A 记录 §3 明确禁止）。`【技术建议】` 关系代次的权威读取点应在 `commitHostProbeTx` 与 `ScheduleHostProbeRetryClassified` 的事务体开头，与 caps 存在性检查相邻；不在 `jobs()`、`claim()`、`runOne()` 等事务外位置。载体（独立表 / 现有表新增列 / 其他）不预设。

---

## 3. G-T1 ~ G-T14 十四个验收场景（逐一：代码时序 + 预期 + 当前是否满足 + 缺口）

> 编号说明：`【技术建议】` 本审查按下述覆盖面自行枚举 G-T1~G-T14（本轮上下文未给出权威场景清单）；其中 G-T5/G-T6/G-T7/G-T8 按任务指定主题固定。四项 Q2 矩阵 §5.1 的 T1–T4 分别映射为 G-T1/G-T2/G-T3/G-T4；任务书 T45/T46/T42/T43（`taskbook-frozen.md:2271-2275`）是 Hub/consensus 路径用例，不能替代 HostProbe 场景。

### G-T1 删除后未重建，旧 Commit 迟到
- **代码时序/事务依据**：T0 任务取 Host gen/digest/policy_gen 快照（`hostprobe.go:449`、`host.go:610`）；T1 `RemoveSourceHost`（`hostcaps.go:494` BEGIN IMMEDIATE → `522` DELETE caps → `537/540/543` DELETE policy/scope/recovery → `549` COMMIT）；T2 旧任务 `CommitHostProbe`（`commit.go:102` BEGIN IMMEDIATE → `:141` hostCapsConn 返回 nil → `:146` `HostCapsSourceChanged` → defer `:108` ROLLBACK）。
- **预期**：拒绝，caps/scoped/recovery 零写入。
- **当前是否满足**：**满足**【代码事实】。写锁串行化 + caps 存在性检查（`:145-146`）闭合。
- **缺口**：只对"未重建"成立；且无 HostProbe 专用回归用例（任务书 T45/T46 不覆盖此路径）。

### G-T2 删除后重建（ABA），旧 Commit 迟到
- **代码时序/事务依据**：T0 任务快照 policy_gen=P、Host gen=G、digest=D；T1 同 G-T1 删除；T2 `AddSourceHost`（`hostcaps.go:429` 建 caps；`:435-441` 建 policy 且 **`policy_gen=1`**；`:455-459` recovery 重置；`:470-475` recovery.gen=未变的 Host gen=G）；T3 旧任务 Commit：`commit.go:152-165` 比 policy —— 若 P=1 则匹配；`:167-190` 比 gen/digest —— G/D 未变则匹配；一路通过到 `:217` caps 写回与 `:334-345` recovery UPSERT。
- **预期**：旧关系实例的任务必须被拒绝，不得写回新关系。
- **当前是否满足**：**不满足**【代码事实】。存在真实 ABA 窗口：只有 policy_gen 偶然≠1 或凭据恰好轮换才"碰巧"挡住，非机制保证。Q2 矩阵 §5.1 ②③ 同结论。
- **缺口**：跨删除不重置的关系代次；票据携带；Commit 入口校验（A 记录 §1.2/§3，裁决 G 未定）。

### G-T3 删除后重建，旧 Retry 迟到写入
- **代码时序/事务依据**：时序同 G-T2，但 T3 走 `ScheduleHostProbeRetryClassified`（`probe_retry.go:94` BEGIN IMMEDIATE → `:107` SELECT → `:129-149` UPDATE → `:160` COMMIT）。CAS 仅 `gen=G`（未变，`:133/145`）、`next<=At`、`state<>'hard-excluded'`、`registry_host_gen.g.gen=G`（`:136-137`）、sources enabled（`:138-140`）、caps enabled EXISTS（`:141-142`）——重建后这些**全部成立**；**无 policy_gen、无关取代次**。rows=1 → 写 `next_probe_at/retry_failures`。
- **预期**：旧任务退避状态不得落到新关系。
- **当前是否满足**：**不满足**【代码事实】。`probe_retry.go:129-149` 明确无 policy_gen 检查（Q2 §5.1 ④；A 记录 §3 "当前 probe_retry.go 的 UPDATE 无 policy snapshot"）。
- **缺口**：Retry 必须与 Commit 共用同一守卫集合；这是"只保护 Commit 放过 Retry"禁止捷径的直接实例。

### G-T4 合法新任务在重建后能正常 Commit 与 Retry（反向回归）
- **代码时序/事务依据**：`AddSourceHost` 后 `ListDueHostProbes`（`host.go:608-644`）按新 caps/policy/gen 入队；`jobs()`（`hostprobe.go:298`）构造 `j.PolicyGen=p.policy_gen=1`、`j.Gen=g.gen=G`；`runOne`（`:449` HostGenState → `:511` Commit）在 `commit.go:152-190` 通过；失败路径 `scheduleRetry`（`:558`）在 `probe_retry.go:129-149` 通过。
- **预期**：新任务成功写回且退避可写，证明新关系未被旧任务污染。
- **当前是否满足**：**满足**【代码事实】（在 policy/凭据未再变的条件下）。
- **缺口**：引入关系代次后必须重验本场景——新任务须从权威处取得**新**代次，否则会被新守卫一并拒绝；这是防"过度收紧"的反向门禁。

### G-T5 删除与 Commit 竞争——两种顺序
- **顺序 A（Delete 先 COMMIT）**：`RemoveSourceHost` `hostcaps.go:549` COMMIT 先于 `CommitHostProbe` `commit.go:102` 取锁 → 旧任务见 caps 不存在 → `:146` SourceChanged，零写入（同 G-T1）。
- **顺序 B（Commit 先取锁）**：`commit.go:102` 持写锁 → `:141-190` 校验 → `:217/234/240/334` 全部写回 → `:116` COMMIT；`RemoveSourceHost` 的 `beginImmediate`（`hostcaps.go:494`）阻塞至 COMMIT 后执行删除 → 最终状态为"已删除"，不留旧结果。
- **预期**：两种顺序均不出现"旧结果写入已删除关系"或"删除后又冒出新写入"。
- **当前是否满足**：**满足**【代码事实】。SQLite `BEGIN IMMEDIATE` 单写锁使两方线性化，全有或全无；`commit.go:106-110/116`、`hostcaps.go:499-504/549` 完整。
- **缺口**：只证明"删除 vs Commit"两方。加代次后要重验"删除 vs 重建 vs Commit vs Retry"四方；进程内 `claim/release`（`hostprobe.go:382-398`）不参与该线性化；`reconcileRepos`（`:261`）只清 cap 不动 recovery，不是第四方守卫。

### G-T6 旧任务与新任务并发 attempt
- **代码时序/事务依据**：`coord.go:67-82` `tryStartTicket` 在 `sl.mu` 内 `attempt++`（`:80`），inflight 时合并 rerun 不建第二个（`:70-76`）；`finishWithTicket`（`:209-220`）仅 (gen,attempt) 双匹配才清 inflight；`invalidateLocked`（`:109-118`）gen++ 并解除旧所有权；`commitIfRoundValid`（`:247-284`）持 sl.mu 贯穿 fn 至 COMMIT，读锁从最后一次检查覆盖到 COMMIT（`:245-246`）。
- **预期**：旧 attempt 不能提交、不能清掉新任务 inflight；新 attempt 持唯一提交权；迟到结果不得使用新 attempt（A 记录 §4）。
- **当前是否满足**：**部分满足**【代码事实】。原语层正确（coord.go 及 `p0_1_acceptance_test.go:35-59/72-78/127-137`）；但 HostProbe 写路径 `hostprobe.go:511` 未接入这些原语，`HostProbeJob` 无 attempt 字段（`:20-34`），其互斥只有进程内 map（`claim` `:382`/`release` `:394`）。跨进程重启或取消后仍存活的 goroutine 无 attempt 守卫。
- **缺口**：HostProbe 入口须捕获 attempt 并在**同一临界区内**完成校验与写入（避免 A 记录 §3 所述 TOCTOU）；slot 回收前须确认旧任务不会再提交（A 记录 §4）。

### G-T7 进程重启
- **代码时序/事务依据**：重启后 `r.state`/`r.guardTok` 内存态为空；`Once()`（`hostprobe.go:197-203`）先 `MaterializeExpired`，`:205` → `jobs()` → `host.go:608-644` 按持久化 `next_probe_at/gen/policy_gen` 重新入队；Commit/Retry 的守卫全部从 DB 重读（`commit.go:129/141/154/170`、`probe_retry.go:107/136-142`）。`host.go:598-599` 注释明确持久化状态是唯一权威。
- **预期**：重启不使旧任务因内存态丢失而重获提交权；到期任务由持久化状态恢复。
- **当前是否满足**：**部分满足**【代码事实】。持久化状态权威这一点成立；但重启无法区分"旧任务"与"新任务"——`attempt` 未持久化且未绑定 DB 事务身份，关系代次也 absent。一个携带旧 Host gen/policy_gen 的迟到结果，只要 DB 当前 gen/policy 未变，重启后仍可通过。
- **缺口**：跨删除/重建的持久关系代次；attempt 若要跨重启生效，须持久化或与 DB 写事务身份绑定（`【待裁决】`，不预设方案）。

### G-T8 事务失败回滚
- **代码时序/事务依据**：`commit.go:102` → tx 体任一步 err（`:113-115` 或 `:136/143/159/182/185/218/222/237/246/263/281/346`）→ `committed=false` → defer `:106-110` ROLLBACK；COMMIT `:116` 自身失败亦未置 `:119` 标志 → 回滚。Retry `:94` → 任一步 err → defer `:97-103` ROLLBACK（Background 放锁）；COMMIT `:160` 失败同理。Add/Remove 的 `rollbackConn` defer（`hostcaps.go:407-411/499-504`）。
- **预期**：caps/scoped/recovery/health/诊断零部分写入，失败关闭。
- **当前是否满足**：**满足**【代码事实】（事务原子性层面）；`probe_retry.go:129-149` 的字段边界使"本地执行失败"与"探测结论失败"分离（`:71-73` 注释）。
- **缺口**：语义层失败关闭不完整——`commit.go:174-183` 在 `registry_host_gen` 缺行且无凭据 gen=0 时 `INSERT OR IGNORE ... gen=0` 后放行，与 A 记录 §7「记录不存在时旧任务不得自行解释为 gen=0 并创建记录」冲突【代码事实 vs 已批准 A 契约】。该项属 A/B 边界，本审查只登记，不替裁决；另 A 记录 §11(11) 要求"任一守卫失败 Recovery 及关联能力/诊断零部分写入"需专门的负向用例。

### G-T9 HasPolicyGen=false 旁路 / Absent policy
- **代码时序/事务依据**：`commit.go:152` `if p.HasPolicyGen` 才校验；false 时 `:154-165` 整段跳过，旧任务可用 `PolicyGen=0, HasPolicyGen=false` 绕过策略快照；`hostprobe.go:523-524` 从 `j.PolicyGen/j.HasPolicyGen` 直接透传，`host.go:610` 用 `COALESCE(p.policy_gen,0)` 投影（缺策略行得 0）。
- **预期**：废止旁路，以显式 Absent 状态参与比较（A 记录 §7）。
- **当前是否满足**：**不满足**【代码事实】。
- **缺口**：A 已裁决废止，实现未落地；不属 G 新裁决，但 G 的统一守卫设计不得依赖该旁路。

### G-T10 凭据 generation/digest 变化时旧 Commit
- **代码时序/事务依据**：`hostprobe.go:449` 起点 `HostGenState`（`host.go:415-429`，缺行返回 `(0,"")`）；`commit.go:167-190` 三态比较，`:187` `curGen!=p.Gen || curDigest!=p.CredDigest` → Stale；Retry `probe_retry.go:136-137` EXISTS g.gen、`classifyRetryReject:189` 比 rec.gen/hostGen。
- **预期**：旧任务被拒。
- **当前是否满足**：**满足**【代码事实】（就该字段本身）。
- **缺口**：`registry_host_gen` 是 Host 级（`canonical.sql:305-309`，PK 仅 host），Protection 维度是 Host，不是 Endpoint×Host；不能承担关系身份（见 §4 捷径②）。

### G-T11 策略内容变化但 generation 正确/未正确变化
- **代码时序/事务依据**：`commit.go:153-155` 只 SELECT `policy_gen` 数值比较（`:161`）；`HostProbeCommit`（`commit.go:42-64`）无 PolicyDigest 字段；`source_realm_policy` 有 `policy_gen`（`canonical.sql:64-72`）无内容指纹列；变更由 `hostcaps.go:435-441` `policy_gen+1` 推进。
- **预期**：内容变化而 gen 未正确递增时，digest 守卫仍能拒绝（A 记录 §11(7)）。
- **当前是否满足**：**不满足**【代码事实】。只比数值，无内容指纹。
- **缺口**：PolicyDigest 守卫属 A 契约；G 设计时应确保关系代次与策略代次正交，不用其中一个替代另一个。

### G-T12 relation_gen 缺失或不匹配
- **代码时序/事务依据**：全仓冻结代码中 `relation_gen` 零命中——`commit.go:42-64`、`probe_retry.go:16-21`、`hostprobe.go:20-34` 均无该字段；`canonical.sql` 无对应列；`RemoveSourceHost`（`hostcaps.go:522-545`）不递增、`AddSourceHost`（`hostcaps.go:435-441`）从 1 重来。
- **预期**：守卫缺失或不匹配 → 拒绝（A 记录 §11(5)）。
- **当前是否满足**：**不满足**【代码事实】——守卫根本不存在。
- **缺口**：载体/初值/递增/删除重建不得重置为旧值，全部【待裁决 G】；A 记录 §1.2 只冻结为"必需守卫字段"，§9 明确载体归 G。

### G-T13 仅靠 context cancellation / 进程内 map / slot 删除
- **代码时序/事务依据**：`hostprobe.go:487/505` `parent.Err()` 检查，`:504` 自述"不是原子的取消保证"；`claim/release`（`:382-398`）是 `r.mu` 保护的进程内 map；`unblockRoute`（`:601-622`）用内存 `guardTok`；`coord.go:13` 明确 CancelFunc 不作写入准入；`invalidateLocked`（`coord.go:109-118`）只推进进程内 gen 并取消网络阶段。
- **预期**：这些只作调度/取消，不作写入准入。
- **当前是否满足**：**部分满足**【代码事实】。注释承认该边界，但 HostProbe 实际写准入仅靠进程内 claim + DB 的 Host gen/policy 校验，没有 Endpoint/关系/attempt 守卫；取消后仍存活的 goroutine 可提交。
- **缺口**：见 §4 捷径⑤；需 DB 侧持久关系代次作为跨进程线性化锚点。

### G-T14 并发删除重建 + in-flight slot（四方竞争）
- **代码时序/事务依据**：在途任务持 `jobKey=Host|SourceID`（`hostprobe.go:362-364`）的 `claim`（`:382`）；管理侧 `RemoveSourceHost`（`hostcaps.go:494` BEGIN IMMEDIATE）、`AddSourceHost`（`:401`）、`ChangeEndpoint`（`host.go:197+`）各自走独立 DB 事务，**均不经 slot**；`reconcileRepos`（`hostprobe.go:261`）只清 cap，不写 recovery/代次；`invalidateRoutes`（`:624-627`）仅清缓存。两套线性化域（进程内 sl.mu/r.mu 与 DB 写锁）无共同锚点。
- **预期**：管理变更与在途任务有明确线性化顺序；旧任务失效、新任务生效。
- **当前是否满足**：**不满足**【代码事实】。管理侧失效不推进任何 Endpoint/关系代次，只把 policy_gen 重置为 1（`hostcaps.go:437`），反而重现 G-T2 的 ABA。
- **缺口**：DB 侧关系代次须成为唯一跨进程线性化锚点，且删除、重建、Commit、Retry 四入口共用；进程内 slot 不得作为唯一保护。

---

## 4. 禁止捷径逐条核查

| # | 禁止捷径 | 代码事实（独立取证） | 判定 |
|---|---|---|---|
| ① | **endpoint_gen 单独替代关系代次** | `HostProbeCommit`（`commit.go:42-64`）无 endpoint_gen；`HostProbeRetry`（`probe_retry.go:16-21`）无；`jobKey`（`hostprobe.go:362-364`）无 Endpoint 维度；`AddSourceHost/RemoveSourceHost`（`hostcaps.go:395-554`）以 `(source_id,host)` 为键，与 Endpoint 无关。A 记录 §5/§9 明确 relation_gen 与 endpoint_gen 正交、载体归 G；Q2 §5.1 亦注明"endpoint_gen 单独不能覆盖关系生命周期" | **不能替代**。Endpoint 地址代次与 Endpoint×Host 关系生命周期是不同失效维度；即使将来有 endpoint_gen，也需独立的关系代次 |
| ② | **Host `registry_host_gen` 保护 Endpoint×Host Recovery** | `canonical.sql:305-309`：`registry_host_gen(host TEXT PRIMARY KEY, gen, cred_digest)`——Host 级；`commit.go:170-172` 按 host 查；`host.go:415-429` `HostGenState(host)`；`commit.go:302-312` recovery/scoped 的 CurrentGen 全取 `p.Gen`；`hostcaps.go:470-475` 重建时 recovery.gen = 未变的 Host gen | **不能**。它是凭据代次、Host 级；同 Host 下多个 Endpoint×Host 关系共享同一值，重建后不变，正是 ABA 通过的根源。A 记录 §2/§5 已明确"Host 级 generation 不得单独保护 Endpoint×Host Recovery" |
| ③ | **policy_gen 替代关系代次（重建从 1 开始）** | `hostcaps.go:435-441`：`INSERT ... policy_gen=1 ... ON CONFLICT DO UPDATE policy_gen=policy_gen+1`；删除时 `hostcaps.go:537` DELETE policy 行 → 重建必为 1；旧任务快照 P=1 重新匹配（`commit.go:152-165`） | **不能**。policy_gen 是策略内容版本，不是关系实例身份；删除使行消失、重建从 1 开始，恰是 ABA 窗口（G-T2）。且 Retry 根本不校验它（`probe_retry.go:129-149`） |
| ④ | **Recovery 自身 gen 当永久记忆** | `commit.go:344` recovery UPSERT 写 `gen=p.Gen`（Host 凭据代次）；`recovery.go:119-120` 要求 RecoveryGen==CurrentGen==ScopedGen；`RemoveSourceHost:543` 直接 DELETE recovery 行；`AddSourceHost:470-475` 重建时 `gen=COALESCE(host_gen,0)`（未变） | **不能**。recovery.gen 是凭据代次的镜像且随行删除而消失，不跨删除存活；重建后回到旧值，无法区分新旧关系实例 |
| ⑤ | **仅靠 context cancellation / 进程内 map / slot 删除** | `hostprobe.go:487/505` 取消检查，`:504` 自述非原子；`claim/release:382-398` 进程内 map；`coord.go:13/96-118` CancelFunc 不作用入；`hostprobe.go:511` 不经 commitIfValid | **不能**。单进程内有效，跨进程/重启/取消后仍存活的 goroutine 无保护；A 记录 §4 明确 slot 回收前须确认旧任务不会再提交 |
| ⑥ | **只保护 Commit、放过 Retry** | Commit 校验 policy_gen（`commit.go:152-165`）与 gen/digest（`:167-190`）；Retry UPDATE（`probe_retry.go:129-149`）只校验 Host gen + caps/sources 存在性，**无 policy_gen、无关取代次**；`classifyRetryReject:169-196` 亦无 policy 维度 | **不能**。已有实证：Commit 因 policy 不符返回 Stale 时，旧 Retry 仍可能写回退避（`hostprobe.go:545-548` 走 `retryStaleSnapshot`，其 `schedules()=false` 不写；但其他 retry 原因走 `:558-579`，无 policy 守卫）。A 记录 §3 明确禁止"正常提交拒绝但旧 Retry 写回" |

---

## 5. 分层结论与待裁决清单

- **【代码事实】** DB 事务原子性健全：Commit/Retry/Add/Remove 均在 `BEGIN IMMEDIATE` 内读比写并有 defer 回滚；Delete vs Commit 两顺序线性化正确（G-T1/G-T5/G-T8）。
- **【代码事实】** 守卫集合不统一：Commit 有 policy_gen 与 Host gen/digest，Retry 无 policy_gen；二者都无 relation_gen、Endpoint/Node 身份与代次、attempt、BaseURL/Origin 快照、policy digest。
- **【代码事实】** ABA 实证链完整：删除（`hostcaps.go:522-545`）→ 重建 policy_gen=1（`hostcaps.go:437`）→ Host gen/digest 未变（`hostcaps.go:472`）→ 旧 Commit 通过（`commit.go:152-190`）与旧 Retry 写入（`probe_retry.go:129-149`）。
- **【任务书】** L405（attempt）、L438（模型须分析 attempt/双 gen/票据/旧结果拒绝/锁序）、L486（Round 成员始终是 Node，Endpoint 信息入票据）、R2.3-17 `taskbook-frozen.md:1316-1320`（双 gen 不可互替、提交时同时验证、attempt 判提交权）、L1424（`commitIfRoundValid` 线性化点）均为 G1 必答约束。
- **【已批准 DEC】** 裁决 0（Recovery=Endpoint×Host）、裁决 A（完整快照守卫、Commit/Retry 同一套守卫、attempt 与写入线性化、relation_gen 必需但载体归 G）为前提；本审查未增加、未外推、未把 A 的字段契约当作已选物理方案。
- **【技术建议】**（不替裁决）：关系代次的读取/比较/Recovery 写入应置于 `commitHostProbeTx`（`commit.go:123`）与 `ScheduleHostProbeRetryClassified`（`probe_retry.go:82`）各自的事务体开头，与 caps 存在性检查相邻；Commit 与 Retry 共用同一守卫；删除不删除代次、重建不重置为旧值；HostProbe 写路径接入带 attempt 的线性化写准入。具体载体、初值、递增位置、锁序留 G 裁决。
- **【待裁决】** 关系代次载体/初值/递增/跨删除存活；票据是否新增字段及 attempt 是否持久化；Commit/Retry 统一守卫的最终字段集；Endpoint 退役与改址（F6 不重置 recovery，`host.go:198-201`）是否纳入关系失效；`commit.go:174-183` 缺行建 gen=0 与 A §7 冲突的归属。
- **【边界声明】** 本次只读：未改生产代码/测试/Schema/DB/任务书/DEC/状态文件；未提交、未推送；未推进 DEC/G1；未预先选定关系代次载体；未替项目所有者裁决。所有场景为设计级验收要求，未新增生产测试、未实际执行。
