VERDICT=CHANGES_REQUIRED P0=0 P1=0 P2=1

# 3.5.39 G3 r5-A 终局：midparallel 文案与冻结重绑（修复提交 a430236）

- 仓库/分支/HEAD（复核时点）：`/opt/data/repos/mirror-lens`，`release/3.5.39`，`a430236b6b465d631bacf92106397f82e08b8fd8`；基线 `42fc904`。r4 报告：`review-impl-39-r4-a.md`、`review-impl-39-r4-b.md`（各 P1=1 midparallel 单源面文案、P2=1 hashleaf 草稿注释）。
- 方法：静态回源逐行对照 + sha256/git blob 复算 + `PLAN-FREEZE` 对父提交 diff + 具名 55 全轮与 `TestMidFillSingleSource` 实跑（未做变异，r4 变异结论未受本提交影响）。Go：`PATH=/opt/data/tools/go/bin:$PATH TMPDIR=/tmp`。
- 结论速览：任务 1（midparallel 文案逐字对齐、hash 死值结论不变）**闭合**；任务 2（冻结件 v9 只追加、plan sha 重绑、三 SHA/blob/count20一致）**闭合**；具名 55 子例抽查齐全 PASS。任务 3 字面 grep「Scope 预算只 admits」0 命中，但 `stageHashLeaf` 自问式草稿残句（:255-262）与 stale 对冲注释（:287）仍在，r4 P2「清理为结论式」仅部分完成，残留 1 项 P2。

## 发现汇总

| ID | 级别 | 一句话 |
|---|---|---|
| F39G3-R5A-1 | P2 | `stageHashLeaf` 首句误导已删，但中段自问残句（:255「截断到 1？」、:259「截断为 4？仍非 1」）与 `stageStaleCarries` 对冲注释（:287）未清理，承 r4 P2 未完全关闭 |

## 1. midparallel 文案与源码逐字对齐 — 闭合（r4 P1 关闭）

- 计划 §3.2:54 现登记：`midparallel.go:342`（单源面**可达**：`len(srcs)<1` 才退回单流、单源多连接明文（`:96/:100`），`TestMidFillSingleSource` 实跑；但该面只做 `recordIntegrityFailure` 内部归因、不经 `ReportOutcome`，故不产 hash 行）。文末「ERRATA midparallel 订正（追加，v9）」:173-175 同口径，并明示旧称 :339「同理不可达」有误、订正为可达仅内部归因不产 hash 行。冻结件 ERRATA v9 同步此订正（见 §2）。
- 回源逐行：`internal/gateway/midparallel.go:96` `if len(srcs) < 1 || (tot > 0 && tot != total)` 才退回单流（:95 注释「只剩一台也能接：对同一台开多连接分段」）；:100-102 `if len(srcs) == 1 { log.Printf("中途并行：只有 %s 支持分片，单源多连接", ...) }`；:342 `if len(srcs) == 1 { // 单源失败可归因` → :343 `failSrc = &srcs[0].t` → :345 `g.recordIntegrityFailure(plan, sha, failSrc)`。文案所引 :96/:100/:342 与源码一致（归因块始于 :342、调用在 :345，登记以块首行标计无误）。
- 可达面无上报载体：`grep ErrKind/ReportOutcome midparallel.go` 无命中，仅 :345 `recordIntegrityFailure` 一行内部归因——「不经 ReportOutcome、不产 hash 行」属实。
- 实证：`TestMidFillSingleSource`（`midparallel_integration_test.go:218`）存在，本轮实跑 PASS，日志含「只有 官方 支持分片，单源多连接」「6 段 × 1 源」。
- hash 冻结死值结论不变：生产侧 `ErrKind:"hash"` 字面唯一写入点仍为 `parallel.go:1030`（全仓 grep 确认，余仅 `metrics.go:428` 枚举表）；其 :1029 `len(srcs)==1` 门在 `tryParallel` :373 `len(srcs)<2` decline + `rangeAdmit`（`unifiedwire.go:415`，无 Scope 返回 targets、截断下限 MaxRangeTargets=4）下不可达，计划 :54/:69/:73 与 hash errata :168-171 三处死值口径一致，未被本次 midparallel 订正动摇。

## 2. 冻结件 v9 只追加与重绑 — 闭合

- 只追加：`git diff HEAD~1 HEAD -- PLAN-FREEZE-R0.11.txt` 仅两处——plan sha 行 `46fc87dd…`→`2ad0f50e…`（每版 errata 的既定重绑行）+ 文末追加 ERRATA v9 两行（含空行）。历史 ERRATA v8 原句（「len==1 single-source face registered as likewise unreachable」）逐字保留在 :24，由 v9:26 明示 supersede（「corrected to reachable-but-internal-only (recordIntegrityFailure, no hash row)… Supersedes v8 plan sha 46fc87dd…」），未静默改写历史。
- 复算一致：`sha256sum docs/3.5.39-plan.md` = `2ad0f50e3ed6918ea609f41d2d83df632471d1219f2481469ac4c11ae3c53b0b`，与冻结件一致 ✓；taskbook sha256 `9717c95a8c60489180037f3f713b4166a97a8621335ccd67be7e6937265df2ee` 实算一致、`git rev-parse HEAD:<taskbook>` = `b4b0dfc8321dc30785719569ea9b97d9049454ab` 一致 ✓；baseline `42fc9042…`（= `v3.5.38^{commit}`）、prior_baseline `55aa964b…`（= `v3.5.37^{commit}`）一致 ✓。
- count20：`count20.cmd.txt` 的 NAMED_RE 成员 55、pipes 54、唯一名 55；`named-38.tsv` 24 行 + `named-39.tsv` 27 行 = 51，与冻结件 `counts:` 行（n38=24 n39=27 EXPECT_RUNS=55）一致 ✓。

## 3. stageHashLeaf 草稿注释 — 部分清理，残留 P2（F39G3-R5A-1）

- 已清理：本提交删去 :236 原首句三行误导注释（「单台拼装源…以 ErrKind=hash 上报。构造：镜像损坏 + 官方被 keep 截断（Scope 预算只 admits 1 台）」），改为结论式两行（:236-237「真实拼装（两台）整份校验失败不产生 hash 行…并断言显式 ErrKind=hash 的派生行存在」），与断言一致。字面核验：`grep「Scope 预算只 admits」` 于 `source_stage_test.go` **0 命中** ✓。
- 未清理（残留）：紧随其后的中段自问块 :255-262 原样保留——:255「预算只够 keep=1（segments*targets 超限后 rangeAdmit 截断到 1？」、:259「因此扩 targets 到 5 台……keep 截断为 4？仍非 1。」正是 r4-A §5、r4-B §5 点名的「中段自问残留」；且该块描述的「扩 targets 到 5 台」构造本测试并未实施（:251 targets 恒 2 台），是已放弃的草稿推理。`stageStaleCarries` :287「若该轮走正常路径（无 probing 竞态）亦为 fetch 行」对冲注释亦原样在（r4 两审均列入 P2 处置）。
- 定级 P2：行为与断言全部正确（实跑稳定、具名轮 PASS），残留仅误导读者的注释——行 255-262 的结论已由 :236-237 与 :260-262 重复表达，删除自问块、:287 改为结论式（「stale 与正常路径同经 reportStaleMetrics，双写带 stage」）即可关闭，无需重绑冻结件（被删为测试内注释；若顺带改动源码注释不触碰计划/冻结绑定文本）。

## 4. 具名 55 轮子例抽查 — 齐全 PASS

- 实跑：`go test ./... -run "$NAMED_RE" -count=1 -v`（NAMED_RE 取自 `count20.cmd.txt`）RC=0，顶层 `=== RUN   Test[^/]+$` = 55，`--- FAIL` 0。
- 关键子 RUN 齐全且 PASS：`TestCrossRunCommitFailureNotNoop/fallback`、`TestSourceStageFetchFail/hashleaf`、`TestSourceStageNeutral401403404410/fakeip` 及 `fakeip/localEgress44`、`fakeip/connectControl39`、`TestSourceStageNoStatusErrorNotHTTP/stale`。

## 5. 实跑记录

- `TestMidFillSingleSource -count=1 -v`：PASS（0.17s），单源多连接日志可达面实证。
- 具名全轮：顶层 RUN=55、FAIL=0、RC=0（见 §4）。
- `git status`：除本报告外已跟踪文件干净，HEAD 仍 `a430236`，未改任何已跟踪文件（复核全程只读）。

## 6. 处置建议

1. **P2（唯一残留）**：清理 `source_stage_test.go` :255-262 自问块（删至结论句即可，:236-237 已足够）与 :287 stale 对冲注释为结论式；改后单跑三父测试（hashleaf/fakeip/stale）确认全绿。此项不触及冻结绑定（计划/冻结件无需变更）。

r4 的 P1（midparallel 单源面错误登记）与冻结重绑、具名 55、冻结三 SHA 均已运行期与文本双闭合；终局仅剩测试注释清理不彻底一项，处置后即可翻 PASS。
