import sys, time, os, json, importlib.util
from collections import Counter
spec = importlib.util.spec_from_file_location("g7r05", "/opt/data/cache/scratch/g7-r05-run/g7r05.py")
g = importlib.util.module_from_spec(spec); sys.argv = ["g7r05.py", "bgscan"]
spec.loader.exec_module(g)

TCP_ST = {"01": "EST", "02": "SYN_SENT", "05": "FIN_WAIT2", "06": "TIME_WAIT", "08": "CLOSE_WAIT", "0A": "LISTEN"}
def states(pid):
    inos = set()
    for fd in os.listdir(f"/proc/{pid}/fd"):
        try:
            t = os.readlink(f"/proc/{pid}/fd/{fd}")
            if t.startswith("socket:["): inos.add(t[8:-1])
        except Exception: pass
    c = Counter()
    for p in ("/proc/net/tcp", "/proc/net/tcp6"):
        for line in open(p).read().splitlines()[1:]:
            f = line.split()
            if f[9] in inos:
                c[TCP_ST.get(f[3], f[3])] += 1
    return dict(c)

inst = g.Inst("bgscan", binary=g.BIN_CUR, seamless="true")
inst.start()
t0 = time.time()
out = []
while time.time() - t0 < 420:
    el = round(time.time() - t0, 1)
    c = g.fd_classify(inst.pid)
    st = states(inst.pid)
    out.append({"t": el, "sock": c["socket"], "ns": c["non_socket"], "st": st})
    print(f"t={el:6.1f} sock={c['socket']:3d} ns={c['non_socket']} {st}", flush=True)
    time.sleep(10)
inst.stop()
(g.EVD / "bg-timeline.json").write_text(json.dumps(out, ensure_ascii=False, indent=1), encoding="utf-8")
