# Gateway Policy Resolve/ResolveTarget 调用图取证（3.5.28 G0）

- 代码基线：`a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8`
- HEAD：`d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`
- 任务书：`docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md`，Blob `f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb`
- 审查范围：`internal/gateway` 非测试代码中的全部 `Resolve(` / `ResolveTarget(` 调用点，以及 Registry Redirect 策略复核路径；对照任务书 §5.7.1（`:1401-1428`）、§5.7.2（`:1486-1513`）、§6.5（`:1912-1969`）。
- 方法：静态只读检索 + 逐行阅读；未运行测试、未启动服务、未修改任何代码。
- 限制：结论均为静态代码事实，不代表运行时行为或测试通过；`StorePolicy` 之外的解析器实现未在生产装配中验证；测试证据未在本次取证中执行。
- 生成日期：`2026-12-06`
- 作者：Hermes G0 subagent

## 1. 调用点总表

| # | 文件:行号 | 函数 | 入参 | target 来源/是否已知 | 失败行为 | 判定 |
|---|---|---|---|---|---|---|
| 1 | `internal/gateway/gateway.go:771` | `withRegistryPolicy` | `ctx, sourceID, host` | 实际回源 `target` 已由参数 `u` 传入（`:756` 签名、`:1620` 调用），但本调用不使用 `target` | `Resolve` 出错→包装 `ErrPolicyMissing` 返回（`:772-775`），fail closed | **CONTRADICTION**：target 已知仍先做 Node 级 `Resolve`，违反 target-first |
| 2 | `internal/gateway/gateway.go:781` | `withRegistryPolicy` | `ctx, sourceID, host, target` | 已知，来自 `openUpstreamAs` 的 `u` | `ResolveTarget` 出错→包装 `ErrPolicyMissing` 返回（`:782-785`），fail closed | **CONFIRMED**：Endpoint 级解析存在且失败关闭 |
| 3 | `internal/gateway/gateway.go:736` | `recheckRedirectPolicy` | `ctx, p.SourceID, toEP.Host()` | 重定向目标 `to` 已知，但只取 Host，未把 `to` 传入解析 | `Resolve` 出错原样返回（`:737-739`），`CheckRedirect` 失败，fail closed | **CONTRADICTION**：Redirect 每跳仍用 Node 级 `Resolve`，未按目标 Endpoint 解析/分类 |
| 4 | `internal/gateway/registryprivate.go:354` | `authSnapshot` | `ctx, policy.SourceID, policy.LogicalHost` | 无 target；仅官方 `SourceID=0` 的凭据 stale 重解析路径 | 失败返回原 `err`（`:355-357`），认证失败关闭 | **CONFIRMED（有边界）**：仅 official 路径；不得被候选源复用为 Node 级回退 |

### 1.1 间接入口（把 target 送入上述调用点）

| 文件:行号 | 入口 | 说明 | 判定 |
|---|---|---|---|
| `internal/gateway/gateway.go:1620` | `openUpstreamAs` | 先 `withRegistryPolicy(ctx, plan, sourceID, policyHost, u)`，再 `g.cli.Do`（`:1680`） | CONFIRMED |
| `internal/gateway/stream.go:349` | `stream` 上游打开 | 同样调用 `withRegistryPolicy` | CONFIRMED |
| `internal/gateway/parallel.go:1001` | 并行回源 | 同样调用 `withRegistryPolicy` | CONFIRMED |
| `internal/gateway/registry.go:462` | Registry 回源 | 同样调用 `withRegistryPolicy` | CONFIRMED |
| `internal/gateway/watch.go:465` | watch 回源 | 同样调用 `withRegistryPolicy` | CONFIRMED |
| `internal/gateway/registryprivate.go:570` | `VerifyCredential` | `withRegistryPolicy(ctx, plan, 0, host, nil)`；target=nil 的官方入口 | CONFIRMED（官方专用） |

## 2. 策略解析语义对照

- Node 级 `Resolve` SQL 只按 `e.preferred DESC, e.id LIMIT 1` 选择，**没有** `enabled=1` / 未退役过滤：`internal/store/policy.go:63-68`。因此 `Resolve` 可能返回 disabled 或 tombstone Endpoint 的策略快照。
- Endpoint 级 `ResolveTarget` 以 `e.node_id=? AND e.origin=? AND e.enabled=1` 精确匹配：`internal/store/policy.go:128-132`；target 为空直接失败（`:118-120`），origin 不匹配/停用/无策略均失败关闭。
- 任务书要求：`sourceID>0` 且 target 已知时必须直接 `ResolveTarget`，不得先 Node 级 `Resolve`（`:1411`）；任何拨号路径使用 Node 级结果视为 P0 旁路（`:1414`）；Redirect 每跳必须按 O/A/disabled/retired/B/C/unknown 分类，A 类绑定目标快照（`:1415`、`:1586`）。

## 3. 发现清单

### GW-01（P0，CONTRADICTION）target 已知仍先执行 Node 级 `Resolve`

- 证据：`internal/gateway/gateway.go:771` 在 `:781` 的 `ResolveTarget` 之前调用 `g.policyResolver().Resolve(ctx, sourceID, host)`；`target` 参数 `u` 在 `:756` 已可用。
- 对照：任务书 `:1411` 明确禁止“先 Node 级 `Resolve()`”；`:1414` 将拨号路径使用 Node 级结果定为 P0 旁路。
- 影响：Node 级 SQL 无 `enabled` 过滤（`internal/store/policy.go:63-68`），与 disabled/退役 Endpoint 生命周期不一致；即使最终被 `ResolveTarget` 覆盖，调用计数与旁路语义仍不满足 target-first 契约（`:1423`）。
- 方向：`sourceID>0 && target!=nil` 时直接 `ResolveTarget`；Node 级 `Resolve` 仅保留给 `sourceID==0` 或只读摘要。

### GW-02（P0，CONTRADICTION）Redirect 复核使用 Node 级 `Resolve`，未按目标分类

- 证据：`internal/gateway/gateway.go:717-748` `recheckRedirectPolicy` 仅调用 `resolver.Resolve(ctx, p.SourceID, toEP.Host())`（`:736`），只比较 `SourceID/CredGen/CredGenKnown`（`:740-742`）与同 Host 的 `Official/LogicalHost`（`:743-746`）；没有 `ResolveTarget`、没有 O/A/disabled/retired/B/C/unknown 分类、没有 `WithHopState`。
- 对照：任务书 `:1415` 要求每跳先分类，A 类必须 `ResolveTarget(..., to)` 并绑定目标快照；`:1586` 要求写入 `RedirectHopState{Stage:Redirect, Class:A, Policy:&targetSnapshot}`；disabled/retired/未知目标必须失败关闭。
- 影响：目标 Host 只要在 Node 下存在任意策略行即可通过复核；Node 级 SQL 会选中 disabled/退役行（`internal/store/policy.go:63-68`），重定向可落到生命周期已失效的 Endpoint 策略上。
- 方向：以 `to` 的完整 Origin 分类；A 类 `ResolveTarget` 并绑定目标快照；disabled/retired/unknown 直接拒绝。

### GW-03（P1，CONTRADICTION）解析器缺少 Endpoint 能力时，HTTPS 候选仍回退 Node 结果

- 证据：`internal/gateway/gateway.go:788-793` 仅在 `target` 为 HTTP 时返回 `ErrPolicyMissing`；当 `TargetPolicyResolver` 类型断言失败且 `target` 为 HTTPS 时，继续使用 `:771` 的 Node 级 `p`。
- 对照：任务书 `:1412` 要求解析器不支持 Endpoint 级解析时返回 `ErrPolicyMissing` 或 `policy_endpoint_resolution_required`，fail closed；不得回退 Node 级结果。
- 影响：自定义/降级解析器下 HTTPS 候选源静默使用 Node 摘要，端到端 target 身份丢失。
- 方向：能力缺失时一律失败关闭，与 scheme 无关。

### GW-04（P1，CONTRADICTION）Redirect 复核不绑定目标 Endpoint 身份与明文授权

- 证据：`internal/gateway/gateway.go:736-746` 只比较 `SourceID/CredGen`；没有保留 `EndpointID`、`EndpointGen`、`PolicyGen`、`AllowPlainHTTP`、`SourceOrigin`，也没有把目标快照写入下一跳 Context。
- 对照：任务书 `:1499` 要求 A 类保留上述字段，不能只校验后丢弃 `ResolveTarget()` 结果；`:1586-1589` 要求替换为目标快照，目标 Endpoint 无法解析/状态变化/快照不完整时失败关闭。
- 影响：重定向后认证仍可能按旧 Context 策略执行；目标 Endpoint 代次变化无法被本跳感知。
- 方向：Redirect 使用 `ResolveTarget(..., to)` 并把返回快照绑定到下一跳；旧策略不得参与目标 Realm 认证。

### GW-05（P1，CONTRADICTION）`RoundTrip` 缺少不可伪造的逐跳状态与 no-reauth 短路

- 证据：`internal/gateway/registryprivate.go:181-190` 首跳直接读取 `PolicyFromContext`，缺失返回 503；`:242`、`:288` 在收到 401/403 后可继续取 Token 并重发；`:334-338` `sendBearer` 直接走 `t.base`。代码中没有 `RedirectHopState`，也没有 B/C 类的 no-reauth 判断。
- 对照：任务书 `:1622-1626` 要求 `RoundTrip` 在读取 `PolicySnapshot` 前校验不可伪造的 `RedirectHopState`，B/C 无策略时只发一次匿名请求，Basic/Bearer/Token 三条路径都短路；`:1594` 明确 B/C 不调用 `ResolveTarget`、不获取 Token。
- 影响：跨 Host/CDN 重定向若仍能解析出目标策略，存在重新认证/取 Token 的路径；B/C 隔离未实现。
- 方向：引入逐跳状态并在 `RoundTrip` 入口优先短路；B/C 清策略、清 Authorization/Cookie、禁止重新认证。

## 4. 已确认的正确行为（不计发现）

- `ResolveTarget` 的失败关闭：target 为空、origin 不匹配、Endpoint 停用、无策略均返回 `ErrPolicyMissing`：`internal/store/policy.go:118-132`。
- Registry plan 缺 `LogicalHost` 时失败关闭：`internal/gateway/gateway.go:764-768`。
- HTTP 候选回源必须持久化 `allow_plain_http=1` 且完整 Origin 一致：`internal/gateway/gateway.go:799-808`。
- 官方 stale 重解析只发生在 `SourceID=0` 路径：`internal/gateway/registryprivate.go:345-371`、`:377-381`。

## 5. 未验证 / 限制

- UNVERIFIED：策略解析器在 `main.go:295` 构造，`main.go:421-431` 仅把已构造的 `policyResolver` 传入 Options 后，上述调用点在真实 Registry 流量中的运行时计数；本次未运行测试。
- UNVERIFIED：`TargetPolicyResolver` 的其他实现是否存在；仅验证 `StorePolicy` 实现（`internal/store/policy.go:110`）。
- UNVERIFIED：任务书要求的 `WithHopState`、`RegistryRequestIdentity`、allowlist 在当前基线是否完全不存在；本文件仅就 `internal/gateway` 调用点断言“未见实现”，未做全仓符号级证明。

## 6. 计数

- P0：2（GW-01、GW-02）
- P1：3（GW-03、GW-04、GW-05）
- P2：0
