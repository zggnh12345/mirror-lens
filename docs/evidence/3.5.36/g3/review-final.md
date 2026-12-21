# G3 最终独立复核报告 —— 候选 bcdd523（G3-D/E 两项新 P1 关闭验证）

- 角色：Mirror Lens 3.5.36 G3 最终独立复核人（未参与实施，只读；未改 repo、未提交）。
- 候选 commit：`bcdd5234b99245d5202c78a7e7925cf8697fb3a5`（`fix(gateway): 关闭 G3-D/E 两项新 P1`）。
- 复核期间 HEAD 漂移记录：开始时 HEAD=`bcdd523`、工作树仅 ` M docs/evidence/3.5.36/g4/test.log`；收尾时 HEAD 前进到 `0e6b774`（`test(g4): 归档 G3-D/E 修复后全量 test/race 日志`）。`git diff bcdd523..HEAD --stat` 仅含 `g4/{test,race}.log` 两文件，**无任何 `.go` 改动**——本报告的代码结论对 `bcdd523` 与 `0e6b774` 同样成立。
- 前轮报告：`docs/evidence/3.5.36/g3/review-d.md`（CHANGES_REQUIRED，D2 租约部分未闭）、`review-e.md`（CHANGES_REQUIRED，P1-NEW 令牌记账丢失）。冻结任务书：`docs/3.5.36-unattended-delivery-R0.5.md`（§8.3 line 469 退出屏障顺序、§13 G4 门禁、§14 独立性）。
- 方法：纯只读回源（`git show`/`grep`/`read_file`）+ 在 scratch 独立副本 `final-verify/`（由 `git archive bcdd523` 生成）用 `golang:1.27` 容器做只读 `gofmt -l/-d`、`go build ./...`、具名测试复核；对候选 repo 全程零写入。

---

## VERDICT = CHANGES_REQUIRED

| # | 级别 | 结论 | 证据锚点 |
|---|---|---|---|
| F-1 | **P1** | `bcdd523` 新增的具名测试文件未通过 G4 格式门禁 `gofmt -l .`（非空 stdout），阻断 G4 | `internal/scheduler/probe_token_test.go:16,29`（`gofmt -d` 见验证记录） |
| F-2 | P2 | G4 `test.log`/`race.log` 无 HEAD/SHA 绑定横幅，`gates-first-pass.txt` 仍绑定到 `de8e68c`；且该门记录 gofmt 的 RC=0 而非断言 stdout 为空 | `docs/evidence/3.5.36/g4/gates-first-pass.txt:1-5`；`test.log`/`race.log` 全文首行 |

**两项被委托复核的 P1 修复本身均真正关闭**（D2 租约泄漏、G3-E 令牌记账丢失逐条成立）；三项指定的新缺陷检查（令牌清零对既有调用方、defer 与 stopAndWait 双归还、`var ho` 声明顺序）均未发现功能缺陷。唯一必须修的是 F-1（`gofmt` 门禁回归，修复平凡：对该文件执行一次 `gofmt -w`，随后须按冻结纪律对最终 SHA 重绑并重跑 G4、另派独立复核）。

---

## 逐条复核

### 1. G3-D 唯一 P1 —— ACTIVE 提前 return 不归还 `KindHandover` 租约：**已关闭**

修复形态与 review-d 的建议一致（ho 提前声明 + 退出 defer 无条件 `releaseLeaseOnce`）：

- `stream.go:999`：`var ho *handoverProbe` 由原 `~1101` 上移到 `defer` 注册点之前；全函数仅此一处声明（grep `var ho` 仅 999 行），无重复声明，closure 在延迟执行时读到 `stream.go:1121` 的赋值。声明顺序正确。
- `stream.go:1001-1015`：defer 注册在 `if rec != nil` 块内，顺序为 `closeAllReaderGens() → waitAllReaderGens() → if ho != nil { ho.releaseLeaseOnce() } → finalRec.release()`。租约释放在 `waitAllReaderGens()` 之后，满足任务书 §8.3 line 469「cancel/Close → 等 Done → 最后 Release」顺序。
- 覆盖性：review-d 点名的 5 条 ACTIVE 提前 return（`stream.go:1428/1458/1479/1495/1511`）均为 `streamBody` 的 `return`，统一触发上述 defer。ACTIVE 态（`ho.state==1`）只能由 `tryCompleteHO` 达成，而 `tryCompleteHO` 要求 `rec != nil`（`stream.go:1309`），故 ACTIVE 时 defer 必已注册——无「ho 已激活但 defer 未注册」的空洞。
- `handover.go:235-241`：`releaseLeaseOnce` 由 `leaseOnce sync.Once` 保护；`stopAndWait()`（`:245-256`）、`abandon()`（`:272`）、`fail()`（`:300`）以及新 defer（`:1012`）全部走该幂等口。

**双归还检查（任务指定）**：`stopAndWait()` 在 `stream.go:1319/1450/1524/1535` 被调用，内部 `handover.go:255` 归还租约；新 defer 在 `:1012` 再次归还。两者经同一 `sync.Once` 吞掉第二次调用，**无 double release**。defer 中 `closeAllReaderGens → waitAllReaderGens → releaseLeaseOnce` 不死锁：ACTIVE 时 handover gen 已注册进 `gens`（`stream.go:1353-1356`，`done: ho.done`），cancel/Close 唤醒 worker、等待其 `done` 后再归还；PROBING 态无该 gen，但 8s 定时器 `fail()` 亦经同一 Once，无副作用。

判定：D2 真正关闭。

### 2. G3-E 新 P1 —— 归还令牌后 `cand.ProbeTok` 未清导致 token_mismatch、降级源故障记账丢失：**已关闭**

- 修复：`parallel.go:1288-1292`（`err != nil` 分支）与 `parallel.go:1304-1306`（非 200/206 的 `default` 分支）在 `g.sched.ReleaseProbe(kind, cand)` 之后新增 `cand.ProbeTok = 0`。
- 机制链核对：`rangeReqCand` 头部失败 → ReleaseProbe 清 `b.probing/b.probeTok` → 同时清 `cand.ProbeTok=0` → `run()` 在 `handover.go:471-473`（dial_error）或 `:493-501`（bad_response/429）调用 `fail()` → `handover.go:290-295` 以 `tgt.c = h.cand`（令牌已为 0）上报 → `scheduler.go:1473-1480` 的 `else if c.ProbeTok != 0` 分支不再命中、`b != nil && b.probing` 分支亦不命中 → 落到 `default` 分支 `fails++` 并用 `hints[0].RetryAfter` 延长冷却（`:1528-1548`），故障记账恢复。
- 第三分支排除：`scheduler.go:1487` 的 `else if b != nil && b.fails > 0 && c.Snapshot && c.BreakerRev != s.brev[k]` 对降级源是否仍判 `unowned`？降级源候选由 `orderN` 生成时置 `Snapshot=true` 且 `BreakerRev=brev`（`scheduler.go:986-987`）；`ReserveProbe`/`ReleaseProbe` 均不改 `brev`（`releaseProbeToken` 见 `:727-747` 无 `brev` 写），本次 `fail()` 是该源第一笔结算，`c.BreakerRev == s.brev[k]` → 条件为假 → 不判 stale。故清零令牌后故障确实入账。
- 新增具名测试 `TestReportAfterProbeReleaseClearsToken`（`probe_token_test.go:10-35`）复现「半开→Reserve→Release→清令牌→429/RetryAfter 上报→冷却生效」，scratch 实跑 PASS（见验证记录）。

**令牌清零对既有调用方的影响（任务指定）**：`rangeReqCand` 仅两个调用方——`rangeReq`（`parallel.go:1248`，`injected=nil`）与 handover（`:465`，`injected=h.cand`）。`injected=nil` 时 `cand` 是 `:1277` 的局部对象，函数只返回 `(resp, err)`，清零 `ProbeTok` 不影响任何外部结算；200/206 成功分支（`:1293-1303`）不清令牌，`probeSettlingBody` 仍持令牌供后续结算。handover 注入对象清零即本修复目标。既有调用方零行为变化，成立。

判定：G3-E P1 真正关闭。

### 3. G3-A/B/C 原 7 项 P1 复核（快速）：锚点仍关闭

逐项回源 `bcdd523` 当前代码，未发现回退：

| 项 | 锚点 | 状态 |
|---|---|---|
| D1 激活竞态 | `handover.go:522-545`（state==1 转交 `h.ch`、append 失败二次判定） | 保持 |
| D2 租约 | 本报告第 1 节 | 关闭 |
| G3-B 1.1 DEFERRED EOF 守卫 | `parallel.go:1220`（`b.mode == probeSettleAuto`） | 保持 |
| G3-B 1.2 fail 先结算后 cancel | `handover.go:280-305`（`:294` reportSource 先于 `:296` cancel） | 保持 |
| G3-B 3.3 ACTIVE gen 注册 + 屏障 | `stream.go:1353-1356`（`done: ho.done`）、`stream.go:1009-1010` 屏障顺序 | 保持 |
| G3-C P1-1 注入同一候选 | `parallel.go:1275-1283`、`handover.go:428-429` | 保持 |
| G3-C P1-2 8s 仅 PROBING | `handover.go:438-442`（`state.Load()==0`）、`:369` activate 停表 | 保持 |

### 4. gofmt / test / race 状态（只读 g4 日志 + scratch 复核）

- **gofmt**：g4 目录无绑定 `bcdd523` 的 gofmt 日志；`gates-first-pass.txt:1-5` 绑定 `de8e68c`，且其 gofmt 段列出 `internal/scheduler/scheduler.go` 却记 `RC=0`——`gofmt -l` 即便列出文件也返回 0，说明该门记录的是退出码而非「stdout 必须为空」的断言，门禁记录方式偏弱（F-2）。
- 本复核在 scratch `final-verify/`（= `git archive bcdd523`）用 `golang:1.27` 容器执行 `gofmt -l .`，输出 `internal/scheduler/probe_token_test.go`（唯一未格式化文件），`gofmt -d` 给出两处差异（见验证记录）。`bcdd523` 之后仅 `0e6b774` 改日志、未改该文件，故当前 HEAD 仍不干净。→ **F-1（P1）**。
- **test**：`docs/evidence/3.5.36/g4/test.log` 全 36 包 `ok`（含 gateway 128.750s→新归档 128.501s）；scratch `go build ./...` RC=0、具名测试 PASS。
- **race**：`race.log` 全 36 包 `ok`（gateway 217.938s→新归档 218.314s）。
- 证据边界：`test.log`/`race.log` 无 HEAD/SHA 绑定横幅，`gates-first-pass.txt` 绑在旧 SHA；按冻结纪律不能作为绑定 `bcdd523` 的正式 G4 证据（F-2）。代码层面 build/test/race 均绿。

---

## Findings 明细

### F-1（P1，必须修）—— 新测试文件未通过 G4 格式门禁

- 位置：`internal/scheduler/probe_token_test.go:16`、`:29`。
- 证据（scratch `gofmt -d`，Go 1.27）：
  - `:16`：`s.Report("docker", c, false, 0) // 打开熔断，冷却 5 分钟` → gofmt 要求双空格 `)  //`（与 `:17` 的行尾注释对齐）。
  - `:29`：`base.Add(2 * time.Minute - time.Second)` → gofmt 要求 `base.Add(2*time.Minute - time.Second)`（混合优先级表达式的空格规则）。
- 影响：任务书 §13 要求 `gofmt -l .` stdout/stderr 均为空；该文件由 `bcdd523` 引入，使候选在 G4 格式门失败。属新引入缺陷，与两项 P1 修复的正确性无关，但阻断发布收口。
- 修复方向：对单一文件执行 `gofmt -w`（纯格式、零语义变化）；随后按冻结纪律重绑最终代码 SHA、重跑 G4、另派独立复核。

### F-2（P2）—— G4 日志证据绑定不足

- 位置：`docs/evidence/3.5.36/g4/gates-first-pass.txt:1`（`HEAD=de8e68c…`）、`test.log`/`race.log`（全文无 HEAD banner）。
- 影响：日志内容全绿，但无 argv/cwd/HEAD 绑定，不能机械证明测的是 `bcdd523`；gofmt 门记录 RC 而非断言空 stdout。属证据质量项，不推翻本报告的代码结论，但发布收口前需按 §13 以最终 SHA 重绑重跑。

---

## 验证记录（scratch，只读于候选 repo）

- 回源 HEAD=`bcdd523`，`git show --stat bcdd523` 改 5 文件（parallel.go +4、stream.go +6/-1、新增 probe_token_test.go +35、review-d/e 文档）；`git diff bcdd523..0e6b774 --stat` 仅 2 个日志。
- scratch `final-verify/`（`git archive bcdd523`）+ `golang:1.27`（go1.27.5，CGO_ENABLED=1，GOFLAGS=-buildvcs=false）：
  - `gofmt -l .` → `internal/scheduler/probe_token_test.go`；`gofmt -d` 两处差异如 F-1。
  - `go build ./...` → RC=0。
  - `go test ./internal/scheduler -run '^(TestReportAfterProbeReleaseClearsToken|TestHandoverProbe429UsesRetryAfterCooldown)$' -count=1` → PASS（`TestReportAfterProbeReleaseClearsToken` 0.00s）。
- 无 Go toolchain 于候选 repo 的 PATH；scratch 验证副本与候选 repo 隔离，未写回。

---

## 证据边界

- 本报告为静态只读复核 + scratch 隔离验证；未改候选 repo、未提交、未推进任何状态。
- D1、D2、G3-B 3.3 等并发命题为静态链路证明；G5 真实 socket 长传与 G4 正式门禁日志绑定不在本报告范围（见 F-2）。
- 新测试 `TestReportAfterProbeReleaseClearsToken` 的候选以 `Snapshot=false` 构造，未覆盖 `Snapshot=true && BreakerRev` 分支；但该分支经静态核对（第 2 节）在降级源场景不成立，故不单独记缺陷。
- 凭据/令牌相关值一律未记录。

---

**VERDICT = CHANGES_REQUIRED**（F-1 为 P1 必须修：新增测试文件未过 `gofmt -l .`；修后须重绑 SHA、重跑 G4、另派独立复核。两项被委托的 P1 修复本身均已真正关闭。）
