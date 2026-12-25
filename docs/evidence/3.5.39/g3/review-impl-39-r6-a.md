VERDICT=PASS P0=0 P1=0 P2=0 RELEASE_READY=YES HEAD=6967bf52d39afd199d03a2bfe98896e7b10f82ab

# 3.5.39 G3 终审 r6-A（独立 Reviewer A，未参与实施）

审查对象：代码候选 `6967bf52d39afd199d03a2bfe98896e7b10f82ab`（仓库当前 HEAD 为 `d9a5fa704c8a4486bd915e8e9a64d6d2e025d4b7`，docs 提交）。全程只读审查，未修改仓库内文件。

## 1. 绑定与 diff 核实
- `git diff a430236 6967bf5 -- internal/`：仅 `internal/gateway/source_stage_test.go` 注释块改动（3 处注释说明替换/精简），无任何可执行代码或断言逻辑变更。
- `git diff 6967bf5 HEAD -- . ':(exclude)docs/evidence'`：输出为空，排除 `docs/evidence` 后当前 HEAD 与候选 6967bf5 代码完全一致。

## 2. F04–F07 核心实现抽查（无 P0/P1 新问题）
- F04（replica.go / crossrun.go noop/fail 改写）：`replica.go` 候选不足（`len(targets) < 2`）记 `noop` 不记 fail；并行提交失败与权威兜底提交失败均由 `ok`/`fallback` 改写为 `fail`（行 898/1048/1076），与顺序路径对齐；`crossrun.go` Outcome 注释枚举含 `noop`。
- F05（metrics.go `SourceResultStage`）：`normStage` 封闭枚举 `{probe, fetch, other}`，未知归 `other`；`deriveErrorCode` 限定封闭 `errCodeEnums`（connect/http_5xx/body/hash/cancel/lease_timeout/other），未知/空 ErrKind 按 code/res 冻结表派生，显式 hash 仅 parallel.go:1030 写入；与旧 `metrics.SourceResult` 双写并存且注释明确不得相加。
- 三叶子 Stage 透传：`gateway.go`（fetch，含 single/hedge/stream 等）、`parallel.go`（fetch/probe，含 parallel/chunk，hash 点）、`registry.go`（probe，head 各分支）均带 `Stage` Hint；probe/fetch 分类清晰。
- F06（scheduler stale 双写）：`reportStaleMetrics` 同时调用 `SourceResult` 与 `SourceResultStage`，在 epoch 不匹配与 stale 两个提前返回分支均调用，并透传 `stage/errKind`，stale 结果不再丢 stage 或被吞为 other；`staleOutcomeLabel` 封闭折叠 ok/fail/neutral/other。
- F06/F07（api stale-outcomes guard）：`api.go:279` 通过 `mux.HandleFunc("/api/stale-outcomes", guard(s.staleOutcomes))` 挂载鉴权；handler 限制 GET（否则 405 + Allow: GET），只读输出 `StaleOutcomeEvents()`，标签封闭。
- 快测验证：`go test ./internal/gateway/ -run 'TestReleaseTarget|TestSourceStage' -count=1` 通过（ok，0.789s）。未跑全量与 -race。

## 结论
r5-a/r5-b 已审代码与 6967bf5 仅差测试注释，当前 HEAD 排除证据文档后无代码 diff；抽查未发现 P0/P1/P2 新问题，判定 PASS，RELEASE_READY=YES，绑定 `6967bf52d39afd199d03a2bfe98896e7b10f82ab`。
