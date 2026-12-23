#!/usr/bin/env python3
"""G6 越线两项放大样本确认性复测（不改口径、不挑样本）。"""
import json, os, statistics, subprocess, time
from pathlib import Path

REPO = Path("/opt/data/cache/scratch/ml-3.5.36/repo")
EV = REPO / "docs/evidence/3.5.37/g6/final-rerun"
BIN = EV / "bin"
OUT = Path("/opt/data/cache/scratch/g6-confirm")
ENV = dict(os.environ)
ENV.update({"GOFLAGS": "-buildvcs=false", "GOMAXPROCS": "1", "GOGC": "100",
            "TMPDIR": "/tmp", "GOTOOLCHAIN": "local",
            "PATH": "/opt/data/cache/scratch/toolchain/go/bin:" + os.environ.get("PATH", "")})
TASKSET = ["taskset", "-c", "0"]

def run(cmd, cwd=REPO):
    p = subprocess.run(TASKSET + cmd, cwd=cwd, env=ENV, capture_output=True, text=True)
    if p.returncode != 0:
        raise RuntimeError(f"rc={p.returncode}: {' '.join(cmd)}\n{p.stdout}\n{p.stderr}")
    return p.stdout + p.stderr

samples = []
name = "BenchmarkRegistryAnonymousCacheHit"
raw = open(OUT / "anon-raw.log", "a")
t0 = time.time()
for r in range(1, 26):
    order = ("base", "cand") if r % 2 else ("cand", "base")
    for label in order:
        binp = BIN / (f"{label}-gateway.test" if label == "base" else "cand-a-gateway.test")
        out = run([str(binp), "-test.run=^$", f"-test.bench=^{name}$",
                   "-test.cpu=1", "-test.benchtime=1s", "-test.benchmem", "-test.count=1"])
        raw.write(f"=== CONFIRM R{r} {label} ===\n{out}")
        line = next((l.strip() for l in out.splitlines() if l.startswith(name)), None)
        parts = line.split()
        ns, bop, allocs = float(parts[2]), float(parts[4]), int(parts[6])
        rec = {"phase": "confirm-anon", "round": r, "variant": label,
               "ns_op": ns, "B_op": bop, "allocs_op": allocs, "ts": time.strftime("%FT%T")}
        samples.append(rec)
        print(f"anon R{r} {label}: {ns} ns/op {bop} B/op {allocs} allocs", flush=True)
raw.close()
with open(OUT / "anon-confirm.jsonl", "a") as f:
    for s in samples: f.write(json.dumps(s) + "\n")

tf = []
for i in range(1, 13):
    order = ("base", "cand") if i % 2 else ("cand", "base")
    for v in order:
        out = run([str(BIN / f"ttfb-{v}.bin"), "-variant", v, "-run", str(i), "-mb", "8"])
        rec = json.loads(out.strip().splitlines()[-1])
        rec["phase"] = "confirm-ttfb"; rec["pair"] = i
        tf.append(rec)
        print(f"ttfb pair{i} {v}: client={rec['client_ttfb_ms']:.4f} flush={rec['handler_flush_ms']:.4f} total={rec['total_ms']:.1f}", flush=True)
with open(OUT / "ttfb-confirm.jsonl", "w") as f:
    for s in tf: f.write(json.dumps(s) + "\n")

def side(p, v): return [s["ns_op"] for s in p if s["variant"] == v]
ab, ac = side(samples, "base"), side(samples, "cand")
mb, mc = statistics.median(ab), statistics.median(ac)
tb = [s["client_ttfb_ms"] for s in tf if s["variant"] == "base"]
tc = [s["client_ttfb_ms"] for s in tf if s["variant"] == "cand"]
tmb, tmc = statistics.median(tb), statistics.median(tc)
summary = {
    "anon": {"n_base": len(ab), "n_cand": len(ac), "base_p50_ns": mb, "cand_p50_ns": mc,
             "rel_pct": (mc - mb) / mb * 100},
    "ttfb": {"n_base": len(tb), "n_cand": len(tc), "base_p50_ms": tmb, "cand_p50_ms": tmc,
             "rel_pct": (tmc - tmb) / tmb * 100},
    "elapsed_s": round(time.time() - t0, 1),
}
print(json.dumps(summary, indent=2))
(OUT / "summary.json").write_text(json.dumps(summary, indent=2) + "\n")
