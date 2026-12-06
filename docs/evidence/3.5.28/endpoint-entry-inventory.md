# 3.5.28 G0 Endpoint 入口清单（endpoint-entry-inventory）

| 项 | 值 |
|---|---|
| 代码基线 | `a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8` |
| 取证 HEAD | `d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`（detached worktree，分支来源 `3.5.28`） |
| 工作树 | `/opt/data/cache/scratch/g0-baseline` |
| 活动任务书 | `docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md`；Git Blob `f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb`；文件 SHA-256 `c166a5493b60f22ac4d0fcc4835f8aaa92c4189ad8797491a139c49f6950ce04` |
| 任务书身份清单 | `docs/drafts/3.5.28-r26/3.5.28-R0.26-身份清单.txt`；Blob `adf187055bbf8c127c64e2865a1cf26135cb2b26`；文件 SHA-256 `c608807358b1f0ffc392d1987fa7cbb6b203c32ba4a787902980724b1e44d6c4` |
| UI 修订稿 | `docs/drafts/3.5.28-r14/3.5.28-UI-Spec-§16-修订稿-R0.14.md`；Blob `e591090f2ded6bdb2c9e51752bfec74a8e1748c0`；文件 SHA-256 `fd5e6accbe39aa3b30a5e5fb1daaf2177d730d3f5cbcd956ea6664a303094878`（本文件不重审 UI 正文） |
| 审查范围 | `internal/store/{store,endpoints,host,merge,policy,sources,trusted}.go`、`internal/api/{api,endpoints,policy}.go`、`internal/runner/{runner,manage}.go`、`internal/scheduler/scheduler.go`、`internal/gateway/{gateway,stream}.go`、`internal/safehttp/safehttp.go`、`cmd/db-migrate/migrate_inplace.go`、`internal/store/schema/canonical.sql` |
| 方法 | 只读 `git rev-parse/status`、逐文件 `read_file`、`search_files` 正则检索；以代码事实为准，任务书只作契约；未修改生产代码、测试、Schema、配置、CI；未提交、未推送 |
| 限制 | 纯静态取证；未执行 `go build`、`go vet`、`go test`、`go test -race`；未做数据库、网络、运行时复现；行号对应上述 HEAD |
| 生成日期 | 2026-12-06 |
| 作者 | Hermes G0 subagent |

判定口径：`CONFIRMED` 表示代码事实与任务书契约一致；`CONTRADICTION` 表示代码事实违反契约；`UNVERIFIED` 表示静态代码无法证实或本次未取证。

## 1. 入口总表

| 入口 | 生产可达 | 代码位置 | 事务边界 | 判定 |
|---|---|---|---|---|
| `POST /api/sources` → `Store.AddSource()` 初始 Endpoint | 是 | `internal/api/api.go:603-713`、`internal/store/store.go:479-697` | 普通 `s.db.Begin()`（`store.go:539`），COMMIT `store.go:690` | `CONTRADICTION`：未使用 `BEGIN IMMEDIATE`/统一 helper（EP-P1-05） |
| `POST /api/sources` 附加 Endpoint | 是，API 上限 2 个 | `internal/api/api.go:651-652`、`:710-711`；`internal/store/store.go:602-636` | 同 AddSource 事务 | `CONFIRMED`（值路径）；与初始行一样未统一 helper（EP-P1-05） |
| `POST /api/sources/{id}/endpoints` → `Store.AddEndpoint()` | 是 | `internal/api/endpoints.go:31-74`、`internal/store/endpoints.go:164-225` | 普通 `s.db.Begin()`（`endpoints.go:169`） | `CONTRADICTION`：配额含 tombstone、未同步 `base_url`（EP-P1-02、EP-P1-06） |
| `PUT /api/sources/{id}/endpoints` 批量保存 | **否，入口不存在** | `internal/api/endpoints.go:31-73` 仅 GET/POST，其他方法 405；全仓无 `BatchUpdateEndpoints` 实现 | 无 | `CONTRADICTION`：正式地址集合变更入口缺失（EP-P1-08） |
| 单项 `DELETE /api/sources/{id}/endpoints/{eid}` → `RetireEndpoint()` | 是 | `internal/api/endpoints.go:87-97`、`internal/store/endpoints.go:228-249` | 普通 `s.db.Begin()`（`endpoints.go:229`） | `CONTRADICTION`：不重算 `base_url`，无退役识别 helper（EP-P1-06、EP-P2-02） |
| 单项 `PUT .../{eid}/enabled` → `SetEndpointEnabled()` | 是 | `internal/api/endpoints.go:117-139`、`internal/store/endpoints.go:413-429` | 单条 autocommit UPDATE | `CONTRADICTION`：可复活已退役行，且不重算 `base_url`（EP-P1-10、EP-P1-06） |
| 单项 `PUT .../{eid}/preferred` → `SetEndpointPreferred()` | 是 | `internal/api/endpoints.go:140-158`、`internal/store/endpoints.go:386-409` | 普通 `s.db.Begin()`（`endpoints.go:387`） | `CONTRADICTION`：不重算 `base_url`，重复保存也 bump gen（EP-P1-06，状态语义待 EP-007） |
| 迁移导入 `backfillEndpointsTx()` | 仅迁移命令 | `cmd/db-migrate/migrate_inplace.go:771-854`，调用点 `:334` | 迁移事务 `tx` | `CONTRADICTION`：绕过 `NormalizeEndpoint()` 与 FakeIP 准入（EP-P2-03） |
| 运行时“Endpoint 恢复”入口 | 部分：仅源状态恢复 | `internal/runner/manage.go:143-160`（`RestoreSource` 只把 archived 改 pending）；`internal/store/store.go:969-1021`（`SetStatusWhy` 普通 `Begin()`，对全部 Endpoint 含退役执行 `policy_gen+1`，清 caps/health/recovery）；`internal/store/recovery.go` 无 endpoint 检索命中 | 普通 `s.db.Begin()`，无 `BEGIN IMMEDIATE`，不写 `source_endpoints`/`base_url` | `CONFIRMED`（不重建/不复活 Endpoint）；`CONTRADICTION`（Realm 写入含退役行、非统一事务，交叉 EP-P1-05/EP-P1-09） |
| Store 直写绕过 API | 是 | `internal/discover/seed.go:68`、`internal/discover/discover.go:69` 直接 `st.AddSource()`；无 `Store.AddEndpoint()` 的非 API 生产调用 | AddSource 自身普通事务 | `CONTRADICTION`：Store 层 FakeIP 门禁缺失，但 seed 固定 HTTPS、discover 先过 `publicHost()`（`discover.go:61-64`），实际风险受输入约束（EP-P1-01） |
| 旧 `PATCH /api/sources/{id}` 地址分支 | 是 | `internal/api/api.go:980-991` → `internal/runner/manage.go:91-110` → `internal/store/host.go:205-298` | `Engine.ChangeEndpoint` 内 `beginImmediate`（`host.go:212`） | `CONTRADICTION`：仍在生产改址并压缩多 Endpoint（EP-P0-02、EP-P1-07） |
| `Store.ChangeEndpoint()` / `SetBaseURL()` | 生产不可达 | `internal/store/host.go:305-365`、`:368-371` | `beginImmediate`（`:308`） | `CONFIRMED`（生产无调用）；但无 FakeIP 门禁（EP-P1-01） |
| `MergeNodes()` | 是，管理/迁移入口 | `internal/store/merge.go:178-268`、`:379-431` | `beginImmediate(ctx, s.db)`（`merge.go:198`） | `CONTRADICTION`：配额含 tombstone、无 FakeIP 准入、不同步 `base_url`（EP-P1-02、EP-P1-01、EP-P1-06） |

## 2. 逐项核验

### 2.1 AddSource 初始创建

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| 初始 Endpoint 是否在同一事务 | `store.go:539`、`:576-601`、`:690` | `s.db.Begin()` 后直接 `INSERT INTO source_endpoints`，`COMMIT` 前完成 | `CONFIRMED`（同事务）；`CONTRADICTION`（非 IMMEDIATE） | 与 §3.3 统一写入边界冲突（EP-P1-05） |
| 合法 BaseURL 且 `CreateInitialEndpoint=false` | `store.go:584-600` | `NormalizeEndpoint` 成功后无条件插入初始 Endpoint，未检查标志 | `CONFIRMED`（符合 §3.3 兼容语义） | 无 |
| 非法 BaseURL 且 `CreateInitialEndpoint=false` | `store.go:584-589` | 规范化失败时仅当 `CreateInitialEndpoint=true` 返回错误；false 则跳过 Endpoint 继续建源 | `CONFIRMED`（允许零 Endpoint Node） | 零 Endpoint 派生状态缺失，见 2.10 |
| 初始 Endpoint 的 enabled/preferred/gen | `store.go:594-597` | `enabled=1, preferred=1, gen=1` | `CONFIRMED` | 无 |
| 初始 Realm 初始化 | `store.go:645-655`；另见 `host.go:153` | AddSource 调 `policySeedForSource(x.BaseURL, ph, true)` 后 `setRealmPolicyTx(..., false)`；`SetRepoHost()` 也独立调用 `policySeedForSource(baseURL, host, true)`，生产共 2 个调用点；`SeedPolicyForSource()` 仅导出包装（`policy.go:375-377`） | `CONTRADICTION`：`policySeedForSource()` 仍被两处独立调用，未汇入统一 helper（EP-P1-05） | 新路径与 Host 归属切换语义可漂移 |
| Realm 与 Host caps 的先后 | `store.go:645-655`、`:661-688` | 先写 Realm，后写 `source_host_caps` | `CONTRADICTION`：任务书 `:575` 要求先 Host caps 再解析策略种子 | 当前函数不读 caps，暂无显式失败；属事务顺序偏差（EP-P1-05） |
| 六表同事务副作用 | `store.go:544`、`:565-575`、`:594`、`:629`、`:645-655`、`:661-688`、`:690` | `sources`、`source_endpoints`、`registry_host_recovery`、`source_realm_policy`、`source_events`、`source_host_caps` 均在 COMMIT 前写入 | `CONFIRMED`（但 recovery 仅对非空且非 `ghcr.io`/`docker.io` 的 RepoHost 建行，`store.go:562-575`） | 无 |

### 2.2 Endpoint POST 与 PUT

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| POST 是否调用 Store.AddEndpoint | `internal/api/endpoints.go:40-70` | 解析 `url`/`tls_server_name` 后调用 `s.st.AddEndpoint(id, in.URL, ...)` | `CONFIRMED` | 无 |
| POST 是否做 FakeIP literal 准入 | `internal/api/endpoints.go:40-70`；全仓 `probe.CheckURL` 调用仅 `api.go:685` | POST handler 与 `AddEndpoint()` 均无 FakeIP 检查 | `CONTRADICTION` | 可写入 FakeIP literal（EP-P1-01） |
| POST 是否检查 Node 退役 | `internal/store/endpoints.go:174-182` | 事务内读 `sources.retired`，非 0 拒绝 | `CONFIRMED` | 无 |
| PUT 批量入口是否存在 | `internal/api/endpoints.go:31-73` | `len(parts)==2` 仅 GET/POST；PUT 落到 default 405 | `CONTRADICTION` | 任务书要求的唯一地址集合入口缺失（EP-P1-08） |
| 是否存在 `BatchUpdateEndpoints()` | 全仓检索 | 仅任务书文本命中，无 Go 实现 | `CONTRADICTION` | 同上 |
| 地址互换能否经现有入口完成 | `endpoints.go:190-201`、`host.go:255-277` | POST 逐条插入无法原子交换；旧 PATCH 先插新后退役旧，交换时新 Origin 已存在 | `CONTRADICTION` | UNIQUE 冲突（EP-P1-03） |

### 2.3 Store AddEndpoint / RetireEndpoint / NormalizeEndpoint

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| AddEndpoint 配额口径 | `endpoints.go:183-189` | `SELECT count(*) FROM source_endpoints WHERE node_id=?`，未排除 tombstone | `CONTRADICTION` | 退役行占名额（EP-P1-02） |
| AddEndpoint 重复 Origin | `endpoints.go:190-196` | 事务内 `count(*) WHERE node_id=? AND origin=?` | `CONFIRMED`（单写者下）；跨连接仍依赖 `UNIQUE(node_id,origin)` `canonical.sql:81` | 无 |
| AddEndpoint 的 `allow_plain_http` | `endpoints.go:198-201`、`schema/canonical.sql:77` | INSERT 不含该列，取 Schema 默认 0 | `CONFIRMED` | 符合 §3.4 表 |
| AddEndpoint 的 Realm 继承 | `endpoints.go:209-219` | 从同 Node 任意 Endpoint（`ORDER BY preferred DESC,id`，**无 enabled/退役过滤**）复制全部 Host 策略 | `CONTRADICTION` | 可能从退役/禁用行继承策略（EP-P1-09） |
| 零 Endpoint 后首个 AddEndpoint 的 Realm | `endpoints.go:209-219`、`policy.go:326-328` | `n==0` 时复制源查询无行，循环不执行，也不调用 `policySeedForSource()`；新 Endpoint 没有任何 `source_realm_policy` 行 | `CONTRADICTION` | 首个 Endpoint 需另行写 Realm 才能路由，EP-009 方案 A 的“同一 helper/缺策略整笔失败”未实现（EP-P1-09） |
| AddEndpoint 是否同步 `base_url` | `endpoints.go:164-225` | 无任何 `sources.base_url` 写入；`n==0` 时新行 preferred=1 但 `base_url` 仍旧值 | `CONTRADICTION` | 零 Endpoint Node 首建后仍拨旧地址（EP-P1-06） |
| RetireEndpoint 的 tombstone 写法 | `endpoints.go:234-237` | `origin=origin||'#retired-'||gen`，同时 `enabled=0,preferred=0,gen=gen+1` | `CONFIRMED`（与基线一致） | 无统一识别函数（EP-P2-02） |
| RetireEndpoint 是否检查“最后一个 enabled” | `endpoints.go:228-249` | 不检查，允许退到 0 enabled | `CONFIRMED`（EP-009 拟定允许） | 但无不可路由派生状态（EP-P0-01） |
| RetireEndpoint 是否幂等 | `endpoints.go:236-243` | 仅按 id 更新；重复调用再次追加 `#retired-` 并继续 `gen+1` | `CONTRADICTION` | tombstone 字符串可叠加（EP-P2-02） |
| NormalizeEndpoint 身份字段 | `endpoints.go:55-110` | 规范化 scheme/host/effective port/origin；拒绝 userinfo/path/query/fragment；默认端口显式化；IPv4-mapped 归一为 IPv4；域名小写去尾点 | `CONFIRMED` | 无 |
| NormalizeEndpoint 是否安全准入 | `endpoints.go:55-110` | 无任何 FakeIP/私网判断 | `CONTRADICTION` | 不能当作 FakeIP 门禁（EP-P1-01） |

### 2.4 Endpoint 选择与实际拨号

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| Store 内选择 | `endpoints.go:315-338`、`:373-382` | `NodeEndpoints()` 只保留 enabled 且未判不可用，但排序为 `Preferred` **升序**（0 在前）；`SelectEndpoint()` 取第一条，实际优先返回非 preferred 行 | `CONTRADICTION` | 选择 helper 与“人工首选优先”注释/`ORDER BY preferred DESC` 相反；生产无调用点，属潜在缺陷（EP-P2-05） |
| 生产候选地址表达式 | `sources.go:232`、`:284-287`、`:336-339`、`:409-412` | `endpointOriginExpr` 仅在 enabled 数 `>1` 时选 Endpoint；`0/1` 均回退 `s.base_url`；`multiEndpointMode()` 为假时直接 `s.base_url` 且清空 `noneExpr` | `CONTRADICTION` | 零 enabled/零 Endpoint 仍进入候选（EP-P0-01） |
| 不可用全排除条件 | `sources.go:226-228` | `endpointNoneUsable` 仅在多 Endpoint 模式拼接；单 Endpoint 快路径不拼接 | `CONTRADICTION` | 单 Endpoint TLS 失败仍按 base_url 放行 |
| 调度候选如何携带地址 | `scheduler/scheduler.go:580` | `Candidate{..., BaseURL: st.BaseURL, ...}`，其中 `st.BaseURL` 来自上述 SQL | `CONFIRMED` | `base_url` 回退直接成为拨号地址 |
| 实际拨号守卫 | `gateway/stream.go:78-86`、`gateway/gateway.go:259`、`:1680` | 拨号前 `guard.Check(u)`；客户端由 `guard.Client()` 生成；`g.cli.Do(req)` 发请求 | `CONFIRMED`（运行时守卫存在） | 只拦 198.18 等保留段；`fc00::/18` 可按 ULA 放行（EP-P1-01） |
| 探测结果绑定 Endpoint | `runner/runner.go:203-208` | 用 `s.BaseURL` 调 `EndpointIdentity()`；零 enabled 时返回 id=0，仍写 `endpoint_id=0` 的 checks | `CONTRADICTION` | 零 Endpoint Node 的探测结果不归属真实 Endpoint（EP-P0-01 影响面） |

### 2.5 Realm 读取、写入与继承

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| `Resolve()` 摘要来源 | `policy.go:63-69` | JOIN `source_realm_policy` 与 `source_endpoints`，按 `e.preferred DESC,e.id LIMIT 1`，未过滤 enabled/tombstone | `CONTRADICTION` | 可能返回退役/禁用行策略（EP-P1-09） |
| `ResolveTarget()` 精确匹配 | `policy.go:128-133` | 按 `e.origin=? AND e.enabled=1`，target 不匹配 fail closed | `CONFIRMED` | 无 |
| `GetRealmPolicy()` 摘要来源 | `policy.go:214-218` | 同样 `ORDER BY e.preferred DESC,e.id LIMIT 1`，无 enabled/退役过滤 | `CONTRADICTION` | 退役行可被读取（EP-P1-09） |
| `setRealmPolicyTx()` fan-out | `policy.go:307-350` | `SELECT id FROM source_endpoints WHERE node_id=?` 无过滤，逐行写 `(endpoint_id,host)`；0 行返回 nil | `CONTRADICTION` | 对退役行也写策略；零 Endpoint 初始化被当作成功（EP-P1-09） |
| AddEndpoint 继承策略 | `endpoints.go:209-219` | 从任意旧行复制，不检查来源 enabled/退役 | `CONTRADICTION` | 继承来源可能已退役（EP-P1-09） |
| 集合摘要 | `policy.go:630-679` | 4 个独立相关子查询各取 `preferred DESC,id LIMIT 1`，无 `endpoint_id` 字段、无 enabled/退役过滤 | `CONTRADICTION` | 摘要可拼接不同 Endpoint 字段；属 realm 专项，交叉引用（EP-P1-09） |

### 2.6 16 配额与 UNIQUE

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| 配额常量 | `endpoints.go:43` | `MaxEndpointsPerNode = 16` | `CONFIRMED` | 无 |
| AddEndpoint 计数 | `endpoints.go:184` | `count(*)` 全部历史行 | `CONTRADICTION` | tombstone 占名额（EP-P1-02） |
| AddSource 附加计数 | `store.go:611-617` | 同样 `count(*)` | `CONTRADICTION`（模式复用；新 Node 当前无 tombstone，实际触发有限） | 与统一 helper 契约不符 |
| MergeNodes 计数 | `merge.go:384-403` | `keepCount=count(*)`，含 tombstone；达到 16 即拒绝合并 | `CONTRADICTION` | 保留方有历史退役行时误报配额（EP-P1-02） |
| 是否集中 tombstone 识别 | 全仓检索 `#retired-` | 仅 `endpoints.go:237`、`host.go:274` 写入；无查询谓词/helper | `CONTRADICTION` | 各路径无法统一排除退役行（EP-P2-02） |
| UNIQUE 约束 | `schema/canonical.sql:81` | `UNIQUE(node_id, origin)` | `CONFIRMED` | 地址互换必须“先退役后插入” |
| 旧 PATCH 地址互换 | `host.go:255-277` | 先 INSERT 新 Origin，再逐个退役旧行 | `CONTRADICTION` | 新 Origin 命中现存旧行时 INSERT 直接失败（EP-P1-03） |
| 旧 PATCH Realm 复制主键 | `host.go:266-272` | 多个旧 Endpoint 的同一 Host 策略复制到同一 `newID`，无去重/ON CONFLICT | `CONTRADICTION` | 主键冲突，整笔回滚（EP-P1-04） |

### 2.7 `allow_plain_http` 六种实际写入值

| 入口 | 代码位置 | 实际值（HTTP/HTTPS） | 判定 |
|---|---|---|---|
| AddSource 初始 | `store.go:590-597` | 1 / 0 | `CONFIRMED`（与 §3.4 表一致） |
| AddSource 附加 | `store.go:625-632` | 1 / 0 | `CONFIRMED` |
| AddEndpoint | `endpoints.go:198-201` + `schema/canonical.sql:77` | 0 / 0（Schema 默认） | `CONFIRMED` |
| 批量新建 | 无实现 | 不存在 | `CONTRADICTION`（EP-P1-08） |
| ReplaceEndpoint | `host.go:250-258` | 1 / 0 | `CONFIRMED`（值）；路径本身为遗留（EP-P0-02） |
| MergeNodes 复制 | `merge.go:404-407`、`:358` | 原样复制来源值 | `CONFIRMED`（与 §3.4 表一致） |

### 2.8 旧 Source PATCH 调用链与遗留链

| 遗留项 | 生产调用点 | 测试调用点 | FakeIP 门禁 | 判定 |
|---|---|---|---|---|
| API PATCH 地址分支 | `api.go:980-991`：`normalizeURL` 后以 `newBase != cur.BaseURL` 单一判据调用 `s.eng.ChangeEndpoint(id,newBase)` | 未见针对地址改写的 API 测试断言 | 无 | `CONTRADICTION`（EP-P0-02、EP-P1-07） |
| `Engine.ChangeEndpoint()` | `runner/manage.go:91-110`，由 `api.go:991` 调用；内部 `e.st.ReplaceEndpoint`（`:95`） | `runner/p0_1_*.go` 多处直接调用 | 无 | `CONTRADICTION`：仍在生产路径 |
| `Store.ReplaceEndpoint()` | `host.go:205-298`，经 `manage.go:95` 生产可达 | `runner/t3527_gap_b_test.go:755` | 无 | `CONTRADICTION`：缺 FakeIP、无多 Endpoint 拒绝、压缩集合 |
| `Store.ChangeEndpoint()` | 无生产调用；仅 `SetBaseURL()`（`host.go:368-371`） | `store/g3_evidence_test.go:207,216`、`runner/p0_tampered_test.go:185`、`runner/p0_entry_test.go:223`、`runner/p0_1_*` 多处 | 无 | `CONFIRMED`（生产不可达）；`CONTRADICTION`（无门禁） |
| `Store.SetBaseURL()` | 无生产调用 | `store/hostcaps_tx_test.go:25`、`store/p0_tampered_test.go:105` | 无（委托 ChangeEndpoint） | `CONFIRMED`（仅测试） |
| Node 级 `SetRealmPolicy()` / `DeleteRealmPolicy()` API | `api/policy.go:81-97`、`:98-110` → `policy.go:235-301`、`:716-742` | 见 `policy_*_test.go` | 无 | `CONTRADICTION`：Node 级旧写入口仍暴露，fan-out 全部 Endpoint 且不过滤退役（EP-P1-09） |

### 2.9 MergeNodes

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| 单事务 | `merge.go:198`、`:173-177` | `beginImmediate` + 同一 `*sql.Conn` | `CONFIRMED` | 无 |
| 新 ID 迁移 | `merge.go:404-411` | 向保留 Node INSERT 新行，`LastInsertId` 作为新 ID，来源 ID 不复用 | `CONFIRMED` | 无 |
| Realm 复制 | `merge.go:415-420` | 按来源 endpoint_id 复制全部 Host 策略到新 ID | `CONFIRMED` | 无 |
| `allow_plain_http` | `merge.go:358`、`:407` | 原值复制，不按目标 scheme 重算 | `CONFIRMED`（符合 §3.7） | 无 |
| Origin 冲突 | `merge.go:392-400` | 已存在同 Origin 则跳过该 Endpoint，不新建 | `CONFIRMED`（现有明确处理） | 来源行随后整体退役，集合缩小但按契约处理 |
| 配额 | `merge.go:384-403` | `COUNT(*)` 含 tombstone | `CONTRADICTION` | EP-P1-02 |
| FakeIP 准入 | `merge.go:391-407` | 复制前无 `198.18.0.0/15`/`fc00::/18` 检查 | `CONTRADICTION` | EP-P1-01 |
| `base_url` 同步 | `merge.go:178-345`（无 `UPDATE sources SET base_url`） | 合并后保留方 `base_url` 不重算 | `CONTRADICTION` | 1 个 enabled 时仍拨旧 `base_url`（EP-P1-06） |

### 2.10 零 Endpoint / 零 enabled 与 `base_url`

| 检查项 | 代码位置 | 事实 | 判定 | 影响 |
|---|---|---|---|---|
| `CreateInitialEndpoint=false` + 非法 BaseURL | `store.go:584-589` | 允许创建零 Endpoint Node | `CONFIRMED`（EP-009 待批准语义） | 无强制校验 |
| 零 Endpoint 的首个 Realm 初始化 | `store.go:650-654`、`policy.go:326-328` | `setRealmPolicyTx` 在 0 Endpoint 时 `return nil`，AddSource 不记录 `skipped_no_endpoint`，仍写 `policy_change` | `CONTRADICTION` | 被错误标记为策略初始化成功（EP-P1-09） |
| 零 Endpoint/零 enabled 路由 | `sources.go:232`、`:284-287`；`scheduler.go:580` | 0 enabled 时 `ELSE s.base_url`；单模式直接 `s.base_url` | `CONTRADICTION` | 仍可进入候选并拨号（EP-P0-01） |
| `base_url` 写入点 | `store.go:544`（AddSource 原字节）、`host.go:286`（Replace）、`host.go:339`（Change） | 仅这三处生产写；Endpoint 增删/启停/preferred 均不写 | `CONTRADICTION` | 镜像不原子（EP-P1-06、EP-P2-01） |
| `base_url` 读取点 | `sources.go:232,288`；`policy.go:247`；`trusted.go:115`；`host.go:220,317`；`runner/runner.go:206` | 候选 SQL、HTTP Realm 例外、pin_host、比较、探测身份均读 Node 级镜像 | `CONTRADICTION` | 过期镜像扩散（EP-P1-06） |
| Probe/TLS 诊断 | `probe/probe.go:234-242`、`:308-311`；`runner/runner.go:206` | 以传入 `base`/`s.BaseURL` 解析 Endpoint；无显式 Endpoint ID 入参 | `CONTRADICTION` | 不可路由时仍可用过期地址（EP-P1-06） |

## 3. 发现清单（本文件主责）

| ID | 级别 | 发现 | 关键证据 |
|---|---|---|---|
| EP-P0-01 | P0 | 零 Endpoint/零 enabled Node 仍通过 `sources.base_url` 进入候选并拨号；单 Endpoint 快路径还关闭了“全部不可用”排除 | `sources.go:232`、`:284-287`、`:336-339`、`:409-412`；`scheduler.go:580`；`runner.go:206` |
| EP-P0-02 | P0 | 旧 Source PATCH 仍是生产地址修改入口；`ReplaceEndpoint()` 先新建 1 行再退役该 Node 全部 enabled 行，多 Endpoint Node 被静默压缩为 1 个 | `api.go:990-991`；`manage.go:95`；`host.go:233-277` |
| EP-P1-01 | P1 | FakeIP literal 准入未落在 Store 写入边界：POST Endpoint、AddEndpoint、Retire、Replace、Merge、迁移均无检查；`fc00::/18` 仅按 ULA 处理，`AllowPrivate=true` 可放行 | `endpoints.go:164-225`；`host.go:205-298`；`merge.go:391-407`；`migrate_inplace.go:836-839`；`safehttp.go:61-87`、`:138-159` |
| EP-P1-03 | P1 | `ReplaceEndpoint()` 在退役旧行前插入新 Origin；改到同 Node 已有 Origin（含双地址互换）触发 `UNIQUE(node_id,origin)` | `host.go:255-277`；`canonical.sql:81` |
| EP-P1-04 | P1 | 多个旧 Endpoint 存在同一 Host Realm 时，逐行复制到同一 `(newID,host)` 触发主键冲突，整笔回滚 | `host.go:266-272`；`canonical.sql:96`（`PRIMARY KEY(endpoint_id,host)`） |
| EP-P1-05 | P1 | 正式 Endpoint 写入未统一 `BEGIN IMMEDIATE`/`...Conn` helper：AddSource、AddEndpoint、RetireEndpoint、SetEndpointPreferred 用普通 `db.Begin()`，SetEndpointEnabled 为 autocommit；AddSource 保留独立 Endpoint INSERT、独立 `policySeedForSource()`（`SetRepoHost()` 在 `host.go:153` 也独立调用），且 Realm 先于 Host caps；`RestoreSource()` 还经 `SetStatusWhy()` 普通 `Begin()` 写全部 Endpoint 的 `policy_gen` | `store.go:539`、`:583-655`、`:659-690`、`:969-1021`；`endpoints.go:169`、`:229`、`:387`、`:413-420`；`host.go:153`、`:375-397`；任务书 `R0.26:391-393`、`:548-556`、`:575` |
| EP-P1-07 | P1 | 旧 PATCH 在 `normalizeURL`（去尾斜杠、地址校验，但未归一大小写）后仅与单个 `cur.BaseURL` 比较，未与未退役 Endpoint 集合比较；未返回 `400 endpoint_change_requires_endpoints_api` | `api.go:980-991`；任务书 `:992-996` |
| EP-P1-08 | P1 | `PUT /api/sources/{id}/endpoints` 与 `BatchUpdateEndpoints()` 不存在；POST/DELETE 单项是唯一集合变更方式 | `api/endpoints.go:31-73`；全仓无实现 |
| EP-P1-10 | P1 | `SetEndpointEnabled(true)` 仅按 id 更新，不校验退役；已退役 Endpoint 可被重新 `enabled=1`，沿用 `#retired-` Origin 与旧 ID | `endpoints.go:413-420`；`api/endpoints.go:117-139` |
| EP-P2-01 | P2 | `AddSource()` 把原始 `BaseURL` 写入 `sources.base_url`，而初始 Endpoint 的 origin 使用 `NormalizeEndpoint()` 结果；尾斜杠、大小写、默认端口等会造成镜像与身份不一致 | `store.go:544`、`:584-597` |
| EP-P2-02 | P2 | 无统一 tombstone 识别 helper/SQL 谓词；`RetireEndpoint()` 重复调用会追加第二个 `#retired-` 后缀；列表直接返回含退役行 | `endpoints.go:113-143`、`:228-249`；`host.go:274` |
| EP-P2-03 | P2 | 迁移 `backfillEndpointsTx()` 直接 `INSERT source_endpoints`，不复用 `NormalizeEndpoint()`：未拒绝 userinfo/path/query、未小写/去尾点、未归一 IPv4-mapped，也无 FakeIP 门禁 | `migrate_inplace.go:798-839` |
| EP-P2-04 | P2 | `tls_server_name` 只在 INSERT 时写入，无同 ID 更新、规范化或 gen+1，SNI 无法随证书轮换修正 | `endpoints.go:198-201`；`host.go:255-258`；全仓无 `UPDATE ... SET tls_server_name` |
| EP-P2-05 | P2 | `NodeEndpoints()` 按 `Preferred` 升序排序，`SelectEndpoint()` 取第一条，导致非 preferred 行优先；与函数注释“人工首选优先”及其他 SQL `ORDER BY preferred DESC` 相反。当前生产无 `SelectEndpoint()`/`NodeEndpoints()` 调用点，属潜在缺陷 | `endpoints.go:315-338`、`:373-382`；`sources.go:232`；全仓生产无调用 |

## 4. 结论

- Endpoint 的静态身份规范化实现完整，但“地址集合变更”的正式入口缺失，旧 PATCH 仍承担生产改址并会压缩多 Endpoint 集合（P0）。
- 零 Endpoint/零 enabled 的不可路由规则未实现，候选 SQL 明确回退 `base_url`（P0）。
- 配额、FakeIP 准入、事务边界、`base_url` 原子镜像均存在系统性偏差（P1）。
- 本文件未运行任何构建、测试或运行时验证；所有结论均为 HEAD 上的静态代码事实。
