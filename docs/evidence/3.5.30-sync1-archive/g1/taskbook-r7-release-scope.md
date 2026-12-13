# 任务书 R7：3.5.30 发布范围（唯一生效的冻结候选文本）

状态：**候选发布范围（2026-12-13 修订）**。本文件是本次发布范围的唯一生效任务书；
R5、R6 保留为历史依据，其未被本文本显式修订的条款继续有效并作为本文件的组成部分。
本文本明文吸收/引用或修订的条款如下：

- R5：§0 基线实证、§1（P1 精确范围与认证取消仲裁 R14）、§2（P2/P3 准入、身份、namespace）、
  §3（Session/锁）、§4（除末句外全部保留）、§5（指标）、§6（G4 按本文本 §4 修订）、
  §7（身份 manifest，按本文本 §7 的 mode 编码）、§8（R01–R22 断言不变；R23/R24 按本文本 §5 改判）、
  §9（G0/G4/G6 按本文本 §4 修订）、§10（白名单，按本文本 §6 修订）、§11（版本/制品）、§12（Finding 映射）。
- R6：无独立条款；meta v2 已完整并入本文本 §3。
- `docs/g6-performance-contract.md` 是本文件 §2–§4 的展开说明，冲突时以本文件为准。

R5 §4 末句「checkpoint 写盘先行、reader done 屏障、撤 meta 优先」按如下处理：
**reader done 屏障与撤 meta 优先保留**（代码 `stream.go` 的 reader done 屏障、
`recovery_slots.go` 的 `revokeRecoveryMeta`）；「checkpoint 写盘先行」废止，由本文本 §2 替代。

R01–R22 的安全/完整性断言不变；R23/R24 按本文本 §5 改由正式 G6/G8 覆盖，
R5 §8 其余测试映射继续有效。本文本未显式修订的 R5/R6 条款均不因本文件而失效。

## 1. 修订背景

R5 §4 的「checkpoint 写盘先行」与本轮产品选择（下载热路径不插周期持久化屏障、
1s/64MiB 尽力保存进度）冲突；R5 §6/§9 的 G4「gofmt 空」与 G6「20 样本、固定 8MiB/64MiB」已过期。

## 2. 数据流与持久化（替代 R5 §4 末句）

- 下载正文热路径**不做周期性** data/meta/dir fsync，也不等待后台 checkpoint；
  每累计 1s 或 64MiB 调 `SaveProgress`（只写页缓存，`doSync=false`）。
- **唯一例外**：第一次建立进度槽时（可能是正文累计 1s/64MiB 后的第一次
  `SaveProgress`，也可能是此前没有任何进度点时失败/短 EOF 触发的第一次
  `Checkpoint`），会写临时 meta、`fsync`、rename，并对恢复目录 `dirsync`
  （每对象一次，不在每个窗口重复）。
- 失败/短 EOF 执行最终 `Checkpoint`：data 用 `fdatasync`，meta 槽写入后 `fsync`；
  若进度槽已存在，meta 是既有文件的原地写入，不做 rename，因此不额外目录 sync。
- 成功完成不额外 checkpoint：调用方先校验全文 SHA；`Publish` 再校验长度与
  `sess.hashed`，chmod 0444 后执行一次完整 `fsync`（同时覆盖数据与元数据）、
  rename、源/目标目录 sync，之后 `Drop()` 清理 meta/.part/.tmp。
- 崩溃语义降级为「最多丢最近 ≤1s 或 ≤64MiB 进度」；不做 durable window 承诺，
  不做崩溃后精确 16MiB 保证。内容正确性仍由 prefix SHA + 全文 SHA + 身份强校验保证。
- R5 §4 其余条款（去重目标实际 FD 校验、原子索引、no-store/错误头、H2 终止断言、
  错误/取消/预算/低盘事件表、reader done 屏障、撤 meta 优先）全部保留。
- `panic(http.ErrAbortHandler)`、零起最多一次、客户端 Range/HEAD 准入等不变。

## 3. meta v2、恢复读口径与槽规则（替代 R6）

meta 容器为 2×64KiB 槽，`RecoveryVersion=2`；顶层含 `have`、`prefix_sha256`、
`samples`（0–8 条），且 `have/prefix_sha256` 必须等于末条 sample。每条 sample 含
`have`、`prefix_sha256`、`updated_unix`。不存 URL/ETag；最坏现实输入 3897B（上限 16384B）。

读取规则：

- 两个有效槽必须 `epoch/dev/ino` 一致；`seq` 取最大者。
- 两槽 `seq` 相同即 `conflicting slots`（无论内容是否相同）；`epoch/dev/ino` 不一致同样拒绝。
- 同一会话的合法回退由 `writeMetaAfterClamp` 写入 `seq+1`、`have` 更小的另一槽；
  这**不得**被双槽冲突检测判坏（`internal/cache/recovery_slots.go` 只以 `epoch/dev/ino+seq` 判代际）。
- 从 `samples` 末条向前找 `have ≤ 实际文件长度` 的点；取到后把文件截到该点。
- **只验证所选点**的前缀 SHA；所选点哈希不符即丢弃全部进度、整份重下，不再尝试更旧点。
- 文件比记录长：截断到所选点；文件比所有点短：丢弃进度整份重下。
- meta 缺失/损坏/版本未知/身份不符：丢弃进度整份重下，不报错、不硬续。
- 旧端读 v2：安全降级为整份重下；新端读 v1 单点：兼容接受。
- Load 成功时会重读前缀重建 SHA，并对 data `fdatasync`、meta `fsync`、恢复目录 `dirsync`。

## 4. 门禁口径修订

### G0

在不可变基线 `1ee450...` 上重跑并归档 build/vet/test/race（`TMPDIR=/tmp`、`CGO_ENABLED=1`），
输出 `g0/g0-rerun.log`。默认 btrfs TMPDIR 的两个 config 权限测试差异仍按文件系统语义记录。

### G4

- 命令：`go build ./...`、`go vet ./...`、`gofmt -l .`、`go test -count=1`、`go test -race -count=1`。
- **gofmt 门以 `gofmt -l .` 输出为空为准**，不得只看退出码；日志必须显示空输出。
- 具名 R 集 `-count=20` 必须包含：`TestRecoveryLoadRewindThenContinueProgress`、
  `TestRecoveryRewindAfterTruncatedTailServesFull`、`TestRecoveryMetaSizeBoundV2`、
  `TestRecoveryLoadAcceptsV1SinglePoint`。

### G5

真实 TCP 256MiB：中断→续传 200/全文 SHA；篡改残点→整份重下 200/全文 SHA；
两者均断言完成后 meta/part 清理。结果为 `CONTROLLED_PASS`（受控单源，非生产）。
H2 TLS/ALPN reset 由 R04 单测覆盖，不在 G5 重复声明。

### G6

- 正式标准：`harness/formal/CRITERIA-v4.md`（SHA `eab5b32…`），阈值未移动。
- 对象：31B、8MiB、64MiB、256MiB；并发 1/3/8；每侧每单元 24 样本，两轮。
- 历史 `msv2` FAIL（采集器 ENOENT 竞态）、`msv2c` FAIL（并行复核干扰）、
  `msv2d` FAIL（成功路径重复整份 fdatasync 的尾延迟）均原样保留；
  修复后正式 campaign 为 `sync1`（两轮 0 failure、独立复算一致）；`msv2e` 为旧冻结 `e1cd9ad1…` 的历史 campaign。

### G8

- 离线：rollback 脚本白名单/dry-run/apply/purge-locks 合成测试。
- 实机：3.5.30 写入完整 blob + 中断残点 → 停服 → 3.5.29 在同一数据副本启动并读回；
  恢复目录不变。仅覆盖单源停机降级。

## 5. 测试口径变更清单（R5 §8 调整）

| 旧测试 | 处理 | 新语义覆盖 |
|---|---|---|
| `TestColdStreamAsyncDurableWindowBackpressure` | 删除 | `TestColdStreamNoPersistenceBarrierDuringBody` |
| `TestColdStreamAsyncDurableWindowFailureDrains` | 删除 | 最终 `Checkpoint` 失败路径（`TestRecoveryPublishDirSyncFailureNoIndex` 等） |
| `TestColdRecoveryFirstCheckpointOverlapsRemainingBudget` | 删除 | `TestColdRecoveryProgressPointAtByteThreshold/TimeThreshold` |
| `TestColdRecoveryByteBoundaryAndEOFFlush` | 改写 | `TestColdRecoveryShortEOFFinalFlush` |
| `TestColdRecoveryPredictiveCheckpointSkipsFinalHalfBatch` | 删除 | 无预测 checkpoint；进度点由阈值驱动 |
| `TestColdRecoveryPredictiveCheckpointAfterFirstBatch` | 删除 | 同上 |
| R23 `TestRecoveryPerf` | 改由正式 G6 覆盖 | `sync1` 两轮 240/侧；TTFB/恢复零字节等由 `TestColdRecovery*` 单测补充 |
| R24 `TestRollback` | 改由 `scripts/test_rollback_3_5_30.sh` + G8 实机覆盖 | 合成树 dry-run/apply/purge-locks + 3.5.29 读回 |

新增回归：

- `internal/cache/recovery_test.go`：`TestRecoveryLoadRewindThenContinueProgress`（回退后继续写进度 + checkpoint + 重启再读）；
  `TestRecoveryLoadAcceptsV1SinglePoint`；并修正旧测试第三段忽略 `err`。
- `internal/gateway/blob_recovery_performance_test.go`：`TestRecoveryRewindAfterTruncatedTailServesFull`
  （丢尾回退续传必须 200 + 落索引，不得 507）；`TestRecoveryTargetRelayableCandidatePolicyMissing`
  （恢复链候选源 `ErrPolicyMissing` 可接力，官方 `sourceID=0` 不可接力）。
- `internal/cache/recovery_meta_size_test.go`：`TestRecoveryMetaSizeBoundV2`。
- 旧 `TestRecoveryLoadResumesFromOlderVerifiedSample` 保留 Load 回退断言。

## 6. 生产修改白名单（修订 R5 §10）

在 R5 §10 基础上：

- 新增 `internal/cache/recovery_slots.go`（v2 双槽容器；R5 白名单遗漏）。
- 新增 `internal/cache/recovery_meta_size_test.go`、`blob_recovery_progress_test.go` 及 R7 §5 列出的测试。
- 新增 `scripts/rollback-3.5.30.sh`、`test_rollback_3_5_30.sh`、`gen_candidate_identity.py`、
  `g4_named_tests.sh`、`g8_downgrade_e2e.py`（均已入树）。
- 恢复基线文件 `internal/g6fserver/main.go`（此前隔离副本误删；内容与基线一致，不构成 delta）。
- 其余沿用 R5 §10；仍不改 main.go、Schema、Epoch、完整 CacheKey、Dockerfile、go.mod/sum、
  redirect trust、配置默认值、代理/网络。

## 7. 候选身份（修订 R5 §7）

- 隔离候选树 `ms-tree` 排除 `docs/evidence/**`、`.git/**`、`dist/**`、`build/**`、
  `*.tar`、`*.bin`、`cache/**`；纳入源码/脚本/文档的受控扩展名。
- manifest 每行 `<relpath> <mode> <sha256>`；`<mode>` 固定编码为 `100755`（任一可执行位）
  或 `100644`，与 umask/检出权限无关；删除项为 `<relpath> D -`。
- `candidate_code_digest` = 逐行 manifest 的 SHA-256；两次生成必须逐字节一致。

## 8. 冻结与发布判定

满足以下全部条件才可写冻结记录：

1. G3 独立复核最终摘要（含回退修复、成功路径不 checkpoint、新增回归）PASS。
2. G1 第二份独立复核覆盖本 R7 与 `docs/g6-performance-contract.md`，并出具冻结记录
   （任务书 SHA、冻结清单 SHA、复核人/日期）。
3. G4 在最终摘要上重跑且 `gofmt -l .` 为空；G5/G6/G8 在最终二进制/树上重跑。
4. `SHA256SUMS` 覆盖 `g0/…/g8/`、`release/` 全部文件并在本包内自检通过。
5. 发布说明明确「本地候选就绪 ≠ 已提交/已推送/已部署」。

未满足前，状态只能是 `LOCAL_CANDIDATE_READY` 或更低，不得称 PUBLISHED/DEPLOYED。
