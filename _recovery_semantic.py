#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""Recovery 语义级访问口提取：按 Go 函数边界归属命中，拼接完整多行 SQL，
识别事务(BEGIN/COMMIT/ROLLBACK)、身份键、代次(gen)守卫。只读。
输出 recovery-semantic.json 供核验报告引用。"""
import os, re, json

ROOT="/opt/data/cache/scratch/3.5.27-review/consolidated-audit"
TBL="registry_host_recovery"

# 16 个命中文件
FILES=["cmd/db-migrate/main.go","internal/gateway/registryprivate.go","internal/gateway/registryrace.go",
 "internal/runner/hostprobe.go","internal/store/commit.go","internal/store/credwrite.go","internal/store/guard.go",
 "internal/store/host.go","internal/store/hostcaps.go","internal/store/hubcommit.go","internal/store/policy.go",
 "internal/store/probe_retry.go","internal/store/recovery.go","internal/store/recovery_expire.go",
 "internal/store/sources.go","internal/store/store.go"]

func_re=re.compile(r'^func\s+(?:\([^)]*\)\s*)?([A-Za-z_]\w*)\s*\(')

def analyze(path):
    lines=open(os.path.join(ROOT,path),encoding="utf-8").read().splitlines()
    # 建立函数边界
    funcs=[]; cur=None
    for i,l in enumerate(lines,1):
        m=func_re.match(l)
        if m:
            cur={"name":m.group(1),"start":i,"end":len(lines)}
            if funcs: funcs[-1]["end"]=i-1
            funcs.append(cur)
    def owner(line):
        f=[x for x in funcs if x["start"]<=line<=x["end"]]
        return f[-1]["name"] if f else "(包级/全局)"
    # 找命中行
    hits=[i for i,l in enumerate(lines,1) if re.search(r"\b"+TBL+r"\b",l)]
    # 对每个命中，向上找 SQL 起始（反引号开关 / SELECT|INSERT|UPDATE|DELETE 行），向下找结束
    results=[]
    seen=set()
    for ln in hits:
        line=lines[ln-1]
        is_comment=line.lstrip().startswith("//")
        # 确定 SQL 块起点：从命中行向上回溯到含反引号 SQL 动词的行，最多 12 行
        start=ln
        for j in range(ln-1,max(0,ln-14),-1):
            seg=lines[j-1]
            if re.search(r"(SELECT|INSERT\s+INTO|UPDATE|DELETE\s+FROM|LEFT\s+JOIN|JOIN)\s",seg,re.I) or ("`" in seg and TBL in "".join(lines[j-1:ln])):
                if re.search(r"(SELECT|INSERT|UPDATE|DELETE|JOIN)",seg,re.I): start=j
            if "`" in seg and seg.count("`")%2==1 and j<ln:  # 反引号开始
                start=j; break
        # SQL 块结束：从 start 向下找到闭合反引号或语句结束
        end=ln
        buf="".join(lines[start-1:end])
        # 扩展直到反引号成对 / 遇到明显语句结束
        for j in range(start,min(len(lines),start+18)):
            end=j
            buf="\n".join(lines[start-1:j])
            ticks=buf.count("`")
            if ticks>=2 and (ticks%2==0) and (buf.rstrip().endswith("`") or "`" in lines[j-1] and lines[j-1].rstrip().endswith("`")):
                break
            if ticks==0 and re.search(r"(SELECT|INSERT|UPDATE|DELETE)",buf,re.I) and lines[j-1].rstrip().endswith(("`",")")):
                break
        sql="\n".join(x.strip() for x in lines[start-1:end])
        # 动作判定（整块，不是单行）
        su=sql.upper()
        acts=[]
        for kw,act in [("INSERT INTO","INSERT"),("UPDATE ","UPDATE"),("DELETE FROM","DELETE"),("SELECT","SELECT"),("JOIN","JOIN/读取")]:
            if kw in su: acts.append(act)
        acts=list(dict.fromkeys(acts)) or ["引用/注释"]
        key=(owner(ln),tuple(acts),re.sub(r"\s+"," ",sql)[:200])
        if key in seen: continue
        seen.add(key)
        # 事务与代次守卫标记
        fn_lines="\n".join(lines[max(0,owner_start(funcs,owner(ln))-1):owner_end(funcs,owner(ln))])
        tx=bool(re.search(r"BEGIN\s+IMMEDIATE|db\.Begin|conn\.Begin|withTx|tx\s*:=",fn_lines,re.I))
        gen=bool(re.search(r"\b(gen|Gen|generation|cred_gen|policy_gen)\b",fn_lines))
        results.append({"file":path,"hit_line":ln,"func":owner(ln),"acts":acts,
                        "is_comment":is_comment,"tx":tx,"gen_guard":gen,
                        "sql":sql[:600]})
    return results

def owner_start(funcs,name):
    for f in funcs:
        if f["name"]==name: return f["start"]
    return 0
def owner_end(funcs,name):
    for f in funcs:
        if f["name"]==name: return f["end"]
    return 0

allr=[]
for p in FILES:
    allr+=analyze(p)

json.dump(allr,open(os.path.join(ROOT,"recovery-semantic.json"),"w",encoding="utf-8"),ensure_ascii=False,indent=1)

print(f"语义提取：{len(allr)} 个去重后的 SQL 语句/引用块（原 45 行命中）")
print("\n=== 按数据流分类 ===")
prod_read=[];prod_write=[];non_access=[]
for r in allr:
    # 分类以 SQL 动作列表为准，不以 is_comment 为准：
    # main.go:957 是 allowedMissingSourceTable 的代码白名单常量（is_comment=False，
    # acts=["引用/注释"]），不产生数据源读取，必须归入 non_access 而非 prod_read。
    if r["acts"]==["引用/注释"]: non_access.append(r)
    elif "INSERT" in r["acts"] or "UPDATE" in r["acts"] or "DELETE" in r["acts"]: prod_write.append(r)
    else: prod_read.append(r)
print(f"  生产写路径(INSERT/UPDATE/DELETE): {len(prod_write)}")
print(f"  读取路径(SELECT/JOIN): {len(prod_read)}")
print(f"  非访问口(注释/引用/代码白名单常量): {len(non_access)}")
print("\n=== 生产写路径明细（函数 | 动作 | tx | gen守卫 | 文件:行）===")
for r in sorted(prod_write,key=lambda x:(x["file"],x["hit_line"])):
    print(f"  {r['func']:28s} | {','.join(r['acts']):20s} | tx={int(r['tx'])} gen={int(r['gen_guard'])} | {r['file']}:{r['hit_line']}")
print("\n=== 读取路径明细 ===")
for r in sorted(prod_read,key=lambda x:(x["file"],x["hit_line"])):
    print(f"  {r['func']:28s} | {','.join(r['acts']):20s} | {r['file']}:{r['hit_line']}")
print("\n=== 非访问口（8 注释/引用 + 1 代码白名单常量）===")
for r in sorted(non_access,key=lambda x:(x["file"],x["hit_line"])):
    print(f"  {r['file']}:{r['hit_line']}")
