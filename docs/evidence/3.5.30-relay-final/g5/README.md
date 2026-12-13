# G5 受控验收（最终 relay 候选）

二进制：`ab-bin-relay-final`，由 `g6f_run_v4 --build-only` 从最终 `ms-tree` 构建；
harness `code_digest.cand = 30c24079f504f35d5e517bbe2d9cada2ef0882a4c072e7962e89d4731c8c8263`。
§7 候选身份：`c1f199363462ddd60651f81857a62474ffdcc4c9a8a1627dea9d4f757e5b5d47`。

判定：**CONTROLLED_PASS**（受控本机单源、真实 TCP；不等于生产验收）。

## A. 中断 → 续传（256MiB，真实 TCP）

| 指标 | 值 |
|---|---|
| 第一次状态 | 200 |
| 断开点 | 100,663,296 B（96MiB） |
| 断后 .part | 100,728,832 B |
| 断后 meta | 1 |
| 第二次状态 | 200 |
| 返回字节 | 268,435,456 |
| SHA 一致 | true |
| 上游总量 | 272,171,008 B（**节省 96,927,744 B**） |
| 完成后 .part / meta | 0 / 0 |
| `ok` | true |

证据：`resume-result.json`、`resume-e2e.log`。

## B. 进度被篡改 → 丢弃 → 整份重下

| 指标 | 值 |
|---|---|
| 断后 .part | 100,812,801 B |
| 断后 meta | 1 |
| 第二次状态 | 200 |
| 第二次上游发送 | 272,236,544 B（≈ 整份，未复用坏进度） |
| SHA 一致 | true |
| 完成后 .part / meta | 0 / 0 |
| `redownloaded_full` / `ok` | true / true |

证据：`resume-corrupt-result.json`、`resume-corrupt-e2e.log`。

## 边界

- 本机结论只覆盖 256MiB 单文件、单源、停机/重连；未做多文件并发中断矩阵。
- H2 TLS/ALPN reset 由 R04 单测覆盖，本门不重复声明生产 H2 已启用。
- 第二轮不依赖客户端 `Range` 头语义：网关自行选择可验证进度点；坏前缀直接放弃。
- 成功完成路径不再额外 `checkpoint`，由 `Publish` 负责 data sync/rename/dir sync。
- 历史 `legacy-final6-*` 为旧身份 `e1cd9ad1…` 证据，原样保留，不代表本候选。
