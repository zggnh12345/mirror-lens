# G4 复验元数据（2026-12-03）

- 代码 HEAD（G4 复验时点，历史）：`6e17c827ab2072069bfa5002a2d73c54e4ebf227`；最终发布 HEAD：`0f5aad11cda67123a65c9308903eb5fce09ea913`
- 分支：`feat/3.5.27-impl`
- 工作树（G4 复验时点，历史）：31 个已修改 + 76 个未跟踪文件（未提交）；该状态已由后续提交 `1c734f4` / `0907022` / `0f5aad1` 收敛，最终工作树干净，本行不代表当前状态
- 权威任务书：`9f54e9a1` / blob `a13ff547`
- 运行环境：Docker `golang:1.27`，`GOFLAGS=-buildvcs=false`，`-p 4`（race 用 `-p 1`）
- 证据目录：`docs/evidence/3.5.27/g4/`
- 说明：`-buildvcs=false` 仅关闭 Go 对 VCS 的 stamping；worktree 的 `.git` 指向宿主绝对路径，容器内无法解析，故显式关闭。版本注入走 `-ldflags`，不受影响。

## 命令与退出码

| 证据 | 命令 | 退出码 |
| --- | --- | --- |
| `gap-gofmt` | 对 `git diff --name-only HEAD` + 未跟踪 `.go` 执行 `gofmt -l`，要求空输出 | 0 |
| `gap-diffcheck` | `git -c safe.directory=/src diff --check HEAD` | 0 |
| `gap-build` | `go build ./...` | 0 |
| `gap-vet` | `go vet ./...` | 0 |
| `gap-test-all` | `go test -p 4 ./... -count=1` | 0 |
| `gap-race-all` | `go test -p 1 -race ./... -count=1` | 0 |
| `gap-newtests-race` | `go test -race ./internal/runner -run 'TestT3527_\|TestT94_M2' -count=5` | 0 |
| `gap-t116` | `go test ./cmd/db-migrate -run 'TestT116_' -count=5` | 0 |
| `gap-count20-runner` | `go test -count=20 ./internal/runner` | 0（173.037s） |
| `gap-count20-store` | `go test -count=20 ./internal/store` | 0（484.858s） |
| `gap-container-build` | `docker build --build-arg VERSION=3.5.27 ... -t mirror-lens:g4-3.5.27-final .` | 0 |
| `gap-container-version` | `docker run --rm mirror-lens:g4-3.5.27-final -version` | 0（`mirror-lens 3.5.27 commit=6e17c82`） |
| `gap-version-ok` | `scripts/check-version.sh --ref-type tag --tag v3.5.27` | 0（`3.5.27`） |
| `gap-version-mismatch` | `scripts/check-version.sh --ref-type tag --tag v3.5.26` | 1（按预期拒绝） |

## 关键结果

- `gap-test-all.log`：0 个 `FAIL`，35 个 `ok`。
- `gap-race-all.log`：0 个 `FAIL`，0 个 `DATA RACE`，28 个 `ok`。
- `gap-newtests-race.log`：`ok github.com/zggnh12345/mirror-lens/internal/runner 13.915s`。
- `gap-t116.log`：`ok github.com/zggnh12345/mirror-lens/cmd/db-migrate`。

## 边界

- 这是发布提交前对最终代码内容的复验；最终发布提交为 `0f5aad11cda67123a65c9308903eb5fce09ea913`，其后工作树干净，G8 Git 项满足。
- G5 16.2 的最终 GHCR 证据见 `g5/final-ghcr.md`；G6 最终树证据见 `g6/final-*-bench.log`。
- `internal/gateway` 不依赖 `internal/runner`（`go list -deps` 验证 `NO_RUNNER_DEP`），因此既有 `g4-count20-gateway`（exit 0，2279.872s）仍适用于本工作树；新增 runner 测试由 `gap-newtests-race -count=5` 覆盖。
- `gap-race-all` 首次用 `-p 4` 被环境资源中断，未产生断言失败；最终以 `-p 1` 完整跑完并归档，退出码 0。
