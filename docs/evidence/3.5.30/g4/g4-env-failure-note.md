# final4 G4 首轮环境失败说明（原始输出未归档）

- 轮次：`run_g4_async_final4.sh` 首轮，约 2026-12-13 13:29 CST。
- 现象：`gofmt: command not found`、`go: command not found`；脚本内 `GOFMT_RC/BUILD_RC/VET_RC/TEST_RC/RACE_RC/NAMED_SCRIPT_RC` 均为 `127`。
- 根因：`/opt/data/cache/scratch/toolchain/go/bin/go` 当时不存在；工具链路径被清理。测试尚未启动。
- 处置：补齐 `/opt/data/cache/scratch/toolchain/go -> /opt/data/cache/tools/go`（`go1.27.3 linux/amd64`），删除首轮失败输出目录后完整重跑。
- 最终结果：`g4-final.log` 中 gofmt 空、`BUILD/VET/TEST/RACE/LIST/NAMED` 全 `RC=0`。
- 证据缺口：首轮原始 stdout/stderr 未归档，仅有会话中后台任务通知；本文件依据该通知如实记录，不冒充原始日志。
- 定性：环境失败，不是代码/测试回归；不影响最终 G4 PASS，但不满足“原始输出留存”的最佳实践，作为非阻断过程瑕疵记录。
