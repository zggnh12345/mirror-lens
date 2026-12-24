import sys, json, importlib.util
spec = importlib.util.spec_from_file_location("g7r05", "/opt/data/cache/scratch/g7-r05-run/g7r05.py")
g = importlib.util.module_from_spec(spec); sys.argv = ["g7r05.py", "speeddiag"]
spec.loader.exec_module(g)

rows = []
for i, (tag, sw) in enumerate([("diag-on-1", "true"), ("diag-off-1", "false"), ("diag-on-2", "true"), ("diag-off-2", "false")], 1):
    r = g.run_pull(tag, g.BIN_CUR, sw, "speed diag same-template")
    dl = r.get("download") or {}; f = r.get("log_features") or {}
    row = {"i": i, "tag": tag, "sw": sw, "t": dl.get("total_s"), "ttfb": dl.get("ttfb_s"), "sha": dl.get("sha_ok"),
           "src_hdr": (dl.get("headers") or {}).get("x-ml-source"), "cache": (dl.get("headers") or {}).get("x-ml-cache"),
           "ho": f.get("handover_count"), "probe": len(f.get("probe_start_lines") or []),
           "par_done": len(f.get("parallel_done_lines") or []), "decline": len(f.get("parallel_decline_lines") or [])}
    rows.append(row)
    print(row, flush=True)
(g.EVD / "speed-diag.json").write_text(g.head("speed diag") + "\n" + json.dumps(rows, ensure_ascii=False, indent=1) + "\nRC=0\n", encoding="utf-8")
