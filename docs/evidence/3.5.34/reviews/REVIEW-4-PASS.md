# Mirror Lens 3.5.34 G6 性能补齐与代码修复 复核报告（第 4 轮）

- 复核对象：仓库 `/opt/data/cache/scratch/ml-3.5.34/repo`，HEAD `620b097d51d94dbe34be228fb84143c175665b19`（代码 HEAD `1f63e610fe370ccf5124eb44568760d76479f728`；`620b097` 仅 docs/evidence）
- 复核方式：只读检查 + 只读命令 + `go test`（`TMPDIR=/tmp`，Go `go1.27.3 linux/amd64`）；未修改/提交任何仓库文件
- 结论：**VERDICT: PASS**（无 P0/P1 阻断；下列 P2/P3 建议修正/知悉）

## 1) 硬门槛、冻结时序与判定一致性

- 冻结先于正式采样，时序成立：
  - R0.2 文档提交 `d1fd613` 09:46:40（`PLAN-FREEZE.txt` FROZEN_AT=09:46:40），R0.2 试跑 09:46:54–09:49:12（`g6/run_g6.run.log`）。
  - R0.3 文档提交 `1e30da6` 09:53:17（`R03-FREEZE.txt` 09:53:17），R0.3 采样 09:53:28 起（`g6/run_g6_r03.run.log`）。
  - R0.4 文档提交 `1f63f70` 10:03:48（`R04-FREEZE.txt` 10:03:48，文件 mtime 10:03:44），候选测试二进制 mtime 10:03:50，R0.4 正式日志 mtime 10:07（`g6/r04-formal.log`）。正式采样均在冻结之后。
- 三份任务书 SHA-256 与 `PLAN-FREEZE.txt`/`R03-FREEZE.txt`/`R04-FREEZE.txt` 记录完全一致：
  - R0.2 `2c858dda5eba12dcec722c74170831f1c40517d6844ad5f8f526e5337d9ff71d`
  - R0.3 `e8486990ed6b5a9049d11dd5b17e3c765d162f09ef870bdc23982ff56944ba56`
  - R0.4 `578883c99f15343909ceb627a24193f470edb02dc36f0d906ce89aff013b95d1`
- 方法/判定一致（R0.3/R0.4）：`-test.cpu=1 -test.benchtime=1s -test.benchmem -test.count=1`、7 轮交错、8 个 benchmark、A/A 噪声门、24 个单侧 Mann-Whitney + Holm α=0.05；`analyze_r03.py` 实现与文档一致（精确枚举 U 分布、Holm step-down、P50/P95 线性插值、B/op 与 allocs/op 也纳入 24 项检验）。
- 口径变更透明、非事后改结果：R0.2 §4/§5 原要求 B/op、allocs/op “完全一致/任一上升即 FAIL”（`docs/3.5.34-unattended-delivery-R0.2-G6.md:18-21`），R0.3 改为 24 项显著性检验（`docs/3.5.34-unattended-delivery-R0.3-G6.md:13-16`）。该修订发生在 R0.2 判无效之后、R0.3 正式采样之前，且 R0.2 原始 A/A 日志证明同字节二进制副本的 B/op 本身非确定（如 `r02-invalid/aa.log` 中 `BenchmarkAddSourceHostG6` A 副本 B/op 覆盖 17063–17234，A2 副本 17067–17176），精确相等规则不可达。R0.3 新口径随后真实拦下 R0.3 的 +16 B/op 回归并推动修复，未发现按结果反向放宽。注意：R0.2 原文要求“重跑 A/A 一次后再 INCONCLUSIVE”，实际以 R0.3 新冻结方案替代，未字面重跑 A/A（见 P2-1）。

## 2) 原始日志、脚本与结果 JSON 可复现性

- 已实测重跑（复制脚本到 `/tmp`，仅改 ROOT 指向临时目录，未改仓库）：
  - 用 `g6/r04-formal.log` + `g6/r03-aa.log` 跑 `analyze_r03.py`：输出 `verdict PASS`、`missing []`、`AA fail []`、`FORMAL fail []`，生成 JSON 与 `g6/r04-analysis.json` **逐字节一致**。
  - 用 `g6/r03-attempt1-fail/r03-formal.log` + `g6/r03-aa.log` 跑同脚本：输出 `verdict FAIL`、`FORMAL fail ['BenchmarkG6RoundLifecycle100:B/op']`，生成 JSON 与 `g6/r03-attempt1-fail/r03-analysis.json` **逐字节一致**。
- 原始日志完整：`r04-formal.log` 含 7 轮 × 2 侧 × 3 二进制 × 8 benchmark = 112 条样本，无缺失；交错顺序与脚本/文档一致（奇数轮 BASE→CAND，偶数轮 CAND→BASE）。
- 二进制 SHA-256 核对：`BINARIES-SHA256.txt` 的 6 个哈希与 `perf-cand/.bench/*.test`、`perf-base/.bench/*.test` 实际值全部一致；worktree HEAD 分别为 `1f63e61`（cand）与 `3496731`（base），无未提交源码改动。候选 `runner.test` 含 `engineCallbacks` 符号、不含 `onConfigChange`，与 `1f63e61` 修复一致。
- 夹具源码：8 个 benchmark 所在测试文件（`internal/store/g6_bench_test.go`、`internal/store/perf_test.go`、`internal/gateway/privateauth_test.go`、`internal/gateway/replica_bench_test.go`、`internal/runner/coord_test.go`）在 `349673..1f63e61` 的 `git diff` 为空，两 worktree 逐字节相同。

## 3) R0.3 FAIL、R0.2 无效留痕与两处修复

- R0.2 无效留痕真实：`g6/r02-invalid/analysis.json` 显示 A/A fail 含 7 个 benchmark（`det_equal=False`，`BenchmarkRegistryPrivateBypass` A/A P50 差 -47.29%），`aa.log` 为 100x 无 CPU 绑定的原始输出；同时 R0.2 正式日志已暴露 `BenchmarkRegistryPrivateBypass` allocs 393→394 与 `BenchmarkG6RoundLifecycle100` B/op 17584→17600，为后续修复提供依据。`r02-invalid/run_g6.sh` 与 R0.2 参数一致。
- R0.3 FAIL 留痕真实：`r03-attempt1-fail/r03-formal.log` 中候选 7 轮 `BenchmarkG6RoundLifecycle100` 恒为 17600 B/op、基线恒为 17584 B/op；JSON `p_holm_slower=0.006993`，唯一 FAIL 项为 `BenchmarkG6RoundLifecycle100:B/op`，与 `PERFORMANCE.md:38`、R0.4 文档一致。
- 修复 `9dd1e18`（`internal/gateway/stream.go:376,524-527`）：`tried` 改为 nil map 按需分配。所有读取在 `stream.go:429` 为 nil-safe 读，唯一写入前已判空初始化；另一函数 `stream.go:1063` 的 `tried` 独立不受影响。语义不变。
- 修复 `1f63e61`（`internal/runner/runner.go:74,121-164`）：将 `onChange`/`onConfigChange` 两个 func 字段合并为 `callbacks *engineCallbacks` 单指针，`Engine` 相对基线仍只占一个 8 字节字段，保持尺寸类；`Changed()`/`ConfigChanged()` 回调语义与原先一致（`ConfigChanged` 仍先 runtime 后 config）。回调对象仅在注册时按需分配一次，不在热路径。
- 回归验证：`go test ./internal/gateway ./internal/runner ./internal/store -count=1` 全部通过（gateway 126.2s、runner 12.7s、store 32.8s）。R0.4 中 `BenchmarkG6RoundLifecycle100` B/op 17584→17584、allocs 123→123；`BenchmarkRegistryPrivateBypass` allocs 391→391，均恢复基线水平。

## 4) G4/G5 门禁绑定与证据 SHA

- G4 日志全部重跑并绑定新 HEAD：`g4/*.log` 头部 `HEAD=1f63f705de048d411f6fa9cfbeccd64bd6f7980d`、`CODE_HEAD=1f63e610fe370ccf5124eb44568760d76479f728`；`test.log`/`race.log` 各 36 个包 ok、0 FAIL，`gofmt/vet/build` RC=0，`count20_*.log` 6 份 RC=0，二进制版本 `mirror-lens 3.5.34`。
- G5 日志重跑并绑定新 HEAD：`g5/h2-silent-fallback.log`、`legacy-pin-migration.log`、`probe-health-inflight.log`、`stream-reselect-counterfactual.log` 头部均为 `HEAD=1f63f70`，时间戳 10:16（晚于 R0.4 正式采样）；`rollback-old-store-read.log` 为基线 `BASE=349673...` 上的回滚验证，符合其用途。
- 证据 SHA 完整：`docs/evidence/3.5.34/SHA256SUMS` 共 54 条，`sha256sum -c` 全部 OK，且目录内现有文件全部被收录、无缺失条目。`g6/BINARIES-SHA256.txt` 与三份冻结记录哈希均与实际文件一致。
- 注意：`620b097` 删除了 `g4/callsite-classification.txt` 与 `g5/rollback-old-store-read.go.txt`，但 `README.md:34,49` 仍引用（见 P2-2）。

## 5) 任务书与 PERFORMANCE.md 结论一致性

- R0.2/R0.3/R0.4 与 `PERFORMANCE.md` 的主结论一致：R0.2 无效、R0.3 FAIL（留痕不改写）、R0.4 PASS（24 项检验无显著变慢、无显著变快、全部记持平）。表格与 `perf_table.md` 完全一致，P50/P95 数值可由 JSON 复算。
- 但 `PERFORMANCE.md:32` 与 `README.md:55` 的“p_adj 最小 0.905（其余 1.0）”与 JSON/脚本输出不符：实际最小 Holm 校正值为 `BenchmarkRegistryAnonymousCacheHit ns/op` 的 **0.2098**（`r04-analysis.out:17`），其次为 `BenchmarkG6RoundLifecycle100 ns/op` 的 0.9047（`r04-analysis.out:15`），其余为 1.0。两者均 >0.05，不影响 PASS 结论（见 P2-3）。
- `PERFORMANCE.md:23,30` 列出 `BenchmarkAddSourceHostG6` B/op 17208→17209、`BenchmarkReplicaTargetsFourReplicas` 61292→61293（中位数 +1 byte），按 R0.3 冻结的统计判定为持平；A/A 同版二进制 B/op 中位差 -0.006%（约 -1 byte）且样本分布重叠，说明 +1 byte 在测量噪声量级内。该判定与 R0.3 冻结口径一致，但相对 R0.2 原“任一上升即 FAIL”的字面表述属于口径修订，需所有者知悉（见 P2-1）。

## Findings

| 级别 | 位置 | 说明 | 建议 |
|---|---|---|---|
| P2-1 | `docs/3.5.34-unattended-delivery-R0.2-G6.md:18-21`；`docs/3.5.34-unattended-delivery-R0.3-G6.md:4,13-16`；`docs/evidence/3.5.34/g6/PERFORMANCE.md:23,30,33` | R0.2→R0.3 将 B/op 判定由“确定性指标任一上升即 FAIL”改为 24 项显著性检验，并放宽 A/A B/op 至中位数差 ≤1%；修订在 R0.2 判无效后、R0.3 采样前完成且已冻结，有同版 A/A 非确定性证据支撑，但未按 R0.2 字面“重跑 A/A 一次”而是另发 R0.3；R0.4 两项 benchmark B/op 中位数 +1 byte 按新口径记持平。不阻断（无结果导向放宽，且 R0.3 新口径真实拦下 +16 回归）。 | 建议在报告/交付说明中显式标注口径修订已获所有者确认，避免按 R0.2 字面误判；可考虑对 +1 byte 两项补一句同版 A/A 样本区间对比。 |
| P2-2 | `docs/evidence/3.5.34/README.md:34,49`；删除提交 `620b097`（`docs/evidence/3.5.34/g4/callsite-classification.txt`、`docs/evidence/3.5.34/g5/rollback-old-store-read.go.txt`） | README 仍引用两个已删除证据文件；其中回滚验证的注入测试源码在 `g5/` 下已不存在（仍可从 git 历史 `574fc5d` 找回），仅剩 `rollback-old-store-read.log`，削弱该条 G5 证据自包含性。`SHA256SUMS` 对现有文件完整但不再覆盖被删文件。 | 恢复这两个文件并重新生成 `SHA256SUMS`，或更新 README 指向 git 历史并删除失效引用。 |
| P2-3 | `docs/evidence/3.5.34/g6/PERFORMANCE.md:32`；`docs/evidence/3.5.34/README.md:55`；对照 `docs/evidence/3.5.34/g6/r04-analysis.out:15,17`、`docs/evidence/3.5.34/g6/r04-analysis.json` | 报告称 24 项检验 `p_adj` 最小 0.905（其余 1.0），实际最小为 0.2098（`BenchmarkRegistryAnonymousCacheHit ns/op`），其次 0.9047；结论 PASS 不变，但数值陈述错误。 | 改为“最小 p_adj=0.210（AnonymousCacheHit ns/op），其次 0.905（G6RoundLifecycle100 ns/op），其余 1.0”。 |
| P3-1 | `docs/evidence/3.5.34/g6/analyze_r03.py:3,108`；`docs/evidence/3.5.34/g6/r04-analysis.json:2`；`docs/evidence/3.5.34/g6/run_g6_r04_formal.run.log`（0 字节）；缺少 `run_g6_r04_formal.sh`；`docs/evidence/3.5.34/g6/run_g6_r03.run.log:1-2` | 解析脚本硬编码绝对路径并读取 `r03-formal.log`，R0.4 实际用 `r04-formal.log` 覆盖到该路径后生成；输出 JSON 的 `plan` 仍写 `"R0.3"`。R0.4 运行日志为空且无对应脚本；R0.3 运行日志缺 RC/END。不影响本次复现（已实测可复现），但归档可读性/可移植性不足。 | 脚本参数化 ROOT/输入日志并标注 R0.4；补 R0.4 运行脚本与带时间/RC 的运行日志，或说明复用 R0.3 脚本与日志重命名。 |
| P3-2 | `docs/evidence/3.5.34/README.md:26`；`docs/evidence/3.5.34/g4/test.log` | README 称“36 个包 ok，3 个无测试工具包”，日志实际有 8 个 `[no test files]` 包（5 个 internal + 3 个 tools）。 | 修正为“36 个包 ok，8 个无测试包（含 3 个 tools）”。 |

## 复核执行记录

- `sha256sum -c docs/evidence/3.5.34/SHA256SUMS`：54/54 OK，无遗漏/多余文件。
- `sha256sum` 核对三份任务书、`BINARIES-SHA256.txt` 6 个测试二进制：全部一致。
- 复跑 `analyze_r03.py`（R0.4 输入、R0.3 FAIL 输入）：JSON 均逐字节一致。
- `go test ./internal/gateway ./internal/runner ./internal/store -count=1`：全部 ok（126.237s / 12.662s / 32.812s）。
- 未修改仓库任何文件；临时复现目录仅在 `/tmp/rev4-repro`、`/tmp/rev4-r03`。

VERDICT: PASS
