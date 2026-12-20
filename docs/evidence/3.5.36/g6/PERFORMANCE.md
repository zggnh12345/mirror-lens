# G6 性能对照记录（3.5.36）

冻结计划见 `PLAN-G6-FREEZE.txt`；原始样本见 `aa/`、`aa-run1/`、`formal/`；统计与原始值见 `summary.json`。

## 结论

**G6 总体：INCONCLUSIVE**（A/A 噪声门在重跑一次后仍未通过；按 §15.1/§15.4，不得将正式性能结论记为 PASS）。

- 正式 base-vs-cand 对照：9/9 benchmark 为 PASS（仅表示未检出统计显著退化/分配回归，不表述为全局提速）。
- 候选专属诊断预算：3/3 PASS。
- A/A base：PASS（重跑后）。
- A/A cand：INCONCLUSIVE（`BenchmarkAddSourceHostG6` ns/op P50 相对差 7.2% > 5%）。
- 首轮 A/A（`aa-run1/`）：base 的 `BenchmarkAddSourceHostG6` ns/op P50 差 9.6%；cand 的 allocs/op 中位 457 vs 456；诊断预算 3/3 PASS。按冻结规则重跑一次，重跑结果即 `aa/`（原始首轮保留在 `aa-run1/`），仍未全通过，故为 INCONCLUSIVE。
- 未修改统计口径、门槛或 benchmark 列表；未删除不利样本。

## 正式对照（7 轮交错，PASS 项）

| Benchmark | ns/op base P50 | ns/op cand P50 | Δ ns | B/op base→cand | allocs base→cand | 状态 |
| --- | ---: | ---: | ---: | ---: | ---: | --- |
| BenchmarkAddSourceHostG6 | 971903 | 954530 | -1.79% | 17209 → 17211 | 457 → 457 | PASS |
| BenchmarkDockerCandidates300 | 2575914 | 2576936 | +0.04% | 470753 → 470753 | 4552 → 4552 | PASS |
| BenchmarkG6RoundLifecycle100 | 17306 | 17247 | -0.34% | 17584 → 17584 | 123 → 123 | PASS |
| BenchmarkLegacyPerSourceSamples300 | 21380423 | 21491624 | +0.52% | 1157520 → 1157520 | 28080 → 28080 | PASS |
| BenchmarkRegistryAnonymousCacheHit | 147551 | 147494 | -0.04% | 47364 → 47364 | 195 → 195 | PASS |
| BenchmarkRegistryCandidates300 | 3001902 | 2997569 | -0.14% | 473680 → 473680 | 4854 → 4854 | PASS |
| BenchmarkRegistryPrivateBypass | 177547 | 178270 | +0.41% | 65947 → 65948 | 391 → 391 | PASS |
| BenchmarkReplicaTargetsFourReplicas | 1838252 | 1836720 | -0.08% | 61295 → 61300 | 1100 → 1100 | PASS |
| BenchmarkStreamBodySingleSourceNoHandover | 117347 | 120862 | +3.00% | 70871 → 70879 | 78 → 78 | PASS |

## A/A

### A/A base: PASS

- 全部 benchmark PASS。

### A/A cand: INCONCLUSIVE

- BenchmarkAddSourceHostG6: FAIL (P50 rel diff 0.072)
  - ns: median 1042377.0 vs 967420.0, p=0.4557109557109557, raw_a=[1042377.0, 912482.0, 969884.0, 1075495.0, 1168659.0, 932778.0, 1052290.0], raw_b=[967420.0, 1042805.0, 925953.0, 1043195.0, 954685.0, 1010159.0, 964679.0]
  - bytes: median 17211.0 vs 17209.0, p=0.965034965034965, raw_a=[17204.0, 17207.0, 17211.0, 17212.0, 17212.0, 17212.0, 17203.0], raw_b=[17209.0, 17209.0, 17212.0, 17209.0, 17212.0, 17206.0, 17206.0]
  - allocs: median 457.0 vs 457.0, p=1.0, raw_a=[456.0, 457.0, 457.0, 457.0, 457.0, 457.0, 456.0], raw_b=[457.0, 457.0, 457.0, 457.0, 457.0, 456.0, 456.0]

### A/A cand-diag: PASS

- 全部 benchmark PASS。

## 候选专属诊断预算

| Benchmark | ns P50 / 预算 | B/op / 预算 | allocs / 预算 | 状态 |
| --- | ---: | ---: | ---: | --- |
| BenchmarkHandoverRingAppendAndCompare | 3109 / 10000 | 0.0 / 1024 | 0 / 2 | PASS |
| BenchmarkProbeBufferAppendAndDrain | 7124 / 20000 | 65524.5 / 131072 | 0 / 2 | PASS |
| BenchmarkRecoveryOwnedWriteChunk | 55585 / 120000 | 0.0 / 1024 | 0 / 2 | PASS |

## 约束与说明

- 同一宿主、同一 Go 工具链、同一环境变量、串行执行；`-test.cpu=1 -test.benchtime=1s -test.benchmem -test.count=1`。
- 共享 fixture `internal/gateway/stream_g6_bench_test.go` SHA-256 `6fd7b8d60f3be08c7a9afcc8526fe7e12d3b1d82166f968e05e8e6b401f0ffff`，基线副本与候选树字节一致（`cmp`/`sha256sum`）。
- 源池 69/54/88/638 均为 `NOT_VERIFIED`；本版不宣称实际提速，机制验收与提速结论分开。
- 候选默认开关 `ZeroStallBlobHandoverEnabled = false`。
