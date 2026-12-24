import sys, json, importlib.util
spec = importlib.util.spec_from_file_location("g7r05", "/opt/data/cache/scratch/g7-r05-run/g7r05.py")
g = importlib.util.module_from_spec(spec); sys.argv = ["g7r05.py", "matrix2"]
spec.loader.exec_module(g)

# 当前 enabled 源（prep3 模板）+ 官方对照；直连只读 GET/HEAD
import sqlite3, shutil, pathlib
tpl_db = g.ROOT / "template" / "data" / "mirror-lens.db"
rows = []
c = sqlite3.connect("file:%s?mode=ro" % tpl_db, uri=True)
enabled = c.execute("select id, name, base_url, preferred, range_cap, status from sources where enabled=1").fetchall()
c.close()
hosts = []
for (sid, name, base, pref, rcap, st) in enabled:
    host = base.split("//")[-1].split("/")[0]
    hosts.append((sid, name, host, pref, rcap, st))
hosts.append((0, "official-upstream", "registry-1.docker.io:443", 0, None, "n/a"))

for (sid, name, host, pref, rcap, st) in hosts:
    m = g.direct_range_speed(host)
    m.update({"source_id": sid, "name": name, "preferred_db": pref, "range_cap_db": rcap, "status_db": st,
              "base_url_redacted": "https://" + host, "measured_at": g.now_iso(),
              "range_cap_measured": (1 if all(r.get("status") == 206 for r in m.get("runs", [])) and m.get("runs") else (0 if m.get("runs") and all(r.get("status") == 401 for r in m["runs"]) else None)),
              "connection_reuse": "false (fresh TCP+TLS per run, urllib default)"})
    rows.append(m)
    g.log("matrix2", host, "speed", m.get("speed_median_mib_s"), "cap", m.get("range_cap_measured"))

out = {"ts": g.now_iso(), "method": "direct read-only GET/HEAD x3 8MiB Range per enabled source + official", "rows": rows}
(g.EVD / "g7-1-matrix.json").write_text(g.head("matrix2") + "\n" + json.dumps(out, ensure_ascii=False, indent=1) + "\nRC=0\n", encoding="utf-8")
print("rows:", [(r["host"], r.get("speed_median_mib_s"), r.get("range_cap_measured")) for r in rows])
