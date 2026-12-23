# G6 性能对照结论（R0.4 子门机械重算）

- 任务书：R0.4，SHA-256 `53d21f788765599359112ef51483a08076c4ae2f99a17f235aae94165c72a9c2`（`docs/3.5.37-unattended-delivery-taskbook-R0.4.md`）；R0.3/R0.2 字节原样保留。
- 基线：`fb25614fcc21b2d0c8a5a06c8cbe3cf1e2bd8f9f`；候选：`6c5a4974d35e333538f281367924ca8b57c11106`（工作 HEAD `ec11623`/`fc06e21`/`8fb1c8c`/`0dd572e` 生产代码树与其逐字节一致，仅 docs/evidence 与一处测试路径修复）。
- 方法：同机同工具链串行、`taskset -c 0`；精确 Mann–Whitney + Holm α=0.05；数值门槛 ns/op P50 ≤5%、B/op 中位差 ≤1%、allocs/op 中位相同，与检验取或触发 FAIL。

## 三子门机械重算（R0.4 §8.2）

| 子门 | 原判（R0.3 整轮重跑） | R0.4 放大复测替换 | 重算后 |
|---|---|---|---|
| ① A/A 噪声门 | PASS 9/9（`final-rerun/aa-noise-gate.txt`） | — | **PASS** |
| ② 正式对照 9 项 | FAIL（仅 `BenchmarkRegistryAnonymousCacheHit` ns P50 +8.921324% 触发数值门槛，Holm27 p=0.511364 不显著，B/op +0.0000%、allocs 195/195 全同；其余 8 项 fail=false） | Anon 25×25 复测 P50 −1.371097% ≤5%、近似 MW 不显著 → 该项 PASS（`amplified-confirm/`） | **PASS**（9/9） |
| ③ 诊断 + TTFB + §8.4 等价性 | FAIL（诊断 PASS、等价性 8/8 PASS、T18 OK；仅客户端 TTFB 主判定 +5.319449% 越 5% 操作带） | TTFB 12×12 复测 −2.091458% ≤5%、精确单侧 p=0.578582 不显著；候选侧自配对 12 对 +1.370034%、双侧精确 p=0.291343 PASS → 该项 PASS | **PASS** |

**G6 总判定 = PASS**（三子门全 PASS 之合取）。不构成性能退化：两越线项在原 7 样本轮为点估计噪声，放大样本（Anon 三轮合并 39×39 P50 −0.074%；TTFB 三轮合并 20×20 +0.856%）均在 5% 带内，allocs 精确回基线（195/195、457/457、78/78、391/391）。

## 证据索引

- 首轮：`final/`（summary.json、PERFORMANCE.md、formal/、ttfb/、aa/、diag/、equivalence.jsonl）
- R0.3 整轮重跑：`final-rerun/`（同上）；归因档案 `noise-attribution/`（四项前置复算脚本与输出、双复核引用）
- R0.4 放大复测：`amplified-confirm/`（SHA256SUMS.txt 全 OK；anon/ttfb 确认样本、自配对样本、链清单与逐 hunk 清单）
- 复核：`docs/evidence/3.5.37/g1/review-R0{2,3,4}-*.md`、`PLAN-FREEZE-R0.{2,3,4}.txt`
