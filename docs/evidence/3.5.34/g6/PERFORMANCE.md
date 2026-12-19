# Mirror Lens 3.5.34 G6 性能对照报告

- **结论：R0.4 `PASS`（无指标显著变慢；只允许提升或持平的硬门槛下未检出可辨识降低）**
- 基线代码：`34967317b7fbf80b76ba2f1904e9b82bff119562`（3.5.33）
- 候选代码：`1f63e610fe370ccf5124eb44568760d76479f728`（3.5.34）
- 工具链/环境：同宿主同机（12th Gen Intel Core i3-12300T，8 CPU）、`go1.27.3 linux/amd64`、`TMPDIR=/tmp`，串行执行；基线与候选各自干净 worktree `go test -c` 构建测试二进制（SHA-256 见 `BINARIES-SHA256.txt`）；8 个 benchmark 夹具源码在两树 `git diff` 为空。
- 冻结任务书：`docs/3.5.34-unattended-delivery-R0.2-G6.md`（SHA `2c858dda…`）、`R0.3-G6.md`（SHA `e8486990…`）、`R0.4-G6.md`（SHA `578883c9…`）；冻结记录见 `PLAN-FREEZE.txt`、`R03-FREEZE.txt`、`R04-FREEZE.txt`。

## 硬门槛（所有者 2026-12-19 指令）

性能只能提升或持平，**任何指标不允许降低**；不使用 +10%/+15% 等固定百分比容忍带。先做同版 A/A 噪声门；正式对照对每个 benchmark 的 `ns/op`、`B/op`、`allocs/op` 共 24 个检验做单侧 Mann-Whitney 精确检验（候选更慢方向）+ Holm 校正（α=0.05），任一显著变慢即 FAIL；无显著差异只能记持平，不得写成提升。

## 方法（R0.3/R0.4 冻结）

- 8 个 benchmark：store `BenchmarkAddSourceHostG6`、`BenchmarkDockerCandidates300`、`BenchmarkLegacyPerSourceSamples300`、`BenchmarkRegistryCandidates300`；gateway `BenchmarkRegistryAnonymousCacheHit`、`BenchmarkRegistryPrivateBypass`、`BenchmarkReplicaTargetsFourReplicas`；runner `BenchmarkG6RoundLifecycle100`。
- 每轮每测试二进制：`-test.run '^$' -test.bench '<固定正则>' -test.benchtime=1s -test.benchmem -test.count=1 -test.cpu=1`；基线与候选 **7 轮交错**（奇偶轮换先后），保存全部原始输出（`r03-aa.log`、`r04-formal.log`），解析脚本 `analyze_r03.py`，结果 JSON `r04-analysis.json`。
- A/A 噪声门：基线二进制两份同字节副本交错 7 轮；全部 benchmark 无显著差异（Holm p_adj=1.0），A/A P50 最大差 1.27%、P95 最大差 13.87%、B/op 中位差 ≤0.006%、allocs/op 完全相同；噪声门通过（`r03-aa.log`）。

## 正式对照结果（R0.4，7 轮原始样本）

| benchmark | base P50 ns | cand P50 ns | P50 Δ | base P95 ns | cand P95 ns | P95 Δ | B/op base→cand | allocs/op base→cand | 判定 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---|
| BenchmarkAddSourceHostG6 | 963186 | 959101 | -0.42% | 1025050 | 1062096 | +3.61% | 17208→17209 | 457→457 | 持平（未检出可辨识变差） |
| BenchmarkDockerCandidates300 | 2594217 | 2594164 | -0.00% | 2656443 | 2603351 | -2.00% | 470753→470753 | 4552→4552 | 持平（未检出可辨识变差） |
| BenchmarkG6RoundLifecycle100 | 17251 | 17315 | +0.37% | 17370 | 17518 | +0.85% | 17584→17584 | 123→123 | 持平（未检出可辨识变差） |
| BenchmarkLegacyPerSourceSamples300 | 21482100 | 21622028 | +0.65% | 21609809 | 21695894 | +0.40% | 1157520→1157520 | 28080→28080 | 持平（未检出可辨识变差） |
| BenchmarkRegistryAnonymousCacheHit | 143565 | 145041 | +1.03% | 151806 | 153348 | +1.02% | 47364→47364 | 195→195 | 持平（未检出可辨识变差） |
| BenchmarkRegistryCandidates300 | 3007654 | 3002697 | -0.16% | 3037195 | 3010466 | -0.88% | 473680→473680 | 4854→4854 | 持平（未检出可辨识变差） |
| BenchmarkRegistryPrivateBypass | 169195 | 170557 | +0.80% | 173605 | 196232 | +13.03% | 65939→65939 | 391→391 | 持平（未检出可辨识变差） |
| BenchmarkReplicaTargetsFourReplicas | 1835586 | 1819562 | -0.87% | 1847691 | 1836338 | -0.61% | 61292→61293 | 1100→1100 | 持平（未检出可辨识变差） |

- 24 个单侧检验 Holm 校正后最小 `p_adj=0.210`（`BenchmarkRegistryAnonymousCacheHit` ns/op），其次 `0.905`（`BenchmarkG6RoundLifecycle100` ns/op），其余 1.0；均 >0.05，无显著变慢；无显著变快项，因此全部记「持平」，不把点估计写成提升。
- P50/P95 为 7 个原始样本线性插值；P95 点估计受 7 样本分位噪声影响（A/A 自身 P95 最大差 13.87%），`RegistryPrivateBypass` +13.03% 与 A/A 噪声同量级且 Mann-Whitney 不显著；B/op 个别 ±1 byte 属同版 A/A 噪声范围；allocs/op 无增加。

## 过程中被硬门槛拦下并修复的真实回归（留痕）

- **R0.2 无效尝试**（`r02-invalid/`）：`-benchtime=100x` 无 CPU 绑定，同版 A/A 噪声过大且 B/op 非确定（要求“完全一致”过严），按 R0.2 第 4 条判该轮测量无效，未用于结论。
- **R0.3 正式 FAIL**（`r03-attempt1-fail/`）：`BenchmarkG6RoundLifecycle100` 的 `B/op` 17584→17600（+16，p_adj=0.007）为真实回归，根因是新增 `onConfigChange` 字段使 `Engine` 跨尺寸类；另 `BenchmarkRegistryPrivateBypass` 曾因 `upstreamRequestFrom` 无条件分配 `tried` map 多 1 次 alloc（已由 R0.2 诊断发现）。
- 修复提交：`9dd1e18`（`tried` map 改为按需分配）、`1f63e61`（回调合并为单指针 `callbacks *engineCallbacks`，保持 Engine 尺寸类）；修复后 R0.4 重跑 7 轮正式对照 PASS，且 R0.4 二进制与代码提交已归档。
- 口径修订说明（请所有者知悉）：R0.2 原写 B/op「完全一致/任一上升即 FAIL」，同版 A/A 已证明 B/op 本身非确定（同字节二进制副本波动 ±1 byte 级），该字面规则不可达；R0.3 在 R0.2 判无效之后、正式采样之前改为 24 项单侧显著性检验并冻结，且随后真实拦下 R0.3 的 +16 B/op 回归；R0.4 中 `AddSourceHostG6`、`ReplicaTargetsFourReplicas` 的 B/op 中位数 +1 byte 属同版 A/A 噪声量级（A/A 中位差 -0.006%），统计不显著，按冻结口径记持平。

## 残余与声明

- 本报告为本地受控 benchmark 对照，不等同真实公网延迟/吞吐压测；未改动的数据路径按既有 3.5.26 口径声明。
- 未执行生产部署、推送、tag、Release、镜像构建/推送或合并 main（超出授权）。
