#!/opt/hermes/.venv/bin/python
"""对账：判定器报告 vs 不 import 判定器的独立复算，逐字段 stat delta。"""
import json
from pathlib import Path

R = Path('/opt/data/cache/scratch/ml3530-g6slots')
OUT = R / 'ms-g6-async-final3-reconcile.json'
FIELDS = {'n': 'n', 'throughput_bps': 'throughput_bps',
          'client_last_p50_us': 'client_last_p50_us', 'client_last_p95_us': 'client_last_p95_us',
          'body_first_p50_us': 'body_first_p50_us', 'cpu_us_per_request': 'cpu_us_per_request',
          'cpu_us_per_request_p50': 'cpu_p50_us_per_request',
          'cpu_us_per_request_p95': 'cpu_p95_us_per_request',
          'rchar_per_request': 'rchar_per_request'}
RUN = R / 'ms-g6-async-final3'
ind = json.loads((R / 'ms-g6-async-final3-independent.json').read_text())
rows, deltas = [], []
for n in (1, 2):
    ana = json.loads((RUN / f'analysis-round-{n:02d}.json').read_text())
    own = ind['rounds'][n - 1]
    assert ana['verdict'] == 'PASS' and not own['failures']
    assert ana['campaign_sha256'] == ind['campaign_sha256']
    for lab in ('base', 'cand'):
        for cell, a in ana['cells'][lab].items():
            b = own['cells'][lab][cell]
            for field, own_field in FIELDS.items():
                x, y = a[field], b[own_field]
                d = abs(x - y) if isinstance(x, (int, float)) and isinstance(y, (int, float)) else None
                if d is None or d > 1e-9:
                    deltas.append({'round': n, 'label': lab, 'cell': cell, 'field': field,
                                   'analyzer': x, 'independent': y})
    rows.append({'round': n, 'analyzer_verdict': ana['verdict'],
                 'independent_failures': len(own['failures'])})
rep = {'kind': 'G6_ANALYZER_INDEPENDENT_RECONCILE', 'rounds': rows,
       'stat_delta_count': len(deltas), 'stat_deltas': deltas,
       'campaign_sha256': ind['campaign_sha256'],
       'verdict': 'PASS' if not deltas and ind['consistent'] else 'FAIL'}
if OUT.exists() or OUT.is_symlink():
    raise SystemExit('refusing existing reconcile output')
OUT.write_text(json.dumps(rep, indent=2, ensure_ascii=False) + '\n')
print(json.dumps({'verdict': rep['verdict'], 'stat_delta_count': len(deltas)}, ensure_ascii=False))
