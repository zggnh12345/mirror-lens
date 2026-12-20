# Mirror Lens 3.5.36 G0 取证 D-3：源池 69 / 54 / 88 / 638 现场观察核验矩阵

- 基线：commit `89b077a31f0a483de9c39e6dd25c10cf2ebc8786`，版本 `3.5.35`
- 任务书依据：`taskbook-R0.1-base.md` §2.5（`:114-124`）、§9（`:449-473`）、§10 第 13 项（`:495`）、§11.7（`:681-693`）。
- 铁律：BRIEF 第 4 条禁止访问生产源站/生产数据库/生产容器、不外发网络请求（`g0/BRIEF.md:14`）。因此本任务**未对 69/54/88/638 发起任何网络请求，也未查询生产库**。
- 结论：以下 4 个源的现场观察**全部为 `NOT_VERIFIED`**；仓库内仅有历史版本文档的旧记录，不能替代本轮 G0 实时取证。

## 1. 逐源核验矩阵

| 来源 ID | 讨论中提供的观察（未验证） | G0 状态 | 不能验证的原因 | 本轮需要的可执行环境与取证项 |
|---|---|---|---|---|
| 69 | 约 557 KB/s，缺少 Docker 完整下载样本（`taskbook-R0.1-base.md:120`） | **NOT_VERIFIED** | 禁止访问生产源/生产 DB；未做 Range 探测、未读 `proxy_speed`、未做持续下载测速。仓库内未找到 557 KB/s 或 69 的当前速度记录（`grep -rn "557\|0\.557" docs internal` 仅命中无关哈希/微秒数值；69 仅出现在历史双用途源清单） | 需所有者授权的隔离取证窗口：① 将 source 69 绑定到实际 Endpoint/BaseURL（不是只写 ID，§11.7 `:683`）；② 发 Range 探测并记录时间戳、HTTP 状态、`Content-Range`、`Docker-Content-Digest`、重定向链；③ 做持续下载测速（若用于完整 `proxy_speed` 口径需 ≥16MiB，见 `store/sources.go:15-18`；短探测只能标为实时探测，不得写 `proxy_speed`，§9.2 `:464`）；④ 在授权只读快照中核对最近 7 天 `proxy_speed` 的 docker 样本数与字节数。低于 1 MiB/s 时按 §9.1 不能作为接管目标（`:453-456`） |
| 54 | 约 258 KB/s；CDN 重定向后可能缺 Docker digest 头（`taskbook-R0.1-base.md:121`） | **NOT_VERIFIED** | 同上；未发起重定向链请求，未检查最终响应 `Docker-Content-Digest` 的存在/数量/格式，未测持续速度 | 同上，并额外：① 记录完整重定向链（每跳状态、Location 的 Host，不记录敏感 query/token）；② 检查最终 206/200 响应的 `Docker-Content-Digest` 是否缺失/重复/非 `sha256:<64hex>`；③ 持续测速并核对 `proxy_speed` 历史样本；④ 若确认缺 digest 或低于 1 MiB/s，按 §7.1/§9.1 拒绝接管（`:365`, `:457`） |
| 88 | 提供的观察为不支持 Range（`taskbook-R0.1-base.md:122`） | **NOT_VERIFIED** | 禁止访问生产源/DB；未发 Range 探测，未核对当前 `sources.range_cap` / `range_at` | 需授权环境对 88 的实际 Endpoint 发 Range 请求（例如 `bytes=0-0`），记录状态码、`Content-Range`、`Docker-Content-Digest`、重定向链与时间戳；并核对 `sources.range_cap`/`range_at` 的授权只读快照。`RangeCap != 1` 一律排除（§2.4 `:109`、§9.1 `:458`、`gateway/watch.go:328`） |
| 638 | 提供的观察为不支持 Range（`taskbook-R0.1-base.md:122`） | **NOT_VERIFIED** | 同上；历史文档曾记录 `range_cap=0`，但那是 3.5.22/3.5.23 时期记录，不能当 3.5.36 当前事实 | 同 88：授权环境实时 Range 探测 + 当前 `range_cap`/`range_at` 快照 + 时间戳与完整 Endpoint 绑定 |

## 2. 仓库内既有历史证据（仅供背景，不得当成本轮已验证事实）

以下均为旧版本验收/冻结文档中的**历史记录**，按 BRIEF 与任务书 §2.5 `:124` 不得写成「本轮代码审核/实时取证已独立验证」：

| 来源 | 历史记录 | 文件:行号 |
|---|---|---|
| 54、69、88、638 | 3.5.14 时期确认 6 个双用途 Source（54、69、71、86、88、638）均有 `docker_cap=1` 与 `ghcr_cap=1`，但只有 `(source_id, docker.io)` 策略、没有 `(source_id, ghcr.io)` 策略 | `docs/3.5.14-freeze.md:181`、`:199` |
| 54、69、88、638 | 3.5.4 冻结基线中属于 docker 旧候选 ID 列表；GHCR 旧候选含 54、69、88、638 | `docs/3.5.4-freeze-baseline.md:61-62`、`:85` |
| 54、88、638 | 3.5.22 部署后只读核对：生产 `preferred=1` 为 54、88、638；docker 维度 7 天内 ≥16MiB 样本：638=18、88=11、54=3 | `docs/3.5.22-acceptance.md:186-187` |
| 54、88、638 | 3.5.22 记录 `sources.range_cap`：54=1，88=0，638=0；docker 顺序 `[54,88]`，638 不在 docker 候选 | `docs/3.5.22-acceptance.md:253-254` |
| 88、638 | 3.5.22 记录 638 曾约 5 MB/s（`:155`），另处记录 638 实际约 0.74 MB/s（`:245`）；3.5.20/21 路线图记录 638 docker=6517 KB/s、ghcr=12914 KB/s，88 docker=783 KB/s、ghcr=3867 KB/s | `docs/3.5.22-acceptance.md:155,245`；`docs/3.5.20-3.5.21-roadmap.md:374,379,383-388` |
| 88、638 | 3.5.23 验收记录：生产星标仅 88（凤凰城）与 638（春川），其中 638 `range_cap=0`；曾因 638 为 200-only 候选触发回放失败路径 | `docs/3.5.23-acceptance.md:193`；`docs/3.5.23-switch-eligibility-freeze.md:15,25` |
| 69 / 54 速度 | 未找到 69=557 KB/s、54=258 KB/s 的仓库内记录；仅任务书 §2.5 提供该观察 | `taskbook-R0.1-base.md:120-121`（观察来源，不是仓库实测证据）；`grep -rn "557\|0\.557" docs internal` 未命中对应速度记录 |

- 历史文档内部速度记录已互相矛盾（638 在不同时间点为 6517 KB/s、约 5 MB/s、约 0.74 MB/s），进一步说明**必须实时复测**，不能沿用旧说法。
- 仓库内 fixture SQL（`cmd/db-migrate/fixture_3.4.6.sql`、`cmd/db-migrate/fixture_3.5.4.sql`、`docs/evidence/3.5.18/fixture.sql`）未命中 69/54/88/638 的源记录（`grep -rn "\b69\b\|\b54\b\|\b88\b\|\b638\b" ...` 无输出）；不存在可直接复现这 4 个生产源的本地 fixture。

## 3. 可执行环境要求（要解除 NOT_VERIFIED 至少需要什么）

1. **授权前提**：任务书 §11.8 `:709` 明确「真实现场源验证只有在明确授权且不会访问生产敏感数据时才可执行；默认只使用本地 fixture，不自动拨打生产源」。BRIEF 铁律 4 当前未授权，所以保持 `NOT_VERIFIED`。
2. **环境形态**：
   - 独立隔离取证主机/容器，具备到目标源站的出站网络，且**不连接生产数据库/生产容器、不读取生产凭据**；
   - 源 ID → 实际地址的绑定来自所有者提供的授权只读快照或导出（不是直接查生产 DB）；证据必须记录实际 Host/Endpoint、时间戳、版本、配置/策略代次；
   - 需要执行 HTTP 探测与持续下载（可限速/限流量），并保存响应头、重定向链（脱敏）、字节数与耗时。
3. **每源必测项（对应 §11.7 `:683-693`）**：
   - `RangeCap`：发 `Range: bytes=0-0` 或等价请求，确认是否严格 206 且 `Content-Range` 合法；`RangeCap != 1` 直接排除；
   - `Docker-Content-Digest`：最终响应头的存在性、唯一性、格式 `sha256:<64hex>`、与请求 URL digest 一致性；记录重定向后的最终响应头；
   - 速度：持续传输实测，至少覆盖 512 KiB 观测门槛（P1 探测要求，`taskbook-R0.1-base.md:551`）并判断是否达到 Blob 绝对底线 ≥1 MiB/s（§9.1 `:453`）；若要形成完整 `proxy_speed` 样本，需满足 ≥16MiB（`store/sources.go:15-18`）与 7 天有效期（`:42-44`）；
   - 历史样本：在授权只读快照中按 `kind=docker`、`bytes>=16MiB`、`ts>=now-7d` 统计每源样本数（普通最少 3 条，ghcr 2 条，`store/sources.go:655-658`）；
   - 认证/策略/重定向：确认仍走现有 Realm/Token、`withRegistryPolicy`、`RedirectTrust`，任何不可信/跨 Origin 候选源重定向失败关闭（`taskbook-R0.1-base.md:383,693`）。
4. **当前可执行替代**：仅能在本地隔离 Registry + 可控限速源做 §11.8 的机制验收（`taskbook-R0.1-base.md:695-709`）；本地 fixture 结果只能证明机制，不能把 69/54/88/638 的现场观察升级为已验证事实（§9.3 `:467-473`）。

## 4. G0 判定

- 69：`NOT_VERIFIED`（Range、Docker digest、持续速度、docker 完整样本数均未核验）
- 54：`NOT_VERIFIED`（CDN 重定向后 digest 头、速度、Range 均未核验）
- 88：`NOT_VERIFIED`（当前 RangeCap 未核验；历史记录为 0，仅背景）
- 638：`NOT_VERIFIED`（当前 RangeCap 未核验；历史记录为 0，仅背景）
- 在这些项取得授权实测证据前，3.5.36 不得引用上述现场观察作为已核实事实，也不得据此宣称实际提速（`taskbook-R0.1-base.md:124,471-473`）。
