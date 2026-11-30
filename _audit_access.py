#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""只读：全仓枚举 14 表 + recovery 链路的访问口，排除测试与历史 SQL。
输出按表归类的 INSERT/UPDATE/DELETE/SELECT 命中，供逐表核验与 Q1/Q2 契约核对。"""
import os, re, json

ROOT = "/opt/data/cache/scratch/3.5.27-review/consolidated-audit"
SKIP_DIRS = {"vendor", ".git", "docs", "node_modules"}
targets = ["source_realm_policy","source_host_caps","trusted_source_mappings",
           "trusted_mapping_audit","checks","proxy_speed","live_speed","source_events",
           "source_health","source_health_archive","source_health_scope",
           "registry_host_recovery","blob_integrity_failures","breaker_state"]

# 收集 go 源文件（排除测试）
gofiles=[]
for dp,dn,fn in os.walk(ROOT):
    dn[:] = [d for d in dn if d not in SKIP_DIRS]
    for f in fn:
        if f.endswith(".go") and not f.endswith("_test.go"):
            gofiles.append(os.path.join(dp,f))

content={}
for p in gofiles:
    try: content[p]=open(p,encoding="utf-8").read().splitlines()
    except: pass

def classify(line):
    u=line.upper()
    # 判断 SQL 动作：优先看行内关键字，跨行 SQL 由调用方结合上下文
    acts=[]
    if re.search(r"\bINSERT\s+INTO\b",u): acts.append("INSERT")
    if re.search(r"\bUPDATE\b",u): acts.append("UPDATE")
    if re.search(r"\bDELETE\s+FROM\b",u): acts.append("DELETE")
    if re.search(r"\bSELECT\b",u): acts.append("SELECT")
    return acts

result={}
for t in targets:
    hits=[]
    for p,lines in content.items():
        for i,l in enumerate(lines,1):
            if re.search(r"\b"+re.escape(t)+r"\b",l):
                rel=os.path.relpath(p,ROOT)
                acts=classify(l)
                hits.append({"f":rel,"l":i,"a":acts,"t":l.strip()[:160]})
    result[t]=hits

print("=== 14 表全仓访问口统计（排除 _test.go/docs，含 SELECT）===")
for t in targets:
    h=result[t]
    ins=sum(1 for x in h if "INSERT" in x["a"])
    upd=sum(1 for x in h if "UPDATE" in x["a"])
    dele=sum(1 for x in h if "DELETE" in x["a"])
    sel=sum(1 for x in h if "SELECT" in x["a"])
    files=sorted(set(x["f"] for x in h))
    print(f"  {t:28s}: 命中{len(h):3d}  INSERT={ins} UPDATE={upd} DELETE={dele} SELECT={sel}  文件={len(files)}")

print("\n=== Q1 重点：source_health_scope 删除路径（sourceDeleteSQL 对称性）===")
for x in result["source_health_scope"]:
    if "DELETE" in x["a"] or "delete" in x["t"].lower():
        print(f"  {x['f']}:{x['l']}  {x['t']}")

print("\n=== Q1 重点：裸 source_id 清理路径候选（DELETE + source_id 同现）===")
for t in ["source_host_caps","source_realm_policy","checks","source_health"]:
    for x in result[t]:
        if ("DELETE" in x["a"] or "delete" in x["t"].lower()) and re.search(r"source_id",x["t"],re.I):
            print(f"  [{t}] {x['f']}:{x['l']}  {x['t']}")

print("\n=== Q2 重点：recovery / jobKey / BumpHostGen / ListDueHostProbes / CommitHostProbe 命中文件 ===")
for kw in ["registry_host_recovery","BumpHostGen","ListDueHostProbes","CommitHostProbe","jobKey","host|"]:
    cnt=0; fl=set()
    for p,lines in content.items():
        for i,l in enumerate(lines,1):
            if kw.lower() in l.lower():
                cnt+=1; fl.add(os.path.relpath(p,ROOT))
    print(f"  {kw:24s}: {cnt} 处, 文件 {sorted(fl)}")

# 落盘完整 JSON 供后续引用
out="/opt/data/cache/scratch/3.5.27-review/consolidated-audit/_audit_access.json"
json.dump(result,open(out,"w",encoding="utf-8"),ensure_ascii=False,indent=1)
print(f"\n完整访问口 JSON 已写入: {out}")
