# U2 所有者裁决与实施记录（3.5.28 G2）

- 分支：`feat/3.5.28-g2`
- 代码提交：`7214b5f`（第 3 轮复核补证后；实现 `86d47fc`，第 1/2 轮修复 `5104a03`/`1748804`）
- 基线：`96ed549`（U2 首批测试证据 `210b114`）
- 状态：七项经两路独立复核在 U2 范围 `CLOSED`；`GW-05` 仍 `PARTIAL_PENDING_REVIEW`；G2/G3 未通过、未推送
- 未合并 `main`、未打 tag、未发布/部署、未推送

## 1. 所有者裁决（2026-12-07）

| 项 | 裁决 | 约束 |
|---|---|---|
| Realm preferred 冲突（P1-11） | A | 应用层检测、重复 preferred 明确报错、不新增 Schema；检测必须在同一串行化写事务内；历史重复只报错，不静默挑选/改写 |
| Endpoint 零 `source_host_caps` | A | 按 R0.26 成功路径处理，记录 `skipped_no_caps`；明确可审计，不得解释为能力已获准，不得绕过 GW-03 fail-closed |
| HTTPS Realm 非默认端口 | A | 维持完整 Origin，继续遵守 3.5.24 冻结裁定；不改 `source_realm_policy` 身份语义 |
| TP-03 同 Host 重勾 | A | 清空旧 IP + `needs_reconfirmation`，必须原子完成，无旧 IP 可用中间态 |
| 5a POST /endpoints | 是 | 废弃，首个 Endpoint 统一走 batch；不得保留隐藏旧路径 |
| 5b GW-05 IsNoReauth 兼容 | 是 | 删除旧兼容语义 |
| 5c TokenGuard==nil | 是 | 独立 `Clone()`，不共享 Gateway Guard；验证配置完整性与状态隔离 |

## 2. 实施

### 2.1 P1-11 preferred 唯一性

- `internal/store/endpoint_batch.go`：`ensureSinglePreferred` 在写事务内、**任何写入之前**统计 `enabled=1 AND preferred=1 AND 未退役`；>1 返回 `ErrRealmPreferredConflict`。payload 自身 >1 仍返回 `ErrEndpointMultiplePreferred`（400）；库内历史重复返回 409。
- `internal/store/endpoints.go`：`AddEndpoint` 与 `SetEndpointPreferred` 在同一 `BEGIN IMMEDIATE` 事务内先检测；历史重复明确报错，不静默选择、不自动改写。
- `internal/api/endpoints.go`：`ErrRealmPreferredConflict` 映射 409（原 500）。
- 测试：`TestEP_BATCH_RejectsHistoricalMultiplePreferred`（payload 只带 1 个 preferred，错误必须来自库内历史重复；禁用写前检测即 FAIL）、`TestEP_SetPreferredRejectsHistoricalDuplicateWithoutRewrite`。

### 2.2 零 caps 显式跳过

- `initializeEndpointRealms`：`source_host_caps` 为 0 时返回 `PolicyInitialization{Status:"skipped_no_caps"}`，不写任何 Realm 行；不再返回 `ErrRealmPolicyMissing`。
- 该状态经批量响应 `policy_initialization.status` 暴露，并由 API 写 `slog.Info("Endpoint Realm 初始化跳过：源缺少 host caps", source_id, status, hosts)`，可审计；`GET` 不回放该一次性事件（仍为 `not_applicable`）。未改变 GW-03 的 target-first fail-closed 规则。
- 测试：`TestEP_BATCH_MissingCapsSucceedsWithSkippedStatus`（原 `MissingCapsRollsBack` 按裁决改写）。

### 2.3 TP-03 同 Host 重勾原子清 pin

- `internal/store/trusted.go`：幂等条件为「已信任 + Host 未变 + `pin_state='confirmed'` + `pin_confirmed_at!=0`」；其余（含同 Host、`pin_host` 为空但旧 IP 仍 confirmed 的遗留行）→单条 UPDATE 同时写 `pin_host`、`pin_state='needs_reconfirmation'`，清空 `pin_ipv4/pin_ipv6/pin_confirmed_at/pin_grace_until`；无任何 pin 数据的首次勾选只记录 Host。
- 测试：`TestSetSourceTrustedSameHostRecheckClearsPin`（含幂等调用不清空）。

### 2.4 POST /endpoints 废弃（5a）

- 服务端：`POST /api/sources/{id}/endpoints` 返回 405 + `endpoint_add_removed_use_batch`，不保留隐藏单条路径。
- UI：新增 Endpoint 改为 `GET` 当前列表 → 追加 `{id:0,...}` → `PUT` 全量列表，首个 Endpoint 与后续走同一批量入口。
- 测试：`TestEndpointAddPostDeprecated`；`TestT102_*` 改为批量 PUT 语义。

### 2.5 GW-05 删除 IsNoReauth 旧兼容（5b）

- `internal/gateway/registryprivate.go`：删除 `IsNoReauth` 回退分支；无逐跳状态时不再走“无认证透传”旧路径。
- 删除 `internal/v2auth/hop.go` 的 `WithNoReauth/IsNoReauth`；测试夹具改用 `RedirectHopState`。
- 注意：审计指出的“状态缺失时仍落回 `PolicyFromContext`”不在本次裁决范围，仍未改为缺失即 fail closed；本项状态为 `PARTIAL_PENDING_REVIEW`。

### 2.6 R-05 TokenGuard 独立 Clone（5c）

- `internal/safehttp`：`Guard.Clone()` 以同一 `Options` 构造新实例（值拷贝，Options 不共享），保留 AllowPrivate/FakeIP 等策略。
- `internal/gateway/gateway.go`：新增 `resolveTokenGuard(guard, explicit)`；`TokenGuard==nil` 返回 `guard.Clone()`，显式 TokenGuard 原样使用。
- 测试：`TestGuardCloneCopiesOptionsAndIsolatesState`（实例独立、选项复制、FakeIP 拒绝、nil 回 Default）、`TestTokenGuardNilUsesIndependentClone`（装配层：Clone 非回源 Guard、策略保留；改成直接返回 guard 即 FAIL）。

## 3. 未实施（超出本次裁决或仍阻塞）

- Realm `G0-REALM-P1-05/06/10`：待下一批（P1-10 严重度口径未定）。
- Endpoint `EP-P1-03/04/05/07`：待下一批；`EP-P1-07` 服务端已修但 UI 集成未验。
- GW-05 的“缺失即 fail closed”与 GW-04 的“单一 Store helper”形式要求：未改。
- HTTPS Realm 端口（B2）、P1-10 严重度、`source_host_caps` 其他口径：按裁决维持现状。
- `EP-P2-05`：审计判为 G0 误读，待独立复核后按误判关闭。

## 4. 证据

| 项 | 值 |
|---|---|
| 门禁 `logs/u2-gate.log` | gofmt / diff --check / build / vet / 全量测试 / store+safehttp+redirecttrust `-race`；6 项 EXIT 0；HEAD=`7214b5f`；SHA-256 `7988a5d1d84a2385bcac64f083f49a1c4313c59affcaccb43422ccac514d78b7` |
| 具名 `logs/u2-named-tests.log` | 18 项 PASS、全部 EXIT 0；HEAD=`7214b5f`；SHA-256 `5fde1f5c58effb499f99ed6978718df6a0cff033769419dd4221f4834819196a` |
| 审计 `u2-audit/AUDIT-REALM.md` | SHA-256 `bae70b2cdc6f40c42b4b79351d09723b68eea5561b08fe1c8f8e610facd09498` |
| 审计 `u2-audit/AUDIT-ENDPOINT.md` | SHA-256 `45bcac7ce8a2a0e611c54fba423592825a6c09057c0558f87e6f01836b0349ac` |
| 审计 `u2-audit/AUDIT-GATEWAY.md` | SHA-256 `57db7f98a1233d125fc1db8305559a4b19a2cf46ffb4261ddfd42d8b24ff9cdb` |

## 5. 状态与复核

| Finding | 状态 | 说明 |
|---|---|---|
| G0-REALM-P1-11 | CLOSED | 串行化事务内写前检测 + 409；两路复核 PASS（U2 范围） |
| EP-P1-09 | CLOSED | POST 废弃、首个 Endpoint 走 batch、零 caps 显式跳过；两路复核 PASS（U2 范围） |
| TP-03 | CLOSED | 同 Host/遗留空 host 重勾事务内清 pin + 三状态测试；两路复核 PASS（U2 范围） |
| R-05 | CLOSED | TokenGuard nil 独立 Clone + 装配测试；两路复核 PASS（U2 范围） |
| GW-05 | PARTIAL_PENDING_REVIEW | 旧兼容分支已删；缺失即 fail closed 未做 |
| GW-03 / GW-04 / R-04 | CLOSED | `210b114` 具名证据；两路复核 PASS（U2 范围） |

## 6. 第 1 轮独立复核与修复

两路复核均为 `CHANGES_REQUIRED`（P0=0），已按 P1/P2 修复于 `5104a03`：

| 复核项 | 问题 | 修复 |
|---|---|---|
| 安全 P1-01 | `pin_host=''` 但旧 IP 仍 confirmed 的遗留行重勾后旧 IP 复用 | 幂等条件改为 confirmed 状态；`hasPin` 覆盖空 host 遗留行；新增遗留行测试 |
| 安全/证据 P1-02 | 批量路径 payload 检查先返回，新增写入后复检不可达，历史重复测试假阳性 | 检测移到任何写入之前；测试改为 payload 仅 1 个 preferred；删除不可达复检 |
| 安全 P2-01 | 合法 payload 可把历史重复静默归一 | 写前 `ensureSinglePreferred` 直接返回 `ErrRealmPreferredConflict` |
| 安全/证据 P2-02 | TP-03 幂等断言空转 | 改为“确认后再勾选仍 confirmed 且 IP 保留”，删除幂等早返回即 FAIL |
| 证据 P2-03 | Clone 隔离断言恒真、装配无测试 | 改为选项复制/状态隔离测试 + `resolveTokenGuard` 装配测试 |
| 安全 P2-04 | `skipped_no_caps` 仅一次性响应 | 增加结构化 `slog.Info`；`GET` 不回放已知限制 |
| 证据 P2 | 405 缺 `Allow`、状态快照过期、400/409 文档不一致 | 补 `Allow: GET, PUT`；快照更新到 `5104a03`；文档明确 payload>1=400、历史重复=409 |

## 7. 第 2 轮独立复核与修复

第 2 轮安全/契约 `CHANGES_REQUIRED`（P0=0/P1=0/P2=3），证据/验收 `CHANGES_REQUIRED`（P0=0/P1=1/P2=3，阻断仅在文档台账）。修复于 `1748804`：

| 复核项 | 问题 | 修复 |
|---|---|---|
| 安全 P2 | 删除 TP-03 confirmed 判定后测试仍 PASS | 增加「同 Host、needs_reconfirmation、旧 IP 残留」用例，必须清空 |
| 安全 P2 | `SetSourceTrusted` 的 SELECT+UPDATE 不在同一事务 | 改为 `BEGIN IMMEDIATE` 内 SELECT/UPDATE/COMMIT，消除并发判断窗口 |
| 安全 P2 | `New` 绕过 `resolveTokenGuard` 后测试仍 PASS | `Gateway` 保存 `tokenGuard` 字段，`TestTokenGuardNilUsesIndependentClone` 直接断言装配结果 |
| 证据 P1 | `G2-CURRENT-STATE.md` §3 与 `G2-ACCEPTANCE.md` 仍是旧状态 | 八行状态与验收未完成项同步到矩阵 |
| 证据 P2 | 矩阵 R-05 引用已删测试名/旧“Transport 隔离”措辞 | 改为选项复制 + 装配测试 |
| 证据 P2 | 405 `Allow` 无断言、历史重复 409 无 API 契约测试 | 增加 `Allow` 断言与 `TestEndpointBatchHistoricalPreferredConflict409` |
| 证据 P2 | UI 无自动化测试未披露 | 本文明确：UI 改动仅经批量接口契约测试覆盖，无浏览器级自动化 |

## 8. 第 3 轮独立复核

- 证据/验收：`PASS`（P0=P1=P2=0），报告 `u2-review/r3-evidence/REVIEW-U2-R3-EVIDENCE.md`（SHA-256 `ff37bc64011608d6c51c2bbd10b40f2fb9b177d4c015b26c5389dca60eb825df`）。
- 安全/契约：`CHANGES_REQUIRED`（P0=0/P1=0/P2=1），唯一残留为 TP-03 新用例写的是 `needs_reconfirmation` 而非 `pending`；已在 `7214b5f` 改为 `pending`/`stale`/`needs_reconfirmation` 三状态循环，并实测「删 confirmed 判定」会让 `pending` 用例 FAIL。
## 9. 关闭结论（U2 范围）

- 安全第 3b 轮定向复核：`PASS`（P0=P1=P2=0），确认 `pending`/`stale` 用例与变异；报告 `u2-review/REVIEW-U2-R3B-SECURITY.md`（SHA-256 `e0081f6b4cdf42f445f1418eae351de378011d301967e9d19053b187337d7a65`）。
- 证据第 3 轮：`PASS`（P0=P1=P2=0），报告 SHA-256 `ff37bc64011608d6c51c2bbd10b40f2fb9b177d4c015b26c5389dca60eb825df`。
- 据此在 **U2 范围** 关闭：`G0-REALM-P1-11`、`EP-P1-09`、`TP-03`、`R-05`、`GW-03`、`GW-04`、`R-04`。
- `GW-05` 维持 `PARTIAL_PENDING_REVIEW`（缺失逐跳状态即 fail closed 未实现）；其余 Realm/Endpoint 项仍按原状态。
- 以下为 U2 关闭时的历史快照计数，非当前值；当前计数见 `G2-CURRENT-STATE.md`。
- 计数：`OPEN_G2=22`、`FIXED_PENDING_REVIEW=32`、`PARTIAL_PENDING_REVIEW=3`、`COVERED_BY_P0_POTENTIAL=9`、`CLOSED=15`，合计 81。
- 关闭范围仅限各 Finding 在 U2 的定义；不代表 G2/G3 通过，未推送、未合并、未部署。
