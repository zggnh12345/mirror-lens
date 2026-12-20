# G5 fixture topology

本文件记录 `docs/evidence/3.5.36` 的 G5 运行期验收夹具与采样边界；测试实现见候选树
`internal/gateway/g5_acceptance_test.go`（新增验收文件）以及已有的 `ho_missing_*_test.go`
handover 契约测试。

## 网络与进程边界

- `g5RealServer` 使用 `net/http/httptest.NewServer` 启动**真实 loopback TCP** 监听，不使用
  `httptest.ResponseRecorder`；客户端由 `g5Client` 发起，`Transport.DisableKeepAlives=true`，
  因此每次请求都经过真实 TCP 连接。
- 上游是受控 HTTP fixture：`hobNewFixture` 提供 120 MiB / 185 MiB 字节流，Range 响应由
  `hobStart206` 返回 206、`Content-Range`、`Content-Length`、`Content-Encoding: identity` 与
  `Docker-Content-Digest`；目标路径按 `stagePlan` 生成候选计划。
- 旧源由 `g5SlowBody` 按 `gap` 分块限速读取；目标由 `g5TargetWrite` 按 pace 分块写回，并用
  `targetHits` / `targetBytes` / `oldBytes` 原子计数记录真实交接事件。
- 客户端的读取结果由 `g5ClientRead` 逐字节读取并计算 SHA-256；失败（连接、短读、digest、长度）
  直接使测试失败，不用 mock 替代。

## 场景

| 场景 | 测试 | 关键断言 |
| --- | --- | --- |
| 120 MiB 单流真实 TCP | `TestG5Runtime120MiBRealTCP` | 客户端 120 MiB 字节与 SHA；目标命中与 Range；旧源已写出部分字节；混源 RecoverySession 元数据；缓存发布与 digest；恢复残留为 0 |
| 185 MiB 四并发真实 TCP | `TestG5Runtime185MiBFourConcurrent` | 四个客户端各 185 MiB 与 SHA；4 次目标命中；目标 Range 连续；旧源字节 >0；4 个混源元数据；缓存只发布一份；goroutine/FD/HWM 门槛 |
| 接管后断流 | `TestG5RuntimePostHandoverAbortRealTCP` | 目标成为供数源后断流，客户端应异常终止，不得静默回退旧源，不发布错误缓存 |
| 客户端取消 | `TestG5RuntimeClientCancelReleases` | 客户端取消后探测/读取释放，旧源不被错误暂停，失败分类不做成目标故障 |
| 截断 Content-Length | `TestG5RuntimeTruncatedContentLengthRealTCP` | 客户端在声明长度前看到非正常结束；服务端关闭、无 panic，按 §11.8 第 10 项判定 |

§11.8 第 7 项（目标无 Range / digest 缺失/错误 / 3s 首字节 / 8s 总探测 / 全局预算满 / 缓冲不足 /
重叠超限）由 `ho_missing_*_test.go` 中相应具名测试覆盖，并由 G4 具名测试存在性门禁核验。

## D-7 采样

- goroutine：请求进程内，在请求前与 handler 返回并清理后 2s 采样 `runtime.NumGoroutine()`；
  基线取同一 fixture 的空载稳定值，要求回到基线 ±4。
- FD：同一请求进程内，在相同采样点读取 `/proc/self/fd`，要求回到基线 ±2。
- RSS：185 MiB 场景使用**独立的一次性测试进程**（单独 `go test -run '^TestG5Runtime185MiBFourConcurrent$'`，
  不使用包含其它场景的长生命周期进程），harness 初始化和 185 MiB fixture 缓冲预分配后读取
  `/proc/self/status` 的 `VmHWM` 作为 `HWM_before`；场景结束、目标/旧源缓冲与元数据读取完成后
  读取 `VmHWM` 作为 `HWM_after`；增量必须 ≤64 MiB。
- `g5MetaPoll` 每 50 ms 读取恢复元数据，避免采样本身放大 RSS；`g5CheckCache` 使用流式
  `os.Open` + `io.Copy(sha256.New(), ...)` 校验缓存字节，不把 120/185 MiB 一次性读入内存。

## 运行命令

```bash
cd /opt/data/cache/scratch/ml-3.5.36/repo
export PATH=/opt/data/cache/scratch/toolchain/go/bin:$PATH
export GOTOOLCHAIN=local TMPDIR=/tmp GOFLAGS=-buildvcs=false
go test ./internal/gateway -run '^TestG5' -count=1 -timeout 300s -v
```

隔离 RSS 证据使用同一命令加 `-run '^TestG5Runtime185MiBFourConcurrent$'` 单独执行，实际数值见
`runtime-summary.md`。
