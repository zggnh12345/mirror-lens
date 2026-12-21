#!/usr/bin/env python3
import json, math, os, re, sys
from itertools import combinations

EV = "/opt/data/cache/scratch/ml-3.5.36/repo/docs/evidence/3.5.36/g6/r07"
BUDGETS = {
    "BenchmarkRecoveryOwnedWriteChunk": {"ns": 120000, "bytes": 1024, "allocs": 2},
    "BenchmarkHandoverRingAppendAndCompare": {"ns": 10000, "bytes": 1024, "allocs": 2},
    "BenchmarkProbeBufferAppendAndDrain": {"ns": 20000, "bytes": 131072, "allocs": 2},
}

def parse_file(path):
    records = []
    if not os.path.exists(path):
        return records
    title = None
    cmd = None
    with open(path) as f:
        for line in f:
            line = line.rstrip("\n")
            if line.startswith("=== ") and line.endswith(" ==="):
                title = line[4:-4]
                cmd = ""
            elif line.startswith("cmd: "):
                cmd = line[5:]
            elif line.startswith("Benchmark"):
                parts = line.split()
                name = parts[0]
                vals = {}
                for i, tok in enumerate(parts):
                    if tok == "ns/op" and i >= 1:
                        vals["ns"] = float(parts[i-1])
                    elif tok == "B/op" and i >= 1:
                        vals["bytes"] = float(parts[i-1])
                    elif tok == "allocs/op" and i >= 1:
                        vals["allocs"] = float(parts[i-1])
                records.append({"title": title, "cmd": cmd, "bench": name, "vals": vals})
    return records

def median(xs):
    s = sorted(xs)
    return s[len(s)//2] if len(s) % 2 else (s[len(s)//2-1] + s[len(s)//2]) / 2.0

def percentile(xs, p):
    s = sorted(xs)
    if len(s) == 1:
        return s[0]
    pos = (len(s) - 1) * p
    lo = int(math.floor(pos))
    hi = int(math.ceil(pos))
    if lo == hi:
        return s[lo]
    return s[lo] + (s[hi] - s[lo]) * (pos - lo)

def ranks(vals):
    order = sorted(range(len(vals)), key=lambda i: vals[i])
    r = [0.0] * len(vals)
    i = 0
    while i < len(vals):
        j = i
        while j + 1 < len(vals) and vals[order[j+1]] == vals[order[i]]:
            j += 1
        avg = (i + j) / 2.0 + 1.0
        for k in range(i, j + 1):
            r[order[k]] = avg
        i = j + 1
    return r

def mw_exact(a, b, alternative="two-sided"):
    allv = list(a) + list(b)
    rr = ranks(allv)
    ra = rr[:len(a)]
    obs = sum(ra)
    n = len(a)
    combos = list(combinations(range(n + len(b)), n))
    sums = [sum(rr[i] for i in c) for c in combos]
    eps = 1e-9
    if alternative == "two-sided":
        lo = sum(1 for s in sums if s <= obs + eps) / len(sums)
        hi = sum(1 for s in sums if s >= obs - eps) / len(sums)
        p = min(1.0, 2.0 * min(lo, hi))
    elif alternative == "greater":
        p = sum(1 for s in sums if s >= obs - eps) / len(sums)
    elif alternative == "less":
        p = sum(1 for s in sums if s <= obs + eps) / len(sums)
    else:
        raise ValueError(alternative)
    return p

def holm(pvals, alpha=0.05):
    m = len(pvals)
    order = sorted(range(m), key=lambda i: pvals[i])
    reject = [False] * m
    for rank, idx in enumerate(order):
        thresh = alpha / (m - rank)
        if pvals[idx] <= thresh:
            reject[idx] = True
        else:
            break
    return reject

def collect(records, title_re, sides):
    data = {}
    for rec in records:
        t = rec["title"] or ""
        if not re.search(title_re, t):
            continue
        for label in sides:
            if re.search(r"(?:^| )%s(?: |$)" % re.escape(label), t):
                data.setdefault(rec["bench"], {}).setdefault(label, []).append(rec["vals"])
    return data

def summarize_aa(records, title_re, sides, label):
    data = collect(records, title_re, sides)
    out = {}
    pvals = []
    names = []
    for bench in sorted(data):
        a = data[bench].get(sides[0], [])
        b = data[bench].get(sides[1], [])
        if len(a) != 7 or len(b) != 7:
            out[bench] = {"status": "INCONCLUSIVE", "reason": "samples %d/%d" % (len(a), len(b))}
            continue
        row = {"status": "PASS", "metrics": {}}
        for metric in ["ns", "bytes", "allocs"]:
            av = [x[metric] for x in a if metric in x]
            bv = [x[metric] for x in b if metric in x]
            if len(av) != 7 or len(bv) != 7:
                row["status"] = "INCONCLUSIVE"
                continue
            p = mw_exact(av, bv, "two-sided")
            med_a, med_b = median(av), median(bv)
            row["metrics"][metric] = {
                "a_p50": percentile(av, 0.5), "b_p50": percentile(bv, 0.5),
                "a_p95": percentile(av, 0.95), "b_p95": percentile(bv, 0.95),
                "a_median": med_a, "b_median": med_b, "p": p,
                "raw_a": av, "raw_b": bv,
            }
            names.append((bench, metric, p))
            pvals.append(p)
        out[bench] = row
    rejected = holm([x[2] for x in names]) if names else []
    for (bench, metric, p), rej in zip(names, rejected):
        out[bench]["metrics"][metric]["holm_reject"] = rej
        if rej:
            out[bench]["status"] = "FAIL"
    for bench, row in out.items():
        if row["status"] != "PASS":
            continue
        m = row["metrics"]
        ns = m["ns"]
        rel = abs(ns["a_p50"] - ns["b_p50"]) / ns["a_p50"] if ns["a_p50"] else 0
        if rel > 0.05:
            row["status"] = "FAIL"
            row["reason"] = "P50 rel diff %.3f" % rel
        if abs(m["bytes"]["a_median"] - m["bytes"]["b_median"]) > 0.01 * max(1.0, m["bytes"]["a_median"]):
            row["status"] = "FAIL"
            row["reason"] = "B/op median diff"
        if m["allocs"]["a_median"] != m["allocs"]["b_median"]:
            row["status"] = "FAIL"
            row["reason"] = "allocs median diff"
    overall = "PASS" if out and all(r["status"] == "PASS" for r in out.values()) else "INCONCLUSIVE"
    return {"side": label, "overall": overall, "benchmarks": out}

def summarize_formal(records):
    data = collect(records, r"^Formal R\d+ ", ["base", "cand"])
    out = {}
    names = []
    for bench in sorted(data):
        base = data[bench].get("base", [])
        cand = data[bench].get("cand", [])
        if len(base) != 7 or len(cand) != 7:
            out[bench] = {"status": "INCONCLUSIVE", "reason": "samples %d/%d" % (len(base), len(cand))}
            continue
        row = {"status": "PASS", "metrics": {}}
        for metric in ["ns", "bytes", "allocs"]:
            bv = [x[metric] for x in base if metric in x]
            cv = [x[metric] for x in cand if metric in x]
            if len(bv) != 7 or len(cv) != 7:
                row["status"] = "INCONCLUSIVE"
                continue
            p = mw_exact(bv, cv, "greater")
            row["metrics"][metric] = {
                "base_p50": percentile(bv, 0.5), "cand_p50": percentile(cv, 0.5),
                "base_p95": percentile(bv, 0.95), "cand_p95": percentile(cv, 0.95),
                "base_median": median(bv), "cand_median": median(cv), "p": p,
                "raw_base": bv, "raw_cand": cv,
            }
            names.append((bench, metric, p))
        out[bench] = row
    rejected = holm([x[2] for x in names]) if names else []
    for (bench, metric, p), rej in zip(names, rejected):
        out[bench]["metrics"][metric]["holm_reject"] = rej
        if rej:
            out[bench]["status"] = "FAIL"
            out[bench]["reason"] = "significant slower: " + metric
    for bench, row in out.items():
        if row["status"] != "PASS":
            continue
        m = row["metrics"]
        ns = m["ns"]
        rel = abs(ns["cand_p50"] - ns["base_p50"]) / ns["base_p50"] if ns["base_p50"] else 0
        if rel > 0.05:
            row["status"] = "FAIL"
            row["reason"] = "P50 rel diff %.3f" % rel
        if ns["cand_p50"] > ns["base_p50"] * 1.05:
            row["status"] = "FAIL"
            row["reason"] = "cand P50 > base * 1.05"
        if abs(m["bytes"]["cand_median"] - m["bytes"]["base_median"]) > 0.01 * max(1.0, m["bytes"]["base_median"]):
            row["status"] = "FAIL"
            row["reason"] = "B/op median diff"
        if m["allocs"]["cand_median"] != m["allocs"]["base_median"]:
            row["status"] = "FAIL"
            row["reason"] = "allocs median diff"
        if m["allocs"]["cand_median"] > m["allocs"]["base_median"]:
            row["status"] = "FAIL"
            row["reason"] = "cand allocs higher"
    overall = "PASS" if out and all(r["status"] == "PASS" for r in out.values()) else "FAIL"
    return {"overall": overall, "benchmarks": out}

def budget_check(aa):
    res = {}
    for bench, budget in BUDGETS.items():
        row = aa["benchmarks"].get(bench)
        if not row:
            res[bench] = {"status": "INCONCLUSIVE", "reason": "missing"}
            continue
        ok = True
        detail = {}
        for metric in ["ns", "bytes", "allocs"]:
            vals = []
            for side in ["a", "b"]:
                vals.extend(row["metrics"][metric]["raw_" + side])
            med = median(vals)
            detail[metric] = {"median": med, "budget": budget[metric]}
            if med > budget[metric]:
                ok = False
        res[bench] = {"status": "PASS" if ok else "FAIL", "detail": detail}
    return res

def main():
    aa_base = summarize_aa(parse_file(os.path.join(EV, "aa/base_rounds.txt")), r"^AA-base", ["a", "b"], "base")
    aa_cand = summarize_aa(parse_file(os.path.join(EV, "aa/cand_rounds.txt")), r"^AA-cand R", ["a", "b"], "cand")
    aa_diag = summarize_aa(parse_file(os.path.join(EV, "aa/cand_diag_rounds.txt")), r"^AA-cand-diag", ["a", "b"], "cand-diag")
    diag_budget = budget_check(aa_diag)
    formal = summarize_formal(parse_file(os.path.join(EV, "formal/base_vs_cand_rounds.txt")))
    result = {
        "aa_base": aa_base,
        "aa_cand": aa_cand,
        "aa_cand_diag": aa_diag,
        "diag_budget": diag_budget,
        "formal": formal,
    }
    with open(os.path.join(EV, "summary.json"), "w") as f:
        json.dump(result, f, indent=2, ensure_ascii=False)
    print("AA base:", aa_base["overall"])
    print("AA cand:", aa_cand["overall"])
    print("AA diag:", aa_diag["overall"])
    print("Diag budgets:", {k: v["status"] for k, v in diag_budget.items()})
    print("Formal:", formal["overall"])
    for bench, row in formal["benchmarks"].items():
        print(" ", bench, row["status"], row.get("reason", ""))
    for bench, row in aa_cand["benchmarks"].items():
        print(" AA", bench, row["status"], row.get("reason", ""))
    for bench, row in aa_base["benchmarks"].items():
        print(" AA-base", bench, row["status"], row.get("reason", ""))

if __name__ == "__main__":
    main()
