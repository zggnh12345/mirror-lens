#!/usr/bin/env python3
# G6 R0.7 采样：环境 TMPDIR=/dev/shm（tmpfs），输出写入 g6/r07/；串行执行。
import os, subprocess, sys, time, datetime, json

ROOT = "/opt/data/cache/scratch/ml-3.5.36"
BIN = os.path.join(ROOT, "g6", "r07bin")
EV = "/opt/data/cache/scratch/ml-3.5.36/repo/docs/evidence/3.5.36/g6/r07"
PKGS = {
    "gateway": "^(BENCH)$".replace("BENCH", "|".join([
        "BenchmarkRegistryAnonymousCacheHit",
        "BenchmarkRegistryPrivateBypass",
        "BenchmarkReplicaTargetsFourReplicas",
        "BenchmarkStreamBodySingleSourceNoHandover",
    ])),
    "store": "^(BENCH)$".replace("BENCH", "|".join([
        "BenchmarkAddSourceHostG6",
        "BenchmarkDockerCandidates300",
        "BenchmarkLegacyPerSourceSamples300",
        "BenchmarkRegistryCandidates300",
    ])),
    "runner": "^BenchmarkG6RoundLifecycle100$",
}
DIAG_RE = "^(BENCH)$".replace("BENCH", "|".join([
    "BenchmarkRecoveryOwnedWriteChunk",
    "BenchmarkHandoverRingAppendAndCompare",
    "BenchmarkProbeBufferAppendAndDrain",
]))

ENV = dict(os.environ)
ENV["TMPDIR"] = "/dev/shm"
ENV["GOTOOLCHAIN"] = "local"
ENV["GOFLAGS"] = "-buildvcs=false"


def env_header():
    out = ["TMPDIR=%s GOTOOLCHAIN=%s GOFLAGS=%s" % (ENV["TMPDIR"], ENV["GOTOOLCHAIN"], ENV["GOFLAGS"])]
    try:
        p = subprocess.run(["df", "-h", "/dev/shm"], capture_output=True, text=True, timeout=10)
        out.append("df -h /dev/shm:\n" + p.stdout.strip())
    except Exception as e:  # noqa: BLE001
        out.append("df failed: %s" % e)
    return "\n".join(out) + "\n"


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
        f.write("env: %s\n" % env_header().replace("\n", " | "))
        f.write("cmd: %s\nrc: %d duration_s: %.3f\n" % (" ".join(cmd), rc, dt))
        f.write("--- stdout ---\n" + out)
        if err:
            f.write("--- stderr ---\n" + err)
        df_log("bench", title)


def df_note():
    try:
        p = subprocess.run(["df", "-k", "/dev/shm"], capture_output=True, text=True, timeout=10)
        return " ".join(p.stdout.split())
    except Exception as e:  # noqa: BLE001
        return "df failed: %s" % e


def df_log(phase, title):
    with open(os.path.join(EV, "df-log.jsonl"), "a") as f:
        f.write('{"ts": "%s", "phase": "%s", "title": %s, "df": "%s"}\n'
                % (datetime.datetime.now().isoformat(timespec="seconds"), phase,
                   json.dumps(title), df_note()))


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
    open(os.path.join(EV, "df-log.jsonl"), "w").close()
    # A/A 需要同字节双份副本：生成 base-b / cand-b 并校验逐字节一致
    import hashlib, shutil
    sums = {}
    for pre in ("base", "cand"):
        for pkg in ("gateway", "store", "runner"):
            src = os.path.join(BIN, "%s-%s.test" % (pre, pkg))
            dst = os.path.join(BIN, "%s-b-%s.test" % (pre, pkg))
            shutil.copyfile(src, dst)
            h = [hashlib.sha256(open(p, "rb").read()).hexdigest() for p in (src, dst)]
            if h[0] != h[1]:
                raise SystemExit("copy mismatch %s %s" % (src, h))
            sums["%s-%s" % (pre, pkg)] = h[0]
    with open(os.path.join(EV, "aa-binary-sha256.txt"), "w") as f:
        for k in sorted(sums):
            f.write("%s  %s.test / %s-b.test (identical)\n" % (sums[k], k, k))
    print("A/A copies verified", flush=True)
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
