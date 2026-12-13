# G4 最终摘要门禁证据（候选 `e67166f7…`）

- 运行日期：2026-12-13
- 候选身份：`e67166f71843fa00552df26859f7093a27f91336e84333fe0f3728a601f17de0`（930 文件、0 删除；`docs/evidence/**` 不进摘要）
- 相对 relay 候选 `c1f19936…` 的代码变化：`internal/cache/recovery.go` 移除 Publish 中冗余 data `fdatasync`，保留完整 `fsync` 与源/目标目录 sync。
- 证据文档修订不改变身份；`g4/candidate-manifest.txt` 为当前树重放生成。

## 门禁结果

| 项 | 结果 | 证据 |
|---|---|---|
| `gofmt -l .` | PASS（输出为空） | `g4-final.log`：GOFMT_BEGIN/GOFMT_END 之间为空，`GOFMT_LINES=0` |
| `go build ./...` | PASS | `BUILD_RC=0` |
| `go vet ./...` | PASS | `VET_RC=0` |
| `go test -count=1 ./...` | PASS | `TEST_RC=0` |
| `go test -race -count=1 ./...` | PASS | `RACE_RC=0`（首轮即通过） |
| 具名 R 集 `-count=20` | PASS | `NAMED_SCRIPT_RC=0`、`NAMED_COUNT20_PASS`；GATEWAY/CACHE/DELTA 全 0 |

## 历史 race 失败（不覆盖本轮）

relay 候选在此前并发构建负载下曾出现 `TestDockerCandidateLatency p99 315.37ms > 250ms`；
该失败原件与空闲重跑记录在 `../3.5.30-relay-final/g4/`，未移动门槛。本候选首轮 race 空闲通过，无重跑。

## 非阻断观察

- `LIST_RC` 计算后不参与最终 PASS 判定；`go test -run` 无匹配测试会返回 0，
  所以某个具名测试被误删时 `-count=20` 仍可能绿。
- `TestRecoveryTargetRelayableCandidatePolicyMissing` 由全仓 `go test`/race 覆盖，不在 R7 §4 四组 `-count=20` 名单内。
