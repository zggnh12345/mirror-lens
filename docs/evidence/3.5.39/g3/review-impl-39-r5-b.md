VERDICT=CHANGES_REQUIRED P0=0 P1=0 P2=1

# 3.5.39 G3 r5-B 终局复验：不可达表述全篇核对（HEAD a430236）

- 仓库/分支/HEAD（复核时点）：`/opt/data/repos/mirror-lens`，`release/3.5.39`，`a430236b6b465d631bacf92106397f82e08b8fd8`。前序：`review-impl-39-r4-a.md`、`review-impl-39-r4-b.md`（各 P1=1/P2=1，均指 midFill「同理不可达」错误陈述与 hashleaf 草稿注释）。
- 方法：计划全文 grep「不可达」逐处回源 + `TestMidFillSingleSource` 实跑 + 冻结件 r4→HEAD 字节比对 + hashleaf/stale 注释回读。Go：`PATH=/opt/data/tools/go/bin:$PATH TMPDIR=/tmp`。未改任何已跟踪文件。

## 发现汇总

| ID | 级别 | 一句话 |
|---|---|---|
| F39G3-R5B-1 | P2 | r4 P2 的注释清理只改了 `stageHashLeaf` 首句：中段草稿式自问（:255-259）与 `stageStaleCarries` 对冲注释仍在，r4 处置要求的三项只完成一项 |

## 1. 计划全文「不可达」逐处核对 — 通过（3 处命中，无错误断言残留）

`grep -n 不可达 docs/3.5.39-plan.md` 共 3 命中，逐处判定：

- `:54`：`parallel.go:1030` 的 `len(srcs)==1` 归因门「在现有准入下不可达」——**成立**。回源：`tryParallel` 于 `parallel.go:373` 以 `len(srcs)<2` decline（拼装前 ≥2 台）；`rangeAdmit`（`unifiedwire.go:415-434`）截断下限为 `MaxRangeTargets`（无 Scope 时 `return targets,true` 不截断），故拼装期恒 ≥2 台、`:1030` 门达不到。同一行对 `midparallel.go:342` 已改为「单源面**可达**…只做 `recordIntegrityFailure` 内部归因、不经 `ReportOutcome`，故不产 hash 行」，与源码（`:96` `<1` 才退回、`:100-102` 单源多连接、`:342` 单源归因）一致。
- `:170`（ERRATA hash 可达性订正）：同为 `parallel.go:1030` 门不可达的展开论证（`>=2` 入口 + keep 下限），与 :54 同口径同结论，**成立**，属允许残留的「并行门与死值表述」。
- `:175`（v9 ERRATA）：「称…『同理不可达』有误…均为明文可达面」——此命中是**引述被订正的旧错误句并明确判其有误**，不是现行断言；订正登记（可达、仅内部归因、不产 hash 行）与源码/测试一致。

结论：现行正文已无 midparallel 不可达断言，仅剩并行 :1030 门与 hash 死值表述，r4 的 P1 关闭。

## 2. TestMidFillSingleSource 实跑 — 通过（单源面真实可达）

`go test ./internal/gateway -run '^TestMidFillSingleSource$' -count=1 -v`：`--- PASS (0.17s)`，EXIT=0；运行期日志含「只有 官方 支持分片，单源多连接」「6 段 × 1 源」，直接证明单源面可达。附带实跑父测试 `TestSourceStageFetchFail`（含 `hashleaf` 子例）：PASS，日志「整份校验失败…([镜像A 官方])」与两台不归因断言相符。

## 3. 冻结件 v9 只追加（除 sha 行）与 plan sha — 通过

- 字节比对（`c5d788d` 版 vs HEAD 版 `PLAN-FREEZE-R0.11.txt`，2674→2909 字节）：唯一行内改动是第 7 行 plan sha（`46fc87dd…`→`2ad0f50e…`，重绑必需，与 v8 同模式）；把 r4 版该 sha 替换为新值后，**r4 全文逐字节是 HEAD 版的前缀**（`b.startswith(a2)==True`），其后仅追加空行 + ERRATA v9 一行。v4–v8 历史句零改写。
- plan sha 复算：`sha256sum docs/3.5.39-plan.md` = `2ad0f50e3ed6918ea609f41d2d83df632471d1219f2481469ac4c11ae3c53b0b`，与冻结件第 7 行一致 ✓。

## 4. hashleaf 注释清理 — 首句已清，但清理不完整（F39G3-R5B-1，P2）

- 已完成（原误导首句消除）：`stageHashLeaf`（`source_stage_test.go:236-237`）现首句为结论式「真实拼装（两台）整份校验失败不产生 hash 行（:1030 len==1 门不可达，见计划 errata）」，旧句「真实叶子：单台拼装…以 ErrKind=hash 上报」已删（`git diff c5d788d..HEAD` 该文件仅此 3 行改动）。首句无误导残留 ✓。
- 未完成：r4 两份报告的处置要求是「清理 `stageHashLeaf` 草稿注释与误导首句、`stageStaleCarries` 对冲注释为结论式」，实际只改了第一项。`stageHashLeaf:255-262` 中段仍是草稿自问链（「预算只够 keep=1（…截断到 1？」「扩 targets 到 5 台…keep 截断为 4？仍非 1」），虽终点结论正确，但仍是推导草稿而非结论式注释；`stageStaleCarries:288` 对冲注释「若该轮走正常路径（无 probing 竞态）亦为 fetch 行」原样保留。行为/断言均正确、实跑稳定，仅注释形态未达 r4 处置口径，承 r4 P2 记 P2 残留：把 :255-262 压成两句结论、删 :288 对冲句即可关闭。

## 5. 实跑与现场记录

- `TestMidFillSingleSource`：PASS（日志证单源可达），EXIT=0。
- `TestSourceStageFetchFail/hashleaf`：PASS，EXIT=0。
- 冻结件：r4 版替换 sha 后为 HEAD 版逐字节前缀，尾追加 ERRATA v9；plan sha 复算一致。
- `git status --porcelain`：除并行线 r5-a 报告（未跟踪，非本线产物）外干净；HEAD 仍 `a430236`，未改任何已跟踪文件。

## 处置建议

1. **P2**：完成 r4 P2 剩余两项注释清理（`stageHashLeaf:255-262` 自问链改为结论式、`stageStaleCarries:288` 删对冲句），纯注释改动后重跑 `TestSourceStageFetchFail` 确认绿即可，无需重开整门。

四项复验中第 1–3 项全部成立、r4 的 P1 已关闭；唯一未闭合是注释清理只做了首句这一项，属 P2 级收尾，不影响任何运行期结论。
