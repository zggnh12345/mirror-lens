# REVIEW-C2-EVIDENCE-R2 — Mirror Lens 3.5.28 G2-C2 第二轮独立证据与验收复核

- 仓库/分支：`/opt/data/cache/scratch/3.5.27-impl` / `feat/3.5.28-g2`
- 代码 SHA：`91573b7e1844886430e4d659648aae2663412d65`
- 文档 HEAD：`388842d5dc124a4809e1817f918836ccb0a5d313`
- 方式：只读；仓库零修改、无 commit/push/merge/tag；探针、日志、报告仅写在仓库外 `/opt/data/cache/scratch/c2-review-r2/`
- 环境：`PATH=/opt/data/cache/scratch/toolchains/go/bin:$PATH`、`GOPATH=/opt/data/cache/scratch/g0-gopath`、`GOCACHE=/opt/data/cache/scratch/g0-gocache`、`GOTOOLCHAIN=local`、`TMPDIR=/tmp`
- 复核日期：2026-12-07（CST）

## 结论

**verdict = CHANGES_REQUIRED**

- P0 = 0
- P1 = 1（R2-P1-01：首轮 P1-01 仅字面修复，链载体证据缺口未实质闭合）
- P2 = 0
- 另有 1 项观察 O-R2-01（裁决包页首状态字段滞后，不计 finding）和 1 项已登记非 C2 flake（`G2-GATE-FLAKE-01`，不计 C2 finding）。

**R-03 建议：保持 `FIXED_PENDING_REVIEW`，本轮不得转 `CLOSED`。** 首轮两项 P1 中 P1-02 与四项 P2、安全线四项 P2 均已逐项闭合；但 P1-01 的核心反事实检验失败：把 `WithRedirectHopState` 退化为“每跳新建链”后，21 项具名测试仍 21/21 PASS。首轮 P1-01 正是要求具名测试能区分该退化。修复后需重新跑 21 项与门禁，并由独立 Reviewer 针对具体 Finding、具名测试与最终 SHA 复核，方可仅在 C2 范围关闭 R-03。

**R-03 关闭范围裁决：按已生效的 D3/D4 与 `C2-HOP-CLASSIFICATION.md:57-59`，C/External allowlist 属 `R-06`/C3，不属于 R-03 关闭范围；不新增 R-03a/b。R-06 继续 `OPEN_G2`。**

---

## 1. HEAD / 代码 SHA / 日志 SHA 绑定与仓库清洁度

```text
$ cd /opt/data/cache/scratch/3.5.27-impl
$ git rev-parse HEAD
388842d5dc124a4809e1817f918836ccb0a5d313
$ git status --porcelain | wc -l
0
$ git branch --show-current
feat/3.5.28-g2
$ git diff 91573b7e1844886430e4d659648aae2663412d65..HEAD -- internal | wc -c
0
$ git merge-base --is-ancestor 91573b7e1844886430e4d659648aae2663412d65 HEAD && echo YES
YES
$ git show --stat --oneline 388842d
388842d docs(3.5.28): record C2 first-review fixes and second-round gates
 12 files changed (全部 docs/evidence/3.5.28/g2/**, 无 internal/**)
$ git ls-remote origin refs/heads/feat/3.5.28-g2
60e2e5b504a1b37e0a420d1b7d34a7c9afe94b0a  refs/heads/feat/3.5.28-g2
```

日志 SHA 与首末行：

```text
$ sha256sum docs/evidence/3.5.28/g2/logs/c2-r2-gate.log
0ec2dc63d0d1c5d6fe12c2b9afcd0ad57a5e1844c882d656581e770ee3a7b47f
$ sha256sum docs/evidence/3.5.28/g2/logs/c2-r2-named-tests.log
27d742f17d66d10db6fb28a66c034f4b57c7cd8ea87cc4050d9cdfdc76a528fe
$ sed -n 1p .../c2-r2-gate.log
HEAD=91573b7e1844886430e4d659648aae2663412d65
$ tail -1 .../c2-r2-gate.log
DONE HEAD=91573b7e1844886430e4d659648aae2663412d65
$ sed -n 1p .../c2-r2-named-tests.log
HEAD=91573b7e1844886430e4d659648aae2663412d65
$ tail -1 .../c2-r2-named-tests.log
DONE HEAD=91573b7e1844886430e4d659648aae2663412d65
$ rg -c '^EXIT: 0' .../c2-r2-gate.log
6
$ rg -c '^--- FAIL:|^FAIL' .../c2-r2-gate.log
（无输出，0）
$ rg -c '^=== RUN   Test' .../c2-r2-named-tests.log
23   # 21 顶层测试 + 2 个子测试
$ rg -c '^--- PASS: Test' .../c2-r2-named-tests.log
21
```

文档登记 SHA 实测一致：`G2-ACCEPTANCE.md:5,77,78`、`G2-CURRENT-STATE.md:10`、`G2-LEDGER.md:53`、`C2-HOP-CLASSIFICATION.md:93` 登记的 `0ec2dc63…`/`27d742f1…` 与上面 `sha256sum` 输出完全相同；`C2-HOP-CLASSIFICATION.md:97` 登记的首轮报告 SHA `6aa9c40d…`/`ba73fffd…` 也与 `sha256sum c2-review/REVIEW-C2-EVIDENCE-R1.md` / `REVIEW-C2-SECURITY-R1.md` 实测一致。文档 HEAD `388842d` 的 `internal/` 差异为 0 字节，故门禁对 C2 代码仍有效。

结论：绑定一致、工作区干净、未推送状态与 `G2-ACCEPTANCE.md:7` 一致。**该项通过。**

---

## 2. 首轮 P1/P2 逐项闭合核查

### 汇总

| 首轮 Finding | 结论 | 关键证据 |
|---|---|---|
| 证据 P1-01（多跳测试未覆盖标准库初始 context + 共享链） | **未闭合（R2-P1-01）** | 测试字面改用 `initialCtx`，但 fixture 的 `initialCtx` 无共享链；反事实退化“每跳新建链”后 21 项仍全 PASS |
| 证据 P1-02（hop-state no-reauth 主路径无具名测试） | 闭合 | `g2_redirect_test.go:149` `TestRegistryAuthTransportHopStateNoReauthSkipsTokenFetch`；`registryprivate.go:202-212` |
| 证据 P2-01（O 初始快照 vs 当前 ctx policy 未区分） | 闭合 | `redirect_c2_test.go:32-50` |
| 证据 P2-02（矩阵 6 个 CLOSED 行 8 列） | 闭合 | 解析矩阵 81 数据行全部 9 列 |
| 证据 P2-03（`R-04/R-06 仍 OPEN` 残留） | 闭合 | `G2-ACCEPTANCE.md:85`、`G2-CURRENT-STATE.md:80,82` |
| 证据 P2-04（C/External allowlist 归属歧义） | 闭合 | `C2-HOP-CLASSIFICATION.md:57-59`、`G2-FINDINGS-MATRIX.md:62` |
| 安全 SEC-C2-01（B→O 清头被丢弃） | 闭合 | `gateway.go:733-746`；`redirect_c2_test.go:153-171` |
| 安全 SEC-C2-02（hop-state no-reauth 无测试） | 闭合 | 同 P1-02 |
| 安全 SEC-C2-03（D3 `target_class/target_endpoint_id` 未断言） | 闭合 | `d3_cross_origin_observation_test.go:69-92`；具名日志第 103-107 行 |
| 安全 SEC-C2-04（死代码/误导注释） | 闭合（按“至少说明非生产路径”档） | `gateway.go:680-686,810-817` 注释；`rg 'recheckRedirectPolicy\(|isBlobPlan\(' internal` 仅测试调用 |

### R2-P1-01（P1）：P1-01 未实质闭合——具名测试仍无法区分链 holder 是否跨跳共享

证据链：

1. `91573b7` 的字面改动确实存在：
   - `internal/gateway/redirect_c2_test.go:137` `initialCtx := first.Context()`（在首跳 `applyRedirectPolicy` 之前保存）；
   - `:143` `second := httptest.NewRequest(...).WithContext(initialCtx)`；
   - `:177,183` 同样改用 `initialCtx`；注释也改成“标准库构造下一跳时使用初始请求 context”。

2. 但测试夹具 `officialRedirectFixture`（`redirect_c2_test.go:14-25`）与 `candidateCtx`（`g2_redirect_test.go:77-85`）都**没有**生产起点的逐跳状态。`withRegistryPolicy` 在生产中先写 `Initial + Policy + Snapshot` 并创建共享链（`gateway.go:1001-1011`）；夹具只写 `WithPolicy`/`WithInitialOfficialSnapshot`/身份。

3. `WithRedirectHopState` 创建链时把链挂到**返回的新 context**（`internal/v2auth/redirect_state.go:237-249`），context 不可变，故首跳在 `first` 上创建的链不会出现在已保存的 `initialCtx` 中。

只读 overlay 探针（仓库外文件经 `-overlay` 映射，不修改仓库；日志 `local-r2-probe.log`）：

```text
$ go test -overlay=.../overlay-r2.json ./internal/gateway -run '^TestProbeR2InitialCtxChain$' -count=1 -v
r2_probe_test.go:21: initialCtx BEFORE hop1: NO chain
r2_probe_test.go:29: initialCtx AFTER hop1: NO chain (chain only attached to first's new context)
r2_probe_test.go:35: second request: NO chain
r2_probe_test.go:40: second request: NO local hop state
EXIT=0 ; STATUS=0
```

决定性反事实（把 `WithRedirectHopState` 改为“每跳新建链、不复用 ctx 中已有链”，即 R1 P1-01 描述的退化；其余代码与测试不变）：

```text
$ go test -overlay=.../overlay-r2-perhop-chain.json \
    ./internal/store ./internal/v2auth ./internal/gateway -count=1 -v \
    -run '^(21 项具名测试)$'
RUN=23 PASS=21 FAIL=0
EXIT=0 ; STATUS=0
日志 /opt/data/cache/scratch/c2-review-r2/evidence/local-r2-counterfactual-perhop-chain.log
SHA-256 6b4212070347fd864fdec3448ff6fd85e453ca253a5a5880eceebec465c2b8d5
```

对照：完全移除链（`overlay-r2-nochain.json`）会使 2 项测试失败（`TestOfficialLegacyCDNChainContinuesWithoutPolicy`、`TestRedirectChainHolderSurvivesNextHop`），说明现有断言只锁定“链结构存在”，并不锁定“链从初始 context 跨跳共享”。而 R1 P1-01 明确要求区分的是“共享链 holder”与“每请求新建链”；当前 21 项对此无判别力。

补充证据：`redirect_c2_test.go:147` 与 `:192` 的链断言都在 `applyRedirectPolicy(second, ...)` **之后**读取 `second` 的新 context；`:185` 的 `PolicyFromContext` 断言在 apply 之前，但夹具的 `candidateCtx` 自带 `WithPolicy`，无链也会通过。

影响：当前代码行为经首轮 overlay 探针验证可用（P0=0），但 C2 的核心多跳载体仍缺具名测试证据；若链共享回归为每跳新建，21 项与门禁仍全绿，生产上第二跳会丢分类/策略。

修复要求：
- 让夹具的初始 context 按生产形态先写入 `Initial` 跳状态（`WithRedirectHopState`，带 Policy+Snapshot），再保存 `initialCtx`；或在首跳前调用 `withRegistryPolicy` 生成初始 ctx。
- 在第二跳 `applyRedirectPolicy` **之前**断言 `RedirectChainStateFromContext(second.Context())` 能读回首跳状态（`NoReauth`/`Cleared`/`Basis` 或 A 的目标 snapshot），并保留 apply 后的 hop 数断言。
- 用同样的反事实 overlay 自检：改为每跳新建链后，修复后的具名测试必须失败。
- 重跑 21 项具名测试与 C2 门禁，绑定新最终 SHA 后再由独立 Reviewer 判定。

### 其余首轮项闭合证据

- **P1-02**：`g2_redirect_test.go:149-189` 构造 `NewRedirectHopState(RedirectStageRedirect,1,CDN).WithNoReauth().WithCleared().WithBasis(legacy_cdn)` 并经 `WithRedirectHopState` 注入；`registryprivate.go:202-212` 在 hop state 存在且 `NoReauth()` 时清 `Authorization`/`Cookie` 后直接 `base.RoundTrip`，不取 Token；测试断言 `baseCalls==1`、401 透传、Token 缓存 0 条。`TestR02_NoReauthSkipsTokenFetch`（`:191`）保留旧兼容分支回归。闭合。
- **P2-01**：`redirect_c2_test.go:16-22` 夹具当前 ctx `CredGen=1`/`Realms=[auth.example]`，`:33-37` 把初始快照覆盖为 `CredGen=9`/`Realms=[initial.example/token]`，`:49-50` 断言 O 读回 initial 值。闭合。
- **P2-02**：解析 `G2-FINDINGS-MATRIX.md`：表头 9 列，81 个数据行全部 9 列，0 个短行；状态计数 `FIXED_PENDING_REVIEW=33`、`COVERED_BY_P0_POTENTIAL=9`、`PARTIAL_PENDING_REVIEW=5`、`OPEN_G2=28`、`CLOSED=6`，合计 81。闭合。
- **P2-03**：`G2-ACCEPTANCE.md:85` 为 `R-04 为 PARTIAL_PENDING_REVIEW；R-06 仍 OPEN_G2（含空 allowlist fail-closed；C/External allowlist 属 R-06/C3）`；`G2-CURRENT-STATE.md:80,82` 同为 `PARTIAL_PENDING_REVIEW`/`OPEN_G2`。闭合。
- **P2-04**：`C2-HOP-CLASSIFICATION.md:57`“C/External allowlist 属 R-06/C3，不属于 R-03 关闭范围”；`:59` 明确不新增 Finding ID；矩阵 R-03 行 `:62` 同步。闭合。
- **SEC-C2-01**：`gateway.go:733-746` 在 O 分支保留 `RedirectPolicy` 决策，`d.StripAuth` 清 Authorization、`!sameOrigin` 清 Cookie；`TestOfficialBackToOriginStripsHeaders` 断言 B→O 恢复 official 且两头为空。闭合。
- **SEC-C2-03**：D3 测试用 `d3SameOriginPolicy{}`（`d3_cross_origin_observation_test.go:72`）断言 `target_class=active`、`target_endpoint_id=9`（`:88-89`），已进入具名日志第 103-107 行。闭合。
- **SEC-C2-04**：`recheckRedirectPolicy`/`isBlobPlan` 仍存在但已加非生产路径注释；`rg` 显示仅测试调用；符合 R1“至少在关闭记录中说明”的最低要求。闭合。

---

## 3. 21 项具名测试：存在性、归档运行、本次复跑

逐一 `rg -l "func <name>\(" internal` 均为 1 个文件命中；归档 `logs/c2-r2-named-tests.log` 21 个顶层 `--- PASS`、0 FAIL；本次复跑 21/21 PASS。

| # | 测试 | 源码位置 | 归档 PASS 行 | 本次复跑 |
|---:|---|---|---:|---|
| 1 | `TestClassifyEndpointOriginLifecycleStates` | `internal/store/classify_origin_test.go:11` | 5 | PASS |
| 2 | `TestClassifyEndpointOriginUnknownAndScope` | `internal/store/classify_origin_test.go:47` | 11 | PASS |
| 3 | `TestClassifyEndpointOriginNodeIsolation` | `internal/store/classify_origin_test.go:64` | 17 | PASS |
| 4 | `TestClassifyRedirectTargetOfficialOriginWins` | `internal/gateway/redirect_c2_test.go:28` | 23 | PASS |
| 5 | `TestClassifyRedirectTargetOfficialNonOriginRemainsLegacyCDN` | `internal/gateway/redirect_c2_test.go:57` | 30 | PASS |
| 6 | `TestClassifyRedirectTargetCandidateActiveBindsTargetSnapshot` | `internal/gateway/redirect_c2_test.go:73` | 36 | PASS |
| 7 | `TestClassifyRedirectTargetDisabledAndRetired` | `internal/gateway/redirect_c2_test.go:93` | 44 | PASS |
| 8 | `TestClassifyRedirectTargetUnknownFailsClosed` | `internal/gateway/redirect_c2_test.go:120` | 52 | PASS |
| 9 | `TestOfficialLegacyCDNChainContinuesWithoutPolicy` | `internal/gateway/redirect_c2_test.go:133` | 60 | PASS |
| 10 | `TestRedirectChainHolderSurvivesNextHop` | `internal/gateway/redirect_c2_test.go:174` | 66 | PASS |
| 11 | `TestGW02_CandidateCrossOriginRedirectRejected` | `internal/gateway/g2_redirect_test.go:87` | 73 | PASS |
| 12 | `TestGW02_CandidateSameOriginBindsTargetSnapshot` | `internal/gateway/g2_redirect_test.go:101` | 79 | PASS |
| 13 | `TestR01_OfficialCrossOriginRedirectStripsAndMarksNoReauth` | `internal/gateway/g2_redirect_test.go:121` | 86 | PASS |
| 14 | `TestR02_NoReauthSkipsTokenFetch` | `internal/gateway/g2_redirect_test.go:191` | 92 | PASS |
| 15 | `TestD3CandidateSameOriginNotCrossOriginDenied` | `internal/gateway/d3_cross_origin_observation_test.go:165` | 98 | PASS |
| 16 | `TestD3CandidateCrossOriginDenialObservation` | `internal/gateway/d3_cross_origin_observation_test.go:41` | 104 | PASS |
| 17 | `TestD3CrossOriginDenialWithoutAuthorityDoesNotFallback` | `internal/gateway/d3_cross_origin_observation_test.go:106` | 110 | PASS |
| 18 | `TestOfficialBackToOriginStripsHeaders` | `internal/gateway/redirect_c2_test.go:153` | 116 | PASS |
| 19 | `TestRegistryAuthTransportHopStateNoReauthSkipsTokenFetch` | `internal/gateway/g2_redirect_test.go:149` | 122 | PASS |
| 20 | `TestRedirectHopStateValidationAndRoundTrip` | `internal/v2auth/c1_identity_state_test.go:181` | 128 | PASS |
| 21 | `TestRedirectHopStateRejectsInvalidNoReauthCombinations` | `internal/v2auth/c1_identity_state_test.go:209` | 134 | PASS |

本次复跑命令与结果：

```text
$ go test ./internal/store ./internal/v2auth ./internal/gateway -count=1 -v -run '^(21 个名字用 | 连接)$'
=== RUN 23（21 顶层 + 2 子测试）  --- PASS: Test 21  FAIL 0
EXIT=0 ; HEAD=388842d5... ; DONE HEAD=388842d5...
日志 .../local-r2-named-tests.log
SHA-256 9134a8e8a7c971a8cd2550b2f4f0a870248e2656e696707a4eb330c4f382bb6a
```

四项新增/改名测试均真实存在且在 21 项内：`TestOfficialBackToOriginStripsHeaders`（#18）、`TestRegistryAuthTransportHopStateNoReauthSkipsTokenFetch`（#19）、`TestRedirectHopStateRejectsInvalidNoReauthCombinations`（#21）、`TestD3CandidateCrossOriginDenialObservation`（#16）。**存在性/归档/复跑通过；但覆盖充分性见 R2-P1-01。**

---

## 4. 独立复跑与 flake

```text
$ go test ./internal/store ./internal/v2auth ./internal/gateway -count=1
ok  internal/store   37.165s
ok  internal/v2auth   0.006s
ok  internal/gateway 118.087s
EXIT=0
日志 .../local-r2-pkg-tests.log
SHA-256 ddf613c3737060ef90ae3675517cc6f47d49ff2ba7d43d36db29beabec9c14bf

$ go test ./... -count=1
35 个 ok；0 FAIL；EXIT=0
日志 .../local-r2-full-tests.log
SHA-256 90829c98167e2f55e44846cfc9b888b63e3ab527e4122df686ec26a385bfe077

$ go test ./internal/unified -run '^TestT52ReserveRCommitRace$' -count=100
3 次 --- FAIL: TestT52ReserveRCommitRace；EXIT=1
日志 .../local-r2-flake.log
SHA-256 d648fee234463a95dee1ee8cffa70c473b91dcede4e61abdbc9e883ea65a8163
```

`G2-GATE-FLAKE-01` 仍可复现，文档已登记归属 `internal/unified/budget.go`，非 C2 引入，不计入 C2 finding；它说明单次门禁通过不等于全量稳定。本次未重跑归档的 `-race ./...`（耗时），race 结论仅引用 `c2-r2-gate.log`，不冒充本会话复跑。

---

## 5. 文档口径一致性

- 计数：`G2-FINDINGS-MATRIX.md:4` 声明 7 P0 / 49 P1 / 25 P2 = 81；实测 81 数据行，状态合计 81，`CLOSED=6`。一致。
- 当前基线：`G2-ACCEPTANCE.md:5`、`G2-CURRENT-STATE.md:6,24`、`G2-EXECUTION-QUEUE.md:3,45`、`G2-FINDINGS-MATRIX.md:62`、`G2-LEDGER.md:53` 均写当前代码 `91573b7`；`fe62e21` 只作 C2 初始实施/首轮日志的历史时点，未被当作当前基线。一致。
- `17/17`：只出现在 `G2-FINDINGS-MATRIX.md:7`、`G2-CURRENT-STATE.md:9`、`G2-LEDGER.md:51`、`C2-HOP-CLASSIFICATION.md:93`，均明确标为 `fe62e21` 首轮原始日志；当前口径均为 21/21。无残留矛盾。
- `未复核/待第二轮`：出现在上述首轮历史行及 `R-03` 状态行，语义正确——本轮结论为 `CHANGES_REQUIRED`，R-03 仍需复核后处置，不是过期措辞。
- R-03/R-06/C2/C3：`G2-CURRENT-STATE.md:79,82,129-134`、`G2-ACCEPTANCE.md:8-9,85`、`G2-EXECUTION-QUEUE.md:45-46`、`C2-HOP-CLASSIFICATION.md:55-59`、`G2-FINDINGS-MATRIX.md:62,65`、`decisions/REDIRECT-OWNER-DECISION-PACK.md:184-188,206-209` 一致：R-03 `FIXED_PENDING_REVIEW`、R-06 `OPEN_G2`、C3 未启动、C/External allowlist 归 R-06/C3。未发现 `R-03=CLOSED` 或 `R-06=CLOSED` 提前写入。
- **观察 O-R2-01（不计 finding）**：`decisions/REDIRECT-OWNER-DECISION-PACK.md:3` 页首仍写 `状态：WAITING_OWNER_DECISION（未裁决，不启动 G2-U4）`、`:5,8` 仍写代码快照 `f67fbe6`，与同文件 `:187,204-209` 的正式裁决、`DECIDED`、`91573b7` 并存。页首块可理解为生成时快照，且 `REDIRECT-RULING.md` 也采用“历史章节 + 正式裁决追加”的写法，故不判为矛盾 finding；建议把页首标注为“生成时状态（已由 §11 更新）”，避免误读。此项不影响 R-03 范围判定。

---

## 6. Finding 状态规则与 R-03 裁定

- 规则：C2 代码提交只能记 `FIXED_PENDING_REVIEW`；只有独立 Reviewer 对**具体 Finding、具名测试、最终 SHA**复核通过才能 `CLOSED`。当前文档遵守该规则（R-03 仍 `FIXED_PENDING_REVIEW`，`CLOSED=6` 不含 R-03）。
- 本轮复核发现 R2-P1-01 未闭合，故 R-03 **不得**在 C2 范围关闭；也不得因“代码行为可用”而跳过具名测试充分性条件。
- R-03 范围问题：按 `REDIRECT-RULING.md:38,47,54`、`C2-HOP-CLASSIFICATION.md:57-59`、`G2-FINDINGS-MATRIX.md:62`，所有者 D3=4 已排除“违反 GW-02 的跨 Origin 可达性”，C/External allowlist 属 R-06/C3。**不新增 R-03a/b**；R-03 在 C2 范围可关闭的前提是 R2-P1-01 修复并复核 PASS，R-06 继续 `OPEN_G2`。

---

## 7. 未验证/边界

- 未跑真实网络重定向链、真实 DNS/TLS、真实凭据/Token 行为、allowlist 运行时效果。
- 本次未重跑 `-race ./...`；归档 race 绑定 `91573b7`，因 `91573b7..388842d -- internal` 为 0 字节仍适用于 C2 代码。
- 反事实 overlay 只替换仓库外副本，未修改仓库；`git status --porcelain` 在每次探针后均为 0。
- 生产容器、数据库、镜像未触碰。

---

## 8. 证据文件 SHA-256

| 文件 | SHA-256 |
|---|---|
| `logs/c2-r2-gate.log`（仓库内） | `0ec2dc63d0d1c5d6fe12c2b9afcd0ad57a5e1844c882d656581e770ee3a7b47f` |
| `logs/c2-r2-named-tests.log`（仓库内） | `27d742f17d66d10db6fb28a66c034f4b57c7cd8ea87cc4050d9cdfdc76a528fe` |
| `C2-HOP-CLASSIFICATION.md`（仓库内） | `83a7a1d929eaabd1425bf1b2517deda34b78b27d41c801dd58295c33bd0a2f38` |
| `G2-ACCEPTANCE.md`（仓库内） | `5ea5c770ecae200aa3a0a28815699d96a664ff4cd8edbf97b38314db4114620e` |
| `G2-FINDINGS-MATRIX.md`（仓库内） | `5f98dfe17b2deac61e5cdbf971b9c66f1b1675a37b37456ba41b1f70f70628e7` |
| `G2-CURRENT-STATE.md`（仓库内） | `d31bac4676353931807def2539271a0ef677e3d97baa34b21579f5b8f00f5868` |
| `G2-EXECUTION-QUEUE.md`（仓库内） | `01091a5f3ca0e02ae00fb4b1ac1372ec5ecb49d5da5fd34e182a98e175b3b44c` |
| `G2-LEDGER.md`（仓库内） | `2ecee2622ce6784cae3167720a47dc1458117841e5ee0ed82dfdcc32023dbbc4` |
| `decisions/REDIRECT-OWNER-DECISION-PACK.md`（仓库内） | `205e19dec0d75b900dec7307f5962762f12364f59c0bfef3fca2ae89418f1219` |
| `local-r2-named-tests.log` | `9134a8e8a7c971a8cd2550b2f4f0a870248e2656e696707a4eb330c4f382bb6a` |
| `local-r2-pkg-tests.log` | `ddf613c3737060ef90ae3675517cc6f47d49ff2ba7d43d36db29beabec9c14bf` |
| `local-r2-full-tests.log` | `90829c98167e2f55e44846cfc9b888b63e3ab527e4122df686ec26a385bfe077` |
| `local-r2-flake.log` | `d648fee234463a95dee1ee8cffa70c473b91dcede4e61abdbc9e883ea65a8163` |
| `local-r2-probe.log` | `aa3882c92603c510793e1ac89785a7f645b4eb02f3a951ab54f5143c3d0a98a8` |
| `local-r2-counterfactual-nochain.log` | `14fffd8bb259340d3b028e537b05112ba9289e6e693e5b5e3f16a2b9bbf50af2` |
| `local-r2-counterfactual-perhop-chain.log` | `6b4212070347fd864fdec3448ff6fd85e453ca253a5a5880eceebec465c2b8d5` |
