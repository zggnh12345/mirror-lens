# REDIRECT 决策 · 独立顾问 A

- 基线：`beffcc24`（工作树 `/opt/data/cache/scratch/3.5.27-impl`，只读）
- 范围：R-06 运行时 allowlist、R-03 逐跳分类、R-07 RegistryRequestIdentity、R-13 initialOfficialSnapshot
- 回源：`internal/gateway/gateway.go`、`internal/v2auth/identity.go`、`internal/v2auth/policy.go`、`internal/gateway/registryprivate.go`、`internal/store/{policy,endpoints}.go`、`docs/evidence/3.5.28/redirect-trust-allowlist.md`、任务书 §5.7.2/§9.4
- 基线事实：下列符号在仓库中均 0 命中（`initialOfficialSnapshot` / `RegistryRequestIdentity` / `RedirectHopState` / `ClassifyRedirectTarget` / `RedirectTargetClass` / `RedirectAllowlist`）

## 1. 结论

**IMPLEMENT_STAGED（接受四项，分 4 个可独立构建/测试的提交，同一发布窗口）。**

- 不建议把 R-03 单独先做：没有不可变身份时，“分类”只能继续读可变的 `PolicySnapshot.LogicalHost`，会制造第二套身份来源。
- 不建议只做 R-06 一行式“全拒绝”就上生产：机制正确，但 GHCR/Docker Hub 的大层 302 会立刻 503；必须先拿到 allowlist 证据条目，或明确接受 staging 期 CDN 中断。
- 不建议照搬任务书全部字段（`Cleared`/`Snapshot` 双份、完整 RedirectKind 重构）：最小闭合集只需要“不可变身份 + 入口快照 + 逐跳状态 + 目标分类器 + 空 allowlist”。

推荐提交顺序：

| # | 内容 | 行为变化 | 规模 |
|---|---|---|---|
| C1 | R-07 `RegistryRequestIdentity` + `withRegistryPolicy(policyHost, identityHost)` | 跨副本认证身份改用 `identityHost`；其余路径同值不变 | ~250 行 |
| C2 | R-06 allowlist + 官方跨 Origin 默认拒绝 | 空表 ⇒ 所有 B/C 拒绝；同 Origin/O 不受影响 | ~120 行 |
| C3 | R-13 `initialOfficialSnapshot` + `RedirectHopState` + hop-aware 读取器 | O 可恢复初始快照；no-reauth 可被下一跳覆盖 | ~180 行 |
| C4 | R-03 分类器 + `applyRedirectPolicy` 重写 + A 绑定 | A 放行并绑定目标快照；disabled/retired/Unknown 显式拒绝 | ~300 行 |

## 2. 逐项根因与最小修复

### R-06 运行时 Redirect trust allowlist 缺失（P1）

根因（file:line）：

- `internal/gateway/gateway.go:709-728`：官方分支只用 `sameOrigin` 二选一，`!sameOrigin` 直接 `kind = RedirectCDN`，没有任何信任查询；随后只清头并置 no-reauth，**默认放行**。
- `internal/gateway/gateway.go:731-736`：候选分支反向硬编码“跨 Origin 一律拒绝”，同样没有 allowlist；两类路径都没有“未命中 ⇒ 拒绝”的统一语义。
- `internal/v2auth/identity.go:274-281`：`RedirectCDN` 只校验 GET/HEAD、HTTPS、跳数，无 Host 匹配、无 443-only、无 IP 字面量拒绝。
- `internal/config/config.go` / `docs.go`：`allowlist` 只出现在 `registry.private_auth_hosts` 注释（`config.go:115`、`docs.go:59`），**不存在** redirect trust 配置键；`registryhost.defaultHosts` 是回源准入名单，不是重定向信任（`registryhost.go:16-20`、`registry.go:80`）。

最小修复：

1. 新增 `internal/v2auth/redirect_trust.go`：
   ```go
   type RedirectTrustKind uint8 // CDN / External
   type RedirectTrustEntry struct { SourceID int64; LogicalHost string; Kind RedirectTrustKind; Host string }
   type RedirectTrust struct{ entries []RedirectTrustEntry }
   func NewRedirectTrust(entries ...RedirectTrustEntry) (*RedirectTrust, error) // 校验：host 非空、无 scheme/端口/IP/通配符、去尾点小写
   func (t *RedirectTrust) Allows(sourceID int64, logicalHost string, kind RedirectTrustKind, host string) bool // 精确匹配；nil/空表=false
   ```
2. `Options`（`gateway.go:181-236`）增加 `RedirectTrust *v2auth.RedirectTrust`，`Gateway` 保存同一指针；`applyRedirectPolicy` 增加 `trust *v2auth.RedirectTrust` 参数（替换当前无用的 `_ bool`，`gateway.go:687`）。官方 `!sameOrigin` 分支改为：
   `if !trust.Allows(id.SourceID(), id.LogicalHost(), CDN, toEP.Host()) { return ErrRedirectTargetUntrusted }`（`id` 为 C1 的 `RegistryRequestIdentity`）。
   若 C1 尚未落地，独立最小补丁可暂用 `p.SourceID/p.LogicalHost`；推荐顺序下直接用 C1 的不可变身份，避免二次改动。
3. 匹配前置统一：`toEP.Scheme()==https`、端口 443（`toEP.Port()==443`）、Host 去尾点后精确比较；不满足直接拒绝。
4. 默认值为空表（`Options.RedirectTrust == nil` ⇒ deny-all），不新增 YAML 键；条目必须带证据后才能进代码表。`scope` 在本仓库只有 official/candidate 两轴，四元组实际为 `(sourceID, logicalHost, kind, host)`。

文件：`internal/v2auth/redirect_trust.go`（新）、`internal/gateway/gateway.go:295,687-741`、`internal/gateway/redirect_policy_test.go`、`internal/gateway/g2_redirect_test.go`。

测试：`TestR06_EmptyTrustRejectsOfficialCrossOrigin`、`TestR06_AllowlistHitStripsAndNoReauth`、`TestR06_AllowlistScopeIsolation`（official 条目不得放行 candidate）、`TestR06_RejectsNon443AndIP`、`TestRedirectTrustEntryValidation`。

风险：**高（运营）**——空表上线会让 GHCR/Docker Hub 大层 302 全部 503，直到证据条目落地；必须把“抓取真实 302 链并录入 CDN Host”作为同发布门禁，否则只允许进 staging。现有 `TestApplyRedirectPolicyCDN`、`TestRedirectCDN302Fixture`、`TestOpenUpstreamCDN302`、`TestR01_OfficialCrossOrigin...` 断言的正是旧的放行行为，必须注入测试 allowlist 或改断言，不能删测试。

### R-03 逐跳分类不完整（P1）

根因（file:line）：

- `internal/gateway/gateway.go:707`：唯一分类判据是 `sameOrigin := fromEP.Equal(toEP)`，没有“目标是谁”。
- `internal/gateway/gateway.go:713-716`：官方只有 Registry/CDN 二元；disabled/retired/Unknown 全部落进 CDN。
- `internal/gateway/gateway.go:733-736`：候选跨 Origin 一律拒绝，A 类（同 Node 另一 enabled Endpoint）被误杀；disabled/retired 与“任意外部 Host”无法区分。
- `internal/gateway/gateway.go:771-781`：`recheckRedirectPolicy` 虽调用 `ResolveTarget`，但 `np` 只做字段比较后丢弃，**不写回 Context**；A→A 也会沿用旧策略。
- `internal/v2auth/identity.go:200-207`：`RedirectKind` 只有 Registry/Token/CDN，无 External/Official/Endpoint 语义。

最小修复：

1. 新增 `internal/v2auth/redirect_target.go`：
   ```go
   type RedirectTargetClass uint8 // Unknown=0, Official, Endpoint, CDN, External
   type RedirectTarget struct { Class RedirectTargetClass; EndpointID int64; Snapshot *PolicySnapshot }
   type RedirectTargetResolver interface {
       ClassifyRedirectTarget(ctx context.Context, id RegistryRequestIdentity, from, to *url.URL) (RedirectTarget, error)
   }
   ```
   零值 `Unknown` 必须拒绝；`Endpoint` 非零值（任务书 S-38）。
2. 新增 `internal/store/redirect_target.go`，在 `*StorePolicy` 上实现分类（单一 Store helper，禁止 Gateway 拼多条查询）：
   - 取 `ListEndpoints(nodeID)`（`store/endpoints.go:115`，含 disabled/retired 全部行）；
   - 按完整 Origin（`endpoint.FromURL(to).Origin()`）精确比较，A 优先：先扫 `enabled && !retired`，命中即 `ResolveTarget` 并校验 `EndpointID/gen` 与行一致；
   - 再扫 `!enabled && !retired` ⇒ `ErrRedirectTargetDisabled`；`origin` 去 `#retired-<gen>` 基值与 to 相等 ⇒ `ErrRedirectTargetRetired`；
   - 都不命中 ⇒ `Unknown`（Gateway 再走 B/C allowlist，未命中即拒绝）。
3. `applyRedirectPolicy` 重写为顺序判定 O → A → disabled/retired → B → C → Unknown；A 分支必须 `*r = *r.WithContext(WithHopState(... Policy:&targetSnapshot ...))`，跨 Origin 先清 `Authorization`/`Cookie`。

文件：`internal/v2auth/redirect_target.go`（新）、`internal/store/redirect_target.go`（新）、`internal/gateway/gateway.go:687-796`。

测试：`TestClassifyRedirectTargetAEnabled`、`TestClassifyRedirectTargetDisabled`、`TestClassifyRedirectTargetRetiredBase`、`TestClassifyRedirectTargetAPriorityOverRetired`、`TestClassifyRedirectTargetUnknown`、`TestR03_ABindsTargetSnapshot`（断言下一跳 `PolicyFromContext` 的 `EndpointID` 已替换）、`TestR03_ADoesNotReuseSourcePolicy`、`TestR03_UnknownFailsClosed`。

风险：A 放行是**新增可达路径**（当前被一刀切拒绝）；若分类与快照绑定不同批落地，会把源 Realm/凭据带到目标 Endpoint。必须同提交、且 `ResolveTarget` 失败即 503。另：每跳多一次 DB 查询（最多 5 跳），可接受。

### R-07 无 RegistryRequestIdentity（P1）

根因（file:line）：

- `internal/gateway/gateway.go:803`：`withRegistryPolicy(ctx, plan, sourceID, logicalHost, target)` 只有一个 Host 参数，策略与身份共用。
- `internal/gateway/gateway.go:1686-1694`：`openUpstreamAs` 收了 `policyHost, identityHost`，却只把 `policyHost` 传进 `withRegistryPolicy`。
- `internal/gateway/gateway.go:1737`：`identityHost` 只用于 `beginUnifiedAttemptAs`（Claim），不进入认证身份。
- `internal/gateway/gateway.go:889-894`：`NewOfficialIdentity(host)` / `NewCandidateIdentity(sourceID, host)` 用的都是 `policyHost`；跨副本（`replica.go:479` 唯一分传点）身份轴丢失。
- `internal/v2auth/identity.go:39-74`：`Identity` 只有 kind/host/sourceID，无 `OfficialOrigin`、无 `Valid()`，且可被零值构造后误用。

最小修复：

1. 新增 `internal/v2auth/registry_identity.go`：私有字段 `sourceID int64 / logicalHost string / officialOrigin string`；构造函数按 official（sourceID=0，officialOrigin 必填）与 candidate（sourceID>0，officialOrigin 必须为空）分离；`Valid()` 拒绝零值、负 sourceID、空 host、official 缺 origin、candidate 带 origin；只读 getter；独立 context key + `WithRegistryRequestIdentity` / `FromContext`。
2. `withRegistryPolicy` 改为 `(ctx, plan, sourceID, policyHost, identityHost, target)`；Registry plan 两者都不得为空，**禁止**回退 `plan.LogicalHost`。
3. 官方：`identityHost` 经 `v2auth.normalizeIdentityHost`（本切片保持现有规范化，不引入 `registryhost.Normalize`，见风险）；`officialOrigin` 从 `plan.LogicalUpstream` 的 `endpoint.FromURL(...).Origin()` 推导，nil ⇒ fail closed。候选：`NewCandidateIdentity(sourceID, policyHost)`，`RegistryRequestIdentity.logicalHost` 用 `identityHost` 规范化值。
4. 6 个调用点同步：`gateway.go:1694`、`parallel.go:1001`、`registry.go:462`、`stream.go:349,1097`、`watch.go:465`、`registryprivate.go:591`；单 Host 处两参数显式传同值。
5. `applyRedirectPolicy` 入口读取 `RegistryRequestIdentity`；缺失或 `Valid()==false` ⇒ `ErrPolicyMissing`（503），不得退回 `PolicySnapshot` 推导身份。

文件：`internal/v2auth/registry_identity.go`（新）、`internal/gateway/gateway.go:803-900,1656-1694`、上述 6 个调用点、`internal/gateway/registryauth_test.go`、`gw01_policy_target_test.go`。

测试：`TestRegistryRequestIdentityValid`（零值/负 ID/空 Host/official 缺 origin/candidate 带 origin）、`TestR07_PolicyIdentityHostSplit`（`policyHost != identityHost` 时 `policy.LogicalHost==policyHost` 且 `id.LogicalHost()==identityHost`）、`TestR07_CandidateUsesPolicyHost`、`TestR07_OfficialOriginRequired`、`TestR07_DockerHubAliasEquivalence`。

风险：`registryhost.Normalize` 会拒绝端口与 IP 字面量（`registryhost.go:54-66`），而官方源允许内网/IP/端口（`policy.go` 的 `OfficialPolicy` 注释明确不做该归一）。**最小切片不要切到 `registryhost.Normalize`**，否则测试与私有官方源会 503；把“统一规范化”留作独立 DEC。另：`plan.LogicalUpstream` 在 `VerifyCredential` 当前为 nil（`registryprivate.go:585-591`），必须同提交补 `LogicalUpstream = Upstream`，否则该入口 fail closed。

### R-13 无 initialOfficialSnapshot（P1）

根因（file:line）：

- `internal/gateway/gateway.go:821-833`（官方解析）与 `:899`（唯一 `WithPolicy`）：Context 只保存“当前”快照，没有入口不可变快照；`p.LogicalHost` 每跳重建，A 落地后会变成目标 Host，不能充当 O 的判据。
- `internal/gateway/gateway.go:783-794`：官方 `recheckRedirectPolicy` 解析出的 `np` 只比较 `SourceID/CredGen`，随后丢弃，不写回。
- `internal/gateway/gateway.go:724-727`：跨 Origin 只 `WithNoReauth`，Context 没有“清除”能力；若链条 B/C 后回到 O，no-reauth 仍为 true。
- `internal/v2auth/hop.go:8-15`：只有布尔 no-reauth，无 Stage/Hop/Class/Policy，RoundTrip 无法区分首跳与重定向。

最小修复：

1. `internal/v2auth/registry_identity.go` 同级增加入口快照：`WithInitialOfficialSnapshot(ctx, p)` / `InitialOfficialSnapshotFromContext(ctx)`，独立 key；仅在 `sourceID==0` 且 `plan.LogicalUpstream != nil` 时写入，候选不写；构造时复制 `Realms`，禁止后续原地修改。
2. 扩展 `internal/v2auth/hop.go`：
   ```go
   type RedirectStage uint8 // Initial / Redirect
   type RedirectHopState struct { Stage RedirectStage; Hop int; Class RedirectTargetClass; NoReauth bool; Policy *PolicySnapshot }
   ```
   `WithHopState` 写同 key（后者覆盖前者）；O 跳写 `NoReauth:false, Policy:&initialSnapshot`。
3. **让两个既有读取器变成 hop-aware，而不是只改 RoundTrip**：
   - `PolicyFromContext`（`policy.go:208`）：存在 HopState 时返回 `*state.Policy`；`Policy==nil` 返回 `false`，**不得回退父 Context 旧策略**。
   - `IsNoReauth`（`hop.go:12`）：存在 HopState 时返回 `state.NoReauth`，从而 O 跳可覆盖上一跳的 true。
   这样 `RoundTrip`（`registryprivate.go:194-204`）、`AuthorizeCredential`（`identity.go:118`）、SNI 拨号（`sni.go:35`）、`applyRedirectPolicy`/`recheck`（`gateway.go:694,750`）全部自动读到本跳策略，无需各自改分支；`RoundTrip` 现有顺序保持不变。
4. 每次 `applyRedirectPolicy` 返回前 `*r = *r.WithContext(hctx)`，逐跳覆盖；禁止只改 Header。写侧同时校验 Stage/Hop/Class 合法（Redirect 阶段 Unknown 直接拒绝）。

文件：`internal/v2auth/hop.go`、`internal/v2auth/policy.go:208`、`internal/v2auth/registry_identity.go`、`internal/gateway/gateway.go:724-727,783-794,821-899`、`internal/gateway/registryprivate.go:585-591`。

测试：`TestR13_InitialSnapshotImmutable`、`TestR13_OfficialRestoredAfterCDN`（O→B→O 三跳：断言 no-reauth 被清除、`PolicyFromContext` 等于入口快照）、`TestR13_HopStateOverridesLegacyNoReauth`、`TestR13_RedirectUnknownClassFailsClosed`、`TestR13_CandidateHasNoInitialSnapshot`。

风险：`PolicyFromContext` 改为 hop-aware 会同时影响 `AuthorizeCredential`（`identity.go:118`）、SNI 拨号（`sni.go:35`）与 `recheck`（`gateway.go:750`）——这是本修复的**必要条件**（A 必须按目标快照认证），但必须逐点断言：A 跳用目标 Realm、B/C 跳无策略且 SNI 不被旧 `TLSServerName` 覆盖。若 `Policy==nil` 时回退父 Context，会重新引入旧策略，必须 fail closed。B/C 的 401 不取 Token 仍需显式测试（`RoundTrip` 先判 no-reauth 的现状不能回退）。

## 3. 统一测试与验收

新增/修改测试文件：

- `internal/v2auth/registry_identity_test.go`、`internal/v2auth/redirect_trust_test.go`、`internal/v2auth/hop_test.go`
- `internal/store/redirect_target_test.go`
- `internal/gateway/redirect_classify_test.go`（R-03/R-06/R-13 具名用例）
- 修改：`internal/gateway/redirect_policy_test.go:124-174,195-300`、`internal/gateway/g2_redirect_test.go:81-98`、`internal/gateway/registryauth_test.go`（签名/`LogicalUpstream`）、`internal/gateway/gw01_policy_target_test.go`

验收命令（建议在实现分支执行，本顾问未改动代码）：

```
go test ./internal/v2auth/ ./internal/store/ ./internal/gateway/ -count=1
go test ./internal/gateway/ -run 'TestR03|TestR06|TestR07|TestR13' -count=1
go vet ./internal/...
```

基线已实测：`go test ./internal/v2auth -run TestRedirect` 与 `go test ./internal/gateway -run 'TestApplyRedirectPolicy|TestR01_|TestGW02_'` 均通过——这恰好证明现有测试锁定的是“无 allowlist 也放行”的旧行为，不能当作合规证据。

## 4. 风险总表

| 风险 | 级别 | 缓解 |
|---|---|---|
| 空 allowlist 上线导致 GHCR/Docker Hub 大层 302 全部 503 | 高（运营） | 同发布窗口完成真实 302 链取证并录入条目；否则仅进 staging；错误码 `redirect_target_untrusted` + 指标可观测 |
| 现有 5 个测试断言旧放行行为（`redirect_policy_test.go:124-174,195-300`、`g2_redirect_test.go:81-98`） | 中 | 注入测试专用 allowlist 条目，保留“拒绝”用例；禁止删除断言 |
| `VerifyCredential` 的 `plan.LogicalUpstream=nil` 触发 fail closed | 中 | 同提交补 `LogicalUpstream=Upstream`；审计其余 Plan 构造（registryadapter 已在 `:359/:395` 设置） |
| `registryhost.Normalize` 拒绝 IP/端口官方源 | 中 | 本切片不切换该归一；另立 DEC 评估内网官方源 |
| hop-aware 读取器顺序错误（先 legacy 后 state）导致 B/C 重新认证 | 高（安全） | `PolicyFromContext`/`IsNoReauth` 必须先判 HopState；显式 401 不取 Token 测试 |
| 分类后 Endpoint 被禁用（TOCTOU） | 低 | `ResolveTarget` 的 SQL 已带 `enabled=1 AND 非 tombstone`（`store/policy.go:137-143`），失败即 503 |
| allowlist 条目带端口/通配符/IP 造成绕过 | 中 | 构造期拒绝；运行时 443-only + 精确 Host + 去尾点 |
| 新错误码破坏 503 映射 | 低 | `ErrRedirectTargetUntrusted` 同时 `%w` 包装 `ErrPolicyMissing`，并在 `authCodeFor` 增加 `redirect_target_untrusted` |

## 5. 明确不做（本切片）

- 不新增 YAML/DB schema；allowlist 先做代码常量空表，配置化另立 DEC。
- 不实现任务书的 `RedirectHopState.Cleared`/`Snapshot` 双字段与完整 `RedirectKind` 重排。
- 不改 Blob 源选择、不改 CDN 数据路径策略、不填任何未取证的 CDN 域名。
- 不把 `registryhost.Normalize` 强加到官方身份（与现有内网/IP 官方源冲突）。
