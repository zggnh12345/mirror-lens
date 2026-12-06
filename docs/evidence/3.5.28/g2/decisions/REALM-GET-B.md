# REALM-GET — 独立顾问 B 意见（HEAD 96753a，只读）

## 结论
两个缺陷均属实，且第二个的根因是**双端**：仅改 `v2auth/policy.go` 不足以符合已批准的 EP-006。
最小修复 = GET 复用既有目标校验 helper（只读）+ HTTPS Realm 在**持久化与运行时**两端都改为完整 Origin 比较。

## 1. GET 未校验 endpoint 归属 / 未过滤退役
- 根因：`internal/store/endpoint_realm.go:21-44`。`GetEndpointRealmPolicy` 只用 `endpoint_id=? AND host=?` 查 `source_realm_policy`（`:28-29`），并在 `:43` 把入参 `nodeID` 原样回显为 `SourceID`；它从不调用同文件 `:180-207` 的 `endpointRealmTarget`——该 helper 才检查 Node 存在且未退役（`:182-190`）、`endpoint.node_id==nodeID`（`:191-202`）、Endpoint 未退役（`:203-205`）。写路径已调用（`:68` Put、`:157` Delete），GET 是唯一旁路。
- 后果：跨 Node 的 `endpoint_id` 可读到另一 Node 的 Realm 行并伪装成本 Node 的数据；退役 Endpoint 的历史行仍可读，违反任务书 §3.8.2 #2/#3 与 §3.8.7。
- 最小修复：把 `endpointRealmTarget` 的 `conn *sql.Conn` 放宽为 `queryRower` 接口（`QueryRowContext`，`*sql.Conn`/`*sql.DB` 均满足），在 `GetEndpointRealmPolicy` 归一化 host 后、SELECT 前调用 `endpointRealmTarget(context.Background(), s.db, nodeID, endpointID)`。GET 保持只读，不开 `BEGIN IMMEDIATE`（§3.8.1 / 任务书 :579）。错误经 `internal/api/endpoints.go:318-329` 映射：`ErrEndpointNotFound`→404、`ErrRealmEndpointRetired`→409、`ErrSourceNotFound`→400。无 schema 变更；若愿意改签名可改为透传 `ctx`（4 处调用点 + 测试），但为最小改动建议内部用 `context.Background()`。
- 文件：`internal/store/endpoint_realm.go`（主）；`internal/api/endpoints.go`（仅当对齐错误码时）。

## 2. HTTPS Realm 未做完整 Origin（EP-006）
- 批准值：`docs/evidence/3.5.28/g1/DECISION-REGISTER.md:26` 与任务书 §14 `:2639`、§0.5 R28-02：`Realm 保留 scheme/host/非默认端口完整 Origin`。
- 根因（运行时）：`internal/v2auth/policy.go:123-131`（同 Host 分支）与 `:132-146`（白名单分支）只比较 `re.Host()`/`ae.Host()`（CanonicalHost，无端口）+ scheme；`:142` 注释明写“端口忽略”，与 EP-006 直接冲突。
- 根因（持久化，**易漏**）：`internal/store/policy.go:551-559` `httpsRealmOrigin()` 与 `normalizeRealm()` 的 `:580-586`、`:601-617` 主动丢掉 HTTPS Realm 端口（`httpsRealmOrigin(ep.Host())` / `"https://"+host`）。只改 `Allows` 会导致存进去的 Realm 永远是 `https://host`(=443)，合法的非默认端口 Challenge 永远无法通过，或反过来无法表达非默认端口 Realm。必须两端同改。
- 最小修复：
  - `v2auth/policy.go`：同 Host 分支用 `endpoint.Parse(scheme+"://"+logical)` 构造 `logicalOrigin`（保留 `LogicalHost` 中显式端口，无端口则按 scheme 补 443/80），改为 `re.Equal(logicalOrigin)`；白名单分支改为 `re.Equal(ae)`（已含 scheme+canonical host+effective port），保留 `:117-122` HTTP 统一门禁与 `:139-141` 跳过 HTTP 条目；同步修正 `:95-100` 注释。
  - `store/policy.go`：HTTPS 分支（`:604-608` IP 守卫保留但返回 `ep.Origin()`，`:610-617` 域名分支）改为返回 `ep.Origin()` 而非去端口串；读模式 `:581-586` 保持容忍旧的无端口值（原样读回），老库不致立刻失效。不引入自动迁移（猜测端口不安全）。
- 文件：`internal/v2auth/policy.go`（主）、`internal/store/policy.go`（必须的同伴修复）。

## 3. 测试
- 新增（GET）：`internal/store/ep_realm_p0_test.go` 跨 Node `endpointID` 读 → `ErrEndpointNotFound`；退役 Endpoint 读 → `ErrRealmEndpointRetired`（现有 `:137` 断言 `ErrPolicyMissing` 需改）；Node 退役 → `ErrSourceNotFound`。`internal/api/policy_test.go` 增加 404/409 HTTP 状态断言。
- 新增（Origin）：`internal/v2auth` 同 Host/白名单 HTTPS 非默认端口 Realm 必须拒绝、同端口放行、`:443` 与默认端口等价。
- 必改：`internal/v2auth/allows_origin_test.go:113-126`（两例“端口忽略应放行”改为拒绝，保留 `:98-104` 默认端口等价）；`internal/v2auth/policy_test.go:90-102`（白名单无端口不得放行 `:5001`，改为登记带端口 Realm）；`internal/store/policy_test.go:72-119`（`wantCanon` 由 `https://[2001:db8::12]` 改为带 `:5001`，并断言端口不匹配拒绝）；`internal/store/realm_normalize_test.go:36,39,41,44,45`（HTTPS 端口由“去端口”改为保留）。
- 不应回归：`policy_http_realm_e2e_test.go`（HTTP 窄例外不动）、`allows_production_test.go` R4 默认端口升级、`api/policy_test.go` 合法 Endpoint GET。
- 验证：`go test ./internal/store ./internal/v2auth ./internal/api`。

## 4. 风险
1. **收紧导致 fail-closed**：旧库里无端口的 HTTPS Realm 无法再授权非默认端口 Challenge，需运维重新保存 Realm；读模式容忍旧值可避免立即崩溃，但不会自动修复。这是 EP-006 的预期方向，需在运行验收前确认真实 Challenge 端口。
2. **同 Host 参照 Origin 必须带端口**：官方/内网 Host 形如 `https://h:5000`，若 `logicalOrigin` 固定按 443 构造会误拒绝合法官方上游；必须从 `p.LogicalHost` 解析显式端口。
3. **GET 无锁 TOCTOU**：校验与 SELECT 之间 Endpoint 可能被退役；GET 只读且任务书明确不进写事务，可接受，写路径仍在 `BEGIN IMMEDIATE` 内重校验。
4. **错误码口径残留**：任务书 §3.8.2 #1 要求 Node 不存在/退役 404，而 `realmPolicyErrStatus:324` 把 `ErrSourceNotFound` 映射为 400（写路径已有此偏差）。严格对齐需一并改为 404，但会改变 PUT/PATCH/DELETE 状态，超出最小修复，仅登记不擅改。
5. **IPv6 兼容**：`parseAllowedRealm` `:156-173` 的无方括号旧值仍须保留；但在完整 Origin 下旧行 `https://2001:db8::12` 只等于 443，不会匹配 `:5001`——属预期收紧，需在交付说明中写明。
