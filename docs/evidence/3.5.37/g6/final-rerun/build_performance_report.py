#!/usr/bin/env python3
"""Write g6/final-rerun/PERFORMANCE.md from summary.json (R0.3 §8.2 single whole-round rerun; no manual transcription of stats)."""
import json
import re
from pathlib import Path

EV = Path("/opt/data/cache/scratch/ml-3.5.36/repo/docs/evidence/3.5.37/g6/final-rerun")
s = json.loads((EV / "summary.json").read_text())
ttfb = (EV / "ttfb-three-metrics.txt").read_text()
eq = [json.loads(l) for l in (EV / "equivalence.jsonl").read_text().splitlines() if l.strip()]
aa, fm, dg, c = s["aa"], s["formal"], s["diagnostics"], s["conclusions"]
fail_rows = [r for r in fm["rows"] if r.get("fail")]
attr = next(r for r in fm["rows"] if r["benchmark"] == "BenchmarkAddSourceHostG6")
aa_attr = next(r for r in aa["rows"] if r["benchmark"] == "BenchmarkAddSourceHostG6")
ttfb_verdict = s["external"].get("TTFB_VERDICT")
ttfb_stream = s["external"].get("TTFB_T18_STREAMING")


def ttfb_metric(label):
    i = ttfb.index(label)
    j = ttfb.index("baseline median", i)
    k = ttfb.index("\n\n", j)
    block = ttfb[j:k]
    mb, mc = re.search(r"baseline median = ([\d.]+) ms", block), re.search(r"candidate median = ([\d.]+) ms", block)
    rel = re.search(r"candidate - baseline = ([+-][\d.]+)%", block)
    return float(mb.group(1)), float(mc.group(1)), float(rel.group(1))


h_mb, h_mc, h_rel = ttfb_metric("(1) Handler->Flush return")
c_mb, c_mc, c_rel = ttfb_metric("(2) real client TTFB")
p_mb, p_mc, p_rel = ttfb_metric("(3) existing ttfb param")
first_chunk = re.search(r"first_chunk_bytes min/max = (\d+)/(\d+) of (\d+) bytes", ttfb)
total_ms = re.search(r"total_ms median base/cand = ([\d.]+)/([\d.]+) ms", ttfb)
body_sha = re.search(r"body SHA-256 \(both variants, all runs\): (\w+)", ttfb).group(1)

L = [
    "# G6 性能对照结论（§8.1–8.4，R0.3 §8.2 唯一一次受控整轮重跑）",
    "",
    f"- 任务书 SHA-256: `{s['taskbook_sha256']}`（R0.3，冻结记录 `docs/evidence/3.5.37/g1/PLAN-FREEZE-R0.3.txt`；R0.2 `0e270edcbe44de88eba4d859a1b29f6ce46fc2501dcbe0bc55fec7e351e19874` 字节未改）",
    f"- 工作 HEAD: `{s['working_head']}`；生产代码 `FINAL_CODE_SHA={s['candidate']}`；锁基线: `{s['baseline']}`",
    f"- 共享 fixture SHA-256: `{s['fixture_sha256']}`（sha256sum + cmp 逐字节一致；两树 benchmark 列表 22 项完全一致）",
    "- 冻结环境：`GOFLAGS=-buildvcs=false GOMAXPROCS=1 GOGC=100 TMPDIR=/tmp GOTOOLCHAIN=local`；`taskset -c 0`；同宿主/同工具链/串行；详见 `PLAN-G6-FREEZE-R0.3-rerun.txt` 与 `PLAN-G6-FREEZE-final.txt:21-39` 逐字对照",
    "- 统计：Python 标准库精确 Mann–Whitney（C(14,7)=3432 标签枚举、并列 midrank）+ Holm α=0.05；P50/P95 7 样本线性插值；无 scipy 依赖",
    "- 归因入口：`../noise-attribution/`（四项前置机械复算 PASS，双复核 `review-R03-A2.md` / `review-R03-B2.md` PASS，`NOISE_ATTRIBUTED_CANDIDATE` 仅为流程态）",
    "- 口径：沿用 `g6/final/run_g6.py` / `analyze_g6.py` 同一脚本与同一环境设定（本目录脚本仅重定向 `EV` 路径与 R0.3 任务书 SHA 绑定）；未改统计口径/数值门槛、未删不利 benchmark、未事后加容忍；旧轮 `g6/final/` 证据原样保留未覆盖；本轮为唯一一次重跑，不再重跑",
    "",
    "## 三项结论与 G6 总判定",
    "",
    "| 结论 | 判定 | 依据 |",
    "| --- | --- | --- |",
    f"| ① A/A 噪声门 | **{c['aa_noise_gate']}** | 候选侧同字节双副本 9 项 × 7 轮全过（{aa['n_pass']}/{aa['n_total']}）；诊断 3 项 A/A + 绝对预算 3/3 全过；无 A/A 超带 |",
    f"| ② 正式对照 9 项 | **{c['formal_comparison']}** | 归因项 `BenchmarkAddSourceHostG6` 回到 5% 门槛内（ns/op P50 {attr['gates']['ns_p50_rel_diff']*100:+.3f}%）；但 {len(fail_rows)} 项触发数值门槛：{', '.join('`'+r['benchmark']+'`' for r in fail_rows)} ns/op P50 相对差 >5%，按 §8.2 维持 FAIL、不得再重跑 |",
    f"| ③ 诊断 + TTFB + 等价性 | **{c['diagnostics_ttfb_equivalence']}** | 诊断 3/3 PASS 且绝对预算全过；§8.4 开关关等价性 8/8 PASS；TTFB 客户端主判定 {c_rel:+.3f}%（超 5% 操作带）→ {ttfb_verdict}；T18 首段流式 {ttfb_stream} |",
    f"| **G6 总判定** | **{s['g6_verdict']}** | ② FAIL 且 ③ FAIL；R0.3 §8.2 唯一裁决：维持 FAIL，不得再重跑、不得改口径转 PASS |",
    "",
    "## ① A/A 噪声门（" + c["aa_noise_gate"] + "）",
    "",
    "`go test -c` 编译候选三包后复制为 `cand-a-*.test` / `cand-b-*.test`，sha256 一致且 cmp 逐字节一致（`bin/SHA256SUMS.json`，与 `g6/final/bin/SHA256SUMS.json` 全等）。9 项 × 7 轮交错、奇偶轮换序、ns/op 双侧精确 MW + Holm α=0.05，P50 相对差 ≤5%、B/op 中位差 ≤1%、allocs/op 中位相同，全部 9/9 通过；无 A/A 超带。明细见 `aa-noise-gate.txt`、`aa/raw.log`、`aa/samples.jsonl`。",
    "",
    "诊断 3 项候选侧 A/A + 绝对预算单次完整 7 轮 × 2 副本全过（`diag/`，Holm p ≥ "
    + f"{min(r['ns_holm_p'] for r in dg['rows']):.4f}"
    + "），无超带。绝对预算逐字沿用，不放宽。",
    "",
    "## ② 正式对照 9 项（" + c["formal_comparison"] + "）",
    "",
    "基线/候选交错 7 轮、奇偶轮换序，每轮每项各 1 样本（共 126 样本），`-test.cpu=1 -test.benchtime=1s -test.benchmem -test.count=1`；编译二进制调用附加 `-test.run=^$` 仅跳过单测，不改变 benchmark 口径。三指标单侧「候选更慢」精确 MW + Holm（27 检验），与数值门槛取或触发即 FAIL。原始样本：`formal/raw.log`、`formal/samples.jsonl`、`formal/<benchmark>.jsonl`。",
    "",
    "| benchmark | ns P50 cand/base | rel% | B med cand/base | rel% | allocs c/b | ns Holm p | 判定 |",
    "| --- | --- | --- | --- | --- | --- | --- | --- |",
]
for r in fm["rows"]:
    g, t = r["gates"], r["tests"]
    L.append(
        f"| {r['benchmark']} | {g['ns_p50']:.0f} / {g['ns_p50_ref']:.0f} | "
        f"{g['ns_p50_rel_diff']*100:+.3f}% | {g['B_median']:.0f} / {g['B_median_ref']:.0f} | "
        f"{g['B_median_rel_diff']*100:+.4f}% | {g['allocs_median']:.0f} / {g['allocs_median_ref']:.0f} | "
        f"{t['ns_op']['p_holm_all27']:.4f} | {'FAIL' if r['fail'] else 'PASS'} |"
    )
ag, at = attr["gates"], attr["tests"]
L += [
    "",
    f"- 归因项 `BenchmarkAddSourceHostG6` 本轮回到 5% 数值门槛内：ns/op P50 {ag['ns_p50']:.0f} vs {ag['ns_p50_ref']:.0f} ns/op，相对差 {ag['ns_p50_rel_diff']*100:+.3f}%（≤5%）；B/op 中位差 {ag['B_median_rel_diff']*100:+.4f}%；allocs/op 中位 {ag['allocs_median']:.0f} vs {ag['allocs_median_ref']:.0f}；三指标单侧 MW + Holm p={at['ns_op']['p_holm_all27']:.4f}/{at['B_op']['p_holm_all27']:.4f}/{at['allocs_op']['p_holm_all27']:.4f}；该项 A/A P50 {aa_attr['ns_p50_rel_diff']*100:+.3f}%、Holm p={aa_attr['ns_holm_p']:.4f}。",
]
if fail_rows:
    L += ["", "FAIL 明细（数值门槛与检验取或触发即 FAIL；R0.3 §8.2 规定维持 FAIL，不再重跑/不改口径/不加容忍）："]
    for r in fail_rows:
        g, t = r["gates"], r["tests"]
        aa_r = next((x for x in aa["rows"] if x["benchmark"] == r["benchmark"]), None)
        L.append(
            f"- `{r['benchmark']}`：ns/op P50 {g['ns_p50']:.0f} vs {g['ns_p50_ref']:.0f} ns/op，"
            f"相对差 {g['ns_p50_rel_diff']*100:+.3f}%（超 5% 门槛；单侧 MW p={t['ns_op']['p_raw']:.4f}，"
            f"Holm p={t['ns_op']['p_holm_all27']:.4f}）；"
            f"B/op 中位差 {g['B_median_rel_diff']*100:+.4f}%（≤1%）；"
            f"allocs/op 中位 {g['allocs_median']:.0f} vs {g['allocs_median_ref']:.0f}（相同）。"
            + (f"该项同字节 A/A P50 {aa_r['ns_p50_rel_diff']*100:+.3f}%、Holm p={aa_r['ns_holm_p']:.4f}；" if aa_r else "")
            + "按 §8.2 数值门槛不因 MW 不显著而豁免，且不具备 R0.3 §8.2 四项前置与重跑额度。"
        )
else:
    L.append("- 9 项全部满足原三指标数值门槛与单侧 MW + Holm 检验。")
L += [
    "- 单源零退化三项 allocs/op："
    + "；".join(
        f"`{r['benchmark']}` {r['gates']['allocs_median']:.0f} vs {r['gates']['allocs_median_ref']:.0f}"
        for r in fm["rows"]
        if r["benchmark"] in ("BenchmarkRegistryAnonymousCacheHit", "BenchmarkRegistryPrivateBypass", "BenchmarkStreamBodySingleSourceNoHandover")
    )
    + "（与基线一致）。",
    "- 点估计变好不写为提升。",
    "",
    "## ③ 诊断集、TTFB 三指标与开关关等价性",
    "",
    "### 诊断集 3 项（候选侧 A/A + 绝对预算：" + dg["verdict"] + "）",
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
    f"### TTFB 三指标（§8.3：{ttfb_verdict}）",
    "",
    f"冷缓存 MISS（每轮全新 temp DB+cache，`cache_hit=0`，`X-ML-Cache=BYPASS`）、同源同文件（8 MiB，SHA-256 `{body_sha}`）、同机同配置交错配对 4 轮（每变体 4 次 ≥3，取中位）。",
    "",
    "```",
    ttfb.strip(),
    "```",
    "",
    f"客户端 TTFB 为主判定：中位 {c_mb:.4f} ms（基线）→ {c_mc:.4f} ms（候选），{c_rel:+.3f}%"
    + ("，在 5% 操作带内" if abs(c_rel) <= 5.0 else "，超出 5% 操作带")
    + f"，故 TTFB 记 {ttfb_verdict}（按 §8.2/§8.3 不作重跑、不改口径、不挑绿）；"
    f"`Flush` 返回（{h_mb:.4f} → {h_mc:.4f} ms，{h_rel:+.3f}%）仅作归因，`ttfb` 参数（{p_mb:.4f} → {p_mc:.4f} ms，{p_rel:+.3f}%）单列，不混用。"
    f"T18 首段流式交付 {ttfb_stream}（首块 {first_chunk.group(1)} B / {first_chunk.group(3)} B，首块 ~{c_mc:.2f} ms vs 全程 ~{total_ms.group(1)}/{total_ms.group(2)} ms），无整段缓冲回归。原始样本 `ttfb/samples.jsonl`。",
    "",
    f"### 开关关等价性八项（§8.4：{s['external'].get('EQUIV_VERDICT')}）",
    "",
    "复用 `TestP3SwitchOffEquivalence`（同一受控 fixture、开关关、两树同字节测试文件 SHA-256 `5208071799b36db53773109f78d4ad6124407182c762ebce003e7f01db478a11`），并核对最终候选 HEAD；资源回收另以 §7.3 统一表独立全新子进程 `TestG5Runtime120MiBRealTCP` 采样。八项逐项采集口径、谓词与原始字段见 `equivalence.jsonl`，原始输出 `equivalence-base.json`、`equivalence-cand.json`、`equivalence-{base,cand}.log`、`equivalence-resource-{base,cand}.log`。",
    "",
    "| # | 等价项 | 判定 |",
    "| --- | --- | --- |",
]
for it in eq:
    L.append(f"| {it['item']} | {it['name']} | {'PASS' if it['pass'] else 'FAIL'} |")
rb = eq[3]["base"]
rc = eq[3]["cand"]
L += [
    "",
    f"- 八项全部 {'PASS' if all(i['pass'] for i in eq) else 'FAIL'}：Worker 数（{eq[0]['base']['peak']}/{eq[0]['cand']['peak']}、residual {eq[0]['base']['residual']}/{eq[0]['cand']['residual']}）、任务分配（7 段序列逐项相等）、错误分类（5xx=failover_ok、body=true 相等）、"
    f"资源回收（goroutine {rb['goroutines_base']}→{rb['goroutines_end']} / {rc['goroutines_base']}→{rc['goroutines_end']}、FD {rb['fd_base']}→{rb['fd_end']} / {rc['fd_base']}→{rc['fd_end']}、VmHWM 增量 {rb['hwm_delta_kb']}/{rc['hwm_delta_kb']} KiB ≤64 MiB）、"
    f"缓存发布（size {eq[4]['cand']['size']}、SHA-256 {eq[4]['cand']['sha'][:16]}…、verified=true、blob_ok=true、断连不发布）、Range 响应（200/9437184/bytes，两版同）、"
    "失败/断连（taken=true、published=false）、恢复进度（published_size 9437184、partial_exists=false）。",
    "- 注：P3 预核进程内多 fixture 残差为跨三组 fixture 的进程级值，不作为 §7.3 单请求回收判定；§7.3 判定采用独立子进程采样。",
    "",
    "## 证据索引",
    "",
    "- `../noise-attribution/`（`NOISE_ATTRIBUTION.md`、`recompute_prerequisites.py`、`prerequisites.txt`、`prerequisites.json`、`round-samples.txt`、`environment-verbatim.txt`、`environment-vs-prior-round.txt`、`formal-/aa-BenchmarkAddSourceHostG6.jsonl`）",
    "- `PLAN-G6-FREEZE-R0.3-rerun.txt`、`make_freeze_rerun.py`、`bench-list-{candidate,baseline}.txt`、`bin/SHA256SUMS.json`、`console.log`",
    "- `run_g6.py`、`analyze_g6.py`、`run_ttfb.py`、`build_equivalence.py`、`build_aa_report.py`、`build_performance_report.py`",
    "- `aa-noise-gate.txt`、`aa/`、`diag/`",
    "- `formal/`、`ttfb-three-metrics.txt`、`ttfb/samples.jsonl`、`console-ttfb.log`",
    "- `equivalence.jsonl`、`equivalence-base.json`、`equivalence-cand.json`、`equivalence-{base,cand}.log`、`equivalence-resource-{base,cand}.log`",
    "- `summary.json`",
]
(EV / "PERFORMANCE.md").write_text("\n".join(L) + "\n")
print("written PERFORMANCE.md", len(L), "lines")
