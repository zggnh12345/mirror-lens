# R0.3 收紧稿独立复核（线 A2，只读）— §8.2 四项前置机械复算与硬约束核对

- 审核对象：`/opt/data/cache/scratch/ml-3.5.36/repo/docs/3.5.37-unattended-delivery-taskbook-R0.3.md`（636 行，95253 字节，SHA-256 `f986db513cdd768aac746c5b14721658a2d5a8f51a548439824be2413630e66d`）。
- 对照冻结版：`docs/3.5.37-unattended-delivery-taskbook.md`（630 行，92098 字节，SHA-256 `0e270edcbe44de88eba4d859a1b29f6ce46fc2501dcbe0bc55fec7e351e19874`，与 R0.3:3 自述一致，字节未动）。
- 证据根：`docs/evidence/3.5.37/g6/final/`；基线 `fb25614fcc21b2d0c8a5a06c8cbe3cf1e2bd8f9f`、候选 HEAD `6c5a4974d35e333538f281367924ca8b57c11106`。
- 方法：只读 `diff -u` + `difflib.SequenceMatcher(autojunk=False)` 定界；`git diff --numstat` / `git show` + `sha256sum` + `cmp`；独立 Python 标准库复算（type-7 百分位、C(14,7)=3432 枚举双侧/单侧精确 Mann–Whitney midrank、Holm α=0.05、Tukey fence），复算脚本置于 scratch `/opt/data/cache/scratch/recompute_r03_a2.py`，未写入仓库。审核前后 `git status --porcelain` 均为原样 4 条 `??`，无 `M`/`A`/`D`。

## 结论：PASS

① `diff -u` 差异仅状态行/修订依据/§8.2 增补条款/文末修订落位，T01–T24、G4/G5/G6/G7/G8 其他判据、§12 授权边界逐字节一致；② 按 R0.3 §8.2 四项前置对 `BenchmarkAddSourceHostG6` 机械复算，四项全部成立（含调用图内生产代码 0 行 diff、fixture SHA/cmp、A/A、MW/Holm、Tukey fence 与剔除离群后 P50 +4.0786% ≤5%）；③「不允许性能退化」硬约束与重跑后 9 项原门槛/检验严格执行、重跑仍 FAIL 必然维持 FAIL、G6 总判定须三项子门全 PASS 均在条款中明确；④ 无重跑前免责断言、无删项/加容忍/扩大适用。现行 G6 总判定仍为 `FAIL`（`summary.json:19`、`PERFORMANCE.md:17`），R0.3 仅授权一次受控整轮重跑，不追溯翻绿。

---

## ① `diff -u` 差异定界与受保护区域核对

`diff -u docs/3.5.37-unattended-delivery-taskbook.md docs/3.5.37-unattended-delivery-taskbook-R0.3.md` 与 `SequenceMatcher` 定界结果（R0.2 630 行 → R0.3 636 行，仅 4 处替换块）：

| 块 | R0.2 行 | R0.3 行 | 内容 | 归类 |
| --- | --- | --- | --- | --- |
| 1 | `:1` | `:1` | 标题 `送审稿 R0.2 / G1 修订线` → `R0.3 修订稿 / G6 噪声归因条款` | 状态行 |
| 2 | `:3-4` | `:3-4` | 状态行改为 R0.3（声明 R0.2 原样保留、SHA `0e270edc…`、仅增补 §8.2）；新增修订依据行（`:4`） | 状态行/修订依据 |
| 3 | `:381` | `:381-387` | §8.2 新增「环境噪声离群单项归因与一次整轮重跑」（`:381-386`）+ 尾判定句追加受控重跑入口（`:387`） | §8.2 增补条款 |
| 4 | `:630` | `:636` | 文末落款改为「修订稿 R0.3 完…另起 `PLAN-FREEZE-R0.3.txt` 冻结」 | 文末修订落位 |

逐字节一致块：R0.2 `:2` = R0.3 `:2`；R0.2 `:5-380` = R0.3 `:5-380`（376 行）；R0.2 `:382-629` = R0.3 `:388-635`（248 行）。合计 625 行未动，除上述 4 块外 0 差异。受保护区域逐项确认：

- **T01–T24 具名测试表**：R0.2 `:318-341` ↔ R0.3 `:318-341`，逐字节一致；§7.4 基础场景覆盖 `:357-365` 未动。
- **G4**：门禁矩阵 R0.3 `:283-305`、阶段门禁总览 `:230-247`（G6 门 `:240`）未动。
- **G5**：判据与 §7.3 统一资源阈值 R0.3 `:306-368`（阈值表 `:347-355`）未动。
- **G6 其他判据**：§8.1 冻结与 fixture `:369-374`、§8.2 A/A 门/正式对照/9 项清单/诊断绝对预算 `:375-380`、§8.3 TTFB 三指标 `:389-392`、§8.4 等价性八项 `:393-411` 均未动；仅 `:381-387` 增补。
- **G7/G8**：R0.3 `:412-433`、`:434-449` 未动；§13 `CANDIDATE_READY` 合取门 `:487-489` 未动（`:489` 第⑨项仍要求「G6 A/A + 配对 + 显著性 + 数值门槛全过，无 FAIL/INCONCLUSIVE」）。
- **§12 授权边界**：R0.2 `:465-480` ↔ R0.3 `:471-486` 逐字节一致，push/tag/Release/镜像/合并 main/生产部署/生产 DB 与凭据等边界未改。

## ② R0.3 §8.2 四项前置机械复算（`BenchmarkAddSourceHostG6`）

条款入口 R0.3 `:381` 限定「正式对照 9 项中若仅单项触发数值门槛」；实测 `PERFORMANCE.md:31,42` 与 `summary.json` 正式对照仅此 1 项 FAIL。复算逐条如下：

**前置 1（调用图内生产代码零变更 + benchmark 测试文件/fixture 逐字节一致，R0.3:382）— 成立**
- `go list -f '{{join .Imports "\n"}}' ./internal/store` 所列全部本仓 internal 直接依赖为 6 个：`internal/endpoint`、`internal/metrics`、`internal/registryhost`、`internal/safehttp`、`internal/store/schema`、`internal/v2auth`。`go list -deps` 显示 `./internal/store` 的全部本仓包恰为上述 6 个加 `internal/store` 自身，共 7 个（无额外传递本仓依赖）。
- `git diff --numstat fb25614..6c5a497 -- internal/store internal/endpoint internal/metrics internal/registryhost internal/safehttp internal/store/schema internal/v2auth go.mod go.sum` 输出为空 = **0 行**；`git diff --stat fb25614..6c5a497` 亦证实变化仅落在 `internal/cache`、`internal/gateway`、`internal/version`、`docs` 等，均不在 `./internal/store` 调用图内。
- benchmark 定义所在 `internal/store/g6_bench_test.go:12`：`git diff fb25614..6c5a497 -- internal/store/g6_bench_test.go internal/gateway/stream_g6_bench_test.go` 输出 0 字节；两版 `sha256sum` 分别 `d8b8042b1d241b0527d6cc76a854167065a4008bad358e51e447bfbdfe119ac4` 与 `6fd7b8d60f3be08c7a9afcc8526fe7e12d3b1d82166f968e05e8e6b401f0ffff`，`cmp` 两版均 exit 0；共享 fixture SHA 与 R0.3 `:382`、冻结计划 `PLAN-G6-FREEZE-final.txt:12-16`、`PERFORMANCE.md:5` 逐字一致，且 `bench-list-{baseline,candidate}.txt` 22 项一致（`PLAN-G6-FREEZE-final.txt:17-20`）。

**前置 2（候选侧同字节双副本 A/A 噪声门 PASS，R0.3:383）— 成立**
- 双副本 `cand-a-*.test` / `cand-b-*.test` sha256 相等、`cmp` 逐字节一致（`PLAN-G6-FREEZE-final.txt:46`、`aa-noise-gate.txt:3`、`bin/SHA256SUMS.json`）。
- 由 `aa/BenchmarkAddSourceHostG6.jsonl:1-14` 独立复算（7+7 样本）：ns/op P50 a/b = `915673.0 / 915505.0`，相对差 **+0.018351%**（≤5%）；B/op 中位 `17210.0 / 17209.0`，**+0.005811%**（≤1%）；allocs/op 中位 `457 / 457` 相同；ns/op 双侧精确 MW p_raw = `0.710373`，9 项 Holm 调整 **p = 1.000000**，不显著（<α 为假）。9/9 项全 PASS（`aa-noise-gate.txt:7,9`、`PERFORMANCE.md:14,21`、`summary.json:20-21`）。

**前置 3（正式对照三指标单侧 MW + Holm 均不显著且 B/op、allocs 满足数值门槛，R0.3:384）— 成立**
- 由 `formal/BenchmarkAddSourceHostG6.jsonl:1-14` 独立复算（cand/base 各 7 样本，单侧「候选更慢」，27 检验 Holm）：
  - ns/op：p_raw `0.048660` → Holm p **1.000000**（不显著）；P50 `965669 / 912002`，相对差 **+5.884527%**（>5%，唯一触发项）；
  - B/op：p_raw `0.148893` → Holm p **1.000000**；中位 `17210 / 17209`，**+0.005811%**（≤1%，满足）；
  - allocs/op：p_raw `1.000000` → Holm p **1.000000**；中位 `457 / 457`（相同，满足）。
- 全 9 项复算确认仅 `BenchmarkAddSourceHostG6` 触发门槛，与 `PERFORMANCE.md:31,41-42`、`aa-noise-gate.txt:27-28` 一致；三指标单侧 MW + Holm 均不显著（`PERFORMANCE.md:7,15,27`）。

**前置 4（Tukey fence 离群量化谓词 + 剔除后 P50 ≤5%，R0.3:385）— 成立**
- 两版合并 14 样本按 type-7 分位数独立复算：**Q1=910735.25，Q3=999935.75，IQR=89200.5，fence = Q3 + 1.5×IQR = 1133736.5**，与前置实测完全一致。
- 候选 7 样本中高于 fence 者恰 1 个：`FORMAL R4 cand store = 1641624.0`（`formal/BenchmarkAddSourceHostG6.jsonl:7`）；基线 7 样本无高于 fence 者（候选另有 R1 `1079027`、R2 `1069343` 尖峰，见 `:2,3`，均低于 fence）。
- 剔除该离群样本后（候选 6 样本、基线 7 样本）：ns/op P50 cand/base = **949199.0 / 912002.0**，相对差 **+4.078609% ≤5%**，原始 5% 越线完全由离群造成。
- 归因记录所需字段在现有归档中可逐字取得：逐轮原始样本与时间戳、`df` 行见 `formal/BenchmarkAddSourceHostG6.jsonl:1-14` 与 `formal/console.log`；冻结环境 `GOFLAGS=-buildvcs=false GOMAXPROCS=1 GOGC=100 TMPDIR=/tmp GOTOOLCHAIN=local`、`taskset -c 0` 见 `PLAN-G6-FREEZE-final.txt:21-39` 与 `run_g6.py:36-45`；`df` 峰值 `369749628 KiB (41%)`（采样前 `369557644 KiB`，delta +191984 KiB）见 `PLAN-G6-FREEZE-final.txt:40-59`。汇总归因档案尚待按 R0.3 `:386` 在整轮重跑时归档至 `g6/noise-attribution/`，本复核即 `:385` 要求的独立复算。

## ③ 「不允许性能退化」、重跑门槛、维持 FAIL 与三项子门全 PASS

- **硬约束显式写入**：R0.3 `:4`「所有者硬约束：**不允许性能退化**——R0.3 不构成对任何真实性能退化的豁免，重跑后 9 项原门槛与检验全部照旧严格执行」；`:381`「不改任何数值门槛，不允许性能退化」；`:386`「整轮重跑判定（**不允许性能退化**）」；`:387`「不允许性能退化」。
- **9 项原门槛/检验不放松**：`:379` 原口径（交错 7 轮、奇偶轮换、`-test.cpu=1 -test.benchtime=1s -test.benchmem -test.count=1`、三指标单侧 MW + Holm α=0.05、ns/op P50 ≤5% / B/op ≤1% / allocs 相同、取或触发即 FAIL）一字未改；`:380` 9 项清单与诊断 3 项绝对预算不放宽；`:381` 重跑要求「完整 9 项 × 7 轮交错、奇偶轮换序、同一脚本与同一环境设定」。
- **重跑仍 FAIL 必然维持 FAIL**：`:386`「若重跑仍触发任一门槛或任一检验显著 → 维持 `FAIL`，不得再重跑、不得改口径转 PASS」；仅当该项回到 5% 门槛内且 9 项全部满足原三指标数值门槛与单侧 MW + Holm 检验时，正式对照子项才判 `PASS`。
- **G6 总判定须三项子门全 PASS**：`:378`「G6 只有：① §8.2 A/A 噪声门；② 正式对照 9 项；③ 诊断集 3 项绝对预算。三者任一 FAIL/INCONCLUSIVE 按 §8.2 尾判定，不得以其一 PASS 覆盖其一」；`:386`「G6 总判定仍须 ① A/A 噪声门、③ 诊断集+TTFB+§8.4 等价性同时 PASS，任一 FAIL/INCONCLUSIVE 仍为总判定 FAIL/INCONCLUSIVE」；`:387`「任何 FAIL/INCONCLUSIVE 不得改口径、删不利 benchmark 或事后加容忍转 PASS」。现行 `analyze_g6.py:286-289` 与 `summary.json:14-19`、`PERFORMANCE.md:12-17` 亦按三项子门全 PASS 计算总判定，当前 G6 总判定 `FAIL`。
- 前轮审核 B 提出的两处缺陷（前置 1 范围与断言不匹配、前置 4 非机械判据）已由 R0.3 `:382` 调用图全依赖 diff + fixture SHA/cmp、`:385` Tukey fence 具体数值谓词 + 独立复核复算要求关闭。

## ④ 无重跑前免责断言、无删项/加容忍/扩大适用

- R0.3 `:4`「此为**宿主噪声离群特征**，不预先免责、不预设『非产品回归』；是否放行须由 R0.3 §8.2 四项机械前置与一次整轮重跑唯一裁决」；`:381` 明确 `NOISE_ATTRIBUTED_CANDIDATE`「仅表示进入归因核验流程，非最终放行、非免责断言」。
- `:381` 限定「仅适用于可机械证明的环境噪声」「正式对照 9 项中若仅单项触发数值门槛」「且**同时**满足以下全部四项前置证据」；`:387`「仅按上款四项前置证据机械成立且经独立复核复算的 `NOISE_ATTRIBUTED_CANDIDATE` 项走受控整轮重跑，不得扩大适用」。
- `:381`「不补单场景、不删不利项、不加容忍」；`:380` 9 项与诊断 3 项绝对预算「逐字沿用，不放宽」；`:386`「不得再重跑、不得改口径转 PASS」「旧轮证据原样保留不覆盖」。
- 无条款将当前 FAIL 改为 PASS，无降低 5%/1%/allocs 门槛、无删除或替换任何 benchmark，无对 T01–T24 或 §12 授权边界的扩权。当前 `NOISE_ATTRIBUTED_CANDIDATE` 仅具备机械前置（本复核已复算），尚待一次整轮重跑裁决；在此之前 G6 维持 `FAIL`。

---

复核人：独立线 A2（只读）。本复核不构成放行或性能退化豁免。
