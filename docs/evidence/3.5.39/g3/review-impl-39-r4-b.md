VERDICT=CHANGES_REQUIRED P0=0 P1=1 P2=1

# 3.5.39 G3 r4-B 终局补位：文案统一与兜底变异（修复提交 c5d788d）

- 仓库/分支/HEAD：`/opt/data/repos/mirror-lens`，`release/3.5.39`，`c5d788d81aa5fec838dafb4fb26de476cfc867c9`。前序：`review-impl-39-r3-a.md`（P1=1/P2=3）、`review-impl-39-r4-a.md`（P1=1/P2=1，本报告独立复验结论一致）。
- 方法：静态回源 + replica:1076 临时删除变异实跑（备份还原）+ 具名全轮实跑。Go：`PATH=/opt/data/tools/go/bin:$PATH TMPDIR=/tmp`。变异后 `git status` 已跟踪文件干净、HEAD 未动。

## 发现汇总

| ID | 级别 | 一句话 |
|---|---|---|
| F39G3-R4B-1 | P1 | 计划:54 与冻结件 ERRATA v8 称 `midparallel.go:339` 的 `len==1` 单源面「同理不可达」——源码明文允许单源接入且 `TestMidFillSingleSource` 实跑通过，该面可达；正确登记应为「可达、仅内部归因、不产 hash 行」 |
| F39G3-R4B-2 | P2 | `stageHashLeaf` 草稿式自问注释（:236-264）及首句误导注释未清理（承 r3-A-4）；`stageStaleCarries` 对冲注释亦在 |

## 1. 计划 hash 双口径 — 主体已消除，midparallel 登记与代码不一致（P1）

- 已统一（闭合）：计划 §3.2:54 已改为「**`hash` 冻结死值（无可达生产写入点）**」，并注「删除该 ErrKind 不改变任何运行期输出」；判定表:69「`hash` 无生产写入行」、:73「`hash`（冻结死值：无可达写入点）」；文末 ERRATA hash 可达性订正（:168-171）同口径。全仓 grep「唯一显式」在计划正文已无残留（`唯一` 仅 :126 stale 句，与 hash 无关）；生产侧 `ErrKind:"hash"` 唯一字面点仍为 `parallel.go:1030`（grep 确认），其 `len(srcs)==1` 门在 tryParallel 不可达的既有回源（:373 入口 ≥2、`rangeAdmit` 下限随入参）未被本提交改动。
- 唯一字面残留仅冻结件历史 ERRATA v5 句（append-only 历史、v7/v8 已 supersede，不构成现行双口径）；计划:165「hash 显式分类须有入参通道」是签名 errata 而非可达性声称；:60 fetch 叶子清单仍列 `parallel.go:1030`——该调用点确设 `Stage:"fetch"`，列叶子不等于 hash 可达声明，且 :54 已就地注不可达，不计双口径（订正时可加注记收口）。
- **错误新增（F39G3-R4B-1，P1）**：:54 对 `midparallel.go:339` 的登记尾巴「其 `len==1` 单源面同理不可达，一并登记」与源码矛盾。回源：`midparallel.go:96` 准入门仅 `len(srcs)<1` 才 decline；:95/:100-102 明文「只剩一台也能接：对同一台开多连接分段」并打单源日志；:123 `rangeAdmit(ctx,len(srcs),n)` 入参为 1 时无 Scope 返回 `targets=1`（`unifiedwire.go:421-423`），keep=1；:342-345 `len(srcs)==1 → failSrc=&srcs[0].t → recordIntegrityFailure`。实证：`TestMidFillSingleSource`（`midparallel_integration_test.go:218`）实跑 `-count=3` 全 PASS，日志含「只有 官方 支持分片，单源多连接」「6 段 × 1 源」——单源面运行期可达且有既有测试守门。冻结件 ERRATA v8（`PLAN-FREEZE-R0.11.txt` 末行）复述同一错误句（「len==1 single-source face registered as likewise unreachable」）。定级 P1：hash 冻结结论本身不受动摇（midFill 可达面也只走 `recordIntegrityFailure` 内部归因、无上报载体、不产 hash 指标行，:54 前半句登记正确），但冻结件对一条明文可达路径作了相反的不可达陈述，G4 按 §3.2 逐叶子核对必得出错误结论，须订正重绑（追加 v9 声明更正 v8 该句，或在 v9 中更正，不得静默改写历史句）。

## 2. fallback 子例判别力 — 闭合

- 新增子例回源：`TestCrossRunCommitFailureNotNoop/fallback`（`crossrun_noop_test.go:107-122`）以 good+bad 不一致走 race 权威兜底（`replica.go:1071` 置 `fallback`），`f.gw.cache=brokenCache(t)` 使 `commitReplicaArtifact` 失败，断言 `Outcome=="fail"` 且 handled/err 触达兜底提交失败分支；:86-87 注释已订正为三落点口径，不再不实声称「删任一行均红」。
- 变异实证（备份还原）：删 `replica.go:1076` 改写行（`rec.Outcome = "fail"`）后实跑该测试 → **fallback 子例变红**（`crossrun_noop_test.go:120 …实际 "fallback"`，EXIT=1），sequential/race 两子例仍绿（各自独立改写行 :898/:1048）；还原后三子例全 PASS。证明子例真实触达 :1076，非冒充。

## 3. 三 helper 改名与具名 55 计数 — 闭合

- 回源：`source_stage_test.go` 现仅 8 个顶层 `Test*`（:46/:61/:73/:95/:118/:133/:145/:158），三哨兵已改名小写 helper——`stageHashLeaf`（:235，`t.Run("hashleaf")` :70 并入父 `TestSourceStageFetchFail`/T39-08）、`stageFakeipPenetration`（:205，`t.Run("fakeip")` :130，父 T39-11）、`stageStaleCarries`（:281，`t.Run("stale")` :155，父 T39-13）。旧 `*Sub` 顶层名 grep 为空，顶层孤儿消除。
- 实证：具名轮 `-v` 子 RUN 行齐全——`TestSourceStageFetchFail/hashleaf`、`TestSourceStageNeutral401403404410/fakeip` 及 `localEgress44`/`connectControl39` 两叶子、`TestSourceStageNoStatusErrorNotHTTP/stale`，另 `TestCrossRunCommitFailureNotNoop/fallback` 亦在，均 PASS。顶层 `=== RUN   Test[^/]+$` = **55**（== EXPECT_RUNS），无重复顶层（`sort|uniq -d` 空），补位改名后计数不变。

## 4. 冻结件 errata v8 只追加、三 SHA/blob/count20 — 一致

- 只追加：`git show 793f622:PLAN-FREEZE-R0.11.txt` 与现版 diff 仅两处——plan sha 行更新（`00e3c4ff…`→`46fc87dd…`）+ 末尾追加 ERRATA v8 两行，无历史句改写。
- 复算：`sha256sum docs/3.5.39-plan.md` = `46fc87ddbf0e4c57cef5482f06d5604450ffa25b69dd834460420ea4f965f839`，与冻结件一致 ✓；taskbook sha256 `9717c95a…` 实算一致、`git rev-parse HEAD:<taskbook>` = `b4b0dfc8…` 一致 ✓；baseline `42fc9042…`（`v3.5.38^{commit}` 复算一致）、prior_baseline `55aa964b…` 一致 ✓。count20：NAMED_RE 成员数 55、pipes 54、唯一名 55，与冻结件 `counts:` 行（n38=24+n39=27、EXPECT_RUNS=55）及 `named-38.tsv`(24 行)/`named-39.tsv`(27 行) 一致 ✓。

## 5. 注释残留（F39G3-R4B-2，P2）

`stageHashLeaf`（:235-264）草稿式自问注释未随改名清理：首句仍称「真实叶子：单台拼装源整份校验失败 → parallel.go:1018 分支以 ErrKind=hash 上报」，与实际两台不归因断言相反；中段「keep=1 仅在 targets>…？仍非 1」等自问残留。`stageStaleCarries` 内「若该轮走正常路径亦为 fetch」的对冲注释亦在。行为与断言正确、实跑稳定，仅注释误导，建议随 P1 订正一并清理为结论式。

## 6. 实跑记录

- :1076 删除变异 → fallback FAIL（实际 "fallback"）；还原后三子例 PASS。另 `TestCrossRunCommitFailureNotNoop` 单跑 `-count=100` 与 `-race -count=20` 全 PASS。
- 具名全轮 `go test ./... -run "$NAMED_RE" -count=1 -v`：顶层 RUN=55、FAIL=0、EXIT=0（复跑确认；期间首轮曾现 fallback 红，与并行 r4-A 在同一仓库做同行变异的时间窗重叠，还原后连跑 5 轮全绿，不计为代码缺陷）。
- `TestMidFillSingleSource` `-count=3` 全 PASS（单源面可达实证）。
- 变异后还原核验：备份回拷，`git status --porcelain` 除本报告与并行撰写的 r4-a 报告外干净，HEAD 仍 `c5d788d`。

## 7. 处置建议

1. **P1**：订正计划:54 与冻结件 v8 的 midFill 句——「同理不可达」改为「可达（单源多连接明文设计，`midparallel.go:96/100/123/342`），仅 `recordIntegrityFailure` 内部归因、不产 hash 行」；冻结件追加 ERRATA v9 声明更正 v8 并重绑 plan sha（:60  fetch 叶子 `parallel.go:1030` 处可加「ErrKind=hash 不可达」注记一并收口）。
2. **P2**：清理 `stageHashLeaf` 草稿注释与误导首句、`stageStaleCarries` 对冲注释为结论式。

P0=0：代码行为（hash 死值、helper 折叠、:1076 兜底判别力、具名 55、三 SHA）全部运行期成立；剩余阻塞仅冻结记录中 midFill 可达性的一句错误陈述，订正重绑后即可翻 PASS。
