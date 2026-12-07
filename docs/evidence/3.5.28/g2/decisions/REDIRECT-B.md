# REDIRECT 决策独立顾问 B 报告

顾问 B（deleg_b17a70e3 / sa-1-7c393e2a）；HEAD beffcc24f34f0f4bbe508ef7505d9ffbac15d653；工作树 /opt/data/cache/scratch/3.5.27-impl。
范围：仅读代码/任务书/证据；未读顾问 A；唯一写入本文件；未改项目、未提交、未推进任何 DEC。
依据：R-03/R-06/R-07/R-13（G2-FINDINGS-MATRIX 仍 OPEN_G2）；任务书 R0.28 §5.7/§5.7.1/§5.7.2（行 1407–1445、1583–1640）；G1 复核 REVIEW-G1-C（R-03/R-06/R-07/R-13 条目）；证据 docs/evidence/3.5.28/redirect-trust-allowlist.md。

## 一、根因（file:line，HEAD 实测）

| 缺口 | 根因 | 证据 |
|---|---|---|
| R-06 运行时 allowlist 缺失 | `internal/v2auth/identity.go:272-281` 的 `RedirectCDN` 只校验 GET/HEAD、HTTPS、跳数；`internal/gateway/gateway.go:720-728` 把任何官方跨 Origin 直接按 CDN 放行。全仓无 `internal/redirecttrust`、无 `(scope,source_id,logical_host,kind)` 匹配、无 `normalizeRedirectHost`。证据文件 `docs/evidence/3.5.28/redirect-trust-allowlist.md:39-43,46-50` 定义了条目形状，但代码零消费。 | REVIEW-G1-C `R-06`；`grep -rn allowlist internal/` 无命中 |
| R-03 每跳目标分类不完整 | `internal/gateway/gateway.go:687-741` `applyRedirectPolicy` 只有「官方→CDN/Registry、候选→sameOrigin 才 ResolveTarget」二分：无 O/A/disabled/retired/B/C/Unknown 显式类别；`recheckRedirectPolicy`（:744-805）解析出的快照只做比较、结果丢弃（:790-795 compare 后仅返回 err），下一跳仍用旧 `PolicySnapshot`。disabled/retired 只能通过 `ErrPolicyMissing` 间接体现，无法区分（`internal/store/policy.go:137-145` 无结果行即 no-rows，:78-79 同理）。 | REVIEW-G1-C `R-03`；§5.7.2 `R0.26` 行 1407–1412 |
| R-07 无不可变 RegistryRequestIdentity | `internal/v2auth/identity.go:1-300` 不存在 `RegistryRequestIdentity`/`RegistryRequestScope`；`internal/gateway/gateway.go:891-894` 用 `withRegistryPolicy` 从当前 host 临时造 `Identity`，随后 `applyRedirectPolicy`（:696-706）每跳重新从 `PolicyFromContext` 取 `p.LogicalHost`/`p.SourceID`，身份随 hop 漂移；`openUpstreamAs` 的 `identityHost` 只用于 Claim（:1737），不参与重定向分类。官方 `OfficialOrigin` 无来源：`adapter.Plan.LogicalUpstream`（`internal/adapter/adapter.go:70`）从未进入重定向路径。 | REVIEW-G1-C `R-07`；任务书 §5.7.2.1 |
| R-13 无 initialOfficialSnapshot | 官方首跳 `internal/gateway/gateway.go:823-847` 每次按当前 host 解析策略；跨 Origin 重定向到初始官方 Origin 时无「回到初始快照」语义，只能走 :720 CDN 分支。候选源 :855-882 同样按 to 解析但不回写。任务书 §5.7.2.1 行 1583–1591 要求 official identity 绑定 `initialOfficialSnapshot` 并可在 O 类恢复，代码未实现。 | REVIEW-G1-C `R-13` |

## 二、独立最小修复方案（不读 A、不改冻结规则）

### 2.1 R-07：新增不可变 `RegistryRequestIdentity`
- 新文件 `internal/v2auth/registry_identity.go`：
  - `type RegistryRequestScope uint8`（Unknown/Official/Candidate）。
  - `type RegistryRequestIdentity struct{ scope; sourceID int64; logicalHost string; officialOrigin endpoint.Endpoint }`，全私有字段 + 构造器 `NewOfficialRegistryIdentity(logicalHost string, officialOrigin *url.URL)`、`NewCandidateRegistryIdentity(sourceID int64, logicalHost string)`。
  - 不变量：Official 必须 `sourceID==0` 且 `officialOrigin` 非空、`logicalHost` 已由 `registryhost.Normalize` 归一；Candidate 必须 `sourceID>0` 且 `officialOrigin` 为空。`Valid()`/`LogicalHost()`/`SourceID()`/`Scope()`/`OfficialOrigin()` 只读；值类型拷贝，无 setter。
  - context 键 `WithRegistryRequestIdentity` / `RegistryRequestIdentityFromContext`，只在 `withRegistryPolicy` 写一次（gateway.go:891 附近），任何 hop 不得覆盖。
- `internal/gateway/gateway.go:809 withRegistryPolicy`：
  - official（`sourceID==0`）：`OfficialOrigin` 取 `endpoint.FromURL(plan.LogicalUpstream)`；`plan.LogicalUpstream==nil` 或解析失败 → 直接返回 `ErrPolicyMissing` fail closed（非 Registry plan 不写 identity）。
  - candidate：`sourceID>0`，`logicalHost` 复用 `normalizePolicyHost` 结果。
- `applyRedirectPolicy` 改为只读 `RegistryRequestIdentityFromContext`，不再读 `p.LogicalHost`/`p.SourceID` 做身份推断；缺 identity → `ErrPolicyMissing`。
- 新增 `RedirectExternal` kind（`internal/v2auth/identity.go:200-207`），语义与 CDN 相同（GET/HEAD、HTTPS、5 跳、StripAuth），但 kind 独立，便于审计与证据。

### 2.2 R-13：official 首跳快照
- 新文件 `internal/gateway/redirectstate.go`（或并入 registry_identity.go）：`WithInitialOfficialSnapshot(ctx, p)` / `InitialOfficialSnapshot(ctx)`，context 值在 `withRegistryPolicy` official 分支写一次，只读。
- `applyRedirectPolicy`：分类为 O 时用 `v2auth.WithPolicy(ctx, initial)` 写回下一跳，并清除 no-reauth（O 不带 no-reauth，仍走 Registry 凭据）。
- 首跳解析结果同时写 `v2auth.WithPolicy`（保持现有 :823-847 逻辑），保证第 1 跳与 O 恢复使用同一快照对象（EndpointID/EndpointGen/PolicyGen/CredGen 可比对）。

### 2.3 R-03：每跳显式目标分类
- 新文件 `internal/gateway/redirect_classify.go`：
  - `type RedirectTargetClass uint8`（Unknown/A/Disabled/Retired/Official/B/CDN/External）。
  - `func classifyRedirectTarget(ctx, identity v2auth.RegistryRequestIdentity, from, to *url.URL, resolver v2auth.PolicyResolver) (RedirectTarget, error)`，固定顺序：
    1. `to==nil`/userinfo/非 https（B/C）/解析失败 → Unknown。
    2. identity 为 Official：`to.Origin()==identity.OfficialOrigin()` → O（快照=initialOfficialSnapshot）；否则只查 allowlist（CDN/External kind），命中 B/C，否则 Unknown。
    3. identity 为 Candidate：先查 Node Endpoint 生命周期（见 2.4）：
       - active → A，调用 `resolver.ResolveTarget(ctx, sourceID, logicalHost, to)`，返回快照并写入下一跳 `v2auth.WithPolicy`；快照 EndpointID/gen 与生命周期查询结果必须一致，否则 Unknown。
       - disabled → 拒绝（`redirect_target_disabled`）；retired → 拒绝（`redirect_target_retired`）。
       - 非 Endpoint → allowlist（CDN/External）；命中 B/C，否则 Unknown。
    4. 与 GW-02 冻结裁定冲突处：候选 A 只在 `to.Origin()==from.Origin()` 时放行；候选跨 Origin 即使命中 active Endpoint 也按 Unknown 拒绝（保留 `TestGW02_CandidateCrossOriginRedirectRejected` 语义，待 DEC 明确 A 是否允许跨 Origin Endpoint）。
  - Unknown → `fmt.Errorf("%w: redirect_target_untrusted: %s", v2auth.ErrPolicyMissing, to.Origin())`，并打 `metrics` 计数（新增 counter `redirect_target_untrusted_total{scope,kind}`，对齐 `internal/metrics` 既有模式）。
- `applyRedirectPolicy`（gateway.go:687）整体改为 switch class；删除/降级 `recheckRedirectPolicy`（:744）——分类已返回目标快照，旧的 compare-then-discard 是 R-03 根因之一。保留 `recheckRedirectPolicy` 仅作测试兼容薄封装时，必须改为「写回快照」而非仅比较。
- 与 `v2auth.RedirectPolicy` 的关系：O/A 走 `RedirectRegistry` 规则；B 走 `RedirectCDN`；C 走 `RedirectExternal`。方法/scheme/降级/userinfo 门禁仍由 `RedirectPolicy` 统一执行（identity.go:225-287），分类只决定 kind 与是否 allowlist。

### 2.4 A/disabled/retired 生命周期查询
- `internal/store/policy.go` 新增（StorePolicy 持有 `*Store`，无新依赖）：
  - `type EndpointLifecycle int`（Unknown/Active/Disabled/Retired）
  - `func (p *StorePolicy) ClassifyEndpointOrigin(ctx, sourceID int64, origin string) (EndpointLifecycle, int64, error)`：`sourceID<=0` 直接 fail closed；查询 `SELECT id,enabled,origin FROM source_endpoints WHERE node_id=?`，Go 侧比对 `strings.TrimSuffix(origin,"#retired-…")` 与规范化 `to.Origin()`，同 origin 多行时 Active 优先于 Retired（与 `store.ResolveTarget` :137-145 的 active 优先语义一致）。
- 不新增 SQL 列、不迁移、不改 `source_endpoints` 既有 tombstone 约定。

### 2.5 R-06：allowlist 模块（空表 fail closed）
- 新包 `internal/redirecttrust`（纯函数，不 import store/gateway/v2auth，不读配置/DB/运行时重配，满足 S-44）：
  - `type Scope string`（`official`/`candidate`）、`type Kind string`（`cdn`/`external`）。
  - `type Key struct{ Scope; SourceID int64; LogicalHost string; Kind Kind }`（值类型，可比较，作 map key）。
  - `type Entry struct{ Key; HostPattern string; MatchType MatchType(Exact|Suffix); Evidence string }`。
  - `var defaultEntries = []Entry{}`（**空**：生产默认全拒绝）；测试通过 `addTestEntries`/包内注入函数加条目，不暴露运行时重配 API。
  - `Match(k Key, to *url.URL) (bool, error)`：先 `normalizeRedirectHost(to)`，再按 key 精确查表；Key 不相等（含 source_id 不等、kind 不等、logical_host 不等）一律不匹配，official 条目绝不被 candidate 继承。
  - `normalizeRedirectHost`：仅 HTTPS、仅 443、无 userinfo、Host 必须 ASCII 域名（拒绝 IP 字面量/裸 IP），`strings.ToLower` + 去尾点；Suffix 必须落在 label 边界（`host == pattern || strings.HasSuffix(host, "."+pattern)`），禁止后缀撞前缀。
- IDNA：仓库无 `golang.org/x/net`（go.mod/go.sum 零命中），最小实现**拒绝非 ASCII host**（fail closed）；`ToASCII` 等价性作为 DEC/依赖项单列，不静默放宽。
- 生产 seed：**默认空表**。若要恢复 GHCR→CDN，须按 `redirect-trust-allowlist.md:39-43` 逐字段补 `source_id`（candidate 条目必须带真实 Node id，证据文件未给）后由主控裁定；不建议在本决策内臆造 source_id。此项列为 DEC 阻塞（见风险 R1）。

## 三、改动文件清单（最小集）
- 新增：`internal/v2auth/registry_identity.go`、`internal/v2auth/registry_identity_test.go`、`internal/gateway/redirect_classify.go`、`internal/gateway/redirectstate.go`、`internal/redirecttrust/redirecttrust.go`、`internal/redirecttrust/redirecttrust_test.go`、`internal/store/redirect_classify_test.go`。
- 修改：`internal/v2auth/identity.go`（+RedirectExternal kind）、`internal/gateway/gateway.go`（identity/initial snapshot 写入、applyRedirectPolicy 重写、recheckRedirectPolicy 收敛）、`internal/store/policy.go`（ClassifyEndpointOrigin）、`internal/metrics`（untrusted counter，若无现成注册点则复用现有 counter 模式）。
- 不改：schema、配置、`main.go`、`registryauth.go` Token 路径（R-04/R-10 不在本决策范围）、`docs/evidence/3.5.28/redirect-trust-allowlist.md` 原文。

## 四、测试（具名）
新增：
1. `internal/redirecttrust/redirecttrust_test.go::TestRedirectTrustEmptyTableFailsClosed` — 空表任意 B/C 拒绝。
2. `TestRedirectTrustKeyIsolation` — official/candidate、source_id、logical_host、kind 任一不同即不匹配；candidate 不继承 official。
3. `TestNormalizeRedirectHostRejectsIPUserinfoPortNonASCII` + `TestSuffixLabelBoundary` — 198.18.0.1、`[::1]`、`:8443`、userinfo、非 ASCII 拒绝；`notcdn.example.com` 不得匹配 `cdn.example.com`。
4. `internal/v2auth/registry_identity_test.go::TestRegistryRequestIdentityInvariants` — official/candidate 构造不变量、`Valid()`、context 往返、无 setter（反射断言字段私有）。
5. `internal/store/redirect_classify_test.go::TestClassifyEndpointOriginLifecycle` — 同 Node 三行 active/disabled/retired tombstone + 无行；Active 优先；`source_id<=0` fail closed。
6. `internal/gateway/redirect_classify_test.go::TestClassifyOrderOfficialOriginBeforeAllowlist` — O 先于 allowlist；同 Origin 命中 O 不查 allowlist。
7. `TestClassifyCandidateDisabledAndRetiredDistinct` — disabled/retired 错误码/文案可区分，且不回退 Node 解析。
8. `TestClassifyUntrustedUnknownFailsClosed` — 无 allowlist、无 Endpoint → `redirect_target_untrusted` + ErrPolicyMissing。
9. `internal/gateway/redirect_r13_test.go::TestOfficialRedirectRestoresInitialSnapshot` — 官方跨 Origin 回到 initial Origin 时，下一跳 context 的 EndpointID/EndpointGen/PolicyGen/CredGen 等于首跳 initial 快照。
10. `TestOfficialBCClassClearsPolicy` — B/C 目标 `WithoutPolicy` + no-reauth。
11. `TestMissingRegistryRequestIdentityFailsClosed` — 无 identity 直接 ErrPolicyMissing，不 fallback 到 host 推断。

需更新（旧行为与新 fail-closed 冲突，必须改断言而非放宽）：
- `internal/gateway/g2_redirect_test.go:81-98 TestR01_OfficialCrossOriginRedirectStripsAndMarksNoReauth` → 改为无 allowlist 条目时拒绝 `redirect_target_untrusted`；另加一条注入测试条目后放行且清头/no-reauth。
- `internal/gateway/redirect_policy_test.go:124-174 TestApplyRedirectPolicyCDN*`、`:195-246 TestRedirectCDN302Fixture`、`:249+ TestOpenUpstreamCDN302` → 注入测试条目（或改为断言拒绝）；`TestApplyRedirectPolicyRegistryCrossHostStripsAuth:160-174` 改为官方跨 Origin 且非 initial Origin 走 allowlist/O 判定。
- `internal/gateway/redirect_policy_test.go:57-122 TestRecheckRedirectPolicy*` → 改为分类返回快照写回的断言，或删除并由 `redirect_classify_test` 覆盖。
- `internal/v2auth/redirect_origin_test.go` → 补 `RedirectExternal` 分支（GET/HEAD、HTTPS、5 跳、StripAuth、未知 kind fail closed）。

全量验证命令：`go vet ./...`、`go test ./... -count=1`、`go test -race ./... -count=1`（环境 Go 1.27.3、GOTOOLCHAIN=local、TMPDIR=/tmp）。

## 五、风险
- R1（最高）：空 allowlist 会让真实 GHCR→CDN/blob 跨域拉取全部失败（`redirect_target_untrusted`），等同 R-06 的 fail-closed 前提；生产恢复必须补 evidence+source_id 并走 DEC，不能在本修复内静默放行。
- R2：`plan.LogicalUpstream` 可能带 path/非默认端口；O 判定必须用 `endpoint.FromURL` 后的完整 Origin，否则 O 永不命中、误落 B/C。
- R3：GW-02 冻结裁定（候选源只允许同 Origin）与 R-03 的 A 类（当前 Node Endpoint，含其他 Endpoint）存在张力；本方案保守取「候选 A 仅同 Origin」，跨 Origin active Endpoint 拒绝，需 DEC 确认。
- R4：IDNA 无依赖，非 ASCII 直接拒绝；若后续要求 Unicode 等价匹配，必须先加 pinned `golang.org/x/net/idna` 并补测试，否则存在 homograph/大小写绕过面。
- R5：每跳新增 DB 生命周期查询（ClassifyEndpointOrigin）+ allowlist 查表；SQLite 同连接查询可接受，但需关注 redirect 链高频场景的延迟与连接复用。
- R6：新 kind `RedirectExternal` 若被未知调用方传入会走 default fail closed——这是预期，但需确认没有第三方直接调用 `RedirectPolicy` 传自造 kind。
- R7：`metrics` 新 counter 若未注册会 panic/静默丢点，需按 `internal/metrics` 现有注册方式补齐。
- R8：最小方案未实现完整 hop ledger（S-43 `WithHopState` 只读累积）；identity+initial snapshot 已覆盖本决策四缺口，但 hop 级审计需后续补。

## 六、DEC/未闭合（不得自行推进）
1. allowlist 生产 seed：空表 vs 按 `redirect-trust-allowlist.md` 补 GHCR 条目（需 candidate source_id）。
2. IDNA：加依赖 vs 非 ASCII fail closed。
3. 候选 A 是否允许跨 Origin Endpoint（GW-02 vs R-03）。
4. 完整 hop state ledger（S-43）是否纳入本决策或拆 G3。
5. 本报告不构成批准/实施授权；R-03/R-06/R-07/R-13 仍为 OPEN_G2，CLOSED 仅由独立复核确认。
