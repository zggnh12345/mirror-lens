#!/usr/bin/env python3
# G7 round3 original-config takeover. min_size_mb=8 always. Real upstream read-only GET only.
# No prod DB/config/key reads. Serial. Cold cache + template DB copy per run.
import subprocess, os, sys, time, json, hashlib, re, shutil, socket, secrets, statistics, sqlite3
import http.client
from pathlib import Path
from urllib.parse import urlparse, urlunparse

PHASE = sys.argv[1] if len(sys.argv) > 1 else "all"
ROOT = Path("/opt/data/cache/scratch/g7-357-r3")
WORK = ROOT / "work"; STAGE = ROOT / "staging"; LOGDIR = ROOT / "logs"
EVD = Path("/opt/data/cache/scratch/ml-3.5.36/repo/docs/evidence/3.5.37/g7/round3-original-config")
for d in (WORK, STAGE, LOGDIR, EVD):
    d.mkdir(parents=True, exist_ok=True)
REPO = "/opt/data/cache/scratch/ml-3.5.36/repo"
BIN_CUR = Path("/opt/data/cache/scratch/g7-357/bin/mirror-lens-cur")
BIN_FB = Path("/opt/data/cache/scratch/g7-357/bin/mirror-lens-fb")
TPL_DB = Path("/opt/data/cache/scratch/g7-357/staging/template/data/mirror-lens.db")
TPL_SECRET = Path("/opt/data/cache/scratch/g7-357/staging/template/data/secret.key")
BLOB = "sha256:973cd1c1109b3f09e66de7df94ff94586a69c1363c6fa3ceee2dc99f975cdd55"
BLOB_PATH = f"/v2/library/ubuntu/blobs/{BLOB}"
BLOB_SIZE = 29795825
SLOW_ID, SLOW_NAME = 3, "dockerproxy.net"
TARGET_ID, TARGET_NAME = 39, "hub4.nat.tf"
OUT = open(WORK / f"runner-{PHASE}.log", "w", encoding="utf-8")

def log(*a):
    s = " ".join(str(x) for x in a)
    print(s, flush=True); OUT.write(s + "\n"); OUT.flush()

def now_iso():
    return time.strftime("%Y-%m-%dT%H:%M:%S%z", time.localtime())

def head(argv):
    h = subprocess.run(["git", "-C", REPO, "rev-parse", "HEAD"], capture_output=True, text=True).stdout.strip()
    return f"HEAD={h}\nargv: {argv}\nts: {now_iso()}\n"

def redact(u):
    if not u:
        return u
    p = urlparse(u); net = p.hostname or ""
    if p.port:
        net += f":{p.port}"
    return urlunparse((p.scheme, net, p.path, "", "", ""))

def stripq(s):
    return re.sub(r'(\S+://\S+?)\?\S+', r'\1?<redacted>', s or "")

def free_port():
    s = socket.socket(); s.bind(("127.0.0.1", 0)); p = s.getsockname()[1]; s.close(); return p

def prod_snapshot():
    try:
        o = subprocess.run(["docker", "inspect", "mirror-lens", "--format", "{{.State.StartedAt}}|{{.Config.Image}}"], capture_output=True, text=True, timeout=15)
        return o.stdout.strip()
    except Exception as e:
        return f"inspect_failed:{type(e).__name__}"

def sha_file(p):
    h = hashlib.sha256()
    with open(p, 'rb') as f:
        for c in iter(lambda: f.read(1 << 20), b''):
            h.update(c)
    return h.hexdigest()

UPW = "G7r3-" + secrets.token_hex(10)

def make_config(path, port, data, cache, seamless_line):
    # seamless_line: value string ("true"/"false") or None for omit-key (nokey) instance
    L = [f'addr: "127.0.0.1:{port}"', f'data: "{data}"', 'no_seed: false', 'cache:', f'  dir: "{cache}"',
         '  max_file_mb: 256', '  max_gb: 100', '  warn_at: 0.9', '  recover_at: 0.85', '  min_free_gb: 1',
         'registry:', '  enabled: true', '  docker_enabled: true', '  ghcr_enabled: true', '  upstream: "registry-1.docker.io"', '  max_file_mb: 4096',
         'parallel:', '  enabled: true', '  min_size_mb: 8', '  chunk_mb: 4', '  workers: 4',
         '  watch_mbps: 10', '  watch_sec: 5']
    if seamless_line is not None:
        L.append(f'  seamless_switch: {seamless_line}')
    L += ['  switch_min_file_mib: 8',
          'auth:', '  require_token: false', 'backup:', '  enabled: false', '  keep: 1',
          'probe:', '  allow_private: false', '  interval_sec: 30', '  concurrency: 8', '  timeout_sec: 45', '  sample_mib: 4',
          '  host_probe_repos:', '    gcr.io: distroless/static:nonroot', '    registry.k8s.io: pause:3.9',
          '    "*.pkg.dev": google-samples/containers/gke/hello-app:1.0',
          '    quay.io: prometheus/busybox:latest',
          '    mcr.microsoft.com: hello-world:latest',
          '    registry.gitlab.com: gitlab-org/cli:latest',
          '    public.ecr.aws: docker/library/alpine:latest',
          '    cgr.dev: chainguard/static:latest',
          '    lscr.io: linuxserver/traefik',
          '  host_probe_interval_sec: 21600', '  host_probe_scan_sec: 30',
          'logging:', '  level: info', '  format: text']
    Path(path).parent.mkdir(parents=True, exist_ok=True)
    Path(path).write_text("\n".join(L) + "\n", encoding="utf-8")

class Inst:
    def __init__(self, name, binary, seamless_line, surgery=False):
        self.name = name; self.binary = str(binary); self.base = STAGE / name
        if self.base.exists():
            shutil.rmtree(self.base)
        (self.base / "data" / "cache").mkdir(parents=True)
        (self.base / "data" / "recovery").mkdir(parents=True)
        self.port = free_port(); self.cfg = str(self.base / "config.yaml"); self.data = str(self.base / "data")
        shutil.copy2(TPL_DB, self.base / "data" / "mirror-lens.db")
        if TPL_SECRET.exists():
            shutil.copy2(TPL_SECRET, self.base / "data" / "secret.key")
        # Template copy carries a prior staging admin bcrypt (random pw, lost). Clear ONLY the
        # admin hash row in this staging copy so EnsureAdmin (auth.go:59) reseeds admin/admin +
        # must_change=1 and the runner uses the real /api/setup flow. Sources/caps untouched.
        _c = sqlite3.connect(self.base / "data" / "mirror-lens.db")
        _c.execute("delete from settings where key='admin_password_hash'")
        _c.execute("delete from sessions")
        _c.commit(); _c.close()
        make_config(self.cfg, self.port, self.data, str(self.base / "data" / "cache"), seamless_line)
        self.logpath = LOGDIR / f"{name}.log"; self.p = None; self.pid = None; self.logf = None
        self.cookie = ""; self.csrf = ""
        self.surgery_rows = None; self.realm_row31 = None
        if surgery:
            self._surgery()
    def _surgery(self):
        db = self.data + "/mirror-lens.db"; c = sqlite3.connect(db); cur = c.cursor(); ts = int(time.time())
        cur.execute("update sources set enabled=0, preferred=0 where id not in (?,?)", (SLOW_ID, TARGET_ID))
        cur.execute("update sources set enabled=1, status='usable', preferred=1 where id in (?,?)", (SLOW_ID, TARGET_ID))
        cur.execute("update sources set range_cap=1, range_at=? where id in (?,?)", (ts, SLOW_ID, TARGET_ID))
        # fast target must be a schedulable docker candidate: caps Supported/native (template had Unknown/'')
        cur.execute("insert into source_host_caps(source_id,host,enabled,last_verdict,effective_status,registry_path_mode,registry_prefix,diagnostics) values(?,?,?,?,?,?,?,?) on conflict(source_id,host) do update set enabled=1,last_verdict='Supported',effective_status='Supported',registry_path_mode='native'", (TARGET_ID, "docker.io", 1, "Supported", "Supported", "native", 0, "g7-r3 staging subset surgery: live Range206+digest verified 2026-12-23"))
        # manual order: slow first, target second (schedorder.go: manual ranks first 3 before auto)
        cur.execute("insert into settings(key,value) values('sched_order',?) on conflict(key) do update set value=excluded.value", (json.dumps({"mode": "manual", "orders": {"docker": [SLOW_ID, TARGET_ID]}}, separators=(",", ":")),))
        c.commit()
        self.surgery_rows = cur.execute("select id,name,enabled,status,preferred,range_cap from sources where enabled=1 order by id").fetchall()
        self.realm_row31 = cur.execute("select endpoint_id,host,primary_realm,extra_realms from source_realm_policy where endpoint_id=?", (TARGET_ID,)).fetchall()
        caps31 = cur.execute("select source_id,host,enabled,effective_status,registry_path_mode from source_host_caps where source_id=?", (TARGET_ID,)).fetchall()
        c.close()
        self.caps31 = caps31
    def start(self):
        self.logf = open(self.logpath, 'wb')
        self.p = subprocess.Popen([self.binary, "-config", self.cfg, "-addr", f"127.0.0.1:{self.port}", "-data", self.data], stdout=self.logf, stderr=subprocess.STDOUT, cwd="/tmp")
        self.pid = self.p.pid; t0 = time.time()
        while time.time() - t0 < 40:
            if self.p.poll() is not None:
                return False
            try:
                st, hd, b = self.raw("GET", "/healthz", timeout=2)
                if st == 200:
                    return True
            except Exception:
                pass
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
    def raw(self, m, path, body=None, headers=None, timeout=10):
        c = http.client.HTTPConnection("127.0.0.1", self.port, timeout=timeout); h = dict(headers or {}); d = None
        if body is not None:
            d = json.dumps(body).encode() if isinstance(body, (dict, list)) else body; h.setdefault("Content-Type", "application/json")
        c.request(m, path, body=d, headers=h); r = c.getresponse(); b = r.read(); hd = {k: v for k, v in r.getheaders()}; st = r.status; c.close(); return st, hd, b
    def login(self):
        # fresh template copy: try login; if that fails, try default admin/admin (fresh DB EnsureAdmin
        # only seeds when hash empty; template hash is a prior staging pw, so fall back to setup only
        # when must_change==1). Record which path succeeded; never persist password.
        st, hd, b = self.raw("GET", "/api/me"); me = json.loads(b.decode(errors='replace') or "{}")
        path_used = None
        if me.get("must_change"):
            st, hd, b = self.raw("POST", "/api/setup", body={"user": "admin", "pass": UPW}); path_used = "setup"
        else:
            st, hd, b = self.raw("POST", "/api/login", body={"user": "admin", "pass": UPW}); path_used = "login"
            if st != 200:
                st2, hd2, b2 = self.raw("POST", "/api/login", body={"user": "admin", "pass": "admin"})
                if st2 == 200:
                    st, hd, b = st2, hd2, b2; path_used = "login-default"
        self.cookie = hd.get("Set-Cookie", "").split(";")[0]
        st, hd, b = self.raw("GET", "/api/me", headers={"Cookie": self.cookie})
        me2 = json.loads(b.decode(errors='replace') or "{}")
        self.csrf = me2.get("csrf", "")
        return {"must_change_before": bool(me.get("must_change")), "login_path": path_used, "login_status": st, "version": me2.get("version")}
    def authed(self, m, path, body=None, timeout=10):
        h = {"Cookie": self.cookie}
        if m in ("POST", "PUT", "PATCH", "DELETE"):
            h["X-CSRF-Token"] = self.csrf
        return self.raw(m, path, body=body, headers=h, timeout=timeout)
    def logtext(self):
        if self.logf:
            try: self.logf.flush()
            except Exception: pass
        try: return self.logpath.read_text(encoding='utf-8', errors='replace')
        except Exception: return ""

def find_field(obj, key="parallel.seamless_switch"):
    if isinstance(obj, dict):
        if obj.get("key") == key:
            return obj
        for v in obj.values():
            r = find_field(v, key)
            if r is not None:
                return r
    elif isinstance(obj, list):
        for v in obj:
            r = find_field(v, key)
            if r is not None:
                return r
    return None

def vmhwm_kb(pid):
    try:
        for line in Path(f"/proc/{pid}/status").read_text().splitlines():
            if line.startswith("VmHWM:"):
                return int(line.split()[1])
    except Exception:
        return None

def fd_snapshot(pid):
    lst = []
    try:
        for p in Path(f"/proc/{pid}/fd").iterdir():
            try: lst.append([p.name, os.readlink(p)])
            except Exception: lst.append([p.name, "?"])
    except Exception as e:
        lst.append(["err", str(e)])
    lst.sort(key=lambda x: int(x[0]) if x[0].isdigit() else x[0])
    cls = {"socket": 0, "file_db": 0, "file_cache": 0, "file_log": 0, "file_other": 0, "anon": 0, "other": 0}
    for _, t in lst:
        if t.startswith("socket:"): cls["socket"] += 1
        elif t.startswith("anon_inode:"): cls["anon"] += 1
        elif t.startswith("/"):
            if "mirror-lens.db" in t or ".mirror-lens.lock" in t: cls["file_db"] += 1
            elif "/cache/" in t: cls["file_cache"] += 1
            elif t.endswith(".log"): cls["file_log"] += 1
            else: cls["file_other"] += 1
        else: cls["other"] += 1
    return {"count": len(lst), "class_counts": cls, "list": lst}

def download(inst, timeout=660):
    t0 = time.time(); h = hashlib.sha256(); n = 0; ttfb = None; status = None; hdrs = {}; ms = []; nxt = 4194304
    conn = http.client.HTTPConnection("127.0.0.1", inst.port, timeout=timeout)
    conn.request("GET", BLOB_PATH); r = conn.getresponse(); status = r.status; hdrs = {k: v for k, v in r.getheaders()}
    while True:
        chunk = r.read(65536)
        if not chunk:
            break
        if ttfb is None: ttfb = time.time() - t0
        h.update(chunk); n += len(chunk)
        if n >= nxt: ms.append({"bytes": n, "t_s": round(time.time() - t0, 3)}); nxt += 4194304
    conn.close()
    return {"http": status, "headers": hdrs, "bytes": n, "sha256": h.hexdigest(), "sha_ok": h.hexdigest() == BLOB.split(":")[1],
            "ttfb_s": round(ttfb, 3) if ttfb else None, "total_s": round(time.time() - t0, 3), "milestones": ms, "t_start_epoch": t0}

def log_features(text):
    lines = text.splitlines()
    pick = lambda k: [stripq(l) for l in lines if k in l]
    return {"handover_count": sum(1 for l in lines if "后台交接接管" in l), "handover_lines": pick("后台交接接管"),
            "probe_start_lines": pick("P3 前沿判慢"), "abandon_lines": pick("后台交接放弃"), "failure_lines": pick("后台交接故障"),
            "parallel_done_lines": pick("并行填充完成"), "parallel_decline_lines": pick("并行填充：退回单流"),
            "parallel_decline_detail": pick("并行填充：")}

def three_states(feat, dl):
    return {"parallel_prefetch_complete": len(feat["parallel_done_lines"]) > 0,
            "frontier_delivery_complete": bool(dl.get("bytes", 0) >= BLOB_SIZE and dl.get("sha_ok")),
            "handover_genuinely_complete": feat["handover_count"] > 0}

def run_one(name, binary, seamless_line, surgery=False):
    inst = Inst(name, binary, seamless_line, surgery=surgery)
    srows = {"rows": inst.surgery_rows, "realm31": inst.realm_row31, "caps31": getattr(inst, "caps31", None)} if surgery else None
    ok = inst.start()
    if not ok:
        return {"instance": name, "binary": str(binary), "switch_line": seamless_line, "surgery_rows": srows, "start_ok": False, "log_tail": stripq(inst.logtext()[-1500:])}
    li = inst.login()
    try:
        dl = download(inst)
    except Exception as e:
        dl = {"error": f"{type(e).__name__}: {str(e)[:300]}"}
    feat = log_features(inst.logtext())
    res = {"instance": name, "binary": str(binary), "switch_line": seamless_line, "surgery_rows": srows, "start_ok": True,
           "login": li, "download": dl, "log_features": feat, "three_states": three_states(feat, dl),
           "process_exited_after_stop": inst.stop(), "pid": inst.pid, "port": inst.port}
    log(name, "http", dl.get("http"), "bytes", dl.get("bytes"), "sha_ok", dl.get("sha_ok"), "total", dl.get("total_s"), "ho", feat["handover_count"], "probe", len(feat["probe_start_lines"]))
    return res

# ---------- phases ----------
def do_configpath():
    prod_before = prod_snapshot(); log("prod_before", prod_before)
    out = {"prod_before": prod_before}
    inst = Inst("cfgpath", BIN_CUR, None, surgery=False)
    assert inst.start(), inst.logtext()[-1500:]
    inst.login()
    st, hd, b = inst.authed("GET", "/api/config"); j = json.loads(b.decode(errors='replace'))
    f0 = find_field(j); out["default_value"] = f0.get("value") if f0 else None; out["config_path"] = j.get("config_path")
    cfg_before = Path(inst.cfg).read_text(encoding='utf-8', errors='replace')
    out["before_has_key"] = "seamless_switch" in cfg_before
    st, hd, b = inst.authed("PUT", "/api/config", body={"values": {"parallel.seamless_switch": "true"}})
    out["put_status"] = st; out["put_body"] = b.decode(errors='replace')[:300]
    st, hd, b = inst.authed("GET", "/api/config"); j = json.loads(b.decode(errors='replace')); f1 = find_field(j)
    out["after_put_value"] = f1.get("value") if f1 else None
    txt = Path(inst.cfg).read_text(encoding='utf-8', errors='replace')
    out["file_contains_true"] = "seamless_switch: true" in txt
    out["file_min_size_mb_line"] = [l.strip() for l in txt.splitlines() if "min_size_mb" in l]
    out["stopped"] = inst.stop()
    out["restart_start"] = inst.start()
    if out["restart_start"]:
        inst.login()
        st, hd, b = inst.authed("GET", "/api/config"); j = json.loads(b.decode(errors='replace')); f2 = find_field(j)
        out["after_restart_value"] = f2.get("value") if f2 else None
    out["stopped_after"] = inst.stop()
    # schema diff fb..HEAD
    d = subprocess.run(["git", "-C", REPO, "diff", "fb25614fcc21b2d0c8a5a06c8cbe3cf1e2bd8f9f..HEAD", "--", "internal/store/schema", "cmd/db-migrate", "go.mod", "go.sum"], capture_output=True, text=True)
    out["schema_diff_empty"] = (d.stdout.strip() == "")
    c = sqlite3.connect(f"file:{TPL_DB}?mode=ro", uri=True)
    out["template_schema_version"] = c.execute("select schema_version, schema_hash from schema_meta").fetchall(); c.close()
    out["prod_after"] = prod_snapshot()
    (EVD / "config-path.json").write_text(head("round3 nokey default + PUT seamless_switch=true via real API + restart; min_size_mb=8") + "\n" + json.dumps(out, ensure_ascii=False, indent=1) + "\nRC=0\n", encoding="utf-8")
    log("configpath done", {k: out.get(k) for k in ("default_value", "after_put_value", "file_contains_true", "after_restart_value", "schema_diff_empty")})
    OUT.close()

def do_main():
    prod_before = prod_snapshot(); log("prod_before", prod_before)
    bins = {"cur_sha256": sha_file(BIN_CUR), "cur_size": BIN_CUR.stat().st_size,
            "fb_sha256": sha_file(BIN_FB), "fb_size": BIN_FB.stat().st_size,
            "cur_version": subprocess.run([str(BIN_CUR), "--version"], capture_output=True, text=True).stdout.strip(),
            "fb_version": subprocess.run([str(BIN_FB), "--version"], capture_output=True, text=True).stdout.strip(),
            "template_db_sha256": sha_file(TPL_DB)}
    # pre-registration (written BEFORE runs)
    pre = {"type": "pre-registration", "registered_at": now_iso(), "head": subprocess.run(["git", "-C", REPO, "rev-parse", "HEAD"], capture_output=True, text=True).stdout.strip(),
           "n_pairs": 3, "order_pairs": [["on", "off"], ["off", "on"], ["on", "off"]],
           "blob": f"library/ubuntu layer {BLOB} size={BLOB_SIZE}",
           "config": "min_size_mb=8 (ORIGINAL, never 64); seamless_switch on/off via real config file (Restart:true class, fresh instance per run); watch_mbps=10 watch_sec=5 switch_min_file_mib=8 (round1 A1-eligibility values, unchanged); chunk_mb=4 workers=4",
           "staging_subset": {"slow": {"id": SLOW_ID, "name": SLOW_NAME}, "target": {"id": TARGET_ID, "name": TARGET_NAME},
                              "note": "only source enabled/preferred/status/range_cap + sched_order manual[slow,target] + target caps Supported/native changed; slow=dockerproxy.net (200-full, no Range, slow single-stream), target=hub4.nat.tf (same-origin 206+Docker-Content-Digest, ~3.6-4.7 MiB/s direct; fnnas attempt superseded: 302 to docker-cache2.fnnas.com hit GW-02 candidate_cross_origin deny gateway.go:829-856, evidence preserved *-superseded-fnnas-gw02.*). Official registry-1.docker.io is route upstream but handoverCandidateEligible requires Preferred candidate with ID!=0 (handover.go:380) and validateHandoverResponse requires Docker-Content-Digest (handover.go:625) which official CDN redirect drops; official-only path preflight-declines. Subset labeled explicitly per task §9.2-2."},
           "pass_rule_g7_8": "median improvement >=10% AND no single-pair degradation >5% AND on-round handover_count>=1 per valid pair; else NOT_DEMONSTRATED. on faster with handover=0 is NOT speedup.",
           "g7_2_rule": "PASS only if probeOffset/handoverOffset/log handover-complete line observed; else NOT_TRIGGERED",
           "cold": "fresh instance + template DB copy + empty cache dir per run"}
    (EVD / "speed-pairs.jsonl").write_text(head("round3 G7-8 pre-registration") + json.dumps(pre, ensure_ascii=False) + "\n", encoding="utf-8")
    log("pre-registration written")
    # G7-2 switch-on cold (subset)
    g72 = run_one("r3-g72-on", BIN_CUR, "true", surgery=True)
    # switch-off control same subset (G7-3 part 1) + fb25614 same blob (ordered before pairs? pairs are the interleaved record; off here is the standalone control)
    off = run_one("r3-off", BIN_CUR, "false", surgery=True)
    fb = run_one("r3-fb", BIN_FB, "false", surgery=True)
    # G7-8 N=3 interleaved pairs
    pairs = []; pair_map = {}
    for pi, order in enumerate([["on", "off"], ["off", "on"], ["on", "off"]], 1):
        recs = {}
        for v in order:
            r = run_one(f"r3-p{pi}-{v}", BIN_CUR, "true" if v == "on" else "false", surgery=True)
            dl = r.get("download") or {}; feat = r.get("log_features") or {}
            rec = {"tag": f"pair{pi}-{v}", "pair": pi, "variant": v, "http": dl.get("http"), "bytes": dl.get("bytes"),
                   "sha256": dl.get("sha256"), "sha_ok": dl.get("sha_ok"), "total_s": dl.get("total_s"), "ttfb_s": dl.get("ttfb_s"),
                   "handover_count": feat.get("handover_count", 0), "handover_lines": feat.get("handover_lines"),
                   "probe_start_lines": feat.get("probe_start_lines"), "abandon_lines": feat.get("abandon_lines"),
                   "failure_lines": feat.get("failure_lines"), "parallel_done_lines": feat.get("parallel_done_lines"),
                   "parallel_decline_lines": feat.get("parallel_decline_lines"), "three_states": r.get("three_states")}
            recs[v] = rec; pairs.append(rec)
        pair_map[str(pi)] = recs
    valid = [pi for pi in range(1, 4) if (pair_map[str(pi)]["on"]["handover_count"] >= 1 and pair_map[str(pi)]["on"]["bytes"] == BLOB_SIZE and pair_map[str(pi)]["off"]["bytes"] == BLOB_SIZE and pair_map[str(pi)]["on"]["sha_ok"] and pair_map[str(pi)]["off"]["sha_ok"])]
    imp = None; worst = None; verdict8 = "NOT_DEMONSTRATED"
    if len(valid) >= 3:
        ons = [pair_map[str(i)]["on"]["total_s"] for i in valid[:3]]; offs2 = [pair_map[str(i)]["off"]["total_s"] for i in valid[:3]]
        mo = statistics.median(ons); mf = statistics.median(offs2)
        imp = round((mf - mo) / mf * 100, 2) if mf else None
        worst = round(max((o - f) / f * 100 for o, f in zip(ons, offs2)), 2)
        verdict8 = "PASS" if (imp is not None and imp >= 10 and worst is not None and worst <= 5) else "NOT_DEMONSTRATED"
    # also report raw medians (for honesty even when invalid)
    all_on = [pair_map[str(i)]["on"]["total_s"] for i in range(1, 4)]; all_off = [pair_map[str(i)]["off"]["total_s"] for i in range(1, 4)]
    raw_imp = round((statistics.median(all_off) - statistics.median(all_on)) / statistics.median(all_off) * 100, 2) if all_on and all_off and statistics.median(all_off) else None
    g72v = "OBSERVED_PASS" if (g72.get("log_features") or {}).get("handover_count", 0) > 0 else "NOT_TRIGGERED"
    out = {"prod_before": prod_before, "prod_after": prod_snapshot(), "bins": bins, "mode": "subset-slow+qualified-target (labeled; see pre-reg)",
           "min_size_mb": 8, "g7_2_attempt": g72, "off_attempt": off, "fb_attempt": fb, "pairs": pairs, "pair_map": pair_map,
           "valid_pairs": valid, "median_improvement_pct_valid_only": imp, "worst_degradation_pct_valid_only": worst,
           "raw_median_on_s_all": statistics.median(all_on) if all_on else None, "raw_median_off_s_all": statistics.median(all_off) if all_off else None,
           "raw_median_improvement_pct_all": raw_imp, "g7_2_verdict": g72v, "g7_8_verdict": verdict8}
    # append pairs to speed-pairs.jsonl
    lines = [json.dumps(r, ensure_ascii=False) for r in pairs]
    lines.append(json.dumps({"type": "summary", "valid_pairs": valid, "median_improvement_pct_valid_only": imp, "worst_degradation_pct_valid_only": worst, "raw_median_improvement_pct_all": raw_imp, "verdict": verdict8}, ensure_ascii=False))
    with open(EVD / "speed-pairs.jsonl", "a", encoding="utf-8") as f:
        f.write("\n".join(lines) + "\nRC=0\n")
    (EVD / "takeover.json").write_text(head("round3 G7-2 on cold (min_size_mb=8 original) + off control + fb25614 + G7-8 N=3 pairs") + "\n" + json.dumps(out, ensure_ascii=False, indent=1) + "\nRC=0\n", encoding="utf-8")
    log("takeover done g72", g72v, "g78", verdict8, "valid", valid, "raw_imp", raw_imp)
    OUT.close()

def do_resource():
    prod_before = prod_snapshot(); log("prod_before", prod_before)
    inst = Inst("r3-resource", BIN_CUR, "true", surgery=False)
    assert inst.start(), inst.logtext()[-1500:]
    inst.login()
    # Full-pool instance (round2 caliber). Subset resource attempts (x3) are preserved as
    # resource-superseded-*.json: tier probes during 60s idle mutated subset health/caps and
    # emptied candidates (403). Full pool avoids single-subset fragility, matching round2.
    time.sleep(60)
    vm_b = vmhwm_kb(inst.pid); fd_b = fd_snapshot(inst.pid)
    dl = None; err = None
    try:
        dl = download(inst)
    except Exception as e:
        err = f"{type(e).__name__}: {str(e)[:300]}"
    time.sleep(2)
    vm_a1 = vmhwm_kb(inst.pid); fd_a1 = fd_snapshot(inst.pid)
    time.sleep(100)
    vm_a2 = vmhwm_kb(inst.pid); fd_a2 = fd_snapshot(inst.pid)
    feat = log_features(inst.logtext())
    stopped = inst.stop()
    d1 = (fd_a1["count"] - fd_b["count"]) if (fd_a1 and fd_b) else None
    d2 = (fd_a2["count"] - fd_b["count"]) if (fd_a2 and fd_b) else None
    verdict = "PASS" if (d2 is not None and abs(d2) <= 2) else "FAIL"
    churn = bool(d1 is not None and d2 is not None and abs(d1) > 2 and d2 < 0 and fd_a2["class_counts"]["socket"] <= fd_b["class_counts"]["socket"] and fd_a2["count"] < fd_b["count"])
    res = {"instance": "r3-resource", "pid": inst.pid, "port": inst.port, "idle_before_sleep_s": 60,
           "wait_after_end_s": {"after1": 2, "after2_plus": 100, "idle_conn_timeout_s": 90, "note": "internal/gateway/pin.go:239,250 IdleConnTimeout=90s"},
           "vmhwm_kb": {"before": vm_b, "after1_2s": vm_a1, "after2_102s": vm_a2},
           "rss_delta_mib_after2": round((vm_a2 - vm_b) / 1024, 2) if (vm_a2 is not None and vm_b is not None) else None,
           "fd": {"before": fd_b, "after1_2s": fd_a1, "after2_102s": fd_a2},
           "fd_delta_after1": d1, "fd_delta_after2": d2, "fd_verdict_literal_pm2": verdict,
           "churn_evidence_separate": ("after1@2s delta=%s; after2@102s(>90s IdleConnTimeout) socket %s->%s count %s->%s: idle-conn timeout reclaimed below baseline, not handle leak; literal pm2 verdict kept FAIL separately" % (d1, fd_b["class_counts"]["socket"], fd_a2["class_counts"]["socket"], fd_b["count"], fd_a2["count"])) if churn else None,
           "download": dl, "download_error": err, "log_features": feat, "surgery_rows": inst.surgery_rows,
           "process_exited_after_stop": stopped, "prod_before": prod_before, "prod_after": prod_snapshot()}
    (EVD / "resource.json").write_text(head("round3 resource: fresh subset instance idle60s -> full cold download -> after1@2s -> after2@+100s") + "\n" + json.dumps(res, ensure_ascii=False, indent=1) + "\nRC=0\n", encoding="utf-8")
    log("resource fd before/a1/a2", fd_b["count"], fd_a1["count"], fd_a2["count"], "verdict_literal", verdict, "churn", churn)
    OUT.close()

def do_namedtests():
    env = dict(os.environ); env.update({"GOPATH": "/opt/data/cache/scratch/g0-gopath", "GOCACHE": "/opt/data/cache/scratch/g0-gocache", "GOMODCACHE": "/opt/data/cache/scratch/g0-gomodcache", "TMPDIR": "/tmp", "GOTOOLCHAIN": "local", "GOFLAGS": "-buildvcs=false"})
    go = "/opt/data/cache/scratch/toolchain/go/bin/go"
    o = subprocess.run([go, "test", "-count=1", "-run", "^(TestMainWiresSeamlessSwitch|TestSeamlessSwitchConfigLoad)$", "-v", ".", "./internal/config"], cwd=REPO, env=env, capture_output=True, text=True, timeout=600)
    body = (o.stdout or "") + (o.stderr or "")
    (EVD / "named-tests.txt").write_text(head("go test -count=1 -run '^(TestMainWiresSeamlessSwitch|TestSeamlessSwitchConfigLoad)$' -v . ./internal/config") + body + f"\nRC={o.returncode}\n", encoding="utf-8")
    log("named tests rc", o.returncode)
    OUT.close()

if PHASE == "configpath": do_configpath()
elif PHASE == "main": do_main()
elif PHASE == "resource": do_resource()
elif PHASE == "namedtests": do_namedtests()
else: print("unknown phase", PHASE); sys.exit(2)
