"""G8 实机降级读回：3.5.30(ms-tree) 写数据 → 停服 → 3.5.29 同目录启动 → 仍能正确服务。

场景：
A. 正常发布后的 blob（偶数完整下载）。
B. 崩溃残留：只下了 96MiB 的 blob，留下 .part/.json（3.5.29 不认识该 namespace）。
  3.5.29 启动后应忽略/保留，且能整份重下，不得把已发布 blob 弄坏。
"""
from pathlib import Path
import hashlib, http.client, json, os, shutil, sqlite3, sys, time
R = Path('/opt/data/cache/scratch/ml3530-g6slots')
sys.path.insert(0, str(R/'harness/formal'))
import g6f_run_v4 as run

CAND_BIN = R/os.environ.get('CANDBIN', 'ab-bin-final')
BASE_BIN = R/os.environ.get('BASEBIN', 'msv2b-g6-bin')
SIZE = 268435456
CUT = 96 << 20
D = R/'g8-downgrade'; D.mkdir(exist_ok=True)
DATA = D/'data'
DATA_BASE = D/'data-base'

def fetch(addr, token, digest, cut=None):
    c = http.client.HTTPConnection(addr, timeout=180)
    c.request('GET', '/v2/library/alpine/blobs/' + digest, headers={'Authorization': 'Bearer ' + token})
    r = c.getresponse()
    h = hashlib.sha256(); n = 0
    while True:
        chunk = r.read(1 << 20)
        if not chunk:
            break
        h.update(chunk); n += len(chunk)
        if cut and n >= cut:
            c.close()
            return r.status, n, None
    c.close()
    return r.status, n, h.hexdigest()

procs = []
try:
    up, ud, ul = run.launch([str(CAND_BIN/'upstream'), '-dir', str(D/'blobs'), '-sizes', str(SIZE),
                             '-labels', 'cand', '-count', '4', '-listen', '127.0.0.1:80'],
                            D/'upstream.log', timeout=300)
    procs.append((up, 'upstream', ul))

    # ---- 阶段 1：3.5.30 候选写数据 ----
    srv, rd, slog = run.launch([str(CAND_BIN/'server-cand')], D/'server-cand.log',
        env=dict(os.environ, G6F_UPSTREAM=ud['addr'], G6F_DATA=str(DATA),
                 G6F_LABEL='cand', G6F_LISTEN='127.0.0.1:0'), timeout=60)
    cand = (srv, 'server-cand', slog); procs.append(cand)
    blobs = ud['blobs']['cand'][str(SIZE)]
    a = blobs[0]; b = blobs[1]
    a_sha = a['digest'].removeprefix('sha256:')
    b_sha = b['digest'].removeprefix('sha256:')

    st_a, n_a, sha_a = fetch(rd['addr'], rd['token'], a['digest'])
    st_b1, n_b1, _ = fetch(rd['addr'], rd['token'], b['digest'], cut=CUT)
    time.sleep(1.5)
    rec = DATA/'cache'/'blob-recovery-v1'
    before = sorted(p.name for p in rec.iterdir()) if rec.exists() else []

    # ---- 停止 3.5.30 服务 ----
    cl = run.cleanup_processes([cand]); cand_stopped = cl[0]['exited'] if cl else None
    time.sleep(0.3)

    # ---- 复制目录；仅移除测试垫片非幂等写入的源行（生产 seed 幂等）----
    if DATA_BASE.exists():
        shutil.rmtree(DATA_BASE)
    shutil.copytree(DATA, DATA_BASE)
    db = DATA_BASE/'t.db'
    con = sqlite3.connect(db)
    con.execute('PRAGMA foreign_keys=OFF')
    tables = [r[0] for r in con.execute("select name from sqlite_master where type='table'")]
    for t in tables:
        cols = [r[1] for r in con.execute(f'pragma table_info({t})')]
        if 'source_id' in cols:
            con.execute(f'delete from {t} where source_id in (select id from sources where name=?)', ('g6f-cand',))
    con.execute('delete from sources where name=?', ('g6f-cand',))
    con.commit(); con.close()

    # ---- 阶段 2：3.5.29 同目录启动 ----
    srv2, rd2, slog2 = run.launch([str(BASE_BIN/'g6f-server-base')], D/'server-base.log',
        env=dict(os.environ, G6F_UPSTREAM=ud['addr'], G6F_DATA=str(DATA_BASE),
                 G6F_LABEL='cand', G6F_LISTEN='127.0.0.1:0'), timeout=60)
    procs.append((srv2, 'server-base', slog2))

    st_a2, n_a2, sha_a2 = fetch(rd2['addr'], rd2['token'], a['digest'])
    st_b2, n_b2, sha_b2 = fetch(rd2['addr'], rd2['token'], b['digest'])
    after = sorted(p.name for p in rec.iterdir()) if rec.exists() else []
    recb = DATA_BASE/'cache'/'blob-recovery-v1'
    after_base = sorted(p.name for p in recb.iterdir()) if recb.exists() else []

    out = {
        'cand_full_ok': st_a == 200 and n_a == SIZE and sha_a == a_sha,
        'cand_partial_status': st_b1, 'cand_partial_bytes': n_b1,
        'recovery_before': before,
        'cand_stopped': cand_stopped,
        'base_started': True,
        'base_blob_a_status': st_a2, 'base_blob_a_bytes': n_a2,
        'base_blob_a_sha_ok': sha_a2 == a_sha,
        'base_blob_b_status': st_b2, 'base_blob_b_bytes': n_b2,
        'base_blob_b_sha_ok': sha_b2 == b_sha,
        'recovery_after': after,
        'recovery_after_base': after_base,
        'note': 'data-base 为 data 的副本；仅删除测试垫片写入的 g6f-cand 源行（生产 seed 幂等）',
        'ok': (st_a == 200 and sha_a == a_sha and st_a2 == 200 and sha_a2 == a_sha
               and st_b2 == 200 and sha_b2 == b_sha),
    }
    (D/'g8-result.json').write_text(json.dumps(out, indent=2) + '\n')
    print(json.dumps(out, indent=2))
finally:
    cl = run.cleanup_processes(procs)
    run.write_new(D/'cleanup.json', cl)
