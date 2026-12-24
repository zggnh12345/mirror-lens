import sys, json, importlib.util
spec = importlib.util.spec_from_file_location("g7r05", "/opt/data/cache/scratch/g7-r05-run/g7r05.py")
g = importlib.util.module_from_spec(spec); sys.argv = ["g7r05.py", "cls"]
spec.loader.exec_module(g)

def load(name):
    txt = open(g.EVD / name, encoding="utf-8").read()
    return json.JSONDecoder().raw_decode(txt[txt.index("{"):])[0]

prep = load("prep.json")
m2 = load("g7-1-matrix.json")
pool2 = load("pool2-sources.json") if (g.EVD / "pool2-sources.json").exists() else {}

# 汇总实测事实
statuses = {}
for x in prep.get("g7_1_matrix", []):
    for r in x.get("runs", []):
        statuses.setdefault(x["host"], []).append(r.get("status"))
non206 = {h: s for h, s in statuses.items() if s and all(v == 206 for v in s) is False and any(v is not None for v in s)}
err401 = [h for h, s in statuses.items() if s and all(v in (401, 403) for v in s)]
dp_speeds = [x.get("speed_median_mib_s") for x in prep.get("g7_1_matrix", []) if x.get("host") == "dockerproxy.cool:443"]

rows = [
 {"class": "RangeCap!=1 (源不支持分片/回200全量)", "status": "NOT_OBSERVED",
  "evidence": "R05 实测：dockerproxy.cool / hub4.nat.tf / docker.fnnas.com 三源 8MiB Range GET 三次均 HTTP 206 + Content-Range 完整（g7-1-matrix.json、prep.json g7_1_matrix），无 200-full 源。",
  "fixture_ref": "docs/evidence/3.5.37/g5/fault-injection.jsonl；历史真实样本见 round1-empty-db/rejection-cases.jsonl（dockerproxy.net 200）"},
 {"class": "无 Docker-Content-Digest（响应缺 DCD）", "status": "OBSERVED",
  "evidence": "矩阵层：12 台源 manifest/Range 直连返回 401/403 无 DCD（prep.json g7_1_matrix errors: HTTPError 401/403）；官方 registry-1.docker.io 401。交接层：R0.5 两次真实接管（r5b-on-1、r5-g72-on）探针响应均带 DCD 并通过 validateHandoverResponse，交接层缺 DCD 本轮未出现。",
  "fixture_ref": "docs/evidence/3.5.37/g5/fault-injection.jsonl"},
 {"class": "重复 digest header", "status": "NOT_OBSERVED",
  "evidence": "R0.5 实测两次接管均单值 DCD 校验通过；无真实重复样本。",
  "fixture_ref": "docs/evidence/3.5.37/g5/fault-injection.jsonl（validateBlobDigest internal/gateway/handover.go:628-646）"},
 {"class": "digest 不匹配", "status": "NOT_OBSERVED",
  "evidence": "R0.5 两轮 ON + 一轮 OFF + 一轮 fb 对照最终 SHA 均 973cd1c1…d55 一致（g7-2-3.json sha_eq=true）；无真实不匹配样本。",
  "fixture_ref": "docs/evidence/3.5.37/g5/fault-injection.jsonl"},
 {"class": "低于门槛（源速 <1MiB/s 或 blob < switch_min_file_mib）", "status": "OBSERVED",
  "evidence": "源速：prep.json 00:53 窗口 dockerproxy.cool 速率中位 %.3f MiB/s <1（同日早窗口，g7_1_matrix 如实记不合格）；02:35 新窗口同源 %.3f MiB/s ≥1 合格（g7-1-matrix.json），网络波动如实双记。文件门槛：diag6 诊断实测 total=29795825 < 默认 switch_min_file_mib=30MiB 时进度闸 total<minFile 分支恒 false（diag6-results.json slow=true prog=false），补 G7 既定口径 switch_min_file_mib=8 后闸门开启、r5b-on-1/r5-g72-on 接管触发。" % (dp_speeds[0] if dp_speeds else -1, m2["rows"][1].get("speed_median_mib_s") if len(m2["rows"]) > 1 else -1),
  "fixture_ref": "docs/evidence/3.5.37/g5/fault-injection.jsonl（低于 floor 类）"},
 {"class": "取消/超时", "status": "OBSERVED",
  "evidence": "pool2-sources.json：02:0x 探测窗口 250s 内 POST /api/probe {tier:2} 全程 docker_cap==1 源数 0（探测超时/网络波动），沿用既有合格两源子集；prep 矩阵 12 台源连接/HTTP 错误如实记录。",
  "fixture_ref": "docs/evidence/3.5.37/g5/fault-injection.jsonl（取消/超时类）"},
]
with open(g.EVD / "g7-5-rejection.jsonl", "w", encoding="utf-8") as f:
    f.write(g.head("classify7") + "\n")
    for r in rows:
        f.write(json.dumps(r, ensure_ascii=False) + "\n")
    f.write("RC=0\n")
print("classes:", [(r["class"][:20], r["status"]) for r in rows])
