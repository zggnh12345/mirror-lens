# G3 代码复核

## 结论：PASS（最终树，2026-12-12）

- 阶段 1（`deleg_ac8c3571`）：回退槽修复 PASS。
- 阶段 2（`deleg_c500fbb2`）：最终树 PASS，blocker 为空。

### 阶段 1：回退槽冲突

- `recovery_slots.go` 只以 `epoch/dev/ino` 相同且 `seq` 不同作为同一会话连续代际；
  `readRecoveryContainer` 取 `seq` 最大者。
- `writeMetaAfterClamp` 仅在 Load 前缀 SHA 通过后调用（`recovery.go`）；
  `writeMetaInternal` 仍以 `!allowRewind` 拦截普通 `Checkpoint/SaveProgress` 回退。
- 负向对照：副本恢复旧 Have 单调性判定后，cache 复现 `conflicting slots`、
  gateway 复现 `507 恢复检查点失败`；候选树两测试均 PASS。

### 阶段 2：成功不 checkpoint

- `retErr == nil` 只在 `readBody` 精确消费 `total`（或重启完成）后可达；
  随后 `tryRecovery` 校验全文 Digest，`Publish` 执行 data `fdatasync`、
  chmod 0444 后完整 `fsync`、长度/SHA 状态校验、rename、源/目标目录 dirsync，
  最后 `Drop` 清理。不存在未同步发布。
- 中断、短 EOF、ctx 取消、协议错误进入 `checkpoint`；no-store 与写/checkpoint 失败
  （`*recoveryFailure`）跳过 checkpoint 并丢弃；协议错误保留进度。
- v2 写入恒为 version 2；校验限制 `samples<=8`、严格递增、顶层 `have/prefix_sha256`
  等于末条；v1 读取为有意兼容。Load 选最新可覆盖点、验前缀、截尾；
  无覆盖点或哈希不符返回无恢复点，由调用方 Drop 重下。
- 复核命令：cache 全包 `ok 2.392s`、gateway `TestRecovery` `ok 0.329s`、
  race 定向 `ok 1.533s`、meta size `3897B` PASS；11 项 gateway 定向测试 PASS。
- 结论：`blockers: []`。

### 非阻断观察（不阻止发布，记录为已知边界）

1. **Publish 失败会丢弃可续传的完整 part**：rename 前失败时 `Drop` 删除已完整
   part/meta，下次需整份重下；无错误清理，rename 后目标为已校验无索引孤儿。
2. **saveProgress 失败会中止请求**：`coldRecovery.append` 返回其错误并被包装为 507，
   属可用性/效率问题，不影响内容正确性；冷流降级为普通透传。
3. **零增量失败 checkpoint 为空操作**：刚 SaveProgress 后立即短 EOF，`since==0`
   使最终 checkpoint 直接返回，最新点仍非持久；在文档化“最多丢 ≤1s/64MiB”内。
4. **Load 只探测最新覆盖点**：该点前缀哈希不符即丢弃全部进度，不再试更旧点；
   符合 R7 §3，内容安全。
5. **校验接受 v1**：手工构造 `v1+samples` 会被重写为 v1；仅本地文件，正常写入恒 v2。

## 历史材料（12-11 原候选，不覆盖本轮）

- `ml3530-planning` 反例复核「暂不冻结」；独立实现复核 `CONDITIONAL`。
- 这些结论不覆盖 `ms-tree` 的 v2/进度语义。
