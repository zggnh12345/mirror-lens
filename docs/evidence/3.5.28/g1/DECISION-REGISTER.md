# 3.5.28 G1 决策登记（decision-register）

- 登记日期：2026-12-06
- 批准者：项目所有者 <项目所有者> mason
- 设计基线：R0.26，Blob `f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb`，文件 SHA-256 `c166a5493b60f22ac4d0fcc4835f8aaa92c4189ad8797491a139c49f6950ce04`
- 代码基线：`a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8`
- G0 证据：`docs/evidence/3.5.28/`，27 份，裁决 `G0_COMPLETED_WITH_FINDINGS`，静态发现 `7 P0 / 49 P1 / 25 P2`
- 批准依据：所有者 2026-12-06 消息最终裁决句“15 项按上述值批准；BaseURL Realm 保留；Loopback 默认拒绝；UI §16 正式合并。继续全自动无人值守自行判断自行完成所有后续”；完整审查文本见会话记录及 `g1/OWNER-REVIEW-20261206.md`
- 性质：本文件是 DEC 状态登记，不是代码实施授权，不关闭任何 G0 P0/P1，不构成 G1 PASS 或 G2 授权

## 1. 批准范围

本轮只登记 15 项实际未决 DEC：

- Endpoint/Realm（7）：EP-002、EP-003、EP-006、EP-007、EP-008、EP-009、EP-010
- FakeIP/Resolver/Token（8）：FIP-001、FIP-002、FIP-003、FIP-005、FIP-006、FIP-009、FIP-010、FIP-011

不重新登记已固定项：EP-001（`R0.5_RESOLVED_BY_EXISTING_FREEZE`）、EP-004/EP-005（`R0.8_CONTRACT_FIXED`）、FIP-004（`R0.5_CONTRACT_FIXED`）、FIP-012（`SCOPE_FIXED`）。

## 2. 登记表

| DEC | 状态 | 批准值 | G0 缺口映射 | 设计落点 | G2 实施门禁 |
|---|---|---|---|---|---|
| EP-002 | `APPROVED` | 只从当前 preferred + enabled + 未退役 Endpoint 按同一 Registry Host 快照 Realm；不迁移既有 Realm 行；无可继承策略时走唯一默认策略函数 | `G0-REALM-P1-06`（`realm-policy-audit.md`）；`EP-P1-04`（`endpoint-lifecycle-audit.md`） | R0.26 §3.1 | 快照查询显式过滤 enabled/retired；默认策略补齐 |
| EP-003 | `APPROVED` | 所有 Endpoint 生命周期与 Realm 写入共用同一 `*sql.Conn` 的 `BEGIN IMMEDIATE`；校验/配额/状态/Realm/退役/插入同事务；`AddSource` 初始创建同边界 | `EP-P1-05`（`endpoint-transaction-audit.md`）；`G0-REALM-P1-03`（`realm-transaction-audit.md`）；`EP-P1-06`（`endpoint-lifecycle-audit.md`） | R0.26 §3.3 | 改写 `AddSource/AddEndpoint/RetireEndpoint/SetEndpointPreferred/SetEndpointEnabled` 与批量入口 |
| EP-006 | `APPROVED` | Host 集合=该 Node 全部 `source_host_caps.host`（含 disabled）；缺策略且无默认整笔拒绝，不静默跳过；BaseURL Realm 保留：`normalized(baseHost) != normalized(repoHost)` 时作 primary、官方默认作 extra，相等时只用 `DefaultRealmsFor(repoHost)`；Realm 保留 scheme/host/非默认端口完整 Origin | 直接：`G0-REALM-P1-06`（`realm-policy-audit.md`）；`EP-P1-04`（`endpoint-lifecycle-audit.md`）。间接设计冻结：`G0-REALM-P1-02/07/10`（`realm-policy-audit.md`），不作为 BaseURL Realm 直接证据 | R0.26 §3.1 | 默认种子、BaseURL Realm、端口/Origin 规则 |
| EP-007 | `APPROVED` | 每 Node 最多一个 preferred；preferred 必须 enabled；停用清 preferred；启用不恢复；切换旧/新两端 gen 失效；仅有效状态变化 bump gen；同事务同一 Endpoint 多字段只递增一次 | 直接：`G0-REALM-P1-11`（`realm-summary-audit.md`）；`EP-P1-10`（`endpoint-lifecycle-audit.md`）；间接：`EP-P2-04`（`endpoint-lifecycle-audit.md`） | R0.26 §2 | gen 变更与 preferred 唯一性 |
| EP-008 | `APPROVED` | `BatchUpdateEndpoints()` 新建行 HTTP/HTTPS 均为 0；自动设 1 须独立批准；只约束批量新建，不回填历史 Endpoint | `EP-P1-08`（`endpoint-entry-inventory.md`）；`G0-REALM-P1-05`（`realm-policy-audit.md`） | R0.26 §3.2 | 批量 INSERT 固定 0，历史值不变 |
| EP-009 | `APPROVED`（方案 A） | 零 Endpoint/零 enabled 均为合法不可路由状态；空集合需 `confirm_retire_all=true`；首个 Endpoint 可 disabled；0 Endpoint 记 `skipped_no_endpoint`；不可路由不回退 `base_url`；Trust 首次绑定 preferred/enabled，Host 变化重确认并清旧 IP pin，历史空 pin 不放行 | `EP-P0-01`（`endpoint-lifecycle-audit.md`）；`EP-P1-07/09`（`endpoint-entry-inventory.md`/`endpoint-lifecycle-audit.md`）；`G0-REALM-P1-02`（`realm-policy-audit.md`） | R0.26 §3.5/§3.9/§3.10 | 路由/探测/诊断/Trust fail closed；base_url 兜底删除 |
| EP-010 | `APPROVED` | Endpoint 级 GET/PUT/PATCH/DELETE；旧 Node 级写入口统一拒绝；`BEGIN IMMEDIATE` 内重验归属/状态/Host；只改目标行；health/caps/recovery/event 同事务且不复活 `source_host_caps.enabled`；Node×Host 粗粒度失效；HTTP 例外按目标 Endpoint origin + `allow_plain_http`；COMMIT 后失效缓存 | 直接：`EP-P0-02`（`endpoint-lifecycle-audit.md`）；`G0-REALM-P0-01`（`realm-policy-audit.md`）；`G0-REALM-P1-03/04/05/08/09/10`（`realm-policy-audit.md`）；`G0-REALM-P1-11`（`realm-summary-audit.md`） | R0.26 §3.8 | 新 CRUD；旧接口 409；副作用与缓存 |
| FIP-001 | `APPROVED` | Gateway 独立识别 FakeIP4/FakeIP6；通用 `AllowPrivate` 不授权 FakeIP6 | `P1-2`、`P1-3`（`ip-classification-inventory.md`） | R0.26 §5 | 分类器与 Guard 作用域 |
| FIP-002 | `APPROVED` | 单一地址分类器；先 `Unmap()` 再识别 FakeIP | `P1-2`（`ip-classification-inventory.md`） | R0.26 §5 | 统一分类入口 |
| FIP-003 | `APPROVED` | 完整 DNS 结果一旦出现 FakeIP，所有非空 RRset 必须严格满足族规则，否则整组拒绝 | 无直接 G0 finding；设计冻结，不虚构映射 | R0.26 §5.4 | A/AAAA 分族与整组拒绝 |
| FIP-005 | `APPROVED` | Resolver 故障不 fallback；Canary 失败只关闭 FakeIP，公网继续走同一 Resolver | 无直接 G0 finding；设计冻结，不虚构映射 | R0.26 §5 | 故障路径与 Canary |
| FIP-006 | `APPROVED` | Resolver 只接受 `IP:port`；默认拒绝 Loopback；任何例外另立 DEC，须提供网络命名空间、监听进程、ACL 与隔离证据 | 无直接 G0 finding；设计冻结，不虚构映射 | R0.26 §5 | 地址校验默认拒绝 |
| FIP-009 | `APPROVED` | 所有模式始终独立 Guard/Transport/连接池；FakeIP 启用时用专用 Resolver 但拒绝 FakeIP | `R-05`（`redirect-auth-audit.md`）；`OB-01`（`outbound-path-inventory.md`）；`P1-4`（`resolver-callgraph.md`） | R0.26 §5.7 | Token 独立 Transport |
| FIP-010 | `APPROVED` | 普通、Registry、Token Redirect 分层逐跳校验 | `GW-01/02`（`gateway-policy-callgraph.md`）；`R-01/02/03/04/07/13`（`redirect-path-inventory.md`/`redirect-auth-audit.md`） | R0.26 §5.7/§9.4 | 逐跳状态机、no-reauth、allowlist |
| FIP-011 | `APPROVED` | Token cache 绑定 Endpoint/Policy/Guard/Transport 代际 | `R-10`（`redirect-auth-audit.md`）；`P1-4`（`resolver-callgraph.md`） | R0.26 §5.7 | cache key 增代际 |

## 3. 批准不等于关闭

- 映射只登记已有 G0 finding；无直接 finding 的 DEC 明确写“无直接 G0 finding”，不得虚构 ID 或把设计冻结写成代码已修复。
- 上述 15 项只冻结设计口径。G0 的 `7 P0 / 49 P1 / 25 P2` 仍全部保持 `OPEN_G2`，逐项映射见 `g1/G0-DISPOSITION.md`。
- 尤其：EP-003 批准不表示 `AddEndpoint()` 已改为 `BEGIN IMMEDIATE`；EP-010 批准不表示旧 Node 级 Realm 接口已下线；FIP-009 批准不表示 Token 已与 Gateway Transport 隔离。
- 任何 G2 代码修改、Schema 变更、配置变更、部署或发布仍需所有者另行给出文件级授权。
- 本登记不改变 R0.26 正文的历史状态列；R0.26 §14 的 `PROPOSED` 字样是 R0.26 时点快照，现行状态以本文件为准。

## 4. 变更控制

- 后续若撤销或修改任一批准值，必须在本文件追加新行并注明日期，不得覆盖历史行。
- 后续设计修订（如 R0.27）必须逐项引用本文件的 DEC ID 与批准值；不得另设口径。
- 独立复核必须同时核对本文件、R0.26 设计段落与 G0 证据，不得只核对计数。
