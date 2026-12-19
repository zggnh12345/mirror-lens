# Mirror Lens 3.5.34 第三轮独立只读复核报告

- 仓库：`/opt/data/cache/scratch/ml-3.5.34/repo`
- 最终 HEAD：`574fc5d8e9d44eb77d445707375c676fcd91fce7`（仅 `docs/evidence/3.5.34/`，21 文件）
- 代码 HEAD：`114847bce4876df03da7d782adeba461b4b485d9`（二轮修正提交，6 文件）
- 任务书：`docs/3.5.34-unattended-delivery-R0.1.md`，SHA-256 `537c8886ce143210b40de053fa70d2e59f9abaa7be66c2d95fff8b7e30ea88bc`（与 README 一致）
- 基线：`34967317b7fbf80b76ba2f1904e9b82bff119562`
- 方式：只读审查 + 独立复跑 + 隔离副本反事实验证 + 基线副本回滚复现；未修改、未提交，`git status --porcelain` 为空
- 环境：`go1.27.3 linux/amd64`，`TMPDIR=/tmp`

---

## 1. 独立复跑结果

- `gofmt -l .`：空输出，RC=0；`go vet ./...`：RC=0；`go build ./...`：RC=0
- `go test ./... -count=1`：全包 PASS（36 包 ok，RC=0）
- `go test -race ./... -count=1`：全包 PASS（RC=0；api 305s、gateway 217s，无数据竞争）
- 定向复跑：
  - `go test ./internal/gateway -count=20 -run '<g4/count20_gateway.log 同名集合>'`：ok 21.591s，RC=0
  - `go test ./internal/gateway -race -run 'TestMissingAllCandidatesStillFailsClosed|TestReselectPreservesSeenAcrossEpochChange|TestGatewayHTTP2SilentConnFallsBackToHTTP1Once|TestPinnedClientHTTPSilentFallbackToHTTP1|TestG5ProbeCacheInvalidateDoesNotInterruptInflight' -count=3`：ok，RC=0
  - `go test ./internal/api -race -run 'TestConfirmedPinDriftCheckedAtStartup|TestLegacy|TestUnresolvedGraceWindowIsWarningNotPaused|TestRelayPausedVisibleInOverviewAPI|TestConfirmedPinNotAutoReparsedOnDNSDrift'`：ok，RC=0
  - `go test ./internal/store -race -run 'TestRelayPinMigrationConcurrentSingleWinner|TestBackfillRelayPinHostConditionalNoop|TestMigrateLegacyRelayPinConditionalNoop' -count=20`：ok 11.038s，RC=0

---

## 2. R1 关闭核验（原唯一 P1）：**关闭**

- 两用例已改为直接调用 `g.upstreamRequestFrom(...)`，不再经 `/raw/` → `ServeRaw` → `fetchSeq`：
  - `internal/gateway/failclosed_test.go:19-80`（`TestMissingAllCandidatesStillFailsClosed`）
  - `internal/gateway/reselect_seen_test.go:19-82`（`TestReselectPreservesSeenAcrossEpochChange`）
- 路径覆盖复核：对两用例跑 `-coverprofile`，`internal/gateway/stream.go` 有 79 个块命中的覆盖，包含：
  - `reselect()` 闭包（`stream.go:384-406`）
  - 跨代 `tried[t.c.ID]` 跳过分支（`:429-434`）
  - `errProbeBusy` 短路（`:517-522`）
  - 派发后置 `tried` 标记（`:523-525`）
  - 404 miss / 错误换源 / 官方兜底路径
- 断言有效性：
  - `TestMissingAllCandidatesStillFailsClosed` 断言失败关闭（返回错误或官方 500）、`hitsA==1`、`officialHits==1`
  - `TestReselectPreservesSeenAcrossEpochChange` 断言由 B 返回 `b-body`、`hitsA==1`、`hitsB==1`、`sch.Epoch()` 确实推进（触发重选）
- **反事实验证（独立复现）**：将 HEAD 导出到隔离临时副本，仅把 `stream.go:429` 跨代 `tried` 跳过改为禁用后运行两用例：
  - `TestMissingAllCandidatesStillFailsClosed` FAIL：`failclosed_test.go:75: 已派发过的 A 不得在重选中再次派发: hitsA=2`
  - `TestReselectPreservesSeenAcrossEpochChange` FAIL：`reselect_seen_test.go:71: 应由 B 供货，实际 "origin-body"`
  - RC=1，与归档 `docs/evidence/3.5.34/g5/stream-reselect-counterfactual.log` 完全一致
- 结论：具名测试已真实覆盖 `stream.go` 重选/`tried`/fail-closed 路径，且能捕获旧回归。

---

## 3. 新改动与回归检查：**无回归**

`91dd7c4..114847b` 仅 6 个文件；`574fc5d` 仅 `docs/evidence/3.5.34/`（21 文件均为证据更新，无代码）。

- `internal/gateway/stream.go`：`tried` 标记后移到 `errProbeBusy` 判断之后，仅真正进入派发才记已尝试；`errProbeBusy` 路径归还租约并换候选，不记 `tried`。逻辑自洽，完整测试与 race 通过。
- `internal/gateway/failclosed_test.go` / `reselect_seen_test.go`：改为直达 `upstreamRequestFrom`，断言和覆盖见 §2。
- `internal/api/api.go`：启动漂移巡检 goroutine 仅在 `s.cfgPath != ""` 时启动；`WithConfig` 设置 `cfgPath`，生产 `main.go:670-672` 始终传入非空 `path`（`config.yaml` 或 `/config/config.yaml`），生产行为保留；`drift_startup_test.go:42` 改用 `WithConfig` 以验证启动即巡检。API race 子集与全量 race 通过。
- `internal/store/relay_migration_store_test.go`：新增 `TestRelayPinMigrationConcurrentSingleWinner`，`-race -count=20` 通过；断言恰好一个并发迁移成功且结果一致（`SetMaxOpenConns(1)` 串行化连接，见 P3 说明）。
- `34967317..HEAD` 对 `internal/store/schema` 无 diff；无新配置键；`ResponseHeaderTimeout`/版本断言未改。

---

## 4. 证据 SHA / HEAD 绑定：**一致**

- `docs/evidence/3.5.34/SHA256SUMS`：24 项 `sha256sum -c` 全 OK；列举文件与目录内文件一一对应无遗漏/无多余。
- 所有 g4 日志（gofmt/vet/build/test/race/count20_*/binary/version-assertions）及 g5 h2/pin/probe/counterfactual 日志首行均为 `HEAD=114847bce4876df03da7d782adeba461b4b485d9`，与代码 HEAD 一致。
- `g5/rollback-old-store-read.log` 绑定 `BASE=34967317b7fbf80b76ba2f1904e9b82bff119562`；归档源码 `g5/rollback-old-store-read.go.txt` 已在隔离基线副本（`git archive 34967317` + 该源码）独立复跑：`TestG5RollbackReadsMigratedPinRows` PASS，RC=0，回滚可读性可复现。
- `574fc5d` 仅修改 `docs/evidence/3.5.34/`；`114847b` 提交 SHA 与 README/任务书一致；任务书 SHA 与 README 声明一致。
- `g4/test.log`、`g4/race.log` 均全包 RC=0；本次在 HEAD（代码同 114847b）独立全量 test/race 亦全绿。

---

## 5. 残余非阻断项

### P2（建议后续修订，不阻断发布）

- **R2（F7 口径残留）**：`Wake`（`internal/runner/manage.go:165-177`，调用 `e.Changed()`）与 `ArchiveSource`（`:131-140`，`notify=false`，`TestP1_T42` 断言不触发 `Changed`）保留既有语义；已在 `g4/callsite-classification.txt` 记录为“非配置写口”，但与任务书 §2.1“管理 API/生命周期调用保持递增”的字面要求仍有已披露的口径差异。
- **R3（count20 口径残留）**：`g4/count20_*.log` 仍是受影响包具名测试子集，而非 §3 字面的整包 20 轮；README 已如实披露（未伪称整包 20 轮）。子项“回滚证据无源码/命令”已关闭。

### P3（改进项，不阻断发布）

- **漂移 goroutine 生命周期**：默认 `New` 测试不再泄漏；但通过 `WithConfig` 构造的测试（`drift_startup_test.go:42`、`r3_settings_test.go:117`）仍会启动无停止通道的 24h ticker goroutine；生产亦无关闭钩子。测试均通过/race 无告警，但建议后续提供可取消 context。
- **`UnderlyingFallbackTransport` 导出 API**：`internal/safehttp/transport.go:52-53` 已保留注释，但仍是测试导向的导出方法；建议改为受控测试构造。
- **safehttp `http.NoBody` 测试**：GET 携带 `http.NoBody` 降级为 stub 级覆盖，未补真实 HTTP/1.1 服务器回归。
- **并发迁移用例**：`TestRelayPinMigrationConcurrentSingleWinner` 用 `SetMaxOpenConns(1)` 串行连接，验证了条件更新单一胜者，但未覆盖多连接 `SQLITE_BUSY`/锁竞争路径。
- **fail-closed 断言细节**：`TestMissingAllCandidatesStillFailsClosed` 在 `err != nil` 分支只记录错误、不校验响应码形态，且未显式断言 reselect 次数上限；反事实与实际运行表明核心失败关闭/不重复派发已被可靠覆盖。

---

## 6. 最终结论

- R1（原唯一 P1）已真实关闭：测试直达 `upstreamRequestFrom`，覆盖 `stream.go` reselect/`tried`/fail-closed，反事实两用例均失败且与归档一致。
- 新改动（`tried` 位置、漂移 goroutine 条件启动、并发迁移测试）无回归；全量 `go test`、全量 `go test -race`、定向 `-count=20` 与 race 复跑均通过。
- 证据 24 项 SHA 全匹配、文件清单吻合、HEAD/基线绑定一致，回滚证据可独立复现。
- 无 P0/P1；剩余 P2/P3 均为已披露的口径/证据范围或工程改进项，不构成发布阻断。

**VERDICT: PASS**
