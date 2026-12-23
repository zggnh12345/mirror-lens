#!/usr/bin/env python3
# Direct probe: for every template source, manifest + full single-stream GET + Range probe.
# Read-only GET only. trust_env=False (ignore proxy env). Evidence-first: write jsonl incrementally.
import time, json, hashlib, statistics, sqlite3, sys
from pathlib import Path
import requests
from urllib.parse import urlparse, urlunparse

REPO="/opt/data/cache/scratch/ml-3.5.36/repo"
EVD=Path(REPO+"/docs/evidence/3.5.37/g7/round4-slow-target")
EVD.mkdir(parents=True,exist_ok=True)
BLOB="sha256:973cd1c1109b3f09e66de7df94ff94586a69c1363c6fa3ceee2dc99f975cdd55"
SIZE=29795825
TPL="/opt/data/cache/scratch/g7-357/staging/template/data/mirror-lens.db"
def now(): return time.strftime("%Y-%m-%dT%H:%M:%S%z",time.localtime())
def head(argv):
    import subprocess
    h=subprocess.run(["git","-C",REPO,"rev-parse","HEAD"],capture_output=True,text=True).stdout.strip()
    return f"HEAD={h}\nargv: {argv}\nts: {now()}\n"
def redact(u):
    if not u: return u
    p=urlparse(u); net=p.hostname or ""
    if p.port: net+=f":{p.port}"
    return urlunparse((p.scheme,net,p.path,"","",""))
def hdrs(r):
    if r is None: return {}
    out={}
    for k in ("Content-Range","Content-Length","Docker-Content-Digest","Accept-Ranges","Content-Type","Cache-Control","Pragma","Content-Encoding","Etag","Location"):
        v=r.headers.get(k)
        if v is not None: out[k]=v if k!="Location" else redact(v)
    return out

c=sqlite3.connect(f"file:{TPL}?mode=ro",uri=True)
srcs=c.execute("select id,name,base_url from sources order by id").fetchall()
c.close()
print("sources",len(srcs),flush=True)

OUT=EVD/"direct-probe.jsonl"
fh=open(OUT,"w",encoding="utf-8")
fh.write(head("direct probe all template sources: manifest GET + full single-stream GET (29.8MB, sha) + Range 0-8388607 x3 + Range mid-offset probe; trust_env=False; read-only GET only")+"\n"); fh.flush()

def measure(sess,url,headers,cap,timeout=(8,90)):
    t0=time.time(); ttfb=None; n=0; h=hashlib.sha256(); status=None; hd={}; chain=[]; err=None; done=False; milestones=[]; nxt=4194304
    try:
        with sess.get(url,headers=headers,stream=True,timeout=timeout,allow_redirects=True) as r:
            status=r.status_code; hd=hdrs(r); chain=[f"{x.status_code}:{redact(str(x.url))}" for x in r.history]
            for chunk in r.iter_content(chunk_size=65536):
                if not chunk: continue
                if ttfb is None: ttfb=time.time()-t0
                h.update(chunk); n+=len(chunk)
                if n>=nxt:
                    milestones.append({"bytes":n,"t_s":round(time.time()-t0,3)}); nxt+=4194304
                if cap and n>=cap:
                    done=True; break
            if not cap: done=(n>0)
            hd_final=hdrs(r)
            if hd_final: hd=hd_final
    except Exception as e:
        err=f"{type(e).__name__}: {redact(str(e))[:220]}"
    total=time.time()-t0
    return {"http":status,"headers":hd,"redirect_chain":chain,"bytes":n,"sha256":h.hexdigest() if n else None,
            "ttfb_s":round(ttfb,3) if ttfb is not None else None,"total_s":round(total,3),
            "speed_mib_s":round(n/total/1048576,4) if total>0 else 0,"milestones":milestones,"error":err,"completed_to_cap":done}

for sid,name,base in srcs:
    host=urlparse(base).hostname
    if not host: continue
    sess=requests.Session(); sess.trust_env=False
    row={"id":sid,"name":name,"host":host,"ts":now()}
    # manifest
    murl=f"https://{host}/v2/library/ubuntu/manifests/24.04"
    try:
        r=sess.get(murl,headers={"Accept":"application/vnd.oci.image.index.v1+json,application/vnd.docker.distribution.manifest.list.v2+json,application/vnd.oci.image.manifest.v1+json"},timeout=(8,25))
        row["manifest_http"]=r.status_code; row["manifest_digest"]=r.headers.get("Docker-Content-Digest")
        row["manifest_chain"]=[f"{x.status_code}:{redact(str(x.url))}" for x in r.history]+[f"{r.status_code}:{redact(str(r.url))}"]
        row["manifest_cc"]=r.headers.get("Cache-Control")
    except Exception as e:
        row["manifest_http"]=None; row["manifest_error"]=f"{type(e).__name__}: {redact(str(e))[:200]}"; row["manifest_chain"]=[]
    burl=f"https://{host}/v2/library/ubuntu/blobs/{BLOB}"
    # full single-stream (no Range) -- only meaningful if manifest reachable or blob reachable; try anyway but only once
    full=measure(sess,burl,{},cap=None,timeout=(8,120))
    row["full"]=full
    row["full_sha_ok"]=(full.get("sha256")==BLOB.split(":")[1] and full.get("bytes")==SIZE and full.get("http")==200)
    # range runs x3 (8MiB from 0) -- speed + headers for validateHandoverResponse fields (at probeOffset=0)
    runs=[]
    for k in range(3):
        runs.append(measure(sess,burl,{"Range":"bytes=0-8388607"},cap=8388608,timeout=(8,60)))
        time.sleep(0.2)
    row["range8_runs"]=runs
    # mid-offset range probe (probeOffset simulation): Range 10000000-... full tail capped 1MiB for header check
    mid=measure(sess,burl,{"Range":"bytes=10000000-11048575"},cap=1048576,timeout=(8,60))
    row["range_mid_1mib"]=mid
    # syntheses
    ok206=[r for r in runs if r.get("http")==206]
    row["range206_any"]=len(ok206)>0
    row["range206_all"]=(len(ok206)==3)
    dcd=[r for r in runs if r.get("headers",{}).get("Docker-Content-Digest")==BLOB]
    row["dcd_match_any"]=len(dcd)>0
    row["dcd_match_all"]=(len(dcd)==3)
    speeds=[r["speed_mib_s"] for r in runs if r.get("bytes",0)>0]
    row["range8_speed_median"]=round(statistics.median(speeds),4) if speeds else None
    row["full_speed_mib_s"]=full.get("speed_mib_s")
    # validateHandoverResponse@0 fields: 206 + single CR bytes 0-(SIZE-1)/SIZE + CL==SIZE + DCD==BLOB + no private/no-store + enc identity/empty + CT not multipart
    # our 8MiB cap means CL is SIZE only if server ignores end.. check first run headers
    def vh(r):
        if not r or r.get("http")!=206: return False
        hh=r.get("headers",{})
        cr=hh.get("Content-Range","")
        # CR end may be 8388607 if server honors requested end -> validate would need probeOffset=CurrSent & total=SIZE so end=SIZE-1; our 8MiB request end!=SIZE-1, so full-tail needed. mid run also partial. Record raw; final eligibility computed in analysis with a full-tail probe for candidates.
        return cr.startswith("bytes 0-") and hh.get("Docker-Content-Digest")==BLOB
    row["vh_partial_evidence"]=any(vh(r) for r in runs)
    fh.write(json.dumps(row,ensure_ascii=False)+"\n"); fh.flush()
    print(sid,name,"man",row.get("manifest_http"),"full",full.get("http"),full.get("bytes"),full.get("speed_mib_s"),"fullsha",row["full_sha_ok"],"r206",row["range206_any"],"dcd",row["dcd_match_any"],"spd",row["range8_speed_median"],full.get("error") or "",flush=True)
    sess.close()
fh.write("RC=0\n"); fh.close()
print("DONE",OUT,flush=True)
