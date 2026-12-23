# P2-A 实施总结：并行预取与顺序交付分离

- 仓库：`/opt/data/cache/scratch/ml-3.5.36/repo`
- 基线 HEAD：`16433eb`（P1-b 终审 PASS）
- 提交 SHA：`001d65586f6e5faca721999aa449cbb928edb148`（`fix(3.5.37): P2-A 预取与顺序交付分离`，工作树干净）
- 任务书：`docs/3.5.37-unattended-delivery-taskbook.md` R0.2，SHA-256 `0e270edcbe44de88eba4d859a1b29f6ce46fc2501dcbe0bc55fec7e351e19874`（未改）
- 允许写范围实测：`git diff --stat 16433eb..HEAD` 仅 `internal/gateway/parallel.go`、`internal/gateway/delivery_loop.go`（新）、`internal/gateway/temp_area.go`（新）、`internal/gateway/p2a_delivery_test.go`（新）；`internal/cache/recovery.go`、`internal/config/`、Schema、任务书、`handover.go`/`watch.go` 门槛数值均未改。

## 1. 迁移对照表（旧直写点 → 新交付循环点）

| 旧行为（16433eb） | 新交付循环点（001d655） | 语义守恒 |
| --- | --- | --- |
| `parallel.go:398-425` 第 0 段 `out.Write(buf[:wn])` + `part.WriteAt(buf[:nr], got)` 直写，缓冲 64KiB | `parallel.go:422` `loop.submitOwnerBlock(buf[:nr], got)` → `delivery_loop.go:96`；仍按 64KiB 读、立即写 `.part` 与客户端并 Flush | 边读边写首字节（T18）；`flushUntil` 扣留、`lastOut` 看门狗、单一 `.part` writer 不绕过交付循环 |
| `parallel.go:241-245`、`577-586` `hold=tailHold(total); flushUntil=total-hold` | `delivery_loop.go:69` `writeClient(p, limit)`：正常块限 `flushUntil`，`deliverTail()` 限 `total`；`parallel.go:498` 调用 `loop.deliverTail()` | 整份哈希通过前至多交付 `flushUntil`，失败仅短响应；通过后放行尾部 |
| `parallel.go:1130-1131` `io.NewOffsetWriter(part, off)` 并发写共享 `.part` | `parallel.go:393-400` `area.create(i, off, length)` + `g.parChunkInto(..., seg.file, 0, ...)` → `parallel.go:1117` `io.NewOffsetWriter(dst, dstOff)`，dst=临时段文件、dstOff=0 | Worker 只写临时区，禁 `WriteAt` 共享 `.part`/Recovery；既有 `parChunk` 调用方（midfill/单测）经 `parallel.go:1009` 委派保持原行为 |
| `parallel.go:313,324,388,455` `dones[i] <- err` 单缓冲 channel 顺序回读 | `temp_area.go:175` `notifyComplete(segmentID, generationID, actual)` 幂等事件 → `delivery_loop.go:181` `deliverInOrder()` pending 按序消费 → `commitEligibleSegment` 64KiB 块写入 `part`/`out` → `markCommitted` | 乱序完成按序交付；重复 `(segmentID, generationID)` 通知不重复提交；失败立即中止 |
| `parallel.go:483-511` 整份回读 SHA-256 校验与发布 | 保留原位（`parallel.go:465-495`），`abort`/`drop` 之外由 `defer area.cleanup()`（`parallel.go:217`）清理临时区 | 整份 SHA-256 是最终可信边界，校验通过才发布，语义不变 |
| 无独立临时区 | `temp_area.go`：`Downloading→Complete→Eligible→Committed` + `Failed`/`Discarded` 旁路，单代次 `p2aGenerationID="gen-p2a-0"` 占位、事件字段已就位 | 供 P2-B 代次化/预算账本；`Complete` 仅表长度完整，非密码学验证 |

## 2. 临时区路径与 Recovery 分离证明

- 独立临时区根：`<cacheRoot>/parallel-temp/<generationID>/seg-%04d.tmp`（`temp_area.go:16,98,132`）；P2-A 代次 `gen-p2a-0`（`temp_area.go:12`）。
- 受保护目录：`cache.Store.PartialPaths` → `<cacheRoot>/partial/<40hex>.part`；Recovery Session → `<cacheRoot>/blob-recovery-v1/*`（`internal/cache/recovery.go:27`）。
- 构造时 `newTempArea` 用 `pathWithin` 双向断言临时区与 `partial`、`blob-recovery-v1` 无包含关系（`temp_area.go:81-106`）；段文件非 `.part` 后缀；`create` 拒绝重复段号防双写（`temp_area.go:123`）。
- P2-A 并行路径不持有 Recovery Session，不调用 `rec.append`；`rec.append` 仍由普通/恢复单流路径（`stream.go:1187`）独占。新代码零 `WriteAt` 指向 Recovery 文件：`grep -n "WriteAt" internal/gateway/temp_area.go internal/gateway/delivery_loop.go` 见 `delivery_loop.go:56`（`writeAtFull` 仅作用于唯一 `.part` 句柄）与测试文件。
- 双资格三分：`classifyDeliveryBackend`（`temp_area.go:40`）区分 `deliveryClassRecovery` / `deliveryClassNormalCacheable` / `deliveryClassPassthrough`，临时区仅服务普通可缓存类；具名测试 `TestP2ATempAreaPhysicalSeparation` 覆盖。

## 3. TTFB / T18 证据

- `TestFrontierStreamsBeforeWholeSegmentComplete`（`p2a_delivery_test.go:118`）：构造 `p2aStallSrv` 在第 0 段写出 128KiB 后挂起上游正文，用 `p2aStreamRecorder` 实时截获客户端每次 Write。断言：挂起期间客户端已收到首批连续字节（<128KiB，无整段缓冲），放行后完整响应逐字节等于正文、SHA 与缓存条目一致、临时区与 `.part` 清理完成。
- 子断言 `TailHoldDelaysLastBytesUntilVerify` 挂 T18 入口（`p2a_delivery_test.go:176`），并有独立具名入口 `TestTailHoldDelaysLastBytesUntilVerify`（`:246`）：TailVerify 开时 `tailHold=min(total/8,1MiB)`，成功路径发完整正文并发布 `verified` 缓存；尾部破坏时客户端最多收到 `total-hold` 字节且前缀连续、不发布缓存、临时区清理。
- `TestP2ADeliveryLoopFlushUntil`（`:366`）：校验前 `stored=1024, delivered=896(=flushUntil)`，放行尾部后 `delivered=1024`，直接证明 §3.11 扣留语义。
- 内部落盘等价性：`TestP2AInternalDiskEquivalence`（`:252`）断言发布 blob 与旧段布局（第 0 段 `WriteAt(0..firstLen)`，其余 `NewOffsetWriter(part, i*chunk)`）逐字节一致，缓存索引 `SHA256/Size/Verify` 一致。另在 scratch 独立 worktree `16433eb` 与 P2-A 工作树跑同一 A/B 探针（9MiB fixture，TailVerify=true），实测两侧完全一致：`code=200 bodyLen=9437184 pubLen=9437184 bodySHA=pubSHA=entrySHA=5442747d5b57527d04199d7fae7335a74332192c51d3101fe01a913934719294 entryVerify=verified`（探针文件为临时文件，已删除；worktree 已移除）。

## 4. 测试结果（实际执行）

| 命令 | 结果 |
| --- | --- |
| `/opt/data/cache/scratch/toolchain/go/bin/gofmt -l .` | 空输出，RC=0 |
| `go vet ./...` | RC=0 |
| `go build ./...` | RC=0 |
| `go test ./internal/gateway -count=1` | `ok github.com/zggnh12345/mirror-lens/internal/gateway 237.069s`，ELAPSED=238s，RC=0 |
| `go test -race -count=1 -run 'TestFrontierStreamsBeforeWholeSegmentComplete\|TestTailHoldDelaysLastBytesUntilVerify\|TestP2A' ./internal/gateway` | 7 项 + T18 子断言全 PASS，3.160s，无 race |

新增具名测试（均位于 `internal/gateway/p2a_delivery_test.go`）：
`TestFrontierStreamsBeforeWholeSegmentComplete`（T18）、`TestTailHoldDelaysLastBytesUntilVerify`（挂 T18）、`TestP2AInternalDiskEquivalence`、`TestP2AOrderedDeliveryOutOfOrderCompletion`、`TestP2ADeliveryLoopFlushUntil`、`TestP2ATempAreaPhysicalSeparation`、`TestP2ATempAreaFailureAndDiscardBypass`。

## 5. 让行谓词仍在的 grep 证据

```
$ grep -n "seamlessHandoverCandidate" internal/gateway/parallel.go
51:// seamlessHandoverCandidate 判断本次冷请求是否应让行单流无停顿交接（A1）。
56:func (g *Gateway) seamlessHandoverCandidate(r *http.Request, plan *adapter.Plan) bool {
67:	if g.seamlessHandoverCandidate(r, plan) {
```
未引入交接、未删让行谓词、未改 `handover.go`/`watch.go` 门槛。

## 6. 已知边界（留给后续包）

- P2-A 使用单一代次占位 `gen-p2a-0`，`generation` 字段与 `(segmentID, generationID)` 幂等事件已就位；多代次隔离、写入准入、三游标与预算账本按任务书 §5.3 归 P2-B。
- 本包不引入交接（§5.2），`seamlessHandoverCandidate` 待 P3 新控制器完整接管后才单独删除。
