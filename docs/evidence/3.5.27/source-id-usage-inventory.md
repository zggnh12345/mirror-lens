# Source ID 使用清单（3.5.27）

- 证据编号：G7-SOURCE-ID-20261202
- 来源：HEAD `af2ae52` 全仓 Go 源码
- 基线 SHA：`7a3985cae60f6a3ff9374d0ddcc32224c007e88a`
- 生成时间：2026-12-02T10:45Z
- 执行命令/原始输出/退出码：见下方命令块，退出码 0
- 复核人：主控

## 原始命令与输出

```text
$ rg -l 'source_id' --glob '*.go' | wc -l
93
$ rg -n 'source_id' --glob '*.go' | wc -l
600
$ rg -l 'endpoint_id' --glob '*.go' | wc -l
37
$ rg -n 'endpoint_id' --glob '*.go' | wc -l
169
```

退出码：0。

## 语义边界

| 标识 | 语义 | 是否外部可见 | 证据 |
| --- | --- | --- | --- |
| `sources.id` / `source_id` | Node 稳定 ID；历史表（checks、events、health、trusted mappings）仍按 Node 归属 | 是，API/旧 ID 301/410 | `internal/store/store.go`、`internal/api`；T02/T19/T111 |
| `source_endpoints.id` / `endpoint_id` | Endpoint 独立 ID；探测、健康、凭据策略按 Endpoint 归属 | 是，Endpoint API/诊断 | `internal/store/endpoints.go`、`endpoint_probe.go`；T03/T41/T96 |
| Round 成员 | 以 Node `source_id` 计票 | 否 | `internal/runner/coord.go`；T40/T49/T98 |
| 缓存键 | 不含 Node/Endpoint ID，按 registry content identity | 否 | T70/T71（COVERED） |

## 高风险改点（按引用量）

```text
internal/store/hostcaps.go:45
internal/store/sources.go:41
internal/store/store.go:39
internal/store/host.go:26
internal/store/policy.go:22
internal/runner/p0_1_archive_delete_test.go:17
cmd/db-migrate/migrate_inplace.go:14
```

## 结论

Node ID 与 Endpoint ID 已分层；`source_id` 未从历史表删除。剩余风险是缓存键无 Endpoint 维度专项测试（T70/T71 COVERED），不影响“Node 单票/Endpoint 独立探测”主模型。
