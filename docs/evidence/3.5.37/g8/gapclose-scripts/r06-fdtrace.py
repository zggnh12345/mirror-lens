import sys, json, time, os, socket, struct, importlib.util
spec = importlib.util.spec_from_file_location("g7r05", "/opt/data/cache/scratch/g7-r05-run/g7r05.py")
g = importlib.util.module_from_spec(spec); sys.argv = ["g7r05.py", "fdtrace"]
spec.loader.exec_module(g)

def fd_count(pid):
    try: return len(os.listdir(f"/proc/{pid}/fd"))
    except Exception: return None

def inode_to_endpoints(pid):
    inodes = set()
    try:
        for fd in os.listdir(f"/proc/{pid}/fd"):
            try:
                t = os.readlink(f"/proc/{pid}/fd/{fd}")
                if t.startswith("socket:["): inodes.add(t[8:-1])
            except Exception: pass
    except Exception: pass
    eps = []
    for path in ("/proc/net/tcp", "/proc/net/tcp6"):
        try:
            for line in open(path).read().splitlines()[1:]:
                f = line.split()
                if f[9] in inodes and f[3] == "01":  # ESTABLISHED
                    la, ra = f[1], f[2]
                    ip, port = ra.split(":")
                    if path.endswith("tcp") and len(ip) == 8:
                        b = bytes.fromhex(ip)
                        rip = ".".join(str(x) for x in b[::-1])
                    else:
                        rip = ip
                    eps.append(f"{rip}:{int(port,16)}")
        except Exception: pass
    return eps

inst = g.Inst("fdtrace", binary=g.BIN_CUR, seamless="true")
assert inst.start(), inst.logtext()[-1500:]
time.sleep(60)
pid = inst.p.pid
trace = {"ts0": g.now_iso(), "pid": pid, "fd_idle": fd_count(pid)}
dl = g.download(inst)
trace["download"] = {k: dl.get(k) for k in ("http", "bytes", "sha_ok", "total_s")}
trace["samples"] = []
t_end = time.time()
for at in (2, 15, 45, 90, 150):
    remain = at - (time.time() - t_end)
    if remain > 0: time.sleep(remain)
    trace["samples"].append({"at_s": at, "fd": fd_count(pid), "eps": inode_to_endpoints(pid)[:40]})
inst.stop()
trace["ts1"] = g.now_iso()
(g.EVD / "fd-trace.json").write_text(g.head("fdtrace") + "\n" + json.dumps(trace, ensure_ascii=False, indent=1) + "\nRC=0\n", encoding="utf-8")
print(json.dumps({"idle": trace["fd_idle"], "samples": [(s["at_s"], s["fd"]) for s in trace["samples"]]}, ensure_ascii=False))
