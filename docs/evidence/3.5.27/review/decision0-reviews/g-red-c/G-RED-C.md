# RED-C 独立只读反例审查（挑战 3 + 4 + 5）

- 角色：RED-C（独立反例，不读其他 Agent 中间报告，不复制其结论）
- 冻结基线：`7a3985cae60f6a3ff9374d0ddcc32224c007e88a`（worktree `/opt/data/cache/scratch/3.5.27-review/g-red-c`，detached，只读）
- 背景材料：`decision0-reviews/G-DESIGN-RECORD.md` 仅作裁决语义背景；下列结论全部回冻结代码自行核验。
- 依据类型标注：【代码事实 file:line】/【设计建议】/【待裁决】

---

## 0. 结论摘要

| 挑战 | 结论 | 是否构成对裁决 C 的反例 |
|---|---|---|
| 3 G-T7 进程重启 attempt fencing | **失败**。attempt 是纯进程内 uint64，重启归零重放；relation ID 在"关系未删建"的重启场景保持不变，不能拒旧票据。必须 DEC-005 提供持久化、启动时推进、与写入同事务校验的执行 epoch。 | 是（阻断 G-T7，归属 DEC-005） |
| 4 一个关系 ID 是否被所有 family 统一使用 | 冻结代码里 `registry_host_recovery` 只有 `family='registry'` 落地，无多 Recovery family 实例，故**无反例可证伪**；但 Recovery 主键含 family、且无独立关系实体载体，存在"按 family 分裂关系 ID"和"无法承载关系 ID"的实现余地，必须显式禁止。 | 条件性（无现行反例，载体设计有风险，归属 DEC-003/关系载体） |
| 5 Recovery 旧数据被新关系错误读取 | **成立反例**。Recovery 唯一键 `(source_id, family, scope)` 不含关系身份；`AddSourceHost` 的 `ON CONFLICT DO NOTHING` 会原样保留残留旧行的退避/失败次数/状态；所有活动读路径只按该三元组读取。`DeriveState`/Retry CAS 的 `gen` 是凭据代次，不是关系身份。 | 是（归属 DEC-003，连带 DEC-005） |

---

## 1. 挑战点 3：G-T7 进程重启 attempt fencing

### 1.1 attempt 与槽位的全部状态源都在进程内存

- `sourceSlot.attempt uint64` 与 `gen/inflight/rerun/cancel` 同为内存字段；注释明确"单实例部署假设：内存代次只保证单进程内顺序"。【代码事实 `internal/runner/coord.go:16-27`】
- `sourceSlots.byID` 是进程内 map，按 ID 懒创建，`sl = &sourceSlot{}` 零值起步（gen=0, attempt=0, inflight=false）。【代码事实 `coord.go:30-48`】
- `Engine.New` 每次调用 `newSourceSlots()` 新建空注册表；进程重启后所有 Source 槽位从零重建。【代码事实 `internal/runner/runner.go:132-144`、`coord.go:35-37`】
- 票据本体 `probeRunToken` 注释写明"进程内，不落 Schema"，`attempt` 只是其中字段。【代码事实 `internal/runner/p0_1_engine.go:62-72`】
- `tryStartTicket` 仅在成功启动时 `sl.attempt++`，返回 `(sl.gen, sl.attempt, true)`。【代码事实 `coord.go:67-82`】
- `setCancelWithTicket` / `finishWithTicket` / `commitIfRoundValid` 均以 `(sl.gen, sl.attempt)` 双等匹配为唯一准入；不匹配即取消登记/整笔 no-op/拒绝执行 fn。【代码事实 `coord.go:194-203`、`209-220`、`247-284`】

### 1.2 反例：重启后 attempt 序列重放，旧票据与新票据不可区分

设旧进程 P1 对关系 R 启动任务，票据 `T_old=(gen=g, attempt=a)`。典型情形 P1 从未 invalidate，则 `g=0`、`a=1`。P1 终止后新进程 P2 接管同一 DB，关系 R 未被删建（重启本身不改变关系），P2 首次对 R 启动任务得到 `T_new=(gen=0, attempt=1)`：**与 T_old 数值完全相同**。

- 因为 gen 和 attempt 都是进程内从零计数，重启后二者同时归零重放；P0-1 用 attempt 在同 gen 下防 finish ABA 的前提（同进程内 attempt 单调）在跨进程边界上不成立。【代码事实 `coord.go:22,80` + `coord.go:35-48`】
- `invalidateLocked()` 只递增 `gen`、清 cancel、清 inflight/rerun，**不递增 attempt**；进程内 ABA 防护实质依赖 gen 变化。重启把 gen 也归零后，这层兜底一并消失。【代码事实 `coord.go:109-118`】
- 严格边界：冻结代码不持久化票据本身（`p0_1_engine.go:62`），所以"旧 goroutine 跨进程存活"在当前实现下不会发生；但 G-T7 的威胁模型是"重启后旧票据必须拒绝"这一**语义要求**。当前 fencing 的状态源是进程内存，重启即丢失/归零，机制本身**不具备**跨进程拒绝能力，不能声称满足 G-T7；一旦裁决要求任何票据（提交/重试/请求级令牌）可跨重启重放，attempt 立即失效。【设计建议，基于上述代码事实】

### 1.3 为什么 relation ID 不变不足以拒绝旧票据

- 裁决 C 的关系实例 ID 标识"当前活动关系"（Endpoint×Host），跨进程持久化、跨重启稳定；进程重启不是关系删建事件，故关系 ID 守卫天然放行旧票据。【待裁决：语义来自 G-DESIGN-RECORD §1/§4，冻结代码无此载体，见 §2.3】
- 现有提交路径的守卫是"关系未变则有效"的代次模型：`CommitHostProbe` 用 `registry_host_gen` 的 `(gen, cred_digest)` 与 `source_realm_policy.policy_gen` 快照做 CAS（`commit.go:152-190`、`152-165`），宿主关系只校验 `source_host_caps` 行存在且 enabled（`commit.go:141-151`）；这些在纯重启后都不变。
- 因此旧票据携带的 relation ID（若相同）+ 相同凭据 gen + 相同 policy gen 全部通过；唯一能区分新旧执行生命周期的 attempt 又归零重放 → 旧票据被接受。relation ID 只能证明"还是这段关系"，**不能证明"还是这次执行"**。【代码事实 + 设计建议】

### 1.4 Host Recovery 路径更弱：完全没有 attempt fencing

- `jobKey(j)` 只有 `host + "|" + sourceID`，不含 attempt/epoch/关系 ID。【代码事实 `internal/runner/hostprobe.go:362-364`】
- `claim`/`release` 是进程内 `r.state[key].running` 互斥标记，重启即清空；`Once` 每轮重新入队。【代码事实 `hostprobe.go:97-112`、`382-398`、`185-225`】
- 入队来自 `ListDueHostProbes`，持久化的是调度时间 `next_probe_at`，不是执行身份。【代码事实 `internal/store/host.go:598-644`】
- `runOne` 派发时不携带任何票据；提交直接 `CommitHostProbe(...)`，只凭快照 gen/digest/policy_gen。【代码事实 `hostprobe.go:440-554`、特别 `:511-526`】
- `Retry` 通过 `ScheduleHostProbeRetryClassified` 的 CAS 用 `gen=?` 与 `next_probe_at<=?`（`probe_retry.go:129-149`），无 attempt/epoch 参与。
- 结论：P0-1 的 attempt 机制只覆盖 Engine 探测管线（`p0_1_pipeline.go:92,127,163-166`），未覆盖 Host Recovery 管线。G-T7 若包含 Recovery 票据，现行代码 0 覆盖。【代码事实】

### 1.5 DEC-005 必须提供的 fencing 语义（缺一即 G-T7 失败）

1. **持久化执行 epoch / attempt**：值存库（如 meta 或关系行的 execution_epoch），跨进程重启单调递增、不复用、不回绕；不得是进程内 uint64。【设计建议；归属 DEC-005】
2. **启动即推进且先于服务**：进程启动/接管关系时在 `BEGIN IMMEDIATE` 事务内 bump 并持久化，完成旧 attempt 所有权撤销后才开放提交/派发；否则存在"新进程已受理旧票据"的窗口。【设计建议；归属 DEC-005】
3. **票据携带 epoch，准入同事务校验**：`Commit`、`Retry`、Guard 解除等所有写点必须在**实际写入所在的同一 BEGIN IMMEDIATE 事务内**比对当前持久化 epoch 与票据 epoch；不等即整笔拒绝，不改 `state/gen/next_probe_at/rec_failures/retry_failures/last_error`。现有 `commitIfRoundValid` 只在内存槽位校验 attempt（`coord.go:247-284`），`CommitHostProbe` 事务（`commit.go:102-120`）不带 attempt —— 必须补齐。【代码事实 + 设计建议；归属 DEC-005】
4. **双守卫缺一不可**：`relation_instance_id`（关系身份）+ 持久化 epoch（执行身份）必须同时校验。关系未变时只有 epoch 能区分重启前后；关系删建时只有 relation ID 能区分新旧关系。【设计建议；归属 DEC-005 + 关系身份裁决】
5. **覆盖两条管线**：Engine 探测票据与 Host Recovery 任务/Retry/Guard token 都必须绑定 epoch；`jobKey` 需纳入 epoch 或等价关系身份，不能只用 `host|sourceID`。【设计建议；归属 DEC-005】
6. **多实例/滚动升级的 epoch 作用域**：单实例假设下进程内 bump 可满足 G-T7；若允许双实例并存，epoch 必须是全局持久化计数器而非每实例本地值，否则旧实例仍可用旧 epoch 提交。此项冻结代码不支持，需明确纳入或排除。【待裁决；归属 DEC-005】

---

## 2. 挑战点 4：一个关系 ID 是否被所有 family 统一使用

### 2.1 冻结代码事实

- `registry_host_recovery` 主键 `(source_id, family, scope)`，`family TEXT NOT NULL DEFAULT 'registry'`。【代码事实 `internal/store/schema/canonical.sql:289-303`】
- `source_health_scope` 主键 `(source_id, family, scope, gen)`；`source_host_caps` 主键 `(source_id, host)`，**不含 family**。【代码事实 `canonical.sql:77-88`、`278-287`】
- `Family(kind)` 把 `registry:*` 与 `registry` 都归为 `"registry"`；docker/ghcr/github/git 各自独立。【代码事实 `internal/store/sources.go:84-101`】
- 所有 Recovery 写入路径硬编码 `family='registry'`：`AddSource`（`store.go:544-550`）、`SetRepoHost`（`host.go:176-184`）、`AddSourceHost`（`hostcaps.go:470-473`）、`CommitHostProbe`（`commit.go:334-345`）、凭据轮换（`credwrite.go:147-157`）；Retry/物化/读取同理（`probe_retry.go`、`recovery_expire.go`、`recovery.go:44-73`）。
- Docker/GHCR 的能力与失败计数走 `source_health`（family 级、无 scope）：`sources.go:117-133`、`hostcaps.go:375/465/528/533`；`CommitHostProbe` 明确拒绝 docker.io/ghcr.io（`commit.go:77-79`）。
- `GuardKey` 有 family 字段，但生产 `routeKey` 固定 `Family:"registry"`。【代码事实 `internal/store/guard.go:10-16`、`hostprobe.go:582-585`】

### 2.2 判断

- **现行无反例**：冻结代码里 `registry_host_recovery` 实际只有 `family='registry'` 一种 Recovery family 落地，同一关系不存在多行不同 family 的 Recovery 数据，因此"一个关系 ID 被所有 family 统一使用"没有可证伪的现行实例。【代码事实】
- **无按 family 分配关系 ID 的现行余地**：关系级实体 `source_host_caps` 不含 family，也没有任何关系 ID 列；按 family 分配关系 ID 在冻结代码里没有落点。【代码事实】
- **但载体设计存在分裂风险**：裁决 C 的关系实例 ID 必须落在"活动关系"上，而冻结代码**没有独立关系实体表**可承载它（`source_host_caps` 只有复合主键、无 AUTOINCREMENT 列）。若实现时把 relation ID 塞进 Recovery 行，由于 Recovery 主键含 family，同一关系会出现多行、各自可能持不同 ID，直接违反裁决语义 7。【代码事实 + 设计建议】
- **docker/ghcr 的未来 family 语义未定**：若将来引入 docker/ghcr 的 Recovery family，当前 `source_health` 是 `(source_id, family)` 无 scope，无法直接套用 `(endpoint_id, family, scope)` 唯一键；必须明确其 scope 与关系 ID 归属，否则"所有 family 共用同一关系 ID"不可证。【待裁决；归属 DEC-003】

### 2.3 必须满足的约束（设计建议）

1. 关系实例 ID 存储在关系实体（Endpoint×Host 活动记录）上，**不得**作为 Recovery 行的键或按 family 派生；同一关系的所有 Recovery family 行共享同一个值。【设计建议，归属关系载体 + DEC-003】
2. 重复添加已有关系必须幂等保留原 ID（裁决语义 3）；但幂等**仅限关系 ID**，不得顺带继承旧 Recovery 状态（见 §3.2）。【设计建议/待裁决】
3. 关系实例 ID 的单调不复用依赖 AUTOINCREMENT 高水位；`rebuildSequences` 现为 `DELETE FROM sqlite_sequence` 后仅按 `max(id)` 重建，**丢弃 seq_old**（`cmd/db-migrate/main.go:1470-1512`），是裁决 C 的强制前置阻断。此项不属于本挑战的证伪点，但若迁移后 ID 回退，多 family 共享的 ID 也会回退，间接破坏本约束。【代码事实；归属 DEC-008】

---

## 3. 挑战点 5：Recovery 旧数据能否被新关系错误读取

### 3.1 FK CASCADE 与显式清理的实际覆盖

- `registry_host_recovery.source_id REFERENCES sources(id) ON DELETE CASCADE`，且 SQLite `foreign_keys(1)` 显式打开。【代码事实 `canonical.sql:290`、`internal/store/store.go:196-198`】
- `DeleteSource` 的显式删除列表**不含** `registry_host_recovery`，Source 级删除靠 CASCADE 清 Recovery。【代码事实 `store.go:1227-1254`】
- **删除"关系"不是删除 Source**：`RemoveSourceHost` 显式 `DELETE FROM registry_host_recovery ... family='registry' AND scope=?`（还删 `source_health_scope`、`source_host_caps`、`source_realm_policy`）。【代码事实 `internal/store/hostcaps.go:487-554`、特别 `:522/:540/:543`】
- `SetRepoHost` 切换归属时显式删旧 Host 的 Recovery（`host.go:95-100`、`111-115`）。【代码事实】
- `ChangeEndpoint` 按 F6 **不重置** `registry_host_recovery`（`host.go:196-200`、`234-240` 注释与实现）。【代码事实】
- 结论：关系级清理当前靠**显式 DELETE**（RemoveSourceHost/SetRepoHost），不是 CASCADE；Source 级 CASCADE 不覆盖"只删关系不删 Source"的场景。【代码事实】

### 3.2 反例：残留旧行被新关系原样继承

`AddSourceHost` 在建立关系时先 UPDATE 重置 state/next/rec_failures/retry_failures/last_error（`hostcaps.go:455-457`），随后插入 Recovery 用【代码事实 `hostcaps.go:470-473`】：

```
INSERT INTO registry_host_recovery (...)
VALUES(?, 'registry', ?, 'initial', COALESCE(...), 0, 0, ?, 0, 0, '', ?)
ON CONFLICT(source_id, family, scope) DO NOTHING
```

- `DO NOTHING` 意味着：只要旧行因任何原因残留（显式清理失败/绕过 RemoveSourceHost、事务补偿、迁移/离线升级、ChangeEndpoint 路径不重置），新关系**直接复用旧行**，`rec_failures`、`retry_failures`、`next_probe_at`、`last_error`、`last_success_at`、`gen` 全部保留 → 新关系继承旧退避、失败次数与恢复状态。【代码事实 + 设计建议】
- 关键根因：Recovery 唯一键 `(source_id, family, scope)` **不含关系身份**；新关系 ID 不参与冲突判定，旧行键与新行键完全相等。裁决 C 明确 Recovery 唯一键仍为 `(endpoint_id, family, scope)`、ID 不进 UPSERT 键——因此**身份隔离不能靠键，必须靠显式清理或非键列的过滤**。【代码事实 + 待裁决：归属 DEC-003】

### 3.3 活动读路径全部只看三元组，会把旧行当当前状态

- 入队：`ListDueHostProbes` 按 `(source_id, family='registry', scope=host)` 的 `next_probe_at` 判定到期。【代码事实 `host.go:621-628`】
- 派生：`DeriveState` 用 `RecoveryGen == CurrentGen`、`rec_failures`、`last_error`、`last_success_at` 判定 failed/ok/expired（这里的 `gen` 是 `registry_host_gen` 的**凭据代次**，不是关系 ID）。【代码事实 `recovery.go:104-141`、特别 `:119-123`】
- 重试：`ScheduleHostProbeRetryClassified` 读 `retry_failures/next_probe_at`，CAS 条件 `gen=?` 同样是凭据代次。【代码事实 `probe_retry.go:107-149`】
- 物化：`MaterializeExpired` 按 `r.family='registry' AND r.state='ok'` 扫描，`gen` 条件同样是凭据代次。【代码事实 `recovery_expire.go:85-93`、`113-126`】
- 诊断/指标：`RecoveryState`、`CountRetryPending` 只按 family/scope 读。【代码事实 `recovery.go:44-73`、`probe_retry.go:198-207`】
- 反例闭环：关系 R1 删建为 R2，凭据未轮换 → `gen` 不变；残留旧行的 `rec_failures=5/last_error!=""/state='failed'/next_probe_at` 未来到期时间仍在 → `DeriveState` 判 `Failed`，`ListDueHostProbes` 按旧退避延迟放行，旧 attempt 的 Retry 因 `gen` 匹配而写入 R2 的行。所有活动路径均无可识别关系身份的过滤条件。【代码事实 + 设计建议】

### 3.4 必须的不变量（设计建议 / 待裁决）

1. 关系删除时，其活动 Recovery 行必须在**同一事务**中删除或转为不可参与活动读取的历史状态；不得依赖 Source 级 CASCADE（删关系不删 Source）。【归属 DEC-003】
2. 重建后新关系**不得继承**旧行的 `rec_failures`、`retry_failures`、`next_probe_at`、`state`、`last_error`、`gen`、`last_success_at`；`ON CONFLICT DO NOTHING` 不能满足，必须按关系身份过滤或显式重置。【归属 DEC-003】
3. 若选择物理保留历史行，Recovery 行必须带非键 `relation_instance_id`（或等价关系身份），并在**所有**活动读路径加上 `relation_id = 当前活动关系 ID` 过滤：`ListDueHostProbes`、`RecoveryState`/`DeriveState`、`ScheduleHostProbeRetryClassified`、`MaterializeExpired`、`CountRetryPending`。载体字段与 FK 由 DEC-003 决定，G 不越权。【待裁决；归属 DEC-003】
4. 去重/幂等键 `(endpoint_id, family, scope)` 与身份隔离必须解耦：同一 family 的重试 CAS 不得因为键相同而作用于新关系的行。【设计建议；归属 DEC-003 + DEC-005】
5. `gen`（凭据代次）不得被当作关系身份：凭据未变的关系删建中 `gen` 恒定，单靠它无法隔离旧证据。【代码事实 + 设计建议；归属 DEC-003/DEC-005】

---

## 4. 失败条件逐条清单与 DEC 归属

| # | 失败条件（可观测） | 冻结证据 | 归属 DEC | 依据类型 |
|---|---|---|---|---|
| F1 | 进程重启后 attempt 归零重放：P2 首任务票据 `(0,1)` 与 P1 旧票据 `(0,1)` 数值相同， fencing 无法区分 | `coord.go:22,80`、`coord.go:35-48`、`runner.go:140`、`p0_1_engine.go:62` | DEC-005 | 代码事实 + 设计建议 |
| F2 | `invalidateLocked` 只 `gen++` 不递增 attempt；重启把 gen 也归零后同 gen ABA 防护整体失守 | `coord.go:109-118` | DEC-005 | 代码事实 |
| F3 | relation ID 在纯重启（关系未删建）时不变，关系守卫放行旧票据；不能证明"还是这次执行" | 裁决 C 语义；冻结代码无关系载体，提交守卫只查凭据 gen/policy_gen/caps 存在（`commit.go:141-190`） | DEC-005（主）+ 关系身份裁决 | 待裁决 + 代码事实 |
| F4 | attempt 校验在内存槽位，写入用独立 DB 事务且不带 attempt：检查与写入不在同一线性化点 | `coord.go:247-284` vs `commit.go:102-120` | DEC-005（+ 事务线性化） | 代码事实 |
| F5 | Host Recovery 管线完全无 attempt：`jobKey` 只有 `host|sourceID`，claim 是进程内标记，派发无票据 | `hostprobe.go:362-390`、`440-554`、`511-526`；`probe_retry.go:129-149` | DEC-005 | 代码事实 |
| F6 | 持久化 epoch 未与写入同事务校验时，旧票据仍可在检查后被受理 | 推论自 F4；`CommitHostProbe` 无 epoch 参数（`commit.go:39-63`） | DEC-005 | 设计建议 |
| F7 | 多实例/滚动升级下每进程本地 epoch 无法拒旧实例票据 | 冻结代码只有单实例假设（`coord.go:16`） | DEC-005 | 待裁决 |
| F8 | 冻结代码无独立关系实体承载关系实例 ID（`source_host_caps` 无 ID 列） | `canonical.sql:77-88` | 关系载体裁决 + DEC-003/DEC-008 | 代码事实 |
| F9 | Recovery 主键含 family，若按 family 分配关系 ID 会违反"多 family 共用同一 ID" | `canonical.sql:302` | DEC-003（+ 关系载体裁决） | 代码事实 + 设计建议 |
| F10 | docker/ghcr 的 `source_health` 无 scope，未来 Recovery family 无法套 `(id, family, scope)` 键 | `canonical.sql:258-265`、`sources.go:117-133` | DEC-003 | 待裁决 |
| F11 | 删关系（非删 Source）不触发 CASCADE；若不清显式 Recovery 则旧行残留 | `canonical.sql:290`、`store.go:1227-1254`、`hostcaps.go:543` | DEC-003 | 代码事实 |
| F12 | `AddSourceHost` 的 `ON CONFLICT ... DO NOTHING` 复用残留旧 Recovery 行，继承退避/失败次数/状态 | `hostcaps.go:470-473` | DEC-003（+ DEC-005 对旧票据） | 代码事实 |
| F13 | `ChangeEndpoint` 不重置 Recovery， Endpoint 改址后旧状态可能留在新关系视角 | `host.go:196-200` | DEC-003（+ DEC-009 语义需确认） | 代码事实 + 待裁决 |
| F14 | 全部活动读路径只按 `(source_id, family, scope)`，物理保留的历史行会被当当前状态读取 | `host.go:621-628`、`recovery.go:104-141`、`probe_retry.go:107-149`、`recovery_expire.go:85-126`、`probe_retry.go:198-207` | DEC-003 | 代码事实 |
| F15 | `gen` 是凭据代次非关系身份；凭据未变的关系删建中旧证据仍被判"当前代次" | `recovery.go:119-123`、`probe_retry.go:133,147`、`recovery_expire.go:124` | DEC-003/DEC-005 | 代码事实 |
| F16 | `rebuildSequences` 丢弃 `seq_old`，迁移后 AUTOINCREMENT 高水位回退 → 关系 ID 可复用，连带 F1/F9 恶化 | `cmd/db-migrate/main.go:1470-1512` | DEC-008（前置阻断） | 代码事实 |

---

## 5. 总判定（RED-C）

- **G-T7 不成立（现行代码）**：attempt 纯进程内、重启归零重放，relation ID 在重启场景恒定，二者叠加无法拒旧票据；Host Recovery 路径甚至没有 attempt。必须 DEC-005 给出"持久化 + 启动推进 + 写入同事务校验 + 双守卫 + 覆盖两管线"的执行 epoch 语义，否则 T7 应判 FAIL。【代码事实 + 设计建议】
- **family 共享 ID 无现行反例，但有载体风险**：冻结代码只有 `family='registry'` 的 Recovery 行，关系实体无 family；不存在按 family 分配 ID 的现行余地。但无独立关系载体、Recovery 主键含 family、docker/ghcr 无 scope，必须由 DEC-003/关系载体裁决明确禁止按 family 分裂，并要求所有 family 共享同一关系 ID。【代码事实 + 待裁决】
- **Recovery 旧数据可被新关系错误读取（反例成立）**：Recovery 唯一键不含关系身份，`DO NOTHING` + 三元组读路径 + 凭据 gen 误当身份，构成完整继承链。必须 DEC-003 保证关系删除同事务清理/隔离，并在所有活动读路径按关系身份过滤；`ON CONFLICT DO NOTHING` 不得用于跨关系生命周期的幂等。【代码事实 + 设计建议】
- 本审查未修改任何项目文件、未改 DEC 状态、未提交推送；唯一写入文件为本报告。
