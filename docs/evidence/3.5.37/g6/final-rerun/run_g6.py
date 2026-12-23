#!/usr/bin/env python3
"""G6 reproducible benchmark runner (Python stdlib only, strictly serial).

Evidence root: docs/evidence/3.5.37/g6/
Modes: compile, aa, formal, diag, all
All benchmark invocations are pinned with taskset -c 0 and run under the frozen
environment in PLAN-G6-FREEZE.txt. Compiled test binaries are invoked with the
compiled-binary equivalent of the taskbook's
    go test -bench '^NAME$' -test.cpu=1 -test.benchtime=1s -test.benchmem -test.count=1
where -test.run='^$' only skips package unit tests (no benchmark semantics changed).
"""
import argparse
import datetime
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
import time
from pathlib import Path

ROOT = Path("/opt/data/cache/scratch/ml-3.5.36")
REPO = ROOT / "repo"
BASE = ROOT / "p3-baseline"
EV = REPO / "docs/evidence/3.5.37/g6/final-rerun"
BIN = EV / "bin"

GO = "/opt/data/cache/scratch/toolchain/go/bin/go"
ENV = {
    "PATH": "/opt/data/cache/scratch/toolchain/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
    "HOME": "/opt/data",
    "GO": GO,
    "GOFLAGS": "-buildvcs=false",
    "GOMAXPROCS": "1",
    "GOGC": "100",
    "TMPDIR": "/tmp",
    "GOTOOLCHAIN": "local",
    "GOPATH": "/opt/data/cache/scratch/g0-gopath",
    "GOCACHE": "/opt/data/cache/scratch/g0-gocache",
    "GOMODCACHE": "/opt/data/cache/scratch/g0-gomodcache",
    "TZ": "Asia/Shanghai",
}
TASKSET = ["taskset", "-c", "0"]
ROUNDS = 7

FORMAL_PKG = {
    "gateway": [
        "BenchmarkRegistryAnonymousCacheHit",
        "BenchmarkRegistryPrivateBypass",
        "BenchmarkReplicaTargetsFourReplicas",
        "BenchmarkStreamBodySingleSourceNoHandover",
    ],
    "store": [
        "BenchmarkRegistryCandidates300",
        "BenchmarkDockerCandidates300",
        "BenchmarkLegacyPerSourceSamples300",
        "BenchmarkAddSourceHostG6",
    ],
    "runner": ["BenchmarkG6RoundLifecycle100"],
}
DIAG_PKG = {
    "gateway": [
        "BenchmarkRecoveryOwnedWriteChunk",
        "BenchmarkHandoverRingAppendAndCompare",
        "BenchmarkProbeBufferAppendAndDrain",
    ]
}
FORMAL_NAMES = [n for names in FORMAL_PKG.values() for n in names]
DIAG_NAMES = [n for names in DIAG_PKG.values() for n in names]
ALL_NAMES = FORMAL_NAMES + DIAG_NAMES

BENCH_RE = re.compile(
    r"^(Benchmark\S+)\s+(\d+)\s+([\d.]+)\s+ns/op"
    r"(?:\s+([\d.]+)\s+[A-Za-z]+/s)?"
    r"(?:\s+([\d.]+)\s+B/op)?"
    r"(?:\s+(\d+)\s+allocs/op)?"
)


def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def log(msg):
    print(f"[{datetime.datetime.now().isoformat(timespec='seconds')}] {msg}", flush=True)


def df_line():
    out = subprocess.check_output(["df", "-P", "/opt/data/cache/scratch"], text=True)
    return out.strip().splitlines()[-1]


def run(cmd, cwd, env=ENV):
    p = subprocess.run(TASKSET + cmd, cwd=cwd, env=env, capture_output=True, text=True)
    if p.returncode != 0:
        raise RuntimeError(f"cmd failed rc={p.returncode}: {' '.join(cmd)}\nSTDOUT:\n{p.stdout}\nSTDERR:\n{p.stderr}")
    return p.stdout + p.stderr


def compile_all():
    BIN.mkdir(parents=True, exist_ok=True)
    manifest = {}
    for side, tree in (("base", BASE), ("cand", REPO)):
        for pkg in ("gateway", "store", "runner"):
            out = BIN / f"{side}-{pkg}.test"
            run([GO, "test", "-c", "-o", str(out), f"./internal/{pkg}"], tree)
            manifest[f"{side}-{pkg}"] = sha256(out)
            log(f"compiled {side}-{pkg}.test sha256={manifest[f'{side}-{pkg}']}")
    # candidate A/A byte-identical copies (compile once, copy)
    for pkg in ("gateway", "store", "runner"):
        a = BIN / f"cand-{pkg}.test"
        b = BIN / f"cand-a-{pkg}.test"
        c = BIN / f"cand-b-{pkg}.test"
        shutil.copyfile(a, b)
        shutil.copyfile(b, c)
        hb, hc = sha256(b), sha256(c)
        with open(b, "rb") as fb, open(c, "rb") as fc:
            ident = fb.read() == fc.read()
        if hb != hc or not ident:
            raise RuntimeError(f"A/A copies differ for {pkg}")
        manifest[f"cand-a-{pkg}"] = hb
        manifest[f"cand-b-{pkg}"] = hc
        manifest[f"cand-a-{pkg}_cmp"] = "byte-identical"
    (BIN / "SHA256SUMS.json").write_text(json.dumps(manifest, indent=2) + "\n")
    log(f"df peak checkpoint: {df_line()}")
    return manifest


def bench_once(binary, name, tag, raw_log, samples):
    cmd = [
        str(binary),
        "-test.run=^$",
        f"-test.bench=^{name}$",
        "-test.cpu=1",
        "-test.benchtime=1s",
        "-test.benchmem",
        "-test.count=1",
    ]
    out = run(cmd, REPO)
    raw_log.write(f"=== {tag} {' '.join(cmd)} ===\n{out}")
    found = None
    for line in out.splitlines():
        m = BENCH_RE.match(line.strip())
        if m and m.group(1) == name:
            found = (float(m.group(3)), float(m.group(5)), int(m.group(6)), line.strip())
            break
    if found is None:
        raise RuntimeError(f"no benchmark line for {name} in {tag}:\n{out}")
    ns_op, b_op, allocs, raw = found
    samples.append({
        "tag": tag, "benchmark": name, "ns_op": ns_op,
        "B_op": b_op, "allocs_op": allocs, "raw": raw,
        "ts": datetime.datetime.now().isoformat(timespec="seconds"),
        "df": df_line(),
    })
    return found


def collect(phase, pkg_map, binaries, labels, rounds=ROUNDS):
    """Interleaved rounds with odd/even order alternation.

    binaries: label -> pkg -> path
    labels: pair of labels to alternate, e.g. ('a','b') or ('base','cand')
    """
    out_dir = EV / phase
    out_dir.mkdir(parents=True, exist_ok=True)
    raw_path = out_dir / "raw.log"
    samples = []
    with open(raw_path, "a") as raw_log:
        for r in range(1, rounds + 1):
            order = labels if r % 2 == 1 else tuple(reversed(labels))
            for pkg, names in pkg_map.items():
                for label in order:
                    binary = binaries[label][pkg]
                    for name in names:
                        tag = f"{phase.upper()} R{r} {label} {pkg}"
                        ns_op, b_op, allocs, raw = bench_once(binary, name, tag, raw_log, samples)
                        print(f"{tag} {raw}", flush=True)
            log(f"{phase} round {r} done; order={order}; df={df_line()}")
    # archive per-benchmark samples
    for name in sorted({s["benchmark"] for s in samples}):
        p = out_dir / f"{name}.jsonl"
        with open(p, "a") as f:
            for s in samples:
                if s["benchmark"] == name:
                    f.write(json.dumps(s, ensure_ascii=False) + "\n")
    with open(out_dir / "samples.jsonl", "a") as f:
        for s in samples:
            f.write(json.dumps(s, ensure_ascii=False) + "\n")
    log(f"{phase} complete: {len(samples)} samples; df peak checkpoint: {df_line()}")


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("mode", choices=["compile", "aa", "formal", "diag", "all"])
    ap.add_argument("--rounds", type=int, default=ROUNDS)
    args = ap.parse_args()
    EV.mkdir(parents=True, exist_ok=True)
    if not (BIN / "SHA256SUMS.json").exists() or args.mode == "compile":
        compile_all()
    if args.mode in ("aa", "all"):
        binaries = {
            "a": {p: BIN / f"cand-a-{p}.test" for p in ("gateway", "store", "runner")},
            "b": {p: BIN / f"cand-b-{p}.test" for p in ("gateway", "store", "runner")},
        }
        collect("aa", FORMAL_PKG, binaries, ("a", "b"), args.rounds)
    if args.mode in ("formal", "all"):
        binaries = {
            "base": {p: BIN / f"base-{p}.test" for p in ("gateway", "store", "runner")},
            "cand": {p: BIN / f"cand-a-{p}.test" for p in ("gateway", "store", "runner")},
        }
        collect("formal", FORMAL_PKG, binaries, ("base", "cand"), args.rounds)
    if args.mode in ("diag", "all"):
        binaries = {
            "a": {"gateway": BIN / "cand-a-gateway.test"},
            "b": {"gateway": BIN / "cand-b-gateway.test"},
        }
        collect("diag", DIAG_PKG, binaries, ("a", "b"), args.rounds)


if __name__ == "__main__":
    main()
