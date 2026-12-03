# G5 隔离双 Endpoint 验收（2026-12-02）

环境：本地 `ml-g5` 网络，一个 Node（lab source id=44）两个 Endpoint：

- 49：`https://lscr.io:443`，IPv4 198.51.100.11，证书 A（SAN `lscr.io` / `registry-a.test` / 198.51.100.11）。
- 50：`https://[2001:db8::12]:443`，IPv6 2001:db8::12，证书 B（SAN `registry-b.test` / 2001:DB8::12）。
- 两个 registry 内容不同：A manifest `sha256:e9a13c57…f012` / layer `sha256:59bc687c…18b0`；B manifest `sha256:820724ab…a85e` / layer `sha256:48166072…43ca`。
- Mirror Lens 使用 `mirror-lens-g5iso3`（HEAD `572c6ab` 前一轮的 EndpointMode 修复），配置 `probe.allow_private: true`、`probe.host_probe_repos.lscr.io: library/g5app`。

## 实测矩阵

| 场景 | 操作 | 结果 |
| --- | --- | --- |
| 双 Endpoint 同时正常 | 49 preferred | 新 tag v8 → A digest `e9a13c57…`，200 / 470B |
| 首选切换到 IPv6 Endpoint | 50 preferred | 新 tag v6 → B digest `820724ab…`，200 / 470B |
| Endpoint 中途失效 | 50 preferred，停止 g5-reg-b | 新 tag v9 → A digest，请求级回退成功，200 |
| Endpoint 独立健康 | B 停机后继续周期探测 | endpoint 50 连续 4 条 `ok=0`，`source_health_scope(endpoint_id=50,fails=4)`；endpoint 49 保持 `fails=0`，未被连带判死 |
| 失效后切回 | 50 不可用（fails≥阈值）且仍 preferred | 新 tag v10 → A digest（内容来自可用 Endpoint，不因 preferred 选坏 Endpoint） |
| Endpoint 恢复 | 重启 g5-reg-b，重置 50 的 scope 触发探测 | endpoint 50 新 check `ok=1,tls_ok=1,http_code=200`，scope `fails=0` |
| 恢复后首选 | 50 仍 preferred | 新 tag v11 → B digest `820724ab…`，200 |
| 独立票据/旧代次 | 单元级 | `TestRoundTicketEndpointIdentityAndStaleReject`、`TestT110_MergeInvalidatesActiveRound`、`TestT95/TestT98` PASS |
| 共识票数 | 单 Node 两 Endpoint | `TestT40_SameNodeMultiEndpointSingleConsensusVote`、`TestT49_RoundDenominatorIndependentOfEndpointCount` PASS；round 成员按 Node 去重 |
| 缓存 | 同逻辑 tag 跨 Endpoint | 未出现按 Endpoint 复制的缓存项；缓存身份仍是逻辑 Registry 路径，同 tag 跨端点 digest 一致时复用 |

## 重要实现修复

`572c6ab fix(3.5.27): endpoint-level probes bypass Registry Host validation and record native HTTP/TLS results (G5)`：

- Endpoint 级探测不再调用 `registryhost.Check` / `HostGenState`，IPv6 字面量 `2001:db8::12` 与显式端口不再被“Registry Host 不合法”拒绝。
- Endpoint 探测走匿名连通性 `/v2/`：401/403 记 auth，>=500 记 incomplete，传输/DNS/TLS 分别归类；不再把 Registry Host 能力结论冒充 Endpoint 健康。
- HTTP 码直接取本次 Endpoint 传输结果，不再按 Host 级 `Selected` 回填。
- 新增 `TestEndpointProbeIPHostDoesNotRequireRegistryCredentialGen`、`TestEndpointModeAcceptsIPLiteral`、`TestEndpointModeTransportFailureIsClassified`，`internal/probe` + `internal/runner` 全量 PASS。

## Endpoint 认证 Realm 差异（实测与边界）

启用 Basic 认证后，直接访问两个 Endpoint 的 `/v2/` 得到：

```
https://lscr.io:443/v2/         401 Basic realm="G5 Realm A"
https://[2001:db8::12]:443/v2/    401 Basic realm="G5 Realm B"
```

- 证书 A/B 同时保留 `gcr.io` / `lscr.io` / 各自 DNS+IP SAN，可分别终止 TLS。
- 但 Mirror Lens 的私有凭据只对代码 allowlist（`gcr.io`/`quay.io`）且 Official 源生效；本 G5 的 Node 是显式创建的非 Official Node，开启 Basic 后 Gateway 不注入该凭据，manifest 请求返回上游 401。为避免把“有认证就拉不到”当成 Realm 通过，已恢复匿名 Registry，并保留上面的真实 challenge 记录。
- Realm 不跨 Endpoint 共享目前由 `TestSourceRealmPolicyKeyedByEndpoint`、`TestTokenKeyIncludesEndpoint`、`TestHTTPDeniedWithoutEndpointGrant` 覆盖；不等同于隔离环境 Realm 端到端拉取 PASS。

## 未完成项

- **Endpoint 认证 Realm 不同的端到端拉取**：真实 challenge 已出现且不同，但非 Official Node 不注入 Basic 凭据，未完成认证条件下的 manifest/blob 拉取；Realm 差异只到协议层 + 单元级。
- 真实外部 Registry 的双 Endpoint 故障注入未做；本轮为本地受控 Registry，外部真实链路只有此前的 alpine 单 Endpoint 拉取。
- 因此 G5 记为 **PARTIAL**，不得标 PASS。

## 复现命令

```
docker stop g5-reg-b
docker run --rm --network ml-g5 -v <g5iso>:/w -w /w python:3.12-slim python fetchtag.py v9
# 期望 A digest
docker start g5-reg-b
# 删除 source 44 / endpoint 50 的 source_health_scope 触发下一轮探测
# 期望 checks(endpoint_id=50,ok=1,http_code=200)
```

## Realm 差异（Bearer）实测（2026-12-02 08:00）

为排除 Basic 凭据注入限制，改用两个独立 Token 服务，验证“不同 Endpoint 的 Realm 不共享”：

- Registry A `auth.token`：realm `https://lscr.io:5001/token`、service `registry-a`、issuer `g5-token-a`，JWT RS256，公钥证书 `token-a.crt`。
- Registry B `auth.token`：realm `https://[2001:db8::12]:5001/token`、service `registry-b`、issuer `g5-token-b`，另一把 RSA 密钥和证书。
- 真实 challenge：
  - `https://lscr.io:443/v2/` → `401 Bearer realm="https://lscr.io:5001/token",service="registry-a"`
  - `https://[2001:db8::12]:443/v2/` → `401 Bearer realm="https://[2001:db8::12]:5001/token",service="registry-b"`
- 各自 token 拉取各自 v11：
  - A：`200 sha256:e9a13c57d7fddbac2c8942c6d9e79920ddede86b7d7ca8625b32288e1e51f012`
  - B：`200 sha256:820724ab9d7765dda6e1fd1c61e89af015d2e1acabd27f618e688d70bbe6a85e`
- 交叉使用 token（A token 请求 B、B token 请求 A）均 `401`，证明 Realm/令牌未错误共享。
- Mirror Lens 在 `source_realm_policy` 分别配置两个 Realm 后，日志显示它确实分别向 `registry-a`/`registry-b` 申请了 `repository:library/g5app:pull` 的 token；说明 Realm 发现与按 Endpoint 取 token 的链路已打通。

仍未闭环：在双 Endpoint 都健康、preferred=B 的这次带认证实验中，Mirror Lens 最终返回的仍是 A 内容（已排除缓存：删除 `cache_entries` 后重取）。这不是 Realm 串用（交叉 token 已被 Registry 拒绝），而是 Endpoint 选择/竞速在“双 Realm 认证”场景下的最终内容选择仍需定位。因此 G5 继续记 **PARTIAL**，不标 PASS。

## Realm IPv6 规范化根因与修复（2026-12-02 09:14，commit 00358a2）

上节的“最终仍返回 A”已定位为 Realm 白名单规范化缺陷，不是 Endpoint 选择错误：

- B Endpoint 的策略行写入 `primary_realm=https://[2001:db8::12]:5001` 后，`store.normalizeRealm` 在 IP 分支返回 `"https://" + ep.Host()`，把 IPv6 写成无方括号的 `https://2001:db8::12`。
- 该值不是合法 URL；`v2auth.PolicySnapshot.Allows` 对白名单执行 `endpoint.Parse(allow)` 失败，按 fail-closed 跳过，B 的 `Bearer realm="https://[2001:db8::12]:5001/token"` 被拒绝。
- 结果：Mirror Lens 不向 B token 服务申请 token，B 匿名请求 401 后回退 A；A token 签发并 200，最终返回 A。DB 当时 B 行为 `primary_realm='https://[2001:db8::12]:5001'`，读回 canonical 为 `https://2001:db8::12`；诊断输出 `allows https://[2001:db8::12]:5001 => Realm 不在白名单`。
- 修复：`store.normalizeRealm` 统一输出带方括号的 IPv6 canonical origin（`https://[2001:db8::12]`），并兼容读回早期构建已落库的无方括号值；`v2auth.parseAllowedRealm` 对旧值做同样的严格兜底解析（仅 https、无 path/query、IPv6 字面量）。端口仍按冻结语义忽略，不改变 Realm 身份边界。
- 新增测试：`TestResolveTargetIPv6RealmMatchesChallenge`（含旧值兼容子用例）、`TestAllowsIPv6RealmCanonicalForms`、`realm_normalize_test` 的 IPv6 读写用例；`go test ./internal/store ./internal/v2auth -count=1` PASS。

修复后同一隔离环境（双 Endpoint 健康、双独立 Bearer Realm、preferred=B）实测：

```
preferred B + 清缓存:
v11 200 sha256:820724ab9d7765dda6e1fd1c61e89af015d2e1acabd27f618e688d70bbe6a85e 470
token service: issued service=registry-b scopes=[repository:library/g5app:pull]
registry-b: anonymous 401 -> authorized request -> 200 470

preferred A + 清缓存:
v11 200 sha256:e9a13c57d7fddbac2c8942c6d9e79920ddede86b7d7ca8625b32288e1e51f012 470

blob digest 验证（分别按 A/B digest 经 Mirror Lens 取回并本地 sha256）:
B 200 23 sha256:4816607251083fe0c2b0c1ac367613a775135c1b08e61f522a1fc3f61d0a43ca OK
A 200 23 sha256:59bc687c20d05a937f9c0b8df02d0a9add2c69761efc58629c2304d95f0c18b0 OK
```

策略行修复后为 endpoint 49 `primary=https://lscr.io:5001 extra=[]`、endpoint 50 `primary=https://[2001:db8::12]:5001 extra=[]`，`policy_gen=3`；各 Endpoint 只接受自己的 Realm。

结论：隔离环境 16.1 的 Realm 差异、内容不一致、preferred 选择、故障回退、独立健康、恢复切换、缓存身份与 blob 完整性均已实测闭环，G5 隔离环境记 **PASS**。

## 真实外部 Registry 16.2（2026-12-02 10:03）

已按真实公网 Docker Hub 完成双 Endpoint 故障注入与恢复，详见 `G5-REAL-EXTERNAL-20261202.md`：

- Source 47 `g5-real2`，base `https://registry-1.docker.io:443`；Endpoint 59/60 分别经两个 TCP 透传代理 `198.51.100.21`/`198.51.100.22` 访问真实 Docker Hub，TLS 不终止、内容不改写；运行时移除旧 `docker.io`/`registry-1.docker.io` hosts 别名，禁用竞争 Source 46。
- 仅 B、仅 A、双 Endpoint preferred=B 均 200，Docker Hub `library/alpine:3.20` index digest `sha256:d9e853e87e55526f6b2917df91a2115c36dd7c696a35be12163d44e6e2a4b6bc`（9226 B）。
- 停止 B 代理后清缓存请求仍 200（518.27 ms，A 回退）；重启 B 后清缓存请求 200（513.72 ms，恢复）。
- amd64 manifest `sha256:c64c687c...`（1023 B）；layer `sha256:25f1d6b1...`（3630321 B）经 Mirror Lens 取回，本地 sha256 与 digest 一致。
- 边界：端点故障通过停止 TCP 代理注入，不是 Docker Hub 真实宕机；真实 DNS/TLS/Bearer/manifest/blob 均来自公网 Docker Hub。

结论：G5 隔离 16.1 与真实外部 16.2 均已执行。**2026-12-03 复核修正：16.1 PASS；16.2 缺任务书要求的“明确授权测试 Registry”书面证据，且真实外部段未记录缓存 hit/miss，因此 G5 整体改记 BLOCKED，历史 PASS 结论被本节覆盖。** 生产发布仍未执行。

## 最终 16.2（2026-12-03，最终树）

已在最终发布提交 `0f5aad1` 的发布镜像上，用所有者自有 `ghcr.io/zggnh12345/mirror-lens` 完成 16.2，记录双 Endpoint、preferred、故障回退、恢复、缓存 MISS/HIT、manifest/blob digest；详见 `final-ghcr.md` 与 `final-ghcr-0f5aad1.log`。G5 最终记 **PASS_WITH_BOUNDARY**。


