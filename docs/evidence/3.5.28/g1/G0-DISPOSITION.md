# 3.5.28 G0 findings → G1 设计 / G2 实施映射

- 日期：2026-12-06
- G0 证据：`docs/evidence/3.5.28/`，27 份（25 份账本 + `g0-findings.md` + `g0-cross-review.md`）
- G0 裁决：`G0_COMPLETED_WITH_FINDINGS`
- 静态发现：`7 P0 / 49 P1 / 25 P2`（跨文件未去重）
- 本文件只建立可追溯映射；不关闭任何 finding，不改代码

## 1. P0（7 项，全部 OPEN_G2）

| ID | 缺口 | DEC / 设计落点 | G2 实施门禁 | 状态 |
|---|---|---|---|---|
| EP-P0-01 | 零 Endpoint/零 enabled 未判不可路由，`sources.base_url` 仍进入候选并拨号 | EP-009；R0.26 §3.5/§3.9 | 路由/调度/探测/诊断统一 `routable`；删除 base_url 兜底 | `OPEN_G2` |
| EP-P0-02 | 旧 Source PATCH 仍可改址，`ReplaceEndpoint()` 先插后退役并压成 1 个 Endpoint | EP-009/EP-010；R0.26 §3.8 | 旧 PATCH 改址 409；批量 API 唯一入口；ReplaceEndpoint 内置 FakeIP 门禁 | `OPEN_G2` |
| G0-REALM-P0-01 | 旧 Node 级 Realm 写接口生产可达，fan-out 覆盖 Endpoint 策略并复活 disabled Host | EP-010；R0.26 §3.8 | 旧写接口 409；Endpoint 级 CRUD；不复活 host caps | `OPEN_G2` |
| GW-01 | target 已知仍先做 Node 级 Resolve，target 失败关闭被旁路 | FIP-010；R0.26 §5.7 | `withRegistryPolicy()` target-first | `OPEN_G2` |
| GW-02 | Redirect recheck 只传 `toEP.Host()`，未按目标 Endpoint/URL 分类绑定快照 | FIP-010；R0.26 §5.7 | 逐跳目标分类 + 快照绑定 | `OPEN_G2` |
| R-01 | Blob 首跳预置 CDN，后续任意目标按 CDN；无 O/A/disabled/retired/B/C/Unknown 分类与 allowlist | FIP-010；R0.26 §5.7/§9.4 | 逐跳分类；allowlist 为空 fail closed | `OPEN_G2` |
| R-02 | 无 RedirectHopState/no-reauth；源 Realm Bearer/Token 可在非源 Host 继续取 Token | FIP-010；R0.26 §5.7 | 逐跳状态；no-reauth；凭据 Host 绑定 | `OPEN_G2` |

## 2. P1（49 项，全部 OPEN_G2）

未去重计数：Endpoint 10、Realm 11、Gateway/Trust/SNI/出站/取消 16、Redirect/Token 6、Resolver/IP/Config 6。

| 组 | 主要 ID | DEC / 设计落点 | 说明 |
|---|---|---|---|
| Endpoint | EP-P1-01～10 | EP-002/003/008/009；§3.1–§3.5 | 准入、配额、改址、Realm 复制、事务、base_url、旧 PATCH、批量入口、Realm 生命周期、退役行启用 |
| Realm | G0-REALM-P1-01～11 | EP-002/003/006/007/010；§3.1/§3.3/§3.8 | 摘要读取、零 Endpoint 静默成功、普通事务、HTTP 例外、删除副作用、继承来源、旧 PATCH、CRUD 缺失、摘要不统一、Node 摘要探测、多 preferred |
| Gateway/Trust/SNI/出站/取消 | GW-03～05、TP-01～04、SN-01～05、OB-01～02、G0-CANCEL-01/02 | FIP-009/010；§5.7 | Node 摘要、Redirect 快照、逐跳状态、Host 漂移、重确认、取消信任、空 pin、SNI 更新、诊断失效、Endpoint 探测 Guard、Blob 首跳 CDN、取消语义 |
| Redirect/Token | R-03～R-07、R-13 | FIP-009/010/011；§5.7/§9.4 | 目标分类、Cookie 清理、Token Transport、运行时 allowlist、Registry 身份、初始官方快照 |
| Resolver/IP/Config | P1-1～6 | FIP-001/002/003/005/006；§5 | 裸客户端探测、统一分类器、FakeIP6/AllowPrivate、Token Transport、双 DNS 路径、Endpoint POST 准入 |

## 3. P2（25 项）

保持 `OPEN_G2`，不阻塞 G1 设计裁决，但必须在 G2 实施台账逐项登记：Endpoint `EP-P2-01～05`；Realm `G0-REALM-P2-01～06`；Gateway/Trust/SNI/出站 `TP-05/06`、`SN-06`、`OB-03`；Redirect/Token `R-08～R-11`；Resolver/Config `P2-1～6`。

## 4. 追溯规则

- 任一 G2 修复必须引用本表的 finding ID、DEC ID、设计段落和测试名；不得只写“修复了某类 P0/P1”。
- P0/P1 的关闭证据必须是代码 + 测试 + 运行日志/可复现命令；DEC 批准和文档修改不能作为关闭证据。
- 跨文件重复项在 G2 台账中合并计数，但不得丢失原始 finding ID。
- 本映射完成不等于 G0 findings 已关闭，也不等于 G1 PASS。
