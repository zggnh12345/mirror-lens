# Redirect C1 + D3 拒绝观测实施记录

- 日期：2026-12-07（CST）
- 分支：`feat/3.5.28-g2`
- 代码/测试快照：`2642dbb4ca851840185bb2c8e6881027d2f9dc1e`
- 初版代码：`7d42fb4149abf2a1bc0134939d4a30a078995686`（首轮独立复核 `CHANGES_REQUIRED`）
- 首轮修复：`00ad5376328a1fb092bb452efb882076b2af8185`（第二轮独立复核 `CHANGES_REQUIRED`）
- 门禁日志：`logs/c1-d3-r2-gate.log`（第二轮 P2 修复版）
- 授权依据：所有者正式裁决 `D1=1 / D2=1 / D3=4 / D4=1`，见 `REDIRECT-RULING.md`。

## 1. 本批范围

仅执行 D4 的 C1 与 D3 的拒绝观测：

- C1（`R-07`）：官方/候选 `RegistryRequestIdentity` 载体；官方身份携带不可变官方 Origin；凭据目标 Host 收敛为唯一快照字段。
- C1（`R-13`）：官方请求起点写入不可变 `initialOfficialSnapshot` 与初始逐跳状态载体。
- D3：维持 GW-02 候选跨 Origin 拒绝语义，只增加可审计拒绝观测；不改变放行边界。

未实施：逐跳分类与 snapshot 写回（C2）；运行时 allowlist/规范化/拒绝规则（C3）；`R-06`。未启动 C2/C3，未关闭任何 R finding。

## 2. 代码变更

| 文件 | 变更 |
|---|---|
| `internal/v2auth/identity.go` | `Identity` 增加不可变 `officialOrigin`；`NewOfficialIdentity(host, origin)`；新增 `OfficialOrigin`、`Valid`、`CredentialHostKey(string) (string,error)`；`AuthorizeCredential` 要求合法身份与 `CredentialTargetHost` 精确绑定；新增 `AuthorizeCredentialWithPolicy` 显式门禁 |
| `internal/v2auth/policy.go` | `PolicySnapshot` 增加 `CredentialTargetHost`；官方策略填充；`WithPolicy`/`PolicyFromContext` 读写 clone |
| `internal/v2auth/redirect_state.go` | 新增初始官方快照、`RedirectStage`、`RedirectTargetClass`、`RedirectHopState` 与 context 载体 |
| `internal/v2auth/v2authtest/policy.go` | 测试策略同步 `CredentialTargetHost` |
| `internal/store/policy.go` | 生产策略解析同步 `CredentialTargetHost` |
| `internal/gateway/gateway.go` | `withRegistryPolicy` 构造不可变官方身份、写初始官方快照与初始 hop 状态；D3 拒绝观测 |
| `internal/gateway/{parallel,registry,stream,watch}.go` | 同步 `withRegistryPolicy` 调用 |
| `internal/gateway/registryprivate.go` | 凭据绑定只用 `CredentialTargetHost` + `CredentialHostKey`；`VerifyCredential` 补 `LogicalUpstream` |
| `internal/metrics/auth.go` | 新增 `auth_redirect_cross_origin_denied_total` 计数器 |

行为保持：

- 官方身份不再由当前跳 Host 重新构造；候选跨 Origin 仍按 GW-02 拒绝。
- 凭据 Host 绑定以 `CredentialHostKey` 为唯一比较键：ASCII-only、大小写/尾点归一、Docker Hub 别名归一为 `docker.io`；域名带端口、路径/凭据字符、非 ASCII、空值均报错并 fail closed。唯一例外是 IP[:port] 字面量（本地/内网 Registry），键保持精确 Host[:port]、不做别名合并。
- 不做 IDNA 转换，不新增依赖，不扩大 Schema。

## 3. 首轮独立复核修复（`00ad537`）

首轮安全面与证据面均 `CHANGES_REQUIRED`；本版逐项处理：

- 官方 Origin 只能来自 `plan.LogicalUpstream`；`plan.Upstream`、逐跳 target 均不再回退。新增 `TestC1OfficialUpstreamAloneFailsClosed`。
- `Identity.Valid()` 与构造器校验 ASCII Host[:port]、Scheme/默认端口、Origin Host 绑定；非法 Host、Origin 不一致、缺 Origin、端口不一致均拒绝。新增 `TestC1IdentityRejectsInvalidHostAndOriginMismatch`。
- 候选身份改用逐跳 `host`，不再使用权威 `identityHost`。
- `CredentialHostKey` 拒绝空端口、`0443` 与域名端口；仅 IP[:port] 字面量保留为本地 Registry 例外；新增边界用例。
- `credential()` 在读取 `CredentialView` 前完成 policyHost/identity/target 三方绑定检查，读取后再校验快照 Host。
- 初始官方快照与 hop 快照读取均返回 clone，避免 `Realms` 底层切片被外部改写。
- `withRegistryPolicy` 显式写 `WithRegistry`，不再依赖 `WithPolicy` 副作用。
- D3 日志 `source_registry` 读取不可变身份；同 Origin 测试改用真实 Resolver 并断言指标/日志均无跨 Origin 记录。
- 文档证据引用同步到本代码 SHA 与新门禁日志。

## 4. 第二轮独立复核 P2 修复（`2642dbb`）

第二轮安全面 `CHANGES_REQUIRED`（P0=0/P1=0/P2=6），证据面列出 `P2-NAMED-LIST`、`P2-NAMED-LOG`、`P2-PUSH`、`P2-POLICY-ALIAS`。本版处理：

- `CredentialHostKey` 改为 `(string, error)`，复用 `registryhost.Normalize` 别名表；域名端口、unicode、路径、空值报错；IP[:port] 作为本地 Registry 唯一例外保留精确键。`internal/v2auth/identity.go`
- 官方身份 Host 经 `normalizeOfficialHost` 归一（Docker Hub 三别名一致），Origin 与 Host 用完整 authority 比较；Origin 不得来自 `plan.Upstream` 或当前跳 target。
- `CredentialView()` 使用实际 `policy.CredentialTargetHost`，不再传比较键；读取前后均按 `CredentialHostKey` 校验。
- 新增 `AuthorizeCredentialWithPolicy(ctx, policy, snap)`；`authSnapshot()` stale 重解析后显式传 `p2`，不再通过 `WithPolicy` 透传，`p2.CredentialTargetHost` 为空即 fail closed。
- `WithPolicy` 写入 clone、`PolicyFromContext` 读取 clone；消除 `Realms` 底层切片共享。
- 候选身份具名测试断言使用逐跳 `policyHost` 而非权威 `identityHost`；D3 日志断言 `request_id` 与不可变身份的 `source_registry`。
- 证据侧 `P2-NAMED-LIST`/`P2-NAMED-LOG`：补齐具名测试清单并生成 `logs/c1-d3-r2-named-tests.log`（13/13 PASS）。`P2-PUSH` 只有实际推送后才能关闭。

仍未关闭：

- `R2-P2-01`：IP[:port] 例外与 R0.28 `:1491` 的“端口、IP 必须报错”正面冲突；已停止 C1 并向所有者提交裁决材料 `decisions/C1-CREDENTIAL-HOST-CONTRACT-DECISION.md`，在裁决前不得宣称 C1 通过。
- `R2-P2-05`：已补 D3 身份来源测试（`LogicalHost` 与身份 Host 不同，断言 `source_registry` 取自身份），但副本路径的“权威 Registry Host 与逐跳 policyHost 分离”仍需第三轮复核确认。
- `P2-PUSH`：`2642dbb`/`2b3c70e` 及文档提交尚未推送。

## 5. 具名测试

- `TestC1OfficialCarriers`
- `TestC1CandidateCarriers`
- `TestC1OfficialWithoutOriginFailsClosed`
- `TestC1OfficialUpstreamAloneFailsClosed`
- `TestC1RegistryPlanRequiresIdentityHost`
- `TestC1IdentityRejectsInvalidHostAndOriginMismatch`
- `TestC1CandidateIdentityUsesPolicyHostNotIdentityHost`
- `TestC1AuthorizeCredentialWithPolicyIgnoresContextPolicy`
- `TestCredentialTargetHostIsTheOnlyCredentialBinding`
- `TestCredentialHostKeyASCIIOnlyAndExactPort`
- `TestInitialOfficialSnapshotIsImmutable`
- `TestPolicyFromContextIsImmutable`
- `TestRedirectHopStateValidationAndRoundTrip`
- `TestD3CandidateCrossOriginDenialObservation`
- `TestD3CandidateSameOriginNotCrossOriginDenied`
- 既有 `TestIdentityConstructors`、`TestRedirect*`、`TestPrivateAuth*` 回归通过

D3 观测字段：`source_id`、`source_registry`、`current_origin`、`candidate_origin`、`deny_reason`、`matched_rule`、`request_id`；不含 Token、凭据或请求头。测试断言日志不含 `Authorization`/`Cookie` 及其值。

## 6. 门禁

`logs/c1-d3-r2-gate.log` 绑定 HEAD `2642dbb`，6 项全部 `EXIT: 0`，SHA-256 `7f8195d21239d1d34b1564d3620bcb56dc659bae9f95fdbf29b7165a2f8b28ce`：

- `gofmt -l .`
- `git diff --check`
- `go build ./...`
- `go vet ./...`
- `go test ./... -count=1`
- `go test -race ./... -count=1`

## 7. 状态与门禁

- `R-07`、`R-13`：`FIXED_PENDING_REVIEW`；第二轮 P2 修复版仍未独立复核，不得转为 `CLOSED`。
- `R-03`、`R-06`：仍 `OPEN_G2`；C1 只补拒绝观测，不构成逐跳分类/allowlist 完成。
- `CLOSED` 仍为 4。
- C2 必须在 C1 独立复核通过后启动；C3 在 C2 之后。
- 未合并 `main`、未打 tag、未发布、未部署；本轮提交仅在本地 `feat/3.5.28-g2`，推送状态以实际 `git push` 结果为准。
