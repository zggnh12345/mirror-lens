import sys, json, time, os, subprocess, importlib.util, pathlib
spec = importlib.util.spec_from_file_location("g7r05", "/opt/data/cache/scratch/g7-r05-run/g7r05.py")
g = importlib.util.module_from_spec(spec); sys.argv = ["g7r05.py", "res"]
spec.loader.exec_module(g)

def vmhwm_kb(pid):
    try:
        for line in open(f"/proc/{pid}/status"):
            if line.startswith("VmHWM:"): return int(line.split()[1])
    except Exception: return None

def fd_list(pid):
    out = []
    try:
        for fd in sorted(os.listdir(f"/proc/{pid}/fd"), key=lambda x: int(x)):
            try: out.append([fd, os.readlink(f"/proc/{pid}/fd/{fd}")])
            except Exception: pass
    except Exception: pass
    return out

def mountinfo_prod_hits(pid):
    hits = []
    try:
        for line in open(f"/proc/{pid}/mountinfo"):
            if "/vol1/1000/docker/mirror-lens" in line or "production" in line: hits.append(line.strip())
    except Exception: pass
    return hits

out = {"ts": g.now_iso(), "prod_before": g.prod_snapshot()}

# 基线：全新实例空载 60s
bl = g.Inst("res-baseline", binary=g.BIN_CUR, seamless="true")
assert bl.start(), bl.logtext()[-1500:]
time.sleep(60)
out["baseline"] = {"pid": bl.p.pid, "vmhwm_idle_kb": vmhwm_kb(bl.p.pid), "fd_idle": len(fd_list(bl.p.pid))}
bl.stop()

# 场景：全新实例 → 空载60s → before → 冷拉 ON → +2s after
sc = g.Inst("res-scenario", binary=g.BIN_CUR, seamless="true")
assert sc.start(), sc.logtext()[-1500:]
time.sleep(60)
pid = sc.p.pid
out["scenario"] = {"pid": pid, "vmhwm_before_kb": vmhwm_kb(pid), "fd_before": len(fd_list(pid))}
dl = g.download(sc)
time.sleep(2)
out["scenario"].update({"vmhwm_after_kb": vmhwm_kb(pid), "fd_after": len(fd_list(pid)),
                        "fd_list_after": fd_list(pid), "mountinfo_prod_hits": mountinfo_prod_hits(pid),
                        "download": dl})
sc.stop()

b = out["baseline"]; s = out["scenario"]
out["judgement"] = {
    "rss_delta_mib": round((s["vmhwm_after_kb"] - s["vmhwm_before_kb"]) / 1024, 2) if s["vmhwm_after_kb"] and s["vmhwm_before_kb"] else None,
    "rss_vs_baseline_mib": round((s["vmhwm_after_kb"] - b["vmhwm_idle_kb"]) / 1024, 2) if s["vmhwm_after_kb"] and b["vmhwm_idle_kb"] else None,
    "fd_after_vs_baseline": (s["fd_after"] - b["fd_idle"]) if s["fd_after"] is not None and b["fd_idle"] is not None else None,
    "fd_after_vs_before": (s["fd_after"] - s["fd_before"]) if s["fd_after"] is not None and s["fd_before"] is not None else None,
}
j = out["judgement"]
j["rss_pass"] = (j["rss_delta_mib"] is not None and j["rss_delta_mib"] <= 64)
j["fd_pass"] = (j["fd_after_vs_baseline"] is not None and abs(j["fd_after_vs_baseline"]) <= 2)
out["verdict"] = "PASS" if (j["rss_pass"] and j["fd_pass"]) else "FAIL"
out["prod_after"] = g.prod_snapshot()
(g.EVD / "g7-6-resource.json").write_text(g.head("resource7") + "\n" + json.dumps(out, ensure_ascii=False, indent=1) + "\nRC=0\n", encoding="utf-8")
# 同时产出隔离证明数据（fd/mountinfo/生产快照）
iso = {"ts": g.now_iso(), "prod_before": out["prod_before"], "prod_after": out["prod_after"],
       "prod_unchanged": out["prod_before"] == out["prod_after"],
       "scenario_pid": pid, "fd_list_after": out["scenario"]["fd_list_after"],
       "mountinfo_prod_hits": out["scenario"]["mountinfo_prod_hits"],
       "all_fds_staging": all(("g7-r05-run" in t) or t.startswith(("socket:", "pipe:", "/dev/", "/proc/", "anon_inode:", "/sys/")) for _, t in out["scenario"]["fd_list_after"])}
(g.EVD / "g7-7-isolation.json").write_text(g.head("isolation7") + "\n" + json.dumps(iso, ensure_ascii=False, indent=1) + "\nRC=0\n", encoding="utf-8")
g.log("resource", out["verdict"], j)
print(json.dumps({"verdict": out["verdict"], **j}, ensure_ascii=False))
