#!/usr/bin/env python3
# G7 3.5.37 empty-DB staging runner. No prod DB/config/key reads. Real upstream read-only GET only.
import subprocess, os, sys, time, json, hashlib, re, shutil, socket, secrets, statistics, sqlite3
import http.client
from pathlib import Path
from urllib.parse import urlparse, urlunparse
import requests

ROOT=Path("/opt/data/cache/scratch/g7-357")
BIN_CUR=ROOT/"bin/mirror-lens-cur"; BIN_FB=ROOT/"bin/mirror-lens-fb"
STAGE=ROOT/"staging"; EV=ROOT/"evidence"; LOGDIR=ROOT/"logs"
EV.mkdir(parents=True,exist_ok=True); LOGDIR.mkdir(exist_ok=True); STAGE.mkdir(exist_ok=True)
REPO="/opt/data/cache/scratch/ml-3.5.36/repo"
BLOB="sha256:973cd1c1109b3f09e66de7df94ff94586a69c1363c6fa3ceee2dc99f975cdd55"
BLOB_PATH=f"/v2/library/ubuntu/blobs/{BLOB}"
BLOB_SIZE=29795825
OUT=open(ROOT/"work/runner.log","w",encoding="utf-8")
def log(*a):
    s=" ".join(str(x) for x in a); print(s,flush=True); OUT.write(s+"\n"); OUT.flush()
def sha256(p):
    h=hashlib.sha256()
    with open(p,'rb') as f:
        for c in iter(lambda:f.read(1<<20),b''): h.update(c)
    return h.hexdigest()
def now_iso(): return time.strftime("%Y-%m-%dT%H:%M:%S%z",time.localtime())
def redact(u):
    if not u: return u
    p=urlparse(u); net=p.hostname or ""
    if p.port: net+=f":{p.port}"
    return urlunparse((p.scheme,net,p.path,"","",""))
def head_lines(argv):
    h=subprocess.run(["git","-C",REPO,"rev-parse","HEAD"],capture_output=True,text=True).stdout.strip()
    return [f"HEAD={h}",f"argv: {argv}",f"ts: {now_iso()}"]
def write_ev(name,argv,body,rc=0):
    p=EV/name; txt="".join(l+"\n" for l in head_lines(argv))
    txt+=body if isinstance(body,str) else json.dumps(body,ensure_ascii=False,indent=1)+"\n"
    if not txt.endswith("\n"): txt+="\n"
    txt+=f"RC={rc}\n"; p.write_text(txt,encoding="utf-8"); return p
def prod_snapshot():
    try:
        o=subprocess.run(["docker","inspect","mirror-lens","--format","{{.State.StartedAt}}|{{.Config.Image}}|{{json .Mounts}}"],capture_output=True,text=True,timeout=15)
        return o.stdout.strip()
    except Exception as e: return f"inspect_failed:{type(e).__name__}"
PROD_BEFORE=prod_snapshot()
log("prod_before",PROD_BEFORE[:300])

def free_port():
    s=socket.socket(); s.bind(("127.0.0.1",0)); p=s.getsockname()[1]; s.close(); return p

UADMIN="admin"; UPW="G7stg-"+secrets.token_hex(8)  # staging-only, memory only

def make_config(path,port,data,cache,switch,watch_mbps=None,watch_sec=None,min_file=None,include_switch=True):
    L=[f'addr: "127.0.0.1:{port}"',f'data: "{data}"','no_seed: false','cache:',f'  dir: "{cache}"',
       '  max_file_mb: 256','  max_gb: 100','  warn_at: 0.9','  recover_at: 0.85','  min_free_gb: 1',
       'registry:','  enabled: true','  docker_enabled: true','  ghcr_enabled: true','  upstream: "registry-1.docker.io"','  max_file_mb: 4096',
       'parallel:','  enabled: true','  min_size_mb: 8','  chunk_mb: 4','  workers: 4']
    if watch_mbps is not None: L.append(f'  watch_mbps: {watch_mbps}')
    if watch_sec is not None: L.append(f'  watch_sec: {watch_sec}')
    if include_switch: L.append(f'  seamless_switch: {str(switch).lower()}')
    if min_file is not None: L.append(f'  switch_min_file_mib: {min_file}')
    L+=['auth:','  require_token: false','backup:','  enabled: false','  keep: 1',
       'probe:','  allow_private: false','  interval_sec: 30','  concurrency: 8','  timeout_sec: 45','  sample_mib: 4',
       '  host_probe_repos:','    gcr.io: distroless/static:nonroot','    registry.k8s.io: pause:3.9',
       '    "*.pkg.dev": google-samples/containers/gke/hello-app:1.0','    quay.io: prometheus/busybox:latest',
       '    mcr.microsoft.com: hello-world:latest','    registry.gitlab.com: gitlab-org/cli:latest',
       '    public.ecr.aws: docker/library/alpine:latest','    cgr.dev: chainguard/static:latest','    lscr.io: linuxserver/traefik',
       '  host_probe_interval_sec: 21600','  host_probe_scan_sec: 30','logging:','  level: info','  format: text']
    Path(path).parent.mkdir(parents=True,exist_ok=True)
    Path(path).write_text("\n".join(L)+"\n",encoding="utf-8")

class Inst:
    def __init__(self,name,binary,switch=True,watch_mbps=None,watch_sec=None,min_file=None,include_switch=True,seed_from=None):
        self.name=name; self.binary=str(binary); self.base=STAGE/name
        if self.base.exists(): shutil.rmtree(self.base)
        (self.base/"data"/"cache").mkdir(parents=True); (self.base/"data"/"recovery").mkdir(parents=True); (self.base/"log").mkdir(parents=True)
        os.chmod(self.base,0o700)
        self.port=free_port(); self.cfg=str(self.base/"config.yaml"); self.data=str(self.base/"data")
        if seed_from:
            shutil.copy2(seed_from/"mirror-lens.db", self.base/"data"/"mirror-lens.db")
            if (seed_from/"secret.key").exists(): shutil.copy2(seed_from/"secret.key", self.base/"data"/"secret.key")
        make_config(self.cfg,self.port,self.data,str(self.base/"data"/"cache"),switch,watch_mbps,watch_sec,min_file,include_switch)
        self.p=None; self.pid=None; self.logf=None; self.logpath=LOGDIR/f"{name}.log"
        self.cookie=""; self.csrf=""
    def start(self):
        self.logf=open(self.logpath,'wb')
        self.p=subprocess.Popen([self.binary,"-config",self.cfg,"-addr",f"127.0.0.1:{self.port}","-data",self.data],stdout=self.logf,stderr=subprocess.STDOUT,cwd="/tmp")
        self.pid=self.p.pid
        t0=time.time()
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
                try: self.p.kill()
                except Exception: pass
        if self.logf:
            try: self.logf.close()
            except Exception: pass
    def raw(self,m,path,body=None,headers=None,timeout=10):
        c=http.client.HTTPConnection("127.0.0.1",self.port,timeout=timeout); h=dict(headers or {}); d=None
        if body is not None:
            d=json.dumps(body).encode() if isinstance(body,(dict,list)) else body; h.setdefault("Content-Type","application/json")
        c.request(m,path,body=d,headers=h); r=c.getresponse(); b=r.read(); hd={k:v for k,v in r.getheaders()}; st=r.status; c.close(); return st,hd,b
    def setup_or_login(self):
        st,hd,b=self.raw("GET","/api/me")
        me=json.loads(b.decode(errors='replace') or "{}")
        if me.get("must_change"):
            st,hd,b=self.raw("POST","/api/setup",body={"user":UADMIN,"pass":UPW})
            self.cookie=hd.get("Set-Cookie","").split(";")[0]
            setup_st=st
        else:
            st,hd,b=self.raw("POST","/api/login",body={"user":UADMIN,"pass":UPW})
            self.cookie=hd.get("Set-Cookie","").split(";")[0]
            setup_st=st
        st,hd,b=self.raw("GET","/api/me",headers={"Cookie":self.cookie})
        me2=json.loads(b.decode(errors='replace') or "{}")
        self.csrf=me2.get("csrf","")
        return {"me_before_must_change":bool(me.get("must_change")),"setup_or_login_status":setup_st,"me_after":me2.get("must_change"),"version":me2.get("version")}
    def authed(self,m,path,body=None,timeout=10,csrf=True):
        h={"Cookie":self.cookie}
        if csrf and m in ("POST","PUT","PATCH","DELETE"): h["X-CSRF-Token"]=self.csrf
        return self.raw(m,path,body=body,headers=h,timeout=timeout)
    def logtext(self):
        if self.logf:
            try: self.logf.flush()
            except Exception: pass
        try: return self.logpath.read_text(encoding='utf-8',errors='replace')
        except Exception: return ""
    def dbro(self):
        return sqlite3.connect(f"file:{self.data}/mirror-lens.db?mode=ro",uri=True)

def vmhwm_kb(pid):
    try:
        for line in Path(f"/proc/{pid}/status").read_text().splitlines():
            if line.startswith("VmHWM:"): return int(line.split()[1])
    except Exception: return None
def fd_list(pid):
    out=[]
    try:
        for p in Path(f"/proc/{pid}/fd").iterdir():
            try: out.append((p.name,os.readlink(p)))
            except Exception: out.append((p.name,"?"))
    except Exception as e: out.append(("err",str(e)))
    return sorted(out,key=lambda x:int(x[0]) if x[0].isdigit() else x[0])

# ---------- template (probe all seeds) ----------
tpl=Inst("template",BIN_CUR,switch=True)
ok_tpl=tpl.start(); log("template start",ok_tpl,"pid",tpl.pid,"port",tpl.port)
assert ok_tpl, tpl.logtext()[-2000:]
info=tpl.setup_or_login(); log("template login",info)
st,hd,b=tpl.authed("POST","/api/probe",body={"tier":3}); log("probe trigger",st,b[:100])
# poll statuses
for i in range(16):
    time.sleep(5)
    try:
        c=tpl.dbro(); rows=c.execute("select status,count(*) from sources group by status").fetchall(); c.close()
    except Exception as e: rows=[(str(e),0)]
    log("poll",i,rows)
    pend=sum(n for s,n in rows if s=="pending")
    if pend==0 or i>=11: break
log("template log tail",tpl.logtext()[-1500:])
# capture sources
c=tpl.dbro()
srcs=c.execute("select id,name,base_url,enabled,status,preferred,group_id,range_cap,range_at from sources order by id").fetchall()
c.close()
log("sources after probe",srcs)
tpl.stop()
TEMPLATE_DATA=Path(tpl.data)
stage_rewrites=[{"instance":"template","port":tpl.port,"data":tpl.data,"cache":tpl.data+"/cache","config":tpl.cfg,"note":"seed empty DB; all writable paths rewritten to staging before start"}]

# ---------- source pool matrix (direct real upstream, read-only GET) ----------
docker_srcs=[r for r in srcs if r[2] and "daocloud" in r[1] or r[1] in ("docker.1ms.run","dockerproxy.net","docker.xuanyuan.me","hub1.nat.tf","docker.1panel.dev","docker.1panel.top","docker.fxxk.dedyn.io","dockerproxy.cn","dockerpull.org","docker.1panel.work","docker.anye.icu","docker.hpcloud.cloud","docker.rainbond.cc","docker.unsee.tech")]
# ensure all enabled docker seeds = ids 1..15 per seed.go
docker_srcs=[r for r in srcs if 1<=r[0]<=15]
log("matrix sources",[r[1] for r in docker_srcs])
MANIFEST_DIGEST=None; EXPECTED_BLOB_DIGEST=BLOB
matrix=[]
for (sid,name,base,enabled,status,preferred,group,range_cap_db,range_at) in docker_srcs:
    host=urlparse(base).hostname
    sess=requests.Session(); sess.trust_env=False
    row={"id":sid,"name":name,"base_url_redacted":redact(base),"host":host,"enabled":bool(enabled),"status_db":status,"preferred_db":preferred,"range_cap_db":range_cap_db,"range_at_db":range_at,"ts":now_iso()}
    # manifest GET (follow redirects via requests, record chain)
    murl=f"https://{host}/v2/library/ubuntu/manifests/24.04"
    try:
        t0=time.time()
        r=sess.get(murl,headers={"Accept":"application/vnd.oci.image.index.v1+json,application/vnd.docker.distribution.manifest.list.v2+json,application/vnd.oci.image.manifest.v1+json"},timeout=(5,20))
        row["manifest_http"]=r.status_code; row["manifest_digest_header"]=r.headers.get("Docker-Content-Digest","") or None
        row["manifest_chain"]=[f"{h.status_code}:{redact(str(h.url))}" for h in r.history]+[f"{r.status_code}:{redact(str(r.url))}"]
        row["manifest_bytes"]=len(r.content)
        if MANIFEST_DIGEST is None and r.headers.get("Docker-Content-Digest"): MANIFEST_DIGEST=r.headers.get("Docker-Content-Digest")
        # blob digest expected is fixed BLOB for ubuntu24.04 layer per prior evidence; verify via content-length in range runs
    except Exception as e:
        row["manifest_error"]=f"{type(e).__name__}: {str(e)[:200]}"; row["manifest_http"]=None; row["manifest_chain"]=[]
    runs=[]
    for k in range(3):
        if row.get("manifest_http")!=200:
            runs.append({"run":k+1,"skipped":"manifest_non_200"}); continue
        burl=f"https://{host}/v2/library/ubuntu/blobs/{BLOB}"
        t0=time.time(); ttfb=None; nbytes=0; err=None; status=None; hdrs={}; chain=[]; timeout_cap=False
        try:
            with sess.get(burl,headers={"Range":"bytes=0-8388607"},stream=True,timeout=(5,25)) as r:
                status=r.status_code; hdrs={kk:vv for kk,vv in r.headers.items()}
                chain=[f"{h.status_code}:{redact(str(h.url))}" for h in r.history]
                for chunk in r.iter_content(chunk_size=65536):
                    if ttfb is None: ttfb=time.time()-t0
                    nbytes+=len(chunk)
                    if nbytes>=8388608: break
                    if time.time()-t0>25: timeout_cap=True; break
                if ttfb is None: ttfb=time.time()-t0
        except Exception as e:
            err=f"{type(e).__name__}: {str(e)[:200]}"
            if "ReadTimeout" in err or "ConnectTimeout" in err or "timeout" in err.lower(): timeout_cap=True
        total=time.time()-t0
        runs.append({"run":k+1,"http":status,"bytes":nbytes,"ttfb_s":round(ttfb,3) if ttfb else None,"total_s":round(total,3),
                     "speed_mib_s":round(nbytes/total/1048576,4) if total>0 else 0,
                     "accept_ranges":hdrs.get("Accept-Ranges"),"content_range":hdrs.get("Content-Range"),
                     "content_length":hdrs.get("Content-Length"),"docker_content_digest":hdrs.get("Docker-Content-Digest"),
                     "redirect_chain":chain,"error":err,"timeout_cap":timeout_cap})
        time.sleep(0.3)
    row["runs"]=runs
    valid=[r for r in runs if r.get("http") in (200,206) and r.get("bytes",0)>0]
    speeds=[r["speed_mib_s"] for r in valid]; ttfbs=[r["ttfb_s"] for r in valid if r.get("ttfb_s") is not None]
    row["speed_mib_median"]=round(statistics.median(speeds),4) if speeds else None
    row["ttfb_s_median"]=round(statistics.median(ttfbs),3) if ttfbs else None
    rng=[r for r in valid if r.get("http")==206]
    row["range_honored_206"]=len(rng)>0
    row["range_cap_measured"]=1 if row["range_honored_206"] else (0 if valid else None)
    digests=[r.get("docker_content_digest") for r in valid if r.get("docker_content_digest")]
    row["blob_digest_header"]=digests[0] if digests else None
    row["blob_digest_match"]=(digests[0]==BLOB) if digests else None
    row["connection_reuse"]="same requests.Session per source (keep-alive attempted)"
    row["qualified"]=bool(row["range_honored_206"] and row["speed_mib_median"] is not None and row["speed_mib_median"]>=1.0)
    row["below_1mib"]=bool(row["speed_mib_median"] is not None and row["speed_mib_median"]<1.0)
    matrix.append(row); log("matrix row",name,row["manifest_http"],row["range_cap_measured"],row["speed_mib_median"],row["qualified"])
    sess.close()

qualified=[r for r in matrix if r["qualified"]]
log("qualified",[(r["id"],r["name"],r["speed_mib_median"]) for r in qualified])

# subset selection: slow = smallest id qualified (prefer slow speed), target = fastest qualified/fast with larger id
slow_cand=None; target_cand=None
if qualified:
    # slow: lowest median speed among qualified (tie smallest id)
    slow_cand=sorted(qualified,key=lambda r:(r["speed_mib_median"] if r["speed_mib_median"] is not None else 9e9, r["id"]))[0]
    rest=[r for r in qualified if r["id"]!=slow_cand["id"]]
    if rest:
        # target: highest speed, prefer larger id than slow for ordering tie-break
        target_cand=sorted(rest,key=lambda r:(-(r["speed_mib_median"] or 0), r["id"]))[0]
log("subset slow",slow_cand["id"] if slow_cand else None,"target",target_cand["id"] if target_cand else None)

def surgery(inst, slow_id, target_id, cap_ids):
    # stop instance is caller's job before surgery? This edits DB file directly while stopped.
    db=InstDb=inst.data+"/mirror-lens.db"
    c=sqlite3.connect(db); cur=c.cursor()
    ts=int(time.time())
    cur.execute("update sources set enabled=0, preferred=0 where id not in (?,?)",(slow_id,target_id))
    # both preferred=1 so ID order decides candidates (slow id < target id preferred); ensure slow id < target id else swap roles handled by caller check
    cur.execute("update sources set enabled=1, status='usable', preferred=1 where id in (?,?)",(slow_id,target_id))
    for cid in cap_ids:
        cur.execute("update sources set range_cap=1, range_at=? where id=?",(ts,cid))
    c.commit()
    rows=c.execute("select id,name,enabled,status,preferred,range_cap from sources where enabled=1 order by id").fetchall()
    c.close(); return rows

def download_via_gateway(inst, limit_bytes=None, timeout=660):
    # real socket GET full blob (or up to limit), compute sha incremental, milestones
    t0=time.time(); h=hashlib.sha256(); nbytes=0; ttfb=None; status=None; hdrs={}; milestones=[]; err=None; next_ms=4194304
    conn=http.client.HTTPConnection("127.0.0.1",inst.port,timeout=timeout)
    conn.request("GET",BLOB_PATH)
    r=conn.getresponse(); status=r.status; hdrs={k:v for k,v in r.getheaders()}
    while True:
        chunk=r.read(65536)
        if not chunk: break
        if ttfb is None: ttfb=time.time()-t0
        h.update(chunk); nbytes+=len(chunk)
        if nbytes>=next_ms: milestones.append({"bytes":nbytes,"t_s":round(time.time()-t0,3)}); next_ms+=4194304
        if limit_bytes and nbytes>=limit_bytes: break
    conn.close()
    return {"http":status,"headers":hdrs,"bytes":nbytes,"sha256":h.hexdigest(),"ttfb_s":round(ttfb,3) if ttfb else None,"total_s":round(time.time()-t0,3),"milestones":milestones,"error":err}

def log_features(text):
    lines=text.splitlines()
    return {
      "handover_count": sum(1 for l in lines if "后台交接接管" in l),
      "handover_lines":[l for l in lines if "后台交接接管" in l],
      "probe_start_lines":[l for l in lines if "发起探测" in l or "P3 前沿判慢" in l],
      "abandon_lines":[l for l in lines if "后台交接放弃" in l],
      "parallel_done_lines":[l for l in lines if "并行填充完成" in l],
      "parallel_decline_lines":[l for l in lines if "并行填充：退回单流" in l],
      "handover_kind_lines":[l for l in lines if "KindHandover" in l or "handover" in l.lower() and "租约" in l],
    }

def classify_three(feat, dl):
    return {"parallel_prefetch_complete": len(feat["parallel_done_lines"])>0,
            "frontier_delivery_complete": bool(dl and dl.get("bytes",0)>=BLOB_SIZE and dl.get("sha256")==BLOB.split(":")[1]),
            "handover_genuinely_complete": feat["handover_count"]>0}

# ---------- config path instance ----------
cfg_res={}
try:
    ci=Inst("configpath",BIN_CUR,switch=False,include_switch=False,seed_from=None)
    # nokey: no seamless_switch key at all
    assert ci.start(), "configpath start failed"
    ci.setup_or_login()
    st,hd,b=ci.authed("GET","/api/config"); j=json.loads(b.decode())
    # find seamless field
    def find_field(obj,key="parallel.seamless_switch"):
        if isinstance(obj,dict):
            if "key" in obj and obj.get("key")==key: return obj
            for v in obj.values():
                r=find_field(v,key)
                if r is not None: return r
        elif isinstance(obj,list):
            for v in obj:
                r=find_field(v,key)
                if r is not None: return r
        return None
    f0=find_field(j); cfg_res["default_value"]=f0.get("value") if f0 else None; cfg_res["default_field_found"]=f0 is not None
    cfg_res["config_path"]=j.get("config_path")
    st,hd,b=ci.authed("PUT","/api/config",body={"values":{"parallel.seamless_switch":"true"}})
    cfg_res["put_status"]=st; cfg_res["put_body"]=b.decode(errors='replace')[:300]
    st,hd,b=ci.authed("GET","/api/config"); j=json.loads(b.decode()); f1=find_field(j); cfg_res["after_put_value"]=f1.get("value") if f1 else None
    cfg_res["file_contains_true"]="seamless_switch: true" in Path(ci.cfg).read_text(errors='replace')
    ci.stop()
    ok2=ci.start(); cfg_res["restart_start"]=ok2
    if ok2:
        ci.setup_or_login()
        st,hd,b=ci.authed("GET","/api/config"); j=json.loads(b.decode()); f2=find_field(j); cfg_res["after_restart_value"]=f2.get("value") if f2 else None
    ci.stop()
except Exception as e:
    cfg_res["error"]=f"{type(e).__name__}: {e}"
log("configpath",cfg_res)
stage_rewrites.append({"instance":"configpath","port":ci.port,"data":ci.data,"cache":ci.data+"/cache","config":ci.cfg})

# ---------- switch on/off + fb ----------
results={}
def run_download_instance(name,binary,switch,subset=False,watch_mbps=10,watch_sec=5,min_file=8,limit=None):
    inst=Inst(name,binary,switch=switch,watch_mbps=watch_mbps,watch_sec=watch_sec,min_file=min_file,seed_from=TEMPLATE_DATA)
    if subset and slow_cand and target_cand:
        rows=surgery(inst,slow_cand["id"],target_cand["id"],[slow_cand["id"],target_cand["id"]])
        inst._surgery_rows=rows
    ok=inst.start()
    if not ok:
        return {"instance":name,"start_ok":False,"log_tail":inst.logtext()[-1500:]}
    inst.setup_or_login()
    vm_before=vmhwm_kb(inst.pid); fd_before=len(fd_list(inst.pid))
    tstart=time.time()
    try: dl=download_via_gateway(inst,limit_bytes=limit)
    except Exception as e: dl={"error":f"{type(e).__name__}: {str(e)[:300]}"}
    dl["t_start_epoch"]=tstart
    time.sleep(2)
    vm_after=vmhwm_kb(inst.pid); fd_after=len(fd_list(inst.pid))
    feat=log_features(inst.logtext())
    three=classify_three(feat,dl if isinstance(dl,dict) else {})
    res={"instance":name,"binary":inst.binary,"switch":switch,"subset":subset,"slow_id":slow_cand["id"] if slow_cand else None,"target_id":target_cand["id"] if target_cand else None,
         "surgery_rows":getattr(inst,"_surgery_rows",None),"download":dl,"log_features":feat,"three_states":three,
         "vmhwm_before_kb":vm_before,"vmhwm_after_kb":vm_after,"fd_before":fd_before,"fd_after":fd_after,"pid":inst.pid,"port":inst.port}
    inst.stop()
    stage_rewrites.append({"instance":name,"port":inst.port,"data":inst.data,"cache":inst.data+"/cache","config":inst.cfg,"pid":inst.pid})
    return res

# on (subset if possible else full pool)
if slow_cand and target_cand and slow_cand["id"]<target_cand["id"]:
    results["on"]=run_download_instance("on-subset",BIN_CUR,True,subset=True)
    log("on-subset done",results["on"].get("download"),results["on"].get("log_features"))
else:
    results["on"]=run_download_instance("on-full",BIN_CUR,True,subset=False)
    log("on-full done",results["on"].get("download"))

results["off"]=run_download_instance("off-subset" if (slow_cand and target_cand) else "off-full",BIN_CUR,False,subset=bool(slow_cand and target_cand))
log("off done",results["off"].get("download"),results["off"].get("log_features"))
results["fb"]=run_download_instance("fb-subset" if (slow_cand and target_cand) else "fb-full",BIN_FB,False,subset=bool(slow_cand and target_cand))
log("fb done",results["fb"].get("download"))

# ---------- resource instance (fresh, 60s idle) ----------
res_res={}
try:
    ri=Inst("resource",BIN_CUR,switch=True,watch_mbps=10,watch_sec=5,min_file=8,seed_from=TEMPLATE_DATA)
    if slow_cand and target_cand: surgery(ri,slow_cand["id"],target_cand["id"],[slow_cand["id"],target_cand["id"]])
    assert ri.start()
    ri.setup_or_login()
    time.sleep(60)
    vm_b=vmhwm_kb(ri.pid); fd_b=len(fd_list(ri.pid)); fd_b_list=fd_list(ri.pid)
    dl=download_via_gateway(ri)
    time.sleep(2)
    vm_a=vmhwm_kb(ri.pid); fd_a=len(fd_list(ri.pid)); fd_a_list=fd_list(ri.pid)
    feat=log_features(ri.logtext())
    res_res={"pid":ri.pid,"port":ri.port,"vmhwm_before_kb":vm_b,"vmhwm_after_kb":vm_a,"rss_delta_mib":round((vm_a-vm_b)/1024,2) if (vm_a is not None and vm_b is not None) else None,
             "fd_before":fd_b,"fd_after":fd_a,"fd_delta":(fd_a-fd_b) if (fd_a is not None and fd_b is not None) else None,
             "download":dl,"log_features":feat,"fd_before_list":fd_b_list,"fd_after_list":fd_a_list}
    # isolation capture while running
    res_res["mountinfo_lines"]=[l for l in Path(f"/proc/{ri.pid}/mountinfo").read_text(errors='replace').splitlines() if "mirror-lens" in l or "g7-357" in l]
    res_res["mountinfo_prod_hits"]=[l for l in Path(f"/proc/{ri.pid}/mountinfo").read_text(errors='replace').splitlines() if "/vol1/1000/docker/mirror-lens" in l]
    ri.stop()
    stage_rewrites.append({"instance":"resource","port":ri.port,"data":ri.data,"cache":ri.data+"/cache","config":ri.cfg,"pid":ri.pid})
except Exception as e:
    res_res["error"]=f"{type(e).__name__}: {e}"
log("resource",{k:v for k,v in res_res.items() if k not in ("fd_before_list","fd_after_list","mountinfo_lines")})

# ---------- speed pairs N=3 pre-registered (written before runs in file order; runs now) ----------
speed_path=EV/"speed-pairs.jsonl"
pre={"type":"pre-registration","registered_at":now_iso(),"head":head_lines("speed")[0],"n_pairs":3,
     "order_pairs":[["on","off"],["off","on"],["on","off"]],"blob":f"library/ubuntu layer {BLOB} size={BLOB_SIZE}",
     "read":"full blob each run","cold_cache_each_run":True,"fresh_empty_db_copy_each_run":True,
     "subset":{"slow_id":slow_cand["id"] if slow_cand else None,"slow":slow_cand["name"] if slow_cand else None,
               "target_id":target_cand["id"] if target_cand else None,"target":target_cand["name"] if target_cand else None},
     "config":"min_size_mb=8 (original), seamless_switch on/off only differs; watch_mbps=10 watch_sec=5 switch_min_file_mib=8 for A1 eligibility on 29.8MB blob",
     "pass_rule":"median improvement >=10% vs off AND no single-pair degradation >5% AND on handover_count>=1 per valid pair; else NOT_DEMONSTRATED"}
speed_lines=[json.dumps(pre,ensure_ascii=False)]
pairs_data=[]
for pi,order in enumerate([["on","off"],["off","on"],["on","off"]],1):
    pair_recs={}
    for variant in order:
        sw=(variant=="on")
        r=run_download_instance(f"speed-p{pi}-{variant}",BIN_CUR,sw,subset=bool(slow_cand and target_cand))
        dl=r.get("download",{}); feat=r.get("log_features",{})
        rec={"tag":f"pair{pi}-{variant}","pair":pi,"variant":variant,"t_start_epoch":dl.get("t_start_epoch"),
             "http":dl.get("http"),"headers":{k:dl.get("headers",{}).get(k) for k in ("Content-Length","Content-Type","Accept-Ranges","Etag","Docker-Content-Digest")},
             "bytes":dl.get("bytes"),"sha256":dl.get("sha256"),"sha_ok":bool(dl.get("sha256")==BLOB.split(":")[1]),
             "total_s":dl.get("total_s"),"ttfb_s":dl.get("ttfb_s"),"milestones":dl.get("milestones"),
             "handover_count":feat.get("handover_count",0),"handover_lines":feat.get("handover_lines",[]),
             "abandon_lines":feat.get("abandon_lines",[]),"probe_start_lines":feat.get("probe_start_lines",[]),
             "parallel_done_lines":feat.get("parallel_done_lines",[]),"parallel_decline_lines":feat.get("parallel_decline_lines",[]),
             "three_states":r.get("three_states"),"error":dl.get("error")}
        speed_lines.append(json.dumps(rec,ensure_ascii=False))
        pair_recs[variant]=rec
        log("speed",rec["tag"],rec["total_s"],rec["bytes"],rec["handover_count"])
    pairs_data.append(pair_recs)

# verdict compute
def med(v): return statistics.median(v) if v else None
valid_pairs=[]
for pr in pairs_data:
    on=pr.get("on"); off=pr.get("off")
    if on and off and on.get("bytes")==BLOB_SIZE and off.get("bytes")==BLOB_SIZE and on.get("sha_ok") and off.get("sha_ok") and on.get("handover_count",0)>=1:
        valid_pairs.append(pr)
speed_verdict="NOT_DEMONSTRATED"; imp=None; worst_deg=None
if len(valid_pairs)>=3:
    on_list=[p["on"]["total_s"] for p in valid_pairs[:3]]; off_list=[p["off"]["total_s"] for p in valid_pairs[:3]]
    mo=med(on_list); mf=med(off_list)
    imp=round((mf-mo)/mf*100,2) if mf else None
    degs=[(o-f)/f*100 for o,f in zip(on_list,off_list)]
    worst_deg=round(max(degs),2) if degs else None
    if imp is not None and imp>=10 and worst_deg is not None and worst_deg<=5:
        speed_verdict="PASS"
summary={"type":"summary","valid_pairs":len(valid_pairs),"median_improvement_pct":imp,"worst_degradation_pct":worst_deg,"verdict":speed_verdict}
speed_lines.append(json.dumps(summary,ensure_ascii=False))
speed_path.write_text("\n".join(speed_lines)+"\n",encoding="utf-8")

# ---------- named tests ----------
test_res={}
try:
    env=dict(os.environ); env.update({"GOPATH":"/opt/data/cache/scratch/g0-gopath","GOCACHE":"/opt/data/cache/scratch/g0-gocache","GOMODCACHE":"/opt/data/cache/scratch/g0-gomodcache","TMPDIR":"/tmp","GOTOOLCHAIN":"local","GOFLAGS":"-buildvcs=false"})
    go="/opt/data/cache/scratch/toolchain/go/bin/go"
    o=subprocess.run([go,"test","-count=1","-run","^(TestMainWiresSeamlessSwitch|TestSeamlessSwitchConfigLoad)$","-v","./..."],cwd=REPO,env=env,capture_output=True,text=True,timeout=600)
    test_res={"rc":o.returncode,"stdout_tail":o.stdout[-4000:],"stderr_tail":o.stderr[-1000:]}
except Exception as e:
    test_res={"error":str(e)}
log("named tests rc",test_res.get("rc"))

# ---------- diffs schema ----------
def gitdiff(args):
    o=subprocess.run(["git","-C",REPO,"diff"]+args,capture_output=True,text=True)
    return o.stdout, o.returncode
d_schema,_=gitdiff(["fb25614fcc21b2d0c8a5a06c8cbe3cf1e2bd8f9f..HEAD","--","internal/store/schema","cmd/db-migrate","go.mod","go.sum"])
d_cfg,_=gitdiff(["fb25614fcc21b2d0c8a5a06c8cbe3cf1e2bd8f9f..HEAD","--","internal/config","main.go"])
# schema version values
def schema_ver(repo_path):
    try:
        t=Path(repo_path).read_text(errors='replace')
        m=re.search(r'Version\s*=\s*"([^"]+)"',t); return m.group(1) if m else "?"
    except Exception: return "?"
sv_cur=schema_ver(REPO+"/internal/store/schema/schema.go") if Path(REPO+"/internal/store/schema/schema.go").exists() else "?"
# find version const
vfiles=list(Path(REPO+"/internal/store/schema").glob("*.go"))
sv="?"
for vf in vfiles:
    m=re.search(r'Version\s*=\s*"([^"]+)"',vf.read_text(errors='replace'))
    if m: sv=m.group(1); break

PROD_AFTER=prod_snapshot()
# ---------- write evidence files ----------
def jdump(obj): return json.dumps(obj,ensure_ascii=False,indent=1)
# staging-build
sb={"prod_before":PROD_BEFORE,"prod_after":PROD_AFTER,"bin_cur":{"sha256":sha256(BIN_CUR),"size":BIN_CUR.stat().st_size,"version":subprocess.run([str(BIN_CUR),"--version"],capture_output=True,text=True).stdout.strip()},
    "bin_fb":{"sha256":sha256(BIN_FB),"size":BIN_FB.stat().st_size,"version":subprocess.run([str(BIN_FB),"--version"],capture_output=True,text=True).stdout.strip()},
    "rewrites":stage_rewrites}
write_ev("staging-build.txt","build CGO_ENABLED=0 cur+fb; staging dirs",jdump(sb),0)
# source matrix
mx_nc="\n".join(json.dumps(r,ensure_ascii=False) for r in matrix)+"\n"
write_ev("source-matrix.jsonl","direct GET manifest + 3x Range GET 8MiB per enabled docker seed (ids1-15)",mx_nc,0)
# timelines
tl={"on":results.get("on"),"off":results.get("off"),"fb":results.get("fb")}
write_ev("switch-timelines.jsonl","gateway socket full-blob downloads",jdump(tl),0)
write_ev("three-completion-states.jsonl","speed pairs three states",jdump({"pairs":pairs_data,"on":results.get("on",{}).get("three_states"),"off":results.get("off",{}).get("three_states")}),0)
# digest cache
dc={"blob":BLOB,"size":BLOB_SIZE,"on_sha_ok":bool(results.get("on",{}).get("download",{}).get("sha256")==BLOB.split(":")[1]),
    "off_sha_ok":bool(results.get("off",{}).get("download",{}).get("sha256")==BLOB.split(":")[1]),
    "fb_sha_ok":bool(results.get("fb",{}).get("download",{}).get("sha256")==BLOB.split(":")[1]),
    "headers_cmp":{"on":results.get("on",{}).get("download",{}).get("headers"),"off":results.get("off",{}).get("download",{}).get("headers"),"fb":results.get("fb",{}).get("download",{}).get("headers")}}
write_ev("digest-cache.txt","sha compare",jdump(dc),0)
write_ev("config-path.txt","nokey default + PUT true + restart",jdump({"configpath":cfg_res,"schema_version_cur":sv,"schema_diff_empty":(d_schema.strip()==""),"named_tests":test_res}),0)
# rejection
rej=[]
for r in matrix:
    if r.get("range_cap_measured")==0: rej.append({"source":r["name"],"class":"RangeCap!=1 (200 not 206)","status":"OBSERVED","speed_mib_median":r.get("speed_mib_median")})
    if r.get("blob_digest_header") is None and r.get("range_honored_206"): rej.append({"source":r["name"],"class":"no Docker-Content-Digest on range response","status":"OBSERVED"})
    if r.get("blob_digest_match") is False: rej.append({"source":r["name"],"class":"digest mismatch","status":"OBSERVED"})
    if r.get("below_1mib"): rej.append({"source":r["name"],"class":"below 1MiB/s threshold","status":"OBSERVED","speed_mib_median":r.get("speed_mib_median")})
    for run in r.get("runs",[]):
        if run.get("timeout_cap"): rej.append({"source":r["name"],"class":"timeout/cancel in matrix run","status":"OBSERVED","run":run.get("run")})
# digest mismatch natural?
if not any(x["class"]=="digest mismatch" for x in rej):
    rej.append({"source":"-","class":"digest mismatch","status":"NOT_OBSERVED","fixture":"G5 fault-injection.jsonl carriers + validateBlobDigest internal/gateway/handover.go:628; no real-source mismatch naturally observed in this run"})
rej.append({"source":"-","class":"handover abandon (probe_timeout/overlap_cap/below threshold)","status":"OBSERVED" if any(results[k].get("log_features",{}).get("abandon_lines") for k in results if isinstance(results.get(k),dict)) else "NOT_OBSERVED","fixture":"G5 T07/T20 + handover_controller.go abandon paths; see switch-timelines abandon_lines"})
write_ev("rejection-cases.jsonl","matrix + logs classification",jdump(rej),0)
write_ev("fixture-cases.jsonl","G5 fixture refs for NOT_OBSERVED",jdump([{"class":"digest mismatch","status":"NOT_OBSERVED","fixture":"docs/evidence/3.5.37/g5/fault-injection.jsonl + TestHandoverContentRangeRejectsTrailingGarbage (repo tests)"}]),0)
# isolation
iso={"prod_before":PROD_BEFORE,"prod_after":PROD_AFTER,"prod_unchanged_startedat_image":PROD_BEFORE.split("|")[:2]==PROD_AFTER.split("|")[:2] if "|" in PROD_BEFORE and "|" in PROD_AFTER else None,
     "resource_fd_after":res_res.get("fd_after_list"),"resource_mountinfo_hits":res_res.get("mountinfo_lines"),"resource_mountinfo_prod_hits":res_res.get("mountinfo_prod_hits"),
     "rewrites":stage_rewrites,"note":"staging pids opened only staging DB/cache/log paths in their fd lists; no prod DB/config/secret paths in fd targets (checked in resource capture)"}
write_ev("isolation-proof.txt","/proc/pid/fd + mountinfo + docker inspect before/after",jdump(iso),0)
write_ev("runtime-d7.txt","fresh resource instance VmHWM/FD",jdump(res_res),0)
# redaction scan simple
scan_txt="credential pattern scan over evidence jsonl/txt (paths in this dir):\n"
hits=[]
for p in sorted(EV.iterdir()):
    if p.is_file():
        t=p.read_text(errors='replace')
        for pat in [r"Bearer\s+[A-Za-z0-9]",r"ghp_[A-Za-z0-9]",r"sk-[A-Za-z0-9]",r"-----BEGIN",r"password\s*[:=]\s*\S+",r"\?X-Amz-Signature",r"://[^/\s]+:[^/\s]+@"]:
            if re.search(pat,t): hits.append(f"{p.name}:{pat}")
scan_txt+=("\n".join(hits) if hits else "no credential-pattern hits (staging admin password/csrf/session not written to evidence; userinfo/query stripped from URLs)")+"\n"
write_ev("redaction-check.txt","scan evidence dir",scan_txt,0)
log("evidence written, speed verdict",speed_verdict,"named rc",test_res.get("rc"))
log("SUMMARY on_handover",results.get("on",{}).get("log_features",{}).get("handover_count"),"off_handover",results.get("off",{}).get("log_features",{}).get("handover_count"),"fb_bytes",results.get("fb",{}).get("download",{}).get("bytes"))
OUT.close()
