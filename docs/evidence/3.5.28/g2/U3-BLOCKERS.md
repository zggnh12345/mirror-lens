# U4 剩余项与边界（本地未推送快照）

## 已收口
U2 七项 + U3 十六项 + U4 已完成项（P1-06、EP-P1-05、G0-REALM-P1-10、EP-P1-10 补证、R-10 装配、OB-03、TP-05/06、G0-REALM-P2-01、R-09 冻结范围内实现）中，`CLOSED` 计数为 32；`FIXED_PENDING_REVIEW=39`、`PARTIAL_PENDING_REVIEW=1`、`COVERED_BY_P0_POTENTIAL=7`、`OPEN_G2=2`，合计 81。多轮 U4 独立复核在途/待收口；此处 `FIXED_PENDING_REVIEW` 不等于 CLOSED。

## 剩余
| 项 | 状态 | 说明 / 所需裁决或复核 |
|---|---|---|
| P2-4 | OPEN / 延期范围外 | Gateway FakeIP 配置键与生产运行链不授权；已按所有者裁决“关账延后，不授权生产实现”，不得转 CLOSED；后续独立专项需重新授权 |
| P2-6 | OPEN / 延期范围外 | §5.9 Resolver/Token/连接池代际切换为设计残留；已按所有者裁决“关账延后，不授权生产实现”，不得转 CLOSED；后续独立专项需重新授权 |
| R-10 | PARTIAL | 独立 Clone/Transport/generation key 与装配测试已完成；A2/§5.9 按 `TOKEN-GEN-RULING` 明确排除；不得包装成全关 |
| R-09 冻结排除项（非独立 OPEN 行） | FIXED_PENDING_REVIEW + 冻结排除 | `*.suffix`、IDNA、C/External 不在 D1/D2/D3 下实现；R-09 已转待复核，不得声称这些子项已关闭 |

## 边界
- 未推送、未合并 main、未部署。
- 不推断 FakeIP 状态允许等同于已授权能力；GW-03 fail-closed 不变。
- 不新增 Schema、不新增依赖、不填生产 CDN/Realm、不放宽 fail-closed。
- 任何 finding 只有在对应独立复核 PASS 后才可转 CLOSED；本清单不做提前宣布。
