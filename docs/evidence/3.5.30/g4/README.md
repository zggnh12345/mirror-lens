# G4 最终摘要门禁证据（候选 `74cbaf…`）

- 运行日期：2026-12-13
- 候选身份：`74cbaf2138ebc98f3eb34b20478c4eb13faebebdfd96b63aed7270da0c8da3ce`（931 文件、0 删除；`docs/evidence/**` 不进摘要）
- 相对 relay 候选 `c1f19936…` 的代码变化：
  1. `Publish` 移除冗余 data `fdatasync`，保留 chmod 后完整 `fsync`；源/目标目录 sync 改为并行。
  2. 冷恢复进度槽改为后台单写者（`SaveProgressAsync`），首次建槽仍在 64MiB 执行一次 `meta fsync + 目录 sync`；`Publish`/`Drop`/`Release`/`Checkpoint` 排空后台写入。
- 证据文档修订不改变身份；`g4/candidate-manifest.txt` 为当前树重放生成。
- 相对 async-final3 的唯一身份差异：新增测试文件 mode 由 `100755` 归一为 `100644`；Go 内容未变，G6 `code_digest` 不变，故 G6 结果沿用；G5/G8 已改用与 G6 相同的最终二进制重跑，G4 已重跑。

## 门禁结果

| 项 | 结果 | 证据 |
|---|---|---|
| `gofmt -l .` | PASS（输出为空） | `g4-final.log`：GOFMT_BEGIN/GOFMT_END 之间为空，`GOFMT_LINES=0` |
| `go build ./...` | PASS | `BUILD_RC=0` |
| `go vet ./...` | PASS | `VET_RC=0` |
| `go test -count=1 ./...` | PASS | `TEST_RC=0` |
| `go test -race -count=1 ./...` | PASS | `RACE_RC=0`（补齐工具链后完整重跑通过） |
| 具名 R 集 `-count=20` | PASS | `NAMED_SCRIPT_RC=0`、`NAMED_COUNT20_PASS`；GATEWAY/CACHE/DELTA 全 0 |

## 历史 race 失败（不覆盖本轮）

relay 候选在此前并发构建负载下曾出现 `TestDockerCandidateLatency p99 315.37ms > 250ms`；
该失败原件与空闲重跑记录在 `../3.5.30-relay-final/g4/`，未移动门槛。本候选最终 G4 在补齐工具链路径后完整重跑通过；首轮 RC=127 为 `gofmt/go` 路径缺失的环境失败，测试未启动；该轮输出未归档，说明见 `g4-env-failure-note.md`，补齐工具链后完整重跑通过。

## 非阻断观察

- `LIST_RC` 计算后不参与最终 PASS 判定；`go test -run` 无匹配测试会返回 0，
  所以某个具名测试被误删时 `-count=20` 仍可能绿。
- `TestRecoveryTargetRelayableCandidatePolicyMissing` 由全仓 `go test`/race 覆盖，不在 R7 §4 四组 `-count=20` 名单内。
