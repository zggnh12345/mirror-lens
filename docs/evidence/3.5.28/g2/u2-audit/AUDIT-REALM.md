# G2-U2 Realm P1 逐项审计（只读）

- 仓库：`/opt/data/cache/scratch/3.5.27-impl`
- 分支：`feat/3.5.28-g2`；审计 HEAD：`dc42e63`（`dc42e6376211dcbf17c5ebd72f40e48dfaba86dc`）
- 生产代码基线：`ca97e60`（C3 allowlist 关闭 R-06 后的基线；AUDIT 的“现状”以 HEAD 为准）
- 方式：只读静态审计 + 两个包内定向测试；未修改仓库；未跑全量测试
- 范围：`G0-REALM-P1-05/06/10/11`；P2 只列可并入项，不展开

## 0. 总结论

| ID | 原始缺陷摘要 | 判定 | 主要残留 | 优先级（频率×后果÷成本） |
|---|---|---|---|---|
| G0-REALM-P1-05 | `AddEndpoint()` 继承来源任意；零 Endpoint 首建无 Realm 仍成功；配额含 tombstone | **部分修** | 仍回退到非 preferred；不从 `source_host_caps` 全量枚举并补默认种子；0 行仍提交成功 | 1（F2×I3÷C2=3.0） |
| G0-REALM-P1-06 | `AddSource()` 普通事务；Realm 先于 caps；Host 集合硬编码 | **部分修** | 三条原始事实已修；仍用独立 `policySeedForSource`（与 `defaultRealmSeed` 语义分叉），无 `skipped_no_endpoint` 派生状态 | 2（F3×I2÷C3=2.0） |
| G0-REALM-P1-10 | Gateway/Probe 使用 Node 摘要 `Resolve()`；Redirect 复核不绑定实际 Endpoint | **部分修** | Gateway 候选路径与 Redirect 复核已 target-exact；Probe 仍走 `Authenticator.Do → Resolve()` | 3（F3×I2÷C3=2.0） |
| G0-REALM-P1-11 | 多个 preferred 被静默 `LIMIT 1` | **仍存在** | 无冲突检测；`ErrRealmPreferredConflict` 仅定义和 HTTP 映射，0 个返回点 | 4（F1×I3÷C2=1.5） |

矩阵口径已与审计一致：`G2-FINDINGS-MATRIX.md:39,40,44,45` 四项均为 `OPEN_G2`；`G2-CURRENT-STATE.md:72-75` 同；`G2-ACCEPTANCE.md:97` 明确四项阻断 G2 PASS。`REVIEW-G3-C.md:42-45` 已指出旧矩阵把未实施项写成 `FIXED_PENDING_REVIEW`，并给出代码侧“只部分成立”的判断，本审计复核后结论相同。

---

## 1. G0-REALM-P1-05

### 1.1 原始缺陷原文与代码现状

原始描述（两处，互相补充）：

- `docs/evidence/3.5.28/realm-policy-audit.md:360-366`：
  > `AddEndpoint()` 继承来源任意，且零 Endpoint 首建无 Realm 仍成功
  > 事实：policy-first 子查询（`internal/store/endpoints.go:211-217`）不过滤 enabled/preferred/退役；无默认策略；首建 0 行仍提交（`:220-224`）；配额含 tombstone（`:183-188`）。
- `docs/evidence/3.5.28/realm-transaction-audit.md:381-386`：
  > `AddEndpoint()` 普通事务、继承来源任意、零 Endpoint 首建无策略仍成功、配额含 tombstone
  > 证据：`internal/store/endpoints.go:169`、`:183-188`、`:211-224`。

当前代码（HEAD `dc42e63`）：

- 事务已改用 `BEGIN IMMEDIATE`：`internal/store/endpoints.go:206`（入口 `:193`）。
- 配额已排除 tombstone：`internal/store/endpoints.go:184-190`（`instr(origin,'#retired-')=0`），调用点 `:221`。
- 继承查询已过滤 `enabled=1` 与 tombstone：`internal/store/endpoints.go:248-255`。
- **但仍未限定 `preferred=1`**：`:253-254` 只有 `enabled=1 ... ORDER BY preferred DESC,id LIMIT 1`。没有 preferred 时会回退到任意 enabled 非 preferred Endpoint，违反 §3.1“Realm 快照来源只允许是当前 `preferred=1 AND enabled=1` 的 Endpoint；不允许从另一个非首选 Endpoint 猜测策略来源”。
- **仍不从 `source_host_caps` 枚举 Host、不补默认种子**：`AddEndpoint()` 函数体（`:193-266`）没有任何 `source_host_caps` 查询，也没有调用 `defaultRealmSeed()`（唯一 provider 在 `internal/store/endpoint_batch.go:462-492`）。
- **0 行仍成功**：`:248-260` 的 `INSERT INTO source_realm_policy ... SELECT ...` 在无来源行时 `RowsAffected=0` 不报错，`:261` 直接 COMMIT；未检查策略初始化结果。
- 生产入口仍存在：`POST /api/sources/{id}/endpoints` → `s.st.AddEndpoint(...)`（`internal/api/endpoints.go:133`）；UI 仍在调用该 POST（`internal/api/web/index.html:1324`）。

结论性现状：原缺陷的四点中，“普通事务”“配额含 tombstone”已修；“继承来源任意”只收敛到 enabled/未退役，仍可回退非 preferred；“零 Endpoint 首建无策略仍成功”**未修**；同时缺少 §3.1 要求的 caps 全量枚举与默认种子。

### 1.2 判定

**部分修。**

理由：事务与配额两项有直接代码证据；继承过滤明显前进，但缺少 `preferred=1` 硬条件；默认种子和 caps 枚举完全缺失，且 0 行仍提交，原 finding 的核心“首建无 Realm 仍成功”仍可复现（静态路径确定）。不是“已修”，也不是“仍存在”（一半事实已关闭）。

### 1.3 与 R0.26 §3.1/§3.3/§3.8 的差距

- §3.1（`docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md:399-480`）：
  - 继承来源必须 `preferred=1 AND enabled=1` 且未退役；当前缺 `preferred=1`。
  - Host 集合唯一来源 `SELECT host FROM source_host_caps WHERE source_id=? ORDER BY host`；当前未查。
  - 无继承时必须调用唯一默认 provider；无默认则整笔 `realm_policy_missing`；当前既不补种子也不报错。
  - `AddEndpoint()` 与 `BatchUpdateEndpoints()`/`AddSource()` 必须共用同一初始化 helper；当前 `AddEndpoint` 是独立 SQL，batch 用 `initializeEndpointRealms()`（`endpoint_batch.go:369-457`）。
- §3.3（`:540-654`）：`BEGIN IMMEDIATE` 已满足；但 §3.3 还要求 Realm 初始化结果不得伪造成功；当前 `AddEndpoint` 无 `PolicyInitialization` 派生结果，0 行仍 COMMIT。
- §3.8：本项不直接涉及 Endpoint 级 Realm CRUD；但 §3.8.9 的“preferred 唯一/不静默选择”与 P1-11 共同影响本项。
- Schema/依赖/身份或凭据语义：**无**。EP-002 已在 `docs/evidence/3.5.28/g1/DECISION-REGISTER.md:24` 标 `APPROVED`，默认种子/仅 preferred 继承属于批准范围内收敛，不是新语义。**不标 BLOCKED**。

### 1.4 最小 diff 修复方案与具名测试

推荐最小实现（复用已有 helper，避免第三套语义）：

1. `internal/store/endpoints.go:248-260`：删除独立 `INSERT ... SELECT`，改为在插入 Endpoint 后调用同包 `initializeEndpointRealms(ctx, conn, nodeID, []int64{id}, []string{origin}, 0)`（`internal/store/endpoint_batch.go:369`）。
   - 该 helper 已实现：caps 全量枚举（含 disabled，`:375-390`）、preferred 继承（`:400-427`）、默认种子（`:429-443`）、缺策略 `ErrRealmPolicyMissing`（`:431`）、`policy_gen` 复制/默认 1（`:418-422`、`:442`）。
   - 预期 diff：`endpoints.go` 约 `+8/-14` 行。
2. `internal/store/endpoint_batch.go:392-394`：当前 helper 在 `len(hosts)==0` 时返回 `ErrRealmPolicyMissing`；§3.1 规定“Node 没有任何 caps 行则新 Endpoint 不创建 Realm 策略行”。若直接复用会让“零 caps”节点加 Endpoint 失败。最小调整：给 helper 增加 `requireHosts bool`（或调用前查 caps 数），AddEndpoint 传 false，Batch 保持 true；约 `+6` 行。
3. `internal/api/endpoints.go:133-140`：`ErrRealmPolicyMissing` 已由 `endpointErrStatus()` 映射 400（`:374`），无需新错误码；建议响应带 `policy_initialization`（可选，非最小必需）。
4. 合计预计：`+14/-14`（endpoints.go）＋`+6`（endpoint_batch.go），约 30 行。

具名测试（`internal/store`、`internal/api`）：

- 正向 `TestREALM_P1_05_AddEndpointSeedsDefaultsForAllCaps`：Node caps = docker.io/ghcr.io/quay.io；preferred 仅有 docker.io 策略；新增 Endpoint 后断言三个 host 都有行，quay.io/ghcr.io `policy_gen=1` 且来自 `defaultRealmSeed`，docker.io 复制 preferred 的 `policy_gen`。
- 负向 `TestREALM_P1_05_AddEndpointMissingDefaultRollsBack`：caps 含未知自定义 Host 且无默认；`AddEndpoint` 返回 `ErrRealmPolicyMissing`，`source_endpoints`/`source_realm_policy` 行数不变。
- 负向 `TestREALM_P1_05_AddEndpointInheritsOnlyPreferred`：构造 preferred=0 的 enabled Endpoint 持有策略、当前无 preferred；新增 Endpoint 必须走默认种子而不是复制非 preferred 行。
- 边界 `TestREALM_P1_05_FirstEndpointZeroPolicy`：零 Endpoint Node（`AddSource` 兼容路径）首个 `AddEndpoint` 必须写入全部 caps 默认策略；若任一无默认则整笔失败。
- 需改旧测试：现有 `endpoints_test.go` 系列 `AddEndpoint` fixture 的 Node caps 只有 docker.io/ghcr.io（`internal/store/sources_family_test.go:16-22`，`RepoHost` 空），两者都有默认，不需要改断言；`TestEndpointCRUD` 等应继续通过。若新增未知 caps fixture，必须显式补默认或期望失败。

### 1.5 优先级与实施理由

**第 1 位。** 频率中（每次 Endpoint POST；UI `index.html:1324` 仍用），后果高（新 Endpoint 对 caps Host 无策略会 503；零 Endpoint 首建“成功”但不可认证；错误继承会跨 Endpoint 扩大 Realm 白名单），成本中（约 30 行，主要是复用 helper）。它是四项中唯一同时包含“静默成功”和“跨 Endpoint 策略来源”的项，风险/成本比最高。

### 1.6 白名单

**可立即实施。** EP-002 `APPROVED`；无 Schema/依赖/身份或凭据语义新增；仅 Store 内部初始化路径。可选“废弃 POST、首个 Endpoint 统一走 batch（EP-009 方案 A）”属于 API 面决策，不是本最小修复的前置条件。

---

## 2. G0-REALM-P1-06

### 2.1 原始缺陷原文与代码现状

- `docs/evidence/3.5.28/realm-policy-audit.md:367-374`：
  > `AddSource()` 使用普通事务、Realm 先于 caps、Host 集合硬编码
  > 事实：`s.db.Begin()`（`internal/store/store.go:539`）；Realm 循环 `:649-655`；caps `:661-688`；Host 集合 `:645-648`；零 Endpoint 仍写事件 `:656-658`。
- `docs/evidence/3.5.28/realm-transaction-audit.md:387-393`：
  > `AddSource()` 普通事务、Realm 先于 caps、Host 集合硬编码
  > 证据：`internal/store/store.go:539`、`:565-575`、`:645-688`、`:690`。

当前代码（HEAD）：

- 普通事务已修：`internal/store/store.go:540` 使用 `beginImmediate(ctx, s.db)`。
- 固定顺序已修：caps 写入 `:645-672`（`upsertHostCapsConn`）→ 读取 `SELECT host FROM source_host_caps WHERE source_id=? ORDER BY host` `:675` → 逐 Host 初始化 Realm `:696-706`。
- Host 集合硬编码已修：Realm Host 来自 caps 查询结果 `:675-691`，不再用固定三项。
- 零 Endpoint 成功事件已修：`endpointCount` 查询 `:693-695`；`endpointCount == 0` 时 `break` `:697-699`；仅 `endpointCount > 0` 写 `policy_change` `:708-711`。
- **残留 1（默认策略 provider 分叉）**：`:701` 仍调用 `policySeedForSource(x.BaseURL, ph, true)`。该函数（`internal/store/policy.go:512-545`）没有 `mcr.microsoft.com` 特例，`knownPolicySeed()`（`:571-585`）对 mcr 返回 false；`allowUnknown=true` 时用 BaseURL Host 或 repoHost 伪造一个策略，而不是在无默认时返回 `realm_policy_missing`。唯一 provider `defaultRealmSeed()` 在 `internal/store/endpoint_batch.go:462-492`，已包含 mcr 特例（`:463-465`）和 BaseURL≠repoHost 的官方 extra 规则。
- **残留 2（0 行静默成功仍在 helper）**：`setRealmPolicyOn()` 在 `len(ids)==0` 时 `return nil`（`internal/store/policy.go:455-457`）；`AddSource` 目前用 `endpointCount>0` 规避，但 helper 契约仍可被未来调用方误用（`REVIEW-G3-C.md:45` 已点名）。
- **残留 3（EP-009 派生状态缺失）**：零 Endpoint 路径 `AddSource` 返回成功但 API 无 `skipped_no_endpoint` 结果；batch 有该状态（`internal/store/endpoint_batch.go:370-373`），AddSource 没有。

### 2.2 判定

**部分修。**

理由：原 finding 的三条事实（普通事务、Realm 先于 caps、Host 集合硬编码）均有明确修复证据，且零 Endpoint 成功事件已消除；但 EP-006 直接映射的“唯一默认 provider/缺策略整笔拒绝”仍分叉，EP-009 的 `skipped_no_endpoint` 派生状态未落地。不能判“已修”。

### 2.3 与 R0.26 §3.1/§3.3/§3.8 的差距

- §3.1（`:399-480`）：要求 AddSource 调用同一 Realm 初始化 helper，`policySeedForSource()` 不得作为新路径独立语义分支保留；当前仍是独立分支，且 mcr/未知 Host 语义与 `defaultRealmSeed` 不一致。
- §3.3（`:540-654`）：固定顺序已满足；六表同事务回滚要求中的“六张表”验证不足（现有 `TestAddSourceAdditionalEndpointRollback` 只比较 `sources` 数量，`internal/store/add_source_endpoints_test.go:11-32`）。
- §3.3 EP-009（`:596-620`）：零 Endpoint 必须记 `skipped_no_endpoint`，不得标记“策略初始化成功”；当前 AddSource 既不写事件也不返回派生状态。
- §3.8：不直接涉及。
- Schema/依赖/身份或凭据语义：**无**。EP-006/EP-009 均 `APPROVED`（`DECISION-REGISTER.md:26,29`）。**不标 BLOCKED**。

### 2.4 最小 diff 修复方案与具名测试

最小（先关闭语义分叉）：

1. `internal/store/store.go:701`：改为 `if primary, extra, ok := defaultRealmSeed(ph, x.BaseURL); ok { ... } else { return 0, fmt.Errorf("%w: host=%s", ErrRealmPolicyMissing, ph) }`。约 `+3/-1` 行。
2. `internal/store/policy.go:455-457`：把 `len(ids)==0` 的静默 `return nil` 改为返回明确 sentinel（如 `ErrNoEndpointForRealmInit`），或保留但仅在 AddSource 已判 `endpointCount>0` 时调用；建议改 sentinel + 调用方处理，约 `+6/-2` 行。
3. 零 Endpoint：`AddSource` 返回结构增加 `PolicyInitialization`（或 API 在 `source == 0 endpoint` 时返回 `skipped_no_endpoint`），需要改 `AddSource` 签名，影响面大于前两项；可作为第二阶段。最小替代：在 `source_events` 写一条 `policy_init_skipped_no_endpoint` 事件（不改签名），约 `+8` 行；但 §3.3 要的是派生结果，建议按 EP-009 做完整 DTO。
4. 彻底统一（推荐但非最小）：`AddSource` 收集新建 Endpoint ids，caps 写入后调用 `initializeEndpointRealms(ctx, conn, id, ids, origins, 0)`，删除 `policySeedForSource` 调用；约 `+20/-15` 行，另需保留 `policySeedForSource` 供 `internal/store/host.go:153` 的 legacy `ReplaceEndpoint` 使用（该路径不属于 §3.3 正式入口）。

具名测试：

- 正向 `TestREALM_P1_06_MCRMirrorBaseURLSeed`：`RepoHost=mcr.microsoft.com`、BaseURL 为镜像 Host；断言 `primary_realm`=镜像 Origin、`extra_realms` 含 `https://mcr.microsoft.com`（按 EP-006；若裁定“mcr 固定 primary”则按裁定）。
- 负向 `TestREALM_P1_06_UnknownHostFailsClosed`：`RepoHost` 为无默认、无配置的自定义 Host；`AddSource` 返回 `ErrRealmPolicyMissing`，并断言 `sources`、`source_endpoints`、`source_host_caps`、`source_realm_policy`、`registry_host_recovery`、`source_events` 六表均无残留（补足 §3.3 回滚证据）。
- 正向 `TestREALM_P1_06_ZeroEndpointNoPolicyNoSuccessEvent`：非法 BaseURL + `CreateInitialEndpoint=false`；Node 创建成功、无 Realm 行、无 `policy_change` 事件；若实现 EP-009 则断言 `skipped_no_endpoint`。
- 需改旧测试：`TestAddSourceRealmHostsFromCaps`（`internal/store/add_source_endpoints_test.go:96-129`）继续通过；`TestAddSourceAdditionalEndpointRollback` 建议扩展为六表断言（原测试只查 `sources`）。

### 2.5 优先级与实施理由

**第 2 位。** 频率高（每次建源），后果中（mcr 镜像/未知 Host 的默认 Realm 错误，表现为认证失败或错误白名单；非凭据泄露），成本低（最小 4 行；完整统一约 35 行）。它是“每次建源都走”的路径，修复收益稳定，且不涉及 API/Schema。

### 2.6 白名单

**可立即实施。** EP-006/EP-009 已批准；无 Schema/依赖/身份或凭据语义新增；Store 内部改动。`skipped_no_endpoint` 若改 API DTO 属于 EP-009 已批准范围，仍可实施。

---

## 3. G0-REALM-P1-10

### 3.1 原始缺陷原文与代码现状

- `docs/evidence/3.5.28/realm-summary-audit.md:269-274`：
  > `Gateway/Probe 仍使用 Node 摘要 Resolve()，Redirect 复核不绑定实际 Endpoint`
  > 事实：`withRegistryPolicy()` 先 `Resolve()`（`gateway.go:771`），最终 target 快照由 `ResolveTarget()` 覆盖（`:779-787`）；`recheckRedirectPolicy()` 用 `Resolve(ctx,p.SourceID,toEP.Host())`（`:736`）且不比较 Realm/EndpointID；`Authenticator.Do()` 用 `Resolve()`（`v2auth/auth.go:194`），Probe 调用点 `probe/registryhost.go:277`、`:308`。
- `docs/evidence/3.5.28/realm-policy-audit.md:395-403`：
  > 探测路径用 Node 摘要 `Resolve()`，跨 Endpoint 选择 Realm
  > `Authenticator.Do()` 调 `resolver.Resolve(ctx, sourceID, host)`（`auth.go:194`）；Probe 调用点 `registryhost.go:277`、`:308`；`Resolve()` policy-first（`policy.go:63-69`）。

当前代码（HEAD）：

- Gateway 候选源前置解析已 target-first：`internal/gateway/gateway.go:956-979`；`sourceID==0` 才走 `Resolve`（`:932`）。
- Redirect 复核已 target-exact：`internal/gateway/gateway.go:866-883` 对 `p.SourceID>0` 调 `ResolveTarget` 并比较 `EndpointID`、`EndpointGen`、`CredGen`、`PolicyGen`、`AllowPlainHTTP`、`SourceOrigin`；不一致 fail closed。C2/C3 已覆盖。
- **Probe 仍走 Node 摘要**：`internal/v2auth/auth.go:194` 仍是 `a.resolver.Resolve(ctx, sourceID, host)`；`internal/probe/registryhost.go:282`（`/v2/`）与 `:313`（manifest）调用 `auth.Do(...)`。`Authenticator.Do` 全仓库只有 Probe 调用（grep 生产代码 0 其他调用点）。
- Probe 的 BaseURL 来自 `sources.base_url`：`internal/store/host.go:717`（`ListDueHostProbes` 选 `s.base_url`）；该值由 `recomputeBaseURLConn()` 在 Add/Retire/Preferred/Enabled/Batch 后重算为 preferred enabled 未退役 Endpoint 的 origin（`internal/store/endpoints.go:279-284`），因此正常写入路径下 Probe 拨号地址与 `Resolve()` 选中的 preferred 一致；异常/legacy `ChangeEndpoint`/`ReplaceEndpoint` 直接写 `base_url` 时可能分叉（`internal/store/host.go:286`、`:339`）。
- `Resolve()` 本身仍缺 `preferred=1`：`internal/store/policy.go:68-76` 只有 `enabled=1` + tombstone + `ORDER BY preferred DESC,id LIMIT 1`；无 preferred 时回退 enabled 非 preferred，违反 §3.8.9/§5.7.1 #8。

### 3.2 判定

**部分修。**

理由：原 finding 的三个调用面中，Gateway 前置（`:932` 仅 official）与 Redirect 复核（`:873-883`）已修，且 probe 之外无 `Authenticator.Do` 调用；但 Probe 仍是明确的“拨号路径使用 Node 级结果”，静态可确认，不能判已修。运行时影响因 `base_url` 与 preferred 对齐而在正常情况下受限，但契约层面仍是残留（§5.7.1 #4 甚至把“拨号路径使用 Node 级结果”写成 P0 旁路；G0 原判 P1 + `UNVERIFIED`，本审计不擅自升级）。

### 3.3 与 R0.26 §3.1/§3.3/§3.8 的差距

- §5.7.1（`:1401-1430`，与 §3.8.9 同源约束）：
  - #4 “Node 级 `Resolve()` 只允许用于 `sourceID == 0` 的非源请求或只读摘要；任何拨号路径使用 Node 级结果都视为 P0 旁路”——Probe `sourceID>0` 且拨号，仍违反。
  - #8 “`Resolve()`（仅摘要）和 `GetRealmPolicy()` 的 SQL 必须补齐 `preferred=1 AND enabled=1 AND 未退役` 过滤”——`Resolve` 缺 `preferred=1`。
- §3.8.9（`:912-960`）：Node 摘要只允许 preferred；当前 `Resolve` 的回退不符合。
- §3.1：Realm 归属按 Endpoint；Probe 使用 Node 摘要等于把 preferred 的策略套到探测请求，未绑定实际拨号 Endpoint。
- §3.3：只读/探测，不涉及写事务。
- Schema/依赖/身份或凭据语义：**无新增**。凭据目标 Host 仍由 `CredentialTargetHost`/`LogicalHost` 约束，Realm 仅用于 Challenge 白名单；切换到 target 策略是 §5.7.1 已冻结语义，不是身份变更。**不标 BLOCKED**；但“P1 还是 P0”的严重度口径建议由复核方确认（非实施阻塞）。

### 3.4 最小 diff 修复方案与具名测试

最小实现（`internal/v2auth/auth.go:193-200`）：

```go
var policy PolicySnapshot
if sourceID > 0 && req != nil && req.URL != nil {
    tr, ok := a.resolver.(TargetPolicyResolver)
    if !ok {
        return nil, fmt.Errorf("%w: 候选源探测缺少 Endpoint 级解析能力", ErrPolicyMissing)
    }
    policy, err = tr.ResolveTarget(ctx, sourceID, host, req.URL)
} else {
    policy, err = a.resolver.Resolve(ctx, sourceID, host)
}
```

- 约 `+12/-2` 行；`sourceID==0` 行为不变。
- 备选（更小但语义弱）：在 Probe 侧先 `ResolveTarget` 再传快照给 `Do`，会改 `Do` 签名/新增参数，约 `+15` 行且调用面只有一个；不推荐，因为 `Do` 仍是可被未来复用的 Node 级旁路。
- 测试：
  - 正向 `TestREALM_P1_10_AuthenticatorDoUsesTargetForCandidate`（`internal/v2auth`）：fake resolver 同时实现 `Resolve`/`ResolveTarget`，`sourceID=77`、`req.URL` 为 Endpoint B；断言 `ResolveTarget` 被调用且 target=B，`Resolve` 调用计数为 0。
  - 负向 `TestREALM_P1_10_CandidateWithoutTargetResolverFailsClosed`：仅实现 `Resolve` 的 resolver + `sourceID=1` → `ErrPolicyMissing`，不发请求。
  - 正向 `TestREALM_P1_10_ProbeUsesTargetPolicy`（`internal/probe`）：Probe 的 BaseURL/req origin 与 fake resolver 的 target 一致，断言 `ResolveTarget` 被调用。
  - 需改旧测试：`internal/probe/registryhost_source_test.go:14-26` 的 `probeRecordingPolicy` 只实现 `Resolve`，必须补 `ResolveTarget`（转发到 base 的 `TargetPolicyResolver`），否则 `TestProbePolicyReceivesSourceID` 会因 fail closed 失败。`internal/v2auth/auth_test.go` 的 `Do` 调用全部 `sourceID=0`（`:129,180,215,239,269,290,305,323`），预计不受影响。

### 3.5 优先级与实施理由

**第 3 位。** 频率最高（每次 Host 探测），后果中（正常情况下 base_url 与 preferred 对齐，实际错配条件受限；异常时探测用错 Realm 导致假失败/假能力），成本低（约 12 行 + 1 个旧测试补方法）。低于 P1-05 的原因是“静默成功/跨 Endpoint 扩大白名单”的实际后果更重；高于 P1-11 的原因是频率高且属于拨号路径契约。

### 3.6 白名单

**可立即实施。** §5.7.1 已冻结（R0.26）；无 Schema/依赖；不改凭据/身份构造，只改策略解析入口；Probe 是 `Authenticator.Do` 唯一生产调用方，回归面可控。

---

## 4. G0-REALM-P1-11

### 4.1 原始缺陷原文与代码现状

- `docs/evidence/3.5.28/realm-summary-audit.md:276-282`：
  > 多个 preferred 被静默 `LIMIT 1`
  > 事实：Schema 无 `UNIQUE(node_id) WHERE preferred=1`（`canonical.sql:66-85`）；`GetRealmPolicy()`、`Resolve()`、`ListRealmPolicies()` 均 `ORDER BY preferred DESC,id LIMIT 1`（`policy.go:68`、`:218`、`:640-647`）；`realm_preferred_conflict` 在 `internal` 0 命中。
- 同文件 `:165-182`（5.1/5.2 节）给出数据库层与查询层证据。

当前代码（HEAD）：

- Schema 仍无部分唯一索引：`internal/store/schema/canonical.sql:66-84` 只有 `UNIQUE(node_id, origin)`（`:82`）和普通索引 `idx_source_endpoints_node(node_id, enabled, preferred)`（`:84-85`）。
- `Resolve()` 仍 `ORDER BY preferred DESC, id LIMIT 1`：`internal/store/policy.go:68-76`。
- `GetRealmPolicy()` 同：`internal/store/policy.go:318-331`（内层子查询 `:329-331`）。
- `ListRealmPolicies()` 仍是四个独立相关子查询，各自 `ORDER BY preferred DESC,id LIMIT 1`：`internal/store/policy.go:773-784`。
- `ErrRealmPreferredConflict` 只在两处出现：
  - 定义 `internal/store/endpoint_batch.go:31`；
  - HTTP 映射 `internal/api/endpoints.go:378-379`（`endpointErrStatus` 的 `case`）。
  - **没有任何 `return ErrRealmPreferredConflict` 或 `fmt.Errorf("%w", ...)`**（`grep -rn` 除上述两处外 0 命中）。
- 集合摘要错误映射仍为 400：`internal/api/policy.go:37-40`（`policies()` 对 `ListRealmPolicies` 错误统一 `writeJSON(400)`），没有 500/`realm_preferred_conflict`。

### 4.2 判定

**仍存在。**

理由：定义错误码和 HTTP 映射不等于检测；三个读路径仍静默选 ID 最小者，正常写路径虽在应用层避免多 preferred，但直接 SQL/导入/legacy/异常仍可制造；§3.8.8 明确要求 500 `realm_preferred_conflict`，当前无法触发。原 finding 的事实逐条仍成立。

### 4.3 与 R0.26 §3.1/§3.3/§3.8 的差距

- §3.8.8（`:897-910`）：`realm_preferred_conflict` 500 必须由摘要查询发现并返回；当前无检测。
- §3.8.9（`:912-960`）：同一 Node 多个有效 preferred 不得 `ORDER BY id LIMIT 1` 静默选择；当前三条路径均违反。
- §3.1/EP-007（`DECISION-REGISTER.md:27`）：每 Node 最多一个 preferred、preferred 必须 enabled。应用层写入基本满足，但数据库不变量缺失。
- §3.3：不涉及写事务。
- Schema/依赖/身份或凭据语义：
  - **应用层检测方案不涉及 Schema**，可实施。
  - **数据库部分唯一索引/触发器方案涉及 Schema 变更，BLOCKED**（见 §6）。

### 4.4 最小 diff 修复方案与具名测试

推荐“应用层 fail closed”，不改 Schema：

1. `internal/store/policy.go` 新增 helper（约 20 行）：

```go
func preferredEndpointID(ctx context.Context, q rowQueryer, nodeID int64) (int64, error) {
    var n int
    if err := q.QueryRowContext(ctx, `SELECT count(*) FROM source_endpoints
        WHERE node_id=? AND preferred=1 AND enabled=1 AND instr(origin,'#retired-')=0`, nodeID).Scan(&n); err != nil { return 0, err }
    if n > 1 { return 0, fmt.Errorf("%w: node_id=%d count=%d", ErrRealmPreferredConflict, nodeID, n) }
    if n == 0 { return 0, nil }
    var id int64
    err := q.QueryRowContext(ctx, `SELECT id FROM source_endpoints
        WHERE node_id=? AND preferred=1 AND enabled=1 AND instr(origin,'#retired-')=0`, nodeID).Scan(&id)
    return id, err
}
```

2. `Resolve()`（`:68-76`）、`GetRealmPolicy()`（`:318-331`）：先取 `preferredEndpointID`，再按 `e.id=?` 精确 JOIN；约 `+12/-6` 行/函数，两处合计约 20 行。
3. `ListRealmPolicies()`：主查询前先做一次冲突预检（`JOIN source_host_caps` 限定本 Host，`GROUP BY s.id HAVING count(*)>1`），发现冲突返回 `ErrRealmPreferredConflict`；四个子查询改为同一 `e.id=(SELECT id ... preferred=1 ...)`（或复用 helper 的 id）。约 `+18/-8` 行。
4. `internal/api/policy.go:37-40`：`errors.Is(err, store.ErrRealmPreferredConflict)` → 500 且 `error=realm_preferred_conflict`；约 `+4` 行。
5. `initializeEndpointRealms()` 的 preferred 选择（`endpoint_batch.go:400-427`）与 `AddEndpoint` 的复用路径也应使用同一 helper，避免初始化时静默选一个。

合计约 55-65 行（store 45-55 + API 4）。

具名测试：

- 负向 `TestREALM_P1_11_ResolveRejectsMultiplePreferred`：用 `st.DB().Exec` 直接构造同一 Node 两个 `preferred=1,enabled=1` 行；`StorePolicy.Resolve` 返回 `ErrRealmPreferredConflict`，不得返回任一 Realm。
- 负向 `TestREALM_P1_11_ListRealmPoliciesRejectsMultiplePreferred`：集合摘要返回冲突，API 映射 500。
- 负向 `TestREALM_P1_11_EndpointInitRejectsMultiplePreferred`：Batch/AddEndpoint 初始化不得静默选 ID 最小者。
- 正向 `TestREALM_P1_11_SinglePreferredStillResolves`：单 preferred 正常；无 preferred 时返回 `realm_policy_missing`/`no_preferred_enabled_endpoint`（按摘要 DTO），不得回退非 preferred。
- 需改旧测试：未发现现有多 preferred fixture（`ep_batch_contract_test.go:143` 是对同一 ID 设 preferred，不构成重复）；预计无需改旧断言，只需补新测试。

### 4.5 优先级与实施理由

**第 4 位。** 频率低（正常写路径 `BEGIN IMMEDIATE` + `SetEndpointPreferred` 清旧 preferred + Batch 单 preferred 校验已避免；只有直接 SQL/导入/legacy/异常才产生），后果高（静默选错 Endpoint 的策略，违反 fail closed；§3.8.8 明确 500），成本中低（应用层 55-65 行）。排最后是因为触发条件罕见；但它是 P1-05/06/10 共用 preferred 选择 helper 的前置，实施顺序可提前。

### 4.6 白名单

- **应用层检测：可立即实施。** EP-007 `APPROVED`；无 Schema/依赖/身份或凭据语义变化。
- **Schema 部分唯一索引/触发器：BLOCKED**（见 §6）。

---

## 5. Realm P2 中可低风险并入的项（不展开）

- `G0-REALM-P2-03`（单项 GET 不校验归档/退役 Node）：可与 P1-11 的 `GetRealmPolicy()` 改动同批，在同一查询加 `JOIN sources ... status<>'archived'`，约 3 行；只需一个负向测试。`realm-policy-audit.md:418-426` 记录其仍存在。
- `G0-REALM-P2-02` 的**后端审计部分**（`policyAuditDetail()` 缺 `endpoint_id`/`policy_gen`，`internal/api/policy.go:105-120`）：可与 P1-11 冲突审计或 P1-05 审计同批；UI 已改用 Endpoint 级入口（`internal/api/web/settings.html:516-517,562,576`），不需要再改 UI。
- 不建议同批：`P2-01`（MergeNodes 同 Host 多 Endpoint 覆盖，`internal/store/merge.go:87-102`）涉及迁移语义；`P2-04`（`SetRepoHost` 普通事务，`internal/store/host.go:375-397`）涉及删除 Realm 的写路径，均不属于“低风险”。

---

## 6. BLOCKED / 需裁决清单

### 6.1 BLOCKED（Schema）

| 项 | 方案 | 阻塞原因 | 选项（不自行定） |
|---|---|---|---|
| G0-REALM-P1-11 | 数据库部分唯一索引，如 `CREATE UNIQUE INDEX ... ON source_endpoints(node_id) WHERE preferred=1 AND enabled=1 AND instr(origin,'#retired-')=0`，或触发器 | 新增 Schema 对象 + 迁移去重 + schema 版本/兼容证据，属 U2“自动停止”条件 | A. 仅应用层计数 fail closed（推荐，无 Schema，立即可做）<br>B. 部分唯一索引 + 迁移脚本 + 旧库重复行清理证据<br>C. 触发器（同 B 的 Schema 成本） |

### 6.2 需裁决但不阻塞最小修复

- **P1-10 严重度口径**：§5.7.1 #4 写“任何拨号路径使用 Node 级结果都视为 P0 旁路”，G0 原判 P1 且运行时 `UNVERIFIED`。是否把 Probe 路径升级为 P0、是否要求在 G2 前关闭，需复核方/所有者定；不影响按最小 diff 修复。
- **P1-05 API 面**：EP-009 方案 A 推荐“首个 Endpoint 通过 `PUT /api/sources/{id}/endpoints` 创建”，当前仍有 `POST .../endpoints`（`internal/api/endpoints.go:133`）。是否废弃 POST 是 API 语义决策；本审计的最小修复（补默认种子）不依赖该决策。

### 6.3 未发现身份/凭据语义冲突

四项均不需要改变凭据绑定 Host、身份构造、Token 缓存键或认证主体；Realm 策略变化均在已批准 EP-002/EP-006/EP-010 范围内。

---

## 7. 建议实施顺序

按“先共享 helper、再各项”的顺序，避免 P1-05/06/10 各自复制 preferred 选择逻辑：

1. **P1-11 的 helper（仅 `preferredEndpointID` + 冲突检测）**：约 20 行，先落地；它是 P1-05 `initializeEndpointRealms` 与 P1-06/10 读取路径的共同前置。
2. **P1-05**：AddEndpoint 复用 `initializeEndpointRealms`，补 caps 枚举/默认种子/0 行失败；约 30 行。
3. **P1-06**：AddSource 改用 `defaultRealmSeed` 并 fail closed；约 4-35 行（视是否彻底统一）。
4. **P1-10**：`Authenticator.Do` target-first；约 12 行 + 补旧测试方法。
5. **P1-11 的 ListRealmPolicies/API 500 与测试**：约 25 行。
6. 最后补 `P2-03`/`P2-02` 后端小项（如纳入同批）。

预计生产代码总 diff：约 90-120 行；测试约 250-350 行（含六表回滚与冲突构造）。

---

## 8. 证据与复现

- 文档：
  - `docs/evidence/3.5.28/realm-policy-audit.md:360-403`
  - `docs/evidence/3.5.28/realm-transaction-audit.md:381-393`
  - `docs/evidence/3.5.28/realm-summary-audit.md:165-182,269-282`
  - `docs/evidence/3.5.28/g2/G2-FINDINGS-MATRIX.md:39,40,44,45`
  - `docs/evidence/3.5.28/g2/G2-ACCEPTANCE.md:97`
  - `docs/evidence/3.5.28/g2/g3c-review/REVIEW-G3-C.md:42-45`
  - `docs/evidence/3.5.28/g1/DECISION-REGISTER.md:24,26,27,29,30`
  - `docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md:399-480,540-654,764-960,1401-1430`
- 定向测试（输出在 `/tmp/u2-audit-realm/`）：
  - `go test ./internal/store -run 'TestAddSourceRealmHostsFromCaps|TestAddSourceUsesBeginImmediate|TestSourceRealmPolicyKeyedByEndpoint|TestResolveTarget' -count=1` → `EXIT:0`，`ok ... 0.195s`（`/tmp/u2-audit-realm/store.log`）
  - `go test ./internal/probe -run 'TestProbePolicyReceivesSourceID' -count=1` → `EXIT:0`，`ok ... 0.003s`（`/tmp/u2-audit-realm/probe.log`）
- 未执行：全量 `go test ./...`、race、集成/真实网络测试（按任务要求不做耗时全量）。
- 代码基线：审计时 `git rev-parse HEAD` = `dc42e6376211dcbf17c5ebd72f40e48dfaba86dc`；生产代码基线 `ca97e60`。
