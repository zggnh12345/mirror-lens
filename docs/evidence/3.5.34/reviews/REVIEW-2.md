# Mirror Lens 3.5.34 第二轮独立只读复核报告

- 仓库：`/opt/data/cache/scratch/ml-3.5.34/repo`
- 最终 HEAD：`91dd7c4`（仅 `docs/evidence/3.5.34/` 变更）；代码 HEAD：`37d2455`
- 本轮修正提交：`009d2d9`、`910c61c`、`37d2455`；证据提交：`91dd7c4`
- 任务书：`docs/3.5.34-unattended-delivery-R0.1.md`（SHA-256 `537c8886...88bc`，与 README 一致）
- 方式：只读审查 + `go test`；未修改、未提交，`git status --porcelain` 为空
- 复核环境：`go1.27.3 linux/amd64`，`TMPDIR=/tmp`

---

## 1. 独立复核执行结果

- `gofmt -l .`：空，RC=0
- `go vet ./...`：RC=0
- `go build ./...`：证据 `g4/build.log` 为 RC=0；仓库全量 `go test ./... -count=1`：全部包 ok，RC=0
- 定向复跑：
  - `go test ./internal/gateway -run 'TestGatewayHTTP2SilentConnFallsBackToHTTP1Once|TestPinnedClientHTTPSilentFallbackToHTTP1' -count=20`：ok（14.8s），真实 socket 用例稳定
  - `go test ./internal/gateway -race -run 'TestGatewayHTTP2SilentConnFallsBackToHTTP1Once|TestPinnedClientHTTPSilentFallbackToHTTP1|TestMissingAllCandidatesStillFailsClosed|TestG5ProbeCacheInvalidateDoesNotInterruptInflight' -count=3`：ok（5.0s）
  - `go test ./internal/api -race -run 'TestConfirmedPinDriftCheckedAtStartup|TestLegacy|TestUnresolvedGraceWindowIsWarningNotPaused|TestRelayPausedVisibleInOverviewAPI|TestConfirmedPinNotAutoReparsedOnDNSDrift' -v`：全部 PASS
- 证据校验：`docs/evidence/3.5.34/SHA256SUMS` 全部 22 项 `sha256sum -c` OK；文件清单与 SUMS 一一对应无遗漏；`g4/*.log`、`g5/*.log` 均声明 `HEAD=37d24550a4674d1f11a241bd12d191e53c9f5eff`；`91dd7c4` 仅改 `docs/evidence/3.5.34/`；`34967317..HEAD` 对 `internal/config`、`internal/store/schema` 无 diff

---

## 2. 上一轮 P1 关闭情况

### P1-F1（G5 证据 / 回滚读取 / count20）：**基本关闭，保留 P2 证据口径问题**

- `docs/evidence/3.5.34/g5/` 已存在四条链路日志：`h2-silent-fallback.log`、`probe-health-inflight.log`、`legacy-pin-migration.log`、`rollback-old-store-read.log`，README 已声明 G5 命令/结果（`README.md:34-45`）。
- 复跑 G5 降级与迁移用例，输出与归档日志一致（日志含实际运行行与 LEVEL=WARN 行）。
- 残留（P2）：
  1. G4 `-count=20` 仍是具名测试子集，不是任务书 §3 的受影响包整包 20 轮；README 如实说明“未伪称整包 20 轮”（`docs/evidence/3.5.34/README.md:26-28`），但冻结契约未记录豁免。
  2. 回滚证据仅有 7 行日志（`g5/rollback-old-store-read.log:1-7`），引用的 `TestG5RollbackReadsMigratedPinRows` 不在仓库且未归档测试源码/基线 worktree 命令上下文，无法独立复现，只可静态确认无 Schema 变更及旧列可读。

### P1-F2（WARN slog）：**关闭**

- `internal/api/relay_pin.go:175`（mismatch→pending）、`:185`（解析失败→unresolved）、`:200`（漂移巡检读失败）、`:210`（漂移解析失败）、`:237`（DNS 漂移告警）全部改为 `slog.Warn`；verified 回填仍为 INFO 审计（`:164` 附近 `log.Printf`），符合契约。
- 新增 `TestLegacyMigrationEmitsWarnOnMismatch`（`internal/api/relay_migration_test.go:187-205`）以 LevelWarn handler 断言 `level=WARN`；实跑 G5 日志可见 WARN 行（`g5/legacy-pin-migration.log`）。生产 `logging.Setup` 的 TextHandler 按配置级别过滤，WARN 可达（`internal/logging/logging.go:62-89`）。

### P1-F3（真实 gateway 入口/socket 降级测试）：**关闭**

- `TestGatewayHTTP2SilentConnFallsBackToHTTP1Once` 已改为真实 `Store/Cache/Gateway` 经 `ServeRaw` 入口、`Guard + PTransport + SNI router` 客户端链、真实 TLS/HTTP2 服务与静默 TCP 代理，断言同一请求降级 HTTP/1.1 成功、连接重建、且日志包含“降级 HTTP/1.1 重试一次”（`internal/gateway/h2_health_test.go:173-244`）。
- 新增钉住客户端真实 socket 降级测试 `TestPinnedClientHTTPSilentFallbackToHTTP1`（`h2_health_test.go:247-309`）；`-count=20` 与 `-race -count=3` 复跑均稳定。

### P1-F4（TestMissingAllCandidatesStillFailsClosed / gateway fail-closed）：**未关闭（P1 仍存在）**

- 新测试位于 `internal/gateway/failclosed_test.go:19-72`，但请求仍通过 `do(...)` → `g.ServeRaw(...)`（`internal/gateway/h2_health_test.go` 无关；`internal/gateway/gateway_test.go:104-113`）。
- 路由实际走 `ServeRaw` → `serve` → `fetchSeq`（`internal/gateway/gateway.go:477`、`:499`、`:1530`），**不经过** `stream.go` 的 `upstreamRequestFrom` / `reselect()` / `tried` 逻辑（`internal/gateway/stream.go:384-406`、`:429-432`、`:500-504`）。
- 独立覆盖复核：`go test ./internal/gateway -run TestMissingAllCandidatesStillFailsClosed -coverprofile=...` 显示 `stream.go` 所有块覆盖计数为 0，`gateway.go` 的 `fetchSeq` 被覆盖。该测试中 `sch.InvalidateLists()`（`failclosed_test.go:41`）对 `fetchSeq` 请求没有代次重选效果；测试通过仅因为 A 返回 404 后官方源返回 500，与上一轮 F4 要求的“重选后无新候选仍失败、不空转、A 只拨号一次、MaxReselect 有限”不是同一路径。
- 相关既有具名测试 `TestReselectPreservesSeenAcrossEpochChange`（`internal/gateway/reselect_seen_test.go:19-80`）同样使用 `/raw/` 路径，覆盖复核 `stream.go` 亦为 0；因此 §2.1 重选去重/失败关闭的具名验收测试仍未真正覆盖 `stream.go` 重选路径。
- 结论：上一轮 P1-F4 不是“测试补强不足”级别的问题复现，而是**验收测试目标路径错误、契约具名覆盖仍未达成**；需在 `gateway` 包直接经 `upstreamRequestFrom`（或 `/http/` 流式入口）构造“候选 A 已派发失败 + 代次失效 + 新快照仍只有 A/空候选 + MaxReselect 有限”的用例，断言返回失败且 A 只拨号一次、无空转，并修正 `TestReselectPreservesSeenAcrossEpochChange` 的路径覆盖。

---

## 3. 上一轮 P2 修复/残留

| 项 | 状态 | 核对证据 |
|---|---|---|
| F5 非公网旧 IP → pending 用例 | **关闭** | `relay_migration_test.go:170-184` 新增 `TestLegacyEmptyPinHostNonPublicOldIPBecomesPending`，断言 pending/8.8.8.8/confirmed_at=0；实跑 PASS |
| F6 `tried` 移动 | **基本关闭，P3 残留** | `stream.go:497-504` 已移到租约+epoch 预占后；但 `errProbeBusy`（`:521`）在真正拨号前返回时 `tried` 已置位，注释“才算真正派发”仍不严谨；未补“租约失败后重选仍可尝试该候选”测试 |
| F7 `Wake`/`ArchiveSource` 分类 | **未改行为，仅文档确认（P2 残留）** | `callsite-classification.txt` 声明保留既有语义；代码仍 `Wake` 走 `e.Changed()`（`internal/runner/manage.go:165-177`），`ArchiveSource` `notify=false`（`:131-140`）；任务书 §2.1 要求“管理 API/生命周期调用保持递增”，无所有者豁免记录 |
| F8 启动先巡检一次 | **关闭** | `internal/api/api.go:110-118` 启动即 `checkConfirmedPinDriftOnce()` 再 24h ticker；新增 `drift_startup_test.go:16-53` 断言立即调用且不改写 DB，实跑及 race 通过 |
| F9 unresolved 窗口 paused 语义 | **关闭** | `relay_pin.go:273-275` 返回空串，`trusted_api.go:100-103` 输出 `level=warning`“未钉住，迁移窗口内沿用系统解析”；过期归一为 expired 后仍 paused；新增 `TestUnresolvedGraceWindowIsWarningNotPaused`（`relay_migration_test.go:208-231`）通过 |
| F10 HTTP/2 超时常量 | **关闭** | `safehttp.go:25-28` 改 `const`；测试改在 Transport 实例上覆盖短超时（`h2_fallback_test.go:168-172`），未再改全局变量；实跑通过 |
| F11 `http.NoBody` 幂等降级 | **关闭** | `transport.go:104` eligibility 接受 NoBody，`910c61c` 在 `retryHTTP1` 跳过空 GetBody（`transport.go:115-121`）；`h2_fallback_test.go:92-103` 新增 GET NoBody 用例通过 |
| F12 版本测试名/枚举/并发 no-op | **部分关闭，P3 残留** | `TestReleaseTarget3534` 已更名（`internal/version/release_target_test.go:9`）；`version-assertions.log` 枚举 0 处 3.5.33；`relay_migration_store_test.go:5-55` 仅顺序重复 no-op，未覆盖“并发改 pin_host/pin_state/enabled/trusted”场景 |

---

## 4. 新引入缺陷/残余风险检查

- **WARN slog**：无新缺陷；级别过滤、字段与测试断言均正常。
- **启动漂移 goroutine**：`api.New` 无条件启动 goroutine（`internal/api/api.go:112-121`），无 context/停止机制；每个 `New`（含大量测试/嵌入调用）都会长期保留 24h ticker 并在启动时触发 DNS 查询。目标 race 复跑未发现竞态，但属于 P3 生命周期/测试 goroutine 泄漏风险；建议在测试/关闭路径提供停止或在测试用可控时钟/注入。
- **safehttp `http.NoBody`**：逻辑正确，无空 GetBody 调用；仅测试用 stub，未加真实 HTTP/1.1 服务器 NoBody 回归（P3 测试补强）。
- **stream tried 移动**：代码位置符合上一轮建议，但要补充 F6 残留的 `errProbeBusy` 语义说明与租约失败重选测试（P3）。
- **真实 socket 测试稳定性**：`-count=20` 与 `-race -count=3` 均稳定通过；未见新 flake。
- **证据与 HEAD 绑定**：`SHA256SUMS` 全部校验通过，SHA 与 README/任务书一致，G4/G5 日志 HEAD 统一绑定 `37d2455`，`91dd7c4` 仅 docs/evidence；无伪造/串版本迹象。
- **其它新增**：`GuardedTransport.UnderlyingFallbackTransport()`（`internal/safehttp/transport.go:52-53`）为测试暴露的生产 API，属 P3 封装整洁性；`TestMissingAllCandidatesStillFailsClosed` 走 `/raw/` 而非流式入口的问题见 P1-F4。

---

## 5. Findings 汇总

### P1（发布前必须修正）

- **R1（承接 F4，未关闭）**：`TestMissingAllCandidatesStillFailsClosed` 与 `TestReselectPreservesSeenAcrossEpochChange` 均经 `/raw/` → `gateway.go:477/499/1530 fetchSeq`，未覆盖 `stream.go:384-406 reselect()` / `:429-432 tried 跳过` / `:500-504 tried 标记`；覆盖复核显示这两个用例下 `stream.go` 覆盖为 0。新测试不能捕获 `upstreamRequestFrom` 的重选空转/fail-closed 回归，契约具名验收仍不成立。位置：`internal/gateway/failclosed_test.go:19-72`、`internal/gateway/gateway_test.go:104-113`、`internal/gateway/gateway.go:477,499,1530`、`internal/gateway/stream.go:384-406,429-432,500-504`。

### P2（建议修正/补强）

- **R2（F7 残留）**：`Wake`（`internal/runner/manage.go:165-177`，由 `POST /api/sources` 调用）与 `ArchiveSource`（`:131-140`）仍未推进 `schedEpoch`/改为 `ConfigChanged`，仅 `docs/evidence/3.5.34/g4/callsite-classification.txt` 单方面确认既有语义；与任务书 §2.1“管理 API/生命周期调用保持递增”存在未豁免的契约口径差异。
- **R3（证据口径/可复现性）**：G4 `-count=20` 仍为具名测试子集（`docs/evidence/3.5.34/README.md:26-28`、`g4/count20_*.log:2`），非受影响包整包 20 轮；G5 回滚验证 `TestG5RollbackReadsMigratedPinRows` 仅存 7 行日志（`g5/rollback-old-store-read.log:1-7`），测试源码/复现命令未归档（违反任务书 §3/§4“留命令、退出码、SHA-256、原始日志；探针脚本清理前归档”的完整口径），无法独立复跑。

### P3（改进项）

- **R4（F6 残留）**：`stream.go:503` 在 `doUpstream` 前标记 `tried`，但 `errProbeBusy`（`:521`）路径尚未实际拨号即被记为已尝试；建议注释对齐或把标记后移到真正进入拨号前，并补租约失败重选测试。
- **R5（F12 残留）**：`internal/store/relay_migration_store_test.go:5-55` 仅顺序重复 no-op，未覆盖并发修改 `pin_host/pin_state/enabled/trusted` 的竞态 no-op。
- **R6（新引入）**：`internal/api/api.go:112-121` 启动漂移 goroutine 无停止/取消通道，测试与嵌入多次 `New` 会累积长期 goroutine；建议可关闭化或测试隔离。
- **R7（测试封装）**：`internal/safehttp/transport.go:52-53` 新增导出 `UnderlyingFallbackTransport()` 仅为测试/内部使用，建议改为测试可访问的受控构造器或注明内部 API 约束。

---

## 6. 结论

本轮已真实关闭 F2、F3、F5、F8、F9、F10、F11，F1/F6/F7/F12 有实质改善或文档说明；WARN slog、启动漂移巡检、safehttp `http.NoBody`、stream `tried` 移动与真实 socket 测试均经复跑/覆盖核对，证据哈希与 HEAD 绑定真实可验。但上一轮 P1-F4 的验收测试仍未覆盖 `stream.go` 的 `reselect()`/`tried` 重选路径（新测试误走 `/raw/` 的 `fetchSeq`，覆盖为 0），且 F7 与 count20/回滚证据仍存在 P2 契约/可复现性缺口。建议先修正 F4 测试与证据口径后再复核。

VERDICT: CHANGES_REQUIRED
