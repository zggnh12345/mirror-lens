# G2 实施验收记录（3.5.28）

- 分支：`feat/3.5.28-g2`（本地分支；未合并 `main`、不打 tag）
- G2 起点：`7c13c3e158cac0760db201b5e26fff63a2a46482`
- 当前代码/测试 HEAD：`efeae4442a3f6d65434b5e42d7d1e91c85e68ae4`（U4 批 1–10 完成；B4/B5 与剩余 16 项复核全部 PASS；全量 `TMPDIR=/tmp` RC=0；未推送）；（C3 空表 allowlist：`logs/c3-gate.log` 6 项 EXIT 0、具名 `logs/c3-named-tests.log` 31/31、静态守卫通过；两路复核 `PASS`，`R-06` 已关闭）；历史 C2 `e2789f6`（C2 第二轮证据复核 `R2-P1-01` 修复：链测试夹具按生产形态预置初始 hop，反事实每跳新建链会失败；门禁 `logs/c2-r3-gate.log`（SHA-256 `a7ea6dfca1df2829b2f05803cce0b4ebc81764f2e5177b6352745bcdb065da57`，6 项 EXIT 0、0 FAIL）；具名测试 `logs/c2-r3-named-tests.log`，21/21 PASS，SHA-256 `7edc3b1e97a385c7ff7ceedd0013cd2539dea7f337dd2c1d8d9c21ef79b8a9d7`；反事实 `logs/c2-r3-counterfactual-perhop-chain.log`，SHA-256 `1e9920b4d25d822dd624708ba928fec77a08f7629cdc94621c0d3f36f94e052e`；第三轮安全/契约与证据/验收复核均 `PASS`（P0=P1=P2=0），`R-03` 已在 C2 范围转 `CLOSED`）
- 历史 C2 快照：`91573b7`（首轮 P1/P2 修复）、`fe62e21`（初始实施）
- 首次报告提交 HEAD：`47384a31790e48f19dc668bdc9791c1bf64f2679`（验收报告首次落盘；本文件为后续现场修正）
- 推送核验：`de1ba59`、`63529de`、`fe62e21`、`91573b7`、`e2789f6` 及本轮 C2 文档尚未推送；只有实际 `git push` 后 `git rev-parse HEAD` 与远端一致、且 `git status --short` 为空时才可记为已推送。远端仍为 `60e2e5b504a1b37e0a420d1b7d34a7c9afe94b0a`（历史已核验）。
- 当前阻断：Redirect 三批已全部收口（C1/C2/C3 均两路 `PASS`）；G2 其余 10 项 Finding（PARTIAL 1 / COVERED 7 / OPEN_G2 2）仍未关闭，G2 未全量验收。
- 结论：**未通过 G2 全量验收**。当前 `CLOSED=71`（U1 四项、`R-07`/`R-13`/`R-03`/`R-06`、U2 七项、U3 复核关闭 16 项、U4 复核关闭 39 项）；其余 10 项（PARTIAL 1 / COVERED 7 / OPEN_G2 2）仍未关闭。

## 1. 已实施提交

| 提交 | 内容 |
|---|---|
| `15b6dd6` | G2 授权登记 |
| `66331a1` | G2 台账 |
| `054c61f` | EP-P0-01 无可路由 Endpoint 失败关闭 |
| `3282506` | EP-P0-02 旧 PATCH 禁止改址 |
| `aa9a0fd` | G0-REALM-P0-01 Endpoint 级 Realm 写入 |
| `28a34b4` | GW-01 候选策略 target-first |
| `6416d27` | GW-02/R-01/R-02 逐跳重定向分类与 no-reauth |
| `ce21441` | P1 batch 1：Endpoint 准入/配额/批量/Trust/Probe/Resolver |
| `e8bfdf1` | P1 batch 2：Endpoint SNI、Token Transport 隔离、重定向快照校验 |
| `0504b4a` | RESOLVER-P2-5 DNS 超时分类 |
| `71b594a` | G0-CANCEL-02 context 取消/超时透传 |
| `367150a` | G0-REALM-P1-01/P1-09 单 Endpoint 策略读取 |
| `dfbb4f3` | G0-REALM-P1-02 Host 策略不写退役 Endpoint |
| `c6f1fc1` | F1 竞态测试断言收敛到存活 Endpoint |
| `4cc5a79` | REALM-GET 读路径归属/退役校验 |
| `7d90eda` | EP-TX AddSource 同连接 BEGIN IMMEDIATE、准入、caps-before-realm |
| `41c4052` | EP-BATCH 显式 boolean、Realm 初始化与派生字段 |
| `beffcc2` | EP-GEN 单项 preferred/enabled 幂等代际 |
| `6e17cb4` | TOKEN-GEN Guard/Transport 装配代际 |
| `7b52dab` | G3 P1-A/P1-C/R-02 修复与证据修订 |
| `aee15a3` | P1-B 活动集合/退役历史分离，`retired_endpoint_ids` 全量升序 |
| `40b838a` | P1-B GET/PUT 往返，墓碑二次 DELETE 幂等 |
| `87b1c64` | P1-A preferred 策略继承、P1-C 无 host caps 回滚具名测试 |
| `f67fbe6` | U1 EndpointBatchState 单快照、PUT 写事务返回状态、P2 回归 |
| `7d42fb4` | Redirect C1 身份/初始快照载体 + D3 跨 Origin 拒绝观测（首轮复核 `CHANGES_REQUIRED`） |
| `00ad537` | C1/D3 复核修复：Origin 唯一来源、身份 Host/Origin 绑定、逐跳候选身份、凭据前置检查、快照 clone、D3 同 Origin 测试 |
| `2642dbb` | C1/D3 第二轮 P2：`CredentialHostKey` error/别名、显式策略门禁、CredentialView 实际 Host、policy clone、具名测试与 D3 观测断言 |
| `cbb0751` | 契约门禁方案 A：删除 IP[:port] 凭据例外，私有认证夹具改逻辑域名 + 回环缝 |
| `140f31b` | 独立 `RegistryRequestIdentity`，权威身份与逐跳凭据身份分离（第三轮复核版） |
| `de1ba59` | 第三轮复核 P2：官方 Host/Origin 重绑定、权威身份校验、D3 无回退、凭据 Host 严格比较与别名回归测试 |
| `fe62e21` | C2 逐跳分类与 snapshot 写回：O/A/disabled/retired/Unknown、B legacy 无认证、Store 生命周期分类、链共享 state |
| `91573b7` | C2 首轮独立复核 P1/P2 修复：B→O 清头、hop-state no-reauth 具名测试、初始 context 链测试、D3 target_class 断言、死代码边界说明 |
| `e2789f6` | C2 第二轮证据复核 `R2-P1-01` 修复：测试夹具按生产形态预置 Initial hop，第二跳 apply 前断言共享链，反事实每跳新建链必须失败 |
| `c516778` | C3 唯一权威 allowlist 模块与空生产表：四元组键、exact-only、ASCII-only、443-only、IP/userinfo 拒绝、空表 fail closed |
| `ca97e60` | C3 官方 B 类接线：非 O 跨 Origin 查表，命中才放行并写 `cdn_allowlist`，空表/未命中/非法目标 503；O/A/GW-02 不变 |
| `aa16135` | C3 文档、c3 日志与两路复核报告归档；R-06 关闭记录 |
| `86312bc` | U4 剩余 15 项：Merge 准入/base_url、Realm 零活动/多 preferred、Trust 拒绝审计/fail-closed、SNI、Guard、取消透传及具名测试 |
| `efeae44` | P1-5 TLS 单次解析证据：抽 `tlsDialTarget`、注入 `lookupNetIP`，4 个 `TestP15*` 判别测试 |

## 2. 门禁结果（C1/D3 第三轮 P2 修复代码 HEAD `de1ba59`，日志 `logs/c1-d3-r5-gate.log`）

- `gofmt -l .`：空
- `git diff --check`：通过
- `go build ./...`：通过
- `go vet ./...`：通过
- `go test ./... -count=1`：全部包 `ok`，无 FAIL
- `go test -race ./... -count=1`：全部包 `ok`，无 FAIL
- 环境：Go 1.27.3 linux/amd64，`TMPDIR=/tmp`，`GOTOOLCHAIN=local`
- 归档日志：`docs/evidence/3.5.28/g2/logs/c1-d3-r5-gate.log` SHA-256 `7790e00a8f9ce116493ff69f247ff357a2b37c7d6a4ff7f2752280528dbfba81`
- 具名测试日志：`docs/evidence/3.5.28/g2/logs/c1-d3-r5-named-tests.log` SHA-256 `aeaddc685edd15b779893c26f460a5a5f7124c44623d33a3670292fbde082e3c`（19/19 PASS）
- 日志内逐条记录命令与 `EXIT: 0`：gofmt、diff-check、build、vet、普通测试、race 共 6 项；普通/race 各 35 个包 `ok`
- 稳定性边界：r5 是单次运行结果，不宣称全量测试可稳定复现；`internal/unified` 的 `TestT52ReserveRCommitRace` 为基线既有竞态，登记 `G2-GATE-FLAKE-01`（复现与归属见 `G2-CURRENT-STATE.md` §7），不在 C1 授权范围，G2 最终验收前须单独修复。

### 2.1 C2 门禁（初始代码 HEAD `fe62e21`，日志 `logs/c2-gate.log`）

- `gofmt -l .`：空
- `git diff --check`：通过
- `go build ./...`：通过
- `go vet ./...`：通过
- `go test ./... -count=1`：全部包 `ok`，无 FAIL
- `go test -race ./... -count=1`：全部包 `ok`，无 FAIL
- 归档日志：`docs/evidence/3.5.28/g2/logs/c2-gate.log`，6 项 `EXIT: 0`、0 `FAIL`，SHA-256 `585bbab527737fde27f8c4038db10001f3af353468d3418bba03348772797427`
- 具名测试：`docs/evidence/3.5.28/g2/logs/c2-named-tests.log`，17/17 PASS、0 FAIL，SHA-256 `ebf53df83d80f2599214b6899e23b6d9ee00ee81d6ffa184cfb7df89725caa11`
- 稳定性边界同 r5：单次门禁通过不等于全量稳定；`G2-GATE-FLAKE-01` 仍在 C2 之外。

### 2.2 C2 首轮复核修复门禁（最终代码 HEAD `91573b7`）

- `gofmt -l .`：空；`git diff --check`、`go build ./...`、`go vet ./...`、`go test ./... -count=1`、`go test -race ./... -count=1` 均为 `EXIT: 0`
- 归档日志：`docs/evidence/3.5.28/g2/logs/c2-r2-gate.log`（SHA-256 `0ec2dc63d0d1c5d6fe12c2b9afcd0ad57a5e1844c882d656581e770ee3a7b47f`，6 项 EXIT 0、0 FAIL）
- 具名测试：`docs/evidence/3.5.28/g2/logs/c2-r2-named-tests.log`，21/21 PASS、0 FAIL，SHA-256 `27d742f17d66d10db6fb28a66c034f4b57c7cd8ea87cc4050d9cdfdc76a528fe`
- 稳定性边界同 2.1：`G2-GATE-FLAKE-01` 不在 C2 范围。

### 2.3 C2 第二轮复核修复门禁（最终代码 HEAD `e2789f6`）

- `gofmt -l .`：空；`git diff --check`、`go build ./...`、`go vet ./...`、`go test ./... -count=1`、`go test -race ./... -count=1` 均为 `EXIT: 0`
- 归档日志：`docs/evidence/3.5.28/g2/logs/c2-r3-gate.log`（SHA-256 `a7ea6dfca1df2829b2f05803cce0b4ebc81764f2e5177b6352745bcdb065da57`，6 项 EXIT 0、0 FAIL）
- 具名测试：`docs/evidence/3.5.28/g2/logs/c2-r3-named-tests.log`，21/21 PASS、0 FAIL，SHA-256 `7edc3b1e97a385c7ff7ceedd0013cd2539dea7f337dd2c1d8d9c21ef79b8a9d7`
- 反事实自检：`docs/evidence/3.5.28/g2/logs/c2-r3-counterfactual-perhop-chain.log`，`COUNTERFACTUAL_RESULT=EXPECTED_FAIL`，SHA-256 `1e9920b4d25d822dd624708ba928fec77a08f7629cdc94621c0d3f36f94e052e`
- 稳定性边界同 2.1：`G2-GATE-FLAKE-01` 不在 C2 范围。
- 第三轮独立复核：安全/契约与证据/验收均 `PASS`（P0=P1=P2=0），报告归档 `c2-review/REVIEW-C2-SECURITY-R3.md`（SHA-256 `95546033e0916adaf7eec06795a5b9e6788453d890d6e81ba75f77c27b52198c`）与 `c2-review/REVIEW-C2-EVIDENCE-R3.md`（SHA-256 `526dc852d2a59cafb222746ebe9ed6b9a93fb3179d4066ee2521bff247206df8`）；`R-03` 在 C2 范围转 `CLOSED`。

### 2.4 U4 剩余 16 项具名测试（HEAD `efeae44`）

- 命令：`TMPDIR=/tmp go test ./... -count=1`，37 包全 `ok`；`go test ./internal/probe -race -count=1` `ok`。
- Endpoint/Realm/Trust：`TestU4MergeRejectsFakeIPEndpoint`、`TestU4MergeRecomputesBaseURL`、`TestU4AddSourceHostNoActiveEndpointFails`、`TestU4RealmReadRejectsMultiplePreferred`、`TestU4RealmListShowsEndpointAndReason`、`TestConfirmHostAPIRejectionIsAudited`、`TestEndpointRouteChangeRefreshesTrustedSnapshot`、`TestSourceDisableRefreshesTrustedSnapshot`。
- SNI/出站/取消：`TestSN06_SNITouchSchedulesImmediateProbe`、`TestSN06_SNITouchInvalidatesOldTLSFailure`、`TestU4ProbeUsesEndpointSNI`、`TestU4GatewayUsesEndpointSNI`、`TestU4EndpointProbeRejectsPrivateWithoutOptIn`、`TestGW01_CanceledContextSkipsResolution`。
- Resolver/IP：`TestAllowPrivateDoesNotAllowSpecialPurpose`、`TestFakeIPRangeBoundaries`、`TestCheckURLRejectsFakeIPLiteral`、`TestDefaultStillBlocksPrivateAndFakeIP`、`TestAllowPrivateStillAllowsRFC1918AndULA`、`TestCompatAllowPrivateKeepsRFC1918AndULA`、`TestTokenGuardNilUsesIndependentClone`、`TestP15TLSInfoResolvesOnceAndDialsLiteral`、`TestP15TLSInfoResolveFailureDoesNotFallbackToDial`、`TestP15TLSDialTargetHonorsIPFamily`、`TestP15TLSDialTargetEmptyAfterFamilyFilterFails`。
- 独立复核：15 项三路只读复核 `PASS`；P1-5 首轮 `CHANGES_REQUIRED`，补证后单路复审 `PASS`。报告 `u4-review/REVIEW-U4-REMAINING.md`。

## 3. 未完成项（阻断 G2 PASS）

- `R-10`：`PARTIAL_PENDING_REVIEW`；A2/§5.9 按 `TOKEN-GEN-RULING` 排除，未整体关闭。
- `P2-4`、`P2-6`：`OPEN_G2`；FakeIP Resolver/Dial 范围，所有者裁决延期/范围外，不得转 `CLOSED`。
- `EP-P1-07`、`G0-REALM-P1-03/04/08`、`SN-05`、`OB-02`、`G0-CANCEL-01`：`COVERED_BY_P0_POTENTIAL`，按台账口径未单独关闭。
- `G2-GATE-FLAKE-01`：`internal/unified.TestT52ReserveRCommitRace` 基线既有竞态（`budget.go:133-146/163-164`），G2 最终验收前须单独修复。
- 外部范围：G3B-B 官方跨 Origin allowlist 仍 OPEN；G3 三线复核仍待以 `40b838a` 为新基线重跑，旧报告基线 `6e17cb4` 不能证明修复后代码通过。

## 4. 未验证

- 真实网络重定向链、真实 DNS/TLS 拨号、真实凭据/Token 行为、CDN allowlist 运行时效果
- 默认 `/opt/data` TMPDIR 下 `TestMigrateModePreserved` 的 700/640 权限差异（本记录使用 `TMPDIR=/tmp`）
- 全量测试稳定性：`TestT52ReserveRCommitRace` 为基线既有竞态，单次门禁通过不能证明其稳定；已登记 `G2-GATE-FLAKE-01`，未在本轮修复。
- 远端分支推送状态：历史提交 `47384a3` 的推送已核验；本轮 `de1ba59`、`63529de`、`fe62e21`、`91573b7`、`e2789f6` 及 C2 文档尚未推送。远端 CI/状态检查不作为通过证据：未查到与 `47384a3` 关联的 push workflow run。