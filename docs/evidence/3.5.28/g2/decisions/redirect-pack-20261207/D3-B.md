# D3 独立顾问 B 报告：候选 Endpoint 跨 Origin Redirect 决策

- 仓库：`/opt/data/cache/scratch/3.5.27-impl`
- 分支：`feat/3.5.28-g2`
- HEAD：`e2bb9ed52b491888a836a7c5baba936855c9bdd9`
- 代码快照：`f67fbe66153921bf587c5a9b3dc765b854f8af12`（`f67fbe6..HEAD` 仅 4 个 docs 证据文件，生产代码零差异）
- 方式：只读静态分析；未修改生产代码、测试、Schema、配置；`git status --porcelain` 为 0 行。
- 边界：本报告只依据任务书、冻结裁定、台账和当前代码，不引用 A/C 线顾问结论，不替所有者裁决。

## 0. 结论摘要

1. **冲突是真实的，不是文档措辞问题。** R-03 的 A 类定义明确覆盖“当前 Node 的其他 enabled Endpoint”，并明确写了“A 类跨 Origin 时先清理旧 Authorization/Cookie，再按目标 Realm 生成认证”（任务书 `:1487`、`:1588`）；S-17 也要求“Redirect 到当前 Node 另一个 Endpoint”并“允许按目标 Realm 认证”（`:2319`）。GW-02 冻结实现则是“候选源只允许同 Origin，跨 Origin 拒绝”（`docs/evidence/3.5.28/g2/G2-LEDGER.md:15`，代码 `internal/gateway/gateway.go:740-742`）。
2. **当前代码不具备安全放开跨 Origin 的前置条件。** 候选路径虽然调用了 `ResolveTarget`，但解析结果 `np` 只做比较后丢弃（`gateway.go:778-788`）；下一跳仍使用源 `PolicySnapshot`。同时没有 `RegistryRequestIdentity`、`RedirectHopState`、`CredentialTargetHost`（全仓 0 命中），候选凭据路径本身也不存在（`registryprivate.go:406-410`）。
3. **因此“仅同 Node + 显式 allowlist”和“纯 R-03 生命周期授权”都不是改一行 `sameOrigin` 判断即可完成；** 两者都需要先完成 D4 的逐跳 snapshot 写回，若要求 S-17 的“按目标 Realm 认证”还需要 A2 的候选凭据 Host 绑定；O2 还需要扩展当前冻结的 allowlist 键/枚举（现有 `kind` 只有 `cdn|external`，`scope` 只有 `official|candidate`，`task book :1506`、`:1540`）。
4. **建议（顾问建议，不是裁决）：本批不改变行为，维持 O1；** 若所有者决定关闭 R-03，建议选 O2 的分阶段版本，且必须先完成 D4/A2 并另立 DEC 扩展 allowlist 契约。不建议直接采用 O3（纯生命周期授权），因为它把“Node 配置分组”当成安全边界，缺少独立取证与 HTTPS-only 约束。

---

## 1. 冲突事实与冻结边界

### 1.1 R-03 的要求

任务书 §5.7.2 的分类顺序把 A 类定义为：

> **A：当前 Node 的有效 Endpoint。** 仅适用于候选 Node；`to` 的 Origin 精确匹配同一 Node 的 `enabled=1`、非 tombstone Endpoint。绑定目标 Endpoint 的 `PolicySnapshot`，只允许按目标 Realm 认证。  
> ——`docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md:1487`

A 类绑定规则进一步明确：

> A 类跨 Origin 时先清理旧 `Authorization`/`Cookie`，再按目标 Realm 生成认证；同 Origin 也不得把旧策略对象当作目标策略。  
> ——任务书 `:1588`

验收用例 S-17/S-20 同样要求：

> S-17 Redirect 到当前 Node 另一个 Endpoint：使用 `ResolveTarget`；下一跳 PolicySnapshot 绑定目标 Endpoint ID/Gen/PolicyGen；允许按目标 Realm 认证。  
> ——任务书 `:2319`
>
> S-20 Blob 重定向到同 Node Endpoint：不得因 `ResourceKind=Blob` 预先走 CDN 分支；必须按实际目标分类为 A 类。  
> ——任务书 `:2322`

这说明 R-03 的“A 类”不是“同 Origin 的另一个路径”，而是**同一 Node 下、不同 Origin 的其他 enabled Endpoint**；否则 `:1588` 的“A 类跨 Origin”没有适用对象。

### 1.2 GW-02 的冻结口径

台账写的是：

> GW-02：每跳按目标 Origin 分类：候选源只允许同 Origin 且 ResolveTarget 绑定 Endpoint ID/gen；跨 Origin 拒绝；官方跨 Origin 走 CDN 语义并 no-reauth。  
> ——`docs/evidence/3.5.28/g2/G2-LEDGER.md:15`

当前代码与测试把该口径固化：

- `internal/gateway/gateway.go:738-742`：候选源 `!sameOrigin` 直接 `metrics.AuthPolicyMissing()` 并返回 `ErrPolicyMissing`，注释写明“不允许借重定向切换到其他 Host/端口”。
- `internal/gateway/g2_redirect_test.go:47-59`：`TestGW02_CandidateCrossOriginRedirectRejected` 断言候选跨 Origin 必须拒绝，且 `r.calls == 0`（不得回退 Node/目标解析）。

`REDIRECT-RULING.md:13` 已把 D3 记为所有者未决：

> R-03 要求同 Node 其他 enabled Endpoint 可达，GW-02 已批准规则是候选跨 Origin 一律拒绝；两者直接冲突，必须由所有者裁决，不能主控自选。

**结论：O1 与 O2/O3 的差异不是“实现完整度”，而是“是否改写 GW-02 已冻结的候选跨 Origin 拒绝规则”。** O1 保持冻结；O2/O3 都必须由所有者先撤销或收窄 GW-02，不能由实施方自行选择。

---

## 2. 当前代码的真实行为（为什么不能只删 `sameOrigin` 判断）

若只把 `gateway.go:740` 的跨 Origin 拒绝删掉，实际发生的不是 R-03 的 A 类，而是“带旧策略的跨 Origin 请求”：

| 环节 | 当前代码事实 | 跨 Origin 放开的后果 |
|---|---|---|
| 目标解析 | `recheckRedirectPolicy` 调用 `ResolveTarget`，得到 `np` 后只比较 `EndpointID/EndpointGen/CredGen/CredGenKnown/PolicyGen/AllowPlainHTTP/SourceOrigin`，比较成功直接 `return nil`，**没有把 `np` 写回 context**（`gateway.go:778-788`） | 下一跳 `PolicyFromContext` 仍是源 Endpoint 快照；目标 Endpoint 的 Realm、凭据代次、明文授权、SNI 都不生效 |
| 认证策略 | `registryAuthTransport` 的 `policy.Allows(ru)` 用当前 context 策略校验 Token Realm（`registryprivate.go:244-247`） | 目标 Realm 不在源策略白名单时，Token 获取被拒，跨 Origin A 无法“按目标 Realm 认证” |
| 凭据 | `credential()` 仅在 `IdentityOfficial && policy.Official && policy.SourceID==0` 时读取凭据（`registryprivate.go:406-410`） | 候选路径永远 `hasCred=false`；S-17 的“允许按目标 Realm 认证”当前无法实现，放开后目标需要认证时只能匿名 401 |
| 认证头/Cookie | 官方分支显式删除 `Authorization` 与 `Cookie`（`gateway.go:728-733`）；候选分支把 `RedirectPolicy` 的返回值丢弃（`gateway.go:744`），没有应用 `StripAuth`/Cookie 清理 | 若直接放开，候选分支没有显式清理点；是否被 `net/http` 的跨域敏感头策略兜底取决于 Host 关系（子域、端口等），不能作为安全保证 |
| SNI | `sni.go:35-36` 从 `PolicyFromContext` 读取 `TLSServerName`；`ResolveTarget` 返回的 `TLSServerName` 在 `store/policy.go:179` 设置 | 下一跳未写回时，目标 Endpoint 的 `tls_server_name` 不生效；可能沿用源 SNI（错误证书/握手失败）或造成 SNI 信息泄露 |
| Token 缓存 | `tokenKey` 含 `SourceID/EndpointID/EndpointGen/Host/Realm/Service/Scope/CredGen/PolicyGen`（`registryauth.go:29-41`；构造见 `registryprivate.go:181-195`） | 未写回目标快照时，目标 Realm 的 Token 会以源 EndpointID/gen 入缓存，造成跨 Endpoint 归属错误；若后续请求写回目标快照，则又形成两套 key，缓存失效语义混乱 |

**结论：** R-03 的 A 类要求“目标 Endpoint 快照成为下一跳授权依据”（任务书 `:1586-1589`）。当前代码的 `recheckRedirectPolicy` 只做“比较后丢弃”，属于 R-03 自身尚未完成的部分（D4），不是 D3 单独可解的开关。任何 D3 方案都必须把 D4 当作前置条件，否则放开跨 Origin 只是扩大了一个未绑定目标的请求面。

---

## 3. 方案比较

### 3.1 方案定义

| 方案 | 定义 | 与 GW-02 的关系 |
|---|---|---|
| **O1 保持拒绝** | 候选源跨 Origin 一律 `ErrPolicyMissing`；同 Origin 继续 `ResolveTarget` 比较 | 完全保持 |
| **O2 同 Node + 显式 allowlist** | 仅当目标 Origin 精确匹配同一 `source_id` 下 `enabled=1`、非 tombstone Endpoint，**且**存在显式的候选 Endpoint allowlist 条目（按不可变 Registry 身份 + 目标 Endpoint 身份）时放行；空表/缺条目 fail closed | 收窄式改写：只放开被显式登记的跨 Origin Endpoint |
| **O3 同 Node 生命周期即授权（其他）** | 目标 Origin 精确匹配同一 Node 的 `enabled=1`、非 tombstone Endpoint 即放行，不要求独立 allowlist；disabled/retired 拒绝 | 直接改写：把 R-03 的 A 类按字面实现，覆盖 GW-02 的“一律拒绝” |
| **O4 保持拒绝 + 证据采集（其他）** | 行为保持 O1，只增加候选跨 Origin 目标的观测/审计（目标 Origin、Node、Endpoint ID、次数），不改变放行结果 | 完全保持；为后续裁决积累真实链路证据 |

### 3.2 逐维度比较

| 维度 | O1 保持拒绝 | O2 同 Node + 显式 allowlist | O3 同 Node 生命周期即授权 | O4 拒绝 + 取证 |
|---|---|---|---|---|
| **身份绑定** | 不涉及跨 Origin；同 Origin 只比较 `SourceID/EndpointID/EndpointGen/...`，不依赖新身份类型 | 最强：allowlist 键应使用不可变 `RegistryRequestIdentity`（`scope/source_id/logical_host`）+ 目标 `EndpointID/Gen`；但当前无该类型（R-07），需先实现 D4 | 依赖 `source_id` + `Endpoint` 生命周期查询；不需要 allowlist 身份，但审计与授权边界较弱；仍建议绑定目标快照 | 不改变授权；只记录观测字段，不引入身份依赖 |
| **SSRF/越权** | 最小；跨 Origin 不出站，候选流量限定在源 Origin | 较低：目标必须是同 Node 已登记 Endpoint 且 allowlist 命中；`CheckEndpointAdmission` 只拒绝 FakeIP（`endpoints.go:168-182`），私网/域名仍由 Guard 与 `probe.allow_private` 控制 | 中：同 Node 任一 enabled Endpoint 均可成为目标；Node 分组是管理配置，不是安全边界；若 `probe.allow_private=true`，已登记私网 Endpoint 可被重定向到达 | 与 O1 相同；仅日志 |
| **凭据/Cookie** | 不跨 Origin，无新增泄露面 | 目标 Realm 认证需 A2 的 `CredentialTargetHost`；否则只能匿名。应在目标认证前显式清 `Authorization`/`Cookie`；allowlist 不能复用 official 条目 | 同 O2，但没有 allowlist 作为第二道门；目标 Realm 认证同样依赖 A2；HTTP 目标可能明文 | 不改变凭据流 |
| **SNI** | 同 Origin，源 Endpoint 的 SNI 继续有效 | 必须把目标 `PolicySnapshot.TLSServerName` 写回，否则 `sni.go:35-36` 仍用源 SNI；这是 D4 的硬要求 | 同 O2；且没有 allowlist 证据可帮助识别目标 Endpoint 的 TLS 配置 | 不改变 |
| **规范一致性** | 与 GW-02 一致；与 R-03/S-17/S-20 不一致 | 与 R-03 的“同 Node 有效 Endpoint”一致，但“显式 allowlist”超出当前 A 类定义；需要新 DEC 扩展 allowlist 键/`kind` | 与 R-03 A 类字面一致；与 GW-02 直接冲突 | 与 GW-02 一致；不关闭 R-03，但为裁决提供证据 |
| **实施前置** | 无 | D4（逐跳 snapshot/身份写回）+ A2（候选凭据 Host）+ allowlist 契约扩展 + 真实条目证据 | D4 + A2；若要防明文，还需额外 HTTPS-only 规则 | 仅观测代码；需定义日志脱敏与指标 |
| **测试影响** | 不改测试；`TestGW02_CandidateCrossOriginRedirectRejected` 保持 | 必须改写该测试或拆分“未登记拒绝/已登记放行”；新增 allowlist、生命周期、凭据、SNI、Token 缓存测试 | 必须改写该测试；新增生命周期、disabled/retired、SNI、明文、跨 Node 拒绝测试 | 新增观测测试；不改既有语义 |
| **回滚** | 无 | allowlist 是代码数据（S-44 要求单一权威代码数据源），回滚=代码/数据一起回退；删除单条只让该键 fail closed，较安全；无运行时 kill switch | 代码回退即可，但放行集合随 DB 的 `enabled` 状态动态变化，无法按版本冻结“当时允许的目标集合”；运营变更会立即改变行为 | 删除观测代码即可；风险最低 |

### 3.3 O1：保持拒绝

**行为**：候选源 `to` 与 `from` 非完整同 Origin 时，`applyRedirectPolicy` 在 `gateway.go:740-742` 直接失败；不调用 `ResolveTarget`，不读目标 Endpoint 策略。

**优点**
- 与当前 GW-02 冻结规则、现有 `TestGW02_CandidateCrossOriginRedirectRejected` 完全一致；本批零代码风险。
- 候选源凭据、Cookie、SNI、Token 都留在源 Origin，不存在跨 Origin 泄露/串用面。
- 回滚成本为零。

**缺点**
- R-03/S-17/S-20 继续 `OPEN_G2`；`REDIRECT-RULING` 的 D3 阻塞继续存在。
- 对“同一 Node 多个镜像 Endpoint、上游 302 到另一个 Endpoint”的真实镜像链路会返回 503/失败；R-03 的存在说明这不是纯理论场景。
- 不提供任何证据来判断该场景的真实频次，所有者只能凭推断裁决。

**适用条件**：所有者优先保持冻结规则、或认为“Node 下多个 Endpoint 不保证可互跳”的保守安全假设成立。

### 3.4 O2：同 Node + 显式 allowlist（分阶段，推荐作为 R-03 关闭路径）

**行为**：在 O1 基础上增加两个同时成立的条件：

1. `ResolveTarget(ctx, sourceID, logicalHost, to)` 成功，返回的 Endpoint 属于同一 `node_id`、`enabled=1`、非 tombstone（`store/policy.go:137-142` 已按此过滤）；目标 `EndpointID/Gen/PolicyGen/AllowPlainHTTP/SourceOrigin/TLSServerName` 必须写回下一跳。
2. 显式候选 allowlist 命中：键至少包含 `scope=candidate`、`source_id=<node>`、`logical_host=<不可变 Registry 逻辑 Host>`、`kind=<跨 Origin Endpoint 的新类别>`，并绑定目标 Endpoint 身份（`endpoint_id`/规范化 Origin）与证据来源；空表、缺条目、加载失败一律 fail closed。

**身份绑定**
- 不能用 `from.Host`/`to.Host`/`r.URL.Host` 选 allowlist；任务书 `:1478` 明确禁止。必须用不可变 `RegistryRequestIdentity.LogicalHost()`/`SourceID()`。
- 但当前 `Identity` 只有 `kind/host/sourceID`（`v2auth/identity.go:39-65`），没有 `RegistryRequestIdentity`/`OfficialOrigin`；`withRegistryPolicy` 每次从当前 host 构造身份（`gateway.go:894-906`）。因此 O2 必须先实现 R-07 的不可变身份，否则 allowlist 选择仍可能随 hop 漂移。
- 目标 Endpoint 身份必须进入 key 或作为二级校验，否则同一 Node 下新增/替换 Endpoint 可能继承旧条目的授权。仅用 `(scope, source_id, logical_host, kind)` 不足以表达“哪个 Endpoint”。

**规范/契约影响（关键）**
- 当前冻结 allowlist 的 `kind` 只有 `cdn|external`（任务书 `:1540`），`scope` 只有 `official|candidate`（`:1506`）；A 类的 B/C allowlist 语义与 A 完全不同：B/C 是 `Policy=nil, NoReauth=true`（`:1594-1604`），A 必须 `Policy=targetSnapshot` 且可认证（`:1586-1588`）。因此**不能把跨 Origin A 直接塞进现有 `kind=cdn`/`external` 条目**，否则会把“可认证的 A”错误地按“无认证 B/C”处理。
- 需要新增 `kind=endpoint`（或独立 candidate-endpoint allowlist 表/字段），这属于 D3 之外的契约变更，必须由所有者另立 DEC；若改为在 `source_endpoints` 增加布尔列，则属于 Schema 变更，当前 G2 明确禁止。
- 若 allowlist 为空（D1 当前默认就是空表 fail-closed），O2 的行为等价于 O1；这使它成为“可先实现、默认不放开”的安全路径，但实现本身仍需代码与测试变更。

**SSRF/越权**
- 目标被限制在“同 Node 已登记 enabled Endpoint + 显式 allowlist”两个集合的交集，比 O3 窄；攻击者即使控制上游 302，也只能跳到管理员预先登记且显式批准的 Origin。
- 但 Endpoint 是管理员通过已认证 API 添加的（`internal/api/api.go:234-235` 的 guard+csrf），不是攻击者可直接创建的；`CheckEndpointAdmission` 只拒绝 FakeIP 字面量（`endpoints.go:168-182`），私网/域名是否可达由 `safehttp` 的 `AllowPrivate` 控制（`safehttp.go:59-88`；默认 `false`，见 `internal/config/config.go:466`）。因此 O2 的主要风险不是任意 SSRF，而是“跳到另一个已登记但信任级别不同的 Endpoint”的越权/混淆代理。
- allowlist 条目必须与 `scope=official` 隔离，候选不得继承官方条目（任务书 `:1508`）；否则官方 CDN 条目会被候选跨 Origin 利用。

**凭据/Cookie**
- 目标 Realm 认证依赖 A2：当前 `credential()` 只对 official 生效（`registryprivate.go:406-410`），且没有 `CredentialTargetHost`（全仓 0 命中）。O2 若不先做 A2，则只能匿名访问目标 Endpoint；S-17 的“允许按目标 Realm 认证”无法满足。
- 放开跨 Origin 前必须显式删除 `Authorization`/`Cookie`，再按目标 Realm 重建认证；当前候选分支丢弃 `RedirectPolicy` 决策（`gateway.go:744`），没有这个清理点。
- Token 缓存必须使用写回后的目标 `EndpointID/Gen` 与目标 Realm（`registryauth.go:29-41`），否则会出现源 Endpoint 身份下的目标 Realm Token。

**SNI**
- 目标 `tls_server_name`（`store/policy.go:179`）必须在下一跳 `PolicySnapshot` 中生效；`sni.go:35-36` 只读 context。若 O2 不做 D4 写回，目标 SNI 不生效，可能出现证书错误或向错误 Host 发送 SNI。

**测试**
- 必须保留/改写 `TestGW02_CandidateCrossOriginRedirectRejected`：建议拆成“同 Node 但未登记 → 拒绝”和“同 Node 且 allowlist 命中 → 放行”两条，不能简单删除旧断言。
- 新增：目标 Endpoint 生命周期（enabled/disabled/retired）、跨 Node 拒绝、allowlist 键隔离（official/candidate/source_id/logical_host/kind）、空表 fail-closed、目标 Realm 认证、`Authorization`/`Cookie` 清理、目标 SNI、Token 缓存按目标 Endpoint 隔离。
- 对应 S-17/S-20/S-21/S-22/S-23（任务书 `:2319-2325`）。

**回滚**
- allowlist 是版本化代码数据（任务书 `:1510`、`:1542-1543`），没有运行时重配入口；回滚需要代码+数据一起回退并重新部署。
- 单条删除只使该 `(scope, source_id, logical_host, kind)` 键 fail closed（任务书 `:1513`、`:1541`），这是较安全的局部回滚。
- 若需要“紧急一键回到 GW-02”，当前架构没有运行时开关；只能回滚二进制。可在 DEC 中考虑编译期默认关闭的 feature gate，但这会与“唯一权威代码数据源”的 S-44 约束产生新的设计问题，需所有者决定。

### 3.5 O3：同 Node 生命周期即授权（其他）

**行为**：按 R-03/S-17 的字面 A 类：`to` 的完整 Origin 精确匹配同一 `source_id` 下 `enabled=1`、非 tombstone Endpoint 即放行；`ResolveTarget` 绑定目标快照；disabled/retired 拒绝。不要求独立 allowlist。

**优点**
- 与 R-03 的 A 类定义最直接一致，不需要新增 allowlist `kind` 或 Schema，规范改动面小于 O2。
- 目标集合由现有 `source_endpoints` 唯一维护，不会出现“Endpoint 已启用但 allowlist 未登记”的双重状态漂移。
- 对“Node 下多个等价镜像 Endpoint”的真实场景最友好。

**缺点/风险**
- 与 GW-02 的“跨 Origin 一律拒绝”直接冲突，必须由所有者明确撤销/收窄 GW-02；不能作为实现细节处理。
- “同 Node”是管理分组，不是密码学或网络信任边界；Node 下可能同时存在公网镜像、内网镜像、HTTP 明文 Endpoint、不同 SNI 的 Endpoint。把 Node 成员资格当成授权，等于假设所有 Endpoint 信任等价，这个假设未被文档证明。
- 没有独立 allowlist 证据，审计上无法回答“为什么这个 Origin 被允许”；一旦管理员误加/误启用 Endpoint，重定向可达面立即扩大。
- R-03 的 A 类文字没有要求跨 Origin 必须 HTTPS-only；而 `RedirectPolicy` 的 Registry 默认分支允许 HTTP→HTTP（`identity.go:282-285`）。若目标 Endpoint 配置了 `allow_plain_http`，跨 Origin 认证可能走明文。O3 必须额外增加 HTTPS-only 或显式 `allow_plain_http` 约束，否则是新的凭据泄露面。
- 回滚只能回代码；放行集合随 DB 的 `enabled` 动态变化，无法按发布版本冻结“当时允许的目标集合”。运营上禁用 Endpoint 可立即收窄，但这不是版本化回滚。

**适用条件**：所有者明确接受“Node 内 Endpoint 信任等价”，并愿意同时补充 HTTPS-only/明文限制和审计。

### 3.6 O4：保持拒绝 + 证据采集（其他）

**行为**：不改变 O1 的放行结果；在候选跨 Origin 被拒时记录目标 Origin、`source_id`、目标 Endpoint 候选、请求路径类别（Blob/Manifest）和次数；也可在探测/测试环境构造真实 302 样本。

**优点**
- 不触碰 GW-02 冻结规则，不需要 D4/A2 就能先回答“真实链路是否真的需要跨 Origin A”。
- 为所有者裁决 D3/D1 提供证据，避免仅凭规范推断。
- 回滚成本极低；不改变安全边界。

**缺点**
- 不关闭 R-03；S-17/S-20 仍 `NOT_RUN`。
- 需要定义日志脱敏（目标 Origin 可能含内部 Host/端口）与指标基数；仍是一笔代码变更，需在获批的观测范围内做。
- 若真实场景频次很低，可能证明 O1 可接受；若很高，则仍需回到 O2/O3 的规则变更。

---

## 4. 身份绑定专题

### 4.1 当前身份模型不足以支撑 D3

- `v2auth.Identity` 只有 `kind/host/sourceID`（`internal/v2auth/identity.go:39-65`），没有 `OfficialOrigin`，也没有 `RegistryRequestIdentity`；`withRegistryPolicy` 在每次请求入口用当前 host 构造 identity（`gateway.go:894-906`），不是不可变入口身份。
- 全仓检索 `RegistryRequestIdentity|InitialOfficialSnapshot|OfficialOrigin|WithHopState|RedirectHopState|CredentialTargetHost` 均为 0 命中（生产代码）。
- 任务书要求分类器显式接收不可变 `RegistryRequestIdentity`（`:1572`），allowlist 只能用 `identity.LogicalHost()`/`SourceID()` 选择（`:1478`），逐跳策略/Endpoint ID 是逐跳状态（`:1477`）。当前代码把身份和逐跳策略混在同一个 `PolicySnapshot`/`Identity` 上，跨 Origin 时无法稳定区分“是谁的请求”和“这一跳用哪个 Endpoint”。

### 4.2 对三个方案的影响

- **O1**：不跨 Origin，身份漂移不产生跨 Origin 授权，风险最低；但 R-07/R-13 仍开放。
- **O2**：allowlist 键必须绑定不可变身份 + 目标 Endpoint 身份；没有 `RegistryRequestIdentity` 就无法安全实现，必须先做 R-07/D4。若只用 `p.SourceID`/`p.LogicalHost` 临时值，跳数增加后 allowlist 选择可能随目标快照写回而变化，产生“同一请求不同跳查不同键”的审计歧义。
- **O3**：可以用 `source_id` + `endpoints` 表完成生命周期判定，但仍应把目标 Endpoint 快照写回并记录 `EndpointID/Gen`；否则身份只绑定到 Node，无法证明“这一跳到底落在哪个 Endpoint”。

### 4.3 “同 Node”能否作为身份边界

`source_endpoints.node_id` 创建后不可变（`internal/store/endpoints.go:14-16` 注释），`ResolveTarget` 的 SQL 同时限制 `node_id`、`origin`、`enabled=1`、非 tombstone（`store/policy.go:137-142`）。因此“同 Node”在数据模型上是可验证的，不是纯字符串比较。但它是**配置分组**，不是信任证明：同一 Node 下的 Endpoint 可能指向不同上游、不同网络区域、不同 TLS 配置。D3 的本质是“是否把 Node 成员资格提升为跨 Origin 授权”，这需要所有者明确，而不是代码可以自行推断。

---

## 5. 安全影响细化

### 5.1 SSRF / 越权

- Endpoint 只能由已认证管理员通过 `/api/sources/{id}/endpoints` 添加，路由有 `guard(csrf(...))`（`internal/api/api.go:234-235`）；重定向方不能动态创建 Endpoint。这显著降低了“任意 SSRF”风险。
- `CheckEndpointAdmission` 只拒绝 FakeIP4/FakeIP6 字面量（`internal/store/endpoints.go:168-182`）；域名和私网地址的最终可达性由 `safehttp.Guard` 控制。默认 `probe.allow_private=false`（`internal/config/config.go:466`），但局域网源场景会显式开启（README `:534`）；开启后 Gateway 与 Probe 共用放宽后的 Guard。若 O2/O3 放开跨 Origin，已登记的私网 Endpoint 可成为重定向目标；这不是任意地址 SSRF，但仍是“管理员登记面 = 可达面”的扩大。
- 越权的核心不是“能连哪里”，而是“以什么身份连”：跨 Origin A 会把一个为源 Endpoint 授权的请求，转到同 Node 的另一个 Endpoint，并按目标 Realm 重新认证。若目标 Endpoint 的 Realm/凭据权限更宽，或目标 Endpoint 是明文 HTTP，则可能造成凭据/权限边界的横向移动。O2 的显式 allowlist 能把“管理员登记”再收窄为“安全评审过的目标”，O3 不能。

### 5.2 凭据与 Cookie

- 当前候选路径没有跨 Origin 放行，所以没有现网泄露；风险只存在于“放开后”。
- 放开后必须做到：先删除源 `Authorization`/`Cookie`，再按目标 `PolicySnapshot` 的 Realm/凭据重新认证；不得把源 Token 直接重放。
- 当前 `credential()` 只对 official 生效（`registryprivate.go:406-410`），候选请求永远匿名；所以 O2/O3 若不做 A2，S-17 的“按目标 Realm 认证”无法实现，只能得到匿名 401/公开访问。A2 的 `CredentialTargetHost` 必须比较目标 Host，不能回退 `LogicalHost`（任务书 `:1467-1469`）。
- `tokenKey` 已含 `EndpointID/EndpointGen/Host/Realm` 等（`registryauth.go:29-41`），设计上支持按目标 Endpoint 隔离；前提是下一跳 `PolicySnapshot` 真正写回。否则会出现“源 Endpoint 身份 + 目标 Realm”的错误缓存键。

### 5.3 SNI

- 目标 Endpoint 的 `tls_server_name` 存在 `source_endpoints`（`canonical.sql:76`），由 `ResolveTarget` 读出并放入 `PolicySnapshot.TLSServerName`（`store/policy.go:179`）。
- `installSNIDialer` 只从 `PolicyFromContext` 读取（`sni.go:35-36`）。跨 Origin A 若不写回目标快照，SNI 仍是源 Endpoint 的配置；轻则握手失败（fail closed），重则把内部 SNI 发给不相关目标（信息泄露）。O2/O3 都必须把“目标 SNI 生效”列为验收项（SN-03/SN-04 相关）。

### 5.4 HTTP/端口与跳数

- `RedirectPolicy` 的 Registry 分支（默认分支）只拒绝 HTTPS→HTTP 降级，允许 HTTP→HTTP 和 HTTP→HTTPS；跨 Origin 时返回 `StripAuth=true`（`identity.go:282-285`）。A 类没有独立的 HTTPS-only 约束。若目标 Endpoint 是 `allow_plain_http=1`，跨 Origin A 可能以明文重建认证；O2/O3 都应额外要求跨 Origin A 仅 HTTPS（或仅显式授权的 `allow_plain_http` + 完整 Origin）。
- `applyRedirectPolicy` 已有 5 跳上限（`gateway.go:698-700`），`RedirectPolicy` 也按 kind 限制 5 跳（`identity.go:229-242`）。跨 Origin A 若允许 Endpoint 间来回跳，仍需保证整条链累计计数，不因类别切换重置（任务书 `:1601`、`:1817`）。

---

## 6. 测试与回滚影响

### 6.1 现有测试的约束

- `TestGW02_CandidateCrossOriginRedirectRejected`（`g2_redirect_test.go:47-59`）不仅断言拒绝，还断言 `r.calls == 0`，即“不得回退 Node/目标解析”。O2/O3 若允许同 Node 跨 Origin，必须明确改写这条测试，而不是让它在新的 allowlist 命中路径上被绕过。
- 现有测试通过只证明当前 GW-02 口径；`TestGW02_CandidateSameOriginBindsTargetSnapshot`（`:61-79`）只覆盖同 Origin + 同 Endpoint 代次，不能证明跨 Origin 的目标快照/SNI/凭据绑定。
- R-03/S-17/S-20/S-21/S-22/S-23 目前均未实现对应测试（任务书 `:2293` 说明 S-17～S-44 为待实施，`NOT_RUN`）。

### 6.2 各方案需要的测试

| 方案 | 必须新增/修改 |
|---|---|
| O1 | 无；保持 `TestGW02_*` 与 `TestR01_*` |
| O2 | 改写/拆分 `TestGW02_CandidateCrossOriginRedirectRejected`；新增 `TestCandidateCrossOriginSameNodeAllowlistedAllowed`、`...NonAllowlistedRejected`、`...OtherNodeRejected`、`...DisabledRetiredRejected`、`...StripsAuthCookieAndReauthTarget`、`...UsesTargetSNI`、`...TokenCacheTargetEndpoint`、`...AllowlistEmptyFailsClosed` |
| O3 | 改写 `TestGW02_CandidateCrossOriginRedirectRejected` 为“同 Node 放行/跨 Node 拒绝”；新增生命周期、HTTPS-only、SNI、明文拒绝、Token 隔离测试 |
| O4 | 新增观测/指标测试；保持 `TestGW02_*` 语义不变 |

### 6.3 回滚

- **O1**：无需回滚。
- **O2**：allowlist 是代码数据，回滚需要代码+数据一起回退并重新部署；单条删除只让该键 fail closed，属于安全的方向。没有运行时 kill switch；若需紧急回到 O1，只能回滚二进制。
- **O3**：代码回退即可，但“允许的目标集合”由 DB 的 `enabled` 状态决定，无法按版本冻结；运营禁用 Endpoint 是即时收窄手段，但不是版本化回滚。
- **O4**：删除观测代码即可；无安全语义变化。

---

## 7. 建议（顾问建议，不构成裁决）

1. **本批维持 O1，不修改生产代码/测试。** D3 是所有者未决事项，且 GW-02 是已冻结规则；在所有者明确撤销/收窄前，实施方不应自行放开候选跨 Origin。
2. **若所有者要关闭 R-03，建议选 O2 的分阶段路径，而不是 O3。** 理由：
   - O2 把“同 Node enabled Endpoint”与“显式 allowlist”叠加，保留了独立的安全评审/证据门；O3 把 Node 配置分组直接当授权边界，缺少第二道门。
   - O2 可以先以空 allowlist 上线（行为等价 O1），再按真实链路证据逐条放行；这与 D1 的 fail-closed 方向一致。
   - O2 需要新增 allowlist `kind=endpoint`（或等价 Endpoint 身份维度），必须另立 DEC；不能复用 `cdn`/`external`，否则会把可认证的 A 类错误地按无认证 B/C 处理。
3. **无论选 O2 还是 O3，都必须先完成以下前置条件：**
   - D4：逐跳目标 `PolicySnapshot` 写回 + `RedirectHopState`；目标 `EndpointID/Gen/PolicyGen/AllowPlainHTTP/SourceOrigin/TLSServerName` 生效。
   - R-07：不可变 `RegistryRequestIdentity`，allowlist 只用身份字段选择，不用 `from/to/r.URL.Host`。
   - A2：候选路径的目标 Realm 凭据绑定 `CredentialTargetHost`，否则 S-17 的“按目标 Realm 认证”无法成立。
   - 显式清理 `Authorization`/`Cookie`，并强制跨 Origin A 仅 HTTPS（或仅显式 `allow_plain_http` 的完整 Origin）。
4. **如果所有者暂时不愿做规则变更，建议先做 O4 的证据采集**：记录候选跨 Origin 被拒的真实目标与频次，用数据决定是否值得进入 O2/O3。这比直接凭规范推断更符合 D1 的“先取证再放行”原则。
5. **不建议**在没有 D4/A2 的情况下直接删除 `gateway.go:740` 的跨 Origin 拒绝；那会把“未绑定目标快照的请求”放到跨 Origin 路径上，既不符合 R-03，也会引入凭据/SNI/缓存归属风险。

---

## 8. 证据限制

- 本报告为静态只读分析；未运行测试、未启动服务、未构造真实 DNS/TLS/CDN 链路。
- 未读取 A/C 线顾问报告；不把任何“已修复/待裁决”文档措辞当作通过依据。
- 代码行号以 HEAD `e2bb9ed` 为准；`f67fbe6..HEAD` 仅文档差异，生产代码行号与代码快照一致。
- 本报告不构成对 D3 的裁决，也不批准任何 allowlist 条目或规则变更；R-03/R-06/R-07/R-13 仍为 `OPEN_G2`，最终由所有者裁决、独立复核关闭。

---

## 9. 关键代码/文档索引

| 证据 | 位置 |
|---|---|
| D3 冲突记录 | `docs/evidence/3.5.28/g2/decisions/REDIRECT-RULING.md:13` |
| GW-02 冻结口径 | `docs/evidence/3.5.28/g2/G2-LEDGER.md:15` |
| R-03 台账状态 | `docs/evidence/3.5.28/g2/G2-FINDINGS-MATRIX.md:62` |
| R-03 A 类定义 | `docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md:1487` |
| A 类跨 Origin 清理/认证 | 同上 `:1588` |
| S-17 / S-20 | 同上 `:2319`、`:2322` |
| 候选跨 Origin 拒绝 | `internal/gateway/gateway.go:740-742` |
| 候选分支丢弃 RedirectDecision | `internal/gateway/gateway.go:744-747` |
| `np` 比较后丢弃 | `internal/gateway/gateway.go:778-788` |
| 官方跨 Origin 清头/Cookie | `internal/gateway/gateway.go:728-733` |
| 官方/候选分类入口 | `internal/gateway/gateway.go:694-747` |
| RedirectPolicy 规则 | `internal/v2auth/identity.go:225-286` |
| 候选身份构造 | `internal/v2auth/identity.go:39-65` |
| `withRegistryPolicy` 身份写入 | `internal/gateway/gateway.go:894-906` |
| 目标解析/生命周期过滤 | `internal/store/policy.go:119-180` |
| 目标快照字段（含 SNI） | `internal/store/policy.go:166-180` |
| Token 缓存键 | `internal/gateway/registryauth.go:29-41`、`internal/gateway/registryprivate.go:181-195` |
| 候选凭据始终匿名 | `internal/gateway/registryprivate.go:406-410` |
| Token Realm 校验 | `internal/gateway/registryprivate.go:244-247` |
| SNI 读取 context | `internal/gateway/sni.go:35-36` |
| Endpoint 准入仅 FakeIP | `internal/store/endpoints.go:168-182` |
| 管理员添加 Endpoint | `internal/api/api.go:234-235`、`internal/store/endpoints.go:193-260` |
| 现有 GW-02 测试 | `internal/gateway/g2_redirect_test.go:47-79` |
