# P1-b 整改只读复核报告（review-fix）

复核对象: 整改提交 `55da3c4e48fc52828d6f1a730ce639d785ddfbee`（`fix(3.5.37): P1-b 整改线性化屏障与 probe 解耦`），父提交 `980890c`（P1-b 原提交），基线 `3f47d56`（P1-a）。
冻结契约: `docs/3.5.37-unattended-delivery-taskbook.md` §5.1（252-257）、§3.2（134-145）、§3.3-3.4（147-156）、§1.1（72-74）、§7.2 T07（324）。
对照报告: `/opt/data/cache/scratch/ml-3.5.36/3.5.37-work/stage-evidence/p1b/review-p1b.md`。
方法: 独立只读实测（`git diff/show`、`grep`、`nl -ba`、实跑 `go test -count=1`），不信实施自述；HEAD 从 `980890c` 等到 `55da3c4` 后才开始复核，复核前后 `git status --short` 均为空，未改仓库。

## 结论: CHANGES_REQUIRED

P1-1（probe 解耦）、P1-3（句柄归位）、两套门槛数值、gateway 全包测试均关闭/通过；**P1-4 未关闭**：真实 `<-oldGen.done` 等待与超时进 `QUARANTINED` 的代码只存在于测试注入端口，生产默认 DRAIN 仍是不等待旧代退出的同步边界谓词，形成「两定义并存」，与冻结契约 §1.1/§3.2/§3.3/§3.4 直接冲突。两项 P2 观察均未关闭。

---

## 逐项复核

### ① P1-1（控制器禁止字段 / probe 解耦）—— 关闭（PASS）

- `grep -n '\*handoverProbe\|\*http\.ResponseWriter\|\*cache\.RecoverySession\|\*os\.File' internal/gateway/handover_controller.go` 无命中；宽泛 `handoverProbe` 命中仅为接口名 `handoverProbeLine` 与注释声明（`:13-14, :101, :118, :121, :150, :154, :171`）。
- 结构体字段 `ho handoverProbeLine`（`handover_controller.go:171`）、`up <-chan upChunk`（`:174`）、`readerGen.done <-chan struct{}`（`:39`）；具体 `*handoverProbe` 句柄仅出现在接线侧适配器 `streamHandoverProbeLine`（`stream.go:31-60`）与 `startProbe` 包装（`stream.go:1144-1150`）。
- 控制器与 probe 的全部交互收敛为 `handoverProbeLine`（`handover_controller.go:121-131`：`ReadyFor/Activate/Abandon/StopAndWait/AppendRing/ReleaseLease` + 继承只读 `handoverEvents`）；`c.events = h`（`:265`）使事件线承载真实状态（`ProbeOffset/State/Ready/Chunks/Target/Body/Cancel/Done/BufferEnd`，`:105-113`），`TryComplete` 全程经接口访问（`:277, :281, :292, :302, :326, :340-345`），不再绕过事件线直写具体 worker。
- 判定: P1-1 关闭。

### ② P1-4（线性化点、DRAIN 等待、超时 QUARANTINED、activate 次序）—— 未关闭（CHANGES_REQUIRED）

**已改善**: `c.ho.Activate(handoverOffset)` 已移至 `FREEZE` 之后（`handover_controller.go:299-302`：先置 `state=hoStateFreeze`、`admissionClosed=true`、`freezeAt=clockNow()`，再 `Activate`；失败回滚 `state=hoStateNormal` 于 `:305-307`）。`drainWaitForGenDone`（`:385-424`）确实实现了显式 `<-oldGen.done` + `activeWrites==0` 等待与 `now−freezeAt > drainTimeout` 超时置 `hoStateQuarantined`（`:409, :413`），`drainTimeoutDefault=30s`（`:54`）、`freezeAt`、`now`/`onDrainWait` 注入齐备。

**阻断缺陷**: 该真实屏障没有接入生产路径。
- `newHandoverController` 硬编码 `c.drain = c.drainAtSyncBoundary`（`handover_controller.go:213`），`TryComplete` 在 `c.drain == nil` 时也回退到 `c.drainAtSyncBoundary`（`:314-318`）。
- `drainAtSyncBoundary`（`:371-379`）对 `oldGen.done` 只做非阻塞 `select { case <-oldGen.done: default: }`（`:373-376`），**绝不等待旧代 reader goroutine 退出**，也**不会触发 QUARANTINED**；`activeWrites` 在生产恒为 `func() int { return 0 }`（`:210`）。
- 全仓唯一 `c.drain = c.drainWaitForGenDone` 在 `handover_controller_test.go:303`（T07 用例内）。即生产走「基线不等待」定义、测试走「§3.2 真实屏障」定义，正是 `review-p1b.md` §③ 与冻结任务书 §1.1:72「P1 显式裁定对齐计划定义，禁止两定义并存」所禁止的双定义。
- `admissionClosed`（`:196`，写于 `:300`/`:305`）全仓无任何读取；`freezeAt`（`:301`）仅在测试注入的 DRAIN 路径被消费。FREEZE 关准入在生产仍无实际门控，COMMIT 时刻旧代 reader 未确认退出，违反 §3.2:141-142、§3.3:149-151、§3.4:155。
- `980890c..55da3c4` 仅改 3 个 gateway 文件，任务书未作 R0.x 修订豁免，不能以注释替代屏障。且 `handover_controller.go:370` 注释所称「§5.5 第 5 步 / §8.3『接管路径不等待旧 reader 退出』」在冻结任务书中不存在（§5.5 为「P4：版本常量单独提交」:277，§8.3 为「TTFB 三指标」:383），属于自证注释。

**最小整改**: 生产构造使用真实 `<-oldGen.done` + `activeWrites==0` 屏障及 `freezeAt + 30s` 超时进 `QUARANTINED`（不 COMMIT、不注册新代），并让 `activeWrites` 反映真实准入；或另起任务书修订明确改写 §3.2/§3.3/T07 判据。删去失实契约引用。

### ③ P1-3（`currentBody`/`currentStop` 归控制器）—— 关闭（PASS）

- `handover_controller.go:185-186` 新增 `currentBody io.ReadCloser` / `currentStop chan struct{}`；`:444-454` `closeFallbackReader` 关闭并置 nil；`:489-503` `PrepareReader` 先 `invalidateCurrentGen()` + `closeFallbackReader()`，在 `register=false` 时接管 `body/stop`（`:501-502`）；`:467` `CloseAllReaderGens` 亦调用 `closeFallbackReader()`。
- `stream.go:966-968` 仅保留注释，`restartReader`（`:1342-1344`）不再声明或关闭这两个闭包变量；全仓无其他闭包持有。

### ④ 两套门槛数值未变 —— PASS

- `git diff 3f47d56..55da3c4 -- internal/gateway/handover.go internal/gateway/watch.go` 输出 0 行（与 `980890c` 前完全一致）。
- 控制器 `c.ho.ReadyFor(handoverOffset, curKB*1024)`（`handover_controller.go:292`）经 `streamHandoverProbeLine.ReadyFor` → `v.h.readyFor(v.h.ring, off, bps)`（`stream.go:51-53`）调用原 `readyFor→speedOK`（`max(baseBps, currentBps*1.2)` + `hoMinSpeedSample`）；worker 侧 `ready` 只用 `baseBps`（`handover.go:550`）、候选历史样本门槛（`handover.go:408`）、`hoMaxOverlap` 检查（`handover_controller.go:277`）均未改。

### ⑤ gateway 全包 `-count=1` —— PASS（独立实跑）

`PATH=/opt/data/cache/scratch/toolchain/go/bin:$PATH TMPDIR=/tmp GOTOOLCHAIN=local GOFLAGS=-buildvcs=false go test ./internal/gateway -count=1` @ HEAD `55da3c4`：

```
ok  github.com/zggnh12345/mirror-lens/internal/gateway  235.581s
RC=0
```

（日志: `/opt/data/cache/scratch/ml-3.5.36/3.5.37-work/stage-evidence/p1b/review-fix-gateway-test.log`；审查实测，未采用实施线 `fix-gateway-test.log`。全包绿不证明 ② 的契约合规，T07 用例仅覆盖测试注入端口。）

## 两观察状态

| 观察 | 状态 | 证据 |
|---|---|---|
| 观察-1 `sent` 写所有权留主循环，仅 `obs.Sent()` 只读承载 | 未关闭（P2，非阻断） | `handover_controller.go:81,142`；`stream.go:1046,1087,1214` 写 `sent` |
| 观察-2 六态为字符串标签、无转移校验 | 未关闭（P2，非阻断） | `handover_controller.go:182` `state string`，`:261,299,306,313,325,348,409,413` 直接赋值，无转移校验；`admissionClosed` 只写不读 |

## 发现汇总

| 编号 | 级别 | 结论 | 证据 |
|---|---|---|---|
| P1-1 | — | 关闭 | `handover_controller.go:171,121-131,105-113`；`stream.go:31-60,1144-1150` |
| P1-3 | — | 关闭 | `handover_controller.go:185-186,444-454,467,489-503`；`stream.go:966-968,1342-1344` |
| P1-4 | P1 阻断 | **未关闭** | `handover_controller.go:213,299-302,314-318,371-379,385-424,370`；`handover_controller_test.go:303`；契约 `taskbook.md:72,141-142,149-151,155` |
| 观察-1 / 观察-2 | P2 | 未关闭 | 见上表 |

P0: 0；P1 阻断: 1（P1-4）；全包测试绿、门槛无漂移、diff 未越界（`980890c..55da3c4` 仅 3 个 gateway 文件）。

（报告完。审查基线 `980890c` → 整改 `55da3c4`；全程只读，未改仓库。）
