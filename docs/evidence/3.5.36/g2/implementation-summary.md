# 3.5.36 G2 实施摘要（进行中）

## 代码提交拆分

| 提交 | 内容 | 回滚点 |
|---|---|---|
| `39f6bd2` | P0 全局发头前选源修正：Sticky 需新鲜完整 proxy_speed 样本（≥3 条、ghcr 2、≥1 MiB/s）；`performance_degraded` 排序层；Store 批量查询回填 `SpeedRecentKBps/SpeedRecentN`（无 Schema/配置/依赖变化） | `git revert 39f6bd2` |
| `aa91401` | P1a 前置修复：`out.Write`/`part.Write` 短写检查（`checkedWrite`）；reader generation 注册表、Body 按值捕获、退出屏障 `Close→等全部 Done→checkpoint→Release`；`probeSettlingBody` 同步 exactly-once + `DEFERRED_EXPLICIT`；`slow()` 拆分 `slowMeasured()`/`switchAllowed()`/`handoverProgressAllowed()` | `git revert aa91401` |
| P1b+P2（待提交） | 零停顿后台追赶引擎 `internal/gateway/handover.go`、A1 接入 `stream.go`、`Gateway.Options.ZeroStallBlobHandoverEnabled`（默认 false，P1b 内定义） | 待登记 |

## 已验证事实（本地实测）

- 基线 `89b077a3` + 冻结任务书 `08c27405…`（R0.5）：G0/G1 已完成，见 `docs/evidence/3.5.36/g0/`、`g1/PLAN-FREEZE.txt`。
- P0：9 个具名测试全绿；`go test ./...` 与 `go test -race ./...` 全绿（P0 阶段日志 `g2/p0-*.log`）。
- `unsafe.Sizeof(scheduler.Candidate{})` 基线 176 B、P0 后 176 B：新增两个 bool 未改变分配尺寸类。
- P1a：新增 6 个具名测试（短写、探测结算 exactly-once、DEFERRED 模式、旧 AUTO 语义、slow 拆分）；`go test ./...` RC=0；`go test -race ./...` RC=0（`g2/p1a-*.log`）。
- P1b+P2：新增 38 个具名测试（ring、重叠、lead、背压、预算、Range/Digest/响应头校验、默认开关、结算分类、速度门槛）；`go test ./...` RC=0；Race 日志见 `g2/p1b-race.log`、`g2/final-race.log`。
- **冻结具名测试完成度：77/135**（`g2/test-manifest.tsv` 为权威清单）；剩余 58 项 `MISSING_G5_PENDING`，需要真实 socket/RecoverySession/streamBody 端到端夹具，未实现也未伪装为 PASS。G4 的“具名测试存在性”门禁因此 FAIL，不得据此报告 CANDIDATE_READY。

## 测试文件原始字节登记

- `g2/test-file-original.sha256` 登记了因 P0 语义变更而调整夹具的两个测试文件的原始 SHA-256：
  `internal/scheduler/t_gaps_test.go`、`internal/scheduler/retryafter_test.go`。
- 仅补 3 条 `AddProxySpeed` 快速样本使既有 TTL/退避测试继续验证原语义；测试名与其余断言未改。

## 仍未完成的门禁

G2 完成后仍需：G3 三份独立只读审查、G4 全量门禁（gofmt/vet/build/test/race/count=20/具名测试存在性/版本/静态二进制/回滚演练）、G5 真实 socket 验收、G6 性能对照、G7 证据归档与 G8 清理收尾。未执行前不得报告 CANDIDATE_READY。

## 已知未验证项（不是 PASS）

- 生产源池 69/54/88/638 全部 `NOT_VERIFIED`（无授权实测）。
- 目标接管端到端提速、真实 RST/半关闭下的 abort、客户端取消时 worker 退出，需要 G5 真实 socket 取证。
- `out.Write` 短写可达性、reader 超时竞态的实际后果，需要 G5 故障注入。
