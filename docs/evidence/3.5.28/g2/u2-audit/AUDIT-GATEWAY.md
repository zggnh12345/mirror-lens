# G2-U2 Gateway / Trust / Token 六项审计（只读）

- 仓库：`/opt/data/cache/scratch/3.5.27-impl`
- 分支：`feat/3.5.28-g2`
- HEAD：`dc42e6376211dcbf17c5ebd72f40e48dfaba86dc`（文档提交）
- 生产代码基线：`ca97e608b0ab56bea3bd2ce36568d3366500d7ec`（`ca97e60`）
- 审计对象：`GW-03`、`GW-04`、`GW-05`、`TP-03`、`R-04`、`R-05`
- 方式：只读静态审计 + 单包定向测试；未修改仓库，未提交，未切换分支
- 定向测试：`TMPDIR=/tmp GOTOOLCHAIN=local go test ./internal/gateway ./internal/v2auth ./internal/store -run 'TestGW0|TestClassify|TestR0|TestRedirect|TestRegistryAuth|TestSetSourceTrusted|TestUpdateRelayPin|TestTokenCache|TestBearerTransport' -count=1`，`EXIT=0`，三包 `ok`；原始输出 `/tmp/u2-gw-tests.log`
- 未运行全量 `go test ./...` / `-race ./...`；未做真实 DNS/TLS/重定向链验证

## 0. 结论摘要

| ID | 判定 | 生产代码缺口 | 证据缺口 | 语义/BLOCKED |
|---|---|---|---|---|
| GW-03 | **已修** | 无 | 无 `TestGW03` 具名测试；台账仍写 `OPEN_G2` | 无 |
| GW-04 | **部分修** | 未发现（A 类快照字段与下一跳绑定均已实现；A 跨 Origin 按 D3=4 维持拒绝） | **缺 `TestGW04`**；分类+解析仍是两次查询，未合并为单一 Store helper | 无；A 跨 Origin 属已裁决 D3=4 范围限制 |
| GW-05 | **部分修** | **有**：`RedirectHopState` 缺失时未 fail closed，仍落回 `PolicyFromContext`；保留 `IsNoReauth` 旧兼容分支 | S-32a/b/c 未按 §5.7.2 全量落地 | 仅内部契约收紧，不涉 Schema/凭据字段，不标 BLOCKED |
| TP-03 | **部分修** | **有**：同 Host 重新勾选仍复用旧 pin/IP；历史空 `pin_host` 但有旧 IP 的行会复用旧 IP | 无 `TestTP03` | **BLOCKED**（凭据目的地语义：同 Host 复用是否允许） |
| R-04 | **已修** | 无（所有可达跨 Origin 路径均清 Cookie；Token 跨 Origin 已被策略拒绝） | 无 `TestR04` 命名证据；`registryauth.go` Token 回调未显式清 Cookie（纵深，不可达） | 无 |
| R-05 | **部分修** | 生产装配已独立 Guard/Transport/连接池；`TokenGuard==nil` 时回退共享 Gateway Guard 配置 | 无 Token Transport/Guard 定向测试；`guardGen/transportGen` 仍为同一装配计数（R-10 范围） | 无硬阻塞；`nil` 回退属装配契约口径（见 §9） |

**本批硬 BLOCKED：仅 `TP-03` 的“同 Host 重新勾选是否必须重新确认”口径。** 其余五项均可在现有 FIP-009/010/011 已批准口径内实施，不需要新裁决。

---

## 1. GW-03 — 解析器缺少 Endpoint 能力时 HTTPS 候选回退 Node 结果

### 1.1 原始缺陷原文

- `docs/evidence/3.5.28/gateway-policy-callgraph.md:54-59`（GW-03，P1，CONTRADICTION）：
  - “`internal/gateway/gateway.go:788-793` 仅在 `target` 为 HTTP 时返回 `ErrPolicyMissing`；当 `TargetPolicyResolver` 类型断言失败且 `target` 为 HTTPS 时，继续使用 `:771` 的 Node 级 `p`。”
  - 方向：“能力缺失时一律失败关闭，与 scheme 无关。”
- 汇总登记：`docs/evidence/3.5.28/g0-findings.md:72`（GW-03～GW-05 一并列出）。
- 台账：`docs/evidence/3.5.28/g2/G2-FINDINGS-MATRIX.md:46` 仍为 `OPEN_G2`、`未实施/未闭合`。

### 1.2 当前代码现状

- `internal/gateway/gateway.go:905` `withRegistryPolicy`。
- 候选源分支 `internal/gateway/gateway.go:955-978`：
  - `:959-962` `target == nil` → `ErrPolicyMissing` + `policy_endpoint_resolution_required`；
  - `:963-967` `TargetPolicyResolver` 类型断言失败 → 同样失败关闭；
  - `:968-975` `ResolveTarget` 失败 → `ErrPolicyMissing`。
- 该分支**不再按 scheme 区分**，HTTPS 候选与 HTTP 候选走同一门禁；官方 `sourceID==0` 分支 `:930-954` 才允许先 `Resolve`，且 `target!=nil` 时仍会用 `ResolveTarget` 覆盖（`:941-953`）。
- 候选路径已无任何 Node 级 `Resolve` 回退；剩余 `Resolve` 调用仅：官方分支 `internal/gateway/gateway.go:932`（允许，`sourceID==0`）、官方 stale 重解析 `internal/gateway/registryprivate.go:391`（`SourceID==0` 路径）、旧测试夹具 `internal/gateway/gateway.go:885`（`recheckRedirectPolicy`，生产不调用，`:844-847` 已注明）。
- 现有具名证据：`internal/gateway/gw01_policy_target_test.go:74-80` `TestGW01_ResolverWithoutTargetCapabilityFailsClosed`，使用 HTTPS target，断言 `ErrPolicyMissing` + `policy_endpoint_resolution_required`。

### 1.3 判定

**已修。** 生产代码满足“与 scheme 无关、能力缺失一律 fail closed”。台账 `OPEN_G2` 与代码事实不符，属状态/证据未流转，不是实现缺口。

### 1.4 与 R0.26 §5.7 的差距

- 对应 `docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md:1412`（规则 2：能力缺失返回 `ErrPolicyMissing`/`policy_endpoint_resolution_required`，不得回退 Node 结果）与 `:1414`（规则 4：Node 级结果用于拨号路径即 P0 旁路）。
- 代码无差距。唯一差距是**证据命名**：GW-03 的断言藏在 `TestGW01_*` 名下，台账无法据此关闭。
- 不涉及身份/凭据/Token/Schema 语义变化。

### 1.5 最小 diff 与具名测试

- 生产代码：**0 行**。
- 测试：新增 `internal/gateway/gw03_capability_test.go`（约 35 行）
  - `TestGW03_CandidateHTTPSResolverCapabilityFailsClosed`：`resolveOnlyPolicy` + `sourceID=9` + HTTPS target；断言 `errors.Is(err, v2auth.ErrPolicyMissing)`、错误文本含 `policy_endpoint_resolution_required`、`resolves==0`、`targets==0`。
  - 可与 `TestGW01_ResolverWithoutTargetCapabilityFailsClosed` 共用 fixture；保留旧测试不动。
- 台账：`G2-FINDINGS-MATRIX.md:46` 改 `FIXED_PENDING_REVIEW`，具名测试填 `TestGW03_*`、`TestGW01_ResolverWithoutTargetCapabilityFailsClosed`。
- 需改旧测试：无。

### 1.6 优先级（频率 × 后果 × 成本）

- 频率：1/5（仅自定义/降级解析器；生产 `main.go:295` 注入 `store.NewStorePolicy`，实现 `ResolveTarget`）。
- 后果：4/5（HTTPS 候选静默使用 Node 摘要，Endpoint 身份/代次丢失，凭据与 Realm 可能绑到 disabled/tombstone Endpoint）。
- 成本：0.5/5（纯测试）。
- 凭据泄露面：修复前，HTTPS 候选可能按 Node 级策略向错误 Endpoint 的 Realm 发送 Basic/Bearer；修复后无。
- 并发风险：解析器能力是装配期静态属性，无运行期竞态。

---

## 2. GW-04 — Redirect 复核不绑定目标 Endpoint 身份与明文授权

### 2.1 原始缺陷原文

- `docs/evidence/3.5.28/gateway-policy-callgraph.md:61-66`（GW-04，P1，CONTRADICTION）：
  - “`internal/gateway/gateway.go:736-746` 只比较 `SourceID/CredGen`；没有保留 `EndpointID`、`EndpointGen`、`PolicyGen`、`AllowPlainHTTP`、`SourceOrigin`，也没有把目标快照写入下一跳 Context。”
  - 方向：“Redirect 使用 `ResolveTarget(..., to)` 并把返回快照绑定到下一跳；旧策略不得参与目标 Realm 认证。”
- 台账：`docs/evidence/3.5.28/g2/G2-FINDINGS-MATRIX.md:48`，`PARTIAL_PENDING_REVIEW`，具名测试写 `TestGW02_*; TestGW04 待补`。
- 执行队列：`docs/evidence/3.5.28/g2/G2-EXECUTION-QUEUE.md:20` “`GW-04` 补 `TestGW04`”。

### 2.2 当前代码现状

- 候选 A 分类与目标解析：`internal/gateway/redirect_classify.go:73-120`
  - `:81-88` 必须先通过 `ClassifyEndpointOrigin(sourceID, to.Origin())`；
  - `:89-99` disabled/retired/unknown 分别失败关闭；
  - `:103-107` `TargetPolicyResolver.ResolveTarget(ctx, sourceID, p.LogicalHost, to)`；
  - `:111-113` 分类结果与解析结果的 `EndpointID/EndpointGen` 不一致 → 失败关闭。
- 下一跳绑定：`internal/gateway/redirect_classify.go:123-151` `bindRedirectTarget`；A/O 分支 `:129-133` 执行 `WithPolicy(target.Snapshot).WithSnapshot(target.Snapshot)`，并 `Validate()` 后写入 Context + 共享链（`v2auth/redirect_state.go:236-265`）。
- 字段一致性：`internal/gateway/redirect_classify.go:153-162` `sameEndpointPolicy` 比较 `EndpointID/EndpointGen/CredGen/CredGenKnown/PolicyGen/AllowPlainHTTP/SourceOrigin`；调用点 `internal/gateway/gateway.go:835-837`。
- 目标快照确实成为下一跳策略：`RedirectChainStateFromContext` → `PolicyFromContext` 的 `RedirectStageRedirect` 分支（`internal/v2auth/policy.go:217-231`）；现有 `TestRedirectChainHolderSurvivesNextHop`（`internal/gateway/redirect_c2_test.go:182-209`）只断言 `EndpointGen/SourceID`，未覆盖 `PolicyGen/AllowPlainHTTP/SourceOrigin` 与旧策略清除。
- 现有部分证据：
  - `internal/gateway/g2_redirect_test.go:109-127` `TestGW02_CandidateSameOriginBindsTargetSnapshot`（仅断言放行/调用次数/Gen 漂移拒绝）；
  - `internal/gateway/redirect_c2_test.go:74-92` `TestClassifyRedirectTargetCandidateActiveBindsTargetSnapshot`（断言 `EndpointID/EndpointGen/SourceOrigin` 写回）。

### 2.3 判定

**部分修（实现已到位，证据未到位）。** 任务书要求的六个字段、下一跳快照替换、旧策略清除均已在生产路径实现；缺的是 **`TestGW04`**，因此无法独立证明 `PolicyGen`、`AllowPlainHTTP`、`SourceOrigin`、`EndpointID` 漂移与“下一跳只读目标快照”四条语义。

残余实现层小缺口（不构成 P1）：分类 `ClassifyEndpointOrigin` 与解析 `ResolveTarget` 是两次独立查询，不是任务书 `:1500` 所说的“单一 Store helper”；当前靠 `EndpointID/EndpointGen` 复比兜底，若 Store 侧出现“状态变化但 gen 未 bump”的违约才会漏。建议在 GW-04 测试中用 gen 漂移覆盖，不新增生产改动。

### 2.4 与 R0.26 §5.7 的差距

- 对应 `R0.26:1499`（A 类保留 `EndpointID/EndpointGen/PolicyGen/LogicalHost/AllowPlainHTTP/SourceOrigin`）与 `:1586`（`WithHopState(... Class=A, Policy=&targetSnapshot, Snapshot=&targetSnapshot)`）。
- 代码满足字段保留与快照写回；`LogicalHost` 由 `ResolveTarget` 的 `host` 参数固定为 `p.LogicalHost`（`redirect_classify.go:100-107`），未单独复比，但不会漂移。
- **A 类跨 Origin 分支的范围限制**：`R0.26:1588` 要求 A 跨 Origin 先清旧 `Authorization`/`Cookie` 再按目标 Realm 认证；但 `docs/evidence/3.5.28/g2/decisions/REDIRECT-RULING.md:38,55` 已由所有者裁决 **D3=4：维持 GW-02 候选跨 Origin 拒绝，只增加观测**。当前 `gateway.go:802-829` 的拒绝是已裁决的批次范围限制，不是 GW-04 实现遗漏；若未来 D3 改判，GW-04 必须重新打开并补跨 Origin 绑定测试。
- 差距：无 `TestGW04`；两次查询未合并（§5.7 “单一 Store helper”）；A 跨 Origin 属 D3=4 范围限制。
- 不涉及身份/凭据/Token/Schema 语义变化；本项剩余为测试补证。

### 2.5 最小 diff 与具名测试（GW-04 明确缺 `TestGW04`）

- 生产代码：**0 行**（除非 `TestGW04` 暴露新缺口）。
- 测试：扩展 `internal/gateway/g2_redirect_test.go` 的 `gwTargetResolver`（增加 `policyGen/credGen/allowPlain/sourceOrigin` 可配字段，约 10 行），新增 **`TestGW04_RedirectBindsTargetEndpointIdentityAndPlainHTTP`**（约 130 行），子测试：
  1. `PolicyGen_drift`：旧快照 `PolicyGen=1`，目标 `2` → `ErrPolicyMissing`；
  2. `AllowPlainHTTP_drift`：旧 `false`，目标 `true` → `ErrPolicyMissing`；
  3. `SourceOrigin_drift`：旧 `https://old.example:443`，目标 `https://m.example:443` → `ErrPolicyMissing`；
  4. `EndpointID_drift`：`ClassifyEndpointOrigin` 返回 6，`ResolveTarget` 返回 5 → `ErrPolicyMissing`（覆盖 `redirect_classify.go:111-113`）；
  5. `NextHopUsesTargetSnapshot`：放行后从 `RedirectChainStateFromContext` 读 `Policy()`，断言 `EndpointID/EndpointGen/PolicyGen/CredGen/AllowPlainHTTP/SourceOrigin` 全等于目标快照，且旧 `CredGen/PolicyGen` 不残留。
- 需改旧测试：无需改；`TestGW02_CandidateSameOriginBindsTargetSnapshot` 保留为冒烟，`TestGW04` 作为关闭证据。
- 台账：`G2-FINDINGS-MATRIX.md:48` 改 `FIXED_PENDING_REVIEW`，具名测试填 `TestGW04_*` + `TestGW02_*`。

### 2.6 优先级（频率 × 后果 × 成本）

- 频率：2/5（候选源同 Origin 的 Manifest/Blob 重定向常见；跨 Origin 已在 GW-02 拒绝）。
- 后果：4/5（若快照未绑定，下一跳沿用旧 Endpoint 的 Realm/凭据代次/明文授权；`AllowPlainHTTP` 误用会把凭据发到 HTTP）。
- 成本：1/5（纯测试）。
- 凭据泄露面：旧策略参与目标 Realm 认证 → 旧 Basic/Bearer 或旧 Token cache key 被复用；目标为 HTTP 时还可能把凭据发到明文。当前实现已闭合。
- 并发风险：分类与解析之间 Endpoint 状态可变化；`:111-113` 的 gen 复比是当前唯一线性化保障。测试应覆盖 gen 漂移；若要彻底消除 TOCTOU，需把分类+解析合并为单事务 helper（非本项最小 diff）。

---

## 3. GW-05 — `RoundTrip` 缺少不可伪造的逐跳状态与 no-reauth 短路

### 3.1 原始缺陷原文

- `docs/evidence/3.5.28/gateway-policy-callgraph.md:68-73`（GW-05，P1，CONTRADICTION）：
  - “`internal/gateway/registryprivate.go:181-190` 首跳直接读取 `PolicyFromContext`，缺失返回 503；`:242`、`:288` 在收到 401/403 后可继续取 Token 并重发；`:334-338` `sendBearer` 直接走 `t.base`。代码中没有 `RedirectHopState`，也没有 B/C 类的 no-reauth 判断。”
  - 方向：“引入逐跳状态并在 `RoundTrip` 入口优先短路；B/C 清策略、清 Authorization/Cookie、禁止重新认证。”
- 台账：`G2-FINDINGS-MATRIX.md:47` 仍为 `OPEN_G2`（与代码事实不符）。
- 历史复核：`docs/evidence/3.5.28/g2/g1-postreview/REVIEW-G1-C.md:82` 已指出“no-reauth 已部分实现，但不能代替 GW-05 关闭”。

### 3.2 当前代码现状

- 逐跳状态载体：`internal/v2auth/redirect_state.go:90-208`；链共享：`:212-265`；私有 key：`:210`、`:234`（外部包不可构造 key）。
- 写入：`internal/gateway/redirect_classify.go:123-151`；起点写入：`internal/gateway/gateway.go:1039-1042`。
- `RoundTrip`：`internal/gateway/registryprivate.go:197-223`
  - `:202-206` 有状态则先 `Validate()`，非法 → 503；
  - `:207-212` `NoReauth()` → 删 `Authorization`/`Cookie`，**只调用一次** `t.base.RoundTrip`，直接返回（含 401/403），不读策略、不取 Token；
  - `:213-218` **旧兼容分支**：只有 `IsNoReauth(ctx)` 标记、没有 `RedirectHopState` 时，同样清头直通；
  - `:219-223` 无状态时**直接** `PolicyFromContext`，缺失才 503。
- 认证流程在 `:224-359`：匿名首请求 → 401/403 → Challenge → `authSnapshot` → Basic 或 Token；`sendBearer` `:367-372` 走 `t.base`。
- 现有具名证据：
  - `internal/gateway/g2_redirect_test.go:146-186` `TestRegistryAuthTransportHopStateNoReauthSkipsTokenFetch`（状态 + no-reauth + 401 只一次 + 不写 Token cache）；
  - `internal/gateway/g2_redirect_test.go:188-214` `TestR02_NoReauthSkipsTokenFetch`（仅 `WithNoReauth`，无状态）；
  - `internal/v2auth/c1_identity_state_test.go:181-226` `TestRedirectHopStateValidationAndRoundTrip`、`TestRedirectHopStateRejectsInvalidNoReauthCombinations`。

### 3.3 判定

**部分修。** 任务书要求的三段顺序“状态校验 → no-reauth 短路 → 读 Policy”已经实现，B/C 的单次匿名短路也已实现。剩余两个明确缺口：

1. **状态缺失未 fail closed**：`:219` 在无 `RedirectHopState` 时继续读策略并进入认证流程，与 `R0.26:1620-1626` 的“缺失/类型错误/阶段或跳数不一致 → fail closed”冲突。生产主路径 `withRegistryPolicy` 都会写 Initial 状态（`gateway.go:1039-1042`），因此这是**内部契约/旧调用方**缺口，不是当前可利用的线上漏洞；但 S-32a/b/c 要求“G2 必须实现并执行”，当前未满足。
2. **旧 `IsNoReauth` 兼容分支**：`:213-218` 允许没有逐跳状态的请求凭一个 bool 进入 no-reauth。该 bool 的 key 也是包私有（`v2auth/hop.go:5`），不是网络可伪造；但它绕过了“状态必须存在且自洽”的校验，属于 §5.7 明确禁止的兼容路径。

### 3.4 与 R0.26 §5.7 的差距

- 对应 `R0.26:1620-1626`（顺序与缺失 fail closed）、`:1594`（B/C 不 `ResolveTarget`、不取 Token）、`:1602`（B/C 清 `Authorization`/`Cookie`）、`:1680`（跨 Origin 清头）。
- 已满足：no-reauth 先于 `PolicyFromContext`；只发一次匿名；401/403 原样返回；不取 Token；状态自洽校验（`Validate` 覆盖 Stage/Hop/Class/Policy/Snapshot/noReauth/cleared/basis）。
- 未满足：状态缺失 fail closed；旧 `IsNoReauth` 兼容。
- 语义影响：仅收紧“无状态 Registry 请求是否允许认证/取 Token”的内部契约；生产所有拨号路径都经 `withRegistryPolicy` 写状态（`gateway.go:1837`、`stream.go:349`、`stream.go:1097`、`parallel.go:1001`、`registry.go:462`、`watch.go:465`、`registryprivate.go:629`），**不改变外部身份/凭据/Schema**。不标 BLOCKED；若所有者要求保留旧兼容，则应把它登记为 DEC 例外，而不是默认行为。

### 3.5 最小 diff 与具名测试

- 生产代码：`internal/gateway/registryprivate.go` `RoundTrip`，约 **10-15 行**：
  - 把 `:202-218` 改为：`st, ok := RedirectHopStateFromContext`；`!ok` → `metrics.AuthIdentityMissing()` + 503 `auth_policy_missing`；`Validate` 失败 → 同；`NoReauth` → 单次匿名。
  - 删除 `else if v2auth.IsNoReauth(...)` 兼容分支（或仅在 `st` 缺失且显式 `IsNoReauth` 时也 fail closed，保留函数但不再放行）。
- 测试新增（`internal/gateway/gw05_hopstate_test.go`，约 90 行）：
  - `TestGW05_MissingHopStateFailsClosed`：Registry + `WithPolicy` + 无状态，断言 503、`base` 0 次、`X-ML-Error=auth_policy_missing`；
  - `TestGW05_InitialHopStateAllowsAuth`：Initial 状态 + 策略，匿名 401 → Token → 200，证明正常首跳不被误杀；
  - `TestGW05_InvalidRedirectStateFailsClosed`：Redirect/CDN 缺 `NoReauth/Cleared/Basis` → 503，`base` 0 次；
  - `TestGW05_LegacyNoReauthWithoutStateFailsClosed`：仅 `WithNoReauth` 不再放行（替换 `TestR02` 的旧语义）。
- 需改旧测试（关键）：
  - `internal/gateway/g2_redirect_test.go:188` `TestR02_NoReauthSkipsTokenFetch`：改为构造 Redirect/CDN hop state（`WithNoReauth().WithCleared().WithBasis(...)`），或保留为“旧标记已失效”的反向断言；
  - `internal/gateway/registryauth_test.go` 中所有 `WithPolicy + RoundTrip` 用例（`:59`、`:96`、`:142`、`:191`、`:419`、`:441`、`:465`；`:121` 无策略仍应 503，`:404` 非 Registry 直通，均不需状态）需在策略外再包一层 Initial hop state；建议加测试 helper `withInitialHop(ctx, p)`，约 6 行；
  - `internal/gateway/privateauth_test.go:474,623,742` 三处 `WithPolicy` 的 RoundTrip 用例同样处理；
  - `internal/gateway/tokencache_reuse_test.go:37,86` 两处。
  - 估计旧测试改动约 12-13 处，共 30-45 行；不改生产夹具。
- 台账：`G2-FINDINGS-MATRIX.md:47` 改 `FIXED_PENDING_REVIEW`，具名测试填 `TestGW05_*`、`TestRegistryAuthTransportHopStateNoReauthSkipsTokenFetch`。

### 3.6 优先级（频率 × 后果 × 成本）

- 频率：2/5（生产主路径都有状态；缺口集中在旧调用方/未来新增路径/测试）。
- 后果：5/5（若某条 B/C 或旧路径漏写状态，`RoundTrip` 会重新认证并把源 Realm Token 发给 CDN/外部 Host；这是原 R-02 的 P0 泄露链）。
- 成本：2/5（10-15 行生产 + 12-13 处测试夹具）。
- 凭据泄露面：修复前，无状态请求可走 `authSnapshot`/`tokens.get`/`sendBearer`；修复后，无状态一律 503，B/C 永远不取 Token。
- 并发风险：`redirectChain` 用 `sync.RWMutex`（`redirect_state.go:215-232`），逐请求链顺序执行，无共享写竞态；`Context` 写入是请求本地 `*r = *r.WithContext`，安全。

---

## 4. TP-03 — 取消信任保留 pin，重新勾选直接复用旧 pin/IP

### 4.1 原始缺陷原文

- `docs/evidence/3.5.28/trust-pin-audit.md:44-49`（TP-03，P1，CONTRADICTION）：
  - “`internal/store/trusted.go:128` 取消时只写 `trusted=0`，不清 `pin_host/pin_ipv4/pin_ipv6`；重新勾选 `:122-126` 因 `pin_host != ''` 不更新，旧 IP 原样复用。”
  - 对照 `R0.26:1033-1035`。
- 台账：`G2-FINDINGS-MATRIX.md:52` 仍为 `OPEN_G2`、`未实施`（与当前代码部分实现不符）。
- 旁证：`docs/evidence/3.5.28/g2/g3c-review/REVIEW-G3C-B.md:24` 已注意到 `trusted.go:156-163` 对 Host 不一致会清 IP + `needs_reconfirmation`，但未据此关闭 TP-03。

### 4.2 当前代码现状

- `internal/store/trusted.go:135-165` `SetSourceTrusted`：
  - `:136-138` `on=false` 仅 `UPDATE sources SET trusted = 0`，**保留** `pin_host/pin_ipv4/pin_ipv6/pin_state`；
  - `:140-147` 用 `SourceRouteOrigin(id)` 取当前可路由 Origin；不可路由 → `(false,nil)`，不开启信任；
  - `:148-155` 读历史 `pin_host`；
  - `:157-161` `cur != "" && !EqualFold(cur, want)` → `trusted=1, pin_host=want, pin_state='needs_reconfirmation', pin_ipv4='', pin_ipv6='', pin_confirmed_at=0, pin_grace_until=0`；
  - `:162-164` 否则（`cur==""` 或同 Host）→ `trusted=1`，只在 `pin_host==''` 时回填 `want`，**不动旧 IP、不清 `pin_state`**。
- 读取侧：`internal/store/trusted.go:56-75` `ListTrustedRelays` 对每个 trusted=1 行重新取路由 Origin，`PinHost` 为空或与当前 Host 不一致时**仅内存**置 `needs_reconfirmation` 并清空 IP（`:70-74`）；DB 不变。
- 消费侧：`internal/gateway/pin.go:67-81` `pinUsable` 对 `expired/needs_reconfirmation/source_not_routable/""` 返回不可拨；`internal/gateway/private.go:123-139` `tryTrusted` 跳过不可用项。
- 自动推进：`internal/api/relay_pin.go:44-101` `ensurePins` 对 `needs_reconfirmation`（落入 default）会重新解析 `PinHost` 并 `SetRelayPin(id,"pending",...)`（`:77-84`）；`internal/api/trusted_api.go:17-35` `syncTrusted` 在每次 PATCH 后调用它。**即 Host 变化分支的“重新确认”是自动重钉，不是用户显式确认**。

### 4.3 判定

**部分修。** 已修部分：取消后 `trusted=0` 使其从 `ListTrustedRelays` 消失（`WHERE trusted=1`），网关侧 fail closed；Host 变化时清空旧 IP 并置 `needs_reconfirmation`。

仍存在的复用路径：

1. **同 Host 重新勾选**：`cur == want` 走 `:162-164`，`pin_ipv4/pin_ipv6` 原样保留、`pin_state` 仍是 `confirmed`；下一次 `ListTrustedRelays` 不会标 `needs_reconfirmation`，`pinUsable` 直接可用 → **旧 pin/IP 被下一次勾选直接复用**，违反 `R0.26:1034` 的字面要求。
2. **历史空 `pin_host` 但有旧 IP 的行**：`cur==""` → `:162-163` 回填 `pin_host`，但不清旧 IP、不改 `pin_state`；若旧 `pin_state='confirmed'`，回填后 `ListTrustedRelays` 的 Host 比较通过，`pinUsable` 立即用旧 IP → 旧 IP 被套到当前 Host。这违反“历史空 pin 不得用 `base_url` 回填后直接放行”的同一族约束（TP-01/TP-03 交叉）。
3. **无显式确认**：Host 变化虽置 `needs_reconfirmation`，但 `syncTrusted → ensurePins` 立刻用新 Host 重新解析并写 `pending`，用户没有“确认新 Host”的动作，也没有独立授权记录（后者属 TP-05）。TP-03 本身只要求“不得直接复用旧 pin/IP”，建议本轮先闭合复用，不扩到确认 API。

### 4.4 与 R0.26 §5.7 的差距

- `R0.26:1033`（`trusted=0` 立即 fail closed）：满足（读取侧过滤 + `pinUsable`）。
- `:1034`（保留历史但不得被下一次勾选直接复用）：**未满足**（同 Host、历史空 pin 两条路径）。
- `:1035`（Host 不一致必须走重新确认，不得因 `pin_host != ''` 跳过）：代码会清 IP + `needs_reconfirmation`，但“确认”被 `ensurePins` 自动完成；复用风险已消除，确认语义仍弱。
- 语义：涉及**凭据目的地**（PAT 会发往 `pin_ipv4/pin_ipv6`）。把“同 Host 重新勾选”从“复用旧 IP”改为“清空并重新确认”会改变用户可见行为与凭据出站目的地，属于需要所有者确认的语义变更 → **BLOCKED**。`pin_state` 是既有 TEXT 列（`internal/store/trusted.go:24`），方案 A 不需要 Schema/迁移。

**选项（TP-03 同 Host 复用口径）：**

- **A（推荐，按任务书字面）**：任何 `trusted 0→1` 且存在历史 pin IP（`pin_ipv4` 或 `pin_ipv6` 非空）时，一律清空 IP、`pin_state='needs_reconfirmation'`、`pin_confirmed_at=0`；首次信任（无历史 IP）保持现状，让 `ensurePins` 走 TOFU。凭据不会再发往旧 IP；同 Host 也需重新解析。
- **B（现状最小）**：仅 Host 不一致时清空；同 Host 复用旧 IP 视为“TOFU 续用”，需修订 `R0.26:1034` 或登记 DEC 例外。凭据仍可能发往旧 IP（同 Host 下风险较低）。
- **C（最严，扩范围）**：A + 新增显式确认 API（`pin_confirm`），确认后才写 `pin_confirmed_at` 并允许拨号；属 TP-05，成本最高。

本报告建议 **A**；在所有者选定前，TP-03 标 **BLOCKED**，不进入立即实施白名单。

### 4.5 最小 diff 与具名测试

- 生产代码：`internal/store/trusted.go` `SetSourceTrusted`，方案 A 约 **12-18 行**（建议用 `beginImmediate` 包住 `SELECT pin_host,pin_ipv4,pin_ipv6` + `UPDATE`，与 EP-003 事务风格一致；若不做事务，至少单条 `UPDATE ... CASE` 合并判断）。
  - 逻辑：`hasHistoryIP := pin_ipv4!="" || pin_ipv6!=""`；`hostChanged := cur!="" && !EqualFold(cur,want)`；`hasHistoryIP || hostChanged` → 清 IP + `needs_reconfirmation`；否则保持首次信任路径（`pin_host` 为空才回填）。
- 测试（`internal/store/relay_pin_test.go` 扩展，约 90 行）：
  - `TestTP03_CancelTrustKeepsHistoryButUnusable`：`UpdateRelayPin` 置 confirmed → `SetSourceTrusted(false)` → `ListTrustedRelays` 不含该行；直接 SQL 断言 `pin_host/pin_ipv4/pin_ipv6` 仍在（历史保留）。
  - `TestTP03_RecheckSameHostClearsHistoricalPin`：取消后同 Host 再勾选 → `pin_state='needs_reconfirmation'`、两族 IP 为空；该用例在当前代码上应 **RED**。
  - `TestTP03_RecheckHostChangeClearsPinAndNeedsReconfirmation`：改 `source_endpoints.origin` 后勾选 → 旧 IP 清空、`pin_host` 为新 Host、`needs_reconfirmation`（当前已通过，作回归）。
  - `TestTP03_LegacyEmptyPinWithOldIPNotReused`：手工造 `trusted=1,pin_host='',pin_state='confirmed',pin_ipv4='1.1.1.1'` → 取消/再勾选后不得直接可用；当前应 **RED**。
- 需改旧测试：`TestSetSourceTrustedRecordsHost`（`relay_pin_test.go:9-34`）必须保持“首次信任 `PinState==""`”；方案 A 只在“历史 IP 存在”时清，不会破坏它。`TestTrustedWhitelistUsesExistingSources`、`TestUpdateRelayPinConfirmed` 不受影响。
- 台账：`G2-FINDINGS-MATRIX.md:52` 改 `FIXED_PENDING_REVIEW`（裁决 A 后），具名测试填 `TestTP03_*`。

### 4.6 优先级（频率 × 后果 × 成本）

- 频率：2/5（管理员取消/重勾信任；不是用户流量路径）。
- 后果：3/5（PAT 发往旧 pin IP；同 Host 时目的地 Host 不变，风险有限；历史空 pin + 旧 IP 的组合更危险但需老库）。
- 成本：2/5（12-18 行 + 4 个测试）。
- 凭据泄露面：`pin_ipv4/pin_ipv6` 是私有中转的唯一拨号目标；复用旧 IP 等于把 PAT 发到用户已取消信任时的地址。Host 变化分支已清空，主要剩余是同 Host 与历史空 pin。
- 并发风险：`SetSourceTrusted` 的 `SELECT pin_host` 与 `UPDATE` 不在同一事务；与 Endpoint 改址/并发 PATCH 交错时 `want` 可能过期。建议 `BEGIN IMMEDIATE`；当前 API 单管理员操作，实际竞态频率低。

---

## 5. R-04 — Registry 跨 Origin 不清 Cookie；Token Redirect 从不清 Cookie

### 5.1 原始缺陷原文

- `docs/evidence/3.5.28/redirect-auth-audit.md:151`（R-04，P1）：
  - “Registry 跨 Origin 重定向不清 `Cookie`；Token Redirect 从不清 `Cookie`。”
  - 证据（旧基线）：`internal/gateway/gateway.go:701-706`；`internal/gateway/registryauth.go:243-249`。
  - 对照：`R0.26:1680`（任何跨 Origin 重定向清 `Authorization` 和 `Cookie`），另见 `:1588`、`:1602`。
- 台账：`G2-FINDINGS-MATRIX.md:63`，`PARTIAL_PENDING_REVIEW`，具名测试 `TestR01_*`。

### 5.2 当前代码现状

- Registry 官方 O 分支：`internal/gateway/gateway.go:762-776`
  - `:770-772` `d.StripAuth` → 删 `Authorization`；
  - `:773-775` `!sameOrigin` → 删 `Cookie`；
  - O 类只可能在 `to.Origin()==rid.OfficialOrigin()` 时产生（`redirect_classify.go:49-68`），因此 O 分支的 `!sameOrigin` 实际就是 **B→O 回官方**。
- CDN 分支：`gateway.go:777-796`，`:785` 无条件 `r.Header.Del("Cookie")`；`:782-784` 按 `StripAuth` 删 `Authorization`。
- 候选跨 Origin：`gateway.go:802-829` 直接拒绝（`GW-02.candidate_cross_origin_deny`），不会转发 Cookie。
- Token 重定向：`internal/gateway/registryauth.go:240-253`
  - `:244` `v2auth.RedirectPolicy(RedirectToken, GET, from, r.URL, len(via))`；
  - `:248-250` 非同 Host/同 Scheme 才删 `Authorization`，**没有删 `Cookie`**；
  - 但 `v2auth.RedirectPolicy` 的 Token 分支 `internal/v2auth/identity.go:451-464` 明确“只允许同源”，跨 Origin 直接返回错误；且 `fetchToken` 用 `http.NewRequestWithContext` 新建请求（`registryauth.go:232-236`），只设 `User-Agent`/可选 Basic，**从不携带 Cookie**。
- 现有回归证据：
  - `internal/gateway/redirect_c2_test.go:161-180` `TestOfficialBackToOriginStripsHeaders`（B→O 清 Authorization+Cookie）；
  - `internal/gateway/redirect_c3_test.go:67-68`（CDN 清 Authorization/Cookie）；
  - `internal/gateway/d3_cross_origin_observation_test.go:54,98`（候选跨 Origin 拒绝，观察不到 `SECRET-COOKIE`）。
  - 没有以 `TestR04` 命名的测试。

### 5.3 判定

**已修。** 所有**可达**的跨 Origin 路径都清理 Cookie：
1. 官方→CDN：`:785` 无条件清；
2. B→O：`:773-775` 清；
3. 候选跨 Origin：直接拒绝，不产生转发；
4. Token 跨 Origin：`RedirectPolicy` 拒绝，且 Token 请求本身无 Cookie。

Token 回调未显式 `Del("Cookie")` 是**纵深缺口**，不是泄露路径：不存在携带 Cookie 的 Token 请求，也不存在被允许的跨 Origin Token 重定向。台账 `PARTIAL` 属证据未流转；建议补 `TestR04` 命名证据，而不是改生产代码。

### 5.4 与 R0.26 §5.7 的差距

- `R0.26:1680`：满足（可达路径）。
- `:1588`（A 类跨 Origin 先清旧头）与 `:1602`（B/C 清 Authorization/Cookie）：A 类跨 Origin 当前被 GW-02 拒绝；B/C 由 `bindRedirectTarget → NoReauth → RoundTrip` 清头，且 CheckRedirect 已清。
- 不涉及身份/凭据/Token/Schema 语义变化。

### 5.5 最小 diff 与具名测试

- 生产代码：**0 行**（可选纵深：`registryauth.go:248-250` 增加 `r.Header.Del("Cookie")` 1 行；因 Token 跨 Origin 已被拒绝、请求无 Cookie，属 no-op，不建议为它改行为）。
- 测试（`internal/gateway/r04_cookie_test.go`，约 60 行）：
  - `TestR04_OfficialToCDNStripsCookie`：官方 O → allowlist CDN，预置 `Cookie: session=SECRET`，断言目标请求无 Cookie；可复用 `testTrust` + `officialRedirectFixture`。
  - `TestR04_BackToOfficialStripsCookie`：B→O，预置 Authorization+Cookie，断言两者均空（补 `TestOfficialBackToOriginStripsHeaders` 的 R-04 命名）。
  - `TestR04_TokenCrossOriginRedirectRejected`：`RedirectPolicy(RedirectToken, ...)` 跨 Origin 返回错误；证明“Token 跳不存在可清的跨 Origin Cookie”。
  - `TestR04_TokenRequestCarriesNoCookie`（可选）：`fetchToken` 的 `rt` 捕获首个请求，断言 `Cookie==""`。
- 需改旧测试：无；现有 C2/C3 测试保留。
- 台账：`G2-FINDINGS-MATRIX.md:63` 改 `FIXED_PENDING_REVIEW`/`CLOSED`（待独立复核），具名测试填 `TestR04_*` + `TestOfficialBackToOriginStripsHeaders`。

### 5.6 优先级（频率 × 后果 × 成本）

- 频率：1/5（跨 Origin 官方→CDN 常见，但 Cookie 清理已生效；Token 跨 Origin 不可达）。
- 后果：3/5（若漏清，`Plan.Header` 的 Cookie 会随重定向泄露到 CDN/外部 Host；`gateway.go:1864-1868` 证明 `Plan.Header` 可带 Cookie）。
- 成本：1/5（纯测试；可选 1 行纵深）。
- 凭据泄露面：Cookie 是会话凭据；当前所有可达跨 Origin 路径已清，无泄露。
- 并发风险：重定向头清理在 `CheckRedirect` 内对单请求顺序执行，无共享状态。

---

## 6. R-05 — Token Transport/连接池与 Gateway 共用；Token 跳无独立 Guard

### 6.1 原始缺陷原文

- `docs/evidence/3.5.28/redirect-auth-audit.md:152`（R-05，P1）：
  - “Token Transport/连接池与 Gateway 共用；Token 跳没有独立 Guard，只用 `RedirectToken` 3 跳与同 Origin 检查。”
  - 证据（旧基线）：`internal/gateway/registryauth.go:238-251`、`:286-289`；`internal/gateway/gateway.go:266-283`。
  - 对照：`R0.26:1355`“所有运行模式下始终独立 Token Guard + 独立 Token Transport + 独立连接池”。
- 台账：`G2-FINDINGS-MATRIX.md:64`，`PARTIAL_PENDING_REVIEW`，具名测试“Token Transport 定向测试”。
- 历史复核：`REVIEW-G1-C.md:81` 已确认“生产 TokenGuard 由 `main.go:441` 注入且使用独立 Transport，R-05 的独立 Transport 部分成立”。

### 6.2 当前代码现状

- 装配：`internal/gateway/gateway.go:270-281`
  - `cli := guard.Client()`；
  - `tokenGuard := o.TokenGuard`；`nil` 时 `tokenGuard = guard`（**同一 Guard 对象**）；
  - `tokenRT := tokenGuard.Client().Transport`。
  - 注意：`safehttp.Guard.Client()` 每次调用都新建 `*http.Transport`（`internal/safehttp/safehttp.go:285-313`），因此**即使 `tokenGuard==guard`，`tokenRT` 与 Gateway 的 `cli.Transport` 也是两个不同的 Transport/连接池**；共享的只是 Guard 的拨号策略（AllowPrivate/IPFamily 等）。
- 认证 Transport 字段：`internal/gateway/registryprivate.go:157-175` `base/tokenRT`，`tokenEndpoint()` 优先 `tokenRT`。
- Token 取用：`registryprivate.go:275`、`:321`、`:339` 全部传 `t.tokenEndpoint()`；`registryprivate.go:290`、`:309`、`:332`、`:371`、`:705` 的 Registry 请求走 `t.base`。**Token 与 Registry 已分 Transport**。
- Token 重定向：`registryauth.go:240-253` 每次 `fetchToken` 新建 `http.Client{Transport: rt, CheckRedirect: RedirectToken 3 跳同源}`，不复用 Gateway 的 `CheckRedirect`。
- 生产注入：`main.go:439-441` 为 `Guard` 与 `TokenGuard` 分别 `safehttp.New(...)`，是两个独立 Guard 实例。
- 代际：`gateway.go:281` `tokenGen := tokenAssemblyGeneration.Add(1)`，`:306-307` 同时写 `guardGen/transportGen`；`tokenKey` 含两字段（`registryauth.go:29-39`、`registryprivate.go:181-195`）。两字段同值只导致“任一装配变化都同时失效”（过度失效，不是安全漏洞）；独立代际属 R-10。
- 凭据代际：`CredGen` 由 `secret.Store.PutCredential` 递增（`internal/secret/credstate.go:175,247`，审计记 `gen_bump=1`），`tokenKey` 已绑定 `CredGen/PolicyGen/EndpointGen`（`registryauth.go:29-39`），凭据轮换不会命中旧 Token。
- 现有测试：无 `TestR05`；`TestTOKEN_GEN_KeyIncludesGuardTransportGen`（R-10）只测 key。

### 6.3 判定

**部分修（生产合规，证据与默认回退未闭合）。**

- 已修：生产装配下 Token Guard 独立（`main.go:441`）、Transport 独立（`tokenRT`）、连接池独立（`Client()` 每次新建 Transport）；Token 重定向有独立 3 跳/同源策略。
- 残余 1：`TokenGuard==nil` 时回退 `guard`（`gateway.go:277-279`），共享 Guard 的拨号策略。生产不会触发，但“始终独立”的类型级不变量在默认路径上不成立；若未来新增装配忘注入，Token 会继承 Gateway 的 `AllowPrivate`/IPFamily，故障域与授权面扩大。
- 残余 2：无定向测试证明 `tokenRT != Gateway Transport` 且 `TokenGuard != Guard`；台账无法关闭。
- 残余 3（非本项）：`guardGen/transportGen` 同一计数，属 R-10；不影响 R-05 的隔离结论。

### 6.4 与 R0.26 §5.7 的差距

- `R0.26:1355`：生产满足；默认回退不满足“始终独立”。
- 不涉及身份/凭据字段/Schema；Token 请求的 Basic 凭据仍只发往 Challenge 的 Token 端点（`registryauth.go:237-239`），独立 Transport 只改变出站路径/池，不改变凭据目的地。
- 无硬 BLOCKED；`nil` 回退的处理是**装配契约口径**（见 §9 选项 A/B/C），生产已合规，可不动生产行为，仅补测试与不变量。

### 6.5 最小 diff 与具名测试

- 生产代码（推荐，约 **8 行**）：
  - `internal/safehttp/safehttp.go` 新增 `func (g *Guard) Clone() *Guard { return New(g.o) }`（4 行）；
  - `internal/gateway/gateway.go:276-279`：`if tokenGuard == nil { tokenGuard = guard.Clone() }`（2 行）；
  - `internal/gateway/registryprivate.go:157-168`：`registryAuthTransport` 增加 `tokenGuard *safehttp.Guard` 字段并在 `New` 中赋值（2 行，便于测试观察 Guard 独立性）。
- 备选（0 生产行为改动）：保留 `tokenGuard = guard`，仅加启动告警与测试 `tokenRT != Gateway Transport`；但“独立 Guard”不变量仍不成立。
- 测试（`internal/gateway/r05_token_transport_test.go`，约 55 行）：
  - `TestR05_NilTokenGuardCreatesIndependentGuardAndTransport`：`gateway.New(nil, Options{Registry: &registryadapter.Adapter{}, TokenGuard: nil})` → `tr := gw.cli.Transport.(*registryAuthTransport)`；判别性断言 `tr.tokenGuard != gw.guard`（现状会失败），再断言 `tr.tokenRT != nil` 且 `tr.tokenRT != tr.base`（连接池独立的健全性检查）。
  - `TestR05_TokenFetchUsesTokenTransport`：`tr := &registryAuthTransport{base: baseA, tokenRT: baseB, tokens: newTokenCache(), ...}`；401 Challenge → 断言 Token 请求命中 `baseB`、Registry 重发命中 `baseA`。
  - 可选 `TestR05_TokenGuardDialPolicyIndependent`：`Guard{AllowPrivate:false}` + `TokenGuard{AllowPrivate:true}`，断言 Token 走自己的拨号判定（需回环夹具）。
- 需改旧测试：无（新增字段不影响现有构造；若采用 `Clone`，`gateway.New` 的既有测试仍通过）。
- 台账：`G2-FINDINGS-MATRIX.md:64` 改 `FIXED_PENDING_REVIEW`，具名测试填 `TestR05_*`；注明 `guardGen/transportGen` 独立代际仍归 R-10。

### 6.6 优先级（频率 × 后果 × 成本）

- 频率：1/5（生产 `main.go:441` 已注入；仅嵌入/测试/未来装配）。
- 后果：4/5（Token Basic 凭据与 Gateway 流量共享 Guard 策略/故障域；若 Gateway 为内网源放宽 `AllowPrivate`，Token 端点也会被放宽）。
- 成本：2/5（8 行 + 2 个测试）。
- 凭据泄露面：Token 端点 Basic 凭据；独立 Guard 防止 Token 继承 Gateway 的私网授权，独立池防止 Token 故障被 Gateway 连接池拖累。
- 并发风险：`tokenRT`/`tokenGuard` 装配后只读；`tokenCache.get` 有 mutex + single-flight（`registryauth.go:119-156`），无共享写竞态。

---

## 7. 逐项对照总表

| ID | 原始文档:行 | 现状 file:line | 判定 | 生产 diff | 测试 diff | 台账状态建议 |
|---|---|---|---|---|---|---|
| GW-03 | `gateway-policy-callgraph.md:54-59`；`g0-findings.md:72` | `gateway.go:955-978`；`gw01_policy_target_test.go:74-80` | 已修 | 0 | +35 | `FIXED_PENDING_REVIEW` |
| GW-04 | `gateway-policy-callgraph.md:61-66` | `redirect_classify.go:73-120,123-162`；`gateway.go:831-841` | 部分修（缺 TestGW04） | 0 | +140 | `PARTIAL` → `FIXED`（测试后） |
| GW-05 | `gateway-policy-callgraph.md:68-73` | `registryprivate.go:197-223`；`redirect_state.go:156-265` | 部分修 | +10~15 | +90，改 12-13 处旧夹具 | `PARTIAL_PENDING_REVIEW` |
| TP-03 | `trust-pin-audit.md:44-49` | `trusted.go:135-165`；`relay_pin.go:44-101` | 部分修 + BLOCKED | +12~18（A） | +90 | `BLOCKED`（口径） |
| R-04 | `redirect-auth-audit.md:151` | `gateway.go:770-785,802-829`；`registryauth.go:240-253` | 已修 | 0（可选 +1） | +60 | `FIXED_PENDING_REVIEW` |
| R-05 | `redirect-auth-audit.md:152` | `gateway.go:270-308`；`registryprivate.go:157-175`；`main.go:439-441` | 部分修 | +8（A） | +55 | `FIXED_PENDING_REVIEW` |

---

## 8. 与 R0.26 §5.7 的总差距

- **GW-03/GW-04**：§5.7.1/§5.7.2 的 target-first、A 类六字段、下一跳快照替换均已实现（A 跨 Origin 受 D3=4 范围限制）；差距是证据（GW-03 命名、GW-04 `TestGW04`）与“单一 Store helper”形式要求。
- **GW-05**：§5.7.2 的 RoundTrip 顺序、B/C 单次匿名、清头均已实现；差距是“状态缺失 fail closed”和旧 `IsNoReauth` 兼容分支。
- **TP-03**：§5.7 Trust 的“取消后 fail closed”已实现；“历史字段不得被下一次勾选直接复用”未完全实现；Host 变化会走 `needs_reconfirmation` 但确认被自动重钉替代（TP-05 范围）。
- **R-04**：§5.7/§9.4 的跨 Origin 清 Cookie 在全部可达路径实现；Token 跨 Origin 由 `RedirectToken` 同源规则天然阻断。
- **R-05**：§5.6/§5.7 的“始终独立 Token Guard/Transport/连接池”在生产装配实现；默认回退与定向证据是残余。

---

## 9. BLOCKED 与需裁决选项

### 9.1 硬 BLOCKED：TP-03（同 Host 重新勾选口径）

- 触发点：`R0.26:1034` 字面要求“历史 pin 不得被下一次勾选直接复用”，但现有 UI/流程没有显式确认入口；严格实现会让同 Host 重勾也进入 `needs_reconfirmation`，随后 `ensurePins` 自动重钉（`relay_pin.go:77-84`），用户可见行为变化。
- 影响面：私有中转 PAT 的拨号目的地（`pin_ipv4/pin_ipv6`）。
- 选项：
  - **A（推荐）**：任何重勾且存在历史 IP → 清空 IP + `needs_reconfirmation`；首次信任保持 TOFU。
  - **B**：仅 Host 不一致时清空；同 Host 复用旧 IP，需修订 `R0.26:1034` 或登记例外。
  - **C**：A + 新增 `pin_confirm` 显式确认 API（TP-05），成本最高。
- 建议：选 A 后 TP-03 可立即实施；选 B 则本项保持 `PARTIAL_PENDING_REVIEW` 并补 DEC 例外；选 C 拆到 TP-05。

### 9.2 非阻塞口径确认：R-05 的 `TokenGuard==nil` 回退

- 选项：
  - **A（推荐）**：`safehttp.Guard.Clone()` + 默认独立 Guard（生产行为不变，默认路径也满足“始终独立”）。
  - **B**：`TokenGuard==nil` 时 Token 请求 fail closed（最严，可能破坏嵌入方）。
  - **C**：保留共享 + 启动告警（最小，但不满足“始终独立”）。
- 生产已注入独立 Guard，故不标 BLOCKED；建议 A，随 R-05 测试一起做。

### 9.3 非阻塞口径确认：GW-05 旧兼容

- 若所有者要求保留 `IsNoReauth` 旧调用方，则“缺失状态 fail closed”只能作为 DEC 例外记录，GW-05 不能关闭。建议按 `R0.26:1620-1626` 删除兼容路径并更新 12-13 处测试夹具。

---

## 10. 建议实施顺序

按“风险 × 成本”综合，建议：

1. **GW-05**（唯一仍有生产认证缺口的 Gateway 项）：先补 `TestGW05_MissingHopStateFailsClosed` 复现 RED，再改 `RoundTrip`，最后迁移旧夹具。预计 0.5-1 天。
2. **GW-04**（零生产改动，直接关闭 P1）：补 `TestGW04` 五个子测试。预计 2-3 小时。
3. **GW-03**（零生产改动，纯台账/命名）：补 `TestGW03` 并把台账从 `OPEN_G2` 流转。预计 1 小时。
4. **R-05**（装配不变量 + 定向测试）：`Guard.Clone()` + `tokenGuard` 字段 + 两个测试。预计 2-3 小时。
5. **R-04**（纯证据）：补 `TestR04_*`，复用现有 C2/C3 夹具。预计 1-2 小时。
6. **TP-03**（待裁决）：选 A 后实施 `SetSourceTrusted` 清理逻辑 + 4 个 store 测试。预计 0.5 天。

> 若严格按“后果优先”，GW-05 应排第一；若按“最快消除台账争议”，GW-03/GW-04 可并行先做。GW-03 与 GW-04 均无生产代码改动，可放在同一批次。

---

## 11. 可立即实施的白名单（不需要新裁决）

| 项 | 允许改动 | 说明 |
|---|---|---|
| GW-03 | 仅测试 `gw03_capability_test.go` + 台账 | 生产 0 行；不动 `withRegistryPolicy` |
| GW-04 | 仅测试 `TestGW04_*` + `gwTargetResolver` 测试夹具字段 + 台账 | 生产 0 行；若测试暴露缺口，再单独立项 |
| GW-05 | `registryprivate.go` RoundTrip 状态门禁（10-15 行）+ 新测试 + 旧夹具加 Initial hop | 按 FIP-010 已批准口径；不改 Schema/凭据字段 |
| R-04 | 仅测试 `TestR04_*`；可选 `registryauth.go` 1 行 Cookie 纵深（不建议） | 生产 0 行优先 |
| R-05 | `safehttp.Guard.Clone()` + `gateway.go` 默认独立 Guard + `registryAuthTransport.tokenGuard` 观测字段 + 测试 | 生产 8 行；不改变生产注入路径行为 |

**不在白名单**：TP-03（同 Host 复用口径未裁决）；GW-05 若所有者要求保留旧 `IsNoReauth` 兼容，则只允许加测试，不允许删兼容分支。

---

## 12. 证据与限制

- 代码事实均来自 `ca97e60` 的只读阅读；行号以当前工作树为准。
- 未执行真实网络、DNS、TLS、CDN 或私有 Registry 链路；结论是静态 + 单包测试。
- 未运行全量 `go test ./...`、`-race`；`G2-GATE-FLAKE-01`（`internal/unified.TestT52ReserveRCommitRace`）不在本批范围。
- 台账状态与代码存在明显漂移：`GW-03/GW-05/TP-03` 仍写“未实施”，但对应生产代码已有实现；建议本批完成后统一流转，避免以台账代替代码事实。
- 本文件仅为审计报告，未修改仓库任何文件；报告路径在仓库外。
