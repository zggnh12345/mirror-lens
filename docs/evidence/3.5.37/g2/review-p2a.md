# P2-A 只读审查报告（冻结契约逐条核对）

- 审查对象：`001d65586f6e5faca721999aa449cbb928edb148` `fix(3.5.37): P2-A 预取与顺序交付分离`（HEAD，父链含 P2-A 提交：`16433eb`）
- 基线：`16433ebd750f0f9208385734a04ee6d96c92a1f9`（P1-b）
- 工作树：`git status --porcelain=v1 -uall` 空（审查全程只读；未改仓库）
- 提交文件集：`A internal/gateway/delivery_loop.go`、`A internal/gateway/p2a_delivery_test.go`、`M internal/gateway/parallel.go`、`A internal/gateway/temp_area.go`
- 工具链：`go version go1.27.3 linux/amd64`（`/opt/data/cache/scratch/toolchain/go/bin/go`）；环境 `TMPDIR=/tmp GOTOOLCHAIN=local GOFLAGS=-buildvcs=false`，scratch g0 GOPATH/GOCACHE/GOMODCACHE
- 原始日志：`stage-evidence/p2a/targeted.log`（定向）、`stage-evidence/p2a/full-gateway-test.log`（全包）
- 冻结依据：`docs/3.5.37-unattended-delivery-taskbook.md` §5.2 / §3.6–3.8 / §3.11

## ① 单一 writer / SHA owner —— PASS

生产写入口 grep（`internal/gateway/parallel.go`）：

- `grep -nE 'out\.Write|io\.CopyN\(out|part\.WriteAt' internal/gateway/parallel.go` → **0 个写调用命中**（命中项仅为 `parallel.go:52-53,60,210,399` 的注释）。
- Worker 路径 `parallel.go:391-416`：`parallel.go:393` `area.create(i, off, length)` 建独立临时段；`parallel.go:400` `g.parChunkInto(..., seg.file, 0, ...)` 只写段内偏移 0；`parallel.go:403-408` 只投递 `notifyFailed`/`notifyComplete` 事件。Worker 不持有 `part`/`out`/Recovery 句柄。
- 初始 Owner 路径 `parallel.go:418-430`：`parallel.go:422` `loop.submitOwnerBlock(buf[:nr], got)`，不再 `out.Write` / `part.WriteAt`（对比基线 `parallel.go:398-425` 的直接写已删除）。
- 预取段提交 `parallel.go:459` `loop.deliverInOrder()`；尾部放行 `parallel.go:498` `loop.deliverTail()`。
- 唯一写入实现收在 `delivery_loop.go`：`delivery_loop.go:54-67` `writeAtFull`（唯一 `WriteAt`）、`:69-91` `writeClient`（唯一 `out.Write`）、`:96-123` `submitOwnerBlock`、`:131-177` `commitEligibleSegment`、`:181-207` `deliverInOrder`；均在 `d.mu` 线性化点内按连续偏移推进 `stored`/`delivered`。
- Recovery 唯一写入者/摘要 owner：`grep -rn 'rec\.append' --include='*.go' internal/gateway | grep -v '_test.go'` → 仅 `internal/gateway/stream.go:1187`。`tryParallel` 入口 `stream.go:211` 仍要求 `pm == nil && prev == nil`，Recovery 合格请求不经并行临时区。
- `parallel.go:1117` 的 `io.NewOffsetWriter(dst, dstOff)` 属 `parChunkInto` 兼容包装；P2-A 调用点传 `seg.file, 0`，即临时段（见 `parallel.go:400`）。

范围说明（非本次引入、不在 P2-A 允许写清单）：旧交接中途并行路径 `internal/gateway/midparallel.go:249` 仍经 `parChunk` 写共享 `.part`，`midparallel.go:263-285` 仍直写 `out`/`part`；该路径由 `stream.go:1267` 调用，属 P3 交接接线范围，且 P2-A 明确保留让行谓词（见 ④）。P2-A 子门按 `tryParallel` 路径判定，不把旧路径写成已迁移。

## ② 临时区与 Recovery 物理分离 —— PASS

- `temp_area.go:16` 独立目录名 `parallel-temp`；`:91-116` `newTempArea` 以 `cacheRoot/parallel-temp/<gen>` 建根，`:99-106` 显式遍历 `cacheRoot/partial` 与 `cacheRoot/blob-recovery-v1` 做 `pathWithin` 双向重叠断言，重叠即报错。`:81-88` `pathWithin` 实现。
- 段文件 `temp_area.go:132`：`seg-%04d.tmp`，位于临时区根下，扩展名非 `.part`。
- 对照生产路径：普通 `.part` 为 `internal/cache/partial.go:27-34` 的 `cacheRoot/partial/*.part`；Recovery `.part` 为 `internal/gateway/blob_recovery.go:575` 的 `cacheRoot/blob-recovery-v1/<identity>.part`。三路径互不重叠。
- 实跑具名用例 `TestP2ATempAreaPhysicalSeparation` PASS（含非 `.part` 后缀、双资格三分、重复创建拒绝、代次不匹配通知拒绝、幂等通知、Committed 不倒退断言）。

## ③ 第 0 段按块流式 / T18 与 tailHold / 校验前不越 flushUntil —— PASS

- `parallel.go:251-254`：`hold = tailHold(total)`（仅 `TailVerify` 开时）、`flushUntil = total - hold`，与冻结公式一致。
- `parallel.go:415-430`：`buf := make([]byte, deliveryBlockSize)`（`delivery_loop.go:14` 定义 64KiB），每次 `resp0.Body.Read` 得到数据即 `submitOwnerBlock(buf[:nr], got)`，不等整网络段完成；`delivery_loop.go:102-121` 校验偏移连续、整块写 `.part`、客户端按 `flushUntil` 截断。
- `delivery_loop.go:161-167` 预取段提交同样按 `flushUntil` 截断；`:209-233` `deliverTail` 仅在调用点 `parallel.go:498` 的整份 SHA 校验通过之后放尾（校验失败在 `parallel.go:484-495` 直接 `drop()` 返回，尾部不发）。
- 定向实跑（RC=0，10 项全 PASS，日志 `targeted.log`）：
  - `TestFrontierStreamsBeforeWholeSegmentComplete` PASS：上游第 0 段在 128KiB 后挂起时客户端已收首批连续字节，且 `len(first) < stallAfter`；随后完整正文、整份 SHA 与缓存发布、`.part`/临时区清理均断言通过；其子用例 `TailHoldDelaysLastBytesUntilVerify` PASS。
  - `TestTailHoldDelaysLastBytesUntilVerify` PASS：成功路径发全量并发布已验证条目；失败路径客户端字节 ≤ `total-hold`，前缀一致、不发布、临时区清理。
  - `TestP2ADeliveryLoopFlushUntil` PASS：机械断言 `stored == total`、`delivered == flushUntil`、`out == data[:flushUntil]`，`deliverTail()` 后 `out == data`。
  - 既有尾部扣留回归 `TestParallelHoldsTailWhenHashMismatch`、`TestParallelTailVerifyDeliversWholeBody`、`TestParallelTailVerifyCanBeDisabled` 均 PASS；`internal/gateway/parallel_tail_test.go:29` 仍直接调用 `tailHold(total)`。
  - 另 PASS：`TestP2AInternalDiskEquivalence`（逐字节布局等价）、`TestP2AOrderedDeliveryOutOfOrderCompletion`（乱序完成按序交付、幂等、Discarded 不复活）、`TestP2ATempAreaFailureAndDiscardBypass`。

## ④ `seamlessHandoverCandidate` 仍在位 —— PASS

- `parallel.go:51-63` 函数定义完整；`parallel.go:67-69` 入口让行谓词 `if g.seamlessHandoverCandidate(r, plan) { return false }` 原样保留。
- `git diff 16433eb..HEAD -U0 -- internal/gateway/parallel.go` 的首个 hunk 为 `@@ -209,0 +210,9 @@`，即 `:1-208` 零改动，未触及谓词定义与入口。
- 既有测试 `internal/gateway/seamless_parallel_test.go:33,39,53,60` 继续引用该谓词（全包测试 PASS）。

## ⑤ 门槛 diff 为 0、受保护文件 SHA 未变 —— PASS

- `git diff 16433eb..HEAD -- internal/gateway/handover.go internal/gateway/watch.go internal/cache internal/config internal/store/schema cmd/db-migrate go.mod go.sum docs/3.5.37-unattended-delivery-taskbook.md` → **0 行输出**。
- HEAD blob 与基线 blob 完全相同（`git rev-parse <base>:<f>` == `git rev-parse HEAD:<f>`）：
  - `docs/3.5.37-unattended-delivery-taskbook.md` `68347119cf587f0b0982fec28cc41302839c85db`
  - `internal/gateway/handover.go` `5aa5a866279208d7ac13fe65e96253904abb8ecf`
  - `internal/gateway/watch.go` `b5340bc4b0204841ee754dd2a35b1443e9a2be58`
  - `internal/cache/gc.go` `a4c104dcd9f48870a3d11767366a84b82e907595`
  - `internal/cache/recovery.go` `cc8fb7b37c03531815a7ed2e9245ffcdc423ded4`
  - `internal/config/config.go` `2291fefc710eeb68ec7d1ecab8edb3b2704f3c92`
  - `internal/gateway/stream.go` `01073b72ecd516977b269b0bc7c1fe468f5d8912`
- 工作树文件 SHA-256（实测 `sha256sum`）：任务书 `0e270edc…e19874`、handover.go `4a267ebc…44fad92a`、watch.go `2aee8480…b5e9c5b094be`、gc.go `f09893ef…d5b66445`、recovery.go `d0322908…a14653b419f522a4f59770a24321b52a68`、config.go `ff26a9f9…6d68df`、stream.go `d8b3dceb…8c6113`。

## ⑥ 独立实跑 `go test ./internal/gateway -count=1` —— PASS

```
CMD=go test ./internal/gateway -count=1
HEAD=001d65586f6e5faca721999aa449cbb928edb148
RC=0  ELAPSED=236s
ok  github.com/zggnh12345/mirror-lens/internal/gateway  236.100s
```

无 `--- FAIL` / `FAIL` / `panic` 行；日志 `stage-evidence/p2a/full-gateway-test.log`。同 HEAD 附带门禁：`gofmt -l`（4 个改动文件）无输出 RC=0；`go vet ./internal/gateway` RC=0；`go build ./internal/gateway` RC=0。

## 观察项（非 P2-A 子门阻断）

- `classifyDeliveryBackend`（`temp_area.go:40-49`）仅被 `p2a_delivery_test.go:436-444` 引用，生产分流仍由既有 `stream.go:211` / `parallel.go:60,67` 承担；未发现 P2-A 新增第二套资格路径。
- §7.4 冻结用例 `TestHTTP2NoHijackAbortAndOrdering` 全仓不存在（G5 前置缺口，非 P2-A 引入；`stream.go` 与 `abortconn.go` 本提交未改，HTTP/2/无 Hijack 行为不变）。

## 结论

**PASS** —— 六项逐条核对均满足冻结契约 §5.2 / §3.6–3.8 / §3.11；P2-A 提交 `001d655` 可作为 G2 子门证据。上述观察项不构成 P2-A 阻断，但须在 P3/G5 继续跟踪。
