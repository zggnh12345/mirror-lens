# 3.5.28 G0 Realm 策略专项取证（读取、写入、继承）

- 项目：`mirror-lens`
- 版本：`3.5.28`
- G0 ID：`G0-3.5.28-20261206`
- 代码基线：`a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8`
- G0 HEAD：`d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`
- 工作树：`/opt/data/cache/scratch/g0-baseline`
- 任务书：`docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md`
- 任务书 Blob：`f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb`
- 审查范围：任务书 §3.1、§3.3、§3.8、§6.5 中 Realm 读取、写入、继承、退役行、Endpoint 级副作用相关条目；代码范围 `internal/store/policy.go`、`internal/store/endpoints.go`、`internal/store/host.go`、`internal/store/hostcaps.go`、`internal/store/store.go`、`internal/store/merge.go`、`internal/api/policy.go`、`internal/api/endpoints.go`、`internal/api/api.go`、`internal/gateway/gateway.go`、`internal/gateway/registryprivate.go`、`internal/v2auth/auth.go`、`internal/probe/registryhost.go`。
- 方法：只读静态代码审查；逐条对照任务书条款；每条结论给出 `文件:行号`；不把设计文字当作实现事实；不把静态审查写成运行时测试通过。未修改生产代码、测试、Schema、配置、CI；未提交、未推送。
- 判定口径：结论表的 `CONFIRMED` 表示该行“审查命题”成立，`CONTRADICTION` 表示命题被代码反证，`UNVERIFIED` 表示静态审查无法证明；发现清单的 `CONTRADICTION` 表示代码与任务书要求冲突。
- 限制：未执行新增运行时测试或并发时序测试；`UNVERIFIED` 项仅表示静态审查无法证明；行号为 HEAD `d50bbcd...` 当前行号，`git diff a5be2d4..HEAD -- internal cmd` 为空，源码与代码基线一致。
- 生成日期：`2026-12-06`
- 作者：`Hermes G0 subagent`

## 1. 结论总表

| 编号 | 审查命题 | 判定 | 任务书要求 | 代码锚点 |
|---|---|---|---|---|
| RPA-01 | `GetRealmPolicy()` 可能返回退役、禁用或非首选 Endpoint 的策略行 | `CONFIRMED` | 只允许 `preferred=1 AND enabled=1` 且未退役的 Endpoint；否则返回带 `reason` 的空摘要 | `internal/store/policy.go:206-230`；查询 `:214-218` |
| RPA-02 | `GetRealmPolicy()` 在“首选 Endpoint 存在但无策略行”时，会静默改用另一条有策略的 Endpoint 行 | `CONFIRMED` | 必须先选 Endpoint，再 `LEFT JOIN` 策略；不得回退其他 Endpoint | `internal/store/policy.go:214-218`；任务书 `:891`、`:955` |
| RPA-03 | 运行时 `Resolve()` 与 `GetRealmPolicy()` 同属 policy-first 查询，可能跨 Endpoint 取策略 | `CONFIRMED` | Realm 物理归属 `(endpoint_id, host)`，认证时不得跨 Endpoint 串用 | `internal/store/policy.go:63-69`；`internal/store/schema/canonical.sql:87-88` |
| RPA-04 | `ResolveTarget()` 按实际 target origin 精确匹配且要求 `enabled=1` | `CONFIRMED` | 目标 Endpoint 策略必须精确匹配；不匹配 fail closed | `internal/store/policy.go:108-170`；SQL `:128-133` |
| RPA-05 | 探测 Challenge 的 Realm 授权使用 Node 级摘要 `Resolve()`，不绑定正在探测的 Endpoint | `CONFIRMED` | Realm 读取必须绑定目标 Endpoint；探测不得跨 Endpoint 串用 | `internal/v2auth/auth.go:193-216`；`internal/probe/registryhost.go:277`、`:308` |
| RPA-06 | `setRealmPolicyTx()` 对 Node 下全部 Endpoint（含退役行）fan-out 写入 | `CONFIRMED` | 退役 Endpoint 的 Realm 行保留为历史，禁止改写；Endpoint 级写入只改目标行 | `internal/store/policy.go:307-352`；SELECT `:308`；写循环 `:331-345` |
| RPA-07 | `setRealmPolicyTx()` 在 0 Endpoint 时返回 `nil`，调用方仍可能记为策略写入成功 | `CONFIRMED` | 必须返回/记录 `skipped_no_endpoint`，不得标记为成功 | `internal/store/policy.go:326-328`；任务书 `:602`、`:1967` |
| RPA-08 | `SetRealmPolicy()` 使用普通 `db.Begin()` | `CONFIRMED` | Endpoint/Realm 正式写入必须使用 `BEGIN IMMEDIATE` 与同一 `*sql.Conn` | `internal/store/policy.go:240`；任务书 `:643`、`:818` |
| RPA-09 | `SetRealmPolicy()` 仍执行 `source_host_caps.enabled=1` | `CONFIRMED` | `enabled` 必须保持原值，禁止从 0 改为 1 | `internal/store/policy.go:275-277`；任务书 `:848` |
| RPA-10 | `SetRealmPolicy()` 仍执行健康清理、恢复重置、策略事件 | `CONFIRMED` | Endpoint 级写入必须补齐这些副作用，但不得复活 disabled Host | `internal/store/policy.go:279-299` |
| RPA-11 | `SetRealmPolicy()` 的 HTTP Realm 例外仍取自 `sources.base_url`，不校验目标 Endpoint 的 `allow_plain_http` | `CONFIRMED` | 必须使用目标 Endpoint 的 origin 与 `allow_plain_http=1` | `internal/store/policy.go:247-256`；`internal/store/policy.go:512-518`；任务书 `:871-887` |
| RPA-12 | `SetRealmPolicy()` 不 bump Endpoint `gen`，API 只调用 `Engine.Changed()`，未调用 `Engine.InvalidateSource()` | `CONFIRMED` | 策略变更后必须在 COMMIT 后使 Node 在途票据/缓存失效 | `internal/store/policy.go:269-300`；`internal/api/policy.go:95`、`:108`；`internal/runner/runner.go:126-145` |
| RPA-13 | `DeleteRealmPolicy()` 仍按 Node×Host 删除全部 Endpoint 行（含退役行） | `CONFIRMED` | Endpoint 级 DELETE 只删除目标 `(endpoint_id, host)` 一行 | `internal/store/policy.go:716-742`；SQL `:726-727` |
| RPA-14 | `DeleteRealmPolicy()` 只删策略并写事件，没有 Host 能力/健康/恢复副作用 | `CONFIRMED` | DELETE 必须补齐 `source_host_caps`、`source_health_scope`、`source_health`、`registry_host_recovery` 失效 | `internal/store/policy.go:726-741`；任务书 `:858` |
| RPA-15 | `DeleteRealmPolicy()` 使用普通 `db.Begin()`，且不校验 Node 状态/Endpoint 归属/退役状态 | `CONFIRMED` | 必须在 `BEGIN IMMEDIATE` 内重新校验 Node 未退役、Endpoint 归属、Host cap | `internal/store/policy.go:716-727`；任务书 `:818-820` |
| RPA-16 | `AddEndpoint()` 从“有策略的任意 Endpoint”复制 Realm，不要求来源为 `preferred=1 AND enabled=1` 且未退役 | `CONFIRMED` | 只允许从当前 `preferred=1 AND enabled=1` 未退役 Endpoint 取快照 | `internal/store/endpoints.go:209-219`；任务书 `:412-415` |
| RPA-17 | `AddEndpoint()` 无可复制策略时不调用 `v2auth.DefaultRealmsFor()`，也不按 `source_host_caps` 补种子 | `CONFIRMED` | 必须先查 Host 集合，无继承时调用默认来源；否则返回 `realm_policy_missing` | `internal/store/endpoints.go:211-219`；任务书 `:456-467`、`:471` |
| RPA-18 | 零 Endpoint Node 创建第一个 Endpoint 时，没有 Realm 行但 `AddEndpoint()` 仍返回成功 | `CONFIRMED` | 第一个 Endpoint 必须走统一 Realm helper；缺策略应整笔失败或显式记录 `skipped_no_endpoint` | `internal/store/endpoints.go:211-224`；任务书 `:601-603`、`:1967` |
| RPA-19 | `AddEndpoint()` 的 16 配额使用 `count(*)` 统计全部历史行，含 tombstone | `CONFIRMED` | tombstone 不占 16 个名额 | `internal/store/endpoints.go:183-188`；任务书 `:659-670` |
| RPA-20 | `AddSource()` 使用普通 `db.Begin()`，Realm 写在 `source_host_caps` 之前 | `CONFIRMED` | `AddSource` 必须 `BEGIN IMMEDIATE`；固定顺序为 sources → Endpoint → caps → 读 caps → Realm | `internal/store/store.go:539`；Realm 写 `:649-655`；caps 写 `:661-688`；任务书 `:575` |
| RPA-21 | `AddSource()` 的 Realm Host 集合来自硬编码 `docker.io`/`ghcr.io` + `RepoHost`，不是 `source_host_caps` | `CONFIRMED` | Host 集合唯一来源为 `SELECT host FROM source_host_caps WHERE source_id=?` | `internal/store/store.go:645-655`；任务书 `:442-454` |
| RPA-22 | 零 Endpoint 的 `AddSource()` 仍写 `policy_change` 事件并继续提交，未体现策略初始化被跳过 | `CONFIRMED` | 必须记录 `skipped_no_endpoint`，不得把零策略写当成成功 | `internal/store/store.go:649-658`；`internal/store/policy.go:326-328`；任务书 `:602`、`:1967` |
| RPA-23 | `ReplaceEndpoint()` 从所有旧 enabled Endpoint 逐个复制同 Host Realm 到同一新 ID，可能主键冲突 | `CONFIRMED` | 多 Endpoint 不得被旧 PATCH 压缩；复制同 Host 不得冲突 | `internal/store/host.go:232-277`；`internal/store/schema/canonical.sql:89-96`；任务书 `:536`、`:724` |
| RPA-24 | `MergeNodes()` 逐来源 Endpoint 复制 Realm，并使用来源 `allow_plain_http` | `CONFIRMED` | Merge 必须复制来源 Realm/allow_plain，使用 `BEGIN IMMEDIATE` | `internal/store/merge.go:375-431`；任务书 `:749-755` |
| RPA-25 | `MergeNodes()` 冲突检测读取 Realm 时按 `(host, endpoint_id)` 覆盖，只保留同 Host 最后一个 Endpoint 的判定 | `CONFIRMED` | 逐 Host 比较应覆盖所有相关 Endpoint；不得静默丢失差异 | `internal/store/merge.go:78-102`；任务书 `:750`、`:958` |
| RPA-26 | `MergeNodes()` 配额 `keepCount` 使用 `count(*)`，含 tombstone | `CONFIRMED` | Merge 复制后的配额同样不得计算 tombstone | `internal/store/merge.go:384-402`；任务书 `:670`、`:759` |
| RPA-27 | `AddSourceHost()` 使用 `BEGIN IMMEDIATE`，且 caps 写入在 Realm 写入之前 | `CONFIRMED` | 该路径与 §3.3 事务边界一致 | `internal/store/hostcaps.go:411-457` |
| RPA-28 | `AddSourceHost()` 的 Realm 写入同样 fan-out 到全部 Endpoint（含退役行） | `CONFIRMED` | 退役行 Realm 只读；新 Host 初始化不得改写历史行 | `internal/store/hostcaps.go:451-459`；任务书 `:406` |
| RPA-29 | `RemoveSourceHost()` 使用 `BEGIN IMMEDIATE` 并删除该 Host 的全部 Endpoint 策略行，同时清健康/恢复 | `CONFIRMED` | Host 关系删除时按 Node×Host 清理是正确方向；退役行随 Host 删除可按历史策略处理 | `internal/store/hostcaps.go:503-571` |
| RPA-30 | 生产代码不存在集中的“活动 Endpoint/tombstone”谓词，多个 Realm 查询各自按 `enabled`/`preferred`/`#retired-` 推断或完全不推断 | `CONFIRMED` | 必须复用唯一 tombstone helper/SQL 谓词 | `internal/store/policy.go:63-69`、`:214-218`、`:308`、`:640-647`、`:726-727`；任务书 `:664-666`、`:956` |

## 2. Realm 读取路径

### 2.1 单项读取 `GetRealmPolicy()`

`internal/store/policy.go:206-230` 的查询为：

```sql
SELECT p.primary_realm, p.extra_realms, p.policy_gen, p.updated_at
FROM source_realm_policy p
JOIN source_endpoints e ON e.id=p.endpoint_id
WHERE e.node_id=? AND p.host=?
ORDER BY e.preferred DESC, e.id LIMIT 1
```

代码事实：

1. 查询起点是 `source_realm_policy`，不是 `source_endpoints`。因此它先筛出“有策略行的 Endpoint”，再按 `preferred DESC, id` 选一条（`internal/store/policy.go:214-218`）。
2. 没有 `e.enabled=1`、没有退役/tombstone 过滤、没有 `sources.status` 校验。
3. 因此：
   - 若存在 preferred Endpoint 但其 Host 策略行缺失，查询会静默落到另一个有策略的 Endpoint（可能 disabled、退役或非 preferred），而不是返回 `realm_policy_missing`。这与任务书 `:891`、`:946`、`:955` 的“先选 Endpoint，再 LEFT JOIN”要求相反。
   - 即使存在 active 但非 preferred 的 Endpoint，退役行的 ID 更小且 `preferred=0` 时，`ORDER BY preferred DESC, id` 也可能选中退役行。
4. `internal/api/policy.go:71-75` 把 `v2auth.ErrPolicyMissing` 映射为 `404 {"error":"策略不存在"}`；没有 `endpoint_id`、`reason`，也没有任务书 `:951` 要求的 `200 {"policy":null,...}`。
5. GET 分支没有校验 Source 是否存在、是否归档：`internal/api/policy.go:59-68` 的 Source/Host 校验只对非 GET 生效；`GetRealmPolicy()` 本身也只查 `source_endpoints`，不 JOIN `sources`。归档 Node 的 Realm 行仍可被读出（`internal/store/policy.go:214-218`）。

判定：`CONFIRMED`——基线确实可能返回退役/禁用/非 preferred 行，且无法表达“首选存在但策略缺失”。与任务书 `:891`、`:921-927`、`:946`、`:951`、`:955` 构成 `CONTRADICTION`。

### 2.2 运行时读取 `StorePolicy.Resolve()`

`internal/store/policy.go:46-106`：

```sql
SELECT p.primary_realm, p.extra_realms, p.policy_gen,
       e.id, e.gen, e.allow_plain_http, e.origin
FROM source_realm_policy p
JOIN source_endpoints e ON e.id=p.endpoint_id
WHERE e.node_id=? AND p.host=?
ORDER BY e.preferred DESC, e.id LIMIT 1
```

- 与 `GetRealmPolicy()` 同样是 policy-first，没有 `enabled=1` 或退役过滤（`internal/store/policy.go:63-69`）。
- 返回的 `EndpointID`、`EndpointGen`、`AllowPlainHTTP`、`SourceOrigin` 来自这条被选中的策略行所对应的 Endpoint（`:92-104`）。
- 因此 `Resolve()` 不是“Node 首选 Endpoint 的摘要”，而是“Node 内任意一条有该 Host 策略行的 Endpoint 中排序最高者”。这与任务书 `:921`（先选 `preferred=1 AND enabled=1` 未退役 Endpoint）不一致。
- 如果 Host 完全没有策略行，才返回 `ErrPolicyMissing`（`:70-72`）；所以“首选 Endpoint 策略缺失、其他 Endpoint 有策略”会被静默当作成功。
- `Resolve()` 的调用点包括：
  - Gateway 请求前置解析：`internal/gateway/gateway.go:771`；
  - Redirect 复核：`internal/gateway/gateway.go:736`；
  - 凭据换代重解析：`internal/gateway/registryprivate.go:354`（仅官方凭据路径会继续使用，候选源在 `:379-380` 返回无凭据）；
  - 探测 Challenge：`internal/v2auth/auth.go:194`，由 `internal/probe/registryhost.go:277`、`:308` 调用。
- 生产请求路径的最终认证快照会被 `ResolveTarget()` 覆盖（`internal/gateway/gateway.go:779-787`），但这不改变前置 `Resolve()` 已使用摘要的事实，也不覆盖探测路径。

判定：`CONFIRMED`——运行时读取存在跨 Endpoint 选择风险；与 schema 注释“认证时不得跨 Endpoint 串用”（`internal/store/schema/canonical.sql:87-88`）矛盾。最终 Gateway 认证是否一定使用错误行需结合具体调用路径；静态证据见 `G0-REALM-P1-10`。

### 2.3 目标精确读取 `StorePolicy.ResolveTarget()`

`internal/store/policy.go:108-170`：

```sql
SELECT ...
FROM source_endpoints e
JOIN source_realm_policy p ON p.endpoint_id=e.id AND p.host=?
WHERE e.node_id=? AND e.origin=? AND e.enabled=1
```

- 先按 `target` 的 `endpoint.FromURL()` 得到规范化 origin（`:121-124`），再用 `e.origin=?` 精确匹配（`:132-133`）。
- 不匹配、Endpoint disabled、无策略均返回 `ErrPolicyMissing`（`:135-137`）。
- 这是基线中唯一满足“目标 Endpoint 精确绑定”的 Realm 读取实现。
- 但退役行 origin 带 `#retired-...` 后缀（`internal/store/endpoints.go:236-237`），正常 target 不会匹配；`enabled=1` 也挡掉退役行。
- `ResolveTarget()` 的 `sourceID <= 0` 分支直接回退 `Resolve()`（`:111-113`），官方路径不受影响。

判定：`CONFIRMED`；该实现与任务书 §3.8.6 的明文例外方向一致，但不等于 Endpoint 级 CRUD/摘要已经统一。

### 2.4 集合读取 `ListRealmPolicies()`

集合读取的独立子查询和 `endpoint_id`/`reason` 缺失详见 `realm-summary-audit.md`。本文只记录对 Realm 语义的影响：

- 四个独立子查询都从 `source_realm_policy` 开始 JOIN `source_endpoints`（`internal/store/policy.go:640-647`），同样会跳过“首选 Endpoint 无策略行”的情况；
- 没有 `enabled`/退役过滤；
- 因此集合摘要可能显示一个非首选/禁用/退役 Endpoint 的 Realm；
- 但 Node 行本身不会被丢弃：`FROM source_host_caps c JOIN sources s` 后每行都 `append`，`Policy` 可为 `nil`（`internal/store/policy.go:648-651`、`:667-677`）。

判定：`CONFIRMED`（策略来源错误风险）；“Node 行因无策略被丢弃”为 `CONTRADICTION`（代码没有丢行）。

### 2.5 读取路径矩阵

| 读取路径 | 起点 | Endpoint 过滤 | 退役过滤 | 返回策略来源 | 判定 |
|---|---|---|---|---|---|
| `GetRealmPolicy()` | `source_realm_policy` JOIN endpoint | 无 | 无 | 排序最高的有策略行 | 不符合 §3.8.7/§3.8.9 |
| `StorePolicy.Resolve()` | `source_realm_policy` JOIN endpoint | 无 | 无 | 排序最高的有策略行 | 不符合 §3.8.9 |
| `ListRealmPolicies()` | 四个策略子查询 | 无 | 无 | 各字段排序最高的有策略行 | 不符合 §3.8.9 |
| `ResolveTarget()` | endpoint JOIN policy | `enabled=1` + origin 精确 | 通过 origin/`enabled` 间接排除 | 实际 target Endpoint | 符合目标绑定方向 |
| `Authenticator.Do()`（Probe） | 调 `Resolve()` | 无 | 无 | Node 摘要 | 不符合 Endpoint 绑定 |

代码锚点：`internal/store/policy.go:63-69`、`:128-133`、`:214-218`、`:640-647`；`internal/v2auth/auth.go:193-216`。

## 3. Realm 写入路径

### 3.1 `setRealmPolicyTx()` 的 fan-out

`internal/store/policy.go:307-352`：

```sql
SELECT id FROM source_endpoints WHERE node_id=? ORDER BY id
```

- 没有 `enabled=1`、没有 tombstone 过滤（`:308`）。
- 对每个 ID 执行 `INSERT ... ON CONFLICT(endpoint_id,host) DO UPDATE`，`bump=true` 时 `policy_gen=policy_gen+1`（`:331-340`）。
- 因此会同时改写：
  - 当前 enabled 的 Endpoint；
  - disabled 但仍未退役的 Endpoint；
  - 已退役、origin 已带 `#retired-...` 的 Endpoint。
- 任务书 `:405-408` 要求“Endpoint 退役：其 Realm 行仍属于旧 Endpoint ID，保留为历史/审计数据”“禁止把旧 Endpoint 的 Realm 行迁移、重绑或复制到另一个既有 Endpoint”。基线这里是原地覆盖历史行，既不是保留，也不是复制到新 ID。
- `len(ids)==0` 直接返回 `nil`（`:326-328`）。`SetRealmPolicy()` 随后仍会更新 Host cap、健康、恢复、事件并 `COMMIT`（`:269-300`）；`AddSource()` 也会继续写事件和提交（`internal/store/store.go:649-658`）。调用方无法从返回值区分“写了 N 行”与“0 行跳过”。

判定：`CONFIRMED`；与任务书 `:405-408`、`:602`、`:1967` 矛盾。

### 3.2 `SetRealmPolicy()` 的事务与副作用

| 任务书要求 | 基线行为 | 判定 | 锚点 |
|---|---|---|---|
| `BEGIN IMMEDIATE`，同一 `*sql.Conn` | `s.db.Begin()`，`*sql.Tx` | `CONTRADICTION` | `internal/store/policy.go:240`；任务书 `:818` |
| 只改目标 `(endpoint_id, host)` | Node×Host fan-out 到全部 Endpoint | `CONTRADICTION` | `internal/store/policy.go:269`、`:307-350` |
| Node 未退役 | 只拒绝 `archived`；不检查 `retired` | `CONTRADICTION` | `internal/store/policy.go:247-262`；任务书 `:805` |
| Host cap 存在 | 检查存在，但不检查 `enabled` | `CONTRADICTION`（只满足存在性） | `internal/store/policy.go:263-268` |
| `enabled` 保持原值 | 强制 `enabled=1` | `CONTRADICTION` | `internal/store/policy.go:275-277`；任务书 `:809`、`:848` |
| 目标 Endpoint `allow_plain_http` 决定 HTTP 例外 | 用 `sources.base_url` 派生；不读 Endpoint 的 `allow_plain_http` | `CONTRADICTION` | `internal/store/policy.go:247-256`、`:512-518`；任务书 `:875-877` |
| 写入 bump `policy_gen` | 全部 Endpoint 行各自 +1 | `CONTRADICTION`（目标错误） | `internal/store/policy.go:331-340` |
| 清 `source_health_scope` | 删除 Node×Host 行 | `CONTRADICTION`（范围/方法不符，但副作用存在） | `internal/store/policy.go:279-282` |
| 清 docker/ghcr `source_health` | 存在 | `CONTRADICTION`（仅 Node 级 Host） | `internal/store/policy.go:283-291` |
| 重置 `registry_host_recovery` | 存在 | `CONTRADICTION`（Node 级而非目标 Endpoint 触发的粗粒度） | `internal/store/policy.go:292-296` |
| 写 `source_events` | 存在，Node 级一条 | `CONTRADICTION`（缺 Endpoint ID/策略代次明细） | `internal/store/policy.go:297`、`:354-358` |
| COMMIT 后 `InvalidateSource` | API 只调 `Engine.Changed()` | `CONTRADICTION` | `internal/api/policy.go:95`、`:108`；`internal/runner/runner.go:126-145`；任务书 `:854` |
| Endpoint `gen` bump / 在途票据失效 | 未 bump Endpoint `gen` | `CONTRADICTION` | `internal/store/policy.go:269-300` |

补充事实：

- `SetRealmPolicy()` 的输入没有 `endpoint_id`，也没有 `expected_policy_gen`；API 请求体只有 `primary_realm`、`extra_realms`（`internal/api/policy.go:81-89`）。
- `SetRealmPolicy()` 的 `source_host_caps.enabled=1` 发生在其前置 `GetSourceHost` 检查通过之后；由于 `GetSourceHost` 返回 disabled 行（`internal/store/hostcaps.go:298-321`），旧 API 可以编辑 disabled Host 并把其重新启用。
- `SetRealmPolicy()` 的 HTTP 例外只看 `sources.base_url`：`sourcePlainOrigin()` 解析 base URL 的 scheme，不读取 `allow_plain_http`（`internal/store/policy.go:510-518`）。这与任务书 `:875-887` 的四项 AND 条件不一致。

判定：`CONFIRMED` 全部代码事实；除“Host cap 存在性/健康清理/恢复重置/事件写入存在”外，其余关键契约均为 `CONTRADICTION`。

### 3.3 `DeleteRealmPolicy()`

`internal/store/policy.go:716-742`：

```sql
DELETE FROM source_realm_policy
WHERE host=? AND endpoint_id IN (SELECT id FROM source_endpoints WHERE node_id=?)
```

- 删除该 Node 下所有 Endpoint 的该 Host 策略行，没有 `enabled`/退役过滤（`:726-727`）。
- 只写 `recordPolicyChangeTx()`（`:738-740`），没有：
  - `source_host_caps` 的 `effective_status`/`registry_path_mode` 重置；
  - `source_health_scope` 清理；
  - `source_health`（docker/ghcr）清理；
  - `registry_host_recovery` 重置；
  - Endpoint `gen` bump；
  - `Engine.InvalidateSource()`。
- 不查 `sources`，不校验 `archived`/`retired`；handler 的非 GET 分支会先 `GetSource`/`GetSourceHost`（`internal/api/policy.go:59-68`），但 Store 方法本身没有这些校验。
- `n==0` 返回 `ErrPolicyMissing`（`:735-737`），handler 映射 404（`internal/api/policy.go:101-104`）。

判定：`CONFIRMED`；与任务书 `:858`（“目前只删策略行和写事件，没有上述健康/能力/恢复副作用；Endpoint 级 DELETE 必须补齐，不能复用该旧方法”）逐字对应。

### 3.4 Endpoint 级写入

基线不存在 Endpoint 级 Realm 写入：

- 路由只有 `/api/policies` 与 `/api/policies/{id}`（`internal/api/api.go:244-245`）；
- Endpoint 子路由只处理 `diagnostics`、`enabled`、`preferred`，没有 `realm-policy`（`internal/api/endpoints.go:105-161`）；
- `PUT /api/sources/{id}/endpoints` 批量入口不存在；`sourceEndpoints` 在 `len(parts)==2` 时只允许 GET/POST（`internal/api/endpoints.go:31-75`）；`len(parts)==3` 只允许 DELETE（`:87-100`）。

因此“Endpoint 级写入是否补齐全部副作用且不复活 disabled Host”这一问的基线答案是：入口不存在，无法满足；旧 Node 级写入反而会复活 disabled Host（`internal/store/policy.go:275-277`）。

判定：`CONTRADICTION`（缺少 Endpoint 级入口）；新增 `G0-REALM-P1-08`。

### 3.5 其他 Realm 写入点

| 写入点 | 事务形态 | Realm 行为 | 判定/锚点 |
|---|---|---|---|
| `AddSource()` | `s.db.Begin()` | 对每个 Endpoint 写硬编码 Host 集合的策略；在 caps 之前 | `CONTRADICTION`；`internal/store/store.go:539`、`:645-688` |
| `AddSourceHost()` | `beginImmediate()` | caps 后对全部 Endpoint 写目标 Host 策略；含退役行 | 事务方向正确，fan-out 错误；`internal/store/hostcaps.go:411-459` |
| `RemoveSourceHost()` | `beginImmediate()` | 删除目标 Host 全部 Endpoint 策略，清健康/恢复 | 方向正确；`internal/store/hostcaps.go:503-571` |
| `SetRepoHost()` / `withSourceLive()` | `s.db.Begin()` | 归属变更时删除非保留 Host 的策略行；无退役过滤 | `CONTRADICTION`；`internal/store/host.go:79-110`、`:375-397` |
| `ReplaceEndpoint()` | `beginImmediate()` | 旧 Endpoint 策略复制到新 ID；多旧同 Host 冲突 | `CONTRADICTION`；`internal/store/host.go:232-277` |
| `MergeNodes()` | `beginImmediate()` | 逐来源 Endpoint 复制；冲突检测覆盖不完全 | 部分符合；`internal/store/merge.go:78-102`、`:375-431` |

## 4. Realm 继承路径

### 4.1 `AddEndpoint()`

`internal/store/endpoints.go:209-219`：

```sql
INSERT INTO source_realm_policy(endpoint_id,host,primary_realm,extra_realms,policy_gen,updated_at)
SELECT ?,host,primary_realm,extra_realms,policy_gen,?
FROM source_realm_policy
WHERE endpoint_id=(SELECT id FROM source_endpoints
                   WHERE node_id=? AND id<>? ORDER BY preferred DESC,id LIMIT 1)
```

事实：

- 子查询从 `source_realm_policy` 开始，所以只会在“有策略行”的 Endpoint 中选；`preferred DESC,id` 没有 `enabled`/tombstone 过滤（`:215-216`）。
- 如果 Node 只有一个新 Endpoint（零 Endpoint Node 创建第一个），子查询无行，`INSERT ... SELECT` 写 0 行，但 `AddEndpoint()` 仍 `Commit` 并返回 ID（`:220-224`）。
- 没有调用 `v2auth.DefaultRealmsFor()`，也没有读取 `source_host_caps` 枚举 Host（`:211-219`）。
- INSERT 不含 `allow_plain_http`（`:198-201`），因此新行取 Schema 默认 0；这与任务书 `:427` 的 AddEndpoint 0/0 契约一致，但不能弥补 Realm 缺失。
- 配额 `count(*)` 包含 tombstone（`:183-188`），与任务书 `:661-663` 矛盾。

判定：继承来源错误（`CONTRADICTION`），零 Endpoint 首建成功但无 Realm（`CONTRADICTION`），allow_plain 默认 0（符合任务书 `:427`）。

### 4.2 `AddSource()`

`internal/store/store.go:637-655`：

- Host 集合为 `map[string]bool{"docker.io": true, "ghcr.io": true}` 加 `x.RepoHost`（`:645-648`），不是 `source_host_caps`。
- 对每个 Host 调 `policySeedForSource()`（`:650`），再 `setRealmPolicyTx(tx, id, ph, primary, extra, false)`（`:651`）。
- `policySeedForSource()` 对已知 Host 使用 `v2auth.DefaultRealmsFor()`，对未知 Host 使用 BaseURL origin（`internal/store/policy.go:379-412`）。这与任务书 `:456-467` 的统一默认来源方向部分重合，但不是“按 `source_host_caps` 枚举 + 首选快照”的统一 helper。
- `source_host_caps` 在 Realm 写入之后才 upsert（`internal/store/store.go:661-688`），违反任务书 `:575` 的固定顺序。
- 零 Endpoint 时 `setRealmPolicyTx()` 返回 nil（`internal/store/policy.go:326-328`），`recordPolicyChangeTx()` 仍写事件（`internal/store/store.go:656-658`），`AddSource()` 返回成功并提交；没有 `skipped_no_endpoint` 派生结果。

判定：`CONTRADICTION`（事务形态、顺序、Host 集合来源、零 Endpoint 成功语义均不符）。

### 4.3 `ReplaceEndpoint()`

`internal/store/host.go:232-277`：

- 读取 `SELECT id FROM source_endpoints WHERE node_id=? AND enabled=1 ORDER BY id`（`:233`），即所有 enabled 旧 Endpoint。
- 新建一个 Endpoint（`:255-258`），`preferred=1`。
- 对每个旧 ID 执行 `INSERT ... SELECT ... FROM source_realm_policy WHERE endpoint_id=?`（`:266-272`），目标都是同一个 `newID`。
- 若两个旧 Endpoint 对同一 Host 都有策略行，第二次 INSERT 触发 `PRIMARY KEY(endpoint_id, host)` 冲突（`internal/store/schema/canonical.sql:89-96`），整笔事务回滚（在 `beginImmediate` 中，`:212`、`:292`）。
- 旧 PATCH 地址分支仍可达：`internal/api/api.go:990-991` 比较 `newBase != cur.BaseURL` 后调用 `Engine.ChangeEndpoint()`；`internal/runner/manage.go:89-95` 再调 `Store.ReplaceEndpoint()`。因此多 Endpoint Node 通过旧 PATCH 改址会被压缩为单 Endpoint，且可能主键冲突。

判定：`CONTRADICTION`（任务书 `:536`、`:723-724`、`:739` 已直接点名此缺陷）。

### 4.4 `MergeNodes()`

`internal/store/merge.go:375-431`：

- 只读取来源 Node 的 `enabled=1` Endpoint（`:356-359`）。
- 新 Endpoint `preferred=0`，保留目标 Node 原 preferred（`:404-407`）。
- 复制来源 Endpoint 的 Realm 行到新 ID（`:415-420`），并复制 `allow_plain_http` 原值（`:404-407`）；与任务书 `:752-753` 一致。
- 但 `keepCount := count(*)` 含 tombstone（`:384-402`），与 `:759` 矛盾。
- 冲突检测 `readHostVerdicts()` 的 Realm 查询为 `ORDER BY p.host,e.id`，同一 Host 多个 Endpoint 时后写覆盖前写（`:87-102`）；没有 `enabled`/退役过滤，也没有按 preferred 选 Endpoint。这样只要最后一个 Endpoint 与目标一致，前面不一致的 Realm 可能未被发现。

判定：复制路径基本符合；冲突检测与配额不符合（`CONTRADICTION`）。

## 5. §6.5 Realm 条目回答

| 任务书行 | 问题 | 结论 | 证据 |
|---|---|---|---|
| `:1924` | Realm 读取、写入和继承 | 读取存在跨 Endpoint/退役行回退；写入为 Node×Host fan-out；继承来源不从 preferred 快照、无默认策略；均不满足 §3.1/§3.8 | `internal/store/policy.go:63-69`、`:214-218`、`:307-350`；`internal/store/endpoints.go:211-219` |
| `:1936` | `setRealmPolicyTx()` 是否对全部 Endpoint（含退役行）fan-out | `CONFIRMED`：是，SELECT 无过滤 | `internal/store/policy.go:308`、`:331-345` |
| `:1936` | `GetRealmPolicy()` 是否可能返回退役行 | `CONFIRMED`：是；还可能返回 disabled/非 preferred，且在 preferred 无策略行时静默回退 | `internal/store/policy.go:214-218` |
| `:1937` | `SetRealmPolicy()` 是否仍用普通 `db.Begin()` | `CONFIRMED`：是 | `internal/store/policy.go:240` |
| `:1937` | 是否仍执行 `source_host_caps.enabled=1`、健康清理、恢复重置、事件写入 | `CONFIRMED`：四项均存在；`enabled=1` 非法复活 disabled Host | `internal/store/policy.go:275-299` |
| `:1937` | Endpoint 级写入是否补齐全部副作用且不复活 disabled Host | `CONTRADICTION`：Endpoint 级入口不存在；旧 Node 级写入会复活 disabled Host | `internal/api/endpoints.go:105-161`；`internal/store/policy.go:275-277` |
| `:1938` | `DeleteRealmPolicy()` 是否仍按 Node×Host 删除全部 Endpoint 行 | `CONFIRMED`：是，含退役行 | `internal/store/policy.go:726-727` |
| `:1938` | 是否缺少健康/能力/恢复副作用 | `CONFIRMED`：是 | `internal/store/policy.go:738-741` |
| `:1939` | API 是否存在按 Endpoint 编辑 Realm 的入口 | `CONTRADICTION`：不存在 | `internal/api/api.go:244-245`；`internal/api/endpoints.go:105-161` |
| `:1939` | `internal/api/policy.go` 是否仍调用 Node 级 `SetRealmPolicy()` | `CONFIRMED`：是 | `internal/api/policy.go:91` |
| `:1939` | 旧 `/api/policies/{id}` 的 PUT/PATCH/DELETE 是否仍可执行 | `CONFIRMED`：是；且 UI 仍调用 | `internal/api/policy.go:81-110`；`internal/api/web/settings.html:530`、`:544` |
| `:1940` | Endpoint 级 Realm 错误码、Endpoint 归属、退役、Host cap、`expected_policy_gen` 是否在事务内校验 | `CONTRADICTION`：错误码/`expected_policy_gen` 全无；无 Endpoint 归属/退役校验；Host cap 只查存在不查 `enabled`；校验在 `*sql.Tx` 普通事务内 | `internal/api/policy.go:81-110`；`internal/store/policy.go:240-268`；全仓 `internal` 搜索 `realm_endpoint_not_found`/`expected_policy_gen` 为 0 命中 |
| `:1960` | 是否存在普通 `db.Begin()` | `CONFIRMED`：`SetRealmPolicy()`、`DeleteRealmPolicy()`、`AddSource()`、`AddEndpoint()` 等均使用 | `internal/store/policy.go:240`、`:721`；`internal/store/store.go:539`；`internal/store/endpoints.go:169` |
| `:1961` | 是否将 `MaxOpenConns(1)` 当成事务保证 | `CONFIRMED`：代码以单连接池作为稳定性注释；任务书明确禁止依赖 | `internal/store/store.go:219-223`；任务书 `:646`、`:651` |
| `:1965` | `ReplaceEndpoint()` 复制多个旧 Endpoint 同 Host Realm 是否触发主键冲突 | `CONFIRMED`：会；同一 `newID` 逐行复制，PK 为 `(endpoint_id,host)` | `internal/store/host.go:266-272`；`internal/store/schema/canonical.sql:89-96` |
| `:1967` | 零 Endpoint Node 的第一个 Endpoint 创建时 Realm 初始化是否被错误标记为成功 | `CONFIRMED`：是；无策略行仍返回成功；`setRealmPolicyTx()` 0 Endpoint 返回 nil | `internal/store/endpoints.go:211-224`；`internal/store/policy.go:326-328` |

## 6. 发现清单

### P0

#### G0-REALM-P0-01 旧 Node 级写入口仍生产可达，fan-out 覆盖独立策略并复活 disabled Host

- 事实：`/api/policies/{id}` 的 PUT/PATCH/DELETE 仍注册（`internal/api/api.go:244-245`），handler 仍调用 Node 级 `SetRealmPolicy()`/`DeleteRealmPolicy()`（`internal/api/policy.go:91`、`:100`）；`SetRealmPolicy()` 对全部 Endpoint 写同一策略（`internal/store/policy.go:269`、`:307-350`），并强制 `source_host_caps.enabled=1`（`:275-277`）。UI 仍使用旧接口（`internal/api/web/settings.html:530`、`:544`）。
- 影响：一次旧 API 写请求可覆盖同一 Node 下所有 Endpoint 的独立 Realm 策略；退役行的历史策略被改写；disabled Host 被静默重新启用。属于授权状态破坏，非单纯展示问题。
- 任务书：`:406-408`、`:766`、`:809`、`:848`、`:892-894`。
- 判定：`CONTRADICTION`；P0。

### P1

#### G0-REALM-P1-01 `GetRealmPolicy()` 可返回退役/禁用/非首选行，且不能表达“首选无策略”

- 事实与影响：见 §2.1。policy-first + `LIMIT 1` 会跳过首选缺失，返回其他有策略行；API 仍 404，无 `endpoint_id`/`reason`。
- 任务书：`:891`、`:946`、`:951`、`:955`。
- 判定：`CONTRADICTION`；P1。

#### G0-REALM-P1-02 `setRealmPolicyTx()` 改写退役行，0 Endpoint 时静默成功

- 事实：SELECT 无过滤（`internal/store/policy.go:308`）；循环 upsert 含退役行（`:331-345`）；0 行返回 nil（`:326-328`）。调用方 `SetRealmPolicy()`/`AddSource()` 仍提交并写事件（`:269-300`；`internal/store/store.go:649-658`）。
- 影响：退役 Realm 审计历史被覆盖；零 Endpoint 场景产生“成功”假象。
- 任务书：`:405-408`、`:602`、`:1967`。
- 判定：`CONTRADICTION`；P1。

#### G0-REALM-P1-03 `SetRealmPolicy()` 事务与 HTTP 例外不符合 Endpoint 级契约

- 事实：普通 `db.Begin()`（`:240`）；HTTP 例外取 `sources.base_url`（`:247-256`、`:512-518`）；不 bump Endpoint `gen`；API 仅 `Changed()`（`internal/api/policy.go:95`、`:108`）。
- 影响：无法与 Endpoint 生命周期写入串行化；HTTP Realm 可能被 Node 级 base_url 错误授权；在途票据不失效。
- 任务书：`:643`、`:818-824`、`:871-887`、`:854`。
- 判定：`CONTRADICTION`；P1。

#### G0-REALM-P1-04 `DeleteRealmPolicy()` 删除所有 Endpoint 且缺少健康/能力/恢复副作用

- 事实：`internal/store/policy.go:726-727` 删除 Node×Host 全部行；`:738-741` 只写事件；无 caps/health/recovery/gen/cache。
- 影响：Endpoint 级独立策略被整体删除；旧 Host 结论不会被失效，后续可能沿用旧健康/恢复状态。
- 任务书：`:858`。
- 判定：`CONTRADICTION`；P1。

#### G0-REALM-P1-05 `AddEndpoint()` 继承来源任意，且零 Endpoint 首建无 Realm 仍成功

- 事实：policy-first 子查询（`internal/store/endpoints.go:211-217`）不过滤 enabled/preferred/退役；无默认策略；首建 0 行仍提交（`:220-224`）；配额含 tombstone（`:183-188`）。
- 影响：新 Endpoint 可能复制 disabled/退役 Endpoint 的 Realm；零 Endpoint Node 的首个 Endpoint 无策略但 UI 收到成功。
- 任务书：`:412-415`、`:456-467`、`:601-603`、`:659-670`、`:1967`。
- 判定：`CONTRADICTION`；P1。

#### G0-REALM-P1-06 `AddSource()` 使用普通事务、Realm 先于 caps、Host 集合硬编码

- 事实：`s.db.Begin()`（`internal/store/store.go:539`）；Realm 循环 `:649-655`；caps `:661-688`；Host 集合 `:645-648`；零 Endpoint 仍写事件 `:656-658`。
- 影响：与任务书固定顺序不符；后续 Host 集合来源可能与 caps 分叉；零 Endpoint 策略初始化失败被掩盖。
- 任务书：`:575`、`:442-454`、`:602`、`:1960-1961`。
- 判定：`CONTRADICTION`；P1。

#### G0-REALM-P1-07 `ReplaceEndpoint()` 多旧 Endpoint 同 Host Realm 复制会主键冲突并压缩集合

- 事实：`internal/store/host.go:233` 读全部 enabled 旧 ID；`:255-258` 新建一个；`:266-272` 逐旧 ID 复制到同一新 ID；`PRIMARY KEY(endpoint_id,host)` 冲突（schema `:89-96`）。旧 PATCH 仍调用 `Engine.ChangeEndpoint()` → `ReplaceEndpoint()`（`internal/api/api.go:990-991`；`internal/runner/manage.go:89-95`）。
- 影响：多 Endpoint Node 改址被压缩为单 Endpoint；同 Host 多策略时整笔失败。
- 任务书：`:536`、`:723-724`、`:739`。
- 判定：`CONTRADICTION`；P1。

#### G0-REALM-P1-08 Endpoint 级 Realm CRUD 与目标校验/错误码缺失，旧 Node 级写仍执行

- 事实：无 `/api/sources/{id}/endpoints/{endpoint_id}/realm-policy` 路由；Endpoint 子路径仅 diagnostics/enabled/preferred（`internal/api/endpoints.go:105-161`）；旧 `policyItem` 仍执行 PUT/PATCH/DELETE（`internal/api/policy.go:81-110`），全部错误 400；无 `expected_policy_gen`、`realm_endpoint_not_found`、`realm_endpoint_retired`、`realm_host_not_in_caps`、`realm_policy_gen_conflict`、`legacy_policy_endpoint_required`（`internal` 搜索 0 命中）。
- 影响：调用方无法按 Endpoint 编辑；旧入口无法被 409 拒绝；Endpoint 归属/退役/代次校验全部缺失。
- 任务书：`:764-910`、`:1939-1940`。
- 判定：`CONTRADICTION`；P1。

#### G0-REALM-P1-09 集合摘要/单项摘要/运行时摘要规则不统一

- 事实：`GetRealmPolicy()` 404（`:71-75`）、`ListRealmPolicies()` 四个独立子查询（`:640-647`）、`Resolve()` 独立 SQL（`:63-69`）、`ResolveTarget()` 目标精确（`:128-133`）。`ListRealmPolicies()` 无 `endpoint_id`/`reason`，无法区分 `no_preferred_enabled_endpoint` 与 `realm_policy_missing`；多 preferred 静默 `LIMIT 1`；单 Node 摘要仍 404。
- 影响：同一 Node×Host 在不同入口显示/使用不同 Realm；并发异常 preferred 无 `realm_preferred_conflict`。
- 任务书：`:891`、`:921-927`、`:943-958`、`:1948-1949`。
- 判定：`CONTRADICTION`；P1。

#### G0-REALM-P1-10 探测路径用 Node 摘要 `Resolve()`，跨 Endpoint 选择 Realm

- 事实：`Authenticator.Do()` 调 `resolver.Resolve(ctx, sourceID, host)`（`internal/v2auth/auth.go:194`）；Probe 调用点为 `internal/probe/registryhost.go:277`、`:308`；`Resolve()` policy-first（`internal/store/policy.go:63-69`）。`ResolveTarget()` 仅 Gateway 请求路径使用（`internal/gateway/gateway.go:781`）。
- 影响：多 Endpoint Node 的探测可能使用非探测 Endpoint/退役 Endpoint 的 Realm 白名单；是否实际发送凭据取决于探测 Endpoint 与摘要选中行，静态无法证明所有运行时分支（`UNVERIFIED` 部分）。Gateway 生产请求最终快照由 `ResolveTarget()` 覆盖（`:779-787`），不在此项内。
- 任务书：`:921-927`、`:955-956`；schema 注释 `internal/store/schema/canonical.sql:87-88`。
- 判定：`CONFIRMED`（选择逻辑）；运行时影响 `UNVERIFIED`；P1。

### P2

#### G0-REALM-P2-01 `MergeNodes()` 冲突检测只保留同 Host 最后一个 Endpoint 的 Realm

- 事实：`internal/store/merge.go:87-102` 按 `p.host,e.id` 排序并覆盖 `hostVerdict.realmPrimary/realmExtra`；无 enabled/退役过滤。
- 影响：同 Host 多 Endpoint 策略不一致时，前面的差异可能未被发现；退役行也可能参与冲突判断。
- 任务书：`:750`、`:958`。
- 判定：`CONTRADICTION`；P2。

#### G0-REALM-P2-02 API 审计缺少 Endpoint ID/策略代次，UI 仍调用旧写接口

- 事实：`policyAuditDetail()` 只记录 Host、旧/新 Realm 串（`internal/api/policy.go:135-152`）；事件为 Node 级（`internal/store/policy.go:354-358`）；`settings.html:530`、`:544` 仍 PUT/DELETE 旧接口。
- 影响：无法按 Endpoint 追溯策略变更；旧入口持续暴露。
- 任务书：`:852-853`、`:894`。
- 判定：`CONTRADICTION`；P2。

#### G0-REALM-P2-03 单项 GET 不校验归档/退役 Node

- 事实：`policyItem` GET 分支不执行 `GetSource`（`internal/api/policy.go:59-80`）；`GetRealmPolicy()` 不 JOIN `sources`（`internal/store/policy.go:214-218`）。
- 影响：归档 Node 的 Realm 仍可按 ID 读取；与 §3.8.2 的 Node 状态校验不一致。
- 任务书：`:805-806`。
- 判定：`CONTRADICTION`；P2。

#### G0-REALM-P2-04 `SetRepoHost()` 的 `withSourceLive()` 仍用普通事务删除 Realm

- 事实：`internal/store/host.go:375-397` 使用 `s.db.Begin()`；归属变更时 `:93-110` 删除非保留 Host 的策略行，无退役过滤。
- 影响：Realm 写入存在另一条未纳入 §3.3 正式入口的普通事务路径。
- 任务书：`:548-571`（正式入口登记）、`:1960`。
- 判定：`CONTRADICTION`；P2。

#### G0-REALM-P2-05 无统一的 tombstone/active 谓词，多个计数与读取各自为政

- 事实：`AddEndpoint()` 用 `count(*)`（`internal/store/endpoints.go:183-188`）；`AddSource()` 用 `count(*)`（`internal/store/store.go:611-615`）；`MergeNodes()` 用 `count(*)`（`internal/store/merge.go:384-386`）；Realm 读取无退役过滤（`internal/store/policy.go:63-69`、`:214-218`、`:308`、`:640-647`）。生产代码没有集中 helper。
- 影响：tombstone 参与配额/摘要/策略解析，且不同入口退役识别不一致。
- 任务书：`:664-666`、`:956`。
- 判定：`CONTRADICTION`；P2。

## 7. 未决/未验证

- `UNVERIFIED`：探测路径在具体运行时是否总会把非首选 Endpoint 作为探测目标；本次只证明 `Authenticator.Do()` 不接收 Endpoint ID，实际影响取决于调用方。
- `UNVERIFIED`：SQLite 在 `MaxOpenConns(1)` 下普通事务与 `BEGIN IMMEDIATE` 的实际锁行为差异；本次不做运行时并发测试，按任务书 `:651` 视为不能作为事务证明。
- `UNVERIFIED`：`SetRealmPolicy()` 在旧 UI 之外的第三方调用方是否存在；本次只核对仓库内调用点（`internal/api/policy.go:91`、`:100` 及测试）。
