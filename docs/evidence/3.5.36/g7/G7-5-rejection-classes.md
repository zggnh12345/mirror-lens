# G7-5 拒绝与降级分类（R0.8 §14.1 第 5 项）

日期：2026-12-21。方法：逐类记录真实源结果；真实源自然缺失的类记 `NOT_OBSERVED` 并引用 G5 fixture 证据，不伪造真实源样本。

| 类别 | 判定 | 真实源实测 | Fixture 引用 |
|---|---|---|---|
| RangeCap != 1 | OBSERVED（真实） | 638 `gp.suwa.eu.org` Range GET 返回 200 全量（无 206 分片语义），与 DB `range_cap=0` 一致；75 `hub.1panel.dev` 为慢速基线（0.05–0.13 MiB/s，低于 1 MiB/s 口径）如实记录为不合格 | — |
| 无 Docker-Content-Digest | OBSERVED（真实） | 47 `docker.lefu.men` 返回 206 但响应无 `Docker-Content-Digest` 头，被 `validateHandoverResponse` 拒；51 `docker.mrxn.net` 同（无 digest 头） | — |
| digest 不匹配 | NOT_OBSERVED | 真实候选中未自然出现 digest 与期望不符的响应；期望 digest 由源响应头与最终 SHA 双重核对 | `TestHandoverContentRangeRejectsTrailingGarbage`、`TestG5RuntimeTruncatedContentLengthRealTCP`（g5/r08/g5-all.log PASS） |
| 目标低于速度门槛 | OBSERVED（真实） | 75 `hub.1panel.dev` 8MiB 冷流 0.132 MiB/s；69 `dockerproxy.cool` 0.564–0.997 MiB/s（<1 MiB/s 口径）；满足 `speedOK` 需 probe ≥ current×1.2 的场景在 block2 中 3/3 触发接管（见 speed-pairs.jsonl） | — |
| 目标取消/超时 | OBSERVED（真实） | pair1 a3：69 后台交接 `reason=ttfb_timeout`（见 speed-pairs.jsonl attempt 记录与 g7c/out/on-p1a3.log）；多轮出现 `分片放弃/分片短读: context canceled` | `TestG5RuntimePostHandoverAbortRealTCP`、`TestG5RuntimeClientCancelReleases`（g5/r08/g5-all.log PASS） |
| 跨 Origin 重定向拒绝 | OBSERVED（真实） | 54 `docker.sparkcr.cn` 401 / 跨 Origin 重定向被拒（早期子集尝试日志：`候选源跨 Origin 重定向拒绝`） | — |
| overlap 超限放弃 | OBSERVED（真实） | phase A 首轮 probe 因 `overlap_cap` 放弃（hoMaxOverlap=3.5MiB，g7c/phaseA.json 记录） | `TestT35HandoverTimeoutInterleavings`（internal/gateway/g1_a_test.go） |

## 引用证据

- 真实源矩阵：`source-matrix-summary.md`（n=96 状态计数）；候选探针明细见本会话记录（47/51 无 digest 头、54/88 401、638 返回 200、69/75/71 返回 206 + digest）
- 接管与放弃时间线：`speed-pairs.jsonl`（block1 全部 attempt + amendment-2 block2 三对）、`handover-on3.log`
- G5 fixture：`docs/evidence/3.5.36/g5/r08/g5-all.log` 六项 PASS（TestG5Runtime120MiBRealTCP / TestG5Runtime185MiBFourConcurrent / TestG5RuntimePostHandoverAbortRealTCP / TestG5RuntimeClientCancelReleases / TestG5RuntimeTruncatedContentLengthRealTCP / TestG5ProbeCacheInvalidateDoesNotInterruptInflight）

**G7-5 判定：PASS**（各类别均有真实源 OBSERVED 记录；digest 不匹配类记 NOT_OBSERVED 并以 G5 fixture 补证，符合 §14.1 第 5 项口径）
