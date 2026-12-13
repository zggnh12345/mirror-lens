# G5 受控验收（最终树 g4-final3 / ab-bin-final3）

二进制：`ab-bin-final3`，由 `g6f_run_v4 --build-only` 从最终 `ms-tree` 构建（CGO=0）；
构建摘要 `8a1fa5412aa3d7a95b944dab365b65daeba2523e44370ec4b5de733cd988a9ae`。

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
| 上游总量 | 274,284,208 B（节省 94,814,544 B） |
| 完成后 .part / meta | 0 / 0 |

证据：`resume-result.json`、`resume-e2e.log`。

## B. 进度被篡改 → 丢弃 → 整份重下

| 指标 | 值 |
|---|---|
| 断后 .part | 100,785,121 B |
| 断后 meta | 1 |
| 第二次状态 | 200 |
| 第二次上游发送 | 272,236,544 B（≈ 整份，未复用坏进度） |
| SHA 一致 | true |
| 完成后 .part / meta | 0 / 0 |

判定：`ok=true`，`redownloaded_full=true`。证据：`resume-corrupt-result.json`、`resume-corrupt-e2e.log`。

## 边界

- 本机结论只覆盖 256MiB 单文件、单源、停机/重连；未做多文件并发中断矩阵。
- H2 TLS/ALPN reset 由 R04 单测覆盖，本门不重复声明生产 H2 已启用。
- 第二轮不依赖客户端 `Range` 头语义：网关自行选择可验证进度点；坏前缀直接放弃。
- 成功完成路径不再额外 `checkpoint`，由 `Publish` 负责 data sync/rename/dir sync；上述两段仍验证中断残留可续传与坏进度整份重下。
