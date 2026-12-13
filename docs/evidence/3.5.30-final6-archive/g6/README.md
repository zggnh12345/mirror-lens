# G6 正式性能证据（最终 campaign `msv2e`）

- 标准：`CRITERIA-v4.md`，SHA-256 `eab5b32648eb450ff382ae9428a53dc1ecc480d5cbcc73a0acdd1bdb006854a6`（冻结口径，未移动）
- 基线树：`/opt/data/cache/scratch/ml3529`（3.5.29，`1ee450b6`）
- 候选：`ms-tree`，构建摘要（Go/mod/sum）`8a1fa5412aa3d7a95b944dab365b65daeba2523e44370ec4b5de733cd988a9ae`
- 对象：31B、8MiB、64MiB、256MiB；并发 1/3/8；两轮、每单元 24 样本/侧（每轮 240 样本/侧）
- 判定：**PASS**，`campaign_sha256=94cfabacbcee113f319f80d902b064adb81edbe6c2c8b6a110c2a0c8a35198f8`，两轮 0 failure / 0 warning；独立复算 `msv2e-independent.json` 为 PASS 且一致

## 两轮吞吐比（cand/base）

| 规格 | c1 | c3 | c8 |
|---|---|---|---|
| 31B | 1.025 / 0.977 | — | — |
| 8MiB | 1.072 / 1.047 | 0.965 / 0.862 | 0.952 / 0.767 |
| 64MiB | 1.014 / 1.010 | 1.039 / 1.021 | 0.966 / 1.018 |
| 256MiB | 0.936 / 0.968 | 0.998 / 0.917 | 0.990 / 0.934 |

最薄单元：8MiB/c8 第二轮 0.767（门槛 0.60）。256MiB/c8 两轮 p95：1840→1846ms、2437→2966ms。

## campaign 历史（不覆盖、不挑选）

| campaign | 结论 | 说明 |
|---|---|---|
| `msv2` | FAIL | 采集器读取恢复 meta 的 ENOENT 竞态；`msv2-campaign-result-FAIL.json` |
| `msv2b` | PASS | 修复采集器 ENOENT 后重跑（旧代码）；两轮 0 failure |
| `msv2c` | FAIL | 与 G3 复核并行，CPU 受干扰；8MiB/c3 r2 = 0.594 未过 |
| `msv2d` | FAIL | 空闲重跑，8MiB/c8 r1 出现单次 ~976ms 尾延迟（0.534）；暴露出成功路径重复整份 fdatasync 的尾风险 |
| `msv2e` | PASS | 删除成功路径多余 checkpoint（Publish 已负责 data sync/rename/dir sync）后重跑；上述表即此轮 |

`msv2d` 的失败不是“重跑到绿”：它触发了真实修复——成功下载不再额外 `checkpoint`，
避免 8 并发完成时 8 次整份 `fdatasync` 排队。修复后 `msv2e` 在同一空闲环境复测通过。

## 身份

- 候选 §7 全文件摘要：`e1cd9ad1…`（930 文件、0 删除；docs/evidence 除外；mode 固定 100644/100755）
- 最终二进制构建：`ab-bin-final3/build-manifest.json`，候选 Go 摘要 `8a1fa54…`
- `msv2e` 由同一 Go 摘要构建；文档改动不进入服务器构建。
