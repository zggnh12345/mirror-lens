VERDICT=CHANGES_REQUIRED P0=0 P1=2 P2=3

# 3.5.39 G3 r1-B 挑刺复核（并发/回归/白名单）

- 仓库/分支/HEAD：`/opt/data/repos/mirror-lens`，`release/3.5.39`，`09f3b35`
- 基线对照：`5baf31c`（G1 r4 封存提交，3.5.38 候选后）；计划 `docs/3.5.39-plan.md` v5 §3/§4
- 结论：无 P0；行为面（旧指标计数、选源、死值、F06 handler 形状）核对无回归；2 条 P1 为「冻结穿透断言缺失」与「F06/F07 内容错位进 D2 提交」，须处置或登记豁免后方可 PASS。

## 1 并发/死锁

- 前提订正：`noteStaleOutcome`（`internal/scheduler/scheduler.go:1408-1422`）的 `metrics.StaleOutcomeInc` 在 `:1416`，位于 `staleMu.Lock():1409` 与 `Unlock():1421` **之内**，不是锁外调用。锁序为 `keyLock → staleMu → metrics.(*Registry).mu`（`ReportOutcome` 在释放 `s.mu` 后调 `noteStaleOutcome`，仍持 `lk`）。
- 无反向锁序：`internal/metrics/metrics.go` 全文无 `scheduler` 引用（grep 为空），metrics 从不反调 scheduler；`render()` 只取 `r.mu` 不取 `staleMu`；`StaleOutcomeEvents()` 只取 `staleMu` 拷贝后释放。故不存在 `metrics.mu → staleMu` 的反向路径，无死锁环。`StaleOutcomeInc` 自带 `r.mu`（`metrics.go:843-845`），且在 `staleMu` 内递增使计数序与环追加序一致，这是串行化收益而非风险。
- P2（性能耦合，非死锁）：`staleMu` 临界区内嵌套取 `metrics.mu`，与 `render()` 的大临界区共享同一把 `r.mu`，高并发 stale 洪流时会互相阻塞；可移到释放 `staleMu` 后递增（环序与计数序将不再严格同源）。当前量级（256 环、诊断路径）可接受，仅登记。
- `ReportOutcome` 强制（`scheduler.go:1466-1469`，`OutcomeLocalEgress → stage="other"`，只改局部变量）与 gateway `forceStageOther`（`internal/gateway/fakeip_errors.go:34-41`，复制 hints 切片后只改 `[0].Stage`）双写：幂等、无冲突、不改调用方切片。分工为双保险且必要——:55 `LocalEgress` 路径两处都生效；:50 `connect_control` 路径经 `reportSource→ReportOutcome(OutcomeFail)`（`parallel.go:1539`），**不**触发 scheduler 侧 `LocalEgress` 强制，gateway 侧是该路径 `other` 的唯一保证。`Report` 包装（`scheduler.go:1398-1404`）透传 hints，`reportSource` 透传 hints，`ErrKind` 不丢失。

## 2 行为回归风险

- 旧指标未动：`git diff 5baf31c HEAD -- internal/metrics/metrics.go` 显示 `SourceResult`（含 `srcReq/srcResp/src429/srcDur` 四路计数与 429 分母口径）与 `SourceCandidates` 函数体零增删，仅在其后新增 `NormalizeSourceKind/normStage/deriveErrorCode/SourceResultStage/SourceCandidatesByMode/StaleOutcomeInc` 及 render 分支。`ReportOutcome` 非 stale 路径与 `reportStaleMetrics` 仍以原参数（`kind,res,code,mode,d`）调 `SourceResult` 后再双写新指标，旧计数 1:1 不变；未知 `res` 折叠、模式空→`other` 等旧语义未改。
- legacy kind 不归一：旧路径用原始 `kind`，新路径经 `NormalizeSourceKind`（`registry:<host>→registry`）。`TestSourceLegacyMetricUnchanged`（`source_stage_test.go:143-165`）同断言旧行 `kind="registry:registry.k8s.io"` 与新行 `kind="registry"` 且新行无冒号——断言真实存在且本轮实跑 PASS。
- `Targets` 双写不改变选源：`gateway.go:1159-1160`（`targets`）与 `:1216-1217`（`parallelTargetsN`）均为先 `SourceCandidates`、后 `SourceCandidatesByMode(plan.Sched(),...)`，夹在选源结果之后、不回写 `cands`；`Plan.Sched()`（`internal/adapter/adapter.go:164-169`）为纯 getter（`SchedKey` 非空返回之、否则 `Kind`），无副作用；metrics 在注册表未启用时早返回，不 panic、不阻塞选源。
- F04 的 `noop/fallback→fail` 为计划内冻结变更，不在本次双写面内重复计回归；其计数差异已由 D5 文档登记口径。

## 3 ErrKind 死值核对

- 全仓 grep `ErrKind:`（生产代码）：唯一命中 `internal/gateway/parallel.go:1030` `ErrKind:"hash"`。`"body"/"cancel"/"lease_timeout"` 仅出现在 `metrics.go:428-429` 的枚举表与注释、D5 文档及无关语义（lease `Reclaim("cancel")`、diagnostics outcome 集），无任何 `Hint.ErrKind` 写入点；`deriveErrorCode`（`metrics.go:434-449`）在 `errKind` 为空时只派生 `other/http_5xx/connect`，永不产出三死值。结论与计划 v5「可达子集冻结」一致，枚举保留但无生产流量，D5 §可达性已如实登记。
- `hash` 唯一性成立：除 `:1030` 外其余摘要校验点（midparallel/stream/saveBody/replica）确无 `ReportOutcome` 的 ErrKind 通道，按派生行落 `connect/other`，代码与登记一致，未发现静默冒充 hash。
- Stage 写入点全仓核对：生产侧为各调用点显式 `Stage:"probe"/"fetch"`（`parallel/registry/handover/gateway/midparallel/registryrace/stream`）+ `fakeip_errors.go` 两处 `forceStageOther` + scheduler 侧枚举归一；`config.TLSError.Stage` 等同名字段与本指标无关。
- P1-1（测试缺口）：计划 §3.2 冻结「穿透用例并入 T39-11，断言叶子传 `fetch`、出口记 `other`」且 :39 分支「单独强制 + 穿透子断言」。实查 `TestSourceStageNeutral401403404410`（`source_stage_test.go:106-119`）只驱动 `OutcomeAuth+Stage:fetch → neutral/other`，全仓测试 grep `connect_control/forceStageOther` 在 gateway/scheduler/api 测试中无 stage 断言（`fakeip_attribution_test.go` 无 Stage 断言）。即：**代码按冻结口径实现，但冻结的穿透断言未落地**，后续重构删掉任一强制点不会被具名测试拦截。须补「经 `reportSourceError` 传 `Stage:"fetch"` 的 LocalEgress 与 connect_control 各断言 `stage="other"`」两条子断言，或在证据中登记豁免并说明替代保障。

## 4 F06 API

- handler（`internal/api/crossregistry.go:168-184`）：非 GET → `405` + `Allow: GET`；`items` 预初始化为非 nil 空切片；`s.sch != nil` 才填充——nil sch 返回 `200 {"items":[]}`，空环同样 `[]` 不返回 `null`。`StaleOutcomeEvents()`（`scheduler.go:142-151`）另有 nil 接收者守门，返回 nil 时 handler 仍给出 `[]`。
- DTO 完整性：`staleOutcomeDTO` 八字段 `source_id/kind/outcome/code/at/epoch/gen/rev` 与计划 §3.3 逐一对应，类型（`int64/string/int/time.Time/uint64/uint64/int64`）与 `StaleOutcomeEvent` 一致；`Outcome` 经与 scheduler 侧同口径的 `staleOutcomeLabel` 折叠（`ok/fail/neutral/other`）；DTO 结构无 `Token` 字段，字段级映射不可能泄漏。
- 鉴权：`internal/api/api.go:279` 为 `guard(s.staleOutcomes)`（只读 GET，故无 csrf，与 `cross-runs` 同级），符合计划不变量 4。
- P2（测试强度）：`TestStaleOutcomeAPIGuardAndSnapshot` 直调 handler、未走 mux 验 guard（代码注释已自认，靠 `api.go:279` 回源兜底）；`TestStaleOutcomeNoTokenInResponse` 未注入真实带 Token 事件，仅验空响应与 DTO 序列化。结构上安全，但断言强度低于名义，建议补一条经 `noteStaleOutcome` 注入 `ProbeTok≠0` 事件后断言响应不含 token 值。

## 5 提交拆分/白名单

- 文件集层面：D1 `ebc8725`（5 文件）、D2 `9f14ff3`（11 文件）、D3 `e12cdb5`（4 文件）、F07 测试 `0c50c64`（1 文件）、D5 `2b1626f`（1 文件）、D6 `d8943be`（1 文件）、D7 `09f3b35`（4 文件）均在计划 §4 白名单**文件**集合内，D2 的 11 文件与 D2 白名单逐一相等，无未知文件。
- P1-2（内容错位）：D2 提交内含三处非 F05 内容——(a) F06 计数：`metrics.StaleOutcomeInc` + `staleOutcomesTotal` render + `scheduler.go` 的 `noteStaleOutcome` 递增与 `staleOutcomeLabel`；(b) F07 双写：`metrics.SourceCandidatesByMode` + `gateway.go` 两处调用；(c) `metrics.Registry.String()` 导出助手。后果：计划 §4 的 D3（应含 `scheduler.go/metrics.go` 计数）与 D4（应含 `metrics.go/gateway.go` 双写）、§9「每个提交独立可 revert」均不成立——revert `9f14ff3` 会同时删 F06 计数与 F07 维度，而 `e12cdb5`（D3）与 `0c50c64`（F07 测试）保留后仍引用已删符号需连带回退。`e12cdb5` 实际只有 `api.go/crossregistry.go` 与两测试文件，`scheduler.go/metrics.go` 计数落点已在 D2，与计划 §4 D3 列不一致。须二选一：拆分重组提交（计数与双写归 D3/D4），或在计划/兼容性文档补 errata 登记「F06 计数与 F07 双写随 D2 落地、D3/D4 仅余出口与测试」并修正独立回退声明；在此之前判越界。
- P2：`Registry.String()`（`metrics.go`，D2 引入）为测试专用导出 API，未在计划 §3 冻结清单内（文件在白名单内、内容越冻结面）；生产路径无人调用，建议改测试内经 `Handler()` 读取或登记为已知扩展，避免长期扩大公开面。

## 6 实跑计数（本轮执行记录）

- 具名 55 子集：`go test ./... -run "$NAMED_RE" -count=1 -v`（`NAMED_RE` 取自 `docs/evidence/3.5.39/g1/count20.cmd.txt`，55 名）→ `=== RUN` 55、`--- PASS` 55、FAIL/SKIP 0、EXIT=0。
- race 子集 1：`go test -race ./internal/scheduler/ ./internal/api/ ./internal/metrics/ -run 'TestStaleOutcome|TestSourceStage|TestSourceLegacy|TestCandidateCount' -count=1` → RUN 13、PASS 13、无 `DATA RACE`、EXIT=0。
- race 子集 2：`go test -race ./internal/gateway/ -run 'TestSourceStage|TestSourceLegacy' -count=1` → RUN 8、PASS 8、无 `DATA RACE`、EXIT=0。
- 以上子集均不覆盖 P1-1 的穿透路径（无对应用例运行），此为缺口本身而非通过证据。

## 7 处置清单

- P1-1 补 fakeip 双路径穿透断言（须在具名矩阵可达，建议并入现有测试文件沿用 T39-11 编号或新登记），或登记豁免理由。
- P1-2 对 F06 计数/F07 双写错位拆分提交或补计划 errata + 修正独立回退声明（二选一，落证据）。
- P2 ×3：`staleMu` 内嵌套 `metrics.mu` 的耦合登记或外移；F06 测试补 guard/token 真注入断言；`Registry.String()` 收敛或登记。
