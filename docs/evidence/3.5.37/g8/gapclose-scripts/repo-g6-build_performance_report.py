#!/usr/bin/env python3
"""Write g6/PERFORMANCE.md from summary.json (no manual transcription of stats)."""
import json
from pathlib import Path

EV = Path("/opt/data/cache/scratch/ml-3.5.36/repo/docs/evidence/3.5.37/g6")
s = json.loads((EV / "summary.json").read_text())
ttfb = (EV / "ttfb-three-metrics.txt").read_text()
aa = s["aa"]
fm = s["formal"]
dg = s["diagnostics"]
c = s["conclusions"]

L = [
    "# G6 性能对照结论（§8.1–8.4）",
    "",
    f"- 任务书 SHA-256: `{s['taskbook_sha256']}`（未改）",
    f"- 候选 HEAD: `{s['candidate']}`；锁基线: `{s['baseline']}`",
    f"- 共享 fixture SHA-256: `{s['fixture_sha256']}`（sha256sum + cmp 逐字节一致；两树 benchmark 列表 22 项完全一致）",
    "- 冻结环境：`GOFLAGS=-buildvcs=false GOMAXPROCS=1 GOGC=100 TMPDIR=/tmp GOTOOLCHAIN=local`；`taskset -c 0`；同宿主/同工具链/串行；详见 `PLAN-G6-FREEZE.txt`",
    "- 统计：Python 标准库精确 Mann–Whitney（C(14,7)=3432 标签枚举、并列 midrank）+ Holm α=0.05；P50/P95 7 样本线性插值；无 scipy 依赖",
    "- 口径：未改口径、未删不利 benchmark、未事后加容忍；任何 FAIL/INCONCLUSIVE 均未转 PASS",
    "",
    "## 三项结论与 G6 总判定",
    "",
    "| 结论 | 判定 | 依据 |",
    "| --- | --- | --- |",
    f"| ① A/A 噪声门 | **{c['aa_noise_gate']}** | 候选侧同字节双副本 9 项 × 7 轮全过；诊断 3 项 run1 超带按 §8.2 四步归因后整轮重跑 run2 全过 |",
    f"| ② 正式对照 9 项 | **{c['formal_comparison']}** | 3 项触发 allocs/op 中位相同门槛 + B/op 中位差 ≤1% + 单侧 MW/Holm 显著退化 |",
    f"| ③ 诊断 + TTFB + 等价性 | **{c['diagnostics_ttfb_equivalence']}** | 诊断 3/3 PASS 且绝对预算全过；§8.4 开关关等价性 8/8 PASS；TTFB 客户端主判定 +5.021%（越过 5% 操作带）→ FAIL |",
    f"| **G6 总判定** | **{s['g6_verdict']}** | ②③ FAIL；不得改口径转 PASS |",
    "",
    "## ① A/A 噪声门（PASS）",
    "",
    "`go test -c` 编译候选三包后复制为 `cand-a-*.test` / `cand-b-*.test`，sha256 一致且 cmp 逐字节一致（`bin/SHA256SUMS.json`）。9 项 × 7 轮交错、奇偶轮换序、ns/op 双侧精确 MW + Holm α=0.05，P50 相对差 ≤5%、B/op 中位差 ≤1%、allocs/op 中位相同，全部 9/9 通过。明细见 `aa-noise-gate.txt`、`aa/raw.log`、`aa/samples.jsonl`。",
    "",
    "诊断 3 项候选侧 A/A：run1 中 `BenchmarkHandoverRingAppendAndCompare` ns/op 双侧 MW p=0.01282（Holm 0.03846 <0.05），由 R1 a=3291 ns/op 单次预热离群驱动；按 §8.2 四步归因（环境逐字一致→非末轮共同漂移→纯内存基准无夹具饱和→整轮重跑，不补单场景不挑绿）后对全部 3 项 × 7 轮 × 2 副本执行一次整轮重跑，run2 三项 Holm p=1.0000 且数值门槛全过。证据 `aa/diag-aa-attribution.txt`、`diag/run1/`、`diag/run2/`。",
    "",
    "## ② 正式对照 9 项（FAIL）",
    "",
    "基线/候选交错 7 轮、奇偶轮换序，每轮每项各 1 样本（共 126 样本），`-test.cpu=1 -test.benchtime=1s -test.benchmem -test.count=1`；编译二进制调用附加 `-test.run=^$` 仅跳过单测，不改变 benchmark 口径。三指标单侧「候选更慢」精确 MW + Holm（27 检验），与数值门槛取或触发即 FAIL。原始样本：`formal/raw.log`、`formal/samples.jsonl`、`formal/<benchmark>.jsonl`。",
    "",
    "| benchmark | ns P50 cand/base | rel% | B med cand/base | rel% | allocs c/b | 判定 |",
    "| --- | --- | --- | --- | --- | --- | --- |",
]
for r in fm["rows"]:
    g = r["gates"]
    verdict = "FAIL" if r["fail"] else "PASS"
    L.append(
        f"| {r['benchmark']} | {g['ns_p50']:.0f} / {g['ns_p50_ref']:.0f} | "
        f"{g['ns_p50_rel_diff']*100:+.3f}% | {g['B_median']:.0f} / {g['B_median_ref']:.0f} | "
        f"{g['B_median_rel_diff']*100:+.4f}% | {g['allocs_median']:.0f} / {g['allocs_median_ref']:.0f} | {verdict} |"
    )
L += [
    "",
    "FAIL 明细（三项均在 A/A 带内，故为候选相对基线的真实分配退化，不是测量噪声）：",
]
for r in fm["rows"]:
    if not r["fail"]:
        continue
    g, t = r["gates"], r["tests"]
    L.append(
        f"- `{r['benchmark']}`：allocs/op 中位 {g['allocs_median']:.0f} vs {g['allocs_median_ref']:.0f}"
        f"（单侧 MW p={t['allocs_op']['p_raw']:.6f}，Holm p={t['allocs_op']['p_holm_all27']:.6f}）；"
        f"B/op 中位差 {g['B_median_rel_diff']*100:+.4f}%（超 1% 门槛；Holm p={t['B_op']['p_holm_all27']:.6f}）；"
        f"ns/op P50 相对差 {g['ns_p50_rel_diff']*100:+.3f}%（Holm p={t['ns_op']['p_holm_all27']:.4f}）。"
    )
L += [
    "- `BenchmarkStreamBodySingleSourceNoHandover` 开关关路径 ns/op P50 +4.171%（未越 5% 数值门槛、ns/op MW 不显著）但 allocs/op 78→93、B/op +1.0496%，单源零退化要求「不得显著变慢或增分配」不满足。",
    "- 点估计变好（如 `BenchmarkRegistryAnonymousCacheHit` ns/op −2.570%）不写为提升。",
    "",
    "## ③ 诊断集、TTFB 三指标与开关关等价性",
    "",
    "### 诊断集 3 项（候选侧 A/A + 绝对预算：PASS）",
    "",
    "| benchmark | 预算 ns/B/allocs | 14 样本最大 ns/B/allocs | A/A Holm p | 判定 |",
    "| --- | --- | --- | --- | --- |",
]
for r in dg["rows"]:
    b = r["budget"]
    L.append(
        f"| `{r['benchmark']}` | ≤{b['ns_op']} / ≤{b['B_op']} / ≤{b['allocs_op']} | "
        f"{b['max_ns_op']:.0f} / {b['max_B_op']:.0f} / {b['max_allocs_op']} | {r['ns_holm_p']:.4f} | "
        f"{'PASS' if r['pass'] else 'FAIL'} |"
    )
L += [
    "",
    "### TTFB 三指标（§8.3：FAIL）",
    "",
    "冷缓存 MISS（每轮全新 temp DB+cache，`cache_hit=0`，`X-ML-Cache=BYPASS`）、同源同文件（8 MiB，SHA-256 `6eb55bb2a50540c6784574cff6e1a501534cd74771b2603723844523cb49cf11`）、同机同配置交错配对 4 轮（每变体 4 次 ≥3，取中位）。",
    "",
    "```",
    ttfb.strip(),
    "```",
    "",
    "客户端 TTFB 为主判定，中位 1.2092 ms（基线）→ 1.2700 ms（候选），+5.021%（+0.061 ms），越过 §8.2 引用的 5% 操作带，故 TTFB 记 FAIL；`Flush` 返回（+4.930%）仅作归因，`ttfb` 参数（+1.728%）单列，不混用。T18 首段流式交付 OK（首块 3876 B / 8388608 B，首块 ~1.2 ms vs 全程 ~3859 ms），无整段缓冲回归。原始样本 `ttfb/samples.jsonl`。",
    "",
    "### 开关关等价性八项（§8.4：PASS）",
    "",
    "复用 `TestP3SwitchOffEquivalence`（同一受控 fixture、开关关、两树同字节测试文件 SHA-256 `5208071799b36db53773109f78d4ad6124407182c762ebce003e7f01db478a11`），并核对最终候选 HEAD；资源回收另以 §7.3 统一表独立全新子进程 `TestG5Runtime120MiBRealTCP` 采样。八项逐项采集口径、谓词与原始字段见 `equivalence.jsonl`，原始输出 `equivalence-base.json`、`equivalence-cand.json`、`equivalence-resource-{base,cand}.log`。",
    "",
    "- 八项全部 PASS：Worker 数（4/4、residual 15/15）、任务分配（7 段序列逐项相等）、错误分类（5xx=failover_ok、body=true 相等；注入集为 5xx 与断连）、资源回收（goroutine 6→9 两版同、FD 12→14 两版同、VmHWM 增量 15772/12400 KiB ≤64 MiB）、缓存发布（size 9437184、SHA-256 5442747d…、verified=true、blob_ok=true、断连不发布）、Range 响应（200/9437184/bytes，两版同）、失败/断连（taken=true、published=false）、恢复进度（published_size 9437184、partial_exists=false）。",
    "- 注：P3 预核进程内多 fixture 残差（goroutines_delta=15、fd_delta=10）为跨三组 fixture 的进程级值，不作为 §7.3 单请求回收判定；§7.3 判定采用独立子进程采样。",
    "",
    "## 证据索引",
    "",
    "- `PLAN-G6-FREEZE.txt`（采样前冻结 + 采样后 df 峰值附录）、`bench-list-{candidate,baseline}.txt`、`bin/SHA256SUMS.json`",
    "- `run_g6.py`、`analyze_g6.py`、`run_ttfb.py`、`build_equivalence.py`、`build_aa_report.py`、`build_performance_report.py`",
    "- `aa-noise-gate.txt`、`aa/`、`aa/diag-aa-attribution.txt`、`diag/run1/`、`diag/run2/`",
    "- `formal/`、`diag/`、`ttfb-three-metrics.txt`、`ttfb/samples.jsonl`",
    "- `equivalence.jsonl`、`equivalence-base.json`、`equivalence-cand.json`、`equivalence-resource-{base,cand}.log`",
    "- `summary.json`",
]
(EV / "PERFORMANCE.md").write_text("\n".join(L) + "\n")
print("written PERFORMANCE.md", len(L), "lines")
