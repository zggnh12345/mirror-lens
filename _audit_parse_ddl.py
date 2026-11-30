#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""从冻结 canonical.sql 实际解析 14 表 DDL 事实 + 全库 AUTOINCREMENT 清单。
只读：不修改任何文件。输出供合并审查稿逐表对照。"""
import re

SQL = "/opt/data/cache/scratch/3.5.27-review/consolidated-audit/internal/store/schema/canonical.sql"
lines = open(SQL, encoding="utf-8").read().splitlines()

# 提取所有 CREATE TABLE 块（含 IF NOT EXISTS）
tables = {}
i = 0
while i < len(lines):
    m = re.match(r"\s*CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?[`\"]?(\w+)[`\"]?\s*\(", lines[i], re.I)
    if m:
        name = m.group(1)
        start = i
        depth = 0
        block = []
        while i < len(lines):
            block.append(lines[i])
            depth += lines[i].count("(") - lines[i].count(")")
            if depth <= 0 and ")" in lines[i]:
                break
            i += 1
        tables[name] = {"start": start + 1, "text": "\n".join(block)}
    i += 1

targets = ["source_realm_policy","source_host_caps","trusted_source_mappings",
           "trusted_mapping_audit","checks","proxy_speed","live_speed","source_events",
           "source_health","source_health_archive","source_health_scope",
           "registry_host_recovery","blob_integrity_failures","breaker_state"]

def facts(t):
    txt = t["text"]
    # PRIMARY KEY
    pk = re.findall(r"PRIMARY\s+KEY\s*\(([^)]*)\)", txt, re.I)
    # 列级 INTEGER PRIMARY KEY
    colpk = re.findall(r"(\w+)\s+INTEGER\s+PRIMARY\s+KEY", txt, re.I)
    # 引用与 ON DELETE
    refs = re.findall(r"REFERENCES\s+([`\"]?\w+[`\"]?)\s*\(([^)]*)\)([^,\n]*)", txt, re.I)
    fk = []
    for r in refs:
        ondel = re.search(r"ON\s+DELETE\s+(CASCADE|RESTRICT|SET\s+NULL|NO\s+ACTION)", r[2], re.I)
        fk.append({"ref": r[0].strip('`"'), "cols": r[1].strip(), "on_delete": ondel.group(1).upper().replace(" ","") if ondel else "无"})
    autoinc = bool(re.search(r"AUTOINCREMENT", txt, re.I))
    return {"start":t["start"], "pk":"PRIMARY KEY("+pk[0].strip()+")" if pk else ("列级:"+colpk[0] if colpk else "无"), "fk":fk, "autoinc":autoinc}

print("=== 14 表 DDL 实测事实（表名定位，非文档行号）===")
cascade=0; nofk=0
for name in targets:
    if name not in tables:
        print(f"  [缺失] {name}: canonical.sql 中未找到 CREATE TABLE")
        continue
    f = facts(tables[name])
    fkstr = "; ".join(f"{x['ref']}({x['cols']}) ON DELETE {x['on_delete']}" for x in f["fk"]) or "无 FK"
    has_cascade = any(x["on_delete"]=="CASCADE" for x in f["fk"])
    cascade += 1 if has_cascade else 0
    nofk += 0 if has_cascade else 1
    print(f"  {name:28s} L{f['start']:4d} | PK={f['pk']:42s} | AUTOINC={f['autoinc']} | FK={fkstr}")
print(f"\n  统计: CASCADE={cascade}  无FK={nofk}  合计={cascade+nofk}")

print("\n=== 全库 AUTOINCREMENT 表清单（核对 R-09 覆盖）===")
allai = [(n,facts(t)["start"]) for n,t in tables.items() if re.search(r"AUTOINCREMENT", t["text"], re.I)]
for n,s in allai:
    mark = " <- 14表内" if n in targets else ""
    print(f"  {n:32s} L{s}{mark}")
print(f"  全库 AUTOINCREMENT 表数 = {len(allai)}")

print("\n=== source_id_aliases 是否出现在 canonical.sql ===")
print("  命中数:", sum(1 for l in lines if "source_id_aliases" in l))
print("\n=== 14 表命名别名/identity_alias 命中 ===")
print("  identity_alias 命中数:", sum(1 for l in lines if "identity_alias" in l))
