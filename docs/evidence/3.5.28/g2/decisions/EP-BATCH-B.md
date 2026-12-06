# EP-BATCH 独立顾问 B 报告（只读，不构成批准/实施授权）

- 身份：顾问 B（deleg_a2555738 / sa-1-4671c3af）；HEAD `96753a43601f30251e076709de4054a60cb05041`；工作树 `/opt/data/cache/scratch/3.5.27-impl`
- 范围：仅读代码/任务书/证据；未读顾问 A；唯一写入本文件；未改项目、未提交、未推进任何 DEC
- 问题口径（A 题）：`EndpointUpdate` 缺 `enabled/preferred`；批量 Realm 种子未按 preferred、未覆盖全部 `source_host_caps`、未 `DefaultRealmsFor`、未保留 `policy_gen`；API 响应缺 `routable/base_url_mirror/policy_initialization`
- 权威依据：`docs/drafts/3.5.28-r28/3.5.28-版本总任务书-R0.28.md:433-502,504-556,642-676`；`docs/evidence/3.5.28/g1/DECISION-REGISTER.md:26-29`（EP-002/003/006/007/008/009 均 APPROVED）；`docs/3.5.28-ui-fixes.md:515-563,590-604`

## 0. 结论（独立判定）

A 列缺口全部成立、可回源。B 另发现 4 项同一根因下的独立缺口：① `:198-201` 自动把首个新 Endpoint 设为 preferred，违反“显式提交 + 允许无 preferred”；② `:175-181` 保留行只改 SNI，未实现 enabled/preferred/gen 单次递增；③ `policySeedForSource` 链路 `internal/store/policy.go:396,401,412,421` 用 `u.Hostname()` 丢非默认端口，与 EP-006“完整 Origin 语义”冲突；④ `policy_initialization` 在任务书/UI 中只有字段名、无 JSON 形状定义，需所有者裁定枚举。

## 1. 根因逐条（file:line）

| # | 缺口 | 根因 file:line | 违反条款 |
|---|---|---|---|
| F1 | `EndpointUpdate` 无 `enabled/preferred` | `internal/store/endpoint_batch.go:51-56`（仅 ID/URL/TLSServerName）；`internal/api/endpoints.go:42-45,55-62`（PUT 直接反序列化该结构、无 unknown/必填校验） | R0.28:542（显式 boolean）、:510-530 |
| F2 | 保留行不写 enabled/preferred；gen 未“变化才递增一次” | `internal/store/endpoint_batch.go:175-181`（注释明确“不改 Origin/enabled/preferred”，仅 SNI 变化单列 bump） | R0.28:401-402,546-547；EP-007 |
| F3 | 自动 preferred | `internal/store/endpoint_batch.go:198-201`（`i==0 && !hasActivePreferred(...)` 强制 `pref=1`） | R0.28:543,545；EP-009 方案 A（允许无 preferred） |
| F4 | Realm 快照来源非严格 preferred | `internal/store/endpoint_batch.go:115-118`（`WHERE e.enabled=1` 未加 `e.preferred=1`；`ORDER BY e.preferred DESC,e.id` 后 `:129-131` 取首个）→ 首选缺策略时会落到非首选 | R0.28:436,461；`:484` |
| F5 | 未覆盖全部 `source_host_caps` | `internal/store/endpoint_batch.go:113-137,214-221`：Host 集合只来自 `source_realm_policy` 行，全仓无 `SELECT host FROM source_host_caps` 用于批量种子 | R0.28:463-477,642-657；EP-006 |
| F6 | 未 `DefaultRealmsFor`、无 fail-closed | `internal/store/endpoint_batch.go:113-137,214-221`：无默认解析、无 MCR 特例、无 `realm_policy_missing`；`internal/store/policy.go:450-464` 的 `knownPolicySeed` 已调用 `DefaultRealmsFor` 但无 MCR，且 `:466-474` 丢端口 | R0.28:479-502；EP-006 |
| F7 | 未保留 `policy_gen` | `internal/store/endpoint_batch.go:113`（`realmSeed` 无 gen 字段）、`:115`（SELECT 未取 `policy_gen`）、`:216-218`（硬编码 `policy_gen=1`） | R0.28:437,489 |
| F8 | 响应缺派生字段 | `internal/api/endpoints.go:40`（GET `{source_id,endpoints}`）、`:70`（PUT `{ok,endpoints}`）；Store `Endpoint` 结构 `internal/store/endpoints.go:18-42` 无这些字段；全仓无 `base_url_mirror`/`policy_initialization`/`skipped_no_endpoint` 的 Go 实现 | R0.28:551,556,625,636；EP-009 |
| F9 | PUT 静默忽略未知字段 | `internal/api/endpoints.go:55-62` 未用已有 `firstUnknownArrayField(raw,"endpoints",...)`（`internal/api/strict_fields.go:61-87`） | R0.28:570-671（校验在事务内、不得散落） |

补充证据：`docs/evidence/3.5.28/g2/g1-postreview/REVIEW-G1-C.md:58-63` 独立确认 F1/F5/F7；`docs/evidence/3.5.28/realm-policy-audit.md:38,257,269` 确认 `AddEndpoint()` 同样缺默认种子，说明必须抽共享 helper 而非只补 batch。

## 2. 最小修复方案（按依赖顺序，单事务内完成）

1. **扩容请求结构**：`internal/store/endpoint_batch.go:51-56` 增加 `Enabled bool \`json:"enabled"\``、`Preferred bool \`json:"preferred"\``；`internal/api/endpoints.go:42-45` 沿用该结构即可，但 `:55-62` 用 `firstUnknownArrayField(raw,"endpoints",[]string{"id","url","enabled","preferred","tls_server_name"})` 拒未知字段，并新增一个轻量必填检查（解析 `endpoints` 数组元素，要求 `enabled`/`preferred` 键存在且值为 JSON `true|false`），否则 400。不改 Store 为指针，避免两套语义；同步更新 `internal/store/ep_p1_test.go:81-84,121` 的构造以显式传值。
2. **状态与 gen 单次递增**：在 `:147-182` 的 kept 分支用一次 `UPDATE` 覆盖 `enabled,preferred,tls_server_name,updated_at`，且仅当三者任一变化时 `gen=gen+1`（替代 `:175-181`）；在事务内校验最终集合“至多一个 preferred、preferred 必须 enabled、disabled 自动清 preferred”，违例整笔回滚。删除 `:198-201` 自动 preferred；新行 `enabled/preferred` 直接取请求值（初始 gen=1）。退役分支 `:191-193` 保持不变。
3. **抽共享 Realm 种子 helper**（新建 `internal/store/endpoint_realm_init.go`，只接 `*sql.Conn`，不自开事务）：
   - 读 `SELECT host FROM source_host_caps WHERE source_id=? ORDER BY host`（含 disabled）；无行则不写策略。
   - 读当前唯一 `preferred=1 AND enabled=1 AND instr(origin,'#retired-')=0` 的 Endpoint ID；只从该 ID 取 `source_realm_policy`，复制 `primary_realm,extra_realms,policy_gen`（修 F4/F7）。
   - 无继承行时调用唯一默认提供函数：集中实现 `realmDefaultForHost(baseURL,host)`：`host=="mcr.microsoft.com"` → `https://mcr.microsoft.com`；否则复用 `policySeedForSource(baseURL,host,false)`（其内部 `knownPolicySeed` 已调 `DefaultRealmsFor`，含 Artifact Registry），并把 BaseURL Realm 的构造改为保留原 scheme/非默认端口（修 F6 与端口缺口）；无默认 → 返回 `ErrRealmPolicyMissing`（错误串 `realm_policy_missing`），整笔回滚。
   - “一次计算、逐 Endpoint 写行”：对每个新 Endpoint ID 各写一行 `(endpoint_id,host)`；继承行写源 `policy_gen`，默认行写 1；`ON CONFLICT DO NOTHING` 保留，但不得静默跳过缺策略 Host。
   - `:214-221` 改为调用该 helper 的结果；`:115-137` 的旧 seeds 查询删除。
4. **响应派生字段**：Store 层新增只读方法（同连接/同事务读到 COMMIT 后的值）返回 `(routable, base_url_mirror, policy_initialization)`：`routable` 复用 `SourceRouteOrigin`（`internal/store/endpoints.go:354-369`，已 fail-closed）；`base_url_mirror` 读 `sources.base_url`（由 `:223` 的 `recomputeBaseURLConn` / `internal/store/endpoints.go:277-285` 同事务算出，零 enabled 时保留旧值）；`policy_initialization` 为对象，至少含 `status`，无新 Endpoint/最终零 Endpoint 时写 `skipped_no_endpoint`。`internal/api/endpoints.go:40,70` 把三者放入响应，并补 `retired_endpoint_ids`（R0.28:548）与每个 Endpoint 的 `gen`（`Endpoint.Gen` 已在 `internal/store/endpoints.go:29` 返回，前端无需推导）。GET 与 PUT 口径一致。
5. **错误映射**：`internal/api/endpoints.go:331-341` 的 `endpointErrStatus` 增加 `ErrRealmPolicyMissing` → 400（可识别 `realm_policy_missing`），与 `ErrHostCapsNotFound` 同档。

> 不在本最小修复内：把 `AddEndpoint()`/`AddSource()` 也切到该 helper（R0.28:499-500 要求最终统一），以及 UI 改用批量 PUT（`internal/api/web/index.html:1324,1334,1344` 仍走单项 API）。二者列为风险/后续，避免本批跨越 EP-TX/EP-GEN 决策面。

## 3. 测试（具名，全部需实跑并归档退出码）

Store（`internal/store/ep_p1_test.go` 扩写 + 新文件 `endpoint_batch_test.go`）：
- `TestEP_P1_08_BatchSwapRetiresThenInserts`：显式传 `Enabled:true`，断言 2 个 enabled、gen 语义不变。
- `TestEP_BATCH_ExplicitStateSinglePreferred`：两 preferred / preferred+disabled 拒绝；停用清 preferred；重复提交不 bump gen；同批 enabled+preferred+SNI 同变只 bump 一次（EP-007）。
- `TestEP_BATCH_RealmSeedFromPreferredOnly`：preferred 与非 preferred 同 Host 策略不同 → 新行只等于 preferred 的 primary/extra/policy_gen（F4/F7）。
- `TestEP_BATCH_RealmSeedAllHostCapsIncludingDisabled`：插入 `enabled=0` 的 host caps → 新 Endpoint 仍有该 Host 策略行（F5）。
- `TestEP_BATCH_RealmSeedDefaultAndFailClosed`：无继承 + 已知 Host → `DefaultRealmsFor` 首项 primary；MCR → `https://mcr.microsoft.com`；未知 Host → `realm_policy_missing` 且整笔回滚（对比保存前后 Endpoint/Realm 行）（F6）。
- `TestEP_BATCH_PolicyGenPreserved`：源 `policy_gen=7` → 新行 7；默认种子新行 1（F7）。

API（新文件 `internal/api/endpoint_batch_test.go`，复用 `newTestServer`/`setupPanel`/`putJSON`）：
- `TestEP_BATCH_PutRequiresExplicitBooleans`：缺 `enabled`/`preferred` → 400；未知字段 → 400；非 boolean → 400。
- `TestEP_BATCH_ResponseDerivedFields`：成功响应含 `routable`、`base_url_mirror`、`policy_initialization`、`retired_endpoint_ids`、每 Endpoint `gen`；全禁用 → `routable=false` 且 `base_url_mirror` 不变。
- `TestEP_BATCH_ZeroEndpointsSkippedInitialization`：`confirm_retire_all=true` 空集合 → `policy_initialization.status=skipped_no_endpoint`，不得显示初始化成功（EP-009）。
- 门禁：`go test ./internal/store ./internal/api -count=1`（`TMPDIR=/tmp`，规避 btrfs 0700 夹具差异），再 `go test -race ./internal/store ./internal/api -count=1`；按治理 skill 先测单轮耗时再设显式 `-timeout`。

## 4. 风险

1. **代次与缓存**：把 enabled/preferred/SNI 合并为一次 `gen+1` 会改变在途票据失效范围；必须保证同一 `BEGIN IMMEDIATE` 内读改写，禁止 `AddEndpoint`/`RetireEndpoint` 嵌套；SNI 变化还需失效 TLS 诊断/证书缓存（R0.28:553）。
2. **fail-closed 人为变严**：未知 Host 现在整笔失败，可能让既有“未知 Host + 无策略”的 Node 无法通过批量保存；须先确认生产库是否存在此类行，否则按 EP-006 原意接受阻断并给出迁移路径。
3. **默认策略语义分叉**：`policySeedForSource(baseURL,host,false)` 内置 BaseURL primary 规则；若直接复用而不抽公共 provider，`AddEndpoint()` 仍无默认种子，形成两条路径（R0.28:499）。MCR 特例若只加在 batch，则与 AddSource 不一致。
4. **端口/Origin**：现有 `hostFromBaseURL()` 用 `Hostname()` 丢非默认端口，直接复用会与 EP-006“完整 Origin”冲突；修它会影响 AddSource，需单独评估。
5. **响应形状未冻结**：`policy_initialization` 的 JSON 结构/枚举在任务书与 UI 文档均无定义；本方案只约定 `status` 最小字段，`skipped_no_endpoint` 原文保留，最终形状须所有者裁定，否则前端联调会返工。
6. **UI 未接批量**：前端仍走 `/preferred`、`/enabled`、`POST` 单项接口（`internal/api/web/index.html:1324,1334,1344`），即使后端补齐响应字段也不会被消费；UI 切换属独立工作项。
7. **测试冲击**：`internal/store/ep_p1_test.go:81-84,121` 构造的 `EndpointUpdate` 未带状态字段，若改成显式 boolean 必须同步更新，否则原绿色用例会假红；不可通过放宽 Store 默认值规避。
8. **只读边界**：本报告不关闭任何 finding、不批准 DEC、不授权实现；`CLOSED` 仍须未参与实施的独立复核确认（`G2-FINDINGS-MATRIX.md` 抬头口径）。
