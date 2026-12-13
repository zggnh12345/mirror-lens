# G6 正式性能证据

## 最终候选 `relay-final`（2026-12-13）

- 标准：`CRITERIA-v4.md`，SHA-256 `eab5b32648eb450ff382ae9428a53dc1ecc480d5cbcc73a0acdd1bdb006854a6`（冻结口径，未移动）
- 基线树：`/opt/data/cache/scratch/ml3529`（3.5.29，`1ee450b6`）
- 候选：最终 `ms-tree`，§7 身份 `c1f199363462ddd60651f81857a62474ffdcc4c9a8a1627dea9d4f757e5b5d47`
- harness `code_digest.cand = 30c24079f504f35d5e517bbe2d9cada2ef0882a4c072e7962e89d4731c8c8263`
- 对象：31B、8MiB、64MiB、256MiB；并发 1/3/8；两轮、每单元 24 样本/侧（每轮 240 样本/侧）
- 判定：**PASS**，`campaign_sha256 = 48bd220d1a958de02148380b9b41dd246dc08b143ba8d4bfbd15db396f717ffe`，两轮 0 failure / 0 warning
- 独立复算：`relay-final-independent.json` 为 PASS 且与判定器一致；`relay-final-reconcile.json` 逐字段对账 `stat_delta_count=0`

### 两轮吞吐比（cand/base，实际 / 门槛 0.60）

| 规格 | c1 | c3 | c8 |
|---|---|---|---|
| 31B | 0.997 / 0.871 | — | — |
| 8MiB | 1.024 / 0.923 | 0.986 / 1.067 | 0.891 / 0.856 |
| 64MiB | 0.967 / 0.995 | 0.976 / 0.966 | 0.995 / 0.930 |
| 256MiB | 0.945 / 0.901 | 1.029 / 0.853 | 0.970 / 0.867 |

### 候选 client_last p50 / p95（ms，两轮）

| 规格 | c1 p50 / p95 | c3 p50 / p95 | c8 p50 / p95 |
|---|---|---|---|
| 31B | 1.8 / 3.1 · 2.6 / 3.3 | — | — |
| 8MiB | 15.0 / 29.0 · 15.5 / 23.3 | 48.7 / 54.5 · 49.7 / 59.2 | 109.1 / 183.3 · 58.3 / 179.2 |
| 64MiB | 85.6 / 118.3 · 86.9 / 100.9 | 112.4 / 131.5 · 114.2 / 121.4 | 290.5 / 560.1 · 317.7 / 546.7 |
| 256MiB | 321.4 / 346.5 · 316.4 / 343.4 | 440.1 / 477.8 · 443.4 / 862.9 | 1152.4 / 2265.9 · 1633.8 / 3011.8 |

### 余量最薄的门禁单元

按 `实际值 / 限制值`（对吞吐）或 `限制值 / 实际值`（对其余上限门）计算，最小利用率为
**第二轮 256MiB/c3 的读放大：1.279**（门槛 = 1.279 × 实测），其余硬门均 ≥ 该余量；
无单元过线、无 warning。`max > 5×p50` 未触发，原始报告含 max 值。

### 身份与对账

- 两套摘要：§7 manifest 覆盖受控文件全集（930 文件，排除 `docs/evidence/**`）；harness digest 仅 `.go/.mod/.sum`。本轮分别为 `c1f19936…` / `30c24079…`，不互相替代。
- `relay-final-run/` 保留完整两轮原始样本、执行记录、预热、final 与结束身份；`relay-final-analysis-round-0{1,2}.json` 为判定器报告；`recompute_relay_final.py` 不 import 判定器，从原始 JSONL 重算得到同一结论。
- 运行器退出：`G6_CAMPAIGN_RC=0`（后台进程 `proc_3c9e22ae2667` 正常结束）
- 进程清理：采集后 `ps` 复核无 `g6f-*`/go test/`.test` 残留，80/8080 端口空闲。
- 证据文档入树后再次重算：§7 manifest 与 `id-relay-final-a` 逐字节一致，digest 仍为 `c1f19936…`；harness `code_digest.cand` 仍为 `30c24079…`，与 campaign 绑定值一致。

## 历史 campaign（不覆盖、不挑选）

| campaign | 结论 | 说明 |
|---|---|---|
| `msv2` | FAIL | 采集器读取恢复 meta 的 ENOENT 竞态；`msv2-campaign-result-FAIL.json` |
| `msv2b` | PASS | 修复采集器 ENOENT 后重跑（旧代码）；两轮 0 failure |
| `msv2c` | FAIL | 与 G3 复核并行、CPU 受干扰；8MiB/c3 r2 = 0.594 未过 |
| `msv2d` | FAIL | 空闲重跑，8MiB/c8 r1 出现单次 ~976ms 尾延迟（0.534）；暴露出成功路径重复整份 fdatasync 的尾风险 |
| `msv2e` | PASS | 旧冻结 `e1cd9ad1…` 的最终 campaign，绑定旧 Go 摘要 `8a1fa541…`；原样保留为历史口径 |
| `relay-final` | PASS | 当前最终候选，两层身份与证据均重跑；上表即此轮 |

`msv2d` 的失败不是“重跑到绿”，而是触发了真实修复：成功下载不再额外 `checkpoint`。
旧 `msv2e-*` 证据原样保留；`relay-final` 才是当前树的正式性能结论。
