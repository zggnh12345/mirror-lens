# 3.5.34 全量实机验收证据（真实 NAS Docker 宿主机 / 隔离候选容器）

- 授权：所有者 2026-12-19 在确认“未做实机验收”后回复「授权」；按 `wish-driven-delivery` §4 全量实机验收硬门执行。
- 被测候选：代码 HEAD `1f63e610fe370ccf5124eb44568760d76479f728`（3.5.34）；本地构建镜像 `mirror-lens:3.5.34-acceptance`，image id `sha256:57ae885e6d825eed9849b13d94e2c490b2fb85dbc2eedc2aedc9abf24c0158a8`，label `revision=1f63e61...`、`version=3.5.34`。
- 实机环境：真实 NAS Docker 宿主机（Docker Server 28.5.2，宿主 Linux 6.18.18.c1274-trim，12th Gen Intel Core i3-12300T）；**隔离 staging 容器** `ml-accept-3.5.34`，端口 `0.0.0.0:18080->8080`，命名卷 `/data`、`/config`（无宿主目录 bind mount）。
- 生产容器 `mirror-lens` 保持 `ghcr.io/zggnh12345/mirror-lens:3.5.33`、运行中，未被替换/重启（见 `environment.txt`）；本次未做生产切换/部署。
- 数据来源：从生产容器流式复制 `mirror-lens.db`（含 WAL/SHM）、`secret.key`、`config.yaml` 到 staging 命名卷；副本 `PRAGMA integrity_check=ok`。仅在 **staging 副本** 中：重置管理员密码用于面板登录（值不落证据）、把 id=88/638 两行置为 legacy 空 `pin_host` + `confirmed`（id=88 旧 IP `129.153.90.135` 与真实解析一致；id=638 旧 IP `1.1.1.1` 与真实解析不一致）以实机验证迁移两条分支。

## 实机验收结果（全部原始日志在本目录）

| 项 | 实机结果 | 证据 |
|---|---|---|
| 版本/健康 | 容器内 `--version` = `mirror-lens 3.5.34 commit=1f63e61...`；`/healthz` 返回 `{"ok":true}` | `startup-version-health.log`、`environment.txt` |
| 问题 2 迁移（真实 DNS/真实副本库） | 凤凰城：INFO 补全 `gp.zzgg.eu.org:443`，旧 IP `129.153.90.135` 与真实解析一致，保持 `confirmed`、确认时间保留；春川：WARN 旧 IP 未通过一致校验，清旧 IP 转 `pending`，写入真实解析 `140.245.70.117`/IPv6，`pin_confirmed_at=0`；DB 读回与 API 一致 | `startup-version-health.log`、`migration-and-trusted.txt`、`runtime-logs.txt` |
| 面板真实浏览器 UI | Chromium 通过真实登录会话打开总览与设置→加速器：总览告警“信任中转需处理：春川（已按当前解析钉住新地址，待确认）”；信任中转面板显示凤凰城/春川与“已钉住·待确认 · v4 140.245.70.117 · v6 …” | `browser-ui.txt`（总览与面板 DOM 文本）、`browser-settings-trusted.png`（设置→加速器真实截图） |
| 问题 2 真实信任中转链路 | 经 staging 真实网络请求 Docker Hub manifest/layer 由 `X-Ml-Source: 凤凰城` 供货；3.87MB layer 下载后 SHA-256 与上游 digest 一致；第二次请求 `X-Ml-Cache: HIT`；raw GitHub 代理 200 | `real-network-proxy.log` |
| 问题 3 HTTP/2 降级（真实网络） | 实机运行日志出现真实 `上游 HTTP/2 连接失效（GET ghproxy.net / docker.mybacc.com），已降级 HTTP/1.1 重试一次`，后续请求/面板接口正常；全程无 `UPSTREAM_TIMEOUT`/panic/FATAL | `real-network-proxy.log`、`runtime-logs.txt` |
| 问题 1 + 既有功能回归 | 实机探测/discover 活跃期间连续 8 次真实 manifest 请求 8/8 HTTP 200；无 `scheduler config epoch superseded`/超时/panic；面板总览/设置/加速器页面真实加载；Docker Hub manifest/多层 layer 真实代理与缓存命中正常 | `real-network-proxy.log`、`runtime-logs.txt`、`browser-ui.txt` |

## 边界与说明

- 这是隔离 staging 容器在真实目标机/真实 Docker 运行时/真实网络/真实浏览器上的全量实机验收，不包含生产切换或部署（超出本次授权）；生产容器与生产数据未被修改。
- staging 副本为了验收做的两处人为前置（重置副本管理员密码、造 legacy 行）已在上面明示；原生产库保持原样。
- 验收后已停止并删除 staging 容器与命名卷，证据保留在本目录；`runtime-logs.txt` 含完整启动/运行日志（无凭据/token/密码）。
