# R0.3 独立审核（线 B，只读）—「只紧不松、不失原义」与「不允许性能退化」

- 审核对象：`/opt/data/cache/scratch/ml-3.5.36/repo/docs/3.5.37-unattended-delivery-taskbook-R0.3.md`（SHA-256 `a332917c1d30f15fa9f24fb3ac02b1b421e2999175421bb2c977c9a1677fae2d`，636 行，未跟踪草稿）
- 对照基线：`/opt/data/cache/scratch/ml-3.5.36/3.5.37-work/taskbook/taskbook-R0.2.md` == `docs/3.5.37-unattended-delivery-taskbook.md`（SHA-256 `0e270edcbe44de88eba4d859a1b29f6ce46fc2501dcbe0bc55fec7e351e19874`）
- 全文 diff 仅 2 处：头部状态/修订依据（R0.3 `:1-4`）与 §8.2 增补条款（R0.3 `:381-387`）；其余 T01–T24、门槛数值、A/A 口径、诊断预算、TTFB、§8.4、§12 均未变。
- 审核方式：只读比对 + 实测 SHA / git diff / G6 最终证据；未改仓库。

## 结论：CHANGES_REQUIRED

①/③/④/⑤ 实质成立；② 与所有者追加硬约束「不允许性能退化」存在可被解释为「容忍/放行真实性能退化」的措辞与非机械判据，须收紧后方可放行。重跑机制本身（整轮 9×7、前置缺一不可、任一触发即 FAIL）符合「只紧不松」框架，问题集中在**重跑前的因果免责断言**与**四项前置中 1、4 项的机械性不足**。

---

## 逐项核验（带证据行号）

### ① 问题范围是否严格限定为「仅单项触发数值门槛」— PASS
- R0.3 `:381`：「正式对照 9 项中若仅单项触发数值门槛」——限定 9 项内「仅单项」且限定触发类型为「数值门槛」（R0.3 `:379` 定义为 ns/op P50 相对差 ≤5%、B/op 中位差 ≤1%、allocs/op 中位相同；数值门槛与检验取或触发即 FAIL）。
- R0.3 `:384`（前置 3）进一步要求「该项正式对照三指标单侧 MW + Holm α=0.05 均不显著（Holm p > 0.05），且 B/op、allocs/op 均满足数值门槛」，故唯一可能触发的数值门槛只剩该项 ns/op P50 >5%，多项触发或任一统计显著退化均被排除。
- R0.3 `:387`：「仅按上款四项前置证据机械成立的 `NOISE_ATTRIBUTED` 项走受控整轮重跑，不得扩大适用」。
- R0.3 `:378` 三类门（A/A 噪声门、正式 9 项、诊断 3 项绝对预算）任一 FAIL/INCONCLUSIVE 不得互相覆盖，未被增补条款改动。

### ② 四项前置是否缺一不可且均为可机械判定的客观证据 — CHANGES_REQUIRED
- 合取强制性成立：R0.3 `:381`「且**同时**满足以下全部四项前置证据」；`:387`「不得扩大适用」。
- 前置 2（`:383`）、前置 3（`:384`）为完整可机械判定（阈值与 MW/Holm 口径明确）。
- **缺陷 B-1（前置 1，`:382` 范围与断言不匹配）**：机械命令仅 `git diff <baseline>..<candidate> -- <该 benchmark 所在包的生产代码目录>` 为 0 行，但括号断言「被测生产代码两版逐字节相同；测试/fixture 亦无改动」。命令未覆盖测试/fixture 文件，也未覆盖该 benchmark 传递依赖的其他生产包（本例 `BenchmarkAddSourceHostG6` 位于 `internal/store/g6_bench_test.go:12`，`git diff fb25614..6c5a497 -- internal/store/` 实测 0 行与 R0.3 `:4` 一致，但 `fb25614..6c5a497` 在 `internal/cache/gc.go`、`internal/gateway/*` 有 9824 行新增）。因此「测试/fixture 亦无改动」「被测生产代码两版逐字节相同」不是该命令能机械证明的命题；共享 fixture SHA 绑定仅在 §8.1 `:373` 另处规定，未接入四项前置。真实退化若来自传递依赖仍可通过前置 1。
- **缺陷 B-2（前置 4，`:385` 非机械判据）**：「原始 14 样本显示离群尖峰（单项超出两版共同带宽）」中「离群尖峰」「两版共同带宽」在全文（含 `:4`、`:373`、`:377-387`）均无数值定义或计算式。后半句（逐轮原始样本、时间戳、`df` 峰值、`taskset`/`GOMAXPROCS`/`GOGC`/`TMPDIR` 环境逐字对照）是可归档的客观材料，但「是否离群」本身仍需人为判读，且归因记录由实施方自述、无独立机械复算要求。与 `:381`「仅适用于可机械证明的环境噪声」及所有者「不允许主观归因」冲突。
- 实测证据背景：`docs/evidence/3.5.37/g6/final/formal/BenchmarkAddSourceHostG6.jsonl` 14 样本中基线 R3 = 1011358 ns/op 也高于其余基线样本（904025–963076），候选 R1/R2/R4 = 1079027/1069343/1641624 ns/op；是否存在「两版共同带宽」及如何复核取决于 band 定义，正说明需量化。

### ③ 重跑是否强制整轮 9 项 × 7 轮、同脚本同环境、不补单场景不删项不加容忍、仅一次 — PASS
- R0.3 `:381`：「允许**整轮重跑一次**（完整 9 项 × 7 轮交错、奇偶轮换序、同一脚本与同一环境设定，不补单场景、不删不利项、不加容忍）」。
- R0.3 `:386`：「不得再重跑、不得改口径转 PASS」。
- R0.3 `:379` 原命令口径（`-test.cpu=1 -test.benchtime=1s -test.benchmem -test.count=1`、`P50/P95` 7 样本线性插值）未变；`:380` 9 项清单与 3 项诊断绝对预算未变。
- 措辞建议（非阻断）：`:381`「同一环境设定」宜与 `:373` 冻结回显、`:385` 环境逐字对照绑定为「同一环境且逐字核验一致」。

### ④ 重跑判定是否仍可能维持 FAIL、旧轮证据不覆盖 — PASS
- R0.3 `:386`：「若重跑仍触发任一门槛或任一检验显著 → 维持 `FAIL`，不得再重跑、不得改口径转 PASS」；「重跑原始样本与归因报告归档 `g6/noise-attribution/` 与 `g6/final-rerun/`，旧轮证据原样保留不覆盖」。
- 与 R0.3 `:285`「证据已存在即拒绝覆盖，失败重跑换新 ID/路径」一致。
- `:386` 前半「若重跑中该项回到 5% 数值门槛内且 9 项全部满足原门槛与检验 → G6 正式对照判 `PASS`」明确以 9 项全部原门槛与检验为条件，且结论仅限定「G6 正式对照」，不替代 A/A、诊断、TTFB、§8.4 等价性判定（`:378`、`:387`）。

### ⑤ R0.2 字节是否原样保留、任务书 SHA 冻结记录是否需要同步更新 — PASS（附落位纪律）
- 实测：`docs/3.5.37-unattended-delivery-taskbook.md` SHA-256 `0e270edcbe44de88eba4d859a1b29f6ce46fc2501dcbe0bc55fec7e351e19874`、git blob `68347119cf587f0b0982fec28cc41302839c85db`，与 R0.3 `:3`、`docs/evidence/3.5.37/g1/PLAN-FREEZE.txt:3-4`、`:16`、以及 `g4/rollback.log:3,9`、`g5/g5-summary.md:3`、`g6/PLAN-G6-FREEZE.txt:5-6`、`g6/final/PLAN-G6-FREEZE-final.txt:5-6`、`g6/final/summary.json:2` 等 16 处记录一致；`git status` 显示规范路径未修改，R0.3 为独立未跟踪新文件。R0.2 字节原样保留。
- `PLAN-FREEZE.txt:16`：「本任务书字节自此不变；任何实质变更另起 R0.3，不覆盖；正式门禁绑定本 SHA 与最终候选 SHA」。故**当前阶段不需要、也不应同步改写既有 R0.2 SHA 冻结记录**。
- 但 R0.3 `:3` 自称「取代 R0.2」，而当前所有 G6 证据仍绑定 R0.2 SHA（`g6/final/PLAN-G6-FREEZE-final.txt:49`「any FAIL/INCONCLUSIVE stays FAIL/INCONCLUSIVE; no redefinition, no benchmark deletion, no post-hoc tolerance」）。**在按 R0.3 执行任何整轮重跑之前**，须新增 `g1/PLAN-FREEZE-R03.txt` 绑定 R0.3 SHA `a332917c...`，并交叉索引全部 16 处 R0.2 SHA 记录（明确历史证据属 R0.2、重跑证据属 R0.3）；不得覆盖 R0.2 文件。同时 R0.3 `:18-19` 仍为 `PENDING_FREEZE`、`:636` 仍写「（合并稿 R0.2 完…）」，落位时须同步修正。

---

## 所有者追加硬约束专项：「不允许性能退化」

**肯定面**：R0.3 未改动 9 项原数值门槛与 MW/Holm 检验（`:379`、`:380`）；重跑后「9 项全部满足原门槛与检验」才可能 PASS（`:386`）；四项前置缺一不可（`:381`）；重跑仍触发任一门槛或检验显著必然 FAIL（`:386`）。

**构成「可解释为允许退化」的措辞/缺口（结论 CHANGES_REQUIRED 的依据）**：
1. R0.3 `:381`「则该项标 `NOISE_ATTRIBUTED`（**不是 FAIL、不是产品回归**）」——在原轮已实测 ns/op P50 超 5% 数值门槛（R0.2 口径下即 FAIL，见 `g6/final/PERFORMANCE.md:31,42` 与 `stage-evidence/g6/final-summary.md:14,23`）之后、**整轮重跑之前**，仅凭四项前置就作出「不是产品回归」的因果免责断言。结合缺口 2/3，这是一条可被用来把真实 >5% 退化改判为「非回归」并洗白原 FAIL 的措辞；直接违背「不允许性能退化 / 不允许主观归因」。
2. R0.3 `:382` 前置 1 仅核本包生产目录 0 行，却声称「测试/fixture 亦无改动、被测生产代码两版逐字节相同」——传递依赖中的真实退化仍可满足前置 1。
3. R0.3 `:385` 前置 4「离群尖峰（单项超出两版共同带宽）」无量化阈值——高方差的真实退化可被主观判读为「尖峰」。
4. R0.3 `:4` 修订依据中的「判为宿主噪声离群而非产品回归」同属先于重跑的因果断言，会被援引为放行依据。

### 具体改法（均为收紧，不新增豁免、不改门槛数值）
1. `:381` 删去「（不是 FAIL、不是产品回归）」，改为：「（原 `FAIL` 记录原样保留、不撤销不改写；`NOISE_ATTRIBUTED` 仅为进入一次受控整轮重跑的程序状态，重跑前不得断言非产品回归；该项最终是否放行仅以重跑结果判定）」。同步将 `:4`「判为宿主噪声离群而非产品回归」改为「满足 R0.3 四项机械前置，进入一次受控整轮重跑」。
2. `:382` 将机械判据收紧为全生产代码树：`git diff <baseline>..<candidate> -- '*.go' ':!*_test.go'` 为 0 行（即两版**所有**生产 Go 源码逐字节相同；或枚举该 benchmark 全部传递依赖生产包均为 0 行），并追加测试/fixture 与 §8.1 `:373` 冻结 SHA 的 `sha256sum`/`cmp` 逐字节一致断言；任一非零即前置不成立、维持 FAIL。
3. `:385` 给「离群尖峰」一个量化机械谓词，例如：「候选至少 1 个 ns/op 样本 > 两版其余 13 样本最大值 × 1.2」，且「剔除离群样本后候选与基线 ns/op P50 相对差 ≤5%」；同时保留逐轮 14 原始样本、时间戳、`df` 峰值、`taskset`/`GOMAXPROCS`/`GOGC`/`TMPDIR` 逐字对照，并要求由未参与实施的独立复核人按该谓词机械复算签字归档 `g6/noise-attribution/`，禁止自述归因。
4. `:386` 明确追加：「不允许性能退化：重跑后 9 项任一 ns/op P50 相对差 >5%、B/op 中位差 >1%、allocs/op 中位不等，或三指标任一单侧 MW+Holm 检验显著，均必然维持 `FAIL`，不得再次标 `NOISE_ATTRIBUTED`、不得加容忍或豁免；且 A/A 噪声门、诊断 3 项绝对预算、§8.3 TTFB、§8.4 等价性任一 FAIL/INCONCLUSIVE 时 G6 整体仍为 FAIL/INCONCLUSIVE，`:386` 的 `PASS` 仅指 G6 正式对照子项」。
5. 落位纪律（对应⑤）：不覆盖 `docs/3.5.37-unattended-delivery-taskbook.md`（`PLAN-FREEZE.txt:16`）；执行 R0.3 重跑前新增 `g1/PLAN-FREEZE-R03.txt` 绑定 `a332917c...` 并交叉索引既有 16 处 R0.2 SHA 记录，修正 `:18-19` 与 `:636`。

---

### 核验命令留痕（只读）
- `diff -u 3.5.37-work/taskbook/taskbook-R0.2.md repo/docs/3.5.37-unattended-delivery-taskbook-R0.3.md` → 仅 2 段变更（头部 `:1-7`、§8.2 `:378-387`）。
- `sha256sum docs/3.5.37-unattended-delivery-taskbook.md` → `0e270edc…19874`；`git hash-object` → `68347119…85db`；`cmp` 与 work/taskbook/taskbook-R0.2.md 完全相同。
- `git diff --stat fb25614..6c5a497 | tail` → 49 files, 9824 insertions；`git diff fb25614..6c5a497 -- internal/store/ | wc -l` → 0；`grep -rn "func BenchmarkAddSourceHostG6"` → `internal/store/g6_bench_test.go:12`。
