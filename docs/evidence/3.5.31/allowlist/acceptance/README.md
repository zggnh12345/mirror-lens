# 3.5.31 真机验收：官方 CDN allowlist

权威轮次对应二进制 **commit=691773f**（本轮代码 HEAD，含复核 F1–F5 修正；与 647567c
的差异只有注释/文档）。上一轮（647567c）原始件保留在 `round-647567c/`。

## 方法

- 两实例同一份生产库快照（`sqlite3 backup`，`integrity_check=ok`，96 源），同一配置。
- v32：`ghcr.io/zggnh12345/mirror-lens:3.5.30` 镜像 + 覆盖 `/usr/local/bin/mirror-lens`
  为 3.5.31 静态二进制（身份见 `bin-identity.txt`，sha256 `08242bda…`，INTERP=0）；端口 18080。
- v30：原样 3.5.30 镜像；端口 18081。
- 为让路由尽量落在官方 `source_id=0`，验收库删除 `sources` 行；但实例自带后台
  host-probe 会在约 30–60s 内重新发现候选源，**无法保证“无候选”**。因此判定不看
  “有没有候选”，只看逐跳日志：CDN 跳是否发生在官方路径、放行还是拒绝。
- cold/resume 用不同 tag，abort 8s。三份库哈希与状态分布见 `snapshot-proof.txt`
  （仍为第一轮导出；本轮库在第二、三轮之间又被探测改写过，故只作“同源”证明）。

## 结果（commit 691773f）

Docker Hub（`library/alpine`，cold 3.16 / resume 3.15）：

| 实例 | cold | cold 摘要 | resume | hit | CDN 跳日志 |
|---|---|---|---|---|---|
| 3.5.31 | 200 MISS 6061ms | `digest_ok=true` | 200 RECOVER 4092ms `digest_ok=true` | 200 HIT 7ms | 2 条「按 CDN allowlist 放行」`docker.io → production.cloudfront.docker.com` |
| 3.5.30 | 200 MISS 3970ms（经候选 `dockerproxy.net`） | `digest_ok=true` | 200 RECOVER 3995ms | 200 HIT 9ms | 同一分钟内 1 条「拒绝」`docker.io → production.cloudfront.docker.com, empty_table`，随后改由候选源完成 |

注：本轮 v30 在官方跳被拒后仍有候选可用，端到端成功——**差异在 CDN 跳本身**。
上一轮（647567c，候选尚未被重新发现）同一对象在 v30 上直接 503，见
`round-647567c/accept-v30-traceback.txt`。

GHCR（`ghcr.io/xtls/xray-core`，cold 1.8.24 / resume latest）：

| 实例 | cold | 摘要 | CDN 跳日志 |
|---|---|---|---|
| 3.5.31 | 200 MISS 11 017 953B / 11338ms | `digest_ok=true` | 「按 CDN allowlist 放行」`ghcr.io → pkg-containers.githubusercontent.com` |
| 3.5.30 | 503 Service Unavailable | — | 「拒绝」`ghcr.io → pkg-containers.githubusercontent.com, empty_table`，`回源失败 … redirect_target_untrusted` |

## 结论

同一个 blob、同一个上游 302、同一个信任表位置：3.5.30 在该跳失败关闭（有候选时
可由候选兜底，无候选时端到端 503），3.5.31 因条目精确命中而放行并完成校验。放行
仅发生在已批准的两个精确 Host；同域其它主机、跨 Registry、多跳未列 Host 的拒绝
能力由单元测试覆盖。

## 文件

- `accept-v32-docker.json`、`accept-v32-ghcr.json` — 全流程 JSON（含指标行）。
- `accept-v30-docker.json` — v30 docker 全流程；`accept-v30-ghcr-traceback.txt` — 503。
- `v32-allow-lines.txt`、`v32-ghcr-allow-lines.txt`、`v30-deny-lines.txt`、
  `v30-ghcr-fail-lines.txt` — 日志原文。
- `bin-identity.txt`、`snapshot-proof.txt`、`method.txt`。
- `round-647567c/` — 第一轮（含 v30 docker 503 的直接失败样本）。
