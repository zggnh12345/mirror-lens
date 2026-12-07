# REVIEW-C2-SECURITY-R2 — Mirror Lens 3.5.28 G2-C2 第二轮独立安全与契约复核

- 复核对象：终态代码 `91573b7e1844886430e4d659648aae2663412d65`（`fix(3.5.28): close C2 review P1/P2 evidence gaps`）
- 文档 HEAD：`388842d5dc124a4809e1817f918836ccb0a5d313`
- 仓库/分支：`/opt/data/cache/scratch/3.5.27-impl` / `feat/3.5.28-g2`
- 复核方式：只读。未修改仓库文件，未 commit/push/merge/tag，未启动实现。
- 结论：**verdict = PASS**
- 计数：**P0 = 0，P1 = 0，P2 = 0**（首轮安全 P2=4、证据 P1=2/P2=4 全部逐项闭合）
- R-03 建议：**在 C2 范围转 `CLOSED`**；C/External allowlist 仍归 `R-06`/C3，`R-06` 保持 `OPEN_G2`；不新增 Finding ID，不把 R-06/C3 工作计入 R-03。

---

## 0. 绑定与只读证据

| 检查 | 命令 | 结果 |
|---|---|---|
| 工作区干净 | `git status --short` | 空（复核开始与结束各查一次） |
| 当前 HEAD | `git rev-parse HEAD` | `388842d5dc124a4809e1817f918836ccb0a5d313` |
| 代码 HEAD | `git rev-parse 91573b7` | `91573b7e1844886430e4d659648aae2663412d65` |
| 内部零改动 | `git diff --stat 91573b7..HEAD -- internal` | 空 |
| 91573b7..HEAD 改动范围 | `git diff --name-only 91573b7..HEAD` | 仅 12 个 `docs/…` 文件（含两份首轮报告与两份 R2 日志） |
| 修复提交改动范围 | `git show --stat 91573b7` | 5 个文件：`gateway.go` + 4 个 `_test.go`，全在 `internal/` |
| C2 整体代码范围 | `git diff --name-only fe62e21^..91573b7` | `internal/` 11 个实现/测试文件 + 文档/日志；无 `go.mod`/`go.sum`/配置/Schema/迁移 |

结论：代码基线 `91573b7` 与文档 HEAD `388842d` 的 C2 证据一致；首轮两路报告已归档，主控修复只动代码/测试，随后文档提交不再触碰 `internal/`。

---

## 1. 首轮 SEC-C2-01～04 逐项闭合

### SEC-C2-01（P2）O 跳丢弃 `RedirectPolicy` 决策，B→O 不再清 Authorization/Cookie —— **已闭合**

- 首轮问题：`gateway.go` 的 O 分支计算 `RedirectPolicy` 后丢弃决策 `d`，父提交原本在跨 Origin 时清头。
- 终态代码：`internal/gateway/gateway.go:733-746`：
  - `:734-737` 取 `d, derr := v2auth.RedirectPolicy(v2auth.RedirectRegistry, r.Method, from, r.URL, len(via))`，`derr != nil` 直接返回；
  - `:740-742` `if d.StripAuth { r.Header.Del("Authorization") }`；
  - `:743-745` `if !sameOrigin { r.Header.Del("Cookie") }`；
  - `:746` 才 `bindRedirectTarget`。
- 决策语义确认：`internal/v2auth/identity.go:449` 计算 `sameOrigin`，`:473-477` Registry 默认分支返回 `StripAuth: !sameOrigin`，因此 B→O 跨 Origin 必为 `true`；Cookie 由 `!sameOrigin` 无条件清除。
- B→O 测试真实跨 Origin：`internal/gateway/redirect_c2_test.go:153-172` `TestOfficialBackToOriginStripsHeaders`，`:154-156` 夹具来源 `https://cdn1.example/blob` → 目标 `https://registry-1.docker.io/v2/x/blobs/2`（不同 Origin），`:157-158` 注入 `Authorization: Bearer SECRET-TOKEN` 与 `Cookie: session=SECRET-COOKIE`，`:159-165` 断言放行且状态类为 `RedirectTargetOfficial`，`:166-171` 断言两个头均被清空。**不是同 Origin 空转用例。**
- 判定：CLOSED。

### SEC-C2-02（P2）hop-state no-reauth 主路径无具名测试 —— **已闭合**

- 首轮问题：`TestR02_NoReauthSkipsTokenFetch` 走旧的 `WithNoReauth` 兼容分支，未覆盖 `registryprivate.go:202-212` 的 hop-state 主短路。
- 终态生产路径：`internal/gateway/registryprivate.go:202-211`：`RedirectHopStateFromContext` 命中 → `st.Validate()` → `st.NoReauth()` → `:209-210` 删 `Authorization`/`Cookie` → `:211` 直接 `base.RoundTrip(req)`，不取 Token；`:213-217` 才是旧 `IsNoReauth` 兼容分支。
- 新增具名测试：`internal/gateway/g2_redirect_test.go:149-189` `TestRegistryAuthTransportHopStateNoReauthSkipsTokenFetch`：
  - `:149-159` fake base 内断言进入时两头已空、返回 401 + Bearer Challenge；
  - `:161-162` 构造真实 hop state：`NewRedirectHopState(RedirectStageRedirect, 1, RedirectTargetCDN).WithNoReauth().WithCleared().WithBasis(RedirectBasisLegacyCDN)`，经 `WithRedirectHopState` 写入；
  - `:164-165` 注入 `Authorization`/`Cookie` 后调用 `RoundTrip`；
  - `:176-188` 断言 401 直接透传、`baseCalls==1`（无重试/无取 Token）、Token 缓存条目为 0。
  - 该状态通过 `Validate()`（`internal/v2auth/redirect_state.go:190-199` 要求 CDN/External 必须 `noReauth && cleared && basis`，且不得带 Policy/Snapshot），确实命中 `:202-211` 主分支而非兼容分支。
- 补充约束测试：`internal/v2auth/c1_identity_state_test.go:209-229` `TestRedirectHopStateRejectsInvalidNoReauthCombinations` 覆盖缺 `NoReauth`、缺 `Cleared`、缺 `Basis` 及非法带 `Policy` 的 B 状态均被拒。
- 判定：CLOSED。

### SEC-C2-03（P2）D3 `target_class/target_endpoint_id` 未被断言 —— **已闭合**

- 终态生产输出：`internal/gateway/gateway.go:771-797`；`:777-782` 仅当 resolver 实现 `endpointOriginClassifier` 时只读分类，`:791` 写 `target_class`，`:793-795` 仅 `targetID>0` 时追加 `target_endpoint_id`，`:796` 记日志，`:797` 仍返回 `ErrPolicyMissing` 拒绝。
- 新增断言：`internal/gateway/d3_cross_origin_observation_test.go:41-103` `TestD3CandidateCrossOriginDenialObservation`：
  - `:72-73` 改用带生命周期分类的 `d3SameOriginPolicy{}`；
  - `:91-92` 明确断言日志含 `target_class=active`、`target_endpoint_id=9`；
  - `:149-151` 分类桩返回 `EndpointOriginActive, EndpointID=9, EndpointGen=1`；
  - `:98-102` 显式禁止 `SECRET-TOKEN`/`SECRET-COOKIE`/`Authorization`/`Cookie` 出现在日志中。
- 具名日志：`logs/c2-r2-named-tests.log` 第 16 项为该用例，PASS，计数 21/21（见 §4）。
- 判定：CLOSED。

### SEC-C2-04（P2）死代码 Node 级 Resolve 与矛盾注释误导 —— **已闭合**

- 终态注释：`internal/gateway/gateway.go:813-816` 明确写 `recheckRedirectPolicy` 是「C1 之前的旧测试夹具读取路径，生产 applyRedirectPolicy 已改为按跳分类并写回 RedirectHopState，不会再调用本函数」，并声明 `p.SourceID==0` 的 Node 级 `Resolve` 分支「不是 C2 生产回退路径，禁止在新代码中复用」。
- 终态注释：`internal/gateway/gateway.go:682-684` 明确 `isBlobPlan` 「C2 起 applyRedirectPolicy 不再消费该布尔参数；本函数仅由旧测试夹具引用，不是生产重定向分类入口」；`applyRedirectPolicy` 第三参数在 `:695` 为 `_ bool`，函数体不读它。
- 生产调用链核对：全仓库生产路径未调用 `recheckRedirectPolicy`/`isBlobPlan`；候选路径只经 `gateway.go:800` → `redirect_classify.go:95` 的 `ResolveTarget`，无 Node 级 `Resolve` 回退。
- 判定：CLOSED。

---

## 2. 终态边界、GW-02 与 D3 安全语义

### 2.1 C2/C3 边界与 Schema/依赖/配置 —— 无越界

- 官方跨 Origin 仍是 provisional legacy CDN，不是 allowlist 命中：`internal/gateway/redirect_classify.go:39-46`（非 O 目标返回 `RedirectTargetCDN + RedirectBasisLegacyCDN`）；`internal/gateway/gateway.go:756-764` 日志含 `matched_rule=legacy.cdn.official`、`basis=legacy_cdn`。
- 授权依据枚举无 allowlist 依据：`internal/v2auth/redirect_state.go:80-87` 只有 `RedirectBasisNone`/`RedirectBasisLegacyCDN`，注释 `:81` 写明 allowlist 由 C3 引入。
- 全仓相关命中仅为注释：`redirect_state.go:81,136`、`redirect_classify.go:40`、`registryprivate.go:51,443`（后者是既有 private_auth_hosts allowlist，非 CDN allowlist）；无 IDNA/punycode/ASCII-only 实现。
- `ClassifyEndpointOrigin` 未命中返回 `Unknown`（`internal/store/policy.go:280`），由 Gateway 失败关闭（`redirect_classify.go:82-83`），**不是空表放行**；也未引入任何“命中即放行”的 CDN 白名单。
- Schema/依赖/配置：`91573b7` 仅 5 个 `internal/` 文件；`fe62e21^..91573b7` 无 `go.mod`/`go.sum`/配置/Schema/迁移改动。未改凭据/Realm/Token 语义；SNI 改为按跳读取是 C2 明确目标（见 §3）。

### 2.2 GW-02 仍拒绝候选跨 Origin —— 保持

- `internal/gateway/gateway.go:771-798`：`if !sameOrigin` 分支先打 `AuthPolicyMissing`/`AuthCrossOriginDenied` 指标，只读分类观测后 `:797` 返回 `fmt.Errorf("%w: 候选源跨 Origin 重定向未授权…", v2auth.ErrPolicyMissing)`；不调用 `ResolveTarget`、不写 snapshot、不放行。
- 具名测试：`internal/gateway/g2_redirect_test.go:87` `TestGW02_CandidateCrossOriginRedirectRejected`、`:101` `TestGW02_CandidateSameOriginBindsTargetSnapshot`；D3 用例 `d3_cross_origin_observation_test.go:41-103,106-141` 亦断言拒绝。

### 2.3 D3 观测不记录敏感信息 —— 保持

- `internal/gateway/gateway.go:783-796` 的 attrs 仅 `request_id`/`source_registry`/`source_id`/`current_origin`/`candidate_origin`/`deny_reason`/`matched_rule`/`target_class`/可选 `target_endpoint_id`；无 Authorization/Cookie/Token/请求头/查询串（含签名 query）。
- `target_class` 来自 `EndpointOriginMatch.State.String()`（`internal/store/policy.go:195-206`），`target_endpoint_id` 是分类结果整数 ID，均为非敏感元数据。
- 测试 `internal/gateway/d3_cross_origin_observation_test.go:53-54` 注入敏感头，`:98-102` 断言日志不含其字面值或头名。

### 2.4 B/C 显式 no-reauth/cleared、无 Policy/Snapshot、不继承源策略 —— 保持

- 写回：`internal/gateway/redirect_classify.go:122-129` 对 CDN/External 要求 `!HasSnapshot`、必须有 `Basis`，写 `WithNoReauth().WithCleared().WithBasis()`；O/A 则 `:117-121` 必须同时带 Policy+Snapshot。
- 不变量：`internal/v2auth/redirect_state.go:190-199` 强制 CDN/External 不得带 Policy/Snapshot、必须 `noReauth && cleared && basis`；`:180-189` 强制 O/A 不得带 no-reauth/cleared/basis。
- 不继承：`internal/v2auth/policy.go:217-225` 在 `RedirectStageRedirect` 无 Policy 直接返回 `false`，不回退父 context；`internal/gateway/gateway.go:702-711` 无策略时只允许链上 CDN/External 继续，否则 `ErrPolicyMissing`。
- 传输短路：`internal/gateway/registryprivate.go:202-211`（见 §1 SEC-C2-02）。
- B/C 多跳续跳条件限定为链上 `CDN/External`：`internal/gateway/gateway.go:706-709`，具名测试 `redirect_c2_test.go:133-151`。

---

## 3. hop-aware 全链核对（终态均正确）

| 项 | 证据 | 判定 |
|---|---|---|
| 链 holder | `internal/v2auth/redirect_state.go:211-231`（`sync.RWMutex` 保护的 `redirectChain`）、`:237-249`（`WithRedirectHopState` 同时写本地与链）、`:257-264`（`RedirectChainStateFromContext`） | PASS |
| 初始 context 多跳 | `internal/gateway/gateway.go:1001-1011`：`WithRegistry`→`WithPolicy`→`WithIdentity`→`WithRegistryRequestIdentity`；官方额外 `WithInitialOfficialSnapshot`（`:1005-1007`）；初始 hop 为 `Initial+Policy+Snapshot`（`:1008-1011`）。测试 `redirect_c2_test.go:133-151`、`:174-196` 均用首跳前保存的 `initialCtx` 构造第二跳 | PASS |
| `PolicyFromContext` hop-aware | `internal/v2auth/policy.go:217-236`：Redirect 阶段以链上最新状态为唯一权威；无策略返回 false；Initial 优先链，最后才兼容旧 `policyCtxKey` | PASS |
| registryprivate hop-state no-reauth | `internal/gateway/registryprivate.go:202-211`；具名 `g2_redirect_test.go:149-189` | PASS |
| sni 按跳读取 | `internal/gateway/sni.go:24-38`，`:35` 经 `PolicyFromContext(ctx)` 读 `TLSServerName`，无策略回退 URL Host | PASS |
| 分类先于解析、代次一致 | `internal/gateway/redirect_classify.go:69-101`（先 `ClassifyEndpointOrigin`，Active 才 `ResolveTarget`，并校验 `EndpointID/EndpointGen`）；`:141-150`（`sameEndpointPolicy` 比较 Endpoint/Cred/Policy 代次等） | PASS |
| O 恢复初始官方快照 | `redirect_classify.go:41-57` 从 `InitialOfficialSnapshot` 读回；测试 `redirect_c2_test.go:28-56` 让初始快照 `CredGen=9`、Realm 与当前 ctx policy 不同并断言读回初始（修复证据 P2-01） | PASS |

未发现双读旧 `WithPolicy`、Node 级 `Resolve` 回退或跨跳继承源策略的生产路径。

---

## 4. 测试与日志（绑定 91573b7）

### 4.1 归档日志

| 日志 | HEAD 绑定 | SHA-256（实测 `sha256sum`） | 结果 |
|---|---|---|---|
| `logs/c2-r2-gate.log` | `91573b7…`（首末行均 `HEAD=91573b7…`） | `0ec2dc63d0d1c5d6fe12c2b9afcd0ad57a5e1844c882d656581e770ee3a7b47f` | 6 个门禁命令全部 `EXIT: 0`，`FAIL`/`--- FAIL` 计数 0 |
| `logs/c2-r2-named-tests.log` | `91573b7…`（首末行均 `HEAD=91573b7…`） | `27d742f17d66d10db6fb28a66c034f4b57c7cd8ea87cc4050d9cdfdc76a528fe` | 21 条具名命令、21 条 `--- PASS`、`PASS_COUNT=21`、`FAIL_COUNT=0`、每条 `EXIT: 0` |

两者 SHA-256 与 `C2-HOP-CLASSIFICATION.md:93`、`G2-LEDGER.md:53` batch 24 的记录一致。首轮 `c2-gate.log`/`c2-named-tests.log`（17/17）保留为 `fe62e21` 原始证据，未覆盖。

### 4.2 21 项具名测试源码存在性（逐项 `func Test…` 回源）

- Store：`internal/store/classify_origin_test.go:11` `TestClassifyEndpointOriginLifecycleStates`、`:47` `…UnknownAndScope`、`:64` `…NodeIsolation`。
- Gateway：`internal/gateway/redirect_c2_test.go:28/57/73/93/120/133/153/174` 依次对应 `TestClassifyRedirectTargetOfficialOriginWins`、`…OfficialNonOriginRemainsLegacyCDN`、`…CandidateActiveBindsTargetSnapshot`、`…DisabledAndRetired`、`…UnknownFailsClosed`、`TestOfficialLegacyCDNChainContinuesWithoutPolicy`、`TestOfficialBackToOriginStripsHeaders`、`TestRedirectChainHolderSurvivesNextHop`；`internal/gateway/g2_redirect_test.go:87/101/121/149/191` 对应 `TestGW02_CandidateCrossOriginRedirectRejected`、`…CandidateSameOriginBindsTargetSnapshot`、`TestR01_OfficialCrossOriginRedirectStripsAndMarksNoReauth`、`TestRegistryAuthTransportHopStateNoReauthSkipsTokenFetch`、`TestR02_NoReauthSkipsTokenFetch`；`internal/gateway/d3_cross_origin_observation_test.go:41/106/165` 对应 `TestD3CandidateCrossOriginDenialObservation`、`TestD3CrossOriginDenialWithoutAuthorityDoesNotFallback`、`TestD3CandidateSameOriginNotCrossOriginDenied`。
- v2auth：`internal/v2auth/c1_identity_state_test.go:181` `TestRedirectHopStateValidationAndRoundTrip`、`:209` `TestRedirectHopStateRejectsInvalidNoReauthCombinations`。
- 21 项全部在 `logs/c2-r2-named-tests.log` 中有对应 `=== go test … -run ^Test…$` 与 `--- PASS` 行；无 `t.Skip`/空壳。

### 4.3 本会话独立复跑

```
go version go1.27.3 linux/amd64
HEAD=388842d5dc124a4809e1817f918836ccb0a5d313
go test ./internal/store ./internal/v2auth ./internal/gateway -count=1
  RC=0, ELAPSED=119s
  ok internal/store 37.889s / ok internal/v2auth 0.005s / ok internal/gateway 118.573s
日志：/opt/data/cache/scratch/c2-review-r2/security/evidence/r2-pkg-tests.log
```

三个包测试二进制包含上述全部 21 项具名测试，因此本会话确实执行了它们；归档日志另给出逐项 `-run` 的 21/21 PASS 证据。

**限制（如实披露）**：本会话尝试用脚本逐条重放 `c2-r2-named-tests.log` 的 21 条 `go test -run` 命令时，工具审批超时返回 BLOCKED，该脚本未执行；按工具约束未重试或改写等价命令。逐项结论依赖归档 21/21 日志与上述包级复跑，不把脚本执行写成已发生。

---

## 5. 未覆盖与边界

- 本复核未启动真实 Registry/CDN 网络环境；B→O 清头、D3 观测、hop-state 短路均以代码 + 现有测试夹具为据，未做公网重定向实机验证。
- 未重跑归档 `go test -race ./...`；`c2-r2-gate.log` 中该项绑定 `91573b7` 且 `EXIT: 0`，本复核未把它冒充为本会话重跑。
- 首轮证据线记录的 `TestT52ReserveRCommitRace` flake 属 `internal/unified`，非 C2 范围，不改变本裁定。
- 状态文件 `G2-FINDINGS-MATRIX.md:62`、`G2-CURRENT-STATE.md`、`G2-ACCEPTANCE.md:9` 仍写 `R-03=FIXED_PENDING_REVIEW`；这是复核前的正确快照。本复核给出 CLOSED 建议，状态登记须由主控在复核后更新，本复核未改任何文件。

---

## 6. 最终裁定

- **verdict = PASS**；**P0 = 0，P1 = 0，P2 = 0**。
- 首轮四项安全 P2（SEC-C2-01～04）逐项闭合，附 file:line 证据；首轮证据 P1=2/P2=4 亦按 `C2-HOP-CLASSIFICATION.md:99-108` 与 `G2-LEDGER.md:53` batch 24 落地（初始 context 多跳、O 初始快照区分、矩阵 9 列、R-04/R-06 口径、D3 具名纳入）。
- 终态无 C3 越界（无 allowlist/ASCII-only/空表拒绝），无 Schema/依赖/配置变动，无凭据/Realm/Token/SNI 语义外扩；GW-02 候选跨 Origin 仍拒绝；D3 观测不含 Token/凭据/敏感头/签名 query；B/C 显式 no-reauth/cleared 且无 Policy/Snapshot、不继承源策略；链 holder/初始 context/`PolicyFromContext`/registryprivate/sni 逐跳语义均正确。
- **R-03：可在 C2 范围转 `CLOSED`**。关闭范围仅含 O/A/disabled/retired/Unknown 分类、A 目标快照写回、O 初始官方快照恢复、B legacy no-reauth/cleared 与拒绝路径正确性；**C/External allowlist 仍属 `R-06`/C3，保持 `OPEN_G2`**，不得计入 R-03，也不新增 R-03a/b Finding ID。
- 本报告文件 SHA-256 见复核最终消息（按交付文件二进制字节计算）。
