# G0 调用链取证（3.5.39 F04-F07）

- 代码基线 commit：`42fc9042a108cd9f399fecfdc224c8613a9d4e86`
- 基线映射：v3.5.38 代码候选 = `42fc904`（`internal/version/version.go:13` `const Version = "3.5.38"`；tag `v3.5.38`=`8f50afcd9dc656315a5b52418b1caa144539c64e` 为其后代，5 个 docs-only 提交，`git diff --stat 42fc904..v3.5.38 -- internal main.go go.mod go.sum` 为空）；旧基线 `v3.5.37`=`55aa964bef6bdacef2730e6c18cabe5b4a387034` 为其祖先（`55aa964..42fc904` 共 26 提交）
- F04-F07 关键文件与 `55aa964` 同 blob 实测见 `code-baseline-notes.txt` / `file-blobs.txt`，故行号与旧 v3.5.37 取证一致；本文件已在 42fc904 工作树逐点复核（replica/crossrun/metrics/scheduler/gateway/api/web）
- 任务书：`docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.11.md` §6.1「3.5.39 必须完成」1-6
- 只读取证，未运行 `go test`（不与后台基线计时冲突），未访问生产容器/数据库；线上 realm/频率类结论标 NOT_VERIFIED


## 1. F04 CrossRun（noop 结果语义）

### 1.1 状态创建与生命周期

| 位置 | 事实 |
| --- | --- |
| `internal/gateway/gateway.go:124` | `Gateway` 字段 `crossRuns *crossRunRing`。 |
| `internal/gateway/gateway.go:383` | 构造时 `crossRuns: newCrossRunRing(128)`（容量 128）。 |
| `internal/gateway/replica.go:812-831` | `fetchWithReplicas` 先 `replicaEligible`，命中后调用 `crossRegistryManifest`（`:829`）。 |
| `internal/gateway/replica.go:840` | `crossRegistryManifest` 入口。 |
| `internal/gateway/replica.go:841-843` | 再次 `!replicaEligible(plan, prev)` 直接 `return nil,false,nil`。**此时 `rec` 尚未创建，因此不产生任何 CrossRun 记录**。 |
| `internal/gateway/replica.go:846-853` | 创建 `rec := CrossRunState{At: g.now(), Mode: g.replicaMode(), RequestHint: sanitizeHint(plan.CacheKey), Outcome: "fail", CachePut: "skipped"}`。默认 `Outcome="fail"`。 |
| `internal/gateway/replica.go:854` | `defer func() { g.recordCrossRun(rec) }()`，覆盖此后所有返回路径。 |
| `internal/gateway/replica.go:856-857` | `targets, gen, err := g.replicaTargets(...)`；`rec.Generation = gen`。 |
| `internal/gateway/replica.go:867-872` | `rec.Candidates = len(targets)-1`；统计 `Nested`/`Sources`。 |
| `internal/gateway/replica.go:878-884` | race 且参选为空时退化为 sequential；`rec.Mode = mode` 记录实际生效模式。 |

### 1.2 全部返回路径与 defer 时的 Outcome

| 行 | 条件 | 返回 | `rec.Outcome` 落账值 | 语义（现状） |
| --- | --- | --- | --- | --- |
| `replica.go:842` | 不 eligible | `nil,false,nil` | **不记录**（rec 未创建） | 未进入 CrossRun |
| `replica.go:861-862` | `replicaTargets` 读配置/存储出错 | `nil,false,nil` | `"fail"`（显式赋值） | 真正配置读取错误，应保持 fail |
| `replica.go:864-865` | `len(targets) < 2` | `nil,false,nil` | `"fail"`（默认值，**未改写**） | **F04 目标路径：候选不足被记 fail** |
| `replica.go:896-898` | sequential 提交缓存失败 | `nil,true,cerr` | `"fail"`（`:897`） | 真实提交失败 |
| `replica.go:900-906` | sequential 成功 | `e,true,nil` | `"ok"`（`:901`） | 成功 |
| `replica.go:908` | sequential 所有副本失败 | `nil,false,nil` | `"fail"`（默认值） | 已实际尝试但全部失败（G1 判定 fail 或 noop） |
| `replica.go:1022` | race 胜者下标越界 | `nil,false,nil` | `"fail"`（默认值） | 内部异常路径 |
| `replica.go:1031` | 可变 Tag 与权威不一致 | `nil,false,nil` | `"fail"`（默认值） | 已尝试，回退顺序路径 |
| `replica.go:1043-1050` | race 胜者 + 提交成功 | `e,true,nil` | `"ok"` | 成功 |
| `replica.go:1046-1047` | race 胜者 + 提交失败 | `nil,true,cerr` | **仍为 `"ok"`**（`:1043` 已置 ok，`:1047` 只改 `CachePut="rejected"`，未回写 Outcome） | **不一致：真实提交失败却记 ok** |
| `replica.go:1069-1077` | 权威正文兜底成功 | `e,true,nil` | `"fallback"`（`:1069`） | 回退 |
| `replica.go:1073-1074` | 权威兜底 + 提交失败 | `nil,true,cerr` | `"fallback"`（未改写） | 提交失败仍记 fallback |
| `replica.go:1081` | 无结论 | `nil,false,nil` | `"fail"`（默认值） | 竞速无胜者且无权威正文 |

结论：`Outcome` 只在 `:861`、`:897`、`:901`、`:1043`、`:1069` 被显式写入；其余路径依赖默认 `"fail"`。`noop` 仅应覆盖 `:865`（候选不足）等“未形成有效调度尝试”的路径，不能覆盖 `:862`（配置错误）、`:897/:1047/:1074`（提交失败）、`:908/:1081`（真实尝试后失败）等，具体分类 G1 冻结。

### 1.3 环形缓冲与记录

| 位置 | 事实 |
| --- | --- |
| `internal/gateway/crossrun.go:14-33` | `CrossRunState` 18 个字段；`Outcome` 注释在 `:25`，当前只写 `ok / fallback / fail`。 |
| `crossrun.go:37-43` | `crossRunRing{mu, buf, head, count, seq}`。 |
| `crossrun.go:45-50` | `newCrossRunRing(capacity)`，`capacity<=0` 时默认 128。 |
| `crossrun.go:52-68` | `add`：`seq++`，满后覆盖最旧并推进 `head`。 |
| `crossrun.go:70-85` | `snapshot(limit)`：返回最新在前、按 `limit` 截断。 |
| `crossrun.go:88-98` | `recordCrossRun`：`g==nil || g.crossRuns==nil` 静默跳过；`At` 为零则填 `time.Now()`；`crossRuns.add(s)`；**`:97` 调用 `metrics.CrossRun(s.Mode, s.Outcome, s.VoteState)`**，ring 与指标同源。 |
| `crossrun.go:101-106` | `CrossRunSnapshot`：nil 安全返回空切片。 |
| `crossrun.go:109-119` | `sanitizeHint`：去掉 `?` 后查询串，截断到 120 字符。 |

### 1.4 API / Web 消费者

| 位置 | 事实 |
| --- | --- |
| `internal/api/api.go:278` | 路由 `/api/cross-runs` 挂 `guard(s.crossRuns)`（只读、需登录，无 csrf）。`guard` 定义在 `internal/api/api.go:194-220`。 |
| `internal/api/api.go:276` | 路由 `/api/cross-registry` 挂 `guard(csrf(s.crossRegistry))`。 |
| `internal/api/crossregistry.go:118-139` | `crossRuns` 只接受 GET（非 GET 405，`:120-124`）；`limit` 默认 50、上限 128（`:126-129`）；`s.gw.CrossRunSnapshot(limit)`（`:131-134`）；空则 `[]`（`:135-137`）；输出 `{"items": items}`（`:139`）。**不裁剪/校验 `outcome` 值**，原样 JSON 输出 `CrossRunState`。 |
| `internal/api/crossregistry.go:25-116` | `crossRegistry`（`/api/cross-registry`）只返回/修改 B 配置（enabled/mode/sort_mode/selected/starred/dynamic_state），**不消费 CrossRun outcome**。 |
| `internal/api/web/index.html:399-401` | 审计面板 `id="crossRuns"` / `id="crossRunsBody"`。 |
| `index.html:1078` | `loadCrossRuns` 调用 `/api/cross-runs?limit=8` 存入 `CROSS_RUNS`。 |
| `index.html:1084` | 概览 KPI “最近调度” 直接显示 `recent.outcome`。 |
| `index.html:1086` | 概览“最近调度记录”逐条显示 `r.outcome`；另 `:2096` 详情弹窗显示 `r.outcome`。 |
| `index.html:2188-2208` | `loadCrossRuns()` 调 `/api/cross-runs?limit=30`（`:2192`），`:2200` 显示 `结果 ` + `r.outcome`；`:2210` 展开时加载。 |

Web 端只做字符串展示，不做枚举白名单；新增 `noop` 无需前端分支即可显示，但文案/图例是否需要更新由 G1 决定。

### 1.5 Metrics 封闭集合与导出

| 位置 | 事实 |
| --- | --- |
| `internal/metrics/metrics.go:426-445` | `CrossRun(mode, outcome, vote)`。 |
| `metrics.go:427` | `modes` 封闭集合 `{sequential, race}`。 |
| `metrics.go:428` | `outcomes` 封闭集合 **`{ok, fallback, fail}`**（当前不含 `noop`）。 |
| `metrics.go:429` | `votes` 封闭集合 `{confirmed, mismatch, authority_compare, window_closed, collecting, none}`。 |
| `metrics.go:430-437` | 未知 mode/outcome 折叠为 `"other"`，未知 vote 折叠为 `"none"`。 |
| `metrics.go:444` | 计数键 `mode+"|"+outcome+"|"+vote`，在 `r.mu` 下自增。 |
| `metrics.go:1196-1207` | 导出 `mirrorlens_cross_run_total{mode,outcome,vote}`（`:1205`）；未识别的三段键回退为 `other/other/none`（`:1201-1203`）。 |

现状：若仅把 `rec.Outcome` 改为 `noop` 而不改 `metrics.go:428`，`cross_run_total` 会把 `noop` 折叠进 `outcome="other"`，而 `/api/cross-runs` 与 Web 显示 `noop`，造成消费者不一致（正是 T39-06 要防的）。

### 1.6 历史记录

CrossRun 状态仅存于进程内环形缓冲（`crossrun.go:37-68`），不落库；重启即清空。因此不存在历史数据迁移/伪造问题，只需在文档/面板注明 `noop` 语义起始版本与时间点。

---

## 2. F05 源请求阶段隔离

### 2.1 `metrics.SourceResult`

| 位置 | 事实 |
| --- | --- |
| `internal/metrics/metrics.go:353-379` | 签名 `SourceResult(kind string, res SourceResultKind, code int, mode string, d time.Duration)`。 |
| `metrics.go:329-350` | `SourceResultKind`：`SourceOK` / `SourceNeutral` / `SourceFail`，`label()` 返回 `ok`/`neutral`/`fail`。 |
| `metrics.go:362` | `r.srcReq[srcKey{kind, label}]++`（旧指标计数）。 |
| `metrics.go:366-368` | `code>0 && res != SourceNeutral` 时 `r.srcResp[kind]++`（429 率分母）。 |
| `metrics.go:369-371` | `code==429` 时 `r.src429[kind]++`。 |
| `metrics.go:372-378` | `d>0` 时按 `{kind, mode}` 记 `source_fetch_duration_seconds` 直方图。 |
| `metrics.go:1123-1128` | 导出 `source_requests_total{kind,result}`（`:1127`），**无 stage 标签**。 |
| `metrics.go:1222-1227`、`1384-1429` | 导出 `source_fetch_duration_seconds{kind,mode}`（`writeHist2`，`:1424/:1428/:1429`），`mode` 直接来自 `Hint.Mode`。 |

### 2.2 全部生产调用点（`metrics.SourceResult`）

全仓仅 2 处生产调用（另有 12 处测试调用，见 `test-inventory.md`）：

1. `internal/scheduler/scheduler.go:1424` — `reportStaleMetrics`（定义 `:1416-1425`）。
   - 调用者：`ReportOutcome` 的旧配置代次分支 `:1503` 与归属失效分支 `:1510`。
   - 结果映射：`OutcomeOK→SourceOK`，`OutcomeFail→SourceFail`，其余（Miss/Auth/LocalEgress）→`SourceNeutral`（`:1417-1423`）。
2. `internal/scheduler/scheduler.go:1575` — `ReportOutcome` 正常路径（定义 `:1432-1586`）。
   - 结果映射：`:1568-1574` 同上。
   - `code`/`mode` 来自 `hints[0]`（`:1437-1443`）；`mode==""` 归一为 `"other"`（`:1441-1443`）。

### 2.3 `ReportOutcome` 全部调用点（生产）

直接调用（`ReportOutcome(`）：

| 位置 | 函数 | 说明 |
| --- | --- | --- |
| `internal/scheduler/scheduler.go:1396` | `Report`（兼容包装，`:1391-1397`） | `Report` 调用方见下 |
| `internal/gateway/fakeip_errors.go:44` | `reportSourceError` | `OutcomeLocalEgress`（本地出站失败，无上游 HTTP） |
| `internal/gateway/registryrace.go:488` | 同 Host 竞速默认分支 | `Hint{Code: code}`（无 Mode） |
| `internal/gateway/gateway.go:1443` | `settleTarget` 404/410 | `OutcomeMiss`，`Mode:"single"` |
| `internal/gateway/gateway.go:1457` | `settleTarget` 401/403 | `OutcomeAuth`，`Mode:"single"` |
| `internal/gateway/gateway.go:1935` | `pickUpstream` 对冲默认分支 | `Hint{Code,RetryAfter}`（无 Mode，`:1922-1924`） |
| `internal/gateway/parallel.go:1539` | `reportSource`（统一出口，`:1521-1540`） | 见下 `reportSource` 调用方 |

`Report` 调用（经 `scheduler.go:1396`）：

- `internal/gateway/gateway.go:1419`（`settleTarget` 成功，`Mode:"single"`）
- `internal/gateway/gateway.go:1516`（`settleTarget` 一般失败，`hint` 在 `:1511-1515` 构造，无 Mode）

`reportSource` 调用方（全部经 `parallel.go:1539`）：

- `internal/gateway/parallel.go:1030`（并行填充整份校验失败且单源，无 hints）
- `internal/gateway/parallel.go:1079`（并行填充每源失败，`Mode:"parallel"`）
- `internal/gateway/parallel.go:1084`（并行填充每源成功，`Mode:"parallel"`）
- `internal/gateway/parallel.go:1370`（`probeTarget` Range 预检 HTTP 状态失败，`Mode:"chunk"`）
- `internal/gateway/parallel.go:1389`（`probeTarget` Range 预检异常 206，`Mode:"chunk"`）
- `internal/gateway/midparallel.go:385`（中途并行每源失败，`Mode:"midparallel"`）
- `internal/gateway/midparallel.go:388`（中途并行每源成功，`Mode:"midparallel"`）
- `internal/gateway/registry.go:417`（HEAD 200，`Mode:"head"`）
- `internal/gateway/registry.go:427`（HEAD 401/403，`Mode:"head"`）
- `internal/gateway/registry.go:438`（HEAD 404/410，`Mode:"head"`）
- `internal/gateway/registry.go:441`（HEAD 其它状态，`Mode:"head"`）
- `internal/gateway/stream.go:694`（流式 404/410，`Mode:"stream"`）
- `internal/gateway/stream.go:708`（流式 401/403，无 Mode）
- `internal/gateway/stream.go:954`（流式结束 deferred 结算，`Mode:"stream"`）
- `internal/gateway/stream.go:2033`（`reportPass`，`Mode:"pass"`）
- `internal/gateway/handover.go:294-295`（后台交接探测失败，`Mode:"handover_probe"`）
- `internal/gateway/fakeip_errors.go:39`、`:54`（`reportSourceError` 转发到 `reportSource`）

`reportSourceError` 调用方（经 `fakeip_errors.go:44` 或 `:39/:54`）：

- `internal/gateway/gateway.go:1383`（`settleTarget` 网络/策略错误，无 hints）
- `internal/gateway/gateway.go:1870`（对冲 `r.err`，`Mode:"hedge"`）
- `internal/gateway/parallel.go:1350`（`probeTarget` Range 预检传输失败，无 hints）
- `internal/gateway/registry.go:411`（HEAD 传输失败，`Mode:"head"`）
- `internal/gateway/registryrace.go:376`（竞速传输失败，`Mode:"race"`）
- `internal/gateway/stream.go:682`（流式传输/策略错误，无 hints）
- `internal/gateway/stream.go:1909`（直通回源错误，`Mode:"pass"`）

### 2.4 各调用点业务阶段登记（G0 事实分类，G1 冻结）

| 调用点 | 请求类型 | 阶段（事实） | 真实正文回源 | 影响源成功率/熔断 | 影响 429 分母 | 产生 Source Events |
| --- | --- | --- | --- | --- | --- | --- |
| `gateway.go:1419` | 单流 GET 成功 | fetch | 是 | 是（OK） | 是（code=200） | 是（正常 persist `scheduler.go:1585`） |
| `gateway.go:1443` | 单流 404/410 | fetch | 是 | 否（Neutral） | 否（Neutral 跳过 `:366`） | 是 |
| `gateway.go:1457` | 单流 401/403 | fetch | 是 | 否（Neutral） | 否 | 是 |
| `gateway.go:1516` | 单流失败 | fetch | 是 | 是（Fail） | 视 code | 是 |
| `gateway.go:1935` | 响应头对冲失败 | fetch | 是 | 是 | 视 code | 是 |
| `gateway.go:1383` | 单流传输/策略错误 | fetch | 是（未拿到响应） | 是（若非中性错误） | 否（code=0） | 是 |
| `gateway.go:1870` | 对冲传输错误 | fetch | 是 | 是 | 否 | 是 |
| `registryrace.go:376` | 同 Host 竞速传输错误 | fetch | 是 | 是 | 否 | 是 |
| `registryrace.go:488` | 同 Host 竞速失败分支 | fetch | 是 | 是 | 视 code | 是 |
| `parallel.go:1030` | 并行填充整份哈希失败（单源） | fetch | 是 | 是 | 否（无 code） | 是 |
| `parallel.go:1079` | 并行分片每源失败 | fetch | 是 | 是 | 视 code | 是 |
| `parallel.go:1084` | 并行分片每源成功 | fetch | 是 | 是（OK） | 是（206） | 是 |
| `midparallel.go:385/388` | 中途并行每源失败/成功 | fetch | 是 | 是 | 视 code | 是 |
| `parallel.go:1350` | Range 预检传输失败（`probeTarget`） | **probe** | 否（1 字节探测） | 是（Fail） | 否（code=0） | 是 |
| `parallel.go:1370` | Range 预检非 206 且源故障状态（`probeTarget`） | **probe** | 否 | 是（Fail） | 是（若 429） | 是 |
| `parallel.go:1389` | Range 预检异常 206（`probeTarget`） | **probe** | 否 | 是（Fail） | 是（206） | 是 |
| `registry.go:411/417/427/438/441` | 客户端 HEAD 请求 | 事实为 HEAD（无正文）；归 probe 或 other 需 G1 冻结 | 否（无 Body） | 是 | 是 | 是 |
| `stream.go:682/694/708/954` | 流式正文传输 | fetch | 是 | 是 | 是 | 是 |
| `stream.go:1909/2033` | 直通（pass）回源 | fetch（无缓存落盘） | 是 | 是 | 是 | 是 |
| `handover.go:294` | 后台交接探测 | probe | 是（探测读取） | 是 | 是 | 是 |
| `fakeip_errors.go:44` | 本地出站失败 | other | 否 | 否（LocalEgress 中性） | 否 | 是 |

关键事实：`parallel.go:1331` 的 `probeTarget` 是 Range 预检；其失败通过 `reportSourceError`（`:1350`）和 `reportSource`（`:1370/:1389`）进入与正文回源完全相同的 `ReportOutcome → SourceResult` 路径，且 `:1370/:1389` 把 `Mode` 写成 `"chunk"`（与正文分片不可区分）。`parallel.go:1079/1084` 是并行填充正文分片结果，不是预检（T39-10 提到的 `parallel.go:1539` 是两者的共同出口）。

### 2.5 `Hint` 结构与 `Hint.Mode` 全部写入值

`Hint` 定义在 `internal/scheduler/scheduler.go:1363-1371`：

- `Code int`（`:1365`）
- `Mode string`（`:1368`，注释为耗时口径：single 整次 / stream 首字节 / chunk 单段）
- `RetryAfter time.Duration`（`:1370`）
- **无 stage 字段**（与任务书 §3.4 第 6 条一致）。

`ReportOutcome` 读取：`code, mode = hints[0].Code, hints[0].Mode`（`:1439`）；`mode==""` → `"other"`（`:1441-1443`）。

全部写入点（生产）：

| 位置 | `Mode` 值 |
| --- | --- |
| `internal/gateway/gateway.go:1419` | `"single"` |
| `internal/gateway/gateway.go:1443` | `"single"` |
| `internal/gateway/gateway.go:1457` | `"single"` |
| `internal/gateway/gateway.go:1511-1516` | 空（→`other`） |
| `internal/gateway/gateway.go:1870` | `"hedge"` |
| `internal/gateway/gateway.go:1922-1935` | 空（→`other`） |
| `internal/gateway/registryrace.go:376` | `"race"` |
| `internal/gateway/registryrace.go:488` | 空（→`other`） |
| `internal/gateway/parallel.go:1079` | `"parallel"` |
| `internal/gateway/parallel.go:1084` | `"parallel"` |
| `internal/gateway/parallel.go:1370` | `"chunk"` |
| `internal/gateway/parallel.go:1389` | `"chunk"` |
| `internal/gateway/midparallel.go:385` | `"midparallel"` |
| `internal/gateway/midparallel.go:388` | `"midparallel"` |
| `internal/gateway/registry.go:411` | `"head"` |
| `internal/gateway/registry.go:417` | `"head"` |
| `internal/gateway/registry.go:427` | `"head"` |
| `internal/gateway/registry.go:438` | `"head"` |
| `internal/gateway/registry.go:441` | `"head"` |
| `internal/gateway/stream.go:694` | `"stream"` |
| `internal/gateway/stream.go:708` | 空（→`other`） |
| `internal/gateway/stream.go:954` | `"stream"` |
| `internal/gateway/stream.go:1909` | `"pass"` |
| `internal/gateway/stream.go:2033` | `"pass"` |
| `internal/gateway/handover.go:295` | `"handover_probe"` |
| `internal/gateway/fakeip_errors.go:44`（转发 hints） | 沿用调用方值 |
| `internal/gateway/parallel.go:1030/1350`、`gateway.go:1383`、`stream.go:682`、`registry.go:411`（部分） | 空（→`other`） |

实测 `Hint.Mode` 取值全集：`single`、`stream`、`chunk`、`parallel`、`midparallel`、`head`、`race`、`hedge`、`handover_probe`、`pass`，外加空串（`ReportOutcome` 归一为 `other`）。

未发现：`normal`、`mid` 作为 `Hint.Mode` 字面量。`normal`/`handover` 仅出现在 `internal/scheduler/lease.go:39` 与 `:41` 的 `LeaseKind.String()`，不是 `Hint.Mode`。

### 2.6 `kind` 可能为 `registry:<host>`

- `internal/adapter/adapter.go:164-169`：`Plan.Sched()` 返回 `SchedKey`（非空）否则 `Kind`。
- `internal/adapter/registryadapter/registry.go:447-452`：多源 foreign Host（非 ghcr）时 `sched()` 返回 `kind="registry"`、`schedKey="registry:"+host`；`:375`、`:415` 把 `SchedKey` 写入 Manifest/Blob Plan。
- 网关所有 `ReportOutcome` 调用使用 `plan.Sched()`（如 `gateway.go:1419`、`parallel.go:1539` 的调用方），因此 `ReportOutcome` 的 `kind` 可能是 `registry:<host>`；`SourceResult` 的 `kind` 标签同样可能带 Host（既有测试 `internal/metrics/neutral_test.go:13-18` 直接使用 `"registry:quay.io"`）。
- 若新指标直接复用 `kind` 会违反 §7.3 基数约束；需要归一为封闭协议族（`registry:<host>→registry`，未知→`other`）。

---

## 3. F06 Stale 诊断出口

| 位置 | 事实 |
| --- | --- |
| `internal/scheduler/scheduler.go:129-139` | `StaleOutcomeEvent` 字段：`SourceID`、`Kind`、`Epoch`、`Gen`、`Outcome`、`Code`、`Rev`、**`Token uint64`（`:137`）**、`At`。**无 `reason` 字段**。 |
| `scheduler.go:200-204` | `Scheduler` 字段 `staleMu sync.Mutex`、`staleEvents []StaleOutcomeEvent`；注释说明进程内 append-only、不落库。 |
| `scheduler.go:142-151` | `StaleOutcomeEvents()`：`staleMu` 加锁、`copy` 全量快照返回。 |
| `scheduler.go:1401-1414` | `noteStaleOutcome`：`staleMu` 加锁；`const staleEventMax = 256`（`:1404`）；`len>=256` 时 `copy` 保留最后 255 条再截到 255（`:1405-1408`），随后 append 新事件（`:1409-1412`）。实际为有界切片（保留最近 256 条），非环形索引结构，无 TTL；顺序为旧→新。 |
| `scheduler.go:1492-1505` | 触发路径 1：`c.Epoch != 0 && c.Epoch != s.schedEpoch`（旧配置代次）；释放匹配探测令牌后 `noteStaleOutcome`（`:1502`）+ `reportStaleMetrics`（`:1503`）。 |
| `scheduler.go:1467-1491`、`1506-1512` | 触发路径 2：`stale` 非空（`unowned` `:1473/:1490`、`token_mismatch` `:1477/:1485`）；`noteStaleOutcome`（`:1509`）+ `reportStaleMetrics`（`:1510`）。 |
| `scheduler.go:1416-1425` | `reportStaleMetrics`：仅把 `Outcome` 映射后调用 `metrics.SourceResult`（`:1424`）；**没有 stale 专属指标**。 |
| `scheduler.go:306` | `persistFn = st.RecordOutcome`（`store/sources.go:1045-1051` 写 Source Events）。Stale 分支在 `:1504/:1511` 提前 return，**不调用 `persist`，因此不进持久化 `source_events`**。 |
| 消费者检索 | `StaleOutcomeEvents` 全仓仅测试调用：`internal/scheduler/g1_a_test.go:584`、`:627`；`internal/scheduler/g3_fix_test.go:248`。生产代码无任何调用者。 |
| API 出口 | `internal/api/api.go:55` `Server` 持有 `sch *scheduler.Scheduler`（`New` 签名 `:98`），但 `internal/api` 生产代码无 stale 查询路由；`api.go:276/278` 现有 `/api/cross-registry`、`/api/cross-runs` 均未涉及 stale。`guard` 位于 `api.go:194-220`。 |

结论：当前 Stale 结果只进内存事件账与旧 `source_requests_total` 计数，无持久化、无 API/UI 出口；新增查询 API 需要从 `api.Server.sch` 取 `StaleOutcomeEvents()`，并另建 DTO 排除 `Token`（`:137`）。

---

## 4. F07 候选源数量维度

| 位置 | 事实 |
| --- | --- |
| `internal/metrics/metrics.go:700-708` | `SourceCandidates(n int)`：`current==nil || n<0` 直接返回；`r.cand.observe(float64(n), candBuckets)`（`:707`）。**无 mode/kind 参数**。 |
| `metrics.go:137`、`:239` | `cand *hist`，初始化 `newHist(candBuckets)`。 |
| `metrics.go:55` | `candBuckets = {1,2,3,5,8,12,20}`。 |
| `metrics.go:1284-1296` | 导出 `source_candidate_count` Histogram，仅 `le` 标签，无 mode/kind（`:1290/:1293/:1294/:1295`）。 |
| `internal/gateway/gateway.go:1146`、`:1158-1159` | `targets()` 调 `g.sched.Candidates(plan.Sched())` 后 `metrics.SourceCandidates(len(cands))`（`:1159`）。 |
| `internal/gateway/gateway.go:1193`、`:1214-1215` | `parallelTargetsN()` 调 `g.sched.CandidatesN(plan.Sched(), n)` 后 `metrics.SourceCandidates(len(cands))`（`:1215`）。 |
| 其它同名调用 | `store.Store.SourceCandidates`（`internal/store/sources.go:254`）是不同函数，调用点 `internal/api/api.go:569`、`internal/scheduler/scheduler.go:799` 等，不写指标。 |

生产写入点仅 `gateway.go:1159` 与 `gateway.go:1215` 两处；两处 `kind` 实参均为 `plan.Sched()`（可能是 `registry:<host>`），但目前 `SourceCandidates` 未记录该值。`mode` 在当前调用点没有可用参数（请求/调度模式需由 G1 决定来源，如 `Hint.Mode` 或调用上下文），且 `Hint.Mode` 实测 10 值 + 空串，不能直接作为未收敛标签。