VERDICT=CHANGES_REQUIRED P0=0 P1=1 P2=3

# 3.5.39 G3 r3-A：fakeip 分路径 + hash 死值 + 折叠复验（修复提交 793f622）

- 仓库/分支/HEAD（复核时点）：`/opt/data/repos/mirror-lens`，`release/3.5.39`，`793f6227e286ede339086dab48a0e44c4a252521`；基线 `42fc904`。r2-A 报告：`docs/evidence/3.5.39/g3/review-impl-39-r2-a.md`（P1=1 fakeip/hash 判别力、P2=2 兜底:1076 无覆盖+三哨兵游离）。
- 方法：静态回源 + 临时变异（改行实跑目标测试后已用备份还原，`git status` 除本报告外干净、HEAD 未动）+ 全仓具名轮实跑。Go：`PATH=/opt/data/tools/go/bin:$PATH TMPDIR=/tmp`。
- 结论速览：fakeip 分路径**已闭合**（:39 变异红、:44 绿可接受——scheduler 兜底为有意双保险，:39 子例是唯一哨兵）；hash 不可达结论**成立**（tryParallel 路径），但 errata 措辞与计划 §3.2 仍保留可达面声称、登记不完整（P1）；`replica.go:1076` 兜底**仍无覆盖且注释不实**（P2，见 §5）；三哨兵折叠**功能成立但留顶层孤儿**（P2，见 §4）；errata 三 SHA **复算一致**。

## 发现汇总

| ID | 级别 | 一句话 |
|---|---|---|
| F39G3-R3A-1 | P1 | hash 死值订正只落 errata，计划 §3.2 仍称「唯一显式写入点/可达子集」且列 parallel.go:1030 为 fetch 叶子；errata 未登记 midFill 单台可达面与删除条件，冻结口径自相矛盾 |
| F39G3-R3A-2 | P2 | `replica.go:1076` 权威兜底提交失败仍无子例覆盖，`crossrun_noop_test.go:87` 注释「删任一行均红」不实（r2-A P2-2 未关） |
| F39G3-R3A-3 | P2 | 三个 `*Sub` 仍是顶层 `Test*` 函数：具名轮内经 t.Run 执行、顶层 RUN 仍 55，但无过滤全跑时顶层多 3、子例双跑，与「折叠为子测试」目标半吊子 |
| F39G3-R3A-4 | P2 | hashleaf 测试体含大段互相矛盾的草稿注释（:236-264 自问自答）、派生层反向断言仍自带 `ErrKind:"hash"`，且真实两台断言依赖 corrupt 夹具恰好走校验失败分支（当前实跑稳定，但无失败守门） |

## 1. fakeip 分路径 — 关闭（r2-A P1 前半）

- 结构：`TestSourceStageFakeipPenetrationSub`（`source_stage_test.go:205`）内 `localEgress44`（:208-219，断言 `other/neutral` 且不得出现 `stage="fetch"`）与 `connectControl39`（:220-232，断言 `other/fail` 且不得出现 fetch）各自独立 `stageSetup`，OR 断言已删除。:39 路径回源：`fakeip_errors.go:48-51` connect_control → `reportSource(OutcomeFail)` + `forceStageOther`；:44 路径：`:55` → `ReportOutcome(OutcomeLocalEgress)` + `forceStageOther`。✓
- 变异实证（临时把 `forceStageOther` 的 `out[0].Stage="other"` 中性化 → 跑 `TestSourceStageNeutral401403404410`）：
  - **:39 子例红**：`connectControl39 FAIL`（`:227 :39 应记 other/fail`），实际行 `stage="fetch",result="fail",error_code="connect"`——forceStageOther 在该路径唯一生效点被证伪。✓
  - **:44 子例仍绿**：`localEgress44 PASS`。原因：scheduler 侧 `scheduler.go:1467-1469` 对 `OutcomeLocalEgress` 强制 `stage="other"`（注释明示「与 gateway 强制点双保险」）。反向变异（只关 scheduler 兜底、保留 forceStageOther）→ 两子例均绿，证明 gateway 侧单独生效。双保险各自独立守门成立。
- **裁决：:44 在删 gateway 强制点后仍绿可接受**，且为预期设计（双保险）。判别力缺口由 :39 子例唯一闭合：:39 走 `OutcomeFail` 不经 scheduler 兜底，是计划 §3.2「:39 单独强制」条款的唯一运行期哨兵。测试注释（:206-207）如实登记此分工，与变异结果一致。r2-A P1 的 fakeip 半边关闭。

## 2. hash 不可达 — 结论成立，登记不完整（F39G3-R3A-1，P1）

### 2.1 tryParallel 路径回源（结论成立）

- 入口门：`parallel.go:373-376` `len(srcs)<2 → decline`（srcs 来自 `parPreflightShared` :363）；拼装前 `srcs` 恒 ≥2。✓
- 截断门：`parallel.go:439` `keep,admitted := rangeAdmit(ctx,len(srcs),n)` → `:445-447` `if keep>0 && keep<len(srcs) { srcs=srcs[:keep] }`。`rangeAdmit`（`unifiedwire.go:415-435`）：先截断到 `unified.MaxRangeTargets=4`（`unified/errors.go:45`），无 Scope 时 `return targets,true`（下限即入参，下限随入参 ≥2）；有 Scope 且 Reserve 失败 → `return targets,false`（调用方 :440-444 decline，不拼装）。故 `keep` 恒不低于 2（当入参 ≥2 时）。:447 切片后 `len(srcs)==keep≥2`。✓
- 无其他缩减：`srcs` 在 :363→:1030 间仅 :446 切片一处赋值（grep `srcs =` 全文件仅此一处 + 预检 append）。:1022/:1029 的 `len(srcs)==1` 在 tryParallel 内不可达，`failSrc` 恒 nil，`:1030` 的 `ErrKind:"hash"` 无生产写入。✓
- 测试实证：hashleaf 子例 `parFixture`+`mirror.corruptAt` 真实两台拼装，日志实测 `整份校验失败 … ([镜像A 官方])` 且 `error_code="hash"` 不出现——断言对象真实（10/10 稳定绿，见 §6）。
- 变异：删 `:1030` 的 `ErrKind:"hash"`（改空）后 hashleaf 仍绿——与 errata「删除变异不再改变任何运行期输出」一致。✓

### 2.2 登记缺口（P1）

- 计划 §3.2（`docs/3.5.39-plan.md:53-55` 本提交未改）仍写：`hash` 为「唯一显式写入点」、列入「可达子集」、并在「逐调用点阶段冻结」的 fetch 叶子清单中保留 `parallel.go:1030`。errata 新增「冻结死值」段与 §3.2 正文直接矛盾：同一文件一半说可达、一半说死值。按本仓「errata 为准」惯例（:51 签名例）读者须自行裁决优先级，冻结件不得留双口径。
- errata 未登记 midFill 面：`midparallel.go:96-100` 允许 `len(srcs)==1` 接入（单源多连接是明文设计），`:123` 同样经 `rangeAdmit`（下限随入参，入参可为 1），其整份校验失败分支（`:338-346`）`len(srcs)==1` 时设 `failSrc` 并 `recordIntegrityFailure`，但不写 `ErrKind:"hash"` 指标行。故「hash 行无生产写入点」全仓成立、midparallel 不产 hash 行——但 errata 未提 midFill 的单台归因面，只说「两台拼装」；将来有人给 midFill 补报时无登记可循。**建议**：errata 补一行 midFill:338 单台面（不产 hash 行、仅内部归因）+ 删除 :1030 的可达性恢复条件须含「改动准入门同时改登记」。
- §3.2 订正方式：把 §3.2 的 hash 条目与 fetch 叶子清单中的 `:1030` 一并改为「冻结死值（见 errata）」或加注指针，使正文与 errata 单口径。当前状态按双审惯例（意见→订正→再冻结）属 P1：实现无错，冻结记录未闭合，G4 按 §3.2 逐叶子核对必与 errata 打架。
- 附带：测试内派生层反向断言（:274）仍直构 `Hint{ErrKind:"hash"}`——其作用仅证派生层接受 hash 值，与段落注释自述一致，不构成「叶子判别力」；标题 `TestSourceStageHashLeafSub` 与正文「真实叶子」表述（:236 首句「单台拼装源整份校验失败→上报」）与实际断言（两台不归因）相反，:236-264 大段草稿式自问注释（「keep=1 仅在 targets>…？仍非 1」）应清理为结论式注释（F39G3-R3A-4）。

## 3. errata 三 SHA — 复算一致

`PLAN-FREEZE-R0.11.txt`（793f622 版）逐项复算：

- `plan sha256=00e3c4ff3469af69e2b69e7974b0dd4190b49999edf04715df38dd3f28343b69`：`sha256sum docs/3.5.39-plan.md` 实算一致 ✓（派发所述 `00e3c4ff…` 吻合）
- `taskbook_sha256=9717c95a…`、`taskbook_git_blob=b4b0dfc8…`：实算/`git rev-parse HEAD:<path>` 一致 ✓
- `baseline_commit=42fc9042…`、`prior_baseline=55aa964b…`：一致 ✓
- ERRATA v7 已追加（hash 可达性订正 + heavier 误植修正，§12 `heavier`→「计数落点」已改 ✓）；`stale_outcomes_test.go` 尾部死语句 `_ = httptest.NewRecorder` 及 import 已清理 ✓。

## 4. 折叠与具名计数 — 功能成立，形态半吊子（F39G3-R3A-3，P2）

- 映射回源：计划口径 fakeip→T39-11、hashleaf→T39-08、stale→T39-13（`docs/3.5.39-plan.md:59,61,133`）。代码：`TestSourceStageNeutral401403404410`（T39-11，:118）尾 `t.Run("fakeip",…)`（:130）；`TestSourceStageFetchFail`（T39-08，:61）尾 `t.Run("hashleaf",…)`（:70）；`TestSourceStageNoStatusErrorNotHTTP`（T39-13，:145）尾 `t.Run("stale",…)`（:155）。三者均在父测试断言之后执行，父失败则子测试不跑（顺序：先父断言 `Fatalf` 后 `t.Run`）——父红时子 RUN 行缺失，G4 按 RUN 行机检会把「父失败」同时记为「哨兵未执行」，可接受但建议登记。✓ 一半
- 计数：`source count20.cmd.txt` 后 54 pipes/55 成员；全仓 `-run "$NAMED_RE"` 实跑顶层 `=== RUN   Test[^/]+$` = **55**（== EXPECT_RUNS），`--- FAIL` 0，EXIT 0 ✓。子测试行实测存在：`TestSourceStageFetchFail/hashleaf`、`TestSourceStageNeutral401403404410/fakeip/localEgress44`、`…/connectControl39`、`TestSourceStageNoStatusErrorNotHTTP/stale`——grep 子 RUN 行确认三哨兵在具名轮内确被执行，游离状态（r2-A P2-3）已修复。✓
- 半吊子：三个 `*Sub` 函数仍以 `func Test*` 顶层形态存在（:205/:235/:281）。`go test -run TestSourceStageFakeipPenetrationSub` 可独立顶层运行；无过滤全跑时顶层 RUN 变 58（55+3），子例双跑（顶层一遍 + 具名轮内一遍），且与「折叠为子测试（不新增具名计数）」的字面目标不符——计数口径（55）未受污染纯属 NAMED_RE 锚定掩盖。根因是 Go 惯例：被 `t.Run` 调用的辅助应改名 `xxxSubTest`/`fakeipSub` 或闭包内联。**处置**：改名三函数为非 `Test` 前缀（`fakeipPenetrationSub` 等），顶层 RUN 回 55、无过滤亦然；或在报告/冻结件登记「顶层孤儿 Sub」为已知形态并单列 -run 命令——前者一行改名，后者留债，不建议后者。
- stale 子例判别力（静态）：`Candidate{ProbeTok:999}` 走 token_mismatch stale 双写（scheduler），与首跑期 r2 变异红结论一致，本提交仅改名+挂载，未削弱。注：子例内注释「若走正常路径亦为 fetch」的对冲表述 r2-A 已判多余，未清理（并入 F39G3-R3A-4 清理项）。

## 5. 兜底 :1076 — 仍无覆盖（F39G3-R3A-2，P2，r2-A P2-2 未关）

- 本提交 diff 不含 `replica.go` / `crossrun_noop_test.go`。`TestCrossRunCommitFailureNotNoop`（T39-05）仍仅 sequential（走 `:898` 改写行）与 race 胜者（走 `:1048`）两子例；`:1071` 置 `fallback`、`:1076` 提交失败改 `fail` 的权威兜底分支无子例命中（`TestCrossRunFallbackUnchanged` 只断言成功回退为 fallback，不含提交失败）。
- `:87` 注释「删任一行 outcome 改写均红」仍不实——删 `:1076` 改写行无测试变红（与 r2-A 变异结论一致）。派发述「2 P2：兜底 :1076 无覆盖」列为修复目标，本提交未触及，属未关闭项。建议补兜底子例（不一致回退 + brokenCache，或删 :1076 变异后须红），并订正注释为三落点口径。
- 定级 P2：代码静态正确（:1076 改写行存在），缺的是哨兵；与 fakeip/hash 同族的判别力问题，但影响面限于 crossrun outcome 标签，不阻塞行为正确性。

## 6. 实跑记录

- 变异后还原核验：每项变异后 `cp 备份 → git status --porcelain` 空（除本报告），HEAD 仍 `793f622`。
- fakeip 变异：forceStageOther 中性化 → `connectControl39 FAIL` / `localEgress44 PASS`；scheduler 兜底关 + forceStageOther 留 → 两子例 PASS。基线两子例 PASS。
- hash 变异：删 `:1030 ErrKind:"hash"` → hashleaf PASS（10/10 稳定，含日志实证两台校验失败）；基线 PASS。
- 具名全轮：`go test ./... -run "$NAMED_RE" -count=1 -v` → 顶层 RUN=55、FAIL=0、各包 ok；三哨兵子 RUN 行 5 行（fakeip 含两叶子）均出现。
- 三 SHA 见 §3。

## 7. 处置建议

1. **P1**：计划 §3.2 hash 条目与 fetch 叶子清单中 `parallel.go:1030` 改为冻结死值口径（或指针注记），errata 补 midFill:338 单台面登记一行；重绑 plan sha 至 errata v8。
2. **P2**：三 `*Sub` 改名去 `Test` 前缀（顶层 RUN 回 55、无过滤不双跑）；清理 hashleaf 草稿注释与 Sub 误导首句、stale 对冲注释。
3. **P2**：补 `replica.go:1076` 兜底提交失败子例并订正注释，或在 errata 登记「:1076 无哨兵仅静态」。

P0=0：fakeip 双路径、hash 两台不归因、具名 55 计数、errata SHA 均运行期成立，无行为/下载/选源回归。P1 仅剩冻结记录双口径未闭合（实现正确、记录矛盾），按本仓冻结惯例须订正重绑后方可 PASS。
