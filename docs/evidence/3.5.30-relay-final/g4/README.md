# G4 最终摘要门禁证据（候选 `c1f19936…`）

- 运行日期：2026-12-13
- 候选身份：`c1f199363462ddd60651f81857a62474ffdcc4c9a8a1627dea9d4f757e5b5d47`（930 文件、0 删除；`docs/evidence/**` 不进摘要）
- 三处相对 `e1cd9ad1…` 的变化：
  - `internal/gateway/blob_recovery.go 100644 a1c26fef…`（恢复链候选源 `ErrPolicyMissing` 接力 + terminal 前置守卫）
  - `internal/gateway/blob_recovery_performance_test.go 100644 0f7fb036…`（新测试合并进既有白名单文件）
  - `scripts/g4_named_tests.sh 100755 4371d913…`（失败时显式非零，末尾不再假绿）

## 门禁结果

| 项 | 结果 | 证据 |
|---|---|---|
| `gofmt -l .` | PASS（输出为空） | `g4-final.log`：GOFMT_BEGIN/GOFMT_END 之间为空，`GOFMT_LINES=0` |
| `go build ./...` | PASS | `BUILD_RC=0` |
| `go vet ./...` | PASS | `VET_RC=0` |
| `go test -count=1 ./...` | PASS | `TEST_RC=0` |
| `go test -race -count=1 ./...` | PASS | `g4-race-rerun.log`：`RACE_RERUN_RC=0` |
| 具名 R 集 `-count=20` | PASS | `g4-final.log`：`NAMED_SCRIPT_RC=0`、`NAMED_COUNT20_PASS` |

## 首轮 race 失败与处理（保留原件）

`g4-final.log` 的首轮 `RACE_RC=1`，唯一失败是 `internal/store TestDockerCandidateLatency`：
`p99 315.37ms > 250ms`；同轮其它包全 PASS。该轮与最终 G6 二进制构建并发，
属于延迟门禁受负载干扰；未移动阈值、未删测试、未覆盖日志。随后在确认无
go test / 服务器进程后，单独重跑全仓 race（`g4-race-rerun.log`）得到 `RACE_RERUN_RC=0`，
同一延迟用例通过。判定采用空闲重跑结果；首轮失败原件一并归档。

## 非阻断观察

- `LIST_RC` 计算后不参与最终 PASS 判定；`go test -run` 无匹配测试会返回 0，
  所以某个具名测试被误删时 `-count=20` 仍可能绿。失败测试本身已确实非零。
- `TestRecoveryTargetRelayableCandidatePolicyMissing` 由定向实跑、全仓 `go test`
  和全仓 race 覆盖；不在 R7 §4 指定的四组 `-count=20` 名单内，门槛未降低。
