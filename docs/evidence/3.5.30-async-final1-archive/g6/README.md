# G6 正式性能证据（async-final）

## 最终候选 `async-final`（2026-12-13）

- 标准：`CRITERIA-v4.md`，SHA-256 `eab5b32648eb450ff382ae9428a53dc1ecc480d5cbcc73a0acdd1bdb006854a6`（冻结口径，未移动）
- 基线树：`/opt/data/cache/scratch/ml3529`（3.5.29，`1ee450b6`）
- 候选：最终 `ms-tree`，§7 身份 `df4715500c320d9cc27f4eb297fb91bad922699f46d59add8298a9c5ebc296f7`
- harness `code_digest.cand = c8cebc6830cf512d5a115a6f7845fd80f060e51fcff47968fe6ede2655201fcf`
- 对象：31B、8MiB、64MiB、256MiB；并发 1/3/8；两轮、每单元 24 样本/侧（每轮 240 样本/侧）
- 判定：**PASS**，`campaign_sha256 = 674beb4396c8d2683647ea71f8f51ab9b6287d9d160a6b9cce2d371d100af0b2`，两轮 0 failure / 0 warning
- 独立复算：`async-final-independent.json` 为 PASS 且与判定器一致；`async-final-reconcile.json` 逐字段对账 `stat_delta_count=0`
- 运行器：`g6f_run_v4.py --rounds 2`；二进制目录 `ab-bin-async-g6`
- 采集时机器空闲；G4/G5/G8 已完成，未与采样并行。

### 两轮吞吐比（cand/base，实际 / 门槛 0.60）

| 规格 | c1 | c3 | c8 |
|---|---|---|---|
| 31B | 延迟 1.13 / 1.17（p50） | — | — |
| 8MiB | 1.076 / 0.997 | 1.041 / 0.952 | 1.650 / 0.998 |
| 64MiB | 1.006 / 0.990 | 0.961 / 1.074 | 0.938 / 0.992 |
| 256MiB | 0.948 / 0.970 | 0.988 / 0.953 | 1.012 / 0.933 |

18 个真实吞吐格：平均 `1.0265×`、中位 `0.9908×`、最低 `0.9325×`、最高 `1.6499×`，6/18 格 ≥1.00×。
所有单元通过正式 `≥0.60×` 门槛；256MiB/c1、c3 与 64MiB/c8 仍低于 3.5.29，按 A 方案接受，不宣称逐格持平。

### 候选 client_last p50 / p95（ms，两轮）

| 规格 | c1 p50 / p95 | c3 p50 / p95 | c8 p50 / p95 |
|---|---|---|---|
| 31B | 0.8 / 1.9 · 2.1 / 4.1 | — | — |
| 8MiB | 17.0 / 29.9 · 19.1 / 27.0 | 44.9 / 54.8 · 47.4 / 52.6 | 91.3 / 153.9 · 44.7 / 81.4 |
| 64MiB | 87.6 / 99.4 · 87.7 / 103.8 | 116.2 / 127.8 · 110.1 / 116.1 | 300.7 / 548.8 · 277.6 / 504.6 |
| 256MiB | 314.4 / 338.8 · 309.0 / 338.2 | 430.0 / 447.0 · 466.8 / 498.5 | 1137.9 / 1884.0 · 1614.7 / 2668.5 |

### 身份与对账

- 两套摘要：§7 manifest 覆盖受控文件全集（930 文件，排除 `docs/evidence/**`）；harness digest 仅 `.go/.mod/.sum`。
- `async-final-independent.json` 不 import 判定器，从原始 JSONL 重算；`async-final-reconcile.json` 逐字段对账为 0。
- 采集后复核无 `g6f-*`/go test/`.test` 残留，80/8080 端口空闲。

## 历史 campaign（不覆盖、不挑选）

| campaign | 结论 | 说明 |
|---|---|---|
| `msv2` | FAIL | 采集器读取恢复 meta 的 ENOENT 竞态 |
| `msv2b` | PASS | 修复采集器 ENOENT 后重跑（旧代码） |
| `msv2c` | FAIL | 与 G3 复核并行、CPU 受干扰；8MiB/c3 r2 = 0.594 未过 |
| `msv2d` | FAIL | 8MiB/c8 r1 单次 ~976ms 尾延迟（0.534）；触发成功路径重复整份 fdatasync 的修复 |
| `msv2e` | PASS | 旧冻结 `e1cd9ad1…`，Go 摘要 `8a1fa541…` |
| `relay-final` | PASS | `c1f19936…` / `30c24079…`，旧 relay 候选；完整包在 `../3.5.30-relay-final/` |
| `sync1` | PASS | 上一候选；完整原始数据在 `../3.5.30-sync1-archive/g6/` |
| `async-final` | PASS | 当前候选；上表即此轮 |

`msv2d` 的失败不是“重跑到绿”，而是触发了真实修复。旧证据原样保留；`async-final` 才是当前树的正式性能结论。
