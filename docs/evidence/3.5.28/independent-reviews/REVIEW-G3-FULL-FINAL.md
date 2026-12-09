# REVIEW-G3-FULL-FINAL — 冻结候选全范围独立 G3 终审

- 审查角色：独立 Reviewer（未参与实施）
- 代码 SHA：`3afcb2ff3d60923297bfaa4103b4adad0ee48926`（UI 换址/触控修复）
- 文档 HEAD：`c5bc4601228c08dc7150c4a9b9f8b324cbcfe774`（均为 docs）
- 仓库：`/opt/data/cache/scratch/ml3528-delivery-candidate-r2`
- G0 基线：`/opt/data/cache/scratch/ml3528-g0-baseline` @ `a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8`
- 原始日志目录：`/opt/data/cache/scratch/ml3528-g3-full-20261209/`
- 审查时间：2026-12-09（UTC）；Go `go1.27.3 linux/amd64`

## 边界遵守
只读审查：未改 git 跟踪文件（变异检查临时改动已按备份还原）、未 commit/push/tag、未动生产容器/DB/DNS/路由、未写凭据明文。全部产物写入 scratch 日志目录。

## 1. 前置一致性校验
- `git rev-parse HEAD` = `c5bc4601228c08dc7150c4a9b9f8b324cbcfe774`（与上下文一致，文档 HEAD）。
- `git status --short` = 空（工作树干净，dirty entries = 0）。
- `git merge-base --is-ancestor 3afcb2f HEAD` = YES；`3afcb2f..HEAD` 仅 1 个提交 `c5bc460`，其 diff 仅 3 个 docs 文件：
  - `docs/evidence/3.5.28/endpoint/README.md`
  - `docs/evidence/3.5.28/g2/G2-FINDINGS-MATRIX.md`
  - `docs/evidence/3.5.28/g2/G2-LEDGER.md`
- 结论：代码树与 `3afcb2f` 等价（仅文档差异），前置校验通过，继续全范围 G3。

环境：`GOROOT=/opt/data/cache/scratch/ml3528-followup-20261209/toolchain/go`，`GOTOOLCHAIN=local`，`GOPATH=/opt/data/cache/scratch/g0-gopath`，`GOCACHE=/opt/data/cache/scratch/g0-gocache`，`TMPDIR=/tmp`；非 race `CGO_ENABLED=0`，race `CGO_ENABLED=1`。

## 2. 全范围命令逐项结果

| # | 命令 | cgo | 退出码 | 耗时 | ok 包 | FAIL 包 | 无测试包 | 日志 |
|---|------|-----|--------|------|-------|---------|----------|------|
| 1 | `gofmt -l .` | — | 0 | 0s | — | — | — | `gofmt-l.log`（0 行，**为空** ✓） |
| 2 | `go build ./...` | 0 | 0 | 1s | — | — | — | `gobuild.log`（0 行 ✓） |
| 3 | `go vet ./...` | 0 | 0 | 1s | — | — | — | `govet.log`（0 行 ✓） |
| 4 | `go test ./... -count=1` | 0 | 0 | 121s | **36** | **0** | 6 | `gotest.log`（42 行） |
| 5 | `go test -race ./... -count=1` | 1 | **1** | 330s | **35** | **1** | 6 | `gotest-race.log`（49 行） |

说明：`go test ./...` 共 42 个包条目 = 36 个含测试包 + 6 个 `[no test files]`。任务所述「36 包」即 36 个含测试包。第 5 项 35 ok + 1 FAIL = 36 个含测试包；失败包为 `internal/store`（非 race 下该包 ok）。

汇总原始记录：`/opt/data/cache/scratch/ml3528-g3-full-20261209/00-summary.txt`。

## 3. 失败分析（逐项）

**失败包**：`github.com/zggnh12345/mirror-lens/internal/store`
**失败测试**：`TestRegistryCandidateLatency`（`internal/store/perf_test.go:95/97`）

错误原文（首次全量 race）：
```
2026/12/09 21:14:04 审计清理: 删除 1 条（早于 2026-09-10）
--- FAIL: TestRegistryCandidateLatency (26.90s)
    perf_test.go:95: registry candidates n=300 P50=194.482463ms P95=231.595527ms P99=278.793114ms max=303.272833ms
    perf_test.go:97: P99 278.793114ms 超过 250ms 门禁
FAIL
FAIL	github.com/zggnh12345/mirror-lens/internal/store	194.187s
```
- 该测试为**性能门禁**（P99 ≤ 250ms），**非 data race**：全部日志中无 `WARNING: DATA RACE`。

复现与基线归类证据：
1. **候选复现**：原样重跑 `CGO_ENABLED=1 go test -race ./... -count=1`（`gotest-race-rerun.log`，rc=1，316s，ok=35/FAIL=1），同一测试再次失败：`P99 284.504304ms 超过 250ms 门禁`。→ 稳定复现，非偶发单次。
2. **隔离运行**：对 `^TestRegistryCandidateLatency$` 单独 race 运行，候选 3 次全部 PASS（P99 分别 153.6 / 148.9 / 172.6ms）；G0 基线 2 次全部 PASS（P99 108.1 / 93.5ms）。日志 `race-target-candidate-{1,2,3}.log`、`race-target-g0baseline-{1,2}.log`。→ 失败由全仓并发 race 负载触发的时延抬升所致。
3. **G0 全量对照**：在 G0 基线以完全相同命令/环境跑 `go test -race ./... -count=1`（`g0-gotest-race.log`，rc=0，256s，ok=35/FAIL=0），**无 FAIL、无 DATA RACE**。
4. **文件同源**：两树 `internal/store/perf_test.go` 字节完全一致（均 4542 B），门禁同为 250ms。

是否与 G0 基线同类：**否（非 G0 同类）**。G0 在相同全量 race 条件下通过；候选稳定失败。差异来源是候选相对 G0 在 `internal/store` 有大量实质变更（`a5be2d4..3afcb2f`：42 文件、+4935/-290 行，含 policy/realm/endpoint/trusted/merge 等新增校验），使 `RegistryCandidatesRaw` 候选查询变慢（隔离 P99 候选 ~149–173ms vs G0 ~93–109ms），在全仓并发 race 负载下越过 250ms 门禁。判定为**候选引入的性能门禁回归**，不是 G0 已存在的基线问题，也不是 race 检测器的并发缺陷告警。

## 4. 新增前端契约测试判别力（变异检查）

方法：备份 `internal/api/web/index.html` 与 `web/app.css` → 临时反向修改生产文件 → 运行单个测试 → 通过 EXIT trap 从备份还原 → 复核工作树干净。未提交任何改动。日志见 `mutation-*.log`。

| 测试 | 基线 | 变异操作 | 变异后结果 | 还原后 | 判别力 |
|------|------|----------|------------|--------|--------|
| `TestEndpointUIEditAddressUsesBatchAPI` | PASS (rc=0) | 将 index.html 中唯一的 `var cur = await api('/api/sources/'+EDIT_ID+'/endpoints')` 改为 `.../endpointsMUT'` | **FAIL (rc=1)**：`endpoint_ui_edit_batch_test.go:32: 前端编辑地址缺少批量 API 契约片段 "var cur = await api('/api/sources/'+EDIT_ID+'/endpoints')"` | PASS (rc=0) | **verified** |
| `TestMobileTouchTargetsAtLeast44` | PASS (rc=0) | 将 app.css 中唯一的 `.iconbtn{width:44px;height:44px}` 改为 `40px` | **FAIL (rc=1)**：`endpoint_ui_edit_batch_test.go:59: 移动端触控样式缺少 ".iconbtn{width:44px;height:44px}"` | PASS (rc=0) | **verified** |

还原后 `git status --short` 为空、`git diff --exit-code -- internal/api/web/index.html internal/api/web/app.css` = 0（WEB FILES CLEAN）。两项均为真实有效的契约守卫，非恒真测试。

## 5. 三态结论

**CHANGES_REQUIRED**

理由：§26.6 条件④要求「全范围独立 G3 PASS」。本轮全范围 `go test -race ./... -count=1` 连续两次以退出码 1 结束（35 ok / 1 FAIL），未通过；gofmt/build/vet 与非 race 全量测试均通过，但该失败为候选相关、G0 基线同类条件下不出现的性能门禁回归，不能按基线豁免处理。

**SHA 绑定意见：不同意**在当前状态下将 `3afcb2f` 作为最终代码 SHA 绑定 G3/G4。绑定前需：修复 `internal/store` 候选查询在 race 全量负载下的时延回归（或对 250ms 门禁做有据可查的重标定并留存证据），并以同一命令 `CGO_ENABLED=1 go test -race ./... -count=1` 重跑到干净 PASS，再行独立复核与绑定。

## 6. 日志清单

`00-summary.txt`、`run_g3_full.sh`、`gofmt-l.log`、`gobuild.log`、`govet.log`、`gotest.log`、`gotest-race.log`、`gotest-race-rerun.log`、`g0-gotest-race.log`、`race_target_compare.sh`、`race-target-candidate-{1,2,3}.log`、`race-target-g0baseline-{1,2}.log`、`g0_full_race.sh`、`candidate_race_rerun.sh`、`mutation_check.sh`、`mutation-baseline.log`、`mutation-1-test.log`、`mutation-2-test.log`、`mutation-restored.log`，均位于 `/opt/data/cache/scratch/ml3528-g3-full-20261209/`。

## 7. 阻断项
- **阻断**：`go test -race ./... -count=1` 退出码 1；`internal/store` 的 `TestRegistryCandidateLatency` P99 稳定超 250ms 门禁（278.8ms / 284.5ms），候选相关、G0 基线不复现。
- 无其他阻断项：gofmt 为空、build/vet rc=0、非 race 全量 36/36 通过、两项新契约测试判别力均已 verified、工作树干净。
