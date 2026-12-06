# REALM-GET 独立顾问 A 报告（deleg_9bceae35）

- 基线：HEAD `96753a4`，工作树 `/opt/data/cache/scratch/3.5.27-impl`（只读；本报告是唯一写入）
- 回源文件：`internal/store/endpoint_realm.go`、`internal/v2auth/policy.go`；旁证 `internal/store/policy.go`、`internal/api/endpoints.go`、`docs/evidence/3.5.28/g1/DECISION-REGISTER.md`、`docs/3.5.24-design-freeze.md`

## 结论

| 项 | 判定 | 处置 |
|---|---|---|
| `GetEndpointRealmPolicy` 未校验归属/未过滤退役 | 确认（P1，生产可达） | 立即最小修复：复用 `endpointRealmTarget` 前置校验 |
| `PolicySnapshot.Allows` HTTPS 忽略端口 vs EP-006 完整 Origin | 确认存在冲突，但属跨版本裁定冲突（3.5.24 冻结裁定② vs 3.5.28 EP-006），不是单纯笔误 | 有条件修复：EP-006 的存储侧缺陷（`normalizeRealm` 去端口）必须先修；`Allows` 改全等比较须由所有者明确覆盖冻结裁定②后实施，不得静默翻转 |

## 发现 1：GetEndpointRealmPolicy 缺目标校验

### 根因 file:line

- `internal/store/endpoint_realm.go:21` 函数签名带 `nodeID` 但从未用于校验。
- `internal/store/endpoint_realm.go:28-29` SQL 仅以 `endpoint_id=? AND host=?` 定位行，未 JOIN `source_endpoints`/`sources`，无 `node_id`、无 `retired`、无 `#retired-` 过滤。
- `internal/store/endpoint_realm.go:43` 直接把入参 `nodeID` 写进返回的 `SourceID`，造成“看似属于该 Node”的假象。
- 对照：写路径 `PutEndpointRealmPolicy:68`、`DeleteEndpointRealmPolicy:157` 均调用 `endpointRealmTarget`（`:180-207`），其中 `:182-190` 校验 Node 存在且未退役、`:192-202` 校验 Endpoint 归属、`:203-205` 拒绝退役 Endpoint；Get 完全没有这段。
- 生产可达性：`internal/api/endpoints.go:110-115` 的 handler 前置只校验 `ep.NodeID == id` 且 `GetEndpoint`（`internal/store/endpoints.go:147-163`）不过滤退役 Origin，因此跨 Node/退役 Endpoint 的 GET 会命中真实历史行；R0.26 §3.8.2 要求“必须在事务/Store 内重验，不得只靠 handler 前置”。

### 最小修复

1. 给 `GetEndpointRealmPolicy` 增加 `ctx context.Context`（与 Put/Delete 对齐），先 `s.db.Conn(ctx)`，调用 `endpointRealmTarget(ctx, conn, nodeID, endpointID)` 再执行原 SELECT；读路径无需 `BEGIN IMMEDIATE`，但必须复用同一 `*sql.Conn`。
2. 错误语义沿用写路径：`ErrEndpointNotFound`（跨 Node/不存在）→ 404，`ErrRealmEndpointRetired` → 409，`ErrSourceNotFound` → 400；`sql.ErrNoRows` 仍映射 `v2auth.ErrPolicyMissing`（404）。
3. 若不愿改签名，可退而求其次用单条 JOIN SELECT（同时带 `e.node_id=?`、`s.retired=0`、`instr(e.origin,'#retired-')=0`）并把无行统一映射为对应错误；但推荐方案 1，避免逻辑再次分叉。

### 涉及文件

- 必改：`internal/store/endpoint_realm.go`（Get + 复用 helper）
- 连带：`internal/api/endpoints.go:213/237/260`（传 `r.Context()`）、`internal/api/policy_test.go:72/85/103`、`internal/store/ep_realm_p0_test.go:43/50/73/76/85/92/137`（签名与断言）

### 测试

- 新增 `internal/store/ep_realm_p0_test.go`：`TestREALM_GET_CrossNodeRejected`（用 Node A 的 endpointID + Node B 的 nodeID 调 Get，期望 `ErrEndpointNotFound`）；`TestREALM_GET_RetiredRejected`（先写入 quay.io 策略，再 `RetireEndpoint`，期望 `ErrRealmEndpointRetired`）。
- 修正现有 `TestREALM_P1_02_NoFanoutToRetired`（`:137` 当前期望 `ErrPolicyMissing`；修复后退役先命中，应改为 `ErrRealmEndpointRetired`，否则该测试会红）。
- 新增 `internal/api/policy_test.go`：`TestPolicyAPIRealmGetRejectsCrossNodeAndRetired`（404/409）。

### 风险

- 低：仅收紧读取；退役 Endpoint 的历史行仍保留在 DB，仅不再经 Endpoint 级 GET 返回，符合 R0.26 §3.1“历史行不迁移、不显式编辑”。
- 中：Get 调用点较多，签名改动必须一次改全；`ErrSourceNotFound` 在 `realmPolicyErrStatus`（`endpoints.go:318-330`）仍映射 400 而非 R0.26 §3.8.2 的 404（写路径既有问题，建议同批登记，不阻塞本次修复）。

## 发现 2：HTTPS Realm 比较忽略端口

### 根因 file:line

- `internal/v2auth/policy.go:95-100` 注释明确写“HTTPS 同 Host：按 CanonicalHost（去端口）”“白名单 HTTPS 按 CanonicalHost（去端口）”。
- `internal/v2auth/policy.go:123-131` 同 Host 分支只比较 `re.Host()` 与 `logical`（`canonicalPolicyHost:177-186` 已去端口）及 scheme。
- `internal/v2auth/policy.go:142-145` 白名单分支 `strings.EqualFold(re.Host(), ae.Host()) && strings.EqualFold(string(re.Scheme()), string(ae.Scheme()))`，注释“端口忽略（冻结裁定 ②）”——这是与 EP-006 冲突的直接代码点。
- 更深根因（EP-006 无法落地的真正阻点）：`internal/store/policy.go:585`（读模式）和 `:601-617`（写模式）把 HTTPS Realm 统一改成 `httpsRealmOrigin(ep.Host())`，显式丢弃有效端口；DB 中根本不存在带非默认端口的 HTTPS Realm。
- 契约证据：`docs/evidence/3.5.28/g1/DECISION-REGISTER.md:26` EP-006=APPROVED，“Realm 保留 scheme/host/非默认端口完整 Origin”；`g1/OWNER-REVIEW-20261206.md:17-20` 所有者要求“非默认端口及完整 Realm Origin 规则必须在 G1 一致性检查中明确”。反方证据：`docs/3.5.24-design-freeze.md:63/68/250-251` 冻结裁定②规定 Realm 授权按 CanonicalHost 去端口比较。两者必须择一或由所有者明确覆盖。

### 最小修复（分两步，不得合并为静默改一行）

1. EP-006 存储侧（必须先做）：`internal/store/policy.go:585` 读模式对 HTTPS 返回 `ep.Origin()`；`:601-617` 写模式对非 IP HTTPS 也保留 `ep.Origin()`（IP 字面量保留方括号与端口，去掉 `httpsRealmOrigin` 的去端口返回）；`normalizePolicyRealms` 的去重键随之保留端口。
2. 比较侧（须所有者裁定覆盖冻结裁定②后）：`internal/v2auth/policy.go:143` 改为 `re.Equal(ae)`（Endpoint.Equal 已含 scheme+CanonicalHost+EffectivePort，`internal/endpoint/endpoint.go:65-66`）；同 Host 分支 `:123-131` 若 `p.SourceOrigin` 非零也改为 `re.Equal(p.SourceOrigin)`，官方快照（SourceOrigin 零值，不在 EP-006 候选源范围内）暂保留 CanonicalHost 行为；同步修改 `:95-100`、`:142` 注释，不得再写“端口忽略”。

### 涉及文件

- 必改（裁定后）：`internal/v2auth/policy.go`
- 配套必改（EP-006 真正生效）：`internal/store/policy.go`
- 可能被连带：`internal/api/web/settings.html` 等 Realm 输入提示（若展示“端口被忽略”需同步）

### 测试

- 改 `internal/v2auth/allows_origin_test.go:113-119`（“HTTPS 同 Host 非默认端口放行”）为拒绝；`:121-126`（“白名单端口忽略放行”）改为期望拒绝；`:98-104` 显式 `:443` 等价必须保留（规范化后端口同为 443）。
- 改 `internal/v2auth/policy_test.go:90-102`：IPv6 白名单无端口 + Challenge `:5001` 当前预期放行，全等后应拒绝；新增带显式端口的白名单条目匹配测试。
- 改 `internal/v2auth/allows_production_test.go:44-51`：白名单 `https://h` + Challenge `https://h` 仍通过（不受影响，回归锁定）。
- 新增 `internal/store/policy_test.go`（或既有 Realm 测试）：`TestREALM_EP006_HttpsRealmKeepsNonDefaultPort`，写入 `https://auth.example:8443` 后回读必须仍带 `:8443`。

### 风险

- 高（需裁定）：翻转 `Allows` 会重开 3.5.24 冻结裁定②，且直接推翻上述 3 组现有测试的既定语义；必须先有所有者/主控的覆盖登记，否则按“不改代码、仅登记文档冲突”处理。
- 高（兼容性）：存量 HTTPS Realm 行均已被 `normalizeRealm` 去端口；收紧比较后，Challenge 实际使用非默认端口的镜像将一律 fail closed（401/503 而非泄漏凭据），需明确迁移/告警策略。
- 中：白名单跨 Host（lscr.io→ghcr.io）能力依赖去端口匹配；若官方/第三方 Challenge 带非默认端口，压缩后会失败，须逐条审计 `DefaultRealmsFor` 与存量策略。
- 中：`parseAllowedRealm`（`policy.go:156-173`）对无方括号 IPv6 的兼容分支在全等比较下端口必须显式，旧数据 `https://[2001:db8::12]` 将不再匹配 `:5001`，需数据修复或保留 legacy 分支并限定端口。

## 建议给主控的一句话裁定

- REALM-GET 归属/退役：确认并立即修（低风险、纯收紧）。
- HTTPS 端口：确认 EP-006 与冻结裁定②冲突；先修 `normalizeRealm` 保端口，再由所有者明确“EP-006 覆盖冻结裁定②”后才改 `Allows`，否则仅登记冲突、不动比较逻辑。
