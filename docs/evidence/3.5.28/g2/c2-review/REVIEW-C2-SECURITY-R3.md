# REVIEW-C2-SECURITY-R3 — Mirror Lens 3.5.28 G2-C2 第三轮独立安全与契约复核

- 复核对象（代码）：`e2789f655d8ef466ca41d01f8819953bca5075af`（`fix(3.5.28): bind C2 redirect chain tests to production initial hop`）
- 复核对象（文档）：`77e31fae340e79d9367e09d8bea81cabd53c45ba`（`docs(3.5.28): record C2 second-review fix, r3 logs and R2 reports`）
- 基线：第二轮安全/契约复核 PASS 的代码 `91573b7e1844886430e4d659648aae2663412d65`，报告 `c2-review/REVIEW-C2-SECURITY-R2.md`（SHA-256 `adde97dce6749654c010cfe34efbc6afad9f9264d90250163312de131f5e7844`）
- 仓库/分支：`/opt/data/cache/scratch/3.5.27-impl` / `feat/3.5.28-g2`
- 复核方式：只读。未修改仓库、未 commit/push/merge/tag、未启动实现。
- 结论：**verdict = PASS**
- 计数：**P0 = 0，P1 = 0，P2 = 0**
- R-03 建议：**在 C2 范围转 `CLOSED`**（R-03 关闭范围仅限 O/A/disabled/retired/Unknown 分类、A 快照写回、O 初始快照恢复、B legacy 无认证）；C/External allowlist 明确归 `R-06`/C3，`R-06` 保持 `OPEN_G2`，C3 未启动。

---

## 0. 绑定与只读证据

| 检查 | 命令/结果 |
|---|---|
| 工作区开始 | `git status --short` 为空 |
| 工作区结束（跑测试后复检） | `git status --short`，输出 `STATUS_DONE`，仍为空 |
| 当前 HEAD | `77e31fae340e79d9367e09d8bea81cabd53c45ba` |
| 分支 | `feat/3.5.28-g2` |
| `git show --stat e2789f6` | 仅 2 个文件：`internal/gateway/g2_redirect_test.go`、`internal/gateway/redirect_c2_test.go`，+25/−5 |
| `git diff --stat 91573b7 e2789f6` | 14 文件：2 个测试 + 12 个 `docs/…`；`internal/` 生产代码 0 改动 |
| `git diff --stat e2789f6 77e31fa` | 13 文件，全部为 `docs/…`；`internal/` 0 改动 |
| 生产 Go 文件改动数（91573b7..77e31fa，排除 `_test.go`） | **0** |
| `go.mod`/`go.sum`/Schema/迁移改动 | **无**（diff 为空） |
| 新增依赖/IDNA | `grep -ni idna go.mod go.sum` → `NONE` |

结论：`e2789f6` 只改测试夹具，`77e31fa` 只改文档；对 `internal/` 生产代码零改动，安全面与 `91573b7` 一致。

---

## 1. 提交与差异范围核查

### 1.1 `git show --stat e2789f6`

```text
internal/gateway/g2_redirect_test.go | 14 +++++++++++---
internal/gateway/redirect_c2_test.go | 16 ++++++++++++++--
2 files changed, 25 insertions(+), 5 deletions(-)
```

### 1.2 被改测试文件

- `internal/gateway/g2_redirect_test.go`
- `internal/gateway/redirect_c2_test.go`

两者均为 `_test.go`，只进入测试二进制，不进入生产构建。

### 1.3 生产代码零改动

- `git diff --name-only 91573b7 e2789f6 -- internal/` → 仅上述 2 个 `_test.go`。
- `git diff --name-only e2789f6 77e31fa -- internal/` → 空。
- `git diff --name-only 91573b7 77e31fa -- '*.go' | grep -v '_test.go' | wc -l` → `0`。
- 关键生产文件 `internal/gateway/gateway.go`、`internal/gateway/redirect_classify.go`、`internal/v2auth/redirect_state.go`、`internal/v2auth/policy.go` 在 `91573b7..77e31fa` 均无 diff。

判定：**安全面未变**，R2 对 `91573b7` 的 PASS 前提未被破坏。

---

## 2. 测试改动本身的安全性复查

### 2.1 `withInitialRedirectHop` 只写测试 context

- 定义：`internal/gateway/g2_redirect_test.go:77-82`
  ```go
  func withInitialRedirectHop(ctx context.Context, p v2auth.PolicySnapshot) context.Context {
      st := v2auth.NewRedirectHopState(v2auth.RedirectStageInitial, 0, v2auth.RedirectTargetUnknown).
          WithPolicy(p).
          WithSnapshot(p)
      return v2auth.WithRedirectHopState(ctx, st)
  }
  ```
- 该函数位于 `_test.go`，仅接收 `context.Context` 并返回新 context，不产生网络/磁盘副作用。
- 形态与生产一致：`internal/gateway/gateway.go:1008-1011` 同样构造 `RedirectStageInitial/0/Unknown` 并 `WithPolicy(p).WithSnapshot(p)`，随后 `WithRedirectHopState`。测试夹具不再“缺初始 hop”。
- `WithRedirectHopState` 在 `internal/v2auth/redirect_state.go:237-249` 先 `Validate()`，非法状态 panic 不写；测试使用合法初始状态，行为符合契约。
- `candidateCtx` 在 `internal/gateway/g2_redirect_test.go:84-92` 组合该 helper；无生产路径引用。

### 2.2 凭据/Token 未写入日志或快照

- 夹具构造的 `PolicySnapshot` 字段仅含 `SourceID/Endpoint*/LogicalHost/CredGen/Realms/SourceOrigin` 等元数据（`internal/v2auth/policy.go:23-49`），**无 Authorization/Cookie/Token 字段**。
- `redirect_c2_test.go:36` 的 `Realms` 仅为 `https://initial.example/token` URL，不含凭据。
- 测试注入的 `Authorization: Bearer SECRET-TOKEN` / `Cookie: session=SECRET-COOKIE`（`g2_redirect_test.go:173-174`、`redirect_c2_test.go:164-165`）只存在于请求头，不进入 snapshot 或日志。
- 失败信息打印 `%+v` 的是 `RedirectHopState`/`PolicySnapshot`（`redirect_c2_test.go:116,149,195`），不含敏感头值。
- 无新增 `log.`/`fmt.Print`/`t.Log` 调用（grep 为空）。

### 2.3 断言未泄露敏感头

- 新增断言只检查 stage/hop/class/noReauth/cleared/policy/snapshot（`redirect_c2_test.go:114-117,146-149,192-195`）。
- 头清理断言（`redirect_c2_test.go:173-174`）仅在失败时打印**清空后的** `Authorization` 值，不打印敏感原文；且位于既有测试，未被本轮改动。
- 反事实日志（`logs/c2-r3-counterfactual-perhop-chain.log`）打印的 `PolicySnapshot` 也只有 `LogicalHost/Realms/SourceOrigin` 等非敏感元数据。

判定：**测试改动未引入不安全行为**。

---

## 3. C2/C3 边界未被扩大

### 3.1 无运行时 allowlist / 规范化 / 空表拒绝

对当前 HEAD 的生产代码 grep：

| 检查 | 结果 |
|---|---|
| `allowlist`/`allow-list`/`allowedHosts` in 重定向路径 | 仅注释：`internal/gateway/redirect_classify.go:40`（“C2 仍是 provisional legacy CDN，不接 allowlist”）、`internal/v2auth/redirect_state.go:81`（“allowlist 依据由 C3 引入”）、`:136`（注释） |
| `ToASCII`/`idna`/`punycode` | repo 内 `NONE`；`go.mod`/`go.sum` 无 IDNA |
| 空表/未命中拒绝 | 重定向路径无 allowlist 表，无空表判定；`internal/gateway/redirect_classify.go` 仅 O/A/disabled/retired/Unknown 分类 |
| `internal/secret/allowlist.go` | 3.5.15 私有凭据 Host allowlist，属既有凭据子系统，与 R-06 重定向 allowlist 无关，且本轮未改 |

### 3.2 C2 仍只实现 4 类分类与快照写回

- O/A：`internal/gateway/redirect_classify.go:38-108`，`bindRedirectTarget` 在 `:111-141` 写 `WithPolicy/WithSnapshot`（`:121`）或 CDN/External 的 `WithNoReauth/WithCleared/WithBasis`（`:129`）。
- disabled/retired/Unknown：`classifyCandidateRedirect` 直接返回可区分错误（`:74-83`），不写 hop。
- 无 C3 的 allowlist 命中/命中拒绝/ASCII-only 规范化路径。

### 3.3 GW-02 拒绝语义与 R2 一致

- 生产代码零改动，`internal/gateway/gateway.go:771-797` 仍是：候选跨 Origin 记 `AuthCrossOriginDenied`、`matched_rule=GW-02.candidate_cross_origin_deny`、`target_class` 仅观测，最终仍返回 `ErrPolicyMissing` 拒绝。
- `d3_cross_origin_observation_test.go` 在 `e2789f6` 中未被修改。
- 所有者 D3=4 的“维持拒绝 + 无敏感信息拒绝观测”未被扩大或削弱。

判定：**C2/C3 边界未被测试/文档改动扩大**。

---

## 4. R-03 关闭范围与文档状态

### 4.1 关闭范围仍为 C2

- `docs/evidence/3.5.28/g2/C2-HOP-CLASSIFICATION.md:57`：C2 覆盖 O/A/disabled/retired/Unknown 分类、A 快照写回、O 初始快照恢复、B legacy 无认证；C/External allowlist 属 `R-06`/C3，不属于 R-03 关闭范围。
- `:59`：按 D3/D4 不新增 R-03a/b，关闭范围排除“违反 GW-02 的跨 Origin 可达性”，不得把 R-03 扩张到 C3。
- 未发现 R-03 范围被 `77e31fa` 扩大。

### 4.2 未提前关闭

| 文档 | 状态 |
|---|---|
| `G2-CURRENT-STATE.md:80` | `R-03 = FIXED_PENDING_REVIEW`（绑定 `e2789f6`，待第三轮复核） |
| `G2-CURRENT-STATE.md:83` | `R-06 = OPEN_G2` |
| `G2-CURRENT-STATE.md:134-135` | R-03 复核前不得转 `CLOSED`；R-06 `OPEN_G2`；C3 allowlist/ASCII-only/空表未启动 |
| `G2-ACCEPTANCE.md:9-10` | 未通过 G2 全量验收；`CLOSED=6` 仅含 EP-P2-01～04 + R-07 + R-13；R-03 `FIXED_PENDING_REVIEW`、R-06 `OPEN_G2` |
| `G2-FINDINGS-MATRIX.md:62,65` | R-03 未关闭/FIXED_PENDING_REVIEW；R-06 未关闭/OPEN_G2 |
| `G2-EXECUTION-QUEUE.md:45-46` | C2 待第三轮复核；C3 未启动，必须等 C2 复核 PASS |

- 全仓 grep `R-03=CLOSED` / `R-06=CLOSED`：无当前状态写入；仅历史决策包中的假设/建议文本（`decisions/redirect-pack-20261207/*`）与 R2 报告的建议，不构成状态声明。

判定：**R-03 关闭范围仍为 C2，C3/allowlist 归属 R-06 未被提前实现或宣告关闭**。

---

## 5. 运行验证（只读）

在 `GOCACHE=/opt/data/cache/scratch/gocache-r3`、`GOFLAGS=-mod=readonly` 下重跑本轮相关具名测试：

```text
=== RUN   TestClassifyRedirectTargetDisabledAndRetired
    --- PASS: TestClassifyRedirectTargetDisabledAndRetired/disabled
    --- PASS: TestClassifyRedirectTargetDisabledAndRetired/retired
--- PASS: TestClassifyRedirectTargetDisabledAndRetired (0.00s)
=== RUN   TestOfficialLegacyCDNChainContinuesWithoutPolicy
--- PASS: TestOfficialLegacyCDNChainContinuesWithoutPolicy (0.00s)
=== RUN   TestRedirectChainHolderSurvivesNextHop
--- PASS: TestRedirectChainHolderSurvivesNextHop (0.00s)
PASS
ok  github.com/zggnh12345/mirror-lens/internal/gateway  0.002s
```

日志与文档声明一致（SHA-256 实测）：

| 证据 | SHA-256 |
|---|---|
| `c2-review/REVIEW-C2-SECURITY-R2.md` | `adde97dce6749654c010cfe34efbc6afad9f9264d90250163312de131f5e7844` |
| `logs/c2-r3-named-tests.log` | `7edc3b1e97a385c7ff7ceedd0013cd2539dea7f337dd2c1d8d9c21ef79b8a9d7` |
| `logs/c2-r3-gate.log` | `a7ea6dfca1df2829b2f05803cce0b4ebc81764f2e5177b6352745bcdb065da57` |
| `logs/c2-r3-counterfactual-perhop-chain.log` | `1e9920b4d25d822dd624708ba928fec77a08f7629cdc94621c0d3f36f94e052e` |

反事实日志显示：将 `WithRedirectHopState` 覆盖为“每跳新建链”后，`TestOfficialLegacyCDNChainContinuesWithoutPolicy` 与 `TestRedirectChainHolderSurvivesNextHop` 均在第二跳前读到 Initial hop 而 FAIL，`COUNTERFACTUAL_RESULT=EXPECTED_FAIL`。说明新增断言具备判别力，R2-P1-01 的修复真实有效。

---

## 6. Findings

| 级别 | 数量 | 说明 |
|---|---|---|
| P0 | 0 | 无 |
| P1 | 0 | 无 |
| P2 | 0 | 无 |

未发现新的安全/契约缺陷；未发现测试改动削弱断言、泄露敏感信息或扩大 C2/C3 边界。

---

## 7. 结论与建议

- **verdict = PASS**。
- **P0 = 0，P1 = 0，P2 = 0**。
- R2 对 `91573b7` 的 PASS 结论在 `e2789f6`（仅测试夹具）+ `77e31fa`（仅文档）之后仍成立；生产安全面未变。
- **R-03 建议**：在 C2 范围转 `CLOSED`，关闭范围严格限定为 O/A/disabled/retired/Unknown 分类、A 目标 snapshot 写回、O 初始快照恢复、B legacy no-reauth；C/External allowlist 不纳入 R-03。
- **R-06 建议**：保持 `OPEN_G2`；C3 的 allowlist、ASCII-only（不引入 IDNA）、空表/未命中拒绝在 C3 实施并单独复核。
- 本报告不构成对 R-06/C3 或真实 CDN 条目的批准；真实 CDN 仍须逐项批准（D1=1）。
