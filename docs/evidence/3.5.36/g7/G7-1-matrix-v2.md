# G7-1 源池矩阵 v2（R0.8 §14.1 第 1 项）

日期: 2026-12-21；源池: 生产 DB 只读副本 `g7c/snapshot.db`（retired=0, enabled=1，n=96）
方法: 逐源只读 GET manifest（Bearer + 401 挑战刷新）与 Blob Range GET（8 MiB × 3 轮，连接复用），`library/ubuntu:24.04`，amd64 层 `sha256:973cd1c1...`
证据: `source-matrix-v2.jsonl`（96 行）+ `.meta.json`；脚本 `scratch/g7_probe_matrix_v2.py`

## 状态计数（v2，修复挑战解析后）

| 状态 | n | 含义 |
|---|---|---|
| MEASURED | 2 | 3 轮全 206 且满 8 MiB |
| MEASURED_SLOW_CAP | 10 | 达到 20s/轮上限 |
| MEASURED_PARTIAL | 5 | 部分轮 206/200 |
| MANIFEST_FAIL | 28 | manifest 非 200 |
| MANIFEST_ERROR | 32 | 请求异常 |
| SKIPPED_NON_DOCKER_KIND | 18 | ghcr/github/gcr 等非 docker |
| BLOB_FAIL | 1 | blob 拉取失败 |

- digest_match=14；重定向链非空 6；`range_cap_db` 分布 {-1:74, 1:12, 0:10}
- 重定向链/DB 字段（`range_cap_db`/`preferred_db`/`manifest_redirect_chain`）v2 全量补齐 ✓

## 修复记录

`pending_scope` 原实现正则 `Bearer\s+([^,]+)` 只捕获到第一个逗号前，丢失 `service`/`scope`，导致 token 端点返回 401「专属域名获取失败」→ 全量 manifest 401。改为 `Bearer\s+(.*)`（RE.S）解析全部字段后重跑，单源验证 id=2: 206/200、digest_match=true。此修复只影响本证据脚本（scratch），不涉及产品代码。

**G7-1 判定: PASS**（v2 全量完成，字段齐全，脱敏合规：无 userinfo/query，签名段哈希化规则见 meta.json redaction_rule）
