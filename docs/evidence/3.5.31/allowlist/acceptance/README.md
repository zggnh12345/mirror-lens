# 3.5.31 真机验收：官方 CDN allowlist（并入 3.5.31 版本）

权威轮次对应二进制 **commit=e7a1b85 / version=3.5.31**（性能修复与 allowlist 同属
一个版本；早前单独编版本号 3.5.32 的做法已废弃，原始件在 `archive/`）。

## 方法

- 两实例同一份生产库快照（`sqlite3 backup`，`integrity_check=ok`，96 源），同端口
  容器形态；`snapshot-proof.txt` 记录快照与跑后哈希，说明生产库未写。
- v31：`ghcr.io/zggnh12345/mirror-lens:3.5.30` 镜像 + 覆盖 `/usr/local/bin/mirror-lens`
  为本轮静态二进制（`bin-identity.txt`，INTERP=0）；端口 18080。
- v30：原样 3.5.30 镜像；端口 18081。
- **只走官方的确定性做法**：验收配置 `sources.enabled: false`（现成开关“关闭后只用
  主源”），候选源不参与路由；只改验收实例的 config，生产未改。
- cold/resume 用不同 tag，abort 8s；机器在本轮测量时空闲（未并发跑测试）。

## 结果（commit e7a1b85）

Docker Hub（`library/alpine`，cold 3.14 / resume 3.13）：

| 实例 | cold | resume | hit | CDN 跳日志 |
|---|---|---|---|---|
| 3.5.31 | 200 MISS 19872ms `digest_ok=true`（2 829 647B） | 200 RECOVER 30951ms `digest_ok=true` | 200 HIT 7ms | 2 条「按 CDN allowlist 放行」`source_id=0` `docker.io → production.cloudfront.docker.com` |
| 3.5.30 | **503 Service Unavailable** | — | — | 「拒绝」`docker.io → production.cloudfront.docker.com, empty_table` |

本轮两实例都只有官方源，所以是干净的同对象对照：同一 302、同一信任表位置，
3.5.30 在该跳失败关闭，3.5.31 放行并完成摘要校验。

GHCR（`ghcr.io/xtls/xray-core`，cold 1.8.23 / resume 1.8.22）：

| 实例 | 结果 | CDN 跳日志 |
|---|---|---|
| 3.5.31 | 放行决策已发生 4 次（13:43–13:47，`source_id=0`，`ghcr.io → pkg-containers.githubusercontent.com`），但上游随后 `http2: timeout awaiting response headers`，服务端 502（13:48:09，重试仍 502） | `v31-ghcr-allow-lines.txt` |
| 3.5.30 | 503 Service Unavailable | 「拒绝」`ghcr.io → pkg-containers.githubusercontent.com, empty_table` ×2 |

本轮 ghcr 端到端 200 没能复现，原因是**上游 CDN 侧无响应**（headers 超时），不是
allowlist 判定问题：同一时刻 v30 仍停在 `empty_table` 拒绝。allowlist 代码与上一轮
完全相同（该轮 `ghcr.io/xtls/xray-core:latest` 冷拉 200、40 237 739B、
`digest_ok=true`、28638ms，原件 `archive/647567c-round1/accept-v32-ghcr.json`；
该轮二进制是 647567c，与 e7a1b85 的 allowlist 代码相同，仅版本串不同）。

## 结论

- docker.io 条目：本轮端到端对照完整（200 vs 503），摘要一致。
- ghcr.io 条目：本轮证明“允许决策 + 只走官方路径”，端到端 200 由上一轮同代码
  二进制证明；本轮上游 headers 超时已如实归档，不当作产品失败或产品成功。
- 放行仅限两条精确 Host；同域兄弟主机、跨 Registry 借用、多跳未列 Host 的拒绝由
  具名单元测试覆盖。

## 文件

- `accept-v31-docker.json`、`accept-v31-ghcr-traceback.txt` — 本轮 v31 原始输出。
- `accept-v30-docker-traceback.txt`、`accept-v30-ghcr-traceback.txt` — 本轮 v30 503。
- `v31-allow-lines.txt`、`v31-ghcr-allow-lines.txt`、`v30-deny-lines.txt` — 日志原文。
- `bin-identity.txt`、`snapshot-proof.txt`、`method.txt`。
- `archive/647567c-round1/` — 早前以 3.5.32 名义做的第一轮（含 ghcr 200 原件）。
