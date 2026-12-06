# 3.5.28 G0 基线取证

- 取证标识：G0-3.5.28-20261206
- 执行者：Hermes Agent（无人值守 G0 基线）
- 执行时间：2026-12-06T16:44:29+08:00
- 代码基线：`a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8`
- 取证 HEAD：`d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`（detached worktree）
- 分支来源：`3.5.28`
- 取证工作树：`/opt/data/cache/scratch/g0-baseline`
- 工作树状态：取证开始时 `git status --short` 为空
- 方法：在 detached worktree 上按任务书 §6.4 执行基线命令并留存原始日志，另做只读代码分析。
- 限制：未运行服务、未做真实网络/DNS/TLS/凭据测试；详细边界见本文“取证边界”节。
- 活动任务书：`docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md`
  - Git Blob：`f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb`
  - 文件 SHA-256：`c166a5493b60f22ac4d0fcc4835f8aaa92c4189ad8797491a139c49f6950ce04`
  - 阶段一提交：`bb6157cc65324a443aef6da327b5a84c4130038e`
- 身份清单：`docs/drafts/3.5.28-r26/3.5.28-R0.26-身份清单.txt`
  - Git Blob：`adf187055bbf8c127c64e2865a1cf26135cb2b26`
  - 文件 SHA-256：`c608807358b1f0ffc392d1987fa7cbb6b203c32ba4a787902980724b1e44d6c4`
  - 阶段二提交：`d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`
- UI 修订稿：`docs/drafts/3.5.28-r14/3.5.28-UI-Spec-§16-修订稿-R0.14.md`
  - `UI_REVISION_BLOB_SHA=e591090f2ded6bdb2c9e51752bfec74a8e1748c0`
  - `UI_REVISION_FILE_SHA256=fd5e6accbe39aa3b30a5e5fb1daaf2177d730d3f5cbcd956ea6664a303094878`
  - `UI_SPEC_BLOB_SHA=5ec0224821bc52bf47310414229adf8850e813e7`
  - `UI_EFFECTIVE_SPEC_BLOB_SHA=PENDING`
  - `UI_MERGE_OR_WAIVER_STATUS=PENDING`

## 环境

- 操作系统：Linux `cada96c7a9bb`，内核 `6.18.18.c1186-trim`，`x86_64`
- CPU：12th Gen Intel(R) Core(TM) i3-12300T，8 vCPU
- 内存：31 GiB（取证时可用约 21 GiB）
- Go：`go1.27.3 linux/amd64`
- `CGO_ENABLED=1`
- 工具链路径：`/opt/data/cache/scratch/toolchains/go`
- `GOPATH`：`/opt/data/cache/scratch/g0-gopath`
- `GOCACHE`：`/opt/data/cache/scratch/g0-gocache`
- `GOTOOLCHAIN=local`

## 源码规模

- 跟踪的 `.go` 文件：577 个
- `.go` 文件总行数：125,734
- 前端文件：`internal/api/web/index.html`、`internal/api/web/settings.html`、`internal/api/web/app.css`

## 取证边界

- 本阶段未修改生产代码、数据库、生产配置、Schema、CI。
- 本阶段未提交、未推送、未创建实施分支。
- 本阶段只运行基线构建、静态检查和测试，并做只读代码分析。
- 本阶段不构成 G1 设计通过、G2 实施授权、生产发布或冻结。
- `TestMigrateModePreserved` 在 `/opt/data` 上出现的权限差异见 `baseline-test-report.md` 与 `g0-findings.md`，按环境差异记录，不预判为代码回归。
