VERDICT=PASS P0=0 P1=0 P2=0 RELEASE_READY=YES HEAD=6967bf52d39afd199d03a2bfe98896e7b10f82ab

# 3.5.39 G3 r6-B 独立终确认（Reviewer B）

- 候选提交：`6967bf52d39afd199d03a2bfe98896e7b10f82ab`（存在且为提交对象）。
- 复核时点仓库 HEAD：`d9a5fa704c8a4486bd915e8e9a64d6d2e025d4b7`；全程只读，未修改/提交仓库内任何文件，未跑全量或 `-race`。
- 结论：r5-A / r5-B 唯一残留 P2（测试注释清理不彻底）已在 `6967bf5` 闭合；`6967bf5` 之后相对非 `docs/evidence` 路径零差异；F04–F07 冻结约定全部保持；判定 PASS、RELEASE_READY=YES。

## 1. Diff 核验

### `git diff a430236 6967bf5`
改动文件仅 4 个：
- `docs/evidence/3.5.39/g3/VERDICT.txt`（证据台账）
- `docs/evidence/3.5.39/g3/review-impl-39-r5-a.md`（证据报告）
- `docs/evidence/3.5.39/g3/review-impl-39-r5-b.md`（证据报告）
- `internal/gateway/source_stage_test.go`（非 docs 唯一文件）

`source_stage_test.go` 中 `git diff` 的所有 `+`/`-` 行均为注释行（以 `//` 开头，过滤后非注释增删行数为 0）：
- `stageHashLeaf` 中段自问式草稿注释（原 :255-262）已压缩为两句结论式说明（`rangeAdmit` 无 Scope 不截断、截断下限 `MaxRangeTargets=4`、`:1030 len==1` 门不可达，断言两台拼装失败不归因 hash）；
- 派生面补注改为结论式（显式 `ErrKind=hash` 产生 hash 行）；
- `stageStaleCarries` 原对冲注释改为结论式（`ProbeTok` 不匹配必走 stale 分支 `reportStaleMetrics` 双写）。

r5-A `F39G3-R5A-1` 与 r5-B `F39G3-R5B-1` 指出的三处残留全部清理，测试断言与运行行为零改动。

### `git diff 6967bf5 HEAD -- . ':(exclude)docs/evidence'`
输出为空（0 文件差异）。`6967bf5..HEAD` 共 9 个提交，全部为 `docs(3.5.39)` 证据归档提交；非 `docs/evidence` 路径相对候选 `6967bf5` 逐字节一致，生产代码与测试代码均未再变动。（工作区另有 4 个未跟踪 `docs/evidence/3.5.39/g0/*.txt` 文件，不影响已跟踪树与候选代码。）

## 2. F04–F07 前序约定核对

- **F04（noop/fail 四态与 sequential 对齐）**：`replica.go` 默认 `Outcome: "fail"`；`replicaTargets` 解析/配置失败仍为 `fail`；`len(targets) < 2` 为 `noop`；race 胜者提交失败置 `fail`、权威兜底提交失败置 `fail`（与 sequential 提交失败 `fail` 一致，其余默认 `fail` 路径未改）。`metrics.go:530` outcomes 封闭集为 `{ok, fallback, fail, noop}`，未知折叠 `other`。
- **F05（旧指标标签集未变、stage/error_code 封闭枚举）**：`SourceResult(kind, res, code, mode, d)` 签名与 `srcReq[srcKey{kind, label}]`（即 `source_requests_total{kind,result}`）保持不变。`normStage` 仅放行 `{probe, fetch, other}`，其余归 `other`；`errCodeEnums` 为 7 值封闭集 `{connect, http_5xx, body, hash, cancel, lease_timeout, other}`，`deriveErrorCode` 未知值按冻结表派生或落 `other`；`NormalizeSourceKind` 将 `registry:<host>` 归 `registry`、未知归 `other`（不含 Host）。
- **F06（API 挂 guard、不暴露 Token）**：`api.go:279` `mux.HandleFunc("/api/stale-outcomes", guard(s.staleOutcomes))` 已挂 `guard()`；`crossregistry.go:144` 专用 `staleOutcomeDTO` 字段仅 `{source_id, kind, outcome, code, at, epoch, gen, rev}`，无 `Token`；`stale_outcomes_total{outcome}` 经 `staleOutcomeLabel` 归 `{ok, fail, neutral, other}` 封闭集。
- **F07（mode 封闭枚举）**：`candModeEnums = {normal, parallel, other}`，`normCandMode` 未知归 `other`；`gateway.go:1160/1217` 仅写入 `normal` 与 `parallel` 两处并保留旧 `SourceCandidates` 双写；`kind` 复用 `NormalizeSourceKind`。

## 3. 小范围快测实证

`PATH=/opt/data/tools/go/bin:$PATH TMPDIR=/tmp`：
- `go test ./internal/metrics -count=1` → `ok`（0.029s）
- `go test ./internal/api -run 'StaleOutcome' -count=1` → `ok`（0.563s，覆盖真实 mux guard 与无 Token 断言）
- `go test ./internal/gateway -run '^(TestSourceStageFetchFail|TestSourceStageNoStatusErrorNotHTTP|TestSourceStageNeutral401403404410|TestCrossRunCommitFailureNotNoop)$' -count=1` → `ok`（0.530s，覆盖本次注释所在 `hashleaf` 与 stale 子用例）

未发现新增 P0/P1/P2 问题。
