# G5-real（3.5.38，真机验收）

- candidate: 42fc9042a108cd9f399fecfdc224c8613a9d4e86（C1 热路径优化后重跑，HTTP 项已重验）
- 镜像：`mirror-lens:3.5.38-cand`（id sha256:253a1f67…，labels version=3.5.38 / revision=42fc9042a108cd9f399fecfdc224c8613a9d4e86）
- 运行时：宿主 Docker 28.5.2；命名卷 `ml-3538-data`→/data、`ml-3538-config`→/config；临时容器 `ml-3538-accept`（网络 ml3538net，`-p 0.0.0.0:18080:8080`，不 bind mount 宿主目录，未触碰生产容器 `mirror-lens`）
- 数据来源：合成空库 + 26 个内置候选源（首次启动 seed）+ 运行时发现 13 个候选；**未读取生产副本**（§2.4 未授权，按默认合成数据执行）
- 人为前置：`/config` 卷 `chown -R 10001:10001`；通过 `POST /api/setup` 建立临时验收账号（密码不回显/不落证据）；未修改任何代码或镜像

## 逐项结果

| 项 | 结果 | 证据 |
|---|---|---|
| 启动与版本 | PASS | `--version` = `mirror-lens 3.5.38 commit=a318aff…`；`/healthz` ok；`/api/me` version=3.5.38（`startup-version-health.log`、`runtime-logs.txt`） |
| `/metrics` 鉴权现状 | PASS | 默认 `RequireToken=false`，匿名 GET `/metrics` 200（`startup-version-health.log`） |
| 真实网络（公共 Registry） | PASS | docker.io `library/alpine:latest` index/manifest/config-blob 均 200；`X-Ml-Source` 为信任中转（docker.1ms.run / dockerproxy.net）；blob `sha256` 与 digest 一致；第二次请求 `X-Ml-Cache: HIT`（`real-requests.log`） |
| 真实浏览器 | PASS | 登录后注入会话 cookie，采集总览 / 设置（加速器面板）/ 跨站竞速 DOM 与独立截图（`browser-ui.txt`、`browser-overview.png`、`browser-settings.txt`、`browser-settings.png`、`browser-cross.txt`、`browser-cross.png`）；总览显示 `v3.5.38`、39 源；跨站竞速显示 outcome=fail（3.5.38 语义，3.5.39 才引入 noop） |
| F02 正常 Bearer 协商不退化 | PASS | 匿名→Bearer 协商→manifest 200（docker.io 真实上游） |
| F02 抑制隔离/失效/不绕过 | 由 G5-controlled 覆盖 | 真容器未配置 private_auth 凭据 Host（无可用私有源凭据）；机制验收见 `g5-controlled/controlled-tests.log` 17 项 TestAuthFail* |
| F03 每日清理与 7 天边界 | 由 G5-controlled 覆盖 | 真容器 24h tick 才触发，会话内不可观测；见 `g5-controlled` 5+2 项 Prune 测试；`source_events` 表存在且启动正常 |
| 回归（面板/下载/源健康） | PASS | 面板各页可用；下载 digest 一致；`/api/sources` 6 usable/39 源；无 panic/FATAL/UPSTREAM_TIMEOUT（`runtime-logs.txt`） |

## 结论

G5-real 逐项可执行项全部 PASS；生产副本项按 §2.4 未读取（合成数据默认）；F02 抑制隔离与 F03 24h 清理由 G5-controlled 覆盖并在上表标注边界。
`CANDIDATE_READY` 仍取决于 G6/G7/G8（按门禁顺序继续）。

清理：验收后删除临时容器 `ml-3538-accept`、卷 `ml-3538-data`/`ml-3538-config`、网络 `ml3538net` 与临时 cookie 文件；候选镜像保留；生产容器 `mirror-lens` 未被替换或重启。
