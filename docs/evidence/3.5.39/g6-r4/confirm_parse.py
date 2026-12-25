#!/usr/bin/env python3
"""§3.1.1 confirmatory retest mechanical recompute (read-only over raw logs).

Pre-declared judgment (PLAN-G6-FREEZE.txt r4):
- enlarged samples: 25 base + 25 cand (interleaved rounds archived in raw/)
- median (P50) relative diff of cand vs base; B/op and allocs/op medians
- exact one-sided Mann-Whitney (cand slower) via rank-sum DP enumeration
  over all labelings with tie handling by permutation of observed values
- Holm over the 1-item exploratory family (p unchanged)
Decision per skill §3.1.1(3): confirmatory median back inside the operating
band AND B/op/allocs meeting thresholds -> item judged measurement noise;
still over band or allocation regression -> FAIL stands.
"""
import re, json, itertools, math, os, sys
from collections import Counter

EVD = os.path.dirname(os.path.abspath(__file__))
RAW = os.path.join(EVD, 'raw')

def median(v):
    s = sorted(v); n = len(s)
    return s[n // 2] if n % 2 else 0.5 * (s[n // 2 - 1] + s[n // 2])

def percentile(v, q):
    s = sorted(v); n = len(s)
    if n == 1: return s[0]
    pos = (n - 1) * q
    lo = int(math.floor(pos)); hi = min(lo + 1, n - 1)
    return s[lo] + (s[hi] - s[lo]) * (pos - lo)

def mw_exact_onesided_slower(base, cand):
    """Exact p = P(U_cand >= U_obs) under random labeling of pooled values.

    U_cand = R_cand - n2(n2+1)/2 with midranks for ties. Enumerate all
    C(n, n2) labelings when feasible (25+25 -> C(50,25) ~ 1.26e14 too big),
    so use DP over subsets by sorted unique values with tie blocks:
    group identical values; DP over counts of cand picks per group.
    """
    n1, n2 = len(base), len(cand)
    pooled = sorted([(v, 0) for v in base] + [(v, 1) for v in cand])
    # midranks per position
    ranks = []
    i = 0
    while i < len(pooled):
        j = i
        while j + 1 < len(pooled) and pooled[j + 1][0] == pooled[i][0]:
            j += 1
        avg = (i + 1 + j + 1) / 2.0
        ranks.extend([avg] * (j - i + 1))
        i = j + 1
    R_obs = sum(ranks[k] for k in range(len(pooled)) if pooled[k][1] == 1)
    # DP: dp[c] = number of ways to pick c cand items with rank-sum tracking
    # We need distribution of rank sum: use dict rank_sum -> count, scaled x2 to ints.
    from math import comb
    # group positions by identical value (identical midrank)
    groups = []
    i = 0
    while i < len(pooled):
        j = i
        while j + 1 < len(pooled) and pooled[j + 1][0] == pooled[i][0]:
            j += 1
        groups.append((ranks[i], j - i + 1))
        i = j + 1
    # dp[(picked, rank_sum_x2)] = count
    dp = {(0, 0): 1}
    for rk, sz in groups:
        rk2 = int(round(rk * 2))
        ndp = {}
        for (picked, ssum), cnt in dp.items():
            for take in range(0, min(sz, n2 - picked) + 1):
                key = (picked + take, ssum + take * rk2)
                ndp[key] = ndp.get(key, 0) + cnt * comb(sz, take)
        dp = ndp
    total = comb(n1 + n2, n2)
    R_obs_x2 = int(round(R_obs * 2))
    tail = sum(cnt for (picked, ssum), cnt in dp.items() if picked == n2 and ssum >= R_obs_x2)
    return tail / total, R_obs

line_re = re.compile(r'^(Benchmark\w+)(?:-\d+)?\s+(\d+)[\s\t]+([\d.]+) ns/op(?:\s+[\d.]+ MB/s)?[\s\t]+(\d+) B/op[\s\t]+(\d+) allocs/op', re.M)

samples = {'base': {'ns': [], 'B': [], 'allocs': []}, 'cand': {'ns': [], 'B': [], 'allocs': []}}
for side in ('base', 'cand'):
    for r in range(1, 26):
        p = os.path.join(RAW, f'confirm-r{r}-{side}.log')
        assert os.path.exists(p), f'missing {p}'
        txt = open(p).read()
        assert 'RC=0' in txt, f'non-zero rc in {p}'
        m = line_re.search(txt)
        assert m, f'no bench line in {p}'
        samples[side]['ns'].append(float(m.group(3)))
        samples[side]['B'].append(int(m.group(4)))
        samples[side]['allocs'].append(int(m.group(5)))

out = {'benchmark': 'BenchmarkSourceResultOldAPI', 'n_base': len(samples['base']['ns']), 'n_cand': len(samples['cand']['ns'])}
for metric in ('ns', 'B', 'allocs'):
    b, c = samples[metric == 'ns' and 'base' or 'base'][metric], samples['cand'][metric]
    p, _ = mw_exact_onesided_slower(b, c)
    out[metric] = {
        'base_samples': b, 'cand_samples': c,
        'base_median': median(b), 'cand_median': median(c),
        'base_p95': percentile(b, 0.95), 'cand_p95': percentile(c, 0.95),
        'p_exact_onesided_slower': p,
        'holm_p': p,  # 1-item family
        'rel_diff_pct': (median(c) - median(b)) / median(b) * 100 if median(b) else 0.0,
        'significant_slower': p < 0.05,
    }

ns_band = abs(out['ns']['rel_diff_pct']) <= 5.0
alloc_ok = out['allocs']['cand_median'] <= out['allocs']['base_median']
b_ok = abs(out['B']['rel_diff_pct']) <= 1.0
noise = ns_band and alloc_ok and b_ok and not out['ns']['significant_slower'] and not out['allocs']['significant_slower']
out['confirmatory_verdict'] = 'MEASUREMENT_NOISE' if noise else 'FAIL_STANDS'
out['samples'] = samples
with open(os.path.join(EVD, 'confirm-results.json'), 'w') as f:
    json.dump(out, f, indent=1, ensure_ascii=False)

print('base med ns', out['ns']['base_median'], 'cand med ns', out['ns']['cand_median'],
      'diff%', round(out['ns']['rel_diff_pct'], 2), 'p', out['ns']['p_exact_onesided_slower'])
print('B med', out['B']['base_median'], out['B']['cand_median'], 'allocs med', out['allocs']['base_median'], out['allocs']['cand_median'])
print('VERDICT', out['confirmatory_verdict'])
