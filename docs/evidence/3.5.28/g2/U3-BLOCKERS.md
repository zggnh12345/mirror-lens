# U3 剩余项阻断清单（快照 1d63ad0）

## 已收口
U3 批 1–9 中 16 项已按 B1/B2-B4/B5/B6-B9 独立复核 PASS 关闭；`EP-P1-05` 仅 `SetStatusWhy` 子修复通过复核，整体仍 `PARTIAL`。复核报告归档于 `docs/evidence/3.5.28/g2/u3-review/`。

当前计数：`OPEN_G2=9 / PARTIAL=2 / FIXED_PENDING_REVIEW=32 / COVERED_BY_P0_POTENTIAL=7 / CLOSED=31 = 81`。

## 剩余 9 OPEN + 2 PARTIAL

| 项 | 状态 | 阻断原因 | 建议 |
|---|---|---|---|
| G0-REALM-P1-06 | OPEN | `AddSource` 改统一 helper 会让未知 Host 从 BaseURL 回退变为“缺默认失败”；`defaultRealmSeed` 与 EP-006 的 BaseURL primary 分支需确认 | 请裁决未知 Host 默认种子口径；之后单批实施 |
| EP-P1-05 | PARTIAL | 与 P1-06 同源：AddSource helper 未统一 | 随 P1-06 一并关闭 |
| G0-REALM-P1-10 | OPEN | 探测仍用 Node 级 `Resolve()`；U2 已记录严重度口径未定 | 请确认严重度/是否纳入 3.5.28 |
| G0-REALM-P2-01 | OPEN | MergeNodes 冲突时 Realm 权威口径未裁决 | 请裁决 preferred 优先 / 拒绝合并 / 逐 Host 确认 |
| TP-05 | OPEN | 缺“显式确认新 Host”API/UI 契约与独立授权记录 | 请裁决 PATCH 字段与 UI 流程 |
| TP-06 | OPEN | 历史空 pin 被 `ensurePins` 自动重新钉住；必须与 TP-05 捆绑 | 随 TP-05 裁决后一并实施 |
| OB-03 | OPEN | 代码无缺口；仅缺安全模型确认（Discover 固定公网、始终 strict public-only） | 请确认文档口径后按设计确认关闭 |
| R-09 | OPEN | 剩余 `*.suffix`/`match_type`、IDNA、C/External 受 D1=1/D2=1/D3=4 冻结 | 需重开裁决，否则维持现状 |
| P2-4 | OPEN | Gateway FakeIP 配置键不在 3.5.28 授权边界 | 请确认“关账/延后”或授权新配置键 |
| P2-6 | OPEN | §5.9 配置/代际切换为设计残留，无热加载、非现网缺陷 | 请确认仅补设计文档或授权实现 |
| R-10 | PARTIAL | 原始 Guard/Transport 代际已修；A2/§5.9 被 `TOKEN-GEN-RULING` 明确排除 | 只能补生产装配测试，不能自行扩大范围 |

## 边界
- 本清单不改任何 finding 状态至 CLOSED；待各批独立复核 PASS 后按范围关闭。
- 未推送、未合并 main、未部署。
