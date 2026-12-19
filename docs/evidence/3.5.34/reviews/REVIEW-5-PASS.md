# Mirror Lens 3.5.34 全量实机验收证据 复核报告（第 5 轮）

- 复核对象：仓库 `/opt/data/cache/scratch/ml-3.5.34/repo`，HEAD `0ae72fd`（仅 `docs/evidence/3.5.34/g5-real/` 与 README/SHA256SUMS 新增；代码 HEAD `1f63e61`）
- 复核范围：`docs/evidence/3.5.34/g5-real/` 全部文件 + `docs/evidence/3.5.34/README.md` 新增「G5 全量实机验收」章节
- 复核方式：只读检查 + 只读命令（`git show`、`sha256sum -c`、`docker info/inspect/images/ps/volume/history/save`、`go version -m`、DNS 解析、真实 Docker Hub digest 回读）；未修改/提交任何仓库文件（`git status --short` 为空）
- 结论：**VERDICT: PASS**（无 P0/P1 阻断；证据真实、可独立交叉验证；下列 P2/P3 为记录完整性/披露口径问题）

## 1) 是否真是真实目标机/真实容器/真实网络/真实浏览器（非本地 httptest/mock）

**结论：是。** 复核用独立来源逐项对上了归档证据，不是只读文本：

| 核对项 | 复核命令/来源 | 结果 |
|---|---|---|
| 目标机确为 NAS Docker 守护进程 | `docker info --format '{{.Name}} {{.OperatingSystem}} {{.ServerVersion}} {{.DockerRootDir}}'` | `Fnos` / `Debian GNU/Linux 12 (bookworm)` / `28.5.2` / `/vol1/docker`；与 `environment.txt` 的 `DOCKER_SERVER=28.5.2`、卷路径 `/vol1/docker/volumes/...` 一致 |
| 候选镜像当时真实存在且 id/labels 与证据一致 | 复核 10:54 执行 `docker inspect mirror-lens:3.5.34-acceptance` | `sha256:57ae885e6d825eed9849b13d94e2c490b2fb85dbc2eedc2aedc9abf24c0158a8`，`created=2026-12-19T02:50:08Z`，labels `revision=1f63e61…`、`version=3.5.34`、`created=2026-12-18T08:04:38.309Z`，与 `environment.txt:6` 逐字一致 |
| 镜像内容来自本仓库真实构建 | 提取残留未打标签派生镜像 `983b20f17392` 内二进制：`./bin983 --version`、`go version -m bin983` | `mirror-lens 3.5.34 commit=ef998667… built=2026-12-19T02:48:52Z`；`go1.27.3`、`CGO_ENABLED=0`、`-trimpath=true`、`vcs=git`、`vcs.revision=ef998667…`、`vcs.modified=false` → 该派生流程确实用本仓库提交构建，非伪造 |
| 真实 Docker Hub 上游 | 复核现场用匿名 token 请求 `registry-1.docker.io/v2/library/alpine/manifests/latest` | index digest `sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e`（9218 B）、amd64 manifest `sha256:4982316723c1242097cdb63f1362899011d8f95168da8a619a774453b7d9e1c1`（1022 B）、layer `sha256:da0a1c98e295b19bf90c5840431e659b00b7b814a34fb0f154b38040131cf2a1`（3873817 B），与 `real-network-proxy.log` 的响应头/`body_digest`/`layer_sha256` 全部一致 |
| 真实 DNS | `getent ahosts`/`dig` `gp.zzgg.eu.org`、`gp.suwa.eu.org` | `129.153.90.135`；`140.245.70.117` + `2603:c024:10:d9ee:0:3982:3cdf:d2e9`，与 `migration-and-trusted.txt` 完全一致 |
| 真实浏览器渲染 | 目视 `browser-settings-trusted.png`（780×380） | 真实 Chromium 渲染：`admin - v3.5.34`、加速器 tab 高亮、`docker pull 172.17.0.1:18080/library/alpine:3…`、`https://172.17.0.1:18080/raw/...`；中文为缺字体方框（tofu） |
| 生产容器未重启/未替换 | `docker inspect mirror-lens` | `Image=ghcr.io/zggnh12345/mirror-lens:3.5.33`、`StartedAt=2026-12-18T08:20:42.626627925Z`、`RestartCount=0`，与 `environment.txt:10` 逐字一致；`ghcr…:3.5.33` image id `8f1fef4def04` 未变 |
| 容器/卷已清理 | `docker ps -a`、`docker volume ls` | 无 `ml-accept-3.5.34` 容器、无 `ml-accept-3.5.34-*` 卷 |

内部一致性（进一步排除拼接/伪造）：

- `real-network-proxy.log` 层请求 `X-Request-Id: 63ca8fff6e26f371` 在 `runtime-logs.txt` 10:51:48.965 出现同一 `request_id` 的「候选源跨 Origin 重定向拒绝」（`source_id:54`），时间线与 `SourceCandidates(docker)`（10:51:32/42/53、10:52:13…）及响应 `Date` 头（10:51:32/42/54、10:52:06）逐秒对齐。
- 日志文本与代码逐字一致：`internal/safehttp/transport.go:122`、`internal/api/relay_pin.go:165,175`、`internal/api/trusted_api.go:106`、`internal/api/web/settings.html:1108,1129-1134`；缓存 HIT 的 `Last-Modified == Date`、无 `X-Ml-Source`，与 `registry.go:353-377` `writeBlobFile` 的 `http.ServeContent(..., g.now(), f)` 行为一致；响应头大小写 `X-Ml-Cache` 与 Go `Header.Set` 规范化一致。
- `runtime-logs.txt` 的 `janitor: 231 条索引指向的文件已不存在` 与「只复制 db/secret/config、未复制缓存文件」一致。
- `/healthz` 的 `ts=1797648795` = `2026-12-19T10:53:15+08:00`，与 `environment.txt` 的 `DATE` 完全一致。
- 无 `httptest`/本地 mock 迹象；`real-network-proxy.log` 的响应头、digest、跨 Origin 拒绝、并行填充单流回退均为真实运行期产物。

## 2) 环境、镜像 id/label/version、容器隔离、生产未动、数据副本与人为前置是否如实披露

**结论：主要项已如实披露；镜像来源与若干记录细节不完整（P2/P3）。**

已如实披露：
- 隔离 staging 容器 `ml-accept-3.5.34`、`0.0.0.0:18080->8080`、命名卷 `/data`/`/config`、无 bind mount（`environment.txt:5,8`；与生产 bind mount 形态不同已可辨）。
- 生产容器保持 3.5.33 运行中、未切换/部署（`g5-real/README.md:6`，复核已验证）。
- 数据来自生产 `mirror-lens.db`（含 WAL/SHM）/`secret.key`/`config.yaml` 复制，副本 `integrity_check=ok`（`g5-real/README.md:7`、`migration-and-trusted.txt:4`）。
- 人为前置两处：重置 staging 副本管理员密码（值不记录）、造 id=88/638 两条 legacy 空 `pin_host`+`confirmed` 行（`g5-real/README.md:7`、`README.md:62`）。
- 验收后删除 staging 容器与命名卷（复核已验证）。

未披露/不精确（详见 Findings）：
- 候选镜像是**基于生产 3.5.33 镜像派生**（`COPY` 二进制 + `LABEL`），不是用仓库 `Dockerfile` 构建；`org.opencontainers.image.created` 标签 `2026-12-18T08:04:38.309Z` 与镜像实际创建 `2026-12-19T02:50:08Z`、二进制 `built=2026-12-19T02:50:07Z` 矛盾（同一 `BUILD_DATE` 不可能同时产生）；`README.md:4` 的「label revision/version 匹配」是手工打标，属循环自证；未记录镜像内二进制 SHA-256（G4 的 `0ca3db…` 是无 ldflags 的另一产物，不覆盖验收二进制）。
- `environment.txt:2` 的 `HOST=… 2a1d741158c9` 是执行 CLI 的 agent 容器主机名，不是 NAS 宿主机；未记录 `docker info` 的 `Name=Fnos`/`DockerRootDir=/vol1/docker` 或 `DOCKER_HOST`。
- `pin_confirmed_at=123` 是单测夹具魔数（`relay_migration_test.go:20`），README 写「确认时间保留」未说明是造值（1970-01-01）。
- 生产数据「未被修改」只有容器层（StartedAt/RestartCount）佐证，未记录生产库读回/哈希/mtime。

## 3) 迁移两条分支、面板告警、真实代理下载 SHA/缓存命中、HTTP/2 降级日志、8/8 请求、浏览器 DOM/截图是否互相一致

- **迁移两条分支：一致且真实。** 凤凰城 INFO 补全 `gp.zzgg.eu.org:443`、保持 confirmed、`pin_confirmed_at` 保留（123）；春川 WARN 清旧 IP 转 pending、写入 `140.245.70.117`/IPv6、`pin_confirmed_at=0`；`migration-and-trusted.txt` 的 API 与 DB 读回一致，真实 DNS 与记录一致。第三条分支（解析失败→unresolved 窗口）与 fail-closed 未在实机跑（见 §5）。
- **面板告警：一致。** `/api/alerts` 仅 `638 春川 pending`（`migration-and-trusted.txt:1`），总览文案由 `index.html:460`/`settings.html:1108` 拼出「信任中转需处理：春川（已按当前解析钉住新地址，待确认）」，与 `browser-ui.txt:1` 一致；`settings.html:1129-1134` 的 `badge + ' · ' + dns` 精确生成 `已钉住·待确认 · v4 … · v6 …`，与 `browser-ui.txt:2` 一致（该格式无法从 API JSON 直接抄出，属真实 DOM 的正向信号）。
- **真实代理下载 SHA/缓存命中：一致。** 首次 layer `X-Ml-Cache: MISS`、`X-Ml-Source: 凤凰城`、`Content-Length: 3873817`、`layer_sha256=da0a1c98…` 与上游 digest 一致；二次 `X-Ml-Cache: HIT`、`Docker-Content-Digest: da0a1c98…`、无 `X-Ml-Source`，与 `writeBlobFile` 代码路径一致；manifests 的 digest 亦与今日真实 Docker Hub 一致。
- **HTTP/2 降级日志：一致。** `runtime-logs.txt` 10:50:45/46/47（`ghproxy.net` ×3）、10:50:56（`docker.mybacc.com`）出现 4 条 `上游 HTTP/2 连接失效（GET <host>），已降级 HTTP/1.1 重试一次`，与 `transport.go:122` 格式一致；全程 `grep -c 'UPSTREAM_TIMEOUT|panic|FATAL|superseded' = 0`。注：真实日志只证明「降级重试被触发」，未证明该次降级重试成功（`raw GitHub 200` 无时间戳，无法绑定到具体请求）。
- **8/8 请求：数字一致但不可独立回溯。** `real-network-proxy.log:58-67` 有 `req1..req8=200`、`OK=8 BAD=0`，与 README 一致；但该段无时间戳、无 `X-Request-Id`、无脚本 argv，`runtime-logs.txt` 中无对应逐请求记录，无法核对是否落在 `runner: tier3`（10:51:08–10:52:34）窗口内。`runner: tierN done, 0 checks` 的 0 是 `internal/runner/runner.go:469` 硬编码（既有日志缺陷），不能据此证明探测活动；「探测活跃」只能由 tier3 时间跨度间接支撑。
- **浏览器 DOM/截图：不完全一致。** 截图 `browser-settings-trusted.png` 是「设置→加速器」顶部（「下载代理与缓存」的 Docker / GitHub Raw 两行），**不含**「信任加速站」面板（`settings.html:198` 该面板默认 `hidden`，需点「管理」），且中文全为 tofu；证据未注明字体限制（skill §5 要求注明）。「信任中转面板显示凤凰城/春川…」仅有 `browser-ui.txt:2` 两行文本，无 URL/选择器/浏览器版本/UA/fetch hook。文件名 `browser-settings-trusted` 易被读成「信任面板截图」，实际不是。
- **请求日志：** `runtime-logs.txt` 有 `POST /api/login 200`（10:50:22）及 `/api/me`、`/api/alerts`、`/api/trusted`、`/api/settings`、`/api/accel/stats` 等 73 个 request_id，可支撑「真实登录会话 + 面板加载」。

## 4) 是否满足 wish-driven-delivery「全量实机验收」硬门

| 硬门条目 | 判定 | 说明 |
|---|---|---|
| 真实目标机/系统/运行时（与生产同形态） | 满足 | NAS Docker 28.5.2 / Fnos / `/vol1/docker`；同内核、同 i3-12300T；容器以 `1000:1000` 运行，与生产一致 |
| 镜像 digest 或二进制 SHA-256 | 满足（偏弱） | image id `sha256:57ae885e…` 已记录且复核时存在；**未记录镜像内二进制 SHA-256**，且镜像在复核期间被删（非本复核所为），现已无法对二进制取哈希 |
| 配置与数据副本来源 | 基本满足 | 文字披露来源与副本 `integrity_check=ok`；无复制命令 argv/退出码、无源/目标文件哈希或行数 |
| 逐项功能用例与真实结果 | 满足（有边界） | 5 项表 + 原始日志；失败/边界分支未全覆盖（见 §5） |
| 真实网络/真实上游 | 满足 | 真实 Docker Hub + raw GitHub；digest 可独立回读一致 |
| 面板真实浏览器交互证据（DOM/截图/请求日志） | 形式满足、质量偏弱 | DOM/截图/请求日志三者都有；但截图不含被引用的信任面板、tofu 未注明、DOM 无出处 |
| 命令 argv/退出码/原始日志 | 部分满足 | 仅 `startup-version-health.log` 有 2 条 `CMD=`（无 RC）；`real-network-proxy.log` 的 `CMD` 用 `-H Accept:...` 省略；DB/API/浏览器/8 次循环均无 argv/RC |
| 不得用本地受控替代 | 满足 | 无 httptest/mock 迹象；真实容器/网络/浏览器/daemon |
| 未覆盖项如实登记 | 未满足 | README 称「全量」，未列出未覆盖的失败/边界分支 |

## 5) 未覆盖的实机功能边界

1. 问题 2 迁移第三条分支（DNS 解析失败 → unresolved 迁移窗口）仅受控 G5，实机未跑。
2. 信任中转全部候选失败 fail-closed、不重复派发已尝试源：仅受控 G5，实机未跑。
3. HTTP/1.1 降级对 POST/非幂等不重试：仅单测；真实日志只证明 GET 降级尝试，未证明该次重试成功。
4. 旧版 3.5.33 读取迁移后副本库：仅受控 G5（非真实 3.5.33 容器）。
5. 缓存淘汰/配额、Range/HEAD、git clone、跨站竞速、面板「确认」按钮流程、设置写入等：实机未跑。
6. 生产数据未修改：未做生产库读回（如 id=88/638 仍为原状态）或前后哈希。

上述均不改变本次核心结论（三条问题链路在真实环境的正常路径与主要失败路径均已跑通），但「全量」措辞应收窄或在 README 中显式登记为「未覆盖，见受控 G5」。

## Findings

| 级别 | 位置 | 说明 | 建议 |
|---|---|---|---|
| P2-1 | `g5-real/README.md:4`；`g5-real/environment.txt:6`；`g5-real/README.md:24` | 候选镜像是**基于生产 3.5.33 镜像派生**（复核 `docker history`：`LABEL` + `COPY file:5412aaae… in /usr/local/bin/mirror-lens` 两层叠加在 `VERSION=3.5.33 COMMIT=b5c91e9 BUILD_DATE=2026-12-18T08:04:22Z` 基础层之上），并非仓库 `Dockerfile` 构建；`org.opencontainers.image.created=2026-12-18T08:04:38.309Z` 与镜像实际创建 `2026-12-19T02:50:08Z`、二进制 `built=2026-12-19T02:50:07Z` 矛盾（同一次构建的 `BUILD_DATE` 应同时进入 label 与 ldflags）；「label revision/version 匹配」为手工打标、循环自证；未记录镜像内二进制 SHA-256。 | 在 README 写明镜像派生方式与基础镜像；修正/说明 `created` 标签；补记镜像内二进制 `sha256sum` 与 `go version -m` 输出（含 `vcs.revision`、`vcs.modified`），使身份不依赖手工 label。 |
| P2-2 | `g5-real/browser-settings-trusted.png`；`g5-real/browser-ui.txt`；`g5-real/README.md:15` | 截图只到「设置→加速器」顶部（Docker/GitHub Raw 两行），**不含**被引用的「信任加速站」面板（`settings.html:198` 默认 hidden，需点「管理」），文件名与内容不符；中文全为 tofu，未注明字体限制（skill §5 要求）；`browser-ui.txt` 仅 2 行文本，无 URL/选择器/浏览器版本/UA/`window.fetch` hook。 | 补一张展开信任面板（含凤凰城/春川与「已钉住·待确认」）的截图，或在 README 注明「DOM 为准、截图缺 CJK 字体且未展开面板」；`browser-ui.txt` 补来源（URL、选择器、Chromium 版本/UA、提取方式）。 |
| P2-3 | `g5-real/environment.txt:2`；`g5-real/README.md:5` | `HOST=… 2a1d741158c9` 是执行 CLI 的 agent 容器主机名，不是 NAS 宿主机；缺 `docker info`（`Name=Fnos`、`OperatingSystem=Debian 12`、`DockerRootDir=/vol1/docker`）或 `DOCKER_HOST`。复核现场 `docker info` 已确认守护进程确为 NAS，结论成立，但证据文件本身不足以自证。 | 记录 `docker info` 关键字段与 `DOCKER_HOST`/连接方式，替换或并列 `HOST=` 行。 |
| P2-4 | `g5-real/README.md:18`；`g5-real/real-network-proxy.log:58-67` | 「8/8 请求」无时间戳、无 request_id、无脚本 argv，无法与 `runtime-logs.txt` 逐请求对齐，也无法证明落在探测窗口内；`runner: tierN done, 0 checks` 的 0 是 `runner.go:469` 硬编码，不能作为探测活动证据。 | 归档 8 次循环的脚本/argv/起止时间与每次 request_id（或服务端逐请求日志），并在 README 说明探测活动以 tier3 时间跨度为准。 |
| P2-5 | `g5-real/README.md:22`；`docs/evidence/3.5.34/README.md:60-65` | 称「全量实机验收」，但未登记未覆盖的失败/边界分支（见 §5）。 | 增「未覆盖」清单并指向受控 G5 对应日志，或把措辞改为「核心链路实机验收 + 受控失败分支」。 |
| P3-1 | `g5-real/README.md:14`；`g5-real/migration-and-trusted.txt:5` | `pin_confirmed_at=123` 是单测夹具占位值（`relay_migration_test.go:20`），「确认时间保留」未说明是造值；id=88 的「旧 IP」直接取当前解析，属构造性一致（已披露 IP，但非历史 pin 的独立校验）。 | 在 README 注明该值来自人为前置（占位值），避免读成真实确认时间。 |
| P3-2 | `g5-real/README.md:24` | 复核开始时（10:54）tagged 镜像仍在，10:56 复核中已不存在（非本复核删除）；NAS 上仍残留未打标签派生镜像 `983b20f17392`（~42MB，labels `3.5.34`/`1f63e61`，内含 `ef99866` 构建的候选二进制）。README 只说删了容器/卷，未提镜像。 | 记录镜像清理状态；删除或标注残留 dangling 镜像，避免候选二进制留在宿主机。 |
| P3-3 | `g5-real/environment.txt:8` | staging 以 `0.0.0.0:18080` 发布，卷内含生产 `secret.key` 副本与重置后的管理员口令，测试期间对 LAN 暴露；证据未说明是否限制来源/暴露时长。 | 记录暴露面与访问控制（如绑定 127.0.0.1 或仅测试期开放），或说明已评估风险。 |
| P3-4 | `g5-real/README.md:22`；`g5-real/environment.txt:10` | 「生产数据未被修改」仅由生产容器 `StartedAt`/`RestartCount` 佐证，未记录生产库读回（id=88/638 原状态）或前后哈希/mtime。 | 补一条只读生产库读回或文件 mtime/哈希对照。 |

## 复核执行记录

- `sha256sum -c docs/evidence/3.5.34/SHA256SUMS`：65/65 OK，无失败；目录内除 `SHA256SUMS` 外无未收录文件（`g5-real/` 8 个文件全部在清单内）。
- `docker info`：`Fnos | Debian GNU/Linux 12 (bookworm) | 28.5.2 | /vol1/docker | x86_64`。
- `docker inspect mirror-lens`：`7e06f93d… | ghcr.io/zggnh12345/mirror-lens:3.5.33 | running | 2026-12-18T08:20:42.626627925Z | RestartCount=0`。
- 10:54 `docker inspect mirror-lens:3.5.34-acceptance`：`sha256:57ae885e…`，labels 与 `environment.txt:6` 一致；10:56 该 tag 已不存在（非本复核删除）；`docker ps -a`/`docker volume ls` 无 `ml-accept-3.5.34` 容器/卷。
- `docker history --no-trunc mirror-lens:3.5.34-acceptance`（删除前）：顶层 `LABEL` + `COPY … /usr/local/bin/mirror-lens`，基础层为 3.5.33 镜像（`VERSION=3.5.33 COMMIT=b5c91e9… BUILD_DATE=2026-12-18T08:04:22Z`）。
- 残留镜像 `983b20f17392` 提取二进制：`--version` = `mirror-lens 3.5.34 commit=ef998667… built=2026-12-19T02:48:52Z`；`go version -m` = `go1.27.3`、`CGO_ENABLED=0`、`-trimpath=true`、`vcs.revision=ef998667…`、`vcs.modified=false`。
- 真实 Docker Hub 回读：index `deacde40…`(9218B)、amd64 manifest `49823167…`(1022B)、layer `da0a1c98…`(3873817B)，与 `real-network-proxy.log` 一致。
- DNS：`gp.zzgg.eu.org`→`129.153.90.135`；`gp.suwa.eu.org`→`140.245.70.117`/`2603:c024:10:d9ee:0:3982:3cdf:d2e9`，与证据一致。
- `grep -c -E 'UPSTREAM_TIMEOUT|panic|FATAL|superseded' runtime-logs.txt` = 0；`/healthz` ts `1797648795` = `2026-12-19T10:53:15+08:00`。
- 未修改/提交仓库任何文件（`git status --short` 为空）；临时文件仅在 `/opt/data/cache/scratch/review5`。

VERDICT: PASS
