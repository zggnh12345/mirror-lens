# 3.5.28 G0 基线测试报告

- 代码基线：`a5be2d4fe8858b0dad9ca3f40aaf9508b22327d8`
- 取证 HEAD：`d50bbcd7aada0b36bf49430a341a9ff9a5699a9e`
- 工作树：`/opt/data/cache/scratch/g0-baseline`
- Go：`go1.27.3 linux/amd64`
- 原始日志目录：`/opt/data/cache/scratch/g0-baseline-evidence`
- 任务书 Blob：`f3f89bfc08d5624dd5d0860ed2d77e0cebac15fb`
- 日期：2026-12-06
- 作者：Hermes Agent（无人值守 G0 基线）
- 方法：按任务书 §6.4 顺序执行命令并留存原始日志；静态核对退出码与 SHA-256。
- 限制：只记录本机命令结果，不替代真实网络/运行时验证；默认 TMPDIR 的权限差异按环境差异记录。

## 命令与退出码

| 命令 | 退出码 | 日志 |
|---|---:|---|
| `go version` | 0 | `go-version.txt` |
| `go env GOOS GOARCH GOVERSION CGO_ENABLED` | 0 | `go-env.txt` |
| `go mod download` | 0 | `go-mod-download.log` |
| `gofmt -l .`（无输出） | 0 | `build-vet.log` |
| `git diff --check`（无输出） | 0 | `build-vet.log` |
| `go build ./...` | 0 | `build-vet.log` |
| `go vet ./...` | 0 | `build-vet.log` |
| `go test ./... -count=1`（TMPDIR=`/opt/data/...`） | 1 | `go-test.log` |
| `go test -race ./... -count=1`（TMPDIR=`/opt/data/...`） | 1 | `go-test-race.log` |
| `go test ./... -count=1`（TMPDIR=`/tmp`） | 0 | `go-test-tmp.log` |
| `go test -race ./... -count=1`（TMPDIR=`/tmp`） | 0 | `go-test-race-tmp.log` |
| `TMPDIR=/tmp go test ./internal/config -run TestMigrateModePreserved -v` | 0 | `config-migrate-mode-tmp.log` |

## 失败项与环境差异

唯一失败项：

```text
--- FAIL: TestMigrateModePreserved (0.02s)
    migrate_test.go:464: 迁移后权限 = 700，期望 640
FAIL github.com/zggnh12345/mirror-lens/internal/config
```

定位：

- 测试在 `internal/config/migrate_test.go:452-466` 使用 `newMigratePath(..., 0o640)`，该 helper 通过 `os.WriteFile(path, content, 0o640)` 创建文件。
- `/opt/data` 挂载为 btrfs；实测新建文件即使用 `umask 022` 也是 `0700`，显式 `chmod 640` 后才变为 `0640`。因此测试夹具创建后的源文件已经是 `0700`，迁移逻辑按“保留原权限”正确地保留了 `0700`，测试期望值 `0640` 与实际源文件权限不一致。
- 同一测试在 `TMPDIR=/tmp`（overlayfs）下通过。完整测试套件在 `TMPDIR=/tmp` 下 `go test ./...` 与 `go test -race ./...` 均为退出码 0。
- 结论：这是取证文件系统创建语义造成的环境差异，不是生产代码把 640 改成 700 的回归；但测试夹具在 btrfs 上不具备可移植性，应记录为 G0 发现，后续由测试修正或在测试内显式 `chmod`。本阶段未修改代码。

## 原始日志 SHA-256

| 日志 | 字节 | SHA-256 |
|---|---:|---|
| `go-version.txt` | 32 | `5707bf75dd54b4fdd5ac209444d48c9c4179ebf8510f80e2f7293dfbedc1012b` |
| `go-env.txt` | 23 | `6c0278a3dd79add65608fe859da5b5bce6386072a4f5ed81bb9861e2bf3dc7cb` |
| `go-env-paths.txt` | 84 | `dcb2dc5d8b7f2d9526b67e130c6fcca5c056ffbb52fd39aef367ac2cdf0d33cf` |
| `go-mod-download.log` | 14 | `622efb78524b2ef3ed2d099a0a372e54c835f22fa8c718c3fa81183fa902e6d3` |
| `build-vet.log` | 76 | `95ef9f1ff52a5dd26ca7869afcc3524996f7af939d8fc8139df4f2cd419e843d` |
| `go-test.log` | 2786 | `5565a77905639ccd9328a36dc1f1a7b7d2cec82741a9d98f545ce1534812f219` |
| `go-test-race.log` | 2790 | `5d8d16df9c53bd4a9283705e4c97f0c1bda9b5dfd40800dc966eb7b918496954` |
| `go-test-tmp.log` | 2678 | `c20ce937b6c43c901231347d9b865baf46d84a3335a32eee414d900ea4af416d` |
| `go-test-race-tmp.log` | 2681 | `97fb783e12c99c7a80fc8fc1214a0a08cac0592126d683f2edc05b60455d9e6c` |
| `config-migrate-mode-tmp.log` | 154 | `2cdd536abf5c07daded4dc2e0154b7a2b0bb5c085eeb362829a03a008ee44542` |

## 结论

- 构建、`gofmt`、`git diff --check`、`go vet` 全部通过。
- 在常规 `TMPDIR`（overlayfs）下，普通测试与 race 测试全部通过。
- 在 `/opt/data` btrfs 下，仅 `TestMigrateModePreserved` 因文件系统新建权限被强制为 `0700` 而失败；该失败已定位为测试夹具环境依赖，不写成生产回归，也不以“既有失败”掩盖新增失败。
- 本报告只代表 G0 基线，不代表 G1 设计通过、G2 实施授权、生产发布或冻结。
