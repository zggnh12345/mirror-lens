#!/usr/bin/env python3
"""G6 §8.3 TTFB three-metric paired runner (serial, cold-cache MISS, stdlib only)."""
import argparse
import json
import os
import statistics
import subprocess
import time
from pathlib import Path

EV = Path("/opt/data/cache/scratch/ml-3.5.36/repo/docs/evidence/3.5.37/g6/r05-fa17de1")
G6 = Path("/opt/data/cache/scratch/ml-3.5.36/repo/docs/evidence/3.5.37/g6/r05-fa17de1/bin")
OUT = EV / "ttfb"
OUT.mkdir(parents=True, exist_ok=True)
ENV = dict(os.environ)
ENV.update({
    "GOFLAGS": "-buildvcs=false", "GOMAXPROCS": "1", "GOGC": "100",
    "TMPDIR": "/tmp", "GOTOOLCHAIN": "local",
})
PAIRS = 4
ORDER = [("base", "cand"), ("cand", "base"), ("base", "cand"), ("cand", "base")][:PAIRS]


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--report-only", action="store_true")
    args = ap.parse_args()
    samples = []
    if args.report_only:
        samples = [json.loads(l) for l in (OUT / "samples.jsonl").read_text().splitlines() if l.strip()]
    else:
        for idx, (v1, v2) in enumerate(ORDER, 1):
            for variant in (v1, v2):
                cmd = ["taskset", "-c", "0", str(G6 / f"ttfb-{variant}.bin"),
                       "-variant", variant, "-run", str(idx), "-mb", "8"]
                p = subprocess.run(cmd, env=ENV, capture_output=True, text=True)
                if p.returncode != 0:
                    raise RuntimeError(f"ttfb harness failed {cmd}: {p.stderr}")
                rec = json.loads(p.stdout.strip().splitlines()[-1])
                rec["pair"] = idx
                samples.append(rec)
                print(f"pair {idx} {variant}: handler_flush={rec['handler_flush_ms']:.3f}ms "
                      f"client_ttfb={rec['client_ttfb_ms']:.3f}ms ttfb_param={rec['ttfb_param_ms']:.3f}ms "
                      f"total={rec['total_ms']:.1f}ms first_chunk={rec['first_chunk_bytes']}B cache={rec['cache_header']}", flush=True)
        with open(OUT / "samples.jsonl", "w") as f:
            for s in samples:
                f.write(json.dumps(s, ensure_ascii=False) + "\n")

    base = [s for s in samples if s["variant"] == "base"]
    cand = [s for s in samples if s["variant"] == "cand"]
    assert len(base) >= 3 and len(cand) >= 3

    def med(vals):
        return statistics.median(vals)

    keys = [
        ("handler_flush_ms", "(1) Handler->Flush return [attribution only]"),
        ("client_ttfb_ms", "(2) real client TTFB [PRIMARY]"),
        ("ttfb_param_ms", "(3) existing ttfb param upstreamRequestFrom [separate]"),
    ]
    lines = [
        "G6 §8.3 TTFB THREE METRICS (cold-cache MISS, same file, same host, interleaved pairs)",
        "upstream: 8 MiB fixed body, 64KiB chunks, 30ms inter-chunk delay; MaxBytes=1MiB forces streaming",
        "cold cache: fresh temp DB+cache dir per run; cache_header=" + ",".join(sorted({s["cache_header"] for s in samples}))
        + f"; cache_hit max={max(s['cache_hit'] for s in samples):.0f}",
        "pairs: 4 (base,cand) / (cand,base) / (base,cand) / (cand,base); 4 samples per variant >= 3 required",
        f"body SHA-256 (both variants, all runs): {samples[0]['sha256']}",
        "",
    ]
    medians = {}
    for k, label in keys:
        mb, mc = med([s[k] for s in base]), med([s[k] for s in cand])
        rel = (mc - mb) / mb * 100 if mb else 0.0
        medians[k] = (mb, mc, rel)
        lines += [
            label,
            f"  baseline median = {mb:.4f} ms   samples = {[round(s[k], 4) for s in base]}",
            f"  candidate median = {mc:.4f} ms  samples = {[round(s[k], 4) for s in cand]}",
            f"  candidate - baseline = {rel:+.3f}% (negative = candidate faster; small point differences are not claimed as improvements)",
        ]
    lines.append("")
    # T18 first-segment streaming check
    t18_ok = all(
        s["first_chunk_bytes"] < s["body_bytes"] and s["last_chunk_client_ms"] > s["first_chunk_client_ms"] * 10
        for s in samples
    )
    lines += [
        "T18 first-segment streaming (no full-buffer regression):",
        f"  first_chunk_bytes min/max = {min(s['first_chunk_bytes'] for s in samples)}/{max(s['first_chunk_bytes'] for s in samples)} of {samples[0]['body_bytes']} bytes",
        f"  first_chunk_client_ms median base/cand = {med([s['first_chunk_client_ms'] for s in base]):.3f}/{med([s['first_chunk_client_ms'] for s in cand]):.3f} ms",
        f"  total_ms median base/cand = {med([s['total_ms'] for s in base]):.1f}/{med([s['total_ms'] for s in cand]):.1f} ms",
        f"  T18_STREAMING={'OK' if t18_ok else 'REGRESSION'}",
        "",
    ]
    # Primary verdict: client TTFB median relative difference <=5% (A/A noise band reference)
    client_rel = medians["client_ttfb_ms"][2]
    verdict = "PASS" if abs(client_rel) <= 5.0 and t18_ok and all(s["cache_hit"] == 0 for s in samples) else "FAIL"
    lines += [
        f"TTFB_T18_STREAMING={'OK' if t18_ok else 'REGRESSION'}",
        f"TTFB_VERDICT={verdict}",
        "note: (1) Flush return is attribution only; (2) real client TTFB is primary; (3) ttfb param is listed separately; not mixed.",
    ]
    (EV / "ttfb-three-metrics.txt").write_text("\n".join(lines) + "\n")
    print("\n".join(lines))


if __name__ == "__main__":
    main()
