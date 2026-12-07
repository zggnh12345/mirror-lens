# D4-A 独立顾问报告：RedirectHopState 的实施范围与批次建议

- 仓库：`/opt/data/cache/scratch/3.5.27-impl`
- 分支：`feat/3.5.28-g2`；HEAD：`e2bb9ed`；代码快照：`f67fbe6`
- 方式：只读静态核验；未修改代码、测试、Schema 或配置；未运行 `go test`。
- 输入：`REDIRECT-RULING.md`、`REVIEW-G3C-B.md`、冻结任务书 R0.28 §5.7.2、`internal/gateway` 与 `internal/v2auth` 现码。
- 约束：本报告不裁决 D1/D2/D3/D4，不改变冻结语义，不扩大 G2 授权；未引用其他顾问报告的结论。
- 结论性质：建议（advisory），最终由所有者 DEC 决定。

---

## 1. 结论摘要

1. **R-03、R-07、R-13 不是三个可独立交付的缺口，而是共用同一套逐跳状态载体的耦合集合。** `RegistryRequestIdentity`（R-07）提供不可变身份与 allowlist 键；`initialOfficialSnapshot`（R-13）由该身份承载并可被 O 类恢复；逐跳分类（R-03）消费两者并把目标快照、清除标记、no-reauth 写回当前跳。缺少任一环，其余两项只能“结构上存在、验收上不可观察”。
2. **不建议把“最小 initialOfficialSnapshot + 逐跳分类”作为两个可独立发布的终态子批次。** 现存 `v2auth.WithPolicy`/`WithNoReauth` 无法表达“显式清除策略”（B/C 的 `Policy=nil, Cleared=true`），也无法表达 B/C→O 时把单向 no-reauth 清回 `false`；分类结果没有合法载体，`S-32/S-38/S-40/S-43/S-44` 无法通过，且会留下跨跳 no-reauth 丢失的缝隙。
3. **建议采用完整 `RedirectHopState` 语义**，但在同一 DEC/PR 内分成两个**不可独立发布的递交段**：
   - 段 1：状态载体 + 不可变身份 + 初始官方快照 + hop-aware 读者迁移（RoundTrip/SNI/凭据门禁），尽量保持现有 allow/deny 行为；
   - 段 2：O/A/disabled/retired/B/C/Unknown 分类 + allowlist 策略 + A 快照绑定，产生行为变更。
   - 两段必须一起评审、一起回滚；段 2 受 D1（allowlist）与 D3（候选 A 跨 Origin）阻塞。
4. **若所有者要求“两个可独立上线、可独立回滚的子批次”，唯一相对可行的分界线是“载体/身份/快照/读者（行为保持）→分类/allowlist（行为变更）”，而不是题述的“最小快照→分类”。** 这条路线仍不是小改动：段 1 就要触碰 7 个生产 `withRegistryPolicy` 调用点、2 个生产 `AuthorizeCredential`、SNI 与 RoundTrip，并迁移大量测试；只是把“行为变更”隔离到段 2。
5. **D4 当前仍应保持 BLOCKED。** 在 D1/D3/D4 未裁决前实施分类，只有两种结果：保留现有官方跨 Origin 放行（违背 R-03/R-06），或空 allowlist fail-closed 导致 GHCR/Docker Hub 大层 302 全部 503（RULING D1 已指出的生产后果）。

---

## 2. 当前代码事实（只读核验）

### 2.1 重定向裁决现状

- `applyRedirectPolicy` 是 Registry 重定向唯一入口：`internal/gateway/gateway.go:694`。
- 每跳只读取当前请求 Context 里的 `PolicySnapshot`：`gateway.go:701`。
- 官方 `SourceID==0` 分支只按 `sameOrigin` 二分 `RedirectRegistry`/`RedirectCDN`，做完 URL/方法/HTTPS 检查后直接 `return nil`：`gateway.go:716-736`。没有 allowlist、没有逐跳分类、没有目标快照解析。
- 候选 `SourceID>0` 分支只允许同 Origin：`gateway.go:738-743`；同 Origin 时调用 `recheckRedirectPolicy`：`gateway.go:747`。
- `recheckRedirectPolicy` 解析目标快照后只做字段比较，比较通过即 `return nil`，**解析出的 `np` 被丢弃**：`gateway.go:778-788`。下一跳仍使用首次进入时的 `p`。
- 官方重解析块 `gateway.go:790-802` 在生产不可达：唯一调用点 `gateway.go:747` 位于 `SourceID>0` 分支，而 `recheckRedirectPolicy` 在 `:772-788` 已对 `SourceID>0` 返回。
- `CheckRedirect` 仅在 Registry 请求上调用 `applyRedirectPolicy`：`gateway.go:300-308`。
- 身份在 `withRegistryPolicy` 末尾由当前 Host 临时构造，并只写 `WithIdentity(WithPolicy(ctx,p),id)`：`gateway.go:894-906`。没有 `RegistryRequestIdentity`；官方快照由 `OfficialPolicy.Resolve` 构造时连 `SourceOrigin` 都留空（`internal/v2auth/policy.go:80-87`），没有可恢复的完整初始 Origin。
- no-reauth 是单向 Context 标记：`internal/v2auth/hop.go:5-14`；`RoundTrip` 在策略读取之前短路：`internal/gateway/registryprivate.go:202-208`（顺序本身正确）。
- SNI 拨号器在拨号时读 `v2auth.PolicyFromContext`：`internal/gateway/sni.go:35`；由 `gateway.New` 安装：`gateway.go:265-266`。
- 凭据 stale 重解析在 `authSnapshot` 内用 Node 级 `resolver.Resolve`，并用 `ctx2 := v2auth.WithPolicy(ctx, p2)` 回填：`registryprivate.go:367-403`（`:380`、`:389`）。凭据 target 绑定仅比较 `targetHost` 与 `policy.LogicalHost`：`registryprivate.go:406-417`（`:415`）。

### 2.2 冻结验收要求的完整形状

- `RegistryRequestIdentity` 字段私有，含 `sourceID`、规范化 `logicalHost`、`officialOrigin`，并提供 `Valid()` 与构造器：任务书 `:1473-1485`。
- 身份与逐跳策略分轴：`identityHost` 用于 allowlist/审计/Claim；`policyHost` 用于 Realm/凭据；`PolicySnapshot.CredentialTargetHost` 独立保存：任务书 `:1464-1467`、`:1487-1501`。
- `initialOfficialSnapshot` 与身份同级存放于不可变入口 Context，独立 context key，不被 A/B/C 覆盖：任务书 `:1495`。
- `RedirectHopState` 含 `Stage/Hop/Class/NoReauth/Policy/Cleared/Snapshot`，`WithHopState` 唯一写入口：任务书 `:1671-1687`。
- 初始请求 `Stage=Initial/Hop=0/Class=Unknown/NoReauth=false/Policy=&p/Cleared=false/Snapshot=&p`：任务书 `:1688`。
- A/B/C/O 的写回形状：A `Policy=&targetSnapshot`；B/C `Policy=nil/Cleared=true/NoReauth=true/Snapshot=nil`；O `Policy=&initialOfficialSnapshot/NoReauth=false`：任务书 `:1689-1693`。
- `RoundTrip` 顺序：Registry 标记 → 校验 hop state → no-reauth 短路 → hop-aware `PolicyFromContext` → 认证：任务书 `:1641-1653`、`:1694-1699`。
- 分类顺序 O→A→disabled→retired→B→C→Unknown：任务书 `:1505-1515`；O 仅 `SourceID=0` 且完整 Origin 精确匹配 `OfficialOrigin()`：`:1599-1605`；A 绑定目标快照且不得沿用旧策略：`:1607-1612`。
- 逐跳独立分类与 5 跳累计：任务书 `:1714-1726`。

### 2.3 现存缺口与台账状态

- R-03/R-07/R-13 均 `OPEN_G2`：`docs/evidence/3.5.28/g2/G2-FINDINGS-MATRIX.md:62,66,67`。
- G3C-B 已确认：官方无 allowlist、逐跳分类/写回缺失、无不可变身份/初始快照：`REVIEW-G3C-B.md:17-19`、`:57-116`、`:186-196`。
- RULING 明确 D4 完整 hop state 属高风险切片，需要单独 DEC 或明确纳入范围：`REDIRECT-RULING.md:14`；D1/D3 未决：`:11`、`:13`。

---

## 3. R-03 / R-07 / R-13 的依赖关系

```text
                 +--------------------------------------+
                 | 不可变入口 Context（包私有 key）      |
                 |  RegistryRequestIdentity (R-07)       |
                 |    - sourceID                         |
                 |    - logicalHost = identityHost       |
                 |    - officialOrigin (仅 official)     |
                 |  initialOfficialSnapshot (R-13)       |
                 +------------------+-------------------+
                                    |
                                    | 只读
                                    v
   to / from / 当前跳 ------> ClassifyRedirectTarget (R-03)
                                    |
             +----------------------+----------------------+
             |                      |                      |
             v                      v                      v
        O: initial snapshot    A: ResolveTarget(to)    B/C: nil + cleared
        NoReauth=false         NoReauth=false          NoReauth=true
             |                      |                      |
             +----------------------+----------------------+
                                    |
                                    v
                    RedirectHopState (Stage/Hop/Class/Policy/
                                    Cleared/NoReauth/Snapshot)
                                    |
                +-------------------+-------------------+
                |                   |                   |
                v                   v                   v
          RoundTrip             SNI dialer          authSnapshot/
       (no-reauth/policy)     (TLSServerName)       credential target
```

### 3.1 依赖方向

| 关系 | 内容 | 证据 |
|---|---|---|
| R-07 → R-13 | 初始官方快照必须挂在不可变身份同级的入口 Context；没有稳定身份就没有合法的快照归属，也无法阻止候选路径保存该快照。 | 任务书 `:1495`、`:1497`；现码无身份，`gateway.go:896-906` |
| R-07 → R-03 | 分类器显式接收 `RegistryRequestIdentity`；O 比较 `OfficialOrigin()`，B/C allowlist 用 `LogicalHost()`；不得用 `from/to/当前 Host` 推导身份。 | 任务书 `:1591-1595`、`:1501`、`:1505-1515` |
| R-13 → R-03 | O 类绑定并恢复 `initialOfficialSnapshot`；B/C→O 必须恢复该快照并清 no-reauth；没有 R-13，O 无可恢复对象。 | 任务书 `:1603-1604`、`:1692` |
| R-03 → R-07/R-13 | 身份不变量、allowlist 键隔离、O 恢复、A 目标快照只能通过逐跳分类与写回被运行时观察到；没有 R-03，R-07/R-13 只能停留在结构声明，`S-39/S-40/S-41` 无法执行。 | 任务书 `:2368-2371`；G3C-B `:98-116` |
| R-03 → store 生命周期 | disabled 与 retired 必须可区分；当前 `ResolveTarget` 对有策略但 disabled/退役的目标都只返回 no-rows → `ErrPolicyMissing`。 | `internal/store/policy.go:137-146`；`:78-80` |

**判定：三者构成闭环依赖，不能把“最小初始快照”作为 R-13 的完成态、把“逐跳分类”作为 R-03 的完成态而跳过状态载体。** 分类结果必须写回“下一跳可见”的载体；否则 `gateway.go:778-788` 的“解析后丢弃”只是换一种形式重演。

### 3.2 与 D1/D3 的交叉依赖

- **D1**：R-03 的 B/C 类需要 allowlist；RULING 明确现有 `redirect-trust-allowlist.md` 没有可放行真实条目（`REDIRECT-RULING.md:11`）。分类一旦启用而表为空，官方跨 Origin 的 CDN 302 将 fail-closed，直接造成 GHCR/Docker Hub 大层 503。**D4 段 2 不能先于 D1 裁决上线。**
- **D3**：R-03 的 A 类要求“同 Node 其他 enabled Endpoint 可达”；GW-02 冻结规则是候选跨 Origin 一律拒绝（`REDIRECT-RULING.md:13`；现码 `gateway.go:740-743`）。**分类器语义在 D3 裁决前无法定稿。**

---

## 4. 完整 RedirectHopState 的范围拆解

| 组成 | 必须改动 | 现码锚点 | 风险 |
|---|---|---|---|
| 1. 不可变身份 | 新增 `RegistryRequestIdentity`；`withRegistryPolicy` 接收 `policyHost` 与 `identityHost`；签名/调用点全改 | `gateway.go:810-907`；7 个生产调用点 | 高：漏改即 fail-closed 或身份漂移 |
| 2. 初始官方快照 | `SourceID=0` 入口保存不可变快照；从 `plan.LogicalUpstream` 推导完整 `officialOrigin` | `gateway.go:830-854`；`policy.go:23-46` | 中高：`plan.Upstream` 会被改写，取错来源即错 Origin |
| 3. 逐跳分类 | O/A/disabled/retired/B/C/Unknown；A 用 `ResolveTarget(to)`；disabled/retired 需 store 生命周期查询 | `gateway.go:694-803`；`store/policy.go:119-181`；`store/endpoints.go:115-145` | 高：D1/D3 未决；disabled/retired 现无接口 |
| 4. snapshot 写回 | 用分类返回的快照替换下一跳策略；不得 compare-then-discard | `gateway.go:778-788`；`:790-802` | 高：写错导致沿用旧 Realm/凭据 |
| 5. SNI/凭据重取 | SNI 改读 hop-aware policy；`authSnapshot` 改显式 `AuthorizeCredentialWithPolicy`，删除 `ctx2`；`CredentialTargetHost` 全构造器赋值 | `sni.go:35`；`registryprivate.go:367-417`；`policy.go:23-46` | 高：读者先切/写者未切 → 全量 503；写者先切/读者未切 → 错 SNI/错 Host 凭据 |
| 6. 多调用点 | 7 个生产 `withRegistryPolicy`、2 个生产 `AuthorizeCredential`，以及 16 个测试 `withRegistryPolicy`、9 个测试 `AuthorizeCredential`、23 处 `WithPolicy` 夹具 | `parallel.go:1001`、`registry.go:462`、`stream.go:349/1097`、`watch.go:465`、`gateway.go:1701`、`registryprivate.go:599` | 高：任何遗漏都表现为认证 503 或测试大面积失败 |

生产调用点核对（只读 grep）：`gateway.go:1701`、`registry.go:462`、`parallel.go:1001`、`stream.go:349`、`stream.go:1097`、`watch.go:465`、`registryprivate.go:599`，共 7 个。测试调用点实测 16 个（`registryauth_test.go` 11 个 + `gw01_policy_target_test.go` 5 个）；冻结任务书按 11 个登记（`:2422` 结论），当前快照已多出 5 个，迁移清单需按实测更新。

---

## 5. 身份不可变要求

1. **建立时点**：第一次进入 Registry 数据面，由 `withRegistryPolicy` 建立；顺序必须是 `WithRegistry` → `WithIdentity` → `WithHopState(Initial)`，且初始快照写独立 key：任务书 `:1488`、`:1688`。不能由 `CheckRedirect` 建立，也不能把“缺少重定向标记”当成非法初始请求。
2. **来源唯一**：官方 `officialOrigin` 只能从 `plan.LogicalUpstream` 推导完整 `scheme://host:port`；不得用 `plan.Upstream`（`stream.go` 会改写为供数镜像）、逐跳 `target`、`plan.LogicalHost` 或请求头：任务书 `:1487`。`VerifyCredential` 必须同时设置 `Upstream` 与 `LogicalUpstream`：`:1496`。
3. **跨跳只读**：分类器、allowlist、日志、审计只读 `SourceID()`/`LogicalHost()`/`OfficialOrigin()`；不得用 `from.Host`、`to.Host`、`r.URL.Host` 选择 allowlist：任务书 `:1498`、`:1501`。
4. **两轴不合并**：official 身份与 `RegistryRequestIdentity` 共用 `registryhost.Normalize(identityHost)`；candidate `NewCandidateIdentity` 只用逐跳 `policyHost`；`PolicySnapshot.LogicalHost` 与 `CredentialTargetHost` 保留实际 policy Host：任务书 `:1487-1490`。
5. **Go 重定向 Context 事实**：`net/http` 每个重定向请求的 `ctx` 都取自 `reqs[0]` 初始请求（`GOROOT/src/net/http/client.go:676`、`:683-684`），不是上一跳请求。这使“初始 Context 作为身份/快照种子”天然稳定，也意味着**不能依赖上一跳 Context 传递身份或 hop 状态**；每跳必须用 `via` 计算 Hop 并重新分类。任务书 `:1701` 已冻结此口径。
6. **失败关闭**：零值、负 `sourceID`、空/非法 `logicalHost`、official 缺 `officialOrigin`、candidate 携带 `officialOrigin` 均拒绝：任务书 `:1494`、`:1503`。`WithHopState` 本身不得清除 `WithRegistry`：`:1488`。

**结论**：身份不可变是分类正确性的前提，不是可选的“字段补充”。如果先做“逐跳分类”而身份仍由当前 Host 临时构造（现状 `gateway.go:896-906`），分类键会随跳漂移，O 也无法精确匹配初始 Origin。

---

## 6. B/C → O 恢复语义

- **触发条件**：仅 `SourceID=0`，且 `to` 的完整 Origin（scheme/Host/有效端口）精确等于不可变 `OfficialOrigin()`；不得只比 Host，不得走 Node Endpoint 解析，不得把官方 Host 当候选 A：任务书 `:1599-1603`、`:1509`。
- **写入形状**：`Stage=Redirect`、`Hop=len(via)`、`Class=RedirectTargetOfficial`、`NoReauth=false`、`Policy=&initialOfficialSnapshot`、`Cleared=false`、`Snapshot=&initialOfficialSnapshot`：任务书 `:1604`、`:1692`。
- **必须清除 B/C 的匿名状态**：B/C 的 `Cleared=true/Policy=nil` 不得被继承；O 必须恢复策略并允许后续按初始 Realm 重新认证。
- **现码障碍**：`WithNoReauth` 是单向布尔 Context 值（`hop.go:8-14`），没有“清除”API；虽然 Go 下一跳 Context 回到初始请求（`client.go:676`）会自然丢失 no-reauth，但这是实现巧合，不是可验收契约。完整 `RedirectHopState` 用整体替换写入 `NoReauth=false`，才能显式满足 S-40。
- **错误做法**：在 B/C 跳保留 `Policy=nil` 后靠“下一跳重新读初始 Context”恢复；或复用旧 `v2auth.WithPolicy` 写回 O 快照。前者无法在 RoundTrip 层证明 `Cleared` 已被覆盖，后者会与逐跳状态形成第二套写入源，违反唯一写入口。

---

## 7. no-reauth 语义

1. **执行顺序**：`IsRegistryRequest` → 校验 `RedirectHopState` → no-reauth 短路 → hop-aware `PolicyFromContext` → 认证流程：任务书 `:1641-1653`。现码 `registryprivate.go:202-208` 已做到“no-reauth 在 policy 之前”，但缺少 hop state 校验。
2. **no-reauth 跳禁止**：不得调用 `authSnapshot()`、不得取/刷新 Token、不得 `directBasic()`、不得补发 Basic/Bearer/Token、不得因 401/403 或 Challenge 重试；直接返回匿名 401/403：任务书 `:1647-1650`。
3. **逐跳有效**：B/C→B/C 必须每跳重新分类并重新写 `NoReauth=true/Policy=nil/Cleared=true/Snapshot=nil`：任务书 `:1693`。不能依赖上一跳标记持久化。
4. **现码的具体缝隙**：官方 CDN 跳的类别由 `sameOrigin` 决定（`gateway.go:714-723`）。若 CDN Host 再 302 到自身（同 Origin），会被判为 `RedirectRegistry`，从而**不打 no-reauth、不删 Cookie**。G3-B P2-5 已指出“B/C→B/C 同 Origin 跳会丢失标记并重新进入 Registry 认证路径”（`REVIEW-G3-B.md:59`）；本报告据 `gateway.go:714-723` 进一步指出根因是类别由 `sameOrigin` 二分而非目标类别。完整分类按“目标类别”而非 `sameOrigin` 决定 B/C，可修复。
5. **B/C→O**：必须把 no-reauth 明确写回 `false`；不得保留匿名状态：任务书 `:1604`。

---

## 8. SNI / 凭据重取 / 多调用点影响

### 8.1 SNI

- 现码 `installSNIDialer` 在 TLS 握手时读 `v2auth.PolicyFromContext(ctx)` 的 `TLSServerName`：`sni.go:35-38`。
- 若引入 `RedirectHopState` 但 SNI 仍读旧 `v2auth.WithPolicy`，则：
  - A 类目标 Endpoint 的显式 SNI 不会生效（沿用初始官方快照的 SNI 或空值），可能握手到错误虚拟主机或失败；
  - O 类恢复初始快照时，SNI 来源不一致；
  - B/C 的 `Policy=nil` 需要回退 URL Host，旧读取器可能仍拿到祖先策略。
- **要求**：SNI 与 `RoundTrip` 必须使用同一个 hop-aware `PolicyFromContext`，且与写入口同批切换。SNI 是独立的“读者调用点”，不能漏。

### 8.2 凭据重取

- `authSnapshot` 当前在 stale 时走 Node 级 `resolver.Resolve(ctx, policy.SourceID, policy.LogicalHost)`：`registryprivate.go:380`。对 official 路径可接受，但未来不能让候选路径复用它切换 Endpoint（任务书 `:1439`）。
- `ctx2 := v2auth.WithPolicy(ctx, p2)`：`registryprivate.go:389` 是旧逐跳写入方式；完整方案要求删除，改用 `AuthorizeCredentialWithPolicy(ctx, p2, snap2)` 的显式策略参数，且该路径不得改变 `Stage/Hop/Class/NoReauth/Snapshot`：任务书 `:1695-1696`。
- `AuthorizeCredential` 内部仍读 `v2auth.PolicyFromContext`：`identity.go:118`。一旦逐跳状态改用新 key，旧函数会读不到策略；因此必须迁移 2 个生产调用点（`registryprivate.go:372`、`:397`）与 9 个测试调用点，并最终删除旧函数：任务书 `:1695`。
- 凭据 target 绑定必须使用 `CredentialTargetHost` 与 `CredentialHostKey`，不能只比较 `targetHost == policy.LogicalHost`（现状 `registryprivate.go:415`）；否则跨 Registry 副本/别名场景会错配或误拒：任务书 `:1490-1492`。

### 8.3 多调用点

- 7 个生产 `withRegistryPolicy` 必须全部改为显式双 Host + 初始状态；`openUpstreamAs` 必须把 `identityHost` 传给身份/Claim、`policyHost` 传给策略：任务书 `:1487-1489`；现码 `gateway.go:1701` 只传 `policyHost`，`gateway.go:1744` 的 `beginUnifiedAttemptAs` 才用 `identityHost`。
- 任一点漏写 `WithHopState`，在读者切换后会返回 `auth_policy_missing` 503；这是“安全但不可用”的失败模式，生产影响等同中断。
- 分类器除 gateway 外还需要 store 生命周期能力：当前 `ResolveTarget` 只返回 enabled/非退役行（`store/policy.go:137-146`），disabled 与 retired 都表现为无行。需要扩 `RedirectTargetResolver` 或增加基于 `ListEndpoints`（返回全量行，含 disabled/退役标记，`store/endpoints.go:115-145`）的查询。**这是“逐跳分类”并非纯 gateway 改动的额外依赖。**

---

## 9. 测试影响

### 9.1 现有测试会被契约迁移打破

- `g2_redirect_test.go` 用 `v2auth.WithPolicy` 注入策略：`:41`、`:84`、`:111`、`:115`；`TestR01` 明确断言官方跨 Origin `https://cdn.example` 放行（`:81-99`），在 D1 allowlist 语义下必须改为“未命中 allowlist 即拒绝”。
- `redirect_policy_test.go` 的 `redirectContext` 与多处 `WithPolicy`：`:41`、`:129`、`:148`、`:163`、`:227`；`TestRecheckRedirectPolicy*`（`:57-122`）固化的是“比较后返回”的旧语义，完整方案要求“返回并写回目标快照”，这些断言需重写或删除。
- `privateauth_test.go:432/581/700`、`registryauth_test.go`、`tokencache_reuse_test.go:37/86` 等仍用旧 `WithPolicy`/`WithRegistry` 组合。
- 实测：测试中 `withRegistryPolicy(...)` 16 处（`registryauth_test.go` 11 + `gw01_policy_target_test.go` 5）；`AuthorizeCredential(...)` 9 处（`identity_test.go`）；`WithPolicy` 相关夹具 23 处。冻结任务书按 11+9 登记（`:2376-2422`），当前快照多出 5 个 `withRegistryPolicy` 测试点，迁移清单需按实测修订。

### 9.2 必须新增/执行的验收

- `S-32a`：Initial 状态被 `RoundTrip` 接受（`Stage=Initial/Hop=0/Class=Unknown/Policy & Snapshot != nil`）。
- `S-32b`：A/B/C/O 缺标记或 Snapshot 类型错误必须 fail closed。
- `S-32c`：状态自身不一致（Initial+Hop>0、Redirect+Hop=0、Class 越界/Unknown、A/O 缺 Policy/Snapshot、B/C 携带 Policy/Snapshot 或未设 no-reauth）必须 fail closed；不得要求 RoundTrip 从 URL 反推。
- `S-33`：Registry 5 跳、Token 3 跳、Gateway 非 Registry 5 跳、Probe 7 跳、Pin 4 跳及外层 10 跳保护分别验证。
- `S-37/S-38`：身份零值/非法值、分类枚举零值/越界值拒绝。
- `S-40`：O 与 B/C→O 恢复初始快照并清 no-reauth。
- `S-41`：跨 Registry 副本 `policyHost`/`identityHost` 分轴。
- `S-42`：`VerifyCredential(target=nil)` 的官方 Origin/初始快照。
- `S-43`：`AuthorizeCredentialWithPolicy` 显式策略门禁。
- `S-44`：`WithHopState` 不清除 `WithRegistry` 标记。
- 具名用例（G3C-B 建议）：`TestOfficialCrossOriginRedirectRequiresAllowlist`、`TestOfficialRedirectRestoresInitialSnapshot`、`TestRegistryRequestIdentityInvariants`、`TestClassifyCandidateDisabledAndRetiredDistinct`、`TestRedirectPolicyWritesResolvedSnapshotForNextHop`、`TestApplyRedirectPolicyMissingIdentityFailsClosed`、`TestRedirectAllowlistUsesStableIdentityKey`。

**结论**：测试改动量与生产改动量同量级；不存在“只改分类器、不动测试”的低风险子批次。

---

## 10. 回滚与迁移影响

### 10.1 迁移

- **无 DB Schema 变更、无数据迁移**：身份、快照、hop state 都在请求 Context；allowlist 是代码数据源（若按 D1 实现）。这一点降低了数据风险。
- **有代码契约迁移**：`withRegistryPolicy` 签名（双 Host + 初始状态）、`PolicySnapshot` 新增 `CredentialTargetHost`（4 个构造器：`OfficialPolicy.Resolve` `policy.go:80-87`；`StorePolicy.Resolve` `:100-114`；`ResolveTarget` `:166-180`；`resolveOfficial` `:194-213`）、`AuthorizeCredentialWithPolicy` 迁移（2 生产 + 9 测试）、7 生产调用点、16 测试调用点、SNI/RoundTrip 读者。
- **迁移顺序**：必须“先写者与读者同批切换”，不能先合并“只加字段/类型”的 PR 再等下一批；因为 `RoundTrip` 一旦要求 Redirect 状态，旧 `applyRedirectPolicy` 不会写，所有 Registry 重定向立即 503。

### 10.2 回滚

- **无运行时开关**：当前没有 `RedirectHopState` 的功能开关，也没有 §5.9 的配置代际/原子切换模型。回滚只能 revert 整个代码批次。
- **部分回滚不安全**：
  - 只回滚分类器、保留 hop-aware 读者 → 重定向状态仍由旧逻辑写入，可能缺少 B/C 清除语义；
  - 只回滚读者、保留分类器 → 分类结果无法传递，或旧读者继续用祖先策略，no-reauth 失去保证；
  - 只回滚 allowlist、保留分类 → 空表 fail-closed，生产 503。
- **建议**：完整单批或“同一 PR 内两段、一次合并”，回滚单位与合并单位一致；不要制造两个独立可回滚的中间态。
- **生产行为**：段 2 上线前必须已有 D1 的真实 allowlist 证据，否则 GHCR/Docker Hub 大层 302 全部 503；这是发布门禁，不是代码回滚能补救的。

---

## 11. 方案对比

### 方案 A：完整 RedirectHopState，单个原子批次

- **内容**：第 4 节 1-6 全部一次完成；分类、身份、快照、no-reauth、SNI/凭据读者、7+2 调用点、测试迁移一次性切换。
- **优点**：
  - 语义完整，唯一能同时满足 R-03/R-07/R-13 与 S-32/S-38/S-40/S-43/S-44 的形态；
  - 回滚单位清晰（整批 revert），不存在“半套状态”中间态；
  - 与冻结任务书的唯一写入口、单一状态载体一致。
- **缺点**：
  - 审查面最大；D1/D3 任一未决就无法定稿；
  - 任何遗漏都是生产 503 或安全回归；
  - 不符合 RULING 对 D4“高风险切片”需要单独 DEC 的谨慎口径。

### 方案 B：两段递交，但同一原子交付（建议）

- **段 1（载体/身份/快照/读者，行为保持）**：
  - 新增 `RedirectHopState`/`RegistryRequestIdentity`/`initialOfficialSnapshot`；
  - 迁移 `withRegistryPolicy` 7 点与 `AuthorizeCredentialWithPolicy` 2 点；
  - `RoundTrip` 校验状态、no-reauth 先于 policy；SNI 改 hop-aware；
  - 分类暂时用“行为保持的粗映射”（official 同 Origin→O；official 跨 Origin→B 但不启用 allowlist；candidate 同 Origin→A 并写回目标快照；candidate 跨 Origin 继续拒绝）；
  - 现有 allow/deny 结果尽量不变，`TestR01` 仍可暂时通过。
- **段 2（分类策略，行为变更）**：
  - O/A/disabled/retired/B/C/Unknown 完整分类；
  - allowlist 空表 fail-closed（D1）；A 跨 Origin 语义（D3）；
  - disabled/retired 区分与 store 查询；
  - `TestR01` 反转为 deny。
- **优点**：把“状态迁移风险”和“策略变更风险”分开评审；段 1 可独立验证 S-32/S-43/S-44；段 2 范围小且直接对应 D1/D3。
- **缺点**：段 1 本身仍很大（7+2 调用点、SNI、RoundTrip、16+9 测试），不是“最小”；两段仍须一起合并/回滚，不能独立发布，否则出现中间态。

### 方案 C：题述“最小 initialOfficialSnapshot + 逐跳分类”两个可发布子批次

- **内容**：不引入完整 hop state/`Cleared` 语义；在现有 `v2auth.WithPolicy`/`WithNoReauth` 上先加初始快照，再加分类与写回。
- **优点**：代码面看似较小；可先交付 O 恢复/A 绑定；不必迁移 `AuthorizeCredential` 与 RoundTrip 状态校验。
- **缺点（阻断性）**：
  - 无法表达 B/C 的 `Policy=nil/Cleared=true`；`RoundTrip` 仍会从 Context 读祖先策略，B/C 的“显式屏蔽”不成立；
  - `WithNoReauth` 单向，无法显式 `NoReauth=false` 完成 B/C→O；只能依赖 Go 下一跳回到初始 Context 的巧合；
  - 无状态校验，`S-32b/S-32c/S-38` 无法通过；`S-43/S-44` 也无法按冻结口径验收；
  - `authSnapshot` 的 `ctx2` 仍是第二套策略写入，未来候选 stale 重取会走 Node 级切换；
  - 结论：只能作为过渡提交，不能作为 R-03/R-07/R-13 的关闭形态；采用它等于要求所有者另行缩减冻结验收范围。

### 方案对比表

| 维度 | A 完整单批 | B 两段原子交付（建议） | C 最小快照+分类 |
|---|---|---|---|
| 满足冻结 S-32/S-38/S-40/S-43/S-44 | 是 | 段 2 完成后是 | 否 |
| R-03/R-07/R-13 可关闭 | 是 | 段 2 完成后是 | 否（R-03/R-13 验收缺口） |
| 回滚单位 | 整批 | 整批（两段同合并） | 可分但中间态不安全 |
| 生产行为风险 | 高，集中 | 分段隔离，段 2 受 D1/D3 | 中，但语义不完整 |
| 是否需新 DEC 缩减范围 | 否 | 否（仍按冻结语义） | 是 |
| 与 D1/D3 的关系 | 必须先裁决 | 段 2 前裁决 | 仍受 D1/D3 影响 |

---

## 12. 风险清单

| # | 风险 | 级别 | 证据 | 缓解 |
|---|---|---|---|---|
| 1 | 读者/写者分批切换导致全量 Registry 认证 503 | 高 | `RoundTrip` 要求状态（任务书 `:1694`）；现 `applyRedirectPolicy` 不写状态（`gateway.go:716-747`） | 同一原子交付；先写后读或双读窗口仅限同 PR，不单独发布 |
| 2 | B/C 同 Origin 被误判 Registry，丢 no-reauth/Cookie 清理 | 高 | `gateway.go:714-723`；`REVIEW-G3-B.md:59` | 按目标类别而非 `sameOrigin` 分类；补 B/C→B/C 测试 |
| 3 | B/C→O 无法清除单向 no-reauth | 中高 | `hop.go:8-14`；任务书 `:1604` | 用 `RedirectHopState` 整体替换写 `NoReauth=false` |
| 4 | SNI 读取旧策略，A 类目标 SNI 错误 | 中 | `sni.go:35` | SNI 与 RoundTrip 同批改用 hop-aware policy |
| 5 | 凭据 stale 重取切 Endpoint / `ctx2` 残留 | 高 | `registryprivate.go:380`、`:389`、`:397` | 显式 `AuthorizeCredentialWithPolicy`；保留身份与 target；删除 `ctx2` |
| 6 | 空 allowlist 导致 GHCR/Docker Hub 大层 302 全部 503 | 高 | `REDIRECT-RULING.md:11`；`REVIEW-G3C-B.md:57-76` | 段 2 前完成 D1 真实链路取证；否则不启用分类 |
| 7 | 候选 A 跨 Origin 与 GW-02 冲突，分类器语义未定 | 阻断 | `REDIRECT-RULING.md:13`；`gateway.go:740-743` | 等 D3 裁决；未决前保持候选跨 Origin 拒绝 |
| 8 | disabled/retired 无法区分 | 中 | `store/policy.go:137-146`；`store/endpoints.go:115-145` | 扩分类器/store 查询；不得用 `ErrPolicyMissing` 冒充分类 |
| 9 | 测试迁移面大，旧断言掩盖新语义 | 中 | `g2_redirect_test.go:81-99`；`redirect_policy_test.go:57-122` | 按实测 16+9 清单迁移；`TestR01` 必须反转 |
| 10 | 范围蔓延到 §5.9 配置代际/热切换 | 中 | `gateway.go:181-183`、`:272`、`:297-298` | 明确 D4 只做 redirect hop state；不把代际模型塞入本批 |

---

## 13. 建议（供 DEC，不构成裁决）

1. **语义选择：完整 `RedirectHopState`。** R-03/R-07/R-13 共用身份、初始快照、逐跳状态三个对象；只做“最小快照 + 分类”会在 B/C 显式清策略、B/C→O 清 no-reauth、状态校验上留下无法验收的缺口。
2. **交付选择：两段递交、一次原子合并/回滚。** 段 1 = 载体/身份/初始快照/读者迁移（行为保持）；段 2 = 分类/allowlist/A 绑定（行为变更）。不要做两个可独立发布的中间态；若必须独立发布，只能采用“行为保持的载体段 → 策略段”，且要接受段 1 仍然很大。
3. **前置条件：**
   - D4：所有者明确将完整 hop state 纳入本批或另立 DEC；
   - D1：段 2 前必须有真实 allowlist 条目/证据；空表只能 fail-closed，不能上线分类；
   - D3：候选 A 跨 Origin 语义必须先裁决，否则分类器无法定稿；
   - D2（IDNA）与本切片无直接依赖，但分类器 Host 规范化必须复用冻结的严格管道。
4. **实现顺序（若获批）：**
   - 先落 `RegistryRequestIdentity` + `initialOfficialSnapshot` + `RedirectHopState` 类型与初始化；
   - 同批迁移 7 个 `withRegistryPolicy`、2 个 `AuthorizeCredential`、SNI、RoundTrip；
   - 再落分类器与 allowlist；`recheckRedirectPolicy` 改为返回/写回目标快照或删除；
   - 最后补 S-32/S-33/S-37/S-38/S-40/S-41/S-42/S-43/S-44 与具名测试。
5. **不建议**：在没有 D1/D3 裁决时先写分类器骨架并保持现有官方放行；那会把“待裁决”固化成第二套行为，增加回滚成本。

---

## 14. 代码引用索引

| 文件:行 | 事实 |
|---|---|
| `internal/gateway/gateway.go:694-736` | `applyRedirectPolicy` 官方分支：仅 `sameOrigin` 二分，无 allowlist/分类/快照解析，直接 `return nil` |
| `internal/gateway/gateway.go:738-747` | 候选源同 Origin 才调用 `recheckRedirectPolicy`；跨 Origin 拒绝 |
| `internal/gateway/gateway.go:753-803` | `recheckRedirectPolicy`；`:778` `ResolveTarget`；`:782-788` 只比较后丢弃；`:790-802` 官方死代码 |
| `internal/gateway/gateway.go:810-907` | `withRegistryPolicy`；`:894-906` 由当前 Host 构造身份并单次写 `WithPolicy` |
| `internal/gateway/gateway.go:300-308` | `CheckRedirect` 仅在 Registry 请求调用 `applyRedirectPolicy` |
| `internal/gateway/gateway.go:265-266` | 安装 SNI 拨号器 |
| `internal/gateway/gateway.go:1701`、`:1744` | `openUpstreamAs` 只把 `policyHost` 传给 `withRegistryPolicy`；`identityHost` 只用于 Claim |
| `internal/gateway/gateway.go:181-183`、`:272`、`:297-298` | 单一装配代次同时写 Guard/Transport，无独立 §5.9 代际 |
| `internal/gateway/sni.go:24-38` | SNI 在拨号时读 `v2auth.PolicyFromContext`，非 hop-aware |
| `internal/gateway/registryprivate.go:197-212` | RoundTrip 顺序：Registry → no-reauth → Policy；缺 hop state 校验 |
| `internal/gateway/registryprivate.go:367-403` | `authSnapshot`；`:380` Node 级 `Resolve`；`:389` `ctx2` 旧策略回填；`:397` 旧门禁 |
| `internal/gateway/registryprivate.go:406-417` | `credential` 仅按 `targetHost` 与 `LogicalHost` 绑定 |
| `internal/v2auth/policy.go:23-46` | `PolicySnapshot` 无 `CredentialTargetHost`/初始 Origin |
| `internal/v2auth/policy.go:202-210` | `WithPolicy`/`PolicyFromContext` 旧单键语义 |
| `internal/v2auth/identity.go:39-43`、`:47-65`、`:79-89` | 私有 `Identity` 与构造函数/Context |
| `internal/v2auth/identity.go:110-141` | `AuthorizeCredential` 内部读 Context 策略，无显式策略参数 |
| `internal/v2auth/hop.go:5-14` | no-reauth 单向布尔标记，无清除 API |
| `internal/store/policy.go:119-146` | `ResolveTarget` 仅 enabled/非退役行；disabled 与 retired 都退化为 no-rows |
| `internal/store/policy.go:100-114`、`:166-180`、`:194-213` | 三个 `PolicySnapshot` 构造器，均无 `CredentialTargetHost` |
| `internal/store/endpoints.go:115-145` | `ListEndpoints` 返回全量 Endpoint（含 disabled/退役），可作为分类数据源 |
| `internal/store/endpoints.go:373-409` | `EndpointIdentity` 只查 enabled，不能区分 disabled/retired |
| `internal/gateway/g2_redirect_test.go:81-99` | `TestR01` 固化“官方跨 Origin 无 allowlist 也放行” |
| `internal/gateway/g2_redirect_test.go:61-79` | `TestGW02` 同 Origin 只比较 EndpointGen，未断言快照写回 |
| `internal/gateway/redirect_policy_test.go:57-122` | 旧 `recheck` 比较语义测试 |
| `GOROOT/src/net/http/client.go:676`、`:683-684` | 每个重定向请求 Context 来自 `reqs[0]` 初始请求，不是上一跳 |
| `docs/.../REDIRECT-RULING.md:11-14` | D1/D3/D4 均 BLOCKED；D4 需单独 DEC |
| `docs/.../REVIEW-G3C-B.md:17-19`、`:57-116`、`:186-196` | R-03/R-07/R-13 未实施的具体证据 |
| `docs/.../3.5.28-版本总任务书-R0.28.md:1464-1517` | 身份/初始快照/分类顺序冻结契约 |
| 同书 `:1599-1629` | O/A/B/C 语义与 B/C→O 恢复 |
| 同书 `:1637-1704` | no-reauth 顺序与 `RedirectHopState` 初始化/写回/读者校验 |
| 同书 `:1714-1726` | 每跳独立分类与 5 跳边界 |
| 同书 `:2368-2371` | S-40/S-41/S-42/S-43 验收 |

---

## 15. 证据限制

- 未运行 `go test`/`go vet`；未构造真实 302/CDN/TLS 链路。结论来自当前 HEAD 代码、冻结任务书与既有测试的静态核验。
- 未修改仓库；未切换分支；报告写入仓库外 `/opt/data/cache/scratch/redirect-decisions/d4-a/`。
- 生产调用点/测试调用点计数来自只读 grep；冻结任务书按 11+9 登记，当前实测 16+9，差异已注明，未据此改写任务书。
- 未引用 `REDIRECT-A.md`/`REDIRECT-B.md` 或其他顾问报告结论；G3C-B 仅作为独立复核证据引用。
- 本报告不构成对 D1/D2/D3/D4 的裁决，也不构成实施授权；R-03/R-07/R-13 仍为 `OPEN_G2`，关闭需独立复核。
