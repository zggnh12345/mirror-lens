import sys, json, time, os, importlib.util
spec = importlib.util.spec_from_file_location("g7r05", "/opt/data/cache/scratch/g7-r05-run/g7r05.py")
g = importlib.util.module_from_spec(spec); sys.argv = ["g7r05.py", "fdprobe"]
spec.loader.exec_module(g)

TCP_ST = {"01": "ESTABLISHED", "02": "SYN_SENT", "03": "SYN_RECV", "04": "FIN_WAIT1", "05": "FIN_WAIT2", "06": "TIME_WAIT", "07": "CLOSE", "08": "CLOSE_WAIT", "09": "LAST_ACK", "0A": "LISTEN", "0B": "CLOSING"}

def sock_info(pid):
    inodes = {}
    for fd in os.listdir(f"/proc/{pid}/fd"):
        try:
            t = os.readlink(f"/proc/{pid}/fd/{fd}")
        except Exception:
            continue
        if t.startswith("socket:["):
            inodes[t[8:-1]] = int(fd)
    out = []
    for path in ("/proc/net/tcp", "/proc/net/tcp6"):
        try:
            lines = open(path).read().splitlines()[1:]
        except Exception:
            continue
        for line in lines:
            f = line.split()
            ino = f[9]
            if ino in inodes:
                ra, la = f[2], f[1]
                rip, rport = ra.split(":")
                lip, lport = la.split(":")
                out.append({"fd": inodes[ino], "state": TCP_ST.get(f[3], f[3]), "rport": int(rport, 16), "r_ip": rip[:8] if len(rip)==8 else "v6", "lport": int(lport,16), "drops": f[6] if len(f)>6 else ""})
    return out

inst = g.Inst("fdprobe", binary=g.BIN_CUR, seamless="true")
assert inst.start(), inst.logtext()[-1500:]
time.sleep(60)
dl = g.download(inst)
t_end = time.time()
res = {"dl": {k: dl.get(k) for k in ("http", "bytes", "sha_ok", "total_s")}, "samples": []}
for at in (2, 30, 60, 90, 120, 150, 180):
    rem = at - (time.time() - t_end)
    if rem > 0: time.sleep(rem)
    res["samples"].append({"at_s": at, "socks": sock_info(inst.pid), "fd_total": len(os.listdir(f"/proc/{inst.pid}/fd"))})
inst.stop()
(g.EVD / "fd-socket-detail.json").write_text(g.head("fdprobe") + "\n" + json.dumps(res, ensure_ascii=False, indent=1) + "\nRC=0\n", encoding="utf-8")
for s in res["samples"]:
    from collections import Counter
    c = Counter((x["state"], x["rport"]) for x in s["socks"])
    print(f"+{s['at_s']}s fd={s['fd_total']} socks={len(s['socks'])} {dict(c)}")
