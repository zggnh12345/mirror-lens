# D1 独立顾问 A 报告：官方跨 Origin Redirect 的 Allowlist 策略

- 顾问：D1-A（独立只读）
- 仓库：`/opt/data/cache/scratch/3.5.27-impl`
- 分支/HEAD：`feat/3.5.28-g2` / `e2bb9ed`（代码快照 `f67fbe6`）
- 分析对象：`REDIRECT-RULING.md` 的 D1；官方（`SourceID=0`）跨 Origin Redirect 的运行时 allowlist 策略
- 方法：只读代码/文档核对；未修改生产代码、Schema、配置或测试；未读取另一位顾问的 D1 报告；未改动 `REDIRECT-RULING.md` 的 BLOCKED 状态
- 结论性质：建议，不是裁决；D1 仍应由所有者决定

---

## 1. 结论摘要

**建议：不要把“空 allowlist”作为最终生产放行态，也不要在没有真实链路证据时填入 CDN 域名。应先采集真实 GHCR/Docker Hub CDN 链路，再建立精确、可审计的 allowlist 条目；同时把“空表/未命中即拒绝”作为不可绕过的默认态和回滚态。**

如果所有者要求二选一，本顾问建议选 **“先采集真实链路再建条目”（方案 B）**。理由不是可用性优先于安全，而是：当前代码根本没有 allowlist（R-06 仍 `OPEN_G2`），空表 fail-closed 不是配置开关，而是必须先实现的代码；在实现之前直接宣称“空表上线”既不真实，也无法阻止当前的任意 HTTPS 跨 Origin 放行。空表 fail-closed 只能作为未取证期间的安全默认，不应被描述为“功能完整上线”。

---

## 2. 事实基线（只读核对）

### 2.1 当前代码没有运行时 Redirect allowlist

`applyRedirectPolicy()` 是 Registry Redirect 的唯一裁决入口，但签名中没有 allowlist/resolver 参数，也没有 `(scope, source_id, logical_host, kind)` 查表：

- `internal/gateway/gateway.go:694-704`：入口只取 `PolicySnapshot`，没有 allowlist 读取。
- `internal/gateway/gateway.go:716-735`：官方 `SourceID == 0` 且 `!sameOrigin` 时，直接把 `kind` 设为 `RedirectCDN`；策略检查通过后清 `Authorization`/`Cookie`、写 `NoReauth`，然后 `return nil`，没有“命中 allowlist 才放行”的分支。
- `internal/gateway/gateway.go:731-735`：跨 Origin 仅清 Cookie、标记 no-reauth，不校验目标 Host 是否可信。
- `internal/v2auth/identity.go:274-281`：`RedirectCDN` 只校验 GET/HEAD、HTTPS；没有 allowlist、443-only、IP literal 拒绝或 Host 匹配。
- `internal/gateway/g2_redirect_test.go:81-99`：现有 `TestR01` 明确把 `https://cdn.example` 作为官方跨 Origin 目标并断言“应放行”，固化了“任意 HTTPS Host 可放行”的行为。

全仓生产符号检索没有 `RedirectTrust`、`RedirectAllowlist`、`redirecttrust` 等运行时结构；`REVIEW-G3C-B.md:57-76` 的 P1-01 也确认该缺口仍存在。`G2-FINDINGS-MATRIX.md:65` 将 R-06 标记为 `OPEN_G2`（未实施运行时 allowlist）。

### 2.2 allowlist 取证文档的现状是 0 条

- `docs/evidence/3.5.28/redirect-trust-allowlist.md:27-34`：运行时 Redirect allowlist 实际条目为 **0 条**，原因是运行时不存在该数据结构。
- `docs/evidence/3.5.28/redirect-trust-allowlist.md:41`：没有证据支持任何 CDN Host 时，allowlist 必须保持空并 fail closed。
- `docs/evidence/3.5.28/redirect-trust-allowlist.md:43-54`：测试中的 `cdn.example`、`evil.example` 等全部是 UNVERIFIED 夹具，不能进入运行时；“拿到真实重定向链/响应样本之前，不得写入运行时 allowlist”。

### 2.3 冻结任务书已经规定“空表 fail closed”，并明确禁止用 GHCR 大层作为绕过理由

- `docs/drafts/3.5.28-r28/3.5.28-版本总任务书-R0.28.md:1536`：某个键未配置、allowlist 为空或加载失败时，该键的 B/C 均不可用，未知目标 fail closed，不得回退其他键。
- 同文件 `:1534`：默认只允许精确 Host；需要子域时必须显式登记 `*.` 并做 DNS 标签边界校验，不接受 `*.amazonaws.com`、`*.azureedge.net` 这类宽泛规则作为默认值。
- 同文件 `:1563`：allowlist 条目必须附实际重定向链/响应样本；未取证条目不进入 allowlist，不得凭空填写 CDN 域名。
- 同文件 `:1635`：**“CDN allowlist 在没有经过真实重定向链/响应样本验证的条目时继续为空并 fail closed；不得用‘GHCR 大层需要 Azure CDN’作为绕过 allowlist 取证的理由。”**
- 同文件 `:1564`：删除某一条目只能使同 `(scope, source_id, logical_host, kind)` 键 fail closed，不得影响其他键；这为“按 key 回滚”提供了设计依据。
- `docs/evidence/3.5.28/g2/decisions/REDIRECT-RULING.md:11`：D1 被明确登记为“空表 fail-closed 上线 / 先取真实链路证据再放行”由所有者裁决，本批不实施。

### 2.4 与 G3C-B 的关系

`REVIEW-G3C-B.md` 的代码基线是 `40b838a`，本报告核对的是 `e2bb9ed`（代码快照 `f67fbe6`）。本次只读核对 `git diff --stat 40b838a..HEAD -- internal/gateway internal/v2auth` 为空，说明本报告引用的 gateway/v2auth 代码与 G3C-B 被审代码在这些路径上无差异；G3C-B 的 P1-01（无运行时 allowlist）仍然适用于当前 HEAD。

---

## 3. 真实链路采样（只读网络探测）

为回答“GHCR/Docker Hub 大层是否真的 302 到 CDN”，本次从当前 Hermes 主机出口做了一次匿名、只读、无凭据写入的采样。完整去敏结果见同目录 `network-evidence.txt`。

| Registry | 采样对象 | Layer 大小 | Blob GET 响应 | Location Host | CDN 侧 ranged GET |
|---|---|---:|---|---|---|
| Docker Hub | `library/ubuntu` amd64 首层 | 42,167,406 bytes | `HTTP/2 307` | `production.cloudfront.docker.com` | `HTTP/2 206` |
| GHCR | `astral-sh/uv` amd64 首层 | 19,918,938 bytes | `HTTP/2 307` | `pkg-containers.githubusercontent.com` | `HTTP/2 206` |

观察：

1. 两者在本次样本中都对 Blob GET 返回 307，Location 为 HTTPS CDN Host，并带签名 query；对 CDN 做 `Range: bytes=0-0` 的 GET 返回 206，说明链路可用。
2. 这两个 Host 只能作为**候选证据**，不能直接当作已批准的生产 allowlist 条目：采样来自 Hermes 主机而非生产 NAS 出口，只有单次样本，未覆盖多地域、多镜像、私有仓库认证、CDN 轮换和长期 TTL。
3. 这也说明：如果立即启用“空表 fail-closed”，GHCR/Docker Hub 的冷缓存大层下载会被拒绝，而不是“只影响少数异常请求”。任务书 `:1635` 正是要求不能因为这一点就绕过取证，但也意味着空表上线必须被明确标注为“安全降级/功能不可用”，不能宣称完整可用。

**证据限制：** 未记录完整签名 URL、Token 或查询参数；未在生产出口复测；未证明所有 layer 都会 302，也未证明 CDN Host 永久稳定。任何生产条目都必须按任务书 `:1563` 重新取证。

---

## 4. 方案比较

### 方案 A：空 allowlist 直接 fail-closed 上线

**做法：** 实现运行时 allowlist，但表为空；官方跨 Origin 目标一律 Unknown，返回 `ErrPolicyMissing`/`redirect_target_untrusted`；只有同 Origin 的 O 类继续放行。

| 维度 | 影响 |
|---|---|
| GHCR/Docker Hub 大层 302 | 本次样本中的 307 全部被拒绝；冷缓存大层无法下载。若 GHCR/Docker Hub 是核心 Registry，这等于关闭其大层拉取能力。 |
| 可用性 | 最低。首次拉取/缓存未命中会失败；已缓存内容可能不受影响，但不能把它当作“可用上线”。 |
| 安全性 | 最高。任意外部 HTTPS Host 不再被放行；符合任务书 `:1536`、`:1635` 的 fail-closed 方向。 |
| 运维 | 规则简单、无条目维护；但支持成本高，所有 GHCR/Docker Hub 大层故障都会指向同一策略。需要明确的状态码、日志和用户提示，避免被误判为 Registry 故障。 |
| 回滚 | 不能“安全地回滚到放行”：回滚到当前 permissive 版本会重新打开 R-06。要恢复功能只能补入已取证条目，或由所有者做临时安全例外；后者需要单独记录。 |
| 对 D1 的意义 | 满足“不虚构 CDN 条目”，但把“功能不完整”推给生产；适合作为灰度/安全降级，不适合作为最终放行态。 |

### 方案 B：先采集真实链路，再建立可信条目

**做法：** 保持空表 fail-closed 作为硬约束；从生产出口采集 GHCR/Docker Hub 的真实 Blob 302 链，按 `(scope=official, source_id=0, logical_host=docker.io|ghcr.io, kind=cdn)` 建立精确条目；每条附证据来源、时间、样本和测试；未命中仍拒绝。

| 维度 | 影响 |
|---|---|
| GHCR/Docker Hub 大层 302 | 命中精确 CDN Host 后继续跟随 307，保留签名 Query，清认证/Cookie，不重新认证；大层下载可恢复。 |
| 可用性 | 高于 A，但取决于取证完整性。若 CDN Host 随地域/时间变化，仍可能 503；需要监控和条目更新流程。 |
| 安全性 | 高。精确 Host + 443 + 拒绝 IP/userinfo + no-reauth，能把“任意 HTTPS Host”收缩到经证据验证的 CDN Host；不使用宽泛通配符。若 CDN 本身被攻陷，仍是残余风险，但比当前任意 Host 小得多。 |
| 运维 | 需要证据采集、条目版本化、CDN Host 漂移监控、按 key 的删除/回滚演练。成本高于 A，但可持续。 |
| 回滚 | 按任务书 `:1564`，删除某键条目只会让该键 fail closed，不影响其他 Registry/其他键；这是比 A 更可控的回滚。若某条目误放行，删除即可收敛。 |
| 对 D1 的意义 | 符合 `:1563`、`:1635` 的取证要求；不是“用 GHCR 大层当借口”，而是用真实链路建立可审计信任。 |

### 方案 C（本顾问建议的实施形态）：A 的硬约束 + B 的放行条件

**做法：** 代码层面先实现“空表/未命中即拒绝”的 allowlist，作为不可绕过的默认和回滚态；发布/灰度上按 Registry key 逐个开启，只有完成生产出口取证、条目评审和测试的 key 才允许 B 类 CDN；未完成取证的 key 保持空表 fail-closed。这样既不在没有证据时放行，也不把“空表”伪装成完整上线。

| 维度 | 影响 |
|---|---|
| 大层 302 | 已取证 key（如先 Docker Hub 或先 GHCR）可下载；未取证 key 明确失败。 |
| 可用性 | 可分 Registry 灰度，避免一次性全断；但未取证 key 仍然不可用。 |
| 安全性 | 与 B 相同；空表默认拒绝，不因灰度而全局放开。 |
| 运维 | 需要发布开关/条目版本和监控；但故障域按 key 隔离，符合 `:1564`。 |
| 回滚 | 删除该 key 条目即回到该 key 的 fail-closed；不需要回滚整个二进制，也不重新打开其他 Registry 的放行。 |

---

## 5. 对五个关注点的逐项结论

### 5.1 对 GHCR/Docker Hub 大层 302 下载

- 本次实测：Docker Hub 42 MB layer、GHCR 20 MB layer 均 307 到 CDN；因此**空表 fail-closed 会直接阻断这些下载**。
- 方案 B/C 在条目命中后可继续跟随 307；必须保留签名 Query、清 `Authorization`/`Cookie`、走 no-reauth，符合 `internal/v2auth/identity.go:274-281` 与 `gateway.go:731-735` 的现有方向。
- 不能把“大层需要 CDN”当作免取证理由；任务书 `:1635` 明确禁止。

### 5.2 可用性

- A：最低，冷缓存 GHCR/Docker Hub 大层不可用；只能作为安全降级。
- B：取决于取证覆盖；覆盖足够时可用性最好，但 CDN 漂移会造成新的 503。
- C：按 key 灰度，故障域最小；未取证 key 仍不可用，但不会全站同时断。

### 5.3 安全性

- A：最强默认拒绝；但当前代码没有 allowlist，若不实现而只“宣称空表”，实际仍是任意 Host 放行，安全性为假。
- B/C：精确 Host、443-only、拒绝 IP/userinfo、no-reauth、无宽泛通配符；安全性接近 A，但保留经证据验证的 CDN 例外。
- 关键依赖：allowlist 必须用不可变 `RegistryRequestIdentity` 的 `source_id`/`logical_host` 选键，不能用当前跳 `Host` 临时推导；当前 `R-07` 仍是 `OPEN_G2`（`G2-FINDINGS-MATRIX.md:66`），所以 B/C 不能只做“配置表”，还要补身份绑定。否则多跳时可能把 CDN Host 当成新的 Registry 身份，违背任务书 `:1502`、`:1530`。

### 5.4 运维

- A：条目维护为零，但故障排查和支持成本最高；需要明确的 503/错误码和“这是安全策略而非 Registry 故障”的提示。
- B：需要生产出口采样、条目版本化、CDN Host 漂移告警、定期复核；成本可控，但必须有 owner。
- C：在 B 之上增加按 key 的灰度/开关；运维复杂度最高，但最符合“先取证再放行”的治理方式。

### 5.5 回滚

- A：没有安全的“恢复可用”回滚；回退到 permissive 会重新打开 R-06，属于安全回退。
- B：删除条目 = 该 key fail closed；影响面按 `(scope, source_id, logical_host, kind)` 隔离，符合 `:1564`。
- C：删除条目/关闭该 key 的灰度即可；其他 Registry 不受影响，是三者中最可控的。

---

## 6. 风险清单

| 编号 | 风险 | 影响 | 缓解 |
|---|---|---|---|
| D1-A-R1 | 空表 fail-closed 直接上线导致 GHCR/Docker Hub 冷缓存大层全部失败 | 核心功能不可用，可能被误判为 Registry/CDN 故障 | 明确标注为安全降级；按 Registry 灰度；先完成至少一个 key 的取证 |
| D1-A-R2 | 当前代码没有 allowlist，“空表”不是配置开关 | 不实现就上线，实际仍是任意 HTTPS Host 放行（R-06） | 先实现 `internal/redirecttrust` 空表拒绝和具名测试；不得只改文档 |
| D1-A-R3 | 单点/单地域样本不足以证明 CDN Host 稳定 | 条目过期或漏配导致 503；或误用宽泛后缀扩大信任 | 生产出口多地域、多镜像、多次采样；只用 exact Host；禁止 `*.amazonaws.com` 等宽泛规则 |
| D1-A-R4 | allowlist 选键使用当前跳 Host，而非不可变身份 | 多跳时身份漂移，可能放行错误 key | 先补 `RegistryRequestIdentity`/`initialOfficialSnapshot`（R-07/R-13），再启用 B/C 条目 |
| D1-A-R5 | 回滚到旧 permissive 版本 | 重新打开任意 Host 放行 | 回滚只允许“删除条目→fail closed”，不允许回退到无 allowlist 版本作为生产回滚 |
| D1-A-R6 | CDN Host 被攻陷或签名 URL 被滥用 | 数据面风险、审计困难 | 精确 Host、443、no-reauth、不转发认证；记录 Host 级命中日志，不记录签名 Query |

---

## 7. 建议的实施与验收顺序（不构成本批代码变更）

1. **先实现空表 fail-closed 的运行时结构**：独立 `internal/redirecttrust`（或同等级模块），键至少含 `scope/source_id/logical_host/kind`；空表、缺键、加载失败一律拒绝；官方跨 Origin 非 O 目标返回 `redirect_target_untrusted`。参考 G3C-B P1-01 的 fix 与测试建议（`REVIEW-G3C-B.md:67-76`）。
2. **补齐不可变身份和初始官方快照**：否则 allowlist 只能按当前 Host 选键，多跳时不可信；对应 R-07/R-13（`G2-FINDINGS-MATRIX.md:66-67`）。
3. **从生产出口采集证据**：至少覆盖 Docker Hub 与 GHCR 的匿名/认证 Blob GET、多个大层、多地域/多次采样；记录 Location Host、scheme、端口、是否带签名 Query、CDN 侧响应；不记录 Token/签名值。
4. **只登记 exact Host 条目**：候选为 `docker.io` / `ghcr.io` 的 official CDN 条目；本次观察到的 `production.cloudfront.docker.com`、`pkg-containers.githubusercontent.com` 只能作为候选，需生产证据复核。每条附 `scope=official`、`source_id=0`、`logical_host`、`kind=cdn`、`host_pattern`、`match_type=exact`、证据来源/时间/测试。
5. **按 key 灰度**：先启用一个 Registry 的 CDN key，观察 503/302 成功率和 Host 漂移；未取证 key 保持空表拒绝。
6. **验收测试**：空表 fail closed、不同 source_id/logical_host/kind 隔离、非 443/IP/userinfo 拒绝、allowlist 命中后仍清认证/Cookie 且 no-reauth、删除条目只影响同 key。参考 `REVIEW-G3C-B.md:71-76` 与任务书 `:1567`。

---

## 8. 证据限制

- 本报告未修改任何生产代码、Schema、配置或测试；未提交、未切换分支；`REDIRECT-RULING.md` 的 D1 仍为 BLOCKED。
- 网络采样来自 Hermes 主机出口，不是生产 NAS 出口；仅单次样本，未覆盖多地域、私有仓库、CDN 轮换和长期行为。它足以证明“大层确实会 302 到 CDN”，不足以单独批准任何生产 allowlist 条目。
- 未读取另一位顾问的 D1 报告；未把 G3C-B 的“建议”当作已实施。
- 具体 HTTP 状态码映射以 Gateway 调用方为准；本报告只确认 Redirect 层会返回 `ErrPolicyMissing`/拒绝，不把“503”写成已实测结果。

---

## 9. 关键证据索引

| 证据 | 位置 |
|---|---|
| 官方跨 Origin 无 allowlist、直接按 CDN 放行 | `internal/gateway/gateway.go:694-704`、`:716-735` |
| 跨 Origin 清 Cookie + no-reauth | `internal/gateway/gateway.go:731-735` |
| CDN 规则只校验 GET/HEAD + HTTPS | `internal/v2auth/identity.go:274-281` |
| 测试固化 `cdn.example` 放行 | `internal/gateway/g2_redirect_test.go:81-99` |
| 运行时 allowlist 0 条、未取证不得写入 | `docs/evidence/3.5.28/redirect-trust-allowlist.md:27-34`、`:41`、`:43-54` |
| G3C-B P1-01：无运行时 allowlist | `docs/evidence/3.5.28/g2/g3c-review/REVIEW-G3C-B.md:57-76` |
| D1 仍 BLOCKED、待所有者裁决 | `docs/evidence/3.5.28/g2/decisions/REDIRECT-RULING.md:11` |
| 空表/缺键 fail closed | `docs/drafts/3.5.28-r28/3.5.28-版本总任务书-R0.28.md:1536` |
| 精确 Host、禁止宽泛通配 | 同文件 `:1534` |
| 条目必须附真实链路/样本 | 同文件 `:1563` |
| 明确禁止用 GHCR 大层绕过 allowlist 取证 | 同文件 `:1635` |
| 按 key 删除的回滚边界 | 同文件 `:1564` |
| 多跳必须使用初始逻辑身份选 allowlist | 同文件 `:1502`、`:1530` |
| R-06/R-07/R-13 仍 OPEN_G2 | `docs/evidence/3.5.28/g2/G2-FINDINGS-MATRIX.md:65-67` |

---

## 10. 最终建议（一句话）

**先取证，后放行；空表只做安全默认与回滚态，不做“功能完整上线”的替代品。** 若必须在上线窗口内二选一，选“先采集真实链路再建立可信条目”，并接受在取证完成前对应 Registry 大层下载处于明确的安全降级状态；不得以当前无 allowlist 的 permissive 行为上线，也不得用未取证域名或宽泛通配符填表。
