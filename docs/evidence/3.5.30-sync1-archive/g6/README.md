# G6 正式性能证据（sync1）

## 最终候选 `sync1`（2026-12-13）

- 标准：`CRITERIA-v4.md`，SHA-256 `eab5b32648eb450ff382ae9428a53dc1ecc480d5cbcc73a0acdd1bdb006854a6`（冻结口径，未移动）
- 基线树：`/opt/data/cache/scratch/ml3529`（3.5.29，`1ee450b6`）
- 候选：最终 `ms-tree`，§7 身份 `e67166f71843fa00552df26859f7093a27f91336e84333fe0f3728a601f17de0`
- harness `code_digest.cand = 68d79b6f2715cb19682be950f59da66f4f9a7bdae2c0e1c6b4c8c96f97f40a07`
- 对象：31B、8MiB、64MiB、256MiB；并发 1/3/8；两轮、每单元 24 样本/侧（每轮 240 样本/侧）
- 判定：**PASS**，`campaign_sha256 = 472c7744aeceb1c172ddc84b0772bfed572c2aa2601d635f1fcaa80d6a708767`，两轮 0 failure / 0 warning
- 独立复算：`sync1-independent.json` 为 PASS 且与判定器一致；`sync1-reconcile.json` 逐字段对账 `stat_delta_count=0`
- 运行器：`g6f_run_v4.py --skip-build`；二进制目录 `ab-bin-sync1`

### 两轮吞吐比（cand/base，实际 / 门槛 0.60）

| 规格 | c1 | c3 | c8 |
|---|---|---|---|
| 31B | 0.979 / 0.991 | — | — |
| 8MiB | 1.157 / 0.937 | 1.039 / 0.884 | 1.005 / 1.155 |
| 64MiB | 0.955 / 0.956 | 1.025 / 1.024 | 1.269 / 1.136 |
| 256MiB | 0.950 / 0.968 | 0.954 / 0.946 | 0.918 / 0.898 |

20 格合计：平均 `1.0074×`、中位 `0.9735×`、最低 `0.8839×`、最高 `1.2692×`，8/20 格 ≥1.00×。
所有单元通过正式 `≥0.60×` 门槛；256MiB 三档仍低于 3.5.29，不能宣称每格持平。

### 候选 client_last p50 / p95（ms，两轮）

| 规格 | c1 p50 / p95 | c3 p50 / p95 | c8 p50 / p95 |
|---|---|---|---|
| 31B | 2.5 / 3.9 · 2.8 / 3.6 | — | — |
| 8MiB | 18.8 / 23.7 · 18.9 / 26.7 | 52.5 / 56.9 · 47.1 / 56.9 | 60.0 / 206.4 · 82.7 / 168.4 |
| 64MiB | 91.4 / 115.6 · 89.0 / 104.3 | 111.4 / 118.8 · 109.5 / 115.1 | 287.9 / 561.7 · 306.7 / 569.9 |
| 256MiB | 312.8 / 333.6 · 306.5 / 348.6 | 440.0 / 488.2 · 466.4 / 525.0 | 1201.1 / 2054.0 · 1390.9 / 3017.6 |

### 身份与对账

- 两套摘要：§7 manifest 覆盖受控文件全集（930 文件，排除 `docs/evidence/**`）；harness digest 仅 `.go/.mod/.sum`。
- `sync1-independent.json` 不 import 判定器，从原始 JSONL 重算；`sync1-reconcile.json` 逐字段对账为 0。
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
| `sync1` | PASS | 当前候选；上表即此轮 |

`msv2d` 的失败不是“重跑到绿”，而是触发了真实修复。旧证据原样保留；`sync1` 才是当前树的正式性能结论。
