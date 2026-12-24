import sys, json, time, importlib.util
spec = importlib.util.spec_from_file_location("g7r05", "/opt/data/cache/scratch/g7-r05-run/g7r05.py")
g = importlib.util.module_from_spec(spec); sys.argv = ["g7r05.py", "nonlock"]
spec.loader.exec_module(g)

rounds = []
for r in range(1, 3):
    inst = g.Inst(f"nonlock-{r}", binary=g.BIN_CUR, seamless="true")
    assert inst.start()
    pid = inst.pid
    t0 = time.time()
    q = []
    quiet = False
    for k in range(13):
        target = t0 + max(60, k * 15) if k == 0 else t0 + 60 + (k - 1) * 15
        # 显式序列: 60, 75, 90, 105, ... (严格递增 15s)
    # 重写清晰序列：
    offs = [60 + 15 * j for j in range(20)]
    q = []
    prev_off, prev_s = None, None
    for o in offs:
        rem = (t0 + o) - time.time()
        if rem > 0: time.sleep(rem)
        c = g.fd_classify(pid)
        q.append({"target_off": o, "real_off": round(time.time() - t0, 2), "s": c["socket"], "ns": c["non_socket"]})
        if prev_s is not None and c["socket"] == prev_s:
            quiet = True
            break
        prev_s = c["socket"]
        prev_off = o
    before = g.fd_classify(pid)
    dl = g.download(inst)
    t_end = time.time()
    pts = [2, 23, 47, 67, 91, 120]
    ss = []
    for p in pts:
        rem = (t_end + p) - time.time()
        if rem > 0: time.sleep(rem)
        c = g.fd_classify(pid)
        ss.append({"t": p, "off": round(time.time() - t_end, 2), "s": c["socket"], "ns": c["non_socket"]})
    inst.stop()
    rec = {"round": r, "quiet": quiet, "q": q, "before": {"s": before["socket"], "ns": before["non_socket"]}, "ss": ss,
           "dl_ok": dl.get("sha_ok") and dl.get("http") == 200}
    # 回放判据（以 2,23,47,67,91,120 采样；末两个=91,120；此前=23,47,67）
    floor_s = 1  # 参考地板 LISTEN；另同时给 floor=before.s 两种参考
    lim = floor_s + 2
    s2 = ss[0]["s"]; ns2 = ss[0]["ns"]
    reached = any(x["s"] <= lim for x in ss[1:4])  # 23,47,67
    flat = ss[-2]["s"] == ss[-1]["s"] and ss[-1]["s"] <= lim and reached
    rec["eval_floor1"] = {"c1_ns": ns2 <= before["non_socket"] + 2, "at2": s2 <= lim, "reached": reached, "flat": flat,
                          "c2": (s2 <= lim) or flat, "end_le_lim": ss[-1]["s"] <= lim,
                          "PASS_strict": (ns2 <= before["non_socket"] + 2) and ((s2 <= lim) or flat) and ss[-1]["s"] <= lim}
    rounds.append(rec)
    print(f"R{r} quiet={quiet} before_s={before['socket']} pts_s={[x['s'] for x in ss]} -> {rec['eval_floor1']}", flush=True)

(g.EVD / "nonlock-sampling.json").write_text(g.head("nonlock") + "\n" + json.dumps(rounds, ensure_ascii=False, indent=1) + "\nRC=0\n", encoding="utf-8")
