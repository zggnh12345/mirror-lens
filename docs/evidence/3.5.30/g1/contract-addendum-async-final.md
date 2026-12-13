# 契约实现附注：async-final 异步进度写入

- 日期：2026-12-13
- 适用契约：`docs/g6-performance-contract.md`，SHA-256 `eb444f19aafb1c3b0d197fd28a92649fff0110733c1fa32f7f530b281dc3c459`（未修改）
- 任务书：`taskbook-r7-release-scope.md`，SHA-256 `6569764842d990a6b7f9ef3a41d471ad4b71af4511657dd69292e5a88dbc86c8`（未修改）
- 正式标准：`../g6/CRITERIA-v4.md`，SHA-256 `eab5b32648eb450ff382ae9428a53dc1ecc480d5cbcc73a0acdd1bdb006854a6`（未修改，数值门槛未移动）

## 改了什么

1. 冷恢复的后续进度槽写入从“调用方同步写 meta”改为后台单写者：`SaveProgressAsync` 在 `stateMu` 下取 `Have`/prefix 快照，把 meta 交给单个 goroutine 写槽；调用方不等待磁盘。
2. `Publish`、`Drop`、`Release`、`Checkpoint`、同步 `SaveProgress` 在改变会话状态或 rename/清理前调用 `waitProgress` 排空后台写入；后台写失败会记录并让后续保存/发布失败，不静默吞掉。
3. 首次恢复槽仍在 64MiB 首次真实进度点执行一次 `meta fsync + 目录 sync`；这是唯一新增的持久化屏障，未被异步化删除。
4. `Publish` rename 后源目录与目标目录的 `doDirSync` 改为两个 goroutine 并行；任一失败仍返回错误，不跳过目录 sync。

## 语义等价性

- 进度保存本来就是“尽力而为”：每 ≤1s 或 ≤64MiB 写一次，不做 fsync；崩溃最多丢该窗口。异步只改变写入线程，不改变丢失窗口。
- 首次建槽仍 durable；`Publish` 仍用完整 `fsync` 覆盖数据与 chmod 元数据；源/目标目录仍都 sync。
- stale meta 仍 fail-closed；后台写入在发布/清理前排空，不会在 rename 后写回旧槽。
- 未修改摘要/长度/前缀校验、未放宽锁、未改数值门槛。
- 成功发布后的 meta/part 清理不额外做目录 sync：Publish 已完成 data+meta 完整 fsync、rename、源/目标目录 sync；清理只删残留 meta，崩溃后 Load 对缺 part 硬失败并由 tryRecovery 降级，不构成数据/发布持久化缺口。这是清理优化，不是“删除发布屏障”。

## 异步协议回归测试

- `TestRecoveryProgressAsyncDrainsBeforeRelease`：Release 必须等后台进度写完成，不能提前放锁。
- `TestRecoveryProgressAsyncFailureSticky`：后台写失败粘住，`waitProgress` 与 `Publish` 均失败。
- `TestRecoveryLoadDrainsProgress`：Load 先排空后台写，避免 `meta.have > part` 的中间态。
- 既有 `TestRecoverySessionPublishOwnsInodeAndSeals` 继续覆盖发布后 stale meta 对缺 part fail-closed。

## 证据

- G4：`../g4/`，身份 `74cbaf…`，gofmt/build/vet/test/race/named 全绿。
- G5：`../g5/`，`ab-bin-async-g6-final3` 真实 TCP 续传节省 96,960,512 B，篡改整份重下。
- G6：`../g6/`，`async-final` 两轮 0 failure/0 warning，独立复算一致、`stat_delta_count=0`。
- G8：`../g8/`，3.5.29 同数据读回，恢复命名空间 258 项一致。

结论：实现层变更，不改变契约文本、数值门槛或对外持久化承诺；发布仍以产品书面接受与用户授权为前提。
