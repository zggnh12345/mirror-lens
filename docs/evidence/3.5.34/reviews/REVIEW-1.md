# Mirror Lens 3.5.34 独立只读复核报告

- 仓库：`/opt/data/cache/scratch/ml-3.5.34/repo`
- 分支/提交：`release/3.5.34`，基线 `34967317b7fbf80b76ba2f1904e9b82bff119562`，复核 HEAD `6e33d6d`
- 实现提交：`8d3564e`、`fd49dba`、`f311179`、`b588933`，证据归档 `6e33d6d`
- 任务书：`docs/3.5.34-unattended-delivery-R0.1.md`（SHA-256 `537c8886...88bc` 与证据一致）
- 方式：只读审查 + `go test`；未修改仓库、未提交
- 复核环境：`go version go1.27.3 linux/amd64`，`TMPDIR=/tmp`，`gofmt -l .` 空、`go vet ./...` OK、`go build ./...` OK、`go test ./... -count=1` 全绿

---

## 1. 冻结契约逐项核对

### 1.1 问题 1：配置代次与候选缓存失效拆分

| 契约要求 | 结论 | 说明 |
|---|---|---|
| 配置/生命周期写口递增 `schedEpoch` 并清候选缓存 | 基本实现 | `Scheduler.Invalidate()` / `InvalidateLists()` 均 `schedEpoch++` + 清 lists；`schedorder.go:58`、`crossregistry.go:96`、`starrace.go:127` 保持 `InvalidateLists()`；`Engine.ConfigChanged()` 经 `OnConfigChange` 调用 `sched.Invalidate`（`main.go:546`）；`Engine.InvalidateSource()` 改走 `ConfigChanged()`（`runner.go:159`）；API 组/源/主机管理写口均改为 `ConfigChanged()`（`api.go`、`hosts.go`、`manage.go`）。 |
| 运行期探测/统计写回只清候选缓存、不递增代次 | 已实现 | `InvalidateCandidates()` 只清 `lists`（`scheduler.go:380-389`）；`main.go:545` `OnChange(sched.InvalidateCandidates)`；`main.go:579` HostProbeRunner 回调改用 `InvalidateCandidates`；`parallel.go:771` Range 写回改用 `InvalidateCandidates`；`runner.go:597`、`p0_1_pipeline.go:214` 保持 `Changed()`（走 `OnChange`）。 |
| `reselect()` 跨代不重复派发已失败/超时源，`MaxReselect` 与 fail-closed 不变 | 已实现但有边界瑕疵 | `stream.go:376` 新增 `tried`，`stream.go:429-432` 跳过已尝试候选，`stream.go:458-460` 记录；`reselect()` 不再清空 `seen`，保持 `MaxReselect` 限制。瑕疵见 F6。 |
| 全仓调用点分类无遗漏 | 基本符合，存在需确认边界 | 非测试代码中：管理 API 写口全部 `ConfigChanged` / `InvalidateLists`；运行期 `Changed` 仅剩 `runner.go:597`、`p0_1_pipeline.go:214`、`manage.go:171/177`（`Wake`）；`Wake` 唯一生产调用点是 `POST /api/sources`（`api.go:750`），仅清候选不推进代次；`ArchiveSource`（`manage.go:131`）`notify=false` 完全不通知调度器（见 F7）。 |

验收测试：4 个具名测试均存在且通过。但 `TestMissingAllCandidatesStillFailsClosed` 仅断言调度器空候选，不覆盖契约所述 gateway 重选后无新候选的 fail-closed/不空转（见 F4）。

### 1.2 问题 2：旧 `pin_host` 迁移与信任中转可见性

| 契约要求 | 结论 | 说明 |
|---|---|---|
| 仅处理 `trusted=1 AND enabled=1 AND pin_host='' AND pin_state='confirmed'` | 已实现 | `store/trusted.go:99-120` 查询条件逐字匹配；`BackfillRelayPinHost` / `MigrateLegacyRelayPin` 的 UPDATE 也带同一 WHERE（`:126-129`、`:140-143`），并发变化安全 no-op。 |
| 取当前可路由 Endpoint Origin 计算 `want=RelayHost(origin)` | 已实现 | `relay_pin.go:142` 使用 `SourceRouteOrigin`（按 preferred/id 取当前路由源）；无路由 `!ok` 直接 continue，`ListTrustedRelays` 标 `source_not_routable` fail-closed（`trusted.go:56-63`）。 |
| 保留 `confirmed` 条件：旧 IP 全严格公网且至少命中当前解析 | 已实现 | `relay_pin.go:153-167`：`len(old)>0 && allStrictPublicIPs(old)` 且 `intersectsIPs(old,resolved)`；只回填 `pin_host`，保留 `pin_ipv4/6/confirmed_at/state`。 |
| 不一致：不沿用旧 IP，用当前合法公网解析写 pending，清 `pin_confirmed_at`，告警 + WARN 日志 | 行为实现，日志级别不符 | `relay_pin.go:168-175` 写 pending + 当前解析（`resolveRelayHost` 已严格公网过滤）并清 `pin_confirmed_at`；面板 alert 有 pending 告警；但日志是 `log.Printf`（生产经 `stdWriter` 落为 **INFO**，`logging.go:89-94`），非契约要求的 **WARN**（见 F2）。 |
| 解析失败：unresolved + `relay.pin_grace_hours` 窗口，到期 expired 停止拨号 | 已实现 | `relay_pin.go:178-186` 写 `unresolved` + `until`，清旧 IP；`ensurePins` 到期转 `expired`（`:303-309`）；`pinUsable` 拒绝 expired。 |
| 任何 Host/旧 IP 不一致绝不继续用旧地址 | 已实现 | 不一致路径清空旧 IP；Backfill 仅在全量严格公网且命中当前解析时执行；`ListTrustedRelays` 对空 Host 行原本即 fail-closed。 |
| 已 confirmed 不自动重解析/切 IP；24h 只读漂移巡检仅 WARN + 内存告警 | 行为实现，日志级别不符 + 启动时序瑕疵 | `ensurePins` 跳过 confirmed（`:300-301`）；`checkConfirmedPinDriftOnce` 只读、不改 pin（`:193-238`），`api.New` 启动 24h ticker（`api.go:110-118`）；仅 `log.Printf` INFO 不是 WARN（F2）；ticker 首次触发在 24h 后，频繁重启可能永不巡检（F8）。 |
| 总览/管理页暂停告警、退回官方前明确原因日志 | 已实现 | `/api/trusted` 返回 `alerts`（`trusted_api.go:78-130`），`index.html` 显示 `relayAlert`、`settings.html` 显示 `trAlert`；`private.go:150-168` 汇总暂停原因并 `pinWarn(0,"私有请求退回官方...")`；`TestPrivateFallbackLogsRelayPauseReason` 通过。 |

具名测试（5 项）及 3.5.28 回归 `TestEnsurePinsSkipsUnconfirmedStates` 均存在并通过。测试缺口见 F5、F9。

### 1.3 问题 3：HTTP/2 健康检查 + 失败降级

| 契约要求 | 结论 | 说明 |
|---|---|---|
| 全局保持 HTTP/2 默认开启；两处 Transport 配置 `HTTP2Config{SendPingTimeout:5s, PingTimeout:3s}`，内部常量、无配置键、不按源区分 | 已实现，但常量为 `var` | `safehttp.go:24-36` 定义 `HTTP2HealthConfig()`；`safehttp.go:40-53` `newHTTPTransport` 对 h2 主 Transport 设置 `tr.HTTP2`；`clientFor`（`:352-356`）与 `pinnedClient`（`pin.go:233-256`）均应用；未新增配置键/schema。但 `http2SendPingTimeout/http2PingTimeout` 是包级 `var`（非 `const`），测试可全局改写（F6-变体，见 F10）。 |
| HTTP/1.1 降级只针对连接级错误字符串，仅幂等 GET/HEAD，同一逻辑尝试最多一次 | 已实现 | `transport.go:84-119`：仅识别 `http2: timeout awaiting response headers` / `http2: client connection lost`；`http1FallbackEligible` 仅 GET/HEAD；`GuardedTransport.RoundTrip` / `HTTP1FallbackTransport.RoundTrip` 各只重试一次；POST 不重试；降级成功直接返回成功，失败返回原错误按既有逻辑记源失败。 |
| `ResponseHeaderTimeout` 保持 20s、TLS/拨号超时不变 | 已实现 | `safehttp.go:96-97` 默认仍 20s；`newHTTPTransport` 保持 10s TLS / 20s header；`pin.go` 保持 8s；测试 `TestResponseHeaderTimeoutRemains20s` 通过。 |
| 记录明确日志 | 已实现 | `transport.go:119` 记录 `上游 HTTP/2 连接失效（方法 Host），已降级 HTTP/1.1 重试一次`（不含凭据）。 |

具名测试全部存在并通过，但 gateway 层静默降级测试是 mock 非真实入口/socket（见 F3）。

### 1.4 非范围与全局约束

- 无 Schema 变更：`git diff --stat 3496731..6e33d6d -- internal/store/schema internal/config` 为空。
- 无新配置键：`internal/config` 无 diff。
- 未改 20s 阈值；pinned client 既有 8s 未改。
- 未新增按源/域名 HTTP/2 例外或白名单，未全局关闭 HTTP/2；已有 `probe/registryhost.go:753` 与 `sni.go:42-48` 的 HTTP/1.1 分支为基线既有、未在本次 diff 中改动。
- 未改 3.5.33 UI 修复：`index.html`/`settings.html` 仅新增信任中转告警与漂移展示。
- 未包含观测采集专项改动；未改凭据。
- 版本常量 `3.5.34` 已对齐；遗留测试名 `TestReleaseTarget3533`（`internal/version/release_target_test.go:9`）未更名（F11）。
- 任务书授权外动作（push/tag/Release/镜像/合并/部署）未在仓库中出现。

---

## 2. Findings

### P1（发布前必须修正）

**F1 — G5 受控验收证据缺失，G6 收尾证据不完整**
- 位置：`docs/evidence/3.5.34/`（无 `g5/` 目录）；`docs/evidence/3.5.34/README.md:1-40`
- 问题：任务书 §3 G5 明确要求“本地进程/容器真实 socket 复现 h2 静默降级、探测提交不打断在途请求、旧 pin_host 迁移/失败关闭三条链路，留运行期日志”；证据目录仅有 G0 取证与 G4 门禁，README 未声明 G5，也无任何运行期日志。同时 §4 要求的“先在副本库验证回滚读取”无证据；G4 的 `count20_*` 只跑了具名子集（README 已如实说明），并非任务书列出的受影响包含全包 20 轮。
- 建议：在干净 HEAD 上补齐 G5 三条链路的真实进程/socket 运行日志并归档到 `docs/evidence/3.5.34/g5/`，补副本库回滚读取验证记录，并在 README 标注对应命令/退出码/SHA-256；若 `-count=20` 口径确为具名子集，应在冻结契约或证据中明确接受标准。

**F2 — 迁移失败与 DNS 漂移日志为 INFO，不是契约要求的 WARN**
- 位置：`internal/api/relay_pin.go:174`（mismatch/pending）、`:184`（解析失败）、`:209`（漂移解析失败）、`:236`（漂移告警）；`internal/logging/logging.go:89-94`
- 问题：任务书 §2.2 要求“写 WARN 日志”“只写 WARN + 内存告警”。实现统一用 `log.Printf`，而 `logging.Setup` 将标准库 `log` 固定映射到 `slog.LevelInfo`，生产日志级别为 INFO，WARN 过滤/告警链路看不到；也没有测试断言日志级别。
- 建议：改用 `slog.Warn`（或新增 `logging.Warn` 封装）并带结构化字段（source id/name、old/new IP、reason）；`relay_pin.go:164` 的 verified 成功回填保持 INFO 审计日志。补测试捕获 slog 级别。

**F3 — `TestGatewayHTTP2SilentConnFallsBackToHTTP1Once` 是 mock 替身，未按契约验证真实 gateway 入口/socket**
- 位置：`internal/gateway/h2_health_test.go:83-113`
- 问题：契约要求“真实 gateway 入口在 h2 连接静默时同一请求降级 HTTP/1.1 成功一次；日志有原因”。该测试直接覆盖 `gw.cli.Transport` 为两个 `rtStub` 假 RoundTripper，既不经过真实 gateway 请求入口/`GuardedTransport`/连接池，也没有静默 socket，且未断言日志原因（只断言调用次数与响应）。真实 socket 测试只存在于 `safehttp` 包（`h2_fallback_test.go:140`），未覆盖 gateway 客户端装配（SNI/PTransport/registryAuth 包裹链）及 `pinnedClient` 的 HTTP/1.1 回退路径。
- 建议：新增使用真实 `Gateway` 客户端链（或真实 handler + 本地 h2 服务 + 静默代理）的测试，断言同一请求降级成功一次且日志包含降级原因；为 `pinnedClient` 增加真实 socket 回退测试（可复用 safehttp 的静默代理辅助）。

**F4 — `TestMissingAllCandidatesStillFailsClosed` 未覆盖契约定义的失败关闭语义**
- 位置：`internal/scheduler/invalidate_candidates_test.go:63-81`
- 问题：任务书 §2.1 该具名测试对应 `reselect()` “无新候选时仍返回失败，不空转”。当前测试仅验证调度器空库 `Candidates/CandidatesN` 返回空且 `EpochValid` 不变，完全没有经过 `Gateway.upstreamRequestFrom` 的重选路径；若 `tried` 逻辑在“全部候选已尝试 + 代次变化”下出现空转或错误地成功/无限重选，该测试不会失败。
- 建议：在 gateway 包新增/改写该测试：构造候选 A 已失败、随后代次失效、新快照仍只有 A（或空候选）且 `MaxReselect` 有限，断言请求返回失败（`scheduler config epoch superseded` 或最后错误）且 A 只被拨号一次、无活跃空转；保留现有 scheduler 单测可改名区分。

### P2（建议修正/补强）

**F5 — 迁移测试缺少“旧 IP 非公网但解析成功 → pending”分支**
- 位置：`internal/api/relay_migration_test.go:54-92`
- 问题：契约验收要求“旧 IP 不在当前解析结果或非公网 → 不沿用旧 IP，进入 pending/告警（或解析失败进入 unresolved/窗口）”。现有 mismatch 测试只覆盖“不在解析结果”；额外 grace 测试把“非公网旧 IP”和“解析失败”混在一起走 unresolved，未验证 `resolveRelayHost` 成功时非公网旧 IP 被清空并转 pending 的路径；也未断言返回告警/日志级别。
- 建议：补 `old=10.0.0.5, resolved=8.8.8.8` 用例断言 state=pending、v4=8.8.8.8、confirmed_at=0；可选断言 `slog` 收到 WARN 且 `/api/trusted` alerts 含该源。

**F6 — `tried` 在拿租约前即标记，可能把未真正派发的候选永久跳过**
- 位置：`internal/gateway/stream.go:429-432`、`:458-460`（其后才 `leaseForWaitDecision` / `EpochValid` 检查 / `doUpstream`）
- 问题：候选在租约获取失败、`errProbeBusy`、代次预占失败等情况下并未真正拨号，但已被 `tried` 标记；若随后发生重选，该源即使已恢复可用也不会被重新派发。契约语义是“已失败/超时/已尝试过的源”跨代不重复；同时注释写“保留在 seen 里”，实际使用独立 `tried` map。
- 建议：把 `tried[t.c.ID]=true` 移到租约成功并通过代次预占、即将调用 `doUpstream` 之前（或单独记“已实际派发”）；同步修正注释；补一条租约失败后重选仍可尝试该候选的测试。

**F7 — `Wake` 与 `ArchiveSource` 的调用点分类需确认**
- 位置：`internal/runner/manage.go:171,177`（`Wake` 仍 `Changed()`）；`manage.go:131-140`（`ArchiveSource` `notify=false`）；`internal/api/api.go:750`（`POST /api/sources` 走 `Wake`）
- 问题：全仓非测试 `Changed()` 尚余 `Wake`；新增源属于管理写口却只清候选缓存不推进 `schedEpoch`；`ArchiveSource` 归档生命周期写口完全不通知调度器，候选缓存最多保留一个 ListTTL。两者是否属于任务书“配置/生命周期写口保持递增”需确认；若属于，则是分类漏改。
- 建议：在分类清单中明确 `Wake`/归档语义；若将新增源/归档视为配置写口，改为 `ConfigChanged()`（归档需评估既有“不唤醒”测试），至少确保候选缓存即时失效与在途请求语义一致。

**F8 — confirmed 漂移巡检首次检查要等 24h，重启频繁时可能永不执行**
- 位置：`internal/api/api.go:110-118`
- 问题：`time.NewTicker(24 * time.Hour)` 首次触发在启动 24h 后；每日频繁重启或短生命周期进程会始终不巡检漂移，面板也无漂移告警。
- 建议：启动后先异步执行一次 `checkConfirmedPinDriftOnce()`（或先 `time.NewTimer(0)`），再进入 24h ticker；保持固定常量、无配置键。

**F9 — `relayPausedReason` 将窗口内 unresolved 也标为“已暂停/没有可用的钉住地址”，语义误导**
- 位置：`internal/api/relay_pin.go:262-279`；`trusted_api.go:95-107`；UI `index.html`/`settings.html`
- 问题：`pinUsable` 对 grace 窗口内 `unresolved` 返回 `(false, nil)`，仍通过系统解析拨号（`private.go:258-265` 明确计数并告警），并非暂停；但 `/api/trusted` 的 `relayPausedReason` 因 `pin_ipv4/6` 为空返回“没有可用的钉住地址”并标 `level=paused`，总览显示“信任中转已暂停”，与实际可用性不符；`TestRelayPausedVisibleInOverviewAPI` 只测窗口已过转 expired 的情况，未覆盖窗口内。
- 建议：为 `unresolved` 且在窗口内返回独立状态/原因（如“迁移窗口内未钉住，沿用系统解析”），`level` 用 warning/info；过期后再返回 paused/expired。补对应测试。

**F10 — HTTP/2 健康检查超时是可变 `var` 而非契约要求的内部常量**
- 位置：`internal/safehttp/safehttp.go:24-28`；`internal/safehttp/h2_fallback_test.go:141-143`
- 问题：契约为“值以内部常量定义”；实现为包级 `var` 供测试直接改写，存在测试并行/外部调用方误改风险。
- 建议：改为 `const http2SendPingTimeout = 5 * time.Second` / `const http2PingTimeout = 3 * time.Second`；测试通过 `export_test.go` 提供受控构造或可注入配置，避免全局改写。

**F11 — `http1FallbackEligible` 可能误拒带 `http.NoBody` 的 GET/HEAD**
- 位置：`internal/safehttp/transport.go:93-101`
- 问题：条件为 `req.Body == nil || req.GetBody != nil`；当调用方以 `http.NoBody` 构造 GET/HEAD 且 `GetBody == nil` 时，幂等请求被判定为不可降级，与“仅幂等 GET/HEAD 可重试一次”不完全一致。
- 建议：条件改为 `req.Body == nil || req.Body == http.NoBody || req.GetBody != nil`；补 GET + `http.NoBody` 回退用例。

**F12 — 版本测试名称残留 3.5.33；证据与测试收尾建议**
- 位置：`internal/version/release_target_test.go:9`（`TestReleaseTarget3533`）；`docs/evidence/3.5.34/README.md`
- 问题：版本断言已对齐 3.5.34 但测试函数名仍 3533；证据未附 `3.5.33` 硬编码断言枚举/对齐记录（仅有 commit diff）；`count20_store.log` 未覆盖新增 `BackfillRelayPinHost`/`MigrateLegacyRelayPin` 的 store 层测试（当前无这两个方法的独立并发 no-op 测试）。
- 建议：重命名测试并补枚举记录；为两个新 store 方法补条件 no-op（并发改 pin_host/pin_state/enabled/trusted）测试并纳入受影响包验证记录。

---

## 3. 独立复核执行结果

- `git status --short`：干净；`git diff --stat 3496731..6e33d6d -- internal/config internal/store/schema`：空。
- `gofmt -l .`：空输出。
- `go vet ./...`：RC=0。
- `go build ./...`：RC=0。
- `go test ./... -count=1`（HEAD `6e33d6d`）：全包通过。
- 具名验收测试定向执行（scheduler/safehttp/gateway/api/runner/store/version）：全部 PASS，包括：
  `TestProbeCacheInvalidateKeepsConfigEpochValid`、`TestConfigWriteBumpsEpochAndInvalidatesInflight`、`TestReselectPreservesSeenAcrossEpochChange`、`TestMissingAllCandidatesStillFailsClosed`、`TestSafeHTTPClientConfiguresHTTP2HealthCheck`、`TestHTTP1FallbackNotUsedForPostOrNonIdempotent`、`TestSilentHTTP2ConnectionDetectedWithinPingBudget`、`TestResponseHeaderTimeoutRemains20s`、`TestPinnedClientConfiguresHTTP2HealthCheck`、`TestGatewayHTTP2SilentConnFallsBackToHTTP1Once`（mock 形态）、`TestLegacyEmptyPinHostMigratesWhenIPVerified`、`TestLegacyEmptyPinHostMigrationFailsClosedOnMismatch`、`TestLegacyEmptyPinHostMigrationEntersGraceWindowOnResolveFailure`、`TestConfirmedPinNotAutoReparsedOnDNSDrift`、`TestRelayPausedVisibleInOverviewAPI`、`TestPrivateFallbackLogsRelayPauseReason`、`TestEnsurePinsSkipsUnconfirmedStates`、`TestProbeCommitNotifiesRuntimeNotConfig`、`TestManagementWriteNotifiesConfigCallback`、`TestReleaseTarget3533`、`TestR4ProductionVersion`。
- 证据完整性：`docs/evidence/3.5.34/SHA256SUMS` 全部校验 OK；任务书 SHA-256 与 README 记录一致；`g4/` 日志与 scratch `gate-logs/` 逐文件一致；静态二进制 SHA-256 `5f3c5612...5829` 与 `binary.log` 一致，`--version` 输出 `mirror-lens 3.5.34`。缺口：无 `g5/` 证据；`race.log` 为归档日志（本次未重跑全量 race）；无副本库回滚读取证据。
- 未发现伪造的 G4 日志；G0 复现日志与探针源码内容自洽；但 G5 完全缺失、部分具名测试为弱覆盖/替身（F1/F3/F4）。

---

## 4. 结论

实现主体与冻结契约一致：问题 1 的代次/缓存拆分与重选去重、问题 2 的遗留空 `pin_host` 安全迁移与可见性、问题 3 的双 Transport 健康检查与幂等 GET/HEAD 单次 HTTP/1.1 降级均已落地，仓库全量测试、vet、build、gofmt 通过，证据哈希真实可验。但存在明确的契约偏差与门禁缺口：迁移失败/漂移未按契约写 WARN 日志、G5 三条链路受控验收证据缺失、gateway 静默降级验收测试是 mock 替身、fail-closed 具名测试未覆盖重选路径，以及若干 P2 级边界与测试补强项。建议修正并补齐证据后重新独立复核。

VERDICT: CHANGES_REQUIRED
