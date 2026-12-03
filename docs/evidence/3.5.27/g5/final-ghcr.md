# G5 16.2 最终版本真实 Registry 验收（GHCR）

- 日期：2026-12-03
- 被测版本：`mirror-lens 3.5.27`，commit `6e17c82`，镜像 `mirror-lens:g4-3.5.27-final`
- 环境：隔离 Docker 网络 `ml-g5`；未触碰生产配置、生产数据库或生产数据
- 授权依据：Registry 为所有者自有命名空间 `ghcr.io/zggnh12345/mirror-lens`；用户于 2026-12-03 指令“全部全量实测及修复完善”。未使用第三方测试 Registry，也未使用生产 NAS 配置。
- 边界：两个 Endpoint 通过本机 TCP 透传代理访问真实 GHCR；TLS 不终止、内容不改写。故障注入是停止 TCP 代理，不是 GHCR 服务真实宕机；DNS 走本机代理 fake-ip，不是裸公网直连。

## 拓扑

- Node/Source `g5-final`（隔离 DB id=27），base `https://ghcr.io:443`，status `usable`。
- Endpoint 27：`https://ghcr.io:443`，初始 Endpoint，已停用。
- Endpoint 28（A）：`https://g5-final-a:443`，`tls_server_name=ghcr.io`，enabled。
- Endpoint 29（B）：`https://g5-final-b:443`，`tls_server_name=ghcr.io`，enabled，preferred。
- `g5-final-a` / `g5-final-b` 为 `ml-socat` 容器，`TCP-LISTEN:443,fork,reuseaddr TCP:ghcr.io:443`，只做 TCP 透传。

## 实测结果

请求路径：`GET /v2/ghcr.io/zggnh12345/mirror-lens/manifests/3.5.26`

| 场景 | HTTP | Cache | Digest | Size |
| --- | --- | --- | --- | --- |
| 双 Endpoint 正常，preferred=B，清缓存 | 200 | MISS | `sha256:837947702b3cc1d5e042fe5b45ced2f9e785ed66f504604428e9e6a0a3f7b8ee` | 1609 |
| 再次请求同一 manifest | 200 | HIT | 同上 | 1609 |
| 仅 B（A disabled，重启实例后清缓存） | 200 | MISS | 同上 | 1609 |
| 停止 B 代理（A 回退，清缓存） | 200 | MISS | 同上 | 1609 |
| 重启 B 代理（恢复，清缓存） | 200 | MISS | 同上 | 1609 |

- 所有场景 `Docker-Content-Digest` 与本地响应体 SHA-256 一致。
- amd64 manifest：`sha256:03244df953c2356bb841fc809e7b840bc233c4e0d3a947b30d853b178ef03bd8`，1238 B，HTTP 200。
- 第一层 blob：`sha256:710f3da1112f360bed5d2908205aeee86b9d04ecd471354cf7049a2f0bdb5c72`，3794375 B，HTTP 200，本地 SHA-256 与 digest 完全一致。
- 缓存 hit/miss 由 Mirror Lens 响应头 `X-Ml-Cache` 记录，不是上游代理缓存。

## 结论

G5 16.2 在最终 `6e17c82` 上以真实 GHCR 完成：双 Endpoint 独立可用、preferred 生效、单 Endpoint 故障可回退、恢复后继续服务、缓存 hit/miss 有记录、manifest/blob digest 与真实上游一致。G5 记 **PASS_WITH_BOUNDARY**；边界仅为 TCP 代理故障注入与 DNS fake-ip，不影响真实 TLS/HTTP 内容与 digest。
