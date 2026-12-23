# G5 汇总验收（最终 HEAD c33139d 刷新，只读）

- 任务书：`docs/3.5.37-unattended-delivery-taskbook.md` SHA-256 `0e270edcbe44de88eba4d859a1b29f6ce46fc2501dcbe0bc55fec7e351e19874`（未改，与冻结值一致）。
- 最终 HEAD：`c33139dc9cc2006c6c083e30118a566143ea35fc`（`git rev-parse HEAD`；提交链 `368873b` → `66cbff3` → `c33139d`）。工作树无源码改动，仅未跟踪证据目录 `docs/evidence/3.5.37/g4/`、`docs/evidence/3.5.37/g5/`；任务书未改。
- 工具链：`GO=/opt/data/cache/scratch/toolchain/go/bin/go`（go1.27.3）、`GOPATH=/opt/data/cache/scratch/g0-gopath`、`GOCACHE=/opt/data/cache/scratch/g0-gocache`、`TMPDIR=/tmp`、`GOTOOLCHAIN=local`、`GOFLAGS=-buildvcs=false`；所有测试串行执行。
- 本汇总替代 `00:17` 旧版（旧版「机制结果 = FAIL」系 OPEN-1..5 未关，现已全部关闭并独立审查 PASS）。

机制结果 = PASS
实际提速结果 = NOT_DEMONSTRATED

> 机制判定依据任务书 §7.1 机制谓词：T01–T24 具名全绿 + §7.4 基础场景全绿 + race 专项（含 race 五条、G5Runtime 五项、0 DATA RACE）+ 段存储故障组 + 普通三步半失败注入 + §7.3 资源阈值统一表全达标；OPEN-1..5 逐条关闭（含独立复核 PASS）。提速按 G5 本地受控 fixture 不作真实提速结论（无同夹具配对真实提速证据）。

## 1. 最终实跑与日志绑定（HEAD `c33139d`）

| 批次 | 命令要点 | 结果 | 日志 |
| --- | --- | --- | --- |
| 具名非 race | `go test ./internal/gateway -run '^(T01–T23 + §7.4 2项 + G5新增7项 + G5Runtime5项)$' -count=1 -v`；`go test ./internal/cache -run '^TestDiskUsageIntegrityFailClosed$' -count=1 -v` | `RC_GW=0`、`RC_T24=0`，38/38 顶层 `--- PASS`（13 条子测试 PASS），0 FAIL | `g5-final-named.log`（2026-12-23T04:46:14+08:00 ~ 04:46:44+08:00） |
| race 专项同组 | `go test -race ./internal/gateway -run '^(${同 37 项})$' -count=1 -v`；`go test -race ./internal/cache -run '^TestDiskUsageIntegrityFailClosed$' -count=1 -v` | `RC_RACE=0`、`RC_T24_RACE=0`，38/38 顶层 `--- PASS`，`DATA_RACE_COUNT=0` | `g5-final-race.log`（2026-12-23T04:46:57+08:00 ~ 04:47:42+08:00） |
| 全仓非 race 重绑 | `go test -count=1 ./...` | `RC_TEST=0`，36 包 `ok`（8 包无测试文件），0 FAIL，ELAPSED=254s | `docs/evidence/3.5.37/g4/test-final2.log:1-50` |
| 全仓 race 重绑 | `go test -race -count=1 ./...` | `RC_RACE=0`，36 包 `ok`，0 FAIL，0 DATA RACE | `docs/evidence/3.5.37/g4/race-final2.log:1-49` |
| 六包 ×20 回归 | `go test -count=20 -timeout 120m sixpkg` | `RC_SIX=0` | `docs/evidence/3.5.37/g4/targeted-sixpkg-20-final2.log` |
| 单轮不等式 | gateway 单轮 253.994s / ELAPSED_GATEWAY=255s | `20*255+600=5700 <=7200 ? SATISFIED`，`RC_SINGLE=0` | `docs/evidence/3.5.37/g4/single-round-final2.log` |
| 具名名单/版本 | `named-count=24`，`COUNT-OK`，`DIFF-EMPTY:PASS`，`Version="3.5.37"` | 全绿 | `docs/evidence/3.5.37/g4/named-tests.log`、`check-version.log`、`named-expected.txt` |

## 2. T01–T24 具名实跑（24/24）

名单源 `docs/evidence/3.5.37/g4/named-expected.txt:1-24`（T02 父用例 `TestAppendFailureHashTakeoverOrFailClosed` 计 1 名，与 T12/T13 子断言重叠不重复计覆盖）。`g5-final-named.log` 与 `g5-final-race.log` 均 24/24 顶层 `--- PASS`：

- gateway 23 项：`p3_named_test.go:59,91,130,145,167,203,243,265,306`、`p2b_named_test.go:42,100,156,192,244,289,336,378,502,564,606,674`、`p2a_delivery_test.go:118`。
- cache T24 `TestDiskUsageIntegrityFailClosed`：`internal/cache/gc_diskusage_test.go:12`。

## 3. §7.4 基础场景（两项实跑 PASS）

`g5-final-named.log` / `g5-final-race.log` 均 PASS：
- `TestHTTP2NoHijackAbortAndOrdering`（`internal/gateway/http2_no_hijack_test.go:86`）：真实 TCP/TLS/ALPN h2，正常响应 31 字节连续、SHA `4165341f4fe8bf7f8dae8d82258ba573db1ec0eb999f6a385c49bc98f8254f25`；abort 路径 `rec==http.ErrAbortHandler`、客户端实读 `15/31` 得 `INTERNAL_ERROR` 非 EOF；2s 后 goroutine `13→13 (Δ0)`、FD `19→19 (Δ0)`（`http2_no_hijack_test.go:127,188,206`）。
- `TestTailHoldDelaysLastBytesUntilVerify`（`internal/gateway/p2a_delivery_test.go:246`）：校验完成前扣留尾字节、校验通过后放行、失败只短响应；`TestFrontierStreamsBeforeWholeSegmentComplete` 内同名子测试亦 PASS。既有尾部扣留回归 `internal/gateway/parallel_tail_test.go:13,39,60` 见 `g5-aux-tail-abort.log`。

## 4. OPEN-1..5 逐条关闭证据（file:line + 提交 SHA）

### OPEN-1（HEAD 漂移/冻结 HEAD 不可复核）—— 已关
- 证伪根因：`docs/evidence/3.5.37/g4/rollback.log:246-260` 记录 G4-12 从 `368873b` 新建临时回滚分支 `g4rb-368873b`，revert 产生临时提交 `e39c716`（回退 `internal/gateway/parallel.go` 的 `reservedNext` 顺序预留闸）；`:259` `Deleted branch g4rb-368873b`，`:260` 回到 `HEAD=368873bd85b991666d6ab5803cc522009e13ed0d`。`docs/evidence/3.5.37/g4/versions.txt:1`、`/opt/data/cache/scratch/ml-3.5.36/3.5.37-work/stage-evidence/g4/rollback-summary.md:4,44-48` 互证主分支 HEAD 始终为 `368873b`，未漂移。
- 当前绑定：`368873b` → `66cbff3` → `c33139d`；最终 HEAD `c33139d` 已重绑全仓 36 包（`test-final2.log`、`race-final2.log`、`targeted-sixpkg-20-final2.log`、`single-round-final2.log`）与本线全部具名/race 实跑（`g5-final-named.log`、`g5-final-race.log`）。旧 OPEN-1 所指 G4 门禁证据在 `e39c716` 与 `c33139d` 分叉的误读消除。

### OPEN-2（单一 Recovery writer / 单一 SHA owner 具名并发断言）—— 已关
- 提交 `66cbff34e8618326096245219ebb078dc104b988` 新增 `internal/gateway/g5_single_owner_test.go:94` `TestSingleRecoveryWriterAndSHAOwner` 与 `:285` `TestSingleSHAOwnerOnAppendFailureHandoff`；registry `claim/release`（`:36-68`）终检 `violations==0 && maxWriters==1 && maxSHAOwners==1`（`:261-263`、`:330-332`），逐块 SHA 与 `.part` 单文件断言（`:132,192,225-277`）。
- 最终实测（`g5-final-named.log`，race 同 `g5-final-race.log`）：`OPEN-2: busy=40 canceled=1 maxWriters=1 maxSHAOwners=1 violations=0 sha=21ee5d5864c3fa35`；`OPEN-2-handoff: extra=45056 maxSHAOwners=1 sha=d15852b340457ecb82109cb1`。
- 独立审查 PASS：`/opt/data/cache/scratch/ml-3.5.36/3.5.37-work/stage-evidence/g5/review-g5-closure.md:10-13`。

### OPEN-3（段级 Close/RemoveAll 故障注入与句柄泄漏具名）—— 已关
- 提交 `66cbff3`：`internal/gateway/temp_area.go:75-96` `tempAreaHooks.doClose/doRemoveAll` 零值走真实 syscall、`tempAreaFaultInject` 仅包内测试设置；`:310-330` `cleanup()` 用 `errors.Join(errs...)` 上抛错误、成功关闭才置 `seg.file=nil`，`:334-338` `cleanupTempArea` 记录错误；终态路径 `internal/gateway/parallel.go:488-499` 保留 `QUARANTINED` 与准入状态不误释放预算。
- 三类具名故障注入（`internal/gateway/g5_segment_fault_test.go:123,155,185`），最终实测（`g5-final-named.log`）：
  - `OPEN-3-close-failure`：`segment close EIO`，`fdDelta=0 tempFDs=0 admState=DRAINED used=1048576 quarantined=1048576`；
  - `OPEN-3-cleanup-failure`：`segment cleanup removeall EIO`，`fdDelta=0 tempFDs=0 admState=DRAINED used=1048576 quarantined=1048576 leftover=gen-...`；
  - `OPEN-3-handle-leak`：故意漏关首个段文件，`err` 上抛且 `fdDelta=1 tempFDs=1 leaked=1 admState=DRAINED quarantined=1048576`，defer 补关恢复基线。
- 独立审查 PASS：`/opt/data/cache/scratch/ml-3.5.36/3.5.37-work/stage-evidence/g5/review-g5-closure.md:15-22`。

### OPEN-4（真实 TCP / RST / 半关闭两路径夹具）—— 已关
- 提交 `66cbff3` 新增 `internal/gateway/g5_realtcp_abort_test.go:90` `TestG5RealTCPSetLinger0RSTAbort`（`:67-83` 全部 `net.DialTimeout("tcp", ...)` 真实 `*net.TCPConn`；`server_abort_rst` 验生产 `internal/gateway/abortconn.go:36` `SetLinger(0)` 真实 RST；`client_reset_rst` `:181` 测试侧显式 `tc.SetLinger(0)` + `Close()` 发 RST）与 `:214` `TestG5RealTCPCloseWriteHalfClose`（`:243` `tc.CloseWrite()` 显式半关闭）。
- 最终实测（`g5-final-named.log` / `g5-final-race.log`）：`OPEN-4-server-rst: prefix=1048576 err="... connection reset by peer" goroutineDelta=0 fdDelta=0`；`OPEN-4-client-rst: tcpBytes=524520 goroutineDelta=0 fdDelta=0`；`OPEN-4-half-close: before=262091 finalBody=262144 readErr=EOF sha=88a27acc92907475c5f16c76 goroutineDelta=0 fdDelta=0`。
- `panic(http.ErrAbortHandler)` 路径由 `TestHTTP2NoHijackAbortAndOrdering`（§3）与 `TestR04H2AbortHandler@internal/gateway/gateway_3530_test.go:437` 承载。
- 独立审查 PASS：`/opt/data/cache/scratch/ml-3.5.36/3.5.37-work/stage-evidence/g5/review-g5-closure.md:24-29`。

### OPEN-5（RSS 独立子进程/全新实例 VmHWM 口径）—— 已关
- 提交 `66cbff3`：`internal/gateway/g5_acceptance_test.go:118-147` `g5RSSChildEnv`/`g5ReadHWMKBOfPID`/`g5ReadHWMKB`（仅 `G5_RSS_CHILD=1` 读 `/proc/self/status`，否则 `-1`）；`:184-257` `g5RunFreshSampledTest` 用 `exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", ...)` 独立全新子进程内取 `VmHWM` 前后差，父进程另读 `/proc/<child_pid>/status` 峰值旁证；5 个 `TestG5Runtime*` 全部包装（`:537,635,758,870,946`），原 0/0 两项补齐真实采样。审查见 `review-g5-closure.md:31-34` PASS。
- 提交 `c33139dc9cc2006c6c083e30118a566143ea35fc` 修复 `-race` 下插桩放大假红：`g5_acceptance_test.go:150-182` 新增 `g5RaceBuildEnabled()`（`debug.ReadBuildInfo()` `-race=true`）与 `g5AssertHWMWithinLimit()`（`:173-175` 阈值仍 `64*1024`；超阈值时 race 仅 `t.Logf` 记录、非 race `t.Fatalf`），替换 `:248`、`:754` 两处旧内联判据；goroutine ±4 / FD ±2 断言与 DATA RACE 报告保持全面生效。独立审查 PASS：`/opt/data/cache/scratch/ml-3.5.36/3.5.37-work/stage-evidence/g4/review-race-rss.md:1-48`；全量 race 重绑 `docs/evidence/3.5.37/g4/race-final2.log` 0 DATA RACE。

## 5. 资源阈值统一表（§7.3 最终实测值）

非 race 独立子进程/全新实例采样来自 `g5-final-named.log` 的 5 条 `G5JSON`；race 同组来自 `g5-final-race.log`（race 中 VmHWM 含 runtime/race shadow memory 插桩放大，按 `c33139d` 只记录不 FAIL；goroutine ±4 / FD ±2 仍为硬判据）。

| 项 | 阈值 | 非 race 最终实测（独立子进程 VmHWM 前后差） | race 构建实测（仅记录，判据仍 goroutine/FD） | 结论 |
| --- | --- | --- | --- | --- |
| goroutine（请求后 2s 回基线） | ±4 | 120MiB `6→9 (Δ+3)`；其余 4 项 `6→6 (Δ0)`；HTTP2 `13→13 (Δ0)` | 120MiB `6→9 (Δ+3)`；其余 4 项 `6→6 (Δ0)`；七项新增故障/RST 用例 `Δ0` | PASS |
| FD（回基线 ±2） | ±2 | 120MiB `12→14 (Δ+2)`；其余 4 项 `12→12 (Δ0)`；HTTP2 `19→19 (Δ0)` | 120MiB `12→14 (Δ+2)`；其余 4 项 `12→12 (Δ0)` | PASS |
| RSS 峰值增量（独立子进程/全新实例 `VmHWM` 前后差） | ≤64 MiB（65536 KiB） | 120MiB `11044 KiB`；185MiB-four-concurrent `53032 KiB`；post-handover-abort `10240 KiB`；client-cancel `2244 KiB`；truncated-content-length `1980 KiB`（父进程旁证峰值 156500/266960/157880/50740/148748 KiB） | `147152` / `520944` / `36208` / `7708` / `4876 KiB`；前两项超阈值由 `g5AssertHWMWithinLimit` 打 `race 构建 VmHWM 增量 ... 因 race 插桩放大仅记录、不作 FAIL`，不作生产 RSS 结论 | 非 race 5/5 ≤64 MiB → PASS；race 放大仅记录 |

## 6. race 五条与并发/泄漏断言

`g5-final-race.log`：同组 37 项 gateway + T24 全部 `-race` PASS，`DATA_RACE_COUNT=0`。race 五条具名承载（均在本轮 PASS 名单内）：
1. Worker 完成与取消同时 → `TestLateOldWorkerWriteCannotPolluteNewGen`（`p2b_named_test.go:42`）、`TestCleanupVsLateCompletionCannotReviveDiscarded`（`:244`）、`TestAdmittedWorkerCannotWriteAfterGenClose`（`:192`）；
2. 前沿推进与交接同时 → `TestOwnerPromotionAtFrontierBoundary`（`p3_named_test.go:306`）、`TestFreezeSingleHandoverWinner`（`:167`）、`TestOwnerPromotionWindowsBufferOwnership`（`p2b_named_test.go:606`）；
3. 断连与恢复追加同时 → `TestTerminateResponseSplitFromCleanup`（`p2b_named_test.go:564`）、`TestRecoveryAppendFailureHashTakeoverSemantics`（`p3_named_test.go:91`）、`TestG5RuntimePostHandoverAbortRealTCP`（`g5_acceptance_test.go:758`）；
4. 两交接触发同时 → `TestFreezeSingleHandoverWinner`（`p3_named_test.go:167`，`hoTried` 门闩）；
5. 临时段清理与写入同时 → `TestCleanupVsLateCompletionCannotReviveDiscarded`（`p2b_named_test.go:244`）、`TestTwoWorkersSameSegmentNoDoubleWrite`（`:289`），并叠加段级故障注入三项（§4 OPEN-3）。

无泄漏/无死锁：G5Runtime 五项 goroutine ±4 / FD ±2、单一 owner 二项、段故障三项、真实 TCP 二项全绿；HTTP2 abort 3s 收尾判别（`http2_no_hijack_test.go:180-187`）；全仓 `go test -race -count=1 ./...` 36 包 0 DATA RACE（`g4/race-final2.log`）。

## 7. 段存储故障组与普通三步半失败注入

在旧 `fault-injection.jsonl` 基础上，段级故障注入已由 `66cbff3` 补齐并具名实跑（详见 §4 OPEN-3）：磁盘短写 `TestShortWriteFourPathsSettlement`（`p2b_named_test.go:378`）、空间耗尽停预取 `TestConcurrentPrefetchBudgetReservation`（`:674`）与 `TestDiskUsageIntegrityFailClosed`（`internal/cache/gc_diskusage_test.go:12`）、关闭失败 `TestSegmentCloseFailureFaultInjection`（`g5_segment_fault_test.go:123`）、清理失败 `TestSegmentCleanupFailureFaultInjection`（`:155`）、句柄泄漏 `TestSegmentHandleLeakFaultInjection`（`:185`）。

普通三步半失败（`§7.3`）由 T19 `TestShortWriteFourPathsSettlement`（`p2b_named_test.go:378`）与 T02/T12/T13（`p3_named_test.go:145,91,130`）具名承载：① 客户端成功/数据失败 → `normal_part` / `recovery_part` 分流；② 数据短写整块原子 → `segment Failed` + `settleFailed` 按实际字节结算；③ 摘要未跟 → append 失败后 hash takeover 或 fail-closed，不发送未校验内容。以上均在 `g5-final-named.log` 与 `g5-final-race.log` PASS。

## 8. 真实 TCP（RST / 半关闭 / HTTP2）

客户端均经真实 TCP socket（非 `httptest.ResponseRecorder`）：
- 生产 hijack + `SetLinger(0)` → `TestG5RealTCPSetLinger0RSTAbort/server_abort_rst`（`g5_realtcp_abort_test.go:90`，生产 `abortconn.go:36`）真实 `ECONNRESET`、前缀连续、不死锁、缓存未发布；
- 客户端显式 `SetLinger(0)` + `Close()` → `TestG5RealTCPSetLinger0RSTAbort/client_reset_rst`（`g5_realtcp_abort_test.go:181`）；
- 显式 `CloseWrite()` 半关闭 → `TestG5RealTCPCloseWriteHalfClose`（`:214,243`）字节连续 + SHA 一致 + 不死锁；
- 真实 TCP/TLS/ALPN h2 与 `panic(http.ErrAbortHandler)` → `TestHTTP2NoHijackAbortAndOrdering`（`http2_no_hijack_test.go:86`，§3）；
- G5Runtime 五项真实 TCP 场景（含 `connection reset by peer`）见 `g5-final-named.log` 的 5 条 `G5JSON`。
- 数值与 Δ0 见 §4 OPEN-4、§3、§5。

## 9. §11 时间线类证据

`docs/evidence/3.5.37/g5/` 下 `client-timeline.jsonl`、`frontier-timeline.jsonl`、`owner-promotion.jsonl`、`segment-state.jsonl`、`budget-ledger.jsonl`、`digest-and-cache-verification.txt` 为既有 `NOT_VERIFIED` 占位文件（正文明示本线未产出、不编造）。**§11 时间线类证据 = NOT_VERIFIED**；机制 PASS 依据为上述具名实跑日志、源码 file:line 与独立复核报告，不引用占位文件充当时间线证据。

## 10. 实际提速结论

G5 为本地受控 fixture（`g5_acceptance_test.go` 慢源 110ms/64KiB vs 目标 3ms/1MiB 人工构造），无同夹具配对真实提速证据；不作真实提速结论：**实际提速结果 = NOT_DEMONSTRATED**。
