# G5 真实外部 Registry 双 Endpoint 故障注入与恢复证据（2026-12-02）

环境：隔离 lab `ml-g5` 中的 `g5-mirror`（3.5.27，commit `00358a2`），上游为真实公网 Docker Hub。
隔离 DB，未触碰生产配置、生产数据库或生产数据。

## 目标与拓扑

- Source `g5-real2`（隔离 DB id=47），base `https://registry-1.docker.io:443`，host `registry-1.docker.io`。
- Endpoint 59 = `https://172.30.5.21:443`，`tls_server_name=registry-1.docker.io`，经 `g5-real-a` TCP 代理直连真实 Docker Hub `198.18.0.14:443`（TLS 透传）。
- Endpoint 60 = `https://172.30.5.22:443`，`tls_server_name=registry-1.docker.io`，经 `g5-real-b` TCP 代理直连同一真实 Docker Hub。
- 代理仅做 TCP 透传，不终止 TLS、不改写内容；真实 DNS、TLS 证书、Bearer Challenge、manifest/blob 均来自 Docker Hub。
- 运行时 `/etc/hosts` 已移除旧的 `docker.io`/`registry-1.docker.io -> 172.30.5.11` 隔离别名，确保走真实公网。
- Source 46（早期 `g5-real`）已禁用，避免同 host 竞争干扰本组证据。

## 双 Endpoint 独立可用

清空 `library/alpine` 相关缓存后，经 Mirror Lens 请求
`/v2/registry-1.docker.io/library/alpine/manifests/3.20`：

| 场景 | HTTP | Digest | 耗时 |
|---|---|---|---|
| 仅 Endpoint 60（B，preferred） | 200 | `sha256:d9e853e87e55526f6b2917df91a2115c36dd7c696a35be12163d44e6e2a4b6bc` | 511.57 ms |
| 仅 Endpoint 59（A） | 200 | 同上 | 571.41 ms |
| 双 Endpoint，preferred=B | 200 | 同上 | 519.77 ms |

`d9e853e8...` 为 Docker Hub `library/alpine:3.20` 多架构 index 的真实 digest，大小 9226 bytes。

## 故障注入与回退

1. 双 Endpoint 均启用、preferred=B，清缓存请求：200，519.77 ms。
2. 停止 `g5-real-b`（Endpoint 60 网络不可达），再次清缓存请求：200，518.27 ms，digest 不变，由 Endpoint 59/A 提供。
3. 重启 `g5-real-b`，清缓存请求：200，513.72 ms，digest 不变，端到端恢复。

冷请求耗时包含真实外网 TLS 握手与 Bearer token 获取；故障回退未出现 5xx。

## Blob 真实回源校验

在双 Endpoint 正常状态下，按 index → amd64 manifest → layer 逐级取回：

- index：`sha256:d9e853e87e55526f6b2917df91a2115c36dd7c696a35be12163d44e6e2a4b6bc`（9226 B）
- amd64 manifest：`sha256:c64c687cbea9300178b30c95835354e34c4e4febc4badfe27102879de0483b5e`（1023 B）
- layer：`sha256:25f1d6b1951ac8eb3740558fe94cb83d377bdadf95fd9f98b50d2e1b96130471`（3630321 B）
- 经 Mirror Lens 取回 blob：HTTP 200，3630321 B，本地 SHA-256 与 layer digest 完全一致，耗时 3896.06 ms。

## 结论

- 任务书 16.2 的“真实外部 Registry 双 Endpoint 故障注入与恢复”已在本隔离 lab 中按真实公网 Docker Hub 完成：双 Endpoint 独立可用、preferred 生效、单 Endpoint 故障可回退、恢复后继续服务、manifest 与 blob digest 均与真实上游一致。
- 该证据使用真实外部网络与真实 Registry，但端点故障通过停止 TCP 代理注入，不是 Docker Hub 侧真实宕机；README/发布说明必须如实注明此边界。
- 生产发布仍未执行。
