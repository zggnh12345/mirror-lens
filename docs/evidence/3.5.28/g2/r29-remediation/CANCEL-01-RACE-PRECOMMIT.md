# CANCEL-01 提交前整包 race 回归

- 平台后台进程：`proc_79ef82f7756f`；平台完成通知退出码 `0`。
- 基础 HEAD：`57401e60ad6176f976b0a52facba6c17f1642ec2`；被测代码含本轮未提交 CANCEL-01 工作树修复，不作为绑定最终代码 SHA 的正式 G4。
- 先停止暂停遗留的 `go test`/`gateway.test`，再串行启动本批，无并行测试批次。
- Go 环境：PATH 前置 `/opt/data/cache/tools/go/bin`，GOPATH=`/opt/data/cache/scratch/g0-gopath`，GOCACHE=`/opt/data/cache/scratch/g0-gocache`，GOTOOLCHAIN=`local`，GOFLAGS=`-buildvcs=false`，TMPDIR=`/tmp`。
- 命令：`go test -race ./internal/gateway -count=1 -timeout=15m`
- 平台原始 stdout：

```text
ok  	github.com/zggnh12345/mirror-lens/internal/gateway	183.883s
```

同一批命令的 `gofmt -l` 三个改动 Go 文件及 `git diff --check` 均无输出；这些前置命令没有单独保存退出码，不据此声称正式独立门禁通过。

本次为作者实测，不是独立 Reviewer 执行，不关闭 G0-CANCEL-01 或 G1/G3/G4；等待独立代码复核。此前暂停命令收到 SIGTERM 的批次不计通过。
