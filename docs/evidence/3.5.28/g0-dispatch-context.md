# G0 专项取证统一上下文

## 身份

- 代码基线：`a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8`
- 取证 HEAD：`d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`
- 工作树：`/opt/data/cache/scratch/g0-baseline`
- 活动任务书：`docs/drafts/3.5.28-r26/3.5.28-版本总任务书-R0.26.md`，Git Blob `f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb`
- UI 修订稿：`docs/drafts/3.5.28-r14/3.5.28-UI-Spec-§16-修订稿-R0.14.md`，Blob `e591090f2ded6bdb2c9e51752bfec74a8e1748c0`

## 规则

- 只读代码、任务书和现有证据；只写分配给自己名下的 `docs/evidence/3.5.28/*.md`。
- 不修改生产代码、测试、Schema、配置、CI；不提交、不推送。
- 每条结论必须带 `文件:行号` 和可复核的代码事实；区分 `CONFIRMED`、`CONTRADICTION`、`UNVERIFIED`。
- 不得把设计文字当实现事实；不得把静态审查写成运行时测试通过。
- 发现矛盾按 P0/P1/P2 记录，P0/P1 不得因“多数意见”关闭。
- 生成时间统一写 `2026-12-06`；作者写 `Hermes G0 subagent`。
- 文件头写：代码基线、HEAD、任务书 Blob、审查范围、方法、限制。

## 任务书关键章节

- §2 P0：Endpoint 身份和生命周期唯一规则，约 `:271-396`
- §3 P1：Realm、事务、配额和准入契约，约 `:397-1047`
- §5 WP-FIP-PREP，约 `:1231-1768`
- §6.5 Endpoint 专项取证问题，约 `:1912-1969`
- §7 G0 三线独立审查，约 `:2009-2067`

## 基线测试事实

- `gofmt -l .`、`git diff --check`、`go build ./...`、`go vet ./...` 通过。
- 常规 `TMPDIR=/tmp` 下 `go test ./...` 与 `go test -race ./...` 通过。
- `/opt/data` btrfs 下仅 `TestMigrateModePreserved` 因新建文件被强制 `0700` 失败；已定位为测试夹具环境依赖。
