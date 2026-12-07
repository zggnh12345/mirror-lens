# Redirect C1 + D3 拒绝观测实施记录

- 日期：2026-12-07（CST）
- 分支：`feat/3.5.28-g2`
- 代码/测试快照：`de1ba5922d803aaa09fa381941f567e8d57c929c`
- 初版代码：`7d42fb4149abf2a1bc0134939d4a30a078995686`（首轮独立复核 `CHANGES_REQUIRED`）
- 首轮修复：`00ad5376328a1fb092bb452efb882076b2af8185`（第二轮独立复核 `CHANGES_REQUIRED`）
- 第二轮修复：`2642dbb4ca851840185bb2c8e6881027d2f9dc1e`、`2b3c70e`（D3 身份来源测试）
- 契约门禁修复：`cbb0751`（严格 CredentialHostKey + 测试回环缝）、`140f31b`（独立 RegistryRequestIdentity）
- 第三轮复核修复：`de1ba59`（权威身份绑定、D3 无回退、严格凭据 Host、别名回归测试）
- 门禁日志：`logs/c1-d3-r5-gate.log`（6 项 `EXIT: 0`，SHA-256 `7790e00a8f9ce116493ff69f247ff357a2b37c7d6a4ff7f2752280528dbfba81`）
- 具名测试日志：`logs/c1-d3-r5-named-tests.log`（19/19 PASS，SHA-256 `aeaddc685edd15b779893c26f460a5a5f7124c44623d33a3670292fbde082e3c`）
- 授权依据：所有者正式裁决 `D1=1 / D2=1 / D3=4 / D4=1`，见 `REDIRECT-RULING.md`。

## 1. 本批范围

仅执行 D4 的 C1 与 D3 的拒绝观测：

- C1（`R-07`）：官方/候选 `RegistryRequestIdentity` 载体；官方身份携带不可变官方 Origin；凭据目标 Host 收敛为唯一快照字段。
- C1（`R-13`）：官方请求起点写入不可变 `initialOfficialSnapshot` 与初始逐跳状态载体。
- D3：维持 GW-02 候选跨 Origin 拒绝语义，只增加可审计拒绝观测；不改变放行边界。

未实施：逐跳分类与 snapshot 写回（C2）；运行时 allowlist/规范化/拒绝规则（C3）；`R-06`。（该段为 C1 时点；后续 C2 已由 `fe62e21` 实施，见 `C2-HOP-CLASSIFICATION.md`。）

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
- 凭据 Host 绑定以 `CredentialHostKey` 为唯一比较键：ASCII-only、大小写/尾点归一、Docker Hub 别名归一为 `docker.io`；域名带端口、路径/凭据字符、非 ASCII、空值均报错并 fail closed。IP 字面量同样拒绝；本地测试使用逻辑域名 + 测试专用回环 transport，不把 IP[:port] 固化为生产凭据键。
- 不做 IDNA 转换，不新增依赖，不扩大 Schema。

## 3. 首轮独立复核修复（`00ad537`）

首轮安全面与证据面均 `CHANGES_REQUIRED`；本版逐项处理：

- 官方 Origin 只能来自 `plan.LogicalUpstream`；`plan.Upstream`、逐跳 target 均不再回退。新增 `TestC1OfficialUpstreamAloneFailsClosed`。
- `Identity.Valid()` 与构造器校验 ASCII Host[:port]、Scheme/默认端口、Origin Host 绑定；非法 Host、Origin 不一致、缺 Origin、端口不一致均拒绝。新增 `TestC1IdentityRejectsInvalidHostAndOriginMismatch`。
- 候选身份改用逐跳 `host`，不再使用权威 `identityHost`。
- `CredentialHostKey` 拒绝空端口、`0443`、域名端口与 IP 字面量；方案 A 后不再保留 IP[:port] 例外，新增边界用例。
- `credential()` 在读取 `CredentialView` 前完成 policyHost/identity/target 三方绑定检查，读取后再校验快照 Host。
- 初始官方快照与 hop 快照读取均返回 clone，避免 `Realms` 底层切片被外部改写。
- `withRegistryPolicy` 显式写 `WithRegistry`，不再依赖 `WithPolicy` 副作用。
- D3 日志 `source_registry` 读取不可变身份；同 Origin 测试改用真实 Resolver 并断言指标/日志均无跨 Origin 记录。
- 文档证据引用同步到本代码 SHA 与新门禁日志。

## 4. 第二轮独立复核 P2 修复（`2642dbb`）

第二轮安全面 `CHANGES_REQUIRED`（P0=0/P1=0/P2=6），证据面列出 `P2-NAMED-LIST`、`P2-NAMED-LOG`、`P2-PUSH`、`P2-POLICY-ALIAS`。本版处理：

- `CredentialHostKey` 改为 `(string, error)`，复用 `registryhost.Normalize` 别名表；域名端口、unicode、路径、空值报错。
- 官方身份 Host 经 `normalizeOfficialHost` 归一（Docker Hub 三别名一致），Origin 与 Host 用完整 authority 比较；Origin 不得来自 `plan.Upstream` 或当前跳 target。
- `CredentialView()` 使用实际 `policy.CredentialTargetHost`，不再传比较键；读取前后均按 `CredentialHostKey` 校验。
- 新增 `AuthorizeCredentialWithPolicy(ctx, policy, snap)`；`authSnapshot()` stale 重解析后显式传 `p2`，不再通过 `WithPolicy` 透传，`p2.CredentialTargetHost` 为空即 fail closed。
- `WithPolicy` 写入 clone、`PolicyFromContext` 读取 clone；消除 `Realms` 底层切片共享。
- 候选身份具名测试断言使用逐跳 `policyHost` 而非权威 `identityHost`；D3 日志断言 `request_id` 与不可变身份的 `source_registry`。
- 证据侧 `P2-NAMED-LIST`/`P2-NAMED-LOG`：补齐具名测试清单并生成 `logs/c1-d3-r2-named-tests.log`（13/13 PASS）。`P2-PUSH` 只有实际推送后才能关闭。

### 4.1 冻结契约门禁与裁决 A

第二轮复核 `R2-P2-01` 指出 IP[:port] 例外违反 R0.28 `:1491`。按所有者“发现冻结契约冲突立即停批送裁”的约束，C1 曾停止并形成 `decisions/C1-CREDENTIAL-HOST-CONTRACT-DECISION.md`；两名独立顾问均推荐严格实现（A），所有者裁定采用 A：

- 删除 `CredentialHostKey` 的 IP[:port] 例外，端口/IP 一律报错；生产凭据存储本就不支持 IP/端口，无生产功能回退。
- 私有认证夹具改用逻辑域名 `registry.test`，通过测试专用 `loopbackRoute` 把实际连接改写到 `httptest` 回环地址；Host 头保持逻辑域名。不修改 `gateway.go`、`safehttp` 或生产拨号链。
- 公共/私有并发夹具的公共 `CacheOrigin` 改为 `public.test`，避免同一逻辑域名碰撞。
- 新增独立 `v2auth.RegistryRequestIdentity`（私有字段 + 受控构造 + `Valid()`）：官方保存规范 `identityHost` 与官方 Origin，候选只保存权威 Host、不携带 Origin；`withRegistryPolicy` 同时写入 `Identity`（逐跳 `policyHost`，用于凭据）与 `RegistryRequestIdentity`（权威 `identityHost`，用于 allowlist/审计/Claim）。
- D3 拒绝日志只从 `RegistryRequestIdentity` 读取 `source_registry`/`source_id`，不再从逐跳策略或候选身份回退。
- 顾问报告已归档：安全面 SHA-256 `6947ee3967290a0dc61c1eb313b8e2335418cf8b4a11257011d08f28b3ebab7f`；工程面 SHA-256 `5e98e5457b141c06fe87012b812e35e6ac50d834a181730d4070e6e1b7155ebf`。

仍未关闭：

- `P2-PUSH`：本轮代码/文档提交尚未推送。
- 第三轮独立复核已完成，结论 `CHANGES_REQUIRED`（两路均 P0=0/P1=0/P2=5）；P2 已由 `de1ba59` 修复。
- 第四轮独立复核已完成：安全/契约 `CHANGES_REQUIRED`（P2=1，仅 `G2-CURRENT-STATE` 旧 SHA）；证据/验收 `CHANGES_REQUIRED`（P2=3：旧 SHA、裁决文档时点、基线既有 flaky 测试）。上述文档 P2 已修，flaky 测试登记 `G2-GATE-FLAKE-01`。
- 第五轮补充复核两路均 `PASS`（P0=P1=P2=0）；仅确认 C1/D3 与第四轮 P2 闭环，R-07/R-13 当时仍需定向关闭复核；后续 `CLOSURE-R-07`/`CLOSURE-R-13` 均 PASS，已转 `CLOSED`。

绑定 `140f31b` 的 `logs/c1-d3-r4-gate.log` 已 6 项 `EXIT: 0`、无 `FAIL`；`logs/c1-d3-r4-named-tests.log` 16/16 PASS。该日志只证明第三轮复核版；`de1ba59` 已生成 `logs/c1-d3-r5-gate.log` 与 19/19 `logs/c1-d3-r5-named-tests.log`。

### 4.2 第三轮复核 P2 修复（`de1ba59`）

第三轮安全/契约与证据/验收两路均 `CHANGES_REQUIRED`。本版逐项处理：

- 官方身份构造与 `Valid()` 重新绑定 Host 与 Origin Host；IP/端口 Host 直接拒绝，不再因 Origin 匹配而假通过。
- `RegistryRequestIdentity` 官方分支绑定 `logicalHost` 与 `officialOrigin` Host，`Valid()` 复验；新增 `quay.io + https://evil.example` 与 IP 用例。
- D3 拒绝日志只读权威身份；权威身份缺失/无效时 `source_registry` 为空且不输出 `source_id`，不再回退逐跳 `p.SourceID`。
- 凭据 Host 比较移除宽松回退，仅保留 `CredentialHostKey`；新增 `CredentialView` 实际 `CredentialTargetHost`（别名）与“不得使用 LogicalHost”回归测试。
- 文档同步：删除 IP[:port] 例外表述，状态/队列/验收文档绑定 `de1ba59` 与 r5 日志。

### 4.3 第四轮复核文档 P2 修复（文档提交）

第四轮安全/契约 P2=1、证据/验收 P2=3，均不含代码缺陷；本版处理：

- `G2-CURRENT-STATE.md:79/80/126` 旧 `00ad537` 绑定改为 `de1ba59`/r5，并更新“待第四轮”措辞。
- `C1-CREDENTIAL-HOST-CONTRACT-DECISION.md:18` 明确 IP[:port] 段落是裁决前时点，已由方案 A 删除，不是当前实现。
- 新增 `G2-GATE-FLAKE-01`：登记基线既有 `TestT52ReserveRCommitRace` 竞态，附多轮 6～9/200 复现与 `main` 归属，不在 C1 范围；r5 改称“单次门禁通过”，不再宣称全量可稳定复现。

### 4.4 第五轮补充复核与 Finding 定向关闭（`38c0eed` 文档）

- 第五轮安全/契约与证据/验收均 `PASS`（P0=P1=P2=0）。
- `CLOSURE-R-07`：仅裁决 R-07，PASS，15 项 R-07 具名测试 + 2 项边界测试实跑通过；报告 SHA-256 `2fd1bfd8fc174e327ddd1861d5399be377176e3177287d0a7ea366c5d64944f3`。
- `CLOSURE-R-13`：仅裁决 R-13，PASS，4 项具名测试与 6 个突变探针通过；报告 SHA-256 `d57b2bc04038fc111f014abf632bceb23920a2bf9244b87a17373cddc77e5b8c`。
- 两项转 `CLOSED`，`CLOSED=6`；当时 R-03/R-06 仍 `OPEN_G2`，C2 随后启动。

### 4.5 C2 逐跳分类与 snapshot 写回（代码 `fe62e21`）

- 详见 `C2-HOP-CLASSIFICATION.md`。
- `R-03` 由 `OPEN_G2` 转 `FIXED_PENDING_REVIEW`；不得在独立复核前关闭。
- `R-06` 仍 `OPEN_G2`；C3 未启动。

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
- `TestRegistryRequestIdentityAuthorityAndValidity`
- `TestD3CandidateCrossOriginDenialObservation`
- `TestD3CrossOriginDenialWithoutAuthorityDoesNotFallback`
- `TestD3CandidateSameOriginNotCrossOriginDenied`
- `TestRegistryCredentialViewUsesActualCredentialTargetHost`
- `TestRegistryCredentialViewDoesNotUseLogicalHost`
- 既有 `TestIdentityConstructors`、`TestRedirect*`、`TestPrivateAuth*` 回归通过

D3 观测字段：`source_id`、`source_registry`、`current_origin`、`candidate_origin`、`deny_reason`、`matched_rule`、`request_id`；不含 Token、凭据或请求头。测试断言日志不含 `Authorization`/`Cookie` 及其值。

## 6. 门禁

`logs/c1-d3-r5-gate.log` 绑定 HEAD `de1ba59`，6 项全部 `EXIT: 0`，SHA-256 `7790e00a8f9ce116493ff69f247ff357a2b37c7d6a4ff7f2752280528dbfba81`：

- `gofmt -l .`
- `git diff --check`
- `go build ./...`
- `go vet ./...`
- `go test ./... -count=1`
- `go test -race ./... -count=1`

以上为单次运行结果。`internal/unified.TestT52ReserveRCommitRace` 是基线既有竞态（`G2-GATE-FLAKE-01`），不在 C1 范围；不得据此宣称全量测试可稳定复现。

## 7. 状态与门禁

- `R-07`、`R-13`：`CLOSED`；`CLOSURE-R-07` 与 `CLOSURE-R-13` 定向复核均 P0=P1=P2=0，报告归档 `c1-closure/`。
- `R-03`：`CLOSED`（C2 范围）；C2 初始 `fe62e21`、首轮修复 `91573b7`、第二轮修复 `e2789f6` 已实现 O/A/disabled/retired/Unknown 分类、A 快照写回、O 初始快照恢复与 B legacy 无认证，第三轮两路独立复核 `PASS`；C/External allowlist 属 `R-06`/C3。
- `R-06`：`CLOSED`（C3 范围）；C3 已实现官方 B 类空表 allowlist 与拒绝路径，两路复核 `PASS`；C/External 接线未做。
- `CLOSED` 由 4 增至 8。
- C2 已实施并生成本地门禁/21 项具名测试；三轮复核完成，第三轮两路 `PASS`，`R-03` 在 C2 范围 `CLOSED`；下一步 C3（`R-06`）。
- 未合并 `main`、未打 tag、未发布、未部署；本轮提交仅在本地 `feat/3.5.28-g2`，推送状态以实际 `git push` 结果为准。
