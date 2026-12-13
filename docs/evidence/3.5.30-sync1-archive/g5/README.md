# G5 受控验收（sync1 最终候选）

二进制：`ab-bin-sync1`，由 `g6f_run_v4 --build-only` 从最终 `ms-tree` 构建；
harness `code_digest.cand = 68d79b6f2715cb19682be950f59da66f4f9a7bdae2c0e1c6b4c8c96f97f40a07`。§7 候选身份：`e67166f71843fa00552df26859f7093a27f91336e84333fe0f3728a601f17de0`。

判定：**CONTROLLED_PASS**（受控本机单源、真实 TCP；不等于生产验收）。

## A. 中断 → 续传（256MiB，真实 TCP）

| 指标 | 值 |
|---|---|
| 第一次状态 | 200 |
| 断开点 | 100,663,296 B（96MiB） |
| 断后 .part | 100,756,685 B |
| 断后 meta | 1 |
| 第二次状态 | 200 |
| 返回字节 | 268,435,456 |
| SHA 一致 | true |
| 上游总量 | 272,143,155 B（**节省 96,955,597 B**） |
| 完成后 .part / meta | 0 / 0 |
| `ok` | true |

证据：`resume-result.json`、`resume-e2e.log`。

## B. 进度被篡改 → 丢弃 → 整份重下

| 指标 | 值 |
|---|---|
| 断后 .part | 100,812,734 B |
| 断后 meta | 1 |
| 第二次状态 | 200 |
| 第二次上游发送 | 274,366,464 B（≈ 整份，未复用坏进度） |
| SHA 一致 | true |
| 完成后 .part / meta | 0 / 0 |
| `redownloaded_full` / `ok` | true / true |

证据：`resume-corrupt-result.json`、`resume-corrupt-e2e.log`。

## 边界

- 本机结论只覆盖 256MiB 单文件、单源、停机/重连；未做多文件并发中断矩阵。
- H2 TLS/ALPN reset 由 R04 单测覆盖，本门不重复声明生产 H2 已启用。
- 第二轮不依赖客户端 `Range` 头语义：网关自行选择可验证进度点；坏前缀直接放弃。
- 成功完成路径不再额外 `checkpoint`，由 `Publish` 负责完整 fsync、rename、源/目标目录 sync。
- `legacy-final6-*` 为旧身份 `e1cd9ad1…` 证据，原样保留；relay 旧证据在 `../3.5.30-relay-final/g5/`。
