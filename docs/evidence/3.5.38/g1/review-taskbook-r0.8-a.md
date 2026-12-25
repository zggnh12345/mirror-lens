VERDICT=PASS

P0: 0 项 / P1: 0 项 / P2: 5 项

审核对象：`docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.8.md`
- commit `7bb931a`（`git log --oneline -1` 实测，仅新增 R0.8 与 r0.7 双审报告，无代码改动）；sha256 `9d5754c3b47e5fdb5da7a93189e9c4df7d50f1357467bcb54a8356e03e6f44ff`（本机 `sha256sum` 实测，与派发口径一致），990 行；`git status --porcelain` 空。
- 审核线：A（第六轮独立复审：逐条判第五轮 6 条 finding 的关闭情况 + 抽查新问题）。只读审核，未改代码/任务书/提交；未读取本轮另一线报告（`review-taskbook-r0.8-b.md` 未读）。旧稿 R0.7 与历轮报告（r0.3–r0.7）只读参照。

---

## 一、第五轮 finding 逐条裁定（带 R0.8 行号）

1. **[已关闭]** ①§6.2 轮次指针错 — L670 已改为「逐条对应**上一轮**双审的 P0/P1/P2 finding」，不再写死版本号。全文 `grep -n 'R0\.[0-9]'` 扫描：L1/L3/L5/L12/L38/L73/L74/L201/L392/L572/L602/L670/L726/L733/L868/L967 均为当前版本、下一版本（R0.9）或历史/草案引用，无错位轮次指针。修法（去版本号指针）比「R0.5→R0.6」更耐递增，接受。
2. **[已关闭]** ②`NAMED_RE` 构造无命令、3.5.39 保留 24 项歧义 — L712-718 已给出可执行生成命令（取 `named-38.tsv` + `named-39.tsv` + 4 个既有测试，`sort -u | paste -sd'|'`，`sed` 加 `^(…)$`），并明写「两版相同：全部 51 个具名测试 + 4 个既有相关测试；3.5.38 树只会跑其中已存在的 24+4 个」；L89、L567 同步写明「另保留 3.5.38 的 24 项**存在性断言**」，L582-588 3.5.39 分支同时查 38 的 24 项与 39 的 27 项，歧义消除。本机 scratch 实跑：`n38=24 n39=27 sum=51`，无重名/空名；生成式输出 55 个名字、54 个 `|`、长度 1862，非空且成员与 §5 矩阵一致。残留措辞见下方 P2-4。
3. **[已关闭]** ③§6.2 清单/PASS 未列 `g1/count20.cmd.txt` — §6.2 已增第 11 项（L668「G1 冻结产物 `g1/count20.cmd.txt`（`NAMED_RE` 与 `T`，见 §6.5 载入约定）」），G1 PASS 判据 L672 已含「`g1/count20.cmd.txt` 已冻结」。修订引入的遗留见 P2-1（L602 仍写「十项」）。
4. **[已关闭]** ④脏树排除枚举漏 G1/G5/G6/G7 — L710 已由枚举改为「G0–G8 全程 `docs/evidence/` 下的证据产物不计入脏树判据：干净判据统一用 `git status --porcelain -- . ':(exclude)docs/evidence'`（必须为空）」，L36/L601/L818 一致，L820（G8 第 4 步）保留「docs-only 提交后断言全量 `git status --short` 空」的收尾例外。全文 `git status` 扫描 8 处均落入上述两类，无第三口径。
5. **[已关闭]** ⑤§5.7 3.5.38 分支退出码恒 0、`tee` 吞退出码 — L583-584 改为无条件 `comm -23 … ; if [ -s missing-38.txt ]; then echo FAIL; cat …; exit 1; fi`（移出 `if [ "$VER" = "3.5.39" ]` 之外），L586-587 3.5.39 分支同构；L570 块首加 `set -o pipefail`；L748 G4-07 已写明 `set -o pipefail` + 整段 `{ …; } 2>&1 | tee "$EVD/named-tests.log"`，退出码以脚本为准。本机 scratch 实跑（把 `go test -list` 行替换为 `:` 并置空 `test-names.txt` 模拟零具名测试）：`VER=3.5.38 → rc=1, missing-38.txt=24 行`；`VER=3.5.39 → rc=1, missing-38.txt=24 行`（在 38 断言处即 exit 1）——不再恒 0。`pipefail` 作用域残留见 P2-3。
6. **[已关闭]** ⑥公共前置未给 `VER/OLDVER/BASE/EVD/IMAGE_TAG` 赋值 — L734 已增 `export VER=3.5.38 OLDVER=3.5.37 BASE=v3.5.37 IMAGE_TAG=mirror-lens:3.5.38-cand EVD=docs/evidence/3.5.38/g4`，并注明「按参数表为本版赋值（3.5.39 时用右列；BASE 从 g1/PLAN-FREEZE-R0.8.txt 读取）」。3.5.39 侧无机械读取命令，见 P2-5。

---

## 二、本轮新发现（均 P2，不阻断冻结）

- [P2] L602（§6 G1 门 PASS 判据）— **「两份计划 §6.2 十项齐备」与 §6.2 实有 11 项不一致** — R0.8 在 §6.2 增列第 11 项（L668 `g1/count20.cmd.txt`）后，未同步 L602 的「十项」计数；按字面复核 G1 会按 10 项点数，与 §6.2 清单及 L672（已含 `count20.cmd.txt`）自相矛盾。证据：`grep -n '十项' R0.8` 仅命中 L602，而 §6.2 编号为 1..11（L658-668）。修法：L602 改「两份计划 §6.2 十一项齐备（含 `g1/count20.cmd.txt`）」，或改「§6.2 清单齐备」去掉计数。
- [P2] L5、L967（版本头与状态表）— **第五轮统计自述「0 P0 / 1 P1 / 4 P2」与历轮报告去重计数不符** — `review-taskbook-r0.7-a.md` 声明 0/0/4（L15 轮次指针、L16 NAMED_RE 未关闭 + L20 count20-in-G1、L21 脏树枚举新发现），`review-taskbook-r0.7-b.md` 声明 0/1/3（L26 退出码 P1 + L27 轮次指针、L28 NAMED_RE、L29 公共前置）；两线重叠 2 条（轮次指针、NAMED_RE），去重后为 **1 P1 + 5 P2**（即本轮派发口径的 ①②③④⑥ + ⑤）。任务书自述的「4 P2」少计 1 条。不影响冻结判据，但会在后续轮次被当作轮次基数引用。修法：L5/L967 改「0 P0 / 1 P1 / 5 P2」。
- [P2] L748（G4-07 命令）、L570（§5.7 块首）— **`set -o pipefail` 写在 `{ …; }` 子壳内不能把失败传播到外层 `| tee` 管道** — L570 的 `set -o pipefail` 属于 §5.7 块自身；按 L748 的包法 `{ …§5.7 块…; } 2>&1 | tee "$EVD/named-tests.log"`，该选项只作用于管道左端子壳，外层管道退出码仍取 `tee` 的 0。本机实测：`bash -c 'set +o pipefail; { set -o pipefail; exit 1; } 2>&1 | tee /dev/null >/dev/null; echo $?'` → `0`；父壳先 `set -o pipefail` 时 → `1`。L748 文本把 `set -o pipefail` 与 `{ … } | tee` 并列，操作者若整段复制会把 pipefail 放进子壳，G4-07 再次变成「日志有产出、RC 恒 0」。修法：L748 明写「**先在当前 shell 执行** `set -o pipefail`（不得只依赖 §5.7 块首那行），再 `{ … } 2>&1 | tee …`」，并补判据「管道整体 RC 与脚本一致（可用一次人为 `missing` 反例验证）」。
- [P2] L712-718（§6.5 载入约定）— **`NAMED_RE` 只断言「非空」，不校验成员数** — 生成式输出 55 个名字（54 个 `|`，本机实测），但判据仅「`NAMED_RE` 非空」（L718）；被截断或漏 `named-39.tsv` 的正则仍非空，且 G4-06 的 `=== RUN > 0` 仍成立（3.5.38 只需 24+4 就 >0），假绿面依旧存在。修法：在 L718 增「`printf '%s' "$NAMED_RE" | grep -o '|' | wc -l` == 54（3.5.38 树至少覆盖 24+4，3.5.39 树覆盖 51+4）」，或把 `NAMES` 计数（55）写进 `g1/count20.cmd.txt` 一并冻结。
- [P2] L733-734（§6.5 公共前置）— **3.5.39 的 `BASE` 无机械读取命令、且前置行硬编码 3.5.38 值无 `test -n` 防护** — 注释说「3.5.39 时用右列；BASE 从 g1/PLAN-FREEZE-R0.8.txt 读取」，但没有给出读取命令（如 `BASE=$(awk '/^base_commit=/{print $2}' …)`），也未按 r0.7-b 建议补 `test -n "$EVD" && test -n "$BASE"` 断言；照抄 L734 直接跑 3.5.39 会让 G4-08/G4-11 以 `VER=3.5.38`、`OLDVER=3.5.37`、`BASE=v3.5.37` 执行——G4-11 的 `git diff $BASE..HEAD` 仍能跑出非空 diff（不会静默空集），但 G4-08 常量断言会直接失败，属可发现的误配而非假绿。修法：补一行 `test -n "$EVD" && test -n "$BASE" && test "$VER" = "$(basename "$(dirname "$EVD")")" || exit 1`，并给 3.5.39 的 `BASE` 取值命令。

---

## 三、本机实跑与回源（只读）

- 文件身份：`sha256sum` = `9d5754c3…e6f44ff`（与派发口径一致）；`git log --oneline -1` = `7bb931a docs: 任务书 R0.8（关闭 R0.7 五轮 P1/P2）+ r0.7 双审报告`；`git status --short` 空；`diff -u R0.7 R0.8` 157 行，差异仅限版本号/冻结记录名（R0.7→R0.8、R0.8→R0.9）、历史版本行、§5.7 抽取块（L570-588）、G1 门行 L602、§6.2 第 11 项与 PASS 行 L668/L672、§6.5 载入约定 L712-718、公共前置 L733-734、G4-07 行 L748、§8.2 冻结记录名、§11 状态行——**未放宽任何门槛、未删任何测试或门禁**。
- §5.7 抽取块（L570-588）在 scratch 逐字复制实跑：`named-38.tsv` 24 行、`named-39.tsv` 27 行，去重后 `n38=24 n39=27 sum=51`，无重名、无空字段、无 NF≠2 行。
- §5.7 退出码反例实跑（`go test -list` 行替换为 `:`、`test-names.txt` 置空）：`VER=3.5.38 → rc=1（missing-38.txt 24 行）`，`VER=3.5.39 → rc=1（missing-38.txt 24 行，在 38 断言处 exit 1）` → finding ⑤ 关闭成立。
- `NAMED_RE` 生成式实跑：55 个唯一名、54 个 `|`、长度 1862，4 个既有测试名均在 `v3.5.37` 存在（`privateauth_test.go:355`、`crossrun_test.go:9`、`p0_test.go:40`、`g3_fix_test.go:243`）。
- `pipefail` 作用域实跑：父壳未设时 `{ set -o pipefail; exit 1; } 2>&1 | tee …` 的管道 RC=0；父壳先设时 RC=1（见 P2-3）。
- 全文扫描：`R0\.[0-9]`（16 处，无错位轮次）；`十项`（仅 L602）；`git status`（8 处，均为 `-- . ':(exclude)docs/evidence'` 或 G8 docs-only 提交后的全量断言）；`g1/count20.cmd.txt` 落点（L602/L668/L672/L712/L747）。
- 提交表与阶段对齐抽查：§4.1 C1/C2/C3/C4/C5 ↔ §8.1 一致，§4.4 D1–D8 ↔ §8.2 一致；§6.3 的 C4/D7 编号与表一致；§0.5 计数 24/27/51、benchmark 23/25 与 §5、§6.7 一致。

## 四、已核实 / NOT_VERIFIED

**已核实**：R0.8 commit 7bb931a 与 sha256、工作树干净；R0.7→R0.8 全量 diff（仅版本名/冻结记录名/§5.7 块/§6.2/§6.5/§8.2/§11，无门槛放宽）；第五轮 6 条 finding 逐条落点与关闭状态（6/6 已关闭）；§5.7 抽取块在 scratch 的计数与退出码两分支实跑；`NAMED_RE` 生成式输出成员数；4 个既有测试在 v3.5.37 的存在性；`pipefail` 在 `{ } | tee` 下的传播行为；全文 `R0.x`/`十项`/`git status`/`count20.cmd.txt` 扫描；第五轮两线报告的声明计数与去重计数（1 P1 + 5 P2）。

**NOT_VERIFIED**：`"$GO" test -list '^Test' ./...` 的真实输出（51 个新增具名测试尚未实现，3.5.37 树无对应函数）；§5.7/G4-06/G4-07 在真实 3.5.38/3.5.39 候选树上的端到端跑通；G0 单轮 `ELAPSED` 与 `T = ceil5(20×ELAPSED+600)` 不等式；`scripts/check-version.sh --ref-type branch` 的 flag 生效性（沿用既有轮次结论，本轮未执行）；G0 基线门禁与 `TMPDIR=/tmp` 实测；3.5.38 候选 commit 与 `v3.5.38-cand` 回滚点（尚不存在）；远端引用、生产容器/DB/配置（只读范围外）。
