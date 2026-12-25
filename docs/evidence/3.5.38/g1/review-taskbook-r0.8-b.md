VERDICT=CHANGES_REQUIRED
P0=0 P1=2 P2=3

# 任务书 R0.8 第六轮独立复审报告（线 B）

- 审核对象：`docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.8.md`（commit `7bb931a`，sha256 `9d5754c3b47e5fdb5da7a93189e9c4df7d50f1357467bcb54a8356e03e6f44ff`，990 行）
- 复审身份：未参与起草的独立复审人 B（第六轮）。只读；未读取本轮另一位复审人报告（`g1/review-taskbook-r0.8-a.md` 不存在/未访问）。
- 实跑位置：scratch `/opt/data/cache/scratch/r08`（仓库外副本；`docs/` 下只放 R0.8 一份任务书），仓库工作树未被修改，仅新增本报告文件。
- 依据：`wish-driven-delivery` SKILL §1/§4/§6 + `references/taskbook-freeze-checklist.md`（§2 门禁命令可执行、§9 复核轮次）+ `references/evidence-layout.md`。
- 说明：§5.7 / §6.5 的 `"$GO"` 以桩脚本（`cat "$FAKE_LIST"`）替代，因为候选树尚未实施、仓库内不存在任何新增具名测试；这是唯一可行的只读测法。

---

## 一、第五轮（R0.7）六条 finding 逐条裁定

**① [已关闭] §6.2 轮次指针错 — R0.8 L670**
R0.7 L666 写「逐条对应 **R0.5** 双审」（应 R0.6）；R0.8 L670 改为「逐条给『已关闭 / 未关闭 / 新发现』+ 行号（**逐条对应上一轮双审**的 P0/P1/P2 finding）」，不再写死错版本号，且同句点名报告落 `g1/review-taskbook-r0.8-a.md` / `-b.md`。全文 `grep -n 'r0\.[0-9]\|R0\.[0-9]'` 未再出现错位轮次（L3/L5/L73/L602/L670/L726/L868/L967 均自指 R0.8 或明确列出历史版本链）。已关闭。
遗留建议（非缺陷，见 P2-3）：改写成「上一轮」后不可机械核对，且 R0.7-b 建议的 §10 自检项「轮次引用 = 当前版本号 − 1」未采纳。

**② [已关闭（含残余，见 P1-2）] NAMED_RE 构造无命令 + 3.5.39 保留 24 项歧义 — R0.8 L712-718、L582-588**
- L712-716 给出可执行生成式：`{ cut -f2 …/named-38.tsv; cut -f2 …/named-39.tsv; printf '%s\n' <4 个既有测试>; } | sort -u | paste -sd'|' - | sed 's/^/(/;s/$/)$/'`，两版同一集合（恒含 38 的 24 项 + 39 的 27 项 + 4 既有），歧义消除。
- 实测（scratch，先跑 §5.7 生成 tsv）：`VER=3.5.38` 与 `VER=3.5.39` 均得 **55 个选项**（51 具名 + 4 既有），RE 长度 1861，两版逐字符相同；4 个既有测试在基线仓库均存在（`internal/gateway/privateauth_test.go:355`、`internal/metrics/crossrun_test.go:9`、`internal/scheduler/g3_fix_test.go:243`、`internal/metrics/p0_test.go:40`）。
- 3.5.39 保留断言在 L585-588 明文：`if [ "$VER" = "3.5.39" ]` 分支先查 38 的 24 项（L583-584 无条件执行）、再查 39 的 27 项；L582 注释与 §0.5 一致。
残余（P1-2）：该命令的输入是 G4 产物，G1 冻结 NAMED_RE 时并不存在，且无选项数断言 → 见 P1-2。

**③ [已关闭（引入一处计数漂移，见 P2-1）] §6.2 未列 `g1/count20.cmd.txt` — R0.8 L668、L672**
§6.2 清单新增第 11 项「G1 冻结产物 `g1/count20.cmd.txt`（`NAMED_RE` 与 `T`，见 §6.5 载入约定）」（L668）；§6.2 PASS 判据 L672 追加「`g1/count20.cmd.txt` 已冻结」；与 §6.5 L712 载入约定、G4-06 L747 自洽。已关闭。
副作用：G1 总览表 L602 仍写「两份计划 §6.2 **十项**齐备」，而 §6.2 现为 **11 项**（L658-668）→ P2-1。

**④ [已关闭] 脏树排除枚举漏 G1/G5/G6/G7 — R0.8 L710（另 L36、L601、L818）**
R0.7 L706 枚举为「G0/G2/G3/G4/G8」（漏 G1/G5/G6/G7）；R0.8 L710 改为封闭全称：「**G0–G8 全程** `docs/evidence/` 下的证据产物不计入脏树判据：干净判据统一用 `git status --porcelain -- . ':(exclude)docs/evidence'`（必须为空），其余路径必须干净」。L36（开工前）、L601（G0）、L818（G8 只读核验）、L820（docs-only 提交后全量 `git status --short` 空）口径一致，无遗漏门。已关闭。

**⑤ [未关闭（部分关闭）] §5.7 3.5.38 分支退出码恒 0 / tee 吞退出码 — R0.8 L570、L577、L583-588、L748 → 见 P1-1**
- 前半（脚本自身退出码）已修并实测：
  - L570 增 `set -o pipefail`；L577 计数断言 `|| { echo "FAIL named-count …"; exit 1; }`；L584/L587 差集断言改为 `if [ -s … ]; then echo FAIL …; exit 1; fi`（不再用返回 0 的 `if` 作末条命令）。
  - 实测（`sh -c 'set -o pipefail; . ./g47.sh'`，桩 GO 喂 `-list` 输出）：
    | 场景 | RC | 输出 |
    | --- | --- | --- |
    | A 3.5.38 树，24 项齐备 | **0** | — |
    | B 3.5.38 树，缺 1 项 | **1** | `FAIL missing-38` + 缺项名 |
    | B2 3.5.38 树，24 项全缺（空集） | **1** | 24 行缺项（空集不 PASS） |
    | C 3.5.39 树，24+27 齐备 | **0** | — |
    | D 3.5.39 树，缺 1 个 39 项 | **1** | `FAIL missing-39` |
    | E 3.5.39 树，39 齐备但 38 保留项缺 1 | **1** | `FAIL missing-38` |
  → 第五轮 P1 所述「3.5.38 分支零具名测试也 PASS」的假绿已消失。
- 后半（`tee` 吞退出码）**按 R0.8 L748 的字面写法仍未闭合** → P1-1。

**⑥ [已关闭] 公共前置未赋值 VER/OLDVER/BASE/EVD/IMAGE_TAG — R0.8 L730-738**
L734 `export VER=3.5.38 OLDVER=3.5.37 BASE=v3.5.37 IMAGE_TAG=mirror-lens:3.5.38-cand EVD=docs/evidence/3.5.38/g4`（L733 注释说明 3.5.39 取参数表右列、`BASE` 从 `g1/PLAN-FREEZE-R0.8.txt` 读）；L735-737 补 PATH/TMPDIR/GOTOOLCHAIN/GOFLAGS 与 `GO`/`GOFMT`、`test -x` + `go1.27.3` 版本断言。参数表 L722-728 与前置 L734 五变量一一对应，G4-01..G4-12 全部有落点。已关闭。
残留（P2-2）：`GO`/`GOFMT` 未 `export`。

---

## 二、本轮 finding

**[P1-1] L748（§6.5 G4-07）+ L570（§5.7 块首行）— `{ … } 2>&1 | tee` 仍吞掉 §5.7 脚本的失败退出码，「退出码以脚本为准」按字面不成立**
- 结论：L748 规定 G4-07 以 `{ … §5.7 整块 …; } 2>&1 | tee "$EVD/named-tests.log"` 执行并声称「退出码以脚本为准」，而唯一的 `set -o pipefail` 写在 L570，即**块内第一行**。bash 中管道左侧的 `{ … }` 在子壳执行，`set -o pipefail` 只改该子壳选项；外层管道 `{ … } | tee` 的 pipefail 由**调用方 shell** 决定（默认关闭），于是外层 RC = `tee` 的 RC = 0。实测已证明脚本自身在缺项时 RC=1（见 ⑤ 表格 B/B2/D/E），因此这条路径上「脚本 RC=1 → G4-07 记录 RC=0 → 假绿」仍然存在，正是第五轮 P1 要求的「并**前置** `set -o pipefail`」未被满足的形态（R0.8 把 pipefail 放进块内而非管道之前）。
- 证据/修法（任选其一，写进 L748 而非旁注）：
  1. 把 `set -o pipefail` 提到管道**之前**：`set -o pipefail; { … §5.7 块 …; } 2>&1 | tee "$EVD/named-tests.log"; rc=${PIPESTATUS[0]}; [ "$rc" -eq 0 ] || exit "$rc"`；
  2. 或不用 tee 取状态：`… > "$EVD/named-tests.log" 2>&1; rc=$?; cat "$EVD/named-tests.log"; exit "$rc"`；
  3. 或 `{ … } 2>&1 | tee … ; exit ${PIPESTATUS[0]}`（须在 bash 下）。
  并在 G4-07 判据里补「日志头/尾部记录脚本 RC 与 `PIPESTATUS[0]`」。
- 本线未实测该管道形态（工具调用预算用尽），判读依据为 bash/POSIX 管道子壳语义 + 上表实测的脚本 RC；修法第 3 条可直接一行验证。

**[P1-2] L712-716（§6.5 NAMED_RE 生成命令）— 生成式在 G1 时点输入不存在，会静默退化为 4 项且无选项数断言（假绿分母 55→4）**
- 结论：`NAMED_RE` 在 **G1** 冻结进 `g1/count20.cmd.txt`（L668/L712），但 L715 命令 `cut -f2 docs/evidence/$VER/g4/named-38.tsv` 读的是 **G4 目录**产物（由 G4-07 / §5.7 L574-575 生成，G1 时点不存在）。实测（scratch 空目录，无 tsv）：命令 **RC=0**，`cut` 只往 stderr 报错，`{ … }` 输出仅剩 4 个既有测试名 → `RE=(TestCrossRunClosedLabels|TestPrivateAuthWrongPasswordNegativeCache|TestSourceCandidatesHistogram|TestStaleEventLedgerBounded)$`，**4 个选项**（正常态 55 个）。G4-06 的唯一防空转判据是「日志中 `=== RUN` 计数 > 0」（L747），4 个既有测试足以让它通过 → `-count=20` 覆盖 55 → 4，而 G4-07 报的是 `n38=24/n39=27` 差集为空（它自己另跑一遍 §5.7），两份证据互不校验。第五轮 R0.7-b P2-2 建议的「断言 `grep -c '|'` 计数 = 24/51」未被采纳。
- 修法：①把 L574-575 的 awk 从 §5.7 提到 §6.5 公共前置（或让 L715 命令直接从任务书 awk 现算 named-38/39.tsv，不依赖 `$EVD`），使 G1 可独立复算；②命令末尾加机械断言：`test "$(printf '%s' "$RE" | tr -cd '|' | wc -c)" -eq 54 || { echo "FAIL named-re-options"; exit 1; }`（55 选项 = 54 个 `|`），并 `test -s` 两个 tsv；③G4-06 判据把「`=== RUN` > 0」收紧为「`=== RUN` 去重名数 == 55（3.5.38 树实测存在的子集须在日志头登记）」。

**[P2-1] L602（G1 总览表 PASS 判据）— 「两份计划 §6.2 十项齐备」与 §6.2 的 11 项不一致**
- 结论：§6.2 现列 1..11 共 **11** 项（L658-668，第 11 项为 ③ 修复新增的 `g1/count20.cmd.txt`），L602 仍写「十项齐备」。复核按字面点数会判「计划缺项/多一项」。
- 修法：L602 改「§6.2 **十一项**齐备（含第 11 项 `g1/count20.cmd.txt`）」，或把 §6.2 清单改成不写数量的「§6.2 全部条目齐备」。全文再 `grep -n '十项\|11 项\|十一项'` 复核。

**[P2-2] L736（§6.5 公共前置）— `GO`/`GOFMT` 未 `export`，与 L571「需先完成 §6.5 公共前置（GO 已定义）」的跨脚本约定不一致**
- 结论：L734 把 `VER/OLDVER/BASE/IMAGE_TAG/EVD` 都 `export`，L736 的 `GO=$(command -v go); GOFMT=$(dirname "$GO")/gofmt` 未 export。§5.7 块若落成独立脚本或子壳执行（`bash g47.sh | tee …`，L748 正是这种用法），`"$GO"` 为空 → `test -list` 命令找不到 → `test-names.txt` 空 → `missing-38` 非空 → RC=1（**fail-closed，不产生假绿**，已由场景 B2 的空清单等价路径验证）。属可运行性/报错噪声问题，非假绿。
- 修法：L736 改 `export GO=$(command -v go); GOFMT=$(dirname "$GO")/gofmt`；§5.7 块首加 `test -x "${GO:-}" || { echo GO_UNSET; exit 1; }`。

**[P2-3] L670（§6.2）+ §10（L918-952）— 「上一轮」不可机械核对，R0.7-b 建议的自检项未采纳**
- 结论：L670 用「上一轮双审」避免了写错版本号，但也失去可核对锚点；`references/taskbook-freeze-checklist.md` §9 要求逐条列上一轮 finding，而 §10 的 P0-01..P0-18 / P1-01..P1-10 / P2-01..P2-05 无一条约束「轮次引用 = 当前版本号 − 1」。属可选建议未采纳，允许保留但须登记。
- 修法：§10 加一条 P0/P1 自检项；或 L670 写「逐条对应 `g1/review-taskbook-r0.7-{a,b}.md` 的 P0/P1/P2 finding（0 P0 / 1 P1 / 4 P2）」。

---

## 三、已核实（本次实跑/实读）

- R0.8 身份：`git log -1` = `7bb931a`，`sha256sum` = `9d5754c3…6f44ff`，990 行；工作树在审前 `git status --porcelain` 空。
- §5.7 抽取脚本逐字抽出（L570-588，19 行）在两分支六个场景实跑，RC 表见 ⑤（A/B/B2/C/D/E）。
- §5.7 awk 抽取计数：`named-38.tsv` 24 行、`named-39.tsv` 27 行，与 L567/L577 冻结数 24/27/51 一致；表内 ID 无重名（`sort -u` 前后同数）。
- §6.5 L715 NAMED_RE 生成命令两版实跑：55 选项、长度 1861、两版相同；4 个既有测试名在基线仓库全部存在（file:line 见 ②）。
- 空输入退化场景实测：tsv 缺失时 RC=0、仅 4 选项（P1-2 证据）。
- §6.2 条目数清点：11 项（L658-668），与 L602「十项」冲突（P2-1）。
- 脏树判据出现处：L36、L601、L710（全称 G0–G8）、L818、L820，口径一致（④ 关闭证据）。
- 轮次指针扫描：全文无 R0.5/R0.6 残留错位（① 关闭证据）。
- §6 总览表 G0–G8 编号完整，G6 为性能对照（L774-787），未被借位。

## 四、NOT_VERIFIED

- L748 `{ … } 2>&1 | tee` 管道形态的退出码：未实跑（工具调用预算 12 次用尽），按 bash 管道子壳语义判读 → P1-1。
- `go test -list '^Test' ./...` 的真实输出：仓库当前不存在 51 个新增具名测试（实施未开始），以桩脚本模拟；真实 `go test -list` 会把 `ok  <pkg>` 行混入，`grep '^Test'` 已过滤，但多包同名测试与 `-run` 跨包匹配行为未在真实树上验证。
- §6.5 公共前置 L737 `go version | grep -q 'go1.27.3'` 的实机工具链路径 `/opt/data/tools/go/bin` 未复核（本机 `command -v go` 未在本次任务中验证）。
- 未做 R0.7 → R0.8 的逐字节 `diff -u`（仅按节抽查）；「差异仅限头部状态/依据、目标条款与文末落位句」未经机械证明。
- 本轮另一复审线 `g1/review-taskbook-r0.8-a.md` 按约束未读取；本报告不预判其结论。
