# P2-B 代次化临时区 + 预算账本 — 实施证据

- 仓库：`/opt/data/cache/scratch/ml-3.5.36/repo`（分支 `feat/3.5.37-parallel-handover`）
- 提交：`e2464b5302a62a2c719bfcd2b1f3575ba6aac73a`
- 提交信息：`fix(3.5.37): P2-B 代次化临时区与预算账本`
- 父提交：`001d65586f6e5faca721999aa449cbb928edb148`（P2-A 终审 PASS，工作树干净）
- 任务书：`docs/3.5.37-unattended-delivery-taskbook.md` R0.2，SHA-256 `0e270edcbe44de88eba4d859a1b29f6ce46fc2501dcbe0bc55fec7e351e19874`，git blob `68347119cf587f0b0982fec28cc41302839c85db`（实施前后实测一致，**未改**）

## 1. 交付内容

| 文件 | 状态 | 职责 |
| --- | --- | --- |
| `internal/gateway/generation.go` | 新增 | 代次 ID（实例 nonce + 单调序号，防 ABA）、登记/关闭/退休、`validID`、代际标记与启动孤儿回收 |
| `internal/gateway/segment_state.go` | 新增 | 完整段状态机 + generation 绑定 + 终态不可复活；缓冲区所有权 WORKER_OWNED→COORDINATOR_RESERVED→三终态 |
| `internal/gateway/write_admission.go` | 新增 | beginWrite/endWrite 原子许可、ACTIVE→CLOSING→DRAINED→RETIRED、QUARANTINED 旁路、fake clock 注入的 Drain 超时 |
| `internal/gateway/temp_budget.go` | 新增 | 原子预留双账本、块级物化转换、账本内互斥/与统计保守重叠、fail-closed、QUARANTINED 全局占用、一致快照 |
| `internal/gateway/parallel.go` | 改 | 派活前原子预留、写失败/取消按已写结算、start 孤儿回收、终态 Freeze→Drain→清理→退休 |
| `internal/gateway/temp_area.go` | 改 | 段状态迁移改由 segmentFSM 单一状态源承载 + 代次有效性注入 + 代际标记 |
| `internal/gateway/delivery_loop.go` | 改 | 写完事件处理、storedCursor 推进的同一临界区做块级物化转换与提交释放 |
| `internal/gateway/p2b_named_test.go` | 新增 | 12 项冻结具名测试 |

未触碰：`internal/cache/gc.go`（本包只读）、`internal/config/`、`internal/store/`、Schema、`handover.go`、`watch.go`、任务书；未删 `seamlessHandoverCandidate`；尚未接入交接（P3）。

## 2. 12 项具名测试对照表（名字逐字取自任务书 §7.2 冻结表）

| ID | 测试名 | 机械断言 | 结果 |
| --- | --- | --- | --- |
| T03 | `TestLateOldWorkerWriteCannotPolluteNewGen` | 旧代 beginWrite 获准后 Freeze + 屏障完成；旧代 `validID==false`、再次 beginWrite 拒绝；新准入拒绝旧代凭据，新代数据缓冲不被污染、新代合法写入生效 | PASS |
| T05 | `TestDuplicateSegmentCompletionIdempotent` | 同段 6 次完成通知只推进 1 次；`committedSegments()==1`、状态 Committed、交付字节逐字节正确 | PASS |
| T09 | `TestFreezeWaitsInFlightPermit` | 在途许可期间 Freeze；30ms 阻塞点内屏障未返回（清理未先发生），释放后到 DRAINED | PASS |
| T10 | `TestAdmittedWorkerCannotWriteAfterGenClose` | 旧代暂停时关闭 + 新代建立；旧凭据在新旧准入均被拒，段状态机亦拒绝旧代迟到完成通知 | PASS |
| T14 | `TestCleanupVsLateCompletionCannotReviveDiscarded` | 8 goroutine × 64 次并发通知/丢弃后状态仍 Discarded、`eligible()==false`、不可提交 | PASS |
| T15 | `TestTwoWorkersSameSegmentNoDoubleWrite` | 第二 Worker 同段 create 被拒；重复完成通知幂等；提交次数=1、段内容未被覆盖 | PASS |
| T16 | `TestOrphanGenerationReclaimedOnStart` | 按代际标记 + 活跃登记回收：孤儿目录删除、活跃代保留、无标记目录保留 | PASS |
| T19 | `TestShortWriteFourPathsSettlement` | 四子项分别验结果：普通 `.part` 对账不一致 Drop、Recovery 部分保留、`errOverrun` 整份 Drop、客户端断连屏障前不删数据；短写整块原子进 Failed、按已写 5 字节结算 | PASS |
| T20 | `TestDrainTimeoutEntersQuarantined` | fake clock 越 50ms 阈值且 active=1 → QUARANTINED；不得清理/退休；占用 40 字节计全局；worker 退出后可清理退休、占用释放归零 | PASS |
| T21 | `TestTerminateResponseSplitFromCleanup` | 客户端断连关准入后 Worker 仍活时文件完整、不可清理；屏障归零后才删文件 | PASS |
| T22 | `TestOwnerPromotionWindowsBufferOwnership` | 窗口① Freeze 后 RESERVED 统一裁定 DISCARDED；窗口② 写完事件唯一裁定 TEMP_STORED、二次裁定失败；游标 `0≤delivered≤stored≤read=8` | PASS |
| T23 | `TestConcurrentPrefetchBudgetReservation` | 4 子项：20 并发各 1MiB 在 10MiB 全局上限下恰 10 成功；双额度/重复预留/不同请求独立；保守重叠 + 块级转换 + 重复事件幂等 + 提交归零；取消、QUARANTINED 隔离占用、清理失败不释放、统计失败 fail-closed | PASS |

实跑命令与结果：`go test ./internal/gateway -run '<12 项名>' -count=1 -v` → 12/12 PASS（含 4+4 子测试）；全量 `go test ./internal/gateway -count=1` → `ok ... 235.529s`，RC=0。

## 3. 预算公式实测值（写入 T23 断言，数值冻结、不另立配置键）

| 项 | 输入 | 实测值（字节） |
| --- | --- | --- |
| `chunk` | `parallel.chunk_mb` 默认 4（`config.go:442`） | 4 MiB = 4,194,304 |
| `workers` | 默认 4（`config.go:445`） | 4 |
| `perRequestTempMax` | `min(9MiB, max(4×4MiB, 2×4MiB))` | 9 MiB = 9,437,184（= total） |
| `quotaBytes` | `cache.max_gb=100 << 30`（`main.go:433`） | 107,374,182,400 |
| `minFreeBytes` | `cache.min_free_gb=5 << 30`（`main.go:434`） | 5,368,709,120 |
| `cacheUsed` | 修复版 `DiskUsage()` 注入 | 130 GiB = 139,586,437,120 |
| `quotaHeadroom` | `max(0, 100<<30 − 130GiB)` | **0** |
| `diskHeadroom` | `max(0, 8GiB − 5GiB)` | 3 GiB = 3,221,225,472 |
| `globalTempMax` | `min(0, 3GiB)` | **0**（配额触顶，禁新增预留） |

量纲纪律：GB 配置在入口先 `<<30`；`quotaBytes − cacheUsed` 与 `FSFree − minFreeBytes` 均为字节减法；`max_gb==0` 只取消配额项（∞），物理低水位项不取消。实测 `max_gb=0, FSFree=10MiB` → `globalMax=10MiB`，20 个并发各 1MiB 恰 10 个成功，无超额。

## 4. 账本互斥 / 保守重叠证据（T23 `conservative_overlap_and_block_conversion`）

- 账本内互斥：`reserve("g","0",8MiB)` → `Reserved=8MiB, Materialized=0, Used=8MiB`。`materializeBlocks(...,2MiB)` 在同一 `mu` 临界区内做 `reserved−=2MiB / materialized+=2MiB`，快照 `Reserved=6MiB, Materialized=2MiB, Used=8MiB` —— 同一块只有单态、原子切换，**无双计**；`materialize(...)` 后 `Reserved=0, Materialized=8MiB, Used=8MiB`，总量不变。
- 保守重叠：文件已写 8MiB 时注入 `cacheUsed=8MiB` 并 `refresh()`，写完事件尚未处理、账本 `Reserved` 仍为 8MiB：快照 `CacheUsed + Reserved = 16MiB`（同字节被文件统计与预留各计一次，低估剩余、不超额），而账本 `Used` 仍为 8MiB。窗口随 `materialize` 事件处理关闭。
- 重复事件幂等：第二次 `materialize("g","0")` 返回 0，账本不变；`commit` 后 `Used=0`。

## 5. FSFree / 统计失败 fail-closed 证据

- `gatewayBudgetStatsFn` 把 `cache.DiskUsage()` 与 `cache.FSFree()` 的 error 汇成 `ok=false`；`refresh()` 在 `ok=false` 时把 `globalMax=0`。
- T23 `cancel_quarantine_and_fail_closed`：翻 `stats.ok=false` 后 `refresh()` → `snapshot().StatOK==false && GlobalMax==0`，`reserve("g","fail",1)==false`、`canReserve(1)==false`。
- 接线层：`tryParallel` 在派活前检查 `!bsnap.StatOK || bsnap.GlobalMax<=0` 即退回单流，不新增预留；不复用 `lowDisk()` 宽松分支。

## 6. 让行谓词仍在证据

`internal/gateway/parallel.go:56 func (g *Gateway) seamlessHandoverCandidate(...) bool`，`:67 if g.seamlessHandoverCandidate(r, plan) {` 均保持原样，未删；P3 才接交接。

## 7. 门禁结果

| 门禁 | 命令 | 结果 |
| --- | --- | --- |
| gofmt | `gofmt -l .` | 输出空，RC=0 |
| vet | `go vet ./...` | RC=0 |
| build | `go build ./...` | RC=0 |
| gateway 全量 | `go test ./internal/gateway -count=1` | `ok`，235.529s，RC=0 |

## 8. 备注

- 中途预留占满时 `reserveWait` 在账本临界区外等待交付释放后重试原子预留（不持锁等待、不成环）；仅取消或 FSFree/统计失败才按错误收尾，避免把正常的“预取领先交付”误判为预算耗尽。该修正由 `TestParallelChunksRespectPerSourceCap` / `TestParallelDynamicBalancing` 回归发现并验证。
- 全程未发生 BLOCKED 项；所有 12 项具名测试以冻结名实跑通过。
