#!/usr/bin/env python3
# Targeted re-probe: ids 37,38,39 (missed by timeout) + slow-source recheck (36 full x1 head+speed w/ milestones cap full)
# + full-tail Range header validation for qualified-target candidates (31,39,36,29) at probeOffset=10000000..end and 0..end HEAD-only-ish (read headers, cap 64KiB body).
import time, json, hashlib, sqlite3, subprocess
from pathlib import Path
import requests
from urllib.parse import urlparse, urlunparse
REPO="/opt/data/cache/scratch/ml-3.5.36/repo"
EVD=Path(REPO+"/docs/evidence/3.5.37/g7/round4-slow-target")
BLOB="sha256:973cd1c1109b3f09e66de7df94ff94586a69c1363c6fa3ceee2dc99f975cdd55"
SIZE=29795825
TPL="/opt/data/cache/scratch/g7-357/staging/template/data/mirror-lens.db"
def now(): return time.strftime("%Y-%m-%dT%H:%M:%S%z",time.localtime())
def head(argv):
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
    out["_status"]=r.status_code
    out["_raw_multi"]={k:r.headers.get_all(k) if hasattr(r.headers,'get_all') else r.headers.get(k) for k in ("Content-Range","Content-Length","Docker-Content-Digest","Cache-Control","Pragma","Content-Encoding")}
    return out
c=sqlite3.connect(f"file:{TPL}?mode=ro",uri=True)
srcs={r[0]:r for r in c.execute("select id,name,base_url from sources order by id")}
c.close()
OUT=EVD/"direct-probe-targeted.jsonl"
fh=open(OUT,"w",encoding="utf-8")
fh.write(head("targeted: ids37/38/39 manifest+full+range8x2 + ids31/39/36/29 full-tail Range headers (bytes=OFF-END) body-capped64KiB + id36 full recheck milestones (cap full, 600s) ; read-only GET")+"\n"); fh.flush()
def measure(sess,url,headers,cap,timeout=(8,90),full_sha=False):
    t0=time.time(); ttfb=None; n=0; h=hashlib.sha256(); status=None; hd={}; chain=[]; err=None; ms=[]; nxt=4194304
    try:
        with sess.get(url,headers=headers,stream=True,timeout=timeout,allow_redirects=True) as r:
            status=r.status_code; hd=hdrs(r); chain=[f"{x.status_code}:{redact(str(x.url))}" for x in r.history]
            for chunk in r.iter_content(chunk_size=65536):
                if not chunk: continue
                if ttfb is None: ttfb=time.time()-t0
                if full_sha: h.update(chunk)
                n+=len(chunk)
                if n>=nxt: ms.append({"bytes":n,"t_s":round(time.time()-t0,3)}); nxt+=4194304
                if cap and n>=cap: break
    except Exception as e:
        err=f"{type(e).__name__}: {redact(str(e))[:220]}"
    total=time.time()-t0
    return {"http":status,"headers":hd,"redirect_chain":chain,"bytes":n,"sha256":h.hexdigest() if full_sha and n else None,"ttfb_s":round(ttfb,3) if ttfb is not None else None,"total_s":round(total,3),"speed_mib_s":round(n/total/1048576,4) if total>0 else 0,"milestones":ms,"error":err}

def full_tail(sess,host,off):
    url=f"https://{host}/v2/library/ubuntu/blobs/{BLOB}"
    return measure(sess,url,{"Range":f"bytes={off}-{SIZE-1}"},cap=65536,timeout=(8,60))

for sid in (37,38,39):
    name=srcs[sid][1]; host=urlparse(srcs[sid][2]).hostname
    sess=requests.Session(); sess.trust_env=False
    row={"id":sid,"name":name,"host":host,"ts":now()}
    try:
        r=sess.get(f"https://{host}/v2/library/ubuntu/manifests/24.04",headers={"Accept":"application/vnd.oci.image.index.v1+json"},timeout=(8,25))
        row["manifest_http"]=r.status_code; row["manifest_digest"]=r.headers.get("Docker-Content-Digest")
        row["manifest_chain"]=[f"{x.status_code}:{redact(str(x.url))}" for x in r.history]+[f"{r.status_code}:{redact(str(r.url))}"]
    except Exception as e:
        row["manifest_http"]=None; row["manifest_error"]=f"{type(e).__name__}: {redact(str(e))[:200]}"
    burl=f"https://{host}/v2/library/ubuntu/blobs/{BLOB}"
    full=measure(sess,burl,{},cap=None,timeout=(8,120),full_sha=True)
    row["full"]=full; row["full_sha_ok"]=(full.get("sha256")==BLOB.split(":")[1] and full.get("bytes")==SIZE)
    row["range8_runs"]=[measure(sess,burl,{"Range":"bytes=0-8388607"},cap=8388608,timeout=(8,60)) for _ in range(2)]
    row["tail_off10m"]=full_tail(sess,host,10000000)
    fh.write(json.dumps(row,ensure_ascii=False)+"\n"); fh.flush()
    print(sid,name,"man",row.get("manifest_http"),"full",full.get("http"),full.get("bytes"),full.get("speed_mib_s"),row["full_sha_ok"],"r8",[x.get("http") for x in row["range8_runs"]],flush=True)
    sess.close()

# full-tail header check for 31,39,36,29 + slow recheck 36 full milestones
for sid in (31,39,36,29):
    name=srcs[sid][1]; host=urlparse(srcs[sid][2]).hostname
    sess=requests.Session(); sess.trust_env=False
    row={"id":sid,"name":name,"host":host,"ts":now(),"full_tail_off10m":None,"full_tail_off0":None}
    row["full_tail_off10m"]=full_tail(sess,host,10000000)
    row["full_tail_off0"]=full_tail(sess,host,0)
    fh.write(json.dumps(row,ensure_ascii=False)+"\n"); fh.flush()
    print("tail",sid,name,row["full_tail_off10m"].get("http"),row["full_tail_off10m"].get("headers"),row["full_tail_off10m"].get("redirect_chain"),flush=True)
    sess.close()

# slow recheck: 36 full again (milestones), cap none -- may take ~430s
sid=36; name=srcs[sid][1]; host=urlparse(srcs[sid][2]).hostname
sess=requests.Session(); sess.trust_env=False
full=measure(sess,f"https://{host}/v2/library/ubuntu/blobs/{BLOB}",{},cap=None,timeout=(8,600),full_sha=True)
row={"id":36,"name":name,"host":host,"ts":now(),"recheck_full":full,"recheck_sha_ok":(full.get("sha256")==BLOB.split(":")[1] and full.get("bytes")==SIZE)}
fh.write(json.dumps(row,ensure_ascii=False)+"\n"); fh.write("RC=0\n"); fh.close()
print("slow36 recheck",full.get("http"),full.get("bytes"),full.get("speed_mib_s"),row["recheck_sha_ok"],full.get("milestones"),flush=True)
sess.close()
print("DONE",flush=True)
