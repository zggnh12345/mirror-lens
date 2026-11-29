#!/usr/bin/env python3
"""G5 隔离真实环境验收（3.5.26 候选）——通过真实 HTTP API + 独立 sqlite 连接。
覆盖 T12 / T3 / T10 / T11。不碰生产。"""
import json, urllib.request, urllib.error, http.cookiejar, sqlite3, os, sys, time

BASE="http://127.0.0.1:18080"
SUF=str(int(time.time()))
DB="/g5data/mirror-lens.db"
cj=http.cookiejar.CookieJar()
op=urllib.request.build_opener(urllib.request.HTTPCookieProcessor(cj))
CSRF={"v":""}

def req(method, path, body=None, want=None):
    data=json.dumps(body).encode() if body is not None else None
    headers={"Content-Type":"application/json"} if data else {}
    if method in ("POST","PUT","PATCH","DELETE") and CSRF["v"]:
        headers["X-CSRF-Token"]=CSRF["v"]
    r=urllib.request.Request(BASE+path, data=data, method=method, headers=headers)
    try:
        resp=op.open(r, timeout=10)
        code=resp.status; raw=resp.read().decode()
    except urllib.error.HTTPError as e:
        code=e.code; raw=e.read().decode()
    obj=None
    try: obj=json.loads(raw)
    except Exception: pass
    if want is not None and code!=want:
        raise AssertionError(f"{method} {path}: want {want} got {code} {raw[:200]}")
    return code, obj, raw

def db():
    c=sqlite3.connect(f"file:{DB}?mode=ro", uri=True)
    c.row_factory=sqlite3.Row
    return c

results=[]
def rec(name, ok, detail):
    results.append({"case":name,"ok":bool(ok),"detail":detail})
    print(("PASS " if ok else "FAIL ")+name+" :: "+detail, flush=True)

# 0. setup + login
req("POST","/api/setup",{"user":"g5user","pass":"g5pass-12345"})  # 首次或已设置
req("POST","/api/login",{"user":"g5user","pass":"g5pass-12345"},want=200)
code,me,raw=req("GET","/api/me",want=200)
CSRF["v"]=me.get("csrf","")
if not CSRF["v"]: raise AssertionError("/api/me 未返回 csrf: "+raw[:200])

def add_source(name, address, scheme="https"):
    code,obj,raw=req("POST","/api/sources",
        {"name":name,"endpoint":{"scheme":scheme,"address":address,"host":host}},want=201)
    # 兼容 200
    return obj

def find_id(name):
    c=db()
    rows=c.execute("select id,name,base_url,status,enabled,probe_at from sources where name=?",(name,)).fetchall()
    c.close()
    return [dict(r) for r in rows]

# ---- T12: 地址修改 API 回归矩阵 ----
# 12-1 地址变化
code,obj,raw=req("POST","/api/sources",{"name":"t12-"+SUF,"endpoint":{"scheme":"https","address":"old"+SUF+".example:443"}})
if code!=201 and code!=200: raise AssertionError("create t12-change: "+str(code)+" "+raw[:200])
ids=find_id("t12-"+SUF); sid=ids[0]["id"]
code,obj,raw=req("PATCH",f"/api/sources/{sid}",{"endpoint":{"scheme":"https","address":"new"+SUF+".example:443"}},want=200)
after=find_id("t12-"+SUF)[0]
rec("T12-address-changed", ("new"+SUF+".example") in after["base_url"], f"base_url={after['base_url']}")
# 12-2 地址无变化（Changed=false）——仍应 200，探针不重启
pa=after["probe_at"]
code,obj,raw=req("PATCH",f"/api/sources/{sid}",{"endpoint":{"scheme":"https","address":"new"+SUF+".example:443"}},want=200)
rec("T12-address-same", code==200, f"http={code} changed_flag={obj.get('changed') if isinstance(obj,dict) else 'n/a'}")
# 12-3 非法地址
code,obj,raw=req("PATCH",f"/api/sources/{sid}",{"endpoint":{"scheme":"https","address":"bad host with spaces"}})
rec("T12-address-invalid-rejected", code in (400,422), f"http={code} {raw[:100]}")
# 12-4 Source 不存在
code,obj,raw=req("PATCH","/api/sources/99999999",{"endpoint":{"scheme":"https","address":"x.example"}})
rec("T12-source-notfound", code==404, f"http={code}")
# 12-5 blocked + status=pending 显式请求应拒绝（R17-13）
# blocked 不能手动设置（API 正确拒绝）——直接 DB 置 blocked 模拟探测判定结果
_w=__import__("sqlite3").connect("/g5data/mirror-lens.db")
_w.execute("update sources set status='blocked' where id=?",(sid,)); _w.commit(); _w.close()
code,obj,raw=req("PATCH",f"/api/sources/{sid}",{"enabled":True,"status":"pending"})
st=find_id("t12-"+SUF)[0]["status"]
rec("T12-blocked-pending-rejected", st=="blocked" and code==400, f"status={st} http={code} {raw[:80]}")

# ---- T3: 全 Host policy 删除 ----
req("POST","/api/sources",{"name":"t3-"+SUF,"endpoint":{"scheme":"https","address":"multi"+SUF+".example:443"}})
sid3=find_id("t3-"+SUF)[0]["id"]
for host in ["docker.io","quay.io","gcr.io"]:
    req("POST",f"/api/sources/{sid3}/hosts",{"host":host,"primary_realm":"https://"+host},want=200)
for host,realm in [("docker.io","https://docker.io"),("ghcr.io","https://ghcr.io"),
                   ("quay.io","https://quay.io"),("gcr.io","https://gcr.io")]:
    code,obj,raw=req("PUT",f"/api/policies/{sid3}?host={host}",{"primary_realm":realm,"extra_realms":[]})
    if code not in (200,201): raise AssertionError(f"policy {host}: {code} {raw[:120]}")
c=db(); n_before=c.execute("select count(*) from source_realm_policy where source_id=?",(sid3,)).fetchone()[0]; c.close()
req("PATCH",f"/api/sources/{sid3}",{"endpoint":{"scheme":"https","address":"multi-new"+SUF+".example:443"}},want=200)
c=db()
n_after=c.execute("select count(*) from source_realm_policy where source_id=?",(sid3,)).fetchone()[0]
row3=c.execute("select probe_at,status from sources where id=?",(sid3,)).fetchone()
c.close()
rec("T3-all-policy-cleared", n_before>=4 and n_after==0, f"policy {n_before}->{n_after}")
rec("T12-probe-at-zero-on-change", row3["probe_at"]==0, f"probe_at={row3['probe_at']}")

# ---- T10: Foreign Host 恢复 ----
req("PUT",f"/api/policies/{sid3}?host=quay.io",{"primary_realm":"https://quay.io","extra_realms":[]},want=200)
c=db()
has_quay=c.execute("select count(*) from source_realm_policy where source_id=? and host='quay.io'",(sid3,)).fetchone()[0]
recs=c.execute("select scope,state,next_probe_at from registry_host_recovery where source_id=?",(sid3,)).fetchall()
c.close()
rec("T10-foreign-policy-restored", has_quay==1, f"quay policy rows={has_quay}")
rec("T10-recovery-probe-eligible", any(r["next_probe_at"] is not None and r["next_probe_at"]<=int(time.time())+5 for r in recs),
    "recovery="+json.dumps([dict(r) for r in recs])[:180])

# ---- T11: pending 统一唤醒 ----
req("PATCH",f"/api/sources/{sid3}",{"enabled":True,"status":"pending"},want=200)
c=db(); row11=c.execute("select status,probe_at from sources where id=?",(sid3,)).fetchone(); c.close()
rec("T11-pending-restored", row11["status"]=="pending", f"status={row11['status']}")
rec("T11-no-extra-probe_at-write", row11["probe_at"]==0, f"probe_at={row11['probe_at']}")

ok=sum(1 for r in results if r["ok"]); total=len(results)
out={"cases":results,"summary":{"passed":ok,"total":total,"verdict":"SIMULATED_PASS" if ok==total else "FAIL"}}
path="/g5data/g5-result.json"
open(path,"w").write(json.dumps(out,ensure_ascii=False,indent=2))
print("\nSUMMARY",out["summary"],flush=True)
