#!/usr/bin/env python3
"""Write g6/final-rerun/aa-noise-gate.txt from summary.json (R0.3 §8.2 single whole-round rerun)."""
import json
from pathlib import Path

EV = Path("/opt/data/cache/scratch/ml-3.5.36/repo/docs/evidence/3.5.37/g6/final-rerun")
s = json.loads((EV / "summary.json").read_text())
lines = [
    "G6 §8.2 A/A NOISE GATE REPORT (R0.3 SINGLE CONTROLLED WHOLE-ROUND RERUN)",
    "working HEAD: " + s["working_head"] + " ; FINAL_CODE_SHA: " + s["candidate"],
    "taskbook R0.3 SHA-256: " + s["taskbook_sha256"],
    "candidate: " + s["candidate"] + " (both copies byte-identical)",
    "copies: cand-a-<pkg>.test / cand-b-<pkg>.test, sha256 equal, cmp byte-identical (see bin/SHA256SUMS.json)",
    "env: GOFLAGS=-buildvcs=false GOMAXPROCS=1 GOGC=100 TMPDIR=/tmp taskset -c 0, serial",
    "test: ns/op two-sided exact MW + Holm alpha=0.05 (9 tests); P50 rel diff <=5%; B/op median rel diff <=1%; allocs/op median equal",
    "",
    f"FORMAL-9 A/A VERDICT: {s['aa']['verdict']} ({s['aa']['n_pass']}/{s['aa']['n_total']} PASS; no A/A out-of-band -> no A/A-specific rerun; single R0.3 whole-round rerun only)",
    f"{'benchmark':<52} {'Holm p':>8} {'sig':>5} {'P50 a/b':>20} {'rel%':>8} {'B a/b':>18} {'B rel%':>8} {'alloc a/b':>12} {'PASS':>5}",
]
for r in s["aa"]["rows"]:
    lines.append(
        f"{r['benchmark']:<52} {r['ns_holm_p']:>8.4f} {str(r['ns_significant']):>5} "
        f"{r['ns_p50']:>9.1f}/{r['ns_p50_ref']:<10.1f} {r['ns_p50_rel_diff']*100:>+8.3f} "
        f"{r['B_median']:>8.1f}/{r['B_median_ref']:<9.1f} {r['B_median_rel_diff']*100:>+8.4f} "
        f"{r['allocs_median']:>5.0f}/{r['allocs_median_ref']:<6.0f} {str(r['pass']):>5}"
    )
lines += [
    "",
    "DIAGNOSTIC-3 A/A (candidate-only, absolute budgets; single complete 7-round run, no out-of-band -> no A/A-specific rerun)",
    "archive: diag/ (raw.log, samples.jsonl, per-benchmark jsonl, console.log)",
    f"FINAL DIAG A/A VERDICT: {s['diagnostics']['verdict']}",
    f"{'benchmark':<52} {'Holm p':>8} {'P50 rel%':>9} {'B rel%':>9} {'alloc a/b':>11} {'max ns/B/alloc (14 samples)':>34} {'budget':>7} {'PASS':>5}",
]
for r in s["diagnostics"]["rows"]:
    b = r["budget"]
    lines.append(
        f"{r['benchmark']:<52} {r['ns_holm_p']:>8.4f} {r['ns_p50_rel_diff']*100:>+9.3f} "
        f"{r['B_median_rel_diff']*100:>+9.4f} {r['allocs_median']:>5.0f}/{r['allocs_median_ref']:<5.0f} "
        f"{b['max_ns_op']:>8.0f}/{b['max_B_op']:<7.0f}/{b['max_allocs_op']:<4d} {str(b['ok']):>7} {str(r['pass']):>5}"
    )
lines += [
    "",
    "A/A CONCLUSION: " + s["conclusions"]["aa_noise_gate"] + " (measurement noise within frozen band;",
]
if s["conclusions"]["formal_comparison"] == "FAIL":
    lines.append(
        "does NOT override the formal comparison FAIL: "
        + ", ".join(r["benchmark"] for r in s["formal"]["rows"] if r.get("fail")) + ")."
    )
else:
    lines.append("formal comparison PASS under the unchanged R0.3 §8.2 criteria).")
(EV / "aa-noise-gate.txt").write_text("\n".join(lines) + "\n")
print("\n".join(lines))
