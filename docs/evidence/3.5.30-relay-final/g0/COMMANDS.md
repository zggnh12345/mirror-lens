# 3.5.30 G0 基线命令台账（不可变基线 1ee450b69646d431ca5576302d59941d8a7ca963）

全部命令在 `/opt/data/cache/scratch/ml3529` 执行，Go 工具 `/opt/data/cache/scratch/ml-fakeip-next/toolchain/go/bin/go`（go1.27.3 linux/amd64），GOMODCACHE=/opt/data/home/go/pkg/mod，GOCACHE=/opt/data/home/.cache/go-build。

|ID|命令|环境|stdout 日志|真实 RC|说明|
|---|---|---|---|---|---|
|G0-1|`go build ./...`|默认|build.log（0 字节=成功无输出）|0|进程台账 proc_176019c114fa 记录 `BUILD_RC=0`|
|G0-2|`go vet ./...`|默认|vet.log（0 字节=成功无输出）|0|进程台账 proc_176019c114fa 记录 `VET_RC=0`|
|G0-3|`go test -p 1 -timeout 60m ./...`|默认 TMPDIR（btrfs scratch）|test.log|1|仅 internal/config 两项权限断言 FAIL：实测 700、期望 640（`TestMigrateModePreservedDeterministic`、`TestMigrateModePreserved`）；其余包 ok|
|G0-4|`go test -p 1 -timeout 60m ./...`|`TMPDIR=/tmp`|test-tmp.log|0|全包通过，gateway 113.244s|
|G0-5|`go test -race -p 1 -timeout 120m ./...`|`TMPDIR=/tmp CGO_ENABLED=1`|race-tmp.log|0|全包通过，无 `WARNING: DATA RACE`，gateway 181.226s|

说明：build/vet 成功时 stdout/stderr 为空，故日志文件 0 字节属预期；RC 以进程台账为准，不把空日志当作缺证据。默认 TMPDIR 与 /tmp 的权限差异以实际文件系统语义记录，不修改测试迎合。

进程台账：`/opt/data/cache/delegation/live/` 会话内 `proc_176019c114fa`（G0-1/2/3）、`proc_3b252fc5da53`（G0-4）、`proc_ee3cd347789d`（G0-5）。
