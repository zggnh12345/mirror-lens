#!/usr/bin/env python3
import re, json, statistics, itertools, pathlib, hashlib
ROOT = pathlib.Path('/opt/data/cache/scratch/ml-3.5.34/g6-logs')
BENCH_KINDS = ['store','gateway','runner']

def parse(path, want_tag):
    rec = {}
    cur = None
    for ln in path.read_text().splitlines():
        m = re.match(r'^=== ROUND=(\d+) SIDE=(\S+) TAG=(\S+) BIN=(\S+)$', ln)
        if m:
            r, side, tag, binname = int(m.group(1)), m.group(2), m.group(3), m.group(4)
            cur = (tag, r, side, binname)
            continue
        if cur is None: continue
        tag, r, side, binname = cur
        if tag != want_tag: continue
        m = re.match(r'^(Benchmark\S+?)(?:-\d+)?\s+\d+\s+([0-9.]+)\s+ns/op\s+(\d+)\s+B/op\s+(\d+)\s+allocs/op', ln)
        if m:
            name, ns, b, a = m.group(1), float(m.group(2)), int(m.group(3)), int(m.group(4))
            rec.setdefault(name, {}).setdefault(side, []).append((r, ns, b, a))
    return rec

def quantile(xs, q):
    ys = sorted(xs); n=len(ys)
    pos=(n-1)*q; lo=int(pos); hi=min(lo+1,n-1); frac=pos-lo
    return ys[lo] + (ys[hi]-ys[lo])*frac

def ranks(xs):
    # average ranks 1-based
    order=sorted(range(len(xs)), key=lambda i: xs[i])
    r=[0.0]*len(xs); i=0
    while i<len(order):
        j=i
        while j+1<len(order) and xs[order[j+1]]==xs[order[i]]: j+=1
        avg=(i+1+j+1)/2.0
        for k in range(i,j+1): r[order[k]]=avg
        i=j+1
    return r

def mw_p(a, b):
    # exact Mann-Whitney; returns (two_sided_p, p_b_greater_a)
    n1,n2=len(a),len(b); allv=list(a)+list(b); rr=ranks(allv)
    R1=sum(rr[:n1]); U1=R1 - n1*(n1+1)/2
    # enumerate subset assignments for group1
    total=0; obs_ge=0; obs_le=0
    sums=[]
    for comb in itertools.combinations(range(n1+n2), n1):
        s=sum(rr[i] for i in comb)
        u=s - n1*(n1+1)/2
        sums.append(u)
    ge=sum(1 for u in sums if u >= U1 - 1e-9)
    le=sum(1 for u in sums if u <= U1 + 1e-9)
    p_two=min(1.0, 2*min(ge/len(sums), le/len(sums)))
    # group2 (b) greater than a: U2 = n1*n2 - U1; P(U2 >= obs) = P(U1 <= n1*n2 - U1)
    U2=n1*n2-U1
    p_b_gt=sum(1 for u in sums if u <= U2 + 1e-9)/len(sums)
    return min(1.0,p_two), min(1.0,p_b_gt), U1

def holm(ps, alpha=0.05):
    m=len(ps); order=sorted(range(m), key=lambda i: ps[i])
    adj=[0.0]*m; prev=0.0; ok=[False]*m
    for k,i in enumerate(order):
        val=min(1.0, max(prev, ps[i]*(m-k)))
        adj[i]=val; prev=val
        if val <= alpha and all(ps[order[j]]*(m-j) <= alpha for j in range(k+1)):
            ok[i]=True
    # simpler reject: all up to max k where p_j <= alpha/(m-j)
    rejected=[False]*m
    for k,i in enumerate(order):
        if ps[i] <= alpha/(m-k):
            rejected[i]=True
        else:
            break
    return adj, rejected

aa=parse(ROOT/'aa.log','aa')
formal=parse(ROOT/'bench-formal.log','formal')
names=sorted(set(aa)|set(formal))
missing=[n for n in names if any(len(aa.get(n,{}).get(s,[]))!=7 for s in ('A','A2')) or any(len(formal.get(n,{}).get(s,[]))!=7 for s in ('BASE','CAND'))]

# A/A
aa_tests=[]; aa_pairs={}
for n in names:
    a=[x[1] for x in sorted(aa[n]['A'])]; b=[x[1] for x in sorted(aa[n]['A2'])]
    # match by round order to ensure pairing independent; values list sorted by round from parse order? parse append in execution order; sort by round
    a=[x[1] for x in sorted(aa[n]['A'], key=lambda x:x[0])]
    b=[x[1] for x in sorted(aa[n]['A2'], key=lambda x:x[0])]
    p2,pb,u=mw_p(a,b)
    bbA=sorted(x[2] for x in aa[n]['A']); bbB=sorted(x[2] for x in aa[n]['A2'])
    alA=sorted(x[3] for x in aa[n]['A']); alB=sorted(x[3] for x in aa[n]['A2'])
    det_equal = (set(bbA)==set(bbB) and set(alA)==set(alB))
    aa_pairs[n]={'p_two':p2,'det_equal':det_equal,'A_p50':quantile(a,.5),'A_p95':quantile(a,.95),'A2_p50':quantile(b,.5),'A2_p95':quantile(b,.95),'delta_p50_pct':(quantile(b,.5)/quantile(a,.5)-1)*100,'delta_p95_pct':(quantile(b,.95)/quantile(a,.95)-1)*100}
    aa_tests.append((n,p2,det_equal))
adj_aa,rej_aa=holm([x[1] for x in aa_tests],0.05)
aa_fail=[aa_tests[i][0] for i in range(len(aa_tests)) if rej_aa[i] or not aa_tests[i][2]]

# Formal
formal_tests=[]; details={}
for n in names:
    base=sorted(formal[n]['BASE'], key=lambda x:x[0]); cand=sorted(formal[n]['CAND'], key=lambda x:x[0])
    bv=[x[1] for x in base]; cv=[x[1] for x in cand]
    p2, p_cand_gt, u = mw_p(bv, cv)  # U1 for BASE; p_b_gt = candidate group (2) greater than base
    # p_b_gt computed as group2 greater: correct
    bb_b=sorted(x[2] for x in base); bb_c=sorted(x[2] for x in cand)
    al_b=sorted(x[3] for x in base); al_c=sorted(x[3] for x in cand)
    det_ok = (max(bb_c)<=max(bb_b) and max(al_c)<=max(al_b)) and (len(set(bb_b))==1 or True)
    # strict per-sample deterministic: compare median values and max
    det_increase = any(statistics.median([x[2] for x in formal[n]['CAND']]) > statistics.median([x[2] for x in formal[n]['BASE']]) for _ in [0]) or statistics.median([x[2] for x in formal[n]['CAND']]) > statistics.median([x[2] for x in formal[n]['BASE']]) or statistics.median([x[3] for x in formal[n]['CAND']]) > statistics.median([x[3] for x in formal[n]['BASE']])
    details[n]={'base_p50':quantile(bv,.5),'cand_p50':quantile(cv,.5),'base_p95':quantile(bv,.95),'cand_p95':quantile(cv,.95),'p_cand_slower':p_cand_gt,'base_B':statistics.median([x[2] for x in base]),'cand_B':statistics.median([x[2] for x in cand]),'base_alloc':statistics.median([x[3] for x in base]),'cand_alloc':statistics.median([x[3] for x in cand]),'det_increase':det_increase,'base_samples':bv,'cand_samples':cv}
    formal_tests.append((n,p_cand_gt,det_increase))
adj_formal,rej_formal=holm([x[1] for x in formal_tests],0.05)
formal_fail=[formal_tests[i][0] for i in range(len(formal_tests)) if rej_formal[i] or formal_tests[i][2]]

out={'missing_samples':missing,'benchmarks':names,'AA':{'fail':aa_fail,'details':aa_pairs,'holm_adj_p':{aa_tests[i][0]:adj_aa[i] for i in range(len(aa_tests))},'rejected':{aa_tests[i][0]:rej_aa[i] for i in range(len(aa_tests))}},'FORMAL':{'fail':formal_fail,'details':details,'rejected':{formal_tests[i][0]:rej_formal[i] for i in range(len(formal_tests))},'holm_adj_p':{formal_tests[i][0]:adj_formal[i] for i in range(len(formal_tests))}}}
(ROOT/'analysis.json').write_text(json.dumps(out,ensure_ascii=False,indent=2))
print(json.dumps(out,ensure_ascii=False,indent=2))
