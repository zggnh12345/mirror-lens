#!/usr/bin/env python3
"""G6 解析与判定：从 g6/raw 原始日志重算分位、精确 Mann-Whitney + Holm、A/A 噪声门。"""
import glob, json, math, os, re, sys
from itertools import combinations

EVD = os.path.dirname(os.path.abspath(__file__))
RAW = os.path.join(EVD, 'raw')

BENCH_RE = re.compile(r'^(Benchmark\w+)(?:-\d+)?\s+(\d+)\s+([\d.]+) ns/op(?:\s+[\d.]+ MB/s)?\s+(\d+) B/op\s+(\d+) allocs/op')

def parse_raw():
    data = {'formal': {}, 'aa': {}}  # kind -> bench -> side -> list[dict]
    for path in sorted(glob.glob(os.path.join(RAW, '*.log'))):
        base = os.path.basename(path)
        m = re.match(r'(formal|aa)-(base|cand|aa)-r(\d+)-(\w+)\.log', base)
        if not m:
            continue
        kind, side, rnd, pkg = m.groups()
        for line in open(path, encoding='utf-8', errors='replace'):
            mm = BENCH_RE.match(line.strip())
            if not mm:
                continue
            name = mm.group(1)
            rec = {'ns': float(mm.group(3)), 'B': int(mm.group(4)), 'allocs': int(mm.group(5)), 'round': int(rnd)}
            data[kind].setdefault(name, {}).setdefault(side, []).append(rec)
    return data

def pct(xs, p):
    xs = sorted(xs)
    if not xs:
        return None
    if len(xs) == 1:
        return xs[0]
    k = (len(xs) - 1) * p
    f = math.floor(k)
    c = math.ceil(k)
    if f == c:
        return xs[int(k)]
    return xs[f] + (xs[c] - xs[f]) * (k - f)

def midranks(vals):
    order = sorted(range(len(vals)), key=lambda i: vals[i])
    ranks = [0.0] * len(vals)
    i = 0
    while i < len(order):
        j = i
        while j + 1 < len(order) and vals[order[j + 1]] == vals[order[i]]:
            j += 1
        r = (i + j) / 2.0 + 1.0
        for k in range(i, j + 1):
            ranks[order[k]] = r
        i = j + 1
    return ranks

def mw_exact(a, b, one_sided=True):
    """返回 (U_cand_greater, p)。a=base 样本, b=cand 样本；候选更慢 = b 更大。"""
    pooled = list(a) + list(b)
    n1, n2 = len(a), len(b)
    ranks = midranks(pooled)
    obs = sum(ranks[n1:]) - n2 * (n2 + 1) / 2.0  # U for cand(b) greater
    total = 0
    ge = 0
    lt = 0
    for idx in combinations(range(n1 + n2), n2):
        s = sum(ranks[i] for i in idx) - n2 * (n2 + 1) / 2.0
        total += 1
        if s >= obs - 1e-9:
            ge += 1
        if s <= obs + 1e-9:
            lt += 1
    if one_sided:
        p = ge / total
    else:
        p = min(1.0, 2 * min(ge, lt) / total)
    return obs, p

def holm(pvals):
    """输入 [(key,p)], 返回 {key: p_adj}"""
    order = sorted(pvals, key=lambda x: x[1])
    m = len(order)
    adj = {}
    prev = 0.0
    for i, (k, p) in enumerate(order):
        v = min(1.0, max(prev, (m - i) * p))
        adj[k] = v
        prev = v
    return adj

def median(xs):
    xs = sorted(xs)
    n = len(xs)
    if n % 2:
        return xs[n // 2]
    return (xs[n // 2 - 1] + xs[n // 2]) / 2.0

def analyze():
    data = parse_raw()
    formal = data['formal']
    aa = data['aa']
    out = {'benchmarks': {}, 'aa': {}, 'verdict': None}

    # ---- A/A gate ----
    aa_tests = []
    for name, sides in sorted(aa.items()):
        x = sides.get('cand', [])
        y = sides.get('aa', [])
        if len(x) < 7 or len(y) < 7:
            continue
        for metric in ('ns', 'B', 'allocs'):
            _, p = mw_exact([r[metric] for r in x], [r[metric] for r in y], one_sided=False)
            aa_tests.append(((name, metric), p))
    aa_adj = holm(aa_tests)
    aa_sig = {k: v for k, v in aa_adj.items() if v < 0.05}
    aa_rows = {}
    for name, sides in sorted(aa.items()):
        x = sides.get('cand', [])
        y = sides.get('aa', [])
        if len(x) < 7 or len(y) < 7:
            continue
        p50x, p50y = pct([r['ns'] for r in x], 0.5), pct([r['ns'] for r in y], 0.5)
        b_med_x, b_med_y = median([r['B'] for r in x]), median([r['B'] for r in y])
        al_x, al_y = median([r['allocs'] for r in x]), median([r['allocs'] for r in y])
        p50_rel = abs(p50x - p50y) / max(p50x, p50y, 1e-9) if p50x and p50y else 0
        b_rel = abs(b_med_x - b_med_y) / max(b_med_x, b_med_y, 1) if max(b_med_x, b_med_y) else 0
        aa_rows[name] = {
            'p50_cand': p50x, 'p50_aa': p50y, 'p50_rel_diff': p50_rel,
            'B_median_cand': b_med_x, 'B_median_aa': b_med_y, 'B_rel_diff': b_rel,
            'allocs_median_cand': al_x, 'allocs_median_aa': al_y,
            'sig_any': any(k[0] == name for k in aa_sig),
        }
    aa_pass = all((not r['sig_any']) and r['p50_rel_diff'] <= 0.05 and r['B_rel_diff'] <= 0.01 and r['allocs_median_cand'] == r['allocs_median_aa'] for r in aa_rows.values())
    out['aa'] = {'rows': aa_rows, 'pass': aa_pass, 'significant': [list(k) for k in aa_sig]}

    # ---- formal ----
    tests = []
    for name, sides in sorted(formal.items()):
        a = sides.get('base', [])
        b = sides.get('cand', [])
        if len(a) < 7 or len(b) < 7:
            continue
        for metric in ('ns', 'B', 'allocs'):
            _, p = mw_exact([r[metric] for r in a], [r[metric] for r in b], one_sided=True)
            tests.append(((name, metric), p))
    adj = holm(tests)
    fail = []
    improved = []
    rows = {}
    for name, sides in sorted(formal.items()):
        a = sides.get('base', [])
        b = sides.get('cand', [])
        if len(a) < 7 or len(b) < 7:
            continue
        row = {}
        for metric in ('ns', 'B', 'allocs'):
            xa = [r[metric] for r in a]
            xb = [r[metric] for r in b]
            pa = adj.get((name, metric), 1.0)
            med_a, med_b = median(xa), median(xb)
            status = 'equal'
            if pa < 0.05:
                if med_b > med_a:
                    status = 'slower'
                    fail.append((name, metric, pa, med_a, med_b))
                elif med_b < med_a:
                    status = 'faster'
                    improved.append((name, metric, pa, med_a, med_b))
            row[metric] = {
                'base_p50': pct(xa, 0.5), 'base_p95': pct(xa, 0.95),
                'cand_p50': pct(xb, 0.5), 'cand_p95': pct(xb, 0.95),
                'base_median': med_a, 'cand_median': med_b,
                'p_holm': pa, 'status': status,
                'base_samples': xa, 'cand_samples': xb,
            }
        rows[name] = row
    out['benchmarks'] = rows
    out['fail'] = [list(f) for f in fail]
    out['improved'] = [list(f) for f in improved]
    out['verdict'] = 'PASS' if (aa_pass and not fail) else ('INCONCLUSIVE' if not aa_pass else 'FAIL')
    json.dump(out, open(os.path.join(EVD, 'results.json'), 'w'), ensure_ascii=False, indent=2)

    # report table
    lines = []
    lines.append('# G6 性能对照报告（3.5.38）')
    lines.append('')
    lines.append(f"- 结论：**{out['verdict']}**（A/A gate: {'PASS' if aa_pass else 'FAIL'}；显著变慢项：{len(fail)}；显著变快项：{len(improved)}）")
    lines.append('- 基线 commit：55aa964bef6bdacef2730e6c18cabe5b4a387034（v3.5.37）')
    lines.append('- 候选 commit：47e48f7 (C1；HEAD 42fc904 为 docs-only)')
    lines.append('- 冻结：g6/PLAN-G6-FREEZE.txt（r2，sha256 54ad3a78d83c5e32682a1d697971a8ef17f7a32c17288f57539f0c1a071d88d7）')
    lines.append('- 方法：23 个 benchmark（其中 BenchmarkReplicaTargetsNoSelection 在基线与候选中同样失败：28/84 日志含该 FAIL，既有问题、不计入本次回归判定；实际有效样本 22 个），7 轮交错（奇 base→cand，偶 cand→base），`-test.cpu=1 -test.benchtime=1s -test.benchmem -test.count=1`，GOMAXPROCS=1 GOGC=100 TMPDIR=/tmp；判定单侧精确 Mann-Whitney + Holm α=0.05；A/A 用候选二进制同字节副本 7 轮。')
    lines.append('')
    lines.append('## A/A 噪声门')
    lines.append('')
    lines.append('| benchmark | P50 cand | P50 aa | P50 rel | B/op cand | B/op aa | allocs cand | allocs aa | 显著 |')
    lines.append('|---|---|---|---|---|---|---|---|---|')
    for name, r in sorted(aa_rows.items()):
        lines.append(f"| {name} | {r['p50_cand']:.1f} | {r['p50_aa']:.1f} | {r['p50_rel_diff']*100:.2f}% | {r['B_median_cand']} | {r['B_median_aa']} | {r['allocs_median_cand']} | {r['allocs_median_aa']} | {'是' if r['sig_any'] else '否'} |")
    lines.append('')
    lines.append('## 正式对照')
    lines.append('')
    lines.append('| benchmark | ns/op P50 base→cand | ns/op P95 base→cand | B/op base→cand | allocs base→cand | 判定 |')
    lines.append('|---|---|---|---|---|---|')
    for name, row in sorted(rows.items()):
        ns = row['ns']; bb = row['B']; al = row['allocs']
        verdicts = {ns['status'], bb['status'], al['status']}
        v = 'FAIL' if 'slower' in verdicts else ('IMPROVED' if 'faster' in verdicts else 'equal')
        lines.append(f"| {name} | {ns['base_p50']:.1f}→{ns['cand_p50']:.1f} | {ns['base_p95']:.1f}→{ns['cand_p95']:.1f} | {bb['base_median']}→{bb['cand_median']} | {al['base_median']}→{al['cand_median']} | {v} |")
    lines.append('')
    if fail:
        lines.append('## FAIL 明细')
        for f in fail:
            lines.append(f"- {f[0]} {f[1]}: p_holm={f[2]:.4g} base_med={f[3]} cand_med={f[4]}")
    lines.append('')
    lines.append('原始日志：`g6/raw/`；解析脚本：`g6/parse_g6.py`；结果 JSON：`g6/results.json`；二进制 SHA：`g6/BINARIES-SHA256.txt`。')
    open(os.path.join(EVD, 'PERFORMANCE.md'), 'w').write('\n'.join(lines) + '\n')
    print('verdict', out['verdict'], 'aa_pass', aa_pass, 'fail', len(fail), 'improved', len(improved))
    if fail:
        for f in fail:
            print('FAIL', f)

if __name__ == '__main__':
    analyze()
