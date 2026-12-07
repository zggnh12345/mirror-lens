# G2-C1 R-13 Finding 定向关闭复核报告

- 复核对象：Mirror Lens 3.5.28 G2-C1 `R-13`（初始官方快照缺失）
- 仓库：`/opt/data/cache/scratch/3.5.27-impl`
- 分支：`feat/3.5.28-g2`
- 代码/测试快照：`de1ba5922d803aaa09fa381941f567e8d57c929c`
- 文档 HEAD：`38c0eed795fd07269e4f8c74253f0232ef4c0600`
- 复核日期：2026-12-07（CST）
- 复核性质：只裁决 `R-13`，不顺带关闭 `R-07` 或其他 Finding
- 约束：只读；未修改仓库，未提交/推送/合并/打 tag
- 环境：Go 1.27.3；`GOTOOLCHAIN=local`；`GOFLAGS=-buildvcs=false`；`TMPDIR=/tmp`

## 1. 结论

- **verdict = PASS**
- **P0 = 0，P1 = 0，P2 = 0**
- **R-13 允许转 CLOSED**

本报告只证明 `R-13` 可关闭，不改变以下事实：`R-07` 仍为 `FIXED_PENDING_REVIEW`（需独立定向关闭复核）；`R-03/R-06` 仍为 `OPEN_G2`；C2/C3 未启动；G2 整体仍未通过验收。

## 2. R-13 定义与冻结关闭条件

### 2.1 Finding 原始定义

`docs/evidence/3.5.28/redirect-path-inventory.md:164`：

> R-13：不存在初始官方快照；O 类无法恢复初始 `PolicySnapshot`；官方跳转只用当前 Context 策略，`recheck` 解析出的目标官方策略不写回。

矩阵登记：`docs/evidence/3.5.28/g2/G2-FINDINGS-MATRIX.md:67`，状态 `FIXED_PENDING_REVIEW`，修复提交 `de1ba59`，要求具名测试 `TestC1OfficialCarriers`、`TestC1CandidateCarriers`、`TestInitialOfficialSnapshotIsImmutable`、`TestRedirectHopStateValidationAndRoundTrip`。

### 2.2 冻结契约条款

`docs/drafts/3.5.28-r28/3.5.28-版本总任务书-R0.28.md:1495`（§5.7.2 初始官方快照）：

> `SourceID=0` 首次进入 Registry 数据面时，必须同时保存不可变的 `initialOfficialSnapshot`（有效 `PolicySnapshot`，至少含完整官方 Origin 和初始 Realm 策略）。它保存于与 `RegistryRequestIdentity` 同级的不可变入口 Context（包私有 key），不属于逐跳 `PolicySnapshot`，也不得被 A/B/C 覆盖；B/C 的 `WithHopState` 只替换逐跳状态键，不触碰该快照；O 类恢复时只能读取该快照。候选 Node 不保存该快照。

据此，C1 阶段 `R-13` 的关闭条件应为（O 类实际恢复属 C2，不在本次关闭范围）：

1. 官方入口（`sourceID==0`）写入不可变初始快照；
2. 快照写入与读回均深拷贝 `Realms`，外部/读回修改不能污染已存快照；
3. 官方 Origin 与初始 Realm 策略在入口不可变载体中保留，可被后续 O 恢复读取；
4. 候选 Node 不写入该快照；
5. 初始逐跳 `RedirectHopState` 载体存在且可校验/往返；
6. 该快照与逐跳状态不得改变既有裁决（C1 行为不变）。

### 2.3 本批范围（D4-B）

`docs/evidence/3.5.28/g2/decisions/REDIRECT-OWNER-DECISION-PACK.md:137`：C1 = 身份 + 初始快照 + HopState 载体 + RoundTrip/no-reauth 顺序（行为不变）；C2 才做分类 + snapshot 写回 + O 恢复；C3 才做 allowlist/规范化/拒绝。因此本次关闭复核不要求 O 恢复已生效。

## 3. 代码审查（`de1ba59`）

### 3.1 构建与写入

- `internal/gateway/gateway.go:829`：`withRegistryPolicy` 唯一策略入口。
- `internal/gateway/gateway.go:959-964`：
  - `ctx = v2auth.WithPolicy(ctx, p)`；
  - `ctx = v2auth.WithIdentity(ctx, id)`；
  - `ctx = v2auth.WithRegistryRequestIdentity(ctx, rid)`；
  - `if sourceID == 0 { ctx = v2auth.WithInitialOfficialSnapshot(ctx, p) }`；
  - 随后写入 `NewRedirectHopState(RedirectStageInitial, 0, RedirectTargetUnknown)`。
- 全仓库写入点核对：`grep -rn "WithInitialOfficialSnapshot" internal` 仅 `gateway.go:961` 一处，候选分支不写；`WithRedirectHopState` 生产代码仅 `gateway.go:964` 一处（初始状态）。不存在 B/C 覆盖初始快照的路径。

### 3.2 不可变/深拷贝与读回语义

- `internal/v2auth/redirect_state.go:15-17`：`WithInitialOfficialSnapshot` 写入 `clonePolicySnapshot(p)`。
- `internal/v2auth/redirect_state.go:20-26`：`InitialOfficialSnapshot` 读回 `clonePolicySnapshot(p)`，缺失返回 `false`。
- `internal/v2auth/redirect_state.go:164-166`：`clonePolicySnapshot` 复制 `p.Realms = append([]string(nil), p.Realms...)`。`PolicySnapshot` 其余字段均为值类型（`policy.go:23-49`，无其他切片/map/指针），故 `Realms` 是唯一需要深拷贝的引用字段。
- 写入 clone 与读回 clone 形成双向隔离：外部改写原切片不污染 context，读回后改写也不污染下一次读回。

### 3.3 官方 Origin 与初始 Realm 策略

- 完整官方 Origin 由同入口不可变载体保存并校验：`Identity.OfficialOrigin`（`internal/v2auth/identity.go:39-42`、`NewOfficialIdentity` 构造时 `origin` 必填并与 Host 绑定，`identity.go:55-83`）；`RegistryRequestIdentity.OfficialOrigin`（`internal/gateway/gateway.go:942,951`，官方分支由 `ep.Origin()` 推导）。
- 初始快照本体保存 `Scheme=https`、`LogicalHost=policyHost`、`Official=true`、`Realms`（`internal/v2auth/policy.go:83-91` 构造，`gateway.go:961` 写入）；官方 Origin 与快照位于同一入口 Context、同一 `sourceID==0` 分支，后续 O 恢复可同时读取。
- 具名测试 `TestC1OfficialCarriers` 断言 `id.OfficialOrigin().Origin()=="https://registry.k8s.io:443"`、`rid.OfficialOrigin()!=""`、快照 `Official==true`（`internal/gateway/c1_redirect_carrier_test.go:31-48`）。突变删除 `officialOrigin = ep.Origin()` 后该测试立即失败（见 §5）。
- 说明（非缺陷）：快照对象本身沿用 `PolicySnapshot` 结构，没有单独的 Origin 字段；完整官方 Origin 由同入口的 `Identity`/`RegistryRequestIdentity` 载体承载。C1 契约要求的“入口保存不可变快照 + 官方 Origin 可恢复”在当前载体组合下成立，且 C1 不执行 O 恢复，故不计 P2。

### 3.4 逐跳 hop state 载体

- `internal/v2auth/redirect_state.go:79-123`：`RedirectHopState` 私有字段 + 只读 getter；`WithPolicy`/`WithSnapshot` 写入 clone，`Policy()`/`Snapshot()` 读回 clone；值类型，无共享引用。
- `internal/v2auth/redirect_state.go:126-146`：`Validate()` 拒绝起点带跳数/分类、后续跳无正整数跳数、后续跳 Unknown 分类、目标快照缺分类。
- `internal/v2auth/redirect_state.go:148-162`：独立 context key；写入非法状态直接 panic，不落 context；读回缺失返回 `false`。
- `TestRedirectHopStateValidationAndRoundTrip` 覆盖合法起点/后续跳、非法起点跳数、非法后续跳数、Unknown 分类及 round-trip（`internal/v2auth/c1_identity_state_test.go:181-205`）。

### 3.5 C1 边界核对（未提前实现 C2/C3）

- `internal/redirecttrust/` 不存在；`grep redirect_target_untrusted` 无命中 → C3 运行时 allowlist/拒绝规则未实现。
- `applyRedirectPolicy`（`internal/gateway/gateway.go:694-767`）仍按既有官方同/跨 Origin + 候选同 Origin 逻辑裁决，未引用 `RedirectTargetClass`、未写入逐跳 `Policy/Snapshot`、未做 O 恢复；`recheckRedirectPolicy`（`:772` 起）仍只比较后返回，未改写成 C2 写回。
- 生产代码中 `RedirectTargetClass` 仅作为类型/枚举存在于 `internal/v2auth/redirect_state.go`，无分类函数、无 `classifyRedirectTarget`、无逐跳 `WithHopState` 写回；C1 仅提供载体。
- 文档一致声明 `R-03/R-06=OPEN_G2`、C2/C3 未启动（`G2-FINDINGS-MATRIX.md:62,65`、`G2-CURRENT-STATE.md:106`、`C1-D3-IMPLEMENTATION.md:23`），未声称 `R-03/R-06` 完成。

## 4. 具名测试实跑

命令（工作目录为仓库根）：

```bash
go test ./internal/v2auth ./internal/gateway \
  -run '^(TestInitialOfficialSnapshotIsImmutable|TestC1OfficialCarriers|TestC1CandidateCarriers|TestRedirectHopStateValidationAndRoundTrip)$' \
  -count=1 -v
```

实际结果（2026-12-07，本机复跑）：

```text
=== RUN   TestInitialOfficialSnapshotIsImmutable
--- PASS: TestInitialOfficialSnapshotIsImmutable (0.00s)
=== RUN   TestRedirectHopStateValidationAndRoundTrip
--- PASS: TestRedirectHopStateValidationAndRoundTrip (0.00s)
PASS
ok  	github.com/zggnh12345/mirror-lens/internal/v2auth	0.002s
=== RUN   TestC1OfficialCarriers
--- PASS: TestC1OfficialCarriers (0.00s)
=== RUN   TestC1CandidateCarriers
--- PASS: TestC1CandidateCarriers (0.00s)
PASS
ok  	github.com/zggnh12345/mirror-lens/internal/gateway	0.002s
```

4/4 通过，均为独立复跑，非引用既有日志。

## 5. 断言有效性（突变验证）

在仓库外制作突变副本，用 `go test -overlay` 注入，不改动仓库文件：

| 编号 | 突变 | 预期 | 实际 |
|---|---|---|---|
| M1 | `WithInitialOfficialSnapshot` 直接存 `p`，去掉写入 clone | 不可变测试失败 | FAIL `c1_identity_state_test.go:157` “初始快照被外部切片污染” |
| M2 | `InitialOfficialSnapshot` 直接返回 `p`，去掉读回 clone | 不可变测试失败 | FAIL `c1_identity_state_test.go:163` “初始快照读回可变” |
| M3 | 删除 `gateway.go:961` 初始快照写入 | 官方载体测试失败 | FAIL `c1_redirect_carrier_test.go:47` “初始官方快照缺失” |
| M4 | 候选分支也写初始快照（去掉 `sourceID==0` 条件） | 候选载体测试失败 | FAIL `c1_redirect_carrier_test.go:83` “候选起点不得写入官方初始快照” |
| M5 | 删除 `officialOrigin = ep.Origin()` | 官方 Origin 丢失被捕获 | FAIL `c1_redirect_carrier_test.go:25` “Registry 权威身份 Origin 非法: 地址不能为空” |
| M6 | 删除初始 `WithRedirectHopState` 写入 | 初始 hop 载体测试失败 | FAIL `c1_redirect_carrier_test.go:51` “起点逐跳状态不正确” |

6/6 突变均被对应断言捕获，说明测试不是空转；其中 M1/M2 直接证明共享底层切片改写会被发现，M5 证明 Origin 丢失会被发现。

## 6. r5 日志与代码 SHA 一致性

- `docs/evidence/3.5.28/g2/logs/c1-d3-r5-gate.log` 首行：`HEAD=de1ba5922d803aaa09fa381941f567e8d57c929c`；6 项 `EXIT: 0`，无 `^FAIL`；SHA-256 `7790e00a8f9ce116493ff69f247ff357a2b37c7d6a4ff7f2752280528dbfba81`，与 `C1-D3-IMPLEMENTATION.md:11` 一致。
- `docs/evidence/3.5.28/g2/logs/c1-d3-r5-named-tests.log` 首行 `HEAD=de1ba5922d803aaa09fa381941f567e8d57c929c`，19/19 PASS；SHA-256 `aeaddc685edd15b779893c26f460a5a5f7124c44623d33a3670292fbde082e3c`，与 `C1-D3-IMPLEMENTATION.md:12` 一致。其中包含本次要求的 4 个测试。
- 当前文档 HEAD 为 `38c0eed`（仅文档提交）；`git diff --stat de1ba59..HEAD -- internal cmd go.mod go.sum` 为空，说明被复核代码树仍是 `de1ba59`，文档更新未夹带代码变更。
- 第五轮证据报告 SHA-256 `1146348a48299da1475b4944392398b6e13d1fbab78b0f3a9a23e41a473dece8`，与上下文给定值一致；该报告 verdict=`PASS`，与本报告“不关闭 R-07/G2”边界一致。

## 7. 逐条关闭判定

| 关闭条件 | 证据 | 结论 |
|---|---|---|
| 官方入口写入不可变初始快照 | `gateway.go:961`；全仓库唯一写入点 | 满足 |
| 写入/读回深拷贝，防共享切片污染 | `redirect_state.go:15-17,20-26,164-166`；M1/M2 突变失败 | 满足 |
| 官方 Origin 与初始 Realm 保留 | `identity.go:55-83`；`gateway.go:943-951`；`TestC1OfficialCarriers:31-48`；M5 突变失败 | 满足 |
| 候选不写初始快照 | `gateway.go:960-962` 条件；`TestC1CandidateCarriers:82-84`；M4 突变失败 | 满足 |
| 初始 hop state 载体存在、可校验/往返 | `redirect_state.go:79-162`；`TestC1OfficialCarriers:49-52`；`TestRedirectHopStateValidationAndRoundTrip`；M6 突变失败 | 满足 |
| 不提前实现 C2/C3，不改变既有裁决 | 无 `internal/redirecttrust`；`applyRedirectPolicy` 未分类/未写回；`R-03/R-06` 文档仍 `OPEN_G2` | 满足 |

## 8. 局限与边界

- 本报告只关闭 `R-13`；`R-07` 仍需独立定向关闭复核，`R-03/R-06` 仍 `OPEN_G2`，C2/C3 未启动，G2 未全量验收。
- 本次未执行全量 `go test ./...`；仅按任务要求复跑 R-13 具名测试。r5 全量门禁日志已作为既有证据核对，HEAD/SHA 一致。
- 本报告不构成推送、合并、打 tag 或部署授权；仓库保持只读未改动。

## 9. 最终裁决

**PASS（P0=0 / P1=0 / P2=0）。R-13 允许转 CLOSED。**
