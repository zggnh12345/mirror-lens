# P2-B 只读审查报告（对冻结契约，不信实施自述）

- 审查对象：P2-B 提交 `e2464b5302a62a2c719bfcd2b1f3575ba6aac73a`（父 `001d65586f6e5faca721999aa449cbb928edb148`），分支 `feat/3.5.37-parallel-handover`
- 契约基线：`docs/3.5.37-unattended-delivery-taskbook.md`（R0.2 冻结，blob `68347119cf587f0b0982fec28cc41302839c85db`，SHA-256 `0e270edcbe44de88eba4d859a1b29f6ce46fc2501dcbe0bc55fec7e351e19874`），§5.3 / §3.3–3.6 / §3.8 / §3.9 / §7.2
- 工具链：`go1.27.3 linux/amd64`（与 §0.1 冻结一致）；环境 `TMPDIR=/tmp GOTOOLCHAIN=local GOFLAGS=-buildvcs=false`
- 审查方式：只读，全程未改仓库；工作树 `git status --porcelain` 0 行；测试前后 HEAD 均为 `e2464b5`
- 失败/未验证项：无

## 结论：PASS

八项逐条核对全部成立。P2-B 提交真实实现并接线了四文件、预算公式数值与量纲正确、fail-closed 路径 grep 可见、账本内互斥与保守重叠表述实现一致、QUARANTINED 计全局且孤儿回收按代际标记、12 项具名测试实跑全绿、受保护文件与让行谓词未动、独立全量 `go test ./internal/gateway -count=1` 绿。

---

## ① 四文件真实实现且接线（非空壳）——PASS

提交 `e2464b5` 新增四个生产文件，均为完整实现，且在生产路径 `parallel.go` 接线，非死代码：

| 文件 | 实现要点（file:line） | 生产接线（file:line） |
| --- | --- | --- |
| `generation.go` | `generationManager` 单调序号+实例 nonce：`newGeneration` :94、`validID` :111、`closeGeneration` :119、`retireGeneration` :131、`activeIDs` :144；孤儿回收 `reclaimOrphans` :207、`reclaimOnStart` :247 | `parallel.go:211-212` 启动回收+申请代次；`:233/:254` 失败退休 |
| `segment_state.go` | `segmentFSM` 合法迁移表 :40、`transition` :54（代次绑定+终态无出边）；`bufferOwner` 所有权机 `reserve` :106、`decide` :119 | `temp_area.go:155` 段状态替换为 FSM；`:174/203/211/212/227/239/253` 全部经 FSM 推进；`p2b_named_test.go:606` 验所有权 |
| `write_admission.go` | `beginWrite` :69、`endWrite` :80、`freeze` :96（线性化点记 `freezeAt`）、`awaitDrain` :109、`canCleanup` :147、`retire` :161；默认 30s :22，时钟/阈值可注入 :45 | `parallel.go:243` 构造；`:248-256` defer 关准入→等屏障→QUARANTINED→清理→退休；`:453/460` 写许可包裹 `parChunkInto` |
| `temp_budget.go` | 双账本 :59-71、`newTempBudget` :79、`reserve` :194、`reserveWait` :226、`materializeBlocks` :259、`commit` :320、`quarantineGeneration` :338、`releaseQuarantine` :360、`snapshot` :382 | `parallel.go:224-233` 构造+快照 fail-closed；`:365` `loop.setBudget`；`:436/:446/:454/:464` 预留/结算；`delivery_loop.go:179-183` 写完事件块级转换+提交 |

## ② 预算公式数值与量纲——PASS

`temp_budget.go` 逐式核对冻结公式（§3.9 :191-203）：

- `computePerRequestMax` :135-149 = `min(total, max(workers×chunk, 2×chunk))`；`w<2` 保底 2、`safeMul` :127 防溢出。
- `computeGlobalMax` :152-170：`quotaHeadroom = max(0, quotaBytes−cacheUsed)`，`quotaBytes==0` 时 `=math.MaxInt64`（`max_gb==0` 只取消配额）；`diskHeadroom = max(0, fsFree−minFreeBytes)`（物理低水位不取消）；`globalMax = min(quota, disk)`。
- 量纲：输入均为字节——`g.cacheMaxBytes = cfg.Cache.MaxGB << 30`（`main.go:433`）、`g.cacheMinFree = cfg.Cache.MinFreeGB << 30`（`main.go:434`，:607 同式）经 `gateway.go:375-376` 传给 `parallel.go:228-229`；`cacheUsed` 来自 `DiskUsage()`（`gc.go:17`，字节）、`fsFree` 来自 `FSFree()`（`gc.go:69`，`Bavail*Bsize` 字节）。无 GB 与字节直减。
- 数值实测由 `p2b_named_test.go:682-698`（T23）断言：`chunk=4MiB/workers=4/total=9MiB → perRequestMax=9MiB`；`max_gb=100,cacheUsed=130GiB → quotaHeadroom=0`；`min_free_gb=5,FSFree=8GiB → diskHeadroom=3GiB`；`globalMax=0`。实跑 PASS。

## ③ FSFree/统计失败 fail-closed 禁新增预留——PASS

grep 路径完整且接线：
- `gatewayBudgetStatsFn` `temp_budget.go:108-114`：`ok = e1==nil && e2==nil`（DiskUsage / FSFree 任一失败即 false）。
- `refresh` :174-187：`statsOK=s.ok`；`!ok → globalMax=0`。
- `reserve` :197 `!statsOK → false`；`reserveWait` :232-236 `noStats → false`；`canReserve` :250 `!statsOK → false`。
- 生产入口 `parallel.go:232-233`：`!bsnap.StatOK || bsnap.GlobalMax<=0` 即退休代次、清临时区、退回单流（禁新增预留）。
- 具名断言 `p2b_named_test.go:835-841`（T23 `cancel_quarantine_and_fail_closed`）：`stats.ok=false` 后 `reserve`/`canReserve` 均被拒。实跑 PASS。
- 未复用 `lowDisk()` 宽松分支（`diskguard.go:13-17` 未被预算路径引用）。

## ④ 账本内互斥 vs 统计保守重叠表述与实现一致——PASS

- 账本内互斥（块级单态原子切换）：`materializeBlocks` :259-280 对同块 `reserved−=m; materialized+=m`，`usedLocked` :189-191 恒为 `reserved+materialized+quarantined`，总量不变、不双计；`pendingSeg` 按 `gen:seg` 单键，重复事件返回 0（幂等）。
- 保守重叠（有意、非严格全局互斥）：`T23 conservative_overlap_and_block_conversion` `p2b_named_test.go:753-802` 显式断言写完事件未处理窗口内 `cacheUsed(文件统计)=8MiB` 与 `reserved(账本)=8MiB` 各计一次（`CacheUsed+Reserved=16MiB`），而 `Used=8MiB`（账本内不双计）；窗口随 `materializeBlocks`/`commit` 关闭。代码注释 `temp_budget.go:26-29` 与契约 §3.9 :209 同口径，无「严格全局互斥」误述。
- 快照在账本临界区取一致值：`snapshot` :382-401 全程持 `mu`。

## ⑤ QUARANTINED 占用计全局 + 孤儿回收代际标记——PASS

- `usedLocked` `temp_budget.go:190` 含 `quarantined`；`quarantineGeneration` :338-357 把整代未物化+已物化搬入 `genQuarantined/quarantined`，持续计入 `snapshot().Used`/`globalMax` 比较，直到 `releaseQuarantine` :360-368 才释放。生产 `parallel.go:249-255` 超时转 QUARANTINED、Worker 全退后才清理释放。T20 `p2b_named_test.go:544-549`、T23 :818-833 断言 `Quarantined/Used` 正确。
- 代际标记：`writeGenerationMarker`/`readGenerationMarker` `generation.go:165-187`；`reclaimOrphans` :207-239 仅回收「带合法标记且不在 active 集合」的目录；`reclaimOnStart` :247-262 用 `mgr.activeIDs()` 排除活跃代；生产 `parallel.go:211` 与 `temp_area.go:112` 写入标记。T16 `p2b_named_test.go:336-365` 断言孤儿回收、活跃与无标记目录保留。

## ⑥ 12 项具名测试存在、断言非空、实跑 PASS——PASS

`p2b_named_test.go` 中 12 个测试函数与 §7.2 冻结名逐字一致，无 `t.Skip`：

T03 `TestLateOldWorkerWriteCannotPolluteNewGen`:42 / T05 `TestDuplicateSegmentCompletionIdempotent`:100 / T09 `TestFreezeWaitsInFlightPermit`:156 / T10 `TestAdmittedWorkerCannotWriteAfterGenClose`:192 / T14 `TestCleanupVsLateCompletionCannotReviveDiscarded`:244 / T15 `TestTwoWorkersSameSegmentNoDoubleWrite`:289 / T16 `TestOrphanGenerationReclaimedOnStart`:336 / T19 `TestShortWriteFourPathsSettlement`:378 / T20 `TestDrainTimeoutEntersQuarantined`:502 / T21 `TestTerminateResponseSplitFromCleanup`:564 / T22 `TestOwnerPromotionWindowsBufferOwnership`:606 / T23 `TestConcurrentPrefetchBudgetReservation`:674。

断言非空且有判别力：T09/T10/T19/T20/T21 用 channel 阻塞点（非 sleep）构造交错；T20 用 fake clock `clk.advance(100ms)` 越阈值触发 QUARANTINED（未等满 30s）；T14/T15/T23 用并发 goroutine + 计数断言；T19 四子路径分别验结果。具名实跑命令与结果：

```
go test ./internal/gateway -count=1 -v -run '^(…12 names…)$'
→ 20 个 === RUN（12 顶层 + T19/T23 的 8 个子测试），12 个 --- PASS，0 FAIL，RC=0，ok 0.048s
```
日志：`p2b_named_tests.log`（与本文件同目录）。

## ⑦ 受保护文件未改、让行谓词仍在——PASS

`git diff HEAD^ HEAD -- internal/gateway/handover.go internal/gateway/watch.go internal/cache internal/config main.go config.example.yaml go.mod go.sum internal/store/schema cmd/db-migrate docs/3.5.37-unattended-delivery-taskbook.md` 输出为空。逐 blob 复核与 P2-B 前基线一致：

- `handover.go` `5aa5a866…`、`watch.go` `b5340bc4…`（§0.2 冻结值一致）
- `cache/gc.go` `a4c104dc…`、`cache/recovery.go` `cc8fb7b3…`、`internal/config` 树 `ac458d62…`、`main.go` `154634e2…`、`config.example.yaml` `b4180bd0…`、`go.mod` `afdd85e2…`、`go.sum` `d60b4cef…`、`internal/store/schema` 树 `fc613b2f…`、`cmd/db-migrate` 树 `502c44b0…`、任务书 `68347119…`——均与 P2-B 前 HEAD 一致。
- 让行谓词 `seamlessHandoverCandidate` 仍在 `parallel.go:56`，入口让行 `:67` 未删（P3 才删）。
- P2-B 全部改动仅在 `internal/gateway/` 下（8 文件），无生产代码外溢。

## ⑧ 独立实跑 `go test ./internal/gateway -count=1`——PASS

```
HEAD before/after = e2464b5；go test ./internal/gateway -count=1 -timeout 15m
→ ok  github.com/zggnh12345/mirror-lens/internal/gateway  238.530s；RC=0；0 FAIL / 0 panic / 0 DATA RACE
→ 工作树 0 变更
```
日志：`gateway_full_test.log`（与本文件同目录）。单轮耗时与 §0.3 基线 240.222s 相当。

---

## 非阻断观察（不属 8 项判据，交主控/所有者裁定）

- `git diff HEAD^ HEAD` 除 §5.3 字面允许写的四新文件 + `parallel.go` + `*_test.go` 外，还改了 `internal/gateway/delivery_loop.go`（:36/:55/:179-183 注入预算与块级转换）与 `internal/gateway/temp_area.go`（:112/:123/:155 等接入 FSM 与代际标记）。两处均为 §3.8/§3.9 所要求的段状态机/预算「接线」落到 P2-A 已建文件，属功能必要而非独立新功能，且未触碰任何受保护文件；但字面超出 §5.3「允许写」清单，建议由主控判断是否需在后续轮次以 R0.x 明示补充该文件所有权，不构成功能性缺陷、不判 CHANGES_REQUIRED。
- `temp_area.go:112` 代际标记 instance 字段写死 `"p2a"` 而非真实实例 nonce；孤儿回收仅按 genID（已含实例 nonce）+ active 集合判定，语义不受影响，T16 通过。属沿用 P2-A 标记格式的残留，非本子门判据。

## 证据文件

- `p2b_named_tests.log`（12 项具名测试 -v 实跑）
- `gateway_full_test.log`（独立全量 gateway 实跑）
- 均位于 `/opt/data/cache/scratch/ml-3.5.36/3.5.37-work/stage-evidence/p2b/`
