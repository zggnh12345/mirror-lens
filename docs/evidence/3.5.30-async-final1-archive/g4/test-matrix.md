# §8 测试矩阵映射（ms-tree 最终树 async-final）

- 实跑：`named-count20-gateway.log`（51 个测试名 ×20 轮 = 1020 RUN，全 PASS）
- 实跑：`named-count20-cache.log`（21 个测试名 ×20 轮 = 420 RUN，全 PASS）
- 实跑：`named-count20-gateway-delta.log`（5 个增量测试函数 ×20 轮 = 100 RUN，全 PASS）
- `-list` 落位：`named-list.log`（28 个 R 具名测试）
- 全仓：`g4-final.log`（build/vet/gofmt/test/race 全 RC=0）
- 身份：`candidate-manifest.txt` / `candidate-digest.txt` = `df4715…`（930 文件、0 删除；mode 固定 100644/100755）

| 需求 | 本树对应测试 | 证据 | 状态 |
|---|---|---|---|
| R01 | `TestR01P1RelayClassification` `TestR01_OfficialCrossOriginRedirectDeniedWithoutTrust` | count20 | 覆盖 |
| R02 | `TestR02P1NoInventedFallback` `TestR02_NoReauthSkipsTokenFetch` | count20 | 覆盖 |
| R03 | `TestR03ColdStreamCreatesRecovery` `TestR03CrossRequestColdRecoveryResume` | count20 | 覆盖 |
| R04 | `TestR04H2EndToEnd` `TestR04H2AbortHandler` `TestR04_OfficialToCDNStripsCookie` `TestR04_BackToOfficialStripsCookie` `TestR04_TokenCrossOriginRedirectRejected` | count20 | 覆盖 |
| R05 | `TestR05RecoveryClaimBoundary` | count20 | 覆盖 |
| R06 | `TestR06LegacyProvisionalImport` | count20 | 覆盖 |
| R07 | `TestR07CrossSourceRangeRecovery` `TestR07CrossSourceRangeValidation` | count20 | 覆盖 |
| R08 | `TestR08NoCrossOriginValidators`（另有 OuterTenHopGuard 等非 R 命名） | count20 | 覆盖 |
| R09 | `TestR09HaveZeroFullResponses` | count20 | 覆盖 |
| R10 | `TestR10RestartRequired` | count20 | 覆盖 |
| R11 | `TestR11NoStoreAndEncodingBounds` `TestR11_VerifyCredentialCarriesLogicalUpstreamSnapshot` | count20 | 覆盖 |
| R12 | `TestR12DigestMismatchNoSuccessAndNoStore` `TestR12PublishDedupRejectsCorruptTarget` | count20 | 覆盖 |
| R13 | `TestR13PerTargetAuth` | count20 | 覆盖 |
| R14 | `TestR14AuthCancelArbitration` | count20 | 覆盖 |
| R15 | `TestR15RevokeBeforeDispatch` | count20 | 覆盖 |
| R16 | `TestRecoveryLocksBusyErrorUnsupportedAndRelease` `TestRecoveryLocksCrossProcessSingleWriter` | count20(cache) | 等价覆盖（非 R 命名，R7 §5 认可） |
| R17 | `TestRecoveryCheckpointCrashPoints` | count20(cache) | 等价覆盖（非 R 命名，R7 §5 认可） |
| R18 | `TestRecoverySweep*`（含 namespace 委派） | count20(cache) | 等价覆盖（非 R 命名，R7 §5 认可） |
| R19 | `TestR19DiskAndBudget` | count20 | 覆盖 |
| R20 | `TestPartialBindsCurrentSource` `TestPickPartialRejectsOtherSource` `TestStreamSwitchByDigestOnly` `TestStreamSwitch200FirstBlockBeyondSent` `TestStreamExhaustMidBodyDropsPartialAndCache` `TestKeepPartial*` | 全仓 test | 等价覆盖（旧负例，非 R 命名） |
| R21 | `TestR21P1Headers` | count20 | 覆盖 |
| R22 | `TestR22RecoveryMetricsIncrement` | count20 | 覆盖 |
| R23 | R5 的 `TestRecoveryPerf` 未单独保留；由正式 G6 `async-final`（两轮 240/侧）+ `TestColdRecovery*` 覆盖 | `../g6/` | R7 §5 改由 G6 覆盖 |
| R24 | R5 的 `TestRollback` 由 `scripts/test_rollback_3_5_30.sh` 离线合成 + G8 实机读回覆盖 | `../g8/` | R7 §5 改由 G8 覆盖 |

## 备注

- R16/R17/R18 用非 R 前缀命名，靠 `-run '^(TestRecoveryLocks|TestRecoveryCheckpointCrashPoints|TestRecoverySweep)'` 实跑。
- R7 指定的增量回归已全部纳入 `-count=20`：cache 侧由 `TestRecoveryLoad*` 与 `TestRecoveryMetaSizeBoundV2` 覆盖，gateway 侧 delta 日志含 5 个函数（进度点 Byte/Time、热路径无屏障、丢尾回退、短 EOF 最终 Checkpoint）×20。
- 本轮删除/改写 6 个旧 durable-window 契约测试（32MiB 窗口/背压/预测 checkpoint），与主流语义冲突，属 R7 §5 明示的**测试口径变更**。
- 最终 G4（`g4-final.log`）对应 `candidate_code_digest=df4715…`；旧 final6（`e1cd9ad1…`）、final3（`83ec6abd…`）与旧原型（`2d3b79d6…`）以 `legacy-*` 保留。
- 成功完成不额外 `checkpoint` 由 `TestRecoveryRewindAfterTruncatedTailServesFull`、`TestRecoveryInterruptedTailFinalCheckpoint`、`TestColdStreamNoPersistenceBarrierDuringBody` 与全仓 gateway 套件覆盖；增量集以 `-count=20` 重复。
