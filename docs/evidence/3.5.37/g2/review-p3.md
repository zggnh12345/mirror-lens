# P3 只读独立审查报告（3.5.37，重派）

- 仓库：`/opt/data/cache/scratch/ml-3.5.36/repo`，HEAD `13c928f`（P3 两步提交 `fa71e7c` + `13c928f`），工作区干净（`git status --short` 空）。
- 审查方式：只读（未改仓库任何文件、未建 worktree 于仓库内；对照树用 `git archive e2464b5` 解至 scratch）。
- 任务书：`docs/3.5.37-unattended-delivery-taskbook.md`，SHA-256 `0e270edcbe44de88eba4d859a1b29f6ce46fc2501dcbe0bc55fec7e351e19874`（与冻结值一致）。
- 结论：**PASS**（八项逐条核实通过；`TestParallelDynamicBalancing` 间歇 90s 抖动判定为 P2-A/B 既有抖动，**非 P3 回归**，详见 §9）。

---

## 1. Owner-only 触发链（§5.4 / §3.2 / §3.7）

调用链 grep 逐跳核实：

| 跳 | 位置 | 证据 |
|---|---|---|
| 1 | `internal/gateway/parallel.go:582` | `if g.zeroStallHandover {` 才构造 `hoCtrl`；`hoSW = newStreamWatch(g.par)`；`hoCtrl = newHandoverController(...)`（`:615`）与 `hoCtrl.EnableParallelMode()`（`:616`） |
| 2 | `internal/gateway/parallel.go:745-746` | `for got < firstLen` 循环读 `resp0.Body`（第 0 段 Frontier Owner 交付块），`loop.submitOwnerBlock(buf[:nr], got)` |
| 3 | `internal/gateway/parallel.go:759-765` | 仅在该 Owner 循环内：`hoCtrl.AppendRing(...)`、`hoSW.add(int64(nr))`（只喂 Owner 流量）、`if !frontierPrefetched(loop, area, chunk)` → `hoCtrl.MaybeStart()` → `if hoCtrl.TryComplete()` |
| 4 | `internal/gateway/handover_controller.go:313-338` | `MaybeStart()`：`!c.gw.zeroStallHandover \|\| c.hoTried \|\| c.ho != nil \|\| !c.blobHandoverEligible() \|\| c.obs.Exhausted()` 拒入；再经 `c.sw.slowMeasured()` + `c.sw.handoverProgressAllowed(c.obs.Sent(), c.total)`；一次性门闩 `c.hoTried = true`；`c.state = hoStatePrepare`；`c.cmds.StartProbe(...)` → `g.startHandover`（`parallel.go:606-612`） |
| 5 | `internal/gateway/handover_controller.go:342-432` | `TryComplete()` 仅 `state == hoStatePrepare` 可进入，完成 FREEZE→DRAIN→COMMIT |

- 全仓 `grep -rn "MaybeStart\|TryComplete\|hoCtrl" internal/gateway/*.go | grep -v "_test.go"`：并行路径中 `hoCtrl.MaybeStart()` **仅** `parallel.go:764` 一处，`hoCtrl.TryComplete()` **仅** `parallel.go:765` 一处；其余命中均在单流 `stream.go` 主循环（P1-b 既有），不是 P3 并行交接入口。
- 观测侧 `obs.sent` 取 `loop.frontiers()`（`parallel.go:586`，即 `stored` 前沿），`frontierPrefetched`（`parallel.go:53`）阻止已完整预取前沿凭历史速度触发（T06）。
- 端到端实跑 `TestP3SwitchOnPrefetchHitObservable`：`P3 前沿判慢发起探测 offset=327680 source=slow-owner` → `后台交接接管 source=fast-candidate offset=393216 lead=4067031` → `probes=1 commits=1`，正文逐字节一致、整份 SHA 缓存发布（PASS，1.91s）。候选历史速度/预取段流量不参与触发。

## 2. A1 资格谓词与门槛数值未改（§3.2）

- `git diff fb25614..13c928f -- internal/gateway/handover.go`：**空**（A1/候选资格、阈值定义文件零改动）。
- `git diff 3f47d56..13c928f -- internal/gateway/watch.go`：仅 `+14` 行，新增 `resetForOwnerPromotion()`（`watch.go:222-235`），只清 `samples/winBytes/blocked` 并重设 `winStart/lastAt`，**不读写任何门槛数值**。`slowMeasured`（`:135-141`）、`handoverProgressAllowed`（`:167-175`）、`switchAllowed`（`:144`）均未改。
- 冻结门槛常量保持：`handover.go:34` `hoLeadBytes=512KiB`、`:35` `hoMinSpeedSample=512KiB`、`:38` `hoFloorBps=1MiB/s`、`:40` `hoMaxOverlap=3MiB`；`speedOK` 的 `max(baseBps, currentBps*1.2)`（`handover.go:339-345`）、`validateHandoverResponse` 206/Content-Range、`validateBlobDigest` Docker-Content-Digest、`handover.go:324,351` overlap 上限、`stream.go:1318` 原样沿用；`handover_controller.go:352,367` 分别调用 `hoMaxOverlap` 与 `ReadyFor`。
- 唯一谓词差异（必要且契约允许）：`handover_controller.go:297-308` 的 `parMode` 分支把单流专属的 `e.Have == 0` 改为 `e.Have > 0`（并行路径无 Recovery Session，前沿即 `stored` 游标），其余条件 `BlobIntegrity && RecoveryHealthy && Cacheable && ResourceBlob && Have<total && !lowDisk && MethodGet && RangeHeader==""` 全部保留；非 parMode 分支逐字保持单流 A1 谓词。

## 3. 新旧代临时区隔离 / FREEZE / COMMIT 前真实屏障（§3.2 / §3.3 / §3.4）

- `parDrain` / `admission.freeze` grep 命中与接线：
  - `handover_controller.go:374-376`：`c.state = hoStateFreeze`、`c.admissionClosed.Store(true)`、`c.freezeAt = c.clockNow()`；`:377` `c.ho.Activate(handoverOffset)` 在 FREEZE 临界区内取得缓冲所有权，失败则回 `NORMAL`（`:378-383`）。
  - `handover_controller.go:385-396`：`invalidateCurrentGen()` → `c.state = hoStateDrain` → `drain(oldGen)`；返回 false 不 COMMIT（超时只进 `QUARANTINED`）。
  - `parallel.go:617-626`：`hoCtrl.drain` 调用 `admission.freeze(gen.ID())`（`ACTIVE→CLOSING` 线性化点，`write_admission.go:94-105`）、`cancel()` 取消旧代全部 Worker、`close(ownerDone)`，然后 `return hoCtrl.parDrain(workersDone, oldGen.done, admission, gen.ID())`。
  - `handover_controller.go:531-582` `parDrain`：真实屏障 = `adm.awaitDrain(genID)`（`activeWrites==0`，`write_admission.go:107-140`）+ `c.writes()==0` + `<-workersDone`（`parallel.go:740` `go func(){ wg.Wait(); close(workersDone) }()`）+ `<-oldDone`；超时谓词 `now.Sub(c.freezeAt) > timeout` 且写/通道未归零 → `hoStateQuarantined`，绝不提前 COMMIT；等待期间不持锁。
  - `handover_controller.go:398-431` `HANDOVER_COMMIT`：固定前沿、`win.restart(handoverOffset)`、`sw.afterSwitch()`、`UpdateRecoveryMeta`、接管 `pendingHO` 与 `ho.Chunks()`，进入 `NEW_GENERATION`。
- 临时区隔离：屏障返回 true 后 `parallel.go:770-781` 才 `admission.retire()` / `area.cleanup()` / `globalGenerationManager.retireGeneration(gen.ID())`，再 `g.parNewGeneration(...)`（`parallel.go:85` 起：新 `globalGenerationManager.newGeneration()`、新 `newTempArea`、新 `newWriteAdmission`、新 `newTempBudget`、新 `newDeliveryLoop`，`loop.stored = frontier` 前沿不回退）；`temp_area.go:96-118` 断言临时区与 `partial` / `blob-recovery-v1` 物理分离；`watch.go:222` `resetForOwnerPromotion()` 在 `parallel.go:783` 接线实现样本自晋升起重建；`parallel.go:785-790` `parConsumeHandover` 经 `bufferOwner` 单步裁定 `DIRECT_DELIVERY`，禁双做/双计量。

## 4. `seamlessHandoverCandidate` 删除与独立回滚（§5.4）

- `grep -rn "seamlessHandoverCandidate" internal/gateway/` → **ZERO_HITS**（exit 1）。
- `git show --stat 13c928f`：仅 2 文件、79 行纯删除——`internal/gateway/parallel.go | 16 --------`（函数定义 + `tryParallel` 入口让行 `if g.seamlessHandoverCandidate(r, plan) { return false }`）、`internal/gateway/seamless_parallel_test.go | 63 --------`（过时测试）。无其他改动，`git revert 13c928f` 可独立回滚且不影响 P3 控制器接线。

## 5. 具名测试存在性、断言非空与实跑（§7.2 / §5.4）

逐个 `grep ^func Test` + 阅读 `p3_named_test.go` / `handover_controller_test.go` 断言：

| ID | 测试名 | 位置 | 非空断言摘录 | 实跑 |
|---|---|---|---|---|
| T01 | `TestShortWriteClientKeepsDataFrontier` | `p3_named_test.go:59` | 短写失败、磁盘 `.part` 长度 ≥ `dataFrontier`、`delivered <= stored && stored == rec.have` | PASS |
| T02 | `TestAppendFailureHashTakeoverOrFailClosed` | `p3_named_test.go:145` | 两个子测试 `takeover` / `failclosed` 分别调用 T12/T13 | PASS |
| T04 | `TestFreezeSingleHandoverWinner` | `p3_named_test.go:167` | 5 次 `MaybeStart` 后 `ProbesStarted==1`；5 次 `TryComplete` 仅首次成功，`Commits==1`，`state==NEW_GENERATION` | PASS |
| T06 | `TestPrefetchedFrontierCannotTriggerByHistory` | `p3_named_test.go:203` | 完整预取段识别 + 1GiB/s 历史速度不得反推可触发 | PASS |
| T07 | `TestProbeSuccessDrainTimeoutNoEarlyCommit` | `handover_controller_test.go:259` | fake clock 越 50ms 阈值：`TryComplete()==false`、`QUARANTINED`、target 未切换、无新代/pending、`freezeAt` 固定 | PASS |
| T08 | `TestWholeDigestFailureDropsCacheAndRecovery` | `p3_named_test.go:243` | `cs.Has(sha)==false` 且 `st.CacheGet==nil` | PASS |
| T11 | `TestCandidateBodyFailureAfterDrainBuildsNewGen` | `p3_named_test.go:265` | 策略 B 从 `frontier=chunk+123` 重建，`stored==len(body)`、`.part` 逐字节等于 `body` | PASS |
| T12 | `TestRecoveryAppendFailureHashTakeoverSemantics` | `p3_named_test.go:91` | `p3AppendFailureHashTakeover` 补写 `b[rec.have-before:]` 且最终 SHA 正确 | PASS |
| T13 | `TestRecoveryAppendFailureHashUnavailableFailClosed` | `p3_named_test.go:130` | 快照失败/反序列化失败 fail-closed；合法偏移只补 `c` | PASS |
| T17 | `TestOwnerPromotionAtFrontierBoundary` | `p3_named_test.go:306` | `Promotions==1`、`win.base==frontier`、`resetForOwnerPromotion` 清空历史样本 | PASS |

实跑：`go test ./internal/gateway -run '^(<上述10项>)$' -count=1 -v` → 10/10 PASS（0.201s），日志 `review-named-tests.log`。十项均在 `3f47d56..13c928f` 中新增/保留，非同名冒充。

## 6. §8.4 开关关等价性预核可复核（基线 `fb25614` vs 候选 `13c928f`）

- 复核方式：在 `p3-baseline`（`fb25614`，已放同口径 `p3_equiv_test.go`）与候选树分别独立实跑 `P3_EQUIV_OUT=... go test ./internal/gateway -run '^TestP3SwitchOffEquivalence$' -count=1 -v`。
- 结果：基线 4.405s PASS、候选 4.879s PASS；新落 `review-equiv-baseline.json` 与 `review-equiv-candidate.json` 与归档 `equivalence-baseline-final.json` / `equivalence-candidate-final.json` **逐字节相同**；全部 10 份 `equiv-*.json` / `equivalence-*.json` SHA 均为 `c7f3d159...719294`。
- 八项字段一致：①workers peak=4 residual=18；②allocation 7 项 Range 序列相同；③errors `body=true, 5xx=failover_ok`；④resources `goroutines_delta=18, fd_delta=12`；⑤publish `hit=true, verified=true, sha=5442747d...719294, size=9437184, blob_ok=true`；⑥range `200/9437184/bytes/""/MISS/5 段 2 源 4 并发`；⑦abort `taken=true, published=false`；⑧recovery `partial_exists=false, published_size=9437184`（§3.8 双资格三分下并行路径无 Recovery Session，按 §8.4 代理口径）。
- 口径说明与实施报告一致；`p3_equiv_test.go:47,79,91` 显式 `zeroStallHandover=false`，`parallel.go:582,739` 开关关时不启动 P3 控制器与额外等待协程，调度行为与基线一致。

## 7. cache / config / Schema / 任务书 SHA 未变（§5.4 允许写范围）

- `git diff --name-only 3f47d56..13c928f`：19 文件**全部**在 `internal/gateway/`，P1/P2/P3 开发线内 `internal/cache/`、`internal/config/`、`internal/store/schema/`、任务书零改动。
- `git diff --name-only fb25614..13c928f -- internal/config internal/store internal/cache`：仅 `internal/cache/gc.go` 与 `internal/cache/gc_diskusage_test.go`，属 P1-a（`3f47d56` 已提交，DiskUsage 完整性修复，任务书 §5.1 明确允许）；P3 两提交未触碰。
- 任务书 SHA 在 `3f47d56`、`e2464b5`、`fa71e7c`、`13c928f` 四个提交中均为 `0e270edcbe44de88eba4d859a1b29f6ce46fc2501dcbe0bc55fec7e351e19874`，与冻结值一致。

## 8. 独立实跑全量门禁

- `go test ./internal/gateway -count=1`（`GO=/opt/data/cache/scratch/toolchain/go/bin/go`，`GOPATH=/opt/data/cache/scratch/g0-gopath`，`GOCACHE=/opt/data/cache/scratch/g0-gocache`，`TMPDIR=/tmp`，`GOTOOLCHAIN=local`，`GOFLAGS=-buildvcs=false`）：**ok 244.650s，RC=0**（`review-full-test.log`）。
- `TestP3SwitchOnPrefetchHitObservable`：PASS，1.91s，`probes=1 commits=1`，未退化纯单流。

## 9. `TestParallelDynamicBalancing` 90s 抖动：既有抖动，非 P3 回归

独立复跑 `-count=6 -v`（同机同工具链串行，日志 `review-jitter-candidate.log` / `review-jitter-e2464b5.log`）：

| 树 | P3 代码 | 6 次结果 | 失败签名 |
|---|---|---|---|
| `e2464b5`（P2-B，scratch `git archive` 副本，不含 P3） | 无 | **4/6 FAIL**（100.09–100.15s） | `并行填充：90s 无进展，取消上游并清理半截文件` + `并行预取预算耗尽或磁盘统计不可用，停新预取` → `parallel_test.go:848` 内容不等 |
| `13c928f`（候选） | 有 | **1/6 FAIL**（100.11s），5/6 PASS | 同上，逐字一致 |

判定依据：
1. 失败在**不含 P3** 的 `e2464b5` 上复现率更高（4/6 vs 1/6），故不是 P3 引入；与实施报告登记的基线 3/6、候选 1/6 同量级，属同一类间歇性抖动。
2. 该测试 `parallel_test.go:811` 用 `parFixture`（`parallel_test.go:128-155`），未设置 `zeroStallHandover`（默认 false），因此 P3 的全部接线（`parallel.go:582,739` 的 `if g.zeroStallHandover`）在该测试中**完全未执行**；触发的 90s 看门狗位于 `parallel.go:472-489`（`lastOut` 超过 90s 无进展），P2-B 引入的 `errBudgetExhausted` 在 `parallel.go:700,717` 预留/准入失败后经 `parallel.go:840` 报出，均早于 P3。
3. `git diff e2464b5..13c928f` 对该 90s 看门狗及 `parallel_test.go` 零改动；`TestParallelDynamicBalancing` 在 `parallel_test.go:811` 未改，P3 只新增 `p3_*` 文件与开关保护分支。
4. 候选全量 `go test ./internal/gateway -count=1` 一次通过（244.650s），与实施报告两次提交前全量门禁记录一致。

建议：作为 P2-A/B 既有调度/预算抖动的独立遗留问题登记（不阻断 P3 子门）；后续在 P4/G4/G5 阶段单独定位 `tempBudget.reserveWait` 与 90s 看门狗的交互。

---

## 10. 审查结论

**PASS**。P3 八项逐条核实通过，具名测试与全量门禁实跑绿，§8.4 八项等价性基线/候选独立复现逐字节一致，删除 `seamlessHandoverCandidate` 的 `13c928f` 为纯删除独立可回滚；`TestParallelDynamicBalancing` 90s 抖动经对照复跑确认为 P2-A/B 既有抖动，不构成 P3 回归。

证据文件（均位于 `3.5.37-work/stage-evidence/p3/`）：`review-p3.md`、`review-named-tests.log`、`review-equiv-baseline.json`、`review-equiv-candidate.json`、`review-full-test.log`、`review-jitter-candidate.log`、`review-jitter-e2464b5.log`。
