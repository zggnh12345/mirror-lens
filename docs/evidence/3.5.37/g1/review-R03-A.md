# R0.3 独立线 A 只读审核（§8.2 噪声归因与整轮重跑条款）

- 审核对象：`/opt/data/cache/scratch/ml-3.5.36/repo/docs/3.5.37-unattended-delivery-taskbook-R0.3.md`（636 行，94128 字节，SHA-256 `a332917c1d30f15fa9f24fb3ac02b1b421e2999175421bb2c977c9a1677fae2d`）；对照冻结版 `docs/3.5.37-unattended-delivery-taskbook.md`（630 行，92098 字节，SHA-256 `0e270edcbe44de88eba4d859a1b29f6ce46fc2501dcbe0bc55fec7e351e19874`，与 R0.3:3 自述一致，字节未动）。
- 方法：只读；`diff -u` / `git diff --no-index` 逐行核对、Python `difflib.SequenceMatcher` 定界、回源实测 `git diff fb25614..6c5a497 -- internal/store/`，对 G6 final 原始 `.jsonl`、`summary.json`、`aa-noise-gate.txt`、`PLAN-G6-FREEZE-final.txt`、`PERFORMANCE.md` 逐项机械复核并复算 P50/MW/Holm/离群判断。未改仓库（审核前后 `git status --short` 均为同样的 4 条 `??`，无 `M`/`A`/`D`）。
- 额外硬约束核对：所有者「不允许性能退化」。

## 结论：PASS

① R0.2→R0.3 全量差异仅 3 处 hunk，除标题/状态行/修订依据与 §8.2 增补条款外其余 629 行逐字节一致；② 条款四项前置缺一不可、门控不放松、整轮重跑仅一次、重跑仍 FAIL 必然维持 FAIL，字面上不构成对真实性能退化的容忍或放行；③ G6 final 原始证据对 `BenchmarkAddSourceHostG6` 的四项前置全部机械成立（前置 4 所需的汇总归因档案尚待按 R0.3:386 归档）。现行 G6 总判定仍为 `FAIL`，R0.3 只授权一次受控整轮重跑，不追溯翻绿。

---

## 1. 逐行差异核对（`diff -u` 全文 3 处 hunk）

`diff -u docs/3.5.37-unattended-delivery-taskbook.md docs/3.5.37-unattended-delivery-taskbook-R0.3.md` + `SequenceMatcher(autojunk=False)` 定界结果：

| hunk | R0.2 行 | R0.3 行 | 内容 | 性质 |
| --- | --- | --- | --- | --- |
| 1 | `:1` | `:1` | 标题 `送审稿 R0.2 / G1 修订线` → `R0.3 修订稿 / G6 噪声归因条款` | 状态行 |
| 2 | `:3-4` | `:3-4` | 状态行改为 R0.3 并声明 R0.2 原样保留（SHA `0e270edc…`）、仅按所有者裁决增补 §8.2；新增修订依据行（G6 `+5.885%`、`internal/store/` 0 行、A/A `+0.018%`、B/op `+0.0058%`、allocs 457/457、Holm p=1.0000、R1/R2/R4 1.07–1.64ms 尖峰） | 状态行/修订依据 |
| 3 | `:381` | `:381-387` | §8.2 新增「环境噪声离群单项归因与整轮重跑」条款（`:381-386`）+ 改写 §8.2 尾判定句追加受控重跑入口（`:387`） | §8.2 增补条款 |

其余行逐字节一致（R0.2 `:2,5-380,382-630` ↔ R0.3 `:2,5-380,388-636`，共 629 行，0 处差异）。受保护区域逐项确认未改：

- T01–T24 具名表：R0.2 `:318-341` ↔ R0.3 `:318-341`（24 行具名项、编号与断言未动）；§7.4 基础场景具名覆盖 `:357-365` 未动。
- G4 全量门禁命令矩阵：R0.3 `:283-305` 未动；§4 阶段门禁总览 `:230-247` 未动（G6 门 `:240` 仍为「§8 A/A 门通过 + 配对 + 显著性 + 数值门槛全过」）。
- G5 判据：R0.3 `:306-368` 未动（含 §7.3 统一资源阈值表 `:347-355`）。
- G6 判据：R0.3 `:369-380`（§8.1/§8.2 基线、A/A 门、正式对照 9 项、诊断 3 项与绝对预算、原尾判定句）与 `:388-411`（§8.3 TTFB 三指标、§8.4 等价性八项）未动；仅 `:381-387` 增补。
- G7 / G8 判据：R0.3 `:412-433`、`:434-449` 未动；§13 最终交付条件 `:487` 起未动。
- §12 授权边界：R0.3 `:471-486` ↔ R0.2 `:465-480` 逐字节一致，无任何 push/tag/Release/部署/生产 DB 边界改动。

## 2. 条款设计核对（含「不允许性能退化」硬约束）

按 R0.3 `:381-387` 逐句核对：

| 核对项 | 条款原文锚点 | 判定 |
| --- | --- | --- |
| 仅适用于「单项触发数值门槛」 | `:381`「正式对照 9 项中若仅单项触发数值门槛」；`:384` 明确该项 ns/op 数值门槛是触发项 | 满足；未放宽统计显著或其他项门槛 |
| 四项前置缺一不可、全部机械可判 | `:381`「且**同时**满足以下全部四项前置证据」；`:382` `git diff` 0 行（机械）；`:383` A/A 门 PASS 含 4 项数值/检验（机械）；`:384` 正式对照三指标 Holm p>0.05 且 B/op、allocs 数值门槛（机械）；`:385` 14 样本离群尖峰 + 逐轮原始样本/时间戳/`df` 峰值/环境逐字对照（字段可机械核验，见 §3 前置 4 注记）；`:387`「不得扩大适用」 | 满足（前置 4 的「两版共同带宽」未给数字公式，属证据性可判，非放宽门槛；建议归档时写明带宽定义） |
| 整轮重跑仅一次且不得补单场景/删项/加容忍 | `:381`「允许**整轮重跑一次**（完整 9 项 × 7 轮交错、奇偶轮换序、同一脚本与同一环境设定，不补单场景、不删不利项、不加容忍）」；`:377` A/A 重跑亦限「仅一次重跑」 | 满足 |
| 重跑后 9 项原门槛与检验仍全部严格执行 | `:386`「若重跑中该项回到 5% 数值门槛内且 9 项全部满足原门槛与检验 → G6 正式对照判 `PASS`」；`:379` 三指标与数值门槛「取或触发即 FAIL」未改；`:378` 三件套「任一 FAIL/INCONCLUSIVE 按 §8.2 尾判定，不得以其一 PASS 覆盖其一」未改；`:240` 阶段门未改 | 满足；`PASS` 仅限正式对照，不覆盖 A/A、诊断、TTFB、等价性 |
| 重跑仍 FAIL → 维持 FAIL、不得再重跑 | `:386`「若重跑仍触发任一门槛或任一检验显著 → 维持 `FAIL`，不得再重跑、不得改口径转 PASS」；`:387`「任何 FAIL/INCONCLUSIVE 不得改口径、删不利 benchmark 或事后加容忍转 PASS」 | 满足 |
| 旧证据不覆盖、归档可追溯 | `:386`「重跑原始样本与归因报告归档 `g6/noise-attribution/` 与 `g6/final-rerun/`，旧轮证据原样保留不覆盖」 | 满足 |

**所有者硬约束「不允许性能退化」字面核对：PASS。** 全文检索 `NOISE_ATTRIBUTED`、容忍、门槛、FAIL 后，R0.3 未降低任何数值门槛、未删任何 benchmark、未豁免任何统计检验，也未新增「允许退化」语句。对 `:381`「（不是 FAIL、不是产品回归）」的严格判读：该括号是**噪声归因状态标记**，不是最终放行——其成立以四项前置（尤其 `:382` 被测包生产代码 0 行、逐字节相同 → 无产品回归）为前提，最终判定唯一由 `:386` 的整轮重跑给出，且 `:386` 用「维持 FAIL」承接原轮 FAIL、说明原轮 FAIL 记录未被抹除；`:387` 再次禁止扩大适用。故不构成对真实性能退化的容忍或放行。

非阻塞措辞建议（不影响本次 PASS）：为避免「不是 FAIL」被孤立误读为免除原轮数值门槛 FAIL，可将 R0.3 `:381` 括号改为「（原轮数值门槛 FAIL 记录保留，仅作噪声归因标记，不豁免原 FAIL；最终以整轮重跑判定为准；非产品回归）」，与 `:386`「维持 FAIL」语义完全闭合。

## 3. G6 final 原始证据逐项机械核验（`BenchmarkAddSourceHostG6`）

基准根：`docs/evidence/3.5.37/g6/final/`；锁基线 `fb25614fcc21b2d0c8a5a06c8cbe3cf1e2bd8f9f`、候选 `6c5a4974d35e333538f281367924ca8b57c11106`（`PLAN-G6-FREEZE-final.txt:9-10`、`PERFORMANCE.md:4`、`summary.json` `baseline`/`candidate`）。该 benchmark 定义在 `internal/store/g6_bench_test.go:12`，仅调用本包 `Open`/`AddSource`/`AddSourceHost`（`:13-26`）。

### 前置 1：`git diff <baseline>..<candidate> -- internal/store/` 为 0 行 — 成立
- 实跑 `git diff fb25614..6c5a497 -- internal/store/` → 空输出，`wc -l` = **0**，退出码 0；`git diff --stat fb25614..6c5a497` 的 49 个文件中无 `internal/store/` 任一项（含测试/fixture `internal/store/g6_bench_test.go`）。满足 R0.3 `:382`「被测生产代码两版逐字节相同；测试/fixture 亦无改动」。

### 前置 2：候选侧同字节双副本 A/A 噪声门 PASS — 成立
- `aa-noise-gate.txt:2-3`：两副本 `cand-a-*.test`/`cand-b-*.test` sha256 相等且 `cmp` 逐字节一致；`:5` 判据 ns/op 双侧精确 MW + Holm α=0.05、P50 ≤5%、B/op ≤1%、allocs 中位相同；`:7` FORMAL-9 A/A 9/9 PASS。
- `aa-noise-gate.txt:9`：`BenchmarkAddSourceHostG6` Holm p **1.0000**（`False` 不显著）、P50 a/b `915673.0/915505.0` 相对差 **+0.018%**（≤5%）、B `17210.0/17209.0` **+0.0058%**（≤1%）、allocs **457/457** 相同、`PASS True`。
- `summary.json` `aa.rows[0]` 复算一致：`ns_p50_rel_diff=0.0001835053`、`ns_holm_p=1.0`、`ns_significant=false`、`B_median_rel_diff=5.8109e-05`、`allocs_median=457.0/457.0`、`pass=true`；原始 14 样本见 `aa/BenchmarkAddSourceHostG6.jsonl:1-14`。

### 前置 3：正式对照三指标 Holm 均不显著，且 B/op、allocs 均满足数值门槛 — 成立
- `summary.json` `formal.rows[BenchmarkAddSourceHostG6]` 与 `PERFORMANCE.md:31,42`：
  - ns/op P50 `965669.0 / 912002.0` = **+5.8845%**（`PERFORMANCE.md:31` 记 +5.885%，>5% → 正是「仅单项触发数值门槛」，`ns_gate_ok=false`）；单侧 MW 原始 p=0.0486597 → **Holm all27 p=1.0000**（不显著）。
  - B/op 中位 `17210.0 / 17209.0` = **+0.0058%**（≤1%，`B_gate_ok=true`）；单侧 MW p=0.1488928 → **Holm all27 p=1.0000**（不显著）。
  - allocs/op 中位 **457 / 457**（相同，`allocs_gate_ok=true`）；单侧 MW p=1.0 → **Holm all27 p=1.0000**（不显著）。
- `summary.json` `method.holm_alpha=0.05`、`n_tests_holm=27`、`formal_alternative="one-sided candidate slower for ns_op, B_op, allocs_op; Holm across 27 tests"`；`PERFORMANCE.md:27` 逐字一致。其余 8 项 `PERFORMANCE.md:32-39` 全部 PASS，`numeric_gate_fail=true` 仅此一项，`significant_fail=false`。

### 前置 4：14 样本离群尖峰 + 逐轮原始样本/时间戳/`df` 峰值/环境逐字对照 — 成立（归因档案待归档）
- `formal/BenchmarkAddSourceHostG6.jsonl:1-14` 给出全部 **14** 条原始样本，每行含 `tag`、`ns_op`、`B_op`、`allocs_op`、`raw`、`ts`、`df`：
  - 基线 7 样本（`:1,4,5,8,9,12,13`）排序：`904025, 910006, 910313, 912002, 915363, 963076, 1011358` ns/op；P50 = `912002`（与 `PERFORMANCE.md:31` 一致）。
  - 候选 7 样本（`:2,3,6,7,10,11,14`）排序：`907964, 918989, 932729, 965669, 1069343, 1079027, 1641624` ns/op；P50 = `965669`。
  - 候选 **R1 `:2` 1079027（1.079ms）、R2 `:3` 1069343（1.069ms）、R4 `:7` 1641624（1.642ms）** 三项超出两版共同带上界（基线最大 `1011358`）；其余 4 轮 R3 `:6` 965669、R5 `:10` 932729、R6 `:11` 918989、R7 `:14` 907964 落在带内。与 R0.3 `:4`「候选 R1/R2/R4 出现 1.07–1.64ms 尖峰、其余 4 轮与基线同带」逐项吻合。
- 时间戳 `2026-12-23T06:09:12`（`:1`）至 `2026-12-23T06:12:16`（`:14`）；逐行 `df` 从 `369738544` 增至峰值 `369749628` KiB (41%)，与 `PLAN-G6-FREEZE-final.txt:55-59`「pre-sampling 369557644 → peak 369749628 KiB，delta +191984 KiB」一致。
- 环境逐字值：`PLAN-G6-FREEZE-final.txt:21-38`（`GOFLAGS=-buildvcs=false`、`GOMAXPROCS=1`、`GOGC=100`、`TMPDIR=/tmp`、`GOTOOLCHAIN=local`、`CPU_BIND=taskset -c 0`、go1.27.3、host `2a1d741158c9`、kernel `6.18.18.c1274-trim`），`aa-noise-gate.txt:4` 同值回显。
- 注记：上述原始字段已齐备且机械可判，但按 R0.3 `:386` 要求的汇总归因报告（`g6/noise-attribution/`，含逐轮样本、时间戳、df 峰值与 `taskset`/`GOMAXPROCS`/`GOGC`/`TMPDIR` 逐字对照及「两版共同带宽」明确定义）尚未生成；该档案须在行使整轮重跑前/时归档，且不得覆盖 `g6/final/` 旧轮证据。

## 4. 结论与边界

- **PASS**：R0.3 差异洁净、四项前置设计与 G6 final 原始证据均机械成立、所有者「不允许性能退化」硬约束未被任何字面条款突破。
- 现行 G6 final 证据按 R0.2（SHA `0e270edc`，`PLAN-G6-FREEZE-final.txt:3-6`）判 **`FAIL`**（`PERFORMANCE.md:15,17`、`summary.json` `g6_verdict="FAIL"`），本审核不翻绿；R0.3 仅授权在归档归因报告后执行**一次**完整 9 项 × 7 轮整轮重跑，重跑须全过原门槛与检验方可判 `PASS`，否则维持 `FAIL` 且不得再重跑。
- 全程只读，未修改仓库内任何文件；本报告落盘于 scratch 目标路径。
