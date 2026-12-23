# R0.3 §8.2 环境噪声离群单项归因档案（唯一一次受控整轮重跑前）

- 状态标记：**`NOISE_ATTRIBUTED_CANDIDATE`**（仅表示进入归因核验流程，非最终放行、非免责断言；重跑裁决前现行 G6 总判定仍为 `FAIL`）
- 绑定：工作 HEAD `ec116231857f829684645b02a349acce7a73a3db`；生产代码 `FINAL_CODE_SHA=6c5a4974d35e333538f281367924ca8b57c11106`（与工作 HEAD 生产代码树逐字节一致）；G6 锁基线 `fb25614fcc21b2d0c8a5a06c8cbe3cf1e2bd8f9f`
- 任务书：R0.3 `docs/3.5.37-unattended-delivery-taskbook-R0.3.md` SHA-256 `f986db513cdd768aac746c5b14721658a2d5a8f51a548439824be2413630e66d`（冻结记录 `docs/evidence/3.5.37/g1/PLAN-FREEZE-R0.3.txt`）；R0.2 字节原样保留 `0e270edcbe44de88eba4d859a1b29f6ce46fc2501dcbe0bc55fec7e351e19874`
- 归因单项：`BenchmarkAddSourceHostG6`（正式对照 9 项中唯一触发 5% 数值门槛项，`ns/op P50 +5.884527%`；三指标单侧 MW + Holm 均不显著）
- 独立双复核：`3.5.37-work/stage-evidence/g6/review-R03-A2.md`（PASS，四项前置机械复算）、`3.5.37-work/stage-evidence/g6/review-R03-B2.md`（PASS，只紧不松/不允许性能退化）；四项前置经双复核独立复算成立

## 四项机械前置（脚本 `recompute_prerequisites.py` → `prerequisites.txt` / `prerequisites.json`）

| # | 前置 | 实测 | 判定 |
| --- | --- | --- | --- |
| 1 | `./internal/store` 调用图内生产代码零变更 + fixture/benchmark 逐字节一致 | `go list -f '{{join .Imports "\n"}}' ./internal/store` 6 个本仓直接依赖，`go list -deps` 本仓传递闭包 7 包；`git diff --numstat fb25614..6c5a497 -- <7 包> go.mod go.sum` = 0 行；`internal/store/g6_bench_test.go` SHA `d8b8042b…` 两版同、`cmp` exit 0；共享 fixture `internal/gateway/stream_g6_bench_test.go` SHA `6fd7b8d6…` 两版同、`cmp` exit 0；22 项 benchmark 列表一致 | PASS |
| 2 | 该项候选侧同字节双副本 A/A 门 PASS | `aa/BenchmarkAddSourceHostG6.jsonl` 7+7：P50 `915673.0/915505.0` = **+0.018351%**；B/op 中位 `17210/17209` = **+0.005811%**；allocs `457/457`；双侧 MW p_raw `0.710373`，9 项 Holm **p=1.000000**；A/A 总门 9/9 PASS | PASS |
| 3 | 正式对照三指标单侧 MW + Holm 均不显著，B/op、allocs 满足数值门槛 | `formal/BenchmarkAddSourceHostG6.jsonl` 7+7：ns/B/allocs 单侧 Holm 均 **p=1.000000**（ns p_raw `0.048660`）；B/op **+0.005811%** ≤1%；allocs `457/457` 相同；9 项中仅本项触发数值门槛 | PASS |
| 4 | Tukey fence 离群量化 + 剔除后 P50 ≤5% | 合并 14 样本 Q1 `910735.25`、Q3 `999935.75`、IQR `89200.50`、**fence `1133736.5`**；候选恰 1 个超 fence：`FORMAL R4 cand store = 1641624.0`（`ts=2026-12-23T06:10:41`），基线 0 个；对称剔除后 P50 `949199.0/912002.0` = **+4.078609% ≤5%** | PASS |

## 归档清单

- `recompute_prerequisites.py`、`prerequisites.txt`、`prerequisites.json`：四项前置机械复算脚本与完整输出
- `formal-BenchmarkAddSourceHostG6.jsonl`、`aa-BenchmarkAddSourceHostG6.jsonl`：逐轮原始样本逐字节拷贝（含 `ts`、`df`、`raw`）
- `round-samples.txt`：逐轮原始样本 / 时间戳 / `df` / raw 行逐字对照
- `environment-verbatim.txt`：逐字摘录自 `g6/final/PLAN-G6-FREEZE-final.txt` 的冻结环境、`df` 与采样后峰值附录
- `environment-vs-prior-round.txt`：与 `final-rerun/PLAN-G6-FREEZE-R0.3-rerun.txt` 的环境逐字对照

## 裁决约束（R0.3 §8.2）

本标记不豁免任何真实性能退化。唯一一次受控整轮重跑须沿用 `g6/final/run_g6.py` / `analyze_g6.py` 同一脚本与同一环境设定、完整 9 项 × 7 轮交错奇偶轮换 + A/A 门 + 诊断 3 项 + TTFB 三指标 + §8.4 等价性八项，证据落 `g6/final-rerun/` 且不覆盖旧轮。仅当重跑中 `BenchmarkAddSourceHostG6` 回到 5% 数值门槛内、且 9 项全部满足原三指标数值门槛与单侧 MW + Holm 检验时正式对照判 PASS；如 A/A、诊断+TTFB+等价性同时 PASS 则 G6 总判定 PASS。若仍触发任一门槛或任一检验显著 → 维持 `FAIL`，不得再重跑、不得改口径转 PASS。
