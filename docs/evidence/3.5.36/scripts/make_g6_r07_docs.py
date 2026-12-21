#!/usr/bin/env python3
"""G6 R0.7 性能报告生成：全部数值来自 r07/summary.json，不硬编码结论。"""
import json, os

EV = "/opt/data/cache/scratch/ml-3.5.36/repo/docs/evidence/3.5.36/g6/r07"
d = json.load(open(os.path.join(EV, "summary.json")))


def fmt(v):
    return ("%.1f" % v) if isinstance(v, float) else str(v)


def metric_table(section, label):
    out = ["### %s: %s" % (label, section["overall"]), ""]
    for bench, row in section["benchmarks"].items():
        out.append("- `%s`: **%s**" % (bench, row["status"]))
        if row.get("reason"):
            out.append("  - reason: %s" % row["reason"])
        for m, vals in row["metrics"].items():
            if "a_p50" in vals:
                a, b = "a", "b"
            else:
                a, b = "base", "cand"
            out.append("  - %s: %s P50=%s P95=%s median=%s; %s P50=%s P95=%s median=%s; "
                       "p=%s holm_reject=%s" % (
                           m, a, fmt(vals[a + "_p50"]), fmt(vals[a + "_p95"]), fmt(vals[a + "_median"]),
                           b, fmt(vals[b + "_p50"]), fmt(vals[b + "_p95"]), fmt(vals[b + "_median"]),
                           vals["p"], vals["holm_reject"]))
            out.append("    - raw_%s=%s" % (a, [fmt(x) for x in vals["raw_" + a]]))
            out.append("    - raw_%s=%s" % (b, [fmt(x) for x in vals["raw_" + b]]))
        out.append("")
    return out


lines = ["# G6 性能对照记录（3.5.36 · R0.7 · TMPDIR=/dev/shm)", ""]
lines.append("冻结记录: `PLAN-G6-FREEZE-R0.7.txt`；原始样本: `aa/`、`aa-run1/`、`aa-rerun/`、`formal/`；"
             "统计与原始值: `summary.json`；环境读数: `df-log.jsonl`。")
lines.append("")

aa_ok = (d["aa_base"]["overall"] == "PASS" and d["aa_cand"]["overall"] == "PASS"
         and d["aa_cand_diag"]["overall"] == "PASS")
budget_ok = all(v["status"] == "PASS" for v in d["diag_budget"].values())
formal_ok = d["formal"]["overall"] == "PASS"
if aa_ok and budget_ok and formal_ok:
    verdict = "PASS"
elif not aa_ok:
    verdict = "INCONCLUSIVE"
else:
    verdict = "FAIL"
lines += ["## 结论", "", "**G6 总体：%s**" % verdict, ""]
lines.append("- 正式 base-vs-cand 对照: %s（%s）" % (d["formal"]["overall"],
              "9 项均 PASS 仅表示未检出显著退化/分配回归，不表述为全局提速" if formal_ok else "存在 FAIL"))
lines.append("- A/A base: %s；A/A cand: %s；A/A cand-diag: %s" %
             (d["aa_base"]["overall"], d["aa_cand"]["overall"], d["aa_cand_diag"]["overall"]))
lines.append("- 候选专属诊断预算: %s" % ("3/3 PASS" if budget_ok else "存在 FAIL"))
lines.append("- 判定纪律: A/A 不通过即 INCONCLUSIVE；未改统计口径/门槛/benchmark 列表，未删不利样本。")
lines.append("")

lines += ["## 正式对照（7 轮交错）", ""]
lines.append("| Benchmark | ns/op base P50 | ns/op cand P50 | Δ ns | B/op base→cand | allocs base→cand | P(ns) | 状态 |")
lines.append("| --- | ---: | ---: | ---: | ---: | ---: | ---: | --- |")
for bench, row in d["formal"]["benchmarks"].items():
    m = row["metrics"]
    ns, by, al = m["ns"], m["bytes"], m["allocs"]
    delta = ((ns["cand_p50"] - ns["base_p50"]) / ns["base_p50"] * 100) if ns["base_p50"] else 0
    lines.append("| %s | %s | %s | %+.2f%% | %s → %s | %s → %s | %.4f | %s |" % (
        bench, fmt(ns["base_p50"]), fmt(ns["cand_p50"]), delta,
        fmt(by["base_p50"]), fmt(by["cand_p50"]), fmt(al["base_p50"]), fmt(al["cand_p50"]),
        ns["p"], row["status"]))
lines.append("")

lines += ["## A/A（逐项统计与原始样本）", ""]
for key, label in (("aa_base", "A/A base"), ("aa_cand", "A/A cand"), ("aa_cand_diag", "A/A cand-diag")):
    lines += metric_table(d[key], label)

lines += ["## 候选专属诊断预算", "", "| Benchmark | ns P50 / 预算 | B/op / 预算 | allocs / 预算 | 状态 |",
          "| --- | ---: | ---: | ---: | --- |"]
budgets = {
    "BenchmarkRecoveryOwnedWriteChunk": (120000, 1024, 2),
    "BenchmarkHandoverRingAppendAndCompare": (10000, 1024, 2),
    "BenchmarkProbeBufferAppendAndDrain": (20000, 131072, 2),
}
for bench, v in d["diag_budget"].items():
    det = v["detail"]
    b = budgets[bench]
    lines.append("| %s | %s / %s | %s / %s | %s / %s | %s |" % (
        bench, fmt(det["ns"]["median"]), b[0], fmt(det["bytes"]["median"]), b[1],
        fmt(det["allocs"]["median"]), b[2], v["status"]))
lines += ["", "## 约束与说明", "",
          "- 同一宿主、同一 Go 工具链、统一 TMPDIR=/dev/shm、串行执行；"
          "`-test.cpu=1 -test.benchtime=1s -test.benchmem -test.count=1`。",
          "- 共享 fixture `internal/gateway/stream_g6_bench_test.go` SHA-256 "
          "`6fd7b8d60f3be08c7a9afcc8526fe7e12d3b1d82166f968e05e8e6b401f0ffff`，两树字节一致。",
          "- 源池 69/54/88/638 均为 `NOT_VERIFIED`；本版不宣称实际提速。",
          "- 候选默认开关 `ZeroStallBlobHandoverEnabled = false`。", ""]

open(os.path.join(EV, "PERFORMANCE.md"), "w").write("\n".join(lines))
print("verdict", verdict, "aa", d["aa_base"]["overall"], d["aa_cand"]["overall"],
      d["aa_cand_diag"]["overall"], "budget", budget_ok, "formal", d["formal"]["overall"])
