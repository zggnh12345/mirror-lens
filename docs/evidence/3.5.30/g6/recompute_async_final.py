#!/opt/hermes/.venv/bin/python
"""独立 G6 复算：只读原始 JSONL，不 import analyze_v4.py。"""
import collections
import hashlib
import json
import math
from pathlib import Path

ROOT = Path('/opt/data/cache/scratch/ml3530-g6slots/ms-g6-async-final3')
OUT = Path('/opt/data/cache/scratch/ml3530-g6slots/ms-g6-async-final3-independent.json')
CELLS = {(31, 1): 24, (8 << 20, 1): 24, (8 << 20, 3): 24, (8 << 20, 8): 24,
         (64 << 20, 1): 24, (64 << 20, 3): 24, (64 << 20, 8): 24,
         (256 << 20, 1): 24, (256 << 20, 3): 24, (256 << 20, 8): 24}


def load(path):
    def bad(x):
        raise ValueError('non-finite ' + x)
    return json.loads(path.read_text(), parse_constant=bad)


def load_jsonl(path):
    out = []
    for line in path.read_text().splitlines():
        if not line.strip():
            continue
        def bad(x):
            raise ValueError('non-finite ' + x)
        out.append(json.loads(line, parse_constant=bad))
    return out


def pct(values, q):
    s = sorted(values)
    return s[max(0, math.ceil(q * len(s)) - 1)]


def cell_stats(path):
    rows = load_jsonl(path)
    by = collections.defaultdict(list)
    for r in rows:
        if r.get('kind') == 'sample':
            by[(r['size'], r['conc'])].append(r)
    out = {}
    for cell, rr in by.items():
        assert len(rr) == CELLS[cell], (cell, len(rr))
        bursts = {}
        for r in rr:
            bursts[r['burst']] = r
        assert len(bursts) == math.ceil(CELLS[cell] / cell[1])
        assert all(r['status'] == 200 and r['body_len'] == r['size'] and r['sha_ok'] is True
                   and r['up_ok'] is True and r['up_bytes'] == r['size'] and r['err'] == ''
                   and r['lock_fds'] == 0 and r['active_after'] == 0 and r['cache_ok'] is True
                   and r['recovery_inventory_ok'] is True and r['client_last_us'] < 120_000_000
                   and (not r['rec_meta_present'] or r['rec_meta_ok'] is True) for r in rr)
        cpu_per = [r['burst_cpu_us'] / r['conc'] for r in rr]
        out[cell] = {
            'n': len(rr),
            'burst_wall_us': sum(r['burst_wall_us'] for r in bursts.values()),
            'throughput_bps': sum(r['body_len'] for r in rr) * 1_000_000 / sum(r['burst_wall_us'] for r in bursts.values()),
            'client_last_p50_us': pct([r['client_last_us'] for r in rr], .5),
            'client_last_p95_us': pct([r['client_last_us'] for r in rr], .95),
            'body_first_p50_us': pct([r['body_first_us'] for r in rr], .5),
            'cpu_us_per_request': sum(r['burst_cpu_us'] for r in bursts.values()) / len(rr),
            'cpu_p50_us_per_request': pct(cpu_per, .5),
            'cpu_p95_us_per_request': pct(cpu_per, .95),
            'rchar_per_request': sum(r['burst_rchar'] for r in bursts.values()) / len(rr),
        }
    return out


def check(fails, gate, actual, limit, minimum=False):
    ok = actual >= limit if minimum else actual <= limit
    if not ok:
        fails.append({'gate': gate, 'actual': actual, 'limit': limit})


def round_report(n):
    d = {lab: cell_stats(ROOT / f'round-{n:02d}' / f'samples-{lab}.jsonl') for lab in ('base', 'cand')}
    env = load(ROOT / f'round-{n:02d}' / 'env.json')
    final = {lab: load_jsonl(ROOT / f'round-{n:02d}' / f'samples-{lab}.jsonl')[-1] for lab in ('base', 'cand')}
    fails = []
    for lab in ('base', 'cand'):
        f = final[lab]
        assert f['kind'] == 'final' and f['label'] == lab and f['lock_fds'] == 0
        assert f['ended_ns'] == env['formal_ended_ns']
        assert 5.0 <= f['idle_actual_s'] <= 5.2
        check(fails, f'final-rss-{lab}', f['vmrss_kb'], 1.5 * f['initial_rss_kb'] + 64 * 1024)
    for cell in CELLS:
        b, c = d['base'][cell], d['cand'][cell]
        size, conc = cell
        tag = f'{size}/c{conc}'
        check(fails, tag + '/rchar', c['rchar_per_request'], 1.3 * b['rchar_per_request'] + (8 << 20))
        check(fails, tag + '/cpu', c['cpu_us_per_request'], 3.5 * b['cpu_us_per_request'] + 5000)
        for q in ('p50', 'p95'):
            check(fails, tag + '/cpu-' + q, c['cpu_' + q + '_us_per_request'],
                  3.5 * b['cpu_' + q + '_us_per_request'] + 5000)
        if conc == 1:
            check(fails, tag + '/body-first', c['body_first_p50_us'], b['body_first_p50_us'] + 15000)
        check(fails, tag + '/small-p50' if size == 31 else tag + '/concurrency-p50',
              c['client_last_p50_us'],
              2 * b['client_last_p50_us'] + 50000 if size == 31 else 2.5 * b['client_last_p50_us'] + 200000)
        check(fails, tag + '/throughput', c['throughput_bps'], .6 * b['throughput_bps'], minimum=True)
        if conc == 1:
            check(fails, tag + '/p50', c['client_last_p50_us'], 2 * b['client_last_p50_us'] + 100000)
            check(fails, tag + '/p95', c['client_last_p95_us'], 2.5 * b['client_last_p95_us'] + 200000)
    for conc in (1, 3, 8):
        big, small = d['cand'].get((256 << 20, conc)), d['cand'].get((64 << 20, conc))
        if big and small:
            check(fails, f'linear-rchar-c{conc}', big['rchar_per_request'] / max(small['rchar_per_request'], 1), 5)
            if conc == 1:
                check(fails, 'linear-time-c1', big['client_last_p50_us'] / max(small['client_last_p50_us'], 1), 5)
    return {'round': n, 'failures': fails, 'cells': {lab: {f'{s}/c{c}': v for (s, c), v in d[lab].items()} for lab in d}}


camp = load(ROOT / 'campaign-result.json')
rep = {'kind': 'INDEPENDENT_RECOMPUTE_ASYNC_FINAL3_G6', 'source': 'raw samples only; no analyzer import',
       'campaign_sha256': camp['campaign_sha256'],
       'campaign_result_sha256': hashlib.sha256((ROOT / 'campaign-result.json').read_bytes()).hexdigest(),
       'rounds': [round_report(1), round_report(2)]}
rep['overall'] = 'PASS' if all(not r['failures'] for r in rep['rounds']) else 'FAIL'
rep['recorded'] = camp.get('verdict')
rep['consistent'] = rep['overall'] == rep['recorded']
rep['sha256'] = hashlib.sha256(json.dumps(rep, sort_keys=True).encode()).hexdigest()
if OUT.exists() or OUT.is_symlink():
    raise SystemExit('refusing existing independent output')
OUT.write_text(json.dumps(rep, indent=2, ensure_ascii=False) + '\n')
print(json.dumps({'overall': rep['overall'], 'recorded': rep['recorded'], 'consistent': rep['consistent'],
                  'failures': [len(r['failures']) for r in rep['rounds']]}, ensure_ascii=False))
