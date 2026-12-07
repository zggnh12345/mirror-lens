# REVIEW-C2-SECURITY — Mirror Lens 3.5.28 G2-C2 安全与契约独立复核

- 复核对象：`feat(3.5.28): implement C2 hop classification and snapshot writeback`
- 代码 SHA：`fe62e21526eed44cef0243d9535bec9ff17e6ef1`
- 文档 HEAD（绑定）：`26c221823f8ab645342091cc6b9e91658d139320`
- 仓库/分支：`/opt/data/cache/scratch/3.5.27-impl` / `feat/3.5.28-g2`
- 复核日期：2026-12-07
- 方式：只读（`git status --short` 为空；未 checkout、未修改仓库文件、未 commit/push/merge/tag、未启动实现）
- 结论：**verdict = CHANGES_REQUIRED**
- 计数：**P0 = 0，P1 = 0，P2 = 4**
- R-03 建议：**拆分（SPLIT）**；当前保持 `FIXED_PENDING_REVIEW`，其中 C2 范围在修复 P2 后可关闭，C 类 allowlist 可达性仍归 `R-06`/C3。

---

## 0. 绑定与只读证据

| 检查 | 命令 | 结果 |
|---|---|---|
| 工作区干净 | `git status --short` | 空 |
| 当前 HEAD | `git rev-parse HEAD` | `26c221823f8ab645342091cc6b9e91658d139320` |
| 文档前移内容 | `git diff 9ef7fba..26c2218 -- docs/evidence/3.5.28/g2/C1-D3-IMPLEMENTATION.md` | 仅 1 行 C1 时点措辞（C2 已由 `fe62e21` 实施） |
| `internal/` 零改动 | `git diff --stat fe62e21 26c2218 -- internal/` | 无输出 |
| 被审提交文件 | `git diff --name-only fe62e21^ fe62e21` | 12 个文件，全部 `internal/**` 测试/实现，无 schema、依赖、配置 |
| C2 门禁日志 SHA-256 | `sha256sum docs/evidence/3.5.28/g2/logs/c2-gate.log` | `585bbab527737fde27f8c4038db10001f3af353468d3418bba03348772797427`（与文档一致） |
| C2 具名测试日志 SHA-256 | `sha256sum .../c2-named-tests.log` | `ebf53df83d80f2599214b6899e23b6d9ee00ee81d6ffa184cfb7df89725caa11`（与文档一致） |
| 日志基线 | `head -1` / `DONE` | 两者均为 `HEAD=fe62e21526eed44cef0243d9535bec9ff17e6ef1` |

结论：代码基线 `fe62e21` 与文档 HEAD `26c2218` 的 C2 证据一致；`internal/` 未被文档提交改动。

---

## 1. 七项重点核查（结论 + 文件:行号证据）

### 1) 是否越界实现 C3（allowlist / ASCII-only / 空表未命中拒绝）；是否新增 Schema/依赖/配置或改动凭据/Realm/Token/SNI 语义

**结论：未越界，未新增 Schema/依赖/配置。**

- 官方跨 Origin 仍是 provisional legacy CDN，不是 allowlist 命中：`internal/gateway/redirect_classify.go:39-46`（注释与 `RedirectBasisLegacyCDN`）；`internal/gateway/gateway.go:737-755`。
- 唯一授权依据枚举只有 `legacy_cdn`，没有 allowlist 依据：`internal/v2auth/redirect_state.go:80-87`。
- 候选跨 Origin 仍一律拒绝，没有 allowlist 放行：`internal/gateway/gateway.go:761-788`。
- 全仓库无 allowlist/IDNA/ASCII-only 实现（C2 代码仅 3 处相关注释）：`rg -n "allowlist|IDNA|punycode|ASCII" internal/gateway/redirect_classify.go internal/gateway/gateway.go internal/v2auth/redirect_state.go internal/store/policy.go` 仅命中注释 `redirect_state.go:81,136`、`redirect_classify.go:40`。
- 无 Schema/依赖/配置改动：`git diff --name-only fe62e21^ fe62e21` 为 12 个 `internal/**` 文件；`git diff --stat ... -- go.mod go.sum ...` 为空。
- 凭据/Realm/Token 语义未改；SNI 变为按跳读取是 C2 明确目标（`policy.go` 改造 + `sni.go:35`），不是额外扩张：`internal/v2auth/policy.go:211-236`、`internal/gateway/sni.go:24-37`。

**判定：C2 没有提前实现 C3。** 唯一新增的“分类”是 Endpoint 生命周期（`Active/Disabled/Retired/Unknown`），这是 O/A/disabled/retired/Unknown 分类本身所必需，不是 allowlist。

### 2) O / A / disabled / retired / Unknown 与失败关闭；是否存在分类与 ResolveTarget 不一致、代次绕过、Node 级 Resolve 回退

**结论：O/A/disabled/retired/Unknown 语义正确，目标分类与 ResolveTarget 结果做了一致性校验，生产路径无 Node 级 Resolve 回退。**

- O（官方同 Origin）恢复初始官方快照：`redirect_classify.go:41-57`（要求 `rid.Valid()`、`SourceID()==0`、`to.Origin()==OfficialOrigin`、`InitialOfficialSnapshot` 且 `Official && SourceID==0`）；写回：`redirect_classify.go:117-121`；初始快照来源：`gateway.go:994-1000`。
- A（候选同 Origin）先分类再 `ResolveTarget`：`redirect_classify.go:69-73`（`ClassifyEndpointOrigin`）→ `redirect_classify.go:77-87`（仅 `Active` 继续）→ `redirect_classify.go:91-95`（必须实现 `TargetPolicyResolver`）→ `redirect_classify.go:99-101`（`np.EndpointID/EndpointGen` 必须等于分类结果）→ `redirect_classify.go:102-107`（写回目标快照）。
- disabled/retired/Unknown 全部失败关闭且错误可区分，且不调用 `ResolveTarget`：`redirect_classify.go:78-86`、`redirect_classify.go:25-28`；`applyRedirectPolicy` 直接返回：`gateway.go:790-793`。
- 代次一致性：`sameEndpointPolicy` 比较 `EndpointID/EndpointGen/CredGen/CredGenKnown/PolicyGen/AllowPlainHTTP/SourceOrigin`：`redirect_classify.go:142-150`，调用点 `gateway.go:794-796`。
- 生产候选路径只调用 `ResolveTarget`，没有 Node 级 `Resolve` 回退：`gateway.go:790` → `redirect_classify.go:95`；`withRegistryPolicy` 对候选也强制 `ResolveTarget`：`gateway.go:913-936`。
- 唯一的 `Resolve`（Node 级）回退在 `recheckRedirectPolicy` 的 `p.SourceID==0` 分支：`gateway.go:843`，但该函数在生产无调用（仅测试），见 P2-04。

**判定：正确。** 分类先于解析，解析后再次校验 `EndpointID/Gen`，不存在“分类与解析结果不一致仍放行”的路径；也不存在生产候选 Node 级 Resolve 回退。

### 3) 官方跨 Origin 的 B legacy 是否只作过渡、是否会被当作 allowlist 命中；B/C 是否显式 no-reauth/cleared 且无 Policy/Snapshot、是否继承源策略

**结论：B 仅为 provisional legacy CDN，不是 allowlist；B/C 显式 no-reauth/cleared 且无 Policy/Snapshot，不继承源策略。**

- B 分类与依据：`redirect_classify.go:45-46` 返回 `Class CDN, Basis legacy_cdn`；日志明确 `matched_rule=legacy.cdn.official`、`basis=legacy_cdn`：`gateway.go:746-754`。
- B 的 `bindRedirectTarget`：无快照、必须有 basis、`WithNoReauth().WithCleared()`：`redirect_classify.go:122-129`。
- B/C 的不变量由 `Validate` 强制：无 policy/snapshot、必须 noReauth+cleared、必须有 basis：`redirect_state.go:190-199`。
- 不继承源策略：`PolicyFromContext` 在 Redirect 阶段无策略直接返回 false，不回退父 context：`policy.go:217-225`；RoundTrip 在 hop state 下先短路：`registryprivate.go:202-212`；B/C 续跳仅依据链上 CDN/External 类：`gateway.go:701-710`。
- 初始 context 仍写入 `WithPolicy`（`gateway.go:991`），但重定向阶段的权威读取走链（`policy.go:218-225`），不会双读旧策略；见 4)。

**判定：符合 C2-SEC-PROVISIONAL-CDN。** B 不是 allowlist 命中；B/C 不携带、也不继承 Policy/Snapshot。

### 4) 链 holder / PolicyFromContext / RoundTrip / sni.go 是否 hop-aware；是否双读旧 v2auth.WithPolicy 或漏读；B/C 多跳是否安全

**结论：hop-aware；旧 `WithPolicy` 不会被重定向阶段双读；B/C 多跳安全。**

- 共享链：`redirect_state.go:211-231`（mutex 保护的 chain），`WithRedirectHopState` 同时写本地与链：`redirect_state.go:235-249`；`RedirectChainStateFromContext`：`redirect_state.go:257-264`。
- `PolicyFromContext` 链优先，Redirect 无策略返回 false；仅 Initial/无链时兼容旧 key：`policy.go:217-236`。
- RoundTrip 以请求本地 hop state 为准，B/C 直接清头并返回，不再读源策略：`registryprivate.go:197-223`。
- SNI 按跳读取，B/C 因 `PolicyFromContext=false` 回退 URL Host：`sni.go:24-37`。
- B/C 多跳续跳条件显式限定为链上 `CDN/External`：`gateway.go:701-710`；`TestOfficialLegacyCDNChainContinuesWithoutPolicy` 覆盖 B→B。
- 旧 `v2auth.WithPolicy` 仍写在起点（`gateway.go:991`），但生产读取方（`gateway.go:701/810`、`registryprivate.go:219`、`sni.go:35`、`identity.go:285`）都经 `PolicyFromContext`；在 Redirect 阶段链状态优先，因此不会双读。对 raw key 的直接读取在全仓库不存在（`rg policyCtxKey` 仅 `policy.go` 定义/写入/回退）。

**判定：正确。** 唯一的旧 key 回退只在 Initial/无链（`policy.go:226-236`），不会把源策略带进 B/C。

### 5) GW-02 候选跨 Origin 拒绝是否改变；D3 观测是否含字段且不记录敏感信息

**结论：GW-02 语义未变；观测字段有 `target_class/target_endpoint_id`，且不记录 Token/凭据/请求头/签名 query。**

- 候选跨 Origin 仍在分类前直接拒绝：`gateway.go:761-788`；错误仍 `%w: ErrPolicyMissing`。
- 观测字段：`request_id/source_registry/source_id/current_origin/candidate_origin/deny_reason/matched_rule/target_class`，`target_endpoint_id` 仅在 >0 时追加：`gateway.go:765-786`。
- `target_class` 只来自 `EndpointOriginState.String()`（`store/policy.go:195-206`），不含敏感值；`targetID` 来自 `EndpointOriginMatch`（`store/policy.go:208-213`）。
- 未记录 Authorization/Cookie/Token/签名 query 或请求头；测试也显式禁止 `SECRET-TOKEN/SECRET-COOKIE/Authorization/Cookie`：`d3_cross_origin_observation_test.go:95-99`。
- 注意：该断言测试当前未进入 C2 具名日志（见 P2-03），且测试用 nil resolver，未验证 `target_class/target_endpoint_id` 两个字段实际输出。

**判定：语义正确；测试证据不足（P2-03）。**

### 6) R-03 验收语义：C2 能否关闭 R-03，还是只能关闭 O/A/disabled/retired/Unknown 分类与写回，C 类 allowlist 留给 C3

**结论：只能关闭 C2 范围；不能关闭 R-03 原始语义中“同 Node 其他 enabled Endpoint 可达”的跨 Origin allowlist 部分。**

- R-03 原始描述包含“同 Node 其他 enabled Endpoint 可达”，而 `UNIQUE(node_id, origin)` 使其必然跨 Origin（`docs/evidence/3.5.28/g2/decisions/REDIRECT-OWNER-DECISION-PACK.md:34`），与 D3=4 的“候选跨 Origin 一律拒绝”冲突。
- 所有者裁决 D3=4：维持 GW-02 拒绝 + 只加观测（`G2-CURRENT-STATE.md:125`），因此 allowlist 可达性被明确留给 R-06/C3。
- C2 文档也自述 C 类 allowlist 随 C3（`C2-HOP-CLASSIFICATION.md:56`；`G2-FINDINGS-MATRIX.md:62`）。

**建议：将 R-03 拆分为：**
- **R-03a（C2 范围）**：O/A/disabled/retired/Unknown 分类、A 目标快照写回、O 初始快照恢复、B/C no-reauth/cleared——修复本报告 P2 后可 `CLOSED`。
- **R-03b（allowlist 可达性）**：候选同 Node/跨 Origin 的显式 allowlist，归入 `R-06`/C3，保持 `OPEN_G2`。
- 在拆分记录落盘且 P2-01/P2-02 处理前，`R-03` 维持 **`FIXED_PENDING_REVIEW`**，不得直接 `CLOSED`。

### 7) 测试是否真正覆盖安全不变量；是否空跑/跳过/只测 mock 未验证生产路径

**结论：主路径大多覆盖，但两处关键生产路径/字段未被具名证据覆盖（P2-02/03）；未发现空跑或 `t.Skip`。**

- 独立复跑（本复核执行，非仅读日志）：
  - `go test ./internal/gateway -run 'Test(ClassifyEndpointOrigin|ClassifyRedirectTarget|OfficialLegacyCDNChain|RedirectChainHolder|GW02|R01_|R02_|D3)' -count=1 -v` → `16` 个 `=== RUN`，全部 PASS（含 disabled/retired 两个子测试）。
  - `go test ./internal/store -run TestClassifyEndpointOrigin -count=1` → `ok`。
  - `go test ./internal/v2auth -count=1` → `ok`。
  - `TestOpenUpstreamCDN302`、`TestRedirectCDN302Fixture`、`TestApplyRedirectPolicyRegistryCrossHostStripsAuth` 等端到端/夹具测试 PASS。
- 覆盖到的：O 初始快照、B legacy、A 写回、disabled/retired/Unknown、GW-02 拒绝、B→B 链、A→A 链、代次漂移拒绝、store 生命周期/Node 隔离。
- 未覆盖/不足：
  - `registryprivate.go:202-212` 的 hop-state 主短路路径没有直接测试；`TestR02_NoReauthSkipsTokenFetch` 用的是旧 `WithNoReauth` 分支（`g2_redirect_test.go:163`），不是新 hop state。见 P2-02。
  - D3 观测测试用 nil resolver（`d3_cross_origin_observation_test.go:72`），未断言 `target_class/target_endpoint_id`；且该测试与 `TestOpenUpstreamCDN302` 未列入 `c2-named-tests.log` 的 17 项，只被全量 `go test ./...` 间接覆盖。见 P2-03。
  - O 的 `TestClassifyRedirectTargetOfficialOriginWins` 用 `WithPolicy + WithInitialOfficialSnapshot` 但未建链（`redirect_c2_test.go:14-25`），与生产 `withRegistryPolicy` 的链起点（`gateway.go:997-1000`）略不同；C1 测试覆盖了链起点，故风险低。

---

## 2. Findings

### 汇总

| ID | 级别 | 标题 |
|---|---|---|
| SEC-C2-01 | P2 | O 跳丢弃 `RedirectPolicy` 决策，B→O 跨 Origin 不再清 Authorization/Cookie（防御性回归） |
| SEC-C2-02 | P2 | 新 hop-state no-reauth 主路径无直接测试；R02 测的是 legacy 分支 |
| SEC-C2-03 | P2 | D3 观测的 `target_class/target_endpoint_id` 未被测试断言，且具名日志遗漏该用例 |
| SEC-C2-04 | P2 | `recheckRedirectPolicy` 死代码仍含 Node 级 `Resolve`；`isBlobPlan` 注释与 `_ bool` 矛盾 |

### SEC-C2-01（P2）O 跳丢弃 RedirectPolicy 决策

- 证据：`internal/gateway/gateway.go:732-736`
  ```go
  case v2auth.RedirectTargetOfficial:
      if _, derr := v2auth.RedirectPolicy(v2auth.RedirectRegistry, r.Method, from, r.URL, len(via)); derr != nil {
          return derr
      }
      return bindRedirectTarget(r, len(via), target)
  ```
  决策 `d` 被丢弃；对比 B 分支 `gateway.go:737-745` 在 `d.StripAuth` 时删除 `Authorization` 并总是删除 `Cookie`。
- 父提交行为：`fe62e21^:internal/gateway/gateway.go:720-734` 先按 `sameOrigin` 选 `RedirectCDN`，再统一 `if d.StripAuth { Del("Authorization") }`、`if !sameOrigin { Del("Cookie") }`。因此 **B→O（跨 Origin 回到官方 Origin）在 C2 从“清头”退化为“不清头”**。
- 现实可利用性：当前 registry plan 的 `plan.Header` 只含 `Accept`（`internal/adapter/registryadapter/registry.go:347-368`），且 Go 标准库对跨域重定向默认不复制敏感头，故当前生产路径**未发现可直接利用的凭据泄露**。
- 风险：`RedirectPolicy` 的契约在 O 分支被再次“计算后丢弃”，与本 finding 家族（R-03“recheck 结果被丢弃”）同类；若未来 `plan.Header` 带 Authorization/Cookie（`TestOpenUpstreamCDN302` 已示范这种 plan，`redirect_policy_test.go:304-311`），B→O 会把初始请求的敏感头重新带回官方 Origin。
- 建议：O 分支同样 `if d.StripAuth { r.Header.Del("Authorization") }`，并在 `!sameOrigin` 时 `Del("Cookie")`；或对 `!sameOrigin` 直接复用 CDN 决策。补 B→O 用例。

### SEC-C2-02（P2）hop-state no-reauth 主路径无直接测试

- 生产主路径：`internal/gateway/registryprivate.go:202-212`（本地 hop state 存在且 `NoReauth` 时清头并直接 `base.RoundTrip`，不取 Token）。
- 现有 R02 测试走的是 legacy 分支：`internal/gateway/g2_redirect_test.go:163` 使用 `v2auth.WithNoReauth(...)`，对应 `registryprivate.go:213-217` 的兼容分支，**没有构造 `RedirectHopState{CDN, noReauth, cleared}`**。
- 影响：C2 新引入的“B/C 401 不取 Token”关键不变量没有被具名测试直接证明；若 hop-state 分支未来被改坏，legacy 测试仍会通过。
- 建议：新增测试：构造 `RedirectStageRedirect/CDN + WithNoReauth + WithCleared + Basis` 的请求，让 base 返回 401 Bearer Challenge，断言 `base` 只被调用 1 次、无 token 请求、Authorization/Cookie 被清；再补 B→O 恢复认证用例。

### SEC-C2-03（P2）D3 `target_class/target_endpoint_id` 未被断言

- 生产输出：`internal/gateway/gateway.go:765-785` 在有 classifier 时写 `target_class`，`targetID>0` 时写 `target_endpoint_id`。
- 现有测试：`internal/gateway/d3_cross_origin_observation_test.go:72` 以 `nil` resolver 调用，`target_class` 必为 `unavailable`，且断言列表 `:81-90` 未包含 `target_class`/`target_endpoint_id`。
- 影响：R-03/D3 观测的验收字段没有被测试锁定；且该测试与 `TestOpenUpstreamCDN302` 未进入 `c2-named-tests.log`（17 项清单，见日志第 3-108 行）。
- 建议：补一个带 `d3SameOriginPolicy`（Active, ID=9）的跨 Origin 用例，断言 `target_class=active`、`target_endpoint_id=9`，并确认无敏感字段；将该用例加入具名日志。

### SEC-C2-04（P2）遗留死代码与矛盾注释

- `recheckRedirectPolicy`（`internal/gateway/gateway.go:806-856`）生产无调用（`rg -n "recheckRedirectPolicy"` 仅测试），但其 `p.SourceID==0` 分支仍含 Node 级 `resolver.Resolve` 回退（`gateway.go:843`）。未来若被误接回生产，会重新引入 R-03 要消除的 Node 级回退。
- `isBlobPlan`（`gateway.go:682-686`）注释称 Manifest 不得走 CDN，但 `applyRedirectPolicy` 的第三参数已是 `_ bool`（`gateway.go:694`），函数体不使用它；`isBlobPlan` 仅测试引用。
- 建议：删除 `recheckRedirectPolicy`/`isBlobPlan` 或显式标注 deprecated 并移除误导注释；至少在 R-03 关闭记录中说明二者非生产路径。

---

## 3. 逐项安全不变量核对（通过项）

| 不变量 | 证据 | 结果 |
|---|---|---|
| C2 不实现 allowlist/ASCII-only/空表拒绝 | `redirect_state.go:80-87`（仅 legacy_cdn）；无 allowlist 代码 | PASS |
| 无 Schema/依赖/配置改动 | 12 个 `internal/**` 文件；`go.mod/go.sum` diff 为空 | PASS |
| O 恢复初始官方快照 | `redirect_classify.go:48-56`；`gateway.go:994-1000` | PASS |
| A 仅 Active + ResolveTarget + 写回 | `redirect_classify.go:77-107` | PASS |
| 分类与解析一致性 | `redirect_classify.go:99-101` | PASS |
| disabled/retired/Unknown fail-closed | `redirect_classify.go:78-86` | PASS |
| 无生产 Node 级 Resolve 回退 | `gateway.go:790` + `redirect_classify.go:95`；仅死代码 `gateway.go:843` | PASS（见 P2-04） |
| B 仅 legacy，不作为 allowlist | `redirect_classify.go:45-46`；`gateway.go:746-754` | PASS |
| B/C 无 Policy/Snapshot、no-reauth/cleared | `redirect_classify.go:122-129`；`redirect_state.go:190-199` | PASS |
| B/C 不继承源策略 | `policy.go:217-225`；`registryprivate.go:202-212`；`gateway.go:701-710` | PASS |
| 链 holder 跨跳 | `redirect_state.go:211-264` | PASS |
| SNI 按跳 | `sni.go:24-37` | PASS |
| GW-02 语义不变 | `gateway.go:761-788` | PASS |
| D3 不含敏感字段 | `gateway.go:773-786`；`d3...test.go:95-99` | PASS |

---

## 4. 独立复跑记录

```
go version go1.27.3 linux/amd64
go test ./internal/gateway -run 'Test(ClassifyEndpointOrigin|ClassifyRedirectTarget|OfficialLegacyCDNChain|RedirectChainHolder|GW02|R01_|R02_|D3)' -count=1 -v
  === RUN 计数：16；全部 PASS（含 disabled/retired 子测试）
go test ./internal/gateway -run 'Test(RecheckRedirectPolicy|ApplyRedirectPolicy|OpenUpstreamCDN|RedirectCDN|C1OfficialCarriers|C1CandidateCarriers|InitialOfficialSnapshot|RedirectHopState)' -count=1
  ok  github.com/zggnh12345/mirror-lens/internal/gateway
go test ./internal/store -run TestClassifyEndpointOrigin -count=1
  ok
go test ./internal/v2auth -count=1
  ok
```

未运行 `-race` 全量（耗时），但归档 `c2-gate.log` 的 `go test -race ./... -count=1` 为 `EXIT: 0`，且本复核的并发相关代码（`redirectChain` mutex、clone）已通过读代码核对；本报告不把“日志 PASS”冒充为“本会话重跑 race”。

---

## 5. 结论与建议

- **verdict：CHANGES_REQUIRED**
- **P0=0，P1=0，P2=4**
- 没有发现可直接利用的 P0/P1：候选跨 Origin 仍拒绝；B/C 无认证且不继承源策略；O/A 写回与代次校验正确；无 C3 越界。
- 但 SEC-C2-01 是 O 分支对 `RedirectPolicy` 决策的再次丢弃（与 R-03 同类契约问题，且是相对父提交的防御性回归）；SEC-C2-02/03 使“B/C 401 不取 Token”和 D3 观测字段两个验收点缺少直接测试证据。修复成本低（数行 + 2 个测试），建议修复后再关闭 C2 范围。
- **R-03：拆分**
  - R-03a（C2 范围）→ 修复 P2 后可 `CLOSED`；
  - R-03b（候选跨 Origin allowlist 可达性）→ 归 `R-06`/C3，保持 `OPEN_G2`；
  - 在拆分记录落盘前，`R-03` 保持 `FIXED_PENDING_REVIEW`。

## 6. 限制

- 本复核未重复执行全量 `-race`（耗时），race 结论仅引用归档 `c2-gate.log`；本会话独立执行了具名/包级非 race 测试。
- 本复核未启动真实 Registry/CDN 网络环境；B→O 的 Header 行为基于 Go 标准库重定向语义与现有测试夹具推导。
- 未审查 C1 已关闭项与 C3 未实现项的实现细节，仅在 C2 边界内引用其契约。
