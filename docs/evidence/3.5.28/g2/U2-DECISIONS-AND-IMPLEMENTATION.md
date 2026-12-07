# U2 所有者裁决与实施记录（3.5.28 G2）

- 分支：`feat/3.5.28-g2`
- 代码提交：`86d47fc`（本批实现）
- 基线：`96ed549`（U2 首批测试证据 `210b114`）
- 状态：六项实施完成，均只到 `FIXED_PENDING_REVIEW` / `PARTIAL_PENDING_REVIEW`；**未关闭**，待两路独立复核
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

- `internal/store/endpoint_batch.go`：新增 `ensureSinglePreferred`，在写事务内统计 `enabled=1 AND preferred=1 AND 未退役`；>1 返回 `ErrRealmPreferredConflict`。批量写入后复检，冲突整笔回滚。
- `internal/store/endpoints.go`：`AddEndpoint` 与 `SetEndpointPreferred` 在同一 `BEGIN IMMEDIATE` 事务内先检测；历史重复明确报错，不静默选择、不自动改写。
- `internal/api/endpoints.go`：`ErrRealmPreferredConflict` 映射 409（原 500）。
- 测试：`TestEP_BATCH_RejectsHistoricalMultiplePreferred`、`TestEP_SetPreferredRejectsHistoricalDuplicateWithoutRewrite`。

### 2.2 零 caps 显式跳过

- `initializeEndpointRealms`：`source_host_caps` 为 0 时返回 `PolicyInitialization{Status:"skipped_no_caps"}`，不写任何 Realm 行；不再返回 `ErrRealmPolicyMissing`。
- 该状态经批量响应 `policy_initialization.status` 暴露，可审计；未改变 GW-03 的 target-first fail-closed 规则。
- 测试：`TestEP_BATCH_MissingCapsSucceedsWithSkippedStatus`（原 `MissingCapsRollsBack` 按裁决改写）。

### 2.3 TP-03 同 Host 重勾原子清 pin

- `SetSourceTrusted`：已信任且 Host 未变→幂等；其余重新勾选（含同 Host）→单条 UPDATE 同时写 `pin_host`、`pin_state='needs_reconfirmation'`，清空 `pin_ipv4/pin_ipv6/pin_confirmed_at/pin_grace_until`；首次勾选只记录 Host。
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

- `internal/safehttp`：新增 `Guard.Clone()`，以同一 `Options` 构造新实例（独立 Client/Transport/连接池），保留 AllowPrivate/FakeIP 等策略。
- `gateway.New`：`TokenGuard==nil` 时使用 `guard.Clone()`，不再共享 Gateway Guard。
- 测试：`TestGuardCloneIsolatesClientAndKeepsPolicy`（实例/Transport 不同、AllowPrivate 保留、FakeIP 仍拒绝）。

## 3. 未实施（超出本次裁决或仍阻塞）

- Realm `G0-REALM-P1-05/06/10`：待下一批（P1-10 严重度口径未定）。
- Endpoint `EP-P1-03/04/05/07`：待下一批；`EP-P1-07` 服务端已修但 UI 集成未验。
- GW-05 的“缺失即 fail closed”与 GW-04 的“单一 Store helper”形式要求：未改。
- HTTPS Realm 端口（B2）、P1-10 严重度、`source_host_caps` 其他口径：按裁决维持现状。
- `EP-P2-05`：审计判为 G0 误读，待独立复核后按误判关闭。

## 4. 证据

| 项 | 值 |
|---|---|
| 门禁 `logs/u2-gate.log` | gofmt / diff --check / build / vet / 全量测试 / store+safehttp+redirecttrust `-race`；6 项 EXIT 0；HEAD=`86d47fc`；SHA-256 `94fe7dc5735babaf003bf52487356b97f3ad911bd3e1c7f2b633371b219a3f04` |
| 具名 `logs/u2-named-tests.log` | 16 项 PASS、全部 EXIT 0；HEAD=`86d47fc`；SHA-256 `5e0967dae388b5153ca6825371e6428d75e87f09ec42eadaab371ddf4d4367b2` |
| 审计 `u2-audit/AUDIT-REALM.md` | SHA-256 `bae70b2cdc6f40c42b4b79351d09723b68eea5561b08fe1c8f8e610facd09498` |
| 审计 `u2-audit/AUDIT-ENDPOINT.md` | SHA-256 `45bcac7ce8a2a0e611c54fba423592825a6c09057c0558f87e6f01836b0349ac` |
| 审计 `u2-audit/AUDIT-GATEWAY.md` | SHA-256 `57db7f98a1233d125fc1db8305559a4b19a2cf46ffb4261ddfd42d8b24ff9cdb` |

## 5. 状态与复核

| Finding | 状态 | 说明 |
|---|---|---|
| G0-REALM-P1-11 | FIXED_PENDING_REVIEW | 串行化事务内检测 + 409 + 两项测试 |
| EP-P1-09 | FIXED_PENDING_REVIEW | POST 废弃、首个 Endpoint 走 batch、零 caps 显式跳过；遗留 `AddEndpoint` 仅测试使用 |
| TP-03 | FIXED_PENDING_REVIEW | 同 Host 重勾原子清 pin + 幂等测试 |
| R-05 | FIXED_PENDING_REVIEW | 独立 Clone + 隔离测试 |
| GW-05 | PARTIAL_PENDING_REVIEW | 旧兼容分支已删；缺失即 fail closed 未做 |
| GW-03 / GW-04 / R-04 | FIXED_PENDING_REVIEW | `210b114` 具名证据，待复核 |

两路独立复核通过前不得关闭任何一项，也不得宣布 U2/G2 完成。
