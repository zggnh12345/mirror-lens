# G3 复核 B — Gateway / Token 批次

- 复核对象：`6e17cb4`（HEAD，`fix(gateway): bind token cache key to assembly generations (TOKEN-GEN)`）
- 工作树：`/opt/data/cache/scratch/g3-review/line-b`（只读）
- 范围：GW-01 / GW-02 / R-01 / R-02、TOKEN-GEN、REDIRECT BLOCKED 裁定
- 方法：逐行静态审查 + 现有具名测试 + 全仓测试/race/vet；未改生产代码，未提交、未推送
- 结论：**CHANGES_REQUIRED**。无 P0；2 项 P1（1 项台账失实、1 项 R-02 具名测试不能证明其结论）；5 项 P2。REDIRECT 的 **BLOCKED 裁定本身成立且如实保留**。

## 1. 逐项核对

| 项 | 核对结果 | 关键证据 |
|---|---|---|
| GW-01 | **PASS**。候选路径只调 `ResolveTarget`，缺 target/解析器无 Endpoint 能力均 `ErrPolicyMissing`；官方路径保留 `Resolve`；取消/超时原样返回。 | `internal/gateway/gateway.go:825-827`、`:855-878`；`gw01_policy_target_test.go:38-105`；`go test -run 'TestGW01'` 通过 |
| GW-02 | **PASS**。每跳按 `from`/`to` 的完整 Origin 分类；候选跨 Origin 在调用 resolver 前拒绝（calls=0）；候选同 Origin 用 `ResolveTarget` 并比较 EndpointID/EndpointGen/CredGen/CredGenKnown/PolicyGen/AllowPlainHTTP/SourceOrigin；官方跨 Origin 走 CDN 规则并置 no-reauth。 | `gateway.go:714-747`、`:772-788`；`g2_redirect_test.go:47-79` |
| R-01 | **代码 PASS / 台账 P1**。`withCDNRedirect` 预置已删除，逐跳判定已落地；官方跨 Origin 清 Authorization/Cookie、限 GET/HEAD/HTTPS/5 跳；候选跨 Origin 失败关闭。但台账声称“空 allowlist 即全拒绝”与 HEAD 事实不符：运行时根本没有 redirect allowlist，官方跨 Origin 仍默认放行任意 HTTPS Host。 | `gateway.go:694-747`；`internal/v2auth/identity.go:274-281`；`G2-LEDGER.md:16`；反证 `redirect-trust-allowlist.md:41,96`、`g2_redirect_test.go:81-98` |
| R-02 | **代码 PASS / 证据 P1**。`WithNoReauth/IsNoReauth` 已新增；`RoundTrip` 在读取 `PolicyFromContext` 之前短路，清 Authorization/Cookie，只发一次匿名请求，不取 Token、不 Basic/Bearer 重试。但唯一具名测试在删掉 no-reauth 分支后仍会通过（见 P1-2），不能作为关闭证据。 | `internal/v2auth/hop.go:5-15`；`internal/gateway/registryprivate.go:197-207`；`gateway.go:731-734`；`g2_redirect_test.go:100-124` |
| TOKEN-GEN | **PASS（代码）**。`tokenKey` 增加 `GuardGen/TransportGen`；`registryAuthTransport` 持有两代际；`gateway.New` 用包级 `atomic.Uint64` 每次 `Add(1)` 分配装配代际；生产 `makeKey` 使用 `tokenCacheKeyWithGen`；旧 `tokenCacheKey` 仅保留零代兼容测试。A2 `authSnapshot` 仍用普通 `Resolve`，与裁定“不实施、留 residual”一致。 | `registryauth.go:29-41`；`registryprivate.go:177-194`、`:258-260`、`:380`；`gateway.go:181-183`、`:272`、`:289-298`；`token_gen_test.go:9-22` |
| REDIRECT BLOCKED | **PASS（裁定成立）**。`075bc72` 仅改 4 个 docs 文件（无生产代码/Schema/配置/测试）；D1 空 allowlist、D2 无 `golang.org/x/net`、D3 candidate A 与 GW-02 冲突、D4 hop state 范围四项均如实保留；R-03/R-06/R-07/R-13 仍 `OPEN_G2`；两份顾问报告 SHA-256 前缀与实际文件一致。 | `REDIRECT-RULING.md:7-20`；`git show --stat 075bc72`；`sha256sum` 核对 A/B 报告；`G2-FINDINGS-MATRIX.md:62,65,66,67` |

### 1.1 空 allowlist 的真实状态（重点核对）

- `internal/gateway/gateway.go:716-735`：官方 `!sameOrigin` 直接选 `RedirectCDN` 并放行；`internal/v2auth/identity.go:274-281` 只校验 GET/HEAD、HTTPS、跳数，不查任何 allowlist。
- `internal/gateway/g2_redirect_test.go:81-98` 在不注入任何 allowlist 条目的情况下通过，直接证明“空表/无表”不会全拒绝。
- `docs/evidence/3.5.28/redirect-trust-allowlist.md:41` 明确写“基线不满足 fail closed”；`:96` R-06 仍列 P1。
- 因此 `G2-LEDGER.md:16` 的“空 allowlist 即全拒绝”是**对当前行为的错误陈述**。REDIRECT-RULING 的 D1 本身是对的（描述的是“若实施 R-06 空表 fail-closed 的后果/决策项”），但台账把未来语义写成了现状。

### 1.2 GW-02 与 R-03 candidate A 冲突

- `REDIRECT-RULING.md:13` 明确记录：R-03 要求同 Node 其他 enabled Endpoint 可达，GW-02 冻结规则是候选跨 Origin 一律拒绝，两者直接冲突，交所有者裁决。
- 代码保持 GW-02 语义（`gateway.go:740-743` 先拒绝），没有擅自放宽；冲突未被掩盖。**这一点如实保留。**

### 1.3 R-02 no-reauth 的边界

- 标记是**逐跳**的（`hop.go:7` 注释“本跳”）。Go 的 `http.Client` 每跳用原始入口请求的 Context 重建请求（`$(go env GOROOT)/src/net/http/client.go:684` `ctx: ireq.ctx`），所以上一跳写入的 no-reauth 不会自动带到下一跳。
- 若跨 Origin 跳转后目标再做一次**同 Origin** 跳转，该跳会被重新归类为 `RedirectRegistry`，理论上可重新进入匿名 Token 获取路径；凭据路径仍被 `credential()` 的 targetHost/LogicalHost 绑定挡住（`registryprivate.go:406-417`），不会把 Basic 凭据发给别的 Host。
- 这正是 R-13/D4 的 `RedirectHopState` 缺口，裁定已 BLOCKED，不应在本批当作新缺陷；但 R-02 台账只写“跨 Origin 标记”，未写明“仅本跳有效”，建议补一句 residual 说明。

## 2. Findings

### P0

无。

### P1

| ID | 位置 | 问题 | 建议 |
|---|---|---|---|
| P1-1 | `docs/evidence/3.5.28/g2/G2-LEDGER.md:16` | R-01 行写“空 allowlist 即全拒绝”，但 HEAD 没有 redirect allowlist，官方跨 Origin 仍对任意 HTTPS Host 放行；与 `redirect-trust-allowlist.md:41,96`、R-06 `OPEN_G2` 直接矛盾。该句会把“未 fail-closed”误读成“已 fail-closed”。 | 改为“R-06 allowlist 未实现；当前官方跨 Origin 仍默认放行；空表 fail-closed 尚未落地”，并链接 `redirect-trust-allowlist.md:41`。不要改 R-06 状态。 |
| P1-2 | `internal/gateway/g2_redirect_test.go:100-124` | `TestR02_NoReauthSkipsTokenFetch` 不能区分 no-reauth 分支：策略 `AllowSameHost=false`、`Realms=nil`，即使删掉 no-reauth 分支，`policy.Allows(https://auth.example/token)` 也会拒绝 realm，返回同样的 401 且 `baseCalls` 仍为 1，测试照样通过。R-02 的唯一具名证据是空转的。 | 给策略加 `Realms: []string{"https://auth.example"}`（或 `AllowSameHost` 命中），使无 no-reauth 时必然进入 `tokens.get` 并产生第二次 `base` 调用；断言 `baseCalls==1` 且无 Token 获取/重试，或注入 token fetch 计数器。 |

### P2

| ID | 位置 | 问题 | 建议 |
|---|---|---|---|
| P2-1 | `G2-FINDINGS-MATRIX.md:94-97`；`G2-LEDGER.md:36,38`；`G2-ACCEPTANCE.md:41`；`registryauth.go:28` | TOKEN-GEN 已落地但状态文档仍写“Guard/Transport 代际未实施”、提交指向 `e8bfdf1`；台账 batch 11 写“待提交”但已是 HEAD；`tokenKey` 注释仍写“两个 Gen 恒为 0”。 | 更新为 `FIXED_PENDING_REVIEW`/`6e17cb4`，保留 A2/§5.9/negCache residual；同步注释。 |
| P2-2 | `internal/gateway/token_gen_test.go:9-22` | 只测 `tokenCacheKeyWithGen` 辅助函数，没有任何测试断言 `gateway.New` 真的分配非零且不同的代际；若删掉 `tokenAssemblyGeneration.Add(1)`，现有测试全绿。 | 增加 `TestTokenGenerationAssignedByGatewayNew`：连续 `New` 两次，断言 `guardGen/transportGen` 非 0 且不同（可白盒取 `*registryAuthTransport`）。 |
| P2-3 | `internal/gateway/gateway.go:716-735` | 官方同 Origin 重定向不再走 `recheckRedirectPolicy`（`6416d27` 之前 `d.RecheckPolicy` 分支会调用），`return nil` 直接放行；同 Origin 链上 CredGen/PolicyGen 变化不在 CheckRedirect 复检。影响有限（transport 的 `authSnapshot` 会重解析一次），但属于未记录的行为变化。 | 恢复官方同 Origin 的 recheck，或在台账明确记录“官方同 Origin 不再复检”的理由。 |
| P2-4 | `internal/gateway/gateway.go:682-686,694,302` | `isBlobPlan` 仅被自身测试引用，生产已无调用；`applyRedirectPolicy` 第三个 `_ bool` 参数是死参数；注释仍说“Manifest 仍走 Registry 规则”，但官方跨 Origin 现在一律按 CDN 处理。 | 删除死代码/死参数，或把注释改成与现状一致。 |
| P2-5 | `internal/gateway/gateway.go:733`；`internal/v2auth/hop.go:7`；`docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md:1678` | no-reauth 只对当前跳有效，B/C→B/C 同 Origin 跳会丢失标记并重新进入 Registry 认证路径；凭据有 Host 绑定兜底，但匿名 Token 仍可能被重取。属 R-13/D4 已知 BLOCKED 范围，未在 R-02 行写明。 | 在 R-02 residual 注明“逐跳有效，跨跳持久化依赖 R-13”；不要在本批实现 hop state。 |

## 3. 验证记录

在 HEAD `6e17cb4`、`TMPDIR=/tmp` 下实际执行：

- `go test ./... -count=1`：全部包 `ok`（含 `internal/gateway` 119.985s）。
- `go test -race ./internal/gateway ./internal/v2auth -count=1`：均 `ok`（gateway 181.576s）。
- `go vet ./internal/gateway ./internal/v2auth`：无输出，退出 0。
- `git show --stat 075bc72`：仅 `G2-LEDGER.md` + `REDIRECT-A/B/RULING.md`，无代码/测试。
- `sha256sum`：REDIRECT-A/B、TOKEN-GEN-A/B 的前缀与两份裁定引用一致。

## 4. 最终裁定

**CHANGES_REQUIRED**：

1. 修正 `G2-LEDGER.md:16` 对空 allowlist 的失实描述（P1-1）。
2. 让 `TestR02_NoReauthSkipsTokenFetch` 真正区分 no-reauth 分支（P1-2）。
3. 更新 TOKEN-GEN 的状态/提交/注释，并补 `gateway.New` 代际分配测试（P2-1/P2-2）。

REDIRECT 的 **BLOCKED 裁定不应被改为 PASS**：R-03/R-06/R-07/R-13 仍未实施，D1/D3 冲突仍需所有者裁决；本批没有、也不应关闭这些 finding。
