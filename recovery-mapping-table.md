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