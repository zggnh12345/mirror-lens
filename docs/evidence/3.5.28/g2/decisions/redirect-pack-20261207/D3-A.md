# D3 独立顾问 A — 候选 Endpoint 跨 Origin Redirect 决策分析

- 仓库：`/opt/data/cache/scratch/3.5.27-impl`
- 分支：`feat/3.5.28-g2`
- HEAD：`e2bb9ed52b491888a836a7c5baba936855c9bdd9`
- 代码快照：`f67fbe66153921bf587c5a9b3dc765b854f8af12`（HEAD^；`git diff --stat f67fbe6..HEAD -- internal/` 为空）
- 方式：只读；未修改代码、Schema、配置或测试；未切换分支；未读取 `REDIRECT-A.md` / `REDIRECT-B.md` 正文
- 定位：独立顾问意见，不是裁定，不替代所有者对 D3 的裁决
- 运行核验：`go test ./internal/gateway -run 'TestGW02_|TestR01_|TestR02_|TestApplyRedirectPolicy' -count=1` 通过（exit 0）

---

## 1. 结论摘要

D3 的冲突不是措辞冲突，而是两类目标在数据模型上天然互斥：

1. R-03/S-17/S-20 要求“同 Node 其他 enabled Endpoint 可达”，并按 A 类绑定目标 `PolicySnapshot`。
2. GW-02 冻结规则要求“候选源跨 Origin 一律拒绝”。

而 `source_endpoints` 的 `UNIQUE(node_id, origin)`（`internal/store/schema/canonical.sql:81`；冻结模型见 `docs/3.5.27-design-freeze.md:15`）意味着：**同一 Node 的“另一个 Endpoint”必然具有不同的 Origin**。因此“同 Node 其他 Endpoint 可达”在实现上就是“候选源跨 Origin 可达”，没有“同 Node 但同 Origin 的另一 Endpoint”这种中间态。只要 GW-02 保持“一律拒绝”，R-03 的 A 类就只能覆盖同 Origin（即同一 Endpoint），无法覆盖“其他 Endpoint”。

当前代码选择的是 GW-02：候选源在 `internal/gateway/gateway.go:738-743` 先按完整 Origin 判断，跨 Origin 直接返回 `ErrPolicyMissing`，且在调用解析器前拒绝。因此 R-03 的跨 Endpoint 分支当前不可达。

顾问建议（非裁定）：在所有者裁决前保持现状；若所有者决定满足 R-03，优先采用“仅同 Node + 显式 allowlist、默认空表 fail-closed”的分阶段方案，而不是无条件放开同 Node。无条件放开会把“Node 内所有 Endpoint”变成隐式信任域，与 `docs/3.5.25-unattended-delivery.md:1692-1693` 的“不得因逻辑节点相同就假定认证/证书属性相同、跨 Endpoint 接管需确认同一 Registry 与内容完整性”相冲突。

---

## 2. 事实基线

### 2.1 需求与冻结规则的原文位置

- R-03 的 A 类定义：`docs/drafts/3.5.28-r28/3.5.28-版本总任务书-R0.28.md:1438`、`:1510`、`:1521-1524`、`:1607-1612`。
  - A 类：仅适用于候选 Node；`to` 的 Origin 精确匹配同一 Node 的 `enabled=1`、非 tombstone Endpoint；绑定目标 Endpoint 的 `PolicySnapshot`；只允许按目标 Realm 认证。
  - 分类顺序 O→A→disabled→retired→B→C→Unknown 命中即停：`:1507-1515`。
  - S-17/S-20 明确要求“Redirect 到当前 Node 另一个 Endpoint”使用 `ResolveTarget` 并允许按目标 Realm 认证：`:2342`、`:2345`。
- GW-02 冻结规则：`docs/evidence/3.5.28/g2/G2-LEDGER.md:15` 明确“候选源只允许同 Origin 且 ResolveTarget 绑定 Endpoint ID/gen；跨 Origin 拒绝”。
- D3 冲突登记：`docs/evidence/3.5.28/g2/decisions/REDIRECT-RULING.md:13`，并明确本批 BLOCKED、未改代码（`:7-19`）。
- G3C-B 对 R-03 的现状判定：`docs/evidence/3.5.28/g2/g3c-review/REVIEW-G3C-B.md:78-96`（逐跳分类/写回缺失）、`:225-229`（R-03 未闭合，D3 仍 BLOCKED）。

### 2.2 当前代码实际行为

调用链（生产）：

1. `Gateway.New` 给 `CheckRedirect` 固定传 `cdn=false`：`internal/gateway/gateway.go:300-303`；`applyRedirectPolicy` 的第三参数已被忽略（`:694` 的 `_ bool`）。
2. `applyRedirectPolicy` 读取当前 Context 的 `PolicySnapshot`：`gateway.go:701-704`。
3. 官方路径（`p.SourceID == 0`）：跨 Origin 一律按 `RedirectCDN` 处理，清 `Authorization`/`Cookie` 并设置 no-reauth，然后直接返回；没有 allowlist：`gateway.go:716-735`；CDN 规则见 `internal/v2auth/identity.go:274-281`。
4. 候选路径（`p.SourceID > 0`）：先算 `sameOrigin := fromEP.Equal(toEP)`（`gateway.go:714`）；跨 Origin 在 `:740-743` 直接拒绝，且不调用解析器；同 Origin 才调用 `RedirectPolicy(RedirectRegistry, ...)` 与 `recheckRedirectPolicy`（`:744-747`）。
5. `recheckRedirectPolicy` 在候选路径调用 `ResolveTarget(ctx, p.SourceID, p.LogicalHost, to)`（`gateway.go:772-781`），但只比较 `EndpointID/EndpointGen/CredGen/CredGenKnown/PolicyGen/AllowPlainHTTP/SourceOrigin`，比较成功后直接 `return nil`（`:782-788`），**没有把目标快照写回 Context**。官方分支 `:790-802` 在生产路径不可达（`:735` 已返回）。

`ResolveTarget` 本身已经具备“同 Node + 精确 Origin + enabled + 非退役”的数据库约束：

- `internal/store/policy.go:137-145`：`WHERE e.node_id=? AND e.origin=? AND e.enabled=1 AND instr(e.origin,'#retired-')=0`；无行即 `ErrPolicyMissing`。
- 同一查询还要求目标 Endpoint 存在 `source_realm_policy p ... p.host=?`（`policy.go:137-142`），即目标 Endpoint 必须为同一逻辑 Registry Host 配置了 Realm 策略。

也就是说，**A 类所需的安全边界在 Store 层已经存在**；D3 争议点是 Gateway 是否允许走到这个解析，以及是否再叠加一层显式授权。

### 2.3 与 D3 直接相关的缺口（放开前的硬前提）

这些不是 D3 本身，但任何“放开跨 Origin”的方案都必须先补齐，否则会把已知缺陷变成可利用路径：

1. **目标快照写回缺失（R-03/R-13）**：`gateway.go:782-788` 只比较不写回；下一跳 `registryAuthTransport.RoundTrip` 仍读旧策略（`internal/gateway/registryprivate.go:208-212`）。
2. **源 Realm Token 可被发往目标 Host（C-08 类风险）**：`RoundTrip` 用 Context 旧策略校验 Challenge Realm（`registryprivate.go:240-247`），token key 用旧策略的 `LogicalHost/EndpointID`（`:177-194`、`:258-261`），`sendBearer` 发往当前 URL（`:356-361`）。若跨 Origin 放开但不写回目标快照，目标 Host 可返回“源 Realm”的 Challenge，诱导把源 Realm Token 发到目标 Host。
3. **Cookie 未清理**：候选跨 Origin 分支没有 `Cookie` 删除；只有官方跨 Origin 分支在 `gateway.go:731-734` 删 `Cookie`。`RedirectPolicy` 的 Registry 分支只返回 `StripAuth`，不表达 Cookie（`identity.go:282-285`）。同父域/子域重定向时不能依赖标准库自动去 Cookie。
4. **SNI 仍取旧策略**：`internal/gateway/sni.go:34-38` 从 `PolicyFromContext` 读取 `TLSServerName`；若不写回目标快照，跨 Origin 目标会用源 Endpoint 的 SNI，导致 TLS 校验失败或虚拟主机错配。`TLSServerName` 字段定义见 `internal/v2auth/policy.go:44-45`。
5. **候选源凭据当前关闭**：`registryprivate.go:406-410` 只有 `IdentityOfficial && policy.Official && policy.SourceID==0` 才读取凭据；候选源一律 `has=false`。这降低了当前凭据泄露风险，但也意味着“A 类按目标 Realm 认证”目前只能是匿名 Token；将来启用候选源凭据（A2）后，同 Node 无条件放开的风险会显著上升。
6. **disabled/retired 未区分错误码**：`ResolveTarget` 无行统一 `ErrPolicyMissing`（`store/policy.go:144-145`），`recheckRedirectPolicy` 也只返回 `ErrPolicyMissing`（`gateway.go:778-787`）；S-21/S-22 要求可区分的 `redirect_endpoint_disabled` / `redirect_endpoint_retired`（任务书 `:2346-2347`）。

---

## 3. 方案比较

### 方案 A：保持拒绝（现状 / GW-02）

**行为**：候选源任何跨 Origin 302 都在 `gateway.go:740-743` 拒绝；同 Origin（同一 Endpoint）仍可按 `ResolveTarget` 校验。

**身份绑定**：不新增身份面；`v2auth.Identity` 仍由 `sourceID + host` 构造（`internal/v2auth/identity.go:55-65`），重定向链不会切换到目标 Endpoint 身份。安全上最简单，但 R-03/S-17 的“另一个 Endpoint”永远不可达。

**SSRF/越权**：不新增候选源出站路径；候选源仍只能访问自身 Origin。SSRF 面主要由官方跨 Origin 的无 allowlist 分支决定（G3C-B P1-01，`gateway.go:716-735`），D3 不是主门。

**凭据与 Cookie**：候选跨 Origin 不发生，因此没有跨 Origin Cookie/凭据转发问题；候选源本身也没有凭据（`registryprivate.go:408`）。

**SNI**：不发生跨 Origin，无 SNI 切换问题。

**测试**：`TestGW02_CandidateCrossOriginRedirectRejected`（`internal/gateway/g2_redirect_test.go:47-59`）继续通过；但 R-03/S-17/S-20 无实现，验收仍不通过。

**回滚**：无需回滚；零代码变更。

**结论**：满足 GW-02，不满足 R-03；功能上会让“同 Node 多 Endpoint 互相接管”的镜像节点在 302 时 503。若产品当前没有真实的多 Endpoint 接管链路，这是可接受的最低风险状态；但不能宣称 R-03 已闭环。

### 方案 B：仅同 Node + 显式 allowlist（默认空表 fail-closed）

**行为**：允许候选源跨 Origin，但必须同时满足：
1. 目标 Origin 精确命中同 Node 的 `enabled=1`、非 tombstone Endpoint（复用 `ResolveTarget` 的 `node_id/origin/enabled/retired` 约束，`store/policy.go:137-145`）；
2. 目标 Endpoint 对当前逻辑 Host 有 Realm 策略（同上查询的 `p.host=?`）；
3. 命中一条**显式 A 类 allowlist**；未配置、空表、加载失败一律拒绝；
4. 写回目标 `PolicySnapshot`，清 `Authorization`/`Cookie`，按目标 Realm 认证，SNI 取目标策略。

**身份绑定**：allowlist 选择必须使用不可变的 `RegistryRequestIdentity`（`sourceID`、`logicalHost`），不得用 `from.Host` / `to.Host` / 当前跳 `PolicySnapshot.LogicalHost` 选择；任务书 `:1462-1503`、`:1501`、`:1595`。目标 Endpoint 只改变“逐跳策略/凭据 Host”，不改变 Registry 权威身份。建议键：`(scope=candidate, source_id, logical_host, kind=endpoint, target_origin)`；`target_origin` 必须含 scheme+host+有效端口，不能复用 B/C 只允许 443 的匹配管道（任务书 `:1547-1549`）。

**SSRF/越权**：比方案 C 更强。目标必须是管理员已登记的同 Node Endpoint，再叠加显式 opt-in；被攻陷的候选源不能把流量导向未批准的同 Node Endpoint。缺点是 allowlist 运维成本与漏配风险。

**凭据与 Cookie**：跨 Origin 首跳必须删 `Authorization` 与 `Cookie`；目标快照写回后，Token cache key 使用目标 `EndpointID/EndpointGen/PolicyGen/LogicalHost`（`registryprivate.go:181-194`），不会复用源 Realm Token。候选源凭据当前关闭（`registryprivate.go:408`）；将来启用 A2 时，显式 allowlist 可把“哪些 Endpoint 可接收 Host 级凭据”限制在已批准集合。

**SNI**：写回目标快照后，`sni.go:35` 读取目标 `TLSServerName`；目标为空时回退目标 URL Host（`sni.go:34`），行为正确。

**测试**：
- 保留 `TestGW02_CandidateCrossOriginRedirectRejected` 作为“未命中 allowlist 时仍拒绝”的回归；新增“命中 allowlist 的同 Node 跨 Origin 放行”。
- 必测：allowlist 空表 fail-closed；跨 `source_id`/`logical_host` 键隔离；disabled/retired 目标；同 Origin 不同端口；目标 Endpoint 快照写回；`PolicyFromContext` 下一跳为目标快照；Cookie/Authorization 清理；源 Realm Token 不得发往目标；SNI 使用目标 `TLSServerName`。
- 现有 `TestGW02_CandidateSameOriginBindsTargetSnapshot`（`g2_redirect_test.go:61-79`）名不副实：它只断言 `ResolveTarget` 调用次数与 gen 漂移，没有断言 Context 写回；应补强。

**回滚**：清空/删除对应 allowlist 条目即对该键 fail-closed；若 allowlist 是版本化代码数据，需要重新部署；建议同时提供默认关闭的运行时开关。移除单条只影响同键，不影响其他 `source_id/logical_host`（任务书 `:1563-1564`）。

**结论**：在满足 R-03 的方向上风险最低，但它是“有条件满足”，不是 R-03 的字面全量满足；需要所有者明确接受“未登记的同 Node Endpoint 仍不可达”。

### 方案 C：仅同 Node，无额外 allowlist（纯 R-03 A 类）

**行为**：以 Endpoint 表 + Realm 策略作为隐式 allowlist；任何同 Node、`enabled=1`、非 tombstone、对当前逻辑 Host 有 Realm 策略的 Endpoint 都可作为 A 类目标。仍要求目标快照写回、Cookie/Authorization 清理、SNI 绑定。

**身份绑定**：与方案 B 相同，必须使用不可变 `RegistryRequestIdentity`；但少了显式 allowlist 这一层，身份只用于分类/审计，不用于授权选择。

**SSRF/越权**：目标仍被 `node_id` + 精确 Origin + enabled + 非退役 + Realm 策略约束，且拨号层 `safehttp.Guard` 会拒绝私网/回环（除非 `AllowPrivate`）；因此不是任意 SSRF。但信任边界从“源 Endpoint”扩大到“同 Node 全部 Endpoint”。A.3 原则明确：同 Node 不得自动假定 Realm/认证挑战/证书身份相同，跨 Endpoint 接管需确认同一 Registry 服务与内容完整性（`docs/3.5.25-unattended-delivery.md:1692-1693`）。方案 C 把“同 Node”当作充分条件，和该原则存在张力。

**凭据与 Cookie**：当前候选凭据关闭，风险主要是 Cookie/匿名 Token；将来启用候选源凭据后，任何一个被攻陷的同 Node Endpoint 都可能通过 302 把凭据引到自己，属于 Host 级凭据越权。Cookie 同样必须显式清理（现状候选分支不清理）。

**SNI**：同方案 B；不写回目标快照就会用错 SNI。

**测试**：必须修改/替换 `TestGW02_CandidateCrossOriginRedirectRejected` 的语义（所有者批准），新增同 Node 跨 Origin 放行、不同 Node 拒绝、未登记 Origin 拒绝、disabled/retired、端口、Cookie、SNI、Token 隔离等用例；测试面比方案 B 更大，因为“允许”是默认而非例外。

**回滚**：没有 per-target 开关；只能回滚代码、关闭全局特性，或禁用/退役目标 Endpoint。爆炸半径大于方案 B。

**结论**：最贴近 R-03/S-17 字面，但与 GW-02 冻结规则正面冲突；在候选源凭据启用、内容完整性未验证、多 Endpoint 认证等价性未取证的前提下，不建议作为默认行为。

### 3.4 维度对比矩阵

| 维度 | A 保持拒绝 | B 同 Node + 显式 allowlist | C 同 Node 无额外 allowlist |
|---|---|---|---|
| R-03/S-17 覆盖 | 不覆盖“其他 Endpoint” | 有条件覆盖（仅已登记目标） | 字面覆盖 |
| 与 GW-02 关系 | 完全一致 | 原则冲突，但默认空表时行为等价 | 直接冲突，需改冻结测试 |
| 身份绑定 | 不变 | 必须绑定不可变 `RegistryRequestIdentity` + 目标 Origin | 同 B，但无显式授权键 |
| SSRF 面 | 最小 | 小（DB + allowlist 双重限制） | 中（DB 限制，信任全部同 Node Endpoint） |
| 被攻陷候选源的横向移动 | 无 | 仅 allowlist 目标 | 全部同 Node Endpoint |
| 凭据风险（当前） | 无跨 Origin 转发 | 清理后可接受；候选凭据当前关闭 | 清理后可接受；未来 A2 风险高 |
| Cookie | 无跨 Origin | 必须新增显式清理 | 必须新增显式清理 |
| SNI | 无切换 | 目标快照写回后正确 | 同 B |
| 测试改动 | 0 | 新增为主，GW-02 测试可保留 | 必须改 GW-02 测试语义 |
| 回滚 | 无需 | 删 allowlist / 关开关，粒度细 | 代码回滚/全局开关，粒度粗 |
| 实施风险 | 低（但不满足需求） | 中 | 高 |

---

## 4. 风险清单

- **R1（凭据越权，最高）**：在 R-07 不可变身份、`RedirectHopState`、目标快照写回之前放开 A，会把源策略/源 Realm Token 带到目标 Host（`registryprivate.go:240-261`、`:356-361`）。这不是理论问题：G0 已把同类路径记为 C-08（`docs/evidence/3.5.28/redirect-path-inventory.md:118-133`）。
- **R2（Cookie 泄露）**：候选跨 Origin 分支不删 `Cookie`（`gateway.go:738-747`）；同父域 302 可能保留 Cookie。必须在 A 放行前显式删除。
- **R3（SNI 错配）**：不写回目标快照时 `sni.go:35` 使用源 `TLSServerName`；轻则 TLS 失败，重则 SNI 与 Host 不一致导致虚拟主机错配。
- **R4（同 Node 信任放大）**：方案 C 把 Node 内所有 Endpoint 变成隐式信任域，与 A.3 原则 7/8 冲突（`3.5.25-unattended-delivery.md:1692-1693`）。
- **R5（未来 A2 放大）**：候选源凭据一旦启用，方案 C 会让被攻陷的同 Node Endpoint 获得 Host 级凭据；方案 B 的 allowlist 可作为补偿控制。
- **R6（allowlist 运维/绕过）**：方案 B 若用 `from`/`to`/当前跳策略选 allowlist，重定向可绕过；必须只用不可变身份（任务书 `:1501`、`:1595`）。漏配会造成合法链路 503。
- **R7（端口/管道不一致）**：A 类目标是 Endpoint 精确 Origin，可能非 443；B/C allowlist 管道只允许 443（任务书 `:1547-1549`）。若复用同一匹配器会误拒或误放，需要独立 A 匹配管道。
- **R8（可观测性）**：disabled/retired 目前都表现为 `ErrPolicyMissing`，无法区分；需补 S-21/S-22 错误码。
- **R9（测试冻结冲突）**：`TestGW02_CandidateCrossOriginRedirectRejected` 固化了“一律拒绝”（`g2_redirect_test.go:47-59`）；方案 C 必须所有者批准改测试，方案 B 可保留其“未命中 allowlist 仍拒绝”的语义。
- **R10（D1 未决）**：官方跨 Origin 仍无 allowlist（G3C-B P1-01，`gateway.go:716-735`）。D3 的候选 A 限制不应被用来掩盖官方 CDN 的 SSRF/allowlist 缺口；两项应分别裁决。

---

## 5. 顾问建议（非裁定）

1. **在所有者裁决前保持方案 A**。D3 是所有者未决事项，`REDIRECT-RULING.md:7-19` 已明确 BLOCKED；主控或顾问都不应自行改变 GW-02。
2. **若所有者决定满足 R-03，建议优先方案 B**：
   - A 类 allowlist 默认空表、fail-closed，并提供默认关闭的运行时开关；
   - 只在目标 Origin 精确命中同 Node、`enabled=1`、非 tombstone、且对当前 `logical_host` 有 Realm 策略时放行；
   - allowlist 选择只用不可变 `RegistryRequestIdentity`，目标 Origin 作为条目匹配值，不进入身份；
   - 放行前完成目标快照写回、`Authorization`/`Cookie` 清理、SNI 绑定、源 Realm Token 隔离；
   - disabled/retired 返回可区分错误码。
3. **不建议无条件采用方案 C 作为默认行为**。若所有者希望最终走向“同 Node 全量可达”，建议把它作为方案 B 之后的独立阶段，并以“同 Node Endpoint 认证/证书等价性 + 内容完整性”的取证为前提（A.3 原则 8），另立 DEC。
4. **方案 B 的验收建议**：
   - 未登记的同 Node 跨 Origin 目标仍返回 `redirect_target_untrusted` 或等价错误；
   - 已登记目标放行后，下一跳 `PolicyFromContext` 必须是目标快照，Token key 不得复用源 Endpoint；
   - 目标收到 401/Bearer Challenge 时只能按目标 Realm 取 Token，绝不能使用源 Realm；
   - 目标 SNI 必须等于目标 Endpoint 的 `tls_server_name`（为空则目标 URL Host）；
   - Cookie/Authorization 在跨 Origin 首跳必须为空；
   - 不同 Node、disabled、retired、端口不匹配、空 allowlist 全部 fail-closed。
5. **回滚建议**：方案 B 以“清空 allowlist 即回退到 GW-02 行为”为设计目标；若 allowlist 为编译期数据，需同时提供运行时开关，避免故障时只能发版。

---

## 6. 证据索引

### 6.1 决策/需求文档

- `docs/evidence/3.5.28/g2/decisions/REDIRECT-RULING.md:7-19` — D3 BLOCKED，R-03/R-06/R-07/R-13 仍 OPEN。
- `docs/evidence/3.5.28/g2/G2-LEDGER.md:15` — GW-02 冻结语义：候选跨 Origin 拒绝。
- `docs/drafts/3.5.28-r28/3.5.28-版本总任务书-R0.28.md:1438` — 每跳 O/A/disabled/retired/B/C/unknown 分类与 A 类 `ResolveTarget` 要求。
- 同上 `:1510` — A 类定义：同 Node、enabled、非 tombstone、精确 Origin、绑定目标快照。
- 同上 `:1507-1515` — 分类顺序与命中即停。
- 同上 `:1521-1524` — A 类字段保留、disabled/retired 全量查询、fail closed。
- 同上 `:1607-1612` — A 类 `WithHopState` 绑定目标快照、跨 Origin 清头、按目标 Realm 认证。
- 同上 `:1462-1503` — 不可变 `RegistryRequestIdentity`、`identityHost`/`policyHost` 分轴、禁止用 from/to Host 选 allowlist。
- 同上 `:1547-1549` — B/C allowlist 仅 443 的规范化管道（与 A 的 Endpoint Origin 不同）。
- 同上 `:2342`、`:2345` — S-17/S-20：当前 Node 另一 Endpoint 使用 `ResolveTarget`、Blob 不得预判 CDN。
- `docs/3.5.25-unattended-delivery.md:1692-1693` — 同 Node 不得自动假定认证/证书相同；跨 Endpoint 接管需确认同一 Registry 与内容完整性。
- `docs/3.5.27-design-freeze.md:15` + `internal/store/schema/canonical.sql:81` — `UNIQUE(node_id, origin)`，故“另一 Endpoint”必然不同 Origin。

### 6.2 代码

- `internal/gateway/gateway.go:300-303` — `CheckRedirect` 固定传 `cdn=false`。
- `internal/gateway/gateway.go:688-694` — `applyRedirectPolicy` 唯一裁决入口，第三参数已忽略。
- `internal/gateway/gateway.go:701-704` — 从 Context 读取当前 `PolicySnapshot`。
- `internal/gateway/gateway.go:716-735` — 官方跨 Origin 按 CDN 处理，无 allowlist；清 `Authorization`/`Cookie`，设置 no-reauth。
- `internal/gateway/gateway.go:738-743` — 候选跨 Origin 在任何解析前直接拒绝。
- `internal/gateway/gateway.go:744-747` — 候选同 Origin 才调用 `RedirectPolicy` + `recheckRedirectPolicy`。
- `internal/gateway/gateway.go:753-803` — `recheckRedirectPolicy`；`:772-781` `ResolveTarget`；`:782-788` 只比较不写回；`:790-802` 官方分支生产不可达。
- `internal/v2auth/identity.go:200-207` — 仅 Registry/Token/CDN 三类，无 A/B/C/O 分类。
- `internal/v2auth/identity.go:225-281` — `RedirectPolicy`；`:255-257` 拒绝 HTTPS→HTTP；`:274-281` CDN 仅 HTTPS/GET/HEAD；`:282-285` Registry 只返回 `StripAuth`/`RecheckPolicy`，不表达 Cookie。
- `internal/gateway/registryprivate.go:197-207` — `RoundTrip` 的 no-reauth 短路；仅官方跨 Origin 会设置。
- `internal/gateway/registryprivate.go:208-212` — 非 no-reauth 时读 Context 旧策略。
- `internal/gateway/registryprivate.go:240-261` — 用旧策略校验 Challenge Realm，token key 用旧 Endpoint/LogicalHost。
- `internal/gateway/registryprivate.go:356-361` — `sendBearer` 发往当前 URL。
- `internal/gateway/registryprivate.go:367-403` — `authSnapshot` 的 stale 重解析仍走 Node 级 `Resolve`（`:380`）。
- `internal/gateway/registryprivate.go:406-417` — 候选源一律无凭据；官方凭据按目标 Host 绑定。
- `internal/gateway/sni.go:24-38` — SNI 从 `PolicyFromContext.TLSServerName` 读取。
- `internal/v2auth/policy.go:23-46` — `PolicySnapshot` 字段；`:44-45` `TLSServerName`。
- `internal/store/policy.go:119-145` — `ResolveTarget` 按 `node_id + origin + enabled + 非退役 + Realm 策略` 精确匹配；无行统一 `ErrPolicyMissing`。
- `internal/gateway/g2_redirect_test.go:47-59` — GW-02 跨 Origin 拒绝测试，断言 `calls==0`。
- `internal/gateway/g2_redirect_test.go:61-79` — 同 Origin 测试；只断言调用次数/gen，不断言快照写回。
- `internal/gateway/g2_redirect_test.go:81-99` — 官方跨 Origin 放行并清头/no-reauth；无 allowlist 的固化证据。
- `internal/gateway/redirect_policy_test.go:160-174` — 官方跨 Host Registry 只清 `Authorization`，不涉及 Cookie/候选 A。

### 6.3 G3C-B 相关

- `docs/evidence/3.5.28/g2/g3c-review/REVIEW-G3C-B.md:57-76` — 官方跨 Origin 无 allowlist（P1）。
- 同上 `:78-96` — 逐跳分类/快照写回缺失（P1）。
- 同上 `:98-116` — 无不可变 `RegistryRequestIdentity` / initial snapshot（P1）。
- 同上 `:225-229` — R-03/R-06/R-07/R-13 未闭合，D1-D4 仍 BLOCKED。

---

## 7. 限制与未决

- 未读取其他顾问报告正文；未使用真实多 Endpoint 302 链路、真实 CDN、真实 DNS/TLS 抓包。结论来自当前 HEAD 代码、任务书/裁定文档与既有测试。
- 未运行全仓 `-race`；仅运行第 1 节列出的定向测试。
- 未对“生产是否存在真实同 Node 跨 Origin 302”做取证；这属于所有者裁决 D3 时需要的产品事实。
- 未裁决 D3，也未建议修改任何冻结规则；方案 B/C 的“建议”仅为顾问输入。
- 若所有者选择方案 B/C，建议另立 DEC 明确：A 类 allowlist 是否新增 `kind=endpoint`、端口策略、候选源凭据启用前置条件、以及 GW-02 测试的变更授权。
