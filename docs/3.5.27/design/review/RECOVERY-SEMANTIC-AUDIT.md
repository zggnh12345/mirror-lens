# Recovery 语义级全链路核验报告（registry_host_recovery）

> 只读产物，位于隔离工作区（detached `a920cb1`，代码树=冻结基线 `7a3985ca`）。**不提交、不推送、不改任何状态文件/decision-register/生产代码/Schema/数据库。**
> 缘起：用户复核发现合并审查稿的「45 命中/16 文件」是逐行文本命中，不等于独立访问口。本报告做语义级核验：按 Go 函数边界归属、拼接完整多行 SQL、识别事务包装与代次守卫。
> 方法脚本：`_recovery_semantic.py`（只读），原始输出 `recovery-semantic.json`。**方法局限**：仍基于正则与函数边界启发式，非 Go AST；`tx`/`gen` 标记为函数体内检测，对上层包装事务会显示「否」，已在正文逐处澄清。

## 1. 命中口径纠正（核心结论）
- 原 `_audit_access.py` 逐行文本命中：**45 行 / 16 文件**。
- 语义级去重后：**20 个生产写路径 + 16 个读取路径 + 9 个纯注释/引用 = 45 个语句/引用块**。
- **45 不是 45 个独立访问口，不能作为完整性验收标准**。文本命中分布广 ≠ 独立数据流多。

## 2. 生产写路径（20 个，按函数/SQL 去重）
| func | acts | tx | gen | file | line |
|---|---|---|---|---|---|
| commitHostProbeTx | INSERT/UPDATE | 否(上层包装/函数内无) | 是 | internal/store/commit.go | 335 |
| applyCredChangeSQL | INSERT/UPDATE/SELECT/JOIN/读取 | 否(上层包装/函数内无) | 是 | internal/store/credwrite.go | 147 |
| SetRepoHost | DELETE/SELECT | 是 | 是 | internal/store/host.go | 98 |
| SetRepoHost | DELETE | 是 | 是 | internal/store/host.go | 114 |
| SetRepoHost | INSERT/UPDATE/SELECT | 是 | 是 | internal/store/host.go | 176 |
| ResetHostCaps | UPDATE/DELETE | 是 | 是 | internal/store/host.go | 561 |
| SetSourceHostEnabled | UPDATE/DELETE | 是 | 是 | internal/store/hostcaps.go | 364 |
| AddSourceHost | UPDATE/DELETE | 是 | 是 | internal/store/hostcaps.go | 455 |
| AddSourceHost | INSERT/DELETE/SELECT | 是 | 是 | internal/store/hostcaps.go | 470 |
| RemoveSourceHost | DELETE | 是 | 否 | internal/store/hostcaps.go | 543 |
| ResetSourceHostVerdict | UPDATE/DELETE | 是 | 是 | internal/store/hostcaps.go | 616 |
| SetRealmPolicy | UPDATE/DELETE | 是 | 是 | internal/store/policy.go | 225 |
| ScheduleHostProbeRetryClassified | UPDATE/SELECT | 是 | 是 | internal/store/probe_retry.go | 108 |
| ScheduleHostProbeRetryClassified | UPDATE | 是 | 是 | internal/store/probe_retry.go | 130 |
| updateExpiredCAS | UPDATE | 是 | 是 | internal/store/recovery_expire.go | 28 |
| AddSource | INSERT/UPDATE/SELECT | 是 | 是 | internal/store/store.go | 544 |
| UpdateSource | UPDATE | 是 | 是 | internal/store/store.go | 649 |
| UpdateSource | UPDATE | 是 | 是 | internal/store/store.go | 656 |
| upsertHostCapsGuardedConn | UPDATE/SELECT | 否(上层包装/函数内无) | 是 | internal/store/store.go | 736 |
| SetStatusWhy | UPDATE/DELETE | 是 | 是 | internal/store/store.go | 920 |

### 2.1 事务与代次守卫的实证澄清
- `commitHostProbeTx` / `applyCredChangeSQL` / `upsertHostCapsGuardedConn` 的 `tx=否` 是**函数体内无 BEGIN**的表象：
  - `CommitHostProbe`（commit.go:102）以 `conn.ExecContext("BEGIN IMMEDIATE")` 包装，失败 `ROLLBACK`，成功 `COMMIT`，再调 `commitHostProbeTx(ctx, conn, ...)`——事务在调用方。
  - `BumpHostGen`（credwrite.go 的 `applyCredChangeSQL` 调用方）同样在同一事务内完成 Host 凭据代次更新 + recovery 批量重置。
  - `upsertHostCapsGuardedConn` 接收 `*sql.Conn`，由调用方事务提供。
- 代次守卫：`commitHostProbeTx` 用 `p.Gen`（来自 `registry_host_gen` 的 Host 凭据代次）写 `gen` 列并检查 `curGen != p.Gen || curDigest != p.CredDigest`（commit.go:187）；`upsertHostCapsGuardedConn` 用 `policy_gen` 与 `state='hard-excluded'` 双守卫（store.go:736-750）。这些是**现状 Host 级代次守卫**，不是 Endpoint 级 `endpoint_gen`（后者尚不存在）。

## 3. 读取路径（16 个）
| func | acts | file | line |
|---|---|---|---|
| commitHostProbeTx | SELECT | internal/store/commit.go | 274 |
| SetRepoHost | SELECT | internal/store/host.go | 200 |
| ListDueHostProbes | SELECT/JOIN/读取 | internal/store/host.go | 621 |
| ListDueHostProbes | SELECT/JOIN/读取 | internal/store/host.go | 624 |
| ListDueHostProbes | SELECT/JOIN/读取 | internal/store/host.go | 626 |
| hostCaps | SELECT/JOIN/读取 | internal/store/host.go | 660 |
| attachSourceCaps | SELECT/JOIN/读取 | internal/store/hostcaps.go | 189 |
| GetSourceHosts | SELECT/JOIN/读取 | internal/store/hostcaps.go | 264 |
| GetSourceHost | SELECT/JOIN/读取 | internal/store/hostcaps.go | 297 |
| readHostsConn | SELECT/JOIN/读取 | internal/store/hubcommit.go | 267 |
| classifyRetryReject | SELECT/JOIN/读取 | internal/store/probe_retry.go | 179 |
| CountRetryPending | SELECT | internal/store/probe_retry.go | 205 |
| HostProbeRetryState | SELECT | internal/store/probe_retry.go | 213 |
| RecoveryState | SELECT/JOIN/读取 | internal/store/recovery.go | 59 |
| MaterializeExpired | SELECT/JOIN/读取 | internal/store/recovery_expire.go | 88 |
| registryCandidatesRaw | SELECT/JOIN/读取 | internal/store/sources.go | 363 |

## 4. 非访问口（9 个：8 个注释/引用 + 1 个代码白名单常量）
其中 `cmd/db-migrate/main.go:957` 是 `allowedMissingSourceTable` 迁移源表白名单里的字符串常量（`case "registry_host_recovery": return true`），只判断源表是否允许缺失，不执行 SQL、不读取数据，归为非访问口；其余 8 个为纯注释/引用：
- cmd/db-migrate/main.go:957
- internal/gateway/registryprivate.go:535
- internal/gateway/registryrace.go:139
- internal/runner/hostprobe.go:107
- internal/runner/hostprobe.go:381
- internal/store/commit.go:69
- internal/store/guard.go:31
- internal/store/hostcaps.go:38
- internal/store/recovery.go:21

## 5. 按用户要求的六类数据流分类
| 类别 | 对应函数/语句 | 证据 |
|---|---|---|
| 生产读路径 | `RecoveryState`、`GetSourceHost(s)`、`hostCaps`、`readHostsConn`、`classifyRetryReject`、`CountRetryPending`、`HostProbeRetryState`、`MaterializeExpired`、`registryCandidatesRaw`、`ListDueHostProbes` 的 EXISTS/NOT EXISTS | 见 §3 |
| 生产写路径 | `commitHostProbeTx` UPSERT、`applyCredChangeSQL` INSERT…SELECT、`SetRepoHost`/`ResetHostCaps`/`SetSourceHostEnabled`/`AddSourceHost`/`RemoveSourceHost`/`ResetSourceHostVerdict`/`SetRealmPolicy`/`SetStatusWhy`/`AddSource`/`UpdateSource` 的 UPDATE/DELETE/INSERT | 见 §2 |
| 调度、退避、重试 | `ListDueHostProbes`（host.go:615-630，3 条 EXISTS/NOT EXISTS 决定「该不该探」）、`ScheduleHostProbeRetryClassified`（probe_retry.go:108/130）、`updateExpiredCAS`/`MaterializeExpired`（recovery_expire.go:28/88） | 见 §2/§3 |
| 事务提交与 CAS | `CommitHostProbe` BEGIN IMMEDIATE→commitHostProbeTx→COMMIT/ROLLBACK；`ON CONFLICT(source_id,family,scope) DO UPDATE`（commit.go:335）；`p.Gen` 代次比较（commit.go:187）；`upsertHostCapsGuardedConn` 的 policy_gen + hard-excluded 守卫 | 见 §2.1 |
| Schema、迁移、清理 | `cmd/db-migrate/main.go:957`（表名白名单引用，非数据流）；日志/运维注释（registryprivate.go、registryrace.go、guard.go） | 见 §4 |
| 测试、注释及非生产引用 | 9 处纯注释/引用（见 §4 与附录 A）；本轮统计已排除 `_test.go` | 见 §4、附录 A |

## 6. Endpoint×Host 改造的语义级缺口（未闭合，不裁决）
现状恢复状态保护的是 **Source×Host** 探测证据，全部读写键为 `(source_id, family, scope=host)`：
- UPSERT 冲突键 `ON CONFLICT(source_id, family, scope)`（commit.go:335）；
- 互斥键 `jobKey = Host + "|" + itoa(SourceID)`（hostprobe.go:362-364，即 `host|sourceID`）；
- `ListDueHostProbes` 三条子查询均以 `r.source_id=s.id AND r.scope=c.host` 定位；
- `BumpHostGen` 经 `applyCredChangeSQL` 的 `INSERT…SELECT FROM source_host_caps WHERE host=?` 批量重置——**同一 Host 下哪些 Endpoint 应重置尚未裁决**。

Q2 技术裁决 Endpoint×Host 要求上述每一处生产数据流重新绑定 `endpoint_id`，并分离 Endpoint 局部恢复状态与 Node 共享能力状态的写入条件。本报告只完成访问口语义级闭合（入口、身份粒度、写回路径、失效保护），**不改任何设计语义、不冻结目标 Schema**。

## 7. 边界声明
- 统计口径：生产写 20 / 读 16 / 非访问口 9（8 注释/引用 + 1 代码白名单常量）；基于正则+函数边界启发式，非 AST，需人工交叉验证。`_recovery_semantic.py` 按 SQL 动作列表 acts 分类，已验证重跑结果为生产写 20 / 读取 16 / 非访问口 9。分类结果与已提交的 `recovery-semantic.json`、`recovery-mapping-table.md` 一致。
- `tx`/`gen` 标记为函数体内检测，上层包装事务已在 §2.1 澄清，不据此判定「无事务」。
- 未改已提交审查稿、未提交、未推送、未登记 DEC、未改生产实现。
- 治理状态不变：DEC-003/DEC-010 OPEN、G1-5 BLOCKED、G1 未 PASS、无 G2 授权。

## 附录 A：45 原始文本命中 → 语义条目映射（统一 20/16/9 口径）
> 本附录逐条把 `_audit_access.py` 的 45 行文本命中映射到语义条目，供独立复核分类边界。统计口径统一为 **生产写 20 / 读取 16 / 非访问口 9 = 45**。
> 关键分类说明：`cmd/db-migrate/main.go:957` 是 `allowedMissingSourceTable` 的字符串常量白名单（`case "registry_host_recovery": return true`），不产生任何数据源读取，归为**非访问口**，不得计入读取路径。此前一次口头消息误记为 20/17/8，系把该白名单当作读取路径所致，以本附录与正文 20/16/9 为准。

| 原始命中(file:line) | 语义条目类型 | 语义函数 | 语义 hit_line | 文本(截断) |
|---|---|---|---|---|
| cmd/db-migrate/main.go:957 | 非访问口 | allowedMissingSourceTable | 957 | case "breaker_state", "registry_host_gen", "registry_host_recovery", |
| internal/gateway/registryprivate.go:535 | 非访问口 | normalizeScope | 535 | // 结果只用于凭据验证/运维展示，不写 source_host_caps / registry_host_recovery， |
| internal/gateway/registryrace.go:139 | 非访问口 | raceHost | 139 | // realm policy）和 registry_host_recovery（state=ok、gen、TTL、 |
| internal/runner/hostprobe.go:107 | 非访问口 | (包级/全局) | 107 | // 调度时间与失败计数都在 registry_host_recovery 里（next_probe_at / |
| internal/runner/hostprobe.go:381 | 非访问口 | itoa | 381 | // 「该不该探」由 registry_host_recovery.next_probe_at 决定，这里不再看时间。 |
| internal/store/commit.go:69 | 非访问口 | recoveryBackoff | 69 | // source_health_scope、派生并 UPSERT registry_host_recovery。 |
| internal/store/commit.go:274 | 读取 | commitHostProbeTx | 274 | FROM registry_host_recovery WHERE source_id=? AND family='registry' AN |
| internal/store/commit.go:335 | 生产写 | commitHostProbeTx | 335 | `INSERT INTO registry_host_recovery |
| internal/store/credwrite.go:147 | 生产写 | applyCredChangeSQL | 147 | if _, err := ex.ExecContext(ctx, `INSERT INTO registry_host_recovery |
| internal/store/guard.go:31 | 非访问口 | (包级/全局) | 31 | // 状态机：不参与六态派生、不持久化、不改 registry_host_recovery.state。 |
| internal/store/host.go:98 | 生产写 | SetRepoHost | 98 | if _, err := tx.Exec(`DELETE FROM registry_host_recovery WHERE source_ |
| internal/store/host.go:114 | 生产写 | SetRepoHost | 114 | if _, err := tx.Exec(`DELETE FROM registry_host_recovery WHERE source_ |
| internal/store/host.go:176 | 生产写 | SetRepoHost | 176 | _, err = tx.Exec(`INSERT INTO registry_host_recovery |
| internal/store/host.go:200 | 读取 | SetRepoHost | 200 | // 不重置 registry_host_recovery（F6），不修改 Mismatch/hard-excluded 保护状态。 |
| internal/store/host.go:561 | 生产写 | ResetHostCaps | 561 | if _, err := tx.Exec(`UPDATE registry_host_recovery |
| internal/store/host.go:621 | 读取 | ListDueHostProbes | 621 | AND NOT EXISTS (SELECT 1 FROM registry_host_recovery r |
| internal/store/host.go:624 | 读取 | ListDueHostProbes | 624 | AND ( NOT EXISTS (SELECT 1 FROM registry_host_recovery r |
| internal/store/host.go:626 | 读取 | ListDueHostProbes | 626 | OR EXISTS (SELECT 1 FROM registry_host_recovery r |
| internal/store/host.go:660 | 读取 | hostCaps | 660 | LEFT JOIN registry_host_recovery r |
| internal/store/hostcaps.go:38 | 非访问口 | (包级/全局) | 38 | // RecoveryState 来自 registry_host_recovery.state（按 source_id+family='r |
| internal/store/hostcaps.go:189 | 读取 | attachSourceCaps | 189 | LEFT JOIN registry_host_recovery r ON r.source_id=c.source_id AND r.fa |
| internal/store/hostcaps.go:264 | 读取 | GetSourceHosts | 264 | LEFT JOIN registry_host_recovery r ON r.source_id=c.source_id AND r.fa |
| internal/store/hostcaps.go:297 | 读取 | GetSourceHost | 297 | LEFT JOIN registry_host_recovery r ON r.source_id=c.source_id AND r.fa |
| internal/store/hostcaps.go:364 | 生产写 | SetSourceHostEnabled | 364 | if _, err := conn.ExecContext(ctx, `UPDATE registry_host_recovery |
| internal/store/hostcaps.go:455 | 生产写 | AddSourceHost | 455 | if _, err := conn.ExecContext(ctx, `UPDATE registry_host_recovery |
| internal/store/hostcaps.go:470 | 生产写 | AddSourceHost | 470 | if _, err := conn.ExecContext(ctx, `INSERT INTO registry_host_recovery |
| internal/store/hostcaps.go:543 | 生产写 | RemoveSourceHost | 543 | if _, err := conn.ExecContext(ctx, `DELETE FROM registry_host_recovery |
| internal/store/hostcaps.go:616 | 生产写 | ResetSourceHostVerdict | 616 | if _, err := conn.ExecContext(ctx, `UPDATE registry_host_recovery |
| internal/store/hubcommit.go:267 | 读取 | readHostsConn | 267 | LEFT JOIN registry_host_recovery r ON r.source_id=c.source_id AND r.fa |
| internal/store/policy.go:225 | 生产写 | SetRealmPolicy | 225 | if _, err := tx.Exec(`UPDATE registry_host_recovery |
| internal/store/probe_retry.go:108 | 生产写 | ScheduleHostProbeRetryClassified | 108 | `SELECT retry_failures, next_probe_at FROM registry_host_recovery |
| internal/store/probe_retry.go:130 | 生产写 | ScheduleHostProbeRetryClassified | 130 | `UPDATE registry_host_recovery |
| internal/store/probe_retry.go:179 | 读取 | classifyRetryReject | 179 | FROM registry_host_recovery rec |
| internal/store/probe_retry.go:205 | 读取 | CountRetryPending | 205 | `SELECT COUNT(*) FROM registry_host_recovery |
| internal/store/probe_retry.go:213 | 读取 | HostProbeRetryState | 213 | `SELECT retry_failures, next_probe_at FROM registry_host_recovery |
| internal/store/recovery.go:21 | 非访问口 | (包级/全局) | 21 | // RecoveryView 是 registry_host_recovery 的一行读模型。 |
| internal/store/recovery.go:59 | 读取 | RecoveryState | 59 | FROM registry_host_recovery r |
| internal/store/recovery_expire.go:28 | 生产写 | updateExpiredCAS | 28 | `UPDATE registry_host_recovery |
| internal/store/recovery_expire.go:88 | 读取 | MaterializeExpired | 88 | FROM registry_host_recovery r |
| internal/store/sources.go:363 | 读取 | registryCandidatesRaw | 363 | JOIN registry_host_recovery r |
| internal/store/store.go:544 | 生产写 | AddSource | 544 | if _, err := tx.Exec(`INSERT INTO registry_host_recovery |
| internal/store/store.go:649 | 生产写 | UpdateSource | 649 | if _, err := tx.Exec(`UPDATE registry_host_recovery SET retry_failures |
| internal/store/store.go:656 | 生产写 | UpdateSource | 656 | if _, err := tx.Exec(`UPDATE registry_host_recovery SET next_probe_at= |
| internal/store/store.go:736 | 生产写 | upsertHostCapsGuardedConn | 736 | SELECT 1 FROM registry_host_recovery r |
| internal/store/store.go:920 | 生产写 | SetStatusWhy | 920 | if _, err := tx.Exec(`UPDATE registry_host_recovery |

## 附：产物哈希（本次修订后随提交提供，可在 GitHub 独立重放）
- `recovery-semantic.json` sha256: b28c6470865724171ad0eb987cb7b3de03bbe229d516a041df0dfcaf6aa1eec7
- `_recovery_semantic.py` sha256: d396f9421955529969c3e3b09ad33311c3819394661d0775e24f2e7402ee57ff
- `recovery-mapping-table.md` sha256: 4ad123462c40b92fcbf9659f0ff584ee63bc5a8d0ec3dfab1040bf28685c6723
