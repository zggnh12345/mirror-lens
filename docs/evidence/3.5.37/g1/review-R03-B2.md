# R0.3 收紧稿独立复核（线 B2，只读；重点「只紧不松、不允许性能退化」）

- 复核对象：`/opt/data/cache/scratch/ml-3.5.36/repo/docs/3.5.37-unattended-delivery-taskbook-R0.3.md`（636 行，未跟踪草稿，未改仓库）
- 对照基线：`/opt/data/cache/scratch/ml-3.5.36/3.5.37-work/taskbook/taskbook-R0.2.md`（R0.2）
- 实测数据：`docs/evidence/3.5.37/g6/final/`（HEAD `6c5a497` vs 锁基线 `fb25614`）
- **结论：PASS**（附 3 条非阻塞收紧建议；无「预先免责/容忍真实退化/放行性能回归」路径）

## 0. R0.2 与改动范围核验（只紧不松）

- `sha256sum taskbook-R0.2.md` = `0e270edcbe44de88eba4d859a1b29f6ce46fc2501dcbe0bc55fec7e351e19874`，与 R0.3 前言 L3 登记值逐字一致；R0.2 字节未动。`docs/evidence/3.5.37/g6/final/PERFORMANCE.md:3` 同样记录该 SHA「（未改）」。
- `diff -u R0.2 R0.3` 仅 4 处：标题/前言 L1–L4、§8.2 新增 L381–L386 与尾条 L387 追加限制、文末 L636。§0–§7、§8.1/§8.3/§8.4、§9–§14 与 R0.2 逐字节相同；T01–T24、9+3 清单、5%/1%/allocs 相同、A/A 口径、诊断绝对预算、TTFB/等价性判据、外部授权边界均未变（L3 声明属实）。

## ① 前言与 §8.2 是否残留「预先免责/容忍真实退化/放行性能回归」

**无。NOISE_ATTRIBUTED_CANDIDATE 仅为流程态，最终裁决唯一由整轮重跑给出。**

| 证据行号 | 核验内容 |
| --- | --- |
| L4 | 「此为**宿主噪声离群特征**，不预先免责、不预设『非产品回归』；是否放行须由 R0.3 §8.2 四项机械前置与一次整轮重跑唯一裁决」「**不允许性能退化**——R0.3 不构成对任何真实性能退化的豁免，重跑后 9 项原门槛与检验全部照旧严格执行」。L4 的「宿主噪声离群特征」是对实测尖峰的描述，紧接显式否定预免责，不具放行效力。 |
| L381 | 标注 `NOISE_ATTRIBUTED_CANDIDATE`（「仅表示进入归因核验流程，非最终放行、非免责断言」），且仅授予「整轮重跑一次」；限定「仅单项触发数值门槛」「可机械证明的环境噪声」「不改任何数值门槛」「不补单场景、不删不利项、不加容忍」。 |
| L386 | 唯一放行谓词：重跑中该项回到 5% 门槛内 **且** 9 项全部满足原三指标数值门槛与单侧 MW+Holm 检验，才判 `PASS`；「若重跑仍触发任一门槛或任一检验显著 → 维持 `FAIL`，不得再重跑、不得改口径转 PASS」；总判定仍需 ① A/A、③ 诊断+TTFB+§8.4 等价性全 PASS，任一 FAIL/INCONCLUSIVE 仍为总判定 FAIL/INCONCLUSIVE；样本归档 `g6/noise-attribution/`、`g6/final-rerun/`，「旧轮证据原样保留不覆盖」。 |
| L387 | 「任何 FAIL/INCONCLUSIVE 不得改口径、删不利 benchmark 或事后加容忍转 PASS；不允许性能退化，仅按上款四项前置证据机械成立且经独立复核复算的 `NOISE_ATTRIBUTED_CANDIDATE` 项走受控整轮重跑，不得扩大适用」。 |
| L378/L379/L380 | 三部分任一 FAIL/INCONCLUSIVE 不得以其一 PASS 覆盖；数值门槛与检验「取或触发即 FAIL」；诊断绝对预算「不放宽」。 |
| L240/L489 | §4 G6 行、§13 ⑨仍要求「显著性 + 数值门槛全过」「无 FAIL/INCONCLUSIVE」，与 R0.3 增补一致。 |

全文 `NOISE_ATTRIBUTED_CANDIDATE` 仅出现在 L381、L387，无其他章节赋予其 PASS 语义。

## ② 四项前置是否缺一不可、全部机械可判、无主观归因空间

**是。** L381「**同时**满足以下全部四项前置证据」为合取，且 L387「机械成立且经独立复核复算」排除了主观裁量：

1. L382：代码/测试零变更——`git diff ...` 为 0 行 + `sha256sum`/`cmp` 逐字节一致。
2. L383：该项候选侧同字节双副本 A/A PASS——P50 ≤5%、B/op ≤1%、allocs 相同、双侧 MW+Holm α=0.05 不显著（口径见 L377）。
3. L384：该项正式对照三指标单侧 MW+Holm p>0.05 且 B/op、allocs 达数值门槛（口径见 L379）。
4. L385：合并 14 样本 Tukey fence `Q3+1.5×IQR`、候选 ≥1 超 fence、剔除离群后 P50 相对差 ≤5%；归因记录字段与独立复核复算。

缺一不可的必要性：缺 1 则无法排除被测路径代码变化引起的真实退化；缺 2 则 A/A 噪声门未过（本就 INCONCLUSIVE）；缺 3 则可能有统计显著或分配回归；缺 4 则无法把 5% 越线归因于孤立尖峰。四项均为集合/计数/比较运算，无「看起来像噪声」类主观判据；L381「可机械证明的环境噪声」由 L387 显式收敛为四项机械前置。

## ③ 前置 1 用「被测包调用图内生产代码零变更」替代「全生产代码树 0 行」是否更准确且不留后门

**对本版实际候选更准确且无后门（实测验证），但命令措辞应理解为传递闭包。** 本版目标改 `internal/gateway` 生产代码（`git diff --stat fb25614..6c5a497` 显示 `internal/gateway/stream.go` 240+/202-、`parallel.go` 525+/73-、`internal/cache/gc.go` 6+/3- 等），全树 0 行不可能；而唯一触发门槛的 `BenchmarkAddSourceHostG6` 位于 `internal/store/g6_bench_test.go:12`，完全不触达 gateway。

实测（L382 命令口径，fb25614..6c5a497）：
- `internal/store` 的**全部本仓 internal 传递依赖闭包共 7 包**：`internal/store`、`internal/endpoint`、`internal/metrics`、`internal/registryhost`、`internal/safehttp`、`internal/store/schema`、`internal/v2auth`；`git diff --numstat` 对这 7 包 + `go.mod` + `go.sum` = **0 行**。直接 imports 与传递闭包一致，无间接依赖漏检。
- `internal/store/g6_bench_test.go`：两版 SHA-256 同为 `d8b8042b1d241b0527d6cc76a854167065a4008bad358e51e447bfbdfe119ac4`；`internal/gateway/stream_g6_bench_test.go`：两版同为 L373/L382 登记的 `6fd7b8d60f3be08c7a9afcc8526fe7e12d3b1d82166f968e05e8e6b401f0ffff`。`git diff --numstat fb25614..6c5a497 -- 'internal/store/*_test.go'` 与 `-- internal/store` 均 0 行（该包全部测试文件逐字节一致，覆盖 `init()`/包级全局状态）。
- 另两项非 gateway 被测包：`internal/runner`（`BenchmarkG6RoundLifecycle100`）传递闭包 12 包全部 0 行；`internal/gateway` 的 4 项正式 benchmark 其闭包含已改的 `internal/gateway`/`internal/cache`/`internal/version`，前置 1 恒不成立 → 严格排除。
- 故 9 项中仅 store 6 项 + runner 1 项具备申请资格，且需同时过其余三项前置与整轮重跑；不存在「改了被测执行路径却借归因放行」的后门。

## ④ 前置 4 的 Tukey fence + 剔除离群后 P50 ≤5% 是否严格排除整体退化

**作为准入前置是量化且有效的；单独从统计意义上并非「严格证明」，但与前置 1/3 + 强制整轮重跑合取后，不能放行整体退化。**

实测复算（`g6/tukey_check.py` 读 `g6/final/formal/BenchmarkAddSourceHostG6.jsonl` 14 样本，与 L385 谓词一致）：
- base 7 样本 P50 = 912002 ns/op；cand 7 样本 P50 = 965669 ns/op（+5.885%，触发 L379 5% 门槛）；Holm p = 1.0000（`final/PERFORMANCE.md:31,42`）；B/op 中位 17210 vs 17209（+0.0058%）、allocs 457/457。
- Q1 = 910735.25、Q3 = 999935.75、IQR = 89200.5、fence = 1133736.5；候选仅 R4 样本 1641624 > fence（1 个）；剔除该样本后 base 7 样本 P50 = 912002、cand 6 样本 P50 = 949199，相对差 **+4.0786% ≤5%**。
- 该项 A/A：`final/aa-noise-gate.txt:9` P50 +0.018%、Holm p=1.0000、allocs 457/457 PASS，且 `:27-28` 明确「does NOT override the formal comparison FAIL」。

严谨性说明（非阻塞）：「剔除离群后 P50 ≤5%」是中心趋势检验，数学上不能排除「多数候选样本整体偏慢、仅靠下侧样本拉低 cleaned P50」的极端分布；且 L385 未明示剔除是「两版对称剔除」还是「仅剔候选」（本例 base 无超 fence 样本，两种算法结果相同）。但：① 前置 1 保证被测包生产代码 0 变更，产品回归无代码来源；② 前置 3 要求三指标 MW+Holm 不显著且 B/op、allocs 达标；③ L386 强制的整轮重跑仍按**未剔除离群**的原始 5% 门槛 + 检验判 PASS，因此「整体退化」无法被放行。L385 括号内「即原始 5% 门槛越线完全由离群造成」属解释性表述，其操作效力受上述合取门约束。

## ⑤ 重跑约束与旧证据/旧版本保护

- L381/L386：重跑**仅一次**、完整 **9 项 × 7 轮**交错、奇偶轮换序、同一脚本与环境设定，禁补单场景/删不利项/加容忍；重跑仍 FAIL 则「维持 FAIL，不得再重跑、不得改口径转 PASS」；旧轮证据原样保留不覆盖，归档 `g6/noise-attribution/` 与 `g6/final-rerun/`。
- 实测 `final/PERFORMANCE.md:8,15,17,41`：现有最终轮已维持 `BenchmarkAddSourceHostG6` FAIL 与 G6 总判定 FAIL，未覆盖上一轮 `g6/` 证据；`final/PLAN-G6-FREEZE-final.txt` 沿用 R0.2 口径。
- R0.2 字节不动（见 §0）；L636 明确「取代 R0.2 但不覆盖 R0.2 字节」。

## 非阻塞收紧建议（不改变 PASS 结论）

1. **L382**「调用图」措辞与 `go list -f '{{join .Imports "\n"}}'` 实际取「被测包直接生产 imports」不完全等值；建议明示「传递闭包」或改为 `go list -deps` 过滤本仓 `internal/`，并要求被测包目录内**所有** `*_test.go` 逐字节一致（现文仅点名 benchmark 所在 `*_test.go` 与共享 fixture）。本版实测闭包与直接依赖一致、该包全部测试 0 行差异，故不构成后门。
2. **L385** 明示「剔除超 fence 样本」为两版对称剔除、14 样本 Q1/Q3 与 cleaned P50 的插值口径沿用 L379 线性插值，避免临近 5% 边界时出现不同算法判定。
3. **L377**「（仅一次重跑）」为 R0.2 继承的 A/A 超带处置表述，与 L381 新增的一次整轮重跑并列，建议明确「G6 全程总重跑预算 = 1 次」，避免 A/A 超带修复重跑与噪声归因重跑被叠加申领（本例 A/A PASS，未触发）。

---
（独立线 B2 复核完；全程只读，未修改仓库或 R0.2。）
