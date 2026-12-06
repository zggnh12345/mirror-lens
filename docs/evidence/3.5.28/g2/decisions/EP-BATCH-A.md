# EP-BATCH 独立顾问 A 决策报告

- 基线：HEAD `96753a43601f30251e076709de4054a60cb05041`，工作树 `/opt/data/cache/scratch/3.5.27-impl`（干净，未改项目、未提交）。
- 权威契约：`docs/drafts/3.5.28-r28/3.5.28-版本总任务书-R0.28.md` §3.2(:504-557)、§3.3(:563-676)、§3.9(:986-1032)、§14 EP-002/006/007/008/009(:2635-2642)；`docs/3.5.28-ui-fixes.md` §4(:590-604)。
- 回源文件：`internal/store/endpoint_batch.go`、`internal/api/endpoints.go`。
- 裁定：六项缺陷全部在代码中复现，均为 G2 实施缺口，非文档口径问题。建议采纳“一个事务结果结构体 + 一个共享 Realm 种子 helper”的最小修复；不采纳把 enabled/preferred 交给缺省值推断的兼容做法。

## 1. 根因（file:line）

| # | 缺陷 | 根因位置 | 事实 |
|---|---|---|---|
| 1 | EndpointUpdate 缺 enabled/preferred | `internal/store/endpoint_batch.go:52-56`；`:163-205`；`:234-241`；`internal/api/endpoints.go:42-45` | 请求结构只有 ID/URL/SNI。新建行硬编码 `enabled=1`、首行自动 `preferred=1`（`:198-201`），保留行注释明确“不改 Origin/enabled/preferred”（`:175`），没有 preferred⇒enabled、至多一个 preferred、gen 只按实际变化递增的校验。`hasActivePreferred()` 的自动首选与 EP-009 方案 A（首个 Endpoint 可 disabled、不自动首选）冲突。 |
| 2 | 批量 Realm 种子未按 preferred | `internal/store/endpoint_batch.go:115-118`、`:129-131` | 查询在全部 enabled 未退役 Endpoint 上 `ORDER BY e.preferred DESC,e.id`，按 host 首个命中即写入（`seeds[h]` first-wins）。首选 Endpoint 缺某 Host 策略时会退回到其它 enabled Endpoint 的Realm，违反 R0.28:461“不从其他 Endpoint 随机取值”与 EP-002“仅从当前 preferred+enabled+未退役 Endpoint 快照”。也没有显式单行“当前首选”选择。 |
| 3 | 未覆盖所有 source_host_caps | `internal/store/endpoint_batch.go:113-137`、`:214-221` | 种子集合完全来自 `source_realm_policy` join，全文件未查询 `source_host_caps`。有 caps 行但无策略的 Host（含 `enabled=0` 的 Host）在新 Endpoint 上没有 Realm 行，违反 R0.28:463-477 与 EP-006。 |
| 4 | 未 DefaultRealmsFor / 未 fail closed | `internal/store/endpoint_batch.go:214-221`（整段无 `v2auth` import） | 无可继承策略的 Host 被静默跳过，既不调用 `v2auth.DefaultRealmsFor(host)`，也没有 `realm_policy_missing` 失败路径，违反 R0.28:479-502（EP-002/006 已批准）与 R0.28:642-644（一次计算、逐 Endpoint 写行）。 |
| 5 | 未保留 policy_gen | `internal/store/endpoint_batch.go:113`、`:115`、`:215-218` | `realmSeed` 只有 primary/extra；SELECT 未取 `p.policy_gen`；INSERT 把 `policy_gen` 写死为 `1`。违反 R0.28:489（继承快照保留源 `policy_gen`，仅默认种子为 1）。 |
| 6 | API 响应缺 routable/base_url_mirror/policy_initialization | `internal/api/endpoints.go:40`、`:70`；`internal/store/endpoint_batch.go:69`、`:226-231` | GET 只返回 `{source_id,endpoints}`，PUT 只返回 `{ok,endpoints}`。Store 只返回 `([]Endpoint,error)`，拿不到退役 ID、`routable`、`base_url_mirror`、`policy_initialization`（含 `skipped_no_endpoint`），违反 R0.28:548/551/556、§3.9(:990-1004) 与 UI 修复文档 :604。 |

## 2. 最小修复（按依赖顺序落地）

1. **请求字段**：`EndpointUpdate` 增加 `Enabled *bool` / `Preferred *bool`（用指针以区分“显式 false”和“未提交”）；`api/endpoints.go` PUT 在 `io.ReadAll` 后校验两者非 nil，否则 400（机器可读 `field`）。不再用缺省值推断（R0.28:542）。
2. **状态机并入同一 `BEGIN IMMEDIATE`**（入口 `endpoint_batch.go:71` 已有，所有读写入继续使用同一个 `conn`）：
   - 终态校验：`preferred=1 && enabled=0` 拒绝；preferred 计数 >1 拒绝；新增 `ErrEndpointPreferredRequiresEnabled` / `ErrEndpointMultiplePreferred`，在 `endpointErrStatus()`（`api/endpoints.go:331-341`）映射 400。
   - 保留行（ID>0）：与 `active` 快照逐字段比较，任一 enabled/preferred/SNI 实际变化才 `gen=gen+1`（单条 UPDATE，一次提交只 bump 一次）；停用清 preferred，启用不恢复 preferred；旧、新 preferred 两端分别 bump。删除 `:175` 的禁止性注释。
   - 新建行：直接写入请求给的 enabled/preferred；**删除** `:198-201` 的 `hasActivePreferred` 自动首选及 `:234-241` 的 helper（EP-009 方案 A）。
   - `allow_plain_http` 保持默认 0（EP-008），不得顺手改。
3. **Realm 种子 helper**（新增 `internal/store/realm_seed.go`，只接受 `*sql.Conn`，不自开事务）：
   - 当前首选单行：`SELECT id FROM source_endpoints WHERE node_id=? AND enabled=1 AND preferred=1 AND instr(origin,'#retired-')=0 ORDER BY id LIMIT 1`；没有首选则继承集合为空，**不回退到其它 Endpoint**。
   - 继承：`SELECT host,primary_realm,extra_realms,policy_gen FROM source_realm_policy WHERE endpoint_id=?`；`realmSeed` 增加 `policyGen` 字段，保留源 gen。
   - Host 全集：`SELECT host FROM source_host_caps WHERE source_id=? ORDER BY host`（含 disabled 行）；这是唯一的 Host 来源，不从 `canonical_host` 推导，不遍历全局白名单。
   - 每个 Host 只解析一次：继承命中→复制 primary/extra/`policy_gen`；未命中→调用 `v2auth.DefaultRealmsFor(host)`，首项 primary、其余 extra，第一项为空时按 R0.28:487 的集中式 `https://mcr.microsoft.com` 特例补齐（当前 `DefaultRealmsFor` 静态表没有 mcr 条目，必须补在唯一 default 提供函数里，不能在多个 Store 入口硬编码）；经 `normalizePolicyRealms()` 校验；仍为空→返回 `ErrRealmPolicyMissing`（`realm_policy_missing`），整笔回滚。
   - 计算一次、对每个新 Endpoint ID 逐行写入；继承行写源 `policy_gen`，默认行写 1。保留 `ON CONFLICT(endpoint_id,host) DO NOTHING`（新 ID 下无既有行）。
   - `BatchUpdateEndpoints()` 立即改调此 helper；`AddEndpoint()`/`AddSource()` 共用同一 helper 是契约硬要求（R0.28:499-500），若本次不一并改，须由主控单列后续决策，不能记为已完成。
4. **同事务结果**（`internal/store/endpoint_batch.go`）：`BatchUpdateEndpoints` 返回 `EndpointBatchResult`：
   - `Endpoints []Endpoint` / `RetiredEndpointIDs []int64`（退役循环 `:187-195` 收集）/ `Routable bool`（终态 enabled 未退役行数 > 0）/ `BaseURLMirror string`（COMMIT 前在同一 conn 读 `sources.base_url`，`recomputeBaseURLConn` 之后）/ `PolicyInitialization`（`status=completed|skipped_no_endpoint`，附逐 Host 来源 `inherited|default`）。
   - `skipped_no_endpoint` 只在“新 Endpoint ID 数为 0”时写；有新 Endpoint 但 caps 行数为 0 属于 `completed` + 0 Host（R0.28:477/:625/:636）。
   - `routable` 必须由终态集合派生，不能读 `base_url` 或调用自开事务的 `SourceRouteOrigin()`（§3.9）。
   - 调用点全树仅 5 处：`internal/api/endpoints.go:63`、`internal/store/ep_p1_test.go:81,101,104,121`，改动面可控。若主控更看重测试零churn，可用 `meta *EndpointBatchResult` 出参替代返回结构体，语义等价。
5. **API 响应**：PUT 成功写 `200 {ok:true, source_id, endpoints, retired_endpoint_ids, routable, base_url_mirror, policy_initialization}`；GET 补 `routable` 与 `base_url_mirror`（由只读派生，不补 `policy_initialization`——它是变更结果而非持久状态）。`endpointErrStatus` 覆盖新错误码。前端 `web/index.html` 批量提交必须带上两个 boolean 并原样展示 `skipped_no_endpoint`（UI 修复文档 :679/:747）。

## 3. 文件清单

- 必改：`internal/store/endpoint_batch.go`、`internal/api/endpoints.go`；新增 `internal/store/realm_seed.go`；新增 `internal/store/ep_batch_contract_test.go`、`internal/api/endpoint_batch_contract_test.go`。
- 必改调用点：`internal/store/ep_p1_test.go`（4 处）。
- 前端联动：`internal/api/web/index.html`（显式 boolean、`skipped_no_endpoint` 展示）。
- 共用 helper 后续：`internal/store/endpoints.go` 的 `AddEndpoint()`、`internal/store/store.go` 的 `AddSource()`（不阻断本次批量的最小修复，但需单列状态）。
- 不改 Schema、不改 Canonical hash、不写库、不提交。

## 4. 测试

Store（`go test ./internal/store`）：
- `TestBatchEnabledPreferredExplicit`：显式 false/true 落库；首个 Endpoint 可 `enabled=false`；缺字段由 API 层 400。
- `TestBatchPreferredInvariants`：preferred 但未 enabled 拒绝；两个 preferred 拒绝；旧/新 preferred gen 各 +1；一次批量中 enabled+preferred+SNI 同变只 bump 一次；无变化不 bump。
- `TestBatchRealmSeedPreferredOnly`：两个 enabled Endpoint 各持不同 `docker.io` 策略，只有当前 preferred 的被继承；preferred 缺该 Host 时不得取另一 Endpoint，须走默认。
- `TestBatchRealmSeedAllCapsIncludingDisabled`：`docker.io(enabled=1)` + `ghcr.io(enabled=0)` 两个 caps 行，新 Endpoint 两行 Realm 齐全；无默认策略的 Host 使整笔失败并回滚（Endpoint/Realm 均不落库）。
- `TestBatchRealmSeedPreservesPolicyGen`：源行 `policy_gen=7` → 新行 7；默认种子行 1。
- `TestBatchResponseDerivedFields`：退役 ID 列表、`routable` 真/假、`base_url_mirror` 在 0 enabled 时保留旧值、`policy_initialization.status=skipped_no_endpoint`（空集合 + confirm）。

API（`go test ./internal/api`）：
- PUT 缺 `enabled`/`preferred` → 400 + `field`；`preferred=true,enabled=false` → 400；双 preferred → 400。
- PUT 成功响应字段齐全，且每个 Endpoint 带真实 `gen`；GET 含 `routable`/`base_url_mirror`。

验收命令：`go build ./... && go vet ./... && go test ./internal/store ./internal/api`，再 `go test ./...`。

## 5. 风险

1. 兼容性：既有 PUT 客户端若不提交两个 boolean 会被 400 拒绝；UI 必须同批改造，否则批量保存全面失败。
2. 继承收敛：首选 Endpoint 缺某 Host 策略时，旧代码从其它 enabled Endpoint 取、新代码走默认或整笔失败；含自定义 Host 的 Node 可能出现 `realm_policy_missing`，上线前须用真实 caps 数据核对 `DefaultRealmsFor` 覆盖率。
3. MCR 缺口：`v2auth.DefaultRealmsFor("mcr.microsoft.com")` 目前返回 nil（静态表无该条），若特例不集中补齐，所有带 MCR caps 行的 Node 在新增 Endpoint 时都会失败。
4. `policy_gen` 保留后新行继承高代次；调用 `expected_policy_gen` 的编辑器需知悉；`ON CONFLICT DO NOTHING` 可能掩盖同批重复写，建议测试覆盖。
5. fail-closed 粒度是“整笔”：一个 Host 无默认策略会阻断该 Node 全部 Endpoint 编辑，需先做数据盘点/回填，不能靠用户逐 Host 修复。
6. 结构体返回值改签名触及 5 个调用点；遗漏任一会编译失败（易发现，风险低）。
7. 并发：`enabled/preferred/gen` 校验与写入必须在已有 `beginImmediate` 的同一 `*sql.Conn` 上完成，不得新增 `s.db.Begin()` 或依赖 `MaxOpenConns(1)`；缓存失效只在 COMMIT 后。
8. HTTP Realm 例外按目标 Endpoint 的 `allow_plain_http`（批量新建为 0）与完整 Origin 判定，默认种子不得借 Node `base_url` 放行明文 Realm。
9. `AddEndpoint()`/`AddSource()` 未共用 helper 时，两条路径的 Realm 初始化会分叉，UI 上表现为“单项新增成功、批量新增失败”或反之；必须单列跟踪，不能记为 EP-BATCH 已覆盖。
