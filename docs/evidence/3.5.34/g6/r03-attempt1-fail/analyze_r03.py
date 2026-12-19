#!/usr/bin/env python3
import re, json, statistics, itertools, pathlib
ROOT = pathlib.Path('/opt/data/cache/scratch/ml-3.5.34/g6-logs')

def parse(path, want_tag):
    rec = {}; cur = None
    for ln in path.read_text().splitlines():
        m = re.match(r'^=== ROUND=(\d+) SIDE=(\S+) TAG=(\S+) BIN=(\S+)$', ln)
        if m:
            cur = (int(m.group(1)), m.group(2), m.group(3), m.group(4)); continue
        if cur is None: continue
        r, side, tag, binname = cur
        if tag != want_tag: continue
        m = re.match(r'^(Benchmark\S+?)(?:-\d+)?\s+\d+\s+([0-9.]+)\s+ns/op\s+(\d+)\s+B/op\s+(\d+)\s+allocs/op', ln)
        if m:
            rec.setdefault(m.group(1), {}).setdefault(side, []).append((r, float(m.group(2)), int(m.group(3)), int(m.group(4))))
    for n in rec:
        for s in rec[n]: rec[n][s].sort(key=lambda x: x[0])
    return rec

def quantile(xs, q):
    ys = sorted(xs); n=len(ys); pos=(n-1)*q; lo=int(pos); hi=min(lo+1,n-1); frac=pos-lo
    return ys[lo] + (ys[hi]-ys[lo])*frac

def ranks(xs):
    order=sorted(range(len(xs)), key=lambda i: xs[i]); r=[0.0]*len(xs); i=0
    while i<len(order):
        j=i
        while j+1<len(order) and xs[order[j+1]]==xs[order[i]]: j+=1
        avg=(i+1+j+1)/2.0
        for k in range(i,j+1): r[order[k]]=avg
        i=j+1
    return r

def mw_p(a, b):
    # exact Mann-Whitney, group a = n1, group b = n2
    # returns (two_sided, p_b_gt_a, p_b_lt_a)
    n1,n2=len(a),len(b); rr=ranks(list(a)+list(b)); R1=sum(rr[:n1]); U1=R1-n1*(n1+1)/2
    sums=[]
    for comb in itertools.combinations(range(n1+n2), n1):
        sums.append(sum(rr[i] for i in comb) - n1*(n1+1)/2)
    N=len(sums)
    ge=sum(1 for u in sums if u >= U1-1e-9)/N
    le=sum(1 for u in sums if u <= U1+1e-9)/N
    # U_b = n1*n2 - U1；b 更大的概率 = P(U1 <= U1_obs)
    p_b_gt=le
    p_b_lt=ge
    return min(1.0,2*min(ge,le)), min(1.0,p_b_gt), min(1.0,p_b_lt)

def holm_reject(ps, alpha=0.05):
    m=len(ps); order=sorted(range(m), key=lambda i: ps[i]); rej=[False]*m
    for k,i in enumerate(order):
        if ps[i] <= alpha/(m-k): rej[i]=True
        else: break
    adj=[0.0]*m; prev=0.0
    for k,i in enumerate(order):
        val=min(1.0,max(prev, ps[i]*(m-k))); adj[i]=val; prev=val
    return adj, rej

aa=parse(ROOT/'r03-aa.log','aa')
formal=parse(ROOT/'r03-formal.log','formal')
names=sorted(set(aa)|set(formal))
missing=[n for n in names if any(len(aa.get(n,{}).get(s,[]))!=7 for s in ('A','A2')) or any(len(formal.get(n,{}).get(s,[]))!=7 for s in ('BASE','CAND'))]

# A/A checks
aa_ps=[]; aa_details={}
for n in names:
    a=[x[1] for x in aa[n]['A']]; b=[x[1] for x in aa[n]['A2']]
    p2,_,_=mw_p(a,b)
    p50a,p50b=quantile(a,.5),quantile(b,.5)
    p95a,p95b=quantile(a,.95),quantile(b,.95)
    bb_a=statistics.median([x[2] for x in aa[n]['A']]); bb_b=statistics.median([x[2] for x in aa[n]['A2']])
    al_a=statistics.median([x[3] for x in aa[n]['A']]); al_b=statistics.median([x[3] for x in aa[n]['A2']])
    aa_details[n]={'p_two':p2,'p50_A':p50a,'p50_A2':p50b,'p95_A':p95a,'p95_A2':p95b,'delta_p50_pct':(p50b/p50a-1)*100,'delta_p95_pct':(p95b/p95a-1)*100,'B_median_A':bb_a,'B_median_A2':bb_b,'B_delta_pct':(bb_b/bb_a-1)*100 if bb_a else 0,'alloc_median_A':al_a,'alloc_median_A2':al_b,'alloc_equal':al_a==al_b,'p50_ok':abs(p50b/p50a-1)<=0.05,'B_ok':abs(bb_b/bb_a-1)<=0.01 if bb_a else True}
    aa_ps.append(p2)
adj_aa, rej_aa = holm_reject(aa_ps)
aa_fail=[n for i,n in enumerate(names) if rej_aa[i] or not (aa_details[n]['p50_ok'] and aa_details[n]['B_ok'] and aa_details[n]['alloc_equal'])]

# Formal: metrics ns/op (idx1), B/op(idx2), allocs/op(idx3)
metrics=[('ns/op',1),('B/op',2),('allocs/op',3)]
tests=[]; formal_details={}
for n in names:
    base=formal[n]['BASE']; cand=formal[n]['CAND']
    d={'metrics':{}}
    for mname, idx in metrics:
        bv=[x[idx] for x in base]; cv=[x[idx] for x in cand]
        p2, p_cand_slower, p_cand_faster = mw_p(bv, cv)
        tests.append((n,mname,p_cand_slower))
        d['metrics'][mname]={'base_p50':quantile(bv,.5),'cand_p50':quantile(cv,.5),'base_p95':quantile(bv,.95),'cand_p95':quantile(cv,.95),'p_cand_slower':p_cand_slower,'p_cand_faster':p_cand_faster,'base_samples':bv,'cand_samples':cv,'base_median':statistics.median(bv),'cand_median':statistics.median(cv)}
    formal_details[n]=d
ps_slower=[t[2] for t in tests]
adj_f, rej_f = holm_reject(ps_slower, 0.05)
formal_fail=[]
for i,(n,mname,p) in enumerate(tests):
    formal_details[n]['metrics'][mname]['p_holm_slower']=adj_f[i]
    formal_details[n]['metrics'][mname]['rejected_slower']=rej_f[i]
    if rej_f[i]: formal_fail.append(f'{n}:{mname}')
# significant faster classification per benchmark (Holm across all 24 faster p too)
ps_faster=[formal_details[n]['metrics'][m]['p_cand_faster'] for n in names for m in ['ns/op','B/op','allocs/op']]
adj_fast, rej_fast = holm_reject(ps_faster, 0.05)
idx=0
for n in names:
    for m in ['ns/op','B/op','allocs/op']:
        formal_details[n]['metrics'][m]['p_holm_faster']=adj_fast[idx]
        formal_details[n]['metrics'][m]['rejected_faster']=rej_fast[idx]
        idx+=1
verdict='INCONCLUSIVE' if aa_fail else ('FAIL' if formal_fail else 'PASS')
out={'plan':'R0.3','verdict':verdict,'missing_samples':missing,'benchmarks':names,
     'AA':{'fail':aa_fail,'details':aa_details,'holm_adj_p':{names[i]:adj_aa[i] for i in range(len(names))},'rejected':{names[i]:rej_aa[i] for i in range(len(names))}},
     'FORMAL':{'fail':formal_fail,'details':formal_details}}
(ROOT/'r03-analysis.json').write_text(json.dumps(out,ensure_ascii=False,indent=2))
print('verdict',verdict)
print('missing',missing)
print('AA fail',aa_fail)
for n,v in aa_details.items(): print('AA',n,'dp50=%.2f%% dp95=%.2f%% Bdelta=%.3f%% allocEq=%s p=%.4f'%(v['delta_p50_pct'],v['delta_p95_pct'],v['B_delta_pct'],v['alloc_equal'],v['p_two']))
print('FORMAL fail',formal_fail)
for n in names:
    m=formal_details[n]['metrics']
    print('F',n,'ns %.0f->%.0f (%.2f%%) pslow=%.4f adj=%.3f | B %.0f->%.0f adj=%.3f | alloc %.0f->%.0f adj=%.3f'%(m['ns/op']['base_p50'],m['ns/op']['cand_p50'],(m['ns/op']['cand_p50']/m['ns/op']['base_p50']-1)*100,m['ns/op']['p_cand_slower'],m['ns/op']['p_holm_slower'],m['B/op']['base_p50'],m['B/op']['cand_p50'],m['B/op']['p_holm_slower'],m['allocs/op']['base_p50'],m['allocs/op']['cand_p50'],m['allocs/op']['p_holm_slower']))
