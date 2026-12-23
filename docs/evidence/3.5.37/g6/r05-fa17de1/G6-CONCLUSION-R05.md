# G6 性能对照结论（R0.5 / 候选 fa17de1）

- 任务书：R0.5 SHA-256 `4ca3a50c8f34cf1fd85656894520d487694f570dac6f1ecf3d3e5c9ef5dbd721`
- 代码候选：`fa17de1bafed8d301ed44e14a1cca98cf72d6746`（运行时 docs HEAD `1d21d94`，代码树与 fa17de1 一致）；基线 `fb25614fcc21b2d0c8a5a06c8cbe3cf1e2bd8f9f`
- 预采样冻结：`PLAN-G6-FREEZE-R05.txt`（2026-12-24T00:41:16+08:00 采样前写入）；runner 与原始样本在本目录，二进制不在仓（哈希见 `bin-manifest/SHA256SUMS.json`）。

## 三子门（summary.json 原值）

| 子门 | 判定 | 要点 |
| --- | --- | --- |
| ① A/A 噪声门 | PASS | 9/9 项过；ns P50 最大 |rel| 3.030%，全项 Holm 不显著，B/op、allocs 门槛内 |
| ② 正式对照 9 项 | PASS | ns P50 最大 |rel| 1.633%，B/op ≤1%、allocs 全同，单侧 MW+Holm 不显著 |
| ③ 诊断 + TTFB + 等价性 | PASS | 诊断 3/3 预算内（PASS）；TTFB 客户端主判定 −3.951% PASS、T18 OK；等价性 8/8 PASS |
| **G6 总判定** | **PASS** | 三子门合取 |

## 明细（ns/op P50 rel%）

| benchmark | A/A rel% | formal cand/base rel% |
| --- | --- | --- |
| BenchmarkAddSourceHostG6 | +0.276% | -1.633% |
| BenchmarkDockerCandidates300 | -0.430% | +0.030% |
| BenchmarkLegacyPerSourceSamples300 | -0.152% | +0.150% |
| BenchmarkRegistryCandidates300 | +0.051% | +0.371% |
| BenchmarkRegistryAnonymousCacheHit | -0.859% | +0.896% |
| BenchmarkRegistryPrivateBypass | +1.283% | +1.536% |
| BenchmarkReplicaTargetsFourReplicas | +0.031% | +0.718% |
| BenchmarkG6RoundLifecycle100 | -0.384% | -0.296% |
| BenchmarkStreamBodySingleSourceNoHandover | -3.030% | +0.412% |
