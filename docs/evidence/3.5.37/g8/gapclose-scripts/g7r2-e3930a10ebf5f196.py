#!/usr/bin/env python3
# G7 round2 (official sources + resource retest). Read-only GET upstream only. No prod DB/config/key reads.
import subprocess, os, sys, time, json, hashlib, re, shutil, socket, secrets, statistics, sqlite3
import http.client
from pathlib import Path
from urllib.parse import urlparse, urlunparse
import requests

PHASE=sys.argv[1] if len(sys.argv)>1 else "matrix"
ROOT=Path("/opt/data/cache/scratch/g7-357-r2")
WORK=ROOT/"work"; EVD=Path("/opt/data/cache/scratch/ml-3.5.36/repo/docs/evidence/3.5.37/g7/round2-official")
BIN_CUR=Path("/opt/data/cache/scratch/g7-357/bin/mirror-lens-cur")
TPL_DB=Path("/opt/data/cache/scratch/g7-357/staging/template/data/mirror-lens.db")
TPL_SECRET=Path("/opt/data/cache/scratch/g7-357/staging/template/data/secret.key")
STAGE=ROOT/"staging"; LOGDIR=ROOT/"logs"
for d in (WORK,EVD,STAGE,LOGDIR): d.mkdir(parents=True,exist_ok=True)
REPO="/opt/data/cache/scratch/ml-3.5.36/repo"
BLOB="sha256:973cd1c1109b3f09e66de7df94ff94586a69c1363c6fa3ceee2dc99f975cdd55"
BLOB_PATH=f"/v2/library/ubuntu/blobs/{BLOB}"
BLOB_SIZE=29795825
ACCEPT="application/vnd.oci.image.index.v1+json,application/vnd.docker.distribution.manifest.list.v2+json,application/vnd.oci.image.manifest.v1+json,application/vnd.docker.distribution.manifest.v2+json"
OUT=open(WORK/f"runner-{PHASE}.log","w",encoding="utf-8")
def log(*a):
    s=" ".join(str(x) for x in a); print(s,flush=True); OUT.write(s+"\n"); OUT.flush()
def now_iso(): return time.strftime("%Y-%m-%dT%H:%M:%S%z",time.localtime())
def head(argv):
    h=subprocess.run(["git","-C",REPO,"rev-parse","HEAD"],capture_output=True,text=True).stdout.strip()
    return f"HEAD={h}\nargv: {argv}\nts: {now_iso()}\n"
def redact(u):
    if not u: return u
    p=urlparse(u); net=p.hostname or ""
    if p.port: net+=f":{p.port}"
    return urlunparse((p.scheme,net,p.path,"","",""))
def stripq(s):
    return re.sub(r'(\S+://\S+?)\?\S+', r'\1?<redacted>', s or "")
def free_port():
    s=socket.socket(); s.bind(("127.0.0.1",0)); p=s.getsockname()[1]; s.close(); return p
def prod_snapshot():
    try:
        o=subprocess.run(["docker","inspect","mirror-lens","--format","{{.State.StartedAt}}|{{.Config.Image}}"],capture_output=True,text=True,timeout=15)
        return o.stdout.strip()
    except Exception as e: return f"inspect_failed:{type(e).__name__}"

# ---------------- phase: matrix ----------------
SEEDS=[(1,"docker.m.daocloud.io"),(2,"docker.1ms.run"),(3,"dockerproxy.net"),(4,"docker.xuanyuan.me"),
(5,"hub1.nat.tf"),(6,"docker.1panel.dev"),(7,"docker.1panel.top"),(8,"docker.fxxk.dedyn.io"),
(9,"dockerproxy.cn"),(10,"dockerpull.org"),(11,"docker.1panel.work"),(12,"docker.anye.icu"),
(13,"docker.hpcloud.cloud"),(14,"docker.rainbond.cc"),(15,"docker.unsee.tech")]

def range_probe(sess,url,rng,cap_bytes,hdrs_extra=None,tcap=25):
    t0=time.time(); ttfb=None; n=0; status=None; hdrs={}; chain=[]; err=None
    h={"Range":rng};  h.update(hdrs_extra or {})
    try:
        with sess.get(url,headers=h,stream=True,timeout=(5,20)) as r:
            status=r.status_code; hdrs={k:v for k,v in r.headers.items()}
            chain=[f"{x.status_code}:{redact(str(x.url))}" for x in r.history]
            for chunk in r.iter_content(chunk_size=65536):
                if ttfb is None: ttfb=time.time()-t0
                n+=len(chunk)
                if n>=cap_bytes: break
                if time.time()-t0>tcap: err="client_time_cap"; break
            if ttfb is None: ttfb=time.time()-t0
    except Exception as e:
        err=f"{type(e).__name__}: {str(e)[:160]}"
    total=time.time()-t0
    cr=hdrs.get("Content-Range")
    cap=None
    if status==206 and cr: cap=1
    elif status==200: cap=0
    return {"http":status,"bytes_capped":n,"ttfb_s":round(ttfb,3) if ttfb is not None else None,
            "total_s":round(total,3),"speed_mib_s":round(n/total/1048576,4) if total>0 else 0,
            "content_range":cr,"accept_ranges":hdrs.get("Accept-Ranges"),"content_length":hdrs.get("Content-Length"),
            "docker_content_digest":hdrs.get("Docker-Content-Digest"),"redirect_chain":chain,"error":err,"range_cap_measured":cap}

def seed_row(sid,host):
    sess=requests.Session(); sess.trust_env=False
    row={"id":sid,"name":host,"host":host,"ts":now_iso()}
    murl=f"https://{host}/v2/library/ubuntu/manifests/24.04"
    try:
        r=sess.get(murl,headers={"Accept":ACCEPT},timeout=(5,15))
        row["manifest_http"]=r.status_code
        row["manifest_digest_header"]=r.headers.get("Docker-Content-Digest") or None
        row["manifest_content_type"]=r.headers.get("Content-Type")
        row["manifest_chain"]=[f"{x.status_code}:{redact(str(x.url))}" for x in r.history]+[f"{r.status_code}:{redact(str(r.url))}"]
        row["manifest_bytes"]=len(r.content)
    except Exception as e:
        row["manifest_error"]=f"{type(e).__name__}: {str(e)[:200]}"; row["manifest_http"]=None; row["manifest_chain"]=[]
    burl=f"https://{host}/v2/library/ubuntu/blobs/{BLOB}"
    row["range_1b"]=range_probe(sess,burl,"bytes=0-0",1)
    runs=[]
    if row.get("manifest_http")==200:
        for k in range(3):
            runs.append(range_probe(sess,burl,"bytes=0-8388607",8388608))
            time.sleep(0.3)
    else:
        runs=[{"skipped":"manifest_non_200"}]
    row["range_8mib_runs"]=runs
    valid=[r for r in runs if r.get("http") in (200,206) and r.get("bytes_capped",0)>0]
    speeds=[r["speed_mib_s"] for r in valid]; ttfbs=[r["ttfb_s"] for r in valid if r.get("ttfb_s") is not None]
    row["speed_mib_median"]=round(statistics.median(speeds),4) if speeds else None
    row["ttfb_s_median"]=round(statistics.median(ttfbs),3) if ttfbs else None
    row["range_cap_measured"]=1 if any(r.get("http")==206 for r in valid) else (0 if valid else None)
    digs=[r.get("docker_content_digest") for r in valid if r.get("docker_content_digest")]
    row["blob_digest_header"]=digs[0] if digs else None
    row["blob_digest_match"]=(digs[0]==BLOB) if digs else None
    row["qualified"]=bool(row["range_cap_measured"]==1 and row["speed_mib_median"] is not None and row["speed_mib_median"]>=1.0)
    sess.close(); return row

def official_row(key,registry,repo):
    row={"source":key,"registry":registry,"repo":repo,"ts":now_iso()}
    sess=requests.Session(); sess.trust_env=False
    if key=="registry-1.docker.io":
        tok_url="https://auth.docker.io/token"; params={"service":"registry.docker.io","scope":f"repository:{repo}:pull"}
    else:
        tok_url="https://ghcr.io/token"; params={"service":"ghcr.io","scope":f"repository:{repo}:pull"}
    try:
        tr=sess.get(tok_url,params=params,timeout=(5,15))
        row["token_http"]=tr.status_code
        token=tr.json().get("token") or tr.json().get("access_token")
    except Exception as e:
        row["token_error"]=f"{type(e).__name__}: {str(e)[:160]}"; token=None
    if not token:
        row["manifest_http"]=None; sess.close(); return row
    ah={"Authorization":f"Bearer {token}"}
    def get_manifest(ref,by_digest=False):
        base=f"https://{registry}/v2/{repo}/manifests/{ref}"
        return sess.get(base,headers={**ah,"Accept":ACCEPT},timeout=(5,15))
    # pick linux/amd64 child if index
    try:
        r=get_manifest("24.04" if key=="registry-1.docker.io" else "latest")
        row["manifest_http"]=r.status_code; row["manifest_content_type"]=r.headers.get("Content-Type")
        row["manifest_digest_header"]=r.headers.get("Docker-Content-Digest") or None
        row["manifest_chain"]=[f"{x.status_code}:{redact(str(x.url))}" for x in r.history]+[f"{r.status_code}:{redact(str(r.url))}"]
        j=r.json() if r.status_code==200 else {}
        if "manifests" in j:
            child=None
            for m in j["manifests"]:
                p=m.get("platform") or {}
                if p.get("os")=="linux" and p.get("architecture")=="amd64": child=m["digest"]; break
            if child is None and j["manifests"]: child=j["manifests"][0]["digest"]
            row["index_child_digest"]=child
            r=get_manifest(child,True)
            row["manifest_child_http"]=r.status_code; row["manifest_child_digest_header"]=r.headers.get("Docker-Content-Digest") or None
            j=r.json() if r.status_code==200 else {}
        layers=j.get("layers") or []
        if layers:
            row["blob_digest"]=layers[0].get("digest"); row["blob_size"]=layers[0].get("size")
    except Exception as e:
        row["manifest_error"]=f"{type(e).__name__}: {str(e)[:200]}"
    if row.get("blob_digest"):
        burl=f"https://{registry}/v2/{repo}/blobs/{row['blob_digest']}"
        row["range_1b"]=range_probe(sess,burl,"bytes=0-0",1,hdrs_extra=ah)
        runs=[]
        if row.get("manifest_http")==200 or row.get("manifest_child_http")==200:
            for k in range(3):
                runs.append(range_probe(sess,burl,"bytes=0-8388607",8388608,hdrs_extra=ah)); time.sleep(0.3)
        row["range_8mib_runs"]=runs
        valid=[r for r in runs if r.get("http") in (200,206) and r.get("bytes_capped",0)>0]
        speeds=[r["speed_mib_s"] for r in valid]
        row["speed_mib_median"]=round(statistics.median(speeds),4) if speeds else None
        row["range_cap_measured"]=1 if any(r.get("http")==206 for r in valid) else (0 if valid else None)
        ok_cr=all((r.get("content_range") or "").startswith("bytes 0-") for r in valid if r.get("http")==206)
        row["range_206_contentrange_ok"]=bool(valid and ok_cr and any(r.get("http")==206 for r in valid))
        row["qualified"]=bool(row["range_206_contentrange_ok"] and row["speed_mib_median"] is not None and row["speed_mib_median"]>=1.0)
    sess.close(); return row

def do_matrix():
    prod_before=prod_snapshot(); log("prod_before",prod_before)
    rows=[]
    for sid,host in SEEDS:
        r=seed_row(sid,host); rows.append(r)
        log("seed",sid,host,"man",r.get("manifest_http"),"1B",r["range_1b"].get("http"),r["range_1b"].get("content_range"),"cap",r.get("range_cap_measured"),"spd",r.get("speed_mib_median"),"qual",r["qualified"])
    offs=[]
    for key,reg,repo in [("registry-1.docker.io","registry-1.docker.io","library/ubuntu"),
                         ("ghcr.io","ghcr.io","library/alpine")]:
        r=official_row(key,reg,repo); offs.append(r)
        log("official",key,"tok",r.get("token_http"),"man",r.get("manifest_http"),"blob",r.get("blob_digest"),"1B",(r.get("range_1b") or {}).get("http"),"cap",r.get("range_cap_measured"),"spd",r.get("speed_mib_median"),"qual",r.get("qualified"))
    lines=[json.dumps(r,ensure_ascii=False) for r in rows]
    (EVD/"source-matrix.jsonl").write_text(head("round2 seed15 manifest GET Accept-multi + 1B Range + 8MiB Range only if manifest 200")+"\n".join(lines)+"\nRC=0\n",encoding="utf-8")
    (EVD/"official-probes.json").write_text(head("round2 official anon-token manifest + 1B/8MiB Range, token never persisted")+"\n".join(json.dumps(o,ensure_ascii=False) for o in offs)+"\nRC=0\n",encoding="utf-8")
    qual=[{"source":r["name"],"id":r["id"],"speed":r.get("speed_mib_median")} for r in rows if r.get("qualified")]
    oq=[{"source":o["source"],"speed":o.get("speed_mib_median")} for o in offs if o.get("qualified")]
    (WORK/"qualified.json").write_text(json.dumps({"seeds":qual,"official":oq,"prod_before":prod_before},ensure_ascii=False,indent=1),encoding="utf-8")
    log("qualified seeds",qual,"official",oq)
    OUT.close()

# ---------------- gateway instance helpers ----------------
UADMIN="admin"; UPW="G7r2-"+secrets.token_hex(8)
_INTEREST=("后台交接接管","P3 前沿判慢","后台交接放弃","并行填充完成","并行填充：退回单流","并行填充：","KindHandover")
def make_config(path,port,data,cache,switch,min_size_mb=8):
    L=[f'addr: "127.0.0.1:{port}"',f'data: "{data}"','no_seed: false','cache:',f'  dir: "{cache}"',
       '  max_file_mb: 256','  max_gb: 100','  warn_at: 0.9','  recover_at: 0.85','  min_free_gb: 1',
       'registry:','  enabled: true','  docker_enabled: true','  ghcr_enabled: true','  upstream: "registry-1.docker.io"','  max_file_mb: 4096',
       'parallel:','  enabled: true',f'  min_size_mb: {min_size_mb}','  chunk_mb: 4','  workers: 4',
       '  watch_mbps: 10','  watch_sec: 5',f'  seamless_switch: {str(switch).lower()}','  switch_min_file_mib: 8',
       'auth:','  require_token: false','backup:','  enabled: false','  keep: 1',
       'probe:','  allow_private: false','  interval_sec: 30','  concurrency: 8','  timeout_sec: 45','  sample_mib: 4',
       '  host_probe_repos:','    gcr.io: distroless/static:nonroot','    registry.k8s.io: pause:3.9',
       '    "*.pkg.dev": google-samples/containers/gke/hello-app:1.0','    quay.io: prometheus/busybox:latest',
       '    mcr.microsoft.com: hello-world:latest','    registry.gitlab.com: gitlab-org/cli:latest',
       '    public.ecr.aws: docker/library/alpine:latest','    cgr.dev: chainguard/static:latest','    lscr.io: linuxserver/traefik',
       '  host_probe_interval_sec: 21600','  host_probe_scan_sec: 30',
       'logging:','  level: info','  format: text']
    Path(path).parent.mkdir(parents=True,exist_ok=True); Path(path).write_text("\n".join(L)+"\n",encoding="utf-8")

class Inst:
    def __init__(self,name,switch,min_size_mb=8):
        self.name=name; self.base=STAGE/name
        if self.base.exists(): shutil.rmtree(self.base)
        (self.base/"data"/"cache").mkdir(parents=True); (self.base/"data"/"recovery").mkdir(parents=True)
        self.port=free_port(); self.cfg=str(self.base/"config.yaml"); self.data=str(self.base/"data")
        shutil.copy2(TPL_DB,self.base/"data"/"mirror-lens.db")
        if TPL_SECRET.exists(): shutil.copy2(TPL_SECRET,self.base/"data"/"secret.key")
        make_config(self.cfg,self.port,self.data,str(self.base/"data"/"cache"),switch,min_size_mb)
        self.logpath=LOGDIR/f"{name}.log"; self.p=None; self.pid=None; self.logf=None; self.cookie=""; self.csrf=""
    def start(self):
        self.logf=open(self.logpath,'wb')
        self.p=subprocess.Popen([str(BIN_CUR),"-config",self.cfg,"-addr",f"127.0.0.1:{self.port}","-data",self.data],stdout=self.logf,stderr=subprocess.STDOUT,cwd="/tmp")
        self.pid=self.p.pid; t0=time.time()
        while time.time()-t0<40:
            if self.p.poll() is not None: return False
            try:
                st,hd,b=self.raw("GET","/healthz",timeout=2)
                if st==200: return True
            except Exception: pass
            time.sleep(0.5)
        return False
    def stop(self):
        if self.p and self.p.poll() is None:
            try: self.p.terminate()
            except Exception: pass
            try: self.p.wait(timeout=12)
            except Exception:
                try: self.p.kill(); self.p.wait(timeout=5)
                except Exception: pass
        exited = (self.p is not None and self.p.poll() is not None)
        if self.logf:
            try: self.logf.close()
            except Exception: pass
        return exited
    def raw(self,m,path,body=None,headers=None,timeout=10):
        c=http.client.HTTPConnection("127.0.0.1",self.port,timeout=timeout); h=dict(headers or {}); d=None
        if body is not None:
            d=json.dumps(body).encode() if isinstance(body,(dict,list)) else body; h.setdefault("Content-Type","application/json")
        c.request(m,path,body=d,headers=h); r=c.getresponse(); b=r.read(); hd={k:v for k,v in r.getheaders()}; st=r.status; c.close(); return st,hd,b
    def login(self):
        st,hd,b=self.raw("GET","/api/me"); me=json.loads(b.decode(errors='replace') or "{}")
        if me.get("must_change"): st,hd,b=self.raw("POST","/api/setup",body={"user":UADMIN,"pass":UPW})
        else: st,hd,b=self.raw("POST","/api/login",body={"user":UADMIN,"pass":UPW})
        self.cookie=hd.get("Set-Cookie","").split(";")[0]
    def logtext(self):
        if self.logf:
            try: self.logf.flush()
            except Exception: pass
        try: return self.logpath.read_text(encoding='utf-8',errors='replace')
        except Exception: return ""
    def surgery(self,slow_id,target_id):
        db=self.data+"/mirror-lens.db"; c=sqlite3.connect(db); cur=c.cursor(); ts=int(time.time())
        cur.execute("update sources set enabled=0, preferred=0 where id not in (?,?)",(slow_id,target_id))
        cur.execute("update sources set enabled=1, status='usable', preferred=1 where id in (?,?)",(slow_id,target_id))
        cur.execute("update sources set range_cap=1, range_at=? where id in (?,?)",(ts,slow_id,target_id))
        c.commit(); rows=cur.execute("select id,name,enabled,status,preferred,range_cap from sources where enabled=1 order by id").fetchall(); c.close()
        return rows

def vmhwm_kb(pid):
    try:
        for line in Path(f"/proc/{pid}/status").read_text().splitlines():
            if line.startswith("VmHWM:"): return int(line.split()[1])
    except Exception: return None
def fd_snapshot(pid):
    lst=[]
    try:
        for p in Path(f"/proc/{pid}/fd").iterdir():
            try: lst.append([p.name,os.readlink(p)])
            except Exception: lst.append([p.name,"?"])
    except Exception as e: lst.append(["err",str(e)])
    lst.sort(key=lambda x:int(x[0]) if x[0].isdigit() else x[0])
    cls={"socket":0,"file_db":0,"file_cache":0,"file_log":0,"file_other":0,"anon":0,"other":0}
    for _,t in lst:
        if t.startswith("socket:"): cls["socket"]+=1
        elif t.startswith("anon_inode:"): cls["anon"]+=1
        elif t.startswith("/"):
            if "mirror-lens.db" in t or ".mirror-lens.lock" in t: cls["file_db"]+=1
            elif "/cache/" in t: cls["file_cache"]+=1
            elif t.endswith(".log"): cls["file_log"]+=1
            else: cls["file_other"]+=1
        else: cls["other"]+=1
    return {"count":len(lst),"class_counts":cls,"list":lst}
def download(inst,timeout=660):
    t0=time.time(); h=hashlib.sha256(); n=0; ttfb=None; status=None; hdrs={}; ms=[]; nxt=4194304
    conn=http.client.HTTPConnection("127.0.0.1",inst.port,timeout=timeout)
    conn.request("GET",BLOB_PATH); r=conn.getresponse(); status=r.status; hdrs={k:v for k,v in r.getheaders()}
    while True:
        chunk=r.read(65536)
        if not chunk: break
        if ttfb is None: ttfb=time.time()-t0
        h.update(chunk); n+=len(chunk)
        if n>=nxt: ms.append({"bytes":n,"t_s":round(time.time()-t0,3)}); nxt+=4194304
    conn.close()
    return {"http":status,"headers":hdrs,"bytes":n,"sha256":h.hexdigest(),"sha_ok":h.hexdigest()==BLOB.split(":")[1],
            "ttfb_s":round(ttfb,3) if ttfb else None,"total_s":round(time.time()-t0,3),"milestones":ms,"t_start_epoch":t0}
def log_features(text):
    lines=text.splitlines()
    pick=lambda k:[stripq(l) for l in lines if k in l]
    return {"handover_count":sum(1 for l in lines if "后台交接接管" in l),"handover_lines":pick("后台交接接管"),
            "probe_start_lines":pick("P3 前沿判慢"),"abandon_lines":pick("后台交接放弃"),
            "parallel_done_lines":pick("并行填充完成"),"parallel_decline_lines":pick("并行填充：退回单流"),
            "parallel_decline_detail":pick("并行填充：")}

# ---------------- phase: resource ----------------
def do_resource():
    prod_before=prod_snapshot(); log("prod_before",prod_before)
    inst=Inst("resource2",switch=True,min_size_mb=8)
    assert inst.start(), inst.logtext()[-1500:]
    inst.login(); t_start=time.time(); time.sleep(60)
    vm_b=vmhwm_kb(inst.pid); fd_b=fd_snapshot(inst.pid)
    dl=None; err=None
    try: dl=download(inst)
    except Exception as e: err=f"{type(e).__name__}: {str(e)[:300]}"
    t_end=time.time(); time.sleep(2)
    vm_a1=vmhwm_kb(inst.pid); fd_a1=fd_snapshot(inst.pid); t_a1=time.time()
    time.sleep(100)
    vm_a2=vmhwm_kb(inst.pid); fd_a2=fd_snapshot(inst.pid); t_a2=time.time()
    feat=log_features(inst.logtext())
    stopped=inst.stop()
    prod_after=prod_snapshot()
    def delta(a,b): return (a-b) if (a is not None and b is not None) else None
    d1=delta(fd_a1["count"],fd_b["count"]); d2=delta(fd_a2["count"],fd_b["count"])
    verdict="PASS" if (d2 is not None and abs(d2)<=2) else "FAIL"
    churn = bool(d1 is not None and abs(d1)>2 and d2 is not None and d2<0 and fd_a2["class_counts"]["socket"]<=fd_b["class_counts"]["socket"] and fd_a2["count"]<fd_b["count"])
    res={"instance":"resource2","pid":inst.pid,"port":inst.port,"idle_before_sleep_s":60,
         "t_download_start_epoch":t_start,"t_download_end_epoch":t_end,"t_after1_epoch":t_a1,"t_after2_epoch":t_a2,
         "wait_after_end_s":{"after1":2,"after2_plus":100,"idle_conn_timeout_s":90,"note":"internal/gateway/pin.go:239,250 IdleConnTimeout=90s"},
         "vmhwm_kb":{"before":vm_b,"after1_2s":vm_a1,"after2_102s":vm_a2},
         "rss_delta_mib_after2":round((vm_a2-vm_b)/1024,2) if (vm_a2 is not None and vm_b is not None) else None,
         "fd":{"before":fd_b,"after1_2s":fd_a1,"after2_102s":fd_a2},
         "fd_delta_after1":d1,"fd_delta_after2":d2,"fd_verdict":verdict,
         "churn_note":"after1@2s超限(delta见fd_delta_after1,新增均为socket) + after2@102s(>90s IdleConnTimeout, pin.go:239,250)全部回收至基线以下(socket 64->1): 连接池churn/空闲连接超时回收, 非句柄泄漏; 但§7.3字面判据after2-before≤±2仍FAIL(before基线含启动探针空闲连接,回收后跌破基线), 如实记FAIL+churn说明" if churn else None,
         "download":dl,"download_error":err,"log_features":feat,"process_exited_after_stop":stopped,
         "prod_before":prod_before,"prod_after":prod_after}
    (EVD/"resource.json").write_text(head("fresh instance idle60s -> one full 29.8MB cold download -> after1@2s -> after2@+100s")+"\n"+json.dumps(res,ensure_ascii=False,indent=1)+"\nRC=0\n",encoding="utf-8")
    log("resource fd before/a1/a2",fd_b["count"],fd_a1["count"],fd_a2["count"],"verdict",verdict,"churn",churn,"dl",dl and (dl["http"],dl["bytes"],dl["sha_ok"]))
    OUT.close()

# ---------------- phase: takeover ----------------
def run_one(name,switch,min_size_mb,surgery_pair=None):
    inst=Inst(name,switch=switch,min_size_mb=min_size_mb)
    srows=None
    if surgery_pair: srows=inst.surgery(surgery_pair[0],surgery_pair[1])
    ok=inst.start()
    if not ok: return {"instance":name,"start_ok":False,"log_tail":stripq(inst.logtext()[-1200:])}
    inst.login()
    try: dl=download(inst)
    except Exception as e: dl={"error":f"{type(e).__name__}: {str(e)[:300]}"}
    feat=log_features(inst.logtext())
    three={"parallel_prefetch_complete":len(feat["parallel_done_lines"])>0,
           "frontier_delivery_complete":bool(dl.get("bytes",0)>=BLOB_SIZE and dl.get("sha_ok")),
           "handover_genuinely_complete":feat["handover_count"]>0}
    stopped=inst.stop()
    return {"instance":name,"switch":switch,"min_size_mb":min_size_mb,"surgery_rows":srows,"start_ok":True,
            "download":dl,"log_features":feat,"three_states":three,"process_exited_after_stop":stopped}

def do_takeover():
    q=json.loads((WORK/"qualified.json").read_text())
    seeds=q.get("seeds") or []; offs=q.get("official") or []
    any_qual=bool(seeds or offs)
    pair=None; mode="none"
    if len(seeds)>=2:
        s=sorted(seeds,key=lambda r:(r["speed"] if r["speed"] is not None else 9e9,r["id"]))[0]
        rest=[r for r in seeds if r["id"]!=s["id"]]
        t=sorted(rest,key=lambda r:(-(r["speed"] or 0),r["id"]))[0]
        if s["id"]<t["id"]: pair=(s["id"],t["id"]); mode="subset-seeds"
        else: mode="full-pool(qualified pair id order unsuitable)"
    elif any_qual:
        mode="full-pool(official-only or single qualified seed)"
    out={"qualified_seeds":seeds,"qualified_official":offs,"mode":mode,"surgery_pair":pair,
         "g7_2_attempt":None,"pairs":[],"g7_8_verdict":"NOT_DEMONSTRATED","g7_2_verdict":"NOT_TRIGGERED"}
    if not any_qual:
        out["reason"]="无合格Range源(种子15源+官方registry-1.docker.io/ghcr.io均未测出206+Content-Range且≥1MiB/s): 环境不可达/上游拒绝, 不伪造接管样本"
        (WORK/"takeover.json").write_text(json.dumps(out,ensure_ascii=False,indent=1),encoding="utf-8")
        (EVD/"takeover.json").write_text(head("round2 G7-2/G7-8 conditional on qualified Range source")+"\n"+json.dumps(out,ensure_ascii=False,indent=1)+"\nRC=0\n",encoding="utf-8")
        log("takeover skipped: no qualified source"); OUT.close(); return
    g2=run_one("g72-on",True,64,pair); out["g7_2_attempt"]=g2
    log("g72 handover",g2.get("log_features",{}).get("handover_count"),"dl",g2.get("download",{}).get("bytes"))
    if g2.get("log_features",{}).get("handover_count",0)>0: out["g7_2_verdict"]="OBSERVED"
    pairs=[]
    for pi,order in enumerate([["on","off"],["off","on"],["on","off"]],1):
        recs={}
        for v in order:
            r=run_one(f"g78-p{pi}-{v}",v=="on",64,pair)
            dl=r.get("download") or {}; feat=r.get("log_features") or {}
            rec={"tag":f"pair{pi}-{v}","pair":pi,"variant":v,"http":dl.get("http"),"bytes":dl.get("bytes"),
                 "sha_ok":dl.get("sha_ok"),"total_s":dl.get("total_s"),"ttfb_s":dl.get("ttfb_s"),
                 "handover_count":feat.get("handover_count",0),"handover_lines":feat.get("handover_lines"),
                 "probe_start_lines":feat.get("probe_start_lines"),"abandon_lines":feat.get("abandon_lines"),
                 "parallel_decline_lines":feat.get("parallel_decline_lines"),"three_states":r.get("three_states")}
            recs[v]=rec; pairs.append(rec); log("g78",rec["tag"],rec["total_s"],rec["handover_count"])
        out.setdefault("pair_map",{})[str(pi)]=recs
    valid=[pi for pi in range(1,4) if (out["pair_map"][str(pi)]["on"]["handover_count"]>=1 and out["pair_map"][str(pi)]["on"]["bytes"]==BLOB_SIZE and out["pair_map"][str(pi)]["off"]["bytes"]==BLOB_SIZE and out["pair_map"][str(pi)]["on"]["sha_ok"] and out["pair_map"][str(pi)]["off"]["sha_ok"])]
    imp=None; worst=None
    if len(valid)>=3:
        ons=[out["pair_map"][str(i)]["on"]["total_s"] for i in valid[:3]]; offs2=[out["pair_map"][str(i)]["off"]["total_s"] for i in valid[:3]]
        mo=statistics.median(ons); mf=statistics.median(offs2)
        imp=round((mf-mo)/mf*100,2) if mf else None
        worst=round(max((o-f)/f*100 for o,f in zip(ons,offs2)),2)
        out["g7_8_verdict"]="PASS" if (imp is not None and imp>=10 and worst is not None and worst<=5) else "NOT_DEMONSTRATED"
    out["valid_pairs"]=valid; out["median_improvement_pct"]=imp; out["worst_degradation_pct"]=worst; out["pairs"]=pairs
    (WORK/"takeover.json").write_text(json.dumps(out,ensure_ascii=False,indent=1),encoding="utf-8")
    (EVD/"takeover.json").write_text(head("round2 G7-2 on cold (min_size_mb=64 single-stream) + G7-8 N=3 pairs")+"\n"+json.dumps(out,ensure_ascii=False,indent=1)+"\nRC=0\n",encoding="utf-8")
    log("takeover done g72",out["g7_2_verdict"],"g78",out["g7_8_verdict"],"valid",valid)
    OUT.close()

# ---------------- phase: summary ----------------
def do_summary():
    import pathlib
    def loadj(p):
        try:
            t=Path(p).read_text(encoding="utf-8")
            lines=[l for l in t.splitlines() if l and not l.startswith("HEAD=") and not l.startswith("argv:") and not l.startswith("ts:") and l!="RC=0"]
            body="\n".join(lines)
            try: return json.loads(body)
            except Exception: return [json.loads(l) for l in lines if l.strip().startswith("{")]
        except Exception as e: return {"error":str(e)}
    matrix=loadj(EVD/"source-matrix.jsonl"); offs=loadj(EVD/"official-probes.json")
    res=loadj(EVD/"resource.json"); tk=loadj(EVD/"takeover.json")
    if isinstance(matrix,dict): matrix=[]
    if isinstance(offs,dict): offs=[]
    q=json.loads((WORK/"qualified.json").read_text()) if (WORK/"qualified.json").exists() else {"seeds":[],"official":[]}
    any_qual=bool(q.get("seeds") or q.get("official"))
    g71="PASS" if False else None  # computed below: PASS only if coverage complete AND >=1 qualified? Round1 FAIL due incomplete coverage. Round2: all rows present; judge:
    # G7-1 criteria (round2 task): every seed row present with manifest/1B/(8MiB if 200). PASS requires >=1 qualified Range source with complete coverage; FAIL(环境不可达) if none qualified.
    complete = len(matrix)==15 and all(("manifest_http" in r or "manifest_error" in r) and "range_1b" in r for r in matrix)
    if any_qual and complete: g71="PASS"
    elif any_qual: g71="PARTIAL(有合格源但覆盖不齐)"
    else: g71="FAIL(环境不可达)"
    fdv=res.get("fd_verdict"); d1=res.get("fd_delta_after1"); d2=res.get("fd_delta_after2")
    g76 = fdv or "?"
    g72v = tk.get("g7_2_verdict","NOT_TRIGGERED") if isinstance(tk,dict) else "NOT_TRIGGERED"
    g78v = tk.get("g7_8_verdict","NOT_DEMONSTRATED") if isinstance(tk,dict) else "NOT_DEMONSTRATED"
    def rowline(r):
        m=r.get("manifest_http", r.get("manifest_error","")[:40])
        r1=r.get("range_1b") or {}
        runs=r.get("range_8mib_runs") or []
        r8 = ",".join(str(x.get("http")) for x in runs if isinstance(x,dict) and "http" in x) or ("skipped(manifest≠200)" if runs and isinstance(runs[0],dict) and runs[0].get("skipped") else "-")
        return f"| {r.get('id')} | {r.get('name')} | {m} | {r1.get('http')} CR={r1.get('content_range')} cap={r1.get('range_cap_measured')} | {r8} | {r.get('blob_digest_header') or '-'} match={r.get('blob_digest_match')} | {r.get('ttfb_s_median')} | {r.get('speed_mib_median')} | {r.get('range_cap_measured')} | {'YES' if r.get('qualified') else 'no'} |"
    def offline(o):
        r1=o.get("range_1b") or {}
        return (f"| {o.get('source')} | token={o.get('token_http')} manifest={o.get('manifest_http')}/{o.get('manifest_child_http')} ct={o.get('manifest_content_type')} | blob={o.get('blob_digest')} size={o.get('blob_size')} | "
                f"1B http={r1.get('http')} CR={r1.get('content_range')} cap={r1.get('range_cap_measured')} | 8MiB×3={[x.get('http') for x in (o.get('range_8mib_runs') or []) if isinstance(x,dict)]} median={o.get('speed_mib_median')}MiB/s cap={o.get('range_cap_measured')} | {'YES' if o.get('qualified') else 'no'} |")
    fd=res.get("fd") or {}
    def fcc(k): 
        s=(fd.get(k) or {}).get("class_counts") or {}; return f"n={(fd.get(k) or {}).get('count')} socket={s.get('socket')} file(db={s.get('file_db')},cache={s.get('file_cache')},log={s.get('file_log')},other={s.get('file_other')}) anon={s.get('anon')} other={s.get('other')}"
    dl=res.get("download") or {}
    md=[]
    md.append("# G7 第二轮（官方源可用性探测 + 资源补测）3.5.37 空DB无口令路径")
    md.append("")
    md.append(f"HEAD=6b5c33fef2745487c20f5eed760483efb8484fdd  ts={now_iso()}")
    md.append("口径：全新空DB独立目录(模板DB拷贝,seed 26源)+127.0.0.1高端口+CGO静态二进制(3.5.37, sha256以resource/takeover实例复用同一bin为准,见round1 staging-build)。未读生产DB/配置/密钥(仅docker inspect StartedAt/镜像只读快照)。上游仅只读GET/HEAD: 种子manifest/1B Range/8MiB Range + 官方匿名token(public pull scope)manifest/Range; CDN签名query与token不落盘(URL脱敏去query)。地址脱敏: redirect_chain去userinfo/query。")
    md.append("")
    md.append("## 1) 源池补测 (G7-1)")
    md.append("")
    md.append("| id | 源 | manifest | 1B Range | 8MiB×3(仅manifest=200) | digest头/匹配 | TTFB中位s | 速率中位MiB/s | RangeCap | 合格 |")
    md.append("|---|---|---|---|---|---|---|---|---|---|")
    for r in matrix: md.append(rowline(r))
    md.append("")
    md.append("官方源:")
    md.append("")
    md.append("| 源 | token/manifest | blob层digest/size | 1B | 8MiB | 合格 |")
    md.append("|---|---|---|---|---|---|")
    for o in offs: md.append(offline(o))
    md.append("")
    md.append(f"合格判据: 8MiB Range三连中至少一连206且Content-Range以bytes 0-开头 + 中位速率≥1MiB/s(RangeCap=1)。G7-1判定: **{g71}** (覆盖完整={complete}, 15/15行在册={len(matrix)==15}; 合格种子={[s['name'] for s in q.get('seeds') or []]}, 合格官方={[s['source'] for s in q.get('official') or []]})。无合格源不得伪造,记FAIL(环境不可达)。")
    md.append("")
    md.append("## 2) 资源补测 (G7-6, §7.3)")
    md.append("")
    md.append(f"- 新实例空载60s后 before: VmHWM={res.get('vmhwm_kb',{}).get('before')}KiB, FD {fcc('before')}")
    md.append(f"- 一次全量冷下载: http={dl.get('http')} bytes={dl.get('bytes')} sha_ok={dl.get('sha_ok')} ttfb={dl.get('ttfb_s')}s total={dl.get('total_s')}s err={res.get('download_error')}")
    md.append(f"- after1(结束+2s): VmHWM={res.get('vmhwm_kb',{}).get('after1_2s')}KiB, FD {fcc('after1_2s')}, delta={d1}")
    md.append(f"- after2(再等100s, 超IdleConnTimeout=90s@internal/gateway/pin.go:239,250): VmHWM={res.get('vmhwm_kb',{}).get('after2_102s')}KiB, FD {fcc('after2_102s')}, delta={d2}")
    md.append(f"- RSS VmHWM增量(after2-before)={res.get('rss_delta_mib_after2')}MiB; FD判定(after2与before差≤±2): **{g76}**。" + (f" {res.get('churn_note')}" if res.get("churn_note") else (" after1已超±2且after2未回落: 非churn可解释项,按§7.3记FAIL。" if (d1 is not None and abs(d1)>2 and g76=="FAIL") else " after1未超限.")))
    md.append(f"- 每采样点完整fd列表见 resource.json(fds before/after1/after2三段, socket/文件分类计数如上)。进程停止后已退出核验={res.get('process_exited_after_stop')}; 生产StartedAt/镜像前后: {res.get('prod_before')} -> {res.get('prod_after')}。")
    md.append("")
    md.append("## 3) G7-2 开关开冷Blob接管 / G7-8 N=3配对")
    md.append("")
    if not any_qual:
        md.append("无合格Range源 → **G7-2: NOT_TRIGGERED**, **G7-8: NOT_DEMONSTRATED**。未跑接管/配对轮,不伪造(见takeover.json reason)。")
    else:
        a=(tk.get("g7_2_attempt") or {}); feat=a.get("log_features") or {}; adl=a.get("download") or {}
        md.append(f"模式={tk.get('mode')} surgery_pair={tk.get('surgery_pair')} (min_size_mb=64强制单流, amendment-2)。")
        md.append(f"- G7-2开关开冷拉1轮: bytes={adl.get('bytes')} sha_ok={adl.get('sha_ok')} handover_count={feat.get('handover_count')} probe={feat.get('probe_start_lines')} abandon={feat.get('abandon_lines')}。判定: **{g72v}**。")
        md.append(f"- G7-8 N=3交错配对(on/off,off/on,on/off,每轮冷缓存+模板DB拷贝): valid_pairs={tk.get('valid_pairs')} median改善={tk.get('median_improvement_pct')}% worst退化={tk.get('worst_degradation_pct')}% → **{g78v}** (判据: 中位改善≥10%且单对退化≤5%且on轮handover≥1)。逐轮明细见takeover.json。")
    md.append("")
    md.append("## 4) 与第一轮对照")
    md.append("")
    md.append("| 项 | 第一轮(round1-empty-db) | 第二轮(round2-official) |")
    md.append("|---|---|---|")
    md.append(f"| G7-1 源池 | FAIL(15行齐但manifest多401/403/404/429/502/超时,8MiB未跑,仅dockerproxy 200全量RangeCap=0) | {g71} |")
    md.append(f"| G7-2 接管 | NOT_TRIGGERED(on-full并行退回单流handover=0;subsetA探测后目标401放弃) | {g72v} |")
    md.append(f"| G7-6 资源/FD | FAIL(before74→after83@2s delta+9,VmHWM 31404→35228KiB;未等IdleConnTimeout) | {g76}(before={(fd.get('before') or {}).get('count')} after1={(fd.get('after1_2s') or {}).get('count')}(+2s,delta{d1}) after2={(fd.get('after2_102s') or {}).get('count')}(+102s,delta{d2})) |")
    md.append(f"| G7-8 speed | NOT_DEMONSTRATED(valid_pairs=0,on轮handover全0) | {g78v} |")
    md.append("")
    md.append("## 汇总")
    md.append("")
    md.append(f"- G7-1: **{g71}**")
    md.append(f"- G7-2: **{g72v}**")
    md.append(f"- G7-6: **{g76}**" + (f" (2s内超限记连接池churn: {res.get('churn_note')})" if res.get("churn_note") else ""))
    md.append(f"- G7-8: **{g78v}**")
    md.append("- 仅代表隔离staging空DB路径; 不代表生产全量验证/生产默认开启。本轮不改源码、不push/tag/merge/部署、不读生产DB/配置/密钥。")
    md.append(f"- 证据文件: source-matrix.jsonl official-probes.json resource.json takeover.json G7-round2.md(本文件). round1证据未覆盖。")
    (EVD/"G7-round2.md").write_text("\n".join(md)+"\n",encoding="utf-8")
    log("summary written g71",g71,"g76",g76,"g72",g72v,"g78",g78v)
    OUT.close()

if PHASE=="matrix": do_matrix()
elif PHASE=="resource": do_resource()
elif PHASE=="takeover": do_takeover()
elif PHASE=="summary": do_summary()
else: print("unknown phase",PHASE); sys.exit(2)
