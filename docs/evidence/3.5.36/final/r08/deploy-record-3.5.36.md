# 3.5.36 生产部署记录

日期：2026-12-22
候选提交：`fb25614`（feat/3.5.36-blob-handover，干净冻结态）
结果：**已上线生产**（ghcr.io/zggnh12345/mirror-lens:3.5.36）

## 发布链

1. 推送分支 `feat/3.5.36-blob-handover` 与标签 `v3.5.36` 到 GitHub（RC=0）。
2. GitHub Actions `docker` 工作流构建成功（run 2026-12-22T00:31:37Z），GHCR 镜像
   `ghcr.io/zggnh12345/mirror-lens:3.5.36` digest
   `sha256:defe7a5a49686d41ebf1f294c56e9a4fabd831618142bb49f9b1928a1f685813`。
3. 本地拉取校验：`mirror-lens 3.5.36 commit=fb25614... built=2026-12-22T00:31:59Z`，
   与候选提交一致。

## 部署前备份（prod-backup-3.5.36/，scratch，未入 git）

- 生产 DB 一致性快照：362,229,760 B，`integrity_check=ok`，Schema `3.5.27 / baseline 3.5.26`，
  SHA-256 `01cfa9c44c82bd5b18c9035be7765628f4069ca2cf39410e7099b035ff1db20f`。
- 生产配置 `config.yaml` 与旧容器 inspect JSON 已一并备份。

## 部署方式

- 按旧容器原参（traefik 网络、unless-stopped、config/data 双挂载、`TZ/DATA_DIR`、全部 Traefik/compose 标签）用新镜像创建容器，停旧起新；数据目录不变。
- 旧容器保留为 `mirror-lens-old-3535`（Exited 0，可随时切回）；新容器名恢复 `mirror-lens`。
- 未修改数据库结构与生产配置（`parallel.seamless_switch` 仍默认 false，未在生产开启）。

## 上线验证

- 启动日志首行：`mirror-lens 3.5.36 commit=fb25614...`。
- 容器内 `GET /v2/` 返回 `{}`，根路径返回 HTML 面板，`RestartCount=0`，无 error/fatal 日志。

## 回滚

- 镜像回滚：切回 `ghcr.io/zggnh12345/mirror-lens:3.5.35` 或启动保留的 `mirror-lens-old-3535` 容器。
- 数据：生产 DB 本身未做结构变更（3.5.36 无 Schema 改动）；紧急时用部署前快照恢复 `/data`。
- 代码：`git revert` 至 `89b077a` 基线（任务书 §16.3）。

## 已知限制（如实披露）

- 3.5.36 已知：`parallel.seamless_switch=true` 时大 Blob 走并行填充不触发接管（默认关闭，不影响默认行为）；统一修复留待 3.5.37（分支 `feat/3.5.37-parallel-handover`，计划 `docs/3.5.37-simple-plan.md`）。
