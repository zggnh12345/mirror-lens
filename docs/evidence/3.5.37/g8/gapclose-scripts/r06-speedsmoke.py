import sys, json, time, importlib.util
spec = importlib.util.spec_from_file_location("g7r05", "/opt/data/cache/scratch/g7-r05-run/g7r05.py")
g = importlib.util.module_from_spec(spec); sys.argv = ["g7r05.py", "speedsmoke"]
spec.loader.exec_module(g)

out = {"ts_start": g.now_iso(), "template_files": sorted(str(p.relative_to('/opt/data/cache/scratch/g7-r05-run/template')) for p in g.ROOT.glob('template/**/*') if p.is_file())}
# 回读模板 DB（只读）确认手序/星标
import sqlite3
c = sqlite3.connect('file:/opt/data/cache/scratch/g7-r05-run/template/data/mirror-lens.db?mode=ro', uri=True)
rows = c.execute("select id,name,base_url,enabled,status,preferred,github_cap,range_cap from sources order by id").fetchall()
out["template_sources"] = rows
out["sched_order_setting"] = dict(c.execute("select key,value from settings where key='sched_order'").fetchall())

for tag, sw in [("smoke-p1-on", "true"), ("smoke-p1-off", "false")]:
    r = g.run_pull(tag, g.BIN_CUR, sw, "speed smoke same-template pair")
    out[tag] = r
out["ts_end"] = g.now_iso()
(g.EVD / "speed-smoke.json").write_text(g.head("speed smoke") + "\n" + json.dumps(out, ensure_ascii=False, indent=1) + "\nRC=0\n", encoding="utf-8")
for tag in ("smoke-p1-on", "smoke-p1-off"):
    r = out[tag]; dl = r.get("download") or {}; f = r.get("log_features") or {}
    print(tag, "t=", dl.get("total_s"), "sha=", dl.get("sha_ok"), "ho=", f.get("handover_count"),
          "probe=", len(f.get("probe_start_lines") or []), "par_done=", len(f.get("parallel_done_lines") or []),
          "hdr_src=", (dl.get("headers") or {}).get("x-ml-source"))
