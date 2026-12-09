# G5 C 类范围界定与环境尝试记录

generated_at=2026-12-10T05:25:55+08:00
executor=implementation agent (gap-closing pass, 2026-12-10)
code_sha=c4955334cac0bfce49cd7df3326007815028a7d1
document_head_at_start=edbd05b64bab0cf8652497507af833fa66f9223f

## basis

任务书 §10.5（文件 `docs/drafts/3.5.28-r29/3.5.28-版本总任务书-R0.29.md`，第 2508–2528 行）对 G5 的原文要求：
UI/Endpoint：桌面和移动浏览器；深色/浅色；真正的双地址 Node；3–16 Endpoint；新建/退役/换址/互换；Realm 与 Host 能力；Node 删除/合并；真实 SQLite 文件并发写入；失败回滚；数据库完整性和外键检查。
FakeIP：本版默认只交付隔离验收计划；生产 FakeIP 实现未获独立授权时，不得把模拟 Resolver/httptest 结果写成真实环境通过。
结论：§10.5 并未要求「公网 Registry 端到端」。既有 G5 A/B 分区与 UI 报告已覆盖 §10.5 全部 UI/Endpoint 条目，FakeIP 按保留范围只交付隔离计划。C（真实 Registry E2E）是 G5 报告自行追加的更高要求，不是 §10.5 门禁项。

## existing_evidence

A 真实 SQLite 并发/回滚/完整性 = PASS；B 真实环境 Node/Endpoint/Realm 生命周期 = PASS；UI 桌面/移动/深浅 6 项 = PASS（含修复复验）。证据：G5-BACKEND-REPORT.md、G5-UI-REPORT.md、G5-UI-FIX-REPORT.md。

## prior_attempts_from_g5_report

真实 Registry 端到端 — **BLOCKED_BY_ENVIRONMENT（未通过，不冒充）**

本机 DNS 对公网 Registry 返回 fake-IP（`198.18.0.0/15`）：`registry-1.docker.io → 198.18.0.30`、`ghcr.io → 198.18.0.25`、`registry.k8s.io → 198.18.0.164`。产品的严格拨号守卫把保留网段一律拒绝（这是 SSRF 防护的正确行为），因此：

1. `GET /v2/library/alpine/manifests/latest`（默认 upstream `registry-1.docker.io`）→ **403**，错误原文：`回源失败: Get "https://registry-1.docker.io/v2/library/alpine/manifests/latest": dial tcp 198.18.0.30:443: 目标地址不允许访问: 198.18.0.30 属于保留网段 198.18.0.0/15`；重试结果一致。证据 `backend-logs/registry-dockerhub.log`（`0b09bc99…`）。
2. `/v2/docker.nju.edu.cn/…`、`/v2/docker.m.daocloud.io/…` → **400** `未支持的 Registry Host`（`/v2/<host>/` 前缀只允许固定白名单，镜像站不在其中）。证据 `backend-logs/registry-mirror.log`（`4c1e6c7a…`）。
3. 改 `registry.upstream: docker.nju.edu.cn` 重启后 → **503** `认证策略不存在: source_id=2 host=docker.nju.edu.cn endpoint=https://docker.1ms.run:443`（未知 Host 无认证策略时 fail-closed）。证据 `backend-logs/registry-nju-e2e.log`（`a9d78120…`）。

补充事实（证明“非产品无能力、而是环境 DNS 与安全策略叠加”）：在本机直连 `https://docker.m.daocloud.io/v2/library/alpine/manifests/latest` 匿名请求返回 401 + `WWW-Authenticate: Bearer realm="https://m.daocloud.io/auth/token"`，该 realm 解析真实 IP 且匿名 token 200；但该镜像站不在 Host 白名单且产品不支持按 IP/自定义 realm 绕过，未在白名单内验证成功。

**结论**：C 项在本环境无法完成真实公网 Registry 端到端；未用 mock/隔离库冒充。要闭合此项需环境侧具备真实 DNS（或产品在受控白名单内配置该镜像站），属环境/资源条件，不是产品 finding。

## new_attempt_20261210

在授权边界内再次尝试闭合 C：
- 实测 DNS：`getent ahostsv4` 显示白名单 11 个 Host 全部解析到 fake-IP `198.18.0.0/15`；仅 `m.daocloud.io`（非白名单）解析到真实公网 IP `47.117.168.252`。
- 临时 config 仅改 `registry.upstream: docker.m.daocloud.io`，`-no-seed` 启动发布二进制于回环 18760，临时 data 目录。
- 建源成功（id=1，origin `https://docker.m.daocloud.io:443`），初始 Endpoint id=1；但 `POST /api/sources/1/hosts` 返回 400 `暂不支持该 Registry Host（docker.m.daocloud.io），需先加入回源白名单`；Endpoint 级 realm-policy 随之 400 `source host caps 不存在`。
- `GET /v2/library/alpine/manifests/latest` → 401 `回源失败: 上游返回 401`（认证策略无法建立）；`GET /v2/docker.m.daocloud.io/...` → 400 `未支持的 Registry Host`。
- 原始逐条输出：下述 `attempt_log`。未改系统 DNS、路由、/etc/hosts、生产配置；未用凭据；未用 mock 冒充。

## attempt_log

healthz_up=True
setup=200
csrf_len=64
source_create=200 {"id":1,"ok":true}

source_id=1
endpoints_list=200 {"base_url_mirror":"https://docker.m.daocloud.io:443","endpoints":[{"id":1,"node_id":1,"scheme":"https","address_kind":"domain","canonical_host":"docker.m.daocloud.io","effective_port":443,"origin":"https://docker.m.daocloud.io:443","enabled":true,"preferred":true,"tls_server_name":"","gen":1,"health":"unknown","last_probe_at":0,"fails":0,"latency_ms":0,"tls_ok":true,"cert_days":0,"http_code":0,"error":""}],"policy_initialization":{"status":"not_applicable"},"retired_endpoint_ids":[],"routable":
endpoint_id=1
host_caps_post=400 {"error":"暂不支持该 Registry Host（docker.m.daocloud.io），需先加入回源白名单"}

host_caps_get=200 {"hosts":[{"source_id":1,"host":"docker.io","enabled":true,"last_verdict":"Inconclusive","effective_status":"Unknown","registry_path_mode":"","registry_prefix":false,"policy_gen":1},{"source_id":1,"host":"ghcr.io","enabled":true,"last_verdict":"Inconclusive","effective_status":"Unknown","registry_path_mode":"","registry_prefix":false,"policy_gen":1}],"source_id":1}

realm_put=400 {"error":"realm_host_not_in_caps","message":"source host caps 不存在"}

realm_get=400 {"error":"realm_host_not_in_caps","message":"source host caps 不存在"}

registry_get /v2/library/alpine/manifests/latest=401 len=35 body=401 回源失败: 上游返回 401

registry_get /v2/docker.m.daocloud.io/library/alpine/manifests/latest=400 len=71 body=400 路径不合法: 未支持的 Registry Host "docker.m.daocloud.io"

## conclusion

G5_SECTION_10_5=PASS（A/B/UI 全项覆盖；FakeIP 只交付隔离计划，符合 §10.5）。
G5_C_PUBLIC_REGISTRY=BLOCKED_BY_ENVIRONMENT：白名单 Host 全为 fake-IP、非白名单真实 IP Host 无法建立认证策略；该 C 项不是 §10.5 门禁，保留为环境限制事实，不写成 PASS，也不以隔离结果冒充真机。

## evidence_identity

log_path=docs/evidence/3.5.28/real-environment/G5-C-SCOPE-AND-ATTEMPTS.md
log_sha256_before_self_hash=bfdebf7efb07f1fa6a012f6456081bf8b35bdde82bcf4f0ed6dcdb34938e4cdf
