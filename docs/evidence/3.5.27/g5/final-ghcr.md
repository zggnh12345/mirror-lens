# G5 16.2 最终版本真实 Registry 验收（GHCR）

- 日期：2026-12-03
- 被测版本：`mirror-lens 3.5.27`，commit `0f5aad11cda67123a65c9308903eb5fce09ea913`，镜像 `ghcr.io/zggnh12345/mirror-lens:3.5.27`
- 镜像 ID：`sha256:9aa0f7728b72b3002449ccafabf4132817aa287d55d7f719e0d053c1e6d160cd`
- Index digest：`sha256:fada5827e650990efd226ccfbaf1839cab55714e64616c5349f410d920105d58`
- 环境：隔离 Docker 网络 `ml-g5`；应用容器 `g5-final-mirror`，数据卷 `g5f-data`；未触碰生产配置、生产数据库或生产数据
- 授权依据：用户于 2026-12-03 明确授权：“授权使用 ghcr.io/zggnh12345/mirror-lens 作为测试 Registry。”Registry 为所有者自有命名空间。未使用第三方测试 Registry，也未使用生产 NAS 配置。
- 边界：两个 Endpoint 通过本机 TCP 透传代理访问真实 GHCR；TLS 不终止、内容不改写。故障注入是停止 TCP 代理，不是 GHCR 服务真实宕机；DNS 走本机代理 fake-ip，不是裸公网直连。

## §16.2 链路原始记录（2026-12-03）

```text
$ getent hosts ghcr.io
fc00::6d          ghcr.io  ghcr.io

$ curl -sS -D - -o /dev/null --max-time 20 https://ghcr.io/v2/
HTTP/2 401
content-type: application/json
docker-distribution-api-version: registry/2.0
strict-transport-security: max-age=63072000; includeSubDomains; preload
www-authenticate: Bearer realm="https://ghcr.io/token",service="ghcr.io",scope="repository:user/image:pull"
date: Thu, 03 Dec 2026 00:13:40 GMT
content-length: 73
x-github-request-id: A070:BE892:852A:13CBC:6B10B433
x-github-edge-region: koreacentral

$ echo | openssl s_client -connect ghcr.io:443 -servername ghcr.io | openssl x509 -noout -subject -issuer -dates -ext subjectAltName
subject=CN=*.ghcr.io
issuer=C=GB, O=Sectigo Limited, CN=Sectigo Public Server Authentication CA DV R36
notBefore=Oct  8 00:00:00 2026 GMT
notAfter=Jan  5 23:59:59 2027 GMT
X509v3 Subject Alternative Name:
    DNS:*.ghcr.io, DNS:ghcr.io
```

说明：DNS 与拨号目标为 `fc00::6d`（IPv6 fake-ip），由本机出口代理转发；这是经代理访问真实 GHCR，不是裸公网直连。TLS 证书链、Bearer Challenge、manifest/blob digest 均来自真实 GHCR。

## 拓扑

- Node/Source `g5-final`（隔离 DB id=41），base `https://ghcr.io:443`。
- Endpoint 41：`https://ghcr.io:443`，初始 Endpoint，已停用。
- Endpoint 42（A）：`https://g5-final-a:443`，`tls_server_name=ghcr.io`，enabled。
- Endpoint 43（B）：`https://g5-final-b:443`，`tls_server_name=ghcr.io`，enabled，preferred。
- `g5-final-a` / `g5-final-b` 为 `ml-socat:g5final` 容器，`TCP-LISTEN:443,fork,reuseaddr TCP:ghcr.io:443`，只做 TCP 透传。
- 测试实例直接使用发布镜像 `ghcr.io/zggnh12345/mirror-lens:3.5.27`（commit `0f5aad1`），不是 3.5.26 或 `6e17c82` 旧镜像。

## 实测结果

请求路径：`GET /v2/ghcr.io/zggnh12345/mirror-lens/manifests/3.5.26`

| 场景 | HTTP | Cache | Digest | Size |
| --- | --- | --- | --- | --- |
| 双 Endpoint 正常，preferred=B，清缓存首次 | 200 | MISS | `sha256:837947702b3cc1d5e042fe5b45ced2f9e785ed66f504604428e9e6a0a3f7b8ee` | 1609 |
| 再次请求同一 manifest | 200 | HIT | 同上 | 1609 |
| 停止 B 代理（B enabled/preferred，A 回退，清缓存） | 200 | MISS | 同上 | 1609 |
| 重启 B 代理（恢复，清缓存） | 200 | MISS | 同上 | 1609 |
| 仅 A（B disabled，清缓存） | 200 | MISS | 同上 | 1609 |
| 仅 B（A disabled，清缓存） | 200 | MISS | 同上 | 1609 |

- 所有场景 `Docker-Content-Digest` 与本地响应体 SHA-256 一致。
- amd64 manifest：`sha256:03244df953c2356bb841fc809e7b840bc233c4e0d3a947b30d853b178ef03bd8`，1238 B，HTTP 200。
- 第一层 blob：`sha256:710f3da1112f360bed5d2908205aeee86b9d04ecd471354cf7049a2f0bdb5c72`，3794375 B，HTTP 200，本地 SHA-256 与 digest 完全一致。
- 缓存 hit/miss 由 Mirror Lens 响应头 `X-ML-Cache` 记录，不是上游代理缓存。
- 原始阶段输出：`docs/evidence/3.5.27/g5/final-ghcr-0f5aad1.log`。

## 结论

G5 16.2 在最终发布提交 `0f5aad1` 的发布镜像上以真实 GHCR 完成：双 Endpoint 独立可用、preferred 生效、单 Endpoint 故障可回退、恢复后继续服务、缓存 hit/miss 有记录、manifest/blob digest 与真实上游一致。G5 记 **PASS_WITH_BOUNDARY**；边界仅为 TCP 代理故障注入与 DNS fake-ip，不影响真实 TLS/HTTP 内容与 digest。
