# R-07 Finding 定向关闭复核报告（Mirror Lens 3.5.28 G2-C1）

- 日期：2026-12-07（CST）
- 仓库：`/opt/data/cache/scratch/3.5.27-impl`
- 分支：`feat/3.5.28-g2`
- 代码/测试复核目标：`de1ba5922d803aaa09fa381941f567e8d57c929c`
- 文档 HEAD：`38c0eed795fd07269e4f8c74253f0232ef4c0600`
- 复核性质：只读；未修改仓库，未提交、推送、合并、打 tag。
- 复核范围：仅 `R-07`；不顺带关闭 `R-13` 或其他 finding。
- **verdict=PASS**
- **计数：P0=0，P1=0，P2=0**
- **裁决：R-07 允许转 CLOSED。**
- `R-13` 仍保持 `FIXED_PENDING_REVIEW`，本报告不对其作任何关闭裁决。

## 0. 结论摘要

`de1ba59` 已建立不可变 `RegistryRequestIdentity` 载体，并在 Registry 入口一次性写入请求 Context：

- 官方身份保存规范 Registry 权威 Host 与不可变完整官方 Origin，且两者 Host 绑定；
- 候选身份只保存权威 Host，不携带官方 Origin；
- 逐跳认证/凭据 Host 与权威身份 Host 分离：`Identity` 用 `policyHost`，`RegistryRequestIdentity` 用 `identityHost`；
- 官方 Origin 只来自 `plan.LogicalUpstream`，`plan.Upstream`、逐跳 `target`、请求头均无回退；
- `CredentialHostKey` 严格拒绝空值、端口、IP、非 ASCII 与非法标签；`CredentialView` 使用实际 `policy.CredentialTargetHost`，不回退 `LogicalHost`；
- D3 跨 Origin 拒绝观测只读权威身份，权威身份缺失/无效时 `source_registry` 为空且不输出 `source_id`，无逐跳回退；
- 未放宽 GW-02，未记录 Token/凭据/请求头，未新增任何 CDN 运行时 allowlist。

R-07 相关具名测试 15 项独立复跑全部 PASS（另 2 项补充边界测试 PASS），无空转。r5 日志 HEAD 与实际 `de1ba59` 一致，代码自 `de1ba59` 起零改动。

## 1. 关闭条件（冻结契约）

R-07 的冻结定义与关闭口径见：

- `docs/drafts/3.5.28-r28/3.5.28-版本总任务书-R0.28.md:1462-1504`（不可变 `RegistryRequestIdentity`，权威 Host/官方 Origin、`identityHost`/`policyHost` 分离、私有字段、`Valid()`、`CredentialTargetHost`、唯一凭据键）；
- 同文 `:2365` S-37（零值、负 `sourceID`、空 Host、非法 IDNA/非 ASCII、official 缺 Origin、候选携带 Origin 必须拒绝；跨跳只读）；
- 同文 `:2369` S-41（候选 `policyHost` 与官方 `identityHost` 分离；official 必须 `CredentialTargetHost==policyHost`、`id.Host()==identityHost`）；
- 同文 `:2371` S-43（`AuthorizeCredentialWithPolicy` 显式策略门禁与 `CredentialHostKey` 唯一比较键）；
- `docs/evidence/3.5.28/g2/decisions/C1-CREDENTIAL-HOST-CONTRACT-DECISION.md:60`（严格 `CredentialHostKey`，不回退原始 Host，不放宽 `gateway.go`/`safehttp`）。

据此，R-07 转 CLOSED 的最低条件是：载体存在且不可变、Host/Origin 绑定正确、`identityHost`/`policyHost` 分离、凭据 Host 唯一收敛、D3 权威身份不回退，并有真实具名测试证明。以下逐项核对。

## 2. 实现核查

### 2.1 `RegistryRequestIdentity` 载体与不可变性

`internal/v2auth/registry_identity.go`：

- `:14-19`：字段全部私有（`sourceID`、`logicalHost`、`officialOrigin`、`officialOriginSet`），无导出可变字段、无 setter；
- `:23-54`：唯一受控构造函数。`sourceID<0` 拒绝；Host 经 `normalizeOfficialHost`（复用 `registryhost.Normalize` 别名表）规范化；官方必须带合法 Origin，且 Origin Host 归一后必须等于身份 Host；候选携带非空 Origin 直接拒绝；
- `:56-63`：只读 getter；
- `:66-82`：`Valid()` 拒绝零值、负 `sourceID`、空/非法 Host、official 缺 Origin 或 Host/Origin 不一致、候选携带 Origin；
- `:84-93`：独立 Context key，读写不经过 `PolicySnapshot`。

`internal/v2auth/identity.go:137-149` 的 `CredentialHostKey` 先小写/trim/去尾点，再复用 `registryhost.Normalize`；端口、IP、空值、非 ASCII、路径/凭据字符均返回错误，不返回空串冒充成功。

### 2.2 入口一次建立、跨跳只读

生产代码中对 `RegistryRequestIdentity` 的写入只有一处：

- `internal/gateway/gateway.go:951-959`：在 `withRegistryPolicy` 中构造 `rid`，依次写 `WithRegistry`、`WithPolicy`、`WithIdentity`、`WithRegistryRequestIdentity`，官方再写初始快照与初始 hop 状态；
- 全仓检索 `WithRegistryRequestIdentity` 生产写入点仅 `gateway.go:959`；重定向路径 `applyRedirectPolicy`/`recheckRedirectPolicy` 均不重建或覆盖该身份；
- 读取点仅 `gateway.go:745-758`（D3 拒绝观测），符合“跨跳只读”。

### 2.3 官方 Host/Origin 绑定与无回退

`internal/gateway/gateway.go:922-942`：

- 官方 `SourceID=0` 时要求 `plan.LogicalUpstream != nil`，否则 fail closed（`:925-928`）；
- `officialOrigin` 仅由 `endpoint.FromURL(plan.LogicalUpstream)` 得到（`:929-942`），未使用 `plan.Upstream`、逐跳 `target` 或请求头；
- 官方入口还要求 `CredentialHostKey(p.CredentialTargetHost)==CredentialHostKey(host)`，否则 fail closed（`:934-940`）；
- `NewOfficialIdentity(idHost, ep.Origin())` 与 `NewRegistryRequestIdentity(sourceID, idHost, officialOrigin)` 使用同一 `idHost` 输入（`:941-951`），二者内部使用同一 `normalizeOfficialHost`，得到同一规范结果。

`TestC1OfficialUpstreamAloneFailsClosed` 明确覆盖“只有 `plan.Upstream`、无 `LogicalUpstream`”以及“有恶意 target”时均失败关闭。

### 2.4 `identityHost` / `policyHost` 分离

`internal/gateway/gateway.go:829-848`：

- 签名显式接收 `logicalHost`（policyHost）与 `identityHost`；
- Registry plan 的 policyHost 为空或 identityHost 为空均 fail closed（`:833-844`）；`idHost` 的回退仅在非 Registry 路径发生，不影响 Registry；
- 官方分支 `NewOfficialIdentity(idHost, ...)`（`:941`）、候选分支 `NewCandidateIdentity(sourceID, host)`（`:945`）；
- 候选 `Identity` 只用逐跳 `policyHost`，`RegistryRequestIdentity` 用权威 `identityHost`（`:951`）；
- 生产调用点 `openUpstreamAs` 分传 `policyHost`/`identityHost`（`gateway.go:1751/1759`）；其余只存在单一实际 Host 的调用点显式传同值（`parallel.go:1001`、`registry.go:462`、`stream.go:349/1097`、`watch.go:465`），符合任务书允许的简化；
- `TestC1CandidateCarriers` 用 `docker.io`（policyHost）与 `authoritative.example`（identityHost）构造，断言 `id.Host()=="docker.io"`、`rid.LogicalHost()=="authoritative.example"` 且两者不相等。

### 2.5 `CredentialTargetHost` 与 `CredentialView`

- `internal/v2auth/policy.go:28-30`：`PolicySnapshot.CredentialTargetHost` 为独立字段；
- `internal/store/policy.go:100-105/167-172/196-199`：官方与候选策略构造均显式设置 `CredentialTargetHost`；
- `internal/v2auth/identity.go:300-331`：`AuthorizeCredentialWithPolicy` 只读显式参数 policy，不读 Context；`snap.Host`、`policy.CredentialTargetHost`、`policy.LogicalHost`、`id.Host()` 四者经 `CredentialHostKey` 必须相等且非空；
- `internal/gateway/registryprivate.go:410-470`：`credential()` 在读取前完成身份/策略/目标三方键校验（`:417-428`），读取前即拒绝不一致；`:429-430` 明确使用实际 `policy.CredentialTargetHost`；`:445` 以该值调用 `CredentialView`；读取后再校验 `raw.Host` 键（`:453-457`）；
- `internal/gateway/registryprivate.go:367-408`：stale 重解析使用显式 `p2`，`p2.CredentialTargetHost==""` 直接 fail closed，不沿用旧值、不落回 `LogicalHost`。

`TestRegistryCredentialViewUsesActualCredentialTargetHost` 断言 `CredentialView` 收到的精确值是 `registry-1.docker.io`；`TestRegistryCredentialViewDoesNotUseLogicalHost` 断言不得退回 `docker.io`。

### 2.6 D3 权威身份不回退

`internal/gateway/gateway.go:740-761`：

- 候选跨 Origin 仍按 GW-02 拒绝，仅新增指标与可审计日志；
- `sourceRegistry` 初始为空，只有 `rid.Valid()` 时才写入 `rid.LogicalHost()` 并追加 `rid.SourceID()`（`:755-759`）；
- 无 `p.SourceID`、`p.LogicalHost` 或 `Identity` 回退；
- 日志字段只含 `request_id`、`source_registry`、`current_origin`、`candidate_origin`、`deny_reason`、`matched_rule`，可含 `source_id`；不含 Token、凭据或请求头。

`TestD3CrossOriginDenialWithoutAuthorityDoesNotFallback` 在仅注入旧 `PolicySnapshot`、不注入权威身份时断言日志中不出现 `source_id=7` 与 `policy-fallback.example`；`TestD3CandidateCrossOriginDenialObservation` 注入 `SECRET-TOKEN`/`SECRET-COOKIE` 并断言日志中不出现其值及 `Authorization`/`Cookie`。

## 3. 具名测试实跑（非空转）

环境：

```text
PATH=/opt/data/cache/scratch/toolchains/go/bin:$PATH
GOPATH=/opt/data/cache/scratch/g0-gopath
GOCACHE=/opt/data/cache/scratch/g0-gocache
GOTOOLCHAIN=local GOFLAGS=-buildvcs=false TMPDIR=/tmp
go version go1.27.3 linux/amd64
```

命令：

```bash
go test ./internal/v2auth ./internal/gateway -run '^(TestC1OfficialCarriers|TestC1CandidateCarriers|TestC1CandidateIdentityUsesPolicyHostNotIdentityHost|TestC1OfficialWithoutOriginFailsClosed|TestC1OfficialUpstreamAloneFailsClosed|TestC1IdentityRejectsInvalidHostAndOriginMismatch|TestC1AuthorizeCredentialWithPolicyIgnoresContextPolicy|TestIdentityConstructors|TestRegistryRequestIdentityAuthorityAndValidity|TestCredentialTargetHostIsTheOnlyCredentialBinding|TestRegistryCredentialViewUsesActualCredentialTargetHost|TestRegistryCredentialViewDoesNotUseLogicalHost|TestD3CrossOriginDenialWithoutAuthorityDoesNotFallback|TestD3CandidateCrossOriginDenialObservation|TestD3CandidateSameOriginNotCrossOriginDenied)$' -count=1 -v
```

结果：`RC=0`；15 个顶层测试均为 `--- PASS`，两包 `ok`；无 `FAIL`/`SKIP`。任务要求的 7 项全部在列且实际执行（含 `TestC1OfficialCarriers`、`TestC1CandidateCarriers`、`TestRegistryRequestIdentityAuthorityAndValidity`、`TestCredentialTargetHostIsTheOnlyCredentialBinding`、`TestRegistryCredentialViewUsesActualCredentialTargetHost`、`TestRegistryCredentialViewDoesNotUseLogicalHost`、`TestC1IdentityRejectsInvalidHostAndOriginMismatch`）。

补充执行：

```bash
go test ./internal/v2auth ./internal/gateway -run '^(TestC1RegistryPlanRequiresIdentityHost|TestCredentialHostKeyASCIIOnlyAndExactPort)$' -count=1 -v
```

结果：`RC=0`，2/2 PASS。

日志与 SHA-256：

- `/opt/data/cache/scratch/c1-closure/security/r07-named-tests.log`：15 个顶层 `--- PASS`，SHA-256 `d8a79ffcbca5044dfcd6c1e8cf5f55ece9e6517eefc7a8aac4c07d39c677209a`；
- `/opt/data/cache/scratch/c1-closure/security/r07-extra-tests.log`：2 个 `--- PASS`，SHA-256 `706621d611d6414b3f347f999441c8a5677ce0ca70c37a81176abc06156eb2e5`。

非空转说明：这些测试均含实际断言，不是“无测试可跑”。例如 `TestRegistryRequestIdentityAuthorityAndValidity` 覆盖官方/候选构造、Docker Hub 别名、负 `sourceID`、空 Host、非 ASCII、路径、候选携带 Origin、官方缺/坏/不匹配 Origin、official IP、official IP:port 与零值 `Valid()==false`；`TestC1IdentityRejectsInvalidHostAndOriginMismatch` 同时覆盖 Identity 的非法 Host、Origin 不一致、IP 与端口不一致；`TestCredentialTargetHostIsTheOnlyCredentialBinding` 覆盖合法通过、`CredentialTargetHost` 不一致、空/端口/路径/非 ASCII 全部 fail closed；两个 `TestRegistryCredentialView*` 覆盖实际 target 与禁止 `LogicalHost` 的正反断言。

## 4. r5 日志与代码 SHA 绑定

- `docs/evidence/3.5.28/g2/logs/c1-d3-r5-gate.log:1`：`HEAD=de1ba5922d803aaa09fa381941f567e8d57c929c`；
- 同日志 `:97`：`DONE HEAD=de1ba5922d803aaa09fa381941f567e8d57c929c`；
- `docs/evidence/3.5.28/g2/logs/c1-d3-r5-named-tests.log:1`：`HEAD=de1ba5922d803aaa09fa381941f567e8d57c929c`；
- 门禁 6 项均为 `EXIT: 0`（gofmt、git diff --check、build、vet、test、race test）；
- 磁盘与 `git show HEAD:<path>` 的 blob SHA-256 一致：
  - `c1-d3-r5-gate.log` = `7790e00a8f9ce116493ff69f247ff357a2b37c7d6a4ff7f2752280528dbfba81`
  - `c1-d3-r5-named-tests.log` = `aeaddc685edd15b779893c26f460a5a5f7124c44623d33a3670292fbde082e3c`
- `git diff --name-only de1ba59..HEAD -- internal | wc -l` = `0`；`git diff --stat de1ba59..HEAD -- . ':(exclude)docs'` 为空；即当前代码/测试与 `de1ba59` 等价。

说明：r5 为单次运行结果，`G2-GATE-FLAKE-01`（基线既有 `TestT52ReserveRCommitRace` 竞态）仍须在 G2 最终验收前单独修复复核；该事项不属于 R-07，也不因本报告关闭。

## 5. 边界与禁止项核查

| 检查项 | 证据 | 结论 |
|---|---|---|
| 是否放宽 GW-02 | `gateway.go:738-761` 对候选跨 Origin 仍直接 `ErrPolicyMissing` 拒绝；仅增指标/日志；`TestD3CandidateCrossOriginDenialObservation` 与 `TestD3CandidateSameOriginNotCrossOriginDenied` 正反验证 | 未放宽 |
| 是否记录 Token/凭据 | D3 `attrs` 仅 `request_id`/`source_registry`/`current_origin`/`candidate_origin`/`deny_reason`/`matched_rule`/`source_id`；测试注入 `SECRET-TOKEN`、`SECRET-COOKIE` 并断言不出现 | 未记录 |
| 是否新增未批准 CDN allowlist | 生产 Go/YAML/JSON 中无 CDN allowlist/`azureedge`/`cloudfront`/`amazonaws` 条目；R-06 仍 `OPEN_G2`；本批仅做拒绝观测 | 未新增 |
| 是否把未批准 CDN Host 放入 allowlist | 同上，且 `C1-D3-IMPLEMENTATION.md:23` 明确运行时 allowlist 未实施 | 未发生 |
| 是否提前关闭 R-13 或其他 finding | 本报告只裁决 R-07；`G2-FINDINGS-MATRIX.md:67` 的 R-13 仍为 `FIXED_PENDING_REVIEW` | 未关闭 |

## 6. 残余观察（不构成 P0/P1/P2）

1. `identityHost` 未在 `gateway` 层先归一后再传入两个构造函数，而是由 `NewOfficialIdentity` 与 `NewRegistryRequestIdentity` 各自调用同一 `normalizeOfficialHost`。两者输入相同、函数相同，结果一致；属实现形式与任务书“统一归一一次”的措辞差异，无可观察安全影响，不阻断 R-07。
2. r5 全量门禁为单次运行，且 `G2-GATE-FLAKE-01` 未修复；如前述，属 G2 最终验收事项，不在 R-07 范围。
3. 本报告未自行构造公网/真实 CDN 流量；结论依据冻结契约、静态实现审查与具名测试，符合“Finding 定向关闭复核”的边界。

## 7. 最终裁决

- **verdict=PASS**
- **P0=0，P1=0，P2=0**
- **R-07 允许转 CLOSED。**
- **R-13 不允许由本报告关闭**，仍为 `FIXED_PENDING_REVIEW`；其他 finding 状态不变。
- 未修改仓库；未提交、推送、合并、打 tag。
