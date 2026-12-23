# G5 补齐独立只读审查（review-g5-closure）

- **结论：PASS**
- 审查基线：`368873b` → 新提交 `66cbff34e8618326096245219ebb078dc104b988`（`test(3.5.37): 补齐 G5 段故障注入/单owner/RST半关闭/独立RSS口径`），审查全程 HEAD 未再漂移，仓库无改动（只读）。
- 冻结任务书：`docs/3.5.37-unattended-delivery-taskbook.md` SHA-256 `0e270edcbe44de88eba4d859a1b29f6ce46fc2501dcbe0bc55fec7e351e19874`，与 §7.1/§7.3/§7.4 冻结值完全一致。
- 独立实跑环境：`/opt/data/cache/scratch/toolchain/go/bin/go`（GOFLAGS=-buildvcs=false），被审 HEAD 为 `66cbff3`；所有结论基于本线自跑命令与源码核对，不采信实施自述日志。

## 逐条核验 OPEN-2/3/4/5

### ① OPEN-2：单一 Recovery writer / 单一 SHA owner 具名并发断言 —— 已关
- 具名测试：`internal/gateway/g5_single_owner_test.go:94` `TestSingleRecoveryWriterAndSHAOwner`、`:285` `TestSingleSHAOwnerOnAppendFailureHandoff`。
- 断言非空且有判别力：用生产 `cache.Store.AcquireRecovery` / `TryAcquireRecovery` / `coldRecovery.append` / `RecoverySession.SnapshotDigestState` 构造真实竞争（8 个 contender × 5 轮 + 1 个可取消等待者 + A 并发写 2 块 + A 释放后唯一继任者 B 接管）。`g5OwnerRegistry.claim/release`（`:36-68`）记录 `violations` / `maxWriters` / `maxSHAOwners`，终检 `violations==0 && maxWriters==1 && maxSHAOwners==1`（`:261-264`；移交路径 `:330-333`）；逐块 SHA 快照与已知前缀 SHA 比对（`:132,192`），B 继承前缀并写完整份 SHA 校验（`:225-260`），`.part` 文件数恒为 1（`:265-277`）。若出现第二个 writer 或双 SHA owner，竞争获锁会 `t.Errorf` 且 registry 计数立即 >1。
- 独立实跑 PASS：`TestSingleRecoveryWriterAndSHAOwner` `busy=40 canceled=1 maxWriters=1 maxSHAOwners=1 violations=0`；`TestSingleSHAOwnerOnAppendFailureHandoff` `extra=45056 maxSHAOwners=1`。

### ② OPEN-3：段级 Close/RemoveAll 故障注入钩子与三类具名故障 —— 已关
- 零值走真实 syscall：`internal/gateway/temp_area.go:76-94` `tempAreaHooks.doClose` 在 `h.close == nil` 时执行 `f.Close()`，`doRemoveAll` 在 `h.removeAll == nil` 时执行 `os.RemoveAll(root)`；钩子仅由包内测试通过 `tempAreaFaultInject`（`:96`）设置。
- 未静默吞错：`tempArea.cleanup`（`:310`）返回 `errors.Join(errs...)`，成功关闭才置 `seg.file=nil`；终态路径 `internal/gateway/parallel.go:488-499` 收到 `cerr != nil` 后保留 `QUARANTINED` 与准入状态，不误释放预算/准入并打日志；非终态路径统一 `cleanupTempArea`（`temp_area.go:334`）记录错误。
- 三类具名故障注入实跑 PASS（`internal/gateway/g5_segment_fault_test.go`）：
  - `:123` `TestSegmentCloseFailureFaultInjection`：`err` 含 `关闭临时段 ... segment close EIO`，`tempFDs=0`，`fdDelta=0`，`admState=DRAINED`，`quarantined=1048576`，无临时区残留。
  - `:155` `TestSegmentCleanupFailureFaultInjection`：`err` 含 `清理临时区 ... segment cleanup removeall EIO`，`tempFDs=0`，`fdDelta=0`，预算保留，临时区按预期保留。
  - `:185` `TestSegmentHandleLeakFaultInjection`：故意跳过首个段文件 Close，`err` 上抛，`tempFDs=1`、`fdDelta=1`、`leaked=1` 被显式发现，预算保留，测试 defer 补关恢复基线。
- 预算公式未改：`git diff 368873b..HEAD` 仅 6 个文件（`g5_acceptance_test.go`、`g5_realtcp_abort_test.go`、`g5_segment_fault_test.go`、`g5_single_owner_test.go`、`parallel.go`、`temp_area.go`），未触碰 `internal/gateway/temp_budget.go`、`internal/cache/gc.go` 或任何额度/阈值公式。

### ③ OPEN-4：显式 SetLinger(0) RST 与 CloseWrite 半关闭真实 TCP —— 已关
- `internal/gateway/g5_realtcp_abort_test.go:90` `TestG5RealTCPSetLinger0RSTAbort`：客户端全部为 `net.DialTimeout("tcp", ...)` 的真实 `*net.TCPConn`（`:67-83`）。
  - `server_abort_rst` 子测：验证生产 `internal/gateway/abortconn.go:36` `SetLinger(0)` 产生真实 `ECONNRESET`（非干净 EOF）、字节为连续前缀、abort 收尾不死锁、缓存未发布、goroutine/FD Δ0。
  - `client_reset_rst` 子测（`:158`）：测试侧显式 `tc.SetLinger(0)`（`:181`）+ `tc.Close()` 发 RST，服务端收尾不死锁、goroutine/FD Δ0。
- `internal/gateway/g5_realtcp_abort_test.go:214` `TestG5RealTCPCloseWriteHalfClose`：真实 TCP socket 显式 `tc.CloseWrite()`（`:243`）半关闭 client→server 方向并保持读方向，断言字节连续 + SHA 一致、服务端收尾不死锁、不发布缓存、goroutine/FD Δ0。
- 独立实跑 PASS：`server_abort_rst prefix=1048576 err="... connection reset by peer" goroutineDelta=0 fdDelta=0`；`client_reset_rst tcpBytes=524520 goroutineDelta=0 fdDelta=0`；`half-close before=262091 finalBody=262144 readErr=EOF sha=88a27acc92907475c5f16c76 goroutineDelta=0 fdDelta=0`。

### ④ OPEN-5：独立子进程/全新实例 VmHWM 前后差 RSS 口径 —— 已关
- `internal/gateway/g5_acceptance_test.go:142` `g5ReadHWMKB()` 仅在 `G5_RSS_CHILD=1` 时读 `/proc/self/status`，非该环境直接返回 `-1`，杜绝长生命周期同进程差值；`:121` `g5ReadHWMKBOfPID` 同时供父进程旁证读 `/proc/<child_pid>/status`。
- `:153` `g5RunFreshSampledTest` 通过 `exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", ...)` + `G5_RSS_CHILD=1` 把整个场景放进独立全新子进程，子进程内取 `VmHWM` 前后差；父进程断言 `HWMBeforeKB>0`、`HWMAfterKB>0`、`HWMDeltaKB <= 64*1024`、`goroutine ±4`、`FD ±2`（`:208-222`），并打印 `G5PARENTHWM` 作为独立 PID 采样旁证。5 个 `TestG5Runtime*` 全部由该函数包装（`:505,603,728,840,916`），原 0/0 两项已补齐真实采样。
- 独立实跑 5 项全 PASS，VmHWM 增量（KiB，阈值 65536）：`120MiB-real-tcp 15212`、`185MiB-four-concurrent-real-tcp 55268`、`post-handover-abort-real-tcp 11544`、`client-cancel-real-tcp 2120`、`truncated-content-length-real-tcp 2272`；5/5 ≤64 MiB，goroutine/FD 全部在 ±4 / ±2 内。父进程旁证峰值分别为 160612 / 269016 / 159088 / 50792 / 148924 KiB。

### ⑤ 冻结完整性（任务书/预算公式/门槛/断言/skip）—— 已关
- 任务书 SHA 保持 `0e270edc...`（§7.1/§7.3/§7.4 门槛：goroutine ±4、FD ±2、RSS ≤64 MiB 未变）。
- `git diff 368873b..HEAD` 无新增 `t.Skip`/`SkipNow`/`Skipf`；既有 T01–T24/§7.4 测试断言未删改；`g5_acceptance_test.go` 的改动是加强（增加独立子进程包装、HWM 非空与阈值断言、非子进程禁用 HWM 采样）。

### ⑥ 独立实跑全覆盖 —— 已关
本线在 HEAD `66cbff3` 自跑（日志落 `/opt/data/cache/scratch/review-g5-*.log`，未写入仓库）：
| 批次 | 命令要点 | 结果 |
| --- | --- | --- |
| T01–T23 具名 + §7.4 两项 + 既有 tail 回归 3 项 | `go test ./internal/gateway -run "^(23 names|2 s74|3 tail)$" -count=1 -v` | `RC=0`，27/27 `--- PASS` |
| T24 | `go test ./internal/cache -run '^TestDiskUsageIntegrityFailClosed$' -count=1 -v` | `RC=0`，PASS（T01–T24 合计 24/24） |
| OPEN-2/3/4 七项具名 | `go test ./internal/gateway -run "^(7 names)$" -count=1 -v` | `RC=0`，7/7 PASS |
| race 专项（上述 35 项合计） | `go test -race ./internal/gateway -run "^(...)$" -count=1 -v` | `RC=0`，35/35 PASS，`DATA RACE` 计数 0 |
| G5Runtime 五项 | `go test ./internal/gateway -run '^TestG5Runtime(...)$' -count=1 -v` | `RC=0`，5/5 PASS，独立子进程 RSS 全达标 |
| 全量静态与回归 | `gofmt -l .`、`go vet ./...`、`go test ./... -count=1` | 三者 `RC=0`，全包绿（gateway 257.101s） |

## 观察项（不构成本次 code closure 的 CHANGES_REQUIRED）
- `docs/evidence/3.5.37/g5/g5-summary.md` 仍是 `00:17`（提交 `66cbff3` 之前）版本，正文两行判定还写着 `机制结果 = FAIL` 与 OPEN-2/3/4/5；实施线证据汇总尚未刷新。封板前需由证据线更新该汇总文件以反映 `66cbff3` 及复核结果，避免汇总与代码状态不一致。
- `实际提速结果` 仍为 `NOT_DEMONSTRATED`（G5 本地受控 fixture，无同夹具配对真实提速证据），本次审查不涉及提速结论。
