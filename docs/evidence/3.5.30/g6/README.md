# G6 正式性能证据（async-final）

## 最终候选 `async-final`（2026-12-13）

- 标准：`CRITERIA-v4.md`，SHA-256 `eab5b32648eb450ff382ae9428a53dc1ecc480d5cbcc73a0acdd1bdb006854a6`（冻结口径，未移动）
- 基线树：`/opt/data/cache/scratch/ml3529`（3.5.29，`1ee450b6`）
- 候选：最终 `ms-tree`，§7 身份 `74cbaf2138ebc98f3eb34b20478c4eb13faebebdfd96b63aed7270da0c8da3ce`（931 文件）
- harness `code_digest.cand = 4d288a13a8a3aef3e835bfcd569db5a121f72c1f84a2c06c53c09e5370c33a39`
- 对象：31B、8MiB、64MiB、256MiB；并发 1/3/8；两轮、每单元 24 样本/侧（每轮 240 样本/侧）
- 判定：**PASS**，`campaign_sha256 = ac3b204863b60bc48e4c88d4aabe1a3e35fe40bdff5a6dd1f45605f444ad113c`，两轮 0 failure / 0 warning
- 独立复算：`async-final-independent.json` 为 PASS 且与判定器一致；`async-final-reconcile.json` 逐字段对账 `stat_delta_count=0`
- 运行器：`g6f_run_v4.py --rounds 2`；二进制目录 `ab-bin-async-g6-final3`
- 身份说明：§7 manifest 相对 async-final3 仅新增测试文件 mode 归一（100755→100644）；Go 内容与 campaign 使用的 `code_digest` 未变，故本 campaign 沿用。
- 采集时机器空闲；G4/G5/G8 已完成，未与采样并行。

### 两轮吞吐比（cand/base，实际 / 门槛 0.60）

| 规格 | c1 | c3 | c8 |
|---|---|---|---|
| 31B | 延迟 1.29 / 1.19（p50） | — | — |
| 8MiB | 1.083 / 0.980 | 1.194 / 1.137 | 0.982 / 0.846 |
| 64MiB | 1.012 / 1.051 | 0.970 / 1.032 | 1.021 / 1.012 |
| 256MiB | 0.984 / 0.924 | 0.969 / 0.948 | 1.031 / 0.971 |

18 个真实吞吐格：平均 `1.0082×`、中位 `0.9978×`、最低 `0.8463×`、最高 `1.1944×`，9/18 格 ≥1.00×。
所有单元通过正式 `≥0.60×` 门槛；256MiB/c1、c3 仍低于 3.5.29，按 A 方案接受，不宣称逐格持平。
8MiB/c8 第二轮 `0.846` 为单轮小对象尾延迟离群，第一轮 `0.982`；未挑轮次，两轮均保留。

### 候选 client_last p50 / p95（ms，两轮）

| 规格 | c1 p50 / p95 | c3 p50 / p95 | c8 p50 / p95 |
|---|---|---|---|
| 31B | 2.3 / 3.1 · 2.1 / 3.2 | — | — |
| 8MiB | 19.4 / 24.3 · 19.4 / 31.9 | 40.0 / 58.1 · 49.1 / 56.4 | 76.5 / 173.2 · 94.4 / 182.6 |
| 64MiB | 85.4 / 98.9 · 87.0 / 98.0 | 116.3 / 128.3 · 111.2 / 127.5 | 313.6 / 517.2 · 308.9 / 525.2 |
| 256MiB | 317.0 / 340.4 · 319.1 / 357.1 | 430.6 / 444.9 · 427.0 / 491.5 | 1079.2 / 1840.6 · 1361.2 / 2616.9 |

### 身份与对账

- 两套摘要：§7 manifest 覆盖受控文件全集（931 文件，排除 `docs/evidence/**`）；harness digest 仅 `.go/.mod/.sum`。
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
