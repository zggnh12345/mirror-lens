#!/usr/bin/env python3
# G7 3.5.37 empty-DB staging runner. No prod DB/config/key access.
import subprocess, os, sys, time, json, hashlib, re, shutil, socket, urllib.request, urllib.error
import http.client
from pathlib import Path

ROOT = Path("/opt/data/cache/scratch/g7-357")
BIN_CUR = ROOT/"bin/mirror-lens-cur"
BIN_FB = ROOT/"bin/mirror-lens-fb"
STAGE = ROOT/"staging"
EV = ROOT/"evidence"
EV.mkdir(parents=True, exist_ok=True)
LOGDIR = ROOT/"logs"; LOGDIR.mkdir(exist_ok=True)
SCRATCH_REPO = "/opt/data/cache/scratch/ml-3.5.36/repo"

def sha256(p):
    h=hashlib.sha256()
    with open(p,'rb') as f:
        for c in iter(lambda:f.read(1<<20),b''): h.update(c)
    return h.hexdigest()

def now_iso():
    return time.strftime("%Y-%m-%dT%H:%M:%S%z", time.localtime())

def redact_url(u):
    # remove userinfo/query/fragment; keep scheme+host+path
    try:
        from urllib.parse import urlparse, urlunparse
        p=urlparse(u)
        netloc=p.hostname or ""
        if p.port: netloc+=f":{p.port}"
        return urlunparse((p.scheme, netloc, p.path, "", "", ""))
    except Exception:
        return u.split('?')[0].split('#')[0]

def write_log(name, head_lines, body, rc):
    p = EV/name
    with open(p,'w',encoding='utf-8') as f:
        for l in head_lines: f.write(l.rstrip()+"\n")
        f.write(body if isinstance(body,str) else json.dumps(body,ensure_ascii=False,indent=1))
        if not str(body).endswith("\n"): f.write("\n")
        f.write(f"RC={rc}\n")
    return p

def head_commit():
    try:
        return subprocess.run(["git","-C",SCRATCH_REPO,"rev-parse","HEAD"],capture_output=True,text=True).stdout.strip()
    except Exception:
        return "unknown"

HEAD = head_commit()
print(f"HEAD={HEAD}", flush=True)

def prod_snapshot():
    try:
        out = subprocess.run(["docker","inspect","mirror-lens","--format","{{.State.StartedAt}}|{{.Config.Image}}|{{json .Mounts}}"],capture_output=True,text=True,timeout=15)
        return out.stdout.strip()
    except Exception as e:
        return f"inspect_failed:{e}"

def make_config(path, switch, port, data_dir, cache_dir, watch_mbps=None, floor=None, subset_protect=False):
    # probe fields required since 3.5.25; include minimal valid values
    lines=[]
    lines.append(f'addr: "127.0.0.1:{port}"')
    lines.append(f'data: "{data_dir}"')
    lines.append('no_seed: false')
    lines.append('cache:')
    lines.append(f'  dir: "{cache_dir}"')
    lines.append('  max_file_mb: 256')
    lines.append('  max_gb: 100')
    lines.append('  warn_at: 0.9')
    lines.append('  recover_at: 0.85')
    lines.append('  min_free_gb: 1')
    lines.append('registry:')
    lines.append('  enabled: true')
    lines.append('  docker_enabled: true')
    lines.append('  ghcr_enabled: true')
    lines.append('  upstream: "registry-1.docker.io"')
    lines.append('  max_file_mb: 4096')
    lines.append('parallel:')
    lines.append('  enabled: true')
    lines.append('  min_size_mb: 8')
    lines.append('  chunk_mb: 4')
    lines.append('  workers: 4')
    if watch_mbps is not None:
        lines.append(f'  watch_mbps: {watch_mbps}')
    lines.append(f'  seamless_switch: {str(switch).lower()}')
    if floor is not None:
        lines.append(f'  switch_floor_mib_per_sec: {floor}')
    lines.append('auth:')
    lines.append('  require_token: false')
    lines.append('backup:')
    lines.append('  enabled: false')
    lines.append('  keep: 1')
    lines.append('probe:')
    lines.append('  allow_private: false')
    lines.append('  interval_sec: 30')
    lines.append('  concurrency: 8')
    lines.append('  timeout_sec: 45')
    lines.append('  sample_mib: 4')
    lines.append('  host_probe_repos:')
    lines.append('    gcr.io: distroless/static:nonroot')
    lines.append('    registry.k8s.io: pause:3.9')
    lines.append('    "%.pkg.dev": google-samples/containers/gke/hello-app:1.0'.replace('%.','*.'))
    lines.append('    quay.io: prometheus/busybox:latest')
    lines.append('    mcr.microsoft.com: hello-world:latest')
    lines.append('    registry.gitlab.com: gitlab-org/cli:latest')
    lines.append('    public.ecr.aws: docker/library/alpine:latest')
    lines.append('    cgr.dev: chainguard/static:latest')
    lines.append('    lscr.io: linuxserver/traefik')
    lines.append('  host_probe_interval_sec: 21600')
    lines.append('  host_probe_scan_sec: 30')
    lines.append('logging:')
    lines.append('  level: info')
    lines.append('  format: text')
    Path(path).parent.mkdir(parents=True,exist_ok=True)
    Path(path).write_text("\n".join(lines)+"\n",encoding='utf-8')
    return Path(path).read_text(encoding='utf-8')

class Proc:
    def __init__(self, name, binary, cfg, port, datadir, logname):
        self.name=name; self.binary=str(binary); self.cfg=str(cfg); self.port=port; self.datadir=str(datadir)
        self.logpath=LOGDIR/logname
        self.logf=open(self.logpath,'wb')
        self.p=None; self.pid=None
    def start(self):
        self.p=subprocess.Popen([self.binary,"-config",self.cfg,"-addr",f"127.0.0.1:{self.port}","-data",self.datadir],
            stdout=self.logf, stderr=subprocess.STDOUT, cwd="/tmp")
        self.pid=self.p.pid
        # wait healthz up to 30s
        t0=time.time()
        while time.time()-t0<30:
            if self.p.poll() is not None:
                break
            try:
                c=http.client.HTTPConnection("127.0.0.1",self.port,timeout=2)
                c.request("GET","/healthz"); r=c.getresponse(); r.read(); c.close()
                if r.status==200:
                    return True
            except Exception:
                pass
            time.sleep(0.5)
        return False
    def stop(self):
        if self.p and self.p.poll() is None:
            try: self.p.terminate()
            except Exception: pass
            try: self.p.wait(timeout=10)
            except Exception:
                try: self.p.kill()
                except Exception: pass
        try: self.logf.close()
        except Exception: pass
    def logtext(self):
        try: self.logf.flush()
        except Exception: pass
        try: return self.logpath.read_text(encoding='utf-8',errors='replace')
        except Exception: return ""

def http_req(port, method, path, body=None, headers=None, timeout=10):
    c=http.client.HTTPConnection("127.0.0.1",port,timeout=timeout)
    h=dict(headers or {})
    data=None
    if body is not None:
        data=json.dumps(body).encode() if isinstance(body,(dict,list)) else body
        h.setdefault("Content-Type","application/json")
    c.request(method,path,body=data,headers=h)
    r=c.getresponse()
    b=r.read() if method!="HEAD" else b""
    hd={k:v for k,v in r.getheaders()}
    status=r.status
    c.close()
    return status, hd, b

def login_and_csrf(port, user="admin", pw_gen=None):
    # Fresh empty DB: EnsureAdmin sets admin/admin + must_change=1 => needSetup true => /api/setup
    # Try setup first if needed; caller provides staging password (not logged)
    # /api/me is accessible during needSetup
    try:
        st,hd,b=http_req(port,"GET","/api/me",timeout=5)
        me=json.loads(b.decode(errors='replace')) if b else {}
    except Exception as e:
        me={"error":str(e)}
    if me.get("must_change"):
        # setup with generated password passed in (kept in memory only)
        pw=pw_gen
        st,hd,b=http_req(port,"POST","/api/setup",body={"user":user,"pass":pw},timeout=10)
        # setup returns session cookie via Set-Cookie; capture
        cookie=hd.get("Set-Cookie","")
        # extract first cookie pair
        sess=cookie.split(";")[0] if cookie else ""
        return {"me_before":me,"setup_status":st,"session_cookie_present":bool(sess),"cookie":sess,"user":user}
    else:
        # login with given pw
        st,hd,b=http_req(port,"POST","/api/login",body={"user":user,"pass":pw_gen},timeout=10)
        cookie=hd.get("Set-Cookie","")
        sess=cookie.split(";")[0] if cookie else ""
        return {"me_before":me,"login_status":st,"session_cookie_present":bool(sess),"cookie":sess,"user":user}

def get_csrf(port, cookie):
    st,hd,b=http_req(port,"GET","/api/me",headers={"Cookie":cookie},timeout=5)
    try: j=json.loads(b.decode())
    except Exception: j={}
    return j.get("csrf",""), st, j

def vmhwm(pid):
    try:
        for line in Path(f"/proc/{pid}/status").read_text().splitlines():
            if line.startswith("VmHWM:"):
                return int(line.split()[1])  # kB
    except Exception:
        return None
    return None

def fdcount(pid):
    try: return len(list(Path(f"/proc/{pid}/fd").iterdir()))
    except Exception: return None

def fd_targets(pid):
    out=[]
    try:
        for p in sorted(Path(f"/proc/{pid}/fd").iterdir(), key=lambda x: x.name):
            try: out.append(f"{p.name} -> {os.readlink(p)}")
            except Exception as e: out.append(f"{p.name} -> ?")
    except Exception as e:
        out.append(f"err {e}")
    return out

def free_port():
    s=socket.socket(); s.bind(("127.0.0.1",0)); p=s.getsockname()[1]; s.close(); return p

# ---------- staging build evidence ----------
prod_before = prod_snapshot()
print(f"prod_before={prod_before[:200]}", flush=True)

staging_info=[]
def setup_instance(name, switch, binary, watch_mbps=None, floor=None):
    base = STAGE/name
    if base.exists(): shutil.rmtree(base)
    (base/"data").mkdir(parents=True)
    (base/"data"/"cache").mkdir(parents=True)
    (base/"data"/"recovery").mkdir(parents=True)
    (base/"cache").mkdir(parents=True)
    (base/"log").mkdir(parents=True)
    os.chmod(base,0o700)
    port=free_port()
    cfg=base/"config.yaml"
    content=make_config(cfg, switch, port, str(base/"data"), str(base/"data"/"cache"), watch_mbps=watch_mbps, floor=floor)
    # redacted diff: show rewritten paths only
    staging_info.append({"name":name,"port":port,"data":str(base/"data"),"cache":str(base/"data"/"cache"),"config":str(cfg),"switch":switch,"binary":str(binary),"binary_sha256":sha256(binary),"binary_version":subprocess.run([str(binary),"--version"],capture_output=True,text=True).stdout.strip()})
    return str(base), cfg, port, base

# Build evidence file
build_lines=[f"HEAD={HEAD}"]
build_lines.append(f"argv: CGO_ENABLED=0 go build -trimpath -ldflags -s_w (+fb25614 worktree)")
build_lines.append(f"cur_sha256={sha256(BIN_CUR)} size={BIN_CUR.stat().st_size}")
build_lines.append(f"fb_sha256={sha256(BIN_FB)} size={BIN_FB.stat().st_size}")
build_lines.append(f"cur_version={subprocess.run([str(BIN_CUR),'--version'],capture_output=True,text=True).stdout.strip()}")
build_lines.append(f"fb_version={subprocess.run([str(BIN_FB),'--version'],capture_output=True,text=True).stdout.strip()}")
try:
    re_out=subprocess.run(["readelf","-d",str(BIN_CUR)],capture_output=True,text=True).stdout.strip()
    build_lines.append(f"readelf_cur={re_out}")
except Exception as e: build_lines.append(f"readelf_err={e}")
build_lines.append(json.dumps(staging_info,ensure_ascii=False))
write_log("staging-build.txt", build_lines, "", 0)
# will rewrite later with final info; keep placeholder

print("setup done placeholder", flush=True)
