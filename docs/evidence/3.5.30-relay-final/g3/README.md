# G3 代码复核

## 结论：最终 relay 候选 READY（2026-12-13）

- 复核任务：`deleg_bc39e73c`（独立 leaf 复核），结论 **READY**，`blockers=[]`。
- 复核对象：最终候选身份 `c1f199363462ddd60651f81857a62474ffdcc4c9a8a1627dea9d4f757e5b5d47`，
  930 文件、0 删除；A/B 两次 manifest 逐字节一致，三处变化文件 SHA/mode 与清单一致。
- 相对旧冻结 `e1cd9ad1…` 只改三处：`blob_recovery.go a1c26fef…`、`blob_recovery_performance_test.go 0f7fb036…`、
  `scripts/g4_named_tests.sh 4371d913…`，mode 分别 `644/644/755`。

### relay 修复复核结论（file:line 见 `deleg_bc39e73c` 原始结果）

- `recoveryTargetRelayable` 的 `isTerminalTargetError` 前置守卫先于一切判定：
  父取消/scope 耗尽/budget/本地出口/超大保持最高优先级（`blob_recovery.go:328-336 → 276-294`）。
- 纯 `ErrPolicyMissing` 的官方目标（`sourceID=0`）恒不接力；候选源只在预规划 target 列表内
  `continue`，不虚构目标、不跟随被拒 Location；全文 SHA 强校验保留，无目标成功即 502 fail-closed
  （`blob_recovery.go:917-931`、`:803-809`、`:462-467`）。
- 恢复循环每轮复查 `r.Context()`，restart 最多零起一次，无无限循环；`lastErr` 对外仍返回 502。
- 新测试 `TestRecoveryTargetRelayableCandidatePolicyMissing` 有鉴别力且定向实跑 PASS；
  合并进 `blob_recovery_performance_test.go` 符合 R7 §6 白名单，没有新增独立文件。
- `scripts/g4_named_tests.sh` 的 G/C/D 用 `if/then/else` 捕获，末尾 PASS `exit 0`、FAIL `exit 1`；
  模拟 `G=1` 实测 `rc=1`，假绿已消除。
- 与 R7 §2/§3/§6/§7/§8 无功能冲突；门槛未移，持久化/完整性未削弱。

### 非阻断观察

- `sourceID>0 && ErrPolicyMissing` 末尾分支理论上可绕过 `isRelayableTargetError` 的 localError 守卫；
  当前无生产者这样包装，暂不可达。
- 官方错误若同时 wrap `ErrPolicyMissing` 与 redirect sentinel，会经 sentinel 分支接力，属既有 redirect 语义。
- `lastErr` 可能被后续候选策略错误覆盖，仅观测层丢失首要故障，内容正确性不受影响。

## 历史结论：PASS（最终树 v2/进度语义，2026-12-12）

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
