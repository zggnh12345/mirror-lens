# D1 独立顾问 B 报告：官方跨 Origin Redirect allowlist 策略

- 顾问：B（独立只读）
- 仓库：`/opt/data/cache/scratch/3.5.27-impl`
- 分支 / HEAD：`feat/3.5.28-g2` / `e2bb9ed52b491888a836a7c5baba936855c9bdd9`
- 代码快照：`f67fbe6`
- 日期：2026-12-07
- 约束：未修改生产代码、Schema、配置或测试；未裁决 D1；`REDIRECT-RULING.md` 的 BLOCKED 状态不因本报告改变。
- 结论（建议，不是裁决）：**不把空 allowlist 直接投入生产强制模式；先采集可复现的真实 GHCR/Docker Hub CDN 链路证据，建立按 `(scope, source_id, logical_host, kind)` 的精确条目，同时保持空表/未命中 fail-closed，并采用 staging/canary 后再启用的路径。**

---

## 1. 问题与边界

D1 的问题是二选一：

1. 空 allowlist 直接 fail-closed 上线，立即关闭 R-06 的“任意 HTTPS Host 可接收官方 Blob 重定向”缺口；
2. 先采集真实 GHCR/Docker Hub CDN 链路，再建立可信条目，之后才在生产启用 allowlist。

这不是单纯的配置选择。当前代码里**没有 allowlist 运行时结构**，两条路都需要新增生产逻辑；区别在于“先让所有跨 Origin 官方重定向失败”还是“先让已验证 CDN 通过、其余失败”。D1 还与 R-07（不可变 `RegistryRequestIdentity`）和 D4（逐跳状态/初始官方快照）存在实现依赖：没有稳定身份就无法按任务书要求选择 allowlist 键。以下只给证据、影响比较和建议，不替所有者裁决。

---

## 2. 现状证据

### 2.1 当前官方跨 Origin 分支没有 allowlist

`applyRedirectPolicy` 在 `SourceID==0`（官方直连）时，只根据 `sameOrigin` 选择 `RedirectRegistry` 或 `RedirectCDN`，随后调用 `v2auth.RedirectPolicy`，通过后清头并返回，不读取任何 Host 信任表：

- `internal/gateway/gateway.go:694-748`：唯一入口与官方分支。
- `internal/gateway/gateway.go:716-735`：`SourceID==0` 时 `kind` 只由 `sameOrigin` 决定；`:724-727` 只做 `RedirectPolicy`；`:728-735` 清 `Authorization`/`Cookie` 并标记 no-reauth。
- `internal/gateway/gateway.go:740-743`：候选源跨 Origin 一律 `ErrPolicyMissing`；这是候选路径，不是官方 allowlist。
- `internal/gateway/gateway.go:747`、`:753-803`：只有候选源同 Origin 走 `recheckRedirectPolicy`；官方分支没有调用它，`:790-802` 的官方重解析块不可达。

`v2auth.RedirectPolicy` 对 CDN 的检查也只有方法、HTTPS、跳数，没有 Host 白名单、443-only、IP 字面量或 IDNA 规范化：

- `internal/v2auth/identity.go:225-287`：统一重定向裁决。
- `internal/v2auth/identity.go:274-281`：`RedirectCDN` 只要求 GET/HEAD + HTTPS，返回 `StripAuth=true, RecheckPolicy=false`。
- `internal/v2auth/identity.go:200-207`：只有 Registry/Token/CDN 三种 kind，没有 external/B/C 独立 kind。

全仓检索确认没有运行时 allowlist 符号或厂商 CDN 域名：

- `internal/` 对 `RedirectTrust|redirecttrust|RedirectAllowlist|redirectAllowlist|redirect_allowlist` 为 0 命中（本次只读检索）。
- 全仓对 `pkg-containers|cloudfront|cloudflare.docker|production.cloudfront` 为 0 命中（本次只读检索）。
- 这与 `docs/evidence/3.5.28/g2/g3c-review/REVIEW-G3C-B.md:57-76` 的 P1-01 结论一致：官方分支没有 allowlist；该报告 `:65` 还指出 `TestR01` 明确断言 `https://cdn.example` 应放行。

测试也固化了“无 allowlist 也放行”的现状：

- `internal/gateway/g2_redirect_test.go:81-99`：官方跨 Origin 到 `https://cdn.example/blob` 被断言放行，并检查清头/no-reauth。
- `internal/gateway/redirect_policy_test.go:124-143`：CDN 到 `https://cdn.example/blob` 被断言放行，检查清头与保留签名 query。

因此，“空 allowlist fail-closed 上线”不是改一个配置值；它要新增信任表/匹配器，并改变上述测试的预期。

### 2.2 allowlist 文档明确是 0 条，测试域名不可作为生产条目

`docs/evidence/3.5.28/redirect-trust-allowlist.md`：

- `:15-26`：C-01/C-02/C-04/C-07 记录“没有运行时 allowlist、没有 CDN/外部分离、Blob 不 fail closed、无 443/IP/IDNA 匹配”。
- `:29-33`：运行时 allowlist 实际条目为 **0 条**。
- `:41`：结论是“没有证据支持任何 CDN Host；allowlist 必须保持空并 fail closed；基线不满足 fail closed，见 R-06”。
- `:45-54`：`cdn.example`、`evil.example`、`mirror.example` 等只是测试夹具，全部 `UNVERIFIED`，拿到真实重定向链/响应样本前不得写入运行时。
- `:58`：`registryhost.defaultHosts` 是**回源准入**名单，不是 Redirect trust 条目，不能用来放行 Blob 重定向。
- `:106-108`：限制明确写着“未执行真实重定向链抓包；没有可用于放行的 CDN 证据”。

这与任务书冻结口径一致：

- `docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md:1490-1492`：B 类必须命中不可变 `RegistryRequestIdentity.LogicalHost()` 对应的 CDN allowlist；C 类必须命中独立 external allowlist；未命中为 Unknown，`redirect_target_untrusted`，fail closed。
- 同文件 `:1503-1514`：B/C 两个独立集合，条目必须带 `scope/source_id/logical_host/kind/host_pattern/match_type/证据来源`；`:1513` 明确“某键未配置、allowlist 为空或加载失败时，该键的 B/C 均不可用，未知目标 fail closed”。
- 同文件 `:1516-1544`：唯一规范化管道要求 HTTPS、仅 443、拒绝 userinfo/IP、去尾点、ASCII/IDNA、exact 或显式 `*.suffix`；`:1540` 要求 G0 逐条附真实重定向链/响应样本；`:1542-1543` 规定运行时只能有一个权威代码数据源，Markdown 只是取证记录。
- 同文件 `:1612`：**“CDN allowlist 在没有经过真实重定向链/响应样本验证的条目时继续为空并 fail closed；不得用‘GHCR 大层需要 Azure CDN’作为绕过 allowlist 取证的理由。”** 这句话不禁止使用真实证据；它禁止的是无证据放行。

### 2.3 本次只读实测：GHCR/Docker Hub 的 Blob GET 确实 307 到 CDN

为避免把“大层需要 CDN”停留在口头假设，本次用匿名公开镜像做了只读网络采样（未携带用户凭据；Range `bytes=0-0`；不下载完整层），记录 307 的 `Location` 与跟随后的状态：

| Registry / 逻辑 Host | 样本 | 层大小 | 首跳 | `Location` Host | 跟随结果 |
|---|---|---:|---|---|---|
| Docker Hub / `docker.io` | `library/ubuntu:latest` 最大层 `sha256:07873f57…` | 42,167,406 | 307 | `production.cloudfront.docker.com` | 206 |
| Docker Hub / `docker.io` | `library/alpine:latest` 层 | 3,870,084 | 307 | 该次未打印 Location；同 Registry 的 Ubuntu 样本为 `production.cloudfront.docker.com` | — |
| GHCR / `ghcr.io` | `home-assistant/home-assistant:stable` 最大层 `sha256:3c1e0676…` | 423,391,968 | 307 | `pkg-containers.githubusercontent.com` | 206 |
| GHCR / `ghcr.io` | `github/github-mcp-server:latest` 最大层 | 9,630,695 | 307 | `pkg-containers.githubusercontent.com` | — |

关键观察：

1. **不是只有“大层”才 302。** 实测 3.8 MB 的 Alpine 层与 423 MB 的 GHCR 层都返回 307；至少在当前网络/客户端条件下，Blob GET 普遍走 CDN。空 allowlist fail-closed 不会只影响“超大层”，而会影响这些 Registry 的常规层下载。
2. 两个真实 CDN Host 是 `production.cloudfront.docker.com` 与 `pkg-containers.githubusercontent.com`；签名 query 保留在 `Location` 中，跟随到 CDN 后返回 206，没有第二跳。
3. 这些 Host 目前不在任何运行时 allowlist 中（也不在 `registryhost.defaultHosts` 中；后者只是回源准入名单，`internal/registryhost/registryhost.go:16-20`）。
4. 采样只代表当前出口网络与采样时点，不能自动证明所有地区/边缘节点只使用这两个 Host；这是下文风险之一。

### 2.4 当前 G2 状态

- `docs/evidence/3.5.28/g2/decisions/REDIRECT-RULING.md:7-11`：D1 仍 BLOCKED；明确“不能把空表直接推生产”，需要所有者裁决“空表 fail-closed 上线 / 先取真实链路证据再放行”。
- `docs/evidence/3.5.28/g2/G2-LEDGER.md:16`：R-01 条目残留明确写“R-06 运行时 allowlist 未实现；当前官方跨 Origin 仍默认放行，空表 fail-closed 尚未落地”。
- `docs/evidence/3.5.28/g2/G2-EXECUTION-QUEUE.md:25-36`：D1 属于 U3 只读裁决包；U4 的 allowlist 实施在裁决后才启动。
- `docs/evidence/3.5.28/g2/G2-CURRENT-STATE.md:108-110`：R-06 未实现；D1–D4 仍是阻塞项，`CLOSED=0`。

---

## 3. 方案比较

### 方案 A：空 allowlist 直接 fail-closed 上线

**做法**：实现 allowlist 结构与“空表/未命中即拒绝”，但发布时不加入任何条目；所有官方跨 Origin（包括 GHCR/Docker Hub 的 CDN 307）立即失败。

**对 GHCR/Docker Hub 大层 302 下载**：直接阻断。实测表明 Blob GET 会 307 到 CDN，空表下 `CheckRedirect` 会拒绝该跳；没有可用候选源时，Blob 获取失败并上抛（现有错误路径最终表现为上游失败/503 一类；具体状态由错误映射决定）。小层同样受影响，不只是大层。

**可用性**：最差。所有依赖 CDN 重定向的层拉取会失败；镜像元数据（manifest）可能仍可用，但实际拉取镜像会断。对生产是明显的可用性回退，适合 staging/隔离环境，不适合直接面向用户的生产发布。

**安全性**：最强/最保守。未知 Host 一律拒绝，R-06 的任意外部 HTTPS Host 放行面被关闭；不依赖任何未验证域名。

**运维**：实现最简单，但会制造高优先级故障；没有 allowlist 数据可调，无法区分攻击与正常 CDN；排障只能靠回滚或加条目。

**回滚**：代码回退到当前 permissive 版本即可恢复可用性，但会重新打开 R-06；如果回滚包不可用，需要紧急加白或热修。没有“既安全又即时恢复”的开关。

### 方案 B：先采集真实链路，再建立可信条目（推荐）

**做法**：先完成可复现、可审计的 GHCR/Docker Hub 302 采样；按 `logical_host` 分别登记精确 CDN Host（例如本次证据指向 `docker.io` → `production.cloudfront.docker.com`、`ghcr.io` → `pkg-containers.githubusercontent.com`）；实现 allowlist 时保持空表/缺失键/未命中 fail-closed；证据条目与代码同批发布，或先在 staging/canary 验证后启用。

**对 GHCR/Docker Hub 大层 302 下载**：可保持现有可用性；只要目标 Host 与条目精确匹配，307 后的 CDN 下载继续工作，签名 query 保留。

**可用性**：高于 A，但依赖证据完整性与 CDN Host 稳定性。若某地区/边缘使用未登记 Host，仍会 fail closed；需要监控和快速补条目。相比 A 的“必然断”，B 是“有证据则通、未知则断”。

**安全性**：比当前 permissive 行为窄得多；只信任两个 Registry 对应的 CDN Host，不再对任意 HTTPS Host 放行。仍存在“Host 级信任”边界：条目只校验 Host，不校验 path/签名；若 CDN Host 本身承载多租户内容或被攻破，仍有风险。需要配合 443-only、拒绝 IP/userinfo、TLS/SafeHTTP 拨号校验。

**运维**：需要证据采集、评审、版本化 allowlist、监控 allowlist miss 和 CDN Host 变化；allowlist 是代码数据（任务书 `:1542-1543`），加 Host 需要发布，MTTR 比动态配置长。但这是可审计、可复现的代价。

**回滚**：删除某个条目只让该键 fail closed，不影响其他键（任务书 `:1540`）；若要恢复某 CDN，重新发布条目。紧急情况下回退到旧 permissive 构建可恢复可用性，但会重开 R-06，必须由所有者明确接受。

### 方案 C：先合入 fail-closed 机制，但只在 staging/隔离环境运行，生产等待同批证据条目

**做法**：B 的工程化落地方式。代码默认 fail-closed；在 staging/canary 用真实流量验证 allowlist 命中与 307 链路；生产部署与证据条目同批，不把空表暴露给生产。

**对下载/可用性**：与 B 相同；生产不在“空表强制”状态下运行，避免 A 的必然故障。  
**安全性**：B 的安全边界；但在启用前不构成生产修复（不能在未启用时宣称 R-06 已关闭）。  
**运维/回滚**：需要 canary 与监控；回滚可撤回到上一稳定版本，或移除条目使该键 fail closed。复杂度高于 A/B，但风险最低。

### 对比表

| 维度 | A 空表直接 fail-closed | B 证据优先 + 精确条目 | C 先机制、staging 验证、同批启用 |
|---|---|---|---|
| GHCR/DH 大层 302 | 全部拒绝，Blob 拉取失败 | 命中条目则正常，未知仍拒绝 | 同 B，生产不在空表状态 |
| 可用性 | 最差，确定回退 | 较高，取决于证据覆盖 | 较高，风险前置到 canary |
| 安全性 | 最强（全拒绝） | 较强（Host 级白名单） | 同 B |
| 运维 | 简单但故障多 | 证据/发布/监控成本 | 最高，但可控 |
| 回滚 | 回退代码会重开 R-06 | 删条目 fail closed；补条目需发布 | 回退版本/删条目；可 canary 止损 |
| 适用 | staging/隔离；不适合生产 | 生产候选 | 推荐落地方式 |

---

## 4. 影响分析

### 4.1 对 GHCR/Docker Hub 大层 302 下载

当前代码在官方路径会把跨 Origin 一律当 CDN，并**默认放行**（`gateway.go:716-735`、`identity.go:274-281`）。加入空表 fail-closed 后，同一批 307 会被拒绝。实测 3.8 MB 到 423 MB 的层都出现 307，因此影响面不是“仅超大层”，而是这些 Registry 的常规 Blob GET。若产品要保证 GHCR/Docker Hub 镜像可用，A 不能直接上生产；B/C 才有可用性基础。

### 4.2 可用性

- A：确定性的 Blob 下载回退；对“首次拉取/未缓存层”影响最大，已缓存层可能暂时不受影响。若官方请求失败后还有候选源，可能回退到镜像，但不能作为可用性保证。
- B：把“可用”建立在真实 Host 条目上；风险从“必然断”转为“证据遗漏/ CDN Host 变化时断”。需要监控 `redirect_target_untrusted`、按 Registry 统计 307 Host，发现新 Host 时快速补条目。
- C：生产启用前不影响现有流量；但启用时仍要面对 B 的遗漏风险，只是提前在 canary 暴露。

### 4.3 安全性

- A：关闭任意外部 Host 放行，安全收益最大；但“全拒绝”不是精细信任模型，不能区分正常 CDN 与攻击，且没有 allowlist 生命周期/审计数据。
- B：从“任意 HTTPS Host”收窄到“特定 Registry 的特定 CDN Host”，显著降低 SSRF/数据外送面。残留风险：
  - Host 级信任不绑定 path/签名；CDN Host 上的其他路径也可能被访问；
  - `production.cloudfront.docker.com`/`pkg-containers.githubusercontent.com` 是第三方基础设施，需依赖其 TLS/域名治理；
  - 当前 `RedirectPolicy` 没有 443-only、IP 字面量拒绝、IDNA/尾点规范化（`identity.go:274-281`；allowlist 文档 `:25`、`:84-88`），若只加 Host 表而不做规范化，可能产生端口/尾点/IDNA 匹配歧义；
  - 没有不可变 `RegistryRequestIdentity` 时，allowlist 键只能用当前 `PolicySnapshot.LogicalHost`/Host 推导，违反任务书 `:1490-1492`、`:1506-1508` 的稳定键要求，并可能让不同跳/副本互相污染。R-07/D4 未闭合前，D1 的生产实现不能算完整。
- C：安全边界同 B；未启用前不能把 R-06 标记为已修复。

### 4.4 运维

- A：发布即故障，值班需要立即回滚/加白；没有可观测的 allowlist 命中数据。
- B：新增 allowlist 代码数据、证据文档、命中/拒绝指标、CDN Host 变更巡检；加 Host 走发布流程。符合任务书“唯一权威代码数据源”的要求，但 MTTR 受发布速度限制。
- C：在 B 之上增加 canary、回滚演练和启用门禁；运维复杂度最高，但最适合生产。

### 4.5 回滚

- A：回退到当前 permissive 构建可恢复下载，但重新引入 R-06；没有只回滚“空表”而不改代码的安全方式。
- B：删除条目是安全的 fail-closed 回滚（只需让该键拒绝），但会导致对应 Registry 下载中断；恢复需重新加条目/发布。若问题来自条目错误，修正条目比回退代码更精确。
- C：先撤回 canary/关闭启用，生产保持上一稳定版本；这是最可控的回滚，但要求部署系统支持按环境/批次回退。

---

## 5. 建议（供所有者裁决）

**建议选择 B，并按 C 的方式落地；不建议把空 allowlist 直接投入生产强制模式。**

理由：

1. 现有证据已经证明 GHCR/Docker Hub 的 Blob GET 会 307 到 CDN，且不止大层；空表生产会造成确定性可用性回退。`REVIEW-G3C-B.md:244-246` 也明确“裁决前 allowlist 必须保持空表 fail-closed，不得为了通过测试放行”，但这与“把空表推到生产”不是同一件事：前者是阻断未验证放行，后者是制造已知故障。
2. 任务书 `:1612` 要求无真实样本时保持空表 fail-closed；本次采样提供了可作为起点、但仍需扩展的真实样本。它不是“用 GHCR 大层需要 CDN”来绕过取证，而是按 `:1540` 的要求记录实际重定向链。
3. 只有 B/C 能同时满足“安全收窄”和“GHCR/Docker Hub 可用”；A 只满足前者，且会让 R-06 的修复变成产品故障。

**若所有者决定走 B，建议的最低证据门槛：**

- 每个目标 Registry 至少 3 个不同仓库/镜像，覆盖小层（<10 MB）、中层、超大层（>100 MB）；至少两个时间窗（间隔 ≥24h）；有条件时两个出口网络/地区。
- 每条记录保留：请求 URL（脱敏签名）、时间、HTTP 状态、`Location` Host、跟随后的最终状态（206/200）、是否只有一跳、签名 query 是否保留、是否 443、是否无 userinfo/IP。
- 仅登记 exact Host；默认不使用 `*.githubusercontent.com`、`*.cloudfront.docker.com` 等宽泛后缀（任务书 `:1511` 禁止把宽泛规则当默认值）。
- 候选条目（**待所有者批准，不是本报告的冻结结论**）：
  - `(scope=official, source_id=0, logical_host=docker.io, kind=cdn, host_pattern=production.cloudfront.docker.com, match_type=exact)`
  - `(scope=official, source_id=0, logical_host=ghcr.io, kind=cdn, host_pattern=pkg-containers.githubusercontent.com, match_type=exact)`
  - Docker Hub 的逻辑 Host 需按 `registryhost.Normalize()` 统一为 `docker.io`（`internal/registryhost/registryhost.go:37-46`），不能把 `registry-1.docker.io` 当作 allowlist 键；否则会违反任务书 `:1508`。
- 不把 `cdn.example`、`evil.example`、`mirror.example` 等测试夹具写入生产；不把 `registryhost.defaultHosts` 当 Redirect trust 表（allowlist 文档 `:54`、`:58`）。

**实现顺序建议（不改变 D1 的 BLOCKED 状态）：**

1. 先完成证据采集与复核（只读取证，不部署生产）。
2. 在 U4 的 allowlist/规范化批次中实现 `internal/redirecttrust`（或等价）与唯一规范化管道；空表、缺失键、加载失败必须 fail closed；匹配键使用稳定身份，而不是当前跳临时 Host。
3. 先 staging/canary 验证 307→CDN→206，再与条目同批启用生产；启用前不得把 R-06 标为已修复。
4. 增加指标/告警：按 Registry 统计 allowlist 命中、`redirect_target_untrusted`、307 目标 Host 分布；发现新 CDN Host 时按发布流程补条目。
5. 回滚预案明确区分“删条目（安全但中断）”与“回退 permissive 版本（恢复可用但重开 R-06）”，后者必须由所有者明确批准。

---

## 6. 风险与未决

| 编号 | 风险 | 影响 | 缓解 |
|---|---|---|---|
| R1 | 空表生产必然拒绝 GHCR/DH 的 307 | Blob 拉取失败，镜像不可用 | 不在生产启用空表；先取证并同批条目；staging/canary |
| R2 | 证据受时间/地区/边缘节点影响 | 新 CDN Host 未被登记，fail closed | 多点/多时窗采样；监控 307 Host；快速发布补条目 |
| R3 | 只做 Host 表，未做 443/IP/IDNA/尾点规范化 | 匹配歧义、旁路或误拒 | 先实现任务书 `:1516-1544` 唯一管道；非 ASCII 在 D2 前拒绝 |
| R4 | 无不可变 `RegistryRequestIdentity` | allowlist 键随跳/副本漂移，跨 Registry 误命中 | 与 R-07/D4 同批，或明确 D1 仅做数据决策、实现等待身份/逐跳状态 |
| R5 | Host 级信任不校验 path/签名 | CDN Host 上的其他内容可被访问；第三方 Host 风险 | 保持 HTTPS/443、SafeHTTP 公网/私网限制、TLS；只登记专用 CDN Host |
| R6 | allowlist 作为代码数据，变更需发布 | CDN Host 变更时 MTTR 长 | 版本化、证据文档、监控、紧急发布流程；不要另建配置副本 |
| R7 | 现有测试断言 `cdn.example` 放行 | 实现后测试失败/误改测试 | 按新语义更新测试，明确测试 Host 不是生产条目 |
| R8 | 回退到 permissive 版本重开 R-06 | 安全回退 | 所有者批准；优先修条目而非回退代码 |

**未决点（需所有者）：**

- 是否接受“生产发布必须与证据条目同批”，还是允许先发布代码但仅在 staging 运行。
- 是否接受 `pkg-containers.githubusercontent.com` 与 `production.cloudfront.docker.com` 作为首批精确条目；是否要求更多地区样本。
- D2（IDNA 依赖）未决时，是否允许“非 ASCII 一律拒绝”的临时更严格策略；这能避免新增依赖，但需明确写入验收。
- R-07/D4 未完成时，D1 是否只做数据/策略决定，还是允许用当前可变 Host 做临时键（后者不建议，会与任务书稳定键要求冲突）。

---

## 7. 代码与文档证据索引

| 文件:行 | 证据 |
|---|---|
| `internal/gateway/gateway.go:300-309` | Registry 请求使用自定义 `CheckRedirect`，调用 `applyRedirectPolicy` |
| `internal/gateway/gateway.go:694-748` | 当前重定向唯一入口；官方分支不查 allowlist |
| `internal/gateway/gateway.go:716-735` | 官方 `SourceID==0` 只按 `sameOrigin` 选 kind，清头/no-reauth 后放行 |
| `internal/gateway/gateway.go:740-743` | 候选跨 Origin 拒绝；与官方路径不同 |
| `internal/gateway/gateway.go:747`、`:753-803` | 仅候选同 Origin 重检；官方重检块 `:790-802` 不可达 |
| `internal/gateway/gateway.go:810-907`、`:896-906` | 当前身份由可变 `host` 构造，无不可变 `RegistryRequestIdentity` |
| `internal/v2auth/identity.go:200-207` | 只有 Registry/Token/CDN 三种 kind |
| `internal/v2auth/identity.go:225-287` | 统一 RedirectPolicy；CDN 仅 GET/HEAD + HTTPS |
| `internal/v2auth/identity.go:274-281` | CDN 分支无 allowlist、无 443-only、无 IP 拒绝 |
| `internal/gateway/g2_redirect_test.go:81-99` | `TestR01` 断言 `cdn.example` 官方跨 Origin 放行 |
| `internal/gateway/redirect_policy_test.go:124-143` | CDN 占位 Host 放行、清头、保留签名 query |
| `docs/evidence/3.5.28/redirect-trust-allowlist.md:29-41` | 运行时 allowlist 0 条；空表 fail-closed 结论 |
| 同上 `:45-54` | 测试域名全部 UNVERIFIED，禁止进入运行时 |
| 同上 `:58` | `registryhost.defaultHosts` 是回源准入，不是 Redirect trust |
| 同上 `:106-108` | 未抓真实链、无可用 CDN 证据 |
| `docs/evidence/3.5.28/g2/g3c-review/REVIEW-G3C-B.md:57-76` | P1-01：官方跨 Origin 无 allowlist；`:65` 指出 TestR01 固化放行 |
| 同上 `:244-246` | 建议先裁决；裁决前空表 fail-closed，不得为过测放行 |
| `docs/evidence/3.5.28/g2/decisions/REDIRECT-RULING.md:7-11` | D1 BLOCKED；不能把空表直接推生产 |
| `docs/evidence/3.5.28/g2/G2-LEDGER.md:16` | R-06 未实现，官方仍默认放行 |
| `docs/evidence/3.5.28/g2/G2-EXECUTION-QUEUE.md:25-36` | D1 只读裁决包；U4 在裁决后启动 |
| `docs/evidence/3.5.28/g2/G2-CURRENT-STATE.md:108-110` | R-06 未闭合；D1–D4 阻塞；CLOSED=0 |
| `docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md:1490-1492` | B/C/Unknown 分类与 fail closed |
| 同上 `:1503-1514` | 两个独立 allowlist、四元组键、空表/缺失键 fail closed |
| 同上 `:1516-1544` | 唯一规范化管道、证据字段、exact/suffix 边界 |
| 同上 `:1540` | 条目需附真实重定向链/响应样本；删除条目只影响同键 |
| 同上 `:1612` | 无真实样本时 allowlist 保持空并 fail closed；不得用 GHCR 大层绕过取证 |
| `internal/registryhost/registryhost.go:16-20` | 回源 Host 白名单，不是 Redirect allowlist |
| `internal/registryhost/registryhost.go:37-46` | `registry-1.docker.io`/`index.docker.io` 归一为 `docker.io` |

---

## 8. 证据限制

- 代码/文档结论基于 HEAD `e2bb9ed` 的只读阅读；未修改仓库，`git status --porcelain` 为空。
- 真实链路采样是 2026-12-07 从当前单一出口网络对匿名公开镜像的只读探测；使用 Range `bytes=0-0`，未下载完整层，未使用用户凭据。采样脚本位于仓库外 `redirect-decisions/` 路径，不进入生产代码。
- 采样证明“当前时点/网络存在 307 → CDN”，不证明所有地区、所有边缘、所有 Registry 副本只使用这两个 Host；因此建议中的条目是候选，不是已冻结的生产配置。
- 本报告不裁决 D1/D2/D3/D4，不关闭 R-03/R-06/R-07/R-13，也不改变 `REDIRECT-RULING.md` 的 BLOCKED 状态。
