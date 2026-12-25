# G5-real（3.5.38，真机验收）

- candidate: a318affba6e4acc9d2deaff56530891446f7130f（image `mirror-lens:3.5.38-cand`，labels version=3.5.38 / revision=a318aff）
- 运行时：宿主 Docker 28.5.2；命名卷 `ml-3538-data`→/data、`ml-3538-config`→/config；临时容器 `ml-3538-accept`（网络 ml3538net，不 bind mount 宿主目录，未触碰生产容器）
- 数据：合成空库 + 26 个内置候选源（首次启动 seed），非生产副本
- 已完成项：
  - 启动版本与健康：`/api/me` version=3.5.38，`/healthz` ok，容器日志见 `runtime-logs.txt`
  - `/metrics` 鉴权现状：默认 `RequireToken=false`，无凭据返回 200（`startup-version-health.log`）
  - 真实网络：docker.io `library/alpine:latest` manifest GET 200（digest sha256:deacde40…，`X-Ml-Cache: MISS` → 第二次 `HIT`，`X-Ml-Source: docker.1ms.run`）；ghcr 路径返回 302（重定向）
  - 配置模板写入 `/config` 需卷对 uid 10001 可写（首次失败已在日志，修正卷权限后重启正常）
- 阻塞项（REAL_ACCEPTANCE_BLOCKED）：
  1. 真实浏览器验收：本会话无可用浏览器（无 chromium/playwright，browser_exec 在无人值守 turn 被拒），未能执行登录后 DOM 轮询与截图；`browser-ui.txt`/截图缺失。
  2. 生产副本数据：属外部授权边界（§2.4），无口令不取，已按合成数据完成可做项。
  3. F02 抑制在真容器的私有认证路径：合成默认配置未启用 private auth hosts，抑制机制由 G5-controlled 覆盖。
  4. F03 每日清理：真实容器需 24h tick 才触发，本次会话内由 G5-controlled 覆盖。
- 结论：G5-real 未完成全部用例 → `REAL_ACCEPTANCE_BLOCKED`，`CANDIDATE_READY=false`（不得宣称可发布）。

清理：临时容器 `ml-3538-accept`、卷 `ml-3538-data`/`ml-3538-config`、网络 `ml3538net` 在收尾时删除；候选镜像保留。
