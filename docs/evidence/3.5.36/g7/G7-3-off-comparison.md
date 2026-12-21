# G7-3 开关关闭对照（R0.8 §14.1 第 3 项）

- 日期：2026-12-21；staging：`/opt/data/cache/scratch/ml-3.5.36/g7c`，端口 `127.0.0.1:18081`
- Blob：`library/ubuntu:24.04` amd64 层 `sha256:973cd1c1109b3f09e66de7df94ff94586a69c1363c6fa3ceee2dc99f975cdd55`，29795825 bytes
- 源子集：staging DB 副本仅启用 `75 https://hub.1panel.dev`（慢基线）+ `69 https://dockerproxy.cool`（Range 目标）；每轮冷缓存 + DB 重置（subset-on.db 模板）

## 两轮结果（switch-off-timeline.jsonl）

| 轮次 | 二进制 | 配置 | http | bytes | 总耗时 | handover 行 |
|---|---|---|---|---|---|---|
| off | 候选 3.5.36 | `parallel.seamless_switch: false`（config/off.yaml） | 200 | 29795825 | 539.146s | 0 |
| baseline | 基线 3.5.35（commit 89b077a 构建，`mirror-lens-baseline`） | config/baseline.yaml | 200 | 29795825 | 188.651s | 0 |

## 判据核对

- 无 A1 探测 / 无 `KindHandover` 租约 / 无 handover 日志：两轮 `handover_count=0` 且 `handover_lines` 为空 ✓
  - off 轮日志 `g7c/out/off.log`：仅并行填充完成行（8 段×2 源，8m55s），无「后台交接」行
  - baseline 轮日志 `g7c/out/bl-baserun.log`：无「后台交接」行
- 响应头一致：两轮 `Content-Length: 29795825`、`Docker-Content-Digest: sha256:973cd1c1...`（见 switch-off-timeline.jsonl headers）✓
- 字节数与最终 SHA 一致：两轮 `sha256_prefix` 均等于期望 digest，cache 对象 SHA 复核一致（off 与 baseline 的 `cache_sha256` 均等于 digest）✓
- 全量完整性：两轮均为全量 GET（非 Range 截断读），`ok=true` ✓

**G7-3 判定：PASS**

备注：baseline 轮首跑因脚本二进制名误写（`mirror-lens-base`）启动失败，已以 `mirror-lens-baseline` 重跑成功（g7c_run_c2.py）；失败尝试见 g7c_phaseC.log，如实保留。
