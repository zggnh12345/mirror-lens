# 3.5.28 G0 Redirect Trust / Allowlist 取证

> **C3 运行时状态（2026-12-07）**：已实现 `internal/redirecttrust`，生产表 0 条（**3.5.31 起为 2 条已批准条目，见 §5**）；官方 `SourceID=0` 的 B 类跨 Origin 空表 fail closed；两路独立复核 `PASS`，`R-06` 已在 C3 范围 `CLOSED`（C/External 未接线）。本文件仍是 G0 取证记录，不是运行时配置源；批准条目只能改 `internal/redirecttrust/table.go` 并附证据。

| 项目 | 值 |
|---|---|
| 代码基线 | `a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8` |
| 取证 HEAD | `d50bbcd7aada0b36bf49430a341a9ff9a5699a9e` |
| 任务书 | `docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md` |
| 任务书 Git Blob | `f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb` |
| 审查范围 | 重定向信任/allowlist 相关：`internal/gateway/gateway.go`、`internal/gateway/registryauth.go`、`internal/v2auth/identity.go`、`internal/registryhost/registryhost.go`、`internal/config/*`、`internal/secret/*`、全部测试中的重定向 Host |
| 方法 | 只读检索与静态审查：搜索 allowlist/CDN/外部 Host 相关符号、配置键与测试夹具；不虚构域名；无证据的 CDN 条目一律标 UNVERIFIED |
| 限制 | 未抓取真实 302 链；未连接真实 CDN；基线运行时没有 Redirect allowlist 模块，因此下表条目来自代码与测试，不代表生产可用清单 |
| 作者 | Hermes G0 subagent |
| 生成日期 | 2026-12-06 |

## 1. 结论表（运行时 Redirect trust allowlist 现状）

| 编号 | 结论 | 状态 | 证据 |
|---|---|---|---|
| C-01 | 不存在 Redirect trust allowlist 运行时数据结构；没有 `(scope, source_id, logical_host, kind)` 维度 | **CONTRADICTION**（P1） | 全仓库无该符号/结构；`internal/gateway/gateway.go:688-710` 只按 `cdn` 布尔值选规则 |
| C-02 | 没有 CDN 与外部两类 allowlist 的分离实现 | **CONTRADICTION** | `internal/v2auth/identity.go:200-207` 只有 `RedirectRegistry/RedirectToken/RedirectCDN` |
| C-03 | 没有任何“按初始 `LogicalHost` 选择 allowlist”的代码 | **UNVERIFIED / 缺失** | `internal/gateway/gateway.go:688-710`、`:717-749` 不读取 LogicalHost 做 allowlist 匹配 |
| C-04 | Blob 重定向目标不是 fail closed：`cdn=true` 时不复检策略，也不查 allowlist；只要 HTTPS + GET/HEAD 即放行 | **CONTRADICTION** | `internal/v2auth/identity.go:274-281`；`internal/gateway/gateway.go:704-709` |
| C-05 | `internal/registryhost` 的 Host 白名单是**回源准入**名单，不是 Redirect allowlist，且在 `CheckRedirect` 中未被调用 | **CONFIRMED**（用途区分） | `internal/registryhost/registryhost.go:16-20`、`:137-166`；`internal/gateway/gateway.go:284-292`；`internal/adapter/registryadapter/registry.go:80` |
| C-06 | `registryhost.Match` 支持 `*.pkg.dev` 后缀匹配，但只用于 hostprobe/多 Origin，不参与重定向 | **CONFIRMED** | `internal/registryhost/registryhost.go:137-152`；`internal/runner/hostprobe.go:412` |
| C-07 | 重定向目标没有 443-only/port 校验、没有 IP 字面量拒绝、没有 IDNA 规范化/去尾点、没有 exact/suffix 匹配实现 | **CONTRADICTION**（P2） | `internal/v2auth/identity.go:246-257`、`:274-281` 只校验 method/scheme/userinfo/hop |

## 2. 运行时 Redirect allowlist 实际条目（0 条）

以下表格按要求列出字段，但当前**没有任何一条可作为运行时 Redirect 信任条目**：

| logical_host | kind | host_pattern | match_type | 证据来源 | 证据时间 | 对应测试用例 | 状态 |
|---|---|---|---|---|---|---|---|
| — | — | — | — | 运行时不存在该数据结构 | 2026-12-06 | — | **不存在（0 条）** |

依据：

- `internal/gateway/gateway.go:688-710` 是唯一的重定向 Host 处理点，不读取任何 allowlist。
- `internal/gateway/gateway.go:756-823` 的 `withRegistryPolicy()` 只解析策略，不做 Host 信任匹配。
- `internal/config` 中没有 CDN/外部重定向 allowlist 配置键（检索 `internal/config` 无相关命中）。

结论：没有证据支持任何 CDN Host；按任务书要求，allowlist 必须保持空并 fail closed。基线不满足 fail closed，见发现 R-06（P1）。

## 3. 候选/测试占位条目（全部 UNVERIFIED，禁止进入运行时）

下表列出测试代码中出现的重定向 Host。它们只是夹具，**不是证据**，也不得据此虚构生产条目。

| logical_host | kind | host_pattern | match_type | 证据来源 | 证据时间 | 对应测试用例 | 状态 |
|---|---|---|---|---|---|---|---|
| `quay.io` | cdn | `cdn.example` | exact | `internal/v2auth/identity_test.go:146-160`、`internal/gateway/redirect_policy_test.go:126-140` | 2026-12-06（静态取证） | `TestRedirectCDNRules`、`TestApplyRedirectPolicyCDN` | **UNVERIFIED**：测试占位，无真实 CDN 证据 |
| `quay.io` | external | `evil.example` | exact | `internal/gateway/privateauth_test.go:586`、`internal/gateway/registryauth_test.go:99,104` | 2026-12-06（静态取证） | `TestPrivateAuthNoReauthAfterCrossHostRedirect` | **UNVERIFIED**：测试占位，恶意目标样例 |
| `registry.example` | external | `mirror.example` | exact | `internal/gateway/redirect_policy_test.go:160-172` | 2026-12-06（静态取证） | `TestApplyRedirectPolicyRegistryCrossHostStripsAuth` | **UNVERIFIED**：测试占位，跨 Host 样例 |
| `registry.gitlab.com` | external | `evil.example` | exact | `internal/gateway/registryauth_test.go:95-118` | 2026-12-06（静态取证） | `TestBearerTransportRejectsUntrustedRealm` | **UNVERIFIED**：测试占位，Realm 拒绝样例 |

任何一条在拿到真实重定向链/响应样本之前，都不得写入运行时 allowlist。

## 4. 既有 Host 白名单（对照：非 Redirect allowlist）

`internal/registryhost/registryhost.go:16-20` 的 `defaultHosts` 是回源准入名单，共 11 条。它们**不是** Redirect trust 条目，不能用来放行 Blob 重定向到外部 Host。

| logical_host | kind | host_pattern | match_type | 证据来源 | 证据时间 | 对应测试用例 | 状态 |
|---|---|---|---|---|---|---|---|
| `docker.io` | N/A（source ingress） | `docker.io` | exact | `internal/registryhost/registryhost.go:16` | 2026-12-06 | `internal/registryhost` 相关匹配用例 | 非重定向条目 |
| `registry-1.docker.io` | N/A（source ingress） | `registry-1.docker.io` | exact | `internal/registryhost/registryhost.go:16` | 2026-12-06 | 同上 | 非重定向条目 |
| `ghcr.io` | N/A（source ingress） | `ghcr.io` | exact | `internal/registryhost/registryhost.go:17` | 2026-12-06 | 同上 | 非重定向条目 |
| `quay.io` | N/A（source ingress） | `quay.io` | exact | `internal/registryhost/registryhost.go:17` | 2026-12-06 | 同上 | 非重定向条目 |
| `gcr.io` | N/A（source ingress） | `gcr.io` | exact | `internal/registryhost/registryhost.go:17` | 2026-12-06 | 同上 | 非重定向条目 |
| `registry.k8s.io` | N/A（source ingress） | `registry.k8s.io` | exact | `internal/registryhost/registryhost.go:18` | 2026-12-06 | 同上 | 非重定向条目 |
| `mcr.microsoft.com` | N/A（source ingress） | `mcr.microsoft.com` | exact | `internal/registryhost/registryhost.go:18` | 2026-12-06 | 同上 | 非重定向条目 |
| `lscr.io` | N/A（source ingress） | `lscr.io` | exact | `internal/registryhost/registryhost.go:18` | 2026-12-06 | 同上 | 非重定向条目 |
| `registry.gitlab.com` | N/A（source ingress） | `registry.gitlab.com` | exact | `internal/registryhost/registryhost.go:19` | 2026-12-06 | 同上 | 非重定向条目 |
| `public.ecr.aws` | N/A（source ingress） | `public.ecr.aws` | exact | `internal/registryhost/registryhost.go:19` | 2026-12-06 | 同上 | 非重定向条目 |
| `cgr.dev` | N/A（source ingress） | `cgr.dev` | exact | `internal/registryhost/registryhost.go:20` | 2026-12-06 | 同上 | 非重定向条目 |

用途证据：`internal/adapter/registryadapter/registry.go:80` 在回源准入时调用 `registryhost.Allowed()`；`internal/gateway/gateway.go:284-292` 的 `CheckRedirect` 不调用它。

## 5. 匹配流水线现状

任务书要求的匹配流水线（`docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md:1601-1610`）与基线对照：

| 步骤 | 基线是否实现 | 证据 |
|---|---|---|
| 1. 仅 GET/HEAD | 是（CDN 分支） | `internal/v2auth/identity.go:274-281` |
| 2. 仅 HTTPS | 是（CDN/Registry 分支拒绝降级） | `internal/v2auth/identity.go:254-281` |
| 3. 仅 443 | **否**；允许任意非默认端口 | `internal/v2auth/identity.go:274-281` 未校验 `u.Port()` |
| 4. 拒绝 IP 字面量 | **否**；只有 SafeHTTP 连接层的公网/私有网段判断 | `internal/v2auth/identity.go:246-257`；`internal/safehttp/safehttp.go:64-66`、`:306-310` |
| 5. 无 path/credential | 部分：拒绝 userinfo；不校验 path/query | `internal/v2auth/identity.go:243-245` |
| 6. exact/suffix allowlist | **否** | `internal/gateway/gateway.go:688-710` 无匹配逻辑；`registryhost.Match` 仅用于 hostprobe（`internal/registryhost/registryhost.go:137-152`） |
| 7. 未匹配则拒绝 | **否** | Blob 路径不匹配即放行；非 Blob 路径改为“解析不到策略才拒绝” |

## 6. 发现清单（本文件新增）

### P1

| 编号 | 发现 | 证据 | 影响 |
|---|---|---|---|
| R-06 | 运行时不存在 `(scope, source_id, logical_host, kind)` Redirect trust allowlist，没有 CDN/外部分离，也没有 fail closed 门槛；Blob 重定向对任意 HTTPS Host 放行 | `internal/gateway/gateway.go:688-710`、`:1613-1615`；`internal/v2auth/identity.go:274-281` | 无法把真实 CDN Host 与恶意外部 Host 区分；无证据条目也得不到“拒绝”；`registryhost` 白名单被误当作信任依据时会失效 |

### P2

| 编号 | 发现 | 证据 | 影响 |
|---|---|---|---|
| R-09 | 目标规范化/匹配流水线缺失：无 443-only、无 IP 字面量拒绝、无 IDNA/去尾点、无 exact/suffix 匹配；只有 scheme/method/userinfo/hop 检查 | `internal/v2auth/identity.go:243-281`；`internal/registryhost/registryhost.go:137-152` | 重定向目标规范化规则与任务书不一致；引入 allowlist 后容易出现精确匹配歧义 |

## 7. 限制

- 本文件不虚构任何 CDN 域名；表 3 的条目全部来自测试夹具并标记 UNVERIFIED。
- 未执行真实重定向链抓包；没有可用于放行的 CDN 证据。
- G0 只做取证，不实现 allowlist；实施后需要按同一字段重新取证并重新标注状态。

## 5. 3.5.31 增补：已逐项批准的两条官方 CDN 条目（2026-12-14）

本节是上表的**后续批准记录**，不改变 §1–§4 的历史结论。取证命令原文与输出见
`docs/evidence/3.5.31/allowlist-evidence.txt`。

| logical_host | kind | host_pattern | match_type | 证据来源 | 证据窗口 | 对应测试 | 状态 |
|---|---|---|---|---|---|---|---|
| `docker.io` | cdn | `production.cloudfront.docker.com` | exact | 生产日志 `deny_reason=empty_table` 40 次；TLS SAN `*.cloudfront.docker.com`（sha256 `0B:55:2F:…:1C:2A`） | 2026-12-13T12:36Z – 2026-12-14T00:58Z | `TestProductionAllowlistDockerHubCDNHit`、`TestRedirectTrustProductionTableExactlyApproved` | **APPROVED（3.5.31）** |
| `ghcr.io` | cdn | `pkg-containers.githubusercontent.com` | exact | 生产日志 `deny_reason=empty_table` 10 次；TLS SAN 含 `*.githubusercontent.com`（sha256 `8B:E5:75:…:05:5A`） | 2026-12-13T15:44Z – 2026-12-14T02:55Z | `TestProductionAllowlistGHCRCDNHit`、`TestRedirectTrustProductionTableExactlyApproved` | **APPROVED（3.5.31）** |

批准范围与非目标：

- 只批准**这两个精确 Host**。同域其它主机（如 `evil.cloudfront.docker.com`）仍 `no_match`，
  不得由 `*.cloudfront.docker.com` 证书推断；`normalizeEntry` 禁止通配符与后缀。
- 条目按 `(official, 0, logical_host, cdn)` 四元组隔离，`docker.io` 不能用 GHCR 的 CDN，反之亦然。
- CDN 跳仍剥 `Authorization`/`Cookie`、保留签名 query、每跳重新分类、≤5 跳。
- 未列 Host 继续 fail closed；新增条目必须同时改 `internal/redirecttrust/table.go`、
  本文件与 `internal/gateway/redirect_c3_test.go` 的生产表守卫测试。
