# G-RED-B：删除重建与 Commit/Retry 事务线性化独立反例审查

- 角色：RED-B（独立只读反例审查，挑战点 2）
- 冻结基线：`7a3985cae60f6a3ff9374d0ddcc32224c007e88a`（detached worktree：/opt/data/cache/scratch/3.5.27-review/g-red-b）
- 证据方法：全部代码事实由 `git show <基线SHA>:<path> | nl -ba` 现场取证；裁决设计记录仅作背景，不作为代码事实来源
- 依据类型标注：`【代码事实 file:line】`、`【设计建议】`、`【待裁决】`
- 边界：只读；不改项目文件、不改 DEC 状态、不提交推送；本报告是本 worktree 唯一新增文件

## 0. 结论摘要（先给裁决口径）

1. **冻结代码里不存在裁决 C 的任何载体**：`git grep -in "relation_instance_id|relation_gen"` 在冻结基线全部 .go/.sql 中 0 命中【代码事实：全仓 git grep 无命中】。因此三场景中"关系 ID 守卫拒绝"在本轮**无法做代码级验证，只能做设计契约级推演**【待裁决】。
2. **两个写口都已有 BEGIN IMMEDIATE，且读—比—写在同一写事务内**：Commit 在 `commit.go:102` 开写事务、全部校验与 UPSERT 在 `commitHostProbeTx`（112 调用）、`commit.go:116` 提交；Retry 在 `probe_retry.go:94` 开写事务、SELECT 与带 CAS 的 UPDATE 在同一事务、`probe_retry.go:160` 提交【代码事实 commit.go:102-120, probe_retry.go:94-165】。**在"删除/重建同样使用 BEGIN IMMEDIATE"前提下，不存在事务外读 R1→删建 R2→事务内按 R1 写的窗口**【代码事实 + 设计建议：SQLite 单写锁串行化，前提见 §4 场景三】。
3. **但 Retry 守卫确实弱于 Commit**：Commit 带 policy_gen 快照校验（`commit.go:152-165`）与 cred gen+digest 双匹配（`commit.go:167-190`）；Retry 的 UPDATE 只带 `gen` 单值、无 cred_digest、无 policy_gen、无 BaseURL/Origin【代码事实 commit.go:152-190 vs probe_retry.go:129-149】。裁决 §6 要求"Commit、Retry 同一套完整守卫"，**当前冻结代码不满足**；这是删除重建之外的独立绕过面，但会加重重建后旧票据污染【设计建议】。
4. **"旧 Commit 与旧 Retry 在同一 BEGIN IMMEDIATE 内被关系 ID 守卫拒绝"不能直接判定为是**：前提是票据携带关系 ID 且两个写口在各自事务内读当前活动关系。当前 Commit 票据字段（`commit.go:42-63`）和 Retry 票据字段（`probe_retry.go:16-21`）都没有关系 ID；重建保持相同 host 与相同 policy_gen=1 时冻结代码**会放行**旧票据【代码事实 commit.go:42-63, probe_retry.go:16-21, hostcaps.go:429-441】。裁决 C 实现后，只要两口都在各自写事务内查当前关系并比较，拒绝成立【设计建议/待裁决】。
5. **"事务失败回滚整体回滚关系状态与序列分配"在 SQLite/BEGIN IMMEDIATE 语义下成立，但有前提**：回滚覆盖同一连接同一事务内的 DELETE/INSERT 与 AUTOINCREMENT 序列写入；但 `DELETE FROM sqlite_sequence` 若发生在事务外或迁移工具另起事务则不在此保护范围；且未提交分配 ID 可被 SQLite 复用【代码事实：store.go:198 WAL + BEGIN IMMEDIATE 语义；设计记录 §8 main.go:1496-1508 自述缺陷；待裁决 DEC-008】。

## 1. 完整写入路径取证（步骤 1）

### 1.1 CommitHostProbe → commitHostProbeTx

【代码事实 commit.go:72-121】
- 入口前置校验（事务外，纯参数校验、不读库）：host 规范化/禁用 Hub、ghcr、cap/path_mode 合法性、TTL 默认（73-94）。
- 取连接（96）、`BEGIN IMMEDIATE`（102）、`committed=false` + defer ROLLBACK（105-110）。
- 调 `commitHostProbeTx`（112）；成功 `COMMIT`（116）；任一 err 或任何一步 `return res,err` 都触发 defer ROLLBACK（106-110）。
- 注意：`res` 为 `HostCapsStaleSnapshot/SourceChanged/SourceUnavailable` 这类"拒绝码"时返回 `err=nil`，仍由 defer ROLLBACK；不会留下部分写【代码事实 commit.go:112-120, 167-190, 274-282】。

【代码事实 commit.go:123-349】事务内实际校验的守卫集合：
1. **源存在 + 未归档**：`SELECT status FROM sources WHERE id=?`（129-140）。无行→SourceUnavailable；archived→SourceUnavailable。
2. **关系行存在 + enabled**：`hostCapsConn`（141-147 调；实现 hostcaps.go:139-155）读 `source_host_caps`，无行→SourceChanged；`existing.Enabled==false`→SourceUnavailable（148-151）。这是当前冻结代码里最接近"当前活动关系存在性"的守卫，但粒度是 (source_id,host)，没有独立关系 ID。
3. **Realm policy snapshot（条件性）**：`HasPolicyGen=true` 时读 `source_realm_policy.policy_gen`（154-161），不等→StaleSnapshot；无行折算为 0（156-158）。`HasPolicyGen=false` 时**整项跳过**（152）——runner 生产路径始终为 true（hostprobe.go:334），但测试/历史调用可绕过【代码事实 commit.go:152-165, hostprobe.go:329-337】。
4. **Host 凭据代次 + 摘要**：读 `registry_host_gen(gen,cred_digest)`（170-172）；缺行时：有凭据或 p.Gen≠0→StaleSnapshot（174-178），否则 `INSERT OR IGNORE` 初始行（179-183）；有行时要求 `curGen==p.Gen && curDigest==p.CredDigest`（187-189）。这是**双值匹配**，不是只用 gen。
5. **（入口参数）Cap/PathMode/Host 合法性**：73-89，非票据快照守卫，但影响能否进入事务。

写 Recovery 的字段（`commit.go:334-345` UPSERT，冲突键 `(source_id,family='registry',scope=host)`）：
- `state, gen=p.Gen, last_probe_at=p.At, last_success_at, next_probe_at, rec_failures, retry_failures=0, last_error, updated_at=p.At`。
- **关键缺口：`gen` 写的是凭据代次 p.Gen，没有任何关系代次字段**【代码事实 commit.go:334-345；canonical.sql:289-303 确认表结构无关系列】。
- 同一事务还写 `source_host_caps.last_verdict/effective_status/registry_path_mode/diagnostics`（217-223）和 `source_health_scope`（228-249，键含 gen=p.Gen）；这些与 Recovery 在同一事务内，回滚可一并撤销【代码事实 commit.go:192-249】。

### 1.2 ScheduleHostProbeRetryClassified

【代码事实 probe_retry.go:82-165】
- 入口参数校验（83-85）：SourceID/Host/At 非空；无关系/policy/凭据信息。
- `BEGIN IMMEDIATE`（94）+ defer ROLLBACK（97-103）。
- 事务内 SELECT：`SELECT retry_failures,next_probe_at FROM registry_host_recovery WHERE source_id=? AND family='registry' AND scope=?`（107-110）；行不存在→SourceUnavailable；`next>r.At`→CASLost（117-119）。
- 计算退避 n=min(failures+1,7)、delay（121-127）。
- 带 CAS 的 UPDATE（129-149），实际校验条件逐项列出：
  - `gen = r.Gen`（133）——**仅凭据代次单值，无 cred_digest**
  - `next_probe_at <= r.At`（134）
  - `state <> 'hard-excluded'`（135）
  - `EXISTS registry_host_gen g WHERE g.host=? AND g.gen=?`（136-137）——**再次只比 gen，未比摘要**
  - `EXISTS sources src WHERE src.id=? AND src.enabled=1 AND src.status<>'archived'`（138-140）
  - `EXISTS source_host_caps c WHERE c.source_id=? AND c.host=? AND c.enabled=1`（141-142）
  - **没有 `source_realm_policy.policy_gen` 条件、没有 BaseURL/Origin 快照、没有关系代次条件**。
- 写字段仅 `next_probe_at, retry_failures, updated_at`（131）；不写 state/rec_failures/last_*（注释 71-73 明确）。
- RowsAffected==0 时 `classifyRetryReject`（157-159, 169-196）做只读分类，仍在同一事务；分类比较 `rowGen != r.Gen || hostGen != r.Gen`（189）→GenMismatch；否则查 enabled/status/hasCaps/state（192）。
- COMMIT（160-164）；err/0 行都触发 ROLLBACK，无部分写【代码事实 probe_retry.go:97-103, 150-165】。

### 1.3 删除重建路径

【代码事实 hostcaps.go:394-485】`AddSourceHost`：`BEGIN IMMEDIATE`（401）→ 读 sources.status/base_url（414-423）→ `INSERT source_host_caps ... ON CONFLICT DO UPDATE SET enabled=1`（429-432）→ `INSERT source_realm_policy ... VALUES policy_gen=1 ON CONFLICT DO UPDATE SET policy_gen=policy_gen+1`（435-441）→ 清 effective_status/scope/recovery（444-459）→ 缺行时 `INSERT registry_host_recovery` 初始行 gen=COALESCE(registry_host_gen.gen,0)（469-476）→ COMMIT（480-483）。
- **重建时 policy_gen 不是无条件重置为 1**：同一 (source,host) 行尚在时执行 +1（438-440）；只有行被彻底删除后重建才回到 1。删除口 `RemoveSourceHost` 确实 `DELETE FROM source_realm_policy`（537），所以"删后重建"分支会得到 policy_gen=1【代码事实 hostcaps.go:435-441, 537】。
- 【代码事实 hostcaps.go:487-554】`RemoveSourceHost`：`BEGIN IMMEDIATE`（494）→ 删 `source_host_caps`（522）、`source_realm_policy`（537）、`source_health_scope`（540）、`registry_host_recovery`（543）→ COMMIT（549-553）。全部在同一事务；`registry_host_gen` 未被删除（host 级表，跨关系存在）。
- 【代码事实 canonical.sql:289-303】Recovery FK `source_id REFERENCES sources(id) ON DELETE CASCADE`，PK `(source_id,family,scope)`；无关系列、无 relation_gen 列。source_host_caps PK `(source_id,host)`（canonical.sql:77-88），source_realm_policy PK `(source_id,host)`（64-72）。

### 1.4 任务快照来源（事务外读的实际位置）

【代码事实 hostprobe.go:188-225, 298-344, 440-483, 511-526】
- `Once()` 先 `MaterializeExpired(now)` → `ListDueHostProbes(now)`（190-205）。`ListDueHostProbes` 是事务外的一条 SELECT（host.go:608-644），快照字段：`Gen=COALESCE(g.gen,0)`、`PolicyGen=COALESCE(p.policy_gen,0)`、`BaseURL`（host.go:610, 629, 638）。
- `runOne` 再事务外读 `HostGenState(j.Host)` 取 (gen,digest)（449-460），与 j.PolicyGen 一起构成票据快照，执行网络探测（462-483），最后才进入 Commit 事务（511-526）。
- **因此"读快照"确实在事务外；但裁决要防的是"事务外读 R1 → 删建 R2 → 事务内按 R1 写"。冻结代码用事务内二次校验把旧快照挡在 COMMIT 之前（policy_gen/gen/digest 不匹配即 Rollback），但因为没有关系 ID 字段，删建后若 host、gen、policy_gen 恰好相同则挡不住**（见 §2.1）【代码事实 + 设计建议】。

## 2. 三线性化场景逐个推演（步骤 2）

记号：R1 = 删除前活动关系（裁决 C 下携带 relation_instance_id=1）；R2 = 同 (endpoint,host) 删后重建（新 ID=2）。票据 T 携带 R1 的快照。

### 场景一：Commit 先取写事务 → 删除随后

- 时序：Commit 的 `BEGIN IMMEDIATE` 先拿到 SQLite 写锁；`commitHostProbeTx` 在事务内读 (sources, source_host_caps, source_realm_policy, registry_host_gen)，校验通过 → UPSERT Recovery → COMMIT；删除事务随后拿锁执行 RemoveSourceHost【代码事实 commit.go:102-120, hostcaps.go:494-553，基于 SQLite BEGIN IMMEDIATE 单写锁语义】。
- 结论：**允许成功，线性顺序 Commit < Delete，符合裁决场景一**【设计建议/待裁决：冻结代码无关系 ID，但等价的 caps/policy/gen 守卫足以在"未被删建"时放行】。
- 残留点：Commit 成功后 runner 的 `unblockRoute` 等副作用在事务外（hostprobe.go:540-541），不属于 DB 线性化边界【代码事实 hostprobe.go:536-553】。

### 场景二：删除+重建先完成 → 旧 Commit / 旧 Retry 到达

**旧 Commit**：
- 冻结代码：重建后 `source_host_caps` 重新存在且 enabled=1（hostcaps.go:429-432），`registry_host_gen` 未删除且 gen/digest 未变（RemoveSourceHost 未触及该表），`policy_gen` 在删后重建分支回到 1（hostcaps.go:435-441, 537）。若 T 的 Gen/digest/policy_gen 都来自该关系起点（也是 1/相同 digest），**三项守卫全部通过，旧 Commit 会 UPSERT 覆盖新关系的 Recovery 行**【代码事实 commit.go:129-190, 334-345 + hostcaps.go:429-476, 537】。这是裁决 C 要关闭的 ABA 窗口；冻结代码**关不住**【设计建议】。
- 裁决 C 实现后：若票据带 `relation_gen=1`，Commit 事务内读当前活动关系得到 2，`1≠2` → 拒绝并 ROLLBACK【设计建议，非代码事实：当前代码无该字段】。

**旧 Retry**：
- 冻结代码：重建后 `registry_host_recovery` 被 RemoveSourceHost 删除（543），AddSourceHost 重新 INSERT 初始行（gen=当前 registry_host_gen.gen, retry_failures=0, next_probe_at=now）（469-476）。旧 Retry 的 UPDATE 条件：gen 匹配（同 gen）、`next_probe_at<=r.At`（若 At 晚于重建 now 则成立）、state<>'hard-excluded'（初始行 state='initial'）、gen 表 EXISTS、sources enabled、caps enabled——**全部可通过**。于是旧 Retry 会把**新关系**的 `retry_failures` 从 0 改成 n、把 `next_probe_at` 推后【代码事实 probe_retry.go:129-149 + hostcaps.go:469-476, 537, 543】。这就是"Retry 守卫弱于 Commit 导致绕过"的实证：Commit 至少有 policy_gen 和摘要，Retry 两者都没有；删建恰好把 policy_gen 复位到 1 后，Commit 会被 policy_gen 挡住的情形（若策略曾改变）在 Retry 侧完全不存在【代码事实】。
- 裁决 C 实现后：必须在同一 UPDATE（或同事务的前置 SELECT）加"当前活动关系 relation_instance_id = 票据 relation_gen"，否则旧 Retry 仍是后门【设计建议】。

### 场景三：删除与 Commit/Retry 竞争

- `AddSourceHost`、`RemoveSourceHost`、`CommitHostProbe`、`ScheduleHostProbeRetryClassified` 全都使用 `BEGIN IMMEDIATE`（hostcaps.go:401,494；commit.go:102；probe_retry.go:94），且 store 用 WAL/foreign_keys=1/busy_timeout=5000（store.go:198）【代码事实】。SQLite 同一时刻只有一个写者：先拿到写锁的事务完整线性化，后者只能等到前者 COMMIT/ROLLBACK 后再读**最新已提交状态**【代码事实/SQLite 语义】。
- 结论：**在"所有删建路径也走 BEGIN IMMEDIATE 且在事务内读当前关系"的前提下，不存在"事务外读 R1 → 删建 R2 → 事务内按 R1 写"的窗口**【设计建议；前提当前对 Add/Remove/Commit/Retry 四个入口成立，但对其他可能改关系状态的路径未穷尽——见 §5 待裁决】。
- 但必须注意两类非本入口的写者：
  1. `ResetSourceRealmPolicy` / `SetSourceHostEnabled` / `SetSourceRealmPolicy` 也各自 BEGIN IMMEDIATE 并 `policy_gen=policy_gen+1`（hostcaps.go:355,597；host.go:140-142），它们会令在途 Commit/Retry 的快照失效——这是**保护性**副作用，不是绕过【代码事实】。
  2. 进程重启/attempt 所有权不在本审查范围；裁决 §2.11 明确依赖 DEC-005，不能声称由 relation_gen 单独解决【代码事实：基线无 attempt 持久化字段；待裁决 DEC-005】。

## 3. 重点问题直接回答（步骤 3）

### Q1：删除重建后旧 Commit 与旧 Retry 是否都能在同一 BEGIN IMMEDIATE 内被关系 ID 守卫拒绝？

- **冻结代码答案：不能——因为关系 ID 守卫不存在**。Commit 票据字段只有 SourceID/Host/Cap/.../Gen/CredDigest/PolicyGen（commit.go:42-63）；Retry 票据只有 SourceID/Host/Gen/At（probe_retry.go:16-21）。Recovery UPSERT 与 Retry UPDATE 都不携带任何关系身份【代码事实】。
- **裁决 C 条件答案：能，当且仅当** (a) 票据携带 relation_gen=当前活动关系的 relation_instance_id；(b) Commit 在其 BEGIN IMMEDIATE 内、写 Recovery 前读当前活动关系并要求 ID 相等；(c) Retry 在其 BEGIN IMMEDIATE 内、UPDATE 的 CAS 条件（或同事务前置 SELECT）包含同一 ID 相等检查；(d) 重建在同一写事务内分配**新** ID 且不复用旧 ID；(e) 活动关系记录被删除后，旧票据读不到 R1【设计建议 + 待裁决：载体/字段/DDL 归下层，本审查不预设实现】。
- 若只给 Commit 加关系守卫而 Retry 不加，场景二的旧 Retry 仍可改新行——"同一守卫集合"必须在两个写口逐项落实【设计建议，依据 probe_retry.go:129-149 缺项】。

### Q2：事务失败回滚是否真能整体回滚关系状态与序列分配？

- 对现有四个写口：每个都用 `committed=false` + defer ROLLBACK（commit.go:105-110；probe_retry.go:97-103；hostcaps.go:406-411, 499-504）。任一步 err/拒绝码都回滚该连接上本次事务的所有 SQL，包括 DELETE/INSERT source_host_caps、source_realm_policy、source_health_scope、registry_host_recovery 与 UPSERT 的 Recovery 字段【代码事实】。
- 序列分配：若关系实例表的 INSERT（分配 AUTOINCREMENT ID）与关系 DELETE/重建在同一事务，ROLLBACK 会撤销该事务内的行写入，SQLite 会回收**未提交**序列值；已 COMMIT 的 ID 不回收（裁决 §8 语义）【设计建议，基于 SQLite 事务语义；待裁决 DEC-008 前置】。
- **不成立的情形/前提**：
  - 若迁移/重建逻辑在事务外执行 `DELETE FROM sqlite_sequence`（裁决记录自述 main.go:1496 存在此行为），它不在上述回滚保护内；必须改为同事务内 `seq_new = max(seq_old, max(id)_new)` 并逐表读回验证【设计建议；代码事实需回基线 main.go 核验，本审查只按记录背景登记为待裁决】。
  - ROLLBACK 只保护数据库，不保护事务外副作用：runner 的 `blockRoute/unblockRoute/invalidateRoutes`（hostprobe.go:531-533, 540-541）在 Commit 返回后执行，若 COMMIT 成功但后续副作用失败，不会回滚 DB；反之外层看到 err 会 block，但 DB 已回滚【代码事实 hostprobe.go:527-553】。裁决 §2.10"不得提前派发新任务"要靠"新任务只在 COMMIT 成功后按最新状态派发"保证，不能靠 DB 回滚【设计建议】。

## 4. 失败条件清单（步骤 4，逐条标依据类型）

按"若不补则裁决 C 在该点失败"组织：

| 编号 | 失败条件 | 依据类型 |
|---|---|---|
| F1 | 票据不带关系 ID；Commit/Retry 无法比较当前活动关系 | 【代码事实 commit.go:42-63；probe_retry.go:16-21】 |
| F2 | Recovery 表/UPSERT 冲突键不含关系身份，重建后旧票据仍按 (source,registry,host) 覆盖新行 | 【代码事实 canonical.sql:289-303；commit.go:334-345】 |
| F3 | 删后重建把 policy_gen 复位为 1（Remove 删策略行、Add 插 1），旧 Commit 的 policy snapshot 守卫可重新匹配 | 【代码事实 hostcaps.go:435-441, 537】 |
| F4 | Retry 无 policy_gen、无 cred_digest、无 BaseURL/Origin 快照；`gen` 单值在删建后不变即可通过 | 【代码事实 probe_retry.go:129-149 vs commit.go:152-190】 |
| F5 | Retry 的 `next_probe_at<=r.At` 与 state<>'hard-excluded' 条件在重建后的初始行上自然成立，旧 Retry 可改新行 retry_failures/next_probe_at | 【代码事实 probe_retry.go:134-135 + hostcaps.go:469-476】 |
| F6 | `HasPolicyGen=false` 时 Commit 完全跳过策略快照校验（生产路径为 true，但票据契约留有跳过口） | 【代码事实 commit.go:152-165；hostprobe.go:334】 |
| F7 | 任务快照在事务外生成（ListDueHostProbes/HostGenState），若删建后没有事务内关系 ID 复核，旧快照可直达写口 | 【代码事实 host.go:608-644；hostprobe.go:449-460, 511-526】 |
| F8 | 活动关系不存在时行为不一致：Commit 把"caps 无行"映射为 SourceChanged（可能触发重排），裁决要求"关系不存在必须拒绝" | 【代码事实 commit.go:141-147；hostprobe.go:549-551】 |
| F9 | 若删建、序列重建或关系写入不都在同一 BEGIN IMMEDIATE 事务内，则回滚不能整体撤销关系状态+序列 | 【代码事实 hostcaps.go:401,494；commit.go:102；probe_retry.go:94；待裁决 DEC-008】 |
| F10 | 进程重启后旧 attempt 复活不是 relation_gen 能单独解决的；缺 DEC-005 时裁决 §2.11 无法验收 | 【待裁决：基线无 attempt 持久化守卫；设计记录 §2.11】 |
| F11 | Recovery 旧状态在重建时被显式清空，但若历史行物理保留（DEC-003 选项）则需按 relation_gen 过滤调度/到期/重试统计，否则新关系读旧状态 | 【代码事实 hostcaps.go:455-459,543；待裁决 DEC-003】 |
| F12 | 多 family 共用关系 ID：本审查只覆盖 family='registry'；其他 family 的 Commit/Retry 入口若存在需逐口补齐 | 【代码事实 commit.go:273-345 / probe_retry.go:107-149 均硬编码 family='registry'；待裁决】 |

## 5. 必须补的守卫与事务边界（设计建议，非已批准实现）

1. **票据字段**：Commit 与 Retry 都新增 `RelationGen`（取当前活动关系 relation_instance_id），以及裁决 §6 列出的 Node 身份+node_gen、Endpoint 身份/状态+endpoint_gen、BaseURL 快照、规范化 Origin、policy snapshot、cred gen+digest、当前有效 attempt【设计建议；字段载体/初值/递增规则归 DEC-004/G 下层，待裁决】。
2. **Commit 事务内**（`begin immediate` 之后、任何写之前）：查当前活动关系 → 不存在则拒绝 → `ID != p.RelationGen` 则拒绝；保留现有 sources/status、caps.enabled、policy_gen、gen+digest 校验（顺序上关系守卫先于或并列于其他守卫，反正都在同一事务内）【设计建议，依据 commit.go:129-190】。
3. **Retry 事务内**：把关系 ID 相等检查加入**同一 UPDATE 的 WHERE CAS 链**（或同事务内前置 SELECT 后再 UPDATE，但必须在同一写锁下），并补齐 policy_gen 与 cred_digest 条件，使守卫集合与 Commit 对齐；不能只改 `classifyRetryReject` 的只读分类【设计建议，依据 probe_retry.go:129-149, 169-196】。
4. **删除/重建事务**：AddSourceHost / RemoveSourceHost 的 INSERT/DELETE 活动关系、序列分配/保留、Recovery 状态清理都在同一 BEGIN IMMEDIATE；重建必须取得新 ID，重复添加保留原 ID（幂等）【设计建议，依据 hostcaps.go:394-554；裁决 §4】。
5. **序列前置**：修 `rebuildSequences` 的 `seq_new = max(seq_old, max(id)_new)` 与空表/无旧序列/NULL/整数上限边界，逐表读回验证；未完成前不得实施依赖 AUTOINCREMENT 的迁移【待裁决 DEC-008；依据设计记录 §8（背景），本审查未把记录当代码事实】。
6. **回滚边界**：任何守卫失败/语句失败都必须走现有 defer ROLLBACK；不允许在 COMMIT 前派发新任务，也不允许事务外缓存把旧状态当成新关系当前状态【设计建议，依据 commit.go:106-110；probe_retry.go:98-103；hostprobe.go:212-225】。
7. **验收**：删除未重建 / 删后重建 / 迟到 Commit / 迟到 Retry 四类独立测试；两写口各自断言"拒绝且 Recovery 六字段不变"；同事务删建断言等价串行；重启 attempt fencing 单列（DEC-005）【设计建议；依据设计记录 §9（背景）与 probe_retry.go:131 实际写字段集合】。

## 6. 反例审查裁决意见（RED-B）

- ** verdict: FAIL（以"冻结代码已具备挑战点 2 的防护"为标准）/ CONDITIONAL PASS（以"裁决 C 作为待实现设计契约"为标准）**。
- 理由：事务边界这一半成立（四个写口都 BEGIN IMMEDIATE，读写同事务，回滚完整）；关系身份这一半完全缺失，且 Retry 守卫显著弱于 Commit，删后重建的 policy_gen 复位与 gen 不变恰好构成可复现的 ABA 绕过路径【代码事实 + 设计建议】。
- 因此**不能用"已有 BEGIN IMMEDIATE"论证裁决 C 已自动满足**：必须把关系 ID 守卫补进两个写口并置于同一写锁事务内，同时修 Retry 的守卫集合与 DEC-008 序列前置，才能把三场景从设计契约变成可验证事实【待裁决】。
- 本审查不修改任何项目文件、不推进任何 DEC 状态、不提交推送；以上守卫均标为设计建议，需用户逐项裁决后才可进入实现层。
