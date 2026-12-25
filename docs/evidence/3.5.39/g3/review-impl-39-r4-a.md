VERDICT=CHANGES_REQUIRED P0=0 P1=1 P2=1

# 3.5.39 G3 r4-A 终局：hash 文案统一 + helper 改名 + 兜底覆盖（修复提交 c5d788d）

- 仓库/分支/HEAD（复核时点）：`/opt/data/repos/mirror-lens`，`release/3.5.39`，`c5d788d81aa5fec838dafb4fb26de476cfc867c9`；基线 `42fc904`。r3 报告：`review-impl-39-r3-a.md`（P1=1）、`review-impl-39-r3-b.md`（P1=0）。
- 方法：静态回源 + 具名全轮实跑 + 两处临时变异（改行实跑后备份还原）。Go：`PATH=/opt/data/tools/go/bin:$PATH TMPDIR=/tmp`。
- 结论速览：helper 改名、兜底 :1076 子例、具名 55 计数、fakeip :39 变异红**均闭合**；§3.2 hash 双口径已删除、三处死值一致、plan sha 复算一致。但新登记「midparallel:339 len==1 单源面同理不可达」**与源码和既有测试矛盾**（该面明文可达，已实跑证明）——冻结记录新增错误陈述，须订正重绑（P1）。另 hashleaf 草稿注释未清理（P2，承 r3-A-4）。

## 发现汇总

| ID | 级别 | 一句话 |
|---|---|---|
| F39G3-R4A-1 | P1 | 计划 :54 与冻结件 ERRATA v8 称 midparallel:339 的 `len==1` 单源面「同理不可达」——源码明文允许单源接入且 `TestMidFillSingleSource` 实跑通过，该面可达；正确登记应为「可达、仅内部归因、不产 hash 行」 |
| F39G3-R4A-2 | P2 | `stageHashLeaf` 体内大段互相矛盾的草稿注释未清理（承 r3-A-4 只改名未清注释），首句注释与实际断言相反；stale 对冲注释亦在 |

## 1. hash 文案统一 — 双口径已删，但 midFill 登记错误（F39G3-R4A-1，P1）

- 已统一部分（闭合）：计划全文 grep `hash` 共 6 处（:54/:55/:62/:69/:73/:165/:168-171），「唯一显式写入点」已无残留（`唯一` 仅剩 :126 stale 句，与 hash 无关）；§3.2:54 改为「**`hash` 冻结死值（无可达生产写入点）**」并注「删除该 ErrKind 不改变任何运行期输出」；判定表 :69「`hash` 无生产写入行」、:73「`hash`（冻结死值：无可达写入点）」；文末 ERRATA hash 可达性订正（:168-171）同口径「与 body/cancel/lease_timeout 同列冻结死值」。三处一致死值，r3-A P1 的双口径主体关闭。冻结件 `PLAN-FREEZE-R0.11.txt` 已同步：plan sha 更新为 `46fc87dd…` 并追加 ERRATA v8。
- 错误新增部分：:54 对 `midparallel.go:339` 的登记尾巴「其 `len==1` 单源面同理不可达，一并登记」不实。回源：`midparallel.go:96` 准入门 `len(srcs)<1` 才 decline；:100-102 明文「只剩一台也能接：对同一台开多连接分段」并打日志；:123 `rangeAdmit(ctx,1,n)` 无 Scope 时 `return targets,true`（下限随入参=1，keep=1）；:342 `len(srcs)==1 → failSrc=&srcs[0].t` 后 `recordIntegrityFailure`。实证：`TestMidFillSingleSource`（`midparallel_integration_test.go:218`，`newMidFixture(t,1)`）实跑 PASS，日志「6 段 × 1 源」——单源面运行期可达且有既有测试守门，并非不可达。冻结件 ERRATA v8 复述了同一错误（「len==1 single-source face registered as likewise unreachable」）。
- 影响定级：hash 冻结结论本身不受影响——midFill :342 可达也只走 `recordIntegrityFailure` 内部归因、无上报载体、不产 hash 指标行（:54 前半句登记正确）。但冻结件对一条明文可达、且有测试的路径作了相反的不可达陈述，属登记错误而非登记缺失：G4 按 §3.2 核对 midFill 叶子时会得出「:342 归因面为死代码」的错误结论，与源码/测试直接打架。按 r3 以「登记与源码矛盾」定 P1 的同族惯例，本项定 P1。处置：把该尾巴改为「其 `len==1` 单源面可达（单源多连接为明文设计），仅 `recordIntegrityFailure` 内部归因，不产 hash 行」；冻结件 v8 对应句同步订正，重算 plan sha 并追加 v9（或在 v9 中声明更正 v8 该句，不得静默改写 v8 历史句而不留痕）。
- 附带观察（不另立项）：§3.2 fetch 叶子清单（:60）仍列 `parallel.go:1030` 而无注记。stage 维度上该调用点确设 `Stage:"fetch"`，列为叶子不算 hash 可达性声明，且 :54 已就地说明不可达，故不构成双口径；订正时可在该叶子尾加「（ErrKind=hash 不可达，见上）」一并收口。

## 2. 三 helper 改名 — 闭合

- 回源：`internal/gateway/source_stage_test.go` 中 `grep ^func Test` 仅 8 个原顶层（:46/:61/:73/:95/:118/:133/:145/:158），无新增；三哨兵已改名小写 helper：`stageFakeipPenetration`（:205）、`stageHashLeaf`（:235）、`stageStaleCarries`（:281），仍以 `t.Run` 并入具名父测试：`hashleaf`（:70，父 `TestSourceStageFetchFail`）、`fakeip`（:130，父 `TestSourceStageNeutral401403404410`）、`stale`（:155，父 `TestSourceStageNoStatusErrorNotHTTP`）。顶层孤儿消除，无过滤全跑不再 58/双跑。
- 实证：具名轮输出子 RUN 行齐全：`TestSourceStageFetchFail/hashleaf`、`TestSourceStageNeutral401403404410/fakeip` 及 `localEgress44`/`connectControl39` 两叶子、`TestSourceStageNoStatusErrorNotHTTP/stale` 均出现且 PASS。

## 3. 兜底 :1076 与 fakeip :39 变异 — 闭合

- 新增子例回源：`TestCrossRunCommitFailureNotNoop/fallback`（`crossrun_noop_test.go:107-122`）构造不一致（good+bad）走 race 权威兜底（`replica.go:1071` 置 `fallback`），`f.gw.cache=brokenCache(t)` 使 `commitReplicaArtifact` 失败，断言 `Outcome=="fail"`；:87 注释已订正为「权威兜底提交失败改写行由 fallback 子例覆盖（见下）」，不再声称未覆盖项。
- 变异实证（备份还原）：删 `replica.go:1076` 改写行后实跑 `TestCrossRunCommitFailureNotNoop` → **fallback 子例变红**（`实际 "fallback"`，RC=1），sequential/race 不受影响（各自独立改写行）；还原后三子例全 PASS。证明子例真实触达 :1076，非冒充。
- fakeip 变异复验：中性化 `forceStageOther`（fakeip_errors.go:38，去掉 `out[0].Stage="other"`）后 `connectControl39` **变红**，`localEgress44` 仍绿（scheduler 侧 OutcomeLocalEgress 兜底，与 r3 裁决一致）——:39 判别力仍成立；还原后全绿。

## 4. 具名 55 计数与三 SHA — 复算一致

- 具名轮实跑（`source count20.cmd.txt` 的 NAMED_RE，成员 55/54 pipes 复核一致）：`go test ./... -run "$NAMED_RE" -count=1 -v` 顶层 `=== RUN   Test[^/]+$` = **55**，`--- FAIL` 0，RC=0，各包 ok。
- 三 SHA 逐项复算：plan `sha256sum docs/3.5.39-plan.md` = `46fc87ddbf0e4c57cef5482f06d5604450ffa25b69dd834460420ea4f965f839`，与冻结件一致 ✓；taskbook `9717c95a…` 实算一致、`git rev-parse HEAD:<taskbook>` = `b4b0dfc8…` 一致 ✓；baseline `42fc9042…`、prior_baseline `55aa964b…` 一致 ✓。

## 5. 测试注释残留（F39G3-R4A-2，P2）

- `stageHashLeaf`（:235-264）大段草稿式自问注释未随改名清理：首句仍称「真实叶子：单台拼装源整份校验失败 → parallel.go:1018 分支以 ErrKind=hash 上报」，与实际两台不归因断言相反；中段「keep=1 仅在 targets>…？仍非 1」等自问残留。行为正确（断言与 errata 一致、实跑稳定），但注释误导读者，承 r3-A-4 未关。`stageStaleCarries` 内「若走正常路径亦为 fetch」的对冲注释亦在。建议清理为结论式注释，与本次 :54 订正一并提交。

## 6. 实跑记录

- 具名全轮：顶层 RUN=55、FAIL=0、EXIT=0；三哨兵子 RUN 5 行 + fallback 子 RUN 均出现。
- 变异后还原核验：:1076 删除 → fallback FAIL（实际 "fallback"）；forceStageOther 中性化 → connectControl39 FAIL、localEgress44 PASS。两项均由备份还原，复跑基线四测试（T39-05 三子例 + 三父测试）全 PASS。
- `git status --porcelain`：除本报告（未跟踪）外干净；HEAD 仍 `c5d788d`，未改任何已跟踪文件。

## 7. 处置建议

1. **P1**：订正计划 :54 与冻结件 v8 的 midFill 句——「同理不可达」改为「可达（单源多连接明文设计）、仅内部归因、不产 hash 行」，追加 ERRATA v9 并重绑 plan sha；可在 :60 fetch 叶子的 :1030 处加不可达注记一并收口。
2. **P2**：清理 `stageHashLeaf` 草稿注释与误导首句、stale 对冲注释为结论式。

代码行为（hash 死值、helper 折叠、:1076 兜底、fakeip :39、具名 55、三 SHA）全部运行期成立；剩余阻塞仅冻结记录中 midFill 可达性的一句错误陈述，订正重绑后即可翻 PASS。
