# 3.5.28 G0 Realm 摘要专项取证（单项、集合、运行时、Gateway）

- 项目：`mirror-lens`
- 版本：`3.5.28`
- G0 ID：`G0-3.5.28-20261206`
- 代码基线：`a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8`
- G0 HEAD：`d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`
- 工作树：`/opt/data/cache/scratch/g0-baseline`
- 任务书：`docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md`
- 任务书 Blob：`f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb`
- 审查范围：任务书 §3.8.7、§3.8.9、§6.5 `:1948-1949`；代码范围 `internal/store/policy.go`、`internal/api/policy.go`、`internal/gateway/gateway.go`、`internal/gateway/registryprivate.go`、`internal/v2auth/auth.go`、`internal/probe/registryhost.go`、`internal/store/schema/canonical.sql`。
- 方法：只读静态代码审查；逐入口比对查询、DTO、状态码、reason、Gateway 调用点；每条结论给出 `文件:行号`；不把设计文字当实现事实；不把静态审查写成运行时测试通过。未修改生产代码、测试、Schema、配置、CI；未提交、未推送。
- 判定口径：结论表的 `CONFIRMED` 表示该行“审查命题”成立，`CONTRADICTION` 表示命题被代码反证，`UNVERIFIED` 表示静态审查无法证明；发现清单的 `CONTRADICTION` 表示代码与任务书要求冲突。
- 限制：未执行新增运行时测试；未构造数据库异常验证“多个 preferred”实际返回顺序；Gateway 重定向的最终运行结果只做静态调用链分析。行号为 HEAD `d50bbcd...`，`git diff a5be2d4..HEAD -- internal cmd` 为空。
- 生成日期：`2026-12-06`
- 作者：`Hermes G0 subagent`

## 1. 结论总表

| 编号 | 审查命题 | 判定 | 任务书要求 | 代码锚点 |
|---|---|---|---|---|
| RSA-01 | `GET /api/policies`（无 `host`）只返回 Host 汇总，不投影 Endpoint 策略 | `CONFIRMED` | 两个入口不得混用同一套投影规则 | `internal/api/policy.go:21-36`；`internal/store/policy.go:689-713` |
| RSA-02 | `GET /api/policies?host=` 返回每个 Node 一行，即使 `policy=null` 也不丢行 | `CONFIRMED` | 集合摘要保留 Node 列表语义 | `internal/store/policy.go:638-651`、`:656-677`；任务书 `:925` |
| RSA-03 | 集合摘要的 Node 行即使没有策略也保留（仅 `Policy` 为空） | `CONFIRMED` | 必须保留 Node 行 | 同上；`Policy` 字段可空 `internal/store/policy.go:625` |
| RSA-04 | `ListRealmPolicies()` 会选中 disabled 或退役的 preferred Endpoint | `CONFIRMED` | 只允许 `preferred=1 AND enabled=1` 且未退役 | `internal/store/policy.go:640-647` |
| RSA-05 | `ListRealmPolicies()` 在首选 Endpoint 无策略行时，会静默回退到另一个有策略的 Endpoint | `CONFIRMED` | 先选 Endpoint，再 `LEFT JOIN`；不得回退 | `internal/store/policy.go:640-647`；任务书 `:955` |
| RSA-06 | 集合项仍无 `endpoint_id`、无 `reason` | `CONFIRMED` | 每项必须返回 `endpoint_id` 和稳定 `reason` | `internal/store/policy.go:615-626`；`internal/api/policy.go:43`；任务书 `:923-927` |
| RSA-07 | 集合摘要能区分 `no_preferred_enabled_endpoint` 与 `realm_policy_missing` | `CONTRADICTION` | 两种状态必须区分 | `internal/store/policy.go:640-677`；`internal` 搜索两个 reason 均为 0 命中 |
| RSA-08 | 多个有效 preferred 会被静默 `LIMIT 1` | `CONFIRMED` | 必须返回 `realm_preferred_conflict`，不得静默选择 | `internal/store/policy.go:63-68`、`:214-218`、`:640-647`；Schema 无唯一约束 `internal/store/schema/canonical.sql:66-85` |
| RSA-09 | 单项 GET、集合 GET、Gateway `Resolve`/`ResolveTarget` 仍存在多套摘要规则 | `CONFIRMED` | 必须统一 DTO/投影；单 Node 与集合复用同一规则 | `internal/store/policy.go:63-69`、`:128-133`、`:214-218`、`:640-647`；任务书 `:927`、`:949` |
| RSA-10 | 单项 GET 在无策略时返回任务书要求的 `200 + policy:null + reason` | `CONTRADICTION` | `200`，`endpoint_id`/`reason` 明确 | `internal/api/policy.go:71-75`；任务书 `:891`、`:951` |
| RSA-11 | Gateway 不要求“实际 target 与 preferred 摘要相等” | `CONFIRMED` | 不应要求摘要相等；应按实际 target 解析 | `internal/gateway/gateway.go:771-787` |
| RSA-12 | Gateway 请求路径的最终认证快照来自实际 target Endpoint | `CONFIRMED` | 最终策略必须绑定实际回源 Endpoint | `internal/gateway/gateway.go:779-787`；`internal/store/policy.go:128-133` |
| RSA-13 | Gateway 仍先执行 Node 摘要 `Resolve()`，且 Redirect 复核仍用 `Resolve()` | `CONFIRMED` | 所有 `Resolve`/`ResolveTarget` 调用点必须明确 target 与 fail closed | `internal/gateway/gateway.go:736`、`:771`；`internal/gateway/registryprivate.go:354` |
| RSA-14 | 探测 Challenge 使用 Node 摘要 `Resolve()`，而非目标 Endpoint 策略 | `CONFIRMED` | Realm 读取必须绑定 Endpoint | `internal/v2auth/auth.go:194`；`internal/probe/registryhost.go:277`、`:308` |
| RSA-15 | 集合摘要的四个字段可能来自不同 Endpoint（风险断言） | `UNVERIFIED` | 必须来自同一 Endpoint 的同一策略行 | `internal/store/policy.go:640-647` |
| RSA-16 | 集合摘要使用四个独立相关子查询，不符合“同一投影”结构要求 | `CONFIRMED` | `ListRealmPolicies()` 必须收敛为同一投影 | `internal/store/policy.go:640-647`；任务书 `:922`、`:927` |
| RSA-17 | `ListRealmPolicies()` 完全不检查 `sources.retired`/`sources.generation`，只排除 `archived` | `CONFIRMED` | Node 摘要应排除退役 Node | `internal/store/policy.go:648-651`；任务书 `:805`、`:921` |
| RSA-18 | 集合摘要的 `PolicyGen`/`UpdatedAt` 等字段能反映目标 Endpoint 的独立策略行 | `CONTRADICTION` | 必须返回同一 Endpoint 同一策略行的字段 | `internal/store/policy.go:640-647`、`:667-676` |

## 2. 两个 `GET /api/policies` 入口

### 2.1 无 `host`：Host 汇总

`internal/api/policy.go:21-36`：

- `host == ""` 时调用 `ListPolicyHosts()`，返回 `hosts` 与配置中的 `multi_origin_hosts`。
- 不返回任何 Node/Endpoint/Realm 策略；`ListPolicyHosts()` 只按 `source_host_caps.host` 聚合 `sources` 数与 `with_policy` 数（`internal/store/policy.go:689-713`）。
- `with_policy` 的存在性判断仍从策略表 JOIN Endpoint 出发（`internal/store/policy.go:693-695`），但没有挑选 preferred/latest，只判断是否存在任意策略。该入口不承担摘要投影。

判定：`CONFIRMED`，与任务书 `:914-917` 一致。

### 2.2 有 `host`：Node 集合摘要

`internal/api/policy.go:38-43` 调用 `ListRealmPolicies(host)`，返回：

```json
{"host":"...", "sources":[ ... ]}
```

`PolicyListItem`（`internal/store/policy.go:615-626`）字段为：

| 字段 | 来源 | 是否含 Endpoint 身份 |
|---|---|---|
| `source_id` | `sources.id` | 否 |
| `name` | `sources.name` | 否 |
| `base_url` | `sources.base_url` | 否 |
| `repo_host` | `source_host_caps.host` | 否 |
| `enabled` | `sources.enabled` | 否 |
| `status` | `sources.status` | 否 |
| `registry_cap` | `source_host_caps.effective_status` 映射 | 否 |
| `registry_path_mode` | `source_host_caps.registry_path_mode` | 否 |
| `policy` | 四段独立子查询 | 否 |

没有 `endpoint_id`，也没有 `reason`。任务书 `:923`、`:939` 要求 `endpoint_id` 只允许 `null` 或实际 ID，且单项/集合统一使用 `RealmPolicySummary` DTO。基线没有该 DTO，`internal` 中搜索 `no_preferred_enabled_endpoint`、`realm_policy_missing`、`realm_preferred_conflict` 均为 0 命中。

判定：`CONTRADICTION`。

## 3. `ListRealmPolicies()` 查询解剖

`internal/store/policy.go:638-651`：

```sql
SELECT s.id, s.name, s.base_url, c.host, s.enabled, s.status,
       c.effective_status, c.registry_path_mode,
       (SELECT p.primary_realm FROM source_realm_policy p JOIN source_endpoints e ON e.id=p.endpoint_id
        WHERE e.node_id=s.id AND p.host=c.host ORDER BY e.preferred DESC, e.id LIMIT 1),
       (SELECT p.extra_realms ... 同样 ORDER BY ... LIMIT 1),
       (SELECT p.policy_gen ... 同样 ORDER BY ... LIMIT 1),
       (SELECT p.updated_at ... 同样 ORDER BY ... LIMIT 1)
FROM source_host_caps c
JOIN sources s ON s.id=c.source_id
WHERE c.host=? AND s.status<>'archived'
ORDER BY s.id
```

### 3.1 选择来源

- 每个子查询都从 `source_realm_policy p` 开始，JOIN `source_endpoints e`，再按 `ORDER BY e.preferred DESC, e.id LIMIT 1` 选一条（`internal/store/policy.go:640-647`）。
- 没有 `e.enabled=1`、没有退役过滤、没有 Node `retired` 过滤。
- 因此：
  1. 若某个 disabled/退役 Endpoint 的 `preferred=0` 且 ID 较小，且 Node 没有 active preferred，它可能被选中；
  2. 若 Node 有 active preferred 但该 Endpoint 对 Host 没有策略行，查询“跳过” preferred，落到下一个有策略的 Endpoint；这正是任务书 `:955` 禁止的“先 JOIN 策略行再按 preferred 排序”。
  3. 若只有当 active preferred 有策略、另一个 disabled Endpoint 也有策略，则选择 active preferred（因为 `preferred DESC` 优先），但这个“正确”只是排序巧合，不是 Endpoint-first 语义。

判定：`CONFIRMED`；与任务书 `:921`、`:924`、`:949`、`:955` 矛盾。

### 3.2 四个字段是否同一行

- 四个子查询的 SQL 文本和 `ORDER BY` 完全相同，当前 SQLite 计划下通常选出同一 Endpoint；因此“字段来自不同 Endpoint”的实际发生概率未被静态证明。
- 但契约要求的是结构性同一投影，而不是依赖四个相同子查询的巧合；任一子查询未来加入不同 WHERE、聚合或优化器改变计划，都可能拼接不同 Endpoint 的字段。任务书 `:922` 明确禁止这种写法。
- 因此：
  - “使用四个独立子查询”是 `CONFIRMED`；
  - “当前已经出现字段跨 Endpoint 拼接”是 `UNVERIFIED`；
  - “不满足任务书同一投影要求”是 `CONTRADICTION`。

### 3.3 `policy` 是否可为 `null`

`internal/store/policy.go:667-676`：

```go
if primary.Valid {
    extras, err := parseExtraRealms(extra.String)
    ...
    it.Policy = &RealmPolicy{...}
}
out = append(out, it)
```

- `primary.Valid == false` 时 `it.Policy` 保持 `nil`，但 `it` 仍被 append（`:677`）。
- 所以“无策略的 Node 行被丢弃”这一风险不成立：`FROM source_host_caps c JOIN sources s` 保证有 Host cap 的 Node 每行都进入结果；没有策略只影响 `Policy` 指针。
- 但若 Node 没有 `source_host_caps` 行、却有 Realm 行，则不会出现在集合中；任务书以 `source_host_caps` 为 Host 关系来源，这种数据不一致不在“无策略丢行”命题内。

判定：`CONFIRMED`；Node 行保留，符合任务书 `:925`。

## 4. `endpoint_id`/`reason` 与状态区分

### 4.1 缺失字段

- `RealmPolicy` 结构体只有 `SourceID/Host/PrimaryRealm/ExtraRealms/PolicyGen/UpdatedAt`（`internal/store/policy.go:26-34`），无 `endpoint_id`。
- `PolicyListItem` 无 `endpoint_id`、无 `reason`（`internal/store/policy.go:615-626`）。
- 单项 GET 直接 `writeJSON(w, 200, p)`（`internal/api/policy.go:80`），返回的是 `RealmPolicy`，不是 `RealmPolicySummary`。
- 集合 GET 直接返回 `{"host", "sources": items}`（`internal/api/policy.go:43`），没有摘要状态字段。

### 4.2 两种状态无法区分

任务书 `:943-950` 要求：

| 状态 | endpoint_id | policy | reason |
|---|---|---|---|
| 无有效 preferred Endpoint | `null` | `null` | `no_preferred_enabled_endpoint` |
| preferred 存在但策略缺失 | 实际 ID | `null` | `realm_policy_missing` |
| 策略存在 | 实际 ID | 正常 | `""` |

基线：

- 由于查询是 policy-first，第二种状态（preferred 存在但策略缺失）根本不会以“policy=null + preferred ID”的形式出现；它会静默选择另一个有策略的 Endpoint，变成第三种状态。
- 若所有 Endpoint 都没有策略，`primary.Valid=false`，集合返回 `policy=null`；但代码不知道这是“没有 preferred”还是“preferred 无策略”，也没有 `reason`。
- 因此三种状态在基线上最多退化为两种，且无法表达 preferred 的身份。

判定：`CONTRADICTION`；任务书 `:943-950` 未满足。

## 5. 多个 preferred 的静默选择

### 5.1 数据库层没有唯一约束

`internal/store/schema/canonical.sql:66-85` 的 `source_endpoints` 只有：

- `UNIQUE(node_id, origin)`；
- `idx_source_endpoints_node(node_id, enabled, preferred)`，普通索引，不是唯一索引；
- `preferred INTEGER ... CHECK(preferred IN (0,1))`。

没有 `UNIQUE(node_id) WHERE preferred=1` 部分唯一索引，也没有触发器。`SetEndpointPreferred()` 在应用层先清其他 preferred（`internal/store/endpoints.go:393-401`），但这只是单条写路径的约定，不是数据库不变量；直接 SQL、导入、旧方法或并发异常都可造成多个 `preferred=1`。

### 5.2 查询静默 LIMIT 1

- `GetRealmPolicy()`：`ORDER BY e.preferred DESC, e.id LIMIT 1`（`internal/store/policy.go:218`）。
- `StorePolicy.Resolve()`：`ORDER BY e.preferred DESC, e.id LIMIT 1`（`:68`）。
- `ListRealmPolicies()`：四个子查询各自 `LIMIT 1`（`:640-647`）。
- 没有任何路径查询 `count(*) WHERE preferred=1 AND enabled=1` 并返回 `realm_preferred_conflict`；`internal` 搜索该错误码为 0 命中。

判定：`CONFIRMED`；与任务书 `:957` 矛盾。

## 6. 多套摘要规则对照

| 入口 | 实现 | Endpoint 选择 | 缺失策略行为 | 状态码/DTO | 摘要规则 |
|---|---|---|---|---|---|
| 单项 `GET /api/policies/{id}?host=` | `GetRealmPolicy()` | policy-first `preferred DESC,id LIMIT 1`，无 enabled/退役 | 若其他 Endpoint 有策略则返回它；全无则 `ErrPolicyMissing` | `404 {"error":"策略不存在"}`；`RealmPolicy` 无 `endpoint_id`/`reason` | A |
| 集合 `GET /api/policies?host=` | `ListRealmPolicies()` | 四个 policy-first 子查询各自 `LIMIT 1` | `Policy=nil`；无法区分原因 | `200`；`PolicyListItem` 无 `endpoint_id`/`reason` | B |
| Gateway 前置 `Resolve()` | `StorePolicy.Resolve()` | policy-first `preferred DESC,id LIMIT 1`，无 enabled/退役 | 其他 Endpoint 有策略则成功；全无则 `ErrPolicyMissing` | `error` fail closed | C |
| Gateway 目标 `ResolveTarget()` | `StorePolicy.ResolveTarget()` | endpoint-first，`origin=? AND enabled=1` | `ErrPolicyMissing` | `error` fail closed | D（唯一目标精确） |

代码锚点：`internal/store/policy.go:63-69`、`:128-133`、`:214-218`、`:640-647`；`internal/api/policy.go:71-80`。

任务书 `:927` 要求 `ListRealmPolicies()` 与单 Node 摘要复用同一个 DTO；`:949` 要求单项 GET、集合 GET、Gateway `Resolve`/`ResolveTarget` 不得有三套摘要规则。基线至少有 A/B/C 三套且 D 独立，判定 `CONTRADICTION`。

## 7. Gateway 调用点与 target 一致性

### 7.1 `withRegistryPolicy()`

`internal/gateway/gateway.go:756-822`：

1. 解析 `host`，registry plan 缺 `LogicalHost` 直接失败（`:760-769`）。
2. `p, err := g.policyResolver().Resolve(ctx, sourceID, host)`（`:771`）——Node 摘要，可能选中非 preferred/退役行（见 `internal/store/policy.go:63-69`）。
3. `p.LogicalHost = host`（`:776`）。
4. 如果 `target != nil`：
   - 若 resolver 实现 `TargetPolicyResolver`，调用 `ResolveTarget(ctx, sourceID, host, target)`（`:779-786`）；
   - 成功则 `p = tp`，完全替换摘要快照（`:786-787`）；
   - 失败则 fail closed（`:782-785`）；
   - 若 resolver 不支持 target 且 target 是 source HTTP，拒绝明文回源（`:788-793`）。
5. 最终 `p` 进入 `v2auth.WithPolicy`（`:822`）。

因此：
- **不存在**“要求实际 target 与 preferred 摘要一致”的显式比较；任务书 `:1949` 的这一问法，代码行为是 `CONTRADICTION`（不要求相等）。
- 但摘要 `Resolve()` 仍然先执行：它可能因为其他 Endpoint 有策略而通过前置门禁；随后 `ResolveTarget()` 再按实际 target 决定成败。最终认证快照是 target 精确的（`ResolveTarget`），不是摘要。
- 生产调用点中，候选源请求均传非 nil target：`internal/gateway/registry.go:462`、`internal/gateway/stream.go:349`、`:1097`、`internal/gateway/parallel.go:1001`、`internal/gateway/watch.go:465`、`internal/gateway/gateway.go:1620`。官方路径 `internal/gateway/registryprivate.go:570` 传 `sourceID=0, target=nil`，`Resolve()` 走官方分支，不查 `source_realm_policy`（`internal/store/policy.go:50-54`、`:179-204`）。

### 7.2 Redirect 复核

`internal/gateway/gateway.go:713-749`：

- `p` 来自 context 的策略快照（`:721-724`）。
- 调用 `resolver.Resolve(ctx, p.SourceID, toEP.Host())`（`:736`）——按目标 Host 重新取 Node 摘要，**不传入实际 target Endpoint**，因此不走 `ResolveTarget()`。
- 仅比较 `SourceID`、`CredGen`、`CredGenKnown`（`:740-742`）；同 Host 时比较 `Official` 与 `LogicalHost`（`:743-747`）。
- 不比较 `Realms`、`EndpointID`、`PolicyGen`，也不验证目标 Endpoint 的 Realm 行。
- 这属于“摘要用于 Redirect 复核”的静态事实；是否导致实际凭据/策略越界取决于 `applyRedirectPolicy()`/`registryAuthTransport` 的后续路径，本次未做运行时验证，标为 `UNVERIFIED` 影响面。

### 7.3 探测 Challenge

`internal/v2auth/auth.go:193-216`：

```go
policy, err := a.resolver.Resolve(ctx, sourceID, host)
...
if err := policy.Allows(ru); err != nil { ... }
```

- `Authenticator.Do()` 只接收 `sourceID`、`host`、凭据快照，没有 Endpoint ID，也没有 target URL；
- 因此 Probe 的 Realm 白名单来自 Node 摘要，不是正在探测的 Endpoint；
- 调用点：`internal/probe/registryhost.go:277`、`:308`。

判定：`CONFIRMED` 静态选择逻辑；运行时是否发生跨 Endpoint 凭据使用为 `UNVERIFIED`。

## 8. §6.5 `:1948-1949` 逐项回答

| 任务书行 | 问题 | 结论 | 证据 |
|---|---|---|---|
| `:1948` | `ListRealmPolicies()` 是否仍用独立子查询选 disabled/退役 preferred | `CONFIRMED`：是；四个独立子查询，无 enabled/退役过滤 | `internal/store/policy.go:640-647` |
| `:1948` | 是否仍没有 `endpoint_id`/`reason` | `CONFIRMED`：是 | `internal/store/policy.go:615-626`；`internal/api/policy.go:43` |
| `:1948` | 是否能区分 `no_preferred_enabled_endpoint` 与 `realm_policy_missing` | `CONTRADICTION`：不能；policy-first 会把后者静默变成“其他 Endpoint 有策略” | `internal/store/policy.go:640-647`；`internal` 搜索 reason 0 命中 |
| `:1948` | 集合摘要的 Node 行是否因无策略被丢弃 | `CONFIRMED`：不丢弃，`Policy` 可为 nil，行仍 append | `internal/store/policy.go:656-677` |
| `:1948` | 多个有效 preferred 是否被静默 `LIMIT 1` | `CONFIRMED`：是；无 DB 唯一约束，无冲突错误 | `internal/store/policy.go:68`、`:218`、`:640-647`；`internal/store/schema/canonical.sql:66-85` |
| `:1949` | 单项 GET、集合 GET、Gateway `Resolve`/`ResolveTarget` 是否仍存在三套摘要规则 | `CONFIRMED`：至少 A/B/C 三套，`ResolveTarget` 为独立目标精确实现 | §6 表；`internal/store/policy.go:63-69`、`:128-133`、`:214-218`、`:640-647` |
| `:1949` | Gateway 是否错误要求实际 target 与 preferred 摘要一致 | `CONFIRMED`：不要求；没有相等比较，最终快照由 `ResolveTarget()` 覆盖 | `internal/gateway/gateway.go:771-787` |
| `:951` | 单项 GET 是否从 404 调整为 `200 + policy:null + reason` | `CONTRADICTION`：仍 404，无 reason | `internal/api/policy.go:71-75`；任务书 `:951` |
| `:957` | 多个有效 preferred 是否返回 `realm_preferred_conflict` | `CONTRADICTION`：仍 `LIMIT 1`，无冲突错误 | `internal/store/policy.go:68`、`:218`、`:640-647` |

## 9. 发现清单

### P1

#### G0-REALM-P1-09 集合/单项/运行时摘要规则不统一，且无法表达缺失原因

- 事实：§2-§6。`GetRealmPolicy()` 404 且 policy-first（`internal/store/policy.go:214-218`；`internal/api/policy.go:71-75`）；`ListRealmPolicies()` 四个独立 policy-first 子查询（`:640-647`）；`Resolve()` 独立 policy-first（`:63-69`）；`ResolveTarget()` 目标精确（`:128-133`）。集合无 `endpoint_id`/`reason`（`:615-626`），单项无 `reason`。
- 影响：同一 Node×Host 在不同入口显示/使用不同 Realm；`realm_policy_missing` 无法被表达，首选策略缺失会静默改用其他 Endpoint；单 Node 摘要仍 404。
- 任务书：`:891`、`:921-927`、`:943-958`、`:1948-1949`。
- 判定：`CONTRADICTION`；P1。

#### G0-REALM-P1-10 Gateway/Probe 仍使用 Node 摘要 `Resolve()`，Redirect 复核不绑定实际 Endpoint

- 事实：`withRegistryPolicy()` 先 `Resolve()`（`internal/gateway/gateway.go:771`），最终 target 快照由 `ResolveTarget()` 覆盖（`:779-787`）；`recheckRedirectPolicy()` 用 `Resolve(ctx,p.SourceID,toEP.Host())`（`:736`）且不比较 Realm/EndpointID；`Authenticator.Do()` 用 `Resolve()`（`internal/v2auth/auth.go:194`），Probe 调用点 `internal/probe/registryhost.go:277`、`:308`。
- 影响：前置门禁/Redirect/Probe 的 Realm 选择基于 Node 摘要，可能与实际 Endpoint 不一致；Gateway 最终请求快照不要求摘要相等（因此“错误要求 target 与 preferred 一致”不成立，但摘要仍参与前置/复核）。具体安全影响需运行时验证，标 `UNVERIFIED`。
- 任务书：`:921-927`、`:941-942`、`:955-956`、`:1949`。
- 判定：静态选择逻辑 `CONFIRMED`；安全影响 `UNVERIFIED`；P1。

#### G0-REALM-P1-11 多个 preferred 被静默 `LIMIT 1`

- 事实：Schema 无 `UNIQUE(node_id) WHERE preferred=1`（`internal/store/schema/canonical.sql:66-85`）；`GetRealmPolicy()`、`Resolve()`、`ListRealmPolicies()` 均 `ORDER BY preferred DESC,id LIMIT 1`（`internal/store/policy.go:68`、`:218`、`:640-647`）；`realm_preferred_conflict` 在 `internal` 0 命中。
- 影响：数据库异常/并发导致多个 preferred 时，摘要和运行时静默选 ID 最小者，违反 fail closed 和审计要求。
- 任务书：`:957`。
- 判定：`CONTRADICTION`；P1。

### P2

#### G0-REALM-P2-06 集合摘要排除 `archived`，但不排除 `retired` Node

- 事实：`WHERE c.host=? AND s.status<>'archived'`（`internal/store/policy.go:650`）；没有 `s.retired=0` 或 `s.generation` 条件。`sources` 表有 `retired` 字段（`internal/store/schema/canonical.sql:59`）。
- 影响：已合并/退役 Node 仍可能出现在 Host 集合摘要中，如果其 caps 行和状态不是 `archived`。
- 任务书：`:805`、`:921`（只允许未退役 Node/Endpoint 摘要）。
- 判定：`CONTRADICTION`；P2。

单项 GET 不校验归档 Node、仍返回 404 而非 `200 + reason` 的问题，见 `realm-policy-audit.md` 的 `G0-REALM-P2-03`；集合摘要的四个独立子查询结构问题计入 `G0-REALM-P1-09`，不重复计数。

## 10. 未决/未验证

- `UNVERIFIED`：实际构造两个 `preferred=1` 行后，SQLite 查询计划是否严格按 `id` 升序选择；静态可确认 SQL 是 `LIMIT 1`，未做运行时构造。
- `UNVERIFIED`：`recheckRedirectPolicy()` 使用摘要后，后续 `applyRedirectPolicy()`/`registryAuthTransport` 是否必然 fail closed；本次只证明复核查询不是 target 精确。
- `UNVERIFIED`：四个子查询在当前 SQLite 版本是否总返回同一 Endpoint；静态可确认它们结构独立，未做跨版本/异常数据测试。
