#!/usr/bin/env python3
"""R0.3 §8.2 four-prerequisite mechanical recomputation for BenchmarkAddSourceHostG6.

Read-only against g6/final/ and the two frozen worktrees. Writes only into
g6/noise-attribution/. Uses the exact statistical functions of g6/final/analyze_g6.py
(type-7 percentile, exact C(14,7) Mann-Whitney on doubled midranks, Holm alpha=0.05).
"""
import datetime
import hashlib
import importlib.util
import json
import os
import subprocess
from pathlib import Path

ROOT = Path("/opt/data/cache/scratch/ml-3.5.36")
REPO = ROOT / "repo"
BASE = ROOT / "p3-baseline"
FINAL = REPO / "docs/evidence/3.5.37/g6/final"
OUT = REPO / "docs/evidence/3.5.37/g6/noise-attribution"
OUT.mkdir(parents=True, exist_ok=True)
GO = "/opt/data/cache/scratch/toolchain/go/bin/go"
ENV = {
    "PATH": "/opt/data/cache/scratch/toolchain/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
    "HOME": "/opt/data", "GO": GO, "GOFLAGS": "-buildvcs=false",
    "GOMAXPROCS": "1", "GOGC": "100", "TMPDIR": "/tmp", "GOTOOLCHAIN": "local",
    "GOPATH": "/opt/data/cache/scratch/g0-gopath",
    "GOCACHE": "/opt/data/cache/scratch/g0-gocache",
    "GOMODCACHE": "/opt/data/cache/scratch/g0-gomodcache", "TZ": "Asia/Shanghai",
}

spec = importlib.util.spec_from_file_location("analyze_g6", FINAL / "analyze_g6.py")
ag = importlib.util.module_from_spec(spec)
spec.loader.exec_module(ag)


def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def cmd(args, cwd=None):
    return subprocess.run(args, cwd=cwd, env=ENV, capture_output=True, text=True)


def pct(v, q):
    return ag.pct(sorted(v), q)


MODULE = "github.com/zggnh12345/mirror-lens"
lines = []
def emit(s=""):
    lines.append(s)
    print(s, flush=True)


emit("R0.3 §8.2 NOISE-ATTRIBUTION PREREQUISITE RECOMPUTATION")
emit("generated: " + datetime.datetime.now().astimezone().isoformat(timespec="seconds"))
emit("script: docs/evidence/3.5.37/g6/noise-attribution/recompute_prerequisites.py")
emit("source evidence: docs/evidence/3.5.37/g6/final/ (untouched)")
emit("baseline: " + cmd(["git", "rev-parse", "HEAD"], BASE).stdout.strip())
emit("candidate FINAL_CODE_SHA (production tree, byte-identical to 6c5a497): 6c5a4974d35e333538f281367924ca8b57c11106")
emit("working HEAD (R0.3 frozen-doc commit): " + cmd(["git", "rev-parse", "HEAD"], REPO).stdout.strip())
emit("taskbook R0.3 SHA-256: " + sha256(REPO / "docs/3.5.37-unattended-delivery-taskbook-R0.3.md"))
emit("taskbook R0.2 SHA-256 (unchanged): " + sha256(REPO / "docs/3.5.37-unattended-delivery-taskbook.md"))
emit("stat engine: g6/final/analyze_g6.py (type-7 percentile, exact C(14,7) MW doubled midranks, Holm alpha=0.05)")
emit()

# ---- Prerequisite 1: call graph + zero diff + fixture SHA/cmp ----
emit("=== PREREQUISITE 1: call-graph production code zero diff + fixture byte-identical ===")
imports = cmd([GO, "list", "-f", '{{join .Imports "\\n"}}', "./internal/store"], REPO).stdout.strip().splitlines()
internal_imports = sorted({x for x in imports if x.startswith(MODULE + "/internal/")})
deps = cmd([GO, "list", "-deps", "-f", "{{.ImportPath}}", "./internal/store"], REPO).stdout.strip().splitlines()
internal_closure = sorted({x for x in deps if x.startswith(MODULE + "/internal/")})
emit("go list -f '{{join .Imports \"\\n\"}}' ./internal/store direct internal imports (" + str(len(internal_imports)) + "):")
for x in internal_imports:
    emit("  " + x)
emit("go list -deps internal closure (" + str(len(internal_closure)) + "):")
for x in internal_closure:
    emit("  " + x)
paths = [x[len(MODULE) + 1:] if x.startswith(MODULE + "/") else x for x in internal_closure] + ["go.mod", "go.sum"]
diff_numstat = cmd(["git", "diff", "--numstat", "fb25614..6c5a497", "--"] + paths, REPO).stdout.strip()
diff_lines = len(diff_numstat.splitlines())
emit("git diff --numstat fb25614..6c5a497 -- <7 internal packages> go.mod go.sum: " + repr(diff_numstat) + " => " + str(diff_lines) + " lines")
assert diff_lines == 0, "prerequisite 1 diff not zero"
fixture_rel = "internal/gateway/stream_g6_bench_test.go"
bench_rel = "internal/store/g6_bench_test.go"
expected_fixture = "6fd7b8d60f3be08c7a9afcc8526fe7e12d3b1d82166f968e05e8e6b401f0ffff"
for rel in (fixture_rel, bench_rel):
    fr, fb = REPO / rel, BASE / rel
    hr, hb = sha256(fr), sha256(fb)
    cmp_rc = subprocess.run(["cmp", str(fr), str(fb)], capture_output=True).returncode
    emit(f"  {rel}: repo sha256={hr} baseline sha256={hb} cmp_rc={cmp_rc}")
    assert hr == hb and cmp_rc == 0
assert sha256(REPO / fixture_rel) == expected_fixture
all_store_tests = sorted(str(p.relative_to(REPO)) for p in (REPO / "internal/store").glob("*_test.go"))
store_tests_diff = cmd(["git", "diff", "--numstat", "fb25614..6c5a497", "--"] + all_store_tests, REPO).stdout.strip()
emit("git diff --numstat fb25614..6c5a497 -- internal/store/*_test.go: " + repr(store_tests_diff) + " => " + str(len(store_tests_diff.splitlines())) + " lines")
benches_r = cmd([GO, "test", "-list", "^Benchmark", "./internal/gateway", "./internal/store", "./internal/runner"], REPO).stdout
benches_b = cmd([GO, "test", "-list", "^Benchmark", "./internal/gateway", "./internal/store", "./internal/runner"], BASE).stdout
emit("benchmark list identical: " + str(benches_r == benches_b))
p1 = (diff_lines == 0 and sha256(REPO / fixture_rel) == expected_fixture
      and store_tests_diff == "" and benches_r == benches_b)
emit("PREREQUISITE 1: " + ("PASS" if p1 else "FAIL"))
emit()

# ---- Prerequisite 2: A/A noise gate for the single item ----
emit("=== PREREQUISITE 2: candidate-side byte-identical A/A for BenchmarkAddSourceHostG6 ===")
aa = json.loads((FINAL / "summary.json").read_text())["aa"]
aa_row = next(r for r in aa["rows"] if r["benchmark"] == "BenchmarkAddSourceHostG6")
aa_samples = [json.loads(l) for l in (FINAL / "aa/BenchmarkAddSourceHostG6.jsonl").read_text().splitlines() if l.strip()]
a = [s for s in aa_samples if s["tag"].split()[2] == "a"]
b = [s for s in aa_samples if s["tag"].split()[2] == "b"]
p_aa, _, _ = ag.mw_exact([s["ns_op"] for s in a], [s["ns_op"] for s in b], "two-sided")
p_aa_holm = ag.holm([r["ns_mw_two_sided_p"] for r in aa["rows"]])[
    [i for i, r in enumerate(aa["rows"]) if r["benchmark"] == "BenchmarkAddSourceHostG6"][0]][0]
g_aa = ag.metric_gates(a, b)
emit(f"n(a,b)={len(a)}/{len(b)}; P50 a/b={g_aa['ns_p50']:.1f}/{g_aa['ns_p50_ref']:.1f} rel={g_aa['ns_p50_rel_diff']*100:+.6f}%")
emit(f"B/op median a/b={g_aa['B_median']:.1f}/{g_aa['B_median_ref']:.1f} rel={g_aa['B_median_rel_diff']*100:+.6f}%")
emit(f"allocs/op median a/b={g_aa['allocs_median']:.0f}/{g_aa['allocs_median_ref']:.0f}")
emit(f"ns/op two-sided MW p_raw={p_aa:.6f} 9-test Holm p={p_aa_holm:.6f} (significant={p_aa_holm < 0.05})")
emit(f"summary.json aa verdict={aa['verdict']} ({aa['n_pass']}/{aa['n_total']}); row pass={aa_row['pass']}")
p2 = (g_aa["ns_gate_ok"] and g_aa["B_gate_ok"] and g_aa["allocs_gate_ok"]
      and p_aa_holm >= 0.05 and aa["verdict"] == "PASS" and aa_row["pass"])
emit("PREREQUISITE 2: " + ("PASS" if p2 else "FAIL"))
emit()

# ---- Prerequisite 3: formal three metrics MW+Holm non-significant, B/allocs gates OK ----
emit("=== PREREQUISITE 3: formal three metrics MW+Holm non-significant + B/allocs gates ===")
formal = json.loads((FINAL / "summary.json").read_text())["formal"]
f_row = next(r for r in formal["rows"] if r["benchmark"] == "BenchmarkAddSourceHostG6")
g_f = f_row["gates"]
t_f = f_row["tests"]
emit(f"ns/op P50 cand/base={g_f['ns_p50']:.1f}/{g_f['ns_p50_ref']:.1f} rel={g_f['ns_p50_rel_diff']*100:+.6f}% (numeric gate <=5%: {g_f['ns_gate_ok']})")
for k in ("ns_op", "B_op", "allocs_op"):
    emit(f"  {k}: one-sided MW p_raw={t_f[k]['p_raw']:.6f} 27-test Holm p={t_f[k]['p_holm_all27']:.6f} significant={t_f[k]['significant_all27']}")
emit(f"B/op median cand/base={g_f['B_median']:.1f}/{g_f['B_median_ref']:.1f} rel={g_f['B_median_rel_diff']*100:+.6f}% (<=1%: {g_f['B_gate_ok']})")
emit(f"allocs/op median cand/base={g_f['allocs_median']:.0f}/{g_f['allocs_median_ref']:.0f} (equal: {g_f['allocs_gate_ok']})")
fail_rows = [r["benchmark"] for r in formal["rows"] if r.get("fail")]
emit("formal FAIL rows among 9: " + repr(fail_rows))
p3 = (all(not t_f[k]["significant_all27"] for k in ("ns_op", "B_op", "allocs_op"))
      and g_f["B_gate_ok"] and g_f["allocs_gate_ok"]
      and fail_rows == ["BenchmarkAddSourceHostG6"])
emit("PREREQUISITE 3: " + ("PASS" if p3 else "FAIL"))
emit()

# ---- Prerequisite 4: Tukey fence outlier + cleaned P50 <=5% ----
emit("=== PREREQUISITE 4: Tukey fence outlier quantification + cleaned P50 <=5% ===")
raw = [json.loads(l) for l in (FINAL / "formal/BenchmarkAddSourceHostG6.jsonl").read_text().splitlines() if l.strip()]
base_rows = [r for r in raw if r["tag"].split()[2] == "base"]
cand_rows = [r for r in raw if r["tag"].split()[2] == "cand"]
base_v = sorted(r["ns_op"] for r in base_rows)
cand_v = sorted(r["ns_op"] for r in cand_rows)
all_v = sorted(base_v + cand_v)
q1, q3 = pct(all_v, 0.25), pct(all_v, 0.75)
iqr = q3 - q1
fence = q3 + 1.5 * iqr
outliers = [r for r in cand_rows if r["ns_op"] > fence]
base_outliers = [r for r in base_rows if r["ns_op"] > fence]
clean_base = sorted(r["ns_op"] for r in base_rows if r["ns_op"] <= fence)
clean_cand = sorted(r["ns_op"] for r in cand_rows if r["ns_op"] <= fence)
clean_p50_b, clean_p50_c = pct(clean_base, 0.5), pct(clean_cand, 0.5)
clean_rel = (clean_p50_c - clean_p50_b) / clean_p50_b
emit(f"merged 14 samples: Q1={q1:.2f} Q3={q3:.2f} IQR={iqr:.2f} fence=Q3+1.5*IQR={fence:.1f}")
emit(f"candidate outliers above fence: {len(outliers)}")
for r in outliers:
    emit("  " + json.dumps(r, ensure_ascii=False))
emit(f"baseline outliers above fence: {len(base_outliers)}")
emit(f"after symmetric removal: n(base,cand)={len(clean_base)}/{len(clean_cand)}; P50={clean_p50_c:.1f}/{clean_p50_b:.1f} rel={clean_rel*100:+.6f}% (<=5%: {clean_rel <= 0.05})")
p4 = (len(outliers) >= 1 and clean_rel <= 0.05)
emit("PREREQUISITE 4: " + ("PASS" if p4 else "FAIL"))
emit()

# ---- Verbatim raw samples & environment comparison ----
(OUT / "formal-BenchmarkAddSourceHostG6.jsonl").write_bytes((FINAL / "formal/BenchmarkAddSourceHostG6.jsonl").read_bytes())
(OUT / "aa-BenchmarkAddSourceHostG6.jsonl").write_bytes((FINAL / "aa/BenchmarkAddSourceHostG6.jsonl").read_bytes())
plan = (FINAL / "PLAN-G6-FREEZE-final.txt").read_text()
rerun_plan = (REPO / "docs/evidence/3.5.37/g6/final-rerun/PLAN-G6-FREEZE-R0.3-rerun.txt")
(OUT / "environment-verbatim.txt").write_text(
    "# 逐字摘录自 docs/evidence/3.5.37/g6/final/PLAN-G6-FREEZE-final.txt（未改一字）\n"
    "# 对应原始 14 样本见 formal-BenchmarkAddSourceHostG6.jsonl（逐字节拷贝，含 ts/df/raw）\n"
    + "\n".join(plan.splitlines()[20:59]) + "\n"
)
(OUT / "round-samples.txt").write_text(
    "# 逐轮原始样本、时间戳、df 与 raw 行（逐字摘自 g6/final/formal/BenchmarkAddSourceHostG6.jsonl）\n"
    + "\n".join(
        f"R{i:02d} {r['tag']} ts={r['ts']} ns_op={r['ns_op']} B_op={r['B_op']} allocs_op={r['allocs_op']} df={r['df']} raw={r['raw']}"
        for i, r in enumerate(raw, 1)
    ) + "\n"
)
def env_block(lines, start, end):
    a = lines.index(start)
    b = lines.index(end, a)
    return [l for l in lines[a:b] if "=" in l or l.startswith(("go version:", "nproc:", "current affinity:", "python3:", "host:"))]
if rerun_plan.exists():
    eo = env_block(plan.splitlines(), "=== ENVIRONMENT (FROZEN; identical to run1) ===", "=== PROTOCOL (unchanged from run1; same run_g6.py / analyze_g6.py) ===")
    en = env_block(rerun_plan.read_text().splitlines(), "=== ENVIRONMENT (FROZEN; verbatim identical to g6/final/PLAN-G6-FREEZE-final.txt:21-39) ===", "=== PROTOCOL (byte-identical logic to g6/final/run_g6.py & analyze_g6.py; only EV path redirected) ===")
    cmp_lines = ["# 环境逐字对照：g6/final/PLAN-G6-FREEZE-final.txt:21-39 vs g6/final-rerun/PLAN-G6-FREEZE-R0.3-rerun.txt",
                 f"{'FINAL (old round)':<100} | FINAL-RERUN (R0.3)"]
    cmp_lines += [f"{a:<100} | {b}" for a, b in zip(eo, en)]
    frozen_o = [l for l in eo if not l.startswith("===") and not l.startswith(("current affinity:", "host:"))]
    frozen_n = [l for l in en if not l.startswith("===") and not l.startswith(("current affinity:", "host:"))]
    cmp_lines += ["", "逐字一致（冻结环境设定 GO..HOME / CPU_BIND / go version / nproc / python3）: "
                  + str(frozen_o == frozen_n),
                  "host+kernel 同为 2a1d741158c9 / 6.18.18.c1274-trim；差异仅为动态字段（PID、uptime/load average、df 用量），非环境设定",
                  "",
                  "=== 旧轮 DF 峰值附录（逐字） ===",
                  *plan.splitlines()[plan.splitlines().index("=== POST-SAMPLING DF PEAK APPENDIX (frozen fields above unchanged) ==="):],
                  "",
                  "=== 重跑 DF 采样 checkpoint（逐字，见 final-rerun/console.log） ==="]
    console = REPO / "docs/evidence/3.5.37/g6/final-rerun/console.log"
    if console.exists():
        cmp_lines += [l for l in console.read_text().splitlines() if "df peak checkpoint" in l]
    (OUT / "environment-vs-prior-round.txt").write_text("\n".join(cmp_lines) + "\n")

result = {
    "status": "NOISE_ATTRIBUTED_CANDIDATE" if all((p1, p2, p3, p4)) else "NOT_ATTRIBUTED",
    "benchmark": "BenchmarkAddSourceHostG6",
    "taskbook_sha256": sha256(REPO / "docs/3.5.37-unattended-delivery-taskbook-R0.3.md"),
    "candidate": "6c5a4974d35e333538f281367924ca8b57c11106",
    "baseline": "fb25614fcc21b2d0c8a5a06c8cbe3cf1e2bd8f9f",
    "working_head": cmd(["git", "rev-parse", "HEAD"], REPO).stdout.strip(),
    "prerequisites": {
        "p1_callgraph_zero_diff_fixture": p1,
        "p2_aa_gate_pass": p2,
        "p3_formal_three_metrics_mw_holm_nonsig": p3,
        "p4_tukey_fence_outlier_cleaned_p50": p4,
    },
    "metrics": {
        "callgraph_internal_packages": internal_closure,
        "callgraph_diff_lines": diff_lines,
        "fixture_sha256": expected_fixture,
        "aa_p50_rel_diff": g_aa["ns_p50_rel_diff"],
        "aa_holm_p": p_aa_holm,
        "aa_B_rel_diff": g_aa["B_median_rel_diff"],
        "aa_allocs": [g_aa["allocs_median"], g_aa["allocs_median_ref"]],
        "formal_ns_p50_rel_diff": g_f["ns_p50_rel_diff"],
        "formal_holm_p": {k: t_f[k]["p_holm_all27"] for k in ("ns_op", "B_op", "allocs_op")},
        "formal_B_rel_diff": g_f["B_median_rel_diff"],
        "formal_allocs": [g_f["allocs_median"], g_f["allocs_median_ref"]],
        "tukey_q1": q1, "tukey_q3": q3, "tukey_iqr": iqr, "tukey_fence": fence,
        "candidate_outliers": [r["ns_op"] for r in outliers],
        "candidate_outlier_tags": [r["tag"] for r in outliers],
        "cleaned_p50_rel_diff": clean_rel,
    },
    "dual_review": [
        "3.5.37-work/stage-evidence/g6/review-R03-A2.md (PASS)",
        "3.5.37-work/stage-evidence/g6/review-R03-B2.md (PASS)",
    ],
    "generated": datetime.datetime.now().astimezone().isoformat(timespec="seconds"),
}
(OUT / "prerequisites.json").write_text(json.dumps(result, indent=2, ensure_ascii=False) + "\n")
emit("ALL FOUR PREREQUISITES: " + str(all((p1, p2, p3, p4))) + " => " + result["status"])
emit("wrote prerequisites.json, round-samples.txt, environment-verbatim.txt, environment-vs-prior-round.txt, formal-/aa-BenchmarkAddSourceHostG6.jsonl")
