#!/usr/bin/env python3
"""Diagnostic pilot only (NOT evidence): 3 rounds A/A on tmpfs with existing G6 binaries."""
import os, subprocess, sys, time, re, statistics

ROOT = "/opt/data/cache/scratch/ml-3.5.36"
BIN = os.path.join(ROOT, "g6", "bin")
OUT = os.path.join(ROOT, "pilot-tmpfs")
os.makedirs(OUT, exist_ok=True)
PKGS = {
    "gateway": "^(BenchmarkRegistryAnonymousCacheHit|BenchmarkRegistryPrivateBypass|BenchmarkReplicaTargetsFourReplicas|BenchmarkStreamBodySingleSourceNoHandover)$",
    "store": "^(BenchmarkAddSourceHostG6|BenchmarkDockerCandidates300|BenchmarkLegacyPerSourceSamples300|BenchmarkRegistryCandidates300)$",
    "runner": "^BenchmarkG6RoundLifecycle100$",
}
DIAG = "^(BenchmarkRecoveryOwnedWriteChunk|BenchmarkHandoverRingAppendAndCompare|BenchmarkProbeBufferAppendAndDrain)$"
ENV = dict(os.environ)
ENV.update({"TMPDIR": "/dev/shm", "GOTOOLCHAIN": "local", "GOFLAGS": "-buildvcs=false"})

def run(binary, rx):
    cmd = [os.path.join(BIN, binary), "-test.run", "^$", "-test.bench", rx,
           "-test.benchtime=1s", "-test.benchmem", "-test.cpu=1", "-test.count=1"]
    p = subprocess.run(cmd, env=ENV, cwd=ROOT, capture_output=True, text=True, timeout=180)
    if p.returncode != 0:
        sys.stderr.write(p.stdout + p.stderr)
        raise SystemExit("FAILED %s rc=%d" % (binary, p.returncode))
    vals = {}
    for line in p.stdout.splitlines():
        if line.startswith("Benchmark"):
            parts = line.split()
            name = parts[0]
            d = {}
            for i, t in enumerate(parts):
                if t == "ns/op":
                    d["ns"] = float(parts[i-1])
                elif t == "B/op":
                    d["bytes"] = float(parts[i-1])
                elif t == "allocs/op":
                    d["allocs"] = float(parts[i-1])
            vals[name] = d
    return vals

def p50(xs):
    xs = sorted(xs)
    n = len(xs)
    if n == 1:
        return xs[0]
    pos = (n - 1) * 0.5
    lo, hi = int(pos), int(pos) + 1
    if lo == hi or hi >= n:
        return xs[lo]
    return xs[lo] + (xs[hi] - xs[lo]) * (pos - lo)

def main():
    data = {}  # (bench, side) -> list of dict
    for side, pre in [("a", "base"), ("b", "base-b")]:
        pass
    for r in range(1, 4):
        for group, sides in [("base", [("a", "base"), ("b", "base-b")]),
                             ("cand", [("a", "cand"), ("b", "cand-b")])]:
            if r % 2 == 0:
                sides = list(reversed(sides))
            for pkg, rx in PKGS.items():
                for label, pre in sides:
                    vals = run("%s-%s.test" % (pre, pkg), rx)
                    for bench, d in vals.items():
                        data.setdefault((bench, group + "-" + label), []).append(d)
            for label, pre in sides:
                vals = run("%s-gateway.test" % pre, DIAG)
                for bench, d in vals.items():
                    data.setdefault((bench, "diag-" + label), []).append(d)
    with open(os.path.join(OUT, "pilot.txt"), "w") as f:
        for key in sorted(data):
            f.write("%s: %s\n" % (str(key), data[key]))
    bad = []
    for (bench, side), rows in sorted(data.items()):
        if not side.endswith("-a"):
            continue
        other = bench + "-b"  # not used
    groups = {}
    for (bench, side), rows in data.items():
        groups.setdefault(bench, {})[side] = rows
    for bench, g in sorted(groups.items()):
        for pair in [("base-a", "base-b"), ("cand-a", "cand-b"), ("diag-a", "diag-b")]:
            if pair[0] not in g or pair[1] not in g:
                continue
            a = [x["ns"] for x in g[pair[0]]]
            b = [x["ns"] for x in g[pair[1]]]
            pa, pb = p50(a), p50(b)
            rel = abs(pa - pb) / pa if pa else 0
            aa = [x["allocs"] for x in g[pair[0]]]
            ab = [x["allocs"] for x in g[pair[1]]]
            ba = [x["bytes"] for x in g[pair[0]]]
            bb = [x["bytes"] for x in g[pair[1]]]
            flag = ""
            if rel > 0.05 or statistics.median(aa) != statistics.median(ab) or abs(statistics.median(ba)-statistics.median(bb)) > 0.01*max(1, statistics.median(ba)):
                flag = "  <-- CHECK"
                bad.append((bench, pair, rel))
            print("%-45s %-10s p50rel=%.3f allocs=%s/%s bytes=%s/%s%s" % (bench, pair[0].split("-")[0], rel, statistics.median(aa), statistics.median(ab), statistics.median(ba), statistics.median(bb), flag))
    print("BAD:", bad)

if __name__ == "__main__":
    main()
