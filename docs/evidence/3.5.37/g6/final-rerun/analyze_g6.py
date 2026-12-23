#!/usr/bin/env python3
"""G6 statistical analysis (Python stdlib only: exact Mann-Whitney + Holm).

Exact MW uses full enumeration of C(14,7)=3432 label assignments on doubled
midranks (tie-safe, exact; no scipy dependency).
P50/P95 on 7 samples use linear interpolation (type 7).
"""
import argparse
import itertools
import json
import math
import statistics
from pathlib import Path

EV = Path("/opt/data/cache/scratch/ml-3.5.36/repo/docs/evidence/3.5.37/g6/final-rerun")
ALPHA = 0.05
FORMAL_NAMES = [
    "BenchmarkAddSourceHostG6",
    "BenchmarkDockerCandidates300",
    "BenchmarkLegacyPerSourceSamples300",
    "BenchmarkRegistryCandidates300",
    "BenchmarkRegistryAnonymousCacheHit",
    "BenchmarkRegistryPrivateBypass",
    "BenchmarkReplicaTargetsFourReplicas",
    "BenchmarkG6RoundLifecycle100",
    "BenchmarkStreamBodySingleSourceNoHandover",
]
DIAG_BUDGETS = {
    "BenchmarkRecoveryOwnedWriteChunk": (120000, 1024, 2),
    "BenchmarkHandoverRingAppendAndCompare": (10000, 1024, 2),
    "BenchmarkProbeBufferAppendAndDrain": (20000, 131072, 2),
}


def doubled_midranks(vals):
    order = sorted(range(len(vals)), key=lambda i: vals[i])
    ranks = [0] * len(vals)
    i = 0
    while i < len(order):
        j = i + 1
        while j < len(order) and vals[order[j]] == vals[order[i]]:
            j += 1
        # 0-based tie group [i, j): midrank = (i+1 + j)/2, doubled = i + j + 1
        doubled = i + j + 1
        for k in range(i, j):
            ranks[order[k]] = doubled
        i = j
    return ranks


def mw_exact(x, y, alternative="two-sided"):
    """x = candidate/treatment, y = baseline/reference. 'greater' = x slower."""
    n, m = len(x), len(y)
    if n == 0 or m == 0:
        raise ValueError("empty sample")
    r = doubled_midranks(list(x) + list(y))
    u2_obs = sum(r[:n]) - n * (n + 1)  # 2*U of group x (ranks in original x+y order)
    mu2 = n * m
    r.sort()
    total = 0
    counts = {}
    for idx in itertools.combinations(range(n + m), n):
        u2 = sum(r[i] for i in idx) - n * (n + 1)
        counts[u2] = counts.get(u2, 0) + 1
        total += 1
    if alternative == "greater":
        hits = sum(c for u2, c in counts.items() if u2 >= u2_obs)
    elif alternative == "less":
        hits = sum(c for u2, c in counts.items() if u2 <= u2_obs)
    elif alternative == "two-sided":
        hits = sum(c for u2, c in counts.items() if abs(u2 - mu2) >= abs(u2_obs - mu2))
    else:
        raise ValueError(alternative)
    return hits / total, u2_obs / 2.0, n * m / 2.0


def holm(pvals, alpha=ALPHA):
    """Return dict index -> (p_adj, reject) under Holm step-down."""
    m = len(pvals)
    order = sorted(range(m), key=lambda i: pvals[i])
    out = {}
    running = 0.0
    for pos, i in enumerate(order):
        val = min(1.0, (m - pos) * pvals[i])
        running = max(running, val)
        out[i] = (running, running < alpha)
    return out


def pct(sorted_vals, q):
    n = len(sorted_vals)
    pos = (n - 1) * q
    lo = math.floor(pos)
    hi = math.ceil(pos)
    frac = pos - lo
    return sorted_vals[lo] + frac * (sorted_vals[hi] - sorted_vals[lo])


def median(sorted_vals):
    return pct(sorted_vals, 0.5)


def load_samples(phase):
    p = EV / phase / "samples.jsonl"
    if not p.exists():
        return []
    return [json.loads(line) for line in p.read_text().splitlines() if line.strip()]


def split(samples, benchmark, label_a, label_b):
    a = [s for s in samples if s["benchmark"] == benchmark and s["tag"].split()[2] == label_a]
    b = [s for s in samples if s["benchmark"] == benchmark and s["tag"].split()[2] == label_b]
    return a, b


def metric_gates(x, y, label_x="cand", label_y="base"):
    """Return per-metric gate results: x vs y (x = candidate or copy a)."""
    nx = sorted(s["ns_op"] for s in x)
    ny = sorted(s["ns_op"] for s in y)
    bx = sorted(s["B_op"] for s in x)
    by = sorted(s["B_op"] for s in y)
    ax = sorted(s["allocs_op"] for s in x)
    ay = sorted(s["allocs_op"] for s in y)
    p50_x, p50_y = pct(nx, 0.5), pct(ny, 0.5)
    p95_x, p95_y = pct(nx, 0.95), pct(ny, 0.95)
    mb_x, mb_y = median(bx), median(by)
    ma_x, ma_y = median(ax), median(ay)
    ns_rel = (p50_x - p50_y) / p50_y if p50_y else float("inf")
    b_rel = (mb_x - mb_y) / mb_y if mb_y else (0.0 if mb_x == 0 else float("inf"))
    return {
        "ns_p50": p50_x, "ns_p50_ref": p50_y, "ns_p95": p95_x, "ns_p95_ref": p95_y,
        "ns_p50_rel_diff": ns_rel, "ns_gate_ok": abs(ns_rel) <= 0.05,
        "B_median": mb_x, "B_median_ref": mb_y, "B_median_rel_diff": b_rel,
        "B_gate_ok": abs(b_rel) <= 0.01,
        "allocs_median": ma_x, "allocs_median_ref": ma_y,
        "allocs_gate_ok": ma_x == ma_y,
    }


def analyze_aa():
    samples = load_samples("aa")
    rows = []
    for name in FORMAL_NAMES:
        a, b = split(samples, name, "a", "b")
        if len(a) != 7 or len(b) != 7:
            rows.append({"benchmark": name, "error": f"insufficient samples a={len(a)} b={len(b)}", "pass": False})
            continue
        p, U, mu = mw_exact([s["ns_op"] for s in a], [s["ns_op"] for s in b], "two-sided")
        g = metric_gates(a, b, "a", "b")
        rows.append({
            "benchmark": name, "n": [len(a), len(b)], "ns_mw_two_sided_p": p, "U": U, "mu": mu,
            **g, "pass": False,
        })
    valid = [i for i, r in enumerate(rows) if "error" not in r]
    pvals = [rows[i]["ns_mw_two_sided_p"] for i in valid]
    h = holm(pvals)
    for pos, i in enumerate(valid):
        p_adj, reject = h[pos]
        r = rows[i]
        r["ns_holm_p"] = p_adj
        r["ns_significant"] = reject
        r["pass"] = (not reject) and r["ns_gate_ok"] and r["B_gate_ok"] and r["allocs_gate_ok"]
    n_pass = sum(1 for r in rows if r.get("pass"))
    verdict = "PASS" if n_pass == len(FORMAL_NAMES) else "INCONCLUSIVE"
    return {"verdict": verdict, "n_pass": n_pass, "n_total": len(FORMAL_NAMES), "rows": rows}


def analyze_formal(aa_verdict):
    samples = load_samples("formal")
    rows = []
    for name in FORMAL_NAMES:
        cand, base = split(samples, name, "cand", "base")
        if len(cand) != 7 or len(base) != 7:
            rows.append({"benchmark": name, "error": f"insufficient samples cand={len(cand)} base={len(base)}", "fail": True})
            continue
        entry = {"benchmark": name, "n": [len(cand), len(base)]}
        for metric in ("ns_op", "B_op", "allocs_op"):
            p, U, mu = mw_exact([s[metric] for s in cand], [s[metric] for s in base], "greater")
            entry[f"{metric}_mw_greater_p"] = p
            entry[f"{metric}_U"] = U
        entry["gates"] = metric_gates(cand, base)
        rows.append(entry)
    valid = [i for i, r in enumerate(rows) if "error" not in r]
    keys = ["ns_op", "B_op", "allocs_op"]
    p_all = [rows[i][f"{k}_mw_greater_p"] for i in valid for k in keys]
    h_all = holm(p_all)
    h_metric = {k: holm([rows[i][f"{k}_mw_greater_p"] for i in valid]) for k in keys}
    for pos, i in enumerate(valid):
        r = rows[i]
        gate = r["gates"]
        r["tests"] = {}
        for ki, k in enumerate(keys):
            idx = pos * len(keys) + ki
            p_adj, reject = h_all[idx]
            _, reject_m = h_metric[k][pos]
            r["tests"][k] = {
                "p_raw": r[f"{k}_mw_greater_p"],
                "p_holm_all27": p_adj,
                "significant_all27": reject,
                "significant_per_metric": reject_m,
            }
        r["numeric_gate_fail"] = not (gate["ns_gate_ok"] and gate["B_gate_ok"] and gate["allocs_gate_ok"])
        r["significant_fail"] = any(t["significant_all27"] for t in r["tests"].values())
        r["fail"] = r["numeric_gate_fail"] or r["significant_fail"]
    if aa_verdict != "PASS":
        verdict = "INCONCLUSIVE"
    elif any(r.get("fail") for r in rows):
        verdict = "FAIL"
    else:
        verdict = "PASS"
    return {"verdict": verdict, "n_tests_holm": len(p_all), "rows": rows}


def analyze_diag():
    # §8.2 allows one whole-round rerun on A/A out-of-band; both runs archived.
    # Final evaluation uses the single full rerun (all 3 diagnostics, 7 rounds).
    rerun = EV / "diag/run2/samples.jsonl"
    samples = load_samples("diag/run2") if rerun.exists() else load_samples("diag")
    rows = []
    for name, (bns, bb, ba) in DIAG_BUDGETS.items():
        a, b = split(samples, name, "a", "b")
        if len(a) != 7 or len(b) != 7:
            rows.append({"benchmark": name, "error": f"insufficient samples a={len(a)} b={len(b)}", "pass": False})
            continue
        p, U, mu = mw_exact([s["ns_op"] for s in a], [s["ns_op"] for s in b], "two-sided")
        g = metric_gates(a, b, "a", "b")
        all_s = a + b
        max_ns = max(s["ns_op"] for s in all_s)
        max_b = max(s["B_op"] for s in all_s)
        max_a = max(s["allocs_op"] for s in all_s)
        budget = {
            "ns_op": bns, "B_op": bb, "allocs_op": ba,
            "max_ns_op": max_ns, "max_B_op": max_b, "max_allocs_op": max_a,
            "ok": max_ns <= bns and max_b <= bb and max_a <= ba,
        }
        rows.append({
            "benchmark": name, "n": [len(a), len(b)], "ns_mw_two_sided_p": p, "U": U, "mu": mu,
            **g, "budget": budget, "pass": False,
        })
    valid = [i for i, r in enumerate(rows) if "error" not in r]
    h = holm([rows[i]["ns_mw_two_sided_p"] for i in valid])
    for pos, i in enumerate(valid):
        r = rows[i]
        p_adj, reject = h[pos]
        r["ns_holm_p"] = p_adj
        r["ns_significant"] = reject
        r["aa_ok"] = (not reject) and r["ns_gate_ok"] and r["B_gate_ok"] and r["allocs_gate_ok"]
        r["pass"] = r["aa_ok"] and r["budget"]["ok"]
    verdict = "PASS" if all(r.get("pass") for r in rows) and len(rows) == len(DIAG_BUDGETS) else "FAIL"
    return {"verdict": verdict, "rows": rows}


def read_external_results():
    """Read TTFB / equivalence verdicts recorded by their evidence files."""
    out = {}
    ttfb = EV / "ttfb-three-metrics.txt"
    if ttfb.exists():
        txt = ttfb.read_text()
        for key in ("TTFB_VERDICT", "TTFB_T18_STREAMING"):
            for line in txt.splitlines():
                if line.startswith(key + "="):
                    out[key] = line.split("=", 1)[1].strip()
    eq = EV / "equivalence.jsonl"
    if eq.exists():
        lines = [json.loads(l) for l in eq.read_text().splitlines() if l.strip()]
        out["EQUIV_ITEMS"] = len(lines)
        out["EQUIV_VERDICT"] = "PASS" if all(x.get("pass") for x in lines) and len(lines) == 8 else "FAIL"
    return out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", default=str(EV / "summary.json"))
    args = ap.parse_args()
    aa = analyze_aa()
    formal = analyze_formal(aa["verdict"])
    diag = analyze_diag()
    ext = read_external_results()
    diag_verdict = diag["verdict"]
    for k in ("TTFB_VERDICT", "TTFB_T18_STREAMING", "EQUIV_VERDICT"):
        v = ext.get(k)
        if v == "FAIL" or (k == "TTFB_T18_STREAMING" and v == "REGRESSION"):
            diag_verdict = "FAIL"
        elif v in (None, "INCONCLUSIVE", "PENDING") and diag_verdict != "FAIL":
            diag_verdict = "INCONCLUSIVE"
    verdicts = [aa["verdict"], formal["verdict"], diag_verdict]
    overall = "PASS" if all(v == "PASS" for v in verdicts) else (
        "FAIL" if "FAIL" in verdicts else "INCONCLUSIVE"
    )
    result = {
        "taskbook_sha256": "f986db513cdd768aac746c5b14721658a2d5a8f51a548439824be2413630e66d",
        "taskbook_revision": "R0.3",
        "rerun_scope": "R0.3 §8.2 single controlled whole-round rerun (NOISE_ATTRIBUTED_CANDIDATE)",
        "working_head": "ec116231857f829684645b02a349acce7a73a3db",
        "candidate": "6c5a4974d35e333538f281367924ca8b57c11106",
        "baseline": "fb25614fcc21b2d0c8a5a06c8cbe3cf1e2bd8f9f",
        "fixture_sha256": "6fd7b8d60f3be08c7a9afcc8526fe7e12d3b1d82166f968e05e8e6b401f0ffff",
        "method": {
            "rounds": 7, "holm_alpha": 0.05, "mw": "exact enumeration of C(14,7) label assignments on doubled midranks",
            "percentile": "7-sample linear interpolation (type 7)",
            "formal_alternative": "one-sided candidate slower for ns_op, B_op, allocs_op; Holm across 27 tests",
            "numeric_gates": "ns/op P50 rel diff <=5%, B/op median rel diff <=1%, allocs/op median equal; OR with MW => FAIL",
        },
        "conclusions": {
            "aa_noise_gate": aa["verdict"],
            "formal_comparison": formal["verdict"],
            "diagnostics_ttfb_equivalence": diag_verdict,
        },
        "g6_verdict": overall,
        "aa": aa, "formal": formal, "diagnostics": diag, "external": ext,
    }
    Path(args.out).write_text(json.dumps(result, indent=2, ensure_ascii=False) + "\n")
    print(json.dumps({
        "conclusions": result["conclusions"], "g6_verdict": overall,
        "aa_pass": f"{aa['n_pass']}/{aa['n_total']}",
        "formal_fail": [r["benchmark"] for r in formal["rows"] if r.get("fail")],
        "diag_pass": [r["benchmark"] for r in diag["rows"] if r.get("pass")],
        "external": ext,
    }, indent=2, ensure_ascii=False))


if __name__ == "__main__":
    main()
