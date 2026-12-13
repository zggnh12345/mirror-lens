# G3 代码复核（async-final 最终候选）

## 结论：READY（2026-12-13）

- 复核对象：候选身份 `74cbaf2138ebc98f3eb34b20478c4eb13faebebdfd96b63aed7270da0c8da3ce`，931 文件、0 删除；harness `code_digest.cand = 4d288a13a8a3aef3e835bfcd569db5a121f72c1f84a2c06c53c09e5370c33a39`。
- sync1 复核：`deleg_6bf5fcca` task-0，READY，`blockers=[]`；relay 修复与 Publish 完整 `fsync` 语义继续有效。
- async 改动复核：`deleg_a4e77b49`（同一只读复核代理），最终 **READY**，剩余 blockers 为空。

## async 改动与复核结论

1. **后台进度单写者**：`SaveProgressAsync` 在同一个 `stateMu` 临界区内完成快照与入队，之后才启动 worker；`Release`/`Publish`/`Drop`/`Checkpoint`/`Load` 在改状态或读 meta 前 `waitProgress` 排空。锁序 `stateMu → asyncMu`、`stateMu → progressMu`，`progressMu` 为叶子锁；无死锁、无数据竞争。
2. **失败粘性**：后台写失败写入 `progressErr`，后续保存/发布/排空如实失败，不静默吞掉。
3. **首次建槽**：仍在 64MiB 首次真实进度点执行一次 `meta fsync + 目录 sync`；异步只移动后续槽写入，不删除该持久化屏障。
4. **Drop published 清理**：删除残留 meta/part/tmp 不额外做目录 sync。复核确认：`Publish` 已在 rename 前完成 data+meta 完整 `fsync`，rename 后并行 sync 源/目标目录；清理只删已无 part 的残留 meta，崩溃后 `Load` 对缺 part 硬失败、`tryRecovery` 降级，不构成数据/发布持久化缺口。这是清理优化，不是删除发布屏障。
5. **回归测试**：新增 `internal/cache/recovery_progress_async_test.go` 三个用例（Release 排空、失败粘性、Load 排空）；既有 `TestRecoverySessionPublishOwnsInodeAndSeals` 继续覆盖发布后 stale meta 对缺 part fail-closed。G4 全仓 test/race 与 named count20 全绿。

## 非阻断观察

- `Publish` 的真正持久化屏障是 `doMetaSync`（`f.Sync()`），故障矩阵仍缺独立 `meta-sync` 注入用例；现有 `data-sync` 用例验证 seam 失败能在 rename 前中止。建议后续补一个 `metaSync` 故障用例。
- `sourceID>0 && ErrPolicyMissing` 末尾分支理论上可绕过 `isRelayableTargetError` 的 localError 守卫；当前无生产者这样包装，暂不可达。
- `lastErr` 可能被后续候选策略错误覆盖，仅观测层丢失首要故障，内容正确性不受影响。
- `LIST_RC` 计算后不参与最终 PASS 判定；`go test -run` 无匹配测试会返回 0。

## 历史结论（不覆盖本轮）

- relay 候选 `deleg_bc39e73c`：READY；最终6 `deleg_919e2a66`：READY_TO_FREEZE。
- 早期 `ml3530-planning` 反例复核「暂不冻结」；独立实现复核 `CONDITIONAL`。
