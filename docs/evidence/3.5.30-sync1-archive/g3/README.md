# G3 代码复核（sync1 最终候选）

## 结论：READY（2026-12-13）

- 复核任务：`deleg_6bf5fcca` task-0（独立只读复核），结论 **READY**，`blockers=[]`。
- 复核对象：候选身份 `e67166f71843fa00552df26859f7093a27f91336e84333fe0f3728a601f17de0`，930 文件、0 删除；harness `code_digest.cand = 68d79b6f2715cb19682be950f59da66f4f9a7bdae2c0e1c6b4c8c96f97f40a07`。
- 相对 relay 候选 `c1f19936…` 的唯一代码改动：`internal/cache/recovery.go` 的 `Publish` 用 `doPublishDataSync` 替代真实 `fdatasync`；生产不再发该 syscall，随后 `doMetaSync` 的完整 `fsync` 同时覆盖数据与 chmod 元数据。`doPublishDataSync` 仍调用故障注入 seam，`data-sync` 测试仍有效。
- 现有 `TestRecoverySessionPublishOwnsInodeAndSeals` 故障矩阵、`source-dir-sync`/`dir-sync` 发布后断言、stale meta fail-closed、长度/SHA 校验均未改。

### relay 修复复核结论

- `recoveryTargetRelayable` 的 `isTerminalTargetError` 前置守卫先于一切判定：
  父取消/scope 耗尽/budget/本地出口/超大保持最高优先级。
- 纯 `ErrPolicyMissing` 的官方目标（`sourceID=0`）恒不接力；候选源只在预规划 target 列表内
  `continue`，不虚构目标、不跟随被拒 Location；全文 SHA 强校验保留，无目标成功即 502 fail-closed。
- 恢复循环每轮复查 `r.Context()`，restart 最多零起一次，无无限循环；`lastErr` 对外仍返回 502。
- 新测试 `TestRecoveryTargetRelayableCandidatePolicyMissing` 有鉴别力且定向实跑 PASS；
  合并进 `blob_recovery_performance_test.go` 符合 R7 §6 白名单，没有新增独立文件。
- `scripts/g4_named_tests.sh` 的 G/C/D 用 `if/then/else` 捕获，末尾 PASS `exit 0`、FAIL `exit 1`；假绿已消除。

### 非阻断观察

- Publish 的真正持久化屏障现在是 `doMetaSync`（`f.Sync()`），但故障矩阵没有 `meta-sync` 注入用例；现有 `data-sync` 用例注入到生产路径中不再产生 syscall 的 `doPublishDataSync`，验证的是“seam 失败能在 rename 前中止”。建议后续补一个 `metaSync` 故障用例。
- `sourceID>0 && ErrPolicyMissing` 末尾分支理论上可绕过 `isRelayableTargetError` 的 localError 守卫；当前无生产者这样包装，暂不可达。
- `lastErr` 可能被后续候选策略错误覆盖，仅观测层丢失首要故障，内容正确性不受影响。
- `LIST_RC` 计算后不参与最终 PASS 判定；`go test -run` 无匹配测试会返回 0。

## 历史结论（不覆盖本轮）

- relay 候选 `deleg_bc39e73c`：READY；最终6 `deleg_919e2a66`：READY_TO_FREEZE。
- 早期 `ml3530-planning` 反例复核「暂不冻结」；独立实现复核 `CONDITIONAL`。
