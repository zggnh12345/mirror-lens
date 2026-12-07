# Redirect C1 + D3 拒绝观测实施记录

- 日期：2026-12-07（CST）
- 分支：`feat/3.5.28-g2`
- 代码/测试快照：`7d42fb4149abf2a1bc0134939d4a30a078995686`
- 门禁日志：`logs/c1-d3-gate.log`，SHA-256 `e7724ae14883c88ff5c1ec059fcceb728960ff82927b758ad19ecc616130f1aa`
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
| `internal/v2auth/identity.go` | `Identity` 增加不可变 `officialOrigin`；`NewOfficialIdentity(host, origin)`；新增 `OfficialOrigin`、`Valid`、`CredentialHostKey`；`AuthorizeCredential` 要求合法身份与 `CredentialTargetHost` 精确绑定 |
| `internal/v2auth/policy.go` | `PolicySnapshot` 增加 `CredentialTargetHost`；官方策略填充 |
| `internal/v2auth/redirect_state.go` | 新增初始官方快照、`RedirectStage`、`RedirectTargetClass`、`RedirectHopState` 与 context 载体 |
| `internal/v2auth/v2authtest/policy.go` | 测试策略同步 `CredentialTargetHost` |
| `internal/store/policy.go` | 生产策略解析同步 `CredentialTargetHost` |
| `internal/gateway/gateway.go` | `withRegistryPolicy` 构造不可变官方身份、写初始官方快照与初始 hop 状态；D3 拒绝观测 |
| `internal/gateway/{parallel,registry,stream,watch}.go` | 同步 `withRegistryPolicy` 调用 |
| `internal/gateway/registryprivate.go` | 凭据绑定只用 `CredentialTargetHost` + `CredentialHostKey`；`VerifyCredential` 补 `LogicalUpstream` |
| `internal/metrics/auth.go` | 新增 `auth_redirect_cross_origin_denied_total` 计数器 |

行为保持：

- 官方身份不再由当前跳 Host 重新构造；候选跨 Origin 仍按 GW-02 拒绝。
- 凭据 Host 绑定保持既有精确比较语义（大小写/首尾空白归一；显式端口/IP 保留）；空值、非法端口、路径/凭据字符、非 ASCII 一律返回空串并 fail closed。
- 不做 IDNA 转换，不新增依赖，不扩大 Schema。

## 3. 具名测试

- `TestC1OfficialCarriers`
- `TestC1CandidateCarriers`
- `TestC1OfficialWithoutOriginFailsClosed`
- `TestCredentialTargetHostIsTheOnlyCredentialBinding`
- `TestCredentialHostKeyASCIIOnlyAndExactPort`
- `TestInitialOfficialSnapshotIsImmutable`
- `TestRedirectHopStateValidationAndRoundTrip`
- `TestD3CandidateCrossOriginDenialObservation`
- `TestD3CandidateSameOriginNotCrossOriginDenied`
- 既有 `TestIdentityConstructors`、`TestRedirect*`、`TestPrivateAuth*` 回归通过

D3 观测字段：`source_id`、`source_registry`、`current_origin`、`candidate_origin`、`deny_reason`、`matched_rule`、`request_id`；不含 Token、凭据或请求头。测试断言日志不含 `Authorization`/`Cookie` 及其值。

## 4. 门禁

`logs/c1-d3-gate.log` 绑定 HEAD `7d42fb4`，6 项全部 `EXIT: 0`：

- `gofmt -l .`
- `git diff --check`
- `go build ./...`
- `go vet ./...`
- `go test ./... -count=1`
- `go test -race ./... -count=1`

## 5. 状态与门禁

- `R-07`、`R-13`：`FIXED_PENDING_REVIEW`；必须由独立 Reviewer 对上述具名测试、本记录与代码 SHA `7d42fb4` 复核通过后才能 `CLOSED`。
- `R-03`、`R-06`：仍 `OPEN_G2`；C1 只补拒绝观测，不构成逐跳分类/allowlist 完成。
- `CLOSED` 仍为 4。
- C2 必须在 C1 独立复核通过后启动；C3 在 C2 之后。
- 未合并 `main`、未打 tag、未发布、未部署。
