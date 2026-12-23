#!/usr/bin/env python3
"""TTFB候选侧自配对A/A代用复测（R0.4第8.2 TTFB档(2)）。

分组预声明（开跑前写死，不事后择利）：
  单二进制 ttfb-cand.bin 交错12对：pair 奇数 (a=cand-first, b=cand-second)，
  偶数互换 (a=cand-second？) —— 实际执行序按 ORDER 预声明：
  每对先跑 slot-a 后跑 slot-b（slot 仅为执行序标签，非二进制身份）；
  分析时按执行序奇偶分两组：组A = 每对执行序第1个样本（n=12），组B = 第2个样本（n=12）。
  中位相对差 = (median(B)-median(A))/median(A)；MW 单侧 greater（B 组更慢方向，
  双侧亦算）精确枚举 C(24,12)（doubled midranks，与 analyze_g6.py 同口径）。
  方向说明：自配对无「候选更慢」语义，MW 取双侧精确 p，另报单侧 greater 供参考；
  判定用双侧 p > 0.05（与A/A双侧定义一致）。
环境与 run_g6/run_ttfb 同：taskset -c 0,GOMAXPROCS=1,GOGC=100,TMPDIR=/tmp,GOTOOLCHAIN=local,GOFLAGS=-buildvcs=false。
"""
import json, os, statistics, subprocess, time
from pathlib import Path

REPO = Path("/opt/data/cache/scratch/ml-3.5.36/repo")
BIN = REPO / "docs/evidence/3.5.37/g6/final-rerun/bin"
OUT = REPO / "docs/evidence/3.5.37/g6/amplified-confirm"
ENV = dict(os.environ)
ENV.update({"GOFLAGS": "-buildvcs=false", "GOMAXPROCS": "1", "GOGC": "100",
            "TMPDIR": "/tmp", "GOTOOLCHAIN": "local",
            "PATH": "/opt/data/cache/scratch/toolchain/go/bin:" + os.environ.get("PATH", "")})
PAIRS = 12

def main():
    samples = []
    for i in range(1, PAIRS + 1):
        for slot in (0, 1):  # slot 0 = 组A(先行), slot 1 = 组B(后行); 奇偶对额外互换执行间隔无二进制差异
            cmd = ["taskset", "-c", "0", str(BIN / "ttfb-cand.bin"),
                   "-variant", "cand", "-run", str(i), "-mb", "8"]
            p = subprocess.run(cmd, env=ENV, capture_output=True, text=True)
            if p.returncode != 0:
                raise RuntimeError(f"rc={p.returncode}: {p.stdout}\n{p.stderr}")
            rec = json.loads(p.stdout.strip().splitlines()[-1])
            rec.update({"phase": "ttfb-self-aa", "pair": i, "slot": slot,
                        "group": "A" if slot == 0 else "B",
                        "ts": time.strftime("%FT%T")})
            assert rec["status_code"] == 200 and rec["first_chunk_bytes"] < rec["body_bytes"]
            samples.append(rec)
            print(f"selfaa pair{i} slot{slot} ({rec['group']}): client={rec['client_ttfb_ms']:.4f} "
                  f"flush={rec['handler_flush_ms']:.4f} total={rec['total_ms']:.1f}", flush=True)
    with open(OUT / "ttfb-self-aa.jsonl", "w") as f:
        for s in samples:
            f.write(json.dumps(s) + "\n")

    a = [s["client_ttfb_ms"] for s in samples if s["group"] == "A"]
    b = [s["client_ttfb_ms"] for s in samples if s["group"] == "B"]
    ma, mb = statistics.median(a), statistics.median(b)
    rel = (mb - ma) / ma * 100

    # 精确单侧/双侧 MW（doubled midranks 枚举，C(24,12)=2704156 组较小，改用DP子集计数midrank和分布）
    import itertools
    from collections import Counter
    pooled = sorted(a + b)
    ranks = {}
    i = 0
    while i < len(pooled):
        j = i
        while j + 1 < len(pooled) and pooled[j + 1] == pooled[i]:
            j += 1
        avg2 = (i + 1 + j + 1)  # doubled midrank
        for k in range(i, j + 1):
            ranks[pooled[k]] = avg2
        i = j + 1
    cnt = Counter(ranks[x] for x in b)
    # DP: subsets of size 12 from 24 items with given doubled-rank sum
    dp = [Counter() for _ in range(13)]
    dp[0][0] = 1
    for r in (ranks[x] for x in pooled):
        for k in range(11, -1, -1):
            for s, c in list(dp[k].items()):
                dp[k + 1][s + r] += c
    dist = dp[12]
    total = sum(dist.values())
    obs = sum(ranks[x] for x in b)
    mu2 = 12 * (24 + 1)  # doubled: E[sum]= n*(N+1) since doubled rank sum scale *2? avg doubled rank = N+1
    p_greater = sum(c for s, c in dist.items() if s >= obs) / total
    p_two = 2 * min(p_greater, sum(c for s, c in dist.items() if s <= obs) / total)
    p_two = min(1.0, p_two)
    summary = {
        "grouping": "A=每对执行序第1样本(n=12), B=第2样本(n=12); 同一ttfb-cand.bin, slot仅执行序标签",
        "median_A_ms": ma, "median_B_ms": mb, "rel_B_vs_A_pct": rel,
        "mw_exact_two_sided_p": p_two, "mw_exact_greater_p": p_greater,
        "n_A": len(a), "n_B": len(b),
        "verdict": "PASS" if abs(rel) <= 5.0 and p_two > 0.05 else "FAIL",
    }
    print(json.dumps(summary, indent=2))
    (OUT / "ttfb-self-aa-summary.json").write_text(json.dumps(summary, indent=2) + "\n")

if __name__ == "__main__":
    main()
