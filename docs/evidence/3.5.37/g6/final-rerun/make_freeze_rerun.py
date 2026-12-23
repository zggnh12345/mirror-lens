#!/usr/bin/env python3
"""Pre-sampling freeze plan for R0.3 §8.2 single controlled whole-round rerun."""
import datetime
import hashlib
import os
import platform
import re
import subprocess
from pathlib import Path

ROOT = Path("/opt/data/cache/scratch/ml-3.5.36")
REPO = ROOT / "repo"
BASE = ROOT / "p3-baseline"
FINAL = REPO / "docs/evidence/3.5.37/g6/final"
EV = REPO / "docs/evidence/3.5.37/g6/final-rerun"
TASKBOOK = REPO / "docs/3.5.37-unattended-delivery-taskbook-R0.3.md"
FIXTURE_REL = "internal/gateway/stream_g6_bench_test.go"
EXPECTED_TASKBOOK = "f986db513cdd768aac746c5b14721658a2d5a8f51a548439824be2413630e66d"
EXPECTED_FIXTURE = "6fd7b8d60f3be08c7a9afcc8526fe7e12d3b1d82166f968e05e8e6b401f0ffff"
GO = "/opt/data/cache/scratch/toolchain/go/bin/go"
ENV = {
    "PATH": "/opt/data/cache/scratch/toolchain/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
    "HOME": "/opt/data", "GO": GO, "GOFLAGS": "-buildvcs=false",
    "GOMAXPROCS": "1", "GOGC": "100", "TMPDIR": "/tmp", "GOTOOLCHAIN": "local",
    "GOPATH": "/opt/data/cache/scratch/g0-gopath",
    "GOCACHE": "/opt/data/cache/scratch/g0-gocache",
    "GOMODCACHE": "/opt/data/cache/scratch/g0-gomodcache", "TZ": "Asia/Shanghai",
}


def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def run(cmd, cwd=None, env=None):
    return subprocess.check_output(cmd, cwd=cwd, env=env, text=True).strip()


cand = run(["git", "rev-parse", "HEAD"], REPO)
cand_time = run(["git", "log", "-1", "--format=%ci %s"], REPO)
base = run(["git", "rev-parse", "HEAD"], BASE)
base_time = run(["git", "log", "-1", "--format=%ci %s"], BASE)
tb_sha = sha256(TASKBOOK)
fr, fb = REPO / FIXTURE_REL, BASE / FIXTURE_REL
f_sha_r, f_sha_b = sha256(fr), sha256(fb)
cmp_rc = subprocess.run(["cmp", str(fr), str(fb)], capture_output=True).returncode
cand_bench = run([GO, "test", "-list", "^Benchmark", "./internal/gateway", "./internal/store", "./internal/runner"], REPO, ENV)
base_bench = run([GO, "test", "-list", "^Benchmark", "./internal/gateway", "./internal/store", "./internal/runner"], BASE, ENV)
cb = sorted(re.findall(r"^Benchmark\S+", cand_bench, re.M))
bb = sorted(re.findall(r"^Benchmark\S+", base_bench, re.M))
assert tb_sha == EXPECTED_TASKBOOK, "R0.3 taskbook changed"
assert f_sha_r == EXPECTED_FIXTURE and f_sha_b == EXPECTED_FIXTURE and cmp_rc == 0, "fixture mismatch"
assert cand == "ec116231857f829684645b02a349acce7a73a3db", "working HEAD changed"
assert base == "fb25614fcc21b2d0c8a5a06c8cbe3cf1e2bd8f9f", "baseline changed"
assert cb == bb, "benchmark list mismatch"
(EV / "bench-list-candidate.txt").write_text(cand_bench + "\n")
(EV / "bench-list-baseline.txt").write_text(base_bench + "\n")

# Copy frozen harness binaries from g6/final/bin (ttfb + equiv), never overwriting g6/final.
(EV / "bin").mkdir(parents=True, exist_ok=True)
for name in ("ttfb-base.bin", "ttfb-cand.bin", "base-equiv-gateway.test", "cand-equiv-gateway.test"):
    src, dst = FINAL / "bin" / name, EV / "bin" / name
    dst.write_bytes(src.read_bytes())
    assert sha256(src) == sha256(dst)

lines = [
    "G6 PERFORMANCE COMPARISON — R0.3 §8.2 SINGLE CONTROLLED WHOLE-ROUND RERUN (PRE-SAMPLING FREEZE)",
    "generated: " + datetime.datetime.now().astimezone().isoformat(timespec="seconds"),
    "=== TASKBOOK ===",
    "path: docs/3.5.37-unattended-delivery-taskbook-R0.3.md",
    "sha256: " + tb_sha,
    "expected: " + EXPECTED_TASKBOOK,
    "freeze record: docs/evidence/3.5.37/g1/PLAN-FREEZE-R0.3.txt",
    "R0.2 taskbook (byte-unchanged): 0e270edcbe44de88eba4d859a1b29f6ce46fc2501dcbe0bc55fec7e351e19874",
    "scope: §8.2 single controlled whole-round rerun (NOISE_ATTRIBUTED_CANDIDATE)",
    "=== COMMITS ===",
    "working HEAD (R0.3 frozen-doc commit): " + cand + " [" + cand_time + "]",
    "candidate FINAL_CODE_SHA (production tree, byte-identical to 6c5a497): 6c5a4974d35e333538f281367924ca8b57c11106",
    "baseline:  " + base + " [" + base_time + "]",
    "=== SHARED FIXTURE ===",
    "path: " + FIXTURE_REL,
    "repo sha256:      " + f_sha_r,
    "baseline sha256:  " + f_sha_b,
    "cmp: byte-identical (exit 0)" if cmp_rc == 0 else "cmp: MISMATCH",
    "expected: " + EXPECTED_FIXTURE,
    f"=== BENCHMARK LIST ({len(cb)}, identical in both trees) ===",
    f"count candidate: {len(cb)}",
    f"count baseline:  {len(bb)}",
    "bench list: identical",
    "=== ENVIRONMENT (FROZEN; verbatim identical to g6/final/PLAN-G6-FREEZE-final.txt:21-39) ===",
]
for k in ("GO", "GOFLAGS", "GOMAXPROCS", "GOGC", "TMPDIR", "GOTOOLCHAIN", "GOPATH", "GOCACHE", "GOMODCACHE", "TZ", "PATH", "HOME"):
    lines.append(f"{k}={ENV[k]}")
lines += [
    "CPU_BIND=taskset -c 0",
    "go version: " + run([GO, "version"]),
    "nproc: " + run(["nproc"]),
    "current affinity: " + run(["taskset", "-cp", str(os.getpid())]),
    "python3: " + run(["python3", "--version"]) + " (stdlib only; scipy NOT installed)",
    "host: " + platform.node() + "; kernel: " + platform.release() + "; uptime: " + run(["uptime"]),
    "=== DF PRE-SAMPLING ===",
    run(["df", "-P", "/opt/data/cache/scratch"]),
    "=== PROTOCOL (byte-identical logic to g6/final/run_g6.py & analyze_g6.py; only EV path redirected) ===",
    "serial execution only; no concurrent go test / benchmark processes",
    "attribution archive: docs/evidence/3.5.37/g6/noise-attribution/ (NOISE_ATTRIBUTED_CANDIDATE, 4/4 prerequisites PASS, dual review A2/B2 PASS)",
    "compile: go test -c -o <binary> ./internal/{gateway,store,runner} in each tree",
    "A/A: candidate-side 2 byte-identical copies (sha256sum cmp), 7 interleaved rounds, all 9 formal benchmarks; ns/op two-sided exact MW + Holm alpha=0.05; P50 rel diff <=5%, B/op median diff <=1%, allocs/op median equal",
    "Formal: baseline vs candidate interleaved 7 rounds, odd/even order alternation, all 9 benchmarks; -test.cpu=1 -test.benchtime=1s -test.benchmem -test.count=1; 3 metrics one-sided 'candidate slower' exact MW + Holm alpha=0.05; numeric gates OR-trigger => FAIL",
    "Diagnostics: 3 candidate-only benchmarks, A/A + absolute budgets (<=120000ns/<=1024B/<=2allocs; <=10000/<=1024/<=2; <=20000/<=131072/<=2)",
    "TTFB: 3 metrics (handler->Flush return attribution, real client TTFB primary, existing ttfb param separate); cold-cache MISS interleaved pairs >=3 per variant median; T18 first-segment streaming no full-buffer regression",
    "Equivalence: §8.4 eight items, TestP3SwitchOffEquivalence on both trees, switch OFF, g6/final-rerun/equivalence.jsonl",
    "P50/P95: 7-sample linear interpolation (type 7 / numpy default)",
    "Decision: only if BenchmarkAddSourceHostG6 returns within 5% AND all 9 items pass numeric gates + one-sided MW/Holm AND A/A, diag+TTFB+equivalence pass => G6 PASS; otherwise maintain FAIL, no second rerun, no criteria change, no tolerance",
    "Evidence root: docs/evidence/3.5.37/g6/final-rerun/ (g6/final/ and g6/ run1 evidence untouched)",
]
(EV / "PLAN-G6-FREEZE-R0.3-rerun.txt").write_text("\n".join(lines) + "\n")
print("\n".join(lines[:22]))
