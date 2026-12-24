import sys, json, time, importlib.util
spec = importlib.util.spec_from_file_location("g7r05", "/opt/data/cache/scratch/g7-r05-run/g7r05.py")
g = importlib.util.module_from_spec(spec); sys.argv = ["g7r05.py", "phaseverify"]
spec.loader.exec_module(g)

rounds = []
for r in range(1, 3):
    inst = g.Inst(f"pv-{r}", binary=g.BIN_CUR, seamless="true")
    assert inst.start(), inst.logtext()[-1500:]
    pid = inst.pid
    t0 = time.time()
    # 等首轮 discover(45s)+探针平息：启动>=135s 且连续两次(间隔15s) socket 相同
    prev, quiet = None, False
    s_hist = []
    for _ in range(30):
        rem = (t0 + 135) - time.time()
        if rem > 0: time.sleep(rem)
        n = g.fd_classify(pid)
        s_hist.append({"off": round(time.time() - t0, 1), "s": n["socket"], "ns": n["non_socket"]})
        if prev is not None and n["socket"] == prev:
            quiet = True
            break
        prev = n["socket"]
        time.sleep(15)
    before = g.fd_classify(pid)
    time.sleep(5)
    dl = g.download(inst)
    t_end = time.time()
    samples = []
    for at in (2, 30, 60, 90, 120):
        rem = at - (time.time() - t_end)
        if rem > 0: time.sleep(rem)
        c = g.fd_classify(pid)
        samples.append({"at": at, "s": c["socket"], "ns": c["non_socket"], "tot": c["total"]})
    rec = {"round": r, "quiet_reached": quiet, "quiet_off": round(time.time() - t0, 1), "s_hist": s_hist[-6:],
           "before": {"s": before["socket"], "ns": before["non_socket"], "tot": before["total"]},
           "dl": {k: dl.get(k) for k in ("http", "bytes", "sha_ok", "total_s")}, "samples": samples}
    inst.stop()
    rounds.append(rec)
    print(f"round {r}: quiet_at={rec['quiet_off']}s before_s={before['socket']} samples_s={[x['s'] for x in samples]} ns_before={before['non_socket']} ns2s={samples[0]['ns']}", flush=True)

# 按 R0.6 §7.3 G7 行现有门槛重放：地板=自身静置稳定后请求前 socket（同实例已平息）
evals = []
for rec in rounds:
    b, s = rec["before"], rec["samples"]
    lim = b["s"] + 2
    # 若拿“同实例已平息的稳定计数”作地板：地板即 before（已连续稳定）
    at2_s = s[0]["s"] <= lim
    ns_ok = s[0]["ns"] <= b["ns"] + 2
    end_s_ok = s[-1]["s"] <= lim
    reached = any(x["s"] <= lim for x in s[1:4])
    flat = s[3]["s"] == s[4]["s"] and s[4]["s"] <= lim and reached
    ok = ns_ok and end_s_ok and (at2_s or flat)
    evals.append({"round": rec["round"], "at2_s_le_lim": at2_s, "ns_ok": ns_ok, "end_s_ok": end_s_ok, "reached_in_30_60": reached, "flat": flat, "r06_socket_pass": ok})
    print(f"R0.6 replay round {rec['round']}: {evals[-1]}", flush=True)

(g.EVD / "fd-phase-verify.json").write_text(g.head("phaseverify") + "\n" + json.dumps({"rounds": rounds, "evals": evals}, ensure_ascii=False, indent=1) + "\nRC=0\n", encoding="utf-8")
