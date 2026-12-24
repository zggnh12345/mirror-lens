import sys, json, time, os, signal, re, importlib.util
from pathlib import Path
spec = importlib.util.spec_from_file_location("g7r05", "/opt/data/cache/scratch/g7-r05-run/g7r05.py")
g = importlib.util.module_from_spec(spec); sys.argv = ["g7r05.py", "leakloc"]
spec.loader.exec_module(g)

TCP_ST = {"01": "EST", "02": "SYN_SENT", "05": "FIN_WAIT2", "06": "TIME_WAIT", "08": "CLOSE_WAIT", "0A": "LISTEN"}

def socks_by_inode(pid):
    res = {}
    for fd in os.listdir(f"/proc/{pid}/fd"):
        try:
            t = os.readlink(f"/proc/{pid}/fd/{fd}")
        except Exception:
            continue
        if t.startswith("socket:["):
            res[t[8:-1]] = fd
    return res

def tcp_rows(pid):
    ino_fd = socks_by_inode(pid)
    rows = []
    for path in ("/proc/net/tcp", "/proc/net/tcp6"):
        try:
            lines = open(path).read().splitlines()[1:]
        except Exception:
            continue
        for line in lines:
            f = line.split()
            if f[9] in ino_fd:
                rip, rp = f[2].split(":")
                rows.append({"fd": ino_fd[f[9]], "state": TCP_ST.get(f[3], f[3]), "rport": int(rp, 16),
                             "lip": f[1].split(":")[0][:8] if path.endswith("tcp6") else f[1].split(":")[0], "lport": int(f[1].split(":")[1], 16), "rip_hex": rip})
    return rows

log = []
found = None
for attempt in range(1, 5):
    name = f"leakloc-{attempt}"
    inst = g.Inst(name, binary=g.BIN_CUR, seamless="true")
    if not inst.start():
        log.append({"attempt": attempt, "start_fail": True})
        continue
    time.sleep(60)
    dl = g.download(inst)
    t_end = time.time()
    snaps = []
    for at in (2, 30, 60, 90):
        rem = at - (time.time() - t_end)
        if rem > 0: time.sleep(rem)
        r = tcp_rows(inst.pid)
        snaps.append({"at_s": at, "fd_total": len(os.listdir(f"/proc/{inst.pid}/fd")), "rows": r})
    res = {"attempt": attempt, "name": name, "dl": {k: dl.get(k) for k in ("http", "bytes", "sha_ok", "total_s")}, "snaps": snaps}
    s90 = [x for x in snaps if x["at_s"] == 90][0]
    s60 = [x for x in snaps if x["at_s"] == 60][0]
    n60 = s60["fd_total"]; n90 = s90["fd_total"]
    est60 = [x for x in s60["rows"] if x["state"] == "EST"]
    est90 = [x for x in s90["rows"] if x["state"] == "EST"]
    log.append({"attempt": attempt, "fd60": n60, "fd90": n90, "est60": len(est60), "est90": len(est90), "states90": {st: sum(1 for x in s90["rows"] if x["state"] == st) for st in set(x["state"] for x in s90["rows"])}})
    print(f"attempt {attempt}: fd60={n60} fd90={n90} est60={len(est60)} est90={len(est90)} rows90={len(s90['rows'])}", flush=True)
    if n90 > 12 or est90 > 1:
        # 残留！再等到 120s 确认仍不回收，然后 SIGQUIT 抓栈
        rem = 120 - (time.time() - t_end)
        if rem > 0: time.sleep(rem)
        rows120 = tcp_rows(inst.pid)
        n120 = len(os.listdir(f"/proc/{inst.pid}/fd"))
        log_lines_before = len(inst.logtext().splitlines())
        pid = inst.pid
        try:
            os.kill(pid, signal.SIGQUIT)
        except Exception as e:
            res["sigquit_err"] = str(e)
        time.sleep(2)
        full_log = inst.logtext()
        res["n120"] = n120
        res["rows120"] = rows120
        res["log_tail_before_exit"] = full_log.splitlines()[log_lines_before:][:5]
        res["goroutine_dump_tail"] = full_log.splitlines()[max(0, log_lines_before):]
        inst.stop()
        found = res
        (g.EVD / "leak-location.json").write_text(json.dumps({"rounds": log, "caught": found}, ensure_ascii=False, indent=1), encoding="utf-8")
        print(f"CAUGHT at attempt {attempt}: n120={n120} rows120={len(rows120)}", flush=True)
        break
    inst.stop()

if not found:
    (g.EVD / "leak-location.json").write_text(json.dumps({"rounds": log, "caught": None}, ensure_ascii=False, indent=1), encoding="utf-8")
    print("NOT CAUGHT in 4 attempts")
