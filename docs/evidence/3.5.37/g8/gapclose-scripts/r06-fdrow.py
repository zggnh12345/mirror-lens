import sys, json, time, os, importlib.util
spec = importlib.util.spec_from_file_location("g7r05", "/opt/data/cache/scratch/g7-r05-run/g7r05.py")
g = importlib.util.module_from_spec(spec); sys.argv = ["g7r05.py", "fdrow"]
spec.loader.exec_module(g)

def classify(pid):
    out = {"socket": [], "file": [], "pipe": [], "anon": [], "dev": []}
    try:
        for fd in os.listdir(f"/proc/{pid}/fd"):
            try:
                t = os.readlink(f"/proc/{pid}/fd/{fd}")
            except Exception:
                continue
            if t.startswith("socket:["):
                out["socket"].append(fd)
            elif t.startswith("pipe:["):
                out["pipe"].append(fd)
            elif t.startswith("anon_inode:"):
                out["anon"].append(fd)
            elif t.startswith("/dev/"):
                out["dev"].append(fd)
            else:
                out["file"].append(t)
    except Exception as e:
        out["error"] = str(e)
    out["n_socket"] = len(out["socket"]); out["n_file"] = len(out["file"])
    out["n_pipe"] = len(out["pipe"]); out["n_anon"] = len(out["anon"]); out["n_dev"] = len(out["dev"])
    out["total"] = out["n_socket"] + out["n_file"] + out["n_pipe"] + out["n_anon"] + out["n_dev"]
    return out

def counts(c):
    return {k: c[k] for k in ("n_socket", "n_file", "n_pipe", "n_anon", "n_dev", "total")}

res = {"argv": "fdrow.py (R0.6 FD row evidence: before/after classification + floor stability)"}

# 地板实例 B：空载至连续两次计数相等（上限 210s）
b = g.Inst("fdrow-floor", binary=g.BIN_CUR, seamless="true")
assert b.start(), b.logtext()[-1500:]
pb = b.p.pid
series = []
for _ in range(12):  # 固定 180s 观察窗（覆盖启动探针池 90s 回收），防平台期误判
    time.sleep(15)
    try:
        series.append(len(os.listdir(f"/proc/{pb}/fd")))
    except Exception:
        break
stable = len(series) >= 2 and series[-1] == series[-2]
floor_c = classify(pb)
res["floor"] = {"series": series, "stable": stable, "counts": counts(floor_c), "file_list": floor_c["file"]}
b.stop()

# 场景实例 A：空载 60s before → 冷拉 → +2s after → 轨迹至 +120s
a = g.Inst("fdrow-scenario", binary=g.BIN_CUR, seamless="true")
assert a.start(), a.logtext()[-1500:]
pa = a.p.pid
time.sleep(60)
res["before"] = counts(classify(pa))
res["before_file_list"] = classify(pa)["file"]
dl = g.download(a)
res["download"] = {k: dl.get(k) for k in ("http", "bytes", "sha_ok", "total_s")}
time.sleep(2)
res["after2"] = counts(classify(pa))
traj = []
t0 = time.time()
for at in (30, 60, 90, 120):
    rem = at - (time.time() - t0)
    if rem > 0:
        time.sleep(rem)
    try:
        n = len(os.listdir(f"/proc/{pa}/fd"))
    except Exception:
        n = None
    traj.append({"at_s": at, "total": n})
res["traj"] = traj
end_c = classify(pa)
res["end120"] = counts(end_c)
res["end_file_list"] = end_c["file"]
a.stop()

b2, b2f = res["before"]["n_file"], res["after2"]["n_file"]
res["verdict_inputs"] = {
    "file_delta_2s": b2f - b2,
    "file_within_pm2": abs(b2f - b2) <= 2,
    "socket_recovered_to_floor_plus2": traj[-1]["total"] is not None and traj[-1]["total"] <= res["floor"]["counts"]["total"] + 2,
}
(g.EVD / "fd-row-recheck.json").write_text(g.head("fdrow") + "\n" + json.dumps(res, ensure_ascii=False, indent=1) + "\nRC=0\n", encoding="utf-8")
print(json.dumps({"floor": res["floor"]["counts"], "floor_stable": res["floor"]["stable"], "before": res["before"], "after2": res["after2"], "traj": traj, "end120": res["end120"], "verdict_inputs": res["verdict_inputs"]}, ensure_ascii=False))
