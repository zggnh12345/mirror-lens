# P3 实施与证据汇总（3.5.37）

- 仓库：`/opt/data/cache/scratch/ml-3.5.36/repo`，分支 `feat/3.5.37-parallel-handover`
- 基线：`fb25614fcc21b2d0c8a5a06c8cbe3cf1e2bd8f9f`（worktree `/opt/data/cache/scratch/ml-3.5.36/p3-baseline`）
- 任务书：`docs/3.5.37-unattended-delivery-taskbook.md` R0.2，SHA-256 `0e270edcbe44de88eba4d859a1b29f6ce46fc2501dcbe0bc55fec7e351e19874`（**未变**）
- 提交（两步，独立可回滚）：
  1. `fa71e7c` — `fix(3.5.37): P3 接入无停顿交接`
  2. `13c928f` — `fix(3.5.37): P3 删除并行让行谓词`

## 1. Owner 触发路径证据

- `internal/gateway/parallel.go:563-634`：开关开时创建并行模式 `handoverController`（`EnableParallelMode()`），观测输入为交付循环 `stored` 前沿，探测线由 `g.startHandover` 提供（A1 资格：Preferred + RangeCap==1 + `validateHandoverResponse` 206/Content-Range/Docker-Content-Digest + `hoMaxOverlap` + `speedOK` 两套门槛数值不变）。
- `internal/gateway/parallel.go:758-766`：每交付一个 Owner 块追加 `overlapRing`、喂 `streamWatch`（仅 Owner 流量），`!frontierPrefetched(...)` 时调用 `MaybeStart()` / `TryComplete()`。`frontierPrefetched`（`parallel.go:53`）阻止已完整预取前沿凭历史速度触发（T06）；`streamWatch.slowMeasured` + `handoverProgressAllowed` 沿用 `watch.go:135-175` 原门槛。
- `internal/gateway/handover_controller.go:313`：`MaybeStart()` 一次性门闩 `hoTried`，`NORMAL → HANDOVER_PREPARE`，并递增 `p3Observability.Probes`。
- 端到端观测（`TestP3SwitchOnPrefetchHitObservable`）：`P3 前沿判慢发起探测 offset=325632 source=slow-owner` → `后台交接接管 source=fast-candidate offset=393216 lead=4076934` → `并行填充完成 ... 9437184 字节`；`probes=1 commits=1`，正文逐字节一致、整份 SHA 缓存发布。

## 2. FREEZE / DRAIN / COMMIT 接线

- `handover_controller.go:342` `TryComplete()`：仅 `HANDOVER_PREPARE` 可进入（T04 不重入）；检查 `ReadyFor` / `speedOK` / 前沿与恢复视图一致后进入 `HANDOVER_FREEZE`（`:374`），设 `admissionClosed` 与 `freezeAt`, `ho.Activate(handoverOffset)` 在 FREEZE 临界区内取得缓冲所有权。
- `parallel.go:617-628` `hoCtrl.drain`：FREEZE 侧调用 `admission.freeze(gen.ID())`（P2-B `ACTIVE→CLOSING` 线性化点）、`cancel()` 取消全部旧代 Worker、关闭旧 Owner `ownerDone`，进入 `HANDOVER_DRAIN`。
- `handover_controller.go:531` `parDrain`：真实屏障 = `admission.awaitDrain` 活跃写归零 + `<-workersDone`（旧代 Worker 全退）+ `<-oldDone`；超时谓词起点 `freezeAt`、30s 生产默认，超时仅进 `QUARANTINED`，不提前 COMMIT。
- `handover_controller.go:400` `HANDOVER_COMMIT`（线性化点）：固定前沿、`win.restart(handoverOffset)`、`sw.afterSwitch()`、`UpdateRecoveryMeta`、接管 `pendingHO` 与 `ho.Chunks()`，注册新代 reader，进入 `NEW_GENERATION`（`:426`），递增 `p3Observability.Commits`。
- `parallel.go:765-805`：屏障后清理旧代 `admission.retire()` / `area.cleanup()` / `retireGeneration`，`parNewGeneration`（`parallel.go:120`）建立独立 generation ID、独立 tempArea、独立 writeAdmission/tempBudget，前沿不回退；`hoSW.resetForOwnerPromotion()`（`watch.go:222`）自晋升起重建样本；`parConsumeHandover`（`parallel.go:72`）经 `bufferOwner` 的 `COORDINATOR_RESERVED → DIRECT_DELIVERY` 单步裁定把 Probe 缓冲和候选正文直供交付循环，禁双做/双计量。
- 失败语义：探测失败回 `NORMAL`；候选正文失败（T11）调用 `parRebuildFromFrontier`（`parallel.go:146`）从当前前沿新建 generation、专用 Owner Range 接续、后方段重派；重建失败走原并行 `abort()`（短响应、不发布缓存）。摘要接管/fail-closed 抽为 `p3AppendFailureHashTakeover`（`stream.go:62`）保持原语义（T12/T13）。

## 3. 删谓词 grep（零命中）

```
grep -rn "seamlessHandoverCandidate" internal/gateway/  →  ZERO_HITS (exit 1)
```
删除内容：`parallel.go` 的 `seamlessHandoverCandidate` 函数定义与 `tryParallel` 入口让行 `if g.seamlessHandoverCandidate(r, plan) { return false }`，以及过时测试 `seamless_parallel_test.go`（仅符合并独立回滚于 `13c928f`）。任务书与历史证据文档未改。

## 4. 具名测试对照表（任务书 §7.2 冻结名）

| ID | 测试名 | 结果 | 落点 |
| --- | --- | --- | --- |
| T01 | `TestShortWriteClientKeepsDataFrontier` | PASS | `p3_named_test.go`（三游标 + 后端数据保留） |
| T02 | `TestAppendFailureHashTakeoverOrFailClosed`（父用例，子分支 takeover/failclosed） | PASS | `p3_named_test.go`（依赖 T12+T13） |
| T04 | `TestFreezeSingleHandoverWinner` | PASS | `p3_named_test.go`（`hoTried` 门闩 + `TryComplete` 不重入） |
| T06 | `TestPrefetchedFrontierCannotTriggerByHistory` | PASS | `p3_named_test.go` + `frontierPrefetched` |
| T07 | `TestProbeSuccessDrainTimeoutNoEarlyCommit` | PASS | `handover_controller_test.go`（P1-b 已有，回归） |
| T08 | `TestWholeDigestFailureDropsCacheAndRecovery` | PASS | `p3_named_test.go` |
| T03/T15 回归 | `TestLateOldWorkerWriteCannotPolluteNewGen` / `TestOwnerPromotionWindowsBufferOwnership` | PASS | `p2b_named_test.go`（已有回归，T08/T15 归属见任务书表） |
| T11 | `TestCandidateBodyFailureAfterDrainBuildsNewGen` | PASS | `p3_named_test.go`（策略 B 专用 Owner + 后方重派） |
| T12 | `TestRecoveryAppendFailureHashTakeoverSemantics` | PASS | `p3_named_test.go`（`b[rec.have-before:]` 偏移断言） |
| T13 | `TestRecoveryAppendFailureHashUnavailableFailClosed` | PASS | `p3_named_test.go` |
| T17 | `TestOwnerPromotionAtFrontierBoundary` | PASS | `p3_named_test.go`（样本自晋升起重建，无历史冒充） |

实测命令：`go test ./internal/gateway -run '^(...13 项...)$' -count=1 -v` → 全 PASS（2.106s）。

## 5. §8.4 开关关等价性预核（基线 fb25614 vs 候选 13c928f）

同 fixture（`parFixture` 9 MiB、2 源 4 并发、Range 延迟 20ms、开关关）、同 `p3_equiv_test.go`，逐项 JSON 证据：`equivalence-baseline.json` / `equivalence-candidate-final.json`（另存 3 轮重复 `equiv-*-1/2/3.json`）。八项全部 **PASS**：

| # | 等价项 | 基线 | 候选 | 判定 |
| --- | --- | --- | --- | --- |
| 1 | Worker 数 | peak=4, residual=18 | peak=4, residual=18 | PASS |
| 2 | 任务分配（段→源映射，按段序归一化） | 7 项 Range 序列相同 | 同左 | PASS |
| 3 | 错误分类（正文/5xx 回退） | body=true, 5xx=failover_ok | 同左 | PASS |
| 4 | 资源回收（2s 后 goroutine/FD 增量） | delta=(18,12) | delta=(18,12) | PASS |
| 5 | 缓存命中与发布语义 | hit=true, verified=true, sha=5442…9294, size=9437184, blob_ok=true | 同左 | PASS |
| 6 | Range 响应（status/CL/Accept-Ranges/CR/X-ML-*） | 200/9437184/bytes/空/MISS/5 段 2 源 4 并发 | 同左 | PASS |
| 7 | 失败/断连语义（failWriter） | taken=true, published=false | 同左 | PASS |
| 8 | 恢复进度一致（代理口径） | partial_exists=false, published_size=9437184 | 同左 | PASS |

口径说明：并行路径无 Recovery Session（按 §3.8 双资格三分，Recovery 合格走单流），第 8 项以 `.part` 清理与已发布前缀长度作为等价代理；其余 7 项按 §8.4 表采集。

## 6. 开关开预取命中可观测证据

- `p3Observability.Probes` / `.Commits` / `.Rebuild`（`handover_controller.go:220`）与日志 `P3 前沿判慢发起探测` / `后台交接接管`。
- `TestP3SwitchOnPrefetchHitObservable` 实测：`probes=1 commits=1`（非零，未退化纯单流），完整正文 9437184 字节逐字节一致，整份已验证缓存发布。

## 7. 门禁与已知问题

- 两次提交前均执行：`gofmt -l .`（空）、`go vet ./...`（RC=0）、`go build ./...`（RC=0）、`go test ./internal/gateway -count=1`（提交 1：242.655s RC=0；提交 2：244.800s RC=0）。日志：`gateway-full-test.log`、`gateway-full-test-commit2.log`。
- 已知既有抖动：在 `e2464b5`（P2-B，未含 P3）与候选上均复现 `TestParallelDynamicBalancing` 的间歇性 90s 无进展/预算等待（6 次重复中基线 3/6 FAIL、候选 1/6 FAIL），属 P2-A/B 既有调度抖动，非 P3 引入；最终提交两次全量门禁均一次通过。
