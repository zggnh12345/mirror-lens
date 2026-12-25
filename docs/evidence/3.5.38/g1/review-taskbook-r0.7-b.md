# 第五轮独立复审（线 B）— 任务书 R0.7

VERDICT=CHANGES_REQUIRED

P0: 0 项 / P1: 1 项 / P2: 3 项

审核对象：`docs/3.5.38-3.5.39-unattended-delivery-taskbook-R0.7.md`
- commit `950dc01`（`git log --oneline -1` 实测），sha256 `2edf77f878f875e9d88b93a1474ec51e863d879909e2e756ead9f3c699ad62d1`（本机 `sha256sum` 实测，与派发口径一致），978 行。
- 复审时工作树：`git status --porcelain` 空（只读核验）。未读取本轮另一条复审线的报告（`g1/` 下最新为 `review-taskbook-r0.6-a.md` / `-b.md`，无 r0.7 文件）。

---

## 一、第四轮 finding 关闭情况（逐条，带 R0.7 行号）

1. **[已关闭]** ①（§6.2 轮次引用）→ 见下方 P2-1，**未关闭**。
2. **[已关闭]** ②（§6.3 提交编号 C3/D6 应为 C4/D7）— L676 `版本常量更新单独提交（C4）`、L683 `如删须在 C4/D7 明列`、L693 `版本常量更新（D7）`；与 §4.1 L418 `P4 = C4`、§8.1 L849 `C4 = 版本常量 + 版本身份断言与脚本对齐`、§4.4 L458 `P6 = D7`、§8.2 L866 `D7 = 版本常量…` 一致。全文 `C3`/`D6` 仅剩 L417/L457/L848/L865（benchmark 提交，正确归属），§6.3 内零残留。
3. **[已关闭]** ③（G0/G8 脏树判据与写证据冲突）— 判据统一为 `git status --porcelain -- . ':(exclude)docs/evidence'`：§0.2 L36、G0 PASS L598、§6.5 全局条款 L706、G8 第 2 项 L806；G8 第 4 项 L808 在 docs-only 提交后才断言全量 `git status --short` 空，与 G8 判据 L606「docs-only 提交后 `git status --short` 空」一致，顺序不再自相矛盾。
4. **[已关闭]** ④（G4-06 未写 NAMED_RE/T 载入 shell）— 新增 L708「G4-06 载入约定」：`g1/count20.cmd.txt` 冻结两行 `NAMED_RE='^(Test...|...)$'` 与 `T=<整数秒>`，G4 复制到 `$EVD/count20.cmd.txt` 后 `source "$EVD/count20.cmd.txt"`；L735 G4-06 命令块已含 `source "$EVD/count20.cmd.txt"` 并以 `-timeout "${T}s"` 引用 `T`（单引号赋值可被 `source` 正确还原）。
5. **[部分关闭 → 见 P2-4]** ⑤（G4-07 `named-tests.log` 无命令产出）— L736 已写「整段 `2>&1 | tee "$EVD/named-tests.log"`」，证据名有了落点；但整段脚本内含 `|| { echo …; exit 1; }`，管道后退出码被 `tee` 吞掉且未给 `set -o pipefail` 或 `{ …; }` 包法，属"有产出、无失败传播"，另见 P1-1。
6. **[未关闭]** ⑥（NAMED_RE 构造与既有相关测试集合仅文字描述）— L708 已列出 4 个既有测试名（本机核实全部存在：`internal/gateway/privateauth_test.go:355` `TestPrivateAuthWrongPasswordNegativeCache`、`internal/metrics/crossrun_test.go:9` `TestCrossRunClosedLabels`、`internal/scheduler/g3_fix_test.go:243` `TestStaleEventLedgerBounded`、`internal/metrics/p0_test.go:40` `TestSourceCandidatesHistogram`，均以 `git grep -n 'func <name>' v3.5.37` 实测），但 `NAMED_RE` 的拼接仍只有文字规则（"由本版 §5.7 named-XX.tsv 的测试名去重拼接"），没有可执行命令；且"本版"在 3.5.39 读作 `named-39.tsv`（27 项），会漏掉 §5.7 L582 要求保留断言、G4-07 也要求仍存在的 3.5.38 24 项。见 P2-2。

---

## 二、本轮发现

- **[P1] L571-586（§5.7 抽取命令末行）、L736（G4-07 判据）— 3.5.38 分支的抽取脚本在差集非空时仍退出 0（假绿）** — §5.7 块第 582 行是 `comm -23 … > missing-38.txt; test ! -s "$EVD/missing-38.txt"`，其后紧跟 `if [ "$VER" = "3.5.39" ]; then … fi`；bash 中条件为假的 `if` 返回 0，于是脚本**末条命令恒为 0**，`missing-38.txt` 非空时 RC 仍为 0。本机实测（scratch `/opt/data/cache/scratch/r07b`，把 L571-585 原样抽出、仅将 `"$GO" test -list` 行替换为空输出以模拟"候选树尚无任何具名测试"）：`VER=3.5.38` → `missing-38.txt` 24 行、`rc38=0`；`VER=3.5.39` → `missing-38.txt` 24 行 + `missing-39.txt` 27 行、`rc39=1`（因为失败断言在 `if` 内部）。即 3.5.38 树的 G4-07 是"零具名测试也 PASS"的机械假绿，正好命中 §5.7 L588 自己写的"空集不得 PASS"。修法（任选其一，落进 §5.7 块本身而非旁注）：把 `test ! -s "$EVD/missing-38.txt"` 移到 `if … fi` 之后并 `|| { echo "FAIL missing-38"; exit 1; }`；或整块以 `set -e` 开头。同时 L736 的 `2>&1 | tee` 必须写成 `{ … §5.7 整块 …; } 2>&1 | tee "$EVD/named-tests.log"` 并前置 `set -o pipefail`（否则 `exit 1` 只退出管道子壳，`tee` 返回 0，G4-07 的 RC 判据同样失效）。
- **[P2] L666（§6.2）— 「逐条对应 R0.5 双审的 P0/P1/P2 finding」轮次再次错位，应为 R0.6** — 与第四轮 finding ① 同一类缺陷：R0.6 的对应关系由 R0.4 改成 R0.5，但 R0.7 的上一轮是 R0.6（本机 `git log --oneline -1` = `950dc01 docs: 任务书 R0.7（关闭 R0.6 四轮 P2 遗留）+ r0.6 双审报告`，L955 也自述「R0.6 四轮双审」）。按字面本轮复核会去对照第三轮（R0.5）的 finding 清单，与派发口径（R0.6 六条 P2）不符。修法：`R0.5` → `R0.6`。建议同时在 §10 自检清单加一条"轮次引用 = 当前版本号 − 1"，避免每版递增时复发。
- **[P2] L708（§6.5 G4-06 载入约定）— NAMED_RE 仍无机械拼接命令，且 3.5.39 的取值集合歧义** — 现文只有"由本版 §5.7 `named-XX.tsv` 的测试名去重拼接，并至少包含 4 个既有测试"，两处未闭合：①无命令 → G1 冻结的 `NAMED_RE` 无法复核与 §5.7 输出同源；②"本版"在 3.5.39 取 `named-39.tsv` = 27 项，而 §5.7 L582、G4-07 L736 都要求 3.5.38 的 24 项在 3.5.39 树中仍存在并应受 `-count=20` 覆盖（§0.5 L89 也写「另保留 3.5.38 的 24 项存在性断言」）。修法：把生成式写死，如 `NAMES=$( { cut -f2 "$EVD/named-38.tsv"; [ "$VER" = 3.5.39 ] && cut -f2 "$EVD/named-39.tsv"; } | sort -u )`，`NAMED_RE="^($(printf '%s\n' "$NAMES" | paste -sd'|' -)|TestPrivateAuthWrongPasswordNegativeCache|TestCrossRunClosedLabels|TestStaleEventLedgerBounded|TestSourceCandidatesHistogram)$"`，并断言 `grep -c '|' ` 计数 = 24（3.5.38）/ 51（3.5.39）。
- **[P2] L720-726（§6.5 公共前置）— 参数表里的变量没有任何赋值语句，G4-01..G4-12 全部直接引用** — 公共前置只 `export PATH/TMPDIR/GOTOOLCHAIN/GOFLAGS` 并设 `GO`/`GOFMT`，未设 `VER`/`OLDVER`/`BASE`/`EVD`/`IMAGE_TAG`（这三者只以 Markdown 表格 L712-718 给出，§5.7 L572 另设了一份 `VER`/`EVD` 但与 §6.5 前置不共享）。按字面复制前置再跑 G4-01（`$EVD/gofmt.log`）时 `$EVD` 为空 → 日志写向 `/gofmt.log`、`grep`/`git diff $BASE..HEAD` 用空变量 → G4-01 仍可能 RC=0 而证据缺失，G4-11 变成 `git diff ..HEAD` 报错或空 diff 假绿。修法：在前置块补两行赋值（`VER=3.5.38; OLDVER=3.5.37; BASE=v3.5.37; EVD=docs/evidence/$VER/g4; IMAGE_TAG=mirror-lens:$VER-cand` 按版本各写一行，或 `source` 一份 `g1/params-$VER.sh`），并在 G4 行前加 `test -n "$EVD" && test -n "$BASE"` 断言。

---

## 三、本机实跑与回源（只读）

- `sha256sum docs/…R0.7.md` = `2edf77f878f875e9d88b93a1474ec51e863d879909e2e756ead9f3c699ad62d1`；`git log --oneline -1` = `950dc01`；`git status --porcelain` 空。
- §5.7 抽取块在 scratch 逐字复制实跑（`TASK` 指向同一 R0.7 文件，`EVD` 落在 scratch）：`named-38.tsv` 24 行、`named-39.tsv` 27 行、`n38=24 n39=27`、合计 51 → 计数断言两分支均通过；`VER=3.5.38` 只产出 `missing-38.txt`，`VER=3.5.39` 产出 `missing-38.txt` + `missing-39.txt`（与 §5.7 L581-585 的注释一致）。退出码差异见 P1。
- 提交表一致性：§4.1 L414-420 ↔ §8.1 L846-850（C1↔P1、C2↔P2、C3↔G6 前置、C4↔P4、C5↔G7/G8，P0/P3 明文不产生提交、L852 说明）；§4.4 L451-460 ↔ §8.2 L860-867（D1↔P1…D5↔P5、D6↔G6 前置、D7↔P6、D8↔G7/G8，L869 说明）。无错位；§6.3 三处编号与表一致（finding ② 关闭）。
- §0.5 L89 具名数 24/27/51、L91 benchmark 22+1=23 / 23+2=25，与 §5.1-5.6 行数（T38-01..24、T39-01..27）及 §6.7 L768-769 一致。
- 既有相关测试 4 个在 `v3.5.37` 均存在（file:line 见上文第 6 条）。
- `g1/` 目录现状：`review-taskbook-r0.3-a/b`、`r0.4-a/b`、`r0.5-a`（无 b）、`r0.6-a/b`；L955 已改为「R0.6 四轮双审 A PASS / B 仅余 P2」，不再声称 R0.5 双报告。

## 四、已核实 / NOT_VERIFIED

**已核实**：R0.7 commit 与 sha256、工作树干净；第四轮 6 条 finding 的逐条关闭状态（4 条已关闭、1 条部分关闭、1 条未关闭）；§5.7 抽取命令两分支的行数与退出码行为（scratch 实跑）；§4/§6.3/§8 提交表三点对齐；4 个既有测试名在基线存在；G0/G4/G8 脏树判据统一；§0.5 计数与 §5 矩阵行数一致。

**NOT_VERIFIED**：§5.7 中 `"$GO" test -list '^Test' ./...` 的实跑输出（51 个新增具名测试尚未实现，3.5.37 树无对应函数，无法比对）；§5.7/G4-06/G4-07 在真实 3.5.38 / 3.5.39 候选树上的端到端跑通；`scripts/check-version.sh --ref-type branch` 的 flag 生效性（本轮未执行，沿用既有轮次结论）；G0 基线门禁与 `TMPDIR=/tmp` 实测（未进入 G0）。
