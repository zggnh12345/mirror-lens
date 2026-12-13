# G0 基线门（3.5.29 基线重跑）

- 基线树：`/opt/data/cache/scratch/ml3529`，commit `1ee450b69646d431ca5576302d59941d8a7ca963`
- 日期：2026-12-12
- 环境：Go 1.27.3，`TMPDIR=/tmp`，`CGO_ENABLED=1`，`GOFLAGS=-buildvcs=false`
- 日志：`g0-rerun.log`

| 项 | 结果 |
|---|---|
| `go build ./...` | RC=0 |
| `go vet ./...` | RC=0 |
| `go test -count=1 -timeout 60m ./...` | RC=0，全包通过 |
| `go test -race -count=1 -timeout 120m ./...` | RC=0，无 DATA RACE |

说明：12-11 的 G0 日志随 scratch 清理已丢失，本次在不可变基线上重跑；默认 btrfs TMPDIR 下
`TestMigrateModePreserved*` 的两项 700/640 权限差异属文件系统语义，不改变本门结论。
