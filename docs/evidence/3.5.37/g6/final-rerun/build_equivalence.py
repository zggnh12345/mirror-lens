#!/usr/bin/env python3
"""Build §8.4 equivalence.jsonl from switch-off harness outputs on both trees."""
import json
import re
from pathlib import Path

EV = Path("/opt/data/cache/scratch/ml-3.5.36/repo/docs/evidence/3.5.37/g6/final-rerun")
base = json.loads((EV / "equivalence-base.json").read_text())
cand = json.loads((EV / "equivalence-cand.json").read_text())


def g5_json(path):
    for line in path.read_text().splitlines():
        if "G5JSON:" in line:
            return json.loads(line.split("G5JSON:", 1)[1])
    raise RuntimeError("no G5JSON in " + str(path))


rb = g5_json(EV / "equivalence-resource-base.log")
rc = g5_json(EV / "equivalence-resource-cand.log")

items = [
    {
        "item": 1, "name": "Worker 数",
        "collection": "每请求 workers 并发峰值 + 常驻 Worker 数 (parFixture + mirror.maxCur/origin.maxCur; runtime.NumGoroutine 峰值快照)",
        "predicate": "两版峰值相等（差值=0），常驻数相等",
        "base": {"peak": base["workers"]["peak"], "residual": base["workers"]["residual"]},
        "cand": {"peak": cand["workers"]["peak"], "residual": cand["workers"]["residual"]},
        "pass": base["workers"] == cand["workers"],
    },
    {
        "item": 2, "name": "任务分配",
        "collection": "段→源映射序列（mirror.ranges + origin.ranges 按段序归一化）",
        "predicate": "映射序列逐项相等（同序同源）",
        "base": base["allocation"], "cand": cand["allocation"],
        "pass": base["allocation"] == cand["allocation"],
    },
    {
        "item": 3, "name": "错误分类",
        "collection": "注入错误集（429/5xx/超时/digest 不匹配/断连）各自归一化错误码；当前受控 fixture 注入 5xx 与断连(body/abort)",
        "predicate": "每类错误码逐项相等，无新增分类",
        "base": base["errors"], "cand": cand["errors"],
        "pass": base["errors"] == cand["errors"],
    },
    {
        "item": 4, "name": "资源回收",
        "collection": "§7.3 统一表：独立全新子进程 TestG5Runtime120MiBRealTCP，请求结束 2s 后 goroutine/FD/VmHWM；另附 P3 预核原始进程内 residual",
        "predicate": "三项均在 §7.3 阈值内（goroutine ±4、FD ±2、RSS VmHWM 增量 ≤64 MiB）且两版差在阈值带内",
        "base": {
            "goroutines_base": rb["goroutines_base"], "goroutines_end": rb["goroutines_end"],
            "goroutines_delta": rb["goroutines_end"] - rb["goroutines_base"],
            "fd_base": rb["fd_base"], "fd_end": rb["fd_end"],
            "fd_delta": rb["fd_end"] - rb["fd_base"],
            "hwm_before_kb": rb["hwm_before_kb"], "hwm_after_kb": rb["hwm_after_kb"],
            "hwm_delta_kb": rb["hwm_delta_kb"],
            "p3_harness_residual": base["resources"],
        },
        "cand": {
            "goroutines_base": rc["goroutines_base"], "goroutines_end": rc["goroutines_end"],
            "goroutines_delta": rc["goroutines_end"] - rc["goroutines_base"],
            "fd_base": rc["fd_base"], "fd_end": rc["fd_end"],
            "fd_delta": rc["fd_end"] - rc["fd_base"],
            "hwm_before_kb": rc["hwm_before_kb"], "hwm_after_kb": rc["hwm_after_kb"],
            "hwm_delta_kb": rc["hwm_delta_kb"],
            "p3_harness_residual": cand["resources"],
        },
        "pass": (
            abs(rb["goroutines_end"] - rb["goroutines_base"]) <= 4
            and abs(rc["goroutines_end"] - rc["goroutines_base"]) <= 4
            and abs((rc["goroutines_end"] - rc["goroutines_base"]) - (rb["goroutines_end"] - rb["goroutines_base"])) <= 4
            and abs(rb["fd_end"] - rb["fd_base"]) <= 2
            and abs(rc["fd_end"] - rc["fd_base"]) <= 2
            and abs((rc["fd_end"] - rc["fd_base"]) - (rb["fd_end"] - rb["fd_base"])) <= 2
            and rb["hwm_delta_kb"] <= 65536 and rc["hwm_delta_kb"] <= 65536
            and abs(rc["hwm_delta_kb"] - rb["hwm_delta_kb"]) <= 65536
        ),
    },
    {
        "item": 5, "name": "缓存命中与发布语义",
        "collection": "cache hit/miss 指标 + 发布对象长度/SHA-256/verified/blob_ok；整份校验失败不发布",
        "predicate": "命中判定逐请求相等；发布对象长度与 SHA-256 相等；整份校验失败不发布（两版同）",
        "base": base["publish"], "cand": cand["publish"],
        "extra": {"abort_published_base": base["abort"]["published"], "abort_published_cand": cand["abort"]["published"]},
        "pass": base["publish"] == cand["publish"] and base["abort"]["published"] == cand["abort"]["published"],
    },
    {
        "item": 6, "name": "Range 响应",
        "collection": "响应头 Content-Range/Content-Length/Accept-Ranges + 206/200 状态",
        "predicate": "头字段逐项相等，状态码相等",
        "base": base["range"], "cand": cand["range"],
        "pass": base["range"] == cand["range"],
    },
    {
        "item": 7, "name": "失败/断连语义",
        "collection": "断连后服务端收尾状态、字节连续性、是否重连/重试计数（failWriter 第一次写即失败）",
        "predicate": "收尾状态相等、已交付前缀连续、无多余重试",
        "base": base["abort"], "cand": cand["abort"],
        "pass": base["abort"] == cand["abort"],
    },
    {
        "item": 8, "name": "恢复进度一致",
        "collection": "中断后重启/续传的 rec.have / 已持久化前缀长度（checkpoint 后值；saveProgress 无 fsync 不推进口径同 §3.1）",
        "predicate": "恢复进度字节数相等",
        "base": base["recovery"], "cand": cand["recovery"],
        "pass": base["recovery"] == cand["recovery"],
    },
]

with open(EV / "equivalence.jsonl", "w") as f:
    for it in items:
        f.write(json.dumps(it, ensure_ascii=False) + "\n")
print("items:", len(items), "all_pass:", all(i["pass"] for i in items))
for i in items:
    print(f"  {i['item']} {i['name']}: {'PASS' if i['pass'] else 'FAIL'}")
