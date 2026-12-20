#!/usr/bin/env python3
import os, subprocess, sys, time, datetime

ROOT = "/opt/data/cache/scratch/ml-3.5.36"
BIN = os.path.join(ROOT, "g6", "bin")
EV = "/opt/data/cache/scratch/ml-3.5.36/repo/docs/evidence/3.5.36/g6"
PKGS = {
    "gateway": "^(" + "|".join([
        "BenchmarkRegistryAnonymousCacheHit",
        "BenchmarkRegistryPrivateBypass",
        "BenchmarkReplicaTargetsFourReplicas",
        "BenchmarkStreamBodySingleSourceNoHandover",
    ]) + ")$",
    "store": "^(" + "|".join([
        "BenchmarkAddSourceHostG6",
        "BenchmarkDockerCandidates300",
        "BenchmarkLegacyPerSourceSamples300",
        "BenchmarkRegistryCandidates300",
    ]) + ")$",
    "runner": "^BenchmarkG6RoundLifecycle100$",
}
DIAG_RE = "^(" + "|".join([
    "BenchmarkRecoveryOwnedWriteChunk",
    "BenchmarkHandoverRingAppendAndCompare",
    "BenchmarkProbeBufferAppendAndDrain",
]) + ")$"

ENV = dict(os.environ)
ENV["TMPDIR"] = "/tmp"
ENV["GOTOOLCHAIN"] = "local"
ENV["GOFLAGS"] = "-buildvcs=false"

def run_bin(binary, regex):
    cmd = [os.path.join(BIN, binary), "-test.run", "^$", "-test.bench", regex,
           "-test.benchtime=1s", "-test.benchmem", "-test.cpu=1", "-test.count=1"]
    t0 = time.time()
    p = subprocess.run(cmd, env=ENV, cwd=ROOT, capture_output=True, text=True, timeout=180)
    dt = time.time() - t0
    return cmd, p.returncode, p.stdout, p.stderr, dt

def append_raw(path, title, cmd, rc, out, err, dt):
    with open(path, "a") as f:
        f.write("\n=== %s ===\n" % title)
        f.write("time: %s\n" % datetime.datetime.now().isoformat(timespec="seconds"))
        f.write("cmd: %s\nrc: %d duration_s: %.3f\n" % (" ".join(cmd), rc, dt))
        f.write("--- stdout ---\n" + out)
        if err:
            f.write("--- stderr ---\n" + err)

def run_formal_round(path, title, sides, pkgs):
    for pkg in pkgs:
        for label, prefix in sides:
            binary = "%s-%s.test" % (prefix, pkg)
            cmd, rc, out, err, dt = run_bin(binary, PKGS[pkg])
            append_raw(path, "%s %s %s" % (title, pkg, label), cmd, rc, out, err, dt)
            if rc != 0:
                raise SystemExit("FAILED %s rc=%d" % (binary, rc))
            for line in out.splitlines():
                if line.startswith("Benchmark"):
                    print(title, pkg, label, line, flush=True)

def run_diag_round(path, title, sides):
    for label, prefix in sides:
        binary = "%s-gateway.test" % prefix
        cmd, rc, out, err, dt = run_bin(binary, DIAG_RE)
        append_raw(path, "%s diag %s" % (title, label), cmd, rc, out, err, dt)
        if rc != 0:
            raise SystemExit("FAILED diag %s rc=%d" % (binary, rc))
        for line in out.splitlines():
            if line.startswith("Benchmark"):
                print(title, "diag", label, line, flush=True)

def main():
    for d in ["aa", "formal"]:
        os.makedirs(os.path.join(EV, d), exist_ok=True)
    pkgs = ["gateway", "store", "runner"]
    for rel in ["aa/base_rounds.txt", "aa/cand_rounds.txt",
                "aa/cand_diag_rounds.txt", "formal/base_vs_cand_rounds.txt"]:
        open(os.path.join(EV, rel), "w").close()

    for r in range(1, 8):
        if r % 2:
            sides = [("a", "base"), ("b", "base-b")]
        else:
            sides = [("b", "base-b"), ("a", "base")]
        run_formal_round(os.path.join(EV, "aa", "base_rounds.txt"),
                         "AA-base R%d" % r, sides, pkgs)
        print("DONE AA-base round", r, flush=True)

    for r in range(1, 8):
        if r % 2:
            sides = [("a", "cand"), ("b", "cand-b")]
        else:
            sides = [("b", "cand-b"), ("a", "cand")]
        run_formal_round(os.path.join(EV, "aa", "cand_rounds.txt"),
                         "AA-cand R%d" % r, sides, pkgs)
        run_diag_round(os.path.join(EV, "aa", "cand_diag_rounds.txt"),
                       "AA-cand-diag R%d" % r, sides)
        print("DONE AA-cand round", r, flush=True)

    for r in range(1, 8):
        sides = [("base", "base"), ("cand", "cand")] if r % 2 else [("cand", "cand"), ("base", "base")]
        run_formal_round(os.path.join(EV, "formal", "base_vs_cand_rounds.txt"),
                         "Formal R%d" % r, sides, pkgs)
        print("DONE formal round", r, flush=True)

if __name__ == "__main__":
    main()
