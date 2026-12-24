import sys, json, statistics, time, importlib.util, hashlib
from pathlib import Path
spec = importlib.util.spec_from_file_location("g7r05", "/opt/data/cache/scratch/g7-r05-run/g7r05.py")
g = importlib.util.module_from_spec(spec); sys.argv = ["g7r05.py", "speedr06"]
spec.loader.exec_module(g)

ROOT = Path('/opt/data/cache/scratch/g7-r05-run')
EVD = g.EVD
# 旧证据 hash 上轮已算: speed-pairs.jsonl 88cded83..., g7-8.json 232b2ed2...
out = {"ts_start": g.now_iso(), "prod_before": g.prod_snapshot(),
       "preregistration": {
           "ts": g.now_iso(),
           "type": "pre-registration (re-run to push G7-8; rules frozen in taskbook R0.6 §9.3, unchanged)",
           "n_pairs": 3,
           "order_pairs": [["on", "off"], ["off", "on"], ["on", "off"]],
           "blob": g.BLOB, "size": g.SIZE,
           "config": "min_size_mb=8 (ORIGINAL), chunk_mb=4, watch_mbps=10 watch_sec=5 switch_min_file_mib=8; template: manual docker=[2,1] slow dockerproxy first target hub4 starred; staging probe periods 86400 (fixture only)",
           "sources": "same template copy per arm (cold empty cache per arm), same blob",
           "rule": "median improvement >=10% and no single pair degradation >5% and on-round handover_count>=1 and sha_ok both arms; else NOT_DEMONSTRATED. All attempts retained; tags r6-p{1..3}-{on,off}.",
           "candidate_sha256": g.sha_file(g.BIN_CUR),
       }}
prereg = out["preregistration"]
# 新轮独立文件，不覆盖旧 speed-pairs.jsonl / g7-8.json
(EVD / "speed-pairs-r06.jsonl").write_text(g.head("phase_speed R0.6") + json.dumps(prereg, ensure_ascii=False) + "\n", encoding="utf-8")

pair_map = {}
lines = []
for pi, order in enumerate([["on", "off"], ["off", "on"], ["on", "off"]], 1):
    recs = {}
    for v in order:
        tag = f"r6-p{pi}-{v}"
        r = g.run_pull(tag, g.BIN_CUR, "true" if v == "on" else "false")
        dl = r.get("download") or {}; feat = r.get("log_features") or {}
        rec = {"tag": tag, "variant": v, "pair": pi, "total_s": dl.get("total_s"), "ttfb_s": dl.get("ttfb_s"),
               "bytes": dl.get("bytes"), "sha_ok": dl.get("sha_ok"), "len_ok": dl.get("len_ok"),
               "headers": dl.get("headers"), "handover_count": feat.get("handover_count", 0),
               "probe_count": len(feat.get("probe_start_lines") or []),
               "handover_lines": feat.get("handover_lines"), "probe_lines": feat.get("probe_start_lines"),
               "parallel_done_lines": feat.get("parallel_done_lines"),
               "three_states": r.get("three_states"), "milestones": dl.get("milestones")}
        recs[v] = rec; lines.append(json.dumps(rec, ensure_ascii=False))
        print(tag, "t=", rec["total_s"], "ho=", rec["handover_count"], "sha=", rec["sha_ok"], "src=", (dl.get("headers") or {}).get("x-ml-source"), flush=True)
    pair_map[str(pi)] = recs

valid = [pi for pi in range(1, 4) if pair_map[str(pi)]["on"]["handover_count"] >= 1
         and pair_map[str(pi)]["on"].get("sha_ok") and pair_map[str(pi)]["off"].get("sha_ok")
         and pair_map[str(pi)]["on"].get("len_ok") and pair_map[str(pi)]["off"].get("len_ok")]
imp = worst = None; verdict = "NOT_DEMONSTRATED"
pairs_detail = {}
for pi in range(1, 4):
    on = pair_map[str(pi)]["on"]["total_s"]; off = pair_map[str(pi)]["off"]["total_s"]
    rel = round((on - off) / off * 100, 2) if (on is not None and off) else None
    pairs_detail[str(pi)] = {"on_s": on, "off_s": off, "on_minus_off_rel_pct": rel}
if len(valid) >= 3:
    ons = [pair_map[str(i)]["on"]["total_s"] for i in valid[:3]]
    offs = [pair_map[str(i)]["off"]["total_s"] for i in valid[:3]]
    mo = statistics.median(ons); mf = statistics.median(offs)
    imp = round((mf - mo) / mf * 100, 2) if mf else None
    worst = round(max((o - f) / f * 100 for o, f in zip(ons, offs)), 2)
    verdict = "PASS" if (imp is not None and imp >= 10 and worst is not None and worst <= 5) else "NOT_DEMONSTRATED"
summary = {"summary": True, "valid_pairs": valid, "median_on_s": statistics.median([pair_map[str(i)]["on"]["total_s"] for i in valid[:3]]) if len(valid) >= 3 else None,
           "median_off_s": statistics.median([pair_map[str(i)]["off"]["total_s"] for i in valid[:3]]) if len(valid) >= 3 else None,
           "imp_pct": imp, "worst_rel_pct": worst, "verdict": verdict, "pairs": pairs_detail}
lines.append(json.dumps(summary, ensure_ascii=False))
with open(EVD / "speed-pairs-r06.jsonl", "a", encoding="utf-8") as f:
    f.write("\n".join(lines) + "\n")
out["speed"] = {"valid_pairs": valid, "imp_pct": imp, "worst_rel_pct": worst, "verdict": verdict, "pairs": pairs_detail, "pair_map": pair_map}
out["prod_after"] = g.prod_snapshot()
out["ts_end"] = g.now_iso()
(EVD / "g7-8-r06.json").write_text(g.head("phase_speed R0.6") + "\n" + json.dumps(out, ensure_ascii=False, indent=1) + "\nRC=0\n", encoding="utf-8")
print("VERDICT", verdict, "valid", valid, "imp", imp, "worst", worst, flush=True)
